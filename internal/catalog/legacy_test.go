package catalog

import (
	"regexp"
	"strings"
	"testing"
)

const (
	lgVersionTarget = `{"name":"Version","form":"version","metrics":[`
	lgVersionMetric = `{"name":"solace_system_version_currentload","kind":"gauge","help":"Solace Version as WWWXXXYYYZZZ","value":{"kind":"derive","paths":["version/current-load"],"func":"version_number"}}`
	lgMemoryTarget  = `{"name":"Disk","form":"disk:detail","platform":"appliance","sets":[{"name":"Disk_1","labels":[{"name":"path","kind":"path","paths":["disk/disk-infos/disk-info/mounted-on"]},{"name":"device_name","kind":"path","paths":["disk/disk-infos/disk-info/file-system"]}]}],"metrics":[`
)

func loadEncoded(t *testing.T) string {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestLegacyRoundTrip checks that the legacy targets survive Encode and Parse, join separators included.
func TestLegacyRoundTrip(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var targets, joins int
	for _, cmd := range c.Commands {
		other, _ := again.Command(cmd.Name)
		if len(other.Legacy) != len(cmd.Legacy) {
			t.Fatalf("%s: %d targets after the round trip, want %d", cmd.Name, len(other.Legacy), len(cmd.Legacy))
		}
		for _, tg := range cmd.Legacy {
			targets++
			for _, s := range tg.Sets {
				for _, l := range s.Labels {
					if l.Kind == SourceJoin {
						joins++
						if len(l.Seps) != len(l.Paths)-1 {
							t.Errorf("%s: join label %s has %d paths and %d separators", tg.Name, l.Name, len(l.Paths), len(l.Seps))
						}
					}
				}
			}
		}
	}
	if targets != 49 || joins == 0 {
		t.Errorf("%d targets and %d join labels", targets, joins)
	}
	if again2, err := Encode(again); err != nil || string(again2) != string(data) {
		t.Errorf("Encode(Parse(Encode(c))) differs: %v", err)
	}
}

func TestLegacyParseErrors(t *testing.T) {
	enc := loadEncoded(t)
	join := regexp.MustCompile(`,"seps":\[[^\]]*\]`)
	tests := []struct {
		name, old, new, want string
	}{
		{"platform", lgVersionTarget, `{"name":"Version","form":"version","platform":"x","metrics":[`, `unknown platform "x"`},
		{"form of another command", lgVersionTarget, `{"name":"Version","form":"memory","metrics":[`, "is not a form of command version"},
		{"unknown metric kind", lgVersionMetric, strings.Replace(lgVersionMetric, `"kind":"gauge"`, `"kind":"sum"`, 1), `unknown kind "sum"`},
		{"unknown value kind", lgVersionMetric, strings.Replace(lgVersionMetric, `"kind":"derive"`, `"kind":"zzz"`, 1), `unknown value kind "zzz"`},
		{"const with a path", lgVersionMetric, strings.Replace(lgVersionMetric, `"kind":"derive"`, `"kind":"const"`, 1), "a const value takes a constant"},
		{"path without a path", lgVersionMetric, strings.Replace(lgVersionMetric, `"paths":["version/current-load"],`, ``, 1), "takes a path and no constant"},
		{"two paths", lgVersionMetric, strings.Replace(strings.Replace(lgVersionMetric, `"kind":"derive"`, `"kind":"path"`, 1), `"version/current-load"]`, `"version/current-load","version/current-load"]`, 1),
			"takes one path, has 2"},
		{"unknown only", lgVersionMetric, strings.Replace(lgVersionMetric, `"help"`, `"only":"x","help"`, 1), `unknown only platform "x"`},
		{"unknown label set", lgVersionMetric, strings.Replace(lgVersionMetric, `"help"`, `"set":"S","help"`, 1), `label set "S" is not defined`},
		{"unknown filter", lgVersionMetric, strings.Replace(lgVersionMetric, `"help"`, `"filter":"F","help"`, 1), `filter "F" is not defined`},
		{"path that does not exist", lgVersionMetric, strings.Replace(lgVersionMetric, `version/current-load`, `version/nope`, 1), "no element nope"},
		{"unknown source kind", lgMemoryTarget, strings.Replace(lgMemoryTarget, `"kind":"path"`, `"kind":"zzz"`, 1), `unknown source kind "zzz"`},
		{"label set twice", lgMemoryTarget, strings.Replace(lgMemoryTarget, `}]}],"metrics"`, `}]},{"name":"Disk_1","labels":[]}],"metrics"`, 1), "label set Disk_1 is defined twice"},
		{"filter operator", lgMemoryTarget, strings.Replace(lgMemoryTarget, `"metrics"`, `"filters":[{"name":"F","conds":[{"path":"memory/x","op":"??"}]}],"metrics"`, 1), `unknown operator "??"`},
		{"filter twice", lgMemoryTarget, strings.Replace(lgMemoryTarget, `"metrics"`, `"filters":[{"name":"F","conds":[]},{"name":"F","conds":[]}],"metrics"`, 1), "filter F is defined twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(enc, tt.old) {
				t.Fatalf("the catalog has no %q", tt.old)
			}
			_, err := Parse([]byte(strings.Replace(enc, tt.old, tt.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want %q", err, tt.want)
			}
		})
	}
	t.Run("join without separators", func(t *testing.T) {
		if !join.MatchString(enc) {
			t.Fatal("the catalog has no join label")
		}
		_, err := Parse([]byte(join.ReplaceAllString(enc, "")))
		if err == nil || !strings.Contains(err.Error(), "separators") {
			t.Errorf("error %v", err)
		}
	})
}

// TestLegacyResolveRules covers the label rule on a fixture tree.
func TestLegacyResolveRules(t *testing.T) {
	leaf := func(name string, kind LeafKind) *ReplyNode { return &ReplyNode{Name: name, Leaf: kind} }
	elem := func(name string, row bool, kids ...*ReplyNode) *ReplyNode {
		n := &ReplyNode{Name: name, Row: row, Children: kids}
		for _, k := range kids {
			k.Parent = n
		}
		return n
	}
	root := elem("w", false,
		leaf("total", Number), leaf("note", Text), elem("rows", false,
			elem("row", true, leaf("name", Text), leaf("n", Number), elem("parts", false,
				elem("part", true, leaf("idx", Number), leaf("size", Number))))),
		elem("other", false, elem("item", true, leaf("n", Number))))
	r := &Reply{Platform: Both, Root: root}
	path := func(p string) LegacyValue { return LegacyValue{Kind: ValuePath, Paths: []string{p}} }
	set := func(l ...LegacyLabel) *LegacyTarget {
		return &LegacyTarget{Name: "T", Form: "w", Sets: []*LegacySet{{Name: "S", Labels: l}},
			Filters: []*LegacyFilter{{Name: "F", Conds: []LegacyCond{{Path: "w/rows/row/parts/part", Op: OpPresent}}}}}
	}
	lab := func(p string) LegacyLabel { return LegacyLabel{Name: "l", Kind: SourcePath, Paths: []string{p}} }
	tests := []struct {
		name   string
		t      *LegacyTarget
		m      *LegacyMetric
		scope  int
		errMsg string
	}{
		{"no row", set(), &LegacyMetric{Value: path("w/total")}, 0, ""},
		{"label of the metric's row", set(lab("w/rows/row/name")), &LegacyMetric{Value: path("w/rows/row/n"), Set: "S"}, 1, ""},
		{"label of an enclosing row", set(lab("w/rows/row/name")), &LegacyMetric{Value: path("w/rows/row/parts/part/size"), Set: "S"}, 2, ""},
		{"label outside every row", set(lab("w/note")), &LegacyMetric{Value: path("w/rows/row/n"), Set: "S"}, 1, ""},
		{"label of a row below", set(lab("w/rows/row/parts/part/idx")), &LegacyMetric{Value: path("w/rows/row/n"), Set: "S"}, 0,
			"which is not the metric's row or an enclosing row"},
		{"value of two rows that differ", set(), &LegacyMetric{Value: LegacyValue{Kind: ValueDerive, Func: "sum",
			Paths: []string{"w/rows/row/n", "w/other/item/n"}}}, 0, "different rows"},
		{"const takes its row from the label", set(lab("w/rows/row/name")), &LegacyMetric{Value: LegacyValue{Kind: ValueConst}, Set: "S"}, 1, ""},
		{"count excludes the counted row", set(lab("w/rows/row/name")), &LegacyMetric{Value: LegacyValue{Kind: ValueCount,
			Paths: []string{"w/rows/row/parts/part"}}, Set: "S"}, 1, ""},
		{"condition on a counted element", set(), &LegacyMetric{Value: path("w/rows/row/n"), Filter: "F"}, 1, ""},
		{"unknown path", set(), &LegacyMetric{Value: path("w/nope")}, 0, "no element nope"},
		{"path from another root", set(), &LegacyMetric{Value: path("x/total")}, 0, "does not start with the command element"},
		{"a row as a value", set(), &LegacyMetric{Value: path("w/rows/row")}, 0, "w/rows/row"},
		{"count of a leaf", set(), &LegacyMetric{Value: LegacyValue{Kind: ValueCount, Paths: []string{"w/total"}}}, 0, "not a row"},
		{"number of a text leaf", set(), &LegacyMetric{Value: LegacyValue{Kind: ValueNumber, Paths: []string{"w/note"}}}, 0, ""},
		{"path of a text leaf", set(), &LegacyMetric{Value: path("w/note")}, 0, "string leaf"},
		{"label of a missing path", set(lab("w/nope")), &LegacyMetric{Value: path("w/total"), Set: "S"}, 0, "label l"},
		{"index of a leaf", set(LegacyLabel{Name: "i", Kind: SourceIndex, Paths: []string{"w/total"}}),
			&LegacyMetric{Value: path("w/total"), Set: "S"}, 0, "label i"},
		{"filter on a missing path", &LegacyTarget{Name: "T", Form: "w", Filters: []*LegacyFilter{{Name: "F",
			Conds: []LegacyCond{{Path: "w/nope", Op: OpEqual}}}}}, &LegacyMetric{Value: path("w/total"), Filter: "F"}, 0, "filter F"},
		{"filter on a row with =", &LegacyTarget{Name: "T", Form: "w", Filters: []*LegacyFilter{{Name: "F",
			Conds: []LegacyCond{{Path: "w/rows", Op: OpEqual}}}}}, &LegacyMetric{Value: path("w/total"), Filter: "F"}, 0, "not a text, number or boolean leaf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := r.Resolve(tt.t, tt.m)
			if tt.errMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errMsg) {
					t.Fatalf("error %v, want %q", err, tt.errMsg)
				}
				return
			}
			if err != nil || len(res.Scope) != tt.scope {
				t.Errorf("scope %d, %v; want %d", len(res.Scope), err, tt.scope)
			}
		})
	}
}

func TestLegacyFindAndOwner(t *testing.T) {
	leaf := &ReplyNode{Name: "size", Leaf: Number}
	part := &ReplyNode{Name: "part", Row: true, Children: []*ReplyNode{leaf}}
	leaf.Parent = part
	root := &ReplyNode{Name: "w", Children: []*ReplyNode{part}}
	part.Parent = root
	top := &ReplyNode{Name: "n", Leaf: Number}
	root.Children = append(root.Children, top)
	top.Parent = root
	r := &Reply{Platform: Both, Root: root}
	ref, err := r.Find("w/part/size")
	if err != nil || ref.Node != leaf || ref.Owner() != part || len(ref.Rows) != 1 {
		t.Errorf("%+v %v", ref, err)
	}
	if ref, err = r.Find("w/n"); err != nil || ref.Owner() != nil {
		t.Errorf("an element outside every row has no owner: %+v %v", ref, err)
	}
	if _, err = r.Find("x/n"); err == nil {
		t.Error("a path of another root was found")
	}
	// A root that is a row owns its own elements.
	root.Row = true
	if ref, _ = r.Find("w/n"); ref.Owner() != root {
		t.Errorf("owner %+v", ref.Owner())
	}
}
