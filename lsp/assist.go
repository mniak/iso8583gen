package lsp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mniak/iso8583gen/schema/ast"
	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/model"
	"github.com/mniak/iso8583gen/schema/token"
	"github.com/mniak/iso8583gen/wire/format"
)

type assistItem struct {
	Label string `json:"label"`
	Kind  int    `json:"kind"`
}

type assistScope struct {
	owner  token.Kind
	open   int
	fields []token.Token
}

func (d *document) completion(offset int) any {
	l := lexer.New(d.uri, d.text)
	l.SetMode(lexer.ScanComments)
	var ts []token.Token
	for {
		t := l.Next()
		if t.Kind == token.EOF || t.Pos.Offset >= offset {
			break
		}
		if t.Kind == token.COMMENT {
			if t.End.Offset > offset || t.End.Offset == offset && !strings.HasSuffix(t.Literal, "*/") {
				return nil
			}
			continue
		}
		if t.Kind == token.STRING && t.End.Offset > offset {
			return nil
		}
		if t.End.Offset >= offset && (t.Kind == token.IDENT || t.Kind.IsKeyword()) {
			break
		}
		ts = append(ts, t)
	}
	labels := d.assistLabels(ts)
	items := make([]assistItem, 0, len(labels))
	seen := map[string]bool{}
	for _, label := range labels {
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		kind := 14
		if !token.IsKeyword(label) {
			kind = 12
		}
		items = append(items, assistItem{label, kind})
	}
	return items
}

func assistScopes(ts []token.Token) []assistScope {
	stack := []assistScope{{open: -1}}
	var closed token.Kind
	for i, t := range ts {
		top := &stack[len(stack)-1]
		switch t.Kind {
		case token.LPAREN, token.LBRACE, token.LBRACK:
			var owner token.Kind
			if i > 0 {
				owner = ts[i-1].Kind
			}
			if owner == token.RPAREN {
				owner = closed
			}
			if i >= 2 && ts[i-2].Kind == token.MESSAGE {
				owner = token.MESSAGE
			}
			stack = append(stack, assistScope{owner: owner, open: i})
		case token.RPAREN, token.RBRACE, token.RBRACK:
			if len(stack) > 1 {
				closed = top.owner
				stack = stack[:len(stack)-1]
			}
		case token.IDENT:
			if (top.owner == token.MESSAGE || top.owner == token.STRUCT) && i >= 2 && ts[i-1].Kind == token.COLON && ts[i-2].Kind == token.INT {
				top.fields = append(top.fields, ts[i-2], t)
			}
		}
	}
	return stack
}

func assistVisible(stack []assistScope) []string {
	names := []string{"mti"}
	for _, s := range slices.Backward(stack) {
		fs := s.fields
		if len(fs) < 4 {
			continue
		}
		current, _ := strconv.Atoi(fs[len(fs)-2].Literal)
		for i := 0; i < len(fs)-2; i += 2 {
			if n, _ := strconv.Atoi(fs[i].Literal); n < current {
				names = append(names, fs[i+1].Literal)
			}
		}
	}
	return names
}

func (d *document) assistLabels(ts []token.Token) []string {
	at := func(back int) token.Token {
		if back > len(ts) {
			return token.Token{}
		}
		return ts[len(ts)-back]
	}
	last, prev := at(1).Kind, at(2).Kind
	stack := assistScopes(ts)
	top := stack[len(stack)-1]
	switch {
	case last == token.OPTION:
		return strings.Fields("go_package bitmap mti_encoding ebcdic_codepage length_encoding tag_bytes tlv_length")
	case last == token.ASSIGN && at(3).Kind != token.TYPE:
		switch at(2).Literal {
		case "syntax":
			return []string{`"iso8583gen/1"`}
		case "go_package":
			return []string{`""`}
		case "mti":
			return []string{`"0200"`}
		case "bitmap":
			return strings.Fields("binary hex ebcdic_hex")
		case "mti_encoding":
			return strings.Fields("ascii ebcdic bcd")
		case "length_encoding":
			return strings.Fields("ascii ebcdic bcd binary")
		case "ebcdic_codepage":
			return []string{`"cp037"`, `"cp1047"`}
		case "tag_bytes":
			return strings.Fields("1 2 3 4")
		case "tlv_length":
			return strings.Fields("ber binary bcd ascii")
		}
		return nil
	case top.owner == token.TLV && ts[top.open].Kind == token.LPAREN:
		if last == token.COLON {
			if prev == token.TAG {
				return strings.Fields("1 2 3 4")
			}
			return strings.Fields("ber binary bcd ascii")
		}
		return strings.Fields("tag length")
	case last == token.PAD:
		return strings.Fields("left right")
	case last == token.LENGTH:
		return strings.Fields("ascii ebcdic bcd binary")
	case last == token.ASSIGN,
		last == token.IDENT && prev == token.COLON && (at(3).Kind == token.INT || at(3).Kind == token.HEX) && (top.owner == token.MESSAGE || top.owner == token.TLV || top.owner == token.STRUCT),
		last == token.COLON && top.owner == token.UNION && ts[top.open].Kind == token.LBRACE:
		labels := strings.Fields("fixed lvar llvar lllvar llllvar bytes struct tlv union custom")
		for _, decl := range d.file.Decls {
			if t, ok := decl.(*ast.TypeDecl); ok && !(last == token.ASSIGN && t.Name.Literal == at(2).Literal) {
				labels = append(labels, t.Name.Literal)
			}
		}
		return labels
	case last == token.RPAREN && at(3).Kind == token.LPAREN:
		switch at(4).Kind {
		case token.BYTES:
			return assistEncodings(format.ClassBinary)
		case token.FIXED, token.LVAR, token.LLVAR, token.LLLVAR, token.LLLLVAR:
			var labels []string
			for _, c := range format.Classes() {
				labels = append(labels, c.String())
			}
			return labels
		}
	case prev == token.RPAREN && at(5).Kind != token.BYTES:
		if c, err := format.ClassFor(at(1).Literal); err == nil {
			return assistEncodings(c)
		}
	}
	if top.owner == token.UNION && last == token.LPAREN {
		return []string{"by"}
	}
	for _, s := range slices.Backward(stack) {
		if s.open < 0 {
			return strings.Fields("syntax package option type message")
		}
		if ts[s.open].Kind == token.LBRACK {
			return nil
		}
		if s.owner == token.UNION {
			names := assistVisible(stack)
			if ts[s.open].Kind == token.LBRACE {
				if s.open > 0 && ts[s.open-1].Kind == token.RPAREN {
					return []string{"default"}
				}
				names = append(names, "default")
			}
			return names
		}
		if ts[s.open].Kind == token.LBRACE {
			if last != token.LBRACE && last != token.SEMICOLON {
				return nil
			}
			switch s.owner {
			case token.MESSAGE:
				return strings.Fields("mti bitmap mti_encoding")
			case token.TLV, token.STRUCT:
				return nil
			default:
				return d.assistOptions(ts[:s.open], ts[s.open+1:])
			}
		}
	}
	return nil
}

func (d *document) assistOptions(prefix, body []token.Token) []string {
	var kind, class, encoding token.Kind
	if len(prefix) > 0 && prefix[len(prefix)-1].Kind == token.IDENT {
		defs := map[string]ast.TypeExpr{}
		for _, decl := range d.file.Decls {
			if t, ok := decl.(*ast.TypeDecl); ok {
				defs[t.Name.Literal] = t.Type
			}
		}
		name := prefix[len(prefix)-1].Literal
		for defs[name] != nil {
			x := defs[name]
			delete(defs, name)
			switch a := x.(type) {
			case *ast.TypeRef:
				name = a.Name.Literal
				continue
			case *ast.ScalarType:
				kind, class, encoding = a.Kind, a.Class.Kind, a.Encoding.Kind
			case *ast.CustomType:
				kind = token.CUSTOM
			default:
				return nil
			}
			break
		}
	} else {
		for i, t := range slices.Backward(prefix) {
			if t.Kind == token.LPAREN && i > 0 {
				kind = prefix[i-1].Kind
				if i+3 < len(prefix) {
					class = prefix[i+3].Kind
				}
				if i+4 < len(prefix) {
					encoding = prefix[i+4].Kind
				}
				break
			}
		}
	}
	names := []string{"sensitive"}
	if kind == token.ILLEGAL || kind == token.FIXED && class != token.BINARY || encoding == token.BCD {
		names = append(names, "pad")
	}
	if kind == token.ILLEGAL || kind >= token.LVAR && kind <= token.LLLLVAR {
		names = append(names, "length")
	}
	for _, t := range body {
		names = slices.DeleteFunc(names, func(s string) bool { return t.Kind.String() == s })
	}
	return names
}

func assistEncodings(class format.Class) []string {
	var out []string
	for _, name := range []string{"ascii", "ebcdic", "bcd", "binary", "hex"} {
		enc, err := format.EncodingFor(name)
		if err == nil && class.ValidateEncoding(enc) == nil {
			out = append(out, name)
		}
	}
	return out
}

func (d *document) hover(offset int) any {
	if d.schema == nil {
		return nil
	}
	l := lexer.New(d.uri, d.text)
	var t token.Token
	for {
		t = l.Next()
		if t.Kind == token.EOF || t.Pos.Offset > offset {
			return nil
		}
		if t.End.Offset > offset {
			break
		}
	}
	if t.Kind != token.IDENT && !t.Kind.IsKeyword() && t.Kind != token.INT && t.Kind != token.HEX {
		return nil
	}
	value := d.assistDescription(t.Pos.Offset)
	if value == "" {
		if decl, ok := d.declaration(offset); ok {
			value = d.assistDescription(decl.Pos.Offset)
		}
	}
	if value == "" {
		return nil
	}
	return map[string]any{"contents": map[string]string{"kind": "plaintext", "value": value}, "range": d.tokenRange(t)}
}

func (d *document) assistDescription(pos int) string {
	for i, decl := range d.file.Decls {
		if pos < decl.Pos().Offset || pos >= decl.End().Offset {
			continue
		}
		switch a := decl.(type) {
		case *ast.TypeDecl:
			return assistType(pos, a.Name.Literal, a.Type, d.schema.Decls[i].(*model.NamedType).Type)
		case *ast.MessageDecl:
			m := d.schema.Decls[i].(*model.Message)
			if pos == a.Name.Pos.Offset {
				return fmt.Sprintf("message %s\nmti: %s\nmti_encoding: %s\nbitmap: %s", m.Name, m.MTI, m.MTIEncoding, m.Bitmap)
			}
			return assistFields(pos, a.Fields, m.Fields)
		}
	}
	return ""
}

func assistFields(pos int, fields []ast.FieldDecl, resolved []model.Field) string {
	for i, f := range fields {
		if pos >= f.Pos().Offset && pos < f.End().Offset {
			return assistType(pos, f.Name.Literal, f.Type, resolved[i].Type)
		}
	}
	return ""
}

func assistType(pos int, name string, x ast.TypeExpr, t *model.Type) string {
	if pos > x.Pos().Offset {
		switch a := x.(type) {
		case *ast.StructType:
			return assistFields(pos, a.Fields, t.Fields)
		case *ast.TLVType:
			return assistFields(pos, a.Fields, t.Fields)
		case *ast.UnionType:
			for i, arm := range a.Arms {
				if pos >= arm.Type.Pos().Offset && pos < arm.Type.End().Offset {
					return assistType(pos, name, arm.Type, t.Arms[i].Type)
				}
			}
			return ""
		}
	}
	if t.Ref != "" {
		name += " : " + t.Ref
	}
	switch t.Kind {
	case model.Scalar:
		length := fmt.Sprintf("fixed(%d)", t.Size)
		if t.PrefixDigits > 0 {
			length = fmt.Sprintf("%svar(%d)\nlength encoding: %s", strings.Repeat("l", t.PrefixDigits), t.Size, t.LengthEncoding)
		}
		pad := "none"
		if t.Encoding == "bcd" {
			pad = fmt.Sprintf(`%s "%X"`, t.Alignment, t.PadNibble)
		} else if t.Padding.Side != format.SideNone {
			pad = fmt.Sprintf("%s %q", t.Padding.Side, string(t.Padding.Char))
		}
		return fmt.Sprintf("%s: %s\nlength: %s\nencoding: %s\npadding: %s\nsensitive: %t", name, t.Class, length, t.Encoding, pad, t.Sensitive)
	case model.Custom:
		return fmt.Sprintf("%s: custom(%q)\nsensitive: %t", name, t.Key, t.Sensitive)
	case model.TLV:
		return fmt.Sprintf("%s: tlv(tag: %d, length: %s)", name, t.TagBytes, t.TLVLength)
	default:
		return name + ": " + string(t.Kind)
	}
}
