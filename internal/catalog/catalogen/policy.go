package catalogen

import (
	"path"

	"solace_semp_exporter/internal/catalog"
)

// applyPolicy sets the policy of every command and grammar element matched by policy.txt and returns the command
// policies by name. A whole-command target (<command>) matches commands; an element target (*:<element> or
// <command>:<element>) matches keyword and parameter elements below the command keyword. Blocked beats gated; within
// a class the first entry in the file wins.
func applyPolicy(ov *overrides, requests []*requestSchema) map[string]catalog.Policy {
	cmdPolicy := map[string]catalog.Policy{}
	for _, rs := range requests {
		for _, name := range rs.order {
			root := rs.commands[name]
			for _, p := range ov.policy {
				if !globMatch(p.command, name) {
					continue
				}
				if p.element == "" {
					ov.use(p.entry)
					cmdPolicy[name] = stronger(cmdPolicy[name], p)
					continue
				}
				walkGrammar(root, func(n *catalog.GrammarNode) {
					if n != root && n.Name != "" && globMatch(p.element, n.Name) {
						ov.use(p.entry)
						n.Policy = stronger(n.Policy, p)
					}
				})
			}
		}
	}
	return cmdPolicy
}

// stronger returns the policy that results from applying entry p on top of cur.
func stronger(cur catalog.Policy, p policyEntry) catalog.Policy {
	if cur.Class == catalog.Blocked || (cur.Class == catalog.Gated && p.class == catalog.Gated) {
		return cur
	}
	return catalog.Policy{Class: p.class, Reason: p.reason, Target: p.target}
}

func globMatch(glob, name string) bool {
	ok, err := path.Match(glob, name)
	return err == nil && ok
}

func walkGrammar(n *catalog.GrammarNode, fn func(*catalog.GrammarNode)) {
	fn(n)
	for _, c := range n.Children {
		walkGrammar(c, fn)
	}
}
