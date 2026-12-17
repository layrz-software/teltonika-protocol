package teltonika

import (
	"encoding/binary"
	"fmt"
	"math"
)

// UDPPacketType is the packet type byte of the UDP channel header.
//
// "FMXXXX Protocols v2.7" defines three types. The Teltonika wiki only shows
// UDPDataNoAck (0x01), both in the datagram a device sends and in the answer a
// server gives.
type UDPPacketType uint8

// UDP channel packet types.
const (
	// UDPDataAck is a data packet that needs a channel acknowledgment (an
	// empty UDPAckPacket answer carrying the same packet ID).
	UDPDataAck UDPPacketType = 0
	// UDPDataNoAck is a data packet that needs no channel acknowledgment. The
	// server still answers it with the AVL acknowledgment built by EncodeUDPAck.
	UDPDataNoAck UDPPacketType = 1
	// UDPAckPacket is a channel acknowledgment: a packet with an empty payload.
	UDPAckPacket UDPPacketType = 2
)

// String returns a short name of the packet type.
func (t UDPPacketType) String() string {
	switch t {
	case UDPDataAck:
		return "data (ack required)"
	case UDPDataNoAck:
		return "data (no ack required)"
	case UDPAckPacket:
		return "acknowledgment"
	default:
		return fmt.Sprintf("UDPPacketType(%d)", uint8(t))
	}
}

// valid reports whether t is one of the three defined packet types.
func (t UDPPacketType) valid() bool { return t <= UDPAckPacket }

const (
	// udpLenFieldLen is the size of the leading Length field, which does not
	// count itself.
	udpLenFieldLen = 2
	// udpChannelHeaderLen is Length (2) + Packet ID (2) + Packet type (1).
	udpChannelHeaderLen = 5
	// udpAVLHeaderLen is AVL packet ID (1) + IMEI length (2) + IMEI (15).
	udpAVLHeaderLen = 1 + 2 + imeiLen
	// udpServerAckLen is the Length value of the server acknowledgment: Packet
	// ID (2), type (1), AVL packet ID (1) and accepted records (1).
	udpServerAckLen = 5
)

// UDPPacket is a UDP datagram of the Teltonika UDP channel protocol.
//
// A device datagram (UDPDataAck or UDPDataNoAck) is
//
//	length:u16 packetID:u16 type:u8 avlPacketID:u8 imeiLen:u16 (15) imei:15 ASCII avlData
//
// where avlData is the AVL data array of Codec 8, 8 Extended or 16 (Codec ID
// through the second Number of Data) with no preamble, data length or CRC: UDP
// already protects the datagram. length does not count itself. A UDPAckPacket
// has an empty payload: length:u16 (3) packetID:u16 type:u8 (2).
type UDPPacket struct {
	// PacketID identifies the datagram on the channel; the server echoes it.
	PacketID uint16
	// Type is the channel packet type.
	Type UDPPacketType
	// AVLPacketID is the AVL packet ID the server echoes in its answer. Unused
	// by UDPAckPacket.
	AVLPacketID uint8
	// IMEI is the 15 decimal digits of the device. Unused by UDPAckPacket.
	IMEI string
	// AVL holds the decoded records. Nil for a UDPAckPacket.
	AVL *AVLPacket
}

// DecodeUDP decodes a whole UDP datagram sent by a device. It checks the
// channel length against the datagram, the packet type, the IMEI length and
// digits, and decodes the AVL data array of any AVL codec (8, 8 Extended, 16)
// with the same decoder as Decode, so opts (WithModel) apply. Every error wraps
// ErrBadData.
func DecodeUDP(datagram []byte, opts ...Option) (UDPPacket, error) {
	var p UDPPacket
	if len(datagram) < udpChannelHeaderLen {
		return p, fmt.Errorf("%w: %d datagram bytes, want at least %d", ErrTruncated, len(datagram), udpChannelHeaderLen)
	}
	if n := int(binary.BigEndian.Uint16(datagram)); n != len(datagram)-udpLenFieldLen {
		return p, fmt.Errorf("%w: length field is %d, datagram carries %d bytes after it", ErrBadLength, n, len(datagram)-udpLenFieldLen)
	}
	p.PacketID = binary.BigEndian.Uint16(datagram[2:])
	p.Type = UDPPacketType(datagram[4])
	if !p.Type.valid() {
		return p, fmt.Errorf("%w: UDP packet type %d", ErrBadValue, datagram[4])
	}
	payload := datagram[udpChannelHeaderLen:]
	if p.Type == UDPAckPacket {
		if len(payload) != 0 {
			return p, fmt.Errorf("%w: %d payload bytes in an acknowledgment packet", ErrTrailingData, len(payload))
		}
		return p, nil
	}
	if len(payload) < udpAVLHeaderLen {
		return p, fmt.Errorf("%w: %d AVL packet header bytes, want %d", ErrTruncated, len(payload), udpAVLHeaderLen)
	}
	p.AVLPacketID = payload[0]
	if n := binary.BigEndian.Uint16(payload[1:]); n != imeiLen {
		return p, fmt.Errorf("%w: IMEI length %d, want %d", ErrBadLength, n, imeiLen)
	}
	p.IMEI = string(payload[3:udpAVLHeaderLen])
	if err := checkIMEI(p.IMEI); err != nil {
		return p, err
	}
	avl, err := decodeAVLArray(payload[udpAVLHeaderLen:], opts)
	if err != nil {
		return p, err
	}
	p.AVL = avl
	return p, nil
}

// decodeAVLArray decodes a bare AVL data array (Codec ID through the second
// Number of Data, no preamble, length or CRC) and applies the model of opts.
func decodeAVLArray(data []byte, opts []Option) (*AVLPacket, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: AVL data array is empty", ErrTruncated)
	}
	c := Codec(data[0])
	if !c.IsAVL() {
		return nil, fmt.Errorf("%w: 0x%02X is not an AVL codec", ErrUnknownCodec, data[0])
	}
	p, err := decodeAVL(c, data)
	if err != nil {
		return nil, err
	}
	p.ApplyModel(newOptions(opts).model)
	return p, nil
}

// EncodeUDP serializes p into a datagram. A UDPDataAck or UDPDataNoAck packet
// needs a valid IMEI and an AVL packet; a UDPAckPacket must have neither. It
// fails with an error wrapping ErrInvalidPacket otherwise.
func EncodeUDP(p UDPPacket) ([]byte, error) {
	if !p.Type.valid() {
		return nil, fmt.Errorf("%w: UDP packet type %d", ErrInvalidPacket, uint8(p.Type))
	}
	if p.Type == UDPAckPacket {
		if p.AVL != nil || p.IMEI != "" || p.AVLPacketID != 0 {
			return nil, fmt.Errorf("%w: an acknowledgment packet has no payload", ErrInvalidPacket)
		}
		return EncodeUDPChannelAck(p.PacketID), nil
	}
	if p.AVL == nil {
		return nil, fmt.Errorf("%w: UDP data packet without AVL data", ErrInvalidPacket)
	}
	if err := checkIMEI(p.IMEI); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPacket, err)
	}
	array, err := p.AVL.encodeBody()
	if err != nil {
		return nil, err
	}
	n := udpChannelHeaderLen - udpLenFieldLen + udpAVLHeaderLen + len(array)
	if n > math.MaxUint16 {
		return nil, fmt.Errorf("%w: datagram of %d bytes does not fit the 16-bit length", ErrInvalidPacket, n)
	}
	out := make([]byte, 0, udpLenFieldLen+n)
	out = binary.BigEndian.AppendUint16(out, uint16(n))
	out = binary.BigEndian.AppendUint16(out, p.PacketID)
	out = append(out, byte(p.Type), p.AVLPacketID)
	out = binary.BigEndian.AppendUint16(out, imeiLen)
	out = append(out, p.IMEI...)
	return append(out, array...), nil
}

// EncodeUDPAck builds the answer a server sends to a device datagram:
//
//	length:u16 (5) packetID:u16 type:u8 (1) avlPacketID:u8 accepted:u8
//
// packetID and avlPacketID are the values of the datagram being answered and
// accepted is the number of AVL records the server took. The wiki example
// answering packet 0xCAFE, AVL packet 5, one record is 0005CAFE010501.
func EncodeUDPAck(packetID uint16, avlPacketID, accepted uint8) []byte {
	out := binary.BigEndian.AppendUint16(make([]byte, 0, udpLenFieldLen+udpServerAckLen), udpServerAckLen)
	out = binary.BigEndian.AppendUint16(out, packetID)
	return append(out, byte(UDPDataNoAck), avlPacketID, accepted)
}

// EncodeUDPChannelAck builds the channel acknowledgment of a UDPDataAck
// datagram: an empty packet of type UDPAckPacket carrying the packet ID,
// 0003 <id> 02.
func EncodeUDPChannelAck(packetID uint16) []byte {
	out := binary.BigEndian.AppendUint16(make([]byte, 0, udpChannelHeaderLen), 3)
	out = binary.BigEndian.AppendUint16(out, packetID)
	return append(out, byte(UDPAckPacket))
}

// UDPAck is the decoded server answer built by EncodeUDPAck.
type UDPAck struct {
	// PacketID is the echoed channel packet ID.
	PacketID uint16
	// Type is the channel packet type of the answer (UDPDataNoAck for the
	// answer the wiki shows).
	Type UDPPacketType
	// AVLPacketID is the echoed AVL packet ID.
	AVLPacketID uint8
	// Accepted is the number of AVL records the server accepted.
	Accepted uint8
}

// DecodeUDPAck decodes the 7-byte answer a server sends to a device datagram
// (see EncodeUDPAck). A channel acknowledgment of a UDPDataAck datagram has no
// payload: it is decoded by DecodeUDP as a UDPAckPacket.
func DecodeUDPAck(datagram []byte) (UDPAck, error) {
	var a UDPAck
	want := udpLenFieldLen + udpServerAckLen
	switch {
	case len(datagram) < want:
		return a, fmt.Errorf("%w: %d acknowledgment bytes, want %d", ErrTruncated, len(datagram), want)
	case len(datagram) > want:
		return a, fmt.Errorf("%w: %d bytes after the acknowledgment", ErrTrailingData, len(datagram)-want)
	}
	if n := binary.BigEndian.Uint16(datagram); n != udpServerAckLen {
		return a, fmt.Errorf("%w: acknowledgment length field is %d, want %d", ErrBadLength, n, udpServerAckLen)
	}
	a.PacketID = binary.BigEndian.Uint16(datagram[2:])
	a.Type = UDPPacketType(datagram[4])
	if !a.Type.valid() {
		return a, fmt.Errorf("%w: UDP packet type %d", ErrBadValue, datagram[4])
	}
	a.AVLPacketID = datagram[5]
	a.Accepted = datagram[6]
	return a, nil
}
