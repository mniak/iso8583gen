package format

import "slices"

// Prefix widths, in decimal digits, of the schema's variable length kinds.
const (
	// LVAR is a 1-digit length prefix, maximum 9.
	LVAR = 1
	// LLVAR is a 2-digit length prefix, maximum 99.
	LLVAR = 2
	// LLLVAR is a 3-digit length prefix, maximum 999.
	LLLVAR = 3
	// LLLLVAR is a 4-digit length prefix, maximum 9999.
	LLLLVAR = 4
)

// MaxPrefixDigits is the widest length prefix the schema allows.
const MaxPrefixDigits = LLLLVAR

// Length frames a payload: it states how many logical units follow, either
// implicitly for a fixed length or as a prefix on the wire.
//
// Implementations are stateless and safe for concurrent use.
type Length interface {
	// Name reports the schema keyword of the length kind.
	Name() string

	// MaxUnits reports the largest unit count the length can state.
	MaxUnits() int

	// Encode returns the wire bytes of the length prefix for units logical
	// units, which is empty for a fixed length.
	Encode(units int) ([]byte, error)

	// Decode reads the length prefix from the front of data and returns the
	// unit count it states together with the number of bytes it occupied.
	// It never allocates a buffer sized from the prefix.
	Decode(data []byte) (units int, consumed int, err error)
}

// FixedLength states a constant number of logical units and writes nothing on
// the wire.
type FixedLength struct {
	// Units is the declared length, which must be at least 1.
	Units int
}

// Fixed returns the fixed length of n logical units. n must be at least 1;
// Encode and Decode report an error wrapping ErrInvalidLength otherwise, so the
// constructor itself never panics.
func Fixed(n int) FixedLength { return FixedLength{Units: n} }

// Name implements Length.
func (FixedLength) Name() string { return "fixed" }

// MaxUnits implements Length.
func (f FixedLength) MaxUnits() int { return f.Units }

// Encode implements Length. It returns no bytes, and reports an error wrapping
// ErrInvalidLength when units differs from the declared length.
func (f FixedLength) Encode(units int) ([]byte, error) {
	if err := f.check(); err != nil {
		return nil, err
	}
	if units != f.Units {
		return nil, &LengthError{
			Op:     "encode fixed length",
			Length: units,
			Max:    f.Units,
			Err:    ErrInvalidLength,
		}
	}
	return nil, nil
}

// Decode implements Length. It consumes no bytes and always reports the
// declared length.
func (f FixedLength) Decode([]byte) (int, int, error) {
	if err := f.check(); err != nil {
		return 0, 0, err
	}
	return f.Units, 0, nil
}

func (f FixedLength) check() error {
	if f.Units < 1 {
		return &LengthError{
			Op:     "fixed length",
			Length: f.Units,
			Err:    ErrInvalidLength,
		}
	}
	return nil
}

// VarLength states a unit count in a decimal length prefix of 1 to 4 digits,
// covering the schema's lvar, llvar, lllvar and llllvar kinds.
//
// The prefix occupies, per SPEC 6.3: one wire byte per digit under ascii and
// ebcdic; one byte for widths 1 and 2 and two bytes for widths 3 and 4 under
// bcd; and one byte for widths 1 and 2 and two big-endian bytes for widths 3
// and 4 under binary. Under bcd the digits are right-aligned in those bytes and
// padded with 0x0 nibbles.
type VarLength struct {
	// Digits is the prefix width, LVAR to LLLLVAR.
	Digits int
	// Max is the largest unit count the prefix may state.
	Max int
	// Encoding encodes the prefix itself, independently of the payload
	// encoding. It is one of ASCII, EBCDIC, BCD, LBCD or Binary.
	Encoding Encoding
}

// Length prefix encodings accepted by VarLen.
var varLenEncodings = []string{"ascii", "ebcdic", "bcd", "lbcd", "binary"}

// VarLen returns a variable length with a prefix of digits digits, a maximum of
// max logical units and the given prefix encoding.
//
// digits must be LVAR, LLVAR, LLLVAR or LLLLVAR, and max must be between 1 and
// the largest value that many digits can hold (SPEC 7.7). lengthEncoding must
// be one of ascii, ebcdic, bcd, lbcd or binary.
func VarLen(digits, max int, lengthEncoding Encoding) (VarLength, error) {
	if digits < LVAR || digits > LLLLVAR {
		return VarLength{}, &LengthError{
			Op:     "var length prefix",
			Length: digits,
			Max:    MaxPrefixDigits,
			Err:    ErrInvalidLength,
		}
	}
	limit := pow10(digits) - 1
	if max < 1 || max > limit {
		return VarLength{}, &LengthError{
			Op:     "var length maximum",
			Length: max,
			Max:    limit,
			Err:    ErrInvalidLength,
		}
	}
	if lengthEncoding == nil {
		return VarLength{}, &EncodingError{Allowed: varLenEncodings, Err: ErrInvalidEncoding}
	}
	name := lengthEncoding.Name()
	if !slices.Contains(varLenEncodings, name) {
		return VarLength{}, &EncodingError{
			Encoding: name,
			Allowed:  varLenEncodings,
			Err:      ErrInvalidEncoding,
		}
	}
	return VarLength{Digits: digits, Max: max, Encoding: lengthEncoding}, nil
}

// Name implements Length, returning "lvar", "llvar", "lllvar" or "llllvar".
func (v VarLength) Name() string {
	switch v.Digits {
	case LVAR:
		return "lvar"
	case LLVAR:
		return "llvar"
	case LLLVAR:
		return "lllvar"
	case LLLLVAR:
		return "llllvar"
	default:
		return "var"
	}
}

// MaxUnits implements Length.
func (v VarLength) MaxUnits() int { return v.Max }

// PrefixLen reports how many wire bytes the length prefix occupies. It returns
// 0 for an invalid configuration.
func (v VarLength) PrefixLen() int {
	if v.Digits < LVAR || v.Digits > LLLLVAR || v.Encoding == nil {
		return 0
	}
	switch v.Encoding.Name() {
	case "ascii", "ebcdic":
		return v.Digits
	case "bcd", "lbcd", "binary":
		if v.Digits <= LLVAR {
			return 1
		}
		return 2
	default:
		return 0
	}
}

// Encode implements Length.
//
// It reports an error wrapping ErrLengthOverflow, carrying the offending
// length, when units exceeds Max.
func (v VarLength) Encode(units int) ([]byte, error) {
	if err := v.check(); err != nil {
		return nil, err
	}
	if units < 0 {
		return nil, &LengthError{
			Op:     "encode " + v.Name(),
			Length: units,
			Err:    ErrInvalidLength,
		}
	}
	if units > v.Max {
		return nil, &LengthError{
			Op:     "encode " + v.Name(),
			Length: units,
			Max:    v.Max,
			Err:    ErrLengthOverflow,
		}
	}
	switch v.Encoding.Name() {
	case "ascii", "ebcdic":
		return v.Encoding.Encode(decimalDigits(units, v.Digits))
	case "bcd", "lbcd":
		nibbles := make([]byte, 2*v.PrefixLen())
		for i := len(nibbles) - 1; i >= 0; i-- {
			nibbles[i] = byte(units % 10)
			units /= 10
		}
		return PackBCD(nibbles)
	default:
		if v.PrefixLen() == 1 {
			return []byte{byte(units)}, nil
		}
		return []byte{byte(units >> 8), byte(units)}, nil
	}
}

// Decode implements Length.
//
// It reports an error wrapping ErrTruncated when data is shorter than the
// prefix, one wrapping ErrInvalidDigit when the prefix is not a decimal number
// in its encoding, and one wrapping ErrLengthOverflow, carrying the offending
// length, when the prefix exceeds Max.
func (v VarLength) Decode(data []byte) (int, int, error) {
	if err := v.check(); err != nil {
		return 0, 0, err
	}
	n := v.PrefixLen()
	op := "decode " + v.Name()
	if len(data) < n {
		return 0, 0, truncated(op, n, len(data))
	}
	units, err := v.parse(data[:n])
	if err != nil {
		return 0, 0, err
	}
	if units > v.Max {
		return 0, 0, &LengthError{
			Op:     op,
			Length: units,
			Max:    v.Max,
			Err:    ErrLengthOverflow,
		}
	}
	return units, n, nil
}

func (v VarLength) parse(prefix []byte) (int, error) {
	switch v.Encoding.Name() {
	case "ascii", "ebcdic":
		chars, err := v.Encoding.Decode(prefix, v.Digits)
		if err != nil {
			return 0, err
		}
		if err := ClassNumeric.Validate(chars); err != nil {
			return 0, err
		}
		return atoi(chars), nil
	case "bcd", "lbcd":
		nibbles := UnpackBCD(prefix)
		digits, err := nibblesToDigits(nibbles, 0)
		if err != nil {
			return 0, err
		}
		return atoi(digits), nil
	default:
		if len(prefix) == 1 {
			return int(prefix[0]), nil
		}
		return int(prefix[0])<<8 | int(prefix[1]), nil
	}
}

func (v VarLength) check() error {
	if v.Digits < LVAR || v.Digits > LLLLVAR {
		return &LengthError{
			Op:     "var length prefix",
			Length: v.Digits,
			Max:    MaxPrefixDigits,
			Err:    ErrInvalidLength,
		}
	}
	if v.Max < 1 || v.Max > pow10(v.Digits)-1 {
		return &LengthError{
			Op:     "var length maximum",
			Length: v.Max,
			Max:    pow10(v.Digits) - 1,
			Err:    ErrInvalidLength,
		}
	}
	if v.Encoding == nil || !slices.Contains(varLenEncodings, v.Encoding.Name()) {
		name := ""
		if v.Encoding != nil {
			name = v.Encoding.Name()
		}
		return &EncodingError{
			Encoding: name,
			Allowed:  varLenEncodings,
			Err:      ErrInvalidEncoding,
		}
	}
	return nil
}

// Frame encodes value with enc and prefixes it with the length l states. The
// unit count is len(value), which every encoding in this package defines as one
// logical element per unit.
func Frame(l Length, enc Encoding, value []byte) ([]byte, error) {
	if enc == nil {
		return nil, &EncodingError{Err: ErrInvalidEncoding}
	}
	prefix, err := l.Encode(len(value))
	if err != nil {
		return nil, err
	}
	payload, err := enc.Encode(value)
	if err != nil {
		return nil, err
	}
	if len(prefix) == 0 {
		return payload, nil
	}
	out := make([]byte, 0, len(prefix)+len(payload))
	out = append(out, prefix...)
	return append(out, payload...), nil
}

// Unframe reads the length l states from the front of data and returns the
// payload it frames as a sub-slice of data, the unit count, and the total
// number of bytes consumed by prefix and payload together.
//
// It validates the stated length against both the declared maximum and the
// bytes actually available before slicing, so a hostile prefix never sizes an
// allocation.
func Unframe(l Length, enc Encoding, data []byte) (payload []byte, units int, consumed int, err error) {
	if enc == nil {
		return nil, 0, 0, &EncodingError{Err: ErrInvalidEncoding}
	}
	units, n, err := l.Decode(data)
	if err != nil {
		return nil, 0, 0, err
	}
	size := enc.EncodedLen(units)
	if size < 0 {
		return nil, 0, 0, &LengthError{
			Op:     "unframe",
			Length: units,
			Err:    ErrInvalidLength,
		}
	}
	if len(data)-n < size {
		return nil, 0, 0, truncated("unframe", size, len(data)-n)
	}
	return data[n : n+size : n+size], units, n + size, nil
}

func pow10(n int) int {
	p := 1
	for range n {
		p *= 10
	}
	return p
}

// decimalDigits renders v as exactly width ASCII digits, left-padded with '0'.
func decimalDigits(v, width int) []byte {
	out := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		out[i] = byte('0' + v%10)
		v /= 10
	}
	return out
}

// atoi converts ASCII digits, already validated, into an int.
func atoi(digits []byte) int {
	n := 0
	for _, d := range digits {
		n = n*10 + int(d-'0')
	}
	return n
}
