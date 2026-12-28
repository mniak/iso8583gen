package tlv_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/wire/tlv"
)

func tags(entries tlv.TLV) []tlv.Tag {
	result := make([]tlv.Tag, 0, len(entries))
	for _, e := range entries {
		result = append(result, e.Tag)
	}
	return result
}

// TestUnknownEntriesAreAPlainSlice locks the shape generated code relies on:
// an `Unknown []tlv.Entry` field takes the undeclared entries directly, with no
// conversion, because TLV is an alias of the upstream slice type.
func TestUnknownEntriesAreAPlainSlice(t *testing.T) {
	decoded, _, err := tlv.BER().Decode(mustHex(t, emvField55))
	require.NoError(t, err)

	_, unknownEntries := tlv.Partition(decoded, []tlv.Tag{0x9F26})

	var unknown []tlv.Entry = unknownEntries
	require.Len(t, unknown, 4)

	roundTripped := tlv.Order(append(tlv.TLV{}, unknown...), nil)
	assert.Equal(t, tags(unknownEntries), tags(roundTripped))
}

func TestDeclares(t *testing.T) {
	declared := []tlv.Tag{0x9F26, 0x95}

	assert.True(t, tlv.Declares(declared, 0x9F26))
	assert.True(t, tlv.Declares(declared, 0x95))
	assert.False(t, tlv.Declares(declared, 0x9F27))
	assert.False(t, tlv.Declares(nil, 0x95))
}

func TestPartition(t *testing.T) {
	tests := []struct {
		name          string
		entries       tlv.TLV
		declared      []tlv.Tag
		wantKnown     []tlv.Tag
		wantUnknown   []tlv.Tag
		wantNilKnown  bool
		wantNilUnknow bool
	}{
		{
			name: "declared and undeclared tags",
			entries: tlv.TLV{
				entry(0x9F26, []byte{1}),
				entry(0xDF01, []byte{2}),
				entry(0x95, []byte{3}),
				entry(0xDF02, []byte{4}),
			},
			declared:    []tlv.Tag{0x95, 0x9F26},
			wantKnown:   []tlv.Tag{0x9F26, 0x95},
			wantUnknown: []tlv.Tag{0xDF01, 0xDF02},
		},
		{
			name: "every tag declared",
			entries: tlv.TLV{
				entry(0x9F26, []byte{1}),
				entry(0x95, []byte{2}),
			},
			declared:      []tlv.Tag{0x9F26, 0x95},
			wantKnown:     []tlv.Tag{0x9F26, 0x95},
			wantNilUnknow: true,
		},
		{
			name: "nothing declared",
			entries: tlv.TLV{
				entry(0x9F26, []byte{1}),
			},
			declared:     nil,
			wantUnknown:  []tlv.Tag{0x9F26},
			wantNilKnown: true,
		},
		{
			name:          "no entries",
			entries:       nil,
			declared:      []tlv.Tag{0x95},
			wantNilKnown:  true,
			wantNilUnknow: true,
		},
		{
			name: "repeated declared tag",
			entries: tlv.TLV{
				entry(0x9F26, []byte{1}),
				entry(0x9F26, []byte{2}),
			},
			declared:      []tlv.Tag{0x9F26},
			wantKnown:     []tlv.Tag{0x9F26, 0x9F26},
			wantNilUnknow: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			known, unknown := tlv.Partition(tt.entries, tt.declared)

			if tt.wantNilKnown {
				assert.Nil(t, known)
			} else {
				assert.Equal(t, tt.wantKnown, tags(known))
			}
			if tt.wantNilUnknow {
				assert.Nil(t, unknown)
			} else {
				assert.Equal(t, tt.wantUnknown, tags(unknown))
			}
			assert.Len(t, known, len(known))
			assert.Equal(t, len(tt.entries), len(known)+len(unknown), "no entry is dropped")
		})
	}
}

func TestPartitionKeepsWireOrderWithinEachSide(t *testing.T) {
	entries := tlv.TLV{
		entry(0xDF03, []byte{1}),
		entry(0x95, []byte{2}),
		entry(0xDF01, []byte{3}),
		entry(0x9F26, []byte{4}),
		entry(0xDF02, []byte{5}),
	}

	known, unknown := tlv.Partition(entries, []tlv.Tag{0x9F26, 0x95})
	assert.Equal(t, []tlv.Tag{0x95, 0x9F26}, tags(known))
	assert.Equal(t, []tlv.Tag{0xDF03, 0xDF01, 0xDF02}, tags(unknown))
}

func TestOrder(t *testing.T) {
	tests := []struct {
		name     string
		entries  tlv.TLV
		declared []tlv.Tag
		want     []tlv.Tag
	}{
		{
			name: "declared tags come first, in declaration order",
			entries: tlv.TLV{
				entry(0x5F2A, []byte{1}),
				entry(0xDF01, []byte{2}),
				entry(0x9F26, []byte{3}),
				entry(0x95, []byte{4}),
			},
			declared: []tlv.Tag{0x9F26, 0x95, 0x5F2A},
			want:     []tlv.Tag{0x9F26, 0x95, 0x5F2A, 0xDF01},
		},
		{
			name: "unknown tags keep their wire order",
			entries: tlv.TLV{
				entry(0xDF02, []byte{1}),
				entry(0x95, []byte{2}),
				entry(0xDF01, []byte{3}),
			},
			declared: []tlv.Tag{0x95},
			want:     []tlv.Tag{0x95, 0xDF02, 0xDF01},
		},
		{
			name: "a declared tag absent from the wire is skipped",
			entries: tlv.TLV{
				entry(0x95, []byte{1}),
			},
			declared: []tlv.Tag{0x9F26, 0x95, 0x5F2A},
			want:     []tlv.Tag{0x95},
		},
		{
			name: "a tag repeated in declared is honoured once",
			entries: tlv.TLV{
				entry(0xDF01, []byte{1}),
				entry(0x95, []byte{2}),
			},
			declared: []tlv.Tag{0x95, 0x95},
			want:     []tlv.Tag{0x95, 0xDF01},
		},
		{
			name:     "no entries",
			entries:  nil,
			declared: []tlv.Tag{0x95},
			want:     []tlv.Tag{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ordered := tlv.Order(tt.entries, tt.declared)
			assert.Equal(t, tt.want, tags(ordered))
			assert.Len(t, ordered, len(tt.entries), "ordering is a permutation")
		})
	}
}

// TestOrderKeepsRepeatedTagsStable checks the stability clause of the ordering
// contract: two entries sharing a tag keep their relative wire order.
func TestOrderKeepsRepeatedTagsStable(t *testing.T) {
	entries := tlv.TLV{
		entry(0x9F26, []byte{0xAA}),
		entry(0xDF01, []byte{0xBB}),
		entry(0x9F26, []byte{0xCC}),
		entry(0xDF01, []byte{0xDD}),
	}

	ordered := tlv.Order(entries, []tlv.Tag{0x9F26})
	require.Len(t, ordered, 4)
	assert.Equal(t, []tlv.Tag{0x9F26, 0x9F26, 0xDF01, 0xDF01}, tags(ordered))
	assert.Equal(t, []byte{0xAA}, []byte(ordered[0].Value))
	assert.Equal(t, []byte{0xCC}, []byte(ordered[1].Value))
	assert.Equal(t, []byte{0xBB}, []byte(ordered[2].Value))
	assert.Equal(t, []byte{0xDD}, []byte(ordered[3].Value))
}

// TestUnknownTagPreservationRoundTrip is the lossless round-trip a consumer
// performs: decode, keep the undeclared entries aside, then re-encode in the
// canonical order.
func TestUnknownTagPreservationRoundTrip(t *testing.T) {
	declared := []tlv.Tag{0x9F26, 0x9F27, 0x95, 0x5F2A, 0x9F10}

	codecs := map[string]tlv.Codec{
		"ber":    tlv.BER(),
		"binary": tlv.MustFixed(2, tlv.LengthBinary),
		"bcd":    tlv.MustFixed(2, tlv.LengthBCD),
		"ascii":  tlv.MustFixed(2, tlv.LengthASCII),
	}

	for name, codec := range codecs {
		t.Run(name, func(t *testing.T) {
			onTheWire := tlv.TLV{
				entry(0xDF01, []byte("private")),
				entry(0x9F26, mustHex(t, "1A2B3C4D5E6F7080")),
				entry(0x9F27, mustHex(t, "80")),
				entry(0xDF02, mustHex(t, "FFEE")),
				entry(0x95, mustHex(t, "0000008000")),
				entry(0x5F2A, mustHex(t, "0986")),
				entry(0x9F10, mustHex(t, "06010A03A00000")),
			}
			data, err := codec.Encode(onTheWire)
			require.NoError(t, err)

			decoded, consumed, err := codec.Decode(data)
			require.NoError(t, err)
			require.Equal(t, len(data), consumed)

			known, unknown := tlv.Partition(decoded, declared)
			require.Len(t, known, 5)
			require.Len(t, unknown, 2)
			assert.Equal(t, []tlv.Tag{0xDF01, 0xDF02}, tags(unknown),
				"undeclared tags survive the decode, in wire order")

			reencoded, err := codec.Encode(tlv.Order(decoded, declared))
			require.NoError(t, err)

			again, _, err := codec.Decode(reencoded)
			require.NoError(t, err)
			assert.Equal(t, []tlv.Tag{0x9F26, 0x9F27, 0x95, 0x5F2A, 0x9F10, 0xDF01, 0xDF02}, tags(again))
			assert.Equal(t, []byte("private"), []byte(again[5].Value))
			assert.Equal(t, mustHex(t, "FFEE"), []byte(again[6].Value))

			// The canonical order is a fixed point.
			stable, err := codec.Encode(tlv.Order(again, declared))
			require.NoError(t, err)
			assert.Equal(t, reencoded, stable)
		})
	}
}
