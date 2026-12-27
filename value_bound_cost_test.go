package ucum_test

import (
	"fmt"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofhir/ucum/v4"
)

// recurrencePair da U(n) y U(n+1) de U(m+1) = k·U(m) + U(m-1): dos enteros casi
// coprimos, de los que el MCD cuesta lo más posible para su tamaño.
func recurrencePair(n int, k int64) (u, next *big.Int) {
	if n == 0 {
		return big.NewInt(0), big.NewInt(1)
	}
	a, b := recurrencePair(n/2, k)
	c := new(big.Int).Mul(a, new(big.Int).Sub(new(big.Int).Lsh(b, 1), new(big.Int).Mul(big.NewInt(k), a)))
	d := new(big.Int).Add(new(big.Int).Mul(a, a), new(big.Int).Mul(b, b))
	if n%2 == 0 {
		return c, d
	}
	return d, new(big.Int).Add(c, new(big.Int).Mul(big.NewInt(k), d))
}

// Plan 024, ronda 1 de la revisión: Divide de dos unidades de un XML propio,
// enteros de ~1 048 540 bits casi coprimos, con el código compuesto bajo
// 2·MaxValueBits. El valor del compuesto sale de la razón de los prefijos, sin
// el MCD de los dos enteros, que tardaba 1.2-1.4 s (dos veces, una por el
// cociente de las formas canónicas y otra por canonicalizar el compuesto).
func TestValueBoundDivideOfLargeCodesIsCheap(t *testing.T) {
	raw, err := os.ReadFile("internal/essence/ucum-essence.xml")
	if err != nil {
		t.Fatal(err)
	}
	a, b := recurrencePair(65534, 65537)
	unit := func(code string, v *big.Int) string {
		return fmt.Sprintf(`<unit Code=%q CODE=%q isMetric="no"><name>probe</name><property>probe</property><value Unit="1" UNIT="1" value=%q/></unit>`,
			code, strings.ToUpper(code), v.String())
	}
	doc := strings.Replace(string(raw), "</root>", unit("[rca]", a)+unit("[rcb]", b)+"</root>", 1)
	if a.BitLen()+3 > ucum.MaxValueBits || b.BitLen()+3 > ucum.MaxValueBits {
		t.Fatalf("the operands (%d, %d bits) are not under MaxValueBits", a.BitLen(), b.BitLen())
	}
	svc, err := ucum.NewFromReader(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []float64{1, 1.5} {
		start := time.Now()
		got, err := svc.Divide(ucum.Pair{Value: v, Code: "[rca]"}, ucum.Pair{Value: 1, Code: "[rcb]"})
		elapsed := time.Since(start)
		if err != nil || got.Value != v || got.Code != "[rca].[rcb]-1" {
			t.Fatalf("Divide(%v [rca], 1 [rcb]) = %v, %v", v, got, err)
		}
		if elapsed >= time.Second {
			t.Errorf("Divide(%v [rca], 1 [rcb]) took %v, want under 1 s", v, elapsed)
		}
		t.Logf("Divide(%v [rca], 1 [rcb]) took %v", v, elapsed)
	}
}
