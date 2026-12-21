package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
)

// FormatVersion is the catalog.json format this package reads and writes.
const FormatVersion = 1

// catalog.json is plain JSON laid out for review: one schema, type, command header or tree node per line. Trees are
// stored in pre-order with each node's depth ("d"), so a change to one schema element changes one or a few lines.

type wireCatalog struct {
	Format   int            `json:"format"`
	Schemas  []wireSchema   `json:"schemas"`
	Types    []wireType     `json:"types"`
	Excluded []wireExcluded `json:"excluded"`
	Commands []wireCommand  `json:"commands"`
}

type wireSchema struct {
	Role     string   `json:"role"`
	Platform Platform `json:"platform"`
	File     string   `json:"file"`
	Version  string   `json:"version"`
}

type wireType struct {
	Name         string   `json:"name"`
	Base         string   `json:"base"`
	MinLength    *int     `json:"minLength,omitempty"`
	MaxLength    *int     `json:"maxLength,omitempty"`
	MinInclusive string   `json:"minInclusive,omitempty"`
	MaxInclusive string   `json:"maxInclusive,omitempty"`
	Enum         []string `json:"enum,omitempty"`
	Pattern      string   `json:"pattern,omitempty"`
	XSDPattern   string   `json:"xsdPattern,omitempty"`
}

type wirePolicy struct {
	Class  PolicyClass `json:"class"`
	Reason string      `json:"reason,omitempty"`
	Target string      `json:"target,omitempty"`
	Paging bool        `json:"paging,omitempty"`
}

type wireExcluded struct {
	Name     string      `json:"name"`
	Platform Platform    `json:"platform"`
	Reason   string      `json:"reason"`
	Policy   *wirePolicy `json:"policy,omitempty"`
}

type wireCommandHeader struct {
	Name     string      `json:"name"`
	Platform Platform    `json:"platform"`
	Policy   *wirePolicy `json:"policy,omitempty"`
}

type wireCommand struct {
	wireCommandHeader
	Grammars []wireGrammar      `json:"grammars"`
	Replies  []wireReply        `json:"replies"`
	Legacy   []wireLegacyTarget `json:"legacy,omitempty"`
}

// wireLegacyHeader is a legacy target without its metrics, written before the metric lines.
type wireLegacyHeader struct {
	Name     string             `json:"name"`
	Form     string             `json:"form"`
	Platform Platform           `json:"platform,omitempty"` // omitted for both
	Sets     []wireLegacySet    `json:"sets,omitempty"`
	Filters  []wireLegacyFilter `json:"filters,omitempty"`
}

type wireLegacyTarget struct {
	wireLegacyHeader
	Metrics []wireLegacyMetric `json:"metrics"`
}

type wireLegacySet struct {
	Name   string            `json:"name"`
	Labels []wireLegacyLabel `json:"labels"`
}

type wireLegacyLabel struct {
	Name  string           `json:"name"`
	Kind  LegacySourceKind `json:"kind"`
	Paths []string         `json:"paths,omitempty"`
	Text  string           `json:"text,omitempty"`
	Seps  []string         `json:"seps,omitempty"`
	Func  string           `json:"func,omitempty"`
}

type wireLegacyFilter struct {
	Name  string           `json:"name"`
	Conds []wireLegacyCond `json:"conds"`
}

type wireLegacyCond struct {
	Path string   `json:"path"`
	Op   LegacyOp `json:"op"`
	Text string   `json:"text,omitempty"`
}

type wireLegacyValue struct {
	Kind     LegacyValueKind `json:"kind"`
	Paths    []string        `json:"paths,omitempty"`
	Enum     []string        `json:"enum,omitempty"`
	EnumName string          `json:"enumName,omitempty"`
	Text     string          `json:"text,omitempty"`
	Func     string          `json:"func,omitempty"`
	Const    *float64        `json:"const,omitempty"`
}

type wireLegacyMetric struct {
	Name    string          `json:"name"`
	Kind    MetricKind      `json:"kind"`
	Help    string          `json:"help"`
	Value   wireLegacyValue `json:"value"`
	Set     string          `json:"set,omitempty"`
	Filter  string          `json:"filter,omitempty"`
	Scale   float64         `json:"scale,omitempty"`
	Div     float64         `json:"div,omitempty"`
	Round   bool            `json:"round,omitempty"`
	BadZero bool            `json:"bad0,omitempty"`
	Only    Platform        `json:"only,omitempty"`
}

type wireGrammar struct {
	Platform Platform          `json:"platform"`
	VPNSlot  string            `json:"vpnSlot,omitempty"`
	ItemSlot string            `json:"itemSlot,omitempty"`
	Nodes    []wireGrammarNode `json:"nodes"`
}

// wireGrammarHeader is a grammar without its nodes, written before the node lines.
type wireGrammarHeader struct {
	Platform Platform `json:"platform"`
	VPNSlot  string   `json:"vpnSlot,omitempty"`
	ItemSlot string   `json:"itemSlot,omitempty"`
}

type wireGrammarNode struct {
	D       int         `json:"d"`
	Kind    NodeKind    `json:"kind"`
	Name    string      `json:"name,omitempty"`
	Min     *int        `json:"min,omitempty"`
	Max     *int        `json:"max,omitempty"`
	Type    string      `json:"type,omitempty"`
	Default string      `json:"default,omitempty"`
	Policy  *wirePolicy `json:"policy,omitempty"`
}

type wireReply struct {
	Platform Platform        `json:"platform"`
	Nodes    []wireReplyNode `json:"nodes"`
}

type wireReplyNode struct {
	D      int         `json:"d"`
	Name   string      `json:"name"`
	Leaf   LeafKind    `json:"leaf,omitempty"`
	XSD    string      `json:"xsd,omitempty"`
	Enum   []string    `json:"enum,omitempty"`
	Row    bool        `json:"row,omitempty"`
	Labels []wireLabel `json:"labels,omitempty"`
	Metric *wireMetric `json:"metric,omitempty"`
	Info   *wireMetric `json:"info,omitempty"`
}

type wireLabel struct {
	Name  string    `json:"name"`
	Role  LabelRole `json:"role"`
	From  []string  `json:"from,omitempty"`
	Value *string   `json:"value,omitempty"`
}

type wireMetric struct {
	OTLP   string      `json:"otlp"`
	Prom   string      `json:"prom"`
	Unit   string      `json:"unit,omitempty"`
	Kind   MetricKind  `json:"kind"`
	Labels []string    `json:"labels,omitempty"`
	Text   []wireLabel `json:"text,omitempty"`
	States []wireState `json:"states,omitempty"`
}

type wireState struct {
	Text  string  `json:"text"`
	Value float64 `json:"value"`
}

// Encode serializes c deterministically in the catalog.json layout. Parse(Encode(c)) yields an equal catalog.
func Encode(c *Catalog) ([]byte, error) {
	w := &lineWriter{}
	w.raw(fmt.Sprintf("{\"format\":%d,\n", c.Format))

	w.raw("\"schemas\":[\n")
	for i, s := range c.Schemas {
		w.line(wireSchema(s), i < len(c.Schemas)-1)
	}
	w.raw("],\n\"types\":[\n")
	for i, t := range c.Types {
		w.line(toWireType(t), i < len(c.Types)-1)
	}
	w.raw("],\n\"excluded\":[\n")
	for i, e := range c.Excluded {
		w.line(wireExcluded{Name: e.Name, Platform: e.Platform, Reason: e.Reason, Policy: toWirePolicy(e.Policy)},
			i < len(c.Excluded)-1)
	}
	w.raw("],\n\"commands\":[\n")
	for i, cmd := range c.Commands {
		w.open(wireCommandHeader{Name: cmd.Name, Platform: cmd.Platform, Policy: toWirePolicy(cmd.Policy)}, "grammars")
		for j, g := range cmd.Grammars {
			w.open(wireGrammarHeader{Platform: g.Platform, VPNSlot: g.VPNSlot, ItemSlot: g.ItemSlot}, "nodes")
			nodes := grammarLines(g.Root)
			for k, n := range nodes {
				w.line(n, k < len(nodes)-1)
			}
			w.raw("]}")
			w.sep(j < len(cmd.Grammars)-1)
		}
		w.raw("],\"replies\":[\n")
		for j, r := range cmd.Replies {
			w.open(struct {
				Platform Platform `json:"platform"`
			}{r.Platform}, "nodes")
			nodes := replyLines(r.Root)
			for k, n := range nodes {
				w.line(n, k < len(nodes)-1)
			}
			w.raw("]}")
			w.sep(j < len(cmd.Replies)-1)
		}
		w.raw("]")
		if len(cmd.Legacy) > 0 {
			w.raw(",\"legacy\":[\n")
			for j, t := range cmd.Legacy {
				w.open(toWireLegacyHeader(t), "metrics")
				for k, m := range t.Metrics {
					w.line(toWireLegacyMetric(m), k < len(t.Metrics)-1)
				}
				w.raw("]}")
				w.sep(j < len(cmd.Legacy)-1)
			}
			w.raw("]")
		}
		w.raw("}")
		w.sep(i < len(c.Commands)-1)
	}
	w.raw("]}\n")
	return w.buf.Bytes(), w.err
}

// lineWriter writes the line-per-object layout; the first marshalling error sticks.
type lineWriter struct {
	buf bytes.Buffer
	err error
}

func (w *lineWriter) raw(s string) {
	w.buf.WriteString(s)
}

func (w *lineWriter) sep(more bool) {
	if more {
		w.buf.WriteString(",\n")
	} else {
		w.buf.WriteString("\n")
	}
}

func (w *lineWriter) marshal(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil && w.err == nil {
		w.err = fmt.Errorf("encode catalog: %w", err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

func (w *lineWriter) line(v any, more bool) {
	w.buf.Write(w.marshal(v))
	w.sep(more)
}

// open writes v without its closing brace, followed by "field":[ and a newline.
func (w *lineWriter) open(v any, field string) {
	b := w.marshal(v)
	w.buf.Write(bytes.TrimSuffix(b, []byte("}")))
	w.buf.WriteString(",\"" + field + "\":[\n")
}

func toWirePolicy(p Policy) *wirePolicy {
	if p.Class == "" || p.Class == Open {
		return nil
	}
	return &wirePolicy{Class: p.Class, Reason: p.Reason, Target: p.Target, Paging: p.Paging}
}

// fromWirePolicy reads a policy; an absent one is Open, an unknown or missing class is an error, so a consumer never
// mistakes a policy it does not understand for Open.
func fromWirePolicy(p *wirePolicy) (Policy, error) {
	if p == nil {
		return Policy{Class: Open}, nil
	}
	if p.Paging && p.Class != Blocked {
		return Policy{}, fmt.Errorf("policy class %q marked paging (target %q); only blocked can be", p.Class, p.Target)
	}
	switch p.Class {
	case Open, Gated, Blocked:
		return Policy{Class: p.Class, Reason: p.Reason, Target: p.Target, Paging: p.Paging}, nil
	case "":
		return Policy{}, fmt.Errorf("policy without a class (target %q)", p.Target)
	}
	return Policy{}, fmt.Errorf("unknown policy class %q", p.Class)
}

func validNodeKind(k NodeKind) bool {
	return k == Keyword || k == Param || k == Sequence || k == Choice
}

func validLeafKind(k LeafKind) bool {
	return k == "" || k == Number || k == Boolean || k == Text || k == Uptime
}

func validLabelRole(r LabelRole) bool {
	return r == KeyLabel || r == ScopeLabel || r == AttrLabel || r == ConstLabel || r == TextLabel || r == SiblingLabel
}

func toWireType(t *ValueType) wireType {
	return wireType{Name: t.Name, Base: t.Base, MinLength: t.MinLength, MaxLength: t.MaxLength,
		MinInclusive: t.MinInclusive, MaxInclusive: t.MaxInclusive, Enum: t.Enum, Pattern: t.Pattern,
		XSDPattern: t.XSDPattern}
}

func occursPtr(v int) *int {
	if v == 1 {
		return nil
	}
	return &v
}

func occursValue(p *int) int {
	if p == nil {
		return 1
	}
	return *p
}

func grammarLines(root *GrammarNode) []wireGrammarNode {
	var out []wireGrammarNode
	var walk func(n *GrammarNode, d int)
	walk = func(n *GrammarNode, d int) {
		w := wireGrammarNode{D: d, Kind: n.Kind, Name: n.Name, Min: occursPtr(n.Min), Max: occursPtr(n.Max),
			Default: n.Default, Policy: toWirePolicy(n.Policy)}
		if n.Type != nil {
			w.Type = n.Type.Name
		}
		out = append(out, w)
		for _, c := range n.Children {
			walk(c, d+1)
		}
	}
	walk(root, 0)
	return out
}

func toWireLabels(labels []Label) []wireLabel {
	var out []wireLabel
	for _, l := range labels {
		w := wireLabel{Name: l.Name, Role: l.Role, From: l.From}
		if l.Role == ConstLabel {
			v := l.Value
			w.Value = &v
		}
		out = append(out, w)
	}
	return out
}

func toWireMetric(m *Metric) *wireMetric {
	if m == nil {
		return nil
	}
	w := &wireMetric{OTLP: m.OTLPName, Prom: m.PromName, Unit: m.Unit, Kind: m.Kind, Labels: m.Labels,
		Text: toWireLabels(m.Text)}
	for _, s := range m.States {
		w.States = append(w.States, wireState(s))
	}
	return w
}

func replyLines(root *ReplyNode) []wireReplyNode {
	var out []wireReplyNode
	var walk func(n *ReplyNode, d int)
	walk = func(n *ReplyNode, d int) {
		out = append(out, wireReplyNode{D: d, Name: n.Name, Leaf: n.Leaf, XSD: n.XSDType, Enum: n.Enum, Row: n.Row,
			Labels: toWireLabels(n.Labels), Metric: toWireMetric(n.Metric), Info: toWireMetric(n.Info)})
		for _, c := range n.Children {
			walk(c, d+1)
		}
	}
	walk(root, 0)
	return out
}

// Parse reads a catalog in the catalog.json format and links its trees.
func Parse(data []byte) (*Catalog, error) {
	var w wireCatalog
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, fmt.Errorf("parse catalog: %w; regenerate it with CATALOG_UPDATE=1 ./scripts/dev.sh test", err)
	}
	if w.Format != FormatVersion {
		return nil, fmt.Errorf("parse catalog: format %d, want %d; regenerate it with CATALOG_UPDATE=1 ./scripts/dev.sh test",
			w.Format, FormatVersion)
	}
	c := &Catalog{Format: w.Format, byName: map[string]*Command{}}
	for _, s := range w.Schemas {
		c.Schemas = append(c.Schemas, Schema(s))
	}
	types := map[string]*ValueType{}
	for _, t := range w.Types {
		vt := &ValueType{Name: t.Name, Base: t.Base, MinLength: t.MinLength, MaxLength: t.MaxLength,
			MinInclusive: t.MinInclusive, MaxInclusive: t.MaxInclusive, Enum: t.Enum, Pattern: t.Pattern,
			XSDPattern: t.XSDPattern}
		if t.Pattern != "" {
			re, err := regexp.Compile(t.Pattern)
			if err != nil {
				return nil, fmt.Errorf("parse catalog: type %s: pattern %q: %w", t.Name, t.Pattern, err)
			}
			vt.re = re
		}
		types[t.Name] = vt
		c.Types = append(c.Types, vt)
	}
	for _, e := range w.Excluded {
		policy, err := fromWirePolicy(e.Policy)
		if err != nil {
			return nil, fmt.Errorf("parse catalog: excluded command %s: %w", e.Name, err)
		}
		c.Excluded = append(c.Excluded, Excluded{Name: e.Name, Platform: e.Platform, Reason: e.Reason, Policy: policy})
	}
	for _, wc := range w.Commands {
		cmd, err := parseCommand(wc, types)
		if err != nil {
			return nil, fmt.Errorf("parse catalog: command %s: %w", wc.Name, err)
		}
		c.Commands = append(c.Commands, cmd)
		c.byName[cmd.Name] = cmd
	}
	return c, nil
}

func validPlatform(p Platform) bool {
	return p == Software || p == Appliance || p == Both
}

func parseCommand(wc wireCommand, types map[string]*ValueType) (*Command, error) {
	if !validPlatform(wc.Platform) {
		return nil, fmt.Errorf("unknown platform %q", wc.Platform)
	}
	policy, err := fromWirePolicy(wc.Policy)
	if err != nil {
		return nil, err
	}
	cmd := &Command{Name: wc.Name, Platform: wc.Platform, Policy: policy}
	for _, wg := range wc.Grammars {
		if !validPlatform(wg.Platform) {
			return nil, fmt.Errorf("grammar: unknown platform %q", wg.Platform)
		}
		root, err := buildTree(wg.Nodes, func(w wireGrammarNode) int { return w.D },
			func(w wireGrammarNode) (*GrammarNode, error) {
				if !validNodeKind(w.Kind) {
					return nil, fmt.Errorf("element %s has unknown kind %q", w.Name, w.Kind)
				}
				policy, err := fromWirePolicy(w.Policy)
				if err != nil {
					return nil, fmt.Errorf("element %s: %w", w.Name, err)
				}
				n := &GrammarNode{Kind: w.Kind, Name: w.Name, Min: occursValue(w.Min), Max: occursValue(w.Max),
					Policy: policy, Default: w.Default}
				if w.Default != "" && w.Kind != Param {
					return nil, fmt.Errorf("element %s has a default but is a %s, not a param", w.Name, w.Kind)
				}
				if w.Type != "" {
					n.Type = types[w.Type]
					if n.Type == nil {
						return nil, fmt.Errorf("element %s refers to unknown type %q", w.Name, w.Type)
					}
				}
				return n, nil
			},
			func(parent, child *GrammarNode) { parent.Children = append(parent.Children, child) })
		if err != nil {
			return nil, fmt.Errorf("%s grammar: %w", wg.Platform, err)
		}
		for _, slot := range []string{wg.VPNSlot, wg.ItemSlot} {
			if slot != "" && !hasParam(root, slot) {
				return nil, fmt.Errorf("%s grammar: positional slot %q names no parameter of the grammar", wg.Platform, slot)
			}
		}
		cmd.Grammars = append(cmd.Grammars, &Grammar{Platform: wg.Platform, Root: root, VPNSlot: wg.VPNSlot,
			ItemSlot: wg.ItemSlot})
	}
	for _, wr := range wc.Replies {
		if !validPlatform(wr.Platform) {
			return nil, fmt.Errorf("reply: unknown platform %q", wr.Platform)
		}
		root, err := buildTree(wr.Nodes, func(w wireReplyNode) int { return w.D },
			func(w wireReplyNode) (*ReplyNode, error) {
				if !validLeafKind(w.Leaf) {
					return nil, fmt.Errorf("element %s has unknown leaf kind %q", w.Name, w.Leaf)
				}
				labels, err := fromWireLabels(w.Labels)
				if err != nil {
					return nil, fmt.Errorf("element %s: %w", w.Name, err)
				}
				metric, err := fromWireMetric(w.Metric)
				if err != nil {
					return nil, fmt.Errorf("element %s: %w", w.Name, err)
				}
				info, err := fromWireMetric(w.Info)
				if err != nil {
					return nil, fmt.Errorf("element %s: info: %w", w.Name, err)
				}
				return &ReplyNode{Name: w.Name, Leaf: w.Leaf, XSDType: w.XSD, Enum: w.Enum, Row: w.Row, Labels: labels, Metric: metric,
					Info: info}, nil
			},
			func(parent, child *ReplyNode) {
				child.Parent = parent
				parent.Children = append(parent.Children, child)
			})
		if err != nil {
			return nil, fmt.Errorf("%s reply: %w", wr.Platform, err)
		}
		r := &Reply{Platform: wr.Platform, Root: root}
		collectMetrics(root, &r.metrics)
		cmd.Replies = append(cmd.Replies, r)
	}
	for _, wt := range wc.Legacy {
		t, err := parseLegacyTarget(cmd, wt)
		if err != nil {
			return nil, fmt.Errorf("legacy target %s: %w", wt.Name, err)
		}
		cmd.Legacy = append(cmd.Legacy, t)
	}
	return cmd, nil
}

// hasParam reports whether the grammar below n has a parameter called name.
func hasParam(n *GrammarNode, name string) bool {
	if n.Kind == Param && n.Name == name {
		return true
	}
	for _, c := range n.Children {
		if hasParam(c, name) {
			return true
		}
	}
	return false
}

func fromWireLabels(ws []wireLabel) ([]Label, error) {
	var out []Label
	for _, w := range ws {
		if !validLabelRole(w.Role) {
			return nil, fmt.Errorf("label %s has unknown role %q", w.Name, w.Role)
		}
		l := Label{Name: w.Name, Role: w.Role, From: w.From}
		if w.Value != nil {
			l.Value = *w.Value
		}
		out = append(out, l)
	}
	return out, nil
}

func fromWireMetric(w *wireMetric) (*Metric, error) {
	if w == nil {
		return nil, nil
	}
	if w.Kind != Gauge && w.Kind != Counter {
		return nil, fmt.Errorf("metric %s has unknown kind %q", w.OTLP, w.Kind)
	}
	text, err := fromWireLabels(w.Text)
	if err != nil {
		return nil, fmt.Errorf("metric %s: %w", w.OTLP, err)
	}
	m := &Metric{OTLPName: w.OTLP, PromName: w.Prom, Unit: w.Unit, Kind: w.Kind, Labels: w.Labels, Text: text}
	for _, s := range w.States {
		m.States = append(m.States, State(s))
	}
	return m, nil
}

// collectMetrics fills in Metric.Path and Metric.Info and gathers the metrics of the tree in pre-order.
func collectMetrics(n *ReplyNode, out *[]*Metric) {
	if n.Info != nil {
		n.Info.Path = n.Path()
		n.Info.Info = true
		*out = append(*out, n.Info)
	}
	if n.Metric != nil {
		n.Metric.Path = n.Path()
		*out = append(*out, n.Metric)
	}
	for _, c := range n.Children {
		collectMetrics(c, out)
	}
}

// buildTree links nodes stored in pre-order with their depths.
func buildTree[W any, N any](ws []W, depth func(W) int, newNode func(W) (N, error), attach func(parent, child N)) (N, error) {
	var zero N
	if len(ws) == 0 {
		return zero, fmt.Errorf("empty tree")
	}
	var stack []N
	for i, w := range ws {
		d := depth(w)
		if (i == 0) != (d == 0) || d > len(stack) {
			return zero, fmt.Errorf("node %d has depth %d after depth %d", i, d, len(stack)-1)
		}
		n, err := newNode(w)
		if err != nil {
			return zero, fmt.Errorf("node %d: %w", i, err)
		}
		stack = stack[:d]
		if d > 0 {
			attach(stack[d-1], n)
		}
		stack = append(stack, n)
	}
	return stack[0], nil
}
