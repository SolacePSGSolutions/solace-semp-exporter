package collect

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"solace_semp_exporter/internal/brokerauth"
	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/flatten"
	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/showcmd"
)

const testSecret = "s3cretPassw0rd"

const testPageSize = 100

// The catalog and the engine are read-only and costly to build: the tests share one of each. A test that changes
// the catalog loads its own with catalog.Load.
var (
	sharedOnce    sync.Once
	sharedCatalog *catalog.Catalog
	sharedEngine  *showcmd.Engine
	sharedErr     error
)

func loadShared(t testing.TB) {
	t.Helper()
	sharedOnce.Do(func() {
		sharedCatalog, sharedErr = catalog.Load()
		if sharedErr == nil {
			sharedEngine, sharedErr = showcmd.NewEngine(sharedCatalog, nil)
		}
	})
	if sharedErr != nil {
		t.Fatal(sharedErr)
	}
}

func loadCatalog(t testing.TB) *catalog.Catalog {
	t.Helper()
	loadShared(t)
	return sharedCatalog
}

// resolve resolves a show value on the software platform.
func resolve(t testing.TB, show string) *showcmd.Request {
	t.Helper()
	loadShared(t)
	req, err := sharedEngine.ResolveString(show, catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// line resolves show into a line labeled with its canonical form.
func line(t testing.TB, show string) Line {
	t.Helper()
	req := resolve(t, show)
	return Line{Request: req, Label: req.Canonical()}
}

// syntheticReply returns the catalog-generated reply of a command (internal/flatten/testdata/synthetic).
func syntheticReply(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "flatten", "testdata", "synthetic", name+".xml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// capturedReply returns the first reply of a command in a file of test/data.
func capturedReply(t testing.TB, file, command string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "test", "data", file))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for {
		start := strings.Index(text, "<rpc-reply")
		end := strings.Index(text, "</rpc-reply>")
		if start < 0 || end < 0 {
			t.Fatalf("%s: no reply of %s", file, command)
		}
		end += len("</rpc-reply>")
		if reply := text[start:end]; regexp.MustCompile(`<show>\s*<` + command + `>`).MatchString(reply) {
			return reply
		}
		text = text[end:]
	}
}

// withCookie returns reply with a more-cookie in front of its execute-result.
func withCookie(reply, cookie string) string {
	return strings.Replace(reply, "<execute-result", "<more-cookie>"+cookie+"</more-cookie><execute-result", 1)
}

// pageCookie is the more-cookie of page n of client:stats: its first RPC with a cursor that differs per n.
func pageCookie(t testing.TB, req *showcmd.Request, n int) string {
	t.Helper()
	rpc, err := req.RPC(testPageSize)
	if err != nil {
		t.Fatal(err)
	}
	cursor := fmt.Sprintf("<following-client/><fc-vr-index>primary</fc-vr-index><fc-client-name>c%d</fc-client-name>"+
		"<fc-vpn-id>1</fc-vpn-id>", n)
	return strings.Replace(string(rpc), "<count/>", cursor+"<count/>", 1)
}

// failedReply is a reply whose execute-result is not ok.
func failedReply(command string) string {
	return `<rpc-reply><rpc><show><` + command + `/></show></rpc><execute-result code="fail" reason="not allowed"/></rpc-reply>`
}

// fakeBroker is an httptest SEMP broker that records its requests and the commands in flight.
type fakeBroker struct {
	t        *testing.T
	serve    func(w http.ResponseWriter, body string)
	mu       sync.Mutex
	bodies   []string
	inflight atomic.Int64
	maxFlt   atomic.Int64
	reg      *semp.BrokerRegistry
	url      string
	client   *semp.BrokerClient
}

// newBroker starts a fake broker and returns it with a client for it. The client adds an Authorization header with
// testSecret, as brokerauth would, so that tests can check that it never reaches a log or an error.
func newBroker(t *testing.T, serve func(w http.ResponseWriter, body string)) *fakeBroker {
	t.Helper()
	return newBrokerWith(t, semp.BrokerRegistryOptions{ParallelRequests: 8}, serve)
}

// newBrokerWith is newBroker with the given registry options.
func newBrokerWith(t *testing.T, opts semp.BrokerRegistryOptions, serve func(w http.ResponseWriter, body string)) *fakeBroker {
	t.Helper()
	fb := &fakeBroker{t: t, serve: serve}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		n := fb.inflight.Add(1)
		defer fb.inflight.Add(-1)
		for old := fb.maxFlt.Load(); n > old && !fb.maxFlt.CompareAndSwap(old, n); old = fb.maxFlt.Load() {
		}
		fb.mu.Lock()
		fb.bodies = append(fb.bodies, string(b))
		fb.mu.Unlock()
		fb.serve(w, string(b))
	}))
	t.Cleanup(srv.Close)
	fb.reg = semp.NewBrokerRegistry(opts)
	t.Cleanup(fb.reg.Close)
	fb.url = srv.URL
	fb.withClient(0, nil)
	return fb
}

// withTimeout makes the client's request timeout d; 0 is the registry default.
func (fb *fakeBroker) withTimeout(d time.Duration) {
	fb.withClient(d, nil)
}

// withClient replaces the client: request timeout d (0 for the registry default) and, when wrap is not nil, a
// RoundTripper of the test over the one that adds the Authorization header.
func (fb *fakeBroker) withClient(d time.Duration, wrap func(http.RoundTripper) http.RoundTripper) {
	fb.t.Helper()
	if fb.client != nil {
		fb.client.Close()
	}
	cl, err := fb.reg.Client(fb.url, semp.ClientOptions{Timeout: d, Wrap: func(b *semp.Broker) (http.RoundTripper, error) {
		var rt http.RoundTripper = authRT{next: b.Base()}
		if wrap != nil {
			rt = wrap(rt)
		}
		return rt, nil
	}})
	if err != nil {
		fb.t.Fatal(err)
	}
	fb.t.Cleanup(cl.Close)
	fb.client = cl
}

// emptyCatalog is a catalog without commands.
func emptyCatalog() *catalog.Catalog { return &catalog.Catalog{} }

type authRT struct{ next http.RoundTripper }

func (a authRT) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Basic "+testSecret)
	return a.next.RoundTrip(req)
}

// requests returns the number of requests the broker has seen.
func (fb *fakeBroker) requests() int {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return len(fb.bodies)
}

// byCommand serves replies by the command of the request.
func byCommand(replies map[string]string) func(http.ResponseWriter, string) {
	return func(w http.ResponseWriter, body string) {
		for command, reply := range replies {
			if strings.HasPrefix(body, "<rpc><show><"+command+">") || strings.HasPrefix(body, "<rpc><show><"+command+"/>") {
				_, _ = io.WriteString(w, reply)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	}
}

// reply serves one reply to every request.
func reply(text string) func(http.ResponseWriter, string) {
	return func(w http.ResponseWriter, _ string) { _, _ = io.WriteString(w, text) }
}

// status serves one HTTP status to every request.
func status(code int, body string) func(http.ResponseWriter, string) {
	return func(w http.ResponseWriter, _ string) {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}
}

// testCollector returns a Collector whose log goes to the returned buffer, at debug level.
func testCollector(t *testing.T) (*Collector, *Metrics, *syncBuffer) {
	t.Helper()
	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	m := NewMetrics()
	c, err := New(logger, NewPlanCache(loadCatalog(t)), m)
	if err != nil {
		t.Fatal(err)
	}
	return c, m, logs
}

// syncBuffer is a bytes.Buffer safe for concurrent use.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// runAll runs lines and returns the results by line index.
func runAll(t *testing.T, c *Collector, client *semp.BrokerClient, lines []Line, opts Options) []Result {
	t.Helper()
	return runAllCtx(t, context.Background(), c, client, lines, opts)
}

func runAllCtx(t *testing.T, ctx context.Context, c *Collector, client *semp.BrokerClient, lines []Line,
	opts Options) []Result {
	t.Helper()
	if opts.PageSize == 0 {
		opts.PageSize = testPageSize
	}
	out := make([]Result, len(lines))
	got := 0
	err := c.Run(ctx, client, lines, opts, func(r Result) {
		out[r.Index] = r
		got++
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != len(lines) {
		t.Fatalf("%d results for %d lines", got, len(lines))
	}
	return out
}

// flattenCount flattens reply directly and returns its sample count, the reference of what a scrape must deliver.
func flattenCount(t *testing.T, command, reply string) int {
	t.Helper()
	cmd, ok := loadCatalog(t).Command(command)
	if !ok {
		t.Fatalf("no command %s", command)
	}
	run, err := flatten.New(cmd, catalog.Software, flatten.Options{})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	if _, err := run.Page(strings.NewReader(reply), func(flatten.Sample) { n++ }); err != nil {
		t.Fatal(err)
	}
	return n
}

// gatherCounter returns the value of one series of a collector's counter family, 0 when absent.
func gatherCounter(t *testing.T, c prometheus.Collector, name, command string) float64 {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, mf := range mfs {
		if mf.GetName() != name {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == commandLabel && l.GetValue() == command {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

// loginRT fails a reply with status 401 or 529 the way brokerauth does: the body is closed and the request fails
// with a *brokerauth.Error that carries the status.
type loginRT struct{ next http.RoundTripper }

func (l loginRT) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := l.next.RoundTrip(req)
	if err != nil || (resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != 529) {
		return resp, err
	}
	_ = resp.Body.Close()
	return nil, &brokerauth.Error{Broker: "http://broker", Status: resp.StatusCode, Msg: "login refused"}
}

// blackHole serves no answer: the request waits until the client gives up.
func blackHole(release <-chan struct{}) func(http.ResponseWriter, string) {
	return func(w http.ResponseWriter, _ string) {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}
}

// noLeak fails when text holds the test secret or an Authorization header.
func noLeak(t *testing.T, what, text string) {
	t.Helper()
	for _, leak := range []string{testSecret, "Authorization", "Basic "} {
		if strings.Contains(text, leak) {
			t.Errorf("%s leaks %q: %s", what, leak, text)
		}
	}
}

// statsOf returns Stats with the counters the self-metrics use.
func statsOf(unknown, duplicate, conflicts, bad, states int) flatten.Stats {
	return flatten.Stats{UnknownElements: unknown, DuplicateSeries: duplicate, PageConflicts: conflicts,
		BadValues: bad, UnknownStates: states}
}
