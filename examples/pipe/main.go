package main

import (
	"fmt"
	"io"
	"log"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/framing"
)

//go:generate go run github.com/mniak/iso8583gen/cmd/iso8583gen -o network.iso.go network.iso8583

func main() {
	if err := stream(); err != nil {
		log.Fatal(err)
	}
}

func stream() error {
	r, w := io.Pipe()
	defer r.Close()
	framed := iso8583.WithFramer(framing.LengthPrefix(framing.Uint16BE))
	go func() {
		enc := iso8583.NewEncoder(w, framed)
		for i, code := range []string{"001", "301", "002"} {
			stan := fmt.Sprintf("%06d", i+1)
			msg := &NetworkRequest{Stan: &stan, Code: &code}
			if err := enc.Encode(msg); err != nil {
				w.CloseWithError(err)
				return
			}
		}
		w.Close()
	}()

	dec := iso8583.NewDecoder(r, framed)
	for {
		msg := new(NetworkRequest)
		if err := dec.Decode(msg); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		fmt.Printf("MTI=%s STAN=%s code=%s\n", msg.MTI, *msg.Stan, *msg.Code)
	}
}
