package ondari

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/ondari"
	"github.com/mniak/ondari/channel"
	"github.com/mniak/ondari/codec"
	"github.com/mniak/ondari/framing"
	"github.com/mniak/ondari/mux"
	"github.com/stretchr/testify/require"
)

var exchangeSpec = &iso8583.Spec{Bitmap: bitmap.Binary, Fields: map[int]*iso8583.FieldSpec{
	11: {Class: format.ClassNumeric, Length: format.Fixed(6), Encoding: format.EBCDICCP037},
	70: {Class: format.ClassNumeric, Length: format.Fixed(3)},
}}

type exchange struct{ iso8583.GenericMessage }

func (m *exchange) UnmarshalBinary(frame []byte) error {
	m.Definition = exchangeSpec
	return m.GenericMessage.UnmarshalBinary(frame)
}

func TestTaggedExchange(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	protocol := ondari.NewProtocol(framing.LengthPrefix(framing.Uint16BE), mux.Tagged(FieldTagger{Spec: exchangeSpec, Field: 11}, STANPoolFactory()))
	binary := codec.Binary[exchange]()
	handler := codec.Handler(binary, binary, func(_ context.Context, req *exchange) (*exchange, error) {
		if req.MTI != "0800" || req.Fields[11] == nil {
			return nil, fmt.Errorf("missing request MTI or STAN")
		}
		req.MTI = "0810"
		req.Fields[11] = "999999"
		return req, nil
	})
	listener := channel.Listen()
	done := make(chan error, 1)
	go func() { done <- ondari.Serve(ctx, listener, handler, protocol) }()
	defer func() { cancel(); require.ErrorIs(t, <-done, context.Canceled) }()
	conn, err := ondari.Connect(ctx, listener, protocol)
	require.NoError(t, err)
	defer conn.Close()
	client := codec.NewClient(conn, binary, binary)
	type result struct {
		code     string
		response *exchange
		err      error
	}
	const count = 8
	results := make(chan result, count)
	for i := range count {
		go func() {
			code := fmt.Sprintf("%03d", i)
			req := &exchange{iso8583.GenericMessage{Definition: exchangeSpec, MTI: "0800", Fields: map[int]any{70: code}}}
			resp, err := client.Send(ctx, req)
			results <- result{code, resp, err}
		}()
	}
	var tags []any
	for range count {
		r := <-results
		require.NoError(t, r.err)
		require.Equal(t, "0810", r.response.MTI)
		require.Equal(t, r.code, r.response.Fields[70])
		tags = append(tags, r.response.Fields[11])
	}
	require.ElementsMatch(t, []string{"000001", "000002", "000003", "000004", "000005", "000006", "000007", "000008"}, tags)
}
