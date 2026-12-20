package promout

import (
	"strings"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/flatten"
)

// Sample is one value of one series of a family, in the form the output writes it. The label values go in the order
// of the label names.
type Sample struct {
	Name        string
	Help        string
	Unit        string // the unit word the name ends in (OpenMetrics UNIT); empty for none
	Counter     bool   // TYPE counter (the name ends in _total), otherwise gauge
	LabelNames  []string
	LabelValues []string
	Value       float64
}

// LegacyMapper gives the legacy names of today's getters. Phase 5 implements it from overrides/legacy.txt; it must
// be safe for concurrent use.
type LegacyMapper interface {
	// LegacyFamilies returns the names of the families the command's legacy form can produce, and false when the
	// command has no legacy names: it is then written with its new names.
	LegacyFamilies(command string) (names []string, ok bool)
	// MapLegacy turns one sample of a command with legacy names into its legacy samples: none, one or several.
	MapLegacy(s flatten.Sample) []Sample
}

// NoLegacy is the LegacyMapper with no legacy names: every command is written with its new names.
type NoLegacy struct{}

// LegacyFamilies reports that no command has legacy names.
func (NoLegacy) LegacyFamilies(string) ([]string, bool) { return nil, false }

// MapLegacy returns nothing.
func (NoLegacy) MapLegacy(flatten.Sample) []Sample { return nil }

// newSample returns the sample under its new name, from the catalog definition.
func newSample(s flatten.Sample) Sample {
	m := s.Metric
	return Sample{Name: m.PromName, Help: helpOf(m), Unit: unitOf(m), Counter: m.Kind == catalog.Counter,
		LabelNames: m.Labels, LabelValues: s.Labels, Value: s.Value}
}

// helpOf builds the HELP text; the catalog holds no help text, so it names the reply element.
func helpOf(m *catalog.Metric) string {
	if m.Info {
		return "SEMP v1 show " + m.Path + " (info series, value 1; the labels hold the row's text)."
	}
	return "SEMP v1 show " + m.Path + "."
}

// unitOf returns the unit word the metric's Prometheus name carries, for the OpenMetrics UNIT line, which must be
// a suffix of the family name. It is what the OpenTelemetry conversion appended to the name: the name with the unit
// minus the name without it. A metric whose unit is empty, 1 (the conversion adds ratio, which is not a unit) or a
// brace annotation has none.
func unitOf(m *catalog.Metric) string {
	if m.Unit == "" || m.Unit == "1" {
		return ""
	}
	base := strings.TrimSuffix(catalog.PromName(m.OTLPName, "", m.Kind), "_total")
	full := strings.TrimSuffix(m.PromName, "_total")
	if unit, ok := strings.CutPrefix(full, base+"_"); ok {
		return unit
	}
	return ""
}
