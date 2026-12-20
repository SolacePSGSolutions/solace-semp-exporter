package promout

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/flatten"
)

// gatherText gathers the collector through an ordinary registry and returns it as text.
func gatherText(t *testing.T, c prometheus.Collector) string {
	t.Helper()
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(c)
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, mf := range mfs {
		b.WriteString("# TYPE " + mf.GetName() + " " + strings.ToLower(mf.GetType().String()) + "\n")
		for _, m := range mf.GetMetric() {
			b.WriteString(mf.GetName() + "{")
			for i, l := range m.GetLabel() {
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(l.GetName() + "=" + `"` + l.GetValue() + `"`)
			}
			b.WriteString("}\n")
		}
	}
	return b.String()
}

// results runs lines against the environment's broker and returns the results in line order.
func results(t *testing.T, e *env, lines []collect.Line) []collect.Result {
	t.Helper()
	out := make([]collect.Result, len(lines))
	if err := e.coll.Run(t.Context(), e.fb.client, lines, collect.Options{PageSize: testPageSize}, func(r collect.Result) {
		out[r.Index] = r
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSnapshotCollectorServesAFinishedResultSet(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory")}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "memory"), newLine(t, collect.NamesNew, "version")}
	sc := e.out.NewSnapshotCollector()
	if got := gatherText(t, sc); got != "" {
		t.Errorf("before Update: %q", got)
	}
	sc.Update(results(t, e, lines))
	reg := prometheus.NewRegistry()
	reg.MustRegister(sc) // unchecked: registering describes nothing
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, mf := range mfs {
		got[mf.GetName()] = true
	}
	for _, name := range metricNames(t, "memory") {
		if !got[name] {
			t.Errorf("family %s missing", name)
		}
	}
	if !got["solace_scrape_collector_success"] || !got["solace_scrape_collector_duration_seconds"] || !got["solace_scrape_collector_error"] {
		t.Errorf("status families: %v", got)
	}
	for _, mf := range mfs {
		if mf.GetName() == "solace_scrape_collector_error" {
			l := mf.GetMetric()[0].GetLabel()
			if len(l) != 2 || l[1].GetValue() != "rejected" {
				t.Errorf("error series %v", l)
			}
		}
	}
}

func TestSnapshotCollectorUpdateReplacesTheSet(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory"), "<version/>": syntheticReply(t, "version")}))
	sc := e.out.NewSnapshotCollector()
	sc.Update(results(t, e, []collect.Line{newLine(t, collect.NamesNew, "memory")}))
	first := gatherText(t, sc)
	sc.Update(results(t, e, []collect.Line{newLine(t, collect.NamesNew, "version")}))
	second := gatherText(t, sc)
	if !strings.Contains(first, "solace_memory_") || strings.Contains(second, "solace_memory_") || !strings.Contains(second, "solace_version_") {
		t.Errorf("first:\n%.300s\nsecond:\n%.300s", first, second)
	}
}

func TestSnapshotCollectorFirstSeriesWinsAndIsNotCounted(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	lines := []collect.Line{aliasLine(t, collect.NamesNew, "a", "memory"), aliasLine(t, collect.NamesNew, "b", "memory")}
	sc := e.out.NewSnapshotCollector()
	sc.Update(results(t, e, lines))
	one := strings.Count(gatherText(t, sc), "solace_memory_physical_memory_usage_percent{")
	if one != 1 {
		t.Errorf("%d series", one)
	}
	if got := gatherCrossDup(t, e); got != 0 {
		t.Errorf("a snapshot scrape counted %v duplicates", got)
	}
}

func TestSnapshotCollectorLegacyStatusAndDescriptorCache(t *testing.T) {
	e := newEnv(t, memoryLegacy(t), ok(syntheticReply(t, "memory")))
	sc := e.out.NewSnapshotCollector()
	sc.Update(results(t, e, []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}))
	text := gatherText(t, sc)
	if !strings.Contains(text, `solace_up{endpoint="Memory",error=""}`) {
		t.Errorf("%.400s", text)
	}
	n := len(e.out.descs)
	if n == 0 {
		t.Fatal("no descriptors cached")
	}
	gatherText(t, sc)
	gatherText(t, sc)
	if len(e.out.descs) != n {
		t.Errorf("the descriptor cache grew from %d to %d over repeated scrapes", n, len(e.out.descs))
	}
}

func TestSnapshotCollectorInvalidSeriesBecomeCollectErrors(t *testing.T) {
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}},
		mapFn: func(s flatten.Sample) []Sample {
			return []Sample{{Name: "solace_legacy_x", LabelNames: []string{"__x"}, LabelValues: []string{"v"}, Value: float64(len(s.Labels))}}
		}}
	e := newEnv(t, legacy, ok(syntheticReply(t, "memory")))
	sc := e.out.NewSnapshotCollector()
	sc.Update(results(t, e, []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}))
	reg := prometheus.NewRegistry()
	reg.MustRegister(sc)
	if _, err := reg.Gather(); err == nil || !strings.Contains(err.Error(), "solace_legacy_x") {
		t.Errorf("%v", err)
	}
}

func TestSnapshotStatusOfEveryReasonAndLegacyOrder(t *testing.T) {
	e := newEnv(t, memoryLegacy(t), ok(""))
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "A", "memory"), aliasLine(t, collect.NamesLegacy, "B", "memory"),
		aliasLine(t, collect.NamesLegacy, "C", "memory")}
	down := results(t, newEnv(t, nil, status(http.StatusNotFound, "")), lines[1:2])[0] // a broker-level failure
	down.Index = 1
	rs := []collect.Result{
		{Index: 0, Line: lines[0], Reason: collect.ReasonParse, Err: errors.New("first failure")},
		down,
		{Index: 2, Line: lines[2]},
	}
	sc := e.out.NewSnapshotCollector()
	sc.Update(rs)
	text := gatherText(t, sc)
	if strings.Count(text, "solace_up{") != 2 || !strings.Contains(text, `endpoint="global",error="HTTP status 404 (Not Found)"`) ||
		!strings.Contains(text, `endpoint="A",error="the reply could not be read; see the log"`) || strings.Contains(text, `endpoint="C"`) {
		t.Errorf("%s", text)
	}
}

func TestSnapshotAMapperThatPanicsFailsItsLineOnly(t *testing.T) {
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}},
		mapFn: func(flatten.Sample) []Sample { panic("mapper bug") }}
	e := newEnv(t, legacy, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory"), "<version/>": syntheticReply(t, "version")}))
	sc := e.out.NewSnapshotCollector()
	sc.Update(results(t, e, []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory"), newLine(t, collect.NamesNew, "version")}))
	text := gatherText(t, sc)
	if !strings.Contains(text, `solace_up{endpoint="Memory",error="the reply could not be read; see the log"}`) ||
		!strings.Contains(text, "solace_version_") || strings.Contains(text, "solace_legacy_x") {
		t.Errorf("%.600s", text)
	}
	if !strings.Contains(e.logs.String(), "mapper bug") || !strings.Contains(e.logs.String(), "this is a bug") {
		t.Errorf("log: %s", e.logs.String())
	}
}

// panickingFamilies is a LegacyMapper that panics when asked for its families.
type panickingFamilies struct{ NoLegacy }

func (panickingFamilies) LegacyFamilies(string) ([]string, bool) { panic("families bug") }

func TestSnapshotCollectNeverPanics(t *testing.T) {
	e := newEnv(t, nil, ok(syntheticReply(t, "memory")))
	rs := results(t, e, []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")})
	e.out.legacy = panickingFamilies{}
	sc := e.out.NewSnapshotCollector()
	sc.Update(rs)
	gatherText(t, sc) // a panic here would end the test binary
	if !strings.Contains(e.logs.String(), "could not be exposed in full") || !strings.Contains(e.logs.String(), "families bug") {
		t.Errorf("log: %s", e.logs.String())
	}
}

func TestLabelValuesAreEscapedByTheLibrary(t *testing.T) {
	nasty := "quote\" backslash\\ newline\n tab\t brace} comma, \xff\xfe utf8: \u00e9\u4e2d"
	legacy := fakeLegacy{families: map[string][]string{"memory": {"solace_legacy_x"}},
		mapFn: func(s flatten.Sample) []Sample {
			return []Sample{{Name: "solace_legacy_x", Help: "help with \"quotes\"\nand a newline \\", LabelNames: []string{"v"},
				LabelValues: []string{nasty}, Value: 1}}
		}}
	e := newEnv(t, legacy, ok(syntheticReply(t, "memory")))
	lines := []collect.Line{aliasLine(t, collect.NamesLegacy, "Memory", "memory")}
	for _, format := range []string{"", acceptOM} {
		h := map[string][]string{}
		if format != "" {
			h["Accept"] = []string{format}
		}
		rec := e.scrape(lines, collect.Options{}, h)
		p := parseBody(t, rec.Header().Get("Content-Type"), rec.Body.String())
		f := p["solace_legacy_x"]
		if f == nil || len(f.samples) != 1 {
			t.Fatalf("%q: %+v", format, f)
		}
		want := strings.ToValidUTF8(nasty, "\uFFFD")
		if got := f.samples[0].labels["v"]; got != want {
			t.Errorf("%q: label %q, want %q", format, got, want)
		}
		if f.help != "help with \"quotes\"\nand a newline \\" {
			t.Errorf("%q: help %q", format, f.help)
		}
		if strings.Contains(rec.Body.String(), "\xff") {
			t.Errorf("%q: invalid UTF-8 in the reply", format)
		}
	}
}
