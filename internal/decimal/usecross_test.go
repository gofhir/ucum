package decimal

import (
	"math/big"
	"math/bits"
	"math/rand"
	"testing"
)

// wordsInt devuelve un entero impar de exactamente w palabras.
func wordsInt(rng *rand.Rand, w int) *big.Int { return sizedInt(rng, w) }

// wordsRat arma un Rat en términos mínimos cuyo numerador tiene nw palabras y
// cuyo den tiene dw (dw = 0: un entero).
func wordsRat(rng *rand.Rand, nw, dw int) *big.Rat {
	num := wordsInt(rng, nw)
	if dw == 0 {
		return new(big.Rat).SetInt(num)
	}
	for {
		den := wordsInt(rng, dw)
		if new(big.Int).GCD(nil, nil, num, den).Cmp(big.NewInt(1)) == 0 {
			return new(big.Rat).SetFrac(num, den)
		}
	}
}

// Los tamaños del umbral: justo debajo, en el umbral y justo encima.
func thresholdSizes() []int { return []int{crossWords - 1, crossWords, crossWords + 1} }

// useCross tiene que decidir por tamaño y por forma: desde crossWords palabras,
// en cruz salvo con dos enteros (plan 024 §0a.2: un entero por una fracción
// hace en cruz un solo MCD entre el entero y el den, más chico que el del
// cálculo completo de big.Rat). Cada fila da los operandos
// en función del tamaño s (en palabras) y lo que dice useCross en s = crossWords-1,
// crossWords y crossWords+1: un umbral corrido en uno, o la comparación
// invertida, cambia una de las tres posiciones.
func TestUseCrossTable(t *testing.T) {
	rng := rand.New(rand.NewSource(23))
	type operand struct{ num, den func(s int) int } // den 0: entero.
	fixed := func(n int) func(int) int { return func(int) int { return n } }
	size := func(s int) int { return s }
	cases := []struct {
		name string
		x, y operand
		want [3]bool // en crossWords-1, crossWords y crossWords+1.
	}{
		{"large fraction times 1/1000", operand{size, size}, operand{fixed(1), fixed(1)}, [3]bool{false, true, true}},
		{"1/1000 times large fraction", operand{fixed(1), fixed(1)}, operand{size, size}, [3]bool{false, true, true}},
		{"large fraction times 1000", operand{size, size}, operand{fixed(1), fixed(0)}, [3]bool{false, true, true}},
		{"1000 times large fraction", operand{fixed(1), fixed(0)}, operand{size, size}, [3]bool{false, true, true}},
		{"large integer times 1/1000", operand{size, fixed(0)}, operand{fixed(1), fixed(1)}, [3]bool{false, true, true}},
		{"1/1000 times large integer", operand{fixed(1), fixed(1)}, operand{size, fixed(0)}, [3]bool{false, true, true}},
		{"large integer times 1000", operand{size, fixed(0)}, operand{fixed(1), fixed(0)}, [3]bool{false, false, false}},
		{"balanced fractions", operand{size, size}, operand{size, size}, [3]bool{false, true, true}},
		{"balanced fractions, the first smaller", operand{fixed(3), fixed(3)}, operand{size, size}, [3]bool{false, true, true}},
		{"size from the numerator only", operand{size, fixed(2)}, operand{fixed(2), size}, [3]bool{false, true, true}},
		{"size from the denominator only", operand{fixed(2), size}, operand{fixed(2), fixed(2)}, [3]bool{false, true, true}},
		{"size from the second denominator only", operand{fixed(2), fixed(2)}, operand{fixed(2), size}, [3]bool{false, true, true}},
		{"large integer times a small fraction of 2 words", operand{size, fixed(0)}, operand{fixed(2), fixed(2)}, [3]bool{false, true, true}},
		{"small fraction of 2 words times a large integer", operand{fixed(2), fixed(2)}, operand{size, fixed(0)}, [3]bool{false, true, true}},
		{"large integer times a small integer", operand{size, fixed(0)}, operand{fixed(2), fixed(0)}, [3]bool{false, false, false}},
		{"small fraction times a large fraction in the denominator only", operand{fixed(1), fixed(1)}, operand{fixed(1), size}, [3]bool{false, true, true}},
		{"balanced integers", operand{size, fixed(0)}, operand{size, fixed(0)}, [3]bool{false, false, false}},
		{"balanced fraction and integer", operand{size, size}, operand{size, fixed(0)}, [3]bool{false, true, true}},
		{"balanced integer and fraction", operand{size, fixed(0)}, operand{size, size}, [3]bool{false, true, true}},
		{"small operands", operand{fixed(1), fixed(1)}, operand{fixed(2), fixed(2)}, [3]bool{false, false, false}},
	}
	for _, tc := range cases {
		for i, s := range thresholdSizes() {
			x := wordsRat(rng, tc.x.num(s), tc.x.den(s))
			y := wordsRat(rng, tc.y.num(s), tc.y.den(s))
			if got := useCross(x, y); got != tc.want[i] {
				t.Errorf("%s at %d words: useCross = %v, want %v", tc.name, s, got, tc.want[i])
			}
		}
	}
}

// crossWords tiene que ser mayor que lo que tiene un operando de los
// benchmarks de internal/engine y estar en palabras de big.Word, no en bits.
func TestCrossWordsIsInWords(t *testing.T) {
	if crossWords < 4 {
		t.Errorf("crossWords = %d: too small for the small path", crossWords)
	}
	if got := len(wordsInt(rand.New(rand.NewSource(1)), crossWords).Bits()); got != crossWords {
		t.Errorf("a %d-word integer has %d words (%d-bit words)", crossWords, got, bits.UintSize)
	}
}

// Correctitud, términos mínimos y aliasing en el umbral: los dos caminos dan lo
// mismo que big.Rat en cada forma, en crossWords-1, crossWords y crossWords+1.
func TestMulDivAtTheThreshold(t *testing.T) {
	rng := rand.New(rand.NewSource(24))
	shapes := [][2][2]int{ // {{nw, dw}, {nw, dw}} en función de s: -1 es s.
		{{-1, -1}, {1, 1}},
		{{-1, -1}, {1, 0}},
		{{-1, 0}, {1, 1}},
		{{1, 1}, {-1, -1}},
		{{-1, -1}, {-1, -1}},
		{{-1, -1}, {-1, 0}},
		{{-1, 0}, {-1, 0}},
		{{-1, 3}, {2, -1}},
	}
	pick := func(v, s int) int {
		if v == -1 {
			return s
		}
		return v
	}
	for _, s := range thresholdSizes() {
		for _, sh := range shapes {
			for rep := 0; rep < 4; rep++ {
				a := wordsRat(rng, pick(sh[0][0], s), pick(sh[0][1], s))
				b := wordsRat(rng, pick(sh[1][0], s), pick(sh[1][1], s))
				if rep%2 == 1 {
					a.Neg(a)
				}
				mdBinary(t, a, b)
				// Con divisores cruzados: a/b por b'/a'.
				c := new(big.Rat).SetFrac(b.Denom(), a.Num())
				mdBinary(t, a, c)
				mdBinary(t, a, a)
				mdBinary(t, new(big.Rat).Set(a), a)
			}
		}
	}
}

func TestPowAtTheThreshold(t *testing.T) {
	rng := rand.New(rand.NewSource(25))
	for _, s := range thresholdSizes() {
		v := wordsRat(rng, s, s)
		for _, n := range []int{1, 2, 3, -1, -2, -3} {
			x := Decimal{v}
			snap := mdSnapshot(x)
			got := x.Pow(n)
			mdCheck(t, "Pow", got, mdPowWant(v, n), x)
			mdMutate(got)
			mdUnchanged(t, "Pow", []Decimal{x}, []*big.Rat{snap})
		}
	}
}
