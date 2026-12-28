package format

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSentinelErrorsAreDistinct(t *testing.T) {
	sentinels := []error{
		ErrInvalidDigit,
		ErrInvalidCharacter,
		ErrInvalidEncoding,
		ErrInvalidClass,
		ErrInvalidLength,
		ErrLengthOverflow,
		ErrTruncated,
		ErrInvalidPad,
		ErrUnknownCustomFormat,
		ErrDuplicateCustomFormat,
	}
	for i, a := range sentinels {
		require.Error(t, a)
		assert.Contains(t, a.Error(), "format: ")
		for j, b := range sentinels {
			if i == j {
				continue
			}
			assert.False(t, errors.Is(a, b), "%v must not match %v", a, b)
		}
	}
}

func TestLengthErrorMessages(t *testing.T) {
	tests := []struct {
		name string
		err  *LengthError
		want string
	}{
		{
			name: "overflow",
			err:  &LengthError{Op: "decode llvar", Length: 37, Max: 19, Err: ErrLengthOverflow},
			want: "format: decode llvar: format: length exceeds maximum: length 37, maximum 19",
		},
		{
			name: "truncated",
			err:  &LengthError{Op: "unframe", Length: 999, Available: 5, Err: ErrTruncated},
			want: "format: unframe: format: truncated data: need 999 bytes, have 5",
		},
		{
			name: "plain",
			err:  &LengthError{Op: "fixed length", Length: -1, Err: ErrInvalidLength},
			want: "format: fixed length: format: invalid length: length -1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
			assert.Equal(t, tt.err.Err, errors.Unwrap(tt.err))
		})
	}
}

func TestContentErrorMessages(t *testing.T) {
	tests := []struct {
		name string
		err  *ContentError
		want string
	}{
		{
			name: "class and encoding",
			err:  &ContentError{Class: ClassTrack, Encoding: "bcd", Index: 2, Byte: 'A', Err: ErrInvalidCharacter},
			want: "format: bcd track: format: invalid character: 0x41 at offset 2",
		},
		{
			name: "class only",
			err:  &ContentError{Class: ClassNumeric, Index: 1, Byte: 'X', Err: ErrInvalidDigit},
			want: "format: numeric: format: invalid digit: 0x58 at offset 1",
		},
		{
			name: "encoding only",
			err:  &ContentError{Encoding: "hex", Index: 0, Byte: 'G', Err: ErrInvalidDigit},
			want: "format: hex: format: invalid digit: 0x47 at offset 0",
		},
		{
			name: "neither",
			err:  &ContentError{Byte: 0x10, Err: ErrInvalidPad},
			want: "format: invalid pad: 0x10 at offset 0",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
			assert.Equal(t, tt.err.Err, errors.Unwrap(tt.err))
		})
	}
}

func TestEncodingErrorMessages(t *testing.T) {
	tests := []struct {
		name string
		err  *EncodingError
		want string
	}{
		{
			name: "class with allowed list",
			err: &EncodingError{
				Class:    ClassSignedNumeric,
				Encoding: "bcd",
				Allowed:  []string{"ascii", "ebcdic"},
				Err:      ErrInvalidEncoding,
			},
			want: `format: signed_numeric: format: invalid encoding: "bcd", allowed: ascii, ebcdic`,
		},
		{
			name: "no class",
			err:  &EncodingError{Encoding: "utf8", Err: ErrInvalidEncoding},
			want: `format: format: invalid encoding: "utf8"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
			assert.Equal(t, tt.err.Err, errors.Unwrap(tt.err))
		})
	}
}
