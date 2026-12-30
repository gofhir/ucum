// Portions of this file are ported from ExpressionParser.java in FHIR/Ucum-java,
// which is licensed under the BSD 3-Clause License:
//
//	Copyright (c) 2006+, Health Intersections Pty Ltd
//	All rights reserved.
//
// See LICENSE for the full text and NOTICE for the provenance of every
// third-party Component.

package expr

import (
	"fmt"
	"sort"
	"strings"

	"github.com/gofhir/ucum/v4/internal/model"

	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// Parser is a recursive-descent parser for UCUM expressions. It converts a
// UCUM code string into an AST of term/symbol/factor nodes. Symbol resolution
// uses the model's prefixes and units.
//
// This is a port of Java's ExpressionParser.java from FHIR/Ucum-java.
type Parser struct {
	model          *model.Model
	sortedPrefixes []*model.Prefix // prefixes sorted longest-code-first
	insensitive    bool            // resolve against the case-insensitive vocabulary
}

// NewParser creates a parser backed by the given model.Model, resolving codes in
// the case-sensitive vocabulary.
func NewParser(m *model.Model) *Parser {
	return NewParserFor(m, false)
}

// NewParserFor creates a parser for one of UCUM's two vocabularies. They are
// never mixed: the specification calls them incompatible, and the same string can
// mean different units in each — "G" is Gauss case-sensitively and gram
// case-insensitively.
func NewParserFor(m *model.Model, insensitive bool) *Parser {
	p := &Parser{model: m, insensitive: insensitive}

	// Pre-sort prefixes by descending code length for deterministic
	// longest-match resolution. The lengths differ between vocabularies — giga is
	// "G" in one and "GA" in the other — so the order follows the active one.
	sorted := make([]*model.Prefix, len(m.Prefixes))
	copy(sorted, m.Prefixes)
	sort.Slice(sorted, func(i, j int) bool {
		return len(p.prefixCode(sorted[i])) > len(p.prefixCode(sorted[j]))
	})
	p.sortedPrefixes = sorted
	return p
}

// lookupUnit resolves a unit code in the parser's vocabulary.
func (p *Parser) lookupUnit(code string) *model.Unit {
	if p.insensitive {
		return p.model.LookupCI(code)
	}
	return p.model.Lookup(code)
}

// prefixCode returns a prefix's spelling in the parser's vocabulary.
func (p *Parser) prefixCode(pfx *model.Prefix) string {
	if p.insensitive {
		return pfx.CodeCI
	}
	return pfx.Code
}

// startsWithPrefix reports whether tok begins with the prefix's code, ignoring
// case in the case-insensitive vocabulary, where case carries no meaning.
func (p *Parser) startsWithPrefix(tok string, pfx *model.Prefix) bool {
	code := p.prefixCode(pfx)
	if code == "" || len(tok) <= len(code) {
		return false
	}
	if p.insensitive {
		return strings.EqualFold(tok[:len(code)], code)
	}
	return strings.HasPrefix(tok, code)
}

// Parse parses a UCUM expression string into an AST.
func (p *Parser) Parse(code string) (*Term, error) {
	if code == "" {
		return nil, fmt.Errorf("UCUM expression is empty")
	}
	if len(code) > ucumerr.MaxCodeLength {
		return nil, fmt.Errorf("parse: %w: %d bytes, the limit is %d",
			ucumerr.ErrCodeTooLong, len(code), ucumerr.MaxCodeLength)
	}

	lex, err := newLexer(code)
	if err != nil {
		return nil, fmt.Errorf("parse %q: %w", code, err)
	}

	// The lexer reports its own position; a parser error is attributed to the
	// token the parser was looking at when it gave up.
	t, err := p.parseTerm(lex, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %q: %w", code, ucumerr.WithPosition(err, lex.position()))
	}

	if !lex.finished() {
		return nil, fmt.Errorf("parse %q: %w", code, ucumerr.At(lex.position(), "unexpected token %q at end of expression", lex.getToken()))
	}

	return t, nil
}

// parseCompOrAnnotation parses either a Component or an annotation (treated as
// factor(1)). It also consumes any trailing annotation after the Component.
func (p *Parser) parseCompOrAnnotation(lex *lexer, depth int) (Component, error) {
	if lex.getType() == tokenAnnotation {
		if err := lex.consume(); err != nil {
			return nil, err
		}
		return &Factor{Value: 1}, nil
	}
	comp, err := p.parseComp(lex, depth)
	if err != nil {
		return nil, err
	}
	// Consume optional trailing annotation (e.g. "m{annotation}").
	if lex.getType() == tokenAnnotation {
		if err := lex.consume(); err != nil {
			return nil, err
		}
	}
	return comp, nil
}

// parseTerm parses:
//
//	Term = "/" compOrAnnotation [ ("/" | ".") compOrAnnotation ]*
//	     | compOrAnnotation [ ("/" | ".") compOrAnnotation ]*
//
// Operators are left-associative: a/b/c = (a/b)/c.
func (p *Parser) parseTerm(lex *lexer, depth int) (*Term, error) {
	// Every level of nesting is a frame in this parser and another in every
	// walk over the AST it produces. Canonicalization recurses over both, and a
	// Go stack overflow is a fatal error rather than a panic, so the bound has
	// to be here, before the AST exists.
	if depth > ucumerr.MaxNestingDepth {
		return nil, fmt.Errorf("%w: more than %d levels", ucumerr.ErrCodeTooComplex, ucumerr.MaxNestingDepth)
	}

	var result *Term

	// Leading "/" -> implicit factor(1) divided by the next comp.
	if lex.getType() == tokenSolidus {
		if err := lex.consume(); err != nil {
			return nil, err
		}
		right, err := p.parseCompOrAnnotation(lex, depth)
		if err != nil {
			return nil, err
		}
		result = &Term{
			Comp: &Factor{Value: 1},
			Op:   OpDivision,
			Term: &Term{Comp: right},
		}
	} else {
		comp, err := p.parseCompOrAnnotation(lex, depth)
		if err != nil {
			return nil, err
		}
		result = &Term{Comp: comp}
	}

	// Iteratively parse operators for left-associativity.
	// a/b/c -> term(term(a, /, b), /, c)
	for lex.getType() == tokenSolidus || lex.getType() == tokenPeriod {
		var op Operator
		if lex.getType() == tokenSolidus {
			op = OpDivision
		} else {
			op = OpMultiplication
		}
		if err := lex.consume(); err != nil {
			return nil, err
		}

		right, err := p.parseCompOrAnnotation(lex, depth)
		if err != nil {
			return nil, err
		}

		result = &Term{
			Comp: result,
			Op:   op,
			Term: &Term{Comp: right},
		}
	}

	return result, nil
}

// parseComp parses:
//
//	comp = NUMBER
//	     | SYMBOL [NUMBER]
//	     | "(" term ")"
func (p *Parser) parseComp(lex *lexer, depth int) (Component, error) {
	switch lex.getType() {
	case tokenNumber:
		tok, start := lex.getToken(), lex.position()
		n, err := lex.getTokenAsInt()
		if err != nil {
			return nil, err
		}
		if err := lex.consume(); err != nil {
			return nil, err
		}
		// Se comprueba después de consumir el número, para que el error léxico
		// que le sigue («0{») conserve su precedencia. UCUM §8 ■2 pide solo
		// dígitos, y §8 ■1 un entero positivo.
		if tok[0] == '+' || tok[0] == '-' {
			return nil, ucumerr.At(start, "only an exponent may carry a sign")
		}
		if n == 0 {
			return nil, ucumerr.At(start, "a factor must be a positive integer")
		}
		return &Factor{Value: n}, nil

	case tokenSymbol:
		sym, err := p.parseSymbol(lex)
		if err != nil {
			return nil, err
		}
		return sym, nil

	case tokenOpen:
		if err := lex.consume(); err != nil {
			return nil, err
		}
		t, err := p.parseTerm(lex, depth+1)
		if err != nil {
			return nil, err
		}
		if lex.getType() != tokenClose {
			return nil, fmt.Errorf("expected ')' but got %s", lex.getType())
		}
		if err := lex.consume(); err != nil {
			return nil, err
		}
		return t, nil

	case tokenNone:
		return nil, fmt.Errorf("unexpected end of expression")

	default:
		return nil, fmt.Errorf("unexpected token %q (%s)", lex.getToken(), lex.getType())
	}
}

// parseSymbol resolves a symbol token into a symbol AST node with optional
// prefix and exponent.
func (p *Parser) parseSymbol(lex *lexer) (*Symbol, error) {
	code := lex.getToken()
	// Where the symbol starts, kept because resolving it consumes the token and
	// an "unknown unit" error has to point at the unit, not past it.
	start := lex.position()
	if err := lex.consume(); err != nil {
		return nil, err
	}

	// El lexer separa «cm[H2O]» en «cm» y «[H2O]», pero los corchetes no
	// separan símbolos (UCUM §5 ■1): se unen antes de buscar el prefijo. Un
	// error léxico que siga al corchete sale al consumirlo.
	if lex.getType() == tokenSymbol && strings.HasPrefix(lex.getToken(), "[") {
		code = lex.source[start:lex.index]
		if err := lex.consume(); err != nil {
			return nil, err
		}
	}

	unit, prefix := p.resolveSymbol(code)
	if unit == nil {
		return nil, ucumerr.At(start, "unknown unit %q", code)
	}
	exp, err := p.parseExponent(lex)
	if err != nil {
		return nil, err
	}
	return &Symbol{Unit: unit, Prefix: prefix, Exponent: exp}, nil
}

// resolveSymbol lee code según UCUM §4 ■4: el prefijo más largo cuyo resto es un
// átomo métrico y, si no hay, code entero como átomo sin prefijo. La unidad es
// nil si code no tiene lectura.
func (p *Parser) resolveSymbol(code string) (*model.Unit, *model.Prefix) {
	for _, pfx := range p.sortedPrefixes {
		if !p.startsWithPrefix(code, pfx) {
			continue
		}
		u := p.lookupUnit(code[len(p.prefixCode(pfx)):])
		// UCUM §11 ■1: only metric unit atoms may be combined with a prefix.
		// Bracket notation makes no difference — [IU] and [iU] take prefixes
		// because they are declared isMetric="yes", while [ft_i] and [lb_av]
		// are not and cannot.
		if u != nil && (u.IsMetric || u.IsBase) {
			return u, pfx
		}
	}
	return p.lookupUnit(code), nil
}

// parseExponent checks if the next token is a number and, if so, consumes it
// as an exponent. Returns 1 if there is no exponent.
func (p *Parser) parseExponent(lex *lexer) (int, error) {
	if lex.getType() != tokenNumber {
		return 1, nil
	}
	n, err := lex.getTokenAsInt()
	if err != nil {
		return 0, err
	}
	// The value a unit raises to this power grows with it — "k2000000000" is a
	// power of ten with billions of digits — so it is bounded here rather than
	// left to exhaust memory later.
	if n > ucumerr.MaxExponent || n < -ucumerr.MaxExponent {
		return 0, ucumerr.AtCause(lex.position(), ucumerr.ErrExponentTooLarge,
			"%v: %d, the limit is ±%d", ucumerr.ErrExponentTooLarge, n, ucumerr.MaxExponent)
	}
	if err := lex.consume(); err != nil {
		return 0, err
	}
	return n, nil
}
