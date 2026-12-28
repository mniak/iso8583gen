// Package ast represents positioned iso8583gen syntax before semantic analysis.
// Token leaves retain the lexer's spelling and decoded string values. A zero
// token denotes an omitted optional token.
package ast

import "github.com/mniak/iso8583gen/schema/token"

// Node covers the half-open source interval [Pos(), End()).
type Node interface {
	Pos() token.Position
	End() token.Position
}

type Span struct {
	Start, Stop token.Position
}

func (s Span) Pos() token.Position { return s.Start }
func (s Span) End() token.Position { return s.Stop }

type File struct {
	Span
	Syntax  *SyntaxDecl
	Package PackageDecl
	Options []Option
	Decls   []Decl
}

type SyntaxDecl struct {
	Span
	Version token.Token
}

type PackageDecl struct {
	Span
	Name token.Token
}

// Option represents a file option, message attribute or TLV parameter.
type Option struct {
	Span
	Name, Value token.Token
}

type Decl interface {
	Node
	decl()
}

type TypeDecl struct {
	Span
	Name token.Token
	Type TypeExpr
}

type MessageDecl struct {
	Span
	Name   token.Token
	Attrs  []Option
	Fields []FieldDecl
}

func (*TypeDecl) decl()    {}
func (*MessageDecl) decl() {}

// FieldDecl.Number is a decimal field number or struct index, or a hex TLV tag.
type FieldDecl struct {
	Span
	Number, Name token.Token
	Type         TypeExpr
	Options      []FieldOption
}

// FieldOption holds pad (direction and optional character), length (encoding),
// or sensitive (no value). Char.Kind distinguishes an empty string from omission.
type FieldOption struct {
	Span
	Kind  token.Kind
	Value token.Token
	Char  token.Token
}

type TypeExpr interface {
	Node
	typeExpr()
}

type ScalarType struct {
	Span
	Kind                  token.Kind
	Size, Class, Encoding token.Token
	Options               []FieldOption
}

type TypeRef struct {
	Span
	Name    token.Token
	Options []FieldOption
}

type CustomType struct {
	Span
	Key     token.Token
	Args    []Literal
	Options []FieldOption
}

type StructType struct {
	Span
	Fields []FieldDecl
}

type TLVType struct {
	Span
	Params []Option
	Fields []FieldDecl
}

// UnionType has a nil selector for a predicate union.
type UnionType struct {
	Span
	Selector Expr
	Arms     []UnionArm
}

// UnionArm uses Cases for switch arms, Predicate for predicate arms, and
// neither for the default arm.
type UnionArm struct {
	Span
	Cases     []Literal
	Predicate Expr
	Type      TypeExpr
}

func (*ScalarType) typeExpr() {}
func (*TypeRef) typeExpr()    {}
func (*CustomType) typeExpr() {}
func (*StructType) typeExpr() {}
func (*TLVType) typeExpr()    {}
func (*UnionType) typeExpr()  {}

type Expr interface {
	Node
	expr()
}

type FieldRef struct {
	Span
	Name token.Token
}

type SliceExpr struct {
	Span
	Field     *FieldRef
	Low, High token.Token
}

type BinaryExpr struct {
	Span
	X  Expr
	Op token.Kind
	Y  Expr
}

type InExpr struct {
	Span
	X      Expr
	Values []Literal
}

type UnaryExpr struct {
	Span
	Op token.Kind
	X  Expr
}

type Literal struct {
	Span
	Value token.Token
}

func (*FieldRef) expr()   {}
func (*SliceExpr) expr()  {}
func (*BinaryExpr) expr() {}
func (*InExpr) expr()     {}
func (*UnaryExpr) expr()  {}
func (*Literal) expr()    {}
