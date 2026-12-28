package bitmap

import "errors"

// Sentinel errors returned by this package. Every error produced here wraps one
// of them, so callers can classify failures with errors.Is.
var (
	// ErrPositionRange reports a position outside the 1..MaxPositions range.
	ErrPositionRange = errors.New("bitmap: position out of range")
	// ErrBlockRange reports a block count outside the 1..MaxBlocks range.
	ErrBlockRange = errors.New("bitmap: block count out of range")
	// ErrEncoding reports an unknown Encoding value.
	ErrEncoding = errors.New("bitmap: unknown encoding")
	// ErrTruncated reports input shorter than the requested number of blocks.
	ErrTruncated = errors.New("bitmap: truncated input")
	// ErrBlockAlignment reports input whose length is not a whole number of
	// encoded blocks.
	ErrBlockAlignment = errors.New("bitmap: input is not a whole number of blocks")
	// ErrInvalidHex reports a byte that is not a hexadecimal digit in the
	// encoding being decoded.
	ErrInvalidHex = errors.New("bitmap: invalid hexadecimal digit")
	// ErrContinuation reports a continuation policy that cannot be satisfied,
	// either because it requires more blocks than a Bitmap can hold or because
	// it does not cover every block boundary.
	ErrContinuation = errors.New("bitmap: continuation policy out of range")
)
