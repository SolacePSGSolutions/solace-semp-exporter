package collect

import (
	"github.com/prometheus/client_golang/prometheus"

	"solace_semp_exporter/internal/flatten"
)

// commandLabel is the label of every self-metric: the show command (bounded by the catalog), never the show value.
const commandLabel = "command"

// Metrics are the exporter's own counters about what the flattener skipped. Create it once, register it, and pass it
// to New and to the output. It implements prometheus.Collector and is safe for concurrent use.
type Metrics struct {
	counters                                                       []*prometheus.CounterVec
	unknown, duplicate, conflict, badValue, unknownState, crossDup *prometheus.CounterVec
}

// NewMetrics returns the self-metrics:
//
//	solace_exporter_unknown_elements_total{command}               elements the catalog does not know (newer firmware)
//	solace_exporter_duplicate_series_total{command}               rows that produce one series twice (a missing key label)
//	solace_exporter_page_conflicts_total{command}                 a series repeated on a later page with another value
//	solace_exporter_bad_values_total{command}                     values that do not parse
//	solace_exporter_unknown_states_total{command}                 state texts the catalog does not map
//	solace_exporter_cross_command_duplicate_series_total{command} series the output dropped because the reply had them
func NewMetrics() *Metrics {
	vec := func(name, help string) *prometheus.CounterVec {
		return prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, []string{commandLabel})
	}
	m := &Metrics{
		unknown: vec("solace_exporter_unknown_elements_total",
			"Reply elements the catalog does not know, skipped (newer broker firmware)."),
		duplicate: vec("solace_exporter_duplicate_series_total",
			"Samples of a series already produced on the same page, dropped (a missing key label in the catalog)."),
		conflict: vec("solace_exporter_page_conflicts_total",
			"Samples of a series produced on an earlier page with another value, dropped."),
		badValue: vec("solace_exporter_bad_values_total", "Reply values that do not parse, skipped."),
		unknownState: vec("solace_exporter_unknown_states_total",
			"Reply texts of a state leaf that the catalog does not map, skipped."),
		crossDup: vec("solace_exporter_cross_command_duplicate_series_total",
			"Series that two commands of one reply both produced; the first one is written."),
	}
	m.counters = []*prometheus.CounterVec{m.unknown, m.duplicate, m.conflict, m.badValue, m.unknownState, m.crossDup}
	return m
}

// Describe implements prometheus.Collector.
func (m *Metrics) Describe(ch chan<- *prometheus.Desc) {
	for _, c := range m.counters {
		c.Describe(ch)
	}
}

// Collect implements prometheus.Collector.
func (m *Metrics) Collect(ch chan<- prometheus.Metric) {
	for _, c := range m.counters {
		c.Collect(ch)
	}
}

// observe adds the stats of one finished run of command.
func (m *Metrics) observe(command string, s flatten.Stats) {
	add(m.unknown, command, s.UnknownElements)
	add(m.duplicate, command, s.DuplicateSeries)
	add(m.conflict, command, s.PageConflicts)
	add(m.badValue, command, s.BadValues)
	add(m.unknownState, command, s.UnknownStates)
}

// CrossCommandDuplicate counts n series of command that another command of the same reply produced first.
func (m *Metrics) CrossCommandDuplicate(command string, n int) {
	add(m.crossDup, command, n)
}

func add(c *prometheus.CounterVec, command string, n int) {
	if n > 0 {
		c.WithLabelValues(command).Add(float64(n))
	}
}
