package teltonika

import "fmt"

// decodeAVL decodes the body of a Codec 8, 8 Extended or 16 frame: from the
// Codec ID through the second record count.
func decodeAVL(c Codec, body []byte) (*AVLPacket, error) {
	return nil, fmt.Errorf("%w: %s decoding not implemented", ErrUnknownCodec, c)
}

// encodeBody encodes the packet from the Codec ID through the second record count.
func (p *AVLPacket) encodeBody() ([]byte, error) {
	return nil, fmt.Errorf("%w: %s encoding not implemented", ErrInvalidPacket, p.CodecID)
}
