package ucum_test

import (
	"fmt"
	"math/big"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/ucum/v4"
)

// Plan 025: cuatro entradas aceptadas por MaxValueBits que en v4.6.0 pasaban
// entre 0.9 y 2.4 s en el MCD de una fracción que solo se redondeaba, o que no
// se usaba. Los prefijos son enteros propios de 1000 a 2000 bits.

// prefixXML es un prefijo propio de un XML.
func prefixXML(code, value string) string {
	return fmt.Sprintf(`<prefix Code=%q CODE=%q><name>x</name><value value=%q/></prefix>`, code, strings.ToUpper(code), value)
}

// powerOfTwoPlus es 2^shift + k escrito en decimal.
func powerOfTwoPlus(shift uint, k int64) string {
	return new(big.Int).Add(new(big.Int).Lsh(big.NewInt(1), shift), big.NewInt(k)).String()
}

// costInput es una operación con su resultado esperado.
type costInput struct {
	name   string
	div    bool
	c1, c2 string
	want   ucum.Pair
}

// Con powerThenReduce hay dos prefijos que solo difieren en 4 de 2^2000. Con ellos qbm500 por
// qbm499.qam junta los tres en el menor, qa, con exponente 1000, y el valor es
// (qb/qa)^999, que redondea a 1.
func powerThenReduce() (xml string, ops []costInput) {
	xml = prefixXML("qa", powerOfTwoPlus(2000, 7)) + prefixXML("qb", powerOfTwoPlus(2000, 11))
	want := ucum.Pair{Value: 1, Code: "qam1000"}
	return xml, []costInput{
		{"Multiply", false, "qbm500", "qbm499.qam", want},
		{"Divide", true, "qbm500", "qbm-499.qam-1", want},
	}
}

// Con manyNetPowers hay 32 prefijos casi iguales cuyos exponentes suman 1000. Todos se
// juntan en el menor, el primero, y el valor es 1 más un error de ~1e-600.
func manyNetPowers() (xml string, ops []costInput) {
	var left, right, inverse []string
	for i := range 32 {
		name := fmt.Sprintf("q%c%c", 'a'+rune(i/26), 'a'+rune(i%26))
		xml += prefixXML(name, powerOfTwoPlus(2000, int64(7+2*i)))
		e := 31
		if i%16 < 4 {
			e++
		}
		if i < 16 {
			left = append(left, fmt.Sprintf("%sm%d", name, e))
		} else {
			right = append(right, fmt.Sprintf("%sm%d", name, e))
			inverse = append(inverse, fmt.Sprintf("%sm-%d", name, e))
		}
	}
	want := ucum.Pair{Value: 1, Code: "qaam1000"}
	a := strings.Join(left, ".")
	return xml, []costInput{
		{"Multiply", false, a, strings.Join(right, "."), want},
		{"Divide", true, a, strings.Join(inverse, "."), want},
	}
}

// En differentPowers, qa = 2^950+7 y qb = 2^999+11. El código compuesto, qam49,
// vale (2^950)^49 y no cabe en float64: queda la unidad canónica m49, con
// qa^999/qb^950 ≈ 2^(950·999)/2^(999·950) = 1.
func differentPowers() (xml string, ops []costInput) {
	xml = prefixXML("qa", powerOfTwoPlus(950, 7)) + prefixXML("qb", powerOfTwoPlus(999, 11))
	want := ucum.Pair{Value: 1, Code: "m49"}
	return xml, []costInput{
		{"Multiply", false, "qam999", "qbm-950", want},
		{"Divide", true, "qam999", "qbm950", want},
	}
}

// propertyXML son 16 unidades propias de una misma propiedad, todas sin
// dimensión: qam^e/qbm^e, con e de 500 a 515.
func propertyXML() string {
	xml := prefixXML("qa", powerOfTwoPlus(1000, 7)) + prefixXML("qb", powerOfTwoPlus(1000, 41))
	for i := range 16 {
		e := 500 + i
		xml += fmt.Sprintf(`<unit Code="[cal%d]" CODE="[CAL%d]" isMetric="no"><name>calibration</name><property>calibration ratio</property><value Unit="qam%d/qbm%d" value="1"/></unit>`, i, i, e, e)
	}
	return xml
}

func serviceWith(t testing.TB, extra string) ucum.Service {
	t.Helper()
	svc, err := ucum.NewFromReader(strings.NewReader(dagOfficialXML(t, extra)))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// cheap corre f una vez y revisa lo que asigna y lo que tarda. El reloj es un
// respaldo holgado (v4.6.0 ya pasaba bajo 4 s): lo que separa de reducir la
// fracción son los bytes, y maxBytes 0 es que no separan con margen (lo cubre
// TestCanonicalRoundingDoesNotReduce, en el motor).
func cheap(t *testing.T, name string, maxBytes uint64, f func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	f()
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	n := after.TotalAlloc - before.TotalAlloc
	t.Logf("%s: %v, %d bytes", name, elapsed, n)
	if !xsRace && maxBytes != 0 && n > maxBytes {
		t.Errorf("%s allocates %d bytes, want at most %d", name, n, maxBytes)
	}
	if !xsRace && elapsed >= 4*time.Second {
		t.Errorf("%s took %v, want under 4 s", name, elapsed)
	}
}

func TestLargeQuotientsAreNotReduced(t *testing.T) {
	for _, c := range []struct {
		name     string
		build    func() (string, []costInput)
		maxBytes [2]uint64 // Multiply y Divide.
	}{
		{"power then reduce", powerThenReduce, [2]uint64{25 << 19, 25 << 19}},
		{"many net powers", manyNetPowers, [2]uint64{24 << 20, 24 << 20}},
		{"different powers", differentPowers, [2]uint64{}},
	} {
		extra, ops := c.build()
		for i, op := range ops {
			svc := serviceWith(t, extra)
			f := svc.Multiply
			if op.div {
				f = svc.Divide
			}
			var got ucum.Pair
			var err error
			cheap(t, c.name+" "+op.name, c.maxBytes[i], func() {
				got, err = f(ucum.Pair{Value: 1, Code: op.c1}, ucum.Pair{Value: 1, Code: op.c2})
			})
			if err != nil || got != op.want {
				t.Errorf("%s %s = %v, %v, want %v", c.name, op.name, got, err, op.want)
			}
		}
	}
}

// ValidateInProperty compara unidades: el valor de las definiciones de la
// propiedad no se calcula.
func TestPropertyFormsDoNoArithmeticOnValues(t *testing.T) {
	svc := serviceWith(t, propertyXML())
	var err error
	cheap(t, "property", 1<<20, func() { err = svc.ValidateInProperty("m/m", "calibration ratio") })
	if err != nil {
		t.Errorf("ValidateInProperty(m/m, calibration ratio) = %v", err)
	}
}
