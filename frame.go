package teltonika

import (
	"bufio"
	"encoding/binary"
	"fmt"
)

const (
	preambleLen = 4
	// headerLen is the preamble plus the 4-byte data field length.
	headerLen = preambleLen + 4
	crcLen    = 4
	// minBodyLen is the smallest body: a codec identifier and one counter.
	minBodyLen = 2

	// DefaultMaxFrame is a sensible maximum frame size (header and CRC
	// included): 64 KiB. The specification limits packets to 1280 bytes
	// (3000 over MQTT).
	DefaultMaxFrame = 1 << 16

	// maxBodyLen is the largest body (Codec ID through the second counter) that
	// fits in a frame of DefaultMaxFrame bytes.
	maxBodyLen = DefaultMaxFrame - headerLen - crcLen
)

// buildFrame wraps body (Codec ID through the second counter) with the
// preamble, the data field length and the CRC-16.
func buildFrame(body []byte) ([]byte, error) {
	if len(body) < minBodyLen || len(body) > maxBodyLen {
		return nil, fmt.Errorf("%w: body of %d bytes", ErrInvalidPacket, len(body))
	}
	frame := make([]byte, headerLen, headerLen+len(body)+crcLen)
	binary.BigEndian.PutUint32(frame[preambleLen:], uint32(len(body))) //nolint:gosec // bounded by DefaultMaxFrame above
	frame = append(frame, body...)
	return binary.BigEndian.AppendUint32(frame, uint32(CRC16(body))), nil
}

// splitFrame validates the preamble, the data field length and the CRC of a
// whole frame and returns its body (Codec ID through the second counter).
func splitFrame(frame []byte) ([]byte, error) {
	if len(frame) < headerLen {
		return nil, fmt.Errorf("%w: %d header bytes", ErrTruncated, len(frame))
	}
	for _, b := range frame[:preambleLen] {
		if b != 0 {
			return nil, fmt.Errorf("%w: % X", ErrBadPreamble, frame[:preambleLen])
		}
	}
	n := int64(binary.BigEndian.Uint32(frame[preambleLen:headerLen]))
	if n < minBodyLen {
		return nil, fmt.Errorf("%w: data length %d", ErrBadLength, n)
	}
	total := headerLen + n + crcLen
	if int64(len(frame)) < total {
		return nil, fmt.Errorf("%w: have %d of %d bytes", ErrTruncated, len(frame), total)
	}
	if int64(len(frame)) > total {
		return nil, fmt.Errorf("%w: %d bytes after the frame", ErrTrailingData, int64(len(frame))-total)
	}
	body := frame[headerLen : headerLen+n]
	if got, want := binary.BigEndian.Uint32(frame[headerLen+n:]), uint32(CRC16(body)); got != want {
		return nil, fmt.Errorf("%w: got 0x%08X, want 0x%08X", ErrBadCRC, got, want)
	}
	return body, nil
}

// Framer splits a byte stream into whole data frames (preamble, length, body
// and CRC included). The IMEI login packet has no preamble and is not framed
// here: read it with DecodeIMEI before starting the Framer.
type Framer struct {
	maxFrame int
	badData  []byte
}

// NewFramer returns a Framer rejecting frames larger than maxFrame bytes
// (header and CRC included). A bufio.Scanner using it needs sc.Buffer with a
// maximum of at least maxFrame.
func NewFramer(maxFrame int) *Framer {
	return &Framer{maxFrame: maxFrame}
}

// Split implements bufio.SplitFunc. It waits for more data while the header or
// body is incomplete, and fails with ErrBadPreamble for a non-zero preamble,
// ErrBadLength for a data length that is too small, ErrFrameTooLarge for an
// oversized one and ErrTruncated for a stream that ends mid-frame. The CRC is
// not checked here: returned tokens are full frames, ready for Decode.
func (f *Framer) Split(data []byte, atEOF bool) (int, []byte, error) {
	if len(data) == 0 {
		return 0, nil, nil
	}
	if len(data) < headerLen {
		for _, b := range data[:min(len(data), preambleLen)] {
			if b != 0 {
				return 0, nil, f.fail(data, fmt.Errorf("%w: % X", ErrBadPreamble, data[:min(len(data), preambleLen)]))
			}
		}
		if atEOF {
			return 0, nil, f.fail(data, fmt.Errorf("%w: %d header bytes", ErrTruncated, len(data)))
		}
		return 0, nil, nil
	}
	for _, b := range data[:preambleLen] {
		if b != 0 {
			return 0, nil, f.fail(data, fmt.Errorf("%w: % X", ErrBadPreamble, data[:preambleLen]))
		}
	}
	n := int64(binary.BigEndian.Uint32(data[preambleLen:headerLen]))
	if n < minBodyLen {
		return 0, nil, f.fail(data, fmt.Errorf("%w: data length %d", ErrBadLength, n))
	}
	total := headerLen + n + crcLen
	if total > int64(f.maxFrame) {
		return 0, nil, f.fail(data, fmt.Errorf("%w: %d bytes, max %d", ErrFrameTooLarge, total, f.maxFrame))
	}
	if int64(len(data)) < total {
		if atEOF {
			return 0, nil, f.fail(data, fmt.Errorf("%w: have %d of %d bytes", ErrTruncated, len(data), total))
		}
		return 0, nil, nil
	}
	return int(total), data[:total], nil
}

// SplitFunc returns Split as a bufio.SplitFunc.
func (f *Framer) SplitFunc() bufio.SplitFunc { return f.Split }

// BadData returns the buffered bytes that caused the last framing error.
func (f *Framer) BadData() []byte { return f.badData }

func (f *Framer) fail(data []byte, err error) error {
	f.badData = data
	return err
}
