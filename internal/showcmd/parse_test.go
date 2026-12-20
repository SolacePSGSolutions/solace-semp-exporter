package showcmd

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in   string
		want Value
	}{
		{"version", Value{Command: "version", Keywords: []string{}}},
		{"queue:stats", Value{Command: "queue", Keywords: []string{"stats"}}},
		{"queue:stats(prod*|*)", Value{Command: "queue", Keywords: []string{"stats"}, Positional: []string{"prod*", "*"}}},
		{"client:stats(vpn-name=prod|client-username=svc1)", Value{Command: "client", Keywords: []string{"stats"},
			Named: []Named{{"vpn-name", "prod"}, {"client-username", "svc1"}}}},
		{"q(a|b|name=x|vpn-name=y)", Value{Command: "q", Keywords: []string{}, Positional: []string{"a", "b"},
			Named: []Named{{"name", "x"}, {"vpn-name", "y"}}}},
		{`q(a\|b|c\\d)`, Value{Command: "q", Keywords: []string{}, Positional: []string{"a|b", `c\d`}}},
		{`q(name\=x|y)`, Value{Command: "q", Keywords: []string{}, Positional: []string{"name=x", "y"}}},
		{`q(name=a=b|topic=x\|y)`, Value{Command: "q", Keywords: []string{}, Named: []Named{{"name", "a=b"}, {"topic", "x|y"}}}},
		{`q(name=a\=b)`, Value{Command: "q", Keywords: []string{}, Named: []Named{{"name", "a=b"}}}},
		{"q(name=(x))", Value{Command: "q", Keywords: []string{}, Named: []Named{{"name", "(x)"}}}},
		{"q(name=${vpn}-dmq)", Value{Command: "q", Keywords: []string{}, Named: []Named{{"name", "${vpn}-dmq"}}}},
		{"q(name=caf\u00e9)", Value{Command: "q", Keywords: []string{}, Named: []Named{{"name", "caf\u00e9"}}}},
		{"Mixed_Case.1-x", Value{Command: "Mixed_Case.1-x", Keywords: []string{}}},
	}
	for _, tt := range tests {
		got, err := Parse(tt.in)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.in, err)
			continue
		}
		if !reflect.DeepEqual(*got, tt.want) {
			t.Errorf("Parse(%q) = %+v, want %+v", tt.in, *got, tt.want)
		}
		back, err := Parse(got.String())
		if err != nil || !reflect.DeepEqual(back, got) {
			t.Errorf("Parse(%q).String() = %q does not read back: %+v, %v", tt.in, got.String(), back, err)
		}
	}
}

func TestParseErrors(t *testing.T) {
	long := strings.Repeat("a", maxValueBytes+1)
	many := "q:" + strings.Repeat("k", 1)
	for i := 0; i < maxElements; i++ {
		many += ":k" + strings.Repeat("x", i+1)
	}
	tests := []struct {
		in   string
		kind error
		want string
	}{
		{"", ErrInvalid, "empty show value"},
		{long, ErrInvalid, "show value of 4097 bytes; at most 4096"},
		{"q(a\x00|b)", ErrInvalid, "control or non-XML character U+0000"},
		{"q(name=a\nb)", ErrInvalid, "U+000A"},
		{"q(name=a\u0085)", ErrInvalid, "U+0085"},
		{"q(name=\uFFFE)", ErrInvalid, "U+FFFE"},
		{"q(name=\xff)", ErrInvalid, "not valid UTF-8"},
		{"q(a|b", ErrInvalid, "opens ( but does not end with )"},
		{"q(a|b)x", ErrInvalid, "does not end with )"},
		{"(a|b)", ErrInvalid, "empty command name"},
		{"q::stats", ErrInvalid, "empty keyword name"},
		{"q:stats:", ErrInvalid, "empty keyword name"},
		{"q:st ats", ErrInvalid, `malformed keyword name "st ats"`},
		{"q:-x", ErrInvalid, `malformed keyword name "-x"`},
		{"q:${vpn}", ErrInvalid, "placeholders such as ${vpn} go in values only"},
		{"q<x>", ErrInvalid, `malformed command name "q<x>"`},
		{"q:stats:stats", ErrInvalid, `keyword "stats" is given twice`},
		{"q:no-wildcard", ErrForbidden, "no-wildcard is out of support scope"},
		{"q(no-wildcard=x)", ErrForbidden, "out of support scope"},
		{"no-wildcard", ErrForbidden, "out of support scope"},
		{"q()", ErrInvalid, "part 1 is empty"},
		{"q(a||b)", ErrInvalid, "part 2 is empty"},
		{"q(a|)", ErrInvalid, "part 2 is empty"},
		{"q(|b)", ErrInvalid, "part 1 is empty"},
		{"q(a)", ErrInvalid, "1 positional values; give none or two (VPN filter, then item)"},
		{"q(a|b|c)", ErrInvalid, "3 positional values"},
		{"q(name=x|a)", ErrInvalid, `positional value "a" after a named one`},
		{"q(name=)", ErrInvalid, "part 1, name=, has an empty value"},
		{"q(na me=)", ErrInvalid, `part 1, "na me"=, has an empty value`},
		{"q(=x)", ErrInvalid, "empty parameter name"},
		{"q(na me=x)", ErrInvalid, `malformed parameter name "na me"`},
		{"q(a\\|b=x)", ErrInvalid, `malformed parameter name "a|b"`},
		{"q(name=x|name=y)", ErrInvalid, `parameter "name" is set twice`},
		{"q:stats(stats=x)", ErrInvalid, `"stats" is given as a keyword and as stats=<value>`},
		{`q(a\x|b)`, ErrInvalid, `unknown escape in "a\\x|b" at byte 2`},
		{`q(a|b\)`, ErrInvalid, "unknown escape"},
		{many, ErrInvalid, "keywords and parts; at most 32"},
	}
	for _, tt := range tests {
		v, err := Parse(tt.in)
		if v != nil {
			t.Errorf("Parse(%q) returned a value with the error", tt.in)
		}
		wantErr(t, err, tt.kind, tt.want)
	}
}

func TestQuoteText(t *testing.T) {
	tests := []struct{ in, want string }{
		{"a\nb", `"a\nb"`},
		{strings.Repeat("a", maxQuoted), `"` + strings.Repeat("a", maxQuoted) + `"`},
		{strings.Repeat("a", maxQuoted+1), `"` + strings.Repeat("a", maxQuoted) + `"... (65 bytes)`},
		// a cut inside a two-byte character moves back to its start
		{strings.Repeat("a", maxQuoted-1) + "\u00e9x", `"` + strings.Repeat("a", maxQuoted-1) + `"... (66 bytes)`},
	}
	for _, tt := range tests {
		if got := quoteText(tt.in); got != tt.want {
			t.Errorf("quoteText(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
	if quoteName("vpn-name") != "vpn-name" || quoteName("a b") != `"a b"` {
		t.Error("quoteName")
	}
}

func TestValueString(t *testing.T) {
	v := &Value{Command: "q", Keywords: []string{"stats"}, Positional: []string{`a=|\b`, "*"},
		Named: []Named{{"topic", `x=|\y`}}}
	if got, want := v.String(), `q:stats(a\=\|\\b|*|topic=x=\|\\y)`; got != want {
		t.Errorf("String = %q, want %q", got, want)
	}
	if got := (&Value{Command: "version"}).String(); got != "version" {
		t.Errorf("String = %q, want version without parentheses", got)
	}
}
