package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// manifestName is the file listing everything a fetch wrote.
const manifestName = "manifest.json"

// manifestEntry describes one downloaded page.
type manifestEntry struct {
	Title  string `json:"title"`
	File   string `json:"file"`
	Format string `json:"format"`
	Source string `json:"source"`
	// Template and TemplateArgs are set when the raw wikitext is one template
	// call (the page then only makes sense once rendered).
	Template     string            `json:"template,omitempty"`
	TemplateArgs map[string]string `json:"template_args,omitempty"`
	RevisionID   int64             `json:"revision_id"`
	FetchedAt    time.Time         `json:"fetched_at"`
	SHA256       string            `json:"sha256"`
}

// manifest is the content of manifest.json.
type manifest struct {
	Source string          `json:"source"`
	Pages  []manifestEntry `json:"pages"`
}

// fileName returns the on-disk name of a page: spaces become underscores and
// the extension is the content format ("wikitext" or "html"). It rejects titles that would escape the
// output directory.
func fileName(title, format string) (string, error) {
	n := strings.ReplaceAll(title, " ", "_")
	if n == "" || n != filepath.Base(n) || strings.ContainsAny(n, `/\`) || n == "." || n == ".." {
		return "", fmt.Errorf("unsafe page title %q", title)
	}
	return n + "." + format, nil
}

// fetchAll lists the parameter pages, downloads each into out and writes the
// manifest. Progress goes to log. It stops at the first error, leaving no
// manifest behind, so a partial download is never mistaken for a complete one.
func fetchAll(ctx context.Context, c *client, out, mode string, now func() time.Time, log io.Writer) error {
	dl, err := newDownloader(c, mode, func(format string, args ...any) { say(log, "note: "+format, args...) })
	if err != nil {
		return err
	}
	titles, err := listPages(ctx, c)
	if err != nil {
		return err
	}
	if len(titles) == 0 {
		return fmt.Errorf("no page ending in %s found at %s", pageSuffix, c.apiURL)
	}
	if err := os.MkdirAll(out, 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", out, err)
	}
	if err := os.Remove(filepath.Join(out, manifestName)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("removing stale manifest: %w", err)
	}
	say(log, "found %d pages\n", len(titles))

	m := manifest{Source: c.apiURL}
	for i, t := range titles {
		p, err := dl.fetch(ctx, t)
		if err != nil {
			return err
		}
		entry, err := savePage(out, p, now)
		if err != nil {
			return err
		}
		m.Pages = append(m.Pages, entry)
		say(log, "[%d/%d] %s (%s via %s, rev %d, %d bytes)\n", i+1, len(titles), p.Title, p.Format, p.Source, p.RevID, len(p.Content))
	}
	return writeManifest(out, m)
}

// savePage writes the content of p into out and returns its manifest entry.
func savePage(out string, p page, now func() time.Time) (manifestEntry, error) {
	name, err := fileName(p.Title, p.Format)
	if err != nil {
		return manifestEntry{}, err
	}
	return savePageAs(out, name, p, now)
}

// savePageAs is savePage with an explicit file name.
func savePageAs(out, name string, p page, now func() time.Time) (manifestEntry, error) {
	if err := os.WriteFile(filepath.Join(out, name), []byte(p.Content), 0o600); err != nil {
		return manifestEntry{}, fmt.Errorf("writing %s: %w", name, err)
	}
	sum := sha256.Sum256([]byte(p.Content))
	entry := manifestEntry{
		Title:      p.Title,
		File:       name,
		Format:     p.Format,
		Source:     p.Source,
		RevisionID: p.RevID,
		FetchedAt:  now().UTC(),
		SHA256:     hex.EncodeToString(sum[:]),
	}
	if p.Format == formatWikitext {
		if call, ok := parseTemplateCall(p.Content); ok {
			entry.Template, entry.TemplateArgs = call.Name, call.Args
		}
	}
	return entry, nil
}

// writeManifest writes m as indented JSON to out/manifest.json.
func writeManifest(out string, m manifest) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding manifest: %w", err)
	}
	if err := os.WriteFile(filepath.Join(out, manifestName), append(b, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing manifest: %w", err)
	}
	return nil
}
