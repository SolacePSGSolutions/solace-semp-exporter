package parity_test

// The parity comparison: today's getters against the engine's legacy names, on the same replies.
//
// Today's side runs the getter against the fake broker (runToday), dedupes like Collect and renders the series with a
// Prometheus registry in the text and the OpenMetrics format. The new side resolves the target's alias through
// showcmd, runs the line with legacy names through collect and promout (the legacy plan of the catalog's legacy
// targets) and gets the same two formats. Both outputs are parsed with expfmt and compared: families (name, help,
// type) and series (label names and values, value).
//
// Every difference must match one entry of the exception table (exceptions below), each with its reason. The test
// fails on a difference no entry covers and on an entry that never occurs.

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/collect"
	"solace_semp_exporter/internal/promout"
	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/showcmd"
)

const (
	aliasTable         = "../showcmd/testdata/aliases.ini"
	catalogGlob        = "../flatten/testdata/synthetic/*.xml"
	acceptText         = "text/plain;version=0.0.4"
	acceptOM           = "application/openmetrics-text; version=1.0.0; charset=utf-8"
	comparePage        = 100
	maxCrossCheckLines = 24 // longest OpenMetrics body expfmt's slow decoder reads in the cross-check
)

// statusFamilies are written by promout for every line and have no counterpart in today's getters.
var statusFamilies = map[string]bool{
	"solace_scrape_collector_success":          true,
	"solace_scrape_collector_duration_seconds": true,
	"solace_scrape_collector_error":            true,
	"solace_up":                                true,
}

// ---- exposition parsing ----

type expSample struct {
	labels map[string]string
	value  float64
}

type expFamily struct {
	typ, help string
	samples   []expSample
}

type exposition map[string]*expFamily

// parseExposition parses a Prometheus text body with expfmt, or an OpenMetrics body with parseOpenMetrics.
func parseExposition(contentType, body string) (exposition, error) {
	if strings.HasPrefix(contentType, "application/openmetrics-text") {
		return parseOpenMetrics(body)
	}
	out := exposition{}
	parser := expfmt.NewTextParser(model.UTF8Validation)
	mfs, err := parser.TextToMetricFamilies(strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("text parse: %w", err)
	}
	for name, mf := range mfs {
		out[name] = familyOf(mf)
	}
	return out, nil
}

// parseOpenMetricsExpfmt parses an OpenMetrics body with expfmt's decoder. The decoder runs a grammar parse per line,
// about 3 ms a line and ten times that under the race detector, so the comparison of every run uses parseOpenMetrics
// and TestOpenMetricsParserAgreesWithExpfmt holds the two together on a bounded sample.
func parseOpenMetricsExpfmt(body string) (exposition, error) {
	out := exposition{}
	dec := expfmt.NewDecoder(strings.NewReader(body), expfmt.FmtOpenMetrics_1_0_0)
	for {
		mf := new(dto.MetricFamily)
		if err := dec.Decode(mf); err != nil {
			if err == io.EOF {
				return out, nil
			}
			return nil, fmt.Errorf("OpenMetrics parse: %w", err)
		}
		out[mf.GetName()] = familyOf(mf)
	}
}

var omUnescape = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\"`, `"`)

// parseOpenMetrics reads the subset of OpenMetrics that the exporter writes: # HELP, # TYPE and # EOF lines and
// samples name{label="value",...} value, with the counter suffix _total on the sample of a counter family. Like
// expfmt's decoder it names a counter family by its sample name, with the suffix.
func parseOpenMetrics(body string) (exposition, error) {
	if !strings.HasSuffix(body, "# EOF\n") {
		return nil, fmt.Errorf("OpenMetrics body does not end with # EOF")
	}
	out := exposition{}
	typed := map[string]*expFamily{} // family name -> family, for the sample names of a counter
	family := func(name string) *expFamily {
		f := out[name]
		if f == nil {
			f = &expFamily{typ: "untyped"}
			out[name] = f
		}
		return f
	}
	for _, line := range strings.Split(strings.TrimSuffix(body, "# EOF\n"), "\n") {
		switch {
		case line == "":
		case strings.HasPrefix(line, "# HELP "):
			name, help, _ := strings.Cut(strings.TrimPrefix(line, "# HELP "), " ")
			family(name).help = omUnescape.Replace(help)
		case strings.HasPrefix(line, "# TYPE "):
			name, typ, _ := strings.Cut(strings.TrimPrefix(line, "# TYPE "), " ")
			f := family(name)
			f.typ = typ
			if typ == "unknown" {
				f.typ = "untyped"
			}
			typed[name] = f
		case strings.HasPrefix(line, "#"):
			return nil, fmt.Errorf("OpenMetrics line %q: not HELP, TYPE or EOF", line)
		default:
			name, labels, value, err := splitOpenMetricsSample(line)
			if err != nil {
				return nil, err
			}
			f := typed[name]
			if f == nil {
				if base := strings.TrimSuffix(name, "_total"); base != name && typed[base] != nil && typed[base].typ == "counter" {
					f = typed[base]
				}
			}
			if f == nil {
				f = family(name)
			}
			f.samples = append(f.samples, expSample{labels: labels, value: value})
		}
	}
	for name, f := range out {
		if f.typ == "counter" && !strings.HasSuffix(name, "_total") {
			delete(out, name)
			out[name+"_total"] = f
		}
	}
	return out, nil
}

// splitOpenMetricsSample splits name{l="v",...} value.
func splitOpenMetricsSample(line string) (name string, labels map[string]string, value float64, err error) {
	labels = map[string]string{}
	rest := line
	if i := strings.IndexByte(line, '{'); i >= 0 {
		name, rest = line[:i], line[i+1:]
		for {
			key, after, ok := strings.Cut(rest, `="`)
			if !ok {
				break
			}
			end := 0
			for end < len(after) && after[end] != '"' {
				if after[end] == '\\' {
					end++ // an escaped character
				}
				end++
			}
			if end >= len(after) {
				return "", nil, 0, fmt.Errorf("OpenMetrics sample %q: unterminated label value", line)
			}
			labels[strings.TrimPrefix(key, ",")] = omUnescape.Replace(after[:end])
			rest = after[end+1:]
			if strings.HasPrefix(rest, "}") {
				rest = rest[1:]
				break
			}
		}
	} else {
		name, rest, _ = strings.Cut(line, " ")
		rest = " " + rest
	}
	if _, err := fmt.Sscanf(strings.TrimSpace(rest), "%g", &value); err != nil {
		return "", nil, 0, fmt.Errorf("OpenMetrics sample %q: value: %w", line, err)
	}
	return name, labels, value, nil
}

// ---- today's side ----

// renderToday writes today's deduped series with a registry, as the exporter's HTTP handler does.
func renderToday(run todayRun, contentType string) (string, error) {
	keep := map[string]bool{}
	for _, s := range dedupe(run.Raw) {
		keep[s.Key] = true
	}
	var metrics []prometheus.Metric
	seen := map[string]int{}
	for i, s := range run.Raw {
		if !keep[s.Key] {
			continue
		}
		if j, ok := seen[s.Key]; ok {
			metrics[j] = run.Metrics[i] // the last value wins, the first position stays
			continue
		}
		seen[s.Key] = len(metrics)
		metrics = append(metrics, run.Metrics[i])
	}
	reg := prometheus.NewPedanticRegistry()
	if err := reg.Register(metricsCollector(metrics)); err != nil {
		return "", fmt.Errorf("registering today's metrics: %w", err)
	}
	mfs, err := reg.Gather()
	if err != nil {
		return "", fmt.Errorf("gathering today's metrics: %w", err)
	}
	var buf bytes.Buffer
	enc := expfmt.NewEncoder(&buf, expfmt.Format(contentType))
	for _, mf := range mfs {
		if err := enc.Encode(mf); err != nil {
			return "", fmt.Errorf("encoding today's metrics: %w", err)
		}
	}
	if c, ok := enc.(io.Closer); ok {
		if err := c.Close(); err != nil {
			return "", fmt.Errorf("closing the encoder: %w", err)
		}
	}
	return buf.String(), nil
}

// familyOf reads a parsed family: its type, help and samples.
func familyOf(mf *dto.MetricFamily) *expFamily {
	f := &expFamily{typ: strings.ToLower(mf.GetType().String()), help: mf.GetHelp()}
	for _, m := range mf.GetMetric() {
		s := expSample{labels: map[string]string{}}
		for _, l := range m.GetLabel() {
			s.labels[l.GetName()] = l.GetValue()
		}
		switch {
		case m.Counter != nil:
			s.value = m.GetCounter().GetValue()
		case m.Gauge != nil:
			s.value = m.GetGauge().GetValue()
		case m.Untyped != nil:
			s.value = m.GetUntyped().GetValue()
		}
		f.samples = append(f.samples, s)
	}
	return f
}

type metricsCollector []prometheus.Metric

func (c metricsCollector) Describe(chan<- *prometheus.Desc) {}
func (c metricsCollector) Collect(ch chan<- prometheus.Metric) {
	for _, m := range c {
		ch <- m
	}
}

// ---- the new side ----

// newSide runs lines through collect and promout over a fake broker serving the current reply.
type newSide struct {
	b      *broker
	coll   *collect.Collector
	out    *promout.Output
	client *semp.BrokerClient
	engine *showcmd.Engine
	cat    *catalog.Catalog
	alias  map[string]string
}

func newNewSide(t testing.TB) *newSide {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	engine, err := showcmd.NewEngine(cat, nil)
	if err != nil {
		t.Fatal(err)
	}
	aliases, err := loadAliases(aliasTable)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := collect.NewMetrics()
	coll, err := collect.New(logger, collect.NewPlanCache(cat), m)
	if err != nil {
		t.Fatal(err)
	}
	out, err := promout.New(promout.Options{Catalog: cat, Logger: logger, Metrics: m, SafetyMargin: time.Nanosecond})
	if err != nil {
		t.Fatal(err)
	}
	b := newBroker(t)
	reg := semp.NewBrokerRegistry(semp.BrokerRegistryOptions{ParallelRequests: 4})
	t.Cleanup(reg.Close)
	client, err := reg.Client(b.server.URL, semp.ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return &newSide{b: b, coll: coll, out: out, client: client, engine: engine, cat: cat, alias: aliases}
}

// line resolves a target's alias into a legacy-names line on the platform of the broker kind.
func (n *newSide) line(tg target, hw bool) (collect.Line, error) {
	show := strings.NewReplacer("${vpn}", parityVpnFilter, "${item}", parityItemFilter).Replace(n.alias[tg.Name])
	platform := catalog.Software
	if hw {
		platform = catalog.Appliance
	}
	req, err := n.engine.ResolveString(show, platform)
	if err != nil {
		return collect.Line{}, fmt.Errorf("resolving the alias of %s (%s): %w", tg.Name, show, err)
	}
	return collect.Line{Request: req, Label: tg.Name, Names: collect.NamesLegacy, Alias: tg.Name}, nil
}

// scrapeBody returns the content type and the body of a scrape of the line in the format of accept.
func (n *newSide) scrapeBody(line collect.Line, accept string) (contentType, body string, err error) {
	req := httptest.NewRequest(http.MethodGet, "/solace", nil)
	req.Header.Set("Accept", accept)
	rec := httptest.NewRecorder()
	lines := []collect.Line{line}
	run := func(ctx context.Context, deliver func(collect.Result)) error {
		return n.coll.Run(ctx, n.client, lines, collect.Options{PageSize: comparePage}, deliver)
	}
	if err := n.out.Stream(rec, req, lines, run); err != nil {
		return "", "", fmt.Errorf("streaming the scrape: %w", err)
	}
	return rec.Header().Get("Content-Type"), rec.Body.String(), nil
}

// scrape parses a scrape of the line in the format of accept, the families of the status series left out.
func (n *newSide) scrape(line collect.Line, accept string) (exposition, error) {
	contentType, body, err := n.scrapeBody(line, accept)
	if err != nil {
		return nil, err
	}
	got, err := parseExposition(contentType, body)
	if err != nil {
		return nil, err
	}
	for name := range got {
		if statusFamilies[name] {
			delete(got, name)
		}
	}
	return got, nil
}

// ---- reply cases ----

// replyCase is one reply of the corpus.
type replyCase struct {
	Source string // synthetic, scenario or captured
	Name   string
	Reply  string
	Root   string // the first element below show
	Paths  map[string]bool
	// Platform is the one platform a reply is for ("software" or "appliance"), empty for both.
	Platform string
}

// elementPaths returns every element path below rpc-reply/rpc/show, leaves and empty elements included.
func elementPaths(reply string) (map[string]bool, error) {
	out := map[string]bool{}
	dec := xml.NewDecoder(strings.NewReader(reply))
	var stack []string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("reading reply elements: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			if len(stack) > showPathDepth && stack[0] == elemRPCReply && stack[1] == elemRPC && stack[2] == elemShow {
				out[strings.Join(stack[showPathDepth:], "/")] = true
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
}

func newCase(source, name, reply string) (replyCase, error) {
	paths, err := elementPaths(reply)
	if err != nil {
		return replyCase{}, fmt.Errorf("%s %s: %w", source, name, err)
	}
	root := ""
	for p := range paths {
		if !strings.Contains(p, "/") { // the command element, the only element at the top
			root = p
		}
	}
	return replyCase{Source: source, Name: name, Reply: reply, Root: root, Paths: paths}, nil
}

// replyCorpus loads the synthetic replies of the getters, the scenarios and the captured replies.
func replyCorpus() ([]replyCase, error) {
	var out []replyCase
	seen := map[string]bool{}
	for _, tg := range targets {
		if seen[tg.Getter()] {
			continue
		}
		seen[tg.Getter()] = true
		reply, err := syntheticReply(tg.Getter())
		if err != nil {
			return nil, err
		}
		c, err := newCase("synthetic", tg.Getter(), reply)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	scenarios, err := filepath.Glob(filepath.Join(sempTestdata, "semp1-scenarios", "*.xml"))
	if err != nil {
		return nil, err
	}
	for _, f := range scenarios {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("reading scenario %s: %w", f, err)
		}
		c, err := newCase("scenario", strings.TrimSuffix(filepath.Base(f), ".xml"), string(raw))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	generated, err := filepath.Glob(catalogGlob)
	if err != nil || len(generated) == 0 {
		return nil, fmt.Errorf("no catalog-generated replies match %s: %v", catalogGlob, err)
	}
	for _, f := range generated {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", f, err)
		}
		name := strings.TrimSuffix(filepath.Base(f), ".xml") // <command>[.<platform>]
		c, err := newCase("catalog", name, string(raw))
		if err != nil {
			return nil, err
		}
		if p := strings.TrimPrefix(filepath.Ext(name), "."); p == "software" || p == "appliance" {
			c.Platform = p
		}
		out = append(out, c)
	}
	files, err := filepath.Glob(capturedGlob)
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("no captured replies match %s: %v", capturedGlob, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", f, err)
		}
		for i, reply := range splitReplies(raw) {
			reply = moreCookieRE.ReplaceAllString(reply, "")
			c, err := newCase("captured", fmt.Sprintf("%s#%d", filepath.Base(f), i+1), reply)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// ---- differences ----

type diffKind string

const (
	onlyToday diffKind = "only today"
	onlyNew   diffKind = "only new"
	valueDiff diffKind = "value"
	familyOf_ diffKind = "family"
)

// diff is one difference between today's output and the new output.
type diff struct {
	Kind        diffKind
	Family      string
	Labels      map[string]string // the series' labels (today's for a value difference)
	Today, New  float64
	Description string // a family difference: what differs
}

func (d diff) String() string {
	switch d.Kind {
	case familyOf_:
		return fmt.Sprintf("family %s: %s", d.Family, d.Description)
	case valueDiff:
		return fmt.Sprintf("%s%s: today %v, new %v", d.Family, labelText(d.Labels), d.Today, d.New)
	case onlyToday:
		return fmt.Sprintf("%s%s: only today, value %v", d.Family, labelText(d.Labels), d.Today)
	}
	return fmt.Sprintf("%s%s: only new, value %v", d.Family, labelText(d.Labels), d.New)
}

func labelText(l map[string]string) string {
	keys := sortedKeys(l)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%q", k, l[k])
	}
	return "{" + strings.Join(parts, ",") + "}"
}

// seriesKey identifies a series by its labels.
func seriesKey(l map[string]string) string { return labelText(l) }

// compareExpositions lists every difference between today's and the new exposition.
func compareExpositions(today, got exposition) []diff {
	var out []diff
	names := map[string]bool{}
	for n := range today {
		names[n] = true
	}
	for n := range got {
		names[n] = true
	}
	for _, name := range sortedKeys(names) {
		tf, nf := today[name], got[name]
		if tf != nil && nf != nil {
			if tf.help != nf.help {
				out = append(out, diff{Kind: familyOf_, Family: name,
					Description: fmt.Sprintf("help differs: today %q, new %q", tf.help, nf.help)})
			}
			if tf.typ != nf.typ {
				out = append(out, diff{Kind: familyOf_, Family: name,
					Description: fmt.Sprintf("type differs: today %s, new %s", tf.typ, nf.typ)})
			}
		}
		ts, ns := map[string]expSample{}, map[string]expSample{}
		if tf != nil {
			for _, s := range tf.samples {
				ts[seriesKey(s.labels)] = s
			}
		}
		if nf != nil {
			for _, s := range nf.samples {
				ns[seriesKey(s.labels)] = s
			}
		}
		for _, k := range sortedKeys(ts) {
			s := ts[k]
			switch n, ok := ns[k]; {
			case !ok:
				out = append(out, diff{Kind: onlyToday, Family: name, Labels: s.labels, Today: s.value})
			case n.value != s.value:
				out = append(out, diff{Kind: valueDiff, Family: name, Labels: s.labels, Today: s.value, New: n.value})
			}
		}
		for _, k := range sortedKeys(ns) {
			if _, ok := ts[k]; !ok {
				out = append(out, diff{Kind: onlyNew, Family: name, Labels: ns[k].labels, New: ns[k].value})
			}
		}
	}
	return out
}

// ---- the exception table ----

const (
	reasonBugFix = "getter bug fix"
	reasonAbsent = "absent element"
	reasonHuman  = "decided by the human:"
)

// diffCtx is what an exception sees of the run a difference occurred in.
type diffCtx struct {
	target string
	hw     bool
	tc     replyCase
	lt     *catalog.LegacyTarget // the legacy target: its definitions and label sets
	all    []diff                // every difference of the run
}

// exception is one entry of the table: a named, reasoned difference between today's getter and the legacy names.
type exception struct {
	Reason string // reasonBugFix, reasonAbsent, or reasonHuman followed by the decision
	Target string // "" for every target
	Family string // "" for every family
	Why    string // the getter file:line and what it does wrong, or what the pattern covers
	Match  func(c *diffCtx, d diff) bool
}

// zeroForValue covers a getter that reads a misspelled element and so always emits 0: today 0, new the real value.
func zeroForValue(_ *diffCtx, d diff) bool {
	return d.Kind == valueDiff && d.Today == 0 && d.New != 0
}

// swappedLabels covers a getter that passes label values in the wrong order: the other side has a series of the same
// family with the same value and the same label values in another order.
func swappedLabels(c *diffCtx, d diff) bool {
	if d.Kind != onlyToday && d.Kind != onlyNew {
		return false
	}
	other := onlyNew
	if d.Kind == onlyNew {
		other = onlyToday
	}
	mine := sortedValues(d.Labels)
	for _, o := range c.all {
		if o.Kind != other || o.Family != d.Family || o.Today+o.New != d.Today+d.New {
			continue
		}
		if slices.Equal(mine, sortedValues(o.Labels)) && seriesKey(o.Labels) != seriesKey(d.Labels) {
			return true
		}
	}
	return false
}

func sortedValues(l map[string]string) []string {
	out := make([]string, 0, len(l))
	for _, v := range l {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// sourceAbsent covers a series only today whose source element is not in the reply: today's getter decodes into Go
// structs, so a missing number reads 0 and a missing text reads "" and the series is emitted anyway, while the legacy
// names emit what the broker sent (Decisions, "Absent elements under legacy names"). The reply is checked: the leaves
// that give the series' value are not in it (derive: none of them is).
func sourceAbsent(c *diffCtx, d diff) bool {
	if d.Kind != onlyToday {
		return false
	}
	found := false
	for _, m := range c.lt.Metrics {
		if m.Name != d.Family {
			continue
		}
		found = true
		paths := m.Value.Paths
		if len(paths) == 0 { // a constant: the elements of its labels are its source
			if set := c.lt.Set(m.Set); set != nil {
				for _, l := range set.Labels {
					paths = append(paths, l.Paths...)
				}
			}
		}
		if len(paths) == 0 {
			return false
		}
		for _, p := range paths {
			if c.tc.Paths[p] {
				return false
			}
		}
	}
	return found
}

// addedLabel covers a family whose legacy names add the label name to today's labels: a series only today is covered
// when a new series has its labels plus name and its value (today's value is the last row's), a series only new when
// today has its labels without name.
func addedLabel(name string) func(*diffCtx, diff) bool {
	return func(c *diffCtx, d diff) bool {
		for _, o := range c.all {
			if o.Family != d.Family {
				continue
			}
			switch {
			case d.Kind == onlyToday && o.Kind == onlyNew && o.New == d.Today && sameWithout(o.Labels, d.Labels, name):
				return true
			case d.Kind == onlyNew && o.Kind == onlyToday && sameWithout(d.Labels, o.Labels, name):
				return true
			}
		}
		return false
	}
}

// sameWithout reports whether with holds the label name and, without it, equals without.
func sameWithout(with, without map[string]string, name string) bool {
	if _, ok := with[name]; !ok || len(with) != len(without)+1 {
		return false
	}
	for k, v := range without {
		if with[k] != v {
			return false
		}
	}
	return true
}

// bugFix is one of the 15 getter bugs fixed in the legacy names: the legacy names carry the value or the labels the
// getter meant.
func bugFix(target, family, where, why string, match func(*diffCtx, diff) bool) exception {
	return exception{Reason: reasonBugFix, Target: target, Family: family, Why: where + ": " + why, Match: match}
}

const (
	whyMisspelled = "the xml tag names an element the schema does not have, so the value is always 0"
	whyLabelOrder = "the label values are passed in another order than the labels are declared"
)

var exceptions = []exception{
	bugFix("BridgeDetail", "solace_bridge_detail_remote_connection_state", "getBridgeDetailSemp1.go:104",
		whyLabelOrder+" (local_queue_name, remote_vpn_name)", swappedLabels),
	bugFix("ClientMessageSpoolStats", "solace_client_ingress_out_of_order_messages_received",
		"getClientMessageSpoolStatsSemp1.go:80", whyLabelOrder+" (client_username, client_profile, acl_profile)",
		swappedLabels),
	bugFix("Memory", "solace_system_memory_subscription_usage_percent", "getMemorySemp1.go:62",
		"SubscriptionUsagePercent: "+whyMisspelled, zeroForValue),
	bugFix("RdpInfo", "solace_rdp_total_rest_consumer_outgoing_connections_up", "getRdpInfoSemp1.go:54",
		"total-rest-consumers-outgoing-connections-up: "+whyMisspelled, zeroForValue),
	bugFix("RdpInfo", "solace_rdp_total_rest_consumer_outgoing_connections_configured", "getRdpInfoSemp1.go:55",
		"total-rest-consumers-outgoing-connections-configured: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req", "getReplicationStatsSemp1.go:102",
		"transaction-request: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_success", "getReplicationStatsSemp1.go:103",
		"transaction-request-success: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_success_prepare", "getReplicationStatsSemp1.go:104",
		"transaction-request-success-prepare: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_success_commit", "getReplicationStatsSemp1.go:105",
		"transaction-request-success-commit: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_success_rollback", "getReplicationStatsSemp1.go:106",
		"transaction-request-success-rollback: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_fail", "getReplicationStatsSemp1.go:107",
		"transaction-request-fail: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_fail_prepare", "getReplicationStatsSemp1.go:108",
		"transaction-request-fail-prepare: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_fail_commit", "getReplicationStatsSemp1.go:109",
		"transaction-request-fail-commit: "+whyMisspelled, zeroForValue),
	bugFix("ReplicationStats", "solace_system_replication_xa_req_fail_rollback", "getReplicationStatsSemp1.go:110",
		"transaction-request-fail-rollback: "+whyMisspelled, zeroForValue),
	bugFix("ClientConnections", "", "getClientStatsSemp1.go:111", "a client may have several connection rows (XSD "+
		"maxOccurs unbounded); the getter decodes them into one struct, so a later row overwrites the earlier ones and one "+
		"series shows the last connection. The legacy names add the label foreign_address and show every connection "+
		"(decided 2026-12-21)", addedLabel("foreign_address")),
	{Reason: reasonHuman + " number() accepts a trailing percent sign, getSpoolSemp1.go's ParseFloat does not", Target: "Spool",
		Family: "solace_system_spool_message_count_utilization_percent",
		Why: "getSpoolSemp1.go:105 drops a text such as \"45%\" (ParseFloat fails, no series); number() is shared with Disk, whose " +
			"getter (getDiskSemp1.go:42) trims the sign, so one value form cannot match both. Decided 2026-12-21: keep the " +
			"series, the value is right (a real broker writes plain numbers or \"-\")", Match: func(_ *diffCtx, d diff) bool { return d.Kind == onlyNew }},
	{Reason: reasonHuman + " a software-only leaf is not read on an appliance", Target: "Spool", Family: "solace_system_spool_disk_partition_usage_mate_percent",
		Why: "getSpoolSemp1.go:99 emits it on every broker whose reply has mate-disk-partition-usage; the appliance schema has no such " +
			"element (legacy.txt: only=software), so it appears only in the getter-generated synthetic reply, which holds every " +
			"field of the getter's struct. Decided 2026-12-21: software only, as the schema says", Match: func(c *diffCtx, d diff) bool { return d.Kind == onlyToday && c.hw }},
	{Reason: reasonAbsent, Why: "today's getter emits a series for an element the reply does not have (its struct reads 0 or \"\")",
		Match: sourceAbsent},
}

// exceptionFor returns the index of the first entry that covers d.
func exceptionFor(c *diffCtx, d diff) int {
	for i, e := range exceptions {
		if (e.Target == "" || e.Target == c.target) && (e.Family == "" || e.Family == d.Family) && e.Match(c, d) {
			return i
		}
	}
	return -1
}

// ---- the tests ----

// legacyTarget returns the catalog's legacy target called name.
func legacyTarget(cat *catalog.Catalog, name string) *catalog.LegacyTarget {
	for _, cmd := range cat.Commands {
		for _, lt := range cmd.Legacy {
			if lt.Name == name {
				return lt
			}
		}
	}
	return nil
}

// unlistedGroup collects the differences no exception covers, one group per family and kind.
type unlistedGroup struct {
	count int
	first string
	where []string
}

func TestParityTodayEqualsLegacyNames(t *testing.T) {
	corpus, err := replyCorpus()
	if err != nil {
		t.Fatal(err)
	}
	ns := newNewSide(t)
	roots := map[string]string{} // target -> the first show element of its synthetic reply
	for _, tg := range targets {
		reply, err := syntheticReply(tg.Getter())
		if err != nil {
			t.Fatal(err)
		}
		c, err := newCase("synthetic", tg.Getter(), reply)
		if err != nil {
			t.Fatal(err)
		}
		roots[tg.Name] = c.Root
	}
	formats := []struct{ name, accept string }{{"text", acceptText}, {"openmetrics", acceptOM}}
	used := make([]int, len(exceptions))
	proven := map[string]bool{} // target + " " + family: a run in which today emits the family and the new side agrees
	runs, series := 0, 0
	for _, tg := range targets {
		t.Run(tg.Name, func(t *testing.T) {
			lt := legacyTarget(ns.cat, tg.Name)
			groups := map[string]*unlistedGroup{}
			for _, tc := range corpus {
				if tc.Root == "" || tc.Root != roots[tg.Name] {
					continue
				}
				ns.b.set(tc.Reply)
				for _, hw := range hwVariants(tg.Kind) {
					if tc.Platform != "" && (tc.Platform == "appliance") != hw {
						continue
					}
					today := runToday(ns.b, tg, hw)
					where := fmt.Sprintf("%s %s hw=%v", tc.Source, tc.Name, hw)
					if today.Err != nil && !strings.Contains(today.Err.Error(), "unexpected result") {
						if tc.Source == "catalog" {
							continue // the generated text leaves are not numbers: a getter that parses one fails on them
						}
						t.Errorf("%s: today's getter failed: %v", where, today.Err)
						continue
					}
					line, err := ns.line(tg, hw)
					if err != nil {
						t.Fatal(err)
					}
					for _, f := range formats {
						body, err := renderToday(today, contentTypeOf(f.accept))
						if err != nil {
							t.Errorf("%s: %v", where, err)
							continue
						}
						want, err := parseExposition(contentTypeOf(f.accept), body)
						if err != nil {
							t.Errorf("%s, %s: today's output: %v", where, f.name, err)
							continue
						}
						got, err := ns.scrape(line, f.accept)
						if err != nil {
							t.Errorf("%s, %s: the new output: %v", where, f.name, err)
							continue
						}
						runs++
						for _, fam := range want {
							series += len(fam.samples)
						}
						c := &diffCtx{target: tg.Name, hw: hw, tc: tc, lt: lt, all: compareExpositions(want, got)}
						unproven := map[string]bool{}
						for _, d := range c.all {
							if i := exceptionFor(c, d); i >= 0 {
								used[i]++
								if exceptions[i].Reason != reasonBugFix {
									unproven[d.Family] = true
								}
								if os.Getenv("PARITY_TRACE") != "" && i == len(exceptions)-1 {
									t.Logf("absent: %s: %s", where, d)
								}
								continue
							}
							unproven[d.Family] = true
							key := string(d.Kind) + " " + d.Family
							g := groups[key]
							if g == nil {
								g = &unlistedGroup{first: d.String()}
								groups[key] = g
							}
							g.count++
							if w := where + " " + f.name; len(g.where) < 3 && !slices.Contains(g.where, w) {
								g.where = append(g.where, w)
							}
						}
						for name, fam := range want {
							if len(fam.samples) > 0 && !unproven[name] {
								proven[tg.Name+" "+name] = true
							}
						}
					}
				}
			}
			for _, key := range sortedKeys(groups) {
				g := groups[key]
				t.Errorf("%d differences no exception covers (%s), first: %s\n    on: %s", g.count, key, g.first,
					strings.Join(g.where, "; "))
			}
		})
	}
	// Every family of every legacy target must be proven equal (a bug-fixed one: fixed) on at least one reply.
	for _, tg := range targets {
		var missing []string
		for _, m := range legacyTarget(ns.cat, tg.Name).Metrics {
			if k := tg.Name + " " + m.Name; !proven[k] && !slices.Contains(missing, m.Name) {
				missing = append(missing, m.Name)
			}
		}
		if len(missing) > 0 {
			t.Errorf("%s: %d families never proven on a reply where today emits them and the output agrees: %s", tg.Name,
				len(missing), strings.Join(missing, " "))
		}
	}
	for i, e := range exceptions {
		if used[i] == 0 {
			t.Errorf("exception %d (%s, %s %s) never occurs: remove it", i, e.Reason, e.Target, e.Family)
		}
	}
	if runs == 0 {
		t.Error("no run was compared")
	}
	t.Logf("compared %d runs (%d series of today), exception uses: %v", runs, series, used)
}

// contentTypeOf returns the content type a scrape with this Accept header gets.
func contentTypeOf(accept string) string {
	if strings.HasPrefix(accept, "application/openmetrics-text") {
		return string(expfmt.FmtOpenMetrics_1_0_0)
	}
	return string(expfmt.FmtText)
}

func rootOfReply(t testing.TB, reply string) string {
	t.Helper()
	c, err := newCase("synthetic", "root", reply)
	if err != nil {
		t.Fatal(err)
	}
	return c.Root
}

// TestOpenMetricsParserAgreesWithExpfmt holds parseOpenMetrics to expfmt's decoder: crafted bodies with escapes and
// untyped and counter families, then the bodies of both sides of up to one run per target.
func TestOpenMetricsParserAgreesWithExpfmt(t *testing.T) {
	crafted := "# HELP a_b Help with \\\\ and \\n and \\\" quote.\n# TYPE a_b counter\n" +
		"a_b_total{x=\"va\\\"l\\\\ue\",y=\"\"} 1.5\na_b_total{x=\"z\",y=\"k\"} 2\n" +
		"# HELP g Gauge.\n# TYPE g gauge\ng 7\n# HELP u Untyped.\n# TYPE u unknown\nu{k=\"v\"} -1\n# EOF\n"
	lite, err := parseOpenMetrics(crafted)
	if err != nil {
		t.Fatal(err)
	}
	full, err := parseOpenMetricsExpfmt(crafted)
	if err != nil {
		t.Fatal(err)
	}
	if d := compareExpositions(full, lite); len(d) != 0 {
		t.Errorf("crafted body: the parsers differ: %v", d)
	}
	if lite["a_b_total"] == nil || lite["a_b_total"].typ != "counter" || len(lite["a_b_total"].samples) != 2 {
		t.Errorf("crafted body: counter family = %+v", lite["a_b_total"])
	}

	corpus, err := replyCorpus()
	if err != nil {
		t.Fatal(err)
	}
	ns := newNewSide(t)
	for _, tg := range targets {
		reply, err := syntheticReply(tg.Getter())
		if err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, tc := range corpus {
			if checked == 1 || tc.Root == "" || tc.Root != rootOfReply(t, reply) || tc.Source == "catalog" {
				continue
			}
			ns.b.set(tc.Reply)
			hw := tg.Kind == hardwareBrokerOnly
			today := runToday(ns.b, tg, hw)
			todayBody, err := renderToday(today, contentTypeOf(acceptOM))
			if err != nil || strings.Count(todayBody, "\n") > maxCrossCheckLines {
				continue
			}
			line, err := ns.line(tg, hw)
			if err != nil {
				t.Fatal(err)
			}
			_, body, err := ns.scrapeBody(line, acceptOM)
			if err != nil || strings.Count(body, "\n") > maxCrossCheckLines {
				continue
			}
			for side, text := range map[string]string{"today": todayBody, "new": body} {
				a, errA := parseOpenMetricsExpfmt(text)
				b, errB := parseOpenMetrics(text)
				if errA != nil || errB != nil {
					t.Errorf("%s on %s (%s): expfmt: %v; parseOpenMetrics: %v", tg.Name, tc.Name, side, errA, errB)
					continue
				}
				if d := compareExpositions(a, b); len(d) != 0 {
					t.Errorf("%s on %s (%s): the parsers differ: %v", tg.Name, tc.Name, side, d[0])
				}
			}
			checked++
		}
	}
}

// descriptionsGolden lists every metric family today's getters can emit; completenessSkip names the groups left out.
const descriptionsGolden = "../semp/testdata/golden/metric_descriptions.golden"

// completenessSkip: QueueStatsV2 is SEMP v2 and not part of the rebuild; Global/up is solace_up, which promout writes.
var completenessSkip = []string{"QueueStatsV2/", "Global/up:"}

// TestLegacyCoversEveryTodayFamily fails when a family today's getters can emit has no metric line in legacy.txt.
func TestLegacyCoversEveryTodayFamily(t *testing.T) {
	data, err := os.ReadFile(descriptionsGolden)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, cmd := range cat.Commands {
		for _, lt := range cmd.Legacy {
			for _, m := range lt.Metrics {
				have[m.Name] = true
			}
		}
	}
	checked := 0
lines:
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		for _, skip := range completenessSkip {
			if strings.HasPrefix(line, skip) {
				continue lines
			}
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			t.Fatalf("%s: line %q has no family name", descriptionsGolden, line)
		}
		checked++
		if name := fields[1]; !have[name] {
			t.Errorf("%s has no metric line in overrides/legacy.txt (golden line %q)", name, fields[0])
		}
	}
	if checked < 100 {
		t.Errorf("only %d families checked: is %s the right file?", checked, descriptionsGolden)
	}
}
