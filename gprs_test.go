package teltonika

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testIMEI = "352093081452251"

// wikiVectorPackets lists the expected parse of every GPRS wiki vector.
func wikiVectorPackets() map[string]*GPRSPacket {
	return map[string]*GPRSPacket{
		"codec12_cmd":   {CodecID: Codec12, Quantity: 1, Type: TypeCommand, Payload: []byte("getinfo")},
		"codec12_resp":  {CodecID: Codec12, Quantity: 1, Type: TypeResponse, Payload: []byte("INI:2019/7/22 7:22 RTC:2019/7/22 7:53 RST:2 ERR:1 SR:0 BR:0 CF:0 FG:0 FL:0 TU:0/0 UT:0 SMS:0 NOGPS:0:30 GPS:1 SAT:0 RS:3 RF:65 SF:1 MD:0")},
		"codec12_getio": {CodecID: Codec12, Quantity: 1, Type: TypeCommand, Payload: []byte("getio")},
		"codec12_getio_resp": {
			CodecID: Codec12, Quantity: 1, Type: TypeResponse,
			Payload: []byte("DI1:1 DI2:0 DI3:0 AIN1:0 AIN2:16924 DO1:0 DO2:1"),
		},
		"codec14_cmd": {CodecID: Codec14, Quantity: 1, Type: TypeCommand, IMEI: testIMEI, Payload: []byte("getver")},
		"codec14_ack": {
			CodecID: Codec14, Quantity: 1, Type: TypeResponse, IMEI: testIMEI,
			Payload: []byte("Ver:03.18.14_04 GPS:AXN_5.10_3333 Hw:FMB120 Mod:15 IMEI:352093081452251 Init:2018-11-22 7:13 Uptime:17234 MAC:60BDD0016261 SPC:1(0) AXL:0 OBD:0 BL:1.6 BT:4"),
		},
		"codec14_nack": {CodecID: Codec14, Quantity: 1, Type: TypeNAck, IMEI: testIMEI, Payload: []byte{}},
		"codec15": {
			CodecID: Codec15, Quantity: 1, Type: 0x0B, Timestamp: time.Unix(0x654B65A4, 0).UTC(),
			IMEI: "123456789123456", Payload: []byte("Hello!\n"),
		},
		"codec17": {
			CodecID: Codec17, Quantity: 1, Type: TypeResponse, Timestamp: time.Unix(0x69089DBD, 0).UTC(),
			GNSS:    GPS{Longitude: 25.2597283, Latitude: 54.7010483, Angle: 4},
			Payload: []byte("test\r\n"),
		},
	}
}

func TestGPRSWikiVectors(t *testing.T) {
	for name, want := range wikiVectorPackets() {
		t.Run(name, func(t *testing.T) {
			frame := vector(t, name)
			got, err := Decode(frame)
			if err != nil {
				t.Fatal(err)
			}
			p, ok := got.(*GPRSPacket)
			if !ok {
				t.Fatalf("got %T, want *GPRSPacket", got)
			}
			if !reflect.DeepEqual(p, want) {
				t.Fatalf("decoded\n%+v\nwant\n%+v", p, want)
			}
			if p.Codec() != want.CodecID {
				t.Fatalf("Codec() = %v", p.Codec())
			}
			again, err := p.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again, frame) {
				t.Fatalf("re-encoded\n%X\nwant\n%X", again, frame)
			}
			// Encoding the expected struct must give the same frame.
			fromStruct, err := want.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fromStruct, frame) {
				t.Fatalf("encoded struct\n%X\nwant\n%X", fromStruct, frame)
			}
		})
	}
}

// codec13Body builds a Codec 13 body by hand from the layout. The wiki gives
// no Codec 13 vector, so this one is constructed, not a wiki vector.
func codec13Body(t *testing.T) []byte {
	t.Helper()
	return mustHex(t, "0D 01 06 00 00 00 09 65 4B 65 A4 48 65 6C 6C 6F 01")
}

func TestCodec13Constructed(t *testing.T) {
	frame, err := buildFrame(codec13Body(t))
	if err != nil {
		t.Fatal(err)
	}
	want := &GPRSPacket{
		CodecID: Codec13, Quantity: 1, Type: TypeResponse,
		Timestamp: time.Unix(0x654B65A4, 0).UTC(), Payload: []byte("Hello"),
	}
	got, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded %+v, want %+v", got, want)
	}
	again, err := want.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, frame) {
		t.Fatalf("encoded\n%X\nwant\n%X", again, frame)
	}
}

func TestGPRSEncodeFromStruct(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	tests := []struct {
		name string
		p    GPRSPacket
		body string
	}{
		{"codec12", GPRSPacket{CodecID: Codec12, Quantity: 2, Type: TypeCommand, Payload: []byte("ab")},
			"0C 02 05 00000002 6162 02"},
		{"codec12 empty payload", GPRSPacket{CodecID: Codec12, Quantity: 1, Type: TypeResponse},
			"0C 01 06 00000000 01"},
		{"codec13", GPRSPacket{CodecID: Codec13, Quantity: 1, Type: TypeResponse, Timestamp: ts, Payload: []byte("x")},
			"0D 01 06 00000005 6553F100 78 01"},
		{"codec14", GPRSPacket{CodecID: Codec14, Quantity: 1, Type: TypeNAck, IMEI: "000000000000001"},
			"0E 01 11 00000008 0000000000000001 01"},
		{"codec15", GPRSPacket{CodecID: Codec15, Quantity: 3, Type: 0x0B, Timestamp: ts, IMEI: "999999999999999", Payload: []byte("y")},
			"0F 03 0B 0000000D 6553F100 0999999999999999 79 03"},
		{"codec17", GPRSPacket{
			CodecID: Codec17, Quantity: 1, Type: TypeResponse, Timestamp: ts,
			GNSS: GPS{Longitude: -1.5, Latitude: -2.5, Altitude: -3, Angle: 359, Satellites: 7, Speed: 90}, Payload: []byte("z"),
		}, "11 01 06 00000014 6553F100 FF1B1E40 FE8287C0 FFFD 0167 07 005A 7A 01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.p
			frame, err := p.Encode()
			if err != nil {
				t.Fatal(err)
			}
			body, err := splitFrame(frame)
			if err != nil {
				t.Fatal(err)
			}
			if want := mustHex(t, tt.body); !bytes.Equal(body, want) {
				t.Fatalf("body\n%X\nwant\n%X", body, want)
			}
			back, err := Decode(frame)
			if err != nil {
				t.Fatal(err)
			}
			want := p
			if want.Quantity == 0 {
				want.Quantity = 1 // Encode treats 0 as 1
			}
			if len(want.Payload) == 0 {
				want.Payload = []byte{} // Decode returns an empty slice, not nil
			}
			if got := back.(*GPRSPacket); !reflect.DeepEqual(got, &want) {
				t.Fatalf("round trip %+v, want %+v", got, &want)
			}
		})
	}
}

func TestGPRSQuantity(t *testing.T) {
	p := &GPRSPacket{CodecID: Codec12, Type: TypeCommand, Payload: []byte("a")}
	frame, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	body, _ := splitFrame(frame)
	if body[1] != 1 || body[len(body)-1] != 1 {
		t.Fatalf("quantity 0 must encode as 1, got %d and %d", body[1], body[len(body)-1])
	}

	// Quantity 1 != Quantity 2 is accepted; Quantity 1 is kept.
	body = mustHex(t, "0C 07 05 00000001 61 09")
	f, err := buildFrame(body)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if q := got.(*GPRSPacket).Quantity; q != 7 {
		t.Fatalf("Quantity = %d, want 7", q)
	}
}

func TestGPRSDecodeAliasing(t *testing.T) {
	body := mustHex(t, "0C 01 05 00000001 61 01")
	p, err := decodeGPRS(Codec12, body)
	if err != nil {
		t.Fatal(err)
	}
	body[7] = 'z'
	if string(p.Payload) != "a" {
		t.Fatal("payload aliases the input")
	}
}

func TestGPRSDecodeErrors(t *testing.T) {
	validIMEI := "0352093081452251"
	tests := []struct {
		name  string
		codec Codec
		body  string
		want  error
	}{
		{"not gprs", Codec8, "08 01 05 00000000 01", ErrUnknownCodec},
		{"empty", Codec12, "", ErrTruncated},
		{"header only", Codec12, "0C 01 05 00000000", ErrTruncated},
		{"codec14 size below imei", Codec14, "0E 01 05 00000004 " + validIMEI[:8] + " 01", ErrBadLength},
		{"codec15 size below extra", Codec15, "0F 01 05 00000000 01", ErrBadLength},
		{"codec17 size below extra", Codec17, "11 01 05 00000012 " + strings.Repeat("00", 18) + " 01", ErrBadLength},
		{"codec13 size below timestamp", Codec13, "0D 01 05 00000003 000000 01", ErrBadLength},
		{"shorter than size", Codec12, "0C 01 05 00000005 6162 01", ErrTruncated},
		{"missing quantity 2", Codec12, "0C 01 05 00000002 6162", ErrTruncated},
		{"longer than size", Codec12, "0C 01 05 00000001 6162 01", ErrTrailingData},
		{"huge size", Codec12, "0C 01 05 FFFFFFFF 61 01", ErrTruncated},
		{"imei leading nibble", Codec14, "0E 01 05 00000008 1352093081452251 01", ErrBadIMEI},
		{"imei non-digit nibble", Codec14, "0E 01 05 00000008 035209308145225A 01", ErrBadIMEI},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := mustHex(t, tt.body)
			_, err := decodeGPRS(tt.codec, body)
			if !errors.Is(err, tt.want) || !errors.Is(err, ErrBadData) {
				t.Fatalf("decodeGPRS err = %v, want %v and ErrBadData", err, tt.want)
			}
			if len(body) >= 8 {
				frame, ferr := buildFrame(body)
				if ferr != nil {
					t.Fatal(ferr)
				}
				_, err = Decode(frame)
				if !errors.Is(err, tt.want) && tt.codec.IsGPRS() {
					t.Fatalf("Decode err = %v, want %v", err, tt.want)
				}
			}
		})
	}
}

func TestGPRSTruncatedPrefixesNeverPanic(t *testing.T) {
	names := []string{
		"codec12_cmd", "codec12_getio_resp", "codec14_cmd", "codec14_nack", "codec15", "codec17",
	}
	for _, name := range names {
		body, err := splitFrame(vector(t, name))
		if err != nil {
			t.Fatal(err)
		}
		c := Codec(body[0])
		for n := range body {
			if _, err := decodeGPRS(c, body[:n]); !errors.Is(err, ErrTruncated) {
				t.Fatalf("%s prefix %d: err = %v, want ErrTruncated", name, n, err)
			}
		}
	}
	body := codec13Body(t)
	for n := range body {
		if _, err := decodeGPRS(Codec13, body[:n]); !errors.Is(err, ErrTruncated) {
			t.Fatalf("codec13 prefix %d: err = %v, want ErrTruncated", n, err)
		}
	}
}

func TestGPRSEncodeErrors(t *testing.T) {
	ts := time.Unix(1700000000, 0).UTC()
	tooBig := time.Unix(1<<32, 0).UTC()
	before := time.Unix(-1, 0).UTC()
	g := GPS{Altitude: 1}
	tests := []struct {
		name string
		p    GPRSPacket
	}{
		{"avl codec", GPRSPacket{CodecID: Codec8}},
		{"unknown codec", GPRSPacket{CodecID: 0x99}},
		{"codec12 timestamp", GPRSPacket{CodecID: Codec12, Timestamp: ts}},
		{"codec12 imei", GPRSPacket{CodecID: Codec12, IMEI: testIMEI}},
		{"codec12 gnss", GPRSPacket{CodecID: Codec12, GNSS: g}},
		{"codec13 imei", GPRSPacket{CodecID: Codec13, Timestamp: ts, IMEI: testIMEI}},
		{"codec14 timestamp", GPRSPacket{CodecID: Codec14, Timestamp: ts, IMEI: testIMEI}},
		{"codec14 gnss", GPRSPacket{CodecID: Codec14, IMEI: testIMEI, GNSS: g}},
		{"codec15 gnss", GPRSPacket{CodecID: Codec15, Timestamp: ts, IMEI: testIMEI, GNSS: g}},
		{"codec17 imei", GPRSPacket{CodecID: Codec17, Timestamp: ts, IMEI: testIMEI}},
		{"codec13 missing timestamp", GPRSPacket{CodecID: Codec13}},
		{"codec15 missing timestamp", GPRSPacket{CodecID: Codec15, IMEI: testIMEI}},
		{"codec17 missing timestamp", GPRSPacket{CodecID: Codec17}},
		{"timestamp after 2106", GPRSPacket{CodecID: Codec13, Timestamp: tooBig}},
		{"timestamp before 1970", GPRSPacket{CodecID: Codec13, Timestamp: before}},
		{"codec14 missing imei", GPRSPacket{CodecID: Codec14}},
		{"codec14 short imei", GPRSPacket{CodecID: Codec14, IMEI: "123"}},
		{"codec15 non-digit imei", GPRSPacket{CodecID: Codec15, Timestamp: ts, IMEI: "35209308145225x"}},
		{"codec17 bad gnss", GPRSPacket{CodecID: Codec17, Timestamp: ts, GNSS: GPS{Longitude: 1e6}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.p
			if _, err := p.Encode(); !errors.Is(err, ErrInvalidPacket) {
				t.Fatalf("Encode err = %v, want ErrInvalidPacket", err)
			}
		})
	}

	// An invalid IMEI also reports the IMEI sentinel.
	p := GPRSPacket{CodecID: Codec14, IMEI: "123"}
	if _, err := p.Encode(); !errors.Is(err, ErrBadIMEI) {
		t.Fatalf("Encode err = %v, want ErrBadIMEI", err)
	}
	// A body too large for a frame is rejected by the core.
	p = GPRSPacket{CodecID: Codec12, Payload: make([]byte, DefaultMaxFrame)}
	if _, err := p.Encode(); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("Encode err = %v, want ErrInvalidPacket", err)
	}
	// The u32 limit of Size is not tested: it needs a 4 GiB payload.
}

func TestEncodeGPRSPayloadLimit(t *testing.T) {
	// The body must fit a frame of DefaultMaxFrame bytes. Codec 12 has no extra
	// fields, so the largest payload is maxBodyLen minus the 8 header bytes.
	largest := maxBodyLen - gprsMinBody
	ok := &GPRSPacket{CodecID: Codec12, Type: TypeCommand, Payload: make([]byte, largest)}
	frame, err := ok.Encode()
	if err != nil {
		t.Fatalf("largest payload: %v", err)
	}
	if len(frame) != DefaultMaxFrame {
		t.Fatalf("frame is %d bytes, want %d", len(frame), DefaultMaxFrame)
	}
	if _, err := Decode(frame); err != nil {
		t.Fatalf("largest frame does not decode: %v", err)
	}

	tooBig := &GPRSPacket{CodecID: Codec12, Type: TypeCommand, Payload: make([]byte, largest+1)}
	if _, err := tooBig.Encode(); !errors.Is(err, ErrInvalidPacket) || !errors.Is(err, ErrBadData) {
		t.Fatalf("payload one byte over: err = %v, want ErrInvalidPacket", err)
	}
	// Codec 17 carries 19 extra bytes, so its limit is lower.
	c17 := &GPRSPacket{CodecID: Codec17, Type: TypeResponse, Timestamp: time.Unix(1, 0), Payload: make([]byte, largest-19+1)}
	if _, err := c17.Encode(); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("codec 17 one byte over: err = %v", err)
	}
}
