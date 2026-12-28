package cards

import (
	"testing"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/tlv"
	"github.com/stretchr/testify/require"
)

func TestRoundTrip(t *testing.T) {
	r := format.NewRegistry()
	require.NoError(t, r.Register("risk", format.CustomFuncs{
		EncodeFunc: func(v any) ([]byte, error) { return []byte{v.(byte)}, nil },
		DecodeFunc: func(data []byte) (any, int, error) {
			if len(data) == 0 {
				return nil, 0, iso8583.ErrTruncated
			}
			return data[0], 1, nil
		},
	}))
	opt := iso8583.WithRegistry(r)
	a := &Authorization{Pan: new(Pan("123")), Proc: new("000000"), Extra: &Extra{Purchase: &Purchase{Id: "ABC", Check: Mac{1, 2}}}, Info: &AuthorizationInfo{Arm1: new("")}, Risk: byte(9), Emv: &Emv{Cryptogram: new(Mac{3, 4}), Unknown: []tlv.Entry{{Tag: 0x95, Length: 1, Value: []byte{7}}}}}
	require.Same(t, a.Spec(), Schema()["Authorization"])
	require.True(t, a.Spec().Fields[FieldAuthorizationPan].Sensitive)
	require.Equal(t, []any{"\"; func init(){} //\n", uint64(11), true}, a.Spec().Fields[48].CustomArgs)
	_, err := a.MarshalBinary()
	require.ErrorIs(t, err, iso8583.ErrUnknownCustomFormat)
	data, err := iso8583.Marshal(a, opt)
	require.NoError(t, err)
	require.Equal(t, []byte{0x01, 0x00, 0xf7}, data[:3])
	require.Equal(t, []byte{3, 0x12, 0x3f}, data[18:21])
	require.Equal(t, []byte{0xc1, 0xc2, 0xc3}, data[27:30])
	var got Authorization
	require.NoError(t, iso8583.Unmarshal(data, &got, opt))
	a.MTI = MTIAuthorization
	require.Equal(t, a, &got)
	require.Equal(t, "ABC", got.Extra.GetPurchase().Id)
	again, err := got.MarshalWithOptions(opt)
	require.NoError(t, err)
	require.Equal(t, data, again)
	a.Extra.Default = new(Mac{8, 9})
	_, err = a.MarshalWithOptions(opt)
	require.ErrorIs(t, err, iso8583.ErrInvalidValue)
	a = &Authorization{Proc: new("990000"), Extra: &Extra{Default: new(Mac{8, 9})}}
	data, err = a.MarshalBinary()
	require.NoError(t, err)
	require.NoError(t, got.UnmarshalBinary(data))
	require.Nil(t, got.Pan)
	require.Equal(t, a.Extra.Default, got.Extra.GetDefault())
	reply := Reply{MTI: MTIReply, Data: &ReplyData{Item: &Purchase{Id: "XYZ", Check: Mac{1, 2}}}}
	data, err = reply.MarshalBinary()
	require.NoError(t, err)
	var decoded Reply
	require.NoError(t, decoded.UnmarshalBinary(data))
	require.Equal(t, reply, decoded)
}
