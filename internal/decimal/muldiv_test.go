package decimal

import (
	"math/big"
	"math/rand"
	"testing"
)

// Plan 019: Mul, Div y Pow se comprueban contra big.Rat. Con big.Rat el resultado
// queda siempre en términos mínimos, con el signo en el numerador y el den
// positivo; Decimal tiene que dejar los mismos Num() y Denom(), no solo el mismo
// valor. Los tests son del paquete para leer d.val directamente: Rat() devuelve
// una copia y ocultaría que un resultado es el mismo Rat que un operando.

// mdBitSizes son los tamaños de los enteros al azar: de una palabra, de borde
// (63, 64, 65 bits) y de varias palabras.
var mdBitSizes = []int{1, 2, 7, 63, 64, 65, 127, 128, 129, 300, 700, 1500}

// mdInt devuelve un entero al azar de hasta bits bits, con signo al azar si
// signed.
func mdInt(rng *rand.Rand, bits int, signed bool) *big.Int {
	n := new(big.Int).Rand(rng, new(big.Int).Lsh(big.NewInt(1), uint(bits)))
	if signed && rng.Intn(2) == 0 {
		n.Neg(n)
	}
	return n
}

// mdRat arma un Rat reducido con numerador de nb bits y den de db bits.
func mdRat(rng *rand.Rand, nb, db int) *big.Rat {
	den := mdInt(rng, db, false)
	if den.Sign() == 0 {
		den.SetInt64(1)
	}
	return new(big.Rat).SetFrac(mdInt(rng, nb, true), den)
}

func mdDec(r *big.Rat) Decimal { return Decimal{new(big.Rat).Set(r)} }

// mdEdge son los operandos de borde: cero, uno, signos, den 1, términos
// no mínimos en la entrada (2/4), divisores comunes cruzados y números de
// varias palabras.
func mdEdge() []*big.Rat {
	big1 := new(big.Int).Lsh(big.NewInt(1), 200)
	return []*big.Rat{
		new(big.Rat),
		big.NewRat(1, 1),
		big.NewRat(-1, 1),
		big.NewRat(2, 4),
		big.NewRat(-2, 3),
		big.NewRat(9, 4),
		big.NewRat(2, 3),
		big.NewRat(7, 1),
		big.NewRat(-5, 1),
		big.NewRat(1, 1000),
		big.NewRat(1000, 1),
		big.NewRat(3, 1),
		big.NewRat(3, 2),
		big.NewRat(2, 5),
		new(big.Rat).SetInt(big1),
		new(big.Rat).SetFrac(big1, big.NewInt(3)),
		new(big.Rat).SetFrac(big.NewInt(3), big1),
		new(big.Rat).SetFrac(new(big.Int).Neg(big1), new(big.Int).Add(big1, big.NewInt(1))),
	}
}

// mdSnapshot es la copia profunda de un operando.
func mdSnapshot(d Decimal) *big.Rat { return new(big.Rat).Set(d.val) }

// mdCheck comprueba un resultado contra want: mismo Num() y Denom(), términos
// mínimos, den positivo, ningún operando compartido, y que mutar el
// numerador y el den del resultado no toque los operandos.
func mdCheck(t *testing.T, name string, got Decimal, want *big.Rat, operands ...Decimal) {
	t.Helper()
	if got.val == nil {
		t.Fatalf("%s: nil result", name)
	}
	if got.val.Num().Cmp(want.Num()) != 0 || got.val.Denom().Cmp(want.Denom()) != 0 {
		t.Fatalf("%s: got %v/%v, want %v/%v", name, got.val.Num(), got.val.Denom(), want.Num(), want.Denom())
	}
	if got.val.Denom().Sign() <= 0 {
		t.Fatalf("%s: denominator %v is not positive", name, got.val.Denom())
	}
	if g := new(big.Int).GCD(nil, nil, new(big.Int).Abs(got.val.Num()), got.val.Denom()); g.Cmp(big.NewInt(1)) != 0 && got.val.Sign() != 0 {
		t.Fatalf("%s: not in lowest terms, gcd %v", name, g)
	}
	for i, op := range operands {
		if got.val == op.val || got.val.Num() == op.val.Num() || got.val.Denom() == op.val.Denom() {
			t.Fatalf("%s: the result shares storage with operand %d", name, i)
		}
	}
}

// mdMutate pone el resultado patas arriba por el numerador y el den.
func mdMutate(d Decimal) {
	d.val.Num().Add(d.val.Num(), big.NewInt(12345))
	d.val.Denom().Add(d.val.Denom(), big.NewInt(54321))
}

// mdUnchanged comprueba que cada operando sigue igual a su copia.
func mdUnchanged(t *testing.T, name string, ops []Decimal, snaps []*big.Rat) {
	t.Helper()
	for i := range ops {
		if ops[i].val.Num().Cmp(snaps[i].Num()) != 0 || ops[i].val.Denom().Cmp(snaps[i].Denom()) != 0 {
			t.Fatalf("%s: operand %d changed to %v/%v, was %v/%v", name, i,
				ops[i].val.Num(), ops[i].val.Denom(), snaps[i].Num(), snaps[i].Denom())
		}
	}
}

// mdBinary corre Mul y Div sobre (a, b) y los compara con big.Rat.
func mdBinary(t *testing.T, a, b *big.Rat) {
	t.Helper()
	x, y := mdDec(a), mdDec(b)
	ops := []Decimal{x, y}
	snaps := []*big.Rat{mdSnapshot(x), mdSnapshot(y)}
	name := a.String() + " op " + b.String()
	if len(name) > 80 {
		name = name[:80]
	}

	m := x.Mul(y)
	mdCheck(t, "Mul "+name, m, new(big.Rat).Mul(a, b), x, y)
	mdMutate(m)
	mdUnchanged(t, "Mul "+name, ops, snaps)
	// El camino de los operandos grandes, forzado: con sus atajos (mismo puntero,
	// valores iguales, cero) a cualquier tamaño.
	lm := Decimal{mulLarge(x.val, y.val)}
	mdCheck(t, "mulLarge "+name, lm, new(big.Rat).Mul(a, b), x, y)
	mdMutate(lm)
	mdUnchanged(t, "mulLarge "+name, ops, snaps)
	// El camino de la cancelación cruzada, forzado: a cualquier tamaño tiene que
	// dar lo mismo, aunque el despacho lo use solo desde crossWords.
	cm := Decimal{crossMul(x.val, y.val)}
	mdCheck(t, "crossMul "+name, cm, new(big.Rat).Mul(a, b), x, y)
	mdMutate(cm)
	mdUnchanged(t, "crossMul "+name, ops, snaps)

	if b.Sign() != 0 {
		q := x.Div(y)
		mdCheck(t, "Div "+name, q, new(big.Rat).Quo(a, b), x, y)
		mdMutate(q)
		mdUnchanged(t, "Div "+name, ops, snaps)
		lq := Decimal{divLarge(x.val, y.val)}
		mdCheck(t, "divLarge "+name, lq, new(big.Rat).Quo(a, b), x, y)
		mdMutate(lq)
		mdUnchanged(t, "divLarge "+name, ops, snaps)
		cq := Decimal{crossDiv(x.val, y.val)}
		mdCheck(t, "crossDiv "+name, cq, new(big.Rat).Quo(a, b), x, y)
		mdMutate(cq)
		mdUnchanged(t, "crossDiv "+name, ops, snaps)
	}
}

func TestMulDivAgainstBigRatEdge(t *testing.T) {
	edge := mdEdge()
	for _, a := range edge {
		for _, b := range edge {
			mdBinary(t, a, b)
		}
	}
}

func TestMulDivAgainstBigRatRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(19))
	n := 0
	for _, nb := range mdBitSizes {
		for _, db := range mdBitSizes {
			for _, nb2 := range []int{1, 64, 700} {
				for _, db2 := range []int{1, 65, 1500} {
					for rep := 0; rep < 3; rep++ {
						mdBinary(t, mdRat(rng, nb, db), mdRat(rng, nb2, db2))
						n++
					}
				}
			}
		}
	}
	if n < 1000 {
		t.Fatalf("only %d pairs", n)
	}
}

// Operandos con divisores comunes cruzados: la cancelación cruzada tiene algo
// que cancelar en cada par.
func TestMulDivAgainstBigRatCrossFactors(t *testing.T) {
	rng := rand.New(rand.NewSource(20))
	for _, bits := range mdBitSizes {
		for rep := 0; rep < 20; rep++ {
			g1 := mdInt(rng, bits, false)
			g2 := mdInt(rng, bits, false)
			if g1.Sign() == 0 {
				g1.SetInt64(1)
			}
			if g2.Sign() == 0 {
				g2.SetInt64(1)
			}
			p, q, r, s := mdInt(rng, bits, true), mdInt(rng, bits, false), mdInt(rng, bits, true), mdInt(rng, bits, false)
			if q.Sign() == 0 {
				q.SetInt64(1)
			}
			if s.Sign() == 0 {
				s.SetInt64(1)
			}
			// a1/b1 = (p*g1)/(q*g2) y a2/b2 = (r*g2)/(s*g1): g1 y g2 cruzan.
			a := new(big.Rat).SetFrac(new(big.Int).Mul(p, g1), new(big.Int).Mul(q, g2))
			b := new(big.Rat).SetFrac(new(big.Int).Mul(r, g2), new(big.Int).Mul(s, g1))
			mdBinary(t, a, b)
		}
	}
}

// El mismo valor en dos Decimal distintos y el mismo Decimal dos veces: el
// cuadrado, el x/x y la identidad.
func TestMulDivSquareAndSelf(t *testing.T) {
	rng := rand.New(rand.NewSource(21))
	vals := mdEdge()
	for _, bits := range mdBitSizes {
		vals = append(vals, mdRat(rng, bits, bits), mdRat(rng, bits, 1))
	}
	for _, v := range vals {
		x := mdDec(v)
		same := x.Mul(x)
		mdCheck(t, "x*x "+v.String(), same, new(big.Rat).Mul(v, v), x)
		y := mdDec(v)
		twin := x.Mul(y)
		mdCheck(t, "x*y "+v.String(), twin, new(big.Rat).Mul(v, v), x, y)
		mdUnchanged(t, "square", []Decimal{x, y}, []*big.Rat{v, v})
		// Los atajos del camino grande, forzados: el mismo puntero, valores
		// iguales en punteros distintos, y x/x.
		for name, got := range map[string]*big.Rat{
			"mulLarge(x, x)": mulLarge(x.val, x.val), "mulLarge(x, y)": mulLarge(x.val, y.val), "square(x)": square(x.val),
		} {
			mdCheck(t, name+" "+v.String(), Decimal{got}, new(big.Rat).Mul(v, v), x, y)
		}
		if v.Sign() == 0 {
			continue
		}
		one := x.Div(x)
		mdCheck(t, "x/x "+v.String(), one, big.NewRat(1, 1), x)
		one = x.Div(y)
		mdCheck(t, "x/y "+v.String(), one, big.NewRat(1, 1), x, y)
		mdUnchanged(t, "self", []Decimal{x, y}, []*big.Rat{v, v})
		for name, got := range map[string]*big.Rat{"divLarge(x, x)": divLarge(x.val, x.val), "divLarge(x, y)": divLarge(x.val, y.val)} {
			mdCheck(t, name+" "+v.String(), Decimal{got}, big.NewRat(1, 1), x, y)
		}
	}
}

// mdPowWant eleva v a n por multiplicación repetida con big.Rat.
func mdPowWant(v *big.Rat, n int) *big.Rat {
	out := big.NewRat(1, 1)
	k := n
	if k < 0 {
		k = -k
	}
	for i := 0; i < k; i++ {
		out.Mul(out, v)
	}
	if n < 0 {
		out.Inv(out)
	}
	return out
}

func mdPow(t *testing.T, v *big.Rat, n int) {
	t.Helper()
	if v.Sign() == 0 && n < 0 {
		return
	}
	x := mdDec(v)
	snap := mdSnapshot(x)
	name := v.String()
	if len(name) > 60 {
		name = name[:60]
	}
	got := x.Pow(n)
	mdCheck(t, "Pow "+name, got, mdPowWant(v, n), x)
	mdMutate(got)
	mdUnchanged(t, "Pow "+name, []Decimal{x}, []*big.Rat{snap})
	// Una segunda consulta con el operando ya usado da lo mismo.
	again := x.Pow(n)
	mdCheck(t, "Pow again "+name, again, mdPowWant(v, n), x)
}

func TestPowAgainstBigRat(t *testing.T) {
	exps := []int{0, 1, 2, 3, 4, 5, 7, 10, 31, 100, -1, -2, -3, -7, -10, -100}
	for _, v := range mdEdge() {
		for _, n := range exps {
			mdPow(t, v, n)
		}
	}
	rng := rand.New(rand.NewSource(22))
	for _, nb := range []int{1, 7, 64, 129, 700} {
		for _, db := range []int{1, 7, 65, 300} {
			for _, n := range []int{0, 1, 2, 3, 5, 9, -1, -2, -3, -6} {
				mdPow(t, mdRat(rng, nb, db), n)
			}
		}
	}
}

// Pow(0) y Pow(1): con 1 el resultado no puede ser el propio operando, porque
// el caché del servicio usa el Rat.
func TestPowZeroAndOneDoNotAlias(t *testing.T) {
	x := mdDec(big.NewRat(-22, 7))
	snap := mdSnapshot(x)
	for _, n := range []int{0, 1, -1} {
		got := x.Pow(n)
		mdMutate(got)
		mdUnchanged(t, "Pow", []Decimal{x}, []*big.Rat{snap})
	}
	// Una base cero con exponente positivo es cero.
	if z := FromInt(0).Pow(3); !z.IsZero() || z.val.Denom().Cmp(big.NewInt(1)) != 0 {
		t.Errorf("0^3 = %v/%v", z.val.Num(), z.val.Denom())
	}
}

// El resultado de una operación y el de una segunda con el mismo operando son
// independientes: mutar uno no cambia al otro.
func TestResultsAreIndependent(t *testing.T) {
	x := mdDec(big.NewRat(-9, 4))
	y := mdDec(big.NewRat(2, 3))
	a := x.Mul(y)
	b := x.Mul(y)
	mdMutate(a)
	mdCheck(t, "second Mul", b, big.NewRat(-3, 2), x, y)
	c := x.Div(y)
	d := x.Div(y)
	mdMutate(c)
	mdCheck(t, "second Div", d, big.NewRat(-27, 8), x, y)
	e := x.Pow(2)
	f := x.Pow(2)
	mdMutate(e)
	mdCheck(t, "second Pow", f, big.NewRat(81, 16), x)
}

// Los resultados de Mul, Div y Pow pasan por Rat(), Float64 y String sin
// cambiar el valor.
func TestResultReadsBack(t *testing.T) {
	x := mdDec(big.NewRat(-1, 3))
	got := x.Pow(-3)
	if got.Rat().Cmp(big.NewRat(-27, 1)) != 0 {
		t.Errorf("(-1/3)^-3 = %v", got.Rat())
	}
	if got.Float64() != -27 || got.String() != "-27" || got.Sign() != -1 {
		t.Errorf("(-1/3)^-3 reads %v %q %d", got.Float64(), got.String(), got.Sign())
	}
}

// Dividir por cero, y elevar cero a un exponente negativo, siguen entrando en
// pánico como big.Rat: el llamador tiene que comprobarlo antes.
func TestDivisionByZeroStillPanics(t *testing.T) {
	zero := FromInt(0)
	large := mdDec(wordsRat(rand.New(rand.NewSource(26)), crossWords, crossWords))
	for name, f := range map[string]func(){
		"DivLarge": func() { large.Div(zero) },
		"Div":      func() { FromInt(3).Div(zero) },
		"DivZero":  func() { zero.Div(zero) },
		"Pow":      func() { zero.Pow(-2) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

// Rat devuelve una copia: mutarla no cambia el Decimal.
func TestRatReturnsACopy(t *testing.T) {
	x := mdDec(big.NewRat(-22, 7))
	r := x.Rat()
	mdMutate(Decimal{r})
	if x.val.Num().Cmp(big.NewInt(-22)) != 0 || x.val.Denom().Cmp(big.NewInt(7)) != 0 {
		t.Errorf("mutating Rat() changed the value to %v", x.val)
	}
}
