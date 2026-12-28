package tlv

import (
	"encoding/binary"
	"fmt"
)

// Encode writes the entries in the framing of the codec, in the order they are
// given: it never reorders them. Pass the list through [Order] first to get the
// canonical order documented by this package.
//
// Entry.Length may be left at zero; when it is set it must equal
// len(Entry.Value), otherwise encoding fails with [ErrInvalidLength]. In BER
// mode the tag and length bytes are produced by [tlv.TLV.Bytes].
func (c Codec) Encode(entries TLV) ([]byte, error) {
	if err := checkLengths(entries); err != nil {
		return nil, err
	}
	if c.length == LengthBER {
		data, err := entries.Bytes()
		if err != nil {
			return nil, &Error{Op: opEncode, Kind: classify(err), Err: err}
		}
		return data, nil
	}
	return c.encodeFixed(entries)
}

func (c Codec) encodeFixed(entries TLV) ([]byte, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	maxTag := uint64(1)<<(8*c.tagBytes) - 1
	maxLength := c.length.MaxLength()
	width := c.length.Width()

	total := 0
	for i, entry := range entries {
		if entry.Tag == 0 {
			return nil, encodeError(i, entry.Tag, ErrInvalidTag, fmt.Errorf("tag zero cannot be encoded in fixed-width mode"))
		}
		if uint64(entry.Tag) > maxTag {
			return nil, encodeError(i, entry.Tag, ErrInvalidTag, fmt.Errorf("tag does not fit in %d byte(s)", c.tagBytes))
		}
		if len(entry.Value) > maxLength {
			return nil, encodeError(i, entry.Tag, ErrInvalidLength, fmt.Errorf("value of %d bytes exceeds the %s maximum of %d", len(entry.Value), c.length, maxLength))
		}
		total += c.tagBytes + width + len(entry.Value)
	}

	out := make([]byte, 0, total)
	for _, entry := range entries {
		out = appendTag(out, entry.Tag, c.tagBytes)
		out = appendLength(out, len(entry.Value), c.length)
		out = append(out, entry.Value...)
	}
	return out, nil
}

// checkLengths rejects entries whose Length disagrees with their value, so the
// failure names the entry instead of surfacing from deeper in the encoder.
func checkLengths(entries TLV) error {
	for i, entry := range entries {
		if entry.Length != 0 && entry.Length != len(entry.Value) {
			return encodeError(i, entry.Tag, ErrInvalidLength,
				fmt.Errorf("Length is %d but the value has %d bytes", entry.Length, len(entry.Value)))
		}
	}
	return nil
}

func appendTag(dst []byte, tag Tag, width int) []byte {
	for shift := 8 * (width - 1); shift >= 0; shift -= 8 {
		dst = append(dst, byte(uint32(tag)>>uint(shift)))
	}
	return dst
}

// appendLength writes a fixed-width length. The value is validated by the
// caller, so every mode here is total.
func appendLength(dst []byte, length int, mode LengthMode) []byte {
	switch mode {
	case LengthBinary:
		return binary.BigEndian.AppendUint16(dst, uint16(length))
	case LengthBCD:
		return append(dst,
			byte((length/1000%10)<<4|(length/100%10)),
			byte((length/10%10)<<4|(length%10)),
		)
	case LengthASCII:
		start := len(dst)
		dst = append(dst, make([]byte, LengthASCIIDigits)...)
		for i := LengthASCIIDigits - 1; i >= 0; i, length = i-1, length/10 {
			dst[start+i] = byte('0' + length%10)
		}
		return dst
	default:
		return dst
	}
}
