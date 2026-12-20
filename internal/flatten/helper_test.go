package flatten

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

const repoRoot = "../.."

// Inputs of the golden test, the fuzz seeds and the benchmark.
var (
	capturedGlob  = filepath.Join(repoRoot, "test", "data", "semp1-*.txt")
	scenarioGlob  = filepath.Join("..", "semp", "testdata", "semp1-scenarios", "*.xml")
	getterGlob    = filepath.Join("..", "semp", "testdata", "semp1", "*.xml")
	syntheticGlob = filepath.Join("testdata", "synthetic", "*.xml")
)

// moreCookiePlaceholder is where the getter replies of internal/semp take their more-cookie.
const moreCookiePlaceholder = "{{MORE_COOKIE}}"

func loadCatalog(t testing.TB) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// splitReplies returns every rpc-reply document in data, which may hold curl commands and several replies.
func splitReplies(data []byte) [][]byte {
	var out [][]byte
	for {
		start := bytes.Index(data, []byte("<rpc-reply"))
		if start < 0 {
			return out
		}
		data = data[start:]
		end := bytes.Index(data, []byte("</rpc-reply>"))
		if end < 0 {
			return append(out, data)
		}
		end += len("</rpc-reply>")
		out = append(out, data[:end])
		data = data[end:]
	}
}

// commandOf returns the name of the element at rpc-reply/rpc/show/<command>, or "" when the reply has none.
func commandOf(reply []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(reply))
	var stack []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return ""
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
			if len(stack) == 4 && stack[1] == elemRPC && stack[2] == elemShow {
				return t.Name.Local
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
}

// collector gathers the samples of a run.
type collector struct {
	samples []Sample
}

func (c *collector) emit(s Sample) {
	c.samples = append(c.samples, s)
}

// lines renders the samples as sorted "<prom name>{label="value",...} <value>" lines.
func (c *collector) lines() []string {
	out := make([]string, 0, len(c.samples))
	for _, s := range c.samples {
		out = append(out, promLine(s))
	}
	slices.Sort(out)
	return out
}

func promLine(s Sample) string {
	var b strings.Builder
	b.WriteString(s.Metric.PromName)
	if len(s.Labels) > 0 {
		b.WriteByte('{')
		for i, v := range s.Labels {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(s.Metric.Labels[i] + "=" + strconv.QuoteToASCII(v))
		}
		b.WriteByte('}')
	}
	b.WriteString(" " + strconv.FormatFloat(s.Value, 'g', -1, 64))
	return b.String()
}

// goldenLine renders a sample as "<otlp name> <unit> <kind> | <prom line>".
func goldenLine(s Sample) string {
	unit := s.Metric.Unit
	if unit == "" {
		unit = "-"
	}
	return fmt.Sprintf("%s %s %s | %s", s.Metric.OTLPName, unit, s.Metric.Kind, promLine(s))
}

// skipLine renders a skip as "skip <kind> <path> [<text>] [| <sample>]".
func skipLine(s Skip) string {
	line := fmt.Sprintf("skip %s %s", s.Kind, s.Path)
	if s.Kind != SkipUnknownElement && s.Kind != SkipDuplicate {
		line += " " + strconv.QuoteToASCII(s.Text)
	}
	if s.Sample.Metric != nil {
		line += " | " + promLine(s.Sample)
	}
	return line
}

func statsLine(st Stats) string {
	return fmt.Sprintf("stats: pages=%d series=%d unknown_elements=%d duplicate_series=%d page_repeats=%d "+
		"page_conflicts=%d unknown_states=%d bad_values=%d long_labels=%d replaced_chars=%d", st.Pages, st.Series,
		st.UnknownElements, st.DuplicateSeries, st.PageRepeats, st.PageConflicts, st.UnknownStates, st.BadValues,
		st.LongLabels, st.ReplacedChars)
}

// reasonOf returns the Reason of an *Error, "" for nil and "not an *Error" for anything else.
func reasonOf(err error) string {
	if err == nil {
		return ""
	}
	var fe *Error
	if errors.As(err, &fe) {
		return fe.Reason()
	}
	return "not an *Error"
}

// The fixture command "widget": a small reply tree that has every label role, leaf kind and metric kind.
//
//	widget
//	  summary: total (number), healthy (boolean), up (uptime), state (text, states Up=1 Down=0), note (text)
//	  widgets/widget (row; key widget_name <- name; scope vpn_name <- message-vpn, info/message-vpn;
//	                  attr owner <- info/owner)
//	    name, message-vpn, count (number), info/message-vpn, info/owner
//	    parts/part (row; key part_index <- index): index (number, no metric), size (counter)
//	  groups: vpn-name (repeated text), group (row; sibling vpn_name <- vpn-name; key group_name <- name): name, level
//	  primary (const virtual_router=primary): hits
//	  notes/note (row, info metric; text body <- text; text author <- meta/author, author): text, author, meta/author
//	  readings/reading (repeated number leaf; attr raw <- .)
const fixtureCommand = "widget"

func fxLeaf(name string, kind catalog.LeafKind) *catalog.ReplyNode {
	return &catalog.ReplyNode{Name: name, Leaf: kind}
}

// fxMetric is a leaf with a metric; fixtureReply fills in its names and labels.
func fxMetric(name string, kind catalog.LeafKind, states ...catalog.State) *catalog.ReplyNode {
	n := fxLeaf(name, kind)
	n.Metric = &catalog.Metric{Kind: catalog.Gauge, States: states}
	return n
}

func fxElem(name string, kids ...*catalog.ReplyNode) *catalog.ReplyNode {
	n := &catalog.ReplyNode{Name: name, Children: kids}
	for _, k := range kids {
		k.Parent = n
	}
	return n
}

func fxRow(n *catalog.ReplyNode, labels ...catalog.Label) *catalog.ReplyNode {
	n.Row = true
	n.Labels = labels
	return n
}

func fxLabel(role catalog.LabelRole, name string, from ...string) catalog.Label {
	return catalog.Label{Name: name, Role: role, From: from}
}

func fixtureTree() *catalog.ReplyNode {
	counter := fxMetric("size", catalog.Number)
	counter.Metric.Kind = catalog.Counter
	primary := fxElem("primary", fxMetric("hits", catalog.Number))
	primary.Labels = []catalog.Label{{Name: "virtual_router", Role: catalog.ConstLabel, Value: "primary"}}
	note := fxRow(fxElem("note", fxLeaf("text", catalog.Text), fxLeaf("author", catalog.Text),
		fxElem("meta", fxLeaf("author", catalog.Text))))
	note.Info = &catalog.Metric{Kind: catalog.Gauge, Text: []catalog.Label{
		fxLabel(catalog.TextLabel, "body", "text"), fxLabel(catalog.TextLabel, "author", "meta/author", "author")}}
	reading := fxMetric("reading", catalog.Number)
	reading.Row = true
	reading.Labels = []catalog.Label{fxLabel(catalog.AttrLabel, "raw", selfPath)}
	return fxElem(fixtureCommand,
		fxElem("summary", fxMetric("total", catalog.Number), fxMetric("healthy", catalog.Boolean),
			fxMetric("up", catalog.Uptime),
			fxMetric("state", catalog.Text, catalog.State{Text: "Up", Value: 1}, catalog.State{Text: "Down", Value: 0}),
			fxLeaf("note", catalog.Text)),
		fxElem("widgets", fxRow(fxElem("widget",
			fxLeaf("name", catalog.Text), fxLeaf("message-vpn", catalog.Text), fxMetric("count", catalog.Number),
			fxElem("info", fxLeaf("message-vpn", catalog.Text), fxLeaf("owner", catalog.Text)),
			fxElem("parts", fxRow(fxElem("part", fxLeaf("index", catalog.Number), counter),
				fxLabel(catalog.KeyLabel, "part_index", "index")))),
			fxLabel(catalog.KeyLabel, "widget_name", "name"),
			fxLabel(catalog.ScopeLabel, "vpn_name", "message-vpn", "info/message-vpn"),
			fxLabel(catalog.AttrLabel, "owner", "info/owner"))),
		fxElem("groups", fxLeaf("vpn-name", catalog.Text), fxRow(fxElem("group",
			fxLeaf("name", catalog.Text), fxMetric("level", catalog.Number)),
			fxLabel(catalog.SiblingLabel, "vpn_name", "vpn-name"), fxLabel(catalog.KeyLabel, "group_name", "name"))),
		primary,
		fxElem("notes", note),
		fxElem("readings", reading),
	)
}

// fixtureReply fills in the metric names and label lists of a fixture tree the way the generator does and wraps it
// in a command.
func fixtureCommandOf(root *catalog.ReplyNode) *catalog.Command {
	var walk func(n *catalog.ReplyNode, path string, chain []string)
	walk = func(n *catalog.ReplyNode, path string, chain []string) {
		for _, l := range n.Labels {
			chain = append(chain, l.Name)
		}
		otlp := "fx." + strings.ReplaceAll(strings.ReplaceAll(path, "/", "."), "-", "_")
		if m := n.Metric; m != nil && m.OTLPName == "" {
			m.Path, m.OTLPName, m.Labels = path, otlp, slices.Clone(chain)
			m.PromName = catalog.PromName(otlp, m.Unit, m.Kind)
		}
		if m := n.Info; m != nil && m.OTLPName == "" {
			m.Path, m.OTLPName, m.Info = path, otlp+".info", true
			m.Labels = slices.Clone(chain)
			for _, l := range m.Text {
				m.Labels = append(m.Labels, l.Name)
			}
			m.PromName = catalog.PromName(m.OTLPName, "", catalog.Gauge)
		}
		for _, c := range n.Children {
			walk(c, path+"/"+c.Name, slices.Clip(chain))
		}
	}
	walk(root, root.Name, nil)
	return &catalog.Command{Name: root.Name, Platform: catalog.Both,
		Replies: []*catalog.Reply{{Platform: catalog.Both, Root: root}}}
}

func fixturePlan(t testing.TB) *Plan {
	t.Helper()
	pl, err := Compile(fixtureCommandOf(fixtureTree()), catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	return pl
}

// reply wraps the content of the fixture command element in a complete ok reply.
func reply(content string) string {
	return `<rpc-reply semp-version="soltr/10_26"><rpc><show><widget>` + content +
		`</widget></show></rpc><execute-result code="ok"/></rpc-reply>`
}

// runPages runs the pages through one run of pl and returns the samples, the last page, the stats and the error.
func runPages(pl *Plan, opts Options, pages ...string) (*collector, Page, Stats, error) {
	run := pl.NewRun(opts)
	c := &collector{}
	var page Page
	var err error
	for _, p := range pages {
		if page, err = run.Page(strings.NewReader(p), c.emit); err != nil {
			break
		}
	}
	return c, page, run.Stats(), err
}

// failingReader returns data, then err.
type failingReader struct {
	data []byte
	err  error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

var _ io.Reader = (*failingReader)(nil)
