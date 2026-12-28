package bitmap

import (
	"encoding/binary"
	"fmt"
)

// Encoding selects the wire representation of a bitmap block.
type Encoding int

// Supported block encodings.
const (
	// Binary encodes each block as 8 big-endian bytes.
	Binary Encoding = iota
	// Hex encodes each block as 16 uppercase ASCII hexadecimal digits.
	// Decoding accepts lowercase digits too.
	Hex
	// EBCDICHex encodes each block as the same 16 uppercase hexadecimal
	// digits as Hex, translated to EBCDIC. Decoding accepts both cases.
	EBCDICHex
)

// String returns the schema-language name of the encoding.
func (e Encoding) String() string {
	switch e {
	case Binary:
		return "binary"
	case Hex:
		return "hex"
	case EBCDICHex:
		return "ebcdic_hex"
	default:
		return fmt.Sprintf("Encoding(%d)", int(e))
	}
}

// Valid reports whether the encoding is one of the supported constants.
func (e Encoding) Valid() bool {
	switch e {
	case Binary, Hex, EBCDICHex:
		return true
	default:
		return false
	}
}

// BlockSize returns the number of bytes one block occupies on the wire: 8 for
// Binary and 16 for Hex and EBCDICHex. It returns 0 for an unknown encoding.
func (e Encoding) BlockSize() int {
	switch e {
	case Binary:
		return 8
	case Hex, EBCDICHex:
		return 16
	default:
		return 0
	}
}

func blockSize(e Encoding) (int, error) {
	size := e.BlockSize()
	if size == 0 {
		return 0, fmt.Errorf("%w: %s", ErrEncoding, e)
	}
	return size, nil
}

// EncodedLen returns the number of bytes blocks blocks occupy under enc. It
// returns ErrEncoding for an unknown encoding and ErrBlockRange unless blocks
// is in 1..MaxBlocks.
func EncodedLen(enc Encoding, blocks int) (int, error) {
	size, err := blockSize(enc)
	if err != nil {
		return 0, err
	}
	if blocks < 1 || blocks > MaxBlocks {
		return 0, fmt.Errorf("%w: %d not in 1..%d", ErrBlockRange, blocks, MaxBlocks)
	}
	return size * blocks, nil
}

// Encode returns the wire representation of every block the bitmap currently
// spans, as reported by Blocks.
//
// Encode writes exactly those blocks and sets no indicator bit of its own: a
// protocol that announces trailing blocks through indicator positions must set
// them first, for instance with SetContinuationBits.
func (b Bitmap) Encode(enc Encoding) ([]byte, error) {
	blocks := b.Blocks()
	size, err := EncodedLen(enc, blocks)
	if err != nil {
		return nil, err
	}
	out := make([]byte, size)
	step := enc.BlockSize()
	for block := range blocks {
		encodeBlock(enc, out[block*step:(block+1)*step], b.words[block])
	}
	return out, nil
}

// Decode replaces the bitmap with the blocks decoded from the whole of data,
// which must hold between one and MaxBlocks complete blocks, and returns the
// number of bytes consumed, always len(data).
//
// Use it when the bitmap bytes have already been delimited. Callers reading
// from a larger buffer should use DecodeBlocks when the block count is known
// up front, or DecodeContinued when trailing blocks are announced by indicator
// bits. The bitmap is left untouched when an error is returned.
func (b *Bitmap) Decode(enc Encoding, data []byte) (consumed int, err error) {
	size, err := blockSize(enc)
	if err != nil {
		return 0, err
	}
	if len(data) < size {
		return 0, fmt.Errorf("%w: need %d bytes for one %s block, have %d",
			ErrTruncated, size, enc, len(data))
	}
	if len(data)%size != 0 {
		return 0, fmt.Errorf("%w: %d bytes is not a multiple of %d", ErrBlockAlignment, len(data), size)
	}
	return b.DecodeBlocks(enc, data, len(data)/size)
}

// DecodeBlocks replaces the bitmap with exactly blocks blocks decoded from the
// front of data and returns the number of bytes consumed.
//
// It returns ErrBlockRange unless blocks is in 1..MaxBlocks, ErrTruncated when
// data is too short, and ErrInvalidHex for a non-hexadecimal digit under Hex
// or EBCDICHex. The bitmap is left untouched when an error is returned.
func (b *Bitmap) DecodeBlocks(enc Encoding, data []byte, blocks int) (consumed int, err error) {
	size, err := EncodedLen(enc, blocks)
	if err != nil {
		return 0, err
	}
	if len(data) < size {
		return 0, fmt.Errorf("%w: need %d bytes for %d %s block(s), have %d",
			ErrTruncated, size, blocks, enc, len(data))
	}
	step := enc.BlockSize()
	var out Bitmap
	for block := range blocks {
		word, err := decodeBlock(enc, data[block*step:(block+1)*step], block*step)
		if err != nil {
			return 0, err
		}
		out.words[block] = word
	}
	out.blocks = blocks
	*b = out
	return size, nil
}

// DecodeContinued replaces the bitmap with blocks read one at a time from the
// front of data, asking more after each block whether another one follows, and
// returns the number of bytes consumed. A nil predicate decodes exactly one
// block.
//
// This is how a protocol applies its own chaining rule without this package
// knowing it. The predicate sees the blocks decoded so far, so a rule like
// "position 1 of the first block announces the second, position 65 of the
// second announces the third" is simply ContinuationBits(1, 65).
//
// It returns ErrTruncated when an announced block is not fully present and
// ErrContinuation when the predicate announces a block beyond MaxBlocks. The
// bitmap is left untouched when an error is returned.
func (b *Bitmap) DecodeContinued(enc Encoding, data []byte, more Continuation) (consumed int, err error) {
	step, err := blockSize(enc)
	if err != nil {
		return 0, err
	}
	var out Bitmap
	for blocks := 1; ; blocks++ {
		if blocks > MaxBlocks {
			return 0, fmt.Errorf("%w: a block after block %d was announced", ErrContinuation, MaxBlocks)
		}
		if len(data)-consumed < step {
			return 0, fmt.Errorf("%w: need %d bytes for %s block %d, have %d",
				ErrTruncated, step, enc, blocks, len(data)-consumed)
		}
		word, err := decodeBlock(enc, data[consumed:consumed+step], consumed)
		if err != nil {
			return 0, err
		}
		out.words[blocks-1] = word
		out.blocks = blocks
		consumed += step
		if more == nil || !more(out, blocks) {
			break
		}
	}
	*b = out
	return consumed, nil
}

func encodeBlock(enc Encoding, dst []byte, word uint64) {
	if enc == Binary {
		binary.BigEndian.PutUint64(dst, word)
		return
	}
	for i := range 16 {
		nibble := byte(word>>uint(60-4*i)) & 0x0F
		if enc == EBCDICHex {
			dst[i] = ebcdicHexUpper[nibble]
		} else {
			dst[i] = asciiHexUpper[nibble]
		}
	}
}

func decodeBlock(enc Encoding, src []byte, offset int) (uint64, error) {
	if enc == Binary {
		return binary.BigEndian.Uint64(src), nil
	}
	var word uint64
	for i, c := range src {
		var (
			nibble byte
			ok     bool
		)
		if enc == EBCDICHex {
			nibble, ok = ebcdicHexNibble(c)
		} else {
			nibble, ok = asciiHexNibble(c)
		}
		if !ok {
			return 0, fmt.Errorf("%w: byte %#02x at offset %d is not a %s digit",
				ErrInvalidHex, c, offset+i, enc)
		}
		word = word<<4 | uint64(nibble)
	}
	return word, nil
}
