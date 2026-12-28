// Package format implements the byte-level primitives ISO 8583 dialects are
// built from: character and packed-decimal encodings, content-class validators,
// fixed and variable length framing, padding, and a registry for caller-supplied
// custom formats.
//
// The package knows nothing about messages, bitmaps or field numbers. It
// converts between a logical value and its wire representation and nothing
// else, so it can be reused by protocols unrelated to ISO 8583.
//
// # Logical values
//
// Every codec in this package works on a logical value of type []byte. For the
// text encodings (ASCII, EBCDIC) the logical value holds one byte per
// character; for BCD it holds one ASCII digit per decimal digit; for Binary and
// Hex it holds the raw bytes. The wire representation is what the encoding
// produces from that logical value.
//
// # Lengths
//
// A declared length is counted in the unit an encoding reports from
// LengthUnit: characters for ASCII and EBCDIC, digits for BCD and LBCD, bytes
// for Binary and Hex. Encoding.EncodedLen converts a unit count into the number
// of wire bytes it occupies.
//
// # Allocation
//
// Decoders never size a buffer from an unvalidated length prefix: Unframe
// validates a prefix against both the declared maximum and the remaining input
// before returning a sub-slice of the caller's buffer.
package format

// LengthUnit is the unit a declared length is counted in.
type LengthUnit int

const (
	// UnitByte counts raw wire bytes of the logical value.
	UnitByte LengthUnit = iota
	// UnitChar counts characters, one logical byte each.
	UnitChar
	// UnitDigit counts decimal digits, two per wire byte.
	UnitDigit
)

// String returns the schema name of the unit.
func (u LengthUnit) String() string {
	switch u {
	case UnitByte:
		return "byte"
	case UnitChar:
		return "char"
	case UnitDigit:
		return "digit"
	default:
		return "unknown"
	}
}

// Encoding converts a logical value to its wire representation and back.
//
// Implementations are stateless and safe for concurrent use. Decode is given
// the expected number of logical units because some encodings, BCD in
// particular, cannot recover that count from the wire bytes alone.
type Encoding interface {
	// Name reports the schema keyword of the encoding.
	Name() string

	// LengthUnit reports the unit a declared length is counted in.
	LengthUnit() LengthUnit

	// EncodedLen reports how many wire bytes units logical units occupy.
	// It returns a negative value for a negative unit count.
	EncodedLen(units int) int

	// Encode converts a logical value into its wire representation. It
	// returns a freshly allocated slice and never retains value.
	Encode(value []byte) ([]byte, error)

	// Decode converts the first EncodedLen(units) bytes of data into a
	// logical value of units units. It returns ErrTruncated when data is
	// shorter than that, and never retains or mutates data.
	Decode(data []byte, units int) ([]byte, error)
}

// Encodings returns every encoding the schema language names, in a stable
// order, using the default configuration of each. It exists for callers that
// enumerate encodings, such as tests and documentation tools.
func Encodings() []Encoding {
	return []Encoding{ASCII, EBCDIC, BCD, LBCD, Binary, Hex}
}

// EncodingFor returns the encoding named by the schema keyword name, which is
// one of "ascii", "ebcdic", "bcd", "lbcd", "binary" or "hex". The EBCDIC
// encoding uses the default code page; use EBCDICFor to select another.
func EncodingFor(name string) (Encoding, error) {
	switch name {
	case "ascii":
		return ASCII, nil
	case "ebcdic":
		return EBCDIC, nil
	case "bcd":
		return BCD, nil
	case "lbcd":
		return LBCD, nil
	case "binary":
		return Binary, nil
	case "hex":
		return Hex, nil
	default:
		return nil, &EncodingError{Encoding: name, Err: ErrInvalidEncoding}
	}
}
