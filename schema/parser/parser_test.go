package parser_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/schema/token"
)

const authorization = `syntax = "iso8583gen/1";
package acquirer;
option bitmap = ebcdic_hex;
option mti_encoding = bcd;
option go_package = "example.org/acquirer";
option x_enabled = true;
option x_mode = strict;
option tag_bytes = 2;
type Pan = llvar(19) numeric bcd { pad right "F"; length bcd; sensitive; };
type Card = struct {
 1: country fixed(3) alpha ascii
 2: seq lvar(9) numeric bcd {pad left;}
 3: trackData llvar(37) track ascii { sensitive; };
}
type Emv = tlv { 0X9f26: cryptogram bytes(8) hex; 0x95: tvr bytes(5) }
type Private = tlv(tag: 2, length: ascii) {
 0x0101: terminal fixed(8) alphanumeric ebcdic { pad right " "; };
 0x0102: risk custom("acme.Score", "v2", 0x2A, 3, false) { sensitive; };
}
message Auth {
 bitmap = hex; mti = "0100"; mti_encoding = ebcdic;
 2: pan Pan { sensitive; };
 3: proc fixed(6) numeric;
 4: net fixed(13) signed_numeric ascii;
 55: chip Emv;
 62: extra union(by: proc[0:2]) {
  "00", "01": Card
  "20": Private;
  default: lllvar(999) binary { length binary; };
 };
 63: meta union {
  mti == "0100" || !(proc[0:2] in ["02", "03"]) && net != "C000000000000": Private;
  default: llllvar(9999) hex ascii;
 };
}`

func roundTrip(t *testing.T, file *ast.File) {
	t.Helper()
	text := ast.Format(file)
	again, err := parser.Parse("canonical", text)
	require.NoError(t, err, text)
	assert.Equal(t, text, ast.Format(again))
}

func TestRoundTrip(t *testing.T) {
	for _, src := range []string{authorization, `package p;`, `package p; type X = union(by: mti) { true, 0xFF, 1: custom("a\xFF"); default: bytes(2) }`, `package p; type X=union { ((a) == (b)) == (c in [false]): A; !(a || b) && (c && d): B; }`, `package p; message Ping { 2: id bytes(2) {pad left;} {sensitive;}; }`} {
		f, err := parser.Parse("test", src)
		require.NoError(t, err)
		roundTrip(t, f)
	}
}

func TestComposite(t *testing.T) {
	src := []byte(authorization)
	f, err := parser.ParseBytes("auth.iso8583", src)
	require.NoError(t, err)
	clear(src)
	check := func(n ast.Node, want string) {
		t.Helper()
		assert.Equal(t, want, authorization[n.Pos().Offset:n.End().Offset])
		assert.Equal(t, "auth.iso8583", n.Pos().File)
	}
	check(f, authorization)
	check(f.Syntax, `syntax = "iso8583gen/1";`)
	check(f.Package, "package acquirer;")
	check(f.Options[0], "option bitmap = ebcdic_hex;")
	assert.Equal(t, token.MTI_ENCODING, f.Options[1].Name.Kind)
	pan := f.Decls[0].(*ast.TypeDecl).Type.(*ast.ScalarType)
	check(pan.Options[0], `pad right "F";`)
	check(pan, `llvar(19) numeric bcd { pad right "F"; length bcd; sensitive; }`)
	private := f.Decls[3].(*ast.TypeDecl).Type.(*ast.TLVType)
	check(private.Params[1], "length: ascii")
	custom := private.Fields[1].Type.(*ast.CustomType)
	check(custom.Args[1], "0x2A")
	check(custom.Options[0], "sensitive;")
	msg := f.Decls[4].(*ast.MessageDecl)
	check(msg.Attrs[1], `mti = "0100";`)
	check(msg.Fields[0], `2: pan Pan { sensitive; };`)
	sw := msg.Fields[4].Type.(*ast.UnionType)
	check(sw.Selector, "proc[0:2]")
	check(sw.Selector.(*ast.SliceExpr).Field, "proc")
	check(sw.Arms[0], `"00", "01": Card`)
	assert.Empty(t, sw.Arms[2].Cases)
	pred := msg.Fields[5].Type.(*ast.UnionType)
	assert.Nil(t, pred.Selector)
	or := pred.Arms[0].Predicate.(*ast.BinaryExpr)
	assert.Equal(t, token.LOR, or.Op)
	eq := or.X.(*ast.BinaryExpr)
	assert.Equal(t, token.MTI, eq.X.(*ast.FieldRef).Name.Kind)
	and := or.Y.(*ast.BinaryExpr)
	assert.Equal(t, token.LAND, and.Op)
	assert.Equal(t, token.NEQ, and.Y.(*ast.BinaryExpr).Op)
	in := and.X.(*ast.UnaryExpr).X.(*ast.InExpr)
	check(in, `(proc[0:2] in ["02", "03"])`)
}

func TestRecovery(t *testing.T) {
	f, err := parser.Parse("bad", `package p;
message M {
  2: a fixed();
  3: b bytes(4);
  /*é*/ @
  4: c fixed(1)
}
type Last = bytes(5);`)
	var list parser.ErrorList
	require.ErrorAs(t, err, &list)
	require.Len(t, list, 3)
	assert.Contains(t, list[0].Error(), "bad:3:14: expected decimal integer")
	assert.Contains(t, list[1].Error(), "bad:5:9: illegal character")
	assert.Contains(t, list[2].Error(), `bad:7:1: expected ";"`)
	assert.Len(t, f.Decls[0].(*ast.MessageDecl).Fields, 3)
	assert.Equal(t, "Last", f.Decls[1].(*ast.TypeDecl).Name.Literal)
}

func TestInvalid(t *testing.T) {
	for _, src := range []string{"", `syntax = "1";`, `package type;`, `package p; option = ;`, `package p; message X { bitmap = ascii; }`, `package p; type X = fixed(1) { pad up; }`, `package p; type X = tlv() {}`, `package p; type X = tlv(length: ebcdic){}`, `package p; type X = union { default: A; a: B }`, `package p; type X = union { a in []: B }`, `package p; type X = union { a == b == c: T }`, `package p; type X = union(by: a) { x: A; }`, `package p; type X = struct { ) ] , . `, `package p; type X = custom("key",)`} {
		_, err := parser.Parse("bad", src)
		require.Error(t, err, src)
	}
}

func TestDepth(t *testing.T) {
	for _, prefix := range []string{strings.Repeat("struct {1: x ", 1000), "union {" + strings.Repeat("!", 1000), "union {" + strings.Repeat("(", 1000), "union {" + strings.Repeat("a || ", 1000)} {
		_, err := parser.Parse("deep", "package p; type T="+prefix+"a")
		require.ErrorContains(t, err, "depth exceeded")
	}
}

func FuzzParser(f *testing.F) {
	for _, src := range []string{authorization, `package test;`, `package p; type T=union { !a && b: T; }`, `package p; message M { 2: x tlv(,){`, "\xff"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		file, err := parser.Parse("fuzz", src)
		if err == nil {
			roundTrip(t, file)
		}
	})
}
