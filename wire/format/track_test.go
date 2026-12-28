package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrackRoundTripCharacterEncodings(t *testing.T) {
	const track = "4111111111111111=25121011234567890"

	for _, enc := range []Encoding{ASCII, EBCDICCP037, EBCDICCP1047} {
		t.Run(enc.Name()+"/"+string(codepageOf(enc)), func(t *testing.T) {
			require.NoError(t, ClassTrack.Validate([]byte(track)))
			codec, err := ClassTrack.Codec(enc)
			require.NoError(t, err)
			assert.Equal(t, enc, codec)

			wire, err := codec.Encode([]byte(track))
			require.NoError(t, err)
			assert.Len(t, wire, len(track))

			back, err := codec.Decode(wire, len(track))
			require.NoError(t, err)
			assert.Equal(t, track, string(back))
			assert.NoError(t, ClassTrack.Validate(back))
		})
	}
}

func codepageOf(enc Encoding) Codepage {
	if e, ok := enc.(EBCDICEncoding); ok {
		return e.Codepage()
	}
	return ""
}

func TestTrackBCDRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		align Alignment
		value string
		wire  []byte
	}{
		{"empty", AlignLeft, "", []byte{}},
		{"digits even", AlignLeft, "1234", []byte{0x12, 0x34}},
		{"separator", AlignLeft, "12=34", []byte{0x01, 0x2D, 0x34}},
		{"separator right", AlignRight, "12=34", []byte{0x12, 0xD3, 0x40}},
		{"sentinel", AlignLeft, "12^34", []byte{0x01, 0x2C, 0x34}},
		{"sentinel right", AlignRight, "12^34", []byte{0x12, 0xC3, 0x40}},
		{"track2", AlignLeft, "4111111111111111=2512101", []byte{
			0x41, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0xD2, 0x51, 0x21, 0x01,
		}},
		{"track3", AlignLeft, "^1234=5678", []byte{0xC1, 0x23, 0x4D, 0x56, 0x78}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			enc, err := NewTrackBCD(tt.align, 0x0)
			require.NoError(t, err)
			require.NoError(t, ClassTrack.Validate([]byte(tt.value)))

			wire, err := enc.Encode([]byte(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.wire, wire)
			assert.Len(t, wire, enc.EncodedLen(len(tt.value)))

			back, err := enc.Decode(wire, len(tt.value))
			require.NoError(t, err)
			assert.Equal(t, tt.value, string(back))
		})
	}
}

func TestTrackBCDSeparatorNibbles(t *testing.T) {
	wire, err := TrackBCD.Encode([]byte("=^"))
	require.NoError(t, err)
	assert.Equal(t, []byte{0xDC}, wire)

	back, err := TrackBCD.Decode(wire, 2)
	require.NoError(t, err)
	assert.Equal(t, "=^", string(back))
}

func TestTrackBCDNormalisesLetterDToEquals(t *testing.T) {
	// '=' and 'D' share nibble 0xD, so the first round trip normalises 'D'
	// and every later one is exact.
	wire, err := TrackBCD.Encode([]byte("12D34"))
	require.NoError(t, err)

	same, err := TrackBCD.Encode([]byte("12=34"))
	require.NoError(t, err)
	assert.Equal(t, same, wire)

	back, err := TrackBCD.Decode(wire, 5)
	require.NoError(t, err)
	assert.Equal(t, "12=34", string(back))

	again, err := TrackBCD.Encode(back)
	require.NoError(t, err)
	assert.Equal(t, wire, again)
}

func TestTrackBCDRejectsInvalidCharacters(t *testing.T) {
	_, err := TrackBCD.Encode([]byte("12A34"))
	require.ErrorIs(t, err, ErrInvalidCharacter)

	var ce *ContentError
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, ClassTrack, ce.Class)
	assert.Equal(t, "bcd", ce.Encoding)
	assert.Equal(t, 2, ce.Index)
	assert.Equal(t, byte('A'), ce.Byte)
	assert.Contains(t, ce.Error(), "bcd track")
}

func TestTrackBCDRejectsReservedNibbles(t *testing.T) {
	for _, nibble := range []byte{0xA, 0xB, 0xE, 0xF} {
		_, err := TrackBCD.Decode([]byte{nibble<<4 | 0x1}, 2)
		require.ErrorIs(t, err, ErrInvalidCharacter, "nibble 0x%X", nibble)
	}
}

func TestTrackBCDMetadata(t *testing.T) {
	assert.Equal(t, "bcd", TrackBCD.Name())
	assert.Equal(t, UnitDigit, TrackBCD.LengthUnit())
	assert.Equal(t, 3, TrackBCD.EncodedLen(5))
	assert.NoError(t, ClassTrack.ValidateEncoding(TrackBCD))
}

func TestTrackBCDTruncated(t *testing.T) {
	_, err := TrackBCD.Decode([]byte{0x12}, 9)
	require.ErrorIs(t, err, ErrTruncated)
	_, err = TrackBCD.Decode(nil, -1)
	require.ErrorIs(t, err, ErrInvalidLength)
}

func TestTrackSeparatorConstants(t *testing.T) {
	assert.Equal(t, byte('='), TrackFieldSeparator)
	assert.Equal(t, byte('D'), TrackSeparatorD)
	assert.Equal(t, byte('^'), TrackStartSentinel)
	assert.Equal(t, byte(0x0D), TrackNibbleSeparator)
	assert.Equal(t, byte(0x0C), TrackNibbleSentinel)
}
