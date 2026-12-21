package catalogen

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

func TestTokenize(t *testing.T) {
	tests := []struct {
		line string
		want []string
		err  string
	}{
		{"", nil, ""},
		{"   # only a comment", nil, ""},
		{"a b\tc\r", []string{"a", "b", "c"}, ""},
		{`key x "two words" y`, []string{"key", "x", "two words", "y"}, ""},
		{`a"b c"d`, []string{"ab cd"}, ""},
		{`const p l=""`, []string{"const", "p", "l="}, ""},
		{`""`, []string{""}, ""},
		{`a "#not a comment" b # comment`, []string{"a", "#not a comment", "b"}, ""},
		{"a#b", []string{"a"}, ""},
		{"caf\u00e9", nil, "non-ASCII or control character"},
		{"a\x01", nil, "non-ASCII or control character"},
		{`a "open`, nil, "unterminated double quote"},
	}
	for _, tt := range tests {
		got, err := tokenize(tt.line)
		if tt.err != "" {
			wantError(t, err, tt.err)
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("tokenize(%q) = %q, %v; want %q", tt.line, got, err, tt.want)
		}
	}
}

func TestMatchPath(t *testing.T) {
	tests := []struct {
		pattern, path string
		want          bool
	}{
		{"a/b", "a/b", true},
		{"a/b", "a/b/c", false},
		{"a/b/c", "a/b", false},
		{"a/*", "a/b", true},
		{"a/*", "a/b/c", false},
		{"*/*/c", "a/b/c", true},
		{"**/c", "c", true},
		{"**/c", "a/b/c", true},
		{"a/**", "a", true},
		{"a/**/d", "a/b/c/d", true},
		{"a/**/d", "a/b/c/e", false},
		{"x/**", "a/b", false},
		{"a/b*", "a/bc", true},
		{"**/*-rate-per-second", "x/y/in-rate-per-second", true},
		{"**/*-rate-per-second", "x/y/in-rate-per-minute", false},
		{"a/b?", "a/b", false},
	}
	for _, tt := range tests {
		if got := matchPath(tt.pattern, tt.path); got != tt.want {
			t.Errorf("matchPath(%q, %q) = %v, want %v", tt.pattern, tt.path, got, tt.want)
		}
	}
}

func TestLoadOverrides(t *testing.T) {
	ov, err := loadOverrides(filepath.Join(fixtureDir, "overrides"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.policy) != 8 || len(ov.consts) != 3 || len(ov.keys) != 1 || len(ov.attrs) != 1 || len(ov.singletons) != 2 ||
		len(ov.names) != 1 || len(ov.units) != 1 || len(ov.counters) != 1 || len(ov.states) != 1 || len(ov.volatile) != 1 ||
		len(ov.wildcards) != 1 {
		t.Errorf("entry counts: %+v", ov)
	}
	p := ov.policy[4]
	if p.class != catalog.Gated || p.command != "*" || p.element != "subscriptions" || p.reason != "lists subscriptions" ||
		p.where() != "policy.txt:6" {
		t.Errorf("policy entry = %+v", p)
	}
	if c := ov.consts[2]; c.label != "virtual_router" || c.value != "" || c.path != "client/client" {
		t.Errorf("const entry = %+v", c)
	}
	if u := ov.units[0]; u.value != "{rpm}" {
		t.Errorf("unit entry = %+v", u)
	}
	// Every file is optional.
	empty, err := loadOverrides(t.TempDir())
	if err != nil || len(empty.policy) != 0 {
		t.Errorf("empty dir: %+v, %v", empty, err)
	}
}

func TestLoadOverridesErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, policyFile), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := loadOverrides(dir)
	wantError(t, err, "read override file:")

	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, namesFile), []byte("# ok\nname a \"b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = loadOverrides(dir)
	wantError(t, err, "names.txt:2: unterminated double quote")
}

// TestOverrideLineErrors covers every malformed-line error of every file.
func TestOverrideLineErrors(t *testing.T) {
	tests := []struct {
		file, line, want string
	}{
		{policyFile, "blocked debug", `want "blocked|gated`},
		{policyFile, "allowed debug x", `unknown policy "allowed"; want blocked, gated or paging`},
		{policyFile, "paging debug x", `paging target "debug" names a whole command`},
		{policyFile, "gated :x why", `malformed target ":x"`},
		{policyFile, "gated x: why", `malformed target "x:"`},
		{policyFile, "gated *:[a why", `malformed glob in target "*:[a"`},
		{labelsFile, "key a/b label", `want "key <rowpath> <label> <leaf>[,<leaf>...]", got 3 field(s)`},
		{labelsFile, "key /a l x", `malformed path "/a"`},
		{labelsFile, "attr a 1l x", `label name "1l" must match`},
		{labelsFile, "sibling a/b label", `want "sibling <rowpath> <label> <leaf>", got 3 field(s)`},
		{labelsFile, "sibling /a l x", `malformed path "/a"`},
		{labelsFile, "sibling a 1l x", `label name "1l" must match`},
		{labelsFile, "sibling a l x/y", `sibling leaf "x/y" must be one element name`},
		{labelsFile, "sibling a l *", `sibling leaf "*" must be one element name`},
		{namesFile, "name a solace.x__y", `OTLP name "solace.x__y" must be`},
		{namesFile, "name a solace._x", `OTLP name "solace._x" must be`},
		{namesFile, "name a solace.x_", `OTLP name "solace.x_" must be`},
		{labelsFile, "attr a l x,,y", `leaf: malformed path ""`},
		{labelsFile, "key a __l x", `label name "__l"`},
		{labelsFile, "key a l-x x", `label name "l-x"`},
		{labelsFile, "singleton", `want "singleton <rowpath>", got 1 field(s)`},
		{labelsFile, "singleton a/", `malformed path "a/"`},
		{labelsFile, "const a", `want "const <path> <label>=<value>"`},
		{labelsFile, "const a l", `want <label>=<value>, got "l"`},
		{labelsFile, "const a//b l=v", `malformed path "a//b"`},
		{labelsFile, "const a =v", `label name ""`},
		{labelsFile, "drop a", `unknown directive "drop"; want key, attr, sibling, scope, singleton or const`},
		{labelsFile, "scope a/b", `want "scope <rowpath> <leaf>[,<leaf>...]", got 2 field(s)`},
		{labelsFile, "scope /a x", `malformed path "/a"`},
		{labelsFile, "scope a x,,y", `leaf: malformed path ""`},
		{namesFile, "rename a b", `unknown directive "rename"; want name or unit`},
		{namesFile, "name a", `want "name <path> <value>", got 2 field(s)`},
		{namesFile, "unit a/ By", `malformed path "a/"`},
		{namesFile, "name a other.x", `OTLP name "other.x" must be solace.<segment>`},
		{namesFile, "name a solace", `OTLP name "solace"`},
		{namesFile, "name a solace..x", `OTLP name "solace..x"`},
		{namesFile, "name a solace.x-y", `OTLP name "solace.x-y"`},
		{namesFile, "unit a furlongs", `unit "furlongs" is not one PromName can render`},
		{countersFile, "a b", `want "<path>", got 2 field(s)`},
		{countersFile, "/a", `malformed path "/a"`},
		{volatileFile, "a/", `malformed path "a/"`},
		{volatileFile, "a/[b", `malformed glob "[b" in path "a/[b"`},
		{statesFile, "a", `want "<path> <text>=<number> ...", got 1 field(s)`},
		{statesFile, "/a x=1", `malformed path "/a"`},
		{statesFile, "a up", `want <text>=<number>, got "up"`},
		{statesFile, "a up=high", `state "up=high"`},
		{statesFile, "a up=NaN", `state "up=NaN": the value must be a finite number`},
		{statesFile, "a up=+Inf", `the value must be a finite number`},
		{statesFile, "a up=1 down=0 up=2", `state text "up" is mapped twice`},
	}
	for _, tt := range tests {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, tt.file), []byte("# header\n\n"+tt.line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := loadOverrides(dir)
		wantError(t, err, tt.file+":3: ", tt.want)
	}
}

func TestOverrideLines(t *testing.T) {
	ov := &overrides{used: map[string]bool{}}
	for _, field := range []string{"a=b=1", "a b=2"} { // fields as tokenize returns them
		e := entry{file: statesFile, line: 1, fields: []string{"x", field}}
		if err := ov.parseState(e); err != nil {
			t.Fatal(err)
		}
	}
	want := []catalog.State{{Text: "a=b", Value: 1}, {Text: "a b", Value: 2}}
	if got := []catalog.State{ov.states[0].states[0], ov.states[1].states[0]}; !reflect.DeepEqual(got, want) {
		t.Errorf("states = %+v, want %+v (the last = splits)", got, want)
	}
	if err := ov.parseName(entry{fields: []string{"unit", "a", ""}}); err != nil {
		t.Errorf("an empty unit is valid: %v", err)
	}
	if err := ov.parseName(entry{fields: []string{"unit", "a", "By/s"}}); err != nil {
		t.Errorf("By/s: %v", err)
	}
}
