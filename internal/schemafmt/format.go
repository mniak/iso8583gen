package schemafmt

import (
	"fmt"
	"strings"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/schema/token"
)

func Format(path, src string) (string, error) {
	file, err := parser.Parse(path, src)
	if err != nil {
		return "", err
	}
	canonical := ast.Format(file)
	if !strings.Contains(src, "//") && !strings.Contains(src, "/*") {
		return canonical, nil
	}
	orig := lexer.New(path, src)
	orig.SetMode(lexer.ScanComments)
	printed := lexer.New(path, canonical)
	var out strings.Builder
	var prev, last int
	mismatch, hasComments := false, false
	for {
		a, b := orig.Next(), printed.Next()
		if a.Kind == token.COMMENT {
			hasComments = true
			for a.Kind == token.COMMENT {
				a = orig.Next()
			}
			gap := src[prev:a.Pos.Offset]
			if a.Kind == token.EOF {
				gap = strings.TrimRight(gap, "\r\n") + "\n"
			}
			out.WriteString(gap)
		} else {
			out.WriteString(canonical[last:b.Pos.Offset])
		}
		if a.Kind != b.Kind || a.Literal != b.Literal {
			mismatch = true
		}
		if a.Kind == token.EOF {
			break
		}
		out.WriteString(canonical[b.Pos.Offset:b.End.Offset])
		prev, last = a.End.Offset, b.End.Offset
	}
	if !hasComments {
		return canonical, nil
	}
	if mismatch {
		return "", fmt.Errorf("%s: cannot safely preserve comments across token changes", path)
	}
	return out.String(), nil
}
