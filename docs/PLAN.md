# iso8583gen — Plan

Goal: for ISO 8583 what protobuf + gRPC are for RPC: a declarative schema
language, a Go code generator, reusable wire-level building blocks, and a
small runtime. Module path: `github.com/mniak/iso8583gen`. First release tag:
`v0.0.2`.

## Principles

- Reusable primitives live outside the `iso8583` package under `wire/`
  (`format`, `bitmap`, `positional`, `framing`, `tlv`) so consumers can import
  them without pulling ISO 8583 protocol logic.
- Reuse proven dependencies where they reduce code and improve reliability:
  `github.com/mniak/tlv` (v0.0.3) for BER-TLV encoding/decoding and
  `github.com/stretchr/testify` (`assert`/`require`) for tests.
- Keep `github.com/mniak/ondari` isolated in the nested module
  `contrib/ondari` (own `go.mod`) so core consumers do not pull transport/mux
  dependencies.
- Generated code lives in its own files (`*.iso.go`,
  `Code generated ... DO NOT EDIT.`) and never overwrites hand-written files.
- The runtime works on `io.Reader` / `io.Writer` and `[]byte`. No transport
  (TCP/TLS) is implemented.
- Observability is strictly opt-in: library packages never write to stdout,
  stderr, or files. Callers register an `iso8583.Observer` explicitly.
- Lexer, parser, AST, and semantic model are public, reusable packages.

## Repository Layout

```text
LICENSE  README.md  CHANGELOG.md  go.mod  go.sum
docs/
  PLAN.md  SPEC.md  GRAMMAR.ebnf  DESIGN.md

wire/
  format/        ASCII, EBCDIC (cp037/cp1047), BCD/LBCD (nibble padding),
                 Hex, Binary, padding, L/LL/LLL/LLLL length prefixes,
                 signed numeric (x+n), track (z), Custom interface & Registry
  bitmap/        Generic 64/128/192-bit presence bitmask (binary, hex, ebcdic_hex)
  positional/    Sequential positional subfield codec (struct)
  framing/       Length-prefix stream helpers (Uint16BE, Uint32BE, ASCII4, BCD2)
  tlv/           Adapter over github.com/mniak/tlv v0.0.3 (BER-TLV + fixed-width non-BER)

schema/
  token/         Token kinds, keywords, and source positions
  lexer/         Source text -> tokens
  ast/           Syntax tree + canonical Format printer
  parser/        Tokens -> AST (recursive descent, error recovery, positions)
  model/         Semantic analysis: type resolution, cycles, unions, validation

iso8583/         Protocol runtime: Message, Spec, FieldSpec, Marshal/Unmarshal,
                 Encoder/Decoder, forward-only Scanner, Observer, sensitive masking,
                 union evaluator, errors

generator/       model -> Go source (*.iso.go via text/template + go/format)

cmd/
  iso8583gen/    Schema -> Go code (-o, -package)
  iso8583fmt/    Canonical schema formatter (-w, -d)
  iso8583dump/   Decode hex message using a schema, with optional masking

contrib/ondari/  Nested module (own go.mod): FieldTagger, STANPool, STANPoolFactory
examples/        Nested module (own go.mod): pipe, custom-format, ondari
```

## Spec Refinements to Sync in Wave 0

Before Wave 1 fans out, sync `docs/SPEC.md`, `docs/GRAMMAR.ebnf`, and
`docs/DESIGN.md` with:

1. Configurable `mti_encoding = ascii | ebcdic | bcd;` (default `ascii`).
2. `ebcdic_hex` bitmap encoding alongside `binary` and `hex`.
3. `lvar(max)` (1-digit variable length, `1 <= max <= 9`).
4. BCD nibble alignment (`pad left` / `pad right` covering BCD and LBCD).
5. Standard ISO 8583 classes `signed_numeric` (`x+n`) and `track` (`z`).
6. Forward-only `iso8583.Scanner` for low-allocation partial parsing (used by
   routers and `contrib/ondari.FieldTagger`).
7. Optional `sensitive` field annotation and explicit redaction filters for
   `Observer` snapshots and `cmd/iso8583dump`.
8. `BCD2` framing helper in `wire/framing`.
9. Promotion of generic primitives to `wire/*` and reuse of
   `github.com/mniak/tlv` v0.0.3.

## Parallel Execution Plan (DAG Waves)

Each subagent in a wave owns a disjoint write-set (no shared files, no
concurrent edits to `go.mod`/`go.sum`). The Lead runs `go vet ./...`,
`go test -race ./...`, commits, and pushes at the end of every wave.

```text
Wave 0 (Sequential — Lead)
  Sync SPEC/GRAMMAR/DESIGN + root go.mod/go.sum (mniak/tlv v0.0.3, testify)
    |
    +-- Wave 1 (4 parallel subagents)
    |     A: schema/token + schema/lexer + schema/ast (+ ast.Format)
    |     B: wire/format
    |     C: wire/bitmap + wire/framing
    |     D: wire/tlv (over github.com/mniak/tlv v0.0.3)
    |
    +-- Wave 2 (3 parallel subagents)
    |     E: schema/parser
    |     F: wire/positional
    |     G: contrib/ondari (go.mod, stan_pool.go, tests)
    |
    +-- Wave 3 (2 parallel subagents)
    |     H: schema/model
    |     I: iso8583 runtime (Message, Codec, Scanner, Observer, masking, union eval)
    |
    +-- Wave 4 (3 parallel subagents)
    |     J: generator (golden tests + compile & round-trip generated code)
    |     K: cmd/iso8583fmt + cmd/iso8583dump
    |     L: contrib/ondari (field_tagger.go + E2E integration tests with ondari/channel)
    |
    +-- Wave 5 (2 parallel subagents)
    |     M: cmd/iso8583gen
    |     N: examples (pipe, custom-format, ondari)
    |
    +-- Wave 6 (Sequential — Lead)
          godoc (doc.go, example_test.go), README, CHANGELOG,
          go vet, go test -race -cover, fuzz smoke pass,
          static check (no stdout/stderr/file writes in library packages),
          tag v0.0.2, clean temp-dir `go get` and `go install ./cmd/...@v0.0.2`
```

### Exclusive Write-Set Ownership

| Wave | Owner | Exclusive Paths | Depends On |
| :---: | :---: | --- | --- |
| 0 | Lead | `go.mod`, `go.sum`, `docs/{SPEC.md,GRAMMAR.ebnf,DESIGN.md,PLAN.md}` | — |
| 1 | A | `schema/token/**`, `schema/lexer/**`, `schema/ast/**` | Wave 0 |
| 1 | B | `wire/format/**` | Wave 0 |
| 1 | C | `wire/bitmap/**`, `wire/framing/**` | Wave 0 |
| 1 | D | `wire/tlv/**` (and `../tlv` only if a minimal fix is required) | Wave 0 |
| 2 | E | `schema/parser/**` | A |
| 2 | F | `wire/positional/**` | B |
| 2 | G | `contrib/ondari/{go.mod,go.sum,stan_pool.go,stan_pool_test.go}` | Wave 0 |
| 3 | H | `schema/model/**` | A, E |
| 3 | I | `iso8583/**` | B, C, D, F |
| 4 | J | `generator/**` | H, I |
| 4 | K | `cmd/iso8583fmt/**`, `cmd/iso8583dump/**` | A, E, H, I |
| 4 | L | `contrib/ondari/{field_tagger.go,field_tagger_test.go,integration_test.go}` | G, I |
| 5 | M | `cmd/iso8583gen/**` | E, H, J |
| 5 | N | `examples/**` | I, J, L |
| 6 | Lead | `**/doc.go`, `**/example_test.go`, `README.md`, `CHANGELOG.md`, git tags | All |

### Critical Path vs Parallel Tracks

- **Critical path**: `Wave 0 -> A -> E -> H -> J -> M -> Wave 6` (schema front-end -> generator -> CLI).
- **Parallel runtime track**: `B + C + D -> F -> I -> L + N` (wire primitives -> runtime -> `ondari` -> examples).

### Subagent Rules

- Subagents do not run `git commit` or `git push`; the Lead commits and pushes once per wave barrier.
- Only Wave 0 modifies root `go.mod`/`go.sum`. Only G and N modify `contrib/ondari/go.mod` and `examples/go.mod`.
- Use `github.com/stretchr/testify` (`assert`/`require`) for tests.
- Add fuzz targets for `schema/lexer`, `schema/parser`, `wire/format`, `wire/tlv`, and `iso8583`.
- No package outside `cmd/` and `examples/` may write to stdout, stderr, or files.

## Definition of Done

- `go vet ./... && go test -race ./...` green in root, `contrib/ondari`, and `examples`.
- Fuzz targets pass smoke runs in `lexer`, `parser`, `wire/format`, `wire/tlv`, and `iso8583`.
- Generated code for a full-featured schema (positional struct, EBCDIC, TLV, union, custom format, `mti_encoding`, `ebcdic_hex`, `lvar`, `lbcd`) compiles and round-trips.
- End-to-end `ondari` integration passes in memory using `channel.Listen`, `framing.LengthPrefix(framing.Uint16BE)`, `mux.Tagged`, and `codec.Binary`.
- Zero stdout/stderr/file writes in library packages.
- `godoc` complete, `README.md` and `CHANGELOG.md` updated, tag `v0.0.2` pushed.
- Clean temp-dir verification succeeds for `go get github.com/mniak/iso8583gen@v0.0.2` and `go install github.com/mniak/iso8583gen/cmd/...@v0.0.2`.
