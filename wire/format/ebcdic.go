package format

// Codepage identifies an EBCDIC single-byte code page.
type Codepage string

const (
	// CP037 is IBM code page 037 (IBMUSCanada), the default.
	CP037 Codepage = "cp037"
	// CP1047 is IBM code page 1047 (Latin 1/Open Systems). It differs from
	// CP037 in six positions, which carry "^", "[", "]", "¬" and "¨".
	CP1047 Codepage = "cp1047"
)

// EBCDICEncoding translates between native ISO 8859-1 bytes and the bytes of an
// EBCDIC code page, one wire byte per character.
//
// Both supported code pages have ISO 8859-1 as their exact repertoire, so each
// translation table is a bijection of all 256 byte values and neither direction
// can fail or lose information.
//
// The zero value is usable and behaves as CP037.
type EBCDICEncoding struct {
	page     Codepage
	toNative *[256]byte
	toWire   *[256]byte
}

// Ready-to-use EBCDIC encodings.
var (
	// EBCDICCP037 translates using IBM code page 037.
	EBCDICCP037 = EBCDICEncoding{page: CP037, toNative: &cp037ToNative, toWire: &nativeToCP037}
	// EBCDICCP1047 translates using IBM code page 1047.
	EBCDICCP1047 = EBCDICEncoding{page: CP1047, toNative: &cp1047ToNative, toWire: &nativeToCP1047}
	// EBCDIC is the default EBCDIC encoding, equal to EBCDICCP037.
	EBCDIC = EBCDICCP037
)

// EBCDICFor returns the EBCDIC encoding for page, which must be CP037 or
// CP1047. It reports an error wrapping ErrInvalidEncoding for any other value.
func EBCDICFor(page Codepage) (EBCDICEncoding, error) {
	switch page {
	case CP037:
		return EBCDICCP037, nil
	case CP1047:
		return EBCDICCP1047, nil
	default:
		return EBCDICEncoding{}, &EncodingError{
			Encoding: string(page),
			Allowed:  []string{string(CP037), string(CP1047)},
			Err:      ErrInvalidEncoding,
		}
	}
}

// Codepage reports the code page the encoding translates through.
func (e EBCDICEncoding) Codepage() Codepage {
	if e.page == "" {
		return CP037
	}
	return e.page
}

// Name implements Encoding.
func (EBCDICEncoding) Name() string { return "ebcdic" }

// LengthUnit implements Encoding: EBCDIC lengths count characters.
func (EBCDICEncoding) LengthUnit() LengthUnit { return UnitChar }

// EncodedLen implements Encoding: one wire byte per character.
func (EBCDICEncoding) EncodedLen(units int) int { return units }

// Encode implements Encoding. It cannot fail.
func (e EBCDICEncoding) Encode(value []byte) ([]byte, error) {
	table := e.toWire
	if table == nil {
		table = &nativeToCP037
	}
	return translate(table, value), nil
}

// Decode implements Encoding. It cannot fail other than on a short input.
func (e EBCDICEncoding) Decode(data []byte, units int) ([]byte, error) {
	if units < 0 {
		return nil, &LengthError{Op: "decode ebcdic", Length: units, Err: ErrInvalidLength}
	}
	if len(data) < units {
		return nil, truncated("decode ebcdic", units, len(data))
	}
	table := e.toNative
	if table == nil {
		table = &cp037ToNative
	}
	return translate(table, data[:units]), nil
}

func translate(table *[256]byte, in []byte) []byte {
	out := make([]byte, len(in))
	for i, b := range in {
		out[i] = table[b]
	}
	return out
}
