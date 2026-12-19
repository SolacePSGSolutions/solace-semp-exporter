package catalogen

import (
	"testing"
)

func TestNewSchemaDocErrors(t *testing.T) {
	tests := []struct {
		name, data, want string
	}{
		{"malformed XML", "<xs:schema><a></xs:schema>", "test.xsd: parse XML:"},
		{"empty document", "", "test.xsd: not an XML schema"},
		{"other root element", "<rpc/>", "test.xsd: not an XML schema"},
	}
	for _, tt := range tests {
		_, err := newSchemaDoc("test.xsd", []byte(tt.data))
		wantError(t, err, tt.want)
	}
	_, err := loadSchema(t.TempDir(), "missing.xsd")
	wantError(t, err, "read schema:", "missing.xsd")
}

func TestSchemaDocLookups(t *testing.T) {
	doc, err := newSchemaDoc("test.xsd", []byte(`<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
<xs:complexType name="ct"/>
<xs:simpleType name="st"/>
<xs:element name="top"><xs:complexType><xs:sequence><xs:element name="kid"/></xs:sequence></xs:complexType></xs:element>
</xs:schema>`))
	if err != nil {
		t.Fatal(err)
	}
	if doc.complex["ct"] == nil || doc.simple["st"] == nil {
		t.Error("named types are not indexed")
	}
	top, err := doc.topElement("top")
	if err != nil || top.line != 4 {
		t.Fatalf("topElement = %+v, %v; want line 4", top, err)
	}
	if _, err := doc.childElement(top, "kid"); err != nil {
		t.Error(err)
	}
	_, err = doc.childElement(top, "nope")
	wantError(t, err, `test.xsd:4: element "top" has no child element "nope"`)
	_, err = doc.topElement("nope")
	wantError(t, err, `test.xsd: no top-level element "nope"`)
	if top.child("annotation") != nil {
		t.Error("child of a missing tag must be nil")
	}
}

func TestOccurs(t *testing.T) {
	tests := []struct {
		min, max string
		lo, hi   int
		repeats  bool
		err      string
	}{
		{"", "", 1, 1, false, ""},
		{"0", "unbounded", 0, -1, true, ""},
		{"2", "5", 2, 5, true, ""},
		{"0", "1", 0, 1, false, ""},
		{"x", "", 0, 0, false, `minOccurs "x"`},
		{"", "many", 0, 0, false, `maxOccurs "many"`},
	}
	for _, tt := range tests {
		x := &xnode{attrs: map[string]string{}}
		if tt.min != "" {
			x.attrs["minOccurs"] = tt.min
		}
		if tt.max != "" {
			x.attrs["maxOccurs"] = tt.max
		}
		lo, hi, err := occurs(x)
		if tt.err != "" {
			wantError(t, err, tt.err)
			_, rerr := repeats(x)
			wantError(t, rerr, tt.err)
			continue
		}
		many, rerr := repeats(x)
		if err != nil || rerr != nil || lo != tt.lo || hi != tt.hi || many != tt.repeats {
			t.Errorf("occurs(%q, %q) = %d, %d, %v, repeats %v, %v", tt.min, tt.max, lo, hi, err, many, rerr)
		}
	}
}
