package decimal

import (
	"fmt"
	"math/big"
	"math/bits"
	"math/rand"
	"testing"
)

// sizedInt devuelve un entero al azar de exactamente words palabras (con el bit
// más alto puesto), impar para que no tenga el factor 2 de más.
func sizedInt(rng *rand.Rand, words int) *big.Int {
	n := new(big.Int).Rand(rng, new(big.Int).Lsh(big.NewInt(1), uint(words*bits.UintSize-1)))
	n.SetBit(n, words*bits.UintSize-1, 1)
	n.SetBit(n, 0, 1)
	return n
}

// sizedRat devuelve num/den con numerador de words palabras y, si fraction,
// den de words palabras (en términos mínimos, que es lo que un Decimal
// tiene siempre). Con fraction falso es un entero.
func sizedRat(rng *rand.Rand, words int, fraction bool) *big.Rat {
	num := sizedInt(rng, words)
	if !fraction {
		return new(big.Rat).SetInt(num)
	}
	for {
		den := sizedInt(rng, words)
		if new(big.Int).GCD(nil, nil, num, den).Cmp(big.NewInt(1)) == 0 {
			return new(big.Rat).SetFrac(num, den)
		}
	}
}

// sinkDecimal recibe el resultado de cada operación: sin él el compilador puede
// dejar en la pila el Rat de una operación que se inlinea en el benchmark, y el
// camino de main parecería asignar menos que el real.
var sinkDecimal Decimal

// BenchmarkSmall mide las operaciones con operandos chicos, el camino de los
// benchmarks de internal/engine: bajo el umbral Mul y Div son big.Rat.Mul y
// Quo, y las asignaciones tienen que ser las de siempre.
func BenchmarkSmall(b *testing.B) {
	x := Decimal{big.NewRat(355, 113)}
	y := Decimal{big.NewRat(22, 7)}
	z := Decimal{big.NewRat(113, 355)}
	twin := Decimal{big.NewRat(355, 113)}
	ops := map[string]func(){
		"Mul":       func() { sinkDecimal = x.Mul(y) },
		"MulCross":  func() { sinkDecimal = x.Mul(z) }, // 355/113 · 113/355 = 1.
		"MulSelf":   func() { sinkDecimal = x.Mul(x) },
		"MulTwin":   func() { sinkDecimal = x.Mul(twin) },
		"Div":       func() { sinkDecimal = x.Div(y) },
		"DivSelf":   func() { sinkDecimal = x.Div(x) },
		"DivTwin":   func() { sinkDecimal = x.Div(twin) },
		"MulInt":    func() { sinkDecimal = FromInt(1000).Mul(FromInt(7)) },
		"Pow3":      func() { sinkDecimal = y.Pow(3) },
		"PowNeg3":   func() { sinkDecimal = y.Pow(-3) },
		"Pow24":     func() { sinkDecimal = y.Pow(24) },
		"PowInt100": func() { sinkDecimal = FromInt(10).Pow(100) },
	}
	for name, f := range ops {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				f()
			}
		})
	}
}

// BenchmarkBig mide las operaciones con operandos de 2^14 a 2^18 bits: Mul y
// Div por 1/1000, Pow de una base de ese tamaño (num y den de unos nbits/2
// bits cada uno, como x) a la 7 y a la -7, y el cuadrado con el mismo puntero y con dos punteros.
func BenchmarkBig(b *testing.B) {
	rng := rand.New(rand.NewSource(2019))
	for _, nbits := range []int{1 << 14, 1 << 16, 1 << 18} {
		words := nbits / 2 / bits.UintSize
		x := Decimal{sizedRat(rng, words, true)}
		twin := Decimal{new(big.Rat).Set(x.val)}
		milli := Decimal{big.NewRat(1, 1000)}
		const exp = 7
		base := Decimal{sizedRat(rng, words, true)}
		ops := []struct {
			name string
			f    func()
		}{
			{"MulMilli", func() { sinkDecimal = x.Mul(milli) }},
			{"DivMilli", func() { sinkDecimal = x.Div(milli) }},
			{"Pow7", func() { sinkDecimal = base.Pow(exp) }},
			{"PowNeg7", func() { sinkDecimal = base.Pow(-exp) }},
			{"MulSelf", func() { sinkDecimal = x.Mul(x) }},
			{"MulTwin", func() { sinkDecimal = x.Mul(twin) }},
		}
		for _, op := range ops {
			b.Run(fmt.Sprintf("%s/bits=%d", op.name, nbits), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					op.f()
				}
			})
		}
	}
}
