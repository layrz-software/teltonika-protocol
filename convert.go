package teltonika

import (
	"encoding/hex"
	"math"
	"strings"
)

// ApplyModel sets Param and Reading on every IO element of the record
// according to the table of model m, replacing what they held. It never
// touches ID or Value. Elements the model does not describe, or whose size
// differs from the documented one, get ParamUnknown, ReadingNone and
// MeaningNone.
//
// Resolution is size first: the model's own row is used when it exists and its
// size matches the value (MeaningModel); otherwise the generic FMB row is used
// when its size matches (MeaningGenericFallback), whether the model does not
// list the ID or lists it at a different size. ModelAuto, for devices of
// unknown model, tries the truck family first and the generic table second
// (MeaningAutoPrimary, MeaningAutoSecondary).
func (r *Record) ApplyModel(m Model) {
	for i := range r.IO {
		e := &r.IO[i]
		e.Param, e.Reading, e.Source = ParamUnknown, Reading{}, MeaningNone
		c, src := lookup(m, e.ID, len(e.Value))
		if c == nil {
			continue
		}
		if rd, ok := c.read(e.Value); ok {
			rd.Flags = flagsOf(e.ID, c.param, e.Value)
			e.Param, e.Reading, e.Source = c.param, rd, src
		}
	}
}

// ApplyModel applies the table of model m to every record of the packet; see
// Record.ApplyModel. Use it on packets decoded without WithModel once the
// model is known.
func (p *AVLPacket) ApplyModel(m Model) {
	for i := range p.Records {
		p.Records[i].ApplyModel(m)
	}
}

// read converts a value, or reports false when the bytes cannot be read the
// way the table says (for example a number longer than 8 bytes).
func (c *conv) read(v []byte) (Reading, bool) {
	switch c.kind {
	case kHex:
		return Reading{Kind: ReadingText, Text: strings.ToUpper(hex.EncodeToString(v))}, true
	case kASCII:
		return Reading{Kind: ReadingText, Text: strings.TrimRight(string(v), "\x00")}, true
	case kFloat:
		return c.readFloat(v)
	}
	raw, ok := IOElement{Value: v}.Uint64()
	if !ok {
		return Reading{}, false
	}
	switch c.kind {
	case kBool:
		return Reading{Kind: ReadingBool, Raw: raw, Bool: raw != 0}, true
	case kEnum:
		return Reading{Kind: ReadingEnum, Raw: raw, Number: float64(raw), Label: c.label(raw), Unit: c.unit}, true
	}
	n := float64(raw)
	if c.signed {
		shift := uint(64 - 8*len(v))
		n = float64(int64(raw<<shift) >> shift) //nolint:gosec // reinterpreting the bits as signed is the point
	}
	switch {
	case c.div != 0:
		n /= c.div
	case c.mul != 0:
		n *= c.mul
	}
	return Reading{Kind: ReadingNumber, Number: n, Raw: raw, Label: c.label(raw), Unit: c.unit}, true
}

// readFloat reads an IEEE 754 value of 4 or 8 bytes.
func (c *conv) readFloat(v []byte) (Reading, bool) {
	raw, ok := IOElement{Value: v}.Uint64()
	if !ok {
		return Reading{}, false
	}
	var f float64
	switch len(v) {
	case 4:
		f = float64(math.Float32frombits(uint32(raw))) //nolint:gosec // 4 bytes were read
	case 8:
		f = math.Float64frombits(raw)
	default:
		return Reading{}, false
	}
	return Reading{Kind: ReadingNumber, Number: f, Raw: raw, Unit: c.unit}, true
}

// label returns the documented meaning of a raw value, or "".
func (c *conv) label(raw uint64) string {
	for _, e := range c.enum {
		if e.v == raw {
			return e.label
		}
	}
	return ""
}
