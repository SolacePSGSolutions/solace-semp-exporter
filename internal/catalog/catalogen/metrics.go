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
		{suffix: "-in-kb", unit: "KBy"},
		{suffix: "-in-KB", unit: "KBy"},
		{suffix: "-in-mb", unit: "MBy"},
		{suffix: "-mb", unit: "MBy"},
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
	var key *catalog.Label
	heuristic := false
	if e, ok := b.labelEntryFor(b.ov.keys, p); ok {
		if err := b.checkSources(n, e); err != nil {
			return err
		}
		key = &catalog.Label{Name: e.label, Role: catalog.KeyLabel, From: e.leaves}
	} else if !singleton {
		if src, name := heuristicKey(n); src != "" {
			key, heuristic = &catalog.Label{Name: name, Role: catalog.KeyLabel, From: []string{src}}, true
		}
	}
	var scope []string
	if !slices.Contains(ctx.labels, vpnLabel) && (key == nil || key.Name != vpnLabel) {
		scope = scopeSources(n)
	}
	if heuristic && len(scope) > 0 && key.From[0] == scope[0] {
		key = nil // the row is a message VPN: vpn_name identifies it
	}
	var labels []catalog.Label
	if key != nil {
		labels = append(labels, *key)
	}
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
	if key == nil && len(scope) == 0 && !singleton && !ctx.info && b.hasMetricLeaf(n) {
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
func (b *metricBuilder) checkSources(n *catalog.ReplyNode, e labelEntry) error {
	for _, src := range e.leaves {
		if lookup(n, src) != nil {
			return nil
		}
	}
	return fmt.Errorf("%s: %s %s: none of %s is a leaf of %s (%s); its leaves: %s", e.where(), e.fields[0], e.label,
		strings.Join(e.leaves, ","), n.Path(), b.platform, strings.Join(leafNames(n), ", "))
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

// heuristicKey picks a row's key leaf: name, <row>-name, <row>, <word>-name for a word of the row name (last word
// first); then index, number, id, <word>-id, <word>-number, <word>-index; then the only text leaf ending in -name
// that is not a VPN leaf. Name-like keys give the label <row>_name, identifiers <row>_<last word of the leaf>.
func heuristicKey(n *catalog.ReplyNode) (source, label string) {
	leaves := map[string]bool{}
	for _, c := range n.Children {
		if c.Leaf != "" && !c.Row {
			leaves[c.Name] = true
		}
	}
	row, words := labelSafe(n.Name), strings.Split(n.Name, "-")
	nameLike := []string{"name", n.Name + "-name", n.Name}
	idLike := []string{"index", "number", "id"}
	for i := len(words) - 1; i >= 0; i-- {
		nameLike = append(nameLike, words[i]+"-name")
		idLike = append(idLike, words[i]+"-id", words[i]+"-number", words[i]+"-index")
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
	var names []string
	for _, c := range n.Children {
		if c.Leaf == catalog.Text && !c.Row && strings.HasSuffix(c.Name, "-name") && !slices.Contains(vpnLeafNames(), c.Name) {
			names = append(names, c.Name)
		}
	}
	if len(names) == 1 {
		return names[0], row + "_name"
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
	m := &catalog.Metric{Path: p, OTLPName: otlpName(b.nameSegments(o.node)) + "." + infoSuffix, Kind: catalog.Gauge,
		Info: true, Labels: slices.Clone(o.labels), Text: o.text}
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
