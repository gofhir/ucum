package decimal

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"
)

// BenchmarkMulSize mide Mul y Div con cada camino forzado (big.Rat y la
// cancelación cruzada), de 1 a 4096 palabras: operandos balanceados (los dos del
// mismo tamaño) y asimétricos (uno de una palabra: asym el segundo, asymrev el primero), y cuatro clases de
// operandos: los dos enteros (int), los dos fracciones (frac), el primero fracción
// y el segundo entero (fracint) y al revés (intfrac).
// Con él se fijó crossWords (docs/plans/evidence/019-2026-11-17-crosswords.txt):
//
//	go test -run '^$' -bench BenchmarkMulSize -benchtime 20x ./internal/decimal
func BenchmarkMulSize(b *testing.B) {
	rng := rand.New(rand.NewSource(2019))
	for words := 1; words <= 4096; words *= 2 {
		for _, shape := range []string{"balanced", "asym", "asymrev"} {
			for _, kind := range []string{"int", "frac", "fracint", "intfrac"} {
				xFrac := kind == "frac" || kind == "fracint"
				yFrac := kind == "frac" || kind == "intfrac"
				x := sizedRat(rng, words, xFrac)
				y := sizedRat(rng, words, yFrac)
				switch shape {
				case "asym":
					y = sizedRat(rng, 1, yFrac)
				case "asymrev": // el chico es el primero.
					x = sizedRat(rng, 1, xFrac)
				}
				for _, op := range []string{"Mul", "Div"} {
					paths := map[string]func() *big.Rat{
						"rat":   func() *big.Rat { return new(big.Rat).Mul(x, y) },
						"cross": func() *big.Rat { return crossMul(x, y) },
					}
					if op == "Div" {
						paths["rat"] = func() *big.Rat { return new(big.Rat).Quo(x, y) }
						paths["cross"] = func() *big.Rat { return crossDiv(x, y) }
					}
					for _, path := range []string{"rat", "cross"} {
						f := paths[path]
						b.Run(fmt.Sprintf("%s/%s/%s/w=%04d/%s", op, shape, kind, words, path), func(b *testing.B) {
							b.ReportAllocs()
							for i := 0; i < b.N; i++ {
								f()
							}
						})
					}
				}
			}
		}
	}
}
