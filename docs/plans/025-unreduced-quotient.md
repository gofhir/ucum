# 025 — No reducir lo que solo se redondea

**Estado:** plan implementado y revisado (2026-12-27); plan aprobado por el usuario tras tres rondas (§8). Integrado
el 2026-12-28 (#124) y publicado en v4.6.1 (#125).

## 1. Problema

Con un XML propio cuyos prefijos son enteros de 1000 a 2000 bits, cuatro entradas
aceptadas por `MaxValueBits` tardan más de un segundo o cerca (024 §11, ronda 3).
Son anteriores a 024 y dan el resultado correcto. Medido el 2026-12-27 en v4.6.0 con
la máquina cargada ([evidencia](evidence/025-2026-12-27-probe.txt)):

| Caso | `Multiply` | `Divide` |
|---|---|---|
| `PowerThenReduce`: dos prefijos casi iguales a la 500 | 2.4 s | 2.0 s |
| `ManyNetPowers`: 32 prefijos distintos | 1.9 s | 0.34 s |
| `DifferentPowers`: el valor compuesto no cabe en float64 | 0.92 s | 0.96 s |
| `Property`: `ValidateInProperty` con 16 unidades propias | 2.2 s | |

El perfil dice lo mismo en los cuatro: entre 90 y 96 % del tiempo es
`big.Int.lehmerGCD`, cuadrático, al reducir un `big.Rat`. El orden en que
`ratio()` recorre su mapa hace variar `ManyNetPowers` entre corridas (en otra, 0.44 y
2.1 s).

La máquina corría suites de otros proyectos: el mismo código midió hasta 22 veces
más en los picos (`CanonicalRat`, 0.13 y 2.8 s). Las cifras sirven para el orden de magnitud; el reparto del perfil
no depende de la carga.

Ninguno necesita la fracción reducida:

- `Multiply` y `Divide` (y `Convert`) devuelven un float64: el exacto se redondea y se bota.
- `ValidateInProperty` compara unidades canónicas: el valor no se usa.

`Property` además no tiene cota: el costo es el de una unidad por la cantidad de
unidades de la propiedad en el XML.

## 2. Revisión previa

- `gofhir/server` no hace aritmética UCUM propia: usa esta librería. Nada que tomar.
- UCUM no dice nada de costo. La semántica no cambia.
- 021 resolvió lo mismo en `Log10Rat`: quitar un MCD que no hacía falta. Se toma la
  idea.
- **Descartado:** un MCD subcuadrático propio (half-GCD). Serviría también a la API
  exacta, pero es mucho código delicado para lo que queda fuera (§4).
- **Descartado:** bajar `MaxValueBits`: rechazaría códigos oficiales.
- **Descartado:** ordenar o agrupar mejor las reducciones de `ratio()`: sigue
  habiendo un MCD de millones de bits.

## 3. Diseño

### 3.1 `decimal.Quotient`: un cociente sin reducir

En `internal/decimal`, un numerador y un den enteros, con: crear desde un `*big.Rat`,
multiplicar y dividir por un `*big.Rat`, signo y `Float64`. Copia lo que recibe: no
comparte memoria con ningún `Rat`. No hay operación entre dos `Quotient`: el prototipo
la tenía y fallaba si eran el mismo (ronda 1).

`Float64` redondea una sola vez al par, como `big.Rat.Float64`:

1. desplaza uno de los dos para que el cociente entero tenga 66 o 67 bits;
2. divide con resto y baja el cociente a 64 bits, con el último pegajoso si se
   perdió algo;
3. lo pone, exacto, en un `big.Float` de 64 bits y aplica el exponente;
4. `big.Float.Float64` hace el único redondeo, también en los subnormales.

64 bits son más de 53 + 2, así que el redondeo es el del valor exacto. Dividir con un
cociente de 67 bits es lineal en el tamaño de los operandos. `Float64` gasta el
`Quotient` (trabaja sobre sus enteros); el signo se lee antes. Un cero
exacto devuelve 0 antes de normalizar.

### 3.2 `Multiply`, `Divide` y `Convert`

- `productResult`, cuando el código se lee como la operación: si no se juntaron
  prefijos, `raw` ya es el valor exacto y se redondea tal cual (hoy se divide por 1); si
  se juntaron, se divide por cada prefijo a su exponente neto sin reducir. `ratio()`
  desaparece. La regla posterior al redondeo no cambia y vale para todas las ramas: si
  da infinito, o un no cero bajo el rango normal, se deja al camino canónico
  (5e-324 `km` por 1 `s` da 4.94e-321 `m.s`, no 5e-324 `km.s`).
- `factorResult` y el camino canónico de `combine`: `raw · can1 · can2^±1`, y el
  primero dividido por el factor del código, sin reducir.
- `Convert` a un destino que no es una escala especial: `valor · origen / destino`,
  sin reducir. El valor se lleva a la escala canónica una sola vez. Con un
  destino especial, o una escala no racional, sigue el
  camino de hoy. No se repite el paso exacto que falló; la vía float64 sí vuelve a
  mapear la entrada original, como hoy (`Cel` → `ln(1 K)`).
- El atajo del cero se aplica solo si el valor **ya llevado a la escala canónica** es 0,
  el destino no es especial y las validaciones pasaron (unidades comparables, factores
  no nulos). No mira la entrada: 0 `Cel` son 273.15 `K`, 0 `K` son −273.15 `Cel`, 0 `dB`
  es 1, y 0 `1` → `dB` es error de dominio.
- Los errores de rango de `Convert` siguen nombrando el valor y la unidad originales.

`canonicalFactor` queda para la vía float64 (escalas no racionales y operandos no
finitos), con una sola reducción.

### 3.3 `ValidateInProperty`: las unidades sin el valor

`canonicalFormsOfProperty` expande cada definición en un modo de solo unidades: cada
número leído (prefijo, factor entero, valor de la unidad) se cambia por 0 si vale 0 y
por 1 si no. Ser cero se conserva al multiplicar, dividir y elevar, y la expansión no
suma nunca, así que la división por cero aparece en los mismos sitios.

Reglas, para que las formas, los errores y las definiciones omitidas sean los de hoy:

- **La entrada es la de `canonicalOfDefinition`**: `parseDefinition` y
  `canonicalizeTerm` con `specialContextOf`. No pasa por `checkBound`, que es del código
  de quien llama: rechazaría `[wide]199` con `[wide]` = `m1000/m993`, que vale `m1393` y hoy se acepta
  (ronda 2).
- **La cota por átomo** (`atomBound`) se comprueba igual; lee el modelo, no los valores.
- **La memoria** es otra que `defCanonical`, por texto, y solo para las expansiones
  internas de `expandDefinition` (siempre `specialStandalone` y en el vocabulario
  sensible). La entrada no se guarda ahí: `m.B[W]` vale dentro de una definición y es
  error como entrada, porque el contexto especial es otro (ronda 2). El resultado por
  propiedad se guarda en `propertyForms`, como hoy.
- **La sustitución va después de leer** el texto, también el de la referencia de una
  escala especial, que se arma con el coeficiente real.
- El modo va como parámetro de la expansión, junto a `ctx` y `depth`. Un campo del
  `Service` (como en el prototipo) no sirve: el servicio es concurrente.
- Los errores de ciclo, exponente y unidad desconocida no cambian.

La unidad nativa de una escala se elige antes de armar el texto de su referencia, en
`canonicalizeSymbol` y en `definitionBound`: hoy se arma y se bota.

## 4. Alcance

Queda fuera:

- **La API exacta** (`CanonicalRat`, `ConvertRat`): devuelve la fracción reducida, así
  que el MCD hace falta. Con prefijos de 1000 bits `ConvertRat` midió 0.38 a 0.50 s en
  cuatro de cinco casos y 1.65 s en el otro; en una corrida más cargada, 0.75 a 2.5 s. Con dos enteros coprimos
  al borde de la cota, 0.3 a 1.3 s. No se afirma que quede bajo un segundo.
- **`Convert` hacia una escala especial**, por lo mismo.
- **`IsComparable`**: podría usar el modo de solo unidades (0.08 a 0.26 s en la
  corrida menos cargada); se anota, porque cambiaría cuándo se llenan las cachés de la conversión que
  suele seguir.
- **Muchas operaciones sobre un valor grande**: un XML propio con cadenas de cientos
  de factores neutros sobre un valor cerca de la cota tarda 0.8 a 1.3 s y asigna 7.6 GB
  en total (ronda 1). Es anterior y no es un MCD. `ValidateInProperty` deja de sufrirlo al expandir
  las definiciones de la propiedad, no con el código de quien llama.
- **El coeficiente decimal de una escala especial propia** (§9): es un error de
  valores, no de costo, y va en su propio incremento.

Sin cambios de API ni de resultados. Es un `perf:` (4.6.1). Sin dependencias nuevas.
En el README, «Known limitations» deja de nombrar los cuatro casos y queda la
limitación residual: la API exacta y las cadenas largas con XML propio.

## 5. Criterio de salida

1. Los cuatro casos bajo 0.5 s en `tools/costcodes`, con un servicio nuevo por caso, su
   propio límite de 0.5 s y el valor comprobado en cada repetición. El límite solo no
   prueba el cambio: con la reducción de vuelta, dividir 32 prefijos tarda 0.46 s contra
   0.02. Eso lo vigilan los tests de §6.
2. Con la consulta fija, expandir las definiciones de una propiedad no hace aritmética
   sobre sus valores. Leer y escribir el texto de un coeficiente sí crece con su largo
   (de 4.5 a 11.3 KB asignados al pasar de 16 a 8192 ceros).
3. Resultados bit a bit iguales a v4.6.0: `make sweep` y la huella de §6.
4. Operandos chicos: `Multiply` y `Divide` de `mg`·`dL`, `km`·`mm`, `mm[Hg]`·`[in_i]2`;
   `Convert` de `mg`→`g`, `mm[Hg]`→`Pa`, `dB`→`1`, `[pH]`→`mol/L`, `Cel`→`[degF]` y 0
   `km`→`mm`; cada uno por separado. No más asignaciones que v4.6.0, y el mínimo de 40 corridas
   alternadas no más de 5 % sobre el suyo; un exceso se confirma en una segunda serie. La mediana no se usa: en esta máquina, con
   carga, se movió hasta 76 % entre binarios cuyo mínimo no cambiaba.
5. `make check` y `make mutations` verdes.

## 6. Tests

- **`Quotient.Float64` contra `big.Rat.Float64`** como oráculo independiente: al azar y
  en bordes (empates al par y a un bit del empate, subnormales, el menor subnormal y su
  mitad, `MaxFloat64` y medio ulp más, signos, cero, num ≫ den y al revés, factores
  comunes).
- **Los cuatro casos** con su valor hecho a mano. El presupuesto de memoria no basta:
  el caso de 195 ms asigna solo 26 % más que el de 5 ms (ronda 1). Se usa un tope de
  reloj holgado (4 s, como 024) y un presupuesto calibrado contra la reducción
  restaurada. En v4.6.0 los cuatro casos ya tardan menos de 4 s, así que el reloj solo es
  respaldo. Donde la memoria no separe con margen, un test interno sin reloj comprueba que
  el `Quotient` no se reduce (3/2 por 2/3 queda 6/6) y que las tres rutas lo usan.
- **Huella fija de v4.6.0** (6fc0e81): 150 000 pares al azar con `Multiply`, `Divide` y
  `Convert`, con el hash esperado, la lista de unidades y el generador fijos en el test.
  La lista no lleva **ninguna** escala logarítmica, trigonométrica ni de raíz: sus bits
  dependen de la arquitectura (la ronda 3 encontró 206 de 2807 distintas, entre ellas
  `B`→`1`). Se genera en `main` y se comprueba en arm64 y amd64 antes de fijarla. La mitad
  de los pares de `Convert` se generan comparables, o casi todos medirían un error.
- **Solo unidades contra completo, definición por definición** (no solo el conjunto de
  formas, donde una igual tapa a otra que falta): cada unidad del XML oficial, en los dos
  vocabularios, y XML propios con valor 0, prefijo 0, división por cero, ciclo, sobre la
  cota y escalas especiales con coeficiente decimal y con unidad nativa.
- **Referencia que no se arma:** con unidad nativa, un coeficiente de 16 o de 8192 ceros
  asigna lo mismo en `definitionBound` y en la canonicalización, medidas por separado.
  Comparar formas y errores no lo detecta.
- **Cero y bordes de `Convert`:** los casos de §3.2, escritos a mano.
- **Contaminación**: con servicios nuevos, `ValidateInProperty` de un código compuesto
  (uno atómico no pasa por la expansión) y `Canonical` de una unidad que depende de la
  misma definición con valor, en los dos órdenes; y en paralelo con `-race`. Si el completo
  se llena primero, las unidades salen bien igual y solo el escalar delata la mezcla: un
  test interno comprueba que el modo de solo unidades da 0 o 1.
- **Mutaciones nuevas:** sin bit pegajoso; cociente de 53 bits; signo del den; `Quo`
  como `Mul`; memoria compartida con el `Rat`; modo de solo unidades que ignora el cero,
  que comparte `defCanonical`, que salta la cota, que pasa por
  `checkBound`, que guarda la entrada por texto y que sustituye antes de leer la
  referencia; `Convert` sin reducir también hacia una escala especial. `Alpha` = 1 no
  sirve de mutante: `IsLinear` mira solo el tipo.
- **Mutaciones que hay que mover:** K351, K354, K356, K358, K363 y K368 pierden su texto, y K1-K3
  deben cubrir también el redondeo del `Quotient`.
  Según cómo quede la memoria nueva, también K210, K211, K213, K215 y K327.
  K3 sobre el `Quotient` solo la detecta `Convert(5e-324, "m", "m")`: va como caso.
  `TestProductRatioRaisesEachPrefixOnce` mide `ratio()`, que desaparece: se reescribe
  sobre el paso que lo reemplaza.

## 7. Prototipo

En una copia ([evidencia](evidence/025-2026-12-27-probe.txt)), con el modo de solo
unidades en un campo del servicio, por rapidez:

| Caso | v4.6.0 | Prototipo |
|---|---|---|
| `PowerThenReduce` | 2.4 / 2.0 s | 27 / 28 ms |
| `ManyNetPowers` | 1.9 / 0.34 s | 82 / 75 ms |
| `DifferentPowers` | 0.92 / 0.96 s | 15 / 14 ms |
| `Property` | 2.2 s | 28 µs |
| `Convert`, prefijos de 1000 bits | 0.35 a 0.70 s | 78 a 404 ms |

- 150 000 pares al azar de unidades oficiales, `Multiply` y `Divide`: misma huella
  SHA-256 de valores, códigos y errores que v4.6.0.
- `Float64` igual bit a bit a `big.Rat` en 349 926 cocientes, y en 154 920 de la ronda 2.
- 108 300 resultados de la API pública (valor, código, error y su texto), con escalas
  especiales y prefijos propios de valor 0 y negativos, idénticos a v4.6.0 (ronda 2).
- Operandos chicos, mínimo de 40 corridas alternadas (ronda 2, por operación): `Multiply`
  y `Divide` entre 4 y 15 % más rápidos y con 9 a 10 asignaciones menos; `Convert` entre
  dos unidades comunes, entre 3 y 9 % más rápido. Falta `Cel`→`[degF]`: 8 % y 4
  asignaciones de más, porque el prototipo mira dos veces si el destino es especial.

## 8. Ronda adversarial del plan

### Ronda 1 (2026-12-27)

Dos Codex sobre copias con el primer prototipo. (a) quedó cortado por un falso positivo
del filtro de contenido de Codex; sus notas cubren las cinco preguntas del encargo.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | alta | Sustituir los números antes de leer la referencia de una escala especial cambia los errores: `m/[fraction]` pasa a valer | **Aceptado:** §3.3 fija que se sustituye después de leer. El prototipo ya lo hacía: las dos expansiones coinciden en 342 definiciones y 17 omitidas por vocabulario |
| (b) | alta | `ValidateInProperty` sigue creciendo con un coeficiente que no usa (unidad nativa) y con el código de quien llama | **Aceptado:** se elige antes la unidad nativa; §5.1 se limita a las definiciones |
| (a), (b) | alta | Operandos chicos más lentos: 15 a 43 % en la mediana | **Aceptado:** repetido (12 y 7 % en el mínimo). `Float64` más barato y atajo sin prefijos juntados: ahora igual o más rápido |
| (b) | media | Compartir la memoria de los dos modos da 2 m² en vez de 882 m² sin aviso de `-race`; un código atómico no lo detecta | **Aceptado:** el test usa un código compuesto, en los dos órdenes |
| (b) | media | K351, K356, K358 y K363 pierden su texto; el mutante `Alpha` = 1 es equivalente | **Aceptado:** §6 |
| (b) | media | El presupuesto de memoria no separa el código viejo del nuevo; la sonda al azar pasa con cualquier huella | **Aceptado:** §6 fija la huella y calibra el presupuesto |
| (b) | media | §2 y §4 decían que lo excluido cumple el segundo; `ConvertRat` llegó a 1.65 s | **Aceptado:** §4 no lo afirma. `Convert` entra al alcance |
| (a), (b) | baja | `QuoQ` con el mismo operando da mal | **Aceptado:** se elimina |
| (a) | baja | Sin reducir se asigna más cuando todo se cancela: 1.8 a 4.9 MB y 6-17 a 24 MB por llamada | **Aceptado sin cambio:** tarda 1 a 77 ms, y la cota limita el tamaño |
| (a) | media | Cadenas de factores neutros sobre un valor grande: 1.3 s y 7.6 GB asignados | **Fuera de alcance** (§4): anterior, no es un MCD |

### Ronda 2 (2026-12-27)

Dos Codex sobre copias con el segundo prototipo. (a) aritmética y contrato de los
resultados; (b) solo unidades, tests y mutaciones.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | alta | §3.3 no decía por dónde se entra: con `checkBound` se rechaza `m1393`, y con la memoria por texto en la entrada, `m.B[W]` cambia de resultado | **Aceptado:** reglas escritas en §3.3. El prototipo ya las cumplía: 312 definiciones iguales por vocabulario |
| (b) | alta | La huella con escalas irracionales difiere entre arm64 y amd64 | **Aceptado:** §6 nombra las excluidas |
| (a) | media | `Convert` desde `dB` o `[pH]` repite un paso: 9 % y 4 a 7 asignaciones más | **Aceptado:** §3.2; corregido en el prototipo, asignaciones iguales |
| (a) | media | `Convert` de un valor 0 asigna 3 veces más (21 a 24) | **Aceptado:** §3.2; medido en 3 % del tiempo |
| (a), (b) | media | También pierden su texto K354 y K368; `TestProductRatioRaisesEachPrefixOnce` no compila | **Aceptado:** §6 |
| (b) | media | Los 4 s no detectan nada: v4.6.0 los pasa. `tools/costcodes` permite 1 s y bota el valor | **Aceptado:** §5.1 y §6 |
| (a), (b) | media | El texto de una referencia sigue creciendo con su coeficiente; la cota también la arma antes de elegir la unidad nativa | **Aceptado:** §3.3 y §5.2 |
| (a) | media | La mediana de operandos chicos no se puede comprobar con la máquina cargada | **Aceptado:** §5.4 usa el mínimo |
| (b) | media | El error de §9 es más ancho: prefijos, vía float64 y conversión inversa | **Aceptado:** §9 |
| (b) | baja | La evidencia dice 404 ms y §7 decía 387; `IsLinear` no mira `Alpha` | **Aceptado:** corregido |

### Ronda 3 (2026-12-27), la última

Dos Codex sobre copias con el tercer prototipo. (a) comparó 32 880 resultados de `Convert`
con v4.6.0: idénticos en bits, código, tipo y texto del error. (b) implementó §3.3 como
está escrito: 1292 filas (formas, errores y omitidas) idénticas a v4.6.0, y la huella de
§6 da lo mismo en arm64 y amd64. No hubo diferencias de comportamiento; los hallazgos son
reglas que faltaban en el texto.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (a) | alta | «Un valor 0 da 0» se puede leer sobre la entrada: 0 `Cel` son 273.15 `K` | **Aceptado:** §3.2 fija las condiciones. El prototipo ya las cumplía |
| (a) | media | «Una sola vez» no es cierto entre escalas mixtas: la vía float64 vuelve a mapear | **Aceptado:** §3.2 lo dice; es lo de hoy |
| (a) | media | Faltaban la regla de los subnormales y la del cero | **Aceptado:** §3.1 y §3.2. El prototipo ya las cumplía |
| (a) | baja | Rangos de §1, §4 y §7 que no calzan con la evidencia | **Aceptado:** corregidos |
| (b) | media | La huella sigue sin ser portable fuera de las cuatro escalas excluidas | **Aceptado:** §6 excluye toda escala no racional |
| (b) | media | Con §3.3 pueden perder su texto cinco mutaciones más, y K3 sobrevive en el `Quotient` | **Aceptado:** §6 |
| (b) | media | `tools/costcodes` acepta un valor equivocado, y 0.5 s no distingue la reducción en un caso | **Aceptado:** §5.1 |
| (b) | media | El código de quien llama sigue costando (2 a 120 MB) | **Aceptado:** §4 lo limita a las definiciones |
| (b) | baja | `m1393` literal ni se analiza; el ejemplo es `[wide]199` | **Aceptado:** §3.3 |
| (b) | media | Ningún test detecta que la referencia se arme y se bote (16 a 35 703 bytes) | **Aceptado:** §6 |

## 9. Error encontrado de paso

El coeficiente de una escala especial de un XML propio se escribe en decimal y se lee
como código UCUM, donde el punto multiplica (`Function.Reference`,
`internal/model/model.go`). En v4.6.0, con `<function name="Cel" value="V" Unit="K"/>`,
`CanonicalRat(1)` da:

| V | Da | Debe dar |
|---|---|---|
| 5 | 1370.75 K | 1370.75 K |
| 0.5 | 0 K | 137.075 K |
| 1.5 | 1 370 750 000 000 K | 411.225 K |

También con prefijo, en las escalas logarítmicas y de raíz por float64, y al revés: con
0.5, convertir hacia la escala da error de división por cero (ronda 2). El XML oficial
no lo sufre: sus coeficientes son enteros. Es un valor equivocado sin
error, así que va en un incremento propio (`fix:`).

## 10. Code review

### Ronda 1 (2026-12-27)

Dos Codex sobre copias, con v4.6.0 al lado. (a) código y rendimiento: ninguna diferencia
de resultado con v4.6.0. (b) tests, mutaciones y documentación. Antes, 424 mutaciones con
el resultado esperado.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | alta | Volver a reducir en `combine` o en `factorResult` no hace fallar ningún test | **Confirmado** (reproducido); se corrige el test |
| (b) | media | Que solo unidades lea la memoria completa no hace fallar ningún test | **Confirmado**; se corrige |
| (b) | media | Contar en la cota el coeficiente sin uso de una escala con unidad nativa no hace fallar ningún test | **Confirmado**; se corrige |
| (b) | media | Los presupuestos de memoria se saltan con `-race`, que es como corre CI | **Aceptado:** van en `make sweep` |
| (b) | baja | De 74 800 pares generados comparables, 60 607 lo son | **Aceptado:** se corrige el generador y se regenera la huella |
| (b) | baja | El README omite otra forma lenta: unas 20 000 definiciones en una propiedad | **Aceptado** |
| (a) | baja | `Quotient.Float64` da mal con 2^31 bits de diferencia de exponente | **Aceptado:** inalcanzable por la cota; se documenta el límite |
| (a) | baja | El destino se mira dos veces | **Rechazado:** una es la validación de v4.6.0, sin asignaciones de más; §3.2 corregido |
| (a) | baja | Comentarios nuevos en inglés sobre detalles privados | **Aceptado** |

### Ronda 2 (2026-12-27)

Entre rondas cambiaron solo tests, comentarios, el Makefile y el README; se corrieron las
20 mutaciones afectadas. (a) definiciones propias raras, prefijos juntados y extremos:
ninguna diferencia de resultado con v4.6.0. (b) tests.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | alta | El test de `Convert` llama a `convertRounded`: `Convert` puede volver a la vía lenta sin que nada falle | **Aceptado:** se mide `Convert`, y se busca el mismo patrón en los demás |
| (b) | media | Una escala cuya unidad declarada ya es la nativa (`2 rad`) no está cubierta | **Aceptado** |
| (b) | media | Nada detecta que solo unidades deje de guardar en su memoria | **Aceptado** |
| (a) | media | El README no dice que con ±Inf o NaN `Convert` todavía reduce (0.8 a 1.9 s) | **Aceptado:** README |
| (b) | baja | La cuenta de pares comparables no se fija en 75 271 | **Aceptado** |
| (a) | baja | Precisiones en el README, el godoc de `Multiply` y `Divide`, el de `Float64` y el comentario de `expandDefinition` | **Aceptado** |

### Ronda 3 (2026-12-27), la última

Entre rondas cambiaron solo tests y comentarios; se corrieron las 13 mutaciones afectadas.
(a) lectura final del código y comparación al azar con v4.6.0 sobre definiciones propias:
ninguna diferencia de resultado. (b) tests.

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (a) | baja | El godoc de `Multiply` no dice que un código compuesto con un exponente fuera de rango sale en unidades canónicas | **Aceptado** |
| (a) | baja | El README no nombra dos vías que todavía reducen: origen logarítmico y `Divide` con un operando infinito (1.27 s) | **Aceptado:** se escribe la regla, no la lista |
| (b) | media | El presupuesto de `Convert` falla a veces con `-race` en amd64 (3 de 100; aislado, 0 de 100): el runtime descarta entradas de `sync.Pool` | **Corregido:** los presupuestos se saltan con `-race` y corren sin él en `make sweep` |
| (b) | media | Contar el coeficiente sin uso cuando la unidad declarada es la nativa (`1e8192 rad`) no hace fallar ningún test | **Corregido** |
| (b) | media | Perder el signo en la vía de `factorResult` no hace fallar ningún test (−2/3 pasaría a 2/3) | **Corregido** |
| (b) | media | Volver a reducir solo en la multiplicación canónica no hace fallar ningún test (15-19 ms a 376-398 ms) | **Corregido** |
| (b) | baja | El test de `Convert` prepara dos formas que no usa | **Corregido** |

**No convergió:** es la tercera ronda. El usuario aprobó corregir los cinco hallazgos y
cerrar sin una cuarta (mutaciones K398-K400).

## 11. Cierre (2026-12-27)

Sobre el árbol final: 436 mutaciones con el resultado esperado, `make check`,
`make sweep` y `go run ./tools/costcodes` en verde (salida en la
[evidencia](evidence/025-2026-12-27-probe.txt)).

Desviaciones del plan:

- `make sweep` corre además la huella de v4.6.0 y los presupuestos de memoria: con
  `-race`, como corre el job Test de CI, se saltan.
- Las mutaciones pasaron de 403 a 436. Entre rondas se corrieron solo las afectadas y,
  completas, antes de la primera ronda y al cierre.

Pendiente, fuera de este incremento: §9 (coeficiente decimal de una escala especial) y
las formas lentas que nombra el README.
