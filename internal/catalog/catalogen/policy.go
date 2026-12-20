package catalogen

import (
	"path"

	"solace_semp_exporter/internal/catalog"
)

// applyPolicy sets the policy of every command and grammar element matched by policy.txt and returns the command
// policies by name. A whole-command target (<command>) matches commands; an element target (*:<element> or
// <command>:<element>) matches keyword and parameter elements below the command keyword. Blocked beats gated; within
// a class the first entry in the file wins, except that a plain blocked entry beats a paging one. Policies then
// propagate to the elements that need a gated or blocked one (propagatePolicy).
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
			propagatePolicy(root, catalog.Policy{Class: catalog.Open})
		}
	}
	return cmdPolicy
}

// propagatePolicy raises the policy of every keyword and parameter that can only be sent together with a gated or
// blocked element: the descendants of such an element, and every node of a sequence that requires one (minOccurs
// >= 1, directly or through a required nested sequence) together with their descendants. A node keeps a stronger
// policy of its own; compositors carry no policy, they pass it on.
func propagatePolicy(n *catalog.GrammarNode, inherited catalog.Policy) {
	if n.Name != "" {
		n.Policy = atLeast(n.Policy, inherited)
		inherited = n.Policy
	}
	if n.Kind == catalog.Sequence {
		inherited = atLeast(inherited, requiredPolicy(n))
	}
	for _, c := range n.Children {
		propagatePolicy(c, inherited)
	}
}

// requiredPolicy is the strongest policy among the elements a sequence cannot be sent without.
func requiredPolicy(seq *catalog.GrammarNode) catalog.Policy {
	req := catalog.Policy{Class: catalog.Open}
	for _, c := range seq.Children {
		switch {
		case c.Min < 1:
		case c.Name != "":
			req = atLeast(req, c.Policy)
		case c.Kind == catalog.Sequence:
			req = atLeast(req, requiredPolicy(c))
		}
	}
	return req
}

// atLeast returns p when its class is stronger than cur's, else cur.
func atLeast(cur, p catalog.Policy) catalog.Policy {
	if policyRank(p) > policyRank(cur) {
		return p
	}
	return cur
}

// policyRank orders policies: open, gated, paging (blocked, but set or followed by the engine), blocked.
func policyRank(p catalog.Policy) int {
	switch {
	case p.Class == catalog.Blocked && !p.Paging:
		return 3
	case p.Class == catalog.Blocked:
		return 2
	case p.Class == catalog.Gated:
		return 1
	}
	return 0
}

// stronger returns the policy that results from applying entry p on top of cur: the higher rank wins, and within a
// rank the earlier entry.
func stronger(cur catalog.Policy, p policyEntry) catalog.Policy {
	next := catalog.Policy{Class: p.class, Reason: p.reason, Target: p.target, Paging: p.paging}
	if policyRank(next) > policyRank(cur) {
		return next
	}
	return cur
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
