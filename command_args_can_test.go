package teltonika

import "testing"

func TestLVCAN(t *testing.T) {
	runArgCases(t, []argCase{
		{"setprog fmc640 three", ModelFMC640, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("012") }, "lvcansetprog 012", nil},
		{"setprog fmc640 four", ModelFMC640, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("0123") }, "", ErrBadValue},
		{"setprog fmc640 two", ModelFMC640, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("12") }, "", ErrBadValue},
		{"setprog fmb five", ModelFMC130, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("12345") }, "lvcansetprog 12345", nil},
		{"setprog fmb four", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("1234") }, "lvcansetprog 1234", nil},
		{"setprog fmb six", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("123456") }, "", ErrBadValue},
		{"setprog letters", ModelFMC125, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("12a") }, "", ErrBadValue},
		{"setprog unsupported on fmb920", ModelFMB920, func(b CommandBuilder) (string, error) { return b.LVCANSetProg("123") }, "", ErrUnsupportedCommand},
		{"simpletacho on", ModelFMC640, func(b CommandBuilder) (string, error) { return b.LVCANSimpleTacho(true) }, "lvcansimpletacho 1", nil},
		{"simpletacho off", ModelFMC125, func(b CommandBuilder) (string, error) { return b.LVCANSimpleTacho(false) }, "lvcansimpletacho 0", nil},
		{"clear 0", ModelFMC640, func(b CommandBuilder) (string, error) { return b.LVCANClear(LVCANClearEngineWorkTime) }, "lvcanclear 0", nil},
		{"clear 1", ModelFMC125, func(b CommandBuilder) (string, error) { return b.LVCANClear(LVCANClearFuelConsumed) }, "lvcanclear 1", nil},
		{"clear 2", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANClear(LVCANClearMileage) }, "lvcanclear 2", nil},
		{"clear 3", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANClear(3) }, "", ErrBadValue},
		{"setting set", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANSettingSet(LVCANMileage, 50000) }, "lvcansetting:1,50000", nil},
		{"setting max", ModelFMB140, func(b CommandBuilder) (string, error) { return b.LVCANSettingSet(LVCANWheelSpeedImpulses, 0xFFFFFFFF) }, "lvcansetting:5,4294967295", nil},
		{"setting get", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANSettingGet(LVCANEngineWorkTime) }, "lvcansetting:0,?", nil},
		{"setting bad counter", ModelGeneric, func(b CommandBuilder) (string, error) { return b.LVCANSettingGet(6) }, "", ErrBadValue},
		{"setting unsupported fmc125", ModelFMC125, func(b CommandBuilder) (string, error) { return b.LVCANSettingSet(0, 1) }, "", ErrUnsupportedCommand},
		{"setting unsupported fmc640", ModelFMC640, func(b CommandBuilder) (string, error) { return b.LVCANSettingGet(0) }, "", ErrUnsupportedCommand},
	})
}

func TestOBDOEMDataSource(t *testing.T) {
	runArgCases(t, []argCase{
		{"get", ModelFMB920, func(b CommandBuilder) (string, error) { return b.OBDOEMDataSourceGet(101) }, "obdoemdatasource:get:101", nil},
		{"set", ModelFMC920, func(b CommandBuilder) (string, error) { return b.OBDOEMDataSourceSet(101, 2) }, "obdoemdatasource:set:101:2", nil},
		{"generic", ModelGeneric, func(b CommandBuilder) (string, error) { return b.OBDOEMDataSourceSet(1, 0) }, "obdoemdatasource:set:1:0", nil},
		{"fmc640 unsupported", ModelFMC640, func(b CommandBuilder) (string, error) { return b.OBDOEMDataSourceSet(1, 0) }, "", ErrUnsupportedCommand},
	})
}
