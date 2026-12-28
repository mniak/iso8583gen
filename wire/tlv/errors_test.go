package tlv_test

import (
	"errors"
	"testing"

	upstream "github.com/mniak/tlv"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/wire/tlv"
)

func TestErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		err  *tlv.Error
		want string
	}{
		{
			name: "decode with a tag",
			err: &tlv.Error{
				Op: "decode", Pos: 7, Tag: 0x9F26, HasTag: true,
				Kind: tlv.ErrTruncated, Err: errors.New("value of 8 bytes announced but only 2 byte(s) remain"),
			},
			want: "tlv decode at offset 7 (tag 9F26): tlv: truncated input: value of 8 bytes announced but only 2 byte(s) remain",
		},
		{
			name: "decode without a tag",
			err:  &tlv.Error{Op: "decode", Pos: 0, Kind: tlv.ErrTruncated},
			want: "tlv decode at offset 0: tlv: truncated input",
		},
		{
			name: "encode",
			err:  &tlv.Error{Op: "encode", Pos: 2, Tag: 0x95, HasTag: true, Kind: tlv.ErrInvalidTag},
			want: "tlv encode of entry 2 (tag 95): tlv: invalid tag",
		},
		{
			name: "configure",
			err:  &tlv.Error{Op: "configure", Kind: tlv.ErrInvalidTag, Err: errors.New("tag width 0 is outside 1..4")},
			want: "tlv configure: tlv: invalid tag: tag width 0 is outside 1..4",
		},
		{
			name: "cause only",
			err:  &tlv.Error{Op: "decode", Err: errors.New("boom")},
			want: "tlv decode at offset 0: boom",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
		})
	}
}

func TestErrorUnwrap(t *testing.T) {
	cause := errors.New("boom")

	tests := []struct {
		name string
		err  *tlv.Error
		want []error
	}{
		{name: "kind and cause", err: &tlv.Error{Kind: tlv.ErrTruncated, Err: cause}, want: []error{tlv.ErrTruncated, cause}},
		{name: "kind only", err: &tlv.Error{Kind: tlv.ErrTruncated}, want: []error{tlv.ErrTruncated}},
		{name: "cause only", err: &tlv.Error{Err: cause}, want: []error{cause}},
		{name: "neither", err: &tlv.Error{}, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Unwrap())
			for _, target := range tt.want {
				assert.ErrorIs(t, tt.err, target)
			}
		})
	}
}

// TestUpstreamErrorsStayReachable checks that a BER failure matches both this
// package's sentinel and the error github.com/mniak/tlv reported, so a caller
// can inspect either.
func TestUpstreamErrorsStayReachable(t *testing.T) {
	tests := []struct {
		name     string
		hex      string
		kind     error
		upstream error
	}{
		{name: "indefinite length", hex: "9F2680", kind: tlv.ErrInvalidLength, upstream: upstream.ErrLengthIndefinite},
		{name: "value shorter than length", hex: "9F26081A2B", kind: tlv.ErrTruncated, upstream: upstream.ErrLengthBiggerThanData},
		{name: "tag too long", hex: "9F8181818100", kind: tlv.ErrInvalidTag, upstream: upstream.ErrTagTooLong},
		{name: "too many length bytes", hex: "9F26850000000005", kind: tlv.ErrInvalidLength, upstream: upstream.ErrLengthFormatError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := tlv.BER().Decode(mustHex(t, tt.hex))
			require.Error(t, err)
			assert.ErrorIs(t, err, tt.kind)
			assert.ErrorIs(t, err, tt.upstream)

			var upstreamErr upstream.TLVDecodeError
			assert.ErrorAs(t, err, &upstreamErr)
		})
	}
}

func TestDecodeFirstReportsUpstreamErrors(t *testing.T) {
	_, _, err := tlv.BER().DecodeFirst(mustHex(t, "9F2680"))
	require.Error(t, err)
	assert.ErrorIs(t, err, tlv.ErrInvalidLength)
	assert.ErrorIs(t, err, upstream.ErrLengthIndefinite)

	var decodeErr *tlv.Error
	require.ErrorAs(t, err, &decodeErr)
	assert.True(t, decodeErr.HasTag)
	assert.Equal(t, tlv.Tag(0x9F26), decodeErr.Tag)
}
