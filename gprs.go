package teltonika

import "fmt"

// decodeGPRS decodes the body of a Codec 12, 13, 14, 15 or 17 frame: from the
// Codec ID through the second quantity.
func decodeGPRS(c Codec, body []byte) (*GPRSPacket, error) {
	return nil, fmt.Errorf("%w: %s decoding not implemented", ErrUnknownCodec, c)
}

// encodeBody encodes the message from the Codec ID through the second quantity.
func (p *GPRSPacket) encodeBody() ([]byte, error) {
	return nil, fmt.Errorf("%w: %s encoding not implemented", ErrInvalidPacket, p.CodecID)
}
