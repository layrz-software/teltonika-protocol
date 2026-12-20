package teltonika

import (
	"fmt"
	"strconv"
	"strings"
)

// CommandBuilder builds the text of the GPRS commands that take arguments,
// validating them and choosing the syntax of the device model. Every method
// returns the command text, ready for NewCommand (Codec 12) or NewCommandIMEI
// (Codec 14), so a typed builder works for both codecs:
//
//	text, err := teltonika.NewCommandBuilder(teltonika.ModelFMC640).GetParam(2004)
//	p, err := teltonika.NewCommand(text)        // Codec 12
//	p, err = teltonika.NewCommandIMEI(imei, text) // Codec 14
//
// A method fails with ErrUnsupportedCommand when the model lacks the command
// and with an error wrapping ErrBadValue when an argument is invalid. The
// ModelGeneric and ModelAuto builders accept every command and use the FMB
// family syntax; ModelFMC640 uses its own where the syntax differs.
type CommandBuilder struct {
	model Model
}

// NewCommandBuilder returns the builder for a device model.
func NewCommandBuilder(model Model) CommandBuilder {
	return CommandBuilder{model: model}
}

// Model returns the device model the builder was created for.
func (b CommandBuilder) Model() Model { return b.model }

// truck reports whether the builder uses the FMC640 syntax.
func (b CommandBuilder) truck() bool { return b.model == ModelFMC640 }

// check fails with ErrUnsupportedCommand when the model lacks cmd.
func (b CommandBuilder) check(cmd Command) error {
	if !b.model.Supports(cmd) {
		return unsupported(b.model, cmd)
	}
	return nil
}

// badValue builds an error wrapping ErrBadValue.
func badValue(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadValue, fmt.Sprintf(format, args...))
}

// ReadIO returns "readio <avlID>", which reads one IO element (both families).
func (b CommandBuilder) ReadIO(avlID uint16) (string, error) {
	if err := b.check(CmdReadIO); err != nil {
		return "", err
	}
	return "readio " + strconv.FormatUint(uint64(avlID), 10), nil
}

// GetParam returns "getparam <id>[;<id>...]", which reads configuration
// parameters. The FMB family accepts one to three IDs, the FMC640 exactly one.
func (b CommandBuilder) GetParam(ids ...uint32) (string, error) {
	if err := b.check(CmdGetParam); err != nil {
		return "", err
	}
	limit := 3
	if b.truck() {
		limit = 1
	}
	if len(ids) == 0 || len(ids) > limit {
		return "", badValue("getparam takes 1 to %d IDs on %s, got %d", limit, b.model, len(ids))
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatUint(uint64(id), 10)
	}
	return "getparam " + strings.Join(parts, ";"), nil
}

// ParamValue is one "<id>:<value>" pair of SetParam.
type ParamValue struct {
	// ID is the configuration parameter ID.
	ID uint32
	// Value is the new value. It may be empty (to clear a text parameter) but must
	// not contain ';' or ':', which delimit the pairs, nor non-printable ASCII.
	Value string
}

// SetParam returns "setparam <id>:<value>[;<id>:<value>...]", which writes
// configuration parameters. The FMC640 accepts one to three pairs; the FMB
// family has no explicit limit. The 160 character limit of the wiki applies to
// SMS only and is not enforced here, since a GPRS command can be longer.
//
// Values containing ';' or ':' are rejected because they would be read as pair
// or ID delimiters. Dots and other punctuation (APN names, IP addresses) pass.
func (b CommandBuilder) SetParam(pairs ...ParamValue) (string, error) {
	if err := b.check(CmdSetParam); err != nil {
		return "", err
	}
	if len(pairs) == 0 {
		return "", badValue("setparam needs at least one pair")
	}
	if b.truck() && len(pairs) > 3 {
		return "", badValue("setparam takes up to 3 pairs on %s, got %d", b.model, len(pairs))
	}
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		if strings.ContainsAny(p.Value, ";:") {
			return "", badValue("setparam value of %d contains ';' or ':'", p.ID)
		}
		parts[i] = strconv.FormatUint(uint64(p.ID), 10) + ":" + p.Value
	}
	return "setparam " + strings.Join(parts, ";"), nil
}

// FlushMode is the transport of a Flush command.
type FlushMode uint8

// Flush transports.
const (
	// FlushTCP sends the stored records over TCP (MODE 0).
	FlushTCP FlushMode = 0
	// FlushUDP sends the stored records over UDP (MODE 1).
	FlushUDP FlushMode = 1
)

// FlushArgs are the fields of the flush command.
type FlushArgs struct {
	// IMEI is the 15-digit device IMEI.
	IMEI string
	// APN is the access point name. Required.
	APN string
	// Login is the APN user name. May be empty.
	Login string
	// Password is the APN password. May be empty.
	Password string
	// IP is the server address (IP or host name). Required.
	IP string
	// Port is the server port, 1 to 65535.
	Port uint16
	// Mode is FlushTCP or FlushUDP.
	Mode FlushMode
}

// Flush returns "flush IMEI,APN,LOGIN,PASS,IP,PORT,MODE" (both families). No
// field may contain ',' or white space, which would break the comma-separated
// list; Login and Password may be empty.
func (b CommandBuilder) Flush(a FlushArgs) (string, error) {
	if err := b.check(CmdFlush); err != nil {
		return "", err
	}
	if err := checkIMEI(a.IMEI); err != nil {
		return "", fmt.Errorf("flush: %w", err)
	}
	switch {
	case a.APN == "":
		return "", badValue("flush needs an APN")
	case a.IP == "":
		return "", badValue("flush needs a server address")
	case a.Port == 0:
		return "", badValue("flush needs a port from 1 to 65535")
	case a.Mode != FlushTCP && a.Mode != FlushUDP:
		return "", badValue("flush mode %d is not 0 (TCP) or 1 (UDP)", a.Mode)
	}
	for _, f := range []string{a.APN, a.Login, a.Password, a.IP} {
		if strings.ContainsFunc(f, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
			return "", badValue("flush field %q contains ',' or white space", f)
		}
	}
	return fmt.Sprintf("flush %s,%s,%s,%s,%s,%d,%d", a.IMEI, a.APN, a.Login, a.Password, a.IP, a.Port, a.Mode), nil
}

// OdoSet returns "odoset:#", which sets the odometer. The caller always passes
// meters: the FMC640 takes meters as is, the FMB family takes kilometers, so
// the value is converted, and a value that is not a multiple of 1000 is rejected
// instead of silently losing precision.
func (b CommandBuilder) OdoSet(meters uint64) (string, error) {
	if err := b.check(CmdOdoSet); err != nil {
		return "", err
	}
	if b.truck() {
		return "odoset:" + strconv.FormatUint(meters, 10), nil
	}
	if meters%1000 != 0 {
		return "", badValue("odoset on %s is in kilometers, %d m is not a multiple of 1000", b.model, meters)
	}
	return "odoset:" + strconv.FormatUint(meters/1000, 10), nil
}

// GetIMEICCID returns the getimeiccid command. The FMB family needs the GSM
// number of the SIM in international format, digits only and without '+', for
// example "37069012345" (7 to 15 digits). The FMC640 takes no argument, so
// gsmNumber must be empty there.
func (b CommandBuilder) GetIMEICCID(gsmNumber string) (string, error) {
	if err := b.check(CmdGetIMEICCID); err != nil {
		return "", err
	}
	if b.truck() {
		if gsmNumber != "" {
			return "", badValue("getimeiccid takes no argument on %s", b.model)
		}
		return string(CmdGetIMEICCID), nil
	}
	if n := len(gsmNumber); n < 7 || n > 15 || !isDigits(gsmNumber) {
		return "", badValue("getimeiccid needs a GSM number of 7 to 15 digits in international format, got %q", gsmNumber)
	}
	return "getimeiccid " + gsmNumber, nil
}

// OnDemandMode is the argument of the on_demand_tracking command.
type OnDemandMode uint8

// On-demand tracking modes.
const (
	// OnDemandStop stops on-demand tracking (X = 0).
	OnDemandStop OnDemandMode = 0
	// OnDemandStart starts on-demand tracking (X = 1).
	OnDemandStart OnDemandMode = 1
	// OnDemandOnce generates one high priority record and sends it (X = 2).
	OnDemandOnce OnDemandMode = 2
)

// OnDemandTracking returns "on_demand_trackingX" (both families, firmware
// 03.25.06 or later on the FMB family).
func (b CommandBuilder) OnDemandTracking(mode OnDemandMode) (string, error) {
	if err := b.check(CmdOnDemandTracking); err != nil {
		return "", err
	}
	if mode > OnDemandOnce {
		return "", badValue("on_demand_tracking mode %d is not 0, 1 or 2", mode)
	}
	return "on_demand_tracking" + strconv.Itoa(int(mode)), nil
}

// isDigits reports whether s is non-empty and made of ASCII digits only.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
