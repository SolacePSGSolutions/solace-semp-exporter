// Command replyfixtures regenerates the synthetic SEMP v1 replies read by the flattener's golden test.
//
// Run it via `go generate ./internal/flatten/...` after a catalog change, then review the diff of
// internal/flatten/testdata/synthetic.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"solace_semp_exporter/internal/catalog"
	"solace_semp_exporter/internal/flatten/replyfixture"
)

func main() {
	outDir := flag.String("out", "internal/flatten/testdata/synthetic", "directory to write the <command>.xml replies to")
	flag.Parse()

	if err := run(*outDir); err != nil {
		fmt.Fprintln(os.Stderr, "replyfixtures:", err)
		os.Exit(1)
	}
}

// run writes every reply into outDir and removes the *.xml files there that are no longer generated.
func run(outDir string) error {
	cat, err := catalog.Load()
	if err != nil {
		return fmt.Errorf("load the catalog: %w", err)
	}
	files, err := replyfixture.Generate(cat)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", outDir, err)
	}
	stale, err := filepath.Glob(filepath.Join(outDir, "*.xml"))
	if err != nil {
		return err
	}
	for _, path := range stale {
		if _, ok := files[filepath.Base(path)]; ok {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove stale %s: %w", path, err)
		}
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(outDir, name), files[name], 0o644); err != nil { //nolint:gosec // test fixtures, not secrets
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	fmt.Printf("replyfixtures: wrote %d replies to %s\n", len(names), outDir)
	return nil
}
