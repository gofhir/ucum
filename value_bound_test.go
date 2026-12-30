package ucum_test

import (
	"errors"
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 024: ErrValueTooLarge en la API pública. Los esperados de cada caso salen
// de la regla del plan (la cota es una suma sobre los símbolos; el valor del
// llamador, bits(num)+bits(den) contra MaxInputBits) y de sumas escritas a
// mano en el comentario del caso, no de correr el código.

func pow2(k int) *big.Int { return new(big.Int).Lsh(big.NewInt(1), uint(k)) }

// ratOfSize arma los racionales de los bordes de MaxInputBits = 16384:
// tamaño = bits(num) + bits(den), con 1 para el den de un entero.
func inputEdges() (pass, fail []*big.Rat, names map[*big.Rat]string) {
	names = map[*big.Rat]string{}
	mk := func(name string, r *big.Rat) *big.Rat { names[r] = name; return r }
	pass = []*big.Rat{
		mk("2^16382 (16383+1)", new(big.Rat).SetInt(pow2(16382))),
		mk("2^8191/(2^8192-1) (8192+8192)", new(big.Rat).SetFrac(pow2(8191), new(big.Int).Sub(pow2(8192), big.NewInt(1)))),
		mk("-2^16382", new(big.Rat).SetInt(new(big.Int).Neg(pow2(16382)))),
		mk("1/3", big.NewRat(1, 3)),
		mk("0", new(big.Rat)),
	}
	fail = []*big.Rat{
		mk("2^16383 (16384+1)", new(big.Rat).SetInt(pow2(16383))),
		mk("-2^16383", new(big.Rat).SetInt(new(big.Int).Neg(pow2(16383)))),
		mk("1/2^16383 (1+16384)", new(big.Rat).SetFrac(big.NewInt(1), pow2(16383))),
		mk("(2^8192+1)/2^8192 (8193+8193)", new(big.Rat).SetFrac(new(big.Int).Add(pow2(8192), big.NewInt(1)), pow2(8192))),
	}
	return pass, fail, names
}

func exactService(t testing.TB) ucum.ExactService {
	t.Helper()
	svc, err := ucum.NewExact()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func notWrapped(t *testing.T, what string, err error) {
	t.Helper()
	var ce *ucum.ConversionError
	var ve *ucum.ValidationError
	if errors.As(err, &ce) || errors.As(err, &ve) {
		t.Errorf("%s: %v is a ConversionError or ValidationError; the value check names the function, as ErrNilValue", what, err)
	}
}

// §0a.7: los bordes del valor de quien llama, en ConvertRat y CanonicalRat.
func TestInputEdgeConvertRatCanonicalRat(t *testing.T) {
	svc := exactService(t)
	pass, fail, names := inputEdges()
	for _, v := range pass {
		got, err := svc.ConvertRat(v, "m", "m")
		if err != nil || got.Cmp(v) != 0 {
			t.Errorf("ConvertRat(%s, m, m) = %v, %v, want the same value", names[v], got, err)
		}
		p, err := svc.CanonicalRat(v, "m")
		if err != nil || p.Value.Cmp(v) != 0 || p.Code != "m" {
			t.Errorf("CanonicalRat(%s, m) = %v, %v, want the same value in m", names[v], p, err)
		}
	}
	for _, v := range fail {
		_, err := svc.ConvertRat(v, "m", "m")
		if !errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("ConvertRat(%s) error = %v, want ErrValueTooLarge", names[v], err)
		}
		notWrapped(t, "ConvertRat "+names[v], err)
		if err != nil && !strings.Contains(err.Error(), "ConvertRat") {
			t.Errorf("ConvertRat error %q does not name the function", err)
		}
		_, err = svc.CanonicalRat(v, "m")
		if !errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("CanonicalRat(%s) error = %v, want ErrValueTooLarge", names[v], err)
		}
		notWrapped(t, "CanonicalRat "+names[v], err)
		if err != nil && !strings.Contains(err.Error(), "CanonicalRat") {
			t.Errorf("CanonicalRat error %q does not name the function", err)
		}
	}
}

// §0a.7: un valor de MaxInputBits bits con un código cuya cota sumada pasa de
// MaxValueBits convierte: los dos topes no se suman.
func TestInputAtTheLimitWithALargeCode(t *testing.T) {
	svc := exactService(t)
	v := new(big.Rat).SetInt(pow2(16382)) // 16 384 bits.
	// «Ym1000» tiene cota 1000·(81+2) = 83 000 y «Ym500» 41 500: 12 copias y
	// una de 500 suman 1 037 500, bajo MaxValueBits = 1 048 576. Sumados con el
	// valor, 1 037 500 + 16 384 = 1 053 884 pasarían del tope: es la cota
	// compartida que el plan quitó (0a.1). Convierte.
	code := strings.TrimSuffix(strings.Repeat("Ym1000.", 12), ".") + ".Ym500"
	if _, err := svc.CanonicalRat(v, code); errors.Is(err, ucum.ErrValueTooLarge) {
		t.Fatalf("CanonicalRat(2^16382, %q) = %v, want the two bounds apart", code, err)
	}
	if sum := 12*83000 + 500*83 + 16384; sum <= ucum.MaxValueBits {
		t.Fatalf("the sum %d does not pass MaxValueBits: the case proves nothing", sum)
	}
}

// §0a.9: la precedencia. Un valor de 16 385 bits con un código inválido, con
// m/[zero] y con [pH] da ErrValueTooLarge: el valor se chequea justo después de nil.
func TestInputPrecedence(t *testing.T) {
	svc := nfLoad(t).exact
	big1 := new(big.Rat).SetInt(pow2(16383)) // 16 385 bits.
	cases := []struct{ name, from, to string }{
		{"invalid code", "m/", "m"},
		{"invalid second code", "m", "m/"},
		{"division by zero", "m/[zero]", "m"},
		{"zero destination", "m", "m/[zero]"},
		{"logarithmic destination", "1", "[pH]"},
		{"logarithmic source", "[pH]", "1"},
		{"not comparable", "m", "s"},
		{"unknown unit", "xyz", "m"},
	}
	for _, c := range cases {
		if _, err := svc.ConvertRat(big1, c.from, c.to); !errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("ConvertRat(%s: %q -> %q) error = %v, want ErrValueTooLarge", c.name, c.from, c.to, err)
		}
		if _, err := svc.CanonicalRat(big1, c.from); !errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("CanonicalRat(%s: %q) error = %v, want ErrValueTooLarge", c.name, c.from, err)
		}
	}
	// El chequeo de nil sigue primero.
	if _, err := svc.ConvertRat(nil, "m/", "m"); !errors.Is(err, ucum.ErrNilValue) {
		t.Errorf("ConvertRat(nil) error = %v, want ErrNilValue", err)
	}
	// Sin el valor grande, cada código da su error de siempre.
	small := big.NewRat(1, 1)
	if _, err := svc.ConvertRat(small, "m/[zero]", "m"); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("ConvertRat(1, m/[zero], m) error = %v, want ErrDivisionByZero", err)
	}
	if _, err := svc.CanonicalRat(small, "[pH]"); !errors.Is(err, ucum.ErrNotRational) {
		t.Errorf("CanonicalRat(1, [pH]) error = %v, want ErrNotRational", err)
	}
}

// §5.2: los rechazos, con errors.Is, en cada entrada pública que expande;
// Validate y Analyze los aceptan.
//
// La cota, con los tamaños del XML: «'1000» es 1000·(2 + la cota del minuto de
// arco) = 460 000 (medida con la fórmula del plan: el valor 1/60 de deg y su
// definición), así que dos suman 920 000 y caben, y tres, 1 380 000, no.
// «Ym1000» son 1000·(81+2) = 83 000 y 146 copias, 12 118 000. «'1000/'1000.'1000»
// es la suma de las tres, aunque reduzca a «'1000». «'40» es 18 400, y 200
// símbolos, 3 680 000. «[pi]1000» es 430 000 y cinco, 2 150 000.
func TestRejectedCodesInEveryEntry(t *testing.T) {
	svc := exactService(t)
	codes := map[string]string{
		"three arc-minutes":      "'1000.'1000.'1000",
		"Ym1000 x146":            strings.TrimSuffix(strings.Repeat("Ym1000.", 146), "."),
		"canceling chain":        "'1000/'1000.'1000",
		"alternating long chain": strings.TrimSuffix(strings.Repeat("'40/'-40.", 100), "."),
		"pi chain":               "[pi]1000.[pi]1000.[pi]1000.[pi]1000.[pi]1000",
	}
	one := big.NewRat(1, 1)
	for name, code := range codes {
		if len(code) > ucum.MaxCodeLength {
			t.Fatalf("%s: %d bytes, over MaxCodeLength", name, len(code))
		}
		if err := svc.Validate(code); err != nil {
			t.Errorf("%s: Validate = %v, want none (Validate does not expand)", name, err)
		}
		if _, err := svc.Analyze(code); err != nil {
			t.Errorf("%s: Analyze = %v, want none", name, err)
		}
		is := func(api string, err error) {
			t.Helper()
			if !errors.Is(err, ucum.ErrValueTooLarge) {
				t.Errorf("%s: %s error = %v, want ErrValueTooLarge", name, api, err)
			}
		}
		_, err := svc.Canonical(1, code)
		is("Canonical", err)
		_, err = svc.CanonicalRat(one, code)
		is("CanonicalRat", err)
		_, err = svc.Convert(1, code, code)
		is("Convert (both)", err)
		_, err = svc.Convert(1, "1", code)
		is("Convert (to)", err)
		_, err = svc.Convert(1, code, "1")
		is("Convert (from)", err)
		_, err = svc.ConvertRat(one, code, "1")
		is("ConvertRat (from)", err)
		_, err = svc.ConvertRat(one, "1", code)
		is("ConvertRat (to)", err)
		_, err = svc.ConversionFactor(code, "1")
		is("ConversionFactor (from)", err)
		_, err = svc.ConversionFactor("1", code)
		is("ConversionFactor (to)", err)
		_, err = svc.IsComparable(code, "1")
		is("IsComparable (first)", err)
		_, err = svc.IsComparable("1", code)
		is("IsComparable (second)", err)
		_, err = svc.Multiply(ucum.Pair{Value: 1, Code: code}, ucum.Pair{Value: 1, Code: "1"})
		is("Multiply (first)", err)
		_, err = svc.Divide(ucum.Pair{Value: 1, Code: "1"}, ucum.Pair{Value: 1, Code: code})
		is("Divide (second)", err)
		is("ValidateInProperty", svc.ValidateInProperty(code, "length"))
		// Es el error de un código: en un ValidationError o un ConversionError.
		var ve *ucum.ValidationError
		if _, err := svc.Canonical(1, code); !errors.As(err, &ve) {
			t.Errorf("%s: Canonical error %v is not a ValidationError", name, err)
		}
		var ce *ucum.ConversionError
		if _, err := svc.Convert(1, "1", code); !errors.As(err, &ce) {
			t.Errorf("%s: Convert error %v is not a ConversionError", name, err)
		}
	}
}

// §3.2: cada lado de un par se acota por separado: «YLmb1000» y «yLmb1000» caben
// cada uno y también juntos, aunque su suma pase del tope.
func TestEachSideOfAPairIsBoundedAlone(t *testing.T) {
	svc := exactService(t)
	for _, c := range [][2]string{{"YLmb1000", "yLmb1000"}, {"Ym1000.Ym1000", "ym-1000.ym1000.Ym1000"}} {
		if _, err := svc.ConversionFactor(c[0], c[1]); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("ConversionFactor(%q, %q) = %v: each side fits alone", c[0], c[1], err)
		}
	}
}

// §3.2: el orden. Un código inválido en el otro lado gana, y ErrNotLinear de
// ConversionFactor se decide antes del tope.
func TestRejectedCodeOrder(t *testing.T) {
	svc := nfLoad(t).exact
	big3 := "'1000.'1000.'1000"
	if _, err := svc.Convert(1, big3, "m/"); err == nil || errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("Convert(big, m/) = %v, want the syntax error of the second code", err)
	}
	if _, err := svc.ConversionFactor("Cel", big3); !errors.Is(err, ucum.ErrNotLinear) {
		t.Errorf("ConversionFactor(Cel, big) = %v, want ErrNotLinear first", err)
	}
	if _, err := svc.ConversionFactor(big3, "Cel"); !errors.Is(err, ucum.ErrNotLinear) {
		t.Errorf("ConversionFactor(big, Cel) = %v, want ErrNotLinear first", err)
	}
	// El primero se expande antes que el segundo: gana su tope.
	two := "Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000.Ym1000"
	if _, err := svc.Convert(1, big3, "m/[zero]"); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("Convert(big, m/[zero]) = %v, want the bound of the first code", err)
	}
	if _, err := svc.IsComparable(two, big3); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("IsComparable(14 Ym1000 = 1.16M, big) = %v, want ErrValueTooLarge", err)
	}
}

// §0a.7, §5.9: las escalas de temperatura con valores de MaxInputBits bits, con
// y sin prefijo, dan lo que la fórmula de UCUM §22: x = f_s^-1(α x'), con
// Cel: K = x' + 273.15; degF: K = (x' + 459.67)·5/9; degRe: K = x'·5/4 + 273.15
// (218.52·5/4 = 273.15). El esperado se calcula aquí con big.Rat.
func TestTemperatureWithValuesAtTheInputLimit(t *testing.T) {
	svc := exactService(t)
	rng := rand.New(rand.NewSource(24))
	randomInt := func(bits int) *big.Rat {
		n := new(big.Int).Rand(rng, pow2(bits-2))
		n.Add(n, pow2(bits-2)) // en [2^(b-2), 2^(b-1)): b-1 bits.
		return new(big.Rat).SetInt(n)
	}
	randomFrac := func() *big.Rat {
		n := new(big.Int).Rand(rng, pow2(8190))
		d := new(big.Int).Rand(rng, pow2(8190))
		n.Add(n, pow2(8190))
		d.Add(d, pow2(8190)).Lsh(d, 1).Add(d, big.NewInt(1))
		return new(big.Rat).SetFrac(n, d) // cada parte unas 8 192 bits.
	}
	rat := func(s string) *big.Rat { r, _ := new(big.Rat).SetString(s); return r }
	type scale struct {
		code string
		to   func(x *big.Rat) *big.Rat // kelvin de x en esa escala, con α = 1.
	}
	scales := []scale{
		{"Cel", func(x *big.Rat) *big.Rat { return new(big.Rat).Add(x, rat("273.15")) }},
		{"[degF]", func(x *big.Rat) *big.Rat {
			return new(big.Rat).Mul(new(big.Rat).Add(x, rat("459.67")), big.NewRat(5, 9))
		}},
		{"[degRe]", func(x *big.Rat) *big.Rat {
			return new(big.Rat).Add(new(big.Rat).Mul(x, big.NewRat(5, 4)), rat("273.15"))
		}},
	}
	values := []*big.Rat{randomInt(16384 - 1), randomFrac(), new(big.Rat).SetInt(pow2(16382))}
	for _, sc := range scales {
		for _, prefix := range []string{"", "m", "k"} {
			alpha := map[string]*big.Rat{"": big.NewRat(1, 1), "m": big.NewRat(1, 1000), "k": big.NewRat(1000, 1)}[prefix]
			code := prefix + sc.code
			if prefix != "" && sc.code != "Cel" {
				continue // solo Cel es métrica.
			}
			for _, v := range values {
				want := sc.to(new(big.Rat).Mul(v, alpha))
				p, err := svc.CanonicalRat(v, code)
				if err != nil || p.Value.Cmp(want) != 0 || p.Code != "K" {
					t.Errorf("CanonicalRat(%d-bit value, %s): %v, %v; the value differs from %s", v.Num().BitLen()+v.Denom().BitLen(), code, p.Code, err, sc.code)
				}
				back, err := svc.ConvertRat(v, code, "K")
				if err != nil || back.Cmp(want) != 0 {
					t.Errorf("ConvertRat(%s -> K): %v, want the formula's value", code, err)
				}
			}
		}
	}
}

// §5.7: ConvertRat y CanonicalRat con valores del llamador de miles de bits a
// MaxInputBits contra la aritmética de big.Rat. Las razones son las de las
// definiciones, escritos a mano: g/L a mg/dL es ×100 (1 mg/dL = 0.001 g/0.1 L),
// [in_i] a cm es ×2.54 = 127/50, mol a umol es ×10^6, y min a s es ×60.
func TestLargeValuesMatchBigRat(t *testing.T) {
	svc := exactService(t)
	rng := rand.New(rand.NewSource(7))
	cases := []struct {
		from, to string
		factor   *big.Rat
	}{
		{"g/L", "mg/dL", big.NewRat(100, 1)},
		{"[in_i]", "cm", big.NewRat(127, 50)},
		{"mol", "umol", big.NewRat(1000000, 1)},
		{"min", "s", big.NewRat(60, 1)},
		{"cm", "[in_i]", big.NewRat(50, 127)},
	}
	for _, bits := range []int{2000, 5000, 9000, 16384 - 2} {
		for _, c := range cases {
			n := new(big.Int).Rand(rng, pow2(bits/2))
			d := new(big.Int).Rand(rng, pow2(bits/2-2))
			d.Add(d, big.NewInt(1))
			v := new(big.Rat).SetFrac(n, d)
			if rng.Intn(2) == 0 {
				v.Neg(v)
			}
			want := new(big.Rat).Mul(v, c.factor)
			got, err := svc.ConvertRat(v, c.from, c.to)
			if err != nil || got.Cmp(want) != 0 {
				t.Errorf("ConvertRat(%d bits, %s -> %s): wrong result (%v)", bits, c.from, c.to, err)
			}
			// Un entero del mismo tamaño, que es la otra forma.
			iv := new(big.Rat).SetInt(new(big.Int).Rand(rng, pow2(bits)))
			wantI := new(big.Rat).Mul(iv, c.factor)
			if got, err := svc.ConvertRat(iv, c.from, c.to); err != nil || got.Cmp(wantI) != 0 {
				t.Errorf("ConvertRat(%d-bit integer, %s -> %s): wrong result (%v)", bits, c.from, c.to, err)
			}
		}
	}
	// CanonicalRat: mol es 6.0221367e23 de nada, g/L en g.m-3 ×1000... el factor
	// es el de ConversionFactor a la unidad base: 1 L = 1/1000 m3, así que g/L es
	// ×1000 g/m3.
	v := new(big.Rat).SetFrac(new(big.Int).Rand(rng, pow2(8000)), big.NewInt(7))
	p, err := svc.CanonicalRat(v, "g/L")
	if want := new(big.Rat).Mul(v, big.NewRat(1000, 1)); err != nil || p.Value.Cmp(want) != 0 || p.Code != "g.m-3" {
		t.Errorf("CanonicalRat(g/L) = %v, %v, want x1000 g.m-3", p, err)
	}
}

// 0a.4 / README: New con el XML oficial carga (la cota de [pi] cabe).
func TestNewLoadsTheOfficialDefinitions(t *testing.T) {
	if _, err := ucum.New(); err != nil {
		t.Fatalf("New: %v", err)
	}
}

// Las constantes del plan (§0a.1): una cota de código de 2^20 bits y un tope del
// valor de 2^14.
func TestBoundConstants(t *testing.T) {
	if ucum.MaxValueBits != 1<<20 || ucum.MaxInputBits != 1<<14 {
		t.Errorf("MaxValueBits = %d, MaxInputBits = %d, want 1<<20 and 1<<14", ucum.MaxValueBits, ucum.MaxInputBits)
	}
	if ucum.ErrValueTooLarge == nil || errors.Is(ucum.ErrValueTooLarge, ucum.ErrNilValue) {
		t.Error("ErrValueTooLarge must be its own sentinel")
	}
}
