package main

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net"
	"time"

	teltonika "github.com/layrz-software/teltonika-protocol"
)

const (
	// loginTimeout bounds how long a new connection may take to send its IMEI.
	loginTimeout = 10 * time.Second
	// idleTimeout closes a connection that sends nothing for this long.
	idleTimeout = 5 * time.Minute
	// imeiLength is the only login length the protocol allows.
	imeiLength = 15
)

// handle serves one device: it reads the IMEI login, accepts it, then reads
// data frames until the device disconnects or sends something invalid. Every
// valid AVL packet is answered with the number of records it carried.
func handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	remote := conn.RemoteAddr().String()
	log.Printf("[%s] connected", remote)
	defer log.Printf("[%s] disconnected", remote)

	r := bufio.NewReader(conn)
	_ = conn.SetReadDeadline(time.Now().Add(loginTimeout))
	imei, err := readLogin(r)
	if err != nil {
		log.Printf("[%s] login error: %v", remote, err)
		_, _ = conn.Write([]byte{teltonika.LoginReject})
		return
	}
	if _, err := conn.Write([]byte{teltonika.LoginAccept}); err != nil {
		log.Printf("[%s] login ack failed: %v", remote, err)
		return
	}
	log.Printf("[%s] imei %s accepted", remote, imei)

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), teltonika.DefaultMaxFrame)
	sc.Split(teltonika.NewFramer(teltonika.DefaultMaxFrame).SplitFunc())
	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		if !sc.Scan() {
			break
		}
		frame := sc.Bytes()
		p, err := teltonika.Decode(frame)
		if err != nil {
			log.Printf("[%s] decode error: %v frame: %s", remote, err, hex.EncodeToString(frame))
			return
		}
		switch p := p.(type) {
		case *teltonika.AVLPacket:
			print(remote, imei, p)
			if _, err := conn.Write(teltonika.EncodeAck(uint32(len(p.Records)))); err != nil { //nolint:gosec // at most 255 records
				log.Printf("[%s] ack failed: %v", remote, err)
				return
			}
		case *teltonika.GPRSPacket:
			log.Printf("[%s] %s %s type=0x%02X payload=%q", remote, imei, p.Codec(), byte(p.Type), p.Payload)
		}
	}
	if err := sc.Err(); err != nil {
		log.Printf("[%s] stream error: %v", remote, err)
	}
}

// readLogin reads the IMEI login packet: a 2-byte length and the ASCII IMEI.
func readLogin(r *bufio.Reader) (string, error) {
	head, err := r.Peek(2)
	if err != nil {
		return "", err
	}
	n := int(binary.BigEndian.Uint16(head))
	if n != imeiLength {
		// Reject before allocating: the length comes from an unauthenticated peer.
		return "", fmt.Errorf("%w: login length is %d, want %d", teltonika.ErrBadIMEI, n, imeiLength)
	}
	packet := make([]byte, 2+n)
	if _, err := io.ReadFull(r, packet); err != nil {
		return "", err
	}
	return teltonika.DecodeIMEI(packet)
}
