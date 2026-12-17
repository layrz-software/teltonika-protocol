package teltonika

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

// Anything Decode accepts must be encodable again, so a consumer can decode a
// frame, change it and send it back.

func TestDecodeRejectsTimestampBeyondInt64(t *testing.T) {
	record := func(ts string) string {
		// timestamp, priority, 15 bytes of GPS, event ID, total IO count and four group counts.
		return ts + " 00 " + "00 00 00 00 00 00 00 00 00 00 00 00 00 00 00" + " 00 00 00 00 00 00"
	}
	tests := []struct {
		name    string
		ts      string
		wantErr bool
	}{
		{"epoch", "00 00 00 00 00 00 00 00", false},
		{"largest int64", "7F FF FF FF FF FF FF FF", false},
		{"one past int64", "80 00 00 00 00 00 00 00", true},
		{"all ones", "FF FF FF FF FF FF FF FF", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := mustHex(t, "08 01 "+record(tt.ts)+" 01")
			frame, err := buildFrame(body)
			if err != nil {
				t.Fatal(err)
			}
			p, err := Decode(frame)
			if tt.wantErr {
				if !errors.Is(err, ErrBadValue) || !errors.Is(err, ErrBadData) {
					t.Fatalf("err = %v, want ErrBadValue", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Encode(); err != nil {
				t.Fatalf("decoded packet does not encode: %v", err)
			}
		})
	}
}

func TestGPRSQuantityNormalization(t *testing.T) {
	// Quantity 1 and Quantity 2 are one count on the wire twice. Decode keeps the
	// first, Encode writes it twice and treats 0 as 1.
	tests := []struct {
		name string
		body string
		want uint8
	}{
		{"equal", "0C 02 05 00 00 00 01 78 02", 2},
		{"second differs", "0C 01 05 00 00 00 01 78 03", 1},
		{"zero becomes one", "0C 00 05 00 00 00 01 78 00", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			frame, err := buildFrame(mustHex(t, tt.body))
			if err != nil {
				t.Fatal(err)
			}
			p, err := Decode(frame)
			if err != nil {
				t.Fatal(err)
			}
			out, err := p.Encode()
			if err != nil {
				t.Fatal(err)
			}
			body, err := splitFrame(out)
			if err != nil {
				t.Fatal(err)
			}
			if body[1] != tt.want || body[len(body)-1] != tt.want {
				t.Fatalf("quantities %d and %d, want %d twice", body[1], body[len(body)-1], tt.want)
			}
		})
	}
}

func TestCodec8ExtendedGroupsVariableValuesBySize(t *testing.T) {
	// A 1-byte value in the NX group decodes in wire order, after the 2-byte
	// element, but Encode sends it to the 1-byte group. The packet is the same
	// set of elements; only the grouping, and so the order, differs.
	var rec []byte
	rec = append(rec, mustHex(t, "00 00 00 00 00 00 00 01 00")...) // timestamp, priority
	rec = append(rec, make([]byte, 15)...)                         // GPS
	rec = append(rec, mustHex(t, "00 00")...)                      // event ID
	rec = append(rec, mustHex(t, "00 02")...)                      // total IO count
	rec = append(rec, mustHex(t, "00 00")...)                      // N1 count
	rec = append(rec, mustHex(t, "00 01 00 0A 11 22")...)          // N2 count, then id 10 with 2 bytes
	rec = append(rec, mustHex(t, "00 00 00 00")...)                // N4 and N8 counts
	rec = append(rec, mustHex(t, "00 01 00 0B 00 01 33")...)       // NX count, then id 11 with 1 byte
	frame, err := buildFrame(append(append(mustHex(t, "8E 01"), rec...), 0x01))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	io := p.(*AVLPacket).Records[0].IO
	if len(io) != 2 || io[0].ID != 10 || io[1].ID != 11 {
		t.Fatalf("decoded order = %+v, want ids 10, 11", io)
	}
	out, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	io = again.(*AVLPacket).Records[0].IO
	if len(io) != 2 || io[0].ID != 11 || io[1].ID != 10 {
		t.Fatalf("re-encoded order = %+v, want ids 11 (1 byte), 10 (2 bytes)", io)
	}
}

// A real device sends IO 281 (fault codes) with a length of 0 when there is no
// fault, next to other variable-length elements. The packet must decode, and encode
// back to the same bytes.
func TestCodec8ExtendedEmptyVariableValueRoundTrips(t *testing.T) {
	want := &AVLPacket{CodecID: Codec8Extended, Records: []Record{{
		Timestamp: time.UnixMilli(1577836800000).UTC(),
		Priority:  1,
		GPS:       GPS{Latitude: 10.1234567, Longitude: -20.7654321, Altitude: 100, Angle: 90, Satellites: 12, Speed: 5},
		EventID:   281,
		IO: []IOElement{
			{ID: 239, Value: []byte{1}},
			{ID: 66, Value: []byte{0x6D, 0xCC}},
			{ID: 281, Value: []byte{}},
			{ID: 500, Value: []byte{1, 2, 3}},
		},
	}}}
	frame, err := want.Encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(frame)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	var found bool
	for _, e := range got.(*AVLPacket).Records[0].IO {
		if e.ID == 281 {
			found = true
			if len(e.Value) != 0 {
				t.Errorf("IO 281 = %x, want empty", e.Value)
			}
		}
	}
	if !found {
		t.Fatal("IO 281 was lost")
	}
	again, err := got.(*AVLPacket).Encode()
	if err != nil || !bytes.Equal(again, frame) {
		t.Fatalf("re-encode differs (%v):\n%x\n%x", err, again, frame)
	}
}

// Codec 8 and Codec 16 have no variable-length group: an empty value cannot be
// written there, and Encode must say so instead of dropping it.
func TestEmptyValueRejectedWhereThereIsNoVariableGroup(t *testing.T) {
	for _, c := range []Codec{Codec8, Codec16} {
		p := &AVLPacket{CodecID: c, Records: []Record{{Timestamp: time.UnixMilli(1577836800000).UTC(), IO: []IOElement{{ID: 1}}}}}
		if _, err := p.Encode(); !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("%s: err = %v, want ErrInvalidPacket", c, err)
		}
	}
}
