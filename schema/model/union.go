package model

import (
	"strconv"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/token"
)

func literals(in []ast.Literal) []token.Token {
	var out []token.Token
	for _, l := range in {
		out = append(out, l.Value)
	}
	return out
}

func (a *analyzer) expr(x ast.Expr) *Expr {
	if x == nil {
		return nil
	}
	e := &Expr{Pos: x.Pos()}
	switch v := x.(type) {
	case *ast.FieldRef:
		e.Op, e.Name = v.Name.Kind, v.Name.Literal
	case *ast.SliceExpr:
		e.Op, e.Name = token.LBRACK, v.Field.Name.Literal
		lo, errLo := strconv.Atoi(v.Low.Literal)
		hi, errHi := strconv.Atoi(v.High.Literal)
		if errLo != nil || errHi != nil || lo < 0 || hi < lo {
			a.report(e.Pos, "invalid slice bounds: expected 0 <= start <= end")
		}
		e.Low, e.High = lo, hi
	case *ast.Literal:
		e.Op, e.Value = v.Value.Kind, v.Value
	case *ast.BinaryExpr:
		e.Op, e.X, e.Y = v.Op, a.expr(v.X), a.expr(v.Y)
	case *ast.UnaryExpr:
		e.Op, e.X = v.Op, a.expr(v.X)
	case *ast.InExpr:
		e.Op, e.X, e.Values = token.IN, a.expr(v.X), literals(v.Values)
	}
	return e
}

type references map[*Expr]struct{}

func (r references) collect(e *Expr) {
	if e == nil {
		return
	}
	if e.Name != "" {
		r[e] = struct{}{}
	}
	r.collect(e.X)
	r.collect(e.Y)
}

type scopes struct {
	*analyzer
	pending map[*Type]references
}

func (a *analyzer) checkUnions(s *Schema) {
	c := scopes{a, make(map[*Type]references)}
	for _, d := range s.Types {
		refs := c.free(d.Type)
		if !a.used[d.Name] {
			c.unbound(refs, d.Name)
		}
	}
	for _, m := range s.Messages {
		refs := references{}
		c.fields(refs, m.Fields)
		c.unbound(refs, m.Name)
	}
}

func (c scopes) unbound(refs references, name string) {
	for e := range refs {
		if e.Name != "mti" {
			c.report(e.Pos, "unknown union field %q in %s", e.Name, name)
		} else if e.High > 4 {
			c.report(e.Pos, "slice exceeds mti length 4")
		}
	}
}

// Cache only references still needing a parent scope. A named type can be
// embedded under different field numbers and different discriminants.
func (c scopes) free(t *Type) references {
	if t.Ref != "" && t.Kind != "" {
		t = c.resolved[t.Ref]
	}
	if refs, ok := c.pending[t]; ok {
		return refs
	}
	refs := references{}
	c.pending[t] = refs
	switch t.Kind {
	case Struct:
		c.fields(refs, t.Fields)
	case TLV:
		for _, f := range t.Fields {
			for e := range c.free(f.Type) {
				refs[e] = struct{}{}
			}
		}
	case Union:
		refs.collect(t.Selector)
		for _, arm := range t.Arms {
			refs.collect(arm.Predicate)
			for e := range c.free(arm.Type) {
				refs[e] = struct{}{}
			}
		}
	}
	return refs
}

func (c scopes) fields(refs references, fields []Field) {
	byName := make(map[string]Field, len(fields))
	for _, f := range fields {
		byName[f.Name] = f
	}
	for _, f := range fields {
		for e := range c.free(f.Type) {
			d, ok := byName[e.Name]
			switch {
			case !ok:
				refs[e] = struct{}{}
			case d.Number >= f.Number:
				c.report(e.Pos, "union discriminant %q (%d) must precede %q (%d)", d.Name, d.Number, f.Name, f.Number)
			case d.Type.Kind == Scalar && e.High > d.Type.Size:
				c.report(e.Pos, "slice exceeds %q maximum length %d", d.Name, d.Type.Size)
			}
		}
	}
}
