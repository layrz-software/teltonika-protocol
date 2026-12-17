package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func f64(v float64) *float64 { return &v }

func TestParamKeyAndIdent(t *testing.T) {
	tests := []struct{ name, key, ident string }{
		{"Total Odometer", "total_odometer", "ParamTotalOdometer"},
		{"BLE Temperature #1", "ble_temperature_1", "ParamBLETemperature1"},
		{"BLE Temperature 1", "ble_temperature_1", "ParamBLETemperature1"},
		{"Driver1 Name", "driver_1_name", "ParamDriver1Name"},
		{"GNSS Status", "gnss_status", "ParamGNSSStatus"},
		{"Total Mileage (Counted)", "total_mileage_counted", "ParamTotalMileageCounted"},
		{"  ", "", "Param"},
	}
	for _, tt := range tests {
		key := paramKey(tt.name)
		if key != tt.key {
			t.Errorf("paramKey(%q) = %q, want %q", tt.name, key, tt.key)
		}
		if key != "" && paramIdent(key) != tt.ident {
			t.Errorf("paramIdent(%q) = %q, want %q", key, paramIdent(key), tt.ident)
		}
	}
}

func TestBuildParamsResolvesCollisions(t *testing.T) {
	// "a_b" and "ab" can only collide when both tokens are acronyms; use the
	// acronym table to force "id_" vs "id" style clashes through two keys that
	// produce the same identifier.
	acronyms["xx"], acronyms["yy"] = true, true
	defer delete(acronyms, "xx")
	defer delete(acronyms, "yy")
	ps := buildParams([]Row{{Name: "xx yy"}, {Name: "xxyy"}, {Name: "!!!"}, {Name: "xx yy"}})
	if len(ps.Keys) != 2 {
		t.Fatalf("keys = %v", ps.Keys)
	}
	if ps.Ident["xx_yy"] == ps.Ident["xxyy"] {
		t.Fatalf("identifiers collide: %v", ps.Ident)
	}
	if len(ps.Collisions) != 1 && ps.Ident["xx_yy"] != "ParamXXYY" {
		t.Errorf("collisions = %v, ident = %v", ps.Collisions, ps.Ident)
	}
}

func TestSplitMult(t *testing.T) {
	for _, tt := range []struct {
		m        *float64
		div, mul float64
	}{
		{nil, 0, 0}, {f64(1), 0, 0}, {f64(0.001), 1000, 0}, {f64(0.01), 100, 0}, {f64(0.1), 10, 0},
		{f64(10), 0, 10}, {f64(0.3), 0, 0.3}, {f64(-2), 0, 0},
	} {
		div, mul := splitMult(tt.m)
		if div != tt.div || mul != tt.mul {
			t.Errorf("splitMult = %v, %v; want %v, %v", div, mul, tt.div, tt.mul)
		}
	}
}

func TestRowKind(t *testing.T) {
	zero, one := 0.0, 1.0
	for _, tt := range []struct {
		name string
		row  Row
		want string
	}{
		{"hex", Row{Type: "HEX"}, "kHex"},
		{"ascii", Row{Type: "ASCII"}, "kASCII"},
		{"float", Row{Type: "Float"}, "kFloat"},
		{"iso 6709 text typed as hex", Row{Type: "HEX", Desc: "ISO6709 Coordinates\nIO value format: ±DDMMSS.SSSS"}, "kASCII"},
		{"version text", Row{Type: "Unsigned", Desc: "Format: ab.cd"}, "kASCII"},
		{"multiplier", Row{Type: "Unsigned", Mult: f64(0.1), Enum: []EnumEntry{{1, "x"}}}, "kNum"},
		{"enum", Row{Type: "Unsigned", Enum: []EnumEntry{{1, "x"}}}, "kEnum"},
		{"flag", Row{Type: "Unsigned", MinNum: &zero, MaxNum: &one}, "kBool"},
		{"number", Row{Type: "Unsigned"}, "kNum"},
	} {
		if got := rowKind(tt.row); got != tt.want {
			t.Errorf("%s: rowKind = %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestConvForAndLiteral(t *testing.T) {
	ps := buildParams([]Row{{Name: "BLE Temperature 1"}})
	c, ok := convFor(Row{ID: 701, Name: "BLE Temperature 1", Bytes: 2, Type: "Signed", Mult: f64(0.01), Units: "°C",
		Enum: []EnumEntry{{3000, "sensor not found"}}}, ps)
	if !ok {
		t.Fatal("no conversion")
	}
	want := `{id: 701, size: 2, param: ParamBLETemperature1, kind: kNum, signed: true, div: 100, unit: "°C", enum: []enumEntry{{3000, "sensor not found"}}},`
	if got := c.literal(); got != want {
		t.Errorf("literal =\n%s\nwant\n%s", got, want)
	}
	c = convSpec{ID: 1, Param: "ParamX", Kind: "kNum", Mul: 2}
	if got := c.literal(); got != `{id: 1, param: ParamX, kind: kNum, mul: 2},` {
		t.Errorf("literal = %s", got)
	}
	if _, ok := convFor(Row{ID: 1, Name: "--"}, ps); ok {
		t.Error("a row without a usable name has no conversion")
	}
	if c, _ := convFor(Row{ID: 2, Name: "BLE Temperature 1", Variable: true, Bytes: 4}, ps); c.Size != 0 {
		t.Errorf("a variable size must not be fixed: %d", c.Size)
	}
}

// testSpec is a tiny spec: two models with the same table and one with another.
func testSpec() Spec {
	rows := []Row{
		{ID: 1, Name: "Digital Input 1", Bytes: 1, Type: "Unsigned"},
		{ID: 2, Name: "Speed", Bytes: 2, Type: "Unsigned", Units: "km/h"},
		{ID: 2, Name: "Vehicle Speed", Bytes: 1, Type: "Unsigned"},
		{ID: 70000, Name: "Too Big", Bytes: 1},
	}
	return Spec{Rows: rows, Models: map[string][]Ref{
		"FMB920": {{1, 0}, {2, 1}, {70000, 3}},
		"FMB120": {{1, 0}, {2, 1}, {70000, 3}},
		"FMC640": {{1, 0}, {2, 2}},
	}}
}

func TestBuildTables(t *testing.T) {
	tb, err := buildTables(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Members) != 2 || len(tb.Pool) != 3 {
		t.Fatalf("families %d, pool %d: %+v", len(tb.Members), len(tb.Pool), tb.Members)
	}
	if !strings.Contains(strings.Join(tb.Members[tb.Generic], " "), "FMB920") {
		t.Errorf("generic family = %v", tb.Members[tb.Generic])
	}
	if _, err := buildTables(Spec{Rows: testSpec().Rows, Models: map[string][]Ref{"FMC640": {{1, 0}}}}); err == nil {
		t.Error("a spec without the generic probe model must fail")
	}
}

func TestRunGenParams(t *testing.T) {
	dir := t.TempDir()
	if err := writeSpec(dir, testSpec()); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	stale := filepath.Join(out, "params_gen_rows_99.go")
	if err := os.WriteFile(stale, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(out, "report.txt")
	var buf bytes.Buffer
	if err := runGenParams(dir, out, report, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Error("stale rows file was not removed")
	}
	for _, name := range []string{"param_gen_01.go", "param_names_gen.go", "params_gen_models.go", "params_gen_rows_01.go"} {
		b, err := os.ReadFile(filepath.Join(out, name)) //nolint:gosec // test temp dir
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(b, []byte("// Code generated by tools/avlgen genparams; DO NOT EDIT.")) {
			t.Errorf("%s has no generated header", name)
		}
	}
	rep, err := os.ReadFile(report) //nolint:gosec // test temp dir
	if err != nil || !strings.Contains(string(rep), "identifier collisions (0)") {
		t.Errorf("report: %v %s", err, rep)
	}
}

func TestRunGenParamsCmd(t *testing.T) {
	if err := runGenParamsCmd([]string{"-bogus"}, &bytes.Buffer{}); err == nil {
		t.Error("bad flag must fail")
	}
	if err := runGenParamsCmd([]string{"-spec", t.TempDir()}, &bytes.Buffer{}); err == nil {
		t.Error("missing spec must fail")
	}
	dir := t.TempDir()
	if err := writeSpec(dir, testSpec()); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	args := []string{"-spec", dir, "-out", out, "-report", filepath.Join(out, "r.txt")}
	if err := runGenParamsCmd(args, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
}
