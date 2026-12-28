package iso8583

import (
	"bytes"
	"slices"
	"time"
)

type Observer interface {
	OnEncode(Event)
	OnDecode(Event)
	OnError(Event)
}

type Event struct {
	Operation, MessageName, MTI string
	Spec                        *Spec
	Fields                      map[int]any
	Raw                         []byte
	Duration                    time.Duration
	Err                         error
}

type Masker func(*FieldSpec, any) any

func Redact(ev Event) Event { return RedactWith(func(*FieldSpec, any) any { return "***" })(ev) }

func RedactWith(mask Masker) func(Event) Event {
	return func(ev Event) Event { ev.Raw = nil; ev.Fields = snapshot(ev.Spec, ev.Fields, mask); return ev }
}

func snapshot(spec *Spec, fields map[int]any, mask Masker) map[int]any {
	out := make(map[int]any, len(fields))
	for n, v := range fields {
		var f *FieldSpec
		if spec != nil {
			f = spec.Fields[n]
		}
		out[n] = copyValue(f, v, mask)
	}
	return out
}

func copyValue(f *FieldSpec, v any, mask Masker) any {
	if mask != nil && f != nil && f.Sensitive {
		return mask(f, v)
	}
	switch x := v.(type) {
	case []byte:
		return bytes.Clone(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for name, value := range x {
			var member *FieldSpec
			if f != nil {
				for i := range f.Members {
					if f.Members[i].Name == name {
						member = &f.Members[i]
						break
					}
				}
			}
			out[name] = copyValue(member, value, mask)
		}
		return out
	case TLVValue:
		x.Fields = copyValue(f, x.Fields, mask).(map[string]any)
		x.Unknown = slices.Clone(x.Unknown)
		for i := range x.Unknown {
			x.Unknown[i].Value = bytes.Clone(x.Unknown[i].Value)
		}
		return x
	case UnionValue:
		var arm *FieldSpec
		if f != nil && x.Arm >= 0 && x.Arm < len(f.Arms) {
			arm = f.Arms[x.Arm].Field
		}
		x.Value = copyValue(arm, x.Value, mask)
		return x
	}
	return v
}

func (c *config) notify(op string, spec *Spec, mti string, fields map[int]any, data []byte, start time.Time, err error) {
	e := Event{Operation: op, Spec: spec, MTI: mti, Duration: time.Since(start), Err: err, Fields: snapshot(spec, fields, nil)}
	if spec != nil {
		e.MessageName = spec.Name
	}
	if c.raw {
		e.Raw = bytes.Clone(data)
	}
	switch {
	case err != nil:
		c.observer.OnError(e)
	case op == "encode":
		c.observer.OnEncode(e)
	default:
		c.observer.OnDecode(e)
	}
}
