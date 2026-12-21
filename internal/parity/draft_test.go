package parity_test

// The draft of legacy.txt. Each of today's targets runs on its synthetic reply (one unique number per numeric
// field; bool leaves hold true/false and enumeration leaves a number, so those are placed by probing); every series
// it emits is placed on leaves of the reply: the value and each label value. What cannot be placed is listed in
// testdata/unplaced.txt. The draft is a starting point for the curated overrides/legacy.txt, not a replacement.
//
// Generate with:  PARITY_DRAFT=1 go test ./internal/parity/ -run TestDraftLegacy
//
// The synthetic text leaves are NOT unique per field: a text leaf holds a number like every numeric leaf (unique per
// path), but the second and third row of a repeated element repeat the same numbers, and bool leaves all hold
// true/false.

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

const (
	draftEnvVar    = "PARITY_DRAFT"
	draftFile      = "testdata/legacy.draft.txt"
	unplacedFile   = "testdata/unplaced.txt"
	statesFile     = "../catalog/overrides/states.txt"
	kindEnum       = "enum"
	kindFilter     = "filter"
	kindParse      = "parse"
	kindDerive     = "derive"
	kindIndex      = "index"
	kindConstant   = "constant"
	kindAmbiguous  = "ambiguous"
	kindBugFix     = "bugfix"
	catalogMaxDist = 2
)

// knownFixes names the value paths a getter reads under a wrong name that no near-miss search finds: metric ->
// the schema path it should read.
var knownFixes = map[string]string{
	"solace_system_memory_subscription_usage_percent": "memory/subscription-memory-usage-percent",
}

// unplacedItem is a series or label the draft could not place.
type unplacedItem struct {
	Target, Where, Metric, Kind, Detail string
}

func (u unplacedItem) line() string {
	return fmt.Sprintf("%s | %s | %s | %s | %s", u.Target, u.Where, u.Metric, u.Kind, u.Detail)
}

type placedLabel struct {
	Name string
	Expr string // a source expression, or ?<kind> when unplaced
	Path string // the plain leaf path when Expr is a path, host() or the like
	OK   bool
}

type placedMetric struct {
	Name, Help, Kind string
	Labels           []placedLabel
	Value            valueSrc
	ValueOK          bool
	ValueHint        string // the raw text when the value is unplaced: ?<kind>
	Round            bool
	Only             string
	Notes            []string
	Where            string
}

type targetDraft struct {
	T        target
	Metrics  []placedMetric
	Unplaced []unplacedItem
	Series   int // distinct series of the synthetic reply
}

// group is one metric of a target: its series on the synthetic reply.
type group struct {
	Name, Help, Kind string
	LabelNames       []string
	Series           []series
	seen             map[string]bool
	Platforms        map[bool]bool
}

// draftEnv is the shared input of the draft.
type draftEnv struct {
	src   *sourceIndex
	rules []statesRule
	cat   *catalog.Catalog // nil: the catalog is not checked
	b     *broker
}

func newDraftEnv(t testing.TB, withCatalog bool) *draftEnv {
	t.Helper()
	src, err := loadSources()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(statesFile)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := parseStates(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	env := &draftEnv{src: src, rules: rules, b: newBroker(t)}
	if withCatalog {
		if env.cat, err = catalog.Load(); err != nil {
			t.Fatalf("loading the catalog: %v", err)
		}
	}
	return env
}

// draftTarget drafts one target.
func (e *draftEnv) draftTarget(tg target) (targetDraft, error) {
	out := targetDraft{T: tg}
	reply, err := syntheticReply(tg.Getter())
	if err != nil {
		return out, err
	}
	leaves, rows, err := walkReply(reply)
	if err != nil {
		return out, fmt.Errorf("%s: %w", tg.Name, err)
	}
	idx := newLeafIndex(leaves)

	groups := map[string]*group{}
	base := map[bool][]series{}
	e.b.set(reply)
	for _, hw := range hwVariants(tg.Kind) {
		run := runToday(e.b, tg, hw)
		if run.Err != nil {
			return out, fmt.Errorf("%s (hw %v): %w", tg.Name, hw, run.Err)
		}
		base[hw] = run.Raw
		for _, s := range dedupe(run.Raw) {
			g := groups[s.groupKey()]
			if g == nil {
				g = &group{Name: s.Name, Help: s.Help, Kind: s.Kind, LabelNames: s.LabelNames, seen: map[string]bool{},
					Platforms: map[bool]bool{}}
				groups[s.groupKey()] = g
			}
			g.Platforms[hw] = true
			if !g.seen[s.Key] {
				g.seen[s.Key] = true
				g.Series = append(g.Series, s)
			}
		}
	}
	probes := newProbeResult()
	for _, hw := range hwVariants(tg.Kind) {
		if err := probeTarget(e.b, tg, hw, reply, leaves, e.rules, base[hw], probes); err != nil {
			return out, fmt.Errorf("%s: %w", tg.Name, err)
		}
	}

	file := e.src.fileOf[tg.Getter()]
	for _, gk := range sortedKeys(groups) {
		g := groups[gk]
		out.Series += len(g.Series)
		line := (*srcLine)(nil)
		if lines := e.src.forMetric(tg.Getter(), g.Name); len(lines) > 0 {
			line = &lines[0]
		}
		m, items := e.placeGroup(tg, g, gk, line, file, idx, rows, probes)
		out.Metrics = append(out.Metrics, m)
		out.Unplaced = append(out.Unplaced, items...)
	}
	items, err := e.unreachedMetrics(tg, file, groups)
	if err != nil {
		return out, err
	}
	out.Unplaced = append(out.Unplaced, items...)
	return out, nil
}

// unreachedMetrics lists the metrics the getter emits that the synthetic reply never reached, with the scenario that
// does reach them where there is one: they sit behind a condition on a text value.
func (e *draftEnv) unreachedMetrics(tg target, file string, groups map[string]*group) ([]unplacedItem, error) {
	scenarios, err := scenarioReplies(tg.Getter())
	if err != nil {
		return nil, err
	}
	reached := map[string]bool{}
	for _, g := range groups {
		reached[g.Name] = true
	}
	viaScenario := map[string]string{}
	for _, name := range sortedKeys(scenarios) {
		e.b.set(scenarios[name])
		for _, hw := range hwVariants(anyBroker) {
			for _, s := range runToday(e.b, tg, hw).Raw {
				if !reached[s.Name] && viaScenario[s.Name] == "" {
					viaScenario[s.Name] = name
				}
			}
		}
	}
	var items []unplacedItem
	for _, fq := range e.src.metricsOf(tg.Getter()) {
		if reached[fq] {
			continue
		}
		where := file
		if lines := e.src.forMetric(tg.Getter(), fq); len(lines) > 0 {
			where = lines[0].where()
		}
		kind := kindFilter
		detail := "the synthetic reply never reaches it: a condition on a text value; needs a filter and a scenario"
		if lines := e.src.forMetric(tg.Getter(), fq); len(lines) > 0 && (lines[0].H.Parse || lines[0].H.TrimLast) {
			kind = kindParse
			detail = "the synthetic text (a single digit) does not parse: needs trimlast()/number() and a scenario"
		}
		if sc := viaScenario[fq]; sc != "" {
			detail += "; the scenario " + sc + ".xml emits it"
		}
		items = append(items, unplacedItem{tg.Name, where, fq, kind, detail})
	}
	return items, nil
}

// placeGroup places the value and the labels of one metric.
func (e *draftEnv) placeGroup(tg target, g *group, gk string, line *srcLine, file string, idx leafIndex,
	rows map[string]bool, probes *probeResult) (placedMetric, []unplacedItem) {
	where := file
	var h hint
	if line != nil {
		where, h = line.where(), line.H
	}
	m := placedMetric{Name: g.Name, Help: g.Help, Kind: g.Kind, Round: h.Round, Where: where}
	if tg.Kind == anyBroker && !(g.Platforms[true] && g.Platforms[false]) {
		m.Only = "software"
		if g.Platforms[true] {
			m.Only = "appliance"
		}
	}
	var items []unplacedItem
	add := func(kind, detail string) { items = append(items, unplacedItem{tg.Name, where, g.Name, kind, detail}) }

	// the value
	if srcs := probes.value[gk]; len(srcs) == 1 {
		m.Value, m.ValueOK = srcs[0], true
	} else if len(srcs) > 1 {
		m.ValueHint = "?" + kindAmbiguous
		add(kindAmbiguous, "value: probes changed it through several leaves: "+describeProbe(srcs, nil))
	} else {
		var sets [][]valueSrc
		for _, s := range g.Series {
			sets = append(sets, valueCandidates(idx, s.Value, h))
		}
		cands := intersectValues(sets)
		switch {
		case h.Enum:
			m.ValueHint = "?" + kindEnum
			add(kindEnum, "value: encodeMetricMulti list "+argText(line, 1)+"; no states.txt entry for its leaf")
		case h.Const:
			m.ValueHint = "?" + kindConstant
			add(kindConstant, "value: the constant "+argText(line, 1)+" (legacy.txt has no constant value)")
		case h.Count:
			m.ValueHint = "?" + kindDerive
			add(kindDerive, "value: needs count(<row path>), the number of rows: "+argText(line, 1))
		case h.Contains:
			m.ValueHint = "?" + kindDerive
			add(kindDerive, "value: needs contains(<path>,<text>): "+argText(line, 1))
		case h.Bool && len(cands) != 1:
			m.ValueHint = "?" + kindDerive
			add(kindDerive, "value: bool, no leaf flip changed the series: "+argText(line, 1))
		case len(cands) == 1:
			m.Value, m.ValueOK = cands[0], true
		case len(cands) > 1:
			m.ValueHint = "?" + kindAmbiguous
			add(kindAmbiguous, "value: candidates "+describeProbe(cands, nil))
		case h.Parse:
			m.ValueHint = "?" + kindParse
			add(kindParse, "value: number()/trimlast() parse of a text leaf: "+argText(line, 1))
		default:
			m.ValueHint = "?" + kindDerive
			add(kindDerive, "value: computed from several leaves or none: "+argText(line, 1)+
				" (first series value "+strconv.FormatFloat(g.Series[0].Value, 'g', -1, 64)+")")
		}
	}

	// the labels
	for k, name := range g.LabelNames {
		l, kind, detail := e.placeLabel(g, gk, k, line, file, idx, rows, m, probes)
		m.Labels = append(m.Labels, l)
		if kind != "" {
			add(kind, "label "+name+": "+detail)
		}
	}

	// the catalog's spelling of every path, then the bug fixes: a swapped label order, a path the schema lacks
	if m.ValueOK && m.Value.Fn != "enum" {
		m.Value.Path = e.canon(m.Value.Path)
	}
	for i, l := range m.Labels {
		if l.Path != "" {
			m.Labels[i].Expr = strings.Replace(l.Expr, l.Path, e.canon(l.Path), 1)
			m.Labels[i].Path = e.canon(l.Path)
		}
	}
	items = append(items, e.fixBugs(tg, &m, where)...)
	return m, items
}

func argText(line *srcLine, i int) string {
	if line == nil || i >= len(line.Args) {
		return "(source line not found)"
	}
	return line.Args[i]
}

// placeLabel places label k of a group; kind is "" when it is placed.
func (e *draftEnv) placeLabel(g *group, gk string, k int, line *srcLine, file string, idx leafIndex, rows map[string]bool,
	m placedMetric, probes *probeResult) (l placedLabel, kind, detail string) {
	name := g.LabelNames[k]
	l = placedLabel{Name: name}
	expr := ""
	if line != nil && 2+k < len(line.Args) {
		expr = line.Args[2+k]
	}
	first := g.Series[0].LabelValues[k]
	if len(expr) >= 2 && strings.HasPrefix(expr, `"`) && strings.HasSuffix(expr, `"`) {
		l.Expr, l.OK = strconv.Quote(first), true
		return l, "", ""
	}
	place := func(p string) (placedLabel, string, string) {
		l.Path, l.OK = p, true
		l.Expr = p
		if line != nil && e.src.hostVar(file, expr) {
			l.Expr = "host(" + p + ")"
		}
		return l, "", ""
	}
	if paths := probes.label[gk][k]; len(paths) == 1 {
		return place(paths[0])
	}
	var sets [][]string
	for _, s := range g.Series {
		sets = append(sets, idx.textPaths[s.LabelValues[k]])
	}
	switch cands := intersectStrings(sets); {
	case len(cands) == 1:
		return place(cands[0])
	case len(cands) > 1:
		l.Expr = "?" + kindAmbiguous
		return l, kindAmbiguous, "candidates " + fmt.Sprint(cands) + " (expression " + expr + ")"
	}
	if j, pa, pb, ok := splitJoin(idx, first); ok {
		l.Expr, l.OK = fmt.Sprintf("join(%s,%s,%s)", e.canon(pa), strconv.Quote(j.Sep), e.canon(pb)), true
		return l, "", ""
	}
	values := make([]string, len(g.Series))
	for i, s := range g.Series {
		values[i] = s.LabelValues[k]
	}
	if isRowIndex(values) {
		row := e.canon(rowOf(m, rows))
		l.Expr = "?" + kindIndex
		if row != "unknown" {
			l.Expr = "?index(" + row + ")"
		}
		return l, kindIndex, "row position, values " + fmt.Sprint(values) + "; row element candidates: " + row +
			" (expression " + expr + ")"
	}
	if allEqual(values) {
		l.Expr = "?" + kindConstant
		return l, kindConstant, "constant " + strconv.Quote(first) + " not a leaf of the reply (expression " + expr + ")"
	}
	l.Expr = "?" + kindDerive
	return l, kindDerive, "no leaf holds it, first value " + strconv.Quote(first) + " (expression " + expr + ")"
}

func allEqual(values []string) bool {
	for _, v := range values {
		if v != values[0] {
			return false
		}
	}
	return true
}

// isRowIndex reports whether the values look like positions 0,1,2...: integers that stay small.
func isRowIndex(values []string) bool {
	for _, v := range values {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 64 {
			return false
		}
	}
	return true
}

// rowOf names the nearest repeating ancestor element of a metric's value path, or "unknown".
func rowOf(m placedMetric, rows map[string]bool) string {
	if !m.ValueOK {
		return "unknown"
	}
	p := m.Value.Path
	for i := strings.LastIndex(p, "/"); i > 0; i = strings.LastIndex(p, "/") {
		p = p[:i]
		if rows[p] {
			return p
		}
	}
	return "unknown"
}

// fixBugs repairs what the placement shows to be a getter bug: label values passed in the wrong order and value
// leaves read under a name the schema does not have. The fixed mapping is drafted and each fix reported.
func (e *draftEnv) fixBugs(tg target, m *placedMetric, where string) []unplacedItem {
	var items []unplacedItem
	note := func(msg string) {
		m.Notes = append(m.Notes, "bug fix: "+msg)
		items = append(items, unplacedItem{tg.Name, where, m.Name, kindBugFix, msg + " (drafted fixed)"})
	}

	names := make([]string, len(m.Labels))
	paths := make([]string, len(m.Labels))
	for i, l := range m.Labels {
		names[i], paths[i] = l.Name, l.Path
		if l.Path == "" || l.Expr != l.Path {
			paths[i] = ""
		}
	}
	if fixed, moved, ok := fixLabelOrder(names, paths); ok {
		for _, i := range moved {
			fixed[i] = e.canon(fixed[i])
			m.Labels[i].Path, m.Labels[i].Expr = fixed[i], fixed[i]
		}
		note("label values were passed in the wrong order, labels " + strings.Join(pick(names, moved), ", ") +
			" now read " + strings.Join(pick(fixed, moved), ", "))
	}

	if m.ValueOK && m.Value.Fn != "enum" {
		fixed, why := e.fixPath(m.Name, m.Value.Path)
		if why != "" {
			note("value read from " + m.Value.Path + ", " + why + "; now " + fixed)
		}
		m.Value.Path = fixed
	}
	for i, l := range m.Labels {
		if l.OK && l.Path != "" {
			fixed, why := e.fixPath("", l.Path)
			if why != "" {
				note("label " + l.Name + " read from " + l.Path + ", " + why + "; now " + fixed)
			}
			m.Labels[i].Expr = strings.Replace(l.Expr, l.Path, fixed, 1)
			m.Labels[i].Path = fixed
		}
	}
	return items
}

func pick(list []string, idx []int) []string {
	out := make([]string, len(idx))
	for i, k := range idx {
		out[i] = list[k]
	}
	return out
}

// fixPath puts a leaf path in the catalog's spelling and checks it. The generator of the synthetic replies names an
// `xml:",any"` element after its Go field (PrimaryVirtualRouter); the catalog calls it primary-virtual-router, so a
// segment that differs only in case and hyphens is renamed silently. A leaf the schema lacks is replaced by the
// known fix of the metric or the closest leaf of its parent, and why says so; why is "" when the path is fine or
// cannot be checked.
func (e *draftEnv) fixPath(metric, p string) (fixed, why string) {
	if e.cat == nil {
		return p, ""
	}
	p = canonicalPath(e.cat, p)
	exists, known, siblings := catalogHas(e.cat, p)
	if exists || !known {
		return p, ""
	}
	if fix, ok := knownFixes[metric]; ok {
		return fix, "which the schema does not have (the getter's tag is misspelled)"
	}
	parent := p[:strings.LastIndex(p, "/")+1]
	if near := nearest(leafName(p), siblings, catalogMaxDist); near != "" {
		return parent + near, "which the schema does not have (nearest leaf " + near + ")"
	}
	return p, ""
}

// canon returns p in the catalog's spelling; unchanged when the catalog is not loaded.
func (e *draftEnv) canon(p string) string {
	if e.cat == nil || p == "" || p == "unknown" {
		return p
	}
	return canonicalPath(e.cat, p)
}

// squash lowercases a name and drops its hyphens.
func squash(s string) string { return strings.ToLower(strings.ReplaceAll(s, "-", "")) }

// canonicalPath renames the segments of p that match a catalog element only after squashing.
func canonicalPath(cat *catalog.Catalog, p string) string {
	segs := strings.Split(p, "/")
	cmd, ok := cat.Command(segs[0])
	if !ok {
		return p
	}
	for _, plat := range []catalog.Platform{catalog.Software, catalog.Appliance} {
		r := cmd.Reply(plat)
		if r == nil {
			continue
		}
		node, out := r.Root, []string{segs[0]}
		for _, seg := range segs[1:] {
			next := node.Child(seg)
			if next == nil {
				for _, c := range node.Children {
					if squash(c.Name) == squash(seg) {
						next = c
						break
					}
				}
			}
			if next == nil {
				out = append(out, seg)
				continue
			}
			out, node = append(out, next.Name), next
		}
		if joined := strings.Join(out, "/"); joined != p {
			return joined
		}
	}
	return p
}

// catalogHas reports whether a leaf path exists in the catalog's reply trees; known is false when its command is
// not in the catalog; siblings are the leaf children of the deepest existing parent.
func catalogHas(cat *catalog.Catalog, p string) (exists, known bool, siblings []string) {
	segs := strings.Split(p, "/")
	cmd, ok := cat.Command(segs[0])
	if !ok {
		return false, false, nil
	}
	bestDepth := -1
	for _, plat := range []catalog.Platform{catalog.Software, catalog.Appliance} {
		r := cmd.Reply(plat)
		if r == nil {
			continue
		}
		node, depth := r.Root, 0
		for _, seg := range segs[1:] {
			next := node.Child(seg)
			if next == nil {
				break
			}
			node, depth = next, depth+1
		}
		if depth == len(segs)-1 {
			return true, true, nil
		}
		if depth > bestDepth {
			bestDepth = depth
			siblings = nil
			for _, c := range node.Children {
				if c.Leaf != "" {
					siblings = append(siblings, c.Name)
				}
			}
		}
	}
	return false, true, siblings
}

// ---- output ----

// enumNames names every enumeration the draft uses: the leaf name of its first path, longer when taken.
func enumNames(drafts []targetDraft) (names map[string]string, order []string) {
	type use struct{ key, path string }
	var uses []use
	seen := map[string]bool{}
	for _, d := range drafts {
		for _, m := range d.Metrics {
			if m.ValueOK && m.Value.Fn == "enum" && !seen[m.Value.Enum+"\x00"+m.Value.Path] {
				seen[m.Value.Enum+"\x00"+m.Value.Path] = true
				uses = append(uses, use{m.Value.Enum, m.Value.Path})
			}
		}
	}
	sort.Slice(uses, func(i, j int) bool { return uses[i].path < uses[j].path })
	names = map[string]string{}
	taken := map[string]bool{}
	for _, u := range uses {
		if _, ok := names[u.key]; ok {
			continue
		}
		segs := strings.Split(u.path, "/")
		name := ""
		for n := 1; n <= len(segs); n++ {
			name = strings.ReplaceAll(strings.Join(segs[len(segs)-n:], "_"), "-", "_")
			if !taken[name] {
				break
			}
		}
		taken[name] = true
		names[u.key] = name
		order = append(order, u.key)
	}
	sort.Slice(order, func(i, j int) bool { return names[order[i]] < names[order[j]] })
	return names, order
}

func quoteField(s string) string {
	if s == "" || strings.ContainsAny(s, " \t\"") {
		return `"` + s + `"`
	}
	return s
}

// renderDraft writes the legacy.draft.txt text.
func renderDraft(drafts []targetDraft) string {
	enums, order := enumNames(drafts)
	var sb strings.Builder
	sb.WriteString("# legacy.draft.txt -- a GENERATED DRAFT of overrides/legacy.txt, not the curated file.\n")
	sb.WriteString("# Written by `PARITY_DRAFT=1 go test ./internal/parity/ -run TestDraftLegacy` from today's getters run on\n")
	sb.WriteString("# their synthetic replies; do not edit by hand. A source written ?<kind> could not be placed: see unplaced.txt.\n")
	sb.WriteString("# Bug fixes are drafted FIXED (marked '# bug fix:'). Names are today's, help texts are today's.\n\n")
	for _, key := range order {
		texts := strings.Split(key, "\x1f")
		fields := make([]string, len(texts))
		for i, t := range texts {
			fields[i] = quoteField(t)
		}
		sb.WriteString("enum " + enums[key] + " " + strings.Join(fields, " ") + "\n")
	}
	if len(order) > 0 {
		sb.WriteString("\n")
	}
	sorted := append([]targetDraft(nil), drafts...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].T.Name < sorted[j].T.Name })
	for _, d := range sorted {
		sb.WriteString(renderTarget(d, enums))
	}
	return sb.String()
}

func renderTarget(d targetDraft, enums map[string]string) string {
	var sb strings.Builder
	form := d.T.form
	head := "target " + d.T.Name + " " + form
	if p := d.T.platform(); p != "" {
		head += " " + p
	}
	sb.WriteString(head + "\n")
	metrics := append([]placedMetric(nil), d.Metrics...)
	sort.Slice(metrics, func(i, j int) bool {
		if metrics[i].Name != metrics[j].Name {
			return metrics[i].Name < metrics[j].Name
		}
		return strings.Join(labelNames(metrics[i]), ",") < strings.Join(labelNames(metrics[j]), ",")
	})
	sets := map[string]string{}
	var setLines []string
	for _, m := range metrics {
		if len(m.Labels) == 0 {
			continue
		}
		key := labelSetKey(m)
		if _, ok := sets[key]; !ok {
			sets[key] = fmt.Sprintf("%s_%d", d.T.Name, len(sets)+1)
			setLines = append(setLines, "labels "+sets[key]+" "+key)
		}
	}
	for _, l := range setLines {
		sb.WriteString(l + "\n")
	}
	for _, m := range metrics {
		for _, n := range m.Notes {
			sb.WriteString("# " + n + "\n")
		}
		value := m.ValueHint
		if m.ValueOK {
			value = m.Value.expr(enums)
		}
		line := fmt.Sprintf("metric %s %s %s", m.Name, m.Kind, value)
		if len(m.Labels) > 0 {
			line += " labels=" + sets[labelSetKey(m)]
		}
		if m.ValueOK && m.Value.Scale < 0 {
			// today's getter divides (x/1e6): a multiplication by 1e-06 can differ in the last digit
			line += " div=" + strconv.FormatFloat(-m.Value.Scale, 'f', -1, 64)
		} else if m.ValueOK && m.Value.Scale != 0 && m.Value.Scale != 1 {
			line += " scale=" + strconv.FormatFloat(m.Value.Scale, 'f', -1, 64)
		}
		if m.Round {
			line += " round"
		}
		if m.Only != "" {
			line += " only=" + m.Only
		}
		sb.WriteString(line + " " + strconv.QuoteToASCII(m.Help) + "\n")
	}
	sb.WriteString("\n")
	return sb.String()
}

func labelNames(m placedMetric) []string {
	out := make([]string, len(m.Labels))
	for i, l := range m.Labels {
		out[i] = l.Name
	}
	return out
}

func labelSetKey(m placedMetric) string {
	parts := make([]string, len(m.Labels))
	for i, l := range m.Labels {
		parts[i] = l.Name + "=" + l.Expr
	}
	return strings.Join(parts, " ")
}

// draftStats are the numbers of a draft.
type draftStats struct {
	Targets, Series, Metrics, Placed int
	Labels, LabelsPlaced             int
	ByKind                           map[string]int
}

func statsOf(drafts []targetDraft) draftStats {
	st := draftStats{ByKind: map[string]int{}}
	for _, d := range drafts {
		st.Targets++
		st.Series += d.Series
		for _, m := range d.Metrics {
			st.Metrics++
			ok := m.ValueOK
			for _, l := range m.Labels {
				st.Labels++
				if l.OK {
					st.LabelsPlaced++
				} else {
					ok = false
				}
			}
			if ok {
				st.Placed++
			}
		}
		for _, u := range d.Unplaced {
			st.ByKind[u.Kind]++
		}
	}
	return st
}

// renderUnplaced writes the unplaced.txt text.
func renderUnplaced(drafts []targetDraft) string {
	st := statsOf(drafts)
	var lines []string
	for _, d := range drafts {
		for _, u := range d.Unplaced {
			lines = append(lines, u.line())
		}
	}
	sort.Strings(lines)
	var sb strings.Builder
	sb.WriteString("# unplaced.txt -- GENERATED with legacy.draft.txt: what the draft could not place, or fixed.\n")
	sb.WriteString("# Format: target | getter file:line | metric | kind | what it needs\n")
	sb.WriteString("# kinds: enum filter parse derive index constant ambiguous bugfix (bugfix lines are placed, drafted fixed)\n")
	fmt.Fprintf(&sb, "# summary: %d targets, %d series, %d metrics, %d placed fully, %d of %d labels placed\n",
		st.Targets, st.Series, st.Metrics, st.Placed, st.LabelsPlaced, st.Labels)
	for _, k := range sortedKeys(st.ByKind) {
		fmt.Fprintf(&sb, "# unplaced %s: %d\n", k, st.ByKind[k])
	}
	sb.WriteString("\n")
	for _, l := range lines {
		sb.WriteString(l + "\n")
	}
	return sb.String()
}

// TestDraftLegacy writes testdata/legacy.draft.txt and testdata/unplaced.txt; it does nothing without PARITY_DRAFT=1.
func TestDraftLegacy(t *testing.T) {
	if os.Getenv(draftEnvVar) != "1" {
		t.Skipf("set %s=1 to write %s and %s", draftEnvVar, draftFile, unplacedFile)
	}
	env := newDraftEnv(t, true)
	aliases, err := loadAliases("../showcmd/testdata/aliases.ini")
	if err != nil {
		t.Fatal(err)
	}
	var drafts []targetDraft
	for _, tg := range targets {
		tg.form = showForm(aliases[tg.Name])
		d, err := env.draftTarget(tg)
		if err != nil {
			t.Fatalf("drafting %s: %v", tg.Name, err)
		}
		drafts = append(drafts, d)
	}
	if err := os.WriteFile(draftFile, []byte(renderDraft(drafts)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unplacedFile, []byte(renderUnplaced(drafts)), 0o644); err != nil {
		t.Fatal(err)
	}
	st := statsOf(drafts)
	t.Logf("%d targets, %d series, %d metrics, %d placed fully, %d/%d labels placed, unplaced %v", st.Targets, st.Series,
		st.Metrics, st.Placed, st.LabelsPlaced, st.Labels, st.ByKind)
}
