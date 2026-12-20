package teltonika

import "errors"

// protoError is a sentinel protocol error. Every protoError matches ErrBadData
// under errors.Is, so callers can test for "any malformed input" with one check.
type protoError string

// Error implements error.
func (e protoError) Error() string { return "teltonika: " + string(e) }

// Is reports whether target is the generic ErrBadData sentinel.
func (e protoError) Is(target error) bool { return target == ErrBadData }

// Sentinel errors returned (wrapped) by the framer, Decode and Encode.
// All of them satisfy errors.Is(err, ErrBadData).
var (
	// ErrBadData matches every malformed-input error of this package.
	ErrBadData error = protoError("bad data")
	// ErrTruncated means the input ended before a field or record was complete.
	ErrTruncated error = protoError("truncated data")
	// ErrBadPreamble means the frame does not start with four zero bytes.
	ErrBadPreamble error = protoError("invalid preamble")
	// ErrBadLength means the data field length disagrees with the frame.
	ErrBadLength error = protoError("invalid data length")
	// ErrFrameTooLarge means the frame exceeds the configured maximum size.
	ErrFrameTooLarge error = protoError("frame too large")
	// ErrBadCRC means the CRC-16 of the frame does not match its content.
	ErrBadCRC error = protoError("invalid crc")
	// ErrUnknownCodec means the codec identifier is not supported.
	ErrUnknownCodec error = protoError("unknown codec")
	// ErrCountMismatch means a record or message count disagrees with the data
	// (the two counters differ, or they differ from the records present).
	ErrCountMismatch error = protoError("count mismatch")
	// ErrBadValue means a field holds a value the codec does not allow.
	ErrBadValue error = protoError("invalid value")
	// ErrTrailingData means unexpected bytes follow the last field of a packet.
	ErrTrailingData error = protoError("trailing data")
	// ErrBadIMEI means an IMEI is not made of the expected decimal digits.
	ErrBadIMEI error = protoError("invalid imei")
	// ErrInvalidPacket means a Packet cannot be encoded (value out of range,
	// too many records, unsupported IO value size, ...).
	ErrInvalidPacket error = protoError("invalid packet")
)

// Errors of the GPRS command builders. Unlike the sentinels above they do not
// describe malformed input from a device, so they do not match ErrBadData.
var (
	// ErrUnsupportedCommand means the device model does not implement the
	// command (see Model.Supports).
	ErrUnsupportedCommand = errors.New("teltonika: command not supported by the model")
	// ErrCommandNAck means a Codec 14 device refused a command (a TypeNAck
	// message); see ResponseText.
	ErrCommandNAck = errors.New("teltonika: command refused by the device (nack)")
)
