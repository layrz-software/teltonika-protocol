package main

import (
	"encoding/json"
	"fmt"
	"sort"
)

// rowKey is the canonical identity of a row definition, used to de-duplicate.
func rowKey(r Row) string {
	b, err := json.Marshal(r)
	if err != nil {
		// Row only holds strings, numbers and slices of them.
		panic(fmt.Sprintf("marshalling a row: %v", err))
	}
	return string(b)
}

// pickRows chooses the row that defines an AVL ID for the page's own model
// among the rows the page lists for that ID. A page documents one model, so a
// single row always applies, whatever its HW Support cell says: the cell is
// often a stale family list that omits the model. HW Support only decides
// between several different rows for the same ID: those listing the model win,
// then those with no list at all. A remaining tie keeps the first row and is
// reported.
func pickRows(model string, rows []PageRow) (PageRow, string) {
	if len(rows) == 1 {
		return rows[0], ""
	}
	cands := filterRows(rows, func(r PageRow) bool { return contains(r.HW, model) })
	if len(cands) == 0 {
		cands = filterRows(rows, func(r PageRow) bool { return len(r.HW) == 0 })
	}
	if len(cands) == 0 {
		cands = rows
	}
	distinct := map[string]bool{}
	for _, c := range cands {
		distinct[meaningKey(c.Row)] = true
	}
	note := ""
	if len(distinct) > 1 {
		note = fmt.Sprintf("%s id %d: %d different rows still apply after HW Support, kept the first", model, rows[0].ID, len(distinct))
	}
	return cands[0], note
}

// filterRows returns the rows for which keep is true.
func filterRows(rows []PageRow, keep func(PageRow) bool) []PageRow {
	var out []PageRow
	for _, r := range rows {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

// contains reports whether list has s.
func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// BuildReport carries what buildSpec noticed besides the spec itself.
type BuildReport struct {
	// Ambiguous lists IDs where HW Support could not pick a single row.
	Ambiguous []string
	// HWOnly lists models named in HW Support cells that have no page.
	HWOnly []string
	// NoHW counts rows with no HW Support list at all, by page model.
	NoHW map[string]int
	// OwnMissing counts, by page model, the rows whose HW Support list is not
	// empty and leaves the page's own model out.
	OwnMissing map[string]int
}

// buildSpec de-duplicates the rows of all pages and assigns them to models:
// every page defines its own model, see pickRows.
func buildSpec(pages []Page) (Spec, BuildReport) {
	rep := BuildReport{NoHW: map[string]int{}, OwnMissing: map[string]int{}}
	spec := Spec{Models: map[string][]Ref{}}
	have := map[string]bool{}
	listed := map[string]bool{}
	chosen := map[string]map[int]Row{}
	for _, p := range pages {
		have[p.Model] = true
		byID := map[int][]PageRow{}
		for _, r := range p.Rows {
			byID[r.ID] = append(byID[r.ID], r)
			for _, m := range r.HW {
				listed[m] = true
			}
			switch {
			case len(r.HW) == 0:
				rep.NoHW[p.Model]++
			case !contains(r.HW, p.Model):
				rep.OwnMissing[p.Model]++
			}
		}
		chosen[p.Model] = map[int]Row{}
		for id, rows := range byID {
			r, note := pickRows(p.Model, rows)
			if note != "" {
				rep.Ambiguous = append(rep.Ambiguous, note)
			}
			chosen[p.Model][id] = r.Row
		}
	}
	for m := range listed {
		if !have[m] {
			rep.HWOnly = append(rep.HWOnly, m)
		}
	}
	sort.Strings(rep.HWOnly)
	sort.Strings(rep.Ambiguous)
	spec.Rows, spec.Models = dedupe(chosen)
	return spec, rep
}

// dedupe collects the unique rows of all models, sorted by ID then content,
// and returns each model's (ID, row index) list sorted by ID.
func dedupe(chosen map[string]map[int]Row) ([]Row, map[string][]Ref) {
	uniq := map[string]Row{}
	for _, rows := range chosen {
		for _, r := range rows {
			uniq[rowKey(r)] = r
		}
	}
	keys := make([]string, 0, len(uniq))
	for k := range uniq {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := uniq[keys[i]], uniq[keys[j]]
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return keys[i] < keys[j]
	})
	index := make(map[string]int, len(keys))
	rows := make([]Row, len(keys))
	for i, k := range keys {
		index[k] = i
		rows[i] = uniq[k]
	}
	models := map[string][]Ref{}
	for m, byID := range chosen {
		refs := make([]Ref, 0, len(byID))
		for id, r := range byID {
			refs = append(refs, Ref{id, index[rowKey(r)]})
		}
		sort.Slice(refs, func(i, j int) bool { return refs[i][0] < refs[j][0] })
		models[m] = refs
	}
	return rows, models
}
