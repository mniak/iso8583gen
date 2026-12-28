package format

// Separators of ISO 8583 class z, track 2 and track 3 data.
const (
	// TrackFieldSeparator is the field separator of track 2 and track 3,
	// written as '=' in character encodings and as nibble 0xD under bcd.
	TrackFieldSeparator byte = '='
	// TrackSeparatorD is the alternative spelling of the field separator
	// used by dialects that write it as the letter 'D'. It shares nibble
	// 0xD with TrackFieldSeparator.
	TrackSeparatorD byte = 'D'
	// TrackStartSentinel is the track 3 start sentinel, written as '^' in
	// character encodings and as nibble 0xC under bcd.
	TrackStartSentinel byte = '^'
)

// Track nibble values used by TrackBCDEncoding.
const (
	// TrackNibbleSeparator is the nibble both '=' and 'D' encode to.
	TrackNibbleSeparator byte = 0x0D
	// TrackNibbleSentinel is the nibble '^' encodes to.
	TrackNibbleSentinel byte = 0x0C
)

func isTrackSeparator(b byte) bool {
	return b == TrackFieldSeparator || b == TrackSeparatorD || b == TrackStartSentinel
}

// TrackBCDEncoding packs ISO 8583 class z track data two characters per wire
// byte: digits become their own nibble, '=' and 'D' become
// TrackNibbleSeparator, and '^' becomes TrackNibbleSentinel.
//
// A declared length counts track characters, so a value of n characters
// occupies (n+1)/2 bytes and an odd n needs one pad nibble, placed according to
// Align exactly as in BCDEncoding.
//
// The mapping is not injective: '=' and 'D' share one nibble, and decoding
// always yields '='. A value spelled with 'D' therefore normalises to '=' on
// the first round trip, after which every further round trip is exact. Use
// Class.Codec to obtain this encoding from a bcd encoding declared on a track
// field.
//
// The zero value is usable: left alignment with a 0x0 pad nibble.
type TrackBCDEncoding struct {
	// Align selects which side the pad nibble of an odd-length value is on.
	Align Alignment
	// PadNibble is the nibble value written as padding. It must be 0x0 to
	// 0xF and defaults to 0x0.
	PadNibble byte
}

// TrackBCD is the ready-to-use packed track encoding with the schema defaults:
// left alignment and a 0x0 pad nibble.
var TrackBCD = TrackBCDEncoding{}

// NewTrackBCD returns a packed track encoding with the given nibble alignment
// and pad nibble. It validates its arguments like NewBCD.
func NewTrackBCD(align Alignment, padNibble byte) (TrackBCDEncoding, error) {
	b, err := NewBCD(align, padNibble)
	if err != nil {
		return TrackBCDEncoding{}, err
	}
	return TrackBCDEncoding{Align: b.Align, PadNibble: b.PadNibble}, nil
}

// Name implements Encoding. Track data packs with the same nibble rules as
// plain packed decimal, so it reports the schema's bcd keyword.
func (TrackBCDEncoding) Name() string { return "bcd" }

// LengthUnit implements Encoding: packed track lengths count characters, one
// nibble each.
func (TrackBCDEncoding) LengthUnit() LengthUnit { return UnitDigit }

// EncodedLen implements Encoding: ceil(characters/2) wire bytes.
func (e TrackBCDEncoding) EncodedLen(units int) int {
	return e.bcd().EncodedLen(units)
}

// Encode implements Encoding. value holds track characters.
func (e TrackBCDEncoding) Encode(value []byte) ([]byte, error) {
	nibbles := make([]byte, len(value))
	for i, b := range value {
		switch {
		case b >= '0' && b <= '9':
			nibbles[i] = b - '0'
		case b == TrackFieldSeparator, b == TrackSeparatorD:
			nibbles[i] = TrackNibbleSeparator
		case b == TrackStartSentinel:
			nibbles[i] = TrackNibbleSentinel
		default:
			return nil, &ContentError{
				Class:    ClassTrack,
				Encoding: "bcd",
				Index:    i,
				Byte:     b,
				Err:      ErrInvalidCharacter,
			}
		}
	}
	return e.bcd().packAligned(nibbles)
}

// Decode implements Encoding. units is the expected track character count.
func (e TrackBCDEncoding) Decode(data []byte, units int) ([]byte, error) {
	nibbles, err := e.bcd().unpackAligned("decode track bcd", data, units)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(nibbles))
	for i, n := range nibbles {
		switch {
		case n <= 9:
			out[i] = '0' + n
		case n == TrackNibbleSeparator:
			out[i] = TrackFieldSeparator
		case n == TrackNibbleSentinel:
			out[i] = TrackStartSentinel
		default:
			return nil, &ContentError{
				Class:    ClassTrack,
				Encoding: "bcd",
				Index:    i,
				Byte:     n,
				Err:      ErrInvalidCharacter,
			}
		}
	}
	return out, nil
}

func (e TrackBCDEncoding) bcd() BCDEncoding {
	return BCDEncoding{Align: e.Align, PadNibble: e.PadNibble}
}
