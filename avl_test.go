package teltonika

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
	"time"
)

// io builds an IOElement from a hex value.
func io(t testing.TB, id uint16, hexValue string) IOElement {
	t.Helper()
	return IOElement{ID: id, Value: mustHex(t, hexValue)}
}

func ts(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func decodeAVLPacket(t testing.TB, frame []byte) *AVLPacket {
	t.Helper()
	p, err := Decode(frame)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	avl, ok := p.(*AVLPacket)
	if !ok {
		t.Fatalf("Decode returned %T, want *AVLPacket", p)
	}
	return avl
}

func TestAVLWikiVectors(t *testing.T) {
	tests := []struct {
		vector string
		want   AVLPacket
	}{
		{"codec8_ex1", AVLPacket{CodecID: Codec8, Records: []Record{{
			Timestamp: ts(0x0000016B40D8EA30), Priority: PriorityHigh, EventID: 1,
			IO: []IOElement{
				io(t, 0x15, "03"), io(t, 0x01, "01"),
				io(t, 0x42, "5E0F"),
				io(t, 0xF1, "0000601A"),
				io(t, 0x4E, "0000000000000000"),
			},
		}}}},
		{"codec8_ex2", AVLPacket{CodecID: Codec8, Records: []Record{{
			Timestamp: ts(0x0000016B40D9AD80), Priority: PriorityHigh, EventID: 1,
			IO: []IOElement{io(t, 0x15, "03"), io(t, 0x01, "01"), io(t, 0x42, "5E10")},
		}}}},
		{"codec8_ex3", AVLPacket{CodecID: Codec8, Records: []Record{
			{Timestamp: ts(0x0000016B40D57B48), Priority: PriorityHigh, EventID: 1, IO: []IOElement{io(t, 0x01, "00")}},
			{Timestamp: ts(0x0000016B40D5C198), Priority: PriorityHigh, EventID: 1, IO: []IOElement{io(t, 0x01, "01")}},
		}}},
		{"codec8e", AVLPacket{CodecID: Codec8Extended, Records: []Record{{
			Timestamp: ts(0x0000016B412CEE00), Priority: PriorityHigh, EventID: 1,
			IO: []IOElement{
				io(t, 0x0001, "01"),
				io(t, 0x0011, "001D"),
				io(t, 0x0010, "015E2C88"),
				io(t, 0x000B, "000000003544C87A"), io(t, 0x000E, "000000001DD7E06A"),
			},
		}}}},
		{"codec16", AVLPacket{CodecID: Codec16, Records: []Record{
			{
				Timestamp: ts(0x0000016BDBC78330), Priority: PriorityLow, EventID: 0x000B, Generation: GenerationOnChange,
				IO: []IOElement{io(t, 1, "00"), io(t, 3, "00"), io(t, 0x0B, "0027"), io(t, 0x42, "563A")},
			},
			{
				Timestamp: ts(0x0000016BDBC78718), Priority: PriorityLow, EventID: 0x000B, Generation: GenerationOnChange,
				IO: []IOElement{io(t, 1, "00"), io(t, 3, "00"), io(t, 0x0B, "0026"), io(t, 0x42, "563A")},
			},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.vector, func(t *testing.T) {
			frame := vector(t, tt.vector)
			got := decodeAVLPacket(t, frame)
			if got.Codec() != tt.want.CodecID {
				t.Errorf("Codec() = %v, want %v", got.Codec(), tt.want.CodecID)
			}
			stripMeaning(got) // these tests check the wire data; params_test.go checks the meaning
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("decoded = %+v\nwant      %+v", *got, tt.want)
			}
			for i, r := range got.Records {
				if r.Timestamp.Location() != time.UTC {
					t.Errorf("record %d timestamp not UTC", i)
				}
			}
			again, err := got.Encode()
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			if !bytes.Equal(again, frame) {
				t.Errorf("re-encoded frame differs\n got %X\nwant %X", again, frame)
			}
		})
	}
}

func TestAVLDecodeDoesNotAliasInput(t *testing.T) {
	frame := vector(t, "codec8_ex2")
	p := decodeAVLPacket(t, frame)
	before := bytes.Clone(p.Records[0].IO[0].Value)
	for i := range frame {
		frame[i] = 0xFF
	}
	if !bytes.Equal(p.Records[0].IO[0].Value, before) {
		t.Fatal("IO value aliases the input buffer")
	}
}

func TestAVLEncodeRoundTrip(t *testing.T) {
	gps := GPS{Longitude: -99.1332, Latitude: 19.4326, Altitude: -12, Angle: 359, Satellites: 11, Speed: 87}
	tests := []struct {
		name string
		pkt  AVLPacket
	}{
		{"codec8", AVLPacket{CodecID: Codec8, Records: []Record{{
			Timestamp: ts(1700000000123), Priority: PriorityPanic, GPS: gps, EventID: 0xFF,
			IO: []IOElement{
				io(t, 0xFF, "01"), io(t, 5, "AA"), io(t, 2, "0102"), io(t, 3, "01020304"), io(t, 4, "0102030405060708"),
			},
		}}}},
		{"codec8e all sizes and NX", AVLPacket{CodecID: Codec8Extended, Records: []Record{{
			Timestamp: ts(1700000000123), Priority: PriorityHigh, GPS: gps, EventID: 0xFFFF,
			IO: []IOElement{
				io(t, 0xFFFF, "01"), io(t, 2, "0102"), io(t, 3, "01020304"), io(t, 4, "0102030405060708"),
				io(t, 0x1234, "0102030405"), io(t, 0x1235, "AABBCCDDEEFF00112233"),
			},
		}}}},
		{"codec16", AVLPacket{CodecID: Codec16, Records: []Record{{
			Timestamp: ts(1700000000123), Priority: PriorityLow, GPS: gps, EventID: 0xFFFF, Generation: GenerationPeriodical,
			IO: []IOElement{io(t, 0xFFFF, "01"), io(t, 2, "0102"), io(t, 3, "01020304"), io(t, 4, "0102030405060708")},
		}}}},
		{"codec8e no io", AVLPacket{CodecID: Codec8Extended, Records: []Record{{Timestamp: ts(0)}}}},
		{"codec8 epoch", AVLPacket{CodecID: Codec8, Records: []Record{{Timestamp: ts(0)}, {Timestamp: ts(1)}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame, err := tt.pkt.Encode()
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			got := decodeAVLPacket(t, frame)
			// A nil IO slice decodes as nil, so DeepEqual is exact.
			stripMeaning(got)
			if !reflect.DeepEqual(*got, tt.pkt) {
				t.Errorf("round trip = %+v\nwant         %+v", *got, tt.pkt)
			}
			again, err := got.Encode()
			if err != nil || !bytes.Equal(again, frame) {
				t.Errorf("second Encode differs: %v", err)
			}
		})
	}
}

// TestAVLEncodeLayout pins the exact bytes of encoded records for each codec.
func TestAVLEncodeLayout(t *testing.T) {
	rec := func(c Codec, r Record) string {
		body, err := (&AVLPacket{CodecID: c, Records: []Record{r}}).encodeBody()
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	base := Record{Timestamp: ts(0), EventID: 0x0A, IO: []IOElement{io(t, 0x0B, "01"), io(t, 0x0C, "0102030405")}}
	zeroGPS := "000000000000000000000000000000"
	// Codec 8E: NX is excluded from N, and the 5-byte value lands in the NX group.
	want8E := "8E01" + "0000000000000000" + "00" + zeroGPS + "000A" + "0001" +
		"0001" + "000B01" + "0000" + "0000" + "0000" + "0001" + "000C0005" + "0102030405" + "01"
	if got := rec(Codec8Extended, base); got != string(mustHex(t, want8E)) {
		t.Errorf("8E body = %X\nwant      %X", got, mustHex(t, want8E))
	}
	// Codec 16: generation byte follows the event ID.
	r16 := Record{Timestamp: ts(0), EventID: 0x0A, Generation: GenerationOnBoth, IO: []IOElement{io(t, 0x0B, "01")}}
	want16 := "1001" + "0000000000000000" + "00" + zeroGPS + "000A" + "02" + "01" +
		"01" + "000B01" + "00" + "00" + "00" + "01"
	if got := rec(Codec16, r16); got != string(mustHex(t, want16)) {
		t.Errorf("16 body = %X\nwant      %X", got, mustHex(t, want16))
	}
}

func TestAVLDecodeSemantics(t *testing.T) {
	// Codec 8E: N may count the NX elements too; a 1-byte value read from NX is
	// regrouped by size on encode.
	zeroGPS := "000000000000000000000000000000"
	nx := func(n string) []byte {
		return mustHex(t, "8E01"+"0000000000000000"+"01"+zeroGPS+"0001"+n+
			"0000"+"0000"+"0000"+"0000"+"0001"+"00010001"+"AA"+"01")
	}
	for _, n := range []string{"0000", "0001"} {
		frame, err := buildFrame(nx(n))
		if err != nil {
			t.Fatal(err)
		}
		p := decodeAVLPacket(t, frame)
		if got := p.Records[0].IO; len(got) != 1 || got[0].ID != 1 || !bytes.Equal(got[0].Value, []byte{0xAA}) {
			t.Errorf("N=%s: IO = %+v", n, got)
		}
	}
	// N = 2 is wrong for one NX element.
	if _, err := decodeAVL(Codec8Extended, nx("0002")); !errors.Is(err, ErrCountMismatch) {
		t.Errorf("N=2: err = %v, want ErrCountMismatch", err)
	}
	// Unusual priority bytes are accepted.
	b := mustHex(t, "0801"+"0000000000000000"+"07"+zeroGPS+"00"+"00"+"00"+"00"+"00"+"00"+"01")
	p, err := decodeAVL(Codec8, b)
	if err != nil || p.Records[0].Priority != 7 {
		t.Errorf("priority 7: %+v, %v", p, err)
	}
	// A zero-length NX value is valid: a device sends one when the element has
	// nothing to report (IO 281, the fault codes, with no fault). It decodes to an
	// empty value and encodes back to the same bytes.
	z := mustHex(t, "8E01"+"0000000000000000"+"00"+zeroGPS+"0000"+"0000"+"0000"+"0000"+"0000"+"0000"+"0001"+"00010000"+"01")
	zp, err := decodeAVL(Codec8Extended, z)
	if err != nil {
		t.Fatalf("zero-length NX: %v", err)
	}
	if io := zp.Records[0].IO; len(io) != 1 || io[0].ID != 1 || len(io[0].Value) != 0 {
		t.Fatalf("zero-length NX decoded to %+v", io)
	}
	if got, err := zp.encodeBody(); err != nil || !bytes.Equal(got, z) {
		t.Errorf("zero-length NX re-encoded to %x, %v; want %x", got, err, z)
	}
}

// validBody returns the body (Codec ID to second counter) of a wiki vector.
func validBody(t *testing.T, name string) []byte {
	t.Helper()
	body, err := splitFrame(vector(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestAVLDecodeErrors(t *testing.T) {
	ex2 := validBody(t, "codec8_ex2")
	ex3 := validBody(t, "codec8_ex3")
	e8 := validBody(t, "codec8e")
	mut := func(b []byte, f func(b []byte) []byte) []byte { return f(bytes.Clone(b)) }
	// Offsets in codec8_ex2: 0 codec, 1 n1, 2..9 ts, 10 prio, 11..25 gps, 26 event,
	// 27 N, 28 n1 count, ..., last byte = second counter.
	tests := []struct {
		name  string
		codec Codec
		body  []byte
		want  error
	}{
		{"counter mismatch", Codec8, mut(ex2, func(b []byte) []byte { b[len(b)-1] = 2; return b }), ErrCountMismatch},
		{"first counter over records", Codec8, mut(ex3, func(b []byte) []byte { b[1] = 3; b[len(b)-1] = 3; return b }), ErrTruncated},
		{"first counter under records", Codec8, mut(ex3, func(b []byte) []byte { b[1] = 1; b[len(b)-1] = 1; return b }), ErrTrailingData},
		{"N mismatch codec 8", Codec8, mut(ex2, func(b []byte) []byte { b[27] = 4; return b }), ErrCountMismatch},
		{"N mismatch codec 8E", Codec8Extended, mut(e8, func(b []byte) []byte { b[28] = 9; return b }), ErrCountMismatch},
		{"trailing data", Codec8, append(bytes.Clone(ex2[:len(ex2)-1]), 0xAA, ex2[len(ex2)-1]), ErrTrailingData},
		{"zero records", Codec8, []byte{0x08, 0, 0}, ErrBadValue},
		{"empty body", Codec8, nil, ErrTruncated},
		{"codec only", Codec8, []byte{0x08}, ErrTruncated},
		{"missing second counter", Codec8, ex2[:len(ex2)-1], ErrTruncated},
		{"NX length overruns", Codec8Extended, mustHex(t, "8E01"+"0000000000000000"+"00"+"000000000000000000000000000000"+
			"0001"+"0000"+"0000"+"0000"+"0000"+"0000"+"0001"+"0001FFFF"+"AA"+"01"), ErrTruncated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := decodeAVL(tt.codec, tt.body)
			if p != nil || !errors.Is(err, tt.want) || !errors.Is(err, ErrBadData) {
				t.Fatalf("decodeAVL = %v, %v; want %v and ErrBadData", p, err, tt.want)
			}
		})
	}
}

// TestAVLDecodeAllPrefixes truncates every valid body at every length: it must
// fail cleanly (a sentinel matching ErrBadData), never panic.
func TestAVLDecodeAllPrefixes(t *testing.T) {
	for _, name := range []string{"codec8_ex1", "codec8_ex3", "codec8e", "codec16"} {
		t.Run(name, func(t *testing.T) {
			body := validBody(t, name)
			c := Codec(body[0])
			for n := 0; n < len(body); n++ {
				p, err := decodeAVL(c, body[:n])
				if p != nil || !errors.Is(err, ErrBadData) {
					t.Fatalf("prefix %d/%d: got %v, %v", n, len(body), p, err)
				}
				// The same prefix wrapped in a valid frame fails through the public API.
				if n == 0 {
					continue
				}
				frame, err := buildFrame(body[:n])
				if err != nil {
					continue // body too short for a frame
				}
				if _, err := Decode(frame); !errors.Is(err, ErrBadData) {
					t.Fatalf("Decode prefix %d: err = %v", n, err)
				}
			}
			if _, err := decodeAVL(c, body); err != nil {
				t.Fatalf("full body: %v", err)
			}
		})
	}
}

func TestAVLEncodeErrors(t *testing.T) {
	r := Record{Timestamp: ts(1000)}
	many := func(n int) []Record {
		rs := make([]Record, n)
		for i := range rs {
			rs[i] = r
		}
		return rs
	}
	ios := func(n int, id uint16, size int) []IOElement {
		out := make([]IOElement, n)
		for i := range out {
			out[i] = IOElement{ID: id, Value: make([]byte, size)}
		}
		return out
	}
	withIO := func(io ...IOElement) []Record { return []Record{{Timestamp: ts(1000), IO: io}} }
	tests := []struct {
		name string
		pkt  AVLPacket
	}{
		{"no records", AVLPacket{CodecID: Codec8}},
		{"256 records", AVLPacket{CodecID: Codec8, Records: many(256)}},
		{"non AVL codec", AVLPacket{CodecID: Codec12, Records: many(1)}},
		{"unknown codec", AVLPacket{CodecID: 0x99, Records: many(1)}},
		{"codec 8 event overflow", AVLPacket{CodecID: Codec8, Records: []Record{{Timestamp: ts(1), EventID: 256}}}},
		{"codec 8 io id overflow", AVLPacket{CodecID: Codec8, Records: withIO(IOElement{ID: 256, Value: []byte{1}})}},
		{"generation on codec 8", AVLPacket{CodecID: Codec8, Records: []Record{{Timestamp: ts(1), Generation: 1}}}},
		{"generation on codec 8E", AVLPacket{CodecID: Codec8Extended, Records: []Record{{Timestamp: ts(1), Generation: 1}}}},
		{"codec 8 bad value length", AVLPacket{CodecID: Codec8, Records: withIO(IOElement{ID: 1, Value: []byte{1, 2, 3}})}},
		{"codec 16 bad value length", AVLPacket{CodecID: Codec16, Records: withIO(IOElement{ID: 1, Value: []byte{1, 2, 3}})}},
		// Codec 8 and 16 carry only 1, 2, 4 and 8 bytes: they cannot hold an empty value.
		{"codec 8 zero length value", AVLPacket{CodecID: Codec8, Records: withIO(IOElement{ID: 1})}},
		{"codec 16 zero length value", AVLPacket{CodecID: Codec16, Records: withIO(IOElement{ID: 1})}},
		{"negative timestamp", AVLPacket{CodecID: Codec8, Records: []Record{{Timestamp: ts(-1)}}}},
		{"zero time", AVLPacket{CodecID: Codec8, Records: []Record{{}}}},
		{"codec 8 group overflow", AVLPacket{CodecID: Codec8, Records: withIO(ios(256, 1, 1)...)}},
		{"codec 16 group overflow", AVLPacket{CodecID: Codec16, Records: withIO(ios(256, 1, 8)...)}},
		{"codec 8E group overflow", AVLPacket{CodecID: Codec8Extended, Records: withIO(ios(65536, 1, 2)...)}},
		{"codec 8E N overflow", AVLPacket{CodecID: Codec8Extended, Records: withIO(append(ios(32768, 1, 2), ios(32768, 2, 4)...)...)}},
		{"codec 8E NX count overflow", AVLPacket{CodecID: Codec8Extended, Records: withIO(ios(65536, 1, 3)...)}},
		{"codec 8E NX value too long", AVLPacket{CodecID: Codec8Extended, Records: withIO(IOElement{ID: 1, Value: make([]byte, 65536)})}},
		{"codec 16 N overflow", AVLPacket{CodecID: Codec16, Records: withIO(append(append(
			ios(255, 1, 1), ios(255, 2, 2)...), ios(255, 3, 4)...)...)}},
		{"bad gps", AVLPacket{CodecID: Codec8, Records: []Record{{Timestamp: ts(1), GPS: GPS{Longitude: 1e6}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame, err := tt.pkt.Encode()
			if frame != nil || !errors.Is(err, ErrInvalidPacket) || !errors.Is(err, ErrBadData) {
				t.Fatalf("Encode = %d bytes, %v; want ErrInvalidPacket", len(frame), err)
			}
		})
	}
}

// TestAVLDecodeNXPrefixesAndCodec covers truncation inside the NX group and a
// non-AVL codec handed to decodeAVL.
func TestAVLDecodeNXPrefixesAndCodec(t *testing.T) {
	pkt := AVLPacket{CodecID: Codec8Extended, Records: []Record{{
		Timestamp: ts(5), IO: []IOElement{io(t, 7, "0102030405")},
	}}}
	body, err := pkt.encodeBody()
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(body); n++ {
		if p, err := decodeAVL(Codec8Extended, body[:n]); p != nil || !errors.Is(err, ErrBadData) {
			t.Fatalf("prefix %d: got %v, %v", n, p, err)
		}
	}
	if _, err := decodeAVL(Codec8Extended, body); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeAVL(Codec12, body); !errors.Is(err, ErrUnknownCodec) || !errors.Is(err, ErrBadData) {
		t.Fatalf("Codec12: err = %v, want ErrUnknownCodec", err)
	}
}
