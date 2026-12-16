package teltonika

// CRC16 returns the CRC-16/IBM (also known as CRC-16/ARC) of data: reflected
// polynomial 0xA001, initial value 0 and no final XOR. Teltonika computes it
// from the Codec ID to the second record count (both included) and stores it
// in a 4-byte field.
func CRC16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		crc ^= uint16(b)
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}
