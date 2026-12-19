package catalogen

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"solace_semp_exporter/internal/catalog"
)

// xnode is one element of a parsed XSD document.
type xnode struct {
	tag   string // local name: schema, element, sequence, choice, complexType, ...
	attrs map[string]string
	kids  []*xnode
	line  int
}

func (x *xnode) attr(name string) string {
	return x.attrs[name]
}

// child returns the first child with the given tag, or nil.
func (x *xnode) child(tag string) *xnode {
	for _, k := range x.kids {
		if k.tag == tag {
			return k
		}
	}
	return nil
}

// schemaDoc is one parsed XSD file with its named types.
type schemaDoc struct {
	file    string
	root    *xnode
	complex map[string]*xnode
	simple  map[string]*xnode
}

// where names a schema position for error messages.
func (s *schemaDoc) where(x *xnode) string {
	return fmt.Sprintf("%s:%d", s.file, x.line)
}

func loadSchema(dir, file string) (*schemaDoc, error) {
	data, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // schema files named by the generator's options
	if err != nil {
		return nil, fmt.Errorf("read schema: %w", err)
	}
	return newSchemaDoc(file, data)
}

// newSchemaDoc parses an XSD document and indexes its top-level named types.
func newSchemaDoc(file string, data []byte) (*schemaDoc, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []*xnode
	var root *xnode
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: parse XML: %w", file, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			line, _ := dec.InputPos()
			n := &xnode{tag: t.Name.Local, attrs: map[string]string{}, line: line}
			for _, a := range t.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.kids = append(parent.kids, n)
			} else {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	if root == nil || root.tag != "schema" {
		return nil, fmt.Errorf("%s: not an XML schema (no xs:schema root element)", file)
	}
	doc := &schemaDoc{file: file, root: root, complex: map[string]*xnode{}, simple: map[string]*xnode{}}
	for _, k := range root.kids {
		switch k.tag {
		case "complexType":
			doc.complex[k.attr("name")] = k
		case "simpleType":
			doc.simple[k.attr("name")] = k
		}
	}
	return doc, nil
}

// topElement returns the top-level element declaration called name.
func (s *schemaDoc) topElement(name string) (*xnode, error) {
	for _, k := range s.root.kids {
		if k.tag == "element" && k.attr("name") == name {
			return k, nil
		}
	}
	return nil, fmt.Errorf("%s: no top-level element %q; is this the right schema file?", s.file, name)
}

// contentElements returns the element declarations of x's content model, descending through complexType and the
// sequence, choice and all compositors but not into nested elements.
func contentElements(x *xnode) []*xnode {
	var out []*xnode
	for _, k := range x.kids {
		switch k.tag {
		case "element":
			out = append(out, k)
		case "complexType", "sequence", "choice", "all":
			out = append(out, contentElements(k)...)
		}
	}
	return out
}

// childElement returns the element called name in x's content model.
func (s *schemaDoc) childElement(x *xnode, name string) (*xnode, error) {
	for _, e := range contentElements(x) {
		if e.attr("name") == name {
			return e, nil
		}
	}
	return nil, fmt.Errorf("%s: element %q has no child element %q", s.where(x), x.attr("name"), name)
}

// occurs returns the minOccurs and maxOccurs of a particle; max is -1 for unbounded.
func occurs(x *xnode) (lo, hi int, err error) {
	lo, hi = 1, 1
	if v := x.attr("minOccurs"); v != "" {
		if lo, err = strconv.Atoi(v); err != nil {
			return 0, 0, fmt.Errorf("minOccurs %q: %w", v, err)
		}
	}
	switch v := x.attr("maxOccurs"); v {
	case "":
	case "unbounded":
		hi = -1
	default:
		if hi, err = strconv.Atoi(v); err != nil {
			return 0, 0, fmt.Errorf("maxOccurs %q: %w", v, err)
		}
	}
	return lo, hi, nil
}

// repeats reports whether a particle may occur more than once; a malformed minOccurs or maxOccurs is an error.
func repeats(x *xnode) (bool, error) {
	_, hi, err := occurs(x)
	return hi == catalog.Unbounded || hi > 1, err
}
