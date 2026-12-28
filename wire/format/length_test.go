package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFixedLength(t *testing.T) {
	f := Fixed(6)
	assert.Equal(t, "fixed", f.Name())
	assert.Equal(t, 6, f.MaxUnits())

	prefix, err := f.Encode(6)
	require.NoError(t, err)
	assert.Empty(t, prefix)

	units, consumed, err := f.Decode([]byte("whatever"))
	require.NoError(t, err)
	assert.Equal(t, 6, units)
	assert.Equal(t, 0, consumed)

	_, err = f.Encode(5)
	require.ErrorIs(t, err, ErrInvalidLength)
	_, err = f.Encode(7)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestFixedLengthRejectsNonPositive(t *testing.T) {
	for _, n := range []int{0, -1} {
		f := Fixed(n)
		_, err := f.Encode(n)
		require.ErrorIs(t, err, ErrInvalidLength)
		_, _, err = f.Decode(nil)
		require.ErrorIs(t, err, ErrInvalidLength)
	}
}

func TestVarLenPrefixWidths(t *testing.T) {
	tests := []struct {
		name     string
		digits   int
		max      int
		encoding Encoding
		want     int
	}{
		{"lvar ascii", LVAR, 9, ASCII, 1},
		{"llvar ascii", LLVAR, 99, ASCII, 2},
		{"lllvar ascii", LLLVAR, 999, ASCII, 3},
		{"llllvar ascii", LLLLVAR, 9999, ASCII, 4},
		{"lvar ebcdic", LVAR, 9, EBCDIC, 1},
		{"llllvar ebcdic", LLLLVAR, 9999, EBCDIC, 4},
		{"lvar bcd", LVAR, 9, BCD, 1},
		{"llvar bcd", LLVAR, 99, BCD, 1},
		{"lllvar bcd", LLLVAR, 999, BCD, 2},
		{"llllvar bcd", LLLLVAR, 9999, BCD, 2},
		{"llvar lbcd", LLVAR, 99, LBCD, 1},
		{"lllvar lbcd", LLLVAR, 999, LBCD, 2},
		{"lvar binary", LVAR, 9, Binary, 1},
		{"llvar binary", LLVAR, 99, Binary, 1},
		{"lllvar binary", LLLVAR, 999, Binary, 2},
		{"llllvar binary", LLLLVAR, 9999, Binary, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := VarLen(tt.digits, tt.max, tt.encoding)
			require.NoError(t, err)
			assert.Equal(t, tt.want, v.PrefixLen())

			prefix, err := v.Encode(tt.max)
			require.NoError(t, err)
			assert.Len(t, prefix, tt.want)

			units, consumed, err := v.Decode(prefix)
			require.NoError(t, err)
			assert.Equal(t, tt.max, units)
			assert.Equal(t, tt.want, consumed)
		})
	}
}

func TestVarLenPrefixBytes(t *testing.T) {
	tests := []struct {
		name     string
		digits   int
		max      int
		encoding Encoding
		units    int
		prefix   []byte
	}{
		{"lvar ascii", LVAR, 9, ASCII, 5, []byte("5")},
		{"llvar ascii", LLVAR, 19, ASCII, 16, []byte("16")},
		{"lllvar ascii", LLLVAR, 999, ASCII, 7, []byte("007")},
		{"llllvar ascii", LLLLVAR, 9999, ASCII, 1234, []byte("1234")},
		{"llvar ebcdic", LLVAR, 19, EBCDIC, 16, []byte{0xF1, 0xF6}},
		{"lllvar ebcdic", LLLVAR, 999, EBCDIC, 7, []byte{0xF0, 0xF0, 0xF7}},
		{"lvar bcd", LVAR, 9, BCD, 5, []byte{0x05}},
		{"llvar bcd", LLVAR, 99, BCD, 16, []byte{0x16}},
		{"lllvar bcd", LLLVAR, 999, BCD, 7, []byte{0x00, 0x07}},
		{"llllvar bcd", LLLLVAR, 9999, BCD, 1234, []byte{0x12, 0x34}},
		{"llvar binary", LLVAR, 99, Binary, 16, []byte{0x10}},
		{"lllvar binary", LLLVAR, 999, Binary, 300, []byte{0x01, 0x2C}},
		{"llllvar binary", LLLLVAR, 9999, Binary, 9999, []byte{0x27, 0x0F}},
		{"zero length", LLVAR, 99, ASCII, 0, []byte("00")},
		{"zero length bcd", LLVAR, 99, BCD, 0, []byte{0x00}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := VarLen(tt.digits, tt.max, tt.encoding)
			require.NoError(t, err)

			prefix, err := v.Encode(tt.units)
			require.NoError(t, err)
			assert.Equal(t, tt.prefix, prefix)

			units, consumed, err := v.Decode(append(prefix, 0xAA, 0xBB))
			require.NoError(t, err)
			assert.Equal(t, tt.units, units)
			assert.Equal(t, len(tt.prefix), consumed)
		})
	}
}

func TestVarLenNames(t *testing.T) {
	tests := map[int]string{LVAR: "lvar", LLVAR: "llvar", LLLVAR: "lllvar", LLLLVAR: "llllvar"}
	for digits, name := range tests {
		v, err := VarLen(digits, 9, ASCII)
		require.NoError(t, err)
		assert.Equal(t, name, v.Name())
		assert.Equal(t, 9, v.MaxUnits())
	}
	assert.Equal(t, "var", VarLength{}.Name())
	assert.Equal(t, 0, VarLength{}.PrefixLen())
}

func TestVarLenConstructorValidation(t *testing.T) {
	tests := []struct {
		name     string
		digits   int
		max      int
		encoding Encoding
		err      error
	}{
		{"digits zero", 0, 5, ASCII, ErrInvalidLength},
		{"digits five", 5, 5, ASCII, ErrInvalidLength},
		{"max zero", LLVAR, 0, ASCII, ErrInvalidLength},
		{"max negative", LLVAR, -1, ASCII, ErrInvalidLength},
		{"lvar max ten", LVAR, 10, ASCII, ErrInvalidLength},
		{"llvar max hundred", LLVAR, 100, ASCII, ErrInvalidLength},
		{"lllvar max thousand", LLLVAR, 1000, ASCII, ErrInvalidLength},
		{"llllvar max ten thousand", LLLLVAR, 10000, ASCII, ErrInvalidLength},
		{"hex prefix", LLVAR, 99, Hex, ErrInvalidEncoding},
		{"nil prefix", LLVAR, 99, nil, ErrInvalidEncoding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := VarLen(tt.digits, tt.max, tt.encoding)
			require.ErrorIs(t, err, tt.err)
		})
	}

	for _, digits := range []int{LVAR, LLVAR, LLLVAR, LLLLVAR} {
		_, err := VarLen(digits, pow10(digits)-1, ASCII)
		require.NoError(t, err)
	}
}

func TestVarLenRejectsPrefixOverMax(t *testing.T) {
	tests := []struct {
		name     string
		digits   int
		max      int
		encoding Encoding
		data     []byte
		length   int
	}{
		{"ascii llvar", LLVAR, 19, ASCII, []byte("37payload"), 37},
		{"ebcdic llvar", LLVAR, 19, EBCDIC, []byte{0xF3, 0xF7}, 37},
		{"bcd llvar", LLVAR, 19, BCD, []byte{0x37}, 37},
		{"binary llvar", LLVAR, 19, Binary, []byte{0x25}, 37},
		{"ascii lvar", LVAR, 4, ASCII, []byte("9xxxxxxxxx"), 9},
		{"ascii lllvar", LLLVAR, 200, ASCII, []byte("999"), 999},
		{"binary lllvar", LLLVAR, 200, Binary, []byte{0x03, 0xE7}, 999},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := VarLen(tt.digits, tt.max, tt.encoding)
			require.NoError(t, err)

			_, _, err = v.Decode(tt.data)
			require.ErrorIs(t, err, ErrLengthOverflow)

			var le *LengthError
			require.ErrorAs(t, err, &le)
			assert.Equal(t, tt.length, le.Length, "offending length must be reported")
			assert.Equal(t, tt.max, le.Max)
			assert.Contains(t, le.Error(), "maximum")
		})
	}
}

func TestVarLenEncodeRejectsOverMax(t *testing.T) {
	v, err := VarLen(LLVAR, 19, ASCII)
	require.NoError(t, err)

	_, err = v.Encode(20)
	require.ErrorIs(t, err, ErrLengthOverflow)

	var le *LengthError
	require.ErrorAs(t, err, &le)
	assert.Equal(t, 20, le.Length)
	assert.Equal(t, 19, le.Max)

	_, err = v.Encode(-1)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestVarLenRejectsTruncatedPrefix(t *testing.T) {
	v, err := VarLen(LLLVAR, 999, ASCII)
	require.NoError(t, err)

	_, _, err = v.Decode([]byte("01"))
	require.ErrorIs(t, err, ErrTruncated)

	bcd, err := VarLen(LLLVAR, 999, BCD)
	require.NoError(t, err)
	_, _, err = bcd.Decode([]byte{0x00})
	require.ErrorIs(t, err, ErrTruncated)
}

func TestVarLenRejectsNonNumericPrefix(t *testing.T) {
	tests := []struct {
		name     string
		encoding Encoding
		data     []byte
	}{
		{"ascii letters", ASCII, []byte("1A")},
		{"ascii spaces", ASCII, []byte("  ")},
		{"ebcdic letters", EBCDIC, []byte{0xF1, 0xC1}},
		{"bcd nibble a", BCD, []byte{0x1A}},
		{"bcd nibble f", BCD, []byte{0xF1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := VarLen(LLVAR, 99, tt.encoding)
			require.NoError(t, err)

			_, _, err = v.Decode(tt.data)
			require.ErrorIs(t, err, ErrInvalidDigit)
		})
	}
}

func TestVarLenRejectsBrokenConfiguration(t *testing.T) {
	tests := []VarLength{
		{Digits: 0, Max: 9, Encoding: ASCII},
		{Digits: 9, Max: 9, Encoding: ASCII},
		{Digits: LLVAR, Max: 0, Encoding: ASCII},
		{Digits: LLVAR, Max: 500, Encoding: ASCII},
		{Digits: LLVAR, Max: 99, Encoding: nil},
		{Digits: LLVAR, Max: 99, Encoding: Hex},
	}
	for _, v := range tests {
		_, err := v.Encode(1)
		require.Error(t, err)
		_, _, err = v.Decode([]byte("01"))
		require.Error(t, err)
	}
}

func TestFrameAndUnframe(t *testing.T) {
	tests := []struct {
		name   string
		length Length
		enc    Encoding
		value  string
		framed []byte
	}{
		{"fixed ascii", Fixed(4), ASCII, "1234", []byte("1234")},
		{"llvar ascii", mustVarLen(t, LLVAR, 19, ASCII), ASCII, "4111111111", []byte("104111111111")},
		{"lllvar ascii binary payload", mustVarLen(t, LLLVAR, 999, ASCII), Binary, "\x00\xff", []byte("002\x00\xff")},
		{"llvar bcd prefix bcd payload", mustVarLen(t, LLVAR, 19, BCD), BCD, "12345", []byte{0x05, 0x01, 0x23, 0x45}},
		{"llvar ascii hex payload", mustVarLen(t, LLVAR, 19, ASCII), Hex, "\xde\xad", []byte("02DEAD")},
		{"lvar ascii empty", mustVarLen(t, LVAR, 9, ASCII), ASCII, "", []byte("0")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			framed, err := Frame(tt.length, tt.enc, []byte(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.framed, framed)

			payload, units, consumed, err := Unframe(tt.length, tt.enc, append(framed, 0x99))
			require.NoError(t, err)
			assert.Equal(t, len(tt.value), units)
			assert.Equal(t, len(tt.framed), consumed)

			back, err := tt.enc.Decode(payload, units)
			require.NoError(t, err)
			assert.Equal(t, tt.value, string(back))
		})
	}
}

func TestUnframeDoesNotAllocateFromPrefix(t *testing.T) {
	v := mustVarLen(t, LLLVAR, 999, ASCII)
	data := []byte("999short")

	_, _, _, err := Unframe(v, Binary, data)
	require.ErrorIs(t, err, ErrTruncated)

	var le *LengthError
	require.ErrorAs(t, err, &le)
	assert.Equal(t, 999, le.Length)
	assert.Equal(t, 5, le.Available)
}

func TestUnframeRejectsPayloadLongerThanInput(t *testing.T) {
	v := mustVarLen(t, LLVAR, 99, ASCII)
	_, _, _, err := Unframe(v, Hex, []byte("04DEAD"))
	require.ErrorIs(t, err, ErrTruncated)

	payload, units, consumed, err := Unframe(v, Hex, []byte("02DEAD"))
	require.NoError(t, err)
	assert.Equal(t, "DEAD", string(payload))
	assert.Equal(t, 2, units)
	assert.Equal(t, 6, consumed)
}

func TestFrameAndUnframeRejectNilEncoding(t *testing.T) {
	_, err := Frame(Fixed(2), nil, []byte("ab"))
	require.ErrorIs(t, err, ErrInvalidEncoding)

	_, _, _, err = Unframe(Fixed(2), nil, []byte("ab"))
	require.ErrorIs(t, err, ErrInvalidEncoding)
}

func TestFramePropagatesErrors(t *testing.T) {
	v := mustVarLen(t, LLVAR, 4, ASCII)
	_, err := Frame(v, ASCII, []byte("12345"))
	require.ErrorIs(t, err, ErrLengthOverflow)

	_, err = Frame(Fixed(2), ASCII, []byte{0x80, 0x81})
	require.ErrorIs(t, err, ErrInvalidCharacter)
}

func TestUnframeNegativeUnits(t *testing.T) {
	_, _, _, err := Unframe(Fixed(-1), Binary, []byte("ab"))
	require.ErrorIs(t, err, ErrInvalidLength)
}

// negativeLength is a hostile Length implementation that states a negative unit
// count, which Unframe must refuse rather than turn into a slice bound.
type negativeLength struct{}

func (negativeLength) Name() string                    { return "negative" }
func (negativeLength) MaxUnits() int                   { return -1 }
func (negativeLength) Encode(int) ([]byte, error)      { return nil, nil }
func (negativeLength) Decode([]byte) (int, int, error) { return -8, 0, nil }

func TestUnframeRejectsNegativeUnitCountFromLength(t *testing.T) {
	_, _, _, err := Unframe(negativeLength{}, Binary, []byte("abcd"))
	require.ErrorIs(t, err, ErrInvalidLength)

	var le *LengthError
	require.ErrorAs(t, err, &le)
	assert.Equal(t, -8, le.Length)
}

func TestVarLenPrefixLenRejectsUnusableEncoding(t *testing.T) {
	assert.Equal(t, 0, VarLength{Digits: LLVAR, Max: 99, Encoding: Hex}.PrefixLen())
	assert.Equal(t, 0, VarLength{Digits: LLVAR, Max: 99}.PrefixLen())
	assert.Equal(t, 0, VarLength{Digits: 9, Max: 99, Encoding: ASCII}.PrefixLen())
}

func mustVarLen(t *testing.T, digits, max int, enc Encoding) VarLength {
	t.Helper()
	v, err := VarLen(digits, max, enc)
	require.NoError(t, err)
	return v
}

func TestPrefixDigitConstants(t *testing.T) {
	assert.Equal(t, 1, LVAR)
	assert.Equal(t, 2, LLVAR)
	assert.Equal(t, 3, LLLVAR)
	assert.Equal(t, 4, LLLLVAR)
	assert.Equal(t, LLLLVAR, MaxPrefixDigits)
}
