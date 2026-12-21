package flatten

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/derive"
)

// Legacy plans. A plan compiled WithLegacy writes today's metrics instead of the catalog's: the definitions of the
// selected targets (catalog.LegacyTarget) become ldefs, and the same single pass over the reply emits their samples.
//
// Every definition reads its inputs (leaf texts, element counts, row positions) from slots of the frame of the
// nearest row above them, or of the command element. A definition belongs to one anchor frame, the frame of its
// row (see catalog.Reply.Resolve): it is evaluated when that frame is complete, early when every slot of the frame
// holds a value, at the latest when the element ends. A definition that reads an enclosing row whose slots are not
// complete yet waits at that row, with a copy of its inputs, so buffering stays bounded by one row of each level.
// Counts and the present and absent conditions are only known when the element they count in ends; a definition that
// reads them waits for that.

// maxLegacyDepth bounds the depth of a legacy plan's tree: frame depths are bits of ldef.doneMask.
const maxLegacyDepth = 63

// legacyNode is the legacy state of a compiled node.
type legacyNode struct {
	slot      int // leaf: the slot of its text in the frame of depth owner; -1 for none
	owner     int
	mark      int // element: the slot counting its occurrences in the frame of depth markOwner; -1 for none
	markOwner int
	kid       int  // row: the counter of its occurrences in the frame of its parent; -1 for none
	nkids     int  // the counters the node's frame keeps for its row children
	isOwner   bool // the node's frame holds slots or anchors definitions
	slots     int  // owner: the slots, text slots and counters
	need      int  // owner: the text slots; the frame is complete when all hold a value
	defs      []*ldef
}

func newLegacyNode() legacyNode {
	return legacyNode{slot: -1, mark: -1, kid: -1}
}

type inputKind uint8

const (
	inText inputKind = iota // the text of a leaf
	inMark                  // the occurrence counter of an element
	inIdx                   // the position of a row in its parent
)

// ldInput is one input of a definition.
type ldInput struct {
	kind  inputKind
	depth int // the frame that holds it
	slot  int
	node  *node // the element, for skip reports and row positions
}

type ldValue struct {
	kind   catalog.LegacyValueKind
	ins    []int // indexes into ldef.ins
	enum   []string
	text   string
	fn     derive.ValueFunc
	number float64
}

type ldLabel struct {
	kind catalog.LegacySourceKind
	ins  []int
	text string
	seps []string
	fn   derive.LabelFunc
}

type ldCond struct {
	op   catalog.LegacyOp
	in   int
	text string
}

// ldef is one compiled legacy metric.
type ldef struct {
	meta     *LegacyMetric
	m        *catalog.LegacyMetric
	ins      []ldInput
	value    ldValue
	labels   []ldLabel
	conds    []ldCond
	doneMask uint64 // frame depths whose frames must have ended: they hold a count the definition reads
}

// legacyPlan is the compiled definitions of a plan.
type legacyPlan struct {
	names  map[string]uint32 // metric name -> index, for the series keys
	maxIns int
}

// lval is the content of a slot.
type lval struct {
	text string
	num  float64
	n    int  // a counter: the occurrences; a row position
	set  bool // the element occurred
	ok   bool // a number, boolean or uptime leaf: num is its value
	bad  bool // the leaf has child elements
	long bool // the text is longer than maxTextBytes
}

// linst is a definition waiting for the frames above its anchor: the inputs read so far.
type linst struct {
	d    *ldef
	vals []lval
	have []bool
}

// compileLegacy compiles the legacy definitions of targets on platform p.
func (c *compiler) compileLegacy(cmd *catalog.Command, reply *catalog.Reply, p catalog.Platform, root *node,
	targets []*catalog.LegacyTarget) error {
	if c.depth > maxLegacyDepth {
		return fmt.Errorf("the reply tree is %d elements deep, more than %d", c.depth, maxLegacyDepth)
	}
	if len(targets) == 0 {
		return fmt.Errorf("no legacy target given")
	}
	c.plan = &legacyPlan{names: map[string]uint32{}}
	for _, t := range targets {
		if t.Command() != cmd.Name || !t.Platform.Includes(p) {
			return fmt.Errorf("target %s (form %s, platform %s) does not apply to show %s on %s", t.Name, t.Form,
				t.Platform, cmd.Name, p)
		}
		for _, m := range t.Metrics {
			if !m.Only.Includes(p) {
				continue
			}
			if err := c.legacyDef(reply, root, t, m); err != nil {
				return fmt.Errorf("target %s, metric %s: %w", t.Name, m.Name, err)
			}
		}
	}
	return nil
}

// legacyDef compiles one metric.
func (c *compiler) legacyDef(reply *catalog.Reply, root *node, t *catalog.LegacyTarget, m *catalog.LegacyMetric) error {
	res, err := reply.Resolve(t, m)
	if err != nil {
		return err
	}
	d := &ldef{m: m, meta: &LegacyMetric{Name: m.Name, Help: m.Help, Counter: m.Kind == catalog.Counter,
		Labels: t.LabelNames(m), Path: m.Name}}
	add := func(in ldInput) int {
		d.ins = append(d.ins, in)
		if in.kind == inMark {
			d.doneMask |= 1 << uint(in.depth)
		}
		return len(d.ins) - 1
	}
	v := m.Value
	d.value = ldValue{kind: v.Kind, enum: v.Enum, text: v.Text, number: v.Const}
	counting := v.Kind == catalog.ValueCount || v.Kind == catalog.ValueAny
	for _, ref := range res.Value {
		if counting {
			d.value.ins = append(d.value.ins, add(c.markInput(ref, root)))
		} else {
			d.value.ins = append(d.value.ins, add(c.textInput(ref, root)))
		}
	}
	if len(res.Value) > 0 {
		d.meta.Path = res.Value[0].Node.Path()
	}
	if v.Kind == catalog.ValueDerive {
		f, ok := derive.LookupValue(v.Func)
		if !ok || !f.Accepts(len(v.Paths)) {
			return fmt.Errorf("derive function %q does not exist or does not take %d leaves; the value functions are %s",
				v.Func, len(v.Paths), strings.Join(derive.ValueNames(), ", "))
		}
		d.value.fn = f.Fn
	}
	if v.Kind == catalog.ValueEnum && len(v.Enum) == 0 {
		return fmt.Errorf("the enum list is empty")
	}
	if set := t.Set(m.Set); set != nil {
		for i, l := range set.Labels {
			dl := ldLabel{kind: l.Kind, text: l.Text, seps: l.Seps}
			for _, ref := range res.Labels[i] {
				if l.Kind == catalog.SourceIndex {
					dl.ins = append(dl.ins, add(c.indexInput(ref)))
				} else {
					dl.ins = append(dl.ins, add(c.textInput(ref, root)))
				}
			}
			switch l.Kind {
			case catalog.SourceDerive:
				f, ok := derive.LookupLabel(l.Func)
				if !ok || !f.Accepts(len(l.Paths)) {
					return fmt.Errorf("label %s: derive function %q does not exist or does not take %d leaves; the label "+
						"functions are %s", l.Name, l.Func, len(l.Paths), strings.Join(derive.LabelNames(), ", "))
				}
				dl.fn = f.Fn
			case catalog.SourceJoin:
				if len(l.Seps) != len(l.Paths)-1 {
					return fmt.Errorf("label %s: join has %d paths and %d separators", l.Name, len(l.Paths), len(l.Seps))
				}
			}
			d.labels = append(d.labels, dl)
		}
	}
	if f := t.FilterByName(m.Filter); f != nil {
		for i, cond := range f.Conds {
			dc := ldCond{op: cond.Op, text: cond.Text}
			if cond.Op == catalog.OpPresent || cond.Op == catalog.OpAbsent {
				dc.in = add(c.markInput(res.Conds[i], root))
			} else {
				dc.in = add(c.textInput(res.Conds[i], root))
			}
			d.conds = append(d.conds, dc)
		}
	}
	anchor := root
	if n := len(res.Scope); n > 0 {
		anchor = c.nodes[res.Scope[n-1]]
	}
	anchor.leg.isOwner = true
	anchor.leg.defs = append(anchor.leg.defs, d)
	c.plan.maxIns = max(c.plan.maxIns, len(d.ins))
	if _, ok := c.plan.names[m.Name]; !ok {
		c.plan.names[m.Name] = uint32(len(c.plan.names))
	}
	return nil
}

// ownerNode returns the node whose frame holds the slots of an element below row (the command element for none).
func (c *compiler) ownerNode(row *catalog.ReplyNode, root *node) *node {
	owner := root
	if row != nil {
		owner = c.nodes[row]
	}
	owner.leg.isOwner = true
	return owner
}

// textInput allocates the slot of a leaf's text in its owner frame, once per leaf.
func (c *compiler) textInput(ref catalog.LegacyRef, root *node) ldInput {
	leaf := c.nodes[ref.Node]
	if leaf.leg.slot < 0 {
		owner := c.ownerNode(ref.Owner(), root)
		leaf.leg.slot, leaf.leg.owner = owner.leg.slots, owner.depth
		owner.leg.slots++
		owner.leg.need++
		leaf.keepText = textLeaf(leaf)
	}
	return ldInput{kind: inText, depth: leaf.leg.owner, slot: leaf.leg.slot, node: leaf}
}

// markInput allocates the counter of an element's occurrences in the row above it, once per element.
func (c *compiler) markInput(ref catalog.LegacyRef, root *node) ldInput {
	el := c.nodes[ref.Node]
	if el.leg.mark < 0 {
		rows := ref.Rows
		if len(rows) > 0 && rows[len(rows)-1] == ref.Node {
			rows = rows[:len(rows)-1]
		}
		var above *catalog.ReplyNode
		if len(rows) > 0 {
			above = rows[len(rows)-1]
		}
		owner := c.ownerNode(above, root)
		el.leg.mark, el.leg.markOwner = owner.leg.slots, owner.depth
		owner.leg.slots++
	}
	return ldInput{kind: inMark, depth: el.leg.markOwner, slot: el.leg.mark, node: el}
}

// indexInput counts the occurrences of a row in its parent's frame, for index(<row>).
func (c *compiler) indexInput(ref catalog.LegacyRef) ldInput {
	row := c.nodes[ref.Node]
	if row.parent != nil && row.leg.kid < 0 {
		row.leg.kid = row.parent.leg.nkids
		row.parent.leg.nkids++
	}
	return ldInput{kind: inIdx, depth: row.depth, node: row}
}

// openLegacy runs when the frame of n is opened: its row position, its counters and, for an owner, its slots.
func (pp *pageParser) openLegacy(f *frame, n *node) {
	f.idx = 0
	if n.leg.kid >= 0 {
		pf := &pp.frames[n.depth-1]
		f.idx = pf.kids[n.leg.kid]
		pf.kids[n.leg.kid]++
	}
	if n.leg.nkids > 0 {
		f.kids = resize(f.kids, n.leg.nkids)
	}
	if n.leg.mark >= 0 {
		pp.frames[n.leg.markOwner].lv[n.leg.mark].n++
	}
	if !n.leg.isOwner {
		return
	}
	f.lv = resize(f.lv, n.leg.slots)
	f.lopen, f.ldone = n.leg.need, false
	f.fired = resize(f.fired, len(n.leg.defs))
	f.lpend = f.lpend[:0]
	if f.lopen == 0 {
		pp.legacySettle(f, false)
	}
}

// legacyLeaf stores the text of a leaf that a definition reads, the first one of a repeated element.
func (pp *pageParser) legacyLeaf(f *frame) {
	n := f.node
	owner := &pp.frames[n.leg.owner]
	slot := &owner.lv[n.leg.slot]
	if slot.set {
		return
	}
	v := lval{set: true}
	switch {
	case f.nested:
		v.bad = true
	case f.over:
		v.long, v.text = true, cut(string(f.text))
	default:
		v.text = string(f.text)
		switch n.leaf {
		case catalog.Number:
			v.num, v.ok = parseNumber(v.text)
		case catalog.Boolean:
			v.num, v.ok = parseBool(v.text)
		case catalog.Uptime:
			if v.num, v.ok = f.uptime.seconds(); !v.ok {
				v.text = f.uptime.text()
			}
		}
	}
	*slot = v
	owner.lopen--
	if owner.lopen == 0 {
		pp.legacySettle(owner, false)
		pp.legacyRelease(owner)
	}
}

// closeLegacy runs when an owner frame ends: everything it counts is final now.
func (pp *pageParser) closeLegacy(f *frame) {
	f.ldone = true
	pp.legacySettle(f, true)
	pp.legacyRelease(f)
}

// legacySettle fires the definitions anchored at f that have not fired: all of them when the frame ends, else those
// that need no count once every slot holds a value.
func (pp *pageParser) legacySettle(f *frame, closing bool) {
	for i, d := range f.node.leg.defs {
		if f.fired[i] || !closing && (f.lopen != 0 || d.doneMask&(1<<uint(f.node.depth)) != 0) {
			continue
		}
		f.fired[i] = true
		pp.legacyFire(d)
	}
}

// ready reports whether the frame at depth holds what d reads from it: it has ended, or every slot has a value and
// d reads no count of it.
func (pp *pageParser) legacyReady(d *ldef, depth int) bool {
	f := &pp.frames[depth]
	return f.ldone || f.lopen == 0 && d.doneMask&(1<<uint(depth)) == 0
}

func (pp *pageParser) legacyRead(in ldInput) lval {
	f := &pp.frames[in.depth]
	if in.kind == inIdx {
		return lval{set: true, n: f.idx}
	}
	return f.lv[in.slot]
}

// legacyFire evaluates d at its anchor, or parks it at the innermost enclosing frame that is not ready.
func (pp *pageParser) legacyFire(d *ldef) {
	vals, have := pp.lvals[:len(d.ins)], pp.lhave[:len(d.ins)]
	wait := -1
	for i, in := range d.ins {
		have[i] = in.kind == inIdx || pp.legacyReady(d, in.depth)
		if have[i] {
			vals[i] = pp.legacyRead(in)
		} else {
			wait = max(wait, in.depth)
		}
	}
	if wait < 0 {
		pp.legacyEval(d, vals)
		return
	}
	f := &pp.frames[wait]
	f.lpend = append(f.lpend, &linst{d: d, vals: slices.Clone(vals), have: slices.Clone(have)})
}

// legacyRelease moves on the definitions parked at f.
func (pp *pageParser) legacyRelease(f *frame) {
	if len(f.lpend) == 0 {
		return
	}
	pending := slices.Clone(f.lpend)
	f.lpend = f.lpend[:0]
	for _, inst := range pending {
		wait := -1
		for i, in := range inst.d.ins {
			if inst.have[i] {
				continue
			}
			if pp.legacyReady(inst.d, in.depth) {
				inst.vals[i], inst.have[i] = pp.legacyRead(in), true
			} else {
				wait = max(wait, in.depth)
			}
		}
		if wait < 0 {
			pp.legacyEval(inst.d, inst.vals)
			continue
		}
		w := &pp.frames[wait]
		w.lpend = append(w.lpend, inst)
	}
}

// legacyEval evaluates a definition over its inputs and emits the sample.
func (pp *pageParser) legacyEval(d *ldef, vals []lval) {
	for _, c := range d.conds {
		if !condHolds(c, vals[c.in]) {
			return
		}
	}
	v, ok := pp.legacyValue(d, vals)
	if !ok {
		return
	}
	m := d.m
	if m.Scale != 0 {
		v *= m.Scale
	}
	if m.Div != 0 {
		v /= m.Div
	}
	if m.Round {
		v = math.Round(v)
	}
	s := Sample{Legacy: d.meta, Labels: make([]string, len(d.labels)), Value: v}
	for i, l := range d.labels {
		text, ok := pp.legacyLabel(d, l, vals, s)
		if !ok {
			return
		}
		s.Labels[i] = text
	}
	if pp.err == nil {
		pp.err = pp.run.finish(s, pp.emit)
	}
}

// condHolds evaluates one condition; an absent leaf reads as the empty text.
func condHolds(c ldCond, in lval) bool {
	switch c.op {
	case catalog.OpEqual:
		return in.text == c.text
	case catalog.OpContain:
		return strings.Contains(in.text, c.text)
	case catalog.OpDiffer:
		return in.text != c.text
	case catalog.OpPresent:
		return in.n > 0
	}
	return in.n == 0 // absent
}

// legacyValue computes the value before the options; false when the sample is not emitted: an absent leaf emits
// nothing, a value that does not parse is counted as a bad value and drops the sample, or reads 0 with bad=0.
func (pp *pageParser) legacyValue(d *ldef, vals []lval) (float64, bool) {
	v := d.value
	bad := func(in ldInput, text string) (float64, bool) {
		if d.m.BadZero {
			return 0, true
		}
		pp.badValue(in.node, text)
		return 0, false
	}
	switch v.kind {
	case catalog.ValueConst:
		return v.number, true
	case catalog.ValueCount:
		return float64(vals[v.ins[0]].n), true
	case catalog.ValueAny:
		if vals[v.ins[0]].n > 0 {
			return 1, true
		}
		return 0, true
	case catalog.ValueDerive:
		return pp.legacyDerive(d, vals, bad)
	}
	in, val := d.ins[v.ins[0]], vals[v.ins[0]]
	if !val.set {
		return 0, false
	}
	if val.bad || val.long {
		return bad(in, val.text)
	}
	switch v.kind {
	case catalog.ValuePath:
		if !val.ok {
			return bad(in, val.text)
		}
		return val.num, true
	case catalog.ValueEnum:
		for i, s := range v.enum {
			if strings.EqualFold(val.text, s) {
				return float64(i), true
			}
		}
		return -1, true
	case catalog.ValueContains:
		if strings.Contains(val.text, v.text) {
			return 1, true
		}
		return 0, true
	case catalog.ValueNumber:
		x, ok := parseNumber(strings.TrimSuffix(strings.TrimSpace(val.text), "%"))
		if !ok {
			return bad(in, val.text)
		}
		return x, true
	}
	// trimlast: the text without its last character
	text := val.text
	if text == "" {
		return bad(in, text)
	}
	x, ok := parseNumber(text[:len(text)-1])
	if !ok {
		return bad(in, text)
	}
	return x, true
}

// legacyDerive calls the value function over the texts of its leaves; an absent leaf reads "", and the sample is not
// emitted when every leaf is absent.
func (pp *pageParser) legacyDerive(d *ldef, vals []lval, bad func(ldInput, string) (float64, bool)) (float64, bool) {
	texts := make([]string, len(d.value.ins))
	any := false
	for i, k := range d.value.ins {
		if vals[k].set {
			any = true
			if vals[k].bad || vals[k].long {
				return bad(d.ins[k], vals[k].text)
			}
			texts[i] = vals[k].text
		}
	}
	if !any {
		return 0, false
	}
	x, err := d.value.fn(texts)
	if err != nil {
		return bad(d.ins[d.value.ins[0]], err.Error())
	}
	return x, true
}

// legacyLabel computes one label value; false when the sample is dropped (a text longer than maxTextBytes, or a
// label function that failed).
func (pp *pageParser) legacyLabel(d *ldef, l ldLabel, vals []lval, s Sample) (string, bool) {
	texts := make([]string, len(l.ins))
	for i, k := range l.ins {
		v := vals[k]
		if v.long {
			pp.dropLong(s, longValue{path: d.ins[k].node.path, text: v.text})
			return "", false
		}
		if l.kind == catalog.SourceIndex {
			return strconv.Itoa(v.n), true
		}
		texts[i] = v.text
	}
	switch l.kind {
	case catalog.SourceConst:
		return l.text, true
	case catalog.SourceHost:
		host, _, _ := strings.Cut(texts[0], ":")
		return host, true
	case catalog.SourceJoin:
		var b strings.Builder
		for i, t := range texts {
			if i > 0 {
				b.WriteString(l.seps[i-1])
			}
			b.WriteString(t)
		}
		return b.String(), true
	case catalog.SourceDerive:
		out, err := l.fn(texts)
		if err != nil {
			pp.badValue(d.ins[l.ins[0]].node, err.Error())
			return "", false
		}
		return out, true
	}
	return texts[0], true // path
}
