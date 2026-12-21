package parity_test

// Probing places what the number match cannot: a bool leaf (true/false is not unique) and a text enumeration (the
// synthetic text is a number, which no enumeration knows). A probe rewrites every instance of one leaf, runs the
// getter again and reads which series, and which label of it, changed.

import (
	"fmt"
	"sort"
)

// probeResult is what the probes found, by group key.
type probeResult struct {
	value map[string][]valueSrc
	label map[string]map[int][]string
}

func newProbeResult() *probeResult {
	return &probeResult{value: map[string][]valueSrc{}, label: map[string]map[int][]string{}}
}

func (p *probeResult) addValue(group string, s valueSrc) {
	for _, have := range p.value[group] {
		if have == s {
			return
		}
	}
	p.value[group] = append(p.value[group], s)
}

func (p *probeResult) addLabel(group string, k int, path string) {
	if p.label[group] == nil {
		p.label[group] = map[int][]string{}
	}
	for _, have := range p.label[group][k] {
		if have == path {
			return
		}
	}
	p.label[group][k] = append(p.label[group][k], path)
}

// groupIndices maps each group key to the indices of its series in the raw emission list.
func groupIndices(raw []series) map[string][]int {
	out := map[string][]int{}
	for i, s := range raw {
		out[s.groupKey()] = append(out[s.groupKey()], i)
	}
	return out
}

// sameShape reports whether two emission lists hold the same series names and labels in the same order.
func sameShape(a, b []series) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].groupKey() != b[i].groupKey() {
			return false
		}
	}
	return true
}

// probeMaxTries bounds the enumeration entries tried per leaf; the highest numbers go first, because the entries
// the getter does not know (states.txt adds "Unknown") sit at the end.
const probeMaxTries = 3

// probeTarget runs the bool flips and the enumeration probes of one target on one broker kind. base is the
// emission list of the unmodified reply.
func probeTarget(b *broker, tg target, hw bool, reply string, leaves []leaf, rules []statesRule, base []series, res *probeResult) error {
	groups := groupIndices(base)
	boolPaths := map[string]bool{}
	allBool := map[string]bool{}
	for _, l := range leaves {
		if _, seen := allBool[l.Path]; !seen {
			allBool[l.Path] = true
		}
		allBool[l.Path] = allBool[l.Path] && (l.Text == "true" || l.Text == "false")
	}
	for p, isBool := range allBool {
		if isBool {
			boolPaths[p] = true
		}
	}
	for _, p := range sortedKeys(boolPaths) {
		mutated, err := rewriteLeaves(reply, map[string]bool{p: true}, func(old string) string {
			if old == "true" {
				return "false"
			}
			return "true"
		})
		if err != nil {
			return err
		}
		b.set(mutated)
		run := runToday(b, tg, hw)
		if run.Err != nil || !sameShape(base, run.Raw) {
			continue
		}
		for gk, idxs := range groups {
			if allIndices(idxs, func(i int) bool { return run.Raw[i].Value != base[i].Value }) {
				res.addValue(gk, valueSrc{Path: p})
			}
			for k := range base[idxs[0]].LabelNames {
				if allIndices(idxs, func(i int) bool { return run.Raw[i].LabelValues[k] != base[i].LabelValues[k] }) {
					res.addLabel(gk, k, p)
				}
			}
		}
	}

	enumPaths := map[string]statesRule{}
	for _, l := range leaves {
		for _, r := range rules {
			if matchPattern(r.Pattern, l.Path) {
				enumPaths[l.Path] = r
				break
			}
		}
	}
	for _, p := range sortedKeys(enumPaths) {
		rule := enumPaths[p]
		tries := 0
		for i := len(rule.Entries) - 1; i >= 0 && tries < probeMaxTries; i-- {
			entry := rule.Entries[i]
			if entry.Text == "" || entry.Num < 0 {
				continue
			}
			tries++
			mutated, err := rewriteLeaves(reply, map[string]bool{p: true}, func(string) string { return entry.Text })
			if err != nil {
				return err
			}
			b.set(mutated)
			run := runToday(b, tg, hw)
			if run.Err != nil || !sameShape(base, run.Raw) {
				continue
			}
			found := false
			for gk, idxs := range groups {
				if allIndices(idxs, func(i int) bool { return run.Raw[i].Value == entry.Num && base[i].Value != entry.Num }) {
					res.addValue(gk, valueSrc{Path: p, Fn: "enum", Enum: enumKey(enumTexts(rule, entry.Num))})
					found = true
				}
			}
			if found {
				break
			}
		}
	}
	b.set(reply)
	return nil
}

func allIndices(idxs []int, pred func(int) bool) bool {
	for _, i := range idxs {
		if !pred(i) {
			return false
		}
	}
	return len(idxs) > 0
}

// enumTexts returns the texts of a rule by position up to the verified number; a hole stays empty.
func enumTexts(rule statesRule, upTo float64) []string {
	var texts []string
	for _, e := range rule.Entries {
		if e.Num > upTo || e.Num < 0 || e.Num != float64(int(e.Num)) {
			continue
		}
		for len(texts) <= int(e.Num) {
			texts = append(texts, "")
		}
		texts[int(e.Num)] = e.Text
	}
	return texts
}

// describeProbe renders probe sources for a report line.
func describeProbe(srcs []valueSrc, enums map[string]string) string {
	parts := make([]string, 0, len(srcs))
	for _, s := range srcs {
		parts = append(parts, s.expr(enums))
	}
	sort.Strings(parts)
	return fmt.Sprint(parts)
}
