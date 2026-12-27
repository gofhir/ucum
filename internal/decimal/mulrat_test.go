package decimal

import (
	"math/big"
	"math/rand"
	"testing"
)

// MulRat y QuoRat dan lo mismo que big.Rat, con z nuevo, igual a x o igual a y
// (plan 024 §3.3, §5.7). El esperado es big.Rat.Mul y Quo, la referencia de la
// biblioteca estándar, no nuestro código; los tamaños cubren debajo, en y
// sobre crossWords, y las formas entero, fracción y mezcla.
func TestMulRatQuoRatMatchBigRat(t *testing.T) {
	rng := rand.New(rand.NewSource(24024))
	sizes := []int{1, 2, crossWords - 1, crossWords, crossWords + 3}
	for _, s1 := range sizes {
		for _, s2 := range sizes {
			for _, d1 := range []int{0, 1, s1} {
				for _, d2 := range []int{0, 1, s2} {
					x := wordsRat(rng, s1, d1)
					y := wordsRat(rng, s2, d2)
					if rng.Intn(2) == 0 {
						y.Neg(y)
					}
					wantMul := new(big.Rat).Mul(x, y)
					wantQuo := new(big.Rat).Quo(x, y)
					for mode := 0; mode < 3; mode++ {
						a, b := new(big.Rat).Set(x), new(big.Rat).Set(y)
						z := new(big.Rat)
						switch mode {
						case 1:
							z = a
						case 2:
							z = b
						}
						if got := MulRat(z, a, b); got.Cmp(wantMul) != 0 || (mode != 0 && got != z) {
							t.Fatalf("MulRat mode %d sizes %d/%d,%d/%d: wrong product", mode, s1, d1, s2, d2)
						}
						a, b = new(big.Rat).Set(x), new(big.Rat).Set(y)
						z = new(big.Rat)
						switch mode {
						case 1:
							z = a
						case 2:
							z = b
						}
						if got := QuoRat(z, a, b); got.Cmp(wantQuo) != 0 || (mode != 0 && got != z) {
							t.Fatalf("QuoRat mode %d sizes %d/%d,%d/%d: wrong quotient", mode, s1, d1, s2, d2)
						}
					}
					// Los operandos no se tocan cuando z es nuevo.
					a, b := new(big.Rat).Set(x), new(big.Rat).Set(y)
					MulRat(new(big.Rat), a, b)
					if a.Cmp(x) != 0 || b.Cmp(y) != 0 {
						t.Fatalf("MulRat changed an operand")
					}
				}
			}
		}
	}
	// z igual a x y a y a la vez: x*x.
	x := wordsRat(rng, crossWords+1, crossWords+1)
	sq := new(big.Rat).Mul(x, x)
	if got := MulRat(x, x, x); got.Cmp(sq) != 0 {
		t.Errorf("MulRat(x, x, x) is not x squared")
	}
}

func TestRatBits(t *testing.T) {
	// Los esperados se cuentan a mano: tamaño = bits(num) + bits(den), con 1
	// para el den de un entero.
	pow := func(k uint) *big.Int { return new(big.Int).Lsh(big.NewInt(1), k) }
	cases := []struct {
		r    *big.Rat
		want int64
	}{
		{new(big.Rat), 1}, // 0: 0 bits + 1.
		{big.NewRat(1, 1), 2},
		{big.NewRat(-5, 1), 3 + 1},
		{new(big.Rat).SetInt(pow(16382)), 16383 + 1},
		{new(big.Rat).SetFrac(big.NewInt(1), pow(16383)), 1 + 16384},
		{new(big.Rat).SetFrac(new(big.Int).Add(pow(8192), big.NewInt(1)), pow(8192)), 8193 + 8193},
		{new(big.Rat).SetFrac(pow(8191), new(big.Int).Sub(pow(8192), big.NewInt(1))), 8192 + 8192},
	}
	for _, c := range cases {
		if got := RatBits(c.r); got != c.want {
			t.Errorf("RatBits(%.30s) = %d, want %d", c.r, got, c.want)
		}
		if got := (Decimal{c.r}).Bits(); got != c.want {
			t.Errorf("Decimal.Bits = %d, want %d", got, c.want)
		}
	}
}
