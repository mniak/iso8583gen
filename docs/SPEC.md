# iso8583gen Schema Language Specification (v1)

## 1. Overview

`iso8583gen/1` is a declarative schema language for describing ISO 8583 message layouts, reusable field types, composite subfields, conditional unions, and programmer-defined custom formats.

A schema file is UTF-8 encoded text (recommended extension `.iso8583`). It is designed to be:

- Unambiguous to lex and parse with a single-token lookahead recursive-descent parser.
- Expressive enough for real-world acquirer, issuer, and switch dialects.
- Strongly validated before code generation or runtime interpretation.
- Decoupled from Go-specific hand-written code.

## 2. Lexical Structure

### 2.1 Whitespace and Comments

- Spaces, tabs (`\t`), carriage returns (`\r`), and newlines (`\n`) separate tokens and are otherwise insignificant.
- Line comments start with `//` and extend to the end of the line.
- Block comments start with `/*` and end with `*/`. Block comments do not nest.

### 2.2 Identifiers and Keywords

```
ident = (letter | '_') { letter | digit | '_' }
```

Keywords are reserved identifiers:

```
syntax   package  option   type     message
struct   tlv      union    custom   by       default
fixed    lvar     llvar    lllvar   llllvar  bytes
numeric  alpha    alphanumeric  binary  hex
signed_numeric    track
ascii    ebcdic   bcd      ebcdic_hex
pad      left     right    char     sensitive
mti      mti_encoding      bitmap   tag      length   ber
true     false    in
```

### 2.3 Literals

- **Decimal integer**: `[0-9]+` (e.g., `0`, `12`, `999`).
- **Hexadecimal integer**: `0x[0-9a-fA-F]+` or `0X[0-9a-fA-F]+` (e.g., `0x9F26`, `0x95`).
- **String literal**: double-quoted UTF-8 string `"..."` with escapes `\"`, `\\`, `\n`, `\r`, `\t`, and `\xHH`. Raw multiline strings are not permitted.
- **Boolean literal**: `true` or `false`.

### 2.4 Punctuation and Operators

```
=  :  ;  ,  .  (  )  {  }  [  ]
== !=  &&  ||  !
```

## 3. File Structure

A schema file consists of:

1. An optional `syntax` declaration (must appear first if present; defaults to `"iso8583gen/1"`).
2. A required `package` declaration.
3. Zero or more `option` declarations.
4. Zero or more `type` and `message` declarations in any order.

```iso8583
syntax = "iso8583gen/1";
package acquirer;
option go_package = "example.com/acme/acquirer";

type Pan = llvar(19) numeric ascii;

message Authorization {
  mti    = "0100";
  bitmap = hex;
  2: pan Pan;
}
```

### 3.1 Supported Options

| Option | Value Type | Meaning |
| --- | --- | --- |
| `go_package` | string | Target Go import path / package name hint for generated code. |
| `bitmap` | `binary`, `hex`, or `ebcdic_hex` | Default bitmap encoding for messages in this file. |
| `mti_encoding` | `ascii`, `ebcdic`, or `bcd` | Default MTI encoding for messages in this file (`ascii` default). |
| `ebcdic_codepage` | string | Default EBCDIC codepage (`"cp037"` default, `"cp1047"` optional). |
| `length_encoding` | `ascii`, `ebcdic`, `bcd`, `binary` | Default encoding for `lvar`/`llvar`/`lllvar`/`llllvar` length prefixes. |
| `tag_bytes` | int (1..4) | Default tag width for non-BER TLV types. |
| `tlv_length` | `ber`, `binary`, `bcd`, `ascii` | Default TLV length encoding (`"ber"` default). |

Unknown options are rejected as semantic errors unless prefixed with `x_`.

## 4. Type System

Every field in a message or composite subfield has a type expression (`TypeExpr`).

### 4.1 Named Type Declarations

```iso8583
type Pan      = llvar(19) numeric ascii;
type Amount   = fixed(12) numeric ascii;
type Currency = fixed(3)  numeric ascii;
type Text     = lllvar(999) alphanumeric ebcdic;
```

- Type names must be unique within a schema file.
- Type references may appear before their declarations (forward references are resolved during semantic analysis).
- Cycles in type definitions (direct or indirect) are illegal and rejected with a cycle diagnostic.

### 4.2 Scalar Field Types

A scalar type specifies:

1. **Length kind**:
   - `fixed(N)` — exact length `N` (characters for text encodings, bytes for `binary`/`hex`, digits for `bcd`). `N >= 1`.
   - `lvar(max)` — 1-digit variable length prefix, maximum `max` (`1 <= max <= 9`).
   - `llvar(max)` — 2-digit variable length prefix, maximum `max` (`1 <= max <= 99`).
   - `lllvar(max)` — 3-digit variable length prefix, maximum `max` (`1 <= max <= 999`).
   - `llllvar(max)` — 4-digit variable length prefix, maximum `max` (`1 <= max <= 9999`).
   - `bytes(N)` — shorthand for `fixed(N) binary`.
2. **Content class** (optional for `bytes(N)`):
   - `numeric` — digits `'0'..'9'` (ISO 8583 class `n`).
   - `alpha` — ASCII letters `'A'..'Z'`, `'a'..'z'`, and space (class `a`).
   - `alphanumeric` — printable ASCII characters (0x20..0x7E) (classes `an`, `ans`).
   - `binary` — arbitrary raw bytes (class `b`).
   - `hex` — hexadecimal representation (`'0'..'9'`, `'A'..'F'`, `'a'..'f'`).
   - `signed_numeric` — ISO 8583 class `x+n`: a leading sign character (`'C'` credit / `'D'` debit) followed by digits. The declared length counts the sign character, so `fixed(13) signed_numeric` is one sign plus 12 digits. Only `ascii` and `ebcdic` encodings are allowed.
   - `track` — ISO 8583 class `z`: track 2/3 data using digits `'0'..'9'` plus the separators `'='`, `'D'`, and `'^'`. Allowed encodings are `ascii`, `ebcdic`, and `bcd`; under `bcd`, separators map to the nibbles `0xD` (`=`/`D`) and `0xC` (`^`).
3. **Wire encoding** (defaults based on content class if omitted):
   - `ascii` — 1 byte per character (default for `numeric`, `alpha`, `alphanumeric`, `hex`, `signed_numeric`, `track`).
   - `ebcdic` — 1 byte per character via configured EBCDIC codepage (`cp037` default).
   - `bcd` — packed binary-coded decimal (2 digits per byte). An odd digit count needs one pad nibble; see §4.2.1.
   - `binary` — raw bytes (default for `binary` / `bytes(N)`).
   - `hex` — ASCII-encoded uppercase hexadecimal (2 ASCII bytes per raw byte).
4. **Optional attributes** in trailing `{ ... }` or inline modifiers:
   - `pad left "0"` / `pad right " "` — padding direction and single-byte pad character for `fixed(N)` values shorter than `N`. Default: `pad left "0"` for `numeric` and `signed_numeric`, `pad right " "` for `alpha` and `alphanumeric`, no padding for `binary`.
   - `length ascii|ebcdic|bcd|binary` — overrides length prefix encoding for `lvar`/`llvar`/`lllvar`/`llllvar`.
   - `sensitive;` — marks the value as sensitive (see §4.2.2).

#### 4.2.1 BCD nibble alignment

For `bcd` encodings, `pad` selects **nibble alignment** rather than character padding:

- `pad left` (default for `bcd` and `lbcd`) places the pad nibble `0x0` in the high nibble of the first byte, so `"123"` encodes as `0x01 0x23`. On decode, the leading nibble is dropped when the expected digit count is odd.
- `pad right` places the pad nibble in the low nibble of the last byte, so `"123"` encodes as `0x12 0x30`. On decode, the trailing nibble is dropped when the expected digit count is odd.
- The pad character, if given, must be a single hexadecimal digit (`"0"` default) and is used as the pad nibble value.
- `lbcd` (BCD values whose declared length is a digit count rather than a byte count) follows the same rule: for `lvar`/`llvar`/`lllvar`/`llllvar` with `bcd` encoding, the length prefix always counts **digits**, and the payload occupies `ceil(digits / 2)` bytes.
- Encoding is deterministic: a value shorter than its declared digit count is first character-padded per the content-class default, then nibble-aligned.

#### 4.2.2 Sensitive values

Any scalar field or subfield may carry the `sensitive` attribute:

```iso8583
type Pan   = llvar(19) numeric ascii { sensitive; };
type Pin   = bytes(8) { sensitive; };
```

- `sensitive` has no effect on the wire format; encode and decode are byte-identical with or without it.
- It marks the value for redaction in `iso8583.Observer` snapshots and in `cmd/iso8583dump` output. Redaction is applied by an explicit filter, so callers who need raw values can opt out.
- `sensitive` may not be applied to `struct`, `tlv`, or `union` types directly; mark the individual members instead.

Examples:

```iso8583
type Stan     = fixed(6) numeric ascii;
type Track2   = llvar(37) track ascii { sensitive; };
type Mac      = bytes(8);
type HexMac   = bytes(8) hex;
type EbcdicId = fixed(15) alphanumeric ebcdic { pad right " "; };
type BcdAmt   = fixed(12) numeric bcd;
type OddBcd   = fixed(7) numeric bcd { pad right "0"; };
type VarData  = lllvar(999) binary { length bcd; };
type Entries  = lvar(9) numeric ascii;
type NetAmt   = fixed(13) signed_numeric ascii;
```

### 4.3 Positional Binary / Structured Subfields (`struct`)

A `struct` describes a sequence of positional subfields packed back-to-back with no tags or bitmap.

```iso8583
type CardData = struct {
  1: Country  fixed(3) numeric ascii;
  2: Flags    bytes(2) bcd;
  3: Sequence fixed(4) numeric binary;
}
```

Rules:

- Member indices are positive integers starting at `1` and must be strictly increasing within the struct.
- Member names must be unique within the struct.
- Each member has a `TypeExpr` (scalar, named type, nested `struct`, `tlv`, `union`, or `custom`).
- A `struct` may be declared standalone via `type Name = struct { ... }` or wrapped inside a variable-length outer field when referenced by a message field using an attribute override (e.g., `llvar(99)` or `lllvar(999)`).
- On the wire, members are encoded and decoded strictly in ascending index order.

### 4.4 TLV Subfields (`tlv`)

A `tlv` type describes a sequence of Tag-Length-Value entries (such as EMV field 55).

```iso8583
type Emv = tlv {
  0x9F26: Cryptogram bytes(8) hex;
  0x9F27: CidByte    bytes(1);
  0x95:   Tvr        bytes(5);
}
```

Optional TLV header parameters:

```iso8583
type CustomTlv = tlv(tag: 2, length: ascii) {
  0x0101: TerminalId fixed(8) alphanumeric ascii;
  0x0102: Payload    binary;
}
```

- When no parameters are given, `tlv` uses **BER-TLV** rules:
  - Tags: 1-byte tag when bits 5..1 are not all `1` (`tag & 0x1F != 0x1F`). Otherwise subsequent bytes continue while bit 8 (`0x80`) is set.
  - Lengths: short form (`0x00..0x7F`, 1 byte) or long form (`0x81 <len>`, `0x82 <len_hi> <len_lo>`, up to 4 length bytes).
- Unknown tags present on the wire during decode are preserved in an `Unknown []tlv.Entry` slice so round-trips do not silently drop data.
- Declared tags must be unique within the `tlv` definition.
- Member names must be unique within the `tlv` definition.

### 4.5 Conditional Unions (`union`)

A `union` chooses one of several variant types at runtime based on a condition referencing other fields in the enclosing message or struct.

Two forms are supported:

#### Switch form (selector expression)

```iso8583
union(by: proc[0:2]) {
  "00": Purchase;
  "01": Cash;
  "20", "21": Refund;
  default: Text;
}
```

#### Predicate form (boolean conditions)

```iso8583
union {
  proc[0:2] == "00" && currency == "840": UsPurchase;
  proc[0:2] in ["01", "02"]:              CashAdvance;
  default:                                RawFallback;
}
```

Rules:

- Selector and predicate expressions may reference any field name declared in the enclosing `message` or `struct` (or parent scopes).
- Supported expression operations:
  - Field reference: `proc`
  - Slice: `proc[start:end]` (0-based half-open byte/character slice; `start >= 0`, `end >= start`)
  - String, integer, hex, and boolean literals
  - Equality: `==`, `!=`
  - Membership: `in [lit1, lit2, ...]`
  - Logical operators: `!`, `&&`, `||` (standard precedence: `!` > `&&` > `||`)
  - Parentheses: `(...)`
- Evaluation checks arms strictly in declaration order; the first matching arm wins.
- If no arm matches and `default:` is present, the `default` arm is selected.
- If no arm matches and `default:` is absent, decoding/encoding returns a structured error (`ErrNoUnionMatch`).
- Referenced fields in a message must have a lower field number than the union field (or be the MTI) so streaming single-pass decoding always has the discriminant available.

### 4.6 Custom Formats (`custom`)

```iso8583
type RiskScore = custom("acme.RiskScore");
```

- Delegates wire encoding and decoding to a programmer-provided implementation of `format.Custom` registered under the exact string key (e.g., `"acme.RiskScore"`).
- Optional string/literal arguments may be attached for configuration: `custom("acme.RiskScore", "v2")`.
- If a message uses a custom format whose key is not registered at runtime, encoding/decoding fails explicitly with `ErrUnknownCustomFormat`.
- Custom types compile to `any` or a generated alias interface hook in Go so hand-written types can be wrapped cleanly without editing generated files.

## 5. Message Declarations

```iso8583
message Authorization {
  mti          = "0100";
  mti_encoding = ascii;
  bitmap       = hex;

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

Rules:

- `mti` is optional (string of 4 decimal digits). When set, `Marshal` writes it automatically and `Unmarshal` verifies it unless overridden by runtime options.
- `mti_encoding` is optional (`ascii`, `ebcdic`, or `bcd`; falls back to the file-level `mti_encoding` option, then `ascii`). It controls only the 4-digit MTI header: `ascii` and `ebcdic` occupy 4 bytes, `bcd` occupies 2 bytes.
- `bitmap` is optional (`binary`, `hex`, or `ebcdic_hex`; falls back to file-level option, then `binary`).
- Field numbers must be unique within a message and in range `1..192` (primary `1..64`, secondary `65..128`, tertiary `129..192`).
- Field 1 is reserved for the secondary bitmap indicator and cannot be declared manually. Field 65 is reserved for the tertiary bitmap indicator when any field `> 128` is declared.
- Field names must be unique within a message and valid identifiers.
- On the wire, fields are always emitted and parsed in ascending field number order.

## 6. Wire Encoding Rules

1. **MTI**: the 4 MTI digits encoded per `mti_encoding` — 4 bytes for `ascii` (`"0100"`), 4 bytes for `ebcdic` (`F0 F1 F0 F0` in cp037), 2 bytes for `bcd` (`0x01 0x00`).
2. **Bitmap**:
   - Primary bitmap covers fields `1..64` (8 bytes binary, 16 uppercase hex ASCII bytes, or 16 uppercase hex EBCDIC bytes).
   - If any field in `65..128` is present, bit 1 is set and secondary bitmap (8 bytes binary / 16 hex) follows immediately.
   - If any field in `129..192` is present, bit 65 is set and tertiary bitmap (8 bytes binary / 16 hex) follows immediately.
   - `ebcdic_hex` encodes exactly the same 16 hex characters as `hex`, but each character is translated through the configured EBCDIC codepage. Decoding accepts both uppercase and lowercase hex characters.
3. **Fields**: for each set bit in ascending order:
   - `fixed(N)`: encoded directly to the wire representation of length `N`.
   - `lvar` / `llvar` / `lllvar` / `llllvar`: decimal length prefix of width 1, 2, 3, or 4 encoded with `length_encoding`, followed by the encoded payload. With `length bcd`, prefixes of width 1 and 2 occupy one byte and widths 3 and 4 occupy two bytes; with `length binary`, widths 1 and 2 occupy one byte and widths 3 and 4 occupy two big-endian bytes.
   - `struct`: concatenated encoded members in ascending index order.
   - `tlv`: concatenated TLV entries.
   - `union`: resolved arm encoded using that arm's wire rules.
   - `custom`: bytes returned by `Custom.Encode`.
4. **Bounds checking**: decoding must reject any length prefix exceeding `max`, exceeding available bytes, or violating a configured maximum message size.

## 7. Semantic Validation Rules

Before code generation or runtime use, `schema/model` verifies:

1. `syntax` is `"iso8583gen/1"`.
2. `package` is non-empty and a valid identifier.
3. All type names and message names are unique.
4. All type references resolve to a declared `type`.
5. No type definition contains a cycle.
6. Field numbers are unique, in `1..192`, and do not collide with reserved bitmap indicator bits (`1`, and `65` when fields `> 128` exist).
7. `fixed(N)` and `bytes(N)` have `N >= 1`. `lvar` has `1 <= max <= 9`, `llvar` has `1 <= max <= 99`, `lllvar` has `1 <= max <= 999`, `llllvar` has `1 <= max <= 9999`.
8. `mti`, if present, is exactly 4 decimal digits; `mti_encoding`, if present, is one of `ascii`, `ebcdic`, `bcd`.
9. `tlv` tags are unique and positive.
10. `struct` indices are unique, positive, and strictly increasing.
11. `union` conditions reference existing fields in scope; for message fields, discriminant field numbers are strictly less than the union's field number.
12. `custom` keys are non-empty strings.
13. Content class and encoding are compatible: `signed_numeric` accepts only `ascii` and `ebcdic`; `track` accepts only `ascii`, `ebcdic`, and `bcd`; `numeric` accepts `ascii`, `ebcdic`, and `bcd`; `binary` accepts only `binary` and `hex`.
14. `pad` on a `bcd` type uses a single hexadecimal pad digit (§4.2.1); `pad` on a text encoding uses a single-byte pad character.
15. `sensitive` appears only on scalar and `custom` types, never on `struct`, `tlv`, or `union` types.
16. `bitmap`, if present, is one of `binary`, `hex`, `ebcdic_hex`.

All errors report source file, 1-based line, 1-based column, and a clear diagnostic message.

## 8. Canonical Formatting Rules (`iso8583fmt`)

- Indentation: 2 spaces.
- One blank line between top-level declarations.
- Header order: `syntax`, `package`, `option` declarations.
- Message attribute order: `mti`, `mti_encoding`, `bitmap`, followed by a blank line before the first field.
- Fields within `message` and `struct` preserve declaration order with aligned colons and type columns where practical.
- Attribute blocks with a single attribute are printed inline (`{ sensitive; }`); blocks with two or more attributes are printed one attribute per line.
- Hex tags formatted with `0x` prefix and uppercase hex digits (e.g., `0x9F26`).
- Single trailing newline at EOF.
