// Package model resolves and validates parsed iso8583gen schemas.
package model

import (
	"github.com/mniak/iso8583gen/schema/token"
	"github.com/mniak/iso8583gen/wire/format"
)

// Schema and its shared subtrees are read-only. All slices retain source order.
type Schema struct {
	Syntax, Package string
	Options         Options
	Decls           []Decl
	Types           []*NamedType
	Messages        []*Message
}

type Options struct {
	GoPackage, Bitmap, MTIEncoding, EBCDICCodepage, LengthEncoding string
	TagBytes                                                       int
	TLVLength                                                      string
	Extensions                                                     map[string]token.Token
}

// Decl is either a *NamedType or a *Message.
type Decl interface{ decl() }

func (*NamedType) decl() {}
func (*Message) decl()   {}

type NamedType struct {
	Pos  token.Position
	Name string
	Type *Type
}

type Message struct {
	Pos                            token.Position
	Name, MTI, MTIEncoding, Bitmap string
	Fields                         []Field
}

// Field.Number is a message number, struct index or TLV tag.
type Field struct {
	Pos    token.Position
	Number int
	Name   string
	Type   *Type
}

type Kind string

const (
	Scalar Kind = "scalar"
	Struct Kind = "struct"
	TLV    Kind = "tlv"
	Union  Kind = "union"
	Custom Kind = "custom"
)

// Type contains effective settings including overrides. Ref preserves the
// immediate referenced declaration's name, or is empty for inline definitions.
type Type struct {
	Pos       token.Position
	Ref       string
	Kind      Kind
	Sensitive bool

	Class                    format.Class
	Size, PrefixDigits       int
	Encoding, LengthEncoding string
	Padding                  format.Padding
	Alignment                format.Alignment
	PadNibble                byte

	Fields    []Field
	TagBytes  int
	TLVLength string

	Selector *Expr
	Arms     []Arm

	Key  string
	Args []token.Token
}

// Arm is the default when Cases and Predicate are both nil.
type Arm struct {
	Pos       token.Position
	Cases     []token.Token
	Predicate *Expr
	Type      *Type
}

// Expr.Op is IDENT or MTI for a reference, LBRACK for a slice of Name,
// a literal kind for Value, or an operator on X and Y (Values for IN).
type Expr struct {
	Pos       token.Position
	Op        token.Kind
	Name      string
	Low, High int
	Value     token.Token
	X, Y      *Expr
	Values    []token.Token
}
