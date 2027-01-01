package ucum

import (
	"github.com/gofhir/ucum/v4/internal/engine"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// The error types and sentinels live in internal/ucumerr so that the lexer, the
// parser and the engine can construct them without importing this package, which
// would be a cycle. They are re-exported here because they are part of the public
// API, and the re-export is exact:
//
//   - The types are aliases, not new types, so errors.As(err, **ucum.ValidationError)
//     matches an error a lower layer built.
//   - The sentinels are the same interface values, so errors.Is matches whichever
//     name a caller reaches for.
type (
	// ValidationError indicates an invalid UCUM code. Offset is the byte
	// position in Code at which the problem was found, or -1 when the failure
	// has no single position.
	ValidationError = ucumerr.ValidationError

	// ConversionError indicates a failed unit conversion between two codes.
	ConversionError = ucumerr.ConversionError
)

var (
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
	ErrDivisionByZero = ucumerr.ErrDivisionByZero

	// ErrCodeTooLong is returned for a code longer than MaxCodeLength.
	ErrCodeTooLong = ucumerr.ErrCodeTooLong

	// ErrCodeTooComplex is returned for a code nested deeper than
	// MaxNestingDepth.
	ErrCodeTooComplex = ucumerr.ErrCodeTooComplex

	// ErrExponentTooLarge is returned for an exponent whose magnitude exceeds
	// MaxExponent, and, as a defense, for a canonical exponent that does not fit
	// in an int (UCUM §19 ■1: an implementation need not represent every
	// dimension). With the bound on the size of a code (MaxValueBits) a service
	// does not reach the second case: such an exponent needs a bound above 2^63,
	// and ErrValueTooLarge comes first.
	ErrExponentTooLarge = ucumerr.ErrExponentTooLarge

	// ErrOutOfRange is returned by Canonical, Convert, Multiply and Divide when
	// a finite value gives a result beyond the largest float64, or one that is
	// not zero and rounds to zero: 1000 B is 10^1000 and 1e-300 ym is 10^-324 m.
	// For linear units the exact API (NewExact) gives the result as a *big.Rat.
	ErrOutOfRange = ucumerr.ErrOutOfRange

	// ErrOutOfDomain is returned when a value has no image on the special scale
	// it is converted to: 0 or a negative number into a logarithmic unit such as
	// B or [pH], a negative number into a square-root unit, or an angle of
	// π/2 radians or more in absolute value into a tangent unit ([p'diop],
	// %[slope]), where arctan returns only (-π/2, π/2); π is the [pi] of the
	// definitions, and a model without a [pi], or whose [pi] is not a positive
	// number without dimension, has no such check. It is also the
	// error for a negative number given in a square-root unit (strictly, a value
	// whose product with the unit's prefix is negative), which is no value of
	// that scale: the image of the square root is [0, ∞). The exact API returns
	// ErrNotRational for any value of a square-root unit or of a tangent unit
	// instead.
	ErrOutOfDomain = ucumerr.ErrOutOfDomain

	// ErrNotLinear is returned by ConversionFactor when one of the units sits on
	// a non-ratio scale. Between Cel and [degF] the relation is affine
	// (Cel = ([degF] - 32) * 5/9), so no single multiplicative factor describes
	// it; use ConvertRat instead.
	ErrNotLinear = engine.ErrNotLinear

	// ErrNotRational is returned by ConvertRat and CanonicalRat when a special
	// unit's mapping is not a rational function — logarithmic ([pH], B, Np,
	// bit_s, [hp'_X]), trigonometric ([p'diop], %[slope]) or square root. Their
	// results are irrational in general, so they cannot be represented exactly
	// as a *big.Rat. Use Convert or Canonical for those.
	ErrNotRational = engine.ErrNotRational

	// ErrNotComposable is returned by the methods of UnitComposer when both
	// operands are valid codes and the unit of the result cannot be written: an
	// operand has a special unit, or the composed code would be too long, would
	// have an exponent above MaxExponent or a number that does not fit, or would
	// be read as something else (possible only with a custom XML). The
	// error returned also matches the cause when it has a sentinel, such as
	// ErrExponentTooLarge or ErrCodeTooLong. It is not a ValidationError: the
	// operands are valid.
	ErrNotComposable = ucumerr.ErrNotComposable

	// ErrNilValue is returned when a *big.Rat argument is nil.
	ErrNilValue = engine.ErrNilValue

	// ErrValueTooLarge is returned for an exact value above its bound, in two
	// cases (see MaxValueBits and MaxInputBits).
	//
	// A code whose bound is above MaxValueBits: the bound is a sum over the
	// symbols of the code, computed from its syntax before any arithmetic, so it
	// rejects some codes that would reduce to a small value, such as
	// "'1000/'1000.'1000". It comes from every method that expands a code,
	// wrapped in a ValidationError or a ConversionError like the other errors of
	// a code, and from New, for a definition of [pi] above the bound, which is
	// neither a ValidationError nor a ConversionError: it is no error of a
	// code.
	// Validate and Analyze do not expand and do not give it. Multiply and Divide
	// give it for a result unit above twice MaxValueBits.
	//
	// A *big.Rat above MaxInputBits bits given to ConvertRat or CanonicalRat,
	// and to ConvertDecimal, CanonicalKey and Compare of package fhir. It is
	// checked first, right after the nil check, before any code, so it wins over
	// an invalid code, a division by zero or ErrNotRational. Like ErrNilValue it
	// names the function and is no ConversionError or ValidationError:
	// errors.As does not find them.
	ErrValueTooLarge = ucumerr.ErrValueTooLarge
)

// MaxCacheEntries is how many parsed codes a service keeps per cache generation.
//
// A service caches the codes it is given so that repeating one is cheap, and what
// it is given is not under its control: an annotation is free text, so
// "mg/dL{lot17}" is a valid code and there are unboundedly many of them. The
// bound is generous — a deployment sees tens of distinct codes, not thousands —
// and eviction costs a reparse, not an error.
const MaxCacheEntries = engine.MaxCacheEntries

// Bounds on the size of a code this package will parse.
//
// UCUM states no such bounds, because it describes a notation rather than an
// implementation. An implementation that takes codes from the network needs them
// anyway: without them a short string is enough to exhaust the process. "m2e9"
// spent minutes building an integer of billions of digits, and two hundred nested
// parentheses crashed canonicalization with a stack overflow, which recover
// cannot catch.
//
// They are set far above anything real. The longest code in the official suite is
// 17 bytes, the longest in the FHIR ucum-common value set is 21, the deepest
// nesting in either is one, and no definition in ucum-essence.xml uses an
// exponent outside [-4, 4].
const (
	// MaxCodeLength is the longest code accepted, in bytes. It also bounds the
	// depth of an expression written without parentheses, since each level costs
	// at least one byte.
	MaxCodeLength = ucumerr.MaxCodeLength

	// MaxNestingDepth is the deepest parenthesis nesting accepted.
	MaxNestingDepth = ucumerr.MaxNestingDepth

	// MaxExponent is the largest exponent magnitude accepted.
	MaxExponent = ucumerr.MaxExponent
)

// Bounds on the size of an exact value, in bits. The size of a rational is the
// bits of its numerator plus the bits of its denominator, counting 1 for the
// denominator of an integer.
const (
	// MaxValueBits is the largest bound a code may have. The bound is a sum over
	// the symbols of the code, not the size of its result: it is computed from
	// the syntax tree before any arithmetic, and it is at least the size of
	// every value the expansion builds. Every unit of the official definitions,
	// alone, with a prefix and an exponent from -1000 to 1000, is within it.
	// Multiply and Divide check the code they compose for the result against
	// twice this number. A code above it is ErrValueTooLarge.
	MaxValueBits = ucumerr.MaxValueBits

	// MaxInputBits is the largest *big.Rat a caller may pass to ConvertRat and
	// CanonicalRat, and through them to the fhir package: 16 384 bits, about
	// 4 900 decimal digits. A float64 needs at most about 2 100. A larger value
	// is ErrValueTooLarge, checked before anything about the code.
	MaxInputBits = ucumerr.MaxInputBits
)
