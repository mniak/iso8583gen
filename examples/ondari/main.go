package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	isoondari "github.com/mniak/iso8583gen/contrib/ondari"
	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/ondari"
	"github.com/mniak/ondari/channel"
	"github.com/mniak/ondari/codec"
	"github.com/mniak/ondari/framing"
	"github.com/mniak/ondari/mux"
)

var spec = &iso8583.Spec{Bitmap: bitmap.Binary, Fields: map[int]*iso8583.FieldSpec{
	11: {Class: format.ClassNumeric, Length: format.Fixed(6)},
	39: {Class: format.ClassNumeric, Length: format.Fixed(2)},
	70: {Class: format.ClassNumeric, Length: format.Fixed(3)},
}}

type message struct{ iso8583.GenericMessage }

func (m *message) UnmarshalBinary(data []byte) error {
	m.Definition = spec
	return m.GenericMessage.UnmarshalBinary(data)
}

func main() {
	if err := exchange(); err != nil {
		log.Fatal(err)
	}
}

func exchange() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	protocol := ondari.NewProtocol(
		framing.LengthPrefix(framing.Uint16BE),
		mux.Tagged(isoondari.FieldTagger{Spec: spec, Field: 11}, isoondari.STANPoolFactory()),
	)
	binary := codec.Binary[message]()
	handler := codec.Handler(binary, binary, func(_ context.Context, req *message) (*message, error) {
		req.MTI = "0810"
		req.Fields[39] = "00"
		return req, nil
	})
	listener := channel.Listen()
	done := make(chan error, 1)
	go func() { done <- ondari.Serve(ctx, listener, handler, protocol) }()

	conn, err := ondari.Connect(ctx, listener, protocol)
	if err != nil {
		return err
	}
	defer conn.Close()
	client := codec.NewClient(conn, binary, binary)
	for _, code := range []string{"001", "301"} {
		req := &message{iso8583.GenericMessage{Definition: spec, MTI: "0800", Fields: map[int]any{70: code}}}
		resp, err := client.Send(ctx, req)
		if err != nil {
			return err
		}
		fmt.Printf("MTI=%s STAN=%s code=%s response=%s\n", resp.MTI, resp.Fields[11], resp.Fields[70], resp.Fields[39])
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}
