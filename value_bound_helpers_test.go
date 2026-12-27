package ucum_test

import (
	"strings"
	"testing"

	"github.com/gofhir/ucum/v4"
)

// composedXMLService es un servicio con el XML oficial y un prefijo propio
// q = 10^-9999 (plan 024 §3.2): el código que arman Multiply y Divide al juntar
// «m999» con «qm» es «qm1000», de unos 33 M bits, aunque cada operando quepa.
func composedXMLService(t testing.TB) ucum.Service {
	t.Helper()
	const prefix = ` <prefix Code="q" CODE="QQ">
  <name>quecto-ish</name><printSymbol>q</printSymbol>
  <value value="1e-9999">q</value>
 </prefix>
`
	svc, err := ucum.NewFromReader(strings.NewReader(dagOfficialXML(t, prefix)))
	if err != nil {
		t.Fatalf("NewFromReader: %v", err)
	}
	return svc
}
