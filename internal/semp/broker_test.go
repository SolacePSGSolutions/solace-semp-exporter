package semp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"solace_semp_exporter/internal/brokerauth"
)

func TestNormalizeBrokerURL(t *testing.T) {
	tests := []struct {
		in, want, err string
	}{
		{"http://Broker:8080", "http://broker:8080", ""},
		{" https://broker.example:1943/ ", "https://broker.example:1943", ""},
		{"http://broker:80", "http://broker:80", ""}, // a default port is kept as given
		{"http://broker", "http://broker", ""},       // and not added
		// The path is kept, as today's <scrapeURI>/SEMP: brokers behind one gateway are distinct.
		{"https://broker/SEMP", "https://broker/SEMP", ""},
		{"https://GW/broker-a/", "https://gw/broker-a", ""},
		{"https://gw//broker-a/./x/../", "https://gw/broker-a", ""},
		{"https://gw/Broker-A", "https://gw/Broker-A", ""},
		{"http://broker/a%2Fb", "http://broker/a%2Fb", ""},
		{"ftp://broker", "", `scheme "ftp" must be http or https`},
		{"http://", "", "no host"},
		{"http:broker", "", "no host"},
		{"broker:8080", "", "must be http or https"},
		{"http://u:" + testSecret + "@broker", "", "holds credentials"},
		{"http://u:" + testSecret + "@broker:bad", "", "holds credentials"},
		{"http://u:12/" + testSecret + "@broker", "", "holds credentials"},
		{"https://gw/broker?token=" + testSecret, "", "query or a fragment"},
		{"https://gw/broker#" + testSecret, "", "query or a fragment"},
		{"http://bro\x7fker", "", "not valid: net/url: invalid control character in URL"},
		{"http://[::1", "", "not valid"},
	}
	for _, tt := range tests {
		got, err := normalizeBrokerURL(tt.in)
		if (err == nil) != (tt.err == "") || (err != nil && !strings.Contains(err.Error(), tt.err)) || got != tt.want {
			t.Errorf("%q: %q, %v; want %q, error %q", tt.in, got, err, tt.want, tt.err)
		}
		if err != nil && (strings.Contains(err.Error(), testSecret) || strings.Contains(err.Error(), strings.TrimSpace(tt.in))) {
			t.Errorf("%q: error quotes the URL or leaks the password: %v", tt.in, err)
		}
		if err != nil && !strings.Contains(err.Error(), "scheme://host[:port][/path]") {
			t.Errorf("%q: error does not say what a broker URL looks like: %v", tt.in, err)
		}
	}
	if _, err := NewBrokerRegistry(BrokerRegistryOptions{}).Client("ftp://x", ClientOptions{}); err == nil {
		t.Error("registry accepted a bad URL")
	}
}

func TestRegistrySharesOneTransportPerBroker(t *testing.T) {
	reg := NewBrokerRegistry(BrokerRegistryOptions{})
	defer reg.Close()
	a1 := mustClient(t, reg, "http://a:1", ClientOptions{})
	a2 := mustClient(t, reg, "HTTP://A:1/", ClientOptions{Timeout: time.Second})
	b := mustClient(t, reg, "http://b:1", ClientOptions{})
	gwA := mustClient(t, reg, "https://gw/broker-a", ClientOptions{})
	gwB := mustClient(t, reg, "https://gw/broker-b/", ClientOptions{})
	if a1.broker != a2.broker || a1.broker.limit != a2.broker.limit || a1.broker.refs != 2 {
		t.Error("the same broker got two entries")
	}
	if a1.broker == b.broker || gwA.broker == gwB.broker || gwA.broker.limit == gwB.broker.limit || reg.Len() != 4 {
		t.Errorf("distinct brokers share an entry, or Len %d", reg.Len())
	}
	if a1.Broker().URL() != "http://a:1" || gwB.Broker().URL() != "https://gw/broker-b" {
		t.Errorf("URLs %q %q", a1.Broker().URL(), gwB.Broker().URL())
	}
	// The clients of one broker share the base transport, the connection limit and the defaults.
	if a1.client.Transport != a1.broker.Base() || a1.timeout != DefaultRequestTimeout || a2.timeout != time.Second {
		t.Error("client does not use the shared transport or timeout")
	}
	if tr := a1.broker.base; !tr.TLSClientConfig.InsecureSkipVerify || tr.Proxy != nil || tr.MaxIdleConnsPerHost != DefaultParallelRequests {
		t.Errorf("transport settings: %+v", tr)
	}
}

func TestRegistryClientWrap(t *testing.T) {
	reg := NewBrokerRegistry(BrokerRegistryOptions{MaxBrokers: 1})
	defer reg.Close()
	var seen string
	refused := errors.New("refused login value")
	_, err := reg.Client("http://a/gw", ClientOptions{Wrap: func(b *Broker) (http.RoundTripper, error) {
		seen = b.URL()
		return nil, refused
	}})
	if !errors.Is(err, refused) || seen != "http://a/gw" || !strings.Contains(err.Error(), "http://a/gw") {
		t.Errorf("Wrap error %v, broker %q", err, seen)
	}
	// The failed Client released its reference: another broker can take the only place.
	nilRT := mustClient(t, reg, "http://b", ClientOptions{Wrap: func(*Broker) (http.RoundTripper, error) { return nil, nil }})
	if nilRT.client.Transport != nilRT.broker.Base() {
		t.Error("a nil RoundTripper does not fall back to the base transport")
	}
}

func TestRegistryEviction(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	reg := NewBrokerRegistry(BrokerRegistryOptions{MaxBrokers: 2, IdleTime: time.Hour, Now: func() time.Time { return now }})
	defer reg.Close()
	use := func(u string) *Broker {
		t.Helper()
		c := mustClient(t, reg, u, ClientOptions{})
		c.Close()
		return c.broker
	}
	a := use("http://a")
	now = now.Add(time.Minute)
	use("http://b")
	now = now.Add(time.Minute)
	if use("http://a") != a { // a is now the most recently used
		t.Fatal("a was replaced")
	}
	now = now.Add(time.Minute)
	use("http://c") // at the limit: b is the longest idle
	if _, ok := reg.brokers["http://b"]; ok || reg.Len() != 2 {
		t.Errorf("size eviction kept b: %v", reg.brokers)
	}
	// Idle eviction: after IdleTime every unused broker goes on the next lookup.
	now = now.Add(2 * time.Hour)
	use("http://d")
	if reg.Len() != 1 {
		t.Errorf("idle eviction: Len %d", reg.Len())
	}
	reg.Close()
	if reg.Len() != 0 {
		t.Error("Close left brokers")
	}
}

func TestRegistryKeepsABrokerHeldAcrossMoreBrokersThanTheLimit(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	reg := NewBrokerRegistry(BrokerRegistryOptions{MaxBrokers: 2, IdleTime: time.Hour, Now: func() time.Time { return now }})
	defer reg.Close()
	held := mustClient(t, reg, "http://a", ClientOptions{}) // a scrape holds a across its commands
	for i := range 5 {
		now = now.Add(time.Minute)
		other := mustClient(t, reg, fmt.Sprintf("http://b%d", i), ClientOptions{})
		other.Close()
	}
	now = now.Add(2 * time.Hour) // idle by time as well
	again := mustClient(t, reg, "http://a", ClientOptions{})
	if again.broker != held.broker || again.broker.limit != held.broker.limit || reg.brokers["http://a"] != held.broker {
		t.Error("a concurrent scrape got a second entry for a broker in use")
	}
	// With every place held, a new broker is refused, not squeezed in.
	other := mustClient(t, reg, "http://b", ClientOptions{})
	if _, err := reg.Client("http://c", ClientOptions{}); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Errorf("all held: %v", err)
	}
	held.Close()
	held.Close() // idempotent: the other client's reference stays
	if held.broker.refs != 1 {
		t.Fatalf("refs %d after a double Close, want 1", held.broker.refs)
	}
	again.Close()
	other.Close()
	now = now.Add(2 * time.Hour)
	mustClient(t, reg, "http://c", ClientOptions{})
	if _, ok := reg.brokers["http://a"]; ok || reg.Len() != 1 {
		t.Errorf("a was kept after its last client closed: %v", reg.brokers)
	}
}

func TestRegistryKeepsABrokerWithARequestInFlight(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer srv.Close()
	now := time.Now()
	reg := NewBrokerRegistry(BrokerRegistryOptions{MaxBrokers: 1, IdleTime: time.Minute, Now: func() time.Time { return now }})
	defer reg.Close()
	cl := mustClient(t, reg, srv.URL, ClientOptions{})
	body, err := cl.Post(context.Background(), []byte("<rpc/>"))
	if err != nil {
		t.Fatal(err)
	}
	cl.Close()               // closed with a body still open
	now = now.Add(time.Hour) // idle by time, but a request is in flight
	if _, err := reg.Client("http://other", ClientOptions{}); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Errorf("a busy broker was evicted or no error: %v", err)
	}
	_ = body.Close()
	if _, err := reg.Client("http://other", ClientOptions{}); err != nil {
		t.Errorf("after the body was closed: %v", err)
	}
}

func TestPostRequestAsSent(t *testing.T) {
	var method, path, ctype, body string
	var getBody atomic.Bool
	handler := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		method, path, ctype, body = r.Method, r.URL.Path, r.Header.Get("Content-Type"), string(b)
		_, _ = io.WriteString(w, "<ok/>")
	}
	cl, _ := testBroker(t, BrokerRegistryOptions{}, handler)
	cl.client.Transport = &checkGetBody{next: cl.client.Transport, seen: &getBody}
	rc, err := cl.Post(context.Background(), []byte("<rpc><show><version/></show></rpc>"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	_ = rc.Close() // closing twice is harmless
	if err != nil || string(got) != "<ok/>" {
		t.Fatalf("reply %q, %v", got, err)
	}
	if method != http.MethodPost || path != "/SEMP" || ctype != "application/xml" ||
		body != "<rpc><show><version/></show></rpc>" || !getBody.Load() {
		t.Errorf("sent %s %s %q %q, GetBody %v", method, path, ctype, body, getBody.Load())
	}

	// A broker behind a gateway path: the request goes to <path>/SEMP, as today.
	srv := httptest.NewServer(http.HandlerFunc(handler))
	defer srv.Close()
	reg := NewBrokerRegistry(BrokerRegistryOptions{})
	defer reg.Close()
	rc, err = mustClient(t, reg, srv.URL+"/gw/broker-a/", ClientOptions{}).Post(context.Background(), []byte("<rpc/>"))
	if err != nil {
		t.Fatal(err)
	}
	_ = rc.Close()
	if path != "/gw/broker-a/SEMP" {
		t.Errorf("posted to %s", path)
	}
}

// checkGetBody records that a request carries GetBody (brokerauth replays the body on a 401) and that it replays.
type checkGetBody struct {
	next http.RoundTripper
	seen *atomic.Bool
}

func (c *checkGetBody) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.GetBody != nil {
		if rc, err := req.GetBody(); err == nil {
			b, _ := io.ReadAll(rc)
			c.seen.Store(strings.HasPrefix(string(b), "<rpc>"))
		}
	}
	return c.next.RoundTrip(req)
}

func TestPostAcceptsEvery2xxAsAReply(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusNoContent} {
		cl, cc := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) })
		rc, err := cl.Post(context.Background(), []byte("<rpc/>"))
		if err != nil {
			t.Fatalf("%d: %v", status, err)
		}
		if b, err := io.ReadAll(rc); err != nil || len(b) != 0 {
			t.Errorf("%d: %q, %v", status, b, err)
		}
		_ = rc.Close()
		if cc.opened.Load() != cc.closed.Load() {
			t.Errorf("%d: body not closed", status)
		}
	}
}

func TestPostErrors(t *testing.T) {
	long := strings.Repeat("x", 3000)
	tests := []struct {
		name    string
		handler http.HandlerFunc
		reason  string
		status  int
		want    []string
		absent  []string
	}{
		{"500 with a long body", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
			_, _ = io.WriteString(w, long)
		}, ReasonHTTP, 500, []string{"HTTP 500", `"` + long[:maxErrorBodyBytes] + `" (cut)`, "check the broker's SEMP service"}, nil},
		{"500 with a short body", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
			_, _ = io.WriteString(w, "bad \"thing\"\n")
		}, ReasonHTTP, 500, []string{`"bad \"thing\"\n"`}, nil},
		{"404", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }, ReasonHTTP, 404, []string{"HTTP 404"}, nil},
		{"401", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }, ReasonAuth, 401, []string{"HTTP 401", "credentials"}, nil},
		{"529", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(529) }, ReasonNoSession, 529, []string{"HTTP 529", "SEMP session"}, nil},
		{"redirect is not followed and names its target", func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/SEMP" {
				t.Errorf("followed the redirect to %s", r.URL.Path)
			}
			http.Redirect(w, r, "/elsewhere/SEMP?token="+testSecret, http.StatusFound)
		}, ReasonHTTP, 302, []string{"HTTP 302", `/elsewhere/SEMP"`, "set the broker URL to the final address"},
			[]string{"token", "check the broker's SEMP service"}},
		{"redirect to another host with user info", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://u:"+testSecret+"@other.example:943/semp-gw/SEMP#frag")
			w.WriteHeader(http.StatusMovedPermanently)
		}, ReasonHTTP, 301, []string{`a redirect to "https://other.example:943/semp-gw/SEMP"`}, []string{"frag", "u:"}},
		{"redirect without a Location", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTemporaryRedirect) },
			ReasonHTTP, 307, []string{"HTTP 307", "without a Location"}, nil},
		{"error body cut short by the broker", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", "100")
			w.WriteHeader(500)
			_, _ = io.WriteString(w, "partial")
		}, ReasonHTTP, 500, []string{"HTTP 500", `body ""`}, nil},
	}
	for _, tt := range tests {
		cl, cc := testBroker(t, BrokerRegistryOptions{}, tt.handler)
		cc.header = "Basic " + testSecret
		rc, err := cl.Post(context.Background(), []byte("<rpc/>"))
		if rc != nil {
			t.Errorf("%s: got a body with an error", tt.name)
		}
		wantReason(t, err, tt.reason, tt.want...)
		for _, a := range tt.absent {
			if strings.Contains(err.Error(), a) {
				t.Errorf("%s: %q holds %q", tt.name, err, a)
			}
		}
		be := brokerError(t, err)
		wantSummary := fmt.Sprintf("HTTP status %d (%s)", tt.status, http.StatusText(tt.status))
		if !be.BrokerLevel() || be.Status() != tt.status || be.Summary() != wantSummary {
			t.Errorf("%s: broker-level %v, status %d, summary %q; want %q", tt.name, be.BrokerLevel(), be.Status(), be.Summary(), wantSummary)
		}
		if cc.opened.Load() != cc.closed.Load() {
			t.Errorf("%s: %d bodies opened, %d closed", tt.name, cc.opened.Load(), cc.closed.Load())
		}
	}
}

func TestPostTransportErrors(t *testing.T) {
	// A closed port: nothing listens.
	srv := httptest.NewServer(http.NotFoundHandler())
	reg := NewBrokerRegistry(BrokerRegistryOptions{})
	defer reg.Close()
	cl := mustClient(t, reg, srv.URL, ClientOptions{})
	srv.Close()
	_, err := cl.Post(context.Background(), []byte("<rpc/>"))
	wantReason(t, err, ReasonUnreachable, srv.URL, "check the broker URL")
	be := brokerError(t, err)
	if !be.BrokerLevel() || be.Status() != 0 || !strings.HasPrefix(be.Summary(), `Post "`+srv.URL+`/SEMP": `) {
		t.Errorf("closed port: broker-level %v, status %d, summary %q", be.BrokerLevel(), be.Status(), be.Summary())
	}

	// A connection that dies before a response.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
	}))
	defer dead.Close()
	_, err = mustClient(t, reg, dead.URL, ClientOptions{}).Post(context.Background(), []byte("<rpc/>"))
	wantReason(t, err, ReasonUnreachable)
	if be := brokerError(t, err); !be.BrokerLevel() || !strings.HasPrefix(be.Summary(), `Post "`+dead.URL+`/SEMP": `) {
		t.Errorf("dead connection: %v %q", be.BrokerLevel(), be.Summary())
	}

	// The RoundTripper's own reason is kept and wrapped, never replaced.
	for _, reason := range []string{ReasonAuth, ReasonNoSession, "other"} {
		cause := &reasonErr{reason}
		_, err = mustClient(t, reg, dead.URL, ClientOptions{Wrap: wrapWith(failingRT{err: cause})}).Post(context.Background(), []byte("<rpc/>"))
		wantReason(t, err, reason)
		if be := brokerError(t, err); !errors.Is(err, cause) || !be.BrokerLevel() {
			t.Errorf("reason %s: cause lost in %v", reason, err)
		}
	}

	// A refused login of brokerauth carries the status of the reply: it reads as that status, as today.
	for _, tt := range []struct {
		status int
		reason string
		want   string
	}{
		{401, ReasonAuth, "HTTP status 401 (Unauthorized)"},
		{529, ReasonNoSession, "HTTP status 529 ()"},
		{0, ReasonUnreachable, `Post "` + dead.URL + `/SEMP": broker http://x: no bearer token`},
	} {
		cause := &brokerauth.Error{Broker: "http://x", Status: tt.status, Msg: "no bearer token"}
		_, err = mustClient(t, reg, dead.URL, ClientOptions{Wrap: wrapWith(failingRT{err: cause})}).Post(context.Background(), []byte("<rpc/>"))
		wantReason(t, err, tt.reason)
		if be := brokerError(t, err); be.Status() != tt.status || be.Summary() != tt.want || !be.BrokerLevel() || !errors.Is(err, cause) {
			t.Errorf("brokerauth status %d: status %d, summary %q, broker-level %v", tt.status, be.Status(), be.Summary(), be.BrokerLevel())
		}
	}

	// A timeout out of the RoundTripper is a timeout, and broker-level: no response came.
	_, err = mustClient(t, reg, dead.URL, ClientOptions{Wrap: wrapWith(failingRT{err: context.DeadlineExceeded})}).Post(context.Background(), []byte("<rpc/>"))
	wantReason(t, err, ReasonTimeout, "raise the timeout")
	if !brokerError(t, err).BrokerLevel() {
		t.Error("a timeout before the response is not broker-level")
	}

	// A request that cannot be built.
	b := cl.broker
	broken := &BrokerClient{broker: &Broker{url: "://bad", limit: b.limit, now: time.Now}, client: &http.Client{}, timeout: time.Second}
	_, err = broken.Post(context.Background(), []byte("<rpc/>"))
	wantReason(t, err, ReasonUnreachable)
	if !brokerError(t, err).BrokerLevel() {
		t.Error("a request that cannot be built is not broker-level")
	}
}

func TestPostTimeouts(t *testing.T) {
	release := make(chan struct{})
	var requests atomic.Int64
	cl, cc := testBroker(t, BrokerRegistryOptions{RequestTimeout: 50 * time.Millisecond}, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("X-Mode") == "" {
			select { // no answer within the timeout
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		w.(http.Flusher).Flush()
		_, _ = io.WriteString(w, "<partial")
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	t.Cleanup(func() { close(release) }) // runs before the server closes, which waits for its handlers
	// No response in time: broker-level.
	_, err := cl.Post(context.Background(), []byte("<rpc/>"))
	wantReason(t, err, ReasonTimeout)
	if be := brokerError(t, err); !be.BrokerLevel() || !strings.Contains(be.Summary(), "context deadline exceeded") {
		t.Errorf("no response: broker-level %v, summary %q", be.BrokerLevel(), be.Summary())
	}

	// A body that stalls: the timeout covers reading it, and it is not broker-level.
	cl.client.Transport = &headerRT{next: cl.client.Transport, key: "X-Mode", value: "stall"}
	rc, err := cl.Post(context.Background(), []byte("<rpc/>"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.ReadAll(rc)
	_ = rc.Close()
	wantReason(t, err, ReasonTimeout, "reading the reply")
	if brokerError(t, err).BrokerLevel() {
		t.Error("a timeout while reading the body is broker-level")
	}
	if cc.opened.Load() != cc.closed.Load() {
		t.Errorf("%d bodies opened, %d closed", cc.opened.Load(), cc.closed.Load())
	}

	// A context that is already cancelled never reaches the broker, and the slot is not taken.
	before := requests.Load()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = cl.Post(ctx, []byte("<rpc/>"))
	wantReason(t, err, ReasonTimeout, "waiting for a free connection")
	if brokerError(t, err).BrokerLevel() {
		t.Error("waiting for a slot is broker-level")
	}
	if requests.Load() != before {
		t.Errorf("a cancelled request reached the broker")
	}
	if !cl.broker.limit.TryAcquire(DefaultParallelRequests) {
		t.Error("the cancelled request kept its connection slot")
	}
	cl.broker.limit.Release(DefaultParallelRequests)
}

type headerRT struct {
	next       http.RoundTripper
	key, value string
}

func (h *headerRT) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set(h.key, h.value)
	return h.next.RoundTrip(req)
}

func TestReplyBodyReadErrors(t *testing.T) {
	// A connection cut while the body is read: no reason, the caller reports a reply it could not read.
	cl, _ := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "<rpc-reply>")
	})
	rc, err := cl.Post(context.Background(), []byte("<rpc/>"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.ReadAll(rc)
	_ = rc.Close()
	var r reasoner
	if errors.As(err, &r) || !errors.Is(err, io.ErrUnexpectedEOF) || !strings.Contains(err.Error(), "reading the reply from "+cl.broker.url) {
		t.Errorf("cut body: %v", err)
	}

	// A read that fails because the request context ended, or with a network timeout, is a timeout.
	for _, tt := range []struct {
		name         string
		err          error
		cancelDuring bool
		want         string
	}{
		{"cancelled during the read", errors.New("use of closed connection"), true, "context canceled: use of closed connection"},
		{"network timeout", netTimeout{}, false, "i/o timeout"},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		fb := &failingBody{err: tt.err}
		if tt.cancelDuring {
			fb.during = cancel
		}
		body := &replyBody{body: fb, ctx: ctx, broker: "http://b", finish: func() {}}
		_, err := body.Read(make([]byte, 8))
		cancel()
		wantReason(t, err, ReasonTimeout, "reading the reply", tt.want)
		if brokerError(t, err).BrokerLevel() {
			t.Errorf("%s: broker-level", tt.name)
		}
	}
}

// failingBody is a reply body whose Read calls during, if set, and fails with err.
type failingBody struct {
	err    error
	during func()
}

func (f *failingBody) Read([]byte) (int, error) {
	if f.during != nil {
		f.during()
	}
	return 0, f.err
}

func (f *failingBody) Close() error { return nil }

// netTimeout is a net.Error that is a timeout.
type netTimeout struct{}

func (netTimeout) Error() string   { return "i/o timeout" }
func (netTimeout) Timeout() bool   { return true }
func (netTimeout) Temporary() bool { return true }

func TestLatchStopsTheRequestsOfTheScrape(t *testing.T) {
	var nilLatch *Latch
	nilLatch.close(&BrokerError{})
	if nilLatch.Err() != nil || nilLatch.notSent() != nil {
		t.Error("a nil latch is not open")
	}

	// One connection per broker: the first request fails with 401, the others of the scrape wait for the slot and are
	// not sent. The broker sees exactly one request.
	var requests atomic.Int64
	answer := make(chan struct{})
	cl, _ := testBroker(t, BrokerRegistryOptions{ParallelRequests: 1}, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		<-answer
		w.WriteHeader(http.StatusUnauthorized)
	})
	req, _ := testShowRequest(t)
	latch := &Latch{}
	opts := PageOptions{PageSize: testPageSize, Latch: latch}
	errs := make([]error, 4)
	var wg sync.WaitGroup
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = cl.Fetch(context.Background(), req, opts, readPage)
		}()
	}
	for requests.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // the other requests are waiting for the slot
	close(answer)
	wg.Wait()
	failed, notSent := 0, 0
	for _, err := range errs {
		var ns *NotSentError
		switch {
		case errors.As(err, &ns):
			notSent++
			wantReason(t, err, ReasonAuth, "not sent", "page 1")
			if !errors.Is(err, latch.Err()) || ns.Unwrap() != latch.Err() {
				t.Errorf("not-sent error does not unwrap to the failure: %v", err)
			}
		default:
			failed++
			wantReason(t, err, ReasonAuth, "HTTP 401")
		}
	}
	if failed != 1 || notSent != 3 || requests.Load() != 1 {
		t.Errorf("%d failed, %d not sent, %d requests; want 1, 3, 1", failed, notSent, requests.Load())
	}
	if be := latch.Err(); be == nil || be.Status() != http.StatusUnauthorized {
		t.Errorf("latch holds %v", be)
	}
	// A command that starts after the failure is not sent either, and does not wait for a slot.
	if !cl.broker.limit.TryAcquire(1) {
		t.Fatal("the slot was not freed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := cl.Fetch(ctx, req, opts, readPage)
	cl.broker.limit.Release(1)
	if !errors.As(err, new(*NotSentError)) || requests.Load() != 1 {
		t.Errorf("after the failure: %v, %d requests", err, requests.Load())
	}
	// A body read failure does not close a latch.
	open := &Latch{}
	stall, _ := testBroker(t, BrokerRegistryOptions{}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "<rpc-reply>")
	})
	if err := stall.Fetch(context.Background(), req, PageOptions{PageSize: testPageSize, Latch: open}, readPage); err == nil || open.Err() != nil {
		t.Errorf("cut body: %v, latch %v", err, open.Err())
	}
}

func TestConnectionLimit(t *testing.T) {
	var cur, peak atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := cur.Add(1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		cur.Add(-1)
		_, _ = io.WriteString(w, "<ok/>")
	}))
	defer srv.Close()
	reg := NewBrokerRegistry(BrokerRegistryOptions{ParallelRequests: 2, RequestTimeout: 10 * time.Second})
	defer reg.Close()
	newClient := func() *BrokerClient { return mustClient(t, reg, srv.URL, ClientOptions{}) }
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Clients of one broker share the limit.
			cl, err := reg.Client(srv.URL, ClientOptions{})
			if err != nil {
				t.Error(err)
				return
			}
			defer cl.Close()
			rc, err := cl.Post(context.Background(), []byte("<rpc/>"))
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = io.ReadAll(rc)
			_ = rc.Close()
		}()
	}
	wg.Wait()
	if peak.Load() != 2 {
		t.Errorf("peak concurrency %d, want 2", peak.Load())
	}

	// The slot is acquired with the context: a caller waiting for one stops at its deadline.
	hold, err := newClient().Post(context.Background(), []byte("<rpc/>"))
	if err != nil {
		t.Fatal(err)
	}
	hold2, err := newClient().Post(context.Background(), []byte("<rpc/>"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err = newClient().Post(ctx, []byte("<rpc/>"))
	wantReason(t, err, ReasonTimeout, "waiting for a free connection")
	_ = hold.Close()
	_ = hold2.Close()
}
