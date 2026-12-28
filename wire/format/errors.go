package format

import (
	"errors"
	"fmt"
)

// Sentinel errors reported by this package. Every error returned here wraps one
// of them, so callers can classify failures with errors.Is.
var (
	// ErrInvalidDigit reports a byte or nibble that is not a decimal digit
	// where one was required.
	ErrInvalidDigit = errors.New("format: invalid digit")

	// ErrInvalidCharacter reports a byte that the content class or the
	// encoding does not accept.
	ErrInvalidCharacter = errors.New("format: invalid character")

	// ErrInvalidEncoding reports an encoding that is unknown or not allowed
	// for the content class or the length prefix it was given to.
	ErrInvalidEncoding = errors.New("format: invalid encoding")

	// ErrInvalidClass reports an unknown content class.
	ErrInvalidClass = errors.New("format: invalid content class")

	// ErrInvalidLength reports a length that is malformed, such as a
	// negative declared length or a value whose length does not match a
	// fixed length.
	ErrInvalidLength = errors.New("format: invalid length")

	// ErrLengthOverflow reports a length that exceeds its declared maximum.
	ErrLengthOverflow = errors.New("format: length exceeds maximum")

	// ErrTruncated reports that the input ended before the declared number
	// of bytes was available.
	ErrTruncated = errors.New("format: truncated data")

	// ErrInvalidPad reports a pad character or pad nibble that is not
	// usable for the encoding it was configured on.
	ErrInvalidPad = errors.New("format: invalid pad")

	// ErrUnknownCustomFormat reports a custom format key that is not
	// registered.
	ErrUnknownCustomFormat = errors.New("format: unknown custom format")

	// ErrDuplicateCustomFormat reports a custom format key that is already
	// registered.
	ErrDuplicateCustomFormat = errors.New("format: duplicate custom format")
)

// LengthError describes a length that was rejected, carrying the offending
// value so callers can report or log it.
type LengthError struct {
	// Op names the operation that failed, such as "decode length".
	Op string
	// Length is the offending length, in the unit of the operation.
	Length int
	// Max is the maximum the operation allowed, or 0 when not applicable.
	Max int
	// Available is the number of bytes actually present, set only when Err
	// is ErrTruncated.
	Available int
	// Err is the wrapped sentinel error.
	Err error
}

// Error implements error.
func (e *LengthError) Error() string {
	switch {
	case errors.Is(e.Err, ErrTruncated):
		return fmt.Sprintf("format: %s: %v: need %d bytes, have %d",
			e.Op, e.Err, e.Length, e.Available)
	case e.Max > 0:
		return fmt.Sprintf("format: %s: %v: length %d, maximum %d",
			e.Op, e.Err, e.Length, e.Max)
	default:
		return fmt.Sprintf("format: %s: %v: length %d", e.Op, e.Err, e.Length)
	}
}

// Unwrap returns the wrapped sentinel error.
func (e *LengthError) Unwrap() error { return e.Err }

// ContentError describes a byte that a content class or an encoding rejected.
type ContentError struct {
	// Class is the content class that rejected the byte, if any.
	Class Class
	// Encoding is the schema name of the encoding that rejected the byte,
	// if any.
	Encoding string
	// Index is the 0-based position of the offending byte in the value.
	Index int
	// Byte is the offending byte or nibble.
	Byte byte
	// Err is the wrapped sentinel error.
	Err error
}

// Error implements error.
func (e *ContentError) Error() string {
	switch {
	case e.Class.Valid() && e.Encoding != "":
		return fmt.Sprintf("format: %s %s: %v: 0x%02X at offset %d",
			e.Encoding, e.Class, e.Err, e.Byte, e.Index)
	case e.Class.Valid():
		return fmt.Sprintf("format: %s: %v: 0x%02X at offset %d",
			e.Class, e.Err, e.Byte, e.Index)
	case e.Encoding != "":
		return fmt.Sprintf("format: %s: %v: 0x%02X at offset %d",
			e.Encoding, e.Err, e.Byte, e.Index)
	default:
		return fmt.Sprintf("%v: 0x%02X at offset %d", e.Err, e.Byte, e.Index)
	}
}

// Unwrap returns the wrapped sentinel error.
func (e *ContentError) Unwrap() error { return e.Err }

// EncodingError describes an encoding that is unknown, or that a content class
// or a length prefix does not accept.
type EncodingError struct {
	// Class is the content class that rejected the encoding, if any.
	Class Class
	// Encoding is the schema name of the offending encoding.
	Encoding string
	// Allowed lists the encodings that would have been accepted, if known.
	Allowed []string
	// Err is the wrapped sentinel error.
	Err error
}

// Error implements error.
func (e *EncodingError) Error() string {
	var b []byte
	b = append(b, "format: "...)
	if e.Class.Valid() {
		b = append(b, e.Class.String()...)
		b = append(b, ": "...)
	}
	b = fmt.Appendf(b, "%v: %q", e.Err, e.Encoding)
	if len(e.Allowed) > 0 {
		b = append(b, ", allowed: "...)
		for i, a := range e.Allowed {
			if i > 0 {
				b = append(b, ", "...)
			}
			b = append(b, a...)
		}
	}
	return string(b)
}

// Unwrap returns the wrapped sentinel error.
func (e *EncodingError) Unwrap() error { return e.Err }

// truncated builds the error reported when data ends before want bytes.
func truncated(op string, want, have int) error {
	return &LengthError{
		Op:        op,
		Length:    want,
		Available: have,
		Err:       ErrTruncated,
	}
}
