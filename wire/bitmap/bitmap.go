// Package bitmap implements a generic presence bitmask over 64, 128 or 192
// bits.
//
// The package deliberately knows nothing about ISO 8583: it has no notion of
// field numbers, reserved bits, secondary or tertiary bitmaps. It stores
// 1-based positions, grows by 64-bit blocks as positions are set, and encodes
// or decodes those blocks as raw binary, ASCII hexadecimal or EBCDIC
// hexadecimal.
//
// Protocols that chain blocks together with an indicator bit ("bit 1 set means
// a second block follows") express that rule as a [Continuation] predicate
// supplied by the caller; see [Bitmap.DecodeContinued] and [ContinuationBits].
// No continuation rule is built into the package.
//
// # Bit order
//
// Position 1 is the most significant bit of the first byte of the first block,
// position 64 the least significant bit of its eighth byte, position 65 the
// most significant bit of the second block, and so on. This is the bit order
// used by every bitmap-based wire protocol the package targets.
//
// # Concurrency
//
// [Bitmap] is a value type with no reference fields: copying it yields a fully
// independent bitmap. It is not safe for concurrent mutation. Callers sharing
// one *Bitmap across goroutines must provide their own synchronisation;
// callers passing Bitmap values around need none.
package bitmap

import (
	"fmt"
	"math/bits"
)

// Block and position limits.
const (
	// BlockBits is the number of positions carried by a single block.
	BlockBits = 64
	// MaxBlocks is the highest number of blocks a Bitmap can hold.
	MaxBlocks = 3
	// MaxPositions is the highest position a Bitmap can hold.
	MaxPositions = BlockBits * MaxBlocks
)

// Bitmap is a presence bitmask addressed by 1-based positions in the range
// 1..MaxPositions.
//
// The zero value is a valid, empty, single-block bitmap. See the package
// documentation for bit order and concurrency notes.
type Bitmap struct {
	words  [MaxBlocks]uint64
	blocks int
}

// New returns an empty Bitmap sized for the given number of blocks. It returns
// ErrBlockRange unless blocks is in 1..MaxBlocks.
func New(blocks int) (Bitmap, error) {
	var b Bitmap
	if err := b.Grow(blocks); err != nil {
		return Bitmap{}, err
	}
	return b, nil
}

// locate maps a 1-based position to its block index and in-block mask.
func locate(pos int) (block int, mask uint64, ok bool) {
	if pos < 1 || pos > MaxPositions {
		return 0, 0, false
	}
	block = (pos - 1) / BlockBits
	mask = uint64(1) << uint(BlockBits-1-(pos-1)%BlockBits)
	return block, mask, true
}

// Blocks reports how many 64-bit blocks the bitmap currently spans. It is
// always at least 1, since a bitmap of zero bits has no wire representation.
func (b Bitmap) Blocks() int {
	if b.blocks < 1 {
		return 1
	}
	return b.blocks
}

// Len reports how many positions the bitmap currently spans, that is
// Blocks times BlockBits.
func (b Bitmap) Len() int {
	return b.Blocks() * BlockBits
}

// Clone returns an independent copy of the bitmap. Bitmap is a value type, so
// plain assignment copies it too; Clone exists to make that explicit at call
// sites that hold a *Bitmap.
func (b Bitmap) Clone() Bitmap {
	return b
}

// Grow widens the bitmap to at least the given number of blocks. It never
// shrinks the bitmap and never clears a position. It returns ErrBlockRange
// unless blocks is in 1..MaxBlocks.
func (b *Bitmap) Grow(blocks int) error {
	if blocks < 1 || blocks > MaxBlocks {
		return fmt.Errorf("%w: %d not in 1..%d", ErrBlockRange, blocks, MaxBlocks)
	}
	if blocks > b.blocks {
		b.blocks = blocks
	}
	return nil
}

// Set marks pos as present, growing the bitmap to the block containing pos. It
// returns ErrPositionRange unless pos is in 1..MaxPositions.
func (b *Bitmap) Set(pos int) error {
	block, mask, ok := locate(pos)
	if !ok {
		return fmt.Errorf("%w: %d not in 1..%d", ErrPositionRange, pos, MaxPositions)
	}
	b.words[block] |= mask
	if block+1 > b.blocks {
		b.blocks = block + 1
	}
	return nil
}

// Clear marks pos as absent. It never changes the number of blocks, so
// clearing the only position of the last block leaves that block in place and
// still encoded. It returns ErrPositionRange unless pos is in
// 1..MaxPositions.
func (b *Bitmap) Clear(pos int) error {
	block, mask, ok := locate(pos)
	if !ok {
		return fmt.Errorf("%w: %d not in 1..%d", ErrPositionRange, pos, MaxPositions)
	}
	b.words[block] &^= mask
	return nil
}

// Has reports whether pos is marked present. Positions outside
// 1..MaxPositions, and positions beyond the blocks the bitmap currently spans,
// report false rather than an error.
func (b Bitmap) Has(pos int) bool {
	block, mask, ok := locate(pos)
	if !ok || block >= b.Blocks() {
		return false
	}
	return b.words[block]&mask != 0
}

// Positions returns every present position in ascending order. It returns nil
// when no position is set.
func (b Bitmap) Positions() []int {
	var out []int
	for block := range b.Blocks() {
		for w := b.words[block]; w != 0; {
			lead := bits.LeadingZeros64(w)
			out = append(out, block*BlockBits+lead+1)
			w &^= uint64(1) << uint(BlockBits-1-lead)
		}
	}
	return out
}

// Continuation reports whether another block follows the blocks decoded so
// far. It receives the bitmap decoded up to this point and the number of
// blocks it holds, and is how a protocol expresses a chaining rule such as
// "an indicator bit in each block announces the next one" without that rule
// living in this package.
type Continuation func(decoded Bitmap, blocks int) bool

// ContinuationBits builds a Continuation driven by one indicator position per
// block boundary: another block follows block n when positions[n-1] is set.
// Boundaries beyond the supplied list stop the chain.
//
// A protocol whose first block announces the second through position 1 and
// whose second announces the third through position 65 passes
// ContinuationBits(1, 65). The positions are the caller's policy; this package
// assigns no meaning to any particular one.
func ContinuationBits(positions ...int) Continuation {
	own := append([]int(nil), positions...)
	return func(decoded Bitmap, blocks int) bool {
		if blocks < 1 || blocks > len(own) {
			return false
		}
		return decoded.Has(own[blocks-1])
	}
}

// SetContinuationBits is the encoding-side counterpart of ContinuationBits: it
// sets positions[n-1] for every block boundary n that an additional block
// follows, given the blocks the bitmap currently spans. A bitmap spanning one
// block sets nothing.
//
// It returns ErrContinuation when the supplied list does not cover every
// boundary that needs an indicator.
func (b *Bitmap) SetContinuationBits(positions ...int) error {
	boundaries := b.Blocks() - 1
	if boundaries > len(positions) {
		return fmt.Errorf("%w: %d block boundaries, %d indicator positions",
			ErrContinuation, boundaries, len(positions))
	}
	for i := range boundaries {
		if err := b.Set(positions[i]); err != nil {
			return err
		}
	}
	return nil
}
