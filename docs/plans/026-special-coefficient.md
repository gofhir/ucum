# 026 — El coeficiente de una escala especial es un número, no un código

**Estado:** plan aprobado por el usuario (2026-12-28), tras la ronda 1 (§8); implementado y
revisado en tres rondas (§9), cerrado (§10).

## 1. Problema

`Function.Reference` (`internal/model/model.go`) escribe la referencia de una escala
especial como texto, `value + "." + Unit`, y la lee como código UCUM. En un código el punto
multiplica y un número es un entero, así que un coeficiente que no es un entero chico se
lee mal. Con una escala propia (`NewFromReader`), `<function name="Cel" value="V" Unit="K"/>`,
`Canonical(1)` da en v4.6.1:

| V | Da | Debe dar |
|---|---|---|
| 5 | 1370.75 K | 1370.75 K |
| 0.5, .25, 0.123… | **0 K, sin error** | 137.075 K, 68.5375 K, … |
| 1.5 | **1 370 750 000 000 K, sin error** | 411.225 K |
| 1e30 | error: no es un entero | 2.7415e32 K |
| 1e9999 | error: código demasiado largo | la API exacta da el valor |

Al revés, hacia la escala, 0.5 da «division by zero». Pasa igual en las escalas
logarítmicas, de raíz y con prefijo. El XML oficial no lo sufre: sus 21 coeficientes son
enteros de 1 a 10.

## 2. Revisión previa

**Estándar** (ucum.org/ucum, v2.2, leído el 2026-12-28):

- §21 ■2: una unidad especial es la terna (u, f, f⁻¹), donde u ∈ U es «the "corresponding"
  proper unit of s».
- §21 ■3: «m = f⁻¹(r) × u».
- §22 ■4, con prefijo α: «x = f⁻¹(αx')».
- §23 ■1, la gramática de la definición: `<special-unit> ::= <function-symbol>"("
  <floating-point-number>" "<term>")"`. **El coeficiente es un número de punto flotante** y
  la unidad es obligatoria. ■2: esa expresión no es un código UCUM.

u es una unidad con su magnitud: `cel(0.5 K)` es u = 0.5 K, y 1 vale (1 + 273.15) × 0.5 K =
137.075 K. Que en un código el punto sea multiplicación (§8 ■2: «"2.5" means 2 × 5 and is
not equal to 5/2») vale para los códigos, no para el atributo `value` del XML, que es un
número: el de las unidades comunes ya se lee así (plan 023).

**Librerías:**

| Librería | Qué hace | Cómo se comprobó |
|---|---|---|
| `@lhncbc/ucum-lhc` 8.0.1 (NLM) | `baseFactor_ = parseFloat(function.value)`, y multiplica: 137.075 K y 411.225 K | Lectura de `ucumXmlDocument.js`; las conversiones, ejecutadas cambiando la magnitud de `Cel` y `B[V]` (no se cargó un XML) |
| Ucum-java 1.0.10 | No lee `<function>`: los valores están fijos en sus handlers. No sirve de referencia | Bytecode, y ejecutado: `Cel` no se canonicaliza con ningún coeficiente |
| `gofhir/server` | Usa esta librería | — |

**Decisión:** mejorar. El coeficiente se multiplica como número.

## 3. Diseño

`referenceOf` (`canonicalize.go`) devuelve el número y el texto de la unidad por separado:

- con unidad nativa (tangentes), 1 y la unidad nativa, como hoy: el coeficiente no se usa;
- si no, `Function.Value` y `Function.Unit`.

`canonicalizeSymbol` los usa como a los de cualquier unidad: expande el texto de la unidad y
multiplica por el número (`mode.read`, así que en solo unidades es 0 o 1). `definitionBound`
suma los bits del número a la cota del texto. `Function.Reference` se elimina: fuera de esto
solo la usa un ayudante de `special_test.go`, que pasa a comparar número y unidad.

Una escala especial sin unidad (`Unit=""` u omitida) sigue siendo error, ahora «UCUM
expression is empty»: §23 la exige, y leerla como 1 sería dar un valor sin avisar. Las
tangentes no usan la unidad declarada, así que sin ella siguen dando radianes, como en
v4.6.1.

Consecuencias:

- Con XML propio, un coeficiente fraccionario o mayor que un entero de 64 bits vale lo que
  dice, y `ValidateInProperty` deja de ver un 0 donde hay 0.5.
- Con XML propio, una unidad de 1024 bytes cabe: antes el coeficiente la pasaba del límite.
- Con XML propio, `Unit="/m"` deja de ser error de sintaxis y se lee como en una unidad
  común; cambian los textos de error de una referencia mal escrita.
- La cota cambia, porque cuenta el número y no el texto: `Cel` baja 2 bits, `lg(1 1)` 4, y
  las tangentes quedan igual. Con el XML oficial, un código a pocos bits del límite
  (2 por cada `Cel`, 4 por cada `B`, ninguno por las tangentes, por max(1, |exponente|))
  puede pasar de rechazado a aceptado, y cambia la cifra del mensaje. Con XML propio
  también puede subir: 32 veces `Cel(1e-9999 K)`, que hoy da 0, pasa a
  `ErrValueTooLarge`, que es lo correcto.

## 4. Fuera de alcance

- Que una escala con unidad nativa ignore su coeficiente: es deliberado y documentado
  (`%[slope]` declara `deg` y el handler da radianes).
- Que una definición que usa otra escala especial con prefijo pierda el prefijo (§9): otro
  defecto, anterior y con otra causa.
- El entero 0 como unidad (decisión pendiente del usuario).

`fix:`, 4.6.2. Sin API nueva ni dependencias.

## 5. Criterio de salida

1. La tabla de §1 da los valores correctos, por `Canonical`, `CanonicalRat`, `Convert` y
   `ConvertRat`, en los dos sentidos.
2. Con el XML oficial, ningún valor, código ni error cambia, salvo la cota (§3): `make sweep`
   (barrido y huella de v4.6.0) sin regenerar nada.
3. `make check` y las mutaciones, verdes. Sin costo nuevo en `Convert` de `Cel`, `dB` y
   `[pH]` (asignaciones).

## 6. Tests

Los que hoy fallan:

- Valores a mano con §21 ■3: `Cel` con 0.5, .25, 1.5, 1e30 y 0.12345678901234 (exacto, por la
  API racional); `lgTimes2` y `sqrt` con 0.5; un prefijo (§22 ■4); una referencia compuesta
  (`K/9` con 0.5) y como diferencia dentro de un término (`J/[c]`).
- El inverso, también con valor esperado: una ida y vuelta sola no sirve, con 1.5 hoy
  vuelve bien desde un valor equivocado. En float64, con tolerancia.
- **Metamórfico:** `value="0.5" Unit="K"` da lo mismo que `value="1" Unit="K/2"` y que una
  unidad común 0.5 K como referencia, en todas las funciones sin unidad nativa y los dos
  vocabularios.
- `1e9999`: `CanonicalRat` da el valor; `Canonical`, `ErrOutOfRange`; el inverso exacto con un
  valor chico, porque el resultado pasa `MaxInputBits`. Uno sobre `MaxValueBits`,
  `ErrValueTooLarge`.
- `ValidateInProperty` con 0.5 como divisor (`m/[frac]`), que hoy falla por un 0 falso.
- `Unit="/m"`, que hoy es error de sintaxis.

Controles, que hoy ya pasan y deben seguir: coeficientes 5, 1e3, −5 y 0 (división por cero al
revés); tangentes, que ignoran su coeficiente; escala sin unidad, error, salvo las tangentes.

A actualizar: `TestBoundHandComputed` (`Cel`, `kCel`), el caso `[preparse]` de
`TestUnitsOnlyExpansionMatchesFull`, que necesita otro ejemplo, y `special_test.go`.

**Mutaciones nuevas:** el coeficiente se ignora; se redondea a entero; se aplica con unidad
nativa; no cuenta en la cota; no pasa por `mode.read` (la detecta el test interno, no el
público); una escala sin unidad vale 1. **A mover:** K384, K392, K392/public, K395 y K400
pierden su texto; K327 lo conserva pero no compila; K382 lo conserva y sobrevive.

También quedan viejos los comentarios de `canonicalize.go` y `unitsonly_test.go` que hablan
del texto de la referencia.

## 7. Prototipo

En una copia, con el cambio de §3: los valores de §1 salen correctos; las suites raíz (sin el
barrido pesado), `fhir`, `decimal`, `essence`, `expr` y `special` pasan sin cambios, y
en `engine` fallan solo los dos tests de §6 que fijan lo viejo. Las 11 550 filas de las 21
unidades especiales oficiales (prefijos, valores, los dos vocabularios) son idénticas, y pasan
`make sweep` y las asignaciones: `Cel` de 77 a 73, `dB` de 60 a 54, `[pH]` de 128 a 124
(ronda 1). Las sondas están en la [evidencia](evidence/026-2026-12-28-probe.txt).

## 8. Ronda adversarial del plan

### Ronda 1 (2026-12-28)

Dos Codex sobre copias con el prototipo: (a) semántica y compatibilidad, (b) tests y alcance.
Los valores de §1 se confirmaron a mano. La corrección no cambió; los hallazgos son del texto.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (a), (b) | alta | «Solo puede aceptar más» y «el oficial no cambia» son falsos en el borde de la cota | **Aceptado:** §3 y §5 |
| (b), (a) | alta | Quitar `Function.Reference` rompe `special_test.go` | **Aceptado:** §3 y §6 |
| (a) | media | `Unit=""` pasaría de error a un valor adimensional; §23 exige la unidad | **Aceptado:** sigue siendo error; probado en el prototipo |
| (a), (b) | media | Con `1e9999` no hay ida y vuelta: pasa `MaxInputBits` | **Aceptado:** §6 |
| (b) | media | Las mutaciones a mover son otras | **Aceptado:** §6 |
| (b) | media | Varios casos ya pasan hoy, y la ida y vuelta no detecta 1.5 | **Aceptado:** §6 los separa |
| (b) | baja | Comentarios viejos; las pruebas con otras librerías no se pueden repetir | **Aceptado:** §6 y evidencia |

## 9. Code review

### Ronda 1 (2026-12-28)

Dos Codex sobre copias: (a) resultados y documentación, (b) tests. Ningún hallazgo sobre el
cambio en sí.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (a) | alta | Una definición que usa otra escala con prefijo pierde el prefijo | **Confirmado, fuera de alcance:** v4.6.1 da lo mismo (abajo). Candidato a 027 |
| (b) | media | Ningún test detecta una cota que cuente solo la mitad más ancha del coeficiente | **Aceptado:** caso de 5000 cifras y K407 |
| (b) | media | Ni un coeficiente perdido en una diferencia con prefijo | **Aceptado:** `k[c]/s` y K408 |
| (b), (a) | media | Las tangentes sin unidad no dan error, como decía el plan | **Aceptado:** §3 y §6 corregidos, con control |
| (a) | baja | La cota baja 2 bits por cada aparición, no por código | **Aceptado:** §3 |
| (a) | baja | El godoc de `Handler` omite la unidad fija | **Aceptado** |
| (b) | baja | K402 además recortaba a 64 bits | **Aceptado:** ahora solo redondea |
| (b) | baja | El metamórfico compara exacto el inverso | **Rechazado:** las tres formas escalan por el mismo racional, así que cualquier diferencia es un defecto |

**Defecto aparte.** `expandDefinition` lee toda definición como si fuera una escala sola
(`specialStandalone`), que deja el prefijo al handler; dentro de una definición nadie lo
aplica. En v4.6.1 y aquí, con XML propio: `3 mCel` da 3 K y no 0.003 K, `3 mCel/s` da 3 K/s, y
`3 m.B` se acepta como 3 m aunque `m.B` escrito directo es error. Ninguna definición del XML
oficial usa una escala especial.

### Ronda 2 (2026-12-28)

Los mismos dos revisores. Las resoluciones de la ronda 1 se confirmaron; ningún hallazgo sobre
el valor del coeficiente ni la memoria de definiciones.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (a) | media | De `lg(1.0000000000000001 1)` a `B`, 0 da 0 y no 4.3e-17 | **Confirmado, fuera de alcance:** v4.6.1 da lo mismo con la referencia escrita como unidad común. Es la precisión del logaritmo de un factor casi 1 |
| (b) | media | Ningún test detecta un coeficiente negativo leído sin signo en una diferencia | **Aceptado:** `[m]/s` y K409 |
| (b) | media | Ni una cota que no cuente el de una referencia sin dimensión | **Aceptado:** `[v]32` y K410 |
| (b) | media | Ni una cota que lo cuente de más | **Aceptado:** `[w]16` y K411 |
| (a) | baja | Cinco textos: baja de la cota por escala, `1` no suma, referencia con otra escala, unidad de 1024 bytes, `J/[c]` | **Aceptado** |
| (b) | baja | K407 cuenta un bit de más en los enteros | **Rechazado:** es una mutación, y se detecta por lo que describe |

### Ronda 3 (2026-12-28)

**Converge:** solo tres hallazgos bajos, ninguno en el comportamiento.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | baja | Ningún test detecta 2 bits de más en la cota de una referencia `1` | **Aceptado:** `B` en `TestBoundHandComputed`; falla con ese cambio |
| (a) | baja | La baja de la cota va por max(1, \|exponente\|) | **Aceptado:** §3 |
| (a) | baja | El comentario sobre la escala sin unidad no exceptúa las tangentes | **Aceptado** |

## 10. Cierre (2026-12-28)

`make check`, `make sweep` (sin regenerar nada) y `tools/costcodes` terminan con 0. Las 447
mutaciones de `scripts/mutations.py` dan lo esperado (12 minutos en dos mitades, más las `M` y
`J`). Después de copiar el árbol para las mutaciones solo cambiaron una fila de
`TestBoundHandComputed` y un comentario.

Quedan fuera, anotados en §9: el prefijo que se pierde en una definición que usa otra escala
especial (candidato a 027) y la precisión del logaritmo de un factor casi 1.
