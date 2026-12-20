package brokerauth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestBasicReusesSession(t *testing.T) {
	const scrapes = 5
	for _, tc := range []struct {
		name    string
		dynamic bool // a new RoundTripper with new credential values per scrape, as a scrape request brings them
	}{
		{"dynamic flow", true},
		{"static flow", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBroker(t)
			s, _, _ := newTestStore(t, Options{})
			var rt http.RoundTripper
			for range scrapes {
				if tc.dynamic || rt == nil {
					// strings.Clone: equal credentials, not the same string, as a parsed request yields them
					rt = wrap(t, s, b, basicLogin(b.URL(), strings.Clone(testUser), strings.Clone(testPassword)))
				}
				mustScrape(t, rt, b.URL())
			}
			if got := b.loginCount(); got != 1 {
				t.Errorf("logins = %d, want 1", got)
			}
			for i, r := range b.seen() {
				want := seenRequest{Cookie: cookieOf(1), Body: testRPC, User: testUser}
				if i == 0 {
					want = seenRequest{Authorization: basicHeader(testUser, testPassword), Body: testRPC, User: testUser}
				}
				if r != want {
					t.Errorf("request %d = %+v, want %+v", i, r, want)
				}
			}
			if s.reuses.Load() != scrapes-1 || s.logins[loginOK].Load() != 1 || s.sessions() != 1 {
				t.Errorf("reuses %d, ok logins %d, sessions %d; want %d, 1, 1", s.reuses.Load(),
					s.logins[loginOK].Load(), s.sessions(), scrapes-1)
			}
		})
	}
}

func TestParallelFirstScrapesLogInOnce(t *testing.T) {
	const scrapes = 16
	b := newFakeBroker(t)
	b.set(func(b *fakeBroker) { b.loginDelay = 50 * time.Millisecond })
	s, _, _ := newTestStore(t, Options{})
	var wg sync.WaitGroup
	errs := make(chan error, scrapes)
	for range scrapes {
		wg.Go(func() {
			rt, err := s.Wrap(b.srv.Client().Transport, basicLogin(b.URL(), testUser, testPassword))
			if err == nil {
				var status int
				if status, err = scrape(t, rt, b.URL()); err == nil && status != http.StatusOK {
					err = errors.New(http.StatusText(status))
				}
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if got := b.loginCount(); got != 1 {
		t.Errorf("logins = %d, want 1", got)
	}
	if got := s.reuses.Load(); got != scrapes-1 {
		t.Errorf("reuses = %d, want %d", got, scrapes-1)
	}
}

func TestRefusedCookieLogsInAgain(t *testing.T) {
	b := newFakeBroker(t)
	s, _, logs := newTestStore(t, Options{})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	mustScrape(t, rt, b.URL())
	b.dropSessions() // the broker's idle timeout or maximum lifetime ended the session
	mustScrape(t, rt, b.URL())
	mustScrape(t, rt, b.URL())
	want := []seenRequest{
		{Authorization: basicHeader(testUser, testPassword), Body: testRPC, User: testUser},
		{Cookie: cookieOf(1), Body: testRPC},                                                // refused
		{Authorization: basicHeader(testUser, testPassword), Body: testRPC, User: testUser}, // body replayed
		{Cookie: cookieOf(2), Body: testRPC, User: testUser},
	}
	if got := b.seen(); !slices.Equal(got, want) {
		t.Errorf("requests = %+v, want %+v", got, want)
	}
	if !strings.Contains(logs.String(), "SEMP session no longer accepted") {
		t.Errorf("log has no line about the refused session:\n%s", logs)
	}
}

func TestSecondRefusalIsAuth(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	mustScrape(t, rt, b.URL())
	b.dropSessions()
	b.set(func(b *fakeBroker) { b.users[testUser] = "changed-on-the-broker" })
	_, err := scrape(t, rt, b.URL())
	e := loginErrorOf(t, err)
	if reasonOf(err) != ReasonAuth || e.Status != http.StatusUnauthorized || !strings.Contains(e.Msg, `"monitor"`) {
		t.Errorf("error = %v (reason %q, status %d), want auth 401 naming the user", err, reasonOf(err), e.Status)
	}
	if got := len(b.seen()); got != 3 {
		t.Errorf("requests = %d, want 3: login, refused cookie, refused login", got)
	}
	if s.sessions() != 0 || s.logins[loginRejected].Load() != 1 {
		t.Errorf("sessions %d, rejected logins %d; want 0, 1", s.sessions(), s.logins[loginRejected].Load())
	}
}

func TestNoSessionIsNotRetried(t *testing.T) {
	for _, tc := range []struct {
		name  string
		login func(broker string) Login
		warm  bool
	}{
		{"login", func(u string) Login { return basicLogin(u, testUser, testPassword) }, false},
		{"stored session", func(u string) Login { return basicLogin(u, testUser, testPassword) }, true},
		{"session token", func(u string) Login {
			return Login{Broker: u, Credentials: Credentials{SessionToken: NewSecret(testSessionToken),
				Username: testUser, Password: NewSecret(testPassword)}}
		}, false},
		{"bearer", func(u string) Login {
			return Login{Broker: u, Credentials: Credentials{BearerToken: NewSecret(testBearer),
				Username: testUser, Password: NewSecret(testPassword)}}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBroker(t)
			s, _, _ := newTestStore(t, Options{})
			rt := wrap(t, s, b, tc.login(b.URL()))
			if tc.warm {
				mustScrape(t, rt, b.URL())
			}
			before := len(b.seen())
			b.set(func(b *fakeBroker) { b.status = statusNoSession })
			_, err := scrape(t, rt, b.URL())
			if e := loginErrorOf(t, err); reasonOf(err) != ReasonNoSession || e.Status != statusNoSession {
				t.Errorf("error = %v (reason %q), want no_session", err, reasonOf(err))
			}
			if got := len(b.seen()) - before; got != 1 {
				t.Errorf("requests = %d, want 1 (no retry)", got)
			}
		})
	}
}

func TestBrokerWithoutCookie(t *testing.T) {
	b := newFakeBroker(t)
	b.set(func(b *fakeBroker) { b.noCookie = true })
	s, _, logs := newTestStore(t, Options{})
	for range 3 {
		mustScrape(t, wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword)), b.URL())
	}
	for i, r := range b.seen() {
		if r.Authorization != basicHeader(testUser, testPassword) || r.Cookie != "" {
			t.Errorf("request %d = %+v, want Basic", i, r)
		}
	}
	if s.logins[loginNoCookie].Load() != 3 || s.sessions() != 0 {
		t.Errorf("no_cookie logins %d, sessions %d; want 3, 0", s.logins[loginNoCookie].Load(), s.sessions())
	}
	if n := strings.Count(logs.String(), "without a SEMP session cookie"); n != 1 {
		t.Errorf("no-cookie log lines = %d, want 1", n)
	}
	// The broker starts sending cookies (an upgrade): the next login's cookie is taken up.
	b.set(func(b *fakeBroker) { b.noCookie = false })
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	mustScrape(t, rt, b.URL())
	mustScrape(t, rt, b.URL())
	if r := b.last(t); r.Cookie != cookieOf(1) || r.Authorization != "" {
		t.Errorf("request after the upgrade = %+v, want the cookie", r)
	}
}

func TestSessionReuseOff(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	login := basicLogin(b.URL(), testUser, testPassword)
	login.DisableSessionReuse = true
	rt := wrap(t, s, b, login)
	for range 3 {
		mustScrape(t, rt, b.URL())
	}
	for i, r := range b.seen() {
		if r.Authorization != basicHeader(testUser, testPassword) || r.Cookie != "" {
			t.Errorf("request %d = %+v, want Basic", i, r)
		}
	}
	if s.sessions() != 0 || s.reuses.Load() != 0 || s.logins[loginOK].Load() != 3 {
		t.Errorf("sessions %d, reuses %d, ok logins %d; want 0, 0, 3", s.sessions(), s.reuses.Load(),
			s.logins[loginOK].Load())
	}
	login.Credentials.Password = NewSecret("wrong-password")
	if _, err := scrape(t, wrap(t, s, b, login), b.URL()); reasonOf(err) != ReasonAuth {
		t.Errorf("wrong password with reuse off: error = %v, want auth", err)
	}
}

func TestSessionToken(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, Login{Broker: b.URL(), Credentials: Credentials{SessionToken: NewSecret(testSessionToken)}})
	mustScrape(t, rt, b.URL())
	want := seenRequest{Cookie: "Session=" + testSessionToken, Body: testRPC, User: testUser}
	if r := b.last(t); r != want {
		t.Errorf("request = %+v, want %+v", r, want)
	}
	if b.loginCount() != 0 || s.sessions() != 0 {
		t.Errorf("logins %d, sessions %d; want 0, 0", b.loginCount(), s.sessions())
	}
}

func TestSessionTokenRefused(t *testing.T) {
	for _, tc := range []struct {
		name     string
		password string // "" without fallback credentials
		wantErr  []string
	}{
		{"without fallback", "", []string{"session token was rejected or has expired"}},
		{"falls back to the password", testPassword, nil},
		{"fallback refused too", "wrong-password", []string{"session token was rejected", "; then ",
			`refused user name "monitor"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBroker(t)
			b.dropSessions() // the user's session has ended
			s, _, _ := newTestStore(t, Options{})
			c := Credentials{SessionToken: NewSecret(testSessionToken)}
			if tc.password != "" {
				c.Username, c.Password = testUser, NewSecret(tc.password)
			}
			rt := wrap(t, s, b, Login{Broker: b.URL(), Credentials: c})
			_, err := scrape(t, rt, b.URL())
			if tc.wantErr == nil {
				if err != nil {
					t.Fatal(err)
				}
				mustScrape(t, rt, b.URL())
				// The token is tried first on every scrape; the session the exporter opened is reused.
				want := []seenRequest{
					{Cookie: "Session=" + testSessionToken, Body: testRPC},
					{Authorization: basicHeader(testUser, testPassword), Body: testRPC, User: testUser},
					{Cookie: "Session=" + testSessionToken, Body: testRPC},
					{Cookie: cookieOf(1), Body: testRPC, User: testUser},
				}
				if got := b.seen(); !slices.Equal(got, want) {
					t.Errorf("requests = %+v, want %+v", got, want)
				}
				return
			}
			if reasonOf(err) != ReasonAuth {
				t.Errorf("reason = %q, want auth", reasonOf(err))
			}
			for _, w := range tc.wantErr {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
}

func TestSessionTokenFollowsReissuedCookie(t *testing.T) {
	b := newFakeBroker(t)
	b.set(func(b *fakeBroker) { b.reissue = true; b.sessions["OtherUserToken"] = otherUser })
	s, _, _ := newTestStore(t, Options{})
	token := Login{Broker: b.URL(), Credentials: Credentials{SessionToken: NewSecret(testSessionToken)}}
	for range 3 {
		mustScrape(t, wrap(t, s, b, token), b.URL())
	}
	other := Login{Broker: b.URL(), Credentials: Credentials{SessionToken: NewSecret("OtherUserToken")}}
	mustScrape(t, wrap(t, s, b, other), b.URL())
	cookies := []string{"Session=" + testSessionToken, cookieOf(1), cookieOf(2), "Session=OtherUserToken"}
	for i, r := range b.seen() {
		if r.Cookie != cookies[i] || r.Authorization != "" {
			t.Errorf("request %d = %+v, want cookie %s only", i, r, cookies[i])
		}
	}
	// The followed session ends: the request fails and the store forgets it, so the next one sends the token.
	b.dropSessions()
	if _, err := scrape(t, wrap(t, s, b, token), b.URL()); reasonOf(err) != ReasonAuth {
		t.Errorf("error = %v, want auth", err)
	}
	_, _ = scrape(t, wrap(t, s, b, token), b.URL())
	if r := b.last(t); r.Cookie != "Session="+testSessionToken {
		t.Errorf("request after the refusal = %+v, want the token", r)
	}
	// With session reuse off a re-issued cookie is not followed.
	b.set(func(b *fakeBroker) { b.sessions[testSessionToken] = testUser })
	token.DisableSessionReuse = true
	mustScrape(t, wrap(t, s, b, token), b.URL()) // the broker re-issues the cookie and ends the token's session
	_, _ = scrape(t, wrap(t, s, b, token), b.URL())
	if r := b.last(t); r.Cookie != "Session="+testSessionToken {
		t.Errorf("request with reuse off = %+v, want the token", r)
	}
}

func TestBearerForms(t *testing.T) {
	issuer := "~aHR0cHM6Ly9pZHAuZXhhbXBsZS9yZWFsbXMvc29sYWNl~" // unpadded base64 of testIssuer
	for _, tc := range []struct {
		name   string
		creds  Credentials
		header string
	}{
		{"access token", Credentials{BearerToken: NewSecret(testBearer)}, "Bearer " + testBearer},
		{"with ID token", Credentials{BearerToken: NewSecret(testBearer), IDToken: NewSecret(testIDToken)},
			"Bearer " + testIDToken + "/" + testBearer},
		{"with issuer", Credentials{BearerToken: NewSecret(testBearer), Issuer: testIssuer},
			"Bearer " + issuer + testBearer},
		{"with both", Credentials{BearerToken: NewSecret(testBearer), IDToken: NewSecret(testIDToken),
			Issuer: testIssuer}, "Bearer " + issuer + testIDToken + "/" + testBearer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBroker(t)
			b.set(func(b *fakeBroker) { b.bearers[tc.header] = true })
			s, _, _ := newTestStore(t, Options{})
			mustScrape(t, wrap(t, s, b, Login{Broker: b.URL(), Credentials: tc.creds}), b.URL())
			want := seenRequest{Authorization: tc.header, Body: testRPC, User: "bearer"}
			if r := b.last(t); r != want {
				t.Errorf("request = %+v, want %+v", r, want)
			}
		})
	}
}

func TestBearerRefused(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	c := Credentials{BearerToken: NewSecret(testBearer)}
	_, err := scrape(t, wrap(t, s, b, Login{Broker: b.URL(), Credentials: c}), b.URL())
	if reasonOf(err) != ReasonAuth || !strings.Contains(err.Error(), "bearer token was rejected or has expired") {
		t.Errorf("error = %v, want auth naming the bearer token", err)
	}
	if got := len(b.seen()); got != 1 {
		t.Errorf("requests = %d, want 1 (no retry)", got)
	}
	c.Username, c.Password = testUser, NewSecret(testPassword)
	mustScrape(t, wrap(t, s, b, Login{Broker: b.URL(), Credentials: c}), b.URL())
	if r := b.last(t); r.Authorization != basicHeader(testUser, testPassword) {
		t.Errorf("fallback request = %+v, want Basic", r)
	}
}

func TestWrongPasswordGetsNoWarmCookie(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	mustScrape(t, wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword)), b.URL())
	_, err := scrape(t, wrap(t, s, b, basicLogin(b.URL(), testUser, "wrong-password")), b.URL())
	if reasonOf(err) != ReasonAuth {
		t.Errorf("error = %v, want auth", err)
	}
	if r := b.last(t); r.Cookie != "" || r.Authorization != basicHeader(testUser, "wrong-password") {
		t.Errorf("request with the wrong password = %+v, want its own Basic login and no cookie", r)
	}
	mustScrape(t, wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword)), b.URL())
	if r := b.last(t); r.Cookie != cookieOf(1) || b.loginCount() != 1 {
		t.Errorf("right password after the refusal = %+v, logins %d; want the warm cookie", r, b.loginCount())
	}
}

func TestCredentialsNeverShareSession(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	users := [][2]string{{testUser, testPassword}, {otherUser, otherPassword}}
	var wantUsers []string
	for range 3 {
		for _, u := range users {
			mustScrape(t, wrap(t, s, b, basicLogin(b.URL(), u[0], u[1])), b.URL())
			wantUsers = append(wantUsers, u[0])
		}
	}
	for i, r := range b.seen() {
		if r.User != wantUsers[i] {
			t.Errorf("request %d served as %q, want %q", i, r.User, wantUsers[i])
		}
	}
	if b.loginCount() != 2 || s.sessions() != 2 {
		t.Errorf("logins %d, sessions %d; want 2, 2", b.loginCount(), s.sessions())
	}
}

func TestRedirectToOtherOriginCarriesNoCredentials(t *testing.T) {
	for _, tc := range []struct {
		name  string
		creds Credentials
		warm  bool
	}{
		{"login", Credentials{Username: testUser, Password: NewSecret(testPassword)}, false},
		{"stored session", Credentials{Username: testUser, Password: NewSecret(testPassword)}, true},
		{"session token", Credentials{SessionToken: NewSecret(testSessionToken)}, false},
		{"bearer", Credentials{BearerToken: NewSecret(testBearer), IDToken: NewSecret(testIDToken)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := newFakeBroker(t) // another origin: same host, other port
			b := newFakeBroker(t)
			s, _, _ := newTestStore(t, Options{})
			rt := wrap(t, s, b, Login{Broker: b.URL(), Credentials: tc.creds})
			if tc.warm {
				mustScrape(t, rt, b.URL())
			}
			b.set(func(b *fakeBroker) { b.redirectTo = other.URL() })
			_, _ = scrape(t, rt, b.URL())
			if r := other.last(t); r.Authorization != "" || r.Cookie != "" || r.Body != testRPC {
				t.Errorf("redirected request = %+v, want no credentials and the body", r)
			}
			if r := b.last(t); r.Authorization == "" && r.Cookie == "" {
				t.Errorf("request to the broker = %+v, want its login", r)
			}
		})
	}
}

func TestOtherOriginLosesCallerCredentials(t *testing.T) {
	var got http.Header
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		got = r.Header
		return reply(r, http.StatusOK, ""), nil
	})
	s, _, _ := newTestStore(t, Options{})
	rt, err := s.Wrap(base, basicLogin("https://broker.example:943", testUser, testPassword))
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"http://broker.example:943/SEMP", "https://broker.example/SEMP",
		"https://evil.broker.example:943/SEMP"} {
		req := newRequest(t, t.Context(), u)
		req.Header.Set("Authorization", "Basic caller-set")
		req.Header.Set("Cookie", "Session=caller-set")
		req.Header.Set("X-Kept", "yes")
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if got.Get("Authorization") != "" || got.Get("Cookie") != "" || got.Get("X-Kept") != "yes" {
			t.Errorf("%s: headers sent = %v, want no Authorization or Cookie", u, got)
		}
		if req.Header.Get("Authorization") != "Basic caller-set" {
			t.Errorf("%s: the caller's request was changed", u)
		}
	}
	plain := newRequest(t, t.Context(), "https://other.example/SEMP")
	resp, err := rt.RoundTrip(plain)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.Request != plain {
		t.Error("a foreign request without credentials was copied; want it passed as is")
	}
}

func TestRequestNotMutated(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	for i := range 2 { // a login, then a stored session
		req := newRequest(t, t.Context(), b.URL()+"/SEMP")
		req.Header.Set("Content-Type", "text/xml")
		body := req.Body
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if len(req.Header) != 1 || req.Header.Get("Content-Type") != "text/xml" || req.Body != body {
			t.Errorf("request %d changed: headers %v", i, req.Header)
		}
	}
}

func TestRequestWithoutHeaderMap(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	u, _ := url.Parse(b.URL() + "/SEMP")
	req := (&http.Request{Method: http.MethodGet, URL: u}).WithContext(t.Context())
	resp, err := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword)).RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if req.Header != nil || resp.StatusCode != http.StatusOK {
		t.Errorf("status %d, caller header %v; want 200 and the caller's nil header kept", resp.StatusCode,
			req.Header)
	}
}

func TestBodyReplay(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(req *http.Request)
		wantErr string
	}{
		{"no body", func(req *http.Request) {
			req.Body, req.GetBody, req.ContentLength, req.Method = nil, nil, 0, http.MethodGet
		}, ""},
		{"empty body", func(req *http.Request) { req.Body, req.GetBody, req.ContentLength = http.NoBody, nil, 0 }, ""},
		{"no GetBody", func(req *http.Request) { req.GetBody = nil }, "cannot be sent again"},
		{"GetBody fails", func(req *http.Request) {
			req.GetBody = func() (io.ReadCloser, error) { return nil, errors.New("gone") }
		}, "gone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newFakeBroker(t)
			s, _, _ := newTestStore(t, Options{})
			rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
			mustScrape(t, rt, b.URL())
			b.dropSessions()
			req := newRequest(t, t.Context(), b.URL()+"/SEMP")
			tc.prepare(req)
			resp, err := rt.RoundTrip(req)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				_ = resp.Body.Close()
				if r := b.last(t); r.Authorization == "" || resp.StatusCode != http.StatusOK {
					t.Errorf("retry = %+v, status %d; want a login", r, resp.StatusCode)
				}
				return
			}
			if reasonOf(err) != ReasonAuth || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want auth with %q", err, tc.wantErr)
			}
		})
	}
}

func TestUnusedBodyIsClosed(t *testing.T) {
	s, _, _ := newTestStore(t, Options{})
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("the broker was called")
		return nil, errors.New("unexpected")
	})
	rt, err := s.Wrap(base, Login{Broker: "https://broker:943",
		Credentials: Credentials{BearerSource: failingSource{}}})
	if err != nil {
		t.Fatal(err)
	}
	req := newRequest(t, t.Context(), "https://broker:943/SEMP")
	body := &closeTracker{Reader: strings.NewReader(testRPC)}
	req.Body = body
	if _, err := rt.RoundTrip(req); reasonOf(err) != ReasonAuth || !strings.Contains(err.Error(), "no bearer token") {
		t.Errorf("error = %v, want auth: no bearer token", err)
	}
	if !body.isClosed() {
		t.Error("the request body was not closed")
	}
}

// failingSource is a token source that cannot supply a token.
type failingSource struct{}

func (failingSource) Token(context.Context) (Secret, error) {
	return Secret{}, errors.New("token store unavailable")
}

// fixedSource supplies a fixed token.
type fixedSource string

func (f fixedSource) Token(context.Context) (Secret, error) {
	return NewSecret(string(f)), nil
}

func TestBearerSourceWithInvalidToken(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, Login{Broker: b.URL(), Credentials: Credentials{BearerSource: fixedSource("bad token")}})
	if _, err := scrape(t, rt, b.URL()); reasonOf(err) != ReasonAuth || !strings.Contains(err.Error(), "RFC 6750") {
		t.Errorf("error = %v, want auth: not an RFC 6750 token", err)
	}
	if len(b.seen()) != 0 {
		t.Error("the broker was called with an invalid token")
	}
}

func TestBaseErrorsPassThrough(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	s, _, _ := newTestStore(t, Options{})
	for _, c := range []Credentials{
		{Username: testUser, Password: NewSecret(testPassword)},
		{SessionToken: NewSecret(testSessionToken)},
		{BearerToken: NewSecret(testBearer)},
	} {
		rt, err := s.Wrap(http.DefaultTransport, Login{Broker: down.URL, Credentials: c})
		if err != nil {
			t.Fatal(err)
		}
		_, err = scrape(t, rt, down.URL)
		var e *Error
		if err == nil || errors.As(err, &e) {
			t.Errorf("%v: error = %v, want the base error as is", c, err)
		}
	}
	if s.logins[loginError].Load() != 1 {
		t.Errorf("error logins = %d, want 1", s.logins[loginError].Load())
	}
}

func TestOtherStatusesPassThrough(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	b.set(func(b *fakeBroker) { b.status = http.StatusInternalServerError })
	if status, err := scrape(t, rt, b.URL()); err != nil || status != http.StatusInternalServerError {
		t.Errorf("scrape = %d, %v; want the 500 as is", status, err)
	}
	if s.logins[loginError].Load() != 1 || s.sessions() != 0 {
		t.Errorf("error logins %d, sessions %d; want 1, 0", s.logins[loginError].Load(), s.sessions())
	}
}

func TestReissuedBasicCookieIsFollowed(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	mustScrape(t, rt, b.URL())
	b.set(func(b *fakeBroker) { b.reissue = true })
	mustScrape(t, rt, b.URL()) // sends cookie 1, gets cookie 2
	mustScrape(t, rt, b.URL())
	if r := b.last(t); r.Cookie != cookieOf(2) || b.loginCount() != 1 {
		t.Errorf("request = %+v, logins %d; want cookie 2 and one login", r, b.loginCount())
	}
}

func TestStoredSessionRefusedTwice(t *testing.T) {
	// Another scrape stores a new cookie while this one's cookie is refused; that one is refused too: auth after two
	// sends, without a third.
	var sends int
	var s *Store
	var key string
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sends++
		if sends == 1 {
			s.put(key, kindBasic, "", testUser, "newerCookie")
		}
		return reply(r, http.StatusUnauthorized, ""), nil
	})
	s, _, _ = newTestStore(t, Options{})
	rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
	if err != nil {
		t.Fatal(err)
	}
	key = rt.(*transport).methods[0].(*basicMethod).key
	s.put(key, kindBasic, "", testUser, "olderCookie")
	_, err = rt.RoundTrip(newRequest(t, t.Context(), "http://broker:8080/SEMP"))
	if reasonOf(err) != ReasonAuth || sends != 2 || s.sessions() != 0 {
		t.Errorf("error %v, sends %d, sessions %d; want auth, 2, 0", err, sends, s.sessions())
	}
}

// TestWaitersShareTheLogin runs in a synctest bubble: the test plays the leader of a login and decides how it ends
// once the request is blocked waiting for it.
func TestWaitersShareTheLogin(t *testing.T) {
	for _, tc := range []struct {
		name      string
		result    loginResult
		cookie    string // stored by the leader before it ends
		cancel    bool   // cancel the waiting request instead
		reason    string
		wantSends []string // login headers the broker gets after the leader ends
	}{
		{"leader refused", loginRejected, "", false, ReasonAuth, nil},
		{"no free session", loginNoSession, "", false, ReasonNoSession, nil},
		{"leader stored a cookie", loginOK, "leaderCookie", false, "", []string{"Session=leaderCookie"}},
		{"leader failed", loginError, "", false, "", []string{basicHeader(testUser, testPassword)}},
		{"request cancelled", loginOK, "", true, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s, _, _ := newTestStore(t, Options{})
				var mu sync.Mutex
				var sends []string
				base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					mu.Lock()
					defer mu.Unlock()
					sends = append(sends, r.Header.Get("Authorization")+r.Header.Get("Cookie"))
					return reply(r, http.StatusOK, "waiterCookie"), nil
				})
				rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
				if err != nil {
					t.Fatal(err)
				}
				key := rt.(*transport).methods[0].(*basicMethod).key
				f, leader := mustLead(t, s, key)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan error, 1)
				go func() {
					resp, err := rt.RoundTrip(newRequest(t, ctx, "http://broker:8080/SEMP"))
					if err == nil {
						_ = resp.Body.Close()
					}
					done <- err
				}()
				synctest.Wait() // the request waits for the login
				if !leader {
					t.Fatal("the test is not the leader")
				}
				if tc.cancel {
					cancel()
				} else {
					if tc.cookie != "" {
						s.put(key, kindBasic, "", testUser, tc.cookie)
					}
					s.endLogin(key, f, tc.result)
				}
				err = <-done
				switch {
				case tc.cancel:
					if !errors.Is(err, context.Canceled) {
						t.Errorf("error = %v, want context.Canceled", err)
					}
				case reasonOf(err) != tc.reason:
					t.Errorf("error = %v (reason %q), want reason %q", err, reasonOf(err), tc.reason)
				}
				if !slices.Equal(sends, tc.wantSends) {
					t.Errorf("sends = %q, want %q", sends, tc.wantSends)
				}
				if tc.cancel {
					s.endLogin(key, f, loginError)
				}
			})
		})
	}
}

func TestWaiterLogsInAfterMaxWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, _ := newTestStore(t, Options{})
		var sends int
		base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			sends++
			return reply(r, http.StatusOK, "ownCookie"), nil
		})
		rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
		if err != nil {
			t.Fatal(err)
		}
		key := rt.(*transport).methods[0].(*basicMethod).key
		f, _ := mustLead(t, s, key)
		done := make(chan error, 1)
		go func() {
			_, err := rt.RoundTrip(newRequest(t, context.Background(), "http://broker:8080/SEMP"))
			done <- err
		}()
		for range maxLoginWaits {
			synctest.Wait()
			// Another login takes over before this one ends, so the request finds a login in progress again.
			s.mu.Lock()
			next := &flight{done: make(chan struct{})}
			s.flights[key] = next
			s.mu.Unlock()
			f.result = loginError
			close(f.done)
			f = next
		}
		if err := <-done; err != nil || sends != 1 {
			t.Errorf("error %v, sends %d; want a login of its own", err, sends)
		}
		s.endLogin(key, f, loginError)
	})
}

func mustLead(t *testing.T, s *Store, key string) (*flight, bool) {
	t.Helper()
	_, found, f, leader := s.acquire(key)
	if found {
		t.Fatal("the store has an entry")
	}
	return f, leader
}

func TestWrapRefuses(t *testing.T) {
	s, _, _ := newTestStore(t, Options{})
	login := basicLogin("https://broker:943", testUser, testPassword)
	if _, err := (*Store)(nil).Wrap(http.DefaultTransport, login); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("nil store: error = %v, want a setup error", err)
	}
	if _, err := s.Wrap(nil, login); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("nil base: error = %v, want a setup error", err)
	}
	for _, broker := range []string{"", "broker:943", "ftp://broker", "https://", "https://user:pw@broker:943",
		"https://broker:943/%zz", "https://broker:943/a?x=1", "https://broker:943/a?", "https://broker:943/a#frag",
		"https://" + testUser + ":" + testPassword + "@broker:943/a", "https://" + testPassword + "@broker:943"} {
		login.Broker = broker
		_, err := s.Wrap(http.DefaultTransport, login)
		var fe *FieldError
		if !errors.Is(err, ErrInvalid) || !errors.As(err, &fe) || fe.Field != "broker address" {
			t.Errorf("broker %q: error = %v, want a broker address FieldError", broker, err)
		}
		if err != nil {
			assertNoSecret(t, "error", err.Error())
			assertNoSecret(t, "error", fmt.Sprintf("%+v", err))
		}
	}
}

func TestOriginOf(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"https://Broker.Example/SEMP", "https://broker.example:443"},
		{"http://broker:80", "http://broker:80"},
		{"http://broker", "http://broker:80"},
		{"https://[::1]:943/x", "https://[::1]:943"},
		{"ws://broker", "ws://broker:"},
	} {
		u, err := url.Parse(tc.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := originOf(u); got != tc.want {
			t.Errorf("originOf(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestStoredSessionSendFails(t *testing.T) {
	down := errors.New("connection reset")
	sends := 0
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if sends++; sends == 1 {
			return reply(r, http.StatusOK, "storedCookie"), nil
		}
		return nil, down
	})
	s, _, _ := newTestStore(t, Options{})
	rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []error{nil, down} {
		resp, err := rt.RoundTrip(newRequest(t, t.Context(), "http://broker:8080/SEMP"))
		if err == nil {
			_ = resp.Body.Close()
		}
		if err != want {
			t.Errorf("request %d: error = %v, want %v as is", i, err, want)
		}
	}
	if s.sessions() != 1 {
		t.Errorf("sessions = %d, want the cookie kept after a transport error", s.sessions())
	}
}

// TestNoSecretInLogsOrErrors runs the failing and the successful paths with one debug logger and checks that no
// password, Basic value, token or cookie reaches the log or an error text.
func TestNoSecretInLogsOrErrors(t *testing.T) {
	b := newFakeBroker(t)
	b.set(func(b *fakeBroker) { b.bearers["Bearer "+testBearer] = true })
	s, clock, logs := newTestStore(t, Options{MaxSessions: 1, IdleTimeout: time.Minute})
	var errs []error
	try := func(login Login) {
		rt := wrap(t, s, b, login)
		if _, err := scrape(t, rt, b.URL()); err != nil {
			errs = append(errs, err)
		}
	}
	right := basicLogin(b.URL(), testUser, testPassword)
	try(right)
	try(right)
	b.dropSessions()
	try(right)                                                  // refused cookie, new login
	try(basicLogin(b.URL(), testUser, "wrong-Secret-password")) // refused login
	try(basicLogin(b.URL(), otherUser, otherPassword))          // evicts the first by size
	clock.Advance(2 * time.Minute)                              // and by idle time
	try(right)
	try(Login{Broker: b.URL(), Credentials: Credentials{SessionToken: NewSecret(testSessionToken),
		BearerToken: NewSecret("expired-Secret-token"), IDToken: NewSecret(testIDToken), Issuer: testIssuer,
		Username: thirdUser, Password: NewSecret("wrong-" + thirdPassword)}})
	b.set(func(b *fakeBroker) { b.noCookie = true })
	try(basicLogin(b.URL(), thirdUser, thirdPassword))
	b.set(func(b *fakeBroker) { b.status = statusNoSession })
	try(right)
	for _, bad := range []Credentials{
		{SessionToken: NewSecret(testSessionToken + ";")},
		{BearerToken: NewSecret(testBearer + " ")},
		{BearerToken: NewSecret(testBearer), IDToken: NewSecret(testIDToken + "/")},
		{Username: testUser + "\n", Password: NewSecret(testPassword)},
	} {
		if _, err := s.Wrap(b.srv.Client().Transport, Login{Broker: b.URL(), Credentials: bad}); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) != 7 {
		t.Errorf("errors = %d, want 7: %v", len(errs), errs)
	}
	for _, err := range errs {
		assertNoSecret(t, "error", err.Error())
		assertNoSecret(t, "error", fmt.Sprintf("%+v", err))
	}
	for _, s := range []string{"wrong-Secret-password", "expired-Secret-token", "wrong-" + thirdPassword} {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log holds %q", s)
		}
	}
	assertNoSecret(t, "log", logs.String())
	if !strings.Contains(logs.String(), "SEMP session stored") {
		t.Errorf("the debug log is empty; the check proves nothing:\n%s", logs)
	}
}

// TestPanickingLoginEndsItsFlight: a login that panics (a recover higher up keeps the process alive) must not
// leave its flight open; the next request logs in and the store holds no flight.
func TestPanickingLoginEndsItsFlight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _, _ := newTestStore(t, Options{})
		sends := 0
		base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if sends++; sends == 1 {
				panic("broken transport")
			}
			return reply(r, http.StatusOK, "afterPanic"), nil
		})
		rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer func() {
				if recover() == nil {
					t.Error("the panic did not reach the caller")
				}
			}()
			_, _ = rt.RoundTrip(newRequest(t, context.Background(), "http://broker:8080/SEMP"))
		}()
		s.mu.Lock()
		open := len(s.flights)
		s.mu.Unlock()
		if open != 0 {
			t.Fatalf("flights after the panic = %d, want 0", open)
		}
		done := make(chan error, 1)
		go func() {
			resp, err := rt.RoundTrip(newRequest(t, context.Background(), "http://broker:8080/SEMP"))
			if err == nil {
				_ = resp.Body.Close()
			}
			done <- err
		}()
		synctest.Wait() // a request stuck behind an open flight would still wait here
		select {
		case err := <-done:
			if err != nil || sends != 2 || s.sessions() != 1 {
				t.Errorf("error %v, sends %d, sessions %d; want a normal login", err, sends, s.sessions())
			}
		default:
			t.Fatal("the request after the panic is waiting for the flight of the panicked login")
		}
	})
}

// TestLoginWithoutA2xxIsNotAccepted: a redirect or an error status is no accepted login; no cookie and no "broker
// sends no cookie" entry is stored, and the login counts as an error.
func TestLoginWithoutA2xxIsNotAccepted(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusNotModified, http.StatusInternalServerError} {
		for _, cookie := range []string{"", "refusedCookie"} {
			t.Run(fmt.Sprintf("%d/cookie=%t", status, cookie != ""), func(t *testing.T) {
				s, _, logs := newTestStore(t, Options{})
				base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return reply(r, status, cookie), nil
				})
				rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
				if err != nil {
					t.Fatal(err)
				}
				resp, err := rt.RoundTrip(newRequest(t, t.Context(), "http://broker:8080/SEMP"))
				if err != nil {
					t.Fatal(err)
				}
				_ = resp.Body.Close()
				if resp.StatusCode != status {
					t.Errorf("status = %d, want the reply passed through", resp.StatusCode)
				}
				if n := len(s.entries); n != 0 {
					t.Errorf("store entries = %d, want none", n)
				}
				if s.logins[loginError].Load() != 1 || s.logins[loginNoCookie].Load() != 0 ||
					s.logins[loginOK].Load() != 0 {
					t.Errorf("logins error %d, no_cookie %d, ok %d; want 1, 0, 0", s.logins[loginError].Load(),
						s.logins[loginNoCookie].Load(), s.logins[loginOK].Load())
				}
				if strings.Contains(logs.String(), "without a SEMP session cookie") {
					t.Errorf("a non-2xx reply was logged as a broker that sends no cookie:\n%s", logs)
				}
			})
		}
	}
}

// TestCookieOfNon2xxIsNotFollowed: a cookie in a non-2xx reply to a request that carried a session is not stored.
func TestCookieOfNon2xxIsNotFollowed(t *testing.T) {
	s, _, _ := newTestStore(t, Options{})
	sends := 0
	base := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if sends++; sends == 1 {
			return reply(r, http.StatusOK, "stored"), nil
		}
		return reply(r, http.StatusInternalServerError, "fromError"), nil
	})
	rt, err := s.Wrap(base, basicLogin("http://broker:8080", testUser, testPassword))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		resp, err := rt.RoundTrip(newRequest(t, t.Context(), "http://broker:8080/SEMP"))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	key := rt.(*transport).methods[0].(*basicMethod).key
	if c, _ := s.lookup(key); c != "stored" {
		t.Errorf("stored cookie = %q, want the one of the 2xx reply", c)
	}
}

// TestBrokerPathsAreSeparate: two paths on one gateway get a login and a cookie each; a path with and without a
// trailing slash share one entry.
func TestBrokerPathsAreSeparate(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	a, c := b.URL()+"/broker-a", b.URL()+"/broker-b"
	rtA := wrap(t, s, b, basicLogin(a, testUser, testPassword))
	rtB := wrap(t, s, b, basicLogin(c, testUser, testPassword))
	mustScrape(t, rtA, b.URL())
	mustScrape(t, rtB, b.URL())
	if b.loginCount() != 2 || s.sessions() != 2 {
		t.Fatalf("logins %d, sessions %d; want 2, 2", b.loginCount(), s.sessions())
	}
	mustScrape(t, rtA, b.URL())
	mustScrape(t, rtB, b.URL())
	if reqs := b.seen(); reqs[2].Cookie != cookieOf(1) || reqs[3].Cookie != cookieOf(2) {
		t.Errorf("cookies %q, %q; want one per path", reqs[2].Cookie, reqs[3].Cookie)
	}
	for _, same := range []string{a + "/", a + "//", b.URL() + "/x/../broker-a"} {
		mustScrape(t, wrap(t, s, b, basicLogin(same, testUser, testPassword)), b.URL())
	}
	if b.loginCount() != 2 || s.sessions() != 2 {
		t.Errorf("after the same path spelled three ways: logins %d, sessions %d; want 2, 2", b.loginCount(),
			s.sessions())
	}
}

func TestBrokerScope(t *testing.T) {
	for _, tc := range []struct{ in, origin, scope string }{
		{"https://Broker.Example", "https://broker.example:443", "https://broker.example:443"},
		{"https://broker/", "https://broker:443", "https://broker:443"},
		{"https://gw/broker-a", "https://gw:443", "https://gw:443/broker-a"},
		{"https://gw/broker-a/", "https://gw:443", "https://gw:443/broker-a"},
		{"http://GW:80/a/./b/../c//", "http://gw:80", "http://gw:80/a/c"},
		{"https://gw/Broker-A", "https://gw:443", "https://gw:443/Broker-A"},
	} {
		origin, scope, ok := brokerScope(tc.in)
		if !ok || origin != tc.origin || scope != tc.scope {
			t.Errorf("brokerScope(%q) = %q, %q, %v; want %q, %q", tc.in, origin, scope, ok, tc.origin, tc.scope)
		}
	}
}
