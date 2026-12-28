package tlv_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/wire/tlv"
)

// FuzzDecode checks that no input makes a codec panic and that whatever
// decodes re-encodes to the same bytes.
//
// Fixed modes are held to byte equality with the input, since their framing is
// canonical by construction. BER is held to byte equality with the input only
// once the input has been normalised, because the BER long length forms are
// redundant encodings of the same length: 0x81 0x08 and 0x08 both mean eight,
// and only the shortest one is written back. Re-encoding is then required to
// be a fixed point, and decoding the re-encoded bytes to yield the same
// entries.
func FuzzDecode(f *testing.F) {
	f.Add(mustHexSeed(emvField55))
	f.Add(mustHexSeed("9F26081A2B3C4D5E6F7080"))
	f.Add(mustHexSeed("9F2608"))
	f.Add(mustHexSeed("9F26818000"))
	f.Add(mustHexSeed("9F268400000002" + "0986"))
	f.Add(mustHexSeed("9F2680"))
	f.Add(mustHexSeed("9F81818181" + "00"))
	f.Add(mustHexSeed("00000000"))
	f.Add(mustHexSeed("9F26" + "0002" + "0986"))
	f.Add(mustHexSeed("0101" + "30303038" + "5445524D30303031"))
	f.Add(mustHexSeed("0101" + "0008" + "5445524D30303031"))
	f.Add(mustHexSeed("95" + "FFFF"))
	f.Add([]byte{})
	f.Add([]byte{0x00})

	codecs := []tlv.Codec{
		tlv.BER(),
		tlv.MustFixed(1, tlv.LengthBinary),
		tlv.MustFixed(2, tlv.LengthBinary),
		tlv.MustFixed(3, tlv.LengthBinary),
		tlv.MustFixed(4, tlv.LengthBinary),
		tlv.MustFixed(1, tlv.LengthBCD),
		tlv.MustFixed(2, tlv.LengthBCD),
		tlv.MustFixed(2, tlv.LengthASCII),
		tlv.MustFixed(4, tlv.LengthASCII),
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		for _, codec := range codecs {
			entries, consumed, err := codec.Decode(data)
			if err != nil {
				require.LessOrEqual(t, consumed, len(data), "%s: %v", codec, err)
				continue
			}
			require.Equal(t, len(data), consumed, "%s: a successful decode consumes all of its input", codec)

			encoded, err := codec.Encode(entries)
			require.NoError(t, err, "%s: whatever decodes must re-encode", codec)

			if codec.Mode() != tlv.LengthBER {
				require.True(t, bytes.Equal(data, encoded),
					"%s: fixed framing is canonical, so re-encoding must reproduce the input", codec)
			}

			again, consumedAgain, err := codec.Decode(encoded)
			require.NoError(t, err, "%s: re-encoded bytes must decode", codec)
			require.Equal(t, len(encoded), consumedAgain, "%s", codec)
			require.Equal(t, entries, again, "%s: the entries must survive the round-trip", codec)

			reencoded, err := codec.Encode(again)
			require.NoError(t, err, "%s", codec)
			require.True(t, bytes.Equal(encoded, reencoded), "%s: re-encoding must be a fixed point", codec)

			// Walking the sequence one entry at a time must agree with a
			// single Decode of the whole sequence.
			var walked tlv.TLV
			for offset := 0; offset < len(encoded); {
				first, read, err := codec.DecodeFirst(encoded[offset:])
				require.NoError(t, err, "%s: offset %d", codec, offset)
				require.Positive(t, read, "%s: offset %d", codec, offset)
				walked = append(walked, first)
				offset += read
			}
			require.Equal(t, entries, walked, "%s: DecodeFirst must agree with Decode", codec)
		}
	})
}

// FuzzFirstEntry checks that reading a single entry out of an arbitrary buffer
// never panics and never reports a size beyond the buffer.
func FuzzFirstEntry(f *testing.F) {
	f.Add(mustHexSeed(emvField55))
	f.Add(mustHexSeed("9F26" + "0002" + "0986" + "FFFF"))
	f.Add(mustHexSeed("9F8400000002"))
	f.Add([]byte{})

	codecs := []tlv.Codec{
		tlv.BER(),
		tlv.MustFixed(2, tlv.LengthBinary),
		tlv.MustFixed(2, tlv.LengthBCD),
		tlv.MustFixed(2, tlv.LengthASCII),
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		for _, codec := range codecs {
			first, consumed, err := codec.DecodeFirst(data)
			if err != nil {
				require.Zero(t, consumed, "%s", codec)
				continue
			}
			require.Positive(t, consumed, "%s", codec)
			require.LessOrEqual(t, consumed, len(data), "%s", codec)
			require.Equal(t, len(first.Value), first.Length, "%s", codec)
			require.LessOrEqual(t, len(first.Value), consumed, "%s", codec)
		}
	})
}

func mustHexSeed(s string) []byte {
	return []byte(mustHexValue(s))
}
