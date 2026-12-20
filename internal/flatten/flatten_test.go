package flatten

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// Fixture metric names (see fixtureTree).
const (
	pTotal   = "fx_widget_summary_total"
	pHealthy = "fx_widget_summary_healthy"
	pUp      = "fx_widget_summary_up"
	pState   = "fx_widget_summary_state"
	pCount   = "fx_widget_widgets_widget_count"
	pSize    = "fx_widget_widgets_widget_parts_part_size_total"
	pLevel   = "fx_widget_groups_group_level"
	pHits    = "fx_widget_primary_hits"
	pNote    = "fx_widget_notes_note_info"
	pReading = "fx_widget_readings_reading"
)

func TestPageValuesAndLabels(t *testing.T) {
	t.Parallel()

	pl := fixturePlan(t)
	tests := []struct {
		name    string
		content string
		want    []string
		stats   Stats
	}{
		{
			name: "summary values of every kind",
			content: `<summary><total> 42 </total><healthy>Yes</healthy><up><days>1</days><hours>2</hours>` +
				`<mins>3</mins><secs>4</secs></up><state>Up</state><note>free text</note></summary>`,
			want: []string{pHealthy + " 1", pState + " 1", pTotal + " 42", pUp + " 93784"},
		},
		{
			name:    "uptime prefers total-secs",
			content: `<summary><up><days>1</days><hours>0</hours><mins>0</mins><secs>0</secs><total-secs>7</total-secs></up></summary>`,
			want:    []string{pUp + " 7"},
		},
		{
			name:    "absent leaves emit nothing",
			content: `<summary></summary><widgets></widgets>`,
		},
		{
			name: "label after the metric leaf and the first candidate winning when it comes later",
			content: `<widgets><widget><name>w1</name><count>1</count><info><message-vpn>late</message-vpn>` +
				`<owner>o1</owner></info></widget>` +
				`<widget><name>w2</name><count>2</count><info><message-vpn>second</message-vpn></info>` +
				`<message-vpn>first</message-vpn></widget></widgets>`,
			want: []string{
				pCount + `{widget_name="w1",vpn_name="late",owner="o1"} 1`,
				pCount + `{widget_name="w2",vpn_name="first",owner=""} 2`,
			},
		},
		{
			name: "missing labels are empty and nested rows inherit",
			content: `<widgets><widget><count>3</count><parts><part><index>0</index><size>10</size></part>` +
				`<part><size>11</size><index>1</index></part></parts><name>w</name></widget></widgets>`,
			want: []string{
				pCount + `{widget_name="w",vpn_name="",owner=""} 3`,
				pSize + `{widget_name="w",vpn_name="",owner="",part_index="0"} 10`,
				pSize + `{widget_name="w",vpn_name="",owner="",part_index="1"} 11`,
			},
		},
		{
			name: "sibling labels take the nearest preceding source",
			content: `<groups><group><name>g0</name><level>0</level></group><vpn-name>a</vpn-name>` +
				`<group><name>g1</name><level>1</level></group><group><name>g2</name><level>2</level></group>` +
				`<vpn-name>b</vpn-name><group><level>3</level><name>g3</name></group></groups>`,
			want: []string{
				pLevel + `{vpn_name="",group_name="g0"} 0`,
				pLevel + `{vpn_name="a",group_name="g1"} 1`,
				pLevel + `{vpn_name="a",group_name="g2"} 2`,
				pLevel + `{vpn_name="b",group_name="g3"} 3`,
			},
		},
		{
			name:    "const labels",
			content: `<primary><hits>5</hits></primary>`,
			want:    []string{pHits + `{virtual_router="primary"} 5`},
		},
		{
			name: "info series per row with text labels, the first candidate winning",
			content: `<notes><note><text>hello</text><author>plain</author><meta><author>meta</author></meta></note>` +
				`<note><author>only</author></note><note/></notes>`,
			want: []string{
				pNote + `{body="",author=""} 1`,
				pNote + `{body="",author="only"} 1`,
				pNote + `{body="hello",author="meta"} 1`,
			},
		},
		{
			name:    "a leaf labelled by its own text",
			content: `<readings><reading>1.5</reading><reading>2</reading></readings>`,
			want:    []string{pReading + `{raw="1.5"} 1.5`, pReading + `{raw="2"} 2`},
		},
		{
			name: "bad values are skipped and counted",
			content: `<summary><total>0x10</total><healthy>maybe</healthy><up><days>1</days></up>` +
				`<state>Sideways</state></summary><readings><reading>n/a</reading><reading>4</reading></readings>`,
			want:  []string{pReading + `{raw="4"} 4`},
			stats: Stats{BadValues: 4, UnknownStates: 1},
		},
		{
			name: "unknown elements are skipped with their subtree",
			content: `<future><summary><total>1</total></summary></future><summary>` +
				`<up><days>0</days><hours>0</hours><mins>0</mins><secs>9</secs><millis>5</millis></up></summary>`,
			want:  []string{pUp + " 9"},
			stats: Stats{UnknownElements: 2},
		},
		{
			name: "a leaf with child elements is a bad value, also as a label source",
			content: `<summary><total>2<sub>3</sub></total><healthy><b/>yes</healthy><up><secs>1<b/></secs></up>` +
				`</summary><widgets><widget><name>w<b>x</b></name><count>1</count></widget></widgets>` +
				`<notes><note><text>t</text><author>a<i/></author></note></notes>` +
				`<groups><vpn-name>a</vpn-name><vpn-name>b<i/></vpn-name><group><name>g</name><level>1</level></group>` +
				`</groups>`,
			want: []string{
				pLevel + `{vpn_name="",group_name="g"} 1`,
				pNote + `{body="t",author=""} 1`,
				pCount + `{widget_name="",vpn_name="",owner=""} 1`,
			},
			stats: Stats{BadValues: 6},
		},
		{
			name: "the first candidate with a value wins: an empty source does not count",
			content: `<widgets><widget><name>w</name><message-vpn/><count>1</count><info><message-vpn>v</message-vpn>` +
				`</info></widget></widgets><notes><note><meta><author></author></meta><author>plain</author></note></notes>`,
			want: []string{
				pNote + `{body="",author="plain"} 1`,
				pCount + `{widget_name="w",vpn_name="v",owner=""} 1`,
			},
		},
		{
			name: "a text longer than maxTextBytes is a bad value for a metric",
			content: `<summary><total>` + strings.Repeat(" ", maxTextBytes) + `1</total><state>` +
				strings.Repeat("U", maxTextBytes+1) + `</state></summary><readings><reading>` +
				strings.Repeat("0", maxTextBytes) + `1</reading></readings>`,
			stats: Stats{BadValues: 3},
		},
		{
			name: "a text of exactly maxTextBytes is kept",
			content: `<summary><total>` + strings.Repeat(" ", maxTextBytes-1) + `1</total></summary><widgets><widget>` +
				`<name>` + strings.Repeat("n", maxTextBytes) + `</name><count>1</count></widget></widgets>`,
			want: []string{pTotal + " 1",
				pCount + `{widget_name="` + strings.Repeat("n", maxTextBytes) + `",vpn_name="",owner=""} 1`},
		},
		{
			name: "a label value longer than maxTextBytes drops the samples of its row",
			content: `<widgets><widget><count>1</count><parts><part><index>0</index><size>2</size></part></parts>` +
				`<name>` + strings.Repeat("n", maxTextBytes+1) + `</name><count>3</count></widget>` +
				`<widget><name>ok</name><count>4</count><info><owner>` + strings.Repeat("o", maxTextBytes+1) +
				`</owner></info></widget>` +
				`<widget><name>w</name><message-vpn>` + strings.Repeat("v", maxTextBytes+1) + `</message-vpn>` +
				`<message-vpn>v</message-vpn><count>5</count></widget></widgets>` +
				`<notes><note><text>` + strings.Repeat("t", maxTextBytes+1) + `</text></note></notes>` +
				`<groups><vpn-name>` + strings.Repeat("g", maxTextBytes+1) + `</vpn-name><group><name>g1</name>` +
				`<level>1</level></group><vpn-name>b</vpn-name><group><name>g2</name><level>2</level></group></groups>`,
			want: []string{pLevel + `{vpn_name="b",group_name="g2"} 2`},
			// count 1, size 2 and count 3 of the first widget; count 4 of the second (its attr label); count 5 of the
			// third, whose first vpn source is long and wins over the second; the note's info; level 1.
			stats: Stats{LongLabels: 7},
		},
		{
			name: "duplicate series: the first wins",
			content: `<widgets><widget><name>w</name><count>1</count></widget>` +
				`<widget><name>w</name><count>2</count></widget></widgets>`,
			want:  []string{pCount + `{widget_name="w",vpn_name="",owner=""} 1`},
			stats: Stats{DuplicateSeries: 1},
		},
		{
			name:    "invalid UTF-8 and forbidden characters are replaced",
			content: "<readings><reading>1\xff</reading></readings><widgets><widget><name>a\x01\xc3</name><count>1</count></widget></widgets>",
			want:    []string{pCount + `{widget_name="a\ufffd\ufffd",vpn_name="",owner=""} 1`},
			stats:   Stats{BadValues: 1, ReplacedChars: 3},
		},
		{
			name:    "comments, processing instructions and text between elements are ignored",
			content: `text<!-- c --><?pi x?><summary>more<total><!-- c -->6</total></summary>`,
			want:    []string{pTotal + " 6"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, page, st, err := runPages(pl, Options{}, reply(tc.content))
			if err != nil {
				t.Fatal(err)
			}
			if !page.Result.OK() || page.MoreCookie != "" {
				t.Errorf("page = %+v, want ok without more-cookie", page)
			}
			if got := c.lines(); !slices.Equal(got, tc.want) {
				t.Errorf("samples:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(tc.want, "\n  "))
			}
			tc.stats.Pages, tc.stats.Series = 1, len(tc.want)
			if st != tc.stats {
				t.Errorf("stats = %+v, want %+v", st, tc.stats)
			}
		})
	}
}

func TestPageSkipReports(t *testing.T) {
	t.Parallel()

	var skips []string
	opts := Options{OnSkip: func(s Skip) { skips = append(skips, skipLine(s)) }}
	long := strings.Repeat("t", maxTextBytes+1)
	content := `<future/><summary><total>x</total><state>Sideways</state><up><secs>1</secs><secs>2<x/></secs>` +
		`</up></summary><readings><reading>1</reading><reading>1</reading></readings><notes><note><text>` + long +
		`</text></note></notes>`
	body := `<rpc-reply><extra/><rpc><show><widget>` + content + `</widget></show></rpc>` +
		`<execute-result code="ok"><x/></execute-result></rpc-reply>`
	_, _, st, err := runPages(fixturePlan(t), opts, body)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		`skip unknown_element rpc-reply/"extra"`,
		`skip unknown_element widget/"future"`,
		`skip bad_value widget/summary/total "x"`,
		`skip unknown_state widget/summary/state "Sideways"`,
		`skip bad_value widget/summary/up "secs=(invalid) (2 times)"`,
		`skip duplicate widget/readings/reading | ` + pReading + `{raw="1"} 1`,
		`skip long_label widget/notes/note/text "` + long[:maxDetailBytes] + `" | ` + pNote + `{body="",author=""} 1`,
		`skip unknown_element rpc-reply/execute-result/"x"`,
	}
	if !slices.Equal(skips, want) {
		t.Errorf("skips:\n  %s\nwant:\n  %s", strings.Join(skips, "\n  "), strings.Join(want, "\n  "))
	}
	if st.UnknownElements != 3 || st.BadValues != 2 || st.UnknownStates != 1 || st.DuplicateSeries != 1 ||
		st.LongLabels != 1 {
		t.Errorf("stats = %+v", st)
	}

	// An unknown element name is quoted and cut in the path.
	skips = nil
	name := strings.Repeat("\u00e9", maxDetailBytes)
	if _, _, _, err := runPages(fixturePlan(t), opts, reply(`<`+name+`/>`)); err != nil {
		t.Fatal(err)
	}
	if len(skips) != 1 || len(skips[0]) > 7*maxDetailBytes/2+64 || !strings.Contains(skips[0], `widget/"\u00e9`) {
		t.Errorf("skips = %.200q", skips)
	}
}

func TestPageAcrossPages(t *testing.T) {
	t.Parallel()

	pl := fixturePlan(t)
	cookie := `<rpc semp-version="soltr/10_26"><show><widget><count/><num-elements>2</num-elements></widget></show></rpc>`
	page1 := `<rpc-reply><rpc><show><widget><summary><total>10</total><healthy>yes</healthy></summary>` +
		`<readings><reading>1</reading><reading>2</reading></readings>` +
		`<groups><vpn-name>a</vpn-name><group><name>g1</name><level>1</level></group></groups></widget>` +
		`</show></rpc><more-cookie>` + cookie + `</more-cookie><execute-result code="ok"/></rpc-reply>`
	// The totals come again, one changed; reading 2 comes again; group g2 has its vpn-name on page 1.
	page2 := reply(`<summary><total>10</total><healthy>no</healthy></summary><readings><reading>2</reading>` +
		`<reading>3</reading><reading>3</reading></readings><groups><group><name>g2</name><level>2</level></group>` +
		`</groups>`)

	var skips []string
	run := pl.NewRun(Options{OnSkip: func(s Skip) { skips = append(skips, skipLine(s)) }})
	c := &collector{}
	p1, err := run.Page(strings.NewReader(page1), c.emit)
	if err != nil {
		t.Fatal(err)
	}
	if p1.MoreCookie != cookie {
		t.Errorf("more-cookie = %q, want %q", p1.MoreCookie, cookie)
	}
	p2, err := run.Page(strings.NewReader(page2), c.emit)
	if err != nil {
		t.Fatal(err)
	}
	if p2.MoreCookie != "" {
		t.Errorf("page 2 more-cookie = %q, want none", p2.MoreCookie)
	}
	want := []string{pLevel + `{vpn_name="a",group_name="g1"} 1`, pLevel + `{vpn_name="a",group_name="g2"} 2`,
		pReading + `{raw="1"} 1`, pReading + `{raw="2"} 2`, pReading + `{raw="3"} 3`, pHealthy + " 1", pTotal + " 10"}
	if got := c.lines(); !slices.Equal(got, want) {
		t.Errorf("samples:\n  %s\nwant:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
	wantSkips := []string{
		`skip page_conflict widget/summary/healthy "1" | ` + pHealthy + ` 0`,
		`skip duplicate widget/readings/reading | ` + pReading + `{raw="3"} 3`,
	}
	if !slices.Equal(skips, wantSkips) {
		t.Errorf("skips:\n  %s\nwant:\n  %s", strings.Join(skips, "\n  "), strings.Join(wantSkips, "\n  "))
	}
	want2 := Stats{Pages: 2, Series: 7, PageRepeats: 2, PageConflicts: 1, DuplicateSeries: 1}
	if st := run.Stats(); st != want2 {
		t.Errorf("stats = %+v, want %+v", st, want2)
	}
}

func TestPageMoreCookieForms(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, cookie, want string
	}{
		{"self-closing", `<more-cookie/>`, ""},
		{"empty", `<more-cookie></more-cookie>`, ""},
		{"whitespace and comment kept", "<more-cookie>\n  <rpc><!-- </x> --><show/></rpc>\n</more-cookie >",
			"\n  <rpc><!-- </x> --><show/></rpc>\n"},
		{"exactly the size showcmd accepts", "<more-cookie>" + strings.Repeat("c", maxCookieBytes) + "</more-cookie   >",
			strings.Repeat("c", maxCookieBytes)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := `<rpc-reply><rpc><show><widget/></show></rpc>` + tc.cookie + `<execute-result code="ok"/></rpc-reply>`
			_, page, _, err := runPages(fixturePlan(t), Options{}, body)
			if err != nil {
				t.Fatal(err)
			}
			if page.MoreCookie != tc.want {
				t.Errorf("more-cookie = %q, want %q", page.MoreCookie, tc.want)
			}
		})
	}
}

func TestPageFailedResult(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("r", maxDetailBytes+10)
	tests := []struct {
		name    string
		body    string
		want    Result
		samples int
	}{
		{
			name: "fail without rpc",
			body: `<rpc-reply><parse-error>bad <b>command</b></parse-error><permission-error>denied</permission-error>` +
				`<limit-error>` + long + `</limit-error>` +
				`<execute-result code="fail" reason="` + long + `" reasonCode="4" other="x"/></rpc-reply>`,
			want: Result{Code: "fail", Reason: long[:maxDetailBytes], ReasonCode: "4",
				Detail: ("parse-error: bad ; permission-error: denied; limit-error: " + long)[:maxDetailBytes]},
		},
		{
			name: "fail after data",
			body: `<rpc-reply><rpc><show><widget><summary><total>1</total></summary></widget></show></rpc>` +
				`<limit-error>too many</limit-error><execute-result code="fail" reason="limit"/></rpc-reply>`,
			want:    Result{Code: "fail", Reason: "limit", Detail: "limit-error: too many"},
			samples: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := fixturePlan(t).NewRun(Options{})
			c := &collector{}
			page, err := run.Page(strings.NewReader(tc.body), c.emit)
			if err != nil {
				t.Fatal(err)
			}
			if page.Result != tc.want || page.Result.OK() {
				t.Errorf("result = %+v, want %+v", page.Result, tc.want)
			}
			// The samples before the failure were handed out; the caller discards them.
			if len(c.samples) != tc.samples {
				t.Errorf("emitted %d samples, want %d", len(c.samples), tc.samples)
			}
			// The run is over: every later page is refused, even a good one.
			next, err := run.Page(strings.NewReader(reply(`<summary><total>2</total></summary>`)), c.emit)
			if reasonOf(err) != ReasonRejected || !strings.Contains(err.Error(), `code "fail"`) || next != (Page{}) {
				t.Errorf("next page = %+v, %v; want an empty page and reason %s", next, err, ReasonRejected)
			}
			if st := run.Stats(); st.Pages != 1 || len(c.samples) != tc.samples {
				t.Errorf("stats %+v, %d samples after the refused page", st, len(c.samples))
			}
		})
	}
}

func TestPageRejections(t *testing.T) {
	t.Parallel()

	deep := strings.Repeat("<a>", maxElementDepth) + strings.Repeat("</a>", maxElementDepth)
	open := `<rpc-reply><rpc><show><widget>`
	tests := []struct {
		name string
		body string
		opts Options
		want string // a part of the error text
	}{
		{"empty", "", Options{}, "no XML element"},
		{"whitespace and comment only", " \n<!-- x -->", Options{}, "no XML element"},
		{"text only", "{}", Options{}, "no XML element"},
		{"not XML", "<<>", Options{}, "malformed XML"},
		{"wrong root", `<reply/>`, Options{}, `the root element is "reply", want <rpc-reply>`},
		{"wrong command", `<rpc-reply><rpc><show><queue/></show></rpc><execute-result code="ok"/></rpc-reply>`,
			Options{}, `the reply is for show "queue", not show widget`},
		{"second command", `<rpc-reply><rpc><show><widget/><widget/></show></rpc></rpc-reply>`, Options{},
			"a second <widget>"},
		{"rpc without show", `<rpc-reply><rpc><list/></rpc></rpc-reply>`, Options{}, `<rpc> holds "list"`},
		{"second show", `<rpc-reply><rpc><show><widget/></show><show/></rpc></rpc-reply>`, Options{},
			`<rpc> holds "show"`},
		{"second rpc", `<rpc-reply><rpc><show><widget/></show></rpc><rpc/></rpc-reply>`, Options{}, "a second <rpc>"},
		{"second more-cookie", `<rpc-reply><more-cookie/><more-cookie/></rpc-reply>`, Options{},
			"a second <more-cookie>"},
		{"second execute-result", `<rpc-reply><execute-result code="ok"/><execute-result code="ok"/></rpc-reply>`,
			Options{}, "a second <execute-result>"},
		{"no execute-result", `<rpc-reply><rpc><show><widget/></show></rpc></rpc-reply>`, Options{},
			"no execute-result"},
		{"ok without the command", `<rpc-reply><execute-result code="ok"/></rpc-reply>`, Options{},
			"ok but has no rpc/show/widget"},
		{"truncated inside a row", open + `<widgets><widget><name>w</name><count>1</count>`, Options{},
			"malformed XML"},
		{"mismatched end tag", open + `<summary><total>1</summary>`, Options{}, "malformed XML"},
		{"forbidden character reference", open + `<summary><total>&#1;</total>`, Options{}, "malformed XML"},
		{"undeclared entity", open + `<summary><total>&x;</total>`, Options{}, "malformed XML"},
		{"declared encoding", `<?xml version="1.0" encoding="ISO-8859-1"?><rpc-reply/>`, Options{},
			"malformed XML"},
		{"too deep", `<rpc-reply>` + deep + `</rpc-reply>`, Options{}, "nested deeper than 32"},
		{"page too large", reply(`<summary><total>1</total></summary>`), Options{MaxPageBytes: 40},
			"larger than 40 bytes"},
		{"more-cookie one byte too large", `<rpc-reply><more-cookie>` + strings.Repeat("x", maxCookieBytes+1) +
			`</more-cookie></rpc-reply>`, Options{}, "more-cookie is larger than 65536 bytes"},
		{"more-cookie without end", `<rpc-reply><more-cookie>` + strings.Repeat("x", 2*maxCookieBytes),
			Options{}, "more-cookie is larger than 65536 bytes"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, _, st, err := runPages(fixturePlan(t), tc.opts, tc.body)
			if reasonOf(err) != ReasonParse || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v (%s), want reason %s containing %q", err, reasonOf(err), ReasonParse, tc.want)
			}
			if !strings.HasPrefix(err.Error(), "show widget: ") {
				t.Errorf("err = %q, want the command first", err)
			}
			if len(c.samples) != 0 || st.Series != 0 || st.Pages != 0 {
				t.Errorf("emitted %d samples, stats %+v; want nothing", len(c.samples), st)
			}
		})
	}
}

func TestPageErrorCauses(t *testing.T) {
	t.Parallel()

	// A malformed reply is a parse error that keeps the decoder's error in its chain, quoted and cut.
	name := strings.Repeat("a", 3*maxDetailBytes)
	for _, body := range []string{"<rpc-reply>", "<rpc-reply><" + name + "></b></rpc-reply>"} {
		_, _, _, err := runPages(fixturePlan(t), Options{}, body)
		var fe *Error
		var se *xml.SyntaxError
		if !errors.As(err, &fe) || fe.Reason() != ReasonParse || fe.Command != fixtureCommand || !errors.As(err, &se) {
			t.Fatalf("%.40q: err = %#v, want a parse *Error of widget around an *xml.SyntaxError", body, err)
		}
		if msg := err.Error(); len(msg) > 2*maxDetailBytes || !strings.Contains(msg, `malformed XML: "XML syntax error`) {
			t.Errorf("%.40q: err = %.300q, want the cause quoted and cut", body, msg)
		}
	}
	// Reply text in an error message is quoted and cut.
	_, _, _, err := runPages(fixturePlan(t), Options{}, "<"+name+"\n/>")
	if msg := err.Error(); len(msg) > 2*maxDetailBytes || !strings.Contains(msg, `the root element is "aaa`) {
		t.Errorf("err = %.300q, want the name quoted and cut", msg)
	}

	// A failed read of the body is not a parse error: the caller classifies it with errors.Is.
	reset := errors.New("connection reset")
	for _, cause := range []error{reset, context.DeadlineExceeded, io.ErrUnexpectedEOF} {
		for _, data := range []string{"<rpc-reply><rpc><show><widget>", "<rpc-reply><rpc><show><widget>\xc3"} {
			run := fixturePlan(t).NewRun(Options{})
			page, err := run.Page(&failingReader{data: []byte(data), err: cause}, func(Sample) {})
			var fe *Error
			if errors.As(err, &fe) || !errors.Is(err, cause) || page != (Page{}) ||
				err.Error() != "show widget: read the reply: "+cause.Error() {
				t.Errorf("%v after %q: page %+v, err = %#v; want the read error wrapped", cause, data, page, err)
			}
			if _, again := run.Page(strings.NewReader(reply("")), func(Sample) {}); again != err {
				t.Errorf("%v: the next page gave %v, want the same error", cause, again)
			}
		}
	}
}

// TestPageFragmentedText checks that text split into many pieces by comments and processing instructions costs
// memory in proportion to the page, not to the square of a leaf's text: the text of an uptime part or a leaf stops
// growing at its cap. It is not parallel, so the allocation count is its own.
func TestPageFragmentedText(t *testing.T) {
	const fragments = 50_000
	frag := strings.Repeat("1<!---->", fragments) + strings.Repeat("1<?p?>", fragments)
	body := reply(`<summary><up><total-secs>` + frag + `</total-secs></up><total>` + frag + `</total></summary>`)
	pl := fixturePlan(t)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	c, _, st, err := runPages(pl, Options{}, body)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.samples) != 0 || st.BadValues != 2 {
		t.Errorf("emitted %d samples, stats %+v; want two bad values", len(c.samples), st)
	}
	// encoding/xml allocates about 60 bytes per token, 9 times this page; growing a part's text by copying it, as
	// before the cap, took 5 GB.
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 32*uint64(len(body)) {
		t.Errorf("allocated %d bytes for a page of %d bytes", alloc, len(body))
	}
}

func TestPageSeriesLimit(t *testing.T) {
	t.Parallel()

	pl := fixturePlan(t)
	readings := `<readings><reading>1</reading><reading>1</reading><reading>2</reading><reading>3</reading></readings>`
	tests := []struct {
		name      string
		max       int
		pages     []string
		wantErr   bool
		wantCount int
	}{
		{"under the cap, duplicates not counted", 3, []string{reply(readings)}, false, 3},
		{"over the cap", 2, []string{reply(readings)}, true, 2},
		{"over the cap on the second page", 3, []string{reply(readings), reply(`<readings><reading>4</reading></readings>`)},
			true, 3},
		{"no cap", 0, []string{reply(readings)}, false, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, _, st, err := runPages(pl, Options{MaxSeries: tc.max}, tc.pages...)
			if tc.wantErr != (err != nil) || (tc.wantErr && reasonOf(err) != ReasonSeriesLimit) {
				t.Fatalf("err = %v (%s), want series_limit: %v", err, reasonOf(err), tc.wantErr)
			}
			if len(c.samples) != tc.wantCount || st.Series != tc.wantCount {
				t.Errorf("emitted %d, series %d; want %d", len(c.samples), st.Series, tc.wantCount)
			}
		})
	}

	// A run that failed refuses every later page and emits nothing more.
	run := pl.NewRun(Options{MaxSeries: 1})
	c := &collector{}
	_, err := run.Page(strings.NewReader(reply(readings)), c.emit)
	if reasonOf(err) != ReasonSeriesLimit || !strings.Contains(err.Error(), "more than 1 series") {
		t.Fatalf("err = %v", err)
	}
	if _, again := run.Page(strings.NewReader(reply(readings)), c.emit); again != err {
		t.Errorf("second page err = %v, want the first error", again)
	}
	if len(c.samples) != 1 || run.Stats().Pages != 0 {
		t.Errorf("emitted %d samples, stats %+v; want 1 sample and no finished page", len(c.samples), run.Stats())
	}
}

func TestErrorText(t *testing.T) {
	t.Parallel()

	e := &Error{Command: "queue", reason: ReasonParse, Msg: "malformed XML"}
	if e.Error() != "show queue: malformed XML" || e.Reason() != ReasonParse || e.Unwrap() != nil {
		t.Errorf("error = %q, reason %q", e.Error(), e.Reason())
	}
}

func TestNewAndCompileErrors(t *testing.T) {
	t.Parallel()

	cat := loadCatalog(t)
	storage, _ := cat.Command("storage-element") // software only
	if _, err := New(storage, catalog.Appliance, Options{}); err == nil ||
		!strings.Contains(err.Error(), "isHWBroker") {
		t.Errorf("New(storage-element, appliance) = %v, want an error naming the broker kind", err)
	}
	if _, err := Compile(nil, catalog.Software); err == nil {
		t.Error("Compile(nil) succeeded")
	}
	run, err := New(fixtureCommandOf(fixtureTree()), catalog.Appliance, Options{})
	if err != nil || run.plan.Command() != fixtureCommand || run.opts.MaxPageBytes != DefaultMaxPageBytes {
		t.Errorf("New(widget) = %v, %v", run, err)
	}

	// Inconsistent catalogs fail Compile with the path concerned.
	tests := []struct {
		name  string
		build func() *catalog.ReplyNode
		want  string
	}{
		{"two children of one name", func() *catalog.ReplyNode {
			return fxElem("c", fxElem("e", fxLeaf("t", catalog.Text), fxLeaf("t", catalog.Number)))
		}, "c/e: two child elements named t"},
		{"label source missing", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxMetric("v", catalog.Number)), fxLabel(catalog.KeyLabel, "k", "name")))
		}, "c/r: label k: no source leaf: source name: c/r has no element name"},
		{"label without sources", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxMetric("v", catalog.Number)), fxLabel(catalog.KeyLabel, "k")))
		}, "c/r: label k: no source leaf"},
		{"label source not a leaf", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxElem("sub", fxMetric("v", catalog.Number))),
				fxLabel(catalog.AttrLabel, "a", "sub")))
		}, "c/r/sub is not a text, number or boolean leaf"},
		{"label source an uptime", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxMetric("v", catalog.Uptime)), fxLabel(catalog.AttrLabel, "a", "v")))
		}, "c/r/v is not a text, number or boolean leaf"},
		{"sibling with two sources", func() *catalog.ReplyNode {
			return fxElem("c", fxLeaf("s", catalog.Text), fxRow(fxElem("r", fxMetric("v", catalog.Number)),
				fxLabel(catalog.SiblingLabel, "s", "s", "t")))
		}, "a sibling label needs exactly one source, has 2"},
		{"sibling on the command", func() *catalog.ReplyNode {
			n := fxElem("c", fxMetric("v", catalog.Number))
			n.Labels = []catalog.Label{fxLabel(catalog.SiblingLabel, "s", "s")}
			return n
		}, "the command element has no siblings"},
		{"label source through a row", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxMetric("v", catalog.Number),
				fxElem("subs", fxRow(fxElem("sub", fxLeaf("n", catalog.Text))))),
				fxLabel(catalog.KeyLabel, "k", "missing", "subs/sub/n")))
		}, "c/r: label k: source subs/sub/n passes through the row c/r/subs/sub"},
		{"sibling below a row", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxLeaf("s", catalog.Text),
				fxRow(fxElem("q", fxMetric("v", catalog.Number)), fxLabel(catalog.SiblingLabel, "s", "s")))))
		}, "a sibling label below a row (c/r) is not supported"},
		{"sibling source missing", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxMetric("v", catalog.Number)), fxLabel(catalog.SiblingLabel, "s", "s")))
		}, "sibling source s is not a text, number or boolean leaf of c"},
		{"text role on a node", func() *catalog.ReplyNode {
			return fxElem("c", fxRow(fxElem("r", fxLeaf("t", catalog.Text)), fxLabel(catalog.TextLabel, "t", "t")))
		}, `role "text" cannot be declared on a node`},
		{"metric on an element with children", func() *catalog.ReplyNode {
			n := fxElem("c", fxElem("e", fxLeaf("t", catalog.Text)))
			n.Children[0].Metric = &catalog.Metric{Kind: catalog.Gauge}
			return n
		}, "c/e: metric fx.c.e on an element with children"},
		{"text metric without states", func() *catalog.ReplyNode {
			return fxElem("c", fxMetric("t", catalog.Text))
		}, "metric fx.c.t on a text leaf without states"},
		{"info text with another role", func() *catalog.ReplyNode {
			n := fxElem("c", fxLeaf("t", catalog.Text))
			n.Info = &catalog.Metric{Text: []catalog.Label{fxLabel(catalog.AttrLabel, "t", "t")}}
			return n
		}, `label t has role "attr", want "text"`},
		{"info text source missing", func() *catalog.ReplyNode {
			n := fxElem("c", fxLeaf("t", catalog.Text))
			n.Info = &catalog.Metric{Text: []catalog.Label{fxLabel(catalog.TextLabel, "t", "u")}}
			return n
		}, "info metric fx.c.info: label t: no source leaf"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Compile(fixtureCommandOf(tc.build()), catalog.Software)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "catalog inconsistent") {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}

	// Label lists that differ from the node chain.
	mismatch := func(info bool) *catalog.Command {
		n := fxElem("c", fxLeaf("t", catalog.Text), fxMetric("v", catalog.Number))
		if info {
			n.Info = &catalog.Metric{Text: []catalog.Label{fxLabel(catalog.TextLabel, "t", "t")}}
		}
		cmd := fixtureCommandOf(n)
		n.Children[1].Metric.Labels = []string{"x"}
		if info {
			n.Children[1].Metric.Labels = nil
			n.Info.Labels = nil
		}
		return cmd
	}
	for _, info := range []bool{false, true} {
		if _, err := Compile(mismatch(info), catalog.Software); err == nil || !strings.Contains(err.Error(), "has labels") {
			t.Errorf("label mismatch (info %v): err = %v", info, err)
		}
	}
}
