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

To regenerate and run the streaming example, use the nested examples module:

```sh
cd examples
go generate ./pipe
go run ./pipe
go run ./custom-format
go run ./ondari
```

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
