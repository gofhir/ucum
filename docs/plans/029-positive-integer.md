# 029 — Un entero en lugar de una unidad es positivo y sin signo

**Estado:** el usuario decidió rechazar el 0 (2026-12-30). Plan revisado en dos rondas (§8) y aprobado por el usuario el 2026-12-30, incluidos los enteros con signo. Cerrado el 2026-12-30 (§11).

## 1. Problema

`0`, `0.g` y `g/0` son hoy códigos válidos. Lo reportó la sesión de fhirpath el 2026-12-27. Un código
así no sirve como unidad: `Canonical(5, "0.g")` da `0 g`, perdiendo el valor sin aviso, y
`Convert(5, "0.g", "0.g")` falla por división por cero.

## 2. Revisión previa

**UCUM v2.2, leído en su texto:**

- §8 ■1: «A positive integer number may appear in place of a simple unit symbol.»
- Símbolos, ■3: «those digit strings are interpreted as positive integer numbers».
- §18: las unidades forman un grupo y «For each unit u ∈ U there is an inverse unit u⁻¹ such that
  u · u⁻¹ = 1». El 0 no tiene inverso, así que no puede ser una unidad.
- A favor de aceptarlo: §8 ■2, «Only a pure string of decimal digits (‘0’–‘9’) is interpreted as a
  number», y Exhibit 1, `<factor> ::= <digits>`, que admite `0`. Una gramática da la forma, y §8 ■1
  restringe el valor.
- Los ceros a la izquierda (`01`) son un entero positivo: nada los prohíbe. El exponente 0 (`m0`)
  tampoco cambia: §9 ■1 pide un entero, sin «positivo».

**Librerías** (ejecutadas, [evidencia](evidence/029-2026-12-30-probe.txt)): seis aceptan el 0 y no
coinciden en qué vale; `ucum-lhc` lo lee como 1 y `octofhir` entra en pánico con `g/0`. Solo
`ucumvert` lo rechaza. Manda el estándar; la diferencia se registra.

**Uso real:** ninguno en los 10 194 códigos UCUM de los ejemplos oficiales de R4, R4B y R5, ni en los
573 casos de la suite oficial.

**Hallazgo al prototipar: los enteros con signo.** `-2`, `+2`, `m.-2` y `m/+2` también se aceptan hoy, y
`Canonical(1, "m.-2")` da `-2 m`. Aquí no hay contradicción: §8 ■2 pide «a pure string of decimal
digits» y el `<factor>` de Exhibit 1 no lleva signo; el signo es solo del exponente. Los rechazan
`ucum-lhc`, `ucum` (jmandel), `atomic-ehr` y `ucumvert`; los acepta Ucum-java y, a medias, `octofhir`. Uso real:
ninguno en los mismos datos. Es la misma regla y la misma línea del parser, así que entra en el 029.

## 3. Cambio

En `internal/expr/parser.go`, `parseComp`, donde un número ocupa el lugar de una unidad:

Las dos comprobaciones van después de consumir el número, para que el error léxico que le sigue conserve
su precedencia; la posición se toma antes.

1. Si el token empieza por `+` o `-`: error de sintaxis con la posición del signo; dice que solo un
   exponente lleva signo.
2. Si el valor es 0 (`0`, `00`): error de sintaxis con la posición del número; dice que debe ser un
   entero positivo.

Los dos vocabularios y las definiciones de un XML propio usan ese mismo parser: una definición con
`Unit="0.m"` pasa a estar rota como cualquier otra que no se puede leer (la de una arbitraria no se lee, y no cambia). El valor numérico de una
fila o de un prefijo (`value="0"`) no es un código y no cambia.

**Lo que no cambia:** `01` y `m0`; el entero 1 implícito de `/m` y de `{a}`; los signos de los exponentes
(`m-2`, `m+2`, `10*-2`); el cálculo. Sin API nueva ni dependencias.

**Contrato que cambia** (se dice en el README, el godoc y el mensaje del commit): `Validate("m/0")` pasa a
rechazar; el error de `m/0` es de validación con posición y ya no es `ErrDivisionByZero`. Este sigue
vivo: divisor de valor cero en `Divide`, y factores cero que vienen de un XML propio. Las
comprobaciones del motor se quedan, porque esos XML las alcanzan. `Convert`,
`ConvertRat` y `ConversionFactor` dan `ConversionError`, que nombra los dos códigos y no lleva posición, como con
cualquier código inválido; `CanonicalRat` da `ValidationError`, con ella.
También dejan de leerse los códigos guardados con esos enteros que compuso una versión anterior
(`Multiply` de `-2.m` por `s` daba `-2.m.s`), y una propiedad pierde la unidad propia cuya definición los use.
Entre dos errores del mismo código gana el que está primero, como hoy (`nope.m1001` da el de `nope`), y una
anotación sin cerrar justo después del número (`0{`) sigue dando su error.

## 4. Tests

1. Nuevo, público, en los dos vocabularios. Esperados de §8:
   - rechaza con su posición exacta: `0`, `00`, `0.g`, `g/0`, `/0`, `0{a}`, `(0)`, `g/(m.0)`, `-2`, `+2`,
     `m.-2`, `m/+2`, `-0` (el error del signo, no el del 0), `(-2)`; y `0{`, `0.m1001` y `m1001.0`, con el
     error que gana. También `+0`, `000`, `m.-12` y `+2{`, sin los que sobreviven cuatro implementaciones
     equivocadas;
   - acepta, con su valor **y** su código canónico: `1`, `2`, `01`, `10`, `m0`, `m+0`, `m-0`, `m-2`, `m+2`,
     `10*-2`, `/m`, `{a}`, `2.5` (= 10).
2. Ningún método acepta esos códigos: `Canonical`, `Convert`, `IsComparable`, `Multiply`, `Divide`,
   `ValidateInProperty`, `Analyze`, `ValidateCanonicalUnits`, los tres exactos y `fhir`. El error es del tipo de cada método (§3), con `From`
   y `To` en su orden, y no es `ErrDivisionByZero`.
3. `ErrDivisionByZero` sigue saliendo por las mismas rutas con unidades propias. Cada test que usa hoy un
   factor cero conserva lo que prueba, y para eso el sustituto depende del test:
   - los que quieren un código que se lee y no se expande (orden de los errores, código nombrado, tipos,
     no expandir): `m/[zero]`, en los dos servicios y también en el exacto;
   - los que prueban la guarda del destino o del divisor: `[zero]` solo, porque `m/[zero]` falla antes de
     llegar a ella (`TestDivideByZero`, `Convert(1, "1", "0")` y
     `TestConvertRatRejectsIncomparableAndZero`, que exige el error en sus dos llamadas);
   - `TestNegZeroFactorIsCoherent`: una unidad sin dimensión de valor 0; `TestComposerExactOutput`: `2/((1.A))`;
   - `TestUnitsOnlyExpansionMatchesFull`: `[zero].m` se expande, con valor 0, en los dos modos (dos
     errores iguales no bastan), y un divisor cero falla.

   Hay tests que seguirían en verde sin probar nada: `TestNoPanicOnZeroDivisor` omite sus cinco casos si
   el código no valida, y sus vecinos de `Convert` y `Multiply`, `TestComparatorRejectsUncanonicalizable` y
   `fhir/valuebound_test.go` pasarían por el error de sintaxis. Todos exigen que el código valide y que
   el error sea `ErrDivisionByZero`. En `TestValueBoundFHIRPrecedence` gana el valor grande; la división por cero
   se comprueba con uno pequeño.
4. Definición propia con `0.m` o `-2.m`: la primera llamada que la canonicaliza falla.
5. `FuzzValidate`: se quita la excepción del factor cero; una unidad que se canonicaliza y es lineal se
   convierte a sí misma y da exactamente 1 (con tolerancia, `NaN` pasaría). Propiedad nueva: ningún código aceptado tiene un entero 0 o con signo en el
   lugar de una unidad, buscado en el texto sin anotaciones, corchetes ni exponentes. Las semillas
   inválidas se quedan. El corpus `FuzzProductUnits/f19a65962245ba81`, que usa un factor cero, se complementa
   con una unidad propia sin dimensión de valor 0, que da el mismo `0 m2103`.
6. XML oficial: los casos de Ucum-java, la suite oficial y los barridos, sin cambios.
7. Mutaciones: quitar cada comprobación; mirar solo `0` y no `00`; rechazar solo `-`; dar el error del 0 a `-0`; rechazar también el
   exponente 0 o con signo; rechazar los ceros a la izquierda; posición equivocada. Se vuelven a correr
   las que usan los tests modificados.

## 5. Documentación

README («Errors»: la salida de `Canonical(1, "m/0")`, su párrafo, el ejemplo de `errors.Is` y el de precedencia; lo que dice del fuzz; las diferencias
con Ucum-java), godoc de `ErrDivisionByZero` (en `errors.go` y en `ucumerr`) y de `Validate`, y los
comentarios de `canonicalize.go`, `convert.go` y los tests que dicen que un factor cero es UCUM bien formado.

## 6. Fuera de alcance

- `2+10`: §9 dice «Thus, 2+10 means 2¹⁰ = 1024», pero Exhibit 1 no da exponente a `<factor>` y la suite oficial
  marca inválido `10+3/ul` (caso 1-108). Se rechaza, y ya lo documentan el README y
  `TestIntegerFactorTakesNoExponent`; `ucum-lhc` y `ucumvert` dan 1024. No hay nada pendiente.
- **La posición de un error dentro de una definición** se da como si fuera del código que se escribió:
  con `[X]` = `m.m.m.nope`, `Canonical(1, "[X]")` dice «position 6» de un código de 3 bytes. Es anterior y
  común a toda definición rota (reproducido en v4.6.4); este cambio solo añade un caso. Candidato a otro
  incremento.
- **Un símbolo propio con dígitos antes de un corchete** (`2[tag]`): §8 ■2 lo lee como símbolo, y hoy se corta
  en `2` y `[tag]`, así que no se puede escribir (reproducido en v4.6.4). Solo XML propios. Candidato a otro
  incremento.
- El `[pi]` propio mal definido, que apaga el control de dominio de las tangentes (027 §3): `Unit="+1"` se suma a
  las definiciones que lo causan.
- Un entero que no cabe en `int` es un error, como hoy.
- Los defectos pendientes de 028 §6.

## 7. Criterio de salida

- Los rechazos de §4.1 y §4.2 fallan en v4.6.4 y pasan con el cambio; los controles y la precedencia pasan en ambos.
- Con el XML oficial solo cambian los códigos con un entero 0 o con signo.
- Todas las mutaciones con el resultado esperado al cierre; `make check` y `make sweep` en verde.

## 8. Ronda adversarial del plan

### Ronda 1 (2026-12-30, dos Codex)

Los dos implementaron el cambio en una copia y confirman que rechazar ambos casos es lo correcto y que
las citas son exactas. Los mismos 16 tests fallan; con fixtures corregidos, B dejó la suite en verde.

| Hallazgo | Resolución |
|---|---|
| A, B (alta): la posición de un error en una definición propia excede el código escrito | **Confirmado, anterior**: pasa con toda definición rota. Fuera, §6 |
| B (alta): `m/[zero]` no llega a la guarda del divisor | **Aceptado**, §4.3 |
| A, B (media): tests que seguirían en verde sin probar nada (cinco `SKIP`) | **Aceptado**, §4.3 |
| A, B (media): la invariante del fuzz no vale para `2.B` ni `Cel2`; el corpus pierde un caso | **Aceptado**, §4.5 |
| B (media): comprobar también el código canónico, `m±0` y el error de `-0` | **Aceptado**, §4.1 |
| A (media): cambia qué error gana en `0{` y `0.m1001` | **Aceptado en parte**: `0{` conserva el suyo; en `0.m1001` gana el primero, como con `nope.m1001` |
| A (media): códigos guardados que compuso una versión anterior; una base propia con `Code="-2"` | **Aceptado** lo primero, §3. Lo segundo no: §3 ■2 de UCUM excluye el signo menos de los símbolos |
| B (media): documentar `ConversionError` y ampliar la lista de textos | **Aceptado**, §3 y §5 |
| A (baja): `2.Cel` da `2 K` | **Rechazado**: es la convención documentada de 027 §3 |

### Ronda 2 (2026-12-30, los mismos dos Codex)

El diseño no cambia. A comparó 13 298 resultados con la v4.6.4: solo difieren los códigos con un entero
0 o con signo. B implementó §3 y migró los tests: la suite pasa, y nueve implementaciones
equivocadas se detectan.

| Hallazgo | Resolución |
|---|---|
| A, B (media): `CanonicalRat` da `ValidationError` | **Aceptado**, §3 y §4.2 |
| A, B (media): `TestConvertRatRejectsIncomparableAndZero` queda sin probar su guarda | **Aceptado**, §4.3 |
| B (media): `TestUnitsOnlyExpansionMatchesFull` acepta dos errores iguales | **Aceptado**, §4.3 |
| B (media): faltan `+2{`, `+0`, `000`, `m.-12` y comprobar `From` y `To` | **Aceptado**, §4.1 y §4.2 |
| B (media): la identidad del fuzz deja pasar `NaN`; el corpus necesita una unidad de escala cero | **Aceptado**, §4.5 |
| A, B (baja): arbitrarias, cita de UCUM, README, criterio de salida | **Aceptados** |

No se abre una tercera: lo aceptado son tests, texto y precisiones de lo que la implementación ya hace.

## 9. Implementación (2026-12-30)

- Antes del cambio fallaban los 18 rechazos en los dos vocabularios y los tests de métodos, `fhir` y
  definiciones; los controles y la precedencia pasaban. `0.m1001` cambia de error y va con los rechazos.
- Los tests migrados se vieron fallar con su guarda rota, salvo los que comprueban que un código **no** se
  expande, y `TestNegZeroFactorIsCoherent`, que tampoco detectaba antes el atajo de `range.go` (lo ve K200).
- Mutaciones nuevas K446–K456; con las 54 que usan tests modificados, 65 de 65 con lo esperado.
- La comprobación del factor 0 de `product.go` ya no se alcanza desde un código; se conserva.

## 10. Code review

### Ronda 1 (2026-12-30, dos Codex)

A comparó 11 248 códigos por vocabulario en toda la API con la versión anterior: cada diferencia es un
entero 0 o con signo. B rompió las guardas de cada test migrado y todos fallaron.

| Hallazgo | Resolución |
|---|---|
| B (media): ningún test ve que se acepte `m.+2` ni `((0))` | **Confirmado**: casos nuevos, K457 y K458 |
| B (baja): si `[z1]` dejara de valer 0, `FuzzProductUnits` no lo notaría | **Confirmado**: `TestProductByAUnitOfValueZero` |
| B (baja): la expresión del fuzz no ve `-2m` | **Confirmado**: un signo al comienzo de un componente basta |
| A (media): `[pi]` con `Unit="+1"` apaga el control de las tangentes | **Anterior**: v4.6.4 hace lo mismo con `Unit="nope"` (027 §3). §6 |
| A (baja): `2[tag]` se corta en dos | **Anterior**, §6 |
| A (baja): el README no nombra los prefijos de valor 0 ni la excepción de las arbitrarias | **Aceptado**: README y godoc |
| A (baja): un comentario nuevo en inglés | **Aceptado** |
| A (baja): el README dice que la posición de un error está dentro del código, y `Validate("m/")` da el final y `""` da −1 | **Rechazado**: anterior a este cambio y sin relación con él |

### Ronda 2 (2026-12-30, los mismos dos Codex)

A: nada medio ni alto; 315 casos de gramática y 3 744 canonicalizaciones sin diferencias. B: tres de los cuatro huecos
de la ronda 1, cerrados; la expresión del fuzz no rechaza ningún código válido (más de 34 000).

| Hallazgo | Resolución |
|---|---|
| B (media): ningún test ve una posición buscada por el texto del número (`m0/0`, `m-2/-2`) | **Confirmado**: casos nuevos y K459 |
| B (media): el test de `[z1]` usa otra copia de la unidad que el fuzz | **Confirmado**: un solo servicio; se vio fallar con valor 1 |
| A (baja): lo que cuenta es el valor canónico (`0 Cel` no divide por cero); una tangente propia tampoco cambia; el corpus del fuzz | **Aceptados**: README y godoc |

### Ronda 3 (2026-12-30, los mismos dos Codex)

A: nada medio ni alto. B: los dos huecos de la ronda 2, cerrados, y uno nuevo.

| Hallazgo | Resolución |
|---|---|
| B (media): ningún test ve un número con ceros a la izquierda leído como octal (`010` daría 8) | **Confirmado** en una copia, para factores y exponentes, con toda la suite en verde; el hueco es anterior al 029. Casos `08`, `010` y `m010`; K460 y K461 |

La ronda 3 no convergió, solo por tests. El usuario aprobó corregir y cerrar sin una cuarta ronda.

## 11. Cierre (2026-12-30)

- Mutaciones: la lista completa dio lo esperado antes de agregar K460 y K461, que se corrieron aparte. Producción no
  cambió entre las dos corridas.
- `make check`, `make sweep` y `make check-packages`, en verde.
- Producción: dos comprobaciones en `parseComp`; el resto son comentarios, documentación y tests.
- Al publicar: avisar a la sesión de fhirpath, que reportó el entero 0.
