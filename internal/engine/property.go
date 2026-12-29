package engine

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// ValidateInProperty and the machinery behind it: deciding whether a code
// measures a named quantity.

// ValidateInProperty validates the code and checks that it measures the given
// property, case-insensitively.
//
// An atomic unit is checked against the property the definitions declare for it,
// and that is the whole answer for it.
//
// A compound expression, or an atomic unit that declares no property, is checked
// dimensionally: its base units and exponents must match those of the definition
// of a unit which does declare the property. A unit is described by its own
// definition even where its code, read as text, means something else.
//
// That is the best the definitions allow, and it is not airtight — UCUM gives 15
// canonical forms to more than one property, so "m.s-1" tells velocity from
// acceleration but "1" cannot tell "amount of substance" from "fraction". Atomic
// units with a property never take that path, which is why they are handled separately rather
// than folded into the same comparison.
func (s *Service) ValidateInProperty(code, property string) error {
	if err := s.Validate(code); err != nil {
		return err
	}
	t, can, err := s.canonicalParts(code)
	if err != nil {
		return ucumerr.Validation(code, err)
	}

	// An atomic unit carries its property in the definitions, so that is the
	// answer — no dimensional fallback. Falling back would accept mol as a
	// "fraction", since mol is dimensionless in UCUM and so shares its canonical
	// form.
	if declared, ok := declaredProperty(t); ok {
		if strings.EqualFold(declared, property) {
			return nil
		}
		if _, err := s.canonicalFormsOfProperty(property); err != nil {
			return &ucumerr.ValidationError{Code: code, Message: err.Error(), Offset: -1}
		}
		return &ucumerr.ValidationError{
			Code:    code,
			Message: fmt.Sprintf("unit %q does not measure %q (it measures %q)", code, property, declared),
			Offset:  -1,
		}
	}

	forms, err := s.canonicalFormsOfProperty(property)
	if err != nil {
		return &ucumerr.ValidationError{Code: code, Message: err.Error(), Offset: -1}
	}
	if forms[dimensionKey(can)] {
		return nil
	}

	return &ucumerr.ValidationError{
		Code:    code,
		Message: fmt.Sprintf("unit %q does not measure %q (its canonical form is %s)", code, property, expr.ComposeCanonicalUnits(can)),
		Offset:  -1,
	}
}

// declaredProperty returns the property UCUM declares for a term that is a
// single unit with exponent 1. A prefix does not change the property, but an
// exponent does (m is length, m2 is area), so exponents are excluded.
//
// Redundant parentheses are looked through, for the same reason as in
// specialUseForTerm: "(mol)" is the same code as "mol". Without that, a
// parenthesized atom fell to the dimensional comparison and "(mol)" was accepted
// as a "fraction" — mol is dimensionless in UCUM, so it shares that canonical
// form — while "mol" was correctly refused.
func declaredProperty(t *expr.Term) (string, bool) {
	sym := expr.LoneSymbol(t)
	if sym == nil || sym.Exponent != 1 || sym.Unit == nil {
		return "", false
	}
	if sym.Unit.Property == "" {
		return "", false
	}
	return sym.Unit.Property, true
}

// canonicalFormsOfProperty returns the dimensions, keyed by dimensionKey, of
// the units declaring a property. Results are memoized: resolving one property
// canonicalizes only its own units. Concurrent first calls may repeat the work.
func (s *Service) canonicalFormsOfProperty(property string) (map[string]bool, error) {
	key := strings.ToLower(strings.TrimSpace(property))
	if v, ok := s.propertyForms.Load(key); ok {
		forms, ok := v.(map[string]bool)
		if !ok {
			return nil, fmt.Errorf("ucum: unexpected property cache entry type %T", v)
		}
		return forms, nil
	}

	units, ok := s.unitsByProperty[key]
	if !ok {
		return nil, fmt.Errorf("unknown property %q", property)
	}

	forms := make(map[string]bool)
	for _, u := range units {
		// Se expande la unidad y no su código: como texto, «m[leaf]» es
		// mili-[leaf] (UCUM §4 ■4). El contexto solo actúa si es especial y es
		// el de una unidad sola. Solo interesan las unidades, no los valores.
		can, err := s.canonicalizeSymbol(&expr.Symbol{Unit: u, Exponent: 1}, specialStandalone, 0, unitsOnly)
		if err != nil {
			// A definition this package cannot canonicalize contributes nothing;
			// the remaining units of the property still describe it.
			continue
		}
		forms[dimensionKey(can)] = true
	}
	// key es un trozo de property cuando ya viene en minúsculas; se copia para
	// no mantener viva la entrada de quien llama (#61).
	s.propertyForms.Store(strings.Clone(key), forms)
	return forms, nil
}

// Properties returns the names of the quantities the definitions declare, sorted
// and deduplicated.
//
// It exists to close the loop with ValidateInProperty, which is otherwise a
// guessing game: the property names come from ucum-essence.xml, so a caller has
// no way to know that "mass concentration" is spelled that way and not
// "concentration", and a wrong guess is reported as "unknown property" rather
// than as a unit that does not measure it. Every name returned here is one
// ValidateInProperty accepts.
//
// The definitions of UCUM 2.2 declare 101 of them.
func (s *Service) Properties() []string {
	out := make([]string, 0, len(s.unitsByProperty))
	for p := range s.unitsByProperty {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// dimensionKey identifica una dimensión por el código de cada unidad base y su
// exponente. El texto canónico no basta: la base «ms» al cuadrado y una
// arbitraria «ms2» se escriben igual.
func dimensionKey(c *model.Canonical) string {
	parts := make([]string, 0, len(c.Units))
	for _, u := range c.Units {
		if u.Exponent != 0 {
			parts = append(parts, strconv.Quote(u.Base.Code)+strconv.Itoa(u.Exponent))
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, ".")
}
