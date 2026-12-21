package promout

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"

	"solace_semp_exporter/internal/brokerauth"
	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/flatten"
	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/showcmd"
)

const (
	testSecret   = "s3cretPassw0rd"
	testPageSize = 100
	acceptOM     = "application/openmetrics-text; version=1.0.0; charset=utf-8,text/plain;version=0.0.4;q=0.5"
)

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
	re := regexp.MustCompile(`<show>\s*<` + command + `>`)
	for {
		start, end := strings.Index(text, "<rpc-reply"), strings.Index(text, "</rpc-reply>")
		if start < 0 || end < 0 {
			t.Fatalf("%s: no reply of %s", file, command)
		}
		end += len("</rpc-reply>")
		if reply := text[start:end]; re.MatchString(reply) {
			return reply
		}
		text = text[end:]
	}
}

func withCookie(reply, cookie string) string {
	return strings.Replace(reply, "<execute-result", "<more-cookie>"+cookie+"</more-cookie><execute-result", 1)
}

func failedReply(command string) string {
	return `<rpc-reply><rpc><show><` + command + `/></show></rpc><execute-result code="fail" reason="not allowed"/></rpc-reply>`
}

func resolve(t testing.TB, show string) *showcmd.Request {
	t.Helper()
	loadShared(t)
	req, err := sharedEngine.ResolveString(show, catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// pageCookie is the more-cookie of page n of client:stats.
func pageCookie(t testing.TB, req *showcmd.Request, n int) string {
	t.Helper()
	rpc, err := req.RPC(testPageSize)
	if err != nil {
		t.Fatal(err)
	}
	cursor := "<following-client/><fc-vr-index>primary</fc-vr-index><fc-client-name>c" + string(rune('0'+n)) +
		"</fc-client-name><fc-vpn-id>1</fc-vpn-id>"
	return strings.Replace(string(rpc), "<count/>", cursor+"<count/>", 1)
}

// newLine resolves show into a line labeled with its canonical form (the status label of a show= line).
func newLine(t testing.TB, names collect.NameSet, show string) collect.Line {
	t.Helper()
	req := resolve(t, show)
	return collect.Line{Request: req, Label: req.Canonical(), Names: names}
}

// aliasLine is a line labeled with an alias name, as an m. line is.
func aliasLine(t testing.TB, names collect.NameSet, alias, show string) collect.Line {
	t.Helper()
	return collect.Line{Request: resolve(t, show), Label: alias, Names: names, Alias: alias}
}

// labelledLine is an m. line of the target alias whose status series is labeled label.
func labelledLine(t testing.TB, names collect.NameSet, label, alias, show string) collect.Line {
	t.Helper()
	return collect.Line{Request: resolve(t, show), Label: label, Names: names, Alias: alias}
}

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

// fakeBroker is an httptest SEMP broker that records its requests and the commands in flight.
type fakeBroker struct {
	serve    func(w http.ResponseWriter, r *http.Request, body string)
	mu       sync.Mutex
	bodies   []string
	inflight atomic.Int64
	maxFlt   atomic.Int64
	reg      *semp.BrokerRegistry
	url      string
	client   *semp.BrokerClient
}

type authRT struct{ next http.RoundTripper }

func (a authRT) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Basic "+testSecret)
	return a.next.RoundTrip(req)
}

func newBroker(t *testing.T, serve func(w http.ResponseWriter, r *http.Request, body string)) *fakeBroker {
	t.Helper()
	fb := &fakeBroker{serve: serve}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		n := fb.inflight.Add(1)
		defer fb.inflight.Add(-1)
		for old := fb.maxFlt.Load(); n > old && !fb.maxFlt.CompareAndSwap(old, n); old = fb.maxFlt.Load() {
		}
		fb.mu.Lock()
		fb.bodies = append(fb.bodies, string(b))
		fb.mu.Unlock()
		fb.serve(w, r, string(b))
	}))
	t.Cleanup(srv.Close)
	fb.url = srv.URL
	fb.reg = semp.NewBrokerRegistry(semp.BrokerRegistryOptions{ParallelRequests: 8})
	t.Cleanup(fb.reg.Close)
	fb.withClient(t, 0, nil)
	return fb
}

// withClient replaces the client: request timeout d (0 for the registry default) and, when wrap is not nil, a
// RoundTripper of the test over the one that adds the Authorization header.
func (fb *fakeBroker) withClient(t *testing.T, d time.Duration, wrap func(http.RoundTripper) http.RoundTripper) {
	t.Helper()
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
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	fb.client = cl
}

func (fb *fakeBroker) requests() int {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return len(fb.bodies)
}

func ok(reply string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, _ string) { _, _ = io.WriteString(w, reply) }
}

// byCommand serves replies by the command of the request, or by a request body prefix after "<rpc><show>". Any other
// command gets a failed execute-result (reason rejected), a failure of that command only: an HTTP error status would
// be broker-level and stop the commands of the scrape not yet sent.
func byCommand(replies map[string]string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, body string) {
		for prefix, reply := range replies {
			if strings.HasPrefix(body, "<rpc><show>"+prefix) {
				_, _ = io.WriteString(w, reply)
				return
			}
		}
		command, _, _ := strings.Cut(strings.TrimPrefix(body, "<rpc><show><"), ">")
		_, _ = io.WriteString(w, failedReply(strings.TrimSuffix(command, "/")))
	}
}

// status serves one HTTP status to every request, with body.
func status(code int, body string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}
}

// silent accepts a request and never answers it; the client gives up.
func silent(_ http.ResponseWriter, r *http.Request, _ string) { <-r.Context().Done() }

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

func asBrokerauth(rt http.RoundTripper) http.RoundTripper { return loginRT{next: rt} }

// gate blocks requests whose body holds match until release is called or the client goes away.
type gate struct {
	match string
	ch    chan struct{}
	once  sync.Once
}

func newGate(match string) *gate { return &gate{match: match, ch: make(chan struct{})} }

func (g *gate) release() { g.once.Do(func() { close(g.ch) }) }

// serve wraps next: a request that matches waits for the gate.
func (g *gate) serve(next func(http.ResponseWriter, *http.Request, string)) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, body string) {
		if strings.Contains(body, g.match) {
			select {
			case <-g.ch:
			case <-r.Context().Done():
				return
			}
		}
		next(w, r, body)
	}
}

// env is a collector and an output over a fake broker.
type env struct {
	t       *testing.T
	fb      *fakeBroker
	coll    *collect.Collector
	metrics *collect.Metrics
	out     *Output
	logs    *syncBuffer
}

func newEnv(t *testing.T, serve func(http.ResponseWriter, *http.Request, string)) *env {
	t.Helper()
	logs := &syncBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cat := loadCatalog(t)
	m := collect.NewMetrics()
	coll, err := collect.New(logger, collect.NewPlanCache(cat), m)
	if err != nil {
		t.Fatal(err)
	}
	out, err := New(Options{Catalog: cat, Logger: logger, Metrics: m, SafetyMargin: time.Nanosecond})
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, fb: newBroker(t, serve), coll: coll, metrics: m, out: out, logs: logs}
}

func (e *env) run(lines []collect.Line, opts collect.Options) RunFunc {
	if opts.PageSize == 0 {
		opts.PageSize = testPageSize
	}
	return func(ctx context.Context, deliver func(collect.Result)) error {
		return e.coll.Run(ctx, e.fb.client, lines, opts, deliver)
	}
}

// scrape serves one scrape into a recorder and returns it.
func (e *env) scrape(lines []collect.Line, opts collect.Options, header http.Header) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/solace", nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	if err := e.out.Stream(rec, req, lines, e.run(lines, opts)); err != nil {
		e.t.Fatal(err)
	}
	return rec
}

// accept is a header that asks for OpenMetrics.
func accept(v string) http.Header { return http.Header{"Accept": {v}} }

// sampleInfo is one parsed series.
type sampleInfo struct {
	labels map[string]string
	value  float64
}

// famInfo is one parsed family.
type famInfo struct {
	typ, help, unit string
	samples         []sampleInfo
}

type parsed map[string]*famInfo

// parseBody parses a reply in the format of its Content-Type; it fails the test when the text is not well formed.
func parseBody(t testing.TB, contentType, body string) parsed {
	t.Helper()
	out := parsed{}
	if strings.HasPrefix(contentType, "application/openmetrics-text") {
		if !strings.HasSuffix(body, "# EOF\n") {
			t.Errorf("OpenMetrics reply does not end with # EOF")
		}
		dec := expfmt.NewDecoder(strings.NewReader(body), expfmt.Format(contentType))
		mfs, err := decodeAll(dec)
		if err != nil {
			t.Fatalf("OpenMetrics parse: %v\n%.2000s", err, body)
		}
		for _, mf := range mfs {
			f := &famInfo{typ: strings.ToLower(mf.GetType().String()), help: mf.GetHelp(), unit: mf.GetUnit()}
			for _, m := range mf.GetMetric() {
				s := sampleInfo{labels: map[string]string{}}
				for _, l := range m.GetLabel() {
					s.labels[l.GetName()] = l.GetValue()
				}
				switch {
				case m.Counter != nil:
					s.value = m.GetCounter().GetValue()
				case m.Gauge != nil:
					s.value = m.GetGauge().GetValue()
				case m.Untyped != nil:
					s.value = m.GetUntyped().GetValue()
				}
				f.samples = append(f.samples, s)
			}
			out[mf.GetName()] = f
		}
		return out
	}
	parser := expfmt.NewTextParser(model.UTF8Validation)
	mfs, err := parser.TextToMetricFamilies(strings.NewReader(body))
	if err != nil {
		t.Fatalf("text parse: %v\n%.2000s", err, body)
	}
	for name, mf := range mfs {
		f := &famInfo{typ: strings.ToLower(mf.GetType().String()), help: mf.GetHelp()}
		for _, m := range mf.GetMetric() {
			s := sampleInfo{labels: map[string]string{}}
			for _, l := range m.GetLabel() {
				s.labels[l.GetName()] = l.GetValue()
			}
			switch {
			case m.Counter != nil:
				s.value = m.GetCounter().GetValue()
			case m.Gauge != nil:
				s.value = m.GetGauge().GetValue()
			case m.Untyped != nil:
				s.value = m.GetUntyped().GetValue()
			}
			f.samples = append(f.samples, s)
		}
		out[name] = f
	}
	return out
}

// decodeAll reads every family from a decoder; T is dto.MetricFamily, which this file does not need to name.
func decodeAll[T any](d interface{ Decode(*T) error }) ([]*T, error) {
	var out []*T
	for {
		mf := new(T)
		if err := d.Decode(mf); err != nil {
			if err == io.EOF {
				return out, nil
			}
			return out, err
		}
		out = append(out, mf)
	}
}

// find returns the sample of family name whose labels include want, or nil.
func (p parsed) find(name string, want map[string]string) *sampleInfo {
	f := p[name]
	if f == nil {
		return nil
	}
next:
	for i, s := range f.samples {
		for k, v := range want {
			if s.labels[k] != v {
				continue next
			}
		}
		return &f.samples[i]
	}
	return nil
}

func (p parsed) names() []string {
	var out []string
	for n := range p {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// seriesLines counts the sample lines of a text reply that start with name.
func seriesLines(body, name string) int {
	n := 0
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, name+"{") || strings.HasPrefix(l, name+" ") {
			n++
		}
	}
	return n
}

// metricNames returns the Prometheus names of the metrics of a command on the software platform.
func metricNames(t testing.TB, command string) []string {
	t.Helper()
	cmd, ok := loadCatalog(t).Command(command)
	if !ok {
		t.Fatalf("no command %s", command)
	}
	var out []string
	for _, m := range cmd.Reply(catalog.Software).Metrics() {
		out = append(out, m.PromName)
	}
	return out
}

func noLeak(t *testing.T, what, text string) {
	t.Helper()
	for _, leak := range []string{testSecret, "Authorization", "Basic "} {
		if strings.Contains(text, leak) {
			t.Errorf("%s leaks %q", what, leak)
		}
	}
}

// legacySample is a sample under a legacy name, as the flattener gives it.
func legacySample(name, help string, counter bool, labelNames, labelValues []string, value float64) flatten.Sample {
	return flatten.Sample{Legacy: &flatten.LegacyMetric{Name: name, Help: help, Counter: counter, Labels: labelNames,
		Path: name}, Labels: labelValues, Value: value}
}

// craftedRun delivers the given results, as a collector would, for tests that need samples no reply gives.
func craftedRun(results ...collect.Result) RunFunc {
	return func(_ context.Context, deliver func(collect.Result)) error {
		for _, r := range results {
			deliver(r)
		}
		return nil
	}
}

// craftedScrape streams crafted results of lines into a recorder.
func (e *env) craftedScrape(lines []collect.Line, results []collect.Result, header http.Header) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/solace", nil)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	if err := e.out.Stream(rec, req, lines, craftedRun(results...)); err != nil {
		e.t.Fatal(err)
	}
	return rec
}

// gatherCrossDup returns the sum of the cross-command duplicate counters of the environment's self-metrics.
func gatherCrossDup(t *testing.T, e *env) float64 {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(e.metrics)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	total := 0.0
	for _, mf := range mfs {
		if mf.GetName() == "solace_exporter_cross_command_duplicate_series_total" {
			for _, m := range mf.GetMetric() {
				total += m.GetCounter().GetValue()
			}
		}
	}
	return total
}
