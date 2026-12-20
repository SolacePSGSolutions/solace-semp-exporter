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
	e := newEnv(t, memoryLegacy(t), ok(syntheticReply(t, "memory")))
	rec := e.scrape([]collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}, collect.Options{}, nil)
	p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
	for name := range p {
		if strings.HasPrefix(name, "solace_memory_") || strings.HasPrefix(name, "solace_scrape_") {
			t.Errorf("new name %s in a reply with legacy names", name)
		}
	}
	// The mapping's scale factor applied: 1024 times the value of the new name.
	want := e.scrape([]collect.Line{newLine(t, collect.NamesNew, "memory")}, collect.Options{}, nil)
	np := parseBody(t, "text/plain", want.Body.String())
	newValue := np["solace_memory_physical_memory_memory_info_total_kibibytes"].samples[0].value
	var found bool
	for name, f := range p {
		if strings.HasPrefix(name, "solace_legacy_memory_") && f.samples[0].value == newValue*1024 {
			found = true
		}
	}
	if !found {
		t.Errorf("no legacy family with the scaled value %v", newValue*1024)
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
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}}, mapFn: memoryLegacy(t).mapFn}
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
			e := newEnv(t, legacy, tt.serve)
			e.fb.withClient(t, tt.timeout, tt.wrap)
			want := tt.want
			if strings.HasPrefix(want, " ") {
				want = `Post "` + e.fb.client.Broker().URL() + `/SEMP":` + want
			}
			lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "A", "memory"),
				aliasLine(t, collect.NamesLegacy, "B", "memory"), aliasLine(t, collect.NamesLegacy, "C", "memory")}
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
	e := newEnv(t, memoryLegacy(t), func(w http.ResponseWriter, _ *http.Request, body string) {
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
	e.out.legacy = fakeLegacy{families: map[string][]string{"memory": memoryLegacy(t).families["memory"], "version": {"solace_legacy_version"}},
		mapFn: memoryLegacy(t).mapFn}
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
	e := newEnv(t, memoryLegacy(t), status(401, ""))
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "A", "memory"), newLine(t, collect.NamesNew, "memory"),
		aliasLine(t, collect.NamesLegacy, "B", "memory"), newLine(t, collect.NamesNew, "version")}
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
	client := aliasLine(t, collect.NamesLegacy, "Client", "client:stats")
	page := syntheticReply(t, "client")
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}, "client": {"solace_legacy_client"}},
		mapFn: memoryLegacy(t).mapFn}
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
			e := newEnv(t, legacy, tt.serve)
			e.fb.withClient(t, tt.timeout, nil)
			line := tt.line
			if line.Request == nil {
				line = aliasLine(t, collect.NamesLegacy, "Memory", "memory")
			}
			body := e.scrape([]collect.Line{line, aliasLine(t, collect.NamesLegacy, "Again", line.Request.Canonical())},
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

func TestStreamAMapperThatPanicsFailsItsLineOnly(t *testing.T) {
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}},
		mapFn: func(flatten.Sample) []Sample { panic("mapper bug") }}
	e := newEnv(t, legacy, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory"), "<version/>": syntheticReply(t, "version")}))
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory"), newLine(t, collect.NamesNew, "version")}
	body := e.scrape(lines, collect.Options{}, nil).Body.String()
	p := parseBody(t, "text/plain", body)
	if v, text, ok := upOf(t, p, "Memory"); !ok || v != 0 || text != "the reply could not be read; see the log" {
		t.Errorf("Memory: %v %q %v", v, text, ok)
	}
	if s, _ := statusOf(t, p, "version"); s != 1 || !strings.Contains(body, "solace_version_") || p["solace_legacy_x"] != nil {
		t.Errorf("the other line was not written, or the failed one was:\n%.600s", body)
	}
	if !strings.Contains(e.logs.String(), "mapper bug") || !strings.Contains(e.logs.String(), "this is a bug") {
		t.Errorf("log: %s", e.logs.String())
	}
}

func TestLegacyFlagWithoutLegacyNamesGivesNewNamesSilently(t *testing.T) {
	for _, legacy := range []LegacyMapper{nil, NoLegacy{}, memoryLegacy(t)} {
		e := newEnv(t, legacy, ok(syntheticReply(t, "version")))
		rec := e.scrape([]collect.Line{aliasLine(t, collect.NamesLegacy, "Version", "version")}, collect.Options{}, nil)
		p := parseBody(t, "text/plain", rec.Body.String())
		if p["solace_up"] != nil {
			t.Errorf("%T: legacy status for a command without legacy names", legacy)
		}
		if s, _ := statusOf(t, p, "Version"); s != 1 {
			t.Errorf("%T: no new status series", legacy)
		}
		if !strings.Contains(rec.Body.String(), "solace_version_") {
			t.Errorf("%T: no new names", legacy)
		}
		for _, level := range []string{"level=WARN", "level=ERROR"} {
			if strings.Contains(e.logs.String(), level) {
				t.Errorf("%T: not silent: %s", legacy, e.logs.String())
			}
		}
	}
}

func TestMixedNamingSetsEachLineKeepsItsOwn(t *testing.T) {
	e := newEnv(t, memoryLegacy(t), byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory"), "<version/>": syntheticReply(t, "version")}))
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

func TestNoLegacyIsEmpty(t *testing.T) {
	var l LegacyMapper = NoLegacy{}
	if names, ok := l.LegacyFamilies("queue"); ok || names != nil {
		t.Error("NoLegacy has families")
	}
	if l.MapLegacy(flatten.Sample{}) != nil {
		t.Error("NoLegacy maps samples")
	}
}

func TestLegacySamplesThatDoNotFitAreDroppedAndLogged(t *testing.T) {
	// Two mapped samples that share a name but not label names: the second cannot join the family.
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}},
		mapFn: func(s flatten.Sample) []Sample {
			return []Sample{{Name: "solace_legacy_x", LabelNames: s.Metric.Labels, LabelValues: s.Labels, Value: 1}}
		}}
	e := newEnv(t, legacy, ok(syntheticReply(t, "memory")))
	rec := e.scrape([]collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}, collect.Options{}, nil)
	p := parseBody(t, "text/plain", rec.Body.String())
	if p["solace_legacy_x"] == nil {
		t.Fatal("the family is missing")
	}
	if !strings.Contains(e.logs.String(), "does not fit its family") {
		t.Errorf("no log: %s", e.logs.String())
	}
}

func TestInvalidLegacyLabelNameLeavesTheFamilyOutNotTheReply(t *testing.T) {
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_bad", "solace_legacy_good"}},
		mapFn: func(s flatten.Sample) []Sample {
			if s.Metric.Path != "memory/physical-memory-usage-percent" {
				return nil
			}
			return []Sample{
				{Name: "solace_legacy_bad", Help: "bad", LabelNames: []string{"__reserved"}, LabelValues: []string{"v"}, Value: 1},
				{Name: "solace_legacy_good", Help: "good", Value: 2},
			}
		}}
	e := newEnv(t, legacy, ok(syntheticReply(t, "memory")))
	rec := e.scrape([]collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}, collect.Options{}, nil)
	p := parseBody(t, "text/plain", rec.Body.String())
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
