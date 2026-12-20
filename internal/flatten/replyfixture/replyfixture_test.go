package replyfixture

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"solace_semp_exporter/internal/catalog"
)

const (
	syntheticDir = "../testdata/synthetic"
	schemaDir    = "../../../sempv1"
	regenerate   = "go generate ./internal/flatten/..."
)

func loadCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

func generateAll(t *testing.T) map[string][]byte {
	t.Helper()
	files, err := Generate(loadCatalog(t))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// fileName is the name Generate gives the reply of cmd on platform p.
func fileName(cmd *catalog.Command, r *catalog.Reply) string {
	if r.Platform == catalog.Both {
		return cmd.Name + ".xml"
	}
	return cmd.Name + "." + string(r.Platform) + ".xml"
}

func walk(n *catalog.ReplyNode, f func(*catalog.ReplyNode)) {
	f(n)
	for _, c := range n.Children {
		walk(c, f)
	}
}

// element is one element of a parsed reply with its path below show.
type element struct {
	path string
	text string
}

// parseReply decodes a reply file and returns its elements below show in document order; it fails on malformed XML.
func parseReply(t *testing.T, name string, data []byte) []element {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []string
	var out []element
	var text strings.Builder
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("%s: not well-formed XML: %v", name, err)
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			stack = append(stack, tk.Name.Local)
			text.Reset()
		case xml.CharData:
			text.Write(tk)
		case xml.EndElement:
			// stack is rpc-reply/rpc/show/<path...> or rpc-reply/execute-result
			if len(stack) > 3 && stack[1] == "rpc" && stack[2] == "show" {
				out = append(out, element{path: strings.Join(stack[3:], "/"), text: text.String()})
			}
			stack = stack[:len(stack)-1]
			text.Reset()
		}
	}
	return out
}

func TestReplyFixturesAreUpToDate(t *testing.T) {
	t.Parallel()
	want := generateAll(t)
	onDisk, err := filepath.Glob(filepath.Join(syntheticDir, "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(onDisk) != len(want) {
		t.Errorf("%s holds %d replies, but %d are generated; run %s", syntheticDir, len(onDisk), len(want), regenerate)
	}
	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(syntheticDir, name))
		if err != nil || !bytes.Equal(got, content) {
			t.Errorf("%s/%s is missing or outdated; run %s", syntheticDir, name, regenerate)
		}
	}
}

func TestEveryMetricIsCovered(t *testing.T) {
	t.Parallel()
	cat := loadCatalog(t)
	files := generateAll(t)
	for _, cmd := range cat.Commands {
		for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
			r := cmd.Reply(p)
			if r == nil {
				continue
			}
			name := fileName(cmd, r)
			data, ok := files[name]
			if !ok {
				t.Errorf("%s (%s): no file generated", cmd.Name, p)
				continue
			}
			paths := map[string]bool{}
			for _, e := range parseReply(t, name, data) {
				paths[e.path] = true
			}
			for _, m := range r.Metrics() {
				if !paths[m.Path] {
					t.Errorf("%s (%s): metric path %s does not occur", name, p, m.Path)
				}
			}
		}
	}
}

func TestEveryReplyElementOccurs(t *testing.T) {
	t.Parallel()
	cat := loadCatalog(t)
	files := generateAll(t)
	for _, cmd := range cat.Commands {
		for _, r := range cmd.Replies {
			name := fileName(cmd, r)
			paths := map[string]bool{}
			for _, e := range parseReply(t, name, files[name]) {
				paths[e.path] = true
			}
			walk(r.Root, func(n *catalog.ReplyNode) {
				if !paths[n.Path()] {
					t.Errorf("%s: element %s does not occur", name, n.Path())
				}
			})
		}
	}
}

func TestEveryValueFitsItsType(t *testing.T) {
	t.Parallel()
	cat := loadCatalog(t)
	files := generateAll(t)
	types := loadSchemaTypes(t)
	for _, cmd := range cat.Commands {
		for _, r := range cmd.Replies {
			name := fileName(cmd, r)
			nodes := map[string][]*catalog.ReplyNode{}
			walk(r.Root, func(n *catalog.ReplyNode) { nodes[n.Path()] = append(nodes[n.Path()], n) })
			for _, e := range parseReply(t, name, files[name]) {
				cands := nodes[e.path]
				if len(cands) == 0 {
					// a child of an uptime leaf
					parent := e.path[:strings.LastIndex(e.path, "/")]
					if len(nodes[parent]) == 0 || nodes[parent][0].Leaf != catalog.Uptime {
						t.Errorf("%s: element %s is not in the reply tree", name, e.path)
						continue
					}
					if _, err := strconv.ParseUint(e.text, 10, 32); err != nil {
						t.Errorf("%s: uptime part %s = %q is not an unsigned integer", name, e.path, e.text)
					}
					continue
				}
				if !slices.ContainsFunc(cands, func(n *catalog.ReplyNode) bool { return fits(types, n, e.text) }) {
					t.Errorf("%s: %s = %q does not fit %s %s", name, e.path, e.text, cands[0].Leaf, cands[0].XSDType)
				}
			}
		}
	}
}

// fits reports whether text is a valid value of the leaf n. It does not use the generator's tables (numberSpecFor,
// booleanForms, enumValues): the ranges of the built-in numeric types come from strconv and math/big, the named types
// from the schemas, the states from the catalog. One check cannot be independent: a boolean declared as an inline
// yes/no enumeration on xs:string, which the catalog does not record; it is checked against the schema's yes-no-type.
func fits(types map[string]schemaType, n *catalog.ReplyNode, text string) bool {
	if n.Leaf == "" || n.Leaf == catalog.Uptime {
		return true // a container; an uptime's value is its children
	}
	if m := n.Metric; m != nil && len(m.States) > 0 {
		return slices.ContainsFunc(m.States, func(s catalog.State) bool { return s.Text == text })
	}
	switch n.Leaf {
	case catalog.Number:
		return fitsNumber(types, n.XSDType, text)
	case catalog.Boolean:
		switch n.XSDType {
		case "xs:boolean":
			return slices.Contains([]string{"true", "false", "1", "0"}, text) // the XSD 1.0 lexical space
		case "xs:string":
			return slices.Contains(types["yes-no-type"].enums, text)
		}
		return slices.Contains(types[n.XSDType].enums, text)
	case catalog.Text:
		if st := types[n.XSDType]; len(st.enums) > 0 {
			return slices.Contains(st.enums, text)
		}
		switch n.XSDType {
		case "xs:dateTime":
			_, err := time.Parse(time.RFC3339, text)
			return err == nil
		case "xs:time":
			_, err := time.Parse("15:04:05", text)
			return err == nil
		}
		return text != ""
	}
	return false
}

// fitsNumber reports whether text is a value of a numeric type: a built-in XSD type, or a named restriction of one
// with its bounds.
func fitsNumber(types map[string]schemaType, xsd, text string) bool {
	if st, ok := types[xsd]; ok {
		return st.base != xsd && fitsNumber(types, st.base, text) && inBounds(text, st.min, st.max)
	}
	parseInt := func(bits int) bool {
		_, err := strconv.ParseInt(text, 10, bits)
		return err == nil
	}
	parseUint := func(bits int) bool {
		_, err := strconv.ParseUint(text, 10, bits)
		return err == nil
	}
	switch xsd {
	case "xs:byte":
		return parseInt(8)
	case "xs:short":
		return parseInt(16)
	case "xs:int":
		return parseInt(32)
	case "xs:long":
		return parseInt(64)
	case "xs:unsignedByte":
		return parseUint(8)
	case "xs:unsignedShort":
		return parseUint(16)
	case "xs:unsignedInt":
		return parseUint(32)
	case "xs:unsignedLong":
		return parseUint(64)
	case "xs:integer", "xs:nonNegativeInteger", "xs:positiveInteger":
		v, ok := new(big.Int).SetString(text, 10)
		switch {
		case !ok:
			return false
		case xsd == "xs:nonNegativeInteger":
			return v.Sign() >= 0
		case xsd == "xs:positiveInteger":
			return v.Sign() > 0
		}
		return true
	case "xs:double", "xs:float", "xs:decimal":
		_, err := strconv.ParseFloat(text, 64)
		return err == nil
	}
	return false
}

// inBounds reports whether the number text lies within the inclusive bounds min and max; an empty bound is open.
func inBounds(text, minimum, maximum string) bool {
	v, ok := new(big.Rat).SetString(text)
	if !ok {
		return false
	}
	for _, b := range []struct {
		bound string
		sign  int
	}{{minimum, -1}, {maximum, 1}} {
		if b.bound == "" {
			continue
		}
		lim, ok := new(big.Rat).SetString(b.bound)
		if !ok || v.Cmp(lim) == b.sign {
			return false
		}
	}
	return true
}

func TestFitsNumber(t *testing.T) {
	t.Parallel()
	types := map[string]schemaType{"qos": {base: "xs:integer", min: "0", max: "2"}, "loop": {base: "loop"},
		"bad": {base: "xs:int", min: "x"}}
	tests := []struct {
		xsd, text string
		want      bool
	}{
		{"xs:byte", "127", true}, {"xs:byte", "128", false}, {"xs:unsignedByte", "-1", false},
		{"xs:short", "-32768", true}, {"xs:unsignedShort", "65536", false}, {"xs:int", "2147483648", false},
		{"xs:unsignedInt", "4294967295", true}, {"xs:long", "9223372036854775808", false},
		{"xs:unsignedLong", "18446744073709551615", true}, {"xs:integer", "99999999999999999999999", true},
		{"xs:integer", "1.5", false}, {"xs:nonNegativeInteger", "-1", false}, {"xs:nonNegativeInteger", "0", true},
		{"xs:positiveInteger", "0", false}, {"xs:positiveInteger", "1", true}, {"xs:double", "1.5", true},
		{"xs:decimal", "x", false}, {"xs:string", "1", false},
		{"qos", "2", true}, {"qos", "3", false}, {"qos", "-1", false}, {"qos", "1.5", false},
		{"loop", "1", false}, {"bad", "1", false},
	}
	for _, tc := range tests {
		if got := fitsNumber(types, tc.xsd, tc.text); got != tc.want {
			t.Errorf("fitsNumber(%s, %q) = %v, want %v", tc.xsd, tc.text, got, tc.want)
		}
	}
}

func TestNumbersAreUniqueWhereTheRangeAllows(t *testing.T) {
	t.Parallel()
	cat := loadCatalog(t)
	files := generateAll(t)
	for _, cmd := range cat.Commands {
		for _, r := range cmd.Replies {
			name := fileName(cmd, r)
			nodes := map[string]*catalog.ReplyNode{}
			walk(r.Root, func(n *catalog.ReplyNode) { nodes[n.Path()] = n })
			seen := map[string]string{}
			for _, e := range parseReply(t, name, files[name]) {
				n := nodes[e.path]
				if n == nil || n.Leaf != catalog.Number {
					continue
				}
				spec, _ := numberSpecFor(n.XSDType)
				if spec.max-spec.min < 1000 {
					continue // a small range wraps around by design
				}
				if prev, dup := seen[e.text]; dup {
					t.Errorf("%s: value %s of %s repeats %s", name, e.text, e.path, prev)
				}
				seen[e.text] = e.path
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	t.Parallel()
	cat := loadCatalog(t)
	a, err := Generate(cat)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Generate(cat)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatalf("two runs differ in file count: %d vs %d", len(a), len(b))
	}
	for name, content := range a {
		if !bytes.Equal(content, b[name]) {
			t.Errorf("%s differs between two runs", name)
		}
	}
}

func TestEveryLeafTypeIsKnown(t *testing.T) {
	t.Parallel()
	cat := loadCatalog(t)
	for _, cmd := range cat.Commands {
		for _, r := range cmd.Replies {
			walk(r.Root, func(n *catalog.ReplyNode) {
				switch n.Leaf {
				case catalog.Number:
					if _, ok := numberSpecFor(n.XSDType); !ok {
						t.Errorf("%s: numeric type %s has no numberSpec", n.Path(), n.XSDType)
					}
				case catalog.Text:
					named := !strings.HasPrefix(n.XSDType, "xs:") && n.XSDType != "union"
					if named && enumValues(n.XSDType) == nil {
						t.Errorf("%s: named type %s has no enumeration in facets.go", n.Path(), n.XSDType)
					}
				}
			})
		}
	}
}

// TestEnumTablesMatchSchemas keeps enumValues equal to the named string enumerations of both reply schemas.
func TestEnumTablesMatchSchemas(t *testing.T) {
	t.Parallel()
	for _, file := range schemaFiles {
		types := schemaTypes(t, file)
		found := 0
		for name, st := range types {
			if len(st.enums) == 0 {
				continue
			}
			found++
			if got := enumValues(name); !slices.Equal(got, st.enums) {
				t.Errorf("%s: enumValues(%q) = %v, schema has %v", file, name, got, st.enums)
			}
		}
		if found == 0 {
			t.Fatalf("%s: no named enumeration found", file)
		}
	}
}

// schemaFiles are the reply schemas of both platforms.
var schemaFiles = []string{"semp-rpc-reply-soltr.xsd", "semp-rpc-reply-soltr_appl.xsd"}

// schemaType is a named simpleType of a reply schema: the type it restricts, its non-empty enumeration values and
// its inclusive bounds ("" when it has none).
type schemaType struct {
	base     string
	enums    []string
	min, max string
}

// loadSchemaTypes returns the named simple types of both reply schemas; a name both declare must mean the same.
func loadSchemaTypes(t *testing.T) map[string]schemaType {
	t.Helper()
	out := map[string]schemaType{}
	for _, file := range schemaFiles {
		for name, st := range schemaTypes(t, file) {
			if prev, ok := out[name]; ok && (prev.base != st.base || !slices.Equal(prev.enums, st.enums) ||
				prev.min != st.min || prev.max != st.max) {
				t.Fatalf("%s: simple type %s differs from the other schema: %+v vs %+v", file, name, st, prev)
			}
			out[name] = st
		}
	}
	return out
}

// schemaTypes returns every named simpleType of a schema file in sempv1/.
func schemaTypes(t *testing.T, file string) map[string]schemaType {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(schemaDir, file))
	if err != nil {
		t.Fatal(err)
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	out := map[string]schemaType{}
	cur := ""
	attr := func(tk xml.StartElement, name string) string {
		for _, a := range tk.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		switch tk := tok.(type) {
		case xml.StartElement:
			if tk.Name.Local == "simpleType" {
				cur = attr(tk, "name")
				continue
			}
			if cur == "" {
				continue
			}
			st := out[cur]
			switch v := attr(tk, "value"); tk.Name.Local {
			case "restriction":
				st.base = attr(tk, "base")
			case "enumeration":
				if v != "" {
					st.enums = append(st.enums, v)
				}
			case "minInclusive":
				st.min = v
			case "maxInclusive":
				st.max = v
			}
			out[cur] = st
		case xml.EndElement:
			if tk.Name.Local == "simpleType" {
				cur = ""
			}
		}
	}
}

func leaf(name string, kind catalog.LeafKind, xsd string) *catalog.ReplyNode {
	return &catalog.ReplyNode{Name: name, Leaf: kind, XSDType: xsd}
}

// tree builds a command root named "cmd" and sets the Parent links the way the catalog does.
func tree(children ...*catalog.ReplyNode) *catalog.ReplyNode {
	root := &catalog.ReplyNode{Name: "cmd", Children: children}
	var link func(p *catalog.ReplyNode)
	link = func(p *catalog.ReplyNode) {
		for _, c := range p.Children {
			c.Parent = p
			link(c)
		}
	}
	link(root)
	return root
}

func oneCommand(name string, replies ...*catalog.Reply) *catalog.Catalog {
	return &catalog.Catalog{Commands: []*catalog.Command{{Name: name, Replies: replies}}}
}

func TestGenerateErrors(t *testing.T) {
	t.Parallel()
	stateText := &catalog.ReplyNode{Name: "s", Leaf: catalog.Text, XSDType: "xs:string",
		Metric: &catalog.Metric{States: []catalog.State{{Text: "caf\u00e9"}}}}
	withChildren := leaf("x", catalog.Number, "xs:int")
	withChildren.Children = []*catalog.ReplyNode{leaf("y", catalog.Number, "xs:int")}

	tests := []struct {
		name string
		cat  *catalog.Catalog
		want string
	}{
		{"nil catalog", nil, "nil catalog"},
		{"nil root", oneCommand("c", &catalog.Reply{Platform: catalog.Both}), "no root"},
		{"duplicate file", oneCommand("c",
			&catalog.Reply{Platform: catalog.Both, Root: tree()}, &catalog.Reply{Platform: catalog.Both, Root: tree()}),
			"two replies"},
		{"nameless node", oneCommand("c", &catalog.Reply{Platform: catalog.Both, Root: tree(&catalog.ReplyNode{})}),
			"has no name"},
		{"leaf with children", oneCommand("c", &catalog.Reply{Platform: catalog.Both, Root: tree(withChildren)}),
			"has children"},
		{"unknown number type", oneCommand("c",
			&catalog.Reply{Platform: catalog.Both, Root: tree(leaf("n", catalog.Number, "xs:bogus"))}),
			"unknown numeric type"},
		{"unknown leaf kind", oneCommand("c",
			&catalog.Reply{Platform: catalog.Both, Root: tree(leaf("n", "weird", "xs:string"))}),
			"unknown leaf kind"},
		{"non-ASCII", oneCommand("c", &catalog.Reply{Platform: catalog.Both, Root: tree(stateText)}), "non-ASCII"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Generate(tc.cat)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Generate error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestRowsAreBounded(t *testing.T) {
	t.Parallel()
	row := func(name string, children ...*catalog.ReplyNode) *catalog.ReplyNode {
		key := catalog.Label{Name: name + "_key", Role: catalog.KeyLabel, From: []string{"k"}}
		children = append([]*catalog.ReplyNode{leaf("k", catalog.Text, "xs:string")}, children...)
		return &catalog.ReplyNode{Name: name, Row: true, Labels: []catalog.Label{key}, Children: children}
	}
	value := func() []*catalog.ReplyNode { return []*catalog.ReplyNode{leaf("v", catalog.Number, "xs:int")} }
	plain := &catalog.ReplyNode{Name: "plain", Row: true, Children: value()}
	constant := &catalog.ReplyNode{Name: "const", Row: true, Children: value(),
		Labels: []catalog.Label{{Name: "c", Role: catalog.ConstLabel, Value: "x"}}}
	root := tree(row("a", plain, row("b", constant, row("c", row("d", leaf("v", catalog.Number, "xs:int"))))))
	files, err := Generate(oneCommand("cmd", &catalog.Reply{Platform: catalog.Both, Root: root}))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range parseReply(t, "cmd.xml", files["cmd.xml"]) {
		got[e.path]++
	}
	// Rows with an own label double at the first two levels of them; rows without one never do.
	want := map[string]int{"cmd": 1, "cmd/a": 2, "cmd/a/plain": 2, "cmd/a/b": 4, "cmd/a/b/const": 4, "cmd/a/b/c": 4,
		"cmd/a/b/c/d": 4, "cmd/a/b/c/d/v": 4}
	for p, n := range want {
		if got[p] != n {
			t.Errorf("%s occurs %d times, want %d", p, got[p], n)
		}
	}
}

func TestSiblingSourcesInterleave(t *testing.T) {
	t.Parallel()
	sib := catalog.Label{Name: "vpn_name", Role: catalog.SiblingLabel, From: []string{"vpn-name"}}
	keyed := &catalog.ReplyNode{Name: "rates", Row: true,
		Children: []*catalog.ReplyNode{leaf("k", catalog.Text, "xs:string")},
		Labels:   []catalog.Label{sib, {Name: "k", Role: catalog.KeyLabel, From: []string{"k"}}}}
	total := &catalog.ReplyNode{Name: "total", Row: true,
		Children: []*catalog.ReplyNode{leaf("v", catalog.Number, "xs:int")}, Labels: []catalog.Label{sib}}
	src := leaf("vpn-name", catalog.Text, "xs:string")
	src.Row = true
	root := tree(&catalog.ReplyNode{Name: "vpn", Children: []*catalog.ReplyNode{src,
		leaf("other", catalog.Number, "xs:int"), keyed, total}})
	files, err := Generate(oneCommand("cmd", &catalog.Reply{Platform: catalog.Both, Root: root}))
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, e := range parseReply(t, "cmd.xml", files["cmd.xml"]) {
		if strings.Count(e.path, "/") == 2 {
			order = append(order, e.path[len("cmd/vpn/"):])
		}
	}
	want := []string{"vpn-name", "other", "rates", "rates", "total", "vpn-name", "rates", "rates", "total"}
	if !slices.Equal(order, want) {
		t.Errorf("children of vpn = %v, want %v", order, want)
	}
}

func TestLeafValues(t *testing.T) {
	t.Parallel()
	state := func(name string, texts ...string) *catalog.ReplyNode {
		m := &catalog.Metric{}
		for _, s := range texts {
			m.States = append(m.States, catalog.State{Text: s})
		}
		return &catalog.ReplyNode{Name: name, Leaf: catalog.Text, XSDType: "xs:string", Metric: m}
	}
	rowOf := func(children ...*catalog.ReplyNode) *catalog.ReplyNode {
		key := catalog.Label{Name: "txt", Role: catalog.KeyLabel, From: []string{"txt"}}
		return &catalog.ReplyNode{Name: "r", Row: true, Labels: []catalog.Label{key}, Children: children}
	}
	root := tree(rowOf(
		state("st", "Up", "Down & Out"),
		leaf("lvl", catalog.Text, "vpn-access-level"),
		leaf("dt", catalog.Text, "xs:dateTime"),
		leaf("tm", catalog.Text, "xs:time"),
		leaf("txt", catalog.Text, "xs:string"),
		leaf("dec", catalog.Number, "xs:double"),
		leaf("b1", catalog.Boolean, "xs:boolean"),
		leaf("b2", catalog.Boolean, "yes-no-type"),
		leaf("b3", catalog.Boolean, "xs:string"),
		leaf("up", catalog.Uptime, "uptime-type"),
		leaf("qos", catalog.Number, "mqtt-qos-type"),
	))
	files, err := Generate(oneCommand("cmd", &catalog.Reply{Platform: catalog.Both, Root: root}))
	if err != nil {
		t.Fatal(err)
	}
	got := string(files["cmd.xml"])
	for _, want := range []string{
		"<st>Up</st>", "<st>Down &amp; Out</st>",
		"<lvl>none</lvl>", "<lvl>read-only</lvl>",
		"<dt>2026-01-01T00:00:", "<tm>00:00:", "<txt>txt-",
		"<dec>", ".5</dec>",
		"<b1>true</b1>", "<b2>no</b2>", "<b3>Yes</b3>",
		"<b1>0</b1>", "<b2>yes</b2>", "<b3>No</b3>",
		"<up><days>", "<hours>1</hours><mins>2</mins><secs>3</secs><total-secs>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("reply lacks %q:\n%s", want, got)
		}
	}
}

func TestNumberTextBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		spec numberSpec
		k    int
		want string
	}{
		{"plain", numberSpec{min: math.MinInt32, max: math.MaxInt32}, 7, "7"},
		{"below the minimum", numberSpec{min: 1, max: 10}, 0, "1"},
		{"wraps above the maximum", numberSpec{min: 0, max: 255}, 257, "0"},
		{"wraps within the range", numberSpec{min: 0, max: 2}, 4, "0"},
		{"decimal", numberSpec{decimal: true, min: 0, max: 1000}, 3, "3.5"},
	}
	for _, tc := range tests {
		if got := numberText(tc.spec, tc.k); got != tc.want {
			t.Errorf("%s: numberText(%+v, %d) = %q, want %q", tc.name, tc.spec, tc.k, got, tc.want)
		}
	}
}

func TestEnumValuesUnknownType(t *testing.T) {
	t.Parallel()
	if enumValues("xs:string") != nil {
		t.Error("enumValues of a plain type must be nil")
	}
	if _, ok := numberSpecFor("xs:string"); ok {
		t.Error("numberSpecFor of a text type must report false")
	}
}
