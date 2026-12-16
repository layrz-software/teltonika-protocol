package teltonika

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

const (
	// gprsHeaderLen is Codec ID (1) + Quantity 1 (1) + Type (1) + Size (4).
	gprsHeaderLen = 7
	// gprsMinBody is the smallest GPRS body: the header and Quantity 2.
	gprsMinBody = gprsHeaderLen + 1
	// tsLen is the size of the Unix-seconds timestamp of Codec 13, 15 and 17.
	tsLen = 4
	// packedIMEILen is the size of the packed IMEI of Codec 14 and 15.
	packedIMEILen = 8
)

// gprsLayout says which optional fields sit between Size and Payload.
type gprsLayout struct {
	timestamp bool
	imei      bool
	gnss      bool
}

// layoutOf returns the extra fields carried by a GPRS codec.
func layoutOf(c Codec) gprsLayout {
	switch c {
	case Codec13:
		return gprsLayout{timestamp: true}
	case Codec14:
		return gprsLayout{imei: true}
	case Codec15:
		return gprsLayout{timestamp: true, imei: true}
	case Codec17:
		return gprsLayout{timestamp: true, gnss: true}
	default: // Codec 12
		return gprsLayout{}
	}
}

// extraLen is the byte length of the extra fields between Size and Payload.
func (l gprsLayout) extraLen() int {
	n := 0
	if l.timestamp {
		n += tsLen
	}
	if l.imei {
		n += packedIMEILen
	}
	if l.gnss {
		n += gpsLen
	}
	return n
}

// decodeGPRS decodes the body of a Codec 12, 13, 14, 15 or 17 frame: from the
// Codec ID through the second quantity.
//
// Wire layout (big-endian):
//
//	CodecID(1) Quantity1(1) Type(1) Size(4) extra Payload Quantity2(1)
//
// where extra depends on the codec (see GPRSPacket) and Size is
// len(extra)+len(Payload). Quantity 1 is kept in Quantity; the device parser
// ignores Quantity 2 and so does this one, so differing counters are accepted.
func decodeGPRS(c Codec, body []byte) (*GPRSPacket, error) {
	if !c.IsGPRS() {
		return nil, fmt.Errorf("%w: %s is not a GPRS codec", ErrUnknownCodec, c)
	}
	if len(body) < gprsMinBody {
		return nil, fmt.Errorf("%w: %d bytes, want at least %d", ErrTruncated, len(body), gprsMinBody)
	}
	layout := layoutOf(c)
	extra := layout.extraLen()
	size := binary.BigEndian.Uint32(body[3:gprsHeaderLen])
	if uint64(size) < uint64(extra) { //nolint:gosec // extra is a small non-negative constant
		return nil, fmt.Errorf("%w: size %d is shorter than the %d bytes of %s fields", ErrBadLength, size, extra, c)
	}
	want := uint64(gprsMinBody) + uint64(size)
	switch have := uint64(len(body)); {
	case have < want:
		return nil, fmt.Errorf("%w: body has %d bytes, size field announces %d", ErrTruncated, have, want)
	case have > want:
		return nil, fmt.Errorf("%w: %d bytes after the message", ErrTrailingData, have-want)
	}

	p := &GPRSPacket{CodecID: c, Quantity: body[1], Type: MessageType(body[2])}
	rest := body[gprsHeaderLen : len(body)-1]
	if layout.timestamp {
		p.Timestamp = time.Unix(int64(binary.BigEndian.Uint32(rest)), 0).UTC()
		rest = rest[tsLen:]
	}
	if layout.imei {
		imei, err := unpackIMEI(rest[:packedIMEILen])
		if err != nil {
			return nil, err
		}
		p.IMEI = imei
		rest = rest[packedIMEILen:]
	}
	if layout.gnss {
		p.GNSS = decodeGPS(rest)
		rest = rest[gpsLen:]
	}
	p.Payload = append([]byte{}, rest...)
	return p, nil
}

// encodeBody encodes the message from the Codec ID through the second quantity.
func (p *GPRSPacket) encodeBody() ([]byte, error) {
	if !p.CodecID.IsGPRS() {
		return nil, fmt.Errorf("%w: %s is not a GPRS codec", ErrInvalidPacket, p.CodecID)
	}
	layout := layoutOf(p.CodecID)
	if err := p.checkUnusedFields(layout); err != nil {
		return nil, err
	}
	extra := layout.extraLen()
	// buildFrame rejects larger bodies anyway; checking here keeps the Size
	// conversion below safe and avoids allocating an oversized buffer.
	if len(p.Payload) > maxBodyLen-gprsMinBody-extra {
		return nil, fmt.Errorf("%w: payload of %d bytes is too large", ErrInvalidPacket, len(p.Payload))
	}
	size := uint32(extra + len(p.Payload)) //nolint:gosec // bounded by maxBodyLen above
	quantity := p.Quantity
	if quantity == 0 {
		quantity = 1
	}

	buf := make([]byte, 0, gprsMinBody+int(size))
	buf = append(buf, byte(p.CodecID), quantity, byte(p.Type))
	buf = binary.BigEndian.AppendUint32(buf, size)
	if layout.timestamp {
		sec := p.Timestamp.Unix()
		if p.Timestamp.IsZero() || sec < 0 || sec > math.MaxUint32 {
			return nil, fmt.Errorf("%w: %s needs a timestamp between 1970 and 2106", ErrInvalidPacket, p.CodecID)
		}
		buf = binary.BigEndian.AppendUint32(buf, uint32(sec))
	}
	if layout.imei {
		packed, err := packIMEI(p.IMEI)
		if err != nil {
			return nil, err
		}
		buf = append(buf, packed...)
	}
	if layout.gnss {
		var err error
		if buf, err = appendGPS(buf, p.GNSS); err != nil {
			return nil, err
		}
	}
	buf = append(buf, p.Payload...)
	return append(buf, quantity), nil
}

// checkUnusedFields rejects a packet that sets a field its codec does not
// carry, so Encode never silently drops data.
func (p *GPRSPacket) checkUnusedFields(l gprsLayout) error {
	switch {
	case !l.timestamp && !p.Timestamp.IsZero():
		return fmt.Errorf("%w: %s does not carry a timestamp", ErrInvalidPacket, p.CodecID)
	case !l.imei && p.IMEI != "":
		return fmt.Errorf("%w: %s does not carry an IMEI", ErrInvalidPacket, p.CodecID)
	case !l.gnss && p.GNSS != (GPS{}):
		return fmt.Errorf("%w: %s does not carry a GNSS position", ErrInvalidPacket, p.CodecID)
	}
	return nil
}

// packIMEI packs 15 decimal digits into 8 bytes of hex digits with a leading
// zero nibble: "352093081452251" becomes 03 52 09 30 81 45 22 51.
func packIMEI(imei string) ([]byte, error) {
	if err := checkIMEI(imei); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPacket, err)
	}
	digits := "0" + imei
	out := make([]byte, packedIMEILen)
	for i := range out {
		out[i] = (digits[2*i]-'0')<<4 | (digits[2*i+1] - '0')
	}
	return out, nil
}

// unpackIMEI reverses packIMEI. The first nibble must be 0 and every other
// nibble a decimal digit.
func unpackIMEI(b []byte) (string, error) {
	digits := make([]byte, 0, 2*packedIMEILen)
	for _, v := range b {
		digits = append(digits, v>>4, v&0x0F)
	}
	if digits[0] != 0 {
		return "", fmt.Errorf("%w: leading nibble is %X, want 0", ErrBadIMEI, digits[0])
	}
	out := make([]byte, 0, imeiLen)
	for i, d := range digits[1:] {
		if d > 9 {
			return "", fmt.Errorf("%w: nibble %X at position %d is not a digit", ErrBadIMEI, d, i)
		}
		out = append(out, '0'+d)
	}
	return string(out), nil
}
