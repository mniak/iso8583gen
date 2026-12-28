package iso8583

import (
	"io"
	"time"

	"github.com/mniak/iso8583gen/wire/bitmap"
	"github.com/mniak/iso8583gen/wire/format"
	"github.com/mniak/iso8583gen/wire/framing"
)

type config struct {
	registry       *format.Registry
	max            int
	ignoreMTI, raw bool
	observer       Observer
	framer         framing.Framer
}

type Option func(*config)

func options(opts []Option) config {
	c := config{registry: format.DefaultRegistry, max: framing.DefaultMaxFrameSize}
	for _, o := range opts {
		o(&c)
	}
	return c
}

func WithRegistry(r *format.Registry) Option {
	return func(c *config) {
		if r != nil {
			c.registry = r
		}
	}
}
func WithMaxMessageSize(n int) Option {
	return func(c *config) {
		if n > 0 {
			c.max = n
		}
	}
}
func WithIgnoreMTI() Option              { return func(c *config) { c.ignoreMTI = true } }
func WithObserver(o Observer) Option     { return func(c *config) { c.observer = o } }
func WithRaw() Option                    { return func(c *config) { c.raw = true } }
func WithFramer(f framing.Framer) Option { return func(c *config) { c.framer = f } }

func Marshal(v Message, opts ...Option) ([]byte, error) {
	if m, ok := v.(interface {
		MarshalWithOptions(...Option) ([]byte, error)
	}); ok {
		return m.MarshalWithOptions(opts...)
	}
	return v.MarshalBinary()
}
func Unmarshal(data []byte, v Message, opts ...Option) error {
	if m, ok := v.(interface{ UnmarshalWithOptions([]byte, ...Option) error }); ok {
		return m.UnmarshalWithOptions(data, opts...)
	}
	return v.UnmarshalBinary(data)
}

func (m *GenericMessage) MarshalWithOptions(opts ...Option) (data []byte, err error) {
	c := options(opts)
	spec := m.Spec()
	mti := m.MTI
	if mti == "" && spec != nil {
		mti = spec.MTI
	}
	if c.observer != nil {
		start := time.Now()
		defer func() { c.notify("encode", spec, mti, m.Fields, data, start, err) }()
	}
	if err = spec.check(); err != nil {
		return nil, err
	}
	if err = c.checkMTI(spec, mti); err != nil {
		return nil, err
	}
	data, err = spec.mtiCodec().Encode([]byte(mti))
	if err != nil {
		return nil, err
	}
	var bits bitmap.Bitmap
	last := 0
	for n := range m.Fields {
		if spec.Fields[n] == nil {
			return nil, &FieldError{n, 0, ErrInvalidBitmap}
		}
		_ = bits.Set(n)
		last = max(last, n)
	}
	if last > 64 {
		_ = bits.Set(1)
	}
	if last > 128 {
		_ = bits.Set(65)
	}
	header, err := bits.Encode(spec.Bitmap)
	if err != nil {
		return nil, ErrInvalidBitmap
	}
	data = append(data, header...)
	if len(data) > c.max {
		return nil, ErrLengthOverflow
	}
	scope := map[string]any{"mti": mti}
	get := func(name string) (any, error) { return scope[name], nil }
	for n := 2; n <= last; n++ {
		v, ok := m.Fields[n]
		if !ok {
			continue
		}
		f := spec.Fields[n]
		b, err := c.encode(f, v, get, n == last)
		if err != nil {
			return nil, &FieldError{n, len(data), err}
		}
		if len(b) > c.max-len(data) {
			return nil, &FieldError{n, len(data), ErrLengthOverflow}
		}
		data = append(data, b...)
		scope[f.Name] = f.normalized(v)
	}
	return data, nil
}

func (m *GenericMessage) UnmarshalWithOptions(data []byte, opts ...Option) (err error) {
	c := options(opts)
	spec := m.Spec()
	s := Scanner{spec: spec, cfg: c, data: data, values: make(map[int]any)}
	if c.observer != nil {
		start := time.Now()
		defer func() { c.notify("decode", spec, s.mti, s.values, data, start, err) }()
	}
	if err = s.init(); err != nil {
		return err
	}
	for n := s.next(); n != 0; n = s.next() {
		s.field = n
		f := spec.Fields[n]
		if f == nil {
			return &FieldError{n, s.end, ErrInvalidBitmap}
		}
		s.offsets[n] = s.end
		v, used, err := c.decode(f, data[s.end:], s.lookup, n == s.last)
		if err != nil {
			return &FieldError{n, s.end, err}
		}
		s.values[n] = v
		s.end += used
	}
	if s.end != len(data) {
		return ErrTrailingData
	}
	m.MTI, m.Fields = s.mti, s.values
	return nil
}

type Encoder struct {
	w    io.Writer
	opts []Option
	cfg  config
}
type Decoder struct {
	r    io.Reader
	opts []Option
	cfg  config
}

func NewEncoder(w io.Writer, opts ...Option) *Encoder { return &Encoder{w, opts, options(opts)} }

// NewDecoder reads one message to EOF, or successive frames with WithFramer.
func NewDecoder(r io.Reader, opts ...Option) *Decoder { return &Decoder{r, opts, options(opts)} }

func (e *Encoder) Encode(v Message) error {
	data, err := Marshal(v, e.opts...)
	if err != nil {
		return err
	}
	if e.cfg.framer != nil {
		return e.cfg.framer.WriteFrame(e.w, data)
	}
	return framing.WriteAll(e.w, data)
}

func (d *Decoder) Decode(v Message) error {
	var b []byte
	var err error
	if d.cfg.framer != nil {
		b, err = d.cfg.framer.ReadFrame(d.r)
	} else {
		b, err = io.ReadAll(io.LimitReader(d.r, int64(d.cfg.max)+1))
		if err == nil && len(b) == 0 {
			return io.EOF
		}
	}
	if err != nil {
		return err
	}
	if len(b) > d.cfg.max {
		return ErrLengthOverflow
	}
	return Unmarshal(b, v, d.opts...)
}
