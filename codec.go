package teltonika

import "fmt"

// Codec identifies a Teltonika data sending codec by its wire byte.
type Codec byte

// Supported codecs.
const (
	// Codec8 is the original AVL data codec (1-byte IO identifiers).
	Codec8 Codec = 0x08
	// Codec8Extended is the AVL data codec with 2-byte IO identifiers and a
	// variable-length IO group.
	Codec8Extended Codec = 0x8E
	// Codec16 is the AVL data codec with 2-byte IO identifiers and a generation type.
	Codec16 Codec = 0x10
	// Codec12 carries GPRS commands and responses, in both directions.
	Codec12 Codec = 0x0C
	// Codec13 carries timestamped GPRS messages from the device to the server.
	Codec13 Codec = 0x0D
	// Codec14 carries GPRS commands and responses addressed to a device by IMEI.
	Codec14 Codec = 0x0E
	// Codec15 carries timestamped GPRS messages with the device IMEI, from the
	// device to the server.
	Codec15 Codec = 0x0F
	// Codec17 carries timestamped COM-port data with a GNSS position, from the
	// device to the server.
	Codec17 Codec = 0x11
)

// IsAVL reports whether c is one of the AVL data codecs (8, 8 Extended, 16).
func (c Codec) IsAVL() bool {
	return c == Codec8 || c == Codec8Extended || c == Codec16
}

// IsGPRS reports whether c is one of the GPRS message codecs (12, 13, 14, 15, 17).
func (c Codec) IsGPRS() bool {
	switch c {
	case Codec12, Codec13, Codec14, Codec15, Codec17:
		return true
	default:
		return false
	}
}

// String returns the codec name, or its hex value when it is unknown.
func (c Codec) String() string {
	switch c {
	case Codec8:
		return "Codec 8"
	case Codec8Extended:
		return "Codec 8 Extended"
	case Codec16:
		return "Codec 16"
	case Codec12:
		return "Codec 12"
	case Codec13:
		return "Codec 13"
	case Codec14:
		return "Codec 14"
	case Codec15:
		return "Codec 15"
	case Codec17:
		return "Codec 17"
	default:
		return fmt.Sprintf("Codec(0x%02X)", byte(c))
	}
}
