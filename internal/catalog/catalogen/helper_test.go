package catalogen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fixtureDir holds the synthetic schemas and override files of the generator tests: two tiny request and reply
// schemas per platform that exercise every construct the generator supports.
const fixtureDir = "testdata/basic"

// fixture copies the fixture into a temporary directory, replaces the files named in edits (paths relative to the
// fixture, e.g. "overrides/labels.txt"; an empty content deletes the file) and returns the options for the copy.
func fixture(t *testing.T, edits map[string]string) Options {
	t.Helper()
	dir := t.TempDir()
	err := filepath.WalkDir(fixtureDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(fixtureDir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, content := range edits {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if content == "" {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Options{SchemaDir: dir, OverrideDir: filepath.Join(dir, "overrides")}
}

// fixtureFile returns a fixture file with old replaced by new; old must occur.
func fixtureFile(t *testing.T, rel, old, new string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s does not contain %q", rel, old)
	}
	return strings.Replace(string(data), old, new, 1)
}

// wantError fails unless err is non-nil and contains every substring of want.
func wantError(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want one containing %q", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not contain %q", err, w)
		}
	}
}

// filePos matches the file:line prefix every schema error starts with.
var filePos = regexp.MustCompile(`^test\.xsd:\d+: `)

// requestXSD wraps show-command declarations (and top-level types) into a request schema.
func requestXSD(types, commands string) string {
	return `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
<xs:complexType name="keywordType"/>
` + types + `
<xs:element name="rpc"><xs:complexType><xs:choice>
<xs:element name="show"><xs:complexType><xs:choice>
` + commands + `
</xs:choice></xs:complexType></xs:element>
</xs:choice>
<xs:attribute name="semp-version" default="v1"/>
</xs:complexType></xs:element>
</xs:schema>`
}

// replyXSD wraps show-command declarations (and top-level types) into a reply schema.
func replyXSD(types, commands string) string {
	return `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" version="v1">
` + types + `
<xs:element name="rpc-reply"><xs:complexType><xs:sequence>
<xs:element name="rpc"><xs:complexType><xs:choice>
<xs:element name="show"><xs:complexType><xs:choice>
` + commands + `
</xs:choice></xs:complexType></xs:element>
</xs:choice></xs:complexType></xs:element>
</xs:sequence></xs:complexType></xs:element>
</xs:schema>`
}

func parseRequest(t *testing.T, xsd string) (*requestSchema, error) {
	t.Helper()
	doc, err := newSchemaDoc("test.xsd", []byte(xsd))
	if err != nil {
		t.Fatal(err)
	}
	return buildRequest(doc)
}

func parseReply(t *testing.T, xsd string) (*replySchema, error) {
	t.Helper()
	doc, err := newSchemaDoc("test.xsd", []byte(xsd))
	if err != nil {
		t.Fatal(err)
	}
	return buildReply(doc)
}
