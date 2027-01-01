// Package ucum provides UCUM (Unified Code for Units of Measure) services
// including validation, conversion, and canonical form computation.
//
// The engine, the grammar and the definitions live under internal/. This file is
// the whole public API: the interfaces, the value types and the constructors
// below, and the error types in errors.go.
package ucum

import (
	"errors"
	"fmt"
	"io"
	"math/big"

	"github.com/gofhir/ucum/v4/internal/engine"
)

// Service is the main interface for UCUM operations.
type Service interface {
	// Validate and Analyze read the syntax of a code and do not expand it, so
	// they accept a code above MaxValueBits. Every method below that expands a
	// code gives ErrValueTooLarge, before any arithmetic, for a code whose bound
	// (the sum over its symbols; see MaxValueBits) is above MaxValueBits, in a
	// ValidationError or a ConversionError; each side of Convert and
	// IsComparable is bounded alone. It rejects some codes that would reduce to
	// a small value, such as "'1000/'1000.'1000".
	//
	// An integer in place of a unit is positive and unsigned (UCUM §8), so "0",
	// "m/0" and "m.-2" are syntax errors; only an exponent carries a sign. A
	// code that divides by a unit a custom XML defines with value 0 is valid
	// here and fails with ErrDivisionByZero when expanded.
	Validate(code string) error
	// ValidateInProperty reports whether code measures property. A compound code
	// is judged against the definitions of the units that declare the property,
	// even where the code of one of them reads as something else, leaving out any
	// whose definition cannot be expanded.
	ValidateInProperty(code, property string) error
	Canonical(value float64, code string) (Pair, error)
	Convert(value float64, from, to string) (float64, error)
	IsComparable(code1, code2 string) (bool, error)
	Analyze(code string) (string, error)

	// Multiply and Divide write the result in the operands' own units, merging
	// the same atom into its smaller prefix: 12 cm times 3 cm is 36 cm2, and
	// 2 cm times 2 m is 400 cm2. An operand with a special or an arbitrary unit,
	// or a value that is not finite, gives the result in canonical units, and so
	// does a result that is zero, subnormal or infinite as a float64 in the
	// operands' units while its exact value is not zero, or whose composed code
	// would have an exponent beyond what a code can hold, or would be read as a
	// unit of another dimension (possible only with a custom XML).
	//
	// Each operand is bounded by MaxValueBits, and the code composed for the
	// result by twice that, since merging two prefixes of the same atom can build
	// a code larger than either operand; above that the error is ErrValueTooLarge.
	Multiply(v1, v2 Pair) (Pair, error)
	Divide(v1, v2 Pair) (Pair, error)
}

// The value types are defined in internal/engine, which produces them, and
// aliased here so that they are one type rather than two.
type (
	// Pair represents a numeric value with its UCUM unit code.
	Pair = engine.Pair

	// RatPair is a value with its UCUM unit code, held as an exact rational.
	RatPair = engine.RatPair

	// Definitions identifies the UCUM release a service was built from, as the
	// definitions themselves declare it.
	Definitions = engine.Definitions
)

// Identified is implemented by a service that can report which UCUM release it
// was built from. The values returned by New, NewFromReader and NewExact all
// satisfy it:
//
//	svc, _ := ucum.New()
//	defs := svc.(ucum.Identified).Definitions()
//	defs.Version   // "2.2"
//
// It matters for a consumer that has to state which release it implements — a
// FHIR server declaring the version of the UCUM code system it supports, for
// instance — and for one loading definitions through NewFromReader, which cannot
// otherwise tell what it just loaded.
//
// It is a separate interface rather than a method on Service so that adding it
// costs no import-path change: a method on Service would break every
// implementation of that interface and force a new major version on everyone.
type Identified interface {
	Definitions() Definitions
}

// PropertyLister is implemented by a service that can enumerate the properties
// its definitions declare — length, mass, force, mass concentration, and the
// hundred or so others in UCUM 2.2.
//
// It closes the loop with ValidateInProperty, which is otherwise a guessing
// game: the names come from ucum-essence.xml, so nothing tells a caller that the
// spelling is "mass concentration" rather than "concentration", and a wrong
// guess is reported as an unknown property rather than as a unit that does not
// measure it.
//
//	props := svc.(ucum.PropertyLister).Properties()
//
// Like Identified, it is a separate interface rather than a method on Service,
// so that adding it breaks no existing implementation of that interface.
type PropertyLister interface {
	Properties() []string
}

// UnitComposer is implemented by a service that can write the unit of a product
// or a quotient in the operands' own atoms. The services of every constructor of
// this package satisfy it:
//
//	code, err := svc.(ucum.UnitComposer).ComposeQuotient("mg/kg", "d") // "mg/(kg.d)"
//
// The exponents of each atom, which is a unit with its prefix, are added for a
// product and subtracted for a quotient, and atoms left with exponent zero are
// removed; nothing is converted, so mL and L stay apart. Numbers are kept, as a
// reduced fraction, and annotations are dropped. Exponents are written positive,
// with the denominator after a solidus: "m/s", "/s", "mg/(kg.d)", "1".
//
// An error of an operand is a ValidationError, as in the other methods. Operands
// whose result cannot be written give ErrNotComposable, which is the case of any
// special unit.
//
// Composing neither computes values nor expands definitions, so:
//
//   - When both operands have a value, and the divisor is not zero, the composed
//     code is worth exactly their product or quotient. A unit of value zero or
//     with a broken definition, possible only with a custom XML, is not detected.
//   - MaxValueBits is not checked, on the operands or on the result, which can be
//     above it. Validate accepts such a code, and a method that expands it rejects it.
//   - A case-insensitive service reads its own vocabulary and writes the
//     case-sensitive one, as Multiply does, so its result is not to be given back
//     to it: GS (gauss) is written G, which it reads as gram.
//
// Like Identified, it is a separate interface rather than a method on Service,
// so that adding it breaks no existing implementation of that interface.
type UnitComposer interface {
	ComposeProduct(left, right string) (string, error)
	ComposeQuotient(left, right string) (string, error)
}

// ValidateCanonicalUnits reports whether code reduces to the given canonical
// form, which is the question "is this a length?" asked dimensionally rather
// than by name.
//
// The canonical form is written the way Canonical returns it: base units in
// alphabetical order with their exponents, so "g.m-3" for a mass concentration
// and "g.m.s-2" for a force. Note that the canonical unit of mass is the gram,
// not the kilogram, so "kg" is a valid code but never a canonical form.
//
// It is a function rather than a method because it needs nothing a Service does
// not already expose, which means it works against any implementation of the
// interface, including a test double.
func ValidateCanonicalUnits(svc Service, code, canonical string) error {
	pair, err := svc.Canonical(1, code)
	if errors.Is(err, ErrOutOfRange) {
		// La pregunta es de dimensión, y 1 Ym13 (10^312 m13) no cabe en
		// float64 aunque su unidad canónica exista. canonical tiene que estar
		// escrito en forma canónica (vuelve igual, con valor 1) y medir lo
		// mismo que code.
		return validateCanonicalByComparison(svc, code, canonical)
	}
	if err != nil {
		return err
	}
	if pair.Code != canonical {
		return &ValidationError{
			Code:    code,
			Message: fmt.Sprintf("unit %q does not reduce to %q (its canonical form is %s)", code, canonical, pair.Code),
			Offset:  -1,
		}
	}
	return nil
}

// validateCanonicalByComparison es ValidateCanonicalUnits sin el valor de
// code, para cuando 1 en esa unidad no cabe en float64.
func validateCanonicalByComparison(svc Service, code, canonical string) error {
	// Como en la vía normal, una forma que no es canónica (no se analiza, no
	// cabe o no vuelve igual) es «does not reduce», no el error de esa forma.
	// Una forma que vuelve con el mismo código vale 1: no lleva prefijos.
	own, err := svc.Canonical(1, canonical)
	if err != nil || own.Code != canonical {
		return notReducing(code, canonical)
	}
	same, err := svc.IsComparable(code, canonical)
	if err != nil || !same {
		return notReducing(code, canonical)
	}
	return nil
}

func notReducing(code, canonical string) error {
	return &ValidationError{
		Code:    code,
		Message: fmt.Sprintf("unit %q does not reduce to %q", code, canonical),
		Offset:  -1,
	}
}

// ExactService extends Service with exact rational arithmetic, for callers that
// need results free of float64 rounding — currency-style decimal storage,
// comparisons that must not depend on the last bits, or conversion factors that
// are cached and composed.
//
// It is additive: the float64 methods of Service behave the same and are still
// the right choice for the logarithmic and trigonometric scales, which have no
// exact rational form.
//
// The service returned by New and NewFromReader also satisfies this interface,
// so a type assertion covers a Service you already hold, including one built
// from custom definitions:
//
//	svc, err := ucum.NewFromReader(defs)
//	exact := svc.(ucum.ExactService)
//
// An implementation does not modify a *big.Rat it is given, and every *big.Rat
// it returns belongs to the caller, shared with nothing: changing it changes
// neither the input nor a later result. The services of this package do both.
type ExactService interface {
	Service

	// ConversionFactor returns the exact factor to multiply a value in `from`
	// by to obtain the value in `to`. It fails with ErrNotLinear if either unit
	// is special, and with an error if the units are not commensurable. The
	// result can be cached and composed by the caller. Errors come in the order
	// of Convert: the syntax of from, the syntax of to, then the expansion of
	// from and of to; ErrNotLinear is decided before either expansion. A code
	// above MaxValueBits is ErrValueTooLarge, each side alone, after ErrNotLinear.
	ConversionFactor(from, to string) (*big.Rat, error)

	// ConvertRat converts an exact value between units, including the affine
	// temperature scales. It fails with ErrNotRational when the mapping has no
	// exact rational form. A nil value is reported first, then a value above
	// MaxInputBits bits (size of the numerator plus size of the denominator):
	// ErrValueTooLarge, which names the function and is no ConversionError or
	// ValidationError, and which wins over every code error, a division by zero
	// and ErrNotRational. The unit errors then follow the order of
	// ConversionFactor, and a code above MaxValueBits is ErrValueTooLarge.
	ConvertRat(value *big.Rat, from, to string) (*big.Rat, error)

	// CanonicalRat returns the exact canonical (base-unit) form of a value.
	// It fails with ErrNotRational under the same conditions as ConvertRat, and
	// with ErrValueTooLarge for a value above MaxInputBits bits (checked right
	// after nil, before the code) or a code above MaxValueBits, as ConvertRat.
	CanonicalRat(value *big.Rat, code string) (RatPair, error)
}

// New creates a Service using the embedded ucum-essence.xml definitions.
//
// It expands [pi] to know where a tangent scale ends, and that is the only
// definition it expands: a [pi] whose bound is above MaxValueBits makes New
// return an error for which errors.Is(err, ErrValueTooLarge) is true. It is not
// a ValidationError or a ConversionError: those belong to the methods of Service,
// and New reports the definitions, not a code. A broken definition of any other
// unit is found when it is canonicalized.
func New() (Service, error) {
	return engine.New(nil, false)
}

// NewFromReader creates a Service loading definitions from a custom source.
// Like New, it returns an error that matches ErrValueTooLarge (and is not a
// ValidationError) for a [pi] above MaxValueBits. A
// definition whose bound is above it, which a deep chain of definitions that
// cancel can reach, fails when it is expanded; see MaxValueBits.
//
// In a definition a special unit is a difference, as in an algebraic term: a
// unit defined as 3 mCel is 0.003 K, and one defined with a non-linear scale
// (3 dB) or with an exponent other than 1 on a special unit (Cel2) fails when it
// is expanded. The same holds for the reference quantity of a special unit whose
// function uses it; the tangents give radians and do not. The definition of an
// arbitrary unit is not expanded.
func NewFromReader(r io.Reader) (Service, error) {
	return engine.New(r, false)
}

// NewExact creates a Service with the exact rational API, using the embedded
// ucum-essence.xml definitions.
func NewExact() (ExactService, error) {
	return engine.New(nil, false)
}

// NewCaseInsensitive creates a Service that resolves codes in UCUM's
// case-insensitive vocabulary.
//
// UCUM defines a case-insensitive variant of every terminal symbol, "to be used
// when there is a risk of upper and lower case to be confused", and states that
// "case insensitive symbols are incompatible to the case sensitive symbols". They
// are two parallel vocabularies, and a service resolves in one of them only —
// mixing would make codes ambiguous, since "G" is Gauss case-sensitively and gram
// case-insensitively.
//
// Within this variant case carries no meaning, so "MG/DL", "mg/dl" and "Mg/Dl"
// are the same code. Use it for data from a system that cannot preserve case;
// FHIR uses the case-sensitive form, so New is the right choice there.
//
// Canonical forms are reported in case-sensitive codes in both variants, so that
// a canonical form is a stable comparison key regardless of which vocabulary
// produced it.
func NewCaseInsensitive() (Service, error) {
	return engine.New(nil, true)
}

// NewCaseInsensitiveFromReader creates a case-insensitive Service loading
// definitions from a custom source.
func NewCaseInsensitiveFromReader(r io.Reader) (Service, error) {
	return engine.New(r, true)
}
