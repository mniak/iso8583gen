package model

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/token"
)

type Error = lexer.Error
type ErrorList = lexer.ErrorList

type analyzer struct {
	options  Options
	errs     ErrorList
	defs     map[string]*ast.TypeDecl
	resolved map[string]*Type
	used     map[string]bool
	path     []string
}

var identifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)

// Analyze returns a resolved schema for a successfully parsed file, or a
// nil schema and an ErrorList in source order.
func Analyze(f *ast.File) (*Schema, error) {
	if f == nil {
		return nil, ErrorList{{Msg: "missing schema"}}
	}
	a := analyzer{defs: make(map[string]*ast.TypeDecl), resolved: make(map[string]*Type), used: make(map[string]bool)}
	s := &Schema{Syntax: "iso8583gen/1", Package: f.Package.Name.Literal}
	if f.Syntax != nil && f.Syntax.Version.Literal != s.Syntax {
		a.report(f.Syntax.Version.Pos, "unsupported syntax %q", f.Syntax.Version.Literal)
	}
	a.checkName(f.Package.Name, "package")
	a.options = a.fileOptions(f.Options)
	s.Options = a.options
	seen := map[string]token.Position{}
	for _, decl := range f.Decls {
		var name token.Token
		switch d := decl.(type) {
		case *ast.TypeDecl:
			name = d.Name
			if a.defs[name.Literal] == nil {
				a.defs[name.Literal] = d
			}
		case *ast.MessageDecl:
			name = d.Name
		}
		a.checkName(name, "declaration")
		checkDuplicate(&a, seen, name.Literal, name.Pos, "declaration %q", name.Literal)
	}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.TypeDecl:
			t := &NamedType{Pos: d.Pos(), Name: d.Name.Literal, Type: a.resolve(d.Name)}
			s.Types = append(s.Types, t)
			s.Decls = append(s.Decls, t)
		case *ast.MessageDecl:
			m := a.message(d)
			s.Messages = append(s.Messages, m)
			s.Decls = append(s.Decls, m)
		}
	}
	a.checkUnions(s)
	if len(a.errs) > 0 {
		slices.SortStableFunc(a.errs, func(x, y Error) int { return cmp.Compare(x.Pos.Offset, y.Pos.Offset) })
		return nil, a.errs
	}
	return s, nil
}

func checkDuplicate[K comparable](a *analyzer, seen map[K]token.Position, key K, pos token.Position, label string, args ...any) {
	if first, ok := seen[key]; ok {
		a.errs = append(a.errs, Error{Pos: pos, Previous: first, Msg: fmt.Sprintf("duplicate "+label, args...)})
	} else {
		seen[key] = pos
	}
}

func (a *analyzer) report(pos token.Position, msg string, args ...any) {
	a.errs = append(a.errs, Error{Pos: pos, Msg: fmt.Sprintf(msg, args...)})
}

func (a *analyzer) checkName(t token.Token, what string) {
	if !identifier.MatchString(t.Literal) || token.IsKeyword(t.Literal) {
		a.report(t.Pos, "invalid %s name %q", what, t.Literal)
	}
}

func (a *analyzer) resolve(name token.Token) *Type {
	n := name.Literal
	d := a.defs[n]
	if d == nil {
		a.report(name.Pos, "unknown type %q", n)
		return &Type{Pos: name.Pos}
	}
	if t, ok := a.resolved[n]; ok {
		if t == nil {
			cycle := a.path[slices.Index(a.path, n):]
			a.report(name.Pos, "type cycle: %s -> %s", strings.Join(cycle, " -> "), n)
			return &Type{Pos: name.Pos}
		}
		return t
	}
	a.resolved[n] = nil
	a.path = append(a.path, n)
	t := a.typ(d.Type, nil)
	a.path = a.path[:len(a.path)-1]
	a.resolved[n] = t
	return t
}

func (a *analyzer) typ(x ast.TypeExpr, extra []ast.FieldOption) *Type {
	if x == nil {
		a.report(token.Position{}, "missing type")
		return &Type{}
	}
	t := &Type{}
	var opts []ast.FieldOption
	switch v := x.(type) {
	case *ast.TypeRef:
		a.used[v.Name.Literal] = true
		*t = *a.resolve(v.Name)
		t.Ref = v.Name.Literal
		opts = v.Options
	case *ast.ScalarType:
		a.scalar(t, v)
		opts = v.Options
	case *ast.CustomType:
		t.Kind, t.Key, t.Args = Custom, v.Key.Literal, literals(v.Args)
		if t.Key == "" {
			a.report(v.Key.Pos, "custom key must not be empty")
		}
		opts = v.Options
	case *ast.StructType:
		t.Kind = Struct
		t.Fields = a.fields(v.Fields, t)
	case *ast.TLVType:
		t.Kind = TLV
		a.tlvParams(t, v.Params)
		t.Fields = a.fields(v.Fields, t)
	case *ast.UnionType:
		t.Kind = Union
		t.Selector = a.expr(v.Selector)
		for _, arm := range v.Arms {
			t.Arms = append(t.Arms, Arm{Pos: arm.Pos(), Cases: literals(arm.Cases), Predicate: a.expr(arm.Predicate), Type: a.typ(arm.Type, nil)})
		}
	}
	t.Pos = x.Pos()
	a.apply(t, slices.Concat(opts, extra))
	return t
}

func (a *analyzer) fields(decls []ast.FieldDecl, parent *Type) []Field {
	names := map[string]token.Position{}
	numbers := map[int]token.Position{}
	var fields []Field
	var prev int
	var tertiary bool
	for _, d := range decls {
		name := d.Name.Literal
		a.checkName(d.Name, "field")
		checkDuplicate(a, names, name, d.Name.Pos, "field name %q", name)
		pos := d.Number.Pos
		n, err := strconv.Atoi(d.Number.Literal)
		label := "field number"
		switch {
		case parent == nil:
			if err != nil || n < 1 || n > 192 {
				a.report(pos, "field number must be in 1..192")
			} else if n == 1 {
				a.report(pos, "field 1 is reserved for the secondary bitmap")
			} else if n > 128 {
				tertiary = true
			}
		case parent.Kind == Struct:
			label = "struct index"
			if err != nil || n <= prev || prev == 0 && n != 1 {
				a.report(pos, "struct indices must start at 1 and be strictly increasing")
			}
			prev = n
		case parent.Kind == TLV:
			label = "TLV tag"
			tag, e := strconv.ParseUint(d.Number.Literal, 0, 32)
			n = int(tag)
			if e != nil || n <= 0 {
				a.report(pos, "TLV tag must be a positive 32-bit integer")
			} else if parent.TLVLength != "ber" && tag>>(8*parent.TagBytes) != 0 {
				a.report(pos, "TLV tag does not fit in %d bytes", parent.TagBytes)
			}
		}
		checkDuplicate(a, numbers, n, pos, "%s %s", label, d.Number.Literal)
		fields = append(fields, Field{Pos: pos, Name: name, Number: n, Type: a.typ(d.Type, d.Options)})
	}
	if pos, ok := numbers[65]; ok && tertiary {
		a.report(pos, "field 65 is reserved for the tertiary bitmap")
	}
	return fields
}
