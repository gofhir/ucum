package ucum_test

import (
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// collisionService carga el XML oficial más extra en un servicio sin mayúsculas.
func collisionService(t *testing.T, extra string) ucum.ExactService {
	t.Helper()
	svc, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(dagOfficialXML(t, extra)))
	if err != nil {
		t.Fatal(err)
	}
	exact, ok := svc.(ucum.ExactService)
	if !ok {
		t.Fatal("the service has no exact API")
	}
	return exact
}

type collisionCase struct {
	v1, v2 string
	div    bool
	want   ucum.Pair
}

func checkCollisions(t *testing.T, svc ucum.Service, cases []collisionCase) {
	t.Helper()
	for _, c := range cases {
		op := svc.Multiply
		if c.div {
			op = svc.Divide
		}
		got, err := op(ucum.Pair{Value: 1, Code: c.v1}, ucum.Pair{Value: 1, Code: c.v2})
		if err != nil || got != c.want {
			t.Errorf("%s, %s (div=%v) = %v, %v; want %v", c.v1, c.v2, c.div, got, err, c.want)
		}
	}
}

// Plan 024, ronda 3 de la revisión: dos prefijos propios con el mismo Code "zx"
// valen 2 (CODE "QA") y 3 (CODE "QB"). "zxm" se lee con uno solo de ellos, el de
// 3: escribir 1 QAM como "1 zxm" lo volvería 3 m. El valor es 2/3 de zxm.
func TestProductReadBackComparesThePrefixNotItsSpelling(t *testing.T) {
	svc := collisionService(t,
		`<prefix Code="zx" CODE="QA"><name>a</name><value value="2"/></prefix>`+
			`<prefix Code="zx" CODE="QB"><name>b</name><value value="3"/></prefix>`)
	checkCollisions(t, svc, []collisionCase{
		{"QAM", "1", false, ucum.Pair{Value: 2.0 / 3, Code: "zxm"}},
		{"QAM", "1", true, ucum.Pair{Value: 2.0 / 3, Code: "zxm"}},
		{"QBM", "1", false, ucum.Pair{Value: 1, Code: "zxm"}},
		{"QBM", "1", true, ucum.Pair{Value: 1, Code: "zxm"}},
	})
	// El signo del valor leído de vuelta.
	got, err := svc.Divide(ucum.Pair{Value: -1, Code: "QAM"}, ucum.Pair{Value: 1, Code: "1"})
	if want := (ucum.Pair{Value: -2.0 / 3, Code: "zxm"}); err != nil || got != want {
		t.Errorf("-1 QAM / 1 1 = %v, %v; want %v", got, err, want)
	}
}

// Dos unidades propias con el mismo Code "[q]": QA vale 2 m y QB vale 3 m.
// "[q]" se lee como la de 3 m. Juntarlas en un átomo no deja la razón de los
// prefijos como única diferencia: 2 m · 3 m = 6 m2 = 2/3 de [q]2 (9 m2), y
// 3 m / 2 m = 1.5.
func TestProductReadBackComparesTheUnitNotItsSpelling(t *testing.T) {
	svc := collisionService(t,
		`<unit Code="[q]" CODE="QA" isMetric="no"><name>a</name><property>length</property><value Unit="m" UNIT="M" value="2"/></unit>`+
			`<unit Code="[q]" CODE="QB" isMetric="no"><name>b</name><property>length</property><value Unit="m" UNIT="M" value="3"/></unit>`)
	checkCollisions(t, svc, []collisionCase{
		{"QA", "1", false, ucum.Pair{Value: 2.0 / 3, Code: "[q]"}},
		{"QA", "QB", false, ucum.Pair{Value: 2.0 / 3, Code: "[q]2"}},
		{"QB", "QA", false, ucum.Pair{Value: 2.0 / 3, Code: "[q]2"}},
		{"QB", "QA", true, ucum.Pair{Value: 1.5, Code: "1"}},
		{"QA", "QB", true, ucum.Pair{Value: 2.0 / 3, Code: "1"}},
	})
}

// Un valor cerca del máximo de float64 en una unidad propia Code="km" CODE="ZZ"
// (2 m): la unidad canónica sería 2e308 m2, que no cabe, pero el código
// compuesto "km.m" (1000 m2) sí: 2e308/1000 = 2e305. Lo mismo al dividir.
func TestProductReadBackFallbackKeepsTheRange(t *testing.T) {
	svc := collisionService(t, `<unit Code="km" CODE="ZZ" isMetric="no"><name>probe</name>`+
		`<property>length</property><value Unit="m" UNIT="M" value="2"/></unit>`)
	zz, m := ucum.Pair{Value: 1e308, Code: "ZZ"}, ucum.Pair{Value: 1, Code: "M"}
	want, _ := new(big.Rat).Quo(new(big.Rat).SetFloat64(1e308), big.NewRat(500, 1)).Float64()
	for _, c := range []struct {
		op   func(v1, v2 ucum.Pair) (ucum.Pair, error)
		code string
	}{{svc.Multiply, "km.m"}, {svc.Divide, "km.m-1"}} {
		got, err := c.op(zz, m)
		if err != nil || got != (ucum.Pair{Value: want, Code: c.code}) {
			t.Errorf("got %v, %v; want {%v %s}", got, err, want, c.code)
		}
	}
}

// Dos unidades propias con el mismo Code "[qscale]": QA vale 1 y QB vale
// m1000/m1000 = 1, con una cota de 8 004 000 bits. La cota de QA no puede
// depender de haber consultado QB antes (ni al revés).
func TestBoundOfAUnitDoesNotDependOnAnotherWithItsCode(t *testing.T) {
	const extra = `<unit Code="[qscale]" CODE="QA" isMetric="no"><value Unit="1" value="1"/></unit>` +
		`<unit Code="[qscale]" CODE="QB" isMetric="no"><value Unit="m1000/m1000" value="1"/></unit>`
	for _, order := range [][]string{{"QA1000", "QB"}, {"QB", "QA1000"}} {
		svc := collisionService(t, extra)
		for _, code := range order {
			got, err := svc.CanonicalRat(big.NewRat(1, 1), code)
			if err != nil || got.Code != "1" || got.Value.Cmp(big.NewRat(1, 1)) != 0 {
				t.Errorf("%s: CanonicalRat(%s) = %v, %v; want 1", fmt.Sprint(order), code, got, err)
			}
		}
	}
}

// El mismo "km" propio, pero de 2 s: "km.m" es un área y no s.m, así que la
// cuenta por el factor del código no sirve y queda la unidad canónica.
func TestProductReadBackOfAnotherDimensionKeepsTheCanonicalUnit(t *testing.T) {
	svc := collisionService(t, `<unit Code="km" CODE="ZZ" isMetric="no"><name>probe</name>`+
		`<property>time</property><value Unit="s" UNIT="S" value="2"/></unit>`)
	checkCollisions(t, svc, []collisionCase{
		{"ZZ", "M", false, ucum.Pair{Value: 2, Code: "m.s"}},
	})
}

// Como la de los prefijos "zx", con 3 reemplazado por 0: el código compuesto
// "zxm" vale 0, no se puede dividir por él y queda la unidad canónica.
func TestProductReadBackOfAZeroValuedCodeKeepsTheCanonicalUnit(t *testing.T) {
	svc := collisionService(t,
		`<prefix Code="zx" CODE="QA"><name>a</name><value value="2"/></prefix>`+
			`<prefix Code="zx" CODE="QB"><name>b</name><value value="0"/></prefix>`)
	checkCollisions(t, svc, []collisionCase{
		{"QAM", "1", false, ucum.Pair{Value: 2, Code: "m"}},
		{"QAM", "1", true, ucum.Pair{Value: 2, Code: "m"}},
	})
}
