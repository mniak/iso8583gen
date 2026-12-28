package framing_test

import (
	"testing"

	"github.com/mniak/iso8583gen/wire/framing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func allCodecs() []struct {
	name  string
	codec framing.PrefixCodec
	size  int
	max   int
} {
	return []struct {
		name  string
		codec framing.PrefixCodec
		size  int
		max   int
	}{
		{name: "Uint16BE", codec: framing.Uint16BE, size: 2, max: 65535},
		{name: "Uint32BE", codec: framing.Uint32BE, size: 4, max: 1 << 24},
		{name: "ASCII4", codec: framing.ASCII4, size: 4, max: 9999},
		{name: "BCD2", codec: framing.BCD2, size: 2, max: 9999},
	}
}

func TestPrefixCodecSize(t *testing.T) {
	for _, tt := range allCodecs() {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.size, tt.codec.Size())
		})
	}
}

func TestPrefixCodecEncode(t *testing.T) {
	tests := []struct {
		name   string
		codec  framing.PrefixCodec
		length int
		want   []byte
	}{
		{name: "Uint16BE zero", codec: framing.Uint16BE, length: 0, want: []byte{0x00, 0x00}},
		{name: "Uint16BE one", codec: framing.Uint16BE, length: 1, want: []byte{0x00, 0x01}},
		{name: "Uint16BE 258", codec: framing.Uint16BE, length: 258, want: []byte{0x01, 0x02}},
		{name: "Uint16BE maximum", codec: framing.Uint16BE, length: 65535, want: []byte{0xFF, 0xFF}},

		{name: "Uint32BE zero", codec: framing.Uint32BE, length: 0, want: []byte{0, 0, 0, 0}},
		{name: "Uint32BE 66051", codec: framing.Uint32BE, length: 66051, want: []byte{0x00, 0x01, 0x02, 0x03}},

		{name: "ASCII4 zero", codec: framing.ASCII4, length: 0, want: []byte("0000")},
		{name: "ASCII4 seven", codec: framing.ASCII4, length: 7, want: []byte("0007")},
		{name: "ASCII4 1234", codec: framing.ASCII4, length: 1234, want: []byte("1234")},
		{name: "ASCII4 maximum", codec: framing.ASCII4, length: 9999, want: []byte("9999")},

		{name: "BCD2 zero", codec: framing.BCD2, length: 0, want: []byte{0x00, 0x00}},
		{name: "BCD2 seven", codec: framing.BCD2, length: 7, want: []byte{0x00, 0x07}},
		{name: "BCD2 1234", codec: framing.BCD2, length: 1234, want: []byte{0x12, 0x34}},
		{name: "BCD2 maximum", codec: framing.BCD2, length: 9999, want: []byte{0x99, 0x99}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst := make([]byte, tt.codec.Size())
			require.NoError(t, tt.codec.Encode(dst, tt.length))
			assert.Equal(t, tt.want, dst)

			got, err := tt.codec.Decode(dst)
			require.NoError(t, err)
			assert.Equal(t, tt.length, got)
		})
	}
}

func TestPrefixCodecRoundTrip(t *testing.T) {
	for _, tt := range allCodecs() {
		t.Run(tt.name, func(t *testing.T) {
			for _, length := range []int{0, 1, 2, 9, 10, 99, 100, 255, 256, 999, 1000, 9999, tt.max} {
				if length > tt.max {
					continue
				}
				dst := make([]byte, tt.codec.Size())
				require.NoErrorf(t, tt.codec.Encode(dst, length), "length %d", length)

				got, err := tt.codec.Decode(dst)
				require.NoErrorf(t, err, "length %d", length)
				assert.Equal(t, length, got)
			}
		})
	}
}

func TestPrefixCodecEncodeOverflow(t *testing.T) {
	tests := []struct {
		name    string
		codec   framing.PrefixCodec
		length  int
		wantErr error
	}{
		{name: "Uint16BE above maximum", codec: framing.Uint16BE, length: 65536, wantErr: framing.ErrPrefixOverflow},
		{name: "ASCII4 above maximum", codec: framing.ASCII4, length: 10000, wantErr: framing.ErrPrefixOverflow},
		{name: "BCD2 above maximum", codec: framing.BCD2, length: 10000, wantErr: framing.ErrPrefixOverflow},
		{name: "Uint16BE negative", codec: framing.Uint16BE, length: -1, wantErr: framing.ErrNegativeLength},
		{name: "Uint32BE negative", codec: framing.Uint32BE, length: -1, wantErr: framing.ErrNegativeLength},
		{name: "ASCII4 negative", codec: framing.ASCII4, length: -1, wantErr: framing.ErrNegativeLength},
		{name: "BCD2 negative", codec: framing.BCD2, length: -1, wantErr: framing.ErrNegativeLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dst := make([]byte, tt.codec.Size())
			require.ErrorIs(t, tt.codec.Encode(dst, tt.length), tt.wantErr)
		})
	}
}

func TestPrefixCodecDecodeInvalid(t *testing.T) {
	tests := []struct {
		name  string
		codec framing.PrefixCodec
		src   []byte
	}{
		{name: "ASCII4 letter", codec: framing.ASCII4, src: []byte("00A0")},
		{name: "ASCII4 space", codec: framing.ASCII4, src: []byte("  12")},
		{name: "ASCII4 nul", codec: framing.ASCII4, src: []byte{0x00, 0x00, 0x00, 0x00}},
		{name: "BCD2 high nibble above nine", codec: framing.BCD2, src: []byte{0xA0, 0x00}},
		{name: "BCD2 low nibble above nine", codec: framing.BCD2, src: []byte{0x00, 0x0F}},
		{name: "BCD2 both nibbles invalid", codec: framing.BCD2, src: []byte{0xFF, 0xFF}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.codec.Decode(tt.src)
			require.ErrorIs(t, err, framing.ErrInvalidPrefix)
		})
	}
}

func TestBCD2IsPackedDecimalNotBinary(t *testing.T) {
	dst := make([]byte, 2)
	require.NoError(t, framing.BCD2.Encode(dst, 100))
	assert.Equal(t, []byte{0x01, 0x00}, dst, "100 is packed as 0x0100, not 0x0064")
}
