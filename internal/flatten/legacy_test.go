package flatten

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// The legacy fixture: targets over the widget command (see helper_test.go). Label sets:
//
//	w: vpn_name <- widgets/widget/message-vpn, widget <- widgets/widget/name
//	c: k const x, h host of name, j join of name "/" message-vpn, i index of the widget row
//	p: widget <- the widget's name, part <- parts/part/index
const (
	lwName = "widget/widgets/widget/name"
	lwVpn  = "widget/widgets/widget/message-vpn"
	lwRow  = "widget/widgets/widget"
)

func lwSets() []*catalog.LegacySet {
	path := func(name string, p string) catalog.LegacyLabel {
		return catalog.LegacyLabel{Name: name, Kind: catalog.SourcePath, Paths: []string{p}}
	}
	return []*catalog.LegacySet{
		{Name: "w", Labels: []catalog.LegacyLabel{path("vpn_name", lwVpn), path("widget", lwName)}},
		{Name: "c", Labels: []catalog.LegacyLabel{
			{Name: "k", Kind: catalog.SourceConst, Text: "x"},
			{Name: "h", Kind: catalog.SourceHost, Paths: []string{lwName}},
			{Name: "j", Kind: catalog.SourceJoin, Paths: []string{lwName, lwVpn}, Seps: []string{"/"}},
			{Name: "i", Kind: catalog.SourceIndex, Paths: []string{lwRow}},
		}},
		{Name: "p", Labels: []catalog.LegacyLabel{path("widget", lwName), path("part", lwRow+"/parts/part/index")}},
		{Name: "pn", Labels: []catalog.LegacyLabel{path("widget", lwName), path("note", "widget/summary/note")}},
		{Name: "d", Labels: []catalog.LegacyLabel{{Name: "cn", Kind: catalog.SourceDerive, Paths: []string{"widget/summary/note"},
			Func: "cert_common_name"}}},
	}
}

func lwFilter(name string, op catalog.LegacyOp, path, text string) *catalog.LegacyFilter {
	return &catalog.LegacyFilter{Name: name, Conds: []catalog.LegacyCond{{Path: path, Op: op, Text: text}}}
}

func lwFilters() []*catalog.LegacyFilter {
	return []*catalog.LegacyFilter{
		lwFilter("eq", catalog.OpEqual, lwName, "b"),
		lwFilter("has", catalog.OpContain, lwName, "a:"),
		lwFilter("ne", catalog.OpDiffer, lwName, "b"),
		lwFilter("parts", catalog.OpPresent, lwRow+"/parts/part", ""),
		lwFilter("noparts", catalog.OpAbsent, lwRow+"/parts/part", ""),
		lwFilter("eqabsent", catalog.OpEqual, "widget/primary/hits", ""),
		{Name: "both", Conds: []catalog.LegacyCond{{Path: lwName, Op: catalog.OpContain, Text: "a"},
			{Path: lwVpn, Op: catalog.OpEqual, Text: "v2"}}},
	}
}

func lwTarget(name string, ms ...*catalog.LegacyMetric) *catalog.LegacyTarget {
	return &catalog.LegacyTarget{Name: name, Form: fixtureCommand, Platform: catalog.Both, Sets: lwSets(),
		Filters: lwFilters(), Metrics: ms}
}

func lwPath(name, path string) *catalog.LegacyMetric {
	return &catalog.LegacyMetric{Name: name, Kind: catalog.Gauge, Help: "Help of " + name + ".",
		Value: catalog.LegacyValue{Kind: catalog.ValuePath, Paths: []string{path}}, Only: catalog.Both}
}

func lwValue(name string, v catalog.LegacyValue) *catalog.LegacyMetric {
	return &catalog.LegacyMetric{Name: name, Kind: catalog.Gauge, Help: "Help of " + name + ".", Value: v, Only: catalog.Both}
}

// with returns m with its set and filter.
func with(m *catalog.LegacyMetric, set, filter string) *catalog.LegacyMetric {
	m.Set, m.Filter = set, filter
	return m
}

func legacyPlanOf(t testing.TB, targets ...*catalog.LegacyTarget) *Plan {
	t.Helper()
	cmd := fixtureCommandOf(fixtureTree())
	cmd.Legacy = targets
	pl, err := Compile(cmd, catalog.Software, WithLegacy(targets))
	if err != nil {
		t.Fatal(err)
	}
	return pl
}

// legacyLines renders the samples as sorted "<name>{label="value",...} <value>" lines.
func legacyLines(samples []Sample) []string {
	out := make([]string, 0, len(samples))
	for _, s := range samples {
		var b strings.Builder
		b.WriteString(s.Legacy.Name)
		if len(s.Labels) > 0 {
			b.WriteByte('{')
			for i, v := range s.Labels {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(s.Legacy.Labels[i] + "=" + strconv.Quote(v))
			}
			b.WriteByte('}')
		}
		b.WriteString(" " + strconv.FormatFloat(s.Value, 'g', -1, 64))
		out = append(out, b.String())
	}
	slices.Sort(out)
	return out
}

const lwSummary = `<summary><total>10</total><healthy>Yes</healthy><up><days>0</days><hours>0</hours><mins>0</mins>` +
	`<secs>0</secs><total-secs>7</total-secs></up><state>Up</state><note>12%</note></summary>`

const lwWidgets = `<widgets><widget><name>a:80</name><message-vpn>v1</message-vpn><count>3</count><parts><part><index>1</index>` +
	`<size>5</size></part></parts></widget><widget><name>b</name><message-vpn>v2</message-vpn><count>4</count></widget></widgets>`

func TestLegacyPlanValues(t *testing.T) {
	t.Parallel()

	rowW := func(m *catalog.LegacyMetric) *catalog.LegacyMetric { return with(m, "w", "") }
	count := lwPath("solace_t", "widget/widgets/widget/count")
	scaled := rowW(lwPath("solace_t", "widget/widgets/widget/count"))
	scaled.Scale, scaled.Div, scaled.Round = 2, 4, true
	tests := []struct {
		name    string
		m       *catalog.LegacyMetric
		content string
		want    []string
		bad     int
	}{
		{"path per row", rowW(count), lwWidgets,
			[]string{`solace_t{vpn_name="v1",widget="a:80"} 3`, `solace_t{vpn_name="v2",widget="b"} 4`}, 0},
		{"scale, div and round in order", scaled, lwWidgets,
			[]string{`solace_t{vpn_name="v1",widget="a:80"} 2`, `solace_t{vpn_name="v2",widget="b"} 2`}, 0},
		{"every label source", with(lwPath("solace_t", "widget/widgets/widget/count"), "c", ""), lwWidgets,
			[]string{`solace_t{k="x",h="a",j="a:80/v1",i="0"} 3`, `solace_t{k="x",h="b",j="b/v2",i="1"} 4`}, 0},
		{"number leaf", lwPath("solace_t", "widget/summary/total"), lwSummary, []string{`solace_t 10`}, 0},
		{"boolean leaf", lwPath("solace_t", "widget/summary/healthy"), lwSummary, []string{`solace_t 1`}, 0},
		{"uptime leaf", lwPath("solace_t", "widget/summary/up"), lwSummary, []string{`solace_t 7`}, 0},
		{"enum position", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueEnum,
			Paths: []string{"widget/summary/state"}, Enum: []string{"Down", "up"}}), lwSummary, []string{`solace_t 1`}, 0},
		{"enum not listed", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueEnum,
			Paths: []string{"widget/summary/state"}, Enum: []string{"Down", "Other"}}), lwSummary, []string{`solace_t -1`}, 0},
		{"contains", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueContains,
			Paths: []string{"widget/summary/note"}, Text: "%"}), lwSummary, []string{`solace_t 1`}, 0},
		{"contains not", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueContains,
			Paths: []string{"widget/summary/note"}, Text: "x"}), lwSummary, []string{`solace_t 0`}, 0},
		{"number of a text leaf", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueNumber,
			Paths: []string{"widget/summary/note"}}), lwSummary, []string{`solace_t 12`}, 0},
		{"number of a bad text drops the sample", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueNumber,
			Paths: []string{"widget/summary/note"}}), `<summary><note>abc</note></summary>`, nil, 1},
		{"number of a bad text with bad=0", func() *catalog.LegacyMetric {
			m := lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueNumber, Paths: []string{"widget/summary/note"}})
			m.BadZero = true
			return m
		}(), `<summary><note>abc</note></summary>`, []string{`solace_t 0`}, 0},
		{"trimlast", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueTrimLast,
			Paths: []string{"widget/summary/note"}}), lwSummary, []string{`solace_t 12`}, 0},
		{"trimlast of an empty text", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueTrimLast,
			Paths: []string{"widget/summary/note"}}), `<summary><note></note></summary>`, nil, 1},
		{"trimlast of a bad text", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueTrimLast,
			Paths: []string{"widget/summary/note"}}), `<summary><note>ab</note></summary>`, nil, 1},
		{"const per row", with(lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueConst, Const: 7}), "w", ""), lwWidgets,
			[]string{`solace_t{vpn_name="v1",widget="a:80"} 7`, `solace_t{vpn_name="v2",widget="b"} 7`}, 0},
		{"const without a row", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueConst, Const: 1}), lwSummary,
			[]string{`solace_t 1`}, 0},
		{"count of rows", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueCount, Paths: []string{lwRow}}),
			lwWidgets, []string{`solace_t 2`}, 0},
		{"count of no rows", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueCount, Paths: []string{lwRow}}),
			lwSummary, []string{`solace_t 0`}, 0},
		{"count of parts per widget", with(lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueCount,
			Paths: []string{lwRow + "/parts/part"}}), "w", ""), lwWidgets,
			[]string{`solace_t{vpn_name="v1",widget="a:80"} 1`, `solace_t{vpn_name="v2",widget="b"} 0`}, 0},
		{"any, present", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueAny, Paths: []string{lwRow}}),
			lwWidgets, []string{`solace_t 1`}, 0},
		{"any, absent", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueAny, Paths: []string{lwRow}}),
			lwSummary, []string{`solace_t 0`}, 0},
		{"derive of one leaf", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive, Func: "version_number",
			Paths: []string{"widget/summary/note"}}), `<summary><note>soltr_10.2.1.14</note></summary>`,
			[]string{`solace_t 1.0002001014e+10`}, 0},
		{"derive with an absent leaf reads empty", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive,
			Func: "sum", Paths: []string{"widget/summary/total", "widget/primary/hits"}}), lwSummary, []string{`solace_t 10`}, 0},
		{"derive of absent leaves emits nothing", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive,
			Func: "sum", Paths: []string{"widget/primary/hits"}}), lwSummary, nil, 0},
		{"derive that fails", lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive, Func: "sum",
			Paths: []string{"widget/summary/note"}}), lwSummary, nil, 1},
		{"derive that fails with bad=0", func() *catalog.LegacyMetric {
			m := lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive, Func: "sum",
				Paths: []string{"widget/summary/note"}})
			m.BadZero = true
			return m
		}(), lwSummary, []string{`solace_t 0`}, 0},
		{"absent leaf emits nothing", lwPath("solace_t", "widget/primary/hits"), lwSummary, nil, 0},
		{"unparsable number", lwPath("solace_t", "widget/summary/total"), `<summary><total>abc</total></summary>`, nil, 1},
		{"unparsable number with bad=0", func() *catalog.LegacyMetric {
			m := lwPath("solace_t", "widget/summary/total")
			m.BadZero = true
			return m
		}(), `<summary><total>abc</total></summary>`, []string{`solace_t 0`}, 0},
		{"leaf with child elements", lwPath("solace_t", "widget/summary/total"), `<summary><total><x/>1</total></summary>`, nil, 1},
		{"text longer than the limit", lwPath("solace_t", "widget/summary/total"),
			`<summary><total>` + strings.Repeat("1", maxTextBytes+1) + `</total></summary>`, nil, 1},
		{"first text of a repeated leaf wins", lwPath("solace_t", "widget/summary/total"),
			`<summary><total>10</total><total>20</total></summary>`, []string{`solace_t 10`}, 0},
		{"label from a derive function", with(lwPath("solace_t", "widget/summary/total"), "d", ""),
			`<summary><total>1</total><note>
Subject:
  CN=host.example
</note></summary>`, []string{`solace_t{cn="host.example"} 1`}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pl := legacyPlanOf(t, lwTarget("W", tt.m))
			c, _, st, err := runPages(pl, Options{}, reply(tt.content))
			if err != nil {
				t.Fatal(err)
			}
			if got := legacyLines(c.samples); !slices.Equal(got, tt.want) {
				t.Errorf("samples\n got %q\nwant %q", got, tt.want)
			}
			if st.BadValues != tt.bad {
				t.Errorf("%d bad values, want %d", st.BadValues, tt.bad)
			}
		})
	}
}

func TestLegacyPlanFilters(t *testing.T) {
	t.Parallel()

	a, b := `solace_t{vpn_name="v1",widget="a:80"} 3`, `solace_t{vpn_name="v2",widget="b"} 4`
	tests := []struct {
		filter string
		want   []string
	}{
		{"", []string{a, b}},
		{"eq", []string{b}},
		{"has", []string{a}},
		{"ne", []string{a}},
		{"parts", []string{a}},
		{"noparts", []string{b}},
		{"both", nil}, // a name containing "a" in vpn v2: none
	}
	for _, tt := range tests {
		t.Run("filter "+tt.filter, func(t *testing.T) {
			t.Parallel()
			pl := legacyPlanOf(t, lwTarget("W", with(lwPath("solace_t", "widget/widgets/widget/count"), "w", tt.filter)))
			c, _, _, err := runPages(pl, Options{}, reply(lwWidgets))
			if err != nil {
				t.Fatal(err)
			}
			if got := legacyLines(c.samples); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("equal on an absent leaf reads empty", func(t *testing.T) {
		t.Parallel()
		pl := legacyPlanOf(t, lwTarget("W", with(lwPath("solace_t", "widget/summary/total"), "", "eqabsent")))
		c, _, _, err := runPages(pl, Options{}, reply(lwSummary))
		if err != nil || len(c.samples) != 1 {
			t.Errorf("%v %v", c.samples, err)
		}
	})
}

// TestLegacyPlanRowBuffering feeds rows whose inputs arrive in every order and checks that the sample is the same.
func TestLegacyPlanRowBuffering(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
	}{
		{"label before value", `<widgets><widget><name>n</name><count>3</count></widget></widgets>`},
		{"value before label", `<widgets><widget><count>3</count><name>n</name></widget></widgets>`},
		{"unrelated elements in between", `<widgets><widget><count>3</count><info><owner>o</owner></info><parts>` +
			`<part><index>1</index></part></parts><name>n</name></widget></widgets>`},
	}
	pl := legacyPlanOf(t, lwTarget("W", with(lwPath("solace_t", "widget/widgets/widget/count"), "w", "")))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c, _, _, err := runPages(pl, Options{}, reply(tt.content))
			want := []string{`solace_t{vpn_name="",widget="n"} 3`}
			if got := legacyLines(c.samples); err != nil || !slices.Equal(got, want) {
				t.Errorf("%q %v, want %q", got, err, want)
			}
		})
	}
}

// TestLegacyPlanParksAtTheEnclosingRow has a metric of an inner row whose label comes from the outer row after the
// inner row has ended.
func TestLegacyPlanParksAtTheEnclosingRow(t *testing.T) {
	t.Parallel()

	m := with(lwPath("solace_part", lwRow+"/parts/part/size"), "p", "")
	pl := legacyPlanOf(t, lwTarget("W", m))
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{"outer label last", `<widgets><widget><parts><part><index>1</index><size>5</size></part><part><index>2</index>` +
			`<size>6</size></part></parts><name>a</name></widget><widget><name>b</name><parts><part><index>1</index>` +
			`<size>7</size></part></parts></widget></widgets>`,
			[]string{`solace_part{widget="a",part="1"} 5`, `solace_part{widget="a",part="2"} 6`, `solace_part{widget="b",part="1"} 7`}},
		{"outer label never comes", `<widgets><widget><parts><part><index>1</index><size>5</size></part></parts></widget></widgets>`,
			[]string{`solace_part{widget="",part="1"} 5`}},
		{"inner row without a label leaf", `<widgets><widget><name>a</name><parts><part><size>5</size></part></parts></widget></widgets>`,
			[]string{`solace_part{widget="a",part=""} 5`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c, _, _, err := runPages(pl, Options{}, reply(tt.content))
			if got := legacyLines(c.samples); err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("%q %v, want %q", got, err, tt.want)
			}
		})
	}
}

// TestLegacyPlanParksTwice has a definition wait at the widget row for the widget's name, and then at the command
// element for a note that comes at the end of the reply.
func TestLegacyPlanParksTwice(t *testing.T) {
	t.Parallel()

	pl := legacyPlanOf(t, lwTarget("W", with(lwPath("solace_part", lwRow+"/parts/part/size"), "pn", "")))
	content := `<widgets><widget><parts><part><index>1</index><size>5</size></part></parts><name>a</name></widget>` +
		`<widget><name>b</name><parts><part><size>6</size></part></parts></widget></widgets><summary><note>nn</note></summary>`
	c, _, _, err := runPages(pl, Options{}, reply(content))
	want := []string{`solace_part{widget="a",note="nn"} 5`, `solace_part{widget="b",note="nn"} 6`}
	if got := legacyLines(c.samples); err != nil || !slices.Equal(got, want) {
		t.Errorf("%q %v, want %q", got, err, want)
	}
}

func TestLegacyPlanCountsWaitForTheEnclosingElement(t *testing.T) {
	t.Parallel()

	// A count of parts per widget is known when the widget ends, whatever the label's position.
	m := with(lwValue("solace_n", catalog.LegacyValue{Kind: catalog.ValueCount, Paths: []string{lwRow + "/parts/part"}}), "w", "")
	pl := legacyPlanOf(t, lwTarget("W", m))
	content := `<widgets><widget><parts><part><index>1</index></part><part><index>2</index></part></parts>` +
		`<name>a</name><message-vpn>v</message-vpn></widget></widgets>`
	c, _, _, err := runPages(pl, Options{}, reply(content))
	want := []string{`solace_n{vpn_name="v",widget="a"} 2`}
	if got := legacyLines(c.samples); err != nil || !slices.Equal(got, want) {
		t.Errorf("%q %v, want %q", got, err, want)
	}
}

func TestLegacyPlanSampleDefinition(t *testing.T) {
	t.Parallel()

	m := with(lwPath("solace_c_total", "widget/widgets/widget/count"), "w", "")
	m.Kind = catalog.Counter
	pl := legacyPlanOf(t, lwTarget("W", m))
	c, _, st, err := runPages(pl, Options{}, reply(lwWidgets))
	if err != nil || len(c.samples) != 2 || st.Series != 2 {
		t.Fatalf("%v %+v %v", c.samples, st, err)
	}
	s := c.samples[0]
	if s.Metric != nil || s.Legacy == nil || s.Legacy.Name != "solace_c_total" || !s.Legacy.Counter ||
		s.Legacy.Help != "Help of solace_c_total." || !slices.Equal(s.Legacy.Labels, []string{"vpn_name", "widget"}) {
		t.Errorf("%+v", s.Legacy)
	}
}

func TestLegacyPlanDuplicatesAndSeriesCap(t *testing.T) {
	t.Parallel()

	m := with(lwPath("solace_t", "widget/widgets/widget/count"), "w", "")
	twice := `<widgets><widget><name>a</name><message-vpn>v</message-vpn><count>1</count></widget>` +
		`<widget><name>a</name><message-vpn>v</message-vpn><count>2</count></widget></widgets>`
	t.Run("a repeated series keeps the first", func(t *testing.T) {
		t.Parallel()
		c, _, st, err := runPages(legacyPlanOf(t, lwTarget("W", m)), Options{}, reply(twice))
		want := []string{`solace_t{vpn_name="v",widget="a"} 1`}
		if got := legacyLines(c.samples); err != nil || !slices.Equal(got, want) || st.DuplicateSeries != 1 {
			t.Errorf("%q %v %+v", got, err, st)
		}
	})
	t.Run("two targets with one name and labels", func(t *testing.T) {
		t.Parallel()
		other := with(lwPath("solace_t", "widget/widgets/widget/count"), "w", "")
		pl := legacyPlanOf(t, lwTarget("A", m), lwTarget("B", other))
		c, _, st, err := runPages(pl, Options{}, reply(lwWidgets))
		if err != nil || len(c.samples) != 2 || st.DuplicateSeries != 2 {
			t.Errorf("%q %v %+v", legacyLines(c.samples), err, st)
		}
	})
	t.Run("the cap fails the run", func(t *testing.T) {
		t.Parallel()
		_, _, _, err := runPages(legacyPlanOf(t, lwTarget("W", m)), Options{MaxSeries: 1}, reply(lwWidgets))
		if reasonOf(err) != ReasonSeriesLimit {
			t.Errorf("%v", err)
		}
	})
	t.Run("a long label drops the sample", func(t *testing.T) {
		t.Parallel()
		content := `<widgets><widget><name>` + strings.Repeat("n", maxTextBytes+1) + `</name><count>1</count></widget></widgets>`
		c, _, st, err := runPages(legacyPlanOf(t, lwTarget("W", m)), Options{}, reply(content))
		if err != nil || len(c.samples) != 0 || st.LongLabels != 1 {
			t.Errorf("%q %v %+v", legacyLines(c.samples), err, st)
		}
	})
	t.Run("a series of an earlier page with the same value is dropped silently", func(t *testing.T) {
		t.Parallel()
		page := reply(`<summary><total>10</total></summary>`)
		pl := legacyPlanOf(t, lwTarget("W", lwPath("solace_t", "widget/summary/total")))
		c, _, st, err := runPages(pl, Options{}, page, page)
		if err != nil || len(c.samples) != 1 || st.PageRepeats != 1 {
			t.Errorf("%q %v %+v", legacyLines(c.samples), err, st)
		}
	})
}

func TestLegacyPlanOnlyAndNewPlanUnchanged(t *testing.T) {
	t.Parallel()

	appliance := lwPath("solace_a", "widget/summary/total")
	appliance.Only = catalog.Appliance
	pl := legacyPlanOf(t, lwTarget("W", appliance, lwPath("solace_b", "widget/summary/total")))
	c, _, _, err := runPages(pl, Options{}, reply(lwSummary))
	if got := legacyLines(c.samples); err != nil || !slices.Equal(got, []string{"solace_b 10"}) {
		t.Errorf("%q %v", got, err)
	}
	// Without WithLegacy the same command writes the catalog's metrics only.
	cmd := fixtureCommandOf(fixtureTree())
	cmd.Legacy = []*catalog.LegacyTarget{lwTarget("W", appliance)}
	plain, err := Compile(cmd, catalog.Software)
	if err != nil {
		t.Fatal(err)
	}
	c, _, _, err = runPages(plain, Options{}, reply(lwSummary))
	if err != nil || len(c.samples) == 0 || c.samples[0].Legacy != nil {
		t.Errorf("%v %v", c.samples, err)
	}
}

func TestCompileLegacyErrors(t *testing.T) {
	t.Parallel()

	cmd := fixtureCommandOf(fixtureTree())
	good := lwPath("solace_t", "widget/summary/total")
	badTarget := func(f func(*catalog.LegacyTarget)) []*catalog.LegacyTarget {
		tg := lwTarget("W", good)
		f(tg)
		return []*catalog.LegacyTarget{tg}
	}
	tests := []struct {
		name    string
		targets []*catalog.LegacyTarget
		want    string
	}{
		{"no target", nil, "no legacy target"},
		{"another command", badTarget(func(t *catalog.LegacyTarget) { t.Form = "memory" }), "does not apply"},
		{"another platform", badTarget(func(t *catalog.LegacyTarget) { t.Platform = catalog.Appliance }), "does not apply"},
		{"unknown path", badTarget(func(t *catalog.LegacyTarget) {
			t.Metrics[0] = lwPath("solace_t", "widget/summary/nope")
		}), "no element nope"},
		{"leaf of the wrong kind", badTarget(func(t *catalog.LegacyTarget) {
			t.Metrics[0] = lwPath("solace_t", "widget/summary/note")
		}), "solace_t"},
		{"unknown derive function", badTarget(func(t *catalog.LegacyTarget) {
			t.Metrics[0] = lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive, Func: "nope",
				Paths: []string{"widget/summary/note"}})
		}), "derive function"},
		{"derive with the wrong number of leaves", badTarget(func(t *catalog.LegacyTarget) {
			t.Metrics[0] = lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueDerive, Func: "percent",
				Paths: []string{"widget/summary/total"}})
		}), "does not take 1"},
		{"unknown label derive function", badTarget(func(t *catalog.LegacyTarget) {
			t.Sets[4].Labels[0].Func = "nope"
			t.Metrics[0] = with(good, "d", "")
		}), "label"},
		{"join with the wrong separators", badTarget(func(t *catalog.LegacyTarget) {
			t.Sets[1].Labels[2].Seps = nil
			t.Metrics[0] = with(lwPath("solace_t", "widget/widgets/widget/count"), "c", "")
		}), "separators"},
		{"empty enum", badTarget(func(t *catalog.LegacyTarget) {
			t.Metrics[0] = lwValue("solace_t", catalog.LegacyValue{Kind: catalog.ValueEnum, Paths: []string{"widget/summary/state"}})
		}), "enum"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Compile(cmd, catalog.Software, WithLegacy(tt.targets))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%v, want %q", err, tt.want)
			}
		})
	}
}

func FuzzLegacyPage(f *testing.F) {
	for _, content := range []string{lwSummary, lwWidgets, `<widgets><widget><parts><part><size>1</size></part></parts></widget></widgets>`} {
		f.Add(reply(content))
	}
	m := with(lwPath("solace_part", lwRow+"/parts/part/size"), "p", "")
	cnt := with(lwValue("solace_n", catalog.LegacyValue{Kind: catalog.ValueCount, Paths: []string{lwRow + "/parts/part"}}), "w", "parts")
	pl := legacyPlanOf(f, lwTarget("W", m, cnt, with(lwPath("solace_t", "widget/widgets/widget/count"), "c", "has")))
	f.Fuzz(func(t *testing.T, page string) {
		run := pl.NewRun(Options{MaxSeries: 1000})
		_, _ = run.Page(strings.NewReader(page), func(Sample) {})
	})
}
