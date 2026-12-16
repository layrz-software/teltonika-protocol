package teltonika

import (
	"encoding/binary"
	"fmt"
	"math"
)

const (
	// gpsLen is the size of the GPS element: longitude 4, latitude 4,
	// altitude 2, angle 2, satellites 1, speed 2.
	gpsLen = 15
	// coordScale is the factor between decimal degrees and the wire integer.
	coordScale = 1e7
)

// decodeGPS decodes the 15-byte GPS element. b must hold at least gpsLen bytes.
func decodeGPS(b []byte) GPS {
	return GPS{
		Longitude:  float64(int32(binary.BigEndian.Uint32(b[0:4]))) / coordScale, //nolint:gosec // two's complement by design
		Latitude:   float64(int32(binary.BigEndian.Uint32(b[4:8]))) / coordScale, //nolint:gosec // two's complement by design
		Altitude:   int16(binary.BigEndian.Uint16(b[8:10])),                      //nolint:gosec // two's complement by design
		Angle:      binary.BigEndian.Uint16(b[10:12]),
		Satellites: b[12],
		Speed:      binary.BigEndian.Uint16(b[13:15]),
	}
}

// appendGPS appends the 15-byte GPS element to buf. It fails with
// ErrInvalidPacket when a coordinate is NaN or does not fit the wire integer
// (it does not enforce the geographic range, so any decoded value re-encodes).
func appendGPS(buf []byte, g GPS) ([]byte, error) {
	lon, err := coordToWire("longitude", g.Longitude)
	if err != nil {
		return nil, err
	}
	lat, err := coordToWire("latitude", g.Latitude)
	if err != nil {
		return nil, err
	}
	buf = binary.BigEndian.AppendUint32(buf, uint32(lon))        //nolint:gosec // two's complement by design
	buf = binary.BigEndian.AppendUint32(buf, uint32(lat))        //nolint:gosec // two's complement by design
	buf = binary.BigEndian.AppendUint16(buf, uint16(g.Altitude)) //nolint:gosec // two's complement by design
	buf = binary.BigEndian.AppendUint16(buf, g.Angle)
	buf = append(buf, g.Satellites)
	return binary.BigEndian.AppendUint16(buf, g.Speed), nil
}

func coordToWire(name string, deg float64) (int32, error) {
	v := math.Round(deg * coordScale)
	if math.IsNaN(v) || v > math.MaxInt32 || v < math.MinInt32 {
		return 0, fmt.Errorf("%w: %s %v out of range", ErrInvalidPacket, name, deg)
	}
	return int32(v), nil
}
