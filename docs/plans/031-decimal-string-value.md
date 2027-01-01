# 031 — `Decimal.String` pierde el valor

**Estado:** plan revisado en dos rondas (§7), 2026-12-31. Falta la aprobación del usuario.

## 1. Problema

`fhir.Decimal.String`, con precisión ilimitada, corta en 20 decimales y quita los ceros. Un valor chico se pierde sin error:

| Caso | v4.6.6 | Correcto |
|---|---|---|
| `ConvertDecimal("1", "nm3", "m3")` | `"0."` | `"0.000000000000000000000000001"` |
| `ParseDecimal("6e-21")` | `"0.00000000000000000001"` | `"0.000000000000000000006"` |
| `5 + 1e-25` | `"5."` | `"5.0000000000000000000000001"` |

Además, `"0."` y `"5."` no son un `decimal` válido de FHIR.

## 2. Revisión previa

**FHIR, leído en R4, R4B y R5** (`datatypes.html`):

- «The precision of the decimal value has significance: e.g. 0.010 is regarded as different to 0.01, and the
  original precision should be preserved».
- «Implementations SHALL handle decimal values in ways that preserve and respect the precision of the value as
  represented for presentation purposes».
- La expresión regular exige un dígito después del punto: `(\.[0-9]+)?` en R4 y `(\.[0-9]{1,17})?` en R5.

**Lo que promete el código:** «A value with unlimited precision is rendered exactly when it can be — as an integer or a
terminating decimal — and to a bounded number of digits when it cannot». Los tres casos terminan y no salen exactos.

**Otras implementaciones:** `java.math.BigDecimal` (ejecutada), que FHIR nombra como ejemplo, conserva `1e-30`. Ucum-java
(leída) no se comparó en este punto. fhirpath (leída) usa su propio decimal, no `fhir.Decimal`: no la afecta.

**Alcance medido** ([evidencia](evidence/031-2026-12-31-probe.md)): de 1, 5, 0.5 y 1.0 en los 840 códigos comunes de
FHIR hacia su unidad canónica, 3 308 conversiones: 21 terminan en punto (p. ej. `5 ng/U`).

**Decisión sobre lo existente:** mejorar la rama ilimitada de `String`. Lo demás se toma como está.

## 3. Diseño

Solo la rama `sigFigs <= 0` de `String`, en `fhir/decimal.go`:

1. `big.Rat.FloatPrec` (biblioteca estándar) dice si el valor termina y en cuántos lugares. Si termina, se escribe con
   esos lugares: exacto y sin ceros de más. Un entero es el caso de 0 lugares.
2. Si no termina, se redondea a 20 lugares como hoy, más los ceros que haya antes del primer dígito si el valor es
   menor que 0.1. El error queda bajo media unidad del lugar 20 o, si es menor que 0.1, de la cifra 20.
3. Se quitan los ceros finales de ese redondeo y, si queda suelto, el punto: 5 + 1/(3·10^45) da `"5"`.

Cambios de salida: los valores que terminan después del lugar 20 (hoy cortados); los que no terminan y son menores que
0.1, que se calculan con más lugares (1/30 pasa de 19 a 20 cifras; el texto puede coincidir); y los que no terminan y
redondean a un entero, que pierden el punto suelto (`"10."` pasa a `"10"`). `Rat`, `Float64`, `ParseDecimal` y todo valor con precisión
declarada quedan igual. Se actualiza el godoc de `String`.

## 4. Fuera de alcance

**La precisión declarada: candidato a otro incremento.** La ronda 1 mostró que estos casos tienen una sola causa:
`Decimal` guarda cifras significativas, y una suma se resuelve en lugares decimales. Corregirlos por separado empeora otros.

| Caso (v4.6.6) | Da | Debería dar |
|---|---|---|
| `4.5 + 5.45` | `"10"` | `"10.0"`, resuelto en décimas |
| `1.0 - 1.0` | `"0.00"` | `"0.0"` |
| 9.5 con una cifra | `"10"` | `"1e1"` si se declaró una cifra; `"10"` si viene de `1.5e1 - 5.5` |
| `"1e1"` releído | sin precisión | una cifra; pero entonces `9e0 + 0.5` se escribe `"1e1"` |

También fuera: `100` sigue sin declarar precisión (convención documentada); el límite de 18 dígitos de R5; los textos
que `ParseDecimal` acepta y FHIR no; y un valor de más de un millón de lugares, que se escribe bien pero `ParseDecimal`
no relee.

## 5. Tests primero

Los esperados salen de FHIR, de la aritmética a mano o de un oráculo de división entera dígito a dígito (cociente y resto,
sin `FloatString` ni `FloatPrec`). Se compara el **texto completo**: comparar solo el valor deja pasar ceros de más.

1. Los casos de §1, con sus negativos.
2. Todo `n / (2^a·5^b)` con a y b de 0 a 40, varios n y los dos signos: el texto del oráculo, la expresión regular de R4 y el
   mismo valor al releerlo.
3. Entero enorme y fracción diminuta en el mismo valor: 10^40 + 10^-40.
4. No termina: 1/3, 2/3 (redondea hacia arriba), 1/30, 100/3, 1/(3·10^30), 5 + 1/(3·10^45), 1/(3·10^70), y a los dos lados de 0.1, de 1 y de 10.
   Doble redondeo: con m = 1 + 5·10^-21, el propio m y m ± 1/(3·10^50), con los dos signos.
5. Los 840 códigos comunes hacia su unidad canónica, con entrada ilimitada: 827 contra el oráculo, y los 13 que dan
   `ErrNotRational` (`B`, `[pH]`…) nombrados uno a uno.
6. Un valor con precisión declarada no cambia: los tests del 020 quedan sin tocar.
7. Fuzz de numerador, denominador y escala decimal contra el oráculo: con `int64` solos no se llega a 10^-70.
8. Costo y límite: 10^-1000000, con la salida completa verificada y releída; y 1 + 1/(3·5^999999), que da `"1"` (medido por
   la ronda 2: 0.2 s y 13.7 MB). Entre 0.19 s y 1.41 s según la carga de la máquina: el tope del test es 10 s, que
   solo distingue un costo cuadrático.

**Mutaciones** desde K478: 20 lugares fijos para todos; tratar todo como si no terminara; un lugar menos; un lugar más; no sumar los ceros
iniciales; truncar en vez de redondear; no quitar el punto; no quitar los ceros; perder la fracción larga de un valor
con parte entera grande; redondear a 40 y después a 20; tope de 999 999 lugares; tope de 64 en los que no terminan.

## 6. Criterio de salida

Con precisión ilimitada: ninguna salida termina en punto; todo valor que termina, hasta un millón de lugares, se relee
idéntico (por construcción: `FloatPrec` da los lugares exactos, y los tests lo muestrean); el que no termina coincide con el oráculo. Ninguna expectativa existente cambia. Mutaciones detectadas; `make check`,
`make sweep` y `make check-packages` en verde.

Sin dependencias nuevas ni excepciones a la regla 5.

## 7. Revisión adversarial del plan

### Ronda 1 (2026-12-31): dos Codex, diseño (a) y tests (b)

El plan tenía tres partes: A (el valor perdido), B (el acarreo de 9.5 con una cifra) y C (contar cifras en `1e1`).

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| Con C, `9e0 + 0.5` pasa de `"9.5"` a `"1e1"` | a (alta) | **Aceptado**, reproducido: C sale |
| Con B, `1.5e1 - 5.5` pasa de `"10"`, correcto, a `"1e1"` (visto al verificar el anterior) | — | B sale; §4 |
| `1e0` y `0.00e-2` no conservan la precisión; `0xdead` cambia con C | a (media) | Sin objeto al salir C; §4 |
| «Al menos 20 cifras» es falso: al quitar ceros, 0.1 ± 1/(3·10^45) da `"0.1"` | a (alta) | **Aceptado:** se promete una cota del error (§3) |
| Más de un millón de lugares no se relee | a, b (alta) | **Aceptado:** dominio en §6 |
| La igualdad exacta no vale para precisión declarada (428 conversiones) | a, b (alta) | **Aceptado:** §6 solo habla de ilimitada |
| `refString` redondea dos veces: 9.5 - 10^-100 con una cifra | a, b (alta) | **Aceptado** para el oráculo nuevo; el del 020 no se usa |
| Sobreviven: perder la fracción de 10^40 + 10^-40, truncar 2/3, agregar ceros | b (alta, media) | **Aceptado:** §5 y mutaciones |
| El test de costo debe verificar la salida | b (media) | **Aceptado** |
| `E` mayúscula, `e+01`, ceros iniciales | b (media) | Sin objeto al salir C |

Verificado por ellos: A lleva los 21 casos a 0, sin salidas inválidas, y `2^a·5^b` con a y b de 0 a 40 se relee exacto.

### Ronda 2 (2026-12-31): los mismos, sobre el plan reducido

El diseño no cambia. La cota de §3.2 se cumplió en 61 307 casos, `go test ./...` pasa sin tocar expectativas y las nueve
mutaciones de la ronda se detectan.

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| Un `big.Rat` sin reducir, 3·(10^21+1)/(3·10^21), da `"1"` | a (alta) | **Rechazado:** solo se arma modificando el entero que devuelve `Rat.Num()`; toda operación de `math/big` reduce. Reducir en cada llamada cobra un máximo común divisor a todos por un valor corrupto |
| Doble redondeo, un tope de 999 999 lugares y uno de 64 sobreviven a los tests | b (alta, media, media) | **Aceptado:** §5 y mutaciones |
| Inventario de cambios incompleto (`"10."`) | a (media) | **Aceptado:** §3 |
| Un periódico de salida corta también cuesta 0.2 s | a (media) | **Aceptado:** §5.8 |
| 13 de los 840 códigos no se convierten | a, b (baja, media) | **Aceptado:** §5.5 |
| 1 s es un umbral frágil: 0.19 a 1.41 s | b (media) | **Aceptado:** §5.8 |

## 8. Implementación y code review

Implementado el 2027-01-01, tests primero: los 7 tests nuevos fallaban antes del cambio (`1 nm3` daba `"0."`).

### Ronda 1 (dos Codex, copias separadas)

Ningún valor equivocado encontrado. Hallazgos:

| Hallazgo | Resolución |
|---|---|
| Un entero simple perdió su camino corto: `42` pasó de 40 a 89 ns y de 2 a 8 asignaciones | Aceptado: vuelve `IsInt` antes de `FloatPrec`; test de asignaciones y K493 |
| Sobrevivía un `String` que borra el valor del receptor | Aceptado: se compara el valor antes y después; K490 |
| Sobrevivía escribir `"0"` bajo el menor float64 | Aceptado: caso 1/(3·10^400); K491 |
| Sobrevivían los ceros de relleno con más de 20 lugares | Aceptado: caso 0.01 − 1/(3·10^40); K492 |
| El cero no estaba en estos tests | Aceptado: `TestDecimalValueIntegers` |
| K483 redondeaba antes de cortar; la descripción de K487 decía 40 fijo | Aceptado: K483 trunca con división entera; K487 descrita bien |
| La cuenta de convertibles era relativa | Aceptado: 827 fijo |
| `1 + 1/(3·5^100000)` tarda 4 ms (antes 0.02 ms) | Rechazado: una fracción de 232 000 bits armada a mano; el costo no es cuadrático y el atajo propuesto cubre solo parte de los casos |
| 1/3 pasa de 225 a 345 ns por `decimalExponent` | Rechazado: 120 ns no justifican otra rama |
| Documentar los 17 decimales de R5 y el límite de `ParseDecimal` | Rechazado: límites ya registrados en este plan; el de `ParseDecimal` es de la lectura |
| Excluir `.gocache` de la copia de mutaciones | Rechazado: esa carpeta la crea el revisor, no existe en el repo |

### Ronda 2 (dos Codex): converge

Sin hallazgos medios ni altos. Los enteros vuelven a su costo original (2 asignaciones). Detectados los cuatro defectos que
sobrevivían en la ronda 1 y seis nuevos. El test de asignaciones pasa 100 veces con 1 y 4 núcleos, también con `-race`. Con
un divisor 8 veces más largo, `1 + 1/(3·5^k)` tarda 27 veces más, no 64: no es cuadrático. Único hallazgo, bajo y corregido:
la descripción de K491.

## 9. Cierre (2027-01-01)

- `make check`, `make sweep` y `make check-packages` en verde, sobre el mismo `fhir/decimal.go` y los mismos tests del commit.
- Mutaciones completas: 529 de 529 con el resultado esperado (`make mutations`, corrida en dos mitades).
- Ninguna expectativa existente cambió. Sin dependencias nuevas ni ADR.
- Pendiente, como candidato propio: la precisión declarada (§4).
