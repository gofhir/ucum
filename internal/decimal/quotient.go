package decimal

import "math/big"

// Quotient is num/den left unreduced, for a result that is only rounded.
//
// Reducing a big.Rat takes a GCD that is quadratic in its size, and a value that
// goes straight to a float64 does not need it. A Quotient owns its two integers:
// it shares no memory with the Rats it is built from or operated with.
type Quotient struct{ num, den *big.Int }

// NewQuotient returns r as a Quotient.
func NewQuotient(r *big.Rat) *Quotient {
	return &Quotient{new(big.Int).Set(r.Num()), new(big.Int).Set(r.Denom())}
}

// Mul multiplies q by r and returns q.
func (q *Quotient) Mul(r *big.Rat) *Quotient {
	q.num.Mul(q.num, r.Num())
	q.den.Mul(q.den, r.Denom())
	return q
}

// Quo divides q by r, which must not be zero, and returns q.
func (q *Quotient) Quo(r *big.Rat) *Quotient {
	q.num.Mul(q.num, r.Denom())
	q.den.Mul(q.den, r.Num())
	return q
}

// Sign returns -1, 0 or +1, the sign of q.
func (q *Quotient) Sign() int { return q.num.Sign() * q.den.Sign() }

// Float64 returns the float64 nearest to q, with ties to even, rounding once:
// what big.Rat.Float64 returns for the reduced fraction. A value too large for a
// float64 gives an infinity. It consumes q, which must not be used again.
//
// The bit lengths of the numerator and the denominator must differ by less than
// 2^31, the range of a big.Float exponent; past it the result can be wrong. The
// bounds of the engine (ucumerr.MaxValueBits) keep them far below.
func (q *Quotient) Float64() float64 {
	if q.num.Sign() == 0 {
		return 0
	}
	neg := q.num.Sign() != q.den.Sign()
	n, d := q.num.Abs(q.num), q.den.Abs(q.den)
	// Se desplaza uno de los dos para que la parte entera de n/d tenga 66 o 67
	// bits.
	shift := 66 - (n.BitLen() - d.BitLen())
	if shift > 0 {
		n.Lsh(n, uint(shift))
	} else {
		d.Lsh(d, uint(-shift))
	}
	var m, rem big.Int
	m.QuoRem(n, d, &rem)
	// Se baja a 64 bits, con el último pegajoso si se perdió algo. 64 son más
	// que 53+2, así que redondear desde aquí es redondear el valor exacto.
	drop := uint(m.BitLen() - 64)
	sticky := rem.Sign() != 0 || m.TrailingZeroBits() < drop
	top := rem.Rsh(&m, drop).Uint64()
	if sticky {
		top |= 1
	}
	var f big.Float
	f.SetPrec(64).SetUint64(top)
	f.SetMantExp(&f, int(drop)-shift)
	if neg {
		f.Neg(&f)
	}
	// El único redondeo, también en los subnormales.
	out, _ := f.Float64()
	return out
}
