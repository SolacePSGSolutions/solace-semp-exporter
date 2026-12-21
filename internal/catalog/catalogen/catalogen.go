// Package catalogen generates the SEMP v1 show-command catalog (internal/catalog/catalog.json) and its reference
// docs (docs/CATALOG.md, docs/catalog/<command>.md) from the four SEMP v1 schemas and the override files.
//
// It reads the request schemas for the show grammars and the platform of every command, the reply schemas for the
// reply trees, and computes every metric definition (OTLP name, unit, kind, labels, Prometheus name) once. It fails,
// naming the file and line or the schema path, on metric-name collisions, duplicate labels, repeated rows without a
// key, malformed override lines and override entries that match no schema path.
//
// Generation is deterministic: unchanged inputs always produce byte-identical output. tools/catalogen is the command
// line front end; the freshness test in internal/catalog runs the same code (CATALOG_UPDATE=1 writes the files).
package catalogen

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"solace_semp_exporter/internal/catalog"
)

// Output paths, relative to the repository root.
const (
	CatalogFile   = "internal/catalog/catalog.json"
	IndexDoc      = "docs/CATALOG.md"
	CommandDocDir = "docs/catalog"
)

// Schema file names in Options.SchemaDir.
const (
	requestSoftware  = "semp-rpc-soltr.xsd"
	requestAppliance = "semp-rpc-soltr_appl.xsd"
	replySoftware    = "semp-rpc-reply-soltr.xsd"
	replyAppliance   = "semp-rpc-reply-soltr_appl.xsd"
	noReplyReason    = "no reply schema"
	fileMode         = 0o644
	dirMode          = 0o755
)

// Options locates the generator's inputs.
type Options struct {
	SchemaDir   string // directory holding the four SEMP v1 XSDs
	OverrideDir string // directory holding the override files
}

// platformInput is one platform's parsed schemas.
type platformInput struct {
	platform catalog.Platform
	request  *requestSchema
	reply    *replySchema
}

// Generate builds the catalog and renders every output file, keyed by its path relative to the repository root.
func Generate(opts Options) (map[string][]byte, error) {
	cat, data, err := build(opts)
	if err != nil {
		return nil, err
	}
	files := renderDocs(cat)
	files[CatalogFile] = data
	return files, nil
}

// build computes the catalog and returns it as catalog.Load would see it, with its catalog.json encoding.
func build(opts Options) (*catalog.Catalog, []byte, error) {
	cat, err := assemble(opts)
	if err != nil {
		return nil, nil, err
	}
	data, err := catalog.Encode(cat)
	if err != nil {
		return nil, nil, err
	}
	parsed, err := catalog.Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("the generated catalog does not parse back; fix tools/catalogen: %w", err)
	}
	return parsed, data, nil
}

// assemble reads the schemas and override files and computes the catalog.
func assemble(opts Options) (*catalog.Catalog, error) {
	ov, err := loadOverrides(opts.OverrideDir)
	if err != nil {
		return nil, fmt.Errorf("overrides: %w", err)
	}
	inputs := []*platformInput{{platform: catalog.Software}, {platform: catalog.Appliance}}
	files := map[catalog.Platform][2]string{
		catalog.Software:  {requestSoftware, replySoftware},
		catalog.Appliance: {requestAppliance, replyAppliance},
	}
	cat := &catalog.Catalog{Format: catalog.FormatVersion}
	for _, in := range inputs {
		names := files[in.platform]
		doc, err := loadSchema(opts.SchemaDir, names[0])
		if err != nil {
			return nil, err
		}
		if in.request, err = buildRequest(doc); err != nil {
			return nil, err
		}
		if doc, err = loadSchema(opts.SchemaDir, names[1]); err != nil {
			return nil, err
		}
		if in.reply, err = buildReply(doc); err != nil {
			return nil, err
		}
		cat.Schemas = append(cat.Schemas,
			catalog.Schema{Role: "request", Platform: in.platform, File: names[0], Version: in.request.version},
			catalog.Schema{Role: "reply", Platform: in.platform, File: names[1], Version: in.reply.version})
	}
	mergeTypes(inputs[0].request, inputs[1].request)
	requests := []*requestSchema{inputs[0].request, inputs[1].request}
	cmdPolicy := applyPolicy(ov, requests)
	errs := applyWildcards(ov, requests)

	builders := map[catalog.Platform]*metricBuilder{}
	for _, in := range inputs {
		builders[in.platform] = newMetricBuilder(ov, in.platform)
	}
	for _, name := range commandNames(inputs) {
		var requested, available []*platformInput
		for _, in := range inputs {
			if in.request.commands[name] == nil {
				continue
			}
			requested = append(requested, in)
			if in.reply.commands[name] != nil {
				available = append(available, in)
			}
		}
		policy := cmdPolicy[name]
		if policy.Class == "" {
			policy = catalog.Policy{Class: catalog.Open}
		}
		if len(available) == 0 {
			cat.Excluded = append(cat.Excluded, catalog.Excluded{Name: name, Platform: platformTag(requested),
				Reason: noReplyReason, Policy: policy})
			continue
		}
		cmd := &catalog.Command{Name: name, Platform: platformTag(available), Policy: policy}
		failed := false
		for _, in := range available {
			root := in.reply.commands[name]
			if err := builders[in.platform].command(root, in.reply.branch, in.reply.choice[root]); err != nil {
				errs = append(errs, err)
				failed = true
			}
		}
		if failed {
			continue
		}
		cmd.Grammars, cmd.Replies = dedup(name, available)
		cat.Commands = append(cat.Commands, cmd)
	}
	if ov.legacy != nil && len(errs) == 0 { // a command that failed above is not in the catalog: that is the error to fix first
		cmds := make(map[string]*catalog.Command, len(cat.Commands))
		for _, c := range cat.Commands {
			cmds[c.Name] = c
		}
		errs = append(errs, legacyBuild(ov.legacy, cmds)...)
	}
	clashes := map[string]bool{}
	for _, in := range inputs {
		builders[in.platform].unitClashes(clashes)
	}
	for _, in := range inputs {
		builders[in.platform].keepUnitWords(clashes)
		for _, msg := range builders[in.platform].collisions() {
			errs = append(errs, errors.New(msg))
		}
	}
	if len(errs) == 0 {
		for _, msg := range ov.unused() {
			errs = append(errs, errors.New(msg))
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("catalog generation failed:\n%w", errors.Join(errs...))
	}
	cat.Types = referencedTypes(cat.Commands)
	return cat, nil
}

// commandNames returns the request schemas' show commands, sorted.
func commandNames(inputs []*platformInput) []string {
	seen := map[string]bool{}
	var out []string
	for _, in := range inputs {
		for _, n := range in.request.order {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

func platformTag(ins []*platformInput) catalog.Platform {
	if len(ins) == 2 {
		return catalog.Both
	}
	return ins[0].platform
}

// mergeTypes renames the simple types that the two request schemas define differently to <name>@<platform>, so both
// can live in one type table.
func mergeTypes(sw, ap *requestSchema) {
	for name, a := range sw.types {
		b, ok := ap.types[name]
		if ok && typeKey(a) != typeKey(b) {
			a.Name, b.Name = name+"@"+string(catalog.Software), name+"@"+string(catalog.Appliance)
		}
	}
}

func typeKey(t *catalog.ValueType) string {
	intOr := func(p *int) string {
		if p == nil {
			return "-"
		}
		return strconv.Itoa(*p)
	}
	return strings.Join([]string{t.Base, intOr(t.MinLength), intOr(t.MaxLength), t.MinInclusive, t.MaxInclusive,
		strings.Join(t.Enum, "\x00"), t.Pattern}, "\x01")
}

// referencedTypes collects the value types used by the catalog's grammars, sorted by name.
func referencedTypes(cmds []*catalog.Command) []*catalog.ValueType {
	byName := map[string]*catalog.ValueType{}
	for _, c := range cmds {
		for _, g := range c.Grammars {
			walkGrammar(g.Root, func(n *catalog.GrammarNode) {
				if n.Type != nil {
					byName[n.Type.Name] = n.Type
				}
			})
		}
	}
	out := make([]*catalog.ValueType, 0, len(byName))
	for _, t := range byName {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// dedup stores a command's grammar and reply once when they are the same on both platforms.
func dedup(name string, ins []*platformInput) ([]*catalog.Grammar, []*catalog.Reply) {
	var grammars []*catalog.Grammar
	var replies []*catalog.Reply
	for _, in := range ins {
		root := in.request.commands[name]
		vpn, item := positionalSlots(root)
		grammars = append(grammars, &catalog.Grammar{Platform: in.platform, Root: root, VPNSlot: vpn, ItemSlot: item})
		replies = append(replies, &catalog.Reply{Platform: in.platform, Root: in.reply.commands[name]})
	}
	if len(ins) == 2 {
		if grammarKey(grammars[0].Root) == grammarKey(grammars[1].Root) {
			g := *grammars[0]
			g.Platform = catalog.Both
			grammars = []*catalog.Grammar{&g}
		}
		if replyKey(replies[0].Root) == replyKey(replies[1].Root) {
			replies = []*catalog.Reply{{Platform: catalog.Both, Root: replies[0].Root}}
		}
	}
	return grammars, replies
}

func grammarKey(n *catalog.GrammarNode) string {
	var b strings.Builder
	var walk func(n *catalog.GrammarNode, d int)
	walk = func(n *catalog.GrammarNode, d int) {
		t := ""
		if n.Type != nil {
			t = n.Type.Name
		}
		fmt.Fprintf(&b, "%d|%s|%s|%d|%d|%s|%q|%v\n", d, n.Kind, n.Name, n.Min, n.Max, t, n.Default, n.Policy)
		for _, c := range n.Children {
			walk(c, d+1)
		}
	}
	walk(n, 0)
	return b.String()
}

func replyKey(n *catalog.ReplyNode) string {
	var b strings.Builder
	var walk func(n *catalog.ReplyNode, d int)
	metric := func(m *catalog.Metric) string {
		if m == nil {
			return "-"
		}
		return fmt.Sprintf("%s|%s|%s|%s|%v|%v|%v", m.OTLPName, m.PromName, m.Unit, m.Kind, m.Labels, m.Text, m.States)
	}
	walk = func(n *catalog.ReplyNode, d int) {
		fmt.Fprintf(&b, "%d|%s|%s|%s|%v|%v|%v|%s|%s\n", d, n.Name, n.Leaf, n.XSDType, n.Enum, n.Row, n.Labels,
			metric(n.Metric), metric(n.Info))
		for _, c := range n.Children {
			walk(c, d+1)
		}
	}
	walk(n, 0)
	return b.String()
}

// WriteFiles writes the generated files below root and removes command docs that are no longer generated.
func WriteFiles(root string, files map[string][]byte) error {
	for _, name := range sortedKeys(files) {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), dirMode); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		if err := os.WriteFile(p, files[name], fileMode); err != nil { //nolint:gosec // generated docs, not secrets
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	extra, err := extraDocs(root, files)
	if err != nil {
		return err
	}
	for _, name := range extra {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
			return fmt.Errorf("remove stale %s: %w", name, err)
		}
	}
	return nil
}

// Stale compares the generated files with those below root and returns one line per missing, outdated or extra file.
func Stale(root string, files map[string][]byte) ([]string, error) {
	var out []string
	for _, name := range sortedKeys(files) {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name))) //nolint:gosec // generator output paths
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out = append(out, name+" is missing")
		case err != nil:
			return nil, fmt.Errorf("read %s: %w", name, err)
		case !bytes.Equal(got, files[name]):
			out = append(out, name+" is outdated")
		}
	}
	extra, err := extraDocs(root, files)
	if err != nil {
		return nil, err
	}
	for _, name := range extra {
		out = append(out, name+" is no longer generated")
	}
	return out, nil
}

// extraDocs lists the command docs below root that files does not contain.
func extraDocs(root string, files map[string][]byte) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(CommandDocDir), "*.md"))
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", CommandDocDir, err)
	}
	var out []string
	for _, m := range matches {
		name := CommandDocDir + "/" + filepath.Base(m)
		if _, ok := files[name]; !ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

func sortedKeys(files map[string][]byte) []string {
	out := make([]string, 0, len(files))
	for k := range files {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
