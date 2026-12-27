package ucum_test

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 025 §3.3: ValidateInProperty expande las definiciones sin sus valores.
// Esa expansión no puede llegar a la que sí los usa, aunque las dos pasen por
// la misma definición. [shared] vale 21.m, así que 2 [shared]2 son
// 2·21² = 882 m2.
const sharedUnit = `<unit Code="[shared]" CODE="[SHARED]" isMetric="no"><name>x</name><property>isolation probe</property><value Unit="21.m" UNIT="21.M" value="1"/></unit>`

func TestPropertyExpansionDoesNotLeakIntoValues(t *testing.T) {
	property := func(t *testing.T, svc ucum.Service) {
		// Un código compuesto: uno atómico no expande la propiedad.
		if err := svc.ValidateInProperty("1.m", "isolation probe"); err != nil {
			t.Error(err)
		}
	}
	value := func(t *testing.T, svc ucum.Service) {
		got, err := svc.Canonical(2, "[shared]2")
		if err != nil || got != (ucum.Pair{Value: 882, Code: "m2"}) {
			t.Errorf("Canonical(2, [shared]2) = %v, %v, want 882 m2", got, err)
		}
	}
	t.Run("property first", func(t *testing.T) {
		svc := serviceWith(t, sharedUnit)
		property(t, svc)
		value(t, svc)
	})
	t.Run("value first", func(t *testing.T) {
		svc := serviceWith(t, sharedUnit)
		value(t, svc)
		property(t, svc)
	})
	t.Run("concurrent", func(t *testing.T) {
		svc := serviceWith(t, sharedUnit)
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(2)
			go func() { defer wg.Done(); property(t, svc) }()
			go func() { defer wg.Done(); value(t, svc) }()
		}
		wg.Wait()
	})
}

// La expansión de solo unidades guarda cada definición: una compartida por
// muchos caminos no se expande una vez por camino. Cada nivel de [s10] usa tres
// veces el anterior, así que sin la memoria se expande unas 59 000 veces.
func TestPropertyExpandsASharedDefinitionOnce(t *testing.T) {
	const depth = 10
	def := func(i int, expr string) string {
		return fmt.Sprintf(`<unit Code="[s%d]" CODE="[S%d]" isMetric="no"><name>x</name><property>%s</property><value Unit=%q UNIT=%q value="1"/></unit>`,
			i, i, map[bool]string{true: "shared probe", false: "other"}[i == depth], expr, strings.ToUpper(expr))
	}
	units := def(0, "m")
	for i := 1; i <= depth; i++ {
		prev := fmt.Sprintf("[s%d]", i-1)
		units += def(i, prev+"."+prev+"/"+prev)
	}
	svc := serviceWith(t, units)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	err := svc.ValidateInProperty("1.m", "shared probe")
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatal(err)
	}
	n := after.Mallocs - before.Mallocs
	t.Logf("%d allocations", n)
	// Con la memoria son unas 1 100. Con -race no hay presupuesto.
	if n > 10000 && !xsRace {
		t.Errorf("ValidateInProperty makes %d allocations, want at most 10000", n)
	}
}
