package main

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/ondari/codec"
	"github.com/mniak/ondari/mux"
)

const (
	floorLimit  = 100000 // 1000.00 in minor units
	cardBalance = 50000  // 500.00 available on the test cards

	approved           = "00"
	insufficientFunds  = "51"
	pinValidationError = "86"
)

// approvals numbers the approval codes of field 38, which the host assigns to
// every transaction it authorizes.
var approvals atomic.Uint64

// handler is the host: it reads a request through the audit observer, answers
// it with authorize and writes the response back.
func handler() mux.HandlerFunc { return codec.Handler(audited, responses, authorize) }

// authorize answers a request. The STAN is already on the request: the
// multiplexer put it there, and it copies it onto the response as well.
func authorize(_ context.Context, request *AuthorizationRequest) (*AuthorizationResponse, error) {
	if request.Pan == nil || request.Amount == nil || request.Currency == nil {
		return nil, fmt.Errorf("authorization without PAN, amount or currency")
	}
	amount, err := strconv.ParseUint(string(*request.Amount), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid amount: %w", err)
	}
	response := &AuthorizationResponse{
		Processing:   request.Processing,
		Amount:       request.Amount,
		Transmission: request.Transmission,
		Stan:         request.Stan,
		LocalTime:    request.LocalTime,
		LocalDate:    request.LocalDate,
		Reference:    request.Reference,
		Terminal:     request.Terminal,
		Currency:     request.Currency,
	}
	switch {
	case chipRead(request) && request.PinBlock == nil:
		response.Response = new(pinValidationError)
	case amount > floorLimit:
		response.Response = new(insufficientFunds)
	default:
		response.Response = new(approved)
		response.Approval = new(fmt.Sprintf("%06d", approvals.Add(1)))
		response.Balance = new(balance(*request.Currency, cardBalance-amount))
	}
	return response, nil
}

// chipRead reports whether field 22 says the card was read by its chip, where
// the terminal is expected to send a PIN block in field 52.
func chipRead(request *AuthorizationRequest) bool {
	return request.EntryMode != nil && strings.HasPrefix(*request.EntryMode, "05")
}

// balance writes field 54 the way the standard does: account type, amount
// type, currency, sign and amount.
func balance(currency string, available uint64) string {
	const savingsAccount, availableBalance = "10", "02"
	return fmt.Sprintf("%s%s%sC%012d", savingsAccount, availableBalance, currency, available)
}

// audited is the request codec of the host: the same generated message, read
// through the audit observer.
var audited = codec.Func(
	func(request *AuthorizationRequest) ([]byte, error) {
		return iso8583.Marshal(request, iso8583.WithObserver(audit{}))
	},
	func(frame []byte) (*AuthorizationRequest, error) {
		request := new(AuthorizationRequest)
		if err := iso8583.Unmarshal(frame, request, iso8583.WithObserver(audit{})); err != nil {
			return nil, err
		}
		return request, nil
	},
)

// audit logs every request the host decodes with the values the schema marks
// as sensitive masked. Redaction works on a copy of the fields, so the message
// authorize receives still carries the PAN, the track 2 and the PIN block.
type audit struct{}

func (audit) OnEncode(iso8583.Event) {}

func (audit) OnDecode(event iso8583.Event) {
	event = iso8583.RedactWith(mask)(event)
	log.Printf("host: %s %s %v", event.MessageName, event.MTI, event.Fields)
}

func (audit) OnError(event iso8583.Event) { log.Printf("host: %v", event.Err) }

// mask keeps the last four digits of the PAN, which is what a receipt and an
// audit trail may show, and hides every other sensitive value.
func mask(field *iso8583.FieldSpec, value any) any {
	pan, ok := value.(string)
	if ok && field.Number == FieldAuthorizationRequestPan && len(pan) > 4 {
		return strings.Repeat("*", len(pan)-4) + pan[len(pan)-4:]
	}
	return "***"
}
