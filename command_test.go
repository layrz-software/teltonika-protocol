package teltonika

import (
	"errors"
	"slices"
	"testing"
)

func TestCatalogSize(t *testing.T) {
	cat := Catalog()
	if len(cat) != 85 {
		t.Fatalf("catalog has %d commands, want 85", len(cat))
	}
	seen := map[Command]bool{}
	for _, i := range cat {
		if seen[i.Command] {
			t.Errorf("duplicate command %s", i.Command)
		}
		seen[i.Command] = true
		if i.Group == "" || i.Syntax == "" {
			t.Errorf("%s has no group or syntax", i.Command)
		}
		if got, ok := Info(i.Command); !ok || got.Command != i.Command {
			t.Errorf("Info(%s) = %+v, %v", i.Command, got, ok)
		}
	}
	if _, ok := Info("nope"); ok {
		t.Error("Info reports an unknown command")
	}
}

func TestSupportCounts(t *testing.T) {
	tests := []struct {
		model Model
		want  int
	}{
		{ModelFMC640, 40},
		{ModelFMB130, 63},
		{ModelFMC125, 63},
		{ModelFMC130, 63},
		{ModelFMC150, 45},
		{ModelFMM001, 46},
		{ModelFMB920, 49},
		{ModelFMC920, 49},
		{ModelGeneric, 85},
		{ModelAuto, 85},
		{ModelFMB120, 85}, // not in the table: unknown device, everything allowed
	}
	for _, tc := range tests {
		t.Run(tc.model.String(), func(t *testing.T) {
			cmds := tc.model.Commands()
			if len(cmds) != tc.want {
				t.Fatalf("%d commands, want %d", len(cmds), tc.want)
			}
			for _, c := range cmds {
				if !tc.model.Supports(c) {
					t.Errorf("listed %s but Supports is false", c)
				}
			}
		})
	}
}

func TestSupportsRules(t *testing.T) {
	tests := []struct {
		name  string
		model Model
		cmd   Command
		want  bool
	}{
		{"fmc640 has odinfo", ModelFMC640, CmdODInfo, true},
		{"fmc640 lacks ggps", ModelFMC640, CmdGGPS, false},
		{"fmc640 lacks bluetooth", ModelFMC640, CmdBTScan, false},
		{"fmc640 has lvcanclear", ModelFMC640, CmdLVCANClear, true},
		{"fmc640 lacks lvcanhorn", ModelFMC640, CmdLVCANHorn, false},
		{"fmc125 lacks go2sleep", ModelFMC125, CmdGo2Sleep, false},
		{"fmc125 lacks lvcansetting", ModelFMC125, CmdLVCANSetting, false},
		{"fmc130 has lvcanhorn", ModelFMC130, CmdLVCANHorn, true},
		{"fmc130 lacks odinfo", ModelFMC130, CmdODInfo, false},
		{"fmb130 has setdigout", ModelFMB130, CmdSetDigOut, true},
		{"fmb130 has lvcanhorn", ModelFMB130, CmdLVCANHorn, true},
		{"fmb130 lacks lvcansetting", ModelFMB130, CmdLVCANSetting, false},
		{"fmb130 lacks go2sleep", ModelFMB130, CmdGo2Sleep, false},
		{"fmc150 lacks setdigout", ModelFMC150, CmdSetDigOut, false},
		{"fmc150 lacks cleardigoutprio", ModelFMC150, CmdClearDigOutPrio, false},
		{"fmc150 lacks setigndigout", ModelFMC150, CmdSetIgnDigOut, false},
		{"fmc150 lacks battery", ModelFMC150, CmdBattery, false},
		{"fmc150 lacks lvcanhorn", ModelFMC150, CmdLVCANHorn, false},
		{"fmc150 has getvin", ModelFMC150, CmdGetVIN, true},
		{"fmc150 has sdformat", ModelFMC150, CmdSDFormat, true},
		{"fmm001 has battery", ModelFMM001, CmdBattery, true},
		{"fmm001 lacks setdigout", ModelFMM001, CmdSetDigOut, false},
		{"fmm001 lacks lvcanhorn", ModelFMM001, CmdLVCANHorn, false},
		{"fmm001 lacks oemreset", ModelFMM001, CmdOEMReset, false},
		{"fmm001 has btscan", ModelFMM001, CmdBTScan, true},
		{"fmb920 lacks lvcangetinfo", ModelFMB920, CmdLVCANGetInfo, false},
		{"fmc920 lacks oemreset", ModelFMC920, CmdOEMReset, false},
		{"fmc920 has getvin", ModelFMC920, CmdGetVIN, true},
		{"generic has odinfo and lvcancheck", ModelGeneric, CmdODInfo, true},
		{"unknown command", ModelGeneric, "nope", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.model.Supports(tc.cmd); got != tc.want {
				t.Errorf("Supports = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFamilySetSizes(t *testing.T) {
	var fmb, truck, shared int
	for _, i := range Catalog() {
		a, b := i.fam&famFMB != 0, i.fam&famFMC640 != 0
		switch {
		case a && b:
			shared++
		case a:
			fmb++
		default:
			truck++
		}
	}
	if shared != 24 || fmb != 45 || truck != 16 {
		t.Errorf("shared %d, fmb-only %d, fmc640-only %d; want 24, 45, 16", shared, fmb, truck)
	}
}

func TestCommandsOrderAndCopy(t *testing.T) {
	a := ModelFMC640.Commands()
	first := a[0]
	a[0] = "mutated"
	if b := ModelFMC640.Commands(); b[0] != first {
		t.Errorf("Commands shares its backing array: first is %q", b[0])
	}
	if first != CmdGetInfo {
		t.Errorf("first FMC640 command = %q, want catalog order to start with getinfo", first)
	}
	if !slices.Contains(ModelFMC640.Commands(), CmdKLineCheck) {
		t.Error("FMC640 list lacks klinecheck")
	}
}

func TestHasResponse(t *testing.T) {
	tests := []struct {
		cmd   Command
		model Model
		want  bool
	}{
		{CmdCPUReset, ModelFMC640, false},
		{CmdCPUReset, ModelFMB920, false},
		{CmdGetRecord, ModelFMC125, false},
		{CmdGetRecord, ModelGeneric, false},
		{CmdLVCANSimpleTacho, ModelFMC640, false},
		{CmdLVCANSimpleTacho, ModelFMC125, true},
		{CmdLVCANSimpleTacho, ModelGeneric, true},
		{CmdGetInfo, ModelFMC640, true},
	}
	for _, tc := range tests {
		info, _ := Info(tc.cmd)
		if got := info.HasResponse(tc.model); got != tc.want {
			t.Errorf("%s on %s: HasResponse = %v, want %v", tc.cmd, tc.model, got, tc.want)
		}
	}
	// Exactly these are silent in the whole catalog.
	for _, i := range Catalog() {
		silent := !i.HasResponse(ModelGeneric)
		if silent != (i.Command == CmdCPUReset || i.Command == CmdGetRecord) {
			t.Errorf("%s: unexpected generic response flag %v", i.Command, !silent)
		}
	}
}

func TestRequiresArgs(t *testing.T) {
	imei, _ := Info(CmdGetIMEICCID)
	if !imei.RequiresArgs(ModelFMB920) || !imei.RequiresArgs(ModelGeneric) || imei.RequiresArgs(ModelFMC640) {
		t.Error("getimeiccid argument rule is wrong")
	}
	for _, c := range []Command{CmdBTRelease, CmdBBRead, CmdBBInfo, CmdGetInfo} {
		info, _ := Info(c)
		if info.RequiresArgs(ModelGeneric) {
			t.Errorf("%s should not require arguments", c)
		}
	}
}

func TestUnsupportedErrorIsNotBadData(t *testing.T) {
	_, err := CommandText(ModelFMC640, CmdGGPS)
	if !errors.Is(err, ErrUnsupportedCommand) || errors.Is(err, ErrBadData) {
		t.Errorf("err = %v", err)
	}
}
