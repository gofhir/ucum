package ucum_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 027: una definición es un código (UCUM §29 ■2 y §30 ■2) y se lee con sus
// reglas. Que dentro de ella una escala especial sea una diferencia, como en un
// término, es la convención de esta librería (plan 027 §3), no texto de §22; de
// §22 salen que el prefijo es el factor α de la escala (■4) y que una unidad
// especial no participa en operaciones algebraicas (■1). Los valores esperados
// salen a mano de las tablas.

const (
	sdNotLinear = "is not on a linear scale"
	sdExponent  = "cannot carry an exponent"
)

// sdUnit es una unidad común propia, métrica, de la propiedad property.
func sdUnit(code, property, value, unit string) string {
	return fmt.Sprintf(`<unit Code=%q CODE=%q isMetric="yes"><name>x</name><property>%s</property><value Unit=%q UNIT=%q value=%q/></unit>`,
		code, strings.ToUpper(code), property, unit, strings.ToUpper(unit), value)
}

// sdRootCause es el texto del error más interno.
func sdRootCause(err error) string {
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	return err.Error()
}

// sdRejected comprueba que code da un error que contiene want, por la API de
// float64 y por la exacta.
func sdRejected(t *testing.T, svc ucum.Service, ex ucum.ExactService, code, want string) {
	t.Helper()
	if got, err := svc.Canonical(1, code); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("Canonical(1, %s) = %v, %v, want an error with %q", code, got, err, want)
	}
	if got, err := ex.CanonicalRat(scRat(t, "1"), code); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("CanonicalRat(1, %s) = %v, %v, want an error with %q", code, got, err, want)
	}
}

// Plan 027 §1 y §6, sobre unidades propias. Cada caso usa un servicio nuevo con
// solo las unidades que necesita: la memoria es por texto, y en uno compartido
// un caso anterior deja expandido «mCel» y esconde el defecto de otro.
func TestSpecialInDefinitionValues(t *testing.T) {
	milli := sdUnit("[g]", "probe", "3", "mCel")
	// §21 ■3 con u = 3 mCel = 0.003 K: 1 en la escala es (1 + 273.15) · 0.003 K,
	// y con prefijo m, (0.001 + 273.15) · 0.003 K (§22 ■4).
	scale := scScale("[a]", "Cel", "3", "mCel")
	for _, c := range []struct{ name, extra, code, canon, want string }{
		// §22 ■4: α = 0.001 sobre una diferencia de 1 K.
		{"milli", sdUnit("[v]", "probe", "3", "mCel"), "[v]", "K", "0.003"},
		{"milli per second", sdUnit("[v]", "probe", "3", "mCel/s"), "[v]", "K.s-1", "0.003"},
		{"parentheses", sdUnit("[v]", "probe", "1", "(mCel)"), "[v]", "K", "0.001"},
		{"fraction", sdUnit("[v]", "probe", "1.5", "mCel"), "[v]", "K", "0.0015"},
		// Cel es cel(1 K) (tabla 4, §30) y [degF] degf(5 K/9) (§43).
		{"plain", sdUnit("[v]", "probe", "1", "Cel"), "[v]", "K", "1"},
		{"fahrenheit", sdUnit("[v]", "probe", "1", "[degF]"), "[v]", "K", "5/9"},
		{"denominator", sdUnit("[v]", "probe", "1", "J/Cel"), "[v]", "K-1.g.m2.s-2", "1000"},
		{"chain of definitions", milli + sdUnit("[h]", "probe", "2", "[g]"), "[h]", "K", "0.006"},
		{"own prefix", milli, "k[g]", "K", "3"},
		{"reference", scale, "[a]", "K", "0.82245"},
		{"prefixed reference", scale, "m[a]", "K", "0.819453"},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, ex := scService(t, c.extra)
			scBothWays(t, svc, ex, c.code, c.canon, c.want)
		})
	}
}

// §21 ■3 con una referencia logarítmica: 0 en lg(3 mCel) es 10^0 · 0.003 K. La
// API exacta no admite escalas logarítmicas.
func TestSpecialInALogarithmicReference(t *testing.T) {
	svc, _ := scService(t, scScale("[l]", "lg", "3", "mCel"))
	got, err := svc.Canonical(0, "[l]")
	if err != nil || got.Code != "K" || !scClose(got.Value, 0.003) {
		t.Errorf("Canonical(0, [l]) = %v, %v, want 0.003 K", got, err)
	}
	back, err := svc.Convert(0.003, "K", "[l]")
	if err != nil || !scClose(back, 0) {
		t.Errorf("Convert(0.003, K, [l]) = %v, %v, want 0", back, err)
	}
}

// Lo que no tiene sentido como diferencia es un error.
func TestSpecialInDefinitionRejected(t *testing.T) {
	cases := []struct{ value, unit, want string }{
		{"3", "dB", sdNotLinear},
		{"3", "m.B", sdNotLinear},
		{"1", "[pH]", sdNotLinear},
		{"1", "Cel2", sdExponent},
		{"2", "Cel0", sdExponent},
	}
	extra := ""
	for i, c := range cases {
		extra += sdUnit(fmt.Sprintf("[r%d]", i), "probe", c.value, c.unit)
	}
	// La referencia de otra escala también es una definición.
	extra += scScale("[a]", "Cel", "1", "dB")
	svc, ex := scService(t, extra)
	for i, c := range cases {
		sdRejected(t, svc, ex, fmt.Sprintf("[r%d]", i), c.want)
	}
	sdRejected(t, svc, ex, "[a]", sdNotLinear)
}

// Las 21 escalas especiales de las tablas de UCUM, con las métricas marcadas.
// Solo Cel (tabla 4, §30), [degF] y [degRe] (§43) son lineales, y valen como
// diferencia 1 K, 5/9 K y 5/4 K.
var sdScales = []struct {
	code   string
	metric bool
	kelvin string // vacío: la escala no es lineal
}{
	{"Cel", true, "1"},
	{"[degF]", false, "5/9"},
	{"[degRe]", false, "5/4"},
	{"[p'diop]", false, ""},
	{"%[slope]", false, ""},
	{"[hp'_X]", false, ""},
	{"[hp'_C]", false, ""},
	{"[hp'_M]", false, ""},
	{"[hp'_Q]", false, ""},
	{"[pH]", false, ""},
	{"Np", true, ""},
	{"B", true, ""},
	{"B[SPL]", true, ""},
	{"B[V]", true, ""},
	{"B[mV]", true, ""},
	{"B[uV]", true, ""},
	{"B[10.nV]", true, ""},
	{"B[W]", true, ""},
	{"B[kW]", true, ""},
	{"[m/s2/Hz^(1/2)]", false, ""},
	{"bit_s", false, ""},
}

// Lo que da 1 U como definición, escrito a mano. El test metamórfico compara dos
// caminos que terminan en la misma función y no vería un defecto común.
func TestSpecialInDefinitionPerScale(t *testing.T) {
	exponents := []string{"0", "-1", "2"}
	extra := ""
	for i, s := range sdScales {
		extra += sdUnit(fmt.Sprintf("[s%d]", i), "probe", "1", s.code)
		for j, e := range exponents {
			extra += sdUnit(fmt.Sprintf("[e%d_%d]", i, j), "probe", "1", s.code+e)
		}
	}
	svc, ex := scService(t, extra)
	for i, s := range sdScales {
		t.Run(s.code, func(t *testing.T) {
			code := fmt.Sprintf("[s%d]", i)
			if s.kelvin == "" {
				sdRejected(t, svc, ex, code, sdNotLinear)
			} else {
				scBothWays(t, svc, ex, code, "K", s.kelvin)
			}
			for j := range exponents {
				sdRejected(t, svc, ex, fmt.Sprintf("[e%d_%d]", i, j), sdExponent)
			}
		})
	}
}

// Plan 027 §3: una unidad definida como V U, con V entero, vale lo mismo que el
// código V.(U), o da el mismo error de fondo.
func TestSpecialInDefinitionMatchesCode(t *testing.T) {
	forms := []string{"%s", "(%s)", "%s/s", "J/%s", "m.%s", "%s2", "%s-1", "%s0"}
	texts := make([]string, 0, 4*len(forms)*len(sdScales))
	for _, s := range sdScales {
		prefixes := []string{""}
		if s.metric {
			prefixes = []string{"", "m", "d", "k"}
		}
		for _, p := range prefixes {
			for _, f := range forms {
				texts = append(texts, fmt.Sprintf(f, p+s.code))
			}
		}
	}
	extra := ""
	for i, text := range texts {
		extra += sdUnit(fmt.Sprintf("[m%d]", i), "probe", "3", text)
	}
	xml := dagOfficialXML(t, extra)
	sensitive := dagService(t, xml)
	insensitive, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	written := dagExact(t, sensitive)
	for _, own := range []struct {
		name string
		ex   ucum.ExactService
		fold func(string) string
	}{
		{"case-sensitive", written, func(s string) string { return s }},
		{"case-insensitive", dagExact(t, insensitive), strings.ToUpper},
	} {
		var values []string
		for i, text := range texts {
			code := "3.(" + text + ")"
			want, werr := written.CanonicalRat(scRat(t, "1"), code)
			got, gerr := own.ex.CanonicalRat(scRat(t, "1"), own.fold(fmt.Sprintf("[m%d]", i)))
			switch {
			case (werr == nil) != (gerr == nil):
				t.Errorf("%s, 3 %s: the definition gives %v, %v, the code gives %v, %v", own.name, text, got, gerr, want, werr)
			case werr != nil:
				if sdRootCause(werr) != sdRootCause(gerr) {
					t.Errorf("%s, 3 %s: the definition fails with %q, the code with %q", own.name, text, sdRootCause(gerr), sdRootCause(werr))
				}
			default:
				values = append(values, text)
				if got.Code != want.Code || got.Value.Cmp(want.Value) != 0 {
					t.Errorf("%s, 3 %s: the definition gives %s %s, the code %s %s",
						own.name, text, got.Value.RatString(), got.Code, want.Value.RatString(), want.Code)
				}
			}
		}
		// Cel con sus tres prefijos, [degF] y [degRe], en las cinco formas
		// sin exponente: que los errores no sean todo lo que se compara.
		if len(values) != 30 || !slices.Contains(values, "J/mCel") {
			t.Errorf("%s: %d definitions have a value, want 30: %v", own.name, len(values), values)
		}
	}
}

// Una unidad que no se expande no cuenta para su propiedad.
func TestSpecialInDefinitionProperties(t *testing.T) {
	svc, _ := scService(t, sdUnit("[f]", "ff", "3", "dB")+sdUnit("[g]", "gg", "3", "mCel"))
	for _, code := range []string{"m/m", "[f]"} {
		if err := svc.ValidateInProperty(code, "ff"); err == nil {
			t.Errorf("ValidateInProperty(%s, ff) = nil, want an error", code)
		}
	}
	for _, code := range []string{"K.s/s", "[g]"} {
		if err := svc.ValidateInProperty(code, "gg"); err != nil {
			t.Errorf("ValidateInProperty(%s, gg) = %v", code, err)
		}
	}
}

// El mensaje no nombra un tipo interno.
func TestNonLinearScaleMessage(t *testing.T) {
	svc, _ := scService(t, "")
	_, err := svc.Canonical(1, "B/s")
	want := `special unit "B" is not on a linear scale, so it cannot appear in an algebraic term`
	if err == nil || sdRootCause(err) != want {
		t.Errorf("Canonical(1, B/s): %v, want %q", err, want)
	}
}

// El prefijo de una escala dentro de una definición cuenta contra la cota: 1e8192
// cien veces son unos 2.7 millones de bits.
func TestSpecialPrefixInDefinitionCountsAgainstTheBound(t *testing.T) {
	svc, ex := scService(t, prefixXML("O", "1e8192")+scUnit("[q]", "1", "OCel"))
	if got, err := svc.Canonical(1, "[q]100"); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("Canonical(1, [q]100) = %v, %v, want ErrValueTooLarge", got, err)
	}
	if _, err := ex.CanonicalRat(scRat(t, "1"), "[q]100"); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("CanonicalRat(1, [q]100): %v, want ErrValueTooLarge", err)
	}
}

// «mCel» como definición es una diferencia de 0.001 K, y como código un punto de
// la escala, 0.001 + 273.15 K (§22 ■4): ninguno lee la memoria del otro.
func TestSpecialDefinitionAndCodeInEitherOrder(t *testing.T) {
	want := map[string]string{"[x]": "0.003", "mCel": "273.151"}
	for _, order := range [][]string{{"[x]", "mCel"}, {"mCel", "[x]"}} {
		_, ex := scService(t, scUnit("[x]", "3", "mCel"))
		for _, code := range order {
			got, err := ex.CanonicalRat(scRat(t, "1"), code)
			if err != nil || got.Code != "K" || got.Value.Cmp(scRat(t, want[code])) != 0 {
				t.Errorf("order %v: CanonicalRat(1, %s) = %v, %v, want %s K", order, code, got, err, want[code])
			}
		}
	}
}

// La expansión de solo unidades también rechaza el exponente: la propiedad no
// tiene ninguna unidad que se expanda.
func TestSpecialExponentInAProperty(t *testing.T) {
	svc, _ := scService(t, sdUnit("[f]", "ff", "1", "Cel2"))
	if err := svc.ValidateInProperty("K.K", "ff"); err == nil {
		t.Error("ValidateInProperty(K.K, ff) = nil, want an error")
	}
}

// Un prefijo propio de valor 0 en un divisor divide por cero, como en un código.
func TestSpecialZeroPrefixInDefinition(t *testing.T) {
	svc, ex := scService(t, prefixXML("O", "0")+scUnit("[z]", "1", "/OCel"))
	if got, err := svc.Canonical(1, "[z]"); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("Canonical(1, [z]) = %v, %v, want ErrDivisionByZero", got, err)
	}
	if _, err := ex.CanonicalRat(scRat(t, "1"), "[z]"); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("CanonicalRat(1, [z]): %v, want ErrDivisionByZero", err)
	}
}

// La expansión de solo unidades lee el prefijo 0: la única unidad de la
// propiedad divide por cero y no cuenta. Con un prefijo distinto de 0 sí cuenta,
// así que el compuesto tiene la forma que ella mide.
func TestSpecialZeroPrefixInAProperty(t *testing.T) {
	for value, measures := range map[string]bool{"0": false, "1e-3": true} {
		svc, _ := scService(t, prefixXML("O", value)+sdUnit("[f]", "ff", "1", "/OCel"))
		if err := svc.ValidateInProperty("/K", "ff"); (err == nil) != measures {
			t.Errorf("prefix %s: ValidateInProperty(/K, ff) = %v", value, err)
		}
	}
}

// Con prefijo propio 0 la diferencia vale 0 y conserva su dimensión, y una
// escala no lineal sigue siendo un error.
func TestSpecialZeroPrefixKeepsTheDimension(t *testing.T) {
	svc, ex := scService(t, prefixXML("O", "0")+scUnit("[z]", "3", "OCel"))
	if got, err := svc.Canonical(1, "[z]"); err != nil || got != (ucum.Pair{Value: 0, Code: "K"}) {
		t.Errorf("Canonical(1, [z]) = %v, %v, want 0 K", got, err)
	}
	got, err := ex.CanonicalRat(scRat(t, "1"), "[z]")
	if err != nil || got.Code != "K" || got.Value.Sign() != 0 {
		t.Errorf("CanonicalRat(1, [z]) = %v, %v, want 0 K", got, err)
	}
	svc, ex = scService(t, prefixXML("O", "0")+scUnit("[y]", "3", "OB"))
	sdRejected(t, svc, ex, "[y]", sdNotLinear)
}

// §22 ■4: α = -2 sobre una diferencia de 1 K, tres veces: -6 K.
func TestSpecialNegativePrefixInDefinition(t *testing.T) {
	svc, ex := scService(t, prefixXML("O", "-2")+scUnit("[n]", "3", "OCel"))
	scBothWays(t, svc, ex, "[n]", "K", "-6")
}

// El error nombra la unidad como se escribe en el vocabulario sensible, en los
// dos servicios.
func TestSpecialInDefinitionErrorNamesTheCode(t *testing.T) {
	xml := dagOfficialXML(t, scUnit("[v]", "1", "[pH]"))
	insensitive, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	want := `special unit "[pH]" is not on a linear scale, so it cannot appear in an algebraic term`
	for _, c := range []struct {
		svc  ucum.Service
		code string
	}{{dagService(t, xml), "[v]"}, {insensitive, "[V]"}} {
		if _, err := c.svc.Canonical(1, c.code); err == nil || sdRootCause(err) != want {
			t.Errorf("Canonical(1, %s): %v, want %q", c.code, err, want)
		}
		if _, err := dagExact(t, c.svc).CanonicalRat(scRat(t, "1"), c.code); err == nil || sdRootCause(err) != want {
			t.Errorf("CanonicalRat(1, %s): %v, want %q", c.code, err, want)
		}
	}
}
