# iso8583gen

A declarative schema language, Go code generator and runtime for ISO 8583 messages.

## VS Code

The [VS Code extension](editors/vscode/README.md) bundles the Go language
server for `*.iso8583` files. It supports rename, definition and reference
navigation, diagnostics, completion, hover, Outline, highlighting and formatting.
For other LSP clients, install `go install ./cmd/iso8583lsp` and launch
`iso8583lsp` over stdio.

## Quick start

With Go 1.26 or newer, save this schema as `echo.iso8583`:

```iso8583
package echo;

message Echo {
  mti = "0800";
  bitmap = hex;

  11: stan fixed(6) numeric ascii;
}
```

From the repository root, format the schema and inspect a message containing
STAN `123456`. The input to `-hex` represents the entire frame as hex, including
the ASCII MTI and the 16 ASCII characters of the bitmap.

```sh
go run ./cmd/iso8583fmt -w echo.iso8583
go run ./cmd/iso8583dump -schema echo.iso8583 -message Echo \
  -hex 3038303030303230303030303030303030303030313233343536
```

Add `{ sensitive; }` after a scalar type to mask it in the dump. The library
does not log messages. If you register an observer, apply `iso8583.Redact` to
its events before logging them.

## Generate typed messages

```sh
go run ./cmd/iso8583gen -o echo.iso.go echo.iso8583
```

The generated `Echo` type implements `MarshalBinary` and `UnmarshalBinary`.
Set `Stan` to a pointer to a six-digit string; `nil` omits the field. Keep
application code in separate files. The generator only replaces `*.iso.go`
files bearing its generated header.

To regenerate and run the examples, use the nested examples module. Every
directory with generated code has a Makefile holding the command that wrote it;
the Makefile in `examples/` drives all of them:

```sh
cd examples
make            # regenerate every example
make run        # regenerate and run all of them
make run-tcp    # run one of them
make test
```

The same without make:

```sh
cd examples
go generate ./pipe
go run ./pipe
go run ./custom-format
go run ./ondari
go run ./tcp
go run ./catalog
```

The [TCP example](examples/tcp) is a client and a server exchanging generated
`AuthorizationRequest` and `AuthorizationResponse` messages over a socket,
framed by a two-byte length prefix and correlated by field 11 through
`contrib/ondari`. The schema carries the fields a card purchase usually does:
PAN, expiry, track 2, PIN block, processing code, amounts, transmission and
local date and time, merchant category code, POS entry mode, acquirer and
retrieval reference number, terminal, merchant and currency, answered with a
response code, an approval code and an available balance. The PANs are the
public test numbers of their brands, and the server logs each request through
an observer that keeps only the last four digits of the PAN and hides every
other value the schema marks as `sensitive`. It sends three authorizations at
once over one connection, so the responses arrive out of order and each one
still reaches its caller. The code is split by role: `protocol.go` is the wire
contract both sides share, `client.go` is the terminal and `host.go` is the
host. The two sides can also run apart:

```sh
go run ./tcp -serve 127.0.0.1:1500
go run ./tcp -connect 127.0.0.1:1500
```

The [schema catalog](examples/catalog) contains 16 runnable cases. From `examples/`,
run `go run ./catalog selector` to compare three branches of a union, or replace
`selector` with `authorization`, `packed`, `mainframe`, `reversal`, `emv`, `private`,
`predicate`, `settlement`, `tertiary`, `track` or `binary`. Each case parses its
schema, encodes synthetic fields, decodes the message and verifies the bytes on
re-encoding. The field view is masked, but the hex line contains the full payload.

Try F2 on `Trace` in `authorization.iso8583` to update both messages, then try
it on `stan` to rename just one field. In `selector.iso8583`, use F12 on
`processing` inside the union to jump to the field declaration.

The [language server playground](examples/lsp) holds two larger schemas written
for the editor rather than the runtime, with a guided tour of rename, navigation,
hover, completion, Outline and diagnostics.

## Working with messages

- `schema/parser` parses schema text and `schema/model` resolves references and
  validates field definitions. `schema/compile` builds runtime specifications.
- `iso8583.GenericMessage` stores only present fields. Use `iso8583.Scanner`
  for forward-only inspection, as in the [STAN example](iso8583/example_test.go).
- For consecutive messages on a stream, pass a length-prefix framer to the
  encoder and decoder. Without a framer the decoder reads to EOF.
- `wire/format`, `wire/bitmap`, `wire/positional`, `wire/tlv` and `wire/framing`
  can be used independently of the ISO 8583 runtime.
- `contrib/ondari` is a separate Go module for request correlation.

See the [schema specification](docs/SPEC.md), [grammar](docs/GRAMMAR.ebnf)
and [design](docs/DESIGN.md).
