package catalogen

import (
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestPropagatePolicy(t *testing.T) {
	open := catalog.Policy{Class: catalog.Open}
	blocked := catalog.Policy{Class: catalog.Blocked, Reason: "cursor", Target: "*:following"}
	gated := catalog.Policy{Class: catalog.Gated, Reason: "per item", Target: "c:items"}
	kw := func(name string, min int, p catalog.Policy, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
		return &catalog.GrammarNode{Kind: catalog.Keyword, Name: name, Min: min, Max: 1, Policy: p, Children: kids}
	}
	seq := func(min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
		return &catalog.GrammarNode{Kind: catalog.Sequence, Min: min, Max: 1, Children: kids}
	}
	param := kw("index", 1, open)
	param.Kind = catalog.Param
	optional := kw("optional-following", 0, blocked)
	nested := kw("after-nested", 1, open)
	sibling := kw("sibling", 0, open)
	below := kw("below", 1, open)
	strong := kw("strong", 1, blocked)
	free := kw("free", 1, open)
	cursor := catalog.Policy{Class: catalog.Blocked, Reason: "cursor", Target: "*:fc-*", Paging: true}
	cursorKids := kw("fc-name", 1, open)
	mutating := kw("clear", 0, blocked)
	root := kw("c", 1, open,
		seq(1, kw("following", 1, blocked), param),            // a required blocked keyword blocks its sequence
		seq(1, optional, kw("unaffected", 1, open)),           // an optional one does not
		seq(1, seq(1, kw("following2", 1, blocked)), nested),  // nor does a required nested sequence hide it
		seq(1, kw("items", 1, gated, below, strong), sibling), // gated: descendants and siblings at least gated
		&catalog.GrammarNode{Kind: catalog.Choice, Min: 1, Max: 1, // a choice passes nothing on
			Children: []*catalog.GrammarNode{kw("blocked-alt", 1, blocked), free}},
		seq(0, kw("following-c", 1, cursor), cursorKids, mutating)) // paging passes on, plain blocked beats it
	propagatePolicy(root, open)

	tests := []struct {
		n    *catalog.GrammarNode
		want catalog.Policy
	}{
		{root, open},
		{param, blocked},
		{optional, blocked},
		{root.Children[1].Children[1], open},
		{nested, blocked},
		{below, gated},
		{strong, blocked},
		{sibling, gated},
		{free, open},
		{cursorKids, cursor},
		{mutating, blocked},
	}
	for _, tt := range tests {
		if tt.n.Policy != tt.want {
			t.Errorf("%s: policy %+v, want %+v", tt.n.Name, tt.n.Policy, tt.want)
		}
	}
	if root.Children[0].Policy.Class != "" {
		t.Errorf("a sequence carries no policy, got %+v", root.Children[0].Policy)
	}
}
