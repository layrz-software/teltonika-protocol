package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Names of the files that make up the committed spec.
const (
	rowsFile   = "rows.json"
	modelsFile = "models.json"
)

// writeSpec writes rows.json and models.json into dir. The output is
// deterministic: rows are sorted, models are sorted by code, and each row or
// model sits on its own line so that diffs stay readable.
func writeSpec(dir string, s Spec) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	var rows bytes.Buffer
	rows.WriteString("[\n")
	for i, r := range s.Rows {
		b, err := json.Marshal(r)
		if err != nil {
			return fmt.Errorf("encoding row %d: %w", i, err)
		}
		rows.Write(b)
		rows.WriteString(sep(i, len(s.Rows)))
	}
	rows.WriteString("]\n")
	codes := make([]string, 0, len(s.Models))
	for m := range s.Models {
		codes = append(codes, m)
	}
	sort.Strings(codes)
	var models bytes.Buffer
	models.WriteString("{\n")
	for i, m := range codes {
		k, _ := json.Marshal(m)
		v, err := json.Marshal(s.Models[m])
		if err != nil {
			return fmt.Errorf("encoding model %s: %w", m, err)
		}
		models.Write(k)
		models.WriteString(": ")
		models.Write(v)
		models.WriteString(sep(i, len(codes)))
	}
	models.WriteString("}\n")
	if err := os.WriteFile(filepath.Join(dir, rowsFile), rows.Bytes(), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", rowsFile, err)
	}
	if err := os.WriteFile(filepath.Join(dir, modelsFile), models.Bytes(), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", modelsFile, err)
	}
	return nil
}

// sep returns the line ending after element i of n: a comma unless last.
func sep(i, n int) string {
	if i < n-1 {
		return ",\n"
	}
	return "\n"
}

// loadSpec reads a spec written by writeSpec.
func loadSpec(dir string) (Spec, error) {
	var s Spec
	b, err := os.ReadFile(filepath.Join(dir, rowsFile)) //nolint:gosec // the directory is a flag of this local developer tool
	if err != nil {
		return s, fmt.Errorf("reading %s: %w", rowsFile, err)
	}
	if err := json.Unmarshal(b, &s.Rows); err != nil {
		return s, fmt.Errorf("decoding %s: %w", rowsFile, err)
	}
	b, err = os.ReadFile(filepath.Join(dir, modelsFile)) //nolint:gosec // the directory is a flag of this local developer tool
	if err != nil {
		return s, fmt.Errorf("reading %s: %w", modelsFile, err)
	}
	if err := json.Unmarshal(b, &s.Models); err != nil {
		return s, fmt.Errorf("decoding %s: %w", modelsFile, err)
	}
	return s, nil
}
