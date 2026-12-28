package format

// Side selects which end of a value padding is added to or removed from.
type Side int

const (
	// SideNone adds no padding, so a value must already have the declared
	// length.
	SideNone Side = iota
	// SideLeft pads in front of the value, as the schema's pad left.
	SideLeft
	// SideRight pads after the value, as the schema's pad right.
	SideRight
)

// String returns the schema name of the side.
func (s Side) String() string {
	switch s {
	case SideNone:
		return "none"
	case SideLeft:
		return "left"
	case SideRight:
		return "right"
	default:
		return "unknown"
	}
}

// Padding describes how a fixed-length value is grown to its declared length.
// The zero value adds no padding.
//
// On a bcd encoding the schema's pad attribute selects nibble alignment
// instead; see Alignment and BCDEncoding.
type Padding struct {
	// Side is the end padding is added to.
	Side Side
	// Char is the single byte used as padding.
	Char byte
}

// Apply grows value to n bytes by adding Char on Side.
//
// It returns value unchanged when it already has n bytes, an error wrapping
// ErrLengthOverflow when value is longer than n, and an error wrapping
// ErrInvalidLength when Side is SideNone and value is shorter than n.
func (p Padding) Apply(value []byte, n int) ([]byte, error) {
	switch {
	case len(value) == n:
		return value, nil
	case len(value) > n:
		return nil, &LengthError{
			Op:     "pad",
			Length: len(value),
			Max:    n,
			Err:    ErrLengthOverflow,
		}
	}
	switch p.Side {
	case SideLeft:
		return PadLeft(value, n, p.Char)
	case SideRight:
		return PadRight(value, n, p.Char)
	default:
		return nil, &LengthError{
			Op:     "pad",
			Length: len(value),
			Max:    n,
			Err:    ErrInvalidLength,
		}
	}
}

// Strip removes the padding Apply would have added, returning a sub-slice of
// value. It returns value unchanged when Side is SideNone.
func (p Padding) Strip(value []byte) []byte {
	switch p.Side {
	case SideLeft:
		return UnpadLeft(value, p.Char)
	case SideRight:
		return UnpadRight(value, p.Char)
	default:
		return value
	}
}

// PadLeft returns a slice of n bytes holding value preceded by copies of pad.
// It reports an error wrapping ErrLengthOverflow when value is longer than n,
// and one wrapping ErrInvalidLength when n is negative. The result is value
// itself when no padding is needed.
func PadLeft(value []byte, n int, pad byte) ([]byte, error) {
	if err := checkPad(value, n); err != nil {
		return nil, err
	}
	if len(value) == n {
		return value, nil
	}
	out := make([]byte, n)
	fill := n - len(value)
	for i := range fill {
		out[i] = pad
	}
	copy(out[fill:], value)
	return out, nil
}

// PadRight returns a slice of n bytes holding value followed by copies of pad.
// It reports an error wrapping ErrLengthOverflow when value is longer than n,
// and one wrapping ErrInvalidLength when n is negative. The result is value
// itself when no padding is needed.
func PadRight(value []byte, n int, pad byte) ([]byte, error) {
	if err := checkPad(value, n); err != nil {
		return nil, err
	}
	if len(value) == n {
		return value, nil
	}
	out := make([]byte, n)
	copy(out, value)
	for i := len(value); i < n; i++ {
		out[i] = pad
	}
	return out, nil
}

// UnpadLeft returns value without its leading run of pad bytes. A value made
// entirely of pad bytes yields an empty slice, so callers that need a canonical
// zero must restore it themselves.
func UnpadLeft(value []byte, pad byte) []byte {
	i := 0
	for i < len(value) && value[i] == pad {
		i++
	}
	return value[i:]
}

// UnpadRight returns value without its trailing run of pad bytes. A value made
// entirely of pad bytes yields an empty slice.
func UnpadRight(value []byte, pad byte) []byte {
	i := len(value)
	for i > 0 && value[i-1] == pad {
		i--
	}
	return value[:i]
}

func checkPad(value []byte, n int) error {
	if n < 0 {
		return &LengthError{Op: "pad", Length: n, Err: ErrInvalidLength}
	}
	if len(value) > n {
		return &LengthError{
			Op:     "pad",
			Length: len(value),
			Max:    n,
			Err:    ErrLengthOverflow,
		}
	}
	return nil
}
