package teltonika_test

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"fmt"
	"time"

	teltonika "github.com/layrz-software/teltonika-protocol"
)

// A server sends a GPRS command to a device as a Codec 12 packet.
func ExampleGPRSPacket_Encode() {
	p := &teltonika.GPRSPacket{
		CodecID: teltonika.Codec12,
		Type:    teltonika.TypeCommand,
		Payload: []byte("getinfo"),
	}
	frame, err := p.Encode()
	if err != nil {
		panic(err)
	}
	fmt.Printf("%X\n", frame)
	// Output: 000000000000000F0C010500000007676574696E666F0100004312
}

// Decode checks the preamble, the length and the CRC, and returns an
// *AVLPacket or a *GPRSPacket depending on the codec.
func ExampleDecode() {
	frame, _ := hex.DecodeString("000000000000003608010000016B40D8EA30" +
		"010000000000000000000000000000000105021503010101425E0F01F10000601A014E0000000000000000010000C7CF")
	p, err := teltonika.Decode(frame)
	if err != nil {
		panic(err)
	}
	avl := p.(*teltonika.AVLPacket)
	r := avl.Records[0]
	fmt.Println(avl.Codec(), len(avl.Records), r.Timestamp.Format(time.RFC3339), len(r.IO))
	for _, io := range r.IO {
		v, _ := io.Uint64()
		fmt.Printf("IO %d = %d\n", io.ID, v)
	}
	// Output:
	// Codec 8 1 2019-06-10T10:04:46Z 5
	// IO 21 = 3
	// IO 1 = 1
	// IO 66 = 24079
	// IO 241 = 24602
	// IO 78 = 0
}

// A failed check wraps ErrBadData, so one errors.Is detects any malformed input.
func ExampleDecode_badCRC() {
	frame, _ := hex.DecodeString("000000000000000F0C010500000007676574696E666F0100004313")
	_, err := teltonika.Decode(frame)
	fmt.Println(err)
	// Output: teltonika: invalid crc: got 0x00004313, want 0x00004312
}

// The device logs in with its IMEI and the server answers with one byte.
func ExampleEncodeIMEI() {
	login, _ := teltonika.EncodeIMEI("356307042441013")
	imei, _ := teltonika.DecodeIMEI(login)
	fmt.Printf("%X %s\n", login, imei)
	fmt.Printf("%X\n", teltonika.EncodeAck(2))
	// Output:
	// 000F333536333037303432343431303133 356307042441013
	// 00000002
}

// Framer splits a TCP stream into whole frames, even when one read holds
// several of them.
func ExampleNewFramer() {
	a, _ := hex.DecodeString("000000000000000F0C010500000007676574696E666F0100004312")
	b, _ := hex.DecodeString("000000000000000D0C010500000005676574696F01000000CB")
	sc := bufio.NewScanner(bytes.NewReader(append(a, b...)))
	sc.Split(teltonika.NewFramer(teltonika.DefaultMaxFrame).SplitFunc())
	for sc.Scan() {
		p, err := teltonika.Decode(sc.Bytes())
		if err != nil {
			panic(err)
		}
		fmt.Printf("%s %q\n", p.Codec(), p.(*teltonika.GPRSPacket).Payload)
	}
	// Output:
	// Codec 12 "getinfo"
	// Codec 12 "getio"
}
