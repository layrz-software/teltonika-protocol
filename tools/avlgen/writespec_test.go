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

func TestEnumEntryJSON(t *testing.T) {
	b, err := json.Marshal([]EnumEntry{{0, "off"}, {1 << 63, "big"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `[[0,"off"],[9223372036854775808,"big"]]` {
		t.Fatalf("encoded as %s", b)
	}
	var back []EnumEntry
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, []EnumEntry{{0, "off"}, {1 << 63, "big"}}) {
		t.Fatalf("decoded %v, %v", back, err)
	}
	for _, bad := range []string{`[1]`, `["x","y"]`, `[1,2]`, `"x"`} {
		var e EnumEntry
		if err := json.Unmarshal([]byte(bad), &e); err == nil {
			t.Errorf("%s decoded without error", bad)
		}
	}
}

func TestWriteAndLoadSpec(t *testing.T) {
	pages, err := parseDir("testdata/pages")
	if err != nil {
		t.Fatal(err)
	}
	spec, _ := buildSpec(pages)
	dir := filepath.Join(t.TempDir(), "spec")
	if err := writeSpec(dir, spec); err != nil {
		t.Fatal(err)
	}
	got, err := loadSpec(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Models, spec.Models) || len(got.Rows) != len(spec.Rows) {
		t.Fatal("the spec changed in a write and load round trip")
	}
	for i := range spec.Rows {
		if rowKey(got.Rows[i]) != rowKey(spec.Rows[i]) {
			t.Fatalf("row %d changed in the round trip", i)
		}
	}
	// A second write must produce the same bytes, one row per line.
	first, _ := os.ReadFile(filepath.Join(dir, rowsFile)) //nolint:gosec // test path
	if err := writeSpec(dir, got); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(dir, rowsFile)) //nolint:gosec // test path
	if !bytes.Equal(first, second) {
		t.Fatal("rows.json is not stable")
	}
	if lines := strings.Count(string(first), "\n"); lines != len(spec.Rows)+2 {
		t.Fatalf("rows.json has %d lines for %d rows", lines, len(spec.Rows))
	}
}

func TestLoadSpecErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadSpec(dir); err == nil {
		t.Error("a directory without rows.json must fail")
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(rowsFile, "[")
	if _, err := loadSpec(dir); err == nil {
		t.Error("broken rows.json must fail")
	}
	write(rowsFile, "[]")
	if _, err := loadSpec(dir); err == nil {
		t.Error("a missing models.json must fail")
	}
	write(modelsFile, "{")
	if _, err := loadSpec(dir); err == nil {
		t.Error("broken models.json must fail")
	}
}

func TestWriteSpecBadDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeSpec(filepath.Join(file, "sub"), Spec{}); err == nil {
		t.Fatal("writing below a regular file must fail")
	}
}
