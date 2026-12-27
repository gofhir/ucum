package ucum_test

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/ucum/v4"
)

// repeatTerm junta n copias de term con el punto.
func repeatTerm(term string, n int) string {
	return strings.TrimSuffix(strings.Repeat(term+".", n), ".")
}

// Plan 024, ronda 2 de la revisión: ratio() elevaba cada fusión de prefijos por
// separado y construía potencias de millones de bits que después se cancelaban
// (6 s con n=140). Con el exponente neto por prefijo las fusiones que se anulan
// no cuestan. Los valores salen de aritmética a mano: los prefijos y exponentes
// de cada operando se cancelan entre sí o contra los del otro (el segundo de
// "reproducer multiply" es ym por m^-140000: vale 10^-24 de m^-139999, no 1).
func TestProductRatioCancelingPrefixMerges(t *testing.T) {
	svc, err := ucum.New()
	if err != nil {
		t.Fatal(err)
	}
	pos := repeatTerm("m1000", 140) // m^140000.
	neg := repeatTerm("m-1000", 140)
	for _, c := range []struct {
		name   string
		c1, c2 string
		div    bool
		want   ucum.Pair
		// maxBytes es lo que puede asignar el caso, varias veces lo medido.
		maxBytes uint64
	}{
		// m^140000 · ym · m^-140000 = 1 ym.
		{"reproducer multiply", pos, "ym." + neg, false, ucum.Pair{Value: 1, Code: "ym"}, 4 << 20},
		// m^140000 / (ym^0 · m^140000) = 1.
		{"reproducer divide", pos, "ym0." + pos, true, ucum.Pair{Value: 1, Code: "1"}, 4 << 20},
		// (km300)^50·(mm300)^50 vale (1e3)^15000·(1e-3)^15000 = 1 m^30000; el otro
		// operando vale 1 m^-30000: la multiplicación da 1 sin unidad.
		{
			"cross prefixes multiply",
			repeatTerm("km300", 50) + "." + repeatTerm("mm300", 50),
			repeatTerm("Mm-300", 50) + "." + repeatTerm("um-300", 50),
			false, ucum.Pair{Value: 1, Code: "1"}, 64 << 20,
		},
		// (Mm300)^50·(um300)^50 también vale 1 m^30000: la división da 1 sin
		// unidad, con el código compuesto dentro de MaxExponent.
		{
			"cross prefixes divide",
			repeatTerm("km300", 50) + "." + repeatTerm("mm300", 50),
			repeatTerm("Mm300", 50) + "." + repeatTerm("um300", 50),
			true, ucum.Pair{Value: 1, Code: "1"}, 64 << 20,
		},
		// (Ym100)^60·(ym100)^60 = 1 m^12000 contra su inverso: 1.
		{
			"extreme prefixes multiply",
			repeatTerm("Ym100", 60) + "." + repeatTerm("ym100", 60),
			repeatTerm("ym-100", 60) + "." + repeatTerm("Ym-100", 60),
			false, ucum.Pair{Value: 1, Code: "1"}, 128 << 20,
		},
		// El mismo valor 1 m^12000 dividido por sí mismo: 1.
		{
			"extreme prefixes divide",
			repeatTerm("Ym100", 60) + "." + repeatTerm("ym100", 60),
			repeatTerm("ym100", 60) + "." + repeatTerm("Ym100", 60),
			true, ucum.Pair{Value: 1, Code: "1"}, 128 << 20,
		},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		var got ucum.Pair
		if c.div {
			got, err = svc.Divide(ucum.Pair{Value: 1, Code: c.c1}, ucum.Pair{Value: 1, Code: c.c2})
		} else {
			got, err = svc.Multiply(ucum.Pair{Value: 1, Code: c.c1}, ucum.Pair{Value: 1, Code: c.c2})
		}
		elapsed := time.Since(start)
		runtime.ReadMemStats(&after)
		allocated := after.TotalAlloc - before.TotalAlloc
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
		if allocated > c.maxBytes {
			t.Errorf("%s allocates %d bytes, want at most %d", c.name, allocated, c.maxBytes)
		}
		// El reloj es solo un respaldo, con margen para -race y cobertura: la
		// ronda 2 tardaba de 6 a 10 s en los dos reproductores.
		if elapsed > 4*time.Second {
			t.Errorf("%s took %v, want under 4s", c.name, elapsed)
		}
		t.Logf("%s: %v, %d bytes", c.name, elapsed, allocated)
	}
}

// Plan 024, rondas 2 y 3 de la revisión (K354): un átomo propio con Code="km" y
// CODE="ZZ" vale 2 m. En un servicio sin mayúsculas la entrada se escribe ZZ y el
// resultado se compone con su Code, "km.m", que se lee como kilo·metro: la
// relectura (sameAs) no lo da por la operación, y el valor es el exacto dividido
// por el factor de lo que el código dice. 1 ZZ · 1 M = 2 m2 = 0.002 km.m, porque
// km.m vale 1000 m2.
func TestProductReadBackScalesByTheComposedCode(t *testing.T) {
	extra := `<unit Code="km" CODE="ZZ" isMetric="no"><name>probe</name>` +
		`<property>length</property><value Unit="m" UNIT="M" value="2"/></unit>`
	svc, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(dagOfficialXML(t, extra)))
	if err != nil {
		t.Fatal(err)
	}
	zz, m := ucum.Pair{Value: 1, Code: "ZZ"}, ucum.Pair{Value: 1, Code: "M"}
	for _, c := range []struct {
		name   string
		op     func(v1, v2 ucum.Pair) (ucum.Pair, error)
		v1, v2 ucum.Pair
		want   ucum.Pair
	}{
		{"multiply ZZ.M", svc.Multiply, zz, m, ucum.Pair{Value: 0.002, Code: "km.m"}},
		{"multiply M.ZZ", svc.Multiply, m, zz, ucum.Pair{Value: 0.002, Code: "m.km"}},
		// 2 m / 1 m = 2, sin unidad; "km.m-1" vale 1000.
		{"divide ZZ/M", svc.Divide, zz, m, ucum.Pair{Value: 0.002, Code: "km.m-1"}},
		// 1 m / 2 m = 0.5; "m.km-1" vale 0.001.
		{"divide M/ZZ", svc.Divide, m, zz, ucum.Pair{Value: 500, Code: "m.km-1"}},
	} {
		got, err := c.op(c.v1, c.v2)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
