package main

import (
	"regexp"
	"strconv"
	"strings"
)

// enumLineRe matches "value - label" lines: a decimal or hex value, an
// optional "(decimal)" or "(hex)" alias, a dash-like separator and the label.
// Separators seen on the wiki are -, en dash, em dash, minus sign, ":" and "=".
var enumLineRe = regexp.MustCompile(`^(0[xX][0-9A-Fa-f]+|\d+)(?:\s*\((?:0[xX][0-9A-Fa-f]+|\d+)\))?\s*[-–—−:=]\s*(\S.*)$`)

// inlineSplitRe finds the start of a further "value - label" pair inside one
// line, as in "0 - inactive, 1 - detected".
var inlineSplitRe = regexp.MustCompile(`[,;]\s+(?:0[xX][0-9A-Fa-f]+|\d+)(?:\s*\((?:0[xX][0-9A-Fa-f]+|\d+)\))?\s*[-–—−:=]\s*\S`)

// splitInline cuts a line holding several pairs into one line per pair.
func splitInline(line string) []string {
	locs := inlineSplitRe.FindAllStringIndex(line, -1)
	if locs == nil {
		return []string{line}
	}
	var out []string
	prev := 0
	for _, l := range locs {
		out = append(out, line[prev:l[0]])
		prev = l[0] + len(line[l[0]:l[1]]) - len(strings.TrimLeft(line[l[0]:l[1]], ",; \t"))
	}
	return append(out, line[prev:])
}

// parseEnumValue parses a decimal or 0x-prefixed hexadecimal value.
func parseEnumValue(s string) (uint64, bool) {
	if len(s) > 2 && (s[1] == 'x' || s[1] == 'X') {
		v, err := strconv.ParseUint(s[2:], 16, 64)
		return v, err == nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	return v, err == nil
}

// cleanLabel trims the punctuation lists leave at the end of a label.
func cleanLabel(s string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s), ";,."))
}

// extractEnum splits a description into its enumeration entries and the
// remaining prose. A line is an entry when it matches enumLineRe; repeated
// values keep the first label and are reported in dups.
func extractEnum(desc string) (enum []EnumEntry, prose string, dups []string) {
	seen := map[uint64]bool{}
	var rest []string
	var lines []string
	for _, l := range strings.Split(desc, "\n") {
		if enumLineRe.MatchString(l) {
			lines = append(lines, splitInline(l)...)
			continue
		}
		lines = append(lines, l)
	}
	for _, line := range lines {
		m := enumLineRe.FindStringSubmatch(line)
		if m == nil {
			rest = append(rest, line)
			continue
		}
		v, ok := parseEnumValue(m[1])
		label := cleanLabel(m[2])
		if !ok || label == "" {
			rest = append(rest, line)
			continue
		}
		if seen[v] {
			dups = append(dups, line)
			continue
		}
		seen[v] = true
		enum = append(enum, EnumEntry{Value: v, Label: label})
	}
	return enum, strings.Join(rest, "\n"), dups
}
