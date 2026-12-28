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

// byteAtATimeWriter accepts a single byte per Write call, exercising the
// short-write loop in WriteAll.
type byteAtATimeWriter struct {
	written bytes.Buffer
	calls   int
}

func (w *byteAtATimeWriter) Write(p []byte) (int, error) {
	w.calls++
	if len(p) == 0 {
		return 0, nil
	}
	w.written.WriteByte(p[0])
	return 1, nil
}

// byteAtATimeReader returns a single byte per Read call.
type byteAtATimeReader struct {
	data []byte
}

func (r *byteAtATimeReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	p[0] = r.data[0]
	r.data = r.data[1:]
	return 1, nil
}

// stallingWriter accepts n bytes in total and then reports 0, nil forever.
type stallingWriter struct {
	remaining int
	written   bytes.Buffer
}

func (w *stallingWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, nil
	}
	n := min(len(p), w.remaining)
	w.written.Write(p[:n])
	w.remaining -= n
	return n, nil
}

type errWriter struct {
	accept int
	err    error
}

func (w *errWriter) Write(p []byte) (int, error) {
	if w.accept <= 0 {
		return 0, w.err
	}
	n := min(len(p), w.accept)
	w.accept -= n
	if w.accept == 0 {
		return n, w.err
	}
	return n, nil
}

var errWriterFailed = errors.New("writer failed")

func TestReadExact(t *testing.T) {
	tests := []struct {
		name    string
		source  []byte
		n       int
		want    []byte
		wantErr error
	}{
		{name: "exact", source: []byte("abcd"), n: 4, want: []byte("abcd")},
		{name: "prefix of a longer stream", source: []byte("abcdef"), n: 4, want: []byte("abcd")},
		{name: "zero bytes", source: []byte("abcd"), n: 0, want: []byte{}},
		{name: "zero bytes on an empty stream", source: nil, n: 0, want: []byte{}},
		{name: "clean eof", source: nil, n: 4, wantErr: io.EOF},
		{name: "eof after a partial read", source: []byte("ab"), n: 4, wantErr: io.ErrUnexpectedEOF},
		{name: "negative", source: []byte("abcd"), n: -1, wantErr: framing.ErrNegativeLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := framing.ReadExact(bytes.NewReader(tt.source), tt.n)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadExactAcrossShortReads(t *testing.T) {
	r := &byteAtATimeReader{data: []byte("abcdef")}

	got, err := framing.ReadExact(r, 6)
	require.NoError(t, err)
	assert.Equal(t, []byte("abcdef"), got)
}

func TestWriteAll(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
	}{
		{name: "empty", payload: nil},
		{name: "single byte", payload: []byte{0x01}},
		{name: "several bytes", payload: []byte("hello framing")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, framing.WriteAll(&buf, tt.payload))
			assert.Equal(t, tt.payload, buf.Bytes())
		})
	}
}

func TestWriteAllWithPartialWrites(t *testing.T) {
	payload := []byte("one byte at a time")
	w := &byteAtATimeWriter{}

	require.NoError(t, framing.WriteAll(w, payload))
	assert.Equal(t, payload, w.written.Bytes())
	assert.Equal(t, len(payload), w.calls, "one Write call per byte")
}

func TestWriteAllShortWrite(t *testing.T) {
	w := &stallingWriter{remaining: 3}

	err := framing.WriteAll(w, []byte("abcdef"))
	require.ErrorIs(t, err, io.ErrShortWrite)
	assert.Equal(t, []byte("abc"), w.written.Bytes())
}

// misbehavingWriter breaks the io.Writer contract by over-reporting how much
// it accepted.
type misbehavingWriter struct {
	report int
}

func (w *misbehavingWriter) Write(p []byte) (int, error) {
	return w.report, nil
}

func TestWriteAllRejectsMisbehavingWriter(t *testing.T) {
	for _, report := range []int{-1, 99} {
		err := framing.WriteAll(&misbehavingWriter{report: report}, []byte("abcdef"))
		require.ErrorIsf(t, err, io.ErrShortWrite, "writer reporting %d", report)
	}
}

func TestWriteAllPropagatesWriterError(t *testing.T) {
	w := &errWriter{accept: 2, err: errWriterFailed}

	err := framing.WriteAll(w, []byte("abcdef"))
	require.ErrorIs(t, err, errWriterFailed)
}
