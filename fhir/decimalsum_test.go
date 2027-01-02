package fhir

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Plan 033: una suma o resta se muestra con los decimales del sumando menos
// preciso, redondeando una sola vez desde el valor exacto, mitad lejos del cero.
//
// Los esperados salen de la aritmética a mano o de dsText, que divide enteros
// leídos del texto del literal, sin String, FloatString ni funciones de
// decimal.go.

// dsLiterals son los operandos de los pares.
var dsLiterals = strings.Fields(`
	1.0 1.00 0.0 0.00 0.1 0.05 0.35 0.4 0.44 0.010 0.95 0.96 1.23 4.5 5.45 5.5 9.5 9.95 9.96 9.99
	10.0 10.04 99.95 99.5 100.0 0.5 1.5e1 1.50e2 9.5e1 1.0e-3 3 10 100 -4.5 -1.0 -9.96 -0.05
	1.5e3 1.46e3 -1.5e3 2.5e2`)

// dsLit es un literal leído como entero: vale num * 10^-scale.
type dsLit struct {
	num      *big.Int
	scale    int
	places   int
	declared bool
}

func dsRead(t *testing.T, s string) dsLit {
	t.Helper()
	m, e, _ := strings.Cut(s, "e")
	exp := 0
	if e != "" {
		var err error
		if exp, err = strconv.Atoi(e); err != nil {
			t.Fatal(err)
		}
	}
	whole, frac, point := strings.Cut(m, ".")
	num, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok {
		t.Fatalf("literal %q", s)
	}
	l := dsLit{num: num, scale: len(frac) - exp, declared: point}
	l.places = l.scale
	if num.Sign() == 0 {
		// Un cero escrito con exponente solo cuenta sus decimales (plan 033 §4).
		l.places = len(frac)
	}
	return l
}

func dsPow10(k int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil) }

// dsSum suma los literales, cada uno con su signo, y devuelve el texto
// esperado; ok es falso si ninguno declara precisión.
func dsSum(t *testing.T, signs []int, lits []string) (string, bool) {
	t.Helper()
	read := make([]dsLit, len(lits))
	scale, places, declared := 0, 0, false
	for i, s := range lits {
		l := dsRead(t, s)
		read[i] = l
		scale = max(scale, l.scale)
		if l.declared && (!declared || l.places < places) {
			places, declared = l.places, true
		}
	}
	if !declared {
		return "", false
	}
	total := new(big.Int)
	for i, l := range read {
		term := new(big.Int).Mul(l.num, dsPow10(scale-l.scale))
		total.Add(total, term.Mul(term, big.NewInt(int64(signs[i]))))
	}
	return dsText(total, scale, places), true
}

// dsText escribe total * 10^-scale redondeado a places lugares; con places
// negativo, en notación científica.
func dsText(total *big.Int, scale, places int) string {
	q := new(big.Int).Abs(total)
	if shift := scale - places; shift > 0 {
		den := dsPow10(shift)
		rem := new(big.Int)
		q.QuoRem(q, den, rem)
		if rem.Add(rem, rem).Cmp(den) >= 0 {
			q.Add(q, big.NewInt(1))
		}
	} else {
		q.Mul(q, dsPow10(-shift))
	}
	sign := ""
	if total.Sign() < 0 && q.Sign() != 0 {
		sign = "-"
	}
	d := q.String()
	switch {
	case places < 0 && q.Sign() == 0:
		return "0e" + strconv.Itoa(-places)
	case places < 0:
		m := d[:1]
		if len(d) > 1 {
			m += "." + d[1:]
		}
		return sign + m + "e" + strconv.Itoa(len(d)-1-places)
	case places == 0:
		return sign + d
	}
	if len(d) <= places {
		d = strings.Repeat("0", places+1-len(d)) + d
	}
	return sign + d[:len(d)-places] + "." + d[len(d)-places:]
}

// dsR4 es la expresión regular del tipo decimal de R4.
var dsR4 = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$`)

// dsCheck compara el texto completo y comprueba la forma R4 y que un cero no
// lleve signo.
func dsCheck(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", name, got, want)
	}
	if !dsR4.MatchString(got) {
		t.Errorf("%s = %q is not an R4 decimal", name, got)
	}
	mantissa, _, _ := strings.Cut(got, "e")
	if strings.HasPrefix(mantissa, "-") && strings.Trim(mantissa, "-0.") == "" {
		t.Errorf("%s = %q is a signed zero", name, got)
	}
}

func dsParse(t *testing.T, s string) Decimal {
	t.Helper()
	d, err := ParseDecimal(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func dsNeg(s string) string {
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		return rest
	}
	return "-" + s
}

// Plan 033 §1, con los opuestos.
func TestDecimalSumReportedCases(t *testing.T) {
	cases := []struct {
		a, op, b, want, negated string
	}{
		{"1.23", "+", "0.0", "1.2", "-1.2"},
		{"4.5", "+", "0.0", "4.5", "-4.5"},
		{"4.5", "+", "5.45", "10.0", "-10.0"},
		{"1.0", "-", "1.0", "0.0", "0.0"},
		{"1.0", "-", "0.95", "0.1", "-0.1"},
		{"1.0", "-", "0.96", "0.0", "0.0"},
		{"1.5e3", "-", "1.46e3", "0e2", "0e2"},
		{"1.5e3", "-", "1.45e3", "1e2", "-1e2"},
		{"1.46e3", "-", "1.6e3", "-1e2", "1e2"},
		{"1.0e2", "-", "95", "1e1", "-1e1"},
		{"1.5E3", "-", "1.46E3", "0e2", "0e2"},
	}
	for _, c := range cases {
		for _, k := range []struct{ a, b, want string }{{c.a, c.b, c.want}, {dsNeg(c.a), dsNeg(c.b), c.negated}} {
			a, b := dsParse(t, k.a), dsParse(t, k.b)
			got := a.Add(b)
			if c.op == "-" {
				got = a.Sub(b)
			}
			dsCheck(t, k.a+" "+c.op+" "+k.b, got.String(), k.want)
		}
	}
}

// Todos los pares ordenados, suma y resta.
func TestDecimalSumPairs(t *testing.T) {
	vals := make([]Decimal, len(dsLiterals))
	for i, s := range dsLiterals {
		vals[i] = dsParse(t, s)
	}
	checked, failed := 0, 0
	for i, a := range dsLiterals {
		for j, b := range dsLiterals {
			for _, sign := range []int{1, -1} {
				want, ok := dsSum(t, []int{1, sign}, []string{a, b})
				if !ok {
					continue
				}
				op, got := "+", vals[i].Add(vals[j])
				if sign < 0 {
					op, got = "-", vals[i].Sub(vals[j])
				}
				checked++
				dsCheck(t, a+" "+op+" "+b, got.String(), want)
				if t.Failed() {
					failed++
					if failed >= 10 {
						t.Fatalf("stopping after %d cases", checked)
					}
				}
			}
		}
	}
	if checked < 3000 {
		t.Fatalf("only %d cases checked", checked)
	}
}

// Tres operandos: el mismo texto en cualquier orden y agrupación.
func TestDecimalSumAssociates(t *testing.T) {
	triples := [][]string{
		{"9.96", "0.0", "0.04"},
		{"4.5", "5.45", "0.00"},
		{"1.5e3", "-1.46e3", "40"},
		{"1.0", "-0.96", "0.010"},
		{"99.95", "0.05", "-100.0"},
		{"1.5e3", "49", "-1.5e3"},
		{"0.35", "0.05", "0.4"},
		{"10", "3", "0.44"},
		{"1.50e2", "-9.5e1", "-1.0e-3"},
		{"0.0", "0.00", "9.95"},
	}
	orders := [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, tr := range triples {
		want, ok := dsSum(t, []int{1, 1, 1}, tr)
		if !ok {
			t.Fatalf("%v declares no precision", tr)
		}
		for _, o := range orders {
			a, b, c := dsParse(t, tr[o[0]]), dsParse(t, tr[o[1]]), dsParse(t, tr[o[2]])
			name := tr[o[0]] + " " + tr[o[1]] + " " + tr[o[2]]
			dsCheck(t, "left "+name, a.Add(b).Add(c).String(), want)
			dsCheck(t, "right "+name, a.Add(b.Add(c)).String(), want)
		}
	}
}

func TestDecimalSumChains(t *testing.T) {
	c, err := NewComparator()
	if err != nil {
		t.Fatal(err)
	}
	dec := func(s string) Decimal { return dsParse(t, s) }

	dsCheck(t, "(1.5e3 - 1.5e3) + 49", dec("1.5e3").Sub(dec("1.5e3")).Add(dec("49")).String(), "0e2")

	// El valor guardado no se redondea.
	mid := dec("1.5e3").Sub(dec("1.46e3"))
	if mid.Rat().Cmp(big.NewRat(40, 1)) != 0 {
		t.Errorf("1.5e3 - 1.46e3 holds %s, want 40", mid.Rat().RatString())
	}
	dsCheck(t, "(1.5e3 - 1.46e3) + 40", mid.Add(dec("40")).String(), "1e2")
	if mid.Rat().Cmp(big.NewRat(40, 1)) != 0 {
		t.Errorf("1.5e3 - 1.46e3 holds %s after a sum, want 40", mid.Rat().RatString())
	}
	dsCheck(t, "0 - (1.5e3 - 1.46e3)", Decimal{}.Sub(mid).String(), "0e2")

	dsCheck(t, "(1.0 - 1.0) * 3.0", dec("1.0").Sub(dec("1.0")).Mul(dec("3.0")).String(), "0.0")
	dsCheck(t, "(1.00 - 1.00) * 3.00", dec("1.00").Sub(dec("1.00")).Mul(dec("3.00")).String(), "0.00")

	// "10.0" tiene dos cifras: las del valor exacto, 9.95.
	sum := dec("4.5").Add(dec("5.45"))
	dsCheck(t, "(4.5 + 5.45) * 1", sum.Mul(dec("1")).String(), "10")
	quo, err := sum.Div(dec("1"))
	if err != nil {
		t.Fatal(err)
	}
	dsCheck(t, "(4.5 + 5.45) / 1", quo.String(), "10")
	conv, err := c.ConvertDecimal(sum, "m", "m")
	if err != nil {
		t.Fatal(err)
	}
	dsCheck(t, "(4.5 + 5.45) m to m", conv.String(), "10")

	// Redondear antes a 20 lugares daría "0.1".
	dsCheck(t, "0.0 + 0.0499999999999999999999999",
		dec("0.0").Add(dec("0.0499999999999999999999999")).String(), "0.0")
}

// Las cifras declaradas no pasan de 2^30. Ningún texto largo se pide aquí: los
// lugares se comprueban antes de escribir.
func TestDecimalSumFiguresLimit(t *testing.T) {
	const limit = 1 << 30
	c, err := NewComparator()
	if err != nil {
		t.Fatal(err)
	}
	// Si Add escribiera el texto, los casos siguientes pedirían 1 GB: se comprueba
	// antes con una precisión chica.
	small, nine := NewDecimal(big.NewRat(1, 1), 1<<17), dsParse(t, "9")
	if _, bytes := worstCaseAllocs(func() string { small.Add(nine); return "" }); bytes >= 8<<10 {
		t.Fatalf("a sum with 2^17 figures allocates %d bytes, want under 8 KiB", bytes)
	}
	one := dsParse(t, "1.0")
	for _, n := range []int{math.MaxInt, math.MaxInt - 1, limit, limit - 1} {
		if got, want := NewDecimal(big.NewRat(1, 1), n).SignificantFigures(), min(n, limit); got != want {
			t.Fatalf("NewDecimal(1, %d) declares %d figures, want %d", n, got, want)
		}
		sum := NewDecimal(big.NewRat(1, 100), n).Add(one)
		if p := sum.decimalPlaces(); p != 1 {
			t.Fatalf("NewDecimal(1/100, %d) + 1.0 has %d places, want 1", n, p)
		}
		dsCheck(t, "NewDecimal(1/100, n) + 1.0", sum.String(), "1.0")
	}

	// Un cero exacto guarda todos sus lugares, pero sus cifras tienen el límite.
	d := NewDecimal(big.NewRat(1, 100), limit)
	if zero := d.Sub(d); zero.decimalPlaces() != limit+1 || zero.SignificantFigures() != limit {
		t.Fatalf("the zero has %d places and %d figures, want %d and %d",
			zero.decimalPlaces(), zero.SignificantFigures(), limit+1, limit)
	}
	// 1/1000 con 2^30 + 1 lugares tiene dos cifras menos que lugares.
	if got := d.Sub(NewDecimal(big.NewRat(9, 1000), 0)).SignificantFigures(); got != limit-1 {
		t.Fatalf("1/100 - 9/1000 declares %d figures, want %d", got, limit-1)
	}
	// La cuenta no se desborda en 32 bits, por arriba ni por abajo.
	if got := figuresForPlaces(big.NewRat(10, 1), math.MaxInt32); got != limit {
		t.Fatalf("MaxInt32 places of 10 are %d figures, want %d", got, limit)
	}
	if got := figuresForPlaces(big.NewRat(1, 100), math.MinInt32); got != 1 {
		t.Fatalf("MinInt32 places of 1/100 are %d figures, want 1", got)
	}

	sum := NewDecimal(big.NewRat(1, 1), limit).Add(nine)
	if got := sum.SignificantFigures(); got != limit {
		t.Fatalf("NewDecimal(1, 2^30) + 9 declares %d figures, want %d", got, limit)
	}
	conv, err := c.ConvertDecimal(sum, "m", "m")
	if err != nil {
		t.Fatal(err)
	}
	if got := conv.SignificantFigures(); got != limit {
		t.Fatalf("converted sum declares %d figures, want %d", got, limit)
	}
}

func TestDecimalSumSignsAndUnits(t *testing.T) {
	neg := dsParse(t, "-1.5e3").Add(dsParse(t, "0"))
	dsCheck(t, "-1.5e3 + 0", neg.String(), "-1.5e3")
	dsCheck(t, "-1.5e3 + 0, written again", neg.String(), "-1.5e3")
	if neg.Rat().Cmp(big.NewRat(-1500, 1)) != 0 {
		t.Errorf("-1.5e3 + 0 holds %s after writing it", neg.Rat().RatString())
	}
	dsCheck(t, "Decimal{} - 1.0", Decimal{}.Sub(dsParse(t, "1.0")).String(), "-1.0")
	dsCheck(t, "1.5e3 + 49.99999999999999999",
		dsParse(t, "1.5e3").Add(dsParse(t, "49.99999999999999999")).String(), "1.5e3")
	dsCheck(t, "(9.9 + 0.1) * 1",
		dsParse(t, "9.9").Add(dsParse(t, "0.1")).Mul(dsParse(t, "1")).String(), "10.0")
}

// Plan 033 §4: un cero escrito con exponente pesa los decimales que muestra.
func TestDecimalSumZeroWithExponent(t *testing.T) {
	dsCheck(t, "0.0e3 + 12.3", dsParse(t, "0.0e3").Add(dsParse(t, "12.3")).String(), "12.3")
	dsCheck(t, "0.0e3 + 12.34", dsParse(t, "0.0e3").Add(dsParse(t, "12.34")).String(), "12.3")
	dsCheck(t, "0.00e-3 + 1.234567", dsParse(t, "0.00e-3").Add(dsParse(t, "1.234567")).String(), "1.23")
}

// Un cero exacto, o un resto mucho menor que la resolución, se escribe sin
// elevar diez a la resolución. No es paralela: MemStats es global.
func TestDecimalSumCoarseZeroCost(t *testing.T) {
	big1 := dsParse(t, "1.0e100000")
	zero := big1.Sub(big1)
	// El mayor resto que se escribe sin la potencia: 2^99997.
	edge := NewDecimal(new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), 99997)), 0)
	for _, c := range []struct {
		name string
		d    Decimal
	}{
		{"1.0e100000 - 1.0e100000", zero},
		{"1.0e100000 - 1.0e100000 + 2^99997", zero.Add(edge)},
		{"1.0e100000 - 1.0e100000 + 1", zero.Add(dsParse(t, "1"))},
		{"1.0e100000 - 1.0e100000 + 1.0e-100000", zero.Add(dsParse(t, "1.0e-100000"))},
	} {
		var got string
		_, bytes := worstCaseAllocs(func() string {
			got = c.d.String()
			return got
		})
		dsCheck(t, c.name, got, "0e99999")
		if bytes >= 8<<10 {
			t.Errorf("writing %s allocates %d bytes, want under 8 KiB", c.name, bytes)
		}
	}
}
