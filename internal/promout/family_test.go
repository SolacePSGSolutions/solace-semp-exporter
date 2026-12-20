package promout

import (
	"testing"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/collect"
)

func TestFamilySet(t *testing.T) {
	s := newFamilySet()
	g := func(v float64, labels ...string) Sample {
		return Sample{Name: "m", Help: "h", LabelNames: []string{"a"}, LabelValues: labels, Value: v}
	}
	tests := []struct {
		name   string
		sample Sample
		want   addOutcome
	}{
		{"first", g(1, "x"), added},
		{"another series", g(2, "y"), added},
		{"the same series, the first one wins", g(3, "x"), duplicate},
		{"other label names", Sample{Name: "m", LabelNames: []string{"b"}, LabelValues: []string{"z"}}, mismatch},
		{"a counter under a gauge's name", Sample{Name: "m", Counter: true, LabelNames: []string{"a"}, LabelValues: []string{"z"}}, mismatch},
		{"a value for no label", Sample{Name: "m", LabelNames: []string{"a"}}, mismatch},
		{"invalid UTF-8 is repaired, so it joins its repaired twin", g(4, "\xff"), added},
		{"the repaired twin", g(5, "\uFFFD"), duplicate},
		{"another family", Sample{Name: "n"}, added},
	}
	for _, tt := range tests {
		if got := s.add(tt.sample); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
	if got := s.names(); len(got) != 2 || got[0] != "m" || got[1] != "n" {
		t.Errorf("order %v", got)
	}
	f := s.fams["m"]
	if len(f.series) != 3 || f.series[0].value != 1 || f.series[2].labels[0] != "\uFFFD" {
		t.Errorf("%+v", f.series)
	}
	if s.take("absent") != nil {
		t.Error("take of an absent family")
	}
	if s.take("m") != f || len(s.all()) != 1 || s.all()[0].name != "n" {
		t.Error("take")
	}
}

func TestNewNeedsItsDependencies(t *testing.T) {
	e := newEnv(t, nil, ok(""))
	for name, o := range map[string]Options{
		"catalog": {Logger: e.out.logger, Metrics: e.metrics},
		"logger":  {Catalog: e.out.cat, Metrics: e.metrics},
		"metrics": {Catalog: e.out.cat, Logger: e.out.logger},
	} {
		if _, err := New(o); err == nil {
			t.Errorf("no %s accepted", name)
		}
	}
	out, err := New(Options{Catalog: e.out.cat, Logger: e.out.logger, Metrics: e.metrics})
	if err != nil || out.margin != DefaultSafetyMargin {
		t.Errorf("%v %v", out, err)
	}
	if _, ok := out.legacy.(NoLegacy); !ok {
		t.Errorf("default mapper %T", out.legacy)
	}
}

func TestFamiliesAreCachedPerCommandAndPlatform(t *testing.T) {
	e := newEnv(t, nil, ok(""))
	l := newLine(t, collect.NamesNew, "memory")
	a := e.out.families(l)
	if len(a) == 0 || len(e.out.produces) != 1 {
		t.Fatalf("%d names, %d cache entries", len(a), len(e.out.produces))
	}
	e.out.families(l)
	if len(e.out.produces) != 1 {
		t.Error("the cache grew on a repeated lookup")
	}
	// A command the catalog does not know produces nothing.
	empty, err := New(Options{Catalog: &catalog.Catalog{}, Logger: e.out.logger, Metrics: e.metrics})
	if err != nil {
		t.Fatal(err)
	}
	if got := empty.families(newLine(t, collect.NamesNew, "version")); got != nil {
		t.Errorf("%v", got)
	}
	// A command without a reply on the platform produces nothing either.
	own, err := catalog.Load() // its own copy: the test removes a reply
	if err != nil {
		t.Fatal(err)
	}
	cmd, _ := own.Command("version")
	cmd.Replies = nil
	noReply, err := New(Options{Catalog: own, Logger: e.out.logger, Metrics: e.metrics})
	if err != nil {
		t.Fatal(err)
	}
	if got := noReply.families(newLine(t, collect.NamesNew, "version")); got != nil {
		t.Errorf("%v", got)
	}
}
