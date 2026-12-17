package teltonika

import (
	"bytes"
	"encoding/hex"
	"errors"
	"reflect"
	"strings"
	"testing"
)

// wikiUDPCodec8 is the Codec 8 UDP example of the wiki as recalled by the
// author: channel length 0x3D, packet ID 0xCAFE, type 1, AVL packet ID 5, IMEI
// 352093086403655, one record. It was not fetched again: the length field and
// the structure agree with the layout, which is what the test relies on.
const wikiUDPCodec8 = "003DCAFE0105000F33353230393330383634303336353508010000016B4F815B30010000000000000000000000000000000103021503010101425DBC000001"

// wikiUDPAck is the server answer printed by the wiki for wikiUDPCodec8.
const wikiUDPAck = "0005CAFE010501"

// udpFromTCP builds a datagram from a wiki TCP frame: the AVL data array is
// the frame body, so only the framing changes. The vector is constructed.
func udpFromTCP(t *testing.T, frame []byte, packetID uint16, typ UDPPacketType) []byte {
	t.Helper()
	body, err := splitFrame(frame)
	if err != nil {
		t.Fatal(err)
	}
	p, err := decodeAVL(Codec(body[0]), body)
	if err != nil {
		t.Fatal(err)
	}
	out, err := EncodeUDP(UDPPacket{PacketID: packetID, Type: typ, AVLPacketID: 7, IMEI: "352093086403655", AVL: p})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDecodeUDPWikiCodec8(t *testing.T) {
	dg, _ := hex.DecodeString(wikiUDPCodec8)
	p, err := DecodeUDP(dg)
	if err != nil {
		t.Fatal(err)
	}
	if p.PacketID != 0xCAFE || p.Type != UDPDataNoAck || p.AVLPacketID != 5 || p.IMEI != "352093086403655" {
		t.Fatalf("header = %+v", p)
	}
	if p.AVL.CodecID != Codec8 || len(p.AVL.Records) != 1 || p.AVL.Records[0].Timestamp.UnixMilli() != 0x16B4F815B30 {
		t.Fatalf("avl = %+v", p.AVL)
	}
	again, err := EncodeUDP(p)
	if err != nil || !bytes.Equal(again, dg) {
		t.Fatalf("EncodeUDP = %X, %v", again, err)
	}
	ack := EncodeUDPAck(p.PacketID, p.AVLPacketID, 1)
	if got := strings.ToUpper(hex.EncodeToString(ack)); got != wikiUDPAck {
		t.Fatalf("ack = %s, want %s", got, wikiUDPAck)
	}
	a, err := DecodeUDPAck(ack)
	if err != nil || a != (UDPAck{PacketID: 0xCAFE, Type: UDPDataNoAck, AVLPacketID: 5, Accepted: 1}) {
		t.Fatalf("DecodeUDPAck = %+v, %v", a, err)
	}
}

// TestUDPAllCodecs wraps the wiki TCP vectors of Codec 8, 8E and 16 into
// datagrams (constructed, see udpFromTCP) and checks both directions.
func TestUDPAllCodecs(t *testing.T) {
	v := vectors(t)
	for _, name := range []string{"codec8_ex1", "codec8_ex3", "codec8e", "codec16"} {
		for _, typ := range []UDPPacketType{UDPDataAck, UDPDataNoAck} {
			t.Run(name+"/"+typ.String(), func(t *testing.T) {
				dg := udpFromTCP(t, v[name], 0x1234, typ)
				p, err := DecodeUDP(dg)
				if err != nil {
					t.Fatal(err)
				}
				tcp, err := Decode(v[name])
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(p.AVL, tcp) {
					t.Fatalf("records differ over UDP:\n%+v\n%+v", p.AVL, tcp)
				}
				if p.PacketID != 0x1234 || p.Type != typ || p.AVLPacketID != 7 {
					t.Fatalf("header = %+v", p)
				}
				out, err := EncodeUDP(p)
				if err != nil || !bytes.Equal(out, dg) {
					t.Fatalf("round trip = %X, %v", out, err)
				}
			})
		}
	}
}

func TestUDPChannelAck(t *testing.T) {
	b := EncodeUDPChannelAck(0xABCD)
	if hex.EncodeToString(b) != "0003abcd02" {
		t.Fatalf("ack = %x", b)
	}
	p, err := DecodeUDP(b)
	if err != nil || p.Type != UDPAckPacket || p.PacketID != 0xABCD || p.AVL != nil {
		t.Fatalf("DecodeUDP = %+v, %v", p, err)
	}
	out, err := EncodeUDP(p)
	if err != nil || !bytes.Equal(out, b) {
		t.Fatalf("EncodeUDP = %x, %v", out, err)
	}
}

func TestDecodeUDPModel(t *testing.T) {
	dg, _ := hex.DecodeString(wikiUDPCodec8)
	p, err := DecodeUDP(dg, WithModel(ModelFMC640))
	if err != nil {
		t.Fatal(err)
	}
	if p.AVL == nil {
		t.Fatal("no AVL packet")
	}
}

func TestDecodeUDPErrors(t *testing.T) {
	good, _ := hex.DecodeString(wikiUDPCodec8)
	mut := func(f func(b []byte) []byte) []byte { return f(append([]byte(nil), good...)) }
	tests := []struct {
		name string
		in   []byte
		want error
	}{
		{"empty", nil, ErrTruncated},
		{"short", []byte{0, 3, 1, 2}, ErrTruncated},
		{"length too big", mut(func(b []byte) []byte { b[1]++; return b }), ErrBadLength},
		{"length too small", mut(func(b []byte) []byte { b[1]--; return b }), ErrBadLength},
		{"bad type", mut(func(b []byte) []byte { b[4] = 3; return b }), ErrBadValue},
		{"ack with payload", []byte{0, 4, 0, 1, 2, 9}, ErrTrailingData},
		{"truncated avl header", []byte{0, 5, 0, 1, 1, 5, 0}, ErrTruncated},
		{"imei length", mut(func(b []byte) []byte { b[7] = 14; return b }), ErrBadLength},
		{"imei digit", mut(func(b []byte) []byte { b[9] = 'x'; return b }), ErrBadIMEI},
		{"no avl data", append([]byte{0, 21}, good[2:23]...), ErrTruncated},
		{"not avl codec", mut(func(b []byte) []byte { b[23] = 0x0C; return b }), ErrUnknownCodec},
		{"bad avl", mut(func(b []byte) []byte { b[24] = 0; return b }), ErrBadValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DecodeUDP(tt.in)
			if !errors.Is(err, tt.want) || !errors.Is(err, ErrBadData) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestEncodeUDPErrors(t *testing.T) {
	v := vectors(t)
	avl, err := Decode(v["codec8_ex1"])
	if err != nil {
		t.Fatal(err)
	}
	a := avl.(*AVLPacket)
	huge := &AVLPacket{CodecID: Codec8Extended}
	for range 255 {
		huge.Records = append(huge.Records, Record{IO: []IOElement{{ID: 1, Value: make([]byte, 400)}}})
	}
	tests := []struct {
		name string
		p    UDPPacket
	}{
		{"bad type", UDPPacket{Type: 9}},
		{"ack with avl", UDPPacket{Type: UDPAckPacket, AVL: a}},
		{"ack with imei", UDPPacket{Type: UDPAckPacket, IMEI: "352093086403655"}},
		{"data without avl", UDPPacket{Type: UDPDataNoAck, IMEI: "352093086403655"}},
		{"bad imei", UDPPacket{Type: UDPDataNoAck, IMEI: "123", AVL: a}},
		{"bad avl", UDPPacket{Type: UDPDataNoAck, IMEI: "352093086403655", AVL: &AVLPacket{CodecID: Codec12}}},
		{"too long", UDPPacket{Type: UDPDataNoAck, IMEI: "352093086403655", AVL: huge}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := EncodeUDP(tt.p); !errors.Is(err, ErrInvalidPacket) {
				t.Fatalf("err = %v, want ErrInvalidPacket", err)
			}
		})
	}
}

func TestDecodeUDPAckErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want error
	}{
		{"short", "0005CAFE0105", ErrTruncated},
		{"long", "0005CAFE01050100", ErrTrailingData},
		{"length", "0004CAFE010501", ErrBadLength},
		{"type", "0005CAFE030501", ErrBadValue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := hex.DecodeString(tt.in)
			if _, err := DecodeUDPAck(b); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUDPPacketTypeString(t *testing.T) {
	for typ, want := range map[UDPPacketType]string{
		UDPDataAck: "data (ack required)", UDPDataNoAck: "data (no ack required)",
		UDPAckPacket: "acknowledgment", 7: "UDPPacketType(7)",
	} {
		if got := typ.String(); got != want {
			t.Errorf("%d: %q, want %q", typ, got, want)
		}
	}
}
