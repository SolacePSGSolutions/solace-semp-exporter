package catalogen

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// grammar builders for the slot tests.
func gKeyword(name string, min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Keyword, Name: name, Min: min, Max: 1, Children: kids}
}

func gParam(name string, min int) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Param, Name: name, Min: min, Max: 1,
		Type: &catalog.ValueType{Name: "t", Base: stringBase}}
}

func gSeq(min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Sequence, Min: min, Max: 1, Children: kids}
}

func gChoice(min int, kids ...*catalog.GrammarNode) *catalog.GrammarNode {
	return &catalog.GrammarNode{Kind: catalog.Choice, Min: min, Max: 1, Children: kids}
}

func TestPositionalSlots(t *testing.T) {
	tests := []struct {
		name      string
		root      *catalog.GrammarNode
		vpn, item string
	}{
		{"no parameters", gKeyword("version", 1), "", ""},
		{"item then vpn-name", gKeyword("queue", 1, gSeq(1, gSeq(1, gParam("name", 1), gSeq(0, gParam("vpn-name", 1))))),
			"vpn-name", "name"},
		{"vpn-name is mandatory and the only slot", gKeyword("message-vpn", 1, gSeq(1, gParam("vpn-name", 1),
			gChoice(1, gSeq(1, gKeyword("rest", 1), gParam("rdp-name", 1))))), "vpn-name", ""},
		{"an optional parameter is no item", gKeyword("interface", 1, gSeq(1, gParam("phy-interface", 0))), "", ""},
		{"a parameter in a choice is no item", gKeyword("ca", 1, gChoice(1, gParam("ca-name", 1), gKeyword("stats", 1))),
			"", ""},
		{"a vpn-name introduced by a keyword is no slot", gKeyword("config-sync", 1,
			gSeq(0, gKeyword("database", 1), gSeq(1, gKeyword("message-vpn", 1), gParam("vpn-name", 1)))), "", ""},
		{"a sequence requiring a keyword through a nested sequence", gKeyword("c", 1,
			gSeq(1, gSeq(1, gKeyword("k", 1)), gParam("p", 1)), gParam("q", 1)), "", "q"},
		{"vpn-name-pattern takes the VPN slot; an optional keyword does not hide a parameter", gKeyword("c", 1,
			gSeq(1, gParam("bridge-name-pattern", 1), gKeyword("detail", 0), gParam("vpn-name-pattern", 0))),
			"vpn-name-pattern", "bridge-name-pattern"},
		{"vpn-name wins over vpn-name-pattern", gKeyword("c", 1,
			gSeq(1, gParam("vpn-name-pattern", 0), gParam("vpn-name", 0), gParam("name", 1))),
			"vpn-name", "name"},
		{"the first mandatory parameter wins", gKeyword("c", 1, gSeq(1, gParam("a", 0), gParam("b", 1), gParam("c", 1))),
			"", "b"},
		{"the first vpn-name wins", gKeyword("c", 1, gSeq(1, gParam("vpn-name", 0), gChoice(0, gParam("vpn-name", 1)))),
			"vpn-name", ""},
	}
	for _, tt := range tests {
		vpn, item := positionalSlots(tt.root)
		if vpn != tt.vpn || item != tt.item {
			t.Errorf("%s: slots %q, %q; want %q, %q", tt.name, vpn, item, tt.vpn, tt.item)
		}
	}
}

func TestGrammarParams(t *testing.T) {
	root := gKeyword("c", 1, gSeq(1,
		gParam("name", 1),
		gSeq(0, gKeyword("client-username", 1), gParam("username", 1)),
		gChoice(0, gSeq(1, gKeyword("rest", 1), gChoice(0,
			gSeq(1, gKeyword("rdp", 1), gParam("rdp-name", 1), gKeyword("no-wildcard", 0)),
			gSeq(1, gKeyword("rc", 1), gParam("rc-name", 1), gSeq(0, gKeyword("rdp", 1), gParam("rdp-name", 1)))))),
		gKeyword("stats", 0, gSeq(1, gParam("inner", 1))),
		gSeq(0, gSeq(1, gKeyword("k", 1)), gParam("p", 1)),
		gSeq(0, gKeyword("a", 1), gChoice(1, gParam("x", 1), gKeyword("y", 1))),
		gSeq(0, gKeyword("b", 1), gSeq(0, gParam("z", 1))),
		gSeq(0, gParam("vpn-name", 1)),
	))
	want := []string{"name [] true", "username [client-username] true", "rdp-name [rest rdp] true",
		"rc-name [rest rc] true", "rdp-name [rest rc rdp] true", "inner [stats] true", "p [k] true", "x [a] false",
		"z [b] false", "vpn-name [] false"}
	var got []string
	for _, p := range grammarParams(root) {
		got = append(got, fmt.Sprintf("%s %v %v", p.node.Name, p.path, p.mandatory))
	}
	if !slices.Equal(got, want) {
		t.Errorf("grammarParams:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAcceptsValue(t *testing.T) {
	zero, one, two := 0, 1, 2
	tests := []struct {
		name string
		typ  catalog.ValueType
		err  string
	}{
		{"plain text", catalog.ValueType{Base: stringBase}, ""},
		{"numeric", catalog.ValueType{Base: "xs:unsignedInt"}, "base xs:unsignedInt is not text"},
		{"too short", catalog.ValueType{Base: stringBase, MinLength: &two}, "length 1 is outside 2.."},
		{"exact length", catalog.ValueType{Base: stringBase, MaxLength: &one, MinLength: &one}, ""},
		{"too long", catalog.ValueType{Base: stringBase, MaxLength: &zero}, "length 1 is outside ..0"},
		{"enumeration", catalog.ValueType{Base: stringBase, Enum: []string{"a", "b"}}, "not one of a, b"},
		{"enumeration with *", catalog.ValueType{Base: stringBase, Enum: []string{"*"}}, ""},
		{"pattern", catalog.ValueType{Base: stringBase, Pattern: "^(?:[a-z]+)$", XSDPattern: "[a-z]+"}, "pattern [a-z]+ does not match"},
		{"pattern with *", catalog.ValueType{Base: stringBase, Pattern: `^(?:[a-z*]+)$`}, ""},
		{"bad pattern", catalog.ValueType{Base: stringBase, Pattern: "("}, `pattern "("`},
	}
	for _, tt := range tests {
		err := acceptsValue(&tt.typ, wildcardValue)
		if tt.err == "" {
			if err != nil {
				t.Errorf("%s: %v", tt.name, err)
			}
			continue
		}
		wantError(t, err, tt.err)
	}
}

func TestBuildSlotsAndWildcards(t *testing.T) {
	cat := buildFixture(t, nil)
	client, _ := cat.Command("client")
	for _, g := range client.Grammars {
		if g.VPNSlot != "vpn-name" || g.ItemSlot != "name" {
			t.Errorf("client %s slots %q, %q", g.Platform, g.VPNSlot, g.ItemSlot)
		}
		if d := g.Root.Children[0].Children[0].Default; d != wildcardValue {
			t.Errorf("client %s name default %q, want *", g.Platform, d)
		}
	}
	queue, _ := cat.Command("queue")
	for _, g := range queue.Grammars {
		if g.VPNSlot != "" || g.ItemSlot != "name" || g.Root.Children[0].Children[0].Default != "" {
			t.Errorf("queue %s slots %q, %q, default %q", g.Platform, g.VPNSlot, g.ItemSlot, g.Root.Children[0].Children[0].Default)
		}
	}
	version, _ := cat.Command("version")
	if g := version.Grammars[0]; g.Platform != catalog.Both || g.VPNSlot != "" || g.ItemSlot != "" {
		t.Errorf("version grammar %+v", g)
	}
}

func TestBuildWildcardFailures(t *testing.T) {
	tests := []struct {
		name, content string
		want          []string
	}{
		{"optional parameter", "client:vpn-name\n",
			[]string{"wildcards.txt:1: client:vpn-name: the parameter is optional on its path"}},
		{"type without *", "debug:mode\n",
			[]string{"wildcards.txt:1: debug:mode: type mode_param does not accept *: not one of fast, slow"}},
		{"no such parameter", "client:name\nclient:nosuch\n",
			[]string{`wildcards.txt:2: "client:nosuch" matches no schema path`}},
		{"a keyword's parameter needs its path", "client:num-elements\n",
			[]string{`wildcards.txt:1: "client:num-elements" matches no schema path`}},
		{"a parameter on a path whose type is not text", "client:count:num-elements\n",
			[]string{"wildcards.txt:1: client:count:num-elements: type count_param does not accept *: base xs:unsignedInt is not text"}},
		{"two fields", "client name\n", []string{`overrides: wildcards.txt:1: want "<command>[:<keyword>...]:<parameter>", got 2 field(s)`}},
		{"no colon", "client\n", []string{`want "<command>[:<keyword>...]:<parameter>", got "client"`}},
		{"empty keyword", "client::name\n", []string{`with plain element names, got "client::name"`}},
		{"glob", "client:n*\n", []string{`with plain element names, got "client:n*"`}},
		{"wrong keyword path", "client:stats:name\n", []string{`wildcards.txt:1: "client:stats:name" matches no schema path`}},
		{"command on one platform only", "hardware:nosuch\n", []string{`"hardware:nosuch" matches no schema path`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Generate(fixture(t, map[string]string{"overrides/wildcards.txt": tt.content}))
			wantError(t, err, tt.want...)
		})
	}
}
