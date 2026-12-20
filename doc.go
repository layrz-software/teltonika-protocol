// Package teltonika implements the Teltonika data sending protocols: stream
// framing, packet decoding and packet encoding for Codec 8, Codec 8 Extended,
// Codec 16 (AVL data) and Codec 12, 13, 14, 15, 17 (GPRS messages). It is
// written from the Teltonika wiki
// (https://wiki.teltonika-gps.com/view/Teltonika_Data_Sending_Protocols) and
// depends only on the standard library.
//
// The package only encodes and decodes. It has no TCP or UDP server: reading
// from and writing to the network is up to the caller.
//
// # Receiving
//
// A device opens a TCP connection and sends the IMEI login packet (no
// preamble), which DecodeIMEI decodes. The server answers with LoginAccept or
// LoginReject. Then the device sends data frames: split the stream with
// Framer, decode each token with Decode and answer every AVL packet with
// EncodeAck, the number of records accepted:
//
//	imei, err := teltonika.DecodeIMEI(login)
//	conn.Write([]byte{teltonika.LoginAccept})
//
//	sc := bufio.NewScanner(conn)
//	sc.Buffer(make([]byte, 0, 4096), teltonika.DefaultMaxFrame)
//	sc.Split(teltonika.NewFramer(teltonika.DefaultMaxFrame).SplitFunc())
//	for sc.Scan() {
//		p, err := teltonika.Decode(sc.Bytes())
//		if err != nil {
//			return err // errors.Is(err, teltonika.ErrBadData)
//		}
//		switch p := p.(type) {
//		case *teltonika.AVLPacket:
//			// use p.Records ...
//			conn.Write(teltonika.EncodeAck(uint32(len(p.Records))))
//		case *teltonika.GPRSPacket:
//			// use p.Payload ...
//		}
//	}
//
// # UDP and SMS
//
// DecodeUDP decodes a UDP datagram (channel header, AVL packet header and the
// bare AVL data array) and EncodeUDPAck builds the server answer. DecodeAVLSMS
// and DecodePositionSMS decode the user data of a binary SMS with AVL data and
// of the bit-packed "24 position" SMS (codec 4).
//
// # Sending
//
// Build an AVLPacket or a GPRSPacket and call Encode. A server sends a GPRS
// command as a Codec 12 (or Codec 14) packet of type TypeCommand:
//
//	p := &teltonika.GPRSPacket{
//		CodecID: teltonika.Codec12,
//		Type:    teltonika.TypeCommand,
//		Payload: []byte("getinfo"),
//	}
//	frame, err := p.Encode()
//
// # Commands
//
// Every GPRS command shares that framing. NewCommand and NewCommandIMEI wrap
// any command text in a Codec 12 or Codec 14 packet, and ResponseText reads the
// answer. Catalog lists the 85 commands of the Teltonika wiki, Model.Supports
// tells which of them a model implements, BuildCommand builds the ones without
// arguments and CommandBuilder builds the ones with arguments, validated and
// with the syntax of the model:
//
//	text, err := teltonika.NewCommandBuilder(teltonika.ModelFMC640).GetParam(2004)
//	p, err := teltonika.NewCommand(text)
//
// # Wire format
//
// Every data frame has the same envelope, all integers big-endian:
//
//	frame = preamble:u32 (0) length:u32 body crc:u32
//	body  = codec:u8 ... count:u8
//
// length is the size of body, which starts at the codec identifier and ends
// with the second record count (AVL) or quantity (GPRS). crc is the CRC-16/IBM
// of body (see CRC16) stored in 4 bytes. The layout of the rest of the body
// depends on the codec:
//
//	AVL (8, 8E, 16)  body = codec count record* count
//	                 record = timestamp:u64 (ms) priority:u8 gps(15) io
//	GPRS (12-15, 17) body = codec quantity type:u8 size:u32 extra payload quantity
//
// # Errors
//
// Every malformed-input error wraps ErrBadData, so errors.Is(err, ErrBadData)
// detects any of them, while the specific sentinels such as ErrTruncated or
// ErrBadCRC allow finer handling. Encode reports ErrInvalidPacket.
package teltonika
