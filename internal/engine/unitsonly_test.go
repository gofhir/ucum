package engine

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// Plan 025 §3.3: la expansión de solo unidades contra la completa, que es el
// oráculo, definición por definición: en el conjunto de formas de una propiedad
// una igual taparía a otra que falta.

// probeUnit es una unidad propia de la propiedad «probe property».
func probeUnit(code, def, value string) string {
	return fmt.Sprintf(`<unit Code=%q CODE=%q isMetric="no"><name>x</name><property>probe property</property><value Unit=%q UNIT=%q value=%q/></unit>`,
		code, strings.ToUpper(code), def, strings.ToUpper(def), value)
}

// brokenXML es el XML oficial con definiciones de valor 0, prefijo 0, división
// por cero, ciclo, sobre la cota, contexto especial y escalas con
// coeficiente decimal y con unidad nativa.
func brokenXML(t *testing.T) string {
	t.Helper()
	extra := `<prefix Code="qa" CODE="QA"><name>zero</name><value value="0"/></prefix>`
	for _, u := range [][3]string{
		{"[zero]", "m", "0"}, {"[zeroDiv]", "s/[zero]", "2"}, {"[zeroNeg]", "qam-1", "2"}, {"[zeroPower]", "qam0", "3"},
		{"[cyca]", "[cycb]", "1"}, {"[cycb]", "[cyca]", "2"},
		// [wide] vale m7, así que [wide]199 es m1393: el código de una unidad que
		// la cota de quien llama rechazaría y la de átomo acepta.
		{"[wide]", "m1000/m993", "1"}, {"[wide]199", "s", "1"}, {"[over]", "[wide]199", "1"},
		// «m.B[W]» no es lineal: es error como entrada y como definición.
		{"[context]", "m.B[W]", "1"}, {"m.B[W]", "s", "1"},
		{"[unknown]", "[absent]", "1"}, {"[preparse]", "m/[degRe]", "1"}, {"[shared]", "21.m", "1"},
	} {
		extra += probeUnit(u[0], u[1], u[2])
	}
	xml := boundXML(t, extra)
	// Cel pasa a valer 0.5 K, [degRe] 0, y %[slope] lleva un coeficiente y una
	// unidad declarada que su unidad nativa no usa.
	xml = strings.Replace(xml, `name="Cel" value="1"`, `name="Cel" value="0.5"`, 1)
	xml = strings.Replace(xml, `name="degRe" value="5"`, `name="degRe" value="0"`, 1)
	return strings.Replace(xml, `name="100tan" value="1" Unit="deg"`, `name="100tan" value="7.5" Unit="[absent]"`, 1)
}

// chain son los tipos y textos de un error y de los que envuelve.
func chain(err error) (out []string) {
	for ; err != nil; err = errors.Unwrap(err) {
		out = append(out, fmt.Sprintf("%T %v", err, err))
	}
	return out
}

func TestUnitsOnlyExpansionMatchesFull(t *testing.T) {
	for _, custom := range []bool{false, true} {
		for _, insensitive := range []bool{false, true} {
			t.Run(fmt.Sprintf("custom=%t,insensitive=%t", custom, insensitive), func(t *testing.T) {
				xml := boundXML(t, "")
				if custom {
					xml = brokenXML(t)
				}
				// Un servicio para cada modo: ninguno ve la memoria del otro.
				var svc [3]*Service
				for i := range svc {
					s, err := New(strings.NewReader(xml), insensitive)
					if err != nil {
						t.Fatal(err)
					}
					svc[i] = s
				}
				full, units, cold := svc[0], svc[1], svc[2]
				// Cada unidad se expande como unidad, no como el texto de su
				// código: «[wide]199» como texto es [wide] a la 199 (§9 ■1). Los
				// textos que no son unidades van aparte.
				type expansion struct {
					name string
					run  func(*Service, expansionMode) (*model.Canonical, error)
				}
				var cases []expansion
				for i, u := range full.model.Units() {
					cases = append(cases, expansion{u.Code, func(s *Service, mode expansionMode) (*model.Canonical, error) {
						return s.canonicalizeSymbol(&expr.Symbol{Unit: s.model.Units()[i], Exponent: 1}, specialStandalone, 0, mode)
					}})
				}
				if custom {
					for _, code := range []string{"qam", "m/[zero]", "m.B[W]", "m1393", "[wide]199", "[zero]0", "[zero]-1", "[zero].m", "[zero].Cel"} {
						cases = append(cases, expansion{"text " + code, func(s *Service, mode expansionMode) (*model.Canonical, error) {
							return s.canonicalOfDefinition(code, mode)
						}})
					}
				}
				forms := map[string]string{}
				failed := map[string]error{}
				for _, c := range cases {
					want, werr := c.run(full, fullExpansion)
					got, gerr := c.run(units, unitsOnly)
					if !reflect.DeepEqual(chain(werr), chain(gerr)) {
						t.Errorf("%s: units only gives %v, full gives %v", c.name, chain(gerr), chain(werr))
						continue
					}
					if werr != nil {
						failed[c.name] = werr
						continue
					}
					forms[c.name] = dimensionKey(want)
					if f := dimensionKey(got); f != forms[c.name] {
						t.Errorf("%s: units only gives %q, full gives %q", c.name, f, forms[c.name])
					}
					// Dos errores iguales no bastan: este código se expande a 0.
					if c.name == "text [zero].m" && want.Value.Rat().Sign() != 0 {
						t.Errorf("%s: the value is %s, want 0", c.name, want.Value.Rat().RatString())
					}
					// El valor es 0 si el completo lo es, y 1 si no.
					one := big.NewRat(int64(want.Value.Rat().Sign()*want.Value.Rat().Sign()), 1)
					if got.Value.Rat().Cmp(one) != 0 {
						t.Errorf("%s: units only has the value %s, want %s", c.name, got.Value.Rat().RatString(), one.RatString())
					}
				}
				for _, property := range cold.Properties() {
					want := map[string]bool{}
					for _, u := range cold.unitsByProperty[property] {
						if form, ok := forms[u.Code]; ok {
							want[form] = true
						}
					}
					got, err := cold.canonicalFormsOfProperty(property)
					if err != nil || !reflect.DeepEqual(got, want) {
						t.Errorf("forms of %q = %v, %v, want %v", property, got, err, want)
					}
				}
				if !custom {
					return
				}
				// Que el XML propio pruebe lo que dice probar.
				for code, target := range map[string]error{
					"[over]": ucumerr.ErrValueTooLarge, "[zeroDiv]": ucumerr.ErrDivisionByZero,
					"[zeroNeg]": ucumerr.ErrDivisionByZero, "text m/[zero]": ucumerr.ErrDivisionByZero,
					"[preparse]": ucumerr.ErrDivisionByZero,
				} {
					if !errors.Is(failed[code], target) {
						t.Errorf("%s: %v, want %v", code, failed[code], target)
					}
				}
				for _, code := range []string{"[cyca]", "[context]", "text m.B[W]", "[unknown]"} {
					if failed[code] == nil {
						t.Errorf("%s does not fail", code)
					}
				}
				for _, code := range []string{"[zero]", "text [zero].m", "[wide]199", "m.B[W]", "%[slope]", "Cel", "[degRe]"} {
					if failed[code] != nil {
						t.Errorf("%s: %v", code, failed[code])
					}
				}
				// La unidad «[wide]199» vale 1 s.
				if f := forms["[wide]199"]; f != `"s"1` {
					t.Errorf("[wide]199 has the dimension %s", f)
				}
				// Y su texto, [wide] a la 199: m7 a la 199.
				if f := forms["text [wide]199"]; f != `"m"1393` {
					t.Errorf("the text [wide]199 has the dimension %s", f)
				}
				term, err := cold.parseDefinition("[wide]199")
				if err != nil {
					t.Fatal(err)
				}
				if err := cold.checkBound(term, ucumerr.MaxValueBits); !errors.Is(err, ucumerr.ErrValueTooLarge) {
					t.Errorf("the bound of [wide]199 for a caller: %v, want ErrValueTooLarge", err)
				}
			})
		}
	}
}

// Con un mismo servicio, ninguno de los dos modos lee lo que el otro guardó de
// una definición: [shared] vale 21.m, así que la completa da 21 y la de solo
// unidades 1, en los dos órdenes.
func TestUnitsOnlyAndFullDoNotShareACache(t *testing.T) {
	for _, order := range [][]expansionMode{{fullExpansion, unitsOnly}, {unitsOnly, fullExpansion}} {
		s := boundService(t, probeUnit("[shared]", "21.m", "1"))
		for _, mode := range order {
			want := big.NewRat(21, 1)
			if mode == unitsOnly {
				want = big.NewRat(1, 1)
			}
			can, err := s.canonicalOfDefinition("[shared]", mode)
			if err != nil {
				t.Fatal(err)
			}
			if can.Value.Rat().Cmp(want) != 0 {
				t.Errorf("order %v: units only %t gives %s, want %s", order, bool(mode), can.Value.Rat().RatString(), want.RatString())
			}
		}
	}
}

// Plan 027: «B» leída como código y como definición de otra unidad no es la
// misma entrada de memoria. Sola tiene valor; dentro de una definición no es
// lineal (UCUM §22 ■1), y sigue siéndolo en cualquier orden.
func TestUnitsOnlyDefinitionAfterLoneSpecial(t *testing.T) {
	for _, order := range [][]string{{"B", "[f]"}, {"[f]", "B", "[f]"}} {
		s := boundService(t, probeUnit("[f]", "B", "3"))
		for _, code := range order {
			_, err := s.canonicalOfDefinition(code, unitsOnly)
			if failed := err != nil; failed != (code == "[f]") {
				t.Errorf("order %v: %s gives %v", order, code, err)
			}
		}
	}
}

// Plan 027: ninguna definición ni referencia oficial usa una escala especial,
// así que leerlas como diferencias no cambia nada con el XML oficial.
func TestOfficialDefinitionsUseNoSpecialUnit(t *testing.T) {
	s := boundService(t, "")
	var usesSpecial func(*expr.Term) bool
	usesSpecial = func(term *expr.Term) bool {
		if term == nil {
			return false
		}
		switch c := term.Comp.(type) {
		case *expr.Symbol:
			if c.Unit.IsSpecial {
				return true
			}
		case *expr.Term:
			if usesSpecial(c) {
				return true
			}
		}
		return usesSpecial(term.Term)
	}
	definitions, specials := 0, 0
	for _, u := range s.model.DefinedUnits {
		text := u.Value.Unit
		if u.IsSpecial {
			specials++
			text = u.Value.Function.Unit
		}
		term, err := s.parseDefinition(text)
		if err != nil {
			t.Fatalf("%s: %v", u.Code, err)
		}
		definitions++
		if usesSpecial(term) {
			t.Errorf("%s is defined with a special unit: %s", u.Code, text)
		}
	}
	// ucum-essence.xml 2.2: 305 unidades definidas, 21 especiales.
	if definitions != 305 || specials != 21 {
		t.Errorf("%d definitions and %d special units, want 305 and 21", definitions, specials)
	}
}
