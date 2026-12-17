package main

import (
	"fmt"
	"math/bits"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// adapterNames maps a normalised header label (lowercase, without spaces or
// hyphens) to the adapter column it stands for.
var adapterNames = map[string]string{
	"lvcan":      "LVCAN",
	"allcan":     "ALLCAN",
	"cancontrol": "CAN-CONTROL",
}

// adapterCol is one column that marks, per bit, whether an adapter supports it.
type adapterCol struct {
	index int
	name  string
}

// flagColumns holds the column indexes of a flag table, found by header label:
// Byte, Bit (the global bit index), "Value bitmasks" (the mask and the meaning
// of the bit) and one column per adapter. A table may also have a separate
// meaning column.
type flagColumns struct {
	byteCol, bitCol, valueCol, meaningCol int
	adapters                              []adapterCol
}

// flagColumnsOf reads a header row. It reports false when the row is not the
// header of a flag table, which needs at least a Bit and a value/mask column.
func flagColumnsOf(labels []string) (flagColumns, bool) {
	c := flagColumns{byteCol: -1, bitCol: -1, valueCol: -1, meaningCol: -1}
	for i, raw := range labels {
		l := strings.ToLower(strings.Join(strings.Fields(raw), " "))
		key := strings.NewReplacer(" ", "", "-", "").Replace(l)
		switch {
		case l == "":
		case adapterNames[key] != "":
			c.adapters = append(c.adapters, adapterCol{i, adapterNames[key]})
		case strings.Contains(l, "value") || strings.Contains(l, "mask"):
			setCol(&c.valueCol, i)
		case strings.HasPrefix(l, "byte"):
			setCol(&c.byteCol, i)
		case strings.HasPrefix(l, "bit"):
			setCol(&c.bitCol, i)
		case strings.Contains(l, "description") || strings.Contains(l, "meaning") || strings.Contains(l, "name"):
			setCol(&c.meaningCol, i)
		}
	}
	return c, c.bitCol >= 0 && c.valueCol >= 0
}

// setCol records the first column that claims a role.
func setCol(dst *int, i int) {
	if *dst < 0 {
		*dst = i
	}
}

// gridRow is one table row with rowspans and colspans expanded, so that the
// text of a spanning cell appears in every column and row it covers.
type gridRow struct {
	cells []string
	// raw is the number of cells the row itself holds.
	raw int
}

// gridOf expands the rows of a table into a rectangular text grid.
func gridOf(rows []*html.Node) []gridRow {
	type carry struct {
		left int
		text string
	}
	var carried []carry
	out := make([]gridRow, 0, len(rows))
	for _, tr := range rows {
		var cells []string
		col := 0
		put := func(text string) {
			cells = append(cells, text)
			col++
		}
		fill := func() {
			for col < len(carried) && carried[col].left > 0 {
				text := carried[col].text
				carried[col].left--
				put(text)
			}
		}
		raw := 0
		for _, c := range rowCells(tr) {
			fill()
			raw++
			text := strings.Join(strings.Split(textOf(c), "\n"), " ")
			cs := max(atoiOr(attr(c, "colspan"), 1), 1)
			rs := max(atoiOr(attr(c, "rowspan"), 1), 1)
			for range cs {
				for len(carried) <= col {
					carried = append(carried, carry{})
				}
				if rs > 1 {
					carried[col] = carry{left: rs - 1, text: text}
				}
				put(text)
			}
		}
		fill()
		out = append(out, gridRow{cells: cells, raw: raw})
	}
	return out
}

// atoiOr parses s as a decimal number, returning def when it is not one.
func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

var (
	// valueMarkRe finds the "0x.." that starts each value of a cell. The
	// values run together, sometimes without a separator ("received0x02"), and
	// sometimes without a dash ("0x01 STOP"), so only the marker is matched.
	valueMarkRe = regexp.MustCompile(`(?i)0x([0-9a-f]{1,2})\b`)
	// fwNoteRe is a firmware remark such as "(from 03.25.15.Rev.142)".
	fwNoteRe = regexp.MustCompile(`(?i)\(\s*from [^)]*\)`)
	// binaryLabelRe finds "1 - business mode" / "0 - private mode" labels.
	binaryLabelRe = regexp.MustCompile(`(?i)\b([01])\s*[-\x{2013}\x{2014}=:]\s*([^,;)]+)`)
	// fieldMaskRe is the "(mask 0x0F value)" remark of a nibble row.
	fieldMaskRe = regexp.MustCompile(`(?i)\(\s*mask\s+0x([0-9a-f]{1,2})[^)]*\)`)
	numberRe    = regexp.MustCompile(`\d+`)
)

// valueEntry is one "0x.. - label" item of a value cell.
type valueEntry struct {
	value int
	label string
}

// valueEntries splits a "Value bitmasks" cell at every 0x marker.
func valueEntries(cell string) []valueEntry {
	marks := valueMarkRe.FindAllStringSubmatchIndex(cell, -1)
	out := make([]valueEntry, 0, len(marks))
	for i, m := range marks {
		end := len(cell)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		v, _ := strconv.ParseInt(cell[m[2]:m[3]], 16, 32)
		label := strings.Trim(cell[m[1]:end], " \t-\u2013\u2014:,;")
		out = append(out, valueEntry{int(v), cleanLine(label)})
	}
	return out
}

// commonPrefix returns the leading words shared by all labels.
func commonPrefix(labels []string) string {
	if len(labels) == 0 {
		return ""
	}
	prefix := strings.Fields(labels[0])
	for _, l := range labels[1:] {
		w := strings.Fields(l)
		n := 0
		for n < len(prefix) && n < len(w) && prefix[n] == w[n] {
			n++
		}
		prefix = prefix[:n]
	}
	return strings.Join(prefix, " ")
}

// flagRows reads the data rows below the header of a flag table. A row is one
// bit, or one multi-bit field whose cell lists all its values.
func flagRows(rows []gridRow, c flagColumns) ([]FlagBit, []string) {
	var out []FlagBit
	var an []string
	cell := func(r gridRow, i int) string {
		if i < 0 || i >= len(r.cells) {
			return ""
		}
		return r.cells[i]
	}
	for _, r := range rows {
		if r.raw < 2 {
			continue
		}
		bitText := cell(r, c.bitCol)
		if !numberRe.MatchString(bitText) {
			continue
		}
		b, notes, err := flagBit(r, c, cell)
		if err != nil {
			an = append(an, fmt.Sprintf("row skipped: bit %q: %v", bitText, err))
			continue
		}
		an = append(an, notes...)
		out = append(out, b)
	}
	return out, an
}

// flagBit builds one FlagBit from a row. The second result lists anomalies
// that did not stop the row from being kept.
func flagBit(r gridRow, c flagColumns, cell func(gridRow, int) string) (FlagBit, []string, error) {
	var an []string
	global, _ := strconv.Atoi(numberRe.FindString(cell(r, c.bitCol)))
	b := FlagBit{Bit: global, Byte: global / 8}
	if t := cell(r, c.byteCol); numberRe.MatchString(t) {
		b.Byte, _ = strconv.Atoi(numberRe.FindString(t))
		switch {
		case global/8 == b.Byte:
		case global < 8:
			// A bit number inside the byte instead of the global one.
			b.Bit = b.Byte*8 + global
		default:
			an = append(an, fmt.Sprintf("bit %d is not in byte %d", global, b.Byte))
		}
	}
	text := cell(r, c.valueCol)
	fieldMask := 0
	if m := fieldMaskRe.FindStringSubmatch(text); m != nil {
		v, _ := strconv.ParseInt(m[1], 16, 32)
		fieldMask = int(v)
		text = fieldMaskRe.ReplaceAllString(text, " ")
	}
	entries := valueEntries(text)
	if len(entries) == 0 {
		return b, nil, fmt.Errorf("no 0x value in %q", text)
	}
	inByte := b.Bit % 8
	switch {
	case fieldMask != 0:
		// A nibble row: "Low nibble (mask 0x0F value) 0x01 - ...".
		low := bits.TrailingZeros(uint(fieldMask))
		b.Width, b.Mask = bits.Len(uint(fieldMask>>low)), fieldMask
		if low != inByte {
			an = append(an, fmt.Sprintf("bit %d: mask 0x%02X starts at bit %d of the byte", b.Bit, fieldMask, low))
		}
		for _, e := range entries {
			b.Values = append(b.Values, EnumEntry{Value: uint64(e.value), Label: e.label}) //nolint:gosec // value comes from a two digit hex number
		}
		b.Meaning = cleanLine(strings.Trim(text[:valueMarkRe.FindStringIndex(text)[0]], " -\u2013\u2014:,;"))
	case len(entries) == 1:
		e := entries[0]
		b.Width, b.Mask, b.Meaning = 1, e.value, e.label
		if e.value != 1<<inByte {
			an = append(an, fmt.Sprintf("bit %d: mask 0x%02X is not 1<<%d", b.Bit, e.value, inByte))
		}
		b.Meaning, b.Notes = splitNotes(b.Meaning)
		b.Values = binaryValues(b.Meaning)
	default:
		all := 0
		labels := make([]string, len(entries))
		for i, e := range entries {
			all |= e.value
			labels[i] = e.label
			b.Values = append(b.Values, EnumEntry{Value: uint64(e.value), Label: e.label}) //nolint:gosec // value comes from a two digit hex number
		}
		b.Width = bits.Len(uint(all))
		if inByte+b.Width > 8 {
			an = append(an, fmt.Sprintf("bit %d: a %d bit field does not fit the byte", b.Bit, b.Width))
		}
		b.Mask = all << inByte
		b.Meaning = commonPrefix(labels)
	}
	if t := cell(r, c.meaningCol); t != "" && b.Meaning == "" {
		b.Meaning = t
	}
	for _, a := range c.adapters {
		if cell(r, a.index) != "" {
			b.Adapters = append(b.Adapters, a.name)
		}
	}
	return b, an, nil
}

// splitNotes moves firmware remarks such as "(from 03.25.15.Rev.142)" out of
// a label.
func splitNotes(label string) (string, string) {
	var notes []string
	for _, n := range fwNoteRe.FindAllString(label, -1) {
		notes = append(notes, strings.TrimSpace(strings.Trim(n, "()")))
	}
	return cleanLine(fwNoteRe.ReplaceAllString(label, "")), strings.Join(notes, "; ")
}

// binaryValues returns the labels of a bit whose meaning spells out both
// states ("1- business mode, 0 - private mode"), or nil.
func binaryValues(label string) []EnumEntry {
	var vals [2]string
	for _, m := range binaryLabelRe.FindAllStringSubmatch(label, -1) {
		n, _ := strconv.Atoi(m[1])
		if vals[n] == "" {
			vals[n] = cleanLine(m[2])
		}
	}
	if vals[0] == "" || vals[1] == "" {
		return nil
	}
	return []EnumEntry{{Value: 0, Label: vals[0]}, {Value: 1, Label: vals[1]}}
}
