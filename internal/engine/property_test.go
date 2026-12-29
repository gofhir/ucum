package engine

import (
	"encoding/xml"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4/internal/expr"
	"github.com/gofhir/ucum/v4/internal/model"
)

// Plan 028: las formas de una propiedad, fila por fila, contra esperados que no
// salen de la expansión de esta librería.

// officialRow es una fila del XML, leída aquí sin el cargador.
type officialRow struct {
	Code      string `xml:"Code,attr"`
	Arbitrary string `xml:"isArbitrary,attr"`
	Property  string `xml:"property"`
}

func officialRows(t *testing.T) []officialRow {
	t.Helper()
	raw, err := os.ReadFile(essenceFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Base    []officialRow `xml:"base-unit"`
		Defined []officialRow `xml:"unit"`
	}
	dec := xml.NewDecoder(strings.NewReader(strings.Replace(string(raw), `encoding="ascii"`, `encoding="UTF-8"`, 1)))
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return append(doc.Base, doc.Defined...)
}

var factorPattern = regexp.MustCompile(`^(.*?)(-?\d+)?$`)

// keyOfCanonicalText es la clave de una forma canónica escrita como código de
// unidades base («m2.s-3»), armada aquí sin dimensionKey.
func keyOfCanonicalText(t *testing.T, text string) string {
	t.Helper()
	if text == "" || text == "1" {
		return ""
	}
	var parts []string
	for _, factor := range strings.Split(text, ".") {
		m := factorPattern.FindStringSubmatch(factor)
		exponent := 1
		if m[2] != "" {
			n, err := strconv.Atoi(m[2])
			if err != nil {
				t.Fatal(err)
			}
			exponent = n
		}
		parts = append(parts, fmt.Sprintf("%q%d", m[1], exponent))
	}
	sort.Strings(parts)
	return strings.Join(parts, ".")
}

// En estas filas Java 1.0.10 da error: el esperado sale de la unidad de
// referencia que declara el XML (UCUM §21 ■3), reducida a unidades base a mano.
var javaFailsOn = map[string]string{
	"Cel": "K", "[degF]": "K", "[degRe]": "K", // K, K/9 y K/4
	"[hp'_X]": "1", "[hp'_C]": "1", "[hp'_M]": "1", "[hp'_Q]": "1", // referencia 1
	// nV: V = J/C y J = N.m, con N = kg.m/s2.
	"B[10.nV]": "g.m2.s-2.C-1",
	// m2/s4/Hz, con Hz = s-1.
	"[m/s2/Hz^(1/2)]": "m2.s-3",
}

// Cada unidad oficial, sola en una propiedad, la describe con la forma que da
// Ucum-java; una fila que falta no la tapa otra de la misma propiedad.
func TestPropertyFormOfEveryOfficialUnit(t *testing.T) {
	s := boundService(t, "")
	cases, outs := loadJavaRun(t)
	java := map[string]javaOut{}
	for i, c := range cases {
		if c.Source == "xml-atom" && c.Op == "canonical" {
			java[c.Args[1]] = outs[i]
		}
	}
	rows := officialRows(t)
	indexed := 0
	for _, units := range s.unitsByProperty {
		indexed += len(units)
	}
	if len(rows) != 312 || indexed != len(rows) {
		t.Fatalf("%d rows in the XML and %d indexed by property, want 312 and 312", len(rows), indexed)
	}
	compared, arbitrary, failing := 0, 0, 0
	for i, row := range rows {
		units := s.unitsByProperty[strings.ToLower(row.Property)]
		at := slices.IndexFunc(units, func(u *model.Unit) bool { return u.Code == row.Code })
		if at < 0 {
			t.Errorf("%s is not listed under %q", row.Code, row.Property)
			continue
		}
		out, ok := java[row.Code]
		if !ok {
			t.Fatalf("%s: no Java case", row.Code)
		}
		var want string
		switch {
		case out.Status != "ok":
			text, ok := javaFailsOn[row.Code]
			if !ok {
				t.Fatalf("%s: Java fails and there is no expected form", row.Code)
			}
			want = keyOfCanonicalText(t, text)
			failing++
		case row.Arbitrary == "yes":
			// Java descarta su dimensión. No es conmensurable con ninguna otra
			// (§24 ■3): aquí es su propia base.
			want = fmt.Sprintf("%q1", row.Code)
			arbitrary++
		default:
			want = keyOfCanonicalText(t, out.B)
			compared++
		}
		// El nombre lleva el número de fila: «l» y «L» solo difieren en la caja.
		property := fmt.Sprintf("row %d", i)
		s.unitsByProperty[property] = []*model.Unit{units[at]}
		got, err := s.canonicalFormsOfProperty(property)
		if err != nil || !reflect.DeepEqual(got, map[string]bool{want: true}) {
			t.Errorf("%s: forms %v, %v, want %q", row.Code, got, err, want)
		}
	}
	if compared != 262 || arbitrary != 41 || failing != 9 {
		t.Errorf("%d compared with Java, %d arbitrary and %d failing in Java, want 262, 41 and 9", compared, arbitrary, failing)
	}
}

// Solo regresión: con el XML oficial, leer el código de cada unidad da las
// mismas formas, porque ningún código se lee como otra cosa.
func TestOfficialPropertyFormsMatchReadingTheCodes(t *testing.T) {
	for _, insensitive := range []bool{false, true} {
		t.Run(fmt.Sprintf("insensitive=%t", insensitive), func(t *testing.T) {
			s, err := New(strings.NewReader(boundXML(t, "")), insensitive)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]map[string]bool{}
			for _, u := range s.model.Units() {
				code, atom := u.Code, u
				if insensitive {
					code, atom = u.CodeCI, s.model.LookupCI(u.CodeCI)
				}
				term, err := s.parser.Parse(code)
				if err != nil {
					t.Fatalf("%s: %v", code, err)
				}
				if sym := expr.LoneSymbol(term); sym == nil || sym.Prefix != nil || sym.Exponent != 1 || sym.Unit != atom {
					t.Fatalf("%s is not read as its atom", code)
				}
				can, err := s.canonicalOfDefinition(u.Code, unitsOnly)
				if err != nil {
					t.Fatalf("%s: %v", u.Code, err)
				}
				property := strings.ToLower(u.Property)
				if want[property] == nil {
					want[property] = map[string]bool{}
				}
				want[property][dimensionKey(can)] = true
			}
			if len(want) != 101 || len(s.Properties()) != 101 {
				t.Fatalf("%d and %d properties, want 101", len(want), len(s.Properties()))
			}
			for property, forms := range want {
				got, err := s.canonicalFormsOfProperty(property)
				if err != nil || !reflect.DeepEqual(got, forms) {
					t.Errorf("forms of %q = %v, %v, want %v", property, got, err, forms)
				}
			}
		})
	}
}
