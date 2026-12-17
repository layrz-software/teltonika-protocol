package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// templateCall is a page whose whole wikitext is one template transclusion,
// such as {{Template:ATX Data Sending Parameters ID|model=ATM774}}. The wiki
// expands it per model, so the rendered page is the real input of a generator;
// the call itself gives the model to family map.
type templateCall struct {
	// Name is the template name without the "Template:" prefix.
	Name string
	// Args holds named arguments by name and positional ones by "1", "2", ...
	Args map[string]string
}

// parseTemplateCall reports whether wikitext is exactly one template call
// (surrounding whitespace allowed). A page that merely contains a template, or
// holds a table inline, is not a call.
func parseTemplateCall(wikitext string) (templateCall, bool) {
	s := strings.TrimSpace(wikitext)
	if !strings.HasPrefix(s, "{{") || !strings.HasSuffix(s, "}}") || len(s) < 5 || !closesAtEnd(s) {
		return templateCall{}, false
	}
	parts := splitTopLevel(s[2 : len(s)-2])
	name := strings.TrimSpace(parts[0])
	if i := strings.IndexByte(name, ':'); i >= 0 && strings.EqualFold(name[:i], "template") {
		name = strings.TrimSpace(name[i+1:])
	}
	if name == "" || strings.ContainsAny(name, "{}[]") {
		return templateCall{}, false
	}
	call := templateCall{Name: name, Args: map[string]string{}}
	for i, a := range parts[1:] {
		k, v, named := strings.Cut(a, "=")
		if named && !strings.ContainsAny(k, "{}[]") {
			call.Args[strings.TrimSpace(k)] = strings.TrimSpace(v)
			continue
		}
		call.Args[fmt.Sprint(i+1)] = strings.TrimSpace(a)
	}
	return call, true
}

// closesAtEnd reports whether the "{{" at the start of s is closed by the "}}"
// at its very end and not earlier, which would mean s holds more than one call.
func closesAtEnd(s string) bool {
	depth := 0
	for i := 0; i < len(s)-1; i++ {
		switch s[i : i+2] {
		case "{{":
			depth++
			i++
		case "}}":
			depth--
			i++
			if depth == 0 {
				return i == len(s)-1
			}
		}
	}
	return false
}

// splitTopLevel splits s on "|" outside nested {{...}} and [[...]].
func splitTopLevel(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "{{") || strings.HasPrefix(s[i:], "[["):
			depth++
			i++
		case strings.HasPrefix(s[i:], "}}") || strings.HasPrefix(s[i:], "]]"):
			depth--
			i++
		case s[i] == '|' && depth == 0:
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// templateEntry is one record of templates.json.
type templateEntry struct {
	Title        string            `json:"title"`
	File         string            `json:"file"`
	Template     string            `json:"template,omitempty"`
	TemplateArgs map[string]string `json:"template_args,omitempty"`
}

// runTemplates rebuilds the template information of every .wikitext file in
// in, without any network access, and writes it as JSON to outPath ("-" for
// stdout). Pages that are not a single template call are listed without a
// template, which marks them as inline.
func runTemplates(in, outPath string, stdout io.Writer) error {
	files, err := filepath.Glob(filepath.Join(in, "*.wikitext"))
	if err != nil {
		return fmt.Errorf("listing %s: %w", in, err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no .wikitext file in %s", in)
	}
	sort.Strings(files)
	entries := make([]templateEntry, 0, len(files))
	for _, f := range files {
		b, err := os.ReadFile(f) //nolint:gosec // paths come from a directory the user named
		if err != nil {
			return fmt.Errorf("reading %s: %w", f, err)
		}
		base := filepath.Base(f)
		e := templateEntry{Title: strings.ReplaceAll(strings.TrimSuffix(base, ".wikitext"), "_", " "), File: base}
		if call, ok := parseTemplateCall(string(b)); ok {
			e.Template, e.TemplateArgs = call.Name, call.Args
		}
		entries = append(entries, e)
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding templates: %w", err)
	}
	data = append(data, '\n')
	if outPath == "-" {
		_, err = stdout.Write(data)
		return err
	}
	if err := os.WriteFile(outPath, data, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", outPath, err)
	}
	return nil
}
