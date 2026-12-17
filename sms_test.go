package teltonika

import (
	"bytes"
	"encoding/hex"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestAVLSMSRoundTrip(t *testing.T) {
	v := vectors(t)
	for _, name := range []string{"codec8_ex1", "codec8e", "codec16"} {
		t.Run(name, func(t *testing.T) {
			tcp, err := Decode(v[name])
			if err != nil {
				t.Fatal(err)
			}
			want := AVLSMS{AVL: tcp.(*AVLPacket), IMEI: "352093086403655"}
			tpud, err := EncodeAVLSMS(want)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := splitFrame(v[name])
			if !bytes.Equal(tpud[:len(body)], body) || len(tpud) != len(body)+8 {
				t.Fatalf("tp-ud is not array + imei: %X", tpud)
			}
			// The IMEI is the big-endian integer 352093086403655 = 0x0001403A0F57CC47.
			if got := hex.EncodeToString(tpud[len(body):]); got != "0001403a0f57cc47" {
				t.Fatalf("imei bytes %s", got)
			}
			got, err := DecodeAVLSMS(tpud)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestAVLSMSLeadingZeroIMEI(t *testing.T) {
	tcp, _ := Decode(vectors(t)["codec8_ex2"])
	tpud, err := EncodeAVLSMS(AVLSMS{AVL: tcp.(*AVLPacket), IMEI: "000000000000042"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(tpud, []byte{0, 0, 0, 0, 0, 0, 0, 42}) {
		t.Fatalf("suffix of %X", tpud)
	}
	got, err := DecodeAVLSMS(tpud, WithModel(ModelFMC640))
	if err != nil || got.IMEI != "000000000000042" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestDecodeAVLSMSErrors(t *testing.T) {
	tcp, _ := Decode(vectors(t)["codec8_ex2"])
	good, err := EncodeAVLSMS(AVLSMS{AVL: tcp.(*AVLPacket), IMEI: "352093086403655"})
	if err != nil {
		t.Fatal(err)
	}
	huge := append(append([]byte(nil), good[:len(good)-8]...), 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF)
	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"empty", nil, ErrTruncated},
		{"only imei", make([]byte, 8), ErrTruncated},
		{"imei too many digits", huge, ErrBadIMEI},
		{"not avl", append([]byte{0x0C}, good[1:]...), ErrUnknownCodec},
		{"truncated array", append(append([]byte(nil), good[:10]...), good[len(good)-8:]...), ErrTruncated},
		{"trailing", append(append([]byte(nil), good[:len(good)-8]...), append([]byte{1}, good[len(good)-8:]...)...), ErrTrailingData},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DecodeAVLSMS(tt.in); !errors.Is(err, tt.want) || !errors.Is(err, ErrBadData) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestEncodeAVLSMSErrors(t *testing.T) {
	tcp, _ := Decode(vectors(t)["codec8_ex2"])
	a := tcp.(*AVLPacket)
	for name, s := range map[string]AVLSMS{
		"no avl":   {IMEI: "352093086403655"},
		"bad imei": {AVL: a, IMEI: "35209"},
		"bad avl":  {AVL: &AVLPacket{CodecID: Codec12}, IMEI: "352093086403655"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := EncodeAVLSMS(s); !errors.Is(err, ErrInvalidPacket) {
				t.Fatalf("err = %v, want ErrInvalidPacket", err)
			}
		})
	}
}

// positionSMSVector was packed LSB first by an independent script (constructed,
// not a wiki vector): timestamp 752760000 s (2023-11-08 10:00 UTC), four
// elements (absolute 1500000/700000 at 60 km/h; differential +100/-50 at 75;
// invalid; differential -8192/+8191 at 0) and IMEI 352093086403655.
const positionSMSVector = "04C034DE2C20818D5B3057E579F38B0197FCFF03000047CC570F3A400100"

func TestDecodePositionSMS(t *testing.T) {
	b, _ := hex.DecodeString(positionSMSVector)
	s, err := DecodePositionSMS(b)
	if err != nil {
		t.Fatal(err)
	}
	// 752760000 s after 1999-12-31 22:00 UTC (2023-11-08 12:00 EET).
	wantTS := time.Date(2023, 11, 8, 10, 0, 0, 0, time.UTC)
	if !s.Timestamp.Equal(wantTS) || s.IMEI != "352093086403655" || len(s.Elements) != 4 {
		t.Fatalf("got %+v", s)
	}
	type raw struct {
		valid, diff bool
		lon, lat    uint32
		speed       uint8
	}
	want := []raw{
		{true, false, 1500000, 700000, 60},
		{true, true, 1500100, 699950, 75},
		{false, false, 0, 0, 0},
		{true, true, 1491908, 708141, 0},
	}
	for i, e := range s.Elements {
		got := raw{e.Valid, e.Differential, e.RawLongitude, e.RawLatitude, e.Speed}
		if got != want[i] {
			t.Errorf("element %d = %+v, want %+v", i, got, want[i])
		}
		if wantT := wantTS.Add(time.Duration(i) * time.Hour); !e.Time.Equal(wantT) {
			t.Errorf("element %d time = %v, want %v", i, e.Time, wantT)
		}
	}
	e := s.Elements[0]
	if d := e.Longitude - (1500000.0*360/2097151 - 180); d > 1e-9 || d < -1e-9 {
		t.Errorf("longitude = %v", e.Longitude)
	}
	if d := e.Latitude - (700000.0*180/1048575 - 90); d > 1e-9 || d < -1e-9 {
		t.Errorf("latitude = %v", e.Latitude)
	}
	again, err := EncodePositionSMS(s)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("EncodePositionSMS = %X, %v\nwant %X", again, err, b)
	}
}

func TestPositionSMSEpochIsEET(t *testing.T) {
	// 0 seconds is 2000-01-01 00:00 at UTC+2, that is 1999-12-31 22:00 UTC.
	hdr := []byte{4, 0, 0, 0, 0, 0}
	s, err := DecodePositionSMS(append(hdr, make([]byte, 8)...))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(1999, 12, 31, 22, 0, 0, 0, time.UTC); !s.Timestamp.Equal(want) || s.IMEI != "000000000000000" {
		t.Fatalf("got %+v", s)
	}
	eet := time.FixedZone("EET", 2*3600)
	if !s.Timestamp.Equal(time.Date(2000, 1, 1, 0, 0, 0, 0, eet)) {
		t.Fatal("epoch is not 2000-01-01 00:00 UTC+2")
	}
}

func TestPositionSMSRoundTrip(t *testing.T) {
	e1, err := NewPositionElement(-99.1332, 19.4326, 42)
	if err != nil {
		t.Fatal(err)
	}
	e2 := e1
	e2.Differential = true
	e2.RawLongitude += 1000
	e2.RawLatitude -= 1000
	e2.setDegrees()
	e3 := PositionElement{Valid: true, Differential: true, RawLongitude: e2.RawLongitude - 8192, RawLatitude: e2.RawLatitude + 8191}
	first, err := NewPositionElement(180, 90, 255) // maximum raw values
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]PositionElement{
		"no elements":      nil,
		"absolute":         {e1},
		"differential":     {e1, e2, {}, e3},
		"invalid first":    {{}, e1},
		"diff after start": {{Valid: true, Differential: true, RawLongitude: 8191, RawLatitude: 8191}},
		"extremes":         {first},
		"31 elements":      repeatElement(e1, 31),
	}
	ts := time.Date(2024, 2, 29, 12, 34, 56, 0, time.UTC)
	for name, els := range cases {
		t.Run(name, func(t *testing.T) {
			b, err := EncodePositionSMS(PositionSMS{Timestamp: ts, Elements: els, IMEI: "352093086403655"})
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodePositionSMS(b)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Timestamp.Equal(ts) || got.IMEI != "352093086403655" || len(got.Elements) != len(els) {
				t.Fatalf("got %+v", got)
			}
			for i, e := range els {
				g := got.Elements[i]
				if g.Valid != e.Valid || g.Differential != e.Differential || g.RawLongitude != e.RawLongitude ||
					g.RawLatitude != e.RawLatitude || g.Speed != e.Speed {
					t.Errorf("element %d = %+v, want %+v", i, g, e)
				}
			}
			again, err := EncodePositionSMS(got)
			if err != nil || !bytes.Equal(again, b) {
				t.Fatalf("second encode differs: %v", err)
			}
		})
	}
}

func repeatElement(e PositionElement, n int) []PositionElement {
	out := make([]PositionElement, n)
	for i := range out {
		out[i] = e
	}
	return out
}

func TestNewPositionElementDegrees(t *testing.T) {
	e, err := NewPositionElement(-99.1332, 19.4326, 7)
	if err != nil {
		t.Fatal(err)
	}
	// One raw step is 360/2^21 = 0.00017 degrees of longitude.
	if d := e.Longitude + 99.1332; d > 0.0002 || d < -0.0002 {
		t.Errorf("longitude %v", e.Longitude)
	}
	if d := e.Latitude - 19.4326; d > 0.0002 || d < -0.0002 {
		t.Errorf("latitude %v", e.Latitude)
	}
	for _, c := range [][2]float64{{181, 0}, {0, 91}, {-181, 0}, {0, -91}} {
		if _, err := NewPositionElement(c[0], c[1], 0); !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("%v: err = %v", c, err)
		}
	}
}

func TestDecodePositionSMSErrors(t *testing.T) {
	good, _ := hex.DecodeString(positionSMSVector)
	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"empty", nil, ErrTruncated},
		{"short header", good[:5], ErrTruncated},
		{"wrong codec", append([]byte{8}, good[1:]...), ErrUnknownCodec},
		{"cut in elements", good[:9], ErrTruncated},
		{"cut in element 0", good[:7], ErrTruncated},
		{"no imei", good[:len(good)-8], ErrTruncated},
		{"short imei", good[:len(good)-1], ErrTruncated},
		{"trailing", append(append([]byte(nil), good...), 0), ErrTrailingData},
		{"imei too long", append(append([]byte(nil), good[:len(good)-8]...), 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF), ErrBadIMEI},
		// One differential element from prev = 0 with LongitudeDiff = 0: the longitude
		// would be 8191 - 0 + 0, fine; with diff 16383 it goes below zero.
		{"differential below zero", packBits(t, 1, 1, 16383, 0), ErrBadValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := DecodePositionSMS(tt.in); !errors.Is(err, tt.want) || !errors.Is(err, ErrBadData) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// packBits builds a Codec 4 message with one element made of the bit fields
// valid, differential, longitude diff and latitude diff (14 bits each), a zero
// speed, and a zero IMEI.
func packBits(t *testing.T, valid, diff, dLon, dLat uint64) []byte {
	t.Helper()
	w := &bitWriter{}
	w.write(4, 8)
	w.write(0, 35)
	w.write(1, 5)
	w.write(valid, 1)
	w.write(diff, 1)
	w.write(dLon, 14)
	w.write(dLat, 14)
	w.write(0, 8)
	return append(w.b, make([]byte, 8)...)
}

func TestEncodePositionSMSErrors(t *testing.T) {
	ts := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	imei := "352093086403655"
	ok := PositionElement{Valid: true, RawLongitude: 5, RawLatitude: 5}
	tests := []struct {
		name string
		s    PositionSMS
	}{
		{"bad imei", PositionSMS{Timestamp: ts, IMEI: "1"}},
		{"too many", PositionSMS{Timestamp: ts, IMEI: imei, Elements: repeatElement(ok, 32)}},
		{"before epoch", PositionSMS{Timestamp: time.Date(1999, 12, 31, 21, 59, 59, 0, time.UTC), IMEI: imei}},
		{"after range", PositionSMS{Timestamp: time.Unix(positionSMSEpochUnix+1<<35, 0), IMEI: imei}},
		{"raw lon", PositionSMS{Timestamp: ts, IMEI: imei, Elements: []PositionElement{{Valid: true, RawLongitude: 1 << 21}}}},
		{"raw lat", PositionSMS{Timestamp: ts, IMEI: imei, Elements: []PositionElement{{Valid: true, RawLatitude: 1 << 20}}}},
		{"diff too far", PositionSMS{Timestamp: ts, IMEI: imei, Elements: []PositionElement{
			{Valid: true, Differential: true, RawLongitude: 9000, RawLatitude: 0}}}},
		{"diff too far negative", PositionSMS{Timestamp: ts, IMEI: imei, Elements: []PositionElement{
			ok, {Valid: true, Differential: true, RawLongitude: 5 + 8192, RawLatitude: 5}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := EncodePositionSMS(tt.s); !errors.Is(err, ErrInvalidPacket) {
				t.Fatalf("err = %v, want ErrInvalidPacket", err)
			}
		})
	}
}

func TestPositionSMSTruncatesSubSeconds(t *testing.T) {
	ts := time.Date(2024, 1, 1, 0, 0, 0, 900_000_000, time.UTC)
	b, err := EncodePositionSMS(PositionSMS{Timestamp: ts, IMEI: "352093086403655"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := DecodePositionSMS(b)
	if !got.Timestamp.Equal(ts.Truncate(time.Second)) {
		t.Fatalf("got %v", got.Timestamp)
	}
}

func TestConstructedVectors(t *testing.T) {
	for name, frame := range loadHexFile(t, "testdata/constructed_vectors.hex") {
		p, err := Decode(frame)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out, err := p.Encode()
		if err != nil || !bytes.Equal(out, frame) {
			t.Fatalf("%s: re-encode = %X, %v", name, out, err)
		}
	}
}

func TestPositionSMSMaxTimestamp(t *testing.T) {
	last := time.Unix(positionSMSEpochUnix+1<<35-1, 0).UTC()
	b, err := EncodePositionSMS(PositionSMS{Timestamp: last, IMEI: "352093086403655"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePositionSMS(b)
	if err != nil || !got.Timestamp.Equal(last) {
		t.Fatalf("got %v, %v, want %v", got.Timestamp, err, last)
	}
}
