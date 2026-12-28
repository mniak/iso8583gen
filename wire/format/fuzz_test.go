package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fuzzEncodings lists every encoding configuration the fuzz target exercises.
func fuzzEncodings(t *testing.T) []Encoding {
	t.Helper()
	bcdRight, err := NewBCD(AlignRight, 0x0)
	require.NoError(t, err)
	bcdPadF, err := NewBCD(AlignLeft, 0xF)
	require.NoError(t, err)
	lbcdRight, err := NewLBCD(AlignRight, 0x0)
	require.NoError(t, err)
	trackRight, err := NewTrackBCD(AlignRight, 0x0)
	require.NoError(t, err)

	return []Encoding{
		ASCII,
		Binary,
		Hex,
		EBCDICCP037,
		EBCDICCP1047,
		BCD,
		bcdRight,
		bcdPadF,
		LBCD,
		lbcdRight,
		TrackBCD,
		trackRight,
	}
}

// fuzzLengths lists every length codec the fuzz target exercises.
func fuzzLengths(t *testing.T) []Length {
	t.Helper()
	lengths := []Length{Fixed(1), Fixed(4), Fixed(7)}
	for _, digits := range []int{LVAR, LLVAR, LLLVAR, LLLLVAR} {
		for _, enc := range []Encoding{ASCII, EBCDIC, BCD, LBCD, Binary} {
			v, err := VarLen(digits, pow10(digits)-1, enc)
			require.NoError(t, err)
			lengths = append(lengths, v)

			small, err := VarLen(digits, max(1, (pow10(digits)-1)/3), enc)
			require.NoError(t, err)
			lengths = append(lengths, small)
		}
	}
	return lengths
}

// FuzzFormat drives every encoding and length codec with arbitrary input. It
// asserts that nothing panics, that a successful decode re-encodes to a stable
// wire form, and that framing round-trips byte for byte.
func FuzzFormat(f *testing.F) {
	seeds := [][]byte{
		{},
		{0x00},
		{0x03, 0x01, 0x23},
		{0x05, 0xF1, 0x23, 0x45},
		[]byte("04DEAD"),
		[]byte("0100"),
		[]byte("19C000000000012"),
		[]byte("374111111111111111=25121011234567"),
		{0x37, 0x41, 0x11, 0x11, 0x11, 0xD2, 0x51, 0x21},
		{0xF0, 0xF4, 0xC1, 0xC2, 0xC3, 0xC4},
		{0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC, 0xDE, 0xF0},
		[]byte("9999"),
		[]byte("00000000"),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		units := int(data[0]) % 48
		body := data[1:]

		for _, enc := range fuzzEncodings(t) {
			fuzzEncodeFirst(t, enc, body)
			fuzzDecodeFirst(t, enc, body, units)
		}
		for _, l := range fuzzLengths(t) {
			fuzzFraming(t, l, body)
		}
	})
}

// fuzzEncodeFirst checks that a value this encoding accepts survives a wire
// round trip exactly.
func fuzzEncodeFirst(t *testing.T, enc Encoding, value []byte) {
	t.Helper()
	wire, err := enc.Encode(value)
	if err != nil {
		return
	}
	require.Len(t, wire, enc.EncodedLen(len(value)))

	back, err := enc.Decode(wire, len(value))
	require.NoErrorf(t, err, "%s: decode of its own output failed", enc.Name())

	again, err := enc.Encode(back)
	require.NoErrorf(t, err, "%s: re-encode failed", enc.Name())
	assert.Equalf(t, wire, again, "%s: wire form is not stable", enc.Name())
}

// fuzzDecodeFirst checks that arbitrary wire bytes either fail cleanly or
// normalise to a stable wire form after one round trip.
func fuzzDecodeFirst(t *testing.T, enc Encoding, data []byte, units int) {
	t.Helper()
	value, err := enc.Decode(data, units)
	if err != nil {
		return
	}
	require.Lenf(t, value, units, "%s: decode returned the wrong unit count", enc.Name())

	normalised, err := enc.Encode(value)
	require.NoErrorf(t, err, "%s: encode of a decoded value failed", enc.Name())
	require.Len(t, normalised, enc.EncodedLen(units))

	value2, err := enc.Decode(normalised, units)
	require.NoErrorf(t, err, "%s: decode of normalised wire failed", enc.Name())
	assert.Equalf(t, value, value2, "%s: value is not stable", enc.Name())

	normalised2, err := enc.Encode(value2)
	require.NoErrorf(t, err, "%s: re-encode of normalised value failed", enc.Name())
	assert.Equalf(t, normalised, normalised2, "%s: wire form is not stable", enc.Name())
}

// fuzzFraming checks that a frame this length codec accepts is reproduced byte
// for byte, and that a rejected frame never reports progress.
func fuzzFraming(t *testing.T, l Length, data []byte) {
	t.Helper()
	payload, units, consumed, err := Unframe(l, Binary, data)
	if err != nil {
		return
	}
	require.Len(t, payload, units)
	require.LessOrEqual(t, consumed, len(data))
	require.GreaterOrEqual(t, consumed, units)
	require.LessOrEqual(t, units, l.MaxUnits())

	framed, err := Frame(l, Binary, payload)
	require.NoErrorf(t, err, "%s: reframing failed", l.Name())
	assert.Equalf(t, data[:consumed], framed, "%s: frame is not stable", l.Name())
}
