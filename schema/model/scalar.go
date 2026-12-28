package model

import (
	"strconv"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/token"
	"github.com/mniak/iso8583gen/wire/format"
)

func (a *analyzer) scalar(t *Type, v *ast.ScalarType) {
	t.Kind = Scalar
	switch v.Kind {
	case token.LVAR:
		t.PrefixDigits = format.LVAR
	case token.LLVAR:
		t.PrefixDigits = format.LLVAR
	case token.LLLVAR:
		t.PrefixDigits = format.LLLVAR
	case token.LLLLVAR:
		t.PrefixDigits = format.LLLLVAR
	}
	n, err := strconv.Atoi(v.Size.Literal)
	t.Size = n
	if t.PrefixDigits != 0 {
		t.LengthEncoding = a.options.LengthEncoding
		max := [...]int{0, 9, 99, 999, 9999}[t.PrefixDigits]
		if err != nil || n < 1 || n > max {
			a.report(v.Size.Pos, "%s maximum must be in 1..%d", v.Kind, max)
		}
	} else if err != nil || n < 1 {
		a.report(v.Size.Pos, "%s size must be a positive integer", v.Kind)
	}
	if v.Kind == token.BYTES {
		t.Class = format.ClassBinary
	} else {
		t.Class, err = format.ClassFor(v.Class.Literal)
		if err != nil {
			a.report(v.Pos(), "%s requires a content class", v.Kind)
			return
		}
	}
	if t.Class == format.ClassSignedNumeric && n == 1 {
		a.report(v.Size.Pos, "signed_numeric requires a sign and at least one digit")
	}
	if t.PrefixDigits == 0 {
		t.Padding = t.Class.DefaultPadding()
	}
	t.Encoding = t.Class.DefaultEncoding().Name()
	if v.Encoding.Literal != "" {
		t.Encoding = v.Encoding.Literal
		enc, err := format.EncodingFor(t.Encoding)
		if err != nil || t.Class.ValidateEncoding(enc) != nil {
			a.report(v.Encoding.Pos, "%s is incompatible with encoding %s", t.Class, t.Encoding)
		}
	}
}

func (a *analyzer) apply(t *Type, opts []ast.FieldOption) {
	seen := map[token.Kind]bool{}
	for _, o := range opts {
		if seen[o.Kind] {
			a.report(o.Pos(), "duplicate field option %s", o.Kind)
		}
		seen[o.Kind] = true
		switch o.Kind {
		case token.SENSITIVE:
			if t.Kind != Scalar && t.Kind != Custom {
				a.report(o.Pos(), "sensitive is only valid on scalar or custom types")
			}
			t.Sensitive = true
		case token.LENGTH:
			if t.PrefixDigits == 0 {
				a.report(o.Pos(), "length requires a variable-length scalar")
			}
			t.LengthEncoding = o.Value.Literal
		case token.PAD:
			a.pad(t, o)
		}
	}
}

func (a *analyzer) pad(t *Type, o ast.FieldOption) {
	char := o.Char.Literal
	if t.Encoding == "bcd" {
		t.Alignment = format.AlignLeft
		if o.Value.Kind == token.RIGHT {
			t.Alignment = format.AlignRight
		}
		if o.Char.Kind != token.STRING {
			char = "0"
		}
		n, err := strconv.ParseUint(char, 16, 4)
		if len(char) != 1 || err != nil {
			a.report(o.Char.Pos, "BCD pad must be one hexadecimal digit")
		}
		t.PadNibble = byte(n)
		return
	}
	if t.Kind != Scalar || t.PrefixDigits != 0 || t.Class == format.ClassBinary {
		a.report(o.Pos(), "pad requires a fixed text or BCD scalar")
		return
	}
	padding := t.Class.DefaultPadding()
	if padding.Side == format.SideNone {
		padding.Char = ' '
	}
	padding.Side = format.SideLeft
	if o.Value.Kind == token.RIGHT {
		padding.Side = format.SideRight
	}
	if o.Char.Kind == token.STRING {
		if len(char) != 1 {
			a.report(o.Char.Pos, "text pad must be a single byte")
			return
		}
		padding.Char = char[0]
	}
	t.Padding = padding
}
