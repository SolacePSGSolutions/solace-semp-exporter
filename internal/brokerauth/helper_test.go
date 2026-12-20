package brokerauth

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Logins of the fake broker. The secrets are distinctive so a leak check can find them anywhere.
const (
	testUser         = "monitor"
	testPassword     = "pw-Monitor-Secret-1"
	otherUser        = "viewer"
	otherPassword    = "pw-Viewer-Secret-2"
	thirdUser        = "auditor"
	thirdPassword    = "pw-Auditor-Secret-3"
	testSessionToken = "UserSessionTokenSecret42"
	testBearer       = "AccessTokenSecret.xyz_987"
	testIDToken      = "IdTokenSecret-abc"
	testIssuer       = "https://idp.example/realms/solace"
	testClientSecret = "OAuthClientSecret-77"
	cookiePrefix     = "brokerSessionCookie"
	testRPC          = "<rpc><show><memory/></show></rpc>"
)

// testSecrets lists every secret a test may use, with the Basic header values that carry passwords.
func testSecrets() []string {
	s := []string{testPassword, otherPassword, thirdPassword, testSessionToken, testBearer, testIDToken,
		testClientSecret, cookiePrefix}
	for _, up := range [][2]string{{testUser, testPassword}, {otherUser, otherPassword}, {thirdUser, thirdPassword}} {
		s = append(s, base64.StdEncoding.EncodeToString([]byte(up[0]+":"+up[1])))
	}
	return s
}

// seenRequest is what the fake broker received.
type seenRequest struct {
	Authorization, Cookie, Body string
	User                        string // whose login or session served it; "" when refused
}

// fakeBroker answers POST /SEMP like a SolOS 10.26 broker: a Basic login opens a session and sets the Session and
// ProxySession cookies, the Session cookie alone is accepted, a bearer token is accepted if listed.
type fakeBroker struct {
	srv *httptest.Server

	mu         sync.Mutex
	users      map[string]string // user name -> password
	sessions   map[string]string // Session cookie -> user name
	bearers    map[string]bool   // accepted Authorization values
	noCookie   bool              // answer a login without cookies, like a broker before 10.26
	reissue    bool              // answer a cookie request with a new Session cookie
	status     int               // when not 0, every request gets this status
	redirectTo string            // when set, every request is redirected there with 307
	loginDelay time.Duration     // how long a login takes
	seq        int
	logins     int // accepted Basic requests
	requests   []seenRequest
}

func newFakeBroker(t *testing.T) *fakeBroker {
	t.Helper()
	b := &fakeBroker{
		users:    map[string]string{testUser: testPassword, otherUser: otherPassword, thirdUser: thirdPassword},
		sessions: map[string]string{testSessionToken: testUser},
		bearers:  map[string]bool{},
	}
	b.srv = httptest.NewServer(b)
	t.Cleanup(b.srv.Close)
	return b
}

func (b *fakeBroker) URL() string {
	return b.srv.URL
}

func (b *fakeBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	b.mu.Lock()
	seen := seenRequest{Authorization: r.Header.Get("Authorization"), Cookie: r.Header.Get("Cookie"), Body: string(body)}
	status, login := http.StatusUnauthorized, false
	var setCookies []string
	switch {
	case b.status != 0:
		status = b.status
	case b.redirectTo != "":
		w.Header().Set("Location", b.redirectTo+r.URL.Path)
		status = http.StatusTemporaryRedirect
	case seen.Cookie != "":
		if c, err := r.Cookie("Session"); err == nil && b.sessions[c.Value] != "" {
			seen.User, status = b.sessions[c.Value], http.StatusOK
			if b.reissue {
				delete(b.sessions, c.Value)
				setCookies = b.newSessionLocked(seen.User)
			}
		}
	case strings.HasPrefix(seen.Authorization, "Basic "):
		if user, pass, ok := r.BasicAuth(); ok && b.users[user] == pass {
			seen.User, status, login = user, http.StatusOK, true
			b.logins++
			if !b.noCookie {
				setCookies = b.newSessionLocked(user)
			}
		}
	case b.bearers[seen.Authorization]:
		seen.User, status = "bearer", http.StatusOK
	}
	b.requests = append(b.requests, seen)
	delay := b.loginDelay
	b.mu.Unlock()
	if login {
		time.Sleep(delay)
	}
	for _, c := range setCookies {
		w.Header().Add("Set-Cookie", c)
	}
	w.WriteHeader(status)
	_, _ = io.WriteString(w, "<rpc-reply/>")
}

func (b *fakeBroker) newSessionLocked(user string) []string {
	b.seq++
	cookie := fmt.Sprintf("%s%03d", cookiePrefix, b.seq)
	b.sessions[cookie] = user
	return []string{"Session=" + cookie + "; Path=/; HttpOnly", "ProxySession=proxy" + cookie + "; Path=/"}
}

// set changes the broker's behaviour.
func (b *fakeBroker) set(f func(b *fakeBroker)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	f(b)
}

// dropSessions ends every session, the user-supplied one included, like the broker's idle timeout.
func (b *fakeBroker) dropSessions() {
	b.set(func(b *fakeBroker) { b.sessions = map[string]string{} })
}

func (b *fakeBroker) loginCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.logins
}

func (b *fakeBroker) seen() []seenRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]seenRequest(nil), b.requests...)
}

// last returns the most recent request.
func (b *fakeBroker) last(t *testing.T) seenRequest {
	t.Helper()
	seen := b.seen()
	if len(seen) == 0 {
		t.Fatal("the broker received no request")
	}
	return seen[len(seen)-1]
}

func cookieOf(n int) string {
	return fmt.Sprintf("Session=%s%03d", cookiePrefix, n)
}

func basicHeader(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// fakeClock is an injectable clock; it starts at the real time so OAuth2 expiries computed by the library line up.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// lockedBuffer collects log output from concurrent requests.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// newTestStore returns a store with a fake clock and a debug logger writing to the returned buffer.
func newTestStore(t *testing.T, opts Options) (*Store, *fakeClock, *lockedBuffer) {
	t.Helper()
	clock := &fakeClock{now: time.Now()}
	logs := &lockedBuffer{}
	opts.Now = clock.Now
	opts.Logger = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	s, err := NewStore(opts)
	if err != nil {
		t.Fatal(err)
	}
	return s, clock, logs
}

func basicLogin(broker, user, password string) Login {
	return Login{Broker: broker, Credentials: Credentials{Username: user, Password: NewSecret(password)}}
}

// wrap builds the RoundTripper of a login over the broker's client transport.
func wrap(t *testing.T, s *Store, b *fakeBroker, login Login) http.RoundTripper {
	t.Helper()
	rt, err := s.Wrap(b.srv.Client().Transport, login)
	if err != nil {
		t.Fatalf("Wrap: %v", err)
	}
	return rt
}

// scrape sends one SEMP request the way the transport does and returns the status or the error.
func scrape(t *testing.T, rt http.RoundTripper, broker string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, broker+"/SEMP",
		bytes.NewReader([]byte(testRPC)))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := (&http.Client{Transport: rt}).Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

// mustScrape fails the test unless the scrape returns 200.
func mustScrape(t *testing.T, rt http.RoundTripper, broker string) {
	t.Helper()
	if status, err := scrape(t, rt, broker); err != nil || status != http.StatusOK {
		t.Fatalf("scrape = %d, %v; want 200", status, err)
	}
}

// loginError returns the *Error in err's chain, failing the test without one.
func loginErrorOf(t *testing.T, err error) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v has no *Error in its chain", err)
	}
	return e
}

// reasonOf returns the status reason in err's chain, the way the transport reads it.
func reasonOf(err error) string {
	var r interface{ Reason() string }
	if errors.As(err, &r) {
		return r.Reason()
	}
	return ""
}

// assertNoSecret fails if text holds any test secret.
func assertNoSecret(t *testing.T, what, text string) {
	t.Helper()
	for _, s := range testSecrets() {
		if strings.Contains(text, s) {
			t.Errorf("%s holds a secret: %q", what, text)
		}
	}
}

// roundTripFunc is an in-memory base RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// reply builds an in-memory broker reply, with a Session cookie when cookie is set.
func reply(req *http.Request, status int, cookie string) *http.Response {
	h := http.Header{}
	if cookie != "" {
		h.Add("Set-Cookie", "Session="+cookie)
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader("<rpc-reply/>")),
		Request: req}
}

// closeTracker is a request body that records whether it was closed.
type closeTracker struct {
	io.Reader
	mu     sync.Mutex
	closed bool
}

func (c *closeTracker) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return nil
}

func (c *closeTracker) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// newRequest builds a request as the transport does, with GetBody set.
func newRequest(t *testing.T, ctx context.Context, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader([]byte(testRPC)))
	if err != nil {
		t.Fatal(err)
	}
	return req
}
