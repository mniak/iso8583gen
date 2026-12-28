package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassValidate(t *testing.T) {
	tests := []struct {
		name  string
		class Class
		value string
		ok    bool
	}{
		{"numeric digits", ClassNumeric, "0123456789", true},
		{"numeric empty", ClassNumeric, "", true},
		{"numeric letter", ClassNumeric, "12A", false},
		{"numeric space", ClassNumeric, "1 2", false},

		{"alpha upper", ClassAlpha, "ABC", true},
		{"alpha lower", ClassAlpha, "abc", true},
		{"alpha space", ClassAlpha, "A B", true},
		{"alpha digit", ClassAlpha, "A1", false},

		{"alphanumeric printable", ClassAlphanumeric, " !~Az0", true},
		{"alphanumeric control", ClassAlphanumeric, "A\x00", false},
		{"alphanumeric high", ClassAlphanumeric, "A\x7f", false},

		{"binary anything", ClassBinary, "\x00\xff\x80", true},

		{"hex upper", ClassHex, "0123456789ABCDEF", true},
		{"hex lower", ClassHex, "abcdef", true},
		{"hex other", ClassHex, "00G0", false},

		{"signed credit", ClassSignedNumeric, "C000000000012", true},
		{"signed debit", ClassSignedNumeric, "D12", true},
		{"signed sign only", ClassSignedNumeric, "C", false},
		{"signed empty", ClassSignedNumeric, "", false},
		{"signed missing sign", ClassSignedNumeric, "123", false},
		{"signed lowercase sign", ClassSignedNumeric, "c12", false},
		{"signed trailing sign", ClassSignedNumeric, "12C", false},
		{"signed inner sign", ClassSignedNumeric, "C1D2", false},

		{"track digits", ClassTrack, "4111111111111111", true},
		{"track separators", ClassTrack, "4111=2512^101", true},
		{"track letter d", ClassTrack, "4111D2512", true},
		{"track other letter", ClassTrack, "4111A2512", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.class.Validate([]byte(tt.value))
			if tt.ok {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			var ce *ContentError
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tt.class, ce.Class)
			assert.NotEmpty(t, ce.Error())
		})
	}
}

func TestClassValidateReportsOffset(t *testing.T) {
	err := ClassNumeric.Validate([]byte("12X4"))
	require.ErrorIs(t, err, ErrInvalidDigit)

	var ce *ContentError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 2, ce.Index)
	assert.Equal(t, byte('X'), ce.Byte)
	assert.Contains(t, ce.Error(), "offset 2")
}

func TestClassAllows(t *testing.T) {
	tests := []struct {
		class   Class
		allowed string
		denied  string
	}{
		{ClassNumeric, "0569", "Aa /"},
		{ClassAlpha, "Az ", "0_"},
		{ClassAlphanumeric, " A~", "\x00\x7f"},
		{ClassBinary, "\x00A\xff", ""},
		{ClassHex, "09AFaf", "Gg"},
		{ClassSignedNumeric, "CD019", "cd A"},
		{ClassTrack, "019=D^", "A /"},
	}
	for _, tt := range tests {
		t.Run(tt.class.String(), func(t *testing.T) {
			for _, b := range []byte(tt.allowed) {
				assert.True(t, tt.class.Allows(b), "0x%02X", b)
			}
			for _, b := range []byte(tt.denied) {
				assert.False(t, tt.class.Allows(b), "0x%02X", b)
			}
		})
	}
	assert.False(t, Class(42).Allows('0'))
}

func TestClassValidateUnknownClass(t *testing.T) {
	err := Class(42).Validate([]byte("x"))
	require.ErrorIs(t, err, ErrInvalidClass)
}

func TestClassValidateEncoding(t *testing.T) {
	tests := []struct {
		class   Class
		allowed []string
		denied  []string
	}{
		{ClassNumeric, []string{"ascii", "ebcdic", "bcd", "lbcd"}, []string{"binary", "hex"}},
		{ClassAlpha, []string{"ascii", "ebcdic"}, []string{"bcd", "lbcd", "binary", "hex"}},
		{ClassAlphanumeric, []string{"ascii", "ebcdic"}, []string{"bcd", "binary", "hex"}},
		{ClassBinary, []string{"binary", "hex"}, []string{"ascii", "ebcdic", "bcd"}},
		{ClassHex, []string{"ascii", "ebcdic"}, []string{"bcd", "binary", "hex"}},
		{ClassSignedNumeric, []string{"ascii", "ebcdic"}, []string{"bcd", "lbcd", "binary", "hex"}},
		{ClassTrack, []string{"ascii", "ebcdic", "bcd", "lbcd"}, []string{"binary", "hex"}},
	}
	for _, tt := range tests {
		t.Run(tt.class.String(), func(t *testing.T) {
			for _, name := range tt.allowed {
				enc, err := EncodingFor(name)
				require.NoError(t, err)
				assert.NoError(t, tt.class.ValidateEncoding(enc), name)
			}
			for _, name := range tt.denied {
				enc, err := EncodingFor(name)
				require.NoError(t, err)
				err = tt.class.ValidateEncoding(enc)
				require.ErrorIs(t, err, ErrInvalidEncoding, name)

				var ee *EncodingError
				require.ErrorAs(t, err, &ee)
				assert.Equal(t, tt.class, ee.Class)
				assert.Equal(t, name, ee.Encoding)
				assert.Equal(t, tt.allowed, ee.Allowed)
				assert.Contains(t, ee.Error(), tt.class.String())
			}
		})
	}
}

func TestSignedNumericRejectsPackedEncodings(t *testing.T) {
	for _, enc := range []Encoding{BCD, LBCD, Binary, Hex} {
		err := ClassSignedNumeric.ValidateEncoding(enc)
		require.ErrorIs(t, err, ErrInvalidEncoding, enc.Name())
		assert.Contains(t, err.Error(), "allowed: ascii, ebcdic")
	}
}

func TestClassValidateEncodingNil(t *testing.T) {
	require.ErrorIs(t, ClassNumeric.ValidateEncoding(nil), ErrInvalidEncoding)
	require.ErrorIs(t, Class(42).ValidateEncoding(ASCII), ErrInvalidClass)
}

func TestClassCodec(t *testing.T) {
	enc, err := ClassNumeric.Codec(ASCII)
	require.NoError(t, err)
	assert.Equal(t, ASCII, enc)

	enc, err = ClassTrack.Codec(ASCII)
	require.NoError(t, err)
	assert.Equal(t, ASCII, enc)

	bcd, err := NewBCD(AlignRight, 0xF)
	require.NoError(t, err)
	enc, err = ClassTrack.Codec(bcd)
	require.NoError(t, err)
	require.IsType(t, TrackBCDEncoding{}, enc)
	track := enc.(TrackBCDEncoding)
	assert.Equal(t, AlignRight, track.Align)
	assert.Equal(t, byte(0xF), track.PadNibble)

	lbcd, err := NewLBCD(AlignRight, 0x0)
	require.NoError(t, err)
	enc, err = ClassTrack.Codec(lbcd)
	require.NoError(t, err)
	assert.Equal(t, TrackBCDEncoding{Align: AlignRight}, enc)

	enc, err = ClassTrack.Codec(TrackBCD)
	require.NoError(t, err)
	assert.Equal(t, TrackBCD, enc)

	enc, err = ClassTrack.Codec(EBCDICCP1047)
	require.NoError(t, err)
	assert.Equal(t, EBCDICCP1047, enc)

	enc, err = ClassNumeric.Codec(BCD)
	require.NoError(t, err)
	assert.Equal(t, BCD, enc)

	_, err = ClassSignedNumeric.Codec(BCD)
	require.ErrorIs(t, err, ErrInvalidEncoding)
}

func TestClassDefaults(t *testing.T) {
	tests := []struct {
		class   Class
		enc     string
		padding Padding
	}{
		{ClassNumeric, "ascii", Padding{Side: SideLeft, Char: '0'}},
		{ClassAlpha, "ascii", Padding{Side: SideRight, Char: ' '}},
		{ClassAlphanumeric, "ascii", Padding{Side: SideRight, Char: ' '}},
		{ClassBinary, "binary", Padding{}},
		{ClassHex, "ascii", Padding{}},
		{ClassSignedNumeric, "ascii", Padding{Side: SideLeft, Char: '0'}},
		{ClassTrack, "ascii", Padding{}},
	}
	for _, tt := range tests {
		t.Run(tt.class.String(), func(t *testing.T) {
			assert.Equal(t, tt.enc, tt.class.DefaultEncoding().Name())
			assert.Equal(t, tt.padding, tt.class.DefaultPadding())
		})
	}
	assert.Nil(t, Class(42).DefaultEncoding())
	assert.Equal(t, Padding{}, Class(42).DefaultPadding())
}

func TestClassNamesAndSymbols(t *testing.T) {
	tests := []struct {
		class  Class
		name   string
		symbol string
	}{
		{ClassNumeric, "numeric", "n"},
		{ClassAlpha, "alpha", "a"},
		{ClassAlphanumeric, "alphanumeric", "an"},
		{ClassBinary, "binary", "b"},
		{ClassHex, "hex", "h"},
		{ClassSignedNumeric, "signed_numeric", "x+n"},
		{ClassTrack, "track", "z"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.name, tt.class.String())
		assert.Equal(t, tt.symbol, tt.class.ISO())
		assert.True(t, tt.class.Valid())

		got, err := ClassFor(tt.name)
		require.NoError(t, err)
		assert.Equal(t, tt.class, got)
	}

	assert.Equal(t, "unknown", Class(0).String())
	assert.Empty(t, Class(0).ISO())
	assert.False(t, Class(0).Valid())
	assert.Len(t, Classes(), len(tests))

	_, err := ClassFor("decimal")
	require.ErrorIs(t, err, ErrInvalidClass)
}

func TestSignedNumericLengthCountsTheSign(t *testing.T) {
	// SPEC 4.2: fixed(13) signed_numeric is one sign plus twelve digits.
	const declared = 13

	value := []byte("C12345")
	padded, err := ClassSignedNumeric.Pad(value, declared, ClassSignedNumeric.DefaultPadding())
	require.NoError(t, err)
	require.Len(t, padded, declared)
	assert.Equal(t, "C000000012345", string(padded))
	assert.Len(t, padded[1:], declared-1)
	require.NoError(t, ClassSignedNumeric.Validate(padded))

	wire, err := ASCII.Encode(padded)
	require.NoError(t, err)
	assert.Len(t, wire, declared)

	back, err := ASCII.Decode(wire, declared)
	require.NoError(t, err)
	assert.Equal(t, padded, back)
	assert.Equal(t, value, ClassSignedNumeric.Unpad(back, ClassSignedNumeric.DefaultPadding()))
}

func TestSignedNumericRoundTripEBCDIC(t *testing.T) {
	tests := []struct {
		name  string
		value string
		wire  []byte
	}{
		{"credit", "C12", []byte{0xC3, 0xF1, 0xF2}},
		{"debit", "D99", []byte{0xC4, 0xF9, 0xF9}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, ClassSignedNumeric.Validate([]byte(tt.value)))
			require.NoError(t, ClassSignedNumeric.ValidateEncoding(EBCDIC))

			wire, err := EBCDIC.Encode([]byte(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.wire, wire)

			back, err := EBCDIC.Decode(wire, len(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.value, string(back))
			assert.NoError(t, ClassSignedNumeric.Validate(back))
		})
	}
}

func TestSignedNumericPadEdgeCases(t *testing.T) {
	p := ClassSignedNumeric.DefaultPadding()

	out, err := ClassSignedNumeric.Pad([]byte("C12"), 3, p)
	require.NoError(t, err)
	assert.Equal(t, "C12", string(out))

	_, err = ClassSignedNumeric.Pad([]byte("C12"), 2, p)
	require.ErrorIs(t, err, ErrLengthOverflow)

	_, err = ClassSignedNumeric.Pad([]byte("C12"), 0, p)
	require.ErrorIs(t, err, ErrLengthOverflow)

	out, err = ClassSignedNumeric.Pad(nil, 3, p)
	require.NoError(t, err)
	assert.Equal(t, "000", string(out))

	assert.Equal(t, "C12", string(ClassSignedNumeric.Unpad([]byte("C12"), p)))
	assert.Equal(t, "C", string(ClassSignedNumeric.Unpad([]byte("C000"), p)))
	assert.Empty(t, ClassSignedNumeric.Unpad(nil, p))

	// Right padding falls back to the generic rules.
	right := Padding{Side: SideRight, Char: '0'}
	out, err = ClassSignedNumeric.Pad([]byte("C12"), 5, right)
	require.NoError(t, err)
	assert.Equal(t, "C1200", string(out))
}
