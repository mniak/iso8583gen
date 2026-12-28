package iso8583_test

import (
	"fmt"

	"github.com/mniak/iso8583gen/iso8583"
	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
)

func ExampleScanner() {
	spec := &iso8583.Spec{
		Name: "Echo", MTI: "0800", MTIEncoding: format.ASCII, Bitmap: bitmap.Hex,
		Fields: map[int]*iso8583.FieldSpec{
			11: {Name: "stan", Number: 11, Kind: iso8583.Scalar, Class: format.ClassNumeric, Length: format.Fixed(6), Encoding: format.ASCII},
		},
	}
	s := iso8583.NewScanner(spec, []byte("0800"+"0020000000000000"+"123456"))
	for s.Scan() {
		if s.Field() == 11 {
			fmt.Printf("%s STAN %s\n", s.MTI(), s.Bytes())
			break
		}
	}
	if err := s.Err(); err != nil {
		panic(err)
	}
	// Output: 0800 STAN 123456
}
