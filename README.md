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

#### Read what an IO element means

Every IO element carries its raw `Value` (lossless, and what `Encode` uses) and, when the device model documents it, a `Param` and a converted `Reading`. Tell `Decode` which model sent the frame; the library never detects it, so look the model up in your own registry (or resolve a `getver` answer with `DeviceInfo.Model`):

```go
p, err := teltonika.Decode(frame, teltonika.WithModel(teltonika.ModelFMC640))
for _, io := range p.(*teltonika.AVLPacket).Records[0].IO {
	switch io.Param {
	case teltonika.ParamTotalMileageCounted: // IO 16, 4 bytes, "m"
		fmt.Println(io.Reading.Number, io.Reading.Unit)
	case teltonika.ParamDigitalOutput4: // IO 51 on this family
		fmt.Println(io.Reading.Bool)
	case teltonika.ParamUnknown:
		// the model does not describe it (or with another size): use io.Value
	}
}
```

Without `WithModel` the model is `ModelGeneric`, the generic FMB table (the plain wiki table). A model that shares its table with others (97 models make 33 families) uses its family's table. To convert packets that were decoded before the model was known, call `packet.ApplyModel(model)` (or `Record.ApplyModel`).

`Param` is the library's own nomenclature, generated from the wiki property names: `ParamTotalOdometer` is "total_odometer", `ParamBLETemperature1` is "ble_temperature_1". There is one constant per distinct name, shared by every model that documents the property, whatever its AVL ID. The numeric values change between releases: persist `Param.String()` and read it back with `ParseParam`. Mapping these names to another system's names is the receiver's job.

`Reading` holds the value as the wiki describes it. `Kind` says which fields are set: `ReadingNumber` (`Number` with sign and multiplier applied, in `Unit`, plus `Raw`), `ReadingBool` (`Bool`), `ReadingEnum` (`Raw` code and `Label`) or `ReadingText` (`Text`, upper-case hex or ASCII). An element the model does not know, or whose size differs from the documented one, keeps `ParamUnknown` and `ReadingNone`. Nothing is synthesized: there are no combined masks, no position parameters and no alarm flags.

### API overview

| Identifier | Purpose |
|------------|---------|
| `NewFramer(max)`, `Framer.Split`, `Framer.SplitFunc`, `Framer.BadData` | Split a byte stream into whole data frames (`bufio.SplitFunc`) |
| `Decode(frame, opts...)` | Decode a full frame (preamble and CRC included) into an `*AVLPacket` or a `*GPRSPacket` |
| `WithModel(model)`, `Option` | Choose the device model whose table converts the IO elements (default `ModelGeneric`) |
| `Model`, `ParseModel`, `DeviceInfo.Model` | Generated device model enum; resolve a `getver` answer to it |
| `Param`, `ParseParam`, `Reading`, `ReadingKind` | Meaning and converted value of an IO element (`IOElement.Param`, `IOElement.Reading`) |
| `Record.ApplyModel`, `AVLPacket.ApplyModel` | Convert already decoded records with another model |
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

## Generating the AVL tables

The IO meanings per device model come from the Teltonika wiki pages named `<MODEL>_Teltonika_Data_Sending_Parameters_ID`. The `tools/avlgen` module (separate from the library, so the library keeps no dependencies) downloads their raw wikitext:

```sh
make wiki-fetch
# or: cd tools/avlgen && go run . fetch -out wiki
```

It lists the wiki pages through the MediaWiki API, then downloads each one from the first source that works: `index.php?title=<T>&action=raw` (wikitext), falling back to the rendered `/view/<T>` page (HTML). A 401/403 moves on to the next source without retrying, and the source that worked is tried first for the remaining pages. Files land in `tools/avlgen/wiki` as `<Title>.wikitext` or `<Title>.html`, plus a `manifest.json` with title, file, format, source, revision id (`prop=info`; 0 when the API refuses it), fetch time and SHA-256, which is what identifies the content. It sends a generic `teltonika-protocol-avlgen` User-Agent, makes one request at a time with a pause between them, and retries 429/5xx and network errors with backoff. Use `-dry-run` to print the URLs without touching the network; `-delay`, `-retries`, `-out` and `-api` tune the rest.

Most model pages are a one-line template call (for example `{{Template:ATX Data Sending Parameters ID|model=ATM774}}`) that the wiki expands per model, so the raw wikitext is not the table. `make wiki-fetch-html` (`fetch -source view -out wiki-html`) downloads the rendered pages instead, which is the input for the generator. `-source auto|raw|view` picks the source (default `auto`). When the raw wikitext is a single template call, the manifest entry records `template` and `template_args` (the model to family map). `go run . templates -in wiki` rebuilds that information offline from existing `.wikitext` files and writes `wiki/templates.json` (`-out -` prints it).

### Parsing the pages into the spec

`make wiki-parse` (`cd tools/avlgen && go run . parse -in wiki-html -out spec`) reads every rendered page and writes the committed, de-duplicated specification to `tools/avlgen/spec`: `rows.json` holds the unique parameter definitions (name, size, type, bounds, multiplier, units, description, enum, group) and `models.json` lists, per model, which definition each AVL ID uses. A page documents its own model, so every row on a page applies to that model; the HW Support list only chooses between several different rows for the same ID. `-anomalies file` writes every parse anomaly. `go run . stats` prints the measurements (rows per model, IDs whose meaning differs, families of identical models).

`make generate` (`go generate ./...`) regenerates, from that spec:

- `model_gen.go`, the `Model` enum (`ModelGeneric` is the zero value, then one constant per model, plus `String` and `ParseModel`);
- `param_gen_*.go` and `param_names_gen.go`, the `Param` enum (`ParamUnknown` is zero, then one constant per distinct wiki property name, sorted by its snake_case name); two names that give the same Go identifier are told apart with an `X2`, `X3` suffix in sorted order (the report lists them);
- `params_gen_models.go` and `params_gen_rows_*.go`, the conversion tables: the 97 models collapse into 33 families with identical tables, each family lists its rows (AVL ID, expected size, `Param`, kind, signedness, multiplier, unit and enumeration labels) from a shared pool of distinct rows. IDs above 65535 cannot be sent on the wire and are skipped.

`tools/avlgen/spec/params_report.txt` summarises the run (counts, identifier collisions, names shared by several AVL IDs of one family). The `wiki-html` and `wiki` directories are fetched sources and are not committed; `spec` and the generated files are.

## Documentation

The API reference is available on [pkg.go.dev](https://pkg.go.dev/github.com/layrz-software/teltonika-protocol).

The protocol specification is the Teltonika wiki: <https://wiki.teltonika-gps.com/view/Teltonika_Data_Sending_Protocols>

## Who are we? / Want to work with us?

**Layrz, Inc.** is leading the next industrial revolution. We build Layrz, a modular, plug & play IoT platform that helps companies and industries monitor, automate and control their operations in real time, from sensors and alerts to decisions, across Latin America, the United States and Europe.

Want to build with us? Contact us at [sales@layrz.com](mailto:sales@layrz.com) or via WhatsApp at [+(507)-6979-3073](https://wa.me/50769793073?text=From%20teltonika-protocol%20repository.%20Hello).

## License

This project is under MIT License, for more information, check out the `LICENSE`

Copyright © 2026 Layrz, Inc.
