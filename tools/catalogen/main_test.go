package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solace_semp_exporter/internal/catalog/catalogen"
)

const fixture = "../../internal/catalog/catalogen/testdata/basic"

func TestRun(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	opts := catalogen.Options{SchemaDir: fixture, OverrideDir: filepath.Join(fixture, "overrides")}
	if err := run(&out, opts, root); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "catalogen: wrote 7 files below ") {
		t.Errorf("output = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(catalogen.CatalogFile))); err != nil {
		t.Error(err)
	}
}

func TestRunErrors(t *testing.T) {
	var out bytes.Buffer
	if err := run(&out, catalogen.Options{SchemaDir: t.TempDir(), OverrideDir: t.TempDir()}, t.TempDir()); err == nil {
		t.Error("missing schemas: want an error")
	}
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	opts := catalogen.Options{SchemaDir: fixture, OverrideDir: filepath.Join(fixture, "overrides")}
	if err := run(&out, opts, notDir); err == nil {
		t.Error("root is a file: want an error")
	}
	if out.Len() != 0 {
		t.Errorf("output after errors = %q", out.String())
	}
}
