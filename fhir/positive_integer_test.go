package fhir_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
	"github.com/gofhir/ucum/v4/fhir"
)

// Plan 029: un entero en lugar de una unidad es positivo y sin signo (UCUM §8
// ■1 y ■2), también en los métodos de Comparator. Las posiciones están contadas
// a mano.
func TestPositiveIntegerNoComparatorMethodAccepts(t *testing.T) {
	c := newCmp(t)
	d, err := fhir.ParseDecimal("1")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		code   string
		offset int
		msg    string
		good   string
	}{
		{"0", 0, "must be a positive integer", "1"},
		{"g/0", 2, "must be a positive integer", "g"},
		{"-2", 0, "only an exponent may carry a sign", "1"},
		{"m/+2", 2, "only an exponent may carry a sign", "m"},
	} {
		bad := fhir.Quantity{Value: 1, Code: tc.code}
		good := fhir.Quantity{Value: 1, Code: tc.good}
		validation := func(what string, err error) {
			t.Helper()
			var ve *ucum.ValidationError
			if !errors.As(err, &ve) || ve.Code != tc.code || ve.Offset != tc.offset ||
				!strings.Contains(ve.Message, tc.msg) || errors.Is(err, ucum.ErrDivisionByZero) {
				t.Errorf("%s %q = %v, want the syntax error at %d", what, tc.code, err, tc.offset)
			}
		}
		conversion := func(what string, err error, from, to string) {
			t.Helper()
			var ce *ucum.ConversionError
			if !errors.As(err, &ce) || ce.From != from || ce.To != to ||
				!strings.Contains(ce.Message, tc.msg) || errors.Is(err, ucum.ErrDivisionByZero) {
				t.Errorf("%s %q = %v, want a ConversionError from %q to %q", what, tc.code, err, from, to)
			}
		}
		_, err := c.Compare(bad, good)
		validation("Compare first", err)
		_, err = c.Compare(good, bad)
		validation("Compare second", err)
		_, _, err = c.CanonicalKey(bad)
		validation("CanonicalKey", err)
		_, err = c.Comparable(bad, good)
		validation("Comparable first", err)
		_, err = c.Comparable(good, bad)
		validation("Comparable second", err)
		// Add y Sub convierten b a la unidad de a.
		_, err = c.Add(good, bad)
		conversion("Add", err, tc.code, tc.good)
		_, err = c.Add(bad, good)
		conversion("Add", err, tc.good, tc.code)
		_, err = c.Sub(good, bad)
		conversion("Sub", err, tc.code, tc.good)
		_, err = c.Sub(bad, good)
		conversion("Sub", err, tc.good, tc.code)
		_, err = c.ConvertDecimal(d, tc.code, tc.good)
		conversion("ConvertDecimal from", err, tc.code, tc.good)
		_, err = c.ConvertDecimal(d, tc.good, tc.code)
		conversion("ConvertDecimal to", err, tc.good, tc.code)
	}
}
