package fhir_test

import (
	"errors"
	"math"
	"math/big"
	"testing"

	"github.com/gofhir/ucum/v4"
	"github.com/gofhir/ucum/v4/fhir"
)

// Plan 024 §0a.6, §0a.7, §0a.9: el tope del valor del llamador (MaxInputBits =
// 16 384 bits) en las tres funciones de fhir que pasan por la API exacta. El
// tamaño de un racional es bits(num) + bits(den), con 1 para el den de un
// entero: 2^16382 son 16 383 + 1 = 16 384 y pasa; 2^16383, 16 385, no;
// 1/2^16383 son 1 + 16 384; (2^8192+1)/2^8192 son 8 193 + 8 193; 2^8191 sobre
// 2^8192-1 son 8 192 + 8 192 y pasa.

func pow2(k int) *big.Int { return new(big.Int).Lsh(big.NewInt(1), uint(k)) }

func edgeValues() (pass, fail []*big.Rat) {
	pass = []*big.Rat{
		new(big.Rat).SetInt(pow2(16382)),
		new(big.Rat).SetFrac(pow2(8191), new(big.Int).Sub(pow2(8192), big.NewInt(1))),
	}
	fail = []*big.Rat{
		new(big.Rat).SetInt(pow2(16383)),
		new(big.Rat).SetFrac(big.NewInt(1), pow2(16383)),
		new(big.Rat).SetFrac(new(big.Int).Add(pow2(8192), big.NewInt(1)), pow2(8192)),
	}
	return pass, fail
}

func newCmp(t testing.TB) *fhir.Comparator {
	t.Helper()
	c, err := fhir.NewComparator()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func tooLarge(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("%s: error = %v, want ErrValueTooLarge", what, err)
	}
	var ce *ucum.ConversionError
	var ve *ucum.ValidationError
	if errors.As(err, &ce) || errors.As(err, &ve) {
		t.Errorf("%s: %v is a ConversionError or ValidationError", what, err)
	}
}

func TestValueBoundFHIREdges(t *testing.T) {
	c := newCmp(t)
	pass, fail := edgeValues()
	ref := fhir.Quantity{Value: 1, Code: "m"}
	for _, v := range pass {
		q := fhir.Quantity{Exact: v, Code: "m"}
		// 2^16382 no cabe en float64: ErrOutOfRange es el resultado de siempre,
		// no el tope.
		if code, val, err := c.CanonicalKey(q); errors.Is(err, ucum.ErrValueTooLarge) ||
			(err == nil && code != "m") || (err != nil && !errors.Is(err, ucum.ErrOutOfRange)) {
			t.Errorf("CanonicalKey(at the limit) = %q, %v, %v", code, val, err)
		}
		if _, err := c.Compare(q, ref); err != nil {
			t.Errorf("Compare(at the limit) = %v, want none", err)
		}
		d := fhir.NewDecimal(v, 3)
		if out, err := c.ConvertDecimal(d, "m", "m"); err != nil || out.Rat().Cmp(v) != 0 {
			t.Errorf("ConvertDecimal(at the limit) = %v, %v", out, err)
		}
	}
	for _, v := range fail {
		q := fhir.Quantity{Exact: v, Code: "m"}
		_, _, err := c.CanonicalKey(q)
		tooLarge(t, "CanonicalKey", err)
		_, err = c.Compare(q, ref)
		tooLarge(t, "Compare (first)", err)
		_, err = c.Compare(ref, q)
		tooLarge(t, "Compare (second)", err)
		_, err = c.Compare(q, q)
		tooLarge(t, "Compare (both)", err)
		_, err = c.ConvertDecimal(fhir.NewDecimal(v, 3), "m", "m")
		tooLarge(t, "ConvertDecimal", err)
	}
	// 1e5000 (16 611 bits) convertía y da el tope por ConvertRat.
	d, err := fhir.ParseDecimal("1e5000")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.ConvertDecimal(d, "m", "m")
	tooLarge(t, "ConvertDecimal(1e5000)", err)
}

// §0a.9: el valor se chequea antes que los códigos, que ErrNotRational y que la
// división por cero; Compare mira los dos operandos antes de elegir el camino.
func TestValueBoundFHIRPrecedence(t *testing.T) {
	c := nfComparator(t)
	huge := new(big.Rat).SetInt(pow2(16383))
	small := big.NewRat(1, 3)
	for _, code := range []string{"m/", "m/[zero]", "[pH]", "xyz", "Cel"} {
		q := fhir.Quantity{Exact: huge, Code: code}
		_, _, err := c.CanonicalKey(q)
		tooLarge(t, "CanonicalKey "+code, err)
		_, err = c.ConvertDecimal(fhir.NewDecimal(huge, 3), code, "m")
		tooLarge(t, "ConvertDecimal from "+code, err)
		_, err = c.ConvertDecimal(fhir.NewDecimal(huge, 3), "m", code)
		tooLarge(t, "ConvertDecimal to "+code, err)
		// El grande en el segundo operando y un código inválido en el primero, y al revés.
		_, err = c.Compare(fhir.Quantity{Exact: small, Code: code}, fhir.Quantity{Exact: huge, Code: "m"})
		tooLarge(t, "Compare (invalid first, large second) "+code, err)
		_, err = c.Compare(fhir.Quantity{Exact: huge, Code: "m"}, fhir.Quantity{Exact: small, Code: code})
		tooLarge(t, "Compare (large first, invalid second) "+code, err)
		_, err = c.Compare(fhir.Quantity{Exact: huge, Code: code}, fhir.Quantity{Exact: small, Code: "m"})
		tooLarge(t, "Compare (large and invalid first) "+code, err)
	}
	// Sin el valor grande cada código da su error: el chequeo no los tapa.
	if _, _, err := c.CanonicalKey(fhir.Quantity{Exact: small, Code: "m/[zero]"}); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("CanonicalKey(m/[zero]) = %v, want ErrDivisionByZero", err)
	}
	if _, err := c.Compare(fhir.Quantity{Exact: small, Code: "m/"}, fhir.Quantity{Exact: small, Code: "m"}); err == nil || errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("Compare(m/) = %v, want the syntax error", err)
	}
}

// §0a.6: en fhir, checkSystems y checkFinite van antes del tope del valor.
func TestValueBoundFHIRAfterSystemsAndFinite(t *testing.T) {
	c := newCmp(t)
	huge := new(big.Rat).SetInt(pow2(16383))
	foreign := fhir.Quantity{Value: 1, Code: "m", System: "http://snomed.info/sct"}
	nan := fhir.Quantity{Value: math.NaN(), Code: "m"}
	bigQ := fhir.Quantity{Exact: huge, Code: "m"}
	for _, pair := range [][2]fhir.Quantity{{foreign, bigQ}, {bigQ, foreign}} {
		if _, err := c.Compare(pair[0], pair[1]); !errors.Is(err, fhir.ErrNotUCUMSystem) {
			t.Errorf("Compare(foreign system, huge value) = %v, want ErrNotUCUMSystem", err)
		}
	}
	if _, _, err := c.CanonicalKey(fhir.Quantity{Exact: huge, Code: "m", System: "http://snomed.info/sct"}); !errors.Is(err, fhir.ErrNotUCUMSystem) {
		t.Errorf("CanonicalKey(foreign system, huge value) = %v, want ErrNotUCUMSystem", err)
	}
	for _, pair := range [][2]fhir.Quantity{{nan, bigQ}, {bigQ, nan}} {
		if _, err := c.Compare(pair[0], pair[1]); !errors.Is(err, fhir.ErrNotFinite) {
			t.Errorf("Compare(NaN, huge value) = %v, want ErrNotFinite", err)
		}
	}
}

// laxService es un ExactService ajeno que no acota nada: devuelve el valor tal
// cual. NewComparatorWith acepta cualquiera, y el tope del valor es de fhir, no
// de quien lo respalda (plan 024 §0a.6).
type laxService struct{ ucum.ExactService }

func (laxService) ConvertRat(v *big.Rat, _, _ string) (*big.Rat, error) {
	return new(big.Rat).Set(v), nil
}

func (laxService) CanonicalRat(v *big.Rat, _ string) (ucum.RatPair, error) {
	return ucum.RatPair{Value: new(big.Rat).Set(v), Code: "m"}, nil
}

func TestValueBoundFHIRDoesNotRelyOnTheService(t *testing.T) {
	backing, err := ucum.NewExact()
	if err != nil {
		t.Fatal(err)
	}
	c := fhir.NewComparatorWith(laxService{backing})
	pass, fail := edgeValues()
	ref := fhir.Quantity{Value: 1, Code: "m"}
	for _, v := range pass {
		q := fhir.Quantity{Exact: v, Code: "m"}
		if _, _, err := c.CanonicalKey(q); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("CanonicalKey(at the limit) = %v", err)
		}
		if _, err := c.Compare(q, ref); errors.Is(err, ucum.ErrValueTooLarge) {
			t.Errorf("Compare(at the limit) = %v", err)
		}
		if _, err := c.ConvertDecimal(fhir.NewDecimal(v, 3), "m", "m"); err != nil {
			t.Errorf("ConvertDecimal(at the limit) = %v", err)
		}
	}
	for _, v := range fail {
		q := fhir.Quantity{Exact: v, Code: "m"}
		_, _, err := c.CanonicalKey(q)
		tooLarge(t, "CanonicalKey", err)
		_, err = c.Compare(ref, q)
		tooLarge(t, "Compare", err)
		_, err = c.ConvertDecimal(fhir.NewDecimal(v, 3), "m", "m")
		tooLarge(t, "ConvertDecimal", err)
	}
}
