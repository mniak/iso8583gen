package model

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/token"
)

func (a *analyzer) unique(opts []ast.Option) {
	seen := map[string]bool{}
	for _, o := range opts {
		if seen[o.Name.Literal] {
			a.report(o.Name.Pos, "duplicate option %q", o.Name.Literal)
		}
		seen[o.Name.Literal] = true
	}
}

func (a *analyzer) choice(o ast.Option, choices ...string) string {
	v := o.Value
	if !v.Kind.IsKeyword() || !slices.Contains(choices, v.Literal) {
		a.report(v.Pos, "%s must be one of %s", o.Name.Literal, strings.Join(choices, ", "))
	}
	return v.Literal
}

func (a *analyzer) width(o ast.Option) int {
	n, err := strconv.Atoi(o.Value.Literal)
	if err != nil || o.Value.Kind != token.INT || n < 1 || n > 4 {
		a.report(o.Value.Pos, "%s must be an integer in 1..4", o.Name.Literal)
		return 1
	}
	return n
}

func (a *analyzer) fileOptions(opts []ast.Option) Options {
	out := Options{Bitmap: "binary", MTIEncoding: "ascii", EBCDICCodepage: "cp037", LengthEncoding: "ascii", TagBytes: 1, TLVLength: "ber"}
	a.unique(opts)
	for _, o := range opts {
		v := o.Value
		switch name := o.Name.Literal; name {
		case "go_package":
			if v.Kind != token.STRING {
				a.report(v.Pos, "go_package must be a string")
			}
			out.GoPackage = v.Literal
		case "bitmap":
			out.Bitmap = a.choice(o, "binary", "hex", "ebcdic_hex")
		case "mti_encoding":
			out.MTIEncoding = a.choice(o, "ascii", "ebcdic", "bcd")
		case "ebcdic_codepage":
			if v.Kind != token.STRING || v.Literal != "cp037" && v.Literal != "cp1047" {
				a.report(v.Pos, "ebcdic_codepage must be \"cp037\" or \"cp1047\"")
			}
			out.EBCDICCodepage = v.Literal
		case "length_encoding":
			out.LengthEncoding = a.choice(o, "ascii", "ebcdic", "bcd", "binary")
		case "tag_bytes":
			out.TagBytes = a.width(o)
		case "tlv_length":
			out.TLVLength = a.choice(o, "ber", "binary", "bcd", "ascii")
		default:
			if !strings.HasPrefix(name, "x_") {
				a.report(o.Name.Pos, "unknown option %q", name)
				continue
			}
			if out.Extensions == nil {
				out.Extensions = make(map[string]token.Token)
			}
			out.Extensions[name] = v
		}
	}
	return out
}

var mtiPattern = regexp.MustCompile(`^[0-9]{4}$`)

func (a *analyzer) message(d *ast.MessageDecl) *Message {
	m := &Message{Pos: d.Pos(), Name: d.Name.Literal, Bitmap: a.options.Bitmap, MTIEncoding: a.options.MTIEncoding}
	a.unique(d.Attrs)
	for _, o := range d.Attrs {
		switch o.Name.Kind {
		case token.MTI:
			m.MTI = o.Value.Literal
			if !mtiPattern.MatchString(m.MTI) {
				a.report(o.Value.Pos, "mti must be exactly 4 decimal digits")
			}
		case token.BITMAP:
			m.Bitmap = a.choice(o, "binary", "hex", "ebcdic_hex")
		case token.MTI_ENCODING:
			m.MTIEncoding = a.choice(o, "ascii", "ebcdic", "bcd")
		}
	}
	m.Fields = a.fields(d.Fields, nil)
	return m
}

func (a *analyzer) tlvParams(t *Type, opts []ast.Option) {
	t.TagBytes, t.TLVLength = a.options.TagBytes, a.options.TLVLength
	a.unique(opts)
	for _, o := range opts {
		switch o.Name.Kind {
		case token.TAG:
			t.TagBytes = a.width(o)
		case token.LENGTH:
			t.TLVLength = a.choice(o, "ber", "binary", "bcd", "ascii")
		}
	}
}
