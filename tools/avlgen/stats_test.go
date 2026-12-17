package main

import (
	"bytes"
	"strings"
	"testing"
)

// statsSpec is a small spec with two families and one ID that differs.
func statsSpec() Spec {
	rows := []Row{
		{ID: 16, Name: "Total Odometer", Bytes: 4, Type: "Unsigned"},
		{ID: 16, Name: "total  odometer", Bytes: 4, Type: "Unsigned", Desc: "same meaning, other text"},
		{ID: 16, Name: "Total Mileage", Bytes: 4, Type: "Unsigned", Enum: []EnumEntry{{0, "a"}, {1, "b"}, {2, "c"}, {3, "d"}, {4, "e"}}},
		{ID: 239, Name: "Ignition", Bytes: 1, Type: "Unsigned"},
	}
	x := 0.1
	rows[2].Mult = &x
	rows = append(rows, Row{ID: 70, Name: "Var", Variable: true, Type: "ASCII"})
	return Spec{Rows: rows, Models: map[string][]Ref{
		"FMB920": {{16, 0}, {239, 3}},
		"FMC130": {{16, 1}, {239, 3}},
		"FMC640": {{16, 2}, {70, 4}},
	}}
}

func TestMeaningsByID(t *testing.T) {
	ms := meaningsByID(statsSpec())
	if len(ms[16]) != 2 || len(ms[239]) != 1 {
		t.Fatalf("meanings = %+v", ms)
	}
	if got := strings.Join(ms[16][0].Models, ","); got != "FMB920,FMC130" {
		t.Errorf("the larger group must come first and ignore name case and desc, got %s", got)
	}
}

func TestFamilies(t *testing.T) {
	fs := families(statsSpec())
	if len(fs) != 2 || strings.Join(fs[0], ",") != "FMB920,FMC130" || strings.Join(fs[1], ",") != "FMC640" {
		t.Fatalf("families = %v", fs)
	}
}

func TestDescribeAndShortList(t *testing.T) {
	spec := statsSpec()
	if got := describe(spec.Rows[2]); !strings.Contains(got, "x0.1") || !strings.Contains(got, "... 5 values") {
		t.Errorf("describe = %q", got)
	}
	if got := describe(spec.Rows[4]); !strings.Contains(got, "varB ASCII") {
		t.Errorf("describe = %q", got)
	}
	if got := shortList([]string{"A", "B", "C"}, 2); got != "A B +1" {
		t.Errorf("shortList = %q", got)
	}
	if got := shortList([]string{"A"}, 2); got != "A" {
		t.Errorf("shortList = %q", got)
	}
}

func TestParseIDList(t *testing.T) {
	ids, err := parseIDList("16, 22,,51")
	if err != nil || len(ids) != 3 || ids[2] != 51 {
		t.Fatalf("ids = %v, %v", ids, err)
	}
	if _, err := parseIDList("16,x"); err == nil {
		t.Error("a bad ID must fail")
	}
}

func TestPrintStats(t *testing.T) {
	var out bytes.Buffer
	printStats(&out, statsSpec(), 5, []int{16, 999}, []string{"FMB920", "RUTX12"})
	s := out.String()
	for _, want := range []string{"FMB920=2", "FMB920   2 rows", "RUTX12   no page: uses Generic", "with more than one meaning: 1", "ID 16: 2 meaning(s)", "ID 999: not in the spec", "2 families"} {
		if !strings.Contains(s, want) {
			t.Errorf("stats output lacks %q:\n%s", want, s)
		}
	}
}
