package brokerauth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
)

// Header and cookie names.
const (
	headerAuthorization = "Authorization"
	headerCookie        = "Cookie"
	sessionCookieName   = "Session"
)

// maxDrainBytes is how much of a refused reply is read before it is closed, so the connection can be reused.
const maxDrainBytes = 4 << 10

// Login is the login of one broker: where it is and the credentials to use there.
type Login struct {
	// Broker is the base URL of the broker, http or https, without user info, query or fragment. Its path is kept
	// (https://gw/broker-a); credentials go to its scheme, host and port only.
	Broker              string
	Credentials         Credentials
	DisableSessionReuse bool // sessionReuse = false: no cookie is stored or followed, Basic goes on every request
}

// Wrap returns a RoundTripper that adds the login to every request for the broker and passes it to base. It checks
// every login value first: a refused one is a *FieldError (errors.Is(err, ErrInvalid)) and nothing is sent. The
// result is cheap to build per scrape; the sessions live in the store.
func (s *Store) Wrap(base http.RoundTripper, login Login) (http.RoundTripper, error) {
	if s == nil || base == nil {
		return nil, errors.New("brokerauth: Wrap needs a session store and a base RoundTripper; build both at startup")
	}
	origin, scope, ok := brokerScope(login.Broker)
	if !ok {
		return nil, invalid("broker address", "must be an http or https URL with a host, an optional path and no "+
			"user name, password, query or fragment, such as https://broker:943")
	}
	c := login.Credentials
	if err := c.validate(); err != nil {
		return nil, err
	}
	t := &transport{base: base, store: s, origin: origin, scope: scope, reuse: !login.DisableSessionReuse}
	if !c.SessionToken.IsZero() {
		t.methods = append(t.methods, &sessionMethod{
			token: c.SessionToken.value,
			key:   s.key(scope, kindSession, "", c.SessionToken.value),
		})
	}
	if c.hasBearer() {
		m := &bearerMethod{token: c.BearerToken.value, source: c.BearerSource}
		if c.Issuer != "" {
			m.prefix = "~" + base64.RawStdEncoding.EncodeToString([]byte(c.Issuer)) + "~"
		}
		if !c.IDToken.IsZero() {
			m.prefix += c.IDToken.value + "/"
		}
		t.methods = append(t.methods, m)
	}
	if c.Username != "" {
		t.methods = append(t.methods, &basicMethod{
			user:  c.Username,
			authz: "Basic " + base64.StdEncoding.EncodeToString([]byte(c.Username+":"+c.Password.value)),
			key:   s.key(scope, kindBasic, c.Username, c.Password.value),
		})
	}
	return t, nil
}

// brokerScope returns the origin (scheme://host:port) and the scope of an http or https broker base URL. The scope
// is the origin plus the cleaned path without a trailing slash; it keys the store, so brokers behind one gateway
// under different paths never share a session. A URL with user info, a query or a fragment is refused.
func brokerScope(raw string) (origin, scope string, ok bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", "", false
	}
	origin = originOf(u)
	if p := path.Clean("/" + u.Path); p != "/" {
		return origin, origin + p, true
	}
	return origin, origin, true
}

// originOf returns scheme://host:port of u with the host in lower case and the default port filled in.
func originOf(u *url.URL) string {
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	return strings.ToLower(u.Scheme) + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

// transport is the RoundTripper of one broker and login.
type transport struct {
	base    http.RoundTripper
	store   *Store
	origin  string // scheme://host:port: where credentials may go
	scope   string // origin and base path: the store key and the log name of the broker
	reuse   bool
	methods []method // in the order session token, bearer, basic; never empty
}

// method is one supplied login. It returns the reply, a base error as is, or an *Error.
type method interface {
	roundTrip(t *transport, req *http.Request, body *bodySource) (*http.Response, error)
}

// RoundTrip implements http.RoundTripper. A request for another origin (a redirect the client follows) goes out
// without any credential or cookie.
func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if originOf(req.URL) != t.origin {
		return t.base.RoundTrip(withoutCredentials(req))
	}
	body := &bodySource{req: req}
	defer body.closeUnused()
	var failed []string
	for i := 0; ; i++ {
		resp, err := t.methods[i].roundTrip(t, req, body)
		var e *Error
		if !errors.As(err, &e) || !e.next || i == len(t.methods)-1 {
			if e != nil && len(failed) > 0 {
				e.Msg = strings.Join(append(failed, e.Msg), "; then ")
			}
			return resp, err
		}
		failed = append(failed, e.Msg)
	}
}

// withoutCredentials returns req, or a copy of it without Authorization and Cookie if it has them.
func withoutCredentials(req *http.Request) *http.Request {
	if req.Header.Get(headerAuthorization) == "" && req.Header.Get(headerCookie) == "" {
		return req
	}
	r := req.Clone(req.Context())
	r.Header.Del(headerAuthorization)
	r.Header.Del(headerCookie)
	return r
}

// send passes a copy of req to base with one login header: Authorization or the Session cookie, never both.
func (t *transport) send(req *http.Request, body *bodySource, name, value string) (*http.Response, error) {
	rc, err := body.next()
	if err != nil {
		return nil, t.fail(ReasonAuth, 0, "the login was refused and the request cannot be sent again with the "+
			"next one", err, false)
	}
	r := req.Clone(req.Context())
	r.Body = rc
	if r.Header == nil {
		r.Header = make(http.Header)
	}
	r.Header.Del(headerAuthorization)
	r.Header.Del(headerCookie)
	r.Header.Set(name, value)
	return t.base.RoundTrip(r)
}

func (t *transport) fail(reason string, status int, msg string, cause error, next bool) *Error {
	return &Error{Broker: t.origin, Status: status, Msg: msg, Err: cause, reason: reason, next: next}
}

func (t *transport) noSession() *Error {
	return t.fail(ReasonNoSession, statusNoSession, "the broker has no free SEMP session (HTTP 529); wait for idle "+
		"sessions to time out or raise the broker's SEMP session limit", nil, false)
}

// discard reads a little of a refused reply, so its connection can be reused, and closes it.
func discard(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
	_ = resp.Body.Close()
}

// acceptedStatus reports whether status is a 2xx: the only replies that accept a login or set a cookie to keep.
func acceptedStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

// sessionCookie returns the Session cookie a 2xx reply sets, or "".
func sessionCookie(resp *http.Response) string {
	if !acceptedStatus(resp.StatusCode) {
		return ""
	}
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName && validCookieValue(c.Value) {
			return c.Value
		}
	}
	return ""
}

// bodySource hands out the request body: the request's own for the first send, a copy from GetBody after that.
type bodySource struct {
	req  *http.Request
	sent bool
}

func (b *bodySource) next() (io.ReadCloser, error) {
	if !b.sent {
		b.sent = true
		return b.req.Body, nil
	}
	if b.req.Body == nil || b.req.Body == http.NoBody {
		return b.req.Body, nil
	}
	if b.req.GetBody == nil {
		return nil, errors.New("the request has no GetBody to repeat its body; build it with http.NewRequestWithContext " +
			"and a bytes.Reader")
	}
	return b.req.GetBody()
}

// closeUnused closes the request body when no send took it: RoundTrip must close it in every case.
func (b *bodySource) closeUnused() {
	if !b.sent && b.req.Body != nil {
		_ = b.req.Body.Close()
	}
}

// sessionMethod sends a session token the user supplied as the Session cookie. If the broker re-issues the cookie,
// later requests with the same token follow it.
type sessionMethod struct {
	token string
	key   string // store key of the re-issued cookie
}

func (m *sessionMethod) roundTrip(t *transport, req *http.Request, body *bodySource) (*http.Response, error) {
	cookie := m.token
	if t.reuse {
		if c, _ := t.store.lookup(m.key); c != "" {
			cookie = c
		}
	}
	resp, err := t.send(req, body, headerCookie, sessionCookieName+"="+cookie)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		discard(resp)
		if cookie != m.token {
			t.store.forget(m.key, cookie)
		}
		return nil, t.fail(ReasonAuth, http.StatusUnauthorized, "the session token was rejected or has expired "+
			"(HTTP 401); supply the token of a current SEMP session", nil, true)
	case statusNoSession:
		discard(resp)
		return nil, t.noSession()
	}
	if c := sessionCookie(resp); t.reuse && c != "" && c != cookie {
		t.store.put(m.key, kindSession, t.scope, "", c)
	}
	return resp, nil
}

// bearerMethod sends Authorization: Bearer [~base64(issuer)~][<id-token>/]<access-token>.
type bearerMethod struct {
	token  string      // the access token, or "" with source
	source TokenSource // supplies the access token when set
	prefix string      // issuer and ID token parts
}

// invalidator is a token source that can drop a token the broker refused, so the next scrape fetches a new one.
type invalidator interface {
	invalidate(token string)
}

func (m *bearerMethod) roundTrip(t *transport, req *http.Request, body *bodySource) (*http.Response, error) {
	token := m.token
	if m.source != nil {
		s, err := m.source.Token(req.Context())
		if err != nil {
			return nil, t.fail(ReasonAuth, 0, "no bearer token", err, true)
		}
		if token = s.value; !validBearerToken(token) {
			return nil, t.fail(ReasonAuth, 0, "the bearer token source returned a value that is not an RFC 6750 "+
				"bearer token", nil, true)
		}
	}
	resp, err := t.send(req, body, headerAuthorization, "Bearer "+m.prefix+token)
	if err != nil {
		return nil, err
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		discard(resp)
		if inv, ok := m.source.(invalidator); ok {
			inv.invalidate(token)
		}
		return nil, t.fail(ReasonAuth, http.StatusUnauthorized, "the bearer token was rejected or has expired "+
			"(HTTP 401); supply a current token", nil, true)
	case statusNoSession:
		discard(resp)
		return nil, t.noSession()
	}
	return resp, nil
}

// basicMethod logs in with a user name and password and, with session reuse on, sends the stored session cookie
// instead whenever there is one.
type basicMethod struct {
	user  string
	authz string // the Basic Authorization value
	key   string // store key: broker, user name and a keyed digest of the password
}

func (m *basicMethod) roundTrip(t *transport, req *http.Request, body *bodySource) (*http.Response, error) {
	if !t.reuse {
		resp, _, err := m.login(t, req, body)
		return resp, err
	}
	refused := false // a stored cookie was refused in this request: one more 401 fails it
	for waits := 0; ; {
		cookie, found, f, leader := t.store.acquire(m.key)
		switch {
		case cookie != "":
			t.store.reuses.Add(1)
			resp, err := t.send(req, body, headerCookie, sessionCookieName+"="+cookie)
			if err != nil {
				return nil, err
			}
			switch resp.StatusCode {
			case http.StatusUnauthorized:
				discard(resp)
				t.store.forget(m.key, cookie)
				if refused {
					return nil, m.rejected(t)
				}
				refused = true
				t.store.log.Debug("SEMP session no longer accepted; logging in again", "broker", t.scope,
					"user", m.user)
				continue
			case statusNoSession:
				discard(resp)
				return nil, t.noSession()
			}
			if c := sessionCookie(resp); c != "" && c != cookie {
				t.store.put(m.key, kindBasic, t.scope, m.user, c)
			}
			return resp, nil
		case leader:
			// A panic in the login ends the flight as failed, so waiters retry instead of waiting for ever.
			result := loginError
			defer func() { t.store.endLogin(m.key, f, result) }()
			resp, result, err := m.login(t, req, body)
			return resp, err
		case found, waits == maxLoginWaits:
			// The broker sends no session cookie, or other logins keep ending without one: log in alone.
			resp, _, err := m.login(t, req, body)
			return resp, err
		}
		waits++
		select {
		case <-f.done:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		switch f.result {
		case loginRejected:
			return nil, m.rejected(t) // the same user name and password were just refused
		case loginNoSession:
			return nil, t.noSession() // no retry within the scrape
		}
	}
}

// login sends the request with the user name and password, which opens a SEMP session, and stores the session
// cookie of the reply when session reuse is on.
func (m *basicMethod) login(t *transport, req *http.Request, body *bodySource) (*http.Response, loginResult, error) {
	resp, err := t.send(req, body, headerAuthorization, m.authz)
	result, cookie := loginError, ""
	switch {
	case err != nil:
	case resp.StatusCode == http.StatusUnauthorized:
		discard(resp)
		result, resp, err = loginRejected, nil, m.rejected(t)
	case resp.StatusCode == statusNoSession:
		discard(resp)
		result, resp, err = loginNoSession, nil, t.noSession()
	case !acceptedStatus(resp.StatusCode): // another error status, or a redirect: nothing is stored
	case !t.reuse:
		result = loginOK
	default:
		if cookie = sessionCookie(resp); cookie != "" {
			result = loginOK
		} else {
			result = loginNoCookie
		}
		t.store.put(m.key, kindBasic, t.scope, m.user, cookie)
	}
	t.store.logins[result].Add(1)
	return resp, result, err
}

func (m *basicMethod) rejected(t *transport) *Error {
	return t.fail(ReasonAuth, http.StatusUnauthorized, fmt.Sprintf("the broker refused user name %q and its "+
		"password (HTTP 401); check both on the broker", m.user), nil, false)
}
