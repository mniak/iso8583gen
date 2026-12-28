package bitmap_test

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ebcdicByCharacter is written out independently of the package table so the
// tests pin the CP037 code points rather than echoing the implementation.
var ebcdicByCharacter = map[byte]byte{
	'0': 0xF0, '1': 0xF1, '2': 0xF2, '3': 0xF3, '4': 0xF4,
	'5': 0xF5, '6': 0xF6, '7': 0xF7, '8': 0xF8, '9': 0xF9,
	'A': 0xC1, 'B': 0xC2, 'C': 0xC3, 'D': 0xC4, 'E': 0xC5, 'F': 0xC6,
	'a': 0x81, 'b': 0x82, 'c': 0x83, 'd': 0x84, 'e': 0x85, 'f': 0x86,
}

func toEBCDIC(t *testing.T, s string) []byte {
	t.Helper()
	out := make([]byte, len(s))
	for i := range len(s) {
		b, ok := ebcdicByCharacter[s[i]]
		require.Truef(t, ok, "character %q has no EBCDIC mapping in this test", s[i])
		out[i] = b
	}
	return out
}

func mustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	require.NoError(t, err)
	return b
}

func TestEBCDICHexGolden(t *testing.T) {
	var b bitmap.Bitmap
	require.NoError(t, b.Set(2))

	got, err := b.Encode(bitmap.EBCDICHex)
	require.NoError(t, err)
	assert.Equal(t, []byte{
		0xF4, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0,
		0xF0, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0, 0xF0,
	}, got, "CP037 digits for \"4000000000000000\"")
}

var encodingCases = []struct {
	name      string
	positions []int
	blocks    int
	hexDigits string
}{
	{
		name:      "empty single block",
		positions: nil,
		blocks:    1,
		hexDigits: "0000000000000000",
	},
	{
		name:      "first and last of one block",
		positions: []int{1, 64},
		blocks:    1,
		hexDigits: "8000000000000001",
	},
	{
		name:      "typical primary bitmap",
		positions: []int{2, 3, 4, 11, 49},
		blocks:    1,
		hexDigits: "7020000000008000",
	},
	{
		name:      "two blocks",
		positions: []int{1, 2, 70, 128},
		blocks:    2,
		hexDigits: "C000000000000000" + "0400000000000001",
	},
	{
		name:      "three blocks",
		positions: []int{1, 65, 129, 192},
		blocks:    3,
		hexDigits: "8000000000000000" + "8000000000000000" + "8000000000000001",
	},
	{
		name:      "every position of three blocks",
		positions: allPositions(),
		blocks:    3,
		hexDigits: strings.Repeat("F", 48),
	},
}

func allPositions() []int {
	out := make([]int, 0, bitmap.MaxPositions)
	for pos := 1; pos <= bitmap.MaxPositions; pos++ {
		out = append(out, pos)
	}
	return out
}

func expectedWire(t *testing.T, enc bitmap.Encoding, hexDigits string) []byte {
	t.Helper()
	switch enc {
	case bitmap.Binary:
		return mustDecodeHex(t, hexDigits)
	case bitmap.Hex:
		return []byte(hexDigits)
	case bitmap.EBCDICHex:
		return toEBCDIC(t, hexDigits)
	default:
		t.Fatalf("unexpected encoding %s", enc)
		return nil
	}
}

func allEncodings() []bitmap.Encoding {
	return []bitmap.Encoding{bitmap.Binary, bitmap.Hex, bitmap.EBCDICHex}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			for _, tt := range encodingCases {
				t.Run(tt.name, func(t *testing.T) {
					positions := tt.positions

					var b bitmap.Bitmap
					require.NoError(t, b.Grow(tt.blocks))
					for _, pos := range positions {
						require.NoError(t, b.Set(pos))
					}

					encoded, err := b.Encode(enc)
					require.NoError(t, err)
					assert.Equal(t, expectedWire(t, enc, tt.hexDigits), encoded)
					assert.Len(t, encoded, tt.blocks*enc.BlockSize())

					var decoded bitmap.Bitmap
					consumed, err := decoded.Decode(enc, encoded)
					require.NoError(t, err)
					assert.Equal(t, len(encoded), consumed)
					assert.Equal(t, tt.blocks, decoded.Blocks())
					assert.Equal(t, positions, decoded.Positions())

					reEncoded, err := decoded.Encode(enc)
					require.NoError(t, err)
					assert.Equal(t, encoded, reEncoded)
				})
			}
		})
	}
}

func TestDecodeBlocksConsumesOnlyWhatItNeeds(t *testing.T) {
	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			var source bitmap.Bitmap
			require.NoError(t, source.Set(1))
			require.NoError(t, source.Set(70))
			encoded, err := source.Encode(enc)
			require.NoError(t, err)

			trailer := []byte("trailing payload bytes")
			stream := append(append([]byte(nil), encoded...), trailer...)

			var decoded bitmap.Bitmap
			consumed, err := decoded.DecodeBlocks(enc, stream, 2)
			require.NoError(t, err)
			assert.Equal(t, 2*enc.BlockSize(), consumed)
			assert.Equal(t, []int{1, 70}, decoded.Positions())
			assert.Equal(t, trailer, stream[consumed:])
		})
	}
}

func TestDecodeBlocksRange(t *testing.T) {
	data := bytes.Repeat([]byte{0}, 64)
	for _, blocks := range []int{0, -1, 4} {
		var b bitmap.Bitmap
		_, err := b.DecodeBlocks(bitmap.Binary, data, blocks)
		require.ErrorIs(t, err, bitmap.ErrBlockRange)
	}
}

func TestDecodeTruncated(t *testing.T) {
	tests := []struct {
		name   string
		blocks int
	}{
		{name: "one block", blocks: 1},
		{name: "two blocks", blocks: 2},
		{name: "three blocks", blocks: 3},
	}

	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					full := tt.blocks * enc.BlockSize()
					for _, short := range []int{0, 1, full - 1} {
						data := bytes.Repeat([]byte{0xF0}, short)

						var b bitmap.Bitmap
						_, err := b.DecodeBlocks(enc, data, tt.blocks)
						require.ErrorIsf(t, err, bitmap.ErrTruncated, "%d of %d bytes", short, full)
						assert.Equal(t, 1, b.Blocks(), "a failed decode must leave the bitmap untouched")
					}
				})
			}
		})
	}
}

func TestDecodeRejectsPartialBlocks(t *testing.T) {
	tests := []struct {
		name    string
		enc     bitmap.Encoding
		size    int
		wantErr error
	}{
		{name: "binary below one block", enc: bitmap.Binary, size: 7, wantErr: bitmap.ErrTruncated},
		{name: "binary empty", enc: bitmap.Binary, size: 0, wantErr: bitmap.ErrTruncated},
		{name: "binary one and a half blocks", enc: bitmap.Binary, size: 12, wantErr: bitmap.ErrBlockAlignment},
		{name: "binary four blocks", enc: bitmap.Binary, size: 32, wantErr: bitmap.ErrBlockRange},
		{name: "hex below one block", enc: bitmap.Hex, size: 15, wantErr: bitmap.ErrTruncated},
		{name: "hex one and a half blocks", enc: bitmap.Hex, size: 24, wantErr: bitmap.ErrBlockAlignment},
		{name: "hex four blocks", enc: bitmap.Hex, size: 64, wantErr: bitmap.ErrBlockRange},
		{name: "ebcdic below one block", enc: bitmap.EBCDICHex, size: 15, wantErr: bitmap.ErrTruncated},
		{name: "ebcdic one and a half blocks", enc: bitmap.EBCDICHex, size: 24, wantErr: bitmap.ErrBlockAlignment},
		{name: "ebcdic four blocks", enc: bitmap.EBCDICHex, size: 64, wantErr: bitmap.ErrBlockRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := bytes.Repeat([]byte{0xF0}, tt.size)

			var b bitmap.Bitmap
			consumed, err := b.Decode(tt.enc, data)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Zero(t, consumed)
		})
	}
}

func TestDecodeHexCaseInsensitive(t *testing.T) {
	tests := []struct {
		name string
		enc  bitmap.Encoding
		data []byte
	}{
		{name: "ascii uppercase", enc: bitmap.Hex, data: []byte("FFFFFFFFFFFFFFFF")},
		{name: "ascii lowercase", enc: bitmap.Hex, data: []byte("ffffffffffffffff")},
		{name: "ascii mixed", enc: bitmap.Hex, data: []byte("FfFfFfFfFfFfFfFf")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bitmap.Bitmap
			consumed, err := b.Decode(tt.enc, tt.data)
			require.NoError(t, err)
			assert.Equal(t, len(tt.data), consumed)
			assert.Len(t, b.Positions(), 64)
		})
	}

	for _, digits := range []string{"FFFFFFFFFFFFFFFF", "ffffffffffffffff", "FfFfFfFfFfFfFfFf"} {
		t.Run("ebcdic "+digits, func(t *testing.T) {
			var b bitmap.Bitmap
			data := toEBCDIC(t, digits)
			consumed, err := b.Decode(bitmap.EBCDICHex, data)
			require.NoError(t, err)
			assert.Equal(t, len(data), consumed)
			assert.Len(t, b.Positions(), 64)
		})
	}
}

func TestDecodeInvalidHexDigit(t *testing.T) {
	tests := []struct {
		name string
		enc  bitmap.Encoding
		data []byte
	}{
		{name: "ascii letter past F", enc: bitmap.Hex, data: []byte("G000000000000000")},
		{name: "ascii space", enc: bitmap.Hex, data: []byte("0000000 000000000")[:16]},
		{name: "ascii nul", enc: bitmap.Hex, data: append([]byte{0x00}, []byte("000000000000000")...)},
		{name: "ebcdic ascii digits", enc: bitmap.EBCDICHex, data: []byte("0000000000000000")},
		{name: "ebcdic unmapped byte", enc: bitmap.EBCDICHex, data: bytes.Repeat([]byte{0xFF}, 16)},
		{
			name: "ebcdic G",
			enc:  bitmap.EBCDICHex,
			data: append([]byte{0xC7}, bytes.Repeat([]byte{0xF0}, 15)...),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bitmap.Bitmap
			_, err := b.Decode(tt.enc, tt.data)
			require.ErrorIs(t, err, bitmap.ErrInvalidHex)
		})
	}
}

func TestInvalidHexOffsetIsAbsolute(t *testing.T) {
	data := []byte(strings.Repeat("0", 16) + strings.Repeat("0", 15) + "Z")

	var b bitmap.Bitmap
	_, err := b.Decode(bitmap.Hex, data)
	require.ErrorIs(t, err, bitmap.ErrInvalidHex)
	assert.Contains(t, err.Error(), "offset 31")
}

func TestUnknownEncoding(t *testing.T) {
	unknown := bitmap.Encoding(42)
	assert.False(t, unknown.Valid())
	assert.Zero(t, unknown.BlockSize())
	assert.Equal(t, "Encoding(42)", unknown.String())

	var b bitmap.Bitmap
	_, err := b.Encode(unknown)
	require.ErrorIs(t, err, bitmap.ErrEncoding)

	_, err = b.Decode(unknown, make([]byte, 8))
	require.ErrorIs(t, err, bitmap.ErrEncoding)

	_, err = b.DecodeBlocks(unknown, make([]byte, 8), 1)
	require.ErrorIs(t, err, bitmap.ErrEncoding)

	_, err = b.DecodeContinued(unknown, make([]byte, 8), nil)
	require.ErrorIs(t, err, bitmap.ErrEncoding)
}

func TestEncodingNames(t *testing.T) {
	tests := []struct {
		enc  bitmap.Encoding
		name string
		size int
	}{
		{enc: bitmap.Binary, name: "binary", size: 8},
		{enc: bitmap.Hex, name: "hex", size: 16},
		{enc: bitmap.EBCDICHex, name: "ebcdic_hex", size: 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.name, tt.enc.String())
			assert.Equal(t, tt.size, tt.enc.BlockSize())
			assert.True(t, tt.enc.Valid())
		})
	}
}

func TestEncodedLen(t *testing.T) {
	tests := []struct {
		name    string
		enc     bitmap.Encoding
		blocks  int
		want    int
		wantErr error
	}{
		{name: "binary one", enc: bitmap.Binary, blocks: 1, want: 8},
		{name: "binary three", enc: bitmap.Binary, blocks: 3, want: 24},
		{name: "hex two", enc: bitmap.Hex, blocks: 2, want: 32},
		{name: "ebcdic three", enc: bitmap.EBCDICHex, blocks: 3, want: 48},
		{name: "too many blocks", enc: bitmap.Binary, blocks: 4, wantErr: bitmap.ErrBlockRange},
		{name: "no blocks", enc: bitmap.Binary, blocks: 0, wantErr: bitmap.ErrBlockRange},
		{name: "unknown encoding", enc: bitmap.Encoding(9), blocks: 1, wantErr: bitmap.ErrEncoding},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := bitmap.EncodedLen(tt.enc, tt.blocks)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
