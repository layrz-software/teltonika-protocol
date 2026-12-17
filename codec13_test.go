package teltonika

import (
	"testing"
	"time"
)

// TestCodec13TimestampIsSeconds pins the interpretation of the Codec 13
// timestamp. The wiki text says milliseconds, but the field is 4 bytes: as
// milliseconds 0x654B65A4 would be 1970-01-20, as seconds it is 2023-11-08, in
// line with the Codec 15 and 17 examples that say seconds.
func TestCodec13TimestampIsSeconds(t *testing.T) {
	frame, err := buildFrame(codec13Body(t))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	g := p.(*GPRSPacket)
	want := time.Date(2023, 11, 8, 10, 40, 36, 0, time.UTC)
	if !g.Timestamp.Equal(want) {
		t.Fatalf("Timestamp = %v, want %v", g.Timestamp, want)
	}
	if ms := time.UnixMilli(0x654B65A4).UTC(); g.Timestamp.Equal(ms) {
		t.Fatalf("Timestamp was read as milliseconds: %v", ms)
	}
	// The same 4 bytes decode to the same instant in Codec 13 and Codec 15.
	c15 := mustHex(t, "0F 01 0B 00000013 654B65A4 0123456789123456 48656C6C6F21 0A 01")
	p15, err := decodeGPRS(Codec15, c15)
	if err != nil {
		t.Fatal(err)
	}
	if !p15.Timestamp.Equal(g.Timestamp) {
		t.Fatalf("Codec 15 timestamp %v differs from Codec 13 %v", p15.Timestamp, g.Timestamp)
	}
}
