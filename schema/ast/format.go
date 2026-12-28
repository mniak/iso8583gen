package ast

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/mniak/iso8583gen/schema/token"
)

// Format returns canonical schema source for file without modifying the tree.
func Format(file *File) string {
	var p printer
	if file.Syntax != nil {
		fmt.Fprintf(&p, "syntax = %s;\n", text(file.Syntax.Version))
	}
	fmt.Fprintf(&p, "package %s;\n", text(file.Package.Name))
	for _, opt := range file.Options {
		fmt.Fprintf(&p, "option %s = %s;\n", text(opt.Name), text(opt.Value))
	}
	for _, decl := range file.Decls {
		p.WriteByte('\n')
		switch d := decl.(type) {
		case *TypeDecl:
			fmt.Fprintf(&p, "type %s = ", text(d.Name))
			p.typ(d.Type, "")
			p.WriteString(";\n")
		case *MessageDecl:
			fmt.Fprintf(&p, "message %s {\n", text(d.Name))
			p.attrs(d.Attrs)
			if len(d.Attrs) > 0 && len(d.Fields) > 0 {
				p.WriteByte('\n')
			}
			p.fields(d.Fields, "  ")
			p.WriteString("}\n")
		}
	}
	return p.String()
}

type printer struct{ strings.Builder }

const (
	precOr = iota + 1
	precAnd
	precCompare
	precUnary
	precPrimary
)

func precedence(x Expr) int {
	switch e := x.(type) {
	case *BinaryExpr:
		switch e.Op {
		case token.LOR:
			return precOr
		case token.LAND:
			return precAnd
		default:
			return precCompare
		}
	case *InExpr:
		return precCompare
	case *UnaryExpr:
		return precUnary
	default:
		return precPrimary
	}
}

func (p *printer) expr(x Expr, minimum int) {
	prec := precedence(x)
	if prec < minimum {
		p.WriteByte('(')
	}
	switch e := x.(type) {
	case *FieldRef:
		p.WriteString(text(e.Name))
	case *SliceExpr:
		fmt.Fprintf(p, "%s[%s:%s]", text(e.Field.Name), text(e.Low), text(e.High))
	case *Literal:
		p.WriteString(text(e.Value))
	case *InExpr:
		p.expr(e.X, precUnary)
		p.WriteString(" in [")
		p.literals(e.Values)
		p.WriteByte(']')
	case *UnaryExpr:
		p.WriteString(e.Op.String())
		p.expr(e.X, precUnary)
	case *BinaryExpr:
		left := prec
		if prec == precCompare {
			left++
		}
		p.expr(e.X, left)
		p.WriteString(" " + e.Op.String() + " ")
		p.expr(e.Y, prec+1)
	}
	if prec < minimum {
		p.WriteByte(')')
	}
}

func (p *printer) literals(values []Literal) {
	for i, lit := range values {
		if i > 0 {
			p.WriteString(", ")
		}
		p.WriteString(text(lit.Value))
	}
}

func text(t token.Token) string {
	if t.Kind.IsKeyword() {
		return t.Kind.String()
	}
	if t.Kind != token.STRING {
		return t.Literal
	}
	quoted := token.Quote(t.Literal)
	if utf8.ValidString(quoted) {
		return quoted
	}
	var b strings.Builder
	for len(quoted) > 0 {
		r, n := utf8.DecodeRuneInString(quoted)
		if r == utf8.RuneError && n == 1 {
			fmt.Fprintf(&b, `\x%02X`, quoted[0])
		} else {
			b.WriteString(quoted[:n])
		}
		quoted = quoted[n:]
	}
	return b.String()
}

func (p *printer) attrs(attrs []Option) {
	width := 0
	for _, a := range attrs {
		width = max(width, len(text(a.Name)))
	}
	for _, name := range []string{"mti", "mti_encoding", "bitmap"} {
		for _, a := range attrs {
			if text(a.Name) == name {
				fmt.Fprintf(p, "  %-*s = %s;\n", width, name, text(a.Value))
			}
		}
	}
}

func (p *printer) fields(fields []FieldDecl, indent string) {
	numWidth, nameWidth := 0, 0
	for _, f := range fields {
		numWidth = max(numWidth, len(f.Number.Literal))
		nameWidth = max(nameWidth, len(f.Name.Literal))
	}
	for _, f := range fields {
		num := f.Number.Literal
		if f.Number.Kind == token.HEX {
			num = "0x" + strings.ToUpper(num[2:])
		}
		fmt.Fprintf(p, "%s%*s: %-*s ", indent, numWidth, num, nameWidth, text(f.Name))
		p.typ(f.Type, indent)
		p.options(f.Options, indent)
		p.WriteString(";\n")
	}
}

func (p *printer) typ(typ TypeExpr, indent string) {
	switch t := typ.(type) {
	case *ScalarType:
		fmt.Fprintf(p, "%s(%s)", t.Kind, text(t.Size))
		for _, mod := range []token.Token{t.Class, t.Encoding} {
			if mod.Kind != token.ILLEGAL {
				p.WriteString(" " + text(mod))
			}
		}
		p.options(t.Options, indent)
	case *TypeRef:
		p.WriteString(text(t.Name))
		p.options(t.Options, indent)
	case *CustomType:
		p.WriteString("custom(" + text(t.Key))
		for _, arg := range t.Args {
			p.WriteString(", " + text(arg.Value))
		}
		p.WriteByte(')')
		p.options(t.Options, indent)
	case *StructType:
		p.WriteString("struct {\n")
		p.fields(t.Fields, indent+"  ")
		p.WriteString(indent + "}")
	case *TLVType:
		p.WriteString("tlv")
		if len(t.Params) > 0 {
			p.WriteByte('(')
			for i, param := range t.Params {
				if i > 0 {
					p.WriteString(", ")
				}
				fmt.Fprintf(p, "%s: %s", text(param.Name), text(param.Value))
			}
			p.WriteByte(')')
		}
		p.WriteString(" {\n")
		p.fields(t.Fields, indent+"  ")
		p.WriteString(indent + "}")
	case *UnionType:
		p.WriteString("union")
		if t.Selector != nil {
			p.WriteString("(by: ")
			p.expr(t.Selector, 0)
			p.WriteByte(')')
		}
		p.WriteString(" {\n")
		for _, arm := range t.Arms {
			p.WriteString(indent + "  ")
			switch {
			case arm.Predicate != nil:
				p.expr(arm.Predicate, 0)
			case len(arm.Cases) > 0:
				p.literals(arm.Cases)
			default:
				p.WriteString("default")
			}
			p.WriteString(": ")
			p.typ(arm.Type, indent+"  ")
			p.WriteString(";\n")
		}
		p.WriteString(indent + "}")
	}
}

func (p *printer) options(opts []FieldOption, indent string) {
	if len(opts) == 0 {
		return
	}
	p.WriteString(" {")
	sep := " "
	if len(opts) > 1 {
		sep = "\n" + indent + "  "
	}
	for _, opt := range opts {
		p.WriteString(sep + opt.Kind.String())
		if opt.Value.Kind != token.ILLEGAL {
			p.WriteString(" " + text(opt.Value))
		}
		if opt.Char.Kind == token.STRING {
			p.WriteString(" " + text(opt.Char))
		}
		p.WriteByte(';')
	}
	if len(opts) == 1 {
		p.WriteString(" }")
	} else {
		p.WriteString("\n" + indent + "}")
	}
}
