package catalogen

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

const (
	vpnLabel   = "vpn_name" // the scope label of every row that names its message VPN
	otlpPrefix = "solace"
	infoSuffix = "info"
	selfPath   = "." // a label source naming the element's own text
)

// vpnLeafNames are the text leaves that carry a row's message VPN, in order of preference.
func vpnLeafNames() []string {
	return []string{"vpn-name", "message-vpn", "msg-vpn-name", "message-vpn-name"}
}

// unitSuffix maps a leaf-name suffix to a UCUM unit. strip is the part removed from the name because the Prometheus
// conversion appends the unit word again; keepName leaves the name alone (annotation units, which add no word).
type unitSuffix struct {
	suffix, unit, strip string
	keepName            bool
}

// unitSuffixes is the unit inference table, longest suffixes first. It was built from the frequencies of the real
// leaf names in the 10.26 reply schemas (see docs/CATALOG.md for the hit counts).
func unitSuffixes() []unitSuffix {
	return []unitSuffix{
		{suffix: "-byte-rate-per-second", unit: "By/s", strip: "-per-second"},
		{suffix: "-bytes-per-second", unit: "By/s"},
		{suffix: "-rate-per-second", unit: "{message}/s", strip: "-per-second"},
		{suffix: "-byte-rate-per-minute", unit: "By/min", strip: "-per-minute"},
		{suffix: "-rate-per-minute", unit: "{message}/min", strip: "-per-minute"},
		{suffix: "-in-bytes", unit: "By"},
		{suffix: "-bytes", unit: "By"},
		{suffix: "-in-kb", unit: "KiBy"}, // kibibytes: today's getDiskAlarm multiplies by 1024
		{suffix: "-in-KB", unit: "KiBy"},
		{suffix: "-in-mb", unit: "MBy"},
		{suffix: "-mb", unit: "MBy"}, // megabytes: today's getGlobalStats multiplies the spool quota by 1,000,000
		{suffix: "-percentage", unit: "%"},
		{suffix: "-percent", unit: "%"},
		{suffix: "-in-seconds", unit: "s"},
		{suffix: "-seconds", unit: "s"},
		{suffix: "-sec", unit: "s"},
		{suffix: "-s", unit: "s"},
		{suffix: "-ms", unit: "ms"},
		{suffix: "-us", unit: "us"},
		{suffix: "-ns", unit: "ns"},
		{suffix: "-minutes", unit: "min"},
		{suffix: "-hours", unit: "h"},
		{suffix: "-days", unit: "d"},
		{suffix: "-msgs", unit: "{message}", keepName: true},
		{suffix: "-messages", unit: "{message}", keepName: true},
	}
}

// inferUnit returns the unit a leaf name's suffix implies and the name without the unit words the Prometheus
// conversion appends again. A name that is only a unit word ("secs") gets no unit.
func inferUnit(name string) (unit, rest string) {
	u, ok := unitRule(name)
	switch {
	case !ok:
		return "", name
	case u.keepName:
		return u.unit, name
	case u.strip != "":
		return u.unit, strings.TrimSuffix(name, u.strip)
	default:
		return u.unit, strings.TrimSuffix(name, u.suffix)
	}
}

// unitRule returns the first unit rule whose suffix a leaf name has.
func unitRule(name string) (unitSuffix, bool) {
	for _, u := range unitSuffixes() {
		if strings.HasSuffix(name, u.suffix) && len(name) > len(u.suffix) {
			return u, true
		}
	}
	return unitSuffix{}, false
}

// isPlural reports whether container is the plural or -list form of row (queues/queue, entries/entry,
// remote-message-vpn-list/remote-message-vpn).
func isPlural(container, row string) bool {
	return container == row+"s" || container == row+"es" || container == row+"-list" ||
		(strings.HasSuffix(row, "y") && container == strings.TrimSuffix(row, "y")+"ies")
}

// labelSafe turns an element name or relative path into a label name: every character outside [a-zA-Z0-9_] -> '_'.
func labelSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if isNameChar(r) {
			return r
		}
		return '_'
	}, s)
}

// walkCtx is what the metric builder knows on its way down a reply tree.
type walkCtx struct {
	labels      []string // label names declared above, outer first
	consts      []string // name=value of the const labels declared above
	info        bool     // inside a branch without numbers: rows give info metrics
	owner       *owner   // the info metric collecting text leaves
	branchOwner bool     // the node is a branch of a command whose content is a choice
}

// owner collects the text labels of one info metric.
type owner struct {
	node   *catalog.ReplyNode
	labels []string
	consts []string
	own    bool // the node declares labels of its own
	text   []catalog.Label
}

type recorded struct {
	m      *catalog.Metric
	consts string
	named  bool // the OTLP name comes from names.txt
}

// metricBuilder computes the labels and metric definitions of the reply trees of one platform.
type metricBuilder struct {
	ov        *overrides
	platform  catalog.Platform
	constDrop map[*catalog.ReplyNode]bool // nodes whose name moved into a const label
	labelLeaf map[*catalog.ReplyNode]bool // leaves used as label sources: not metrics, not info text
	all       []recorded
}

func newMetricBuilder(ov *overrides, p catalog.Platform) *metricBuilder {
	return &metricBuilder{ov: ov, platform: p, constDrop: map[*catalog.ReplyNode]bool{},
		labelLeaf: map[*catalog.ReplyNode]bool{}}
}

// command computes the labels and metrics of one command's reply tree. branch numbers the root's children by choice
// alternative; choice says the root's content is a choice, so a container branch owns its own info metric.
func (b *metricBuilder) command(root *catalog.ReplyNode, branch map[*catalog.ReplyNode]int, choice bool) error {
	b.applyConsts(root)
	if err := b.siblingLeaves(root); err != nil {
		return err
	}
	textOnly := map[int]bool{}
	for _, c := range root.Children {
		if _, seen := textOnly[branch[c]]; !seen {
			textOnly[branch[c]] = true
		}
		if b.hasMetricLeaf(c) {
			textOnly[branch[c]] = false
		}
	}
	ctx := b.enter(root, walkCtx{})
	rootOwner := &owner{node: root, labels: ctx.labels, consts: ctx.consts, own: len(root.Labels) > 0}
	for _, c := range root.Children {
		if b.labelLeaf[c] {
			continue
		}
		cctx := ctx
		if textOnly[branch[c]] {
			cctx.info, cctx.owner = true, rootOwner
			cctx.branchOwner = choice && c.Leaf == "" && !c.Row
		}
		if err := b.visit(c, cctx); err != nil {
			return err
		}
	}
	return b.finishOwner(rootOwner)
}

// applyConsts attaches the const labels of labels.txt.
func (b *metricBuilder) applyConsts(n *catalog.ReplyNode) {
	p := n.Path()
	for _, e := range b.ov.consts {
		if matchPath(e.path, p) {
			b.ov.use(e.entry)
			n.Labels = append(n.Labels, catalog.Label{Name: e.label, Role: catalog.ConstLabel, Value: e.value})
			b.constDrop[n] = true
		}
	}
	for _, c := range n.Children {
		b.applyConsts(c)
	}
}

// enter adds the labels declared at n to the context.
func (b *metricBuilder) enter(n *catalog.ReplyNode, ctx walkCtx) walkCtx {
	ctx.labels, ctx.consts = slices.Clone(ctx.labels), slices.Clone(ctx.consts)
	for _, l := range n.Labels {
		ctx.labels = append(ctx.labels, l.Name)
		if l.Role == catalog.ConstLabel {
			ctx.consts = append(ctx.consts, l.Name+"="+l.Value)
		}
	}
	return ctx
}

func (b *metricBuilder) visit(n *catalog.ReplyNode, ctx walkCtx) error {
	if n.Row && n.Leaf == "" {
		if err := b.rowLabels(n, ctx); err != nil {
			return err
		}
	}
	ctx = b.enter(n, ctx)
	if n.Leaf != "" {
		return b.leaf(n, ctx)
	}
	if err := b.siblingLeaves(n); err != nil {
		return err
	}
	var own *owner
	if ctx.info && (n.Row || ctx.branchOwner) {
		own = &owner{node: n, labels: ctx.labels, consts: ctx.consts, own: len(n.Labels) > 0}
		ctx.owner = own
	}
	ctx.branchOwner = false
	for _, c := range n.Children {
		if b.labelLeaf[c] {
			continue
		}
		if err := b.visit(c, ctx); err != nil {
			return err
		}
	}
	if own != nil {
		return b.finishOwner(own)
	}
	return nil
}

// rowLabels resolves the key, scope and attribute labels of a repeated row.
func (b *metricBuilder) rowLabels(n *catalog.ReplyNode, ctx walkCtx) error {
	p := n.Path()
	singleton := b.singleton(p)
	var keys []catalog.Label
	heuristic := false
	for _, e := range b.ov.keys {
		if !matchPath(e.path, p) {
			continue
		}
		b.ov.use(e.entry)
		if err := b.checkSources(n, e); err != nil {
			return err
		}
		keys = append(keys, catalog.Label{Name: e.label, Role: catalog.KeyLabel, From: e.leaves})
	}
	if len(keys) == 0 && !singleton {
		if src, name := heuristicKey(n); src != "" {
			keys, heuristic = []catalog.Label{{Name: name, Role: catalog.KeyLabel, From: []string{src}}}, true
		}
	}
	var siblings []catalog.Label
	for _, e := range b.ov.siblings {
		if matchPath(e.path, p) {
			b.ov.use(e.entry)
			siblings = append(siblings, catalog.Label{Name: e.label, Role: catalog.SiblingLabel, From: e.leaves})
		}
	}
	hasVPN := slices.ContainsFunc(siblings, func(l catalog.Label) bool { return l.Name == vpnLabel })
	hasKeyVPN := slices.ContainsFunc(keys, func(l catalog.Label) bool { return l.Name == vpnLabel })
	var scope []string
	explicit := false
	if !slices.Contains(ctx.labels, vpnLabel) && !hasKeyVPN && !hasVPN {
		if e, ok := b.labelEntryFor(b.ov.scopes, p); ok {
			if err := b.checkAllSources(n, e); err != nil {
				return err
			}
			scope, explicit = e.leaves, true
		} else {
			scope = scopeSources(n)
		}
	}
	if heuristic && !explicit && len(scope) > 0 && keys[0].From[0] == scope[0] {
		keys = nil // the row is a message VPN: vpn_name identifies it
	}
	var labels []catalog.Label
	labels = append(labels, keys...)
	labels = append(labels, siblings...)
	if len(scope) > 0 {
		labels = append(labels, catalog.Label{Name: vpnLabel, Role: catalog.ScopeLabel, From: scope})
	}
	for _, e := range b.ov.attrs {
		if !matchPath(e.path, p) {
			continue
		}
		b.ov.use(e.entry)
		if err := b.checkSources(n, e); err != nil {
			return err
		}
		labels = append(labels, catalog.Label{Name: e.label, Role: catalog.AttrLabel, From: e.leaves})
	}
	if len(keys) == 0 && len(siblings) == 0 && len(scope) == 0 && !singleton && !ctx.info && b.hasMetricLeaf(n) {
		return fmt.Errorf("reply row %s (%s) has no key label: add \"key %s <label> <leaf>\" or \"singleton %s\" to %s; its leaves: %s",
			p, b.platform, p, p, labelsFile, strings.Join(leafNames(n), ", "))
	}
	for _, l := range labels {
		for _, src := range l.From {
			if leaf := lookup(n, src); leaf != nil {
				b.labelLeaf[leaf] = true
			}
		}
	}
	n.Labels = append(n.Labels, labels...) // const labels first, so every branch of the client command has one order
	return nil
}

func (b *metricBuilder) labelEntryFor(list []labelEntry, p string) (labelEntry, bool) {
	for _, e := range list {
		if matchPath(e.path, p) {
			b.ov.use(e.entry)
			return e, true
		}
	}
	return labelEntry{}, false
}

// checkSources fails when none of an entry's leaves exists below row n.
// Every leaf found is recorded, so unused can report a candidate no matched row has.
func (b *metricBuilder) checkSources(n *catalog.ReplyNode, e labelEntry) error {
	found := false
	for _, src := range e.leaves {
		if lookup(n, src) != nil {
			b.ov.found[e.where()+" "+src] = true
			found = true
		}
	}
	if found {
		return nil
	}
	return fmt.Errorf("%s: %s %s: none of %s is a leaf of %s (%s); its leaves: %s", e.where(), e.fields[0], e.label,
		strings.Join(e.leaves, ","), n.Path(), b.platform, strings.Join(leafNames(n), ", "))
}

// checkAllSources fails when a leaf of a scope entry is missing below row n: unlike a key or attr entry, whose first
// present leaf wins, every candidate of a scope entry is read.
func (b *metricBuilder) checkAllSources(n *catalog.ReplyNode, e labelEntry) error {
	for _, src := range e.leaves {
		if lookup(n, src) == nil {
			return fmt.Errorf("%s: %s: %s is not a leaf of %s (%s); its leaves: %s", e.where(), e.fields[0], src,
				n.Path(), b.platform, strings.Join(leafNames(n), ", "))
		}
		b.ov.found[e.where()+" "+src] = true
	}
	return nil
}

func (b *metricBuilder) singleton(p string) bool {
	for _, e := range b.ov.singletons {
		if matchPath(e.path, p) {
			b.ov.use(e.entry)
			return true
		}
	}
	return false
}

// siblingLeaves runs before n's children are visited. It marks the leaves of n that sibling directives take row
// labels from, so they are neither metrics nor info text, and checks that each precedes the row it scopes. It fails
// when n repeats a text leaf beside rows with metrics and no directive names that leaf: in a repeated group such as
// vpn-name, rows, vpn-name, rows, ... the rows would lose the value they belong to.
func (b *metricBuilder) siblingLeaves(n *catalog.ReplyNode) error {
	for i, c := range n.Children {
		if !c.Row || c.Leaf != "" {
			continue
		}
		for _, e := range b.ov.siblings {
			if !matchPath(e.path, c.Path()) {
				continue
			}
			j := slices.IndexFunc(n.Children, func(s *catalog.ReplyNode) bool { return s.Name == e.leaves[0] })
			if j < 0 || n.Children[j].Leaf == "" || j > i {
				return fmt.Errorf("%s: sibling %s: %s is not a leaf declared before %s in %s (%s); its leaves: %s",
					e.where(), e.label, e.leaves[0], c.Name, n.Path(), b.platform, strings.Join(leafNames(n), ", "))
			}
			b.labelLeaf[n.Children[j]] = true
		}
	}
	var texts, rows []string
	for _, c := range n.Children {
		switch {
		case c.Row && c.Leaf == catalog.Text && !b.labelLeaf[c]:
			texts = append(texts, c.Name)
		case c.Row && c.Leaf == "" && b.hasMetricLeaf(c):
			rows = append(rows, c.Name)
		}
	}
	if len(texts) > 0 && len(rows) > 0 {
		return fmt.Errorf("reply element %s (%s) repeats the text leaf %s beside the rows %s, which cannot be told apart without it: add \"sibling %s/<row> <label> %s\" to %s for each row",
			n.Path(), b.platform, strings.Join(texts, ", "), strings.Join(rows, ", "), n.Path(), texts[0], labelsFile)
	}
	return nil
}

// heuristicKey picks a row's key leaf: name, <row>-name, <row>, <word>-name for a word of the row name (last word
// first); then index, number, id, <row>-id, <row>-number, <row>-index, <word>-id, <word>-number, <word>-index; then
// a bare word of the row name (topic for topic-info). Name-like keys give the label <row>_name, identifiers
// <row>_<last word of the leaf>, bare words the word itself. Anything else, such as a lone other leaf ending in
// -name, is left to labels.txt.
func heuristicKey(n *catalog.ReplyNode) (source, label string) {
	leaves := map[string]bool{}
	for _, c := range n.Children {
		if c.Leaf != "" && !c.Row {
			leaves[c.Name] = true
		}
	}
	row, words := labelSafe(n.Name), strings.Split(n.Name, "-")
	nameLike := []string{"name", n.Name + "-name", n.Name}
	idLike := []string{"index", "number", "id", n.Name + "-id", n.Name + "-number", n.Name + "-index"}
	var bare []string
	for i := len(words) - 1; i >= 0; i-- {
		nameLike = append(nameLike, words[i]+"-name")
		idLike = append(idLike, words[i]+"-id", words[i]+"-number", words[i]+"-index")
		bare = append(bare, words[i])
	}
	for _, c := range nameLike {
		if leaves[c] {
			return c, row + "_name"
		}
	}
	for _, c := range idLike {
		if leaves[c] {
			return c, row + "_" + c[strings.LastIndex(c, "-")+1:]
		}
	}
	for _, c := range bare {
		if leaves[c] {
			return c, labelSafe(c)
		}
	}
	return "", ""
}

// scopeSources lists the VPN leaves of a row: direct text leaves first, then those one non-repeated container deep
// (queue rows carry the VPN in info/message-vpn).
func scopeSources(n *catalog.ReplyNode) []string {
	var out []string
	isVPN := func(c *catalog.ReplyNode) bool { return c != nil && c.Leaf == catalog.Text && !c.Row }
	for _, v := range vpnLeafNames() {
		if isVPN(n.Child(v)) {
			out = append(out, v)
		}
	}
	for _, c := range n.Children {
		if c.Leaf != "" || c.Row {
			continue
		}
		for _, v := range vpnLeafNames() {
			if isVPN(c.Child(v)) {
				out = append(out, c.Name+"/"+v)
			}
		}
	}
	return out
}

// lookup returns the leaf at a path relative to n ("." is n itself), or nil.
func lookup(n *catalog.ReplyNode, rel string) *catalog.ReplyNode {
	if rel == selfPath {
		if n.Leaf == "" {
			return nil
		}
		return n
	}
	for _, seg := range strings.Split(rel, "/") {
		if n = n.Child(seg); n == nil {
			return nil
		}
	}
	if n.Leaf == "" {
		return nil
	}
	return n
}

func leafNames(n *catalog.ReplyNode) []string {
	var out []string
	for _, c := range n.Children {
		if c.Leaf != "" {
			out = append(out, c.Name)
		}
	}
	if len(out) == 0 {
		return []string{"(none)"}
	}
	return out
}

func isMetricKind(k catalog.LeafKind) bool {
	return k == catalog.Number || k == catalog.Boolean || k == catalog.Uptime
}

// stateFor returns the states.txt entry of a text leaf, without marking it used.
func (b *metricBuilder) stateFor(p string) *stateEntry {
	for i := range b.ov.states {
		if matchPath(b.ov.states[i].path, p) {
			return &b.ov.states[i]
		}
	}
	return nil
}

func (b *metricBuilder) isMetricLeaf(n *catalog.ReplyNode) bool {
	return isMetricKind(n.Leaf) || (n.Leaf == catalog.Text && b.stateFor(n.Path()) != nil)
}

func (b *metricBuilder) hasMetricLeaf(n *catalog.ReplyNode) bool {
	if n.Leaf != "" {
		return b.isMetricLeaf(n)
	}
	for _, c := range n.Children {
		if b.hasMetricLeaf(c) {
			return true
		}
	}
	return false
}

func (b *metricBuilder) volatile(p string) bool {
	for _, e := range b.ov.volatile {
		if matchPath(e.path, p) {
			b.ov.use(e.entry)
			return true
		}
	}
	return false
}

func (b *metricBuilder) leaf(n *catalog.ReplyNode, ctx walkCtx) error {
	p := n.Path()
	if n.Leaf == catalog.Text && b.volatile(p) && ctx.info {
		return nil
	}
	if ctx.info {
		if n.Row { // a repeated text leaf is a row of its own
			return b.finishOwner(&owner{node: n, labels: ctx.labels, consts: ctx.consts,
				text: []catalog.Label{{Name: labelSafe(n.Name), Role: catalog.TextLabel, From: []string{selfPath}}}})
		}
		rel := strings.TrimPrefix(p, ctx.owner.node.Path()+"/")
		ctx.owner.text = append(ctx.owner.text,
			catalog.Label{Name: labelSafe(rel), Role: catalog.TextLabel, From: []string{rel}})
		return nil
	}
	if !b.isMetricLeaf(n) {
		return nil
	}
	if n.Row && !b.singleton(p) {
		return fmt.Errorf("reply leaf %s (%s) repeats within its parent, so its values cannot be told apart: add \"singleton %s\" to %s to keep the first value",
			p, b.platform, p, labelsFile)
	}
	m, err := b.newMetric(n, ctx)
	if err != nil {
		return err
	}
	if st := b.stateFor(p); st != nil && n.Leaf == catalog.Text {
		b.ov.use(st.entry)
		m.States = st.states
	}
	n.Metric = m
	return nil
}

// nameSegments returns the element names that make up a metric name: the path from the command element down to n,
// without names moved into const labels, without list containers named after the row they hold, and with a name
// equal to the previous one collapsed.
func (b *metricBuilder) nameSegments(n *catalog.ReplyNode) []string {
	var chain []*catalog.ReplyNode
	for x := n; x != nil; x = x.Parent {
		chain = append([]*catalog.ReplyNode{x}, chain...)
	}
	var segs []string
	for i, x := range chain {
		if b.constDrop[x] && i > 0 {
			continue
		}
		if i+1 < len(chain) && chain[i+1].Row && isPlural(x.Name, chain[i+1].Name) {
			continue
		}
		if len(segs) > 0 && segs[len(segs)-1] == x.Name {
			continue
		}
		segs = append(segs, x.Name)
	}
	return segs
}

func otlpName(segs []string) string {
	parts := []string{otlpPrefix}
	for _, s := range segs {
		parts = append(parts, labelSafe(s))
	}
	return strings.Join(parts, ".")
}

func (b *metricBuilder) valueFor(list []valueEntry, p string) (string, bool) {
	for _, e := range list {
		if matchPath(e.path, p) {
			b.ov.use(e.entry)
			return e.value, true
		}
	}
	return "", false
}

func (b *metricBuilder) newMetric(n *catalog.ReplyNode, ctx walkCtx) (*catalog.Metric, error) {
	p := n.Path()
	segs := b.nameSegments(n)
	unit := ""
	switch n.Leaf {
	case catalog.Uptime:
		unit = "s"
	case catalog.Number:
		unit, segs[len(segs)-1] = inferUnit(segs[len(segs)-1])
	}
	m := &catalog.Metric{Path: p, OTLPName: otlpName(segs), Kind: catalog.Gauge, Labels: slices.Clone(ctx.labels)}
	for _, e := range b.ov.counters {
		if !matchPath(e.path, p) {
			continue
		}
		b.ov.use(e.entry)
		if n.Leaf != catalog.Number {
			return nil, fmt.Errorf("%s: %s is a %s leaf; only numeric leaves can be counters", e.where(), p, n.Leaf)
		}
		m.Kind = catalog.Counter
	}
	named := false
	if v, ok := b.valueFor(b.ov.names, p); ok {
		m.OTLPName, named = v, true
	}
	if v, ok := b.valueFor(b.ov.units, p); ok {
		unit = v
	}
	m.Unit = unit
	return m, b.record(m, ctx.consts, named)
}

// finishOwner creates the info metric of an owner that has labels.
func (b *metricBuilder) finishOwner(o *owner) error {
	if len(o.text) == 0 && !o.own {
		return nil
	}
	p := o.node.Path()
	name := otlpName(b.nameSegments(o.node))
	if !endsInInfo(name) {
		name += "." + infoSuffix
	}
	m := &catalog.Metric{Path: p, OTLPName: name, Kind: catalog.Gauge, Info: true, Labels: slices.Clone(o.labels),
		Text: o.text}
	for _, t := range o.text {
		m.Labels = append(m.Labels, t.Name)
	}
	named := false
	if v, ok := b.valueFor(b.ov.names, p); ok {
		m.OTLPName, named = v, true
	}
	o.node.Info = m
	return b.record(m, o.consts, named)
}

// endsInInfo reports whether the last word of an OTLP name is info (solace.kerberos.info, solace.x.topic_info).
func endsInInfo(name string) bool {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '.' || r == '_' })
	return len(words) > 0 && words[len(words)-1] == infoSuffix
}

// record derives the Prometheus name, checks the label set and keeps the metric for the collision check.
func (b *metricBuilder) record(m *catalog.Metric, consts []string, named bool) error {
	m.PromName = catalog.PromName(m.OTLPName, m.Unit, m.Kind)
	seen := map[string]bool{}
	for _, l := range m.Labels {
		if seen[l] {
			return fmt.Errorf("metric %s (%s, from %s) has the label %s twice: rename a key or attr label in %s, or add a names.txt entry",
				m.PromName, b.platform, m.Path, l, labelsFile)
		}
		seen[l] = true
	}
	b.all = append(b.all, recorded{m: m, consts: strings.Join(consts, ","), named: named})
	return nil
}

// unitClashes adds to paths the leaves whose OTLP name is shared with another leaf only because the unit words were
// cut from both (current-spool-usage-in-mb and current-spool-usage-in-bytes are both current_spool_usage).
func (b *metricBuilder) unitClashes(paths map[string]bool) {
	groups := map[string][]recorded{}
	for _, r := range b.all {
		groups[r.m.OTLPName] = append(groups[r.m.OTLPName], r)
	}
	for _, g := range groups {
		if len(g) < 2 || mergeable(g) {
			continue
		}
		for _, r := range g {
			if !r.named && unitWords(r.m.Unit) != "" {
				paths[r.m.Path] = true
			}
		}
	}
}

// keepUnitWords appends the unit words to the OTLP names of the leaves at paths, the words the Prometheus name ends
// with (current_spool_usage_megabytes, current_spool_usage_bytes), so the Prometheus names do not change. Both
// platforms apply the same paths, so a leaf has one name everywhere.
func (b *metricBuilder) keepUnitWords(paths map[string]bool) {
	for _, r := range b.all {
		if paths[r.m.Path] && !r.named {
			r.m.OTLPName += "_" + unitWords(r.m.Unit)
			r.m.PromName = catalog.PromName(r.m.OTLPName, r.m.Unit, r.m.Kind)
		}
	}
}

// unitWords returns the words the Prometheus name of a gauge gets for unit ("megabytes", "bytes_per_second"), or ""
// when the unit adds none (no unit, an annotation).
func unitWords(unit string) string {
	const probe = "x"
	name := catalog.PromName(probe, unit, catalog.Gauge)
	if name == probe {
		return ""
	}
	return strings.TrimPrefix(name, probe+"_")
}

// collisions returns one message per Prometheus or OTLP name defined by more than one leaf, unless the definitions
// are the same metric split by const labels (the client command's virtual-router branches).
func (b *metricBuilder) collisions() []string {
	var out []string
	for _, key := range []func(*catalog.Metric) string{
		func(m *catalog.Metric) string { return "Prometheus name " + m.PromName },
		func(m *catalog.Metric) string { return "OTLP name " + m.OTLPName },
	} {
		groups := map[string][]recorded{}
		for _, r := range b.all {
			groups[key(r.m)] = append(groups[key(r.m)], r)
		}
		for name, g := range groups {
			if len(g) < 2 || mergeable(g) {
				continue
			}
			var paths []string
			for _, r := range g {
				paths = append(paths, r.m.Path)
			}
			out = append(out, fmt.Sprintf("%s (%s) is defined by %s: add \"name <path> <otlp-name>\" entries to %s to tell them apart",
				name, b.platform, strings.Join(paths, ", "), namesFile))
		}
	}
	sort.Strings(out)
	return out
}

func mergeable(g []recorded) bool {
	first := g[0].m
	consts := map[string]bool{}
	for _, r := range g {
		m := r.m
		if m.OTLPName != first.OTLPName || m.Unit != first.Unit || m.Kind != first.Kind || m.Info != first.Info ||
			!slices.Equal(m.Labels, first.Labels) || r.consts == "" || consts[r.consts] {
			return false
		}
		consts[r.consts] = true
	}
	return true
}
