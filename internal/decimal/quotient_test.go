package decimal

import (
	"math"
	"math/big"
	"math/rand"
	"testing"
)

// Plan 025 §3.1: Quotient.Float64 redondea como big.Rat.Float64, que es el
// oráculo, sin reducir.

func sameRounding(t *testing.T, name string, num, den *big.Int) {
	t.Helper()
	// El oráculo reduce y redondea con su propio código.
	want, _ := new(big.Rat).SetFrac(num, den).Float64()
	got := (&Quotient{num: new(big.Int).Set(num), den: new(big.Int).Set(den)}).Float64()
	if math.Float64bits(got) != math.Float64bits(want) {
		t.Errorf("%s: Float64 = %b, big.Rat = %b", name, got, want)
	}
}

func TestQuotientRoundsAsRat(t *testing.T) {
	pow := func(k uint) *big.Int { return new(big.Int).Lsh(big.NewInt(1), k) }
	plus := func(x *big.Int, k int64) *big.Int { return new(big.Int).Add(x, big.NewInt(k)) }
	one, three := big.NewInt(1), big.NewInt(3)
	// MaxFloat64 = (2^53-1)·2^971, y 2^970 es medio ulp suyo.
	maxFloat := new(big.Int).Lsh(plus(pow(53), -1), 971)
	half := new(big.Int).Add(maxFloat, pow(970))
	for _, c := range []struct {
		name     string
		num, den *big.Int
	}{
		{"zero", new(big.Int), three},
		{"one third", one, three},
		{"tie down to even", plus(pow(53), 1), one},
		{"tie up to even", plus(pow(53), 3), one},
		{"one past a tie", plus(new(big.Int).Lsh(plus(pow(53), 1), 100), 1), pow(100)},
		{"one past a tie, lost in the shift", plus(plus(pow(65), 1<<12), 1), one},
		{"one past a tie, lost in the remainder", plus(new(big.Int).Mul(plus(pow(53), 1), pow(200)), 1), pow(200)},
		{"one short of a tie", plus(new(big.Int).Lsh(plus(pow(53), 3), 100), -1), pow(100)},
		{"smallest subnormal", one, pow(1074)},
		{"half the smallest subnormal", one, pow(1075)},
		{"just over half of it", plus(pow(100), 1), pow(1175)},
		{"three halves of it", three, pow(1075)},
		{"a subnormal with fewer bits", plus(pow(60), 1), pow(1120)},
		{"the smallest normal", one, pow(1022)},
		{"MaxFloat64", maxFloat, one},
		{"half an ulp over MaxFloat64", half, one},
		{"just under it", plus(half, -1), one},
		{"much over", pow(5000), three},
		{"much under", three, pow(5000)},
		{"common factors", new(big.Int).Mul(plus(pow(70), 1), pow(90)), new(big.Int).Mul(three, pow(90))},
	} {
		for _, signs := range [][2]int{{1, 1}, {-1, 1}, {1, -1}, {-1, -1}} {
			num, den := new(big.Int).Set(c.num), new(big.Int).Set(c.den)
			if signs[0] < 0 {
				num.Neg(num)
			}
			if signs[1] < 0 {
				den.Neg(den)
			}
			sameRounding(t, c.name, num, den)
		}
	}
}

func TestQuotientRoundsRandomValuesAsRat(t *testing.T) {
	rng := rand.New(rand.NewSource(25))
	random := func() *big.Int {
		// Tamaños chicos, cercanos a 53, 64 y el rango subnormal, y grandes.
		size := []int{1, 2, 10, 52, 53, 54, 64, 66, 70, 200, 1100, 3000}[rng.Intn(12)]
		x := new(big.Int).Rand(rng, new(big.Int).Lsh(big.NewInt(1), uint(size)))
		if rng.Intn(3) == 0 {
			// Ceros a la derecha: empates y cocientes exactos.
			x.Lsh(x.Rsh(x, uint(rng.Intn(size))), uint(rng.Intn(20)))
		}
		if x.Sign() == 0 {
			x.SetInt64(1)
		}
		if rng.Intn(2) == 0 {
			x.Neg(x)
		}
		return x
	}
	for range 20000 {
		sameRounding(t, "random", random(), random())
		if t.Failed() {
			return
		}
	}
}

func TestQuotientOperationsMatchRat(t *testing.T) {
	a, b, c := big.NewRat(-7, 3), big.NewRat(22, 5), big.NewRat(-9, 14)
	q := NewQuotient(a)
	q.Mul(b)
	q.Quo(c)
	// -7/3 · 22/5 ÷ -9/14 = 7·22·14 / (3·5·9) = 2156/135.
	if q.Sign() != 1 {
		t.Errorf("Sign = %d, want 1", q.Sign())
	}
	if got, want := q.Float64(), 2156.0/135.0; got != want {
		t.Errorf("Float64 = %v, want %v", got, want)
	}
	if s := NewQuotient(a).Sign(); s != -1 {
		t.Errorf("Sign of -7/3 = %d", s)
	}
	if s := NewQuotient(big.NewRat(2, 1)).Quo(c).Sign(); s != -1 {
		t.Errorf("Sign of 2 over -9/14 = %d", s)
	}
}

// Ni reduce ni usa la memoria de otro: 3/2 por 2/3 queda 6/6, y los Rat que recibe no
// cambian.
func TestQuotientIsNotReducedAndCopies(t *testing.T) {
	for _, start := range []*big.Rat{big.NewRat(3, 2), big.NewRat(3, 1)} {
		kept := new(big.Rat).Set(start)
		r := big.NewRat(2, 3)
		q := NewQuotient(start)
		q.Mul(r)
		wantNum, wantDen := 2*kept.Num().Int64(), 3*kept.Denom().Int64()
		if q.num.Int64() != wantNum || q.den.Int64() != wantDen {
			t.Errorf("%v · 2/3 = %v/%v, want %d/%d", kept, q.num, q.den, wantNum, wantDen)
		}
		q.Quo(r)
		q.Float64()
		if start.Cmp(kept) != 0 || r.Cmp(big.NewRat(2, 3)) != 0 {
			t.Errorf("the operands changed: %v, %v", start, r)
		}
	}
}
