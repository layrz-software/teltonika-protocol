package teltonika

import (
	"strconv"
)

// LVCANSetProg returns "lvcansetprog #", which selects the CAN program. The
// program is kept as a string to preserve leading zeros: three digits on the
// FMC640, three to five digits on the FMB family.
func (b CommandBuilder) LVCANSetProg(program string) (string, error) {
	if err := b.check(CmdLVCANSetProg); err != nil {
		return "", err
	}
	lo, hi := 3, 5
	if b.truck() {
		hi = 3
	}
	if n := len(program); n < lo || n > hi || !isDigits(program) {
		return "", badValue("lvcansetprog needs %d to %d digits on %s, got %q", lo, hi, b.model, program)
	}
	return "lvcansetprog " + program, nil
}

// LVCANSimpleTacho returns "lvcansimpletacho 0|1": true enables the simple
// tachograph. The FMC640 sends no response.
func (b CommandBuilder) LVCANSimpleTacho(enable bool) (string, error) {
	if err := b.check(CmdLVCANSimpleTacho); err != nil {
		return "", err
	}
	if enable {
		return "lvcansimpletacho 1", nil
	}
	return "lvcansimpletacho 0", nil
}

// LVCANClearTarget is the counter cleared by LVCANClear.
type LVCANClearTarget uint8

// Counters of the lvcanclear command.
const (
	// LVCANClearEngineWorkTime clears the engine work time (0).
	LVCANClearEngineWorkTime LVCANClearTarget = 0
	// LVCANClearFuelConsumed clears the fuel consumed (1).
	LVCANClearFuelConsumed LVCANClearTarget = 1
	// LVCANClearMileage clears the mileage (2).
	LVCANClearMileage LVCANClearTarget = 2
)

// LVCANClear returns "lvcanclear 0|1|2".
func (b CommandBuilder) LVCANClear(target LVCANClearTarget) (string, error) {
	if err := b.check(CmdLVCANClear); err != nil {
		return "", err
	}
	if target > LVCANClearMileage {
		return "", badValue("lvcanclear target %d is not 0, 1 or 2", target)
	}
	return "lvcanclear " + strconv.Itoa(int(target)), nil
}

// LVCANCounter is the counter addressed by the lvcansetting command.
type LVCANCounter uint8

// Counters of the lvcansetting command.
const (
	// LVCANEngineWorkTime is the engine work time, in seconds (0).
	LVCANEngineWorkTime LVCANCounter = 0
	// LVCANMileage is the mileage, in kilometers (1).
	LVCANMileage LVCANCounter = 1
	// LVCANFuelReset is the fuel counter reset (2).
	LVCANFuelReset LVCANCounter = 2
	// LVCANCNG is the CNG counter, in kilograms (3).
	LVCANCNG LVCANCounter = 3
	// LVCANElectricEngineTime is the electric engine time, in seconds (4).
	LVCANElectricEngineTime LVCANCounter = 4
	// LVCANWheelSpeedImpulses is the wheel speed impulse counter (5).
	LVCANWheelSpeedImpulses LVCANCounter = 5
)

// LVCANSettingSet returns "lvcansetting:#,#", which sets a counter to value (0
// to 0xFFFFFFFF; FMB140 only, firmware 03.25.15.Rev.145 or later).
func (b CommandBuilder) LVCANSettingSet(counter LVCANCounter, value uint32) (string, error) {
	return b.lvcanSetting(counter, strconv.FormatUint(uint64(value), 10))
}

// LVCANSettingGet returns "lvcansetting:#,?", which reads a counter.
func (b CommandBuilder) LVCANSettingGet(counter LVCANCounter) (string, error) {
	return b.lvcanSetting(counter, "?")
}

// lvcanSetting validates the counter and writes the command.
func (b CommandBuilder) lvcanSetting(counter LVCANCounter, value string) (string, error) {
	if err := b.check(CmdLVCANSetting); err != nil {
		return "", err
	}
	if counter > LVCANWheelSpeedImpulses {
		return "", badValue("lvcansetting counter %d is not from 0 to 5", counter)
	}
	return "lvcansetting:" + strconv.Itoa(int(counter)) + "," + value, nil
}

// OBDOEMDataSourceGet returns "obdoemdatasource:get:<DID>" (FMB family only).
func (b CommandBuilder) OBDOEMDataSourceGet(did uint32) (string, error) {
	if err := b.check(CmdOBDOEMDataSourceGet); err != nil {
		return "", err
	}
	return string(CmdOBDOEMDataSourceGet) + ":" + strconv.FormatUint(uint64(did), 10), nil
}

// OBDOEMDataSourceSet returns "obdoemdatasource:set:<DID>:<source>" (FMB family
// only).
func (b CommandBuilder) OBDOEMDataSourceSet(did, source uint32) (string, error) {
	if err := b.check(CmdOBDOEMDataSourceSet); err != nil {
		return "", err
	}
	return string(CmdOBDOEMDataSourceSet) + ":" + strconv.FormatUint(uint64(did), 10) + ":" + strconv.FormatUint(uint64(source), 10), nil
}
