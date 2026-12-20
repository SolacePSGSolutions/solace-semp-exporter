package promout

import (
	"net/http"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/flatten"
)

func TestUnitOf(t *testing.T) {
	m := func(otlp, unit string, kind catalog.MetricKind) *catalog.Metric {
		return &catalog.Metric{OTLPName: otlp, Unit: unit, Kind: kind, PromName: catalog.PromName(otlp, unit, kind)}
	}
	tests := []struct {
		name   string
		metric *catalog.Metric
		want   string
	}{
		{"no unit", m("solace.queue.depth", "", catalog.Gauge), ""},
		{"a ratio has no unit word", m("solace.queue.fill", "1", catalog.Gauge), ""},
		{"annotation only", m("solace.queue.messages_spooled", "{message}", catalog.Counter), ""},
		{"milliseconds", m("solace.disk.latency", "ms", catalog.Gauge), "milliseconds"},
		{"megabytes", m("solace.queue.current_spool_usage", "MBy", catalog.Gauge), "megabytes"},
		{"a counter keeps the unit before _total", m("solace.queue.bytes_spooled", "By", catalog.Counter), ""}, // "bytes" is a token of the name already
		{"counter with its own unit", m("solace.queue.data", "MBy", catalog.Counter), "megabytes"},
		{"a rate", m("solace.queue.rate", "By/s", catalog.Gauge), "bytes_per_second"},
		{"seconds", m("solace.uptime", "s", catalog.Gauge), "seconds"},
		{"percent", m("solace.memory.usage", "%", catalog.Gauge), "percent"},
	}
	for _, tt := range tests {
		got := unitOf(tt.metric)
		if got != tt.want {
			t.Errorf("%s (%s): %q, want %q", tt.name, tt.metric.PromName, got, tt.want)
		}
		if got != "" && !strings.HasSuffix(strings.TrimSuffix(tt.metric.PromName, "_total"), "_"+got) {
			t.Errorf("%s: unit %q is not a suffix of %s", tt.name, got, tt.metric.PromName)
		}
	}
}

// OpenMetrics requires the unit to be a suffix of the family name: it holds for every metric of the catalog.
func TestEveryCatalogUnitIsASuffixOfItsName(t *testing.T) {
	cat := loadCatalog(t)
	units := 0
	for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
		for _, m := range cat.Metrics(p) {
			u := unitOf(m)
			if u == "" {
				continue
			}
			units++
			if !strings.HasSuffix(strings.TrimSuffix(m.PromName, "_total"), "_"+u) {
				t.Errorf("%s: unit %q", m.PromName, u)
			}
			if h := helpOf(m); !strings.HasPrefix(h, "SEMP v1 show "+m.Path) || strings.ContainsAny(h, "\n") {
				t.Errorf("help %q", h)
			}
		}
	}
	if units < 100 {
		t.Errorf("only %d metrics with a unit", units)
	}
}

func TestNewSampleAndHelp(t *testing.T) {
	cat := loadCatalog(t)
	var info, counter *catalog.Metric
	for _, m := range cat.Metrics(catalog.Software) {
		if m.Info && info == nil {
			info = m
		}
		if m.Kind == catalog.Counter && counter == nil {
			counter = m
		}
	}
	if info == nil || counter == nil {
		t.Fatal("the catalog has no info metric or no counter")
	}
	s := newSample(flatten.Sample{Metric: counter, Labels: make([]string, len(counter.Labels)), Value: 3})
	if !s.Counter || s.Name != counter.PromName || s.Value != 3 || len(s.LabelNames) != len(s.LabelValues) {
		t.Errorf("%+v", s)
	}
	if h := helpOf(info); !strings.Contains(h, "info series") {
		t.Errorf("%q", h)
	}
}

func TestStatusSamplesFormat(t *testing.T) {
	e := newEnv(t, nil, byCommand(map[string]string{"<memory/>": syntheticReply(t, "memory")}))
	lines := []collect.Line{newLine(t, collect.NamesNew, "memory"), newLine(t, collect.NamesNew, "version")}
	body := e.scrape(lines, collect.Options{}, http.Header{}).Body.String()
	for _, want := range []string{
		"# TYPE solace_scrape_collector_success gauge",
		`solace_scrape_collector_success{collector="memory"} 1`,
		`solace_scrape_collector_success{collector="version"} 0`,
		"# TYPE solace_scrape_collector_duration_seconds gauge",
		"# TYPE solace_scrape_collector_error gauge",
		`solace_scrape_collector_error{collector="version",reason="rejected"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("reply lacks %q", want)
		}
	}
	if strings.Contains(body, `collector="memory",reason`) {
		t.Error("a successful command has an error series")
	}
}
