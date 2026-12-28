// Command tcp is a card terminal and an acquirer host exchanging ISO 8583
// authorizations over TCP, correlated by STAN.
//
// The code is split in three files: protocol.go is the wire contract both
// sides share, client.go is the terminal that asks for the authorization and
// host.go is the host that answers it.
//
// Without flags it starts the host and the terminal in the same process:
//
//	go run ./tcp
//
// The two sides can also run apart:
//
//	go run ./tcp -serve 127.0.0.1:1500
//	go run ./tcp -connect 127.0.0.1:1500
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"

	"github.com/mniak/ondari"
	"github.com/mniak/ondari/transport/tcp"
)

//go:generate go run github.com/mniak/iso8583gen/cmd/iso8583gen -o acquirer.iso.go acquirer.iso8583

func main() {
	serve := flag.String("serve", "", "only serve on this address")
	connect := flag.String("connect", "", "only connect to this address")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch {
	case *serve != "":
		log.Printf("serving on %s", *serve)
		err = tcp.Serve(ctx, *serve, handler(), protocol())
	case *connect != "":
		err = call(ctx, *connect)
	default:
		err = both(ctx)
	}
	if err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

// both runs the host on a port of its own choosing and points the terminal at
// it, so the example needs no address.
func both(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	listener, err := tcp.Listen(ctx, "127.0.0.1:0")
	if err != nil {
		return err
	}
	go ondari.Serve(ctx, listener, handler(), protocol())

	return call(ctx, listener.Addr().String())
}
