package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"
)

// officialUnits son los códigos de las unidades base y definidas de
// ucum-essence.xml, leídas del archivo del repo (la herramienta corre desde su
// raíz).
var officialUnits = readUnits("internal/essence/ucum-essence.xml")

func readUnits(path string) []string {
	raw, err := os.ReadFile(path)
	if err != nil {
		fail("%v (run the command from the root of the repository)", err)
	}
	var doc struct {
		Base []struct {
			Code string `xml:"Code,attr"`
		} `xml:"base-unit"`
		Units []struct {
			Code string `xml:"Code,attr"`
		} `xml:"unit"`
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	// El archivo se declara en ascii: los bytes son los mismos en UTF-8.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	if err := dec.Decode(&doc); err != nil {
		fail("%v", err)
	}
	out := make([]string, 0, len(doc.Base)+len(doc.Units))
	for _, b := range doc.Base {
		out = append(out, b.Code)
	}
	for _, u := range doc.Units {
		out = append(out, u.Code)
	}
	return out
}

// officialXML es ucum-essence.xml.
func officialXML() string {
	raw, err := os.ReadFile("internal/essence/ucum-essence.xml")
	if err != nil {
		fail("%v (run the command from the root of the repository)", err)
	}
	return string(raw)
}

// piXML es el XML oficial con un [pi] cuyo valor es 2^k, un entero de k+1 bits y
// de tamaño k+2.
func piXML(k int) string {
	doc := officialXML()
	a := strings.Index(doc, `<unit Code="[pi]"`)
	b := a + strings.Index(doc[a:], "</unit>") + len("</unit>")
	pi := fmt.Sprintf(`<unit Code="[pi]" CODE="[PI]" isMetric="no" class="dimless">
  <name>pi</name><printSymbol>pi</printSymbol><property>number</property>
  <value Unit="1" UNIT="1" value="%s">pi</value>
 </unit>`, pow2(k).String())
	return doc[:a] + pi + doc[b:]
}

// qXML es el XML oficial con el prefijo q = 10^-9999.
func qXML() string {
	const prefix = ` <prefix Code="q" CODE="QQ">
  <name>q</name><printSymbol>q</printSymbol>
  <value value="1e-9999">q</value>
 </prefix>
`
	return strings.Replace(officialXML(), "</root>", prefix+"</root>", 1)
}
