package teltonika

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// wikiUDPCodec16Corrected is the Codec 16 UDP datagram of the wiki with only the
// length field changed from 0x015B to the 0x0048 (72) the datagram really has.
const wikiUDPCodec16Corrected = "0048" + "CAFE0101000F33353230393430383532333135393210070000015117E40FE80000000000000000000000000000000000EF05050400010000030000B40000EF01010042111A000001"

// udpVector returns one named datagram of testdata/wiki_udp_vectors.hex.
func udpVector(t testing.TB, name string) []byte {
	t.Helper()
	b, ok := loadHexFile(t, "testdata/wiki_udp_vectors.hex")[name]
	if !ok {
		t.Fatalf("unknown UDP vector %q", name)
	}
	return b
}

func TestUDPWikiVectorsMatchConstant(t *testing.T) {
	if got := strings.ToUpper(hex.EncodeToString(udpVector(t, "udp_codec8"))); got != wikiUDPCodec8 {
		t.Fatalf("udp_codec8 = %s, want %s", got, wikiUDPCodec8)
	}
}

func TestDecodeUDPWikiCodec8E(t *testing.T) {
	dg := udpVector(t, "udp_codec8e")
	if len(dg)-udpLenFieldLen != 0x5F {
		t.Fatalf("datagram carries %d bytes after the length field, want 95", len(dg)-udpLenFieldLen)
	}
	p, err := DecodeUDP(dg)
	if err != nil {
		t.Fatal(err)
	}
	if p.PacketID != 0xCAFE || p.Type != UDPDataNoAck || p.AVLPacketID != 7 || p.IMEI != "352093086403655" {
		t.Fatalf("header = %+v", p)
	}
	if p.AVL.CodecID != Codec8Extended || len(p.AVL.Records) != 1 {
		t.Fatalf("avl = %+v", p.AVL)
	}
	r := p.AVL.Records[0]
	if r.Timestamp.UnixMilli() != 0x16B4F831C68 || r.Priority != 1 || r.EventID != 1 || len(r.IO) != 5 {
		t.Fatalf("record = %+v", r)
	}
	// The wiki UDP record is not the TCP codec8e record (other timestamp, and
	// the axis X value is 0x9D instead of 0x1D): assert the IO wire data.
	wantIO := map[uint16]string{1: "01", 0x11: "009d", 0x10: "015e2c88", 0x0B: "000000003544c87a", 0x0E: "000000001dd7e06a"}
	for _, io := range r.IO {
		if want, ok := wantIO[io.ID]; !ok || hex.EncodeToString(io.Value) != want {
			t.Errorf("IO %d = %x, want %s", io.ID, io.Value, want)
		}
		delete(wantIO, io.ID)
	}
	if len(wantIO) != 0 {
		t.Errorf("missing IO elements: %v", wantIO)
	}
	again, err := EncodeUDP(p)
	if err != nil || !bytes.Equal(again, dg) {
		t.Fatalf("EncodeUDP = %X, %v", again, err)
	}
	if got := strings.ToUpper(hex.EncodeToString(EncodeUDPAck(0xCAFE, 7, 1))); got != "0005CAFE010701" {
		t.Fatalf("ack = %s", got)
	}
}

// TestDecodeUDPWikiCodec16 documents that the wiki Codec 16 UDP example is
// internally inconsistent. The data is not touched beyond the length field.
func TestDecodeUDPWikiCodec16(t *testing.T) {
	dg := udpVector(t, "udp_codec16")
	if len(dg) != 74 {
		t.Fatalf("datagram is %d bytes, want 74", len(dg))
	}
	// The length field says 0x015B = 347 but 72 bytes follow it.
	_, err := DecodeUDP(dg)
	if !errors.Is(err, ErrBadLength) || !errors.Is(err, ErrBadData) {
		t.Fatalf("err = %v, want ErrBadLength", err)
	}
	if want := "length field is 347, datagram carries 72 bytes after it"; !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}

	// With only the length fixed, the channel and AVL packet headers decode:
	// AVL packet ID is 01 and the first Number of Data is 07, the opposite of the
	// wiki table (AVL packet ID 07, Number of Data 01). The trailing Number of
	// Data is 01, so the body holds exactly one record: the decoder trusts the
	// first count (7), parses record 1 and then runs out of data on record 2.
	fixed := mustHex(t, wikiUDPCodec16Corrected)
	if !bytes.Equal(fixed[2:], dg[2:]) || len(fixed) != len(dg) {
		t.Fatal("corrected datagram differs from the wiki beyond the length field")
	}
	p, err := DecodeUDP(fixed)
	if !errors.Is(err, ErrTruncated) || !errors.Is(err, ErrBadData) {
		t.Fatalf("err = %v, want ErrTruncated", err)
	}
	if want := "record 1: teltonika: truncated data: record header needs 24 bytes at offset 50, 1 left"; err.Error() != want {
		t.Fatalf("err = %q, want %q", err, want)
	}
	if p.PacketID != 0xCAFE || p.Type != UDPDataNoAck || p.AVLPacketID != 1 || p.IMEI != "352094085231592" || p.AVL != nil {
		t.Fatalf("header = %+v", p)
	}
	if fixed[udpChannelHeaderLen+udpAVLHeaderLen] != byte(Codec16) || fixed[udpChannelHeaderLen+udpAVLHeaderLen+1] != 7 {
		t.Fatalf("codec/number of data = %X %X, want 10 07", fixed[23], fixed[24])
	}
	// The wiki answer for this example uses AVL packet ID 07, not the 01 the
	// stream carries.
	if got := strings.ToUpper(hex.EncodeToString(EncodeUDPAck(0xCAFE, 7, 1))); got != "0005CAFE010701" {
		t.Fatalf("ack = %s", got)
	}

	// Findings only, not a fix: swapping the two bytes (AVL packet ID 07 and
	// Number of Data 01, as the wiki table says) makes the stream a valid
	// one-record Codec 16 packet.
	swapped := append([]byte(nil), fixed...)
	swapped[5], swapped[24] = swapped[24], swapped[5]
	q, err := DecodeUDP(swapped)
	if err != nil {
		t.Fatal(err)
	}
	if q.AVLPacketID != 7 || q.AVL.CodecID != Codec16 || len(q.AVL.Records) != 1 {
		t.Fatalf("swapped = %+v", q)
	}
}
