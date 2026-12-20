package showcmd

import (
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestCheckValue(t *testing.T) {
	cat := testCatalog(t)
	types := map[string]*catalog.ValueType{}
	for _, typ := range cat.Types {
		types[typ.Name] = typ
	}
	tests := []struct {
		typ, value, err string
	}{
		{"name_t", "*", ""},
		{"name_t", "prod?-*", ""},
		{"name_t", strings.Repeat("\u00e9", 16), ""},
		{"name_t", strings.Repeat("a", 17), "its length 17 is outside 1..16"},
		{"num_t", "1", ""},
		{"num_t", "+1000", ""},
		{"num_t", "0", "it is outside 1..1000"},
		{"num_t", "1001", "it is outside 1..1000"},
		{"num_t", "*", "it is not an integer (xs:unsignedInt)"},
		{"num_t", "1.5", "not an integer"},
		{"num_t", "+-1", "not an integer"},
		{"num_t", "1-", "not an integer"},
		{"level_t", "-5", ""},
		{"level_t", "-6", "it is outside -5..5"},
		{"mode_t", "fast", ""},
		{"mode_t", "FAST", "it is not one of fast, slow"},
		{"word_t", "ab*", ""},
		{"word_t", "a b", "it does not match the pattern [a-z*]+"},
	}
	for _, tt := range tests {
		err := checkValue(types[tt.typ], tt.value)
		switch {
		case tt.err == "" && err != nil:
			t.Errorf("%s %q: %v", tt.typ, tt.value, err)
		case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("%s %q: error %v, want %q", tt.typ, tt.value, err, tt.err)
		}
	}
}

func TestCheckValueBases(t *testing.T) {
	tests := []struct {
		typ   catalog.ValueType
		value string
		err   string
	}{
		{catalog.ValueType{Base: "xs:string", MaxLength: &one}, "ab", "its length 2 is outside ..1"},
		{catalog.ValueType{Base: "xs:byte"}, "-128", ""},
		{catalog.ValueType{Base: "xs:byte"}, "128", "outside -128..127"},
		{catalog.ValueType{Base: "xs:short"}, "32768", "outside -32768..32767"},
		{catalog.ValueType{Base: "xs:int"}, "-2147483649", "outside"},
		{catalog.ValueType{Base: "xs:long"}, "9223372036854775808", "outside"},
		{catalog.ValueType{Base: "xs:unsignedByte"}, "256", "outside 0..255"},
		{catalog.ValueType{Base: "xs:unsignedShort"}, "-1", "outside 0..65535"},
		{catalog.ValueType{Base: "xs:unsignedInt"}, "4294967296", "outside 0..4294967295"},
		{catalog.ValueType{Base: "xs:unsignedLong"}, "18446744073709551615", ""},
		{catalog.ValueType{Base: "xs:unsignedLong"}, "18446744073709551616", "outside"},
		{catalog.ValueType{Base: "xs:integer"}, "-99999999999999999999999", ""},
		{catalog.ValueType{Base: "xs:nonNegativeInteger"}, "-1", "outside 0.."},
		{catalog.ValueType{Base: "xs:positiveInteger"}, "0", "outside 1.."},
		{catalog.ValueType{Name: "f", Base: "xs:float"}, "1", "type f has the base xs:float, which the show engine does not support"},
		{catalog.ValueType{Name: "d", Base: "xs:int", MaxInclusive: "1.5"}, "1", `type d has the non-integer bound "1.5"`},
	}
	for _, tt := range tests {
		err := checkValue(&tt.typ, tt.value)
		switch {
		case tt.err == "" && err != nil:
			t.Errorf("%s %q: %v", tt.typ.Base, tt.value, err)
		case tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)):
			t.Errorf("%s %q: error %v, want %q", tt.typ.Base, tt.value, err, tt.err)
		}
	}
}

// TestCatalogTypesAreSupported checks that every value type of the real catalog has a base the engine validates.
func TestCatalogTypesAreSupported(t *testing.T) {
	for _, typ := range realCatalog(t).Types {
		if err := checkValue(typ, "1"); err != nil && strings.Contains(err.Error(), "does not support") {
			t.Error(err)
		}
	}
}
