package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// runGenFlags reads the flag tables and the parameter rows and writes the Flag
// enum and the field tables into the library directory outDir, plus the report.
func runGenFlags(specDir, outDir, report string, stdout io.Writer) error {
	fspec, err := loadFlagSpec(specDir)
	if err != nil {
		return err
	}
	spec, err := loadSpec(specDir)
	if err != nil {
		return err
	}
	fs, err := buildFlags(fspec, spec.Rows)
	if err != nil {
		return err
	}
	idents := buildParams(spec.Rows).Ident
	files := map[string]string{
		"flag_names_gen.go":  renderFlagNames(fs),
		"flag_tables_gen.go": renderFlagTables(fs, idents),
	}
	for i := 0; i*flagConstsPerFile < len(fs.Keys); i++ {
		files[fmt.Sprintf("flag_gen_%02d.go", i+1)] = renderFlagConsts(fs, i*flagConstsPerFile)
	}
	old, _ := filepath.Glob(filepath.Join(outDir, "flag_gen_*.go"))
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := writeGenerated(filepath.Join(outDir, n), files[n]); err != nil {
			return err
		}
		say(stdout, "wrote %s\n", filepath.Join(outDir, n))
	}
	say(stdout, "%d flags, %d tables, %d bindings\n", len(fs.Keys), len(fs.Tables), len(fs.Bindings))
	return writeFlagReport(report, fs, stdout)
}

// writeFlagReport writes the human-readable summary of the generation.
func writeFlagReport(path string, fs flagSet, stdout io.Writer) error {
	var b bytes.Buffer
	n := 0
	for _, d := range fs.Defs {
		n += len(d)
	}
	fmt.Fprintf(&b, "flags: %d\ntables: %d\nfields: %d\nbindings: %d\n", len(fs.Keys), len(fs.Tables), n, len(fs.Bindings))
	section := func(title string, lines []string) {
		fmt.Fprintf(&b, "\n== %s (%d)\n", title, len(lines))
		for _, l := range lines {
			b.WriteString(l + "\n")
		}
	}
	section("identifier collisions", fs.Collisions)
	section("multi-bit fields renamed by table generation", fs.Splits)
	section("names used twice in one table", fs.Duplicates)
	section("anomalies", fs.Anomalies)
	var shared []string
	uses := map[string][]string{}
	for _, defs := range fs.Defs {
		for _, d := range defs {
			uses[d.Key] = append(uses[d.Key], fmt.Sprintf("%s bit %d", fs.Tables[d.Table].Name, d.Bit))
		}
	}
	for _, k := range fs.Keys {
		if len(uses[k]) > 1 {
			shared = append(shared, fmt.Sprintf("%s: %s", fs.Ident[k], strings.Join(uses[k], "; ")))
		}
	}
	section("flags present in several tables", shared)
	var binds []string
	for _, bd := range fs.Bindings {
		binds = append(binds, fmt.Sprintf("IO %d, param %s: %s", bd.ID, bd.ParamKey, fs.Tables[bd.Table].Name))
	}
	section("bindings", binds)
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	say(stdout, "wrote %s\n", path)
	return nil
}

// runGenFlagsCmd implements the genflags subcommand.
func runGenFlagsCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("genflags", flag.ContinueOnError)
	spec := fs.String("spec", "spec", "directory with flags.json, rows.json and models.json")
	out := fs.String("out", "../..", "library directory that receives the generated files")
	report := fs.String("report", "spec/flags_report.txt", "file that receives the generation report")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return runGenFlags(*spec, *out, *report, stdout)
}
