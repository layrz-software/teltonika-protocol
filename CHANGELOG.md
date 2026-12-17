# Changelog

All notable changes to this project are documented in this file. The format is
based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project adheres to [Semantic Versioning](https://semver.org/).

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
