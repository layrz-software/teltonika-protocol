package main

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// pageSuffix ends the title of every parameter page.
const pageSuffix = "_Teltonika_Data_Sending_Parameters_ID"

// apiError is the error object MediaWiki returns with HTTP 200.
type apiError struct {
	Code string `json:"code"`
	Info string `json:"info"`
}

func (e *apiError) asError() error {
	if e == nil {
		return nil
	}
	return fmt.Errorf("wiki API error %s: %s", e.Code, e.Info)
}

// listResponse is the part of an action=query&list=allpages reply we use.
type listResponse struct {
	Error    *apiError `json:"error"`
	Continue struct {
		APContinue string `json:"apcontinue"`
	} `json:"continue"`
	Query struct {
		AllPages []struct {
			Title string `json:"title"`
		} `json:"allpages"`
	} `json:"query"`
}

// listURL returns the allpages URL for one listing step. The titles we want
// end with a fixed suffix and start with a model name, so the API cannot filter
// them by prefix: the whole main namespace is listed (a few dozen small
// requests) and filtered locally with isParameterPage.
func listURL(apiURL, apcontinue string) string {
	q := url.Values{
		"action":        {"query"},
		"list":          {"allpages"},
		"apnamespace":   {"0"},
		"aplimit":       {"500"},
		"format":        {"json"},
		"formatversion": {"2"},
	}
	if apcontinue != "" {
		q.Set("apcontinue", apcontinue)
	}
	return apiURL + "?" + q.Encode()
}

// isParameterPage reports whether title names a model parameter page, such as
// "FMB920 Teltonika Data Sending Parameters ID" (the wiki returns spaces where
// URLs use underscores).
func isParameterPage(title string) bool {
	t := strings.ReplaceAll(title, " ", "_")
	return strings.HasSuffix(t, pageSuffix) && len(t) > len(pageSuffix)
}

// listPages returns the sorted titles of every parameter page.
func listPages(ctx context.Context, c *client) ([]string, error) {
	var titles []string
	for next := ""; ; {
		var r listResponse
		if err := c.getJSON(ctx, listURL(c.apiURL, next), &r); err != nil {
			return nil, fmt.Errorf("listing pages: %w", err)
		}
		if err := r.Error.asError(); err != nil {
			return nil, fmt.Errorf("listing pages: %w", err)
		}
		for _, p := range r.Query.AllPages {
			if isParameterPage(p.Title) {
				titles = append(titles, p.Title)
			}
		}
		if r.Continue.APContinue == "" {
			break
		}
		next = r.Continue.APContinue
	}
	sort.Strings(titles)
	return titles, nil
}
