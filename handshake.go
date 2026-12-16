package teltonika

import (
	"encoding/binary"
	"fmt"
)

// Login answers the server sends after the IMEI login packet.
const (
	// LoginAccept tells the device the server accepts its data.
	LoginAccept byte = 0x01
	// LoginReject tells the device the server refuses its data.
	LoginReject byte = 0x00
)

// imeiLen is the number of decimal digits of an IMEI.
const imeiLen = 15

// EncodeIMEI builds the TCP login packet a device sends when it connects: a
// 2-byte big-endian length followed by the IMEI as ASCII digits.
func EncodeIMEI(imei string) ([]byte, error) {
	if err := checkIMEI(imei); err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(imei)), uint16(len(imei)))
	return append(out, imei...), nil
}

// DecodeIMEI decodes a whole TCP login packet (length plus ASCII IMEI) and
// returns the IMEI. The server answers it with LoginAccept or LoginReject.
func DecodeIMEI(packet []byte) (string, error) {
	if len(packet) < 2 {
		return "", fmt.Errorf("%w: %d login bytes", ErrTruncated, len(packet))
	}
	n := int(binary.BigEndian.Uint16(packet))
	if len(packet)-2 < n {
		return "", fmt.Errorf("%w: have %d of %d IMEI bytes", ErrTruncated, len(packet)-2, n)
	}
	if len(packet)-2 > n {
		return "", fmt.Errorf("%w: %d bytes after the IMEI", ErrTrailingData, len(packet)-2-n)
	}
	imei := string(packet[2:])
	if err := checkIMEI(imei); err != nil {
		return "", err
	}
	return imei, nil
}

// checkIMEI verifies that imei is made of exactly 15 decimal digits.
func checkIMEI(imei string) error {
	if len(imei) != imeiLen {
		return fmt.Errorf("%w: %d characters, want %d", ErrBadIMEI, len(imei), imeiLen)
	}
	for i := range len(imei) {
		if imei[i] < '0' || imei[i] > '9' {
			return fmt.Errorf("%w: non-digit at position %d", ErrBadIMEI, i)
		}
	}
	return nil
}

// EncodeAck builds the 4-byte answer a server sends to a data packet: the
// number of AVL records it accepted. The device resends the packet when the
// number does not match what it sent.
func EncodeAck(records uint32) []byte {
	return binary.BigEndian.AppendUint32(make([]byte, 0, 4), records)
}

// DecodeAck decodes the 4-byte record count a server sends in answer to a data
// packet.
func DecodeAck(b []byte) (uint32, error) {
	if len(b) < 4 {
		return 0, fmt.Errorf("%w: %d ack bytes", ErrTruncated, len(b))
	}
	if len(b) > 4 {
		return 0, fmt.Errorf("%w: %d bytes after the ack", ErrTrailingData, len(b)-4)
	}
	return binary.BigEndian.Uint32(b), nil
}
