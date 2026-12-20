package semp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
)

// Status reasons of a failed SEMP request, as shown in the status series of a scrape. The values are part of the
// exporter's contract.
const (
	ReasonUnreachable = "unreachable" // DNS, dial, connection refused, TLS handshake, reset before a response
	ReasonTimeout     = "timeout"     // per-request deadline, scrape context deadline or cancel, net timeout
	ReasonHTTP        = "http"        // a status outside 2xx other than 401 and 529, redirects included
	ReasonAuth        = "auth"        // 401
	ReasonNoSession   = "no_session"  // 529: the broker has no free SEMP session
)

const (
	// maxErrorBodyBytes is how much of an error reply is read and quoted in the message of an ReasonHTTP error.
	maxErrorBodyBytes = 1 << 10
	// statusNoSession is the status of a broker without a free SEMP session: 529 No SEMP Session Available.
	statusNoSession = 529
)

// BrokerError is a failed SEMP request with its status reason. The message names the broker and what to do, and
// never holds credentials, cookies or the Authorization header.
//
// A broker-level failure (BrokerLevel) is one before a reply body was read: no 2xx response came back. The broker
// could not be reached, did not answer in time, refused the login, had no free session or answered another status.
// Such a failure would repeat on every command, so it closes the scrape's Latch. A failure while waiting for a
// connection slot (nothing was sent) or while reading a reply body is not broker-level.
type BrokerError struct {
	reason      string
	msg         string // Error: the full text, for the log
	summary     string // Summary: the short text
	status      int
	brokerLevel bool
	err         error
}

func (e *BrokerError) Error() string { return e.msg }

// Unwrap returns the underlying cause, if any.
func (e *BrokerError) Unwrap() error { return e.err }

// Reason returns the status reason: one of the Reason constants of this file, or the reason of a wrapped error that
// carries one (for example the auth and no_session reasons a RoundTripper reports).
func (e *BrokerError) Reason() string { return e.reason }

// BrokerLevel reports whether the request failed before a reply body was read (see BrokerError).
func (e *BrokerError) BrokerLevel() bool { return e.brokerLevel }

// Status returns the HTTP status of the reply that failed the request, also when the RoundTripper turned it into an
// error (a statusCoder such as brokerauth's refused login, 401, or no free session, 529); 0 when there was no reply.
func (e *BrokerError) Status() int { return e.status }

// Summary returns a short text of the failure, without the reply body, the broker's hints or the request: for a
// reply status "HTTP status 404 (Not Found)", otherwise the text of the cause, for a failed send the HTTP client's
// error (Post "<url>": ...). Both are the error texts of today's solace_up.
func (e *BrokerError) Summary() string { return e.summary }

// reasoner is implemented by errors that carry a status reason.
type reasoner interface{ Reason() string }

// statusCoder is an error that carries the HTTP status of the reply it came from, such as brokerauth's refused login
// (StatusCode). An interface keeps the transport independent of brokerauth.
type statusCoder interface{ StatusCode() int }

// hints say what to do about each reason.
var hints = map[string]string{
	ReasonUnreachable: "check the broker URL, that the broker is running and the network path to it",
	ReasonTimeout:     "raise the timeout or the scrape timeout, or narrow the request",
	ReasonAuth:        "check the credentials and the broker's SEMP access for them",
	ReasonNoSession:   "the broker has no free SEMP session; free one or reduce the parallel scrapes",
}

// newBrokerError builds the error of a request to broker (a base URL without credentials) with its message: the
// broker, the reason, the cause and the hint of the reason.
func newBrokerError(broker, reason string, err error) *BrokerError {
	msg := fmt.Sprintf("SEMP request to %s failed (%s): %v", broker, reason, err)
	if h := hints[reason]; h != "" {
		msg += "; " + h
	}
	return &BrokerError{reason: reason, msg: msg, summary: err.Error(), err: err}
}

// timeoutError is a timeout or a cancel that is not broker-level: while waiting for a connection slot or reading a
// reply.
func timeoutError(broker string, err error) *BrokerError {
	return newBrokerError(broker, ReasonTimeout, err)
}

// requestFailed is a request that got no response: it could not be built or sent, the RoundTripper failed it, or no
// response came in time. It is broker-level. A reason the chain already carries is kept; then the status of a reply
// the RoundTripper turned into an error (a statusCoder); then timeouts and cancels; anything else is the broker
// being unreachable.
func requestFailed(broker string, err error) *BrokerError {
	status := 0
	var coded statusCoder
	if errors.As(err, &coded) {
		status = coded.StatusCode()
	}
	reason := ReasonUnreachable
	var carried reasoner
	switch {
	case errors.As(err, &carried) && carried.Reason() != "":
		reason = carried.Reason()
	case status != 0:
		reason = statusReason(status)
	case isTimeout(err):
		reason = ReasonTimeout
	}
	e := newBrokerError(broker, reason, err)
	e.brokerLevel = true
	if status != 0 {
		e.status, e.summary = status, statusSummary(status)
	}
	return e
}

// isTimeout reports a deadline, a cancel or a network timeout anywhere in the chain.
func isTimeout(err error) bool {
	var netErr net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		(errors.As(err, &netErr) && netErr.Timeout())
}

// statusReason is the reason of a reply status outside 2xx.
func statusReason(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return ReasonAuth
	case statusNoSession:
		return ReasonNoSession
	}
	return ReasonHTTP
}

// statusSummary is today's error text of a reply status (internal/semp postHTTP).
func statusSummary(status int) string {
	return fmt.Sprintf("HTTP status %d (%s)", status, http.StatusText(status))
}

// statusError maps a reply status outside 2xx to its broker-level error; body is what was read of the reply, at most
// maxErrorBodyBytes, and redirect the target of a 3xx reply ("" for none).
func statusError(broker string, status int, body []byte, cut bool, redirect string) *BrokerError {
	reason := statusReason(status)
	var detail string
	switch {
	case reason != ReasonHTTP:
		detail = fmt.Sprintf("HTTP %d; %s", status, hints[reason])
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		to := "without a Location"
		if redirect != "" {
			to = fmt.Sprintf("to %q", redirect)
		}
		detail = fmt.Sprintf("HTTP %d %s, a redirect %s; redirects are not followed: set the broker URL to the "+
			"final address", status, http.StatusText(status), to)
	default:
		text := fmt.Sprintf("%q", body)
		if cut {
			text += " (cut)"
		}
		detail = fmt.Sprintf("HTTP %d %s, body %s; check the broker's SEMP service", status, http.StatusText(status), text)
	}
	return &BrokerError{reason: reason, status: status, brokerLevel: true, summary: statusSummary(status),
		msg: fmt.Sprintf("SEMP request to %s failed (%s): %s", broker, reason, detail)}
}

// redirectTarget returns the scheme, host and path of the Location of a reply, resolved against the request, without
// user info, query or fragment; "" when there is none.
func redirectTarget(resp *http.Response) string {
	loc, err := resp.Location()
	if err != nil {
		return ""
	}
	return (&url.URL{Scheme: loc.Scheme, Host: loc.Host, Path: loc.Path, RawPath: loc.RawPath}).String()
}

// NotSentError is a request that was not sent because an earlier request of the scrape failed at the broker (see
// Latch). It has that failure's reason and unwraps to it.
type NotSentError struct {
	Cause *BrokerError
}

func (e *NotSentError) Error() string {
	return "not sent: an earlier request of the scrape failed at the broker (" + e.Cause.Reason() + ")"
}

// Reason returns the reason of the failure that stopped the request.
func (e *NotSentError) Reason() string { return e.Cause.Reason() }

// Unwrap returns the failure that stopped the request.
func (e *NotSentError) Unwrap() error { return e.Cause }
