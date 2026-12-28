# Generated code of the streaming example. network.iso.go is written by
# iso8583gen from network.iso8583 and must not be edited by hand.

ISO8583GEN ?= go run github.com/mniak/iso8583gen/cmd/iso8583gen
ISO8583FMT ?= go run github.com/mniak/iso8583gen/cmd/iso8583fmt

SCHEMA    := network.iso8583
GENERATED := network.iso.go

.PHONY: all generate fmt run clean

all: generate

generate: $(GENERATED)

$(GENERATED): $(SCHEMA)
	$(ISO8583GEN) -o $@ $<

fmt:
	$(ISO8583FMT) -w $(SCHEMA)

run: generate
	go run .

clean:
	rm -f $(GENERATED)
