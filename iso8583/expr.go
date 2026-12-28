package iso8583

import (
	"fmt"
	"strconv"
)

// Expr uses Op "field" (Name), "literal" (Value), "slice" (Left, Start, End),
// "in" (Left, List), "!" (Left), or ==, !=, &&, || (Left, Right).
type Expr struct {
	Op, Name    string
	Value       any
	Start, End  int
	Left, Right *Expr
	List        []*Expr
}

type lookup func(string) (any, error)

func (outer lookup) child(values map[string]any) lookup {
	return func(name string) (any, error) {
		if v, ok := values[name]; ok {
			return v, nil
		}
		return outer(name)
	}
}

func (e *Expr) Eval(fields map[string]any) (any, error) {
	return e.eval(func(name string) (any, error) { return fields[name], nil })
}

func (e *Expr) eval(get lookup) (any, error) {
	if e == nil {
		return nil, ErrInvalidSpec
	}
	switch e.Op {
	case "literal":
		return e.Value, nil
	case "field":
		return get(e.Name)
	}
	left, err := e.Left.eval(get)
	if err != nil {
		return nil, err
	}
	switch e.Op {
	case "slice":
		text, ok := asText(left)
		if !ok || e.Start < 0 || e.End < e.Start || e.End > len(text) {
			return nil, nil
		}
		return text[e.Start:e.End], nil
	case "in":
		for _, item := range e.List {
			v, err := item.eval(get)
			if err != nil {
				return nil, err
			}
			if equal(left, v) {
				return true, nil
			}
		}
		return false, nil
	case "!", "&&", "||":
		b, ok := left.(bool)
		if !ok {
			return nil, ErrInvalidValue
		}
		if e.Op == "!" {
			return !b, nil
		}
		if b == (e.Op == "||") {
			return b, nil
		}
		right, err := e.Right.eval(get)
		if err != nil {
			return nil, err
		}
		if _, ok := right.(bool); !ok {
			return nil, ErrInvalidValue
		}
		return right, nil
	case "==", "!=":
		right, err := e.Right.eval(get)
		if err != nil {
			return nil, err
		}
		return equal(left, right) == (e.Op == "=="), nil
	}
	return nil, fmt.Errorf("%w: operator %q", ErrInvalidSpec, e.Op)
}

func asText(v any) (string, bool) {
	switch x := v.(type) {
	case []byte:
		return string(x), true
	case string:
		return x, true
	}
	return "", false
}

func equal(a, b any) bool {
	if a == nil || b == nil {
		return false
	}
	if x, ok := a.(bool); ok {
		return b == x
	}
	x, xt := asText(a)
	y, yt := asText(b)
	if xt && yt {
		return x == y
	}
	if !xt {
		x = fmt.Sprint(a)
	}
	if !yt {
		y = fmt.Sprint(b)
	}
	i, err := strconv.ParseUint(x, 10, 64)
	if err != nil {
		return false
	}
	j, err := strconv.ParseUint(y, 10, 64)
	return err == nil && i == j
}

func (f *FieldSpec) selectArm(get lookup) (int, error) {
	var by any
	if f.By != nil {
		v, err := f.By.eval(get)
		if err != nil {
			return 0, err
		}
		by = v
	}
	fallback := -1
	for i, a := range f.Arms {
		if a.Field == nil {
			return 0, ErrInvalidSpec
		}
		if len(a.When) == 0 {
			fallback = i
			continue
		}
		for _, cond := range a.When {
			v, err := cond.eval(get)
			if err != nil {
				return 0, err
			}
			if (f.By == nil && v == true) || (f.By != nil && equal(by, v)) {
				return i, nil
			}
		}
	}
	if fallback >= 0 {
		return fallback, nil
	}
	return 0, ErrNoUnionMatch
}
