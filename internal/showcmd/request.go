package showcmd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// SEMP v1 request envelope.
const (
	rpcElement  = "rpc"
	showElement = "show"
)

// Request is a resolved show value: every element in schema order, defaults filled in, policy and values checked.
// It is immutable; one Request may be built concurrently.
type Request struct {
	command   string
	platform  catalog.Platform
	root      *catalog.GrammarNode // the command's grammar, for more-cookie follow-ups
	elems     []*element
	canonical string
	form      string
}

func newRequest(cmd *catalog.Command, g *catalog.Grammar, p catalog.Platform, elems []*element) *Request {
	canon, form := canonical(cmd.Name, elems)
	return &Request{command: cmd.Name, platform: p, root: g.Root, elems: elems, canonical: canon, form: form}
}

// Form returns the request's command and keywords in schema order, joined with ':' (queue:stats): the canonical form
// without its parameters. It is what a legacy target's form is matched against.
func (r *Request) Form() string {
	return r.form
}

// Command returns the show command.
func (r *Request) Command() string {
	return r.command
}

// Platform returns the broker platform the request was resolved for.
func (r *Request) Platform() catalog.Platform {
	return r.platform
}

// Canonical returns the canonical form of the show value: the command and its keywords in schema order, then every
// parameter by name in schema order, defaults included; a keyword that introduces one parameter is written
// keyword=value. Two show values that resolve to the same RPC have the same canonical form, and Parse plus Resolve of
// the canonical form give that RPC again. It labels the request's status series.
func (r *Request) Canonical() string {
	return r.canonical
}

// Paged reports whether the engine pages the request: its grammar branch has a count/num-elements spot.
func (r *Request) Paged() bool {
	paged := false
	walkElements(r.elems, func(e *element) { paged = paged || e.paging })
	return paged
}

// canonical renders the canonical form of a command and its elements, paging spots left out, and its form: the same
// without the parameters.
func canonical(command string, elems []*element) (canon, form string) {
	var b strings.Builder
	b.WriteString(command)
	var parts []string
	var walk func(es []*element)
	walk = func(es []*element) {
		for i := 0; i < len(es); i++ {
			e := es[i]
			switch {
			case e.paging:
			case e.introduces != nil && i+1 < len(es) && es[i+1].node == e.introduces:
				parts = append(parts, e.node.Name+string(nameSep)+escapeValue(es[i+1].value, false))
				i++
			case e.node.Kind == catalog.Keyword:
				b.WriteByte(keywordSep)
				b.WriteString(e.node.Name)
				walk(e.children)
			default:
				parts = append(parts, e.node.Name+string(nameSep)+escapeValue(e.value, false))
			}
		}
	}
	walk(elems)
	form = b.String()
	writeParts(&b, parts)
	return b.String(), form
}

// RPC builds the SEMP v1 request <rpc><show><command>...</command></show></rpc>. Where the resolved branch has a
// paging spot, the engine adds count and num-elements (or num-elements alone) with pageSize in their schema position.
// Every name and value goes through the XML token writer; nothing is interpolated.
func (r *Request) RPC(pageSize int) ([]byte, error) {
	w := &tokenWriter{}
	w.start(rpcElement)
	w.start(showElement)
	w.start(r.command)
	if err := writeElements(w, r.elems, pageSize); err != nil {
		return nil, fmt.Errorf("show %s: %w", r.command, err)
	}
	w.end()
	w.end()
	w.end()
	return w.result()
}

func writeElements(w *tokenWriter, es []*element, pageSize int) error {
	for _, e := range es {
		switch {
		case e.paging:
			if err := writePaging(w, e.node, pageSize); err != nil {
				return err
			}
		case e.node.Kind == catalog.Param:
			w.start(e.node.Name)
			w.text(e.value)
			w.end()
		default:
			w.start(e.node.Name)
			if err := writeElements(w, e.children, pageSize); err != nil {
				return err
			}
			w.end()
		}
	}
	return nil
}

// writePaging writes the count keyword and the num-elements page size of a paging sequence in schema order.
func writePaging(w *tokenWriter, seq *catalog.GrammarNode, pageSize int) error {
	for _, c := range seq.Children {
		switch {
		case c.Kind == catalog.Keyword && c.Name == pagingCount:
			w.start(c.Name)
			w.end()
		case c.Kind == catalog.Param && c.Name == pagingNumElements:
			size := strconv.Itoa(pageSize)
			if err := checkValue(c.Type, size); err != nil {
				return fmt.Errorf("page size %d does not fit %s (%s): %w; fix the configured page size", pageSize,
					c.Name, c.Type.Name, err)
			}
			w.start(c.Name)
			w.text(size)
			w.end()
		}
	}
	return nil
}

// tokenWriter serializes XML tokens: element names are checked, text and attribute values are escaped with
// encoding/xml, and an element without content is written <name/>. The first error sticks.
type tokenWriter struct {
	buf     bytes.Buffer
	open    []string
	pending bool // a start tag is written up to its attributes and not yet closed
	err     error
}

func (w *tokenWriter) token(t xml.Token) {
	if w.err != nil {
		return
	}
	switch t := t.(type) {
	case xml.StartElement:
		w.closePending(">")
		if !validXMLName(t.Name) {
			w.err = fmt.Errorf("element name %q is not a plain XML name", t.Name.Local)
			return
		}
		w.buf.WriteString("<" + t.Name.Local)
		for _, a := range t.Attr {
			if !validXMLName(a.Name) {
				w.err = fmt.Errorf("attribute name %q is not a plain XML name", a.Name.Local)
				return
			}
			w.buf.WriteString(" " + a.Name.Local + `="`)
			w.escape(a.Value)
			w.buf.WriteString(`"`)
		}
		w.open = append(w.open, t.Name.Local)
		w.pending = true
	case xml.EndElement:
		if len(w.open) == 0 || w.open[len(w.open)-1] != t.Name.Local {
			w.err = fmt.Errorf("end element %q does not close the open element", t.Name.Local)
			return
		}
		w.open = w.open[:len(w.open)-1]
		if w.pending {
			w.closePending("/>")
			return
		}
		w.buf.WriteString("</" + t.Name.Local + ">")
	case xml.CharData:
		if len(t) == 0 {
			return
		}
		if len(w.open) == 0 {
			w.err = fmt.Errorf("text outside an element")
			return
		}
		w.closePending(">")
		w.escape(string(t))
	default:
		w.err = fmt.Errorf("unsupported XML token %T", t)
	}
}

func (w *tokenWriter) closePending(s string) {
	if w.pending {
		w.buf.WriteString(s)
		w.pending = false
	}
}

func (w *tokenWriter) escape(s string) {
	if err := xml.EscapeText(&w.buf, []byte(s)); err != nil && w.err == nil {
		w.err = fmt.Errorf("escape text: %w", err)
	}
}

func (w *tokenWriter) start(name string, attrs ...xml.Attr) {
	w.token(xml.StartElement{Name: xml.Name{Local: name}, Attr: attrs})
}

func (w *tokenWriter) end() {
	name := ""
	if len(w.open) > 0 {
		name = w.open[len(w.open)-1]
	}
	w.token(xml.EndElement{Name: xml.Name{Local: name}})
}

func (w *tokenWriter) text(s string) {
	w.token(xml.CharData(s))
}

// result returns the document, or the first error, or an error if an element is still open.
func (w *tokenWriter) result() ([]byte, error) {
	if w.err == nil && len(w.open) > 0 {
		w.err = fmt.Errorf("element %q is not closed", w.open[len(w.open)-1])
	}
	if w.err != nil {
		return nil, fmt.Errorf("write RPC: %w", w.err)
	}
	return w.buf.Bytes(), nil
}

// validXMLName reports whether n is a name without namespace of the ASCII subset of XML names that SEMP uses.
func validXMLName(n xml.Name) bool {
	s := n.Local
	if n.Space != "" || s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		if !letter && (i == 0 || ((c < '0' || c > '9') && c != '-' && c != '.')) {
			return false
		}
	}
	return true
}
