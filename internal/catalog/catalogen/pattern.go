package catalogen

import (
	"fmt"
	"regexp"
	"strings"
)

// XSD regular expressions differ from RE2: they are implicitly anchored, ^ and $ are literals, . excludes \r, and the
// multi-character escapes \d \s \w mean Unicode classes. translatePattern rewrites one into an anchored RE2
// expression with the same meaning, and refuses the XSD constructs RE2 cannot express.
const (
	re2Digit       = `\p{Nd}`
	re2NotDigit    = `\P{Nd}`
	re2Space       = `\t\n\r `              // XSD \s: space, tab, newline, carriage return
	re2Word        = `\p{L}\p{M}\p{N}\p{S}` // XSD \w: everything except punctuation, separators and other
	re2NotWord     = `\p{P}\p{Z}\p{C}`      // XSD \W
	re2AnyButBreak = `[^\n\r]`              // XSD .
	xsdSingleEsc   = `nrt\|.-^?*+{}()[]`    // single-character escapes valid in XSD
	re2Literal     = `\^$`                  // characters RE2 treats as operators but XSD as literals
	untranslatable = "\\i \\I \\c \\C (XML name characters)"
)

// translatePattern returns the anchored RE2 form of the XSD patterns of one restriction (several are ORed).
func translatePattern(patterns []string) (string, error) {
	parts := make([]string, 0, len(patterns))
	for _, p := range patterns {
		t, err := translateOne(p)
		if err != nil {
			return "", err
		}
		parts = append(parts, t)
	}
	re := "^(?:" + strings.Join(parts, "|") + ")$"
	if _, err := regexp.Compile(re); err != nil {
		return "", fmt.Errorf("translated pattern %q does not compile: %w", re, err)
	}
	return re, nil
}

func translateOne(p string) (string, error) {
	var b strings.Builder
	rs := []rune(p)
	inClass := false
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\\':
			if i+1 >= len(rs) {
				return "", fmt.Errorf("pattern %q ends with a lone backslash", p)
			}
			i++
			n, err := translateEscape(rs, &i, inClass, p)
			if err != nil {
				return "", err
			}
			b.WriteString(n)
		case inClass && r == '[':
			return "", fmt.Errorf("pattern %q uses character class subtraction, which RE2 cannot express", p)
		case inClass && r == ']':
			inClass = false
			b.WriteRune(r)
		case inClass:
			b.WriteRune(r)
		case r == '[':
			inClass = true
			b.WriteRune(r)
			if i+1 < len(rs) && rs[i+1] == '^' {
				b.WriteRune('^')
				i++
			}
		case r == '.':
			b.WriteString(re2AnyButBreak)
		case strings.ContainsRune(re2Literal, r):
			b.WriteRune('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	if inClass {
		return "", fmt.Errorf("pattern %q has an unterminated character class", p)
	}
	return b.String(), nil
}

// translateEscape translates the escape whose letter is rs[*i]; for \p{..} it advances *i past the braces.
func translateEscape(rs []rune, i *int, inClass bool, p string) (string, error) {
	c := rs[*i]
	wrap := func(s string) string {
		if inClass {
			return s
		}
		return "[" + s + "]"
	}
	switch c {
	case 'd':
		return re2Digit, nil
	case 'D':
		return re2NotDigit, nil
	case 's':
		return wrap(re2Space), nil
	case 'S':
		if inClass {
			return "", fmt.Errorf("pattern %q uses \\S inside a character class, which RE2 cannot express", p)
		}
		return "[^" + re2Space + "]", nil
	case 'w':
		return wrap(re2Word), nil
	case 'W':
		return wrap(re2NotWord), nil
	case 'i', 'I', 'c', 'C':
		return "", fmt.Errorf("pattern %q uses %s, which RE2 cannot express", p, untranslatable)
	case 'p', 'P':
		end := *i + 1
		if end >= len(rs) || rs[end] != '{' {
			return "", fmt.Errorf("pattern %q has \\%c without {category}", p, c)
		}
		for end < len(rs) && rs[end] != '}' {
			end++
		}
		if end >= len(rs) {
			return "", fmt.Errorf("pattern %q has an unterminated \\%c{", p, c)
		}
		name := string(rs[*i+2 : end])
		if strings.HasPrefix(name, "Is") {
			return "", fmt.Errorf("pattern %q uses the Unicode block escape \\%c{%s}, which RE2 cannot express", p, c, name)
		}
		*i = end
		return `\` + string(c) + "{" + name + "}", nil
	}
	if strings.ContainsRune(xsdSingleEsc, c) || c == '\\' {
		return `\` + string(c), nil
	}
	return "", fmt.Errorf("pattern %q has the unknown escape \\%c", p, c)
}
