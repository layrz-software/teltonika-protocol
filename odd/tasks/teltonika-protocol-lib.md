# teltonika-protocol-lib

Objective: Go library `github.com/layrz-software/teltonika-protocol` (package `teltonika`) that encodes and decodes the Teltonika data sending protocols. Branch: `development`. Delivery: `ask-on-risk`. Test runner: `make test` / `make cover` (go test -race, total coverage >= 90%).

## Specs

Source of truth: `docs/task/TASK.md` (kept local, not committed: its samples hold real device identifiers).

- S1: Library only, "Solo el protocolo por ahora" (no service, no parity yet). Kenny: "prioridad es conseguir el protocolo, luego se hace el servicio y la paridad".
- S2: "el protocolo debe tener sus propios strucs interno, luego en el servicio se hace la paridad". The protocol package has its own internal structs and does NOT mirror the platform/Flespi output.
- S3: Codecs are the ones the wiki describes (https://wiki.teltonika-gps.com/view/Teltonika_Data_Sending_Protocols): Codec 8, 8 Extended, 16, 12, 13, 14, 15, 17.
- S4: "Encode y decode en cada codec".
- S5: "el paquete como tal, y la lib solo encodea y decodea, no tiene servidor tcp o udp".
- S6: "Coverage total del 90%".
- S7: Module/package name `teltonika-protocol`; "usar de referencia wialon-retranslator-protocol como referencia de repositorio publico" (stdlib only, MIT, Makefile, golangci, workflows, CHANGELOG, example/).
- S8: Samples with real identifiers must be anonymised in the public repo ("10. Si").

## Tasks

- [x] T1 (S3,S4,S5) core: go.mod, Codec, errors, CRC-16, frame header/trailer, Framer, Packet/Decode dispatch, IMEI handshake + ack helpers, vetted wiki vectors. Route: inline. Commits 6fa87ee, 9b7e772.
- [x] T2 (S3,S4) AVL codecs 8 / 8E / 16 (`avl.go`). Route: delegated writer (parallel unit A). Commits 79813e2, e360d18; avl.go coverage 100%.
- [x] T3 (S3,S4) GPRS codecs 12 / 13 / 14 / 15 / 17 (`gprs.go`). Route: delegated writer (parallel unit B). Commit 5d4c722; gprs.go coverage 96.8-100% (only the >4 GiB payload guard is untested).
- [x] T4 (S6,S7) fuzz test, README, doc.go, CHANGELOG, LICENSE, Makefile, golangci, workflows, example/, coverage >= 90%. Route: inline. Commits a7c21b4, 50b3b0e, 1737364 and the example commit. `make cover` total 99.8% (>= 90%), 6.3M fuzz execs clean; golangci-lint could not run locally (installed build is go1.26, module needs 1.27.5): CI will run it; end-to-end smoke test of example/ against wiki vectors passed.

## Assumptions (not stated by the user)

- UDP channel framing is out of scope (no server; wiki shows it only as a transport wrapper).
- Altitude is a signed int16; coordinates are signed int32 degrees x 1e7 (wiki gives the formula only as an image).
- Codec 13 timestamp is 4 bytes, treated as Unix seconds (wiki says "milliseconds" but only 4 bytes).
- Codec 8E: N is written as N1+N2+N4+N8 (wiki formula, NX excluded); decode accepts N with or without NX.
- GPRS `Size` = extra fields + payload for every GPRS codec (verified on 12, 14, 15, 17; Codec 13 has no wiki vector, same rule assumed).
- Decode rejects a zero-length IO value in the 8E variable group because Encode cannot write it.
- CRC-16/IBM (ARC): poly 0xA001 reflected, init 0, verified against 12 wiki vectors.

## Log

- L1 (2026-12-16, Kenny via user): "1. Solo el protocolo por ahora, prioridad es conseguir el protocolo, luego se hace el servicio y la paridad / 2. El servicio si, el protocolo no, el protocolo debe tener sus propios strucs interno, luego en el servicio se hace la paridad / 7. Encode y decode en cada codec / 8. Si, el paquete como tal, y la lib solo encodea y decodea, no tiene servidor tcp o udp / 9. Coverage total del 90% / 10. Si / 11. Aja, ese nombre, usar de referencia wialon-retranslator-protocol como referencia de repositorio publico"
- L2: wiki spec read in full; 2 of 14 wiki vectors are typos on the page (Codec 8 ex.3 stray space, Codec 14 nACK wrong IMEI); rebuilt versions verify against their CRC.
- L3: parallel writers T2/T3 ran with disjoint surfaces (avl*.go, gprs*.go); parent checked both diffs against their surface and ran the seam check (full suite, coverage, fuzz) once. Fuzz found nothing; one writer test pinned the old lenient NX behaviour and was updated with the decode fix.
