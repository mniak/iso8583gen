package token

// Token is a single lexical token together with the source range it covers.
//
// Pos is the position of the first character of the token and End is the
// position just past its last character, so End of one token is the start of
// whatever follows it.
//
// The meaning of Literal depends on Kind:
//   - [IDENT] and keywords: the identifier text.
//   - [INT] and [HEX]: the digits as they appear in the source, "0x" prefix
//     included for [HEX].
//   - [STRING]: the interpreted value, with escape sequences already resolved
//     and the surrounding quotes removed.
//   - [COMMENT]: the comment text, delimiters included.
//   - [ILLEGAL]: the offending source text.
//   - operators and [EOF]: empty; use Kind.String instead.
type Token struct {
	// Kind classifies the token.
	Kind Kind
	// Literal is the token's text or interpreted value; see [Token].
	Literal string
	// Pos is the position of the token's first character.
	Pos Position
	// End is the position just past the token's last character.
	End Position
}

// String renders the token for diagnostics, as the kind for operators and
// keywords and as `KIND "literal"` for the kinds that carry one.
func (t Token) String() string {
	if t.Kind.IsLiteral() || t.Kind == COMMENT || t.Kind == ILLEGAL {
		return t.Kind.String() + " " + Quote(t.Literal)
	}
	return t.Kind.String()
}

// Quote renders s as a schema string literal: it wraps s in double quotes and
// escapes the characters the language cannot carry verbatim, using the escape
// sequences of SPEC §2.3 (\", \\, \n, \r, \t and \xHH). It is the inverse of
// the lexer's string scanning and is used by the canonical formatter.
func Quote(s string) string {
	out := make([]byte, 0, len(s)+2)
	out = append(out, '"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"':
			out = append(out, '\\', '"')
		case '\\':
			out = append(out, '\\', '\\')
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '\t':
			out = append(out, '\\', 't')
		default:
			if c < 0x20 || c == 0x7F {
				out = append(out, '\\', 'x', hexDigits[c>>4], hexDigits[c&0x0F])
				continue
			}
			out = append(out, c)
		}
	}
	return string(append(out, '"'))
}

const hexDigits = "0123456789ABCDEF"
