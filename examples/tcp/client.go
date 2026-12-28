package main

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mniak/ondari/codec"
	"github.com/mniak/ondari/transport/tcp"
)

const (
	currencyBRL  = "986"
	purchaseCode = "000000" // field 3: goods and services

	// responseTimeout is how long the terminal waits for an answer before it
	// gives up on the authorization and reverses it.
	responseTimeout = 10 * time.Second
)

// references numbers the retrieval reference numbers of field 37, which the
// terminal assigns and both sides use to find the transaction later.
var references atomic.Uint64

// card is a test card. Both numbers are the public test PANs of their brands:
// they pass the Luhn check and reach no real account.
type card struct {
	pan         Pan
	expiry      Expiry // YYMM
	serviceCode string // first digits of the track 2 service code set
}

var (
	visa       = card{pan: "4111111111111111", expiry: "2812", serviceCode: "201"}
	mastercard = card{pan: "5555555555554444", expiry: "2705", serviceCode: "101"}
)

// track2 is what a reader would hand over: PAN, separator, expiry, service
// code and discretionary data.
func (c card) track2() Track2 {
	return Track2(string(c.pan) + "=" + string(c.expiry) + c.serviceCode + "0000000")
}

// pinBlock stands for the PIN block a PIN pad encrypts under the acquirer
// working key. Field 52 carries those eight bytes as they are.
var pinBlock = PinBlock{0x04, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde}

type purchase struct {
	card         card
	amount       Amount
	merchantType string // field 18: merchant category code
	entryMode    string // field 22: PAN entry mode and PIN capability
	pin          bool
}

var purchases = []purchase{
	{card: visa, amount: "000000001250", merchantType: "5812", entryMode: "051", pin: true},
	{card: mastercard, amount: "000000250000", merchantType: "5944", entryMode: "051", pin: true},
	{card: visa, amount: "000000009900", merchantType: "5815", entryMode: "812"},
}

// request fills the authorization the terminal sends. Field 11 is left out on
// purpose: the multiplexer assigns the STAN when the request goes out.
func (p purchase) request(now time.Time) *AuthorizationRequest {
	request := &AuthorizationRequest{
		Pan:           &p.card.pan,
		Processing:    new(purchaseCode),
		Amount:        &p.amount,
		Transmission:  new(now.UTC().Format("0102150405")),
		LocalTime:     new(now.Format("150405")),
		LocalDate:     new(now.Format("0102")),
		Expiry:        &p.card.expiry,
		MerchantType:  &p.merchantType,
		EntryMode:     &p.entryMode,
		ConditionCode: new("00"),
		Acquirer:      new("00000000123"),
		Track2:        new(p.card.track2()),
		Reference:     new(Reference(fmt.Sprintf("%s%06d", now.Format("060102"), references.Add(1)))),
		Terminal:      new("TERM0001"),
		Merchant:      new("ACME000000001"),
		MerchantName:  new(fmt.Sprintf("%-25s%-13s%s", "ACME STORE 42", "SAO PAULO", "BR")),
		Currency:      new(currencyBRL),
	}
	if p.pin {
		request.PinBlock = &pinBlock
	}
	return request
}

// call sends every authorization at once over one connection. Each request
// leaves with its own STAN, so the responses may come back in any order.
func call(ctx context.Context, address string) error {
	conn, err := tcp.Dial(ctx, address, protocol())
	if err != nil {
		return err
	}
	defer conn.Close()

	client := codec.NewClient(conn, requests, responses)
	lines := make([]string, len(purchases))
	var wg sync.WaitGroup
	for i, p := range purchases {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(ctx, responseTimeout)
			defer cancel()
			request := p.request(time.Now())
			response, err := client.Send(ctx, request)
			if err != nil {
				lines[i] = fmt.Sprintf("amount=%s error: %v", p.amount, err)
				return
			}
			lines[i] = fmt.Sprintf("MTI=%s STAN=%s RRN=%s amount=%s %s response=%s approval=%s balance=%s",
				response.MTI, *response.Stan, *response.Reference, *response.Amount, *response.Currency,
				*response.Response, value(response.Approval), value(response.Balance))
		}()
	}
	wg.Wait()
	for _, line := range lines {
		fmt.Println(line)
	}
	return nil
}

func value(field *string) string {
	if field == nil {
		return "-"
	}
	return *field
}
