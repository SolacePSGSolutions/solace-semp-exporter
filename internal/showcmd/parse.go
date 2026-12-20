package showcmd

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits of one show value; they bound the resolver's work.
const (
	maxValueBytes = 4096 // bytes in a show value or a substituted alias value
	maxNameBytes  = 128  // bytes in a command, keyword, parameter or alias name
	maxElements   = 32   // keywords plus parts in one show value
	maxPositional = 2    // VPN filter, then item
	maxQuoted     = 64   // bytes of user text quoted in an error before it is cut
)

// Syntax characters of a show value.
const (
	keywordSep  = ':'
	partsOpen   = '('
	partsClose  = ')'
	partSep     = '|'
	nameSep     = '='
	escapeChar  = '\\'
	noWildcard  = "no-wildcard"
	wildcardOut = "is out of support scope: * and ? in a filter always act as wildcards, so an object whose name " +
		"contains a literal * or ? cannot be selected exactly"
)

// Value is a parsed show value: its command, keywords and parts, not yet checked against the catalog.
type Value struct {
	Command    string
	Keywords   []string // in the order given
	Positional []string // none or two: VPN filter, then item
	Named      []Named  // in the order given
}

// Named is a named part, <name>=<value>.
type Named struct {
	Name  string
	Value string
}

// Parse reads a show value, show=<command>[:<keyword>...][(<part>|<part>...)]. See the package documentation for
// the grammar and the escapes. It checks the syntax and the rules of Value.validate; Engine.Resolve checks the value
// against the catalog.
func Parse(s string) (*Value, error) {
	if s == "" {
		return nil, invalidf("", "", "", "empty show value; give show=<command>[:<keyword>...][(<part>|...)]")
	}
	if err := checkText(s); err != nil {
		return nil, err
	}
	head, body, hasParts := s, "", false
	if i := strings.IndexByte(s, partsOpen); i >= 0 {
		if s[len(s)-1] != partsClose {
			return nil, invalidf("", "", s, "show value %q opens ( but does not end with ); put the parts last", s)
		}
		head, body, hasParts = s[:i], s[i+1:len(s)-1], true
	}
	names := strings.Split(head, string(keywordSep))
	v := &Value{Command: names[0], Keywords: names[1:]}
	if hasParts {
		if err := v.parseParts(body); err != nil {
			return nil, err
		}
	}
	if err := v.validate(); err != nil {
		return nil, err
	}
	return v, nil
}

// parseParts splits the text between the parentheses into positional and named parts. It checks what only the text
// shows (a positional part after a named one, an empty value); validate checks the rest.
func (v *Value) parseParts(body string) error {
	parts, err := splitParts(v.Command, body)
	if err != nil {
		return err
	}
	for i, p := range parts {
		if p.eq < 0 {
			if len(v.Named) > 0 {
				return invalidf(v.Command, "", p.text, "positional value %q after a named one; positional values "+
					"(VPN filter, then item) come first", p.text)
			}
			v.Positional = append(v.Positional, p.text)
			continue
		}
		name, value := p.text[:p.eq], p.text[p.eq+1:]
		if name != "" && value == "" {
			return invalidf(v.Command, name, "", "part %d, %s=, has an empty value; give a value or leave the "+
				"parameter out", i+1, quoteName(name))
		}
		v.Named = append(v.Named, Named{Name: name, Value: value})
	}
	return nil
}

// validate checks the rules of a show value that do not depend on its text form, so that a Value built in code meets
// them as well as a parsed one: the element limit, names, keywords given once, none or two positional values, every
// parameter set once with a non-empty value, and text a show value can carry. Engine.Resolve runs it first.
func (v *Value) validate() error {
	if v == nil {
		return invalidf("", "", "", "no show value")
	}
	if n := len(v.Keywords) + len(v.Positional) + len(v.Named); n > maxElements {
		return invalidf(v.Command, "", "", "%d keywords and parts; at most %d", n, maxElements)
	}
	if err := checkName("command", v.Command, ""); err != nil {
		return err
	}
	keywords := map[string]bool{}
	for _, k := range v.Keywords {
		if err := checkName("keyword", k, v.Command); err != nil {
			return err
		}
		if keywords[k] {
			return invalidf(v.Command, k, "", "keyword %q is given twice", k)
		}
		keywords[k] = true
	}
	for _, p := range v.Positional {
		if p == "" {
			return invalidf(v.Command, "", "", "empty positional value; give a filter such as *")
		}
		if err := checkText(p); err != nil {
			return err
		}
	}
	if n := len(v.Positional); n != 0 && n != maxPositional {
		return invalidf(v.Command, "", "", "%d positional values; give none or two (VPN filter, then item)", n)
	}
	named := map[string]bool{}
	for _, n := range v.Named {
		if err := checkName("parameter", n.Name, v.Command); err != nil {
			return err
		}
		switch {
		case n.Value == "":
			return invalidf(v.Command, n.Name, "", "parameter %s has an empty value; give a value or leave it out",
				n.Name)
		case named[n.Name]:
			return invalidf(v.Command, n.Name, n.Value, "parameter %q is set twice", n.Name)
		case keywords[n.Name]:
			return invalidf(v.Command, n.Name, n.Value, "%q is given as a keyword and as %s=<value>; give it once, "+
				"as %s=<value>", n.Name, n.Name, n.Name)
		}
		if err := checkText(n.Value); err != nil {
			return err
		}
		named[n.Name] = true
	}
	return nil
}

// part is one |-separated part with its escapes resolved; eq is the index of the first unescaped '=' in text, or -1.
type part struct {
	text string
	eq   int
}

// splitParts splits at unescaped '|' and resolves the escapes \| \\ \=.
func splitParts(command, body string) ([]part, error) {
	var parts []part
	var cur strings.Builder
	eq := -1
	flush := func() error {
		if cur.Len() == 0 {
			return invalidf(command, "", "", "part %d is empty; every part between ( ), | and ) needs a value",
				len(parts)+1)
		}
		parts = append(parts, part{text: cur.String(), eq: eq})
		cur.Reset()
		eq = -1
		return nil
	}
	for i := 0; i < len(body); i++ {
		c := body[i]
		switch {
		case c == escapeChar:
			if i+1 == len(body) || !strings.ContainsRune(`|\=`, rune(body[i+1])) {
				return nil, invalidf(command, "", body, "unknown escape in %q at byte %d; use \\| for |, \\\\ for \\ "+
					"and \\= for =", body, i+1)
			}
			i++
			cur.WriteByte(body[i])
		case c == partSep:
			if err := flush(); err != nil {
				return nil, err
			}
		case c == nameSep && eq < 0:
			eq = cur.Len()
			cur.WriteByte(c)
		default:
			cur.WriteByte(c)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return parts, nil
}

// String renders v as a show value that Parse reads back as v.
func (v *Value) String() string {
	var b strings.Builder
	b.WriteString(v.Command)
	for _, k := range v.Keywords {
		b.WriteByte(keywordSep)
		b.WriteString(k)
	}
	parts := make([]string, 0, len(v.Positional)+len(v.Named))
	for _, p := range v.Positional {
		parts = append(parts, escapeValue(p, true))
	}
	for _, n := range v.Named {
		parts = append(parts, n.Name+string(nameSep)+escapeValue(n.Value, false))
	}
	writeParts(&b, parts)
	return b.String()
}

func writeParts(b *strings.Builder, parts []string) {
	if len(parts) == 0 {
		return
	}
	b.WriteByte(partsOpen)
	b.WriteString(strings.Join(parts, string(partSep)))
	b.WriteByte(partsClose)
}

// escapeValue escapes \ and |, and = in a positional value, where an unescaped = would make the part a named one.
func escapeValue(s string, positional bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == escapeChar || c == partSep || (positional && c == nameSep) {
			b.WriteByte(escapeChar)
		}
		b.WriteByte(c)
	}
	return b.String()
}

// checkText rejects what can never be part of a show value: invalid UTF-8, control characters, characters XML 1.0
// cannot carry, and overlong text.
func checkText(s string) error {
	if len(s) > maxValueBytes {
		return invalidf("", "", "", "show value of %d bytes; at most %d", len(s), maxValueBytes)
	}
	if !utf8.ValidString(s) {
		return invalidf("", "", "", "show value %q is not valid UTF-8", s)
	}
	for i, r := range s {
		if unicode.IsControl(r) || !isXMLChar(r) {
			return invalidf("", "", "", "show value %q has the control or non-XML character %U at byte %d", s, r, i)
		}
	}
	return nil
}

// isXMLChar reports whether r is a Char of XML 1.0.
func isXMLChar(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

// checkName checks a command, keyword, parameter or alias name: a schema element name, [A-Za-z0-9][A-Za-z0-9._-]*,
// of at most maxNameBytes.
func checkName(what, name, command string) error {
	if name == "" {
		return invalidf(command, "", "", "empty %s name; check for a doubled or trailing %c", what, keywordSep)
	}
	if len(name) > maxNameBytes {
		return invalidf(command, "", "", "%s name of %d bytes, %s; at most %d", what, len(name), quoteText(name),
			maxNameBytes)
	}
	if name == noWildcard {
		return forbiddenf(command, name, "%s %s", noWildcard, wildcardOut)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		alnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !alnum && (i == 0 || (c != '-' && c != '_' && c != '.')) {
			return invalidf(command, name, "", "malformed %s name %q: use a schema element name such as "+
				"queue, stats or vpn-name%s", what, name, placeholderHint(name))
		}
	}
	return nil
}

// quoteText quotes user text for an error message: Go-escaped, so control characters and newlines never reach a log
// raw, and cut to maxQuoted bytes.
func quoteText(s string) string {
	if len(s) <= maxQuoted {
		return fmt.Sprintf("%q", s)
	}
	cut := maxQuoted
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return fmt.Sprintf("%q... (%d bytes)", s[:cut], len(s))
}

// quoteName renders a name for a message: as is when it is a plain name, quoted otherwise.
func quoteName(name string) string {
	if checkName("", name, "") == nil {
		return name
	}
	return quoteText(name)
}

func placeholderHint(name string) string {
	if strings.Contains(name, "${") {
		return fmt.Sprintf("; placeholders such as %s go in values only", phVPN)
	}
	return ""
}
