# 032 — Componer la unidad de un producto o un cociente

**Estado:** tres rondas adversariales sin converger (§8 a §10), todas resueltas; aprobado por el usuario el 2027-01-01 con D1 a D3, sin cuarta ronda. Issue #136.

## 1. Problema

`Multiply` y `Divide` dan la unidad en los átomos de los operandos, pero:

| Operación | v4.6.6 | Por la regla de FHIRPath |
|---|---|---|
| `m` entre `s` | `m.s-1` | `m/s` |
| `km/g` por `km/g` | `km2.g-2` | `km2/g2` |
| `mg/mL` por `L` | `1000 mg` | `1 mg.L/mL` |
| `mg/g` por `mg/g` | `1e-06 1` | `1 mg2/g2` |
| `[IU]` entre `mL` | `1e+06 [IU].m-3` | `1 [IU]/mL` |
| `[iU]/kg/h` por `kg` | `0.000277… [iU].s-1` | `1 [iU]/h` |

Valen lo mismo y están documentadas: no es un defecto. Pero quien sigue la regla necesita el código, y no puede armarlo desde afuera sin otro parser de UCUM. En `gofhir/cql`, `1000 '[IU]' / 10 'mL'` pasaría de `100 '[IU]/mL'` a `100000000 '[IU].m-3'`.

## 2. Revisión previa

**Texto.** HL7/FHIRPath#32 (FHIR-58137, integrado el 2026-11-20, sin publicar en una versión):

- «Compose the units by adding the exponents of matching unit atoms for multiplication, or subtracting the denominator's exponents from the numerator's exponents for division. Remove atoms whose resulting exponent is zero. If no atoms remain, use the UCUM default unit `'1'`.»
- «Preserve the operand units, after any required conversion, when composing the result unit; do not replace them with UCUM base units merely to canonicalize the result.»
- Ejemplos: `'m/s'`, `'/s'`, `'mg/d'`, `'/m2'`, `'km2/g2'`. Ninguno tiene dos átomos en el denominador ni una anotación.

FHIRPath 3.0.0, ya publicada, escribe `120 'm' / 60 's' // 2 'm/s'` y `60 / 1 's' // 60 '/s'`.

**Referencias, ejecutadas el 2027-01-01** (motor CQL de Java 5.10.0 y cql-execution 3.3.3):

| Operación | Java | cql-execution |
|---|---|---|
| `mg/kg` entre `d` | `mg/(kg.d)` | `mg/kg/d` |
| `/(h.kg)` entre `L` | `/(h.kg.L)` | `/(h.kg)/L` |
| `mL/min/(173.10*-2.m2)` por `h` | `mL.10*2.h/(min.173.m2)` | sin simplificar |
| `m.s-1` entre `kg` | `m/(s.kg)` | `m/(s.kg)` |
| `10*3` entre `10*6` | `/10*3` | `/10*3` |
| `[IU]/kg` entre `h` | `[IU]/(kg.h)` | `[IU]/kg/h` |
| `mL{total}` entre `h` | `mL{total}/h` | `mL{total}/h` |
| `L` entre `l` | `1` | `1` |

**Códigos oficiales** (`fhir/ucum-common.tsv`, 848): 96 con paréntesis en el denominador y 63 con dos barras y sin paréntesis. Solo 4 tienen un exponente negativo, y siempre en `10*`: `10*-3`, `10*-6` y dos con `173.10*-2.m2`.

**`gofhir/server`:** no aplica.

## 3. Cambio

Una interfaz opcional, como `PropertyLister` e `Identified`, que cumplen los servicios de todos los constructores:

```go
// UnitComposer is implemented by a service that can write the unit of a product
// or a quotient in the operands' own atoms.
type UnitComposer interface {
	ComposeProduct(left, right string) (string, error)
	ComposeQuotient(left, right string) (string, error)
}
```

Agregar los métodos a `Service` rompería a quien la implementa. `Multiply` y `Divide` no cambian.

1. Se leen los dos códigos y se aplanan en átomos con signo, como hace `productUnit`. Un átomo es su unidad **con su prefijo**, los dos del modelo y no su grafía (dos unidades de un XML propio pueden escribirse igual): `mL` y `L` no se juntan, ni `L` y `l`, ni `[IU]` y `[iU]` (sin distinción de mayúsculas, estos dos son el mismo átomo). `10*` es un átomo; `10`, `100` o `173` son números. Una anotación se lee como el número 1.
2. Una unidad especial en cualquiera de los dos lados, en cualquier lugar del código y con cualquier exponente (`Cel`, `Cel/min`, `Cel0`), no se compone (ver 6). No es `ErrNotLinear`: `Cel/min` sí tiene factor. Se mira antes de cancelar: `Cel/min` por `min` no puede dar `Cel`, que se lee con desplazamiento.
3. Los exponentes de cada átomo se suman o se restan; los que dan cero se quitan.
4. Los números se juntan en una fracción reducida, que se conserva: `2.m` entre `m` es `2`. El texto de HL7 solo habla de átomos («If no atoms remain, use… `'1'`»), y dar `1` perdería el valor; Java los conserva también.
5. Se escribe el numerador, con su número primero si no es 1, unido con `.`; después el denominador, igual: uno solo, `/x`; varios, `/(x.y)`. En cada parte los átomos van en el orden en que aparecieron por primera vez, aunque entre medio se cancelen. Los exponentes son siempre positivos. Sin nada, `1`. Con solo números, el número: `173/100`.
6. El código compuesto se vuelve a leer y tiene que dar los mismos átomos (la misma unidad y el mismo prefijo del modelo, no solo la grafía), exponentes y números, sin importar el orden. Si no, es un error.

   Los errores se distinguen así: uno de un operando (sintaxis, unidad desconocida, límites) es el `ValidationError` de los demás métodos, que nombra el operando. Uno de la composición (una unidad especial, o un resultado que no se puede escribir) lleva un centinela nuevo, `ErrNotComposable`, y además la causa cuando la hay (`ErrExponentTooLarge`, `ErrCodeTooLong`). No es un `ValidationError`, porque los dos operandos son válidos. Así, `m1001` por `1` es lo primero y `m1000` por `m` lo segundo. No hay unidad canónica de reserva.
7. Componer no calcula valores ni expande definiciones. De ahí tres límites que se documentan:
   - Si los dos operandos valen algo y el divisor no es cero, el código vale exactamente lo que el producto o el cociente. Una unidad que vale cero o con una definición rota, posible solo con un XML propio, no se detecta: `[zero]` entre `[zero]` da `1`, aunque `Divide` es un error.
   - Un código por encima de `MaxValueBits` se compone, y el que resulta puede pasar esa cota. Lo rechaza quien lo expanda, como con `Validate`.
   - El servicio sin distinción de mayúsculas lee en su vocabulario y escribe en el que las distingue, como `Multiply` hoy. El resultado no se vuelve a leer con ese servicio, sino con uno que distinga mayúsculas y tenga las mismas definiciones: `GS` (gauss) se escribe `G`, que allí es gramo.

El costo es leer tres códigos y escribir uno. El largo se mira antes de agregar cada átomo: en un XML propio, una grafía corta sin distinción de mayúsculas puede escribirse con una muy larga.

**Fuera de alcance:** convertir el operando a la unidad más fina (lo hace quien llama, con `ConversionFactor`), cambiar `Multiply` y `Divide`, y exponer los átomos (#53).

## 4. Decisiones para el usuario

- **D1. Varios denominadores: `mg/(kg.d)`.** Recomendado: es lo que escribe Java y lo más usado en los códigos oficiales (96 contra 63). La alternativa es `mg/kg/d`, como cql-execution. Valen lo mismo.
- **D2. Anotaciones: se pierden, como hoy.** `{score}` entre `h` da `/h`, y las dos referencias dan `{score}/h`. UCUM §6 dice que no significan nada, y el parser no las guarda. Conservarlas obliga a decidir si `{a}` y `{b}` se cancelan, donde las referencias difieren (Java da `{a}/{b}`, cql-execution `1`). Recomendado: dejarlo fuera y anotarlo al backlog.
- **D3. Nombre y forma de la API.** Dos métodos en una interfaz opcional (`UnitComposer`) y un centinela (`ErrNotComposable`). Queda en la versión 4 y no se puede retirar sin una versión mayor.

## 5. Tests

1. Tabla a mano con los ejemplos del texto de HL7 y las filas de Java que siguen la regla, cada una con su fuente.
2. Propiedad sobre los 848 códigos oficiales: el valor canónico exacto y la unidad canónica del código compuesto son los del producto o el cociente de los operandos, calculados con `CanonicalRat`. Cada rechazo se compara con la lista de códigos especiales, calculada aparte desde el XML. Se prueba que el test falla si `s` cambia por `m` en el resultado.
3. Esa propiedad no ve si se conservan las unidades (`L` entre `l` daría `1` y pasaría). Lo cubren literales escritos a mano: `L/l`, `[IU]/[iU]`, `mg.L/mL`, anotaciones, `173/100`, `100` por `10*-2`, `m/(s/(kg.h))`, `m0.s.m`, y átomos que se cancelan y vuelven a aparecer. Y una propiedad: los átomos del resultado son los de los operandos, contados por otro camino sobre el texto de los códigos sin paréntesis.
4. Forma: ningún exponente negativo, `a` entre `a` es `1`, `a·b` y `b·a` tienen los mismos átomos, y componer el resultado con `1`, en un servicio que distingue mayúsculas, da el mismo texto.
5. Errores: especial en cada lado, dentro de un paréntesis, a la cero y a punto de cancelarse; código inválido (nombra el operando); exponente 1000 por otro; exponentes que se cancelan después de pasar la cota; código demasiado largo; número que no cabe; XML propio con dos unidades de igual grafía (`QA` entre `QB` no es `1`; `QA` por `1` es `ErrNotComposable` y `QB` por `1` no; lo mismo con los prefijos `QAM` y `QBM`), y con una unidad que vale cero. `errors.Is` y `errors.As` en los dos tipos: `m1001` por `1` es un `ValidationError` con ese código y sin `ErrNotComposable`; `m1000` por `m`, `ErrNotComposable` y `ErrExponentTooLarge`, sin `ValidationError`.
6. `MaxValueBits`: `'1000/'1000.'1000` entre `'1000` da `1`, aunque el operando pasa la cota; y, con una unidad propia `[scale]` definida como `m1000/m1000`, `[scale]500` por sí misma da `[scale]1000`, que `Canonical` rechaza con `ErrValueTooLarge`.
7. Sin distinción de mayúsculas; concurrencia con `-race`; el vocabulario en que escribe; la interfaz desde los cinco constructores.
8. Mutaciones: signo del segundo operando, signo dentro de un paréntesis, juntar por unidad sin prefijo, no quitar el exponente cero, olvidar los paréntesis, número en el lado equivocado, sin releer el código, aceptar una especial, mirarla después de cancelar, y comparar la relectura por grafía.
9. Que `Multiply` y `Divide` no cambian: la suite actual, sin tocarla.

## 6. Criterio de salida

Las filas de §1 dan la columna de la regla, la propiedad pasa en los 848 códigos, `make check` en verde, y el README describe la interfaz.

## 7. Prototipo

Con la regla de §3 sobre uno de cada siete pares de los 848 códigos, en las dos operaciones: 198 266 códigos compuestos, ninguno con otro valor u otra unidad canónica; 7 194 rechazados por ser especiales; el más largo, 32 bytes; 1,5 s en total.

Casos sueltos del mismo prototipo: `m.s-1` por `kg` y `m/s` por `kg` dan `m.kg/s`; `m/(s/(kg.h))` da `m.kg.h/s`; `2.m` entre `4.s`, `m/(2.s)`; `100` por `10*-2`, `100/10*2`. No se vuelven a leer `m1001`, `'2000` ni `1000000000000000000000000000`: por eso la regla 6. En el vocabulario sin distinción de mayúsculas, `GS` da `G`, igual que `Multiply` hoy (`G.s`).

## 8. Ronda adversarial 1 (Codex, 2027-01-01): no converge

Codex no pudo correr Go en su sandbox; los hallazgos se comprobaron con el prototipo y leyendo el código.

| # | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| 1 | alto | `[zero]` entre `[zero]`, con un XML propio, daría `1` | **Aceptado** como límite escrito (§3.7): detectarlo obliga a expandir definiciones |
| 2 | alto | La salida del servicio sin distinción de mayúsculas no se puede volver a darle | **Aceptado** como límite escrito, con test; `Multiply` ya es así |
| 3 | medio | Releer comparando el orden rechazaría `m.kg/s` | **Aceptado** (§3.5 y §3.6) |
| 4 | medio | Números: `173/100`, `10*`, enteros que no caben | **Aceptado** (§3.1, §3.5, §3.6) |
| 5 | medio | `MaxValueBits` en la entrada y la salida | **Aceptado** (§3.7) |
| 6 | medio | El valor canónico no ve si la unidad se conserva; `Cel/min` por `min` daría `Cel` | **Aceptado** (§3.2, tests 3 y 5) |
| 7 | medio | Conteo de los códigos oficiales mal descrito | **Aceptado** lo de los exponentes negativos: son 4. Los 63 son sin paréntesis; 74 incluye los 11 que tienen las dos cosas |

## 9. Ronda adversarial 2 (Codex, 2027-01-01): no converge

| # | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| 1 | alto | Juntar por la grafía daría `1` en `QA` entre `QB`, dos unidades de un XML propio que se escriben igual | **Aceptado** (§3.1, test 5). `value_bound_collision_test.go` ya tiene ese XML |
| 2 | medio | `2.m` entre `m` es `2`, y el texto pone `'1'` si no quedan átomos | **Aceptado**: se conserva el número y queda dicho (§3.4) |
| 3 | medio | `ErrNotLinear` es falso para `Cel/min`, y un error del operando no se distingue de uno del resultado | **Aceptado**: centinela `ErrNotComposable` (§3.6, D3) |
| 4 | medio | Componer dos veces contradice el límite del vocabulario | **Aceptado** (§3.7, test 4) |
| 5 | medio | La salida del prototipo no falla si cambia la dimensión | **En parte.** La corrida de 198 266 pares sí comparaba valor y unidad canónica; la de casos sueltos no. El test 2 exige las dos cosas y se prueba con una sustitución |
| 6 | medio | Falta probar `MaxValueBits` | **Aceptado** (test 6) |

## 10. Ronda adversarial 3 (Codex, 2027-01-01): no converge; se consulta al usuario

| # | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| 1 | medio | El test de grafías iguales puede pasar sin ver una relectura equivocada (`QA` por `1`) | **Aceptado** (test 5) |
| 2 | medio | Falta fijar el tipo del error de composición | **Aceptado**: no es un `ValidationError` (§3.6, test 5) |
| 3 | medio | El test de `MaxValueBits` puede pasar por otro error | **Aceptado** (test 6) |
| 4 | medio | El largo se revisaba después de armar el código | **Aceptado**: se mira antes (§3.7) |
| 5 | bajo | `[IU]` y `[iU]` son el mismo átomo sin distinción de mayúsculas | **Aceptado** (§3.1) |

## 11. Implementación (2027-01-01)

- Código en `internal/engine/compose.go`. `product.go` no cambia.
- `TestComposeCommonCodes` toma una muestra: cada código con 12 compañeros, en los dos lados. Aparte, con un programa desechable, se compusieron todos los pares de los 825 códigos distintos sin unidades especiales: 1.361.250 composiciones, todas con el valor exacto y la unidad canónica esperados; la más larga, 33 bytes.
- `ucum-common.tsv` tiene 848 filas y 840 códigos distintos.
- **Corrección de §2:** la fila de Java `mL.10*2.h/(min.173.m2)` no sigue la regla de escribir el número primero (§3.5). El resultado es `mL.10*2.h/(173.min.m2)`.
- Mutaciones K494 a K508 en `scripts/mutations.py`.

## 12. Code review, ronda 1 (Codex, 2027-01-01): no converge

| # | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| 1 | medio | La grafía se copia antes de mirar el largo, y entera en el error de una unidad especial | **Aceptado**: las piezas se miden antes de unirlas; el error nombra 64 caracteres |
| 2 | medio | Ningún test ve la revisión temprana del largo, porque la relectura da el mismo error | **Aceptado**: `TestCodeWriterChecksTheLengthBeforeKeepingAPart` y K504 |
| 3 | bajo | Devolver el código junto con el error sobrevive | **Aceptado**: los tests exigen el texto vacío; K505 |
| 4 | bajo | El test concurrente acepta un error fijo, y una suma del corpus no puede fallar | **Aceptado** |
| 5 | bajo | La documentación decía que `Validate` rechaza un código sobre `MaxValueBits` | **Aceptado**: lo acepta; lo rechaza quien lo expande |

## 13. Code review, ronda 2 (Codex, 2027-01-01): no converge

Sin defectos en el código; los cuatro hallazgos son de tests o de texto.

| # | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| 1 | medio | Unir las piezas antes de mirar el largo sobrevive | **Aceptado**: `TestCodeWriterDoesNotJoinARefusedPart` y K506 |
| 2 | bajo | No contar el punto entre partes sobrevive | **Aceptado**: casos del numerador y de tres denominadores, y K507 |
| 3 | bajo | Escribir entero el código de una unidad especial sobrevive | **Aceptado**: `TestComposeCutsALongCodeInTheError` y K508 |
| 4 | bajo | «A method that expands them rejects them» incluye un resultado que sí cabe | **Aceptado** |

## 14. Code review, ronda 3 (Codex, 2027-01-01): converge

Sin defectos en el código. Dos hallazgos bajos de documentación, corregidos: «A code above `MaxValueBits` is composed» no vale siempre, porque el resultado puede no poder escribirse por otro motivo; y el paquete ya no exporta «two interfaces».

## 15. Corrección después de integrar (2027-01-01)

`TestCodeWriterDoesNotJoinARefusedPart` fallaba al azar en CI: contaba asignaciones, y con `-race` `sync.Pool` descarta elementos al azar (en local, 7 de 20 corridas con `-race` y cobertura). Mide bytes: 1.000 corridas con las opciones de CI sin fallos, y K506 sigue muriendo. El código de producción no cambia.
