package parity_test

// Shared helpers: the fake broker, reply walking and rewriting, the series extracted from today's getters.

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"solace_semp_exporter/internal/semp"
	"solace_semp_exporter/internal/semp/semp1fixture"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	parityVpnFilter  = "vpn*"
	parityItemFilter = "item*"
	parityPageSize   = int64(7)

	sempTestdata    = "../semp/testdata"
	capturedGlob    = "../../test/data/semp1-*.txt"
	showPathDepth   = 3 // rpc-reply/rpc/show
	probeSeriesCap  = 100000
	elemRPCReply    = "rpc-reply"
	elemRPC         = "rpc"
	elemShow        = "show"
	moreCookieEmpty = ""
)

// series is one metric series a getter emitted.
type series struct {
	Key         string // PrometheusMetric.Name(): fqName and label values, the dedupe key of Collect
	Name        string
	Help        string
	Kind        string // counter or gauge
	LabelNames  []string
	LabelValues []string
	Value       float64
}

// groupKey identifies the metric a series belongs to: its name and label names.
func (s series) groupKey() string {
	return s.Name + "{" + strings.Join(s.LabelNames, ",") + "}"
}

// broker is a fake SEMP v1 broker that answers every POST with the current reply.
type broker struct {
	mu     sync.Mutex
	reply  string
	server *httptest.Server
}

func newBroker(t testing.TB) *broker {
	t.Helper()
	b := &broker{}
	b.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		b.mu.Lock()
		reply := b.reply
		b.mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(b.server.Close)
	return b
}

func (b *broker) set(reply string) {
	b.mu.Lock()
	b.reply = reply
	b.mu.Unlock()
}

func (b *broker) semp(isHW bool) *semp.Semp {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return semp.NewSemp(logger, b.server.URL, http.Client{}, nil, false, isHW)
}

// constCollector exposes one metric, so a private registry can render it.
type constCollector struct{ m prometheus.Metric }

func (c constCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.m.Desc() }
func (c constCollector) Collect(ch chan<- prometheus.Metric) { ch <- c.m }

var variableLabelsRE = regexp.MustCompile(`variableLabels: \{([^}]*)\}`)

// descLabelNames returns the variable label names of a Desc in declaration order, parsed from Desc.String (the
// Prometheus text model sorts labels by name and so loses the order).
func descLabelNames(d *prometheus.Desc) []string {
	m := variableLabelsRE.FindStringSubmatch(d.String())
	if m == nil || m[1] == "" {
		return nil
	}
	names := strings.Split(m[1], ",")
	for i, n := range names {
		names[i] = strings.TrimSuffix(strings.TrimPrefix(n, "c("), ")")
	}
	return names
}

// toSeries renders one metric a getter emitted.
func toSeries(pm semp.PrometheusMetric) (series, error) {
	m := pm.AsPrometheusMetric()
	reg := prometheus.NewRegistry()
	if err := reg.Register(constCollector{m}); err != nil {
		return series{}, fmt.Errorf("registering %s: %w", m.Desc(), err)
	}
	mfs, err := reg.Gather()
	if err != nil || len(mfs) != 1 || len(mfs[0].GetMetric()) != 1 {
		return series{}, fmt.Errorf("gathering %s: %d families: %w", m.Desc(), len(mfs), err)
	}
	mf, dm := mfs[0], mfs[0].GetMetric()[0]
	s := series{Key: pm.Name(), Name: mf.GetName(), Help: mf.GetHelp(), LabelNames: descLabelNames(m.Desc())}
	byName := map[string]string{}
	for _, lp := range dm.GetLabel() {
		byName[lp.GetName()] = lp.GetValue()
	}
	for _, n := range s.LabelNames {
		s.LabelValues = append(s.LabelValues, byName[n])
	}
	if dm.GetCounter() != nil {
		s.Kind, s.Value = "counter", dm.GetCounter().GetValue()
	} else {
		s.Kind, s.Value = "gauge", dm.GetGauge().GetValue()
	}
	return s, nil
}

// dedupe reproduces Collect: the last value per PrometheusMetric.Name() wins; the order of first appearance stays.
func dedupe(raw []series) []series {
	pos := map[string]int{}
	var out []series
	for _, s := range raw {
		if i, ok := pos[s.Key]; ok {
			out[i] = s
			continue
		}
		pos[s.Key] = len(out)
		out = append(out, s)
	}
	return out
}

// todayRun is the outcome of one getter run.
type todayRun struct {
	Raw     []series            // in emission order, before the dedupe
	Metrics []prometheus.Metric // the metrics of Raw, for rendering today's exposition
	Up      float64
	Err     error
}

// runToday runs one target's getter against the broker's current reply.
func runToday(b *broker, tg target, isHW bool) (run todayRun) {
	ch := make(chan semp.PrometheusMetric, probeSeriesCap)
	defer func() {
		if r := recover(); r != nil {
			run.Err = fmt.Errorf("getter %s panicked: %v", tg.Getter(), r)
		}
	}()
	run.Up, run.Err = tg.Call(b.semp(isHW), ch)
	close(ch)
	for pm := range ch {
		s, err := toSeries(pm)
		if err != nil {
			run.Err = err
			return run
		}
		run.Raw = append(run.Raw, s)
		run.Metrics = append(run.Metrics, pm.AsPrometheusMetric())
	}
	return run
}

// hwVariants returns the isHWBroker values a target is run with: both for any broker.
func hwVariants(k brokerKind) []bool {
	switch k {
	case softwareBrokerOnly:
		return []bool{false}
	case hardwareBrokerOnly:
		return []bool{true}
	}
	return []bool{false, true}
}

// syntheticReply loads the synthetic reply of a getter without its more-cookie placeholder.
func syntheticReply(getter string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(sempTestdata, "semp1", getter+".xml"))
	if err != nil {
		return "", fmt.Errorf("reading the synthetic reply of %s (go generate ./internal/semp creates it): %w", getter, err)
	}
	return strings.Replace(string(raw), semp1fixture.MoreCookiePlaceholder, moreCookieEmpty, 1), nil
}

// scenarioReplies loads the scenario replies of a getter: base name (without .xml) -> reply.
func scenarioReplies(getter string) (map[string]string, error) {
	files, err := filepath.Glob(filepath.Join(sempTestdata, "semp1-scenarios", getter+"-*.xml"))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("reading scenario %s: %w", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".xml")] = string(raw)
	}
	return out, nil
}

// splitReplies cuts a captured file into its <rpc-reply> documents.
func splitReplies(data []byte) []string {
	var out []string
	for {
		start := bytes.Index(data, []byte("<rpc-reply"))
		if start < 0 {
			return out
		}
		data = data[start:]
		end := bytes.Index(data, []byte("</rpc-reply>"))
		if end < 0 {
			return append(out, string(data))
		}
		end += len("</rpc-reply>")
		out = append(out, string(data[:end]))
		data = data[end:]
	}
}

// leaf is one text leaf of a reply: its path below rpc-reply/rpc/show and its text.
type leaf struct {
	Path string
	Text string
}

// walkReply returns the text leaves below rpc-reply/rpc/show in document order and the set of row paths (elements
// that repeat within one parent).
func walkReply(reply string) (leaves []leaf, rows map[string]bool, err error) {
	type frame struct {
		name     string
		id       int
		hasChild bool
		text     strings.Builder
	}
	rows = map[string]bool{}
	counts := map[string]int{}
	var stack []*frame
	nextID := 0
	pathOf := func() string {
		names := make([]string, 0, len(stack))
		for _, f := range stack[showPathDepth:] {
			names = append(names, f.name)
		}
		return strings.Join(names, "/")
	}
	dec := xml.NewDecoder(strings.NewReader(reply))
	for {
		tok, terr := dec.Token()
		if terr == io.EOF {
			return leaves, rows, nil
		}
		if terr != nil {
			return nil, nil, fmt.Errorf("walking reply: %w", terr)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if n := len(stack); n > 0 {
				stack[n-1].hasChild = true
			}
			nextID++
			stack = append(stack, &frame{name: t.Name.Local, id: nextID})
			if len(stack) > showPathDepth && stack[1].name == elemRPC && stack[2].name == elemShow {
				parent := stack[len(stack)-2].id
				key := fmt.Sprintf("%d/%s", parent, t.Name.Local)
				counts[key]++
				if counts[key] > 1 {
					rows[pathOf()] = true
				}
			}
		case xml.CharData:
			if n := len(stack); n > 0 {
				stack[n-1].text.Write(t)
			}
		case xml.EndElement:
			f := stack[len(stack)-1]
			inShow := len(stack) > showPathDepth && stack[0].name == elemRPCReply && stack[1].name == elemRPC &&
				stack[2].name == elemShow
			if text := strings.TrimSpace(f.text.String()); inShow && !f.hasChild && text != "" {
				leaves = append(leaves, leaf{Path: pathOf(), Text: text})
			}
			stack = stack[:len(stack)-1]
		}
	}
}

// rewriteLeaves returns reply with the text of every leaf at the given paths replaced by edit(old text).
func rewriteLeaves(reply string, paths map[string]bool, edit func(old string) string) (string, error) {
	var out strings.Builder
	enc := xml.NewEncoder(&out)
	dec := xml.NewDecoder(strings.NewReader(reply))
	var stack []string
	for {
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("rewriting reply: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > showPathDepth && paths[strings.Join(stack[showPathDepth:], "/")] {
				tok = xml.CharData(edit(strings.TrimSpace(string(t))))
			}
		}
		if err := enc.EncodeToken(xml.CopyToken(tok)); err != nil {
			return "", fmt.Errorf("rewriting reply: %w", err)
		}
	}
	if err := enc.Flush(); err != nil {
		return "", fmt.Errorf("rewriting reply: %w", err)
	}
	return out.String(), nil
}

// sortedKeys returns the keys of a set in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
