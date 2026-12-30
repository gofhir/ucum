package ucum_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// Plan 030: ante un corchete vale también el prefijo más largo cuyo resto es una
// unidad métrica (UCUM §4 ■4; §5 ■1: «Square brackets are lexical elements and
// not separate syntactical tokens»). Los valores esperados salen a mano de las
// tablas de UCUM y del XML.

// pbValue exige que 1 en code valga want en canon.
func pbValue(t *testing.T, svc ucum.Service, code, canon string, want float64) {
	t.Helper()
	got, err := svc.Canonical(1, code)
	if err != nil || got.Code != canon || !scClose(got.Value/want, 1) {
		t.Errorf("Canonical(1, %s) = %v, %v, want %v %s", code, got, err, want, canon)
	}
}

// Los códigos oficiales en c/i. Mega es MA, deca DA y peta PT (tabla 1). Del XML:
// [IU] nombra el mismo átomo que [iU], L es 1 dm3, [G] es [g] = 9.80665 m/s2, M[H2O] es 9.80665 kPa
// y M[HG] 133.3220 kPa; la masa canónica es el gramo.
func TestPrefixBeforeBracketCaseInsensitive(t *testing.T) {
	svc, err := ucum.NewCaseInsensitive()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		code, canon string
		want        float64
	}{
		{"MA[IU]", "[iU]", 1e6},
		{"DA[IU]", "[iU]", 10},
		{"PT[IU]", "[iU]", 1e15},
		{"ma[iu]", "[iU]", 1e6},
		{"mA[iU]", "[iU]", 1e6},
		{"MA[IU]/L", "[iU].m-3", 1e9},
		{"MA[IU]-1", "[iU]-1", 1e-6},
		{"MA[IU].MA[IU]", "[iU]2", 1e12},
		// (10^6 · 9.80665)^2.
		{"MA[G]2", "m2.s-4", 96.1703842225e12},
		// Ya valían.
		{"K[IU]", "[iU]", 1000},
		{"MAM[H2O]", "g.m-1.s-2", 9.80665e12},
		{"DAM[HG]", "g.m-1.s-2", 1.33322e9},
	} {
		pbValue(t, svc, c.code, c.canon, c.want)
	}
}

// pbPrefix devuelve la fila del prefijo code del XML.
func pbPrefix(t *testing.T, xml, code string) string {
	t.Helper()
	start := strings.Index(xml, `<prefix Code="`+code+`" `)
	if start < 0 {
		t.Fatalf("no prefix %s", code)
	}
	end := strings.Index(xml[start:], "</prefix>")
	return xml[start : start+end+len("</prefix>")]
}

// pbBefore mueve la fila del prefijo code delante de la de next.
func pbBefore(t *testing.T, xml, code, next string) string {
	t.Helper()
	row := pbPrefix(t, xml, code)
	xml = strings.Replace(xml, row, "", 1)
	at := pbPrefix(t, xml, next)
	return strings.Replace(xml, at, row+at, 1)
}

// pbXML son las definiciones oficiales más units, con «d» antes que «da» y mili
// antes que mega, para que el orden del XML no coincida con el largo.
func pbXML(t *testing.T, units string) string {
	t.Helper()
	xml := dagOfficialXML(t, units)
	xml = pbBefore(t, xml, "d", "da")
	return pbBefore(t, xml, "m", "M")
}

// [leaf] es 1 m y a[leaf] 1 s, las dos métricas.
var pbLeaves = plainUnit("[leaf]", "leaf", "m", "yes") + plainUnit("a[leaf]", "aleaf", "s", "yes")

func TestPrefixBeforeBracketOwnDefinitions(t *testing.T) {
	units := pbLeaves +
		// [nm] no es métrica: da[nm] solo se lee como deci-a[nm].
		plainUnit("[nm]", "nm", "m", "no") + plainUnit("a[nm]", "anm", "s", "yes") +
		// Texto después del corchete.
		plainUnit("[leaf]x", "leafx", "g", "yes") +
		// No métrica que empieza como deci-metro.
		plainUnit("dm[tag]", "tag", "s", "no") +
		// Una definición escrita con el código.
		plainUnit("[wrap]", "wrapped", "da[leaf]", "no")
	svc := dagService(t, pbXML(t, units))
	for _, c := range []struct {
		code, canon string
		want        float64
	}{
		{"da[leaf]", "m", 10},
		{"da[leaf]2", "m2", 100},
		{"d[leaf]", "m", 0.1},
		// «a» es atto.
		{"a[leaf]", "m", 1e-18},
		{"daa[leaf]", "s", 10},
		{"da[nm]", "s", 0.1},
		{"da[leaf]x", "g", 10},
		{"dm[tag]", "s", 1},
		{"[wrap]", "m", 10},
	} {
		pbValue(t, svc, c.code, c.canon, c.want)
	}
	// La propiedad de [wrap] es la de su definición: una longitud.
	if err := svc.ValidateInProperty("m.1", "wrapped"); err != nil {
		t.Errorf("ValidateInProperty(m.1, wrapped) = %v", err)
	}
	if err := svc.ValidateInProperty("s.1", "wrapped"); err == nil {
		t.Error("ValidateInProperty(s.1, wrapped) = nil, want an error")
	}
}

// El largo que cuenta es el del vocabulario en uso: Mu es más largo que M,
// aunque en c/i se escriban Q y MA.
func TestPrefixBeforeBracketOrderIsOfTheVocabulary(t *testing.T) {
	const mu = `<prefix Code="Mu" CODE="Q"><name>x</name><printSymbol>x</printSymbol><value value="1e2">100</value></prefix>`
	units := plainUnit("[leaf]", "leaf", "m", "yes") + plainUnit("u[leaf]", "uleaf", "s", "yes")
	xml := strings.Replace(dagOfficialXML(t, units), "</root>", mu+"</root>", 1)
	pbValue(t, dagService(t, xml), "Mu[leaf]", "m", 100)
}

// En c/i mega es MA, mili M, peta PT y pico P. El código de una definición
// propia no distingue mayúsculas: tampoco el del prefijo, aunque esté escrito
// «Da».
func TestPrefixBeforeBracketOwnDefinitionsCaseInsensitive(t *testing.T) {
	// PT[LEAF] es peta-[leaf] o pico-t[leaf]: vale el prefijo más largo.
	units := pbLeaves + plainUnit("t[leaf]", "tleaf", "s", "yes")
	xml := pbXML(t, units)
	xml = pbBefore(t, xml, "p", "P")
	xml = strings.Replace(xml, `<prefix Code="da" CODE="DA">`, `<prefix Code="da" CODE="Da">`, 1)
	if !strings.Contains(xml, `CODE="Da"`) {
		t.Fatal("deka was not rewritten")
	}
	svc, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(xml))
	if err != nil {
		t.Fatal(err)
	}
	pbValue(t, svc, "MA[LEAF]", "m", 1e6)
	pbValue(t, svc, "DA[LEAF]", "m", 10)
	pbValue(t, svc, "PT[LEAF]", "m", 1e15)
}

// En c/i, con a[leaf] escrito [ALT], deci-[ALT] por gramo daría «da[leaf].g»,
// que se lee deca-[leaf]: Multiply y Divide dan el resultado canónico.
func TestPrefixBeforeBracketComposedCode(t *testing.T) {
	units := plainUnit("[leaf]", "leaf", "m", "yes") +
		ownUnit("a[leaf]", "[ALT]", `isMetric="yes"`, "aleaf", plainValue("s"))
	svc, err := ucum.NewCaseInsensitiveFromReader(strings.NewReader(pbXML(t, units)))
	if err != nil {
		t.Fatal(err)
	}
	a, b := ucum.Pair{Value: 1, Code: "D[ALT]"}, ucum.Pair{Value: 1, Code: "G"}
	for _, c := range []struct {
		name  string
		op    func(v1, v2 ucum.Pair) (ucum.Pair, error)
		canon string
	}{
		{"Multiply", svc.Multiply, "g.s"},
		{"Divide", svc.Divide, "g-1.s"},
	} {
		got, err := c.op(a, b)
		if err != nil || got.Code != c.canon || !scClose(got.Value, 0.1) {
			t.Errorf("%s(1 D[ALT], 1 G) = %v, %v, want 0.1 %s", c.name, got, err, c.canon)
		}
	}
}

// El ejemplo de UCUM §5: «In “ab[c+ef]” either “a” or “ab” could be defined as a
// prefix, but not “ab[c”». «a» es atto y «ab» un prefijo propio de 100.
func TestPrefixBeforeBracketSpecificationExample(t *testing.T) {
	units := plainUnit("[c+ef]", "cef", "m", "yes") + plainUnit("b[c+ef]", "bcef", "s", "yes") +
		plainUnit("ab[c+ef]", "abcef", "g", "yes")
	const ab = `<prefix Code="ab" CODE="AB"><name>x</name><printSymbol>x</printSymbol><value value="1e2">100</value></prefix>`
	for _, c := range []struct {
		name        string
		hasAB, hasA bool
		canon       string
		want        float64
	}{
		{"a and ab", true, true, "m", 100},
		{"only a", false, true, "s", 1e-18},
		{"only ab", true, false, "m", 100},
		{"neither", false, false, "g", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			xml := dagOfficialXML(t, units)
			if !c.hasA {
				xml = strings.Replace(xml, pbPrefix(t, xml, "a"), "", 1)
			}
			if c.hasAB {
				xml = strings.Replace(xml, "</root>", ab+"</root>", 1)
			}
			pbValue(t, dagService(t, xml), "ab[c+ef]", c.canon, c.want)
		})
	}
}

func TestPrefixBeforeBracketErrors(t *testing.T) {
	cs, ci := piServices(t)["sensitive"], piServices(t)["insensitive"]
	for _, c := range []struct {
		code   string
		offset int
		msg    string
	}{
		{"m[foo]", 0, `unknown unit "m[foo]"`},
		{"da[foo]", 0, `unknown unit "da[foo]"`},
		{"cm[foo]3", 0, `unknown unit "cm[foo]"`},
		{"s/m[foo]", 2, `unknown unit "m[foo]"`},
		{"(m[foo])", 1, `unknown unit "m[foo]"`},
		{"m[H2O][foo]", 6, `unexpected token "[foo]"`},
		// El error léxico que sigue al corchete gana; con un exponente en medio
		// gana la unidad desconocida, como en «nope3{».
		{"m[foo]{", 6, "unterminated annotation"},
		{"m[foo]{a b}", 8, "invalid character"},
		{"m[foo]3{", 0, `unknown unit "m[foo]"`},
		{"nope3{", 0, `unknown unit "nope"`},
		// [ft_i] no es métrica (§11 ■1).
		{"k[ft_i]", 0, `unknown unit "k[ft_i]"`},
	} {
		piValidation(t, "Validate("+c.code+")", cs.Validate(c.code), c.code, c.offset, c.msg)
	}
	piValidation(t, "Validate(mA[fOo])", ci.Validate("mA[fOo]"), "mA[fOo]", 0, `unknown unit "mA[fOo]"`)

	err := ci.Validate("MA[IU]1001")
	piValidation(t, "Validate(MA[IU]1001)", err, "MA[IU]1001", 6, "exponent is too large")
	if !errors.Is(err, ucum.ErrExponentTooLarge) {
		t.Errorf("Validate(MA[IU]1001) = %v, want ErrExponentTooLarge", err)
	}
}
