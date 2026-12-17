package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// parseFixture parses one page of testdata/pages.
func parseFixture(t *testing.T, model string) Page {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "pages", model+"_Teltonika_Data_Sending_Parameters_ID.html")) //nolint:gosec // test path
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	p, err := parsePage(model, f)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func rowByID(t *testing.T, p Page, id int) PageRow {
	t.Helper()
	for _, r := range p.Rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("%s has no row %d", p.Model, id)
	return PageRow{}
}

func TestParseFamilyPage(t *testing.T) {
	p := parseFixture(t, "FMB920")
	if p.Tables != 1 || len(p.Rows) != 4 {
		t.Fatalf("tables=%d rows=%d, want 1 and 4", p.Tables, len(p.Rows))
	}
	if len(p.Anomalies) != 0 {
		t.Fatalf("unexpected anomalies: %v", p.Anomalies)
	}
	ign := rowByID(t, p, 239)
	if ign.Name != "Ignition" || ign.Bytes != 1 || ign.Type != "Unsigned" || ign.Min != "0" || ign.Max != "1" {
		t.Errorf("ignition: %+v", ign.Row)
	}
	if ign.Mult != nil || ign.Units != "" || ign.Desc != "" || len(ign.Enum) != 2 || ign.Group != "Permanent I/O elements" {
		t.Errorf("ignition: %+v", ign.Row)
	}
	if got := strings.Join(ign.HW, ","); got != "FMB001,FMC001,FMB125" {
		t.Errorf("ignition HW = %s", got)
	}
	odo := rowByID(t, p, 16)
	if odo.Type != "Unsigned" || odo.MaxNum == nil || *odo.MaxNum != 4294967295 || odo.Mult != nil || odo.Units != "m" || len(odo.HW) != 0 {
		t.Errorf("odometer: %+v", odo)
	}
	gnss := rowByID(t, p, 69)
	if gnss.Mult == nil || *gnss.Mult != 0.1 || gnss.Desc != "GNSS state." {
		t.Errorf("gnss: %+v", gnss.Row)
	}
	wantEnum := []EnumEntry{{0, "GNSS OFF"}, {1, "GNSS ON with fix"}, {256, "a hex value"}, {2, "dec with hex alias"}, {3, "sleep"}}
	if len(gnss.Enum) != len(wantEnum) {
		t.Fatalf("gnss enum = %v", gnss.Enum)
	}
	for i, e := range wantEnum {
		if gnss.Enum[i] != e {
			t.Errorf("gnss enum[%d] = %v, want %v", i, gnss.Enum[i], e)
		}
	}
	bar := rowByID(t, p, 264)
	if !bar.Variable || bar.Bytes != 0 || bar.Max != "max" || bar.MaxNum != nil || bar.Group != "" || strings.Join(bar.HW, ",") != "FMB920" {
		t.Errorf("barcode: %+v", bar)
	}
}

func TestParseHeaderWithoutHWSupport(t *testing.T) {
	p := parseFixture(t, "ATC700")
	if len(p.Rows) != 2 || len(p.Anomalies) != 0 {
		t.Fatalf("rows=%d anomalies=%v", len(p.Rows), p.Anomalies)
	}
	r := rowByID(t, p, 21)
	if r.Group != "Universal" || len(r.HW) != 0 || r.MaxNum == nil || *r.MaxNum != 5 {
		t.Errorf("row: %+v", r)
	}
}

func TestParseNumberedTableWithNestedEnum(t *testing.T) {
	p := parseFixture(t, "FM3612")
	if len(p.Rows) != 3 {
		t.Fatalf("rows = %d, want 3 (one plain, two from the COM1/COM2 row)", len(p.Rows))
	}
	gsm := rowByID(t, p, 21)
	if len(gsm.Enum) != 4 || gsm.Enum[3] != (EnumEntry{9, "NB-IOT"}) || gsm.Desc != "" {
		t.Errorf("nested enum: %+v", gsm.Row)
	}
	a, b := rowByID(t, p, 11708), rowByID(t, p, 12931)
	if a.Name != "DSM state" || b.Name != "DSM state" || a.Group != "Permanent" {
		t.Errorf("COM rows: %+v %+v", a.Row, b.Row)
	}
	if len(p.Anomalies) != 2 {
		t.Fatalf("anomalies = %v, want the bad ID and the short row", p.Anomalies)
	}
	if all := strings.Join(p.Anomalies, "\n"); !strings.Contains(all, "not-an-id") || !strings.Contains(all, "2 cells") {
		t.Errorf("anomalies = %v", p.Anomalies)
	}
}

func TestParsePageWithoutTable(t *testing.T) {
	p, err := parsePage("FMX100", strings.NewReader("<html><body><p>Nothing here</p></body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Tables != 0 || len(p.Rows) != 0 || len(p.Anomalies) != 1 {
		t.Fatalf("page = %+v", p)
	}
}

func TestParseDir(t *testing.T) {
	pages, err := parseDir(filepath.Join("testdata", "pages"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pages {
		got = append(got, p.Model)
	}
	if strings.Join(got, ",") != "ATC700,FM3612,FMB920" {
		t.Fatalf("models = %v, want them sorted", got)
	}
}

func TestParseDirErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := parseDir(dir); err == nil {
		t.Error("a directory without a manifest must fail")
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", "{")
	if _, err := parseDir(dir); err == nil {
		t.Error("a broken manifest must fail")
	}
	write("manifest.json", `{"pages":[{"title":"Teltonika Data","file":"x.html"}]}`)
	if _, err := parseDir(dir); err == nil {
		t.Error("a title without a model must fail")
	}
	write("manifest.json", `{"pages":[{"title":"FMB920 Teltonika","file":"missing.html"}]}`)
	if _, err := parseDir(dir); err == nil {
		t.Error("a missing page file must fail")
	}
}
