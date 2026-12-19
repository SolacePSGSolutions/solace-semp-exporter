// Command catalogen regenerates the SEMP v1 show-command catalog (internal/catalog/catalog.json) and its docs
// (docs/CATALOG.md, docs/catalog/) from the schemas in sempv1/ and the override files in internal/catalog/overrides/.
//
// Run it via `go generate ./internal/catalog`, or through the gate task with `CATALOG_UPDATE=1 ./scripts/dev.sh
// test` (the freshness test runs the same generator), then review the diff (see docs/CATALOG.md).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"solace_semp_exporter/internal/catalog/catalogen"
)

func main() {
	schemas := flag.String("schemas", "sempv1", "directory holding the four SEMP v1 XSDs")
	overrides := flag.String("overrides", "internal/catalog/overrides", "directory holding the override files")
	root := flag.String("root", ".", "repository root the outputs are written below")
	flag.Parse()

	if err := run(os.Stdout, catalogen.Options{SchemaDir: *schemas, OverrideDir: *overrides}, *root); err != nil {
		fmt.Fprintln(os.Stderr, "catalogen:", err)
		os.Exit(1)
	}
}

func run(out io.Writer, opts catalogen.Options, root string) error {
	files, err := catalogen.Generate(opts)
	if err != nil {
		return err
	}
	if err := catalogen.WriteFiles(root, files); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "catalogen: wrote %d files below %s\n", len(files), root)
	return err
}
