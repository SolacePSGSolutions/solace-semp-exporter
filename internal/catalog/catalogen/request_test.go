package catalogen

import (
	"slices"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestBuildRequest(t *testing.T) {
	rs, err := parseRequest(t, requestXSD(`
<xs:simpleType name="len_param"><xs:restriction base="xs:string">
  <xs:annotation><xs:documentation>doc</xs:documentation></xs:annotation>
  <xs:minLength value="2"/><xs:maxLength value="9"/>
</xs:restriction></xs:simpleType>
<xs:simpleType name="enum_param"><xs:restriction base="xs:string">
  <xs:enumeration value="a"/><xs:enumeration value="b"/><xs:pattern value="a"/><xs:pattern value="b.c"/>
</xs:restriction></xs:simpleType>`, `
<xs:element name="alpha" type="keywordType"/>
<xs:element name="beta">
  <xs:annotation><xs:documentation>doc</xs:documentation></xs:annotation>
  <xs:complexType>
    <xs:choice minOccurs="0" maxOccurs="3">
      <xs:element name="len" type="len_param"/>
      <xs:element name="again" type="len_param"/>
      <xs:element name="enum" type="enum_param" maxOccurs="unbounded"/>
      <xs:element name="any" type="xs:int"/>
    </xs:choice>
  </xs:complexType>
</xs:element>`))
	if err != nil {
		t.Fatal(err)
	}
	if rs.version != "v1" || !slices.Equal(rs.order, []string{"alpha", "beta"}) {
		t.Fatalf("version %q, order %v", rs.version, rs.order)
	}
	if a := rs.commands["alpha"]; a.Kind != catalog.Keyword || len(a.Children) != 0 || a.Policy.Class != catalog.Open {
		t.Errorf("alpha = %+v", a)
	}
	choice := rs.commands["beta"].Children[0]
	if choice.Kind != catalog.Choice || choice.Min != 0 || choice.Max != 3 || len(choice.Children) != 4 {
		t.Fatalf("beta choice = %+v", choice)
	}
	l, again, e, n := choice.Children[0], choice.Children[1], choice.Children[2], choice.Children[3]
	if l.Kind != catalog.Param || *l.Type.MinLength != 2 || *l.Type.MaxLength != 9 || l.Type.Base != "xs:string" {
		t.Errorf("len = %+v %+v", l, l.Type)
	}
	if again.Type != l.Type {
		t.Error("a named type is translated once and shared")
	}
	if !slices.Equal(e.Type.Enum, []string{"a", "b"}) || e.Type.Pattern != `^(?:a|b[^\n\r]c)$` ||
		e.Type.XSDPattern != "a|b.c" || e.Max != catalog.Unbounded {
		t.Errorf("enum = %+v %+v", e, e.Type)
	}
	if n.Type.Name != "xs:int" || n.Type.Base != "xs:int" {
		t.Errorf("builtin = %+v", n.Type)
	}
}

func TestBuildRequestErrors(t *testing.T) {
	tests := []struct {
		name, types, commands, want string
	}{
		{"duplicate command", "", `<xs:element name="a"/><xs:element name="a"/>`, `show command "a" is declared twice`},
		{"element ref", "", `<xs:element ref="a"/>`, "element without a name"},
		{"bad minOccurs", "", `<xs:element name="a" minOccurs="x"/>`, `a: minOccurs "x"`},
		{"anonymous simple type", "", `<xs:element name="a"><xs:simpleType/></xs:element>`, "a: anonymous simple types are not supported"},
		{"unknown type", "", `<xs:element name="a" type="nope"/>`, `element "a" has unknown type "nope"`},
		{"not a restriction", `<xs:simpleType name="u"><xs:union memberTypes="xs:int"/></xs:simpleType>`,
			`<xs:element name="a" type="u"/>`, "simple type u is not a restriction"},
		{"bad length", `<xs:simpleType name="u"><xs:restriction base="xs:string"><xs:length value="x"/></xs:restriction></xs:simpleType>`,
			`<xs:element name="a" type="u"/>`, `simple type u: length "x"`},
		{"unsupported facet", `<xs:simpleType name="u"><xs:restriction base="xs:int"><xs:totalDigits value="3"/></xs:restriction></xs:simpleType>`,
			`<xs:element name="a" type="u"/>`, "simple type u: unsupported facet <xs:totalDigits>"},
		{"untranslatable pattern", `<xs:simpleType name="u"><xs:restriction base="xs:string"><xs:pattern value="\i\c*"/></xs:restriction></xs:simpleType>`,
			`<xs:element name="a" type="u"/>`, `simple type u: pattern "\\i\\c*" uses \i \I \c \C`},
		{"bad group occurs", "", `<xs:element name="a"><xs:complexType><xs:sequence maxOccurs="x"/></xs:complexType></xs:element>`,
			`a: maxOccurs "x"`},
		{"error in a group", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element/></xs:sequence></xs:complexType></xs:element>`,
			"element without a name"},
		{"error in a nested element", "", `<xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="nope"/></xs:sequence></xs:complexType></xs:element>`,
			`element "b" has unknown type "nope"`},
		{"param error in content", "", `<xs:element name="a"><xs:complexType><xs:element name="b" type="nope"/></xs:complexType></xs:element>`,
			`element "b" has unknown type "nope"`},
		{"unsupported construct", "", `<xs:element name="a"><xs:complexType><xs:all/></xs:complexType></xs:element>`,
			"a: unsupported request schema construct <xs:all>"},
		{"attribute", "", `<xs:element name="a"><xs:complexType><xs:sequence/><xs:attribute name="t"/></xs:complexType></xs:element>`,
			`a: attribute "t" on a show request element`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseRequest(t, requestXSD(tt.types, tt.commands))
			wantError(t, err, tt.want)
			if err != nil && !filePos.MatchString(err.Error()) {
				t.Errorf("error %q does not start with file:line", err)
			}
		})
	}
}

func TestBuildRequestStructureErrors(t *testing.T) {
	tests := []struct {
		name, xsd, want string
	}{
		{"no rpc element", `<xs:schema xmlns:xs="x"/>`, `test.xsd: no top-level element "rpc"`},
		{"no semp-version default", `<xs:schema xmlns:xs="x"><xs:element name="rpc"><xs:complexType><xs:attribute name="other"/></xs:complexType></xs:element></xs:schema>`,
			"test.xsd:1: element rpc has no semp-version attribute default"},
		{"rpc without content", `<xs:schema xmlns:xs="x"><xs:element name="rpc"/></xs:schema>`, "no semp-version attribute default"},
		{"no show element", `<xs:schema xmlns:xs="x"><xs:element name="rpc"><xs:complexType><xs:attribute name="semp-version" default="v"/></xs:complexType></xs:element></xs:schema>`,
			`element "rpc" has no child element "show"`},
	}
	for _, tt := range tests {
		_, err := parseRequest(t, tt.xsd)
		wantError(t, err, tt.want)
	}
}
