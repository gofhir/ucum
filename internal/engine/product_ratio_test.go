package engine

import (
	"math"
	"math/big"
	"runtime"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// Plan 024, ronda 1 de la revisión: productResult da el valor del código
// compuesto por la razón de los prefijos que se juntaron, sin canonicalizar el
// código. Estos tests lo comparan con la forma anterior, que canonicalizaba el
// código compuesto y dividía el resultado exacto por su valor.

// oldProductResult es productResult tal como estaba: el código compuesto se
// canonicaliza, debe tener la unidad canónica want, y el valor es exact dividido
// por el valor de su forma canónica.
func (s *Service) oldProductResult(t1, t2 *expr.Term, div bool, exact *big.Rat, want string) (Pair, bool, error) {
	_, code, ok := productCode(t1, t2, div)
	if !ok {
		return Pair{}, false, nil
	}
	t, err := s.defParser.Parse(code)
	if err != nil {
		return Pair{}, false, nil //nolint:nilerr // como antes.
	}
	if err := s.checkBound(t, 2*ucumerr.MaxValueBits); err != nil {
		return Pair{}, false, err
	}
	can, err := s.canonicalizeTerm(t, s.specialContextOf(t), 0, fullExpansion)
	if err != nil || can.Value.IsZero() || expr.ComposeCanonicalUnits(can) != want {
		return Pair{}, false, nil //nolint:nilerr // como antes.
	}
	out, _ := decimal.QuoRat(new(big.Rat), exact, can.Value.Rat()).Float64()
	if math.IsInf(out, 0) || (exact.Sign() != 0 && math.Abs(out) < smallestNormal) {
		return Pair{}, false, nil
	}
	return Pair{Value: out, Code: code}, true, nil
}

// productInput es lo que combine le da a productResult.
type productInput struct {
	t1, t2     *expr.Term
	can1, can2 *model.Canonical
	raw, exact *big.Rat
	want       string
}

// productInputs arma lo que combine le da a productResult, o nil si el par no
// llega a ese camino (un divisor cero, un operando sin forma racional).
func productInputs(t *testing.T, s *Service, v1, v2 Pair, div bool) *productInput {
	t.Helper()
	parts, _, err := s.canonicalPairParts(v1.Code, v2.Code)
	if err != nil {
		t.Fatalf("%q, %q: %v", v1.Code, v2.Code, err)
	}
	in := &productInput{t1: parts.t1, t2: parts.t2, can1: parts.can1, can2: parts.can2}
	if div && in.can2.Value.IsZero() {
		return nil
	}
	sign := 1
	if div {
		sign = -1
	}
	units, err := mergeUnitLists(in.can1.Units, in.can2.Units, sign)
	if err != nil {
		t.Fatal(err)
	}
	in.want = expr.ComposeCanonicalUnits(&model.Canonical{Units: units})
	m1, m2, err := s.mappedRats(in.t1, in.t2, v1, v2)
	if err != nil || m1 == nil || (div && m2.Sign() == 0) {
		return nil
	}
	if div {
		decimal.QuoRat(m1, m1, m2)
	} else {
		decimal.MulRat(m1, m1, m2)
	}
	in.raw = m1
	in.exact = decimal.MulRat(new(big.Rat), in.raw, canonicalFactor(in.can1, in.can2, div))
	return in
}

func TestProductResultMatchesTheCanonicalForm(t *testing.T) {
	s := newTestService(t)
	codes := []string{
		"m", "cm", "mm", "km", "dm", "um", "nm", "Ym", "ym", "Em", "m2", "cm2", "cm-1", "km3", "mm-2", "m-1",
		"g", "kg", "mg", "ug", "ng", "L", "mL", "dL", "uL", "dm3", "cm3", "s", "ms", "us", "min", "h", "d", "a",
		"mol", "mmol", "umol", "nmol", "mol/L", "mmol/L", "umol/L", "g/dL", "mg/dL", "kg/m2", "kg.m/s2", "g.cm/s2",
		"10*3", "10*-3", "10*6/L", "10*9/L", "2.m", "m/3", "3.cm/7", "100.g", "mm[Hg]", "[in_i]", "[ft_i]", "[lb_av]",
		"[ft_i]2", "[in_i]-1", "m{x}", "{ann}", "%", "m/s", "km/h", "cm/s", "mm/s", "mg/kg/d", "kg/m3", "g/cm3",
		"Ym1000", "ym-1000", "Ym.ym", "kg.g", "cm.m", "mm/km", "mm.km", "m.m", "m/m", "cm/mm", "km2.cm-2",
		"Cel", "[degF]", "[pH]", "[iU]", "[iU]/L", "B[SPL]", "Np",
	}
	values := []float64{1, 2.5, -3, 0, 1e-3, 123456.789}
	pairs, kept, differ := 0, 0, 0
	for _, c1 := range codes {
		for _, c2 := range codes {
			for _, div := range []bool{false, true} {
				for _, x := range values {
					v1, v2 := Pair{Value: x, Code: c1}, Pair{Value: 2, Code: c2}
					if _, err := s.Canonical(x, c1); err != nil {
						continue
					}
					if _, err := s.Canonical(2, c2); err != nil {
						continue
					}
					in := productInputs(t, s, v1, v2, div)
					if in == nil {
						continue
					}
					pairs++
					got, gok, gerr := s.productResult(in.t1, in.t2, div, new(big.Rat).Set(in.raw), in.can1, in.can2, in.want)
					old, ook, oerr := s.oldProductResult(in.t1, in.t2, div, in.exact, in.want)
					if gok {
						kept++
					}
					if got != old || gok != ook || (gerr == nil) != (oerr == nil) {
						differ++
						if differ < 10 {
							t.Errorf("%v %q %q (div=%v): new = %v, %v, %v; old = %v, %v, %v", x, c1, c2, div, got, gok, gerr, old, ook, oerr)
						}
					}
				}
			}
		}
	}
	if kept < pairs/3 {
		t.Errorf("only %d of %d pairs reach the unit of the operands: the test checks too little", kept, pairs)
	}
	t.Logf("%d pairs, %d with a composed code, %d differences", pairs, kept, differ)
}

// Los casos con prefijos que se juntan, con su resultado escrito a mano: cada
// uno es la cuenta de la razón (menor/mayor)^e con los prefijos de la
// especificación.
func TestProductResultMergedPrefixesByHand(t *testing.T) {
	s := newTestService(t)
	for _, c := range []struct {
		v1, v2 Pair
		div    bool
		want   Pair
	}{
		// 3 cm · 2 m = 3 cm · 200 cm = 600 cm2.
		{Pair{Value: 3, Code: "cm"}, Pair{Value: 2, Code: "m"}, false, Pair{Value: 600, Code: "cm2"}},
		// 2 kg · 3 g = 2000 g · 3 g = 6000 g2.
		{Pair{Value: 2, Code: "kg"}, Pair{Value: 3, Code: "g"}, false, Pair{Value: 6000, Code: "g2"}},
		// 6 mm / 2 km = 3 mm/km = 3e-6 sin unidad.
		{Pair{Value: 6, Code: "mm"}, Pair{Value: 2, Code: "km"}, true, Pair{Value: 3e-6, Code: "1"}},
		// 1 km2 / 1 cm2 = 1e10, con la unidad que se cancela.
		{Pair{Value: 1, Code: "km2"}, Pair{Value: 1, Code: "cm2"}, true, Pair{Value: 1e10, Code: "1"}},
		// 1e300 am20 · 1 m80: en am el valor sería 1e-60·1e1800, que desborda
		// float64, y queda en la unidad canónica: 1e300·(1e-18)^20 = 1e-60 m100.
		{Pair{Value: 1e300, Code: "am20"}, Pair{Value: 1, Code: "m80"}, false, Pair{Value: 1e-60, Code: "m100"}},
		// 4 mm.km / 2 m: los tres son m, y el exponente 1+1-1 deja mm. Son
		// 4 mm · 1000 m / 2 m = 4 mm · 1000 / 2 = 2000 mm.
		{Pair{Value: 4, Code: "mm.km"}, Pair{Value: 2, Code: "m"}, true, Pair{Value: 2000, Code: "mm"}},
	} {
		var got Pair
		var err error
		if c.div {
			got, err = s.Divide(c.v1, c.v2)
		} else {
			got, err = s.Multiply(c.v1, c.v2)
		}
		if err != nil {
			t.Errorf("%v op %v: %v", c.v1, c.v2, err)
			continue
		}
		if got.Code != c.want.Code || math.Abs(got.Value-c.want.Value) > 1e-9*math.Abs(c.want.Value) {
			t.Errorf("%v op %v (div=%v) = %v, want %v", c.v1, c.v2, c.div, got, c.want)
		}
	}
}

// Una unidad de valor 0 en un XML propio: el compuesto valdría 0, y el resultado
// queda en la unidad canónica, como antes de la razón de los prefijos.
func TestProductResultZeroValuedUnitKeepsTheCanonicalUnit(t *testing.T) {
	s := boundService(t, `<unit Code="[zz]" CODE="[ZZ]" isMetric="no"><name>zero</name><property>probe</property><value Unit="m" UNIT="M" value="0"/></unit>`)
	got, err := s.Multiply(Pair{Value: 1, Code: "[zz]"}, Pair{Value: 1, Code: "m"})
	if err != nil || got.Value != 0 || got.Code != "m2" {
		t.Errorf("Multiply(1 [zz], 1 m) = %v, %v, want 0 m2", got, err)
	}
}

// allocatedBy son los bytes que f asigna.
func allocatedBy(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// Plan 024, rondas 2 y 3 de la revisión: unmerged eleva cada prefijo una vez con
// su exponente neto, y no construye (menor/mayor)^E por fusión. Con m^140000
// contra ym.m^-140000 el exponente neto de ym es 0: no se eleva nada, mientras
// que una sola potencia de ym con E=140000 son 11 161 680 bits (1.4 MB). Lo que se mide es lo que
// asigna unmerged, no el reloj ni una cuenta hecha aparte. El raw de cada caso es
// la razón escrita a mano, así que el resultado es 1.
func TestProductRatioRaisesEachPrefixOnce(t *testing.T) {
	s := newTestService(t)
	rep := func(term string, n int) string {
		return strings.TrimSuffix(strings.Repeat(term+".", n), ".")
	}
	pos := rep("m1000", 140)
	neg := rep("m-1000", 140)
	for _, c := range []struct {
		c1, c2   string
		div      bool
		want     *big.Rat
		maxBytes uint64
	}{
		// Exponente neto 0 en los dos prefijos: la razón es 1.
		{pos, "ym." + neg, false, big.NewRat(1, 1), 64 << 10},
		{pos, "ym0." + pos, true, big.NewRat(1, 1), 64 << 10},
		// ym100 con m-100: el exponente neto de ym es -100 y la razón 10^2400,
		// unos 8000 bits.
		{"ym100", "m-100", false, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(2400), nil)), 64 << 10},
	} {
		parts, _, err := s.canonicalPairParts(c.c1, c.c2)
		if err != nil {
			t.Fatalf("%.20q, %.20q: %v", c.c1, c.c2, err)
		}
		pu, _, ok := productCode(parts.t1, parts.t2, c.div)
		if !ok {
			t.Fatalf("%.20q, %.20q: productCode rejects the pair", c.c1, c.c2)
		}
		if pu.zeroPrefix {
			t.Fatalf("%.20q, %.20q: unexpected zero prefix", c.c1, c.c2)
		}
		var q *decimal.Quotient
		n := allocatedBy(func() { q = pu.unmerged(c.want) })
		t.Logf("%.20q, %.20q: unmerged allocates %d bytes", c.c1, c.c2, n)
		if got := q.Float64(); got != 1 {
			t.Errorf("%.20q, %.20q: the hand ratio over unmerged = %v, want 1", c.c1, c.c2, got)
		}
		if n > c.maxBytes {
			t.Errorf("%.20q, %.20q: unmerged allocates %d bytes, want at most %d", c.c1, c.c2, n, c.maxBytes)
		}
	}
}
