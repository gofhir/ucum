package ucum_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
	"github.com/gofhir/ucum/v4/internal/essence"
)

// Plan 024 §5.1: el requisito de la cota. Toda unidad del XML oficial, sola,
// con prefijo vacío, el mayor (Y) y el menor (y) que admita, y exponente +1000 y
// -1000, cabe en MaxValueBits: no da ErrValueTooLarge, en Canonical,
// CanonicalRat y como los dos lados de ConversionFactor, en el servicio
// sensible y en el insensible. Otros errores (una unidad especial con
// exponente, un valor fuera de rango de float64) no son el tema.
//
// Es la cota máxima de la sonda (docs/plans/evidence/024-2026-12-07-probe.txt):
// 619 000 bits contra 1 048 576.
func TestValueBoundOfficialUnitsAlone(t *testing.T) {
	m, err := essence.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	type form struct{ cs, ci string }
	var forms []form
	add := func(pcs, pci, ucs, uci string) {
		for _, e := range []string{"1000", "-1000"} {
			forms = append(forms, form{pcs + ucs + e, pci + uci + e})
		}
	}
	for _, b := range m.BaseUnits {
		add("", "", b.Code, b.CodeCI)
	}
	for _, u := range m.DefinedUnits {
		add("", "", u.Code, u.CodeCI)
		if u.IsMetric {
			add("Y", "YA", u.Code, u.CodeCI)
			add("y", "YO", u.Code, u.CodeCI)
		}
	}
	if len(forms) < 900 {
		t.Fatalf("only %d forms, the probe had 926", len(forms))
	}
	cs, err := ucum.NewExact()
	if err != nil {
		t.Fatal(err)
	}
	ciSvc, err := ucum.NewCaseInsensitive()
	if err != nil {
		t.Fatal(err)
	}
	ci := ciSvc.(ucum.ExactService)
	one := big.NewRat(1, 1)
	check := func(label string, svc ucum.ExactService, code string) {
		if _, err := svc.Canonical(1, code); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("%s Canonical(%q): %v", label, code, err)
		}
		if _, err := svc.CanonicalRat(one, code); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("%s CanonicalRat(%q): %v", label, code, err)
		}
		// Los dos lados de ConversionFactor: la forma contra sí misma y contra 1.
		if _, err := svc.ConversionFactor(code, code); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("%s ConversionFactor(%q, %q): %v", label, code, code, err)
		}
		if _, err := svc.ConversionFactor("1", code); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("%s ConversionFactor(1, %q): %v", label, code, err)
		}
	}
	for _, f := range forms {
		check("cs", cs, f.cs)
		check("ci", ci, strings.ToUpper(f.ci))
	}
}
