# 019 — el costo de los racionales exactos sin cota

**Estado:** paso 9 del plan achicado (cierre), 2026-11-29; PR #119, con la corrección del barrido tras el CI (§3l, 2026-12-02). Code review convergido en la ronda 3 (§3k); implementación, desvíos y evidencia en §3j. `make check`, `make check-packages`, mutaciones completas y `make sweep-heavy` en verde; `make compare-java` sin cambios respecto del informe del 2026-11-03. La tercera ronda del plan con tope no convergió (§10); el usuario eligió el 2026-11-16 achicar el incremento (§3) y el 2026-11-17 la cancelación cruzada como algoritmo propio. El plan con tope (§3.1-§9 originales) queda como registro.

## 1. Problema

Con el XML oficial y `ucum.New()`, un código corto del llamador cuelga la
llamada. Medido el 2026-11-06 en `main` (v4.4.10), Go 1.27.2, arm64,
`Canonical(1, ·)`:

| Código | Bytes | Tiempo | Resultado |
|---|---|---|---|
| `'` | 1 | 28 µs | `rad` |
| `'1000` | 5 | 51 ms | fuera de rango de `float64` |
| `'1000.'1000` | 11 | 229 ms | fuera de rango |
| `'1000.'1000.'1000` | 17 | 554 ms | fuera de rango |
| `'1000.'1000.'1000.'1000.'1000` | 29 | 1.9 s | fuera de rango |
| 125 bytes (018 §9) | 125 | 73 s | — |
| `[pi]100.[pi]100` | 15 | 2.7 ms | `1` (con el valor) |
| `Gb1000` | 6 | 53 ms | `C1000.s-1000` |

`Validate` tarda microsegundos en todos: la validación sintáctica no
protege. `MaxCodeLength` (1024 bytes) admite `'1000` unas 170 veces: unos
85 M bits de numerador, horas de cálculo y gigabytes de memoria.

**Causa.** `[pi]` tiene 64 decimales (denominador 10^64) y las unidades que
lo usan (`'`, `''`, `deg`, `Oe`, `Gb`, `[mu_0]`, `Lmb`) llevan unos 500 bits.
El perfil es casi entero `lehmerGCD` dentro de `big.Rat.norm`, que corre en
cada `Mul`, `Quo` y `SetFrac`. El máximo común divisor de Go es cuadrático
(medido, dos números al azar): 2^16 bits 2 ms, 2^17 8 ms, 2^18 32 ms, 2^19
128 ms, 2^20 518 ms. Multiplicar números del mismo tamaño cuesta 0.18, 0.34,
0.95, 2.8 y 9 ms. **El costo es el máximo común divisor, no el tamaño.**

Lo mismo con un XML propio (`3 [d].[d]` 8.8 s, 018 §9) y con un `*big.Rat`
enorme que el llamador pasa a la API exacta.

**Carga.** `decimal.FromString` hace `big.Int.Exp(10, e)` sin tope: un XML
propio con `value="1e1000000000"` agota la memoria en `NewFromReader`.

## 2. Revisión previa

- **`gofhir/server` (congelado):** usa `gofhir/ucum/v4` v4.2.0. Nada que
  tomar.
- **Ucum-java 1.0.10:** no es exacto (`'` = `0.000290888208665721596153948`,
  27 dígitos, en 9 ms) y es más lento: `'1000` no terminó en tres corridas
  de 3.5 a 7 minutos. No hay referencia que tomar para el costo; la
  comparación de valores sigue siendo `make compare-java`.
- **Especificación:** UCUM no exige aritmética exacta ni un tamaño de
  número. §19 ■1 deja a la implementación no representar todas las
  dimensiones; tras §20, «Most practically used units contain exponents of
  -4 to +4». Un límite de implementación documentado es legítimo, como
  `MaxCodeLength`, `MaxNestingDepth` y `MaxExponent` ya lo son.
- **Arreglos de algoritmo** (prototipo en una copia, 2026-11-06; tests de
  `decimal` y `engine` en verde, mismos resultados):
  - `Pow` multiplica potencias de una fracción reducida, que ya son
    reducidas (mcd(a, b) = 1 ⇒ mcd(aⁱ, bʲ) = 1), y aun así normaliza cada
    producto: elevar numerador y denominador por separado no necesita
    ningún máximo común divisor.
  - `Mul` normaliza el producto entero; con cancelación cruzada (mcd(a₁, b₂)
    y mcd(a₂, b₁)) cada máximo común divisor es de la mitad de tamaño, y
    lineal si un operando es chico.
  - La vía `float64` (`canonicalScalar`) multiplica `1` por el valor enorme
    y lo normaliza otra vez antes de ver que no cabe.

  Con los dos primeros: `'1000` 51 → 22 ms, ×2 229 → 130 ms, ×3 554 → 288
  ms, ×5 1.9 → 0.74 s, `'1000/'1000` 3 ms. Ayuda 2.5×, pero **no acota** un
  código de 1024 bytes.
- **Un tope de tamaño tampoco acota** (018 §9): `'1000./'1000.'1000./'1000…`
  mantiene cada intermedio bajo el tope y paga, en unos 200 términos, un
  máximo común divisor del tamaño del tope cada vez (200 × 128 ms con
  2^19 bits).

**Tomar, mejorar, descartar:** se toma el arreglo de algoritmo (mismos
resultados); se descarta el tope de tamaño de 018 (no acota el tiempo); se
agrega un presupuesto de trabajo, que acota el tiempo para cualquier forma
del código.

## 3. Plan achicado (2026-11-17)

> Este es el plan vigente. Las secciones «Cambio» a «Versión» de abajo son
> el plan con tope de la ronda 3, que no convergió; quedan como registro.

### 3a. Alcance

Solo dos cambios de algoritmo en `internal/decimal`, con **los mismos
resultados** que `main`, y el costo sin cota documentado como límite
conocido. Nada de tope, sentinel ni normalización diferida.

1. **`Pow` sin máximo común divisor.** `Decimal` guarda un `big.Rat`
   reducido; si mcd(a, b) = 1, también mcd(aⁿ, bⁿ) = 1, así que el
   resultado se arma elevando numerador y denominador con `big.Int.Exp` y
   asignándolos con `Num()`/`Denom()` (referencias, documentado en
   `math/big`) sobre un `Rat` ya inicializado. Exponente negativo:
   intercambia, con el signo en el numerador. Base cero: exponente positivo
   da cero; negativo sigue siendo responsabilidad del llamador (ya lo es).
2. **`Mul` y `Div` con cancelación cruzada** (Knuth, TAOCP vol. 2, §4.5.1):
   (a₁/b₁)·(a₂/b₂) = ((a₁/g₁)(a₂/g₂)) / ((b₁/g₂)(b₂/g₁)) con g₁ = mcd(a₁, b₂)
   y g₂ = mcd(a₂, b₁); el resultado ya está reducido. Cada máximo común
   divisor es de operandos de la mitad del tamaño y lineal si uno es chico.
   Decisión del usuario (2026-11-17): es un algoritmo propio sobre `big.Int`,
   no un workaround de `big.Rat.Mul`, que es correcto; sin issue a Go.
   Cero: un factor cero da cero; `Div` por cero sigue siendo del llamador.
   **Camino corto** (ronda 1 del plan achicado, media de b): con operandos
   chicos la cancelación cruzada es más lenta que `big.Rat.Mul` (dos
   máximos comunes divisores y más asignaciones; medido abajo), así que solo
   se usa cuando algún operando pasa de un umbral de tamaño en palabras, que
   se fija midiendo con los benchmarks; por debajo, `big.Rat.Mul`/`Quo`.
   **Despacho exacto** (ronda 2, media de a y b): una función interna
   `useCross(x, y) bool` decide; el tamaño es el máximo de
   `len(Bits())` de los cuatro enteros (numeradores y denominadores) y la
   cancelación cruzada se usa si es `>= crossWords` (constante interna).
   **Cuadrados:** la cancelación cruzada haría dos máximos comunes
   divisores entre un numerador y un denominador ya coprimos (medido:
   `x.Mul(x)` con 2^19 bits, 2.0 s contra 7.6 ms de `big.Rat.Mul`). Con el
   mismo puntero, `Mul` llama a `big.Rat.Mul`, que ya eleva al cuadrado sin
   reducir (ronda 3, media de a y b); con punteros distintos y numerador y
   denominador iguales (en términos mínimos, comparación lineal), eleva al
   cuadrado sin máximo común divisor, como `Pow(2)`. En `Div`, x/x con x
   distinto de cero da 1. Estos atajos se evalúan antes del umbral.
   **Elección de `crossWords`:** un benchmark nuevo en `internal/decimal`
   (`BenchmarkMulSize`) recorre tamaños de 1 a 4096 palabras en potencias de
   dos, con operandos balanceados y asimétricos (uno de una palabra),
   enteros y fracciones, para `Mul` y `Div` con cada camino forzado;
   `crossWords` es el menor tamaño medido desde el que la cancelación
   cruzada es más rápida en todas las formas en que gana. Una forma que no
   gana en ningún tamaño medido (hasta 4096 palabras) va siempre a
   `big.Rat`, y el despacho distingue esa forma (asimétrica: algún operando
   de una palabra; balanceada: el resto); si ninguna forma gana, no hay
   camino rápido y el incremento se reduce a `Pow` (ronda 3, media de a y
   b). Medido en la sonda `sqt`: con un operando de una palabra la
   cancelación cruzada gana 50× a 700× entre 1.6·10^5 y 6.5·10^5 bits.
   Las mediciones y el valor elegido van a `evidence/`, y el valor queda
   fijo antes de la validación de 3c.
3. **README:** la sección de límites dice que el costo exacto de códigos
   válidos con exponentes de cientos sobre unidades con `[pi]` (`'`, `''`,
   `deg`, `Gb`, `Oe`, `[mu_0]`, `Lmb`) crece sin cota (máximo común divisor
   cuadrático), que también crece sin máximos comunes divisores
   (`Ym1000` ×146 hace solo productos y tarda 1 s), con definiciones de un
   XML propio y con un `*big.Rat` enorme del llamador en la API exacta; que
   no hay tope ni presupuesto de trabajo por ahora y por qué (decisión de la
   implementación, sin cita de UCUM: §19 ■1 trata de dimensiones, no de
   costo; ronda 2, baja de b; un tope correcto quedó pendiente de rediseño,
   019 §10). Las
   unidades nombradas son ejemplos; los tiempos llevan máquina y comando
   (ronda 1, media de b).

Los sitios de `big.Rat` fuera de `decimal` (`engine`, `special`, `fhir`) no
cambian.

### 3b. Revisión previa (medida en un prototipo, 2026-11-17)

Prototipo en una copia (`proto019n`), Go 1.27.2, arm64; los tests de
`decimal`, `engine`, `special` y la raíz pasan sin cambios:

| Código | `main` | solo `Pow` | `Pow` + `Mul` |
|---|---|---|---|
| `'1000` | 68 ms | 25 ms | 21 ms |
| `'1000` ×5 | 1.78 s | 1.66 s | 0.71 s |
| `'1000/'1000.'1000` | 131 ms | 47 ms | 22 ms |
| `W.'1000.rad-1000` → `B[W]` | 156 ms | 131 ms | 84 ms |
| `CanonicalRat(Ym1000 ×146)` | 1.09 s | 1.04 s | 1.05 s |

Una sola corrida por celda (ronda 1 del plan achicado, media de b): la
evidencia final sale de un comando del repo con corridas repetidas.

**Benchmarks del prototipo sin camino corto** (`internal/engine`, seis
corridas alternadas de `main` y del prototipo, `benchstat`): `ConvertSimple`
-23 %, `IsComparable` -35 %, pero `ConvertSpecial` +23 % (asignaciones
+41 %), las cuatro `CanonicalLogScale` con diferencia significativa +24 a
+28 % y `MultiplyLogScale` +22 % (asignaciones +46 %). De ahí el camino corto
de 3a.2.

`Ym1000` ×146 no mejora: no hace máximos comunes divisores (ronda 1). Go
1.27 ya eleva al cuadrado sin reducir (`Rat.Mul` con `x == y`), así que la
ganancia de `Pow` está en el producto de potencias distintas.

### 3c. Criterio de salida

- Mismos resultados que `main`, bit a bit (ronda 1, media de a): barrido
  del XML oficial (cada unidad con prefijos y exponentes ±1, ±2, ±3, ±10,
  ±100, ±1000) en `Canonical`, `CanonicalRat`, `Convert` a su canónica,
  `ConversionFactor` y `ConvertRat` entre pares, `Multiply` y `Divide`, con
  valores del llamador 0, -0, negativos y fraccionarios, más un XML propio
  con valores negativos y cero; en frío y en caliente. Se serializan los
  bits del `float64`, numerador y denominador exactos, el código y el error.
  El comparador del dorado se prueba con una mutación. `make compare-java`
  sin cambios.
- `decimal` contra `big.Rat` en miles de pares al azar y de borde.
- Benchmarks (ronda 1, media de b; protocolo de la ronda 2, media de a y
  b). Validación aparte de la elección del umbral (3a.2): corrida nueva
  después de fijar `crossWords`, con los benchmarks de `internal/engine`
  (servicio caliente, con una iteración de calentamiento antes de
  `b.ResetTimer`) y benchmarks nuevos de camino grande (`Mul`, `Div` y
  `Pow` con operandos de 2^14 a 2^18 bits, y `x.Mul(x)`). Diez corridas por
  lado en orden ABBA (`main`, rama, rama, `main`…), `-count=1
  -benchtime=1s -benchmem`, misma máquina, `benchstat`. Reglas:
  - Tiempo, camino chico (los benchmarks de hoy): falla un empeoramiento
    significativo (p < 0.05) de más de 5 %; si la estimación pasa de 5 %
    sin ser significativa, se repite con veinte corridas por lado y, si
    sigue igual, falla.
  - Asignaciones y bytes, camino chico: la mediana de `allocs/op` y `B/op`
    no aumenta (los atajos de cuadrado, `x/x` y `Pow` pueden bajarla); en
    los benchmarks aislados del camino de respaldo (`big.Rat.Mul`/`Quo`
    bajo el umbral) tiene que ser igual (ronda 3, media de b).
  - Camino grande, salvo `x.Mul(x)` con el mismo puntero (que es
    `big.Rat.Mul` y sigue la regla del camino chico): el tiempo tiene que
    mejorar con significancia;
    asignaciones y bytes se informan sin regla (la cancelación cruzada hace
    más enteros intermedios).
  El comando y su salida van al repo (`evidence/`).
- La tabla de 3b la regenera un comando del repo (sonda con corridas
  repetidas, mediana y dispersión), y su salida va a `evidence/`.
- `make check`, `make check-packages`, mutaciones completas.

### 3d. Tests (primero)

1. `Mul`, `Div` y `Pow` contra `big.Rat` (`Mul`, `Quo` y potencias por
   multiplicación repetida) en pares al azar y de borde: signos, cero,
   denominador 1, operandos asimétricos (uno chico), factores comunes
   cruzados (2/3 · 9/4), 2/4 contra 1/2 en la entrada, exponentes negativos
   (`-2/3` a la -1, a la -3), exponente 0, 1 y grandes. Se comparan `Num()`
   y `Denom()` (términos mínimos, signo en el numerador, denominador > 0),
   no solo el valor.
2. Invariante: el resultado de `Mul`, `Div` y `Pow` está en términos mínimos
   (mcd(num, den) = 1). **Aliasing** (ronda 1, alta de a): `Canonical.Clone`
   copia el `Decimal` por asignación, así que el caché comparte el `Rat`. Se
   toma una copia de los dos operandos antes de cada operación y se compara
   después; se cubren operandos iguales (`x.Mul(x)`), `Pow(1)`, `Pow(0)`, la
   identidad, cero y enteros de varias palabras; mutar el numerador y el
   denominador del resultado por separado no cambia los operandos ni una
   consulta repetida al servicio.
   **Cómo se observa** (ronda 2, media de a): los tests son del paquete
   `decimal` y leen `d.val` directamente (no `Rat()`, que devuelve una
   copia y ocultaría que el resultado comparte un operando); la copia de
   cada operando es profunda (`new(big.Rat).Set`), y la mutación del
   resultado se hace sobre `d.val.Num()` y `d.val.Denom()`. En el servicio,
   el resultado de una consulta se copia en profundidad, se muta el
   devuelto y se compara la consulta repetida con la copia.
   Correctitud, términos mínimos y aliasing se prueban también con tamaños
   `crossWords-1`, `crossWords` y `crossWords+1`, y `useCross` tiene su
   tabla en esos tres tamaños (detecta el umbral corrido o invertido).
3. El barrido de 3c contra un dorado generado en `main` antes del cambio.
4. Costo (ronda 1, media de a y b; ronda 2, media de a y b): no va en
   `go test` (un tiempo en CI es inestable). Es parte del comando de
   rendimiento de 3c, con entradas fijas (ronda 3, media de b). La base
   es el valor exacto de `'` en el XML oficial (con `[pi]`); el valor de
   tamaño T (2^16, 2^17, 2^18 bits) es esa base elevada al menor k con
   `BitLen(num) + BitLen(den) >= T`, verificado en el comando; T es el
   tamaño de la entrada. Casos: `Pow` de ese valor con exponentes 3, 5, 7
   y 999 (este solo en 2^16), `Mul` de ese valor por `1/1000`, `x.Mul(x)`
   con el mismo puntero y con punteros distintos. Se mide solo la
   operación, cinco repeticiones, mediana y rango. Cota: en 2^18 bits la
   rama es al menos 2× más rápida que la implementación de `main` sobre la
   misma entrada en `Pow` y en `Mul` por `1/1000`; `x.Mul(x)` no empeora
   según la regla de 3c. La cota se confirma con la primera medición antes
   de exigirla; si no se cumple, se vuelve al paso 2. La implementación de `main` restituida se corre como
   mutación de rendimiento y tiene que no cumplir la cota; se registra
   aparte de las mutaciones de correctitud.

### 3e. Mutaciones previstas

- `Pow` que no intercambia con exponente negativo, o deja el signo en el
  denominador.
- `Mul` sin dividir por g₁ o por g₂, o con g₁ y g₂ intercambiados.
- `Div` que no invierte el segundo operando, o lo invierte sin mover el
  signo.
- `Num()`/`Denom()` asignados sobre un `Rat` sin inicializar.
- Una operación que modifica un operando y devuelve una copia; `Rat()` que
  devuelve el `Rat` interno.
- `useCross` con el umbral corrido en uno o la comparación invertida: lo
  detecta su tabla (3d.2).
- Cancelación cruzada siempre o nunca, y el caso del cuadrado quitado:
  mutaciones de rendimiento (los resultados son iguales por construcción);
  las detectan los benchmarks y el comando de costo de 3c y 3d.4, y se
  registran aparte.
- El caso cero quitado: posiblemente **equivalente** (con operandos
  reducidos, la cancelación cruzada ya da 0/1; ronda 1, baja de a y b); si
  la corrida lo confirma, se registra como tal. Cada mutación no equivalente
  nombra el test que la detecta.

### 3f. Versión

`perf:` (primer commit de ese tipo en el repo; release-please, con la
configuración por defecto de `release-type: go`, debería dar 4.5.4: se
verifica en su PR). Ninguna API cambia.

### 3g. Ronda 1 del plan achicado (2026-11-17)

Dos Codex sobre copias (pl019na, pl019nb); ninguno pudo correr Go en su
sandbox. Los benchmarks los corrí yo (3b).

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| El caché comparte el `Rat` (`Canonical.Clone` copia el `Decimal` por asignación); el test de aliasing de 3d.2 no detecta una operación que muta un operando y devuelve una copia; las mutaciones de 007 son de `fhir.Decimal` | a (alta) | **Aceptado** (confirmado por lectura): 3d.2 y 3e |
| El barrido no cubre `ConvertRat`, `Multiply`, `Divide`, valores del llamador cero o negativos ni XML propio; `dagSame` compara `float64` y no ve el signo del cero | a (media) | **Aceptado**: 3c |
| La tabla de 3b es de una corrida; «benchmarks iguales o mejores» no tiene regla | b (media) | **Aceptado**: regla de 3c |
| La cancelación cruzada puede ser más lenta con operandos chicos | b (media, sin verificar) | **Confirmado** con `benchstat` (3b): +22 a +28 % en las escalas logarítmicas; camino corto en 3a.2 |
| El README habla solo del máximo común divisor; `Ym1000` ×146 y el valor del llamador también crecen sin cota | b (media) | **Aceptado**: 3a.3 |
| El tiempo no prueba «ningún máximo común divisor»; el cuadrado de Go oculta el algoritmo viejo en exponentes potencia de dos | a, b (media) | **Aceptado**: 3d.4 |
| La mutación del caso cero puede ser equivalente | a, b (baja) | **Aceptado**: 3e |
| `Num()`/`Denom()` como referencias está documentado en Go 1.26 y 1.27 | a (informativo) | Sin cambio |

### 3h. Ronda 2 del plan achicado (2026-11-17)

Dos Codex sobre copias (pl019na2, pl019nb2); ninguno pudo correr Go en su
sandbox (no pudo crear la caché). La medición del cuadrado la corrí yo
(sonda `sqt` del scratchpad, Go 1.27.2, arm64).

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| Sobre el umbral, `x.Mul(x)` hace dos máximos comunes divisores entre un numerador y un denominador coprimos; `big.Rat.Mul` eleva al cuadrado sin reducir | a, b (media) | **Confirmado** por medición: con 2^19 bits, 2.0 s contra 7.6 ms. Cuadrado sin máximo común divisor en 3a.2 |
| El umbral no tiene criterio de elección, ni definición de tamaño, ni casos en T−1, T y T+1; correrlo o invertirlo no lo detecta ningún test | a, b (media) | **Aceptado** (confirmado por lectura: `internal/decimal` no tiene benchmarks y los de `engine` son de operandos chicos): `useCross`, `crossWords` y `BenchmarkMulSize` en 3a.2, tabla en 3d.2, mutaciones en 3e |
| La regla de benchmarks admite resultados no concluyentes, elige el umbral y valida con las mismas corridas, no balancea el orden y no cubre el camino grande | a, b (media) | **Aceptado**: protocolo de 3c (ABBA, validación después de fijar el umbral, repetición con veinte corridas, camino grande aparte) |
| El test de costo no tiene tamaños, repeticiones ni cotas, y un tiempo en CI es inestable | a, b (media) | **Aceptado**: sale de `go test` y pasa al comando de rendimiento con entradas y cota fijas (3d.4); las mutaciones de rendimiento se registran aparte |
| La observación del aliasing no está definida: copiar el `Decimal` conserva el puntero y `Rat()` devuelve una copia que oculta el compartido | a (media) | **Aceptado** (confirmado por lectura de `Rat()` y `Canonical.Clone`): 3d.2 |
| §19 ■1 trata de dimensiones, no de costo | b (baja) | **Aceptado** (confirmado contra la cita de 018 §1): 3a.3 sin cita de UCUM |
| La versión `perf:` → 4.5.4 coincide con la estrategia por defecto de release-please | b (informativo) | Sin cambio; se verifica en el PR |

### 3i. Ronda 3 del plan achicado (2026-11-17): no convergió

Dos Codex sobre copias (pl019na3, pl019nb3); ninguno pudo correr Go (el
sandbox negó crear la caché aun con los directorios ya creados). Ningún
hallazgo es de correctitud: los dos revisan los resultados, los términos
mínimos, el signo y el aliasing de los caminos nuevos y no hallan defectos.
Los pendientes son de cómo se mide. Por la regla de tres rondas, se para y
decide el usuario. El usuario aprobó el 2026-11-17 aplicar las resoluciones propuestas sin otra ronda; quedaron en 3a.2, 3c y 3d.4.

| Hallazgo pendiente | Revisor (severidad) | Verificación | Resolución propuesta |
|---|---|---|---|
| 3c exige mejora significativa en `x.Mul(x)` y 3d.4 solo «no más lento»; con el mismo puntero, Go 1.27 ya eleva al cuadrado sin reducir, así que no hay mejora que exigir | a, b (media) | Confirmado por lectura (3b ya lo dice) | `x.Mul(x)` con el mismo puntero va a `big.Rat.Mul` y queda fuera de la regla de mejora; regla de no empeorar con la tolerancia de 3c; el caso de valores iguales en punteros distintos se mide aparte |
| La regla de `crossWords` no dice qué pasa si ninguna forma cruza, o si alguna nunca gana | a, b (media) | Medido en parte (sonda `sqt`): con un operando de una palabra la cancelación cruzada gana 50× a 700× entre 1.6·10^5 y 6.5·10^5 bits; la forma balanceada no está medida | Si una forma no cruza en los tamaños medidos, esa forma va siempre a `big.Rat`; el despacho puede distinguir formas (asimétrica, balanceada) |
| Igualdad exacta de `allocs/op` y `B/op` en el camino chico rechazaría mejoras legítimas (cuadrado, `x/x`, `Pow`) | b (media) | Confirmado por lectura | Regla: no aumentar; igualdad solo en benchmarks aislados del camino de respaldo; los atajos se evalúan antes del umbral |
| 3d.4 no fija cómo se arma el valor de `'` a cada tamaño, si el tamaño es de entrada o de salida, ni el multiplicador | b (media) | Confirmado por lectura; la cota de 2× quedó respaldada en la sonda para `Mul` asimétrico | Construcción fija con `BitLen` verificado, multiplicador `1/1000`, tamaño de entrada, y la cota se confirma con medición antes de exigirla |

### 3j. Registro de la implementación (2026-11-17 a 2026-11-29)

Código y tests de un subagente Sonnet (2026-11-17), interrumpido cuando otra
sesión borró el directorio de esta; la verificación, las mediciones finales,
el README y este registro son de la sesión principal (2026-11-19 y 29).

- **`crossWords = 64` y despacho por forma** (3a.2; evidencia
  [`evidence/019-2026-11-17-crosswords.txt`](evidence/019-2026-11-17-crosswords.txt)):
  con un operando de una palabra la cancelación cruzada gana desde 4 palabras
  si el grande es una fracción, y no gana en ningún tamaño medido si es un
  entero (razón en torno de 1 hasta 4096 palabras); balanceada, gana solo con
  dos fracciones (1.24 a 1.36 en 64 palabras, 1.7 a 2.2 desde 256). 64 es el
  menor tamaño en que la forma que menos gana llega a 1.2 en cada corrida. Las
  formas que no ganan van siempre a `big.Rat`, como pide la resolución de 3i.
- **Desvío de 3a.2: los atajos van sobre el umbral, no antes.** Mismo puntero,
  valores iguales, cero y x/x se evalúan solo si algún operando llega a
  `crossWords`; bajo el umbral `Mul` y `Div` son `big.Rat.Mul` y `Quo` sin más
  comprobación. Evaluarlos antes costaba cerca de 15 % en `Mul` chico y sumaba
  asignaciones (medido por el subagente). Los resultados son los mismos.
- **Desvío de 3d.4:** el cuadrado de valores iguales en punteros distintos
  entra en la cota de 2×; `Pow(999)` en 2^16 bits no tiene columna de `main`
  (no termina en 60 s; la rama tarda 2 a 5 s).
- **Tabla de 3b con un comando del repo:** `tools/costcodes` (API pública,
  servicio nuevo por repetición, cinco repeticiones), agregado a `make cost`;
  corre igual en una copia de `main`.
- **Mutaciones:** K282–K307. K307 (el comparador del dorado acepta un hash
  cambiado) dejaba una variable sin usar y no compilaba; se reescribió y
  muere. K303 y K304 (sin el caso cero) son equivalentes, como preveía 3e.
- **Comentarios:** misspell rechaza el singular de la palabra española para
  el denominador; los comentarios usan `den`, como ya lo hacía `quotient64`.

**Evidencia:**

- Costo y cota de 2×:
  [`evidence/019-2026-11-19-cost.txt`](evidence/019-2026-11-19-cost.txt).
  En 2^18 bits, `Pow` 50× a 64×, `Mul` por `1/1000` 98×, cuadrado de valores
  iguales 72×; mismo puntero 1.13× (es `big.Rat.Mul`); `-self-check` falla la
  cota.
- Tabla de códigos:
  [`evidence/019-2026-11-29-codes.txt`](evidence/019-2026-11-29-codes.txt).
- Benchmarks ABBA (3c):
  [`evidence/019-2026-11-29-bench.txt`](evidence/019-2026-11-29-bench.txt).
  Camino grande: todos mejoran con significancia (−94 % a −99.8 %) salvo
  `MulSelf`, exento. Camino chico: ningún empeoramiento significativo; cuatro
  estimaciones pasaban de 5 % sin significancia (`Small/Mul`, `New`,
  `CanonicalLogScale/1_[pH]` y `7.4_[pH]`, con dispersión de hasta ±163 % por
  carga de otras sesiones) y la repetición con veinte corridas por lado las
  deja en ±3 %, sin significancia. `allocs/op` y `B/op` no suben en ningún
  benchmark del camino chico; bajan en `ConvertSimple`, `Canonical`,
  `IsComparable` y las `Pow`.
- Mutaciones completas:
  [`evidence/019-2026-11-29-mutations.txt`](evidence/019-2026-11-29-mutations.txt),
  todas como se esperaba.
- `make compare-java` sin cambios respecto del informe del 2026-11-03.

### 3k. Code review

Dos Codex sobre copias (cr019a, cr019b); ninguno pudo correr Go (el sandbox
negó crear la caché). Los conteos los verificaron con sondas de Python sobre
el dorado; yo los confirmé leyendo el código y el dorado.

| Ronda | Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|---|
| 1 | El barrido no cumple 3c: ±1000 solo en una de cada 37 variantes y en `'`; ninguna de las unidades pesadas con `[pi]` (`deg`, `Gb`, `Lmb`, `Oe`, `[mu_0]`, `''`, `[pi]`) ni `km±1000`; 3j no lo registra | a, b (media) | **Confirmado** (lectura de `xsCodes` y del dorado: solo 2 códigos con ±1000 de esas unidades). Todas las variantes llevan ±1000; esos códigos van a un barrido aparte (`TestExactSweepHeavyGolden`, `make sweep-heavy`, 3364 líneas, 94 s en la rama y 286 s en `main`) porque en el normal lo llevaban de 6 s a casi un minuto; el normal (16 820 líneas) tarda 8 s. El compañero de cada código sale de un hash del código y no de su posición, para que mover códigos entre barridos no cambie las demás líneas. Los dos dorados se regeneraron en `git archive main`; `xsCheckCoverage` exige claves fijas (`km1000`, `deg1000`, `Gb-1000`…) e igual número de líneas frías y calientes |
| 1 | La caché fría solo en uno de cada 53 códigos (163 de 8619 líneas), y `xsRecord` no guarda la primera llamada (`Canonical(1, code)`), así que el primer resultado de un servicio nuevo no se compara | b (media) | **Confirmado** por lectura. Cada código tiene registro frío (un servicio nuevo) y `xsRecord` guarda primero `Canonical(1, code)`; K308 (sin registros fríos) muere |
| 1 | `Small/MulSelf` +5.5 % sin significancia (p = 0.315) y no se repitió con veinte corridas, como pide 3c | b (media) | **Confirmado** (38.08 / 36.10). Con veinte corridas por lado: +0.7 %, p = 0.66 ([`evidence/019-2026-11-29-bench.txt`](evidence/019-2026-11-29-bench.txt)) |
| 1 | `BenchmarkBig` arma la base de `Pow` con 1/7 de las palabras: mide el tamaño de la salida, no el de la entrada que pide 3c | b (media) | **Confirmado** por lectura de `ops_bench_test.go`. La base tiene ahora el tamaño de la etiqueta; ABBA de 10 por lado: −95.7 % a −99.1 %, p = 0.000 (misma evidencia) |
| 2 | La cobertura de ±1000 no corre en ningún sitio automático: CI no define `UCUM_SWEEP_HEAVY`, `make check` la excluye y las mutaciones solo corren el barrido normal | a (media) | **Confirmado** por lectura de `ci.yml`, el Makefile y `mutations.py`. Job `Heavy sweep` en CI (`make sweep-heavy`, sin `-race`: el barrido normal, con las mismas goroutines, ya corre con él en Test) y `-timeout 30m` en el target |
| 2 | Sin hallazgos; verificó los conteos de los dos dorados contra las claves reconstruidas del XML | b | — |
| 3 | Sin hallazgos de severidad media o mayor; (a) corrió `make sweep-heavy` en su copia (136 s) | a, b | Converge |

### 3l. Corrección tras el CI del PR #119 (2026-12-01 a 2026-12-02)

El CI del PR #119 falló en los dos jobs de Test por `TestExactSweepGolden`: 22
de 16820 líneas distintas del dorado, todas de unidades especiales (`B[W]`,
`B[SPL]`, `[hp'_X]`…). No era la aritmética de la rama: el dorado de main
generado con `GOARCH=amd64` (Rosetta) difería del de arm64 en 2 líneas
(`[hp'_C]`, hot y cold) y la rama en esas mismas 2. Los float64 de las escalas
especiales salen de math trascendente y dependen de la plataforma; todo lo
exacto y los float64 de las demás unidades coincidían. Además, con `-race` el
barrido tardaba 258 s en el runner (Test pasó de 1 min 20 s a 5 min 30 s).

Corrección aprobada por el usuario el 2026-12-02, solo en tests y CI:
- En una unidad especial (la que `CanonicalRat` rechaza con `ErrNotRational`)
  el registro guarda el código y el error de las líneas float, sin los bits.
- Con `-race` el barrido normal corre una muestra fija (FNV-32a del código
  % 16 == 0, hot y cold): 9 s en local. `TestExactSweepSample` prueba la
  muestra sin `-race`.
- `make sweep` corre el barrido normal completo sin `-race` y luego
  `sweep-heavy`; el job de CI pasa a llamarse «Sweep».
- Dorados regenerados con el código de main. El pesado salió idéntico byte a
  byte (sus códigos especiales ya daban error sin líneas float). El normal
  de main generado con `GOARCH=amd64` es idéntico al de arm64.
- Verificado en la rama: barrido normal y pesado nativos y con `GOARCH=amd64`.
- Mutaciones del barrido ([evidencia](evidence/019-2026-12-02-sweep-mutations.txt)):
  K303 y K304 sobreviven (equivalentes), K305-K312 mueren. K309 y K310 marcan
  nada o todo como especial; K311 y K312 rompen la muestra. El runner no tiene
  `-race`, así que «el barrido ignora el filtro» se probó a mano con `-race`
  en una copia: falla («15814 of 1006 lines differ»).

No se abrió otra ronda de code review (las tres ya se usaron): es una
corrección de tests y CI, sin cambio de producción.

## 3. Cambio

> Reescrito para la ronda 3 (2026-11-16). Lo que ya no está en este
> incremento:
> - `Log10Rat` cuadrático (ronda 1, alta 1): cerrado por 021 (#112).
>   `Convert(1, "W.'1000.rad-1000", "B[W]")` tarda hoy 161 ms (3.0 s antes).
> - Entradas de dos códigos que expandían antes de analizar (ronda 1, baja
>   6): cerrado por 022 (#114).
> - `fhir.Decimal.String` cuadrático (ronda 2, alta 1): cerrado por 020 (#108).
> - **Partido** (ronda 2, media 8): la aritmética de `fhir` sobre valores del
>   llamador (`ParseDecimal`, `Add`, `Mul`, `Quo`; ronda 2, baja 10) pasa a
>   un incremento propio, 023, después de este. 019 queda en `decimal`,
>   `engine`, `special` y la API exacta de la raíz.
>
> Medido hoy en `main` (v4.5.2, Go 1.27.2, arm64; sonda en el scratchpad):
> `'1000` 52 ms, ×2 230 ms, ×3 556 ms, ×5 1.8 s, `'1000/'1000.'1000` 134 ms,
> `Gb1000` 52 ms, `CanonicalRat(1, Ym1000×146)` 1.1 s.

### 3.1 Normalización diferida en `decimal`

`Decimal` guarda numerador y denominador (`big.Int`, signo en el numerador,
denominador > 0) sin exigir términos mínimos, más una marca `reduced`.

- `Mul`, `Div` y `Pow` solo multiplican (`Pow` eleva cada uno con `Exp`;
  `Div` y un exponente negativo intercambian y llevan el signo al
  numerador): ningún máximo común divisor. `Add`/`Sub` (solo los usa la
  escala de temperatura, con valores chicos) hacen a·d ± c·b sobre b·d.
- `Sign`, `IsZero` y la comparación (a·d contra c·b) no reducen.
- `Float64` divide sin reducir con un port de `quotToFloat64` de `math/big`
  (un solo redondeo, también en los subnormales; ronda 2, media 6). Las
  salidas `float64` (`Convert`, `Canonical`, `Multiply`, `Divide`, las
  escalas especiales) **no hacen ningún máximo común divisor**.
- `Rat()` reduce (un `SetFrac`) y es la única salida hacia `big.Rat`. La
  marca evita reducir dos veces el mismo valor.
- `IsInt` y `String` miran el valor reducido (ronda 1: `4/2` no es `IsInt`
  sin reducir).
- El caché de definiciones (017) guarda el valor reducido y, en un fallo,
  devuelve esa misma copia reducida (ronda 2, alta 4): el tamaño visto no
  depende del caché.

### 3.2 La aritmética exacta de `engine` y `special` pasa a `decimal`

Ronda 2, alta 2: hoy `exact.go`, `convert.go`, `product.go`, `range.go`,
`engine.go` y `special.go` toman `Value.Rat()` (reducido) y encadenan
`big.Rat.Mul`/`Quo`, cada uno con un máximo común divisor. Cada cadena pasa a
operar sobre `Decimal` y sale una sola vez: a `float64` con `Float64` (sin
reducir) o a `*big.Rat` con `Rat()` (una reducción) en las salidas de la API
exacta (`ConversionFactor`, `ConvertRat`, `CanonicalRat`).

- Sitios: los de `grep -n 'big.Rat' internal/engine internal/special`
  (`convertRatCore`, `CanonicalRat`, `ConversionFactor`, `combine` y
  `mappedRats`, `productResult`, `roundRat`/`linearTimes`, `halfPiOfPi`, los
  handlers de `special`). La lista exacta va en el registro.
- `MulExact` y `roundRat` reciben `Decimal` y redondean una vez con el port
  de `quotToFloat64`.
- **Presupuesto de reducciones:** a lo sumo **una** por llamada pública
  exacta, sobre el resultado final; cero en las salidas `float64`. Se fija
  con un contador interno de `decimal` (paquete `internal`, solo para tests)
  y un test que lo lee en cada entrada pública (ronda 2, media 5).

### 3.3 Tope de tamaño exacto, `ErrValueTooLarge`

- `MaxValueBits = 1 << 19` (524 288). Antes de cada `Mul`, `Div` o `Pow`,
  `decimal` acota el tamaño del resultado por los bits de los operandos
  (bits(a·b) ≤ bits(a)+bits(b); bits(aⁿ) ≤ n·bits(a)), por separado en
  numerador y denominador, y da `ErrValueTooLarge` sin calcular si pasa.
- **Dónde se aplica:** a la expansión de **un** código (su valor canónico)
  y a todo `*big.Rat` del llamador al entrar por la API exacta. El
  cociente de dos lados ya acotados (`src/dst` en `ConversionFactor`,
  `Convert`, `ConvertRat`, `IsComparable`/`combine`) no se vuelve a acotar:
  queda bajo 2·`MaxValueBits` por construcción, y el de `ConvertRat`
  (valor·src/dst) bajo 3·`MaxValueBits`.
- **Por qué 2^19:** el requisito funcional es que toda unidad del XML
  oficial, sola, con exponente ±1000 (el máximo de `MaxExponent`) quepa. El
  máximo medido en la ronda 2 es `YLmb1000` con 306 k bits y `[cml_i]` ±1000
  con 260 k: 2^19 deja 1.7× de margen. Las entradas de dos códigos que en la
  ronda 2 sumaban 601 k (`YLmb1000` → `yLmb1000`) quedan cubiertas porque el
  tope es por lado. 2^20 (lo que proponía (b)) cuadruplica el costo de cada
  reducción final sin cubrir ningún código de una unidad más.
- Determinista: el tamaño no depende del caché ni del orden (ronda 1,
  media 3). Sin opción pública (ronda 1, media 6).
- Los códigos que reducen bien pero pasan del tope sin reducir
  (`'1000/'1000.'1000`, `[pi]1000/[pi]1000.[pi]1000/[pi]1000`) pasan a
  fallar: el README los nombra y §5.1 los afirma (ronda 2, media 7).
- `productCode` puede formar `'2000` (sobre `MaxExponent`) en `Multiply`
  (ronda 2, baja 9): el tope lo acota igual que a un código; un test lo
  afirma.

### 3.4 Carga

`decimal.FromString` acota el literal completo con el mismo tope en bits
antes de calcular: dígitos de la mantisa (cota log2(10)·dígitos) y
exponente (cota log2(10)·|e|). Rechaza la forma `"1/3"` que hoy acepta
`SetString`. Un literal que no cabe es un error de carga que nombra la
unidad o el prefijo. El XML oficial llega a ±30 en el exponente y 74 bytes.

### 3.5 README

La sección de límites explica `MaxValueBits`, qué códigos válidos rechaza
(patológicos: exponentes de cientos sobre unidades con `[pi]`) y por qué
(§19 ■1; el costo cuadrático del máximo común divisor).

## 4. Criterio de salida

- **Tiempo acotado en todas las entradas públicas de la raíz:** una sonda
  con el XML oficial recorre formas de 1024 bytes (`'1000` repetido,
  alternado con cocientes, `Ym1000` ×146, productos de unidades distintas
  con `[pi]`, destinos especiales y logarítmicos como `B[W]`,
  `Multiply`/`Divide`, `ConvertRat` con un `*big.Rat` de `MaxValueBits`
  bits) y ninguna pasa de 1 s en la máquina de referencia. Peor caso
  esperado: una reducción de 3·2^19 bits en `ConvertRat`; se mide antes de
  implementar y, si pasa de 1 s, se reduce el valor del llamador contra el
  factor ya reducido en vez de reducir el producto. La salida va a
  `docs/plans/evidence/`.
- Resultados bajo el tope idénticos a `main`: barrido del XML oficial byte a
  byte (como 018) y `make compare-java`.
- Un XML con `value="1e1000000000"` o con una mantisa enorme: error de carga
  en milisegundos.
- Benchmarks: asignaciones y tiempo iguales o mejores.
- `make check`, `make check-packages`, `make compare-java`, mutaciones
  completas.

## 5. Tests (primero)

1. Los códigos de §1 y de las rondas: el valor esperado por aritmética
   (Python `fractions`) para los que caben, o `ErrValueTooLarge`, incluidos
   `'1000/'1000.'1000` y el de `[pi]` de 3.3.
2. El requisito del tope: toda unidad del XML oficial, sola, con exponente
   +1000 y -1000, en `Canonical`, `CanonicalRat` y como los dos lados de
   `ConversionFactor` (`u1000` → `u1000` con otro prefijo), no da
   `ErrValueTooLarge`.
3. `decimal` contra `big.Rat` en miles de pares al azar y de borde (signos,
   cero, denominador 1, exponentes negativos, `-2/3` a la -1, 2/4 contra
   1/2, operandos asimétricos): mismo `Rat()`, mismo `Float64` (con
   subnormales y el caso 2^-1075·(1+2^-60)), mismo `IsInt`, mismo `String`,
   misma comparación.
4. El tope a un bit del borde, adentro y afuera, en `Mul`, `Div`, `Pow`, el
   valor del llamador y `FromString`; frío y caliente iguales; concurrente
   (`-race`).
5. El presupuesto de reducciones de 3.2 en cada entrada pública.
6. El servicio insensible con los mismos códigos.

## 6. Mutaciones previstas

- `Pow` que no intercambia con exponente negativo, o deja el signo en el
  denominador; `Div` que suma num+num.
- `Rat()` sin reducir; `IsInt` sobre el valor sin reducir; `Float64` con
  `big.Float(53).Quo`.
- El tope sin chequear en `Mul`, `Div`, `Pow`, el valor del llamador o
  `FromString`; con el borde corrido en uno.
- Una cadena de 3.2 que vuelve a `big.Rat` (una reducción de más).
- El caché que devuelve el valor sin reducir en un fallo.
- Mutaciones completas.

## 7. Fuera de alcance

- 023: `fhir` sobre valores del llamador.
- La base coprima de los valores del XML (ronda 1): alternativa si el tope
  no basta.
- El mensaje `invalid UCUM code "<operando>"` de `combine` (018 §10).
- Los pendientes del punto de reanudación (021 §7, 022 §7, 020 §7).

## 8. Dependencias

Ninguna. El port de `quotToFloat64` viene de la biblioteca estándar
(licencia BSD, la misma del repo de Go) y cita su origen.

## 9. Versión

`feat:` → 4.6.0: un sentinel y una constante nuevos (`ErrValueTooLarge`,
`MaxValueBits`), y códigos válidos pero patológicos que pasan a dar error.

## 10. Ronda adversarial del plan

### Ronda 1 (2026-11-06), sobre el presupuesto de trabajo

Dos Opus sobre copias, con sondas en el XML oficial (pl019a/probe,
pl019b/cmd/probe019).

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| `Log10Rat` (`stripTens`, un `QuoRem` por 10 por cada diez final) es cuadrático y está fuera del presupuesto: `Convert(1, "W.'1000.rad-1000", "B[W]")`, 16 bytes y resultado finito, tarda 1.2 s según (b) y 3.0 s en mi medición en `main`; 32 bytes, 4.1 s | b (alta) | **Confirmado** |
| Los productos se cobran lineales: `Ym1000` ×146 (1021 bytes) no hace ningún máximo común divisor y tarda 2.1 s (`Canonical`) y 2.5 s (`CanonicalRat`), 11.6 M bits | a (alta) | **Confirmado** por el perfil de (a): 60 % `basicMul`, sin `lehmerGCD` |
| Hay aritmética de `big.Rat` fuera de `decimal` sin cobrar (`exact.go`, `convert.go`, `range.go`, `special.go`, `fhir/decimal.go`, el `*big.Rat` del llamador): un `Mul` entre valores bajo el presupuesto tarda 4.1 s, un `Quo` 1.7 s | a, b (alta) | Confirmado por la lista de sitios |
| Hay un diseño más simple: normalización diferida (construir `'^4000` sin máximos comunes divisores tarda 6.4 ms; un `SetFrac` final, 594 ms) más un tope de tamaño exacto calculado antes de multiplicar; o una base coprima de los numeradores del XML calculada al cargar | b (alta) | A decidir con el usuario |
| El resultado depende del caché y de los reintentos con un XML propio (`X.Y` falla en frío y funciona tras `X`) | a (media) | Desaparece con un tope de tamaño: el tamaño no depende de la historia |
| `MaxValueWork` y `WithMaxValueWork` atan la API a un modelo de costo; calibrar «1 s en la máquina de referencia» depende de la máquina | b (media) | Aceptado: el límite se fija en bits por un requisito funcional; sin opción hasta que alguien la pida |
| Los tests de §5.1 no detectan una operación sin cobrar | b (media) | Aceptado: una sonda con límite de reloj holgado (5×) sobre todas las entradas públicas, más una mutación por sitio |
| El tope de `FromString` no basta: `SetString` acepta `"1/3"` y la mantisa no tiene tope | b (media) | Aceptado: acotar el literal entero |
| Armar el `Rat` con `Num()`/`Denom()`: en un `Rat` cero, `Denom()` no es referencia (3 y 7 dan `3/1`); el signo queda en el denominador (`3/-2`); y un valor no reducido rompe `IsInt` | a (media) | Aceptado: `SetFrac` con el signo en el numerador, o un tipo propio |
| `ConversionFactor` expande `from` antes de analizar `to` (185-898 ms antes de un error de sintaxis) | b (baja) | Aceptado: analizar los dos códigos primero |
| El atajo de `float64` solo es exacto con cotas conservadoras (a−b−1 ≥ 2098; a−b+1 ≤ −2099) y sin entradas no finitas ni cero; no ayuda hacia `B[W]` | a, b (baja) | Aceptado si el atajo sigue en el plan |

### Ronda 2 (2026-11-06), sobre el tope de tamaño

(a) prototipó el §3 (normalización diferida, tope de 2^19 antes de cada
`Mul`, `Div` y `Pow`, caché con valores reducidos): los tests existentes
pasan sin cambios y, bajo el tope, todos los caminos públicos que probó
quedan bajo 300 ms salvo los de la tabla.

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| `fhir.Decimal.String` (`decimalExponent`) da un paso con máximo común divisor por cada dígito decimal: `ConvertDecimal(1.5, "'300", "rad300").String()` 6.1 s en `main`; `ParseDecimal("1.0e300000").String()` 31 s sin UCUM de por medio | a (alta) | Defecto propio, independiente del tope: **incremento aparte** |
| La cláusula «o reciben un valor ya bajo el tope» deja abierta la alta 3 de la ronda 1: un `Mul` de dos valores reducidos de unos 500 k bits tarda 418-552 ms, un `Quo` 497-644 ms, y `exact.go`, `convert.go`, `range.go` y `special.go` encadenan varios; hay 145 sitios de `big.Rat` fuera de `decimal` | b (alta) | Pendiente |
| El tope no tiene número: `[cml_i]` ±1000 llega a 260 k bits, `YLmb1000` a 306 k, y las entradas de dos códigos suman los dos lados (`[cml_i]1000` → `[cml_i]1000`, 487 k; `YLmb1000` → `yLmb1000`, 601 k) | a (media), b (alta) | Pendiente: (a) propone 2^19, (b) 2^20 |
| En un fallo del caché, devolver el valor sin reducir y guardar el reducido hace que el tamaño visto cambie entre frío y caliente (164 de 582 códigos `unidad±1000`) | a (alta) | Aceptado: devolver también la copia reducida (0 de 582 difieren) |
| A 2^20 una llamada con 2-3 reducciones ya ronda 1 s; `Convert(W.'1000.rad-1000 → B[W])` hace 9 `Rat()` | a, b (media) | Pendiente: reducir a lo sumo una vez por valor y llamada, con una marca de «reducido», y contarlas en un test |
| `Float64` sin reducir con `big.Float(53).Quo` redondea dos veces en los subnormales (2^-1075·(1+2^-60) da 0 en vez de 5e-324) | a (media) | Aceptado: portar `quotToFloat64`; casos subnormales en §5.3 |
| Códigos que reducen bien pasan a fallar: `'1000/'1000.'1000`, `[pi]1000/[pi]1000.[pi]1000/[pi]1000` (en `main`, milisegundos) | a, b (media) | Aceptado: el README los nombra y §5.1 los afirma |
| El alcance es demasiado grande para un incremento | b (media) | Pendiente: partir |
| Mutaciones que sobreviven sin operandos asimétricos (`Div` que suma num+num) ni casos 2/4 contra 1/2; `productCode` puede dar `'2000`, sobre `MaxExponent` | b (baja) | Aceptado |
| `fhir` `Mul`/`Quo`/`Add` sobre valores del llamador sin cota | a (baja) | Pendiente |

Tras dos rondas sin converger, se consulta al usuario (queda una ronda).

### Ronda 3 (2026-11-16), sobre el §3 reescrito

Dos Codex sobre copias (pl019r3a, pl019r3b). (b) no pudo compilar Go en su
sandbox y razonó con sondas en Python sobre el XML; (a) falló en la primera
corrida y se relanzó, con sondas en Go
(`pl019r3a/.cache/review019/evidence.txt`). Mis mediciones (Go 1.27.2,
arm64): `SetFrac` de dos números al azar de 2^19 bits 128 ms, 2^20 517 ms,
3·2^19 1.155 s.

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| El presupuesto de reducciones se contradice: en frío, expandir `'` normaliza las entradas del caché (`[pi].rad/360`, `deg/60`) antes de la salida, y en las salidas `float64` | b (alta) | Confirmado por lectura del §3.1 (el caché guarda valores reducidos) |
| La cota de tamaño no cubre la aritmética de las escalas especiales: un valor del llamador de 2^19 bits más `273.15` pasa del tope por lado; con un XML propio, `CanonicalRat(v, qCel)` llega a 1.57 M bits | b (alta) | Confirmado en aritmética; sin reproducir por la API |
| El requisito de 1 s no se cumple: la reducción de 3·2^19 bits de `ConvertRat` tarda 1.155 s; la alternativa del §4 hace más de una reducción, contra el §3.2 | b (alta) | **Confirmado** por mi medición |
| `essence.go:147` cambia un valor de unidad inválido por `1` en silencio: acotar `FromString` no da el error de carga prometido | b (media) | **Confirmado** por lectura; defecto propio previo al plan |
| `big.Rat.SetString` acepta `1p9999999` (10 M bits), `0x10`, `1_000` y `1/3`: rechazar solo `/` no basta | b (media) | **Confirmado** por sonda: hace falta una gramática decimal estricta |
| Las cadenas alternadas de `'1000` se rechazan en el tercer término; `'1000/'1000` (igual a 1) ocupa 437 k bits por lado | b (media) | Confirmado en aritmética; esperado por el diseño, a fijar en tests |
| La vía logarítmica depende de la representación: `Convert(1, "2.W/(25.10*310)", "B[W]")` da -311.09691001300803 en `main` y -311.09691001300808 con el factor sin reducir en `Log10Rat` (un ulp) | a (media) | Confirmado por sonda de (a) |
| La cota previa de bits rechaza según la agrupación: `2.10*2.B` y `(2.10*2).(B)` dan el mismo entero de 524 288 bits en `main`; la cota rechaza el primero (estima 524 289) | a (media) | Confirmado por sonda de (a) |
| La promesa de cero reducciones choca con `IsInt` (lo usa `integerExponent` en `Convert(·, "nB", "B")`) y con `productUnit.compose` (`Multiply` de `2/3` por `3/4` da `1/2`) | a (media) | Confirmado por sonda de (a) |

Tras tres rondas sin converger, se detiene el incremento y se consulta al
usuario (NUCLEO §10; sin cuarta ronda).

**Decisión del usuario (2026-11-16).** Se achica 019: solo el arreglo de
algoritmo que da los mismos resultados (`Pow` sin máximo común divisor,
`Mul` con cancelación cruzada; §2) y el costo sin cota documentado como
límite conocido en el README. El tope de tamaño queda para un rediseño que
responda los hallazgos de la ronda 3. Antes, un incremento aparte (023)
corrige los dos defectos de carga: el valor inválido que pasa a `1` y la
gramática de `FromString`. La aritmética de `fhir` sobre valores del
llamador queda pendiente, sin número.

