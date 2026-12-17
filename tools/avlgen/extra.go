package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// extraPage is a wiki page outside the per-model parameter pages that the
// generator needs, together with the reason it is fetched.
type extraPage struct {
	// Title is the wiki page title, spaces included.
	Title string
	// LinkedFrom says which parameter rows link to the page.
	LinkedFrom string
	// Optional pages are skipped with a warning when they cannot be
	// downloaded; every other page aborts the fetch.
	Optional bool
}

// extraPages is the fixed list downloaded by fetch-extra. The first two were
// found offline by reading every row of the fetched parameter pages whose ID is
// 47, 123, 132 or 517-522, or whose name contains "Flags", and collecting the
// links that are not model pages; ALL-CAN300 is the adapter the library also
// decodes but that no row links to, so it may be absent from the wiki.
var extraPages = []extraPage{
	{
		Title:      "FMB120 CAN adapters",
		LinkedFrom: "the October 21 change log: \"updated CAN adapter state Flags tables ... new link ... FMB120_CAN_adapters\"; the device configuration pages now link here",
	},
	{
		Title:      "FMB140 CAN adapters",
		Optional:   true,
		LinkedFrom: "IDs 517-522 (Security/Control/Indicator/Agricultural/Utility/Cistern State Flags P4), the link text is \"Flags\" (section CAN_Adapter_State_Flags); linked on 46 model pages",
	},
	{
		Title:      "LV-CAN200",
		LinkedFrom: "ID 915 (SSF Batttery Charging), the link text is the adapter name; linked on 45 model pages",
	},
	{
		Title:      "ALL-CAN300",
		LinkedFrom: "not linked by any row; the sibling adapter of LV-CAN200 for the LVCAN/ALLCAN flag IOs 123, 124 and 132",
		Optional:   true,
	},
}

// extraDir is the default output directory of fetch-extra, below the rendered
// parameter pages so that parse (which reads only wiki-html/manifest.json)
// never sees it.
const extraDir = "wiki-html/extra"

// runFetchExtra implements the fetch-extra subcommand.
func runFetchExtra(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("fetch-extra", flag.ContinueOnError)
	out := fs.String("out", extraDir, "directory that receives the .html files and manifest.json")
	api := fs.String("api", defaultAPI, "MediaWiki api.php URL")
	delay := fs.Duration("delay", time.Second, "pause between requests")
	retries := fs.Int("retries", 4, "extra attempts for a failed request")
	titles := fs.String("titles", "", "comma-separated page titles to fetch instead of the built-in list")
	follow := fs.Bool("follow", false, "also fetch, in a second pass, the pages linked from the fetched ones whose title contains \"CAN adapter\" or \"Flags\" (one hop)")
	dry := fs.Bool("dry-run", false, "print the URLs that would be requested and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pages := extraPages
	if *titles != "" {
		pages = nil
		for t := range strings.SplitSeq(*titles, ",") {
			if t = strings.TrimSpace(t); t != "" {
				pages = append(pages, extraPage{Title: t, LinkedFrom: "-titles"})
			}
		}
	}
	if *dry {
		printExtraDryRun(stdout, *api, pages, *follow)
		return nil
	}
	c := newClient(*api, *delay, *retries)
	return fetchExtraPages(ctx, c, pages, *out, time.Now, *follow, stdout)
}

// printExtraDryRun lists the requests fetch-extra would make.
func printExtraDryRun(w io.Writer, api string, pages []extraPage, follow bool) {
	site := siteRoot(api)
	for _, e := range pages {
		opt := ""
		if e.Optional {
			opt = " (optional)"
		}
		say(w, "%s%s\n  %s\n  linked from: %s\n", e.Title, opt, viewURL(site, e.Title), e.LinkedFrom)
	}
	if follow {
		say(w, "then every page linked from those whose title contains one of %q (at most %d, optional): %s\n", followWords, maxFollow, site+"/view/<TITLE>")
	}
}

// followWords select, case-insensitively, the linked pages -follow fetches.
var followWords = []string{"can adapter", "state flags", "flags"}

// maxFollow caps the pages fetched in the second pass, to stay polite.
const maxFollow = 25

// fetchExtraPages downloads pages as rendered HTML (the same view source,
// politeness and retries as fetchAll) into out and merges them into
// out/manifest.json, replacing entries of the same file. With follow, the
// links found in the downloaded HTML whose title matches followWords are
// fetched in a second pass (optional pages, one hop). A failing optional page
// is reported and skipped; a failing required page stops the run before the
// manifest is touched.
func fetchExtraPages(ctx context.Context, c *client, pages []extraPage, out string, now func() time.Time, follow bool, log io.Writer) error {
	dl, err := newDownloader(c, modeView, func(format string, args ...any) { say(log, "note: "+format, args...) })
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", out, err)
	}
	m := manifest{Source: c.apiURL}
	if b, err := os.ReadFile(filepath.Join(out, manifestName)); err == nil { //nolint:gosec // the directory is a flag of this local developer tool
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("decoding existing manifest: %w", err)
		}
	}
	got, err := fetchPass(ctx, dl, pages, out, now, log)
	if err != nil {
		return err
	}
	if follow {
		titles, err := linkedTitles(out, got, pages)
		if err != nil {
			return err
		}
		if len(titles) > maxFollow {
			say(log, "note: %d linked pages match, fetching the first %d\n", len(titles), maxFollow)
			titles = titles[:maxFollow]
		}
		var second []extraPage
		for _, t := range titles {
			second = append(second, extraPage{Title: t, LinkedFrom: "link on a fetched page", Optional: true})
		}
		say(log, "following %d links\n", len(second))
		more, err := fetchPass(ctx, dl, second, out, now, log)
		if err != nil {
			return err
		}
		got = append(got, more...)
	}
	if len(got) == 0 {
		return fmt.Errorf("none of the %d extra pages could be fetched", len(pages))
	}
	for _, e := range got {
		m.Pages = replaceEntry(m.Pages, e)
	}
	return writeManifest(out, m)
}

// fetchPass downloads and saves pages, returning the entries of the ones that
// were fetched.
func fetchPass(ctx context.Context, dl *downloader, pages []extraPage, out string, now func() time.Time, log io.Writer) ([]manifestEntry, error) {
	var got []manifestEntry
	for i, e := range pages {
		p, err := dl.fetch(ctx, e.Title)
		if err != nil {
			if e.Optional && ctx.Err() == nil {
				say(log, "[%d/%d] %s: skipped (optional): %v\n", i+1, len(pages), e.Title, err)
				continue
			}
			return nil, err
		}
		entry, err := savePage(out, p, now)
		if err != nil {
			return nil, err
		}
		got = append(got, entry)
		say(log, "[%d/%d] %s (%s via %s, rev %d, %d bytes)\n", i+1, len(pages), p.Title, p.Format, p.Source, p.RevID, len(p.Content))
	}
	return got, nil
}

// linkedTitles reads the HTML of entries offline and returns the sorted titles
// of the pages they link to that match followWords, minus the pages already
// requested and the per-model parameter pages.
func linkedTitles(dir string, entries []manifestEntry, requested []extraPage) ([]string, error) {
	skip := map[string]bool{}
	for _, e := range requested {
		skip[e.Title] = true
	}
	for _, e := range entries {
		skip[e.Title] = true
	}
	found := map[string]bool{}
	for _, e := range entries {
		f, err := os.Open(filepath.Join(dir, e.File)) //nolint:gosec // the directory is a flag of this local developer tool
		if err != nil {
			return nil, fmt.Errorf("opening %s: %w", e.File, err)
		}
		doc, err := html.Parse(f)
		_ = f.Close()
		if err != nil {
			return nil, fmt.Errorf("parsing %s: %w", e.File, err)
		}
		for _, a := range findAll(doc, "a") {
			t := titleFromHref(attr(a, "href"))
			if t == "" || skip[t] || isParameterPage(t) || !matchesFollow(t) {
				continue
			}
			found[t] = true
		}
	}
	titles := make([]string, 0, len(found))
	for t := range found {
		titles = append(titles, t)
	}
	sort.Strings(titles)
	return titles, nil
}

// matchesFollow reports whether a title contains one of followWords.
func matchesFollow(title string) bool {
	l := strings.ToLower(title)
	for _, w := range followWords {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

// titleFromHref extracts the wiki page title from a /view/<Title> or
// index.php?title=<Title> link, without fragment. It returns "" for links to
// other namespaces (Category:, File:, Special:) and non-page links.
func titleFromHref(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	var t string
	if i := strings.Index(u.Path, "/view/"); i >= 0 {
		t = u.Path[i+len("/view/"):]
	} else if strings.HasSuffix(u.Path, "/index.php") {
		t = u.Query().Get("title")
	}
	t = strings.ReplaceAll(t, "_", " ")
	if t == "" || strings.Contains(t, ":") || strings.Contains(t, "/") {
		return ""
	}
	return t
}
