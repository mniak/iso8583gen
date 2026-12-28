package positional

import (
	"errors"
	"math"
	"testing"

	"github.com/mniak/iso8583gen/wire/format"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMixedMembers(t *testing.T) {
	ll, err := format.VarLen(2, 19, format.ASCII)
	require.NoError(t, err)
	members := []Member{
		{1, "id", Text(format.Fixed(2), format.EBCDIC)},
		{3, "digits", Text(ll, format.BCD)},
		{4, "flags", Bytes(format.Fixed(2), format.Hex)},
		{5, "tail", Text(ll, format.ASCII)},
	}
	c, err := New(members...)
	require.NoError(t, err)
	members[0] = Member{}
	v := map[string]any{"id": "AB", "digits": "123", "flags": []byte{0xff, 1}, "tail": ""}
	wire := []byte("\xc1\xc203\x01\x23FF0100")
	want := []Span{{1, "id", 0, 2}, {3, "digits", 2, 4}, {4, "flags", 6, 4}, {5, "tail", 10, 2}}
	b, spans, err := c.EncodeWithSpans(v)
	require.NoError(t, err)
	assert.Equal(t, wire, b)
	assert.Equal(t, want, spans)
	got, spans, n, err := c.DecodeWithSpans(append(wire, 0xff))
	require.NoError(t, err)
	assert.Equal(t, v, got)
	assert.Equal(t, want, spans)
	assert.Equal(t, len(wire), n)
	for i := range wire {
		_, spans, n, err := c.DecodeWithSpans(wire[:i])
		require.ErrorIs(t, err, format.ErrTruncated)
		var failure *MemberError
		require.ErrorAs(t, err, &failure)
		failed := want[len(spans)]
		assert.Equal(t, failed.Name, failure.Name)
		assert.Equal(t, failed.Offset, failure.Offset)
		assert.Equal(t, failed.Offset, n)
		assert.LessOrEqual(t, n, i)
		assert.Less(t, i, n+failed.Consumed)
	}
}

func TestNested(t *testing.T) {
	one := Text(format.Fixed(1), format.ASCII)
	inner, err := New(Member{1, "tag", one}, Member{2, "data", Bytes(format.Fixed(2), format.Binary)})
	require.NoError(t, err)
	outer, err := New(Member{1, "id", one}, Member{2, "body", inner}, Member{3, "end", one})
	require.NoError(t, err)
	v := map[string]any{"id": "A", "body": map[string]any{"tag": "Z", "data": []byte{1, 2}}, "end": "!"}
	b, err := outer.Encode(v)
	require.NoError(t, err)
	assert.Equal(t, []byte("AZ\x01\x02!"), b)
	got, n, err := outer.Decode(b)
	require.NoError(t, err)
	assert.Equal(t, v, got)
	assert.Equal(t, len(b), n)
	_, n, err = outer.Decode(b[:3])
	require.ErrorIs(t, err, format.ErrTruncated)
	assert.Equal(t, 1, n)
	var parent, child *MemberError
	require.ErrorAs(t, err, &parent)
	require.ErrorAs(t, errors.Unwrap(parent), &child)
	assert.Equal(t, "body", parent.Name)
	assert.Equal(t, "data", child.Name)
	assert.Equal(t, 2, parent.Offset+child.Offset)
}

func TestLayout(t *testing.T) {
	s := Text(format.Fixed(1), format.ASCII)
	first := Member{1, "a", s}
	for _, members := range [][]Member{
		nil, {{0, "a", s}}, {{2, "a", s}}, {{1, "", s}}, {{1, "a", nil}},
		{first, {2, "a", s}}, {first, {1, "b", s}}, {first, {3, "b", s}, {2, "c", s}},
	} {
		_, err := New(members...)
		assert.ErrorIs(t, err, ErrInvalidLayout)
	}
}

func TestInvalidConsumption(t *testing.T) {
	for _, count := range []int{-1, 0, 2, math.MaxInt} {
		bad := format.CustomFuncs{
			DecodeFunc: func([]byte) (any, int, error) { return nil, count, nil },
			EncodeFunc: func(any) ([]byte, error) { return nil, nil },
		}
		c, err := New(Member{1, "id", Text(format.Fixed(1), format.ASCII)}, Member{2, "bad", bad})
		require.NoError(t, err)
		v, n, err := c.Decode([]byte("AB"))
		require.ErrorIs(t, err, ErrInvalidConsumption)
		assert.Nil(t, v)
		assert.Equal(t, 1, n)
		_, err = c.Encode(map[string]any{"id": "A", "bad": nil})
		assert.ErrorIs(t, err, ErrInvalidConsumption)
	}
}

func TestMalformedValues(t *testing.T) {
	l, err := format.VarLen(1, 4, format.ASCII)
	require.NoError(t, err)
	c, err := New(Member{1, "id", Text(format.Fixed(2), format.ASCII)}, Member{2, "digits", Text(l, format.BCD)})
	require.NoError(t, err)
	for input, cause := range map[string]error{"AB5": format.ErrLengthOverflow, "ABx": format.ErrInvalidDigit, "AB2\xfa": format.ErrInvalidDigit} {
		_, n, err := c.Decode([]byte(input))
		require.ErrorIs(t, err, cause)
		assert.Equal(t, 2, n)
		assert.ErrorContains(t, err, `member 2 "digits" at offset 2`)
	}
	for _, tc := range []struct {
		values map[string]any
		cause  error
	}{
		{map[string]any{"id": "AB"}, ErrInvalidValue},
		{map[string]any{"id": "AB", "digits": 123}, ErrInvalidValue},
		{map[string]any{"id": "AB", "digits": "12345"}, format.ErrLengthOverflow},
	} {
		b, spans, err := c.EncodeWithSpans(tc.values)
		require.ErrorIs(t, err, tc.cause)
		assert.Nil(t, b)
		assert.Equal(t, []Span{{1, "id", 0, 2}}, spans)
		assert.ErrorContains(t, err, `member 2 "digits" at offset 2`)
	}
}
