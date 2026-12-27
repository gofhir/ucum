package ucum_test

import (
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 025 §3.3: la cota de una escala con unidad nativa no cuenta su
// coeficiente. Con 1e8192 en %[slope], cien veces una definición que la usa
// cabe en MaxValueBits, y contado serían unos 2.7 millones de bits. Vale 1
// rad100, como en v4.6.0.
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
	got, err := svc.Canonical(1, "[angle]100")
	if err != nil || got != (ucum.Pair{Value: 1, Code: "rad100"}) {
		t.Errorf("Canonical(1, [angle]100) = %v, %v, want 1 rad100", got, err)
	}
}

// Con 100tan declarada en rad, la unidad declarada es ya la nativa del handler,
// y el coeficiente tampoco se usa ni cuenta contra la cota: [angle] vale 1 rad,
// como en v4.6.0.
func TestUnusedCoefficientOfTheNativeUnitItself(t *testing.T) {
	const unit = `<unit Code="[angle]" CODE="[ANGLE]" isMetric="no"><name>x</name><property>probe</property><value Unit="%[slope]" UNIT="%[SLOPE]" value="1"/></unit>`
	for _, c := range []struct{ value, code, want string }{
		{"2", "[angle]", "rad"},
		{"1e8192", "[angle]100", "rad100"},
	} {
		xml := strings.Replace(dagOfficialXML(t, unit), `name="100tan" value="1" Unit="deg"`, `name="100tan" value="`+c.value+`" Unit="rad"`, 1)
		if !strings.Contains(xml, `value="`+c.value+`" Unit="rad"`) {
			t.Fatal("the function of %[slope] was not replaced")
		}
		svc, err := ucum.NewFromReader(strings.NewReader(xml))
		if err != nil {
			t.Fatal(err)
		}
		got, err := svc.Canonical(1, c.code)
		if err != nil || got != (ucum.Pair{Value: 1, Code: c.want}) {
			t.Errorf("value %s: Canonical(1, %s) = %v, %v, want 1 %s", c.value, c.code, got, err, c.want)
		}
	}
}
