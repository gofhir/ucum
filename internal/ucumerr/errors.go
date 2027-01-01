// Package ucumerr holds the error types and sentinels the ucum package
// publishes, in a leaf package so that every layer can construct them without
// importing the root and creating a cycle.
//
// The root re-exports all of it: the types as aliases, so errors.As sees one
// type, and the sentinels as copies of the same interface value, so errors.Is
// matches either name.
package ucumerr

import (
	"errors"
	"fmt"
)

// ErrDivisionByZero is returned for a division by a value of zero: a divisor
// whose canonical value is 0 (0 m, but not 0 Cel), or a unit or a prefix that
// a custom XML defines with value 0, as in "m/[zero]". A code cannot write a
// zero itself: "m/0" is a syntax error, because an integer in place of a unit
// is positive (UCUM §8).
//
// A code that divides by such a unit parses successfully, so it is rejected
// during canonicalization, which means the error can come out of any method
// that canonicalizes. Match it with errors.Is; it survives the wrapping in
// ValidationError and ConversionError:
//
//	if errors.Is(err, ucum.ErrDivisionByZero) { ... }
var ErrDivisionByZero = errors.New("division by zero in unit expression")

// Errors for a finite value whose result float64 cannot carry. Match them with
// errors.Is; they survive the wrapping in ValidationError and ConversionError.
//
// They are two questions, not one. With ErrOutOfRange the result exists but
// does not fit: 1000 B is 10^1000, and 1e-300 ym rounds to zero. With
// ErrOutOfDomain the result does not exist: the logarithm of 0 or of a negative
// number, or the square root of a negative number, on a special scale, or an
// angle of π/2 radians or more in absolute value on a tangent scale; and,
// the other way, a negative value on a square-root scale, which no quantity
// takes. A value that is not finite to begin with is passed through, not
// reported.
var (
	// ErrOutOfRange is returned when the result is beyond the largest float64,
	// or is not zero and rounds to zero.
	ErrOutOfRange = errors.New("value is out of the range of float64")

	// ErrOutOfDomain is returned when the value has no image on the special
	// scale it is converted to, or is no value of the special scale it is given
	// in (a square-root unit, where the value times its prefix is negative), or
	// is an angle outside (-π/2, π/2) converted to a tangent scale (only if the
	// definitions have a [pi] that is a positive number without dimension). The
	// exact API returns ErrNotRational for a tangent unit, as for a square root.
	ErrOutOfDomain = errors.New("value is outside the domain of the special unit")
)

// ErrNotComposable is returned when the operands of a composition are valid
// codes and the unit of the result cannot be written from their atoms.
var ErrNotComposable = errors.New("unit cannot be composed")

// Bounds on the size of a code this package will parse, and the errors they
// produce. Match them with errors.Is.
//
// UCUM states no such bounds, because it describes a notation rather than an
// implementation. An implementation that takes codes from the network needs them
// anyway: without them a short string is enough to exhaust the process. "m2e9"
// spent minutes building an integer of billions of digits, and two hundred
// nested parentheses crashed canonicalization with a stack overflow, which
// recover cannot catch.
//
// They are set far above anything real. The longest code in the official suite
// is 17 bytes, the longest in the FHIR ucum-common value set is 21, the deepest
// nesting in either is one, and no definition in ucum-essence.xml uses an
// exponent outside [-4, 4].
const (
	// MaxCodeLength is the longest code accepted, in bytes. It also bounds the
	// depth of an expression written without parentheses, since each level costs
	// at least one byte.
	MaxCodeLength = 1024

	// MaxNestingDepth is the deepest parenthesis nesting accepted.
	MaxNestingDepth = 100

	// MaxExponent is the largest exponent magnitude accepted.
	MaxExponent = 1000
)

var (
	// ErrCodeTooLong is returned for a code longer than MaxCodeLength.
	ErrCodeTooLong = errors.New("code is too long")

	// ErrCodeTooComplex is returned for a code nested deeper than
	// MaxNestingDepth.
	ErrCodeTooComplex = errors.New("code is nested too deeply")

	// ErrExponentTooLarge is returned for an exponent whose magnitude exceeds
	// MaxExponent, and, as a defense, for a canonical exponent that does not fit
	// in an int (UCUM §19 ■1: an implementation need not represent every
	// dimension). With the bound on the size of a code (MaxValueBits) a service
	// does not reach the second case: such an exponent needs a bound above 2^63,
	// and ErrValueTooLarge comes first.
	ErrExponentTooLarge = errors.New("exponent is too large")
)

// Bounds on the size of the exact values this package computes, in bits, and the
// error they produce. Match it with errors.Is.
//
// The cost of an exact result grows with its size, and a valid code can name an
// astronomically large one: "'1000" is 22 ms, and "'1000" five times over is
// 0.68 s, so a code of 1 024 bytes can ask for hours and gigabytes. The size of
// a rational is bits(numerator) + bits(denominator), counting 1 for the
// denominator of an integer.
const (
	// MaxValueBits bounds a code. The bound is a sum over the symbols of the
	// code, computed from its syntax tree before any arithmetic: each symbol
	// counts |exponent| times the size of its prefix plus the bound of its unit,
	// and a defined unit counts the size of its numeric value plus the bound of
	// its definition (for a special unit, the coefficient and the unit of its
	// conversion function, or 1 and the fixed unit of a function that has one,
	// such as radians for the tangents; a definition that is just "1" adds
	// nothing), so the bound is at least the size of every value the expansion
	// builds. A code whose bound is above MaxValueBits is
	// ErrValueTooLarge, though its result may be small: "'1000/'1000.'1000"
	// reduces to a short value and is rejected all the same. Every unit of the
	// official definitions, alone, with a prefix and an exponent from -1000 to
	// 1000, is within it.
	MaxValueBits = 1 << 20

	// MaxInputBits bounds the *big.Rat a caller passes to the exact API
	// (ConvertRat, CanonicalRat) and, through them, to the fhir package: about
	// 4 900 decimal digits. A float64 needs at most about 2 100 bits.
	MaxInputBits = 1 << 14
)

// ErrValueTooLarge is returned when the bound on the size of a code is above
// MaxValueBits, or the value a caller passes to the exact API is above
// MaxInputBits. The first comes in a ValidationError or a ConversionError, as
// the other errors of a code do; the second, like ErrNilValue, names the
// function and comes in neither.
var ErrValueTooLarge = errors.New("value is too large")

// ValidationError indicates an invalid UCUM code.
type ValidationError struct {
	// Code is the code that failed.
	Code string

	// Message describes the failure.
	Message string

	// Offset is the byte position in Code at which the problem was found, or -1
	// when the failure has no single position — a well-formed code that measures
	// the wrong property, for instance.
	Offset int

	// Err is the underlying cause, if any. It is what errors.Is and errors.As
	// see through.
	Err error
}

func (e *ValidationError) Error() string {
	if e.Offset >= 0 {
		return fmt.Sprintf("invalid UCUM code %q at position %d: %s", e.Code, e.Offset, e.Message)
	}
	return fmt.Sprintf("invalid UCUM code %q: %s", e.Code, e.Message)
}

// Unwrap returns the underlying cause.
func (e *ValidationError) Unwrap() error { return e.Err }

// ConversionError indicates a failed unit conversion.
type ConversionError struct {
	// From and To are the codes of the conversion that failed.
	From string
	To   string

	// Message describes the failure.
	Message string

	// Err is the underlying cause, if any. It is what errors.Is and errors.As
	// see through.
	Err error
}

func (e *ConversionError) Error() string {
	return fmt.Sprintf("cannot convert %q to %q: %s", e.From, e.To, e.Message)
}

// Unwrap returns the underlying cause.
func (e *ConversionError) Unwrap() error { return e.Err }

// PositionError carries the position at which a code failed to lex or parse, so
// that ValidationError can report it as a number instead of leaving it buried in
// prose.
type PositionError struct {
	offset int
	msg    string

	// err is the cause, kept so that a sentinel behind a positioned error is
	// still reachable with errors.Is.
	err error
}

// At returns an error carrying the position it happened at.
func At(offset int, format string, args ...any) *PositionError {
	return &PositionError{offset: offset, msg: fmt.Sprintf(format, args...)}
}

// AtCause returns an error carrying both a position and the sentinel behind it.
func AtCause(offset int, cause error, format string, args ...any) *PositionError {
	return &PositionError{offset: offset, msg: fmt.Sprintf(format, args...), err: cause}
}

func (e *PositionError) Error() string { return e.msg }

// Unwrap returns the underlying cause.
func (e *PositionError) Unwrap() error { return e.err }

// WithPosition attaches a position to an error that does not already carry one.
// The innermost position wins: the lexer knows exactly where it stopped, while
// the parser only knows which token it was looking at.
func WithPosition(err error, offset int) error {
	if err == nil {
		return nil
	}
	var pe *PositionError
	if errors.As(err, &pe) {
		return err
	}
	return &PositionError{offset: offset, msg: err.Error(), err: err}
}

// Offset returns the position an error carries, or -1 if it carries none.
func Offset(err error) int {
	var pe *PositionError
	if errors.As(err, &pe) {
		return pe.offset
	}
	return -1
}

// Validation wraps an internal error as a ValidationError for the code it
// came from, keeping the cause reachable through errors.Is. An error that is
// already a ValidationError is returned unchanged, so an inner code is not
// renamed by an outer call.
func Validation(code string, err error) error {
	if err == nil {
		return nil
	}
	var ve *ValidationError
	if errors.As(err, &ve) {
		return err
	}
	return &ValidationError{
		Code:    code,
		Message: err.Error(),
		Offset:  Offset(err),
		Err:     err,
	}
}

// Conversion wraps an internal error as a ConversionError between two
// codes. An error that is already a ConversionError is returned unchanged.
func Conversion(from, to string, err error) error {
	if err == nil {
		return nil
	}
	var ce *ConversionError
	if errors.As(err, &ce) {
		return err
	}
	return &ConversionError{From: from, To: to, Message: err.Error(), Err: err}
}
