package fhir

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Decimal is a FHIR decimal: an exact value together with the precision its
// source declared.
//
// FHIR R5 requires that "implementations SHALL handle decimal values in ways
// that preserve and respect the precision of the value as represented for
// presentation purposes", and states that "0.010 is regarded as different to
// 0.01". A float64 cannot carry that distinction and neither can a big.Rat: both
// hold 0.010 and 0.01 as the same number. Decimal keeps the value exact and the
// precision alongside it, which is the representation the specification itself
// suggests.
//
// The zero Decimal is zero with unlimited precision. Build one with ParseDecimal
// so the precision comes from the text, which is where FHIR expresses it.
type Decimal struct {
	value   *big.Rat
	sigFigs int // 0 means unlimited
	// Una suma o resta con precisión declarada se resuelve en lugares, que la
	// cuenta de cifras no dice cuando el valor redondea a una cifra más o queda
	// bajo su resolución. places cuenta los decimales (negativo si la
	// resolución es más gruesa que las unidades) y solo vale con resolved.
	places   int
	resolved bool
}

// ParseDecimal reads a FHIR decimal from its textual form, taking the precision
// from the way it is written.
//
// Significant figures follow the usual convention: leading zeros are not
// significant, trailing zeros after a decimal point are.
//
//	"0.01"    1 significant figure
//	"0.010"   2 — the trailing zero is why FHIR calls these different values
//	"1.50"    3
//	"1.5e3"   2, the exponent does not add precision
//
// A value written without a decimal point — "100", "42" — is taken to have
// unlimited precision rather than a guessed one. Writing "1.00e2" states three
// figures unambiguously, which is the reason that notation exists.
func ParseDecimal(s string) (Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Decimal{}, fmt.Errorf("empty decimal")
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return Decimal{}, fmt.Errorf("invalid decimal %q", s)
	}
	return Decimal{value: v, sigFigs: significantFigures(s)}, nil
}

// maxFigures limita las cifras declaradas, para que las cuentas entre cifras y
// lugares no se desborden con los exponentes que lee ParseDecimal, tampoco en
// 32 bits. Un texto con tantas cifras ya ocupa 1 GB.
const maxFigures = 1 << 30

// NewDecimal builds a Decimal from an exact value and an explicit precision, for
// a caller that has the two separately. A sigFigs of zero means unlimited, as
// does a negative one, and a sigFigs above 2^30 is taken as 2^30.
func NewDecimal(value *big.Rat, sigFigs int) Decimal {
	if value == nil {
		return Decimal{}
	}
	sigFigs = min(max(sigFigs, 0), maxFigures)
	return Decimal{value: new(big.Rat).Set(value), sigFigs: sigFigs}
}

// significantFigures counts the significant digits in a decimal literal.
func significantFigures(s string) int {
	// The exponent conveys magnitude, not precision.
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimLeft(s, "+-")

	if !strings.Contains(s, ".") {
		// No decimal point: the precision is not stated, so nothing is claimed.
		return 0
	}

	digits := strings.Replace(s, ".", "", 1)

	// Leading zeros place the value, they do not measure it. Zeros after the
	// first non-zero digit do, including trailing ones.
	trimmed := strings.TrimLeft(digits, "0")
	if trimmed == "" {
		// All zeros: "0.00" states two figures of resolution.
		return len(digits) - 1
	}
	return len(trimmed)
}

// Rat returns the exact value, as a copy.
func (d Decimal) Rat() *big.Rat {
	if d.value == nil {
		return new(big.Rat)
	}
	return new(big.Rat).Set(d.value)
}

// Float64 returns the value as the nearest float64, losing both exactness and
// the precision the source declared. Prefer String for presentation and Rat for
// arithmetic.
func (d Decimal) Float64() float64 {
	f, _ := d.Rat().Float64()
	return f
}

// SignificantFigures returns the precision the source declared, or 0 if it
// declared none.
//
// For a sum or difference with a declared precision it is the number of digits
// from the leading one of the exact value down to the last decimal place of the
// result or, when the result is exactly zero, its decimal places; in both cases
// at least 1 and at most 2^30. The exact value is counted, not the rounded
// text: 4.5 + 5.45 is written "10.0" and has two figures, so multiplying it by 1
// or converting it from m to m gives "10".
func (d Decimal) SignificantFigures() int { return d.sigFigs }

// String renders the value at its declared precision, which is what FHIR asks
// implementations to preserve for presentation.
//
// A sum or difference with a declared precision is rounded once, from its exact
// value, to the decimal places of its coarsest operand, with halves going away
// from zero. A result smaller than half of that resolution is written as zero,
// without a sign; Rat keeps the value. When the resolution is coarser than the
// units the text is in scientific notation, such as "1e2" or "0e2". A text such
// as "0e2" or "10" declares no precision when it is read again.
//
// The rest of this comment is about every other value.
//
// When the precision is coarser than the integer part, plain decimal notation
// cannot express it — "150" says nothing about whether its trailing zero is
// significant — so the value is rendered in scientific notation, which can:
// 150 to two significant figures is "1.5e2". Re-parsing that recovers both the
// figures and, when nothing was rounded away, the value.
//
// A value with unlimited precision is rendered exactly when it can be — as an
// integer or a terminating decimal, however many places it takes. A repeating
// fraction has no finite form, so it is rounded to 20 decimal places, plus one
// for each zero between the point and the first digit when its magnitude is
// below 0.1; trailing zeros and a bare point are then dropped.
func (d Decimal) String() string {
	if d.value == nil {
		return "0"
	}
	if d.resolved {
		return d.fixed(d.places)
	}
	if d.sigFigs <= 0 {
		if d.value.IsInt() {
			return d.value.Num().String()
		}
		places, terminates := d.value.FloatPrec()
		if terminates {
			return d.value.FloatString(places)
		}
		places = 20
		// Bajo 0.1 los ceros iniciales no gastan cifras: sin sumarlos, un valor
		// chico se escribiría como cero.
		if exp := decimalExponent(d.value); exp < 0 {
			places -= exp
		}
		return strings.TrimRight(strings.TrimRight(d.value.FloatString(places), "0"), ".")
	}
	return d.round(d.sigFigs)
}

// fixed escribe el valor redondeado a places lugares decimales; con places
// negativo, en notación científica, la única que dice que las cifras bajo esa
// posición no se conocen.
func (d Decimal) fixed(places int) string {
	if places >= 0 {
		out := d.value.FloatString(places)
		// Un resultado que redondea a cero no tiene signo.
		if _, ok := textExponent(out); !ok {
			out = strings.TrimPrefix(out, "-")
		}
		return out
	}
	if d.value.Num().BitLen()-d.value.Denom().BitLen() <= -places-2 {
		// |valor| < 2^(-places-1), menos de media resolución: es cero. Sin la
		// potencia de diez, que crece con la resolución y no con el valor.
		return "0e" + strconv.Itoa(-places)
	}
	q := d.scaled(-places)
	digits := q.String()
	out := digits[:1]
	if len(digits) > 1 {
		out += "." + digits[1:]
	}
	if d.value.Sign() < 0 && q.Sign() != 0 {
		out = "-" + out
	}
	return out + "e" + strconv.Itoa(len(digits)-1-places)
}

// scaled devuelve |valor| / 10^k como entero, con k >= 0, redondeado como
// big.Rat.FloatString: hacia arriba cuando el doble del resto alcanza al
// divisor. Una división entera reemplaza un cociente racional que reduciría por
// el máximo común divisor.
func (d Decimal) scaled(k int) *big.Int {
	num := new(big.Int).Abs(d.value.Num())
	den := new(big.Int).Mul(d.value.Denom(), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil))
	q, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	if rem.Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}

// round renders the value to n significant figures.
func (d Decimal) round(n int) string {
	if d.value.Sign() == 0 {
		// For zero there is no leading significant digit to place, so the declared
		// figures are decimal places: "0.0" states one, "0.00" states two.
		return "0." + strings.Repeat("0", n)
	}

	// The decimal exponent of the leading digit, so that the number of places
	// after the point follows from the requested significant figures.
	exp := decimalExponent(d.value)
	places := n - exp
	if places < 0 {
		// Fewer figures than the integer part has digits: plain notation would
		// silently claim precision the value does not have.
		return d.scientific(n, exp)
	}
	out := d.value.FloatString(places)

	// FloatString redondea a los lugares pedidos, y eso puede llevar a un dígito
	// inicial nuevo (9.99 con tres cifras es 10.0, no 10.00). El exponente del
	// texto redondeado se lee del propio texto: volver a analizarlo costaría
	// una división por dígito.
	if re, ok := textExponent(out); ok && re != exp {
		places = n - re
		if places < 0 {
			places = 0
		}
		out = d.value.FloatString(places)
	}
	return out
}

// scientific renders the value as a mantissa in [1,10) with n significant
// figures, followed by the power of ten. It is used when plain decimal notation
// cannot carry the precision.
//
// It is reached only when n is smaller than the number of integer digits, so the
// exponent is at least 2 and the shift is always a division.
func (d Decimal) scientific(n, exp int) string {
	out, carried := d.mantissa(n, exp)
	if carried {
		// Rounding took the mantissa to 10, which belongs in the exponent:
		// 996 to two figures is 1.0e3, not 10e2.
		exp++
		out, _ = d.mantissa(n, exp)
	}
	return out + "e" + strconv.Itoa(exp-1)
}

// mantissa divides the value down to [1,10) and renders it to n significant
// figures, reporting whether rounding carried it up to 10.
//
// The mantissa is the integer |value| / 10^(exp-n), with exp > n, rounded by
// scaled on the magnitude, and the sign applied afterwards.
func (d Decimal) mantissa(n, exp int) (string, bool) {
	q := d.scaled(exp - n)
	out := q.String()
	carried := len(out) > n
	if n > 1 {
		out = out[:1] + "." + out[1:]
	}
	if d.value.Sign() < 0 {
		out = "-" + out
	}
	return out, carried
}

// textExponent reads the position of the leading significant digit from the
// decimal text of FloatString, with the same meaning as decimalExponent. It
// reports false when the text has no non-zero digit.
func textExponent(s string) (int, bool) {
	s = strings.TrimPrefix(s, "-")
	point := strings.IndexByte(s, '.')
	if point < 0 {
		point = len(s)
	}
	first := strings.IndexFunc(s, func(c rune) bool { return c >= '1' && c <= '9' })
	switch {
	case first < 0:
		return 0, false
	case first < point:
		return point - first, true
	}
	// Ceros después del punto: 0.05 está en [0.01, 0.1), posición -1.
	return point - first + 1, true
}

// exponentCorrection is a test hook: decimalExponent calls it when the
// estimate needs a correction, with up true for a correction toward a larger
// exponent. It is nil in production.
var exponentCorrection func(up bool)

// decimalExponent returns the position of the leading significant digit: 1 for
// values in [1,10), 2 for [10,100), 0 for [0.1,1), and so on.
//
// The estimate comes from the bit lengths of numerator and denominator, and
// exact integer comparisons correct it, so the cost is a few multiplications and
// not one division per digit. The estimate is off by one at most; the
// corrections are loops so that the result does not rest on that bound, which
// float64 already meets for every bit length a value can have.
func decimalExponent(r *big.Rat) int {
	if r.Sign() == 0 {
		return 1
	}
	num, den := r.Num(), r.Denom()
	exp := int(math.Floor(float64(num.BitLen()-den.BitLen())*math.Log10(2))) + 1
	for !atLeastPow10(num, den, exp-1) {
		if exponentCorrection != nil {
			exponentCorrection(false)
		}
		exp--
	}
	for atLeastPow10(num, den, exp) {
		if exponentCorrection != nil {
			exponentCorrection(true)
		}
		exp++
	}
	return exp
}

// atLeastPow10 reports whether |num| >= 10^k * den, with den positive.
func atLeastPow10(num, den *big.Int, k int) bool {
	if k >= 0 {
		return num.CmpAbs(new(big.Int).Mul(den, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil))) >= 0
	}
	return new(big.Int).Mul(new(big.Int).Abs(num), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-k)), nil)).Cmp(den) >= 0
}

// Arithmetic on Decimal keeps the value exact and propagates the declared
// precision, which are two different things and follow two different rules.
//
// The value is always carried exactly, as a rational: 1.0 divided by 3.0 holds
// 1/3, not 0.333. Only the rendering is rounded, and only to the precision the
// result is entitled to.
//
// The precision rules are the ordinary ones from measurement, and they differ
// between the two families of operation:
//
//   - Multiplication and division carry significant figures: a product is no
//     better known than its worst-known factor, so the result takes the smaller
//     count.
//   - Addition and subtraction carry decimal places: a sum is only as resolved
//     as its coarsest addend. 1.23 + 4.5 is 5.7, not 5.73, because the second
//     addend says nothing about hundredths. The places are kept with the
//     result, so a further sum starts from them and rounds the exact value
//     once. Mul, Div and ConvertDecimal read figures, not places.
//
// Conflating the two is a common mistake — the Java reference implementation
// applies the significant-figure rule to addition, and carries a TODO saying it
// should be using absolute precision instead.
//
// An operand with unlimited precision, written without a decimal point, does not
// limit the result: an exact count or conversion factor neither adds nor removes
// precision.

// Mul multiplies two decimals, taking the smaller significant-figure count.
func (d Decimal) Mul(o Decimal) Decimal {
	return Decimal{
		value:   new(big.Rat).Mul(d.Rat(), o.Rat()),
		sigFigs: combineFigures(d.sigFigs, o.sigFigs),
	}
}

// Div divides two decimals, taking the smaller significant-figure count. It
// fails when the divisor is zero.
func (d Decimal) Div(o Decimal) (Decimal, error) {
	if o.Rat().Sign() == 0 {
		return Decimal{}, fmt.Errorf("division by zero")
	}
	return Decimal{
		value:   new(big.Rat).Quo(d.Rat(), o.Rat()),
		sigFigs: combineFigures(d.sigFigs, o.sigFigs),
	}, nil
}

// Add adds two decimals, keeping the decimal places of the coarser operand. An
// operand with unlimited precision does not limit them.
func (d Decimal) Add(o Decimal) Decimal {
	return d.additive(o, new(big.Rat).Add(d.Rat(), o.Rat()))
}

// Sub subtracts o from d, keeping the decimal places of the coarser operand. An
// operand with unlimited precision does not limit them.
func (d Decimal) Sub(o Decimal) Decimal {
	return d.additive(o, new(big.Rat).Sub(d.Rat(), o.Rat()))
}

// additive assigns the precision of a sum or difference. The resolution of the
// result is that of its coarsest operand, measured in decimal places. The places
// are recorded, and also expressed as a significant-figure count for the
// result's own magnitude.
func (d Decimal) additive(o Decimal, sum *big.Rat) Decimal {
	var places int
	switch {
	case d.sigFigs <= 0 && o.sigFigs <= 0:
		return Decimal{value: sum}
	case d.sigFigs <= 0:
		places = o.decimalPlaces()
	case o.sigFigs <= 0:
		places = d.decimalPlaces()
	default:
		places = min(d.decimalPlaces(), o.decimalPlaces())
	}
	return Decimal{value: sum, sigFigs: figuresForPlaces(sum, places), places: places, resolved: true}
}

// decimalPlaces returns how many digits after the point the declared precision
// amounts to. A sum records it; otherwise it is the significant-figure count
// less the position of the leading digit.
func (d Decimal) decimalPlaces() int {
	if d.value == nil {
		return 0
	}
	if d.resolved {
		return d.places
	}
	// Un cero no tiene dígito inicial: sus cifras son sus decimales.
	if d.value.Sign() == 0 {
		return d.sigFigs
	}
	return d.sigFigs - decimalExponent(d.value)
}

// figuresForPlaces converts a resolution in decimal places back into a
// significant-figure count for the given value.
func figuresForPlaces(v *big.Rat, places int) int {
	// En int64: con un int de 32 bits la suma se puede desbordar.
	figs := int64(places)
	if v.Sign() != 0 {
		figs += int64(decimalExponent(v))
	}
	// The result can be coarser than its own leading digit — 0.4 - 0.35 to one
	// decimal place. One figure is the least that can be reported.
	return int(min(max(figs, 1), maxFigures))
}

// combineFigures takes the smaller of two significant-figure counts, treating
// unlimited precision as no constraint.
func combineFigures(a, b int) int {
	switch {
	case a <= 0:
		return b
	case b <= 0:
		return a
	case a < b:
		return a
	default:
		return b
	}
}
