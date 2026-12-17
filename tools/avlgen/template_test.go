package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseTemplateCall(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantName string
		wantArgs map[string]string
		wantOK   bool
	}{
		{"atx", "{{Template:ATX Data Sending Parameters ID|model=ATM774}}", "ATX Data Sending Parameters ID", map[string]string{"model": "ATM774"}, true},
		{"fm36", "{{Template:FM36_AVL_ID|model=FM3612|x=1}}\n", "FM36_AVL_ID", map[string]string{"model": "FM3612", "x": "1"}, true},
		{"no prefix and spaces", "  {{ Teltonika Data Sending Parameters ID | model = FMB120 }}  ", "Teltonika Data Sending Parameters ID", map[string]string{"model": "FMB120"}, true},
		{"commas in name", "{{Template:FMB010,FMB020,FMP100,FMT100 Teltonika Data Sending Parameters ID|model=FMB010}}", "FMB010,FMB020,FMP100,FMT100 Teltonika Data Sending Parameters ID", map[string]string{"model": "FMB010"}, true},
		{"positional and lowercase prefix", "{{template:T|a|b}}", "T", map[string]string{"1": "a", "2": "b"}, true},
		{"no args", "{{Template:Foo}}", "Foo", map[string]string{}, true},
		{"nested call in an argument", "{{T|model={{PAGENAME}}|k=[[a|b]]}}", "T", map[string]string{"model": "{{PAGENAME}}", "k": "[[a|b]]"}, true},
		{"inline table", "{| class=\"wikitable\"\n|-\n| 16 || Total Odometer || 4\n|}", "", nil, false},
		{"inline page that uses a template", "== H ==\n{{Note|x}}\n{| class=\"wikitable\"\n|}", "", nil, false},
		{"two calls", "{{A|x=1}}{{B|y=2}}", "", nil, false},
		{"call plus text", "{{A|x=1}} more", "", nil, false},
		{"empty", "", "", nil, false},
		{"empty name", "{{|x=1}}", "", nil, false},
		{"unbalanced", "{{A|x=1}", "", nil, false},
		{"too short", "{{}}", "", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseTemplateCall(tt.in)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (%+v)", ok, tt.wantOK, got)
			}
			if !ok {
				return
			}
			if got.Name != tt.wantName || !reflect.DeepEqual(got.Args, tt.wantArgs) {
				t.Errorf("got %q %v, want %q %v", got.Name, got.Args, tt.wantName, tt.wantArgs)
			}
		})
	}
}

func TestRunTemplates(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"ATM774_Teltonika_Data_Sending_Parameters_ID.wikitext": "{{Template:ATX Data Sending Parameters ID|model=ATM774}}",
		"FM6300_Teltonika_Data_Sending_Parameters_ID.wikitext": "{| class=\"wikitable\"\n|-\n| 1 || DIN1\n|}",
		"manifest.json": "{}",
		"other.html":    "<html></html>",
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := run(t.Context(), []string{"templates", "-in", dir, "-out", "-"}, &out); err != nil {
		t.Fatal(err)
	}
	var got []templateEntry
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d entries: %s", len(got), out.String())
	}
	if got[0].Title != "ATM774 Teltonika Data Sending Parameters ID" || got[0].Template != "ATX Data Sending Parameters ID" || got[0].TemplateArgs["model"] != "ATM774" {
		t.Errorf("template page: %+v", got[0])
	}
	if got[1].Title != "FM6300 Teltonika Data Sending Parameters ID" || got[1].Template != "" || got[1].TemplateArgs != nil {
		t.Errorf("inline page must have no template: %+v", got[1])
	}
	if strings.Contains(out.String(), "other.html") {
		t.Error("only .wikitext files are read")
	}

	// Default output goes to <in>/templates.json.
	if err := run(t.Context(), []string{"templates", "-in", dir}, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "templates.json")); err != nil {
		t.Error(err)
	}
}

func TestRunTemplatesErrors(t *testing.T) {
	if err := run(t.Context(), []string{"templates", "-in", t.TempDir(), "-out", "-"}, &bytes.Buffer{}); err == nil {
		t.Error("want an error when there is no .wikitext file")
	}
	if err := run(t.Context(), []string{"templates", "-bogus"}, &bytes.Buffer{}); err == nil {
		t.Error("want a flag error")
	}
}
