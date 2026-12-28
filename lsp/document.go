package lsp

import (
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/parser"
	"github.com/mniak/iso8583gen/schema/token"
)

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}
type document struct {
	uri, text   string
	version     int
	lines       []int
	file        *ast.File
	schema      *model.Schema
	diagnostics []map[string]any
}

func lineStarts(text string) []int {
	lines := []int{0}
	for i, c := range text {
		if c == '\n' || c == '\r' && (i+1 == len(text) || text[i+1] != '\n') {
			lines = append(lines, i+1)
		}
	}
	return lines
}

func (d *document) position(off int) Position {
	off = max(0, min(off, len(d.text)))
	line := sort.Search(len(d.lines), func(i int) bool { return d.lines[i] > off }) - 1
	n := 0
	for _, r := range strings.TrimRight(d.text[d.lines[line]:off], "\r\n") {
		n += utf16.RuneLen(r)
	}
	return Position{line, n}
}

func (d *document) offset(p Position) int {
	if p.Line < 0 || p.Line >= len(d.lines) || p.Character < 0 {
		return -1
	}
	i := d.lines[p.Line]
	for n := p.Character; n > 0; {
		if i == len(d.text) || d.text[i] == '\r' || d.text[i] == '\n' {
			return i
		}
		r, size := utf8.DecodeRuneInString(d.text[i:])
		n -= utf16.RuneLen(r)
		if n < 0 {
			return -1
		}
		i += size
	}
	return i
}
func (d *document) span(start, end int) Range {
	return Range{d.position(start), d.position(max(start, end))}
}
func (d *document) tokenRange(t token.Token) Range { return d.span(t.Pos.Offset, t.End.Offset) }

func analyze(uri, text string) *document {
	d := &document{uri: uri, text: text, lines: lineStarts(text), diagnostics: []map[string]any{}}
	var err error
	d.file, err = parser.Parse(uri, text)
	code := "syntax"
	if err == nil {
		code = "semantic"
		d.schema, err = model.Analyze(d.file)
	}
	if err == nil {
		return d
	}
	ends := map[int]int{}
	lex := lexer.New(uri, text)
	for t := lex.Next(); t.Kind != token.EOF; t = lex.Next() {
		ends[t.Pos.Offset] = t.End.Offset
	}
	at := func(p token.Position) Range {
		end, ok := ends[p.Offset]
		if !ok && p.Offset < len(text) {
			_, size := utf8.DecodeRuneInString(text[p.Offset:])
			end = p.Offset + size
		}
		return d.span(p.Offset, end)
	}
	for _, e := range err.(lexer.ErrorList) {
		item := map[string]any{"range": at(e.Pos), "severity": 1, "source": "iso8583", "code": code, "message": e.Msg}
		if e.Previous.IsValid() {
			item["relatedInformation"] = []any{map[string]any{"location": map[string]any{"uri": uri, "range": at(e.Previous)}, "message": "First declared here"}}
		}
		d.diagnostics = append(d.diagnostics, item)
	}
	return d
}
