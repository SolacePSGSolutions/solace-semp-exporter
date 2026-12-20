package flatten

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
)

// TestCompileWholeCatalog compiles every command of the catalog on every platform it has: every label source is a
// leaf of its reply tree and every metric's label list equals the labels of its node chain.
func TestCompileWholeCatalog(t *testing.T) {
	t.Parallel()

	cat := loadCatalog(t)
	plans := 0
	for _, cmd := range cat.Commands {
		for _, p := range []catalog.Platform{catalog.Software, catalog.Appliance} {
			if cmd.Reply(p) == nil {
				continue
			}
			pl, err := Compile(cmd, p)
			if err != nil {
				t.Errorf("%s (%s): %v", cmd.Name, p, err)
				continue
			}
			plans++
			if pl.Command() != cmd.Name || pl.Platform() != p {
				t.Errorf("plan of %s (%s) says %s (%s)", cmd.Name, p, pl.Command(), pl.Platform())
			}
		}
	}
	if plans != 63+67 {
		t.Errorf("compiled %d plans, want 130 (63 software, 67 appliance)", plans)
	}
}

// TestInfoLabelsLeaveOutVolatileText checks the generator's exclusion of overrides/volatile.txt: no text label of an
// info metric comes from a volatile leaf, and the clock's time leaves, which change every second, are left out.
func TestInfoLabelsLeaveOutVolatileText(t *testing.T) {
	t.Parallel()

	patterns := volatilePatterns(t)
	cat := loadCatalog(t)
	infos := 0
	for _, cmd := range cat.Commands {
		for _, r := range cmd.Replies {
			walkReply(r.Root, func(n *catalog.ReplyNode) {
				if n.Info == nil {
					return
				}
				infos++
				for _, l := range n.Info.Text {
					for _, from := range l.From {
						src := n.Path()
						if from != selfPath {
							src += "/" + from
						}
						for _, p := range patterns {
							if matchPath(p, src) {
								t.Errorf("%s: info label %s comes from volatile leaf %s (%s)", n.Path(), l.Name, src, p)
							}
						}
					}
				}
			})
		}
	}
	if infos == 0 {
		t.Fatal("the catalog has no info metric")
	}

	clock, _ := cat.Command("clock")
	root := clock.Reply(catalog.Software).Root
	if root.Info == nil || root.Child("time") == nil || root.Child("time-rfc3339") == nil {
		t.Fatal("clock has no info metric or no time leaves")
	}
	for _, l := range root.Info.Text {
		if strings.HasPrefix(l.From[0], "time") && l.From[0] != "timezone" && l.From[0] != "timezone-offset" {
			t.Errorf("clock info label %s comes from %s", l.Name, l.From[0])
		}
	}
}

func walkReply(n *catalog.ReplyNode, fn func(*catalog.ReplyNode)) {
	fn(n)
	for _, c := range n.Children {
		walkReply(c, fn)
	}
}

// volatilePatterns reads the element path patterns of overrides/volatile.txt.
func volatilePatterns(t *testing.T) []string {
	t.Helper()
	f, err := os.Open(filepath.Join("..", "catalog", "overrides", "volatile.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("volatile.txt has no entries")
	}
	return out
}

// matchPath matches an element path against a volatile.txt pattern: path.Match per segment, ** for any number of
// segments.
func matchPath(pattern, p string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(p, "/"))
}

func matchSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if matchSegments(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], segs[0])
	return err == nil && ok && matchSegments(pat[1:], segs[1:])
}

func TestMatchPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		pattern, path string
		want          bool
	}{
		{"clock/time", "clock/time", true},
		{"clock/time", "clock/time-rfc3339", false},
		{"log/*/log-entry", "log/acl/log-entry", true},
		{"**/entry", "log/login/entry", true},
		{"a/**", "a", true},
		{"a/b", "a", false},
		{"[", "[", false},
	}
	for _, tc := range tests {
		if got := matchPath(tc.pattern, tc.path); got != tc.want {
			t.Errorf("matchPath(%q, %q) = %v", tc.pattern, tc.path, got)
		}
	}
}
