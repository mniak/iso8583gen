# Changelog

## Unreleased

- Added `iso8583gen` to generate typed Go messages and codecs from schemas.
- Added schema parsing, canonical formatting, semantic validation and dynamic
  compilation to ISO 8583 runtime specifications.
- Added message encoding, decoding, streaming, partial scanning and explicit
  redaction of sensitive fields.
- Added reusable wire codecs for scalar formats, bitmaps, positional records,
  TLV data and frame length prefixes.
- Added `iso8583fmt` and `iso8583dump` for formatting schemas and inspecting
  messages with sensitive values masked by default.
- Added a separate Ondari integration with STAN pools and field-based tagging.
