package token

import "strconv"

// Kind classifies a lexical token of the iso8583gen schema language.
type Kind int

// The kinds of token the language has. The special values literalBeg,
// literalEnd, operatorBeg, operatorEnd, keywordBeg and keywordEnd are internal
// range markers and are never produced by the lexer.
const (
	// ILLEGAL is a character or character sequence that could not be turned
	// into a valid token. Its literal holds the offending source text.
	ILLEGAL Kind = iota
	// EOF marks the end of the source text.
	EOF
	// COMMENT is a line comment ("// ...") or a block comment ("/* ... */"),
	// literal included, newline excluded.
	COMMENT

	literalBeg
	// IDENT is an identifier that is not a reserved keyword.
	IDENT
	// INT is a decimal integer literal, such as "12".
	INT
	// HEX is a hexadecimal integer literal, such as "0x9F26".
	HEX
	// STRING is a double-quoted string literal. Its literal holds the
	// interpreted value, with escape sequences already resolved.
	STRING
	literalEnd

	operatorBeg
	// ASSIGN is "=".
	ASSIGN
	// COLON is ":".
	COLON
	// SEMICOLON is ";".
	SEMICOLON
	// COMMA is ",".
	COMMA
	// PERIOD is ".".
	PERIOD
	// LPAREN is "(".
	LPAREN
	// RPAREN is ")".
	RPAREN
	// LBRACE is "{".
	LBRACE
	// RBRACE is "}".
	RBRACE
	// LBRACK is "[".
	LBRACK
	// RBRACK is "]".
	RBRACK
	// EQL is "==".
	EQL
	// NEQ is "!=".
	NEQ
	// LAND is "&&".
	LAND
	// LOR is "||".
	LOR
	// NOT is "!".
	NOT
	operatorEnd

	keywordBeg
	// SYNTAX is the "syntax" keyword.
	SYNTAX
	// PACKAGE is the "package" keyword.
	PACKAGE
	// OPTION is the "option" keyword.
	OPTION
	// TYPE is the "type" keyword.
	TYPE
	// MESSAGE is the "message" keyword.
	MESSAGE
	// STRUCT is the "struct" keyword.
	STRUCT
	// TLV is the "tlv" keyword.
	TLV
	// UNION is the "union" keyword.
	UNION
	// CUSTOM is the "custom" keyword.
	CUSTOM
	// BY is the "by" keyword, the selector label of a switch union.
	BY
	// DEFAULT is the "default" keyword, the fallback arm label of a union.
	DEFAULT
	// FIXED is the "fixed" length kind.
	FIXED
	// LVAR is the "lvar" length kind (1-digit length prefix).
	LVAR
	// LLVAR is the "llvar" length kind (2-digit length prefix).
	LLVAR
	// LLLVAR is the "lllvar" length kind (3-digit length prefix).
	LLLVAR
	// LLLLVAR is the "llllvar" length kind (4-digit length prefix).
	LLLLVAR
	// BYTES is the "bytes" length kind, shorthand for fixed binary.
	BYTES
	// NUMERIC is the "numeric" content class (ISO 8583 class n).
	NUMERIC
	// ALPHA is the "alpha" content class (class a).
	ALPHA
	// ALPHANUMERIC is the "alphanumeric" content class (classes an, ans).
	ALPHANUMERIC
	// BINARY is the "binary" content class and wire encoding (class b).
	BINARY
	// HEX_KW is the "hex" keyword, usable as a content class, as a wire
	// encoding and as a bitmap encoding. It is distinct from [HEX], which is
	// a hexadecimal integer literal.
	HEX_KW //nolint:revive // mirrors the language keyword; HEX is the literal kind.
	// SIGNED_NUMERIC is the "signed_numeric" content class (class x+n).
	SIGNED_NUMERIC
	// TRACK is the "track" content class (class z).
	TRACK
	// ASCII is the "ascii" encoding.
	ASCII
	// EBCDIC is the "ebcdic" encoding.
	EBCDIC
	// BCD is the "bcd" encoding.
	BCD
	// EBCDIC_HEX is the "ebcdic_hex" bitmap encoding.
	EBCDIC_HEX //nolint:revive // mirrors the language keyword.
	// PAD is the "pad" field option.
	PAD
	// LEFT is the "left" padding direction.
	LEFT
	// RIGHT is the "right" padding direction.
	RIGHT
	// CHAR is the reserved "char" keyword.
	CHAR
	// SENSITIVE is the "sensitive" field option.
	SENSITIVE
	// MTI is the "mti" message attribute.
	MTI
	// MTI_ENCODING is the "mti_encoding" message attribute and file option.
	MTI_ENCODING //nolint:revive // mirrors the language keyword.
	// BITMAP is the "bitmap" message attribute and file option.
	BITMAP
	// TAG is the "tag" TLV parameter.
	TAG
	// LENGTH is the "length" field option and TLV parameter.
	LENGTH
	// BER is the "ber" TLV length mode.
	BER
	// TRUE is the "true" boolean literal.
	TRUE
	// FALSE is the "false" boolean literal.
	FALSE
	// IN is the "in" membership operator.
	IN
	keywordEnd
)

var kindStrings = [...]string{
	ILLEGAL: "ILLEGAL",
	EOF:     "EOF",
	COMMENT: "COMMENT",

	IDENT:  "IDENT",
	INT:    "INT",
	HEX:    "HEX",
	STRING: "STRING",

	ASSIGN:    "=",
	COLON:     ":",
	SEMICOLON: ";",
	COMMA:     ",",
	PERIOD:    ".",
	LPAREN:    "(",
	RPAREN:    ")",
	LBRACE:    "{",
	RBRACE:    "}",
	LBRACK:    "[",
	RBRACK:    "]",
	EQL:       "==",
	NEQ:       "!=",
	LAND:      "&&",
	LOR:       "||",
	NOT:       "!",

	SYNTAX:         "syntax",
	PACKAGE:        "package",
	OPTION:         "option",
	TYPE:           "type",
	MESSAGE:        "message",
	STRUCT:         "struct",
	TLV:            "tlv",
	UNION:          "union",
	CUSTOM:         "custom",
	BY:             "by",
	DEFAULT:        "default",
	FIXED:          "fixed",
	LVAR:           "lvar",
	LLVAR:          "llvar",
	LLLVAR:         "lllvar",
	LLLLVAR:        "llllvar",
	BYTES:          "bytes",
	NUMERIC:        "numeric",
	ALPHA:          "alpha",
	ALPHANUMERIC:   "alphanumeric",
	BINARY:         "binary",
	HEX_KW:         "hex",
	SIGNED_NUMERIC: "signed_numeric",
	TRACK:          "track",
	ASCII:          "ascii",
	EBCDIC:         "ebcdic",
	BCD:            "bcd",
	EBCDIC_HEX:     "ebcdic_hex",
	PAD:            "pad",
	LEFT:           "left",
	RIGHT:          "right",
	CHAR:           "char",
	SENSITIVE:      "sensitive",
	MTI:            "mti",
	MTI_ENCODING:   "mti_encoding",
	BITMAP:         "bitmap",
	TAG:            "tag",
	LENGTH:         "length",
	BER:            "ber",
	TRUE:           "true",
	FALSE:          "false",
	IN:             "in",
}

// String returns the textual form of the kind: the exact source text for
// operators and keywords, and an upper-case name such as "IDENT" or "EOF" for
// the other kinds. Kinds outside the defined range render as "Kind(n)".
func (k Kind) String() string {
	if k >= 0 && int(k) < len(kindStrings) {
		if s := kindStrings[k]; s != "" {
			return s
		}
	}
	return "Kind(" + strconv.Itoa(int(k)) + ")"
}

// IsLiteral reports whether the kind is an identifier or a basic literal.
func (k Kind) IsLiteral() bool { return literalBeg < k && k < literalEnd }

// IsOperator reports whether the kind is a punctuation mark or an operator.
func (k Kind) IsOperator() bool { return operatorBeg < k && k < operatorEnd }

// IsKeyword reports whether the kind is a reserved keyword.
func (k Kind) IsKeyword() bool { return keywordBeg < k && k < keywordEnd }

var keywords = func() map[string]Kind {
	m := make(map[string]Kind, keywordEnd-keywordBeg)
	for k := keywordBeg + 1; k < keywordEnd; k++ {
		m[kindStrings[k]] = k
	}
	return m
}()

// Lookup maps an identifier to its keyword kind, or to [IDENT] when the
// identifier is not reserved.
func Lookup(ident string) Kind {
	if k, ok := keywords[ident]; ok {
		return k
	}
	return IDENT
}

// IsKeyword reports whether name is a reserved keyword of the language.
func IsKeyword(name string) bool {
	_, ok := keywords[name]
	return ok
}

// Keywords returns the reserved keywords of the language, in declaration
// order. The returned slice is a fresh copy owned by the caller.
func Keywords() []string {
	out := make([]string, 0, keywordEnd-keywordBeg-1)
	for k := keywordBeg + 1; k < keywordEnd; k++ {
		out = append(out, kindStrings[k])
	}
	return out
}
