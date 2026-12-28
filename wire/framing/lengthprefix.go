package framing

import (
	"errors"
	"fmt"
	"io"
)

// DefaultMaxFrameSize is the maximum payload size a Framer accepts unless
// WithMaxFrameSize or WithoutMaxFrameSize says otherwise.
const DefaultMaxFrameSize = 1 << 20

// Framer reads and writes length-prefixed frames on a stream.
//
// A Framer holds no per-stream state, so one value can serve any number of
// readers and writers, including concurrently, as long as each stream is used
// by a single goroutine.
type Framer interface {
	// ReadFrame reads one frame and returns its payload.
	//
	// It returns io.EOF unwrapped when the stream ends cleanly before the
	// first prefix byte, which is how a caller detects the end of a frame
	// sequence. A stream that ends anywhere else inside a frame yields an
	// error wrapping io.ErrUnexpectedEOF.
	ReadFrame(r io.Reader) ([]byte, error)
	// WriteFrame writes payload preceded by its length prefix. A nil or empty
	// payload writes a zero-length frame.
	WriteFrame(w io.Writer, payload []byte) error
	// MaxFrameSize returns the largest payload the Framer accepts, or 0 when
	// the guard is disabled.
	MaxFrameSize() int
}

// Option configures a Framer built by LengthPrefix.
type Option func(*framerConfig)

type framerConfig struct {
	maxFrameSize int
	inclusive    bool
}

// WithMaxFrameSize sets the largest payload the Framer accepts, in bytes. A
// frame announcing more is rejected with ErrFrameTooLarge before any payload
// buffer is allocated, and WriteFrame refuses to write one. Values below 1 are
// ignored, leaving the current setting in place; use WithoutMaxFrameSize to
// remove the guard.
func WithMaxFrameSize(n int) Option {
	return func(c *framerConfig) {
		if n >= 1 {
			c.maxFrameSize = n
		}
	}
}

// WithoutMaxFrameSize removes the maximum-frame guard, letting a frame be as
// large as its prefix codec can express. Use it only on trusted streams: a
// corrupt Uint32BE prefix then asks the reader for up to 4 GiB.
func WithoutMaxFrameSize() Option {
	return func(c *framerConfig) {
		c.maxFrameSize = 0
	}
}

// WithInclusiveLength makes the prefix value count the prefix bytes themselves
// in addition to the payload, as some mainframe links require. Without it, the
// default, the prefix carries the payload length alone.
//
// A frame whose inclusive length is smaller than the prefix width is rejected
// with ErrInvalidPrefix.
func WithInclusiveLength() Option {
	return func(c *framerConfig) {
		c.inclusive = true
	}
}

// LengthPrefix returns a Framer that prefixes every payload with its length,
// encoded by codec.
//
// The returned Framer enforces DefaultMaxFrameSize and treats the prefix as
// the payload length only; see WithMaxFrameSize, WithoutMaxFrameSize and
// WithInclusiveLength. A nil codec yields a Framer whose methods report
// ErrInvalidPrefix.
func LengthPrefix(codec PrefixCodec, opts ...Option) Framer {
	cfg := framerConfig{maxFrameSize: DefaultMaxFrameSize}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return &lengthPrefixFramer{codec: codec, framerConfig: cfg}
}

type lengthPrefixFramer struct {
	codec PrefixCodec
	framerConfig
}

func (f *lengthPrefixFramer) MaxFrameSize() int { return f.maxFrameSize }

func (f *lengthPrefixFramer) prefixSize() (int, error) {
	if f.codec == nil {
		return 0, fmt.Errorf("%w: no prefix codec configured", ErrInvalidPrefix)
	}
	size := f.codec.Size()
	if size < 1 {
		return 0, fmt.Errorf("%w: prefix codec reports a width of %d bytes", ErrInvalidPrefix, size)
	}
	return size, nil
}

func (f *lengthPrefixFramer) ReadFrame(r io.Reader) ([]byte, error) {
	size, err := f.prefixSize()
	if err != nil {
		return nil, err
	}
	prefix, err := ReadExact(r, size)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("framing: reading %d-byte length prefix: %w", size, err)
	}
	value, err := f.codec.Decode(prefix)
	if err != nil {
		return nil, err
	}
	payloadLen, err := f.payloadLen(value, size)
	if err != nil {
		return nil, err
	}
	payload, err := ReadExact(r, payloadLen)
	if err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, fmt.Errorf("framing: reading %d-byte payload: %w", payloadLen, err)
	}
	return payload, nil
}

func (f *lengthPrefixFramer) WriteFrame(w io.Writer, payload []byte) error {
	size, err := f.prefixSize()
	if err != nil {
		return err
	}
	if f.maxFrameSize > 0 && len(payload) > f.maxFrameSize {
		return fmt.Errorf("%w: payload of %d bytes, maximum is %d",
			ErrFrameTooLarge, len(payload), f.maxFrameSize)
	}
	value := len(payload)
	if f.inclusive {
		value += size
	}
	frame := make([]byte, size+len(payload))
	if err := f.codec.Encode(frame[:size], value); err != nil {
		return err
	}
	copy(frame[size:], payload)
	return WriteAll(w, frame)
}

// payloadLen converts a decoded prefix value into a payload length, applying
// the inclusive-length setting and the maximum-frame guard before the caller
// allocates anything.
func (f *lengthPrefixFramer) payloadLen(value, size int) (int, error) {
	if value < 0 {
		return 0, fmt.Errorf("%w: prefix codec decoded %d", ErrInvalidPrefix, value)
	}
	if f.inclusive {
		if value < size {
			return 0, fmt.Errorf("%w: inclusive length %d is smaller than the %d-byte prefix",
				ErrInvalidPrefix, value, size)
		}
		value -= size
	}
	if f.maxFrameSize > 0 && value > f.maxFrameSize {
		return 0, fmt.Errorf("%w: frame announces %d bytes, maximum is %d",
			ErrFrameTooLarge, value, f.maxFrameSize)
	}
	return value, nil
}
