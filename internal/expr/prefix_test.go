package expr

import (
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/essence"
	"github.com/gofhir/ucum/v4/internal/model"
)

// Plan 030: UCUM §4 ■4, «The prefix is the longest leading substring that
// matches a valid prefix where the remainder is a valid metric unit atom. If no
// such prefix can be matched, the unit atom is without prefix». El oráculo
// prueba todas las particiones de la cadena sobre las definiciones cargadas, sin
// usar el parser.

// prefixOracle son los átomos y prefijos de un vocabulario, por su código.
type prefixOracle struct {
	units    map[string]*model.Unit
	prefixes map[string]*model.Prefix
}

func newPrefixOracle(m *model.Model, insensitive bool) prefixOracle {
	o := prefixOracle{units: map[string]*model.Unit{}, prefixes: map[string]*model.Prefix{}}
	for _, u := range m.Units() {
		code := u.Code
		if insensitive {
			code = strings.ToUpper(u.CodeCI)
		}
		// En c/i «l» y «L», y «[iU]» e «[IU]», comparten código: vale el primero
		// de las definiciones.
		if _, seen := o.units[code]; !seen {
			o.units[code] = u
		}
	}
	for _, p := range m.Prefixes {
		code := p.Code
		if insensitive {
			code = strings.ToUpper(p.CodeCI)
		}
		o.prefixes[code] = p
	}
	return o
}

// read devuelve la lectura de s; la unidad es nil si s no tiene ninguna.
func (o prefixOracle) read(s string) (*model.Prefix, *model.Unit) {
	// De la partición con el prefijo más largo a la de más corto.
	for i := len(s) - 1; i > 0; i-- {
		p, u := o.prefixes[s[:i]], o.units[s[i:]]
		if p != nil && u != nil && (u.IsMetric || u.IsBase) {
			return p, u
		}
	}
	return nil, o.units[s]
}

// Cada átomo oficial solo, con un prefijo y con dos.
func TestLongestPrefixExhaustive(t *testing.T) {
	m, err := essence.Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name                     string
		insensitive              bool
		atoms, prefixes, strings int
	}{
		// Contados sobre ucum-essence.xml (plan 030, evidencia).
		{"sensitive", false, 312, 24, 187097},
		{"insensitive", true, 310, 24, 185654},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := newPrefixOracle(m, c.insensitive)
			if len(o.units) != c.atoms || len(o.prefixes) != c.prefixes {
				t.Fatalf("%d atoms and %d prefixes, want %d and %d", len(o.units), len(o.prefixes), c.atoms, c.prefixes)
			}
			p := NewParserFor(m, c.insensitive)
			n := len(o.prefixes)
			heads := make([]string, 1, 1+n+n*n)
			for a := range o.prefixes {
				heads = append(heads, a)
				for b := range o.prefixes {
					heads = append(heads, a+b)
				}
			}
			seen := make(map[string]struct{}, c.strings)
			failures := 0
			for _, head := range heads {
				for atom := range o.units {
					s := head + atom
					if _, ok := seen[s]; ok {
						continue
					}
					seen[s] = struct{}{}
					pfx, unit := o.read(s)
					term, err := p.Parse(s)
					var got *Symbol
					if err == nil {
						got = LoneSymbol(term)
					}
					var ok bool
					if unit == nil {
						ok = err != nil
					} else {
						ok = got != nil && got.Unit == unit && got.Prefix == pfx && got.Exponent == 1
					}
					if !ok {
						failures++
						if failures <= 10 {
							t.Errorf("Parse(%q) = %+v, %v, want prefix %+v and unit %+v", s, got, err, pfx, unit)
						}
					}
				}
			}
			if len(seen) != c.strings || failures != 0 {
				t.Errorf("%d strings with %d differences, want %d with 0", len(seen), failures, c.strings)
			}
		})
	}
}
