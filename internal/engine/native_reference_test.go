package engine

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/expr"
)

// bytesPerCall son los bytes que asigna cada llamada a f, ya calientes las
// cachés.
func bytesPerCall(f func()) uint64 {
	const n = 50
	f()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for range n {
		f()
	}
	runtime.ReadMemStats(&after)
	return (after.TotalAlloc - before.TotalAlloc) / n
}

// nativeService es un servicio cuyo %[slope] lleva el coeficiente 1e<zeros>, y
// el término de esa unidad. Como atan da radianes, ni su forma canónica ni su
// cota usan el coeficiente ni el texto de la referencia.
func nativeService(t *testing.T, zeros int) (*Service, *expr.Term) {
	t.Helper()
	xml := strings.Replace(boundXML(t, ""), `name="100tan" value="1"`, fmt.Sprintf(`name="100tan" value="1e%d"`, zeros), 1)
	s, err := New(strings.NewReader(xml), false)
	if err != nil {
		t.Fatal(err)
	}
	term, err := s.parseDefinition("%[slope]")
	if err != nil {
		t.Fatal(err)
	}
	if n := expr.LoneSymbol(term).Unit.Value.Function.Value.Rat().Num().BitLen(); n < 3*zeros {
		t.Fatalf("the coefficient of %%[slope] has %d bits: the fixture was not applied", n)
	}
	return s, term
}

// Con una unidad nativa la cota no cuenta el coeficiente, que no se usa: es el
// tamaño de 1 (2 bits) más el de «rad», prefijo y unidad base (2 y 2), como en
// v4.6.0.
func TestNativeUnitBoundLeavesOutTheCoefficient(t *testing.T) {
	for _, zeros := range []int{16, 8192} {
		s, term := nativeService(t, zeros)
		got, err := s.definitionBound(expr.LoneSymbol(term).Unit, nil)
		if err != nil || got != 6 {
			t.Errorf("bound of %%[slope] with 1e%d = %d, %v, want 6", zeros, got, err)
		}
	}
}

// Plan 025 §3.3: con una unidad nativa, el texto de la referencia no se arma. Un
// coeficiente de 8192 ceros asigna lo mismo que uno de 16; armarlo y botarlo
// son unos 36 KB de diferencia. Con -race no hay presupuesto de bytes.
func TestNativeUnitDoesNotBuildTheReference(t *testing.T) {
	var bound, full [2]uint64
	for i, zeros := range []int{16, 8192} {
		s, term := nativeService(t, zeros)
		u := expr.LoneSymbol(term).Unit
		bound[i] = bytesPerCall(func() {
			if _, err := s.definitionBound(u, nil); err != nil {
				t.Fatal(err)
			}
		})
		full[i] = bytesPerCall(func() {
			if _, err := s.canonicalOf(term); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Logf("definitionBound %v, canonicalization %v bytes per call", bound, full)
	for name, n := range map[string][2]uint64{"definitionBound": bound, "canonicalization": full} {
		if n[1] > n[0]+1024 && !raceEnabled {
			t.Errorf("%s allocates %d bytes with 16 zeros and %d with 8192", name, n[0], n[1])
		}
	}
}
