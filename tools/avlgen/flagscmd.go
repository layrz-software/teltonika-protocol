package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// defaultRequiredFlagIOs are the IOs parse-flags insists on finding a bit
// table for: the CAN adapter flag IOs the library decodes.
const defaultRequiredFlagIOs = "123,132,517,518,519"

// runParseFlagsCmd implements the parse-flags subcommand: it reads the extra
// pages fetched by fetch-extra and writes the bit layout of the CAN adapter
// state flags into -out/flags.json.
func runParseFlagsCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("parse-flags", flag.ContinueOnError)
	in := fs.String("in", extraDir, "directory with the extra .html pages and manifest.json")
	out := fs.String("out", "spec", "directory that receives flags.json")
	req := fs.String("require", defaultRequiredFlagIOs, "comma-separated IOs that must have a bit table (empty to disable the check)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	required, err := parseIOList(*req)
	if err != nil {
		return err
	}
	spec, anomalies, err := parseFlagsDir(*in)
	if err != nil {
		return err
	}
	if err := checkFlagSpec(spec, required, *in); err != nil {
		return err
	}
	if err := writeFlagSpec(*out, spec); err != nil {
		return err
	}
	printFlagSummary(stdout, filepath.Join(*out, flagsFile), spec, anomalies)
	return nil
}

// parseIOList parses a comma-separated list of AVL IDs.
func parseIOList(s string) ([]int, error) {
	var ids []int
	for f := range strings.SplitSeq(s, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, fmt.Errorf("-require: %q is not an AVL ID", f)
		}
		ids = append(ids, n)
	}
	return ids, nil
}

// parseFlagsDir parses every page listed in dir/manifest.json and, when it
// exists, in dir/history/manifest.json (old revisions). Pages may be HTML or
// wikitext. Anomalies are prefixed with the page title. At least one of the two
// manifests must exist.
func parseFlagsDir(dir string) (FlagSpec, []string, error) {
	var spec FlagSpec
	var anomalies []string
	for _, d := range []string{dir, filepath.Join(dir, historyDirName)} {
		b, err := os.ReadFile(filepath.Join(d, manifestName)) //nolint:gosec // the directory is a flag of this local developer tool
		if errors.Is(err, os.ErrNotExist) && d != dir {
			continue
		}
		if err != nil {
			return spec, nil, fmt.Errorf("reading manifest (run make wiki-fetch-extra first): %w", err)
		}
		var m manifest
		if err := json.Unmarshal(b, &m); err != nil {
			return spec, nil, fmt.Errorf("decoding %s: %w", filepath.Join(d, manifestName), err)
		}
		for _, e := range m.Pages {
			f, err := os.Open(filepath.Join(d, e.File)) //nolint:gosec // the directory is a flag of this local developer tool
			if err != nil {
				return spec, nil, fmt.Errorf("opening %s: %w", e.File, err)
			}
			tables, an, err := parseFlagsContent(e.Title, e.Format, f)
			_ = f.Close()
			if err != nil {
				return spec, nil, fmt.Errorf("%s: %w", e.File, err)
			}
			spec.Tables = append(spec.Tables, tables...)
			for _, a := range an {
				anomalies = append(anomalies, e.Title+": "+a)
			}
		}
	}
	return spec, anomalies, nil
}

// checkFlagSpec fails, naming the pages and what was found, when the spec has
// no table at all or lacks a table for a required IO.
func checkFlagSpec(s FlagSpec, required []int, dir string) error {
	if len(s.Tables) == 0 {
		return fmt.Errorf("no CAN adapter state-flag bit table found in %s: the pages do not contain a table with a bit or mask column next to a description column under a heading naming a flag IO (123, 132, 517..522, ...); the wiki layout probably changed", dir)
	}
	have := map[int]bool{}
	for _, t := range s.Tables {
		for _, id := range t.IOs {
			have[id] = true
		}
	}
	var missing []string
	for _, id := range required {
		if !have[id] {
			missing = append(missing, strconv.Itoa(id))
		}
	}
	if len(missing) > 0 {
		var found []string
		for id := range have {
			found = append(found, strconv.Itoa(id))
		}
		sort.Strings(found)
		return errors.New("no bit table found for IO " + strings.Join(missing, ", ") + " in " + dir + " (tables found for: " + strings.Join(found, ", ") + "); pass -require to change the expected IOs")
	}
	return nil
}

// printFlagSummary prints what a parse-flags run produced.
func printFlagSummary(w io.Writer, path string, s FlagSpec, anomalies []string) {
	say(w, "flag tables: %d, written to %s\n", len(s.Tables), path)
	for _, t := range s.Tables {
		say(w, "  %-22s IO %v: %d bits (%s)\n", t.Source, t.IOs, len(t.Bits), t.Name)
	}
	say(w, "anomalies: %d\n", len(anomalies))
	for _, a := range anomalies {
		sayln(w, "  "+a)
	}
}
