package generator

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/token"
	"github.com/mniak/iso8583gen/wire/format"
)

func (g *file) encoding(name string) string {
	g.Format = true
	switch name {
	case "ascii":
		return "format.ASCII"
	case "binary":
		return "format.Binary"
	case "hex":
		return "format.Hex"
	case "ebcdic":
		if g.codepage == "cp1047" {
			return "format.EBCDICCP1047"
		}
		return "format.EBCDICCP037"
	case "bcd":
		return "format.BCD"
	}
	g.fail("invalid encoding %q", name)
	return ""
}

func (g *file) tlvCodec(t *model.Type) string {
	if t.TLVLength == "ber" {
		return "tlv.BER()"
	}
	mode := map[string]string{"binary": "LengthBinary", "bcd": "LengthBCD", "ascii": "LengthASCII"}[t.TLVLength]
	if mode == "" || t.TagBytes < 1 || t.TagBytes > 4 {
		g.fail("invalid TLV codec")
	}
	return fmt.Sprintf("tlv.MustFixed(%d,tlv.%s)", t.TagBytes, mode)
}

func (g *file) spec(t *model.Type, typ string) string {
	switch t.Kind {
	case model.Struct:
		return "Kind:iso8583.Struct, Members:shape" + typ + ".Members"
	case model.TLV:
		return "Kind:iso8583.TLV, Members:shape" + typ + ".Members, TLV:shape" + typ + ".TLV"
	case model.Union:
		return "Kind:iso8583.Union, Arms:shape" + typ + ".Arms, By:shape" + typ + ".By"
	case model.Custom:
		args := ""
		if len(t.Args) != 0 {
			args = ", CustomArgs:[]any{"
			for _, a := range t.Args {
				args += g.literal(a) + ","
			}
			args += "}"
		}
		return fmt.Sprintf("Kind:iso8583.Custom, CustomKey:%q, Sensitive:%t%s", t.Key, t.Sensitive, args)
	case model.Scalar:
		class := map[format.Class]string{format.ClassNumeric: "Numeric", format.ClassAlpha: "Alpha", format.ClassAlphanumeric: "Alphanumeric", format.ClassBinary: "Binary", format.ClassHex: "Hex", format.ClassSignedNumeric: "SignedNumeric", format.ClassTrack: "Track"}[t.Class]
		if class == "" {
			g.fail("invalid scalar class %v", t.Class)
		}
		enc := g.encoding(t.Encoding)
		if t.Encoding == "bcd" {
			enc = fmt.Sprintf("format.BCDEncoding{Align:%d,PadNibble:%d}", t.Alignment, t.PadNibble)
			if t.PrefixDigits > 0 {
				enc = "format.LBCDEncoding{BCDEncoding:" + enc + "}"
			}
		}
		length := fmt.Sprintf("format.Fixed(%d)", t.Size)
		if t.PrefixDigits > 0 {
			length = fmt.Sprintf("format.VarLength{Digits:%d,Max:%d,Encoding:%s}", t.PrefixDigits, t.Size, g.encoding(t.LengthEncoding))
		}
		pad := ""
		if t.Padding != t.Class.DefaultPadding() && t.PrefixDigits == 0 {
			pad = fmt.Sprintf(", Padding:&format.Padding{Side:%d, Char:%d}", t.Padding.Side, t.Padding.Char)
		}
		return fmt.Sprintf("Kind:iso8583.Scalar, Class:format.Class%s, Encoding:%s, Length:%s, Sensitive:%t%s", class, enc, length, t.Sensitive, pad)
	}
	g.fail("invalid type %q", t.Kind)
	return ""
}

func (g *file) literal(t token.Token) string {
	switch t.Kind {
	case token.STRING:
		return strconv.Quote(t.Literal)
	case token.TRUE:
		return "true"
	case token.FALSE:
		return "false"
	case token.INT, token.HEX:
		base := 10
		if t.Kind == token.HEX {
			base = 0
		}
		n, err := strconv.ParseUint(t.Literal, base, 64)
		if err != nil {
			g.fail("invalid integer %q", t.Literal)
		}
		return fmt.Sprintf("uint64(%d)", n)
	}
	g.fail("invalid literal %v", t.Kind)
	return ""
}

func (g *file) conditions(a model.Arm) string {
	if a.Predicate != nil {
		return g.expr(a.Predicate)
	}
	return g.list(a.Cases)
}

func (g *file) list(values []token.Token) string {
	var b strings.Builder
	for _, v := range values {
		fmt.Fprintf(&b, "{Op:\"literal\", Value:%s},", g.literal(v))
	}
	return b.String()
}

func (g *file) expr(e *model.Expr) string {
	if e == nil {
		return "nil"
	}
	const prefix = "&iso8583.Expr{"
	switch e.Op {
	case token.IDENT, token.MTI:
		return fmt.Sprintf(prefix+`Op:"field",Name:%q}`, e.Name)
	case token.LBRACK:
		return fmt.Sprintf(prefix+`Op:"slice",Left:&iso8583.Expr{Op:"field",Name:%q},Start:%d,End:%d}`, e.Name, e.Low, e.High)
	case token.STRING, token.INT, token.HEX, token.TRUE, token.FALSE:
		return prefix + `Op:"literal",Value:` + g.literal(e.Value) + "}"
	case token.IN:
		return prefix + `Op:"in",Left:` + g.expr(e.X) + ",List:[]*iso8583.Expr{" + g.list(e.Values) + "}}"
	default:
		return fmt.Sprintf(prefix+"Op:%q,Left:%s,Right:%s}", e.Op.String(), g.expr(e.X), g.expr(e.Y))
	}
}
