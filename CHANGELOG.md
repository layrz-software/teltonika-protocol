# Changelog

All notable changes to this project are documented in this file. The format is
based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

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
