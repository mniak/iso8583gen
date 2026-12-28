package lexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mniak/iso8583gen/schema/lexer"
	"github.com/mniak/iso8583gen/schema/token"
)

// FuzzLexer checks the scanner's hard invariants on arbitrary input: it never
// panics, it always terminates, it always finishes at EOF and stays there, the
// tokens it produces cover the source contiguously and in order, and scanning
// the same source twice gives the same result.
func FuzzLexer(f *testing.F) {
	seeds := []string{
		"",
		" \t\r\n",
		"\uFEFFpackage a;",
		`syntax = "iso8583gen/1";`,
		"package acquirer;",
		`option go_package = "example.com/acme";`,
		"type Pan = llvar(19) numeric ascii { sensitive; };",
		"type Amt = fixed(13) signed_numeric ascii;",
		"type Trk = llvar(37) track bcd { pad right \"0\"; };",
		"type Emv = tlv(tag: 2, length: ascii) { 0x9F26: Cgm bytes(8) hex; }",
		"message M { mti = \"0100\"; mti_encoding = bcd; bitmap = ebcdic_hex; 2: pan Pan; }",
		`union(by: proc[0:2]) { "00", "01": A; default: B; }`,
		`union { proc[0:2] == "00" && !(c in ["1", "2"]) || t != 0x1F: A; }`,
		"// line comment\n/* block\ncomment */ x",
		"/* unterminated",
		`"unterminated`,
		`"\x41\q\\\"\n"`,
		"0x 0X9f 0 00 123456789",
		"=== != && || ! @ # $ \xff",
		"é ☕ \u00a0",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, src string) {
		// Exercise both modes, keyed off the input so a failure is
		// reproducible from the corpus entry alone.
		mode := lexer.Mode(0)
		if len(src)%2 == 1 {
			mode = lexer.ScanComments
		}

		l := lexer.New("fuzz.iso8583", src)
		l.SetMode(mode)

		// Every token but the final EOF consumes at least one byte, so the
		// scan cannot need more than len(src)+1 steps.
		limit := len(src) + 2
		prevEnd := 0
		var tokens []token.Token
		for i := 0; ; i++ {
			require.LessOrEqual(t, i, limit, "lexer did not terminate")

			tok := l.Next()
			require.GreaterOrEqual(t, tok.Pos.Offset, prevEnd, "token %d overlaps the previous one", i)
			require.GreaterOrEqual(t, tok.End.Offset, tok.Pos.Offset, "token %d ends before it starts", i)
			require.LessOrEqual(t, tok.End.Offset, len(src), "token %d ends past the source", i)
			require.GreaterOrEqual(t, tok.Pos.Line, 1, "token %d has no line", i)
			require.GreaterOrEqual(t, tok.Pos.Column, 1, "token %d has no column", i)
			require.Equal(t, "fuzz.iso8583", tok.Pos.File)
			prevEnd = tok.End.Offset
			tokens = append(tokens, tok)

			if tok.Kind == token.EOF {
				break
			}
			require.NotEqual(t, tok.Pos.Offset, tok.End.Offset, "token %d is empty: %v", i, tok)
		}

		// The scan always ends at the end of the source, and stays there.
		last := tokens[len(tokens)-1]
		require.Equal(t, len(src), last.Pos.Offset)
		require.Equal(t, last.Pos, last.End)
		require.Equal(t, token.EOF, l.Next().Kind)
		require.Equal(t, token.EOF, l.Next().Kind)

		// Errors carry usable positions and diagnostics.
		errs := l.Errors()
		for _, e := range errs {
			require.NotEmpty(t, e.Msg)
			require.True(t, e.Pos.IsValid())
			require.LessOrEqual(t, e.Pos.Offset, len(src))
			require.NotEmpty(t, e.Error())
		}

		// Scanning is deterministic.
		again := lexer.New("fuzz.iso8583", src)
		again.SetMode(mode)
		require.Equal(t, tokens, drain(t, again))
		require.Equal(t, errs, again.Errors())
	})
}

func drain(t *testing.T, l *lexer.Lexer) []token.Token {
	t.Helper()
	out := make([]token.Token, 0, 16)
	for i := 0; ; i++ {
		require.LessOrEqual(t, i, 1<<20, "lexer did not terminate")
		tok := l.Next()
		out = append(out, tok)
		if tok.Kind == token.EOF {
			return out
		}
	}
}
