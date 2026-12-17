package teltonika

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"
)

// Codec 4 ("24 position") SMS layout constants.
const (
	// PositionSMSCodecID is the codec identifier of the bit-packed 24-position
	// SMS format.
	PositionSMSCodecID = 4

	posTimestampBits = 35
	posCountBits     = 5
	posDiffBits      = 14
	posLonBits       = 21
	posLatBits       = 20
	posSpeedBits     = 8
	// maxPositionElements is the largest value of the 5-bit element count.
	maxPositionElements = 1<<posCountBits - 1
	// posDiffBias is 2^13 - 1, the offset of a differential coordinate.
	posDiffBias = 1<<(posDiffBits-1) - 1
	maxRawLon   = 1<<posLonBits - 1
	maxRawLat   = 1<<posLatBits - 1
)

// positionSMSEpoch is 2000-01-01 00:00 EET. EET is read as the fixed offset
// UTC+2 all year, with no daylight saving time (see PositionSMS), so the epoch
// is 1999-12-31 22:00 UTC.
var positionSMSEpoch = time.Date(1999, 12, 31, 22, 0, 0, 0, time.UTC)

// positionSMSEpochUnix is positionSMSEpoch in Unix seconds. Offsets are added
// in seconds, not as a time.Duration, because 2^35 seconds overflow one.
var positionSMSEpochUnix = positionSMSEpoch.Unix()

// PositionElement is one GPS data element of a PositionSMS.
//
// Longitude and latitude travel as unsigned integers: RawLongitude (21 bits)
// and RawLatitude (20 bits), converted to degrees with
//
//	Longitude = RawLongitude * 360 / (2^21 - 1) - 180
//	Latitude  = RawLatitude  * 180 / (2^20 - 1) - 90
//
// Decode fills every field. Encode reads Valid, Differential, RawLongitude,
// RawLatitude and Speed only: the raw integers, not the degrees, are the source
// of truth so a decoded message encodes back to the same bytes.
type PositionElement struct {
	// Valid is false for an element the device could not fill (no GPS fix).
	// It takes one bit on the wire, and the other fields are then zero.
	Valid bool
	// Differential says the coordinates travel as 14-bit differences from the
	// previous valid element of the message instead of absolute values.
	Differential bool
	// RawLongitude and RawLatitude are the absolute coordinates (21 and 20 bits).
	RawLongitude uint32
	RawLatitude  uint32
	// Longitude and Latitude are the coordinates in decimal degrees (decoded).
	Longitude float64
	Latitude  float64
	// Speed is in km/h.
	Speed uint8
	// Time is the message timestamp plus one hour per element index (decoded).
	Time time.Time
}

// NewPositionElement returns a valid, absolute element for the given degrees
// and speed. The coordinates are rounded to the nearest raw value. It fails
// with an error wrapping ErrInvalidPacket when they are outside
// -180..180 and -90..90.
func NewPositionElement(longitude, latitude float64, speed uint8) (PositionElement, error) {
	if !(longitude >= -180 && longitude <= 180) || !(latitude >= -90 && latitude <= 90) {
		return PositionElement{}, fmt.Errorf("%w: position %v, %v is out of range", ErrInvalidPacket, longitude, latitude)
	}
	e := PositionElement{
		Valid:        true,
		RawLongitude: uint32(math.Round((longitude + 180) * maxRawLon / 360)),
		RawLatitude:  uint32(math.Round((latitude + 90) * maxRawLat / 180)),
		Speed:        speed,
	}
	e.setDegrees()
	return e, nil
}

// setDegrees fills Longitude and Latitude from the raw integers.
func (e *PositionElement) setDegrees() {
	e.Longitude = float64(e.RawLongitude)*360/maxRawLon - 180
	e.Latitude = float64(e.RawLatitude)*180/maxRawLat - 90
}

// PositionSMS is a Codec 4 "24 position" SMS: a bit-packed message that carries
// up to 31 hourly positions of a device.
//
// Bits are numbered from the least significant bit of the first byte, and a
// field's own least significant bit comes first, so every multi-bit field is
// read little-endian across the byte stream:
//
//	CodecID:8 (4) Timestamp:35 ElementCount:5 element* padding IMEI:64
//
// The codec, timestamp and count fill exactly 6 bytes. Elements follow
// back to back, the stream is padded with zero bits to a whole byte and the
// IMEI closes the message as 8 bytes. An element is
//
//	Valid:1  [ Differential:1  (LongitudeDiff:14 LatitudeDiff:14 | Longitude:21 Latitude:20)  Speed:8 ]
//
// and a message with Valid = 0 ends there: an invalid element is one bit.
// A differential element gives RawLongitude = prev - LongitudeDiff + 2^13 - 1
// (and the same for latitude), where prev is the raw coordinate of the previous
// valid element, 0 when there is none.
//
// Timestamp counts seconds since 2000-01-01 00:00 EET. EET is taken as the fixed
// offset UTC+2 all year round, with no daylight saving time, so the epoch is
// 1999-12-31 22:00 UTC; Timestamp is returned in UTC. The time of element i is
// Timestamp + i hours.
//
// Two points are not spelled out by the sources and are assumptions: the 64-bit
// IMEI follows the same little-endian bit order as every other field, and the
// padding bits are ignored on decode and written as zero.
type PositionSMS struct {
	// Timestamp is the time of the first element, with a precision of one second
	// (Encode truncates sub-second parts).
	Timestamp time.Time
	// Elements holds up to 31 elements, one per hour.
	Elements []PositionElement
	// IMEI is the 15 decimal digits of the device, zero padded.
	IMEI string
}

// bitReader reads fields LSB first from a byte slice.
type bitReader struct {
	b   []byte
	pos int // bit offset
}

// read returns the next n (at most 64) bits as an integer, the first bit being
// the least significant, or ErrTruncated.
func (r *bitReader) read(n int, what string) (uint64, error) {
	if r.pos+n > 8*len(r.b) {
		return 0, fmt.Errorf("%w: %s needs %d bits at bit %d, %d left", ErrTruncated, what, n, r.pos, 8*len(r.b)-r.pos)
	}
	var v uint64
	for i := range n {
		bit := uint64(r.b[r.pos>>3]>>(r.pos&7)) & 1
		v |= bit << i
		r.pos++
	}
	return v, nil
}

// bitWriter writes fields LSB first.
type bitWriter struct {
	b   []byte
	pos int
}

// write appends the low n bits of v, least significant bit first.
func (w *bitWriter) write(v uint64, n int) {
	for i := range n {
		if w.pos&7 == 0 {
			w.b = append(w.b, 0)
		}
		w.b[w.pos>>3] |= byte(v>>i&1) << (w.pos & 7)
		w.pos++
	}
}

// DecodePositionSMS decodes the TP-UD of a Codec 4 SMS. Every error wraps
// ErrBadData.
func DecodePositionSMS(tpud []byte) (PositionSMS, error) {
	var s PositionSMS
	r := &bitReader{b: tpud}
	codec, err := r.read(8, "codec id")
	if err != nil {
		return s, err
	}
	if codec != PositionSMSCodecID {
		return s, fmt.Errorf("%w: 0x%02X is not the 24 position SMS codec", ErrUnknownCodec, codec)
	}
	ts, err := r.read(posTimestampBits, "timestamp")
	if err != nil {
		return s, err
	}
	count, err := r.read(posCountBits, "element count")
	if err != nil {
		return s, err
	}
	s.Timestamp = time.Unix(positionSMSEpochUnix+int64(ts), 0).UTC() //nolint:gosec // 35 bits fit an int64
	var prevLon, prevLat int64
	for i := range int(count) { //nolint:gosec // 5 bits
		e, err := decodePositionElement(r, prevLon, prevLat)
		if err != nil {
			return s, fmt.Errorf("element %d: %w", i, err)
		}
		e.Time = s.Timestamp.Add(time.Duration(i) * time.Hour)
		if e.Valid {
			prevLon, prevLat = int64(e.RawLongitude), int64(e.RawLatitude)
		}
		s.Elements = append(s.Elements, e)
	}
	rest := tpud[(r.pos+7)/8:]
	switch {
	case len(rest) < smsIMEILen:
		return s, fmt.Errorf("%w: %d IMEI bytes, want %d", ErrTruncated, len(rest), smsIMEILen)
	case len(rest) > smsIMEILen:
		return s, fmt.Errorf("%w: %d bytes after the IMEI", ErrTrailingData, len(rest)-smsIMEILen)
	}
	n := binary.LittleEndian.Uint64(rest)
	if n > maxSMSIMEI {
		return s, fmt.Errorf("%w: IMEI %d has more than %d digits", ErrBadIMEI, n, imeiLen)
	}
	s.IMEI = fmt.Sprintf("%0*d", imeiLen, n)
	return s, nil
}

// decodePositionElement reads one element given the raw coordinates of the
// previous valid one.
func decodePositionElement(r *bitReader, prevLon, prevLat int64) (PositionElement, error) {
	var e PositionElement
	valid, err := r.read(1, "valid bit")
	if err != nil || valid == 0 {
		return e, err
	}
	e.Valid = true
	diff, err := r.read(1, "differential bit")
	if err != nil {
		return e, err
	}
	e.Differential = diff == 1
	if e.Differential {
		dLon, err := r.read(posDiffBits, "longitude difference")
		if err != nil {
			return e, err
		}
		dLat, err := r.read(posDiffBits, "latitude difference")
		if err != nil {
			return e, err
		}
		lon := prevLon - int64(dLon) + posDiffBias //nolint:gosec // 14 bits
		lat := prevLat - int64(dLat) + posDiffBias //nolint:gosec // 14 bits
		if lon < 0 || lon > maxRawLon || lat < 0 || lat > maxRawLat {
			return e, fmt.Errorf("%w: differential position leaves the coordinate range", ErrBadValue)
		}
		e.RawLongitude, e.RawLatitude = uint32(lon), uint32(lat)
	} else {
		lon, err := r.read(posLonBits, "longitude")
		if err != nil {
			return e, err
		}
		lat, err := r.read(posLatBits, "latitude")
		if err != nil {
			return e, err
		}
		e.RawLongitude, e.RawLatitude = uint32(lon), uint32(lat) //nolint:gosec // 21 and 20 bits
	}
	speed, err := r.read(posSpeedBits, "speed")
	if err != nil {
		return e, err
	}
	e.Speed = uint8(speed) //nolint:gosec // 8 bits
	e.setDegrees()
	return e, nil
}

// EncodePositionSMS serializes s into the TP-UD of a Codec 4 SMS. It fails with
// an error wrapping ErrInvalidPacket when the timestamp is outside the 35-bit
// range from 2000-01-01 00:00 EET, there are more than 31 elements, a raw
// coordinate does not fit, a differential element does not fit 14 bits, or the
// IMEI is not 15 digits.
func EncodePositionSMS(s PositionSMS) ([]byte, error) {
	if err := checkIMEI(s.IMEI); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPacket, err)
	}
	if len(s.Elements) > maxPositionElements {
		return nil, fmt.Errorf("%w: %d elements, at most %d", ErrInvalidPacket, len(s.Elements), maxPositionElements)
	}
	secs := s.Timestamp.Unix() - positionSMSEpochUnix
	if secs < 0 || secs >= 1<<posTimestampBits {
		return nil, fmt.Errorf("%w: timestamp %v is outside the 35-bit range from 2000-01-01 00:00 EET", ErrInvalidPacket, s.Timestamp)
	}
	w := &bitWriter{b: make([]byte, 0, 6+len(s.Elements)*5+smsIMEILen)}
	w.write(PositionSMSCodecID, 8)
	w.write(uint64(secs), posTimestampBits)
	w.write(uint64(len(s.Elements)), posCountBits)
	var prevLon, prevLat int64
	for i, e := range s.Elements {
		if err := appendPositionElement(w, e, prevLon, prevLat); err != nil {
			return nil, fmt.Errorf("element %d: %w", i, err)
		}
		if e.Valid {
			prevLon, prevLat = int64(e.RawLongitude), int64(e.RawLatitude)
		}
	}
	var n uint64
	for i := range len(s.IMEI) { // checkIMEI guarantees 15 digits
		n = n*10 + uint64(s.IMEI[i]-'0')
	}
	return binary.LittleEndian.AppendUint64(w.b, n), nil
}

// appendPositionElement writes one element given the raw coordinates of the
// previous valid one.
func appendPositionElement(w *bitWriter, e PositionElement, prevLon, prevLat int64) error {
	if !e.Valid {
		w.write(0, 1)
		return nil
	}
	if e.RawLongitude > maxRawLon || e.RawLatitude > maxRawLat {
		return fmt.Errorf("%w: raw position %d, %d does not fit 21 and 20 bits", ErrInvalidPacket, e.RawLongitude, e.RawLatitude)
	}
	if !e.Differential {
		w.write(1, 1)
		w.write(0, 1)
		w.write(uint64(e.RawLongitude), posLonBits)
		w.write(uint64(e.RawLatitude), posLatBits)
		w.write(uint64(e.Speed), posSpeedBits)
		return nil
	}
	dLon := prevLon - int64(e.RawLongitude) + posDiffBias
	dLat := prevLat - int64(e.RawLatitude) + posDiffBias
	const maxDiff = 1<<posDiffBits - 1
	if dLon < 0 || dLon > maxDiff || dLat < 0 || dLat > maxDiff {
		return fmt.Errorf("%w: position is too far from the previous one for a differential element", ErrInvalidPacket)
	}
	w.write(1, 1)
	w.write(1, 1)
	w.write(uint64(dLon), posDiffBits)
	w.write(uint64(dLat), posDiffBits)
	w.write(uint64(e.Speed), posSpeedBits)
	return nil
}
