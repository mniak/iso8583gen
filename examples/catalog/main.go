package main

import (
	"bytes"
	"embed"
	"fmt"
	"log"
	"os"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/schema/compile"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/wire/tlv"
)

//go:embed *.iso8583
var schemas embed.FS

type sample struct {
	file, message string
	fields        map[int]any
}

var samples = []sample{
	{"authorization", "Authorization", map[int]any{2: "0000000000000001", 3: "000000", 4: "000000001250", 11: "000042", 49: "986"}},
	{"authorization", "Approval", map[int]any{11: "000042", 38: "ABC123", 39: "00"}},
	{"packed", "Purchase", map[int]any{2: "12345", 4: "000000001234", 49: "840"}},
	{"mainframe", "SignOn", map[int]any{11: "000001", 41: "[POS-01]", 70: "001"}},
	{"reversal", "Reversal", map[int]any{11: "000043", 90: map[string]any{"originalMTI": "0100", "originalStan": "000042", "transmission": "1215093045", "acquirer": "00000000001", "forwarder": "00000000002"}}},
	{"emv", "ChipData", map[int]any{55: iso8583.TLVValue{Fields: map[string]any{"amount": "000000001250", "currency": "986", "tvr": []byte{0, 0, 0, 0, 0}}, Unknown: []tlv.Entry{{Tag: 0x9F27, Length: 1, Value: []byte{0x80}}}}}},
	{"private", "Loyalty", map[int]any{63: iso8583.TLVValue{Fields: map[string]any{"member": "TEST0001", "points": "000120"}}}},
	{"selector", "Financial", map[int]any{3: "010000", 48: iso8583.UnionValue{Arm: 0, Value: map[string]any{"atm": "ATM00001", "fee": "000250"}}}},
	{"selector", "Financial", map[int]any{3: "200000", 48: iso8583.UnionValue{Arm: 1, Value: "REF000000042"}}},
	{"selector", "Financial", map[int]any{3: "990000", 48: iso8583.UnionValue{Arm: 2, Value: "Other"}}},
	{"predicate", "Quote", map[int]any{3: "000000", 49: "978", 60: iso8583.UnionValue{Arm: 0, Value: "00012500"}}},
	{"predicate", "Quote", map[int]any{3: "000000", 49: "986", 60: iso8583.UnionValue{Arm: 1, Value: "00012500"}}},
	{"settlement", "Reconciliation", map[int]any{15: "1215", 74: "0000000010", 76: "0000000003", 97: "D000000000875"}},
	{"tertiary", "Advice", map[int]any{11: "000008", 128: []byte{0xab, 0xcd}, 129: "BR", 192: "12345"}},
	{"track", "ReadCard", map[int]any{22: "021", 35: "12345=3001101"}},
	{"binary", "Receipt", map[int]any{39: "00", 48: "Order 42", 62: []byte{0, 1, 2, 0xff}}},
}

func (s sample) roundTrip() ([]byte, *iso8583.GenericMessage, error) {
	path := s.file + ".iso8583"
	src, err := schemas.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	f, err := parser.ParseBytes(path, src)
	if err != nil {
		return nil, nil, err
	}
	schema, err := model.Analyze(f)
	if err != nil {
		return nil, nil, err
	}
	specs, err := compile.Specs(schema)
	if err != nil {
		return nil, nil, err
	}
	spec := specs[s.message]
	if spec == nil {
		return nil, nil, fmt.Errorf("unknown message %s", s.message)
	}
	input := iso8583.NewGenericMessage(spec)
	input.Fields = s.fields
	wire, err := input.MarshalBinary()
	if err != nil {
		return nil, nil, err
	}
	output := iso8583.NewGenericMessage(spec)
	if err := output.UnmarshalBinary(wire); err != nil {
		return nil, nil, err
	}
	again, err := output.MarshalBinary()
	if err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(wire, again) {
		return nil, nil, fmt.Errorf("round trip changed the encoded message")
	}
	return wire, output, nil
}

func main() {
	found := false
	for _, s := range samples {
		if len(os.Args) > 1 && os.Args[1] != s.file {
			continue
		}
		found = true
		wire, msg, err := s.roundTrip()
		if err != nil {
			log.Fatalf("%s: %v", s.file, err)
		}
		view := iso8583.Redact(iso8583.Event{Spec: msg.Spec(), Fields: msg.Fields})
		fmt.Printf("%s/%s MTI=%s (%d bytes) %v\n%X\n", s.file, s.message, msg.MTI, len(wire), view.Fields, wire)
	}
	if !found {
		log.Fatal("select a schema name without .iso8583, or omit it to run all examples")
	}
}
