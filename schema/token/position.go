// Package token defines the lexical tokens of the iso8583gen schema language
// and the source positions attached to them.
//
// The package is the base of the schema front end: [github.com/mniak/iso8583gen/schema/lexer]
// produces [Token] values, [github.com/mniak/iso8583gen/schema/parser] consumes
// them, and every syntax tree node carries [Position] values so diagnostics can
// point at the exact file, line and column of a problem.
//
// It depends on nothing but the standard library and performs no I/O.
package token

import "strconv"

// Position is a source location inside a schema file.
//
// Offset is a 0-based byte offset from the start of the file. Line and Column
// are 1-based, and Column counts runes rather than bytes so that multi-byte
// UTF-8 characters advance it by one. The zero value is an invalid position.
type Position struct {
	// File is the name the source was read under, as given to the lexer. It
	// may be empty for sources that have no file name.
	File string
	// Offset is the 0-based byte offset of the position in the source.
	Offset int
	// Line is the 1-based line number of the position.
	Line int
	// Column is the 1-based column number of the position, counted in runes.
	Column int
}

// IsValid reports whether the position refers to an actual source location,
// which is the case when Line is 1 or greater.
func (p Position) IsValid() bool { return p.Line > 0 }

// String renders the position for diagnostics as "file:line:column", for
// example "acquirer.iso8583:12:5". The file name is omitted when empty and the
// line and column are omitted when the position is invalid; a position with
// neither renders as "-".
func (p Position) String() string {
	s := p.File
	if p.IsValid() {
		if s != "" {
			s += ":"
		}
		s += strconv.Itoa(p.Line) + ":" + strconv.Itoa(p.Column)
	}
	if s == "" {
		s = "-"
	}
	return s
}
