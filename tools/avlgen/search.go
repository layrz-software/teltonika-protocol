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
	"strings"
	"time"
)

// searchTerms are the full-text queries sent by the search subcommand.
var searchTerms = []string{
	"Security State Flags",
	"Control State Flags",
	"Indicator State Flags",
	"State Flags P4",
	"CAN Adapter State Flags",
	"SSF",
	"CSF",
}

// searchURL returns the list=search URL for one term and result offset.
func searchURL(apiURL, term string, offset int) string {
	q := url.Values{
		"action":        {"query"},
		"list":          {"search"},
		"srsearch":      {term},
		"srwhat":        {"text"},
		"srlimit":       {"50"},
		"format":        {"json"},
		"formatversion": {"2"},
	}
	if offset > 0 {
		q.Set("sroffset", fmt.Sprint(offset))
	}
	return apiURL + "?" + q.Encode()
}

// searchResponse is the part of an action=query&list=search reply we use.
type searchResponse struct {
	Error    *apiError `json:"error"`
	Continue struct {
		SROffset int `json:"sroffset"`
	} `json:"continue"`
	Query struct {
		Search []struct {
			Title   string `json:"title"`
			Size    int    `json:"size"`
			Snippet string `json:"snippet"`
		} `json:"search"`
	} `json:"query"`
}

// searchHit is one page found by one or more terms.
type searchHit struct {
	Title   string
	Size    int
	Snippet string
	Terms   []string
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// plainSnippet strips the markup MediaWiki puts into search snippets.
func plainSnippet(s string) string {
	return cleanLine(strings.NewReplacer("&quot;", `"`, "&amp;", "&", "&lt;", "<", "&gt;", ">", "&#039;", "'").Replace(tagRe.ReplaceAllString(s, "")))
}

// searchAll runs every term and returns the hits sorted by title. Pages that
// are model parameter pages are counted in skipped and left out: they are
// fetched by the main fetch. A refused search is reported as such.
func searchAll(ctx context.Context, c *client, terms []string) (hits []searchHit, skipped int, err error) {
	byTitle := map[string]*searchHit{}
	for _, term := range terms {
		for off := 0; ; {
			var r searchResponse
			if err := c.getJSON(ctx, searchURL(c.apiURL, term, off), &r); err != nil {
				var denied *deniedError
				if errors.As(err, &denied) {
					return nil, 0, fmt.Errorf("the wiki refuses list=search to this client (%w); try the history subcommand instead", err)
				}
				return nil, 0, fmt.Errorf("searching %q: %w", term, err)
			}
			if err := r.Error.asError(); err != nil {
				return nil, 0, fmt.Errorf("searching %q: %w", term, err)
			}
			for _, h := range r.Query.Search {
				if isParameterPage(h.Title) {
					skipped++
					continue
				}
				e := byTitle[h.Title]
				if e == nil {
					e = &searchHit{Title: h.Title, Size: h.Size, Snippet: plainSnippet(h.Snippet)}
					byTitle[h.Title] = e
				}
				if len(e.Terms) == 0 || e.Terms[len(e.Terms)-1] != term {
					e.Terms = append(e.Terms, term)
				}
			}
			if r.Continue.SROffset == 0 {
				break
			}
			off = r.Continue.SROffset
		}
	}
	for _, h := range byTitle {
		hits = append(hits, *h)
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Title < hits[j].Title })
	return hits, skipped, nil
}

// runSearchCmd implements the search subcommand.
func runSearchCmd(ctx context.Context, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	out := fs.String("out", extraDir, "directory that receives the pages fetched with -fetch")
	api := fs.String("api", defaultAPI, "MediaWiki api.php URL")
	delay := fs.Duration("delay", time.Second, "pause between requests")
	retries := fs.Int("retries", 4, "extra attempts for a failed request")
	fetch := fs.Bool("fetch", false, "download the /view HTML of every hit into -out and add it to its manifest")
	dry := fs.Bool("dry-run", false, "print the URLs that would be requested and exit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dry {
		for _, t := range searchTerms {
			sayln(stdout, searchURL(*api, t, 0))
		}
		if *fetch {
			sayln(stdout, "then, for every hit: "+siteRoot(*api)+"/view/<TITLE>")
		}
		return nil
	}
	c := newClient(*api, *delay, *retries)
	hits, skipped, err := searchAll(ctx, c, searchTerms)
	if err != nil {
		return err
	}
	say(stdout, "%d pages found (%d hits on parameter pages ignored)\n", len(hits), skipped)
	for _, h := range hits {
		say(stdout, "%s  (%d bytes; %s)\n    %s\n", h.Title, h.Size, strings.Join(h.Terms, ", "), h.Snippet)
	}
	if !*fetch || len(hits) == 0 {
		return nil
	}
	return fetchHits(ctx, c, hits, *out, time.Now, stdout)
}

// fetchHits downloads the rendered HTML of every hit into out and merges the
// entries into out/manifest.json, replacing entries of the same title.
func fetchHits(ctx context.Context, c *client, hits []searchHit, out string, now func() time.Time, log io.Writer) error {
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
	for i, h := range hits {
		p, err := dl.fetch(ctx, h.Title)
		if err != nil {
			return err
		}
		entry, err := savePage(out, p, now)
		if err != nil {
			return err
		}
		m.Pages = replaceEntry(m.Pages, entry)
		say(log, "[%d/%d] %s (%s via %s, %d bytes)\n", i+1, len(hits), p.Title, p.Format, p.Source, len(p.Content))
	}
	return writeManifest(out, m)
}

// replaceEntry adds e to entries, dropping an older entry with the same file.
func replaceEntry(entries []manifestEntry, e manifestEntry) []manifestEntry {
	out := entries[:0:0]
	for _, o := range entries {
		if o.File != e.File {
			out = append(out, o)
		}
	}
	out = append(out, e)
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}
