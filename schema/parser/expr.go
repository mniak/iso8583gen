package parser

import (
	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/token"
)

func (p *parser) literals() []ast.Literal {
	list := []ast.Literal{p.literal()}
	for p.take(token.COMMA) {
		list = append(list, p.literal())
	}
	return list
}

func (p *parser) literal() ast.Literal {
	start := p.tok.Pos
	value := p.expect(token.STRING, token.INT, token.HEX, token.TRUE, token.FALSE)
	return ast.Literal{Span: p.span(start), Value: value}
}

func (p *parser) expr(depth int) ast.Expr {
	if depth == 0 {
		p.logicalOps = 0
	}
	return p.logical(token.LOR, depth)
}

func (p *parser) logical(op token.Kind, depth int) ast.Expr {
	operand := p.compare
	if op == token.LOR {
		operand = func(d int) ast.Expr { return p.logical(token.LAND, d) }
	}
	start := p.tok.Pos
	x := operand(depth)
	for p.tok.Kind == op {
		p.logicalOps++
		if p.logicalOps >= maxDepth {
			p.report("maximum expression depth exceeded")
			return x
		}
		p.next()
		y := operand(depth)
		x = &ast.BinaryExpr{Span: p.span(start), X: x, Op: op, Y: y}
	}
	return x
}

func (p *parser) compare(depth int) ast.Expr {
	start := p.tok.Pos
	x := p.unary(depth)
	switch p.tok.Kind {
	case token.EQL, token.NEQ:
		op := p.next().Kind
		y := p.unary(depth)
		return &ast.BinaryExpr{Span: p.span(start), X: x, Op: op, Y: y}
	case token.IN:
		p.next()
		p.expect(token.LBRACK)
		values := p.literals()
		p.expect(token.RBRACK)
		return &ast.InExpr{Span: p.span(start), X: x, Values: values}
	}
	return x
}

func (p *parser) unary(depth int) ast.Expr {
	if depth >= maxDepth {
		p.report("maximum expression depth exceeded")
		return nil
	}
	start := p.tok.Pos
	switch p.tok.Kind {
	case token.NOT:
		p.next()
		x := p.unary(depth + 1)
		return &ast.UnaryExpr{Span: p.span(start), Op: token.NOT, X: x}
	case token.LPAREN:
		p.next()
		x := p.expr(depth + 1)
		p.expect(token.RPAREN)
		span := p.span(start)
		switch e := x.(type) {
		case *ast.FieldRef:
			e.Span = span
		case *ast.SliceExpr:
			e.Span = span
		case *ast.BinaryExpr:
			e.Span = span
		case *ast.InExpr:
			e.Span = span
		case *ast.UnaryExpr:
			e.Span = span
		case *ast.Literal:
			e.Span = span
		}
		return x
	case token.IDENT, token.MTI:
		name := p.next()
		ref := &ast.FieldRef{Span: p.span(start), Name: name}
		if !p.take(token.LBRACK) {
			return ref
		}
		low := p.expect(token.INT)
		p.expect(token.COLON)
		high := p.expect(token.INT)
		p.expect(token.RBRACK)
		return &ast.SliceExpr{Span: p.span(start), Field: ref, Low: low, High: high}
	case token.STRING, token.INT, token.HEX, token.TRUE, token.FALSE:
		lit := p.literal()
		return &lit
	default:
		p.expected("expression")
		return nil
	}
}
