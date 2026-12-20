package teltonika

import "testing"

func TestSetDigOut(t *testing.T) {
	d := func(a DigOutArgs) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.SetDigOut(a) }
	}
	two := []DigOutState{DigOutOn, DigOutIgnore}
	four := []DigOutState{DigOutOn, DigOutOff, DigOutIgnore, DigOutOn}
	runArgCases(t, []argCase{
		{"fmb outputs only", ModelFMB920, d(DigOutArgs{Outputs: two}), "setdigout 1?", nil},
		{"fmb off", ModelFMC125, d(DigOutArgs{Outputs: []DigOutState{DigOutOff, DigOutOff}}), "setdigout 00", nil},
		{"fmb one timeout", ModelFMB920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{5}}), "setdigout 1? 5", nil},
		{"fmb both timeouts", ModelFMB920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{5, 10}}), "setdigout 1? 5 10", nil},
		{"fmb timeouts and speeds", ModelFMC920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{5, 10}, MaxSpeeds: []uint32{80, 90}}), "setdigout 1? 5 10 80 90", nil},
		{"fmb one speed", ModelFMB920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{5, 10}, MaxSpeeds: []uint32{80}}), "setdigout 1? 5 10 80", nil},
		{"fmb speed without full timeouts", ModelFMB920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{5}, MaxSpeeds: []uint32{80}}), "", ErrBadValue},
		{"fmb speed without timeouts", ModelFMB920, d(DigOutArgs{Outputs: two, MaxSpeeds: []uint32{80}}), "", ErrBadValue},
		{"fmb too many timeouts", ModelFMB920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{1, 2, 3}}), "", ErrBadValue},
		{"fmb too many speeds", ModelFMB920, d(DigOutArgs{Outputs: two, Timeouts: []uint32{1, 2}, MaxSpeeds: []uint32{1, 2, 3}}), "", ErrBadValue},
		{"fmb rejects four outputs", ModelFMB920, d(DigOutArgs{Outputs: four}), "", ErrBadValue},
		{"generic uses fmb form", ModelGeneric, d(DigOutArgs{Outputs: two}), "setdigout 1?", nil},
		{"generic rejects four outputs", ModelGeneric, d(DigOutArgs{Outputs: four}), "", ErrBadValue},
		{"fmc640 four outputs", ModelFMC640, d(DigOutArgs{Outputs: four}), "setdigout 10?1", nil},
		{"fmc640 timeouts", ModelFMC640, d(DigOutArgs{Outputs: four, Timeouts: []uint32{1, 2, 3, 4}}), "setdigout 10?1 1 2 3 4", nil},
		{"fmc640 partial timeouts", ModelFMC640, d(DigOutArgs{Outputs: four, Timeouts: []uint32{7}}), "setdigout 10?1 7", nil},
		{"fmc640 rejects two outputs", ModelFMC640, d(DigOutArgs{Outputs: two}), "", ErrBadValue},
		{"fmc640 rejects speeds", ModelFMC640, d(DigOutArgs{Outputs: four, Timeouts: []uint32{1, 2, 3, 4}, MaxSpeeds: []uint32{1}}), "", ErrBadValue},
		{"fmc640 too many timeouts", ModelFMC640, d(DigOutArgs{Outputs: four, Timeouts: []uint32{1, 2, 3, 4, 5}}), "", ErrBadValue},
		{"bad state", ModelFMB920, d(DigOutArgs{Outputs: []DigOutState{'1', 'x'}}), "", ErrBadValue},
		{"no outputs", ModelFMB920, d(DigOutArgs{}), "", ErrBadValue},
	})
}

func TestSetIgnDigOut(t *testing.T) {
	s := func(o [3]DigOutState, y ...uint32) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.SetIgnDigOut(o, y...) }
	}
	o := [3]DigOutState{DigOutOn, DigOutOff, DigOutIgnore}
	runArgCases(t, []argCase{
		{"outputs only", ModelFMB920, s(o), "setigndigout 10?", nil},
		{"timeouts", ModelFMC125, s(o, 1, 2, 3), "setigndigout 10? 1 2 3", nil},
		{"one timeout", ModelGeneric, s(o, 9), "setigndigout 10? 9", nil},
		{"too many timeouts", ModelFMB920, s(o, 1, 2, 3, 4), "", ErrBadValue},
		{"bad state", ModelFMB920, s([3]DigOutState{'1', '1', '2'}), "", ErrBadValue},
		{"fmc640 unsupported", ModelFMC640, s(o), "", ErrUnsupportedCommand},
	})
}

func TestClearDigOutPrio(t *testing.T) {
	c := func(v [3]bool) func(CommandBuilder) (string, error) {
		return func(b CommandBuilder) (string, error) { return b.ClearDigOutPrio(v) }
	}
	runArgCases(t, []argCase{
		{"none", ModelFMB920, c([3]bool{}), "cleardigoutprio 000", nil},
		{"mixed", ModelFMC125, c([3]bool{true, false, true}), "cleardigoutprio 101", nil},
		{"all", ModelGeneric, c([3]bool{true, true, true}), "cleardigoutprio 111", nil},
	})
}
