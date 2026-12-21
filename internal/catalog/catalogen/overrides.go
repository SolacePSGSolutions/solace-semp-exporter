package catalogen

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// Override files, read from Options.OverrideDir. Their formats are documented at the top of each file and in
// docs/CATALOG.md; every file is optional.
const (
	policyFile    = "policy.txt"
	labelsFile    = "labels.txt"
	namesFile     = "names.txt"
	countersFile  = "counters.txt"
	statesFile    = "states.txt"
	volatileFile  = "volatile.txt"
	wildcardsFile = "wildcards.txt"
)

// entry is one override line.
type entry struct {
	file   string
	line   int
	fields []string
}

func (e entry) where() string {
	return fmt.Sprintf("%s:%d", e.file, e.line)
}

type policyEntry struct {
	entry
	class   catalog.PolicyClass
	paging  bool   // a paging entry: blocked, but the engine sets or follows it
	target  string // as written
	command string // command glob; "*" for an element in every command
	element string // element glob; empty for a whole-command target
	reason  string
}

type labelEntry struct {
	entry
	path   string
	label  string
	leaves []string
}

type constEntry struct {
	entry
	path, label, value string
}

type valueEntry struct {
	entry
	path, value string
}

type pathEntry struct {
	entry
	path string
}

type wildcardEntry struct {
	entry
	command string
	path    []string // the keywords the parameter's branch requires, outer to inner
	param   string
}

type stateEntry struct {
	entry
	path   string
	states []catalog.State
}

// overrides holds the parsed override files and records which entries matched a schema path.
type overrides struct {
	policy     []policyEntry
	keys       []labelEntry
	attrs      []labelEntry
	siblings   []labelEntry
	scopes     []labelEntry
	singletons []pathEntry
	consts     []constEntry
	names      []valueEntry
	units      []valueEntry
	counters   []pathEntry
	states     []stateEntry
	volatile   []pathEntry
	wildcards  []wildcardEntry
	legacy     *legacyDefs     // legacy.txt; nil without the file
	used       map[string]bool // entry.where() -> matched
	found      map[string]bool // entry.where() + " " + leaf -> the leaf exists in a row the entry matched
}

func (o *overrides) use(e entry) {
	o.used[e.where()] = true
}

// unused returns one error line per entry that matched nothing, in file order.
func (o *overrides) unused() []string {
	var all []entry
	for _, e := range o.policy {
		all = append(all, e.entry)
	}
	for _, list := range [][]labelEntry{o.keys, o.attrs, o.siblings, o.scopes} {
		for _, e := range list {
			all = append(all, e.entry)
		}
	}
	for _, list := range [][]pathEntry{o.singletons, o.counters, o.volatile} {
		for _, e := range list {
			all = append(all, e.entry)
		}
	}
	for _, e := range o.consts {
		all = append(all, e.entry)
	}
	for _, list := range [][]valueEntry{o.names, o.units} {
		for _, e := range list {
			all = append(all, e.entry)
		}
	}
	for _, e := range o.states {
		all = append(all, e.entry)
	}
	for _, e := range o.wildcards {
		all = append(all, e.entry)
	}
	var out []string
	for _, e := range all {
		if !o.used[e.where()] {
			out = append(out, fmt.Sprintf("%s: %q matches no schema path; fix the path or remove the entry",
				e.where(), strings.Join(e.fields, " ")))
		}
	}
	for _, list := range [][]labelEntry{o.keys, o.attrs, o.scopes} {
		for _, e := range list {
			for _, leaf := range e.leaves {
				if o.used[e.where()] && !o.found[e.where()+" "+leaf] {
					out = append(out, fmt.Sprintf("%s: %q: candidate leaf %s exists in none of the rows the entry matches; "+
						"remove it or narrow the entry's path", e.where(), strings.Join(e.fields, " "), leaf))
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// loadOverrides reads every override file in dir.
func loadOverrides(dir string) (*overrides, error) {
	o := &overrides{used: map[string]bool{}, found: map[string]bool{}}
	parsers := []struct {
		file  string
		parse func(entry) error
	}{
		{policyFile, o.parsePolicy},
		{labelsFile, o.parseLabel},
		{namesFile, o.parseName},
		{countersFile, func(e entry) error { return o.parsePath(e, &o.counters) }},
		{statesFile, o.parseState},
		{volatileFile, func(e entry) error { return o.parsePath(e, &o.volatile) }},
		{wildcardsFile, o.parseWildcard},
	}
	for _, p := range parsers {
		entries, err := readEntries(dir, p.file)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if err := p.parse(e); err != nil {
				return nil, fmt.Errorf("%s: %w", e.where(), err)
			}
		}
	}
	entries, err := readEntries(dir, legacyFile)
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		if o.legacy, err = parseLegacy(entries); err != nil {
			return nil, err
		}
	}
	return o, nil
}

// readEntries tokenizes one override file; a missing file has no entries.
func readEntries(dir, file string) ([]entry, error) {
	data, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // override files named by the generator
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read override file: %w", err)
	}
	var out []entry
	for i, line := range strings.Split(string(data), "\n") {
		fields, err := tokenize(line)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", file, i+1, err)
		}
		if len(fields) > 0 {
			out = append(out, entry{file: file, line: i + 1, fields: fields})
		}
	}
	return out, nil
}

// tokenize splits a line into whitespace-separated fields; '#' starts a comment and double quotes group text
// (a"b c"d is one field, ab cd; "" is an empty field).
func tokenize(line string) ([]string, error) {
	var fields []string
	var cur strings.Builder
	inField, inQuote := false, false
	for _, r := range line {
		switch {
		case inQuote && r == '"':
			inQuote = false
		case inQuote:
			cur.WriteRune(r)
		case r == '"':
			inQuote, inField = true, true
		case r == '#':
			if inField {
				fields = append(fields, cur.String())
			}
			return fields, nil
		case r == ' ' || r == '\t' || r == '\r':
			if inField {
				fields = append(fields, cur.String())
				cur.Reset()
				inField = false
			}
		case r > '~' || r < ' ':
			return nil, fmt.Errorf("non-ASCII or control character %q; override files are plain ASCII", r)
		default:
			cur.WriteRune(r)
			inField = true
		}
	}
	if inQuote {
		return nil, fmt.Errorf("unterminated double quote")
	}
	if inField {
		fields = append(fields, cur.String())
	}
	return fields, nil
}

// checkPath validates an element path pattern: segments joined by '/', each an element name or a glob (Go
// path.Match: '*' alone matches any one element, *-rate-per-second a suffix), '**' any number of elements.
func checkPath(p string) error {
	if p == "" || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.Contains(p, "//") {
		return fmt.Errorf("malformed path %q: use element names below show joined with '/'", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("malformed glob %q in path %q: %w", seg, p, err)
		}
	}
	return nil
}

// matchPath reports whether an element path matches a pattern (a glob per segment, '**' zero or more segments).
func matchPath(pattern, p string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(p, "/"))
}

func matchSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if matchSegments(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 || !globMatch(pat[0], segs[0]) {
		return false
	}
	return matchSegments(pat[1:], segs[1:])
}

func wantFields(e entry, n int, form string) error {
	if len(e.fields) != n {
		return fmt.Errorf("want %q, got %d field(s)", form, len(e.fields))
	}
	return nil
}

func (o *overrides) parsePolicy(e entry) error {
	const form = "blocked|gated|paging <command> | *:<element> | <command>:<element> <reason...>"
	if len(e.fields) < 3 {
		return fmt.Errorf("want %q, got %d field(s)", form, len(e.fields))
	}
	p := policyEntry{entry: e, target: e.fields[1], reason: strings.Join(e.fields[2:], " ")}
	switch e.fields[0] {
	case "blocked":
		p.class = catalog.Blocked
	case "gated":
		p.class = catalog.Gated
	case "paging":
		p.class, p.paging = catalog.Blocked, true
	default:
		return fmt.Errorf("unknown policy %q; want blocked, gated or paging", e.fields[0])
	}
	cmd, elem, hasElem := strings.Cut(p.target, ":")
	if cmd == "" || (hasElem && elem == "") {
		return fmt.Errorf("malformed target %q; want <command>, *:<element> or <command>:<element>", p.target)
	}
	if p.paging && !hasElem {
		return fmt.Errorf("paging target %q names a whole command; a paging entry names an element, "+
			"*:<element> or <command>:<element>", p.target)
	}
	for _, glob := range []string{cmd, elem} {
		if _, err := path.Match(glob, ""); err != nil {
			return fmt.Errorf("malformed glob in target %q: %w", p.target, err)
		}
	}
	p.command, p.element = cmd, elem
	o.policy = append(o.policy, p)
	return nil
}

func (o *overrides) parseLabel(e entry) error {
	switch e.fields[0] {
	case "key", "attr":
		if err := wantFields(e, 4, e.fields[0]+" <rowpath> <label> <leaf>[,<leaf>...]"); err != nil {
			return err
		}
		l := labelEntry{entry: e, path: e.fields[1], label: e.fields[2], leaves: strings.Split(e.fields[3], ",")}
		if err := checkPath(l.path); err != nil {
			return err
		}
		if err := checkLabelName(l.label); err != nil {
			return err
		}
		for _, leaf := range l.leaves {
			if err := checkPath(leaf); err != nil {
				return fmt.Errorf("leaf: %w", err)
			}
		}
		if e.fields[0] == "key" {
			o.keys = append(o.keys, l)
		} else {
			o.attrs = append(o.attrs, l)
		}
	case "sibling":
		if err := wantFields(e, 4, "sibling <rowpath> <label> <leaf>"); err != nil {
			return err
		}
		l := labelEntry{entry: e, path: e.fields[1], label: e.fields[2], leaves: []string{e.fields[3]}}
		if err := checkPath(l.path); err != nil {
			return err
		}
		if err := checkLabelName(l.label); err != nil {
			return err
		}
		if !validElementName(l.leaves[0]) {
			return fmt.Errorf("sibling leaf %q must be one element name of the row's parent, without / or wildcards", l.leaves[0])
		}
		o.siblings = append(o.siblings, l)
	case "scope":
		if err := wantFields(e, 3, "scope <rowpath> <leaf>[,<leaf>...]"); err != nil {
			return err
		}
		l := labelEntry{entry: e, path: e.fields[1], label: vpnLabel, leaves: strings.Split(e.fields[2], ",")}
		if err := checkPath(l.path); err != nil {
			return err
		}
		for _, leaf := range l.leaves {
			if err := checkPath(leaf); err != nil {
				return fmt.Errorf("leaf: %w", err)
			}
		}
		o.scopes = append(o.scopes, l)
	case "singleton":
		return o.parsePathAt(e, 1, "singleton <rowpath>", &o.singletons)
	case "const":
		if err := wantFields(e, 3, "const <path> <label>=<value>"); err != nil {
			return err
		}
		label, value, ok := strings.Cut(e.fields[2], "=")
		if !ok {
			return fmt.Errorf("want <label>=<value>, got %q", e.fields[2])
		}
		if err := checkPath(e.fields[1]); err != nil {
			return err
		}
		if err := checkLabelName(label); err != nil {
			return err
		}
		o.consts = append(o.consts, constEntry{entry: e, path: e.fields[1], label: label, value: value})
	default:
		return fmt.Errorf("unknown directive %q; want key, attr, sibling, scope, singleton or const", e.fields[0])
	}
	return nil
}

func (o *overrides) parseName(e entry) error {
	if e.fields[0] != "name" && e.fields[0] != "unit" {
		return fmt.Errorf("unknown directive %q; want name or unit", e.fields[0])
	}
	if err := wantFields(e, 3, e.fields[0]+" <path> <value>"); err != nil {
		return err
	}
	v := valueEntry{entry: e, path: e.fields[1], value: e.fields[2]}
	if err := checkPath(v.path); err != nil {
		return err
	}
	if e.fields[0] == "name" {
		if !validOTLPName(v.value) {
			return fmt.Errorf("OTLP name %q must be solace.<segment>[.<segment>...] with segments of [a-zA-Z0-9_] that neither start nor end with _ nor contain __ (the Prometheus name collapses them)", v.value)
		}
		o.names = append(o.names, v)
		return nil
	}
	if !catalog.ValidUnit(v.value) {
		return fmt.Errorf("unit %q is not one PromName can render; use a UCUM unit such as By, MBy, s, ms, %%, {message} or By/s", v.value)
	}
	o.units = append(o.units, v)
	return nil
}

func (o *overrides) parsePath(e entry, into *[]pathEntry) error {
	return o.parsePathAt(e, 0, "<path>", into)
}

// parsePathAt parses an entry whose only argument is the path at field index i.
func (o *overrides) parsePathAt(e entry, i int, form string, into *[]pathEntry) error {
	if err := wantFields(e, i+1, form); err != nil {
		return err
	}
	if err := checkPath(e.fields[i]); err != nil {
		return err
	}
	*into = append(*into, pathEntry{entry: e, path: e.fields[i]})
	return nil
}

func (o *overrides) parseWildcard(e entry) error {
	const form = "<command>[:<keyword>...]:<parameter>"
	if err := wantFields(e, 1, form); err != nil {
		return err
	}
	names := strings.Split(e.fields[0], pathSep)
	if len(names) < 2 {
		return fmt.Errorf("want %q, got %q", form, e.fields[0])
	}
	for _, n := range names {
		if !validElementName(n) {
			return fmt.Errorf("want %q with plain element names, got %q", form, e.fields[0])
		}
	}
	o.wildcards = append(o.wildcards, wildcardEntry{entry: e, command: names[0], path: names[1 : len(names)-1],
		param: names[len(names)-1]})
	return nil
}

func (o *overrides) parseState(e entry) error {
	if len(e.fields) < 2 {
		return fmt.Errorf("want %q, got %d field(s)", "<path> <text>=<number> ...", len(e.fields))
	}
	s := stateEntry{entry: e, path: e.fields[0]}
	if err := checkPath(s.path); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, f := range e.fields[1:] {
		i := strings.LastIndex(f, "=")
		if i < 0 {
			return fmt.Errorf("want <text>=<number>, got %q", f)
		}
		v, err := strconv.ParseFloat(f[i+1:], 64)
		if err != nil {
			return fmt.Errorf("state %q: %w", f, err)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("state %q: the value must be a finite number", f)
		}
		if seen[f[:i]] {
			return fmt.Errorf("state text %q is mapped twice", f[:i])
		}
		seen[f[:i]] = true
		s.states = append(s.states, catalog.State{Text: f[:i], Value: v})
	}
	o.states = append(o.states, s)
	return nil
}

// isNameChar reports whether r may appear in a label name or an OTLP name segment.
func isNameChar(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// validOTLPName reports whether s is solace.<segment>[.<segment>...] with segments of [a-zA-Z0-9_] that neither
// start nor end with _ nor contain __: the Prometheus name joins the words with single underscores, so such a name
// would not survive the round trip.
func validOTLPName(s string) bool {
	segs := strings.Split(s, ".")
	if len(segs) < 2 || segs[0] != "solace" {
		return false
	}
	for _, seg := range segs[1:] {
		if seg == "" || strings.IndexFunc(seg, func(r rune) bool { return !isNameChar(r) }) >= 0 ||
			strings.HasPrefix(seg, "_") || strings.HasSuffix(seg, "_") || strings.Contains(seg, "__") {
			return false
		}
	}
	return true
}

// validElementName reports whether s is a plain XML element name: no path separator, no glob characters.
func validElementName(s string) bool {
	return s != "" && s != selfPath && !strings.ContainsAny(s, "/*?[]\\")
}

func checkLabelName(l string) error {
	bad := l == "" || (l[0] >= '0' && l[0] <= '9') || strings.HasPrefix(l, "__") ||
		strings.IndexFunc(l, func(r rune) bool { return !isNameChar(r) }) >= 0
	if bad {
		return fmt.Errorf("label name %q must match [a-zA-Z_][a-zA-Z0-9_]* and not start with __", l)
	}
	return nil
}
