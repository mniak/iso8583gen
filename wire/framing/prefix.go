package framing

import (
	"encoding/binary"
	"fmt"
	"math"
)

// PrefixCodec encodes and decodes the length prefix of a frame.
//
// Implementations must be safe for concurrent use and stateless: Size reports
// a fixed width, Encode fills exactly that many bytes, and Decode reads
// exactly that many. Encode must reject a length it cannot represent with an
// error wrapping ErrPrefixOverflow, and Decode must reject a malformed prefix
// with an error wrapping ErrInvalidPrefix.
type PrefixCodec interface {
	// Size returns the fixed width of the prefix in bytes.
	Size() int
	// Encode writes length into dst, which is exactly Size bytes long.
	Encode(dst []byte, length int) error
	// Decode reads the length from src, which is exactly Size bytes long.
	Decode(src []byte) (int, error)
}

// The prefix codecs provided by this package.
var (
	// Uint16BE is a 2-byte big-endian binary prefix, lengths 0..65535.
	Uint16BE PrefixCodec = uint16BE{}
	// Uint32BE is a 4-byte big-endian binary prefix, lengths 0..4294967295
	// (capped at the largest int on 32-bit platforms).
	Uint32BE PrefixCodec = uint32BE{}
	// ASCII4 is a 4-byte prefix of ASCII decimal digits, lengths 0..9999,
	// zero-padded on the left.
	ASCII4 PrefixCodec = ascii4{}
	// BCD2 is a 2-byte packed-BCD prefix holding a 4-digit decimal length,
	// lengths 0..9999, as used on many mainframe links. A length of 1234
	// encodes as 0x12 0x34.
	BCD2 PrefixCodec = bcd2{}
)

func checkPrefixRange(name string, length, max int) error {
	if length < 0 {
		return fmt.Errorf("%w: %s cannot encode %d", ErrNegativeLength, name, length)
	}
	if length > max {
		return fmt.Errorf("%w: %s cannot encode %d, maximum is %d", ErrPrefixOverflow, name, length, max)
	}
	return nil
}

type uint16BE struct{}

func (uint16BE) Size() int { return 2 }

func (uint16BE) Encode(dst []byte, length int) error {
	if err := checkPrefixRange("Uint16BE", length, math.MaxUint16); err != nil {
		return err
	}
	binary.BigEndian.PutUint16(dst, uint16(length))
	return nil
}

func (uint16BE) Decode(src []byte) (int, error) {
	return int(binary.BigEndian.Uint16(src)), nil
}

type uint32BE struct{}

func (uint32BE) Size() int { return 4 }

func (uint32BE) Encode(dst []byte, length int) error {
	max := math.MaxUint32
	if math.MaxInt < max {
		max = math.MaxInt
	}
	if err := checkPrefixRange("Uint32BE", length, max); err != nil {
		return err
	}
	binary.BigEndian.PutUint32(dst, uint32(length))
	return nil
}

func (uint32BE) Decode(src []byte) (int, error) {
	v := binary.BigEndian.Uint32(src)
	if uint64(v) > uint64(math.MaxInt) {
		return 0, fmt.Errorf("%w: Uint32BE length %d exceeds the largest int", ErrFrameTooLarge, v)
	}
	return int(v), nil
}

type ascii4 struct{}

func (ascii4) Size() int { return 4 }

func (ascii4) Encode(dst []byte, length int) error {
	if err := checkPrefixRange("ASCII4", length, 9999); err != nil {
		return err
	}
	for i := 3; i >= 0; i-- {
		dst[i] = byte('0' + length%10)
		length /= 10
	}
	return nil
}

func (ascii4) Decode(src []byte) (int, error) {
	length := 0
	for i, c := range src {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%w: ASCII4 byte %#02x at offset %d is not a decimal digit",
				ErrInvalidPrefix, c, i)
		}
		length = length*10 + int(c-'0')
	}
	return length, nil
}

type bcd2 struct{}

func (bcd2) Size() int { return 2 }

func (bcd2) Encode(dst []byte, length int) error {
	if err := checkPrefixRange("BCD2", length, 9999); err != nil {
		return err
	}
	dst[0] = byte(length/1000%10<<4 | length/100%10)
	dst[1] = byte(length/10%10<<4 | length%10)
	return nil
}

func (bcd2) Decode(src []byte) (int, error) {
	length := 0
	for i, c := range src {
		hi, lo := c>>4, c&0x0F
		if hi > 9 || lo > 9 {
			return 0, fmt.Errorf("%w: BCD2 byte %#02x at offset %d is not packed decimal",
				ErrInvalidPrefix, c, i)
		}
		length = length*100 + int(hi)*10 + int(lo)
	}
	return length, nil
}
