package teltonika

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

const (
	// maxAVLRecords is the largest record count: the counters are one byte.
	maxAVLRecords = 255
	// recordHeaderLen is the timestamp (8), priority (1) and GPS (15) of a record.
	recordHeaderLen = 8 + 1 + gpsLen
)

// avlLayout describes how a codec sizes the variable parts of a record: the
// width in bytes of the event ID, IO ID and IO counters, whether a generation
// type follows the event ID (Codec 16) and whether the variable-length NX group
// exists (Codec 8 Extended).
type avlLayout struct {
	idLen         int // event ID and IO ID width
	countLen      int // N, N1, N2, N4, N8 and NX width
	generation    bool
	variableGroup bool
}

// layoutFor returns the record layout of an AVL codec.
func layoutFor(c Codec) (avlLayout, bool) {
	switch c {
	case Codec8:
		return avlLayout{idLen: 1, countLen: 1}, true
	case Codec8Extended:
		return avlLayout{idLen: 2, countLen: 2, variableGroup: true}, true
	case Codec16:
		return avlLayout{idLen: 2, countLen: 1, generation: true}, true
	default:
		return avlLayout{}, false
	}
}

// fixedSizes are the value sizes of the fixed IO groups, in wire order.
var fixedSizes = [...]int{1, 2, 4, 8}

// reader is a bounds-checked big-endian cursor over a byte slice.
type reader struct {
	b   []byte
	off int
}

// take returns the next n bytes (not a copy), or ErrTruncated.
func (r *reader) take(n int, what string) ([]byte, error) {
	if n < 0 || n > len(r.b)-r.off {
		return nil, fmt.Errorf("%w: %s needs %d bytes at offset %d, %d left",
			ErrTruncated, what, n, r.off, len(r.b)-r.off)
	}
	s := r.b[r.off : r.off+n]
	r.off += n
	return s, nil
}

// uint reads a 1 or 2 byte unsigned integer.
func (r *reader) uint(n int, what string) (uint16, error) {
	b, err := r.take(n, what)
	if err != nil {
		return 0, err
	}
	if n == 1 {
		return uint16(b[0]), nil
	}
	return binary.BigEndian.Uint16(b), nil
}

func (r *reader) left() int { return len(r.b) - r.off }

// decodeAVL decodes the body of a Codec 8, 8 Extended or 16 frame: from the
// Codec ID through the second record count.
//
// Layout: CodecID(1) N1(1) record*N1 N2(1). The two counters must be equal and
// match the number of records present.
func decodeAVL(c Codec, body []byte) (*AVLPacket, error) {
	lay, ok := layoutFor(c)
	if !ok {
		return nil, fmt.Errorf("%w: %s is not an AVL codec", ErrUnknownCodec, c)
	}
	r := &reader{b: body}
	if _, err := r.take(1, "codec id"); err != nil {
		return nil, err
	}
	n1, err := r.uint(1, "number of data 1")
	if err != nil {
		return nil, err
	}
	if n1 == 0 {
		return nil, fmt.Errorf("%w: packet has no records", ErrBadValue)
	}
	pkt := &AVLPacket{CodecID: c}
	for i := 0; i < int(n1); i++ {
		rec, err := decodeRecord(r, lay)
		if err != nil {
			return nil, fmt.Errorf("record %d: %w", i, err)
		}
		pkt.Records = append(pkt.Records, rec)
	}
	switch left := r.left(); {
	case left == 0:
		return nil, fmt.Errorf("%w: number of data 2 is missing", ErrTruncated)
	case left > 1:
		return nil, fmt.Errorf("%w: %d bytes after the last record", ErrTrailingData, left-1)
	}
	n2, _ := r.uint(1, "number of data 2") // one byte is known to be left
	if n2 != n1 {
		return nil, fmt.Errorf("%w: number of data 1 is %d, number of data 2 is %d", ErrCountMismatch, n1, n2)
	}
	return pkt, nil
}

// decodeRecord decodes one record: Timestamp(8) Priority(1) GPS(15) EventID
// [Generation(1) on Codec 16] N, then the IO groups.
func decodeRecord(r *reader, lay avlLayout) (Record, error) {
	var rec Record
	head, err := r.take(recordHeaderLen, "record header")
	if err != nil {
		return rec, err
	}
	// The wire carries an unsigned millisecond count. Values above MaxInt64
	// cannot be a time.Time and Encode would refuse them, so Decode does too.
	ms := binary.BigEndian.Uint64(head[0:8])
	if ms > math.MaxInt64 {
		return rec, fmt.Errorf("%w: timestamp %d ms is out of range", ErrBadValue, ms)
	}
	rec.Timestamp = time.UnixMilli(int64(ms)).UTC() //nolint:gosec // checked above to fit in int64
	rec.Priority = Priority(head[8])
	rec.GPS = decodeGPS(head[9:])

	event, err := r.uint(lay.idLen, "event id")
	if err != nil {
		return rec, err
	}
	rec.EventID = event
	if lay.generation {
		g, err := r.uint(1, "generation type")
		if err != nil {
			return rec, err
		}
		rec.Generation = Generation(g) //nolint:gosec // g was read as one byte
	}
	total, err := r.uint(lay.countLen, "io count")
	if err != nil {
		return rec, err
	}
	fixed := 0
	for _, size := range fixedSizes {
		n, err := decodeGroup(r, lay, size, &rec)
		if err != nil {
			return rec, err
		}
		fixed += n
	}
	nx := 0
	if lay.variableGroup {
		if nx, err = decodeVariableGroup(r, &rec); err != nil {
			return rec, err
		}
	}
	// The wiki defines N as the sum of the fixed groups; some devices also
	// count the NX elements, so Codec 8 Extended accepts both.
	if int(total) != fixed && (!lay.variableGroup || int(total) != fixed+nx) {
		return rec, fmt.Errorf("%w: io count is %d, groups hold %d", ErrCountMismatch, total, fixed)
	}
	return rec, nil
}

// decodeGroup decodes one fixed-size IO group: count, then count entries of
// ID and size value bytes. It returns the number of elements read.
func decodeGroup(r *reader, lay avlLayout, size int, rec *Record) (int, error) {
	n, err := r.uint(lay.countLen, fmt.Sprintf("%d-byte io count", size))
	if err != nil {
		return 0, err
	}
	for i := 0; i < int(n); i++ {
		id, err := r.uint(lay.idLen, "io id")
		if err != nil {
			return 0, err
		}
		v, err := r.take(size, "io value")
		if err != nil {
			return 0, err
		}
		rec.IO = append(rec.IO, IOElement{ID: id, Value: append([]byte(nil), v...)})
	}
	return int(n), nil
}

// decodeVariableGroup decodes the Codec 8 Extended NX group: count(2), then
// count entries of ID(2) length(2) value(length).
func decodeVariableGroup(r *reader, rec *Record) (int, error) {
	n, err := r.uint(2, "variable io count")
	if err != nil {
		return 0, err
	}
	for i := 0; i < int(n); i++ {
		id, err := r.uint(2, "io id")
		if err != nil {
			return 0, err
		}
		l, err := r.uint(2, "io length")
		if err != nil {
			return 0, err
		}
		if l == 0 {
			// Encode cannot write an empty value, so Decode refuses it too.
			return 0, fmt.Errorf("%w: io %d has an empty value", ErrBadValue, id)
		}
		v, err := r.take(int(l), "io value")
		if err != nil {
			return 0, err
		}
		rec.IO = append(rec.IO, IOElement{ID: id, Value: append([]byte{}, v...)})
	}
	return int(n), nil
}

// encodeBody encodes the packet from the Codec ID through the second record count.
func (p *AVLPacket) encodeBody() ([]byte, error) {
	lay, ok := layoutFor(p.CodecID)
	if !ok {
		return nil, fmt.Errorf("%w: %s is not an AVL codec", ErrInvalidPacket, p.CodecID)
	}
	if len(p.Records) == 0 || len(p.Records) > maxAVLRecords {
		return nil, fmt.Errorf("%w: %d records, want 1 to %d", ErrInvalidPacket, len(p.Records), maxAVLRecords)
	}
	n := byte(len(p.Records)) //nolint:gosec // bounded to 1..255 above
	buf := []byte{byte(p.CodecID), n}
	for i := range p.Records {
		var err error
		if buf, err = appendRecord(buf, lay, &p.Records[i]); err != nil {
			return nil, fmt.Errorf("record %d: %w", i, err)
		}
	}
	return append(buf, n), nil
}

// appendUint appends v as a 1 or 2 byte big-endian integer. The caller has
// checked that v fits.
func appendUint(buf []byte, n int, v int) []byte {
	if n == 1 {
		return append(buf, byte(v)) //nolint:gosec // caller checked v <= 255
	}
	return binary.BigEndian.AppendUint16(buf, uint16(v)) //nolint:gosec // caller checked v <= 65535
}

// fits reports whether v can be written in n bytes (1 or 2).
func fits(n, v int) bool {
	if n == 1 {
		return v <= math.MaxUint8
	}
	return v <= math.MaxUint16
}

// appendRecord appends one record; see decodeRecord for the layout. IO elements
// are grouped by len(Value) (stable within a group); any length other than
// 1, 2, 4 or 8 goes to the NX group, which only Codec 8 Extended has.
func appendRecord(buf []byte, lay avlLayout, r *Record) ([]byte, error) {
	ms := r.Timestamp.UnixMilli()
	if ms < 0 {
		return nil, fmt.Errorf("%w: timestamp %v is before 1970", ErrInvalidPacket, r.Timestamp)
	}
	if r.Generation != 0 && !lay.generation {
		return nil, fmt.Errorf("%w: generation type is only carried by Codec 16", ErrInvalidPacket)
	}
	if !fits(lay.idLen, int(r.EventID)) {
		return nil, fmt.Errorf("%w: event id %d does not fit %d byte", ErrInvalidPacket, r.EventID, lay.idLen)
	}

	var groups [len(fixedSizes)][]IOElement
	var nx []IOElement
	for _, e := range r.IO {
		if !fits(lay.idLen, int(e.ID)) {
			return nil, fmt.Errorf("%w: io id %d does not fit %d byte", ErrInvalidPacket, e.ID, lay.idLen)
		}
		g := -1
		for i, size := range fixedSizes {
			if len(e.Value) == size {
				g = i
			}
		}
		switch {
		case g >= 0:
			groups[g] = append(groups[g], e) //nolint:gosec // g indexes fixedSizes, which has as many entries as groups
		case len(e.Value) == 0:
			return nil, fmt.Errorf("%w: io %d has an empty value", ErrInvalidPacket, e.ID)
		case !lay.variableGroup:
			return nil, fmt.Errorf("%w: io %d value is %d bytes, %s only carries 1, 2, 4 or 8",
				ErrInvalidPacket, e.ID, len(e.Value), Codec(buf[0]))
		case len(e.Value) > math.MaxUint16:
			return nil, fmt.Errorf("%w: io %d value is %d bytes, at most %d", ErrInvalidPacket, e.ID, len(e.Value), math.MaxUint16)
		default:
			nx = append(nx, e)
		}
	}
	total := 0
	for _, g := range groups {
		if !fits(lay.countLen, len(g)) {
			return nil, fmt.Errorf("%w: %d io elements of one size, at most %d", ErrInvalidPacket, len(g), maxCount(lay.countLen))
		}
		total += len(g)
	}
	if !fits(lay.countLen, total) {
		return nil, fmt.Errorf("%w: %d io elements, at most %d", ErrInvalidPacket, total, maxCount(lay.countLen))
	}
	if !fits(lay.countLen, len(nx)) {
		return nil, fmt.Errorf("%w: %d variable-length io elements, at most %d", ErrInvalidPacket, len(nx), maxCount(lay.countLen))
	}

	buf = binary.BigEndian.AppendUint64(buf, uint64(ms))
	buf = append(buf, byte(r.Priority))
	buf, err := appendGPS(buf, r.GPS)
	if err != nil {
		return nil, err
	}
	buf = appendUint(buf, lay.idLen, int(r.EventID))
	if lay.generation {
		buf = append(buf, byte(r.Generation))
	}
	buf = appendUint(buf, lay.countLen, total)
	for _, g := range groups {
		buf = appendUint(buf, lay.countLen, len(g))
		for _, e := range g {
			buf = appendUint(buf, lay.idLen, int(e.ID))
			buf = append(buf, e.Value...)
		}
	}
	if lay.variableGroup {
		buf = appendUint(buf, lay.countLen, len(nx))
		for _, e := range nx {
			buf = appendUint(buf, lay.idLen, int(e.ID))
			buf = appendUint(buf, 2, len(e.Value))
			buf = append(buf, e.Value...)
		}
	}
	return buf, nil
}

func maxCount(width int) int {
	if width == 1 {
		return math.MaxUint8
	}
	return math.MaxUint16
}
