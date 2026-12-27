package engine

import (
	"math"
	"math/big"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

// Plan 025 §3.2 y §6: las tres rutas que redondean sin reducir, medidas en
// bytes por la función de producción de cada una: (qa/qb)^500, con
// qa = 2^2000+7 y qb = 2^2000+11, que redondea a 1.

// nearlyEqualPowers es un servicio con los prefijos qa y qb, y además las
// unidades de extra.
func nearlyEqualPowers(t *testing.T, extra string) *Service {
	t.Helper()
	big1 := func(k int64) string {
		return new(big.Int).Add(new(big.Int).Lsh(big.NewInt(1), 2000), big.NewInt(k)).String()
	}
	return boundService(t, `<prefix Code="qa" CODE="QA"><name>x</name><value value="`+big1(7)+`"/></prefix>`+
		`<prefix Code="qb" CODE="QB"><name>x</name><value value="`+big1(11)+`"/></prefix>`+extra)
}

// roundsWithoutReducing mide lo que asigna round, que tiene que dar 1. Toma el
// menor de cinco: el ruido de los sync.Pool de math/big solo suma. Con -race
// no hay presupuesto de bytes.
func roundsWithoutReducing(t *testing.T, maxBytes uint64, round func() (float64, error)) {
	t.Helper()
	n := uint64(math.MaxUint64)
	for range 5 {
		var got float64
		var err error
		// Dos GC vacían esos pool: sin eso lo asignado depende de lo que haya
		// quedado de antes.
		runtime.GC()
		runtime.GC()
		n = min(n, allocatedBy(func() { got, err = round() }))
		if err != nil || got != 1 {
			t.Fatalf("rounding = %v, %v, want 1", got, err)
		}
	}
	t.Logf("rounding allocates %d bytes", n)
	if n > maxBytes && !raceEnabled {
		t.Errorf("rounding allocates %d bytes, want at most %d", n, maxBytes)
	}
}

// Convert, entero. [pa] y [pb] son esas dos potencias como unidades definidas,
// cuya forma canónica queda en la memoria de las definiciones: lo que asigna
// cada llamada es casi solo el redondeo.
func TestConvertRoundingDoesNotReduce(t *testing.T) {
	s := nearlyEqualPowers(t, `<unit Code="[pa]" CODE="[PA]" isMetric="no"><name>x</name><property>probe</property><value Unit="qam500" UNIT="QAM500" value="1"/></unit>`+
		`<unit Code="[pb]" CODE="[PB]" isMetric="no"><name>x</name><property>probe</property><value Unit="qbm500" UNIT="QBM500" value="1"/></unit>`)
	// Con un solo procesador y sin GC durante la medida, los sync.Pool de
	// math/big quedan calientes y lo que asigna cada llamada es fijo: el menor de
	// cinco deja fuera la primera, que los llena.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	runtime.GC()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	n := uint64(math.MaxUint64)
	for range 5 {
		var got float64
		var err error
		n = min(n, allocatedBy(func() { got, err = s.Convert(1, "[pa]", "[pb]") }))
		if err != nil || got != 1 {
			t.Fatalf("Convert(1, [pa], [pb]) = %v, %v, want 1", got, err)
		}
	}
	t.Logf("Convert allocates %d bytes", n)
	// Sin reducir son 1.44 MB; por convertRatCore, que reduce, 2.75 MB.
	if n > 2<<20 && !raceEnabled {
		t.Errorf("Convert allocates %d bytes, want at most %d", n, 2<<20)
	}
}

// El camino canónico de Multiply y Divide, el de una unidad arbitraria: se mide
// cada operación entera por combine, ya analizados los códigos. Lo que asigna la
// expansión es lo mismo reduzca o no.
func TestCanonicalRoundingDoesNotReduce(t *testing.T) {
	s := nearlyEqualPowers(t, "")
	v1 := Pair{Value: 1, Code: "qam500"}
	for _, c := range []struct {
		name, code, want string
		op               func(Pair, Pair) (Pair, error)
	}{
		{"Divide", "qbm500.[iU]", "[iU]-1", s.Divide},
		{"Multiply", "qbm-500.[iU]", "[iU]", s.Multiply},
	} {
		t.Run(c.name, func(t *testing.T) {
			round := func() (float64, error) {
				got, err := c.op(v1, Pair{Value: 1, Code: c.code})
				if err == nil && got.Code != c.want {
					t.Errorf("%s = %v, want the canonical unit %s", c.name, got, c.want)
				}
				return got.Value, err
			}
			if _, err := round(); err != nil {
				t.Fatal(err)
			}
			roundsWithoutReducing(t, 5<<20, round)
		})
	}
}

// factorResult, el de un código compuesto que se lee distinto, con las formas
// canónicas de los operandos ya hechas y un código de factor 1.
func TestReadBackRoundingDoesNotReduce(t *testing.T) {
	s := nearlyEqualPowers(t, "")
	p, _, err := s.canonicalPairParts("qam500", "qbm500")
	if err != nil {
		t.Fatal(err)
	}
	one, err := s.parseDefinition("1")
	if err != nil {
		t.Fatal(err)
	}
	raw := big.NewRat(1, 1)
	roundsWithoutReducing(t, 7<<19, func() (float64, error) {
		q := s.factorResult(one, raw, p.can1, p.can2, true, "1")
		if q == nil {
			t.Fatal("factorResult rejects the code 1")
		}
		return roundQuotient(q)
	})
}

// El código compuesto que se lee distinto, por Multiply: dos prefijos propios
// con el mismo Code y distinto CODE, así que «zxm500» solo puede nombrar uno. El
// valor de un operando escrito con el otro sale de factorResult,
// (qa/qb)^500 o su inverso, que redondea a 1.
func TestReadBackProductDoesNotReduce(t *testing.T) {
	prefix := func(ci string, k int64) string {
		v := new(big.Int).Add(new(big.Int).Lsh(big.NewInt(1), 2000), big.NewInt(k))
		return `<prefix Code="zx" CODE="` + ci + `"><name>x</name><value value="` + v.String() + `"/></prefix>`
	}
	s, err := New(strings.NewReader(boundXML(t, prefix("QA", 7)+prefix("QB", 11))), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"QAM500", "QBM500"} {
		multiply := func() (float64, error) {
			got, err := s.Multiply(Pair{Value: 1, Code: code}, Pair{Value: 1, Code: "1"})
			if err == nil && got.Code != "zxm500" {
				t.Errorf("Multiply(%s, 1) = %v, want the composed code zxm500", code, got)
			}
			return got.Value, err
		}
		if _, err := multiply(); err != nil {
			t.Fatal(err)
		}
		roundsWithoutReducing(t, 5<<20, multiply)
	}
}
