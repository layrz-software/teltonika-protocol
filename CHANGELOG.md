# Changelog

All notable changes to this project are documented in this file. The format is
based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.3.0] - 2026-12-20

### Added

- Per-model command support for `ModelFMB130` (63), `ModelFMC150` (45) and `ModelFMM001` (46), from the FMB130, FMC150 and FMM001 pages of the Teltonika wiki. `ModelFMB130` follows the same rule as `ModelFMC125` and `ModelFMC130`. `ModelFMC150` and `ModelFMM001` lack `setdigout`, `cleardigoutprio`, `setigndigout` and the 18 CAN adapter commands (and `ModelFMC150` also `battery`), plus `go2sleep` and `oemreset`.

### Changed

- `Model.Supports`, `Model.Commands` and the typed builders no longer allow all 85 commands for `ModelFMB130`, `ModelFMC150` and `ModelFMM001`; the commands those models do not implement now return `ErrUnsupportedCommand`.

## [1.2.0] - 2026-12-20

### Added

- GPRS command catalog: the `Command` type with 85 `Cmd...` constants, `CommandGroup`, `CommandInfo` (`Syntax`, `RequiresArgs`, `HasResponse`), `Catalog` and `Info`, from the Teltonika wiki pages of the FMC640 and the FMB family.
- `Model.Supports` and `Model.Commands`: per-model command support for `ModelFMC640` (40), `ModelFMC125` and `ModelFMC130` (63), `ModelFMB920` and `ModelFMC920` (49). `ModelGeneric`, `ModelAuto` and unlisted models allow all 85.
- Generic builders `NewCommand` (Codec 12) and `NewCommandIMEI` (Codec 14), `ResponseText`, and `BuildCommand`, `BuildCommandIMEI` and `CommandText` for argument-less commands.
- `CommandBuilder` (`NewCommandBuilder(model)`): typed, validated and model-aware builders that return the command text for either codec: `ReadIO`, `GetParam`, `SetParam`, `Flush`, `SetDigOut`, `SetIgnDigOut`, `ClearDigOutPrio`, `OdoSet`, `GetIMEICCID`, `OnDemandTracking`, `BTGetList`, `BTVisible`, `BTRelease`, `BTUnpair`, `SetKey`, `DelKey`, `BBRead`, `BBInfo`, `LVCANSetProg`, `LVCANSimpleTacho`, `LVCANClear`, `LVCANSettingSet`, `LVCANSettingGet`, `OBDOEMDataSourceGet` and `OBDOEMDataSourceSet`.
- `ErrUnsupportedCommand` and `ErrCommandNAck`.
- The [Commands wiki page](https://github.com/layrz-software/teltonika-protocol/wiki/Commands): sources, command sets, per-model table, argument differences and firmware minimums.
- The [Compatibility list wiki page](https://github.com/layrz-software/teltonika-protocol/wiki/Compatibility-list): FMC640, FMC920, FMC130 and FMC150 verified on real devices, RUTX12 tested with partial results, and a disclaimer that the library follows the official Teltonika wiki and is virtually compatible with every Teltonika model.
- The [How to implement wiki page](https://github.com/layrz-software/teltonika-protocol/wiki/How-to-implement): a simple TCP or UDP server with the decoders.

## [1.1.0] - 2026-12-17

### Added

- Per-model decoding: `Decode(frame, opts ...Option)` with `WithModel(Model)`,
  the device `Model` enum (`ModelGeneric` is the default, `ModelAuto` is for
  devices of unknown model, reserved at `0xFFFF`, code `"AUTO"`). The caller
  supplies the model; the library never detects it.
- `IOElement.Param`, `IOElement.Reading` and `IOElement.Source`: the meaning (the
  generated `Param` enum, with `String` and `ParseParam`), the converted value
  (number, bool, enum label, hex or ASCII text, unit) and where the meaning came
  from (`MeaningSource`). `Value` is unchanged and `Encode` ignores all three.
- `Record.ApplyModel` and `AVLPacket.ApplyModel` to convert records decoded
  without a model.
- Generic fallback and size-first resolution: the model's family row is used when
  its size matches, otherwise the generic FMB row, otherwise the element is
  unknown (`MeaningModel`, `MeaningGenericFallback`, `MeaningAutoPrimary`,
  `MeaningAutoSecondary`). `ModelGeneric` behaves as before.
- Named CAN state-flag bits: `Flag` enum (`String`, `ParseFlag`) and
  `Reading.Flags` (`FlagValue{Flag, Value, Label}`) for IO 38/123, 39/124,
  47/132 and 517 to 522, with `FlagField`, `Flag.Fields` and `FlagFields(io)`
  describing each field.
- `NewGetVerCommand`, `ParseGetVer` and `DeviceInfo` (`Model`, `Hardware`,
  `HardwareRevision`, `Modem`, `ID`, `BL`) for the Codec 12 `getver` command.
  Keys are case-sensitive: `Hw` is the model and `HW` the hardware revision.
- `PrioritySecurity` (3), listed in "FMXXXX Protocols v2.7" and sent by real
  devices.
- UDP channel protocol: `DecodeUDP`, `EncodeUDP`, `UDPPacket`, `UDPPacketType`,
  `EncodeUDPAck`, `EncodeUDPChannelAck`, `DecodeUDPAck` and `UDPAck`.
- Binary SMS with AVL data: `DecodeAVLSMS`, `EncodeAVLSMS` and `AVLSMS`.
- Bit-packed 24-position SMS: `DecodePositionSMS`, `EncodePositionSMS`,
  `PositionSMS`, `PositionElement` and `NewPositionElement`. EET is read as the
  fixed offset UTC+2 without daylight saving time.
- Fuzz targets `FuzzDecodeUDP`, `FuzzDecodeAVLSMS` and `FuzzDecodePositionSMS`.
- `tools/avlgen` (its own Go module) to regenerate the AVL tables from the
  Teltonika wiki: `genparams` (the `Param` enum and the per-family conversion
  tables, 33 families for 97 models), `genflags` (the `Flag` enum and field
  tables from `spec/flags.json`), wired into `go generate` and `make generate`.

### Changed

- **Breaking-ish:** `Reading` holds a slice (`Flags`), so it, and therefore
  `IOElement`, can no longer be compared with `==`.
- The Codec 13 timestamp stays 4 bytes of Unix **seconds**. The wiki text says
  milliseconds, but a 4-byte field cannot hold milliseconds since 1970 and Codec
  15 and 17 say seconds. Documented in the `GPRSPacket.Timestamp` comment and the
  README, and pinned by a test and a constructed vector.

### Fixed

- IO 387 (ISO 6709 coordinates, a 34-byte ASCII string) was unknown for the truck
  models and Auto. A row without a size now fits only the sizes its kind can
  read, so the lookup falls through to the next table, and the generator types
  the row as ASCII so `Reading.Text` is the string itself.
- An empty value (IO 388 with 0 bytes) is unknown for every model.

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

[unreleased]: https://github.com/layrz-software/teltonika-protocol/compare/v1.3.0...HEAD
[1.3.0]: https://github.com/layrz-software/teltonika-protocol/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/layrz-software/teltonika-protocol/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/layrz-software/teltonika-protocol/compare/v1.0.2...v1.1.0
[1.0.2]: https://github.com/layrz-software/teltonika-protocol/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/layrz-software/teltonika-protocol/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/layrz-software/teltonika-protocol/releases/tag/v1.0.0
