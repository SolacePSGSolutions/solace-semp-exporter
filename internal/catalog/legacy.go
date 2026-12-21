package catalog

import (
	"fmt"
	"slices"
	"strings"
)

// Legacy targets: today's scrape targets (m.<Name>) and the metrics they emit under today's names, from
// overrides/legacy.txt. The flattener compiles the definitions of the targets a request selects into a plan that
// writes the legacy samples; the definitions below hold only what the engine needs, resolved against the schema.

// LegacyValueKind is the form of a legacy metric's value.
type LegacyValueKind string

// Value forms.
const (
	ValuePath     LegacyValueKind = "path"     // a number, boolean or uptime leaf
	ValueEnum     LegacyValueKind = "enum"     // the position of a leaf's text in an enumeration, -1 when not listed
	ValueContains LegacyValueKind = "contains" // 1 when a leaf's text contains Text, else 0
	ValueNumber   LegacyValueKind = "number"   // a text leaf read as a number after trimming spaces and %
	ValueTrimLast LegacyValueKind = "trimlast" // a text leaf without its last character, read as a number
	ValueDerive   LegacyValueKind = "derive"   // a derive function of one or more leaves
	ValueConst    LegacyValueKind = "const"    // a constant
	ValueCount    LegacyValueKind = "count"    // the number of times a row element occurs in its enclosing row
	ValueAny      LegacyValueKind = "any"      // 1 when a row element occurs at least once, else 0
)

// LegacyValue is the value expression of a legacy metric. Paths are element paths below show, written in full.
type LegacyValue struct {
	Kind     LegacyValueKind
	Paths    []string // every kind but const: the leaf(s), or the row element of count and any
	Enum     []string // enum: the list; the value is the position of the text, matched in any case
	EnumName string   // enum: the name the list has in legacy.txt, for the docs
	Text     string   // contains: the text looked for
	Func     string   // derive: the function name
	Const    float64  // const: the value
}

// LegacySourceKind is the form of a legacy label's value.
type LegacySourceKind string

// Label source forms.
const (
	SourcePath   LegacySourceKind = "path"   // the leaf's text as the reply writes it
	SourceConst  LegacySourceKind = "const"  // a constant text
	SourceHost   LegacySourceKind = "host"   // the text before the first ":" of a leaf
	SourceIndex  LegacySourceKind = "index"  // the position, from 0, of a row in its parent
	SourceJoin   LegacySourceKind = "join"   // the texts of leaves joined with Text
	SourceDerive LegacySourceKind = "derive" // a derive function of leaves
)

// LegacyLabel is one label of a label set: its name and where the value comes from. A label of an absent leaf is the
// empty string.
type LegacyLabel struct {
	Name  string
	Kind  LegacySourceKind
	Paths []string // path, host, join, derive: the leaves; index: the row element
	Text  string   // const: the text
	Seps  []string // join: the text between the leaves, one fewer than Paths
	Func  string   // derive: the function name
}

// LegacySet is a named label set, in today's label order.
type LegacySet struct {
	Name   string
	Labels []LegacyLabel
}

// LegacyOp is the operator of a filter condition.
type LegacyOp string

// Filter operators.
const (
	OpEqual   LegacyOp = "="       // the leaf's text equals Text (an absent leaf reads "")
	OpContain LegacyOp = "~"       // the leaf's text contains Text
	OpDiffer  LegacyOp = "!="      // the leaf's text differs from Text
	OpPresent LegacyOp = "present" // the element occurs in its enclosing row
	OpAbsent  LegacyOp = "absent"  // the element does not occur in its enclosing row
)

// LegacyCond is one condition of a filter.
type LegacyCond struct {
	Path string
	Op   LegacyOp
	Text string
}

// LegacyFilter is a named list of conditions; a sample is emitted when every one holds.
type LegacyFilter struct {
	Name  string
	Conds []LegacyCond
}

// LegacyMetric is one metric of a legacy target under today's name. The value goes through, in order: parse, Scale
// (multiply), Div (divide), Round (math.Round). A value that does not parse drops the sample, or reads 0 with BadZero.
type LegacyMetric struct {
	Name    string // today's Prometheus name
	Kind    MetricKind
	Help    string
	Value   LegacyValue
	Set     string  // the label set, empty for none
	Filter  string  // the filter, empty for none
	Scale   float64 // 0 for none
	Div     float64 // 0 for none
	Round   bool
	BadZero bool
	Only    Platform // Both unless limited to one platform
}

// LegacyTarget is one of today's scrape targets.
type LegacyTarget struct {
	Name     string
	Form     string   // the show value's command and keywords, e.g. queue:stats
	Platform Platform // Both unless the target is limited to one platform
	Sets     []*LegacySet
	Filters  []*LegacyFilter
	Metrics  []*LegacyMetric
}

// Command returns the show command of the target's form.
func (t *LegacyTarget) Command() string {
	cmd, _, _ := strings.Cut(t.Form, ":")
	return cmd
}

// Set returns the label set called name, or nil.
func (t *LegacyTarget) Set(name string) *LegacySet {
	for _, s := range t.Sets {
		if s.Name == name {
			return s
		}
	}
	return nil
}

// FilterByName returns the filter called name, or nil.
func (t *LegacyTarget) FilterByName(name string) *LegacyFilter {
	for _, f := range t.Filters {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// LabelNames returns the label names of a metric's set, in order; nil for a metric without labels.
func (t *LegacyTarget) LabelNames(m *LegacyMetric) []string {
	s := t.Set(m.Set)
	if s == nil {
		return nil
	}
	out := make([]string, len(s.Labels))
	for i, l := range s.Labels {
		out[i] = l.Name
	}
	return out
}

// LegacyTargetsFor selects the legacy targets that write a request's samples. For an m.<alias> request (alias set)
// it is exactly the target called alias, or alias without a V1 suffix, when its form and platform fit; for a show=
// request it is every target of the command whose form is form and whose platform includes p, in file order (the
// union of the targets that share a form). An empty result means the request has no legacy names. Request input
// never creates a target: the result is a subset of the catalog's.
func (c *Command) LegacyTargetsFor(alias, form string, p Platform) []*LegacyTarget {
	var out []*LegacyTarget
	for _, t := range c.Legacy {
		if t.Form != form || !t.Platform.Includes(p) {
			continue
		}
		if alias == "" || t.Name == alias || t.Name+"V1" == alias {
			out = append(out, t)
		}
	}
	return out
}

// LegacyRef is a path of a legacy definition resolved against a reply tree.
type LegacyRef struct {
	Node *ReplyNode
	// Rows are the row elements on the path from the command element to Node, Node included when it is a row.
	Rows []*ReplyNode
}

// Owner returns the row whose frame owns the element: the last of Rows, nil for the command element's own level.
func (r LegacyRef) Owner() *ReplyNode {
	if len(r.Rows) == 0 {
		return nil
	}
	return r.Rows[len(r.Rows)-1]
}

// LegacyResolved is a legacy metric resolved against a reply tree.
type LegacyResolved struct {
	// Scope is the chain of rows the metric belongs to, outer to inner: the rows of its value, or of its
	// labels and conditions for a constant. Its last row is the one whose element the metric is emitted for; an
	// empty Scope means the command element itself.
	Scope  []*ReplyNode
	Value  []LegacyRef   // the value's leaves; for count and any the row element
	Labels [][]LegacyRef // per label of the set, its leaves or row element
	Conds  []LegacyRef   // per condition of the filter
}

// Find returns the element at path (written from the command element, in full) and the rows on the way.
func (r *Reply) Find(path string) (LegacyRef, error) {
	segs := strings.Split(path, "/")
	n := r.Root
	if segs[0] != n.Name {
		return LegacyRef{}, fmt.Errorf("path %s does not start with the command element %s", path, n.Name)
	}
	var rows []*ReplyNode
	if n.Row {
		rows = append(rows, n)
	}
	for _, seg := range segs[1:] {
		n = n.Child(seg)
		if n == nil {
			return LegacyRef{}, fmt.Errorf("path %s: no element %s", path, seg)
		}
		if n.Row {
			rows = append(rows, n)
		}
	}
	return LegacyRef{Node: n, Rows: rows}, nil
}

// Resolve resolves the paths of m (and of its label set and filter in t) against the reply tree and checks them
// against the label rule of the flattener: a source of a label or filter must lie in the metric's row, in an
// enclosing row, or outside every row with no row in between, so that one value stands for a metric's row. It also
// checks the kind of every leaf. The first problem is returned, naming the path.
func (r *Reply) Resolve(t *LegacyTarget, m *LegacyMetric) (*LegacyResolved, error) {
	res := &LegacyResolved{}
	find := func(path string) (LegacyRef, error) { return r.Find(path) }
	for _, p := range m.Value.Paths {
		ref, err := find(p)
		if err != nil {
			return nil, fmt.Errorf("value: %w", err)
		}
		if err := checkValueRef(m.Value.Kind, ref); err != nil {
			return nil, err
		}
		res.Value = append(res.Value, ref)
	}
	if set := t.Set(m.Set); set != nil {
		for _, l := range set.Labels {
			var refs []LegacyRef
			for _, p := range l.Paths {
				ref, err := find(p)
				if err != nil {
					return nil, fmt.Errorf("label %s: %w", l.Name, err)
				}
				if err := checkLabelRef(l.Kind, ref); err != nil {
					return nil, fmt.Errorf("label %s: %w", l.Name, err)
				}
				refs = append(refs, ref)
			}
			res.Labels = append(res.Labels, refs)
		}
	}
	if f := t.FilterByName(m.Filter); f != nil {
		for _, c := range f.Conds {
			ref, err := find(c.Path)
			if err != nil {
				return nil, fmt.Errorf("filter %s: %w", f.Name, err)
			}
			if c.Op != OpPresent && c.Op != OpAbsent && !textKind(ref.Node) {
				return nil, fmt.Errorf("filter %s: %s is not a text, number or boolean leaf", f.Name, c.Path)
			}
			res.Conds = append(res.Conds, ref)
		}
	}
	if err := res.scope(t, m); err != nil {
		return nil, err
	}
	return res, nil
}

// chain returns the rows a reference is owned by: the rows above its element for a counted or tested element (its
// occurrences are counted in the row above it), else the rows on its path.
func chain(ref LegacyRef, counting bool) []*ReplyNode {
	if counting && len(ref.Rows) > 0 && ref.Rows[len(ref.Rows)-1] == ref.Node {
		return ref.Rows[:len(ref.Rows)-1]
	}
	return ref.Rows
}

// scope computes the row chain of the metric and checks that every other reference lies on it.
func (res *LegacyResolved) scope(t *LegacyTarget, m *LegacyMetric) error {
	var others [][]*ReplyNode
	for _, refs := range res.Labels {
		for _, ref := range refs {
			others = append(others, chain(ref, false))
		}
	}
	if f := t.FilterByName(m.Filter); f != nil {
		for i, ref := range res.Conds {
			others = append(others, chain(ref, f.Conds[i].Op == OpPresent || f.Conds[i].Op == OpAbsent))
		}
	}
	var values [][]*ReplyNode
	for _, ref := range res.Value {
		values = append(values, chain(ref, m.Value.Kind == ValueCount || m.Value.Kind == ValueAny))
	}
	var longest []*ReplyNode
	pick := func(cs [][]*ReplyNode) error {
		for _, c := range cs {
			switch {
			case prefixOf(c, longest):
			case prefixOf(longest, c):
				longest = c
			default:
				return fmt.Errorf("the value's sources lie in different rows (%s and %s); a metric has one row",
					rowNames(longest), rowNames(c))
			}
		}
		return nil
	}
	if len(values) > 0 {
		if err := pick(values); err != nil {
			return err
		}
	} else if err := pick(others); err != nil { // a constant takes its row from its labels and conditions
		return err
	}
	res.Scope = longest
	for _, c := range others {
		if !prefixOf(c, longest) {
			return fmt.Errorf("a label or filter source lies in %s, which is not the metric's row or an enclosing row (%s): "+
				"a metric's row has one value of it; use an element of the row or of an enclosing row", rowNames(c),
				rowNames(longest))
		}
	}
	return nil
}

func prefixOf(short, long []*ReplyNode) bool {
	return len(short) <= len(long) && slices.Equal(short, long[:len(short)])
}

func rowNames(rows []*ReplyNode) string {
	if len(rows) == 0 {
		return "no row"
	}
	names := make([]string, len(rows))
	for i, r := range rows {
		names[i] = r.Name
	}
	return "row " + strings.Join(names, "/")
}

func textKind(n *ReplyNode) bool {
	return n.Leaf != "" && n.Leaf != Uptime
}

// checkValueRef checks the element of a value path against the value form.
func checkValueRef(k LegacyValueKind, ref LegacyRef) error {
	n := ref.Node
	switch k {
	case ValueCount, ValueAny:
		if !n.Row {
			return fmt.Errorf("%s(%s): the element is not a row (it never repeats); use a path or a filter", k, n.Path())
		}
	case ValuePath:
		if n.Leaf != Number && n.Leaf != Boolean && n.Leaf != Uptime {
			return fmt.Errorf("%s is %s, not a number, boolean or uptime leaf; use enum, contains, number, trimlast "+
				"or derive for a text leaf", n.Path(), leafWord(n))
		}
	case ValueDerive:
		if !textKind(n) {
			return fmt.Errorf("derive input %s is %s, not a text, number or boolean leaf", n.Path(), leafWord(n))
		}
	default: // enum, contains, number, trimlast
		if !textKind(n) {
			return fmt.Errorf("%s(%s): %s is %s, not a text, number or boolean leaf", k, n.Path(), n.Path(), leafWord(n))
		}
	}
	return nil
}

func checkLabelRef(k LegacySourceKind, ref LegacyRef) error {
	n := ref.Node
	if k == SourceIndex {
		if !n.Row {
			return fmt.Errorf("index(%s): the element is not a row", n.Path())
		}
		return nil
	}
	if !textKind(n) {
		return fmt.Errorf("%s is %s, not a text, number or boolean leaf", n.Path(), leafWord(n))
	}
	return nil
}

func leafWord(n *ReplyNode) string {
	if n.Leaf == "" {
		return "an element with children"
	}
	return "a " + string(n.Leaf) + " leaf"
}
