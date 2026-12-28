package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ebcdicCodepages lists every code page the package ships, so the exhaustive
// tests below cover all of them.
func ebcdicCodepages() []struct {
	page Codepage
	enc  EBCDICEncoding
} {
	return []struct {
		page Codepage
		enc  EBCDICEncoding
	}{
		{CP037, EBCDICCP037},
		{CP1047, EBCDICCP1047},
	}
}

func TestEBCDICTablesAreBijectiveForEveryByte(t *testing.T) {
	for _, cp := range ebcdicCodepages() {
		t.Run(string(cp.page), func(t *testing.T) {
			var seen [256]bool
			for i := range 256 {
				b := byte(i)

				wire, err := cp.enc.Encode([]byte{b})
				require.NoError(t, err)
				require.Len(t, wire, 1)
				assert.False(t, seen[wire[0]],
					"native 0x%02X maps to already used wire byte 0x%02X", b, wire[0])
				seen[wire[0]] = true

				back, err := cp.enc.Decode(wire, 1)
				require.NoError(t, err)
				require.Len(t, back, 1)
				assert.Equal(t, b, back[0],
					"native 0x%02X did not survive the round trip", b)
			}
			for i := range 256 {
				assert.True(t, seen[i], "wire byte 0x%02X is unreachable", i)
			}
		})
	}
}

func TestEBCDICDecodeEncodeIsExactForEveryByte(t *testing.T) {
	for _, cp := range ebcdicCodepages() {
		t.Run(string(cp.page), func(t *testing.T) {
			var seen [256]bool
			for i := range 256 {
				b := byte(i)

				native, err := cp.enc.Decode([]byte{b}, 1)
				require.NoError(t, err)
				assert.False(t, seen[native[0]],
					"wire 0x%02X maps to already used native byte 0x%02X", b, native[0])
				seen[native[0]] = true

				wire, err := cp.enc.Encode(native)
				require.NoError(t, err)
				assert.Equal(t, b, wire[0],
					"wire 0x%02X did not survive the round trip", b)
			}
		})
	}
}

func TestEBCDICKnownCodepoints(t *testing.T) {
	tests := []struct {
		name   string
		enc    EBCDICEncoding
		native string
		wire   []byte
	}{
		{"cp037 digits", EBCDICCP037, "0100", []byte{0xF0, 0xF1, 0xF0, 0xF0}},
		{"cp037 letters", EBCDICCP037, "ABC", []byte{0xC1, 0xC2, 0xC3}},
		{"cp037 space", EBCDICCP037, " ", []byte{0x40}},
		{"cp037 caret", EBCDICCP037, "^", []byte{0xB0}},
		{"cp037 brackets", EBCDICCP037, "[]", []byte{0xBA, 0xBB}},
		{"cp1047 digits", EBCDICCP1047, "0100", []byte{0xF0, 0xF1, 0xF0, 0xF0}},
		{"cp1047 letters", EBCDICCP1047, "ABC", []byte{0xC1, 0xC2, 0xC3}},
		{"cp1047 caret", EBCDICCP1047, "^", []byte{0x5F}},
		{"cp1047 brackets", EBCDICCP1047, "[]", []byte{0xAD, 0xBD}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wire, err := tt.enc.Encode([]byte(tt.native))
			require.NoError(t, err)
			assert.Equal(t, tt.wire, wire)

			back, err := tt.enc.Decode(tt.wire, len(tt.native))
			require.NoError(t, err)
			assert.Equal(t, tt.native, string(back))
		})
	}
}

func TestEBCDICCodepagesDifferInSixPositions(t *testing.T) {
	diff := 0
	for i := range 256 {
		a, err := EBCDICCP037.Decode([]byte{byte(i)}, 1)
		require.NoError(t, err)
		b, err := EBCDICCP1047.Decode([]byte{byte(i)}, 1)
		require.NoError(t, err)
		if a[0] != b[0] {
			diff++
		}
	}
	assert.Equal(t, 6, diff)
}

func TestEBCDICZeroValueBehavesAsCP037(t *testing.T) {
	var zero EBCDICEncoding
	assert.Equal(t, CP037, zero.Codepage())

	wire, err := zero.Encode([]byte("A"))
	require.NoError(t, err)
	assert.Equal(t, []byte{0xC1}, wire)

	back, err := zero.Decode([]byte{0xC1}, 1)
	require.NoError(t, err)
	assert.Equal(t, "A", string(back))
}

func TestEBCDICFor(t *testing.T) {
	enc, err := EBCDICFor(CP1047)
	require.NoError(t, err)
	assert.Equal(t, CP1047, enc.Codepage())

	enc, err = EBCDICFor(CP037)
	require.NoError(t, err)
	assert.Equal(t, CP037, enc.Codepage())

	_, err = EBCDICFor("cp500")
	require.ErrorIs(t, err, ErrInvalidEncoding)
	assert.Contains(t, err.Error(), "cp037")
	assert.Contains(t, err.Error(), "cp1047")
}

func TestEBCDICMetadata(t *testing.T) {
	assert.Equal(t, "ebcdic", EBCDIC.Name())
	assert.Equal(t, UnitChar, EBCDIC.LengthUnit())
	assert.Equal(t, 15, EBCDIC.EncodedLen(15))
	assert.Equal(t, CP037, EBCDIC.Codepage())
}

func TestEBCDICDecodeTruncated(t *testing.T) {
	_, err := EBCDIC.Decode([]byte{0xC1}, 4)
	require.ErrorIs(t, err, ErrTruncated)
	_, err = EBCDIC.Decode([]byte{0xC1}, -1)
	require.ErrorIs(t, err, ErrInvalidLength)
}
