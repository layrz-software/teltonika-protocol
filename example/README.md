# Example: Teltonika TCP receiver

A minimal TCP server that accepts the IMEI login of a device, decodes every
data frame with `teltonika-protocol`, prints a summary and answers each AVL
packet with its record count.

```sh
make run          # listens on :20152
go run . -host 127.0.0.1 -port 20152
```

The library itself has no server: this module only shows how to wire
`DecodeIMEI`, `Framer`, `Decode` and `EncodeAck` together. It lives in its own
Go module (see `go.mod`) so the library keeps no dependency on it.
