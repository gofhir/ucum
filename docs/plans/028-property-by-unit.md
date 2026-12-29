# 028 — Las formas de una propiedad salen de sus unidades, no de sus códigos

**Estado:** plan revisado en dos rondas (§8, 2026-12-29); aprobado por el usuario el 2026-12-29, con los códigos repetidos fuera de alcance. Implementado y cerrado el 2026-12-29 (§11).

## 1. Problema

`ValidateInProperty` juzga un código compuesto contra las formas canónicas de las unidades que
declaran la propiedad. `canonicalFormsOfProperty` (`internal/engine/property.go`) guarda de esas
unidades solo el código y lo vuelve a leer como texto. Leído como texto, el código de una unidad
puede ser otra cosa:

- **prefijo más átomo:** con `[leaf]` métrica, `m[leaf]` es mili-`[leaf]`;
- **átomo más exponente:** con `[wide]` definida, `[wide]199` es `[wide]` elevada a 199.

Entonces la propiedad queda descrita por una unidad que no la declara. Con unidades propias
(`NewFromReader`), `[leaf]` = 1 `m` (métrica, propiedad «leaf») y `m[leaf]` = 1 `s` (propiedad
«shaded»), en v4.6.3:

| Llamada | Da | Debe dar |
|---|---|---|
| `ValidateInProperty("1.s", "shaded")` | **error** | nil |
| `ValidateInProperty("1.m", "shaded")` | **nil** | error |

Pasa igual en cualquier orden del XML, con letras (`ax` y `dax`), y si la unidad tapada es
especial o arbitraria. Si `[leaf]` está rota, la propiedad queda sin formas, aunque `m[leaf]` esté
bien. Salida completa en `evidence/028-2026-12-29-probe.txt`.

**El XML oficial no lo sufre:** ninguno de sus 312 códigos es un prefijo más un átomo métrico, en
ninguno de los dos vocabularios (script, 2026-12-29).

## 2. Revisión previa

**Estándar** (ucum.org/ucum, v2.2, leído el 2026-12-29):

- §4 ■4: «The prefix is the longest leading substring that matches a valid prefix where the
  remainder is a valid metric unit atom. If no such prefix can be matched, the unit atom is without
  prefix». **Como código, `m[leaf]` es mili-`[leaf]`**: el parser está bien y no se toca.
- Texto de las tablas: «The kind of quantity indicates the physical property measured». La
  propiedad es una columna de la fila de la unidad, junto a su definición: **la dimensión que
  describe la propiedad es la de esa definición**.
- UCUM no define una operación que valide una propiedad; `ValidateInProperty` es de la librería.

**Librerías:**

- Ucum-java 1.0.10 (ejecutado con los mismos XML): lee `m[leaf]` como mili-`[leaf]`. Su
  `validateInProperty` compara con la propiedad de la única unidad base de la forma canónica, no con
  las unidades que declaran la propiedad: responde «no» a todo «shaded», también en el control sin
  colisión. No sirve de oráculo; la diferencia ya está documentada en el README.
- `ucum-lhc` 8.0.1 (código leído, no ejecutado): no valida propiedades. Busca por dimensión sobre
  los objetos unidad (`getUnitsByDimension`), sin volver a leer códigos. Su `_makeUnit` prueba
  primero el código completo, lo que difiere de §4 ■4 en este caso; manda el estándar.

**`gofhir/server`:** no aplica; el defecto es interno de esta librería.

## 3. Cambio

La propiedad guarda las unidades que la declaran, no sus códigos, y las formas se comparan por
unidad base y exponente, no por su texto:

1. `internal/model`: `BuildIndexes` conserva todas las unidades, primero las base y después las definidas, y las entrega
   con `Units()`. Son los mismos `*Unit` de los índices por código.
2. `internal/engine/engine.go`: `codesByProperty map[string][]string` pasa a
   `unitsByProperty map[string][]*model.Unit`.
3. `internal/engine/property.go`: cada unidad se expande directamente, sin leer su código:

   ```go
   can, err := s.canonicalizeSymbol(&expr.Symbol{Unit: u, Exponent: 1}, specialStandalone, 0, unitsOnly)
   ```

   `specialStandalone` solo actúa si la unidad es especial, y es el contexto que tiene hoy una sola.
4. La clave de una forma cita el código de cada base (`"m"1."s"-1`), ordenada y sin exponentes 0; la
   de una forma sin dimensión es única (vacía). El texto canónico sirve para
   mostrar, pero no distingue la base `ms` al cuadrado de una arbitraria `ms2`: con solo el punto 3,
   `1.XX2` pasaría a medir la propiedad de `ms2`. Los mensajes de error siguen con el texto canónico.

`canonicalOfDefinition` queda para `[pi]`. Sin API pública nueva, sin dependencias y sin nada escrito
a mano sobre unidades concretas. La expansión sigue siendo perezosa.

**Lo que no cambia:** el código `m[leaf]` se lee como mili-`[leaf]` y se juzga por la propiedad de
`[leaf]` (§4 ■4). La comparación dimensional de un compuesto es política de la librería, no de UCUM.

## 4. Tests

1. Nuevo, público, en los dos vocabularios y con un servicio por caso (la memoria de formas taparía
   defectos). Cada caso comprueba lo que acepta y lo que rechaza:
   - prefijo más átomo en ambos órdenes, letras, control sin colisión, átomo más exponente (§9 ■1);
   - la unidad tapada es especial lineal, especial logarítmica, tangente, arbitraria y base;
   - el átomo que tapa está roto; la fila tapada está rota y no se rescata leyendo su texto;
   - el código desnudo, contra las dos propiedades;
   - `CODE` distinto en el vocabulario insensible: ahí la unidad tapada se escribe, y su compuesto
     (`1.ZZ`) mide su propiedad;
   - dos filas ordinarias con el mismo código: cada propiedad se describe con su fila (§6);
   - una propiedad definida por `m0`: mide `1`;
   - dos dimensiones que se escriben igual (`ms` al cuadrado y `ms2`).
2. Esperados independientes, fila por fila y no por propiedad (una fila que falta la taparía otra):
   las formas de las 312 unidades oficiales contra la salida versionada de Ucum-java
   (`testdata/java/`). Cubre 262; las 41 arbitrarias, cuya dimensión Java descarta, se comparan con su
   propia base (§24), y las 9 en que Java da error llevan su esperado a mano. El test fija esas tres
   cifras. Además, `1.kg.m/s2` mide «force», y `1.s` y `1.kg.m.s2` no.
3. `TestUnitsOnlyExpansionMatchesFull` espera hoy el defecto (`[wide]199` como `[wide]` a la 199):
   pasa a expandir cada unidad y no su texto.
4. XML oficial, solo como regresión: las formas de las 101 propiedades iguales a las de leer el
   código, comprobando antes que ningún código `c/s` se lee como prefijo o exponente de otro.
5. Mutaciones: volver a leer el código; rescatar por texto una fila rota; leer por texto solo las
   bases; perder el contexto especial; exponente 2; buscar por código la fila repetida; clave por
   texto; omitir una unidad; ignorar el signo del exponente; no quitar el exponente 0. Se ajusta K388.

## 5. Documentación

- README, «Properties»: una propiedad la describen las definiciones de las unidades que la
  declaran, aunque su código se lea como otra cosa.
- README, «Custom definitions»: un código propio que por sí solo se lee como prefijo más átomo
  métrico (§4 ■4), o como átomo más exponente (§9 ■1), denota eso y no la unidad definida; por
  eso canonicalizar ese código tras cargar no revisa su definición. No se dice que la
  unidad sea inalcanzable: otro prefijo puede alcanzarla si es métrica (`kdax`), y en el servicio
  insensible, un `CODE` distinto que se lea como ella.
- README, «Custom definitions»: cada unidad necesita un código propio; con uno repetido el resultado
  no está definido.
- Godoc de `ValidateInProperty` y de `canonicalFormsOfProperty` (hoy dice «never more than once»: dos
  primeras llamadas concurrentes pueden repetir el trabajo).

## 6. Fuera de alcance

Defectos anteriores, reproducidos en v4.6.3, que solo afectan a XML propios. Son candidatos a otro incremento:

- **El parser no toma el prefijo más largo ante un corchete:** con `[leaf]` = `m` y `a[leaf]` = `s`
  métricas, `da[leaf]` da 0.1 s; §4 ■4 pide deca-`[leaf]`, 10 m.
- **`IsComparable` y `Convert` comparan por texto:** en el servicio insensible, una arbitraria `Code="m2" CODE="PROBE"` resulta
  comparable con `M2`, y `Convert(1, "PROBE", "M2")` da 1. §24 ■3 lo prohíbe.
- **Las tangentes leen su unidad nativa `rad` por texto:** con un prefijo `r` y un átomo métrico `ad`,
  `Canonical(100, "%[slope]")` da segundos. `[pi]` se busca igual, pero ahí hace falta un prefijo
  con un corchete sin cerrar, que §5 ■1 no admite.

- **Dos filas con el mismo código:** la escala especial, la base sintética de una arbitraria y la suma
  de exponentes se buscan por código en todo el motor, así que dos arbitrarias `[qq]` (`XX` e `YY`)
  son convertibles entre sí y dos especiales comparten la última escala. El cambio lo mejora solo para
  unidades ordinarias. UCUM se define «free of all ambiguities» y «assigns to each defined unit a
  concise semantics»: un XML así contradice al estándar; lo que cabría es rechazarlo al cargar.

Tampoco entran rechazar o avisar al cargar un código tapado, ni qué fila gana al leer un código
repetido.

## 7. Criterio de salida

- Los tests nuevos de §4.1 fallan en v4.6.3 (salvo el control y los que fijan lo que no cambia) y
  pasan con el cambio.
- Ninguna salida cambia con el XML oficial.
- La primera llamada no asigna más que hoy (2 382; el prototipo, 2 307) y la repetida, a lo más 23 (hoy 21).
- Todas las mutaciones con el resultado esperado al cierre; `make check` y `make sweep` en verde.

## 8. Ronda adversarial del plan

**Ronda 1** (dos Codex independientes, 2026-12-29). Diseño revisado: buscaba la unidad con
`Lookup(code)` y comparaba las formas por texto.

| Hallazgo | Resolución |
|---|---|
| a (alta): falso positivo nuevo, `ms` al cuadrado contra la arbitraria `ms2` | **Aceptado**, §3.4. Reproducido; el prototipo corregido lo rechaza |
| a (alta): las tangentes releen `rad` | **Confirmado, fuera de alcance** (§6): anterior, y en otra ruta |
| a (media), b (alta): con códigos repetidos se pierde la fila que declara la propiedad | **Aceptado**, §3.1 y §3.2. Reproducido: `AAQ` pasaba y `1.AAQ` no |
| a (media): `da[leaf]` no toma el prefijo más largo | **Confirmado, fuera de alcance** (§6): es del parser |
| a, b (media): «su definición solo cuenta para la propiedad» es falso (`kdax`, `CODE` distinto) | **Aceptado**, §5 |
| b (alta): los tests del plan pasan si `N` vale 1 s, porque los dos lados comparten la expansión | **Aceptado**, §4.2 y §4.4 |
| a, b (media): faltan casos (no lineal, arbitraria con positivo, base, fila rota, código desnudo) | **Aceptado**, §4.1 |
| b (media): `m2` y una arbitraria `m2` se confunden | **Aceptado** en la propiedad (§3.4); en `IsComparable`, fuera de alcance (§6) |
| a (baja): la comparación dimensional no es normativa | **Aceptado**, §3 |
| b (baja): primera llamada con menos asignaciones, repetida igual | Registrado, §7; se mide de nuevo con el diseño final |

**Ronda 2** (otros dos Codex, 2026-12-29), sobre el diseño de §3. No cambió el diseño. Uno comparó
255 934 resultados oficiales de `ValidateInProperty` con v4.6.3, en los dos vocabularios: idénticos,
también los errores.

| Hallazgo | Resolución |
|---|---|
| a, b (alta): dos filas arbitrarias o especiales con el mismo código se confunden | **Anterior, fuera de alcance** (§6). Ejecutado sin colisión de prefijo: v4.6.3 y el prototipo dan lo mismo, también `Convert`. Identificar por fila toca handlers, bases, cotas y la suma de exponentes |
| b (media): cuatro mutaciones sobreviven (omitir `N` o `l`, ignorar el signo, invertir el orden) | **Aceptadas** las tres primeras (§4.2, §4.5). El orden, no: el resultado es un conjunto y no depende de él |
| a, b (media): Java da esperado para 262 de 312; 41 arbitrarias y 9 errores, no | **Aceptado**, §4.2 |
| a (media): sin quitar el exponente 0, una propiedad definida por `m0` no mide `1` | **Aceptado**, §3.4; el prototipo ya lo quitaba |
| a, b (media, baja): `kdax` solo se alcanza si `dax` es métrica | **Aceptado**, §5 |
| b (baja): el godoc promete «never more than once» | **Aceptado**, §5 |

No se abrió una tercera ronda: lo aceptado son tests, documentación y precisiones de lo que el
prototipo ya hacía.

## 9. Implementación (2026-12-29)

- Antes del cambio fallaban todos los casos de §4.1 salvo `control`, `bare code`, `exponent zero` y el
  de los signos de «force», que fijan lo que no cambia. Los de §4.2 y §4.4 usan nombres internos
  nuevos y no se pudieron correr antes.
- Asignaciones de `ValidateInProperty("1.m", "length")`: 2 382 → 2 309 la primera vez; 21 → 23 las siguientes.
- Mutaciones nuevas K428–K437, y K388 ajustada: todas detectadas, como K61.
- Diferencias con el plan: el caso de las dos dimensiones que se escriben igual usa la base `[x]` y la
  arbitraria `[x]2`; en el vocabulario sensible solo se comprueba el rechazo, porque ahí `[x]2` no se
  puede escribir. `m.B[W]`, fila propia de `unitsonly_test.go`, ya se expande como unidad; su error de
  escala no lineal se comprueba con el texto. El README añade que canonicalizar un código tapado no
  revisa su definición.

## 10. Code review

### Ronda 1 (2026-12-29, dos Codex)

Ningún resultado equivocado en producción. A comparó 193 537 llamadas por vocabulario con la v4.6.3 y
B, 126 048 en total: iguales, mensajes incluidos; `-race` con 48 primeras llamadas concurrentes, limpio.

| Hallazgo | Resolución |
|---|---|
| B (media): cuatro defectos inyectados que ningún test ve: exigir una sola forma, exponente en 8 bits, propiedad vacía, texto del error | **Confirmados** contra la suite completa. Tests nuevos y K438–K441 |
| B: `CODE` en el índice sensible; quitar la memoria de formas | **Rechazados**: la suite completa ya los detecta (`TestVocabulariesAreIncompatible`, `TestCacheKeysDoNotAliasInput`) |
| B: poner primero las unidades definidas | **Rechazado**: el orden de las filas no cambia ningún resultado |
| B (media): el texto `[wide]199` dejó de expandirse en `unitsonly_test.go` | **Aceptado**: vuelve, con su forma (`m1393`) |
| B (media): §4.4 y `unitsonly_test.go` usan la expansión propia como esperado | **Rechazado**: son regresión y así lo dicen; el oráculo independiente es §4.2 |
| A (media): `strconv.Quote` encarece un código base largo | **Rebajado a baja y sin cambio**: hace falta una base propia de 900 caracteres, y son 10 µs. Con códigos normales, 0.3 µs antes y después (medido) |
| A, B (baja): una unidad sin propiedad se juzga por dimensión; el consejo del prefijo no vale para átomo más exponente; citas (§44 ■4, §21 ■3, §24 ■3); «un metro» | **Aceptados**: README, godoc y comentarios |
| A, B (baja): comentarios internos en inglés | **Rechazado**: ya estaban en inglés y solo se actualizan |

### Ronda 2 (2026-12-29, los mismos dos Codex)

A: sin defectos medios ni altos; 252 096 resultados oficiales iguales a los de la v4.6.3 y las siete
respuestas que cambian con XML propios, explicadas. B: los cuatro defectos de la ronda 1 ya se
detectan; de siete nuevos, dos pasaban la suite completa. La implementación es correcta en ambos.

| Hallazgo | Resolución |
|---|---|
| B (media): una unidad propia sin propiedad, sola, no tenía test | **Confirmado**: `[anon]` contra «length» y «time»; K442 |
| B (media): qué fila gana con un `CODE` oficial repetido (`[IU]`) no tenía test; es anterior al 028 | **Confirmado**: test en `caseinsensitive_test.go`; K443 |

### Ronda 3 (2026-12-29, la última)

A: nada medio ni alto; 315 120 resultados oficiales iguales a los de la v4.6.3. B: K442 y K443 se
detectan, y quedan los hallazgos de la tabla. **No converge**: hay uno medio confirmado, así que se
consulta al usuario en vez de abrir una cuarta ronda.

| Hallazgo | Estado |
|---|---|
| B (media): empezar la expansión en la profundidad 1 no lo ve ningún test | **Confirmado**: hueco de test; la implementación es correcta. Test nuevo y K444 |
| B (media): dos especiales con el mismo código comparten la última escala | Fuera de alcance (§6), aprobado así; al encargo de B le faltó decirlo |
| B (baja): no escapar las comillas de un código base no lo ve ningún test | **Confirmado**: test nuevo y K445 |
| B (baja): llamar dos veces a `BuildIndexes` | **Rechazado**: es interna y solo se llama una vez, al cargar; la implementación reinicia la lista |

El usuario aprobó el 2026-12-29 agregar los dos tests y cerrar sin una cuarta ronda.

## 11. Cierre (2026-12-29)

- Mutaciones: las 481 con el resultado esperado (18 nuevas, K428–K445).
- `make check` y `make sweep` en verde.
- Asignaciones de `ValidateInProperty("1.m", "length")`: 2 308 la primera vez (límite 2 382) y 23 las siguientes (límite 23).
- Pendiente: los defectos anteriores de §6, para otro incremento.
