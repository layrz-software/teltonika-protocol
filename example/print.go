package main

import (
	"log"

	teltonika "github.com/layrz-software/teltonika-protocol"
)

// print logs a one-line summary of every record of an AVL packet.
func print(remote, imei string, p *teltonika.AVLPacket) {
	log.Printf("[%s] %s %s: %d records", remote, imei, p.Codec(), len(p.Records))
	for i, r := range p.Records {
		log.Printf("[%s]   #%d %s lat=%.7f lon=%.7f speed=%d sats=%d io=%d", remote, i, r.Timestamp.Format("2006-01-02T15:04:05.000Z"),
			r.GPS.Latitude, r.GPS.Longitude, r.GPS.Speed, r.GPS.Satellites, len(r.IO))
	}
}
