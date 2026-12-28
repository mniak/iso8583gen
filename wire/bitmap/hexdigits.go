package bitmap

// asciiHexUpper maps a nibble to its uppercase ASCII hexadecimal digit.
var asciiHexUpper = [16]byte{
	'0', '1', '2', '3', '4', '5', '6', '7',
	'8', '9', 'A', 'B', 'C', 'D', 'E', 'F',
}

// ebcdicHexUpper maps a nibble to its uppercase EBCDIC hexadecimal digit.
//
// This table is intentionally local to the package. Only the sixteen
// characters 0-9 and A-F are ever translated here, they occupy the same code
// points in CP037 and CP1047, and keeping them inline leaves wire/bitmap free
// of any dependency, including on wire/format.
var ebcdicHexUpper = [16]byte{
	0xF0, 0xF1, 0xF2, 0xF3, 0xF4, 0xF5, 0xF6, 0xF7,
	0xF8, 0xF9, 0xC1, 0xC2, 0xC3, 0xC4, 0xC5, 0xC6,
}

func asciiHexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}

// ebcdicHexNibble decodes an EBCDIC hexadecimal digit: 0xF0..0xF9 for 0-9,
// 0xC1..0xC6 for A-F and 0x81..0x86 for a-f.
func ebcdicHexNibble(c byte) (byte, bool) {
	switch {
	case c >= 0xF0 && c <= 0xF9:
		return c - 0xF0, true
	case c >= 0xC1 && c <= 0xC6:
		return c - 0xC1 + 10, true
	case c >= 0x81 && c <= 0x86:
		return c - 0x81 + 10, true
	}
	return 0, false
}
