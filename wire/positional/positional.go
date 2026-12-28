// Package positional encodes and decodes records of consecutive, self-framing members.
package positional

import (
	"errors"
	"fmt"
	"slices"

	"github.com/mniak/iso8583gen/wire/format"
)

var (
	ErrInvalidLayout      = errors.New("positional: invalid layout")
	ErrInvalidValue       = errors.New("positional: invalid value")
	ErrInvalidConsumption = errors.New("positional: invalid byte count")
)

// Member assigns a name and wire position to a required codec.
type Member struct {
	Index int
	Name  string
	Codec format.Custom
}

// Span counts wire bytes, including prefixes, from the start of this record.
type Span struct {
	Index    int
	Name     string
	Offset   int
	Consumed int
}

// MemberError identifies a failing member. Nested offsets are relative to the parent member.
type MemberError struct {
	Index  int
	Name   string
	Offset int
	Err    error
}

func (e *MemberError) Error() string {
	return fmt.Sprintf("positional: member %d %q at offset %d: %v", e.Index, e.Name, e.Offset, e.Err)
}

func (e *MemberError) Unwrap() error { return e.Err }

func (m Member) failure(offset int, err error) error {
	return &MemberError{Index: m.Index, Name: m.Name, Offset: offset, Err: err}
}

// Codec implements format.Custom for map[string]any records, including nested records.
type Codec struct {
	members []Member
}

// New copies a nonempty layout. Indices must start at 1 and increase strictly; gaps are allowed.
func New(members ...Member) (*Codec, error) {
	if len(members) == 0 {
		return nil, fmt.Errorf("%w: no members", ErrInvalidLayout)
	}
	names := make(map[string]bool, len(members))
	prev := 0
	for i, m := range members {
		switch {
		case i == 0 && m.Index != 1, m.Index <= prev:
			return nil, fmt.Errorf("%w: index %d must start at 1 and increase strictly", ErrInvalidLayout, m.Index)
		case m.Name == "" || names[m.Name]:
			return nil, fmt.Errorf("%w: empty or duplicate name %q at index %d", ErrInvalidLayout, m.Name, m.Index)
		case m.Codec == nil:
			return nil, fmt.Errorf("%w: missing codec for %q", ErrInvalidLayout, m.Name)
		}
		names[m.Name] = true
		prev = m.Index
	}
	return &Codec{members: slices.Clone(members)}, nil
}

// Encode concatenates the encoded members of a map[string]any keyed by member name.
func (c *Codec) Encode(v any) ([]byte, error) {
	return c.encode(v, nil)
}

// EncodeWithSpans also reports the ranges of all completed members, even on error.
func (c *Codec) EncodeWithSpans(v map[string]any) ([]byte, []Span, error) {
	var spans []Span
	data, err := c.encode(v, &spans)
	return data, spans, err
}

func (c *Codec) encode(v any, spans *[]Span) ([]byte, error) {
	if c == nil || len(c.members) == 0 {
		return nil, ErrInvalidLayout
	}
	values, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: expected map[string]any, got %T", ErrInvalidValue, v)
	}
	var out []byte
	for _, m := range c.members {
		value, ok := values[m.Name]
		if !ok {
			return nil, m.failure(len(out), fmt.Errorf("%w: missing member", ErrInvalidValue))
		}
		b, err := m.Codec.Encode(value)
		if err != nil {
			return nil, m.failure(len(out), err)
		}
		if len(b) == 0 {
			return nil, m.failure(len(out), ErrInvalidConsumption)
		}
		if spans != nil {
			*spans = append(*spans, Span{m.Index, m.Name, len(out), len(b)})
		}
		out = append(out, b...)
	}
	if len(values) != len(c.members) {
		return nil, fmt.Errorf("%w: unexpected members", ErrInvalidValue)
	}
	return out, nil
}

// Decode reads one map[string]any from the front of data. On failure the count
// covers only complete members and the value is nil.
func (c *Codec) Decode(data []byte) (any, int, error) {
	values, n, err := c.decode(data, nil)
	if err != nil {
		return nil, n, err
	}
	return values, n, nil
}

// DecodeWithSpans also reports the ranges of all completed members, even on error.
func (c *Codec) DecodeWithSpans(data []byte) (map[string]any, []Span, int, error) {
	var spans []Span
	values, n, err := c.decode(data, &spans)
	return values, spans, n, err
}

func (c *Codec) decode(data []byte, spans *[]Span) (map[string]any, int, error) {
	if c == nil || len(c.members) == 0 {
		return nil, 0, ErrInvalidLayout
	}
	values := make(map[string]any, len(c.members))
	offset := 0
	for _, m := range c.members {
		remaining := data[offset:len(data):len(data)]
		if len(remaining) == 0 {
			return nil, offset, m.failure(offset, format.ErrTruncated)
		}
		value, n, err := m.Codec.Decode(remaining)
		if err != nil {
			return nil, offset, m.failure(offset, err)
		}
		if n <= 0 || n > len(remaining) {
			return nil, offset, m.failure(offset, fmt.Errorf("%w: consumed %d of %d", ErrInvalidConsumption, n, len(remaining)))
		}
		values[m.Name] = value
		if spans != nil {
			*spans = append(*spans, Span{m.Index, m.Name, offset, n})
		}
		offset += n
	}
	return values, offset, nil
}
