package catalogen

import (
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestOccursText(t *testing.T) {
	tests := []struct {
		min, max int
		want     string
	}{
		{1, 1, ""},
		{0, 1, "?"},
		{0, catalog.Unbounded, "*"},
		{1, catalog.Unbounded, "+"},
		{2, catalog.Unbounded, "{2,}"},
		{2, 3, "{2,3}"},
	}
	for _, tt := range tests {
		if got := occursText(&catalog.GrammarNode{Min: tt.min, Max: tt.max}); got != tt.want {
			t.Errorf("occursText(%d, %d) = %q, want %q", tt.min, tt.max, got, tt.want)
		}
	}
}

func TestConstraints(t *testing.T) {
	one, nine := 1, 9
	long := strings.Repeat("a", maxPatternDocs+5)
	tests := []struct {
		t    catalog.ValueType
		want string
	}{
		{catalog.ValueType{}, "-"},
		{catalog.ValueType{MinLength: &one, MaxLength: &nine}, "length 1..9"},
		{catalog.ValueType{MaxLength: &nine}, "length ..9"},
		{catalog.ValueType{MinInclusive: "0", MaxInclusive: "10"}, "range 0..10"},
		{catalog.ValueType{Enum: []string{"a|b", "c"}}, "one of `a\\|b`, `c`"},
		{catalog.ValueType{Pattern: long}, "pattern `` " + long[:maxPatternDocs] + "... ``"},
		{catalog.ValueType{MinLength: &one, Pattern: "^x$"}, "length 1..; pattern `` ^x$ ``"},
	}
	for _, tt := range tests {
		if got := constraints(&tt.t); got != tt.want {
			t.Errorf("constraints(%+v) = %q, want %q", tt.t, got, tt.want)
		}
	}
}

func TestKeywordSummary(t *testing.T) {
	root := &catalog.GrammarNode{Kind: catalog.Keyword, Name: "cmd"}
	cmd := &catalog.Command{Grammars: []*catalog.Grammar{{Root: root}}}
	if got := keywordSummary(cmd); got != "-" {
		t.Errorf("no keywords: %q", got)
	}
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "a"} {
		root.Children = append(root.Children, &catalog.GrammarNode{Kind: catalog.Keyword, Name: k})
	}
	root.Children = append(root.Children, &catalog.GrammarNode{Kind: catalog.Param, Name: "p"})
	if got := keywordSummary(cmd); got != "`a`, `b`, `c`, `d`, `e`, `f`, `g`, `h` (+2 more)" {
		t.Errorf("many keywords: %q", got)
	}
}

func TestPolicyAndPlatformText(t *testing.T) {
	tests := []struct {
		p    catalog.Policy
		want string
	}{
		{catalog.Policy{}, "open"},
		{catalog.Policy{Class: catalog.Open}, "open"},
		{catalog.Policy{Class: catalog.Gated, Target: "*:users", Reason: "a|b"}, "gated (`*:users`: a\\|b)"},
	}
	for _, tt := range tests {
		if got := policyText(tt.p); got != tt.want {
			t.Errorf("policyText(%+v) = %q, want %q", tt.p, got, tt.want)
		}
	}
	if platformText(catalog.Both) != "software and appliance" || platformText(catalog.Appliance) != "appliance" {
		t.Error("platformText")
	}
}

func TestRenderCommandWithoutMetrics(t *testing.T) {
	cat, err := catalog.Parse([]byte(`{"format":1,"schemas":[],"types":[],"excluded":[],"commands":[
{"name":"x","platform":"software","policy":{"class":"gated","reason":"why","target":"x"},
 "grammars":[{"platform":"software","nodes":[{"d":0,"kind":"keyword","name":"x"},{"d":1,"kind":"keyword","name":"k","min":2,"max":5,"policy":{"class":"blocked","reason":"r","target":"*:k"}}]}],
 "replies":[{"platform":"software","nodes":[{"d":0,"name":"x","leaf":"string"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	doc := renderCommand(cat.Commands[0])
	for _, s := range []string{"- Policy: gated (`x`: why)", "  k{2,5}  [blocked]\n", "| `k` | blocked (`*:k`: r) |", "## Metrics (software)\n\nNone.\n"} {
		if !strings.Contains(doc, s) {
			t.Errorf("doc does not contain %q:\n%s", s, doc)
		}
	}
}
