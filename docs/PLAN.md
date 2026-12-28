# iso8583gen — Plan

Goal: for ISO 8583 what protobuf + gRPC are for RPC: a declarative schema
language, a Go code generator and a small runtime. Module path:
`github.com/mniak/iso8583gen`. Target release of this plan: **v1** (first
tag `v0.0.2`, see Milestones).

## Principles

- Zero third-party dependencies in the root module.
- Generated code lives in its own files (`*.iso.go`, "Code generated ... DO NOT EDIT.") and
  never touches hand-written files. Regeneration overwrites only those files.
- The runtime works on `io.Reader` / `io.Writer` and `[]byte`. No transport
  (TCP/TLS) is implemented.
- Observability is opt-in: nothing is ever written to stdout or files by the
  library. Callers register observers/hooks to see each message.
- Lexer, parser and semantic model are public, reusable packages, also used by
  the generator.
- Integration with `github.com/mniak/ondari` is structural (no import in the
  core): messages implement `MarshalBinary` / `UnmarshalBinary`; a separate
  nested module `contrib/ondari` provides `mux.Tagger` and `mux.TagPool`
  implementations that carry the correlation tag in a message field (e.g. STAN).

## Repository layout

```
LICENSE  README.md  CHANGELOG.md  go.mod
docs/        PLAN.md  SPEC.md  GRAMMAR.ebnf  DESIGN.md
schema/
  token/     token kinds and positions
  lexer/     source text -> tokens
  ast/       syntax tree
  parser/    tokens -> ast (recursive descent, error recovery, positions)
  model/     semantic analysis: type resolution, field numbers, validation
iso8583/     runtime
  (root)     Message, Field, Bitmap, Marshal/Unmarshal, Observer, errors
  format/    field codecs: ascii, ebcdic, bcd, binary, hex, fixed/LL/LLL/LLLL length
  tlv/       TLV codec (BER and custom tag/length widths)
  bitmap/    primary/secondary/tertiary bitmaps
  io/        Reader/Writer helpers (length-prefixed frames optional)
generator/   model -> Go source (text/template + go/format)
cmd/
  iso8583gen/  schema -> Go code (flags: -o, -package, -watch off by default)
  iso8583fmt/  canonical formatter for schema files
  iso8583dump/ decode a hex message using a schema, print as text
contrib/ondari/   nested module (own go.mod): Tagger, TagPool, codec glue
examples/    runnable programs (own go.mod): echo over io.Pipe, ondari, custom format
```

## Schema language (summary; full text in SPEC.md)

```
syntax = "iso8583gen/1";
package acquirer;
option go_package = "example.com/acme/acquirer";

type Pan      = llvar(19)  numeric ascii;
type Amount   = fixed(12)  numeric ascii;
type Currency = fixed(3)   numeric ascii;
type Text     = lllvar(999) alphanumeric ebcdic;

type Emv = tlv {
  0x9F26: Cryptogram bytes(8) hex;
  0x9F27: CidByte    bytes(1);
  0x95:   Tvr        bytes(5);
}

type Positional = struct {
  1: Country   fixed(3) numeric ascii;
  2: Flags     bytes(2) bcd;
}

message Authorization {
  mti    = "0100";
  bitmap = hex;
  2:  pan      Pan;
  3:  proc     fixed(6) numeric ascii;
  4:  amount   Amount;
  11: stan     fixed(6) numeric ascii;
  49: currency Currency;
  55: emv      Emv;
  62: extra    union(by: proc[0:2]) {
        "00": Purchase;
        "01": Cash;
        default: Text;
      };
  70: custom   custom("acme.RiskScore");
}
```

Features: reusable named types, subfields (struct/positional, tlv), unions
selected by a condition on other fields (equality, `in`, `&&`/`||`, field
slices), `custom("pkg.Type")` for programmer-implemented formats, EBCDIC,
BCD, binary/hex, fixed/LL/LLL/LLLL lengths, bitmap placement options.

## Runtime API (summary)

- `iso8583.Marshal(v) ([]byte, error)`, `iso8583.Unmarshal([]byte, v) error`.
- `iso8583.Encoder(w io.Writer)` / `Decoder(r io.Reader)` for stream use.
- Generated types implement `iso8583.Message` (`Spec()`, `MarshalBinary`,
  `UnmarshalBinary`).
- `iso8583.Observer` (`OnEncode`, `OnDecode`, `OnError`) with field-level
  trace events; installed per Encoder/Decoder via options. Default: none.
- `iso8583/format.Custom` interface for user formats
  (`Encode(v any) ([]byte, error)`, `Decode([]byte) (any, int, error)`).

## Milestones (each = commit + push)

1. Repo base: LICENSE (MIT), go.mod, README, CHANGELOG, docs.
2. Spec: SPEC.md, GRAMMAR.ebnf, DESIGN.md frozen as the shared contract.
3. `schema/token`, `lexer`, `ast`, `parser` + tests + fuzz.
4. `schema/model` semantic analysis + tests.
5. `iso8583/format`, `bitmap`, `tlv` + tests (table-driven, fuzz round-trips).
6. `iso8583` runtime, observer, errors + tests.
7. `generator` + golden-file tests; generated code compiled and round-tripped in tests.
8. `cmd/iso8583gen`, `iso8583fmt`, `iso8583dump`.
9. `contrib/ondari` + in-memory integration test.
10. `examples/*`.
11. godoc (`doc.go`, `example_test.go`), README and CHANGELOG final.
12. Verify: `go vet`, `go test -race ./...`, coverage; tag `v0.0.2`;
    clean-dir `go get` and `go install ./cmd/...@v0.0.2`.

## Parallelisation

After milestone 2 (the contract), independent packages are implemented in
parallel: (3+4), (5+6), (9+10 after 7). Generator (7/8) depends on 4 and 6.

## Definition of done

- `go vet ./... && go test -race ./...` green in every module.
- Fuzz targets for lexer, parser and every format codec.
- Generated code for each example schema compiles and round-trips.
- No output to stdout/files from library packages.
- `go get` for the lib and `go install` for non-example cmds work from a clean directory.
