package semp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// sempPath is the SEMP v1 endpoint below the broker URL.
const sempPath = "/SEMP"

// ClientOptions configure a BrokerClient.
type ClientOptions struct {
	// Wrap returns the RoundTripper that authenticates the requests: brokerauth's Wrap over b.Base(), for the broker
	// at b.URL(). A nil Wrap, or a nil RoundTripper, sends them over b.Base() as they are; an error of Wrap fails
	// BrokerRegistry.Client and is wrapped with %w. An error of the RoundTripper that carries a Reason() keeps that
	// reason (auth, no_session) and one with a StatusCode() int method (brokerauth.Error) reports that status; a 401 or
	// 529 response maps to auth and no_session.
	Wrap func(b *Broker) (http.RoundTripper, error)
	// Timeout bounds each HTTP request, reading the body included; 0 takes the registry default.
	Timeout time.Duration
}

// BrokerClient posts SEMP v1 commands to one broker. It does not read the execute-result of a reply: that is
// reported per page by internal/flatten, so the XML is parsed once. It holds a reference to its registry entry, so
// the entry, with its transport and connection limit, stays while the client is open: Close it when the scrape
// ends. Safe for concurrent use.
type BrokerClient struct {
	reg     *BrokerRegistry
	broker  *Broker
	client  *http.Client
	timeout time.Duration
	closed  atomic.Bool
}

// Client returns a client for the broker at rawURL and takes a reference to its registry entry, creating the entry on
// first use. The entry is not evicted until every client of it is closed and its requests have ended, so concurrent
// scrapes of one broker share one transport and one connection limit. Redirects are not followed: credentials must
// not go to another host, so a 3xx answer is an error with reason http.
func (r *BrokerRegistry) Client(rawURL string, opts ClientOptions) (*BrokerClient, error) {
	b, err := r.acquire(rawURL)
	if err != nil {
		return nil, err
	}
	var rt http.RoundTripper = b.base
	if opts.Wrap != nil {
		wrapped, err := opts.Wrap(b)
		if err != nil {
			r.release(b)
			return nil, fmt.Errorf("SEMP client for %s: %w", b.url, err)
		}
		if wrapped != nil {
			rt = wrapped
		}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = b.timeout
	}
	return &BrokerClient{
		reg:     r,
		broker:  b,
		timeout: timeout,
		client: &http.Client{
			Transport:     rt,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Broker returns the registry entry of the client's broker.
func (c *BrokerClient) Broker() *Broker { return c.broker }

// Close releases the client's reference to its registry entry; an entry that no open client references and that has
// no request in flight may be evicted from then on. Call it when the scrape ends, after the last reply body was
// closed, and do not use the client afterwards. Close is idempotent.
func (c *BrokerClient) Close() {
	if c.closed.CompareAndSwap(false, true) {
		c.reg.release(c.broker)
	}
}

// Latch stops the requests of one scrape after a broker-level failure (BrokerError.BrokerLevel): a request of the
// scrape that has not been sent yet, also one waiting for a connection slot, fails with a *NotSentError instead of
// reaching the broker. The failing request closes the latch before it frees its slot, so with one connection per
// broker the broker sees exactly one failed request per scrape. Create one per scrape (internal/collect does) and
// pass it in PageOptions; the zero value is open. Safe for concurrent use.
type Latch struct {
	err atomic.Pointer[BrokerError]
}

// Err returns the broker-level failure that closed the latch, or nil while it is open or when l is nil.
func (l *Latch) Err() *BrokerError {
	if l == nil {
		return nil
	}
	return l.err.Load()
}

// close closes the latch with err; the first failure stays.
func (l *Latch) close(err *BrokerError) {
	if l != nil {
		l.err.CompareAndSwap(nil, err)
	}
}

// notSent returns the error of a request that the closed latch stops, or nil when the latch is open.
func (l *Latch) notSent() error {
	if be := l.Err(); be != nil {
		return &NotSentError{Cause: be}
	}
	return nil
}

// Post sends rpc as POST <broker>/SEMP and returns the open reply body, which the caller must close: closing
// releases the broker's connection slot and the request timeout. The slot is acquired with ctx; the timeout runs
// from the send to the close of the body. Every failure is a *BrokerError. Any 2xx response is a reply, as today.
func (c *BrokerClient) Post(ctx context.Context, rpc []byte) (io.ReadCloser, error) {
	return c.post(ctx, rpc, nil)
}

// post is Post under latch (nil for none): a closed latch fails the request unsent, and a broker-level failure closes
// it before the slot is freed.
func (c *BrokerClient) post(ctx context.Context, rpc []byte, latch *Latch) (io.ReadCloser, error) {
	b := c.broker
	if err := latch.notSent(); err != nil {
		return nil, err
	}
	if err := b.limit.Acquire(ctx, 1); err != nil {
		// Nothing was sent: the scrape ended while waiting, which says nothing about the broker.
		return nil, timeoutError(b.url, fmt.Errorf("waiting for a free connection: %w", err))
	}
	b.active.Add(1)
	var once sync.Once
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	finish := func() {
		once.Do(func() {
			cancel()
			b.touch()
			b.active.Add(-1)
			b.limit.Release(1)
		})
	}
	fail := func(err *BrokerError) (io.ReadCloser, error) {
		latch.close(err)
		finish()
		return nil, err
	}
	if err := latch.notSent(); err != nil { // closed while this request waited for its slot
		finish()
		return nil, err
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, b.url+sempPath, bytes.NewReader(rpc))
	if err != nil {
		return fail(requestFailed(b.url, err))
	}
	req.Header.Set("Content-Type", "application/xml")
	resp, err := c.client.Do(req)
	if err != nil {
		return fail(requestFailed(b.url, err))
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		head, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes+1))
		_ = resp.Body.Close()
		if readErr != nil && !isTimeout(readErr) {
			head = nil
		}
		cut := len(head) > maxErrorBodyBytes
		if cut {
			head = head[:maxErrorBodyBytes]
		}
		return fail(statusError(b.url, resp.StatusCode, head, cut, redirectTarget(resp)))
	}
	return &replyBody{body: resp.Body, ctx: reqCtx, broker: b.url, finish: finish}, nil
}

// replyBody is the body of a 2xx reply. A read after the deadline or a cancel, or one that fails while the request
// context is done or with a network timeout, is a *BrokerError with reason timeout. Any other read error (a cut
// connection) is returned wrapped, without a reason: the caller reports a reply it could not read (parse). Close is
// idempotent and frees the request.
type replyBody struct {
	body   io.ReadCloser
	ctx    context.Context
	broker string
	finish func()
}

func (r *replyBody) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, timeoutError(r.broker, fmt.Errorf("reading the reply: %w", err))
	}
	n, err := r.body.Read(p)
	switch {
	case err == nil || errors.Is(err, io.EOF):
	case isTimeout(err):
		err = timeoutError(r.broker, fmt.Errorf("reading the reply: %w", err))
	case r.ctx.Err() != nil:
		err = timeoutError(r.broker, fmt.Errorf("reading the reply: %w: %w", r.ctx.Err(), err))
	default:
		err = fmt.Errorf("reading the reply from %s: %w", r.broker, err)
	}
	return n, err
}

func (r *replyBody) Close() error {
	err := r.body.Close()
	r.finish()
	return err
}
