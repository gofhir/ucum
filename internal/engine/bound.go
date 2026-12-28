package engine

import (
	"fmt"
	"math"
	"math/big"

	"github.com/gofhir/ucum/v4/internal/decimal"
	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/special"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// La cota al tamaño de los valores exactos (plan 024).
//
// El costo de un resultado exacto crece con su tamaño, y un código válido de
// 1 024 bytes puede pedir uno de gigabytes. La cota de un código se calcula
// sobre su árbol, sin aritmética: es la suma, sobre sus símbolos, de
// |exponente|·(tamaño del prefijo + cota del átomo), más el tamaño de sus
// números sueltos. La cota de un átomo definido es el tamaño de su valor
// numérico más la cota de su definición. Como bits(a·b) ≤ bits(a)+bits(b) y
// bits(aⁿ) ≤ |n|·bits(a), con el tamaño bits(num)+bits(den), y reducir solo
// achica, la cota acota todo valor intermedio de la expansión.

// tooLargeError es el error de un código cuya cota pasa del tope. Es
// ucumerr.ErrValueTooLarge para errors.Is.
type tooLargeError struct {
	bound, limit int64
}

func (e *tooLargeError) Error() string {
	return fmt.Sprintf("%s: the bound on its size is %d bits and the most is %d",
		ucumerr.ErrValueTooLarge.Error(), e.bound, e.limit)
}

func (*tooLargeError) Unwrap() error { return ucumerr.ErrValueTooLarge }

// satAdd suma sin pasar de MaxInt64: una cota saturada ya pasa de cualquier
// tope.
func satAdd(a, b int64) int64 {
	if a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// satMul multiplica a por n ≥ 0 sin pasar de MaxInt64.
func satMul(a, n int64) int64 {
	if n != 0 && a > math.MaxInt64/n {
		return math.MaxInt64
	}
	return a * n
}

// checkInput es el tope del *big.Rat que pasa quien llama a la API exacta
// (MaxInputBits). Va justo después del chequeo de nil y antes de todo código.
// Como ErrNilValue, no tiene un código que citar: nombra la función.
func checkInput(fn string, v *big.Rat) error {
	if n := decimal.RatBits(v); n > ucumerr.MaxInputBits {
		return fmt.Errorf("ucum: %s: %w: %d bits, the most is %d", fn, ucumerr.ErrValueTooLarge, n, ucumerr.MaxInputBits)
	}
	return nil
}

// checkBound comprueba que la cota de t quepa en limit. Un error al computarla
// (una definición que no se analiza, un ciclo) es el de la expansión.
func (s *Service) checkBound(t *expr.Term, limit int64) error {
	n, err := s.termBound(t, nil)
	if err != nil {
		return err
	}
	if n > limit {
		return &tooLargeError{bound: n, limit: limit}
	}
	return nil
}

// termBound es la cota de un término. La pila lleva los átomos definidos en
// curso, para detectar un ciclo, y solo se asigna al computar un átomo que no
// está memoizado.
func (s *Service) termBound(t *expr.Term, stack *[]*model.Unit) (int64, error) {
	var n int64
	// Un Term es Comp op Term: se pasa por la cadena sin recursión.
	for ; t != nil; t = t.Term {
		c, err := s.componentBound(t.Comp, stack)
		if err != nil {
			return 0, err
		}
		n = satAdd(n, c)
	}
	return n, nil
}

func (s *Service) componentBound(c expr.Component, stack *[]*model.Unit) (int64, error) {
	switch v := c.(type) {
	case *expr.Factor:
		// Los bits de |valor|, contados por mitades: sirve con el signo y no
		// convierte entre tipos.
		n := int64(1)
		for m := v.Value; m != 0; m /= 2 {
			n++
		}
		return n, nil
	case *expr.Symbol:
		// El exponente 0 cuenta como 1: la definición se expande antes de
		// elevar.
		e := int64(v.Exponent)
		if e < 0 {
			e = -e
		}
		e = max(e, 1)
		prefix := int64(2)
		if v.Prefix != nil {
			prefix = v.Prefix.Value.Bits()
		}
		atom, err := s.atomBound(v.Unit, stack)
		if err != nil {
			return 0, err
		}
		return satMul(satAdd(prefix, atom), e), nil
	case *expr.Term:
		return s.termBound(v, stack)
	default:
		return 0, fmt.Errorf("unexpected component type %T", c)
	}
}

// atomBound es la cota de un átomo, sin prefijo: el prefijo es del símbolo, así
// que Cel y qCel comparten la del átomo. Una unidad base o arbitraria cuenta 2.
// Una definida, el tamaño de su valor numérico más la cota de su definición; una
// especial, la de su referencia (la unidad nativa de su handler si tiene una,
// como canonicalizeSymbol). Se memoiza por servicio, con claves del XML.
//
// Detecta él mismo un ciclo, o una cadena de más de maxDepth definiciones, con
// el cycleError de la expansión y sin expandir nada, así que el error no
// depende del orden de los términos. Un error no se memoiza.
func (s *Service) atomBound(u *model.Unit, stack *[]*model.Unit) (int64, error) {
	if u.IsBase || u.IsArbitrary || u.Value == nil {
		return 2, nil
	}
	if v, ok := s.atomBounds.Load(u); ok {
		if n, isInt := v.(int64); isInt {
			return n, nil
		}
	}
	if stack == nil {
		stack = new([]*model.Unit)
	}
	for _, in := range *stack {
		if in == u {
			return 0, &cycleError{code: u.Code}
		}
	}
	if len(*stack) >= s.maxDepth {
		return 0, &cycleError{code: u.Code}
	}
	*stack = append(*stack, u)
	n, err := s.definitionBound(u, stack)
	*stack = (*stack)[:len(*stack)-1]
	if err != nil {
		return 0, wrapExpand(u.Code, err)
	}
	s.atomBounds.Store(u, n)
	return n, nil
}

// definitionBound es el tamaño del valor numérico de u más la cota de la
// expresión que lo define.
func (s *Service) definitionBound(u *model.Unit, stack *[]*model.Unit) (int64, error) {
	var text string
	var n int64
	if u.IsSpecial {
		// Sin handler, NativeUnit no da ninguna y queda la referencia.
		var ref decimal.Decimal
		ref, text = referenceOf(u, special.Use{Handler: s.handlers[u.Code]})
		n = ref.Bits()
	} else {
		text, n = u.Value.Unit, u.Value.Value.Bits()
	}
	// §23 ■1 exige la unidad de una escala especial: vacía no es 1, y el
	// análisis de abajo la rechaza.
	if text == "1" || text == "" && !u.IsSpecial {
		return n, nil
	}
	t, err := s.parseDefinition(text)
	if err != nil {
		return 0, err
	}
	inner, err := s.termBound(t, stack)
	if err != nil {
		return 0, err
	}
	return satAdd(n, inner), nil
}
