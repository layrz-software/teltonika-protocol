package teltonika

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// flagMap indexes the flags of a reading by Flag.
func flagMap(t *testing.T, rd Reading) map[Flag]FlagValue {
	t.Helper()
	m := make(map[Flag]FlagValue, len(rd.Flags))
	for _, f := range rd.Flags {
		if _, dup := m[f.Flag]; dup {
			t.Fatalf("flag %v appears twice in one reading", f.Flag)
		}
		m[f.Flag] = f
	}
	return m
}

// setFlags returns the names of the flags whose value is not zero, sorted.
func setFlags(rd Reading) []string {
	var out []string
	for _, f := range rd.Flags {
		if f.Value != 0 {
			out = append(out, f.Flag.String())
		}
	}
	slices.Sort(out)
	return out
}

func TestFlagNames(t *testing.T) {
	if FlagUnknown.String() != "unknown" || Flag(0xFFFF).String() != "Flag(65535)" {
		t.Errorf("String: %q, %q", FlagUnknown, Flag(0xFFFF))
	}
	for i := 1; i < len(flagNames); i++ {
		f := Flag(i)
		got, ok := ParseFlag(" " + strings.ToUpper(f.String()) + " ")
		if !ok || got != f {
			t.Fatalf("ParseFlag(%q) = %v, %v; want %v", f.String(), got, ok, f)
		}
	}
	if _, ok := ParseFlag("no_such_flag"); ok {
		t.Error("ParseFlag accepted an unknown name")
	}
	for name, want := range map[string]Flag{
		"ignition_on":            FlagIgnitionOn,
		"car_closed":             FlagCarClosed,
		"can_1_connection_state": FlagCAN1ConnectionState,
		"working_mode_business":  FlagWorkingModeBusiness,
	} {
		if got, ok := ParseFlag(name); !ok || got != want {
			t.Errorf("ParseFlag(%q) = %v, %v", name, got, ok)
		}
	}
}

// TestFlagTablesAreConsistent checks the generated tables against each other.
func TestFlagTablesAreConsistent(t *testing.T) {
	if len(flagDefs) == 0 || len(flagTables) == 0 || len(flagBindings) == 0 {
		t.Fatal("empty flag tables")
	}
	end := 0
	for i, tb := range flagTables {
		if tb.lo != end || tb.hi <= tb.lo {
			t.Fatalf("table %d (%s) covers [%d,%d), previous ended at %d", i, tb.name, tb.lo, tb.hi, end)
		}
		end = tb.hi
		prev := -1
		for j := tb.lo; j < tb.hi; j++ {
			d := &flagDefs[j]
			if int(d.table) != i || d.flag == FlagUnknown || d.width == 0 || int(d.bit)+int(d.width) > 64 {
				t.Fatalf("bad definition %d: %+v", j, d)
			}
			if int(d.bit) <= prev {
				t.Fatalf("table %s: bit %d out of order", tb.name, d.bit)
			}
			prev = int(d.bit)
			for _, l := range d.values {
				if l.v>>d.width != 0 {
					t.Errorf("%s bit %d: label value %d does not fit %d bits", tb.name, d.bit, l.v, d.width)
				}
			}
		}
	}
	if end != len(flagDefs) {
		t.Fatalf("tables cover %d definitions of %d", end, len(flagDefs))
	}
	if !slices.IsSortedFunc(flagBindings[:], func(a, b flagBinding) int {
		if a.id != b.id {
			return int(a.id) - int(b.id)
		}
		return int(a.param) - int(b.param)
	}) {
		t.Error("flagBindings is not sorted by id and param")
	}
	if len(flagTables) != 9 || len(flagDefs) != 315 {
		t.Errorf("%d tables and %d fields, the wiki spec has 9 and 315", len(flagTables), len(flagDefs))
	}
}

func TestWikiWorkedExample(t *testing.T) {
	// The wiki counts the 28th bit from the back for the doors of IO 132: byte 3
	// of 00 80 00 00 30 00 00 05 is 0x30.
	closed := apply(t, ModelGeneric, 132, "0080000030000005")
	m := flagMap(t, closed.Reading)
	if m[FlagCarClosed].Value != 1 {
		t.Errorf("car closed = %+v, want 1", m[FlagCarClosed])
	}
	if got := m[FlagCarClosedByFactorysRemoteControlOrModuleCommand].Value; got != 1 {
		t.Errorf("closed by remote control = %d, want 1 (bit 29 of 0x30 in byte 3)", got)
	}
	open := apply(t, ModelGeneric, 132, "0080000000000005")
	m = flagMap(t, open.Reading)
	f, ok := m[FlagCarClosed]
	if !ok || f.Value != 0 {
		t.Errorf("a cleared bit must be reported as 0, got %+v present=%v", f, ok)
	}
	// 05: CAN1 = 1 and CAN2 = 1; 80 in byte 6: sleep mode.
	if m[FlagCAN1ConnectionState].Value != 1 || m[FlagCAN2ConnectionState].Value != 1 || m[FlagCAN3ConnectionState].Value != 0 {
		t.Errorf("CAN states = %d %d %d", m[FlagCAN1ConnectionState].Value, m[FlagCAN2ConnectionState].Value, m[FlagCAN3ConnectionState].Value)
	}
	if v := m[FlagCANModuleSleepMode]; v.Value != 8 || v.Label != "CAN module goes to sleep mode" {
		t.Errorf("high nibble = %+v", v)
	}
}

func TestRealDeviceFlags(t *testing.T) {
	t.Run("FMC150 security flags IO 132", func(t *testing.T) {
		e := apply(t, ModelFMC150, 132, "0000001000000001")
		m := flagMap(t, e.Reading)
		if v := m[FlagCAN1ConnectionState]; v.Value != 1 || v.Label != "CAN1 connected, currently no data is received" {
			t.Errorf("CAN1 = %+v", v)
		}
		if v := m[FlagCAN2ConnectionState]; v.Value != 0 || v.Label != "CAN2 not connected, connection not required" {
			t.Errorf("CAN2 = %+v", v)
		}
		if v := m[FlagCAN3ConnectionState]; v.Value != 0 || v.Label != "CAN3 not connected, connection not required" {
			t.Errorf("CAN3 = %+v", v)
		}
		// Bit 36 is "handbrake is actuated (information available only with
		// ignition on)".
		if v := m[FlagHandbrakeActive]; v.Value != 1 {
			t.Errorf("handbrake = %+v", v)
		}
		want := []string{"can_1_connection_state", "handbrake_active"}
		if got := setFlags(e.Reading); !slices.Equal(got, want) {
			t.Errorf("set flags = %v, want %v", got, want)
		}
		if len(e.Reading.Flags) != 37 {
			t.Errorf("%d fields, the table documents 37", len(e.Reading.Flags))
		}
	})
	t.Run("FMC150 security flags IO 517", func(t *testing.T) {
		e := apply(t, ModelFMC150, 517, "000000000004003c")
		m := flagMap(t, e.Reading)
		// Bits 2-3 are CAN2 = 3, bits 4-5 are CAN3 = 3 ("not connected, does not
		// need connection") and bit 18 is "handbrake is active".
		for _, f := range []Flag{FlagCAN2ConnectionStateP4, FlagCAN3ConnectionStateP4} {
			if v := m[f]; v.Value != 3 || !strings.HasSuffix(v.Label, "not connected does not need connection") {
				t.Errorf("%v = %+v", f, v)
			}
		}
		if v := m[FlagCAN1ConnectionStateP4]; v.Value != 0 || v.Label != "CAN1 connected, currently no data is received" {
			t.Errorf("CAN1 = %+v", v)
		}
		want := []string{"can_2_connection_state_p4", "can_3_connection_state_p4", "handbrake_active"}
		if got := setFlags(e.Reading); !slices.Equal(got, want) {
			t.Errorf("set flags = %v, want %v", got, want)
		}
	})
	t.Run("FMC150 zero flags", func(t *testing.T) {
		for _, tt := range []struct {
			id   uint16
			hex  string
			want int
		}{{518, "0000000000000000", 25}, {123, "00000000", 32}} {
			e := apply(t, ModelFMC150, tt.id, tt.hex)
			if len(e.Reading.Flags) != tt.want || len(setFlags(e.Reading)) != 0 {
				t.Errorf("IO %d: %d fields, set %v; want %d fields all 0", tt.id, len(e.Reading.Flags), setFlags(e.Reading), tt.want)
			}
		}
	})
	t.Run("ALLCAN device IO 132", func(t *testing.T) {
		e := apply(t, ModelGeneric, 132, "9c80000000100002")
		m := flagMap(t, e.Reading)
		if v := m[FlagCAN1ConnectionState]; v.Value != 2 || v.Label != "CAN1 not connected, needs connection" {
			t.Errorf("CAN1 = %+v", v)
		}
		if v := m[FlagWorkingModeBusiness]; v.Value != 1 || v.Label != "business mode" {
			t.Errorf("working mode = %+v", v)
		}
		if v := m[FlagCANModuleSleepMode]; v.Value != 8 {
			t.Errorf("sleep = %+v", v)
		}
		want := []string{"can_1_connection_state", "can_module_sleep_mode", "working_mode_business"}
		if got := setFlags(e.Reading); !slices.Equal(got, want) {
			t.Errorf("set flags = %v, want %v", got, want)
		}
	})
}

func TestFlagLabels(t *testing.T) {
	tests := []struct {
		name  string
		hex   string
		flag  Flag
		value uint64
		label string
	}{
		{"CAN1 value 3", "0000000000000003", FlagCAN1ConnectionState, 3, "CAN1 connected, currently data is received"},
		{"CAN2 value 2", "0000000000000008", FlagCAN2ConnectionState, 2, "CAN2 not connected, needs connection"},
		{"CAN3 value 1", "0000000000000010", FlagCAN3ConnectionState, 1, "CAN3 connected, currently no data is received"},
		{"low nibble 1", "0001000000000000", FlagRemoteControlState, 1, "car was closed by the factory‘s remote control"},
		{"low nibble 5", "0005000000000000", FlagRemoteControlState, 5, "car was closed three times by the factory‘s remote control"},
		{"low nibble without a label", "0009000000000000", FlagRemoteControlState, 9, ""},
		{"high nibble sleep", "0080000000000000", FlagCANModuleSleepMode, 8, "CAN module goes to sleep mode"},
		{"high nibble without a label", "0010000000000000", FlagCANModuleSleepMode, 1, ""},
		{"private mode", "0000000000000000", FlagWorkingModeBusiness, 0, "private mode"},
		{"business mode", "0000000000100000", FlagWorkingModeBusiness, 1, "business mode"},
		{"plain bit has no label", "0000000002000000", FlagIgnitionOn, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := flagMap(t, apply(t, ModelGeneric, 132, tt.hex).Reading)[tt.flag]
			if v.Value != tt.value || v.Label != tt.label {
				t.Errorf("%v = %+v, want value %d label %q", tt.flag, v, tt.value, tt.label)
			}
		})
	}
}

// TestFlagsFollowTheModel checks that the same IO is read as flags however the
// meaning was found, and only then.
func TestFlagsFollowTheModel(t *testing.T) {
	t.Run("every model that documents IO 132 reads it", func(t *testing.T) {
		n := 0
		for m := range Model(len(modelCodes)) {
			e := apply(t, m, 132, "0000000010000000")
			if e.Param == ParamUnknown {
				if e.Reading.Flags != nil {
					t.Errorf("%v: flags on an unresolved element", m)
				}
				continue
			}
			n++
			if len(e.Reading.Flags) != 37 {
				t.Errorf("%v: param %v source %v has %d flags", m, e.Param, e.Source, len(e.Reading.Flags))
			}
		}
		if n == 0 {
			t.Fatal("no model resolves IO 132")
		}
	})
	t.Run("generic fallback", func(t *testing.T) {
		found := false
		for m := range Model(len(modelCodes)) {
			if e := apply(t, m, 517, "0000000000000100"); e.Source == MeaningGenericFallback {
				found = true
				if len(e.Reading.Flags) != 44 || flagMap(t, e.Reading)[FlagIgnitionOn].Value != 1 {
					t.Errorf("%v: fallback read %d flags", m, len(e.Reading.Flags))
				}
			}
		}
		if !found {
			t.Skip("no model reaches IO 517 through the generic fallback")
		}
	})
	t.Run("auto", func(t *testing.T) {
		e := apply(t, ModelAuto, 132, "0000000002000000")
		if e.Source != MeaningAutoSecondary || flagMap(t, e.Reading)[FlagIgnitionOn].Value != 1 {
			t.Errorf("auto IO 132: source %v, %d flags", e.Source, len(e.Reading.Flags))
		}
	})
	t.Run("the size must be the one of the row", func(t *testing.T) {
		for _, tt := range []struct {
			id  uint16
			hex string
		}{{132, "00000000"}, {132, "000000000000000001"}, {517, "0001"}, {123, "0000000000000000"}} {
			if e := apply(t, ModelGeneric, tt.id, tt.hex); e.Reading.Flags != nil {
				t.Errorf("IO %d with %s bytes read as flags", tt.id, tt.hex)
			}
		}
	})
	t.Run("same ID, another meaning", func(t *testing.T) {
		// ID 38 is Timing Advance (1 byte) on the generic table and Control
		// State Flags (4 bytes) where the page says so; ID 123 is Tachograph
		// Performance on the truck family.
		if e := apply(t, ModelGeneric, 38, "05"); e.Reading.Flags != nil || e.Param == ParamUnknown {
			t.Errorf("timing advance: %v flags %v", e.Param, e.Reading.Flags)
		}
		if e := apply(t, ModelAuto, 123, "05"); e.Reading.Flags != nil {
			t.Errorf("tachograph performance read as flags: %v", e.Param)
		}
		e := apply(t, ModelGeneric, 38, "00000000")
		if e.Param == ParamUnknown {
			t.Skip("the generic table has no 4-byte IO 38")
		}
		if len(e.Reading.Flags) != 32 {
			t.Errorf("IO 38 at 4 bytes: %d flags", len(e.Reading.Flags))
		}
	})
	t.Run("not a flag IO", func(t *testing.T) {
		if e := apply(t, ModelGeneric, 66, "3039"); e.Reading.Flags != nil {
			t.Errorf("external voltage has flags: %v", e.Reading.Flags)
		}
	})
}

// TestEveryTableDecodes sets one bit of each bound table at a time.
func TestEveryTableDecodes(t *testing.T) {
	for _, bd := range flagBindings {
		tb := &flagTables[bd.table]
		for j := tb.lo; j < tb.hi; j++ {
			d := &flagDefs[j]
			raw := d.mask()
			got := decodeFlags(bd.table, raw)
			if len(got) != tb.hi-tb.lo {
				t.Fatalf("IO %d: %d values for %d fields", bd.id, len(got), tb.hi-tb.lo)
			}
			for k, v := range got {
				want := uint64(0)
				if j-tb.lo == k {
					want = uint64(1)<<d.width - 1
				}
				if v.Value != want {
					t.Fatalf("%s bit %d set: field %v (%s) = %d, want %d", tb.name, d.bit, v.Flag, flagDefs[tb.lo+k].meaning, v.Value, want)
				}
			}
		}
	}
}

func TestFlagFieldDefinitions(t *testing.T) {
	fs := FlagFields(132)
	if len(fs) != 37 || !slices.Equal(fs[0].IOs, []uint16{47, 132}) {
		t.Fatalf("FlagFields(132): %d fields, IOs %v", len(fs), fs[0].IOs)
	}
	if !slices.EqualFunc(FlagFields(47), fs, func(a, b FlagField) bool { return a.Flag == b.Flag && a.Bit == b.Bit }) {
		t.Error("IO 47 and 132 share a table")
	}
	if FlagFields(66) != nil || FlagFields(0) != nil {
		t.Error("FlagFields of a non-flag IO must be nil")
	}
	var ign FlagField
	for _, f := range fs {
		if f.Flag == FlagIgnitionOn {
			ign = f
		}
	}
	if ign.Bit != 25 || ign.Width != 1 || ign.Mask != 1<<25 || ign.Meaning != "ignition on" || !slices.Equal(ign.Adapters, []string{"LVCAN", "ALLCAN", "CAN-CONTROL"}) || ign.Table == "" {
		t.Errorf("ignition on = %+v", ign)
	}
	defs := FlagIgnitionOn.Fields()
	if len(defs) != 2 || defs[0].Bit != 25 || defs[1].Bit != 8 || !slices.Equal(defs[1].IOs, []uint16{517}) {
		t.Errorf("FlagIgnitionOn.Fields() = %+v", defs)
	}
	if FlagUnknown.Fields() != nil {
		t.Error("FlagUnknown has no fields")
	}
	var nib FlagField
	for _, f := range fs {
		if f.Flag == FlagCANModuleSleepMode {
			nib = f
		}
	}
	if nib.Bit != 52 || nib.Width != 4 || nib.Mask != 0xF<<52 || len(nib.Values) != 1 || nib.Values[0].Value != 8 {
		t.Errorf("high nibble = %+v", nib)
	}
	var note FlagField
	for _, f := range FlagBatteryChargingOn.Fields() {
		note = f
		break
	}
	if note.Notes != "from 03.25.15.Rev.142" {
		t.Errorf("notes = %q", note.Notes)
	}
	// The result is a copy: changing it does not change the table.
	fs[0].IOs[0] = 9999
	if FlagFields(132)[0].IOs[0] != 47 {
		t.Error("FlagFields shares its slices with the table")
	}
}

func TestFlagsAllocations(t *testing.T) {
	value := mustHex(t, "0080000030000005")
	if n := testing.AllocsPerRun(100, func() { _ = flagsOf(132, ParamSecurityStateFlags, value) }); n > 1 {
		t.Errorf("decoding flags allocates %v times, want 1", n)
	}
	if n := testing.AllocsPerRun(100, func() { _ = flagsOf(66, ParamExternalVoltage, value) }); n != 0 {
		t.Errorf("a non-flag element allocates %v times", n)
	}
	if flagsOf(132, ParamSecurityStateFlags, make([]byte, 9)) != nil || flagsOf(132, ParamSecurityStateFlags, nil) != nil {
		t.Error("an unreadable value must not decode")
	}
}

func TestFlagsThroughDecode(t *testing.T) {
	p := &AVLPacket{CodecID: Codec8Extended, Records: []Record{{Timestamp: time.UnixMilli(0).UTC(), IO: []IOElement{
		{ID: 132, Value: mustHex(t, "0080000030000005")},
		{ID: 66, Value: mustHex(t, "3039")},
	}}}}
	frame, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(frame, WithModel(ModelFMC150))
	if err != nil {
		t.Fatal(err)
	}
	// Encode regroups the elements by size, so look them up by ID.
	byID := map[uint16]Reading{}
	for _, e := range got.(*AVLPacket).Records[0].IO {
		byID[e.ID] = e.Reading
	}
	if flagMap(t, byID[132])[FlagCarClosed].Value != 1 || byID[66].Flags != nil {
		t.Errorf("flags after Decode: %v / %v", byID[132].Flags, byID[66].Flags)
	}
}
