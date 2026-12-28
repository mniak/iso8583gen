# Golden file of the generator. testdata/cards.go.golden is written by the
# generator itself, through TestGolden, and must not be edited by hand.

GO ?= go

GENERATED := testdata/cards.go.golden

.PHONY: all generate test diff

all: generate

generate:
	$(GO) test . -run TestGolden -update

# diff shows whether the golden file still matches what the generator writes.
diff:
	$(GO) test . -run TestGolden

test:
	$(GO) test ./...
