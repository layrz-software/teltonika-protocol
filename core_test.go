package teltonika

import (
	"bufio"
	"bytes"
	"errors"
	"testing"
)

func TestCRC16(t *testing.T) {
	// getio command from the wiki: CRC over Codec ID .. second quantity.
	got := CRC16(mustHex(t, "0C 01 05 00 00 00 05 67 65 74 69 6F 01"))
	if got != 0x00CB {
		t.Fatalf("CRC16 = 0x%04X, want 0x00CB", got)
	}
	if CRC16(nil) != 0 {
		t.Fatal("CRC16 of nothing must be 0")
	}
}

func TestWikiVectorsHaveValidFraming(t *testing.T) {
	vs := vectors(t)
	if len(vs) != 14 {
		t.Fatalf("got %d vectors, want 14", len(vs))
	}
	for name, frame := range vs {
		body, err := splitFrame(frame)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		again, err := buildFrame(body)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(again, frame) {
			t.Errorf("%s: buildFrame(splitFrame(x)) != x", name)
		}
	}
}

func TestSplitFrameErrors(t *testing.T) {
	good := vector(t, "codec12_getio")
	mutate := func(f func(b []byte) []byte) []byte { return f(bytes.Clone(good)) }

	tests := []struct {
		name  string
		frame []byte
		want  error
	}{
		{"short header", good[:5], ErrTruncated},
		{"empty", nil, ErrTruncated},
		{"bad preamble", mutate(func(b []byte) []byte { b[1] = 1; return b }), ErrBadPreamble},
		{"length too small", mutate(func(b []byte) []byte { b[7] = 1; return b }), ErrBadLength},
		{"truncated body", good[:len(good)-1], ErrTruncated},
		{"trailing bytes", append(bytes.Clone(good), 0), ErrTrailingData},
		{"bad crc", mutate(func(b []byte) []byte { b[len(b)-1] ^= 0xFF; return b }), ErrBadCRC},
		{"corrupt body", mutate(func(b []byte) []byte { b[12] ^= 0x01; return b }), ErrBadCRC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := splitFrame(tt.frame)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if !errors.Is(err, ErrBadData) {
				t.Fatalf("err = %v does not match ErrBadData", err)
			}
		})
	}
}

func TestBuildFrameErrors(t *testing.T) {
	for _, body := range [][]byte{nil, {0x08}, make([]byte, DefaultMaxFrame)} {
		if _, err := buildFrame(body); !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("buildFrame(%d bytes) err = %v, want ErrInvalidPacket", len(body), err)
		}
	}
}

func TestDecodeDispatch(t *testing.T) {
	// A frame with a valid CRC but an unknown codec.
	frame, err := buildFrame([]byte{0x99, 0x01})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(frame); !errors.Is(err, ErrUnknownCodec) {
		t.Fatalf("err = %v, want ErrUnknownCodec", err)
	}
	if _, err := Decode(frame[:3]); !errors.Is(err, ErrTruncated) {
		t.Fatalf("err = %v, want ErrTruncated", err)
	}
}

func TestCodecClassification(t *testing.T) {
	avl := []Codec{Codec8, Codec8Extended, Codec16}
	gprs := []Codec{Codec12, Codec13, Codec14, Codec15, Codec17}
	for _, c := range avl {
		if !c.IsAVL() || c.IsGPRS() {
			t.Errorf("%s: want AVL only", c)
		}
	}
	for _, c := range gprs {
		if c.IsAVL() || !c.IsGPRS() {
			t.Errorf("%s: want GPRS only", c)
		}
	}
	if Codec(0x99).IsAVL() || Codec(0x99).IsGPRS() {
		t.Error("unknown codec classified")
	}
	names := map[Codec]string{
		Codec8: "Codec 8", Codec8Extended: "Codec 8 Extended", Codec16: "Codec 16",
		Codec12: "Codec 12", Codec13: "Codec 13", Codec14: "Codec 14",
		Codec15: "Codec 15", Codec17: "Codec 17", Codec(0x99): "Codec(0x99)",
	}
	for c, want := range names {
		if got := c.String(); got != want {
			t.Errorf("String(0x%02X) = %q, want %q", byte(c), got, want)
		}
	}
}

func scanAll(t *testing.T, f *Framer, stream []byte) ([][]byte, error) {
	t.Helper()
	sc := bufio.NewScanner(bytes.NewReader(stream))
	sc.Buffer(make([]byte, 0, 64), DefaultMaxFrame)
	sc.Split(f.SplitFunc())
	var out [][]byte
	for sc.Scan() {
		out = append(out, bytes.Clone(sc.Bytes()))
	}
	return out, sc.Err()
}

func TestFramerSplitsStream(t *testing.T) {
	a, b := vector(t, "codec12_cmd"), vector(t, "codec8e")
	got, err := scanAll(t, NewFramer(DefaultMaxFrame), append(bytes.Clone(a), b...))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !bytes.Equal(got[0], a) || !bytes.Equal(got[1], b) {
		t.Fatalf("got %d frames, want the two input frames", len(got))
	}
}

func TestFramerErrors(t *testing.T) {
	good := vector(t, "codec12_cmd")
	tests := []struct {
		name   string
		stream []byte
		max    int
		want   error
	}{
		{"bad preamble", append([]byte{0, 0, 1, 0}, good[4:]...), DefaultMaxFrame, ErrBadPreamble},
		{"bad preamble in short data", []byte{0, 9}, DefaultMaxFrame, ErrBadPreamble},
		{"short header at eof", []byte{0, 0, 0}, DefaultMaxFrame, ErrTruncated},
		{"length too small", []byte{0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0}, DefaultMaxFrame, ErrBadLength},
		{"too large", good, 10, ErrFrameTooLarge},
		{"truncated at eof", good[:len(good)-2], DefaultMaxFrame, ErrTruncated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := NewFramer(tt.max)
			_, err := scanAll(t, f, tt.stream)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if len(f.BadData()) == 0 {
				t.Fatal("BadData is empty after a framing error")
			}
		})
	}
	if _, err := scanAll(t, NewFramer(DefaultMaxFrame), nil); err != nil {
		t.Fatalf("empty stream: %v", err)
	}
}

func TestFramerWaitsForMoreData(t *testing.T) {
	f := NewFramer(DefaultMaxFrame)
	good := vector(t, "codec12_cmd")
	for _, n := range []int{2, 6, 10, len(good) - 1} {
		adv, tok, err := f.Split(good[:n], false)
		if adv != 0 || tok != nil || err != nil {
			t.Fatalf("Split(%d bytes) = %d, %v, %v; want to wait", n, adv, tok, err)
		}
	}
}

func TestIMEIRoundTrip(t *testing.T) {
	// Login packet from the wiki: IMEI 356307042441013.
	want := mustHex(t, "000F333536333037303432343431303133")
	got, err := EncodeIMEI("356307042441013")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("EncodeIMEI = % X, want % X", got, want)
	}
	imei, err := DecodeIMEI(want)
	if err != nil || imei != "356307042441013" {
		t.Fatalf("DecodeIMEI = %q, %v", imei, err)
	}
}

func TestIMEIErrors(t *testing.T) {
	for _, imei := range []string{"", "12345", "35630704244101a", "3563070424410131"} {
		if _, err := EncodeIMEI(imei); !errors.Is(err, ErrBadIMEI) {
			t.Errorf("EncodeIMEI(%q) err = %v, want ErrBadIMEI", imei, err)
		}
	}
	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"no length", []byte{0}, ErrTruncated},
		{"short imei", mustHex(t, "000F3536"), ErrTruncated},
		{"trailing", mustHex(t, "000F33353633303730343234343130313300"), ErrTrailingData},
		{"non digit", mustHex(t, "000F333536333037303432343431304131"), ErrBadIMEI},
		{"wrong length", mustHex(t, "00023536"), ErrBadIMEI},
	}
	for _, tt := range tests {
		if _, err := DecodeIMEI(tt.in); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestAck(t *testing.T) {
	if got := EncodeAck(2); !bytes.Equal(got, []byte{0, 0, 0, 2}) {
		t.Fatalf("EncodeAck(2) = % X", got)
	}
	n, err := DecodeAck([]byte{0, 0, 1, 0})
	if err != nil || n != 256 {
		t.Fatalf("DecodeAck = %d, %v", n, err)
	}
	if _, err := DecodeAck([]byte{0, 0}); !errors.Is(err, ErrTruncated) {
		t.Errorf("short ack err = %v", err)
	}
	if _, err := DecodeAck([]byte{0, 0, 0, 0, 0}); !errors.Is(err, ErrTrailingData) {
		t.Errorf("long ack err = %v", err)
	}
}

func TestIOElementUint64(t *testing.T) {
	tests := []struct {
		in   []byte
		want uint64
		ok   bool
	}{
		{[]byte{0x5E, 0x0F}, 0x5E0F, true},
		{[]byte{0x01}, 1, true},
		{[]byte{1, 2, 3, 4, 5, 6, 7, 8}, 0x0102030405060708, true},
		{nil, 0, false},
		{make([]byte, 9), 0, false},
	}
	for _, tt := range tests {
		got, ok := IOElement{Value: tt.in}.Uint64()
		if got != tt.want || ok != tt.ok {
			t.Errorf("Uint64(% X) = %d, %v; want %d, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestErrorMessage(t *testing.T) {
	if got := ErrBadCRC.Error(); got != "teltonika: invalid crc" {
		t.Fatalf("Error() = %q", got)
	}
}
