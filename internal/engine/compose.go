package engine

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// Composing writes the unit of a product or a quotient in the operands' atoms,
// without computing values. It is not productUnit: here an atom is a unit with
// its prefix (mL and L are not merged) and an arbitrary unit is one more atom.

// composedAtom is an atom of a composition: the unit and the prefix of the
// model, not their spelling, which a custom XML can repeat.
type composedAtom struct {
	unit     *model.Unit
	prefix   *model.Prefix
	exponent int
}

// composition holds the atoms in the order they first appear (those left at
// exponent zero too) and the product of the numbers.
type composition struct {
	atoms  []composedAtom
	number *big.Rat
}

func newComposition() *composition {
	return &composition{number: big.NewRat(1, 1)}
}

// add flattens t into c with its exponents times sign. It returns the first
// special unit it meets: they are refused before canceling, since Cel/min times
// min cannot give Cel, which is read with its offset.
func (c *composition) add(t *expr.Term, sign int) *model.Unit {
	for ; t != nil; t = t.Term {
		switch v := t.Comp.(type) {
		case *expr.Term:
			if u := c.add(v, sign); u != nil {
				return u
			}
		case *expr.Factor:
			// An annotation parses as the factor 1. The parser rejects a 0.
			f := new(big.Rat).SetInt64(int64(v.Value))
			if sign < 0 {
				decimal.QuoRat(c.number, c.number, f)
			} else {
				decimal.MulRat(c.number, c.number, f)
			}
		case *expr.Symbol:
			if v.Unit.IsSpecial {
				return v.Unit
			}
			c.addAtom(v.Unit, v.Prefix, sign*v.Exponent)
		}
		// What follows a division takes the opposite sign.
		if t.Op == expr.OpDivision {
			sign = -sign
		}
	}
	return nil
}

// addAtom adds the exponent to the atom. It cannot overflow: a code has fewer
// than MaxCodeLength atoms, each with an exponent of at most MaxExponent.
func (c *composition) addAtom(u *model.Unit, pfx *model.Prefix, exponent int) {
	if f := c.find(u, pfx); f != nil {
		f.exponent += exponent
		return
	}
	c.atoms = append(c.atoms, composedAtom{unit: u, prefix: pfx, exponent: exponent})
}

func (c *composition) find(u *model.Unit, pfx *model.Prefix) *composedAtom {
	for i := range c.atoms {
		if f := &c.atoms[i]; f.unit == u && f.prefix == pfx {
			return f
		}
	}
	return nil
}

// same reports whether c and o have the same atoms, exponents and number, in
// any order.
func (c *composition) same(o *composition) bool {
	return c.number.Cmp(o.number) == 0 && c.within(o) && o.within(c)
}

func (c *composition) within(o *composition) bool {
	for _, f := range c.atoms {
		if f.exponent == 0 {
			continue
		}
		if g := o.find(f.unit, f.prefix); g == nil || g.exponent != f.exponent {
			return false
		}
	}
	return true
}

// codeWriter collects the numerator and the denominator of a composed code and
// the length they will have once joined.
type codeWriter struct {
	num, den []string
	size     int
}

// add appends a part, given in pieces, to the denominator if den, else to the
// numerator. The length is checked before the pieces are joined: in a custom XML
// a short spelling can be written with a very long one.
func (w *codeWriter) add(den bool, pieces ...string) error {
	side := &w.num
	if den {
		side = &w.den
	}
	for _, s := range pieces {
		w.size += len(s)
	}
	switch {
	case den && len(w.den) == 0:
		w.size++ // "/"
	case den && len(w.den) == 1:
		w.size += 3 // "." and the parentheses
	case len(*side) > 0:
		w.size++ // "."
	}
	if w.size > ucumerr.MaxCodeLength {
		return fmt.Errorf("%w: the limit is %d bytes", ucumerr.ErrCodeTooLong, ucumerr.MaxCodeLength)
	}
	*side = append(*side, strings.Join(pieces, ""))
	return nil
}

// String joins the two sides, with parentheses around a denominator of several
// parts, and "1" for nothing at all.
func (w *codeWriter) String() string {
	code := strings.Join(w.num, ".")
	switch len(w.den) {
	case 0:
		if code == "" {
			return "1"
		}
		return code
	case 1:
		return code + "/" + w.den[0]
	default:
		return code + "/(" + strings.Join(w.den, ".") + ")"
	}
}

// code writes the composition: the numerator, its number first, then the
// denominator; exponents are always positive.
func (c *composition) code() (string, error) {
	var w codeWriter
	for i, n := range []*big.Int{c.number.Num(), c.number.Denom()} {
		if n.IsInt64() && n.Int64() == 1 {
			continue
		}
		if err := w.add(i == 1, n.String()); err != nil {
			return "", err
		}
	}
	for _, f := range c.atoms {
		den, exp := false, f.exponent
		switch {
		case exp == 0:
			continue
		case exp < 0:
			den, exp = true, -exp
		}
		var prefix, power string
		if f.prefix != nil {
			prefix = f.prefix.Code
		}
		if exp != 1 {
			power = strconv.Itoa(exp)
		}
		if err := w.add(den, prefix, f.unit.Code, power); err != nil {
			return "", err
		}
	}
	return w.String(), nil
}

// ComposeProduct writes the unit of a product of quantities in left and right in
// the atoms of the two codes.
func (s *Service) ComposeProduct(left, right string) (string, error) {
	code, err := s.compose(left, right, 1)
	return code, composeError("ComposeProduct", left, right, err)
}

// ComposeQuotient writes the unit of a quotient of a quantity in left by one in
// right in the atoms of the two codes.
func (s *Service) ComposeQuotient(left, right string) (string, error) {
	code, err := s.compose(left, right, -1)
	return code, composeError("ComposeQuotient", left, right, err)
}

// composeError names the operation in an error of the composition. That of an
// operand is already a ValidationError naming its code.
func composeError(method, left, right string, err error) error {
	var ve *ucumerr.ValidationError
	if err == nil || errors.As(err, &ve) {
		return err
	}
	return fmt.Errorf("ucum: %s(%q, %q): %w", method, left, right, err)
}

// compose is left times right raised to sign. Both codes are parsed before
// anything else, and the code written is read back.
func (s *Service) compose(left, right string, sign int) (string, error) {
	t1, t2, bad, err := s.parsePair(left, right)
	if err != nil {
		return "", ucumerr.Validation(bad, err)
	}
	c := newComposition()
	special := c.add(t1, 1)
	if special == nil {
		special = c.add(t2, sign)
	}
	if special != nil {
		return "", fmt.Errorf("%w: %.64q is a special unit", ucumerr.ErrNotComposable, special.Code)
	}
	code, err := c.code()
	if err != nil {
		return "", fmt.Errorf("%w: %w", ucumerr.ErrNotComposable, err)
	}
	// The code is written in case-sensitive atoms, whatever the vocabulary of
	// the service, and read back in that one. A code that does not read as the
	// composition is not returned: an exponent or a number that does not fit,
	// or, in a custom XML, a spelling that names another atom.
	t, err := s.defParser.Parse(code)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ucumerr.ErrNotComposable, err)
	}
	back := newComposition()
	if back.add(t, 1) != nil || !back.same(c) {
		return "", fmt.Errorf("%w: %q does not read back as the composition", ucumerr.ErrNotComposable, code)
	}
	return code, nil
}
