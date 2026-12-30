package engine

import (
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// The result unit of Multiply and Divide.
//
// The product of two quantities is written in the operands' own units rather
// than in base units: 12 cm times 3 cm is 36 cm2, not 0.0036 m2. FHIRPath gives
// it that way, and a caller who multiplied centimeters expects centimeters back.
//
// Each operand is flattened into its atoms, with their prefixes and exponents,
// and the atoms are merged: the same atom adds its exponents, and where it
// appears with two prefixes both are read in the smaller one, so cm times m is
// cm2. Different atoms stay apart even when they share a dimension, because
// nothing in UCUM says which of L and dm3 a caller would rather see.

// productFactor is one atom of a product unit, with the prefix it is written in
// and its net exponent.
type productFactor struct {
	unit     *model.Unit
	prefix   *model.Prefix
	exponent int
}

// productUnit accumulates the factors of a product unit: its atoms in the order
// they first appear, and the integer factors folded into one rational.
type productUnit struct {
	factors []productFactor
	numeric *big.Rat
	// merges lleva lo que cambia el valor al juntar un átomo que aparece con dos
	// prefijos: el exponente neto de cada prefijo (ver noteMerge). zeroPrefix
	// marca que uno de ellos vale 0, o que la suma de un exponente desbordó: no
	// hay razón, y el valor del código no es el de los operandos por ella (un
	// operando Om0 vale 1, aunque Om valga 0).
	merges     map[*model.Prefix]int
	zeroPrefix bool
	// mixedUnits marca que se juntaron dos unidades distintas con el mismo Code:
	// la razón de los prefijos no dice su diferencia de valor, así que el código
	// compuesto no se da por la composición misma (ver sameAs).
	mixedUnits bool
}

// productCode composes the result unit of t1 op t2 from the operands' own
// atoms. It reports false for an operand it cannot write that way — a special
// unit, whose meaning depends on whether it stands alone, or an arbitrary unit —
// and the caller then keeps the canonical unit.
func productCode(t1, t2 *expr.Term, div bool) (*productUnit, string, bool) {
	p := &productUnit{numeric: big.NewRat(1, 1)}
	sign := 1
	if div {
		sign = -1
	}
	if !p.addTerm(t1, 1) || !p.addTerm(t2, sign) {
		return nil, "", false
	}
	code := p.compose()
	return p, code, true
}

// sameAs dice si el código compuesto, leído de vuelta como t, es exactamente
// esta composición: los mismos átomos con los mismos prefijos y exponentes, en el
// mismo orden, y el mismo factor numérico. Con eso el valor del código es el de
// los operandos por la razón de los prefijos, sin canonicalizarlo. Un código que
// se lee distinto no lo es: un prefijo y un átomo que juntos son otro átomo, o
// dos prefijos o dos unidades de un XML propio con el mismo Code, de los que el
// código solo puede nombrar uno. Por eso se comparan las unidades y los prefijos
// del modelo, no sus grafías.
func (p *productUnit) sameAs(t *expr.Term) bool {
	q := &productUnit{numeric: big.NewRat(1, 1)}
	if p.mixedUnits || !q.addTerm(t, 1) || q.numeric.Cmp(p.numeric) != 0 {
		return false
	}
	var want []productFactor
	for _, f := range p.factors {
		if f.exponent != 0 {
			want = append(want, f)
		}
	}
	if len(want) != len(q.factors) {
		return false
	}
	for i, f := range want {
		g := q.factors[i]
		if f.unit != g.unit || f.exponent != g.exponent || f.prefix != g.prefix {
			return false
		}
	}
	return true
}

// addTerm flattens a term into the product, with its exponents multiplied by
// sign. A term means Comp op Term, so the right side of a division takes the
// opposite sign whatever it holds: "a/(b.c)" divides by both b and c.
func (p *productUnit) addTerm(t *expr.Term, sign int) bool {
	if t == nil {
		return true
	}
	if !p.addComponent(t.Comp, sign) {
		return false
	}
	if t.Term == nil {
		return true
	}
	if t.Op == expr.OpDivision {
		sign = -sign
	}
	return p.addTerm(t.Term, sign)
}

func (p *productUnit) addComponent(c expr.Component, sign int) bool {
	switch v := c.(type) {
	case *expr.Factor:
		// An annotation parses as the factor 1, so it is dropped here along with
		// the unity: it carries no meaning to combine. A zero factor would leave
		// the composed unit with no canonical factor to divide by. The parser
		// already rejects it in a code.
		if v.Value == 0 {
			return false
		}
		f := new(big.Rat).SetInt64(int64(v.Value))
		if sign < 0 {
			decimal.QuoRat(p.numeric, p.numeric, f)
		} else {
			decimal.MulRat(p.numeric, p.numeric, f)
		}
		return true
	case *expr.Symbol:
		if v.Unit.IsSpecial || v.Unit.IsArbitrary {
			return false
		}
		p.addSymbol(v, v.Exponent*sign)
		return true
	case *expr.Term:
		return p.addTerm(v, sign)
	default:
		return false
	}
}

// addSymbol merges an atom into the product. An atom already present adds its
// exponent and keeps whichever prefix is the smaller, the more granular unit.
func (p *productUnit) addSymbol(sym *expr.Symbol, exponent int) {
	for i := range p.factors {
		f := &p.factors[i]
		if f.unit.Code != sym.Unit.Code {
			continue
		}
		p.mixedUnits = p.mixedUnits || f.unit != sym.Unit
		p.noteMerge(f, sym.Prefix, exponent)
		f.exponent += exponent
		if prefixRat(sym.Prefix).Cmp(prefixRat(f.prefix)) < 0 {
			f.prefix = sym.Prefix
		}
		return
	}
	p.factors = append(p.factors, productFactor{unit: sym.Unit, prefix: sym.Prefix, exponent: exponent})
}

// noteMerge anota el cambio de valor de juntar el átomo de f, con el prefijo y el
// exponente que lleva hasta ahora, y el mismo átomo con el prefijo pfx y el
// exponente exponent. Con p' el menor de los dos, p'^(E+e) = p^E·q^e·(p'/p)^E·
// (p'/q)^e, y uno de los dos términos es 1: queda (menor/mayor) elevado al
// exponente del mayor. Como (menor/mayor)^E = menor^E·mayor^-E, no se guarda la
// razón sino el exponente neto de cada prefijo: las fusiones que se cancelan
// entre sí no construyen potencias enormes. Sin prefijo vale 1 y no se anota.
func (p *productUnit) noteMerge(f *productFactor, pfx *model.Prefix, exponent int) {
	// Un prefijo que vale 0 no tiene razón: no se anota, y productResult deja la
	// unidad canónica, como cuando el código compuesto valía 0.
	if (f.prefix != nil && f.prefix.Value.IsZero()) || (pfx != nil && pfx.Value.IsZero()) {
		p.zeroPrefix = true
		return
	}
	switch c := prefixRat(pfx).Cmp(prefixRat(f.prefix)); {
	case c < 0:
		p.addPrefixExponent(pfx, f.exponent)
		p.addPrefixExponent(f.prefix, -f.exponent)
	case c > 0:
		p.addPrefixExponent(f.prefix, exponent)
		p.addPrefixExponent(pfx, -exponent)
	}
}

// addPrefixExponent suma n al exponente neto de pfx. Un desborde deja la unidad
// canónica, que informa su propio error.
func (p *productUnit) addPrefixExponent(pfx *model.Prefix, n int) {
	if pfx == nil || n == 0 {
		return
	}
	if n == math.MinInt {
		p.zeroPrefix = true
		return
	}
	if p.merges == nil {
		p.merges = make(map[*model.Prefix]int)
	}
	sum, err := addExponent(p.merges[pfx], n)
	if err != nil {
		p.zeroPrefix = true
		return
	}
	p.merges[pfx] = sum
}

// unmerged es raw dividido por el valor de los prefijos que juntar los átomos
// cambió, cada uno a su exponente neto y sin reducir. Los átomos, los números y
// los prefijos que no se juntaron valen lo mismo en los operandos y en el código
// compuesto, y se cancelan.
func (p *productUnit) unmerged(raw *big.Rat) *decimal.Quotient {
	q := decimal.NewQuotient(raw)
	for pfx, e := range p.merges {
		if e != 0 {
			q.Quo(pfx.Value.Pow(e).Rat())
		}
	}
	return q
}

// prefixRat returns the value of a prefix, or 1 for none.
func prefixRat(pfx *model.Prefix) *big.Rat {
	if pfx == nil {
		return big.NewRat(1, 1)
	}
	return pfx.Value.Rat()
}

// compose writes the product as a UCUM code: the integer factor first, the atoms
// joined with "." and negative exponents written as exponents, and a fractional
// factor's denominator as a trailing division, since a number takes no exponent.
// An atom whose exponent canceled is left out, and an empty product is "1".
func (p *productUnit) compose() string {
	var parts []string
	if num := p.numeric.Num(); !num.IsInt64() || num.Int64() != 1 {
		parts = append(parts, num.String())
	}
	for _, f := range p.factors {
		if f.exponent == 0 {
			continue
		}
		var sb strings.Builder
		if f.prefix != nil {
			sb.WriteString(f.prefix.Code)
		}
		sb.WriteString(f.unit.Code)
		if f.exponent != 1 {
			sb.WriteString(strconv.Itoa(f.exponent))
		}
		parts = append(parts, sb.String())
	}
	code := "1"
	if len(parts) > 0 {
		code = strings.Join(parts, ".")
	}
	if !p.numeric.IsInt() {
		code += "/" + p.numeric.Denom().String()
	}
	return code
}

// smallestNormal is the smallest positive normal float64, 2^-1022. Below it a
// float64 carries fewer than 53 significant bits.
const smallestNormal = 0x1p-1022

// productResult reescribe el resultado de una operación en las unidades de los
// operandos. El valor raw es v1 op v2 con cada valor ya en su escala canónica, antes del
// factor de las unidades canónicas; can1 y can2 son las formas canónicas de los
// operandos.
//
// El código compuesto se lee de vuelta. Si se lee como la operación misma
// (sameAs), su valor es raw dividido por la razón de los prefijos que se
// juntaron, que es lo que da canonicalizar el código y dividir el resultado
// exacto por su factor: los átomos, los números enteros y los prefijos que no se
// juntaron son los mismos en los operandos y en el código, y se cancelan. Así no
// se canonicaliza nada, y con eso no se calcula el MCD de los valores canónicos
// de los dos operandos, que es lo que cuesta multiplicar dos códigos grandes.
//
// Si se lee distinto (un XML propio con grafías que chocan), se hace esa cuenta
// (factorResult): el código compuesto se canonicaliza y, si tiene la unidad
// canónica want del resultado, el valor es el exacto dividido por su factor. El
// código dice entonces otra cosa que la operación escrita, pero el valor es el
// correcto en él, y puede caber en float64 donde el de la unidad canónica no.
//
// Cuando el código se lee como la operación, la comprobación de la unidad
// canónica la implica sameAs: tiene los mismos átomos, con los mismos exponentes
// totales, que los dos operandos juntos, y la unidad canónica de un átomo no
// depende de su prefijo. Un valor cero en un operando, o un prefijo de valor cero
// que se junta, no tiene razón, y va al camino canónico.
//
// El código se escribe con átomos que distinguen mayúsculas, como las formas
// canónicas, y se lee de vuelta en ese vocabulario sea cual sea el del servicio.
//
// El código compuesto no está acotado por construcción: donde un átomo aparece
// con dos prefijos se queda con el menor y suma los exponentes, así que dos
// operandos bajo la cota pueden componer un código muy sobre ella. Su cota se
// revisa contra el doble de MaxValueBits, que deja pasar lo que acotarlo en
// MaxValueBits cambiaría, y sobre eso el error es ErrValueTooLarge: es el único
// error de aquí, pues los demás solo dejan la unidad canónica.
func (s *Service) productResult(t1, t2 *expr.Term, div bool, raw *big.Rat, can1, can2 *model.Canonical, want string) (Pair, bool, error) {
	pu, code, ok := productCode(t1, t2, div)
	if !ok || pu.zeroPrefix || can1.Value.IsZero() || can2.Value.IsZero() {
		return Pair{}, false, nil
	}
	t, err := s.defParser.Parse(code)
	if err != nil {
		return Pair{}, false, nil //nolint:nilerr // un código que no se analiza deja la unidad canónica.
	}
	if err := s.checkBound(t, 2*ucumerr.MaxValueBits); err != nil {
		if errors.Is(err, ucumerr.ErrValueTooLarge) {
			return Pair{}, false, err
		}
		return Pair{}, false, nil //nolint:nilerr // otro error de la cota deja la unidad canónica.
	}
	var out float64
	switch {
	case !pu.sameAs(t):
		q := s.factorResult(t, raw, can1, can2, div, want)
		if q == nil {
			return Pair{}, false, nil
		}
		out = q.Float64()
	case len(pu.merges) == 0:
		// Sin prefijos juntados raw ya es el valor exacto.
		out, _ = raw.Float64()
	default:
		out = pu.unmerged(raw).Float64()
	}
	// Pasar a un prefijo menor puede llevar el valor más allá de lo que cabe en
	// float64 (un atolitro a la centésima potencia), donde el canónico aún cabe.
	// Un resultado que desbordó, o cayó bajo el rango normal donde float64 pierde
	// precisión, se deja al camino canónico.
	if math.IsInf(out, 0) || (raw.Sign() != 0 && math.Abs(out) < smallestNormal) {
		return Pair{}, false, nil
	}
	return Pair{Value: out, Code: code}, true, nil
}

// factorResult es el valor de raw, v1 op v2 en las escalas canónicas, escrito en
// el código t: el exacto canónico dividido por el factor de t, sin reducir.
// Devuelve nil si t no se canonicaliza a la unidad want o si vale 0.
func (s *Service) factorResult(t *expr.Term, raw *big.Rat, can1, can2 *model.Canonical, div bool, want string) *decimal.Quotient {
	can, err := s.canonicalizeTerm(t, s.specialContextOf(t), 0, fullExpansion)
	if err != nil || can.Value.IsZero() || expr.ComposeCanonicalUnits(can) != want {
		return nil
	}
	return canonicalQuotient(raw, can1, can2, div).Quo(can.Value.Rat())
}

// canonicalQuotient es raw por el factor de la forma canónica del resultado (ver
// canonicalFactor), sin reducir. El valor de can2 no es cero si div.
func canonicalQuotient(raw *big.Rat, can1, can2 *model.Canonical, div bool) *decimal.Quotient {
	q := decimal.NewQuotient(raw).Mul(can1.Value.Rat())
	if div {
		return q.Quo(can2.Value.Rat())
	}
	return q.Mul(can2.Value.Rat())
}
