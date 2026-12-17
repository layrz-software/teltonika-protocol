package teltonika

import (
	"encoding/binary"
	"fmt"
)

// smsIMEILen is the size of the IMEI that closes a binary SMS: an 8-byte
// big-endian integer.
const smsIMEILen = 8

// maxSMSIMEI is the largest value a 15-digit IMEI can take.
const maxSMSIMEI = 999_999_999_999_999

// AVLSMS is the TP-UD (user data) of a binary SMS that carries AVL data: an
// AVL data array of Codec 8, 8 Extended or 16 (Codec ID through the second
// Number of Data, no preamble, data length or CRC) followed by the device IMEI
// as an 8-byte big-endian integer.
type AVLSMS struct {
	// AVL holds the decoded records.
	AVL *AVLPacket
	// IMEI is the 15 decimal digits of the device. A leading zero is kept: the
	// wire integer is formatted with zero padding.
	IMEI string
}

// DecodeAVLSMS decodes the TP-UD of a binary SMS. opts (WithModel) apply to the
// IO elements as in Decode. Every error wraps ErrBadData.
func DecodeAVLSMS(tpud []byte, opts ...Option) (AVLSMS, error) {
	var s AVLSMS
	if len(tpud) <= smsIMEILen {
		return s, fmt.Errorf("%w: %d user data bytes, want an AVL array and %d IMEI bytes", ErrTruncated, len(tpud), smsIMEILen)
	}
	cut := len(tpud) - smsIMEILen
	n := binary.BigEndian.Uint64(tpud[cut:])
	if n > maxSMSIMEI {
		return s, fmt.Errorf("%w: IMEI %d has more than %d digits", ErrBadIMEI, n, imeiLen)
	}
	s.IMEI = fmt.Sprintf("%0*d", imeiLen, n)
	avl, err := decodeAVLArray(tpud[:cut], opts)
	if err != nil {
		return s, err
	}
	s.AVL = avl
	return s, nil
}

// EncodeAVLSMS serializes s into the TP-UD of a binary SMS. It fails with an
// error wrapping ErrInvalidPacket when the AVL packet or the IMEI is invalid.
func EncodeAVLSMS(s AVLSMS) ([]byte, error) {
	if s.AVL == nil {
		return nil, fmt.Errorf("%w: SMS without AVL data", ErrInvalidPacket)
	}
	if err := checkIMEI(s.IMEI); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPacket, err)
	}
	var n uint64
	for i := range len(s.IMEI) { // checkIMEI guarantees 15 digits
		n = n*10 + uint64(s.IMEI[i]-'0')
	}
	array, err := s.AVL.encodeBody()
	if err != nil {
		return nil, err
	}
	return binary.BigEndian.AppendUint64(array, n), nil
}
