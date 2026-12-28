// Package compile translates analyzed schemas into runtime message specifications.
package compile

import (
	"fmt"
	"strconv"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/token"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/tlv"
)

// Specs indexes runtime specifications by message name. Shared subtrees are read-only.
func Specs(s *model.Schema) (map[string]*iso8583.Spec, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: nil schema", iso8583.ErrInvalidSpec)
	}
	page, err := format.EBCDICFor(format.Codepage(s.Options.EBCDICCodepage))
	if err != nil {
		return nil, err
	}
	c := compiler{page: page, cache: make(map[*model.Type]iso8583.FieldSpec)}
	out := make(map[string]*iso8583.Spec, len(s.Messages))
	for _, m := range s.Messages {
		spec := &iso8583.Spec{Name: m.Name, MTI: m.MTI, Fields: make(map[int]*iso8583.FieldSpec, len(m.Fields))}
		spec.MTIEncoding, err = c.encoding(m.MTIEncoding)
		if err != nil {
			return nil, err
		}
		switch m.Bitmap {
		case "binary":
			spec.Bitmap = bitmap.Binary
		case "hex":
			spec.Bitmap = bitmap.Hex
		case "ebcdic_hex":
			spec.Bitmap = bitmap.EBCDICHex
		default:
			return nil, fmt.Errorf("%w: bitmap %q", iso8583.ErrInvalidSpec, m.Bitmap)
		}
		for _, field := range m.Fields {
			f, err := c.field(field.Type)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", m.Name, field.Name, err)
			}
			f.Name, f.Number = field.Name, field.Number
			spec.Fields[field.Number] = &f
		}
		out[m.Name] = spec
	}
	return out, nil
}

type compiler struct {
	page  format.EBCDICEncoding
	cache map[*model.Type]iso8583.FieldSpec
}

func (c *compiler) encoding(name string) (format.Encoding, error) {
	if name == "ebcdic" {
		return c.page, nil
	}
	return format.EncodingFor(name)
}

func (c *compiler) scalar(f *iso8583.FieldSpec, t *model.Type) error {
	f.Class = t.Class
	var err error
	if t.Encoding == "bcd" && t.PrefixDigits != 0 {
		f.Encoding, err = format.NewLBCD(t.Alignment, t.PadNibble)
	} else if t.Encoding == "bcd" {
		f.Encoding, err = format.NewBCD(t.Alignment, t.PadNibble)
	} else {
		f.Encoding, err = c.encoding(t.Encoding)
	}
	if err != nil {
		return err
	}
	if t.PrefixDigits == 0 {
		f.Length = format.Fixed(t.Size)
		pad := t.Padding
		f.Padding = &pad
		return nil
	}
	prefix, err := c.encoding(t.LengthEncoding)
	if err != nil {
		return err
	}
	f.Length, err = format.VarLen(t.PrefixDigits, t.Size, prefix)
	return err
}

func (c *compiler) field(t *model.Type) (iso8583.FieldSpec, error) {
	if cached, ok := c.cache[t]; ok {
		return cached, nil
	}
	f := iso8583.FieldSpec{Kind: iso8583.Kind(t.Kind), Sensitive: t.Sensitive}
	switch t.Kind {
	case model.Scalar:
		if err := c.scalar(&f, t); err != nil {
			return f, err
		}
	case model.Struct, model.TLV:
		if t.Kind == model.TLV {
			modes := map[string]tlv.LengthMode{"ber": tlv.LengthBER, "binary": tlv.LengthBinary, "ascii": tlv.LengthASCII, "bcd": tlv.LengthBCD}
			mode, ok := modes[t.TLVLength]
			if !ok {
				return f, fmt.Errorf("%w: TLV length %q", iso8583.ErrInvalidSpec, t.TLVLength)
			}
			codec, err := tlv.Fixed(t.TagBytes, mode)
			if err != nil {
				return f, err
			}
			f.TLV = codec
		}
		for _, member := range t.Fields {
			child, err := c.field(member.Type)
			if err != nil {
				return f, fmt.Errorf("%s: %w", member.Name, err)
			}
			child.Name = member.Name
			if t.Kind == model.TLV {
				child.Tag = tlv.Tag(member.Number)
			} else {
				child.Number = member.Number
			}
			f.Members = append(f.Members, child)
		}
	case model.Union:
		by, err := expr(t.Selector)
		if err != nil {
			return f, err
		}
		f.By = by
		for _, arm := range t.Arms {
			child, err := c.field(arm.Type)
			if err != nil {
				return f, err
			}
			when, err := literals(arm.Cases)
			if err != nil {
				return f, err
			}
			if arm.Predicate != nil {
				cond, err := expr(arm.Predicate)
				if err != nil {
					return f, err
				}
				when = append(when, cond)
			}
			f.Arms = append(f.Arms, iso8583.Arm{When: when, Field: &child})
		}
	case model.Custom:
		f.CustomKey = t.Key
		for _, arg := range t.Args {
			value, err := literal(arg)
			if err != nil {
				return f, err
			}
			f.CustomArgs = append(f.CustomArgs, value)
		}
	default:
		return f, fmt.Errorf("%w: type %q", iso8583.ErrInvalidSpec, t.Kind)
	}
	c.cache[t] = f
	return f, nil
}

func literal(t token.Token) (any, error) {
	switch t.Kind {
	case token.STRING:
		return t.Literal, nil
	case token.TRUE, token.FALSE:
		return t.Kind == token.TRUE, nil
	case token.INT:
		return strconv.ParseUint(t.Literal, 10, 64)
	case token.HEX:
		return strconv.ParseUint(t.Literal, 0, 64)
	default:
		return nil, fmt.Errorf("%w: literal %s", iso8583.ErrInvalidSpec, t)
	}
}

func literals(values []token.Token) ([]*iso8583.Expr, error) {
	var list []*iso8583.Expr
	for _, t := range values {
		v, err := literal(t)
		if err != nil {
			return nil, err
		}
		list = append(list, &iso8583.Expr{Op: "literal", Value: v})
	}
	return list, nil
}

func expr(e *model.Expr) (*iso8583.Expr, error) {
	if e == nil {
		return nil, nil
	}
	x := &iso8583.Expr{Op: e.Op.String()}
	var err error
	switch e.Op {
	case token.IDENT, token.MTI:
		x.Op, x.Name = "field", e.Name
	case token.LBRACK:
		x.Op, x.Start, x.End = "slice", e.Low, e.High
		x.Left = &iso8583.Expr{Op: "field", Name: e.Name}
	case token.STRING, token.INT, token.HEX, token.TRUE, token.FALSE:
		x.Op = "literal"
		x.Value, err = literal(e.Value)
	default:
		x.Left, err = expr(e.X)
		if err != nil {
			return nil, err
		}
		x.Right, err = expr(e.Y)
		if err != nil {
			return nil, err
		}
		x.List, err = literals(e.Values)
	}
	return x, err
}
