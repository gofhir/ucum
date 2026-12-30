package ucum_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 029: un entero en lugar de una unidad es positivo (UCUM §8 ■1: «A
// positive integer number may appear in place of a simple unit symbol») y sin
// signo (§8 ■2: «Only a pure string of decimal digits»). Las posiciones están
// contadas a mano sobre cada código.

const (
	piSign = "only an exponent may carry a sign"
	piZero = "must be a positive integer"
)

// piRejected es un código rechazado: la posición del número, el mensaje y un
// código bueno con su misma dimensión, para que sin el rechazo la llamada de
// dos códigos no falle por otra cosa.
var piRejected = []struct {
	code   string
	offset int
	msg    string
	good   string
}{
	{"0", 0, piZero, "1"},
	{"00", 0, piZero, "1"},
	{"000", 0, piZero, "1"},
	{"0.g", 0, piZero, "g"},
	{"g/0", 2, piZero, "g"},
	{"/0", 1, piZero, "1"},
	{"0{a}", 0, piZero, "1"},
	{"(0)", 1, piZero, "1"},
	{"g/(m.0)", 5, piZero, "g/m"},
	{"((0))", 2, piZero, "1"},
	// El mismo número está antes, como exponente.
	{"m0/0", 3, piZero, "1"},
	{"m-2/-2", 4, piSign, "m-2"},
	{"-2", 0, piSign, "1"},
	{"+2", 0, piSign, "1"},
	{"m.-2", 2, piSign, "m"},
	{"m/+2", 2, piSign, "m"},
	{"m.+2", 2, piSign, "m"},
	{"m.-12", 2, piSign, "m"},
	{"(-2)", 1, piSign, "1"},
	// Con signo y de valor 0 gana el error del signo.
	{"-0", 0, piSign, "1"},
	{"+0", 0, piSign, "1"},
	// Dos errores: gana el que está primero.
	{"0.m1001", 0, piZero, "1"},
}

func piServices(t *testing.T) map[string]ucum.Service {
	t.Helper()
	cs, err := ucum.New()
	if err != nil {
		t.Fatal(err)
	}
	ci, err := ucum.NewCaseInsensitive()
	if err != nil {
		t.Fatal(err)
	}
	return map[string]ucum.Service{"sensitive": cs, "insensitive": ci}
}

// piValidation exige el error de validación de code en offset.
func piValidation(t *testing.T, what string, err error, code string, offset int, msg string) {
	t.Helper()
	var ve *ucum.ValidationError
	if !errors.As(err, &ve) {
		t.Errorf("%s = %v, want *ValidationError", what, err)
		return
	}
	if ve.Code != code || ve.Offset != offset || !strings.Contains(ve.Message, msg) {
		t.Errorf("%s = code %q, offset %d, %q; want code %q, offset %d, %q", what, ve.Code, ve.Offset, ve.Message, code, offset, msg)
	}
	if errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("%s = %v, must not be ErrDivisionByZero", what, err)
	}
}

// piConversion exige el error de conversión de from a to.
func piConversion(t *testing.T, what string, err error, from, to, msg string) {
	t.Helper()
	var ce *ucum.ConversionError
	if !errors.As(err, &ce) {
		t.Errorf("%s = %v, want *ConversionError", what, err)
		return
	}
	if ce.From != from || ce.To != to || !strings.Contains(ce.Message, msg) {
		t.Errorf("%s = from %q to %q, %q; want from %q to %q, %q", what, ce.From, ce.To, ce.Message, from, to, msg)
	}
	if errors.Is(err, ucum.ErrDivisionByZero) {
		t.Errorf("%s = %v, must not be ErrDivisionByZero", what, err)
	}
}

func TestPositiveIntegerRejected(t *testing.T) {
	for name, svc := range piServices(t) {
		t.Run(name, func(t *testing.T) {
			for _, c := range piRejected {
				piValidation(t, "Validate("+c.code+")", svc.Validate(c.code), c.code, c.offset, c.msg)
			}
		})
	}
}

// El error léxico que sigue al número, y el que está antes en el código,
// conservan su precedencia.
func TestPositiveIntegerErrorPrecedence(t *testing.T) {
	for name, svc := range piServices(t) {
		t.Run(name, func(t *testing.T) {
			for _, c := range []struct {
				code   string
				offset int
				msg    string
			}{
				{"0{", 1, "unterminated annotation"},
				{"+2{", 2, "unterminated annotation"},
				{"m1001.0", 1, "exponent is too large"},
			} {
				piValidation(t, "Validate("+c.code+")", svc.Validate(c.code), c.code, c.offset, c.msg)
			}
		})
	}
}

// Códigos que siguen valiendo. El valor y el código canónico salen de lo que
// significa cada escritura: m0 es 1, 2.5 es 2 por 5 y 10*-2 es 0.01.
func TestPositiveIntegerAccepted(t *testing.T) {
	for name, svc := range piServices(t) {
		t.Run(name, func(t *testing.T) {
			for _, c := range []struct {
				code      string
				value     float64
				canonical string
			}{
				{"1", 1, "1"},
				{"2", 2, "1"},
				{"01", 1, "1"},
				// Los dígitos son decimales (§8 ■2), también tras un 0.
				{"08", 8, "1"},
				{"010", 10, "1"},
				{"m010", 1, "m10"},
				{"10", 10, "1"},
				{"m0", 1, "1"},
				{"m+0", 1, "1"},
				{"m-0", 1, "1"},
				{"m-2", 1, "m-2"},
				{"m+2", 1, "m2"},
				{"10*-2", 0.01, "1"},
				{"/m", 1, "m-1"},
				{"{a}", 1, "1"},
				{"2.5", 10, "1"},
			} {
				got, err := svc.Canonical(1, c.code)
				if err != nil || got.Value != c.value || got.Code != c.canonical {
					t.Errorf("Canonical(1, %q) = (%v, %v), want %v %q", c.code, got, err, c.value, c.canonical)
				}
			}
		})
	}
}

func TestPositiveIntegerNoMethodAccepts(t *testing.T) {
	one := big.NewRat(1, 1)
	pair := func(code string) ucum.Pair { return ucum.Pair{Value: 1, Code: code} }
	for name, svc := range piServices(t) {
		ex, ok := svc.(ucum.ExactService)
		if !ok {
			t.Fatal("service is not an ExactService")
		}
		t.Run(name, func(t *testing.T) {
			for _, c := range piRejected {
				bad, good := c.code, c.good
				valid := func(what string, err error) {
					t.Helper()
					piValidation(t, what+" "+bad, err, bad, c.offset, c.msg)
				}
				_, err := svc.Canonical(1, bad)
				valid("Canonical", err)
				_, err = svc.IsComparable(bad, good)
				valid("IsComparable first", err)
				_, err = svc.IsComparable(good, bad)
				valid("IsComparable second", err)
				_, err = svc.Multiply(pair(bad), pair(good))
				valid("Multiply first", err)
				_, err = svc.Multiply(pair(good), pair(bad))
				valid("Multiply second", err)
				_, err = svc.Divide(pair(bad), pair(good))
				valid("Divide first", err)
				_, err = svc.Divide(pair(good), pair(bad))
				valid("Divide second", err)
				valid("ValidateInProperty", svc.ValidateInProperty(bad, "length"))
				_, err = svc.Analyze(bad)
				valid("Analyze", err)
				valid("ValidateCanonicalUnits", ucum.ValidateCanonicalUnits(svc, bad, "1"))
				_, err = ex.CanonicalRat(one, bad)
				valid("CanonicalRat", err)

				_, err = svc.Convert(1, bad, good)
				piConversion(t, "Convert from "+bad, err, bad, good, c.msg)
				_, err = svc.Convert(1, good, bad)
				piConversion(t, "Convert to "+bad, err, good, bad, c.msg)
				_, err = ex.ConversionFactor(bad, good)
				piConversion(t, "ConversionFactor from "+bad, err, bad, good, c.msg)
				_, err = ex.ConversionFactor(good, bad)
				piConversion(t, "ConversionFactor to "+bad, err, good, bad, c.msg)
				_, err = ex.ConvertRat(one, bad, good)
				piConversion(t, "ConvertRat from "+bad, err, bad, good, c.msg)
				_, err = ex.ConvertRat(one, good, bad)
				piConversion(t, "ConvertRat to "+bad, err, good, bad, c.msg)
			}
		})
	}
}

// Una definición propia con esos enteros no se puede leer: falla la primera
// llamada que la canonicaliza, no la carga ni Validate.
func TestPositiveIntegerInDefinition(t *testing.T) {
	for def, msg := range map[string]string{"0.m": piZero, "-2.m": piSign} {
		xml := dagOfficialXML(t, plainUnit("[pi029]", "test", def, "no"))
		svc := dagService(t, xml)
		if err := svc.Validate("[pi029]"); err != nil {
			t.Fatalf("Validate of a unit defined as %q = %v, want nil", def, err)
		}
		_, err := svc.Canonical(1, "[pi029]")
		var ve *ucum.ValidationError
		if !errors.As(err, &ve) || ve.Code != "[pi029]" || !strings.Contains(ve.Message, msg) {
			t.Errorf("Canonical of a unit defined as %q = %v, want %q", def, err, msg)
		}
		if errors.Is(err, ucum.ErrDivisionByZero) {
			t.Errorf("Canonical of a unit defined as %q = %v, must not be ErrDivisionByZero", def, err)
		}
	}
}
