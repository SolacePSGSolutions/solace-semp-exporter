package brokerauth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestTokenFileIsReadAgainWhenItChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	writeFile(t, path, "fileTokenOne\n")
	src, err := NewTokenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b := newFakeBroker(t)
	b.set(func(b *fakeBroker) {
		for _, tok := range []string{"fileTokenOne", "fileTokenTwo", "fileTokenThree3"} {
			b.bearers["Bearer "+tok] = true
		}
	})
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, Login{Broker: b.URL(), Credentials: Credentials{BearerSource: src}})
	steps := []struct {
		change func()
		want   string
	}{
		{func() {}, "fileTokenOne"},
		{func() {}, "fileTokenOne"},
		{func() { // replaced by another file, as a secret mount does
			writeFile(t, filepath.Join(dir, "next"), "fileTokenTwo")
			if err := os.Rename(filepath.Join(dir, "next"), path); err != nil {
				t.Fatal(err)
			}
		}, "fileTokenTwo"},
		{func() { // rewritten in place
			writeFile(t, path, "  fileTokenThree3  \n")
			future := time.Now().Add(time.Hour)
			if err := os.Chtimes(path, future, future); err != nil {
				t.Fatal(err)
			}
		}, "fileTokenThree3"},
	}
	for i, step := range steps {
		step.change()
		mustScrape(t, rt, b.URL())
		if r := b.last(t); r.Authorization != "Bearer "+step.want {
			t.Errorf("step %d: Authorization = %q, want the token %s", i, r.Authorization, step.want)
		}
	}
	writeFile(t, path, "not a token!")
	if _, err := scrape(t, rt, b.URL()); reasonOf(err) != ReasonAuth || !strings.Contains(err.Error(), "RFC 6750") {
		t.Errorf("invalid file: error = %v, want auth", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := scrape(t, rt, b.URL()); reasonOf(err) != ReasonAuth || !strings.Contains(err.Error(), "no bearer token") {
		t.Errorf("removed file: error = %v, want auth", err)
	}
}

func TestNewTokenFileRefuses(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"empty":    "\n",
		"invalid":  "two tokens",
		"too long": strings.Repeat("a", maxTokenFileBytes+1),
	} {
		path := filepath.Join(dir, strings.ReplaceAll(name, " ", "-"))
		writeFile(t, path, content)
		if _, err := NewTokenFile(path); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want ErrInvalid", name, err)
		}
	}
	for name, path := range map[string]string{"missing": filepath.Join(dir, "missing"), "directory": dir} {
		var fe *FieldError
		if _, err := NewTokenFile(path); !errors.As(err, &fe) || fe.Field != "bearer token file" {
			t.Errorf("%s: error = %v, want a bearer token file FieldError", name, err)
		}
	}
	if os.Geteuid() != 0 {
		path := filepath.Join(dir, "unreadable")
		writeFile(t, path, "token")
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := NewTokenFile(path); !errors.Is(err, os.ErrPermission) {
			t.Errorf("unreadable: error = %v, want a permission error", err)
		}
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// tokenEndpoint is a fake OAuth2 token endpoint for the client credentials grant.
type tokenEndpoint struct {
	srv *httptest.Server

	mu        sync.Mutex
	fetches   int
	expiresIn int    // seconds; 0 leaves expires_in out
	token     string // when set, returned instead of oauthToken<n>
	refuse    bool
}

func newTokenEndpoint(t *testing.T) *tokenEndpoint {
	t.Helper()
	e := &tokenEndpoint{expiresIn: 3600}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		id, secret, ok := r.BasicAuth()
		if e.refuse || !ok || id != "exporter" || secret != testClientSecret ||
			r.FormValue("grant_type") != "client_credentials" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client","error_description":"echo ` + testClientSecret + `"}`))
			return
		}
		e.fetches++
		tok := map[string]any{"access_token": e.token, "token_type": "Bearer"}
		if e.token == "" {
			tok["access_token"] = "oauthToken" + string(rune('0'+e.fetches))
		}
		if e.expiresIn > 0 {
			tok["expires_in"] = e.expiresIn
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(tok)
	}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *tokenEndpoint) set(f func(e *tokenEndpoint)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f(e)
}

func (e *tokenEndpoint) fetchCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.fetches
}

func newOAuth2(t *testing.T, e *tokenEndpoint, clock *fakeClock, client *http.Client) *OAuth2Source {
	t.Helper()
	src, err := NewOAuth2Source(OAuth2Config{ClientID: "exporter", ClientSecret: NewSecret(testClientSecret),
		TokenURL: e.srv.URL + "/token", Scopes: []string{"semp"}, Client: client, Now: clock.Now})
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestOAuth2TokenCachedAndRefreshed(t *testing.T) {
	e := newTokenEndpoint(t)
	b := newFakeBroker(t)
	b.set(func(b *fakeBroker) {
		for _, tok := range []string{"oauthToken1", "oauthToken2", "oauthToken3"} {
			b.bearers["Bearer "+tok] = true
		}
	})
	s, clock, _ := newTestStore(t, Options{})
	src := newOAuth2(t, e, clock, e.srv.Client())
	login := Login{Broker: b.URL(), Credentials: Credentials{BearerSource: src}}
	steps := []struct {
		advance time.Duration
		token   string
		fetches int
	}{
		{0, "oauthToken1", 1},
		{30 * time.Minute, "oauthToken1", 1}, // cached
		{26 * time.Minute, "oauthToken2", 2}, // within 5 minutes of the expiry
		{0, "oauthToken2", 2},
	}
	for i, step := range steps {
		clock.Advance(step.advance)
		mustScrape(t, wrap(t, s, b, login), b.URL())
		if r := b.last(t); r.Authorization != "Bearer "+step.token || e.fetchCount() != step.fetches {
			t.Errorf("step %d: Authorization %q, fetches %d; want %s, %d", i, r.Authorization, e.fetchCount(),
				step.token, step.fetches)
		}
	}
	// The broker refuses the cached token: no retry, but the next scrape fetches a new one.
	b.set(func(b *fakeBroker) { delete(b.bearers, "Bearer oauthToken2") })
	if _, err := scrape(t, wrap(t, s, b, login), b.URL()); reasonOf(err) != ReasonAuth || e.fetchCount() != 2 {
		t.Errorf("refused token: error %v, fetches %d; want auth, 2", err, e.fetchCount())
	}
	mustScrape(t, wrap(t, s, b, login), b.URL())
	if r := b.last(t); r.Authorization != "Bearer oauthToken3" {
		t.Errorf("after the refusal: Authorization %q, want a new token", r.Authorization)
	}
	src.invalidate("not the cached token")
	if tok, err := src.Token(t.Context()); err != nil || tok.value != "oauthToken3" {
		t.Errorf("Token = %v, %v; want the cached token kept", tok, err)
	}
}

func TestOAuth2TokenWithoutExpiry(t *testing.T) {
	e := newTokenEndpoint(t)
	e.set(func(e *tokenEndpoint) { e.expiresIn = 0 })
	clock := &fakeClock{now: time.Now()}
	src := newOAuth2(t, e, clock, nil) // the default client
	for range 2 {
		if tok, err := src.Token(t.Context()); err != nil || tok.value != "oauthToken1" {
			t.Fatalf("Token = %q, %v", tok.value, err)
		}
		clock.Advance(1000 * time.Hour)
	}
	if e.fetchCount() != 1 {
		t.Errorf("fetches = %d, want 1: a token without an expiry is kept", e.fetchCount())
	}
}

func TestOAuth2Failures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		prepare func(e *tokenEndpoint)
		want    []string
	}{
		{"refused", func(e *tokenEndpoint) { e.refuse = true }, []string{"HTTP 401", `"invalid_client"`,
			"check the client id"}},
		{"invalid token", func(e *tokenEndpoint) { e.token = "not valid!" }, []string{"not an RFC 6750"}},
		{"unreachable", func(e *tokenEndpoint) { e.srv.Close() }, []string{"oauth2 token request failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTokenEndpoint(t)
			e.set(tc.prepare)
			b := newFakeBroker(t)
			s, clock, logs := newTestStore(t, Options{})
			login := Login{Broker: b.URL(), Credentials: Credentials{BearerSource: newOAuth2(t, e, clock, nil)}}
			_, err := scrape(t, wrap(t, s, b, login), b.URL())
			if reasonOf(err) != ReasonAuth {
				t.Errorf("reason = %q, want auth", reasonOf(err))
			}
			for _, w := range tc.want {
				if err == nil || !strings.Contains(err.Error(), w) {
					t.Errorf("error %v lacks %q", err, w)
				}
			}
			assertNoSecret(t, "error", err.Error())
			assertNoSecret(t, "log", logs.String())
			if len(b.seen()) != 0 {
				t.Error("the broker was called without a token")
			}
		})
	}
}

func TestOAuth2ErrorText(t *testing.T) {
	err := oauth2Error(&oauth2.RetrieveError{ErrorCode: strings.Repeat("x", 100), Body: []byte(testClientSecret)})
	want := `oauth2 token endpoint answered HTTP 0 with error "` + strings.Repeat("x", maxErrorCodeBytes) + `"`
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("error = %q, want prefix %q", err, want)
	}
	if err := oauth2Error(&oauth2.RetrieveError{Response: &http.Response{StatusCode: 400}}); !strings.HasPrefix(
		err.Error(), "oauth2 token endpoint answered HTTP 400;") {
		t.Errorf("error = %q", err)
	}
}

func TestNewOAuth2SourceRefuses(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cfg   OAuth2Config
		field string
	}{
		{"no client id", OAuth2Config{TokenURL: "https://idp/token"}, "oauth2 client id"},
		{"control char", OAuth2Config{ClientID: "a\tb", TokenURL: "https://idp/token"}, "oauth2 client id"},
		{"no URL", OAuth2Config{ClientID: "a"}, "oauth2 token URL"},
		{"bad scheme", OAuth2Config{ClientID: "a", TokenURL: "ftp://idp/token"}, "oauth2 token URL"},
		{"bad URL", OAuth2Config{ClientID: "a", TokenURL: "https://idp/%zz"}, "oauth2 token URL"},
	} {
		var fe *FieldError
		if _, err := NewOAuth2Source(tc.cfg); !errors.As(err, &fe) || fe.Field != tc.field ||
			!errors.Is(err, ErrInvalid) {
			t.Errorf("%s: error = %v, want a FieldError for %q", tc.name, err, tc.field)
		}
	}
	if src, err := NewOAuth2Source(OAuth2Config{ClientID: "a", TokenURL: "https://idp/token"}); err != nil ||
		src.now == nil {
		t.Errorf("NewOAuth2Source = %v, %v", src, err)
	}
}

// TestOAuth2RefreshMargin: the margin is the shorter of 5 minutes and half the token's lifetime.
func TestOAuth2RefreshMargin(t *testing.T) {
	for _, tc := range []struct {
		name      string
		expiresIn int
		advance   time.Duration // after the first fetch
		fetches   int
	}{
		{"300 s token, first half", 300, 149 * time.Second, 1},
		{"300 s token, second half", 300, 151 * time.Second, 2},
		{"60 s token, first half", 60, 29 * time.Second, 1},
		{"1 h token, before the 5 minute margin", 3600, 54 * time.Minute, 1},
		{"1 h token, within the 5 minute margin", 3600, 56 * time.Minute, 2},
		{"10 minute token keeps 5 minutes", 600, 301 * time.Second, 2},
		{"token without expiry", 0, 1000 * time.Hour, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTokenEndpoint(t)
			e.set(func(e *tokenEndpoint) { e.expiresIn = tc.expiresIn })
			clock := &fakeClock{now: time.Now()}
			src := newOAuth2(t, e, clock, e.srv.Client())
			if _, err := src.Token(t.Context()); err != nil {
				t.Fatal(err)
			}
			clock.Advance(tc.advance)
			if _, err := src.Token(t.Context()); err != nil {
				t.Fatal(err)
			}
			if e.fetchCount() != tc.fetches {
				t.Errorf("fetches = %d, want %d", e.fetchCount(), tc.fetches)
			}
		})
	}
}
