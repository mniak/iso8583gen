package framing_test

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/mniak/iso8583gen/wire/framing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFramerRoundTrip(t *testing.T) {
	payloads := []struct {
		name string
		size int
	}{
		{name: "empty", size: 0},
		{name: "single byte", size: 1},
		{name: "small", size: 32},
		{name: "exactly the maximum", size: 1024},
	}

	for _, codec := range allCodecs() {
		t.Run(codec.name, func(t *testing.T) {
			for _, tt := range payloads {
				t.Run(tt.name, func(t *testing.T) {
					payload := bytes.Repeat([]byte{0xAB}, tt.size)
					framer := framing.LengthPrefix(codec.codec, framing.WithMaxFrameSize(1024))

					var buf bytes.Buffer
					require.NoError(t, framer.WriteFrame(&buf, payload))
					assert.Equal(t, codec.size+tt.size, buf.Len())

					got, err := framer.ReadFrame(&buf)
					require.NoError(t, err)
					assert.Equal(t, payload, got)
					assert.Zero(t, buf.Len(), "the framer must consume exactly one frame")
				})
			}
		})
	}
}

func TestFramerWireLayout(t *testing.T) {
	tests := []struct {
		name  string
		codec framing.PrefixCodec
		want  []byte
	}{
		{name: "Uint16BE", codec: framing.Uint16BE, want: append([]byte{0x00, 0x03}, "abc"...)},
		{name: "Uint32BE", codec: framing.Uint32BE, want: append([]byte{0x00, 0x00, 0x00, 0x03}, "abc"...)},
		{name: "ASCII4", codec: framing.ASCII4, want: []byte("0003abc")},
		{name: "BCD2", codec: framing.BCD2, want: append([]byte{0x00, 0x03}, "abc"...)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, framing.LengthPrefix(tt.codec).WriteFrame(&buf, []byte("abc")))
			assert.Equal(t, tt.want, buf.Bytes())
		})
	}
}

func TestFramerSequentialFrames(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE)
	payloads := [][]byte{[]byte("first"), {}, []byte("third frame")}

	var buf bytes.Buffer
	for _, payload := range payloads {
		require.NoError(t, framer.WriteFrame(&buf, payload))
	}

	for i, want := range payloads {
		got, err := framer.ReadFrame(&buf)
		require.NoErrorf(t, err, "frame %d", i)
		assert.Equal(t, want, got)
	}

	_, err := framer.ReadFrame(&buf)
	assert.Equal(t, io.EOF, err, "a clean end of stream must be a bare io.EOF")
}

func TestFramerEOFSemantics(t *testing.T) {
	tests := []struct {
		name    string
		codec   framing.PrefixCodec
		stream  []byte
		wantErr error
		bareEOF bool
	}{
		{
			name:    "empty stream",
			codec:   framing.Uint16BE,
			stream:  nil,
			wantErr: io.EOF,
			bareEOF: true,
		},
		{
			name:    "partial prefix",
			codec:   framing.Uint16BE,
			stream:  []byte{0x00},
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "partial ascii prefix",
			codec:   framing.ASCII4,
			stream:  []byte("00"),
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "prefix but no payload",
			codec:   framing.Uint16BE,
			stream:  []byte{0x00, 0x04},
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "partial payload",
			codec:   framing.Uint16BE,
			stream:  []byte{0x00, 0x04, 'a', 'b'},
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "bcd prefix but no payload",
			codec:   framing.BCD2,
			stream:  []byte{0x00, 0x10},
			wantErr: io.ErrUnexpectedEOF,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			framer := framing.LengthPrefix(tt.codec)

			got, err := framer.ReadFrame(bytes.NewReader(tt.stream))
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, got)
			if tt.bareEOF {
				assert.Equal(t, io.EOF, err, "callers compare the end of a frame sequence against io.EOF")
			} else {
				assert.NotEqual(t, io.EOF, err)
			}
		})
	}
}

func TestFramerMaxFrameSize(t *testing.T) {
	tests := []struct {
		name    string
		max     int
		length  int
		wantErr error
	}{
		{name: "below the maximum", max: 16, length: 15},
		{name: "at the maximum", max: 16, length: 16},
		{name: "one byte above the maximum", max: 16, length: 17, wantErr: framing.ErrFrameTooLarge},
		{name: "far above the maximum", max: 16, length: 60000, wantErr: framing.ErrFrameTooLarge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			framer := framing.LengthPrefix(framing.Uint16BE, framing.WithMaxFrameSize(tt.max))
			assert.Equal(t, tt.max, framer.MaxFrameSize())

			prefix := make([]byte, 2)
			require.NoError(t, framing.Uint16BE.Encode(prefix, tt.length))

			// Only the prefix is fed to the reader: a rejected frame must be
			// refused on the strength of its prefix alone, before allocating.
			got, err := framer.ReadFrame(bytes.NewReader(prefix))
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.ErrorIs(t, err, io.ErrUnexpectedEOF, "an accepted frame goes on to read its payload")
		})
	}
}

func TestFramerMaxFrameSizeRejectsOversizedWrite(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE, framing.WithMaxFrameSize(8))

	var buf bytes.Buffer
	err := framer.WriteFrame(&buf, bytes.Repeat([]byte{0x01}, 9))
	require.ErrorIs(t, err, framing.ErrFrameTooLarge)
	assert.Zero(t, buf.Len(), "nothing is written when the payload is rejected")
}

func TestFramerDefaultMaxFrameSize(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint32BE)
	assert.Equal(t, framing.DefaultMaxFrameSize, framer.MaxFrameSize())

	prefix := make([]byte, 4)
	require.NoError(t, framing.Uint32BE.Encode(prefix, framing.DefaultMaxFrameSize+1))

	_, err := framer.ReadFrame(bytes.NewReader(prefix))
	require.ErrorIs(t, err, framing.ErrFrameTooLarge)
}

func TestFramerWithMaxFrameSizeIgnoresNonPositive(t *testing.T) {
	for _, n := range []int{0, -1} {
		framer := framing.LengthPrefix(framing.Uint16BE, framing.WithMaxFrameSize(n))
		assert.Equal(t, framing.DefaultMaxFrameSize, framer.MaxFrameSize())
	}
}

func TestFramerWithoutMaxFrameSize(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE, framing.WithoutMaxFrameSize())
	assert.Zero(t, framer.MaxFrameSize())

	payload := bytes.Repeat([]byte{0x7F}, framing.DefaultMaxFrameSize+1024)

	var buf bytes.Buffer
	require.NoError(t, framing.LengthPrefix(framing.Uint32BE, framing.WithoutMaxFrameSize()).
		WriteFrame(&buf, payload))

	got, err := framing.LengthPrefix(framing.Uint32BE, framing.WithoutMaxFrameSize()).ReadFrame(&buf)
	require.NoError(t, err)
	assert.Equal(t, payload, got)
}

func TestFramerInclusiveLength(t *testing.T) {
	tests := []struct {
		name  string
		codec framing.PrefixCodec
		want  []byte
	}{
		{name: "Uint16BE", codec: framing.Uint16BE, want: append([]byte{0x00, 0x05}, "abc"...)},
		{name: "ASCII4", codec: framing.ASCII4, want: []byte("0007abc")},
		{name: "BCD2", codec: framing.BCD2, want: append([]byte{0x00, 0x05}, "abc"...)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			framer := framing.LengthPrefix(tt.codec, framing.WithInclusiveLength())

			var buf bytes.Buffer
			require.NoError(t, framer.WriteFrame(&buf, []byte("abc")))
			assert.Equal(t, tt.want, buf.Bytes())

			got, err := framer.ReadFrame(&buf)
			require.NoError(t, err)
			assert.Equal(t, []byte("abc"), got)
		})
	}
}

func TestFramerInclusiveLengthUnderflow(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE, framing.WithInclusiveLength())

	for _, value := range []int{0, 1} {
		prefix := make([]byte, 2)
		require.NoError(t, framing.Uint16BE.Encode(prefix, value))

		_, err := framer.ReadFrame(bytes.NewReader(prefix))
		require.ErrorIsf(t, err, framing.ErrInvalidPrefix, "inclusive length %d", value)
	}
}

func TestFramerInclusiveLengthEmptyPayload(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE, framing.WithInclusiveLength())

	var buf bytes.Buffer
	require.NoError(t, framer.WriteFrame(&buf, nil))
	assert.Equal(t, []byte{0x00, 0x02}, buf.Bytes())

	got, err := framer.ReadFrame(&buf)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestFramerInvalidPrefixOnRead(t *testing.T) {
	tests := []struct {
		name   string
		codec  framing.PrefixCodec
		stream []byte
	}{
		{name: "ASCII4 non-digit", codec: framing.ASCII4, stream: []byte("00X4abcd")},
		{name: "BCD2 non-decimal nibble", codec: framing.BCD2, stream: []byte{0x0A, 0x00, 'a'}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := framing.LengthPrefix(tt.codec).ReadFrame(bytes.NewReader(tt.stream))
			require.ErrorIs(t, err, framing.ErrInvalidPrefix)
		})
	}
}

func TestFramerReadAcrossShortReads(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE)
	payload := []byte("delivered one byte at a time")

	var buf bytes.Buffer
	require.NoError(t, framer.WriteFrame(&buf, payload))

	got, err := framer.ReadFrame(&byteAtATimeReader{data: buf.Bytes()})
	require.NoError(t, err)
	assert.Equal(t, payload, got)
}

func TestFramerWriteAcrossPartialWrites(t *testing.T) {
	framer := framing.LengthPrefix(framing.ASCII4)
	payload := []byte("written one byte at a time")

	w := &byteAtATimeWriter{}
	require.NoError(t, framer.WriteFrame(w, payload))
	assert.Equal(t, 4+len(payload), w.calls, "one Write call per byte, prefix included")

	got, err := framer.ReadFrame(bytes.NewReader(w.written.Bytes()))
	require.NoError(t, err)
	assert.Equal(t, payload, got)
}

func TestFramerWritePropagatesWriterError(t *testing.T) {
	framer := framing.LengthPrefix(framing.Uint16BE)

	err := framer.WriteFrame(&errWriter{accept: 1, err: errWriterFailed}, []byte("abc"))
	require.ErrorIs(t, err, errWriterFailed)
}

func TestFramerWriteRejectsUnrepresentableLength(t *testing.T) {
	framer := framing.LengthPrefix(framing.BCD2, framing.WithMaxFrameSize(70000))

	var buf bytes.Buffer
	err := framer.WriteFrame(&buf, bytes.Repeat([]byte{0x00}, 10000))
	require.ErrorIs(t, err, framing.ErrPrefixOverflow)
	assert.Zero(t, buf.Len())
}

func TestFramerNilCodec(t *testing.T) {
	framer := framing.LengthPrefix(nil)

	_, err := framer.ReadFrame(bytes.NewReader([]byte{0x00, 0x00}))
	require.ErrorIs(t, err, framing.ErrInvalidPrefix)

	require.ErrorIs(t, framer.WriteFrame(&bytes.Buffer{}, []byte("abc")), framing.ErrInvalidPrefix)
}

type zeroWidthCodec struct{}

func (zeroWidthCodec) Size() int                      { return 0 }
func (zeroWidthCodec) Encode(dst []byte, n int) error { return nil }
func (zeroWidthCodec) Decode(src []byte) (int, error) { return 0, nil }

func TestFramerZeroWidthCodec(t *testing.T) {
	framer := framing.LengthPrefix(zeroWidthCodec{})

	_, err := framer.ReadFrame(bytes.NewReader([]byte{0x00}))
	require.ErrorIs(t, err, framing.ErrInvalidPrefix)
	require.ErrorIs(t, framer.WriteFrame(&bytes.Buffer{}, nil), framing.ErrInvalidPrefix)
}

type negativeCodec struct{}

func (negativeCodec) Size() int                      { return 1 }
func (negativeCodec) Encode(dst []byte, n int) error { return nil }
func (negativeCodec) Decode(src []byte) (int, error) { return -1, nil }

func TestFramerRejectsNegativeDecodedLength(t *testing.T) {
	_, err := framing.LengthPrefix(negativeCodec{}).ReadFrame(bytes.NewReader([]byte{0x00}))
	require.ErrorIs(t, err, framing.ErrInvalidPrefix)
}

func TestFramerErrorsAreWrapped(t *testing.T) {
	_, err := framing.LengthPrefix(framing.Uint16BE).ReadFrame(bytes.NewReader([]byte{0x00}))
	require.Error(t, err)
	assert.True(t, errors.Is(err, io.ErrUnexpectedEOF))
	assert.Contains(t, err.Error(), "length prefix")
}
