package catalogen

import (
	"fmt"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

const (
	replyElement = "rpc-reply"
	uptimeType   = "uptime-type" // days, hours, mins, secs: emitted as one value in seconds
	schemaVerAt  = "version"
)

// maxTypeDepth bounds the walk up a chain of restrictions of named simple types.
const maxTypeDepth = 16

const uptimeTotal = "total-secs" // the optional fifth child of uptime-type

// uptimeParts are the children of uptime-type; an anonymous complex type with exactly these children (total-secs is
// optional) is an uptime as well.
func uptimeParts() []string { return []string{"days", "hours", "mins", "secs"} }

// replySchema is the show part of one reply schema.
type replySchema struct {
	doc      *schemaDoc
	version  string
	commands map[string]*catalog.ReplyNode
	// branch numbers each direct child of a command element by the alternative of the command's top-level choice
	// it belongs to; a command whose content is not a single choice has one branch, 0.
	branch map[*catalog.ReplyNode]int
	choice map[*catalog.ReplyNode]bool // command roots whose content is a single choice
}

// buildReply extracts the show commands' reply trees from a reply schema.
func buildReply(doc *schemaDoc) (*replySchema, error) {
	rs := &replySchema{doc: doc, version: doc.root.attr(schemaVerAt), commands: map[string]*catalog.ReplyNode{},
		branch: map[*catalog.ReplyNode]int{}, choice: map[*catalog.ReplyNode]bool{}}
	if rs.version == "" {
		return nil, fmt.Errorf("%s: the schema element has no version attribute; cannot record the schema version",
			doc.where(doc.root))
	}
	top, err := doc.topElement(replyElement)
	if err != nil {
		return nil, err
	}
	rpc, err := doc.childElement(top, rpcElement)
	if err != nil {
		return nil, err
	}
	show, err := doc.childElement(rpc, showElement)
	if err != nil {
		return nil, err
	}
	for _, x := range contentElements(show) {
		n, err := rs.element(x, false, nil, nil)
		if err != nil {
			return nil, err
		}
		if _, dup := rs.commands[n.Name]; dup {
			return nil, fmt.Errorf("%s: show command %q is declared twice", doc.where(x), n.Name)
		}
		rs.commands[n.Name] = n
		rs.numberBranches(x, n)
	}
	return rs, nil
}

// numberBranches records which top-level choice alternative each child of a command belongs to.
func (rs *replySchema) numberBranches(x *xnode, n *catalog.ReplyNode) {
	ct := x.child("complexType")
	if t := x.attr("type"); t != "" {
		ct = rs.doc.complex[t]
	}
	var particles []*xnode
	if ct != nil {
		for _, k := range ct.kids {
			if k.tag == "sequence" || k.tag == "choice" || k.tag == "all" || k.tag == "element" {
				particles = append(particles, k)
			}
		}
	}
	for _, c := range n.Children {
		rs.branch[c] = 0
	}
	if len(particles) != 1 || particles[0].tag != "choice" {
		return
	}
	rs.choice[n] = true
	for i, alt := range particles[0].kids {
		names := map[string]bool{}
		if alt.tag == "element" {
			names[alt.attr("name")] = true
		} else {
			for _, e := range contentElements(alt) {
				names[e.attr("name")] = true
			}
		}
		for _, c := range n.Children {
			if names[c.Name] {
				rs.branch[c] = i
			}
		}
	}
}

// element converts one element declaration; rep says an enclosing compositor repeats.
func (rs *replySchema) element(x *xnode, rep bool, path, types []string) (*catalog.ReplyNode, error) {
	name := x.attr("name")
	if name == "" {
		return nil, fmt.Errorf("%s: element without a name (refs are not supported)", rs.doc.where(x))
	}
	path = append(path, name)
	many, err := repeats(x)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", rs.doc.where(x), strings.Join(path, "/"), err)
	}
	n := &catalog.ReplyNode{Name: name, Row: rep || many}
	typ := x.attr("type")
	switch {
	case typ == uptimeType:
		n.Leaf, n.XSDType = catalog.Uptime, typ
	case typ != "":
		kind, ok, err := rs.simpleKind(typ)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", rs.doc.where(x), strings.Join(path, "/"), err)
		}
		if ok {
			n.Leaf, n.XSDType = kind, typ
			n.Enum = rs.enumOf(kind, rs.doc.simple[typ])
			break
		}
		ct, ok := rs.doc.complex[typ]
		if !ok {
			return nil, fmt.Errorf("%s: %s has unknown type %q", rs.doc.where(x), strings.Join(path, "/"), typ)
		}
		for _, t := range types {
			if t == typ {
				return nil, fmt.Errorf("%s: %s: type %q contains itself; recursive types are not supported",
					rs.doc.where(x), strings.Join(path, "/"), typ)
			}
		}
		if err := rs.content(ct, n, false, path, append(types, typ)); err != nil {
			return nil, err
		}
	case x.child("complexType") != nil && isUptimeShape(x.child("complexType")):
		n.Leaf, n.XSDType = catalog.Uptime, uptimeType
	case x.child("complexType") != nil:
		if err := rs.content(x.child("complexType"), n, false, path, types); err != nil {
			return nil, err
		}
	case x.child("simpleType") != nil:
		if n.Leaf, n.XSDType, err = rs.anonymousKind(x.child("simpleType")); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", rs.doc.where(x), strings.Join(path, "/"), err)
		}
		n.Enum = rs.enumOf(n.Leaf, x.child("simpleType"))
	default:
		n.Leaf, n.XSDType = catalog.Text, "xs:anyType"
	}
	return n, nil
}

// content adds the elements of a content model to n.
func (rs *replySchema) content(x *xnode, n *catalog.ReplyNode, rep bool, path, types []string) error {
	for _, k := range x.kids {
		switch k.tag {
		case "sequence", "all", "choice":
			many, err := repeats(k)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", rs.doc.where(k), strings.Join(path, "/"), err)
			}
			if many && k.tag == "choice" && len(childTags(k, "element")) > 1 {
				// An unbounded choice of several elements is the "any order" idiom: its leaves occur once each,
				// its complex alternatives are repeated rows.
				if err := rs.anyOrder(k, n, rep, path, types); err != nil {
					return err
				}
				continue
			}
			if err := rs.content(k, n, rep || many, path, types); err != nil {
				return err
			}
		case "element":
			c, err := rs.element(k, rep, path, types)
			if err != nil {
				return err
			}
			if err := rs.addChild(n, c, k, path); err != nil {
				return err
			}
		case "simpleContent":
			// Only the element's text is a value; attributes of simple content are not read (today only the type
			// of an acl-profile exception, a repeated text leaf that gives no metric).
			base := ""
			if d := k.child("extension"); d != nil {
				base = d.attr("base")
			} else if d := k.child("restriction"); d != nil {
				base = d.attr("base")
			}
			kind, ok, err := rs.simpleKind(base)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", rs.doc.where(k), strings.Join(path, "/"), err)
			}
			if !ok {
				return fmt.Errorf("%s: %s: simple content of unknown type %q", rs.doc.where(k), strings.Join(path, "/"), base)
			}
			n.Leaf, n.XSDType = kind, base
			n.Enum = rs.enumOf(kind, rs.doc.simple[base])
		case "complexContent":
			ext := k.child("extension")
			if ext == nil {
				return fmt.Errorf("%s: %s: complex content restriction is not supported; extend tools/catalogen",
					rs.doc.where(k), strings.Join(path, "/"))
			}
			base, ok := rs.doc.complex[ext.attr("base")]
			if !ok {
				return fmt.Errorf("%s: %s: extension of unknown type %q", rs.doc.where(k), strings.Join(path, "/"), ext.attr("base"))
			}
			if err := rs.content(base, n, rep, path, types); err != nil {
				return err
			}
			if err := rs.content(ext, n, rep, path, types); err != nil {
				return err
			}
		case "annotation", "any":
		case "attribute", "anyAttribute":
			return fmt.Errorf("%s: %s: attribute %q on a show reply element: attributes are not read, so its value would be lost; extend tools/catalogen",
				rs.doc.where(k), strings.Join(path, "/"), k.attr("name"))
		default:
			return fmt.Errorf("%s: %s: unsupported reply schema construct <xs:%s>; extend tools/catalogen",
				rs.doc.where(k), strings.Join(path, "/"), k.tag)
		}
	}
	return nil
}

func (rs *replySchema) anyOrder(k *xnode, n *catalog.ReplyNode, rep bool, path, types []string) error {
	for _, alt := range k.kids {
		if alt.tag != "element" {
			if err := rs.content(&xnode{tag: "group", kids: []*xnode{alt}}, n, true, path, types); err != nil {
				return err
			}
			continue
		}
		c, err := rs.element(alt, rep, path, types)
		if err != nil {
			return err
		}
		if c.Leaf == "" {
			c.Row = true
		}
		if err := rs.addChild(n, c, alt, path); err != nil {
			return err
		}
	}
	return nil
}

func (rs *replySchema) addChild(n, c *catalog.ReplyNode, at *xnode, path []string) error {
	if n.Child(c.Name) != nil {
		return fmt.Errorf("%s: %s declares child element %q twice; the generator cannot tell them apart",
			rs.doc.where(at), strings.Join(path, "/"), c.Name)
	}
	c.Parent = n
	n.Children = append(n.Children, c)
	return nil
}

func childTags(x *xnode, tag string) []*xnode {
	var out []*xnode
	for _, k := range x.kids {
		if k.tag == tag {
			out = append(out, k)
		}
	}
	return out
}

// simpleKind classifies a simple type; ok is false for complex types.
func (rs *replySchema) simpleKind(typ string) (catalog.LeafKind, bool, error) {
	if strings.HasPrefix(typ, builtinTypePrefix) {
		return builtinKind(typ), true, nil
	}
	st, ok := rs.doc.simple[typ]
	if !ok {
		return "", false, nil
	}
	kind, _, err := rs.anonymousKind(st)
	return kind, true, err
}

// anonymousKind classifies a simpleType node: a restriction takes its base's kind, except that a string enumeration
// of exactly yes and no is a boolean; unions and lists are text. A restriction of an unknown base is an error.
func (rs *replySchema) anonymousKind(st *xnode) (catalog.LeafKind, string, error) {
	res := st.child("restriction")
	if res == nil {
		return catalog.Text, "union", nil
	}
	base := res.attr("base")
	kind, ok, err := rs.simpleKind(base)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("%s: simple type restricts unknown base %q; declare it or extend tools/catalogen",
			rs.doc.where(res), base)
	}
	if kind == catalog.Text && isYesNo(childTags(res, "enumeration")) {
		kind = catalog.Boolean
	}
	if name := st.attr("name"); name != "" {
		return kind, name, nil
	}
	return kind, base, nil
}

// enumOf returns the enumeration values of a text leaf's simple type in schema order, following a restriction of a
// named type that has none of its own; nil for any other kind (a yes/no enumeration is a boolean) or a type without
// enumerations. st is nil for a built-in type.
func (rs *replySchema) enumOf(kind catalog.LeafKind, st *xnode) []string {
	if kind != catalog.Text {
		return nil
	}
	for depth := 0; st != nil && depth < maxTypeDepth; depth++ {
		res := st.child("restriction")
		if res == nil {
			return nil
		}
		var vals []string
		for _, e := range childTags(res, "enumeration") {
			vals = append(vals, e.attr("value"))
		}
		if len(vals) > 0 {
			return vals
		}
		st = rs.doc.simple[res.attr("base")]
	}
	return nil
}

// isUptimeShape reports whether a complex type has exactly the children of uptime-type, none of them repeated.
func isUptimeShape(ct *xnode) bool {
	names := map[string]bool{}
	for _, e := range contentElements(ct) {
		if many, err := repeats(e); err != nil || many || e.child("complexType") != nil {
			return false
		}
		names[e.attr("name")] = true
	}
	delete(names, uptimeTotal)
	parts := uptimeParts()
	if len(names) != len(parts) {
		return false
	}
	for _, p := range parts {
		if !names[p] {
			return false
		}
	}
	return true
}

func isYesNo(enum []*xnode) bool {
	seen := map[string]bool{}
	for _, e := range enum {
		seen[strings.ToLower(e.attr("value"))] = true
	}
	return len(seen) == 2 && seen["yes"] && seen["no"]
}

// builtinKind classifies an XSD built-in type.
func builtinKind(typ string) catalog.LeafKind {
	switch strings.TrimPrefix(typ, builtinTypePrefix) {
	case "byte", "short", "int", "long", "integer", "decimal", "float", "double", "unsignedByte", "unsignedShort",
		"unsignedInt", "unsignedLong", "nonNegativeInteger", "positiveInteger", "negativeInteger", "nonPositiveInteger":
		return catalog.Number
	case "boolean":
		return catalog.Boolean
	}
	return catalog.Text
}
