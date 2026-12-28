package positional

import (
	"fmt"

	"github.com/mniak/iso8583gen/wire/format"
)

// Text frames logical strings without adding character padding.
func Text(length format.Length, encoding format.Encoding) format.Custom {
	return scalar{length, encoding, true}
}

// Bytes frames logical []byte values.
func Bytes(length format.Length, encoding format.Encoding) format.Custom {
	return scalar{length, encoding, false}
}

type scalar struct {
	length   format.Length
	encoding format.Encoding
	text     bool
}

func (s scalar) Encode(v any) ([]byte, error) {
	if s.length == nil {
		return nil, format.ErrInvalidLength
	}
	if s.text {
		str, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%w: expected string, got %T", ErrInvalidValue, v)
		}
		return format.Frame(s.length, s.encoding, []byte(str))
	}
	b, ok := v.([]byte)
	if !ok {
		return nil, fmt.Errorf("%w: expected []byte, got %T", ErrInvalidValue, v)
	}
	return format.Frame(s.length, s.encoding, b)
}

func (s scalar) Decode(data []byte) (any, int, error) {
	if s.length == nil {
		return nil, 0, format.ErrInvalidLength
	}
	payload, units, n, err := format.Unframe(s.length, s.encoding, data)
	if err != nil {
		return nil, 0, err
	}
	b, err := s.encoding.Decode(payload, units)
	if err != nil {
		return nil, 0, err
	}
	if s.text {
		return string(b), n, nil
	}
	return b, n, nil
}
