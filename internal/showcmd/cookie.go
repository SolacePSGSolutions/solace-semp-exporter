package showcmd

import (
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// Limits of a more-cookie follow-up.
const (
	maxCookieBytes    = 64 << 10 // bytes of the <rpc> a broker returns in more-cookie
	maxCookieDepth    = 16       // element depth below rpc
	maxCookieElements = 256      // elements in one more-cookie
	sempVersionAttr   = "semp-version"
	commandDepth      = 2 // rpc/show/<command>
)

// ReasonPageLimit is the status reason of a command stopped by the page cap (maxPages) or by a repeated more-cookie.
const ReasonPageLimit = "page_limit"

// PageLimitError reports that paging was stopped: the broker had more pages than the cap allows, or it repeated a
// more-cookie (Repeated), which would loop forever. The command fails instead of looping.
type PageLimitError struct {
	Command  string
	MaxPages int  // the cap; 0 when there is none
	Repeated bool // the broker sent a more-cookie that this command had already followed
	Pages    int  // pages fetched when paging stopped
}

func (e *PageLimitError) Error() string {
	if e.Repeated {
		return fmt.Sprintf("show %s: the broker repeated a more-cookie after %d pages; stopped to avoid looping",
			e.Command, e.Pages)
	}
	return fmt.Sprintf("show %s: the broker has more than %d pages; raise maxPages or narrow the show value",
		e.Command, e.MaxPages)
}

// Reason returns the status reason, ReasonPageLimit.
func (e *PageLimitError) Reason() string {
	return ReasonPageLimit
}

// Pager follows the more-cookies of one request, enforces the page cap and stops on a repeated more-cookie. The page
// built with Request.RPC counts as the first one. A Pager serves one scrape and is not safe for concurrent use.
type Pager struct {
	req      *Request
	maxPages int // 0: no cap
	pages    int
	seen     map[[sha256.Size]byte]struct{} // digests of the follow-ups already handed out
}

// NewPager returns a pager for r. maxPages is the most pages one command may read: 0 sets no cap (SEMP v1 has no
// page limit, so the default follows the broker to the last page), a positive value caps it, a negative one is an
// error. With or without a cap, a more-cookie the command has followed before ends paging with a *PageLimitError.
func (r *Request) NewPager(maxPages int) (*Pager, error) {
	if maxPages < 0 {
		return nil, fmt.Errorf("show %s: maxPages %d: want 0 (no cap) or more", r.command, maxPages)
	}
	return &Pager{req: r, maxPages: maxPages, pages: 1, seen: map[[sha256.Size]byte]struct{}{}}, nil
}

// Next returns the RPC that fetches the page after the one whose reply carried moreCookie (the <rpc> inside
// more-cookie). It returns nil, nil when the cookie is empty, that reply being the last page. A cookie is checked
// first: a refused cookie is reported as such. A valid one that the command followed before (compared by the digest
// of its canonical follow-up, so a cycle of any length is caught) or that would exceed the cap gives a
// *PageLimitError.
func (p *Pager) Next(moreCookie string) ([]byte, error) {
	if strings.TrimSpace(moreCookie) == "" {
		return nil, nil
	}
	rpc, err := p.req.FollowUp(moreCookie)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(rpc)
	if _, dup := p.seen[digest]; dup {
		return nil, &PageLimitError{Command: p.req.command, MaxPages: p.maxPages, Repeated: true, Pages: p.pages}
	}
	if p.maxPages > 0 && p.pages >= p.maxPages {
		return nil, &PageLimitError{Command: p.req.command, MaxPages: p.maxPages, Pages: p.pages}
	}
	p.seen[digest] = struct{}{}
	p.pages++
	return rpc, nil
}

// cookieNode is one element of a parsed more-cookie.
type cookieNode struct {
	name     string
	attrs    []xml.Attr
	text     strings.Builder
	children []*cookieNode
}

// FollowUp turns the <rpc> a broker returned in more-cookie into the next request. The cookie must be
// rpc/show/<the request's command>, with no attribute other than semp-version on rpc, no mixed content, comments or
// processing instructions. Below the command it may differ from the request only by paging elements (policy.txt
// paging: count, num-elements and the cursors): every other element, with its value, must be the request's own, in
// the request's order, and every paging element must be one of the grammar at its position with a value of its type.
// A blocked or gated element, a changed keyword or value, or a missing one is refused. The cookie is re-serialized
// through the token writer, so nothing of it is copied verbatim.
func (r *Request) FollowUp(moreCookie string) ([]byte, error) {
	root, err := r.parseCookie(moreCookie)
	if err == nil {
		command := root.children[0].children[0]
		err = r.checkCookie(r.root, r.elems, command.children)
	}
	if err != nil {
		return nil, fmt.Errorf("show %s: refused more-cookie: %w", r.command, err)
	}
	w := &tokenWriter{}
	writeCookie(w, root)
	return w.result()
}

// checkCookie compares the children of a cookie element with the request elements want of the same scope (the
// command, or a keyword of the request). want is nil inside a paging keyword: then every child must be a paging
// element.
func (r *Request) checkCookie(scope *catalog.GrammarNode, want []*element, got []*cookieNode) error {
	var expect []*element
	for _, e := range want {
		if !e.paging {
			expect = append(expect, e)
		}
	}
	allowed := scopeElements(scope)
	j := 0
	for _, c := range got {
		if j < len(expect) && c.name == expect[j].node.Name {
			if err := r.sameElement(expect[j], c); err != nil {
				return err
			}
			j++
			continue
		}
		if err := r.pagingElement(allowed[c.name], c); err != nil {
			return err
		}
	}
	if j < len(expect) {
		return fmt.Errorf("the cookie leaves out <%s> of the request", expect[j].node.Name)
	}
	return nil
}

// sameElement checks that a cookie element repeats request element e: the same value, or the same keyword content.
func (r *Request) sameElement(e *element, c *cookieNode) error {
	if e.node.Kind == catalog.Param {
		if len(c.children) > 0 || c.text.String() != e.value {
			return fmt.Errorf("<%s> is %s in the cookie and %s in the request", c.name, quoteText(c.text.String()),
				quoteText(e.value))
		}
		return nil
	}
	if err := keywordText(c); err != nil {
		return err
	}
	return r.checkCookie(e.node, e.children, c.children)
}

// pagingElement accepts a cookie element that is not the request's only when every grammar node of that name at its
// position is a paging element (policy.txt paging), with a value of the node's type.
func (r *Request) pagingElement(nodes []*catalog.GrammarNode, c *cookieNode) error {
	if len(nodes) == 0 {
		return fmt.Errorf("element <%s> is not part of show %s here", c.name, r.command)
	}
	for _, n := range nodes {
		p := n.Policy
		switch {
		case p.Class == catalog.Blocked && p.Paging:
		case p.Class == catalog.Blocked:
			return fmt.Errorf("element <%s> is blocked: %s", c.name, p.Reason)
		case p.Class == catalog.Gated:
			return fmt.Errorf("element <%s> is gated (%s) and not part of the request", c.name, p.Reason)
		default:
			return fmt.Errorf("element <%s> is not part of the request", c.name)
		}
	}
	n := nodes[0]
	if n.Kind == catalog.Keyword {
		if err := keywordText(c); err != nil {
			return err
		}
		return r.checkCookie(n, nil, c.children)
	}
	if len(c.children) > 0 {
		return fmt.Errorf("paging element <%s> holds elements; it takes a value", c.name)
	}
	var cause error
	for _, n := range nodes {
		if cause = checkValue(n.Type, c.text.String()); cause == nil {
			return nil
		}
	}
	return fmt.Errorf("paging element <%s> = %s: %w", c.name, quoteText(c.text.String()), cause)
}

// keywordText requires a keyword element to hold no text; whitespace around its children is dropped.
func keywordText(c *cookieNode) error {
	if strings.TrimSpace(c.text.String()) != "" {
		return fmt.Errorf("keyword <%s> holds text %s", c.name, quoteText(c.text.String()))
	}
	c.text.Reset()
	return nil
}

// scopeElements maps the names of the elements a keyword's content can hold directly (through sequences and choices,
// not inside other elements) to their grammar nodes.
func scopeElements(scope *catalog.GrammarNode) map[string][]*catalog.GrammarNode {
	out := map[string][]*catalog.GrammarNode{}
	var walk func(n *catalog.GrammarNode)
	walk = func(n *catalog.GrammarNode) {
		for _, c := range n.Children {
			if c.Name != "" {
				out[c.Name] = append(out[c.Name], c)
				continue
			}
			walk(c)
		}
	}
	walk(scope)
	return out
}

func writeCookie(w *tokenWriter, n *cookieNode) {
	w.start(n.name, n.attrs...)
	if len(n.children) == 0 {
		w.text(n.text.String())
	}
	for _, c := range n.children {
		writeCookie(w, c)
	}
	w.end()
}

func (r *Request) parseCookie(cookie string) (*cookieNode, error) {
	if len(cookie) > maxCookieBytes {
		return nil, fmt.Errorf("%d bytes, at most %d", len(cookie), maxCookieBytes)
	}
	d := xml.NewDecoder(strings.NewReader(cookie))
	var root *cookieNode
	var stack []*cookieNode
	elements := 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("malformed XML: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			elements++
			n, err := r.cookieElement(t, len(stack), elements)
			if err != nil {
				return nil, err
			}
			switch {
			case len(stack) == 0 && root != nil:
				return nil, fmt.Errorf("a second root element <%s>", t.Name.Local)
			case len(stack) == 0:
				root = n
			default:
				parent := stack[len(stack)-1]
				if len(stack) <= commandDepth && len(parent.children) > 0 {
					return nil, fmt.Errorf("<%s> has a second child <%s>", parent.name, t.Name.Local)
				}
				if strings.TrimSpace(parent.text.String()) != "" {
					return nil, fmt.Errorf("<%s> mixes text and elements", parent.name)
				}
				parent.children = append(parent.children, n)
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				if strings.TrimSpace(string(t)) != "" {
					return nil, fmt.Errorf("text outside the rpc element")
				}
				continue
			}
			top := stack[len(stack)-1]
			if len(top.children) > 0 && strings.TrimSpace(string(t)) != "" {
				return nil, fmt.Errorf("<%s> mixes text and elements", top.name)
			}
			top.text.Write(t)
		default:
			return nil, fmt.Errorf("unexpected %T; a more-cookie holds elements and text only", tok)
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no rpc element")
	}
	return root, checkCookieShape(root, r.command)
}

// cookieElement checks one start element at depth (0 is rpc) and returns its node.
func (r *Request) cookieElement(t xml.StartElement, depth, elements int) (*cookieNode, error) {
	name := t.Name.Local
	switch {
	case elements > maxCookieElements:
		return nil, fmt.Errorf("more than %d elements", maxCookieElements)
	case depth > maxCookieDepth:
		return nil, fmt.Errorf("deeper than %d elements", maxCookieDepth)
	case t.Name.Space != "":
		return nil, fmt.Errorf("element <%s> has a namespace", name)
	case depth == 0 && name != rpcElement:
		return nil, fmt.Errorf("root element <%s>, want <%s>", name, rpcElement)
	case depth == 1 && name != showElement:
		return nil, fmt.Errorf("<%s> below rpc, want <%s>", name, showElement)
	case depth == commandDepth && name != r.command:
		return nil, fmt.Errorf("command <%s>, want <%s>", name, r.command)
	}
	n := &cookieNode{name: name}
	for _, a := range t.Attr {
		if depth != 0 || a.Name.Space != "" || a.Name.Local != sempVersionAttr {
			return nil, fmt.Errorf("attribute %q on <%s>; only %s on rpc is allowed", a.Name.Local, name, sempVersionAttr)
		}
		n.attrs = append(n.attrs, xml.Attr{Name: xml.Name{Local: a.Name.Local}, Value: a.Value})
	}
	return n, nil
}

// checkCookieShape requires rpc/show/<command> without text of their own and drops the whitespace between elements.
func checkCookieShape(root *cookieNode, command string) error {
	n := root
	for _, want := range []string{showElement, command, ""} {
		if strings.TrimSpace(n.text.String()) != "" {
			return fmt.Errorf("<%s> holds text", n.name)
		}
		if want == "" {
			break
		}
		if len(n.children) != 1 {
			return fmt.Errorf("<%s> has no <%s>", n.name, want)
		}
		n = n.children[0]
	}
	if len(n.children) == 0 {
		n.text.Reset()
	}
	var trim func(n *cookieNode)
	trim = func(n *cookieNode) {
		if len(n.children) > 0 {
			n.text.Reset()
		}
		for _, c := range n.children {
			trim(c)
		}
	}
	trim(root)
	return nil
}
