package format

// ASCIIEncoding is the 7-bit ASCII encoding: one wire byte per character.
//
// Bytes above 0x7F are rejected in both directions; use Binary to carry
// arbitrary bytes and EBCDIC to carry the extended range of a code page.
type ASCIIEncoding struct{}

// ASCII is the ready-to-use ASCII encoding.
var ASCII = ASCIIEncoding{}

// Name implements Encoding.
func (ASCIIEncoding) Name() string { return "ascii" }

// LengthUnit implements Encoding: ASCII lengths count characters.
func (ASCIIEncoding) LengthUnit() LengthUnit { return UnitChar }

// EncodedLen implements Encoding: one wire byte per character.
func (ASCIIEncoding) EncodedLen(units int) int { return units }

// Encode implements Encoding.
func (e ASCIIEncoding) Encode(value []byte) ([]byte, error) {
	if err := e.validate(value); err != nil {
		return nil, err
	}
	out := make([]byte, len(value))
	copy(out, value)
	return out, nil
}

// Decode implements Encoding.
func (e ASCIIEncoding) Decode(data []byte, units int) ([]byte, error) {
	if units < 0 {
		return nil, &LengthError{Op: "decode ascii", Length: units, Err: ErrInvalidLength}
	}
	if len(data) < units {
		return nil, truncated("decode ascii", units, len(data))
	}
	return e.Encode(data[:units])
}

func (e ASCIIEncoding) validate(value []byte) error {
	for i, b := range value {
		if b > 0x7F {
			return &ContentError{
				Encoding: e.Name(),
				Index:    i,
				Byte:     b,
				Err:      ErrInvalidCharacter,
			}
		}
	}
	return nil
}

// BinaryEncoding is the raw byte encoding: the logical value is the wire
// representation.
type BinaryEncoding struct{}

// Binary is the ready-to-use raw byte encoding.
var Binary = BinaryEncoding{}

// Name implements Encoding.
func (BinaryEncoding) Name() string { return "binary" }

// LengthUnit implements Encoding: binary lengths count bytes.
func (BinaryEncoding) LengthUnit() LengthUnit { return UnitByte }

// EncodedLen implements Encoding: one wire byte per byte.
func (BinaryEncoding) EncodedLen(units int) int { return units }

// Encode implements Encoding. It copies value so the result never aliases it.
func (BinaryEncoding) Encode(value []byte) ([]byte, error) {
	out := make([]byte, len(value))
	copy(out, value)
	return out, nil
}

// Decode implements Encoding.
func (e BinaryEncoding) Decode(data []byte, units int) ([]byte, error) {
	if units < 0 {
		return nil, &LengthError{Op: "decode binary", Length: units, Err: ErrInvalidLength}
	}
	if len(data) < units {
		return nil, truncated("decode binary", units, len(data))
	}
	return e.Encode(data[:units])
}

// HexEncoding writes each raw byte as two uppercase ASCII hexadecimal
// characters. Decoding accepts lowercase characters as well.
type HexEncoding struct{}

// Hex is the ready-to-use hexadecimal encoding.
var Hex = HexEncoding{}

const hexDigits = "0123456789ABCDEF"

// Name implements Encoding.
func (HexEncoding) Name() string { return "hex" }

// LengthUnit implements Encoding: hexadecimal lengths count raw bytes, not the
// characters they occupy on the wire.
func (HexEncoding) LengthUnit() LengthUnit { return UnitByte }

// EncodedLen implements Encoding: two wire bytes per raw byte.
func (HexEncoding) EncodedLen(units int) int { return 2 * units }

// Encode implements Encoding.
func (HexEncoding) Encode(value []byte) ([]byte, error) {
	out := make([]byte, 2*len(value))
	for i, b := range value {
		out[2*i] = hexDigits[b>>4]
		out[2*i+1] = hexDigits[b&0x0F]
	}
	return out, nil
}

// Decode implements Encoding. units is the number of raw bytes expected, so it
// reads 2*units hexadecimal characters.
func (e HexEncoding) Decode(data []byte, units int) ([]byte, error) {
	if units < 0 {
		return nil, &LengthError{Op: "decode hex", Length: units, Err: ErrInvalidLength}
	}
	want := e.EncodedLen(units)
	if len(data) < want {
		return nil, truncated("decode hex", want, len(data))
	}
	out := make([]byte, units)
	for i := range out {
		hi, err := hexValue(data[2*i], 2*i)
		if err != nil {
			return nil, err
		}
		lo, err := hexValue(data[2*i+1], 2*i+1)
		if err != nil {
			return nil, err
		}
		out[i] = hi<<4 | lo
	}
	return out, nil
}

func hexValue(b byte, index int) (byte, error) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', nil
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, nil
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, nil
	default:
		return 0, &ContentError{
			Encoding: "hex",
			Index:    index,
			Byte:     b,
			Err:      ErrInvalidDigit,
		}
	}
}
