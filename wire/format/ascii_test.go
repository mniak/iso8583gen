package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestASCIIRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		value string
		wire  []byte
	}{
		{"empty", "", []byte{}},
		{"digits", "0123", []byte{0x30, 0x31, 0x32, 0x33}},
		{"letters", "AbZ", []byte{0x41, 0x62, 0x5A}},
		{"space", " ", []byte{0x20}},
		{"del", "\x7f", []byte{0x7F}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wire, err := ASCII.Encode([]byte(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.wire, wire)

			back, err := ASCII.Decode(wire, len(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.value, string(back))
		})
	}
}

func TestASCIIMetadata(t *testing.T) {
	assert.Equal(t, "ascii", ASCII.Name())
	assert.Equal(t, UnitChar, ASCII.LengthUnit())
	assert.Equal(t, 7, ASCII.EncodedLen(7))
}

func TestASCIIRejectsHighBytes(t *testing.T) {
	_, err := ASCII.Encode([]byte{'A', 0x80})
	require.ErrorIs(t, err, ErrInvalidCharacter)

	var ce *ContentError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 1, ce.Index)
	assert.Equal(t, byte(0x80), ce.Byte)

	_, err = ASCII.Decode([]byte{0xFF}, 1)
	require.ErrorIs(t, err, ErrInvalidCharacter)
}

func TestASCIIDecodeTruncated(t *testing.T) {
	_, err := ASCII.Decode([]byte("12"), 4)
	require.ErrorIs(t, err, ErrTruncated)

	var le *LengthError
	require.ErrorAs(t, err, &le)
	assert.Equal(t, 4, le.Length)
	assert.Equal(t, 2, le.Available)
	assert.Contains(t, le.Error(), "need 4 bytes, have 2")
}

func TestASCIINegativeUnits(t *testing.T) {
	_, err := ASCII.Decode([]byte("12"), -1)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestBinaryEncoding(t *testing.T) {
	assert.Equal(t, "binary", Binary.Name())
	assert.Equal(t, UnitByte, Binary.LengthUnit())
	assert.Equal(t, 3, Binary.EncodedLen(3))

	in := []byte{0x00, 0xFF, 0x7F, 0x80}
	wire, err := Binary.Encode(in)
	require.NoError(t, err)
	assert.Equal(t, in, wire)
	assert.NotSame(t, &in[0], &wire[0], "Encode must copy")

	back, err := Binary.Decode(append(wire, 0xAA), len(in))
	require.NoError(t, err)
	assert.Equal(t, in, back)

	_, err = Binary.Decode([]byte{0x01}, 2)
	require.ErrorIs(t, err, ErrTruncated)
	_, err = Binary.Decode([]byte{0x01}, -2)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestHexEncoding(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
		wire string
	}{
		{"empty", []byte{}, ""},
		{"single", []byte{0x0F}, "0F"},
		{"mac", []byte{0xDE, 0xAD, 0xBE, 0xEF}, "DEADBEEF"},
		{"zero", []byte{0x00, 0x00}, "0000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wire, err := Hex.Encode(tt.raw)
			require.NoError(t, err)
			assert.Equal(t, tt.wire, string(wire))

			back, err := Hex.Decode(wire, len(tt.raw))
			require.NoError(t, err)
			assert.Equal(t, tt.raw, back)
		})
	}
}

func TestHexMetadata(t *testing.T) {
	assert.Equal(t, "hex", Hex.Name())
	assert.Equal(t, UnitByte, Hex.LengthUnit())
	assert.Equal(t, 16, Hex.EncodedLen(8))
}

func TestHexDecodeAcceptsLowercase(t *testing.T) {
	back, err := Hex.Decode([]byte("deadBEef"), 4)
	require.NoError(t, err)
	assert.Equal(t, []byte{0xDE, 0xAD, 0xBE, 0xEF}, back)
}

func TestHexDecodeRejectsNonHex(t *testing.T) {
	tests := []struct {
		name  string
		data  string
		index int
		bad   byte
	}{
		{"low nibble", "0G", 1, 'G'},
		{"high nibble", "G0", 0, 'G'},
		{"second byte", "00 1", 2, ' '},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Hex.Decode([]byte(tt.data), len(tt.data)/2)
			require.ErrorIs(t, err, ErrInvalidDigit)

			var ce *ContentError
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tt.index, ce.Index)
			assert.Equal(t, tt.bad, ce.Byte)
		})
	}
}

func TestHexDecodeTruncated(t *testing.T) {
	_, err := Hex.Decode([]byte("ABC"), 2)
	require.ErrorIs(t, err, ErrTruncated)
	_, err = Hex.Decode([]byte("AB"), -1)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestEncodingFor(t *testing.T) {
	for _, name := range []string{"ascii", "ebcdic", "bcd", "lbcd", "binary", "hex"} {
		enc, err := EncodingFor(name)
		require.NoError(t, err, name)
		assert.Equal(t, name, enc.Name())
	}

	_, err := EncodingFor("utf8")
	require.ErrorIs(t, err, ErrInvalidEncoding)
	assert.Contains(t, err.Error(), `"utf8"`)
}

func TestEncodingsEnumeratesEveryKeyword(t *testing.T) {
	names := make([]string, 0, len(Encodings()))
	for _, enc := range Encodings() {
		names = append(names, enc.Name())
	}
	assert.Equal(t, []string{"ascii", "ebcdic", "bcd", "lbcd", "binary", "hex"}, names)
}

func TestLengthUnitString(t *testing.T) {
	assert.Equal(t, "byte", UnitByte.String())
	assert.Equal(t, "char", UnitChar.String())
	assert.Equal(t, "digit", UnitDigit.String())
	assert.Equal(t, "unknown", LengthUnit(99).String())
}
