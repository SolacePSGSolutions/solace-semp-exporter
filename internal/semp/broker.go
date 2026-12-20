package semp

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"
)

// Defaults of the broker registry and its transports.
const (
	DefaultMaxBrokers       = 64               // brokers kept at once
	DefaultBrokerIdleTime   = 10 * time.Minute // a broker unused for this long is evicted
	DefaultRequestTimeout   = 5 * time.Second  // per HTTP request, body included (today's timeout setting)
	DefaultParallelRequests = 1                // concurrent requests per broker (parallelSempConnections)
	idleConnTimeout         = 90 * time.Second // a kept-alive connection unused for this long is closed
)

// BrokerRegistryOptions configure a BrokerRegistry; a zero field takes its default.
type BrokerRegistryOptions struct {
	MaxBrokers       int           // most brokers kept; at the limit the longest idle one is evicted
	IdleTime         time.Duration // a broker idle for this long is evicted on the next lookup
	ParallelRequests int           // concurrent requests per broker
	RequestTimeout   time.Duration // default per-request timeout of a client
	Now              func() time.Time
}

// BrokerRegistry owns one shared base transport and one connection limit per broker base URL. Scrapes may bring
// arbitrary broker URLs, so it is bounded: at most MaxBrokers entries, idle ones evicted (their idle connections
// closed). An entry in use, referenced by an open BrokerClient or with a request in flight, is never evicted. It is
// safe for concurrent use.
type BrokerRegistry struct {
	opts    BrokerRegistryOptions
	mu      sync.Mutex
	brokers map[string]*Broker
}

// NewBrokerRegistry returns an empty registry.
func NewBrokerRegistry(opts BrokerRegistryOptions) *BrokerRegistry {
	if opts.MaxBrokers < 1 {
		opts.MaxBrokers = DefaultMaxBrokers
	}
	if opts.IdleTime <= 0 {
		opts.IdleTime = DefaultBrokerIdleTime
	}
	if opts.ParallelRequests < 1 {
		opts.ParallelRequests = DefaultParallelRequests
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = DefaultRequestTimeout
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &BrokerRegistry{opts: opts, brokers: map[string]*Broker{}}
}

// Broker is the shared state of one broker: its base transport and its connection limit.
type Broker struct {
	url      string // scheme://host[:port][/path], no credentials
	base     *http.Transport
	limit    *semaphore.Weighted
	now      func() time.Time
	timeout  time.Duration
	refs     int          // open clients; guarded by the registry's mu
	active   atomic.Int64 // requests in flight, bodies not yet closed
	lastUsed atomic.Int64 // unix nanoseconds
}

// URL returns the normalized base URL; requests go to URL()+"/SEMP".
func (b *Broker) URL() string { return b.url }

// Base returns the shared transport that an authenticating RoundTripper wraps (see ClientOptions.Wrap).
func (b *Broker) Base() http.RoundTripper { return b.base }

func (b *Broker) touch() { b.lastUsed.Store(b.now().UnixNano()) }

// inUse reports whether a client references b or a request is in flight; the caller holds the registry's mu.
func (b *Broker) inUse() bool { return b.refs > 0 || b.active.Load() > 0 }

// errBrokerURLForm says what a broker URL looks like; it ends every refusal of normalizeBrokerURL.
const errBrokerURLForm = "give it as scheme://host[:port][/path]"

// normalizeBrokerURL reduces rawURL to scheme://host[:port][/path]: scheme and host in lower case, the port as given
// (a default port is neither added nor removed, so http://b and http://b:80 are two entries), the path cleaned and
// without a trailing slash. Requests go to that base plus /SEMP, as today's <scrapeURI>/SEMP. A URL with an @
// (credentials), a query or a fragment is refused before it is parsed, and no error quotes the URL, so that no
// error text or registry key can hold a password or a token.
func normalizeBrokerURL(rawURL string) (string, error) {
	raw := strings.TrimSpace(rawURL)
	switch {
	case strings.Contains(raw, "@"):
		return "", errors.New("broker URL holds credentials (an @); give them as the username and password settings " +
			"and the URL as scheme://host[:port][/path]")
	case strings.ContainsAny(raw, "?#"):
		return "", errors.New("broker URL holds a query or a fragment; " + errBrokerURLForm)
	}
	u, err := url.Parse(raw)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err // the *url.Error quotes the raw URL
		}
		return "", fmt.Errorf("broker URL is not valid: %w; %s", err, errBrokerURLForm)
	}
	scheme := strings.ToLower(u.Scheme)
	switch {
	case scheme != "http" && scheme != "https":
		return "", fmt.Errorf("broker URL: scheme %q must be http or https; %s", u.Scheme, errBrokerURLForm)
	case u.Host == "":
		return "", errors.New("broker URL has no host; " + errBrokerURLForm)
	}
	p := path.Clean("/" + u.EscapedPath())
	if p == "/" {
		p = ""
	}
	return scheme + "://" + strings.ToLower(u.Host) + p, nil
}

// newBaseTransport builds the transport of one broker. Broker certificates are often self-signed, so verification
// stays off, as in today's client; no proxy is used.
func newBaseTransport(parallel int) *http.Transport {
	return &http.Transport{
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
		Proxy:               nil,
		MaxIdleConnsPerHost: parallel,
		IdleConnTimeout:     idleConnTimeout,
	}
}

// acquire returns the entry for the broker at rawURL with a reference taken, creating it on first use. It evicts
// brokers idle longer than IdleTime and, at MaxBrokers, the longest idle one; a broker in use is never evicted, and
// when all are in use the call fails. The lookup and the reference are one step under mu, so an entry handed out is
// never evicted before its client exists.
func (r *BrokerRegistry) acquire(rawURL string) (*Broker, error) {
	key, err := normalizeBrokerURL(rawURL)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.opts.Now()
	for k, b := range r.brokers {
		if !b.inUse() && now.Sub(time.Unix(0, b.lastUsed.Load())) >= r.opts.IdleTime {
			r.evict(k)
		}
	}
	if b, ok := r.brokers[key]; ok {
		b.refs++
		b.touch()
		return b, nil
	}
	if len(r.brokers) >= r.opts.MaxBrokers {
		oldest, oldestUsed := "", int64(0)
		for k, b := range r.brokers {
			if used := b.lastUsed.Load(); !b.inUse() && (oldest == "" || used < oldestUsed) {
				oldest, oldestUsed = k, used
			}
		}
		if oldest == "" {
			return nil, fmt.Errorf("all %d brokers of the registry are in use by scrapes; retry later or raise the "+
				"broker limit", r.opts.MaxBrokers)
		}
		r.evict(oldest)
	}
	b := &Broker{
		url:     key,
		base:    newBaseTransport(r.opts.ParallelRequests),
		limit:   semaphore.NewWeighted(int64(r.opts.ParallelRequests)),
		now:     r.opts.Now,
		timeout: r.opts.RequestTimeout,
		refs:    1,
	}
	b.touch()
	r.brokers[key] = b
	return b, nil
}

// release drops one reference to b; an entry without references and requests may be evicted from then on.
func (r *BrokerRegistry) release(b *Broker) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b.refs--
	b.touch()
}

// evict removes key and closes its idle connections; the caller holds r.mu.
func (r *BrokerRegistry) evict(key string) {
	r.brokers[key].base.CloseIdleConnections()
	delete(r.brokers, key)
}

// Len returns the number of brokers held.
func (r *BrokerRegistry) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.brokers)
}

// Close closes the idle connections of every broker and empties the registry, also of brokers in use; it is meant
// for shutdown. Clients still open keep working on their entry, outside the registry.
func (r *BrokerRegistry) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k := range r.brokers {
		r.evict(k)
	}
}
