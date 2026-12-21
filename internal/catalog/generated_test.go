package catalog_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/catalog/catalogen"
)

const (
	repoRoot  = "../.."
	updateEnv = "CATALOG_UPDATE" // CATALOG_UPDATE=1 ./scripts/dev.sh test rewrites the generated files
)

// TestCatalogIsUpToDate regenerates the catalog and its docs in memory, with the same code as tools/catalogen, and
// fails when catalog.json or a doc differs from the committed file. With CATALOG_UPDATE=1 it writes them instead.
func TestCatalogIsUpToDate(t *testing.T) {
	t.Parallel()

	files, err := catalogen.Generate(catalogen.Options{SchemaDir: filepath.Join(repoRoot, "sempv1"), OverrideDir: "overrides"})
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(updateEnv) == "1" {
		if err := catalogen.WriteFiles(repoRoot, files); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %d catalog files; review the diff", len(files))
		return
	}
	stale, err := catalogen.Stale(repoRoot, files)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Errorf("the generated catalog is out of date:\n  %s\nregenerate with %s=1 ./scripts/dev.sh test and review the diff",
			strings.Join(stale, "\n  "), updateEnv)
	}
}

func load(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// TestCatalogPins pins the shape of the 10.26 catalog: 69 commands, the four show commands without a reply schema,
// and the policy entries the exporter relies on.
func TestCatalogPins(t *testing.T) {
	t.Parallel()

	cat := load(t)
	sw, ap := 0, 0
	for _, c := range cat.Commands {
		if c.Grammar(catalog.Software) != nil {
			sw++
		}
		if c.Grammar(catalog.Appliance) != nil {
			ap++
		}
	}
	if len(cat.Commands) != 69 || sw != 63 || ap != 67 {
		t.Errorf("commands: %d (software %d, appliance %d), want 69 (63, 67)", len(cat.Commands), sw, ap)
	}
	var excluded []string
	for _, e := range cat.Excluded {
		excluded = append(excluded, e.Name)
	}
	if want := []string{"current-semp-session", "debug", "home-cache-cluster", "semp-api"}; !slices.Equal(excluded, want) {
		t.Errorf("excluded = %v, want %v", excluded, want)
	}
	for _, s := range cat.Schemas {
		if s.Version == "" {
			t.Errorf("schema %s has no version", s.File)
		}
	}

	commandPolicy := map[string]catalog.PolicyClass{
		"authentication": catalog.Gated, "kerberos": catalog.Gated, "log": catalog.Gated, "process": catalog.Gated,
		"product-key": catalog.Gated, "semp-session": catalog.Gated, "session": catalog.Gated, "snmp": catalog.Gated,
		"username": catalog.Gated, "syslog": catalog.Gated, "queue": catalog.Open, "client": catalog.Open,
		"message-vpn": catalog.Open,
	}
	for name, class := range commandPolicy {
		c, ok := cat.Command(name)
		if !ok || c.Policy.Class != class {
			t.Errorf("command %s: policy %+v, want %s", name, c, class)
		}
	}
	excludedPolicy := map[string]catalog.PolicyClass{"debug": catalog.Blocked, "current-semp-session": catalog.Gated,
		"home-cache-cluster": catalog.Open, "semp-api": catalog.Open}
	for _, e := range cat.Excluded {
		if e.Policy.Class != excludedPolicy[e.Name] {
			t.Errorf("excluded %s: policy %s, want %s", e.Name, e.Policy.Class, excludedPolicy[e.Name])
		}
	}

	// Every element with one of these names is blocked or gated wherever it occurs.
	elementPolicy := map[string]catalog.PolicyClass{
		"clear-high-water-marks": catalog.Blocked, "sempv2": catalog.Blocked, "no-wildcard": catalog.Blocked,
		"count": catalog.Blocked, "num-elements": catalog.Blocked, "following": catalog.Blocked,
		"messages": catalog.Gated, "subscriptions": catalog.Gated, "raw-content": catalog.Gated, "users": catalog.Gated,
		"keytab": catalog.Gated,
	}
	seen := map[string]bool{}
	for _, c := range cat.Commands {
		for _, g := range c.Grammars {
			walk(g.Root, func(n *catalog.GrammarNode) {
				want, ok := elementPolicy[n.Name]
				if !ok || n == g.Root {
					return
				}
				seen[n.Name] = true
				if n.Policy.Class != want {
					t.Errorf("%s: element %s has policy %s, want %s", c.Name, n.Name, n.Policy.Class, want)
				}
			})
		}
	}
	for name := range elementPolicy {
		if !seen[name] {
			t.Errorf("no grammar has an element %s", name)
		}
	}
}

// TestCatalogEnums pins the enumeration values the catalog keeps for reply leaves: a named type, an inline
// enumeration, and the absence of any on a yes/no boolean.
func TestCatalogEnums(t *testing.T) {
	t.Parallel()

	cat := load(t)
	inline, named := 0, 0
	for _, c := range cat.Commands {
		for _, r := range c.Replies {
			var visit func(n *catalog.ReplyNode)
			visit = func(n *catalog.ReplyNode) {
				switch {
				case len(n.Enum) > 0 && n.Leaf != catalog.Text:
					t.Errorf("%s: %s is a %s leaf with an enumeration", c.Name, n.Path(), n.Leaf)
				case len(n.Enum) > 0 && n.XSDType == "xs:string":
					inline++
				case len(n.Enum) > 0:
					named++
				}
				if n.Leaf == catalog.Boolean && n.Enum != nil {
					t.Errorf("%s: boolean %s keeps an enumeration", c.Name, n.Path())
				}
				for _, ch := range n.Children {
					visit(ch)
				}
			}
			visit(r.Root)
		}
	}
	if inline == 0 || named == 0 {
		t.Errorf("enumerated leaves: %d inline, %d named; want both kinds", inline, named)
	}
	bridge, _ := cat.Command("bridge")
	redundancy := bridge.Reply(catalog.Software).Root.Child("bridges").Child("bridge").Child("redundancy")
	if want := []string{"primary", "backup", "static", "auto", "none"}; !slices.Equal(redundancy.Enum, want) {
		t.Errorf("bridge redundancy (named type) enum = %v, want %v", redundancy.Enum, want)
	}
	if enumOfPath(t, cat, "message-spool/message-spool-info/synchronization-status") != nil {
		t.Error("an undeclared enumeration must stay empty")
	}
}

// enumOfPath returns the enumeration of the leaf at a path in the first reply that has it.
func enumOfPath(t *testing.T, cat *catalog.Catalog, path string) []string {
	t.Helper()
	cmd, _, _ := strings.Cut(path, "/")
	c, ok := cat.Command(cmd)
	if !ok {
		t.Fatalf("no command %s", cmd)
	}
	for _, r := range c.Replies {
		n := r.Root
		for _, seg := range strings.Split(path, "/")[1:] {
			if n = n.Child(seg); n == nil {
				break
			}
		}
		if n != nil {
			return n.Enum
		}
	}
	t.Fatalf("no leaf %s", path)
	return nil
}

// TestCatalogPolicyPropagation checks that no keyword or parameter is more open than an element it can only be sent
// with: an ancestor element, or a required (minOccurs >= 1) element of an enclosing sequence.
func TestCatalogPolicyPropagation(t *testing.T) {
	t.Parallel()

	rank := map[catalog.PolicyClass]int{catalog.Open: 0, catalog.Gated: 1, catalog.Blocked: 2}
	cat := load(t)
	var check func(cmd string, n *catalog.GrammarNode, need catalog.Policy)
	check = func(cmd string, n *catalog.GrammarNode, need catalog.Policy) {
		if n.Name != "" {
			if rank[n.Policy.Class] < rank[need.Class] {
				t.Errorf("%s: element %s is %s but needs %s (%s)", cmd, n.Name, n.Policy.Class, need.Target, need.Class)
			}
			if rank[n.Policy.Class] > rank[need.Class] {
				need = n.Policy
			}
		}
		if n.Kind == catalog.Sequence {
			for _, c := range n.Children {
				if c.Name != "" && c.Min >= 1 && rank[c.Policy.Class] > rank[need.Class] {
					need = c.Policy
				}
			}
		}
		for _, c := range n.Children {
			check(cmd, c, need)
		}
	}
	for _, c := range cat.Commands {
		for _, g := range c.Grammars {
			check(c.Name, g.Root, catalog.Policy{Class: catalog.Open})
		}
	}

	// Gated keywords cover their descendants; parameters after a blocked following-* keyword are blocked too.
	pins := []struct {
		cmd, below, name string
		class            catalog.PolicyClass
	}{
		{"smrp", "", "subscription-block", catalog.Gated},
		{"smrp", "subscription-block", "starting-topic-index", catalog.Blocked},
		{"cache-instance", "", "topics", catalog.Gated},
		{"message-vpn", "", "topic-index", catalog.Blocked},
		{"transaction", "", "message-counter-param", catalog.Blocked},
		{"ldap-profile", "", "server-index", catalog.Blocked},
	}
	for _, p := range pins {
		c, ok := cat.Command(p.cmd)
		if !ok {
			t.Fatalf("no command %s", p.cmd)
		}
		found := 0
		for _, g := range c.Grammars {
			walk(g.Root, func(n *catalog.GrammarNode) {
				if p.below != "" && n.Name != p.below {
					return
				}
				walk(n, func(m *catalog.GrammarNode) {
					if m.Name != p.name || m == g.Root {
						return
					}
					found++
					if m.Policy.Class != p.class {
						t.Errorf("%s: element %s has policy %s, want %s", p.cmd, m.Name, m.Policy.Class, p.class)
					}
					if p.name == "topics" {
						walk(m, func(d *catalog.GrammarNode) {
							if d.Name != "" && d.Policy.Class == catalog.Open {
								t.Errorf("cache-instance: %s below topics is open", d.Name)
							}
						})
					}
				})
			})
		}
		if found == 0 {
			t.Errorf("%s: no element %s", p.cmd, p.name)
		}
	}
}

func walk(n *catalog.GrammarNode, fn func(*catalog.GrammarNode)) {
	fn(n)
	for _, c := range n.Children {
		walk(c, fn)
	}
}

// TestCatalogCoversCapturedReplies checks that every element of the replies captured from real brokers (test/data)
// and of the hand-written scenarios of the SEMP v1 golden tests exists in the catalog's reply tree of its command, on
// at least one platform.
func TestCatalogCoversCapturedReplies(t *testing.T) {
	t.Parallel()

	cat := load(t)
	captured, err := filepath.Glob(filepath.Join(repoRoot, "test", "data", "semp1-*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	scenarios, err := filepath.Glob(filepath.Join("..", "semp", "testdata", "semp1-scenarios", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	files := append(captured, scenarios...)
	if len(captured) == 0 || len(scenarios) == 0 {
		t.Fatalf("no captured replies found (%d captured, %d scenarios)", len(captured), len(scenarios))
	}
	var misses []string
	paths := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		found, err := replyPaths(data)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, p := range found {
			paths++
			if !inCatalog(cat, p) {
				misses = append(misses, filepath.Base(f)+": "+p)
			}
		}
	}
	slices.Sort(misses)
	misses = slices.Compact(misses)
	if paths == 0 {
		t.Fatal("no element paths found in the captured replies")
	}
	if len(misses) > 0 {
		t.Errorf("%d captured element paths are not in the catalog:\n  %s", len(misses), strings.Join(misses, "\n  "))
	}
}

// replyPaths returns the element paths below rpc-reply/rpc/show of every rpc-reply document in data, which may hold
// curl commands and several replies.
func replyPaths(data []byte) ([]string, error) {
	var out []string
	for {
		start := bytes.Index(data, []byte("<rpc-reply"))
		if start < 0 {
			return out, nil
		}
		dec := xml.NewDecoder(bytes.NewReader(data[start:]))
		var stack []string
		for {
			tok, err := dec.Token()
			if errors.Is(err, io.EOF) {
				return nil, errors.New("unterminated rpc-reply")
			}
			if err != nil {
				return nil, err
			}
			switch tt := tok.(type) {
			case xml.StartElement:
				stack = append(stack, tt.Name.Local)
				if len(stack) > 3 && stack[1] == "rpc" && stack[2] == "show" {
					out = append(out, strings.Join(stack[3:], "/"))
				}
			case xml.EndElement:
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				break
			}
		}
		data = data[start+int(dec.InputOffset()):]
	}
}

// inCatalog reports whether path (command/element/...) exists in a reply tree of its command.
func inCatalog(cat *catalog.Catalog, path string) bool {
	segs := strings.Split(path, "/")
	cmd, ok := cat.Command(segs[0])
	if !ok {
		return false
	}
	for _, r := range cmd.Replies {
		n := r.Root
		for _, s := range segs[1:] {
			if n.Leaf == catalog.Uptime {
				break // the catalog holds an uptime-type as one leaf; its days, hours, mins and secs are covered
			}
			if n = n.Child(s); n == nil {
				break
			}
		}
		if n != nil {
			return true
		}
	}
	return false
}
