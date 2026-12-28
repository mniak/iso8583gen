# iso8583gen — Design Document

## 1. Goals and Non-Goals

### Goals

- Provide a protobuf-style workflow for ISO 8583: declarative schema -> reusable AST/model -> decoupled Go code generator -> small zero-dependency runtime.
- Support positional binary subfields (`struct`), EBCDIC, TLV (BER-TLV and fixed widths), conditional `union`s referencing other fields, and programmer-defined `custom` formats.
- Operate strictly on `io.Reader`, `io.Writer`, and `[]byte` with no transport implementation.
- Provide opt-in observability hooks (`iso8583.Observer`) with zero automatic output to stdout, stderr, or files.
- Integrate structurally with `github.com/mniak/ondari` (zero `ondari` imports in the core module).

### Non-Goals

- TCP/TLS networking or connection management.
- Modifying hand-written user files during code generation.
- Automatic logging or telemetry side effects.
- Code generation for languages other than Go.

## 2. Package Architecture

The root module (`github.com/mniak/iso8583gen`, `go 1.26`) has **zero third-party dependencies**. Dependencies flow strictly downward:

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

iso8583/bitmap    iso8583/format    iso8583/tlv    iso8583/io
        \               |               /             /
         \              |              /             /
                        iso8583 (runtime)

generator  ---> schema/model + iso8583/format
cmd/iso8583gen  ---> schema/parser + schema/model + generator
cmd/iso8583fmt  ---> schema/parser + schema/ast
cmd/iso8583dump ---> schema/parser + schema/model + iso8583

contrib/ondari  (separate go.mod) ---> iso8583 + github.com/mniak/ondari
examples/*      (separate go.mod) ---> iso8583gen + contrib/ondari
```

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

- **`iso8583/bitmap`**:
  - Supports primary (64 bits, 8 bytes), secondary (128 bits, 16 bytes), and tertiary (192 bits, 24 bytes) bitmaps.
  - Encodes/decodes in both `binary` and uppercase `hex` formats.
  - Provides `Set`, `Clear`, `Has`, `Fields() []int`, `Encode`, `Decode`.
- **`iso8583/format`**:
  - Character/byte codecs: `ASCII`, `EBCDIC` (full CP037 and CP1047 256-byte bijective tables), `BCD` (packed decimal, handles odd/even lengths), `Binary`, `Hex`.
  - Length codecs: `Fixed(n)`, `VarLen(digits, max, lengthEncoding)` covering `LLVAR` (2), `LLLVAR` (3), `LLLLVAR` (4).
  - Padding helpers (`PadLeft`, `PadRight`, `UnpadLeft`, `UnpadRight`).
  - `Custom` interface:
    ```go
    type Custom interface {
        Encode(v any) ([]byte, error)
        Decode(data []byte) (value any, consumed int, err error)
    }
    ```
  - Thread-safe `Registry` mapping custom key strings to `Custom` implementations.
- **`iso8583/tlv`**:
  - BER-TLV encoder/decoder supporting 1-byte and multi-byte tags (high-tag-number form `0x1F`) and short/long lengths (`0x81..0x84`).
  - Configurable fixed-width mode (`TagBytes`, `LengthMode`: `ber`, `binary`, `bcd`, `ascii`).
  - Entry preservation for unknown tags to guarantee lossless round-trips.
- **`iso8583/io`**:
  - Stream helpers over `io.Reader` and `io.Writer`: `ReadExact`, `WriteAll`, optional length-prefix framing (`Uint16BE`, `Uint32BE`, `ASCII4`) with strict maximum-frame guards.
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
  - Opt-in `Observer`:
    ```go
    type Observer interface {
        OnEncode(Event)
        OnDecode(Event)
        OnError(Event)
    }
    ```
    `Event` includes `Operation`, `MessageName`, `MTI`, `Fields` (decoded/encoded snapshot), `Raw` (optional copy of wire bytes), `Duration`, and `Err`. Default is `nil` (zero overhead, zero I/O).
  - Typed sentinel errors (`ErrInvalidMTI`, `ErrTruncated`, `ErrLengthOverflow`, `ErrNoUnionMatch`, `ErrUnknownCustomFormat`, `ErrInvalidBitmap`).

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
   - `FieldTagger` implements `ondari/mux.Tagger` (`Wrap(tag string, payload []byte) ([]byte, error)` and `Unwrap(frame []byte) (tag string, payload []byte, err error)`). It reads/writes a configured numeric fixed-length field (such as field 11 STAN) directly in the wire frame, updating the bitmap when needed, and is safe for concurrent use.
   - `STANPool` / `STANPoolFactory` implement `ondari/mux.TagPool` and `ondari/mux.TagPoolFactory`, producing zero-padded decimal strings (e.g., `"000001"`..`"999999"`), skipping in-flight tags, returning `mux.ErrNoFreeTag` when exhausted, and supporting `Release` and `Abandon`.

## 5. CLI Tools

All non-example commands live in the root module with zero third-party dependencies so `go install github.com/mniak/iso8583gen/cmd/...@v0.0.2` succeeds cleanly:

- **`cmd/iso8583gen`**:
  - Flags: `-schema <path>` (or positional args), `-o <output>`, `-package <name>`.
  - Parses, validates, generates, and writes `*.iso.go`.
- **`cmd/iso8583fmt`**:
  - Flags: `-w` (write in place), `-d` (diff/check exit code).
  - Formats schema files canonically using `ast.Format`.
- **`cmd/iso8583dump`**:
  - Flags: `-schema <path>`, `-message <name>`, `-hex <data>` (or reads hex from stdin).
  - Decodes using `iso8583.GenericMessage` and prints field-by-field breakdown to stdout.

## 6. Reliability and Security Invariants

- **Zero side effects**: no library package imports or calls `fmt.Print*`, `log.*`, `os.Stdout`, `os.Stderr`, or file writes.
- **Bounded allocation**: decoders check length prefixes against declared `max` and remaining slice length before allocating buffers.
- **Concurrency**: `*model.Schema`, `*iso8583.Spec`, `format.Custom` implementations, `format.Registry`, and `contrib/ondari.FieldTagger` / `STANPool` are safe for concurrent use.
- **Round-trip fidelity**: `Unmarshal(Marshal(m))` preserves all declared fields, unknown TLV tags, and MTI.

## 7. Testing and Verification Strategy

- Unit tests with table-driven cases for every package.
- Fuzz targets:
  - `schema/lexer`: `FuzzLexer`
  - `schema/parser`: `FuzzParser`
  - `iso8583/format`: round-trip fuzzing for EBCDIC, BCD, Hex, ASCII, VarLen
  - `iso8583/tlv`: `FuzzDecode`
  - `iso8583`: `FuzzUnmarshal`
- Golden-file tests in `generator` plus a compilation test that runs `go test` / `go build` on generated code for a full-featured schema (positional struct, EBCDIC, TLV, union, custom format).
- Integration test in `contrib/ondari` using `ondari/channel.Listen`, `framing.LengthPrefix(framing.Uint16BE)`, `mux.Tagged`, and `codec.Binary`.
- Static check ensuring no library package prints to stdout/stderr or writes files.
- Release verification for `v0.0.2`: clean temporary directory running `go get github.com/mniak/iso8583gen@v0.0.2` and `go install github.com/mniak/iso8583gen/cmd/...@v0.0.2`.
