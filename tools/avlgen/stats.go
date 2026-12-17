package main

import (
	"flag"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// meaningKey is the part of a Row that decides what a value means: name,
// size, type, multiplier and enumeration. Descriptions, units, bounds, groups
// and the capitalisation of the name can differ without changing the decoding.
func meaningKey(r Row) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%d|%t|%s|", strings.ToLower(strings.Join(strings.Fields(r.Name), " ")), r.Bytes, r.Variable, r.Type)
	if r.Mult != nil {
		b.WriteString(strconv.FormatFloat(*r.Mult, 'g', -1, 64))
	}
	for _, e := range r.Enum {
		fmt.Fprintf(&b, "|%d=%s", e.Value, e.Label)
	}
	return b.String()
}

// meaning is one distinct meaning of an AVL ID and the models that use it.
type meaning struct {
	Example Row
	Models  []string
}

// meaningsByID groups, for every AVL ID, the models by the meaning they give
// it. Larger groups come first.
func meaningsByID(s Spec) map[int][]meaning {
	groups := map[int]map[string]*meaning{}
	for m, refs := range s.Models {
		for _, ref := range refs {
			row := s.Rows[ref[1]]
			if groups[ref[0]] == nil {
				groups[ref[0]] = map[string]*meaning{}
			}
			k := meaningKey(row)
			g := groups[ref[0]][k]
			if g == nil {
				g = &meaning{Example: row}
				groups[ref[0]][k] = g
			}
			g.Models = append(g.Models, m)
		}
	}
	out := map[int][]meaning{}
	for id, byKey := range groups {
		for _, g := range byKey {
			sort.Strings(g.Models)
			out[id] = append(out[id], *g)
		}
		ms := out[id]
		sort.Slice(ms, func(i, j int) bool {
			if len(ms[i].Models) != len(ms[j].Models) {
				return len(ms[i].Models) > len(ms[j].Models)
			}
			return ms[i].Models[0] < ms[j].Models[0]
		})
	}
	return out
}

// describe renders the meaning of a row on one line.
func describe(r Row) string {
	size := strconv.Itoa(r.Bytes)
	if r.Variable {
		size = "var"
	}
	s := fmt.Sprintf("%q %sB %s", r.Name, size, r.Type)
	if r.Mult != nil {
		s += fmt.Sprintf(" x%g", *r.Mult)
	}
	if n := len(r.Enum); n > 0 {
		var parts []string
		for i, e := range r.Enum {
			if i == 4 {
				parts = append(parts, fmt.Sprintf("... %d values", n))
				break
			}
			parts = append(parts, fmt.Sprintf("%d=%s", e.Value, e.Label))
		}
		s += " enum{" + strings.Join(parts, "; ") + "}"
	}
	return s
}

// shortList renders up to max model codes and a "+N" tail.
func shortList(models []string, max int) string {
	if len(models) <= max {
		return strings.Join(models, " ")
	}
	return fmt.Sprintf("%s +%d", strings.Join(models[:max], " "), len(models)-max)
}

// printMeanings prints every meaning of one AVL ID.
func printMeanings(w io.Writer, id int, ms []meaning, maxModels int) {
	say(w, "ID %d: %d meaning(s)\n", id, len(ms))
	for _, m := range ms {
		say(w, "  [%d models] %s\n      %s\n", len(m.Models), describe(m.Example), shortList(m.Models, maxModels))
	}
}

// parseIDList parses "16,22,51" into ints.
func parseIDList(s string) ([]int, error) {
	var ids []int
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		id, err := strconv.Atoi(f)
		if err != nil {
			return nil, fmt.Errorf("bad ID %q", f)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// runStatsCmd implements the stats subcommand: the measurements that decide
// how per-model meanings are implemented.
func runStatsCmd(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	dir := fs.String("spec", "spec", "directory with rows.json and models.json")
	top := fs.Int("top", 30, "how many IDs with the most distinct meanings to list")
	ids := fs.String("ids", "16,22,51,69,71,76,80,87,105,110,111,199,216,701,10428", "AVL IDs to show in full")
	care := fs.String("models", "FMC640,FMC920,FMC125,FMB920,FMC130,FMT100,FMB125,FMC001,FMC150,FMB130,FMB640,FMM001,RUTX12,FM4200", "models to count rows for")
	if err := fs.Parse(args); err != nil {
		return err
	}
	spec, err := loadSpec(*dir)
	if err != nil {
		return err
	}
	list, err := parseIDList(*ids)
	if err != nil {
		return err
	}
	printStats(stdout, spec, *top, list, strings.Split(*care, ","))
	return nil
}

// printStats prints the row counts, the differing IDs and the detail views.
func printStats(w io.Writer, spec Spec, top int, ids []int, care []string) {
	codes := make([]string, 0, len(spec.Models))
	for m := range spec.Models {
		codes = append(codes, m)
	}
	sort.Strings(codes)
	say(w, "== rows per model (%d models, %d unique rows)\n", len(codes), len(spec.Rows))
	for _, m := range codes {
		say(w, "%s=%d ", m, len(spec.Models[m]))
	}
	say(w, "\n\n== models we care about\n")
	for _, m := range care {
		if refs, ok := spec.Models[m]; ok {
			say(w, "%-8s %d rows\n", m, len(refs))
		} else {
			say(w, "%-8s no page: uses Generic\n", m)
		}
	}
	byID := meaningsByID(spec)
	order := make([]int, 0, len(byID))
	differing := 0
	for id, ms := range byID {
		order = append(order, id)
		if len(ms) > 1 {
			differing++
		}
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := len(byID[order[i]]), len(byID[order[j]])
		if a != b {
			return a > b
		}
		return order[i] < order[j]
	})
	printFamilies(w, spec)
	say(w, "\n== AVL IDs: %d, with more than one meaning: %d\n", len(byID), differing)
	say(w, "\n== top %d IDs by distinct meanings\n", top)
	for _, id := range order[:min(top, len(order))] {
		printMeanings(w, id, byID[id], 8)
	}
	say(w, "\n== requested IDs\n")
	for _, id := range ids {
		if ms, ok := byID[id]; ok {
			printMeanings(w, id, ms, 40)
		} else {
			say(w, "ID %d: not in the spec\n", id)
		}
	}
}
