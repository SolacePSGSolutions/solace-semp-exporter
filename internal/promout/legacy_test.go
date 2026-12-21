package promout

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/flatten"
)

// upOf returns the solace_up series of an endpoint label: its value and error text.
func upOf(t *testing.T, p parsed, endpoint string) (float64, string, bool) {
	t.Helper()
	s := p.find("solace_up", map[string]string{"endpoint": endpoint})
	if s == nil {
		return 0, "", false
	}
	return s.value, s.labels["error"], true
}

func TestLegacyNamesAndLegacyStatus(t *testing.T) {
	e := newEnv(t, ok(syntheticReply(t, "memory")))
	rec := e.scrape([]collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}, collect.Options{}, nil)
	p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
	for name := range p {
		if strings.HasPrefix(name, "solace_memory_") || strings.HasPrefix(name, "solace_scrape_") {
			t.Errorf("new name %s in a reply with legacy names", name)
		}
	}
	// Today's name, help and type from the definition, today's label, the value as the reply gave it.
	f := p["solace_system_memory_physical_total_kb"]
	if f == nil || f.typ != "gauge" || f.help != "Physical memory total in KB." || len(f.samples) != 2 {
		t.Fatalf("%+v", f)
	}
	for _, s := range f.samples {
		if want := map[string]float64{"type-1": 2, "type-7": 8}[s.labels["memory_type"]]; s.value != want || want == 0 {
			t.Errorf("%v", s)
		}
	}
	if f := p["solace_system_memory_physical_usage_percent"]; f == nil || f.samples[0].value != 41.5 {
		t.Errorf("%+v", f)
	}
	up := p["solace_up"]
	if up == nil || up.typ != "gauge" || up.help != "Was the last scrape of Solace broker successful." || len(up.samples) != 1 {
		t.Fatalf("%+v", up)
	}
	if v, errText, ok := upOf(t, p, "Memory"); !ok || v != 1 || errText != "" {
		t.Errorf("solace_up %v %q %v", v, errText, ok)
	}
	if !strings.Contains(rec.Body.String(), `solace_up{endpoint="Memory",error=""} 1`) {
		t.Errorf("label order and format differ from today's solace_up:\n%s", rec.Body)
	}
}

func TestLegacyStatusOfBrokerLevelFailures(t *testing.T) {
	// Today any failure of postHTTP is up = -1: one solace_up{endpoint="global"} with postHTTP's error text, and no
	// series for the remaining targets.
	redirect := func(w http.ResponseWriter, r *http.Request, _ string) {
		http.Redirect(w, r, "/other", http.StatusFound)
	}
	tests := []struct {
		name    string
		serve   func(http.ResponseWriter, *http.Request, string)
		timeout time.Duration
		wrap    func(http.RoundTripper) http.RoundTripper
		want    string // the error text; for a transport error, what follows Post "<url>/SEMP":
	}{
		{"404", status(404, "no such page"), 0, nil, "HTTP status 404 (Not Found)"},
		{"500", status(500, "no such page"), 0, nil, "HTTP status 500 (Internal Server Error)"},
		{"redirect", redirect, 0, nil, "HTTP status 302 (Found)"},
		{"401", status(401, ""), 0, nil, "HTTP status 401 (Unauthorized)"},
		{"529", status(529, ""), 0, nil, "HTTP status 529 ()"},
		{"401 as brokerauth reports it", status(401, ""), 0, asBrokerauth, "HTTP status 401 (Unauthorized)"},
		{"529 as brokerauth reports it", status(529, ""), 0, asBrokerauth, "HTTP status 529 ()"},
		{"connection cut", func(w http.ResponseWriter, _ *http.Request, _ string) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		}, 0, nil, " EOF"},
		{"no answer", silent, 50 * time.Millisecond, nil, " context deadline exceeded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, tt.serve)
			e.fb.withClient(t, tt.timeout, tt.wrap)
			want := tt.want
			if strings.HasPrefix(want, " ") {
				want = `Post "` + e.fb.client.Broker().URL() + `/SEMP":` + want
			}
			lines := []collect.Line{labelledLine(t, collect.NamesLegacy, "A", "Memory", "memory"),
				labelledLine(t, collect.NamesLegacy, "B", "Memory", "memory"), labelledLine(t, collect.NamesLegacy, "C", "Memory", "memory")}
			body := e.scrape(lines, collect.Options{}, nil).Body.String()
			p := parseBody(t, "text/plain", body)
			if up := p["solace_up"]; up == nil || len(up.samples) != 1 {
				t.Fatalf("want exactly the one global solace_up:\n%s", body)
			}
			if v, text, ok := upOf(t, p, "global"); !ok || v != 0 || text != want {
				t.Errorf("global: %v %q %v; want %q", v, text, ok, want)
			}
			if len(p) != 1 || strings.Contains(body, "no such page") {
				t.Errorf("families %v, or the reply body in a label:\n%s", p.names(), body)
			}
			noLeak(t, "reply", body)
		})
	}
}

func TestLegacyStatusInTodaysOrder(t *testing.T) {
	// Memory works, then Version gets a 404: today Memory has its solace_up, the 404 is global, Version has none.
	memory := syntheticReply(t, "memory")
	memoryDone := make(chan struct{})
	var once sync.Once
	e := newEnv(t, func(w http.ResponseWriter, _ *http.Request, body string) {
		if strings.Contains(body, "<memory/>") {
			_, _ = io.WriteString(w, memory)
			once.Do(func() { close(memoryDone) })
			return
		}
		select { // the 404 comes after memory has been answered
		case <-memoryDone:
		case <-time.After(2 * time.Second):
		}
		w.WriteHeader(http.StatusNotFound)
	})
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory"),
		aliasLine(t, collect.NamesLegacy, "Version", "version")}
	p := parseBody(t, "text/plain", e.scrape(lines, collect.Options{}, nil).Body.String())
	if v, text, ok := upOf(t, p, "Memory"); !ok || v != 1 || text != "" {
		t.Errorf("Memory: %v %q", v, text)
	}
	if v, text, ok := upOf(t, p, "global"); !ok || v != 0 || text != "HTTP status 404 (Not Found)" {
		t.Errorf("global: %v %q %v", v, text, ok)
	}
	if _, _, ok := upOf(t, p, "Version"); ok || len(p["solace_up"].samples) != 2 {
		t.Errorf("solace_up series: %+v", p["solace_up"].samples)
	}
}

func TestLegacyAndNewLinesOfOneBrokerLevelFailure(t *testing.T) {
	e := newEnv(t, status(401, ""))
	lines := []collect.Line{labelledLine(t, collect.NamesLegacy, "A", "Memory", "memory"), newLine(t, collect.NamesNew, "memory"),
		labelledLine(t, collect.NamesLegacy, "B", "Memory", "memory"), newLine(t, collect.NamesNew, "version")}
	body := e.scrape(lines, collect.Options{}, nil).Body.String()
	p := parseBody(t, "text/plain", body)
	if up := p["solace_up"]; up == nil || len(up.samples) != 1 {
		t.Fatalf("want one solace_up:\n%s", body)
	}
	if _, text, ok := upOf(t, p, "global"); !ok || text != "HTTP status 401 (Unauthorized)" {
		t.Errorf("global: %q %v", text, ok)
	}
	// Each new line has its own status with the failure's reason, sent or not.
	for _, label := range []string{"memory", "version"} {
		if s, r := statusOf(t, p, label); s != 0 || r != "auth" {
			t.Errorf("%s: %v %q", label, s, r)
		}
	}
}

func TestLegacyStatusOfFailuresAfterAReply(t *testing.T) {
	client := aliasLine(t, collect.NamesLegacy, "ClientStats", "client:stats")
	page := syntheticReply(t, "client")
	memory := syntheticReply(t, "memory")
	tests := []struct {
		name    string
		serve   func(http.ResponseWriter, *http.Request, string)
		line    collect.Line
		opts    collect.Options
		timeout time.Duration
		want    string
	}{
		{"not a reply", ok("hello <secret/>"), collect.Line{}, collect.Options{}, 0, "the reply could not be read; see the log"},
		{"empty 204 reply", status(http.StatusNoContent, ""), collect.Line{}, collect.Options{}, 0,
			"the reply could not be read; see the log"},
		{"body cut short", func(w http.ResponseWriter, _ *http.Request, _ string) {
			w.Header().Set("Content-Length", "100000")
			_, _ = io.WriteString(w, memory[:len(memory)/2])
		}, collect.Line{}, collect.Options{}, 0, "the reply could not be read; see the log"},
		{"failed execute-result, as today", ok(failedReply("memory")), collect.Line{}, collect.Options{}, 0,
			"unexpected result: not allowed"},
		{"series cap", ok(memory), collect.Line{}, collect.Options{MaxSeries: 1}, 0, "more series than maxSeries; see the log"},
		{"page cap", ok(withCookie(page, pageCookie(t, client.Request, 1))), client, collect.Options{MaxPages: 1}, 0,
			"more reply pages than maxPages; see the log"},
		{"timeout while reading the reply", func(w http.ResponseWriter, r *http.Request, _ string) {
			w.(http.Flusher).Flush()
			_, _ = io.WriteString(w, "<rpc-reply>")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		}, collect.Line{}, collect.Options{}, 50 * time.Millisecond, "timeout while reading the reply; see the log"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, tt.serve)
			e.fb.withClient(t, tt.timeout, nil)
			line := tt.line
			if line.Request == nil {
				line = aliasLine(t, collect.NamesLegacy, "Memory", "memory")
			}
			body := e.scrape([]collect.Line{line, labelledLine(t, collect.NamesLegacy, "Again", line.Alias, line.Request.Canonical())},
				tt.opts, nil).Body.String()
			p := parseBody(t, "text/plain", body)
			// Not broker-level: each line has its own solace_up, the second command was sent too.
			for _, endpoint := range []string{line.Label, "Again"} {
				if v, text, ok := upOf(t, p, endpoint); !ok || v != 0 || text != tt.want {
					t.Errorf("%s: %v %q %v; want %q", endpoint, v, text, ok, tt.want)
				}
			}
			if _, _, ok := upOf(t, p, "global"); ok || e.fb.requests() < 2 {
				t.Errorf("a failure after a reply stopped the scrape: %d requests\n%s", e.fb.requests(), body)
			}
			if strings.Contains(body, "secret") {
				t.Errorf("the reply reached a label:\n%s", body)
			}
		})
	}
}

func TestLegacyFlagWithoutLegacyTargetGivesNewNamesSilently(t *testing.T) {
	// Three ways to have no target: a form no target has (queue), an m. alias that is no target, and a target of
	// another form (m.Memory asked for with show memory:... is not possible, so ClientStats on client:connected).
	tests := []struct {
		name string
		line func(testing.TB) collect.Line
		show string
	}{
		{"form without a target", func(t testing.TB) collect.Line { return aliasLine(t, collect.NamesLegacy, "Queue", "queue") }, "queue"},
		{"alias that is no target", func(t testing.TB) collect.Line { return aliasLine(t, collect.NamesLegacy, "Mine", "queue") }, "queue"},
		{"target of another form", func(t testing.TB) collect.Line {
			return aliasLine(t, collect.NamesLegacy, "ClientStats", "client:connected")
		}, "client:connected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t, ok(syntheticReply(t, strings.SplitN(tt.show, ":", 2)[0])))
			line := tt.line(t)
			rec := e.scrape([]collect.Line{line}, collect.Options{}, nil)
			p := parseBody(t, "text/plain", rec.Body.String())
			if p["solace_up"] != nil {
				t.Error("legacy status for a command without legacy names")
			}
			if s, _ := statusOf(t, p, line.Label); s != 1 {
				t.Error("no new status series")
			}
			if !strings.Contains(rec.Body.String(), "solace_"+strings.SplitN(tt.show, ":", 2)[0]+"_") {
				t.Errorf("no new names:\n%.300s", rec.Body)
			}
			for _, level := range []string{"level=WARN", "level=ERROR"} {
				if strings.Contains(e.logs.String(), level) {
					t.Errorf("not silent: %s", e.logs.String())
				}
			}
		})
	}
}

func TestMixedNamingSetsEachLineKeepsItsOwn(t *testing.T) {
	e := newEnv(t, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory"), "<version/>": syntheticReply(t, "version")}))
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory"), newLine(t, collect.NamesNew, "version")}
	p := parseBody(t, "text/plain", e.scrape(lines, collect.Options{}, nil).Body.String())
	if _, _, ok := upOf(t, p, "Memory"); !ok {
		t.Error("no solace_up for the legacy line")
	}
	if up := p["solace_up"]; len(up.samples) != 1 {
		t.Error("solace_up for the new line")
	}
	if s, _ := statusOf(t, p, "version"); s != 1 {
		t.Error("no new status for the new line")
	}
	if p.find("solace_scrape_collector_success", map[string]string{"collector": "Memory"}) != nil {
		t.Error("a legacy line has a new status series")
	}
}

func TestLegacySamplesThatDoNotFitAreDroppedAndLogged(t *testing.T) {
	// Two samples that share a name but not label names: the second cannot join the family.
	line := aliasLine(t, collect.NamesLegacy, "Memory", "memory")
	res := collect.Result{Line: line, Samples: []flatten.Sample{
		legacySample("solace_legacy_x", "x", false, []string{"a"}, []string{"1"}, 1),
		legacySample("solace_legacy_x", "x", false, nil, nil, 2),
	}}
	e := newEnv(t, ok(""))
	p := parseBody(t, "text/plain", e.craftedScrape([]collect.Line{line}, []collect.Result{res}, nil).Body.String())
	if f := p["solace_legacy_x"]; f == nil || len(f.samples) != 1 {
		t.Fatalf("%+v", f)
	}
	if !strings.Contains(e.logs.String(), "does not fit its family") {
		t.Errorf("no log: %s", e.logs.String())
	}
}

func TestInvalidLegacyLabelNameLeavesTheFamilyOutNotTheReply(t *testing.T) {
	line := aliasLine(t, collect.NamesLegacy, "Memory", "memory")
	res := collect.Result{Line: line, Samples: []flatten.Sample{
		legacySample("solace_legacy_bad", "bad", false, []string{"__reserved"}, []string{"v"}, 1),
		legacySample("solace_legacy_good", "good", false, nil, nil, 2),
	}}
	e := newEnv(t, ok(""))
	p := parseBody(t, "text/plain", e.craftedScrape([]collect.Line{line}, []collect.Result{res}, nil).Body.String())
	if p["solace_legacy_bad"] != nil || p["solace_legacy_good"] == nil {
		t.Errorf("families %v", p.names())
	}
	if !strings.Contains(e.logs.String(), "families left out of the reply") {
		t.Errorf("no log: %s", e.logs.String())
	}
	if _, _, ok := upOf(t, p, "Memory"); !ok {
		t.Error("the status is missing")
	}
}

func TestLegacyErrorFallbacks(t *testing.T) {
	tests := []struct {
		r    collect.Result
		want string
	}{
		{collect.Result{Reason: collect.ReasonHTTP}, "Unknown"}, // a failed result without an error, as today
		{collect.Result{Reason: collect.ReasonRejected, Err: errors.New("show x: failed")}, "failed (rejected); see the log"},
		{collect.Result{Reason: collect.ReasonUnreachable, Err: errors.New("down")}, "failed (unreachable); see the log"},
	}
	for _, tt := range tests {
		if got, global := legacyError(tt.r); got != tt.want || global {
			t.Errorf("%+v: %q %v, want %q", tt.r, got, global, tt.want)
		}
	}
}

func TestLegacyCountersAreWrittenAsTodaysClientGolangWritesThem(t *testing.T) {
	// A counter whose name has no _total: text format keeps name and type; OpenMetrics has no such counter and
	// writes it untyped. A counter with _total: the OpenMetrics family drops the suffix, its sample keeps it.
	line := aliasLine(t, collect.NamesLegacy, "Memory", "memory")
	res := collect.Result{Line: line, Samples: []flatten.Sample{
		legacySample("solace_bridges_max_num", "Max.", true, nil, nil, 5),
		legacySample("solace_client_rx_bytes_total", "Rx.", true, []string{"a"}, []string{"1"}, 6),
		legacySample("solace_g", "G.", false, nil, nil, 7),
	}}
	e := newEnv(t, ok(""))
	text := e.craftedScrape([]collect.Line{line}, []collect.Result{res}, nil)
	p := parseBody(t, text.Header().Get("Content-Type"), text.Body.String())
	for name, typ := range map[string]string{"solace_bridges_max_num": "counter", "solace_client_rx_bytes_total": "counter", "solace_g": "gauge"} {
		if f := p[name]; f == nil || f.typ != typ || len(f.samples) != 1 {
			t.Errorf("text %s: %+v", name, f)
		}
	}
	for _, want := range []string{"solace_bridges_max_num 5\n", `solace_client_rx_bytes_total{a="1"} 6` + "\n"} {
		if !strings.Contains(text.Body.String(), want) {
			t.Errorf("text lacks %q:\n%s", want, text.Body)
		}
	}
	om := e.craftedScrape([]collect.Line{line}, []collect.Result{res}, accept(acceptOM))
	p = parseBody(t, om.Header().Get("Content-Type"), om.Body.String())
	if f := p["solace_bridges_max_num"]; f == nil || f.typ != "untyped" || f.samples[0].value != 5 {
		t.Errorf("OpenMetrics, counter without _total: %+v", f)
	}
	if f := p["solace_client_rx_bytes_total"]; f == nil || f.typ != "counter" || f.samples[0].value != 6 {
		t.Errorf("OpenMetrics, counter with _total: %v", p.names())
	}
	if !strings.Contains(om.Body.String(), `solace_client_rx_bytes_total{a="1"} 6`) {
		t.Errorf("OpenMetrics sample:\n%s", om.Body)
	}
}
