package parity_test

// The matching helpers of the draft: they place a series' value and label values on the leaves of the reply that
// produced it. The synthetic replies hold one unique number per field, so a number or text equal to a leaf's text
// names that leaf; bool leaves and text enumerations are placed by probing (see probe_test.go).

import (
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
)

// valueScales are the factors today's getters apply to a leaf: KB, MB and GB to bytes, million to units.
var valueScales = []float64{1024, 1048576, 1073741824, 1000000, scaleDiv1e6}

// scaleDiv1e6 marks a value divided by one million (microseconds to seconds); legacy.txt writes it scale=1e-06.
const scaleDiv1e6 = -1000000

// valueSrc is where a series' value comes from in legacy.txt terms.
type valueSrc struct {
	Path  string
	Scale float64 // 0 or 1: none; scaleDiv1e6: divided by a million
	Fn    string  // "": the leaf; number, trimlast, enum
	Enum  string  // Fn enum: the canonical key of the list, see enumKey
}

// expr renders the value source; enums maps a list key to its name.
func (v valueSrc) expr(enums map[string]string) string {
	switch v.Fn {
	case "number", "trimlast":
		return v.Fn + "(" + v.Path + ")"
	case "enum":
		return "enum(" + v.Path + "," + enums[v.Enum] + ")"
	}
	return v.Path
}

// hint is what the getter source says about how a metric's value is computed.
type hint struct {
	Round    bool // math.Round(...) around the value
	Parse    bool // the value is a text leaf parsed with strconv.ParseFloat
	TrimLast bool // ... after cutting its last character
	Enum     bool // encodeMetricMulti
	Bool     bool // encodeMetricBool or a comparison
	Contains bool // strings.Contains
	Const    bool // a literal number (an info series is 1)
	Count    bool // len(...): the number of rows or members
	Compute  bool // a division or another computation on several leaves
}

// leafIndex answers which leaf paths hold a text.
type leafIndex struct {
	pathTexts map[string][]string // distinct texts of each path in document order
	textPaths map[string][]string // sorted paths holding each text
}

func newLeafIndex(leaves []leaf) leafIndex {
	idx := leafIndex{pathTexts: map[string][]string{}, textPaths: map[string][]string{}}
	seen := map[leaf]bool{}
	for _, l := range leaves {
		if seen[l] {
			continue
		}
		seen[l] = true
		idx.pathTexts[l.Path] = append(idx.pathTexts[l.Path], l.Text)
		idx.textPaths[l.Text] = append(idx.textPaths[l.Text], l.Path)
	}
	for _, paths := range idx.textPaths {
		sort.Strings(paths)
	}
	return idx
}

// valueCandidates returns the sources whose leaf yields v: the leaf itself first, then the scaled forms.
// Nothing found: the value is computed (a ratio, a sum) or comes from a text the reply does not hold.
func valueCandidates(idx leafIndex, v float64, h hint) []valueSrc {
	if h.TrimLast {
		for _, scale := range append([]float64{1}, valueScales...) {
			if c := scanLeaves(idx, v, scale, true, "trimlast"); len(c) > 0 {
				return c
			}
		}
		return nil
	}
	fn := ""
	if h.Parse {
		fn = "number"
	}
	if c := scanLeaves(idx, v, 1, false, fn); len(c) > 0 {
		return c
	}
	for _, scale := range valueScales {
		if c := scanLeaves(idx, v, scale, false, fn); len(c) > 0 {
			return c
		}
	}
	return nil
}

// scaled applies a scale: a negative one divides.
func scaled(f, scale float64) float64 {
	if scale < 0 {
		return f / -scale
	}
	return f * scale
}

func scanLeaves(idx leafIndex, v, scale float64, trim bool, fn string) []valueSrc {
	var out []valueSrc
	for _, p := range sortedKeys(idx.pathTexts) {
		for _, text := range idx.pathTexts[p] {
			if trim {
				if len(text) < 2 {
					continue
				}
				text = text[:len(text)-1]
			}
			f, err := strconv.ParseFloat(text, 64)
			if err != nil || math.IsNaN(f) || scaled(f, scale) != v {
				continue
			}
			src := valueSrc{Path: p, Fn: fn}
			if scale != 1 {
				src.Scale = scale
			}
			out = append(out, src)
			break
		}
	}
	return out
}

// intersectValues returns the sources every set holds, sorted.
func intersectValues(sets [][]valueSrc) []valueSrc {
	if len(sets) == 0 {
		return nil
	}
	count := map[valueSrc]int{}
	for _, set := range sets {
		seen := map[valueSrc]bool{}
		for _, s := range set {
			if !seen[s] {
				seen[s] = true
				count[s]++
			}
		}
	}
	var out []valueSrc
	for s, n := range count {
		if n == len(sets) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return fmt.Sprint(out[i]) < fmt.Sprint(out[j]) })
	return out
}

// intersectStrings returns the strings every set holds, sorted.
func intersectStrings(sets [][]string) []string {
	if len(sets) == 0 {
		return nil
	}
	count := map[string]int{}
	for _, set := range sets {
		seen := map[string]bool{}
		for _, s := range set {
			if !seen[s] {
				seen[s] = true
				count[s]++
			}
		}
	}
	var out []string
	for s, n := range count {
		if n == len(sets) {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// joinParts is a label value built as a + sep + b from two leaves.
type joinParts struct{ A, Sep, B string }

// splitJoin finds a label text that is two leaf texts around a separator of 1 to 3 non-alphanumeric characters.
func splitJoin(idx leafIndex, text string) (j joinParts, pathA, pathB string, ok bool) {
	for sepLen := 1; sepLen <= 3; sepLen++ {
		for i := 1; i+sepLen < len(text); i++ {
			a, sep, b := text[:i], text[i:i+sepLen], text[i+sepLen:]
			if strings.ContainsAny(sep, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
				continue
			}
			pa, pb := idx.textPaths[a], idx.textPaths[b]
			if len(pa) == 1 && len(pb) == 1 {
				return joinParts{a, sep, b}, pa[0], pb[0], true
			}
		}
	}
	return joinParts{}, "", "", false
}

// labelMatches reports whether a label name names a leaf: client_username and client-username, remote_vpn_name and
// vpn-name, vpn_name and local-vpn-name.
func labelMatches(label, leafName string) bool {
	n := strings.ReplaceAll(label, "_", "-")
	return n == leafName || strings.HasSuffix(n, "-"+leafName) || strings.HasSuffix(leafName, "-"+n)
}

func leafName(p string) string { return path.Base(p) }

// fixLabelOrder detects label values passed in the wrong order: labels that do not match the leaf they were placed
// on, but match the leaf of another such label (exactly, else by suffix), form a permutation; it returns the new
// source of every label and the indices that moved. Labels with no match are left alone.
func fixLabelOrder(labels, src []string) (out []string, moved []int, ok bool) {
	var bad []int
	for i := range labels {
		if src[i] != "" && !labelMatches(labels[i], leafName(src[i])) {
			bad = append(bad, i)
		}
	}
	out = append([]string(nil), src...)
	assigned := map[int]string{}
	for _, i := range bad {
		var exact, suffix []string
		for _, k := range bad {
			if k == i {
				continue
			}
			switch {
			case strings.ReplaceAll(labels[i], "_", "-") == leafName(src[k]):
				exact = append(exact, src[k])
			case labelMatches(labels[i], leafName(src[k])):
				suffix = append(suffix, src[k])
			}
		}
		found := exact
		if len(found) == 0 {
			found = suffix
		}
		switch len(found) {
		case 0:
			continue
		case 1:
			assigned[i] = found[0]
		default:
			return nil, nil, false
		}
	}
	// the moved labels must permute their own sources
	have, want := map[string]int{}, map[string]int{}
	for i, p := range assigned {
		moved = append(moved, i)
		want[p]++
		have[src[i]]++
	}
	if len(moved) < 2 {
		return nil, nil, false
	}
	for p, n := range want {
		if n != 1 || have[p] != 1 {
			return nil, nil, false
		}
	}
	sort.Ints(moved)
	for _, i := range moved {
		out[i] = assigned[i]
	}
	return out, moved, true
}

// stateEntry is one text=number pair of states.txt.
type stateEntry struct {
	Text string
	Num  float64
}

// statesRule is one line of states.txt: a path pattern and its texts.
type statesRule struct {
	Pattern string
	Entries []stateEntry // sorted by number
}

// parseStates reads the states.txt format: whitespace-separated fields, "double quotes" group text, '#' comment
// lines, the first field a path pattern and every other field text=number (split at the last '=').
func parseStates(content string) ([]statesRule, error) {
	var rules []statesRule
	for n, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := splitFields(line)
		rule := statesRule{Pattern: fields[0]}
		for _, f := range fields[1:] {
			i := strings.LastIndex(f, "=")
			if i < 0 {
				return nil, fmt.Errorf("states.txt line %d: field %q is not text=number", n+1, f)
			}
			num, err := strconv.ParseFloat(f[i+1:], 64)
			if err != nil {
				return nil, fmt.Errorf("states.txt line %d: field %q: %w", n+1, f, err)
			}
			rule.Entries = append(rule.Entries, stateEntry{Text: f[:i], Num: num})
		}
		sort.SliceStable(rule.Entries, func(i, j int) bool { return rule.Entries[i].Num < rule.Entries[j].Num })
		rules = append(rules, rule)
	}
	return rules, nil
}

// splitFields splits at whitespace; a "double quoted" part is one piece of a field, its quotes dropped.
func splitFields(line string) []string {
	var fields []string
	var cur strings.Builder
	inQuote, started := false, false
	for _, r := range line {
		switch {
		case r == '"':
			inQuote, started = !inQuote, true
		case (r == ' ' || r == '\t') && !inQuote:
			if started {
				fields = append(fields, cur.String())
				cur.Reset()
				started = false
			}
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	if started {
		fields = append(fields, cur.String())
	}
	return fields
}

// matchPattern reports whether an element path matches a states.txt pattern: '*' alone is one element, '**' any
// number of elements, other segments are path.Match patterns.
func matchPattern(pattern, p string) bool {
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
	if len(segs) == 0 {
		return false
	}
	if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
		return false
	}
	return matchSegments(pat[1:], segs[1:])
}

// enumKey is the canonical key of an enumeration: its texts by position, joined.
func enumKey(texts []string) string { return strings.Join(texts, "\x1f") }

// levenshtein is the edit distance of two strings.
func levenshtein(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// nearest returns the unique candidate closest to name within maxDist, or "" when none or a tie.
func nearest(name string, candidates []string, maxDist int) string {
	best, bestDist, tie := "", maxDist+1, false
	for _, c := range candidates {
		switch d := levenshtein(name, c); {
		case d < bestDist:
			best, bestDist, tie = c, d, false
		case d == bestDist:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}
