package main

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// modelCodeRe matches a Teltonika model code such as FMB920, FM36M1 or
// ATC700: letters first, at least one digit, no spaces. Placeholders such as
// FMBXXX have no digit and do not match.
var modelCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9-]{2,}$`)

// hasDigit reports whether s contains an ASCII digit.
func hasDigit(s string) bool { return strings.ContainsAny(s, "0123456789") }

// normalizeModel returns the upper-case model code in s, or "" when s is not
// a model code (placeholders, "[Expand]", prose).
func normalizeModel(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if modelCodeRe.MatchString(s) && hasDigit(s) {
		return s
	}
	return ""
}

// linkedModels returns the model codes linked inside a HW Support cell, in
// order and without repeats. Unlinked text (the "FMBXXX" placeholder, the
// "[Expand]" toggle) is ignored.
func linkedModels(cell *html.Node) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range findAll(cell, "a") {
		code := normalizeModel(attr(a, "title"))
		if code == "" {
			code = normalizeModel(textOf(a))
		}
		if code != "" && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}

// pageModel returns the model code of a page from its manifest title, for
// example "FMB920" from "FMB920 Teltonika Data Sending Parameters ID".
func pageModel(title string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(title), " ")
	return normalizeModel(first)
}

// appliesTo returns the models a row of the page for model applies to: the
// models listed in its HW Support cell plus the page's own model, which the
// wiki sometimes omits on basic IDs.
func appliesTo(model string, hw []string) []string {
	out := []string{model}
	for _, m := range hw {
		if m != model {
			out = append(out, m)
		}
	}
	return out
}
