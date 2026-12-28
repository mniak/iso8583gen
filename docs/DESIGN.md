# iso8583gen — Design Document

## 1. Goals and Non-Goals

### Goals

- Provide a protobuf-style workflow for ISO 8583: declarative schema -> reusable AST/model -> decoupled Go code generator -> small runtime.
- Support positional binary subfields (`struct`), EBCDIC, TLV (BER-TLV and fixed widths), conditional `union`s referencing other fields, and programmer-defined `custom` formats.
- Keep generic wire primitives reusable on their own: everything under `wire/` is usable without importing any ISO 8583 protocol logic.
- Operate strictly on `io.Reader`, `io.Writer`, and `[]byte` with no transport implementation.
- Provide opt-in observability hooks (`iso8583.Observer`) with zero automatic output to stdout, stderr, or files, plus explicit redaction of `sensitive` values.
- Provide a forward-only `iso8583.Scanner` for low-allocation partial parsing (routing, correlation, tagging) without materialising a whole message.
- Integrate structurally with `github.com/mniak/ondari` (zero `ondari` imports in the core module).

### Non-Goals

- TCP/TLS networking or connection management.
- Modifying hand-written user files during code generation.
- Automatic logging or telemetry side effects.
- Code generation for languages other than Go.

## 2. Package Architecture

The root module (`github.com/mniak/iso8583gen`, `go 1.26`) depends only on
`github.com/mniak/tlv` (BER-TLV encoding/decoding) at runtime and
`github.com/stretchr/testify` for tests. Transport and mux dependencies
(`github.com/mniak/ondari`) are confined to the nested `contrib/ondari` module,
so `go get github.com/mniak/iso8583gen` stays small.

Dependencies flow strictly downward:

```text
schema/token
   ^
schema/lexer
   ^
schema/ast
   ^
schema/parser
   ^
schema/model

wire/format   wire/bitmap   wire/tlv   wire/positional   wire/framing
      \            |           |            /              /
       \           |           |           /              /
                      iso8583 (runtime)

generator  ---> schema/model + wire/format
cmd/iso8583gen  ---> schema/parser + schema/model + generator
cmd/iso8583fmt  ---> schema/parser + schema/ast
cmd/iso8583dump ---> schema/parser + schema/model + iso8583

contrib/ondari  (separate go.mod) ---> iso8583 + github.com/mniak/ondari
examples/*      (separate go.mod) ---> iso8583gen + contrib/ondari
```

### 2.0 Why `wire/` Is Separate From `iso8583/`

`wire/*` packages know nothing about MTIs, field numbers, or message specs.
They encode and decode bytes:

- a consumer writing a non-ISO 8583 protocol can import `wire/format` for
  EBCDIC/BCD/padding, or `wire/framing` for a length-prefixed stream, without
  pulling in the ISO 8583 runtime;
- `iso8583` composes them and adds the protocol: bitmaps keyed by field number,
  specs, unions, observers.

No `wire/*` package imports `iso8583`, `schema/*`, or another `wire/*` package
except `wire/positional`, which depends on `wire/format`.

### 2.1 Front-End Packages

- **`schema/token`**: `Position` (`File`, `Offset`, `Line`, `Column`), `Kind` enum, keyword lookup table, `Token` struct.
- **`schema/lexer`**: Single-pass UTF-8 scanner yielding `token.Token` values with accurate line/column tracking, comments, strings with escapes, decimal and hex literals. Usable directly by external tools.
- **`schema/ast`**: Pure syntax tree structs with start/end positions: `File`, `Option`, `TypeDecl`, `MessageDecl`, `FieldDecl`, `ScalarType`, `StructType`, `TLVType`, `UnionType`, `CustomType`, `TypeRef`, `Expr` (`FieldRef`, `SliceExpr`, `BinaryExpr`, `InExpr`, `UnaryExpr`, `Literal`). Includes a canonical `Format(file *File) string` printer used by `cmd/iso8583fmt`.
- **`schema/parser`**: Recursive-descent parser consuming `lexer.Lexer`. Collects structured `Error` values with positions, supports error recovery to report multiple syntax issues in a single pass.
- **`schema/model`**: Semantic analyzer transforming `*ast.File` into an immutable `*model.Schema`. Responsibilities:
  - Name uniqueness across types, messages, fields, struct members, and TLV tags.
  - Forward reference resolution for named types.
  - Cycle detection (DFS with color marking).
  - Range validation for field numbers, MTI format, length widths/maxima, slice bounds.
  - Union discriminant resolution and ordering checks (discriminant field must precede union field).
  - Error collection returning rich `model.ErrorList` with source positions.

### 2.2 Runtime Packages

- **`wire/bitmap`**: a generic presence bitmask, not an ISO 8583 bitmap.
  - `Bitmap` over 64, 128, or 192 bits, 1-based positions, growing by 64-bit blocks as positions are set.
  - Encodes/decodes `binary` (8 bytes per block), `hex` (16 uppercase ASCII hex characters per block), and `ebcdic_hex` (the same 16 characters translated through the EBCDIC codepage).
  - Provides `Set`, `Clear`, `Has`, `Positions() []int`, `Blocks() int`, `Encode`, `Decode`.
  - Continuation semantics (bit 1 means "a second block follows") are a policy the caller supplies, so the package stays protocol-agnostic.
- **`wire/format`**:
  - Character/byte codecs: `ASCII`, `EBCDIC` (full CP037 and CP1047 256-byte bijective tables), `BCD`/`LBCD` (packed decimal with left/right nibble alignment), `Binary`, `Hex`.
  - Content-class validators: `Numeric`, `Alpha`, `Alphanumeric`, `Binary`, `Hex`, `SignedNumeric` (`x+n`), `Track` (`z`).
  - Length codecs: `Fixed(n)` and `VarLen(digits, max, lengthEncoding)` covering `LVAR` (1), `LLVAR` (2), `LLLVAR` (3), `LLLLVAR` (4).
  - Padding helpers (`PadLeft`, `PadRight`, `UnpadLeft`, `UnpadRight`) and nibble alignment helpers for BCD.
  - `Custom` interface:
    ```go
    type Custom interface {
        Encode(v any) ([]byte, error)
        Decode(data []byte) (value any, consumed int, err error)
    }
    ```
  - Thread-safe `Registry` mapping custom key strings to `Custom` implementations.
- **`wire/tlv`**: a thin adapter over `github.com/mniak/tlv` v0.0.3.
  - BER mode delegates to `tlv.ParseBER` and `tlv.TLV.Bytes()`, reusing that module's multi-byte tag (`0x1F` high-tag-number form) and long-length (`0x81..0x84`) handling instead of re-implementing it.
  - Non-BER mode adds fixed-width framing this project needs and the upstream module does not cover: `TagBytes` (1..4) with `LengthMode` `binary`, `bcd`, or `ascii`.
  - Re-exports `tlv.Tag`, `tlv.Entry`, and `tlv.TLV` so consumers do not need two import paths, and preserves unknown tags as `[]tlv.Entry` for lossless round-trips.
- **`wire/positional`**:
  - Sequential positional codec for `struct` types: members packed back-to-back, encoded and decoded in ascending index order, with no tags or bitmap.
  - Reports per-member consumption so a truncated member produces a precise error offset.
- **`wire/framing`**:
  - Stream helpers over `io.Reader` and `io.Writer`: `ReadExact`, `WriteAll`, and length-prefix framing with strict maximum-frame guards.
  - Prefix codecs: `Uint16BE`, `Uint32BE`, `ASCII4`, and `BCD2` (two packed-BCD bytes holding a 4-digit decimal length, common on mainframe links).
- **`iso8583`** (runtime root):
  - `Spec` and `FieldSpec` describing messages at runtime (generated code embeds or constructs `*iso8583.Spec` directly).
  - `Message` interface:
    ```go
    type Message interface {
        Spec() *Spec
        encoding.BinaryMarshaler
        encoding.BinaryUnmarshaler
    }
    ```
  - `Marshal(v Message, opts ...Option) ([]byte, error)`
  - `Unmarshal(data []byte, v Message, opts ...Option) error`
  - `NewEncoder(w io.Writer, opts ...Option) *Encoder`
  - `NewDecoder(r io.Reader, opts ...Option) *Decoder`
  - `GenericMessage` for dynamic schema-driven encode/decode (used by `cmd/iso8583dump` and schema-only callers).
  - Union evaluator interpreting `*model.Expr` against already-decoded field values and MTI.
  - Forward-only `Scanner` (see §2.3).
  - Opt-in `Observer` (see §2.4).
  - Typed sentinel errors (`ErrInvalidMTI`, `ErrTruncated`, `ErrLengthOverflow`, `ErrNoUnionMatch`, `ErrUnknownCustomFormat`, `ErrInvalidBitmap`).

### 2.3 Forward-Only `Scanner`

Routers, correlators, and `contrib/ondari.FieldTagger` need one or two fields
out of a frame — usually the MTI and field 11 — and pay for a full `Unmarshal`
to get them. `Scanner` walks the frame once, in field order, without decoding
values it is not asked for:

```go
type Scanner struct { /* ... */ }

func NewScanner(spec *Spec, data []byte) *Scanner

func (s *Scanner) MTI() string
func (s *Scanner) Scan() bool                  // advance to the next present field
func (s *Scanner) Field() int                  // current field number
func (s *Scanner) Bytes() []byte               // raw payload, a sub-slice of data (no copy)
func (s *Scanner) Value() (any, error)         // decode the current field on demand
func (s *Scanner) Err() error
```

Invariants:

- No allocation per field: `Bytes` returns a sub-slice of the input, and
  `Value` allocates only when it is called.
- Strictly forward-only; a caller that needs a later field stops scanning as
  soon as it has seen it (`FieldTagger` stops right after field 11).
- The scan never decodes a `union`, `tlv`, or `custom` payload unless `Value`
  asks for it, so a frame with an unregistered custom format can still be routed.
- Length-prefix bounds are checked on every step, so a malformed frame ends the
  scan with `Err() != nil` rather than reading out of range.

### 2.4 Observability and Redaction

```go
type Observer interface {
    OnEncode(Event)
    OnDecode(Event)
    OnError(Event)
}
```

`Event` includes `Operation`, `MessageName`, `MTI`, `Fields` (decoded/encoded
snapshot), `Raw` (optional copy of wire bytes), `Duration`, and `Err`. Default
is `nil`: zero overhead, zero I/O, no goroutines.

Redaction is explicit, never implicit:

- Fields marked `sensitive` in the schema carry that flag into `FieldSpec`.
- `iso8583.Redact(ev Event) Event` returns a copy whose sensitive values are
  replaced by a fixed mask, and whose `Raw` is dropped. Callers choose to apply
  it; the runtime does not apply it for them.
- `RedactWith(mask Masker)` builds a filter with custom behaviour, such as PAN
  masking that keeps the first 6 and last 4 digits.
- `cmd/iso8583dump` masks by default and only prints raw sensitive values when
  invoked with `-unsafe-show-sensitive`.

## 3. Code Generation Design

The `generator` package consumes `*model.Schema` and emits deterministic Go source formatted with `go/format`.

### 3.1 File Separation

- Output filename defaults to `<input>.iso.go` (or `-o <path>`).
- Every generated file starts with:
  ```go
  // Code generated by iso8583gen. DO NOT EDIT.
  ```
- Regenerating overwrites only `*.iso.go`. User logic, handlers, validators, and custom formats live in separate `.go` files and are never modified.

### 3.2 Generated Types

For each schema:

- Package-level constants for message MTIs (`MTIAuthorization = "0100"`) and field numbers (`FieldAuthorizationPan = 2`, etc.).
- Named Go types for every `type` declaration:
  - Scalar aliases (`type Pan string`, `type Mac []byte`).
  - Structs for `struct` types with fields in declaration order.
  - Structs for `tlv` types with typed fields plus `Unknown []tlv.Entry`.
  - Discriminated structs for `union` types with one pointer field per variant plus a `Default` field and helper accessor methods.
- A Go struct per `message` with:
  - `MTI string`
  - Typed fields for each declared field number (optional pointer/value representation matching zero-value presence semantics)
  - `MarshalBinary() ([]byte, error)`
  - `UnmarshalBinary(data []byte) error`
  - `Spec() *iso8583.Spec`
  - `MarshalWithOptions(opts ...iso8583.Option) ([]byte, error)`
  - `UnmarshalWithOptions(data []byte, opts ...iso8583.Option) error`
- A package-level `Schema()` function returning the embedded `*model.Schema` / `*iso8583.Spec` registry so runtime tools can inspect messages without re-reading disk files.

## 4. Integration with `github.com/mniak/ondari`

Integration is purely structural in the root module:

1. **Payload codec**: generated message pointers `*M` implement `encoding.BinaryMarshaler` and `encoding.BinaryUnmarshaler`, so `ondari/codec.Binary[M]()` works directly with zero adapters.
2. **Framing**: ISO 8583 commonly uses 2-byte big-endian length prefixes, matching `ondari/framing.LengthPrefix(framing.Uint16BE)`.
3. **Correlation (`contrib/ondari` nested module)**:
   - `FieldTagger` implements `ondari/mux.Tagger` (`Wrap(tag string, payload []byte) ([]byte, error)` and `Unwrap(frame []byte) (tag string, payload []byte, err error)`). It reads/writes a configured numeric fixed-length field (such as field 11 STAN) directly in the wire frame, updating the bitmap when needed, and is safe for concurrent use. `Unwrap` uses `iso8583.Scanner` and stops as soon as the tag field has been read, so correlation never pays for a full decode.
   - `STANPool` / `STANPoolFactory` implement `ondari/mux.TagPool` and `ondari/mux.TagPoolFactory`, producing zero-padded decimal strings (e.g., `"000001"`..`"999999"`), skipping in-flight tags, returning `mux.ErrNoFreeTag` when exhausted, and supporting `Release` and `Abandon`.

## 5. CLI Tools

All non-example commands live in the root module so `go install github.com/mniak/iso8583gen/cmd/...@v0.0.2` succeeds cleanly:

- **`cmd/iso8583gen`**:
  - Flags: `-schema <path>` (or positional args), `-o <output>`, `-package <name>`.
  - Parses, validates, generates, and writes `*.iso.go`.
- **`cmd/iso8583fmt`**:
  - Flags: `-w` (write in place), `-d` (diff/check exit code).
  - Formats schema files canonically using `ast.Format`.
- **`cmd/iso8583dump`**:
  - Flags: `-schema <path>`, `-message <name>`, `-hex <data>` (or reads hex from stdin), `-unsafe-show-sensitive`.
  - Decodes using `iso8583.GenericMessage` and prints a field-by-field breakdown to stdout, masking `sensitive` values unless `-unsafe-show-sensitive` is given.

## 6. Reliability and Security Invariants

- **Zero side effects**: no library package imports or calls `fmt.Print*`, `log.*`, `os.Stdout`, `os.Stderr`, or file writes.
- **Bounded allocation**: decoders check length prefixes against declared `max` and remaining slice length before allocating buffers.
- **Concurrency**: `*model.Schema`, `*iso8583.Spec`, `format.Custom` implementations, `format.Registry`, and `contrib/ondari.FieldTagger` / `STANPool` are safe for concurrent use.
- **Round-trip fidelity**: `Unmarshal(Marshal(m))` preserves all declared fields, unknown TLV tags, and MTI.
- **No implicit disclosure**: `sensitive` values are never written anywhere by library packages; redaction filters are opt-in and `cmd/iso8583dump` masks by default.

## 7. Testing and Verification Strategy

- Unit tests with table-driven cases for every package, using `github.com/stretchr/testify` (`assert` for soft checks, `require` for preconditions).
- Fuzz targets:
  - `schema/lexer`: `FuzzLexer`
  - `schema/parser`: `FuzzParser`
  - `wire/format`: round-trip fuzzing for EBCDIC, BCD/LBCD, Hex, ASCII, VarLen
  - `wire/tlv`: `FuzzDecode`
  - `iso8583`: `FuzzUnmarshal`, `FuzzScanner`
- Golden-file tests in `generator` plus a compilation test that runs `go test` / `go build` on generated code for a full-featured schema (positional struct, EBCDIC, TLV, union, custom format).
- Integration test in `contrib/ondari` using `ondari/channel.Listen`, `framing.LengthPrefix(framing.Uint16BE)`, `mux.Tagged`, and `codec.Binary`.
- Static check ensuring no library package prints to stdout/stderr or writes files.
- Release verification for `v0.0.2`: clean temporary directory running `go get github.com/mniak/iso8583gen@v0.0.2` and `go install github.com/mniak/iso8583gen/cmd/...@v0.0.2`.
