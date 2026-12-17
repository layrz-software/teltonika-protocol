package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// searchWiki is a canned wiki for the search and history subcommands.
type searchWiki struct {
	mu         sync.Mutex
	reqs       []string
	denySearch bool
	denyRevs   bool
	denyHist   bool
}

func (f *searchWiki) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	f.reqs = append(f.reqs, r.URL.Path+"?"+r.URL.RawQuery)
	switch {
	case q.Get("list") == "search":
		if f.denySearch {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if q.Get("srsearch") == "SSF" && q.Get("sroffset") == "" {
			say(w, "%s", `{"continue":{"sroffset":50},"query":{"search":[{"title":"LV-CAN200","size":900,"snippet":"<span class=\"searchmatch\">SSF</span> &quot;flags&quot;"}]}}`)
			return
		}
		say(w, "%s", `{"query":{"search":[{"title":"LV-CAN200","size":900,"snippet":"x"},{"title":"FMB920 Teltonika Data Sending Parameters ID","size":5,"snippet":""},{"title":"Old Flags","size":10,"snippet":"y"}]}}`)
	case q.Get("prop") == "revisions":
		if f.denyRevs {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if q.Get("rvcontinue") == "" {
			say(w, "%s", `{"continue":{"rvcontinue":"x"},"query":{"pages":[{"title":"T","revisions":[{"revid":300,"timestamp":"2026-03-01T00:00:00Z","size":40},{"revid":200,"timestamp":"2026-02-01T00:00:00Z","size":5000}]}]}}`)
			return
		}
		say(w, "%s", `{"query":{"pages":[{"title":"T","revisions":[{"revid":100,"timestamp":"2026-01-01T00:00:00Z","size":3000}]}]}}`)
	case q.Get("action") == "history":
		if f.denyHist {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		say(w, "%s", `<html><body><ul id="pagehistory">
<li data-mw-revid="300"><a class="mw-changeslist-date" href="/index.php?title=T&amp;oldid=300">1 March 2026</a> <span class="history-size">40 bytes</span></li>
<li data-mw-revid="200"><a class="mw-changeslist-date" href="/index.php?title=T&amp;oldid=200">1 February 2026</a> <span class="history-size">5,000 bytes</span></li>
<li><a class="mw-changeslist-date" href="/index.php?title=T&amp;oldid=100">1 January 2026</a> 3,000 bytes</li>
</ul></body></html>`)
	case q.Get("action") == "raw" && q.Get("oldid") != "":
		say(w, "== wikitext of %s ==", q.Get("oldid"))
	case q.Get("oldid") != "":
		say(w, "<html><body><h2>html of %s</h2></body></html>", q.Get("oldid"))
	case strings.HasPrefix(r.URL.Path, "/view/"):
		say(w, "<html><body>%s</body></html>", r.URL.Path)
	default:
		http.NotFound(w, r)
	}
}

func newSearchServer(t *testing.T, f *searchWiki) string {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return srv.URL + "/api.php"
}

func TestSearchAndFetch(t *testing.T) {
	f := &searchWiki{}
	api := newSearchServer(t, f)
	out := filepath.Join(t.TempDir(), "extra")
	// A manifest from fetch-extra must be kept and merged.
	if err := os.MkdirAll(out, 0o750); err != nil {
		t.Fatal(err)
	}
	pre := `{"source":"s","pages":[{"title":"LV-CAN200","file":"LV-CAN200.html","format":"html","source":"view"},{"title":"Z","file":"Z.html","format":"html","source":"view"}]}`
	if err := os.WriteFile(filepath.Join(out, manifestName), []byte(pre), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	args := []string{"search", "-api", api, "-out", out, "-delay", "0s", "-retries", "0", "-fetch"}
	if err := run(context.Background(), args, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	got := buf.String()
	for _, want := range []string{"2 pages found", "LV-CAN200  (900 bytes; Security State Flags,", "Old Flags", "[1/2] LV-CAN200"} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "FMB920") {
		t.Errorf("parameter page listed:\n%s", got)
	}
	b, _ := os.ReadFile(filepath.Join(out, manifestName)) //nolint:gosec // test path
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range m.Pages {
		files = append(files, e.File)
	}
	if want := []string{"LV-CAN200.html", "Old_Flags.html", "Z.html"}; !reflect.DeepEqual(files, want) {
		t.Errorf("manifest files = %v, want %v", files, want)
	}
	if !strings.Contains(strings.Join(f.reqs, "\n"), "srsearch=Security+State+Flags") {
		t.Errorf("requests: %v", f.reqs)
	}
}

func TestPlainSnippet(t *testing.T) {
	if got := plainSnippet(`<span class="searchmatch">SSF</span> &quot;flags&quot;`); got != `SSF "flags"` {
		t.Errorf("snippet = %q", got)
	}
}

func TestSearchDeniedAndDryRun(t *testing.T) {
	api := newSearchServer(t, &searchWiki{denySearch: true})
	err := run(context.Background(), []string{"search", "-api", api, "-delay", "0s", "-retries", "0"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "refuses list=search") || !strings.Contains(err.Error(), "HTTP 403") {
		t.Errorf("err = %v", err)
	}
	var buf bytes.Buffer
	if err := run(context.Background(), []string{"search", "-dry-run", "-fetch"}, &buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"srwhat=text", "srlimit=50", "srsearch=CAN+Adapter+State+Flags", "srsearch=CSF", "/view/<TITLE>"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("dry run lacks %q:\n%s", want, buf.String())
		}
	}
}

func TestHistoryPickLargest(t *testing.T) {
	f := &searchWiki{}
	api := newSearchServer(t, f)
	out := t.TempDir()
	var buf bytes.Buffer
	args := []string{"history", "-api", api, "-out", out, "-delay", "0s", "-retries", "0", "-pick", "largest", "-rev", "300"}
	if err := run(context.Background(), args, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	for _, want := range []string{"3 revisions", "via api", "largest: 200 (5000 bytes)"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, buf.String())
		}
	}
	h := filepath.Join(out, historyDirName)
	for _, name := range []string{"FMB140_CAN_adapters_200.wikitext", "FMB140_CAN_adapters_200.html", "FMB140_CAN_adapters_300.wikitext", manifestName} {
		if _, err := os.Stat(filepath.Join(h, name)); err != nil {
			t.Error(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(h, "FMB140_CAN_adapters_200.wikitext")) //nolint:gosec // test path
	if string(b) != "== wikitext of 200 ==" {
		t.Errorf("content = %q", b)
	}
	if !strings.Contains(strings.Join(f.reqs, "\n"), "rvprop=ids%7Ctimestamp%7Csize") {
		t.Errorf("requests: %v", f.reqs)
	}
}

func TestHistoryFallsBackToHistoryPage(t *testing.T) {
	api := newSearchServer(t, &searchWiki{denyRevs: true})
	out := t.TempDir()
	var buf bytes.Buffer
	args := []string{"history", "-api", api, "-out", out, "-delay", "0s", "-retries", "0", "-pick", "largest", "-format", "wikitext"}
	if err := run(context.Background(), args, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	if !strings.Contains(buf.String(), "via history page") || !strings.Contains(buf.String(), "largest: 200") {
		t.Errorf("output:\n%s", buf.String())
	}
	if _, err := os.Stat(filepath.Join(out, historyDirName, "FMB140_CAN_adapters_200.wikitext")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(out, historyDirName, "FMB140_CAN_adapters_200.html")); err == nil {
		t.Error("html written with -format wikitext")
	}
}

func TestHistoryListOnlyAndErrors(t *testing.T) {
	api := newSearchServer(t, &searchWiki{})
	out := t.TempDir()
	if err := run(context.Background(), []string{"history", "-api", api, "-out", out, "-delay", "0s", "-retries", "0"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, historyDirName)); err == nil {
		t.Error("list-only run downloaded something")
	}
	for _, bad := range [][]string{{"-pick", "smallest"}, {"-rev", "x"}, {"-format", "pdf"}} {
		if err := run(context.Background(), append([]string{"history"}, bad...), &bytes.Buffer{}); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
	var buf bytes.Buffer
	if err := run(context.Background(), []string{"history", "-dry-run"}, &buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"rvprop=ids%7Ctimestamp%7Csize", "rvlimit=max", "action=history", "limit=500", "oldid=<ID>&title=FMB140_CAN_adapters", "action=raw"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("dry run lacks %q:\n%s", want, buf.String())
		}
	}
}

func TestScrapeHistoryNoRevisions(t *testing.T) {
	if _, err := scrapeHistory("<html><body>nothing</body></html>"); err == nil {
		t.Error("empty history page accepted")
	}
	revs, err := scrapeHistory(`<ul><li data-mw-revid="7"><a class="mw-changeslist-date">x</a> 1,234 bytes</li></ul>`)
	if err != nil || len(revs) != 1 || revs[0].Size != 1234 || revs[0].ID != 7 {
		t.Errorf("revs = %+v, err %v", revs, err)
	}
}

func TestWikitextToHTMLNestedTableDropped(t *testing.T) {
	out := wikitextToHTML("{|\n! A\n|-\n| x\n{|\n| inner\n|}\n|}\n")
	if strings.Contains(out, "inner") || strings.Count(out, "<table>") != 1 {
		t.Errorf("html = %s", out)
	}
}
