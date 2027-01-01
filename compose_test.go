package ucum_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gofhir/ucum/v4"
)

func composer(t testing.TB, svc any) ucum.UnitComposer {
	t.Helper()
	c, ok := svc.(ucum.UnitComposer)
	if !ok {
		t.Fatalf("%T does not satisfy UnitComposer", svc)
	}
	return c
}

func newComposer(t testing.TB) ucum.UnitComposer {
	t.Helper()
	svc, err := ucum.New()
	if err != nil {
		t.Fatal(err)
	}
	return composer(t, svc)
}

type composeCase struct {
	left  string
	div   bool
	right string
	want  string
}

func checkComposed(t *testing.T, c ucum.UnitComposer, cases []composeCase) {
	t.Helper()
	for _, tc := range cases {
		op, name := c.ComposeProduct, "*"
		if tc.div {
			op, name = c.ComposeQuotient, "/"
		}
		got, err := op(tc.left, tc.right)
		if err != nil || got != tc.want {
			t.Errorf("%q %s %q = %q, %v; want %q", tc.left, name, tc.right, got, err, tc.want)
		}
	}
}

// The examples of HL7/FHIRPath#32 (FHIR-58137), the rows of plan 032 §1 and the
// rows of the Java reference engine that follow the rule.
func TestComposeFHIRPathExamples(t *testing.T) {
	checkComposed(t, newComposer(t), []composeCase{
		// HL7 text.
		{"m", true, "s", "m/s"},
		{"1", true, "s", "/s"},
		{"mg", true, "d", "mg/d"},
		{"1", true, "m2", "/m2"},
		{"km/g", false, "km/g", "km2/g2"},
		// Plan §1.
		{"mg/mL", false, "L", "mg.L/mL"},
		{"mg/g", false, "mg/g", "mg2/g2"},
		{"[IU]", true, "mL", "[IU]/mL"},
		{"[iU]/kg/h", false, "kg", "[iU]/h"},
		// Java 5.10.0.
		{"mg/kg", true, "d", "mg/(kg.d)"},
		{"/(h.kg)", true, "L", "/(h.kg.L)"},
		{"m.s-1", true, "kg", "m/(s.kg)"},
		{"10*3", true, "10*6", "/10*3"},
		{"[IU]/kg", true, "h", "[IU]/(kg.h)"},
		// Java puts 173 after min; the rule writes the number first.
		{"mL/min/(173.10*-2.m2)", false, "h", "mL.10*2.h/(173.min.m2)"},
		// Annotations are dropped (decision D2).
		{"mL{total}", true, "h", "mL/h"},
		// Plan §7.
		{"m.s-1", false, "kg", "m.kg/s"},
		{"m/s", false, "kg", "m.kg/s"},
	})
}

// The canonical value does not see whether the units were kept: these do.
func TestComposeKeepsAtomsAndNumbers(t *testing.T) {
	checkComposed(t, newComposer(t), []composeCase{
		{"L", true, "l", "L/l"},
		{"[IU]", true, "[iU]", "[IU]/[iU]"},
		{"mL", true, "L", "mL/L"},
		{"mg{a}/mL{b}", false, "mL", "mg"},
		{"{score}", true, "h", "/h"},
		{"{a}", false, "{b}", "1"},
		{"m", true, "m", "1"},
		{"173", true, "100", "173/100"},
		{"100", false, "10*-2", "100/10*2"},
		{"2.m", true, "m", "2"},
		{"2.m", true, "4.s", "m/(2.s)"},
		{"4", false, "m", "4.m"},
		{"m", true, "100", "m/100"},
		{"10", false, "10*", "10.10*"},
		{"m/(s/(kg.h))", false, "1", "m.kg.h/s"},
		{"1", true, "m/(s/(kg.h))", "s/(m.kg.h)"},
		{"m0.s.m", false, "1", "m.s"},
		{"m0", false, "1", "1"},
		// An atom that cancels keeps the place where it first appeared.
		{"m.s/m.m", false, "1", "m.s"},
		{"kg.m/kg", false, "kg", "kg.m"},
		{"s", false, "m", "s.m"},
		{"%", false, "%", "%2"},
		{"m999", false, "m", "m1000"},
		// The exponents cancel after passing the limit.
		{"m1000.m1000", false, "/m1000", "m1000"},
	})
}

func TestComposeRefusesSpecialUnits(t *testing.T) {
	c := newComposer(t)
	for _, tc := range []composeCase{
		{left: "Cel", right: "1"},
		{left: "1", right: "Cel"},
		{left: "m/(s.Cel)", right: "1"},
		{left: "1", right: "m/(s.Cel)"},
		{left: "Cel0", right: "m"},
		{left: "m", right: "[pH]0"},
		{left: "Cel/min", right: "min"},
		{left: "Cel", div: true, right: "Cel"},
		{left: "dB", right: "1"},
	} {
		op := c.ComposeProduct
		if tc.div {
			op = c.ComposeQuotient
		}
		got, err := op(tc.left, tc.right)
		var ve *ucum.ValidationError
		if got != "" || !errors.Is(err, ucum.ErrNotComposable) || errors.Is(err, ucum.ErrNotLinear) || errors.As(err, &ve) {
			t.Errorf("%q, %q = %q, %v; want ErrNotComposable and no ValidationError", tc.left, tc.right, got, err)
		}
	}
}

// A custom XML can give a special unit a very long code: the error cuts it.
func TestComposeCutsALongCodeInTheError(t *testing.T) {
	c := composer(t, collisionService(t,
		`<unit Code="`+strings.Repeat("a", 4096)+`" CODE="Q" isMetric="no" isSpecial="yes"><name>q</name>`+
			`<value Unit="cel(1 K)" UNIT="CEL(1 K)"><function name="Cel" value="1" Unit="K"/></value></unit>`))
	_, err := c.ComposeProduct("Q", "1")
	if !errors.Is(err, ucum.ErrNotComposable) {
		t.Fatalf("got %v; want ErrNotComposable", err)
	}
	if msg := err.Error(); !strings.Contains(msg, strings.Repeat("a", 64)) || strings.Contains(msg, strings.Repeat("a", 65)) {
		t.Errorf("the error has %d bytes: %.200s", len(msg), msg)
	}
}

// An error of an operand is the ValidationError of the other methods.
func TestComposeOperandErrors(t *testing.T) {
	c := newComposer(t)
	for _, tc := range []struct {
		left, right, bad string
		cause            error
	}{
		{"xyz", "m", "xyz", nil},
		{"m", "xyz", "xyz", nil},
		{"Cel", "m/", "m/", nil},
		{"", "m", "", nil},
		{"m1001", "1", "m1001", ucum.ErrExponentTooLarge},
		{"1", strings.Repeat("m.", 600) + "m", strings.Repeat("m.", 600) + "m", ucum.ErrCodeTooLong},
	} {
		for _, op := range []func(string, string) (string, error){c.ComposeProduct, c.ComposeQuotient} {
			got, err := op(tc.left, tc.right)
			var ve *ucum.ValidationError
			if got != "" || !errors.As(err, &ve) || ve.Code != tc.bad || errors.Is(err, ucum.ErrNotComposable) {
				t.Errorf("%.20q, %.20q = %q, %v; want a ValidationError for %.20q", tc.left, tc.right, got, err, tc.bad)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Errorf("%.20q, %.20q: %v is not %v", tc.left, tc.right, err, tc.cause)
			}
		}
	}
}

// longCode is a code of distinct atoms, prefix+unit for every prefix of UCUM.
func longCode(unit string) string {
	prefixes := strings.Fields("Y Z E P T G M k h da d c m u n p f a z y Ki Mi Gi Ti")
	atoms := make([]string, 0, 10*len(prefixes))
	for _, u := range strings.Fields(unit) {
		for _, p := range prefixes {
			atoms = append(atoms, p+u)
		}
	}
	return strings.Join(atoms, ".")
}

// A composition that cannot be written: the operands are valid, so the error is
// no ValidationError.
func TestComposeUnwritableResults(t *testing.T) {
	c := newComposer(t)
	bytesA, bytesB := longCode("m g s K C cd rad mol"), longCode("L Pa J W N V Hz")
	for name, tc := range map[string]struct {
		left, right string
		cause       error
	}{
		"exponent": {"m1000", "m", ucum.ErrExponentTooLarge},
		"length":   {bytesA, bytesB, ucum.ErrCodeTooLong},
		"number":   {"1000000000.1000000000", "1000000000", nil},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := c.ComposeProduct(tc.left, tc.right)
			var ve *ucum.ValidationError
			if got != "" || !errors.Is(err, ucum.ErrNotComposable) || errors.As(err, &ve) {
				t.Fatalf("got %q, %v; want ErrNotComposable and no ValidationError", got, err)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Errorf("%v is not %v", err, tc.cause)
			}
		})
	}
}

// The limit of a code is counted before writing, with every separator and
// parenthesis: exactly MaxCodeLength is written. A short spelling of a custom
// XML can be written with a very long code.
func TestComposeLengthBoundary(t *testing.T) {
	for _, tc := range []struct {
		left  string
		div   bool
		right string
		extra int // bytes of the result besides the long code
	}{
		{"Q", false, "1", 0},
		{"Q", false, "m", 2},
		{"2.Q", false, "1", 2},
		{"1", true, "Q", 1},
		{"m", true, "Q", 2},
		{"1", true, "Q.m", 5},
		{"1", true, "Q.m.s", 7},
		{"1", true, "2.Q", 5},
		{"m.s", true, "Q", 4},
	} {
		for _, length := range []int{ucum.MaxCodeLength, ucum.MaxCodeLength + 1} {
			long := strings.Repeat("a", length-tc.extra)
			c := composer(t, collisionService(t,
				`<unit Code="`+long+`" CODE="Q" isMetric="no"><name>l</name><value Unit="m" UNIT="M" value="1"/></unit>`))
			op := c.ComposeProduct
			if tc.div {
				op = c.ComposeQuotient
			}
			got, err := op(tc.left, tc.right)
			switch {
			case length <= ucum.MaxCodeLength && (err != nil || len(got) != length):
				t.Errorf("%s, %s (div=%v): %d bytes, %v; want %d", tc.left, tc.right, tc.div, len(got), err, length)
			case length > ucum.MaxCodeLength && (!errors.Is(err, ucum.ErrCodeTooLong) || !errors.Is(err, ucum.ErrNotComposable)):
				t.Errorf("%s, %s (div=%v): %d bytes, %v; want ErrCodeTooLong", tc.left, tc.right, tc.div, len(got), err)
			}
		}
	}
}

// Components above MaxValueBits compose, and so can the result: composing does
// not expand.
func TestComposeDoesNotExpand(t *testing.T) {
	const big1000 = "'1000/'1000.'1000"
	svc, err := ucum.New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Canonical(1, big1000); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Fatalf("the operand must be above the bound, got %v", err)
	}
	checkComposed(t, composer(t, svc), []composeCase{{big1000, true, "'1000", "1"}})

	custom := dagService(t, dagOfficialXML(t,
		`<unit Code="[scale]" CODE="[SCALE]" isMetric="no"><name>s</name><property>number</property><value Unit="m1000/m1000" value="1"/></unit>`))
	checkComposed(t, composer(t, custom), []composeCase{{"[scale]500", false, "[scale]500", "[scale]1000"}})
	if _, err := custom.Canonical(1, "[scale]1000"); !errors.Is(err, ucum.ErrValueTooLarge) {
		t.Errorf("Canonical([scale]1000) = %v; want ErrValueTooLarge", err)
	}
}

// Units of a custom XML with the same Code, and prefixes with the same Code: the
// composed code can name only one of them.
func TestComposeReadBackComparesAtomsNotSpellings(t *testing.T) {
	units := collisionService(t,
		`<unit Code="[qu]" CODE="QA" isMetric="no"><name>a</name><value Unit="m" UNIT="M" value="1"/></unit>`+
			`<unit Code="[qu]" CODE="QB" isMetric="no"><name>b</name><value Unit="s" UNIT="S" value="1"/></unit>`)
	prefixes := collisionService(t,
		`<prefix Code="zx" CODE="QA"><name>a</name><value value="2"/></prefix>`+
			`<prefix Code="zx" CODE="QB"><name>b</name><value value="3"/></prefix>`)
	for _, tc := range []struct {
		c      ucum.UnitComposer
		a, b   string
		bWrite string
	}{
		{composer(t, units), "QA", "QB", "[qu]"},
		{composer(t, prefixes), "QAM", "QBM", "zxm"},
	} {
		for _, pair := range [][2]string{{tc.a, "1"}, {tc.a, tc.b}} {
			got, err := tc.c.ComposeQuotient(pair[0], pair[1])
			if got != "" || !errors.Is(err, ucum.ErrNotComposable) {
				t.Errorf("%s / %s = %q, %v; want ErrNotComposable", pair[0], pair[1], got, err)
			}
		}
		checkComposed(t, tc.c, []composeCase{{tc.b, false, "1", tc.bWrite}})
	}
}

// Plan §3.7: a unit of value zero is not seen, since that needs the definitions
// expanded.
func TestComposeZeroValuedUnitIsNotDetected(t *testing.T) {
	svc := dagService(t, dagOfficialXML(t,
		`<unit Code="[zero]" CODE="[ZERO]" isMetric="no"><name>z</name><value Unit="1" value="0"/></unit>`))
	if _, err := svc.Divide(ucum.Pair{Value: 1, Code: "[zero]"}, ucum.Pair{Value: 1, Code: "[zero]"}); !errors.Is(err, ucum.ErrDivisionByZero) {
		t.Fatalf("Divide = %v; want ErrDivisionByZero", err)
	}
	checkComposed(t, composer(t, svc), []composeCase{{"[zero]", true, "[zero]", "1"}})
}

// The case-insensitive service reads its vocabulary and writes the
// case-sensitive one.
func TestComposeCaseInsensitive(t *testing.T) {
	svc, err := ucum.NewCaseInsensitive()
	if err != nil {
		t.Fatal(err)
	}
	checkComposed(t, composer(t, svc), []composeCase{
		{"MG", true, "d", "mg/d"},
		{"GS", false, "1", "G"},
		{"[IU]", true, "[iU]", "1"},
		{"M", false, "S-1", "m/s"},
	})
	// "G" is gauss in what was written and gram in what this service reads.
	if got, err := svc.Canonical(1, "G"); err != nil || got.Code != "g" {
		t.Errorf("Canonical(1, G) = %v, %v; want the gram", got, err)
	}
}

func TestComposeFromEveryConstructor(t *testing.T) {
	xml := dagOfficialXML(t, "")
	for name, build := range map[string]func() (ucum.Service, error){
		"New":                ucum.New,
		"NewExact":           func() (ucum.Service, error) { return ucum.NewExact() },
		"NewCaseInsensitive": ucum.NewCaseInsensitive,
		"NewFromReader":      func() (ucum.Service, error) { return ucum.NewFromReader(strings.NewReader(xml)) },
		"NewCaseInsensitiveFromReader": func() (ucum.Service, error) {
			return ucum.NewCaseInsensitiveFromReader(strings.NewReader(xml))
		},
	} {
		svc, err := build()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, err := composer(t, svc).ComposeQuotient("m", "s"); err != nil || got != "m/s" {
			t.Errorf("%s: m / s = %q, %v", name, got, err)
		}
	}
}

func TestComposeConcurrent(t *testing.T) {
	c := newComposer(t)
	codes := []string{"mg/mL", "L", "mg/g", "[IU]", "m.s-1", "kg", "10*3", "mL/min/(173.10*-2.m2)"}
	want := make([]string, 0, len(codes)*len(codes))
	compose := func() []string {
		got := make([]string, 0, cap(want))
		for _, a := range codes {
			for _, b := range codes {
				out, err := c.ComposeQuotient(a, b)
				if err != nil {
					t.Errorf("%q / %q: %v", a, b, err)
				}
				got = append(got, out)
			}
		}
		return got
	}
	want = compose()
	if want[1] != "mg/(mL.L)" || want[9] != "1" {
		t.Fatalf("mg/mL / L = %q, L / L = %q", want[1], want[9])
	}
	c = newComposer(t) // a cold cache for the goroutines
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got := compose(); !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		}()
	}
	wg.Wait()
}
