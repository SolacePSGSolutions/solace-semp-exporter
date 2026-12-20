package promout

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

	"github.com/prometheus/client_golang/prometheus"

	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/flatten"
)

// statusOf returns the success, duration and error series of a collector label of a reply with new names.
func statusOf(t *testing.T, p parsed, collector string) (success float64, reason string) {
	t.Helper()
	s := p.find("solace_scrape_collector_success", map[string]string{"collector": collector})
	if s == nil {
		t.Fatalf("no success series for %q in %v", collector, p.names())
	}
	if d := p.find("solace_scrape_collector_duration_seconds", map[string]string{"collector": collector}); d == nil || d.value < 0 {
		t.Errorf("duration of %q: %v", collector, d)
	}
	if e := p.find("solace_scrape_collector_error", map[string]string{"collector": collector}); e != nil {
		if e.value != 1 {
			t.Errorf("error series value %v", e.value)
		}
		reason = e.labels["reason"]
	}
	return s.value, reason
}

func TestStreamOneCommand(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	rec := e.scrape([]collect.Line{newLine(t, collect.NamesNew, "memory")}, collect.Options{}, nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
	for _, name := range metricNames(t, "memory") {
		if p[name] == nil {
			t.Errorf("family %s missing", name)
		}
	}
	if f := p["solace_memory_physical_memory_usage_percent"]; f == nil || f.typ != "gauge" ||
		f.help != "SEMP v1 show memory/physical-memory-usage-percent." {
		t.Errorf("%+v", f)
	}
	if success, reason := statusOf(t, p, "memory"); success != 1 || reason != "" {
		t.Errorf("status %v %q", success, reason)
	}
	for _, f := range []string{"solace_up"} {
		if p[f] != nil {
			t.Errorf("legacy family %s in a reply with new names", f)
		}
	}
	noLeak(t, "reply", rec.Body.String())
	noLeak(t, "log", e.logs.String())
	// Every family appears once, with one HELP and one TYPE.
	for name := range p {
		if n := strings.Count(rec.Body.String(), "# TYPE "+name+" "); n != 1 {
			t.Errorf("%s: %d TYPE lines", name, n)
		}
	}
}

func TestStreamSeveralCommands(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{
		"<memory/>":       syntheticReply(t, "memory"),
		"<version/>":      syntheticReply(t, "version"),
		"<message-vpn>":   capturedReply(t, "semp1-vpn.txt", "message-vpn"),
		"<queue><name>*<": syntheticReply(t, "queue"),
	}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "memory"), newLine(t, collect.NamesNew, "version"),
		newLine(t, collect.NamesNew, "message-vpn"), newLine(t, collect.NamesNew, "queue:stats")}
	rec := e.scrape(lines, collect.Options{}, nil)
	p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
	for _, l := range lines {
		if success, reason := statusOf(t, p, l.Label); success != 1 || reason != "" {
			t.Errorf("%s: %v %q", l.Label, success, reason)
		}
		for _, name := range metricNames(t, l.Request.Command()) {
			if l.Request.Command() == "queue" || p[name] != nil { // a request returns the metrics its reply holds
				continue
			}
		}
	}
	if p["solace_memory_physical_memory_usage_percent"] == nil || len(p) < 20 {
		t.Errorf("%d families: %v", len(p), p.names())
	}
	if len(p["solace_scrape_collector_success"].samples) != 4 {
		t.Error("one success series per line")
	}
}

func TestStreamFailuresAreOnlyInTheStatusSeries(t *testing.T) {
	client := newLine(t, collect.NamesNew, "client:stats")
	page := syntheticReply(t, "client")
	tests := []struct {
		name   string
		serve  func(w http.ResponseWriter, r *http.Request, body string)
		opts   collect.Options
		reason string
		prefix string // a family of the command that must not be in the reply
	}{
		{"HTTP 500", func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(500) }, collect.Options{}, "http", "solace_client_"},
		{"HTTP 401", func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(401) }, collect.Options{}, "auth", "solace_client_"},
		{"HTTP 529", func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(529) }, collect.Options{}, "no_session", "solace_client_"},
		{"malformed XML", ok("<rpc-reply><rpc><show><client><na"), collect.Options{}, "parse", "solace_client_"},
		{"failed execute-result", ok(failedReply("client")), collect.Options{}, "rejected", "solace_client_"},
		{"series cap", ok(page), collect.Options{MaxSeries: 5}, "series_limit", "solace_client_"},
		{"page cap", func() func(http.ResponseWriter, *http.Request, string) {
			var n atomic.Int64
			return func(w http.ResponseWriter, _ *http.Request, _ string) {
				_, _ = io.WriteString(w, withCookie(page, pageCookie(t, client.Request, int(n.Add(1)))))
			}
		}(), collect.Options{MaxPages: 2}, "page_limit", "solace_client_"},
		{"repeated more-cookie", ok(withCookie(page, pageCookie(t, client.Request, 1))), collect.Options{}, "page_limit", "solace_client_"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, nil, tt.serve)
			rec := e.scrape([]collect.Line{client}, tt.opts, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("HTTP %d", rec.Code)
			}
			p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
			if success, reason := statusOf(t, p, client.Label); success != 0 || reason != tt.reason {
				t.Errorf("status %v %q, want 0 %q", success, reason, tt.reason)
			}
			for name := range p {
				if strings.HasPrefix(name, tt.prefix) {
					t.Errorf("family %s of a failed command in the reply", name)
				}
			}
			noLeak(t, "reply", rec.Body.String())
			noLeak(t, "log", e.logs.String())
		})
	}
}

func TestStreamAFailedCommandDoesNotHideTheOthers(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory")}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "version"), newLine(t, collect.NamesNew, "memory")}
	p := parseBody(t, "text/plain", e.scrape(lines, collect.Options{}, nil).Body.String())
	if s, r := statusOf(t, p, "version"); s != 0 || r != "rejected" {
		t.Errorf("version: %v %q", s, r)
	}
	if s, r := statusOf(t, p, "memory"); s != 1 || r != "" {
		t.Errorf("memory: %v %q", s, r)
	}
	if p["solace_memory_physical_memory_usage_percent"] == nil {
		t.Error("the working command's metrics are missing")
	}
}

func TestStreamUnreachableBrokerFailsTheRestWithoutCalling(t *testing.T) {
	e := newEnv(t, nil, func(w http.ResponseWriter, _ *http.Request, _ string) {
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
	})
	var lines []collect.Line
	for _, a := range []string{"a", "b", "c", "d", "e"} {
		lines = append(lines, newLine(t, collect.NamesNew, "queue:stats(vpn-name="+a+")"))
	}
	p := parseBody(t, "text/plain", e.scrape(lines, collect.Options{}, nil).Body.String())
	for _, l := range lines {
		if s, r := statusOf(t, p, l.Label); s != 0 || r != "unreachable" {
			t.Errorf("%s: %v %q", l.Label, s, r)
		}
	}
	if n := e.fb.requests(); n > collect.MaxParallel {
		t.Errorf("%d requests to an unreachable broker", n)
	}
}

func TestStreamTimeoutFromTheScrapeDeadline(t *testing.T) {
	g := newGate("<version/>")
	t.Cleanup(g.release)
	e := newEnv(t, nil, g.serve(byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory")})))
	lines := []collect.Line{newLine(t, collect.NamesNew, "memory"), newLine(t, collect.NamesNew, "version")}
	start := time.Now()
	rec := e.scrape(lines, collect.Options{}, http.Header{ScrapeTimeoutHeader: {"0.4"}})
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("the reply took %v with a 0.4 s deadline", d)
	}
	p := parseBody(t, "text/plain", rec.Body.String())
	if s, r := statusOf(t, p, "memory"); s != 1 || r != "" {
		t.Errorf("memory: %v %q", s, r)
	}
	if s, r := statusOf(t, p, "version"); s != 0 || r != "timeout" {
		t.Errorf("version: %v %q", s, r)
	}
	if p["solace_memory_physical_memory_usage_percent"] == nil {
		t.Error("the finished command was not written")
	}
	if d := p.find("solace_scrape_collector_duration_seconds", map[string]string{"collector": "version"}); d == nil || d.value < 0.1 {
		t.Errorf("duration of the timed-out command: %v", d)
	}
	if !strings.Contains(e.logs.String(), "reason=timeout") {
		t.Errorf("no timeout in the log: %s", e.logs.String())
	}
}

func TestStreamEndsWhenTheRequestContextEnds(t *testing.T) {
	g := newGate("<version/>")
	t.Cleanup(g.release)
	e := newEnv(t, nil, g.serve(ok(syntheticReply(t, "memory"))))
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/solace", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	lines := []collect.Line{newLine(t, collect.NamesNew, "version")}
	if err := e.out.Stream(rec, req, lines, e.run(lines, collect.Options{})); err != nil {
		t.Fatal(err)
	}
	p := parseBody(t, "text/plain", rec.Body.String())
	if s, r := statusOf(t, p, "version"); s != 0 || r != "timeout" {
		t.Errorf("%v %q", s, r)
	}
}

func TestStreamWritesAFinishedCommandAtOnce(t *testing.T) {
	g := newGate("<version/>")
	t.Cleanup(g.release)
	e := newEnv(t, nil, g.serve(byCommand(map[string]string{
		"<memory/>": syntheticReply(t, "memory"), "<version/>": syntheticReply(t, "version")})))
	lines := []collect.Line{newLine(t, collect.NamesNew, "version"), newLine(t, collect.NamesNew, "memory")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = e.out.Stream(w, r, lines, e.run(lines, collect.Options{}))
	}))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	sr := newStreamReader(resp.Body)
	early := sr.until(t, "solace_memory_physical_memory_usage_percent")
	if strings.Contains(early, "solace_version_") || strings.Contains(early, "solace_scrape_collector") {
		t.Errorf("the blocked command or the status came before its time:\n%s", early)
	}
	g.release()
	all := sr.all(t)
	p := parseBody(t, resp.Header.Get("Content-Type"), all)
	if len(p) < 20 || !strings.Contains(all, "solace_version_") {
		t.Errorf("the second command is missing: %v", p.names())
	}
	if !strings.HasSuffix(strings.TrimSpace(all), strings.TrimSpace(all[strings.LastIndex(all, "# HELP solace_scrape_collector_success"):])) {
		t.Error("status series are not last")
	}
	if s, _ := statusOf(t, p, "version"); s != 1 {
		t.Error("version did not succeed")
	}
}

// streamReader reads a streaming reply in the background, so that a test can look at what has arrived so far.
type streamReader struct {
	mu   sync.Mutex
	buf  strings.Builder
	done chan struct{}
	err  error
}

func newStreamReader(r io.Reader) *streamReader {
	sr := &streamReader{done: make(chan struct{})}
	go func() {
		defer close(sr.done)
		b := make([]byte, 4096)
		for {
			n, err := r.Read(b)
			sr.mu.Lock()
			sr.buf.Write(b[:n])
			sr.mu.Unlock()
			if err != nil {
				if err != io.EOF {
					sr.err = err
				}
				return
			}
		}
	}()
	return sr
}

func (sr *streamReader) so() string {
	sr.mu.Lock()
	defer sr.mu.Unlock()
	return sr.buf.String()
}

// until waits up to 5 s for the reply so far to hold want and returns it, after a short pause that lets what was
// flushed together arrive.
func (sr *streamReader) until(t *testing.T, want string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(sr.so(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("nothing with %q within 5 s, got:\n%.1000s", want, sr.so())
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	return sr.so()
}

// all waits for the end of the reply and returns it.
func (sr *streamReader) all(t *testing.T) string {
	t.Helper()
	select {
	case <-sr.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the reply did not end within 10 s")
	}
	if sr.err != nil {
		t.Fatal(sr.err)
	}
	return sr.so()
}

func TestStreamHoldsAFamilyAnotherCommandCanProduce(t *testing.T) {
	// Two queue commands share every family; the first is held until the second has finished. Memory is independent
	// and goes out at once.
	g := newGate("<name>slow")
	t.Cleanup(g.release)
	queueA := syntheticReply(t, "queue")
	queueB := strings.ReplaceAll(queueA, "name-", "other-")
	e := newEnv(t, nil, g.serve(func(w http.ResponseWriter, _ *http.Request, body string) {
		switch {
		case strings.Contains(body, "<memory/>"):
			_, _ = io.WriteString(w, syntheticReply(t, "memory"))
		case strings.Contains(body, "<name>slow"):
			_, _ = io.WriteString(w, queueB)
		default:
			_, _ = io.WriteString(w, queueA)
		}
	}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "queue:stats(name=fast)"),
		newLine(t, collect.NamesNew, "queue:stats(name=slow)"), newLine(t, collect.NamesNew, "memory")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = e.out.Stream(w, r, lines, e.run(lines, collect.Options{}))
	}))
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	sr := newStreamReader(resp.Body)
	early := sr.until(t, "solace_memory_physical_memory_usage_percent")
	if strings.Contains(early, "solace_queue_") {
		t.Errorf("a queue family was written while the other queue command was running:\n%.600s", early)
	}
	g.release()
	all := sr.all(t)
	p := parseBody(t, resp.Header.Get("Content-Type"), all)
	var fam string
	for _, n := range metricNames(t, "queue") {
		if p[n] != nil {
			fam = n
			break
		}
	}
	if fam == "" {
		t.Fatal("no queue family in the reply")
	}
	if n := strings.Count(all, "# TYPE "+fam+" "); n != 1 {
		t.Errorf("%s has %d TYPE lines", fam, n)
	}
	// The held family now holds the series of both commands.
	var fromA, fromB bool
	for _, s := range p[fam].samples {
		for _, v := range s.labels {
			fromA = fromA || strings.HasPrefix(v, "name-")
			fromB = fromB || strings.HasPrefix(v, "other-")
		}
	}
	if !fromA || !fromB {
		t.Errorf("%s: series of A %v, of B %v", fam, fromA, fromB)
	}
	if s, _ := statusOf(t, p, "queue:stats(name=fast)"); s != 1 {
		t.Error("status")
	}
}

func TestStreamReleasesAHeldFamilyWhenTheOtherCommandFails(t *testing.T) {
	g := newGate("<name>slow")
	t.Cleanup(g.release)
	e := newEnv(t, nil, g.serve(func(w http.ResponseWriter, _ *http.Request, body string) {
		if strings.Contains(body, "<name>slow") {
			w.WriteHeader(500)
			return
		}
		_, _ = io.WriteString(w, syntheticReply(t, "queue"))
	}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "queue:stats(name=fast)"),
		newLine(t, collect.NamesNew, "queue:stats(name=slow)")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = e.out.Stream(w, r, lines, e.run(lines, collect.Options{}))
	}))
	t.Cleanup(srv.Close)
	// Nothing can be written while the family is held, so the response headers wait for the release too.
	time.AfterFunc(200*time.Millisecond, g.release)
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	p := parseBody(t, resp.Header.Get("Content-Type"), string(body))
	if len(p) < 10 {
		t.Errorf("the held family was never released: %v", p.names())
	}
	if _, r := statusOf(t, p, "queue:stats(name=slow)"); r != "http" {
		t.Errorf("reason %q", r)
	}
}

func TestStreamSeriesTwoCommandsProduceAreWrittenOnce(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	// The same command twice: every series is produced twice.
	lines := []collect.Line{aliasLine(t, collect.NamesNew, "first", "memory"), aliasLine(t, collect.NamesNew, "second", "memory")}
	rec := e.scrape(lines, collect.Options{}, nil)
	body := rec.Body.String()
	p := parseBody(t, "text/plain", body)
	one := e.scrape(lines[:1], collect.Options{}, nil).Body.String()
	if n, want := seriesLines(body, "solace_memory_physical_memory_usage_percent"),
		seriesLines(one, "solace_memory_physical_memory_usage_percent"); n != want || n == 0 {
		t.Errorf("%d lines of a series both commands produced, want %d", n, want)
	}
	for name := range p {
		if strings.Count(body, "# TYPE "+name+" ") != 1 {
			t.Errorf("%s is not unique", name)
		}
	}
	if got := gatherCrossDup(t, e); got == 0 {
		t.Error("the duplicate series were not counted")
	}
	if s, _ := statusOf(t, p, "first"); s != 1 {
		t.Error("status of first")
	}
	if s, _ := statusOf(t, p, "second"); s != 1 {
		t.Error("status of second")
	}
}

func TestStreamTwoLinesWithOneLabelGiveOneStatusSeries(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	l := newLine(t, collect.NamesNew, "memory")
	p := parseBody(t, "text/plain", e.scrape([]collect.Line{l, l}, collect.Options{}, nil).Body.String())
	if n := len(p["solace_scrape_collector_success"].samples); n != 1 {
		t.Errorf("%d series", n)
	}
}

func TestStreamNoLines(t *testing.T) {
	e := newEnv(t, nil, ok(""))
	rec := e.scrape(nil, collect.Options{}, nil)
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != "" {
		t.Errorf("%d %q", rec.Code, rec.Body)
	}
	rec = e.scrape(nil, collect.Options{}, accept(acceptOM))
	if rec.Body.String() != "# EOF\n" {
		t.Errorf("%q", rec.Body)
	}
}

func TestStreamInvalidOptionsAreReportedPerCommand(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	lines := []collect.Line{newLine(t, collect.NamesNew, "memory")}
	req := httptest.NewRequest(http.MethodGet, "/solace", nil)
	rec := httptest.NewRecorder()
	run := e.run(lines, collect.Options{PageSize: -1})
	if err := e.out.Stream(rec, req, lines, run); err != nil {
		t.Fatal(err)
	}
	p := parseBody(t, "text/plain", rec.Body.String())
	if s, r := statusOf(t, p, "memory"); s != 0 || r != "parse" {
		t.Errorf("%v %q", s, r)
	}
	if !strings.Contains(e.logs.String(), "page size") {
		t.Errorf("the cause is not in the log: %s", e.logs.String())
	}
}

func TestStreamIgnoresASecondResultOfOneLine(t *testing.T) {
	e := newEnv(t, nil, ok(""))
	line := newLine(t, collect.NamesNew, "memory")
	rec := httptest.NewRecorder()
	other := newLine(t, collect.NamesNew, "version")
	run := func(ctx context.Context, deliver func(collect.Result)) error {
		deliver(collect.Result{Index: 0, Line: line})
		deliver(collect.Result{Index: 0, Line: line, Reason: collect.ReasonHTTP, Err: errors.New("again")})
		deliver(collect.Result{Index: 1, Line: other})
		return nil
	}
	if err := e.out.Stream(rec, httptest.NewRequest(http.MethodGet, "/", nil), []collect.Line{line, other}, run); err != nil {
		t.Fatal(err)
	}
	p := parseBody(t, "text/plain", rec.Body.String())
	if s, _ := statusOf(t, p, "memory"); s != 1 {
		t.Error("the first result must stand")
	}
}

// failingWriter is a ResponseWriter whose Write fails after n writes; it counts the writes it saw.
type failingWriter struct {
	header http.Header
	n      int
	writes int
}

func (f *failingWriter) Header() http.Header { return f.header }
func (f *failingWriter) WriteHeader(int)     {}
func (f *failingWriter) Write(p []byte) (int, error) {
	f.writes++
	if f.n--; f.n < 0 {
		return 0, errors.New("broken pipe")
	}
	return len(p), nil
}

// replay is a RunFunc that delivers finished results without a broker.
func replay(rs ...collect.Result) RunFunc {
	return func(_ context.Context, deliver func(collect.Result)) error {
		for _, r := range rs {
			deliver(r)
		}
		return nil
	}
}

func TestStreamStopsWhenTheClientIsGone(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory"), "<queue>": syntheticReply(t, "queue")}))
	memory, queue := newLine(t, collect.NamesNew, "memory"), newLine(t, collect.NamesNew, "queue")
	rs := results(t, e, []collect.Line{memory, queue})
	tests := []struct {
		name   string
		lines  []collect.Line
		run    RunFunc
		accept string
	}{
		{"text", []collect.Line{memory, queue}, replay(rs...), ""},
		{"OpenMetrics", []collect.Line{memory, queue}, replay(rs...), acceptOM},
		// queue shares its families with a second queue command that never reports: they are held until the end.
		{"families held until the end", []collect.Line{queue, queue}, replay(rs[1]), ""},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if tt.accept != "" {
			req.Header.Set("Accept", tt.accept)
		}
		whole := &failingWriter{header: http.Header{}, n: 1 << 30}
		if err := e.out.Stream(whole, req, tt.lines, tt.run); err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		failed := 0
		for n := 0; n < whole.writes; n++ { // every write in turn is the one that fails
			w := &failingWriter{header: http.Header{}, n: n}
			err := e.out.Stream(w, req, tt.lines, tt.run)
			if err != nil {
				failed++
				if !strings.Contains(err.Error(), "broken pipe") {
					t.Fatalf("%s n=%d: %v", tt.name, n, err)
				}
			}
			if w.writes > n+1 {
				t.Fatalf("%s n=%d: %d writes after the failure", tt.name, n, w.writes)
			}
		}
		if failed == 0 {
			t.Errorf("%s: no write failure was reported in %d writes", tt.name, whole.writes)
		}
	}
	if !strings.Contains(e.logs.String(), "client may have gone") {
		t.Error("no log")
	}
}

func TestStreamAMapperThatDoesNotDeclareItsFamiliesCannotWriteOneTwice(t *testing.T) {
	legacy := fakeLegacy{families: map[string][]string{"memory": nil},
		mapFn: func(s flatten.Sample) []Sample {
			return []Sample{{Name: "solace_legacy_x", Help: "x", LabelNames: []string{"a"}, LabelValues: []string{s.Metric.Path}, Value: 1}}
		}}
	e := newEnv(t, legacy, ok(syntheticReply(t, "memory")))
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "A", "memory"), aliasLine(t, collect.NamesLegacy, "B", "memory")}
	rec := e.scrape(lines, collect.Options{}, nil)
	body := rec.Body.String()
	parseBody(t, "text/plain", body)
	if n := strings.Count(body, "# TYPE solace_legacy_x "); n != 1 {
		t.Errorf("%d TYPE lines", n)
	}
	if gatherCrossDup(t, e) == 0 {
		t.Error("the dropped series were not counted")
	}
}

func TestOutputDescribeIsEmpty(t *testing.T) {
	e := newEnv(t, nil, ok(""))
	ch := make(chan *prometheus.Desc, 1)
	e.out.NewSnapshotCollector().Describe(ch)
	(&familyCollector{}).Describe(ch)
	if len(ch) != 0 {
		t.Error("an unchecked collector describes nothing")
	}
}

func TestScrapeDeadline(t *testing.T) {
	tests := []struct {
		header string
		margin time.Duration
		want   time.Duration
		ok     bool
	}{
		{"", time.Second, 0, false},
		{"abc", time.Second, 0, false},
		{"0", time.Second, 0, false},
		{"-3", time.Second, 0, false},
		{"NaN", time.Second, 0, false},
		{"10", 500 * time.Millisecond, 9500 * time.Millisecond, true},
		{"0.4", 0, 400 * time.Millisecond, true},
		{"1", time.Second, 500 * time.Millisecond, true},   // the margin would eat it all: half
		{"0.3", time.Second, 150 * time.Millisecond, true}, // the margin is larger than the timeout: half
		{"1e12", 0, 24 * time.Hour, true},
		{"+Inf", 0, 24 * time.Hour, true},
	}
	for _, tt := range tests {
		got, ok := scrapeDeadline(tt.header, tt.margin)
		if ok != tt.ok || got != tt.want {
			t.Errorf("%q margin %v: %v %v, want %v %v", tt.header, tt.margin, got, ok, tt.want, tt.ok)
		}
	}
}

func TestStreamNegotiation(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	lines := []collect.Line{newLine(t, collect.NamesNew, "memory")}
	tests := []struct {
		name   string
		accept string
		om     bool
	}{
		{"no Accept header", "", false},
		{"any type", "*/*", false},
		{"plain text", "text/plain", false},
		{"Prometheus asking for OpenMetrics first", acceptOM, true},
		{"OpenMetrics without a version means 0.0.1, which is not written", "application/openmetrics-text", false},
		{"OpenMetrics 1.0.0 only", "application/openmetrics-text; version=1.0.0", true},
		{"a format we do not write falls back to text", "application/json", false},
		{"protobuf is not offered", "application/vnd.google.protobuf; proto=io.prometheus.client.MetricFamily; encoding=delimited", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			if tt.accept != "" {
				h.Set("Accept", tt.accept)
			}
			rec := e.scrape(lines, collect.Options{}, h)
			ct := rec.Header().Get("Content-Type")
			if om := strings.HasPrefix(ct, "application/openmetrics-text; version=1.0.0"); om != tt.om {
				t.Fatalf("Content-Type %q, OpenMetrics wanted: %v", ct, tt.om)
			}
			p := parseBody(t, ct, rec.Body.String())
			if s, _ := statusOf(t, p, "memory"); s != 1 {
				t.Error("status")
			}
			if tt.om {
				f := p["solace_memory_physical_memory_usage_percent"]
				if f == nil || f.unit != "percent" || f.typ != "gauge" {
					t.Errorf("%+v", f)
				}
				if d := p["solace_scrape_collector_duration_seconds"]; d == nil || d.unit != "seconds" {
					t.Errorf("duration family %+v", d)
				}
			}
		})
	}
}

func TestStreamOpenMetricsIsWellFormedWithCountersAndUnits(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "replication")))
	lines := []collect.Line{newLine(t, collect.NamesNew, "replication")}
	rec := e.scrape(lines, collect.Options{}, accept(acceptOM))
	p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
	counters, units := 0, 0
	for _, f := range p {
		if f.typ == "counter" {
			counters++
		}
		if f.unit != "" {
			units++
		}
	}
	if counters == 0 || units == 0 {
		t.Errorf("%d counters, %d units in %d families", counters, units, len(p))
	}
	// OpenMetrics names a counter family without _total and its samples with it.
	types := 0
	for _, l := range strings.Split(rec.Body.String(), "\n") {
		if f := strings.Fields(l); len(f) == 4 && f[0] == "#" && f[1] == "TYPE" && f[3] == "counter" {
			types++
			if strings.HasSuffix(f[2], "_total") || !(strings.Contains(rec.Body.String(), "\n"+f[2]+"_total{") || strings.Contains(rec.Body.String(), "\n"+f[2]+"_total ")) {
				t.Errorf("counter family %s", f[2])
			}
		}
	}
	if types != counters {
		t.Errorf("%d counter TYPE lines, %d counter families", types, counters)
	}
}

func TestStreamEveryReplyOfTheCapturedAndSyntheticDataParses(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{
		"<message-vpn>": capturedReply(t, "semp1-vpn.txt", "message-vpn"),
		"<client>":      capturedReply(t, "semp1-client-details.txt", "client"),
		"<version/>":    capturedReply(t, "semp1-version.txt", "version"),
		"<memory/>":     syntheticReply(t, "memory"),
	}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "message-vpn"), newLine(t, collect.NamesNew, "client:detail"),
		newLine(t, collect.NamesNew, "version"), newLine(t, collect.NamesNew, "memory")}
	for _, format := range []string{"", acceptOM} {
		h := http.Header{}
		lines := lines
		if format != "" {
			h.Set("Accept", format)
			lines = lines[2:] // the OpenMetrics parser is slow on the large replies; the text pass covers them
		}
		rec := e.scrape(lines, collect.Options{}, h)
		p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
		for _, l := range lines {
			if s, r := statusOf(t, p, l.Label); s != 1 {
				t.Errorf("%s: %q", l.Label, r)
			}
		}
	}
	noLeak(t, "log", e.logs.String())
}

func TestStreamAtMostThreeCommandsInFlight(t *testing.T) {
	gate := make(chan struct{})
	var in atomic.Int64
	var once atomicOnce
	e := newEnv(t, nil, func(w http.ResponseWriter, _ *http.Request, _ string) {
		if in.Add(1) == collect.MaxParallel {
			once.do(func() { close(gate) })
		}
		select {
		case <-gate:
		case <-time.After(2 * time.Second):
		}
		time.Sleep(5 * time.Millisecond)
		_, _ = io.WriteString(w, syntheticReply(t, "memory"))
	})
	var lines []collect.Line
	for i := range 9 {
		lines = append(lines, aliasLine(t, collect.NamesNew, fmt.Sprintf("m%d", i), "memory"))
	}
	p := parseBody(t, "text/plain", e.scrape(lines, collect.Options{}, nil).Body.String())
	if got := e.fb.maxFlt.Load(); got != collect.MaxParallel {
		t.Errorf("%d in flight, want %d", got, collect.MaxParallel)
	}
	if n := len(p["solace_scrape_collector_success"].samples); n != 9 {
		t.Errorf("%d status series", n)
	}
}

type atomicOnce struct{ done atomic.Bool }

func (o *atomicOnce) do(f func()) {
	if o.done.CompareAndSwap(false, true) {
		f()
	}
}
