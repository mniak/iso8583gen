package ondari

import (
	"testing"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/stretchr/testify/require"
)

func TestFieldTaggerOpaqueSuffix(t *testing.T) {
	spec := &iso8583.Spec{MTI: "0200", Bitmap: bitmap.Hex, Fields: map[int]*iso8583.FieldSpec{
		2:  {Class: format.ClassNumeric, Encoding: format.ASCII, Length: format.VarLength{Digits: 2, Max: 19, Encoding: format.ASCII}},
		11: {Class: format.ClassNumeric, Encoding: format.ASCII, Length: format.Fixed(6)},
		12: {Kind: iso8583.Custom, CustomKey: "unregistered"},
		13: {Class: format.ClassNumeric, Length: format.Fixed(4)},
	}}
	tagger := FieldTagger{Spec: spec, Field: 11}
	const suffix = "\xff\x000102"
	const original = "0210401800000000000003123" + suffix
	const prefix = "0210403800000000000003123"
	payload := []byte(original)
	inserted, err := tagger.Wrap("000042", payload)
	require.NoError(t, err)
	require.Equal(t, original, string(payload))
	require.Equal(t, prefix+"000042"+suffix, string(inserted))
	replaced, err := tagger.Wrap("001234", inserted)
	require.NoError(t, err)
	require.Equal(t, prefix+"000042"+suffix, string(inserted))
	require.Equal(t, prefix+"001234"+suffix, string(replaced))
	tag, frame, err := tagger.Unwrap(replaced)
	require.NoError(t, err)
	require.Equal(t, "001234", tag)
	require.Equal(t, replaced, frame)
}

func TestFieldTaggerBitmapGrowth(t *testing.T) {
	for _, n := range []int{11, 65, 128, 129, 192} {
		for _, encoding := range []bitmap.Encoding{bitmap.Binary, bitmap.Hex, bitmap.EBCDICHex} {
			spec := &iso8583.Spec{MTI: "0800", MTIEncoding: format.BCD, Bitmap: encoding, Fields: map[int]*iso8583.FieldSpec{
				3: {Class: format.ClassNumeric, Length: format.Fixed(2)},
				n: {Class: format.ClassNumeric, Length: format.Fixed(5), Encoding: format.BCD},
			}}
			m := iso8583.NewGenericMessage(spec)
			m.Fields[3] = "12"
			payload, err := m.MarshalBinary()
			require.NoError(t, err)
			m.Fields[n] = "00123"
			want, err := m.MarshalBinary()
			require.NoError(t, err)
			tagger := FieldTagger{Spec: spec, Field: n}
			got, err := tagger.Wrap("00123", payload)
			require.NoError(t, err)
			require.Equal(t, want, got, "field %d bitmap %v", n, encoding)
			tag, _, err := tagger.Unwrap(got)
			require.NoError(t, err)
			require.Equal(t, "00123", tag)
		}
	}
}

func TestFieldTaggerErrors(t *testing.T) {
	spec := &iso8583.Spec{Bitmap: bitmap.Hex, Fields: map[int]*iso8583.FieldSpec{
		3:  {Class: format.ClassNumeric, Length: format.Fixed(6)},
		11: {Class: format.ClassNumeric, Encoding: format.ASCII, Length: format.Fixed(6)},
		12: {Class: format.ClassNumeric, Length: format.VarLength{Digits: 2, Max: 6, Encoding: format.ASCII}},
		13: {Class: format.ClassBinary, Length: format.Fixed(6)},
	}}
	empty := []byte("02000000000000000000")
	for _, n := range []int{1, 4, 12, 13} {
		_, err := (FieldTagger{Spec: spec, Field: n}).Wrap("000001", empty)
		require.ErrorIs(t, err, iso8583.ErrInvalidSpec)
	}
	tagger := FieldTagger{Spec: spec, Field: 11}
	for _, tag := range []string{"1", "0000001", "00000x"} {
		_, err := tagger.Wrap(tag, empty)
		require.ErrorIs(t, err, iso8583.ErrInvalidValue)
	}
	for _, frame := range []string{string(empty), "0200002000000000000012345x"} {
		_, _, err := tagger.Unwrap([]byte(frame))
		require.Error(t, err)
	}
	for _, frame := range []string{"0200", "02002000000000000000", "02000020000000000000123"} {
		_, err := tagger.Wrap("000001", []byte(frame))
		require.ErrorIs(t, err, iso8583.ErrTruncated)
		_, _, err = tagger.Unwrap([]byte(frame))
		require.ErrorIs(t, err, iso8583.ErrTruncated)
	}
}
