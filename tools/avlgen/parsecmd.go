package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// runParseCmd implements the parse subcommand: it parses the rendered pages
// in -in and writes the de-duplicated spec into -out.
func runParseCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	in := fs.String("in", "wiki-html", "directory with the rendered .html pages and manifest.json")
	out := fs.String("out", "spec", "directory that receives rows.json and models.json")
	an := fs.String("anomalies", "", "optional file that receives every parse anomaly, one per line")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pages, err := parseDir(*in)
	if err != nil {
		return err
	}
	spec, rep := buildSpec(pages)
	if err := writeSpec(*out, spec); err != nil {
		return err
	}
	printParseSummary(stdout, *out, pages, spec, rep)
	if *an != "" {
		return writeAnomalies(*an, pages, rep)
	}
	return nil
}

// numRe matches the numbers in an anomaly line so that lines that differ only
// by AVL ID or value group together.
var numRe = regexp.MustCompile(`\d+`)

// anomalyKind reduces an anomaly line to its kind: numbers become "#" and the
// quoted values are dropped.
func anomalyKind(a string) string {
	if i := strings.Index(a, `"`); i >= 0 {
		a = a[:i]
	}
	return numRe.ReplaceAllString(a, "#")
}

// printParseSummary prints the sizes and the anomaly summary of a parse run.
func printParseSummary(w io.Writer, out string, pages []Page, spec Spec, rep BuildReport) {
	rows, tables := 0, 0
	kinds := map[string]int{}
	for _, p := range pages {
		rows += len(p.Rows)
		tables += p.Tables
		for _, a := range p.Anomalies {
			kinds[anomalyKind(a)]++
		}
	}
	say(w, "pages: %d, parameter tables: %d, rows read: %d\n", len(pages), tables, rows)
	say(w, "unique rows: %d, models: %d\n", len(spec.Rows), len(spec.Models))
	for _, f := range []string{rowsFile, modelsFile} {
		if st, err := os.Stat(filepath.Join(out, f)); err == nil {
			say(w, "%s: %d bytes\n", filepath.Join(out, f), st.Size())
		}
	}
	say(w, "models named in HW Support without a page: %d\n", len(rep.HWOnly))
	say(w, "IDs where HW Support could not pick one row: %d\n", len(rep.Ambiguous))
	ks := make([]string, 0, len(kinds))
	for k := range kinds {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	say(w, "anomaly kinds (%d):\n", len(ks))
	for _, k := range ks {
		say(w, "  %5d  %s\n", kinds[k], k)
	}
}

// writeAnomalies writes every anomaly and build note, one per line.
func writeAnomalies(path string, pages []Page, rep BuildReport) error {
	var b strings.Builder
	for _, p := range pages {
		if p.Tables == 0 {
			fmt.Fprintf(&b, "%s: no table\n", p.Model)
		}
		for _, a := range p.Anomalies {
			fmt.Fprintf(&b, "%s: %s\n", p.Model, a)
		}
	}
	for _, a := range rep.Ambiguous {
		fmt.Fprintf(&b, "ambiguous: %s\n", a)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}

// runGenModelCmd implements the genmodel subcommand.
func runGenModelCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("genmodel", flag.ContinueOnError)
	spec := fs.String("spec", "spec", "directory with rows.json and models.json")
	out := fs.String("out", "model_gen.go", "file to write the generated Model enum to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runGenModel(*spec, *out, stdout)
}
