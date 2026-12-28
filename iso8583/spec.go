package iso8583

import (
	"encoding"
	"errors"
	"fmt"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/tlv"
)

var (
	ErrInvalidMTI          = errors.New("iso8583: invalid MTI")
	ErrTruncated           = format.ErrTruncated
	ErrLengthOverflow      = format.ErrLengthOverflow
	ErrNoUnionMatch        = errors.New("iso8583: no matching union arm")
	ErrUnknownCustomFormat = format.ErrUnknownCustomFormat
	ErrInvalidBitmap       = errors.New("iso8583: invalid bitmap")
	ErrInvalidSpec         = errors.New("iso8583: invalid specification")
	ErrInvalidValue        = errors.New("iso8583: invalid field value")
	ErrTrailingData        = errors.New("iso8583: trailing data")
	ErrUnbounded           = errors.New("iso8583: field requires a length or container boundary")
)

// FieldError locates a failed field at its prefix in the message.
type FieldError struct {
	Number, Offset int
	Err            error
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("field %d at byte %d: %v", e.Number, e.Offset, e.Err)
}
func (e *FieldError) Unwrap() error { return e.Err }

// Spec and its fields may be shared concurrently once constructed.
type Spec struct {
	Name, MTI   string
	MTIEncoding format.Encoding
	Bitmap      bitmap.Encoding
	Fields      map[int]*FieldSpec
}

// Tertiary reports whether bit 65 is an indicator rather than a data field.
func (s *Spec) Tertiary() bool {
	for n := range s.Fields {
		if n > 128 {
			return true
		}
	}
	return false
}

type Kind string

const (
	Scalar Kind = "scalar"
	Struct Kind = "struct"
	TLV    Kind = "tlv"
	Union  Kind = "union"
	Custom Kind = "custom"
)

// FieldSpec uses Number for positional indices and Tag for TLV members.
// Length counts logical scalar units or frames a composite/custom in bytes.
// A nil Length on a TLV or scalar consumes the rest of its container.
type FieldSpec struct {
	Name       string
	Number     int
	Tag        tlv.Tag
	Kind       Kind
	Sensitive  bool
	Length     format.Length
	Class      format.Class
	Encoding   format.Encoding
	Padding    *format.Padding
	Members    []FieldSpec
	TLV        tlv.Codec
	By         *Expr
	Arms       []Arm
	CustomKey  string
	CustomArgs []any
}

// Arm matches any listed expression, or acts as the fallback when When is empty.
type Arm struct {
	When  []*Expr
	Field *FieldSpec
}

// UnionValue identifies the selected zero-based index in FieldSpec.Arms.
type UnionValue struct {
	Arm   int
	Value any
}
type TLVValue struct {
	Fields  map[string]any
	Unknown []tlv.Entry
}

type Message interface {
	Spec() *Spec
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler
}

// GenericMessage stores present fields only. Values are string, []byte (binary),
// map[string]any (struct), TLVValue, UnionValue, or a custom codec's value.
type GenericMessage struct {
	Definition *Spec
	MTI        string
	Fields     map[int]any
}

func NewGenericMessage(s *Spec) *GenericMessage {
	return &GenericMessage{Definition: s, Fields: make(map[int]any)}
}
func (m *GenericMessage) Spec() *Spec                    { return m.Definition }
func (m *GenericMessage) MarshalBinary() ([]byte, error) { return m.MarshalWithOptions() }
func (m *GenericMessage) UnmarshalBinary(b []byte) error { return m.UnmarshalWithOptions(b) }
