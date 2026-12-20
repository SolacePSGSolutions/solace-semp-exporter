package promout

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/collect"
)

// Options configure an Output.
type Options struct {
	Catalog *catalog.Catalog // required
	Logger  *slog.Logger     // required
	Metrics *collect.Metrics // required: the self-metrics the output adds to
	Legacy  LegacyMapper     // nil means NoLegacy
	// SafetyMargin is taken off the scrape timeout of the request to get the deadline of the reply, so that the reply
	// is complete before Prometheus gives up; 0 means DefaultSafetyMargin.
	SafetyMargin time.Duration
}

// Output turns results into Prometheus output. Create it once; it is safe for concurrent use. It caches the
// descriptors of the series it writes, per name and label names, and the families each command can produce.
type Output struct {
	cat     *catalog.Catalog
	logger  *slog.Logger
	metrics *collect.Metrics
	legacy  LegacyMapper
	margin  time.Duration

	mu       sync.Mutex
	descs    map[descKey]*prometheus.Desc
	produces map[producesKey][]string
}

type descKey struct{ name, help, labels string }

type producesKey struct {
	command  string
	platform catalog.Platform
}

// New returns an Output.
func New(opts Options) (*Output, error) {
	if opts.Catalog == nil || opts.Logger == nil || opts.Metrics == nil {
		return nil, errors.New("promout: New needs the catalog, a logger and the self-metrics")
	}
	o := &Output{cat: opts.Catalog, logger: opts.Logger, metrics: opts.Metrics, legacy: opts.Legacy,
		margin: opts.SafetyMargin, descs: map[descKey]*prometheus.Desc{}, produces: map[producesKey][]string{}}
	if o.legacy == nil {
		o.legacy = NoLegacy{}
	}
	if o.margin <= 0 {
		o.margin = DefaultSafetyMargin
	}
	return o, nil
}

// useLegacy reports whether line is written with legacy names: it asks for them and its command has some.
func (o *Output) useLegacy(l collect.Line) bool {
	if l.Names != collect.NamesLegacy {
		return false
	}
	_, ok := o.legacy.LegacyFamilies(l.Request.Command())
	return ok
}

// families returns the names of the families line can produce, from the catalog or the legacy mapping.
func (o *Output) families(l collect.Line) []string {
	command := l.Request.Command()
	if o.useLegacy(l) {
		names, _ := o.legacy.LegacyFamilies(command)
		return names
	}
	key := producesKey{command, l.Request.Platform()}
	o.mu.Lock()
	defer o.mu.Unlock()
	if names, ok := o.produces[key]; ok {
		return names
	}
	var names []string
	if cmd, ok := o.cat.Command(command); ok {
		if reply := cmd.Reply(key.platform); reply != nil {
			for _, m := range reply.Metrics() {
				names = append(names, m.PromName)
			}
		}
	}
	o.produces[key] = names
	return names
}

// samples returns the samples of a successful result under its naming set. A panic of the legacy mapper is
// recovered and returned as an error, and none of the result's samples is used.
func (o *Output) samples(r collect.Result) (out []Sample, err error) {
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, fmt.Errorf("internal error mapping the samples: %v", p)
		}
	}()
	out = make([]Sample, 0, len(r.Samples))
	legacy := o.useLegacy(r.Line)
	for _, s := range r.Samples {
		if legacy {
			out = append(out, o.legacy.MapLegacy(s)...)
		} else {
			out = append(out, newSample(s))
		}
	}
	return out, nil
}

// failResult turns a successful result whose samples could not be written into a failed one (ReasonUnclassified)
// and logs it.
func (o *Output) failResult(r collect.Result, err error) collect.Result {
	o.logger.Error("command failed: its samples could not be written; this is a bug", "command", r.Line.Label,
		"reason", collect.ReasonUnclassified, "err", err)
	r.Samples, r.Reason, r.Err = nil, collect.ReasonUnclassified, err
	return r
}

// desc returns the cached descriptor of a family.
func (o *Output) desc(f *family) *prometheus.Desc {
	key := descKey{f.name, f.help, strings.Join(f.labelNames, seriesSeparator)}
	o.mu.Lock()
	defer o.mu.Unlock()
	d, ok := o.descs[key]
	if !ok {
		d = prometheus.NewDesc(f.name, f.help, f.labelNames, nil)
		o.descs[key] = d
	}
	return d
}

// familyCollector is an unchecked collector over finished families.
type familyCollector struct {
	o    *Output
	fams []*family
}

// Describe sends nothing: the collector is unchecked, as its families change from scrape to scrape.
func (c *familyCollector) Describe(chan<- *prometheus.Desc) {}

func (c *familyCollector) Collect(ch chan<- prometheus.Metric) {
	for _, f := range c.fams {
		d := c.o.desc(f)
		vt := prometheus.GaugeValue
		if f.counter {
			vt = prometheus.CounterValue
		}
		for _, s := range f.series {
			m, err := prometheus.NewConstMetric(d, vt, s.value, s.labels...)
			if err != nil {
				m = prometheus.NewInvalidMetric(d, fmt.Errorf("promout: family %s: %w", f.name, err))
			}
			ch <- m
		}
	}
}

// SnapshotCollector serves a finished result set as a prometheus.Collector. It is unchecked and holds the set it was
// last given; static mode updates it after each poll. Create it once and register it once.
type SnapshotCollector struct {
	o       *Output
	results atomic.Pointer[[]collect.Result]
}

// NewSnapshotCollector returns an empty collector; it exposes nothing until Update.
func (o *Output) NewSnapshotCollector() *SnapshotCollector {
	return &SnapshotCollector{o: o}
}

// Update replaces the result set; the status series follow the order of results. The slice must not be changed
// afterwards.
func (s *SnapshotCollector) Update(results []collect.Result) {
	s.results.Store(&results)
}

// Describe sends nothing: the collector is unchecked.
func (s *SnapshotCollector) Describe(chan<- *prometheus.Desc) {}

// Collect exposes the families of the last result set, then its status series. A series two commands both produced
// is exposed once, the first one winning; it is not counted again, as the same set is served on every scrape. It
// runs in a goroutine of Registry.Gather, so it never panics: a result whose samples cannot be mapped is exposed as
// failed, and any other panic is logged and ends this exposition early.
func (s *SnapshotCollector) Collect(ch chan<- prometheus.Metric) {
	defer func() {
		if p := recover(); p != nil {
			s.o.logger.Error("the snapshot could not be exposed in full; this is a bug", "panic", fmt.Sprint(p))
		}
	}()
	stored := s.results.Load()
	if stored == nil {
		return
	}
	results := slices.Clone(*stored)
	set := newFamilySet()
	for i, r := range results {
		if !r.OK() {
			continue
		}
		if _, err := s.o.addResult(set, r, nil); err != nil {
			results[i] = s.o.failResult(r, err)
		}
	}
	s.o.addStatus(set, results)
	(&familyCollector{o: s.o, fams: set.all()}).Collect(ch)
}

// addResult adds the samples of a successful result to set and returns how many it dropped: a series the set has
// already (the first one wins), a sample that does not fit its family, or a sample of a family in written, the
// families that already went out. When the samples cannot be mapped it adds none and returns the error.
func (o *Output) addResult(set *familySet, r collect.Result, written map[string]struct{}) (int, error) {
	samples, err := o.samples(r)
	if err != nil {
		return 0, err
	}
	dropped := 0
	for _, sm := range samples {
		if _, done := written[sm.Name]; done {
			dropped++
			continue
		}
		switch set.add(sm) {
		case duplicate:
			dropped++
		case mismatch:
			dropped++
			o.logger.Warn("sample dropped: it does not fit its family", "command", r.Line.Label, "family", sm.Name)
		}
	}
	return dropped, nil
}

// addStatus adds the status series of results to set.
func (o *Output) addStatus(set *familySet, results []collect.Result) {
	for _, sm := range statusSamples(results, o.useLegacy) {
		set.add(sm) // two lines with one label give one series, the first one
	}
}
