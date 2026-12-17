package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// defaultHistoryTitle is the page whose old revisions held the flag tables.
const defaultHistoryTitle = "FMB140 CAN adapters"

// historyDirName is the subdirectory of the extra directory that receives old
// revisions (with its own manifest, read by parse-flags).
const historyDirName = "history"

// revision is one entry of a page history.
type revision struct {
	ID        int64
	Timestamp string
	Size      int
}

// revisionsURL lists the revisions of title without their content (the
// content variants of prop=revisions are refused to this client).
func revisionsURL(site, title, rvcontinue string) string {
	q := url.Values{
		"action": {"query"}, "prop": {"revisions"}, "titles": {title},
		"rvprop": {"ids|timestamp|size"}, "rvlimit": {"max"},
		"format": {"json"}, "formatversion": {"2"},
	}
	if rvcontinue != "" {
		q.Set("rvcontinue", rvcontinue)
	}
	return site + "/api.php?" + q.Encode()
}

// historyPageURL is the HTML history page, the fallback when the API refuses.
func historyPageURL(site, title string) string {
	q := url.Values{"title": {underscored(title)}, "action": {"history"}, "limit": {"500"}}
	return site + "/index.php?" + q.Encode()
}

// oldRawURL is the wikitext of one revision.
func oldRawURL(site, title string, id int64) string {
	q := url.Values{"title": {underscored(title)}, "oldid": {fmt.Sprint(id)}, "action": {"raw"}}
	return site + "/index.php?" + q.Encode()
}

// oldViewURL is the rendered HTML of one revision.
func oldViewURL(site, title string, id int64) string {
	q := url.Values{"title": {underscored(title)}, "oldid": {fmt.Sprint(id)}}
	return site + "/index.php?" + q.Encode()
}

// listRevisions returns the history of title, oldest first, from the API and,
// when the API fails, from the scraped history page. The second result names
// the method that worked.
func listRevisions(ctx context.Context, c *client, title string, log io.Writer) ([]revision, string, error) {
	site := siteRoot(c.apiURL)
	revs, apiErr := apiRevisions(ctx, c, site, title)
	if apiErr == nil {
		return revs, "api", nil
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	say(log, "note: revision listing refused or failed (%v); scraping the history page\n", apiErr)
	body, err := c.get(ctx, historyPageURL(site, title))
	if err != nil {
		var d1, d2 *deniedError
		if errors.As(apiErr, &d1) && errors.As(err, &d2) {
			return nil, "", fmt.Errorf("the wiki refuses page history to this client: both the API revision listing and action=history answered HTTP 403 for %q; old revisions cannot be listed from here (use search or fetch-extra -titles instead, or pass known ids with -rev)", title)
		}
		return nil, "", fmt.Errorf("listing revisions of %q: api: %w; history page: %w", title, apiErr, err)
	}
	revs, err = scrapeHistory(string(body))
	if err != nil {
		return nil, "", fmt.Errorf("listing revisions of %q: %w", title, err)
	}
	return revs, "history page", nil
}

// apiRevisions lists the revisions through prop=revisions.
func apiRevisions(ctx context.Context, c *client, site, title string) ([]revision, error) {
	var revs []revision
	for next := ""; ; {
		var r struct {
			Error    *apiError `json:"error"`
			Continue struct {
				RVContinue string `json:"rvcontinue"`
			} `json:"continue"`
			Query struct {
				Pages []struct {
					Missing   bool `json:"missing"`
					Revisions []struct {
						RevID     int64  `json:"revid"`
						Timestamp string `json:"timestamp"`
						Size      int    `json:"size"`
					} `json:"revisions"`
				} `json:"pages"`
			} `json:"query"`
		}
		if err := c.getJSON(ctx, revisionsURL(site, title, next), &r); err != nil {
			return nil, err
		}
		if err := r.Error.asError(); err != nil {
			return nil, err
		}
		if len(r.Query.Pages) != 1 || r.Query.Pages[0].Missing {
			return nil, fmt.Errorf("page %q does not exist", title)
		}
		for _, v := range r.Query.Pages[0].Revisions {
			revs = append(revs, revision{ID: v.RevID, Timestamp: v.Timestamp, Size: v.Size})
		}
		if r.Continue.RVContinue == "" {
			break
		}
		next = r.Continue.RVContinue
	}
	sortRevisions(revs)
	return revs, nil
}

var (
	bytesRe  = regexp.MustCompile(`([\d,.\x{a0}]+)\s+bytes`)
	oldidRe  = regexp.MustCompile(`oldid=(\d+)`)
	hasClass = func(n *html.Node, class string) bool {
		for _, c := range strings.Fields(attr(n, "class")) {
			if c == class {
				return true
			}
		}
		return false
	}
)

// scrapeHistory reads the revisions out of the HTML history page: every <li>
// that carries a data-mw-revid attribute or a link to an oldid.
func scrapeHistory(page string) ([]revision, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, fmt.Errorf("parsing history page: %w", err)
	}
	seen := map[int64]bool{}
	var revs []revision
	for _, li := range findAll(doc, "li") {
		id, _ := strconv.ParseInt(attr(li, "data-mw-revid"), 10, 64)
		var stamp string
		for _, a := range findAll(li, "a") {
			if hasClass(a, "mw-changeslist-date") {
				stamp = cleanLine(textOf(a))
				if m := oldidRe.FindStringSubmatch(attr(a, "href")); id == 0 && m != nil {
					id, _ = strconv.ParseInt(m[1], 10, 64)
				}
			}
		}
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		size := 0
		if m := bytesRe.FindStringSubmatch(textOf(li)); m != nil {
			digits := strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, m[1])
			size, _ = strconv.Atoi(digits)
		}
		revs = append(revs, revision{ID: id, Timestamp: stamp, Size: size})
	}
	if len(revs) == 0 {
		return nil, errors.New("no revision found on the history page")
	}
	sortRevisions(revs)
	return revs, nil
}

// sortRevisions orders revisions oldest first (revision ids grow with time).
func sortRevisions(r []revision) {
	sort.Slice(r, func(i, j int) bool { return r[i].ID < r[j].ID })
}

// pickLargest returns the revision with the largest size; among equals the
// newest. After a rewrite that emptied the page, this is the last full
// version before the size drop.
func pickLargest(revs []revision) (revision, bool) {
	var best revision
	found := false
	for _, r := range revs {
		if !found || r.Size >= best.Size {
			best, found = r, true
		}
	}
	return best, found
}

// parseRevIDs parses a comma-separated list of revision ids.
func parseRevIDs(s string) ([]int64, error) {
	var ids []int64
	for f := range strings.SplitSeq(s, ",") {
		if f = strings.TrimSpace(f); f == "" {
			continue
		}
		n, err := strconv.ParseInt(f, 10, 64)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("-rev: %q is not a revision id", f)
		}
		ids = append(ids, n)
	}
	return ids, nil
}

// runHistoryCmd implements the history subcommand.
func runHistoryCmd(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	title := fs.String("title", defaultHistoryTitle, "page whose history to read")
	out := fs.String("out", extraDir, "extra directory; revisions are written to <out>/history")
	api := fs.String("api", defaultAPI, "MediaWiki api.php URL")
	delay := fs.Duration("delay", time.Second, "pause between requests")
	retries := fs.Int("retries", 4, "extra attempts for a failed request")
	pick := fs.String("pick", "", `choose revisions automatically: "largest" (the largest revision, the newest of equals)`)
	revFlag := fs.String("rev", "", "comma-separated revision ids to download")
	format := fs.String("format", "both", "what to download: wikitext (action=raw), html (oldid view) or both")
	dry := fs.Bool("dry-run", false, "print the URLs that would be requested and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pick != "" && *pick != "largest" {
		return fmt.Errorf(`unknown -pick %q: want "largest"`, *pick)
	}
	ids, err := parseRevIDs(*revFlag)
	if err != nil {
		return err
	}
	if *format != "both" && *format != formatWikitext && *format != formatHTML {
		return fmt.Errorf("unknown -format %q: want wikitext, html or both", *format)
	}
	site := siteRoot(*api)
	if *dry {
		sayln(stdout, "list revisions: "+revisionsURL(site, *title, ""))
		sayln(stdout, "  or, if refused: "+historyPageURL(site, *title))
		sayln(stdout, "then, for each chosen revision <ID>:")
		sayln(stdout, "  "+strings.Replace(oldRawURL(site, *title, 0), "oldid=0", "oldid=<ID>", 1))
		sayln(stdout, "  "+strings.Replace(oldViewURL(site, *title, 0), "oldid=0", "oldid=<ID>", 1))
		return nil
	}
	c := newClient(*api, *delay, *retries)
	revs, how, err := listRevisions(ctx, c, *title, stdout)
	if err != nil {
		if len(ids) == 0 || *pick != "" {
			return err
		}
		say(stdout, "note: %v\ndownloading the revisions given with -rev anyway\n", err)
	}
	say(stdout, "%d revisions of %q (via %s):\n", len(revs), *title, how)
	for _, r := range revs {
		say(stdout, "  %d  %s  %d bytes\n", r.ID, r.Timestamp, r.Size)
	}
	chosen := ids
	if *pick == "largest" {
		if best, ok := pickLargest(revs); ok {
			say(stdout, "largest: %d (%d bytes)\n", best.ID, best.Size)
			chosen = append(chosen, best.ID)
		}
	}
	if len(chosen) == 0 {
		return nil
	}
	return fetchRevisions(ctx, c, *title, chosen, *format, filepath.Join(*out, historyDirName), time.Now, stdout)
}

// fetchRevisions downloads the chosen revisions of title into dir and merges
// them into dir/manifest.json. The manifest title carries the revision id so
// that parse-flags can name the revision a table came from.
func fetchRevisions(ctx context.Context, c *client, title string, ids []int64, format, dir string, now func() time.Time, log io.Writer) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	m := manifest{Source: c.apiURL}
	if b, err := os.ReadFile(filepath.Join(dir, manifestName)); err == nil { //nolint:gosec // the directory is a flag of this local developer tool
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("decoding existing manifest: %w", err)
		}
	}
	site := siteRoot(c.apiURL)
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, f := range []string{formatWikitext, formatHTML} {
			if format != "both" && format != f {
				continue
			}
			u := oldRawURL(site, title, id)
			if f == formatHTML {
				u = oldViewURL(site, title, id)
			}
			body, err := c.get(ctx, u)
			if err == nil && len(body) == 0 {
				err = fmt.Errorf("GET %s: empty content", u)
			}
			if err != nil {
				return fmt.Errorf("revision %d as %s: %w", id, f, err)
			}
			src := sourceRaw
			if f == formatHTML {
				src = sourceView
			}
			p := page{Title: fmt.Sprintf("%s (rev %d)", title, id), RevID: id, Content: string(body), Format: f, Source: src}
			name := fmt.Sprintf("%s_%d.%s", underscored(title), id, f)
			entry, err := savePageAs(dir, name, p, now)
			if err != nil {
				return err
			}
			m.Pages = replaceEntry(m.Pages, entry)
			say(log, "saved %s (%d bytes)\n", filepath.Join(dir, name), len(body))
		}
	}
	return writeManifest(dir, m)
}
