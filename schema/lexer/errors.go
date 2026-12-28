package lexer

import (
	"strconv"
	"strings"

	"github.com/mniak/iso8583gen/schema/token"
)

// Error is a single lexical error together with the position it was found at.
type Error struct {
	// Pos is the source position the error refers to.
	Pos token.Position
	// Msg is the human-readable diagnostic, lower-case and without a
	// trailing period.
	Msg      string
	Previous token.Position
}

// Error renders the diagnostic as "file:line:column: message".
func (e Error) Error() string { return e.Pos.String() + ": " + e.Msg }

// ErrorList is a list of lexical errors in the order they were found.
//
// The empty list is not an error; use [ErrorList.Err] to obtain an error value
// that is nil when nothing went wrong.
type ErrorList []Error

// Error renders the first diagnostic, followed by a count of the remaining
// ones. It renders the empty list as "no errors".
func (el ErrorList) Error() string {
	switch len(el) {
	case 0:
		return "no errors"
	case 1:
		return el[0].Error()
	case 2:
		return el[0].Error() + " (and 1 more error)"
	default:
		return el[0].Error() + " (and " + strconv.Itoa(len(el)-1) + " more errors)"
	}
}

// Err returns the list as an error, or nil when the list is empty.
func (el ErrorList) Err() error {
	if len(el) == 0 {
		return nil
	}
	return el
}

// String renders every diagnostic in the list, one per line.
func (el ErrorList) String() string {
	var b strings.Builder
	for i, e := range el {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(e.Error())
	}
	return b.String()
}
