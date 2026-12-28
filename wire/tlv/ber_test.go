package tlv_test

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	upstream "github.com/mniak/tlv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/wire/tlv"
)

// emvField55 is a realistic ICC data field: cryptogram (9F26), cryptogram
// information data (9F27), issuer application data (9F10), terminal
// verification results (95), and transaction currency code (5F2A).
const emvField55 = "" +
	"9F26" + "08" + "1A2B3C4D5E6F7080" +
	"9F27" + "01" + "80" +
	"9F10" + "07" + "06010A03A00000" +
	"95" + "05" + "0000008000" +
	"5F2A" + "02" + "0986"

func mustHex(tb testing.TB, s string) []byte {
	tb.Helper()
	data, err := hex.DecodeString(s)
	require.NoError(tb, err)
	return data
}

func entry(tag tlv.Tag, value []byte) tlv.Entry {
	return tlv.Entry{Tag: tag, Length: len(value), Value: value}
}

func TestBERDecodeEMVField55(t *testing.T) {
	data := mustHex(t, emvField55)

	entries, consumed, err := tlv.BER().Decode(data)
	require.NoError(t, err)
	assert.Equal(t, len(data), consumed)

	expected := tlv.TLV{
		entry(0x9F26, mustHex(t, "1A2B3C4D5E6F7080")),
		entry(0x9F27, mustHex(t, "80")),
		entry(0x9F10, mustHex(t, "06010A03A00000")),
		entry(0x95, mustHex(t, "0000008000")),
		entry(0x5F2A, mustHex(t, "0986")),
	}
	assert.Equal(t, expected, entries)

	value, found := entries.Lookup(0x9F26)
	require.True(t, found)
	assert.Equal(t, "1A2B3C4D5E6F7080", value.Hex())

	encoded, err := tlv.BER().Encode(entries)
	require.NoError(t, err)
	assert.Equal(t, data, encoded)
}

func TestBERDelegatesToUpstream(t *testing.T) {
	data := mustHex(t, emvField55)

	entries, _, err := tlv.BER().Decode(data)
	require.NoError(t, err)

	upstreamEntries, err := upstream.ParseBER(data)
	require.NoError(t, err)
	assert.Equal(t, upstreamEntries, entries)

	upstreamBytes, err := upstreamEntries.Bytes()
	require.NoError(t, err)

	encoded, err := tlv.BER().Encode(entries)
	require.NoError(t, err)
	assert.Equal(t, upstreamBytes, encoded)
}

func TestBERTagWidths(t *testing.T) {
	tests := []struct {
		name  string
		hex   string
		tag   tlv.Tag
		value string
	}{
		{name: "1 byte", hex: "9505" + "0000008000", tag: 0x95, value: "0000008000"},
		{name: "2 bytes", hex: "9F2701" + "80", tag: 0x9F27, value: "80"},
		{name: "3 bytes", hex: "5F814002" + "0986", tag: 0x5F8140, value: "0986"},
		{name: "4 bytes", hex: "9F81820303" + "A1B2C3", tag: 0x9F818203, value: "A1B2C3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := mustHex(t, tt.hex)

			entries, consumed, err := tlv.BER().Decode(data)
			require.NoError(t, err)
			assert.Equal(t, len(data), consumed)
			require.Len(t, entries, 1)
			assert.Equal(t, tt.tag, entries[0].Tag)
			assert.Equal(t, tt.value, entries[0].Value.Hex())

			encoded, err := tlv.BER().Encode(entries)
			require.NoError(t, err)
			assert.Equal(t, data, encoded)
		})
	}
}

func TestBERLengthForms(t *testing.T) {
	tests := []struct {
		name string
		// header is the tag and length bytes in hex; the value is generated.
		header    string
		length    int
		canonical bool
	}{
		{name: "short form", header: "9F2608", length: 8, canonical: true},
		{name: "short form zero length", header: "9F2700", length: 0, canonical: true},
		{name: "short form maximum", header: "9F26" + "7F", length: 0x7F, canonical: true},
		{name: "long form 0x81", header: "9F26" + "8180", length: 0x80, canonical: true},
		{name: "long form 0x82", header: "9F26" + "820100", length: 0x100, canonical: true},
		{name: "long form 0x83", header: "9F26" + "83010000", length: 0x10000, canonical: true},
		{name: "non-minimal 0x81", header: "9F26" + "8108", length: 8},
		{name: "non-minimal 0x82", header: "9F26" + "820008", length: 8},
		{name: "non-minimal 0x83", header: "9F26" + "83000100", length: 0x100},
		{name: "non-minimal 0x84", header: "9F26" + "8400000005", length: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := make([]byte, tt.length)
			for i := range value {
				value[i] = byte(i)
			}
			data := append(mustHex(t, tt.header), value...)

			entries, consumed, err := tlv.BER().Decode(data)
			require.NoError(t, err)
			assert.Equal(t, len(data), consumed)
			require.Len(t, entries, 1)
			assert.Equal(t, tt.length, entries[0].Length)
			assert.Equal(t, value, []byte(entries[0].Value))

			encoded, err := tlv.BER().Encode(entries)
			require.NoError(t, err)
			if tt.canonical {
				assert.Equal(t, data, encoded, "a minimal length form must round-trip byte for byte")
			} else {
				assert.NotEqual(t, data, encoded, "a redundant length form is normalised")
			}

			// Re-encoding is idempotent after the first normalisation.
			again, _, err := tlv.BER().Decode(encoded)
			require.NoError(t, err)
			assert.Equal(t, entries, again)
			reencoded, err := tlv.BER().Encode(again)
			require.NoError(t, err)
			assert.Equal(t, encoded, reencoded)
		})
	}
}

func TestBERDecodeErrors(t *testing.T) {
	tests := []struct {
		name string
		hex  string
		kind error
		pos  int
	}{
		{name: "truncated tag", hex: "9F", kind: tlv.ErrTruncated},
		{name: "missing length", hex: "9F26", kind: tlv.ErrTruncated},
		{name: "truncated long length", hex: "9F2682 01", kind: tlv.ErrTruncated},
		{name: "value shorter than length", hex: "9F2608" + "1A2B3C", kind: tlv.ErrTruncated},
		{name: "indefinite length", hex: "9F2680", kind: tlv.ErrInvalidLength},
		{name: "too many length bytes", hex: "9F2685" + "0000000005", kind: tlv.ErrInvalidLength},
		{name: "tag too long", hex: "9F81818181" + "00", kind: tlv.ErrInvalidTag},
		{name: "second entry truncated", hex: "9F270180" + "9F2608" + "1A2B", kind: tlv.ErrTruncated, pos: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := mustHex(t, strings.ReplaceAll(tt.hex, " ", ""))

			entries, consumed, err := tlv.BER().Decode(data)
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.kind)
			assert.Equal(t, tt.pos, consumed, "the reported offset is where the failure was detected")

			var decodeErr *tlv.Error
			require.ErrorAs(t, err, &decodeErr)
			assert.Equal(t, "decode", decodeErr.Op)
			assert.Equal(t, tt.pos, decodeErr.Pos)
			assert.NotEmpty(t, decodeErr.Error())

			if tt.pos > 0 {
				assert.NotEmpty(t, entries, "entries read before the failure are kept")
			}
		})
	}
}

func TestBERDecodeEmpty(t *testing.T) {
	entries, consumed, err := tlv.BER().Decode(nil)
	require.NoError(t, err)
	assert.Empty(t, entries)
	assert.Zero(t, consumed)

	encoded, err := tlv.BER().Encode(nil)
	require.NoError(t, err)
	assert.Empty(t, encoded)
}

func TestBEREncodeErrors(t *testing.T) {
	t.Run("length disagrees with value", func(t *testing.T) {
		entries := tlv.TLV{{Tag: 0x9F26, Length: 4, Value: mustHex(t, "1A2B")}}

		_, err := tlv.BER().Encode(entries)
		require.Error(t, err)
		assert.ErrorIs(t, err, tlv.ErrInvalidLength)

		var encodeErr *tlv.Error
		require.ErrorAs(t, err, &encodeErr)
		assert.Equal(t, "encode", encodeErr.Op)
		assert.Equal(t, tlv.Tag(0x9F26), encodeErr.Tag)
	})

	t.Run("tag is not a valid BER tag", func(t *testing.T) {
		// 0x0101: the first byte does not announce a continuation, so BER
		// cannot represent this tag. Fixed-width mode can.
		_, err := tlv.BER().Encode(tlv.TLV{entry(0x0101, mustHex(t, "AA"))})
		require.Error(t, err)
		assert.ErrorIs(t, err, tlv.ErrInvalidTag)
	})

	t.Run("length omitted", func(t *testing.T) {
		encoded, err := tlv.BER().Encode(tlv.TLV{{Tag: 0x9F27, Value: mustHex(t, "80")}})
		require.NoError(t, err)
		assert.Equal(t, mustHex(t, "9F270180"), encoded)
	})
}

func TestBEREncodeKeepsGivenOrder(t *testing.T) {
	entries := tlv.TLV{
		entry(0x5F2A, mustHex(t, "0986")),
		entry(0x9F26, mustHex(t, "1A2B3C4D5E6F7080")),
	}

	encoded, err := tlv.BER().Encode(entries)
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(encoded, mustHex(t, "5F2A020986")))
}
