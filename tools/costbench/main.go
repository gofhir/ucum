// Command costbench is the cost command of plan 019 (docs/plans/019-exact-cost.md,
// 3c and 3d.4). It times Pow, Mul and the square on exact values of 2^16, 2^17
// and 2^18 bits, with the algorithm of this branch (internal/decimal) and with
// the one main had before the plan, restored here as mainPow and big.Rat.Mul, and
// checks the bound: at 2^18 bits the branch is at least twice as fast as main on
// Pow, on Mul by 1/1000 and on the square of a value in two distinct pointers.
// The square with one pointer is big.Rat.Mul in both, and is only reported.
//
// The input is fixed. The base is the exact value of the minute of arc "'" in the
// official definitions, which carries [pi]; the value of size T is that base
// raised to the smallest k with BitLen(num)+BitLen(den) >= T, checked here. T is
// the size of the input. Only the operation is timed: five repetitions, median
// and range.
//
// Usage:
//
//	go run ./tools/costbench              # the table and the bound
//	go run ./tools/costbench -self-check  # main against main must fail the bound
package main

import (
	"flag"
	"fmt"
	"math/big"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/gofhir/ucum/v4"
	"github.com/gofhir/ucum/v4/internal/decimal"
)

// mainPow es Pow como lo hacía main: elevar al cuadrado y multiplicar con
// big.Rat, que reduce cada multiplicación con un máximo común divisor.
func mainPow(d *big.Rat, n int) {
	neg := n < 0
	if neg {
		n = -n
	}
	result := big.NewRat(1, 1)
	base := new(big.Rat).Set(d)
	for n > 0 {
		if n&1 == 1 {
			result = new(big.Rat).Mul(result, base)
		}
		n >>= 1
		if n > 0 {
			base = new(big.Rat).Mul(base, base)
		}
	}
	if neg {
		result = new(big.Rat).Quo(big.NewRat(1, 1), result)
	}
	runtime.KeepAlive(result) // la medición no puede descartar el resultado.
}

// decimalOf arma el Decimal de r sin tocar el paquete: dos enteros y una división.
func decimalOf(r *big.Rat) (decimal.Decimal, error) {
	n, err := decimal.FromString(r.Num().String())
	if err != nil {
		return decimal.Decimal{}, err
	}
	d, err := decimal.FromString(r.Denom().String())
	if err != nil {
		return decimal.Decimal{}, err
	}
	return n.Div(d), nil
}

// bitSize es BitLen(num) + BitLen(den), el tamaño de la entrada.
func bitSize(r *big.Rat) int { return r.Num().BitLen() + r.Denom().BitLen() }

// valueOfSize devuelve base^k con el menor k cuyo tamaño llega a t.
func valueOfSize(base decimal.Decimal, t int) (decimal.Decimal, int, error) {
	one := base.Rat()
	k := max(1, t/bitSize(one))
	for bitSize(base.Pow(k).Rat()) < t {
		k++
	}
	for k > 1 && bitSize(base.Pow(k-1).Rat()) >= t {
		k--
	}
	v := base.Pow(k)
	if bitSize(v.Rat()) < t || (k > 1 && bitSize(base.Pow(k-1).Rat()) >= t) {
		return decimal.Decimal{}, 0, fmt.Errorf("k=%d is not the smallest with size >= %d", k, t)
	}
	return v, k, nil
}

type stat struct{ median, lo, hi time.Duration }

func measure(reps int, f func()) stat {
	ds := make([]time.Duration, reps)
	for i := range ds {
		start := time.Now()
		f()
		ds[i] = time.Since(start)
	}
	slices.Sort(ds)
	return stat{ds[len(ds)/2], ds[0], ds[len(ds)-1]}
}

func (s stat) String() string {
	return fmt.Sprintf("%10s [%s, %s]", s.median.Round(time.Microsecond), s.lo.Round(time.Microsecond), s.hi.Round(time.Microsecond))
}

type result struct {
	name       string
	t          int
	branch, mn stat
	bounded    bool // lleva la cota de 2x en 2^18 bits.
}

func (r result) ratio() float64 { return float64(r.mn.median) / float64(r.branch.median) }

func main() {
	reps := flag.Int("reps", 5, "repetitions per case")
	selfCheck := flag.Bool("self-check", false, "run main against main: the bound must fail")
	skip999 := flag.Bool("skip-999", false, "leave out Pow(999) at 2^16 bits")
	flag.Parse()
	if err := run(*reps, *selfCheck, *skip999); err != nil {
		fmt.Fprintln(os.Stderr, "costbench:", err)
		os.Exit(1)
	}
}

func run(reps int, selfCheck, skip999 bool) error {
	svc, err := ucum.NewExact()
	if err != nil {
		return err
	}
	rp, err := svc.CanonicalRat(big.NewRat(1, 1), "'")
	if err != nil {
		return err
	}
	base, err := decimalOf(rp.Value)
	if err != nil {
		return err
	}
	fmt.Printf("# base: exact value of ' (%d + %d bits), reps %d, self-check %v\n", rp.Value.Num().BitLen(), rp.Value.Denom().BitLen(), reps, selfCheck)
	milli, err := decimalOf(big.NewRat(1, 1000))
	if err != nil {
		return err
	}
	var results []result
	for _, t := range []int{1 << 16, 1 << 17, 1 << 18} {
		v, k, err := valueOfSize(base, t)
		if err != nil {
			return err
		}
		r := v.Rat()
		fmt.Printf("# T=2^%d: k=%d, input %d + %d bits\n", bitLen(t), k, r.Num().BitLen(), r.Denom().BitLen())
		bounded := t == 1<<18
		add := func(name string, bounded bool, branch, mn func()) {
			if selfCheck {
				branch = mn
			}
			res := result{name: name, t: t, branch: measure(reps, branch), mn: measure(reps, mn), bounded: bounded}
			results = append(results, res)
			fmt.Printf("%-18s T=2^%-2d branch %s  main %s  main/branch %6.2f\n", name, bitLen(t), res.branch, res.mn, res.ratio())
		}
		for _, e := range []int{3, 5, 7} {
			add(fmt.Sprintf("Pow(%d)", e), bounded && e != 999, func() { v.Pow(e) }, func() { mainPow(r, e) })
		}
		add("Mul by 1/1000", bounded, func() { v.Mul(milli) }, func() { new(big.Rat).Mul(r, big.NewRat(1, 1000)) })
		twin := new(big.Rat).Set(r)
		twinD, err := decimalOf(twin)
		if err != nil {
			return err
		}
		add("x.Mul(x) same ptr", false, func() { v.Mul(v) }, func() { new(big.Rat).Mul(r, r) })
		add("x.Mul(y) equal", bounded, func() { v.Mul(twinD) }, func() { new(big.Rat).Mul(r, twin) })
	}
	if !skip999 && !selfCheck {
		if err := pow999(base, reps); err != nil {
			return err
		}
	}
	return verdict(results, selfCheck)
}

// mainTimeout es lo que se espera a Pow(999) de main: el último multiplicación reduce
// con un máximo común divisor de números de 32 millones de bits, que tarda horas,
// así que se mide solo a la rama y se dice que main pasa del plazo. Va al final:
// la goroutine de main sigue corriendo y estorbaría a las demás mediciones.
const mainTimeout = 60 * time.Second

// pow999 mide Pow(999) a 2^16 bits en la rama, y en main con un plazo.
func pow999(base decimal.Decimal, reps int) error {
	v, _, err := valueOfSize(base, 1<<16)
	if err != nil {
		return err
	}
	r := v.Rat()
	branch := measure(reps, func() { v.Pow(999) })
	fmt.Printf("%-18s T=2^16 branch %s\n", "Pow(999)", branch)
	done := make(chan time.Duration, 1)
	go func() {
		start := time.Now()
		mainPow(r, 999)
		done <- time.Since(start)
	}()
	select {
	case d := <-done:
		fmt.Printf("%-18s T=2^16 main %s (one run), main/branch %6.2f\n", "Pow(999)", d.Round(time.Millisecond), float64(d)/float64(branch.median))
	case <-time.After(mainTimeout):
		fmt.Printf("%-18s T=2^16 main did not finish in %s (more than %.0fx the branch)\n", "Pow(999)", mainTimeout, float64(mainTimeout)/float64(branch.median))
	}
	return nil
}

func bitLen(t int) int {
	n := 0
	for ; t > 1; t >>= 1 {
		n++
	}
	return n
}

// verdict aplica la cota de 3d.4: en 2^18 bits, Pow, Mul por 1/1000 y el cuadrado
// de valores iguales en punteros distintos son al menos 2x más rápidos que en
// main. Con selfCheck la cota tiene que fallar.
func verdict(results []result, selfCheck bool) error {
	failed := false
	for _, r := range results {
		if r.bounded && r.ratio() < 2 {
			fmt.Printf("BOUND FAILED: %s at 2^%d bits is only %.2fx faster than main\n", r.name, bitLen(r.t), r.ratio())
			failed = true
		}
	}
	switch {
	case selfCheck && failed:
		fmt.Println("self-check ok: main does not meet the bound")
		return nil
	case selfCheck:
		return fmt.Errorf("self-check: main met the bound")
	case failed:
		return fmt.Errorf("the bound of 2x at 2^18 bits is not met")
	}
	fmt.Println("bound ok: at 2^18 bits Pow, Mul by 1/1000 and the equal-value square are at least 2x faster than main")
	return nil
}
