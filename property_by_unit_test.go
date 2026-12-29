package ucum_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 028: una propiedad la describen las definiciones de las unidades que la
// declaran, aunque su código, leído como texto, sea otra cosa: prefijo más átomo
// (UCUM §4 ■4) o átomo más exponente (§9 ■1). Los esperados salen de la
// definición que escribe cada fila.

// ownUnit es una fila propia; attrs son sus atributos además de los códigos.
func ownUnit(cs, ci, attrs, property, value string) string {
	return fmt.Sprintf(`<unit Code=%q CODE=%q %s><name>x</name><property>%s</property>%s</unit>`,
		cs, ci, attrs, property, value)
}

// plainUnit es una fila ordinaria que vale 1 def.
func plainUnit(code, property, def, metric string) string {
	return ownUnit(code, strings.ToUpper(code), `isMetric="`+metric+`"`, property, plainValue(def))
}

func plainValue(def string) string {
	return fmt.Sprintf(`<value Unit=%q UNIT=%q value="1"/>`, def, strings.ToUpper(def))
}

// specialUnit es una escala especial con la función fn sobre 1 ref.
func specialUnit(code, property, fn, ref string) string {
	return ownUnit(code, strings.ToUpper(code), `isMetric="no" isSpecial="yes"`, property,
		fmt.Sprintf(`<value Unit="%[1]s(1 %[2]s)"><function name="%[1]s" value="1" Unit="%[2]s"/></value>`, fn, ref))
}

func TestPropertyIsDescribedByItsUnits(t *testing.T) {
	// [leaf] es métrica, así que el texto «m[leaf]» es mili-[leaf], que mide
	// lo que el metro.
	leaf := plainUnit("[leaf]", "leaf", "m", "yes")
	shaded := plainUnit("m[leaf]", "shaded", "s", "no")
	onlySeconds := []propertyCheck{{"1.s", "shaded", true}, {"1.m", "shaded", false}}
	for _, c := range []struct {
		name   string
		units  string
		ciOnly bool
		checks []propertyCheck
	}{
		{name: "prefix and atom", units: leaf + shaded, checks: []propertyCheck{
			{"1.s", "shaded", true}, {"1.m", "shaded", false},
			{"1.m", "leaf", true}, {"1.s", "leaf", false},
		}},
		{name: "prefix and atom, reversed", units: shaded + leaf, checks: onlySeconds},
		{name: "letters", units: plainUnit("ax", "leaf", "m", "yes") + plainUnit("dax", "shaded", "s", "no"), checks: onlySeconds},
		// Sin colisión: [leaf] no es métrica y ningún prefijo la toma.
		{name: "control", units: plainUnit("[leaf]", "leaf", "m", "no") + shaded, checks: onlySeconds},
		// «[wide]199» como texto es [wide] a la 199 (§9 ■1): m199.
		{name: "atom and exponent", units: plainUnit("[wide]", "leaf", "m", "no") + plainUnit("[wide]199", "shaded", "s", "no"), checks: []propertyCheck{
			{"1.s", "shaded", true}, {"m199", "shaded", false},
		}},
		{name: "shaded linear special", units: leaf + specialUnit("m[leaf]", "shaded", "Cel", "s"), checks: onlySeconds},
		{name: "shaded logarithmic special", units: leaf + specialUnit("m[leaf]", "shaded", "lg", "s"), checks: onlySeconds},
		// Las tangentes miden un ángulo: su unidad nativa es rad (§44 ■4).
		{name: "shaded tangent", units: leaf + specialUnit("m[leaf]", "shaded", "tanTimes100", "deg"), checks: []propertyCheck{
			{"1.rad", "shaded", true}, {"1.m", "shaded", false},
		}},
		// Una arbitraria no es conmensurable con ninguna otra (§24 ■3); solo otro prefijo la
		// escribe.
		{
			name:  "shaded arbitrary",
			units: leaf + ownUnit("m[leaf]", "M[LEAF]", `isMetric="yes" isArbitrary="yes"`, "shaded", plainValue("1")),
			checks: []propertyCheck{
				{"1.km[leaf]", "shaded", true}, {"1.m", "shaded", false}, {"1", "shaded", false},
			},
		},
		{
			name:  "shaded base",
			units: leaf + `<base-unit Code="m[leaf]" CODE="M[LEAF]" dim="X"><name>x</name><property>shaded</property></base-unit>`,
			checks: []propertyCheck{
				{"1.km[leaf]", "shaded", true}, {"1.m", "shaded", false},
			},
		},
		{name: "broken shading atom", units: plainUnit("[leaf]", "leaf", "[nope]", "yes") + shaded, checks: onlySeconds},
		// La fila rota no aporta formas: su texto no la rescata.
		{name: "broken shaded row", units: leaf + plainUnit("m[leaf]", "shaded", "[nope]", "no"), checks: []propertyCheck{
			{"1.m", "shaded", false}, {"1.s", "shaded", false},
		}},
		// El código desnudo se lee como mili-[leaf] y se juzga por la propiedad
		// de [leaf] (§4 ■4).
		{name: "bare code", units: leaf + shaded, checks: []propertyCheck{
			{"m[leaf]", "leaf", true}, {"m[leaf]", "shaded", false},
		}},
		// Basta con coincidir con una de las unidades que la declaran.
		{name: "two dimensions in one property", units: plainUnit("[pa]", "mixed", "m", "no") + plainUnit("[pb]", "mixed", "s", "no"), checks: []propertyCheck{
			{"1.m", "mixed", true}, {"1.s", "mixed", true}, {"1.g", "mixed", false},
		}},
		{name: "no property", units: ownUnit("[anon]", "[ANON]", `isMetric="no"`, "", plainValue("m")), checks: []propertyCheck{
			{"1.m", "", false},
			// Sin propiedad propia se juzga por su dimensión.
			{"[anon]", "length", true}, {"[anon]", "time", false},
		}},
		{name: "distinct CODE", ciOnly: true, units: leaf + ownUnit("m[leaf]", "ZZ", `isMetric="no"`, "shaded", plainValue("s")), checks: []propertyCheck{
			{"ZZ", "shaded", true},
			{"1.ZZ", "shaded", true}, {"1.M", "shaded", false},
		}},
		{
			name: "two rows with one code",
			units: ownUnit("[q]", "QA", `isMetric="no"`, "early", plainValue("m")) +
				ownUnit("[q]", "QB", `isMetric="no"`, "late", plainValue("s")),
			checks: []propertyCheck{
				{"1.m", "early", true}, {"1.s", "early", false},
				{"1.s", "late", true}, {"1.m", "late", false},
			},
		},
		{name: "exponent zero", units: plainUnit("[flat]", "flat", "m0", "no"), checks: []propertyCheck{
			{"1", "flat", true}, {"m/m", "flat", true}, {"1.m", "flat", false},
		}},
		// La base [x] al cuadrado y la arbitraria [x]2 se escriben «[x]2».
		{
			name: "two dimensions written alike",
			units: `<base-unit Code="[x]" CODE="[X]" dim="X"><name>x</name><property>xness</property></base-unit>` +
				ownUnit("[x]2", "PROBE", `isMetric="no" isArbitrary="yes"`, "odd", plainValue("1")),
			checks: []propertyCheck{
				{"1.[x]2", "odd", false}, {"1.[x]", "xness", true},
			},
		},
		{
			name: "two dimensions written alike, the arbitrary one", ciOnly: true,
			units: `<base-unit Code="[x]" CODE="[X]" dim="X"><name>x</name><property>xness</property></base-unit>` +
				ownUnit("[x]2", "PROBE", `isMetric="no" isArbitrary="yes"`, "odd", plainValue("1")),
			checks: []propertyCheck{
				{"1.PROBE", "odd", true}, {"1.[X]2", "odd", false},
			},
		},
	} {
		for _, insensitive := range []bool{false, true} {
			if c.ciOnly && !insensitive {
				continue
			}
			t.Run(fmt.Sprintf("%s/insensitive=%t", c.name, insensitive), func(t *testing.T) {
				load := ucum.NewFromReader
				if insensitive {
					load = ucum.NewCaseInsensitiveFromReader
				}
				svc, err := load(strings.NewReader(dagOfficialXML(t, c.units)))
				if err != nil {
					t.Fatal(err)
				}
				checkProperties(t, svc, c.checks)
			})
		}
	}
}

type propertyCheck struct {
	code, property string
	ok             bool
}

func checkProperties(t *testing.T, svc ucum.Service, checks []propertyCheck) {
	t.Helper()
	for _, c := range checks {
		err := svc.ValidateInProperty(c.code, c.property)
		if (err == nil) != c.ok {
			t.Errorf("ValidateInProperty(%q, %q) = %v, want ok %t", c.code, c.property, err, c.ok)
		}
	}
}

// Con el XML oficial, «force» es la de N (kg.m/s2): el signo de cada exponente
// cuenta.
func TestPropertyComparesExponentsWithTheirSign(t *testing.T) {
	svc, err := ucum.New()
	if err != nil {
		t.Fatal(err)
	}
	checkProperties(t, svc, []propertyCheck{
		{"1.kg.m/s2", "force", true}, {"1.s", "force", false}, {"1.kg.m.s2", "force", false},
		// 257 es 1 en 8 bits: el exponente se compara entero.
		{"m257", "length", false},
	})
	// El mensaje muestra la forma canónica, no la clave con que se compara.
	want := `unit "1.kg.m.s2" does not measure "force" (its canonical form is g.m.s2)`
	if err := svc.ValidateInProperty("1.kg.m.s2", "force"); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want it to contain %q", err, want)
	}
}

// Un XML mínimo: con una sola unidad definida, su expansión ocupa toda la
// profundidad admitida; y el código de una base puede llevar comillas, que la
// clave de una dimensión también usa.
func TestPropertyInAMinimalModel(t *testing.T) {
	base := func(code, ci, dim, property string) string {
		return fmt.Sprintf(`<base-unit Code='%s' CODE=%q dim=%q><name>x</name><property>%s</property></base-unit>`, code, ci, dim, property)
	}
	meter := base("m", "M", "L", "length")
	for _, c := range []struct {
		name, units string
		checks      []propertyCheck
	}{
		{"one defined unit", meter + plainUnit("q", "span", "m", "no"), []propertyCheck{{"1.m", "span", true}}},
		{"quotes in a base code", meter + base("s", "S", "T", "time") + base(`m"1."s`, "ODD", "X", "odd"), []propertyCheck{
			{"m.s", "odd", false},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			svc, err := ucum.NewFromReader(strings.NewReader(`<root xmlns="http://unitsofmeasure.org/ucum-essence">` + c.units + `</root>`))
			if err != nil {
				t.Fatal(err)
			}
			checkProperties(t, svc, c.checks)
		})
	}
}
