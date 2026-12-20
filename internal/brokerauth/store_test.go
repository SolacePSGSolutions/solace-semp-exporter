package brokerauth

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestNewStoreRefusesNegativeBounds(t *testing.T) {
	for _, opts := range []Options{{MaxSessions: -1}, {IdleTimeout: -time.Second}} {
		if _, err := NewStore(opts); err == nil {
			t.Errorf("NewStore(%+v) = nil error", opts)
		}
	}
	s, err := NewStore(Options{})
	if err != nil || s.maxEntries != DefaultMaxSessions || s.idle != DefaultIdleTimeout || s.now == nil ||
		s.log == nil {
		t.Errorf("defaults: %v, max %d, idle %s", err, s.maxEntries, s.idle)
	}
}

func TestEvictionBySize(t *testing.T) {
	b := newFakeBroker(t)
	s, _, logs := newTestStore(t, Options{MaxSessions: 2})
	users := [][2]string{{testUser, testPassword}, {otherUser, otherPassword}, {thirdUser, thirdPassword}}
	for _, u := range users {
		mustScrape(t, wrap(t, s, b, basicLogin(b.URL(), u[0], u[1])), b.URL())
	}
	if s.sessions() != 2 || !strings.Contains(logs.String(), "the store is full") {
		t.Errorf("sessions = %d, want 2 after the third login, and a log line", s.sessions())
	}
	// The least recently used login was forgotten; the two others still hit.
	for _, u := range []([2]string){users[2], users[1], users[0]} {
		mustScrape(t, wrap(t, s, b, basicLogin(b.URL(), u[0], u[1])), b.URL())
	}
	if got := b.loginCount(); got != 4 {
		t.Errorf("logins = %d, want 4: three, then the forgotten one again", got)
	}
}

func TestEvictionByIdleTime(t *testing.T) {
	b := newFakeBroker(t)
	s, clock, logs := newTestStore(t, Options{IdleTimeout: time.Minute})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	mustScrape(t, rt, b.URL())
	clock.Advance(45 * time.Second)
	mustScrape(t, rt, b.URL()) // a use keeps the entry
	clock.Advance(45 * time.Second)
	mustScrape(t, rt, b.URL())
	if got := b.loginCount(); got != 1 {
		t.Errorf("logins = %d, want 1 while used within the idle timeout", got)
	}
	clock.Advance(time.Minute)
	if s.sessions() != 0 || !strings.Contains(logs.String(), "why=idle") {
		t.Errorf("sessions = %d, want 0 after the idle timeout, and a log line", s.sessions())
	}
	mustScrape(t, rt, b.URL())
	if r := b.last(t); r.Authorization == "" || b.loginCount() != 2 {
		t.Errorf("request after the idle timeout = %+v, want a new login", r)
	}
}

func TestStoreMetrics(t *testing.T) {
	b := newFakeBroker(t)
	s, _, _ := newTestStore(t, Options{})
	rt := wrap(t, s, b, basicLogin(b.URL(), testUser, testPassword))
	for range 3 {
		mustScrape(t, rt, b.URL())
	}
	_, _ = scrape(t, wrap(t, s, b, basicLogin(b.URL(), testUser, "wrong-password")), b.URL())
	want := `
# HELP solace_exporter_semp_logins_total Requests sent with a user name and password, each opening a SEMP session on the broker, by result: ok, no_cookie (2xx without a session cookie), rejected (401), no_session (529), error (no reply or any other status that is not 2xx).
# TYPE solace_exporter_semp_logins_total counter
solace_exporter_semp_logins_total{result="error"} 0
solace_exporter_semp_logins_total{result="no_cookie"} 0
solace_exporter_semp_logins_total{result="no_session"} 0
solace_exporter_semp_logins_total{result="ok"} 1
solace_exporter_semp_logins_total{result="rejected"} 1
# HELP solace_exporter_semp_session_reuse_total Requests sent with a stored SEMP session cookie instead of a user name and password.
# TYPE solace_exporter_semp_session_reuse_total counter
solace_exporter_semp_session_reuse_total 2
# HELP solace_exporter_semp_sessions SEMP session cookies the exporter holds for reuse, one per broker and login.
# TYPE solace_exporter_semp_sessions gauge
solace_exporter_semp_sessions 1
`
	if err := testutil.CollectAndCompare(s, strings.NewReader(want)); err != nil {
		t.Error(err)
	}
	if problems, err := testutil.CollectAndLint(s); err != nil || len(problems) != 0 {
		t.Errorf("lint: %v %v", problems, err)
	}
}

func TestStoreForgetsOnlyTheRefusedCookie(t *testing.T) {
	s, _, _ := newTestStore(t, Options{})
	key := s.key("https://b:443", kindBasic, testUser, testPassword)
	s.put(key, kindBasic, "https://b:443", testUser, "first")
	s.put(key, kindBasic, "https://b:443", testUser, "second")
	s.put(key, kindBasic, "https://b:443", testUser, "second")
	s.forget(key, "first") // another request's refusal of an older cookie
	if c, found := s.lookup(key); !found || c != "second" {
		t.Errorf("lookup = %q, %v; want the newer cookie", c, found)
	}
	s.forget(key, "second")
	if _, found := s.lookup(key); found {
		t.Error("the refused cookie is still stored")
	}
}

func TestStoreKeys(t *testing.T) {
	s, _, _ := newTestStore(t, Options{})
	other, _, _ := newTestStore(t, Options{})
	k := s.key("https://b:443", kindBasic, testUser, testPassword)
	for name, k2 := range map[string]string{
		"other password": s.key("https://b:443", kindBasic, testUser, otherPassword),
		"other user":     s.key("https://b:443", kindBasic, otherUser, testPassword),
		"other broker":   s.key("https://c:443", kindBasic, testUser, testPassword),
		"other kind":     s.key("https://b:443", kindSession, testUser, testPassword),
		"other process":  other.key("https://b:443", kindBasic, testUser, testPassword),
	} {
		if k == k2 {
			t.Errorf("%s: same key", name)
		}
	}
	if k != s.key("https://b:443", kindBasic, testUser, testPassword) {
		t.Error("the key is not stable")
	}
	assertNoSecret(t, "store key", k)
}
