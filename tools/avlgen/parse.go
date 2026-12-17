package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"golang.org/x/net/html"
)

// Page is the parse result of one wiki page.
type Page struct {
	// Model is the page's own model code.
	Model string
	// File is the file name inside the input directory.
	File string
	// Tables is the number of parameter tables found on the page.
	Tables int
	// Rows are the normalised rows of all its tables, in page order.
	Rows []PageRow
	// Anomalies are the problems met while parsing, one line each.
	Anomalies []string
}

// parseDir parses every page listed in dir/manifest.json, sorted by model.
func parseDir(dir string) ([]Page, error) {
	b, err := os.ReadFile(filepath.Join(dir, "manifest.json")) //nolint:gosec // the directory is a flag of this local developer tool
	if err != nil {
		return nil, fmt.Errorf("reading manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("decoding manifest: %w", err)
	}
	var pages []Page
	for _, e := range m.Pages {
		model := pageModel(e.Title)
		if model == "" {
			return nil, fmt.Errorf("page %q: no model code in the title", e.Title)
		}
		f, err := os.Open(filepath.Join(dir, e.File)) //nolint:gosec // the directory is a flag of this local developer tool
		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", e.File, err)
		}
		p, err := parsePage(model, f)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.File, err)
		}
		p.File = e.File
		pages = append(pages, p)
	}
	sort.Slice(pages, func(i, j int) bool { return pages[i].Model < pages[j].Model })
	return pages, nil
}

// parsePage parses one rendered page of the given model.
func parsePage(model string, r interface{ Read([]byte) (int, error) }) (Page, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return Page{}, fmt.Errorf("parsing html: %w", err)
	}
	p := Page{Model: model}
	tables := readTables(doc)
	p.Tables = len(tables)
	if len(tables) == 0 {
		p.Anomalies = append(p.Anomalies, "page has no parameter table")
	}
	for _, t := range tables {
		p.Anomalies = append(p.Anomalies, t.Anomalies...)
		for _, raw := range t.Rows {
			ids := splitIDs(raw.Cells[colID])
			if ids == nil {
				p.Anomalies = append(p.Anomalies, fmt.Sprintf("row skipped: AVL ID %q is not a number (name %q)", raw.Cells[colID], raw.Cells[colName]))
				continue
			}
			for _, id := range ids {
				pr, an := normalizeRow(model, raw, id)
				p.Anomalies = append(p.Anomalies, an...)
				p.Rows = append(p.Rows, pr)
			}
		}
	}
	return p, nil
}
