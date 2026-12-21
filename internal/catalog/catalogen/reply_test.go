package catalogen

import (
	"slices"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestBuildReplyBranches(t *testing.T) {
	rs, err := parseReply(t, replyXSD(`
<xs:complexType name="cmdType">
  <xs:choice>
    <xs:element name="one" type="xs:int"/>
    <xs:sequence><xs:element name="two" type="xs:int"/><xs:element name="three" type="xs:string"/></xs:sequence>
  </xs:choice>
</xs:complexType>`, `
<xs:element name="named" type="cmdType"/>
<xs:element name="seq"><xs:complexType><xs:sequence><xs:element name="a" type="xs:int"/></xs:sequence></xs:complexType></xs:element>
<xs:element name="leaf" type="xs:string"/>`))
	if err != nil {
		t.Fatal(err)
	}
	named := rs.commands["named"]
	if !rs.choice[named] || rs.branch[named.Child("one")] != 0 || rs.branch[named.Child("two")] != 1 ||
		rs.branch[named.Child("three")] != 1 {
		t.Errorf("named: choice %v, branches %d %d %d", rs.choice[named], rs.branch[named.Child("one")],
			rs.branch[named.Child("two")], rs.branch[named.Child("three")])
	}
	if seq := rs.commands["seq"]; rs.choice[seq] || rs.branch[seq.Child("a")] != 0 {
		t.Error("a sequence command is one branch")
	}
	if leaf := rs.commands["leaf"]; leaf.Leaf != catalog.Text || rs.choice[leaf] {
		t.Errorf("leaf command = %+v", leaf)
	}
}

func TestBuildReplyKinds(t *testing.T) {
	rs, err := parseReply(t, replyXSD(`
<xs:simpleType name="yn"><xs:restriction base="xs:string"><xs:enumeration value="Yes"/><xs:enumeration value="no"/></xs:restriction></xs:simpleType>
<xs:simpleType name="ynm"><xs:restriction base="xs:string"><xs:enumeration value="yes"/><xs:enumeration value="no"/><xs:enumeration value="maybe"/></xs:restriction></xs:simpleType>
<xs:simpleType name="num"><xs:restriction base="xs:unsignedLong"/></xs:simpleType>
<xs:simpleType name="derived"><xs:restriction base="num"/></xs:simpleType>
<xs:simpleType name="un"><xs:union memberTypes="xs:int"/></xs:simpleType>
<xs:complexType name="base"><xs:sequence><xs:element name="b" type="xs:double"/></xs:sequence></xs:complexType>
<xs:complexType name="uptime-type"><xs:sequence><xs:element name="secs" type="xs:int"/></xs:sequence></xs:complexType>`, `
<xs:element name="k">
  <xs:complexType>
    <xs:sequence>
      <xs:element name="yn" type="yn"/>
      <xs:element name="ynm" type="ynm"/>
      <xs:element name="derived" type="derived"/>
      <xs:element name="un" type="un"/>
      <xs:element name="bool" type="xs:boolean"/>
      <xs:element name="up" type="uptime-type"/>
      <xs:element name="untyped"/>
      <xs:element name="anon"><xs:simpleType><xs:restriction base="xs:float"/></xs:simpleType></xs:element>
      <xs:element name="anon-list"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>
      <xs:element name="anon-up"><xs:complexType><xs:sequence><xs:element name="days" type="xs:int"/><xs:element name="hours" type="xs:int"/><xs:element name="mins" type="xs:int"/><xs:element name="secs" type="xs:int"/></xs:sequence></xs:complexType></xs:element>
      <xs:element name="almost-up"><xs:complexType><xs:sequence><xs:element name="days" type="xs:int"/><xs:element name="hours" type="xs:int"/><xs:element name="mins" type="xs:int"/><xs:element name="extra" type="xs:int"/></xs:sequence></xs:complexType></xs:element>
      <xs:element name="few-up"><xs:complexType><xs:sequence><xs:element name="days" type="xs:int"/><xs:element name="secs" type="xs:int"/></xs:sequence></xs:complexType></xs:element>
      <xs:element name="rep-up"><xs:complexType><xs:sequence><xs:element name="days" type="xs:int" maxOccurs="2"/><xs:element name="hours" type="xs:int"/><xs:element name="mins" type="xs:int"/><xs:element name="secs" type="xs:int"/></xs:sequence></xs:complexType></xs:element>
      <xs:element name="exception"><xs:complexType><xs:simpleContent><xs:extension base="xs:string"><xs:attribute name="type" type="xs:string"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>
      <xs:element name="restricted"><xs:complexType><xs:simpleContent><xs:restriction base="num"/></xs:simpleContent></xs:complexType></xs:element>
      <xs:element name="ext">
        <xs:complexType>
          <xs:complexContent><xs:extension base="base"><xs:sequence><xs:element name="e" type="xs:int"/></xs:sequence></xs:extension></xs:complexContent>
        </xs:complexType>
      </xs:element>
      <xs:element name="rows" maxOccurs="2"><xs:complexType><xs:sequence maxOccurs="unbounded"><xs:element name="in" type="xs:int"/></xs:sequence></xs:complexType></xs:element>
    </xs:sequence>
  </xs:complexType>
</xs:element>`))
	if err != nil {
		t.Fatal(err)
	}
	k := rs.commands["k"]
	tests := []struct {
		path, xsd string
		leaf      catalog.LeafKind
		row       bool
	}{
		{"yn", "yn", catalog.Boolean, false},
		{"ynm", "ynm", catalog.Text, false},
		{"derived", "derived", catalog.Number, false},
		{"un", "un", catalog.Text, false},
		{"bool", "xs:boolean", catalog.Boolean, false},
		{"up", "uptime-type", catalog.Uptime, false},
		{"untyped", "xs:anyType", catalog.Text, false},
		{"anon", "xs:float", catalog.Number, false},
		{"anon-list", "union", catalog.Text, false},
		{"anon-up", "uptime-type", catalog.Uptime, false},
		{"almost-up/extra", "xs:int", catalog.Number, false},
		{"few-up/days", "xs:int", catalog.Number, false},
		{"rep-up/days", "xs:int", catalog.Number, true},
		{"exception", "xs:string", catalog.Text, false}, // the attribute of simple content is ignored
		{"restricted", "num", catalog.Number, false},
		{"ext/b", "xs:double", catalog.Number, false},
		{"ext/e", "xs:int", catalog.Number, false},
		{"rows", "", "", true},
		{"rows/in", "xs:int", catalog.Number, true},
	}
	for _, tt := range tests {
		n := lookupAny(k, tt.path)
		if n == nil {
			t.Errorf("%s: missing", tt.path)
			continue
		}
		if n.Leaf != tt.leaf || n.XSDType != tt.xsd || n.Row != tt.row {
			t.Errorf("%s: leaf %q xsd %q row %v; want %q %q %v", tt.path, n.Leaf, n.XSDType, n.Row, tt.leaf, tt.xsd, tt.row)
		}
	}
	if up := k.Child("up"); len(up.Children) != 0 {
		t.Error("uptime-type is one leaf")
	}
}

// lookupAny returns the node at a relative path, leaf or not.
func lookupAny(n *catalog.ReplyNode, rel string) *catalog.ReplyNode {
	for _, seg := range strings.Split(rel, "/") {
		if n = n.Child(seg); n == nil {
			return nil
		}
	}
	return n
}

func TestBuildReplyErrors(t *testing.T) {
	tests := []struct {
		name, types, commands, want string
	}{
		{"duplicate command", "", `<xs:element name="a"/><xs:element name="a"/>`, `show command "a" is declared twice`},
		{"element ref", "", `<xs:element ref="a"/>`, "element without a name"},
		{"unknown type", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="nope"/></xs:sequence></xs:complexType></xs:element>`,
			`a/b has unknown type "nope"`},
		{"recursive type", `<xs:complexType name="r"><xs:sequence><xs:element name="self" type="r"/></xs:sequence></xs:complexType>`,
			`<xs:element name="a" type="r"/>`, `a/self: type "r" contains itself`},
		{"error in a named type", `<xs:complexType name="r"><xs:sequence><xs:element/></xs:sequence></xs:complexType>`,
			`<xs:element name="a" type="r"/>`, "element without a name"},
		{"duplicate child", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b"/><xs:element name="b"/></xs:sequence></xs:complexType></xs:element>`,
			`a declares child element "b" twice`},
		{"unknown simple content", "", `<xs:element name="a"><xs:complexType><xs:simpleContent><xs:extension base="nope"/></xs:simpleContent></xs:complexType></xs:element>`,
			`a: simple content of unknown type "nope"`},
		{"empty simple content", "", `<xs:element name="a"><xs:complexType><xs:simpleContent/></xs:complexType></xs:element>`,
			`a: simple content of unknown type ""`},
		{"complex content restriction", "", `<xs:element name="a"><xs:complexType><xs:complexContent><xs:restriction base="x"/></xs:complexContent></xs:complexType></xs:element>`,
			"a: complex content restriction is not supported"},
		{"unknown extension base", "", `<xs:element name="a"><xs:complexType><xs:complexContent><xs:extension base="nope"/></xs:complexContent></xs:complexType></xs:element>`,
			`a: extension of unknown type "nope"`},
		{"error in an extension base", `<xs:complexType name="base"><xs:sequence><xs:element/></xs:sequence></xs:complexType>`,
			`<xs:element name="a"><xs:complexType><xs:complexContent><xs:extension base="base"/></xs:complexContent></xs:complexType></xs:element>`,
			"element without a name"},
		{"error in an extension", `<xs:complexType name="base"/>`,
			`<xs:element name="a"><xs:complexType><xs:complexContent><xs:extension base="base"><xs:sequence><xs:element/></xs:sequence></xs:extension></xs:complexContent></xs:complexType></xs:element>`,
			"element without a name"},
		{"unsupported construct", "", `<xs:element name="a"><xs:complexType><xs:group ref="g"/></xs:complexType></xs:element>`,
			"a: unsupported reply schema construct <xs:group>"},
		{"attribute", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="xs:int"/></xs:sequence><xs:attribute name="t"/></xs:complexType></xs:element>`,
			`a: attribute "t" on a show reply element`},
		{"any attribute", "", `<xs:element name="a"><xs:complexType><xs:anyAttribute/></xs:complexType></xs:element>`,
			`a: attribute "" on a show reply element`},
		{"unknown restriction base", "", `<xs:element name="a"><xs:simpleType><xs:restriction base="nope"/></xs:simpleType></xs:element>`,
			`a: test.xsd:`},
		{"unknown base of a named type", `<xs:simpleType name="s"><xs:restriction base="nope"/></xs:simpleType>`,
			`<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="s"/></xs:sequence></xs:complexType></xs:element>`,
			`simple type restricts unknown base "nope"`},
		{"unknown base below a named type", `<xs:simpleType name="s"><xs:restriction base="nope"/></xs:simpleType><xs:simpleType name="t"><xs:restriction base="s"/></xs:simpleType>`,
			`<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="t"/></xs:sequence></xs:complexType></xs:element>`,
			`simple type restricts unknown base "nope"`},
		{"unknown base in simple content", `<xs:simpleType name="s"><xs:restriction base="nope"/></xs:simpleType>`,
			`<xs:element name="a"><xs:complexType><xs:simpleContent><xs:extension base="s"/></xs:simpleContent></xs:complexType></xs:element>`,
			`simple type restricts unknown base "nope"`},
		{"malformed maxOccurs", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="xs:int" maxOccurs="many"/></xs:sequence></xs:complexType></xs:element>`,
			`a/b: maxOccurs "many"`},
		{"malformed group maxOccurs", "", `<xs:element name="a"><xs:complexType><xs:sequence maxOccurs="many"><xs:element name="b" type="xs:int"/></xs:sequence></xs:complexType></xs:element>`,
			`a: maxOccurs "many"`},
		{"error in a group", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element/></xs:sequence></xs:complexType></xs:element>`,
			"element without a name"},
		{"error in an any-order element", "", `<xs:element name="a"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="x"/><xs:element/></xs:choice></xs:complexType></xs:element>`,
			"element without a name"},
		{"error in an any-order group", "", `<xs:element name="a"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="x"/><xs:element name="y"/><xs:sequence><xs:element/></xs:sequence></xs:choice></xs:complexType></xs:element>`,
			"element without a name"},
		{"duplicate any-order child", "", `<xs:element name="a"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="x"/><xs:element name="x"/></xs:choice></xs:complexType></xs:element>`,
			`a declares child element "x" twice`},
		{"error in an any-order compositor", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:choice maxOccurs="unbounded"><xs:element name="x"/><xs:element/></xs:choice></xs:sequence></xs:complexType></xs:element>`,
			"element without a name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseReply(t, replyXSD(tt.types, tt.commands))
			wantError(t, err, tt.want)
			if err != nil && !filePos.MatchString(err.Error()) {
				t.Errorf("error %q does not start with file:line", err)
			}
		})
	}
}

func TestBuildReplyStructureErrors(t *testing.T) {
	tests := []struct {
		name, xsd, want string
	}{
		{"no version", `<xs:schema xmlns:xs="x"/>`, "test.xsd:1: the schema element has no version attribute"},
		{"no rpc-reply", `<xs:schema xmlns:xs="x" version="v"/>`, `test.xsd: no top-level element "rpc-reply"`},
		{"no rpc", `<xs:schema xmlns:xs="x" version="v"><xs:element name="rpc-reply"/></xs:schema>`,
			`element "rpc-reply" has no child element "rpc"`},
		{"no show", `<xs:schema xmlns:xs="x" version="v"><xs:element name="rpc-reply"><xs:complexType><xs:sequence><xs:element name="rpc"/></xs:sequence></xs:complexType></xs:element></xs:schema>`,
			`element "rpc" has no child element "show"`},
	}
	for _, tt := range tests {
		_, err := parseReply(t, tt.xsd)
		wantError(t, err, tt.want)
	}
}

// TestBuildReplyEnums covers the enumeration values kept for text leaves: inline, named, inherited through a
// restriction chain and simple content; none for booleans, numbers, unions and unrestricted text.
func TestBuildReplyEnums(t *testing.T) {
	rs, err := parseReply(t, replyXSD(`
<xs:simpleType name="color"><xs:restriction base="xs:string"><xs:enumeration value="red"/><xs:enumeration value="green"/></xs:restriction></xs:simpleType>
<xs:simpleType name="shade"><xs:restriction base="color"/></xs:simpleType>
<xs:simpleType name="plain"><xs:restriction base="xs:string"/></xs:simpleType>
<xs:simpleType name="yn"><xs:restriction base="xs:string"><xs:enumeration value="yes"/><xs:enumeration value="no"/></xs:restriction></xs:simpleType>
<xs:simpleType name="un"><xs:union memberTypes="xs:string"/></xs:simpleType>`, `
<xs:element name="k"><xs:complexType><xs:sequence>
  <xs:element name="named" type="color"/>
  <xs:element name="derived" type="shade"/>
  <xs:element name="plain" type="plain"/>
  <xs:element name="builtin" type="xs:string"/>
  <xs:element name="yn" type="yn"/>
  <xs:element name="un" type="un"/>
  <xs:element name="inline"><xs:simpleType><xs:restriction base="xs:string"><xs:enumeration value="b"/><xs:enumeration value="a"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="inline-yn"><xs:simpleType><xs:restriction base="xs:string"><xs:enumeration value="Yes"/><xs:enumeration value="No"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="inline-num"><xs:simpleType><xs:restriction base="xs:int"><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="inline-union"><xs:simpleType><xs:union memberTypes="xs:int"/></xs:simpleType></xs:element>
  <xs:element name="inline-derived"><xs:simpleType><xs:restriction base="color"/></xs:simpleType></xs:element>
  <xs:element name="content"><xs:complexType><xs:simpleContent><xs:extension base="color"/></xs:simpleContent></xs:complexType></xs:element>
</xs:sequence></xs:complexType></xs:element>`))
	if err != nil {
		t.Fatal(err)
	}
	k := rs.commands["k"]
	rg := []string{"red", "green"}
	tests := []struct {
		path string
		want []string
	}{
		{"named", rg}, {"derived", rg}, {"plain", nil}, {"builtin", nil}, {"yn", nil}, {"un", nil},
		{"inline", []string{"b", "a"}}, {"inline-yn", nil}, {"inline-num", nil}, {"inline-union", nil},
		{"inline-derived", rg}, {"content", rg},
	}
	for _, tt := range tests {
		n := lookupAny(k, tt.path)
		if n == nil {
			t.Errorf("%s: missing", tt.path)
			continue
		}
		if !slices.Equal(n.Enum, tt.want) {
			t.Errorf("%s: enum %v, want %v", tt.path, n.Enum, tt.want)
		}
	}
}
