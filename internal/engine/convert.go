package engine

import (
	"errors"
	"fmt"
	"math"
	"math/big"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// The conversion API: Canonical, Convert, IsComparable, Multiply and Divide.
//
// Each of them maps values onto a canonical scale and combines them there. The
// exact rational path is preferred and rounds once at the end; the float64
// handlers are the fallback for the scales that have no rational form.
//
// Todo método que expande un código revisa antes su cota (bound.go): un código
// sobre ucumerr.MaxValueBits es ucumerr.ErrValueTooLarge, antes de cualquier
// aritmética. Multiply y Divide revisan además el código que componen contra el
// doble de esa cota.

// Canonical returns the canonical (base-unit) form of a value+code pair.
func (s *Service) Canonical(value float64, code string) (Pair, error) {
	v, can, err := s.canonicalScalar(value, code)
	if err != nil {
		return Pair{}, ucumerr.Validation(code, err)
	}
	return Pair{Value: v, Code: expr.ComposeCanonicalUnits(can)}, nil
}

// canonicalScalar maps value onto the canonical scale of code and scales it by
// the canonical factor, rounding once.
func (s *Service) canonicalScalar(value float64, code string) (float64, *model.Canonical, error) {
	t, can, err := s.canonicalParts(code)
	if err != nil {
		return 0, nil, err
	}

	// Preferred path: map and scale entirely in exact arithmetic.
	if rv := decimal.RatFromFloat(value); rv != nil {
		mapped, err := s.toCanonicalRat(t, code, rv)
		switch {
		case err == nil:
			out, err := roundRat(decimal.MulRat(mapped, mapped, can.Value.Rat()))
			if err != nil {
				return 0, nil, valueError(err, value, code, true)
			}
			return out, can, nil
		case !errors.Is(err, ErrNotRational):
			return 0, nil, err
		}

		// Escala no racional: por float64, con el rango verificado.
		x, err := mapScalar(s.specialUseForTerm(t), value)
		if err != nil {
			return 0, nil, valueError(err, value, code, false)
		}
		out, err := x.linearTimes(can.Value.Rat())
		if err != nil {
			return 0, nil, valueError(err, value, code, false)
		}
		return out, can, nil
	}

	// Una entrada no finita pasa sin verificar (#55).
	return decimal.MulExact(s.mapFloat(t, value), can.Value.Rat()), can, nil
}

// mapFloat maps value onto the canonical scale of an already-resolved expr.Term,
// using the float64 handler. It serves the scales that have no exact rational
// form; everything else goes through toCanonicalRat.
//
// Special units sit on non-ratio scales, so the multiplicative factor alone
// does not describe them: the handler has to map the value first (Cel adds an
// offset, [pH] exponentiates, B[V] takes a power). Skipping it would silently
// return the raw input value, making canonical forms non-comparable.
func (s *Service) mapFloat(t *expr.Term, value float64) float64 {
	if use := s.specialUseForTerm(t); use != nil {
		return use.ToCanonical(value)
	}
	return value
}

// specialContextOf reports how special units in this expr.Term are to be read. A expr.Term
// that is a lone special symbol is standalone; anything else puts its units into
// an algebraic relationship.
func (s *Service) specialContextOf(t *expr.Term) specialContext {
	if s.specialUseForTerm(t) != nil {
		return specialStandalone
	}
	return specialAsDelta
}

// canonicalParts parses a code and canonicalizes it, returning both the AST
// (needed to detect special units) and the canonical form.
func (s *Service) canonicalParts(code string) (*expr.Term, *model.Canonical, error) {
	t, err := s.parseCached(code)
	if err != nil {
		return nil, nil, err
	}
	can, err := s.canonicalOf(t)
	if err != nil {
		return nil, nil, err
	}
	return t, can, nil
}

// canonicalOf es la forma canónica de un código ya analizado, si su cota cabe en
// MaxValueBits. Es el punto común de todo código de quien llama que se expande.
func (s *Service) canonicalOf(t *expr.Term) (*model.Canonical, error) {
	if err := s.checkBound(t, ucumerr.MaxValueBits); err != nil {
		return nil, err
	}
	return s.canonicalizeTerm(t, s.specialContextOf(t), 0, fullExpansion)
}

// parsePair analiza los dos códigos antes de expandir ninguno, para que un
// error de sintaxis del segundo no espere a la expansión del primero. Devuelve
// el error sin envolver y el código que falló, con el que quien llama lo
// envuelve.
func (s *Service) parsePair(code1, code2 string) (t1, t2 *expr.Term, bad string, err error) {
	if t1, err = s.parseCached(code1); err != nil {
		return nil, nil, code1, err
	}
	if t2, err = s.parseCached(code2); err != nil {
		return nil, nil, code2, err
	}
	return t1, t2, "", nil
}

// pairParts son los AST y las formas canónicas de dos códigos.
type pairParts struct {
	t1, t2     *expr.Term
	can1, can2 *model.Canonical
}

// canonicalPairParts es canonicalParts para dos códigos, con el orden de
// parsePair: la sintaxis de los dos y después la expansión del primero y la del
// segundo. En un error, bad es el código que falló.
func (s *Service) canonicalPairParts(code1, code2 string) (p pairParts, bad string, err error) {
	if p.t1, p.t2, bad, err = s.parsePair(code1, code2); err != nil {
		return pairParts{}, bad, err
	}
	if p.can1, err = s.canonicalOf(p.t1); err != nil {
		return pairParts{}, code1, err
	}
	if p.can2, err = s.canonicalOf(p.t2); err != nil {
		return pairParts{}, code2, err
	}
	return p, "", nil
}

// zeroAlphaDestination reports whether t is a special unit whose scale factor α
// is 0, which no value can be converted into: x' = f(x)/α does not exist.
func (s *Service) zeroAlphaDestination(t *expr.Term) bool {
	// Sin construir el special.Use: esta guarda corre en cada conversión, y sin
	// prefijo α vale 1.
	sym, _ := s.loneSpecial(t)
	return sym != nil && sym.Prefix != nil && sym.Prefix.Value.IsZero()
}

// Convert converts a value from one unit to another.
func (s *Service) Convert(value float64, from, to string) (float64, error) {
	srcTerm, err := s.parseCached(from)
	if err != nil {
		return 0, ucumerr.Conversion(from, to, err)
	}
	dstTerm, err := s.parseCached(to)
	if err != nil {
		return 0, ucumerr.Conversion(from, to, err)
	}

	srcCan, err := s.getCanonical(from)
	if err != nil {
		return 0, ucumerr.Conversion(from, to, err)
	}
	dstCan, err := s.getCanonical(to)
	if err != nil {
		return 0, ucumerr.Conversion(from, to, err)
	}

	// Check comparability: canonical unit strings must match.
	if err := requireComparable(from, to, srcCan, dstCan); err != nil {
		return 0, err
	}

	// A zero destination factor (a unit a custom XML defines with value 0) would
	// divide by zero.
	if dstCan.Value.IsZero() {
		return 0, ucumerr.Conversion(from, to, ucumerr.ErrDivisionByZero)
	}
	// Un prefijo de valor 0 delante de una escala especial divide por α = 0 al
	// pasar al destino (§22 ■4): es una propiedad de la unidad, no del valor, y
	// va antes que el dominio y que una entrada no finita.
	if s.zeroAlphaDestination(dstTerm) {
		return 0, ucumerr.Conversion(from, to, ucumerr.ErrDivisionByZero)
	}

	parts := convertParts{
		srcTerm: srcTerm, dstTerm: dstTerm,
		srcCan: srcCan, dstCan: dstCan,
		from: from, to: to,
	}

	// Preferred path: run the whole conversion in exact rational arithmetic and
	// round once at the end. Combining canonical factors that were each already
	// rounded to float64 loses exactness even when the true result is
	// representable — L -> mL came out as 1000.0000000000001 because 1/1000 and
	// 1/1000000 are not binary fractions while their exact quotient is 1000 —
	// and the affine temperature handlers compounded it further.
	if rv := decimal.RatFromFloat(value); rv != nil {
		mapped, err := s.toCanonicalRat(srcTerm, from, rv)
		if err == nil {
			var out float64
			out, err = s.convertRounded(mapped, parts)
			switch {
			case err == nil:
				return out, nil
			case errors.Is(err, ucumerr.ErrOutOfRange):
				return 0, ucumerr.Conversion(from, to, valueError(err, value, from, true))
			}
		}
		if !errors.Is(err, ErrNotRational) {
			return 0, ucumerr.Conversion(from, to, err)
		}

		// Escala no racional: por float64, con el rango y el dominio
		// verificados.
		return s.convertFloat(value, parts)
	}

	// Una entrada no finita pasa sin verificar (#55).
	result := value

	// Step 1: If source is special, convert value to canonical first.
	if srcUse := s.specialUseForTerm(srcTerm); srcUse != nil {
		result = srcUse.ToCanonical(result)
	}

	// Step 2: Multiplicative conversion, exact factor with a single rounding.
	result = decimal.MulExact(result, decimal.QuoRat(new(big.Rat), srcCan.Value.Rat(), dstCan.Value.Rat()))

	// Step 3: If dest is special, convert from canonical.
	if dstUse := s.specialUseForTerm(dstTerm); dstUse != nil {
		result = dstUse.FromCanonical(result)
	}

	return result, nil
}

// convertRounded es el resto de la conversión exacta de Convert, desde el valor
// ya llevado a la escala canónica de origen, y redondea una vez. Gasta mapped.
// El error es ucumerr.ErrOutOfRange, o ErrNotRational si la escala de destino no
// tiene forma racional.
//
// Sin una escala especial de destino el resultado es mapped·origen/destino, que
// solo se redondea: no se reduce, así que no hay MCD (ver decimal.Quotient).
func (s *Service) convertRounded(mapped *big.Rat, p convertParts) (float64, error) {
	use := s.specialUseForTerm(p.dstTerm)
	if use == nil {
		// El 0 es el del valor canónico, no el de la entrada: 0 Cel no lo es.
		if mapped.Sign() == 0 {
			return 0, nil
		}
		return roundQuotient(decimal.NewQuotient(mapped).Mul(p.srcCan.Value.Rat()).Quo(p.dstCan.Value.Rat()))
	}
	decimal.MulRat(mapped, mapped, p.srcCan.Value.Rat())
	decimal.QuoRat(mapped, mapped, p.dstCan.Value.Rat())
	exact, ok := use.FromCanonicalRat(mapped)
	if !ok {
		return 0, ErrNotRational
	}
	return roundRat(exact)
}

// IsComparable returns true if the two unit codes have the same canonical units.
//
// Errors come in the order of Convert: the syntax of code1, the syntax of
// code2, then the expansion of code1 and of code2. A syntax error in code2 is
// reported without expanding code1.
func (s *Service) IsComparable(code1, code2 string) (bool, error) {
	if _, _, bad, err := s.parsePair(code1, code2); err != nil {
		return false, ucumerr.Validation(bad, err)
	}
	can1, err := s.getCanonical(code1)
	if err != nil {
		return false, ucumerr.Validation(code1, err)
	}
	can2, err := s.getCanonical(code2)
	if err != nil {
		return false, ucumerr.Validation(code2, err)
	}
	return expr.ComposeCanonicalUnits(can1) == expr.ComposeCanonicalUnits(can2), nil
}

// Multiply multiplies two value/unit pairs. The result is written in the
// operands' own units (12 cm times 3 cm is 36 cm2), or in the canonical unit
// when an operand is a special or arbitrary unit; see productResult.
func (s *Service) Multiply(v1, v2 Pair) (Pair, error) {
	return s.combine(v1, v2, expr.OpMultiplication)
}

// Divide divides two value/unit pairs, with the result unit chosen as Multiply
// chooses it: 12 cm2 divided by 3 cm is 4 cm.
func (s *Service) Divide(v1, v2 Pair) (Pair, error) {
	return s.combine(v1, v2, expr.OpDivision)
}

// combine is the shared body of Multiply and Divide. Both map each operand onto
// its canonical scale, combine the operands, combine the canonical factors and
// round once; they differ in the operator and in division having to reject a
// zero divisor.
//
// The exact result is then rewritten in the operands' own units where they
// allow it. Where they do not, and on the float64 fallback, the result stays in
// the canonical unit.
func (s *Service) combine(v1, v2 Pair, op expr.Operator) (Pair, error) {
	parts, bad, err := s.canonicalPairParts(v1.Code, v2.Code)
	if err != nil {
		return Pair{}, ucumerr.Validation(bad, err)
	}
	t1, can1, t2, can2 := parts.t1, parts.can1, parts.t2, parts.can2

	div := op == expr.OpDivision
	if div && can2.Value.IsZero() {
		return Pair{}, ucumerr.Validation(v2.Code, ucumerr.ErrDivisionByZero)
	}

	sign := 1
	if div {
		sign = -1
	}
	units, err := mergeUnitLists(can1.Units, can2.Units, sign)
	if err != nil {
		// El exponente que no cabe es el del resultado, no el de un operando: el
		// mensaje nombra la operación, como combineError.
		return Pair{}, ucumerr.Validation(v1.Code, fmt.Errorf("%s %s %s: %w", v1.Code, combineOp(sign < 0), v2.Code, err))
	}
	code := expr.ComposeCanonicalUnits(&model.Canonical{Units: units})

	// Preferred path: both operands mapped and combined in exact arithmetic,
	// with a single rounding at the end.
	m1, m2, err := s.mappedRats(t1, t2, v1, v2)
	switch {
	case err == nil && m1 != nil:
		if div {
			// A special operand maps to exactly zero when its input is exactly
			// the bottom of its scale: -273.15 Cel, or -273150 mCel, which
			// float64 represents. Guarded so big.Rat.Quo cannot panic.
			if m2.Sign() == 0 {
				return Pair{}, zeroDivisorValue(v2)
			}
			decimal.QuoRat(m1, m1, m2)
		} else {
			decimal.MulRat(m1, m1, m2)
		}
		p, ok, err := s.productResult(t1, t2, div, m1, can1, can2, code)
		if err != nil {
			return Pair{}, ucumerr.Validation(v1.Code, fmt.Errorf("%s %s %s: %w", v1.Code, combineOp(div), v2.Code, err))
		}
		if ok {
			return p, nil
		}
		// El factor de la multiplicación o el cociente de las formas canónicas se calcula solo
		// aquí: el camino del código compuesto no lo necesita (productResult).
		out, err := roundQuotient(canonicalQuotient(m1, can1, can2, div))
		if err != nil {
			return Pair{}, ucumerr.Validation(v1.Code, combineError(err, v1, v2, div, true))
		}
		return Pair{Value: out, Code: code}, nil
	case err != nil && !errors.Is(err, ErrNotRational):
		return Pair{}, ucumerr.Validation(v1.Code, err)
	case err != nil:
		// Escala no racional, operandos finitos: por float64, con el rango
		// verificado.
		out, err := s.combineFloat(t1, t2, v1, v2, div, canonicalFactor(can1, can2, div))
		if err != nil {
			return Pair{}, err
		}
		return Pair{Value: out, Code: code}, nil
	}

	// Un operando no finito pasa sin verificar (#55), pero el otro, si es
	// finito, sí.
	if err := s.checkOperandValues(t1, t2, v1, v2); err != nil {
		return Pair{}, err
	}
	val1, val2 := s.mapFloat(t1, v1.Value), s.mapFloat(t2, v2.Value)
	combined := val1 * val2
	if div {
		if val2 == 0 {
			return Pair{}, zeroDivisorValue(v2)
		}
		combined = val1 / val2
	}
	return Pair{Value: decimal.MulExact(combined, canonicalFactor(can1, can2, div)), Code: code}, nil
}

// canonicalFactor es el valor de la forma canónica del resultado de v1 op v2.
// Es la multiplicación o el cociente de las de los operandos; can2 no es cero
// si div.
func canonicalFactor(can1, can2 *model.Canonical, div bool) *big.Rat {
	if div {
		return decimal.QuoRat(new(big.Rat), can1.Value.Rat(), can2.Value.Rat())
	}
	return decimal.MulRat(new(big.Rat), can1.Value.Rat(), can2.Value.Rat())
}

// checkOperandValues verifica que cada operando finito exista en su escala: un
// negativo en una escala de raíz cuadrada no existe (plan 013). Con un operando
// no finito no se pasa por mapSpecial, que es quien lo verifica.
func (s *Service) checkOperandValues(t1, t2 *expr.Term, v1, v2 Pair) error {
	for _, o := range []struct {
		t *expr.Term
		v Pair
	}{{t1, v1}, {t2, v2}} {
		if use := s.specialUseForTerm(o.t); use != nil && finite(o.v.Value) && !use.HasValue(o.v.Value) {
			return ucumerr.Validation(o.v.Code, valueError(ucumerr.ErrOutOfDomain, o.v.Value, o.v.Code, false))
		}
	}
	return nil
}

// finite dice si v no es NaN ni ±Inf.
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// combineError agrega al error de rango la operación que lo produjo.
func combineError(err error, v1, v2 Pair, div, exact bool) error {
	return valueError(err, v1.Value, fmt.Sprintf("%s %s %v %s", v1.Code, combineOp(div), v2.Value, v2.Code), exact)
}

// combineOp nombra la operación de Multiply o Divide en un mensaje de error.
func combineOp(div bool) string {
	if div {
		return "divided by"
	}
	return "times"
}

// zeroDivisorValue reports a divisor whose *value* is zero, as opposed to a unit
// expression that cancels to zero. Both are ucumerr.ErrDivisionByZero, since a caller
// asking "was this a division by zero?" means the same question either way, but
// the message says which one happened.
func zeroDivisorValue(divisor Pair) error {
	return &ucumerr.ValidationError{
		Code:    divisor.Code,
		Message: fmt.Sprintf("the divisor has a value of zero (%v %s)", divisor.Value, divisor.Code),
		Offset:  -1,
		Err:     ucumerr.ErrDivisionByZero,
	}
}

// mappedRats maps both operands onto their canonical scales exactly, without the
// canonical factors. It returns nil results when an operand is not finite, and
// ErrNotRational when a scale has no rational form.
func (s *Service) mappedRats(t1, t2 *expr.Term, v1, v2 Pair) (m1, m2 *big.Rat, err error) {
	r1, r2 := decimal.RatFromFloat(v1.Value), decimal.RatFromFloat(v2.Value)
	if r1 == nil || r2 == nil {
		return nil, nil, nil
	}
	m1, err = s.toCanonicalRat(t1, v1.Code, r1)
	if err != nil {
		return nil, nil, err
	}
	m2, err = s.toCanonicalRat(t2, v2.Code, r2)
	if err != nil {
		return nil, nil, err
	}
	return m1, m2, nil
}
