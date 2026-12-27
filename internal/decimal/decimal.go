// Package decimal holds the exact rational arithmetic the definitions are read
// into and the canonicalizer runs on.
//
// UCUM conversion factors are ratios of decimal literals, so they are rational
// and can be carried exactly. Rounding happens once, when a result is handed back
// as a float64, rather than at every step of an expansion.
package decimal

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

// Decimal is an exact rational number. The zero value is not usable; build one
// with FromInt or FromString.
type Decimal struct{ val *big.Rat }

// FromInt returns n as an exact value.
func FromInt(n int64) Decimal {
	return Decimal{new(big.Rat).SetInt64(n)}
}

// maxLiteralExponent acota la magnitud del exponente decimal de un literal. No
// es el tope de valores del motor: solo impide que un literal de pocos bytes
// (1e1000000000) arme un número arbitrario al cargar un XML propio.
const maxLiteralExponent = 9999

// FromString parses a decimal literal: an optional minus sign, digits with an
// optional fraction (or a fraction alone), and an optional exponent, as in
// "-5", ".5" or "9.9e-9". Nothing else is accepted, not even surrounding
// spaces, and an exponent beyond ±9999 is refused. An empty string is 1, which
// is what an omitted value means in the definitions.
func FromString(s string) (Decimal, error) {
	if s == "" {
		return FromInt(1), nil
	}
	mantissa, exp, ok := splitLiteral(s)
	if !ok {
		return Decimal{}, fmt.Errorf("invalid decimal %q", s)
	}
	if len(exp) > 4 { // sin ceros a la izquierda, más de cuatro cifras pasa de 9999.
		return Decimal{}, fmt.Errorf("exponent of %q is beyond ±%d", s, maxLiteralExponent)
	}
	r, ok := new(big.Rat).SetString(mantissa)
	if !ok {
		return Decimal{}, fmt.Errorf("invalid decimal %q", s)
	}
	n := 0
	for i := 0; i < len(exp); i++ {
		n = n*10 + int(exp[i]-'0')
	}
	if n > 0 {
		factor := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
		if negativeExponent(s) {
			r.Quo(r, factor)
		} else {
			r.Mul(r, factor)
		}
	}
	return Decimal{r}, nil
}

// negativeExponent dice si el literal ya validado lleva un exponente negativo.
func negativeExponent(s string) bool {
	i := strings.IndexAny(s, "eE")
	return i >= 0 && s[i+1] == '-'
}

// Con splitLiteral se valida s contra la gramática del plan 023: signo opcional,
// dígitos ASCII con fracción opcional (o fracción sola) y exponente opcional.
// Devuelve la mantisa y los dígitos del exponente sin ceros a la izquierda ("" si
// vale 0 o falta).
func splitLiteral(s string) (mantissa, exp string, ok bool) {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	intDigits := digitRun(s[i:])
	i += intDigits
	if i < len(s) && s[i] == '.' {
		i++
		frac := digitRun(s[i:])
		if frac == 0 {
			return "", "", false
		}
		i += frac
	} else if intDigits == 0 {
		return "", "", false
	}
	mantissa = s[:i]
	if i == len(s) {
		return mantissa, "", true
	}
	if s[i] != 'e' && s[i] != 'E' {
		return "", "", false
	}
	i++
	if i < len(s) && s[i] == '-' {
		i++
	}
	n := digitRun(s[i:])
	if n == 0 || i+n != len(s) {
		return "", "", false
	}
	return mantissa, strings.TrimLeft(s[i:], "0"), true
}

// digitRun cuenta los dígitos ASCII con que empieza s.
func digitRun(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}

// Add returns d + o.
func (d Decimal) Add(o Decimal) Decimal { return Decimal{new(big.Rat).Add(d.val, o.val)} }

// Sub returns d - o.
func (d Decimal) Sub(o Decimal) Decimal { return Decimal{new(big.Rat).Sub(d.val, o.val)} }

// Mul returns d * o. The result is in lowest terms and shares no storage with
// d or o.
func (d Decimal) Mul(o Decimal) Decimal { return Decimal{mulInto(new(big.Rat), d.val, o.val)} }

// Div returns d / o. The caller must have checked that o is not zero. The
// result is in lowest terms and shares no storage with d or o.
func (d Decimal) Div(o Decimal) Decimal { return Decimal{divInto(new(big.Rat), d.val, o.val)} }

// mulInto deja x*y en z, un Rat nuevo que no es x ni y. El Rat nuevo lo asigna
// Mul, no esta función, para que el compilador siga pudiendo dejarlo en la pila
// cuando el resultado no sale de quien llama, como con big.Rat.Mul inlineado.
func mulInto(z, x, y *big.Rat) *big.Rat {
	if belowCross(x) && belowCross(y) {
		return z.Mul(x, y)
	}
	return mulLargeInto(z, x, y)
}

// divInto deja x/y en z, como mulInto.
func divInto(z, x, y *big.Rat) *big.Rat {
	if belowCross(x) && belowCross(y) {
		return z.Quo(x, y)
	}
	return divLargeInto(z, x, y)
}

// belowCross dice si ningún entero de x llega a crossWords palabras. Con
// operandos así Mul y Div son big.Rat.Mul y Quo, sin ninguna comprobación más:
// cada una se nota en las operaciones chicas, que son casi todas.
func belowCross(x *big.Rat) bool {
	return len(x.Num().Bits()) < crossWords && len(x.Denom().Bits()) < crossWords
}

// mulLargeInto es x*y cuando algún operando llega a crossWords palabras. Con el
// mismo puntero, big.Rat eleva al cuadrado sin reducir, porque ya son coprimos;
// con valores iguales en punteros distintos se hace lo mismo a mano, y un factor
// cero da cero. Lo demás va a la cancelación cruzada si useCross lo dice.
func mulLargeInto(z, x, y *big.Rat) *big.Rat {
	switch {
	case x == y:
		return z.Mul(x, y)
	case x.Sign() == 0 || y.Sign() == 0:
		return z.SetInt64(0)
	case sameValue(x, y):
		return squareInto(z, x)
	case useCross(x, y):
		return cross(z, x.Num(), denom(x), y.Num(), denom(y))
	}
	return z.Mul(x, y)
}

// divLargeInto es x/y cuando algún operando llega a crossWords palabras. Dividir
// por cero entra en pánico, como big.Rat.Quo; x/x es 1.
func divLargeInto(z, x, y *big.Rat) *big.Rat {
	switch {
	case y.Sign() == 0:
		return z.Quo(x, y)
	case x == y || sameValue(x, y):
		return z.SetInt64(1)
	case x.Sign() == 0:
		return z.SetInt64(0)
	case useCross(x, y):
		return cross(z, x.Num(), denom(x), denom(y), y.Num())
	}
	return z.Quo(x, y)
}

// mulLarge, divLarge, crossMul, crossDiv y square son las mismas operaciones con
// un Rat nuevo: los tests y los benchmarks las llaman una por una.
func mulLarge(x, y *big.Rat) *big.Rat { return mulLargeInto(new(big.Rat), x, y) }
func divLarge(x, y *big.Rat) *big.Rat { return divLargeInto(new(big.Rat), x, y) }
func square(x *big.Rat) *big.Rat      { return squareInto(new(big.Rat), x) }

// crossMul es x*y por cancelación cruzada.
func crossMul(x, y *big.Rat) *big.Rat {
	return cross(new(big.Rat), x.Num(), denom(x), y.Num(), denom(y))
}

// crossDiv es x/y por cancelación cruzada: x·(1/y), con el signo de y pasado al
// numerador. El divisor no es cero.
func crossDiv(x, y *big.Rat) *big.Rat {
	return cross(new(big.Rat), x.Num(), denom(x), denom(y), y.Num())
}

// sameValue dice si x e y tienen el mismo numerador y el mismo den. Como
// un Decimal está en términos mínimos, es lo mismo que decir que valen igual; la
// comparación es lineal y casi siempre termina en la primera palabra.
func sameValue(x, y *big.Rat) bool {
	if x.Num().Cmp(y.Num()) != 0 {
		return false
	}
	if x.IsInt() || y.IsInt() {
		return x.IsInt() && y.IsInt()
	}
	return x.Denom().Cmp(y.Denom()) == 0
}

// squareInto deja x*x en z sin máximo común divisor: si mcd(a, b) = 1, también
// mcd(a², b²) = 1. Se parte de un Rat con den (el uno de un entero), que Denom()
// entrega por referencia.
func squareInto(z, x *big.Rat) *big.Rat {
	z.SetInt64(1)
	z.Num().Mul(x.Num(), x.Num())
	if !x.IsInt() {
		z.Denom().Mul(x.Denom(), x.Denom())
	}
	return z
}

// crossWords es el tamaño, en palabras de big.Word, desde el que Mul y Div
// pueden usar la cancelación cruzada. Es el menor tamaño medido desde el que
// gana, con una razón de 1.2 o más en cada corrida, en las formas en que gana
// (BenchmarkMulSize; docs/plans/evidence/019-2026-11-17-crosswords.txt).
const crossWords = 64

// useCross dice si x*y o x/y se hace con la cancelación cruzada. El tamaño de un
// operando es el mayor número de palabras de su numerador y su den; el
// de la operación, el mayor de los dos. La cancelación cruzada se usa si el
// tamaño llega a crossWords y alguno de los dos es una fracción: con dos
// enteros big.Rat no tiene nada que reducir y la vía cruzada no gana. Un
// entero por una fracción hace en cruz un solo MCD entre el entero y el den,
// más chico que el del cálculo completo de big.Rat (024 §0a.2).
func useCross(x, y *big.Rat) bool {
	if max(words(x), words(y)) < crossWords {
		return false
	}
	return !x.IsInt() || !y.IsInt()
}

// words es el tamaño de x en palabras: el mayor de su numerador y su
// den. Un entero no mira el den, que sería una asignación.
func words(x *big.Rat) int {
	n := len(x.Num().Bits())
	if x.IsInt() {
		return n
	}
	return max(n, len(x.Denom().Bits()))
}

// denom es el den de x sin asignar memoria si x es un entero.
func denom(x *big.Rat) *big.Int {
	if x.IsInt() {
		return intOne
	}
	return x.Denom()
}

var intOne = big.NewInt(1)

// cross deja en z (n1/d1)·(n2/d2) por cancelación cruzada, que es de Knuth (TAOCP
// vol. 2, §4.5.1): con g₁ = mcd(n1, d2) y g₂ = mcd(n2, d1), el resultado es
// ((n1/g₁)(n2/g₂)) / ((d1/g₂)(d2/g₁)). Como n1/d1 y n2/d2 están en términos
// mínimos, el resultado también lo está; cada máximo común divisor es de enteros
// de la mitad del tamaño de los que reduciría big.Rat.Mul sobre el resultado sin
// reducir. Solo d2 y n2 pueden ser negativos si vienen de un cociente, y d1 es
// positivo.
func cross(z *big.Rat, n1, d1, n2, d2 *big.Int) *big.Rat {
	g1 := new(big.Int).GCD(nil, nil, n1, d2)
	g2 := new(big.Int).GCD(nil, nil, n2, d1)
	z.SetInt64(1) // inicializa el den, que Denom() entrega por referencia.
	z.Num().Mul(quo(n1, g1), quo(n2, g2))
	z.Denom().Mul(quo(d1, g2), quo(d2, g1))
	if z.Denom().Sign() < 0 {
		z.Denom().Neg(z.Denom())
		z.Num().Neg(z.Num())
	}
	return z
}

// quo es n/g, exacto, sin copiar cuando g es 1.
func quo(n, g *big.Int) *big.Int {
	if g.Cmp(intOne) == 0 {
		return n
	}
	return new(big.Int).Quo(n, g)
}

// Pow raises d to an integer power. A Decimal is in lowest terms, and if
// gcd(a, b) = 1 then gcd(aⁿ, bⁿ) = 1 as well, so the result is built by raising
// the numerator and the denominator, with no greatest common divisor at all.
// (A repeated big.Rat product would reduce every intermediate result, which is
// quadratic in the size of the number.)
//
// The cost of the result still grows with n however few multiplications make
// it: the exponent is bounded at parse time — see MaxExponent — for that
// reason.
//
// A zero base with a negative exponent is not allowed: it divides by zero and
// panics, as big.Rat does, so callers must check it first.
func (d Decimal) Pow(n int) Decimal {
	if n == 0 {
		return FromInt(1)
	}
	neg := n < 0
	e := new(big.Int).SetInt64(int64(n))
	if neg {
		e.Neg(e)
	}
	r := new(big.Rat).SetInt64(1)
	num, den := r.Num(), r.Denom()
	if neg {
		// El inverso: numerador y den se intercambian, y el signo queda en
		// el numerador.
		if d.val.Sign() == 0 {
			panic("division by zero")
		}
		den.Exp(d.val.Num(), e, nil)
		if !d.val.IsInt() {
			num.Exp(d.val.Denom(), e, nil)
		}
		if den.Sign() < 0 {
			den.Neg(den)
			num.Neg(num)
		}
		return Decimal{r}
	}
	num.Exp(d.val.Num(), e, nil)
	if !d.val.IsInt() {
		den.Exp(d.val.Denom(), e, nil)
	}
	return Decimal{r}
}

// Float64 returns the nearest float64, rounding once.
func (d Decimal) Float64() float64 {
	// Un entero de hasta 2^53 es un float64 exacto, y big.Rat.Float64 asigna
	// memoria aun así: el factor de la mayoría de las escalas especiales es 1,
	// y se lee en cada conversión.
	if d.val.IsInt() && d.val.Num().IsInt64() {
		if n := d.val.Num().Int64(); n >= -1<<53 && n <= 1<<53 {
			return float64(n)
		}
	}
	f, _ := d.val.Float64()
	return f
}

// Rat returns a copy of the exact rational value. Callers get a copy so they
// cannot mutate the definition it came from.
func (d Decimal) Rat() *big.Rat {
	return new(big.Rat).Set(d.val)
}

// RatBits es el tamaño de x en bits: los de su numerador más los de su den,
// con 1 para el den de un entero. No asigna memoria, y no mira el signo.
func RatBits(x *big.Rat) int64 {
	if x.IsInt() {
		return int64(x.Num().BitLen()) + 1
	}
	return int64(x.Num().BitLen()) + int64(x.Denom().BitLen())
}

// Bits es el tamaño de d en bits, el de RatBits.
func (d Decimal) Bits() int64 { return RatBits(d.val) }

// RatFromFloat converts v to an exact rational. It returns nil for NaN and the
// infinities, which have no rational representation.
func RatFromFloat(v float64) *big.Rat {
	return new(big.Rat).SetFloat64(v)
}

// MulExact multiplies value by an exact rational factor and rounds once, so a
// representable result comes out exact. Non-finite values keep the float64
// path and propagate as before.
func MulExact(value float64, factor *big.Rat) float64 {
	rv := RatFromFloat(value)
	if rv == nil {
		f, _ := factor.Float64()
		return value * f
	}
	out, _ := new(big.Rat).Mul(rv, factor).Float64()
	return out
}

// Log10Rat returns log10 |r| without rounding r to float64, so the factor of
// Ym13 (10^312) has a log10 although no float64 holds it: it is log10 of the
// binary mantissa plus the exponent times log10(2). It returns -Inf for 0.
//
// The powers of ten in the numerator and the denominator are counted apart, so
// a power of ten gives its exponent exactly on every platform: math.Log is not
// correctly rounded, and on amd64 log10 of the mantissa of 10^-920 plus its
// exponent comes out as -920.0000000000001.
//
// Its cost is subquadratic in the number of digits of r: a few big.Int
// divisions, with no greatest common divisor.
func Log10Rat(r *big.Rat) float64 {
	if r.Sign() == 0 {
		return math.Inf(-1)
	}
	num, nk := stripTens(new(big.Int).Abs(r.Num()))
	den, dk := stripTens(new(big.Int).Set(r.Denom()))
	tens := float64(nk - dk)
	if num.Cmp(den) == 0 {
		return tens
	}
	mant := new(big.Float)
	exp := quotient64(num, den).MantExp(mant)
	m, _ := mant.Float64()
	return tens + (math.Log10(m) + float64(exp)*math.Log10(2))
}

// quotient64 es num/den redondeado una vez a 64 bits, al más cercano y en un
// empate al par: el mismo cociente que hace Float.SetRat. Como num y den ya son
// coprimos, pasar por SetFrac(num, den) repetiría el máximo común divisor.
func quotient64(num, den *big.Int) *big.Float {
	f := new(big.Float).SetPrec(64).Quo(new(big.Float).SetInt(num), new(big.Float).SetInt(den))
	return f
}

// stripTensDivision es un gancho de test: stripTens lo llama una vez por cada
// división que hace.
var stripTensDivision func()

// stripTens quita de n los ceros finales y dice cuántos eran. Los cuenta con
// las potencias 10^(2^j): sube dividiendo por 10, 10^2, 10^4 y siguientes
// mientras la división sea exacta y después baja de la mayor a la menor
// dividiendo por cada una que entra. Si quedan v diez tras fallar en 10^(2^j), v < 2^j y la
// bajada los quita en binario: son O(log t) cocientes, no uno por cada diez.
// Un n impar o cero sale sin dividir. Modifica n.
func stripTens(n *big.Int) (rest *big.Int, tens int) {
	if n.Sign() == 0 || n.Bit(0) == 1 {
		return n, 0
	}
	// divide hace n/p; si es exacta, deja el cociente en n y devuelve true.
	q, m := new(big.Int), new(big.Int)
	divide := func(p *big.Int) bool {
		q.QuoRem(n, p, m)
		if stripTensDivision != nil {
			stripTensDivision()
		}
		if m.Sign() != 0 {
			return false
		}
		n, q = q, n
		return true
	}
	pows := []*big.Int{big.NewInt(10)}
	for {
		p := pows[len(pows)-1]
		if !divide(p) {
			break
		}
		tens += 1 << (len(pows) - 1)
		// Una potencia más larga que n no lo divide: no se eleva al cuadrado.
		if p.BitLen() > n.BitLen() {
			break
		}
		pows = append(pows, new(big.Int).Mul(p, p))
	}
	// Quedan menos de 2^(len-1) diez: la bajada los quita en binario.
	for i := len(pows) - 2; i >= 0; i-- {
		if divide(pows[i]) {
			tens += 1 << i
		}
	}
	return n, tens
}

// Log10Abs returns log10 |v|, also for a subnormal v.
//
// On amd64, math.Log reads the exponent of a subnormal as if it were normal
// (golang/go#56600): math.Log10(5e-324) is -307.95 there, not -323.31. A
// subnormal is therefore scaled by 2^54, which is exact and makes it normal,
// before taking the logarithm.
func Log10Abs(v float64) float64 {
	a := math.Abs(v)
	if a != 0 && a < smallestNormal {
		return math.Log10(a*0x1p54) - 54*math.Log10(2)
	}
	return math.Log10(a)
}

// smallestNormal es 2^-1022, el menor float64 con todas sus cifras.
const smallestNormal = 0x1p-1022

// Equal reports whether two values are exactly equal.
func (d Decimal) Equal(o Decimal) bool { return d.val.Cmp(o.val) == 0 }

// IsZero reports whether the value is zero.
func (d Decimal) IsZero() bool { return d.val.Sign() == 0 }

// Sign returns -1, 0 or +1 as d is negative, zero or positive.
func (d Decimal) Sign() int { return d.val.Sign() }

func (d Decimal) String() string {
	if d.val.IsInt() {
		return d.val.Num().String()
	}
	return d.val.FloatString(10)
}

// MulRat deja en z la multiplicación x*y, con la cancelación cruzada cuando conviene
// (useCross). A diferencia de mulInto, acepta que z sea x o y: en ese caso
// calcula en un big.Rat nuevo y lo copia.
func MulRat(z, x, y *big.Rat) *big.Rat {
	if z == x || z == y {
		return z.Set(mulInto(new(big.Rat), x, y))
	}
	return mulInto(z, x, y)
}

// QuoRat deja en z el cociente x/y, con la cancelación cruzada cuando conviene.
// Como MulRat, acepta que z sea x o y. Divide por cero como big.Rat.Quo
// (pánico); los llamadores ya descartaron el cero.
func QuoRat(z, x, y *big.Rat) *big.Rat {
	if z == x || z == y {
		return z.Set(divInto(new(big.Rat), x, y))
	}
	return divInto(z, x, y)
}
