package main

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// flagNames maps the normalised name of a flag IO to the AVL IDs that carry
// it. The longest name is tried first so that "control state flags p4" wins
// over "control state flags". A name shared by two generations (the plain
// FMB1xx IO and the LVCAN one) keeps both IDs.
var flagNames = []struct {
	name string
	ios  []int
}{
	{"agricultural machinery flags", []int{39, 124}},
	{"agricultural state flags p2", []int{39, 124}},
	{"control state flags p2", []int{38, 123}},
	{"security state flags p2", []int{47, 132}},
	{"agricultural state flags p4", []int{520}},
	{"control state flags p4", []int{518}},
	{"indicator state flags p4", []int{519}},
	{"cistern state flags p4", []int{522}},
	{"security state flags p4", []int{517}},
	{"utility state flags p4", []int{521}},
	// Without "P4" a heading may cover every generation of the flag, the P4
	// IO included.
	{"agricultural state flags", []int{39, 124, 520}},
	{"control state flags", []int{38, 123, 518}},
	{"security state flags", []int{47, 132, 517}},
	{"indicator state flags", []int{519}},
	{"utility state flags", []int{521}},
	{"cistern state flags", []int{522}},
}

// flagAbbreviations maps the abbreviation a heading may carry, as in
// "Security state flags (SSF)", to the IOs of that flag.
var flagAbbreviations = map[string][]int{
	"ssf": {47, 132, 517},
	"csf": {38, 123, 518},
	"isf": {519},
	"asf": {39, 124, 520},
	"usf": {521},
}

// flagIOSet holds every AVL ID a heading may name explicitly.
var flagIOSet = map[int]bool{38: true, 39: true, 47: true, 123: true, 124: true, 132: true, 517: true, 518: true, 519: true, 520: true, 521: true, 522: true}

var (
	editRe   = regexp.MustCompile(`(?i)\[\s*edit[^\]]*\]`)
	abbrevRe = regexp.MustCompile(`(?i)\((ssf|csf|isf|asf|usf)\)|^\s*(ssf|csf|isf|asf|usf)\s*$`)
	nameJunk = regexp.MustCompile(`(?i)lv-?can|all-?can|\(.*?\)|[^a-z0-9 ]`)
)

// resolveIOs returns the flag IOs a heading names: the IDs it prints, or else
// the IDs of the flag name it contains. nil means the text names no flag IO.
func resolveIOs(text string) []int {
	var ids []int
	for _, m := range numberRe.FindAllString(text, -1) {
		if n, _ := strconv.Atoi(m); flagIOSet[n] {
			ids = append(ids, n)
		}
	}
	if len(ids) > 0 {
		sort.Ints(ids)
		return ids
	}
	norm := strings.Join(strings.Fields(nameJunk.ReplaceAllString(strings.ToLower(text), " ")), " ")
	for _, f := range flagNames {
		if strings.Contains(norm, f.name) {
			return append([]int(nil), f.ios...)
		}
	}
	if m := abbrevRe.FindStringSubmatch(text); m != nil {
		return append([]int(nil), flagAbbreviations[strings.ToLower(m[1]+m[2])]...)
	}
	return nil
}

// headingText returns the visible text of a heading without the "[edit]"
// links MediaWiki adds.
func headingText(n *html.Node) string {
	return cleanLine(editRe.ReplaceAllString(strings.ReplaceAll(textOf(n), "\n", " "), ""))
}

// heading is one open section heading.
type heading struct {
	level int
	text  string
}

// flagWalker reads a document in order, remembering the headings above the
// current position so that each table can be attributed to a flag IO.
type flagWalker struct {
	source    string
	tables    []FlagTable
	anomalies []string
	headings  []heading
	// loose is the latest short paragraph or bold line that names a flag IO
	// since the last table: some pages use it instead of a heading.
	loose string
}

// parseFlagsPage extracts every flag bit table of one rendered page.
func parseFlagsPage(source string, r io.Reader) ([]FlagTable, []string, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, nil, fmt.Errorf("parsing html: %w", err)
	}
	w := &flagWalker{source: source}
	w.visit(doc)
	return w.tables, w.anomalies, nil
}

// parseFlagsContent is parseFlagsPage for a page in the given content format
// (formatHTML or formatWikitext).
func parseFlagsContent(source, format string, r io.Reader) ([]FlagTable, []string, error) {
	if format != formatWikitext {
		return parseFlagsPage(source, r)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("reading wikitext: %w", err)
	}
	return parseFlagsPage(source, strings.NewReader(wikitextToHTML(string(b))))
}

// visit walks the children of n in document order.
func (w *flagWalker) visit(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		switch c.Data {
		case "script", "style":
		case "h1", "h2", "h3", "h4", "h5", "h6":
			w.openHeading(c)
		case "table":
			w.table(c)
		case "p", "dt", "b", "strong":
			w.noteLine(headingText(c))
			w.visit(c)
		default:
			w.visit(c)
		}
	}
}

// openHeading closes the headings at or below the new one and opens it.
func (w *flagWalker) openHeading(h *html.Node) {
	level := int(h.Data[1] - '0')
	for len(w.headings) > 0 && w.headings[len(w.headings)-1].level >= level {
		w.headings = w.headings[:len(w.headings)-1]
	}
	w.headings = append(w.headings, heading{level, headingText(h)})
	w.loose = ""
}

// noteLine remembers a short line that names a flag IO.
func (w *flagWalker) noteLine(text string) {
	if text == "" || len(text) > 120 {
		return
	}
	if resolveIOs(text) != nil {
		w.loose = text
	}
}

// owner finds the name and IOs of what the next table or list documents:
// the first of the given titles, the loose line and the open headings
// (innermost first) that names a flag IO.
func (w *flagWalker) owner(titles ...string) (string, []int) {
	cands := append(append([]string(nil), titles...), w.loose)
	for i := len(w.headings) - 1; i >= 0; i-- {
		cands = append(cands, w.headings[i].text)
	}
	for _, t := range cands {
		if ios := resolveIOs(t); ios != nil {
			return t, ios
		}
	}
	return "", nil
}

// table reads one table. A table that contains other tables is a layout
// table: it is only walked, so that the nested tables are read in order. Tables
// that are not flag tables (no Bit and Value columns, or no flag IO in the
// title or headings above them) are ignored.
func (w *flagWalker) table(t *html.Node) {
	defer func() { w.loose = "" }()
	if len(findAll(t, "table")) > 0 {
		w.visit(t)
		return
	}
	grid := gridOf(directRows(t))
	var title string
	for _, c := range findAll(t, "caption") {
		title = headingText(c)
	}
	for i, r := range grid {
		if i > 3 {
			break
		}
		if r.raw == 1 && title == "" {
			title = r.cells[0]
			continue
		}
		cols, ok := flagColumnsOf(r.cells)
		if !ok {
			continue
		}
		name, ios := w.owner(title)
		if ios == nil {
			w.anomalies = append(w.anomalies, fmt.Sprintf("table with %d rows has bit columns but no flag IO in its title or headings", len(grid)-i-1))
			return
		}
		bitRows, an := flagRows(grid[i+1:], cols)
		w.anomalies = append(w.anomalies, an...)
		w.add(name, ios, bitRows)
		return
	}
}

// add records a table when it has bits.
func (w *flagWalker) add(name string, ios []int, b []FlagBit) {
	if len(b) == 0 {
		w.anomalies = append(w.anomalies, fmt.Sprintf("table %q has no usable rows", name))
		return
	}
	w.tables = append(w.tables, FlagTable{IOs: ios, Name: name, Source: w.source, Bits: b})
}
