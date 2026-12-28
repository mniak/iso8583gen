package iso8583

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/positional"
	"github.com/mniak/iso8583gen/wire/tlv"
)

func (f *FieldSpec) scalar() bool { return f.Kind == Scalar || f.Kind == "" }

func (f *FieldSpec) codec() (format.Encoding, error) {
	enc := f.Encoding
	if enc == nil {
		enc = f.Class.DefaultEncoding()
	}
	return f.Class.Codec(enc)
}

func (f *FieldSpec) logical(v any) ([]byte, error) {
	var b []byte
	switch x := v.(type) {
	case string:
		b = []byte(x)
	case []byte:
		b = x
	default:
		return nil, ErrInvalidValue
	}
	if f.Length != nil && f.Length.Name() == "fixed" {
		p := f.Class.DefaultPadding()
		if f.Padding != nil {
			p = *f.Padding
		}
		var err error
		b, err = f.Class.Pad(b, f.Length.MaxUnits(), p)
		if err != nil {
			return nil, err
		}
	}
	return b, f.Class.Validate(b)
}

func (f *FieldSpec) value(b []byte) any {
	if f.Class == format.ClassBinary {
		return b
	}
	return string(b)
}

func (c *config) encode(f *FieldSpec, v any, get lookup, last bool) ([]byte, error) {
	if f.scalar() {
		if f.Length == nil && !last {
			return nil, ErrUnbounded
		}
		enc, err := f.codec()
		if err != nil {
			return nil, err
		}
		b, err := f.logical(v)
		if err != nil {
			return nil, err
		}
		if f.Length == nil {
			return enc.Encode(b)
		}
		return format.Frame(f.Length, enc, b)
	}
	b, err := c.encodeBody(f, v, get, last || f.Length != nil)
	if err != nil || f.Length == nil {
		return b, err
	}
	return format.Frame(f.Length, format.Binary, b)
}

func (c *config) encodeBody(f *FieldSpec, v any, get lookup, last bool) ([]byte, error) {
	switch f.Kind {
	case Custom:
		codec, err := c.registry.Lookup(f.CustomKey)
		if err != nil {
			return nil, err
		}
		return codec.Encode(v)
	case Union:
		i, err := f.selectArm(get)
		if err != nil {
			return nil, err
		}
		u, ok := v.(UnionValue)
		if !ok || u.Arm != i {
			return nil, ErrInvalidValue
		}
		return c.encode(f.Arms[i].Field, u.Value, get, last)
	case Struct:
		codec, err := c.positional(f, get, last)
		if err != nil {
			return nil, err
		}
		return codec.Encode(v)
	case TLV:
		if !last {
			return nil, ErrUnbounded
		}
		t, ok := v.(TLVValue)
		if !ok {
			return nil, ErrInvalidValue
		}
		var entries tlv.TLV
		found := 0
		for i := range f.Members {
			m := &f.Members[i]
			x, ok := t.Fields[m.Name]
			if !ok {
				continue
			}
			found++
			b, err := c.encode(m, x, get, true)
			if err != nil {
				return nil, fmt.Errorf("tag %X: %w", m.Tag, err)
			}
			entries = append(entries, tlv.Entry{Tag: m.Tag, Value: b})
		}
		if found != len(t.Fields) {
			return nil, ErrInvalidValue
		}
		for _, entry := range t.Unknown {
			if f.member(entry.Tag) != nil {
				return nil, ErrInvalidValue
			}
		}
		return f.TLV.Encode(append(entries, t.Unknown...))
	}
	return nil, ErrInvalidSpec
}

func (f *FieldSpec) member(tag tlv.Tag) *FieldSpec {
	for i := range f.Members {
		if f.Members[i].Tag == tag {
			return &f.Members[i]
		}
	}
	return nil
}

func (f *FieldSpec) split(data []byte, last bool) ([]byte, int, int, error) {
	var enc format.Encoding = format.Binary
	if f.scalar() {
		var err error
		enc, err = f.codec()
		if err != nil {
			return nil, 0, 0, err
		}
	}
	if f.Length != nil {
		return format.Unframe(f.Length, enc, data)
	}
	if !last && (f.Kind == TLV || f.scalar()) {
		return nil, 0, 0, ErrUnbounded
	}
	units := len(data)
	if f.scalar() {
		switch enc.LengthUnit() {
		case format.UnitDigit:
			units *= 2
		case format.UnitByte:
			if enc.EncodedLen(1) == 2 {
				if units%2 != 0 {
					return nil, 0, 0, ErrTruncated
				}
				units /= 2
			}
		}
	}
	return data, units, len(data), nil
}

func (c *config) decode(f *FieldSpec, data []byte, get lookup, last bool) (any, int, error) {
	payload, units, n, err := f.split(data, last)
	if err != nil {
		return nil, 0, err
	}
	if f.scalar() {
		enc, err := f.codec()
		if err != nil {
			return nil, 0, err
		}
		b, err := enc.Decode(payload, units)
		if err != nil {
			return nil, 0, err
		}
		if err = f.Class.Validate(b); err != nil {
			return nil, 0, err
		}
		return f.value(b), n, nil
	}
	v, used, err := c.decodeBody(f, payload, get, last || f.Length != nil)
	if err != nil {
		return nil, 0, err
	}
	if used < 0 || used > len(payload) {
		return nil, 0, ErrTruncated
	}
	if f.Length != nil {
		if used != len(payload) {
			return nil, 0, ErrTrailingData
		}
		return v, n, nil
	}
	return v, used, nil
}

func (c *config) decodeBody(f *FieldSpec, b []byte, get lookup, last bool) (any, int, error) {
	switch f.Kind {
	case Custom:
		codec, err := c.registry.Lookup(f.CustomKey)
		if err != nil {
			return nil, 0, err
		}
		return codec.Decode(b)
	case Union:
		i, err := f.selectArm(get)
		if err != nil {
			return nil, 0, err
		}
		v, n, err := c.decode(f.Arms[i].Field, b, get, last)
		return UnionValue{i, v}, n, err
	case Struct:
		codec, err := c.positional(f, get, last)
		if err != nil {
			return nil, 0, err
		}
		return codec.Decode(b)
	case TLV:
		entries, n, err := f.TLV.Decode(b)
		if err != nil {
			if errors.Is(err, tlv.ErrTruncated) {
				err = fmt.Errorf("%w: %w", ErrTruncated, err)
			}
			return nil, 0, err
		}
		t := TLVValue{Fields: make(map[string]any)}
		for _, entry := range entries {
			m := f.member(entry.Tag)
			if m == nil {
				entry.Value = bytes.Clone(entry.Value)
				t.Unknown = append(t.Unknown, entry)
				continue
			}
			if _, exists := t.Fields[m.Name]; exists {
				return nil, 0, fmt.Errorf("%w: duplicate tag %X", ErrInvalidValue, entry.Tag)
			}
			v, used, err := c.decode(m, entry.Value, get, true)
			if err != nil {
				return nil, 0, fmt.Errorf("tag %X: %w", entry.Tag, err)
			}
			if used != len(entry.Value) {
				return nil, 0, ErrTrailingData
			}
			t.Fields[m.Name] = v
		}
		return t, n, nil
	}
	return nil, 0, ErrInvalidSpec
}

func (c *config) positional(f *FieldSpec, outer lookup, last bool) (*positional.Codec, error) {
	values := make(map[string]any)
	get := outer.child(values)
	members := make([]positional.Member, len(f.Members))
	for i := range f.Members {
		m := &f.Members[i]
		end := last && i == len(f.Members)-1
		members[i] = positional.Member{Index: m.Number, Name: m.Name, Codec: format.CustomFuncs{
			EncodeFunc: func(v any) ([]byte, error) {
				b, err := c.encode(m, v, get, end)
				if err == nil {
					values[m.Name] = m.normalized(v)
				}
				return b, err
			},
			DecodeFunc: func(data []byte) (any, int, error) {
				v, n, err := c.decode(m, data, get, end)
				values[m.Name] = v
				return v, n, err
			},
		}}
	}
	return positional.New(members...)
}

func (f *FieldSpec) normalized(v any) any {
	if f.scalar() {
		b, err := f.logical(v)
		if err == nil {
			return f.value(b)
		}
	}
	return v
}
