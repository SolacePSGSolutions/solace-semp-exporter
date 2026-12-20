package promout

import (
	"slices"
	"strings"
)

// family is the series written under one name.
type family struct {
	name, help, unit string
	counter          bool
	labelNames       []string
	series           []seriesValue
	seen             map[string]struct{}
}

type seriesValue struct {
	labels []string
	value  float64
}

// addOutcome says what became of a sample offered to a familySet.
type addOutcome int

const (
	added     addOutcome = iota
	duplicate            // the series is in the set already (the first one wins)
	mismatch             // the sample does not fit its family: other label names or type, or a wrong value count
)

// seriesSeparator ends each label value in a series key; 0xff never occurs in valid UTF-8.
const seriesSeparator = "\xff"

// familySet collects samples into families, in the order the names first appeared.
type familySet struct {
	fams  map[string]*family
	order []string
}

func newFamilySet() *familySet {
	return &familySet{fams: map[string]*family{}}
}

// add offers a sample. Label values that are not valid UTF-8 are repaired, as the library refuses them.
func (s *familySet) add(sm Sample) addOutcome {
	if len(sm.LabelValues) != len(sm.LabelNames) {
		return mismatch
	}
	f := s.fams[sm.Name]
	if f == nil {
		f = &family{name: sm.Name, help: sm.Help, unit: sm.Unit, counter: sm.Counter,
			labelNames: slices.Clone(sm.LabelNames), seen: map[string]struct{}{}}
		s.fams[sm.Name] = f
		s.order = append(s.order, sm.Name)
	} else if f.counter != sm.Counter || !slices.Equal(f.labelNames, sm.LabelNames) {
		return mismatch
	}
	values := make([]string, len(sm.LabelValues))
	for i, v := range sm.LabelValues {
		values[i] = strings.ToValidUTF8(v, "\uFFFD")
	}
	key := strings.Join(values, seriesSeparator)
	if _, ok := f.seen[key]; ok {
		return duplicate
	}
	f.seen[key] = struct{}{}
	f.series = append(f.series, seriesValue{labels: values, value: sm.Value})
	return added
}

// take removes the family called name from the set and returns it, or nil.
func (s *familySet) take(name string) *family {
	f := s.fams[name]
	if f == nil {
		return nil
	}
	delete(s.fams, name)
	s.order = slices.DeleteFunc(s.order, func(n string) bool { return n == name })
	return f
}

// names returns the family names in arrival order.
func (s *familySet) names() []string {
	return slices.Clone(s.order)
}

// all returns every family in arrival order.
func (s *familySet) all() []*family {
	out := make([]*family, 0, len(s.order))
	for _, n := range s.order {
		out = append(out, s.fams[n])
	}
	return out
}
