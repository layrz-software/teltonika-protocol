// Command example is a minimal TCP server that receives Teltonika data,
// acknowledges it and prints a readable summary of every packet.
//
// Usage:
//
//	go run . -port 20152
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
)

func main() {
	host := flag.String("host", "", "address to listen on (default: all interfaces)")
	port := flag.Int("port", 20152, "TCP port to listen on")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := serve(ctx, net.JoinHostPort(*host, strconv.Itoa(*port)))
	stop()
	if err != nil {
		log.Fatal(err)
	}
}

// serve listens on addr and handles every connection in its own goroutine. It
// returns when ctx is cancelled, after closing the listener and all open
// connections.
func serve(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("listening on %s", ln.Addr())

	var wg sync.WaitGroup
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			wg.Wait()
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			// Close the connection on shutdown; stop releases the hook as soon as
			// this connection ends, so nothing outlives it.
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer stop()
			handle(conn)
		}()
	}
}
