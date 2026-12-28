package bitmap_test

import (
	"bytes"
	"testing"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isoLike is the chaining rule an ISO 8583 runtime would supply: position 1
// announces a second block, position 65 a third. It lives in the test, not in
// the package, which is the point of the Continuation API.
func isoLike() bitmap.Continuation {
	return bitmap.ContinuationBits(1, 65)
}

func buildChained(t *testing.T, enc bitmap.Encoding, positions []int) []byte {
	t.Helper()
	var b bitmap.Bitmap
	for _, pos := range positions {
		require.NoError(t, b.Set(pos))
	}
	require.NoError(t, b.SetContinuationBits(1, 65))
	encoded, err := b.Encode(enc)
	require.NoError(t, err)
	return encoded
}

func TestDecodeContinued(t *testing.T) {
	tests := []struct {
		name       string
		positions  []int
		wantBlocks int
	}{
		{name: "one block", positions: []int{2, 3, 11}, wantBlocks: 1},
		{name: "two blocks", positions: []int{2, 70}, wantBlocks: 2},
		{name: "three blocks", positions: []int{2, 70, 130}, wantBlocks: 3},
		{name: "three blocks at the edges", positions: []int{64, 128, 192}, wantBlocks: 3},
	}

	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					trailer := []byte("payload")
					encoded := buildChained(t, enc, tt.positions)
					stream := append(append([]byte(nil), encoded...), trailer...)

					var decoded bitmap.Bitmap
					consumed, err := decoded.DecodeContinued(enc, stream, isoLike())
					require.NoError(t, err)
					assert.Equal(t, tt.wantBlocks*enc.BlockSize(), consumed)
					assert.Equal(t, tt.wantBlocks, decoded.Blocks())
					assert.Equal(t, trailer, stream[consumed:])

					for _, pos := range tt.positions {
						assert.Truef(t, decoded.Has(pos), "position %d", pos)
					}

					reEncoded, err := decoded.Encode(enc)
					require.NoError(t, err)
					assert.Equal(t, encoded, reEncoded)
				})
			}
		})
	}
}

func TestDecodeContinuedNilPredicateReadsOneBlock(t *testing.T) {
	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			stream := buildChained(t, enc, []int{2, 70})

			var decoded bitmap.Bitmap
			consumed, err := decoded.DecodeContinued(enc, stream, nil)
			require.NoError(t, err)
			assert.Equal(t, enc.BlockSize(), consumed)
			assert.Equal(t, 1, decoded.Blocks())
			assert.Equal(t, []int{1, 2}, decoded.Positions())
		})
	}
}

func TestDecodeContinuedTruncated(t *testing.T) {
	tests := []struct {
		name      string
		positions []int
		keep      func(blockSize int) int
	}{
		{
			name:      "nothing at all",
			positions: []int{2},
			keep:      func(int) int { return 0 },
		},
		{
			name:      "partial first block",
			positions: []int{2},
			keep:      func(size int) int { return size - 1 },
		},
		{
			name:      "second block announced but absent",
			positions: []int{2, 70},
			keep:      func(size int) int { return size },
		},
		{
			name:      "second block announced but partial",
			positions: []int{2, 70},
			keep:      func(size int) int { return 2*size - 1 },
		},
		{
			name:      "third block announced but absent",
			positions: []int{2, 70, 130},
			keep:      func(size int) int { return 2 * size },
		},
		{
			name:      "third block announced but partial",
			positions: []int{2, 70, 130},
			keep:      func(size int) int { return 3*size - 1 },
		},
	}

	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					full := buildChained(t, enc, tt.positions)
					stream := full[:tt.keep(enc.BlockSize())]

					var decoded bitmap.Bitmap
					consumed, err := decoded.DecodeContinued(enc, stream, isoLike())
					require.ErrorIs(t, err, bitmap.ErrTruncated)
					assert.Zero(t, consumed)
					assert.Equal(t, 1, decoded.Blocks(), "a failed decode must leave the bitmap untouched")
					assert.Empty(t, decoded.Positions())
				})
			}
		})
	}
}

func TestDecodeContinuedBeyondMaxBlocks(t *testing.T) {
	alwaysMore := func(bitmap.Bitmap, int) bool { return true }

	for _, enc := range allEncodings() {
		t.Run(enc.String(), func(t *testing.T) {
			stream := bytes.Repeat([]byte("0"), 8*enc.BlockSize())
			if enc == bitmap.EBCDICHex {
				stream = bytes.Repeat([]byte{0xF0}, 8*enc.BlockSize())
			}

			var decoded bitmap.Bitmap
			_, err := decoded.DecodeContinued(enc, stream, alwaysMore)
			require.ErrorIs(t, err, bitmap.ErrContinuation)
		})
	}
}

func TestDecodeContinuedSeesBlocksDecodedSoFar(t *testing.T) {
	stream := buildChained(t, bitmap.Binary, []int{2, 70, 130})

	type observation struct {
		blocks    int
		positions []int
	}
	var seen []observation

	var decoded bitmap.Bitmap
	consumed, err := decoded.DecodeContinued(bitmap.Binary, stream, func(b bitmap.Bitmap, blocks int) bool {
		seen = append(seen, observation{blocks: blocks, positions: b.Positions()})
		return isoLike()(b, blocks)
	})
	require.NoError(t, err)
	assert.Equal(t, 24, consumed)

	require.Len(t, seen, 3)
	assert.Equal(t, observation{blocks: 1, positions: []int{1, 2}}, seen[0])
	assert.Equal(t, observation{blocks: 2, positions: []int{1, 2, 65, 70}}, seen[1])
	assert.Equal(t, observation{blocks: 3, positions: []int{1, 2, 65, 70, 130}}, seen[2])
}

func TestDecodeContinuedInvalidHex(t *testing.T) {
	for _, enc := range []bitmap.Encoding{bitmap.Hex, bitmap.EBCDICHex} {
		t.Run(enc.String(), func(t *testing.T) {
			stream := buildChained(t, enc, []int{2, 70})
			stream[enc.BlockSize()] = 'Z'

			var decoded bitmap.Bitmap
			_, err := decoded.DecodeContinued(enc, stream, isoLike())
			require.ErrorIs(t, err, bitmap.ErrInvalidHex)
			assert.Contains(t, err.Error(), "offset 16")
		})
	}
}
