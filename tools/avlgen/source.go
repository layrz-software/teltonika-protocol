package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Content formats written to disk and recorded in the manifest.
const (
	formatWikitext = "wikitext"
	formatHTML     = "html"
)

// Source kinds, recorded in the manifest.
const (
	sourceRaw  = "index-raw"
	sourceView = "view"
)

// page is one downloaded wiki page.
type page struct {
	Title   string // as listed by the wiki, spaces included
	RevID   int64  // 0 when unknown
	Content string
	Format  string // formatWikitext or formatHTML
	Source  string // one of the source* kinds
}

// source is one way of downloading a page. The wiki refuses the API's
// revisions and parse actions to this client, so only two sources remain.
type source struct {
	kind   string
	format string
	// url builds the request URL for title below the wiki root site.
	url func(site, title string) string
}

// siteRoot derives the wiki root from the api.php URL.
func siteRoot(apiURL string) string { return strings.TrimSuffix(apiURL, "/api.php") }

// underscored is the URL spelling of a title.
func underscored(title string) string { return strings.ReplaceAll(title, " ", "_") }

// rawURL is the wikitext of the latest revision.
func rawURL(site, title string) string {
	q := url.Values{"title": {underscored(title)}, "action": {"raw"}}
	return site + "/index.php?" + q.Encode()
}

// viewURL is the rendered HTML page.
func viewURL(site, title string) string {
	return site + "/view/" + url.PathEscape(underscored(title))
}

// infoURL asks the API for the latest revision id (prop=info, lastrevid).
func infoURL(site, title string) string {
	q := url.Values{
		"action": {"query"}, "prop": {"info"}, "titles": {title},
		"format": {"json"}, "formatversion": {"2"},
	}
	return site + "/api.php?" + q.Encode()
}

// Values of the -source flag.
const (
	modeAuto = "auto"
	modeRaw  = "raw"
	modeView = "view"
)

// sources lists the download methods allowed by mode, in the order they are
// tried first: auto tries raw wikitext, then the rendered page; raw and view
// use only that one.
func sources(mode string) ([]source, error) {
	raw := source{kind: sourceRaw, format: formatWikitext, url: rawURL}
	view := source{kind: sourceView, format: formatHTML, url: viewURL}
	switch mode {
	case modeAuto:
		return []source{raw, view}, nil
	case modeRaw:
		return []source{raw}, nil
	case modeView:
		return []source{view}, nil
	}
	return nil, fmt.Errorf("unknown -source %q: want auto, raw or view", mode)
}

// downloader fetches pages through the first source that works and remembers
// it, so later pages cost one request.
type downloader struct {
	c          *client
	srcs       []source
	preferred  int
	infoDenied bool
	// warn receives non-fatal notices (such as an unknown revision id).
	warn func(format string, args ...any)
}

// newDownloader returns a downloader over the sources allowed by mode.
func newDownloader(c *client, mode string, warn func(string, ...any)) (*downloader, error) {
	srcs, err := sources(mode)
	if err != nil {
		return nil, err
	}
	return &downloader{c: c, srcs: srcs, warn: warn}, nil
}

// fetch downloads title, trying the preferred source first and then the others
// in order. A failing source never aborts the page; when all fail, the error
// names every URL that was tried.
func (d *downloader) fetch(ctx context.Context, title string) (page, error) {
	site := siteRoot(d.c.apiURL)
	var errs []error
	for i := range d.srcs {
		idx := (d.preferred + i) % len(d.srcs)
		s := d.srcs[idx]
		body, err := d.c.get(ctx, s.url(site, title))
		if err == nil && len(body) == 0 {
			err = fmt.Errorf("GET %s: empty content", s.url(site, title))
		}
		if err != nil {
			if ctx.Err() != nil {
				return page{}, ctx.Err()
			}
			errs = append(errs, fmt.Errorf("%s: %w", s.kind, err))
			continue
		}
		if idx != d.preferred {
			d.warn("source %s works, using it from now on\n", s.kind)
		}
		d.preferred = idx
		return page{
			Title:   title,
			RevID:   d.lastRevision(ctx, site, title),
			Content: string(body),
			Format:  s.format,
			Source:  s.kind,
		}, nil
	}
	return page{}, fmt.Errorf("fetching %q: every source failed:\n%w", title, errors.Join(errs...))
}

// lastRevision asks prop=info for the latest revision id. It returns 0 (and
// warns once, then stops asking) when the API refuses or has no answer; the
// SHA-256 in the manifest is what identifies the content anyway.
func (d *downloader) lastRevision(ctx context.Context, site, title string) int64 {
	if d.infoDenied {
		return 0
	}
	var r struct {
		Query struct {
			Pages []struct {
				LastRevID int64 `json:"lastrevid"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := d.c.getJSON(ctx, infoURL(site, title), &r); err != nil || len(r.Query.Pages) != 1 || r.Query.Pages[0].LastRevID == 0 {
		d.infoDenied = true
		d.warn("revision ids are unavailable (prop=info refused or empty); recording revision_id 0\n")
		return 0
	}
	return r.Query.Pages[0].LastRevID
}
