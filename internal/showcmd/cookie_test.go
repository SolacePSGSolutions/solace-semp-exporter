package showcmd

import (
	"errors"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// brokerCookie is a more-cookie as a broker returns it: indented, with the semp-version attribute.
const brokerCookie = `
    <rpc semp-version="soltr/10_26">
      <show>
        <queue>
          <name>*</name>
          <stats/>
          <following/>
          <idx>108</idx>
          <count/>
          <num-elements>7</num-elements>
        </queue>
      </show>
    </rpc>
  `

func TestFollowUp(t *testing.T) {
	e := testEngine(t)
	stats, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	special, err := e.ResolveString(`queue:detail(name=a<b&"\|)`, catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	nested, err := e.ResolveString("nest:client", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		req    *Request
		cookie string
		want   string
	}{
		{"broker cookie with a cursor", stats, brokerCookie, `<rpc semp-version="soltr/10_26"><show><queue><name>*</name>` +
			`<stats/><following/><idx>108</idx><count/><num-elements>7</num-elements></queue></show></rpc>`},
		{"no paging elements", stats, `<rpc><show><queue><name>*</name><stats/></queue></show></rpc>`,
			`<rpc><show><queue><name>*</name><stats/></queue></show></rpc>`},
		{"paging elements before the request's", stats,
			`<rpc><show><queue><following/><idx>1</idx><name>*</name><stats> </stats></queue></show></rpc>`,
			`<rpc><show><queue><following/><idx>1</idx><name>*</name><stats/></queue></show></rpc>`},
		{"escaped text is re-escaped", special,
			`<rpc><show><queue><name>a&lt;b&amp;&#34;|</name><detail/><count/><num-elements>3</num-elements></queue></show></rpc>`,
			`<rpc><show><queue><name>a&lt;b&amp;&#34;|</name><detail/><count/><num-elements>3</num-elements></queue></show></rpc>`},
		{"attribute value escaped", stats, `<rpc semp-version="a&quot;b"><show><queue><name>*</name><stats/></queue></show></rpc>`,
			`<rpc semp-version="a&#34;b"><show><queue><name>*</name><stats/></queue></show></rpc>`},
		{"paging inside a nested keyword", nested,
			`<rpc><show><nest><client><count/><num-elements>7</num-elements></client></nest></show></rpc>`,
			`<rpc><show><nest><client><count/><num-elements>7</num-elements></client></nest></show></rpc>`},
	}
	for _, tt := range tests {
		got, err := tt.req.FollowUp(tt.cookie)
		if err != nil || string(got) != tt.want {
			t.Errorf("%s: %s, %v\nwant %s", tt.name, got, err, tt.want)
		}
	}
}

func TestFollowUpRefused(t *testing.T) {
	e := testEngine(t)
	req, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	deep := "<rpc><show><queue>" + strings.Repeat("<stats>", maxCookieDepth) + strings.Repeat("</stats>", maxCookieDepth) +
		"</queue></show></rpc>"
	wide := "<rpc><show><queue>" + strings.Repeat("<stats/>", maxCookieElements) + "</queue></show></rpc>"
	ok := func(inner string) string { return "<rpc><show><queue>" + inner + "</queue></show></rpc>" }
	tests := []struct {
		name, cookie, want string
	}{
		{"blocked flag", ok("<name>*</name><stats/><clear-high-water-marks/>"),
			"element <clear-high-water-marks> is blocked: mutating flag"},
		{"blocked flag instead of a keyword", ok("<name>*</name><clear-high-water-marks/>"),
			"element <clear-high-water-marks> is blocked"},
		{"gated element", ok("<name>*</name><stats/><messages/>"),
			"element <messages> is gated (lists messages) and not part of the request"},
		{"changed keyword", ok("<name>*</name><detail/>"), "element <detail> is not part of the request"},
		{"extra open keyword", ok("<name>*</name><stats/><priorities/>"), "element <priorities> is not part of the request"},
		{"changed filter value", ok("<name>prod*</name><stats/>"), `<name> is "prod*" in the cookie and "*" in the request`},
		{"added filter", ok("<name>*</name><vpn-name>v</vpn-name><stats/>"), "element <vpn-name> is not part of the request"},
		{"missing keyword", ok("<name>*</name>"), "the cookie leaves out <stats> of the request"},
		{"missing filter", ok("<stats/>"), "element <stats> is not part of the request"},
		{"repeated request element", ok("<name>*</name><stats/><stats/>"), "element <stats> is not part of the request"},
		{"unknown element", ok("<name>*</name><stats/><delete-all/>"), "element <delete-all> is not part of show queue here"},
		{"gated element of another branch", ok("<name>*</name><stats/><oldest/>"), "element <oldest> is gated"},
		{"cursor value of the wrong type", ok("<name>*</name><stats/><following/><idx>abc</idx>"),
			`paging element <idx> = "abc": it is not an integer`},
		{"cursor value out of range", ok("<name>*</name><stats/><following/><idx>0</idx>"), "it is outside 1..1000"},
		{"cursor parameter with children", ok("<name>*</name><stats/><following/><idx><x/></idx>"),
			"paging element <idx> holds elements; it takes a value"},
		{"empty command", `<rpc><show><queue> </queue></show></rpc>`, "the cookie leaves out <name> of the request"},
		{"cursor keyword with text", ok("<name>*</name><stats/><following>x</following>"),
			`keyword <following> holds text "x"`},
		{"cursor keyword with content", ok("<name>*</name><stats/><following><idx>1</idx></following>"),
			"element <idx> is not part of show queue here"},
		{"request keyword with text", ok("<name>*</name><stats>x</stats>"), `keyword <stats> holds text "x"`},
		{"request parameter with children", ok("<name><x/></name><stats/>"), `<name> is "" in the cookie`},
		{"other command", `<rpc><show><client><name>*</name></client></show></rpc>`, "command <client>, want <queue>"},
		{"not rpc", `<show><queue/></show>`, "root element <show>, want <rpc>"},
		{"not show", `<rpc><admin><queue/></admin></rpc>`, "<admin> below rpc, want <show>"},
		{"two commands", `<rpc><show><queue/><queue/></show></rpc>`, "<show> has a second child <queue>"},
		{"two shows", `<rpc><show><queue/></show><show/></rpc>`, "<rpc> has a second child <show>"},
		{"no command", `<rpc><show></show></rpc>`, "<show> has no <queue>"},
		{"no show", `<rpc></rpc>`, "<rpc> has no <show>"},
		{"text in rpc", `<rpc>x<show><queue/></show></rpc>`, "<rpc> mixes text and elements"},
		{"text after elements", `<rpc><show><queue/></show>x</rpc>`, "<rpc> mixes text and elements"},
		{"text in show", `<rpc><show>x</show></rpc>`, "<show> holds text"},
		{"text in command", `<rpc><show><queue>x</queue></show></rpc>`, "<queue> holds text"},
		{"attribute on an element", ok(`<name x="1">*</name><stats/>`), `attribute "x" on <name>`},
		{"other attribute on rpc", `<rpc onload="x"><show><queue/></show></rpc>`, `attribute "onload" on <rpc>`},
		{"namespaced element", ok(`<x:name xmlns:x="u">a</x:name>`), "has a namespace"},
		{"comment", `<rpc><!-- x --><show><queue/></show></rpc>`, "unexpected xml.Comment"},
		{"processing instruction", `<?xml version="1.0"?><rpc><show><queue/></show></rpc>`, "unexpected xml.ProcInst"},
		{"doctype", `<!DOCTYPE rpc [<!ENTITY x "y">]><rpc/>`, "unexpected xml.Directive"},
		{"undefined entity", ok(`<name>&x;</name>`), "malformed XML"},
		{"unclosed", `<rpc><show><queue>`, "malformed XML"},
		{"text outside", `x<rpc/>`, "text outside the rpc element"},
		{"second root", `<rpc><show><queue/></show></rpc><rpc/>`, "a second root element <rpc>"},
		{"empty after whitespace", " \n ", "no rpc element"},
		{"too deep", deep, "deeper than 16 elements"},
		{"too many elements", wide, "more than 256 elements"},
		{"too large", strings.Repeat(" ", maxCookieBytes+1), "65537 bytes"},
	}
	for _, tt := range tests {
		got, err := req.FollowUp(tt.cookie)
		if got != nil || err == nil || !strings.Contains(err.Error(), tt.want) ||
			!strings.Contains(err.Error(), "show queue: refused more-cookie") {
			t.Errorf("%s: %s, %v; want error %q", tt.name, got, err, tt.want)
		}
	}
	// An element is looked up at its own position: detail belongs inside nest's client keyword, not beside it.
	nested, err := e.ResolveString("nest:client", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := nested.FollowUp("<rpc><show><nest><client/><detail/></nest></show></rpc>"); got != nil || err == nil ||
		!strings.Contains(err.Error(), "element <detail> is not part of show nest here") {
		t.Errorf("element of a nested scope: %s, %v", got, err)
	}
}

func TestPager(t *testing.T) {
	e := testEngine(t)
	req, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := req.NewPager(-1); err == nil || !strings.Contains(err.Error(), "want 0 (no cap) or more") {
		t.Errorf("negative maxPages: %v", err)
	}
	p, err := req.NewPager(2)
	if err != nil {
		t.Fatal(err)
	}
	if rpc, err := p.Next("  "); rpc != nil || err != nil {
		t.Errorf("empty cookie: %s, %v; want the last page", rpc, err)
	}
	if _, err := p.Next("<rpc/>"); err == nil {
		t.Error("a refused cookie is an error")
	}
	if rpc, err := p.Next(brokerCookie); err != nil || !strings.HasPrefix(string(rpc), "<rpc") {
		t.Fatalf("page 2: %s, %v", rpc, err)
	}
	// At the cap a refused cookie is still reported as refused, not as the page limit.
	var limit *PageLimitError
	if _, err := p.Next("<rpc><show><queue><name>*</name><stats/><clear-high-water-marks/></queue></show></rpc>"); err == nil ||
		errors.As(err, &limit) || !strings.Contains(err.Error(), "refused more-cookie") {
		t.Errorf("refused cookie at the cap: %v", err)
	}
	rpc, err := p.Next(cookieAt(200))
	if rpc != nil || !errors.As(err, &limit) || limit.Reason() != ReasonPageLimit || limit.MaxPages != 2 ||
		limit.Repeated || !strings.Contains(err.Error(), "show queue: the broker has more than 2 pages") {
		t.Errorf("page 3: %s, %v; want the page limit", rpc, err)
	}
}

func TestPagerNoCapAndRepeats(t *testing.T) {
	e := testEngine(t)
	req, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		maxPages int
		cookies  []int // cursor of each more-cookie, in order
		fetched  int   // follow-ups handed out before the stop
		repeated bool
		limited  bool
	}{
		{"no cap, 50 distinct pages", 0, seq50(), 50, false, false},
		{"no cap, same cookie twice", 0, []int{1, 1}, 1, true, true},
		{"no cap, A-B-A cycle", 0, []int{1, 2, 1}, 2, true, true},
		{"cap, same cookie twice", 5, []int{1, 1}, 1, true, true},
		{"cap, A-B-A cycle", 5, []int{1, 2, 1}, 2, true, true},
		{"cap reached", 3, []int{1, 2, 3}, 2, false, true},
	}
	for _, tt := range tests {
		p, err := req.NewPager(tt.maxPages)
		if err != nil {
			t.Fatal(err)
		}
		fetched := 0
		var stop error
		for _, idx := range tt.cookies {
			rpc, err := p.Next(cookieAt(idx))
			if err != nil {
				stop = err
				break
			}
			if rpc == nil {
				t.Fatalf("%s: nil RPC for a cookie", tt.name)
			}
			fetched++
		}
		var limit *PageLimitError
		isLimit := errors.As(stop, &limit)
		if fetched != tt.fetched || isLimit != tt.limited || (isLimit && limit.Repeated != tt.repeated) {
			t.Errorf("%s: fetched %d, error %v; want %d fetched, limited=%v repeated=%v", tt.name, fetched, stop,
				tt.fetched, tt.limited, tt.repeated)
		}
		if tt.repeated && !strings.Contains(stop.Error(), "the broker repeated a more-cookie") {
			t.Errorf("%s: message %q", tt.name, stop)
		}
	}
}

func seq50() []int {
	out := make([]int, 50)
	for i := range out {
		out[i] = i + 1
	}
	return out
}
