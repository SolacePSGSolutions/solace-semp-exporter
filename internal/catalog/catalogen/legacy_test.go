package catalogen

import (
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// A queue target the error cases build on: the label set Q is used by the metric a case adds.
const (
	lgTarget = "target Queue queue\nlabels Q queue_name=queue/queues/queue/name\n"
	lgPath   = "queue/queues/queue/info/quota-in-mb"
	lgText   = "queue/queues/queue/info/oper-status"
	lgMetric = "metric solace_x gauge " + lgPath + " labels=Q "
)

func buildLegacy(t *testing.T, content string) (*catalog.Catalog, error) {
	t.Helper()
	cat, _, err := build(fixture(t, map[string]string{"overrides/legacy.txt": content}))
	return cat, err
}

// TestLegacyFixtureBuild pins what the fixture's legacy.txt becomes: targets, forms, platforms, enums, labels,
// filters (branches of one name included) and options.
func TestLegacyFixtureBuild(t *testing.T) {
	cat := buildFixture(t, nil)
	q, _ := cat.Command("queue")
	if len(q.Legacy) != 1 || q.Legacy[0].Name != "Queue" || q.Legacy[0].Form != "queue" || q.Legacy[0].Platform != catalog.Both {
		t.Fatalf("queue targets: %+v", q.Legacy)
	}
	tg := q.Legacy[0]
	if len(tg.Sets) != 2 || tg.Sets[1].Name != "F" || tg.Sets[1].Labels[0].Kind != catalog.SourceIndex {
		t.Errorf("sets: %+v", tg.Sets)
	}
	if f := tg.FilterByName("Up"); f == nil || len(f.Conds) != 2 || f.Conds[0].Op != catalog.OpEqual || f.Conds[1].Op != catalog.OpDiffer {
		t.Errorf("a filter of two lines is one filter of two conditions: %+v", f)
	}
	var quota []*catalog.LegacyMetric
	for _, m := range tg.Metrics {
		if m.Name == "solace_q_quota" {
			quota = append(quota, m)
		}
	}
	if len(quota) != 2 || quota[0].Filter != "Up" || quota[1].Filter != "Down" || quota[0].Scale != 2 || quota[0].Div != 4 || !quota[0].Round {
		t.Errorf("branches of one name: %+v", quota)
	}
	var status *catalog.LegacyMetric
	for _, m := range tg.Metrics {
		if m.Name == "solace_q_status" {
			status = m
		}
	}
	if status == nil || status.Value.Kind != catalog.ValueEnum || status.Value.EnumName != "Status" ||
		strings.Join(status.Value.Enum, ",") != "Down,Up" {
		t.Errorf("enum metric: %+v", status)
	}
	h, _ := cat.Command("hostname")
	if len(h.Legacy) != 1 || h.Legacy[0].Platform != catalog.Software || h.Legacy[0].Metrics[1].Only != catalog.Software {
		t.Errorf("hostname target: %+v", h.Legacy)
	}
	// Selection: m.<Name> and show= lines.
	if got := q.LegacyTargetsFor("QueueV1", "queue", catalog.Software); len(got) != 1 {
		t.Errorf("m.QueueV1: %v", got)
	}
	if got := q.LegacyTargetsFor("Other", "queue", catalog.Software); got != nil {
		t.Errorf("m.Other: %v", got)
	}
	if got := q.LegacyTargetsFor("", "queue:x", catalog.Software); got != nil {
		t.Errorf("another form: %v", got)
	}
	if got := h.LegacyTargetsFor("", "hostname", catalog.Appliance); got != nil {
		t.Errorf("another platform: %v", got)
	}
}

func TestLegacyErrors(t *testing.T) {
	tests := []struct {
		name, content, want string
	}{
		{"unknown directive", "bogus x", `legacy.txt:1: unknown directive "bogus"`},
		{"labels outside a target", "labels Q a=b", "labels before the first target line"},
		{"enum without texts", "enum E", `want "enum <name> <text> <text> ...", got 2 field(s)`},
		{"enum twice", "enum E a\nenum E b", "legacy.txt:2: enum E is defined twice"},
		{"target without a form", "target Queue", "got 2 field(s)"},
		{"target twice", "target Queue queue\ntarget Queue queue", "legacy.txt:2: target Queue is defined twice (first at legacy.txt:1)"},
		{"unknown platform", "target Queue queue both", `unknown platform "both"`},
		{"form that does not resolve", "target Queue queue:nosuch", `the form "queue:nosuch" does not resolve`},
		{"unknown command", "target Q nosuch", `command "nosuch" is not in the catalog`},
		{"label set twice", lgTarget + "labels Q a=b", "label set Q is defined twice in target Queue"},
		{"label without a source", lgTarget + "labels Z a", `want <label>=<source>, got "a"`},
		{"join without separators", lgTarget + "labels Z a=join(x)", "want join(<path>"},
		{"join of two paths", lgTarget + "labels Z a=join(queue/queues/queue/name,queue/queues/queue/name)", "want join(<path>"},
		{"unknown source", lgTarget + "labels Z a=nosuch(x)", "unknown label source nosuch(...)"},
		{"index without a path", lgTarget + "labels Z a=index()", "malformed path"},
		{"bad label name", lgTarget + "labels Z 1a=queue/queues/queue/name", `label name "1a"`},
		{"label twice in a set", lgTarget + "labels Z a=queue/queues/queue/name a=queue/queues/queue/name", "label a appears twice in set Z"},
		{"filter without an operator", lgTarget + "filter F " + lgText, "got 3 field(s)"},
		{"unknown operator", lgTarget + "filter F " + lgText + " ?? x", `unknown operator "??"`},
		{"present with a text", lgTarget + "filter F " + lgText + " present x", "operator present takes no text"},
		{"metric too short", lgTarget + "metric a", "got 2 field(s)"},
		{"unknown kind", lgTarget + "metric solace_x sum " + lgPath + ` "h"`, `unknown metric kind "sum"`},
		{"bad metric name", lgTarget + "metric Bad-Name gauge " + lgPath + ` "h"`, `metric name "Bad-Name"`},
		{"bad help escape", lgTarget + "metric solace_x gauge " + lgPath + ` "\q"`, "bad escape"},
		{"unknown set", lgTarget + "metric solace_x gauge " + lgPath + ` labels=Z "h"`, `label set "Z" is not defined`},
		{"unknown filter", lgTarget + "metric solace_x gauge " + lgPath + ` filter=Z "h"`, `filter "Z" is not defined`},
		{"scale not a number", lgTarget + lgMetric + `scale=x "h"`, `option "scale=x": want a positive finite number`},
		{"div zero", lgTarget + lgMetric + `div=0 "h"`, `option "div=0"`},
		{"scale infinite", lgTarget + lgMetric + `scale=inf "h"`, `option "scale=inf"`},
		{"bad=1", lgTarget + lgMetric + `bad=1 "h"`, "bad takes 0 only"},
		{"only=both", lgTarget + lgMetric + `only=both "h"`, `want software or appliance, got "both"`},
		{"round with a value", lgTarget + lgMetric + `round=1 "h"`, "unknown option"},
		{"unknown option", lgTarget + lgMetric + `nosuch=1 "h"`, "unknown option"},
		{"option twice", lgTarget + lgMetric + `labels=Q "h"`, "labels is given twice"},
		{"unknown enum", lgTarget + "metric solace_x gauge enum(" + lgText + `,Nope) "h"`, `enum "Nope" is not defined`},
		{"enum without a name", lgTarget + "metric solace_x gauge enum(" + lgText + `) "h"`, "want enum(<path>,<enum>)"},
		{"unclosed call", lgTarget + "metric solace_x gauge enum(" + lgText + ` "h"`, "malformed expression"},
		{"const not a number", lgTarget + `metric solace_x gauge const(x) "h"`, "const wants a finite number"},
		{"const NaN", lgTarget + `metric solace_x gauge const(NaN) "h"`, "const wants a finite number"},
		{"contains without a text", lgTarget + "metric solace_x gauge contains(" + lgText + `) "h"`, "want contains(<path>,<text>)"},
		{"derive without leaves", lgTarget + `metric solace_x gauge derive(sum) "h"`, "want derive(<func>"},
		{"unknown derive function", lgTarget + "metric solace_x gauge derive(nosuch," + lgText + `) labels=Q "h"`, `derive function "nosuch" does not exist`},
		{"derive of the wrong arity", lgTarget + "metric solace_x gauge derive(percent," + lgPath + `) labels=Q "h"`, "derive(percent) takes 2 path(s), got 1"},
		{"count of a leaf", lgTarget + "metric solace_x gauge count(" + lgPath + `) labels=Q "h"`, "the element is not a row"},
		{"unknown path", lgTarget + "metric solace_x gauge queue/queues/queue/nosuch labels=Q \"h\"", "no element nosuch"},
		{"text leaf as a number", lgTarget + "metric solace_x gauge " + lgText + ` labels=Q "h"`, "is a string leaf, not a number"},
		{"name twice", lgTarget + lgMetric + `"a"` + "\n" + lgMetric + `"a"`, "the name is used twice in the target"},
		{"name twice with other kinds", lgTarget + lgMetric + `"a"` + "\nmetric solace_x counter " + lgPath + ` labels=Q "a"`, "the name is used twice in the target"},
		{"branches of different kinds", lgTarget + "filter Up " + lgText + " = Up\nfilter Down " + lgText + " = Down\n" +
			"metric solace_x gauge " + lgPath + ` labels=Q filter=Up "a"` + "\nmetric solace_x counter " + lgPath +
			` labels=Q filter=Down "a"`, "the branches of one name must have the same kind and label names"},
		{"branches with different label names", lgTarget + "labels R n=queue/queues/queue/name\nfilter Up " + lgText + " = Up\n" +
			"filter Down " + lgText + " = Down\nmetric solace_x gauge " + lgPath + ` labels=Q filter=Up "a"` +
			"\nmetric solace_x gauge " + lgPath + ` labels=R filter=Down "a"`, "must have the same kind and label names"},
		{"label derive of the wrong arity", lgTarget + "labels Z a=derive(cert_common_name," + lgText + "," + lgPath + ")\n" +
			"metric solace_x gauge " + lgPath + ` labels=Z "a"`, "derive(cert_common_name) takes 1 path(s), got 2"},
		{"unknown label derive function", lgTarget + "labels Z a=derive(nosuch," + lgText + ")\n" +
			"metric solace_x gauge " + lgPath + ` labels=Z "a"`, `derive function "nosuch" does not exist; the label functions are`},
		{"derive of a bad path", lgTarget + "metric solace_x gauge derive(sum,a//b) \"h\"", "malformed path"},
		{"derive of local_active with one leaf", lgTarget + "metric solace_x gauge derive(local_active," + lgText + `) labels=Q "h"`,
			"derive(local_active) takes 3 path(s), got 1"},
		{"target name with a dash", "target Bad-Name queue", "must consist of letters, digits and _"},
		{"unused enum", lgTarget + "enum Unused a\n" + lgMetric + `"a"`, "enum Unused is used by no metric"},
		{"unused label set", lgTarget + "labels Unused a=queue/queues/queue/name\n" + lgMetric + `"a"`, "label set Unused is used by no metric"},
		{"unused filter", lgTarget + "filter Unused " + lgText + " = x\n" + lgMetric + `"a"`, "filter Unused is used by no metric"},
		{"only against the target's platform", lgTarget + lgMetric + `"a"` + "\ntarget H hostname software\nmetric solace_y gauge const(1) only=appliance \"a\"",
			"only=appliance never applies, the target is limited to software"},
		{"label of a row below the metric's row", lgTarget + "labels Z a=queue/queues/queue/flow/window\nmetric solace_x gauge " +
			lgPath + " labels=Z \"a\"", "which is not the metric's row or an enclosing row"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := buildLegacy(t, tt.content+"\n")
			wantError(t, err, tt.want)
		})
	}
}

// TestLegacyErrorsAreReportedAfterSchemaErrors checks that a schema error is not followed by a legacy error about the
// command it removed.
func TestLegacyErrorsAreReportedAfterSchemaErrors(t *testing.T) {
	_, err := Generate(fixture(t, map[string]string{
		"overrides/labels.txt": fixtureFile(t, "overrides/labels.txt", "singleton version/counts/sample\n", ""),
	}))
	wantError(t, err, "version/counts/sample")
	if strings.Contains(err.Error(), "legacy.txt") {
		t.Errorf("a legacy error next to a schema error: %v", err)
	}
}

func TestLegacyHelpEscapes(t *testing.T) {
	cat, err := buildLegacy(t, lgTarget+lgMetric+`"caf\u00e9 \\ back"`+"\n")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := cat.Command("queue")
	if got := q.Legacy[0].Metrics[0].Help; got != "caf\u00e9 \\ back" {
		t.Errorf("help %q", got)
	}
}

func TestLegacyValueAndSourceForms(t *testing.T) {
	const labels = "labels L k=const(x) h=host(queue/queues/queue/info/peer) j=join(queue/queues/queue/name,\"/\",queue/queues/queue/info/message-vpn)" +
		" e=\"\" d=derive(cert_common_name,queue/queues/queue/name)\n"
	cat, err := buildLegacy(t, "target Queue queue\n"+labels+
		"metric solace_a gauge contains("+lgText+",Up) \"a\"\n"+
		"metric solace_b gauge number("+lgPath+") bad=0 \"b\"\n"+
		"metric solace_c gauge trimlast("+lgText+") \"c\"\n"+
		"metric solace_d gauge derive(sum,"+lgPath+",queue/queues/queue/info/usage-mb) labels=L \"d\"\n")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := cat.Command("queue")
	set := q.Legacy[0].Sets[0]
	kinds := []catalog.LegacySourceKind{catalog.SourceConst, catalog.SourceHost, catalog.SourceJoin, catalog.SourceConst,
		catalog.SourceDerive}
	for i, l := range set.Labels {
		if l.Kind != kinds[i] {
			t.Errorf("label %s is %s, want %s", l.Name, l.Kind, kinds[i])
		}
	}
	if j := set.Labels[2]; len(j.Paths) != 2 || len(j.Seps) != 1 || j.Seps[0] != "/" {
		t.Errorf("join %+v", j)
	}
	if c := set.Labels[0]; c.Text != "x" {
		t.Errorf("const %+v", c)
	}
}

// TestLegacyStarExpansion pins the * path segment: one metric per element at that position that fits, with a copy of
// the label set and filter that name it.
func TestLegacyStarExpansion(t *testing.T) {
	cat, err := buildLegacy(t, "target Queue queue\n"+
		"labels Q queue_name=queue/queues/queue/name leaf=queue/queues/queue/info/*\n"+
		"filter Up queue/queues/queue/info/oper-status = Up\n"+
		"filter Star queue/queues/queue/info/* != x\n"+
		"metric solace_x gauge queue/queues/queue/info/* labels=Q filter=Star \"X.\"\n"+
		"metric solace_y gauge queue/queues/queue/info/quota-in-mb filter=Up \"Y.\"\n")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := cat.Command("queue")
	tg := q.Legacy[0]
	var xs []*catalog.LegacyMetric
	for _, m := range tg.Metrics {
		if m.Name == "solace_x" {
			xs = append(xs, m)
		}
	}
	if len(xs) < 2 {
		t.Fatalf("the star gave %d metrics; want one per numeric leaf of info", len(xs))
	}
	for _, m := range xs {
		leaf := strings.TrimPrefix(m.Value.Paths[0], "queue/queues/queue/info/")
		if leaf == "message-vpn" || leaf == "owner" {
			t.Errorf("the star expanded to the text leaf %s", leaf)
		}
		set, filter := tg.Set(m.Set), tg.FilterByName(m.Filter)
		if m.Set != "Q@"+leaf || set == nil || set.Labels[1].Paths[0] != m.Value.Paths[0] ||
			set.Labels[0].Paths[0] != "queue/queues/queue/name" {
			t.Errorf("metric %s: set %q = %+v", leaf, m.Set, set)
		}
		if m.Filter != "Star@"+leaf || filter == nil || filter.Conds[0].Path != m.Value.Paths[0] {
			t.Errorf("metric %s: filter %q = %+v", leaf, m.Filter, filter)
		}
	}
	for _, s := range tg.Sets {
		if s.Name == "Q" {
			t.Errorf("the set with a star stays in the catalog: %+v", s)
		}
	}
	for _, f := range tg.Filters {
		if f.Name == "Star" {
			t.Errorf("the filter with a star stays in the catalog: %+v", f)
		}
	}
	if len(tg.Filters) != len(xs)+1 {
		t.Errorf("filters: %d, want the %d copies and Up", len(tg.Filters), len(xs))
	}

	_, err = buildLegacy(t, "target Queue queue\nmetric solace_x gauge queue/queues/queue/info/mode/* \"X.\"\n")
	wantError(t, err, "no element at the * of queue/queues/queue/info/mode/*")
	_, err = buildLegacy(t, "target Queue queue\nmetric solace_x gauge queue/queues/nope/* \"X.\"\n")
	wantError(t, err, "no element nope")
}
