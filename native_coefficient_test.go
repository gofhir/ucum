package ucum_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 025 §3.3: la cota de una escala con unidad nativa no cuenta su
// coeficiente. Con 1e8192 en %[slope], cien veces una definición que la usa
// cabe en MaxValueBits, y contado serían unos 2.7 millones de bits. Una tangente
// no es lineal, así que la definición es un error al expandirla (plan 027), y no
// el de la cota.
func TestUnusedCoefficientDoesNotCountAgainstTheBound(t *testing.T) {
	const unit = `<unit Code="[angle]" CODE="[ANGLE]" isMetric="no"><name>x</name><property>probe</property><value Unit="%[slope]" UNIT="%[SLOPE]" value="1"/></unit>`
	xml := strings.Replace(dagOfficialXML(t, unit), `name="100tan" value="1"`, `name="100tan" value="1e8192"`, 1)
	if !strings.Contains(xml, `value="1e8192"`) {
		t.Fatal("the coefficient of %[slope] was not replaced")
	}
	svc, err := ucum.NewFromReader(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	wantNotLinear(t, svc, "[angle]100")
	wantQuarterPi(t, svc)
}

// wantNotLinear comprueba que code se expande y falla por la escala, no por la
// cota.
func wantNotLinear(t *testing.T, svc ucum.Service, code string) {
	t.Helper()
	got, err := svc.Canonical(1, code)
	if err == nil || errors.Is(err, ucum.ErrValueTooLarge) || !strings.Contains(err.Error(), "is not on a linear scale") {
		t.Errorf("Canonical(1, %s) = %v, %v, want the non-linear scale error", code, got, err)
	}
}

// wantQuarterPi comprueba que la escala sola no usa su coeficiente: una
// pendiente de 100 % es π/4 rad.
func wantQuarterPi(t *testing.T, svc ucum.Service) {
	t.Helper()
	got, err := svc.Canonical(100, "%[slope]")
	if err != nil || got.Code != "rad" || !scClose(got.Value, math.Pi/4) {
		t.Errorf("Canonical(100, %%[slope]) = %v, %v, want π/4 rad", got, err)
	}
}

// Con 100tan declarada en rad, la unidad declarada es ya la nativa del handler,
// y el coeficiente tampoco se usa ni cuenta contra la cota.
func TestUnusedCoefficientOfTheNativeUnitItself(t *testing.T) {
	const unit = `<unit Code="[angle]" CODE="[ANGLE]" isMetric="no"><name>x</name><property>probe</property><value Unit="%[slope]" UNIT="%[SLOPE]" value="1"/></unit>`
	for _, c := range []struct{ value, code string }{
		{"2", "[angle]"},
		{"1e8192", "[angle]100"},
	} {
		xml := strings.Replace(dagOfficialXML(t, unit), `name="100tan" value="1" Unit="deg"`, `name="100tan" value="`+c.value+`" Unit="rad"`, 1)
		if !strings.Contains(xml, `value="`+c.value+`" Unit="rad"`) {
			t.Fatal("the function of %[slope] was not replaced")
		}
		svc, err := ucum.NewFromReader(strings.NewReader(xml))
		if err != nil {
			t.Fatal(err)
		}
		wantNotLinear(t, svc, c.code)
		wantQuarterPi(t, svc)
	}
}
