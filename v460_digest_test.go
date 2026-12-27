package ucum_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 025 §6: la huella de Multiply, Divide y Convert sobre 150 000 pares al
// azar, generada con v4.6.0 (commit 6fc0e81) y comprobada en arm64 y amd64. No
// redondear sin reducir no puede mover ni un bit, ni el código, ni el error.
//
// La lista no lleva escalas logarítmicas, trigonométricas ni de raíz: sus bits
// dependen de la arquitectura.
const v460Digest = "b9a233601e93552a9e3ea83ce25ffc5c4b0b19d66ccd678665f8f710264ebfc1"

// digestComparable son los pares de Convert que el generador arma comparables.
const digestComparable = 75271

// digestGroups son unidades oficiales agrupadas por dimensión, para que la
// mitad de los pares de Convert sean comparables. Todas son átomos: un exponente
// agregado a «m3» o a «m/s» cambiaría la dimensión.
var digestGroups = [][]string{
	{"m", "km", "Ym", "ym", "[in_i]"},
	{"g", "mg", "[lb_av]"},
	{"[g]", "u[g]"},
	{"deg", "'", "gon", "rad"},
	{"K", "Cel", "mCel", "[degF]", "[degRe]"},
	{"L", "dL", "[gal_us]"},
	{"Pa", "mm[Hg]"},
	{"%", "[pi]", "10*", "mol", "[ppm]"},
	{"[iU]", "k[iU]"},
	{"eV", "J"},
	{"[c]", "[kn_i]"},
}

var digestValues = []float64{0, 1, -1, 0.1, 1.5, -273.15, 1e308, 5e-324, 1e-300, 3.7e200, 1.0 / 3}

// digestSpecial son las escalas especiales de digestGroups, que no admiten
// exponente.
var digestSpecial = map[string]bool{"Cel": true, "mCel": true, "[degF]": true, "[degRe]": true}

// digestTerm es un código al azar y otro de la misma dimensión: los mismos
// grupos, exponentes y operador, con otra unidad de cada grupo.
func digestTerm(rng *rand.Rand) (code, like string) {
	n := 1
	if rng.Intn(4) != 0 {
		n += rng.Intn(3)
	}
	op := []string{".", "/"}[rng.Intn(2)]
	a, b := make([]string, n), make([]string, n)
	for i := range a {
		g := digestGroups[rng.Intn(len(digestGroups))]
		a[i], b[i] = g[rng.Intn(len(g))], g[rng.Intn(len(g))]
		if rng.Intn(3) == 0 && !digestSpecial[a[i]] && !digestSpecial[b[i]] {
			e := strconv.Itoa(rng.Intn(61) - 30)
			a[i] += e
			b[i] += e
		}
	}
	return strings.Join(a, op), strings.Join(b, op)
}

func TestMultiplyDivideConvertMatchV460(t *testing.T) {
	if testing.Short() || xsRace {
		t.Skip("150 000 pairs: skipped with -short and -race")
	}
	s, err := ucum.New()
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewSource(25))
	value := func() float64 { return digestValues[rng.Intn(len(digestValues))] }
	text := func(err error) string {
		if err == nil {
			return ""
		}
		return fmt.Sprintf("%T %v", err, err)
	}
	// Los pares se generan en orden, con un solo generador, y se calculan en
	// paralelo por tramos; la huella los lee otra vez en orden.
	const n, chunk = 150000, 1000
	type chunkResult struct {
		lines                                 bytes.Buffer
		products, conversions, meant, matched int
	}
	results := make([]chunkResult, n/chunk)
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for k := range results {
		type pair struct {
			v1, v2    ucum.Pair
			to        string
			likeFirst bool
		}
		pairs := make([]pair, chunk)
		for i := range pairs {
			c1, like := digestTerm(rng)
			c2, _ := digestTerm(rng)
			p := pair{v1: ucum.Pair{Value: value(), Code: c1}, v2: ucum.Pair{Value: value(), Code: c2}, to: c2}
			if rng.Intn(2) == 0 {
				p.to, p.likeFirst = like, true
			}
			pairs[i] = p
		}
		slots <- struct{}{}
		wg.Add(1)
		go func(r *chunkResult) {
			defer func() { <-slots; wg.Done() }()
			for _, p := range pairs {
				if p.likeFirst {
					r.meant++
					if ok, err := s.IsComparable(p.v1.Code, p.to); err == nil && ok {
						r.matched++
					}
				}
				m, e1 := s.Multiply(p.v1, p.v2)
				d, e2 := s.Divide(p.v1, p.v2)
				c, e3 := s.Convert(p.v1.Value, p.v1.Code, p.to)
				if e1 == nil {
					r.products++
				}
				if e3 == nil {
					r.conversions++
				}
				fmt.Fprintf(&r.lines, "%x %s %s|%x %s %s|%x %s\n", math.Float64bits(m.Value), m.Code, text(e1),
					math.Float64bits(d.Value), d.Code, text(e2), math.Float64bits(c), text(e3))
			}
		}(&results[k])
	}
	wg.Wait()
	h := sha256.New()
	var products, conversions, meant, matched int
	for k := range results {
		r := &results[k]
		h.Write(r.lines.Bytes())
		r.lines = bytes.Buffer{}
		products += r.products
		conversions += r.conversions
		meant += r.meant
		matched += r.matched
	}
	t.Logf("%d pairs: %d products and %d conversions without error, %d of %d comparable", n, products, conversions, matched, meant)
	// El número es el del generador: con los dos contadores en 0 también serían
	// iguales.
	if matched != meant || meant != digestComparable {
		t.Errorf("%d of the %d pairs meant to be comparable are, want %d of %d", matched, meant, digestComparable, digestComparable)
	}
	// Con casi todo en error la huella no diría nada de los valores.
	if products < n/3 || conversions < n/5 {
		t.Errorf("only %d products and %d conversions succeed", products, conversions)
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != v460Digest {
		t.Errorf("digest = %s, want the one of v4.6.0 %s", got, v460Digest)
	}
}
