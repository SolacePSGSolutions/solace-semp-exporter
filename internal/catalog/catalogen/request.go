package catalogen

import (
	"fmt"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

const (
	keywordType       = "keywordType" // the request schemas' empty complex type for keywords
	rpcElement        = "rpc"
	showElement       = "show"
	sempVersionAttr   = "semp-version"
	builtinTypePrefix = "xs:"
)

// requestSchema is the show part of one request schema.
type requestSchema struct {
	doc      *schemaDoc
	version  string                          // default of the rpc element's semp-version attribute
	order    []string                        // command names in schema order
	commands map[string]*catalog.GrammarNode // command name -> grammar root (the command keyword)
	types    map[string]*catalog.ValueType
}

// buildRequest extracts the show commands' grammars from a request schema.
func buildRequest(doc *schemaDoc) (*requestSchema, error) {
	rpc, err := doc.topElement(rpcElement)
	if err != nil {
		return nil, err
	}
	rs := &requestSchema{doc: doc, commands: map[string]*catalog.GrammarNode{}, types: map[string]*catalog.ValueType{}}
	if ct := rpc.child("complexType"); ct != nil {
		for _, a := range ct.kids {
			if a.tag == "attribute" && a.attr("name") == sempVersionAttr {
				rs.version = a.attr("default")
			}
		}
	}
	if rs.version == "" {
		return nil, fmt.Errorf("%s: element rpc has no %s attribute default; cannot record the schema version",
			doc.where(rpc), sempVersionAttr)
	}
	show, err := doc.childElement(rpc, showElement)
	if err != nil {
		return nil, err
	}
	for _, cmd := range contentElements(show) {
		n, err := rs.element(cmd, nil)
		if err != nil {
			return nil, err
		}
		if _, dup := rs.commands[n.Name]; dup {
			return nil, fmt.Errorf("%s: show command %q is declared twice", doc.where(cmd), n.Name)
		}
		rs.order = append(rs.order, n.Name)
		rs.commands[n.Name] = n
	}
	return rs, nil
}

// element converts one element declaration into a keyword or param node.
func (rs *requestSchema) element(x *xnode, path []string) (*catalog.GrammarNode, error) {
	name := x.attr("name")
	if name == "" {
		return nil, fmt.Errorf("%s: element without a name (refs are not supported)", rs.doc.where(x))
	}
	path = append(path, name)
	lo, hi, err := occurs(x)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", rs.doc.where(x), strings.Join(path, "/"), err)
	}
	n := &catalog.GrammarNode{Name: name, Min: lo, Max: hi, Policy: catalog.Policy{Class: catalog.Open}}
	typ, ct := x.attr("type"), x.child("complexType")
	switch {
	case typ == keywordType || (typ == "" && ct == nil && x.child("simpleType") == nil):
		n.Kind = catalog.Keyword
	case typ != "":
		n.Kind = catalog.Param
		if n.Type, err = rs.valueType(typ, x); err != nil {
			return nil, err
		}
	case ct != nil:
		n.Kind = catalog.Keyword
		if n.Children, err = rs.particles(ct, path); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%s: %s: anonymous simple types are not supported; name the type in the schema or extend tools/catalogen",
			rs.doc.where(x), strings.Join(path, "/"))
	}
	return n, nil
}

// particles converts the content model below x.
func (rs *requestSchema) particles(x *xnode, path []string) ([]*catalog.GrammarNode, error) {
	var out []*catalog.GrammarNode
	for _, k := range x.kids {
		switch k.tag {
		case "sequence", "choice":
			lo, hi, err := occurs(k)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", rs.doc.where(k), strings.Join(path, "/"), err)
			}
			g := &catalog.GrammarNode{Kind: catalog.Sequence, Min: lo, Max: hi}
			if k.tag == "choice" {
				g.Kind = catalog.Choice
			}
			if g.Children, err = rs.particles(k, path); err != nil {
				return nil, err
			}
			out = append(out, g)
		case "element":
			n, err := rs.element(k, path)
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		case "annotation":
		case "attribute", "anyAttribute":
			return nil, fmt.Errorf("%s: %s: attribute %q on a show request element: attributes are not supported; extend tools/catalogen",
				rs.doc.where(k), strings.Join(path, "/"), k.attr("name"))
		default:
			return nil, fmt.Errorf("%s: %s: unsupported request schema construct <xs:%s>; extend tools/catalogen",
				rs.doc.where(k), strings.Join(path, "/"), k.tag)
		}
	}
	return out, nil
}

// valueType resolves a parameter's type, translating a named simple type once.
func (rs *requestSchema) valueType(name string, at *xnode) (*catalog.ValueType, error) {
	if t, ok := rs.types[name]; ok {
		return t, nil
	}
	if strings.HasPrefix(name, builtinTypePrefix) {
		t := &catalog.ValueType{Name: name, Base: name}
		rs.types[name] = t
		return t, nil
	}
	st, ok := rs.doc.simple[name]
	if !ok {
		return nil, fmt.Errorf("%s: element %q has unknown type %q", rs.doc.where(at), at.attr("name"), name)
	}
	res := st.child("restriction")
	if res == nil {
		return nil, fmt.Errorf("%s: simple type %s is not a restriction; extend tools/catalogen", rs.doc.where(st), name)
	}
	t := &catalog.ValueType{Name: name, Base: res.attr("base")}
	var patterns []string
	for _, f := range res.kids {
		v := f.attr("value")
		switch f.tag {
		case "minLength", "maxLength", "length":
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("%s: simple type %s: %s %q: %w", rs.doc.where(f), name, f.tag, v, err)
			}
			if f.tag != "maxLength" {
				t.MinLength = &n
			}
			if f.tag != "minLength" {
				t.MaxLength = &n
			}
		case "minInclusive":
			t.MinInclusive = v
		case "maxInclusive":
			t.MaxInclusive = v
		case "enumeration":
			t.Enum = append(t.Enum, v)
		case "pattern":
			patterns = append(patterns, v)
		case "annotation":
		default:
			return nil, fmt.Errorf("%s: simple type %s: unsupported facet <xs:%s>; extend tools/catalogen",
				rs.doc.where(f), name, f.tag)
		}
	}
	if len(patterns) > 0 {
		re, err := translatePattern(patterns)
		if err != nil {
			return nil, fmt.Errorf("%s: simple type %s: %w; rewrite the pattern or extend tools/catalogen", rs.doc.where(st), name, err)
		}
		t.Pattern, t.XSDPattern = re, strings.Join(patterns, "|")
	}
	rs.types[name] = t
	return t, nil
}
