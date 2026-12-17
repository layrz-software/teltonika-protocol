package teltonika

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"
)

// The tests in this file build many valid packets from a fixed seed, so a
// failure is reproducible, and check Encode followed by Decode returns the
// same packet for every codec.

func randBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.UintN(256)) //nolint:gosec // 0..255
	}
	return b
}

func randGPS(r *rand.Rand) GPS {
	return GPS{
		Longitude:  float64(int32(r.Uint32())) / coordScale, //nolint:gosec // any two's complement value is valid
		Latitude:   float64(int32(r.Uint32())) / coordScale, //nolint:gosec // any two's complement value is valid
		Altitude:   int16(r.Uint32()),                       //nolint:gosec // any two's complement value is valid
		Angle:      uint16(r.Uint32()),                      //nolint:gosec // truncation is the point
		Satellites: uint8(r.Uint32()),                       //nolint:gosec // truncation is the point
		Speed:      uint16(r.Uint32()),                      //nolint:gosec // truncation is the point
	}
}

// randIO returns IO elements in wire order (1, 2, 4, 8 byte groups, then the
// variable-length group for Codec 8 Extended) with unique-looking IDs.
func randIO(r *rand.Rand, c Codec) []IOElement {
	idMax := uint(0xFFFF)
	if c == Codec8 {
		idMax = 0xFF
	}
	var io []IOElement
	for _, size := range []int{1, 2, 4, 8} {
		for range r.UintN(4) {
			io = append(io, IOElement{ID: uint16(r.UintN(idMax + 1)), Value: randBytes(r, size)}) //nolint:gosec // bounded by idMax
		}
	}
	if c == Codec8Extended {
		for range r.UintN(3) {
			// Sizes 1, 2, 4 and 8 would be written to the fixed-size groups by
			// Encode (see IOElement), so the variable group never uses them.
			n := 3 + int(r.UintN(40))
			if n == 4 || n == 8 {
				n++
			}
			io = append(io, IOElement{ID: uint16(r.UintN(0x10000)), Value: randBytes(r, n)}) //nolint:gosec // bounded
		}
	}
	return io
}

func randAVL(r *rand.Rand, c Codec) *AVLPacket {
	p := &AVLPacket{CodecID: c}
	for range 1 + r.UintN(6) {
		rec := Record{
			Timestamp: time.UnixMilli(int64(r.Uint64() >> 20)).UTC(),
			Priority:  Priority(r.UintN(3)), //nolint:gosec // 0..2
			GPS:       randGPS(r),
			IO:        randIO(r, c),
		}
		if c == Codec16 {
			rec.Generation = Generation(r.UintN(8)) //nolint:gosec // 0..7
		}
		if c == Codec8 {
			rec.EventID = uint16(r.UintN(0x100)) //nolint:gosec // bounded
		} else {
			rec.EventID = uint16(r.UintN(0x10000)) //nolint:gosec // bounded
		}
		p.Records = append(p.Records, rec)
	}
	return p
}

func randIMEI(r *rand.Rand) string {
	b := make([]byte, imeiLen)
	for i := range b {
		b[i] = '0' + byte(r.UintN(10)) //nolint:gosec // 0..9
	}
	return string(b)
}

func randGPRS(r *rand.Rand, c Codec) *GPRSPacket {
	l := layoutOf(c)
	p := &GPRSPacket{
		CodecID:  c,
		Quantity: uint8(1 + r.UintN(255)),     //nolint:gosec // 1..255
		Type:     MessageType(r.UintN(0x100)), //nolint:gosec // any byte is valid
		Payload:  randBytes(r, int(r.UintN(300))),
	}
	if l.timestamp {
		p.Timestamp = time.Unix(int64(r.Uint32()), 0).UTC()
	}
	if l.imei {
		p.IMEI = randIMEI(r)
	}
	if l.gnss {
		p.GNSS = randGPS(r)
	}
	return p
}

func TestRandomRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // deterministic test data, not for security
	for _, c := range []Codec{Codec8, Codec8Extended, Codec16} {
		t.Run(c.String(), func(t *testing.T) {
			for range 300 {
				want := randAVL(r, c)
				assertRoundTrip(t, want)
			}
		})
	}
	for _, c := range []Codec{Codec12, Codec13, Codec14, Codec15, Codec17} {
		t.Run(c.String(), func(t *testing.T) {
			for range 300 {
				want := randGPRS(r, c)
				assertRoundTrip(t, want)
			}
		})
	}
}

func assertRoundTrip(t *testing.T, want Packet) {
	t.Helper()
	frame, err := want.Encode()
	if err != nil {
		t.Fatalf("Encode(%+v): %v", want, err)
	}
	got, err := Decode(frame)
	if err != nil {
		t.Fatalf("Decode(%X): %v", frame, err)
	}
	if g, ok := got.(*GPRSPacket); ok && len(g.Payload) == 0 {
		g.Payload = want.(*GPRSPacket).Payload // nil and empty both mean no payload
		if len(g.Payload) == 0 {
			g.Payload = []byte{}
			want.(*GPRSPacket).Payload = []byte{}
		}
	}
	if p, ok := want.(*AVLPacket); ok {
		p.ApplyModel(ModelGeneric) // Decode converts the IO elements, the generated packet did not
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip changed the packet (encoded frame %X)", frame)
	}
	again, err := got.Encode()
	if err != nil || string(again) != string(frame) {
		t.Fatalf("second encode differs: %v\n got %X\nwant %X", err, again, frame)
	}
}
