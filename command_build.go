package teltonika

import (
	"fmt"
	"strings"
)

// NewCommand returns a Codec 12 command packet (Quantity 1, TypeCommand) whose
// payload is text, for example "getinfo" or "setparam 2001:internet". The text
// must be non-empty printable ASCII. Send the result with Encode.
//
// Commands are case-sensitive. NewCommand does not check that the text is a
// known command; use the typed builders of CommandBuilder for that.
func NewCommand(text string) (*GPRSPacket, error) {
	if err := checkCommandText(text); err != nil {
		return nil, err
	}
	return &GPRSPacket{
		CodecID:  Codec12,
		Quantity: 1,
		Type:     TypeCommand,
		Payload:  []byte(text),
	}, nil
}

// NewCommandIMEI is NewCommand for Codec 14: the command packet is addressed to
// the device with the given 15-digit IMEI.
func NewCommandIMEI(imei, text string) (*GPRSPacket, error) {
	if err := checkIMEI(imei); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPacket, err)
	}
	if err := checkCommandText(text); err != nil {
		return nil, err
	}
	return &GPRSPacket{
		CodecID:  Codec14,
		Quantity: 1,
		Type:     TypeCommand,
		IMEI:     imei,
		Payload:  []byte(text),
	}, nil
}

// ResponseText returns the payload of a device answer as text. p must be a
// TypeResponse message (Codec 12 or 14). A TypeNAck message, the Codec 14 answer
// of a device that refused the command, yields ErrCommandNAck; any other type
// yields an error wrapping ErrInvalidPacket.
//
// The wiki documents no response formats, so the text is returned raw. The
// only parser provided is ParseGetVer.
func ResponseText(p *GPRSPacket) (string, error) {
	if p == nil {
		return "", fmt.Errorf("%w: nil packet", ErrInvalidPacket)
	}
	switch p.Type {
	case TypeResponse:
		return string(p.Payload), nil
	case TypeNAck:
		return "", ErrCommandNAck
	default:
		return "", fmt.Errorf("%w: message type 0x%02X is not a response", ErrInvalidPacket, uint8(p.Type))
	}
}

// CommandText returns the text of an argument-less command for the model, for
// example "getinfo". It fails with ErrUnsupportedCommand when the model lacks the
// command, with ErrBadValue when the command is not in the catalog or needs
// arguments (use the matching CommandBuilder method). Commands whose arguments
// are optional (btrelease, bbread, bbinfo) are returned bare.
//
// Wrap the text with NewCommand or NewCommandIMEI, or use BuildCommand and
// BuildCommandIMEI.
func CommandText(model Model, cmd Command) (string, error) {
	info, ok := commandIndex[cmd]
	if !ok {
		return "", fmt.Errorf("%w: unknown command %q", ErrBadValue, string(cmd))
	}
	if !supports(model, info) {
		return "", unsupported(model, cmd)
	}
	if info.RequiresArgs(model) {
		return "", fmt.Errorf("%w: %s requires arguments (%s), use CommandBuilder", ErrBadValue, cmd, info.Syntax)
	}
	return string(cmd), nil
}

// BuildCommand returns the Codec 12 packet of an argument-less command; see
// CommandText for the rules.
func BuildCommand(model Model, cmd Command) (*GPRSPacket, error) {
	text, err := CommandText(model, cmd)
	if err != nil {
		return nil, err
	}
	return NewCommand(text)
}

// BuildCommandIMEI is BuildCommand for Codec 14, addressed by IMEI.
func BuildCommandIMEI(imei string, model Model, cmd Command) (*GPRSPacket, error) {
	text, err := CommandText(model, cmd)
	if err != nil {
		return nil, err
	}
	return NewCommandIMEI(imei, text)
}

// unsupported builds the ErrUnsupportedCommand error for a model and command.
func unsupported(model Model, cmd Command) error {
	return fmt.Errorf("%w: %s on %s", ErrUnsupportedCommand, cmd, model)
}

// checkCommandText rejects empty or blank text and anything outside printable
// ASCII (0x20 to 0x7E), which is all a device command can carry.
func checkCommandText(text string) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%w: empty command", ErrBadValue)
	}
	for i := range len(text) {
		if c := text[i]; c < 0x20 || c > 0x7E {
			return fmt.Errorf("%w: command has a non-printable or non-ASCII byte 0x%02X at position %d", ErrBadValue, c, i)
		}
	}
	return nil
}
