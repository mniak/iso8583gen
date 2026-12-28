// Package parser parses iso8583gen schema source into a positioned syntax tree.
package parser

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/token"
)

// Error describes a lexical or syntactic problem at Pos.
type Error = lexer.Error

// ErrorList contains diagnostics in source order.
type ErrorList = lexer.ErrorList

// Parse returns a possibly partial file and an ErrorList on malformed input.
func Parse(filename, src string) (*ast.File, error) {
	p := parser{lex: lexer.New(filename, src)}
	p.next()
	file := p.file()
	errs := append(p.lex.Errors(), p.errs...)
	slices.SortStableFunc(errs, func(a, b Error) int { return cmp.Compare(a.Pos.Offset, b.Pos.Offset) })
	return file, errs.Err()
}

// ParseBytes is Parse for a byte slice. The tree does not retain src.
func ParseBytes(filename string, src []byte) (*ast.File, error) { return Parse(filename, string(src)) }

const maxDepth = 256

type parser struct {
	logicalOps int
	lex        *lexer.Lexer
	tok        token.Token
	end        token.Position
	errs       ErrorList
}

func (p *parser) next() token.Token {
	prev := p.tok
	p.end = prev.End
	for {
		p.tok = p.lex.Next()
		if p.tok.Kind != token.ILLEGAL {
			return prev
		}
	}
}

func (p *parser) span(start token.Position) ast.Span {
	if !p.end.IsValid() || p.end.Offset < start.Offset {
		return ast.Span{Start: start, Stop: start}
	}
	return ast.Span{Start: start, Stop: p.end}
}

func (p *parser) take(k token.Kind) bool {
	if p.tok.Kind != k {
		return false
	}
	p.next()
	return true
}

func (p *parser) report(msg string) {
	if n := len(p.errs); n == 0 || p.errs[n-1].Pos != p.tok.Pos {
		p.errs = append(p.errs, Error{Pos: p.tok.Pos, Msg: msg})
	}
}

func (p *parser) expected(what string) {
	p.report(fmt.Sprintf("expected %s, found %s", what, p.tok))
}

func (p *parser) expect(kinds ...token.Kind) token.Token {
	if slices.Contains(kinds, p.tok.Kind) {
		return p.next()
	}
	var names []string
	for _, k := range kinds {
		switch k {
		case token.IDENT:
			names = append(names, "identifier")
		case token.STRING:
			names = append(names, "string literal")
		case token.INT:
			names = append(names, "decimal integer")
		case token.HEX:
			names = append(names, "hexadecimal integer")
		default:
			names = append(names, fmt.Sprintf("%q", k.String()))
		}
	}
	p.expected(strings.Join(names, " or "))
	return token.Token{}
}

func (p *parser) file() *ast.File {
	start := p.tok.Pos
	f := new(ast.File)
	if p.take(token.SYNTAX) {
		p.expect(token.ASSIGN)
		version := p.expect(token.STRING)
		p.expect(token.SEMICOLON)
		f.Syntax = &ast.SyntaxDecl{Span: p.span(start), Version: version}
	}
	pkg := p.tok.Pos
	if p.take(token.PACKAGE) {
		f.Package.Name = p.expect(token.IDENT)
		p.expect(token.SEMICOLON)
		f.Package.Span = p.span(pkg)
	} else {
		p.expected(`"package" declaration`)
	}
	for p.tok.Kind == token.OPTION {
		f.Options = append(f.Options, p.option())
	}
	for p.tok.Kind != token.EOF {
		switch p.tok.Kind {
		case token.TYPE:
			pos := p.next().Pos
			d := &ast.TypeDecl{Name: p.expect(token.IDENT)}
			p.expect(token.ASSIGN)
			d.Type = p.typ(0)
			p.take(token.SEMICOLON)
			d.Span = p.span(pos)
			f.Decls = append(f.Decls, d)
		case token.MESSAGE:
			pos := p.next().Pos
			d := &ast.MessageDecl{Name: p.expect(token.IDENT)}
			p.block(func() {
				switch p.tok.Kind {
				case token.MTI, token.MTI_ENCODING, token.BITMAP:
					d.Attrs = append(d.Attrs, p.attr())
				default:
					d.Fields = append(d.Fields, p.field(token.INT, true, 0))
				}
			})
			d.Span = p.span(pos)
			f.Decls = append(f.Decls, d)
		default:
			p.expected(`"type" or "message" declaration`)
			for !p.atDecl() {
				p.next()
			}
		}
	}
	f.Span = p.span(start)
	return f
}

func (p *parser) atDecl() bool {
	return p.tok.Kind == token.TYPE || p.tok.Kind == token.MESSAGE || p.tok.Kind == token.EOF
}

func (p *parser) block(item func()) {
	p.expect(token.LBRACE)
	for !p.atDecl() && p.tok.Kind != token.RBRACE {
		before := p.tok.Pos
		item()
		if p.tok.Pos == before {
			for !p.atDecl() && p.tok.Kind != token.RBRACE && !p.take(token.SEMICOLON) {
				p.next()
			}
		}
	}
	p.expect(token.RBRACE)
}

func (p *parser) option() ast.Option {
	start := p.next().Pos
	var o ast.Option
	if p.tok.Kind.IsKeyword() || p.tok.Kind == token.IDENT {
		o.Name = p.next()
	} else {
		p.expected("option name")
	}
	p.expect(token.ASSIGN)
	if p.tok.Kind.IsKeyword() || p.tok.Kind == token.IDENT || p.tok.Kind == token.INT || p.tok.Kind == token.STRING {
		o.Value = p.next()
	} else {
		p.expected("option value")
	}
	p.expect(token.SEMICOLON)
	o.Span = p.span(start)
	return o
}

func (p *parser) attr() ast.Option {
	o := ast.Option{Name: p.next()}
	p.expect(token.ASSIGN)
	switch o.Name.Kind {
	case token.MTI:
		o.Value = p.expect(token.STRING)
	case token.MTI_ENCODING:
		o.Value = p.expect(token.ASCII, token.EBCDIC, token.BCD)
	case token.BITMAP:
		o.Value = p.expect(token.BINARY, token.HEX_KW, token.EBCDIC_HEX)
	}
	p.expect(token.SEMICOLON)
	o.Span = p.span(o.Name.Pos)
	return o
}
