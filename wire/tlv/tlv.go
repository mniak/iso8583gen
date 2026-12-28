// Package tlv encodes and decodes Tag-Length-Value sequences, both in BER-TLV
// form (EMV field 55 and friends) and in the fixed-width non-BER forms used by
// proprietary ISO 8583 subfields.
//
// The package knows nothing about ISO 8583: it moves bytes in and out of a
// [TLV] list and never writes to stdout, stderr, or files.
//
// # Delegation
//
// BER mode is a thin adapter over github.com/mniak/tlv: multi-byte tags
// (high-tag-number form, where tag&0x1F == 0x1F and continuation bytes follow
// while bit 0x80 is set) and definite lengths (short form plus the 0x81..0x84
// long forms) are parsed by [tlv.ParseBER], [tlv.TagEncoder] and
// [tlv.BERLengthEncoder], and encoded by [tlv.TLV.Bytes]. None of that is
// reimplemented here.
//
// Fixed mode is what the upstream module does not cover and this package adds:
// a tag of a fixed width of 1 to 4 bytes followed by a fixed-width length in
// binary, packed BCD, or ASCII decimal digits.
//
// # Ordering and unknown-tag preservation
//
// Decoding keeps every entry it finds, in wire order, including tags a
// consumer did not declare, so nothing is silently dropped. [Partition]
// separates declared entries from undeclared ones, and [Order] puts a list back
// into the canonical encode order this package guarantees:
//
//   - first, every entry whose tag appears in the declared list, grouped by
//     declared tag and following the declaration order of that list;
//   - then, every remaining (undeclared) entry, in the order it was read from
//     the wire.
//
// Within a single tag, repeated occurrences keep their relative wire order, so
// the transformation is stable. [Codec.Encode] itself never reorders: it writes
// the list exactly as given, so a caller that wants the canonical order passes
// the list through [Order] first.
//
// # Round-tripping
//
// Decode(Encode(entries)) returns the same entries for every mode, with
// Entry.Length always set to len(Entry.Value).
//
// Encode(Decode(data)) returns the same bytes for every fixed mode, whose
// framing is canonical by construction. In BER mode it returns the same bytes
// only when the input already used the minimal definite length form: the long
// forms are redundant encodings (length 8 may be written 0x08, 0x81 0x08 or
// 0x84 0x00 0x00 0x00 0x08) and re-encoding normalises them to the shortest
// one. Re-encoding is idempotent after that first normalisation.
package tlv

import (
	"fmt"
	"math"

	"github.com/mniak/tlv"
)

// Types re-exported from github.com/mniak/tlv so consumers need a single
// import path. They are aliases, not new types, so values cross package
// boundaries without conversion and the upstream methods
// ([tlv.TLV.Lookup], [tlv.TLV.GetValue], [tlv.TLV.Clone], [tlv.Tag.Name],
// [tlv.Value.Hex] and the others) remain available.
type (
	// Tag is a TLV tag, holding its bytes as a big-endian number (e.g. 0x9F02).
	Tag = tlv.Tag
	// Entry is a single Tag-Length-Value data object.
	Entry = tlv.Entry
	// TLV is an ordered list of data objects. A tag may appear more than once.
	TLV = tlv.TLV
	// Value is the value of a data object.
	Value = tlv.Value
)

// Tag width bounds for fixed-width (non-BER) mode.
const (
	// MinTagBytes is the smallest tag width [Fixed] accepts.
	MinTagBytes = 1
	// MaxTagBytes is the largest tag width [Fixed] accepts, bounded by the
	// 32 bits of [Tag].
	MaxTagBytes = 4
)

// LengthMode selects how the length part of an entry is framed. It mirrors the
// schema option tlv_length.
type LengthMode int

const (
	// LengthBER frames tags and lengths with BER-TLV rules, delegating to
	// github.com/mniak/tlv. It is the zero value, so the zero [Codec] is a
	// valid BER codec.
	LengthBER LengthMode = iota
	// LengthBinary frames the length as [LengthBinaryBytes] big-endian bytes.
	LengthBinary
	// LengthBCD frames the length as [LengthBCDBytes] packed BCD bytes.
	LengthBCD
	// LengthASCII frames the length as [LengthASCIIDigits] ASCII decimal digits.
	LengthASCII
)

// Fixed-mode length widths.
//
// Two big-endian bytes is the binary width because it is the only one that
// covers every value an ISO 8583 TLV field can carry: a single byte stops at
// 255, which EMV data such as an issuer public key certificate already exceeds,
// while two bytes reach 65535 and match the 2-byte big-endian prefix used
// everywhere else in this module (wire/framing.Uint16BE). The decimal widths
// are chosen to agree with each other: four digits, in packed BCD or in ASCII,
// so the same schema can switch between bcd and ascii without changing the
// largest value it can describe.
const (
	// LengthBinaryBytes is the width of a [LengthBinary] length field.
	LengthBinaryBytes = 2
	// LengthBCDBytes is the width of a [LengthBCD] length field.
	LengthBCDBytes = 2
	// LengthASCIIDigits is the width of a [LengthASCII] length field.
	LengthASCIIDigits = 4
)

// maxBERLength is the largest value [tlv.TLV.Bytes] can frame, since the BER
// long form carries at most four length bytes.
const maxBERLength = math.MaxUint32

// Width returns the number of bytes the length field occupies, or 0 for
// [LengthBER], whose length field is variable.
func (m LengthMode) Width() int {
	switch m {
	case LengthBinary:
		return LengthBinaryBytes
	case LengthBCD:
		return LengthBCDBytes
	case LengthASCII:
		return LengthASCIIDigits
	default:
		return 0
	}
}

// MaxLength returns the largest value length the mode can frame.
func (m LengthMode) MaxLength() int {
	switch m {
	case LengthBinary:
		return 1<<(8*LengthBinaryBytes) - 1
	case LengthBCD:
		return pow10(2*LengthBCDBytes) - 1
	case LengthASCII:
		return pow10(LengthASCIIDigits) - 1
	default:
		return maxBERLength
	}
}

// String returns the schema name of the mode.
func (m LengthMode) String() string {
	switch m {
	case LengthBER:
		return "ber"
	case LengthBinary:
		return "binary"
	case LengthBCD:
		return "bcd"
	case LengthASCII:
		return "ascii"
	default:
		return fmt.Sprintf("LengthMode(%d)", int(m))
	}
}

// Valid reports whether the mode is one of the defined constants.
func (m LengthMode) Valid() bool {
	switch m {
	case LengthBER, LengthBinary, LengthBCD, LengthASCII:
		return true
	default:
		return false
	}
}

// Codec encodes and decodes a TLV sequence in one framing. The zero value is a
// BER codec. A Codec is immutable and safe for concurrent use.
type Codec struct {
	tagBytes int
	length   LengthMode
}

// BER returns a codec using BER-TLV rules for tags and lengths.
func BER() Codec {
	return Codec{length: LengthBER}
}

// Fixed returns a codec using a fixed tag width of tagBytes bytes
// ([MinTagBytes]..[MaxTagBytes]) and the given length framing.
//
// When mode is [LengthBER] the result is [BER] and tagBytes is ignored, so a
// caller holding the schema defaults tag_bytes and tlv_length can build either
// framing through this one constructor. tagBytes is still validated in that
// case.
func Fixed(tagBytes int, mode LengthMode) (Codec, error) {
	if tagBytes < MinTagBytes || tagBytes > MaxTagBytes {
		return Codec{}, &Error{
			Op:   opConfig,
			Kind: ErrInvalidTag,
			Err:  fmt.Errorf("tag width %d is outside %d..%d", tagBytes, MinTagBytes, MaxTagBytes),
		}
	}
	if !mode.Valid() {
		return Codec{}, &Error{
			Op:   opConfig,
			Kind: ErrInvalidLength,
			Err:  fmt.Errorf("unknown length mode %d", int(mode)),
		}
	}
	if mode == LengthBER {
		return BER(), nil
	}
	return Codec{tagBytes: tagBytes, length: mode}, nil
}

// MustFixed is [Fixed] for constant arguments, panicking when they are
// invalid. It is meant for package-level variables and generated code.
func MustFixed(tagBytes int, mode LengthMode) Codec {
	codec, err := Fixed(tagBytes, mode)
	if err != nil {
		panic(err)
	}
	return codec
}

// Mode returns the length framing of the codec.
func (c Codec) Mode() LengthMode {
	return c.length
}

// TagBytes returns the fixed tag width of the codec, or 0 in BER mode, where
// tags are 1 to 4 bytes wide depending on their own bytes.
func (c Codec) TagBytes() int {
	if c.length == LengthBER {
		return 0
	}
	return c.tagBytes
}

// String describes the codec framing.
func (c Codec) String() string {
	if c.length == LengthBER {
		return "tlv(ber)"
	}
	return fmt.Sprintf("tlv(tag: %d, length: %s)", c.tagBytes, c.length)
}

func pow10(n int) int {
	result := 1
	for range n {
		result *= 10
	}
	return result
}
