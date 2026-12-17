package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunParseCmd(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "spec")
	an := filepath.Join(dir, "anomalies.txt")
	var out bytes.Buffer
	if err := runParseCmd([]string{"-in", "testdata/pages", "-out", spec, "-anomalies", an}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"pages: 3, parameter tables: 3, rows read: 9", "models: 3", "models named in HW Support without a page: 3", "anomaly kinds (2):"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("summary lacks %q:\n%s", want, out.String())
		}
	}
	for _, f := range []string{rowsFile, modelsFile} {
		if _, err := os.Stat(filepath.Join(spec, f)); err != nil {
			t.Errorf("%s was not written: %v", f, err)
		}
	}
	b, err := os.ReadFile(an) //nolint:gosec // test path
	if err != nil || !strings.Contains(string(b), "FM3612: row skipped") {
		t.Errorf("anomalies file: %v\n%s", err, b)
	}
}

func TestRunParseCmdErrors(t *testing.T) {
	var out bytes.Buffer
	if err := runParseCmd([]string{"-in", t.TempDir()}, &out); err == nil {
		t.Error("an empty input directory must fail")
	}
	if err := runParseCmd([]string{"-bogus"}, &out); err == nil {
		t.Error("an unknown flag must fail")
	}
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runParseCmd([]string{"-in", "testdata/pages", "-out", filepath.Join(file, "x")}, &out); err == nil {
		t.Error("an unwritable output must fail")
	}
	if err := runParseCmd([]string{"-in", "testdata/pages", "-out", t.TempDir(), "-anomalies", filepath.Join(file, "a.txt")}, &out); err == nil {
		t.Error("an unwritable anomalies file must fail")
	}
}

func TestAnomalyKind(t *testing.T) {
	a := anomalyKind(`id 254: unparsed multiplier "acc and braking: 0.01"`)
	b := anomalyKind(`id 11: unparsed multiplier "x"`)
	if a != b || a != "id #: unparsed multiplier " {
		t.Fatalf("kinds = %q, %q", a, b)
	}
}

func TestRunGenModelAndStatsCmds(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := runParseCmd([]string{"-in", "testdata/pages", "-out", dir}, &out); err != nil {
		t.Fatal(err)
	}
	gen := filepath.Join(dir, "model_gen.go")
	if err := runGenModelCmd([]string{"-spec", dir, "-out", gen}, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gen); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runStatsCmd([]string{"-spec", dir, "-top", "2", "-ids", "69", "-models", "FMB920,RUTX12"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ID 69:") || !strings.Contains(out.String(), "RUTX12") {
		t.Errorf("stats output:\n%s", out.String())
	}
	if runStatsCmd([]string{"-spec", filepath.Join(dir, "missing")}, &out) == nil ||
		runStatsCmd([]string{"-spec", dir, "-ids", "x"}, &out) == nil ||
		runStatsCmd([]string{"-bogus"}, &out) == nil ||
		runGenModelCmd([]string{"-bogus"}, &out) == nil {
		t.Error("bad arguments must fail")
	}
}
