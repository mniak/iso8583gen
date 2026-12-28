package ondari

import (
	"bytes"
	"fmt"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/ondari/mux"
)

// FieldTagger correlates frames by a fixed-width numeric field. The spec
// describes the shared wire layout of requests and responses, regardless of MTI.
type FieldTagger struct {
	Spec  *iso8583.Spec
	Field int
}

var _ mux.Tagger = FieldTagger{}

func (t FieldTagger) locate(frame []byte) (*iso8583.Scanner, error) {
	s := iso8583.NewScanner(t.Spec, frame, iso8583.WithIgnoreMTI())
	if err := s.Err(); err != nil {
		return nil, err
	}
	f := t.Spec.Fields[t.Field]
	if f == nil || (f.Kind != "" && f.Kind != iso8583.Scalar) || f.Class != format.ClassNumeric || f.Length == nil || f.Length.Name() != "fixed" || f.Length.MaxUnits() < 1 {
		return nil, fmt.Errorf("%w: field %d must be fixed-width numeric", iso8583.ErrInvalidSpec, t.Field)
	}
	for n := s.NextField(); n != 0 && n <= t.Field; n = s.NextField() {
		if !s.Scan() {
			return nil, s.Err()
		}
		if n == t.Field {
			break
		}
	}
	return s, nil
}

// Wrap returns a new frame with the exact-width tag inserted or replaced.
func (t FieldTagger) Wrap(tag string, payload []byte) ([]byte, error) {
	s, err := t.locate(payload)
	if err != nil {
		return nil, err
	}
	f := t.Spec.Fields[t.Field]
	if len(tag) != f.Length.MaxUnits() || f.Class.Validate([]byte(tag)) != nil {
		return nil, fmt.Errorf("%w: field %d requires %d digits", iso8583.ErrInvalidValue, t.Field, f.Length.MaxUnits())
	}
	enc := f.Encoding
	if enc == nil {
		enc = f.Class.DefaultEncoding()
	}
	enc, err = f.Class.Codec(enc)
	if err != nil {
		return nil, err
	}
	value, err := enc.Encode([]byte(tag))
	if err != nil {
		return nil, err
	}
	if s.Field() == t.Field {
		out := bytes.Clone(payload)
		copy(out[s.Offset():s.EndOffset()], value)
		return out, nil
	}
	bits := s.Bitmap()
	if err := bits.Set(t.Field); err != nil {
		return nil, err
	}
	indicators := []int{1}
	if t.Spec.Tertiary() {
		indicators = append(indicators, 65)
	}
	if err := bits.SetContinuationBits(indicators...); err != nil {
		return nil, err
	}
	header, err := bits.Encode(t.Spec.Bitmap)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(payload)+len(value)+len(header)-(s.HeaderLen()-s.BitmapOffset()))
	out = append(out, payload[:s.BitmapOffset()]...)
	out = append(out, header...)
	out = append(out, payload[s.HeaderLen():s.EndOffset()]...)
	out = append(out, value...)
	return append(out, payload[s.EndOffset():]...), nil
}

// Unwrap returns the tag and the original frame, including the tag field.
func (t FieldTagger) Unwrap(frame []byte) (string, []byte, error) {
	s, err := t.locate(frame)
	if err != nil {
		return "", nil, err
	}
	if s.Field() != t.Field {
		return "", nil, fmt.Errorf("ondari: missing tag field %d", t.Field)
	}
	v, err := s.Value()
	if err != nil {
		return "", nil, err
	}
	return v.(string), frame, nil
}
