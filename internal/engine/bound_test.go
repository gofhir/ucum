package engine

import (
	"errors"
	"fmt"
	"math/big"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
	"github.com/gofhir/ucum/v4/internal/ucumerr"
)

// Plan 024 §3.1: la cota estática de un código. Tamaño de un racional =
// bits(num) + bits(den), con 1 para el den de un entero. Los esperados de los
// casos a mano son sumas escritas con los valores de ucum-essence.xml, no
// salidas de la biblioteca.

func boundXML(t testing.TB, extra string) string {
	t.Helper()
	raw, err := os.ReadFile(essenceFile)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(raw), "</root>", extra+"</root>", 1)
}

func boundService(t testing.TB, extra string) *Service {
	t.Helper()
	svc, err := New(strings.NewReader(boundXML(t, extra)), false)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func boundOf(t testing.TB, s *Service, code string) int64 {
	t.Helper()
	term, err := s.parseCached(code)
	if err != nil {
		t.Fatalf("parse %q: %v", code, err)
	}
	n, err := s.termBound(term, nil)
	if err != nil {
		t.Fatalf("bound of %q: %v", code, err)
	}
	return n
}

// bitsOfDecimal cuenta el tamaño de un literal del XML con big.Rat, sin pasar
// por el código bajo prueba.
func bitsOfLiteral(t testing.TB, lit string) int64 {
	t.Helper()
	r, ok := new(big.Rat).SetString(lit)
	if !ok {
		t.Fatalf("bad literal %q", lit)
	}
	den := int64(r.Denom().BitLen())
	return int64(r.Num().BitLen()) + den
}

func TestBoundHandComputed(t *testing.T) {
	s := boundService(t, "")
	pi := bitsOfLiteral(t, "3.1415926535897932384626433832795028841971693993751058209749445923")
	cases := []struct {
		code string
		want int64
		why  string
	}{
		{"m", 4, "base unit 2 + empty prefix 2"},
		{"m2", 8, "exponent 2"},
		{"m-2", 8, "the magnitude of the exponent"},
		{"m0", 4, "exponent 0 counts as 1: the definition is expanded before it is raised"},
		{"km", 13, "k = 1000: 10 bits + 1 = 11, plus the base unit 2"},
		{"2.m", 7, "factor 2: 2 bits + 1 = 3, plus 4"},
		{"1", 2, "factor 1: 1 bit + 1"},
		{"10*3", 21, "10* = 10 (4 bits + 1 = 5), unit 1; 3·(2+5)"},
		{"min", 13, "60 s: (6+1) + s (2+2) = 11, plus the empty prefix 2"},
		{"Cel", 8, "special: the size of its coefficient 1 (2) plus its unit K (4) = 6, plus the empty prefix 2"},
		{"kCel", 17, "the atom is the same (6), the prefix adds 11 and not 2"},
		{"B", 4, "special with the reference 1: the size of its coefficient 1 (2), nothing for the 1, plus the empty prefix 2"},
		{"[in_i]", 25, "2.54 cm: 127/50 = 7+6 = 13; cm = 1·(c=1/100: 1+7 = 8, + m 2) = 10; atom 23; plus 2"},
		{"Ym1000", 83000, "Y = 1e24 is 80 bits + 1 = 81; 1000·(81+2)"},
		{"[pi]", 2 + pi + 0, "the size of the literal of pi; its unit 1 adds nothing"},
		{"m.s", 8, "the sum of the symbols"},
		{"m/s", 8, "a division adds, it does not subtract"},
		{"(m.s)", 8, "a parenthesis is the bound of its term"},
	}
	for _, c := range cases {
		if got := boundOf(t, s, c.code); got != c.want {
			t.Errorf("bound(%q) = %d, want %d (%s)", c.code, got, c.want, c.why)
		}
	}
}

// §5.5: la cota no depende de la agrupación ni del orden de los símbolos.
func TestBoundIgnoresGroupingAndOrder(t *testing.T) {
	s := boundService(t, "")
	groups := [][]string{
		{"2.10*2.B[W]", "(2.10*2).(B[W])", "B[W].10*2.2", "2.(10*2.B[W])", "(B[W].2).10*2"},
		{"m.s.kg", "kg.s.m", "(m.s).kg", "m.(s.kg)", "m/s.kg"},
		{"Ym1000.mol2/L", "mol2.Ym1000/L", "L/Ym-1000.mol2"},
	}
	for _, g := range groups {
		want := boundOf(t, s, g[0])
		for _, code := range g[1:] {
			if got := boundOf(t, s, code); got != want {
				t.Errorf("bound(%q) = %d, bound(%q) = %d: must be equal", code, got, g[0], want)
			}
		}
	}
}

// §5.4: la cota acota. Para cada forma, el tamaño del valor canónico es a lo
// más la cota. Es la propiedad que hace correcto al diseño.
func TestBoundBoundsTheCanonicalValue(t *testing.T) {
	s := boundService(t, "")
	codes := make([]string, 0, len(s.model.BaseUnits)+len(s.model.DefinedUnits))
	for _, bu := range s.model.BaseUnits {
		codes = append(codes, bu.Code)
	}
	for _, du := range s.model.DefinedUnits {
		codes = append(codes, du.Code)
	}
	forms := make([]string, 0, 18*len(codes)+12)
	for _, c := range codes {
		for _, p := range []string{"", "Y", "y"} {
			for _, e := range []string{"", "2", "-3", "0", "1000", "-1000"} {
				forms = append(forms, p+c+e)
			}
		}
	}
	forms = append(forms, "2.10*2.B[W]", "'1000.'1000", "Ym1000.Ym-1000", "'20./'-20.deg20/[pi]3", "mol/mol.mol",
		"[pi]20.[pi]-20", "10*23/10*23.mol", "Cel", "[degF]", "[pH]", "B[W]", "(m.s)2/(s.m)3")
	checked := 0
	for _, code := range forms {
		term, err := s.parseCached(code)
		if err != nil {
			continue
		}
		bound, err := s.termBound(term, nil)
		if err != nil {
			t.Fatalf("bound(%q): %v", code, err)
		}
		if bound > ucumerr.MaxValueBits {
			continue
		}
		can, err := s.canonicalOfDefinitionTerm(term)
		if err != nil {
			continue
		}
		checked++
		if got := can.Value.Bits(); got > bound {
			t.Errorf("%q: the canonical value has %d bits, above its bound %d", code, got, bound)
		}
	}
	if checked < 2000 {
		t.Fatalf("checked only %d forms", checked)
	}
}

// canonicalOfDefinitionTerm expande sin el chequeo de entrada, para comparar el
// tamaño real con la cota.
func (s *Service) canonicalOfDefinitionTerm(t *expr.Term) (*model.Canonical, error) {
	return s.canonicalizeTerm(t, s.specialContextOf(t), 0, fullExpansion)
}

// §5.6: determinista, frío y caliente, y con hilos.
func TestBoundIsDeterministic(t *testing.T) {
	codes := []string{"Ym1000", "'1000", "y[mu_0]-1000", "[pi]20.[pi]-20", "Cel", "kCel", "B[W]", "10*23/10*23.mol", "m"}
	cold := boundService(t, "")
	want := make([]int64, len(codes))
	for i, c := range codes {
		want[i] = boundOf(t, cold, c)
	}
	// Caliente: el mismo servicio, otro orden.
	for i := len(codes) - 1; i >= 0; i-- {
		if got := boundOf(t, cold, codes[i]); got != want[i] {
			t.Errorf("hot bound(%q) = %d, cold %d", codes[i], got, want[i])
		}
	}
	// Concurrente sobre un servicio frío.
	fresh := boundService(t, "")
	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for k := range codes {
				i := (k + g) % len(codes)
				term, err := fresh.parseCached(codes[i])
				if err != nil {
					errs <- err.Error()
					return
				}
				got, err := fresh.termBound(term, nil)
				if err != nil || got != want[i] {
					errs <- fmt.Sprintf("goroutine %d: bound(%q) = %d, %v, want %d", g, codes[i], got, err, want[i])
				}
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// literalOfPow2 escribe 2^k como literal decimal del XML.
func literalOfPow2(k int) string { return new(big.Int).Lsh(big.NewInt(1), uint(k)).String() }

// unitWithValue es una unidad definida con un valor numérico y la unidad 1.
func unitWithValue(code, value string) string {
	return fmt.Sprintf(` <unit Code="%[1]s" CODE="%[1]s" isMetric="no" class="dimless">
  <name>w</name><printSymbol>w</printSymbol><property>test</property>
  <value Unit="1" UNIT="1" value="%[2]s">w</value>
 </unit>
`, code, value)
}

// §5.3: el borde de MaxValueBits. 2^4092 tiene 4093 bits; con el 1 del den son
// 4094, y con los 2 del prefijo vacío 4096 por símbolo: [w]256 es 256·4096 =
// 2^20 = MaxValueBits y pasa; [w]257 es 4096 más y no. Para el uno más:
// [w]255.[x] es 255·4096 + (2 + tamaño de [x]); con [x] de 4096 es el tope y con
// [x] de 4097, un bit más.
func TestBoundEdgeOfMaxValueBits(t *testing.T) {
	w := unitWithValue("[w]", literalOfPow2(4092))
	// [x] mide 4093 + 1 = 4094 y con el prefijo 4096; [y], 4097.
	x := unitWithValue("[x]", literalOfPow2(4092))
	y := unitWithValue("[y]", literalOfPow2(4093))
	s := boundService(t, w+x+y)
	cases := []struct {
		code string
		want int64
		ok   bool
	}{
		{"[w]256", ucumerr.MaxValueBits, true},
		{"[w]257", ucumerr.MaxValueBits + 4096, false},
		{"[w]255.[x]", ucumerr.MaxValueBits, true},
		{"[w]255.[y]", ucumerr.MaxValueBits + 1, false},
		{"[w]-256", ucumerr.MaxValueBits, true},
		{"([w]255.[x])", ucumerr.MaxValueBits, true},
	}
	for _, c := range cases {
		if got := boundOf(t, s, c.code); got != c.want {
			t.Errorf("bound(%q) = %d, want %d", c.code, got, c.want)
		}
		_, err := s.Canonical(1, c.code)
		if c.ok && errors.Is(err, ucumerr.ErrValueTooLarge) {
			t.Errorf("Canonical(%q) = %v at the bound, want it to pass", c.code, err)
		}
		if !c.ok && !errors.Is(err, ucumerr.ErrValueTooLarge) {
			t.Errorf("Canonical(%q) error = %v, one bit over the bound: want ErrValueTooLarge", c.code, err)
		}
	}
}

// §5.3: el borde del chequeo por átomo, que ve New. [pi] con un valor de tamaño
// MaxValueBits (2^(MaxValueBits-2) tiene MaxValueBits-1 bits, más 1 del den) se
// carga; con uno más, New falla (0a.4) con ErrValueTooLarge.
func TestBoundEdgeOfAnAtomInNew(t *testing.T) {
	pi := func(k int) string {
		return fmt.Sprintf(` <unit Code="[pi]" CODE="[PI]" isMetric="no" class="dimless">
  <name>pi</name><printSymbol>pi</printSymbol><property>number</property>
  <value Unit="1" UNIT="1" value="%s">pi</value>
 </unit>
`, literalOfPow2(k))
	}
	raw, err := os.ReadFile(essenceFile)
	if err != nil {
		t.Fatal(err)
	}
	// Se saca el [pi] oficial y se pone el propio.
	official := string(raw)
	a := strings.Index(official, `<unit Code="[pi]"`)
	b := a + strings.Index(official[a:], "</unit>") + len("</unit>")
	with := func(k int) string { return official[:a] + pi(k) + official[b:] }
	if _, err := New(strings.NewReader(with(ucumerr.MaxValueBits-2)), false); err != nil {
		t.Errorf("New with a [pi] of MaxValueBits bits: %v, want none", err)
	}
	_, err = New(strings.NewReader(with(ucumerr.MaxValueBits-1)), false)
	if !errors.Is(err, ucumerr.ErrValueTooLarge) {
		t.Errorf("New with a [pi] of MaxValueBits+1 bits: error = %v, want ErrValueTooLarge", err)
	}
}

// §5.8: un XML propio cuya cadena amplifica se rechaza antes de expandir, con el
// exponente 0 también y desde New; los ciclos dan el error de ciclo sin expandir
// lo que no es del ciclo.
func TestBoundAmplifyingDefinitions(t *testing.T) {
	a := unitWithValue("[a]", "1e9999")
	b := ` <unit Code="[b]" CODE="[B]" isMetric="no" class="dimless">
  <name>b</name><printSymbol>b</printSymbol><property>test</property>
  <value Unit="[a]1000" UNIT="[A]1000" value="1">b</value>
 </unit>
`
	s := boundService(t, a+b)
	for _, code := range []string{"[b]", "[b]0", "[b]-1", "[b].m"} {
		_, err := s.Canonical(1, code)
		if !errors.Is(err, ucumerr.ErrValueTooLarge) {
			t.Errorf("Canonical(%q) error = %v, want ErrValueTooLarge", code, err)
		}
	}
	// Antes de expandir: la definición de [b] ("[a]1000") no está en el caché.
	if _, ok := s.defCanonical.Load("[a]1000"); ok {
		t.Error("the definition of [b] was expanded before it was rejected")
	}
	// [a] sola cabe (1e9999 son 33 215 bits); no cabe en float64, por eso CanonicalRat.
	if _, err := s.CanonicalRat(big.NewRat(1, 1), "[a]"); err != nil {
		t.Errorf("CanonicalRat([a]) = %v, want none", err)
	}

	// Desde New: [pi] = [b]2 sobre el XML oficial sin su [pi].
	raw, err := os.ReadFile(essenceFile)
	if err != nil {
		t.Fatal(err)
	}
	official := string(raw)
	i := strings.Index(official, `<unit Code="[pi]"`)
	j := i + strings.Index(official[i:], "</unit>") + len("</unit>")
	piB := ` <unit Code="[pi]" CODE="[PI]" isMetric="no" class="dimless">
  <name>pi</name><printSymbol>pi</printSymbol><property>number</property>
  <value Unit="[b]2" UNIT="[B]2" value="1">pi</value>
 </unit>
`
	xml := strings.Replace(official[:i]+piB+official[j:], "</root>", a+b+"</root>", 1)
	if _, err := New(strings.NewReader(xml), false); !errors.Is(err, ucumerr.ErrValueTooLarge) {
		t.Errorf("New with [pi] = [b]2: error = %v, want ErrValueTooLarge", err)
	}
}

func TestBoundCyclesDoNotDependOnTheOrder(t *testing.T) {
	mk := func(def string) string {
		return ` <unit Code="[b]" CODE="[B]" isMetric="no" class="dimless">
  <name>b</name><printSymbol>b</printSymbol><property>test</property>
  <value Unit="m2" UNIT="M2" value="1">b</value>
 </unit>
` + fmt.Sprintf(` <unit Code="[c]" CODE="[C]" isMetric="no" class="dimless">
  <name>c</name><printSymbol>c</printSymbol><property>test</property>
  <value Unit="%s" UNIT="%s" value="1">c</value>
 </unit>
`, def, strings.ToUpper(def))
	}
	for _, def := range []string{"[b].[c]", "[c].[b]", "[c]", "[c]2/[b]"} {
		s := boundService(t, mk(def))
		_, err := s.Canonical(1, "[c]")
		var ce *cycleError
		if !errors.As(err, &ce) || ce.code != "[c]" {
			t.Errorf("[c] = %s: error = %v, want the cycle error naming [c]", def, err)
		}
		// [b] no es del ciclo: su definición («m2») nunca se expande.
		if _, ok := s.defCanonical.Load("m2"); ok {
			t.Errorf("[c] = %s: [b] was expanded", def)
		}
	}
}

// El Multiply compuesto (§3.2, §5.11): «m511» por «qm» arma «qm512», y la cota
// del compuesto es 512·(tamaño de q + 2) contra 2·MaxValueBits = 2^21. Con
// q = 1/2^4092 (1 + 4093 = 4094 bits) el compuesto vale 512·4096 = 2^21 y pasa;
// con 1/2^4093 vale 512·4097 y no. 5^k/10^k es 1/2^k, el literal de un prefijo.
func TestBoundComposedProductEdge(t *testing.T) {
	prefix := func(k int) string {
		five := new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(k)), nil).String()
		lit := "0." + strings.Repeat("0", k-len(five)) + five
		return fmt.Sprintf(` <prefix Code="q" CODE="QQ">
  <name>q</name><printSymbol>q</printSymbol>
  <value value="%s">q</value>
 </prefix>
`, lit)
	}
	zero := func(code string) Pair { return Pair{Value: 0, Code: code} }
	for _, c := range []struct {
		k  int
		ok bool
	}{{4092, true}, {4093, false}} {
		s := boundService(t, prefix(c.k))
		for _, div := range []bool{false, true} {
			var err error
			if div {
				_, err = s.Divide(zero("m511"), Pair{Value: 1, Code: "/qm"})
			} else {
				_, err = s.Multiply(zero("m511"), zero("qm"))
			}
			if c.ok && err != nil {
				t.Errorf("k=%d div=%v: composed bound at 2·MaxValueBits: error %v, want none", c.k, div, err)
			}
			if !c.ok && !errors.Is(err, ucumerr.ErrValueTooLarge) {
				t.Errorf("k=%d div=%v: composed bound one step over 2·MaxValueBits: error %v, want ErrValueTooLarge", c.k, div, err)
			}
		}
	}
}

// §0b: 'Un compuesto sobre MaxValueBits y bajo el doble da como hoy': «'1000.”1000»
// por «deg1000.gon1000» (compuesto de 1 839 000) devuelve un resultado.
func TestBoundComposedBelowTwiceTheLimit(t *testing.T) {
	s := boundService(t, "")
	p, err := s.Multiply(Pair{Value: 1, Code: "'1000.''1000"}, Pair{Value: 1, Code: "deg1000.gon1000"})
	if err != nil {
		t.Fatalf("Multiply: %v", err)
	}
	if p.Value != 1 {
		t.Errorf("Multiply = %v, want 1 as before the bound", p)
	}
}
