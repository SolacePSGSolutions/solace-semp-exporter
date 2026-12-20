package flatten

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf8"

	"solace_semp_exporter/internal/catalog"
)

// fuzzMaxSeries keeps the series cap in play for large inputs.
const fuzzMaxSeries = 200

// FuzzPage feeds arbitrary bytes to the flattener of the command the input names (queue when it names none) on both
// platforms. It must never panic, every emitted sample must be complete, valid UTF-8 and not a duplicate, and a
// more-cookie must be a part of the input. The seeds are the replies captured from real brokers, the hand-written
// scenarios and the catalog-generated synthetic replies; the gate runs the seeds only.
//
//	go test ./internal/flatten -run '^$' -fuzz FuzzPage -fuzztime 1m
func FuzzPage(f *testing.F) {
	for _, glob := range []string{capturedGlob, scenarioGlob, syntheticGlob} {
		files, err := filepath.Glob(glob)
		if err != nil {
			f.Fatal(err)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				f.Fatal(err)
			}
			for _, r := range splitReplies(data) {
				f.Add(r)
			}
		}
	}
	f.Add([]byte("<rpc-reply><rpc><show><queue><queues><queue><name>\xff</name></queue></queues></queue></show></rpc>" +
		"<more-cookie><rpc/></more-cookie><execute-result code=\"ok\"/></rpc-reply>"))

	cat := loadCatalog(f)
	plans := map[string][]*Plan{}
	f.Fuzz(func(t *testing.T, data []byte) {
		name := commandOf(data)
		cmd, ok := cat.Command(name)
		if !ok {
			cmd, _ = cat.Command("queue")
		}
		if plans[cmd.Name] == nil {
			for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
				if cmd.Reply(p) != nil {
					pl, err := Compile(cmd, p)
					if err != nil {
						t.Fatal(err)
					}
					plans[cmd.Name] = append(plans[cmd.Name], pl)
				}
			}
		}
		for _, pl := range plans[cmd.Name] {
			checkRun(t, pl, data)
		}
	})
}

func checkRun(t *testing.T, pl *Plan, data []byte) {
	run := pl.NewRun(Options{MaxSeries: fuzzMaxSeries})
	seen := map[string]bool{}
	emitted := 0
	emit := func(s Sample) {
		emitted++
		if len(s.Labels) != len(s.Metric.Labels) {
			t.Fatalf("%s: %d label values for %d labels", s.Metric.PromName, len(s.Labels), len(s.Metric.Labels))
		}
		for _, v := range s.Labels {
			if !utf8.ValidString(v) {
				t.Fatalf("%s: label value %q is not valid UTF-8", s.Metric.PromName, v)
			}
		}
		key := promLine(Sample{Metric: s.Metric, Labels: s.Labels})
		if seen[key] {
			t.Fatalf("series emitted twice: %s", key)
		}
		seen[key] = true
	}
	for range 2 { // a second page exercises the run state across pages, or the refusal after an error
		replaced := run.Stats().ReplacedChars
		page, err := run.Page(bytes.NewReader(data), emit)
		switch reasonOf(err) {
		case "":
			// The cookie is the input's own bytes, unless a replaced character is in it.
			if run.Stats().ReplacedChars == replaced && !bytes.Contains(data, []byte(page.MoreCookie)) {
				t.Fatalf("more-cookie %q is not in the input", page.MoreCookie)
			}
		case ReasonParse, ReasonSeriesLimit, ReasonRejected:
		default:
			t.Fatalf("error without a reason: %v", err)
		}
	}
	if st := run.Stats(); st.Series != emitted || emitted > fuzzMaxSeries {
		t.Fatalf("stats %+v, emitted %d", st, emitted)
	}
}
