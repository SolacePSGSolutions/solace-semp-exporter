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
	req, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, cookie, want string
	}{
		{"broker cookie", brokerCookie, `<rpc semp-version="soltr/10_26"><show><queue><name>*</name><stats/><following/>` +
			`<idx>108</idx><count/><num-elements>7</num-elements></queue></show></rpc>`},
		{"escaped text is re-escaped", `<rpc><show><queue><name>a&lt;b&amp;&#34;</name></queue></show></rpc>`,
			`<rpc><show><queue><name>a&lt;b&amp;&#34;</name></queue></show></rpc>`},
		{"empty command", `<rpc><show><queue> </queue></show></rpc>`, `<rpc><show><queue/></show></rpc>`},
		{"leaf text kept as is", `<rpc><show><queue><name> x </name></queue></show></rpc>`,
			`<rpc><show><queue><name> x </name></queue></show></rpc>`},
		{"attribute value escaped", `<rpc semp-version="a&quot;b"><show><queue/></show></rpc>`,
			`<rpc semp-version="a&#34;b"><show><queue/></show></rpc>`},
	}
	for _, tt := range tests {
		got, err := req.FollowUp(tt.cookie)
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
	tests := []struct {
		name, cookie, want string
	}{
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
		{"unknown element", `<rpc><show><queue><delete-all/></queue></show></rpc>`, "element <delete-all> is not part of show queue"},
		{"attribute on an element", `<rpc><show><queue><name x="1">a</name></queue></show></rpc>`, `attribute "x" on <name>`},
		{"other attribute on rpc", `<rpc onload="x"><show><queue/></show></rpc>`, `attribute "onload" on <rpc>`},
		{"namespaced element", `<rpc><show><queue><x:name xmlns:x="u">a</x:name></queue></show></rpc>`, "has a namespace"},
		{"comment", `<rpc><!-- x --><show><queue/></show></rpc>`, "unexpected xml.Comment"},
		{"processing instruction", `<?xml version="1.0"?><rpc><show><queue/></show></rpc>`, "unexpected xml.ProcInst"},
		{"doctype", `<!DOCTYPE rpc [<!ENTITY x "y">]><rpc/>`, "unexpected xml.Directive"},
		{"undefined entity", `<rpc><show><queue><name>&x;</name></queue></show></rpc>`, "malformed XML"},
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
}

func TestPager(t *testing.T) {
	e := testEngine(t)
	req, err := e.ResolveString("queue:stats", catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := req.NewPager(0); err == nil {
		t.Error("maxPages 0 accepted")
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
	rpc, err := p.Next(brokerCookie)
	var limit *PageLimitError
	if rpc != nil || !errors.As(err, &limit) || limit.Reason() != ReasonPageLimit || limit.MaxPages != 2 ||
		!strings.Contains(err.Error(), "show queue: the broker has more than 2 pages") {
		t.Errorf("page 3: %s, %v; want the page limit", rpc, err)
	}
}
