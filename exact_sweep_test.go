package ucum_test

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"math"
	"math/big"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/ucum/v4"
	"github.com/gofhir/ucum/v4/internal/essence"
)

// Plan 019: el barrido bit a bit. Los cambios de algoritmo de internal/decimal
// no cambian ningún resultado; este test lo comprueba contra un dorado generado
// con el código de main antes del cambio (testdata/exact_sweep.golden.gz).
//
// Cada línea del dorado es un código y el hash de todo lo que las APIs dan para
// él: los bits del float64, el numerador y el den exactos, el código de
// salida y el texto del error. Los float64 de las unidades especiales
// (logarítmicas y demás, las que dan ErrNotRational) no entran: salen de math
// trascendente y dependen de la plataforma. Medido (2026-12-01): contra el
// dorado de main generado en darwin/arm64, el runner linux/amd64 de CI difería
// en 22 líneas y darwin/amd64 (Rosetta) en 2, todas de unidades especiales; el
// resto era idéntico. De esas unidades se hashean el código y el error.
// Para regenerarlo (solo con el código de referencia):
// UCUM_SWEEP_WRITE=1 go test -run TestExactSweepGolden .
// Para ver el texto que se hashea: UCUM_SWEEP_SHOW='<clave>'.

const (
	xsGoldenPath      = "testdata/exact_sweep.golden.gz"
	xsHeavyGoldenPath = "testdata/exact_sweep_heavy.golden.gz"
)

// xsCustomUnits son unidades propias con valores negativos, cero, fracciones y
// [pi]; se agregan al XML oficial.
const xsCustomUnits = ` <unit Code="[t_neg]" CODE="[T_NEG]" isMetric="no" class="dimless">
  <name>t</name><printSymbol>t</printSymbol><property>test</property>
  <value Unit="m" UNIT="M" value="-2.5">t</value>
 </unit>
 <unit Code="[t_zero]" CODE="[T_ZERO]" isMetric="no" class="dimless">
  <name>t</name><printSymbol>t</printSymbol><property>test</property>
  <value Unit="m" UNIT="M" value="0">t</value>
 </unit>
 <unit Code="[t_frac]" CODE="[T_FRAC]" isMetric="yes" class="dimless">
  <name>t</name><printSymbol>t</printSymbol><property>test</property>
  <value Unit="s" UNIT="S" value="0.0003">t</value>
 </unit>
 <unit Code="[t_pi]" CODE="[T_PI]" isMetric="no" class="dimless">
  <name>t</name><printSymbol>t</printSymbol><property>test</property>
  <value Unit="[pi].m-1" UNIT="[PI].M-1" value="-7">t</value>
 </unit>
 <unit Code="[t_third]" CODE="[T_THIRD]" isMetric="no" class="dimless">
  <name>t</name><printSymbol>t</printSymbol><property>test</property>
  <value Unit="[t_pi]/[t_frac]" UNIT="[T_PI]/[T_FRAC]" value="3">t</value>
 </unit>
`

var (
	xsExponents = []string{"", "2", "3", "-1", "-2", "-3", "10", "-10", "100", "-100", "1000", "-1000"}
	xsPrefixes  = []string{"k", "m", "u", "Y", "y"}
	xsValues    = []float64{0, math.Copysign(0, -1), -2.5, 3, 0.1, 1e-7, 1234.5678}
	xsRats      = []*big.Rat{new(big.Rat), big.NewRat(-3, 7), big.NewRat(5, 1), big.NewRat(22, 7)}
	xsPartners  = []string{"m", "s-1", "[pi]", "10*3", "g.m-3"}
)

// xsCodes arma los códigos del barrido: cada unidad sola y con cinco prefijos
// si es métrica, cada una con los doce exponentes, ±1000 incluidos. Los
// códigos con ±1000 salen aparte, en heavy: son los que arman enteros de
// cientos de miles de bits (los de [pi] tardan segundos cada uno en main) y
// llevaban el barrido normal de 6 s a casi un minuto.
func xsCodes(t testing.TB, custom bool) (normal, heavy []string) {
	t.Helper()
	m, err := essence.Load(xsReader(custom))
	if err != nil {
		t.Fatal(err)
	}
	var variants []string
	add := func(code string, metric bool) {
		variants = append(variants, code)
		if metric {
			for _, p := range xsPrefixes {
				variants = append(variants, p+code)
			}
		}
	}
	for _, b := range m.BaseUnits {
		if !custom {
			add(b.Code, true)
		}
	}
	for _, u := range m.DefinedUnits {
		// Con el XML propio se barren solo las unidades propias y las oficiales
		// de las que dependen.
		if !custom || strings.HasPrefix(u.Code, "[t_") || u.Code == "[pi]" {
			add(u.Code, u.IsMetric)
		}
	}
	if !custom {
		for _, p := range m.Prefixes {
			variants = append(variants, p.Code+"m", p.Code+"g")
		}
	}
	for _, v := range variants {
		for _, e := range xsExponents {
			if e == "1000" || e == "-1000" {
				heavy = append(heavy, v+e)
			} else {
				normal = append(normal, v+e)
			}
		}
	}
	return normal, heavy
}

// xsPartner elige la otra unidad de code por un hash del código, no por su
// posición: así agregar o mover códigos entre los dos barridos no cambia la
// línea de los demás.
func xsPartner(code string) string {
	h := fnv.New32a()
	h.Write([]byte(code))
	return xsPartners[h.Sum32()%uint32(len(xsPartners))]
}

func xsXML(custom bool) string {
	raw, err := os.ReadFile("internal/essence/ucum-essence.xml")
	if err != nil {
		panic(err)
	}
	if !custom {
		return string(raw)
	}
	return strings.Replace(string(raw), "</root>", xsCustomUnits+"</root>", 1)
}

func xsReader(custom bool) io.Reader {
	if !custom {
		return nil
	}
	return strings.NewReader(xsXML(true))
}

func xsService(t testing.TB, custom bool) (ucum.Service, ucum.ExactService) {
	t.Helper()
	svc, err := ucum.NewFromReader(strings.NewReader(xsXML(custom)))
	if err != nil {
		t.Fatalf("NewFromReader: %v", err)
	}
	ex, ok := svc.(ucum.ExactService)
	if !ok {
		t.Fatal("not an ExactService")
	}
	return svc, ex
}

// xsRecord escribe en w lo que las APIs dan para code; partner es la otra
// unidad de Multiply, Divide, ConversionFactor y ConvertRat.
func xsRecord(w io.Writer, svc ucum.Service, ex ucum.ExactService, code, partner string) {
	ferr := func(err error) string {
		if err == nil {
			return "ok"
		}
		return "err:" + err.Error()
	}
	rat := func(r *big.Rat) string {
		if r == nil {
			return "nil"
		}
		return r.Num().String() + "/" + r.Denom().String()
	}
	_, serr := ex.CanonicalRat(big.NewRat(1, 1), code)
	special := errors.Is(serr, ucum.ErrNotRational)
	bits := func(f float64) string {
		if special {
			return "special"
		}
		return fmt.Sprintf("%x", math.Float64bits(f))
	}
	canon, cerr := svc.Canonical(1, code)
	// La primera llamada de un servicio nuevo también se compara.
	fmt.Fprintf(w, "A %s %s %s\n", bits(canon.Value), canon.Code, ferr(cerr))
	for _, v := range xsValues {
		p, err := svc.Canonical(v, code)
		fmt.Fprintf(w, "C %s %s %s\n", bits(p.Value), p.Code, ferr(err))
		if cerr == nil {
			f, err := svc.Convert(v, code, canon.Code)
			fmt.Fprintf(w, "V %s %s\n", bits(f), ferr(err))
		}
		for _, other := range []string{partner, code} {
			for _, op := range []func(a, b ucum.Pair) (ucum.Pair, error){svc.Multiply, svc.Divide} {
				p, err := op(ucum.Pair{Value: v, Code: code}, ucum.Pair{Value: 3, Code: other})
				fmt.Fprintf(w, "M %s %s %s\n", bits(p.Value), p.Code, ferr(err))
				p, err = op(ucum.Pair{Value: 2.5, Code: other}, ucum.Pair{Value: v, Code: code})
				fmt.Fprintf(w, "N %s %s %s\n", bits(p.Value), p.Code, ferr(err))
			}
		}
	}
	for _, r := range xsRats {
		p, err := ex.CanonicalRat(r, code)
		fmt.Fprintf(w, "R %s %s %s\n", rat(p.Value), p.Code, ferr(err))
		if cerr == nil {
			out, err := ex.ConvertRat(r, code, canon.Code)
			fmt.Fprintf(w, "T %s %s\n", rat(out), ferr(err))
		}
		out, err := ex.ConvertRat(r, code, partner)
		fmt.Fprintf(w, "P %s %s\n", rat(out), ferr(err))
	}
	f, err := ex.ConversionFactor(code, partner)
	fmt.Fprintf(w, "F %s %s\n", rat(f), ferr(err))
	if cerr == nil {
		f, err = ex.ConversionFactor(code, canon.Code)
		fmt.Fprintf(w, "G %s %s\n", rat(f), ferr(err))
	}
}

// xsLine devuelve el hash corto de xsRecord. Con UCUM_SWEEP_SHOW igual a la
// clave, escribe el texto.
func xsLine(key string, svc ucum.Service, ex ucum.ExactService, code, partner string) string {
	h := sha256.New()
	var w io.Writer = h
	if os.Getenv("UCUM_SWEEP_SHOW") == key {
		w = io.MultiWriter(h, os.Stderr)
	}
	xsRecord(w, svc, ex, code, partner)
	return hex.EncodeToString(h.Sum(nil)[:8])
}

// xsSweep corre el barrido y devuelve clave -> hash. La clave dice el XML
// (oficial u propio), el caché (hot: un servicio recorrido con otro orden y
// otros hilos; cold: un servicio nuevo por código) y el código. Con heavy
// corre los códigos pesados; si no, los demás. Con sample solo corre los de
// la muestra (xsSampled).
func xsSweep(t testing.TB, heavy, sample bool) map[string]string {
	t.Helper()
	res := make(map[string]string)
	var mu sync.Mutex
	for _, custom := range []bool{false, true} {
		xml := "official"
		if custom {
			xml = "custom"
		}
		codes, hcodes := xsCodes(t, custom)
		if heavy {
			codes = hcodes
		}
		svc, ex := xsService(t, custom)
		var wg sync.WaitGroup
		const workers = 8
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := len(codes) - 1 - w; i >= 0; i -= workers {
					code := codes[i]
					if sample && !xsSampled(code) {
						continue
					}
					partner := xsPartner(code)
					key := xml + " hot " + code
					line := xsLine(key, svc, ex, code, partner)
					csvc, cex := xsService(t, custom)
					ckey := xml + " cold " + code
					cline := xsLine(ckey, csvc, cex, code, partner)
					mu.Lock()
					res[key] = line
					res[ckey] = cline
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
	}
	return res
}

// xsSampled dice si code entra en la muestra de 1/16 que corre bajo -race. Va
// por un hash del código: es determinista, y trae los hot y los cold de cada
// código elegido.
func xsSampled(code string) bool {
	h := fnv.New32a()
	h.Write([]byte(code))
	return h.Sum32()%16 == 0
}

// xsSampleKeys deja de want las claves de los códigos de la muestra.
func xsSampleKeys(want map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range want {
		// La clave es "xml hot|cold código".
		if parts := strings.SplitN(k, " ", 3); len(parts) == 3 && xsSampled(parts[2]) {
			out[k] = v
		}
	}
	return out
}

func xsReadGolden(t testing.TB, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := make(map[string]string)
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		i := strings.LastIndexByte(sc.Text(), '\t')
		if i < 0 {
			t.Fatalf("bad golden line %q", sc.Text())
		}
		out[sc.Text()[:i]] = sc.Text()[i+1:]
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func xsWriteGolden(t testing.TB, path string, res map[string]string) {
	t.Helper()
	keys := make([]string, 0, len(res))
	for k := range res {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	for _, k := range keys {
		fmt.Fprintf(zw, "%s\t%s\n", k, res[k])
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// xsCompare devuelve las claves cuyo hash difiere, falta o sobra.
func xsCompare(got, want map[string]string) []string {
	var bad []string
	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			bad = append(bad, k)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			bad = append(bad, k)
		}
	}
	sort.Strings(bad)
	return bad
}

// xsRun barre, escribe o compara con el dorado, y comprueba que el dorado
// tenga las claves que el generador no puede dejar de pedir.
func xsRun(t *testing.T, heavy bool, path string, must []string) {
	sample := xsRace
	got := xsSweep(t, heavy, sample)
	if os.Getenv("UCUM_SWEEP_WRITE") == "1" {
		xsWriteGolden(t, path, got)
		t.Logf("golden written: %d lines", len(got))
		return
	}
	want := xsReadGolden(t, path)
	xsCheckCoverage(t, want, must)
	if sample {
		want = xsSampleKeys(want)
		xsCheckCoverage(t, want, nil)
	}
	if bad := xsCompare(got, want); len(bad) > 0 {
		n := len(bad)
		if n > 10 {
			bad = bad[:10]
		}
		t.Fatalf("%d of %d lines differ from the golden, first: %q", n, len(want), bad)
	}
}

// xsCheckCoverage no depende del generador: el dorado tiene que traer las
// claves de must, y tantas cold como hot.
func xsCheckCoverage(t *testing.T, want map[string]string, must []string) {
	t.Helper()
	if len(want) < 100 {
		t.Fatalf("golden has only %d lines", len(want))
	}
	hot, cold := 0, 0
	for k := range want {
		switch {
		case strings.Contains(k, " hot "):
			hot++
		case strings.Contains(k, " cold "):
			cold++
		}
	}
	if hot == 0 || hot != cold {
		t.Errorf("golden has %d hot and %d cold lines, want equal and nonzero", hot, cold)
	}
	for _, k := range must {
		if _, ok := want[k]; !ok {
			t.Errorf("golden lacks %q", k)
		}
	}
}

// La muestra de -race no puede quedar vacía ni ser todo el dorado, y trae los
// dos lados de cada código. Corre sin -race: es la lógica de la muestra.
func TestExactSweepSample(t *testing.T) {
	want := xsReadGolden(t, xsGoldenPath)
	s := xsSampleKeys(want)
	if len(s)*32 < len(want) || len(s)*8 > len(want) {
		t.Errorf("sample has %d of %d lines, want about 1/16", len(s), len(want))
	}
	hot, cold := 0, 0
	for k := range want {
		_, in := s[k]
		if code := strings.SplitN(k, " ", 3)[2]; in != xsSampled(code) {
			t.Fatalf("%q: in sample %v, sampled code %v", k, in, !in)
		}
	}
	for k := range s {
		if strings.Contains(k, " hot ") {
			hot++
		} else if strings.Contains(k, " cold ") {
			cold++
		}
	}
	if hot == 0 || hot != cold {
		t.Errorf("sample has %d hot and %d cold lines, want equal and nonzero", hot, cold)
	}
}

func TestExactSweepGolden(t *testing.T) {
	if testing.Short() {
		t.Skip("the sweep takes a few seconds")
	}
	xsRun(t, false, xsGoldenPath, []string{
		"official hot km100", "official cold km-100", "official hot m", "official cold m-1",
		"official hot ukat-100", "custom hot [t_frac]100", "custom cold [t_neg]-100",
	})
}

// El barrido de los códigos con ±1000 tarda más de un minuto: solo con
// UCUM_SWEEP_HEAVY=1 (make sweep-heavy).
func TestExactSweepHeavyGolden(t *testing.T) {
	if os.Getenv("UCUM_SWEEP_HEAVY") != "1" {
		t.Skip("slow: set UCUM_SWEEP_HEAVY=1 (make sweep-heavy)")
	}
	xsRun(t, true, xsHeavyGoldenPath, []string{
		"official hot deg1000", "official cold Gb-1000", "official hot [pi]1000", "official cold kOe-1000",
		"custom hot [pi]-1000", "custom cold [pi]1000",
		"official hot km1000", "official cold km-1000", "official hot m1000", "official cold m-1000",
		"official hot ukat-1000", "custom hot [t_frac]1000", "custom cold [t_neg]-1000",
	})
}

// El comparador tiene que ver un hash cambiado, uno que falta y uno que sobra.
func TestExactSweepComparatorSeesDifferences(t *testing.T) {
	want := map[string]string{"a": "1", "b": "2", "c": "3"}
	if bad := xsCompare(map[string]string{"a": "1", "b": "2", "c": "3"}, want); len(bad) != 0 {
		t.Errorf("equal maps differ: %v", bad)
	}
	for name, got := range map[string]map[string]string{
		"changed": {"a": "1", "b": "9", "c": "3"},
		"missing": {"a": "1", "b": "2"},
		"extra":   {"a": "1", "b": "2", "c": "3", "d": "4"},
	} {
		if bad := xsCompare(got, want); len(bad) != 1 {
			t.Errorf("%s: got %v, want exactly one difference", name, bad)
		}
	}
}
