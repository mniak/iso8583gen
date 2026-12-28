package lsp

import (
	"fmt"
	"regexp"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/token"
)

const (
	symbolPackage = 4
	symbolType    = 5
	symbolField   = 8
	symbolMessage = 23
)

type symbolScope struct {
	names   map[string][]*symbolDecl
	parents []*symbolScope
}

type symbolDecl struct {
	name     token.Token
	kind     int
	span     ast.Span
	scope    *symbolScope
	body     symbolScope
	children []*symbolDecl
}

type symbolUse struct {
	name    token.Token
	scope   *symbolScope
	decl    *symbolDecl
	context *symbolScope
}

type symbolIndex struct {
	global symbolScope
	root   symbolDecl
	uses   []symbolUse
}

func (idx *symbolIndex) define(parent *symbolDecl, scope *symbolScope, name token.Token, kind int, span ast.Span) *symbolDecl {
	if name.Kind != token.IDENT {
		return parent
	}
	s := &symbolDecl{name: name, kind: kind, span: span, scope: scope}
	if scope.names == nil {
		scope.names = make(map[string][]*symbolDecl)
	}
	scope.names[name.Literal] = append(scope.names[name.Literal], s)
	parent.children = append(parent.children, s)
	idx.uses = append(idx.uses, symbolUse{name: name, decl: s})
	return s
}

func indexSymbols(file *ast.File) *symbolIndex {
	idx := new(symbolIndex)
	if file == nil {
		return idx
	}
	idx.define(&idx.root, new(symbolScope), file.Package.Name, symbolPackage, file.Package.Span)
	for _, decl := range file.Decls {
		switch v := decl.(type) {
		case *ast.TypeDecl:
			s := idx.define(&idx.root, &idx.global, v.Name, symbolType, v.Span)
			idx.typ(s, &s.body, v.Type)
		case *ast.MessageDecl:
			s := idx.define(&idx.root, &idx.global, v.Name, symbolMessage, v.Span)
			idx.fields(s, nil, v.Fields, false)
		}
	}
	for _, u := range idx.uses {
		if u.context != nil {
			for _, s := range idx.global.names[u.name.Literal] {
				if s.kind == symbolType {
					s.body.parents = append(s.body.parents, u.context)
				}
			}
		}
	}
	return idx
}

func (idx *symbolIndex) fields(parent *symbolDecl, outer *symbolScope, fields []ast.FieldDecl, tlv bool) {
	scope := new(symbolScope)
	if outer != nil {
		scope.parents = append(scope.parents, outer)
	}
	context := scope
	if tlv {
		context = outer
	}
	for _, f := range fields {
		s := idx.define(parent, scope, f.Name, symbolField, f.Span)
		idx.typ(s, context, f.Type)
	}
}

func (idx *symbolIndex) typ(parent *symbolDecl, scope *symbolScope, typ ast.TypeExpr) {
	switch v := typ.(type) {
	case *ast.TypeRef:
		idx.uses = append(idx.uses, symbolUse{name: v.Name, scope: &idx.global, context: scope})
	case *ast.StructType:
		idx.fields(parent, scope, v.Fields, false)
	case *ast.TLVType:
		idx.fields(parent, scope, v.Fields, true)
	case *ast.UnionType:
		idx.expr(scope, v.Selector)
		for _, arm := range v.Arms {
			idx.expr(scope, arm.Predicate)
			idx.typ(parent, scope, arm.Type)
		}
	}
}

func (idx *symbolIndex) expr(scope *symbolScope, x ast.Expr) {
	switch v := x.(type) {
	case *ast.FieldRef:
		if v != nil && v.Name.Kind == token.IDENT {
			idx.uses = append(idx.uses, symbolUse{name: v.Name, scope: scope})
		}
	case *ast.SliceExpr:
		idx.expr(scope, v.Field)
	case *ast.BinaryExpr:
		idx.expr(scope, v.X)
		idx.expr(scope, v.Y)
	case *ast.UnaryExpr:
		idx.expr(scope, v.X)
	case *ast.InExpr:
		idx.expr(scope, v.X)
	}
}

// A free selector can resolve differently at each use of its named type.
// Keep nil for unbound paths so even partially bound uses block rename.
func (u symbolUse) targets(name string) map[*symbolDecl]bool {
	if u.decl != nil {
		return map[*symbolDecl]bool{u.decl: true}
	}
	result := make(map[*symbolDecl]bool)
	seen := make(map[*symbolScope]bool)
	var visit func(*symbolScope)
	visit = func(scope *symbolScope) {
		if seen[scope] {
			return
		}
		seen[scope] = true
		if defs := scope.names[name]; len(defs) > 0 {
			for _, s := range defs {
				if s.kind != symbolMessage {
					result[s] = true
				}
			}
			return
		}
		if len(scope.parents) == 0 {
			result[nil] = true
		}
		for _, parent := range scope.parents {
			visit(parent)
		}
	}
	visit(u.scope)
	return result
}

func (idx *symbolIndex) at(offset int) (token.Token, *symbolDecl) {
	for _, u := range idx.uses {
		if u.name.Pos.Offset <= offset && offset < u.name.End.Offset {
			targets := u.targets(u.name.Literal)
			if len(targets) == 1 {
				for s := range targets {
					return u.name, s
				}
			}
			break
		}
	}
	return token.Token{}, nil
}

func (d *document) declaration(offset int) (token.Token, bool) {
	_, s := indexSymbols(d.file).at(offset)
	if s == nil {
		return token.Token{}, false
	}
	return s.name, true
}

func (idx *symbolIndex) occurrences(s *symbolDecl) ([]token.Token, bool) {
	safe := len(s.scope.names[s.name.Literal]) == 1
	var out []token.Token
	for _, u := range idx.uses {
		if u.name.Literal != s.name.Literal {
			continue
		}
		targets := u.targets(u.name.Literal)
		if targets[s] {
			out = append(out, u.name)
			safe = safe && len(targets) == 1
		}
	}
	return out, safe
}

var symbolIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z_0-9]*$`)

func (idx *symbolIndex) checkRename(s *symbolDecl, name string) error {
	if !symbolIdentifier.MatchString(name) || token.IsKeyword(name) {
		return fmt.Errorf("invalid identifier %q", name)
	}
	if name == s.name.Literal {
		return nil
	}
	if len(s.scope.names[name]) != 0 {
		return fmt.Errorf("%q already declared in this scope", name)
	}
	s.scope.names[name] = []*symbolDecl{s}
	defer delete(s.scope.names, name)
	for _, u := range idx.uses {
		if u.decl != nil {
			continue
		}
		switch u.name.Literal {
		case name:
			if u.targets(name)[s] {
				return fmt.Errorf("rename would shadow an existing reference to %q", name)
			}
		case s.name.Literal:
			if u.targets(s.name.Literal)[s] {
				targets := u.targets(name)
				if len(targets) != 1 || !targets[s] {
					return fmt.Errorf("renamed reference to %q would be shadowed", name)
				}
			}
		}
	}
	return nil
}

type symbolOutline struct {
	Name           string          `json:"name"`
	Kind           int             `json:"kind"`
	Range          Range           `json:"range"`
	SelectionRange Range           `json:"selectionRange"`
	Children       []symbolOutline `json:"children,omitempty"`
}

func (s *symbolDecl) outline(d *document) []symbolOutline {
	out := make([]symbolOutline, 0, len(s.children))
	for _, child := range s.children {
		out = append(out, symbolOutline{
			Name: child.name.Literal, Kind: child.kind,
			Range:          d.span(child.span.Start.Offset, child.span.Stop.Offset),
			SelectionRange: d.tokenRange(child.name), Children: child.outline(d),
		})
	}
	return out
}

type symbolLocation struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

type symbolHighlight struct {
	Range Range `json:"range"`
	Kind  int   `json:"kind"`
}

type symbolEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}

func (d *document) symbols(method string, offset int, newName string, includeDeclaration bool) (any, error) {
	idx := indexSymbols(d.file)
	if method == "textDocument/documentSymbol" {
		return idx.root.outline(d), nil
	}
	selected, s := idx.at(offset)
	if s == nil {
		if method == "textDocument/rename" {
			return nil, fmt.Errorf("no unambiguous symbol to rename")
		}
		return nil, nil
	}
	if method == "textDocument/definition" {
		return symbolLocation{d.uri, d.tokenRange(s.name)}, nil
	}
	uses, safe := idx.occurrences(s)
	switch method {
	case "textDocument/references":
		out := []symbolLocation{}
		for _, t := range uses {
			if includeDeclaration || t != s.name {
				out = append(out, symbolLocation{d.uri, d.tokenRange(t)})
			}
		}
		return out, nil
	case "textDocument/documentHighlight":
		var out []symbolHighlight
		for _, t := range uses {
			kind := 2
			if t == s.name {
				kind = 3
			}
			out = append(out, symbolHighlight{d.tokenRange(t), kind})
		}
		return out, nil
	case "textDocument/prepareRename":
		if !safe {
			return nil, nil
		}
		return map[string]any{"range": d.tokenRange(selected), "placeholder": selected.Literal}, nil
	case "textDocument/rename":
		if !safe {
			return nil, fmt.Errorf("ambiguous references to %q", s.name.Literal)
		}
		if err := idx.checkRename(s, newName); err != nil {
			return nil, err
		}
		var edits []symbolEdit
		for _, t := range uses {
			edits = append(edits, symbolEdit{d.tokenRange(t), newName})
		}
		return map[string]any{"changes": map[string][]symbolEdit{d.uri: edits}}, nil
	}
	return nil, nil
}
