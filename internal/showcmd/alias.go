package showcmd

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// Alias placeholders and the legacy m. value.
const (
	phVPN        = "${vpn}"
	phItem       = "${item}"
	phOpen       = "${"
	phClose      = "}"
	probeValue   = "*" // the value an alias is checked with for each placeholder at construction
	legacyFields = 2   // m.<Name>=<vpn>|<item>
)

// AliasEntry is one line of the config file's alias table: Name = <show value with ${vpn} and ${item}>.
type AliasEntry struct {
	Name  string
	Value string
}

// AliasTable holds the legacy scrape-target names behind m.<Name>=<vpn>|<item>, each a show value template. It is
// immutable after construction.
type AliasTable struct {
	aliases map[string]*alias
	names   []string
}

// alias is a parsed template: the show value with the placeholders split out of each part value.
type alias struct {
	name       string
	value      *Value
	positional [][]segment
	named      [][]segment
}

// segment is literal text, or a placeholder (ph set).
type segment struct {
	text string
	ph   string
}

// NewAliasTable builds the alias table from config entries. Each entry must have a plain name, used once, and a show
// value whose only placeholders are ${vpn} and ${item}, in part values. With * for every placeholder, it must resolve
// on at least one platform where its command exists, and must not use a blocked or gated element the allow list does
// not open on any of them. The checks use e's catalog and allow list; a request is checked again when it arrives.
func NewAliasTable(e *Engine, entries []AliasEntry) (*AliasTable, error) {
	t := &AliasTable{aliases: map[string]*alias{}}
	for _, entry := range entries {
		a, err := parseAlias(entry)
		if err == nil {
			_, dup := t.aliases[entry.Name]
			if dup {
				err = invalidf("", entry.Name, "", "alias %s is defined twice", entry.Name)
			} else {
				err = e.probeAlias(a)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("alias %s = %s: %w", entry.Name, entry.Value, err)
		}
		t.aliases[entry.Name] = a
		t.names = append(t.names, entry.Name)
	}
	sort.Strings(t.names)
	return t, nil
}

// Names returns the alias names, sorted.
func (t *AliasTable) Names() []string {
	return append([]string(nil), t.names...)
}

func parseAlias(entry AliasEntry) (*alias, error) {
	if err := checkName("alias", entry.Name, ""); err != nil {
		return nil, err
	}
	v, err := Parse(entry.Value)
	if err != nil {
		return nil, err
	}
	a := &alias{name: entry.Name, value: v}
	for _, p := range v.Positional {
		segs, err := splitPlaceholders(p)
		if err != nil {
			return nil, err
		}
		a.positional = append(a.positional, segs)
	}
	for _, n := range v.Named {
		segs, err := splitPlaceholders(n.Value)
		if err != nil {
			return nil, err
		}
		a.named = append(a.named, segs)
	}
	return a, nil
}

// splitPlaceholders splits a part value into literal text and the placeholders ${vpn} and ${item}.
func splitPlaceholders(s string) ([]segment, error) {
	var out []segment
	for s != "" {
		i := strings.Index(s, phOpen)
		if i < 0 {
			out = append(out, segment{text: s})
			break
		}
		if i > 0 {
			out = append(out, segment{text: s[:i]})
		}
		j := strings.Index(s[i:], phClose)
		if j < 0 {
			return nil, invalidf("", "", s, "unterminated placeholder in %q; use %s or %s", s, phVPN, phItem)
		}
		ph := s[i : i+j+1]
		if ph != phVPN && ph != phItem {
			return nil, invalidf("", ph, s, "unknown placeholder %s; use %s or %s", ph, phVPN, phItem)
		}
		out = append(out, segment{ph: ph})
		s = s[i+j+1:]
	}
	return out, nil
}

// probeAlias resolves an alias with * for its placeholders on every platform where its command exists.
func (e *Engine) probeAlias(a *alias) error {
	v, err := a.expand(probeValue, probeValue)
	if err != nil {
		return err
	}
	var errs []error
	ok := false
	for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
		if cmd, found := e.cat.Command(v.Command); found && cmd.Grammar(p) == nil {
			continue
		}
		_, err := e.Resolve(v, p)
		if errors.Is(err, ErrForbidden) {
			return err
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
			continue
		}
		ok = true
	}
	if !ok {
		return errors.Join(errs...)
	}
	return nil
}

// Expand turns m.<name>=<filter> into a show value. name must be a plain name of at most maxNameBytes, checked
// before the lookup. filter is today's <vpn>|<item>: fewer than two |-separated parts is an error, a third part
// (today's SEMP v2 metric filter) is ignored, and a placeholder the alias does not use is ignored. Substituted values
// are checked like any show value text, and the result goes through Engine.Resolve.
func (t *AliasTable) Expand(name, filter string) (*Value, error) {
	if err := checkName("alias", name, ""); err != nil {
		return nil, err
	}
	a, ok := t.aliases[name]
	if !ok {
		return nil, invalidf("", name, "", "unknown alias %q; define it in the alias table of the config file", name).
			withValid(similar(name, t.names), "the alias table")
	}
	parts := strings.SplitN(filter, string(partSep), legacyFields+1)
	if len(parts) < legacyFields {
		return nil, invalidf("", name, "", "alias %q: the filter %s has %d part(s); give <vpn filter>|<item filter>",
			name, quoteText(filter), len(parts))
	}
	v, err := a.expand(parts[0], parts[1])
	if err != nil {
		return nil, fmt.Errorf("m.%s: %w", name, err)
	}
	return v, nil
}

// expand substitutes the placeholders in one pass, so a substituted value is never scanned for placeholders again.
func (a *alias) expand(vpn, item string) (*Value, error) {
	v := &Value{Command: a.value.Command, Keywords: slices.Clone(a.value.Keywords)}
	fill := func(segs []segment) (string, error) {
		var b strings.Builder
		for _, s := range segs {
			switch s.ph {
			case phVPN:
				b.WriteString(vpn)
			case phItem:
				b.WriteString(item)
			default:
				b.WriteString(s.text)
			}
		}
		out := b.String()
		if out == "" {
			return "", invalidf(v.Command, "", "", "a substituted value is empty; give a filter such as *")
		}
		return out, checkText(out)
	}
	for _, segs := range a.positional {
		s, err := fill(segs)
		if err != nil {
			return nil, err
		}
		v.Positional = append(v.Positional, s)
	}
	for i, segs := range a.named {
		s, err := fill(segs)
		if err != nil {
			return nil, err
		}
		v.Named = append(v.Named, Named{Name: a.value.Named[i].Name, Value: s})
	}
	return v, nil
}
