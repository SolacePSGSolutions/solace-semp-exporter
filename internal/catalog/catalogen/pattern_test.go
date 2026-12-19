package catalogen

import (
	"regexp"
	"testing"
)

func TestTranslatePattern(t *testing.T) {
	tests := []struct {
		name     string
		patterns []string
		want     string
		match    []string
		reject   []string
	}{
		{"anchored", []string{"ab"}, `^(?:ab)$`, []string{"ab"}, []string{"xab", "abx"}},
		{"ORed patterns", []string{"a", "b"}, `^(?:a|b)$`, []string{"a", "b"}, []string{"ab"}},
		{"dot excludes line breaks", []string{"a.c"}, `^(?:a[^\n\r]c)$`, []string{"abc"}, []string{"a\nc", "a\rc"}},
		{"caret and dollar are literals", []string{"^a$"}, `^(?:\^a\$)$`, []string{"^a$"}, []string{"a"}},
		{"negated class", []string{"[^?*]+"}, `^(?:[^?*]+)$`, []string{"q1"}, []string{"q?"}},
		{"class keeps dot and caret", []string{"[.a^]"}, `^(?:[.a^])$`, []string{".", "^"}, []string{"b"}},
		{"digits", []string{`\d+\D`}, `^(?:\p{Nd}+\P{Nd})$`, []string{"12x"}, []string{"123"}},
		{"spaces", []string{`a\sb\S`}, `^(?:a[\t\n\r ]b[^\t\n\r ])$`, []string{"a bc"}, []string{"a b "}},
		{"space in a class", []string{`[\sx]`}, `^(?:[\t\n\r x])$`, []string{" ", "x"}, []string{"y"}},
		{"word characters", []string{`\w\W`}, `^(?:[\p{L}\p{M}\p{N}\p{S}][\p{P}\p{Z}\p{C}])$`, []string{"a."}, []string{"ab"}},
		{"word in a class", []string{`[\w\W]`}, `^(?:[\p{L}\p{M}\p{N}\p{S}\p{P}\p{Z}\p{C}])$`, []string{"a", "."}, nil},
		{"categories", []string{`\p{Lu}\P{Lu}`}, `^(?:\p{Lu}\P{Lu})$`, []string{"Ab"}, []string{"AB"}},
		{"single-character escapes", []string{`\.\-\\\|\n\t`}, `^(?:\.\-\\\|\n\t)$`, []string{".-\\|\n\t"}, []string{"x-\\|\n\t"}},
	}
	for _, tt := range tests {
		got, err := translatePattern(tt.patterns)
		if err != nil || got != tt.want {
			t.Errorf("%s: translatePattern(%q) = %q, %v; want %q", tt.name, tt.patterns, got, err, tt.want)
			continue
		}
		re := regexp.MustCompile(got)
		for _, s := range tt.match {
			if !re.MatchString(s) {
				t.Errorf("%s: %s does not match %q", tt.name, got, s)
			}
		}
		for _, s := range tt.reject {
			if re.MatchString(s) {
				t.Errorf("%s: %s matches %q", tt.name, got, s)
			}
		}
	}
}

func TestTranslatePatternErrors(t *testing.T) {
	tests := []struct {
		pattern, want string
	}{
		{`a\`, `pattern "a\\" ends with a lone backslash`},
		{`[a-z-[aeiou]]`, "character class subtraction"},
		{`[abc`, "unterminated character class"},
		{`[\S]`, `uses \S inside a character class`},
		{`\i\c*`, `uses \i \I \c \C (XML name characters)`},
		{`\C`, `uses \i \I \c \C`},
		{`\pL`, `has \p without {category}`},
		{`\P`, `has \P without {category}`},
		{`\p{Lu`, `has an unterminated \p{`},
		{`\p{IsBasicLatin}`, `uses the Unicode block escape \p{IsBasicLatin}`},
		{`\q`, `has the unknown escape \q`},
		{`a{2,1}`, `translated pattern "^(?:ok|a{2,1})$" does not compile`},
		{`\p{Bogus}`, "does not compile"},
	}
	for _, tt := range tests {
		_, err := translatePattern([]string{"ok", tt.pattern})
		wantError(t, err, tt.want)
	}
}
