package fhir

import (
	"errors"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/ucum/v4"
)

// Plan 031: con precisión ilimitada, String conserva el valor. FHIR `decimal`:
// «Implementations SHALL handle decimal values in ways that preserve and respect
// the precision of the value as represented for presentation purposes».
//
// Los esperados salen de la aritmética a mano o de oraclePlain, una división
// entera (cociente y resto) que no usa FloatString, FloatPrec ni String. Se
// compara el texto completo.

// decimalValuePow10 guarda las potencias chicas, armadas una sola vez.
var decimalValuePow10 = func() []*big.Int {
	p := make([]*big.Int, 201)
	p[0] = big.NewInt(1)
	for i := 1; i < len(p); i++ {
		p[i] = new(big.Int).Mul(p[i-1], big.NewInt(10))
	}
	return p
}()

func pow10Int(k int) *big.Int {
	if k < len(decimalValuePow10) {
		return decimalValuePow10[k]
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil)
}

// oraclePlain writes r rounded to the given places, with halves away from zero,
// by one integer division of the scaled numerator.
func oraclePlain(r *big.Rat, places int) string {
	den := r.Denom()
	num := new(big.Int).Abs(r.Num())
	q, rem := num.Mul(num, pow10Int(places)).QuoRem(num, den, new(big.Int))
	if rem.Lsh(rem, 1).Cmp(den) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	s := q.String()
	if pad := places + 1 - len(s); pad > 0 {
		s = strings.Repeat("0", pad) + s
	}
	if places > 0 {
		s = s[:len(s)-places] + "." + s[len(s)-places:]
	}
	if r.Sign() < 0 && q.Sign() != 0 {
		s = "-" + s
	}
	return s
}

// oracleString is the expected text of a value with unlimited precision. A value
// terminates when its reduced divisor has no prime factor other than 2 and 5,
// and it then takes as many places as the larger of the two powers.
func oracleString(r *big.Rat) string {
	rest := new(big.Int).Set(r.Denom())
	places := 0
	for _, p := range []*big.Int{big.NewInt(2), big.NewInt(5)} {
		n := 0
		for {
			q, m := new(big.Int).QuoRem(rest, p, new(big.Int))
			if m.Sign() != 0 {
				break
			}
			rest, n = q, n+1
		}
		places = max(places, n)
	}
	if rest.Cmp(big.NewInt(1)) == 0 {
		return oraclePlain(r, places)
	}
	places = 20
	// Un lugar más por cada cero entre el punto y el primer dígito, bajo 0.1.
	a := new(big.Int).Abs(r.Num())
	for a.Mul(a, big.NewInt(10)); a.Cmp(r.Denom()) < 0; a.Mul(a, big.NewInt(10)) {
		places++
	}
	return strings.TrimRight(strings.TrimRight(oraclePlain(r, places), "0"), ".")
}

// fhirDecimalText is the FHIR R4 expression for decimal, without the exponent,
// which a value with unlimited precision never carries.
var fhirDecimalText = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?$`)

func checkDecimalText(t *testing.T, name string, d Decimal, want string) {
	t.Helper()
	if d.SignificantFigures() != 0 {
		t.Fatalf("%s: precision = %d, want unlimited", name, d.SignificantFigures())
	}
	before := d.Rat()
	got := d.String()
	if got != want {
		t.Fatalf("%s: String() = %q, want %q", name, got, want)
	}
	if after := d.Rat(); after.Cmp(before) != 0 {
		t.Fatalf("%s: String() changed the value to %s", name, after.RatString())
	}
	if !fhirDecimalText.MatchString(got) {
		t.Fatalf("%s: %q is not a FHIR decimal", name, got)
	}
}

func parseDecimalValue(t *testing.T, s string) Decimal {
	t.Helper()
	d, err := ParseDecimal(s)
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return d
}

func TestDecimalValueReportedCases(t *testing.T) {
	c, err := NewComparator()
	if err != nil {
		t.Fatal(err)
	}
	zeros := func(n int) string { return strings.Repeat("0", n) }
	for _, sign := range []string{"", "-"} {
		d, err := c.ConvertDecimal(parseDecimalValue(t, sign+"1"), "nm3", "m3")
		if err != nil {
			t.Fatal(err)
		}
		checkDecimalText(t, sign+"1 nm3", d, sign+"0."+zeros(26)+"1")
		checkDecimalText(t, sign+"6e-21", parseDecimalValue(t, sign+"6e-21"), sign+"0."+zeros(20)+"6")
		sum := parseDecimalValue(t, sign+"5").Add(parseDecimalValue(t, sign+"1e-25"))
		checkDecimalText(t, sign+"5 + 1e-25", sum, sign+"5."+zeros(24)+"1")
	}
}

func TestDecimalValueTerminating(t *testing.T) {
	twos, fives := []*big.Int{big.NewInt(1)}, []*big.Int{big.NewInt(1)}
	for i := 1; i <= 40; i++ {
		twos = append(twos, new(big.Int).Lsh(twos[i-1], 1))
		fives = append(fives, new(big.Int).Mul(fives[i-1], big.NewInt(5)))
	}
	numerators := []*big.Int{
		big.NewInt(1), big.NewInt(3), big.NewInt(1234567), pow10Int(25),
		new(big.Int).Add(pow10Int(30), big.NewInt(7)),
	}
	for a := range twos {
		for b := range fives {
			den := new(big.Int).Mul(twos[a], fives[b])
			for _, n := range numerators {
				v := new(big.Rat).SetFrac(n, den)
				for range 2 {
					v.Neg(v)
					d := NewDecimal(v, 0)
					want := oracleString(v)
					if got := d.String(); got != want || !fhirDecimalText.MatchString(got) {
						t.Fatalf("%s: String() = %q, want %q", v.RatString(), got, want)
					}
					if back, ok := new(big.Rat).SetString(want); !ok || back.Cmp(v) != 0 {
						t.Fatalf("%s: %q reads back as another value", v.RatString(), want)
					}
				}
			}
		}
	}
}

func TestDecimalValueHugeAndTiny(t *testing.T) {
	v := new(big.Rat).Add(refPow10(40), refPow10(-40))
	want := "1" + strings.Repeat("0", 40) + "." + strings.Repeat("0", 39) + "1"
	checkDecimalText(t, "10^40 + 10^-40", NewDecimal(v, 0), want)
	checkDecimalText(t, "-(10^40 + 10^-40)", NewDecimal(v.Neg(v), 0), "-"+want)
	if back := parseDecimalValue(t, "-"+want).Rat(); back.Cmp(v) != 0 {
		t.Fatalf("reread %s", back.RatString())
	}
}

// thirdOf returns 1/(3·10^k).
func thirdOf(k int) *big.Rat {
	return new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Mul(big.NewInt(3), pow10Int(k)))
}

func TestDecimalValueNonTerminating(t *testing.T) {
	zeros := func(n int) string { return strings.Repeat("0", n) }
	threes := strings.Repeat("3", 20)
	tenth, one, ten := big.NewRat(1, 10), big.NewRat(1, 1), big.NewRat(10, 1)
	add := func(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }
	sub := func(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }
	// m está a media unidad del lugar 20: redondear dos veces lo sube.
	m := add(one, new(big.Rat).Mul(big.NewRat(5, 1), refPow10(-21)))
	cases := []struct {
		name string
		v    *big.Rat
		want string
	}{
		{"1/3", big.NewRat(1, 3), "0." + threes},
		{"2/3", big.NewRat(2, 3), "0." + strings.Repeat("6", 19) + "7"},
		{"1/30", big.NewRat(1, 30), "0.0" + threes},
		{"100/3", big.NewRat(100, 3), "33." + threes},
		{"1/11", big.NewRat(1, 11), "0.090909090909090909091"},
		{"1/(3e30)", thirdOf(30), "0." + zeros(30) + threes},
		{"5 + 1/(3e45)", add(big.NewRat(5, 1), thirdOf(45)), "5"},
		{"1/(3e70)", thirdOf(70), "0." + zeros(70) + threes},
		// Más chico que el menor float64.
		{"1/(3e400)", thirdOf(400), "0." + zeros(400) + threes},
		// El redondeo sube a una cifra con más de 20 lugares escritos.
		{"0.01 - 1/(3e40)", sub(big.NewRat(1, 100), thirdOf(40)), "0.01"},
		{"0.1 + 1/(3e19)", add(tenth, thirdOf(19)), "0.1" + zeros(18) + "3"},
		{"0.1 - 1/(3e19)", sub(tenth, thirdOf(19)), "0.0" + strings.Repeat("9", 18) + "67"},
		{"1 + 1/(3e19)", add(one, thirdOf(19)), "1." + zeros(19) + "3"},
		{"1 - 1/(3e19)", sub(one, thirdOf(19)), "0." + strings.Repeat("9", 19) + "7"},
		{"10 + 1/(3e19)", add(ten, thirdOf(19)), "10." + zeros(19) + "3"},
		{"10 - 1/(3e19)", sub(ten, thirdOf(19)), "9." + strings.Repeat("9", 19) + "7"},
		{"0.1 + 1/(3e45)", add(tenth, thirdOf(45)), "0.1"},
		{"0.1 - 1/(3e45)", sub(tenth, thirdOf(45)), "0.1"},
		{"1 + 1/(3e45)", add(one, thirdOf(45)), "1"},
		{"1 - 1/(3e45)", sub(one, thirdOf(45)), "1"},
		{"10 + 1/(3e45)", add(ten, thirdOf(45)), "10"},
		{"10 - 1/(3e45)", sub(ten, thirdOf(45)), "10"},
		{"m", m, "1." + zeros(20) + "5"},
		{"m + 1/(3e50)", add(m, thirdOf(50)), "1." + zeros(19) + "1"},
		{"m - 1/(3e50)", sub(m, thirdOf(50)), "1"},
	}
	for _, x := range cases {
		checkDecimalText(t, x.name, NewDecimal(x.v, 0), x.want)
		checkDecimalText(t, "-("+x.name+")", NewDecimal(new(big.Rat).Neg(x.v), 0), "-"+x.want)
		if got := oracleString(x.v); got != x.want {
			t.Fatalf("%s: oracle = %q, hand value %q", x.name, got, x.want)
		}
	}
}

func TestDecimalValueCommonUnits(t *testing.T) {
	c, err := NewComparator()
	if err != nil {
		t.Fatal(err)
	}
	// Los códigos cuya conversión no tiene forma racional.
	want := []string{
		"%[slope]", "B", "B[SPL]", "B[V]", "B[W]", "B[kW]", "B[mV]", "B[uV]",
		"Np", "[p'diop]", "[pH]", "bit_s", "dB",
	}
	inputs := []Decimal{parseDecimalValue(t, "1"), parseDecimalValue(t, "5")}
	var notRational []string
	converted := 0
	codes := CommonCodes()
	for _, code := range codes {
		canonical, err := c.svc.CanonicalRat(big.NewRat(1, 1), code)
		if errors.Is(err, ucum.ErrNotRational) {
			notRational = append(notRational, code)
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		for _, in := range inputs {
			d, err := c.ConvertDecimal(in, code, canonical.Code)
			if err != nil {
				t.Fatalf("%s to %s: %v", code, canonical.Code, err)
			}
			checkDecimalText(t, code, d, oracleString(d.Rat()))
		}
		converted++
	}
	if !slices.Equal(notRational, want) {
		t.Errorf("not rational: %q, want %q", notRational, want)
	}
	if converted != 827 {
		t.Errorf("converted %d of %d codes, want 827", converted, len(codes))
	}
}

// El cero se escribe sin signo ni decimales, y un entero no paga la búsqueda de
// lugares: basta con escribir su numerador.
func TestDecimalValueIntegers(t *testing.T) {
	checkDecimalText(t, "zero", NewDecimal(new(big.Rat), 0), "0")
	checkDecimalText(t, "zero value", Decimal{}, "0")
	checkDecimalText(t, "-10^30", NewDecimal(new(big.Rat).Neg(refPow10(30)), 0), "-1"+strings.Repeat("0", 30))

	v := big.NewRat(42, 1)
	d := NewDecimal(v, 0)
	// El texto sale de la función: si no, el compilador ahorra su copia.
	var text string
	want := testing.AllocsPerRun(100, func() { text = v.Num().String() })
	got := testing.AllocsPerRun(100, func() { text = d.String() })
	if text != "42" {
		t.Errorf("String() = %q, want 42", text)
	}
	if got > want {
		t.Errorf("String() of an integer allocates %v times, want at most %v", got, want)
	}
}

func FuzzDecimalValueString(f *testing.F) {
	f.Add(int64(1), int64(3), int16(70))
	f.Add(int64(-7), int64(1<<40), int16(-30))
	f.Add(int64(5), int64(7), int16(0))
	f.Add(int64(1000000000000000000), int64(3), int16(38))
	f.Fuzz(func(t *testing.T, num, den int64, scale int16) {
		if den == 0 {
			return
		}
		k := int(scale % 101)
		v := big.NewRat(num, den)
		if k > 0 {
			v.Quo(v, new(big.Rat).SetInt(pow10Int(k)))
		} else {
			v.Mul(v, new(big.Rat).SetInt(pow10Int(-k)))
		}
		checkDecimalText(t, v.RatString(), NewDecimal(v, 0), oracleString(v))
	})
}

// El tope de 10 s solo distingue un costo cuadrático por dígito.
func TestDecimalValueMillionPlaces(t *testing.T) {
	const places, limit = 1_000_000, 10 * time.Second
	v := new(big.Rat).SetFrac(big.NewInt(1), pow10Int(places))
	start := time.Now()
	got := NewDecimal(v, 0).String()
	if d := time.Since(start); d > limit {
		t.Fatalf("10^-%d took %v", places, d)
	}
	if want := "0." + strings.Repeat("0", places-1) + "1"; got != want {
		t.Fatalf("10^-%d: %d bytes, want %d", places, len(got), len(want))
	}
	if back := parseDecimalValue(t, got).Rat(); back.Cmp(v) != 0 {
		t.Fatalf("10^-%d reads back as another value", places)
	}

	// 1 + 1/(3·5^999999): no termina y redondea a un entero.
	den := new(big.Int).Exp(big.NewInt(5), big.NewInt(places-1), nil)
	den.Mul(den, big.NewInt(3))
	v.SetFrac(new(big.Int).Add(den, big.NewInt(1)), den)
	start = time.Now()
	got = NewDecimal(v, 0).String()
	if d := time.Since(start); d > limit {
		t.Fatalf("1 + 1/(3·5^%d) took %v", places-1, d)
	}
	if got != "1" {
		t.Fatalf("1 + 1/(3·5^%d): %d bytes, want %q", places-1, len(got), "1")
	}
}
