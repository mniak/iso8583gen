package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPadLeftAndRight(t *testing.T) {
	tests := []struct {
		name  string
		value string
		n     int
		pad   byte
		left  string
		right string
	}{
		{"grow", "12", 6, '0', "000012", "120000"},
		{"exact", "123456", 6, '0', "123456", "123456"},
		{"empty", "", 3, ' ', "   ", "   "},
		{"zero target", "", 0, '0', "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			left, err := PadLeft([]byte(tt.value), tt.n, tt.pad)
			require.NoError(t, err)
			assert.Equal(t, tt.left, string(left))

			right, err := PadRight([]byte(tt.value), tt.n, tt.pad)
			require.NoError(t, err)
			assert.Equal(t, tt.right, string(right))
		})
	}
}

func TestPadRejectsOverflowAndNegative(t *testing.T) {
	_, err := PadLeft([]byte("1234"), 3, '0')
	require.ErrorIs(t, err, ErrLengthOverflow)

	var le *LengthError
	require.ErrorAs(t, err, &le)
	assert.Equal(t, 4, le.Length)
	assert.Equal(t, 3, le.Max)

	_, err = PadRight([]byte("1234"), 3, '0')
	require.ErrorIs(t, err, ErrLengthOverflow)

	_, err = PadLeft([]byte("1"), -1, '0')
	require.ErrorIs(t, err, ErrInvalidLength)
	_, err = PadRight([]byte("1"), -1, '0')
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestUnpad(t *testing.T) {
	tests := []struct {
		name  string
		value string
		pad   byte
		left  string
		right string
	}{
		{"leading zeros", "000012", '0', "12", "000012"},
		{"trailing spaces", "AB    ", ' ', "AB    ", "AB"},
		{"all pad", "0000", '0', "", ""},
		{"none", "12", '0', "12", "12"},
		{"empty", "", '0', "", ""},
		{"inner pad kept", "1002", '0', "1002", "1002"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.left, string(UnpadLeft([]byte(tt.value), tt.pad)))
			assert.Equal(t, tt.right, string(UnpadRight([]byte(tt.value), tt.pad)))
		})
	}
}

func TestPaddingApplyAndStrip(t *testing.T) {
	tests := []struct {
		name    string
		padding Padding
		value   string
		n       int
		want    string
	}{
		{"numeric default", ClassNumeric.DefaultPadding(), "12", 6, "000012"},
		{"alpha default", ClassAlpha.DefaultPadding(), "AB", 5, "AB   "},
		{"alphanumeric default", ClassAlphanumeric.DefaultPadding(), "A", 3, "A  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := tt.padding.Apply([]byte(tt.value), tt.n)
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(out))
			assert.Equal(t, tt.value, string(tt.padding.Strip(out)))
		})
	}
}

func TestPaddingNoneRequiresExactLength(t *testing.T) {
	var p Padding
	out, err := p.Apply([]byte("12"), 2)
	require.NoError(t, err)
	assert.Equal(t, "12", string(out))

	_, err = p.Apply([]byte("12"), 4)
	require.ErrorIs(t, err, ErrInvalidLength)

	_, err = p.Apply([]byte("12345"), 4)
	require.ErrorIs(t, err, ErrLengthOverflow)

	assert.Equal(t, "0012", string(p.Strip([]byte("0012"))))
}

func TestPaddingApplyRejectsUnknownSide(t *testing.T) {
	p := Padding{Side: Side(9), Char: '0'}
	_, err := p.Apply([]byte("1"), 3)
	require.ErrorIs(t, err, ErrInvalidLength)
	assert.Equal(t, "1", string(p.Strip([]byte("1"))))
}

func TestSideString(t *testing.T) {
	assert.Equal(t, "none", SideNone.String())
	assert.Equal(t, "left", SideLeft.String())
	assert.Equal(t, "right", SideRight.String())
	assert.Equal(t, "unknown", Side(9).String())
}

func TestClassPadDelegatesForNonSignedClasses(t *testing.T) {
	out, err := ClassNumeric.Pad([]byte("7"), 4, ClassNumeric.DefaultPadding())
	require.NoError(t, err)
	assert.Equal(t, "0007", string(out))
	assert.Equal(t, "7", string(ClassNumeric.Unpad(out, ClassNumeric.DefaultPadding())))

	out, err = ClassAlphanumeric.Pad([]byte("hi"), 5, ClassAlphanumeric.DefaultPadding())
	require.NoError(t, err)
	assert.Equal(t, "hi   ", string(out))
	assert.Equal(t, "hi", string(ClassAlphanumeric.Unpad(out, ClassAlphanumeric.DefaultPadding())))
}

func TestBCDPaddingIsNibbleAlignment(t *testing.T) {
	// SPEC 4.2.1: on a bcd encoding, pad selects nibble alignment and the
	// value is first character-padded per the content-class default.
	padded, err := ClassNumeric.Pad([]byte("123"), 7, ClassNumeric.DefaultPadding())
	require.NoError(t, err)
	assert.Equal(t, "0000123", string(padded))

	left, err := NewBCD(AlignLeft, 0x0)
	require.NoError(t, err)
	wire, err := left.Encode(padded)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x00, 0x00, 0x01, 0x23}, wire)

	right, err := NewBCD(AlignRight, 0x0)
	require.NoError(t, err)
	wire, err = right.Encode(padded)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x00, 0x00, 0x12, 0x30}, wire)
}
