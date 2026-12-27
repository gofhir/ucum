package engine

import (
	"errors"
	"math"
	"math/bits"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// Plan 024: la cota de un código llega antes que el exponente, así que un
// servicio no alcanza ErrExponentTooLarge (un exponente que desborda un int pide
// una cota de al menos 2^(w-1) con w el ancho de int). Las funciones que lo
// detectan quedan como defensa y se prueban aquí sobre ellas, con la aritmética
// de los esperados escrita a mano sobre half (en 64 bits 2^62) y math.MinInt.

// Con el ancho de int de la plataforma: half es 2^(w-2), la mitad de lo que cabe
// en un entero positivo más uno, y quarter es 2^(w-3). Así los casos significan
// lo mismo en 32 y en 64 bits.
const (
	half      = math.MaxInt/2 + 1
	quarter   = half / 2
	halfWidth = bits.UintSize / 2
)

func canonicalOf2(exp int) *model.Canonical {
	return &model.Canonical{
		Value: decimal.FromInt(1),
		Units: []model.CanonicalUnit{{Base: &model.BaseUnit{Code: "m"}, Exponent: exp}},
	}
}

func TestExponentDefenseMulExponent(t *testing.T) {
	cases := []struct {
		a, b int
		want int
		ok   bool
	}{
		{quarter, 2, half, true},
		{half, 2, 0, false},           // 2·half no cabe.
		{half, -2, math.MinInt, true}, // -2·half = MinInt cabe.
		{math.MinInt, -1, 0, false},   // 2·half no cabe.
		{math.MinInt, 2, 0, false},    // -4·half no cabe.
		{math.MinInt, 0, 0, true},     // u^0: sin dividir por cero.
		{half, 0, 0, true},            // u^0 de un exponente grande.
		{0, math.MinInt, 0, true},     // 0 por cualquier cosa es 0.
		{3, -5, -15, true},
		{-(1 << (halfWidth - 1)), 1 << halfWidth, math.MinInt, true}, // -2^(w/2-1)·2^(w/2) = MinInt cabe.
	}
	for _, c := range cases {
		got, err := mulExponent(c.a, c.b)
		if c.ok {
			if err != nil || got != c.want {
				t.Errorf("mulExponent(%d, %d) = %d, %v, want %d", c.a, c.b, got, err, c.want)
			}
			continue
		}
		if !errors.Is(err, ucumerr.ErrExponentTooLarge) {
			t.Errorf("mulExponent(%d, %d) = %d, %v, want ErrExponentTooLarge", c.a, c.b, got, err)
		}
	}
}

func TestExponentDefenseAddExponent(t *testing.T) {
	if got, err := addExponent(half, half-1); err != nil || got != math.MaxInt {
		t.Errorf("addExponent(half, half-1) = %d, %v, want MaxInt", got, err)
	}
	if _, err := addExponent(half, half); !errors.Is(err, ucumerr.ErrExponentTooLarge) {
		t.Errorf("addExponent(half, half) error = %v, want ErrExponentTooLarge", err)
	}
	if got, err := addExponent(math.MinInt, math.MaxInt); err != nil || got != -1 {
		t.Errorf("addExponent(MinInt, MaxInt) = %d, %v, want -1", got, err)
	}
	if _, err := addExponent(math.MinInt, -1); !errors.Is(err, ucumerr.ErrExponentTooLarge) {
		t.Errorf("addExponent(MinInt, -1) error = %v, want ErrExponentTooLarge", err)
	}
}

func TestExponentDefenseRaiseCanonical(t *testing.T) {
	can := canonicalOf2(half)
	if err := raiseCanonical(can, 2); !errors.Is(err, ucumerr.ErrExponentTooLarge) {
		t.Fatalf("raiseCanonical(half, 2) error = %v, want ErrExponentTooLarge", err)
	}
	// El error no deja la forma canónica a medio cambiar.
	if can.Units[0].Exponent != half || !can.Value.Equal(decimal.FromInt(1)) {
		t.Errorf("failed raiseCanonical changed the form: %+v", can)
	}
	can = canonicalOf2(quarter)
	if err := raiseCanonical(can, 2); err != nil || can.Units[0].Exponent != half {
		t.Errorf("raiseCanonical(quarter, 2) = %v, exponent %d, want half", err, can.Units[0].Exponent)
	}
	can = canonicalOf2(half)
	if err := raiseCanonical(can, 0); err != nil || can.Units[0].Exponent != 0 {
		t.Errorf("raiseCanonical(half, 0) = %v, exponent %d, want 0", err, can.Units[0].Exponent)
	}
}

func TestExponentDefenseMergeUnitLists(t *testing.T) {
	big1, big2 := canonicalOf2(half).Units, canonicalOf2(half).Units
	if _, err := mergeUnitLists(big1, big2, 1); !errors.Is(err, ucumerr.ErrExponentTooLarge) {
		t.Errorf("mergeUnitLists(half + half) error = %v, want ErrExponentTooLarge", err)
	}
	minInt := canonicalOf2(math.MinInt).Units
	if _, err := mergeUnitLists(nil, minInt, -1); !errors.Is(err, ucumerr.ErrExponentTooLarge) {
		t.Errorf("mergeUnitLists(nil / MinInt) error = %v, want ErrExponentTooLarge", err)
	}
	got, err := mergeUnitLists(big1, big2, -1)
	if err != nil || len(got) != 0 {
		t.Errorf("mergeUnitLists(half / half) = %v, %v, want empty", got, err)
	}
}

// El mensaje de un exponente que desborda no crece con la profundidad: wrapExpand
// anota la unidad de la primera definición que desbordó y deja pasar el error
// por las de arriba.
func TestExponentDefenseWrapExpand(t *testing.T) {
	_, err := mulExponent(half, 2)
	err = wrapExpand("[inner]", err)
	for i := 0; i < 300; i++ {
		err = wrapExpand("[outer]", err)
	}
	if !errors.Is(err, ucumerr.ErrExponentTooLarge) {
		t.Fatalf("error = %v, want ErrExponentTooLarge", err)
	}
	if !strings.Contains(err.Error(), `"[inner]"`) || strings.Contains(err.Error(), "[outer]") {
		t.Errorf("message %q must name [inner] only", err)
	}
	if len(err.Error()) > 200 {
		t.Errorf("message is %d bytes, want at most 200", len(err.Error()))
	}
}
