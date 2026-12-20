package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunWritesFilesAndRemovesStaleOnes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, "stale.xml")
	keep := filepath.Join(dir, "notes.txt")
	for _, p := range []string{stale, keep} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale.xml still exists (err=%v)", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("a non-xml file was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "memory.xml")); err != nil {
		t.Errorf("memory.xml was not written: %v", err)
	}
}

func TestRunFailsWhenTheOutputPathIsAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(filepath.Join(file, "sub")); err == nil {
		t.Fatal("run into a path below a regular file succeeded")
	}
}
