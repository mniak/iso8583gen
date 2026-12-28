package bitmap_test

import (
	"testing"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestZeroValueIsOneEmptyBlock(t *testing.T) {
	var b bitmap.Bitmap

	assert.Equal(t, 1, b.Blocks())
	assert.Equal(t, 64, b.Len())
	assert.Empty(t, b.Positions())
	assert.False(t, b.Has(1))

	encoded, err := b.Encode(bitmap.Binary)
	require.NoError(t, err)
	assert.Equal(t, make([]byte, 8), encoded)
}

func TestNew(t *testing.T) {
	tests := []struct {
		name    string
		blocks  int
		wantErr error
	}{
		{name: "one block", blocks: 1},
		{name: "two blocks", blocks: 2},
		{name: "three blocks", blocks: 3},
		{name: "zero", blocks: 0, wantErr: bitmap.ErrBlockRange},
		{name: "negative", blocks: -1, wantErr: bitmap.ErrBlockRange},
		{name: "above maximum", blocks: 4, wantErr: bitmap.ErrBlockRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := bitmap.New(tt.blocks)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.blocks, b.Blocks())
			assert.Equal(t, tt.blocks*bitmap.BlockBits, b.Len())
			assert.Empty(t, b.Positions())
		})
	}
}

func TestSetPositionBoundaries(t *testing.T) {
	tests := []struct {
		name       string
		pos        int
		wantErr    error
		wantBlocks int
	}{
		{name: "first position", pos: 1, wantBlocks: 1},
		{name: "last of first block", pos: 64, wantBlocks: 1},
		{name: "first of second block", pos: 65, wantBlocks: 2},
		{name: "last of second block", pos: 128, wantBlocks: 2},
		{name: "first of third block", pos: 129, wantBlocks: 3},
		{name: "last of third block", pos: 192, wantBlocks: 3},
		{name: "zero", pos: 0, wantErr: bitmap.ErrPositionRange},
		{name: "negative", pos: -1, wantErr: bitmap.ErrPositionRange},
		{name: "past the last block", pos: 193, wantErr: bitmap.ErrPositionRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bitmap.Bitmap
			err := b.Set(tt.pos)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, 1, b.Blocks())
				assert.False(t, b.Has(tt.pos))
				assert.Empty(t, b.Positions())
				return
			}
			require.NoError(t, err)
			assert.True(t, b.Has(tt.pos))
			assert.Equal(t, tt.wantBlocks, b.Blocks())
			assert.Equal(t, []int{tt.pos}, b.Positions())

			require.NoError(t, b.Clear(tt.pos))
			assert.False(t, b.Has(tt.pos))
			assert.Empty(t, b.Positions())
			assert.Equal(t, tt.wantBlocks, b.Blocks(), "Clear must not shrink the bitmap")
		})
	}
}

func TestClearPositionBoundaries(t *testing.T) {
	for _, pos := range []int{0, -1, 193, 1000} {
		var b bitmap.Bitmap
		require.ErrorIs(t, b.Clear(pos), bitmap.ErrPositionRange)
	}
}

func TestHasOutsideCurrentBlocks(t *testing.T) {
	var b bitmap.Bitmap
	require.NoError(t, b.Set(2))

	assert.True(t, b.Has(2))
	assert.False(t, b.Has(65), "position in a block the bitmap does not span")
	assert.False(t, b.Has(0))
	assert.False(t, b.Has(193))
}

func TestPositionsAscending(t *testing.T) {
	tests := []struct {
		name string
		set  []int
		want []int
	}{
		{name: "empty", set: nil, want: nil},
		{name: "single", set: []int{1}, want: []int{1}},
		{
			name: "out of order within a block",
			set:  []int{11, 2, 64, 49},
			want: []int{2, 11, 49, 64},
		},
		{
			name: "across all three blocks",
			set:  []int{192, 129, 128, 65, 64, 1},
			want: []int{1, 64, 65, 128, 129, 192},
		},
		{name: "duplicates collapse", set: []int{7, 7, 7}, want: []int{7}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bitmap.Bitmap
			for _, pos := range tt.set {
				require.NoError(t, b.Set(pos))
			}
			assert.Equal(t, tt.want, b.Positions())
		})
	}
}

func TestGrowNeverShrinks(t *testing.T) {
	var b bitmap.Bitmap
	require.NoError(t, b.Grow(3))
	assert.Equal(t, 3, b.Blocks())

	require.NoError(t, b.Grow(1))
	assert.Equal(t, 3, b.Blocks(), "Grow must not shrink")

	require.ErrorIs(t, b.Grow(4), bitmap.ErrBlockRange)
	require.ErrorIs(t, b.Grow(0), bitmap.ErrBlockRange)
	assert.Equal(t, 3, b.Blocks())
}

func TestCloneIsIndependent(t *testing.T) {
	var original bitmap.Bitmap
	require.NoError(t, original.Set(2))
	require.NoError(t, original.Set(70))

	clone := original.Clone()
	require.NoError(t, clone.Set(3))
	require.NoError(t, clone.Clear(70))

	assert.Equal(t, []int{2, 70}, original.Positions())
	assert.Equal(t, []int{2, 3}, clone.Positions())
	assert.Equal(t, 2, original.Blocks())
	assert.Equal(t, 2, clone.Blocks())
}

func TestContinuationBits(t *testing.T) {
	tests := []struct {
		name      string
		positions []int
		set       []int
		blocks    int
		want      bool
	}{
		{name: "first indicator set", positions: []int{1, 65}, set: []int{1}, blocks: 1, want: true},
		{name: "first indicator clear", positions: []int{1, 65}, set: nil, blocks: 1, want: false},
		{name: "second indicator set", positions: []int{1, 65}, set: []int{1, 65}, blocks: 2, want: true},
		{name: "second indicator clear", positions: []int{1, 65}, set: []int{1}, blocks: 2, want: false},
		{name: "beyond the policy", positions: []int{1, 65}, set: []int{1, 65}, blocks: 3, want: false},
		{name: "no positions", positions: nil, set: []int{1}, blocks: 1, want: false},
		{name: "blocks below one", positions: []int{1}, set: []int{1}, blocks: 0, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bitmap.Bitmap
			for _, pos := range tt.set {
				require.NoError(t, b.Set(pos))
			}
			more := bitmap.ContinuationBits(tt.positions...)
			assert.Equal(t, tt.want, more(b, tt.blocks))
		})
	}
}

func TestContinuationBitsDoesNotAliasCallerSlice(t *testing.T) {
	positions := []int{1, 65}
	more := bitmap.ContinuationBits(positions...)
	positions[0] = 2

	var b bitmap.Bitmap
	require.NoError(t, b.Set(1))
	assert.True(t, more(b, 1))
}

func TestSetContinuationBits(t *testing.T) {
	tests := []struct {
		name      string
		set       []int
		positions []int
		want      []int
		wantErr   error
	}{
		{
			name:      "one block sets nothing",
			set:       []int{2},
			positions: []int{1, 65},
			want:      []int{2},
		},
		{
			name:      "two blocks set the first indicator",
			set:       []int{2, 70},
			positions: []int{1, 65},
			want:      []int{1, 2, 70},
		},
		{
			name:      "three blocks set both indicators",
			set:       []int{2, 70, 130},
			positions: []int{1, 65},
			want:      []int{1, 2, 65, 70, 130},
		},
		{
			name:      "policy too short",
			set:       []int{2, 70},
			positions: nil,
			wantErr:   bitmap.ErrContinuation,
		},
		{
			name:      "invalid indicator position",
			set:       []int{2, 70},
			positions: []int{0},
			wantErr:   bitmap.ErrPositionRange,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b bitmap.Bitmap
			for _, pos := range tt.set {
				require.NoError(t, b.Set(pos))
			}
			err := b.SetContinuationBits(tt.positions...)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, b.Positions())
		})
	}
}
