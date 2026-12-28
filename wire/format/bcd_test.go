package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBCDRoundTripBothAlignments(t *testing.T) {
	tests := []struct {
		name   string
		align  Alignment
		digits string
		wire   []byte
	}{
		{"empty left", AlignLeft, "", []byte{}},
		{"empty right", AlignRight, "", []byte{}},
		{"even left", AlignLeft, "1234", []byte{0x12, 0x34}},
		{"even right", AlignRight, "1234", []byte{0x12, 0x34}},
		{"odd left spec example", AlignLeft, "123", []byte{0x01, 0x23}},
		{"odd right spec example", AlignRight, "123", []byte{0x12, 0x30}},
		{"single left", AlignLeft, "7", []byte{0x07}},
		{"single right", AlignRight, "7", []byte{0x70}},
		{"odd seven left", AlignLeft, "1234567", []byte{0x01, 0x23, 0x45, 0x67}},
		{"odd seven right", AlignRight, "1234567", []byte{0x12, 0x34, 0x56, 0x70}},
		{"twelve digits", AlignLeft, "000000012345", []byte{0x00, 0x00, 0x00, 0x01, 0x23, 0x45}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enc, err := NewBCD(tt.align, 0x0)
			require.NoError(t, err)

			wire, err := enc.Encode([]byte(tt.digits))
			require.NoError(t, err)
			assert.Equal(t, tt.wire, wire)
			assert.Len(t, wire, enc.EncodedLen(len(tt.digits)))

			back, err := enc.Decode(wire, len(tt.digits))
			require.NoError(t, err)
			assert.Equal(t, tt.digits, string(back))
		})
	}
}

func TestBCDCustomPadNibble(t *testing.T) {
	enc, err := NewBCD(AlignLeft, 0xF)
	require.NoError(t, err)
	wire, err := enc.Encode([]byte("123"))
	require.NoError(t, err)
	assert.Equal(t, []byte{0xF1, 0x23}, wire)

	back, err := enc.Decode(wire, 3)
	require.NoError(t, err)
	assert.Equal(t, "123", string(back))

	right, err := NewBCD(AlignRight, 0xF)
	require.NoError(t, err)
	wire, err = right.Encode([]byte("123"))
	require.NoError(t, err)
	assert.Equal(t, []byte{0x12, 0x3F}, wire)
}

func TestBCDDecodeIgnoresPadNibbleValue(t *testing.T) {
	back, err := BCD.Decode([]byte{0xF1, 0x23}, 3)
	require.NoError(t, err)
	assert.Equal(t, "123", string(back))

	right, err := NewBCD(AlignRight, 0x0)
	require.NoError(t, err)
	back, err = right.Decode([]byte{0x12, 0x3C}, 3)
	require.NoError(t, err)
	assert.Equal(t, "123", string(back))
}

func TestBCDDecodeNormalisesThenStaysStable(t *testing.T) {
	first, err := BCD.Decode([]byte{0xF1, 0x23}, 3)
	require.NoError(t, err)
	normalised, err := BCD.Encode(first)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x01, 0x23}, normalised)

	second, err := BCD.Decode(normalised, 3)
	require.NoError(t, err)
	again, err := BCD.Encode(second)
	require.NoError(t, err)
	assert.Equal(t, normalised, again)
}

func TestBCDRejectsNonDigits(t *testing.T) {
	_, err := BCD.Encode([]byte("12A4"))
	require.ErrorIs(t, err, ErrInvalidDigit)

	var ce *ContentError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, 2, ce.Index)
	assert.Equal(t, byte('A'), ce.Byte)

	_, err = BCD.Decode([]byte{0x1A}, 2)
	require.ErrorIs(t, err, ErrInvalidDigit)
}

func TestBCDDecodeTruncated(t *testing.T) {
	_, err := BCD.Decode([]byte{0x12}, 5)
	require.ErrorIs(t, err, ErrTruncated)
	_, err = BCD.Decode(nil, -1)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestBCDMetadata(t *testing.T) {
	assert.Equal(t, "bcd", BCD.Name())
	assert.Equal(t, UnitDigit, BCD.LengthUnit())
	assert.Equal(t, AlignLeft, BCD.Align)
	assert.Equal(t, byte(0x0), BCD.PadNibble)

	for digits, want := range map[int]int{0: 0, 1: 1, 2: 1, 3: 2, 4: 2, 7: 4, 12: 6} {
		assert.Equal(t, want, BCD.EncodedLen(digits), "digits %d", digits)
	}
	assert.Negative(t, BCD.EncodedLen(-2))
}

func TestNewBCDValidation(t *testing.T) {
	_, err := NewBCD(AlignLeft, 0x10)
	require.ErrorIs(t, err, ErrInvalidPad)

	_, err = NewBCD(Alignment(7), 0x0)
	require.ErrorIs(t, err, ErrInvalidEncoding)

	_, err = NewLBCD(AlignLeft, 0xFF)
	require.ErrorIs(t, err, ErrInvalidPad)

	_, err = NewTrackBCD(Alignment(7), 0x0)
	require.ErrorIs(t, err, ErrInvalidEncoding)
}

func TestBCDRejectsOutOfRangePadNibbleOnEncode(t *testing.T) {
	enc := BCDEncoding{Align: AlignLeft, PadNibble: 0x20}
	_, err := enc.Encode([]byte("123"))
	require.ErrorIs(t, err, ErrInvalidPad)
}

func TestLBCDMatchesBCDByteForByte(t *testing.T) {
	assert.Equal(t, "lbcd", LBCD.Name())
	assert.Equal(t, UnitDigit, LBCD.LengthUnit())

	for _, digits := range []string{"", "1", "12", "12345", "9876543"} {
		want, err := BCD.Encode([]byte(digits))
		require.NoError(t, err)
		got, err := LBCD.Encode([]byte(digits))
		require.NoError(t, err)
		assert.Equal(t, want, got, "digits %q", digits)
		assert.Equal(t, BCD.EncodedLen(len(digits)), LBCD.EncodedLen(len(digits)))

		back, err := LBCD.Decode(got, len(digits))
		require.NoError(t, err)
		assert.Equal(t, digits, string(back))
	}
}

func TestLBCDPayloadOccupiesCeilDigitsOverTwo(t *testing.T) {
	for digits := range 40 {
		value := make([]byte, digits)
		for i := range value {
			value[i] = '0' + byte(i%10)
		}
		wire, err := LBCD.Encode(value)
		require.NoError(t, err)
		assert.Len(t, wire, (digits+1)/2, "digit count %d", digits)
	}
}

func TestPackUnpackBCD(t *testing.T) {
	packed, err := PackBCD([]byte{0x1, 0x2, 0x3, 0x4})
	require.NoError(t, err)
	assert.Equal(t, []byte{0x12, 0x34}, packed)
	assert.Equal(t, []byte{0x1, 0x2, 0x3, 0x4}, UnpackBCD(packed))

	_, err = PackBCD([]byte{0x1, 0x2, 0x3})
	require.ErrorIs(t, err, ErrInvalidLength)

	_, err = PackBCD([]byte{0x1, 0x10})
	require.ErrorIs(t, err, ErrInvalidDigit)

	_, err = PackBCD([]byte{0x10, 0x1})
	require.ErrorIs(t, err, ErrInvalidDigit)

	assert.Empty(t, UnpackBCD(nil))
}

func TestAlignNibbles(t *testing.T) {
	assert.Equal(t, []byte{0x1, 0x2}, AlignNibbles([]byte{0x1, 0x2}, AlignLeft, 0x0))
	assert.Equal(t, []byte{0x0, 0x1}, AlignNibbles([]byte{0x1}, AlignLeft, 0x0))
	assert.Equal(t, []byte{0x1, 0x0}, AlignNibbles([]byte{0x1}, AlignRight, 0x0))
	assert.Equal(t, []byte{0xF, 0x1}, AlignNibbles([]byte{0x1}, AlignLeft, 0xF))
	assert.Equal(t, []byte{0x1, 0xF}, AlignNibbles([]byte{0x1}, AlignRight, 0xFF))
}

func TestTrimNibbles(t *testing.T) {
	out, err := TrimNibbles([]byte{0x0, 0x1, 0x2, 0x3}, 4, AlignLeft)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x0, 0x1, 0x2, 0x3}, out)

	out, err = TrimNibbles([]byte{0x0, 0x1, 0x2}, 2, AlignLeft)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x1, 0x2}, out)

	out, err = TrimNibbles([]byte{0x1, 0x2, 0x0}, 2, AlignRight)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x1, 0x2}, out)

	_, err = TrimNibbles([]byte{0x1}, 3, AlignLeft)
	require.ErrorIs(t, err, ErrInvalidLength)

	_, err = TrimNibbles([]byte{0x1, 0x2, 0x3, 0x4}, 1, AlignLeft)
	require.ErrorIs(t, err, ErrInvalidLength)

	_, err = TrimNibbles([]byte{0x1}, -1, AlignLeft)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestAlignmentString(t *testing.T) {
	assert.Equal(t, "left", AlignLeft.String())
	assert.Equal(t, "right", AlignRight.String())
	assert.Equal(t, "unknown", Alignment(9).String())
}
