package catalogen

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"solace_semp_exporter/internal/catalog"
)

const (
	wildcardValue = "*" // the default value set by wildcards.txt
	stringBase    = "xs:string"
	pathSep       = ":" // wildcards.txt: <command>[:<keyword>...]:<parameter>
)

// grammarParam is a parameter with the keywords its branch requires.
type grammarParam struct {
	node *catalog.GrammarNode
	// path lists the keywords that must be sent for the parameter to be sent, outer to inner (document order): the
	// keyword elements that contain it and the required keywords of every enclosing sequence. It is empty for a
	// command-level parameter, one the command takes without any keyword.
	path []string
	// mandatory: sent whenever its path is: the parameter and every compositor between it and the innermost element or
	// sequence that requires a path keyword (or the command) have minOccurs >= 1, and none is a choice.
	mandatory bool
}

// grammarParams lists every parameter of a grammar in schema order with its keyword path.
func grammarParams(root *catalog.GrammarNode) []grammarParam {
	order := map[*catalog.GrammarNode]int{}
	walkGrammar(root, func(n *catalog.GrammarNode) { order[n] = len(order) })
	var out []grammarParam
	var walk func(n *catalog.GrammarNode, ancestors []*catalog.GrammarNode)
	walk = func(n *catalog.GrammarNode, ancestors []*catalog.GrammarNode) {
		if n.Kind == catalog.Param {
			out = append(out, paramPath(n, ancestors, order))
			return
		}
		ancestors = append(ancestors, n)
		for _, c := range n.Children {
			walk(c, ancestors)
		}
	}
	walk(root, nil)
	return out
}

func paramPath(p *catalog.GrammarNode, ancestors []*catalog.GrammarNode, order map[*catalog.GrammarNode]int) grammarParam {
	required := map[*catalog.GrammarNode]bool{}
	for _, a := range ancestors[1:] { // the command keyword is no path element
		switch a.Kind {
		case catalog.Keyword:
			required[a] = true
		case catalog.Sequence:
			for _, k := range requiredKeywords(a) {
				required[k] = true
			}
		}
	}
	var nodes []*catalog.GrammarNode
	for k := range required {
		nodes = append(nodes, k)
	}
	sort.Slice(nodes, func(i, j int) bool { return order[nodes[i]] < order[nodes[j]] })
	gp := grammarParam{node: p, mandatory: p.Min >= 1}
	for _, k := range nodes {
		gp.path = append(gp.path, k.Name)
	}
	for i := len(ancestors) - 1; i > 0 && gp.mandatory; i-- {
		a := ancestors[i]
		if a.Kind == catalog.Keyword || (a.Kind == catalog.Sequence && len(requiredKeywords(a)) > 0) {
			break
		}
		gp.mandatory = a.Kind == catalog.Sequence && a.Min >= 1
	}
	return gp
}

// requiredKeywords returns the keywords a sequence cannot be sent without: its required keyword children and those of
// its required nested sequences.
func requiredKeywords(seq *catalog.GrammarNode) []*catalog.GrammarNode {
	var out []*catalog.GrammarNode
	for _, c := range seq.Children {
		switch {
		case c.Min < 1:
		case c.Kind == catalog.Keyword:
			out = append(out, c)
		case c.Kind == catalog.Sequence:
			out = append(out, requiredKeywords(c)...)
		}
	}
	return out
}

// positionalSlots returns the parameters that take the two positional values of a show value: the command-level VPN
// parameter (vpn-name, else vpn-name-pattern, see vpnSlotRank), and the first mandatory command-level parameter that
// is not a VPN parameter. Either may be empty.
func positionalSlots(root *catalog.GrammarNode) (vpn, item string) {
	best := -1
	for _, p := range grammarParams(root) {
		if len(p.path) > 0 {
			continue
		}
		if r := vpnSlotRank(p.node.Name); r >= 0 {
			if best < 0 || r < best {
				vpn, best = p.node.Name, r
			}
			continue
		}
		if p.mandatory && item == "" {
			item = p.node.Name
		}
	}
	return vpn, item
}

// vpnSlotRank orders the parameters that can take the VPN positional value, lower first: vpn-name, then
// vpn-name-pattern (bridge, whose legacy m.Bridge filter goes there today). -1: not a VPN parameter.
func vpnSlotRank(name string) int {
	switch name {
	case "vpn-name":
		return 0
	case "vpn-name-pattern":
		return 1
	}
	return -1
}

// applyWildcards sets the default * on the parameters wildcards.txt names by command, keyword path and name. An entry
// must match a parameter on at least one platform, and every parameter it matches must be mandatory on its path and
// of a text type that accepts *.
func applyWildcards(ov *overrides, requests []*requestSchema) []error {
	var errs []error
	for _, w := range ov.wildcards {
		found := false
		for _, rs := range requests {
			root := rs.commands[w.command]
			if root == nil {
				continue
			}
			for _, p := range grammarParams(root) {
				if p.node.Name != w.param || !slices.Equal(p.path, w.path) {
					continue
				}
				found = true
				if err := checkWildcard(p); err != nil {
					errs = append(errs, fmt.Errorf("%s: %s: %w", w.where(), w.fields[0], err))
					continue
				}
				p.node.Default = wildcardValue
			}
		}
		if found {
			ov.use(w.entry)
		}
	}
	return errs
}

// checkWildcard reports why a parameter cannot default to *.
func checkWildcard(p grammarParam) error {
	if !p.mandatory {
		return fmt.Errorf("the parameter is optional on its path; only a mandatory one defaults to %s, an omitted "+
			"optional one is left out", wildcardValue)
	}
	if err := acceptsValue(p.node.Type, wildcardValue); err != nil {
		return fmt.Errorf("type %s does not accept %s: %w; remove the entry", p.node.Type.Name, wildcardValue, err)
	}
	return nil
}

// acceptsValue checks a value against a text type's length, enumeration and pattern.
func acceptsValue(t *catalog.ValueType, v string) error {
	if t.Base != stringBase {
		return fmt.Errorf("base %s is not text", t.Base)
	}
	n := utf8.RuneCountInString(v)
	if (t.MinLength != nil && n < *t.MinLength) || (t.MaxLength != nil && n > *t.MaxLength) {
		return fmt.Errorf("length %d is outside %s..%s", n, intText(t.MinLength), intText(t.MaxLength))
	}
	if len(t.Enum) > 0 && !slices.Contains(t.Enum, v) {
		return fmt.Errorf("not one of %s", strings.Join(t.Enum, ", "))
	}
	if t.Pattern != "" {
		re, err := regexp.Compile(t.Pattern)
		if err != nil {
			return fmt.Errorf("pattern %q: %w", t.Pattern, err)
		}
		if !re.MatchString(v) {
			return fmt.Errorf("pattern %s does not match", t.XSDPattern)
		}
	}
	return nil
}
