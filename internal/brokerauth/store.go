package brokerauth

import (
	"cmp"
	"container/list"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Defaults of Options.
const (
	DefaultMaxSessions = 1000             // broker and login pairs; a software broker has 50 to 150 SEMP sessions
	DefaultIdleTimeout = 10 * time.Minute // below the broker's default SEMP idle timeout of 15 minutes
)

// maxLoginWaits bounds how many logins of other scrapes one request waits for before it logs in itself.
const maxLoginWaits = 3

// Kinds of store entry, part of the key.
const (
	kindBasic   = "basic"         // a session the exporter opened with a user name and password
	kindSession = "session token" // the cookie a broker re-issued for a session token the user supplied
)

// Self-metric names.
const (
	metricSessions = "solace_exporter_semp_sessions"
	metricLogins   = "solace_exporter_semp_logins_total"
	metricReuse    = "solace_exporter_semp_session_reuse_total"
)

// loginResult is the outcome of a request sent with a user name and password, the label of metricLogins.
type loginResult int

const (
	loginOK        loginResult = iota // the broker accepted it with a 2xx (and set a session cookie when reuse is on)
	loginNoCookie                     // a 2xx without a session cookie: the broker sends none (before 10.26)
	loginRejected                     // HTTP 401
	loginNoSession                    // HTTP 529
	loginError                        // no reply, or any other status that is not 2xx
	numLoginResults
)

func (r loginResult) label() string {
	switch r {
	case loginOK:
		return "ok"
	case loginNoCookie:
		return "no_cookie"
	case loginRejected:
		return "rejected"
	case loginNoSession:
		return "no_session"
	}
	return "error"
}

// Options configures a Store. The zero value selects every default.
type Options struct {
	// MaxSessions is the most entries kept; the least recently used goes first. 0: DefaultMaxSessions.
	MaxSessions int
	// IdleTimeout forgets an entry unused this long; keep it below the broker's idle timeout. 0: DefaultIdleTimeout.
	IdleTimeout time.Duration
	Logger      *slog.Logger     // nil: no log
	Now         func() time.Time // clock; nil: time.Now
}

// Store keeps the SEMP session cookies of the process, per broker and login, and implements prometheus.Collector for
// its self-metrics. One Store serves every broker and both flows; it is safe for concurrent use.
//
// The key of a basic login is the broker scope (origin and base path), the user name and an HMAC-SHA256 of the
// password under a random per-process key, so the password is not kept in the key and a wrong password never
// matches a warm session.
// Forgetting an entry only forgets the cookie: SEMP v1 cannot end a session, which ends at the broker's idle timeout.
type Store struct {
	digestKey  []byte
	maxEntries int
	idle       time.Duration
	now        func() time.Time
	log        *slog.Logger

	mu      sync.Mutex
	lru     *list.List               // of *entry, the most recently used first
	entries map[string]*list.Element // by key
	flights map[string]*flight       // logins in progress, by key

	logins [numLoginResults]atomic.Uint64
	reuses atomic.Uint64

	sessionsDesc, loginsDesc, reuseDesc *prometheus.Desc
}

type entry struct {
	key, kind, broker, user string // broker, kind and user name only for the log
	cookie                  string // the Session cookie; "" when the broker answered the login without one
	lastUsed                time.Time
}

// flight is a login in progress; the requests with the same key wait for it instead of logging in too.
type flight struct {
	done   chan struct{}
	result loginResult // set before done is closed
}

// NewStore returns an empty store. Build one per process and pass it to every Wrap.
func NewStore(opts Options) (*Store, error) {
	if opts.MaxSessions < 0 || opts.IdleTimeout < 0 {
		return nil, fmt.Errorf("brokerauth: session store: max sessions %d and idle timeout %s must not be negative; "+
			"0 selects the default", opts.MaxSessions, opts.IdleTimeout)
	}
	s := &Store{
		digestKey:  []byte(rand.Text()),
		maxEntries: cmp.Or(opts.MaxSessions, DefaultMaxSessions),
		idle:       cmp.Or(opts.IdleTimeout, DefaultIdleTimeout),
		now:        opts.Now,
		log:        opts.Logger,
		lru:        list.New(),
		entries:    make(map[string]*list.Element),
		flights:    make(map[string]*flight),
		sessionsDesc: prometheus.NewDesc(metricSessions,
			"SEMP session cookies the exporter holds for reuse, one per broker and login.", nil, nil),
		loginsDesc: prometheus.NewDesc(metricLogins,
			"Requests sent with a user name and password, each opening a SEMP session on the broker, by result: ok, "+
				"no_cookie (2xx without a session cookie), rejected (401), no_session (529), error (no reply or "+
				"any other status that is not 2xx).", []string{"result"}, nil),
		reuseDesc: prometheus.NewDesc(metricReuse,
			"Requests sent with a stored SEMP session cookie instead of a user name and password.", nil, nil),
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	return s, nil
}

// key returns the store key of a login: broker scope (origin and base path), kind, user name and a keyed digest of
// the secret.
func (s *Store) key(scope, kind, user, secret string) string {
	mac := hmac.New(sha256.New, s.digestKey)
	mac.Write([]byte(secret))
	return scope + "\x00" + kind + "\x00" + user + "\x00" + hex.EncodeToString(mac.Sum(nil))
}

// lookup returns the cookie stored under key and marks it used. A found entry without a cookie is a broker that
// answered the login without one.
func (s *Store) lookup(key string) (cookie string, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.useLocked(key)
}

func (s *Store) useLocked(key string) (string, bool) {
	now := s.now()
	s.expireLocked(now)
	el, ok := s.entries[key]
	if !ok {
		return "", false
	}
	e := el.Value.(*entry)
	e.lastUsed = now
	s.lru.MoveToFront(el)
	return e.cookie, true
}

// acquire returns the entry under key like lookup. Without one it returns the login in progress for key to wait
// for, or starts one and makes the caller its leader, who must call endLogin.
func (s *Store) acquire(key string) (cookie string, found bool, f *flight, leader bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cookie, found := s.useLocked(key); found {
		return cookie, true, nil, false
	}
	if f, ok := s.flights[key]; ok {
		return "", false, f, false
	}
	f = &flight{done: make(chan struct{})}
	s.flights[key] = f
	return "", false, f, true
}

// endLogin ends the login started by acquire and wakes its waiters.
func (s *Store) endLogin(key string, f *flight, r loginResult) {
	s.mu.Lock()
	delete(s.flights, key)
	s.mu.Unlock()
	f.result = r
	close(f.done)
}

// put stores cookie under key, or the absence of one when cookie is "".
func (s *Store) put(key, kind, broker, user, cookie string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if el, ok := s.entries[key]; ok {
		e := el.Value.(*entry)
		if e.cookie != cookie {
			s.logStored(e, cookie)
		}
		e.cookie, e.lastUsed = cookie, now
		s.lru.MoveToFront(el)
		return
	}
	e := &entry{key: key, kind: kind, broker: broker, user: user, cookie: cookie, lastUsed: now}
	s.entries[key] = s.lru.PushFront(e)
	s.logStored(e, cookie)
	for s.lru.Len() > s.maxEntries {
		s.removeLocked(s.lru.Back(), "the store is full")
	}
}

func (s *Store) logStored(e *entry, cookie string) {
	if cookie == "" {
		s.log.Info("broker answered a login without a SEMP session cookie; sending the user name and password "+
			"on every request", "broker", e.broker, "user", e.user)
		return
	}
	s.log.Debug("SEMP session stored", "broker", e.broker, "login", e.kind, "user", e.user)
}

// forget removes the entry under key if it still holds cookie.
func (s *Store) forget(key, cookie string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if el, ok := s.entries[key]; ok && el.Value.(*entry).cookie == cookie {
		s.removeLocked(el, "the broker refused it")
	}
}

// expireLocked forgets the entries unused for the idle timeout; they sit at the back of the list.
func (s *Store) expireLocked(now time.Time) {
	for el := s.lru.Back(); el != nil && now.Sub(el.Value.(*entry).lastUsed) >= s.idle; el = s.lru.Back() {
		s.removeLocked(el, "idle")
	}
}

func (s *Store) removeLocked(el *list.Element, why string) {
	e := s.lru.Remove(el).(*entry)
	delete(s.entries, e.key)
	s.log.Debug("SEMP session forgotten; the broker ends it at its idle timeout", "broker", e.broker,
		"login", e.kind, "user", e.user, "why", why)
}

// sessions returns the number of stored cookies.
func (s *Store) sessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expireLocked(s.now())
	n := 0
	for el := s.lru.Front(); el != nil; el = el.Next() {
		if el.Value.(*entry).cookie != "" {
			n++
		}
	}
	return n
}

// Describe implements prometheus.Collector.
func (s *Store) Describe(ch chan<- *prometheus.Desc) {
	ch <- s.sessionsDesc
	ch <- s.loginsDesc
	ch <- s.reuseDesc
}

// Collect implements prometheus.Collector.
func (s *Store) Collect(ch chan<- prometheus.Metric) {
	ch <- prometheus.MustNewConstMetric(s.sessionsDesc, prometheus.GaugeValue, float64(s.sessions()))
	for r := range numLoginResults {
		ch <- prometheus.MustNewConstMetric(s.loginsDesc, prometheus.CounterValue, float64(s.logins[r].Load()),
			r.label())
	}
	ch <- prometheus.MustNewConstMetric(s.reuseDesc, prometheus.CounterValue, float64(s.reuses.Load()))
}
