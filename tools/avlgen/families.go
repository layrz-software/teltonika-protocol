package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// modelSignature returns a string that is equal for two models exactly when
// they give every AVL ID the same meaning.
func modelSignature(s Spec, model string) string {
	var b strings.Builder
	for _, ref := range s.Models[model] {
		fmt.Fprintf(&b, "%d:%s\n", ref[0], meaningKey(s.Rows[ref[1]]))
	}
	return b.String()
}

// families groups the models whose meaning tables are identical. Larger
// groups come first, members are sorted.
func families(s Spec) [][]string {
	bySig := map[string][]string{}
	for m := range s.Models {
		sig := modelSignature(s, m)
		bySig[sig] = append(bySig[sig], m)
	}
	out := make([][]string, 0, len(bySig))
	for _, g := range bySig {
		sort.Strings(g)
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i]) != len(out[j]) {
			return len(out[i]) > len(out[j])
		}
		return out[i][0] < out[j][0]
	})
	return out
}

// printFamilies prints each group of models that decode identically.
func printFamilies(w io.Writer, s Spec) {
	fs := families(s)
	say(w, "\n== %d families of models with identical meanings (%d models)\n", len(fs), len(s.Models))
	for _, g := range fs {
		say(w, "[%d] %s  (%d IDs)\n", len(g), strings.Join(g, " "), len(s.Models[g[0]]))
	}
}
