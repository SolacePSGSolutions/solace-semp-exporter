package showcmd

import (
	"fmt"
	"sort"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

const targetSep = ":" // policy.txt target and allow entry separator: <command>:<element>

// AllowList is the exporter-wide allow list that opens gated commands and elements (the config key allow). The zero
// value and nil open nothing.
//
// An entry is a gated command (semp-session), a gated element in every command that has it (subscriptions), or a
// gated element in one command (queue:subscriptions). It opens what the matching policy.txt entry gates: an element
// that is gated only because it is sent with a gated one (queue's oldest goes with messages) opens with that one.
type AllowList struct {
	commands map[string]bool // gated commands
	elements map[string]bool // gated elements, in every command
	scoped   map[string]bool // gated elements, <command>:<element>
}

// NewAllowList builds the allow list from config entries. An entry that names nothing in the catalog, names an open
// or blocked command or element, or names an element that is gated only through another one is an error.
func NewAllowList(cat *catalog.Catalog, entries []string) (*AllowList, error) {
	a := &AllowList{commands: map[string]bool{}, elements: map[string]bool{}, scoped: map[string]bool{}}
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if err := a.add(cat, entry); err != nil {
			err.Param = entry
			err.Reason = fmt.Sprintf("allow entry %q: %s", entry, err.Reason)
			return nil, err
		}
	}
	return a, nil
}

// opens reports whether the list opens the gated policy p of an element of command.
func (a *AllowList) opens(command string, p catalog.Policy) bool {
	if a == nil || p.Class != catalog.Gated {
		return false
	}
	elem := targetElement(p.Target)
	if elem == "" {
		return a.commands[p.Target]
	}
	return a.elements[elem] || a.scoped[command+targetSep+elem]
}

func (a *AllowList) add(cat *catalog.Catalog, entry string) *Error {
	cmdName, elem, scoped := strings.Cut(entry, targetSep)
	switch {
	case entry == "":
		return invalidf("", "", "", "an empty entry; remove it")
	case scoped && (cmdName == "" || elem == "" || strings.Contains(elem, targetSep)):
		return invalidf("", "", "", "want <command>, <element> or <command>:<element>")
	case scoped:
		cmd, ok := cat.Command(cmdName)
		if !ok {
			return invalidf("", "", "", "no show command %q in the catalog", cmdName)
		}
		if gatedTarget(cmd, elem) {
			a.scoped[entry] = true
			return nil
		}
		return elementDiagnosis([]*catalog.Command{cmd}, elem, entry)
	}
	cmd, isCmd := cat.Command(entry)
	gatedElem := false
	for _, c := range cat.Commands {
		gatedElem = gatedElem || gatedTarget(c, entry)
	}
	if isCmd && cmd.Policy.Class == catalog.Gated {
		a.commands[entry] = true
	}
	if gatedElem {
		a.elements[entry] = true
	}
	switch {
	case a.commands[entry] || gatedElem:
		return nil
	case isCmd && cmd.Policy.Class == catalog.Open:
		return invalidf("", "", "", "show %s is open; it needs no allow entry", entry)
	case isCmd:
		return invalidf("", "", "", "show %s is %s: %s; the allow list cannot open it", entry, cmd.Policy.Class,
			cmd.Policy.Reason)
	}
	for _, e := range cat.Excluded {
		if e.Name == entry {
			if e.Policy.Class == catalog.Blocked {
				return invalidf("", "", "", "show %s is blocked: %s; the allow list cannot open it", entry, e.Policy.Reason)
			}
			return invalidf("", "", "", "show %s has no reply schema; the exporter cannot scrape it", entry)
		}
	}
	return elementDiagnosis(cat.Commands, entry, entry)
}

// gatedTarget reports whether a policy.txt entry gates elem in cmd (target *:elem or cmd:elem).
func gatedTarget(cmd *catalog.Command, elem string) bool {
	found := false
	eachNode(cmd, func(n *catalog.GrammarNode) {
		found = found || (n.Policy.Class == catalog.Gated && targetElement(n.Policy.Target) == elem)
	})
	return found
}

// elementDiagnosis explains why elem, named by an allow entry, cannot be opened in cmds.
func elementDiagnosis(cmds []*catalog.Command, elem, entry string) *Error {
	classes := map[catalog.PolicyClass]catalog.Policy{}
	for _, c := range cmds {
		eachNode(c, func(n *catalog.GrammarNode) {
			if n.Name == elem {
				classes[n.Policy.Class] = n.Policy
			}
		})
	}
	if p, ok := classes[catalog.Gated]; ok {
		return invalidf("", "", "", "%s is gated only because it is sent with %s (%s); allow %s instead", elem,
			p.Target, p.Reason, allowSuggestion(p.Target))
	}
	if p, ok := classes[catalog.Blocked]; ok {
		return invalidf("", "", "", "%s is blocked (%s); the allow list cannot open it", elem, p.Reason)
	}
	if _, ok := classes[catalog.Open]; ok {
		return invalidf("", "", "", "%s is open; it needs no allow entry", elem)
	}
	var gated []string
	seen := map[string]bool{}
	for _, c := range cmds {
		if c.Policy.Class == catalog.Gated && len(cmds) > 1 && !seen[c.Name] {
			seen[c.Name] = true
			gated = append(gated, c.Name)
		}
		eachNode(c, func(n *catalog.GrammarNode) {
			if e := targetElement(n.Policy.Target); n.Policy.Class == catalog.Gated && e != "" && !seen[e] {
				seen[e] = true
				gated = append(gated, e)
			}
		})
	}
	sort.Strings(gated)
	return invalidf("", "", "", "%s names no command or element in the catalog", entry).withValid(gated, catalogDocs)
}

// targetElement returns the element of a policy.txt target <command>:<element>, or "" for a whole-command target.
func targetElement(target string) string {
	_, elem, ok := strings.Cut(target, targetSep)
	if !ok {
		return ""
	}
	return elem
}

// allowSuggestion is the allow entry that opens a gated policy.txt target.
func allowSuggestion(target string) string {
	cmd, elem, ok := strings.Cut(target, targetSep)
	if !ok || cmd != "*" {
		return target
	}
	return elem
}

// eachNode calls fn for every keyword and parameter of every grammar of cmd, the command keyword excluded.
func eachNode(cmd *catalog.Command, fn func(*catalog.GrammarNode)) {
	for _, g := range cmd.Grammars {
		walkGrammar(g.Root, func(n *catalog.GrammarNode) {
			if n != g.Root && n.Name != "" {
				fn(n)
			}
		})
	}
}

func walkGrammar(n *catalog.GrammarNode, fn func(*catalog.GrammarNode)) {
	fn(n)
	for _, c := range n.Children {
		walkGrammar(c, fn)
	}
}
