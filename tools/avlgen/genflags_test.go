package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlagNameAndIdent(t *testing.T) {
	tests := []struct{ meaning, key, ident string }{
		{"car is closed", "car_closed", "FlagCarClosed"},
		{"ignition on", "ignition_on", "FlagIgnitionOn"},
		{"CAN1", "can_1_connection_state", "FlagCAN1ConnectionState"},
		{"vehicle working mode, 1- business mode, 0 - private mode", "working_mode_business", "FlagWorkingModeBusiness"},
		{"work mode (0 – private, 1 – company)", "working_mode_business", "FlagWorkingModeBusiness"},
		{"EPS (electric power steering)", "eps", "FlagEPS"},
		{"CHECK ENGINE (MIL) indicator turned on", "check_engine_indicator", "FlagCheckEngineIndicator"},
		{"parking lights turned on", "parking_lights", "FlagParkingLights"},
		{"front foglights", "front_fog_lights", "FlagFrontFogLights"},
		{"front fog lights turned on", "front_fog_lights", "FlagFrontFogLights"},
		{"the key is in ignition lock", "key_in_ignition_lock", "FlagKeyInIgnitionLock"},
		{"handbrake is actuated (information available only with ignition on)", "handbrake_active", "FlagHandbrakeActive"},
		{"rear passenger's seat belt", "rear_passengers_seat_belt", "FlagRearPassengersSeatBelt"},
		{"front passenger‘s seat belt", "front_passengers_seat_belt", "FlagFrontPassengersSeatBelt"},
		{"Unloader drive is ON. Unloading tube pivot is in idle position", "unloader_drive_on", "FlagUnloaderDriveOn"},
		{"bit appears when immobilizer is in service mode", "immobilizer_in_service_mode", "FlagImmobilizerInServiceMode"},
		{"ABS indicator turned on", "abs_indicator", "FlagABSIndicator"},
		{"section 1 - filled", "section_1_filled", "FlagSection1Filled"},
	}
	for _, tt := range tests {
		key := paramKey(flagName(tt.meaning))
		if key != tt.key || flagIdent(key) != tt.ident {
			t.Errorf("%q: key %q ident %q, want %q %q", tt.meaning, key, flagIdent(key), tt.key, tt.ident)
		}
	}
}

func TestNormalizeValues(t *testing.T) {
	// The high nibble of IO 132 is printed in place: 128 is the field value 8.
	got, an := normalizeValues(FlagBit{Bit: 52, Width: 4, Mask: 240, Meaning: "High nibble", Values: []EnumEntry{{128, "sleep"}}})
	if len(an) != 0 || len(got) != 1 || got[0].Value != 8 {
		t.Errorf("in place: %v %v", got, an)
	}
	got, an = normalizeValues(FlagBit{Bit: 48, Width: 4, Mask: 15, Values: []EnumEntry{{5, "e"}, {1, "a"}}})
	if len(an) != 0 || got[0].Value != 1 || got[1].Value != 5 {
		t.Errorf("relative values must be sorted and kept: %v %v", got, an)
	}
	_, an = normalizeValues(FlagBit{Bit: 0, Width: 2, Mask: 3, Meaning: "x", Values: []EnumEntry{{100, "no"}}})
	if len(an) != 1 {
		t.Errorf("a value that fits neither reading must be reported, got %v", an)
	}
}

func TestGeneration(t *testing.T) {
	if generation("Security State Flags P4") != "p4" || generation("  ") != "t" {
		t.Error("generation")
	}
}

// flagFixture is a small spec exercising every naming rule.
func flagFixture() (FlagSpec, []Row) {
	fs := FlagSpec{Tables: []FlagTable{
		{IOs: []int{10}, Name: "Alpha Flags P2", Source: "S", Bits: []FlagBit{
			{Bit: 0, Width: 2, Mask: 3, Meaning: "CAN1", Values: []EnumEntry{{1, "one"}}},
			{Bit: 2, Width: 1, Mask: 4, Meaning: "door is opened"},
			{Bit: 3, Width: 1, Mask: 8, Meaning: "door opened"},
		}},
		{IOs: []int{11}, Name: "Alpha Flags P4", Source: "S", Bits: []FlagBit{
			{Bit: 0, Width: 2, Mask: 3, Meaning: "CAN1", Values: []EnumEntry{{1, "uno"}}},
			{Bit: 2, Width: 1, Mask: 4, Meaning: "door opened"},
		}},
	}}
	rows := []Row{
		{ID: 10, Name: "Alpha Flags", Bytes: 1}, {ID: 10, Name: "Other", Bytes: 1},
		{ID: 11, Name: "Alpha Flags P4", Bytes: 1}, {ID: 11, Name: "Too Small Flags", Bytes: 0},
	}
	return fs, rows
}

func TestBuildFlags(t *testing.T) {
	fs, rows := flagFixture()
	set, err := buildFlags(fs, rows)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(set.Keys, " "); got != "can_1_connection_state can_1_connection_state_p4 door_opened door_opened_bit_3" {
		t.Errorf("keys = %s", got)
	}
	if len(set.Splits) != 1 || len(set.Duplicates) != 1 || len(set.Collisions) != 0 {
		t.Errorf("splits %v duplicates %v collisions %v", set.Splits, set.Duplicates, set.Collisions)
	}
	// "door opened" of table 11 is the same Flag as in table 10.
	if set.Defs[1][1].Key != "door_opened" {
		t.Errorf("single-bit names must be shared across tables: %+v", set.Defs[1][1])
	}
	if len(set.Bindings) != 2 || set.Bindings[0].ID != 10 || set.Bindings[0].ParamKey != "alpha_flags" || set.Bindings[1].ParamKey != "alpha_flags_p_4" {
		t.Errorf("bindings = %+v", set.Bindings)
	}
	if len(set.Anomalies) != 1 || !strings.Contains(set.Anomalies[0], "Too Small Flags") {
		t.Errorf("anomalies = %v", set.Anomalies)
	}
}

func TestBuildFlagsErrors(t *testing.T) {
	fs, rows := flagFixture()
	if _, err := buildFlags(fs, rows[1:2]); err == nil || !strings.Contains(err.Error(), "no parameter row") {
		t.Errorf("a table with no row must fail, got %v", err)
	}
	fs.Tables[0].Bits[1].Meaning = "(only a remark)"
	if _, err := buildFlags(fs, rows); err == nil || !strings.Contains(err.Error(), "gives no name") {
		t.Errorf("an empty name must fail, got %v", err)
	}
}

func TestBuildFlagsSplitsSingleBitAgainstWideOwner(t *testing.T) {
	fs := FlagSpec{Tables: []FlagTable{
		{IOs: []int{10}, Name: "A Flags P2", Bits: []FlagBit{{Bit: 4, Width: 4, Mask: 240, Meaning: "sleep", Values: []EnumEntry{{128, "x"}}}}},
		{IOs: []int{11}, Name: "A Flags P4", Bits: []FlagBit{{Bit: 7, Width: 1, Mask: 128, Meaning: "sleep"}}},
	}}
	set, err := buildFlags(fs, []Row{{ID: 10, Name: "A Flags", Bytes: 1}, {ID: 11, Name: "A Flags P4", Bytes: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(set.Keys, " "); got != "sleep sleep_p4" {
		t.Errorf("a single bit must not share a Flag with a multi-bit field: %s", got)
	}
}

func TestLoadFlagSpecErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadFlagSpec(dir); err == nil {
		t.Error("missing flags.json must fail")
	}
	if err := os.WriteFile(filepath.Join(dir, flagsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadFlagSpec(dir); err == nil {
		t.Error("bad flags.json must fail")
	}
}

// TestGenFlagsOnTheCommittedSpec generates from the real spec into a scratch
// directory, twice, and checks the result is identical and complete.
func TestGenFlagsOnTheCommittedSpec(t *testing.T) {
	run := func() map[string]string {
		out := t.TempDir()
		// A stale part of a previous run must be removed.
		if err := os.WriteFile(filepath.Join(out, "flag_gen_99.go"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		var log bytes.Buffer
		if err := runGenFlags("spec", out, filepath.Join(out, "report.txt"), &log); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		ents, _ := os.ReadDir(out)
		for _, e := range ents {
			b, err := os.ReadFile(filepath.Join(out, e.Name())) //nolint:gosec // scratch directory of this test
			if err != nil {
				t.Fatal(err)
			}
			files[e.Name()] = string(b)
		}
		return files
	}
	a, b := run(), run()
	if len(a) != len(b) {
		t.Fatalf("file sets differ: %d vs %d", len(a), len(b))
	}
	for n, s := range a {
		if b[n] != s {
			t.Errorf("%s differs between runs", n)
		}
	}
	if _, stale := a["flag_gen_99.go"]; stale {
		t.Error("stale flag_gen file was not removed")
	}
	for _, want := range []string{"flag_gen_01.go", "flag_names_gen.go", "flag_tables_gen.go", "report.txt"} {
		if a[want] == "" {
			t.Errorf("%s not written", want)
		}
	}
	if !strings.Contains(a["flag_gen_01.go"], "FlagCarClosed") || !strings.Contains(a["report.txt"], "flags present in several tables") {
		t.Error("generated output lacks FlagCarClosed or the report sections")
	}
}

func TestRunGenFlagsCmd(t *testing.T) {
	out := t.TempDir()
	var log bytes.Buffer
	if err := runGenFlagsCmd([]string{"-spec", "spec", "-out", out, "-report", filepath.Join(out, "r.txt")}, &log); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "261 flags, 9 tables") {
		t.Errorf("summary = %q", log.String())
	}
	if err := runGenFlagsCmd([]string{"-nope"}, &log); err == nil {
		t.Error("an unknown flag must fail")
	}
	if err := runGenFlagsCmd([]string{"-spec", t.TempDir()}, &log); err == nil {
		t.Error("a missing spec must fail")
	}
}
