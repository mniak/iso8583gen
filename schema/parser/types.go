package parser

import (
	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/token"
)

func (p *parser) field(number token.Kind, message bool, depth int) ast.FieldDecl {
	start := p.tok.Pos
	f := ast.FieldDecl{Number: p.expect(number)}
	p.expect(token.COLON)
	f.Name = p.expect(token.IDENT)
	f.Type = p.typ(depth)
	if message {
		f.Options = p.options()
		p.expect(token.SEMICOLON)
	} else {
		p.take(token.SEMICOLON)
	}
	f.Span = p.span(start)
	return f
}

func (p *parser) typ(depth int) ast.TypeExpr {
	if depth >= maxDepth {
		p.report("maximum type nesting depth exceeded")
		return nil
	}
	start := p.tok.Pos
	switch p.tok.Kind {
	case token.IDENT:
		t := &ast.TypeRef{Name: p.next(), Options: p.options()}
		t.Span = p.span(start)
		return t
	case token.FIXED, token.LVAR, token.LLVAR, token.LLLVAR, token.LLLLVAR, token.BYTES:
		return p.scalar()
	case token.CUSTOM:
		p.next()
		p.expect(token.LPAREN)
		t := &ast.CustomType{Key: p.expect(token.STRING)}
		for p.take(token.COMMA) {
			t.Args = append(t.Args, p.literal())
		}
		p.expect(token.RPAREN)
		t.Options = p.options()
		t.Span = p.span(start)
		return t
	case token.STRUCT:
		p.next()
		t := new(ast.StructType)
		p.block(func() { t.Fields = append(t.Fields, p.field(token.INT, false, depth+1)) })
		t.Span = p.span(start)
		return t
	case token.TLV:
		p.next()
		t := new(ast.TLVType)
		if p.take(token.LPAREN) {
			for {
				pos := p.tok.Pos
				param := ast.Option{Name: p.expect(token.TAG, token.LENGTH)}
				p.expect(token.COLON)
				if param.Name.Kind == token.TAG {
					param.Value = p.expect(token.INT)
				} else {
					param.Value = p.expect(token.BER, token.BINARY, token.BCD, token.ASCII)
				}
				param.Span = p.span(pos)
				t.Params = append(t.Params, param)
				if !p.take(token.COMMA) {
					break
				}
			}
			p.expect(token.RPAREN)
		}
		p.block(func() { t.Fields = append(t.Fields, p.field(token.HEX, false, depth+1)) })
		t.Span = p.span(start)
		return t
	case token.UNION:
		return p.union(depth)
	default:
		p.expected("type expression")
		return nil
	}
}

func (p *parser) scalar() *ast.ScalarType {
	kind := p.next()
	p.expect(token.LPAREN)
	t := &ast.ScalarType{Kind: kind.Kind, Size: p.expect(token.INT)}
	p.expect(token.RPAREN)
	if t.Kind != token.BYTES {
		switch p.tok.Kind {
		case token.NUMERIC, token.ALPHA, token.ALPHANUMERIC, token.BINARY, token.HEX_KW, token.SIGNED_NUMERIC, token.TRACK:
			t.Class = p.next()
		}
	}
	switch p.tok.Kind {
	case token.ASCII, token.EBCDIC, token.BCD, token.BINARY, token.HEX_KW:
		t.Encoding = p.next()
	}
	t.Options = p.options()
	t.Span = p.span(kind.Pos)
	return t
}

func (p *parser) options() []ast.FieldOption {
	if p.tok.Kind != token.LBRACE {
		return nil
	}
	var opts []ast.FieldOption
	p.block(func() {
		pos := p.tok.Pos
		o := ast.FieldOption{Kind: p.expect(token.PAD, token.LENGTH, token.SENSITIVE).Kind}
		switch o.Kind {
		case token.PAD:
			o.Value = p.expect(token.LEFT, token.RIGHT)
			if p.tok.Kind == token.STRING {
				o.Char = p.next()
			}
		case token.LENGTH:
			o.Value = p.expect(token.ASCII, token.EBCDIC, token.BCD, token.BINARY)
		}
		p.expect(token.SEMICOLON)
		o.Span = p.span(pos)
		opts = append(opts, o)
	})
	return opts
}

func (p *parser) union(depth int) *ast.UnionType {
	start := p.next().Pos
	u := new(ast.UnionType)
	selector := p.take(token.LPAREN)
	if selector {
		p.expect(token.BY)
		p.expect(token.COLON)
		u.Selector = p.expr(0)
		p.expect(token.RPAREN)
	}
	seenDefault := false
	p.block(func() {
		pos := p.tok.Pos
		var a ast.UnionArm
		if seenDefault {
			p.report("default arm must be last")
		}
		switch {
		case p.take(token.DEFAULT):
			seenDefault = true
		case selector:
			a.Cases = p.literals()
		default:
			a.Predicate = p.expr(0)
		}
		p.expect(token.COLON)
		a.Type = p.typ(depth + 1)
		p.take(token.SEMICOLON)
		a.Span = p.span(pos)
		u.Arms = append(u.Arms, a)
	})
	u.Span = p.span(start)
	return u
}
