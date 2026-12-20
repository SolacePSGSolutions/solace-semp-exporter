package brokerauth

import "errors"

// Status reasons of a failed login; the transport maps them to solace_scrape_collector_error{reason}.
const (
	ReasonAuth      = "auth"       // the broker refused every supplied login (HTTP 401), or no bearer token was at hand
	ReasonNoSession = "no_session" // the broker has no free SEMP session (HTTP 529)
)

// statusNoSession is the reply of a broker without a free SEMP session: 529 No SEMP Session Available.
const statusNoSession = 529

// Error is a failed login. The reply it came from has been read and closed. Its text names the broker and the login
// that failed, never a password, cookie or token.
type Error struct {
	Broker string // scheme://host:port of the broker
	Status int    // HTTP status of the reply that failed the login; 0 when there was none
	Msg    string // what failed and what to do about it
	Err    error  // the underlying cause, if any, e.g. a token source failure
	reason string
	next   bool // the next supplied login may still be tried
}

func (e *Error) Error() string {
	s := "broker " + e.Broker + ": " + e.Msg
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// Reason returns the status reason: ReasonAuth or ReasonNoSession.
func (e *Error) Reason() string {
	return e.reason
}

// StatusCode returns the HTTP status of the reply that failed the login, 0 when there was none. The transport reads
// it through an interface, so it does not import this package.
func (e *Error) StatusCode() int {
	return e.Status
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error {
	return e.Err
}

// ErrInvalid is the class of a refused login value: it breaks its grammar, or a part it needs is missing. Nothing has
// been sent to the broker; the request handler answers HTTP 400. Test for it with errors.Is.
var ErrInvalid = errors.New("invalid broker login")

// FieldError is a refused login value. It names the field and the problem, never the value.
type FieldError struct {
	Field   string // "user name", "password", "session token", "bearer token", "ID token", "issuer", ...
	Problem string // what is wrong and what is allowed
	Err     error  // the underlying cause, if any (a token file that cannot be read)
}

func (e *FieldError) Error() string {
	s := "broker login: " + e.Field + ": " + e.Problem
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// Is reports whether target is ErrInvalid.
func (e *FieldError) Is(target error) bool {
	return target == ErrInvalid
}

// Unwrap returns the underlying cause.
func (e *FieldError) Unwrap() error {
	return e.Err
}

func invalid(field, problem string) *FieldError {
	return &FieldError{Field: field, Problem: problem}
}
