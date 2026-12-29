# 027 — Una definición que usa una escala especial se lee como un código

**Estado:** aprobado por el usuario (2026-12-28), implementado, revisado en tres rondas (§9) y cerrado (§10).

## 1. Problema

`expandDefinition` (`internal/engine/canonicalize.go`) expande toda definición con
`specialStandalone`, el contexto de un código que es solo una escala especial. Ahí el prefijo
queda para el handler, que lo aplica al convertir. Dentro de una definición no hay handler que
convierta, así que el prefijo se pierde, y tampoco corren las dos comprobaciones de
`specialAsDelta` (exponente y escala lineal).

Con unidades propias (`NewFromReader`), `Canonical(1)` en v4.6.2, y el mismo texto escrito como
código:

| Definición | Da | Como código, `V.(U)` |
|---|---|---|
| 3 `mCel` | **3 K** | 0.003 K |
| 3 `mCel/s` | **3 K/s** | 0.003 K/s |
| 1 `(mCel)` | **1 K** | 0.001 K |
| referencia de otra escala, `Cel(3 mCel)` | **822.45 K** | (no es un código) |
| 3 `dB` | **3** | error: no es lineal |
| 3 `m.B` | **3 m** | error: no es lineal |
| 1 `[pH]` | **6.02e26 m-3** | error: no es lineal |
| 1 `Cel2` | **1 K2** | error: exponente |
| 1 `Cel`, 1 `[degF]`, 1 `J/Cel` | 1 K, 5/9 K, 1000 g.m2/s2/K | lo mismo |

Todo sin error. El XML oficial no lo sufre: ninguna de sus 305 definiciones y referencias usa
una de sus 21 escalas especiales (comprobado con un script).

## 2. Revisión previa

**Estándar** (ucum.org/ucum, v2.2, leído el 2026-12-28):

- §29 ■2 y §30 ■2, sobre las tablas: «The definition is a valid case sensitive expression of
  The Unified Code for Units of Measure that defines the unit atom». **Una definición es un
  código**, y se lee con las reglas de un código.
- §22 ■1: «In theory, special units cannot take part in any algebraic operations, neither
  involving other units, nor themselves (exponentiation) nor involving scalars». ■3 permite
  escalarlas «trough a prefix or an arbitrary numeric factor».
- §22 ■4: el prefijo es el factor α de la escala. No se puede ignorar.
- §21 ■2 y §23 ■1: la referencia de una escala especial es una unidad propia, u ∈ U.

El texto no dice qué es una unidad común definida como `3 mCel`. En rigor, por §22 ■5, sería
otra escala especial (f, α = 0.003), pero una unidad común no declara función. La librería ya
eligió para `3.mCel` escrito como código: una diferencia (README, Known limitations). Este plan
no cambia esa elección; la aplica también en las definiciones.

**Librerías:**

| Librería | Qué hace | Cómo se comprobó |
|---|---|---|
| `@lhncbc/ucum-lhc` 8.0.1 (NLM) | Rechaza `m.B`, `B[V]/s`, `mCel/s`, `J/Cel`, `Cel2` y `Cel-1`. Acepta una sola (`mCel`, `dB`, `[pH]`), con el prefijo aparte (`cnvPfx_`), que el lector del XML no copia: también lo pierde | Ejecutado su analizador de definiciones, `parseString`; la pérdida en `ucumXmlDocument.js`, leída |
| Ucum-java 1.0.10 | `Cel` y `[degF]`: error. `dB` 0.3, `m.B` 3 m, `[pH]` 1 mol/l: trata toda escala como lineal, un defecto ya registrado (README) | Ejecutado con el mismo XML |
| `gofhir/server` | Usa esta librería | — |

Las dos rechazan o tratan mal estos casos; ninguna da un valor que contradiga al estándar y
que haya que imitar. Con `mCel/s` y `J/Cel`, `ucum-lhc` es más estricta: esta librería los
acepta como diferencia, en códigos y en definiciones, a propósito.

**Decisión:** mejorar. Aplicar el prefijo donde la diferencia tiene sentido y rechazar donde no.

## 3. Diseño

`expandDefinition` expande con `specialAsDelta`. Es un cambio de una palabra: aplica el prefijo
y activa las dos comprobaciones que ya tienen los códigos.

**Invariante:** una unidad común definida como V U vale V por lo que vale U como diferencia, y da
error donde U lo da. Si V es un entero, es lo mismo que `V.(U)` escrito como código en el
vocabulario sensible a mayúsculas, mientras los dos textos quepan en los límites (largo, anidado,
cota). Un V fraccionario o enorme y una U vacía (que vale 1) no se pueden escribir así.

`specialStandalone` queda solo para el código de quien llama (y el de `canonicalOfDefinition`)
que es una escala especial sola. El modo de lectura de toda definición sigue siendo uno solo,
así que la memoria por texto y modo sigue bien.

El mensaje «cannot appear in an algebraic expr.Term» nombra un tipo interno, por un reemplazo
viejo, y ahora saldrá en más casos: pasa a «algebraic term». También los comentarios vecinos.

Consecuencias, solo con XML propio:

- Alcanza a las definiciones que se expanden: no a la de una unidad arbitraria, que es su propia
  dimensión, ni a la referencia de una tangente, que da radianes y no la usa.
- Un valor con prefijo cambia: 3 `mCel` pasa de 3 K a 0.003 K.
- **Pasan a ser error** las definiciones con una escala no lineal (`dB`, `m.B`, `[pH]`,
  `%[slope]`) y las que elevan una escala especial, incluso a 0 (`Cel0`). Sale al usar la
  unidad, no al cargar el XML ni en `Validate`, como toda definición rota.
- `ValidateInProperty` no cuenta las unidades que no se expanden: una propiedad cuya única
  unidad es 3 `dB` deja de aceptar compuestos adimensionales, y la unidad misma da error.
- Pasa también por las referencias: `Cel(1 dB)` deja de dar un valor. Un prefijo propio de valor 0
  en un divisor (`1/OCel`) pasa a división por cero, como en un código.
- Un `[pi]` propio definido con una escala no lineal (3 `B`) pasa a ser un `[pi]` que no se
  expande, y con eso se apaga el control de dominio de las tangentes: `Convert(2, "rad",
  "%[slope]")` da −218.5 en vez de error. Es la política que ya existe para todo `[pi]` mal
  definido (`halfPiOfPi`; en v4.6.2 pasa igual con `[pi]` en `m` o en una unidad desconocida), y
  este plan no la cambia.

Quien quiera una escala logarítmica propia la declara especial y métrica, con su `<function>`
(§23), y usa el prefijo al escribir el código. Un alias con α fijo (que `[x]` sea `3 dB` como
escala) no se puede declarar: `lg(0.3 1)` cambia u, no α.

## 4. Fuera de alcance

- Leer `3.Cel` como una escala con α = 3 (§22 ■3 y ■5), en códigos o en definiciones: límite
  documentado; sería una función nueva, y ninguna de las dos librerías la tiene.
- La política del `[pi]` mal definido (§3).
- Detectar definiciones rotas al cargar el XML (2026-11-05, decidido).
- El entero 0 como unidad (decisión pendiente del usuario).

`fix:`, 4.6.3. Sin API nueva ni dependencias.

## 5. Criterio de salida

1. La tabla de §1: cada definición da lo de la tercera columna, y `Cel(3 mCel)` 0.82245 K, por
   la API de float64 y por la exacta.
2. Con el XML oficial nada cambia, salvo el texto «algebraic term»: `make sweep` sin regenerar
   ningún valor.
3. `make check` y las mutaciones, verdes.

## 6. Tests

- **A mano:** la tabla de §1. `Cel(3 mCel)`: (1 + 273.15) × 0.003 K = 0.82245 K (§21 ■3); con
  prefijo, `m[a]`: (0.001 + 273.15) × 0.003 K = 0.819453 K (§22 ■4). Una cadena de dos
  definiciones (2 `[g]`, con `[g]` = 3 `mCel`: 0.006 K) y el prefijo de la unidad propia
  (`k[g]` = 3 K), en los dos sentidos.
- **Tabla por escala:** para cada una de las 21, lo que da 1 U como definición, escrito a mano desde
  las tablas de la especificación: la dimensión y el factor exacto (`Cel` 1 K, `[degF]` 5/9 K,
  `[degRe]` 5/4 K) o el error de escala no lineal en las demás. Con los exponentes 0, −1 y 2, el
  error de exponente. Hace falta porque el test siguiente compara dos caminos que terminan en la
  misma función, y un defecto común no se vería.
- V fraccionario: 1.5 `mCel` = 0.0015 K.
- **Metamórfico, el invariante de §3 con V entero:** para cada una de las 21 escalas, sola y con prefijo
  (`m`, `d`, `k`) si es métrica, en las formas `U`, `(U)`, `U/s`, `J/U`, `m.U`, `U2`, `U-1` y
  `U0`: la definición y el código dan el mismo valor exacto o el mismo error de fondo. El
  código se escribe en el vocabulario sensible; la unidad propia se lee en los dos.
- **Propiedades:** un compuesto adimensional contra una propiedad cuya única unidad es 3 `dB`; una
  propiedad con `mCel`.
- **Memoria y orden:** en un servicio, `B` sola en modo solo unidades y después una definición
  `3 B`; al revés, y otra vez la definición. `B` siempre da un valor y la definición siempre
  da el error.
- El XML oficial no usa escalas especiales en sus definiciones: el script de la evidencia pasa a
  test. El mensaje nuevo, sobre `B/s`.
- **Controles** que ya pasan: `Cel`, `[degF]`, `J/Cel`, ciclos, tangentes como escala.

A actualizar, porque fijan lo viejo:

- `[context]` en `TestUnitsOnlyExpansionMatchesFull` pasa a los que fallan. Lo que protegía (K381)
  queda en el test de memoria y orden.
- Los dos de `native_coefficient_test.go` (plan 025), que definen una unidad como `%[slope]`: piden
  el error de escala no lineal en `[angle]100`, y no el de la cota, que saldría si el coeficiente
  contara. Así siguen detectando K392/public, K395 y K400. El valor de la tangente se comprueba
  con la escala sola: 100 da π/4 rad.

**Mutaciones nuevas**, cada una con su test: la definición se lee como `specialStandalone`
(3 `mCel`); solo en el modo completo (propiedades); el prefijo se pierde como diferencia
(3 `mCel`); no se comprueba el exponente (tabla, 0, −1 y 2); no se comprueba la linealidad (tabla).

**Documentación:** README (diferencias en definiciones, error al usar la unidad, propiedades), el
godoc de `NewFromReader` y `ValidateInProperty` si queda incompleto, y los comentarios de
`expandDefinition` («always specialStandalone») y de `specialContext`.

## 7. Prototipo

En una copia, el cambio de una palabra: §1 sale como se pide, y en toda la suite fallan solo los
tres tests de §6. Sondas en la [evidencia](evidence/027-2026-12-28-probe.txt).

## 8. Ronda adversarial del plan

### Ronda 1 (2026-12-28)

Dos Codex sobre copias con el prototipo: (a) semántica y compatibilidad, (b) tests y alcance.
Confirmaron a mano y por ejecución los valores de §1 y §6, las citas, y que el XML oficial no
cambia (312 átomos idénticos; el barrido y la huella de v4.6.0, sin cambios con el mensaje nuevo).
La corrección no cambió.

| Hallazgo | Resolución |
|---|---|
| a, b: `[pi]` definido como 3 `B` apaga el control de dominio de las tangentes (alta para a, media para b) | **Registrado, sin corregir aquí.** Ejecutado: v4.6.2 ya hace lo mismo con `[pi]` en `m` o en una unidad desconocida; es la política escrita en `halfPiOfPi`. Se dice en §3 |
| b (alta): el test metamórfico no ve un defecto común a los dos caminos | Aceptado: tabla por escala con valores a mano |
| b (alta): mover `[context]` deja viva K381 | Aceptado: test de memoria y orden |
| a, b (media): el invariante falla con V fraccionario, U vacía, los límites y las colisiones de `CODE` | Aceptado: §3 lo acota, y §6 prueba las fracciones aparte |
| b (media): los tests de tangentes solo se conservan a medias | Aceptado: se quedan, y piden el error de linealidad |
| a (media): una referencia transitiva y un prefijo 0 cambian | Aceptado: §3 |
| a (media): «declararla especial» no sirve para un alias de 3 `dB`; propone hacer los alias con α | Aceptado el texto. **Rechazados los alias:** son una función nueva, no este defecto (§4) |
| b (media): asignar cada mutación a su test | Aceptado: §6 |
| b (baja): documentación | Aceptado: §6 |

## 9. Code review

### Ronda 1 (2026-12-28)

Dos Codex: (a) comportamiento y documentación, (b) tests y mutaciones. Ningún error en la
corrección. (a) comparó 42 432 resultados de los 312 átomos oficiales con v4.6.2: iguales, salvo el
texto del mensaje. (b) recalculó aparte los 408 casos del test metamórfico.

| Hallazgo | Resolución |
|---|---|
| a (media): con `[leaf]` = 3 `dB` y otra unidad cuyo código es `m[leaf]`, la propiedad de la segunda deja de aceptar compuestos | **Anterior; se registra aparte.** `canonicalFormsOfProperty` busca las unidades por su texto y `m[leaf]` se lee como mili-`[leaf]`. Ejecutado: v4.6.2 falla igual con `[leaf]` en `m` o en una unidad desconocida; con `dB` acertaba por casualidad |
| b (alta y cuatro medias): cinco defectos inyectados que ningún test detecta (el prefijo en la cota dentro de una definición; el prefijo de una referencia en un servicio nuevo; el código suelto que lee la memoria de una definición; el exponente en solo unidades; el prefijo 0) | Aceptado: cinco casos y mutaciones K417 en adelante |
| a (baja): el README y el godoc no dicen «un exponente distinto de 1», que las tangentes no usan su referencia, ni que la escala propia tiene que ser métrica | Aceptado |
| a (baja): «expanded once per service» no es exacto | Aceptado |
| a (baja): godoc nuevo en inglés | Rechazado: el godoc exportado va en inglés |
| b (baja): `[degF]` y `[degRe]` están en §43, no en §30 | Aceptado, comprobado en el texto |

### Ronda 2 (2026-12-28)

La corrección no cambió desde la ronda 1. (a) no dejó hallazgos medios ni altos; (b) confirmó los
cinco tests y K417 a K421, y encontró tres defectos inyectados más que ningún test detecta.

| Hallazgo | Resolución |
|---|---|
| b (alta): una definición anidada que es una escala sola, leída como escala: 2 `[g]` da 6 K, y la suite no lo ve | Aceptado. La causa es la misma que en la ronda 1: los casos comparten un servicio y la memoria de uno tapa el error de otro. Cada caso pasa a tener el suyo |
| b (alta): lo mismo en la referencia de una escala no lineal, `lg(3 mCel)` | Aceptado: caso nuevo, 0 vale 0.003 K |
| b (media): el prefijo 0 en el modo de solo unidades | Aceptado: caso nuevo por `ValidateInProperty` |
| b (baja): K418 falla con un pánico si el prefijo es 0 | Aceptado: se reescribe |
| a (baja): una unidad arbitraria no se expande, así que su definición no da error | Aceptado: README y godoc |
| a (baja): `ValidateInProperty` acepta de más con la colisión de `m[leaf]` | Es el defecto anterior de la ronda 1, por el otro lado; se registra con él, no se documenta como comportamiento |

### Ronda 3 (2026-12-28), la última

(a) sin hallazgos medios ni altos. (b) confirmó que los huecos de la ronda 2 están cerrados y dejó
dos medios, los dos de tests y con un prefijo propio que no existe en UCUM (0 o negativo). **No
converge**. El usuario decidió corregir todo y cerrar sin una cuarta ronda (2026-12-28). En tres rondas, ningún hallazgo contra el
código de producción.

| Hallazgo | Propuesta |
|---|---|
| b (media): con `O` = 0, un defecto que devuelva 0 sin unidad para 3 `OCel`, o que no rechace 3 `OB`, no se detecta | Dos casos: 0 K y el error de escala no lineal |
| b (media): con `O` = −2, un defecto que tome el valor absoluto del prefijo da +6 K para 3 `OCel` | Un caso: −6 K |
| b (baja): el error podría nombrar `[PH]` y no `[pH]` | Un caso sobre el mensaje |
| a (baja): «su definición no se lee», de una unidad arbitraria: al cargar se valida su número | README y godoc: no se expande |
| a (baja): §3 no exceptúa las arbitrarias ni las tangentes | Precisar §3 |
| a (baja): una unidad especial y arbitraria a la vez se lee como arbitraria con exponente; v4.6.2 igual | Solo registrado: el XML se contradice |

Todo lo propuesto se hizo: `TestSpecialZeroPrefixKeepsTheDimension`,
`TestSpecialNegativePrefixInDefinition` y `TestSpecialInDefinitionErrorNamesTheCode`, con K425 a K427.

## 10. Cierre (2026-12-28)

- **Mutaciones:** 463 de 463 como se espera (`scripts/mutations.py`), 16 de este plan (K412 a K427).
- **`make check` y `make sweep`:** salida 0, sin regenerar ningún archivo de referencia.
- **Criterio de salida (§5):** cumplido. La tabla de §1 está en `special_in_definition_test.go`.
- **Queda registrado, sin corregir:** `canonicalFormsOfProperty` busca las unidades de una propiedad
  por su texto, y un código propio como `m[leaf]` se lee como prefijo más `[leaf]` (§9, ronda 1);
  un `[pi]` propio mal definido apaga el control de dominio de las tangentes (§3).
