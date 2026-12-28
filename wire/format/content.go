package format

// Class is an ISO 8583 content class: the alphabet a field's logical value is
// drawn from. The constants carry a Class prefix because two of them,
// ClassBinary and ClassHex, share a name with an Encoding.
type Class int

const (
	// ClassNumeric is ISO 8583 class n: the digits '0' to '9'.
	ClassNumeric Class = iota + 1
	// ClassAlpha is ISO 8583 class a: ASCII letters and the space.
	ClassAlpha
	// ClassAlphanumeric covers ISO 8583 classes an and ans: printable ASCII
	// characters, 0x20 to 0x7E.
	ClassAlphanumeric
	// ClassBinary is ISO 8583 class b: arbitrary raw bytes.
	ClassBinary
	// ClassHex is a hexadecimal character string: '0' to '9', 'A' to 'F'
	// and 'a' to 'f'.
	ClassHex
	// ClassSignedNumeric is ISO 8583 class x+n: a leading sign character,
	// SignCredit or SignDebit, followed by digits. The declared length
	// counts the sign, so a fixed length of 13 is one sign and 12 digits.
	ClassSignedNumeric
	// ClassTrack is ISO 8583 class z: track 2 and track 3 data, made of
	// digits and the separators TrackFieldSeparator, TrackSeparatorD and
	// TrackStartSentinel.
	ClassTrack
)

// Sign characters of ClassSignedNumeric.
const (
	// SignCredit marks a credit amount.
	SignCredit byte = 'C'
	// SignDebit marks a debit amount.
	SignDebit byte = 'D'
)

// String returns the schema keyword of the class.
func (c Class) String() string {
	switch c {
	case ClassNumeric:
		return "numeric"
	case ClassAlpha:
		return "alpha"
	case ClassAlphanumeric:
		return "alphanumeric"
	case ClassBinary:
		return "binary"
	case ClassHex:
		return "hex"
	case ClassSignedNumeric:
		return "signed_numeric"
	case ClassTrack:
		return "track"
	default:
		return "unknown"
	}
}

// ISO returns the ISO 8583 class symbol: "n", "a", "an", "b", "h", "x+n" or
// "z".
func (c Class) ISO() string {
	switch c {
	case ClassNumeric:
		return "n"
	case ClassAlpha:
		return "a"
	case ClassAlphanumeric:
		return "an"
	case ClassBinary:
		return "b"
	case ClassHex:
		return "h"
	case ClassSignedNumeric:
		return "x+n"
	case ClassTrack:
		return "z"
	default:
		return ""
	}
}

// Valid reports whether c is one of the declared content classes.
func (c Class) Valid() bool {
	return c >= ClassNumeric && c <= ClassTrack
}

// Classes returns every content class in declaration order.
func Classes() []Class {
	return []Class{
		ClassNumeric, ClassAlpha, ClassAlphanumeric, ClassBinary,
		ClassHex, ClassSignedNumeric, ClassTrack,
	}
}

// ClassFor returns the content class named by the schema keyword name.
func ClassFor(name string) (Class, error) {
	for _, c := range Classes() {
		if c.String() == name {
			return c, nil
		}
	}
	return 0, &ContentError{Err: ErrInvalidClass}
}

// Validate reports whether every byte of value belongs to the class alphabet,
// returning a *ContentError that names the first offending byte and its offset.
// Signed numeric values require a sign and at least one digit.
func (c Class) Validate(value []byte) error {
	switch c {
	case ClassBinary:
		return nil
	case ClassSignedNumeric:
		return c.validateSigned(value)
	case ClassNumeric, ClassAlpha, ClassAlphanumeric, ClassHex, ClassTrack:
		for i, b := range value {
			if !c.Allows(b) {
				return c.contentError(i, b)
			}
		}
		return nil
	default:
		return &ContentError{Class: c, Err: ErrInvalidClass}
	}
}

func (c Class) validateSigned(value []byte) error {
	if len(value) < 2 {
		return &ContentError{Class: c, Index: len(value), Err: ErrInvalidLength}
	}
	if value[0] != SignCredit && value[0] != SignDebit {
		return c.contentError(0, value[0])
	}
	for i, b := range value[1:] {
		if b < '0' || b > '9' {
			return c.contentError(i+1, b)
		}
	}
	return nil
}

// Allows reports whether b is a member of the class alphabet, ignoring where it
// sits in a value. ClassSignedNumeric therefore accepts a sign character at any
// position; use Validate to enforce that the sign comes first.
func (c Class) Allows(b byte) bool {
	switch c {
	case ClassNumeric:
		return b >= '0' && b <= '9'
	case ClassAlpha:
		return b == ' ' || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
	case ClassAlphanumeric:
		return b >= 0x20 && b <= 0x7E
	case ClassBinary:
		return true
	case ClassHex:
		return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'F') || (b >= 'a' && b <= 'f')
	case ClassSignedNumeric:
		return (b >= '0' && b <= '9') || b == SignCredit || b == SignDebit
	case ClassTrack:
		return (b >= '0' && b <= '9') || isTrackSeparator(b)
	default:
		return false
	}
}

func (c Class) contentError(index int, b byte) error {
	err := ErrInvalidCharacter
	if c == ClassNumeric {
		err = ErrInvalidDigit
	}
	return &ContentError{Class: c, Index: index, Byte: b, Err: err}
}

// encodings lists the schema encoding names the class accepts (SPEC 7.13).
func (c Class) encodings() []string {
	switch c {
	case ClassNumeric:
		return []string{"ascii", "ebcdic", "bcd", "lbcd"}
	case ClassAlpha, ClassAlphanumeric, ClassHex:
		return []string{"ascii", "ebcdic"}
	case ClassBinary:
		return []string{"binary", "hex"}
	case ClassSignedNumeric:
		return []string{"ascii", "ebcdic"}
	case ClassTrack:
		return []string{"ascii", "ebcdic", "bcd", "lbcd"}
	default:
		return nil
	}
}

// ValidateEncoding reports whether enc may carry the class on the wire,
// returning an *EncodingError wrapping ErrInvalidEncoding when it may not.
// ClassSignedNumeric accepts only ascii and ebcdic; ClassTrack also accepts
// bcd; ClassBinary accepts only binary and hex.
func (c Class) ValidateEncoding(enc Encoding) error {
	if enc == nil {
		return &EncodingError{Class: c, Allowed: c.encodings(), Err: ErrInvalidEncoding}
	}
	allowed := c.encodings()
	if allowed == nil {
		return &EncodingError{Class: c, Encoding: enc.Name(), Err: ErrInvalidClass}
	}
	name := enc.Name()
	for _, a := range allowed {
		if a == name {
			return nil
		}
	}
	return &EncodingError{
		Class:    c,
		Encoding: name,
		Allowed:  allowed,
		Err:      ErrInvalidEncoding,
	}
}

// Codec validates enc for the class and returns the encoding that carries the
// class on the wire. The result is enc itself except for ClassTrack under a
// packed-decimal encoding, where it is the TrackBCDEncoding with the same
// nibble alignment and pad nibble, because track separators are not digits.
func (c Class) Codec(enc Encoding) (Encoding, error) {
	if err := c.ValidateEncoding(enc); err != nil {
		return nil, err
	}
	if c != ClassTrack {
		return enc, nil
	}
	switch b := enc.(type) {
	case BCDEncoding:
		return TrackBCDEncoding{Align: b.Align, PadNibble: b.PadNibble}, nil
	case LBCDEncoding:
		return TrackBCDEncoding{Align: b.Align, PadNibble: b.PadNibble}, nil
	default:
		return enc, nil
	}
}

// DefaultEncoding returns the wire encoding the schema assumes when a scalar
// type omits one (SPEC 4.2.3).
func (c Class) DefaultEncoding() Encoding {
	switch c {
	case ClassBinary:
		return Binary
	case ClassNumeric, ClassAlpha, ClassAlphanumeric, ClassHex,
		ClassSignedNumeric, ClassTrack:
		return ASCII
	default:
		return nil
	}
}

// DefaultPadding returns the padding the schema assumes when a fixed-length
// scalar type omits a pad attribute (SPEC 4.2.4): pad left "0" for numeric and
// signed numeric, pad right " " for alpha and alphanumeric, none otherwise.
func (c Class) DefaultPadding() Padding {
	switch c {
	case ClassNumeric, ClassSignedNumeric:
		return Padding{Side: SideLeft, Char: '0'}
	case ClassAlpha, ClassAlphanumeric:
		return Padding{Side: SideRight, Char: ' '}
	default:
		return Padding{}
	}
}

// Pad grows value to units units using p, honouring the class rules. For
// ClassSignedNumeric with left padding the sign character stays in front and
// only the digits are padded, so padding "C123" to 6 yields "C00123".
//
// It reports an error wrapping ErrLengthOverflow when value is already longer
// than units, and one wrapping ErrInvalidLength when p pads nothing yet value
// is shorter than units.
func (c Class) Pad(value []byte, units int, p Padding) ([]byte, error) {
	if c == ClassSignedNumeric && p.Side == SideLeft && len(value) > 0 {
		if units < 1 {
			return nil, &LengthError{
				Op:     "pad signed_numeric",
				Length: len(value),
				Max:    units,
				Err:    ErrLengthOverflow,
			}
		}
		digits, err := PadLeft(value[1:], units-1, p.Char)
		if err != nil {
			return nil, err
		}
		out := make([]byte, 0, units)
		out = append(out, value[0])
		return append(out, digits...), nil
	}
	return p.Apply(value, units)
}

// Unpad removes the padding p added, honouring the class rules. For
// ClassSignedNumeric with left padding the sign character is kept and only the
// digits are stripped, so unpadding "C00123" yields "C123".
//
// It returns a sub-slice of value for every class but ClassSignedNumeric,
// where the sign and the surviving digits are not contiguous and a new slice is
// allocated.
func (c Class) Unpad(value []byte, p Padding) []byte {
	if c == ClassSignedNumeric && p.Side == SideLeft && len(value) > 0 {
		digits := UnpadLeft(value[1:], p.Char)
		if len(digits) == len(value)-1 {
			return value
		}
		out := make([]byte, 0, 1+len(digits))
		out = append(out, value[0])
		return append(out, digits...)
	}
	return p.Strip(value)
}
