package teltonika

import (
	"strconv"
	"strings"
)

// DigOutState is the requested state of one digital output.
type DigOutState byte

// Digital output states, as written on the wire.
const (
	// DigOutOff switches the output off.
	DigOutOff DigOutState = '0'
	// DigOutOn switches the output on.
	DigOutOn DigOutState = '1'
	// DigOutIgnore leaves the output as it is.
	DigOutIgnore DigOutState = '?'
)

// DigOutArgs are the arguments of SetDigOut.
//
// Optional arguments are positional on the wire, so they follow a prefix rule:
// only the values up to the last one provided are written, and a later one can
// only be given when every earlier one is present. Timeouts may hold fewer
// entries than outputs (the leading outputs get a timeout, the rest none);
// MaxSpeeds can only be given when Timeouts is complete, because the speeds
// come after all the timeouts.
type DigOutArgs struct {
	// Outputs holds the state of each output: two on the FMB family, four on the
	// FMC640.
	Outputs []DigOutState
	// Timeouts holds the Y values, in seconds, one per output from the first.
	Timeouts []uint32
	// MaxSpeeds holds the Z values (FMB family only), one per output from the
	// first: the speed limit above which the command is ignored. The wiki does not
	// state the unit.
	MaxSpeeds []uint32
}

// SetDigOut returns the setdigout command, which drives the digital outputs.
// The FMB family form is "setdigout ## Y1 Y2 Z1 Z2" (two outputs, optional
// timeouts and maximum speeds); the FMC640 form is "setdigout XXXX Y1 Y2 Y3 Y4"
// (four outputs, optional timeouts, no maximum speeds). The form is chosen by
// the model, and passing the wrong number of outputs is an error. See DigOutArgs
// for how the optional values are written.
func (b CommandBuilder) SetDigOut(a DigOutArgs) (string, error) {
	if err := b.check(CmdSetDigOut); err != nil {
		return "", err
	}
	n := 2
	if b.truck() {
		n = 4
		if len(a.MaxSpeeds) > 0 {
			return "", badValue("setdigout has no maximum speeds on %s", b.model)
		}
	}
	if len(a.Outputs) != n {
		return "", badValue("setdigout takes %d outputs on %s, got %d", n, b.model, len(a.Outputs))
	}
	return digOutText(string(CmdSetDigOut), a.Outputs, a.Timeouts, a.MaxSpeeds, n)
}

// SetIgnDigOut returns "setigndigout ### Y1 Y2 Y3", which drives three outputs
// depending on the ignition (FMB family only). Timeouts follow the prefix rule
// of DigOutArgs.
func (b CommandBuilder) SetIgnDigOut(outputs [3]DigOutState, timeouts ...uint32) (string, error) {
	if err := b.check(CmdSetIgnDigOut); err != nil {
		return "", err
	}
	return digOutText(string(CmdSetIgnDigOut), outputs[:], timeouts, nil, 3)
}

// ClearDigOutPrio returns "cleardigoutprio ###" (FMB family only): for each of
// the three outputs, true clears its priority (1) and false leaves it (0).
func (b CommandBuilder) ClearDigOutPrio(clear [3]bool) (string, error) {
	if err := b.check(CmdClearDigOutPrio); err != nil {
		return "", err
	}
	buf := make([]byte, len(clear))
	for i, c := range clear {
		buf[i] = '0'
		if c {
			buf[i] = '1'
		}
	}
	return "cleardigoutprio " + string(buf), nil
}

// digOutText writes "<name> <states> [timeouts...] [speeds...]" for n outputs.
func digOutText(name string, outputs []DigOutState, timeouts, speeds []uint32, n int) (string, error) {
	states := make([]byte, len(outputs))
	for i, o := range outputs {
		if o != DigOutOff && o != DigOutOn && o != DigOutIgnore {
			return "", badValue("%s output %d is %q, want '0', '1' or '?'", name, i+1, byte(o))
		}
		states[i] = byte(o)
	}
	if len(timeouts) > n {
		return "", badValue("%s takes up to %d timeouts, got %d", name, n, len(timeouts))
	}
	if len(speeds) > n {
		return "", badValue("%s takes up to %d maximum speeds, got %d", name, n, len(speeds))
	}
	if len(speeds) > 0 && len(timeouts) != n {
		return "", badValue("%s needs all %d timeouts before a maximum speed, got %d", name, n, len(timeouts))
	}
	var sb strings.Builder
	sb.WriteString(name)
	sb.WriteByte(' ')
	sb.Write(states)
	for _, v := range append(append([]uint32(nil), timeouts...), speeds...) {
		sb.WriteByte(' ')
		sb.WriteString(strconv.FormatUint(uint64(v), 10))
	}
	return sb.String(), nil
}
