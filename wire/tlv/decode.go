package tlv

import (
	"encoding/binary"
	"fmt"

	"github.com/mniak/tlv"
)

// Decode reads every entry in data and reports how many bytes it consumed.
//
// A TLV sequence has no terminator: it ends where its input ends, so a
// successful Decode consumes all of data and the returned count equals
// len(data). A TLV field embedded in a larger frame is therefore decoded in
// place by passing the sub-slice its length prefix delimits; to walk a sequence
// one entry at a time, use [Codec.DecodeFirst].
//
// Entries are returned in wire order, undeclared tags included, and every
// Entry.Value is a sub-slice of data: nothing is copied and data must not be
// modified while the entries are in use. When decoding fails, the entries read
// before the failure are returned together with the error, and the count is the
// offset the failure was detected at.
//
// In BER mode the work is done by [tlv.ParseBER].
func (c Codec) Decode(data []byte) (TLV, int, error) {
	if c.length == LengthBER {
		entries, err := tlv.ParseBER(data)
		if err != nil {
			offset, tag, hasTag := upstreamPosition(err)
			return entries, offset, &Error{
				Op:     opDecode,
				Pos:    offset,
				Tag:    tag,
				HasTag: hasTag,
				Kind:   classify(err),
				Err:    err,
			}
		}
		return entries, len(data), nil
	}
	return c.decodeFixed(data)
}

// DecodeFirst reads the single entry at the start of data and reports how many
// bytes it occupies, so a caller holding a buffer with trailing content can
// advance through it one entry at a time.
//
// In BER mode the tag is read by [tlv.TagEncoder] and the length and value by
// [tlv.BERLengthEncoder].
func (c Codec) DecodeFirst(data []byte) (Entry, int, error) {
	if c.length == LengthBER {
		return decodeBEREntry(data, 0)
	}
	return c.decodeFixedEntry(data, 0)
}

func (c Codec) decodeFixed(data []byte) (TLV, int, error) {
	var entries TLV
	offset := 0
	for offset < len(data) {
		entry, read, err := c.decodeFixedEntry(data[offset:], offset)
		if err != nil {
			return entries, offset, err
		}
		entries = append(entries, entry)
		offset += read
	}
	return entries, offset, nil
}

func (c Codec) decodeFixedEntry(data []byte, base int) (Entry, int, error) {
	width := c.length.Width()

	if len(data) < c.tagBytes {
		return Entry{}, 0, decodeError(base, ErrTruncated,
			fmt.Errorf("expected a %d-byte tag but only %d byte(s) remain", c.tagBytes, len(data)))
	}
	var tag Tag
	for _, b := range data[:c.tagBytes] {
		tag = tag<<8 | Tag(b)
	}
	if tag == 0 {
		return Entry{}, 0, decodeError(base, ErrInvalidTag,
			fmt.Errorf("tag of %d zero byte(s)", c.tagBytes))
	}

	rest := data[c.tagBytes:]
	if len(rest) < width {
		return Entry{}, 0, decodeTagError(base, tag, ErrTruncated,
			fmt.Errorf("expected a %d-byte %s length but only %d byte(s) remain", width, c.length, len(rest)))
	}
	length, err := decodeLength(rest[:width], c.length)
	if err != nil {
		return Entry{}, 0, decodeTagError(base, tag, ErrInvalidLength, err)
	}

	rest = rest[width:]
	if length > len(rest) {
		return Entry{}, 0, decodeTagError(base, tag, ErrTruncated,
			fmt.Errorf("value of %d bytes announced but only %d byte(s) remain", length, len(rest)))
	}

	entry := Entry{
		Tag:    tag,
		Length: length,
		Value:  rest[:length:length],
	}
	return entry, c.tagBytes + width + length, nil
}

func decodeBEREntry(data []byte, base int) (Entry, int, error) {
	var tag Tag
	tagRead, err := tlv.TagEncoder().Decode(&tag, data)
	if err != nil {
		return Entry{}, 0, decodeError(base, classify(err), err)
	}

	length, value, err := tlv.BERLengthEncoder.Decode(data[tagRead:])
	if err != nil {
		return Entry{}, 0, decodeTagError(base, tag, classify(err), err)
	}

	entry := Entry{
		Tag:    tag,
		Length: length,
		Value:  value,
	}
	return entry, tagRead + berLengthWidth(data[tagRead]) + length, nil
}

// berLengthWidth returns how many bytes a BER definite length field occupies,
// from its first byte. The field itself is parsed and validated by
// [tlv.BERLengthEncoder], which returns the length and the value but not how
// many bytes it read, so only the width is derived here; the caller must have
// decoded the field successfully before calling this.
func berLengthWidth(first byte) int {
	if first < 0x80 {
		return 1
	}
	return 1 + int(first&0x7F)
}

// decodeLength reads a fixed-width length field. raw is exactly
// mode.Width() bytes long.
func decodeLength(raw []byte, mode LengthMode) (int, error) {
	switch mode {
	case LengthBinary:
		return int(binary.BigEndian.Uint16(raw)), nil

	case LengthBCD:
		length := 0
		for _, b := range raw {
			high, low := int(b>>4), int(b&0x0F)
			if high > 9 || low > 9 {
				return 0, fmt.Errorf("% X is not packed BCD", raw)
			}
			length = length*100 + high*10 + low
		}
		return length, nil

	case LengthASCII:
		length := 0
		for _, b := range raw {
			if b < '0' || b > '9' {
				return 0, fmt.Errorf("%q is not a decimal number", raw)
			}
			length = length*10 + int(b-'0')
		}
		return length, nil

	default:
		return 0, fmt.Errorf("unknown length mode %d", int(mode))
	}
}
