package collect

import (
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestMetricsCountWhatTheFlattenerSkipped(t *testing.T) {
	c, m, logs := testCollector(t)
	// A reply of a newer firmware holds an element the catalog does not know.
	newer := strings.Replace(syntheticReply(t, "memory"), "<physical-memory>", "<physical-memory><future>1</future>", 1)
	fb := newBroker(t, reply(newer))
	r := runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{})[0]
	if !r.OK() {
		t.Fatalf("%+v", r)
	}
	unknown := gatherCounter(t, m, "solace_exporter_unknown_elements_total", "memory")
	if unknown == 0 {
		t.Error("no unknown element counted")
	}
	if !strings.Contains(logs.String(), "level=DEBUG msg=skipped command=memory kind=unknown_element") {
		t.Errorf("no skip in the debug log: %.600s", logs.String())
	}
	// The counters add up over scrapes and stay per show command.
	runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{})
	if got := gatherCounter(t, m, "solace_exporter_unknown_elements_total", "memory"); got != 2*unknown {
		t.Errorf("%v after two scrapes, want %v", got, 2*unknown)
	}
	if gatherCounter(t, m, "solace_exporter_unknown_elements_total", "queue") != 0 {
		t.Error("another command was counted")
	}
}

func TestMetricsCountDuplicatesAndStayQuietWhenNothingIsSkipped(t *testing.T) {
	c, m, logs := testCollector(t)
	fb := newBroker(t, reply(syntheticReply(t, "memory")))
	runAll(t, c, fb.client, []Line{line(t, "memory")}, Options{})
	reg := prometheus.NewPedanticRegistry()
	reg.MustRegister(m)
	mfs, err := reg.Gather()
	if err != nil || len(mfs) != 0 {
		t.Errorf("synthetic replies skip nothing, but %d families: %v", len(mfs), err)
	}
	if strings.Contains(logs.String(), "msg=skipped") {
		t.Errorf("skips logged: %s", logs.String())
	}
}

func TestMetricsCounters(t *testing.T) {
	m := NewMetrics()
	m.observe("queue", statsOf(1, 2, 3, 4, 5))
	m.CrossCommandDuplicate("queue", 7)
	m.CrossCommandDuplicate("queue", 0)
	for name, want := range map[string]float64{
		"solace_exporter_unknown_elements_total":               1,
		"solace_exporter_duplicate_series_total":               2,
		"solace_exporter_page_conflicts_total":                 3,
		"solace_exporter_bad_values_total":                     4,
		"solace_exporter_unknown_states_total":                 5,
		"solace_exporter_cross_command_duplicate_series_total": 7,
	} {
		if got := gatherCounter(t, m, name, "queue"); got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}
