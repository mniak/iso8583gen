package ast_test

import (
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/token"
)

func word(s string) token.Token { return token.Token{Kind: token.Lookup(s), Literal: s} }
func str(s string) token.Token  { return token.Token{Kind: token.STRING, Literal: s} }
func num(s string) token.Token  { return token.Token{Kind: token.INT, Literal: s} }

func TestPositions(t *testing.T) {
	start := token.Position{File: "pay.iso8583", Line: 3, Column: 4, Offset: 23}
	end := token.Position{File: "pay.iso8583", Line: 3, Column: 8, Offset: 27}
	var ref ast.Expr = &ast.FieldRef{Span: ast.Span{Start: start, Stop: end}, Name: word("proc")}
	assert.Equal(t, start, ref.Pos())
	assert.Equal(t, end, ref.End())
}

func TestFormatSchema(t *testing.T) {
	sensitive := ast.FieldOption{Kind: token.SENSITIVE}
	msg := &ast.MessageDecl{Name: word("Request"), Attrs: []ast.Option{
		{Name: word("bitmap"), Value: word("ebcdic_hex")},
		{Name: word("mti_encoding"), Value: word("bcd")},
		{Name: word("mti"), Value: str("0100")},
	}, Fields: []ast.FieldDecl{
		{Number: num("11"), Name: word("stan"), Type: &ast.ScalarType{Kind: token.FIXED, Size: num("6"), Class: word("numeric"), Encoding: word("bcd"), Options: []ast.FieldOption{{Kind: token.PAD, Value: word("right")}}}},
		{Number: num("2"), Name: word("pan"), Type: &ast.TypeRef{Name: word("Pan"), Options: []ast.FieldOption{sensitive}}},
		{Number: num("55"), Name: word("extra"), Type: &ast.TLVType{
			Params: []ast.Option{{Name: word("tag"), Value: num("2")}, {Name: word("length"), Value: word("ascii")}},
			Fields: []ast.FieldDecl{{Number: token.Token{Kind: token.HEX, Literal: "0X00af"}, Name: word("data"), Type: &ast.StructType{Fields: []ast.FieldDecl{
				{Number: num("1"), Name: word("id"), Type: &ast.ScalarType{Kind: token.BYTES, Size: num("8"), Encoding: word("hex")}},
				{Number: num("2"), Name: word("risk"), Type: &ast.CustomType{Key: str("acme.Risk"), Args: []ast.Literal{{Value: str("v2")}, {Value: word("true")}, {Value: num("4")}}, Options: []ast.FieldOption{sensitive}}},
			}}}},
		}},
	}}
	file := &ast.File{Syntax: &ast.SyntaxDecl{Version: str("iso8583gen/1")}, Package: ast.PackageDecl{Name: word("pay")},
		Options: []ast.Option{{Name: word("mti_encoding"), Value: word("ascii")}, {Name: word("x_mode"), Value: word("fast")}},
		Decls: []ast.Decl{msg, &ast.TypeDecl{Name: word("Pan"), Type: &ast.ScalarType{Kind: token.LLVAR, Size: num("19"), Class: word("numeric"), Encoding: word("bcd"), Options: []ast.FieldOption{
			{Kind: token.PAD, Value: word("left"), Char: str("F")}, {Kind: token.LENGTH, Value: word("binary")},
		}}}},
	}
	assert.Equal(t, `syntax = "iso8583gen/1";
package pay;
option mti_encoding = ascii;
option x_mode = fast;

message Request {
  mti          = "0100";
  mti_encoding = bcd;
  bitmap       = ebcdic_hex;

  11: stan  fixed(6) numeric bcd { pad right; };
   2: pan   Pan { sensitive; };
  55: extra tlv(tag: 2, length: ascii) {
    0x00AF: data struct {
      1: id   bytes(8) hex;
      2: risk custom("acme.Risk", "v2", true, 4) { sensitive; };
    };
  };
}

type Pan = llvar(19) numeric bcd {
  pad left "F";
  length binary;
};
`, ast.Format(file))
	assert.Equal(t, token.BITMAP, msg.Attrs[0].Name.Kind)
}

func TestFormatUnions(t *testing.T) {
	a, b, c := &ast.FieldRef{Name: word("a")}, &ast.FieldRef{Name: word("b")}, &ast.FieldRef{Name: word("c")}
	bin := func(x ast.Expr, op token.Kind, y ast.Expr) ast.Expr { return &ast.BinaryExpr{X: x, Op: op, Y: y} }
	values := []ast.Literal{{Value: str("00")}, {Value: str("01")}}
	match := &ast.InExpr{X: bin(a, token.EQL, b), Values: values}
	ref := &ast.TypeRef{Name: word("Text")}
	pred := &ast.UnionType{Arms: []ast.UnionArm{
		{Predicate: bin(bin(a, token.LOR, b), token.LAND, c), Type: ref},
		{Predicate: bin(a, token.LOR, bin(b, token.LAND, c)), Type: ref},
		{Predicate: bin(a, token.LAND, bin(b, token.LAND, c)), Type: ref},
		{Predicate: &ast.UnaryExpr{Op: token.NOT, X: match}, Type: ref},
		{Predicate: bin(match, token.NEQ, bin(c, token.EQL, &ast.Literal{Value: word("false")})), Type: ref},
	}}
	u := &ast.UnionType{Selector: &ast.SliceExpr{Field: a, Low: num("0"), High: num("2")}, Arms: []ast.UnionArm{{Cases: values, Type: pred}, {Type: ref}}}
	file := &ast.File{Package: ast.PackageDecl{Name: word("pay")}, Decls: []ast.Decl{&ast.TypeDecl{Name: word("Choice"), Type: u}}}
	assert.Equal(t, `package pay;

type Choice = union(by: a[0:2]) {
  "00", "01": union {
    (a || b) && c: Text;
    a || b && c: Text;
    a && (b && c): Text;
    !((a == b) in ["00", "01"]): Text;
    ((a == b) in ["00", "01"]) != (c == false): Text;
  };
  default: Text;
};
`, ast.Format(file))
}

func TestFormatEscapes(t *testing.T) {
	value := "é\"\\\n\r\t\x00\x7f\xff\x80�"
	file := &ast.File{Package: ast.PackageDecl{Name: word("pay")}, Options: []ast.Option{{Name: word("x_raw"), Value: str(value)}}}
	src := ast.Format(file)
	require.True(t, utf8.ValidString(src))
	assert.Contains(t, src, `"é\"\\\n\r\t\x00\x7F\xFF\x80�"`)
	l := lexer.New("", src)
	var strings []string
	for tok := l.Next(); tok.Kind != token.EOF; tok = l.Next() {
		if tok.Kind == token.STRING {
			strings = append(strings, tok.Literal)
		}
	}
	require.NoError(t, l.Errors().Err())
	assert.Equal(t, []string{value}, strings)
}
