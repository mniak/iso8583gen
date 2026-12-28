package format

// Alignment selects where the pad nibble goes when a packed-decimal value has
// an odd number of digits. It is what the schema's pad attribute means on a bcd
// encoding (SPEC 4.2.1).
type Alignment int

const (
	// AlignLeft is the schema's "pad left": the pad nibble occupies the
	// high nibble of the first byte, so "123" packs as 0x01 0x23. On decode
	// the leading nibble is dropped when the digit count is odd. It is the
	// default.
	AlignLeft Alignment = iota
	// AlignRight is the schema's "pad right": the pad nibble occupies the
	// low nibble of the last byte, so "123" packs as 0x12 0x30. On decode
	// the trailing nibble is dropped when the digit count is odd.
	AlignRight
)

// String returns the schema name of the alignment.
func (a Alignment) String() string {
	switch a {
	case AlignLeft:
		return "left"
	case AlignRight:
		return "right"
	default:
		return "unknown"
	}
}

// BCDEncoding is packed binary-coded decimal: two decimal digits per wire byte.
//
// A declared length counts digits, so a value of n digits occupies
// (n+1)/2 bytes and an odd n needs one pad nibble, placed according to Align.
//
// Decoding drops the pad nibble without checking its value, because dialects
// differ on what they put there. Encoding always writes PadNibble, so a decode
// followed by an encode normalises the pad nibble and any further round trip is
// byte-exact.
//
// The zero value is usable: left alignment with a 0x0 pad nibble.
type BCDEncoding struct {
	// Align selects which side the pad nibble of an odd-digit value is on.
	Align Alignment
	// PadNibble is the nibble value written as padding. It must be 0x0 to
	// 0xF and defaults to 0x0.
	PadNibble byte
}

// BCD is the ready-to-use packed-decimal encoding with the schema defaults:
// left alignment and a 0x0 pad nibble.
var BCD = BCDEncoding{}

// NewBCD returns a packed-decimal encoding with the given nibble alignment and
// pad nibble. It reports an error wrapping ErrInvalidPad when padNibble is
// above 0xF, and one wrapping ErrInvalidEncoding for an unknown alignment.
func NewBCD(align Alignment, padNibble byte) (BCDEncoding, error) {
	if align != AlignLeft && align != AlignRight {
		return BCDEncoding{}, &EncodingError{
			Encoding: "bcd",
			Allowed:  []string{"pad left", "pad right"},
			Err:      ErrInvalidEncoding,
		}
	}
	if padNibble > 0x0F {
		return BCDEncoding{}, &ContentError{
			Encoding: "bcd",
			Byte:     padNibble,
			Err:      ErrInvalidPad,
		}
	}
	return BCDEncoding{Align: align, PadNibble: padNibble}, nil
}

// Name implements Encoding.
func (BCDEncoding) Name() string { return "bcd" }

// LengthUnit implements Encoding: packed-decimal lengths count digits.
func (BCDEncoding) LengthUnit() LengthUnit { return UnitDigit }

// EncodedLen implements Encoding: ceil(digits/2) wire bytes.
func (BCDEncoding) EncodedLen(units int) int {
	if units < 0 {
		return units
	}
	return (units + 1) / 2
}

// Encode implements Encoding. value holds one ASCII digit per decimal digit.
func (e BCDEncoding) Encode(value []byte) ([]byte, error) {
	nibbles, err := digitsToNibbles(value, 0)
	if err != nil {
		return nil, err
	}
	return e.packAligned(nibbles)
}

// Decode implements Encoding. units is the expected digit count.
func (e BCDEncoding) Decode(data []byte, units int) ([]byte, error) {
	nibbles, err := e.unpackAligned("decode bcd", data, units)
	if err != nil {
		return nil, err
	}
	return nibblesToDigits(nibbles, 0)
}

// packAligned pads nibbles to an even count and packs them.
func (e BCDEncoding) packAligned(nibbles []byte) ([]byte, error) {
	if e.PadNibble > 0x0F {
		return nil, &ContentError{Encoding: "bcd", Byte: e.PadNibble, Err: ErrInvalidPad}
	}
	return PackBCD(AlignNibbles(nibbles, e.Align, e.PadNibble))
}

// unpackAligned reads EncodedLen(units) bytes and returns exactly units
// nibbles, dropping the pad nibble of an odd count.
func (e BCDEncoding) unpackAligned(op string, data []byte, units int) ([]byte, error) {
	if units < 0 {
		return nil, &LengthError{Op: op, Length: units, Err: ErrInvalidLength}
	}
	want := e.EncodedLen(units)
	if len(data) < want {
		return nil, truncated(op, want, len(data))
	}
	return TrimNibbles(UnpackBCD(data[:want]), units, e.Align)
}

// LBCDEncoding is packed binary-coded decimal whose declared length is a digit
// count rather than a byte count, so a variable-length prefix states digits and
// the payload occupies ceil(digits/2) bytes (SPEC 4.2.1).
//
// It is byte-for-byte identical to BCDEncoding, which this specification also
// defines as digit-counted; LBCDEncoding exists so a schema that writes lbcd
// keeps that intent visible at the call site.
type LBCDEncoding struct {
	BCDEncoding
}

// LBCD is the ready-to-use digit-counted packed-decimal encoding with the
// schema defaults: left alignment and a 0x0 pad nibble.
var LBCD = LBCDEncoding{}

// NewLBCD returns a digit-counted packed-decimal encoding with the given nibble
// alignment and pad nibble. It validates its arguments like NewBCD.
func NewLBCD(align Alignment, padNibble byte) (LBCDEncoding, error) {
	b, err := NewBCD(align, padNibble)
	if err != nil {
		return LBCDEncoding{}, err
	}
	return LBCDEncoding{BCDEncoding: b}, nil
}

// Name implements Encoding.
func (LBCDEncoding) Name() string { return "lbcd" }

// PackBCD packs nibbles, two per byte and high nibble first. The length of
// nibbles must be even and every element must be 0x0 to 0xF; otherwise PackBCD
// reports an error wrapping ErrInvalidLength or ErrInvalidDigit.
func PackBCD(nibbles []byte) ([]byte, error) {
	if len(nibbles)%2 != 0 {
		return nil, &LengthError{
			Op:     "pack bcd",
			Length: len(nibbles),
			Err:    ErrInvalidLength,
		}
	}
	out := make([]byte, len(nibbles)/2)
	for i := range out {
		hi, lo := nibbles[2*i], nibbles[2*i+1]
		if hi > 0x0F {
			return nil, &ContentError{Encoding: "bcd", Index: 2 * i, Byte: hi, Err: ErrInvalidDigit}
		}
		if lo > 0x0F {
			return nil, &ContentError{Encoding: "bcd", Index: 2*i + 1, Byte: lo, Err: ErrInvalidDigit}
		}
		out[i] = hi<<4 | lo
	}
	return out, nil
}

// UnpackBCD expands every byte of data into its high and low nibble, returning
// two nibbles per byte.
func UnpackBCD(data []byte) []byte {
	out := make([]byte, 2*len(data))
	for i, b := range data {
		out[2*i] = b >> 4
		out[2*i+1] = b & 0x0F
	}
	return out
}

// AlignNibbles returns nibbles padded to an even count with pad, placed before
// the first nibble for AlignLeft and after the last for AlignRight. It returns
// nibbles unchanged when the count is already even.
func AlignNibbles(nibbles []byte, align Alignment, pad byte) []byte {
	if len(nibbles)%2 == 0 {
		return nibbles
	}
	out := make([]byte, 0, len(nibbles)+1)
	if align == AlignRight {
		out = append(out, nibbles...)
		return append(out, pad&0x0F)
	}
	out = append(out, pad&0x0F)
	return append(out, nibbles...)
}

// TrimNibbles returns exactly count nibbles taken from nibbles, dropping the
// pad nibble from the front for AlignLeft and from the back for AlignRight when
// count is odd. The value of the dropped nibble is not checked. It reports an
// error wrapping ErrInvalidLength when nibbles cannot hold count nibbles under
// that rule.
func TrimNibbles(nibbles []byte, count int, align Alignment) ([]byte, error) {
	if count < 0 || len(nibbles) < count || len(nibbles)-count > 1 {
		return nil, &LengthError{
			Op:     "trim nibbles",
			Length: count,
			Max:    len(nibbles),
			Err:    ErrInvalidLength,
		}
	}
	if len(nibbles) == count {
		return nibbles, nil
	}
	if align == AlignRight {
		return nibbles[:count], nil
	}
	return nibbles[1:], nil
}

// digitsToNibbles converts ASCII digits into nibble values.
func digitsToNibbles(value []byte, offset int) ([]byte, error) {
	out := make([]byte, len(value))
	for i, b := range value {
		if b < '0' || b > '9' {
			return nil, &ContentError{
				Encoding: "bcd",
				Index:    offset + i,
				Byte:     b,
				Err:      ErrInvalidDigit,
			}
		}
		out[i] = b - '0'
	}
	return out, nil
}

// nibblesToDigits converts nibble values into ASCII digits.
func nibblesToDigits(nibbles []byte, offset int) ([]byte, error) {
	out := make([]byte, len(nibbles))
	for i, n := range nibbles {
		if n > 9 {
			return nil, &ContentError{
				Encoding: "bcd",
				Index:    offset + i,
				Byte:     n,
				Err:      ErrInvalidDigit,
			}
		}
		out[i] = '0' + n
	}
	return out, nil
}
