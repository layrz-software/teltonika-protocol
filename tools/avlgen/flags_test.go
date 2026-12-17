package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// fixtureSpec parses testdata/extra (the real FMB120 CAN adapters markup,
// trimmed to a few rows per table, plus one wikitext revision).
func fixtureSpec(t *testing.T) (FlagSpec, []string) {
	t.Helper()
	spec, an, err := parseFlagsDir(filepath.Join("testdata", "extra"))
	if err != nil {
		t.Fatal(err)
	}
	return spec, an
}

// fixtureTable returns the table of the live page with the given title.
func fixtureTable(t *testing.T, spec FlagSpec, title string) FlagTable {
	t.Helper()
	for _, ft := range spec.Tables {
		if ft.Name == title && ft.Source == "FMB120 CAN adapters" {
			return ft
		}
	}
	t.Fatalf("no table %q in %+v", title, spec.Tables)
	return FlagTable{}
}

func TestParseRealLayoutTables(t *testing.T) {
	spec, an := fixtureSpec(t)
	// The only anomaly is the decoy table under a non-flag heading.
	if len(an) != 1 || !strings.Contains(an[0], "no flag IO") {
		t.Errorf("anomalies = %q", an)
	}
	want := map[string]struct {
		ios  []int
		bits int
	}{
		"Security state Flags P2":     {[]int{47, 132}, 9},
		"Security State Flags P4":     {[]int{517}, 3},
		"Control State Flags P2":      {[]int{38, 123}, 3},
		"Control State Flags P4":      {[]int{518}, 2},
		"Indicator State Flags P4":    {[]int{519}, 2},
		"Agricultural State Flags P2": {[]int{39, 124}, 2},
		"Agricultural State Flags P4": {[]int{520}, 2},
		"Utility State Flags P4":      {[]int{521}, 2},
		"Cistern State Flags P4":      {[]int{522}, 2},
	}
	live := 0
	for _, ft := range spec.Tables {
		if ft.Source != "FMB120 CAN adapters" {
			continue
		}
		live++
		w, ok := want[ft.Name]
		if !ok {
			t.Errorf("unexpected table %q", ft.Name)
			continue
		}
		if !reflect.DeepEqual(ft.IOs, w.ios) || len(ft.Bits) != w.bits {
			t.Errorf("%s: ios %v, %d bits; want %v, %d", ft.Name, ft.IOs, len(ft.Bits), w.ios, w.bits)
		}
	}
	if live != len(want) {
		t.Errorf("%d tables on the live page, want %d", live, len(want))
	}
}

func TestParseMultiBitField(t *testing.T) {
	spec, _ := fixtureSpec(t)
	bits := fixtureTable(t, spec, "Security state Flags P2").Bits
	got := bits[0]
	want := FlagBit{
		Byte: 0, Bit: 0, Width: 2, Mask: 0x03, Meaning: "CAN1",
		Values: []EnumEntry{
			{0, "CAN1 not connected, connection not required"},
			{1, "CAN1 connected, currently no data is received"},
			{2, "CAN1 not connected, needs connection"},
			{3, "CAN1 connected, currently data is received"},
		},
		Adapters: []string{"LVCAN", "ALLCAN", "CAN-CONTROL"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CAN1:\n got %+v\nwant %+v", got, want)
	}
	// Values run together without a separator; the field sits at bits 2-3.
	c2 := bits[1]
	if c2.Bit != 2 || c2.Width != 2 || c2.Mask != 0x0C || len(c2.Values) != 4 || c2.Values[3].Label != "CAN2 connected, currently data is received" {
		t.Errorf("CAN2 = %+v", c2)
	}
}

func TestParseSingleBits(t *testing.T) {
	spec, _ := fixtureSpec(t)
	byBit := map[int]FlagBit{}
	for _, b := range fixtureTable(t, spec, "Security state Flags P2").Bits {
		byBit[b.Bit] = b
	}
	if got, want := byBit[8], (FlagBit{Byte: 1, Bit: 8, Width: 1, Mask: 1, Meaning: "request to lock the engine (activation after attemplt to restart the engine)", Adapters: []string{"ALLCAN", "CAN-CONTROL"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("bit 8:\n got %+v\nwant %+v", got, want)
	}
	if b := byBit[18]; b.Meaning != "battery charging is on" || b.Notes != "from 03.25.15.Rev.142" || b.Mask != 4 {
		t.Errorf("bit 18 = %+v", b)
	}
	b20 := byBit[20]
	if b20.Mask != 0x10 || !reflect.DeepEqual(b20.Adapters, []string{"ALLCAN"}) || !strings.Contains(b20.Meaning, "vehicle working mode") {
		t.Errorf("bit 20 = %+v", b20)
	}
	// The inverted private mode keeps its value labels.
	wantVals := []EnumEntry{{0, "private mode"}, {1, "business mode"}}
	if !reflect.DeepEqual(b20.Values, wantVals) {
		t.Errorf("bit 20 values = %+v, want %+v", b20.Values, wantVals)
	}
	if b := byBit[28]; b.Byte != 3 || b.Mask != 0x10 || b.Meaning != "car is closed" {
		t.Errorf("bit 28 = %+v", b)
	}
}

func TestParseNibbleRows(t *testing.T) {
	spec, _ := fixtureSpec(t)
	byBit := map[int]FlagBit{}
	for _, b := range fixtureTable(t, spec, "Security state Flags P2").Bits {
		byBit[b.Bit] = b
	}
	low, high := byBit[48], byBit[52]
	if low.Width != 4 || low.Mask != 0x0F || low.Meaning != "Low nibble" || len(low.Values) != 2 || low.Values[1].Value != 2 {
		t.Errorf("low nibble = %+v", low)
	}
	if high.Width != 4 || high.Mask != 0xF0 || high.Meaning != "High nibble" || len(high.Values) != 1 || high.Values[0].Value != 0x80 {
		t.Errorf("high nibble = %+v", high)
	}
}

func TestBinaryValues(t *testing.T) {
	got := binaryValues("work mode (0 \u2013 private, 1 \u2013 company)")
	if !reflect.DeepEqual(got, []EnumEntry{{0, "private"}, {1, "company"}}) {
		t.Errorf("values = %+v", got)
	}
	if binaryValues("ignition on") != nil || binaryValues("1 - only one state") != nil {
		t.Error("labels without both states must give nil")
	}
}

// TestRealPage checks the downloaded page when it is present (it is fetched,
// not committed): every state-flag table is found and the worked example holds.
func TestRealPage(t *testing.T) {
	const dir = "wiki-html/extra"
	if _, err := os.Stat(filepath.Join(dir, "FMB120_CAN_adapters.html")); err != nil {
		t.Skip("real page not fetched")
	}
	spec, an, err := parseFlagsDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(an) != 0 {
		t.Errorf("anomalies on the real page: %q", an)
	}
	if err := checkFlagSpec(spec, []int{123, 132, 517, 518, 519, 520, 521, 522}, dir); err != nil {
		t.Error(err)
	}
	tbl := fixtureTable(t, spec, "Security state Flags P2")
	found := false
	for _, b := range tbl.Bits {
		if b.Bit == 28 && b.Byte == 3 && b.Mask == 0x10 && b.Meaning == "car is closed" {
			found = true
		}
	}
	if !found {
		t.Error("IO 132 bit 28 is not \"car is closed\" on the real page")
	}
}

func TestParseNestedLayoutAndAdapters(t *testing.T) {
	spec, _ := fixtureSpec(t)
	p2 := fixtureTable(t, spec, "Control State Flags P2").Bits
	if p2[0].Meaning != "STOP" || p2[0].Mask != 1 || !reflect.DeepEqual(p2[0].Adapters, []string{"ALLCAN"}) {
		t.Errorf("0x01 STOP (no dash) = %+v", p2[0])
	}
	if p2[2].Bit != 15 || p2[2].Byte != 1 || p2[2].Mask != 0x80 {
		t.Errorf("bit 15 = %+v", p2[2])
	}
	ag := fixtureTable(t, spec, "Agricultural State Flags P4").Bits
	if ag[1].Bit != 31 || ag[1].Byte != 3 || !reflect.DeepEqual(ag[1].Adapters, []string{"ALLCAN"}) {
		t.Errorf("agricultural bit 31 = %+v", ag[1])
	}
	if ct := fixtureTable(t, spec, "Cistern State Flags P4").Bits; ct[1].Byte != 2 || ct[1].Bit != 23 || ct[1].Mask != 0x80 {
		t.Errorf("cistern = %+v", ct[1])
	}
}

func TestParseWikitextRevision(t *testing.T) {
	spec, _ := fixtureSpec(t)
	var rev *FlagTable
	for i := range spec.Tables {
		if spec.Tables[i].Source == "FMB120 CAN adapters (rev 100)" {
			rev = &spec.Tables[i]
		}
	}
	if rev == nil || !reflect.DeepEqual(rev.IOs, []int{517}) || len(rev.Bits) != 2 {
		t.Fatalf("revision table = %+v", rev)
	}
	if rev.Bits[0].Width != 2 || len(rev.Bits[0].Values) != 4 || rev.Bits[1].Meaning != "ignition on" || rev.Bits[1].Byte != 1 {
		t.Errorf("bits = %+v", rev.Bits)
	}
}

func TestResolveIOs(t *testing.T) {
	tests := []struct {
		in   string
		want []int
	}{
		{"Control State Flags (ID 123)", []int{123}},
		{"Security State Flags P4", []int{517}},
		{"Security state Flags P2", []int{47, 132}},
		{"Control State Flags P2", []int{38, 123}},
		{"Control State Flags P4", []int{518}},
		{"Agricultural State Flags P2", []int{39, 124}},
		{"Utility State Flags P4", []int{521}},
		{"Security State Flags", []int{47, 132, 517}},
		{"Security state flags (SSF)", []int{47, 132, 517}},
		{"Control state flags (CSF)", []int{38, 123, 518}},
		{"Indicator state flags (ISF)", []int{519}},
		{"Agricultural state flags (ASF)", []int{39, 124, 520}},
		{"Utility state flags (USF)", []int{521}},
		{"Cistern state flags", []int{522}},
		{"ALL-CAN300 Agricultural State Flags", []int{39, 124, 520}},
		{"SSF", []int{47, 132, 517}},
		{"SSF Ignition", nil},
		{"CAN Adapter State Flags", nil},
		{"Supported adapters", nil},
	}
	for _, tc := range tests {
		if got := resolveIOs(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("resolveIOs(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestFlagColumnsOf(t *testing.T) {
	c, ok := flagColumnsOf([]string{"Byte", "Bit", "Value bitmasks", "LVCAN", "ALLCAN", "CAN-CONTROL"})
	if !ok || c.byteCol != 0 || c.bitCol != 1 || c.valueCol != 2 || len(c.adapters) != 3 || c.adapters[2].name != "CAN-CONTROL" {
		t.Errorf("columns = %+v ok %v", c, ok)
	}
	c, ok = flagColumnsOf([]string{"Bit", "Mask", "Description", "CAN CONTROL"})
	if !ok || c.meaningCol != 2 || c.adapters[0].name != "CAN-CONTROL" {
		t.Errorf("columns = %+v ok %v", c, ok)
	}
	for _, labels := range [][]string{{"Byte", "Name"}, {"Bit", "Count"}, {"Value"}, nil} {
		if _, ok := flagColumnsOf(labels); ok {
			t.Errorf("flagColumnsOf(%q) accepted", labels)
		}
	}
}

func TestFlagRowAnomalies(t *testing.T) {
	cols, _ := flagColumnsOf([]string{"Byte", "Bit", "Value bitmasks"})
	rows := []gridRow{
		{cells: []string{"1", "9", "0x04 - mask does not match the bit"}, raw: 3},
		{cells: []string{"1", "9", "no hex value"}, raw: 3},
		{cells: []string{"3", "9", "0x02 - bit outside its byte"}, raw: 3},
		{cells: []string{"1", "2", "0x04 - in-byte bit number"}, raw: 3},
		{cells: []string{"0", "7", "0x00 - a, 0x07 - b"}, raw: 3},
		{cells: []string{"Byte 2"}, raw: 1},
	}
	got, an := flagRows(rows, cols)
	if len(got) != 4 || len(an) != 4 {
		t.Fatalf("got %d bits, anomalies %q", len(got), an)
	}
	if got[2].Bit != 10 || got[2].Byte != 1 {
		t.Errorf("in-byte bit number: %+v", got[2])
	}
	if got[3].Width != 3 {
		t.Errorf("3 bit field at the end of a byte: %+v", got[3])
	}
}

func TestParseFlagsDirAndWrite(t *testing.T) {
	spec, _ := fixtureSpec(t)
	if err := checkFlagSpec(spec, []int{123, 132, 517, 518, 519, 520, 521, 522}, "testdata/extra"); err != nil {
		t.Fatal(err)
	}
	dir1, dir2 := t.TempDir(), t.TempDir()
	if err := writeFlagSpec(dir1, spec); err != nil {
		t.Fatal(err)
	}
	// Reversed input order must give the same bytes.
	rev := FlagSpec{}
	for i := len(spec.Tables) - 1; i >= 0; i-- {
		rev.Tables = append(rev.Tables, spec.Tables[i])
	}
	if err := writeFlagSpec(dir2, rev); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dir1, flagsFile)) //nolint:gosec // test path
	b, _ := os.ReadFile(filepath.Join(dir2, flagsFile)) //nolint:gosec // test path
	if !bytes.Equal(a, b) {
		t.Error("flags.json is not deterministic")
	}
	var back FlagSpec
	if err := json.Unmarshal(a, &back); err != nil {
		t.Fatalf("flags.json is not valid JSON: %v\n%s", err, a)
	}
	if len(back.Tables) != len(spec.Tables) || !reflect.DeepEqual(back.Tables[0].Bits[0], spec.Tables[0].Bits[0]) && back.Tables[0].Source == spec.Tables[0].Source {
		t.Errorf("round trip lost data: %d tables, want %d", len(back.Tables), len(spec.Tables))
	}
	if back.Tables[0].Source != "FMB120 CAN adapters" || back.Tables[0].IOs[0] != 38 {
		t.Errorf("first table = %+v", back.Tables[0])
	}
}

func TestCheckFlagSpecFailsLoudly(t *testing.T) {
	err := checkFlagSpec(FlagSpec{}, nil, "dir")
	if err == nil || !strings.Contains(err.Error(), "no CAN adapter state-flag bit table found in dir") {
		t.Errorf("empty spec: %v", err)
	}
	s := FlagSpec{Tables: []FlagTable{{IOs: []int{132}, Bits: []FlagBit{{}}}}}
	err = checkFlagSpec(s, []int{123, 132, 517}, "dir")
	if err == nil || !strings.Contains(err.Error(), "IO 123, 517") || !strings.Contains(err.Error(), "found for: 132") {
		t.Errorf("missing IOs: %v", err)
	}
}

func TestRunParseFlags(t *testing.T) {
	out := t.TempDir()
	var buf bytes.Buffer
	if err := run(context.Background(), []string{"parse-flags", "-in", "testdata/extra", "-out", out}, &buf); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, flagsFile)); err != nil {
		t.Error(err)
	}
	if !strings.Contains(buf.String(), "flag tables: 10") {
		t.Errorf("summary: %s", buf.String())
	}
	if err := run(context.Background(), []string{"parse-flags", "-in", "testdata/extra", "-out", out, "-require", "999"}, &buf); err == nil || !strings.Contains(err.Error(), "IO 999") {
		t.Errorf("require 999: %v", err)
	}
	if err := run(context.Background(), []string{"parse-flags", "-in", "testdata/extra", "-out", out, "-require", "x"}, &buf); err == nil {
		t.Error("bad -require accepted")
	}
	if err := run(context.Background(), []string{"parse-flags", "-in", t.TempDir(), "-out", out}, &buf); err == nil || !strings.Contains(err.Error(), "fetch-extra") {
		t.Errorf("missing manifest: %v", err)
	}
}

func TestParseFlagsNoTables(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.html"), []byte("<html><body><h2>Hello</h2><table><tr><th>A</th></tr></table></body></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := `{"pages":[{"title":"P","file":"p.html","format":"html","source":"view"}]}`
	if err := os.WriteFile(filepath.Join(dir, manifestName), []byte(m), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	err := run(context.Background(), []string{"parse-flags", "-in", dir, "-out", t.TempDir()}, &buf)
	if err == nil || !strings.Contains(err.Error(), "no CAN adapter state-flag bit table found") {
		t.Errorf("err = %v", err)
	}
}

// newFakeServer serves fw for the duration of the test.
func newFakeServer(t *testing.T, fw *fakeWiki) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(fw)
	t.Cleanup(srv.Close)
	return srv
}

func TestExtraPagesAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range extraPages {
		if e.Title == "" || e.LinkedFrom == "" || seen[e.Title] {
			t.Errorf("bad extra page %+v", e)
		}
		seen[e.Title] = true
		if _, err := fileName(e.Title, formatHTML); err != nil {
			t.Error(err)
		}
	}
	if extraPages[0].Title != "FMB120 CAN adapters" || extraPages[0].Optional {
		t.Errorf("first page = %+v", extraPages[0])
	}
}

func TestFetchExtraPages(t *testing.T) {
	fw := &fakeWiki{}
	srv := newFakeServer(t, fw)
	out := filepath.Join(t.TempDir(), "extra")
	now := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	pages := []extraPage{{Title: "FMB140 CAN adapters"}, {Title: "ALL-CAN300", Optional: true}}
	var log bytes.Buffer
	c := testClient(srv, 0)
	fw.viewMissing = map[string]bool{"ALL-CAN300": true}
	if err := fetchExtraPages(context.Background(), c, pages, out, func() time.Time { return now }, false, &log); err != nil {
		t.Fatalf("%v\n%s", err, log.String())
	}
	var m manifest
	b, err := os.ReadFile(filepath.Join(out, manifestName)) //nolint:gosec // test path
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Pages) != 1 || m.Pages[0].File != "FMB140_CAN_adapters.html" || m.Pages[0].Format != formatHTML || m.Pages[0].Source != sourceView {
		t.Errorf("manifest = %+v", m)
	}
	if !strings.Contains(log.String(), "ALL-CAN300: skipped (optional)") {
		t.Errorf("log: %s", log.String())
	}
	if fw.count("raw") != 0 || fw.count("list") != 0 {
		t.Errorf("fetch-extra must use only view requests: %v", fw.reqs)
	}
	// A missing required page stops the run and leaves no manifest.
	out2 := filepath.Join(t.TempDir(), "extra")
	fw.viewMissing["FMB140 CAN adapters"] = true
	err = fetchExtraPages(context.Background(), c, pages[:1], out2, func() time.Time { return now }, false, &log)
	if err == nil {
		t.Fatal("missing required page accepted")
	}
	if _, serr := os.Stat(filepath.Join(out2, manifestName)); serr == nil {
		t.Error("manifest left behind")
	}
	// Only optional pages, all missing.
	if err := fetchExtraPages(context.Background(), c, pages[1:], out2, func() time.Time { return now }, false, &log); err == nil {
		t.Error("no page fetched but no error")
	}
}

func TestRunFetchExtraDryRun(t *testing.T) {
	var buf bytes.Buffer
	if err := run(context.Background(), []string{"fetch-extra", "-dry-run"}, &buf); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/view/FMB140_CAN_adapters", "/view/LV-CAN200", "(optional)"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("dry run lacks %q:\n%s", want, buf.String())
		}
	}
}

func TestRunFetchExtraEndToEnd(t *testing.T) {
	fw := &fakeWiki{viewMissing: map[string]bool{"ALL-CAN300": true}}
	srv := newFakeServer(t, fw)
	out := filepath.Join(t.TempDir(), "extra")
	args := []string{"fetch-extra", "-api", srv.URL + "/api.php", "-out", out, "-delay", "0s", "-retries", "0"}
	if err := run(context.Background(), args, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{manifestName, "FMB140_CAN_adapters.html", "LV-CAN200.html"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}
	if err := run(context.Background(), []string{"fetch-extra", "-bogus"}, &bytes.Buffer{}); err == nil {
		t.Error("bad flag accepted")
	}
}
