# Changelog

All notable changes to this project are documented in this file. The format is
based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed

- `ParseGetVer` keeps `Hw` (the model) and `HW` (the hardware revision) apart:
  keys are case-sensitive and `DeviceInfo.Hardware` comes from `Hw` exactly.
  `DeviceInfo` gains `HardwareRevision`, `Modem`, `ID` and `BL`.
- The Codec 13 timestamp stays 4 bytes of Unix **seconds**. The wiki text says
  milliseconds, but a 4-byte field cannot hold milliseconds since 1970 and Codec
  15 and 17 say seconds. Documented in the `GPRSPacket.Timestamp` comment and the
  README, and pinned by a test and a constructed vector
  (`testdata/constructed_vectors.hex`).
- `Reading` now holds a slice (`Flags`), so it, and `IOElement`, can no longer be
  compared with `==`.

### Fixed

- IO 387 (ISO 6709 coordinates, a 34-byte ASCII string such as
  `-412319.2000+1748126.9833+000.123/`) was unknown for the truck models and
  Auto: their variable-length "Manual CAN 17" row accepted any size and then
  failed to read 34 bytes, which stopped the lookup before the generic row. A row
  without a size now fits only the sizes its kind can read (numbers, flags and
  enumerations 1 to 8 bytes, floats 4 or 8, text any), so the lookup falls
  through to the next table. The generator also types the ISO 6709 row as ASCII
  instead of the wiki's HEX, so `Reading.Text` is the string itself.
- An empty value (IO 388 with 0 bytes) is unknown for every model: a numeric
  row has nothing to read and the documented "Module ID 17B" row is 17 bytes.

### Added

- UDP channel protocol: `DecodeUDP`, `EncodeUDP`, `UDPPacket`, `UDPPacketType`
  (`UDPDataAck` 0, `UDPDataNoAck` 1, `UDPAckPacket` 2), `EncodeUDPAck` (wiki
  answer `0005CAFE010501`), `EncodeUDPChannelAck`, `DecodeUDPAck` and `UDPAck`.
  Datagrams carry Codec 8, 8 Extended and 16 arrays with no preamble or CRC.
- Binary SMS with AVL data: `DecodeAVLSMS`, `EncodeAVLSMS` and `AVLSMS` (AVL
  array plus an 8-byte big-endian IMEI).
- The bit-packed 24-position SMS (codec 4): `DecodePositionSMS`,
  `EncodePositionSMS`, `PositionSMS`, `PositionElement`, `NewPositionElement`.
  EET is read as the fixed offset UTC+2 without daylight saving time.
- Fuzz targets `FuzzDecodeUDP`, `FuzzDecodeAVLSMS` and `FuzzDecodePositionSMS`.
- `Decode(frame, opts ...Option)` and `WithModel(Model)`: IO elements of AVL
  records are converted with the table of the device model (default
  `ModelGeneric`, the generic FMB family). The caller supplies the model; the
  library never detects it.
- `IOElement.Param` and `IOElement.Reading`: the meaning (a generated `Param`
  enum named after the Teltonika wiki properties, with `String` and `ParseParam`)
  and the converted value (number with sign and multiplier, bool, enum code and
  label, hex or ASCII text, unit). `Value` is unchanged and `Encode` ignores both.
- `Record.ApplyModel` and `AVLPacket.ApplyModel` to convert records decoded
  without a model, and `DeviceInfo.Model` to resolve a `getver` `Hw` value.
- `PrioritySecurity` (3), listed in "FMXXXX Protocols v2.7" section 1.4 and sent
  by real devices.
- Size-first resolution when a model is given: the model's family row is used
  when it exists and its size matches (`MeaningModel`); otherwise the generic
  FMB row is used when its size matches (`MeaningGenericFallback`). This also
  covers an ID the model lists at a different size (FMC640 IO 69 at 1 byte is
  now the generic GNSS Status instead of unknown). `ModelGeneric` is unchanged.
  New `IOElement.Source` of type `MeaningSource` says where the meaning came
  from; `ApplyModel` follows the same rule. `genparams` emits
  `familyUnconverted` (IDs a family describes without a usable conversion,
  which never fall back).
- `ModelAuto`, for devices whose model is unknown: per element the truck family
  row (the family of `ModelFMC640`) if its size matches, else the generic FMB
  row if its size matches, else unknown. Sources `MeaningAutoPrimary` and
  `MeaningAutoSecondary`. Hand-written constant reserved at `0xFFFF`, code
  `"AUTO"` for `String` and `ParseModel`. `ModelGeneric` stays the default.
- `Reading.Flags` and the generated `Flag` enum (`FlagIgnitionOn`,
  `FlagCarClosed`, `FlagCAN1ConnectionState`, ...; `String`, `ParseFlag`): an IO
  element that resolves to a CAN adapter state-flag IO (38/123, 39/124, 47/132,
  517 to 522) exposes every documented field as `FlagValue{Flag, Value, Label}`,
  cleared bits included. The table is chosen by AVL ID and resolved `Param`
  together, after the size check, so it works for `ModelGeneric`, a known model,
  `ModelAuto` and the generic fallback. `FlagField`, `Flag.Fields` and
  `FlagFields(io)` describe each field (bit, width, mask, meaning, value
  labels, notes, adapters).
- `tools/avlgen genflags` (wired into `go generate`): generates the `Flag` enum
  and the field tables from `spec/flags.json`, and `spec/flags_report.txt`.
- `tools/avlgen genparams` and `make generate`: generate the `Param` enum and the
  per-family conversion tables (33 families for 97 models) from the wiki spec.

## [1.0.2] - 2026-12-17

### Fixed

- `Decode` accepts a zero-length value in the variable-length group of Codec 8
  Extended, and `Encode` writes it back byte for byte. Real devices send it for
  an element with nothing to report (IO 281, the fault codes, with no fault); the
  library used to reject the whole frame. Codec 8 and Codec 16 cannot carry an
  empty value, so `Encode` still returns `ErrInvalidPacket` for it there.

## [1.0.1] - 2026-12-16

### Changed

- `Decode` now returns `ErrBadValue` for an AVL record whose timestamp does not
  fit in a signed 64-bit millisecond count. It used to wrap to a negative time
  that `Encode` then refused.
- `Encode` rejects a GPRS payload that cannot fit in a frame of
  `DefaultMaxFrame` bytes with `ErrInvalidPacket`, before allocating.

### Fixed

- `example/` no longer leaks a goroutine per connection, closes connections
  that do not log in within 10 seconds or stay idle for 5 minutes, and rejects a
  login length other than 15 before allocating a buffer.

## [1.0.0] - 2026-12-16

### Added

- Encoder and decoder for the Teltonika AVL codecs: Codec 8, Codec 8 Extended
  and Codec 16.
- Encoder and decoder for the Teltonika GPRS message codecs: Codec 12, 13, 14,
  15 and 17.
- `Framer` to split a TCP stream into whole data frames, `CRC16`, and the
  IMEI login and record-count acknowledgement helpers (`EncodeIMEI`,
  `DecodeIMEI`, `EncodeAck`, `DecodeAck`).
- Typed errors that all match `ErrBadData`.
- Example TCP receiver under `example/` (its own Go module) that accepts the IMEI
  login, decodes every frame and acknowledges AVL packets.
