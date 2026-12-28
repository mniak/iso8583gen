package iso8583

import (
	"bytes"
	"io"
	"testing"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/framing"
	"github.com/mniak/iso8583gen/wire/positional"
	"github.com/mniak/iso8583gen/wire/tlv"
	"github.com/stretchr/testify/require"
)

func fixture() *GenericMessage {
	s := &Spec{Name: "Auth", MTI: "0100", Fields: map[int]*FieldSpec{
		2:  {Name: "pan", Length: format.VarLength{Digits: 2, Max: 19, Encoding: format.ASCII}, Class: format.ClassNumeric, Encoding: format.BCD, Sensitive: true},
		11: {Name: "stan", Length: format.Fixed(6), Class: format.ClassNumeric},
		55: {Name: "emv", Kind: TLV, Members: []FieldSpec{{Tag: 0x95, Name: "tvr", Class: format.ClassBinary, Length: format.Fixed(2), Sensitive: true}}},
		70: {Name: "risk", Kind: Custom, CustomKey: "risk"},
	}}
	m := NewGenericMessage(s)
	m.Fields[2] = "123"
	m.Fields[11] = "000123"
	return m
}

func TestWireAndOffsets(t *testing.T) {
	m := fixture()
	b, err := Marshal(m)
	require.NoError(t, err)
	require.Equal(t, []byte("0100\x40\x20\x00\x00\x00\x00\x00\x0003\x01\x23000123"), b)
	s := NewScanner(m.Spec(), b)
	require.NoError(t, s.Err())
	require.Equal(t, "0100", s.MTI())
	require.Equal(t, 4, s.BitmapOffset())
	require.Equal(t, 12, s.HeaderLen())
	require.Equal(t, 2, s.NextField())
	require.True(t, s.Scan())
	require.Equal(t, 12, s.Offset())
	require.Equal(t, 14, s.PayloadOffset())
	require.Equal(t, 16, s.EndOffset())
	require.Same(t, &b[14], &s.Bytes()[0])
	require.Equal(t, 11, s.NextField())
	require.True(t, s.Scan())
	v, err := s.Value()
	require.NoError(t, err)
	require.Equal(t, "000123", v)
	require.False(t, s.Scan())
	require.NoError(t, s.Err())
	for i := range b {
		require.ErrorIs(t, Unmarshal(b[:i], m), ErrTruncated)
	}
	require.ErrorIs(t, Unmarshal(append(b, 1), m), ErrTrailingData)
	require.ErrorIs(t, Unmarshal(b, m, WithMaxMessageSize(len(b)-1)), ErrLengthOverflow)
	b[12] = '2'
	err = Unmarshal(b, m)
	require.ErrorIs(t, err, ErrLengthOverflow)
	var fe *FieldError
	require.ErrorAs(t, err, &fe)
	require.Equal(t, 12, fe.Offset)
	s = NewScanner(m.Spec(), b)
	require.False(t, s.Scan())
	require.ErrorIs(t, s.Err(), ErrLengthOverflow)
	b[0] = '1'
	require.ErrorIs(t, Unmarshal(b, m), ErrInvalidMTI)
	require.ErrorIs(t, Unmarshal(b, m, WithIgnoreMTI()), ErrLengthOverflow)
}

func TestBitmapPolicy(t *testing.T) {
	for _, n := range []int{65, 128, 129, 192} {
		for _, enc := range []bitmap.Encoding{bitmap.Binary, bitmap.Hex, bitmap.EBCDICHex} {
			for _, mt := range []format.Encoding{format.ASCII, format.EBCDICCP037, format.BCD} {
				m := fixture()
				s := m.Spec()
				s.Bitmap = enc
				s.MTIEncoding = mt
				s.Fields[n] = &FieldSpec{Name: "data", Length: format.Fixed(1), Class: format.ClassBinary}
				m.Fields[n] = []byte{0xaa}
				b, err := m.MarshalBinary()
				require.NoError(t, err)
				scan := NewScanner(s, b)
				require.NoError(t, scan.Err())
				require.Equal(t, (n+63)/64, scan.Bitmap().Blocks())
				require.True(t, scan.Bitmap().Has(1))
				require.Equal(t, n == 65 || n > 128, scan.Bitmap().Has(65))
				out := NewGenericMessage(s)
				require.NoError(t, out.UnmarshalBinary(b))
				require.Equal(t, m.Fields, out.Fields)
			}
		}
	}
	m := fixture()
	m.Spec().Fields[65] = m.Spec().Fields[11]
	m.Spec().Fields[140] = m.Spec().Fields[11]
	_, err := Marshal(m)
	require.ErrorIs(t, err, ErrInvalidSpec)
}

func TestCustomRouting(t *testing.T) {
	m := fixture()
	m.Fields[70] = "ok"
	_, err := Marshal(m)
	require.ErrorIs(t, err, ErrUnknownCustomFormat)
	r := format.NewRegistry()
	require.NoError(t, r.Register("risk", positional.Text(format.Fixed(2), format.ASCII)))
	b, err := Marshal(m, WithRegistry(r))
	require.NoError(t, err)
	s := NewScanner(m.Spec(), b)
	require.True(t, s.Scan())
	require.True(t, s.Scan())
	require.Equal(t, 11, s.Field())
	require.True(t, s.Scan())
	require.Equal(t, "ok", string(s.Bytes()))
	_, err = s.Value()
	require.ErrorIs(t, err, ErrUnknownCustomFormat)
	out := NewGenericMessage(m.Spec())
	require.ErrorIs(t, Unmarshal(b, out), ErrUnknownCustomFormat)
	require.Empty(t, out.Fields)
	require.NoError(t, Unmarshal(b, out, WithRegistry(r)))
	require.Equal(t, m.Fields, out.Fields)
}

type recorder struct{ events []Event }

func (r *recorder) OnEncode(e Event) { r.events = append(r.events, e) }
func (r *recorder) OnDecode(e Event) { r.events = append(r.events, e) }
func (r *recorder) OnError(e Event)  { r.events = append(r.events, e) }

func TestNestedObserverAndTLV(t *testing.T) {
	m := fixture()
	spec := m.Spec()
	emv := spec.Fields[55]
	emv.Length = format.VarLength{Digits: 2, Max: 99, Encoding: format.BCD}
	spec.Fields[55] = &FieldSpec{Kind: Struct, Name: "extra", Members: []FieldSpec{
		{Number: 1, Name: "kind", Class: format.ClassNumeric, Length: format.Fixed(2)},
		{Number: 2, Name: "data", Kind: Union, By: &Expr{Op: "field", Name: "kind"}, Arms: []Arm{{When: []*Expr{{Op: "literal", Value: "01"}}, Field: emv}}},
	}}
	tv := TLVValue{Fields: map[string]any{"tvr": []byte{1, 2}}, Unknown: []tlv.Entry{{Tag: 0x9f26, Length: 1, Value: []byte{3}}}}
	m.Fields[55] = map[string]any{"kind": "01", "data": UnionValue{0, tv}}
	obs := &recorder{}
	b, err := Marshal(m, WithObserver(obs), WithRaw())
	require.NoError(t, err)
	out := NewGenericMessage(spec)
	require.NoError(t, Unmarshal(b, out, WithObserver(obs)))
	require.Equal(t, m.Fields, out.Fields)
	again, err := Marshal(out)
	require.NoError(t, err)
	require.Equal(t, b, again)
	require.Error(t, Unmarshal(b[:1], out, WithObserver(obs)))
	require.Len(t, obs.events, 3)
	require.ErrorIs(t, obs.events[2].Err, ErrTruncated)
	ev := obs.events[0]
	require.Equal(t, b, ev.Raw)
	require.Nil(t, obs.events[1].Raw)
	b[0] = '9'
	require.Equal(t, again, ev.Raw)
	red := Redact(ev)
	require.Nil(t, red.Raw)
	require.Equal(t, "***", red.Fields[2])
	require.Equal(t, "123", ev.Fields[2])
	nested := red.Fields[55].(map[string]any)["data"].(UnionValue).Value.(TLVValue)
	require.Equal(t, "***", nested.Fields["tvr"])
	nested.Unknown[0].Value[0] = 0
	require.Equal(t, byte(3), tv.Unknown[0].Value[0])
	require.Equal(t, "pan", RedactWith(func(f *FieldSpec, v any) any { return f.Name })(ev).Fields[2])
	scan := NewScanner(spec, again)
	for scan.Scan() {
		v, err := scan.Value()
		require.NoError(t, err)
		require.Equal(t, out.Fields[scan.Field()], v)
	}
	require.NoError(t, scan.Err())
}

func TestPredicateAndFallback(t *testing.T) {
	m := fixture()
	first := &Expr{Op: "slice", Left: &Expr{Op: "field", Name: "pan"}, End: 2}
	in := &Expr{Op: "in", Left: first, List: []*Expr{{Op: "literal", Value: "11"}, {Op: "literal", Value: 12}}}
	mti := &Expr{Op: "==", Left: &Expr{Op: "field", Name: "mti"}, Right: &Expr{Op: "literal", Value: "0100"}}
	cond := &Expr{Op: "&&", Left: in, Right: mti}
	f := &FieldSpec{Name: "choice", Kind: Union, Arms: []Arm{{When: []*Expr{cond}, Field: &FieldSpec{Class: format.ClassSignedNumeric, Encoding: format.EBCDICCP037, Length: format.Fixed(4)}}}}
	m.Spec().Fields[30] = f
	m.Fields[30] = UnionValue{0, "C1"}
	b, err := Marshal(m)
	require.NoError(t, err)
	s := NewScanner(m.Spec(), b)
	for s.Scan() {
		if s.Field() == 30 {
			v, err := s.Value()
			require.NoError(t, err)
			require.Equal(t, UnionValue{0, "C001"}, v)
		}
	}
	require.NoError(t, s.Err())
	m.Fields[2] = "999"
	_, err = Marshal(m)
	require.ErrorIs(t, err, ErrNoUnionMatch)
	f.Arms = append(f.Arms, Arm{Field: &FieldSpec{Class: format.ClassBinary, Length: format.Fixed(1), Encoding: format.Hex}})
	_, err = Marshal(m)
	require.ErrorIs(t, err, ErrInvalidValue)
	m.Fields[30] = UnionValue{1, []byte{0xab}}
	b, err = Marshal(m)
	require.NoError(t, err)
	require.Equal(t, "AB", string(b[len(b)-2:]))
	out := NewGenericMessage(m.Spec())
	require.NoError(t, Unmarshal(b, out))
	require.Equal(t, m.Fields, out.Fields)
}

func TestUnbounded(t *testing.T) {
	m := fixture()
	m.Fields[55] = TLVValue{Fields: map[string]any{}}
	m.Spec().Fields[61] = &FieldSpec{Class: format.ClassAlpha, Length: format.Fixed(1)}
	m.Fields[61] = "a"
	_, err := Marshal(m)
	require.ErrorIs(t, err, ErrUnbounded)
	delete(m.Fields, 61)
	b, err := Marshal(m)
	require.NoError(t, err)
	require.NoError(t, Unmarshal(b, m))
}

func TestStreams(t *testing.T) {
	for _, opts := range [][]Option{nil, {WithFramer(framing.LengthPrefix(framing.BCD2))}} {
		var buf bytes.Buffer
		m := fixture()
		enc := NewEncoder(&buf, opts...)
		dec := NewDecoder(&buf, opts...)
		for range 1 + len(opts) {
			require.NoError(t, enc.Encode(m))
		}
		for range 1 + len(opts) {
			out := NewGenericMessage(m.Spec())
			require.NoError(t, dec.Decode(out))
			require.Equal(t, m.Fields, out.Fields)
		}
		require.ErrorIs(t, dec.Decode(m), io.EOF)
	}
}

func FuzzUnmarshal(f *testing.F) {
	m := fixture()
	b, _ := Marshal(m)
	f.Add(b)
	m.Fields[55] = TLVValue{Fields: map[string]any{"tvr": []byte{1, 2}}}
	b, _ = Marshal(m)
	f.Add(b)
	f.Fuzz(func(t *testing.T, data []byte) {
		out := NewGenericMessage(m.Spec())
		if Unmarshal(data, out) == nil {
			wire, err := Marshal(out)
			require.NoError(t, err)
			require.NoError(t, Unmarshal(wire, out))
		}
	})
}

func FuzzScanner(f *testing.F) {
	m := fixture()
	b, _ := Marshal(m)
	f.Add(b)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		s := NewScanner(m.Spec(), data)
		for s.Scan() {
			require.Equal(t, data[s.PayloadOffset():s.EndOffset()], s.Bytes())
			_, _ = s.Value()
		}
		if s.Err() == nil {
			require.Equal(t, len(data), s.EndOffset())
		}
	})
}
