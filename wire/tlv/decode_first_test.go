package tlv_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/wire/tlv"
)

func TestDecodeFirstReportsConsumedBytes(t *testing.T) {
	tests := []struct {
		name     string
		codec    tlv.Codec
		hex      string
		tag      tlv.Tag
		value    string
		consumed int
	}{
		{
			name: "BER short form", codec: tlv.BER(),
			hex: "9F270180" + "DEADBEEF", tag: 0x9F27, value: "80", consumed: 4,
		},
		{
			name: "BER long form 0x81", codec: tlv.BER(),
			hex: "95" + "8105" + "0000008000" + "FFFF", tag: 0x95, value: "0000008000", consumed: 8,
		},
		{
			name: "BER long form 0x84", codec: tlv.BER(),
			hex: "95" + "8400000002" + "0986" + "FF", tag: 0x95, value: "0986", consumed: 8,
		},
		{
			name: "BER 4-byte tag", codec: tlv.BER(),
			hex: "9F818203" + "02" + "0986" + "00", tag: 0x9F818203, value: "0986", consumed: 7,
		},
		{
			name: "fixed binary", codec: tlv.MustFixed(2, tlv.LengthBinary),
			hex: "9F26" + "0002" + "0986" + "9F27", tag: 0x9F26, value: "0986", consumed: 6,
		},
		{
			name: "fixed ascii", codec: tlv.MustFixed(1, tlv.LengthASCII),
			hex: "95" + "30303032" + "0986" + "95", tag: 0x95, value: "0986", consumed: 7,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := mustHex(t, tt.hex)

			first, consumed, err := tt.codec.DecodeFirst(data)
			require.NoError(t, err)
			assert.Equal(t, tt.tag, first.Tag)
			assert.Equal(t, tt.value, first.Value.Hex())
			assert.Equal(t, tt.consumed, consumed)
		})
	}
}

// TestDecodeFirstMatchesDecode walks a sequence entry by entry and checks the
// result against a single Decode of the whole sequence, so the two code paths
// cannot drift apart.
func TestDecodeFirstMatchesDecode(t *testing.T) {
	codecs := map[string]tlv.Codec{
		"ber":    tlv.BER(),
		"binary": tlv.MustFixed(2, tlv.LengthBinary),
		"bcd":    tlv.MustFixed(2, tlv.LengthBCD),
		"ascii":  tlv.MustFixed(2, tlv.LengthASCII),
	}

	entries := tlv.TLV{
		entry(0x9F26, mustHex(t, "1A2B3C4D5E6F7080")),
		entry(0x9F27, mustHex(t, "80")),
		entry(0x9F10, mustHex(t, "06010A03A00000")),
		entry(0x95, mustHex(t, "0000008000")),
		entry(0x5F2A, mustHex(t, "0986")),
		entry(0x9F26, make([]byte, 200)),
	}

	for name, codec := range codecs {
		t.Run(name, func(t *testing.T) {
			data, err := codec.Encode(entries)
			require.NoError(t, err)

			decoded, consumed, err := codec.Decode(data)
			require.NoError(t, err)
			require.Equal(t, len(data), consumed)

			var walked tlv.TLV
			for offset := 0; offset < len(data); {
				first, read, err := codec.DecodeFirst(data[offset:])
				require.NoError(t, err)
				require.Positive(t, read)
				walked = append(walked, first)
				offset += read
			}
			assert.Equal(t, decoded, walked)
		})
	}
}

func TestDecodeFirstErrors(t *testing.T) {
	tests := []struct {
		name  string
		codec tlv.Codec
		hex   string
		kind  error
	}{
		{name: "BER empty", codec: tlv.BER(), hex: "", kind: tlv.ErrTruncated},
		{name: "BER truncated tag", codec: tlv.BER(), hex: "9F", kind: tlv.ErrTruncated},
		{name: "BER missing length", codec: tlv.BER(), hex: "9F26", kind: tlv.ErrTruncated},
		{name: "BER short value", codec: tlv.BER(), hex: "9F26081A2B", kind: tlv.ErrTruncated},
		{name: "BER indefinite length", codec: tlv.BER(), hex: "9F2680", kind: tlv.ErrInvalidLength},
		{name: "fixed empty", codec: tlv.MustFixed(2, tlv.LengthBinary), hex: "", kind: tlv.ErrTruncated},
		{name: "fixed zero tag", codec: tlv.MustFixed(2, tlv.LengthBinary), hex: "00000000", kind: tlv.ErrInvalidTag},
		{name: "fixed short value", codec: tlv.MustFixed(2, tlv.LengthBinary), hex: "9F2600081A2B", kind: tlv.ErrTruncated},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, consumed, err := tt.codec.DecodeFirst(mustHex(t, tt.hex))
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.kind)
			assert.Zero(t, consumed)
		})
	}
}

// TestDecodeEmbeddedField decodes a TLV field that sits inside a larger frame,
// delimited by its own length prefix, without copying it out.
func TestDecodeEmbeddedField(t *testing.T) {
	payload := mustHex(t, emvField55)
	frame := append([]byte{0x00, byte(len(payload))}, payload...)
	frame = append(frame, mustHex(t, "0102030405")...)

	start := 2
	end := start + int(frame[1])

	entries, consumed, err := tlv.BER().Decode(frame[start:end])
	require.NoError(t, err)
	assert.Equal(t, len(payload), consumed)
	require.Len(t, entries, 5)
	assert.Equal(t, "0986", entries[4].Value.Hex())
}
