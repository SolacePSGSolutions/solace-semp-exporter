package flatten

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// selfPath is a label source that names the declaring node's own text.
const selfPath = "."

// node is one element of the compiled reply tree.
type node struct {
	name     string
	rn       *catalog.ReplyNode
	path     string // element path below show, for errors
	depth    int    // 0 for the command element
	parent   *node
	inRow    bool // the node is a row or below one
	leaf     catalog.LeafKind
	metric   *catalog.Metric
	info     *catalog.Metric
	children map[string]*node
	labels   []labelDef // labels declared at this node, in catalog order
	// base is the index of this node's first label in the label list of every metric at or below it: the number of
	// labels its ancestors declare.
	base     int
	targets  []target // label slots this leaf's text fills
	keepText bool     // the leaf's text is needed: a metric, a label source or a sibling source
	// siblingSlot >= 0 marks a leaf whose last text the run keeps, in Run.siblings, for the sibling labels of the
	// rows after it, on this page and the next.
	siblingSlot int
	states      map[string]float64
	textNone    []int // info text labels: the rank of "no value yet" per label
	leg         legacyNode
}

// labelDef is one label declared at a node.
type labelDef struct {
	role        catalog.LabelRole
	value       string // const
	siblingSlot int    // sibling: the slot in Run.siblings
	none        int    // the rank of "no value yet": the number of From candidates
}

// target is one label slot fed by a leaf: label slot of the frame at depth, or text label slot of its info metric.
// rank is the position of the leaf among the label's From candidates; a lower rank wins.
type target struct {
	depth int
	slot  int
	rank  int
	text  bool
}

type compiler struct {
	depth    int
	metrics  map[*catalog.Metric]uint32
	siblings int
	legacy   bool                         // the plan writes legacy names: nodes carry no labels or metrics
	nodes    map[*catalog.ReplyNode]*node // legacy: the compiled node of each catalog node
	plan     *legacyPlan                  // legacy: the compiled definitions
}

// errNoElement marks a label source candidate the tree does not have.
var errNoElement = errors.New("no such element")

// compile builds the node tree of root, then resolves the label sources and checks every metric's label list.
func (c *compiler) compile(root *catalog.ReplyNode) (*node, error) {
	n, err := c.build(root, nil)
	if err != nil {
		return nil, err
	}
	if err := c.resolve(n, nil); err != nil {
		return nil, err
	}
	return n, nil
}

// build compiles the element tree below rn. Two children of one name are refused: a reply element could only ever
// match the first.
func (c *compiler) build(rn *catalog.ReplyNode, parent *node) (*node, error) {
	n := &node{name: rn.Name, rn: rn, parent: parent, inRow: rn.Row, leaf: rn.Leaf, metric: rn.Metric, info: rn.Info,
		siblingSlot: -1}
	n.leg = newLegacyNode()
	if c.legacy {
		n.metric, n.info = nil, nil
		c.nodes[rn] = n
	}
	n.path = rn.Name
	if parent != nil {
		n.path = parent.path + "/" + rn.Name
		n.depth = parent.depth + 1
		n.base = parent.base + len(parent.labels)
		n.inRow = n.inRow || parent.inRow
	}
	c.depth = max(c.depth, n.depth)
	for _, l := range rn.Labels {
		if c.legacy {
			break // legacy definitions carry their own labels
		}
		n.labels = append(n.labels, labelDef{role: l.Role, value: l.Value, siblingSlot: -1, none: len(l.From)})
	}
	if len(rn.Children) > 0 {
		n.children = make(map[string]*node, len(rn.Children))
		for _, ch := range rn.Children {
			if _, dup := n.children[ch.Name]; dup {
				return nil, fmt.Errorf("%s: two child elements named %s", n.path, ch.Name)
			}
			child, err := c.build(ch, n)
			if err != nil {
				return nil, err
			}
			n.children[ch.Name] = child
		}
	}
	return n, nil
}

// resolve wires the labels declared on the catalog node rn (compiled as n) to their source leaves and checks the
// metrics of n, then descends. chain holds the label names declared above n.
func (c *compiler) resolve(n *node, chain []string) error {
	rn := n.rn
	for i, l := range rn.Labels {
		if err := c.label(n, i, l); err != nil {
			return fmt.Errorf("%s: label %s: %w", n.path, l.Name, err)
		}
		chain = append(chain, l.Name)
	}
	if n.metric != nil {
		if err := c.metric(n, chain); err != nil {
			return err
		}
		c.metrics[n.metric] = uint32(len(c.metrics))
	}
	if n.info != nil {
		if err := c.infoMetric(n, chain); err != nil {
			return err
		}
		c.metrics[n.info] = uint32(len(c.metrics))
	}
	for _, ch := range rn.Children {
		if err := c.resolve(n.children[ch.Name], slices.Clip(chain)); err != nil {
			return err
		}
	}
	return nil
}

// label wires label i of n.
func (c *compiler) label(n *node, i int, l catalog.Label) error {
	switch l.Role {
	case catalog.ConstLabel:
		return nil
	case catalog.SiblingLabel:
		return c.sibling(n, i, l)
	case catalog.KeyLabel, catalog.ScopeLabel, catalog.AttrLabel:
		return c.sources(n, l, func(rank int) target { return target{depth: n.depth, slot: i, rank: rank} })
	}
	return fmt.Errorf("role %q cannot be declared on a node", l.Role)
}

// sibling wires a sibling label: the run remembers the last text of the parent's child From[0], across pages, as a
// page may start with rows whose source came on the page before. Below a row, a source's text would carry over from
// one row to the next, so that is refused; the catalog has no such label.
func (c *compiler) sibling(n *node, i int, l catalog.Label) error {
	if len(l.From) != 1 {
		return fmt.Errorf("a sibling label needs exactly one source, has %d", len(l.From))
	}
	p := n.parent
	if p == nil {
		return fmt.Errorf("the command element has no siblings")
	}
	if p.inRow {
		return fmt.Errorf("a sibling label below a row (%s) is not supported", p.path)
	}
	src := p.children[l.From[0]]
	if src == nil || !textLeaf(src) {
		return fmt.Errorf("sibling source %s is not a text, number or boolean leaf of %s", l.From[0], p.path)
	}
	if src.siblingSlot < 0 {
		src.siblingSlot = c.siblings
		c.siblings++
		src.keepText = true
	}
	n.labels[i].siblingSlot = src.siblingSlot
	return nil
}

// sources registers a target on the leaf of every From candidate of l, relative to n. A candidate that is not in the
// tree is never present in a reply and is skipped: a labels.txt entry with a glob path lists the candidates of all
// the rows it matches (topic,subscription). At least one candidate must be a leaf of the tree, and none may pass
// through a row.
func (c *compiler) sources(n *node, l catalog.Label, mk func(rank int) target) error {
	if len(l.From) == 0 {
		return fmt.Errorf("no source leaf")
	}
	var errs []error
	for rank, from := range l.From {
		leaf, err := n.find(from)
		if errors.Is(err, errNoElement) {
			errs = append(errs, err)
			continue
		}
		if err != nil {
			return err
		}
		leaf.targets = append(leaf.targets, mk(rank))
		leaf.keepText = true
	}
	if len(errs) == len(l.From) {
		return fmt.Errorf("no source leaf: %w", errors.Join(errs...))
	}
	return nil
}

// find returns the leaf at path below n ("." for n itself). An element on the path that is missing or no leaf gives
// errNoElement; a row on the path is an error of its own, as a row has many values where a label takes one.
func (n *node) find(path string) (*node, error) {
	cur := n
	if path != selfPath {
		for _, seg := range strings.Split(path, "/") {
			next := cur.children[seg]
			if next == nil {
				return nil, fmt.Errorf("source %s: %s has no element %s: %w", path, cur.path, seg, errNoElement)
			}
			if next.rn.Row {
				return nil, fmt.Errorf("source %s passes through the row %s: a label takes one value per row", path,
					next.path)
			}
			cur = next
		}
	}
	if !textLeaf(cur) {
		return nil, fmt.Errorf("source %s: %s is not a text, number or boolean leaf: %w", path, cur.path, errNoElement)
	}
	return cur, nil
}

// textLeaf reports whether a node's text can be a label value: a leaf other than an uptime, whose value is elements.
func textLeaf(n *node) bool {
	return n.leaf != "" && n.leaf != catalog.Uptime
}

// metric checks a leaf metric: on a leaf, a text leaf only with states, labels equal to the chain.
func (c *compiler) metric(n *node, chain []string) error {
	m := n.metric
	switch {
	case n.leaf == "":
		return fmt.Errorf("%s: metric %s on an element with children", n.path, m.OTLPName)
	case n.leaf == catalog.Text && len(m.States) == 0:
		return fmt.Errorf("%s: metric %s on a text leaf without states", n.path, m.OTLPName)
	case !slices.Equal(m.Labels, chain):
		return fmt.Errorf("%s: metric %s has labels %v, its node chain declares %v", n.path, m.OTLPName, m.Labels, chain)
	}
	if len(m.States) > 0 {
		n.states = make(map[string]float64, len(m.States))
		for _, s := range m.States {
			if _, dup := n.states[s.Text]; !dup {
				n.states[s.Text] = s.Value
			}
		}
	}
	n.keepText = true
	return nil
}

// infoMetric wires the text labels of n's info metric and checks its label list.
func (c *compiler) infoMetric(n *node, chain []string) error {
	m := n.info
	want := slices.Clone(chain)
	for i, l := range m.Text {
		if l.Role != catalog.TextLabel {
			return fmt.Errorf("%s: info metric %s: label %s has role %q, want %q", n.path, m.OTLPName, l.Name, l.Role,
				catalog.TextLabel)
		}
		err := c.sources(n, l, func(rank int) target { return target{depth: n.depth, slot: i, rank: rank, text: true} })
		if err != nil {
			return fmt.Errorf("%s: info metric %s: label %s: %w", n.path, m.OTLPName, l.Name, err)
		}
		want = append(want, l.Name)
		n.textNone = append(n.textNone, len(l.From))
	}
	if !slices.Equal(m.Labels, want) {
		return fmt.Errorf("%s: info metric %s has labels %v, want %v", n.path, m.OTLPName, m.Labels, want)
	}
	return nil
}
