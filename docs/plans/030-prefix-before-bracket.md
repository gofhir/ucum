# 030 — El prefijo más largo ante un corchete

**Estado:** plan revisado en dos rondas (§8) y aprobado por el usuario el 2026-12-30. Cerrado el 2026-12-30 (§11).

## 1. Problema

En el vocabulario sin distinción de mayúsculas, `MA[IU]` (mega-unidades internacionales) se rechaza, y
`K[IU]` se acepta. `MA` es mega, pero ante un corchete el parser prueba antes `M` + `A` (miliampere) y se queda con
esa lectura. Con un XML propio que defina `[leaf]` y `a[leaf]`, `da[leaf]` da `d` + `a[leaf]`: un resultado
equivocado, sin error.

## 2. Revisión previa

**UCUM v2.2, leído en su texto:**

- §4 ■4: «The prefix is the longest leading substring that matches a valid prefix where the remainder is a valid
  metric unit atom. If no such prefix can be matched, the unit atom is without prefix».
- §5 ■1: «Square brackets are lexical elements and not separate syntactical tokens.»
- §5 ■3: «Square brackets do not determine the boundary between prefix and unit atom, but they never span the
  boundary of unit atoms.»
- §5, ejemplo: «In “ab[c+ef]” either “a” or “ab” could be defined as a prefix, but not “ab[c”.»
- Tabla 1: en c/i, mega es `MA`, deca `DA` y peta `PT`.

**Alcance medido** ([evidencia](evidence/030-2026-12-30-probe.txt)): comparados todos los átomos oficiales, solos,
con un prefijo y con dos, contra la regla calculada aparte. En c/s, 187 097 cadenas y ninguna diferencia. En c/i,
185 654 y 42 diferencias: `MA`, `DA` y `PT` con las 14 unidades métricas que empiezan por corchete. Todas se
rechazan; ninguna da un valor equivocado. Ninguna cadena oficial tiene dos lecturas.

**Librerías** (ejecutadas): Ucum-java, con el mismo XML propio, da `da[leaf]` = 10 m, como pide la regla. Ninguna de
las probadas tiene el vocabulario c/i.

**Uso real:** FHIR usa c/s, donde nada cambia. No hay datos oficiales en c/i donde buscar.

**`gofhir/server`:** no aplica; el defecto es interno de esta librería.

## 3. Cambio

En `internal/expr/parser.go`. El lexer separa `cm[H2O]` en `cm` y `[H2O]`, y hoy tres funciones prueban las
combinaciones por turno: la primera acepta un prefijo corto antes de que la segunda pruebe el largo.

1. `parseSymbol` une el símbolo y el corchete que le sigue en un solo código.
2. Una función nueva, `resolveSymbol`, aplica §4 ■4 a ese código: el prefijo más largo cuyo resto es métrico y, si no
   hay, el código entero como átomo.
3. Se eliminan `resolveWithPrefix`, `resolveExactPrefixBracket`, `resolveFullWithBracket` e `isPrefixCode`.

Una lectura que deja el corchete afuera nunca es válida (tras un símbolo no puede venir otro), así que unirlos no
descarta ningún código que hoy se acepte.

**Qué cambia para quien la usa:**

- En c/i se aceptan los 42 códigos, y sus combinaciones (`MA[IU]/L`).
- Con un XML propio, `da[leaf]` pasa de 0.1 s a 10 m. El cambio llega a todo lo que lo usa: las unidades definidas
  con ese código, sus propiedades y los códigos guardados que compuso una versión anterior (`da[leaf].g`). Si la que
  lo usa es `[pi]`, que se expande al cargar, puede cambiar también el resultado de `NewFromReader`.
- Con un XML propio se acepta una unidad no métrica que empiece como prefijo + unidad métrica: `dm[tag]` se
  rechazaba, porque se leía `d` + `m`.
- `Multiply` y `Divide` no escriben un código que se leería de otra forma: en c/i, si `a[leaf]` se escribe `[ALT]`,
  `D[ALT]` por `G` daba `1 da[leaf].g` y pasa a dar `0.1 g.s`, que vale lo mismo.
- El error de un símbolo desconocido con corchete: `m[foo]` pasa de `unexpected token "[foo]" at end of expression`,
  posición 1, a `unknown unit "m[foo]"`, posición 0; `da[foo]` nombra `da[foo]` y no `da`. Es lo que pide §5 ■1, y
  coincide con el error de cualquier otra unidad desconocida. Si después hay un error léxico (`m[foo]{`), gana ese,
  como ya pasa con `nope{`. Entre paréntesis, `(m[foo])` pasa de `expected ')' but got symbol` a la unidad desconocida.
- En c/i, `MA[IU]1001` da `ErrExponentTooLarge`, en la posición del exponente.

Sin API nueva ni dependencias.

## 4. Tests

1. Exhaustivo, en `internal/expr`, en los dos vocabularios: cada átomo oficial, solo, con un prefijo y con dos (`KMA[IU]` se
   rechaza; `MPa` vale, como mega + pascal), contra la regla calculada en el test desde el XML por otro camino: todas las
   particiones de la cadena, y la de prefijo más largo. Compara prefijo, unidad y exponente. Exige el número de átomos,
   prefijos y cadenas, para no pasar vacío. Tarda medio segundo y usa 31 MB (medido en la ronda 2).
2. Público, c/i: `MA[IU]`, `DA[IU]`, `PT[IU]`, `ma[iu]`, `mA[iU]`, `MA[IU]/L`, `MA[IU]-1`, `MA[G]2`, con su valor y su
   código; y los que ya valían (`K[IU]`, `MAM[H2O]`, `DAM[HG]`).
3. Público, XML propio, con el orden de los prefijos cambiado (`d` antes que `da`; mili `m/M` antes que mega `M/MA`):
   - `[leaf]` y `a[leaf]`: `da[leaf]` = 10 m, `da[leaf]2`, `d[leaf]`, `a[leaf]`, `daa[leaf]`; en c/i, `MA[LEAF]` = 1e6 m;
   - una unidad definida como `da[leaf]`, y su propiedad;
   - una no métrica con corchete, en la que el prefijo largo no sirve y vale el corto;
   - el ejemplo de §5: `ab[c+ef]` con `a` y `ab` como prefijos, con uno solo y sin ninguno;
   - `[leaf]x`, con texto después del corchete: `da[leaf]x`;
   - la no métrica `dm[tag]`; y un producto en c/i cuyo código cambiaría de lectura (`D[ALT]` por `G`, y su división);
   - deca escrito `Da` en c/i: `DA[LEAF]` = 10 m.
4. Errores, con código, posición y mensaje: `m[foo]`, `da[foo]`, `cm[foo]3`, `s/m[foo]`, `(m[foo])`, `m[H2O][foo]`,
   `m[foo]{`, `m[foo]3{`, `k[ft_i]` (no métrica); y `MA[IU]1001` con `ErrExponentTooLarge`. En c/i,
   `mA[fOo]` se nombra como se escribió.
5. Mutaciones: prefijo corto primero, orden del XML, largo de c/s usado en c/i, sin exigir que el resto sea métrico, el
   átomo antes que el prefijo, dos prefijos, no unir el corchete, error léxico perdido al unirlo, exponente perdido,
   mayúsculas exactas en c/i, mayúsculas solo en la entrada, reconocer el corchete por su final, y la posición del error.

## 5. Criterio de salida

- El test exhaustivo da 0 diferencias en los dos vocabularios.
- Con las definiciones oficiales en c/s, ningún código cambia de resultado; solo cambian los errores de §3.
- `make check`, `make sweep`, `make check-packages` y todas las mutaciones, como se espera.

## 6. Fuera de alcance

- `2[tag]` y `a2[tag]`: un símbolo propio con dígitos antes del corchete (029 §6). Es del lexer.
- Un prefijo propio con un corchete (`ab[c`): §5 lo prohíbe de forma expresa. Hoy el XML se carga igual.
- Dos corchetes en un símbolo (`a[b][c]`): ninguna unidad oficial los usa.

## 7. Entrega

`fix:`, versión de parche: acepta códigos oficiales que se rechazaban. El mensaje del commit y el README dicen que
una definición propia ambigua puede cambiar de lectura.

## 8. Revisión del plan

### Ronda 1 (2026-12-30, dos Codex)

El diseño no cambió. B reprodujo las cifras de §2 con su propio cálculo y verificó a mano los valores esperados.

| Hallazgo | Resolución |
|---|---|
| A (alta): con un XML propio el cambio llega a las definiciones que usan el código, a las propiedades, a los códigos guardados y, por `[pi]`, a la carga | **Aceptado**: §3 y §4.3. Es la consecuencia de leer bien la definición |
| A (media): con un prefijo propio `ab[c`, el código `ab[c+ef]` cambia de lectura | **Rechazado**: §5 dice «but not “ab[c”»; la definición es inválida. §6, y el ejemplo pasa a ser un test |
| A (media): también cambian `(m[foo])` y `MA[IU]1001` | **Aceptado**: §3 y §4.4 |
| B (media, cinco): sobreviven el orden del XML, el largo de c/s en c/i, dos prefijos, mayúsculas mezcladas y el signo del exponente | **Aceptados**: casos en §4.1 a §4.3 |

### Ronda 2 (2026-12-30, los mismos dos Codex)

El diseño no cambió. A confirmó §3 ejecutándolo y el rechazo de `ab[c`; B, los valores y las posiciones de §4.

| Hallazgo | Resolución |
|---|---|
| A (media): se acepta una no métrica propia como `dm[tag]` | **Aceptado**: §3 y §4.3. Hoy es otro caso del mismo defecto |
| A (media): `Multiply` y `Divide` pueden escribir otro código | **Aceptado**: §3 y §4.3. El valor es el mismo |
| B (media): el plan rechazaba todo código con dos prefijos, y `MPa` es válido | **Aceptado**: §4.1 |
| B (media): sobreviven dos defectos, `[leaf]x` y `CODE="Da"` | **Aceptados**: §4.3 |
| B (baja): el error debe nombrar el código como se escribió | **Aceptado**: §4.4 |

No se abrió una tercera ronda: lo aceptado son tests y texto.

Incidente: en la ronda 2, un revisor escribió su prototipo y sus tests en el repo además de en su copia. Se apartó
todo y `parser.go` se restauró; el código quedó idéntico a `HEAD`. Las copias del code review van fuera del repo.

## 9. Implementación (2026-12-30)

- Antes del cambio fallaban el test exhaustivo (42 diferencias en c/i, 0 en c/s) y los casos nuevos de §4.2 a §4.4;
  los controles pasaban.
- Mutaciones nuevas K462–K475, todas detectadas. K464 (largo de c/s usado en c/i) sobrevivía a `MA[LEAF]` por un empate
  de largos; se agregó `PT[LEAF]`.
- `m[foo]3{` da la unidad desconocida, como `nope3{`: el exponente está en medio.

## 10. Code review

### Ronda 1 (2026-12-30, dos Codex, copias fuera del repo)

A comparó 77 735 códigos en toda la API: solo se aceptan de más los 42 y sus combinaciones. B verificó a mano los
valores esperados y la independencia del oráculo; siete de sus diez defectos fallaron en los tests nuevos y uno en la suite.

| Hallazgo | Resolución |
|---|---|
| B (media): ordenar los prefijos por su largo de c/i también en c/s | **Confirmado**: caso `Mu[leaf]` y K476 |
| B (baja): el error léxico tras el corchete con la posición equivocada | **Confirmado**: caso `m[foo]{a b}` y K477 |
| A (baja): unir los símbolos copia la cadena | **Aceptado**: se toma del texto original |
| A (baja): el godoc de `Multiply` no dice que vuelve a unidades canónicas si el código se leería con otra dimensión | **Aceptado**: `ucum.go` |
| A (baja, dos): comentarios inexactos en los tests | **Aceptados** |

### Ronda 2 (2026-12-30, los mismos dos Codex): converge

A: 372 751 combinaciones y 1 296 posiciones sin diferencias entre tomar el símbolo del texto y unirlo; las reservas de
memoria vuelven a las de antes, o menos. B: los huecos de la ronda 1, cerrados; doce defectos más, todos detectados.

| Hallazgo | Resolución |
|---|---|
| B (baja): dos defectos en los límites del símbolo solo los ve la suite completa | **Aceptado**: caso `MA[IU].MA[IU]` |
| A (baja): `mutations.py` cita un plan que no está | **Rechazado**: falta solo en su copia, que excluye los planes |

## 11. Cierre (2026-12-30)

- Las 513 mutaciones dan lo esperado, con K462–K477 nuevas.
- `make check`, `make sweep` y `make check-packages`, en verde.
