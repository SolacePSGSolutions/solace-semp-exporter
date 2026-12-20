package showcmd

import (
	"encoding/xml"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// TestInjection sends values that try to break out of their element: each is escaped or refused, and a refused one
// builds nothing.
func TestInjection(t *testing.T) {
	e := testEngine(t)
	escaped := []struct {
		value, want string
	}{
		{`a<b>&"'`, `<name>a&lt;b&gt;&amp;&#34;&#39;</name>`},
		{`</name><x>`, `<name>&lt;/name&gt;&lt;x&gt;</name>`},
		{`]]>`, `<name>]]&gt;</name>`},
		{`&amp;`, `<name>&amp;amp;</name>`},
	}
	for _, tt := range escaped {
		v := &Value{Command: "queue", Keywords: []string{"detail"}, Named: []Named{{"name", tt.value}}}
		req, err := e.Resolve(v, catalog.Software)
		if err != nil {
			t.Errorf("%q: %v", tt.value, err)
			continue
		}
		rpc, err := req.RPC(testPageSize)
		if err != nil || !strings.Contains(string(rpc), tt.want) {
			t.Errorf("%q: rpc %s, %v; want it to contain %s", tt.value, rpc, err, tt.want)
		}
		if err := xml.Unmarshal(rpc, new(struct{})); err != nil {
			t.Errorf("%q: the RPC is not well-formed XML: %v", tt.value, err)
		}
	}
	refused := []string{
		"queue(name=a\x00b)", "queue(name=a\rb)", "queue(name=a\x1b[0m)", "queue(name=\uFFFF)",
		"queue><x", "queue:detail(</name>=x)", "queue:detail<x/>",
	}
	for _, show := range refused {
		req, err := e.ResolveString(show, catalog.Software)
		if req != nil || err == nil {
			t.Errorf("%q: request %v, error %v; want it refused", show, req, err)
		}
	}
}

func TestRPCPageSize(t *testing.T) {
	e := testEngine(t)
	req, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{0, -1, 1001} {
		if rpc, err := req.RPC(size); rpc != nil || err == nil || !strings.Contains(err.Error(), "does not fit num-elements") {
			t.Errorf("page size %d: %s, %v", size, rpc, err)
		}
	}
	rpc, err := req.RPC(1000)
	if err != nil || !strings.Contains(string(rpc), "<num-elements>1000</num-elements>") {
		t.Errorf("page size 1000: %s, %v", rpc, err)
	}
	// Paging inside a nested keyword is checked as well.
	nested, err := e.ResolveString("nest:client", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	if rpc, err := nested.RPC(0); rpc != nil || err == nil {
		t.Errorf("nested paging with page size 0: %s, %v", rpc, err)
	}
	// A request without paging ignores the page size.
	v, _ := e.ResolveString("version", catalog.Software)
	if rpc, err := v.RPC(0); err != nil || string(rpc) != "<rpc><show><version/></show></rpc>" {
		t.Errorf("version: %s, %v", rpc, err)
	}
}

func TestTokenWriter(t *testing.T) {
	tests := []struct {
		name   string
		tokens []xml.Token
		want   string
		err    string
	}{
		{"elements, text and attributes",
			[]xml.Token{xml.StartElement{Name: xml.Name{Local: "rpc"}, Attr: []xml.Attr{{Name: xml.Name{Local: "v"}, Value: `a"<`}}},
				xml.StartElement{Name: xml.Name{Local: "a"}}, xml.EndElement{Name: xml.Name{Local: "a"}},
				xml.StartElement{Name: xml.Name{Local: "b"}}, xml.CharData("x&y"), xml.CharData(""), xml.EndElement{Name: xml.Name{Local: "b"}},
				xml.EndElement{Name: xml.Name{Local: "rpc"}}},
			`<rpc v="a&#34;&lt;"><a/><b>x&amp;y</b></rpc>`, ""},
		{"bad element name", []xml.Token{xml.StartElement{Name: xml.Name{Local: "a b"}}}, "", `element name "a b"`},
		{"element name starting with a digit", []xml.Token{xml.StartElement{Name: xml.Name{Local: "1a"}}}, "", "not a plain XML name"},
		{"namespaced element", []xml.Token{xml.StartElement{Name: xml.Name{Space: "x", Local: "a"}}}, "", "not a plain XML name"},
		{"bad attribute name", []xml.Token{xml.StartElement{Name: xml.Name{Local: "a"}, Attr: []xml.Attr{{Name: xml.Name{Local: "x=y"}}}}},
			"", `attribute name "x=y"`},
		{"wrong end", []xml.Token{xml.StartElement{Name: xml.Name{Local: "a"}}, xml.EndElement{Name: xml.Name{Local: "b"}}},
			"", `end element "b" does not close`},
		{"end without start", []xml.Token{xml.EndElement{Name: xml.Name{Local: "b"}}}, "", "does not close"},
		{"text outside", []xml.Token{xml.CharData("x")}, "", "text outside an element"},
		{"comment", []xml.Token{xml.Comment("x")}, "", "unsupported XML token xml.Comment"},
		{"unclosed", []xml.Token{xml.StartElement{Name: xml.Name{Local: "a"}}}, "", `element "a" is not closed`},
		{"first error sticks", []xml.Token{xml.CharData("x"), xml.StartElement{Name: xml.Name{Local: "a"}}}, "", "text outside"},
	}
	for _, tt := range tests {
		w := &tokenWriter{}
		for _, tok := range tt.tokens {
			w.token(tok)
		}
		got, err := w.result()
		if tt.err != "" {
			if err == nil || !strings.Contains(err.Error(), tt.err) || got != nil {
				t.Errorf("%s: %s, %v; want error %q", tt.name, got, err, tt.err)
			}
			continue
		}
		if err != nil || string(got) != tt.want {
			t.Errorf("%s: %s, %v; want %s", tt.name, got, err, tt.want)
		}
	}
}

func TestCanonicalEquality(t *testing.T) {
	e := testEngine(t)
	groups := [][]string{
		{"queue:stats", "queue:stats(name=*)"},
		{"queue:stats(v|q)", "queue:stats(vpn-name=v|name=q)", "queue:stats(name=q|vpn-name=v)"},
		{"client:stats(name=c|client-username=u)", "client:client-username:stats(username=u|name=c)",
			"client:stats(name=c|username=u)"},
		{"typed(needs=x)", "typed:needs(required=x)", "typed(required=x)"},
		{"rest:stats", "rest:stats(consumer=*)", "rest:stats(consumer-name=*)"},
	}
	for _, g := range groups {
		var first, firstRPC string
		for i, show := range g {
			canon, rpc, err := resolveRPC(t, e, show, catalog.Software)
			if err != nil {
				t.Fatalf("%s: %v", show, err)
			}
			if i == 0 {
				first, firstRPC = canon, rpc
				continue
			}
			if canon != first || rpc != firstRPC {
				t.Errorf("%s: canonical %q / %s; want %q / %s as for %s", show, canon, rpc, first, firstRPC, g[0])
			}
		}
	}
	// Different RPCs give different canonical forms: an explicit vpn-name=* is sent, an omitted one is not.
	a, _, _ := resolveRPC(t, e, "queue:stats(*|*)", catalog.Software)
	b, _, _ := resolveRPC(t, e, "queue:stats", catalog.Software)
	if a == b {
		t.Errorf("queue:stats(*|*) and queue:stats share the canonical form %q", a)
	}
}
