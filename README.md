# Teltonika Protocol

[![Go Reference](https://pkg.go.dev/badge/github.com/layrz-software/teltonika-protocol.svg)](https://pkg.go.dev/github.com/layrz-software/teltonika-protocol)

## Description

A stdlib-only Go encoder, decoder and TCP stream framer for the Teltonika data sending protocols. It covers every codec described in the [Teltonika wiki](https://wiki.teltonika-gps.com/view/Teltonika_Data_Sending_Protocols): Codec 8, Codec 8 Extended and Codec 16 (AVL data) and Codec 12, 13, 14, 15 and 17 (GPRS messages).

The library only encodes and decodes. It has no TCP or UDP server, and its structures are its own: converting them into another format is up to the caller.

## Requirements

Go 1.27.5 or higher. There are no third-party dependencies.

## Usage

### Install

```sh
go get github.com/layrz-software/teltonika-protocol
```

The package name is `teltonika`:

```go
import "github.com/layrz-software/teltonika-protocol"
```

### Quick start

#### Receive packets from a device

A device sends its IMEI first (no preamble), then data frames. The server accepts the IMEI with one byte and answers each AVL packet with the number of records it accepted:

```go
imei, err := teltonika.DecodeIMEI(login)
if err != nil {
	return err
}
if _, err := conn.Write([]byte{teltonika.LoginAccept}); err != nil {
	return err
}

sc := bufio.NewScanner(conn)
sc.Buffer(make([]byte, 0, 4096), teltonika.DefaultMaxFrame)
sc.Split(teltonika.NewFramer(teltonika.DefaultMaxFrame).SplitFunc())

for sc.Scan() {
	p, err := teltonika.Decode(sc.Bytes())
	if err != nil {
		log.Printf("bad packet: %v", err) // close the connection, do not ack
		return
	}
	switch p := p.(type) {
	case *teltonika.AVLPacket:
		for _, r := range p.Records {
			log.Printf("%s at %s: lat %f lon %f, %d IO elements", imei, r.Timestamp, r.GPS.Latitude, r.GPS.Longitude, len(r.IO))
		}
		if _, err := conn.Write(teltonika.EncodeAck(uint32(len(p.Records)))); err != nil {
			return
		}
	case *teltonika.GPRSPacket:
		log.Printf("%s sent %s: %q", imei, p.Codec(), p.Payload)
	}
}
if err := sc.Err(); err != nil {
	log.Printf("stream error: %v", err)
}
```

#### Send a command to a device

```go
p := &teltonika.GPRSPacket{
	CodecID: teltonika.Codec12,
	Type:    teltonika.TypeCommand,
	Payload: []byte("getinfo"),
}
frame, err := p.Encode()
if err != nil {
	return err
}
if _, err := conn.Write(frame); err != nil {
	return err
}
```

#### Read IO elements

```go
for _, io := range record.IO {
	if v, ok := io.Uint64(); ok {
		fmt.Printf("IO %d = %d\n", io.ID, v)
	}
}
```

### API overview

| Identifier | Purpose |
|------------|---------|
| `NewFramer(max)`, `Framer.Split`, `Framer.SplitFunc`, `Framer.BadData` | Split a byte stream into whole data frames (`bufio.SplitFunc`) |
| `Decode(frame)` | Decode a full frame (preamble and CRC included) into an `*AVLPacket` or a `*GPRSPacket` |
| `Packet.Encode()` | Serialize a packet into a full frame |
| `AVLPacket`, `Record`, `IOElement`, `GPS`, `Priority`, `Generation` | Data model of Codec 8, 8 Extended and 16 |
| `GPRSPacket`, `MessageType` | Data model of Codec 12, 13, 14, 15 and 17 |
| `Codec`, `Codec8` ... `Codec17` | Codec identifiers |
| `EncodeIMEI`, `DecodeIMEI`, `LoginAccept`, `LoginReject` | IMEI login packet and its answer |
| `EncodeAck`, `DecodeAck` | Record count a server answers to a data packet |
| `CRC16(data)` | CRC-16/IBM used by every data frame |
| `DefaultMaxFrame` | Default maximum frame size |
| `ErrBadData` and the specific `Err...` sentinels | Typed errors |

### Wire format

Every data frame has the same envelope, all integers big-endian:

```
frame = preamble:u32 length:u32 body crc:u32
```

The preamble is always `0x00000000`. `length` is the size of `body`, which starts at the codec identifier and ends with the second record count. `crc` is the CRC-16/IBM (reflected polynomial `0xA001`, initial value 0) of `body`, stored in 4 bytes.

| Codec | ID | Direction | Carries |
|-------|----|-----------|---------|
| Codec 8 | `0x08` | device to server | AVL records, 1-byte IO identifiers |
| Codec 8 Extended | `0x8E` | device to server | AVL records, 2-byte IO identifiers and a variable-length IO group |
| Codec 16 | `0x10` | device to server | AVL records, 2-byte IO identifiers and a generation type |
| Codec 12 | `0x0C` | both | GPRS command or response |
| Codec 13 | `0x0D` | device to server | Timestamped GPRS message |
| Codec 14 | `0x0E` | both | GPRS command or response addressed by IMEI |
| Codec 15 | `0x0F` | device to server | Timestamped GPRS message with the IMEI |
| Codec 17 | `0x11` | device to server | Timestamped COM-port data with a GNSS position |

An AVL record is `timestamp:u64 (ms) priority:u8 gps(15) io`. The GPS element is longitude and latitude as signed 32-bit integers (degrees times 10^7), altitude, angle, satellites and speed. IO elements are grouped by value size (1, 2, 4 and 8 bytes, plus a variable-length group in Codec 8 Extended); `IOElement.Value` holds the raw big-endian bytes.

A GPRS message is `quantity:u8 type:u8 size:u32 extra payload quantity:u8`, where `extra` is a 4-byte Unix timestamp (Codec 13, 15, 17), an 8-byte IMEI of packed digits (Codec 14, 15) or a 15-byte GNSS position (Codec 17).

### Error handling

Every malformed-input error wraps `ErrBadData`:

```go
p, err := teltonika.Decode(frame)
switch {
case err == nil:
	// use p
case errors.Is(err, teltonika.ErrBadCRC):
	// the frame was corrupted
case errors.Is(err, teltonika.ErrBadData):
	// any other malformed input
}
```

The sentinels are `ErrTruncated`, `ErrBadPreamble`, `ErrBadLength`, `ErrFrameTooLarge`, `ErrBadCRC`, `ErrUnknownCodec`, `ErrCountMismatch`, `ErrBadValue`, `ErrTrailingData` and `ErrBadIMEI`. `Packet.Encode` returns `ErrInvalidPacket` (also matching `ErrBadData`) for packets that cannot be serialized. After a framing error, `Framer.BadData` returns the offending bytes, handy for saving a fixture.

## Documentation

The API reference is available on [pkg.go.dev](https://pkg.go.dev/github.com/layrz-software/teltonika-protocol).

The protocol specification is the Teltonika wiki: <https://wiki.teltonika-gps.com/view/Teltonika_Data_Sending_Protocols>

## Who are we? / Want to work with us?

**Layrz, Inc.** is leading the next industrial revolution. We build Layrz, a modular, plug & play IoT platform that helps companies and industries monitor, automate and control their operations in real time, from sensors and alerts to decisions, across Latin America, the United States and Europe.

Want to build with us? Contact us at [sales@layrz.com](mailto:sales@layrz.com) or via WhatsApp at [+(507)-6979-3073](https://wa.me/50769793073?text=From%20teltonika-protocol%20repository.%20Hello).

## License

This project is under MIT License, for more information, check out the `LICENSE`

Copyright © 2026 Layrz, Inc.
