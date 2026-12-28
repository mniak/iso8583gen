# Language server playground

Two dense schemas to exercise the editor features of `iso8583lsp` by hand.
Both parse and analyze cleanly, so the Problems panel starts empty and every
diagnostic you see is one you introduced.

- `playground.iso8583` — every type form in one file: alias chains, a forward
  reference, scalars in each length kind, class and encoding, padding, BCD
  alignment, `sensitive`, structs nested in structs, BER-TLV and tagged TLV,
  a switch union, a predicate union, a custom format, and four messages that
  share types.
- `scoping.iso8583` — name resolution corner cases: a selector shared by two
  messages that cannot be renamed, and three `code` fields shadowing each other
  across nested scopes.

Open them in VS Code with the extension installed, or point any LSP client at
`iso8583lsp`:

```sh
cd editors/vscode && npm run build
code --extensionDevelopmentPath="$PWD" ../../examples/lsp/playground.iso8583
```

## Rename (F2)

In `playground.iso8583`:

| Symbol | Expected result |
| --- | --- |
| `Trace` on its declaration | 5 edits: the declaration, the `Stan` alias, `originalStan` in `OriginalData`, and `stan` in `Authorization` and `Approval` |
| `stan` in `Approval` | 1 edit, because field names are scoped to their message |
| `processing` in the `Routing` selector | 2 edits: the selector and field 3 of `Authorization`, the only message using `Routing` |
| `originalMti` in the `detail` selector | 2 edits inside `OriginalData`, reached through both `original` and `replacement` |
| `transmission` in `Authorization` | 1 edit; the member of `OriginalData` keeps its name |
| `flags` inside the union arm | 1 edit, scoped to that anonymous struct |

Renames that must be refused:

- `kind` in `scoping.iso8583`, on the `Choice` selector or on either `kind`
  field: `Choice` is reached from `First` directly and from `Second` through
  `Wrapper`, so the selector has two possible declarations. F2 reports that the
  symbol cannot be renamed instead of rewriting the wrong field.
- `Trace` to `Amount`, `Authorization` to `Reversal`, or `stan` to `mti`:
  the new name already exists or is reserved.
- `pan` to `1pan`, to `a b` or to an empty name: not an identifier.

## Definition (F12) and references (Shift+F12)

- `Stan` on field 11 of `Reversal` jumps to `type Stan`, and `Trace` there jumps
  on to the scalar — an alias chain walked one hop at a time.
- `Reference` on field 95 of `Reversal` jumps forward to `type OriginalData`,
  declared after its first use.
- `code` in the innermost union of `Shadowing` resolves to the `code` of the
  enclosing `nested` struct, while `code` in the `choice` union at field 11
  resolves to field 2 of the message. Same name, four declarations, each lookup
  landing in the nearest scope.
- Shift+F12 on `Amount` lists its uses in `Refund`, `Authorization` and both
  field 4 and the `default` arm of `Reversal`; on `Currency` it also reaches the
  `chipCurr` member inside `Emv`.
- Document highlight marks the declaration and every reference as soon as the
  caret enters any `processing` in `Reversal`, including the two occurrences
  inside the predicate arms.

## Hover

- `track2` in `Authorization` reports the resolved `Track2`: class `track`,
  `llvar(37)`, length prefix and payload in BCD, pad right `"F"`, sensitive.
- `amount` in `ChipAdvice` shows the BCD alignment of `BcdAmount` and its odd
  digit count.
- `terminal` shows the EBCDIC encoding and the space padding, resolved through
  `EbcdicTerminal`.
- A message name shows its `mti`, `mti_encoding` and `bitmap`, so `ChipAdvice`
  reports a BCD MTI and a binary bitmap while `Approval` reports the ASCII and
  hex defaults from the file options.

## Completion (Ctrl+Space)

- After `option ` at the top of the file: the seven supported option names.
  After `option tlv_length = `: `ber`, `binary`, `bcd`, `ascii`.
- On a fresh line inside a `message` body: `mti`, `bitmap`, `mti_encoding`.
- After `70: something `: the length keywords, `struct`, `tlv`, `union`,
  `custom`, plus every type declared in the file.
- After `fixed(6) `: the content classes; after `fixed(6) numeric `: only the
  encodings that class accepts, so `signed_numeric` offers `ascii` and `ebcdic`
  and nothing else.
- Inside an attribute block: `sensitive`, with `pad` and `length` filtered to
  the ones that type allows, and anything already written removed.
- Inside the predicate union at field 60 of `Reversal`: the fields visible at
  that point, so `mti`, `processing`, `amount`, `stan` and `currency` but not
  `original`, plus `default`. Inside the body of the switch union `Routing`,
  where the selector is already fixed, only `default` is offered.

## Outline, formatting and diagnostics

Open Outline to walk `OriginalData` down to `reasonCode` inside the union arm,
and `Emv` down to its tags. Delete an alignment run of spaces and format the
document to get the canonical layout back.

To see diagnostics, try these one at a time and undo:

- Change `Trace` on field 11 of `Approval` to `Missing`: unknown type.
- Change field `49` of `ChipAdvice` to `55`: duplicate field number.
- Change field `3` of `Authorization` to `50`: the `Routing` selector would then
  read a field decoded after the union itself.
- Add `{ sensitive; }` to `original` in `Reversal`: not allowed on a struct.
- Change `signed_numeric` in `NetAmount` to use `bcd`: incompatible encoding.
- Delete the closing brace of `Emv`: a syntax error replaces the semantic
  diagnostics until you restore it, while highlighting and Outline keep working
  on what parsed.
