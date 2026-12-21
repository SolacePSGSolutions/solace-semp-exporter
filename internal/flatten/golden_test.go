package flatten

// Golden test of the flattener.
//
// Every reply of these sources is flattened with the catalog, on each platform whose reply tree differs, and the
// samples (sorted) and stats are compared with testdata/golden/<source>-<file>.golden:
//
//   - captured: the replies captured from real brokers in test/data/semp1-*.txt;
//   - scenario: the hand-written scenarios of the SEMP v1 getter tests (internal/semp/testdata/semp1-scenarios);
//   - getter: the synthetic replies of today's 49 getters (internal/semp/testdata/semp1), without more-cookie;
//   - synthetic: the catalog-generated replies in testdata/synthetic (<command>[.<platform>].xml). They hold every
//     element of the reply tree with values that fit its type, so their runs must emit every metric of the tree and
//     must not skip anything.
//
// A diff in a golden file is a behaviour change. After an intended change, regenerate and review the diff:
//
//	go test ./internal/flatten -run TestFlattenGolden -update

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files in testdata/golden")

// goldenSource is one group of golden inputs.
type goldenSource struct {
	prefix string
	glob   string
	prep   func([]byte) []byte // nil: use the reply as it is
}

func goldenSources() []goldenSource {
	return []goldenSource{
		{prefix: "captured", glob: capturedGlob},
		{prefix: "scenario", glob: scenarioGlob},
		{prefix: "getter", glob: getterGlob, prep: func(b []byte) []byte {
			return bytes.ReplaceAll(b, []byte(moreCookiePlaceholder), nil)
		}},
		{prefix: "synthetic", glob: syntheticGlob},
	}
}

func TestFlattenGolden(t *testing.T) {
	t.Parallel()

	cat := loadCatalog(t)
	total := map[string]int{}
	for _, src := range goldenSources() {
		files, err := filepath.Glob(src.glob)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Fatalf("no golden inputs match %s", src.glob)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			base := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(f), ".txt"), ".xml")
			got := renderGoldenFile(t, cat, base, data, src, total)
			compareGolden(t, src.prefix+"-"+base, got)
		}
	}
	t.Logf("golden coverage: %d replies, %d runs, %d commands, %d samples", total["replies"], total["runs"],
		total["commands"], total["samples"])
}

// renderGoldenFile flattens every reply of one input file.
func renderGoldenFile(t *testing.T, cat *catalog.Catalog, base string, data []byte, src goldenSource,
	total map[string]int) string {
	t.Helper()
	var sb strings.Builder
	replies := splitReplies(data)
	if len(replies) == 0 {
		t.Fatalf("%s: no rpc-reply", base)
	}
	// A synthetic file names its platform: <command>.<platform>.xml; any other input runs on every platform.
	var only catalog.Platform
	if p := catalog.Platform(strings.TrimPrefix(filepath.Ext(base), ".")); p == catalog.Software || p == catalog.Appliance {
		only = p
	}
	for i, r := range replies {
		total["replies"]++
		if src.prep != nil {
			r = src.prep(r)
		}
		name := commandOf(r)
		cmd, ok := cat.Command(name)
		if !ok {
			fmt.Fprintf(&sb, "## reply %d: no show command of the catalog (%q); skipped\n\n", i+1, name)
			continue
		}
		total["commands:"+name]++
		if total["commands:"+name] == 1 {
			total["commands"]++
		}
		for _, run := range goldenRuns(cmd, only) {
			total["runs"]++
			fmt.Fprintf(&sb, "## reply %d: show %s (%s)\n", i+1, name, run.label)
			res := flattenGolden(t, cmd, run.platform, r, total)
			sb.WriteString(res.text + "\n")
			if src.prefix == "synthetic" {
				checkSynthetic(t, base, cmd.Reply(run.platform), res)
			}
		}
	}
	return sb.String()
}

type goldenRun struct {
	platform catalog.Platform
	label    string
}

// goldenRuns returns the platforms to flatten a reply of cmd on: only, when set; otherwise each platform with its
// own reply tree, a tree shared by both once.
func goldenRuns(cmd *catalog.Command, only catalog.Platform) []goldenRun {
	if only != "" {
		return []goldenRun{{only, string(only)}}
	}
	sw, ap := cmd.Reply(catalog.Software), cmd.Reply(catalog.Appliance)
	switch {
	case sw != nil && sw == ap:
		return []goldenRun{{catalog.Software, "software and appliance"}}
	case sw == nil:
		return []goldenRun{{catalog.Appliance, string(catalog.Appliance)}}
	case ap == nil:
		return []goldenRun{{catalog.Software, string(catalog.Software)}}
	}
	return []goldenRun{{catalog.Software, string(catalog.Software)}, {catalog.Appliance, string(catalog.Appliance)}}
}

// goldenResult is the outcome of one golden run.
type goldenResult struct {
	text    string
	err     error
	stats   Stats
	emitted map[*catalog.Metric]bool
}

// checkSynthetic asserts that a synthetic reply emitted every metric of its tree and skipped nothing.
func checkSynthetic(t *testing.T, base string, r *catalog.Reply, res goldenResult) {
	t.Helper()
	if st := res.stats; res.err != nil || st.UnknownElements != 0 || st.DuplicateSeries != 0 || st.PageRepeats != 0 ||
		st.PageConflicts != 0 || st.UnknownStates != 0 || st.BadValues != 0 || st.LongLabels != 0 ||
		st.ReplacedChars != 0 {
		t.Errorf("synthetic %s: err %v, stats %+v; want no error and no skip", base, res.err, st)
	}
	for _, m := range r.Metrics() {
		if !res.emitted[m] {
			t.Errorf("synthetic %s: metric %s (%s) is not emitted", base, m.PromName, m.Path)
		}
	}
}

func flattenGolden(t *testing.T, cmd *catalog.Command, p catalog.Platform, reply []byte,
	total map[string]int) goldenResult {
	t.Helper()
	var skips []string
	run, err := New(cmd, p, Options{OnSkip: func(s Skip) { skips = append(skips, skipLine(s)) }})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	emitted := map[*catalog.Metric]bool{}
	page, err := run.Page(bytes.NewReader(reply), func(s Sample) {
		lines = append(lines, goldenLine(s))
		emitted[s.Metric] = true
	})
	slices.Sort(lines)
	slices.Sort(skips)
	total["samples"] += len(lines)

	var sb strings.Builder
	more := "no"
	if page.MoreCookie != "" {
		more = "yes"
	}
	fmt.Fprintf(&sb, "result: %q more-cookie: %s\n", page.Result.Code, more)
	if err != nil {
		fmt.Fprintf(&sb, "error (%s): %v\n", reasonOf(err), err)
	}
	for _, l := range lines {
		sb.WriteString(l + "\n")
	}
	for _, l := range skips {
		sb.WriteString(l + "\n")
	}
	sb.WriteString(statsLine(run.Stats()) + "\n")
	return goldenResult{text: sb.String(), err: err, stats: run.Stats(), emitted: emitted}
}

func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	compareGoldenIn(t, "golden", name, got)
}

// compareGoldenIn compares got with testdata/<dir>/<name>.golden, or rewrites the file with -update.
func compareGoldenIn(t *testing.T, dir, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", dir, name+".golden")
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading golden file (run with -update to create it): %v", err)
	}
	if string(want) != got {
		t.Errorf("output differs from %s (run with -update after an intended change)\n--- got ---\n%s", path, got)
	}
}

// largestCapturedReply returns the largest reply captured from a real broker, and its command.
func largestCapturedReply(t testing.TB) ([]byte, string) {
	t.Helper()
	files, err := filepath.Glob(capturedGlob)
	if err != nil || len(files) == 0 {
		t.Fatalf("no captured replies match %s: %v", capturedGlob, err)
	}
	var best []byte
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range splitReplies(data) {
			if len(r) > len(best) && commandOf(r) != "" {
				best = r
			}
		}
	}
	return best, commandOf(best)
}

func BenchmarkPage(b *testing.B) {
	reply, name := largestCapturedReply(b)
	cmd, ok := loadCatalog(b).Command(name)
	if !ok {
		b.Fatalf("no command %s", name)
	}
	pl, err := Compile(cmd, catalog.Software)
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(reply)))
	b.ReportAllocs()
	for b.Loop() {
		run := pl.NewRun(Options{})
		if _, err := run.Page(bytes.NewReader(reply), func(Sample) {}); err != nil {
			b.Fatal(err)
		}
	}
}
