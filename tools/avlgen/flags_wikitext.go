package main

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	wikiLinkRe   = regexp.MustCompile(`\[\[(?:[^\]|]*\|)?([^\]]*)\]\]`)
	extLinkRe    = regexp.MustCompile(`\[(?:https?://|/)\S+\s+([^\]]*)\]`)
	quoteRe      = regexp.MustCompile(`'{2,5}`)
	brRe         = regexp.MustCompile(`(?i)<br\s*/?>`)
	templateRe   = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	commentRe    = regexp.MustCompile(`(?s)<!--.*?-->`)
	wikiHeadRe   = regexp.MustCompile(`^(={1,6})\s*(.*?)\s*={1,6}\s*$`)
	cellAttrsRe  = regexp.MustCompile(`^\s*(?:[\w-]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s"']+)\s*)+$`)
	cellSplitRe  = regexp.MustCompile(`\s*\|\|\s*`)
	headSplitRe  = regexp.MustCompile(`\s*(?:!!|\|\|)\s*`)
	wikiListItem = regexp.MustCompile(`^[*#:;]+\s*(.*)$`)
)

// attrSafe removes what could end a tag early from cell attributes.
var attrSafe = strings.NewReplacer("<", "", ">", "")

// wikiInline turns inline wikitext into plain text: links keep their label,
// quotes, templates and tags go, <br> becomes a space.
func wikiInline(s string) string {
	s = commentRe.ReplaceAllString(s, "")
	s = brRe.ReplaceAllString(s, " ")
	for templateRe.MatchString(s) {
		s = templateRe.ReplaceAllString(s, "")
	}
	s = wikiLinkRe.ReplaceAllString(s, "$1")
	s = extLinkRe.ReplaceAllString(s, "$1")
	s = quoteRe.ReplaceAllString(s, "")
	s = tagRe.ReplaceAllString(s, "")
	return cleanLine(html.UnescapeString(s))
}

// wikiCell is one cell of a wikitext table.
type wikiCell struct {
	header bool
	attrs  string
	text   string
}

// splitCellAttrs separates "rowspan=2 | text" into attributes and text.
func splitCellAttrs(s string) (attrs, text string) {
	if i := strings.Index(s, "|"); i >= 0 && cellAttrsRe.MatchString(s[:i]) {
		return strings.TrimSpace(s[:i]), s[i+1:]
	}
	return "", s
}

// wikitextToHTML converts the headings, tables ({| ... |} with ! headers and
// |- rows), lists and paragraphs of wikitext to HTML, so that the one walker
// of parseFlagsPage reads both formats. Nested tables are dropped.
func wikitextToHTML(src string) string {
	var b strings.Builder
	b.WriteString("<html><body>\n")
	var (
		depth   int
		caption string
		rows    [][]wikiCell
		inList  bool
	)
	closeList := func() {
		if inList {
			b.WriteString("</ul>\n")
			inList = false
		}
	}
	addCells := func(line string, header bool) {
		parts := cellSplitRe.Split(line, -1)
		if header {
			parts = headSplitRe.Split(line, -1)
		}
		if len(rows) == 0 {
			rows = append(rows, nil)
		}
		for _, p := range parts {
			attrs, text := splitCellAttrs(wikiLinkRe.ReplaceAllString(p, "$1"))
			rows[len(rows)-1] = append(rows[len(rows)-1], wikiCell{header: header, attrs: attrs, text: text})
		}
	}
	emitTable := func() {
		b.WriteString("<table>\n")
		if caption != "" {
			b.WriteString("<caption>" + html.EscapeString(wikiInline(caption)) + "</caption>\n")
		}
		for _, r := range rows {
			if len(r) == 0 {
				continue
			}
			b.WriteString("<tr>")
			for _, c := range r {
				tag := "td"
				if c.header {
					tag = "th"
				}
				b.WriteString("<" + tag + " " + attrSafe.Replace(c.attrs) + ">")
				b.WriteString(html.EscapeString(wikiInline(c.text)) + "</" + tag + ">")
			}
			b.WriteString("</tr>\n")
		}
		b.WriteString("</table>\n")
		caption, rows = "", nil
	}
	for _, raw := range strings.Split(strings.ReplaceAll(src, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "{|"):
			depth++
			if depth == 1 {
				closeList()
			}
		case depth > 1:
			if strings.HasPrefix(line, "|}") {
				depth--
			}
		case depth == 1 && strings.HasPrefix(line, "|}"):
			depth = 0
			emitTable()
		case depth == 1 && strings.HasPrefix(line, "|+"):
			_, caption = splitCellAttrs(line[2:])
		case depth == 1 && strings.HasPrefix(line, "|-"):
			if len(rows) == 0 || len(rows[len(rows)-1]) > 0 {
				rows = append(rows, nil)
			}
		case depth == 1 && strings.HasPrefix(line, "!"):
			addCells(line[1:], true)
		case depth == 1 && strings.HasPrefix(line, "|"):
			addCells(line[1:], false)
		case depth == 1:
			// A continuation line belongs to the last cell.
			if n := len(rows); n > 0 && len(rows[n-1]) > 0 && line != "" {
				c := &rows[n-1][len(rows[n-1])-1]
				c.text += " " + line
			}
		default:
			wikitextBlock(&b, line, &inList, closeList)
		}
	}
	closeList()
	b.WriteString("</body></html>\n")
	return b.String()
}

// wikitextBlock writes one line outside a table: heading, list item or paragraph.
func wikitextBlock(b *strings.Builder, line string, inList *bool, closeList func()) {
	if m := wikiHeadRe.FindStringSubmatch(line); m != nil {
		closeList()
		n := len(m[1])
		tag := "h" + strconv.Itoa(n)
		b.WriteString("<" + tag + ">" + html.EscapeString(wikiInline(m[2])) + "</" + tag + ">\n")
		return
	}
	if m := wikiListItem.FindStringSubmatch(line); m != nil {
		if !*inList {
			b.WriteString("<ul>\n")
			*inList = true
		}
		b.WriteString("<li>" + html.EscapeString(wikiInline(m[1])) + "</li>\n")
		return
	}
	closeList()
	if t := wikiInline(line); t != "" {
		b.WriteString("<p>" + html.EscapeString(t) + "</p>\n")
	}
}
