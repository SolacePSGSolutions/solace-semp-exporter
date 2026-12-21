package parity_test

// Unit tests of the matching helpers on small hand-made inputs, and a fast end-to-end check of the draft of two
// small targets (the full draft needs PARITY_DRAFT=1).

import (
	"reflect"
	"strings"
	"testing"
)

func mustLeaves(t *testing.T, reply string) ([]leaf, map[string]bool) {
	t.Helper()
	leaves, rows, err := walkReply(reply)
	if err != nil {
		t.Fatal(err)
	}
	return leaves, rows
}

const miniReply = `<rpc-reply semp-version="x"><rpc><show><q><rows>` +
	`<row><name>a</name><n>10</n><b>true</b></row>` +
	`<row><name>b</name><n>20</n><b>false</b></row>` +
	`</rows><total>5</total></q></show></rpc><execute-result code="ok"/></rpc-reply>`

func TestWalkReplyLeavesAndRows(t *testing.T) {
	t.Parallel()
	leaves, rows := mustLeaves(t, miniReply)
	want := []leaf{{"q/rows/row/name", "a"}, {"q/rows/row/n", "10"}, {"q/rows/row/b", "true"},
		{"q/rows/row/name", "b"}, {"q/rows/row/n", "20"}, {"q/rows/row/b", "false"}, {"q/total", "5"}}
	if !reflect.DeepEqual(leaves, want) {
		t.Errorf("leaves = %v; want %v", leaves, want)
	}
	if !rows["q/rows/row"] || rows["q/total"] || len(rows) != 1 {
		t.Errorf("rows = %v; want only q/rows/row", rows)
	}
}

func TestRewriteLeaves(t *testing.T) {
	t.Parallel()
	got, err := rewriteLeaves(miniReply, map[string]bool{"q/rows/row/b": true}, func(old string) string {
		return "<" + old + ">"
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "<b>&lt;true&gt;</b>") || !strings.Contains(got, "<n>10</n>") {
		t.Errorf("rewritten reply = %s; want b rewritten (escaped) and n untouched", got)
	}
	leaves, _ := mustLeaves(t, got)
	if len(leaves) != 7 {
		t.Errorf("rewritten reply has %d leaves; want 7", len(leaves))
	}
}

func TestValueCandidates(t *testing.T) {
	t.Parallel()
	idx := newLeafIndex([]leaf{{"a/x", "7"}, {"a/y", "12"}, {"a/z", "56"}, {"a/dup1", "9"}, {"a/dup2", "9"}, {"a/pct", "40"}})
	tests := []struct {
		name  string
		value float64
		h     hint
		want  []valueSrc
	}{
		{"direct", 7, hint{}, []valueSrc{{Path: "a/x"}}},
		{"kb to bytes", 7 * 1024, hint{}, []valueSrc{{Path: "a/x", Scale: 1024}}},
		{"mb to bytes", 12 * 1048576, hint{}, []valueSrc{{Path: "a/y", Scale: 1048576}}},
		{"gb to bytes", 7 * 1073741824, hint{}, []valueSrc{{Path: "a/x", Scale: 1073741824}}},
		{"millions", 12 * 1000000, hint{}, []valueSrc{{Path: "a/y", Scale: 1000000}}},
		{"divided by a million", 12.0 / 1e6, hint{}, []valueSrc{{Path: "a/y", Scale: scaleDiv1e6}}},
		{"trimlast with scale", 5 * 1000000, hint{Parse: true, TrimLast: true}, []valueSrc{{Path: "a/z", Scale: 1000000, Fn: "trimlast"}}},
		{"parsed text", 40, hint{Parse: true}, []valueSrc{{Path: "a/pct", Fn: "number"}}},
		{"ambiguous", 9, hint{}, []valueSrc{{Path: "a/dup1"}, {Path: "a/dup2"}}},
		{"computed", 19, hint{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := valueCandidates(idx, tt.value, tt.h); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("valueCandidates(%v) = %v; want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestIntersectKeepsOnlyCommonSources(t *testing.T) {
	t.Parallel()
	a, b, c := valueSrc{Path: "a"}, valueSrc{Path: "b"}, valueSrc{Path: "c"}
	got := intersectValues([][]valueSrc{{a, b}, {b, c}, {b}})
	if !reflect.DeepEqual(got, []valueSrc{b}) {
		t.Errorf("intersectValues = %v; want only b", got)
	}
	if got := intersectValues([][]valueSrc{{a}, {b}}); len(got) != 0 {
		t.Errorf("intersectValues of disjoint sets = %v; want none", got)
	}
	if got := intersectStrings([][]string{{"x", "y"}, {"y"}}); !reflect.DeepEqual(got, []string{"y"}) {
		t.Errorf("intersectStrings = %v; want [y]", got)
	}
}

func TestSplitJoin(t *testing.T) {
	t.Parallel()
	idx := newLeafIndex([]leaf{{"a/vpn", "11"}, {"a/name", "22"}, {"a/dupe", "33"}, {"a/dupe2", "33"}})
	j, pa, pb, ok := splitJoin(idx, "11/22")
	if !ok || j.Sep != "/" || pa != "a/vpn" || pb != "a/name" {
		t.Errorf("splitJoin(11/22) = %v %q %q %v; want a/vpn / a/name", j, pa, pb, ok)
	}
	if _, _, _, ok := splitJoin(idx, "11/33"); ok {
		t.Error("splitJoin with an ambiguous part must not place the label")
	}
	if _, _, _, ok := splitJoin(idx, "1122"); ok {
		t.Error("splitJoin without a separator must not place the label")
	}
}

func TestFixLabelOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		labels     []string
		src        []string
		want       []string
		wantMoved  []int
		wantChange bool
	}{
		{
			name:       "client details rotated",
			labels:     []string{"vpn_name", "client_name", "client_username", "client_profile", "acl_profile"},
			src:        []string{"c/message-vpn", "c/name", "c/profile", "c/acl-profile", "c/client-username"},
			want:       []string{"c/message-vpn", "c/name", "c/client-username", "c/profile", "c/acl-profile"},
			wantMoved:  []int{2, 3, 4},
			wantChange: true,
		},
		{
			name:       "bridge remote vpn and local queue swapped",
			labels:     []string{"vpn_name", "local_queue_name", "remote_vpn_name", "remote_router"},
			src:        []string{"b/local-vpn-name", "b/r/vpn-name", "b/local-queue-name", "b/r/router-name"},
			want:       []string{"b/local-vpn-name", "b/local-queue-name", "b/r/vpn-name", "b/r/router-name"},
			wantMoved:  []int{1, 2},
			wantChange: true,
		},
		{
			name:   "right order is left alone",
			labels: []string{"vpn_name", "client_name", "client_username"},
			src:    []string{"c/message-vpn", "c/name", "c/client-username"},
		},
		{
			name:   "a mismatch nothing else explains is left alone",
			labels: []string{"vpn_name", "remote_router"},
			src:    []string{"b/local-vpn-name", "b/router-name"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, moved, ok := fixLabelOrder(tt.labels, tt.src)
			if ok != tt.wantChange || (ok && (!reflect.DeepEqual(got, tt.want) || !reflect.DeepEqual(moved, tt.wantMoved))) {
				t.Errorf("fixLabelOrder = %v %v %v; want %v %v %v", got, moved, ok, tt.want, tt.wantMoved, tt.wantChange)
			}
		})
	}
}

func TestParseStatesAndPatterns(t *testing.T) {
	t.Parallel()
	rules, err := parseStates("# comment\n\na/b/state Down=0 Up=1 \"Shutting Down=2\" =3 -=4\nx/*/y Yes=1 No=0\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []stateEntry{{"Down", 0}, {"Up", 1}, {"Shutting Down", 2}, {"", 3}, {"-", 4}}
	if len(rules) != 2 || rules[0].Pattern != "a/b/state" || !reflect.DeepEqual(rules[0].Entries, want) {
		t.Errorf("parseStates = %+v; want entries %v", rules, want)
	}
	if rules[1].Entries[0].Text != "No" {
		t.Errorf("entries are not sorted by number: %v", rules[1].Entries)
	}
	if _, err := parseStates("a/b nonumber\n"); err == nil {
		t.Error("parseStates accepted a field without =number")
	}
	for pattern, p := range map[string]string{"a/*/c": "a/b/c", "a/**/c": "a/b/d/c", "a/**": "a", "a/*-rate": "a/x-rate"} {
		if !matchPattern(pattern, p) {
			t.Errorf("matchPattern(%q, %q) = false; want true", pattern, p)
		}
	}
	for pattern, p := range map[string]string{"a/*/c": "a/c", "a/b": "a/b/c", "a/*-rate": "a/rate"} {
		if matchPattern(pattern, p) {
			t.Errorf("matchPattern(%q, %q) = true; want false", pattern, p)
		}
	}
}

func TestNearest(t *testing.T) {
	t.Parallel()
	sibs := []string{"transaction-requests", "transaction-requests-fail", "other"}
	if got := nearest("transaction-request-fail", sibs, 2); got != "transaction-requests-fail" {
		t.Errorf("nearest = %q; want transaction-requests-fail", got)
	}
	if got := nearest("nothing-alike", sibs, 2); got != "" {
		t.Errorf("nearest of a distant name = %q; want none", got)
	}
	if got := nearest("ab", []string{"ac", "ad"}, 2); got != "" {
		t.Errorf("nearest of a tie = %q; want none", got)
	}
}

func TestSourceHints(t *testing.T) {
	t.Parallel()
	args := splitArgs(`MetricDesc["A"]["b"], prometheus.GaugeValue, math.Round(x.Y*1048576.0), vpn, fmt.Sprintf("%d, %d", 1, 2))`)
	want := []string{`MetricDesc["A"]["b"]`, "prometheus.GaugeValue", "math.Round(x.Y*1048576.0)", "vpn", `fmt.Sprintf("%d, %d", 1, 2)`}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("splitArgs = %q; want %q", args, want)
	}
	if splitArgs("a, b") != nil {
		t.Error("splitArgs of a call that continues on the next line must give nothing")
	}
	h := hintOf("value*1000000", []string{"if value, err := strconv.ParseFloat(q[:len(q)-1], 64); err == nil {"})
	if !h.Parse || !h.TrimLast || h.Round {
		t.Errorf("hintOf = %+v; want Parse and TrimLast", h)
	}
	if h := hintOf("encodeMetricMulti(a, []string{\"x\"})", nil); !h.Enum {
		t.Errorf("hintOf = %+v; want Enum", h)
	}
}

func TestEnumNamesAreUniqueAndStable(t *testing.T) {
	t.Parallel()
	k1, k2 := enumKey([]string{"Down", "Up"}), enumKey([]string{"No", "Yes"})
	drafts := []targetDraft{{Metrics: []placedMetric{
		{ValueOK: true, Value: valueSrc{Path: "a/state", Fn: "enum", Enum: k1}},
		{ValueOK: true, Value: valueSrc{Path: "b/state", Fn: "enum", Enum: k2}},
		{ValueOK: true, Value: valueSrc{Path: "c/state", Fn: "enum", Enum: k1}},
	}}}
	names, order := enumNames(drafts)
	if names[k1] != "state" || names[k2] != "b_state" || len(order) != 2 {
		t.Errorf("enumNames = %v %v; want state for the first list and b_state for the clash", names, order)
	}
}

// TestDraftIsDeterministicAndPlaces drafts two small targets twice with the catalog: the text is the same and holds
// the placed values, a label, an enumeration, and the fixed misspelled tag of the memory subscription percent.
func TestDraftIsDeterministicAndPlaces(t *testing.T) {
	t.Parallel()
	env := newDraftEnv(t, true)
	render := func() string {
		var drafts []targetDraft
		for _, tg := range targets {
			if tg.Name != "Memory" && tg.Name != "Redundancy" {
				continue
			}
			tg.form = tg.Name
			d, err := env.draftTarget(tg)
			if err != nil {
				t.Fatal(err)
			}
			drafts = append(drafts, d)
		}
		return renderDraft(drafts) + renderUnplaced(drafts)
	}
	first := render()
	if second := render(); second != first {
		t.Error("two drafts of the same targets differ")
	}
	for _, want := range []string{
		"labels Memory_1 memory_type=memory/physical-memory/memory-info/type",
		"metric solace_system_memory_physical_used_kb gauge memory/physical-memory/memory-info/used-in-kb labels=Memory_1",
		"metric solace_system_memory_subscription_usage_percent gauge memory/subscription-memory-usage-percent ",
		"# bug fix: value read from memory/SubscriptionUsagePercent",
		"enum config_status Disabled Enabled Shutdown",
		"only=appliance",
		"| bugfix |",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("draft lacks %q", want)
		}
	}
}
