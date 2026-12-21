package flatten

// Golden test of the legacy plans.
//
// Every legacy target of the catalog runs, on each platform it applies to, over every reply of the sources of
// TestFlattenGolden whose show command it belongs to. The legacy samples (sorted, as "<name>{labels} <value>" with
// the type), the skips and the stats are compared with testdata/golden-legacy/<source>-<file>.golden. The same
// -update flag rewrites them:
//
//	go test ./internal/flatten -run TestFlattenGoldenLegacy -update
//
// A diff in a golden file is a behaviour change of today's metric names: review it like one.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

const goldenLegacyDir = "golden-legacy"

func TestFlattenGoldenLegacy(t *testing.T) {
	t.Parallel()

	cat := loadCatalog(t)
	runs, samples := 0, 0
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
			got, n, s := renderLegacyGoldenFile(t, cat, base, data, src)
			runs += n
			samples += s
			if got != "" {
				compareGoldenIn(t, goldenLegacyDir, src.prefix+"-"+base, got)
			}
		}
	}
	if runs == 0 || samples == 0 {
		t.Errorf("legacy golden: %d runs, %d samples; want some of both", runs, samples)
	}
	t.Logf("legacy golden coverage: %d runs, %d samples", runs, samples)
}

// renderLegacyGoldenFile runs the legacy targets over every reply of one input file. It returns "" when no legacy
// target belongs to any reply of the file.
func renderLegacyGoldenFile(t *testing.T, cat *catalog.Catalog, base string, data []byte,
	src goldenSource) (text string, runs, samples int) {
	t.Helper()
	var sb strings.Builder
	var only catalog.Platform
	if p := catalog.Platform(strings.TrimPrefix(filepath.Ext(base), ".")); p == catalog.Software || p == catalog.Appliance {
		only = p
	}
	for i, r := range splitReplies(data) {
		if src.prep != nil {
			r = src.prep(r)
		}
		cmd, ok := cat.Command(commandOf(r))
		if !ok {
			continue
		}
		for _, lt := range cmd.Legacy {
			for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
				if (only != "" && only != p) || !lt.Platform.Includes(p) || cmd.Reply(p) == nil {
					continue
				}
				runs++
				fmt.Fprintf(&sb, "## reply %d: show %s, target %s (%s)\n", i+1, cmd.Name, lt.Name, p)
				text, n := flattenLegacyGolden(t, cmd, p, lt, r)
				samples += n
				sb.WriteString(text + "\n")
			}
		}
	}
	return sb.String(), runs, samples
}

// flattenLegacyGolden runs one legacy target over one reply and renders the outcome.
func flattenLegacyGolden(t *testing.T, cmd *catalog.Command, p catalog.Platform, lt *catalog.LegacyTarget,
	reply []byte) (string, int) {
	t.Helper()
	pl, err := Compile(cmd, p, WithLegacy([]*catalog.LegacyTarget{lt}))
	if err != nil {
		t.Fatal(err)
	}
	var skips []string
	run := pl.NewRun(Options{OnSkip: func(s Skip) { skips = append(skips, legacySkipLine(s)) }})
	var lines []string
	page, err := run.Page(bytes.NewReader(reply), func(s Sample) { lines = append(lines, legacyGoldenLine(s)) })
	slices.Sort(lines)
	slices.Sort(skips)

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
	return sb.String(), len(lines)
}

// legacyPromLine renders a legacy sample as "<name>{<label>="<value>",...} <value>".
func legacyPromLine(s Sample) string {
	var b strings.Builder
	b.WriteString(s.Legacy.Name)
	if len(s.Labels) > 0 {
		b.WriteByte('{')
		for i, v := range s.Labels {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(s.Legacy.Labels[i] + "=" + strconv.QuoteToASCII(v))
		}
		b.WriteByte('}')
	}
	b.WriteString(" " + strconv.FormatFloat(s.Value, 'g', -1, 64))
	return b.String()
}

func legacyGoldenLine(s Sample) string {
	kind := "gauge"
	if s.Legacy.Counter {
		kind = "counter"
	}
	return kind + " | " + legacyPromLine(s)
}

// legacySkipLine renders a skip like skipLine, with the legacy sample when there is one.
func legacySkipLine(s Skip) string {
	line := fmt.Sprintf("skip %s %s", s.Kind, s.Path)
	if s.Kind != SkipUnknownElement && s.Kind != SkipDuplicate {
		line += " " + strconv.QuoteToASCII(s.Text)
	}
	if s.Sample.Legacy != nil {
		line += " | " + legacyPromLine(s.Sample)
	}
	return line
}
