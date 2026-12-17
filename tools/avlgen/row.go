package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// missing reports whether a cell holds the wiki's "no value" marker.
func missing(s string) bool {
	switch strings.TrimSpace(s) {
	case "", "-", `\-`, "–", "—", "N/A", "n/a":
		return true
	}
	return false
}

// parseNumber parses a decimal (possibly negative or fractional) or 0x hex
// number. Thousands separators and a leading "+" are tolerated.
func parseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if len(s) > 2 && (s[1] == 'x' || s[1] == 'X') {
		v, err := strconv.ParseUint(s[2:], 16, 64)
		return float64(v), err == nil
	}
	s = strings.ReplaceAll(strings.TrimPrefix(s, "+"), ",", ".")
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// canonicalType normalises the capitalisation of the known type names.
func canonicalType(s string) string {
	if strings.EqualFold(s, "Unsinged") {
		// A typo on several pages.
		return "Unsigned"
	}
	for _, t := range []string{"Unsigned", "Signed", "HEX", "ASCII", "Binary", "String", "Float"} {
		if strings.EqualFold(s, t) {
			return t
		}
	}
	return s
}

// normalizeRow turns the raw cells of a row into a PageRow. Problems that do
// not stop the row are returned as anomalies. id is the AVL ID, already taken
// from the ID cell by splitIDs.
func normalizeRow(model string, r rawRow, id int) (pr PageRow, anomalies []string) {
	c := r.Cells
	row := Row{ID: id, Name: c[colName], Type: canonicalType(strings.TrimSpace(c[colType])), Group: strings.ReplaceAll(c[colGroup], "\n", " ")}
	note := func(format string, args ...any) {
		anomalies = append(anomalies, fmt.Sprintf("id %d: ", id)+fmt.Sprintf(format, args...))
	}
	if row.Name == "" {
		note("empty name")
	}
	row.Bytes, row.Variable, row.BytesRaw = parseBytes(c[colBytes])
	if row.BytesRaw != "" && !row.Variable {
		note("unparsed bytes %q", row.BytesRaw)
	}
	row.Min, row.MinNum = parseBound(c[colMin])
	row.Max, row.MaxNum = parseBound(c[colMax])
	if row.Min != "" && row.MinNum == nil {
		note("unparsed min %q", row.Min)
	}
	if row.Max != "" && row.MaxNum == nil && !strings.EqualFold(row.Max, "max") {
		note("unparsed max %q", row.Max)
	}
	if !missing(c[colMult]) {
		// "0.1*" carries a footnote marker; the number is what matters.
		if v, ok := parseNumber(strings.TrimRight(c[colMult], "* ")); ok {
			row.Mult = &v
		} else {
			row.MultRaw = c[colMult]
			note("unparsed multiplier %q", row.MultRaw)
		}
	}
	if !missing(c[colUnits]) {
		row.Units = strings.ReplaceAll(c[colUnits], "\n", " ")
	}
	var dups []string
	row.Enum, row.Desc, dups = extractEnum(c[colDesc])
	for _, d := range dups {
		note("duplicate enum value dropped: %q", d)
	}
	if len(row.Enum) == 1 {
		note("single-entry enum %q (check it is not prose)", row.Enum[0].Label)
	}
	return PageRow{Row: row, Model: model, HW: r.HW}, anomalies
}

// bytesRangeRe matches a length range such as "1-8".
var bytesRangeRe = regexp.MustCompile(`^\d+\s*[-–]\s*\d+$`)

// idLineRe matches one "COM1 - 11708" line of an ID cell that holds several IDs.
var idLineRe = regexp.MustCompile(`^\S+\s*[-–]\s*(\d+)$`)

// splitIDs returns the AVL IDs of an ID cell: one number, or one per
// "COM1 - 11708" line. It returns nil when the cell is neither.
func splitIDs(s string) []int {
	if id, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && id >= 0 {
		return []int{id}
	}
	var ids []int
	for _, line := range strings.Split(s, "\n") {
		m := idLineRe.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			return nil
		}
		id, _ := strconv.Atoi(m[1])
		ids = append(ids, id)
	}
	return ids
}

// parseBytes reads the Bytes cell: a number, "Variable", or unparsed raw text.
func parseBytes(s string) (n int, variable bool, raw string) {
	s = strings.TrimSpace(s)
	switch {
	case missing(s):
		return 0, false, ""
	case strings.EqualFold(s, "variable"), strings.EqualFold(s, "var"):
		return 0, true, ""
	case bytesRangeRe.MatchString(s):
		// "1-8": a length that varies; keep the range text.
		return 0, true, s
	}
	if v, err := strconv.Atoi(s); err == nil && v >= 0 {
		return v, false, ""
	}
	return 0, false, s
}

// parseBound reads a Min or Max cell, keeping the raw text and the number
// when there is one.
func parseBound(s string) (string, *float64) {
	if missing(s) {
		return "", nil
	}
	s = strings.TrimSpace(s)
	if v, ok := parseNumber(s); ok {
		return s, &v
	}
	return s, nil
}
