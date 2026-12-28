package iso8583

import (
	"errors"
	"fmt"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
)

func (s *Spec) mtiCodec() format.Encoding {
	if s.MTIEncoding != nil {
		return s.MTIEncoding
	}
	return format.ASCII
}

func (s *Spec) check() error {
	if s == nil || s.Tertiary() && s.Fields[65] != nil {
		return ErrInvalidSpec
	}
	for n, f := range s.Fields {
		if n < 2 || n > 192 || f == nil {
			return ErrInvalidSpec
		}
	}
	switch s.mtiCodec().Name() {
	case "ascii", "ebcdic", "bcd":
		return nil
	}
	return ErrInvalidMTI
}

func (c *config) checkMTI(spec *Spec, mti string) error {
	if len(mti) != 4 || format.ClassNumeric.Validate([]byte(mti)) != nil || !c.ignoreMTI && spec.MTI != "" && mti != spec.MTI {
		return ErrInvalidMTI
	}
	return nil
}

// Scanner walks a single frame. Bytes aliases the frame and excludes the
// length prefix. EndOffset is also the insertion point before the next field.
type Scanner struct {
	spec                                                  *Spec
	data                                                  []byte
	cfg                                                   config
	mti                                                   string
	bits                                                  bitmap.Bitmap
	bitmapStart, header, field, last, start, payload, end int
	err                                                   error
	offsets                                               [193]int
	values                                                map[int]any
}

func NewScanner(spec *Spec, data []byte, opts ...Option) *Scanner {
	s := &Scanner{spec: spec, data: data, cfg: options(opts)}
	s.err = s.init()
	return s
}

func (s *Scanner) init() error {
	if err := s.spec.check(); err != nil {
		return err
	}
	if len(s.data) > s.cfg.max {
		return ErrLengthOverflow
	}
	enc := s.spec.mtiCodec()
	n := enc.EncodedLen(4)
	if len(s.data) < n {
		return ErrTruncated
	}
	mti, err := enc.Decode(s.data[:n], 4)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidMTI, err)
	}
	s.mti = string(mti)
	if err = s.cfg.checkMTI(s.spec, s.mti); err != nil {
		return err
	}
	s.bitmapStart = n
	tertiary := s.spec.Tertiary()
	used, err := s.bits.DecodeContinued(s.spec.Bitmap, s.data[n:], func(b bitmap.Bitmap, blocks int) bool {
		return blocks == 1 && b.Has(1) || blocks == 2 && tertiary && b.Has(65)
	})
	if err != nil {
		if errors.Is(err, bitmap.ErrTruncated) {
			err = fmt.Errorf("%w: %w", ErrTruncated, err)
		}
		return fmt.Errorf("%w: %w", ErrInvalidBitmap, err)
	}
	s.header = n + used
	s.end = s.header
	for i := s.bits.Len(); i >= 2; i-- {
		if s.bits.Has(i) && !(i == 65 && tertiary) {
			s.last = i
			break
		}
	}
	return nil
}

func (s *Scanner) MTI() string           { return s.mti }
func (s *Scanner) Bitmap() bitmap.Bitmap { return s.bits }
func (s *Scanner) BitmapOffset() int     { return s.bitmapStart }
func (s *Scanner) HeaderLen() int        { return s.header }
func (s *Scanner) Field() int            { return s.field }
func (s *Scanner) Offset() int           { return s.start }
func (s *Scanner) PayloadOffset() int    { return s.payload }
func (s *Scanner) EndOffset() int        { return s.end }
func (s *Scanner) Err() error            { return s.err }
func (s *Scanner) Bytes() []byte {
	if s.field == 0 || s.err != nil {
		return nil
	}
	return s.data[s.payload:s.end:s.end]
}

func (s *Scanner) next() int {
	for n := max(2, s.field+1); n <= s.last; n++ {
		if s.bits.Has(n) && !(n == 65 && s.spec.Tertiary()) {
			return n
		}
	}
	return 0
}

// NextField peeks at the next field number without touching its payload.
func (s *Scanner) NextField() int {
	if s.err != nil {
		return 0
	}
	return s.next()
}

func (s *Scanner) Scan() bool {
	if s.err != nil {
		return false
	}
	n := s.next()
	if n == 0 {
		if s.end != len(s.data) {
			s.err = ErrTrailingData
		}
		return false
	}
	s.field = n
	s.start = s.end
	s.offsets[n] = s.start
	f := s.spec.Fields[n]
	if f == nil {
		s.err = &FieldError{n, s.start, ErrInvalidBitmap}
		return false
	}
	var get lookup
	if f.Length == nil && (f.Kind == Struct || f.Kind == Union) {
		get = s.lookup
	}
	prefix, size, err := s.cfg.skip(f, s.data[s.start:], get, n == s.last)
	if err != nil {
		s.err = &FieldError{n, s.start, err}
		return false
	}
	s.payload = s.start + prefix
	s.end = s.start + size
	return true
}

func (c *config) skip(f *FieldSpec, data []byte, get lookup, last bool) (int, int, error) {
	if f.Length != nil || f.scalar() || f.Kind == TLV {
		p, _, size, err := f.split(data, last)
		return size - len(p), size, err
	}
	switch f.Kind {
	case Union:
		i, err := f.selectArm(get)
		if err != nil {
			return 0, 0, err
		}
		return c.skip(f.Arms[i].Field, data, get, last)
	case Custom:
		if last {
			return 0, len(data), nil
		}
		return 0, 0, ErrUnbounded
	case Struct:
		size := 0
		offsets := make([]int, len(f.Members))
		seen := 0
		var local lookup
		local = func(name string) (any, error) {
			for i := 0; i < seen; i++ {
				m := &f.Members[i]
				if m.Name == name {
					v, _, err := c.decode(m, data[offsets[i]:], local, false)
					return v, err
				}
			}
			return get(name)
		}
		for i := range f.Members {
			m := &f.Members[i]
			offsets[i] = size
			_, used, err := c.skip(m, data[size:], local, last && i == len(f.Members)-1)
			if err != nil {
				return 0, 0, err
			}
			size += used
			seen++
		}
		return 0, size, nil
	}
	return 0, 0, ErrInvalidSpec
}

func (s *Scanner) lookup(name string) (any, error) {
	if name == "mti" {
		return s.mti, nil
	}
	for n, f := range s.spec.Fields {
		if f.Name == name && s.offsets[n] != 0 && n < s.field {
			return s.value(n)
		}
	}
	return nil, nil
}

func (s *Scanner) value(n int) (any, error) {
	if v, ok := s.values[n]; ok {
		return v, nil
	}
	start := s.offsets[n]
	v, used, err := s.cfg.decode(s.spec.Fields[n], s.data[start:], s.lookup, n == s.last)
	if err == nil && n == s.field && start+used != s.end {
		err = ErrTrailingData
	}
	if err != nil {
		return nil, &FieldError{n, start, err}
	}
	if s.values == nil {
		s.values = make(map[int]any)
	}
	s.values[n] = v
	return v, nil
}

func (s *Scanner) Value() (any, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.field == 0 {
		return nil, ErrInvalidValue
	}
	return s.value(s.field)
}
