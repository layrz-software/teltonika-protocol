package main

import (
	"reflect"
	"testing"
)

func TestBuildTablesRecordsUnconvertedIDs(t *testing.T) {
	s := testSpec()
	s.Rows = append(s.Rows, Row{ID: 9, Name: "!!!", Bytes: 1})
	nameless := len(s.Rows) - 1
	s.Models["FMC640"] = append(s.Models["FMC640"], Ref{9, nameless}, Ref{9, nameless}, Ref{70000, nameless})
	tb, err := buildTables(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Unconverted) != len(tb.Members) {
		t.Fatalf("%d unconverted lists for %d families", len(tb.Unconverted), len(tb.Members))
	}
	for fi, ms := range tb.Members {
		want := []int(nil)
		if ms[0] == "FMC640" {
			want = []int{9}
		}
		if !reflect.DeepEqual(tb.Unconverted[fi], want) {
			t.Errorf("family %d %v: unconverted %v, want %v", fi, ms, tb.Unconverted[fi], want)
		}
	}
}
