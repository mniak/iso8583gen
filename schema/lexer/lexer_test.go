package lexer_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/token"
)

type want struct {
	kind token.Kind
	lit  string
}

// scanAll collects every token up to and including EOF.
func scanAll(t *testing.T, l *lexer.Lexer) []token.Token {
	t.Helper()
	var out []token.Token
	for i := 0; ; i++ {
		require.Less(t, i, 10000, "lexer did not reach EOF")
		tok := l.Next()
		out = append(out, tok)
		if tok.Kind == token.EOF {
			return out
		}
	}
}

func assertTokens(t *testing.T, src string, wants []want) []token.Token {
	t.Helper()
	toks := scanAll(t, lexer.New("test.iso8583", src))
	require.Len(t, toks, len(wants)+1, "token count (tokens: %v)", toks)
	for i, w := range wants {
		assert.Equalf(t, w.kind, toks[i].Kind, "kind of token %d (%v)", i, toks[i])
		assert.Equalf(t, w.lit, toks[i].Literal, "literal of token %d (%v)", i, toks[i])
	}
	assert.Equal(t, token.EOF, toks[len(toks)-1].Kind)
	return toks
}

func TestOperatorsAndPunctuation(t *testing.T) {
	assertTokens(t, "= : ; , . ( ) { } [ ] == != && || !", []want{
		{token.ASSIGN, ""},
		{token.COLON, ""},
		{token.SEMICOLON, ""},
		{token.COMMA, ""},
		{token.PERIOD, ""},
		{token.LPAREN, ""},
		{token.RPAREN, ""},
		{token.LBRACE, ""},
		{token.RBRACE, ""},
		{token.LBRACK, ""},
		{token.RBRACK, ""},
		{token.EQL, ""},
		{token.NEQ, ""},
		{token.LAND, ""},
		{token.LOR, ""},
		{token.NOT, ""},
	})
}

func TestTwoCharacterOperatorsAreNotSplit(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []want
	}{
		{"eql", "==", []want{{token.EQL, ""}}},
		{"assign assign", "= =", []want{{token.ASSIGN, ""}, {token.ASSIGN, ""}}},
		{"triple assign", "===", []want{{token.EQL, ""}, {token.ASSIGN, ""}}},
		{"neq", "!=", []want{{token.NEQ, ""}}},
		{"not not", "!!", []want{{token.NOT, ""}, {token.NOT, ""}}},
		{"land", "&&", []want{{token.LAND, ""}}},
		{"lor", "||", []want{{token.LOR, ""}}},
		{"not eql", "!==", []want{{token.NEQ, ""}, {token.ASSIGN, ""}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertTokens(t, tt.src, tt.want)
		})
	}
}

func TestIdentifiersAndKeywords(t *testing.T) {
	assertTokens(t, "type Pan = llvar(19) numeric ascii;", []want{
		{token.TYPE, "type"},
		{token.IDENT, "Pan"},
		{token.ASSIGN, ""},
		{token.LLVAR, "llvar"},
		{token.LPAREN, ""},
		{token.INT, "19"},
		{token.RPAREN, ""},
		{token.NUMERIC, "numeric"},
		{token.ASCII, "ascii"},
		{token.SEMICOLON, ""},
	})
}

func TestIdentifierShapes(t *testing.T) {
	assertTokens(t, "_x x1 X_9 __ mti_encoding Mti", []want{
		{token.IDENT, "_x"},
		{token.IDENT, "x1"},
		{token.IDENT, "X_9"},
		{token.IDENT, "__"},
		{token.MTI_ENCODING, "mti_encoding"},
		{token.IDENT, "Mti"},
	})
}

func TestNewKeywords(t *testing.T) {
	assertTokens(t, "lvar signed_numeric track sensitive ebcdic_hex mti_encoding", []want{
		{token.LVAR, "lvar"},
		{token.SIGNED_NUMERIC, "signed_numeric"},
		{token.TRACK, "track"},
		{token.SENSITIVE, "sensitive"},
		{token.EBCDIC_HEX, "ebcdic_hex"},
		{token.MTI_ENCODING, "mti_encoding"},
	})
}

func TestIntegerLiterals(t *testing.T) {
	assertTokens(t, "0 12 999 0099 9999", []want{
		{token.INT, "0"},
		{token.INT, "12"},
		{token.INT, "999"},
		{token.INT, "0099"},
		{token.INT, "9999"},
	})
}

func TestHexLiterals(t *testing.T) {
	assertTokens(t, "0x9F26 0X95 0xabcdef 0x0", []want{
		{token.HEX, "0x9F26"},
		{token.HEX, "0X95"},
		{token.HEX, "0xabcdef"},
		{token.HEX, "0x0"},
	})
}

func TestNumberBoundaries(t *testing.T) {
	// A hex prefix only applies to a leading zero; everything else splits
	// into an integer followed by an identifier.
	assertTokens(t, "1x2 12abc 0b1", []want{
		{token.INT, "1"},
		{token.IDENT, "x2"},
		{token.INT, "12"},
		{token.IDENT, "abc"},
		{token.INT, "0"},
		{token.IDENT, "b1"},
	})
}

func TestStringLiterals(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"plain", `"0100"`, "0100"},
		{"empty", `""`, ""},
		{"escaped quote", `"a\"b"`, `a"b`},
		{"escaped backslash", `"a\\b"`, `a\b`},
		{"newline", `"a\nb"`, "a\nb"},
		{"carriage return", `"a\rb"`, "a\rb"},
		{"tab", `"a\tb"`, "a\tb"},
		{"hex escape", `"\x41\x7E"`, "A~"},
		{"lowercase hex escape", `"\x4a"`, "J"},
		{"nul escape", `"\x00"`, "\x00"},
		{"utf8", `"café ☕"`, "café ☕"},
		{"all escapes", `"\"\\\n\r\t\x20"`, "\"\\\n\r\t "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New("test.iso8583", tt.src)
			toks := scanAll(t, l)
			require.Len(t, toks, 2)
			assert.Equal(t, token.STRING, toks[0].Kind)
			assert.Equal(t, tt.want, toks[0].Literal)
			assert.Empty(t, l.Errors())
		})
	}
}

func TestLineComments(t *testing.T) {
	src := "package a; // trailing\n// own line\npackage b;"
	assertTokens(t, src, []want{
		{token.PACKAGE, "package"},
		{token.IDENT, "a"},
		{token.SEMICOLON, ""},
		{token.PACKAGE, "package"},
		{token.IDENT, "b"},
		{token.SEMICOLON, ""},
	})
}

func TestBlockComments(t *testing.T) {
	src := "type /* inline */ Pan /* multi\nline\ncomment */ = fixed(1);"
	toks := assertTokens(t, src, []want{
		{token.TYPE, "type"},
		{token.IDENT, "Pan"},
		{token.ASSIGN, ""},
		{token.FIXED, "fixed"},
		{token.LPAREN, ""},
		{token.INT, "1"},
		{token.RPAREN, ""},
		{token.SEMICOLON, ""},
	})
	// The multi-line comment moved the following tokens to line 3.
	assert.Equal(t, 3, toks[2].Pos.Line)
}

func TestBlockCommentsDoNotNest(t *testing.T) {
	l := lexer.New("test.iso8583", "/* /* */ x")
	toks := scanAll(t, l)
	require.Len(t, toks, 2)
	assert.Equal(t, token.IDENT, toks[0].Kind)
	assert.Equal(t, "x", toks[0].Literal)
	assert.Empty(t, l.Errors())
}

func TestScanCommentsMode(t *testing.T) {
	l := lexer.New("test.iso8583", "// one\n/* two */\nx")
	l.SetMode(lexer.ScanComments)
	require.Equal(t, lexer.ScanComments, l.Mode())

	toks := scanAll(t, l)
	require.Len(t, toks, 4)
	assert.Equal(t, token.COMMENT, toks[0].Kind)
	assert.Equal(t, "// one", toks[0].Literal)
	assert.Equal(t, token.COMMENT, toks[1].Kind)
	assert.Equal(t, "/* two */", toks[1].Literal)
	assert.Equal(t, token.IDENT, toks[2].Kind)
	assert.Empty(t, l.Errors())
}

func TestLineCommentDropsCarriageReturn(t *testing.T) {
	l := lexer.New("test.iso8583", "// one\r\nx")
	l.SetMode(lexer.ScanComments)
	toks := scanAll(t, l)
	require.Len(t, toks, 3)
	assert.Equal(t, "// one", toks[0].Literal)
	assert.Equal(t, 2, toks[1].Pos.Line)
}

func TestPositions(t *testing.T) {
	src := "package a;\n  type B\n"
	toks := scanAll(t, lexer.New("acquirer.iso8583", src))
	require.Len(t, toks, 6)

	expected := []struct {
		offset, line, column int
		end                  int
	}{
		{0, 1, 1, 7},   // package
		{8, 1, 9, 9},   // a
		{9, 1, 10, 10}, // ;
		{13, 2, 3, 17}, // type
		{18, 2, 8, 19}, // B
		{20, 3, 1, 20}, // EOF
	}
	for i, exp := range expected {
		assert.Equalf(t, exp.offset, toks[i].Pos.Offset, "offset of token %d", i)
		assert.Equalf(t, exp.line, toks[i].Pos.Line, "line of token %d", i)
		assert.Equalf(t, exp.column, toks[i].Pos.Column, "column of token %d", i)
		assert.Equalf(t, exp.end, toks[i].End.Offset, "end offset of token %d", i)
		assert.Equal(t, "acquirer.iso8583", toks[i].Pos.File)
	}
	assert.Equal(t, "acquirer.iso8583:2:3", toks[3].Pos.String())
}

func TestPositionsWithCRLF(t *testing.T) {
	toks := scanAll(t, lexer.New("", "a\r\nb\r\nc"))
	require.Len(t, toks, 4)
	for i, line := range []int{1, 2, 3} {
		assert.Equalf(t, line, toks[i].Pos.Line, "line of token %d", i)
		assert.Equalf(t, 1, toks[i].Pos.Column, "column of token %d", i)
	}
}

func TestPositionsWithTabs(t *testing.T) {
	// A tab advances the column by exactly one; no tab stops are applied.
	toks := scanAll(t, lexer.New("", "\t\ta"))
	require.Len(t, toks, 2)
	assert.Equal(t, 3, toks[0].Pos.Column)
	assert.Equal(t, 2, toks[0].Pos.Offset)
}

func TestColumnsCountRunesNotBytes(t *testing.T) {
	// "☕" is three bytes but one column; the string literal before it is
	// five runes wide.
	toks := scanAll(t, lexer.New("", `"αβγ" x`))
	require.Len(t, toks, 3)
	assert.Equal(t, 1, toks[0].Pos.Column)
	assert.Equal(t, 7, toks[1].Pos.Column)
	assert.Equal(t, 9, toks[1].Pos.Offset)
}

func TestColumnsInsideMultiByteComment(t *testing.T) {
	toks := scanAll(t, lexer.New("", "// ☕☕☕\nx"))
	require.Len(t, toks, 2)
	assert.Equal(t, 2, toks[0].Pos.Line)
	assert.Equal(t, 1, toks[0].Pos.Column)
}

func TestByteOrderMarkIsSkipped(t *testing.T) {
	toks := scanAll(t, lexer.New("", "\uFEFFpackage"))
	require.Len(t, toks, 2)
	assert.Equal(t, token.PACKAGE, toks[0].Kind)
	assert.Equal(t, 1, toks[0].Pos.Column)
}

func TestEOFRepeats(t *testing.T) {
	l := lexer.New("test.iso8583", "x")
	require.Equal(t, token.IDENT, l.Next().Kind)
	for i := 0; i < 5; i++ {
		tok := l.Next()
		assert.Equal(t, token.EOF, tok.Kind)
		assert.Equal(t, 1, tok.Pos.Offset)
		assert.Equal(t, tok.Pos, tok.End)
	}
}

func TestEmptySource(t *testing.T) {
	l := lexer.New("test.iso8583", "")
	tok := l.Next()
	assert.Equal(t, token.EOF, tok.Kind)
	assert.Equal(t, token.Position{File: "test.iso8583", Offset: 0, Line: 1, Column: 1}, tok.Pos)
	assert.Empty(t, l.Errors())
}

func TestWhitespaceOnlySource(t *testing.T) {
	l := lexer.New("", " \t\r\n\n  ")
	assert.Equal(t, token.EOF, l.Next().Kind)
	assert.Empty(t, l.Errors())
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantKind token.Kind
		wantMsg  string
		wantPos  string
	}{
		{"unterminated string at eof", `"abc`, token.STRING, "string literal not terminated", "1:1"},
		{"unterminated string at newline", "\"abc\nx", token.STRING, "string literal not terminated", "1:1"},
		{"unknown escape", `"a\qb"`, token.STRING, `unknown escape sequence 'q'`, "1:3"},
		{"short hex escape", `"a\x4"`, token.STRING, "invalid hexadecimal escape sequence", "1:3"},
		{"bad hex escape", `"a\xzz"`, token.STRING, "invalid hexadecimal escape sequence", "1:3"},
		{"unterminated block comment", "/* abc", token.EOF, "block comment not terminated", "1:1"},
		{"lone slash", "/", token.ILLEGAL, `illegal character '/'`, "1:1"},
		{"lone ampersand", "&", token.ILLEGAL, `illegal character '&'`, "1:1"},
		{"lone pipe", "|", token.ILLEGAL, `illegal character '|'`, "1:1"},
		{"illegal character", "@", token.ILLEGAL, `illegal character '@'`, "1:1"},
		{"unicode letter", "é", token.ILLEGAL, `illegal character 'é'`, "1:1"},
		{"hex without digits", "0x", token.HEX, "hexadecimal literal has no digits", "1:1"},
		{"hex without digits uppercase", "0X;", token.HEX, "hexadecimal literal has no digits", "1:1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := lexer.New("f", tt.src)
			toks := scanAll(t, l)
			assert.Equal(t, tt.wantKind, toks[0].Kind)

			errs := l.Errors()
			require.Len(t, errs, 1, "errors: %v", errs)
			assert.Equal(t, tt.wantMsg, errs[0].Msg)
			assert.Equal(t, "f:"+tt.wantPos, errs[0].Pos.String())
			assert.Equal(t, "f:"+tt.wantPos+": "+tt.wantMsg, errs[0].Error())
		})
	}
}

func TestInvalidUTF8(t *testing.T) {
	l := lexer.New("f", "a\xffb")
	toks := scanAll(t, l)
	require.Len(t, toks, 4)
	assert.Equal(t, token.IDENT, toks[0].Kind)
	assert.Equal(t, token.ILLEGAL, toks[1].Kind)
	assert.Equal(t, "\xff", toks[1].Literal)
	assert.Equal(t, token.IDENT, toks[2].Kind)

	errs := l.Errors()
	require.Len(t, errs, 1)
	assert.Equal(t, "invalid UTF-8 encoding", errs[0].Msg)
	assert.Equal(t, 2, errs[0].Pos.Column)
	assert.Equal(t, 1, errs[0].Pos.Offset)
}

func TestScanningContinuesAfterErrors(t *testing.T) {
	l := lexer.New("f", "@ # type")
	toks := scanAll(t, l)
	require.Len(t, toks, 4)
	assert.Equal(t, token.ILLEGAL, toks[0].Kind)
	assert.Equal(t, token.ILLEGAL, toks[1].Kind)
	assert.Equal(t, token.TYPE, toks[2].Kind)
	assert.Len(t, l.Errors(), 2)
}

func TestErrorsReturnsCopy(t *testing.T) {
	l := lexer.New("f", "@")
	scanAll(t, l)
	errs := l.Errors()
	require.Len(t, errs, 1)
	errs[0].Msg = "mutated"
	assert.Equal(t, `illegal character '@'`, l.Errors()[0].Msg)
}

func TestErrorList(t *testing.T) {
	var empty lexer.ErrorList
	assert.NoError(t, empty.Err())
	assert.Equal(t, "no errors", empty.Error())
	assert.Empty(t, empty.String())

	l := lexer.New("f", "@ # $")
	scanAll(t, l)
	errs := l.Errors()
	require.Len(t, errs, 3)
	assert.Error(t, errs.Err())
	assert.Contains(t, errs.Error(), "and 2 more errors")
	assert.Len(t, strings.Split(errs.String(), "\n"), 3)

	assert.Contains(t, errs[:2].Error(), "and 1 more error")
	assert.NotContains(t, errs[:2].Error(), "more errors")
	assert.Equal(t, errs[0].Error(), errs[:1].Error())
}

func TestFullSchema(t *testing.T) {
	src := `syntax = "iso8583gen/1";
package acquirer;
option go_package = "example.com/acme/acquirer";

// A primary account number.
type Pan = llvar(19) numeric ascii { sensitive; };

type Emv = tlv(tag: 2, length: ascii) {
  0x9F26: Cryptogram bytes(8) hex;
}

message Authorization {
  mti          = "0100";
  mti_encoding = bcd;
  bitmap       = ebcdic_hex;

  2:  pan   Pan;
  62: extra union(by: proc[0:2]) {
        "00": Purchase;
        default: Text;
      };
  63: other union {
        proc[0:2] == "00" && currency != "840": UsPurchase;
        !(proc in ["01", "02"]): CashAdvance;
      };
}
`
	l := lexer.New("acquirer.iso8583", src)
	toks := scanAll(t, l)
	require.Empty(t, l.Errors())
	require.Greater(t, len(toks), 50)

	var kinds []token.Kind
	for _, tok := range toks {
		kinds = append(kinds, tok.Kind)
	}
	assert.NotContains(t, kinds, token.ILLEGAL)
	assert.NotContains(t, kinds, token.COMMENT)

	// Tokens are contiguous and monotonically ordered.
	for i := 1; i < len(toks); i++ {
		assert.GreaterOrEqual(t, toks[i].Pos.Offset, toks[i-1].End.Offset)
		assert.GreaterOrEqual(t, toks[i].End.Offset, toks[i].Pos.Offset)
	}
}

func TestNewBytes(t *testing.T) {
	l := lexer.NewBytes("f", []byte("package a;"))
	toks := scanAll(t, l)
	require.Len(t, toks, 4)
	assert.Equal(t, token.PACKAGE, toks[0].Kind)
	assert.Empty(t, l.Errors())
}

func TestPositionTracksScanner(t *testing.T) {
	l := lexer.New("f", "  a b")
	assert.Equal(t, 0, l.Position().Offset)
	require.Equal(t, token.IDENT, l.Next().Kind)
	assert.Equal(t, 3, l.Position().Offset)
}
