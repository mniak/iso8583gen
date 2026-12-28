package tlv

import (
	"errors"
	"strconv"

	"github.com/mniak/tlv"
)

// Sentinel kinds every failure of this package is classified as. They are
// reported through [Error.Kind] and matched with [errors.Is], including for
// failures that originate in github.com/mniak/tlv.
var (
	// ErrTruncated means the input ended before the structure it announced was
	// complete: a tag or length field cut short, or a value shorter than its
	// declared length.
	ErrTruncated = errors.New("tlv: truncated input")
	// ErrInvalidTag means the tag itself is not usable: zero in fixed mode,
	// wider than the configured tag width or than a BER tag may be.
	ErrInvalidTag = errors.New("tlv: invalid tag")
	// ErrInvalidLength means the length field is malformed or out of range:
	// the BER indefinite form, more length bytes than supported, non-decimal
	// BCD or ASCII digits, a value too long for the framing, or an
	// Entry.Length that disagrees with its value.
	ErrInvalidLength = errors.New("tlv: invalid length")
)

const (
	opConfig = "configure"
	opEncode = "encode"
	opDecode = "decode"
)

// Error reports where and why encoding or decoding a TLV sequence failed.
type Error struct {
	// Op is "encode", "decode", or "configure".
	Op string
	// Pos is the byte offset in the input for a decode failure and the index of
	// the offending entry for an encode failure. It is unused for "configure".
	Pos int
	// Tag is the tag the failure relates to; it is meaningful only when HasTag
	// is true.
	Tag Tag
	// HasTag reports whether Tag was already known when the failure happened.
	HasTag bool
	// Kind classifies the failure as [ErrTruncated], [ErrInvalidTag], or
	// [ErrInvalidLength].
	Kind error
	// Err is the underlying cause, when there is one.
	Err error
}

// Error implements the error interface.
func (e *Error) Error() string {
	msg := "tlv " + e.Op
	switch e.Op {
	case opDecode:
		msg += " at offset " + strconv.Itoa(e.Pos)
	case opEncode:
		msg += " of entry " + strconv.Itoa(e.Pos)
	}
	if e.HasTag {
		msg += " (tag " + e.Tag.String() + ")"
	}
	if e.Kind != nil {
		msg += ": " + e.Kind.Error()
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

// Unwrap returns the classification kind and the underlying cause, so both
// [ErrTruncated]-style sentinels and the upstream errors of
// github.com/mniak/tlv match with [errors.Is].
func (e *Error) Unwrap() []error {
	switch {
	case e.Kind != nil && e.Err != nil:
		return []error{e.Kind, e.Err}
	case e.Kind != nil:
		return []error{e.Kind}
	case e.Err != nil:
		return []error{e.Err}
	default:
		return nil
	}
}

func decodeError(pos int, kind, cause error) *Error {
	return &Error{Op: opDecode, Pos: pos, Kind: kind, Err: cause}
}

func decodeTagError(pos int, tag Tag, kind, cause error) *Error {
	return &Error{Op: opDecode, Pos: pos, Tag: tag, HasTag: true, Kind: kind, Err: cause}
}

func encodeError(pos int, tag Tag, kind, cause error) *Error {
	return &Error{Op: opEncode, Pos: pos, Tag: tag, HasTag: true, Kind: kind, Err: cause}
}

// classify maps an error coming from github.com/mniak/tlv onto one of this
// package's sentinel kinds, so callers match a single set of errors whichever
// mode produced the failure.
func classify(err error) error {
	switch {
	case err == nil:
		return nil

	case errors.Is(err, tlv.ErrTagHasNoBytes),
		errors.Is(err, tlv.ErrTagIncomplete),
		errors.Is(err, tlv.ErrLengthHasNoBytes),
		errors.Is(err, tlv.ErrLengthIncomplete),
		errors.Is(err, tlv.ErrLengthBiggerThanData),
		errors.Is(err, tlv.ErrDataShorterThanLength),
		errors.Is(err, tlv.ErrDataTooShortForDecoder),
		errors.Is(err, tlv.ErrValueTooShort):
		return ErrTruncated

	case errors.Is(err, tlv.ErrTagTooLong),
		errors.Is(err, tlv.ErrInvalidTag):
		return ErrInvalidTag

	case errors.Is(err, tlv.ErrLengthIndefinite),
		errors.Is(err, tlv.ErrLengthFormatError),
		errors.Is(err, tlv.ErrDataLengthTooBigForEncoder),
		errors.Is(err, tlv.ErrDataLengthTooSmallForEncoder),
		errors.Is(err, tlv.ErrInvalidArgument):
		return ErrInvalidLength

	default:
		return ErrInvalidLength
	}
}

// upstreamPosition returns the offset github.com/mniak/tlv reported for a
// decoding failure, plus the tag it had already read, when it reported any.
func upstreamPosition(err error) (offset int, tag Tag, hasTag bool) {
	var decodeErr tlv.TLVDecodeError
	if errors.As(err, &decodeErr) {
		return decodeErr.Offset, decodeErr.Tag, decodeErr.HasTag
	}
	return 0, 0, false
}
