package main

import (
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/gofhir/ucum/v4"
)

// quotientBudget es el tiempo máximo de los casos del plan 025 (§5.1).
const quotientBudget = 500 * time.Millisecond

// casesOfLargeQuotients son los cuatro casos del plan 025: prefijos propios de
// 1000 a 2000 bits con los que reducir una fracción que solo se redondea, o que
// no se usa, pasaba del segundo. Cada uno declara su valor, que se comprueba en
// cada repetición, y su propio límite.
func casesOfLargeQuotients() []costCase {
	// dos prefijos casi iguales, a la 500.
	nearly := prefix("qa", pow2Plus(2000, 7)) + prefix("qb", pow2Plus(2000, 11))

	// 32 prefijos casi iguales cuyos exponentes suman 1000.
	var many string
	var left, right, inverse []string
	for i := range 32 {
		name := fmt.Sprintf("q%c%c", 'a'+rune(i/26), 'a'+rune(i%26))
		many += prefix(name, pow2Plus(2000, int64(7+2*i)))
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
	a := strings.Join(left, ".")

	// El valor del código compuesto no cabe en float64.
	different := prefix("qa", pow2Plus(950, 7)) + prefix("qb", pow2Plus(999, 11))

	// 16 unidades propias de una propiedad.
	property := prefix("qa", pow2Plus(1000, 7)) + prefix("qb", pow2Plus(1000, 41))
	for i := range 16 {
		property += fmt.Sprintf(`<unit Code="[cal%d]" CODE="[CAL%d]" isMetric="no"><name>calibration</name><property>calibration ratio</property><value Unit="qam%d/qbm%d" value="1"/></unit>`, i, i, 500+i, 500+i)
	}

	return []costCase{
		quotientCase("PowerThenReduce", nearly, false, "qbm500", "qbm499.qam", "qam1000"),
		quotientCase("PowerThenReduce", nearly, true, "qbm500", "qbm-499.qam-1", "qam1000"),
		quotientCase("ManyNetPowers", many, false, a, strings.Join(right, "."), "qaam1000"),
		quotientCase("ManyNetPowers", many, true, a, strings.Join(inverse, "."), "qaam1000"),
		quotientCase("DifferentPowers", different, false, "qam999", "qbm-950", "m49"),
		quotientCase("DifferentPowers", different, true, "qam999", "qbm950", "m49"),
		withLimit(customCase("Property: ValidateInProperty over 16 custom units", false, withExtra(property), func(s ucum.Service) error {
			return s.ValidateInProperty("m/m", "calibration ratio")
		})),
	}
}

// quotientCase es un Multiply o Divide de dos unidades propias de valor 1, cuyo
// resultado es 1 en el código want.
func quotientCase(name, extra string, div bool, a, b, want string) costCase {
	op := "Multiply"
	if div {
		op = "Divide"
	}
	return withLimit(customCase(name+": "+op, false, withExtra(extra), func(s ucum.Service) error {
		f := s.Multiply
		if div {
			f = s.Divide
		}
		got, err := f(ucum.Pair{Value: 1, Code: a}, ucum.Pair{Value: 1, Code: b})
		if err == nil && got != (ucum.Pair{Value: 1, Code: want}) {
			err = fmt.Errorf("got %v, want 1 %s", got, want)
		}
		return err
	}))
}

func withLimit(c costCase) costCase {
	c.limit = quotientBudget
	return c
}

func prefix(code, value string) string {
	return fmt.Sprintf(`<prefix Code=%q CODE=%q><name>x</name><value value=%q/></prefix>`, code, strings.ToUpper(code), value)
}

// pow2Plus es 2^shift + k en decimal.
func pow2Plus(shift int, k int64) string {
	return new(big.Int).Add(pow2(shift), big.NewInt(k)).String()
}

// withExtra es el XML oficial con extra.
func withExtra(extra string) string {
	return strings.Replace(officialXML(), "</root>", extra+"</root>", 1)
}
