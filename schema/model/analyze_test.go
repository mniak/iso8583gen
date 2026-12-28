package model_test

import (
	"testing"

	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/schema/token"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func analyze(t *testing.T, src string) (*model.Schema, error) {
	t.Helper()
	f, err := parser.Parse("bank.iso", src)
	require.NoError(t, err)
	return model.Analyze(f)
}

func TestNormalize(t *testing.T) {
	s, err := analyze(t, `package bank;
 option go_package="bank/v1";
 option bitmap=ebcdic_hex;
 option mti_encoding=bcd;
 option ebcdic_codepage="cp1047";
 option tag_bytes=2;
 option tlv_length=ascii;
 option length_encoding=ebcdic;
 option x_region="north";
 message Request { mti="0100"; 65: data Tags; 2: pan Card { sensitive; length binary; pad right "F"; }; }
 type Card = Pan;
 message Reply { mti_encoding=ascii; bitmap=hex; 192: data Tags; }
 type Pan = llvar(19) numeric bcd;
 type Tags = tlv { 0x0101: pin bytes(8) hex; 0x0102: risk custom("risk", "v1", 0xB, true) { sensitive; }; }
 `)
	require.NoError(t, err)
	assert.Equal(t, "iso8583gen/1", s.Syntax)
	assert.Equal(t, "bank/v1", s.Options.GoPackage)
	assert.Equal(t, "cp1047", s.Options.EBCDICCodepage)
	assert.Equal(t, "north", s.Options.Extensions["x_region"].Literal)
	require.Len(t, s.Decls, 5)
	assert.Same(t, s.Messages[0], s.Decls[0])
	assert.Same(t, s.Types[0], s.Decls[1])
	assert.Same(t, s.Messages[1], s.Decls[2])
	req := s.Messages[0]
	assert.Equal(t, "0100", req.MTI)
	assert.Equal(t, "bcd", req.MTIEncoding)
	assert.Equal(t, "ebcdic_hex", req.Bitmap)
	assert.Equal(t, "ascii", s.Messages[1].MTIEncoding)
	assert.Equal(t, "hex", s.Messages[1].Bitmap)
	assert.Equal(t, 65, req.Fields[0].Number)
	pan := req.Fields[1].Type
	assert.Equal(t, "Card", pan.Ref)
	assert.Equal(t, format.ClassNumeric, pan.Class)
	assert.Equal(t, 19, pan.Size)
	assert.Equal(t, 2, pan.PrefixDigits)
	assert.Equal(t, "binary", pan.LengthEncoding)
	assert.Equal(t, format.AlignRight, pan.Alignment)
	assert.Equal(t, byte(15), pan.PadNibble)
	assert.True(t, pan.Sensitive)
	base := s.Types[0].Type
	assert.Equal(t, "Pan", base.Ref)
	assert.Equal(t, "ebcdic", base.LengthEncoding)
	assert.Equal(t, format.AlignLeft, base.Alignment)
	assert.False(t, base.Sensitive)
	tags := req.Fields[0].Type
	assert.Equal(t, 2, tags.TagBytes)
	assert.Equal(t, "ascii", tags.TLVLength)
	assert.Equal(t, 0x101, tags.Fields[0].Number)
	assert.Equal(t, format.ClassBinary, tags.Fields[0].Type.Class)
	assert.Equal(t, "hex", tags.Fields[0].Type.Encoding)
	risk := tags.Fields[1].Type
	assert.Equal(t, "risk", risk.Key)
	assert.True(t, risk.Sensitive)
	assert.Equal(t, token.HEX, risk.Args[1].Kind)
}

func TestNestedScopes(t *testing.T) {
	const defs = `package bank;
 type Choice = union(by: proc[0:2]) {
 "00", "01": union { !(base == "x") && mti in ["0100", "0200"]: Payload; };
 default: bytes(1);
 }
 type Payload = fixed(4) signed_numeric;
 type Outer = struct { 1: base fixed(1) alpha; 2: data tlv { 0x9F26: value Choice; }; }
 message Good { 7: info Outer; 3: proc fixed(6) numeric; }
 `
	s, err := analyze(t, defs)
	require.NoError(t, err)
	u := s.Types[0].Type
	assert.Equal(t, 2, u.Selector.High)
	assert.Equal(t, "01", u.Arms[0].Cases[1].Literal)
	p := u.Arms[0].Type.Arms[0].Predicate
	assert.Equal(t, token.LAND, p.Op)
	assert.Equal(t, token.NOT, p.X.Op)
	assert.Equal(t, "0200", p.Y.Values[1].Literal)
	assert.Equal(t, format.Padding{Side: format.SideLeft, Char: '0'}, s.Types[1].Type.Padding)
	for _, tc := range []struct{ body, want string }{
		{`2: info Outer; 3: proc bytes(2);`, "must precede"},
		{`4: info Outer;`, "unknown union field"},
		{`4: info Outer; 2: proc bytes(1);`, "slice exceeds"},
		{`2: proc bytes(2); 4: info struct { 1: data Outer; 2: proc bytes(2); };`, "must precede"},
	} {
		_, err := analyze(t, defs+`message Bad {`+tc.body+`}`)
		require.ErrorContains(t, err, tc.want)
	}
}

func TestDiagnostics(t *testing.T) {
	s, err := analyze(t, `syntax="v2";
package bank;
message X { 3: a Late; 1: b Unknown; }
type Late = fixed(0) numeric;`)
	require.Nil(t, s)
	var list model.ErrorList
	require.ErrorAs(t, err, &list)
	require.Len(t, list, 4)
	assert.Contains(t, list[0].Error(), "bank.iso:1:8: unsupported syntax")
	assert.Contains(t, list[1].Msg, "reserved")
	assert.Contains(t, list[2].Msg, "unknown type")
	assert.Contains(t, list[3].Msg, "positive")
}

func TestInvalid(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`type A=A;`, "cycle: A -> A"},
		{`type A=struct {1: x B;} type B=tlv {0x1: y union {default: A;};}`, "A -> B -> A"},
		{`message A {} type A=bytes(1);`, "duplicate declaration"},
		{`message A {} type B=A;`, "unknown type"},
		{`option other=1;`, "unknown option"},
		{`option bitmap=bcd;`, "bitmap"},
		{`option mti_encoding="ascii";`, "mti_encoding"},
		{`option tag_bytes=5;`, "1..4"},
		{`message M {mti="01x0";}`, "4 decimal digits"},
		{`message M {65: a bytes(1); 129: b bytes(1);}`, "field 65"},
		{`message M {193: a bytes(1);}`, "1..192"},
		{`message M {2: a bytes(1); 02: b bytes(2);}`, "duplicate field number"},
		{`type A=struct {1: a bytes(1); 2: a bytes(1);}`, "duplicate field name"},
		{`type A=struct {1: a bytes(1); 3: b bytes(1); 2: c bytes(1);}`, "strictly increasing"},
		{`type A=tlv {0x0: a bytes(1);}`, "positive"},
		{`type A=tlv {0x01: a bytes(1); 0x1: b bytes(1);}`, "duplicate TLV tag"},
		{`type A=tlv(tag:1,length:bcd) {0x123: a bytes(1);}`, "does not fit"},
		{`type A=custom("");`, "custom key"},
		{`type A=lvar(10) numeric;`, "1..9"},
		{`type A=llvar(100) numeric;`, "1..99"},
		{`type A=lllvar(1000) numeric;`, "1..999"},
		{`type A=llllvar(10000) numeric;`, "1..9999"},
		{`type A=bytes(0);`, "positive"},
		{`type A=fixed(2) signed_numeric bcd;`, "incompatible"},
		{`type A=lvar(1) signed_numeric;`, "at least one digit"},
		{`type A=fixed(2) track binary;`, "incompatible"},
		{`type A=bytes(2) ascii;`, "incompatible"},
		{`type A=fixed(2) numeric bcd {pad left "G";};`, "hexadecimal"},
		{`type A=fixed(2) alpha {pad left "ab";};`, "single byte"},
		{`type A=struct {} type B=A {sensitive;};`, "sensitive"},
		{`message M {2: a union(by:mti[2:1]) {} ;}`, "slice bounds"},
		{`message M {2: a union(by:a) {} ;}`, "must precede"},
		{`type U=union {missing==1: bytes(1);}`, "unknown union field"},
	} {
		t.Run(tc.src, func(t *testing.T) {
			_, err := analyze(t, "package bank; "+tc.src)
			require.ErrorContains(t, err, tc.want)
		})
	}
}
