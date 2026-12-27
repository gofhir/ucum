package ucum_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 025 §3.2: el atajo del cero de Convert mira el valor ya llevado a la
// escala canónica, nunca la entrada, y el redondeo sin reducir da los mismos
// bordes de rango. Los esperados son cuentas a mano y los de v4.6.0.

const edgeUnits = `<unit Code="[ice]" CODE="[ICE]" isMetric="no"><name>ice</name><property>probe</property><value Unit="K" UNIT="K" value="273.15"/></unit>` +
	`<unit Code="[none]" CODE="[NONE]" isMetric="no"><name>none</name><property>probe</property><value Unit="K" UNIT="K" value="0"/></unit>`

func TestConvertEdges(t *testing.T) {
	svc := serviceWith(t, edgeUnits)
	for _, c := range []struct {
		value    float64
		from, to string
		want     float64
		err      error
	}{
		// El valor es 0 en la entrada, no en la escala canónica.
		{0, "Cel", "K", 273.15, nil},
		{0, "K", "Cel", -273.15, nil},
		{0, "dB", "1", 1, nil},
		{0, "1", "dB", 0, ucum.ErrOutOfDomain},
		// El 0 canónico.
		{0, "km", "mm", 0, nil},
		{math.Copysign(0, -1), "km", "mm", 0, nil},
		{-273150, "mCel", "K", 0, nil},
		{0, "[none]", "K", 0, nil},
		{1, "[none]", "K", 0, nil},
		{0, "K", "[none]", 0, ucum.ErrDivisionByZero},
		{0, "s", "mm", 0, errIncomparable},
		// Un destino especial desde un valor propio: 273.15 K son 0 Cel.
		{1, "[ice]", "Cel", 0, nil},
		// Bordes del rango: el menor subnormal es un resultado; lo que
		// redondea a 0 o desborda es un error.
		{math.SmallestNonzeroFloat64, "m", "m", math.SmallestNonzeroFloat64, nil},
		{-math.SmallestNonzeroFloat64, "m", "m", -math.SmallestNonzeroFloat64, nil},
		{math.SmallestNonzeroFloat64, "m", "km", 0, ucum.ErrOutOfRange},
		{-math.SmallestNonzeroFloat64, "m", "km", 0, ucum.ErrOutOfRange},
		{1e308, "km", "m", 0, ucum.ErrOutOfRange},
		{-1e308, "km", "m", 0, ucum.ErrOutOfRange},
		{math.MaxFloat64, "m", "m", math.MaxFloat64, nil},
	} {
		got, err := svc.Convert(c.value, c.from, c.to)
		switch {
		case errors.Is(c.err, errIncomparable):
			var ce *ucum.ConversionError
			if !errors.As(err, &ce) {
				t.Errorf("Convert(%v, %s, %s) = %v, %v, want a ConversionError", c.value, c.from, c.to, got, err)
			}
		case c.err != nil:
			if !errors.Is(err, c.err) || got != 0 {
				t.Errorf("Convert(%v, %s, %s) = %v, %v, want %v", c.value, c.from, c.to, got, err, c.err)
			}
		case err != nil || math.Float64bits(got) != math.Float64bits(c.want):
			t.Errorf("Convert(%v, %s, %s) = %v, %v, want %v", c.value, c.from, c.to, got, err, c.want)
		}
	}
	// El error de rango nombra el valor y la unidad de entrada.
	_, err := svc.Convert(1e308, "km", "m")
	if err == nil || !strings.Contains(err.Error(), "1e+308 km: ") || !strings.Contains(err.Error(), "NewExact") {
		t.Errorf("Convert(1e308, km, m) = %v", err)
	}
}

var errIncomparable = errors.New("incomparable")

// El camino canónico de Multiply y Divide, el de una unidad arbitraria, tiene
// los mismos bordes de rango.
func TestCanonicalProductRangeEdges(t *testing.T) {
	svc := serviceWith(t, "")
	tiny, one := math.SmallestNonzeroFloat64, ucum.Pair{Value: 1, Code: "1"}
	got, err := svc.Multiply(ucum.Pair{Value: tiny, Code: "[iU]"}, one)
	if err != nil || got != (ucum.Pair{Value: tiny, Code: "[iU]"}) {
		t.Errorf("Multiply(tiny [iU], 1) = %v, %v", got, err)
	}
	for _, v := range [][2]float64{{tiny, 0.1}, {1e308, 1e308}, {-1e308, 1e308}} {
		got, err := svc.Multiply(ucum.Pair{Value: v[0], Code: "[iU]"}, ucum.Pair{Value: v[1], Code: "[iU]"})
		if !errors.Is(err, ucum.ErrOutOfRange) {
			t.Errorf("Multiply(%v [iU], %v [iU]) = %v, %v, want ErrOutOfRange", v[0], v[1], got, err)
		}
	}
}
