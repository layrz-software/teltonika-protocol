package main

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func mustParse(t *testing.T, src string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestTextOf(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"br breaks lines", `<p>0 – Off <br/>1 – On</p>`, "0 – Off\n1 – On"},
		{"whitespace collapsed", "<p>a \u00a0 b\n\tc</p>", "a b c"},
		{"block elements break", `<div>one</div><div>two</div>`, "one\ntwo"},
		{"links keep text", `<p>x <a href="/y">link</a> z</p>`, "x link z"},
		{"scripts ignored", `<p>a<script>var x=1</script>b</p>`, "ab"},
		{"nested table row is one line", `<table><tr><td>0 –</td><td>2G</td></tr><tr><td>1 – 3G</td></tr></table>`, "0 – 2G\n1 – 3G"},
		{"empty", `<p>  </p>`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := findAll(mustParse(t, "<body>"+tt.src+"</body>"), "body")[0]
			if got := textOf(body); got != tt.want {
				t.Fatalf("textOf = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAttr(t *testing.T) {
	a := findAll(mustParse(t, `<a href="/x" title="T">x</a>`), "a")[0]
	if attr(a, "title") != "T" || attr(a, "missing") != "" {
		t.Fatal("attr returned the wrong value")
	}
}

func TestDirectRowsSkipsNestedTables(t *testing.T) {
	doc := mustParse(t, `<table><tbody><tr><td><table><tr><td>inner</td></tr></table></td></tr><tr><td>b</td></tr></tbody><tfoot><tr><td>c</td></tr></tfoot></table>`)
	outer := findAll(doc, "table")[0]
	rows := directRows(outer)
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if got := len(rowCells(rows[0])); got != 1 {
		t.Fatalf("first row has %d cells, want 1", got)
	}
}
