package ucum_test

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 026: el coeficiente de una escala especial es un número de punto
// flotante (UCUM §23 ■1), no un código. Los valores esperados salen a mano de
// §21 ■3, m = f⁻¹(r) × u, con u = value·Unit; con prefijo α, §22 ■4,
// x = f⁻¹(αx').

// scScale es una escala especial propia, métrica para poder llevar prefijo.
func scScale(code, function, value, unit string) string {
	return fmt.Sprintf(`<unit Code=%q CODE=%q isMetric="yes" isSpecial="yes"><name>x</name><property>probe</property><value Unit="x(1 1)" UNIT="X(1 1)"><function name=%q value=%q Unit=%q/></value></unit>`,
		code, strings.ToUpper(code), function, value, unit)
}

// scUnit es una unidad común propia.
func scUnit(code, value, unit string) string {
	return fmt.Sprintf(`<unit Code=%q CODE=%q isMetric="no"><name>x</name><property>probe</property><value Unit=%q UNIT=%q value=%q/></unit>`,
		code, strings.ToUpper(code), unit, strings.ToUpper(unit), value)
}

func scService(t testing.TB, extra string) (ucum.Service, ucum.ExactService) {
	t.Helper()
	svc := dagService(t, dagOfficialXML(t, extra))
	return svc, dagExact(t, svc)
}

func scRat(t testing.TB, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("bad rational %q", s)
	}
	return r
}

func scClose(got, want float64) bool {
	return math.Abs(got-want) <= 1e-9*math.Max(1, math.Abs(want))
}

// scBothWays comprueba que 1 en code vale m en canon, y al revés, por la API de
// float64 y por la exacta.
func scBothWays(t *testing.T, svc ucum.Service, ex ucum.ExactService, code, canon, m string) {
	t.Helper()
	const x = "1"
	rx, rm := scRat(t, x), scRat(t, m)
	fx, _ := rx.Float64()
	fm, _ := rm.Float64()

	pair, err := svc.Canonical(fx, code)
	if err != nil || pair.Code != canon || !scClose(pair.Value, fm) {
		t.Errorf("Canonical(%s, %s) = %v, %v, want %v %s", x, code, pair, err, fm, canon)
	}
	rp, err := ex.CanonicalRat(rx, code)
	if err != nil || rp.Code != canon || rp.Value.Cmp(rm) != 0 {
		t.Errorf("CanonicalRat(%s, %s) = %v, %v, want %s %s", x, code, rp, err, m, canon)
	}
	got, err := svc.Convert(fx, code, canon)
	if err != nil || !scClose(got, fm) {
		t.Errorf("Convert(%s, %s, %s) = %v, %v, want %v", x, code, canon, got, err, fm)
	}
	got, err = svc.Convert(fm, canon, code)
	if err != nil || !scClose(got, fx) {
		t.Errorf("Convert(%s, %s, %s) = %v, %v, want %v", m, canon, code, got, err, fx)
	}
	r, err := ex.ConvertRat(rx, code, canon)
	if err != nil || r.Cmp(rm) != 0 {
		t.Errorf("ConvertRat(%s, %s, %s) = %v, %v, want %s", x, code, canon, r, err, m)
	}
	r, err = ex.ConvertRat(rm, canon, code)
	if err != nil || r.Cmp(rx) != 0 {
		t.Errorf("ConvertRat(%s, %s, %s) = %v, %v, want %s", m, canon, code, r, err, x)
	}
}

// §21 ■3: 1 en cel(V K) es (1 + 273.15)·V K. Los coeficientes 5, 1e3 y −5 son
// de control: un entero chico ya se leía bien como código.
func TestSpecialCoefficientValues(t *testing.T) {
	for _, c := range []struct{ name, coefficient, want string }{
		{"half", "0.5", "137.075"},
		{"quarter", ".25", "68.5375"},
		{"three halves", "1.5", "411.225"},
		{"1e30", "1e30", "27415e28"},
		{"many digits", "0.12345678901234", "33.845678707733011"},
		{"five", "5", "1370.75"},
		{"thousand", "1e3", "274150"},
		{"minus five", "-5", "-1370.75"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, ex := scService(t, scScale("[c]", "Cel", c.coefficient, "K"))
			scBothWays(t, svc, ex, "[c]", "K", c.want)
		})
	}
}

// Con coeficiente 0 la escala vale 0 y al revés se divide por cero.
func TestSpecialCoefficientZero(t *testing.T) {
	svc, ex := scService(t, scScale("[c]", "Cel", "0", "K"))
	if got, err := svc.Canonical(1, "[c]"); err != nil || got != (ucum.Pair{Value: 0, Code: "K"}) {
		t.Errorf("Canonical(1, [c]) = %v, %v, want 0 K", got, err)
	}
	if got, err := svc.Convert(1, "K", "[c]"); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("Convert(1, K, [c]) = %v, %v, want ErrDivisionByZero", got, err)
	}
	if got, err := ex.ConvertRat(big.NewRat(1, 1), "K", "[c]"); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("ConvertRat(1, K, [c]) = %v, %v, want ErrDivisionByZero", got, err)
	}
}

// §22 ■4: k de cel(0.5 K) en 1 es (1000 + 273.15)·0.5 K.
func TestSpecialCoefficientWithPrefix(t *testing.T) {
	svc, ex := scService(t, scScale("[c]", "Cel", "0.5", "K"))
	scBothWays(t, svc, ex, "k[c]", "K", "636.575")
}

// §21 ■3 con u = 0.5 K/9, y dentro de un término, donde la escala es una
// diferencia y vale u: 1 J / (0.5 K) = 2 J/K, con J = 1000 g.m2.s-2.
func TestSpecialCoefficientInACompoundReference(t *testing.T) {
	svc, ex := scService(t, scScale("[n]", "Cel", "0.5", "K/9")+scScale("[c]", "Cel", "0.5", "K")+scScale("[m]", "Cel", "-0.5", "K"))
	scBothWays(t, svc, ex, "[n]", "K", "5483/360")

	got, err := svc.Convert(1, "J/[c]", "J/K")
	if err != nil || got != 2 {
		t.Errorf("Convert(1, J/[c], J/K) = %v, %v, want 2", got, err)
	}
	got, err = svc.Convert(2, "J/K", "J/[c]")
	if err != nil || got != 1 {
		t.Errorf("Convert(2, J/K, J/[c]) = %v, %v, want 1", got, err)
	}
	// Con prefijo, una diferencia de k veces 0.5 K son 500 K.
	got, err = svc.Convert(1, "k[c]/s", "K/s")
	if err != nil || got != 500 {
		t.Errorf("Convert(1, k[c]/s, K/s) = %v, %v, want 500", got, err)
	}
	// El signo del coeficiente es parte de u.
	got, err = svc.Convert(1, "[m]/s", "K/s")
	if err != nil || got != -0.5 {
		t.Errorf("Convert(1, [m]/s, K/s) = %v, %v, want -0.5", got, err)
	}
	rp, err := ex.CanonicalRat(big.NewRat(1, 1), "J/[c]")
	if err != nil || rp.Value.Cmp(big.NewRat(2000, 1)) != 0 {
		t.Errorf("CanonicalRat(1, J/[c]) = %v, %v, want 2000", rp, err)
	}
}

// §21 ■3: lgTimes2 tiene f⁻¹(r) = 10^(r/2) y sqrt f⁻¹(r) = r², con u = 0.5 K.
func TestSpecialCoefficientOnNonLinearScales(t *testing.T) {
	svc, _ := scService(t, scScale("[g]", "lgTimes2", "0.5", "K")+scScale("[q]", "sqrt", "0.5", "K"))
	for _, c := range []struct {
		code string
		x, m float64
	}{
		{"[g]", 2, 5},
		{"[q]", 4, 8},
	} {
		got, err := svc.Canonical(c.x, c.code)
		if err != nil || got.Code != "K" || !scClose(got.Value, c.m) {
			t.Errorf("Canonical(%v, %s) = %v, %v, want %v K", c.x, c.code, got, err, c.m)
		}
		back, err := svc.Convert(c.m, "K", c.code)
		if err != nil || !scClose(back, c.x) {
			t.Errorf("Convert(%v, K, %s) = %v, %v, want %v", c.m, c.code, back, err, c.x)
		}
	}
}

// El coeficiente vale lo mismo escrito en el número, en la unidad o en una
// unidad común que sea la referencia, en toda función sin unidad nativa y en
// los dos vocabularios. Las tres formas se comparan exactas: el valor por el que
// escalan es el mismo racional.
func TestSpecialCoefficientMetamorphic(t *testing.T) {
	functions := []string{"Cel", "degF", "degRe", "lg", "lgTimes2", "ln", "ld", "pH", "hpX", "hpC", "hpM", "hpQ", "sqrt"}
	extra := scUnit("[half]", "0.5", "K")
	for _, f := range functions {
		extra += scScale("[a"+f+"]", f, "0.5", "K") + scScale("[b"+f+"]", f, "1", "K/2") + scScale("[d"+f+"]", f, "1", "[half]")
	}
	xml := dagOfficialXML(t, extra)
	sensitive := dagService(t, xml)
	insensitive, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		svc  ucum.Service
		fold func(string) string
	}{
		{sensitive, func(s string) string { return s }},
		{insensitive, strings.ToUpper},
	} {
		for _, f := range functions {
			const x = 2.0
			var first ucum.Pair
			var firstBack float64
			for i, prefix := range []string{"[a", "[b", "[d"} {
				code := v.fold(prefix + f + "]")
				got, err := v.svc.Canonical(x, code)
				if err != nil {
					t.Errorf("Canonical(%v, %s): %v", x, code, err)
					continue
				}
				back, err := v.svc.Convert(got.Value, "K", code)
				if err != nil || !scClose(back, x) {
					t.Errorf("Convert(%v, K, %s) = %v, %v, want %v", got.Value, code, back, err, x)
				}
				if i == 0 {
					first, firstBack = got, back
				} else if got != first || back != firstBack {
					t.Errorf("%s gives %v and back %v, the coefficient 0.5 gives %v and %v", code, got, back, first, firstBack)
				}
			}
		}
	}
}

// Un coeficiente fuera del rango de float64: la API exacta da el valor. El
// inverso va con un valor chico, porque el resultado pasa MaxInputBits:
// 1 K = x + 273.15 en unidades de 1e9999 K.
func TestSpecialCoefficientBeyondFloat64(t *testing.T) {
	svc, ex := scService(t, scScale("[c]", "Cel", "1e9999", "K"))
	want := scRat(t, "27415e9997")
	rp, err := ex.CanonicalRat(big.NewRat(1, 1), "[c]")
	if err != nil || rp.Code != "K" || rp.Value.Cmp(want) != 0 {
		t.Fatalf("CanonicalRat(1, [c]): %v, want 27415e9997 K", err)
	}
	if r, err := ex.ConvertRat(big.NewRat(1, 1), "[c]", "K"); err != nil || r.Cmp(want) != 0 {
		t.Fatalf("ConvertRat(1, [c], K): %v, want 27415e9997", err)
	}
	if got, err := svc.Canonical(1, "[c]"); !errors.Is(err, ucum.ErrOutOfRange) {
		t.Errorf("Canonical(1, [c]) = %v, %v, want ErrOutOfRange", got, err)
	}
	if got, err := svc.Convert(1, "[c]", "K"); !errors.Is(err, ucum.ErrOutOfRange) {
		t.Errorf("Convert(1, [c], K) = %v, %v, want ErrOutOfRange", got, err)
	}
	back := scRat(t, "1e-9999")
	back.Sub(back, scRat(t, "273.15"))
	if r, err := ex.ConvertRat(big.NewRat(1, 1), "K", "[c]"); err != nil || r.Cmp(back) != 0 {
		t.Errorf("ConvertRat(1, K, [c]): %v, want 1e-9999 - 273.15", err)
	}
	if got, err := svc.Convert(1, "K", "[c]"); err != nil || got != -273.15 {
		t.Errorf("Convert(1, K, [c]) = %v, %v, want -273.15", got, err)
	}
}

// El coeficiente cuenta en la cota, con el numerador y el divisor: 1e-9999 y
// 0.333… con 5000 cifras (333…/10^5000, que no se reduce) son más de 33 000 bits
// cada uno, y 32 veces pasan MaxValueBits.
func TestSpecialCoefficientCountsAgainstTheBound(t *testing.T) {
	for name, coefficient := range map[string]string{"1e-9999": "1e-9999", "5000 digits": "0." + strings.Repeat("3", 5000)} {
		svc, ex := scService(t, scScale("[c]", "Cel", coefficient, "K")+scUnit("[w]", "1", "[c]"))
		if _, err := svc.Canonical(1, "[w]32"); !errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("%s: Canonical(1, [w]32): %v, want ErrValueTooLarge", name, err)
		}
		if _, err := ex.CanonicalRat(big.NewRat(1, 1), "[w]32"); !errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("%s: CanonicalRat(1, [w]32): %v, want ErrValueTooLarge", name, err)
		}
	}
	// También sin dimensión, y cada bit una sola vez: 16 veces son unos 531 000 y
	// caben. Como diferencia no hay origen, así que [w]16 es 1e-9999 a la 16.
	_, ex := scService(t, scScale("[c]", "Cel", "1e-9999", "K")+scUnit("[w]", "1", "[c]")+
		scScale("[d]", "Cel", "1e-9999", "1")+scUnit("[v]", "1", "[d]"))
	if _, err := ex.CanonicalRat(big.NewRat(1, 1), "[v]32"); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("CanonicalRat(1, [v]32): %v, want ErrValueTooLarge", err)
	}
	want := scRat(t, "1e-159984")
	if rp, err := ex.CanonicalRat(big.NewRat(1, 1), "[w]16"); err != nil || rp.Code != "K16" || rp.Value.Cmp(want) != 0 {
		t.Errorf("CanonicalRat(1, [w]16): %v, want 1e-159984 K16", err)
	}
}

// m dividido por cel(0.5 1), que en un término vale 0.5: 2 m, una longitud.
func TestSpecialCoefficientAsADivisorInAProperty(t *testing.T) {
	svc, _ := scService(t, scScale("[frac]", "Cel", "0.5", "1"))
	if got, err := svc.Canonical(1, "m/[frac]"); err != nil || got != (ucum.Pair{Value: 2, Code: "m"}) {
		t.Errorf("Canonical(1, m/[frac]) = %v, %v, want 2 m", got, err)
	}
	if err := svc.ValidateInProperty("m/[frac]", "length"); err != nil {
		t.Errorf("ValidateInProperty(m/[frac], length): %v", err)
	}
}

// Con unidad nativa no se usan el coeficiente ni la unidad declarada, que
// tampoco hace falta: atan(100/100) rad.
func TestSpecialCoefficientIsNotUsedWithANativeUnit(t *testing.T) {
	svc, _ := scService(t, scScale("[t]", "tanTimes100", "0.5", "deg")+scScale("[s]", "100tan", "1e30", "rad")+scScale("[e]", "100tan", "0.5", ""))
	for _, code := range []string{"[t]", "[s]", "[e]"} {
		got, err := svc.Canonical(100, code)
		if err != nil || got.Code != "rad" || !scClose(got.Value, math.Pi/4) {
			t.Errorf("Canonical(100, %s) = %v, %v, want pi/4 rad", code, got, err)
		}
		back, err := svc.Convert(math.Pi/4, "rad", code)
		if err != nil || !scClose(back, 100) {
			t.Errorf("Convert(pi/4, rad, %s) = %v, %v, want 100", code, back, err)
		}
	}
}

// §23 ■1 exige la unidad: sin ella, o vacía, la escala es un error y no un
// número.
func TestSpecialScaleWithoutUnit(t *testing.T) {
	omitted := strings.Replace(scScale("[c]", "Cel", "0.5", ""), ` Unit=""/>`, `/>`, 1)
	if strings.Contains(omitted, `Unit=""`) {
		t.Fatal("the Unit attribute was not removed")
	}
	for name, unit := range map[string]string{"empty": scScale("[c]", "Cel", "0.5", ""), "omitted": omitted} {
		svc, ex := scService(t, unit)
		if got, err := svc.Canonical(1, "[c]"); err == nil {
			t.Errorf("%s: Canonical(1, [c]) = %v, want an error", name, got)
		}
		if got, err := ex.CanonicalRat(big.NewRat(1, 1), "[c]"); err == nil {
			t.Errorf("%s: CanonicalRat(1, [c]) = %v, want an error", name, got)
		}
	}
}

// La unidad de la referencia se lee como la de una unidad común: «/m» vale.
func TestSpecialReferenceWithALeadingSlash(t *testing.T) {
	svc, ex := scService(t, scScale("[c]", "Cel", "5", "/m"))
	scBothWays(t, svc, ex, "[c]", "m-1", "1370.75")
}
