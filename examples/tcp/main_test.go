package main

import (
	"context"
	"testing"
	"time"

	"github.com/mniak/ondari"
	"github.com/mniak/ondari/codec"
	"github.com/mniak/ondari/transport/tcp"
)

func TestAuthorizeOverTCP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	listener, err := tcp.Listen(ctx, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go ondari.Serve(ctx, listener, handler(), protocol())

	conn, err := tcp.Dial(ctx, listener.Addr().String(), protocol())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	client := codec.NewClient(conn, requests, responses)
	for _, c := range []struct {
		name     string
		purchase purchase
		code     string
	}{
		{"chip with PIN", purchase{visa, "000000001250", "5812", "051", true}, approved},
		{"above the floor limit", purchase{mastercard, "000000250000", "5944", "051", true}, insufficientFunds},
		{"chip without PIN", purchase{visa, "000000001250", "5812", "051", false}, pinValidationError},
		{"e-commerce", purchase{visa, "000000009900", "5815", "812", false}, approved},
	} {
		t.Run(c.name, func(t *testing.T) {
			request := c.purchase.request(time.Now())
			response, err := client.Send(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			if response.MTI != MTIAuthorizationResponse || *response.Response != c.code {
				t.Fatalf("unexpected response: MTI=%s code=%s", response.MTI, *response.Response)
			}
			if response.Stan == nil || *response.Amount != c.purchase.amount ||
				*response.Reference != *request.Reference || *response.Currency != currencyBRL {
				t.Fatalf("response does not echo the request: %+v", response)
			}
			if wantApproval := c.code == approved; (response.Approval != nil) != wantApproval ||
				(response.Balance != nil) != wantApproval {
				t.Fatalf("approval %v and balance %v, want present=%v",
					response.Approval, response.Balance, wantApproval)
			}
		})
	}
}
