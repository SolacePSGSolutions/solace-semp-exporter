package semp

import (
	"context"
	"errors"
	"fmt"
	"io"

	"solace_semp_exporter/internal/showcmd"
)

// PageHandler consumes one reply page and returns its more-cookie ("" on the last page). The collector passes
// flatten.Run.Page. The body is closed by the caller after the handler returns.
type PageHandler func(body io.Reader) (moreCookie string, err error)

// PageOptions set how Fetch pages a command.
type PageOptions struct {
	PageSize int    // num-elements of each request, as Request.RPC takes it
	MaxPages int    // most pages one command may read; 0 means no cap (showcmd.Request.NewPager)
	Latch    *Latch // the scrape's latch: stops the request of every page after a broker-level failure; nil for none
}

// Fetch runs req against the broker: it posts Request.RPC, hands each reply body to handle and follows the
// more-cookie through the request's Pager until the last page. It returns the first error and stops there; pages
// handled before stay handled. A failed request is a *BrokerError, or a *NotSentError when the latch has stopped it.
// A handler error is wrapped with %w, so its Reason() stays reachable; one that is a deadline or a cancel without a
// reason becomes reason timeout. The pager ends paging with a *showcmd.PageLimitError (reason page_limit) at the cap
// or on a repeated more-cookie.
func (c *BrokerClient) Fetch(ctx context.Context, req *showcmd.Request, opts PageOptions, handle PageHandler) error {
	pager, err := req.NewPager(opts.MaxPages)
	if err != nil {
		return err
	}
	rpc, err := req.RPC(opts.PageSize)
	if err != nil {
		return err
	}
	for page := 1; rpc != nil; page++ {
		cookie, err := c.fetchPage(ctx, rpc, opts.Latch, handle)
		if err != nil {
			return fmt.Errorf("page %d: %w", page, err)
		}
		if rpc, err = pager.Next(cookie); err != nil {
			return err
		}
	}
	return nil
}

// fetchPage posts rpc under latch and hands the body to handle, closing it on every path.
func (c *BrokerClient) fetchPage(ctx context.Context, rpc []byte, latch *Latch, handle PageHandler) (string, error) {
	body, err := c.post(ctx, rpc, latch)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	cookie, err := handle(body)
	if err != nil {
		var carried reasoner
		if !errors.As(err, &carried) && isTimeout(err) {
			return "", timeoutError(c.broker.url, err)
		}
		return "", err
	}
	return cookie, nil
}
