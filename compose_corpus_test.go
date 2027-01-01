package ucum_test

import (
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// commonCodes are the codes of the FHIR ucum-common value set.
func commonCodes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("fhir/ucum-common.tsv")
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, line := range strings.Split(string(raw), "\n") {
		if code, _, _ := strings.Cut(line, "\t"); code != "" && !strings.HasPrefix(code, "#") {
			codes = append(codes, code)
		}
	}
	return codes
}

var (
	annotationRE = regexp.MustCompile(`\{[^}]*\}`)
	exponentRE   = regexp.MustCompile(`^(.*?[^0-9+-])([+-]?\d+)$`)
)

// textAtoms reads a code over its text, without the parser of the library: the
// net exponent of each atom, as spelled with its prefix, and the product of the
// numbers. It reads chains of "." and "/" and one parenthesized group after a
// solidus, which is what the official codes without nesting and the composed
// codes use; ok is false for anything else.
func textAtoms(code string, sign int, atoms map[string]int, number *big.Rat) (ok bool) {
	code = annotationRE.ReplaceAllString(code, "")
	next, start, brackets, parens := sign, 0, 0, 0
	for i := 0; i <= len(code); i++ {
		var c byte
		if i < len(code) {
			c = code[i]
		}
		switch {
		case c == '[':
			brackets++
		case c == ']':
			brackets--
		case brackets > 0:
		case c == '(':
			parens++
		case c == ')':
			parens--
		case parens == 0 && (c == '.' || c == '/' || i == len(code)):
			if !textToken(code[start:i], next, atoms, number) {
				return false
			}
			start, next = i+1, sign
			if c == '/' {
				next = -sign
			}
		}
	}
	return true
}

func textToken(token string, sign int, atoms map[string]int, number *big.Rat) bool {
	if inner, ok := strings.CutPrefix(token, "("); ok {
		inner, ok = strings.CutSuffix(inner, ")")
		return ok && !strings.HasPrefix(inner, "/") && textAtoms(inner, sign, atoms, number)
	}
	if token == "" { // an annotation alone, or a leading solidus
		return true
	}
	if n, ok := new(big.Rat).SetString(token); ok {
		if sign < 0 {
			n.Inv(n)
		}
		number.Mul(number, n)
		return true
	}
	exp := 1
	if m := exponentRE.FindStringSubmatch(token); m != nil {
		n, err := strconv.Atoi(m[2])
		if err != nil {
			return false
		}
		token, exp = m[1], n
	}
	atoms[token] += sign * exp
	return true
}

// specialAtoms reads from the XML every spelling of a special unit, alone or
// with a prefix.
func specialAtoms(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile("internal/essence/ucum-essence.xml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Prefixes []struct {
			Code string `xml:"Code,attr"`
		} `xml:"prefix"`
		Units []struct {
			Code    string `xml:"Code,attr"`
			Special string `xml:"isSpecial,attr"`
			Metric  string `xml:"isMetric,attr"`
		} `xml:"unit"`
	}
	// The file declares US-ASCII, which encoding/xml does not read by itself.
	text := strings.Replace(string(raw), `encoding="ascii"`, `encoding="UTF-8"`, 1)
	if err := xml.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	special := map[string]bool{}
	for _, u := range doc.Units {
		if u.Special != "yes" {
			continue
		}
		special[u.Code] = true
		if u.Metric == "yes" {
			for _, p := range doc.Prefixes {
				special[p.Code+u.Code] = true
			}
		}
	}
	if !special["Cel"] || !special["dB"] || !special["[pH]"] {
		t.Fatalf("the list of special units is incomplete: %v", special)
	}
	return special
}

// hasSpecial reports whether the text of a code names a special unit.
func hasSpecial(code string, special map[string]bool) bool {
	code = annotationRE.ReplaceAllString(code, "")
	brackets, start := 0, 0
	for i := 0; i <= len(code); i++ {
		if i < len(code) {
			switch c := code[i]; {
			case c == '[':
				brackets++
				continue
			case c == ']':
				brackets--
				continue
			case brackets > 0 || !strings.ContainsRune("./()", rune(c)):
				continue
			}
		}
		token := code[start:i]
		start = i + 1
		if m := exponentRE.FindStringSubmatch(token); m != nil {
			token = m[1]
		}
		if special[token] {
			return true
		}
	}
	return false
}

// canonicalForm is the exact canonical value of one code and the exponents of
// its canonical unit.
type canonicalForm struct {
	value *big.Rat
	units map[string]int
}

type corpus struct {
	t     *testing.T
	exact ucum.ExactService
	seen  map[string]canonicalForm
}

func newCorpus(t *testing.T) *corpus {
	t.Helper()
	exact, err := ucum.NewExact()
	if err != nil {
		t.Fatal(err)
	}
	return &corpus{t: t, exact: exact, seen: map[string]canonicalForm{}}
}

func (c *corpus) canonical(code string) (canonicalForm, error) {
	if f, ok := c.seen[code]; ok {
		return f, nil
	}
	pair, err := c.exact.CanonicalRat(big.NewRat(1, 1), code)
	if err != nil {
		return canonicalForm{}, err
	}
	f := canonicalForm{value: pair.Value, units: map[string]int{}}
	if !textAtoms(pair.Code, 1, f.units, big.NewRat(1, 1)) {
		return canonicalForm{}, fmt.Errorf("canonical unit %q", pair.Code)
	}
	c.seen[code] = f
	return f, nil
}

// check reports why got is not worth a*b, or a/b, exactly and in the same
// canonical unit.
func (c *corpus) check(a, b string, div bool, got string) error {
	fa, err := c.canonical(a)
	if err != nil {
		return err
	}
	fb, err := c.canonical(b)
	if err != nil {
		return err
	}
	fg, err := c.canonical(got)
	if err != nil {
		return err
	}
	sign, value := 1, new(big.Rat)
	if div {
		sign, value = -1, value.Quo(fa.value, fb.value)
	} else {
		value.Mul(fa.value, fb.value)
	}
	if value.Cmp(fg.value) != 0 {
		return fmt.Errorf("%q is worth %s, want %s", got, fg.value.RatString(), value.RatString())
	}
	units := maps.Clone(fa.units)
	for u, e := range fb.units {
		units[u] += sign * e
	}
	maps.DeleteFunc(units, func(_ string, e int) bool { return e == 0 })
	if !maps.Equal(units, fg.units) {
		return fmt.Errorf("%q has canonical unit %v, want %v", got, fg.units, units)
	}
	return nil
}

func TestComposeCorpusCheckSeesAWrongUnit(t *testing.T) {
	c := newCorpus(t)
	if err := c.check("m", "s", true, "m/s"); err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{"m/m", "m.s", "km/s"} {
		if c.check("m", "s", true, wrong) == nil {
			t.Errorf("the check accepts %q for m / s", wrong)
		}
	}
}

// atomsOf is the atoms of a composition as its text shows them.
func atomsOf(code string) (map[string]int, *big.Rat, bool) {
	atoms, number := map[string]int{}, big.NewRat(1, 1)
	ok := textAtoms(code, 1, atoms, number)
	maps.DeleteFunc(atoms, func(_ string, e int) bool { return e == 0 })
	return atoms, number, ok
}

// checkShape looks at the text of a composed code: the operands' own atoms, no
// negative exponent, and a fixed point of composing with "1".
func checkShape(composer ucum.UnitComposer, a, b string, sign int, got string) error {
	if !strings.Contains(a+b, "(") {
		want, number := map[string]int{}, big.NewRat(1, 1)
		if !textAtoms(a, 1, want, number) || !textAtoms(b, sign, want, number) {
			return errors.New("cannot read the operands")
		}
		maps.DeleteFunc(want, func(_ string, e int) bool { return e == 0 })
		atoms, n, ok := atomsOf(got)
		if !ok || !maps.Equal(atoms, want) || n.Cmp(number) != 0 {
			return fmt.Errorf("%q has atoms %v and number %v, want %v and %v", got, atoms, n, want, number)
		}
	}
	for _, token := range strings.FieldsFunc(got, func(r rune) bool { return strings.ContainsRune("./()", r) }) {
		m := exponentRE.FindStringSubmatch(token)
		if len(m) == 3 && strings.HasPrefix(m[2], "-") {
			return fmt.Errorf("%q has a negative exponent", got)
		}
	}
	again, err := composer.ComposeProduct(got, "1")
	if err != nil {
		return fmt.Errorf("%q composed with 1: %w", got, err)
	}
	if again != got {
		return fmt.Errorf("%q composed with 1 is %q", got, again)
	}
	return nil
}

// Over the official codes: the composed code is worth exactly the product or the
// quotient of the operands, in the same canonical unit, and is written in their
// atoms. A pair is refused exactly when one of them names a special unit.
//
// All pairs are 1.4 million, so each code is paired, on both sides, with the
// codes at fixed distances from it.
func TestComposeCommonCodes(t *testing.T) {
	codes, special := commonCodes(t), specialAtoms(t)
	if len(codes) != 848 {
		t.Fatalf("%d codes, want 848", len(codes))
	}
	c := newCorpus(t)
	comp := composer(t, c.exact)
	distances := []int{0, 1, 2, 7, 31, 101, 211, 317, 424, 509, 613, 727}
	var composed, refused int
	left, right := map[string]bool{}, map[string]bool{}
	for i, a := range codes {
		for _, d := range distances {
			b := codes[(i+d)%len(codes)]
			for _, div := range []bool{false, true} {
				op, sign := comp.ComposeProduct, 1
				if div {
					op, sign = comp.ComposeQuotient, -1
				}
				got, err := op(a, b)
				if hasSpecial(a, special) || hasSpecial(b, special) {
					if !errors.Is(err, ucum.ErrNotComposable) {
						t.Fatalf("%q, %q (div=%v) = %q, %v; want a refusal", a, b, div, got, err)
					}
					refused++
					continue
				}
				if err != nil {
					t.Fatalf("%q, %q (div=%v): %v", a, b, div, err)
				}
				left[a], right[b] = true, true
				composed++
				if err := c.check(a, b, div, got); err != nil {
					t.Fatalf("%q, %q (div=%v): %v", a, b, div, err)
				}
				if err := checkShape(comp, a, b, sign, got); err != nil {
					t.Fatalf("%q, %q (div=%v): %v", a, b, div, err)
				}
				if a == b && div && got != "1" {
					t.Fatalf("%q / itself = %q", a, got)
				}
				if !div {
					swapped, err := comp.ComposeProduct(b, a)
					x, xn, _ := atomsOf(got)
					y, yn, _ := atomsOf(swapped)
					if err != nil || !maps.Equal(x, y) || xn.Cmp(yn) != 0 {
						t.Fatalf("%q.%q = %q but swapped %q, %v", a, b, got, swapped, err)
					}
				}
			}
		}
	}
	plain := map[string]bool{} // the value set repeats a few codes
	for _, code := range codes {
		if !hasSpecial(code, special) {
			plain[code] = true
		}
	}
	t.Logf("composed %d pairs and refused %d", composed, refused)
	if composed == 0 || refused == 0 {
		t.Fatalf("composed %d pairs and refused %d", composed, refused)
	}
	if !maps.Equal(left, plain) || !maps.Equal(right, plain) || !slices.Contains(codes, "Cel") {
		t.Fatalf("covered %d left and %d right of %d codes", len(left), len(right), len(plain))
	}
}
