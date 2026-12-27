// Command costcodes times, through the public API, the codes and values of the
// exit criterion of plan 024 (docs/plans/024-value-bound.md, §4): valid codes
// near the bound of MaxValueBits, values of MaxInputBits bits, and the codes
// above the bound. It uses only the exported API, so the same file runs on a
// copy of main to give the column before the plan.
//
// Each case declares what it expects: the ones that have to convert do, and end
// in under a second; the others give ErrValueTooLarge in milliseconds. A case
// that does not do what it declares, or an expected conversion that takes a
// second or more, makes the command exit with status 1. The last line is the
// worst case.
//
// Each case gets a fresh service, so no cache is shared between repetitions;
// building the service is not timed. Three repetitions, median and range.
//
// The cases of plan 025 (docs/plans/025-unreduced-quotient.md, §5.1) use custom
// XML, whose loading is timed with them. Each has a budget of its own, half a
// second, and checks the value it gets in every repetition.
//
// Usage:
//
//	go run ./tools/costcodes
package main

import (
	"errors"
	"fmt"
	"math/big"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gofhir/ucum/v4"
)

// reps es el número de repeticiones de cada caso.
const reps = 3

// budget es el tiempo máximo de un caso que tiene que convertir (§4).
const budget = time.Second

// rejectBudget es el de uno que se rechaza: milisegundos. Con margen para una
// máquina cargada.
const rejectBudget = 500 * time.Millisecond

type costCase struct {
	name string
	// tooLarge dice que el caso espera ErrValueTooLarge; si no, espera un
	// resultado (o un error de otra clase que no sea el tope, que se acepta
	// porque la forma pide solo que termine, como un valor fuera de rango; la
	// salida lo dice con "error" y el texto).
	tooLarge bool
	// limit distinto de 0 dice que el caso no admite error alguno, ni siquiera
	// el de un valor que no es el esperado, y que termina bajo limit.
	limit time.Duration
	run   func(ucum.ExactService) error
}

var one = big.NewRat(1, 1)

func canonicalRat(v *big.Rat, code string, tooLarge bool) costCase {
	return costCase{name: fmt.Sprintf("CanonicalRat(%d bits, %s)", bits(v), short(code)), tooLarge: tooLarge, run: func(s ucum.ExactService) error {
		_, err := s.CanonicalRat(v, code)
		return err
	}}
}

func convertRat(v *big.Rat, from, to string, tooLarge bool) costCase {
	return costCase{name: fmt.Sprintf("ConvertRat(%d bits, %s -> %s)", bits(v), short(from), short(to)), tooLarge: tooLarge, run: func(s ucum.ExactService) error {
		_, err := s.ConvertRat(v, from, to)
		return err
	}}
}

// convert es Convert con float64: en los casos de esta herramienta siempre da un
// resultado o un error de rango, nunca el tope.
func convert(from, to string) costCase {
	return costCase{name: fmt.Sprintf("Convert(1, %s -> %s)", short(from), short(to)), run: func(s ucum.ExactService) error {
		_, err := s.Convert(1, from, to)
		return err
	}}
}

func factor(from, to string, tooLarge bool) costCase {
	return costCase{name: fmt.Sprintf("ConversionFactor(%s, %s)", short(from), short(to)), tooLarge: tooLarge, run: func(s ucum.ExactService) error {
		_, err := s.ConversionFactor(from, to)
		return err
	}}
}

func product(div bool, a, b string, tooLarge bool) costCase {
	op := "Multiply"
	if div {
		op = "Divide"
	}
	return costCase{name: fmt.Sprintf("%s(0 %s, 0 %s)", op, short(a), short(b)), tooLarge: tooLarge, run: func(s ucum.ExactService) error {
		pa, pb := ucum.Pair{Value: 1, Code: a}, ucum.Pair{Value: 1, Code: b}
		var err error
		if div {
			_, err = s.Divide(pa, pb)
		} else {
			_, err = s.Multiply(pa, pb)
		}
		return err
	}}
}

func short(code string) string {
	if len(code) <= 40 {
		return code
	}
	return fmt.Sprintf("%.30s…(%d bytes)", code, len(code))
}

func bits(r *big.Rat) int { return r.Num().BitLen() + r.Denom().BitLen() }

func rep(unit string, n int) string {
	return strings.TrimSuffix(strings.Repeat(unit+".", n), ".")
}

func pow2(k int) *big.Int { return new(big.Int).Lsh(big.NewInt(1), uint(k)) }

// inputs son los valores que llenan MaxInputBits (16 384 bits): un entero y una
// fracción de partes balanceadas.
func inputs() (integer, fraction *big.Rat) {
	integer = new(big.Rat).SetInt(new(big.Int).Sub(pow2(16382), big.NewInt(12345)))
	fraction = new(big.Rat).SetFrac(new(big.Int).Sub(pow2(8191), big.NewInt(3)), new(big.Int).Sub(pow2(8192), big.NewInt(1)))
	return integer, fraction
}

func ym(n int) string { return rep("Ym1000", n) }

func cases() []costCase {
	integer, fraction := inputs()
	values := []*big.Rat{integer, fraction}
	return slices.Concat(casesOfCodes(), casesOfPairs(), casesOfSmallFactors(integer, fraction),
		casesOfValues(values), casesOfScales(values), casesOfProducts(), casesOfCustomXML(),
		casesOfLargeQuotients())
}

// casesOfCodes: una unidad, cadenas, y lo que pasa del tope.
func casesOfCodes() []costCase {
	return []costCase{
		canonicalRat(one, "'1000", false),
		canonicalRat(one, rep("'1000", 2), false),
		canonicalRat(one, rep("'1000", 3), true),
		canonicalRat(one, "'1000/'1000.'1000", true),
		canonicalRat(one, "Gb1000", false),
		canonicalRat(one, ym(12), false),
		canonicalRat(one, ym(13), true),
		canonicalRat(one, ym(146), true),
		canonicalRat(one, rep("'40/'-40", 100), true),
		canonicalRat(one, rep("'20", 5)+"/"+rep("'20", 5), false),
		canonicalRat(one, "[pi]1000.[pi]1000.[pi]1000.[pi]1000.[pi]1000", true),
		canonicalRat(one, "[pi]200.[pi]200.[pi]200.[pi]200.[pi]200", false),
		canonicalRat(one, "10*-9999", false),
		canonicalRat(one, rep("10*1000", 10), false),
		canonicalRat(one, rep("10*1000", 100), false),
		convert("W.'1000.rad-1000", "B[W]"),
		convert("W.'100.rad-100", "B[W]"),
		convert(rep("'20", 4), "[pH]"),
		convert(rep("mol", 12)+"/L", "[pH]"),
		convert(ym(12), "B[W]"),
	}
}

// casesOfPairs: los dos lados de un par cerca del tope.
func casesOfPairs() []costCase {
	return []costCase{
		factor("YLmb1000", "yLmb1000", false),
		factor("y[mu_0]1000", "Y[mu_0]-1000", false),
		factor("y[mu_0]-1000", "[mu_0]-1000", false),
		factor(ym(12), ym(12), false),
		factor(ym(12), ym(13), true),
		factor(ym(13), ym(12), true),
	}
}

// casesOfSmallFactors: cadenas de números chicos sobre un valor cerca del tope.
func casesOfSmallFactors(integer, fraction *big.Rat) []costCase {
	return []costCase{
		convertRat(integer, "mol"+strings.Repeat(".mol/mol", 100), "mol", false),
		convertRat(integer, "mol"+strings.Repeat(".10*23/10*23", 70), "mol", false),
		convertRat(integer, rep("mol/mol", 40), "mol", false),
		convertRat(fraction, rep("mol/mol", 40), "mol", false),
		convertRat(integer, rep("10*23/10*23", 20), "1", false),
		convertRat(fraction, rep("10*23/10*23", 20), "1", false),
		convertRat(integer, rep("mol/mol", 60), rep("mol/mol", 60), false),
		convertRat(integer, rep("[pi]20", 5)+"/"+rep("[pi]20", 5), "1", false),
		convertRat(integer, rep("'12.''12.deg12.gon12", 8), rep("'12.''12.deg12.gon12", 8), false),
	}
}

// casesOfValues: un valor de MaxInputBits bits contra códigos cerca del tope,
// entero y fracción.
func casesOfValues(values []*big.Rat) []costCase {
	cs := make([]costCase, 0, 6*len(values))
	for _, v := range values {
		cs = append(cs,
			convertRat(v, "'1000.'1000", "''1000.''1000", false),
			convertRat(v, "[pi]1000.[pi]1000.[pi]440", "Ybit1000", true),
			convertRat(v, "'20.'20.'20.'20.'20", "''20.''20.''20.''20.''20", false),
			convertRat(v, "Ym1000", "ym-1000", false),
			canonicalRat(v, "Ym1000", false),
			canonicalRat(v, "y[mu_0]-1000", false),
		)
	}
	return cs
}

// casesOfScales: las escalas especiales, con y sin prefijo, y [pH].
func casesOfScales(values []*big.Rat) []costCase {
	cs := make([]costCase, 0, 13*len(values))
	for _, v := range values {
		for _, code := range []string{"Cel", "mCel", "[degF]", "[degRe]"} {
			cs = append(cs, canonicalRat(v, code, false), convertRat(v, code, "K", false), convertRat(v, "K", code, false))
		}
		cs = append(cs, canonicalRat(v, "[pH]", false))
	}
	return cs
}

// casesOfProducts: Multiply y Divide cerca del tope. Con los prefijos oficiales
// el compuesto no pasa de la suma de los operandos: 12 copias de cada lado
// suman 1.99 M, bajo 2·MaxValueBits.
func casesOfProducts() []costCase {
	return []costCase{
		product(false, "'1000.''1000", "deg1000.gon1000", false),
		product(false, "Ym500", "ym500", false),
		product(false, ym(8), ym(8), false),
		product(false, ym(12), ym(12), false),
		product(true, ym(12), ym(12), false),
		product(false, ym(13), "m", true),
		product(false, rep("'12.''12.deg12.gon12", 40), rep("'12.''12.deg12.gon12", 40), false),
		product(false, rep("[pi]20", 10), rep("[pi]20", 10), false),
		product(false, rep("mol/mol", 40), rep("mol/mol", 40), false),
		product(true, rep("10*23/10*23", 30), rep("10*23/10*23", 30), false),
	}
}

// casesOfCustomXML: New con un [pi] de MaxValueBits bits, y el compuesto de
// Multiply que pasa del doble (un prefijo q = 10^-9999 junta «m999» y «qm» en
// «qm1000», de 33 M bits).
func casesOfCustomXML() []costCase {
	return []costCase{
		customCase("New with a [pi] of MaxValueBits bits", false, piXML(ucum.MaxValueBits-2), func(ucum.Service) error { return nil }),
		customCase("New with a [pi] of MaxValueBits+1 bits", true, piXML(ucum.MaxValueBits-1), func(ucum.Service) error { return nil }),
		customCase("Multiply(0 m999, 0 qm) with q = 10^-9999", true, qXML(), func(s ucum.Service) error {
			_, err := s.Multiply(ucum.Pair{Code: "m999"}, ucum.Pair{Code: "qm"})
			return err
		}),
		customCase("Divide(0 m999, 0 /qm) with q = 10^-9999", true, qXML(), func(s ucum.Service) error {
			_, err := s.Divide(ucum.Pair{Code: "m999"}, ucum.Pair{Value: 1, Code: "/qm"})
			return err
		}),
	}
}

// customCase corre f sobre un servicio que carga xml. La carga entra en la
// medición (es lo que se mide en New), y el error de la carga es el del caso.
func customCase(name string, tooLarge bool, xml string, f func(ucum.Service) error) costCase {
	return costCase{name: name, tooLarge: tooLarge, run: func(ucum.ExactService) error {
		svc, err := ucum.NewFromReader(strings.NewReader(xml))
		if err != nil {
			return err
		}
		return f(svc)
	}}
}

// forms pasa por las unidades oficiales solas, con prefijo vacío, Y y y, y
// exponente ±1000: ninguna da el tope.
func forms(svc ucum.ExactService) (n int, worst time.Duration, worstCode string, bad []string) {
	for _, u := range officialUnits {
		for _, p := range []string{"", "Y", "y"} {
			for _, e := range []string{"1000", "-1000"} {
				code := p + u + e
				start := time.Now()
				_, err := svc.CanonicalRat(one, code)
				d := time.Since(start)
				n++
				if errors.Is(err, ucum.ErrValueTooLarge) {
					bad = append(bad, code)
				}
				if d > worst {
					worst, worstCode = d, code
				}
			}
		}
	}
	return n, worst, worstCode, bad
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

// measure corre un caso en reps servicios nuevos y devuelve sus tiempos
// ordenados y el último error.
func measure(c costCase) ([]time.Duration, error) {
	ds := make([]time.Duration, 0, reps)
	var err error
	for range reps {
		svc, serr := ucum.NewExact()
		if serr != nil {
			fail("%v", serr)
		}
		start := time.Now()
		err = c.run(svc)
		ds = append(ds, time.Since(start))
		// Con límite propio el valor se exige en cada repetición, no solo en la
		// última.
		if c.limit != 0 && err != nil {
			break
		}
	}
	slices.Sort(ds)
	return ds, err
}

// verdict compara lo que dio un caso con lo que declaró.
func verdict(c costCase, ds []time.Duration, err error) string {
	switch {
	case c.limit != 0 && err != nil:
		return "WANTED its value, got an error"
	case c.limit != 0 && ds[len(ds)-1] >= c.limit:
		return "OVER the budget of " + c.limit.String()
	case c.tooLarge && !errors.Is(err, ucum.ErrValueTooLarge):
		return fmt.Sprintf("WANTED ErrValueTooLarge, got %v", err)
	case !c.tooLarge && errors.Is(err, ucum.ErrValueTooLarge):
		return fmt.Sprintf("WANTED a result, got %v", err)
	case !c.tooLarge && ds[len(ds)-1] >= budget:
		return "OVER the budget of " + budget.String()
	case c.tooLarge && ds[len(ds)-1] >= rejectBudget:
		return "rejection OVER " + rejectBudget.String()
	}
	return "ok"
}

// errorNote es el error de un caso que se esperaba que terminara, acortado.
func errorNote(c costCase, err error) string {
	if c.tooLarge || err == nil {
		return ""
	}
	msg := err.Error()
	// Los mensajes citan el código entero; lo que dice la clase está al final.
	if len(msg) > 100 {
		msg = "…" + msg[len(msg)-100:]
	}
	return " (" + msg + ")"
}

func main() {
	var worst time.Duration
	var worstName string
	var problems []string
	for _, c := range cases() {
		ds, err := measure(c)
		status := verdict(c, ds, err)
		kind := "convert"
		switch {
		case c.tooLarge:
			kind = "reject "
		case err != nil:
			kind = "error  "
		}
		fmt.Printf("%-66s %s median %10v  range [%v, %v]  %s\n", c.name, kind, ds[len(ds)/2].Round(time.Microsecond),
			ds[0].Round(time.Microsecond), ds[len(ds)-1].Round(time.Microsecond), status+errorNote(c, err))
		if status != "ok" {
			problems = append(problems, c.name+": "+status)
		}
		if !c.tooLarge && ds[len(ds)-1] > worst {
			worst, worstName = ds[len(ds)-1], c.name
		}
	}
	svc, err := ucum.NewExact()
	if err != nil {
		fail("%v", err)
	}
	n, w, wc, bad := forms(svc)
	fmt.Printf("%d official forms (unit, prefix '', Y or y, exponent +-1000): worst %v (%s), %d over the bound\n",
		n, w.Round(time.Microsecond), wc, len(bad))
	if len(bad) > 0 {
		problems = append(problems, fmt.Sprintf("official forms over the bound: %v", bad))
	}
	if w > worst {
		worst, worstName = w, wc
	}
	fmt.Printf("worst case that converts: %v (%s)\n", worst.Round(time.Microsecond), worstName)
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, "PROBLEM:", p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}
