package catalogen

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/derive"
)

// legacyFile is the override file of today's scrape targets and their metric definitions.
const legacyFile = "legacy.txt"

// Directives of legacy.txt.
const (
	dirEnum   = "enum"
	dirTarget = "target"
	dirLabels = "labels"
	dirFilter = "filter"
	dirMetric = "metric"
)

// legacyNameRe is a valid Prometheus metric name.
var legacyNameRe = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*$`)

// legacyEnum is an enumeration of legacy.txt.
type legacyEnum struct {
	entry
	name   string
	values []string
	used   bool
}

// legacySet, legacyFilter and legacyMetric keep the line of each definition for error messages.
type legacySet struct {
	entry
	set *catalog.LegacySet
}

type legacyCond struct {
	entry
	cond catalog.LegacyCond
}

type legacyFilter struct {
	name  string
	conds []legacyCond
}

type legacyMetric struct {
	entry
	metric *catalog.LegacyMetric
}

// legacyTarget is a parsed target block with the lines of its definitions.
type legacyTarget struct {
	entry
	target  *catalog.LegacyTarget
	sets    []*legacySet
	filters []*legacyFilter
	metrics []legacyMetric
}

// legacyDefs is the parsed legacy.txt.
type legacyDefs struct {
	enums   map[string]*legacyEnum
	order   []string
	targets []*legacyTarget
}

// parseLegacy reads the entries of legacy.txt. It checks the syntax of every line and the names that lines use
// (enum, label set, filter), not the schema: legacyBuild does that.
func parseLegacy(entries []entry) (*legacyDefs, error) {
	defs := &legacyDefs{enums: map[string]*legacyEnum{}}
	var cur *legacyTarget
	for _, e := range entries {
		var err error
		switch e.fields[0] {
		case dirEnum:
			err = defs.parseEnum(e)
		case dirTarget:
			cur, err = defs.parseTarget(e)
		case dirLabels, dirFilter, dirMetric:
			if cur == nil {
				err = fmt.Errorf("%s before the first target line; open a block with target <Name> <form> [platform]", e.fields[0])
				break
			}
			switch e.fields[0] {
			case dirLabels:
				err = defs.parseSet(cur, e)
			case dirFilter:
				err = parseFilter(cur, e)
			default:
				err = defs.parseMetric(cur, e)
			}
		default:
			err = fmt.Errorf("unknown directive %q; want enum, target, labels, filter or metric", e.fields[0])
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.where(), err)
		}
	}
	return defs, nil
}

func (d *legacyDefs) parseEnum(e entry) error {
	if len(e.fields) < 3 {
		return fmt.Errorf("want %q, got %d field(s)", "enum <name> <text> <text> ...", len(e.fields))
	}
	name := e.fields[1]
	if err := checkLabelName(name); err != nil {
		return fmt.Errorf("enum name: %w", err)
	}
	if _, dup := d.enums[name]; dup {
		return fmt.Errorf("enum %s is defined twice", name)
	}
	d.enums[name] = &legacyEnum{entry: e, name: name, values: e.fields[2:]}
	d.order = append(d.order, name)
	return nil
}

func (d *legacyDefs) parseTarget(e entry) (*legacyTarget, error) {
	const form = "target <Name> <command>[:<keyword>...] [software|appliance]"
	if len(e.fields) < 3 || len(e.fields) > 4 {
		return nil, fmt.Errorf("want %q, got %d field(s)", form, len(e.fields))
	}
	t := &catalog.LegacyTarget{Name: e.fields[1], Form: e.fields[2], Platform: catalog.Both}
	if err := checkName(t.Name); err != nil {
		return nil, fmt.Errorf("target name: %w", err)
	}
	for _, other := range d.targets {
		if other.target.Name == t.Name {
			return nil, fmt.Errorf("target %s is defined twice (first at %s)", t.Name, other.where())
		}
	}
	for _, kw := range strings.Split(t.Form, pathSep) {
		if !validElementName(kw) {
			return nil, fmt.Errorf("form %q: want <command>[:<keyword>...] with plain element names", t.Form)
		}
	}
	if len(e.fields) == 4 {
		switch p := catalog.Platform(e.fields[3]); p {
		case catalog.Software, catalog.Appliance:
			t.Platform = p
		default:
			return nil, fmt.Errorf("unknown platform %q; want software or appliance", e.fields[3])
		}
	}
	lt := &legacyTarget{entry: e, target: t}
	d.targets = append(d.targets, lt)
	return lt, nil
}

// checkName reports whether s is a plain name: letters, digits and underscores.
func checkName(s string) error {
	if s == "" || strings.IndexFunc(s, func(r rune) bool { return !isNameChar(r) }) >= 0 {
		return fmt.Errorf("name %q must consist of letters, digits and _", s)
	}
	return nil
}

func (d *legacyDefs) parseSet(t *legacyTarget, e entry) error {
	if len(e.fields) < 2 {
		return fmt.Errorf("want %q", "labels <set> <label>=<source> ...")
	}
	name := e.fields[1]
	if err := checkName(name); err != nil {
		return fmt.Errorf("label set: %w", err)
	}
	for _, s := range t.sets {
		if s.set.Name == name {
			return fmt.Errorf("label set %s is defined twice in target %s (first at %s)", name, t.target.Name, s.where())
		}
	}
	set := &catalog.LegacySet{Name: name}
	seen := map[string]bool{}
	for _, f := range e.fields[2:] {
		label, src, ok := strings.Cut(f, "=")
		if !ok {
			return fmt.Errorf("want <label>=<source>, got %q", f)
		}
		if err := checkLabelName(label); err != nil {
			return err
		}
		if seen[label] {
			return fmt.Errorf("label %s appears twice in set %s", label, name)
		}
		seen[label] = true
		l, err := parseSource(src)
		if err != nil {
			return fmt.Errorf("label %s: %w", label, err)
		}
		l.Name = label
		set.Labels = append(set.Labels, l)
	}
	t.sets = append(t.sets, &legacySet{entry: e, set: set})
	return nil
}

// parseSource reads a label source: <path>, "" (empty text), const(<text>), host(<path>), index(<rowpath>),
// join(<path>,"<sep>",<path>...) or derive(<func>,<path>...).
func parseSource(s string) (catalog.LegacyLabel, error) {
	if s == "" {
		return catalog.LegacyLabel{Kind: catalog.SourceConst}, nil
	}
	fn, args, isCall, err := splitCall(s)
	if err != nil {
		return catalog.LegacyLabel{}, err
	}
	if !isCall {
		if err := checkPath(s); err != nil {
			return catalog.LegacyLabel{}, err
		}
		return catalog.LegacyLabel{Kind: catalog.SourcePath, Paths: []string{s}}, nil
	}
	switch fn {
	case "const":
		return catalog.LegacyLabel{Kind: catalog.SourceConst, Text: args}, nil
	case "host", "index":
		if err := checkPath(args); err != nil {
			return catalog.LegacyLabel{}, err
		}
		return catalog.LegacyLabel{Kind: catalog.LegacySourceKind(fn), Paths: []string{args}}, nil
	case "join":
		parts := strings.Split(args, ",")
		if len(parts) < 3 || len(parts)%2 == 0 {
			return catalog.LegacyLabel{}, fmt.Errorf("want join(<path>,\"<sep>\",<path>[,\"<sep>\",<path>...]), got %q", s)
		}
		var paths, seps []string
		for i, p := range parts {
			if i%2 == 0 {
				if err := checkPath(p); err != nil {
					return catalog.LegacyLabel{}, err
				}
				paths = append(paths, p)
			} else {
				seps = append(seps, p)
			}
		}
		return catalog.LegacyLabel{Kind: catalog.SourceJoin, Seps: seps, Paths: paths}, nil
	case "derive":
		name, rest, ok := strings.Cut(args, ",")
		if !ok {
			return catalog.LegacyLabel{}, fmt.Errorf("want derive(<func>,<path>...), got %q", s)
		}
		paths, err := splitPaths(rest)
		if err != nil {
			return catalog.LegacyLabel{}, err
		}
		return catalog.LegacyLabel{Kind: catalog.SourceDerive, Func: name, Paths: paths}, nil
	}
	return catalog.LegacyLabel{}, fmt.Errorf("unknown label source %s(...); want const, host, index, join or derive", fn)
}

// splitCall splits name(args); isCall is false for text without a parenthesis.
func splitCall(s string) (fn, args string, isCall bool, err error) {
	open := strings.IndexByte(s, '(')
	if open < 0 {
		if strings.ContainsAny(s, ")") {
			return "", "", false, fmt.Errorf("unbalanced parenthesis in %q", s)
		}
		return "", "", false, nil
	}
	if !strings.HasSuffix(s, ")") || open == 0 {
		return "", "", false, fmt.Errorf("malformed expression %q; want name(arguments)", s)
	}
	return s[:open], s[open+1 : len(s)-1], true, nil
}

func splitPaths(s string) ([]string, error) {
	paths := strings.Split(s, ",")
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

func parseFilter(t *legacyTarget, e entry) error {
	const form = "filter <name> <path> =|~|!= <text>  or  filter <name> <path> present|absent"
	if len(e.fields) < 4 {
		return fmt.Errorf("want %q, got %d field(s)", form, len(e.fields))
	}
	name := e.fields[1]
	if err := checkName(name); err != nil {
		return fmt.Errorf("filter name: %w", err)
	}
	c := catalog.LegacyCond{Path: e.fields[2], Op: catalog.LegacyOp(e.fields[3])}
	if err := checkPath(c.Path); err != nil {
		return err
	}
	switch c.Op {
	case catalog.OpEqual, catalog.OpContain, catalog.OpDiffer:
		if len(e.fields) != 5 {
			return fmt.Errorf("want %q, got %d field(s)", form, len(e.fields))
		}
		c.Text = e.fields[4]
	case catalog.OpPresent, catalog.OpAbsent:
		if len(e.fields) != 4 {
			return fmt.Errorf("operator %s takes no text: want %q", c.Op, form)
		}
	default:
		return fmt.Errorf("unknown operator %q; want =, ~, !=, present or absent", c.Op)
	}
	for _, f := range t.filters {
		if f.name == name {
			f.conds = append(f.conds, legacyCond{entry: e, cond: c})
			return nil
		}
	}
	t.filters = append(t.filters, &legacyFilter{name: name, conds: []legacyCond{{entry: e, cond: c}}})
	return nil
}

func (d *legacyDefs) parseMetric(t *legacyTarget, e entry) error {
	const form = `metric <name> gauge|counter <value> [labels=<set>] [filter=<name>] [scale=<n>] [div=<n>] [round] [bad=0] [only=software|appliance] "<help>"`
	if len(e.fields) < 5 {
		return fmt.Errorf("want %q, got %d field(s)", form, len(e.fields))
	}
	m := &catalog.LegacyMetric{Name: e.fields[1], Only: catalog.Both}
	if !legacyNameRe.MatchString(m.Name) {
		return fmt.Errorf("metric name %q is not a Prometheus name", m.Name)
	}
	switch e.fields[2] {
	case "gauge":
		m.Kind = catalog.Gauge
	case "counter":
		m.Kind = catalog.Counter
	default:
		return fmt.Errorf("unknown metric kind %q; want gauge or counter", e.fields[2])
	}
	v, err := d.parseValue(e.fields[3])
	if err != nil {
		return fmt.Errorf("value: %w", err)
	}
	m.Value = v
	if m.Help, err = unescapeHelp(e.fields[len(e.fields)-1]); err != nil {
		return fmt.Errorf("help text: %w", err)
	}
	seen := map[string]bool{}
	for _, f := range e.fields[4 : len(e.fields)-1] {
		key, _, _ := strings.Cut(f, "=")
		if seen[key] {
			return fmt.Errorf("option %q: %s is given twice", f, key)
		}
		seen[key] = true
		if err := parseOption(m, f); err != nil {
			return fmt.Errorf("option %q: %w", f, err)
		}
	}
	t.metrics = append(t.metrics, legacyMetric{entry: e, metric: m})
	return nil
}

// parseOption reads one option of a metric line.
func parseOption(m *catalog.LegacyMetric, f string) error {
	key, val, hasVal := strings.Cut(f, "=")
	number := func() (float64, error) {
		v, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
			return 0, fmt.Errorf("want a positive finite number, got %q", val)
		}
		return v, nil
	}
	var err error
	switch {
	case key == "round" && !hasVal:
		m.Round = true
	case key == "labels" && hasVal:
		m.Set = val
	case key == "filter" && hasVal:
		m.Filter = val
	case key == "scale" && hasVal:
		m.Scale, err = number()
	case key == "div" && hasVal:
		m.Div, err = number()
	case key == "bad" && hasVal:
		if val != "0" {
			return fmt.Errorf("bad takes 0 only")
		}
		m.BadZero = true
	case key == "only" && hasVal:
		switch p := catalog.Platform(val); p {
		case catalog.Software, catalog.Appliance:
			m.Only = p
		default:
			return fmt.Errorf("want software or appliance, got %q", val)
		}
	default:
		return fmt.Errorf("unknown option; want labels=, filter=, scale=, div=, round, bad=0 or only=; " +
			"the help text goes last, in double quotes")
	}
	return err
}

// parseValue reads a value expression: <path>, enum(<path>,<enum>), contains(<path>,<text>), number(<path>),
// trimlast(<path>), derive(<func>,<path>[,<path>...]), const(<number>), count(<rowpath>) or any(<rowpath>).
func (d *legacyDefs) parseValue(s string) (catalog.LegacyValue, error) {
	fn, args, isCall, err := splitCall(s)
	if err != nil {
		return catalog.LegacyValue{}, err
	}
	if !isCall {
		if err := checkPath(s); err != nil {
			return catalog.LegacyValue{}, err
		}
		return catalog.LegacyValue{Kind: catalog.ValuePath, Paths: []string{s}}, nil
	}
	one := func(kind catalog.LegacyValueKind) (catalog.LegacyValue, error) {
		if err := checkPath(args); err != nil {
			return catalog.LegacyValue{}, err
		}
		return catalog.LegacyValue{Kind: kind, Paths: []string{args}}, nil
	}
	switch fn {
	case "number", "trimlast", "count", "any":
		return one(catalog.LegacyValueKind(fn))
	case "const":
		c, err := strconv.ParseFloat(args, 64)
		if err != nil || math.IsNaN(c) || math.IsInf(c, 0) {
			return catalog.LegacyValue{}, fmt.Errorf("const wants a finite number, got %q", args)
		}
		return catalog.LegacyValue{Kind: catalog.ValueConst, Const: c}, nil
	case "enum", "contains":
		p, rest, ok := strings.Cut(args, ",")
		if !ok || rest == "" {
			return catalog.LegacyValue{}, fmt.Errorf("want %s(<path>,<%s>), got %q", fn, map[string]string{"enum": "enum", "contains": "text"}[fn], s)
		}
		if err := checkPath(p); err != nil {
			return catalog.LegacyValue{}, err
		}
		if fn == "contains" {
			return catalog.LegacyValue{Kind: catalog.ValueContains, Paths: []string{p}, Text: rest}, nil
		}
		en, ok := d.enums[rest]
		if !ok {
			return catalog.LegacyValue{}, fmt.Errorf("enum %q is not defined; add an enum line", rest)
		}
		en.used = true
		return catalog.LegacyValue{Kind: catalog.ValueEnum, Paths: []string{p}, Enum: en.values, EnumName: en.name}, nil
	case "derive":
		name, rest, ok := strings.Cut(args, ",")
		if !ok {
			return catalog.LegacyValue{}, fmt.Errorf("want derive(<func>,<path>[,<path>...]), got %q", s)
		}
		paths, err := splitPaths(rest)
		if err != nil {
			return catalog.LegacyValue{}, err
		}
		return catalog.LegacyValue{Kind: catalog.ValueDerive, Func: name, Paths: paths}, nil
	}
	return catalog.LegacyValue{}, fmt.Errorf("unknown value %s(...); want enum, contains, number, trimlast, derive, "+
		"const, count or any, or a path", fn)
}

// legacyBuild checks the parsed definitions against the schemas and attaches the targets to their commands. Every
// problem is returned (as a list), each naming its file and line.
func legacyBuild(defs *legacyDefs, cmds map[string]*catalog.Command) []error {
	var errs []error
	fail := func(e entry, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", e.where(), fmt.Sprintf(format, args...)))
	}
	for _, lt := range defs.targets {
		t := lt.target
		cmd, ok := cmds[t.Command()]
		if !ok {
			fail(lt.entry, "target %s: command %q is not in the catalog (a command with no reply schema, or a typo); "+
				"fix the form %q", t.Name, t.Command(), t.Form)
			continue
		}
		platforms := legacyPlatforms(cmd, t.Platform)
		if len(platforms) == 0 {
			fail(lt.entry, "target %s: command %s is not available on platform %s", t.Name, cmd.Name, t.Platform)
			continue
		}
		bad := false
		for _, p := range platforms {
			if !formResolves(cmd.Grammar(p).Root, strings.Split(t.Form, pathSep)[1:]) {
				fail(lt.entry, "target %s: the form %q does not resolve against the request grammar of %s on %s; "+
					"give the keywords of one branch in grammar order, as docs/catalog/%s.md shows", t.Name, t.Form,
					cmd.Name, p, cmd.Name)
				bad = true
			}
		}
		if bad {
			continue
		}
		errs = append(errs, legacyTargetBuild(lt, cmd, platforms, defs)...)
		cmd.Legacy = append(cmd.Legacy, t)
	}
	for _, name := range defs.order {
		if en := defs.enums[name]; !en.used {
			fail(en.entry, "enum %s is used by no metric; remove it or use it with enum(<path>,%s)", name, name)
		}
	}
	return errs
}

// legacyTargetBuild fills in the target from its block and checks its metrics against the reply trees.
func legacyTargetBuild(lt *legacyTarget, cmd *catalog.Command, platforms []catalog.Platform, defs *legacyDefs) []error {
	var errs []error
	t := lt.target
	fail := func(e entry, format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: target %s: %s", e.where(), t.Name, fmt.Sprintf(format, args...)))
	}
	for _, s := range lt.sets {
		t.Sets = append(t.Sets, s.set)
	}
	for _, f := range lt.filters {
		cf := &catalog.LegacyFilter{Name: f.name}
		for _, c := range f.conds {
			cf.Conds = append(cf.Conds, c.cond)
		}
		t.Filters = append(t.Filters, cf)
	}
	usedSets, usedFilters := map[string]bool{}, map[string]bool{}
	byName := map[string]legacyMetric{}
	for _, lm := range lt.metrics {
		m := lm.metric
		if m.Set != "" {
			usedSets[m.Set] = true
			if t.Set(m.Set) == nil {
				fail(lm.entry, "metric %s: label set %q is not defined in the target; add labels %s ...", m.Name, m.Set, m.Set)
				continue
			}
		}
		if m.Filter != "" {
			usedFilters[m.Filter] = true
			if t.FilterByName(m.Filter) == nil {
				fail(lm.entry, "metric %s: filter %q is not defined in the target; add filter %s ...", m.Name, m.Filter, m.Filter)
				continue
			}
		}
		if m.Only != catalog.Both && !t.Platform.Includes(m.Only) {
			fail(lm.entry, "metric %s: only=%s never applies, the target is limited to %s", m.Name, m.Only, t.Platform)
			continue
		}
		if prev, dup := byName[m.Name]; dup {
			if err := legacyDuplicate(t, prev.metric, m); err != "" {
				fail(lm.entry, "metric %s: %s (first at %s)", m.Name, err, prev.where())
				continue
			}
		}
		byName[m.Name] = lm
		for _, msg := range legacyCheckDerive(t, m) {
			fail(lm.entry, "metric %s: %s", m.Name, msg)
		}
		concrete, err := legacyExpand(t, m, cmd, platforms)
		if err != nil {
			fail(lm.entry, "metric %s: %v", m.Name, err)
			continue
		}
		t.Metrics = append(t.Metrics, concrete...)
		for _, cm := range concrete {
			for _, p := range platforms {
				if !cm.Only.Includes(p) {
					continue
				}
				if _, err := cmd.Reply(p).Resolve(t, cm); err != nil {
					fail(lm.entry, "metric %s on %s: %v; fix the path (docs/catalog/%s.md lists the reply tree) or the "+
						"sources", m.Name, p, err, cmd.Name)
				}
			}
		}
	}
	t.Sets = slices.DeleteFunc(t.Sets, func(s *catalog.LegacySet) bool { return legacySetHasStar(s) })
	t.Filters = slices.DeleteFunc(t.Filters, func(f *catalog.LegacyFilter) bool { return legacyFilterHasStar(f) })
	for _, s := range lt.sets {
		if !usedSets[s.set.Name] {
			fail(s.entry, "label set %s is used by no metric; remove it or use it with labels=%s", s.set.Name, s.set.Name)
		}
	}
	for _, f := range lt.filters {
		if !usedFilters[f.name] {
			fail(f.conds[0].entry, "filter %s is used by no metric; remove it or use it with filter=%s", f.name, f.name)
		}
	}
	return errs
}

// starSeg is the path segment that stands for each element that fits: legacy.txt writes
// client/*/client/name for the client rows of every virtual router (primary, backup and internal), as today's
// getters read them (xml:",any").
const (
	starSeg = "*"
	elemSep = "/" // between the elements of a reply path
)

func hasStar(p string) bool { return slices.Contains(strings.Split(p, elemSep), starSeg) }

func legacySetHasStar(s *catalog.LegacySet) bool {
	for _, l := range s.Labels {
		if slices.ContainsFunc(l.Paths, hasStar) {
			return true
		}
	}
	return false
}

func legacyFilterHasStar(f *catalog.LegacyFilter) bool {
	return slices.ContainsFunc(f.Conds, func(c catalog.LegacyCond) bool { return hasStar(c.Path) })
}

// withStar returns the path with its * segment replaced by name.
func withStar(p, name string) string {
	segs := strings.Split(p, elemSep)
	for i, s := range segs {
		if s == starSeg {
			segs[i] = name
		}
	}
	return strings.Join(segs, elemSep)
}

// legacyExpand returns the metrics a line stands for: the line itself, or, when a path has a * segment, one copy per
// element name at that position for which the copy resolves on every platform of the target. A copy reads the label
// set and filter it names as the same set and filter with the star replaced (named <name>@<element>, added to the
// target once). No element that fits is an error.
func legacyExpand(t *catalog.LegacyTarget, m *catalog.LegacyMetric, cmd *catalog.Command, platforms []catalog.Platform) ([]*catalog.LegacyMetric, error) {
	set, filter := t.Set(m.Set), t.FilterByName(m.Filter)
	var paths []string
	paths = append(paths, m.Value.Paths...)
	if set != nil {
		for _, l := range set.Labels {
			paths = append(paths, l.Paths...)
		}
	}
	if filter != nil {
		for _, c := range filter.Conds {
			paths = append(paths, c.Path)
		}
	}
	var first string
	for _, p := range paths {
		if hasStar(p) {
			first = p
			break
		}
	}
	if first == "" {
		return []*catalog.LegacyMetric{m}, nil
	}
	prefix, _, _ := strings.Cut(first, elemSep+starSeg)
	parent, err := cmd.Reply(platforms[0]).Find(prefix)
	if err != nil {
		return nil, fmt.Errorf("path %s: %w", first, err)
	}
	var out []*catalog.LegacyMetric
	var firstErr error
	for _, child := range parent.Node.Children {
		cm := *m
		cm.Value.Paths = make([]string, len(m.Value.Paths))
		for i, p := range m.Value.Paths {
			cm.Value.Paths[i] = withStar(p, child.Name)
		}
		addedSet, addedFilter := false, false
		if set != nil && legacySetHasStar(set) {
			cm.Set = set.Name + "@" + child.Name
			if t.Set(cm.Set) == nil {
				addedSet = true
				cs := &catalog.LegacySet{Name: cm.Set}
				for _, l := range set.Labels {
					cl := l
					cl.Paths = make([]string, len(l.Paths))
					for i, p := range l.Paths {
						cl.Paths[i] = withStar(p, child.Name)
					}
					cs.Labels = append(cs.Labels, cl)
				}
				t.Sets = append(t.Sets, cs)
			}
		}
		if filter != nil && legacyFilterHasStar(filter) {
			cm.Filter = filter.Name + "@" + child.Name
			if t.FilterByName(cm.Filter) == nil {
				addedFilter = true
				cf := &catalog.LegacyFilter{Name: cm.Filter}
				for _, c := range filter.Conds {
					c.Path = withStar(c.Path, child.Name)
					cf.Conds = append(cf.Conds, c)
				}
				t.Filters = append(t.Filters, cf)
			}
		}
		ok := true
		for _, p := range platforms {
			if !cm.Only.Includes(p) {
				continue
			}
			if _, err := cmd.Reply(p).Resolve(t, &cm); err != nil {
				ok = false
				if firstErr == nil {
					firstErr = fmt.Errorf("%s: %w", child.Name, err)
				}
				break
			}
		}
		if ok {
			out = append(out, &cm)
			continue
		}
		if addedSet { // a copy that does not resolve leaves nothing behind
			t.Sets = t.Sets[:len(t.Sets)-1]
		}
		if addedFilter {
			t.Filters = t.Filters[:len(t.Filters)-1]
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no element at the * of %s fits the metric's paths (first problem: %v); a * stands for the "+
			"children of %s that have the rest of the path", first, firstErr, prefix)
	}
	return out, nil
}

// legacyDuplicate explains why a second metric of the same name in one target is not allowed: only a branch of one
// metric (different filters, one name, the same kind and label names) is.
func legacyDuplicate(t *catalog.LegacyTarget, a, b *catalog.LegacyMetric) string {
	switch {
	case a.Filter == "" || b.Filter == "" || a.Filter == b.Filter:
		return "the name is used twice in the target; a name may repeat only as branches with different filter= names"
	case a.Kind != b.Kind || strings.Join(t.LabelNames(a), ",") != strings.Join(t.LabelNames(b), ","):
		return "the branches of one name must have the same kind and label names"
	}
	return ""
}

// legacyCheckDerive checks the derive functions of a metric's value and labels: they exist and take that many leaves.
func legacyCheckDerive(t *catalog.LegacyTarget, m *catalog.LegacyMetric) []string {
	var out []string
	if m.Value.Kind == catalog.ValueDerive {
		f, ok := derive.LookupValue(m.Value.Func)
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("derive function %q does not exist; the value functions are %s", m.Value.Func,
				strings.Join(derive.ValueNames(), ", ")))
		case !f.Accepts(len(m.Value.Paths)):
			out = append(out, fmt.Sprintf("derive(%s) takes %s path(s), got %d", m.Value.Func, arityText(f.Min, f.Max),
				len(m.Value.Paths)))
		}
	}
	if set := t.Set(m.Set); set != nil {
		for _, l := range set.Labels {
			if l.Kind != catalog.SourceDerive {
				continue
			}
			f, ok := derive.LookupLabel(l.Func)
			switch {
			case !ok:
				out = append(out, fmt.Sprintf("label %s: derive function %q does not exist; the label functions are %s",
					l.Name, l.Func, strings.Join(derive.LabelNames(), ", ")))
			case !f.Accepts(len(l.Paths)):
				out = append(out, fmt.Sprintf("label %s: derive(%s) takes %s path(s), got %d", l.Name, l.Func,
					arityText(f.Min, f.Max), len(l.Paths)))
			}
		}
	}
	return out
}

func arityText(minArgs, maxArgs int) string {
	switch {
	case maxArgs < 0:
		return fmt.Sprintf("at least %d", minArgs)
	case minArgs == maxArgs:
		return strconv.Itoa(minArgs)
	}
	return fmt.Sprintf("%d to %d", minArgs, maxArgs)
}

// legacyPlatforms returns the platforms a target applies to: its own, among those the command has.
func legacyPlatforms(cmd *catalog.Command, tp catalog.Platform) []catalog.Platform {
	var out []catalog.Platform
	for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
		if tp.Includes(p) && cmd.Grammar(p) != nil && cmd.Reply(p) != nil {
			out = append(out, p)
		}
	}
	return out
}

// formResolves reports whether the keywords appear in the grammar below n in this order: the keywords of one branch
// are siblings in sequences and choices, in the order of the request schema, not nested in each other.
func formResolves(n *catalog.GrammarNode, keywords []string) bool {
	next := 0
	var walk func(n *catalog.GrammarNode)
	walk = func(n *catalog.GrammarNode) {
		for _, c := range n.Children {
			if next < len(keywords) && c.Kind == catalog.Keyword && c.Name == keywords[next] {
				next++
			}
			walk(c)
		}
	}
	walk(n)
	return next == len(keywords)
}

// unescapeHelp reads the Go escapes of a help text (\uXXXX for a character outside ASCII, \\ for a backslash): the
// override files are plain ASCII, today's help texts are not.
func unescapeHelp(s string) (string, error) {
	if !strings.Contains(s, "\\") {
		return s, nil
	}
	out, err := strconv.Unquote(`"` + s + `"`)
	if err != nil {
		return "", fmt.Errorf("bad escape in %q; use \\uXXXX or \\\\ only: %w", s, err)
	}
	return out, nil
}
