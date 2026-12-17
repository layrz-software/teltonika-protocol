package main

import (
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Column keys of the logical parameter table.
const (
	colNo    = "no"
	colID    = "id"
	colName  = "name"
	colBytes = "bytes"
	colType  = "type"
	colMin   = "min"
	colMax   = "max"
	colMult  = "multiplier"
	colUnits = "units"
	colDesc  = "description"
	colHW    = "hw"
	colGroup = "group"
)

// rawRow is one data row of a parameter table before normalisation: the text
// of every cell by column key, plus the model codes linked in the HW Support
// cell.
type rawRow struct {
	Cells map[string]string
	HW    []string
}

// tableResult is everything read from one parameter table.
type tableResult struct {
	Rows      []rawRow
	Anomalies []string
}

// headerKeys maps a header label, lowercased with whitespace removed, to the
// logical column keys it stands for. "Value range" spans two columns.
var headerKeys = map[string][]string{
	"no.":                       {colNo},
	"propertyidinavlpacket":     {colID},
	"propertyname":              {colName},
	"bytes":                     {colBytes},
	"type":                      {colType},
	"valuerange":                {colMin, colMax},
	"minvalue":                  {colMin},
	"maxvalue":                  {colMax},
	"min":                       {colMin},
	"max":                       {colMax},
	"multiplier":                {colMult},
	"units":                     {colUnits},
	"description":               {colDesc},
	"hwsupport":                 {colHW},
	"parametergroup":            {colGroup},
	"parametergroupdescription": {colGroup},
}

// columnsOf returns the logical column keys of a header row, expanding
// colspans, or nil when the row is not a parameter table header.
func columnsOf(tr *html.Node) []string {
	var cols []string
	seenID := false
	for _, c := range rowCells(tr) {
		if c.Data != "th" {
			return nil
		}
		label := strings.ToLower(strings.Join(strings.Fields(textOf(c)), ""))
		keys, ok := headerKeys[label]
		if !ok {
			// Unknown header (the 1..12 index labels of some pages): keep the
			// position with an unused key so later columns stay aligned.
			span, _ := strconv.Atoi(attr(c, "colspan"))
			keys = make([]string, max(span, 1))
			for i := range keys {
				keys[i] = "?" + label
			}
		}
		if keys[0] == colID {
			seenID = true
		}
		cols = append(cols, keys...)
	}
	if !seenID {
		return nil
	}
	return cols
}

// readTables extracts the rows of every parameter table in the document. A
// parameter table is one whose first header row has a "Property ID in AVL
// packet" column; other tables (enum lists nested in cells) are ignored.
func readTables(doc *html.Node) []tableResult {
	var out []tableResult
	for _, t := range findAll(doc, "table") {
		rows := directRows(t)
		var cols []string
		start := -1
		for i, tr := range rows {
			if cols = columnsOf(tr); cols != nil {
				start = i
				break
			}
		}
		if start < 0 {
			continue
		}
		out = append(out, readRows(rows[start+1:], cols))
	}
	return out
}

// readRows turns the data rows of one table into rawRows using its columns.
func readRows(rows []*html.Node, cols []string) tableResult {
	var res tableResult
	for _, tr := range rows {
		cells := rowCells(tr)
		if !hasData(cells) {
			continue
		}
		if short := len(cols) - len(cells); short == 1 && cols[len(cols)-1] == colGroup {
			// Some rows leave out the trailing Parameter Group cell.
			cols := cols[:len(cols)-1]
			res.Rows = append(res.Rows, readCells(cells, cols))
			continue
		}
		if len(cells) != len(cols) {
			res.Anomalies = append(res.Anomalies, "row skipped: "+strconv.Itoa(len(cells))+" cells, header has "+strconv.Itoa(len(cols))+": "+firstText(cells))
			continue
		}
		res.Rows = append(res.Rows, readCells(cells, cols))
	}
	return res
}

// readCells reads the cells of one row into a rawRow, column by column.
func readCells(cells []*html.Node, cols []string) rawRow {
	r := rawRow{Cells: make(map[string]string, len(cols))}
	for i, c := range cells {
		r.Cells[cols[i]] = textOf(c)
		if cols[i] == colHW {
			r.HW = linkedModels(c)
		}
	}
	return r
}

// hasData reports whether a row has at least one <td>, which separates data
// rows from header rows (all <th>).
func hasData(cells []*html.Node) bool {
	for _, c := range cells {
		if c.Data == "td" {
			return true
		}
	}
	return false
}

// firstText returns the text of the first cell that has any, to identify a
// row in an anomaly message.
func firstText(cells []*html.Node) string {
	for _, c := range cells {
		if t := textOf(c); t != "" {
			return t
		}
	}
	return ""
}
