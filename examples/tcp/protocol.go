package main

import (
	"maps"

	isoondari "github.com/mniak/iso8583gen/contrib/ondari"
	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/ondari"
	"github.com/mniak/ondari/codec"
	"github.com/mniak/ondari/framing"
	"github.com/mniak/ondari/mux"
)

// requests and responses turn the generated messages into payloads. Both sides
// use them: the terminal to send and read, the host to read and answer.
var (
	requests  = codec.Binary[AuthorizationRequest]()
	responses = codec.Binary[AuthorizationResponse]()
)

// protocol is the wire contract of the link: every message travels behind a
// two-byte length prefix, and field 11 tells which request a response answers.
// Several authorizations may therefore be in flight on one connection.
func protocol() ondari.Protocol {
	return ondari.NewProtocol(
		framing.LengthPrefix(framing.Uint16BE),
		mux.Tagged(
			isoondari.FieldTagger{Spec: correlation(), Field: FieldAuthorizationRequestStan},
			isoondari.STANPoolFactory(isoondari.RandomFirstSTAN()),
		),
	)
}

// correlation describes the fields both messages share on the wire, up to the
// STAN. The multiplexer reads it to tag each request and to match the response
// that carries the same STAN back to the caller that is waiting for it.
func correlation() *iso8583.Spec {
	spec := &iso8583.Spec{MTIEncoding: format.ASCII, Bitmap: bitmap.Binary, Fields: map[int]*iso8583.FieldSpec{}}
	for _, message := range Schema() {
		maps.Copy(spec.Fields, message.Fields)
	}
	return spec
}
