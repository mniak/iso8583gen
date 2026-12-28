// Package lexer turns iso8583gen schema source text into a stream of
// [token.Token] values.
//
// The scanner is single-pass and allocation-light: it walks the source once,
// decoding UTF-8 as it goes, and never buffers more than the token it is
// currently building. Callers drive it with [Lexer.Next] until they see
// [token.EOF], which the lexer keeps returning forever afterwards:
//
//	l := lexer.New("acquirer.iso8583", src)
//	for tok := l.Next(); tok.Kind != token.EOF; tok = l.Next() {
//		// ...
//	}
//	if err := l.Errors().Err(); err != nil {
//		// report err
//	}
//
// Malformed input never stops the scan and never panics: the lexer records a
// positioned [Error], emits a [token.ILLEGAL] token (or a best-effort token for
// recoverable problems such as an unterminated string), and carries on. This
// makes it usable directly by external tools, such as syntax highlighters,
// that must cope with half-written files.
//
// # Positions
//
// Every token carries the position of its first character and the position
// just past its last one. Lines are counted on "\n" alone, so a "\r\n" ending
// advances the line exactly once and a lone "\r" is plain whitespace. Columns
// count runes, not bytes: a multi-byte UTF-8 rune and a tab each advance the
// column by one, and no tab stops are applied. A leading byte order mark is
// skipped and does not shift the first column.
//
// The package writes to no stream and touches no file; the source text is
// supplied by the caller.
package lexer

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/mniak/iso8583gen/schema/token"
)

// Mode is a set of scanning options.
type Mode uint

// ScanComments makes [Lexer.Next] return [token.COMMENT] tokens instead of
// skipping comments silently. It is off by default, so parsers do not have to
// filter them out.
const ScanComments Mode = 1 << iota

// eof is the sentinel rune reported once the source is exhausted. It cannot
// collide with a real rune because it is negative.
const eof rune = -1

// byteOrderMark is the Unicode BOM, skipped when it starts the source.
const byteOrderMark = '\uFEFF'

// Lexer scans schema source text into tokens.
//
// A Lexer is stateful and is not safe for concurrent use; create one per
// source file.
type Lexer struct {
	file string
	src  string
	mode Mode

	ch       rune
	chWidth  int
	offset   int
	rdOffset int
	line     int
	column   int

	errs ErrorList
}

// New returns a Lexer scanning src, reporting positions under the given file
// name. The file name is used for diagnostics only and may be empty.
func New(filename, src string) *Lexer {
	l := &Lexer{
		file:   filename,
		src:    src,
		line:   1,
		column: 1,
	}
	l.start()
	return l
}

// NewBytes is [New] for a byte slice. It takes a snapshot of src.
func NewBytes(filename string, src []byte) *Lexer {
	return New(filename, string(src))
}

// SetMode sets the scanning options. Call it before the first [Lexer.Next].
func (l *Lexer) SetMode(mode Mode) { l.mode = mode }

// Mode returns the current scanning options.
func (l *Lexer) Mode() Mode { return l.mode }

// Errors returns a copy of the errors found so far, oldest first. It is empty
// when the source scanned cleanly.
func (l *Lexer) Errors() ErrorList {
	if len(l.errs) == 0 {
		return nil
	}
	out := make(ErrorList, len(l.errs))
	copy(out, l.errs)
	return out
}

// Position returns the position the scanner is currently sitting at, which is
// the start of the token [Lexer.Next] will produce next, up to any leading
// whitespace and comments.
func (l *Lexer) Position() token.Position { return l.position() }

// Next scans and returns the next token. Once the source is exhausted it
// returns a [token.EOF] token on every call.
func (l *Lexer) Next() token.Token {
	for {
		l.skipSpace()

		pos := l.position()
		switch {
		case l.ch == eof:
			return token.Token{Kind: token.EOF, Pos: pos, End: pos}
		case isLetter(l.ch):
			lit := l.scanIdentifier()
			return l.token(token.Lookup(lit), lit, pos)
		case isDecimal(l.ch):
			kind, lit := l.scanNumber(pos)
			return l.token(kind, lit, pos)
		}

		switch l.ch {
		case '"':
			lit := l.scanString(pos)
			return l.token(token.STRING, lit, pos)
		case '/':
			lit, ok := l.scanComment(pos)
			if !ok {
				return l.token(token.ILLEGAL, lit, pos)
			}
			if l.mode&ScanComments == 0 {
				continue
			}
			return l.token(token.COMMENT, lit, pos)
		}

		if kind, ok := l.scanOperator(); ok {
			return l.token(kind, "", pos)
		}
		return l.token(token.ILLEGAL, l.scanIllegal(pos), pos)
	}
}

// token completes a token whose scanning already advanced past its last
// character.
func (l *Lexer) token(kind token.Kind, lit string, pos token.Position) token.Token {
	return token.Token{Kind: kind, Literal: lit, Pos: pos, End: l.position()}
}

func (l *Lexer) scanIdentifier() string {
	start := l.offset
	for isLetter(l.ch) || isDecimal(l.ch) {
		l.advance()
	}
	return l.src[start:l.offset]
}

func (l *Lexer) scanNumber(pos token.Position) (token.Kind, string) {
	start := l.offset
	kind := token.INT
	if l.ch == '0' && (l.peek() == 'x' || l.peek() == 'X') {
		kind = token.HEX
		l.advance()
		l.advance()
		digits := 0
		for isHexDigit(l.ch) {
			l.advance()
			digits++
		}
		if digits == 0 {
			l.errorf(pos, "hexadecimal literal has no digits")
		}
	} else {
		for isDecimal(l.ch) {
			l.advance()
		}
	}
	return kind, l.src[start:l.offset]
}

// scanString scans a double-quoted string literal and returns its interpreted
// value, with escape sequences resolved and the quotes removed.
func (l *Lexer) scanString(pos token.Position) string {
	l.advance() // opening quote

	var value []byte
	for {
		if l.ch == eof || l.ch == '\n' {
			l.errorf(pos, "string literal not terminated")
			return string(value)
		}
		if l.ch == '"' {
			l.advance()
			return string(value)
		}
		if l.ch == '\\' {
			value = l.scanEscape(value)
			continue
		}
		start := l.offset
		l.advance()
		value = append(value, l.src[start:l.offset]...)
	}
}

// scanEscape consumes one escape sequence and appends its value to dst.
func (l *Lexer) scanEscape(dst []byte) []byte {
	pos := l.position()
	l.advance() // backslash

	switch l.ch {
	case '"':
		l.advance()
		return append(dst, '"')
	case '\\':
		l.advance()
		return append(dst, '\\')
	case 'n':
		l.advance()
		return append(dst, '\n')
	case 'r':
		l.advance()
		return append(dst, '\r')
	case 't':
		l.advance()
		return append(dst, '\t')
	case 'x':
		l.advance()
		var b byte
		for i := 0; i < 2; i++ {
			if !isHexDigit(l.ch) {
				l.errorf(pos, "invalid hexadecimal escape sequence")
				return dst
			}
			b = b<<4 | byte(hexValue(l.ch))
			l.advance()
		}
		return append(dst, b)
	case eof, '\n':
		// Reported by the caller as an unterminated string literal.
		return dst
	default:
		l.errorf(pos, "unknown escape sequence %s", strconv.QuoteRune(l.ch))
		start := l.offset
		l.advance()
		return append(dst, l.src[start:l.offset]...)
	}
}

// scanComment scans a line or block comment starting at the current '/'. It
// reports ok=false when the '/' does not start a comment, in which case the
// returned literal is the illegal text.
func (l *Lexer) scanComment(pos token.Position) (lit string, ok bool) {
	start := l.offset
	switch l.peek() {
	case '/':
		l.advance()
		l.advance()
		for l.ch != '\n' && l.ch != eof {
			l.advance()
		}
		text := l.src[start:l.offset]
		// Keep "\r\n" line endings out of the comment text.
		if n := len(text); n > 0 && text[n-1] == '\r' {
			text = text[:n-1]
		}
		return text, true
	case '*':
		l.advance()
		l.advance()
		for {
			if l.ch == eof {
				l.errorf(pos, "block comment not terminated")
				return l.src[start:l.offset], true
			}
			if l.ch == '*' && l.peek() == '/' {
				l.advance()
				l.advance()
				return l.src[start:l.offset], true
			}
			l.advance()
		}
	default:
		l.errorf(pos, "illegal character %s", strconv.QuoteRune(l.ch))
		l.advance()
		return l.src[start:l.offset], false
	}
}

// scanOperator scans a punctuation mark or operator, reporting ok=false when
// the current character does not start one.
func (l *Lexer) scanOperator() (token.Kind, bool) {
	var kind token.Kind
	switch l.ch {
	case ':':
		kind = token.COLON
	case ';':
		kind = token.SEMICOLON
	case ',':
		kind = token.COMMA
	case '.':
		kind = token.PERIOD
	case '(':
		kind = token.LPAREN
	case ')':
		kind = token.RPAREN
	case '{':
		kind = token.LBRACE
	case '}':
		kind = token.RBRACE
	case '[':
		kind = token.LBRACK
	case ']':
		kind = token.RBRACK
	case '=':
		if l.peek() == '=' {
			l.advance()
			l.advance()
			return token.EQL, true
		}
		kind = token.ASSIGN
	case '!':
		if l.peek() == '=' {
			l.advance()
			l.advance()
			return token.NEQ, true
		}
		kind = token.NOT
	case '&':
		if l.peek() == '&' {
			l.advance()
			l.advance()
			return token.LAND, true
		}
		return 0, false
	case '|':
		if l.peek() == '|' {
			l.advance()
			l.advance()
			return token.LOR, true
		}
		return 0, false
	default:
		return 0, false
	}
	l.advance()
	return kind, true
}

// scanIllegal consumes one character the language has no token for, reports it
// and returns its source text.
func (l *Lexer) scanIllegal(pos token.Position) string {
	ch := l.ch
	invalidUTF8 := ch == utf8.RuneError && l.chWidth == 1
	start := l.offset
	l.advance()
	if invalidUTF8 {
		l.errorf(pos, "invalid UTF-8 encoding")
	} else {
		l.errorf(pos, "illegal character %s", strconv.QuoteRune(ch))
	}
	return l.src[start:l.offset]
}

func (l *Lexer) skipSpace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.advance()
	}
}

// start positions the scanner on the first rune of the source.
func (l *Lexer) start() {
	l.ch = eof
	l.chWidth = 0
	l.offset = len(l.src)
	l.rdOffset = len(l.src)
	if len(l.src) == 0 {
		return
	}
	l.offset = 0
	l.decode()
	if l.ch == byteOrderMark {
		l.advance()
		l.column = 1
	}
}

// advance moves the scanner one rune forward, updating the line and column.
func (l *Lexer) advance() {
	if l.ch == eof {
		return
	}
	if l.ch == '\n' {
		l.line++
		l.column = 1
	} else {
		l.column++
	}
	l.offset = l.rdOffset
	if l.offset >= len(l.src) {
		l.ch = eof
		l.chWidth = 0
		l.offset = len(l.src)
		l.rdOffset = len(l.src)
		return
	}
	l.decode()
}

// decode reads the rune at the current offset.
func (l *Lexer) decode() {
	r, w := utf8.DecodeRuneInString(l.src[l.offset:])
	l.ch = r
	l.chWidth = w
	l.rdOffset = l.offset + w
}

// peek returns the byte following the current rune, or 0 at end of source.
// Every two-character operator and comment introducer is pure ASCII, so a byte
// is enough.
func (l *Lexer) peek() byte {
	if l.rdOffset < len(l.src) {
		return l.src[l.rdOffset]
	}
	return 0
}

func (l *Lexer) position() token.Position {
	return token.Position{File: l.file, Offset: l.offset, Line: l.line, Column: l.column}
}

func (l *Lexer) errorf(pos token.Position, format string, args ...any) {
	l.errs = append(l.errs, Error{Pos: pos, Msg: fmt.Sprintf(format, args...)})
}

func isLetter(ch rune) bool {
	return ch == '_' || ('a' <= ch && ch <= 'z') || ('A' <= ch && ch <= 'Z')
}

func isDecimal(ch rune) bool { return '0' <= ch && ch <= '9' }

func isHexDigit(ch rune) bool {
	return isDecimal(ch) || ('a' <= ch && ch <= 'f') || ('A' <= ch && ch <= 'F')
}

func hexValue(ch rune) int {
	switch {
	case isDecimal(ch):
		return int(ch - '0')
	case 'a' <= ch && ch <= 'f':
		return int(ch-'a') + 10
	default:
		return int(ch-'A') + 10
	}
}
