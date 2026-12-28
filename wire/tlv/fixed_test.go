package tlv_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/wire/tlv"
)

func TestFixedRoundTrip(t *testing.T) {
	tests := []struct {
		name     string
		tagBytes int
		mode     tlv.LengthMode
		entries  tlv.TLV
		hex      string
	}{
		{
			name:     "1-byte tag, binary length",
			tagBytes: 1,
			mode:     tlv.LengthBinary,
			entries: tlv.TLV{
				{Tag: 0x95, Length: 5, Value: mustHexValue("0000008000")},
				{Tag: 0x82, Length: 2, Value: mustHexValue("3900")},
			},
			hex: "95" + "0005" + "0000008000" +
				"82" + "0002" + "3900",
		},
		{
			name:     "2-byte tag, binary length, EMV tags",
			tagBytes: 2,
			mode:     tlv.LengthBinary,
			entries: tlv.TLV{
				{Tag: 0x9F26, Length: 8, Value: mustHexValue("1A2B3C4D5E6F7080")},
				{Tag: 0x9F27, Length: 1, Value: mustHexValue("80")},
				{Tag: 0x9F10, Length: 7, Value: mustHexValue("06010A03A00000")},
				{Tag: 0x95, Length: 5, Value: mustHexValue("0000008000")},
				{Tag: 0x5F2A, Length: 2, Value: mustHexValue("0986")},
			},
			hex: "9F26" + "0008" + "1A2B3C4D5E6F7080" +
				"9F27" + "0001" + "80" +
				"9F10" + "0007" + "06010A03A00000" +
				"0095" + "0005" + "0000008000" +
				"5F2A" + "0002" + "0986",
		},
		{
			name:     "2-byte tag, BCD length",
			tagBytes: 2,
			mode:     tlv.LengthBCD,
			entries: tlv.TLV{
				{Tag: 0x0101, Length: 8, Value: []byte("TERM0001")},
				{Tag: 0x0102, Length: 0, Value: mustHexValue("")},
			},
			hex: "0101" + "0008" + "5445524D30303031" +
				"0102" + "0000",
		},
		{
			name:     "2-byte tag, ASCII length",
			tagBytes: 2,
			mode:     tlv.LengthASCII,
			entries: tlv.TLV{
				{Tag: 0x0101, Length: 8, Value: []byte("TERM0001")},
				{Tag: 0x9F26, Length: 1, Value: mustHexValue("FF")},
			},
			hex: "0101" + "30303038" + "5445524D30303031" +
				"9F26" + "30303031" + "FF",
		},
		{
			name:     "3-byte tag, ASCII length",
			tagBytes: 3,
			mode:     tlv.LengthASCII,
			entries: tlv.TLV{
				{Tag: 0x010203, Length: 2, Value: mustHexValue("0986")},
			},
			hex: "010203" + "30303032" + "0986",
		},
		{
			name:     "4-byte tag, BCD length",
			tagBytes: 4,
			mode:     tlv.LengthBCD,
			entries: tlv.TLV{
				{Tag: 0x01020304, Length: 3, Value: mustHexValue("A1B2C3")},
				{Tag: 0x9F26, Length: 1, Value: mustHexValue("01")},
			},
			hex: "01020304" + "0003" + "A1B2C3" +
				"00009F26" + "0001" + "01",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codec, err := tlv.Fixed(tt.tagBytes, tt.mode)
			require.NoError(t, err)

			data := mustHex(t, tt.hex)

			encoded, err := codec.Encode(tt.entries)
			require.NoError(t, err)
			assert.Equal(t, data, encoded)

			decoded, consumed, err := codec.Decode(data)
			require.NoError(t, err)
			assert.Equal(t, len(data), consumed)
			assert.Equal(t, tt.entries, decoded)
		})
	}
}

// TestFixedLengthBinaryWidth pins the documented two-byte big-endian width of
// LengthBinary: a value longer than 255 bytes must be representable.
func TestFixedLengthBinaryWidth(t *testing.T) {
	codec := tlv.MustFixed(2, tlv.LengthBinary)
	assert.Equal(t, 2, tlv.LengthBinary.Width())
	assert.Equal(t, 0xFFFF, tlv.LengthBinary.MaxLength())

	value := make([]byte, 300)
	for i := range value {
		value[i] = byte(i)
	}

	encoded, err := codec.Encode(tlv.TLV{entry(0x9F26, value)})
	require.NoError(t, err)
	require.Len(t, encoded, 2+2+300)
	assert.Equal(t, mustHex(t, "9F26012C"), encoded[:4])

	decoded, consumed, err := codec.Decode(encoded)
	require.NoError(t, err)
	assert.Equal(t, len(encoded), consumed)
	require.Len(t, decoded, 1)
	assert.Equal(t, value, []byte(decoded[0].Value))
}

func TestFixedLengthMaxima(t *testing.T) {
	tests := []struct {
		mode      tlv.LengthMode
		width     int
		maxLength int
		name      string
	}{
		{mode: tlv.LengthBER, width: 0, maxLength: 0xFFFFFFFF, name: "ber"},
		{mode: tlv.LengthBinary, width: 2, maxLength: 65535, name: "binary"},
		{mode: tlv.LengthBCD, width: 2, maxLength: 9999, name: "bcd"},
		{mode: tlv.LengthASCII, width: 4, maxLength: 9999, name: "ascii"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.width, tt.mode.Width())
			assert.Equal(t, tt.maxLength, tt.mode.MaxLength())
			assert.Equal(t, tt.name, tt.mode.String())
			assert.True(t, tt.mode.Valid())
		})
	}

	assert.False(t, tlv.LengthMode(42).Valid())
	assert.Equal(t, "LengthMode(42)", tlv.LengthMode(42).String())
}

func TestFixedMaximumLengthRoundTrip(t *testing.T) {
	for _, mode := range []tlv.LengthMode{tlv.LengthBinary, tlv.LengthBCD, tlv.LengthASCII} {
		t.Run(mode.String(), func(t *testing.T) {
			codec := tlv.MustFixed(2, mode)
			value := make([]byte, mode.MaxLength())

			encoded, err := codec.Encode(tlv.TLV{entry(0x9F26, value)})
			require.NoError(t, err)

			decoded, consumed, err := codec.Decode(encoded)
			require.NoError(t, err)
			assert.Equal(t, len(encoded), consumed)
			require.Len(t, decoded, 1)
			assert.Len(t, []byte(decoded[0].Value), mode.MaxLength())
		})
	}
}

func TestFixedDecodeErrors(t *testing.T) {
	tests := []struct {
		name     string
		tagBytes int
		mode     tlv.LengthMode
		hex      string
		kind     error
		pos      int
	}{
		{
			name: "truncated tag", tagBytes: 2, mode: tlv.LengthBinary,
			hex: "9F", kind: tlv.ErrTruncated,
		},
		{
			name: "zero tag", tagBytes: 2, mode: tlv.LengthBinary,
			hex: "0000" + "0000", kind: tlv.ErrInvalidTag,
		},
		{
			name: "truncated length", tagBytes: 2, mode: tlv.LengthBinary,
			hex: "9F26" + "00", kind: tlv.ErrTruncated,
		},
		{
			name: "truncated ASCII length", tagBytes: 2, mode: tlv.LengthASCII,
			hex: "9F26" + "303030", kind: tlv.ErrTruncated,
		},
		{
			name: "value shorter than binary length", tagBytes: 2, mode: tlv.LengthBinary,
			hex: "9F26" + "0008" + "1A2B", kind: tlv.ErrTruncated,
		},
		{
			name: "value shorter than BCD length", tagBytes: 1, mode: tlv.LengthBCD,
			hex: "95" + "0005" + "0000", kind: tlv.ErrTruncated,
		},
		{
			name: "BCD length with a non-decimal nibble", tagBytes: 2, mode: tlv.LengthBCD,
			hex: "9F26" + "00A5" + "1A2B", kind: tlv.ErrInvalidLength,
		},
		{
			name: "ASCII length with a non-digit", tagBytes: 2, mode: tlv.LengthASCII,
			hex: "9F26" + "3030304A" + "1A2B", kind: tlv.ErrInvalidLength,
		},
		{
			name: "second entry truncated", tagBytes: 2, mode: tlv.LengthBinary,
			hex:  "9F27" + "0001" + "80" + "9F26" + "0008" + "1A2B",
			kind: tlv.ErrTruncated, pos: 5,
		},
		{
			name: "trailing padding looks like a zero tag", tagBytes: 2, mode: tlv.LengthBinary,
			hex:  "9F27" + "0001" + "80" + "0000",
			kind: tlv.ErrInvalidTag, pos: 5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codec := tlv.MustFixed(tt.tagBytes, tt.mode)
			data := mustHex(t, strings.ReplaceAll(tt.hex, " ", ""))

			entries, consumed, err := codec.Decode(data)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.kind)
			assert.Equal(t, tt.pos, consumed)

			var decodeErr *tlv.Error
			require.ErrorAs(t, err, &decodeErr)
			assert.Equal(t, "decode", decodeErr.Op)
			assert.Equal(t, tt.pos, decodeErr.Pos)

			if tt.pos > 0 {
				assert.Len(t, entries, 1, "entries read before the failure are kept")
			}
		})
	}
}

func TestFixedEncodeErrors(t *testing.T) {
	tests := []struct {
		name     string
		tagBytes int
		mode     tlv.LengthMode
		entries  tlv.TLV
		kind     error
	}{
		{
			name: "zero tag", tagBytes: 2, mode: tlv.LengthBinary,
			entries: tlv.TLV{entry(0, []byte{0x01})},
			kind:    tlv.ErrInvalidTag,
		},
		{
			name: "tag wider than the tag width", tagBytes: 1, mode: tlv.LengthBinary,
			entries: tlv.TLV{entry(0x9F26, []byte{0x01})},
			kind:    tlv.ErrInvalidTag,
		},
		{
			name: "value longer than BCD can frame", tagBytes: 2, mode: tlv.LengthBCD,
			entries: tlv.TLV{entry(0x9F26, make([]byte, 10000))},
			kind:    tlv.ErrInvalidLength,
		},
		{
			name: "value longer than ASCII can frame", tagBytes: 2, mode: tlv.LengthASCII,
			entries: tlv.TLV{entry(0x9F26, make([]byte, 10000))},
			kind:    tlv.ErrInvalidLength,
		},
		{
			name: "value longer than binary can frame", tagBytes: 2, mode: tlv.LengthBinary,
			entries: tlv.TLV{entry(0x9F26, make([]byte, 65536))},
			kind:    tlv.ErrInvalidLength,
		},
		{
			name: "length disagrees with value", tagBytes: 2, mode: tlv.LengthBinary,
			entries: tlv.TLV{{Tag: 0x9F26, Length: 3, Value: []byte{0x01}}},
			kind:    tlv.ErrInvalidLength,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			codec := tlv.MustFixed(tt.tagBytes, tt.mode)

			_, err := codec.Encode(tt.entries)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.kind)

			var encodeErr *tlv.Error
			require.ErrorAs(t, err, &encodeErr)
			assert.Equal(t, "encode", encodeErr.Op)
			assert.Zero(t, encodeErr.Pos)
		})
	}
}

func TestFixedConstructor(t *testing.T) {
	t.Run("tag width bounds", func(t *testing.T) {
		for _, tagBytes := range []int{-1, 0, 5, 1000} {
			_, err := tlv.Fixed(tagBytes, tlv.LengthBinary)
			require.Error(t, err)
			assert.ErrorIs(t, err, tlv.ErrInvalidTag)
		}
		for tagBytes := tlv.MinTagBytes; tagBytes <= tlv.MaxTagBytes; tagBytes++ {
			codec, err := tlv.Fixed(tagBytes, tlv.LengthBinary)
			require.NoError(t, err)
			assert.Equal(t, tagBytes, codec.TagBytes())
			assert.Equal(t, tlv.LengthBinary, codec.Mode())
		}
	})

	t.Run("unknown length mode", func(t *testing.T) {
		_, err := tlv.Fixed(2, tlv.LengthMode(9))
		require.Error(t, err)
		assert.ErrorIs(t, err, tlv.ErrInvalidLength)
	})

	t.Run("LengthBER routes to BER mode", func(t *testing.T) {
		codec, err := tlv.Fixed(2, tlv.LengthBER)
		require.NoError(t, err)
		assert.Equal(t, tlv.BER(), codec)
		assert.Equal(t, tlv.LengthBER, codec.Mode())
		assert.Zero(t, codec.TagBytes())
	})

	t.Run("the zero Codec is a BER codec", func(t *testing.T) {
		var codec tlv.Codec
		assert.Equal(t, tlv.BER(), codec)

		entries, _, err := codec.Decode(mustHex(t, emvField55))
		require.NoError(t, err)
		assert.Len(t, entries, 5)
	})

	t.Run("MustFixed panics on invalid arguments", func(t *testing.T) {
		assert.Panics(t, func() { tlv.MustFixed(0, tlv.LengthBinary) })
		assert.NotPanics(t, func() { tlv.MustFixed(2, tlv.LengthBinary) })
	})

	t.Run("String", func(t *testing.T) {
		assert.Equal(t, "tlv(ber)", tlv.BER().String())
		assert.Equal(t, "tlv(tag: 2, length: ascii)", tlv.MustFixed(2, tlv.LengthASCII).String())
	})
}

func TestFixedDecodeEmpty(t *testing.T) {
	codec := tlv.MustFixed(2, tlv.LengthBinary)

	entries, consumed, err := codec.Decode(nil)
	require.NoError(t, err)
	assert.Empty(t, entries)
	assert.Zero(t, consumed)

	encoded, err := codec.Encode(nil)
	require.NoError(t, err)
	assert.Empty(t, encoded)
}

func mustHexValue(s string) tlv.Value {
	value := make(tlv.Value, len(s)/2)
	for i := range value {
		value[i] = hexByte(s[2*i])<<4 | hexByte(s[2*i+1])
	}
	return value
}

func hexByte(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10
	default:
		panic("not a hex digit")
	}
}
