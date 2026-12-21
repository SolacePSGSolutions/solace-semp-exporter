package parity_test

// Today's side of the harness: run every getter against the fake broker and check what it emits.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var moreCookieRE = regexp.MustCompile(`(?s)<more-cookie>.*?</more-cookie>`)

// emptyOnSynthetic lists the targets whose synthetic reply emits nothing: every series depends on a text value
// (sensor type, card type) the synthetic numbers never hit; the scenario replies cover them.
var emptyOnSynthetic = map[string]bool{"Environment": true}

func TestTodayOnSyntheticReplies(t *testing.T) {
	t.Parallel()
	b := newBroker(t)
	for _, tg := range targets {
		reply, err := syntheticReply(tg.Getter())
		if err != nil {
			t.Fatal(err)
		}
		b.set(reply)
		for _, hw := range hwVariants(tg.Kind) {
			run := runToday(b, tg, hw)
			if run.Err != nil || run.Up < 1 {
				t.Errorf("%s (hw %v): up %v, err %v; want a successful run", tg.Name, hw, run.Up, run.Err)
				continue
			}
			if len(run.Raw) == 0 && !emptyOnSynthetic[tg.Name] {
				t.Errorf("%s (hw %v): no series from the synthetic reply", tg.Name, hw)
			}
			for _, s := range run.Raw {
				if len(s.LabelNames) != len(s.LabelValues) || s.Help == "" || !strings.HasPrefix(s.Name, "solace_") {
					t.Errorf("%s: malformed series %+v", tg.Name, s)
				}
			}
		}
	}
}

func TestTodayDedupeKeepsLastValue(t *testing.T) {
	t.Parallel()
	raw := []series{
		{Key: `a{x="1"}`, Name: "a", Value: 1},
		{Key: `b`, Name: "b", Value: 2},
		{Key: `a{x="1"}`, Name: "a", Value: 3},
	}
	got := dedupe(raw)
	if len(got) != 2 || got[0].Value != 3 || got[1].Name != "b" {
		t.Errorf("dedupe = %+v; want a (last value 3) then b", got)
	}
}

func TestTodayOnScenarioReplies(t *testing.T) {
	t.Parallel()
	b := newBroker(t)
	runs := 0
	for _, tg := range targets {
		scenarios, err := scenarioReplies(tg.Getter())
		if err != nil {
			t.Fatal(err)
		}
		for name, reply := range scenarios {
			b.set(reply)
			for _, hw := range hwVariants(anyBroker) {
				runs++
				if run := runToday(b, tg, hw); run.Err != nil {
					t.Errorf("scenario %s (hw %v): %v", name, hw, run.Err)
				}
			}
		}
	}
	if runs == 0 {
		t.Error("no scenario reply was run")
	}
}

// TestTodayOnCapturedReplies runs the getters whose first show element a captured reply has; it only checks that no
// getter panics or fails on a real broker reply.
func TestTodayOnCapturedReplies(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(capturedGlob)
	if err != nil || len(files) == 0 {
		t.Fatalf("no captured replies match %s: %v", capturedGlob, err)
	}
	roots := map[string]string{} // first element below show of each target's synthetic reply
	for _, tg := range targets {
		reply, err := syntheticReply(tg.Getter())
		if err != nil {
			t.Fatal(err)
		}
		roots[tg.Name] = firstShowChild(reply)
	}
	b := newBroker(t)
	runs := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, reply := range splitReplies(data) {
			reply = moreCookieRE.ReplaceAllString(reply, "") // a captured page would otherwise be served forever
			root := firstShowChild(reply)
			for _, tg := range targets {
				if root == "" || roots[tg.Name] != root {
					continue
				}
				b.set(reply)
				for _, hw := range hwVariants(tg.Kind) {
					runs++
					if run := runToday(b, tg, hw); run.Err != nil && !strings.Contains(run.Err.Error(), "unexpected result") {
						t.Errorf("%s: %s (hw %v): %v", filepath.Base(f), tg.Name, hw, run.Err)
					}
				}
			}
		}
	}
	if runs == 0 {
		t.Error("no captured reply matched a target")
	}
}

// firstShowChild returns the name of the first element below rpc-reply/rpc/show, or "".
func firstShowChild(reply string) string {
	leaves, _, err := walkReply(reply)
	if err != nil || len(leaves) == 0 {
		return ""
	}
	root, _, _ := strings.Cut(leaves[0].Path, "/")
	return root
}
