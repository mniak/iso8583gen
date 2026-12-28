package compile_test

import (
	"testing"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/schema/compile"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/positional"
	"github.com/mniak/iso8583gen/wire/tlv"
	"github.com/stretchr/testify/require"
)

func specs(t *testing.T, src string) map[string]*iso8583.Spec {
	t.Helper()
	file, err := parser.Parse("bank.iso", src)
	require.NoError(t, err)
	schema, err := model.Analyze(file)
	require.NoError(t, err)
	out, err := compile.Specs(schema)
	require.NoError(t, err)
	return out
}

func TestRoundTrip(t *testing.T) {
	defs := specs(t, `package bank;
 option bitmap=ebcdic_hex;
 option mti_encoding=bcd;
 option ebcdic_codepage="cp1047";
 option length_encoding=ebcdic;
 option tag_bytes=2;
 option tlv_length=ascii;
 type Choice=union(by: proc[0:2]) {
   "11", "12": union {
     !(mode != 0x2) && mti in ["0100","0200"]: fixed(2) alphanumeric ebcdic;
     default: bytes(1);
   };
   default: bytes(2);
 }
 message Request {
   mti="0100";
   2: pan llvar(19) numeric bcd {pad right "F"; sensitive;};
   3: proc fixed(3) numeric bcd;
   4: info struct {1: mode fixed(1) numeric; 2: detail Choice;};
   5: risk custom("risk", "v1", 010, 0x10, true, false) {sensitive;};
   55: data tlv {0x0101: raw bytes(2) hex;};
 }
 message Response {mti_encoding=ebcdic; bitmap=hex; 55: data tlv(length:ber) {0x9F26: raw bytes(2);};}
 `)
	require.Len(t, defs, 2)
	spec := defs["Request"]
	require.Equal(t, bitmap.EBCDICHex, spec.Bitmap)
	require.True(t, spec.Fields[2].Sensitive)
	require.True(t, spec.Fields[5].Sensitive)
	require.Equal(t, []any{"v1", uint64(10), uint64(16), true, false}, spec.Fields[5].CustomArgs)
	require.Equal(t, tlv.LengthASCII, spec.Fields[55].TLV.Mode())
	require.Equal(t, 2, spec.Fields[55].TLV.TagBytes())
	require.Equal(t, tlv.LengthBER, defs["Response"].Fields[55].TLV.Mode())
	require.Equal(t, format.EBCDICCP1047, defs["Response"].MTIEncoding)
	require.Equal(t, bitmap.Hex, defs["Response"].Bitmap)
	registry := format.NewRegistry()
	require.NoError(t, registry.Register("risk", positional.Text(format.Fixed(2), format.ASCII)))
	opts := iso8583.WithRegistry(registry)
	m := iso8583.NewGenericMessage(spec)
	m.Fields[2] = "123"
	m.Fields[3] = "120"
	m.Fields[4] = map[string]any{"mode": "2", "detail": iso8583.UnionValue{Arm: 0, Value: iso8583.UnionValue{Arm: 0, Value: "[]"}}}
	m.Fields[5] = "OK"
	m.Fields[55] = iso8583.TLVValue{Fields: map[string]any{"raw": []byte{0xaa, 0xbb}}}
	wire, err := iso8583.Marshal(m, opts)
	require.NoError(t, err)
	require.Equal(t, []byte{1, 0}, wire[:2])
	require.Equal(t, []byte{0xf0, 0xf3, 0x12, 0x3f, 0x01, 0x20, '2', 0xad, 0xbd}, wire[18:27])
	decoded := iso8583.NewGenericMessage(spec)
	require.NoError(t, iso8583.Unmarshal(wire, decoded, opts))
	require.Equal(t, "0100", decoded.MTI)
	require.Equal(t, m.Fields, decoded.Fields)
	again, err := iso8583.Marshal(decoded, opts)
	require.NoError(t, err)
	require.Equal(t, wire, again)
}

func TestUnionFallbackAndPadding(t *testing.T) {
	spec := specs(t, `package bank; message M {mti="0200"; 2: data union(by:mti) {"0100": bytes(1); default: fixed(3) alpha {pad left "X";};};}`)["M"]
	m := iso8583.NewGenericMessage(spec)
	m.Fields[2] = iso8583.UnionValue{Arm: 1, Value: "A"}
	wire, err := m.MarshalBinary()
	require.NoError(t, err)
	require.Equal(t, "XXA", string(wire[12:]))
}
