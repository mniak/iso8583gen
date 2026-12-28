package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"log"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
)

type batchNumber struct{}

func (batchNumber) Encode(value any) ([]byte, error) {
	n, ok := value.(uint16)
	if !ok {
		return nil, fmt.Errorf("batch number: expected uint16, got %T", value)
	}
	return binary.BigEndian.AppendUint16(nil, n), nil
}

func (batchNumber) Decode(data []byte) (any, int, error) {
	if len(data) < 2 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	return binary.BigEndian.Uint16(data), 2, nil
}

func main() {
	registry := format.NewRegistry()
	if err := registry.Register("batch", batchNumber{}); err != nil {
		log.Fatal(err)
	}
	opt := iso8583.WithRegistry(registry)
	spec := &iso8583.Spec{Bitmap: bitmap.Binary, Fields: map[int]*iso8583.FieldSpec{
		60: {Kind: iso8583.Custom, CustomKey: "batch"},
	}}
	msg := iso8583.NewGenericMessage(spec)
	msg.MTI = "0500"
	msg.Fields[60] = uint16(1234)
	data, err := iso8583.Marshal(msg, opt)
	if err != nil {
		log.Fatal(err)
	}
	out := iso8583.NewGenericMessage(spec)
	if err := iso8583.Unmarshal(data, out, opt); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wire=%x MTI=%s batch=%d\n", data, out.MTI, out.Fields[60])
}
