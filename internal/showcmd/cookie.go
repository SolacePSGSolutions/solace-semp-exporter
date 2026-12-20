package showcmd

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Limits of a more-cookie follow-up.
const (
	maxCookieBytes    = 64 << 10 // bytes of the <rpc> a broker returns in more-cookie
	maxCookieDepth    = 16       // element depth below rpc
	maxCookieElements = 256      // elements in one more-cookie
	sempVersionAttr   = "semp-version"
	commandDepth      = 2 // rpc/show/<command>
)

// ReasonPageLimit is the status reason of a command stopped by the page cap (maxPages).
const ReasonPageLimit = "page_limit"

// PageLimitError reports that the broker had more pages than the cap allows; the command fails instead of looping.
type PageLimitError struct {
	Command  string
	MaxPages int
}

func (e *PageLimitError) Error() string {
	return fmt.Sprintf("show %s: the broker has more than %d pages; raise maxPages or narrow the show value",
		e.Command, e.MaxPages)
}

// Reason returns the status reason, ReasonPageLimit.
func (e *PageLimitError) Reason() string {
	return ReasonPageLimit
}

// Pager follows the more-cookies of one request and enforces the page cap. The page built with Request.RPC counts
// as the first one. A Pager serves one scrape and is not safe for concurrent use.
type Pager struct {
	req      *Request
	maxPages int
	pages    int
}

// NewPager returns a pager for r that allows at most maxPages pages (>= 1).
func (r *Request) NewPager(maxPages int) (*Pager, error) {
	if maxPages < 1 {
		return nil, fmt.Errorf("show %s: maxPages %d: want at least 1", r.command, maxPages)
	}
	return &Pager{req: r, maxPages: maxPages, pages: 1}, nil
}

// Next returns the RPC that fetches the page after the one whose reply carried moreCookie (the <rpc> inside
// more-cookie). It returns nil, nil when the cookie is empty, that reply being the last page, and a *PageLimitError
// when the next page would exceed the cap.
func (p *Pager) Next(moreCookie string) ([]byte, error) {
	if strings.TrimSpace(moreCookie) == "" {
		return nil, nil
	}
	if p.pages >= p.maxPages {
		return nil, &PageLimitError{Command: p.req.command, MaxPages: p.maxPages}
	}
	rpc, err := p.req.FollowUp(moreCookie)
	if err != nil {
		return nil, err
	}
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
// rpc/show/<the request's command>, with element names from the command's grammar, no attribute other than
// semp-version on rpc, no mixed content, comments or processing instructions; it is re-serialized through the token
// writer, so nothing of it is copied verbatim. Anything else is refused.
func (r *Request) FollowUp(moreCookie string) ([]byte, error) {
	root, err := r.parseCookie(moreCookie)
	if err != nil {
		return nil, fmt.Errorf("show %s: refused more-cookie: %w", r.command, err)
	}
	w := &tokenWriter{}
	writeCookie(w, root)
	return w.result()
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
	case depth > commandDepth && !r.names[name]:
		return nil, fmt.Errorf("element <%s> is not part of show %s", name, r.command)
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
