package main

import (
	"reflect"
	"testing"
)

func TestSplitIDs(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []int
	}{
		{"number", " 239 ", []int{239}},
		{"two COM lines", "COM1 - 11708\nCOM2 - 12931", []int{11708, 12931}},
		{"en dash", "COM1 – 11708", []int{11708}},
		{"not an id", "n/a", nil},
		{"one bad line", "COM1 - 11708\nfoo", nil},
		{"empty", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := splitIDs(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("splitIDs(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseBytes(t *testing.T) {
	tests := []struct {
		in       string
		n        int
		variable bool
		raw      string
	}{
		{"4", 4, false, ""},
		{"Variable", 0, true, ""},
		{"variable", 0, true, ""},
		{"Var", 0, true, ""},
		{"1-8", 0, true, "1-8"},
		{"-", 0, false, ""},
		{"", 0, false, ""},
		{"lots", 0, false, "lots"},
	}
	for _, tt := range tests {
		n, v, raw := parseBytes(tt.in)
		if n != tt.n || v != tt.variable || raw != tt.raw {
			t.Errorf("parseBytes(%q) = %d, %v, %q; want %d, %v, %q", tt.in, n, v, raw, tt.n, tt.variable, tt.raw)
		}
	}
}

func TestParseNumber(t *testing.T) {
	tests := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"0", 0, true},
		{"-40", -40, true},
		{"0.01", 0.01, true},
		{"0,1", 0.1, true},
		{"+5", 5, true},
		{"0xFFFF", 65535, true},
		{"1 000", 1000, true},
		{"0xZZ", 0, false},
		{"abc", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseNumber(tt.in)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("parseNumber(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseBound(t *testing.T) {
	if raw, num := parseBound(`\-`); raw != "" || num != nil {
		t.Fatalf("a missing marker gave %q, %v", raw, num)
	}
	if raw, num := parseBound(" 0xff "); raw != "0xff" || num == nil || *num != 255 {
		t.Fatalf("hex bound gave %q, %v", raw, num)
	}
	if raw, num := parseBound("max"); raw != "max" || num != nil {
		t.Fatalf("text bound gave %q, %v", raw, num)
	}
}

func TestNormalizeRow(t *testing.T) {
	cells := map[string]string{
		colID: "69", colName: "GNSS Status", colBytes: "1", colType: "unsinged",
		colMin: "0", colMax: "3", colMult: "0.1*", colUnits: "-",
		colDesc: "State\n0 – off\n1 – on", colGroup: "Permanent\nI/O",
	}
	pr, an := normalizeRow("FMB920", rawRow{Cells: cells, HW: []string{"FMB920"}}, 69)
	if len(an) != 0 {
		t.Fatalf("unexpected anomalies: %v", an)
	}
	if pr.Model != "FMB920" || pr.ID != 69 || pr.Bytes != 1 || pr.Type != "Unsigned" || pr.Units != "" {
		t.Fatalf("unexpected row: %+v", pr)
	}
	if pr.Mult == nil || *pr.Mult != 0.1 || pr.Desc != "State" || len(pr.Enum) != 2 || pr.Group != "Permanent I/O" {
		t.Fatalf("unexpected row: %+v", pr)
	}
}

func TestNormalizeRowAnomalies(t *testing.T) {
	cells := map[string]string{
		colID: "5", colName: "", colBytes: "weird", colType: "Unsigned",
		colMin: "x", colMax: "y", colMult: "acc: 0.01", colDesc: "0 – only",
	}
	_, an := normalizeRow("M", rawRow{Cells: cells}, 5)
	if len(an) != 6 {
		t.Fatalf("got %d anomalies %v, want 6", len(an), an)
	}
}

func TestCanonicalType(t *testing.T) {
	for in, want := range map[string]string{"unsigned": "Unsigned", "HEX": "HEX", "ascii": "ASCII", "Unsinged": "Unsigned", "Other": "Other"} {
		if got := canonicalType(in); got != want {
			t.Errorf("canonicalType(%q) = %q, want %q", in, got, want)
		}
	}
}
