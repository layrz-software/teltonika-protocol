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

#### Receive over UDP

A UDP datagram is not a TCP frame: it has a channel header (length, packet ID, packet type), the AVL packet header (AVL packet ID and the IMEI) and then the bare AVL data array, with no preamble, data length or CRC. `DecodeUDP` decodes Codec 8, 8 Extended and 16 datagrams and the server answers with `EncodeUDPAck`:

```go
p, err := teltonika.DecodeUDP(datagram) // accepts opts like WithModel
if err != nil {
	return err
}
// p.IMEI, p.AVL.Records ...
conn.WriteTo(teltonika.EncodeUDPAck(p.PacketID, p.AVLPacketID, uint8(len(p.AVL.Records))), addr)
```

The wiki answer to packet `0xCAFE`, AVL packet 5 and one record is `0005CAFE010501`. The packet type is `UDPDataAck` (0, needs a channel acknowledgment, answered with `EncodeUDPChannelAck`: `0003 <id> 02`), `UDPDataNoAck` (1) or `UDPAckPacket` (2, an empty payload). `EncodeUDP` builds a datagram (round trips) and `DecodeUDPAck` reads the server answer.

The Codec 8 and Codec 8E UDP examples of the wiki (oldid 117149) are decoded, re-encoded byte for byte and answered with `0005CAFE010501` and `0005CAFE010701`. The wiki's Codec 16 UDP example is inconsistent: its length field is `0x015B` (347) for a 72-byte payload (`0x0048`), and its breakdown table gives AVL packet ID `07` and Number of Data `01`, while the stream has `01` in the AVL packet ID position and `07` after the codec byte. `DecodeUDP` rejects it with `ErrBadLength`; with only the length corrected it still fails with `ErrTruncated`, because the first Number of Data (7) disagrees with the trailing one (1). Swapping the two bytes, as the table says, makes it a valid one-record Codec 16 packet (event 239, 5 IO elements). The library does not accept the example as printed.

#### Receive over SMS

Two SMS formats are supported, both decoded from the TP-UD (user data) bytes:

- Binary SMS with AVL data: an AVL data array (Codec 8, 8 Extended or 16, no preamble or CRC) followed by the IMEI as an 8-byte big-endian integer. `DecodeAVLSMS` and `EncodeAVLSMS`, with the `AVLSMS` type.
- The bit-packed "24 position" SMS (codec ID 4): `DecodePositionSMS` and `EncodePositionSMS`, with `PositionSMS` and `PositionElement`. Bits are numbered from the least significant bit of the first byte; the message is `CodecID:8 Timestamp:35 ElementCount:5`, the elements, zero padding to a byte and the IMEI (64 bits). The timestamp counts seconds since 2000-01-01 00:00 EET, read as the fixed offset UTC+2 with no daylight saving time (so the epoch is 1999-12-31 22:00 UTC); element `i` is one hour after element `i-1`. An element is `Valid:1`, and when valid `Differential:1`, either two 14-bit differences from the previous valid element or an absolute 21-bit longitude and 20-bit latitude, and an 8-bit speed. An invalid element is a single zero bit. Coordinates are kept as the raw integers (the source of truth when encoding) and as degrees (`lon * 360 / (2^21 - 1) - 180`, `lat * 180 / (2^20 - 1) - 90`). Two details are assumptions, listed in the `PositionSMS` documentation: the IMEI is little-endian like every other field of the bit stream, and the padding bits are ignored when decoding.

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

#### Send a typed command

Every GPRS command uses the same Codec 12 frame, so the generic builders take the command text and the typed builders return validated text for the commands that have arguments. The text goes into Codec 12 (`NewCommand`) or Codec 14, addressed by IMEI (`NewCommandIMEI`).

```go
// An argument-less command, checked against the device model.
p, err := teltonika.BuildCommand(teltonika.ModelFMB920, teltonika.CmdGetInfo)

// A command with arguments. The builder picks the syntax of the model:
// odoset takes kilometers on an FMB family model and meters on the FMC640,
// and the caller always passes meters.
text, err := teltonika.NewCommandBuilder(teltonika.ModelFMB920).OdoSet(123000) // "odoset:123"
p, err = teltonika.NewCommand(text)                       // Codec 12
p, err = teltonika.NewCommandIMEI("352093081452251", text) // Codec 14

// Read the answer as text.
reply, err := teltonika.ResponseText(answer) // ErrCommandNAck when a Codec 14 device refused
```

`Model.Supports(cmd)` and `Model.Commands()` say what a model implements (FMC640: 40 commands, FMB130, FMC125 and FMC130: 63, FMC150: 45, FMM001: 46, FMB920 and FMC920: 49, `ModelGeneric`, `ModelAuto` and unlisted models: all 85); a typed builder or `BuildCommand` returns `ErrUnsupportedCommand` for the rest. The catalog (`Catalog`, `Info`) tells the section, the syntax and whether the device answers. See [the Commands wiki page](https://github.com/layrz-software/teltonika-protocol/wiki/Commands) for the sources, the per-model table and the argument differences. Responses stay raw text; only `getver` has a parser.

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

Resolution is size first, and depends on the model you pass:

| Mode | When to use it | Order of tables (a row only counts when its size matches the value; a variable-size row accepts any) | `IOElement.Source` |
| --- | --- | --- | --- |
| `ModelGeneric` (default, zero value) | Nothing is known about the device, or it is a generic FMB | The generic FMB table only | `MeaningModel`, else `MeaningNone` |
| A device model, for example `ModelFMC640` | The model is known | (1) the model's family row; (2) the generic FMB row, both for an ID the model does not list and for one it lists at another size; (3) unknown | `MeaningModel`, `MeaningGenericFallback`, else `MeaningNone` |
| `ModelAuto` | The device is not in your registry and its model is unknown | (1) the truck family row (the family of `ModelFMC640`); (2) the generic FMB row; (3) unknown | `MeaningAutoPrimary`, `MeaningAutoSecondary`, else `MeaningNone` |

`ModelAuto` is a hand-written constant reserved at the top of the `Model` range (`0xFFFF`), so it never collides with a generated model and its value is stable; its code is `"AUTO"` for `String` and `ParseModel`. The truck family goes first because, on unregistered devices, it resolves far more elements correctly than the generic table, which clashes with it on many IDs of the same size. `ModelGeneric` and models that share the generic table have no fallback. The one case where the generic row is not tried is an ID the model's page lists without a usable conversion (`familyUnconverted`): the table has no row to compare the size with, so the generic meaning could be a wrong one.

`IOElement.Source` (`MeaningSource`) tells which path gave the meaning. `MeaningGenericFallback` and `MeaningAutoSecondary` mean the generic meaning, not one the model's page documents. `ApplyModel` follows the same rules. For example, the FMC150 page lacks IO 123, 132, 517 and 518 (CAN state flags), so an 8-byte IO 132 decodes as `ParamSecurityStateFlags` with `Source == MeaningGenericFallback`; an FMC640 IO 51 of 1 byte keeps its own `ParamDigitalOutput4` (`MeaningModel`), but a 2-byte IO 51 or a 1-byte IO 69 (the truck table has IO 69 at 2 bytes) takes the generic row (`ParamControlModuleVoltage`, `ParamGNSSStatus`).

`Param` is the library's own nomenclature, generated from the wiki property names: `ParamTotalOdometer` is "total_odometer", `ParamBLETemperature1` is "ble_temperature_1". There is one constant per distinct name, shared by every model that documents the property, whatever its AVL ID. The numeric values change between releases: persist `Param.String()` and read it back with `ParseParam`. Mapping these names to another system's names is the receiver's job.

`Reading` holds the value as the wiki describes it. `Kind` says which fields are set: `ReadingNumber` (`Number` with sign and multiplier applied, in `Unit`, plus `Raw`), `ReadingBool` (`Bool`), `ReadingEnum` (`Raw` code and `Label`) or `ReadingText` (`Text`, upper-case hex or ASCII). An element the model does not know, or whose size differs from the documented one, keeps `ParamUnknown` and `ReadingNone`. Nothing is synthesized: there are no combined masks, no position parameters and no alarm flags. `Reading` holds a slice (`Flags`), so it is no longer comparable with `==`; use `reflect.DeepEqual` or compare its fields.

#### Read the CAN adapter state flags

Some IOs are bit fields: the CAN adapter state flags (Control State Flags, Security State Flags, Indicator State Flags, Agricultural, Utility and Cistern State Flags: IO 38/123, 39/124, 47/132, 517 to 522). When an element resolves to one of them, its `Reading.Flags` holds one `FlagValue{Flag, Value, Label}` for **every** field the wiki documents for that table, so a cleared bit reads `Value == 0` ("not closed") instead of being absent:

```go
for _, io := range p.(*teltonika.AVLPacket).Records[0].IO {
	for _, f := range io.Reading.Flags {
		switch f.Flag {
		case teltonika.FlagCarClosed, teltonika.FlagIgnitionOn:
			fmt.Println(f.Flag, f.Value == 1)
		case teltonika.FlagCAN1ConnectionState:
			fmt.Println(f.Value, f.Label) // 0 to 3, "CAN1 connected, currently data is received"
		}
	}
}
```

When it applies: the table is chosen by AVL ID **and** the `Param` the element resolved to (for example IO 132 with `ParamSecurityStateFlags` or `ParamLVCANSecurityStateFlags`), never by AVL ID alone, because the same ID means something else elsewhere (ID 38 is "Timing Advance", 1 byte, on the generic table; ID 123 is "Tachograph Performance" on the truck family). The row has already been matched against the value size, so the flags are decoded exactly where a model (or the generic fallback, or `ModelAuto`) documents the property as state flags with the size the table needs (4 bytes for 38/123, 8 for the others). Every other element has `Flags == nil`.

`Flag` is the library's own nomenclature, generated from the wording of the wiki cells (`FlagIgnitionOn` is "ignition_on", `FlagCAN1ConnectionState` is "can_1_connection_state"), with `String` and `ParseFlag`; persist the name, not the number. A bit that several tables word the same is one `Flag` in each (`FlagIgnitionOn` is bit 25 of IO 132 and bit 8 of IO 517); the position is in the `FlagField` (`Flag.Fields()`, or `FlagFields(io)` for the whole table of an IO: bit, width, mask, wiki meaning, value labels, notes, adapters). A multi-bit field is kept per table generation, because the same field encodes its values differently (`FlagCAN1ConnectionState` of IO 132 is not that of IO 517, which is `FlagCAN1ConnectionStateP4`). `Value` is the field shifted down and masked, so the high nibble of IO 132 reads 8, labelled "CAN module goes to sleep mode" (the wiki prints it in place as 128). `Label` is set when the table enumerates the value, including the two states of a bit such as `FlagWorkingModeBusiness` (0 "private mode", 1 "business mode"). Bits the wiki does not document (bits 56 to 63 of IO 132, for example) are not reported.

### API overview

| Identifier | Purpose |
|------------|---------|
| `NewFramer(max)`, `Framer.Split`, `Framer.SplitFunc`, `Framer.BadData` | Split a byte stream into whole data frames (`bufio.SplitFunc`) |
| `Decode(frame, opts...)` | Decode a full frame (preamble and CRC included) into an `*AVLPacket` or a `*GPRSPacket` |
| `WithModel(model)`, `Option` | Choose the device model whose table converts the IO elements (default `ModelGeneric`; `ModelAuto` for unknown models) |
| `Model`, `ParseModel`, `DeviceInfo.Model` | Generated device model enum; resolve a `getver` answer to it |
| `Param`, `ParseParam`, `Reading`, `ReadingKind` | Meaning and converted value of an IO element (`IOElement.Param`, `IOElement.Reading`) |
| `Record.ApplyModel`, `AVLPacket.ApplyModel` | Convert already decoded records with another model |
| `Packet.Encode()` | Serialize a packet into a full frame |
| `AVLPacket`, `Record`, `IOElement`, `GPS`, `Priority`, `Generation` | Data model of Codec 8, 8 Extended and 16 |
| `GPRSPacket`, `MessageType` | Data model of Codec 12, 13, 14, 15 and 17 |
| `Codec`, `Codec8` ... `Codec17` | Codec identifiers |
| `EncodeIMEI`, `DecodeIMEI`, `LoginAccept`, `LoginReject` | IMEI login packet and its answer |
| `EncodeAck`, `DecodeAck` | Record count a server answers to a data packet |
| `DecodeUDP`, `EncodeUDP`, `UDPPacket`, `UDPPacketType` | UDP channel datagram: channel header, AVL packet header and the bare AVL array |
| `EncodeUDPAck`, `DecodeUDPAck`, `EncodeUDPChannelAck`, `UDPAck` | Server answers to a UDP datagram |
| `DecodeAVLSMS`, `EncodeAVLSMS`, `AVLSMS` | Binary SMS with AVL data: AVL array plus an 8-byte big-endian IMEI |
| `DecodePositionSMS`, `EncodePositionSMS`, `PositionSMS`, `PositionElement`, `NewPositionElement` | Bit-packed 24-position SMS (codec 4) |
| `ParseGetVer`, `DeviceInfo`, `NewGetVerCommand` | `getver` command and its parsed answer |
| `NewCommand`, `NewCommandIMEI`, `ResponseText` | Generic Codec 12 / Codec 14 command packets and the text of an answer |
| `Command`, `Cmd...`, `CommandGroup`, `CommandInfo`, `Catalog`, `Info` | Catalog of the 85 GPRS commands: wire name, section, syntax, response |
| `Model.Supports`, `Model.Commands` | Which commands a model implements |
| `BuildCommand`, `BuildCommandIMEI`, `CommandText` | Argument-less catalog commands, checked against the model |
| `CommandBuilder`, `NewCommandBuilder` | Typed, model-aware builders for the commands with arguments (`ReadIO`, `GetParam`, `SetParam`, `Flush`, `SetDigOut`, `OdoSet`, ...) |
| `ErrUnsupportedCommand`, `ErrCommandNAck` | Command not available on the model; Codec 14 NAck |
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

A GPRS message is `quantity:u8 type:u8 size:u32 extra payload quantity:u8`, where `extra` is a 4-byte Unix timestamp in **seconds** (Codec 13, 15, 17), an 8-byte IMEI of packed digits (Codec 14, 15) or a 15-byte GNSS position (Codec 17).

The Codec 13 timestamp is read as seconds. The wiki text of Codec 13 says milliseconds, but a 4-byte field cannot hold milliseconds since 1970 (2^32 ms is under 50 days), and Codec 15 and 17, which carry the same field, say seconds. The package reads and writes seconds for the three codecs; `testdata/constructed_vectors.hex` holds a Codec 13 vector built from the layout (the wiki has none).

### The `getver` answer

`ParseGetVer` splits the reply into case-sensitive `Key:value` pairs. Newer firmware sends both `Hw:` (the model) and `HW:` (the hardware revision), for example `... Modem:EG91EXGAR08A03M1G Hw:FMC640 HW:13 SPC:1(0)`: `DeviceInfo.Hardware` is exactly `Hw` (`FMC640`, which `DeviceInfo.Model` resolves), `DeviceInfo.HardwareRevision` is `HW` (`13`), and `Modem`, `ID` and `BL` have their own fields. `Raw` keeps every key as sent.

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

### CAN adapter state-flag bits

The bit layout of the flag IOs (47, 123, 132, 517-522, 38, 39 and 124) is not on the per-model pages. It lives under "CAN Adapter State Flags" on the `FMB120 CAN adapters` page (the older `FMB140 CAN adapters` page, which the rows link to, was rewritten and only lists the supported adapter).

`make wiki-fetch-extra` (`go run . fetch-extra -follow -out wiki-html/extra`) downloads, as rendered HTML with the same politeness, retries and manifest format as the main fetch, into `tools/avlgen/wiki-html/extra`: `FMB120 CAN adapters`, `FMB140 CAN adapters`, `LV-CAN200` and `ALL-CAN300` (the last three optional). With `-follow`, a second pass fetches (optional, at most 25) the pages those link to whose title contains "CAN adapter" or "Flags", discovered offline from the downloaded HTML. `-titles "A,B"` fetches the given titles instead and merges them into the manifest; `-dry-run` prints the URLs.

`make wiki-parse-flags` (`go run . parse-flags -in wiki-html/extra -out spec`) writes the committed `tools/avlgen/spec/flags.json`: one table per flag table of the page, with the AVL IDs it applies to (`ios`; a P2 table lists the plain and LVCAN IDs, for example 47 and 132) and its bits. Each bit is `{byte, bit, width, mask, meaning, values, notes, adapters}`:

- `byte` 0 is the **least significant** byte of the big-endian value and `bit` is the **global** bit index (byte*8 + bit in the byte, 0 = least significant bit), exactly as the wiki prints them. Evidence: IO 132 = `00 80 00 00 30 00 00 05` is "doors locked" and the same value without `30` is unlocked, "count 28'th bit from the back": bit 28 is byte 3, mask 0x10, "car is closed" (the 0x30 byte is also bit 29, "car is closed by factory's remote control"). It is 0-based: a 1-based count would point at a bit neither sample sets. `TestWorkedExampleIO132` pins this.
- `width` is 1, or more for a multi-bit field (the 2-bit CAN1/CAN2/CAN3 connection states, the nibble fields); `values` then lists the labelled values as the wiki prints them (`[value, label]`). A one-bit row that spells out both states ("1 - business mode, 0 - private mode") also gets `values`, so the inverted private/business meaning is kept.
- `mask` is the mask inside the byte, `notes` holds firmware remarks such as "from 03.25.15.Rev.142", and `adapters` lists which of LVCAN, ALLCAN and CAN-CONTROL report the bit (the check mark columns).

Columns are found by header label (Byte, Bit, Value bitmasks or Mask, an optional Description, one column per adapter); the single "Value bitmasks" cell is split at every `0x..` marker, with or without a dash or a separator; tables nested inside layout tables are read; titles come from a title row, caption or heading ("Security state Flags P2", "Control State Flags P4", ..., also the abbreviations SSF, CSF, ISF, ASF, USF). Wikitext tables (`{|`, `!`, `|-`) are read too, also from `wiki-html/extra/history/`. It fails with a clear message when no table is found or when a `-require` IO (default `123,132,517,518,519`) has none.

If the page moves again, `make wiki-search-flags` (`go run . search -fetch -out wiki-html/extra`) runs a full-text search (`list=search`) for the flag names and abbreviations and saves each hit. `go run . history` (`make wiki-history-flags`) can list and download old revisions of a page, but the wiki currently answers HTTP 403 to both `prop=revisions` and `action=history` for this client, so it is not part of the recommended sequence; it reports that refusal, and explicit `-rev` ids still work.

`make generate` (`go generate ./...`) regenerates, from that spec:

- `model_gen.go`, the `Model` enum (`ModelGeneric` is the zero value, then one constant per model, plus `String` and `ParseModel`, which also know the hand-written `ModelAuto` of `model.go`);
- `param_gen_*.go` and `param_names_gen.go`, the `Param` enum (`ParamUnknown` is zero, then one constant per distinct wiki property name, sorted by its snake_case name); two names that give the same Go identifier are told apart with an `X2`, `X3` suffix in sorted order (the report lists them);
- `flag_gen_*.go`, `flag_names_gen.go` and `flag_tables_gen.go` (the `genflags` subcommand, from `spec/flags.json`, `rows.json` and `models.json`): the `Flag` enum, one constant per distinct bit meaning, and the field tables and bindings that `Reading.Flags` uses; `tools/avlgen/spec/flags_report.txt` lists the identifier collisions, the multi-bit fields renamed by table generation, the flags shared by several tables and the bindings;
- `params_gen_models.go` and `params_gen_rows_*.go`, the conversion tables: the 97 models collapse into 33 families with identical tables, each family lists its rows (AVL ID, expected size, `Param`, kind, signedness, multiplier, unit and enumeration labels) from a shared pool of distinct rows. IDs above 65535 cannot be sent on the wire and are skipped.

`tools/avlgen/spec/params_report.txt` summarises the run (counts, identifier collisions, names shared by several AVL IDs of one family). The `wiki-html` and `wiki` directories are fetched sources and are not committed; `spec` and the generated files are.

## Documentation

The API reference is available on [pkg.go.dev](https://pkg.go.dev/github.com/layrz-software/teltonika-protocol).

The GPRS command catalog, its sources and the per-model support are described in [the Commands wiki page](https://github.com/layrz-software/teltonika-protocol/wiki/Commands). The models tested on real devices are listed in the [Compatibility list](https://github.com/layrz-software/teltonika-protocol/wiki/Compatibility-list).

The protocol specification is the Teltonika wiki: <https://wiki.teltonika-gps.com/view/Teltonika_Data_Sending_Protocols>

## Who are we? / Want to work with us?

**Layrz, Inc.** is leading the next industrial revolution. We build Layrz, a modular, plug & play IoT platform that helps companies and industries monitor, automate and control their operations in real time, from sensors and alerts to decisions, across Latin America, the United States and Europe.

Want to build with us? Contact us at [sales@layrz.com](mailto:sales@layrz.com) or via WhatsApp at [+(507)-6979-3073](https://wa.me/50769793073?text=From%20teltonika-protocol%20repository.%20Hello).

## License

This project is under MIT License, for more information, check out the `LICENSE`

Copyright © 2026 Layrz, Inc.
