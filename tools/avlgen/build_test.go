package main

import (
	"reflect"
	"strings"
	"testing"
)

// pr builds a PageRow for the pick and build tests.
func pr(model string, id int, name string, hw ...string) PageRow {
	return PageRow{Row: Row{ID: id, Name: name, Bytes: 1, Type: "Unsigned"}, Model: model, HW: hw}
}

func TestPickRows(t *testing.T) {
	tests := []struct {
		name     string
		rows     []PageRow
		wantName string
		wantNote bool
	}{
		{"single row ignores HW Support", []PageRow{pr("FMC130", 16, "Odometer", "FMB001")}, "Odometer", false},
		{"row listing the model wins", []PageRow{pr("FMB920", 1, "A", "FMB001"), pr("FMB920", 1, "B", "FMB920")}, "B", false},
		{"unlisted rows beat other models", []PageRow{pr("FMB920", 1, "A", "FMB001"), pr("FMB920", 1, "B")}, "B", false},
		{"all others keeps the first and reports", []PageRow{pr("FMB920", 1, "A", "FMB001"), pr("FMB920", 1, "B", "FMC001")}, "A", true},
		{"same meaning is not ambiguous", []PageRow{pr("FMB920", 1, "A", "FMB001"), pr("FMB920", 1, "a ", "FMC001")}, "A", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, note := pickRows(tt.rows[0].Model, tt.rows)
			if got.Name != tt.wantName || (note != "") != tt.wantNote {
				t.Fatalf("got %q, note %q; want %q, note=%v", got.Name, note, tt.wantName, tt.wantNote)
			}
		})
	}
}

func TestBuildSpec(t *testing.T) {
	pages := []Page{
		{Model: "FMB920", Rows: []PageRow{
			pr("FMB920", 239, "Ignition", "FMB001"),
			pr("FMB920", 16, "Odometer"),
			pr("FMB920", 1, "A", "FMB125"),
			pr("FMB920", 1, "B", "FMB920"),
		}},
		{Model: "FMC130", Rows: []PageRow{
			pr("FMC130", 239, "Ignition", "FMB001", "FMB125"),
			pr("FMC130", 16, "Mileage"),
		}},
	}
	spec, rep := buildSpec(pages)
	if len(spec.Models) != 2 {
		t.Fatalf("models = %d", len(spec.Models))
	}
	// Ignition is identical on both pages, so it is stored once.
	if len(spec.Rows) != 4 {
		t.Fatalf("unique rows = %d, want 4: %+v", len(spec.Rows), spec.Rows)
	}
	ids := func(m string) []int {
		var out []int
		for _, r := range spec.Models[m] {
			out = append(out, r[0])
		}
		return out
	}
	if !reflect.DeepEqual(ids("FMB920"), []int{1, 16, 239}) || !reflect.DeepEqual(ids("FMC130"), []int{16, 239}) {
		t.Fatalf("ids = %v %v", ids("FMB920"), ids("FMC130"))
	}
	if spec.Rows[spec.Models["FMB920"][0][1]].Name != "B" {
		t.Error("ID 1 of FMB920 must be the row that lists FMB920")
	}
	if got := strings.Join(rep.HWOnly, ","); got != "FMB001,FMB125" {
		t.Errorf("HWOnly = %s", got)
	}
	if rep.NoHW["FMB920"] != 1 || rep.NoHW["FMC130"] != 1 || rep.OwnMissing["FMB920"] != 2 || rep.OwnMissing["FMC130"] != 1 {
		t.Errorf("NoHW=%v OwnMissing=%v", rep.NoHW, rep.OwnMissing)
	}
	if len(rep.Ambiguous) != 0 {
		t.Errorf("Ambiguous = %v", rep.Ambiguous)
	}
	for i := 1; i < len(spec.Rows); i++ {
		if spec.Rows[i-1].ID > spec.Rows[i].ID {
			t.Fatalf("rows are not sorted by ID at %d", i)
		}
	}
}

func TestBuildSpecIsDeterministic(t *testing.T) {
	pages, err := parseDir("testdata/pages")
	if err != nil {
		t.Fatal(err)
	}
	first, _ := buildSpec(pages)
	for range 5 {
		again, _ := buildSpec(pages)
		if !reflect.DeepEqual(first, again) {
			t.Fatal("buildSpec returned different results for the same input")
		}
	}
}
