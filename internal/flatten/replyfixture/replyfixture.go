// Package replyfixture generates synthetic SEMP v1 replies from the catalog's reply trees: one file per show command
// and platform, holding every element of the tree with deterministic values that fit the element's type. The flattener's
// golden test (internal/flatten) reads them; a reply tree change shows up as a diff in testdata/synthetic.
//
// Every series of a reply is distinct, so the flattener must emit each sample: a row repeats only when a label of its
// own (key, scope or attr) tells its copies apart, and the rows labelled by a sibling element repeat with a new
// sibling element before them (vpn-name, rows, vpn-name, rows), as a broker sends them.
//
// Regenerate the files after a catalog change with `go generate ./internal/flatten/...`.
package replyfixture

//go:generate go run ../../../tools/replyfixtures -out ../testdata/synthetic

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"slices"
	"strconv"
	"time"

	"solace_semp_exporter/internal/catalog"
)

const (
	envelopeHead = `<rpc-reply semp-version="soltr/10_26"><rpc><show>`
	envelopeTail = `</show></rpc><execute-result code="ok"/></rpc-reply>` + "\n"

	// doubledRowLevels is the number of outermost levels of labelled rows whose rows appear twice; deeper rows appear
	// once. A row level without a key, scope or attr label does not count, as its rows appear once.
	doubledRowLevels = 2
	rowCopies        = 2

	uptimeHours   = 1
	uptimeMinutes = 2
	uptimeSeconds = 3
	secsPerMinute = 60
	minsPerHour   = 60
	hoursPerDay   = 24
	secsPerDay    = secsPerMinute * minsPerHour * hoursPerDay
	secsPerHour   = secsPerMinute * minsPerHour
	secsPerDayMax = 1 << 20 // wrap for the dateTime and time leaves

	maxASCII = 0x7f
)

// timeBase is the first dateTime a generated reply holds.
var timeBase = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

// booleanForms are the lexical forms of each boolean flavor, alternated leaf by leaf.
func booleanForms(xsd string) []string {
	switch xsd {
	case "xs:boolean":
		return []string{"true", "false", "1", "0"}
	case "yes-no-type":
		return []string{"yes", "no", "Yes", "No"}
	}
	// A yes/no enumeration declared inline on xs:string; most of them spell it Yes/No.
	return []string{"Yes", "No"}
}

// Generate returns the synthetic reply of every command and platform of cat, keyed by file name: <command>.xml when
// the reply is the same on both platforms, else <command>.software.xml and <command>.appliance.xml.
func Generate(cat *catalog.Catalog) (map[string][]byte, error) {
	if cat == nil {
		return nil, fmt.Errorf("replyfixture: nil catalog")
	}
	files := map[string][]byte{}
	for _, cmd := range cat.Commands {
		for _, r := range cmd.Replies {
			name := cmd.Name + ".xml"
			if r.Platform != catalog.Both {
				name = cmd.Name + "." + string(r.Platform) + ".xml"
			}
			if _, dup := files[name]; dup {
				return nil, fmt.Errorf("replyfixture: command %q has two replies for file %s", cmd.Name, name)
			}
			if r.Root == nil {
				return nil, fmt.Errorf("replyfixture: %s: the reply tree has no root", name)
			}
			content, err := generateReply(r.Root)
			if err != nil {
				return nil, fmt.Errorf("replyfixture: %s: %w", name, err)
			}
			files[name] = content
		}
	}
	return files, nil
}

// gen holds the per-file counters that make values unique and deterministic.
type gen struct {
	buf      bytes.Buffer
	counter  int                        // the next unique number
	booleans int                        // the next boolean form
	seen     map[*catalog.ReplyNode]int // occurrences of each node so far
}

func generateReply(root *catalog.ReplyNode) ([]byte, error) {
	g := &gen{counter: 1, seen: map[*catalog.ReplyNode]int{}}
	g.buf.WriteString(envelopeHead)
	if err := g.element(root, 0); err != nil {
		return nil, err
	}
	g.buf.WriteString(envelopeTail)
	for i, b := range g.buf.Bytes() {
		if b > maxASCII {
			return nil, fmt.Errorf("non-ASCII byte at offset %d: write the value as plain ASCII", i)
		}
	}
	return g.buf.Bytes(), nil
}

// element writes n, twice when it is a row with an own label at one of the first doubledRowLevels levels of them.
func (g *gen) element(n *catalog.ReplyNode, rowLevel int) error {
	copies := 1
	if n.Row && ownLabel(n) {
		rowLevel++
		if rowLevel <= doubledRowLevels {
			copies = rowCopies
		}
	}
	for range copies {
		if err := g.one(n, rowLevel); err != nil {
			return err
		}
	}
	return nil
}

func (g *gen) one(n *catalog.ReplyNode, rowLevel int) error {
	if n.Name == "" {
		return fmt.Errorf("a reply node under %q has no name", n.Path())
	}
	occurrence := g.seen[n]
	g.seen[n] = occurrence + 1
	g.buf.WriteString("<" + n.Name + ">")
	switch {
	case n.Leaf != "":
		if len(n.Children) > 0 {
			return fmt.Errorf("%s: a %s leaf has children", n.Path(), n.Leaf)
		}
		if err := g.leaf(n, occurrence); err != nil {
			return fmt.Errorf("%s: %w", n.Path(), err)
		}
	default:
		if err := g.children(n, rowLevel); err != nil {
			return err
		}
	}
	g.buf.WriteString("</" + n.Name + ">")
	return nil
}

// children writes the children of n in catalog order. When some of them take a sibling label from another, the
// sources and the rows that use them are written rowCopies times in turn, each time with new values.
func (g *gen) children(n *catalog.ReplyNode, rowLevel int) error {
	group := map[*catalog.ReplyNode]bool{}
	for _, c := range n.Children {
		for _, l := range c.Labels {
			if l.Role != catalog.SiblingLabel {
				continue
			}
			group[c] = true
			for _, src := range n.Children {
				if slices.Contains(l.From, src.Name) {
					group[src] = true
				}
			}
		}
	}
	rounds := 1
	if len(group) > 0 {
		rounds = rowCopies
	}
	for round := range rounds {
		for _, c := range n.Children {
			if round > 0 && !group[c] {
				continue
			}
			if err := g.element(c, rowLevel); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownLabel reports whether n declares a label whose value comes from its own subtree: key, scope or attr.
func ownLabel(n *catalog.ReplyNode) bool {
	return slices.ContainsFunc(n.Labels, func(l catalog.Label) bool {
		return l.Role == catalog.KeyLabel || l.Role == catalog.ScopeLabel || l.Role == catalog.AttrLabel
	})
}

// next returns the next unique number of the file.
func (g *gen) next() int {
	k := g.counter
	g.counter++
	return k
}

func (g *gen) leaf(n *catalog.ReplyNode, occurrence int) error {
	if m := n.Metric; m != nil && len(m.States) > 0 {
		g.next()
		return g.text(m.States[occurrence%len(m.States)].Text)
	}
	switch n.Leaf {
	case catalog.Number:
		spec, ok := numberSpecFor(n.XSDType)
		if !ok {
			return fmt.Errorf("unknown numeric type %q: add it to numberSpecFor", n.XSDType)
		}
		g.buf.WriteString(numberText(spec, g.next()))
	case catalog.Boolean:
		forms := booleanForms(n.XSDType)
		g.next()
		g.buf.WriteString(forms[g.booleans%len(forms)])
		g.booleans++
	case catalog.Uptime:
		g.uptime(g.next())
	case catalog.Text:
		return g.text(plainText(n, g.next(), occurrence))
	default:
		return fmt.Errorf("unknown leaf kind %q", n.Leaf)
	}
	return nil
}

// text writes s with XML escaping.
func (g *gen) text(s string) error {
	return xml.EscapeText(&g.buf, []byte(s))
}

// numberText returns the k-th unique number in the range of spec, with a fractional part for decimal types. A type
// whose range is smaller than the number of leaves wraps around and repeats values.
func numberText(spec numberSpec, k int) string {
	v := int64(k)
	if v < spec.min {
		v = spec.min
	}
	if v > spec.max {
		v = spec.min + (int64(k)-1)%(spec.max-spec.min+1)
	}
	if spec.decimal {
		return strconv.FormatInt(v, 10) + ".5"
	}
	return strconv.FormatInt(v, 10)
}

// uptime writes the children of an uptime-type element; the days are unique and total-secs matches them.
func (g *gen) uptime(days int) {
	total := days*secsPerDay + uptimeHours*secsPerHour + uptimeMinutes*secsPerMinute + uptimeSeconds
	fmt.Fprintf(&g.buf, "<days>%d</days><hours>%d</hours><mins>%d</mins><secs>%d</secs><total-secs>%d</total-secs>",
		days, uptimeHours, uptimeMinutes, uptimeSeconds, total)
}

// plainText is the value of a text leaf with no state mapping: a value of its enumeration, a date or time of its
// type, or a unique word built from the element name.
func plainText(n *catalog.ReplyNode, k, occurrence int) string {
	if vals := enumValues(n.XSDType); vals != nil {
		return vals[occurrence%len(vals)]
	}
	switch n.XSDType {
	case "xs:dateTime":
		return timeBase.Add(time.Duration(k%secsPerDayMax) * time.Second).Format(time.RFC3339)
	case "xs:time":
		return timeBase.Add(time.Duration(k%secsPerDay) * time.Second).Format("15:04:05")
	}
	return n.Name + "-" + strconv.Itoa(k)
}
