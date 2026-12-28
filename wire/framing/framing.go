// Package framing provides stream helpers over io.Reader and io.Writer, and a
// length-prefix framing layer with strict maximum-frame guards.
//
// The package knows nothing about the payloads it carries: a frame is a byte
// slice preceded by its length, encoded by a [PrefixCodec]. Four codecs ship
// with the package ([Uint16BE], [Uint32BE], [ASCII4] and [BCD2]); callers can
// supply their own.
//
// # Maximum frame size
//
// [ReadFrame] validates the decoded length against the configured maximum
// before allocating anything, so a hostile or corrupt prefix cannot make a
// reader allocate an arbitrary buffer. The default is
// [DefaultMaxFrameSize]; use [WithMaxFrameSize] to change it or
// [WithoutMaxFrameSize] to opt out explicitly.
//
// # What the prefix counts
//
// By default the prefix carries the payload length only, which is what the
// overwhelming majority of deployments use. Links whose prefix counts itself
// as well are handled by [WithInclusiveLength].
package framing

import (
	"errors"
	"fmt"
	"io"
)

// Sentinel errors returned by this package. Every error produced here wraps one
// of them, or an io error, so callers can classify failures with errors.Is.
var (
	// ErrFrameTooLarge reports a frame larger than the configured maximum. It
	// is returned before any payload buffer is allocated.
	ErrFrameTooLarge = errors.New("framing: frame exceeds maximum size")
	// ErrInvalidPrefix reports a length prefix that is malformed for its
	// codec, such as a non-digit under ASCII4 or a non-decimal nibble under
	// BCD2.
	ErrInvalidPrefix = errors.New("framing: invalid length prefix")
	// ErrPrefixOverflow reports a payload length the prefix codec cannot
	// represent.
	ErrPrefixOverflow = errors.New("framing: length not representable by prefix codec")
	// ErrNegativeLength reports a negative byte count.
	ErrNegativeLength = errors.New("framing: negative length")
)

// ReadExact reads exactly n bytes from r.
//
// It returns io.EOF unwrapped when r was already at end of stream and no byte
// could be read, and io.ErrUnexpectedEOF when the stream ended after a partial
// read. n must not be negative; n == 0 returns an empty slice.
func ReadExact(r io.Reader, n int) ([]byte, error) {
	if n < 0 {
		return nil, fmt.Errorf("%w: %d bytes requested", ErrNegativeLength, n)
	}
	buf := make([]byte, n)
	if n == 0 {
		return buf, nil
	}
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// WriteAll writes the whole of b to w, looping over short writes. It returns
// io.ErrShortWrite when w accepts no byte without reporting an error.
func WriteAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if n < 0 || n > len(b) {
			return fmt.Errorf("%w: writer reported %d of %d bytes", io.ErrShortWrite, n, len(b))
		}
		b = b[n:]
		if err != nil {
			return err
		}
		if n == 0 && len(b) > 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}
