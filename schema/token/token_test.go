package token_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/schema/token"
)

func TestPositionString(t *testing.T) {
	tests := []struct {
		name string
		pos  token.Position
		want string
	}{
		{"file line column", token.Position{File: "file.iso8583", Line: 12, Column: 5}, "file.iso8583:12:5"},
		{"no file", token.Position{Line: 3, Column: 1}, "3:1"},
		{"file only", token.Position{File: "file.iso8583"}, "file.iso8583"},
		{"zero value", token.Position{}, "-"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.pos.String())
		})
	}
}

func TestPositionIsValid(t *testing.T) {
	assert.False(t, token.Position{}.IsValid())
	assert.False(t, token.Position{File: "a"}.IsValid())
	assert.True(t, token.Position{Line: 1, Column: 1}.IsValid())
}

func TestKindString(t *testing.T) {
	tests := []struct {
		kind token.Kind
		want string
	}{
		{token.EOF, "EOF"},
		{token.ILLEGAL, "ILLEGAL"},
		{token.COMMENT, "COMMENT"},
		{token.IDENT, "IDENT"},
		{token.INT, "INT"},
		{token.HEX, "HEX"},
		{token.STRING, "STRING"},
		{token.ASSIGN, "="},
		{token.COLON, ":"},
		{token.SEMICOLON, ";"},
		{token.COMMA, ","},
		{token.PERIOD, "."},
		{token.LPAREN, "("},
		{token.RPAREN, ")"},
		{token.LBRACE, "{"},
		{token.RBRACE, "}"},
		{token.LBRACK, "["},
		{token.RBRACK, "]"},
		{token.EQL, "=="},
		{token.NEQ, "!="},
		{token.LAND, "&&"},
		{token.LOR, "||"},
		{token.NOT, "!"},
		{token.SYNTAX, "syntax"},
		{token.HEX_KW, "hex"},
		{token.SIGNED_NUMERIC, "signed_numeric"},
		{token.EBCDIC_HEX, "ebcdic_hex"},
		{token.MTI_ENCODING, "mti_encoding"},
		{token.LVAR, "lvar"},
		{token.TRACK, "track"},
		{token.SENSITIVE, "sensitive"},
		{token.Kind(-1), "Kind(-1)"},
		{token.Kind(9999), "Kind(9999)"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.kind.String())
		})
	}
}

func TestLookup(t *testing.T) {
	tests := []struct {
		ident string
		want  token.Kind
	}{
		{"syntax", token.SYNTAX},
		{"package", token.PACKAGE},
		{"option", token.OPTION},
		{"type", token.TYPE},
		{"message", token.MESSAGE},
		{"struct", token.STRUCT},
		{"tlv", token.TLV},
		{"union", token.UNION},
		{"custom", token.CUSTOM},
		{"by", token.BY},
		{"default", token.DEFAULT},
		{"fixed", token.FIXED},
		{"lvar", token.LVAR},
		{"llvar", token.LLVAR},
		{"lllvar", token.LLLVAR},
		{"llllvar", token.LLLLVAR},
		{"bytes", token.BYTES},
		{"numeric", token.NUMERIC},
		{"alpha", token.ALPHA},
		{"alphanumeric", token.ALPHANUMERIC},
		{"binary", token.BINARY},
		{"hex", token.HEX_KW},
		{"signed_numeric", token.SIGNED_NUMERIC},
		{"track", token.TRACK},
		{"ascii", token.ASCII},
		{"ebcdic", token.EBCDIC},
		{"bcd", token.BCD},
		{"ebcdic_hex", token.EBCDIC_HEX},
		{"pad", token.PAD},
		{"left", token.LEFT},
		{"right", token.RIGHT},
		{"char", token.CHAR},
		{"sensitive", token.SENSITIVE},
		{"mti", token.MTI},
		{"mti_encoding", token.MTI_ENCODING},
		{"bitmap", token.BITMAP},
		{"tag", token.TAG},
		{"length", token.LENGTH},
		{"ber", token.BER},
		{"true", token.TRUE},
		{"false", token.FALSE},
		{"in", token.IN},
		{"Pan", token.IDENT},
		{"pan", token.IDENT},
		{"MTI", token.IDENT},
		{"Syntax", token.IDENT},
		{"", token.IDENT},
	}
	for _, tt := range tests {
		t.Run(tt.ident, func(t *testing.T) {
			assert.Equal(t, tt.want, token.Lookup(tt.ident))
		})
	}
}

func TestKeywordsCoverSpec(t *testing.T) {
	// The exact keyword set of SPEC §2.2.
	want := []string{
		"syntax", "package", "option", "type", "message",
		"struct", "tlv", "union", "custom", "by", "default",
		"fixed", "lvar", "llvar", "lllvar", "llllvar", "bytes",
		"numeric", "alpha", "alphanumeric", "binary", "hex",
		"signed_numeric", "track",
		"ascii", "ebcdic", "bcd", "ebcdic_hex",
		"pad", "left", "right", "char", "sensitive",
		"mti", "mti_encoding", "bitmap", "tag", "length", "ber",
		"true", "false", "in",
	}
	got := token.Keywords()
	assert.ElementsMatch(t, want, got)
	assert.Len(t, got, len(want))

	for _, kw := range want {
		assert.True(t, token.IsKeyword(kw), "%q must be a keyword", kw)
		k := token.Lookup(kw)
		require.True(t, k.IsKeyword(), "%q must map to a keyword kind", kw)
		assert.Equal(t, kw, k.String())
	}
	assert.False(t, token.IsKeyword("Pan"))
	assert.False(t, token.IsKeyword(""))
}

func TestKeywordsReturnsCopy(t *testing.T) {
	first := token.Keywords()
	require.NotEmpty(t, first)
	first[0] = "mutated"
	assert.NotEqual(t, "mutated", token.Keywords()[0])
}

func TestKindClassification(t *testing.T) {
	assert.True(t, token.IDENT.IsLiteral())
	assert.True(t, token.STRING.IsLiteral())
	assert.False(t, token.COMMENT.IsLiteral())
	assert.False(t, token.ASSIGN.IsLiteral())

	assert.True(t, token.EQL.IsOperator())
	assert.True(t, token.RBRACK.IsOperator())
	assert.False(t, token.IDENT.IsOperator())
	assert.False(t, token.IN.IsOperator())

	assert.True(t, token.IN.IsKeyword())
	assert.False(t, token.EOF.IsKeyword())
	assert.False(t, token.IDENT.IsKeyword())
}

func TestTokenString(t *testing.T) {
	tests := []struct {
		name string
		tok  token.Token
		want string
	}{
		{"ident", token.Token{Kind: token.IDENT, Literal: "pan"}, `IDENT "pan"`},
		{"int", token.Token{Kind: token.INT, Literal: "19"}, `INT "19"`},
		{"hex", token.Token{Kind: token.HEX, Literal: "0x9F26"}, `HEX "0x9F26"`},
		{"string", token.Token{Kind: token.STRING, Literal: "a\"b"}, `STRING "a\"b"`},
		{"comment", token.Token{Kind: token.COMMENT, Literal: "// hi"}, `COMMENT "// hi"`},
		{"illegal", token.Token{Kind: token.ILLEGAL, Literal: "@"}, `ILLEGAL "@"`},
		{"operator", token.Token{Kind: token.LAND}, "&&"},
		{"keyword", token.Token{Kind: token.SENSITIVE}, "sensitive"},
		{"eof", token.Token{Kind: token.EOF}, "EOF"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.tok.String())
		})
	}
}

func TestQuote(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "0100", `"0100"`},
		{"quote", `a"b`, `"a\"b"`},
		{"backslash", `a\b`, `"a\\b"`},
		{"newline", "a\nb", `"a\nb"`},
		{"carriage return", "a\rb", `"a\rb"`},
		{"tab", "a\tb", `"a\tb"`},
		{"control", "a\x00b", `"a\x00b"`},
		{"delete", "a\x7fb", `"a\x7Fb"`},
		{"utf8 preserved", "café", `"café"`},
		{"empty", "", `""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, token.Quote(tt.in))
		})
	}
}
