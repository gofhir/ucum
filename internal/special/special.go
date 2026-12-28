// Package special holds the conversions for UCUM's special units, the ones on
// non-ratio scales: the temperature scales, the logarithmic ones, the
// trigonometric ones and the square root.
//
// A handler carries only the shape of its conversion. Every figure the
// definitions state — the reference unit, its multiplier, the scale factor of a
// prefix — is read from the XML and applied by the caller, so no handler repeats
// a number ucum-essence.xml already gives.
package special

import (
	"fmt"
	"math"
	"math/big"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/model"
)

// Handler is the conversion a special unit performs between its own scale
// and the reference quantity its definition names.
//
// A handler carries only the shape of that conversion. Every figure the
// definitions state — the reference unit and its multiplier — is read from the
// XML and applied by the canonicalizer, so no handler repeats a number that
// ucum-essence.xml already gives. The exception is a handler with a fixed unit
// (see Use.NativeUnit): it scales by that unit, and the reference its definition
// states is not used.
type Handler interface {
	code() string
	toCanonical(value float64) float64
	fromCanonical(value float64) float64

	// inDomain dice si f está definida en un valor de la escala de
	// referencia. Solo importa el signo, así que se le puede pasar el signo.
	inDomain(value float64) bool
}

// RatHandler is implemented by the handlers whose mapping is a rational
// function, so it can be carried through big.Rat with no rounding at all. The
// logarithmic, trigonometric and square-root handlers deliberately do not
// implement it: their results are irrational in general.
type RatHandler interface {
	toCanonicalRat(value *big.Rat) *big.Rat
	fromCanonicalRat(value *big.Rat) *big.Rat
}

// LinearHandler is implemented by the handlers whose scale is linear, so that a
// difference measured on that scale converts by the reference multiplier alone.
//
// A special unit inside an algebraic term denotes a difference rather than a
// point on its scale — a gradient of 1 [degF]/min is a rate of change, not a
// temperature — so its offset cancels while its scale remains. The logarithmic
// and trigonometric handlers do not implement it: 10^-pH does not decompose into
// a factor times a value, so a difference on that scale has no meaning.
type LinearHandler interface {
	isLinear()
}

// NativeUnitHandler is implemented by handlers whose output is in a fixed unit
// regardless of what the definition names as its reference.
//
// The math.Atan call yields radians whether the unit is declared against rad
// ([p'diop]) or deg (%[slope]), so the canonicalizer scales by radians rather
// than by the declared reference. This is a property of the function, not of the
// definitions, which is why it belongs here.
type NativeUnitHandler interface {
	nativeUnit() string
}

// Log10Handler is implemented by the handlers whose inverse is a power: the
// logarithmic ones, whose inverse is b^x, and the square root, whose inverse is
// the square (§44-48). Through it a value on the reference scale is carried as
// its log10 instead of being materialized.
//
// That is what keeps a conversion through a logarithmic scale right where
// float64 falls short: 1000 B is 10^1000 on the reference scale, which no
// float64 holds, while the same quantity in dB is 10000.
type Log10Handler interface {
	// toCanonicalLog10 da log10 |f⁻¹(v)|.
	toCanonicalLog10(v float64) float64

	// fromCanonicalLog10 da f(x) para x = 10^l.
	fromCanonicalLog10(l float64) float64

	// logarithmic dice si f es un logaritmo: entonces f(10^l) es lineal en l
	// y nunca necesita formar 10^l.
	logarithmic() bool
}

// Use is a special unit as it appears in a code: its handler together
// with the scale factor of any prefix in front of it.
//
// UCUM §22.3 permits that prefix — "due to the requirement of the SI that does
// allow prefixes on the degree Celsius, special units may be scaled trough a
// prefix or an arbitrary numeric factor" — and §22.4 says where it applies. A
// scaled special unit is the quadruple s = (u, f_s, f_s-1, α), and:
//
//	x' = f_s(x) / α    from the proper unit to the special unit
//	x  = f_s-1(α x')   the reverse
//
// So α scales the *argument* of the conversion function, never its result. The
// difference is not cosmetic: scaling the result would move the origin of the
// scale along with the prefix, making 0 mCel a different temperature from 0 Cel,
// and would make 1 dB a factor of 1 — no gain at all — instead of 10^0.1.
type Use struct {
	// Handler is the conversion the unit performs.
	Handler Handler

	// Alpha is the scale factor of any prefix in front of it, or 1.
	Alpha decimal.Decimal
}

// Code returns the special unit's code, without the prefix.
func (s Use) Code() string { return s.Handler.code() }

// ToCanonical maps a value on the scaled special scale onto the proper unit:
// f_s-1(α x').
func (s Use) ToCanonical(v float64) float64 {
	alpha := s.Alpha.Float64()
	if h, ok := s.Handler.(logHandler); ok {
		if n, ok := h.integerExponent(v, s.Alpha, alpha, maxPowLog10); ok {
			// Un big.Rat local, que no escapa al heap.
			var r big.Rat
			out, _ := h.powerInto(&r, n).Float64()
			return out
		}
	}
	return s.Handler.toCanonical(v * alpha)
}

// ToCanonicalExact returns f_s-1(α x') as an exact rational when it has one:
// on a scale with a rational form (RatHandler: the temperature scales), from the
// exact binary of v; on a logarithmic scale of integer base, with an integer
// exponent. Callers use it where the float64 value would be rebuilt from its
// logarithm, would enter a product as a rounded power, or would round a sum
// that cancels (-273.15 Cel is not 0 K in float64: it is 2.3e-14 K).
func (s Use) ToCanonicalExact(v float64) (*big.Rat, bool) {
	if rh, ok := s.Handler.(RatHandler); ok {
		r := decimal.RatFromFloat(v)
		if r == nil {
			return nil, false
		}
		// Sin pasar por ToCanonicalRat, que copia v antes de multiplicar.
		return rh.toCanonicalRat(decimal.MulRat(r, r, s.Alpha.Rat())), true
	}
	h, ok := s.Handler.(logHandler)
	if !ok {
		return nil, false
	}
	n, ok := h.integerExponent(v, s.Alpha, s.Alpha.Float64(), maxExactLog10)
	if !ok {
		return nil, false
	}
	return h.powerInto(new(big.Rat), n), true
}

// ToCanonicalNear returns f_s-1(α x') as a rational for a value whose float64
// image is not normal: the exact value from ToCanonicalExact when there is
// one; on a logarithmic scale of integer base with a non-integer exponent e,
// base^n · math.Pow(base, f) with e = n + f and |f| ≤ ½, a few ulps from the
// true power; on a square-root scale, (α x')² exactly.
func (s Use) ToCanonicalNear(v float64) (*big.Rat, bool) {
	switch h := s.Handler.(type) {
	case sqrtHandler:
		r := decimal.RatFromFloat(v)
		if r == nil {
			return nil, false
		}
		decimal.MulRat(r, r, s.Alpha.Rat())
		return decimal.MulRat(r, r, r), true
	case logHandler:
		if r, ok := s.ToCanonicalExact(v); ok {
			return r, true
		}
		return h.splitPower(v * s.Alpha.Float64())
	}
	return nil, false
}

// FromCanonical maps a value on the proper unit onto the scaled special scale:
// f_s(x) / α.
func (s Use) FromCanonical(v float64) float64 {
	return s.Handler.fromCanonical(v) / s.Alpha.Float64()
}

// ToCanonicalRat is toCanonical without rounding. It reports false when the
// handler's mapping has no exact rational form.
func (s Use) ToCanonicalRat(v *big.Rat) (*big.Rat, bool) {
	rh, ok := s.Handler.(RatHandler)
	if !ok {
		return nil, false
	}
	return rh.toCanonicalRat(decimal.MulRat(new(big.Rat), v, s.Alpha.Rat())), true
}

// FromCanonicalRat is fromCanonical without rounding. It reports false when the
// handler's mapping has no exact rational form.
func (s Use) FromCanonicalRat(v *big.Rat) (*big.Rat, bool) {
	rh, ok := s.Handler.(RatHandler)
	if !ok {
		return nil, false
	}
	return decimal.QuoRat(new(big.Rat), rh.fromCanonicalRat(v), s.Alpha.Rat()), true
}

// HasValue reports whether v is a value of the scaled special scale, as opposed
// to a number no quantity on that scale takes. It is false only on a
// square-root scale when α·v < 0: the image of sqrt is [0, ∞), so x = f⁻¹(α x')
// is the square of a number that does not exist. The sign of α·v decides, as in
// ToCanonical, so a prefix of its own with a negative value does not slip past.
// -0 and NaN are values: neither is less than zero.
func (s Use) HasValue(v float64) bool {
	if _, ok := s.Handler.(sqrtHandler); ok {
		// Por los signos, no multiplicando en float64: -5e-324 por un α
		// menor que 1 redondea a -0, que pasaría por un valor.
		return !(v < 0 && s.Alpha.Sign() > 0 || v > 0 && s.Alpha.Sign() < 0)
	}
	return true
}

// IsTangent reports whether the scale is a tangent scale (prism diopter,
// percent slope): f_s(α) = tan(α) × 100, whose inverse arctan returns only the
// angles in (-π/2, π/2) (UCUM §44 ■4, Table 18). The engine uses it to refuse
// an angle outside them.
func (s Use) IsTangent() bool {
	_, ok := s.Handler.(tanHandler)
	return ok
}

// InDomain reports whether f_s is defined at a value on the reference scale: a
// logarithm only at a positive value, the square root at a non-negative one.
func (s Use) InDomain(v float64) bool { return s.Handler.inDomain(v) }

// ToCanonicalLog10 is ToCanonical in log10: log10 |f_s⁻¹(α x')|. It returns
// false if the handler has no such form.
func (s Use) ToCanonicalLog10(v float64) (float64, bool) {
	lh, ok := s.Handler.(Log10Handler)
	if !ok {
		return 0, false
	}
	return lh.toCanonicalLog10(v * s.Alpha.Float64()), true
}

// FromCanonicalLog10 is FromCanonical for a value given by its log10 l:
// f_s(10^l) / α. It returns false if the handler has no such form.
func (s Use) FromCanonicalLog10(l float64) (float64, bool) {
	lh, ok := s.Handler.(Log10Handler)
	if !ok {
		return 0, false
	}
	return lh.fromCanonicalLog10(l) / s.Alpha.Float64(), true
}

// HasLog10 reports whether the handler of s can carry a value as its log10.
func (s Use) HasLog10() bool {
	_, ok := s.Handler.(Log10Handler)
	return ok
}

// IsLogarithmic reports whether f_s is a logarithm, whose value
// FromCanonicalLog10 gives without ever forming 10^l.
func (s Use) IsLogarithmic() bool {
	lh, ok := s.Handler.(Log10Handler)
	return ok && lh.logarithmic()
}

// LogToLog converts v from one logarithmic unit to another without going
// through the reference scale. Both are linear in log10 of the reference value,
// so the conversion is affine in v:
//
//	r = v · (α_s/α_d) · (k_s/k_d) + l / (k_d · α_d)
//
// where k is the slope of each function (log10 of f⁻¹ per unit) and l is log10
// of the ratio of the references. It returns r as an exact rational, for the
// caller to round once, so 1e300 YB to YB does not form 10^324 and a result
// that cancels keeps its digits. It returns false if either unit is not
// logarithmic. Both v and l must be finite.
func LogToLog(src, dst Use, v, l float64) (*big.Rat, bool) {
	hs, ok := src.Handler.(logHandler)
	if !ok {
		return nil, false
	}
	hd, ok := dst.Handler.(logHandler)
	if !ok {
		return nil, false
	}
	// Todo va en racionales y se redondea una vez: los dos términos casi se
	// cancelan en 5.78 B[uV] a dB[mV] (57.8 - 60); k_s/k_d es -1/3 entre B y
	// [hp'_M]; y l/(k_d·α_d) con α_d = 10^-24 no es exacto en float64. Las
	// pendientes de base 10, 100 y 1000 (±1, ±1/2, ±2, ±3) sí lo son, y l
	// también, porque toda referencia de UCUM es una potencia de 10.
	ks, kd := new(big.Rat).SetFloat64(hs.slope()), new(big.Rat).SetFloat64(hd.slope())
	r := new(big.Rat).SetFloat64(v)
	decimal.MulRat(r, r, decimal.QuoRat(new(big.Rat), src.Alpha.Rat(), dst.Alpha.Rat()))
	decimal.MulRat(r, r, ks)
	decimal.QuoRat(r, r, kd)
	offset := new(big.Rat).SetFloat64(l)
	decimal.QuoRat(offset, offset, kd)
	decimal.QuoRat(offset, offset, dst.Alpha.Rat())
	return r.Add(r, offset), true
}

// IsLinear reports whether the underlying scale is linear, which is what lets a
// difference on it convert by the reference multiplier alone.
func (s Use) IsLinear() bool {
	_, ok := s.Handler.(LinearHandler)
	return ok
}

// NativeUnit returns the fixed unit the handler produces its result in, if it
// has one.
func (s Use) NativeUnit() (string, bool) {
	nh, ok := s.Handler.(NativeUnitHandler)
	if !ok {
		return "", false
	}
	return nh.nativeUnit(), true
}

// mustRat parses an exact decimal or fraction literal from this file. The input
// is never external, so a parse failure is a programming error.
func mustRat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		panic("ucum: invalid rational literal " + s)
	}
	return r
}

// functions maps a UCUM function name to the conversion it performs.
//
// The definitions name the function and give its reference quantity, but not the
// function's own constants, because the specification states those in prose. So
// the offsets and logarithm bases live here — keyed by function name rather than
// by unit code — while every scale, reference unit and multiplier is read from
// the XML. A unit that reuses an existing function needs no code at all: it works
// the moment the definitions declare it.
//
// Sources, all from the UCUM specification:
//
//   - §21-22, temperature: the Celsius, Fahrenheit and Reaumur scales. Only each
//     scale's origin is here; its size comes from its reference quantity.
//   - §44 Table 18: hpX(x) = -lg x, hpC(x) = -ln(x)/ln(100), and analogous
//     functions with bases 1,000 and 50,000.
//   - §44 Table 18: f_PD(α) = tan(α) × 100, written both "tanTimes100" and
//     "100tan".
//   - §45 Table 19: f_pH(x) = -lg x.
//   - §46 Table 20: "ln", "lg" and "2lg" are the natural logarithm, the decadic
//     logarithm, and the decadic logarithm times two, with their inverses.
//   - §47 Table 22: "ld", the binary logarithm.
//   - §47 ■4, Table 21: "sqrt", the square root with the square as its inverse.
var functions = map[string]func(code string) Handler{
	// Temperature. Each scale's origin is stated in that scale's own degrees, and
	// is the one figure the definitions do not carry.
	"Cel":   func(c string) Handler { return newOffsetHandler(c, "273.15") },
	"degF":  func(c string) Handler { return newOffsetHandler(c, "459.67") },
	"degRe": func(c string) Handler { return newOffsetHandler(c, "218.52") },

	// Logarithmic. expDivisor is 2 for lgTimes2, whose inverse is base^(v/2).
	"lg":       func(c string) Handler { return logHandler{unitCode: c, base: 10, expDivisor: 1} },
	"lgTimes2": func(c string) Handler { return logHandler{unitCode: c, base: 10, expDivisor: 2} },
	"ln":       func(c string) Handler { return logHandler{unitCode: c, base: math.E, expDivisor: 1} },
	"ld":       func(c string) Handler { return logHandler{unitCode: c, base: 2, expDivisor: 1} },
	"pH":       func(c string) Handler { return logHandler{unitCode: c, base: 10, expDivisor: 1, negate: true} },
	"hpX":      func(c string) Handler { return logHandler{unitCode: c, base: 10, expDivisor: 1, negate: true} },
	"hpC":      func(c string) Handler { return logHandler{unitCode: c, base: 100, expDivisor: 1, negate: true} },
	"hpM":      func(c string) Handler { return logHandler{unitCode: c, base: 1000, expDivisor: 1, negate: true} },
	"hpQ": func(c string) Handler {
		return logHandler{unitCode: c, base: 50000, expDivisor: 1, negate: true}
	},

	// Trigonometric. The specification writes the same function both ways, and the
	// XML uses "tanTimes100" for [p'diop] and "100tan" for %[slope].
	"tanTimes100": func(c string) Handler { return tanHandler{unitCode: c, factor: 100} },
	"100tan":      func(c string) Handler { return tanHandler{unitCode: c, factor: 100} },

	// Power.
	"sqrt": func(c string) Handler { return sqrtHandler{unitCode: c} },
}

// BuildHandlers builds the handler for every special unit in a model.
//
// It fails if the definitions name a function this package does not implement,
// which is how a new UCUM release announces itself rather than silently
// misconverting a unit.
func BuildHandlers(m *model.Model) (map[string]Handler, error) {
	handlers := make(map[string]Handler)
	for _, du := range m.DefinedUnits {
		if !du.IsSpecial {
			continue
		}
		if du.Value == nil || du.Value.Function == nil {
			return nil, fmt.Errorf("special unit %q has no function definition", du.Code)
		}
		name := du.Value.Function.Name
		build, ok := functions[name]
		if !ok {
			return nil, fmt.Errorf("special unit %q uses unsupported function %q", du.Code, name)
		}
		handlers[du.Code] = build(du.Code)
	}
	return handlers, nil
}

// offsetHandler shifts the origin of a scale, in that scale's own units:
// canonical = value + offset.
//
// The size of the unit is not here. The definitions give it as the function's
// reference quantity — Cel is cel(1 K), degF is degf(5 K/9) — so the
// canonicalizer scales by it. This handler only moves the zero, which is why one
// type serves Celsius, Fahrenheit and Reaumur alike: they differ in size, and
// size is data.
type offsetHandler struct {
	unitCode  string
	offset    float64
	offsetRat *big.Rat
}

func newOffsetHandler(code, offset string) offsetHandler {
	r := mustRat(offset)
	f, _ := r.Float64()
	return offsetHandler{unitCode: code, offset: f, offsetRat: r}
}

func (h offsetHandler) code() string                    { return h.unitCode }
func (h offsetHandler) isLinear()                       {}
func (h offsetHandler) toCanonical(v float64) float64   { return v + h.offset }
func (h offsetHandler) fromCanonical(v float64) float64 { return v - h.offset }
func (h offsetHandler) inDomain(float64) bool           { return true }

func (h offsetHandler) toCanonicalRat(v *big.Rat) *big.Rat {
	return new(big.Rat).Add(v, h.offsetRat)
}

func (h offsetHandler) fromCanonicalRat(v *big.Rat) *big.Rat {
	return new(big.Rat).Sub(v, h.offsetRat)
}

// logHandler converts via canonical = base^(value/expDivisor), negated when the
// unit counts downwards ([pH], the homeopathic potencies).
type logHandler struct {
	unitCode   string
	base       float64
	expDivisor float64
	negate     bool
}

func (h logHandler) code() string { return h.unitCode }

func (h logHandler) toCanonical(v float64) float64 {
	e := v / h.expDivisor
	if h.negate {
		e = -e
	}
	return math.Pow(h.base, e)
}

// maxPowLog10 acota |log10| de una potencia exacta. Más allá de 310 el
// resultado no es un float64 normal (el mayor es 1.8e308, el menor normal
// 2.2e-308), y mapScalar lo rehace por log10, así que calcularlo exacto solo
// costaría. El tope impide además que un exponente como 1e300 haga inviable
// la potencia.
const maxPowLog10 = 310

// maxExactLog10 es el tope de costo de ToCanonicalExact, que sí se usa fuera
// del rango normal: el factor de la unidad, o el otro operando, puede devolver
// al rango una potencia que no cabe (618 B[SPL] pasa por 10^309). 10^5000 son
// unas 16.600 cifras binarias, unos microsegundos; más allá, quien llama
// sigue por log10, como antes de #75. Es una constante de costo, no derivada
// de ucumerr.MaxExponent.
const maxExactLog10 = 5000

// integerExponent da el exponente n de base^n cuando la base es entera y el
// exponente es entero, para que powerInto la calcule exacta (#75): math.Pow
// no está correctamente redondeado (10^-300 sale 9.999999999999994e-301).
// Con otro exponente queda en math.Pow: el resultado no es racional salvo
// casos como 100^(1/2), que no se buscan.
//
// El exponente es entero en dos casos:
//   - el de float64, f = v·α/expDivisor, el mismo que usa math.Pow. Basta con
//     f: dos valores con el mismo f dan el mismo resultado, y Canonical sigue
//     siendo monótona (2040 dB y el float64 siguiente dan los dos f = 204);
//   - el exacto, α·v/expDivisor con α racional, cuando la multiplicación en
//     float64 no lo da (los prefijos n, f, a, z: α = 10^-9 no es un float64).
func (h logHandler) integerExponent(v float64, alpha decimal.Decimal, alphaF, maxLog10 float64) (float64, bool) {
	if h.base != math.Trunc(h.base) {
		return 0, false
	}
	f := v * alphaF / h.expDivisor
	n := math.Round(f)
	// Negado, también descarta NaN y ±Inf.
	if !(math.Abs(n*math.Log10(h.base)) <= maxLog10) {
		return 0, false
	}
	if f != n {
		// Sin prefijo (α = 1, el único prefijo cuyo float64 es 1) y con
		// expDivisor 1 o 2, f es exacto y no es entero. Lejos de un entero,
		// tampoco lo es el exacto, y no se paga aritmética racional.
		if alphaF == 1 || math.Abs(f-n) > 1e-9*math.Abs(f) {
			return 0, false
		}
		e := decimal.RatFromFloat(v)
		decimal.MulRat(e, e, alpha.Rat())
		decimal.QuoRat(e, e, new(big.Rat).SetFloat64(h.expDivisor))
		if !e.IsInt() || !e.Num().IsInt64() {
			return 0, false
		}
		n = float64(e.Num().Int64())
		// El exponente exacto está cerca de f, así que el tope de arriba ya lo
		// acota; se comprueba igual, para que el costo de la potencia no
		// dependa de ese razonamiento.
		if math.Abs(n*math.Log10(h.base)) > maxLog10 {
			return 0, false
		}
	}
	if h.negate {
		n = -n
	}
	return n, true
}

// powerInto escribe en r base^n exacto, para un n de integerExponent.
func (h logHandler) powerInto(r *big.Rat, n float64) *big.Rat {
	p := new(big.Int).Exp(big.NewInt(int64(h.base)), big.NewInt(int64(math.Abs(n))), nil)
	r.SetInt(p)
	if n < 0 {
		r.Inv(r)
	}
	return r
}

// splitPower da base^e partido en base^n exacto por math.Pow(base, f), con
// e = n + f el exponente que recibiría math.Pow (plan 010, §9). Evaluar
// math.Pow con todo el exponente lleva el error de Exp(e·Log(base)), que
// crece con |e|; con |f| ≤ ½ queda a pocos ulps. La resta e − n es exacta
// (Sterbenz) para |e| ≥ 1.
func (h logHandler) splitPower(x float64) (*big.Rat, bool) {
	if h.base != math.Trunc(h.base) {
		return nil, false
	}
	e := x / h.expDivisor
	if h.negate {
		e = -e
	}
	n := math.Round(e)
	// Negado, también descarta NaN y ±Inf.
	if !(math.Abs(n*math.Log10(h.base)) <= maxExactLog10) {
		return nil, false
	}
	r := h.powerInto(new(big.Rat), n)
	return decimal.MulRat(r, r, decimal.RatFromFloat(math.Pow(h.base, e-n))), true
}

func (h logHandler) fromCanonical(v float64) float64 {
	if h.negate {
		return -math.Log(v) * h.expDivisor / math.Log(h.base)
	}
	return math.Log(v) * h.expDivisor / math.Log(h.base)
}

// Un logaritmo solo existe para un argumento positivo (§45-47).
func (h logHandler) inDomain(v float64) bool { return v > 0 }
func (h logHandler) logarithmic() bool       { return true }

// slope es log10 de f⁻¹ por unidad de la escala: ±log10(base)/expDivisor.
// Con base 10 es ±1 o ±1/2, exactos.
func (h logHandler) slope() float64 {
	k := math.Log10(h.base) / h.expDivisor
	if h.negate {
		return -k
	}
	return k
}

// log10 de base^e es e·log10(base).
func (h logHandler) toCanonicalLog10(v float64) float64   { return v * h.slope() }
func (h logHandler) fromCanonicalLog10(l float64) float64 { return l / h.slope() }

// tanHandler converts via canonical = arctan(value/factor), expressed in the
// angle unit the definitions name (prism diopter, percent slope).
type tanHandler struct {
	unitCode string
	factor   float64
}

func (h tanHandler) code() string                    { return h.unitCode }
func (h tanHandler) nativeUnit() string              { return "rad" }
func (h tanHandler) toCanonical(v float64) float64   { return math.Atan(v / h.factor) }
func (h tanHandler) fromCanonical(v float64) float64 { return math.Tan(v) * h.factor }
func (h tanHandler) inDomain(float64) bool           { return true }

// sqrtHandler converts via canonical = value^2.
type sqrtHandler struct {
	unitCode string
}

func (h sqrtHandler) code() string                    { return h.unitCode }
func (h sqrtHandler) toCanonical(v float64) float64   { return v * v }
func (h sqrtHandler) fromCanonical(v float64) float64 { return math.Sqrt(v) }

// La raíz cuadrada real no existe para un negativo (§47 ■4).
func (h sqrtHandler) inDomain(v float64) bool { return v >= 0 }
func (h sqrtHandler) logarithmic() bool       { return false }

// toCanonicalLog10 de 0 es -Inf: quien llama trata el 0 antes, porque 0² = 0
// es un valor y no un desborde.
func (h sqrtHandler) toCanonicalLog10(v float64) float64   { return 2 * decimal.Log10Abs(v) }
func (h sqrtHandler) fromCanonicalLog10(l float64) float64 { return math.Pow(10, l/2) }
