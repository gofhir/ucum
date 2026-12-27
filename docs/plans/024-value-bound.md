# 024 — una cota al tamaño de los valores exactos

**Estado:** paso 3 del plan achicado (§0, 2026-12-07). La ronda 3 del plan
completo no convergió (§10); el usuario eligió el 2026-12-07 achicarlo: un
tope propio y chico para el valor del llamador. §0 manda sobre §1-§9 donde
difieren; §1-§9 quedan como diseño de base.

## 0. Plan achicado (2026-12-07)

Decisión del usuario tras la ronda 3: el valor que pasa quien llama tiene un
tope propio, separado de la cota de los códigos, y entran el despacho por
razón de tamaños y las correcciones de (b) de la ronda 3. Lo demás de §3
sigue igual. Medido con un prototipo en la copia de la sonda
([evidencia](evidence/024-2026-12-07-probe.txt), sección «Plan achicado»).

### 0a. Cambios respecto de §3

1. **Dos topes.** `MaxValueBits = 1 << 20` es la cota de un código (§3.1,
   sin cambios). `MaxInputBits = 1 << 14` (16 384 bits, unos 4 900 dígitos
   decimales) es el tamaño máximo de un `*big.Rat` que entra por la API
   exacta (`ConvertRat`, `CanonicalRat`) y, por ellas, por `fhir`. Reemplaza
   la cota compartida de la ronda 2: el valor ya no suma a la cota del código.
   Motivo (ronda 3, alta): reducir un entero grande del llamador contra un
   destino cerca del tope no lo acota la cancelación cruzada (2^18 bits:
   2.5 s; 2^20 contra un destino entero: 6.4 s). Con 2^14 y el despacho de
   0a.2, el peor medido es 30 ms hasta 2^16 bits (con el despacho por razón: 59 ms y 441 ms). Se elige 2^14 por el
   margen; un `float64` necesita a lo sumo unos 2 100 bits.
2. **Despacho: en cruz salvo dos enteros** (ronda 1 del plan achicado, alta;
   reemplaza el despacho por razón de tamaños de la ronda 3). `useCross`
   queda en «el mayor ocupa al menos `crossWords` palabras y no son dos
   enteros». Con la razón 16, un `Multiply` aceptado del XML oficial
   (códigos de 1 005 y 168 bytes, cotas 1 048 232 y 1 048 566, compuesto
   2 096 794; un entero de 14 304 palabras por una fracción de 7 944,
   razón 0.56) tardaba 1.20-1.25 s en `big.Rat`; en cruz, 0.45-0.65 s (en la misma corrida, con la máquina cargada: 1.45-1.76 s contra 0.49-0.61 s). Un
   entero por una fracción en cruz hace un solo MCD entre el entero y el
   den, más chico que el del producto completo que normaliza `big.Rat`; en
   `BenchmarkMulSize` (64 a 2 048 palabras) la vía cruzada pierde a lo sumo
   unos µs (entero grande por una fracción de una palabra: 3.5 → 5.4 µs) y
   gana hasta 500 veces. Cambia cuatro filas de `TestUseCrossTable` de 019
   (entero por `1/1000` y entero por fracción balanceados: ahora en cruz).
   Medido con el prototipo (máquina cargada): la cadena `.mol/mol` de 191
   bytes, 5.2 s → 358-370 ms; la de 984 bytes, 398-450 ms; `Convert` a
   `[pH]`, 421 ms; un valor del llamador de hasta 2^16 bits, 30 ms como
   máximo.
3. **`fhir.Compare` no depende del orden** (ronda 3, media): las dos
   cantidades se validan contra `MaxInputBits` antes de elegir el camino
   (exacto o alternativo); un test con los operandos en los dos órdenes.
4. **`New` con un `[pi]` sobre la cota falla** (ronda 3, media):
   `halfPiOfPi` deja de tragarse `ErrValueTooLarge` y `New` lo devuelve. Es
   la única definición que `New` expande; el README dice que es la excepción
   a «una definición rota se detecta al canonicalizar». Los demás errores de
   `halfPiOfPi` siguen como hoy.
5. **Tests de temperatura** (ronda 3, baja): con el tope propio del valor,
   §5.9 usa valores de `MaxInputBits` bits, con y sin prefijo.
6. **Dónde se chequea el valor del llamador** (ronda 1 del plan achicado,
   media): en cada entrada, justo después del chequeo de `nil` y antes de
   todo código: `ConvertRat`, `CanonicalRat` y, en `fhir`, `ConvertDecimal`,
   `CanonicalKey` y `Compare` (las dos cantidades, antes de `validatePair`).
   En `fhir`, el orden es `checkSystems`, `checkFinite`, el tope del valor y
   después los códigos (ronda 3, media: los dos chequeos viejos son de la
   cantidad, baratos, y siguen ganando).
   Es barato (dos `BitLen`), no depende del orden de los operandos y no deja
   que `ErrNotRational` lo salte: hoy `CanonicalKey` de un valor de 16 385
   bits en `[pH]` cae al camino `float64` y da 6.02214076e26. Solo cambia la
   precedencia de entradas que ya pasan del tope (todas cambian de resultado
   igual): un valor de 16 385 bits en `1` contra `m/0` da `ErrValueTooLarge`
   en vez de `ErrDivisionByZero`. Error: como `ErrNilValue`, que tampoco
   tiene un código que citar: con el nombre de la función
   (`ucum: ConvertRat: %w`), sin `ConversionError` ni `ValidationError`.
7. **Los bordes se distinguen** (ronda 1, media): §5.3 deja de probar «el
   valor sumado a la cota del código». En su lugar: 2^16382 (16 384 bits)
   pasa y 2^16383 (16 385) da `ErrValueTooLarge` en `ConvertRat`,
   `CanonicalRat` y cada función de `fhir`; y un valor de `MaxInputBits` bits
   con un código cuya cota sumada pase de `MaxValueBits` convierte. Un valor
   sobre los dos topes no distingue cuál se chequea. §5.10 usa estos mismos
   valores. También fracciones (ronda 3, media): `1/2^16383` (16 385 bits) y
   `(2^8192+1)/2^8192` (16 386) dan el tope; `2^8191/(2^8192-1)` (16 384)
   pasa.
8. **El despacho, en la tabla** (ronda 1, baja; la razón ya no existe por
   0a.2): `TestUseCrossTable` con un entero y una fracción en los dos órdenes,
   balanceados y asimétricos, en `crossWords-1` y `crossWords`, y dos enteros
   (nunca en cruz); mutaciones que vuelven al despacho de 019 y que cruzan
   dos enteros.
9. **La precedencia, en los tests** (ronda 2 del plan achicado, media):
   un valor de 16 385 bits con un código inválido (`m/`), con `m/0` y con
   `[pH]` da `ErrValueTooLarge` en `ConvertRat`, `CanonicalRat`,
   `CanonicalKey` y `ConvertDecimal`; `Compare` con el valor grande en el
   segundo operando y un código inválido en el primero, y al revés, también.
   Mutaciones: el chequeo después de los códigos y de `ErrNotRational`
   («tarde»), `Compare` que chequea antes solo el primer operando, el chequeo
   solo de enteros (`IsInt()`), el tamaño como máximo de las partes más uno, y
   el tope antes de `checkSystems`/`checkFinite` (con un sistema ajeno y con
   NaN junto a un valor grande gana el error de hoy). El README
   y la documentación de cada función dicen que ese error no viene en un
   `ConversionError` ni un `ValidationError` (`errors.As` no lo encuentra),
   como `ErrNilValue`.

### 0b. Lo que queda igual

§3.1 (la cota del código, el chequeo por átomo, los ciclos), §3.2 salvo el
valor del llamador (el compuesto de `Multiply` contra 2·`MaxValueBits`, la
suma de las escalas especiales, el orden de los errores, `fhir`), §3.3 (las
funciones con alias), §3.4, §4 (criterio de 1 s), §5 a §9. El orden de los errores de §3.2 vale para los códigos; el valor del llamador va antes (0a.6). En §4 y §5, «un
valor de `MaxValueBits` bits» del llamador pasa a ser de `MaxInputBits`
bits, y «la cota del lado» a «`MaxInputBits`».

### 0c. Versión

`feat:` → 4.6.0 (el despacho es `perf:` interno): dos constantes (`MaxValueBits`, `MaxInputBits`) y un
sentinel (`ErrValueTooLarge`).

### 0d. Revisión del plan achicado

Ronda 1 (2026-12-07, dos Codex: (a) rendimiento, (b) contrato). Cada
hallazgo se verificó con la sonda del revisor en `.cache/pl024b`
(`probe024n1_test.go`, `internal/decimal/probe024n1_test.go`).

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | media | La precedencia del chequeo del valor es ambigua: antes de los códigos cambia `m/0` (división por cero → tope); después del mapeo, `ErrNotRational` lo salta (`[pH]`, 16 385 bits, clave 6.02214076e26 por `float64`) | Aceptado: 0a.6, el valor se chequea primero, tras `nil` |
| (b) | media | §5.3 sigue probando la cota compartida que 0a.1 quitó; un valor sobre los dos topes no distingue `MaxInputBits` de `MaxValueBits` | Aceptado: 0a.7 |
| (b) | baja | Sin test ni mutación del borde de la razón (15/16/17 palabras contra 256) | Aceptado; con 0a.2 la razón desaparece y el test pasa a la tabla del despacho nuevo (0a.8) |
| (b) | — | Sin revisar en su informe: `fhir` desde decimal o `float64`, nombres y semver, `[pi]` | Verificado aparte: `ConvertDecimal` de `1e5000` (16 611 bits) convierte hoy y pasa a dar el tope por `ConvertRat`; un `float64` no pasa de unos 2 100 bits |
| (a) | alta | `Multiply` aceptado del XML oficial en 1.20-1.25 s: entero por fracción con razón 0.56 cae en `big.Rat` (`.cache/pl024a/review024narrow_repro_test.go`, reproducido: 1.22 s) | Aceptado: 0a.2, en cruz salvo dos enteros (0.45-0.65 s) |

Ronda 2 (2026-12-07; los dos Codex cortados por el límite de uso, retomados
para el informe final).

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (a) | media | `Multiply` de `'500.''500.deg500.gon500.[pi]300` por sí mismo (fracciones de ~490 000 bits) en 1.3-6.5 s | El plan ya lo cubre: el 70 % del tiempo es `big.Rat.Mul` en `combine` (`convert.go`), que §3.3 lista y el prototipo no había reemplazado; reemplazado, 0.59-0.84 s con la máquina en carga 23 |
| (b) | media | Dos mutaciones sobreviven a los tests de 0a.7 y del orden de `Compare` con códigos válidos: el chequeo «tarde» (después de los códigos y de `ErrNotRational`: `[pH]` da `ErrNotRational`, `m/` el error de sintaxis) y `Compare` que chequea antes solo el primer operando (inválido primero, grande segundo: error de sintaxis). Reconstruido de `.cache/pl024d/.review024r2/` (`compare-a.txt`, `late.txt`) | Aceptado: 0a.9 |
| (b) | baja | Con 0a.6, `errors.As(err, &ConversionError)` no encuentra el tope del valor | Aceptado como documentación (0a.9); es el contrato de `ErrNilValue` |
| (b) | — | Sin hallazgo (sonda del revisor, no repetida): las llamadas de `fhir` son las tres del plan; `nil` y cero como hoy; 16 384 bits con un código de cota 1 048 342 convierte; `[pi]` propaga el tope; la tabla del despacho pasa en 63, 64 y 65 palabras | — |
| (a) | media | De sus registros (el informe final no llegó: el reintento tras el límite quedó trabado): `Multiply` de un código por sí mismo, `[pi]20`×121 (848 bytes) 1.62 s y `'12.''12.deg12.gon12`×47 (1 005 bytes) 1.83 s | Mismo origen que el anterior (`combine`); con él corregido, peor 773 ms (`TestRepro024I`, evidencia) |
| (a) | baja | `review024r2-cross.log`: entero entre fracción chica a 2^20 bits, 48 µs en `big.Rat` contra 830 µs en cruz | Rechazado: menos de 1 ms en tiempo absoluto; no mueve el criterio de §4 |

La ronda 2 no converge: deja una media aceptada de (b) (0a.9, tests). La
ronda 3, la última, revisa 0a.9 y el prototipo con todos los sitios de §3.3.
Antes de la ronda 3, el prototipo reemplaza los 34 sitios de §3.3: el peor
caso medido baja a 428 ms (`angle12` en `Multiply`; [evidencia](evidence/024-2026-12-07-probe.txt)).

Ronda 3 (2026-12-09, la última; prototipo completo, copias `.cache/pl024e` y
`.cache/pl024f`).

| Revisor | Severidad | Hallazgo | Resolución |
|---|---|---|---|
| (b) | media | Ningún test fija una fracción sobre el tope: un chequeo que solo mira enteros (`IsInt()`) pasa los 52 casos del plan; `1/2^16383` (16 385 bits) y `(2^8192+1)/2^8192` (16 386) convierten en las cinco funciones. La mutación `max(bits num, bits den)+1` también sobrevive. Reproducido (`.review024r3/prototype.py only-integers`: 12 fallos solo en los casos nuevos) | Aceptado: 0a.7 y 0a.9 |
| (b) | media | En `fhir`, el orden del chequeo frente a `checkSystems` y `checkFinite` no está escrito: ponerlo antes pasa toda la suite y cambia `ErrNotUCUMSystem` y `ErrNotFinite` por el tope | Aceptado: 0a.6 y 0a.9 |
| (a) | — | Sin hallazgos (`.cache/pl024e/review024r3-report.md`): 1 158 `Multiply`/`Divide` con cota, peor 741 ms (termina en `ErrOutOfRange`); `Divide` público de 988/19 bytes, 559-693 ms; 552 `ConvertRat` con valores de 16 384 bits, peor 348 ms; 104 380 resultados públicos y 2 780 casos con alias iguales a `big.Rat` | — |

La ronda 3 no converge por las dos medias de (b), que solo agregan tests y
fijan un orden; se para aquí y decide el usuario (no hay cuarta ronda).
El usuario aprobó el plan con las dos correcciones (2026-12-09).

**Durante la implementación (2026-12-09).** La cota estática no ve las
cancelaciones: `[e_i] = 2·[e_{i+1}]/[e_{i+1}]` (017) vale 2 en cada nivel y
su cota crece como 2^n; la cadena de 018 que lleva el exponente canónico a
2^62 tiene cota mayor que 2^62. Fallan `dag_test.go` y los de exponente de
018 (raíz y `fhir`). El usuario eligió aceptarlo (2026-12-10): los de 018
esperan `ErrValueTooLarge` (sigue siendo error, y antes de expandir); los de
017 bajan n a ~16 y uno nuevo con n = 200 exige el rechazo rápido (la cota
memoizada es lineal); `ErrExponentTooLarge` queda como defensa; el README
dice que un XML propio con cancelaciones profundas se rechaza. El XML
oficial no cambia (§5.1).


## 1. Problema

El costo exacto de un código válido no tiene cota (README, «Known
limitations»; 019 §3). Con el XML oficial, en v4.5.4: `'1000` 22 ms,
`'1000` ×5 0.68 s. `MaxCodeLength` admite `'1000` unas 170 veces: horas de
cálculo y gigabytes. Un `*big.Rat` enorme del llamador en la API exacta cuesta
cuadrático en su tamaño.

El primer plan con tope (019 §3.1-§3.5) no convergió en tres rondas. Sus
hallazgos de la ronda 3 (019 §10) son el punto de partida de este:

| # | Hallazgo de 019, ronda 3 | Cómo lo responde 024 |
|---|---|---|
| 1 | El presupuesto de reducciones se contradice con el caché y las salidas `float64` | No hay normalización diferida ni presupuesto de reducciones: los valores siguen siempre reducidos (§3) |
| 2 | La cota no cubre la aritmética de las escalas especiales (valor del llamador más `273.15`; `qCel` de un XML propio) | La cota de una unidad especial suma su referencia; el valor del llamador tiene su propio tope (§3.2) |
| 3 | La reducción de 3·2^19 bits de `ConvertRat` pasa de 1 s | `ConvertRat` usa la cancelación cruzada de 019 (§3.3): 188 ms con un valor de 2^20 bits |
| 4, 5 | El valor inválido que pasa a `1`; la gramática de `FromString` | Cerrados por 023 |
| 6 | Las cadenas alternadas se rechazan | Se rechazan por la cota total del código, esperado y en tests (§5) |
| 7 | La vía logarítmica depende de la representación | La representación no cambia: mismos valores reducidos |
| 8 | La cota previa rechaza según la agrupación (`2.10*2.B` contra `(2.10*2).(B)`) | La cota es una suma sobre los símbolos del código: no depende de la agrupación |
| 9 | Cero reducciones choca con `IsInt` y `compose` | No aplica: no hay presupuesto de reducciones |

## 2. Revisión previa

- **`gofhir/server` (congelado):** usa `gofhir/ucum/v4` v4.2.0; nada que
  tomar (019 §2).
- **Otras implementaciones:** Ucum-java no es exacto y tarda minutos en
  `'1000` (019 §2); ucum-lhc trabaja en `float64`. No hay referencia para el
  costo.
- **Especificación:** UCUM no fija aritmética exacta ni un tamaño de número;
  un límite de implementación documentado es legítimo, como `MaxCodeLength`,
  `MaxNestingDepth` y `MaxExponent` (019 §2).
- **Una cota estática basta y es ajustada** (sonda en una copia de main,
  [evidencia](evidence/024-2026-12-07-probe.txt)). La cota de un código es la
  suma, sobre sus símbolos, de |exponente|·(tamaño del prefijo + cota del
  átomo), más el tamaño de los factores numéricos; la cota de un átomo
  definido es el tamaño de su valor numérico más la cota de su definición. En
  el árbol del analizador (`internal/expr/ast.go`) el exponente solo va en un
  `Symbol`; un `Term` entre paréntesis no lo lleva: la suma acota todo valor intermedio de la expansión, porque
  bits(a·b) ≤ bits(a)+bits(b) y bits(aⁿ) ≤ |n|·bits(a) con el tamaño
  bits(num)+bits(den), y reducir solo achica. Medido en las 926 formas
  «unidad oficial sola, con prefijo vacío, `Y` o `y` y exponente ±1000», con
  la fórmula de §3.1 (ronda 1: átomos base y prefijos de 2 bits): cota máxima
  619 000 bits (`y[mu_0]±1000`, real 517 873), real máximo 519 873
  (`YLmb1000`); ninguna forma con el real sobre la cota. La peor razón con
  más de 10 k bits es 8.9× (`Y[k]-1000`, 240 000 contra 27 041).
- **Con la cota total, las cadenas alternadas dejan de ser el peor caso.**
  019 §2 descartó un tope por intermedio porque `'1000./'1000.'1000./…`
  mantiene cada intermedio bajo el tope y paga una reducción grande por
  término. Con una cota sobre la suma, el código entero cabe en el tope: con
  2^20 bits, el peor código medido (una cadena `'20./'-20…` de 523 bytes)
  tarda 95 ms en `Canonical` y 207 ms en `CanonicalRat`; `Ym1000` ×146
  (1.08 s hoy) suma 11.6 M bits y se rechaza.
- **`ConvertRat` es el peor caso que queda, y por la aritmética de
  `engine`.** `convertRatCore` multiplica y divide con `big.Rat` (sin la
  cancelación cruzada de 019): con un valor del llamador de 2^20 bits,
  `'1000.'1000` → `''1000.''1000` tarda 991 ms. Con `mulInto`/`divInto` de
  `decimal` en esas dos operaciones, 183 ms; el peor de los medidos, 188 ms.
  Un racional reducido es único: el resultado es el mismo.

**Tomar, mejorar, descartar:** se toma la cancelación cruzada de 019 para la
aritmética de la API exacta; se descarta la normalización diferida y el
presupuesto de reducciones del plan con tope; se agrega una cota estática
calculada sobre el árbol del código antes de expandirlo.

## 3. Cambio

### 3.1 La cota de un código

- `MaxValueBits = 1 << 20` (1 048 576), exportada en la raíz como las demás
  (`ucumerr.MaxValueBits`), y el sentinel `ErrValueTooLarge`.
- Tamaño de un racional: `bits(num) + bits(den)` (1 cuenta 2 bits).
- Cota de un término (función nueva de `engine`, sobre el `*expr.Term` ya
  analizado, sin aritmética): suma de las cotas de sus componentes. Factor
  numérico: su tamaño. Símbolo: max(|exponente|, 1)·(tamaño del prefijo +
  cota del átomo); el exponente 0 cuenta como 1 porque la definición se
  expande antes de elevar (ronda 1, alta). Paréntesis: la cota del término de
  adentro. Suma saturada en `int64`.
- Cota de un átomo: unidad base o arbitraria, 2. Definida: tamaño de su valor
  numérico más la cota de su definición. Especial: la cota de su referencia
  (`Function.Reference()` o la unidad nativa del handler, la que use
  `canonicalizeSymbol`). La cota memoizada de un átomo no lleva prefijo: el
  prefijo (α en una escala especial) es del símbolo y se suma en la fórmula
  del símbolo, así que `Cel` y `qCel` comparten la cota del átomo sin que
  dependa del caché (ronda 2, media).
- La cota de cada átomo se memoiza por servicio (`sync.Map`, como
  `defCanonical`; claves del XML, no del llamador). Se calcula a demanda, no
  en `New`: una definición rota de un XML propio se sigue detectando al
  canonicalizar (README).
- **Toda expansión pasa por la cota** (ronda 1, altas): antes de expandir un
  átomo definido, en `canonicalizeSymbol`, su cota tiene que caber en
  `MaxValueBits`, o `ErrValueTooLarge`. Así la cubren el código del
  llamador, las definiciones y `New` (que expande `[pi]` en `halfPiOfPi` por
  `canonicalOfDefinition`): un XML propio con un `[pi]` sobre la cota falla
  al cargar.
- **Ciclos:** el cálculo de la cota marca el átomo en curso y detecta él
  mismo un ciclo o una profundidad mayor que `maxDepth`, con el mismo
  `cycleError`, antes de comparar con el tope. El error no depende del orden
  de los términos (`[c] = [b].[c]` y `[c] = [c].[b]` dan el ciclo sin
  expandir `[b]`).
- Determinista: no depende del caché, del orden ni de los hilos.
- **Por qué 2^20:** requisito funcional, toda unidad del XML oficial sola con
  exponente ±1000 y prefijo cabe: cota máxima 567 000, 1.85× de margen. 2^19
  (524 288) no alcanza para `y[mu_0]1000`.

### 3.2 Dónde se aplica

- Todo código del llamador, antes de expandirlo: en el punto común de
  `getCanonical`/`canonicalOf`, para `Canonical`, `CanonicalRat`, `Convert`,
  `ConvertRat`, `ConversionFactor`, `IsComparable`, `Multiply`, `Divide` y
  los demás caminos que expanden (la lista exacta va en el registro). Con dos
  códigos, cada lado por separado (requisito: `YLmb1000` → `yLmb1000`).
- `Multiply`/`Divide`: la cota de cada operando, y la del código compuesto
  que arma `productResult` contra 2·`MaxValueBits` (no `MaxValueBits`). El
  compuesto no queda acotado por construcción (ronda 2, alta): al juntar un
  átomo se queda con el prefijo menor y le aplica la suma de los exponentes,
  así que `0 m999` × `0 qm` con un prefijo propio `q = 10^-20000` arma
  `qm1000`, de 66 M bits, en 2 s (con el XML oficial, sin medir: la
  herramienta de §4 incluye una cadena de átomos métricos sin prefijo por la
  misma cadena con `y`). El
  doble deja pasar lo que acotar al tope cambiaría (ronda 1, media:
  `'1000.''1000` × `deg1000.gon1000`, compuesto de 1 839 000, da 1 como hoy);
  sobre el doble, `ErrValueTooLarge`. Su tiempo entra en el criterio de §4.
- El `*big.Rat` del llamador en la API exacta (`ConvertRat`,
  `CanonicalRat`) cuenta en la cota de su lado (ronda 2, alta): tamaño del
  valor + cota del código de origen ≤ `MaxValueBits`, o `ErrValueTooLarge`.
  Con un tope aparte para el valor, un entero de 2^20 bits de
  `1.[pi]1000.[pi]1000.[pi]440` a `1.Ybit1000`×12 tardaba 1.95-2.1 s (la
  cancelación cruzada no se usa con un entero); con la cota compartida, el
  peor medido es 667 ms ([evidencia](evidence/024-2026-12-07-probe.txt)).
- Las escalas especiales (ronda 1, media): el desplazamiento de `Cel`,
  `degF` y `degRe` vive en el handler (`special.go`), no en la referencia, y
  una suma hace crecer numerador y denominador: tamaño(x+y) ≤
  2·(tamaño(x)+tamaño(y))+1. El handler multiplica antes por α (el prefijo;
  ronda 2, media: `qCel` con `q = 1e-9999` y un valor de 2^20 bits da
  2 163 589 bits). Con el valor del llamador dentro de la cota de su lado, el mapeo
  queda bajo 2·(`MaxValueBits`+tamaño(α)+tamaño(constante))+1, con α ya
  acotado por la cota del símbolo; no se acota aparte, y su tiempo entra en
  el criterio de §4 con valores que llenan la cota en `Cel`, `degF` y
  `degRe`, con y sin prefijo.
- `fhir`: su aritmética propia sobre valores del llamador queda fuera
  (pendiente propio), pero las funciones que pasan por la API exacta heredan
  el tope del valor (rondas 1 y 2, medias): `ConvertDecimal` (`ConvertRat`),
  `Compare` y `CanonicalKey` (`CanonicalRat`); la lista exacta sale de
  `grep` en `fhir/` y va en el registro. Un valor que con el código pasa del
  tope, y que hoy convierte, compara o da clave, pasa a dar
  `ErrValueTooLarge`.
  Se documenta en el README y en cada función, con un test por función.
- **Qué entradas acotan y en qué orden** (ronda 2, media): `Validate` y
  `Analyze` no expanden valores y no acotan (`Ym1000` ×146 sigue validando).
  En las que expanden, el orden es: sintaxis y códigos; las condiciones que ya
  se comprueban antes de expandir (p. ej. `ErrNotLinear` de
  `ConversionFactor` con una escala especial); el tope; la aritmética. El
  registro lista cada entrada pública con su orden y los tests lo fijan.
- Error: `ErrValueTooLarge` envuelto como los demás errores de validación o
  de conversión, con el código.

### 3.3 La aritmética de la API exacta usa la cancelación cruzada

Los productos y cocientes de `big.Rat` de `engine` y `special` (los de
`grep -n '\.Mul(\|\.Quo(' internal/engine internal/special` sin tests:
`exact.go`, `convert.go`, `product.go`, `range.go`, `special.go`) pasan a
funciones de `decimal` que exponen `mulInto` y `divInto` sobre `*big.Rat`.
`mulInto` y `divInto` exigen un destino nuevo, y varios sitios operan en el
lugar (`result.Mul(result, …)`): las funciones exportadas aceptan que `z`
sea `x` o `y` y en ese caso calculan en un `big.Rat` nuevo y lo copian
(ronda 1, alta: llamarlas en el lugar dio 2 bits en vez de 8 195).

**El despacho de 019 también cambia** (ronda 2, alta): `useCross` solo
cancela en cruz un operando chico si ocupa una palabra, así que una fracción
de ~1 M bits por un entero de dos palabras (el valor de `mol`, 80 bits) hace
la reducción completa: 162-197 ms por paso, contra 0.2-0.5 ms en cruz. Una
cadena `.mol/mol` repetida suma casi nada a la cota y paga eso en cada paso
(9.7 s en `ConvertRat`, 5.2 s en `Multiply`). La forma asimétrica pasa a
definirse por la razón de tamaños: el operando chico ocupa a lo sumo
1/`crossRatio` de las palabras del grande (o una palabra), y entonces se
cancela en cruz si el grande es una fracción. `crossRatio` se fija con
`BenchmarkMulSize` ampliado a operandos chicos de 2 a 64 palabras, con el
mismo criterio de 019 §3a; la evidencia va a `evidence/`.

Mismos resultados (un racional reducido es único). Lo comprueban el barrido de 019,
cuyos dorados no cambian, y un test diferencial con valores grandes del
llamador (§5.7), que el barrido no tiene (solo cuatro racionales chicos).

### 3.4 README y documentación

La sección de límites reemplaza «The exact cost of a valid code has no bound»
por `MaxValueBits`: qué es (la cota de la suma, no del resultado), qué
códigos válidos rechaza (`'1000.'1000.'1000`, `Ym1000` ×146, cadenas largas
de unidades con `[pi]` y exponentes de cientos, aunque reduzcan bien, como
`'1000/'1000.'1000`), el tope del valor del llamador y el peor tiempo medido
con máquina y comando.

## 4. Criterio de salida

- Una herramienta del repo (`tools/costcodes`, ampliada) recorre formas de
  hasta 1024 bytes con el XML oficial: cadenas de una unidad, alternadas,
  mezclas de unidades con `[pi]`, `Ym1000`, factores `10*`, las unidades
  oficiales con ±1000 y los pares de dos lados de la sonda, por todas las
  entradas públicas de la raíz, más `ConvertRat` y `CanonicalRat` con un
  valor que llena la cota del lado (entero y fracción; también en `Cel`,
  `degF` y `degRe`),
  `Multiply`/`Divide` de dos operandos cerca del tope cuyo producto pasa de
  él, `New` con un XML propio cerca del tope, **cadenas de factores chicos
  sobre un valor cerca del tope** (`.mol/mol`, `.10*23/10*23`, átomos con
  valores de 2 a 64 palabras; ronda 2) y destinos logarítmicos (`[pH]`,
  `B[W]`) desde códigos cerca del tope. Cada forma declara lo que
  espera: las que tienen que convertir convierten (pares comparables; ronda
  1, media: 3 de 8 pares de la sonda daban error) y terminan en menos de 1 s
  en la máquina de referencia; las demás dan `ErrValueTooLarge` en
  milisegundos. La salida va a `evidence/`.
- Bajo la cota, resultados idénticos a main: `make sweep` (dorados sin
  cambios) y `make compare-java` igual al último informe.
- Benchmarks del camino chico (`BenchmarkSmall`, `internal/engine`) sin
  regresión significativa (protocolo ABBA de 019).
- `make check`, `make check-packages`, mutaciones completas.

## 5. Tests (primero)

1. **El requisito:** toda unidad del XML oficial, sola, con prefijo vacío,
   el mayor y el menor que admita, y exponente +1000 y -1000, en `Canonical`,
   `CanonicalRat` y como los dos lados de `ConversionFactor`: no da
   `ErrValueTooLarge`. En el servicio sensible y en el insensible.
2. **Rechazos:** `'1000.'1000.'1000`, `Ym1000` ×146, `'1000/'1000.'1000`,
   una cadena alternada larga: `ErrValueTooLarge`, con `errors.Is`, en cada
   entrada pública que expande; `Validate` y `Analyze` los aceptan; con
   errores que compiten (una escala especial en `ConversionFactor`, un
   código inválido en el otro lado) gana el que fija §3.2. El valor esperado del rechazo sale de la suma escrita a
   mano con los tamaños de las definiciones del XML.
3. **El borde:** códigos armados con un XML propio cuya cota cae en
   `MaxValueBits` y en `MaxValueBits+1` (unidades con valores de tamaño
   conocido, p. ej. `2^k`); el primero pasa y el segundo no. Lo mismo con el
   valor del llamador sumado a la cota del código de origen.
4. **La cota acota:** para cada forma de la herramienta y del barrido, el
   tamaño real del valor canónico (y de cada intermedio, con un contador de
   test en `canonicalizeTerm`) no pasa de la cota. Es la propiedad que hace
   correcto al diseño.
5. **No depende de la agrupación:** `2.10*2.B[W]` y `(2.10*2).(B[W])`, y
   permutaciones de los símbolos de un código, dan la misma cota.
6. **Determinista:** frío y caliente, y concurrente con `-race`, dan el mismo
   resultado sobre los códigos del borde.
7. **Mismos resultados:** el barrido de 019 sin cambios en los dorados, y un
   test diferencial de las funciones de §3.3 contra `big.Rat` con valores
   grandes al azar, con `z` igual a `x`, a `y` y nuevo; y `ConvertRat` y
   `CanonicalRat` con valores del llamador de miles a `MaxValueBits` bits,
   contra el mismo cálculo en `big.Rat`.
8. **XML propio:** una cadena de definiciones que amplifica (`[a] = 1e9999`,
   `[b] = [a]1000`) se rechaza antes de expandir, también con exponente 0
   (`[b]0`) y desde `New` (`[pi] = [b]2`); `[c] = [b].[c]` y `[c] = [c].[b]`
   dan el error de ciclo sin expandir `[b]`.
9. **Escalas especiales:** `CanonicalRat` y `ConvertRat` en `Cel`, `degF` y
   `degRe`, sin prefijo y con prefijos propios grandes, con valores de
   `MaxValueBits` bits: resultado igual al de `big.Rat` y dentro del tiempo
   de §4; `Cel` y `qCel` en frío y en caliente dan la misma cota.
10. **`fhir`:** cada función de §3.2 con un valor sobre el tope da
    `ErrValueTooLarge`; con uno en el tope, el resultado de hoy.
11. **Producto compuesto:** `Multiply`/`Divide` con un compuesto en
    2·`MaxValueBits` y en uno más (prefijo propio que se junta); el
    compuesto de 1 839 000 de la ronda 1 da 1 como hoy.

## 6. Mutaciones previstas

- La cota sin chequear en un código, en el segundo lado de un par, en el
  valor del llamador o en el chequeo por átomo de `canonicalizeSymbol`; con
  el borde corrido en uno.
- El exponente 0 contado como 0; la cota que no detecta el ciclo.
- El compuesto de `Multiply` sin acotar, o acotado a `MaxValueBits`; la
  cota del átomo con el prefijo adentro; el mapeo de temperatura sin α.
- Las funciones de §3.3 sin el destino nuevo cuando `z` es un operando.
- La cota del símbolo sin el prefijo, sin el valor numérico del átomo, o sin
  el exponente; la de una unidad especial sin su referencia.
- Un sitio de 3.3 que vuelve a `big.Rat` (no cambia el resultado: lo detecta
  la herramienta de costo, no un test; se registra como equivalente de
  resultado).
- Mutaciones completas.

## 7. Fuera de alcance

- La aritmética de `fhir` sobre valores del llamador (pendiente propio).
- La base coprima de los valores del XML (019 §7).
- Los pendientes del punto de reanudación (021 §7, 022 §7, 020 §7).

## 8. Dependencias

Ninguna.

## 9. Versión

`feat:` → 4.6.0: una constante y un sentinel nuevos, y códigos válidos pero
patológicos que pasan a dar error.

## 10. Ronda adversarial del plan

### Ronda 1 (2026-12-07)

Dos Codex sobre copias. (a) no pudo compilar en su sandbox (la copia estaba
fuera de sus raíces de escritura) y razonó con Python sobre el XML y el
código; (b) se relanzó con la copia dentro de `.cache/` del repo y probó en
Go (`.cache/pl024b`, `probe024review_test.go` en la raíz, `decimal` y
`engine`). Verifiqué los de (b) corriendo sus sondas.

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| El exponente 0 deja la cota en 0, pero la definición se expande antes de elevar: `[a]=1e9999`, `[b]=[a]1000`, `[b]0` arma 33 M bits en 655 ms y da 1 | a, b (alta) | **Confirmado** (sonda de (b)). §3.1: el exponente 0 cuenta como 1 y cada átomo se acota antes de expandirse |
| `New` expande `[pi]` por `canonicalOfDefinition`, fuera de `getCanonical`: un XML de 215 bytes con `[pi]=[b]2` arma 66 M bits en 2 s | b (alta) | **Confirmado.** §3.1: el chequeo por átomo en `canonicalizeSymbol` cubre toda expansión |
| Dejar el ciclo a la expansión hace trabajo según el orden: `[c]=[b].[c]` arma 33 M bits (659 ms) antes del error; `[c]=[c].[b]` tarda 3.6 µs | b (alta) | **Confirmado.** §3.1: la cota detecta el ciclo ella misma, antes del tope |
| `mulInto`/`divInto` exigen un destino nuevo y los sitios de §3.3 operan en el lugar (2 bits en vez de 8 195) | b (alta) | **Confirmado** (sonda de (b) en `decimal`). §3.3: las funciones exportadas copian cuando `z` es un operando; tests con alias |
| La suma de las escalas de temperatura no cabe en el argumento de la cota: `CanonicalRat(1/2^1048573, "Cel")` da 2 097 160 bits; el desplazamiento vive en el handler | a, b (media) | **Confirmado** por aritmética (tamaño(x+y) ≤ 2·(tamaño(x)+tamaño(y))+1) y por la sonda de (b) (`Cel`: 18 bits contra cota 6). §3.2: cota explícita de la suma y criterio de tiempo con esos valores |
| Acotar el código compuesto de `Multiply` cambia resultados aceptados hoy (`'1000.''1000` × `deg1000.gon1000` da 1) | a (media) | Aceptado por lectura de `product.go`. §3.2: el compuesto no se acota; su costo va al criterio |
| La sonda de la evidencia daba 0 bits a los átomos base y arbitrarios, no los 2 de §3.1 | a (media) | **Confirmado.** Sonda corregida (también prefijos y exponente 0): cota máxima 619 000, ninguna forma sobre la cota; §2 y evidencia al día. 2^20 sigue con 1.69× de margen |
| La evidencia de costo incluye conversiones que fallan (3 de 8 pares) y el barrido solo tiene cuatro racionales chicos del llamador | b (media) | Aceptado. §4: cada forma declara si convierte; §5.7: test diferencial con valores grandes |
| `fhir.ConvertDecimal` llama a `ConvertRat`: el tope cambia `fhir` aunque su aritmética quede fuera | b (media) | **Confirmado** (sonda de (b): hoy convierte 1 048 578 bits). §3.2 y §5.10 |

Sin verificar en esta ronda: las vías `float64`, `Log10Rat`, `IsComparable`,
`Analyze`, el servicio insensible y la API.

### Ronda 2 (2026-12-07)

(b) probó en Go en su copia (`probe024r2_test.go` en la raíz y en `engine`);
(a), en `.cache/pl024a/.r2repo` (overlay `probe024r2_overlay.json`), sobre
la versión del plan de la ronda 1. Corrí las sondas de los dos y reproducen
los números.

| Hallazgo | Revisor (severidad) | Resolución |
|---|---|---|
| `ConvertRat` con un entero del llamador de 2^20 bits y dos lados cerca del tope tarda 1.95-2.2 s, en los dos vocabularios: el entero no pasa por la cancelación cruzada | a (alta) | **Confirmado** (1.95-2.1 s). §3.2: el valor cuenta en la cota de su lado; peor medido 667 ms |
| El compuesto de `Multiply` pasa del doble (`m999` × `ym` con varios átomos: 3.48 M bits reales) | a (media) | El mismo de (b); resuelto abajo |
| Una cota en bits no acota el tiempo cuando un factor chico de varias palabras se repite sobre un valor grande: `'500.''500.deg500.gon500` + `.mol/mol`×20 + `.mol/m3` (191 bytes, cota 928 368) tarda 5.2 s en `Multiply` por 1 y 9.7-10.7 s en `ConvertRat`; la causa es el despacho de `useCross` | a (alta) | **Confirmado** (9.7 s en mi corrida; el valor del llamador de esa sonda ya lo rechaza la cota compartida, `Multiply` no). §3.3: la forma asimétrica por razón de tamaños, medida; §4: cadenas de factores chicos |
| `Convert` de un código cerca del tope a `[pH]` pasa de 1 s (1.16 s en la sonda de (a)) | a (sin severidad, sin cifras en el informe) | Medido en dos corridas: 801 ms (309 ms la expansión) y 1.007 s (514 ms la expansión; la segunda con otras corridas de Codex en la máquina; [evidencia](evidence/024-2026-12-07-probe.txt)). **En el borde del criterio**: §4 lo incluye, y si no queda bajo 1 s con el despacho nuevo, se mide qué parte es `Log10Rat` antes de decidir |
| Al juntar átomos, `productResult` aplica la suma de exponentes al prefijo menor: `0 m999` × `0 qm` con `q = 10^-20000` arma `qm1000`, 66 M bits, 2 s; el compuesto no queda bajo el doble y `m` es base, así que el chequeo por átomo no lo para | b (alta) | **Confirmado.** §3.2: el compuesto se acota contra 2·`MaxValueBits` |
| El mapeo de temperatura multiplica antes por α: `qCel` con `q = 1e-9999` y 2^20 bits da 2 163 589, sobre la cota escrita (2 097 189) | b (media) | **Confirmado.** §3.2 suma α; §5.9 con prefijos |
| `fhir.Compare` y `fhir.CanonicalKey` también pasan por `CanonicalRat` y heredan el tope | b (media) | **Confirmado** (sonda: hoy dan 0 y `m`). §3.2 y §5.10 por función |
| §5.2 pedía `ErrValueTooLarge` en toda entrada, pero `Validate` y `Analyze` no expanden y `ConversionFactor` da `ErrNotLinear` antes | b (media) | **Confirmado.** §3.2 fija el orden; §5.2 lo prueba |
| La cota memoizada de una escala especial con α adentro depende del caché (`Cel` y `qCel` comparten la clave: 1 200 008 en frío, 600 008 después) | b (media, hipótesis) | Aceptado por lectura: el prefijo sale de la cota del átomo (§3.1) |

(b) no cubrió en esta ronda: un ciclo junto a un átomo enorme no cíclico,
el memo entre vocabularios y en concurrencia, `New` con un XML propio y los
nombres de la API.

### Ronda 3 (2026-12-07): no convergió

(b) probó en Go en `.cache/pl024b` (`probe024r3_test.go`); corrí sus sondas.
La primera corrida de (a) la cortó Codex con un aviso de «posible riesgo de
ciberseguridad» (falso positivo); la segunda, en `.cache/pl024a`, la mató la
falta de memoria de la máquina antes del informe final: sus hallazgos salen
de sus mensajes intermedios y los volví a medir con una sonda propia
(`probe024e_test.go`, [evidencia](evidence/024-2026-12-07-probe.txt)).

| Hallazgo | Revisor (severidad) | Estado |
|---|---|---|
| Hay entradas aceptadas que pasan de 1 s en `ConvertRat` aunque el valor del llamador cuente en su lado: reducir dos enteros grandes (valor del llamador contra un destino cerca del tope) no lo resuelve la cancelación cruzada | a (alta) | **Confirmado** con mi sonda (peor de 3): un entero de 2^14 bits hacia `1.[pi]1000.[pi]1000.[pi]440`, 1.26 s; 2^16, 1.74 s; 2^18, 2.49 s; un entero de 2^20 bits hacia `1.Ybit1000`×12, 6.4 s. Los dos primeros son de despacho (entero chico por fracción grande; el cambio de §3.3 con `crossRatio = 16`, que el banco de (a) respalda, los cubriría); el de 2^18 (razón 4) y el de entero contra entero no los cubre ningún cambio del plan |
| `fhir.Compare` depende del orden: con la cota compartida, `Compare(a, b)` rechaza y `Compare(b, a)` da -1, porque el camino alternativo de `fhir` no pasa por `CanonicalRat` | b (media) | **Confirmado** (sonda de (b)). Pendiente |
| `New` no falla con un `[pi]` sobre la cota: `halfPiOfPi` se traga el error y el servicio queda con `halfPi` nulo | b (media) | **Confirmado** (sonda de (b), 1 048 577 bits). Pendiente |
| Los tests de temperatura de §5.9 con valores de `MaxValueBits` bits nunca llegan al handler con la cota compartida | b (baja) | **Confirmado.** Pendiente |

Sin hallazgos en la ronda 3: las cadenas de factores de 2 a 200 palabras y
los destinos logarítmicos (`[pH]`, `B[W]`) quedaron bajo 1 s en las sondas
de (a) con el despacho nuevo prototipado.

## 11. Code review

### Ronda 1 (2026-12-10)

Dos Codex: (a) corrección y rendimiento en `.cache/cr024a`, (b) contrato,
tests y estilo en `.cache/cr024b` (cada uno con `review-cr1.md`).

| Revisor | Severidad | Hallazgo | Verificación | Resolución |
|---|---|---|---|---|
| (a) | media | `Divide(1 [a], 1 [b])` con un XML propio, `[a]` y `[b]` enteros de ~1 048 540 bits casi coprimos (U(n+1) = 65537·U(n) + U(n-1)), compuesto con cota 2 097 082 (bajo 2·`MaxValueBits`), tarda 1.37 s | Reproducido: 1.17-1.45 s (`TestCR1RecurrenceDivide`, carga 10). El MCD de los dos enteros se hace dos veces: el cociente de `combine` y la forma canónica del compuesto en `productResult` | Aceptado. `productUnit` lleva la razón de los prefijos que cambia al juntar átomos; `productResult` da `m1` por esa razón en el código compuesto sin canonicalizar su valor, y `combine` calcula el cociente de las formas canónicas solo si cae al camino canónico. Test diferencial contra la forma de hoy y el caso de (a) bajo 1 s |
| (b) | media | 4.6.0 no basta: `ConvertRat` y `fhir.Compare` con 16 385 bits funcionan en `main` y ahora fallan | Cierto el cambio; no la conclusión | Rechazado como versión: el proyecto publica como `fix`/`feat` los rechazos nuevos de entradas (espacios y llaves en anotaciones, ángulos fuera de dominio, raíz de negativos; CHANGELOG 4.3.3-4.4.5) y §0c lo fijó. Aceptado en la nota: el commit dice que es un cambio de comportamiento, con los dos topes |
| (b) | media | `New` con un `[pi]` sobre la cota no da `ValidationError` ni `ConversionError` | La documentación de `New` no los promete (solo `ErrValueTooLarge`, que `errors.Is` encuentra); la de esos tipos es de los métodos de `Service` | Rechazado; la documentación de `New` lo dice explícito (baja) |
| (b) | media | En 32 bits no compila el paquete de tests de `internal/engine` | Reproducido: `GOOS=linux GOARCH=386 go test -c ./internal/engine`, constantes 1<<61 y 1<<62 en `exponent_defense_test.go` | Aceptado: los casos se arman desde `math.MaxInt`; `GOARCH=386 go vet ./...` limpio |
| (b) | baja | Nueve líneas de comentario en inglés (`product.go:181-186`, `convert.go:21-23`); `_ = fmt.Sprint` en `value_bound_test.go:368` | Visto | Aceptado |

Corregido por Sonnet (2026-12-10): `productResult` multiplica por la razón de
los prefijos que se juntan (`productUnit.merges`) y lee de vuelta el código
(`sameAs`) en vez de canonicalizarlo; el caso de (a) pasa de 1.17-1.45 s a
43-169 µs; diferencial de 83 000 pares contra la forma anterior sin
diferencias (`TestProductResultMatchesTheCanonicalForm`). `make check` y
`GOARCH=386 go vet ./...` limpios; `make mutations` 669 s, 385 ok
([evidencia](evidence/024-2026-12-27-mutations.txt)).

### Ronda 2 (2026-12-10)

Dos Codex en `.cache/cr024c` (corrección y rendimiento) y `.cache/cr024d`
(contrato, tests y estilo), cada uno con `review-cr2.md`.

| Revisor | Severidad | Hallazgo | Verificación | Resolución |
|---|---|---|---|---|
| (a) | media | Un prefijo propio de valor 0 con exponente 0: `Multiply(1 Om0, 1 m)` da `1 Om` (que vale 0 m) y `Divide(1 Om0, 1 m)` da `1 Om-1` (división por cero). `noteMerge` salta el prefijo cero confiando en que el operando valga 0, pero `Om0` vale 1 | Reproducido: `TestCR2ZeroExponentPrefix` (`.cache/cr024c`), 5 de 5 casos fallan; en `main` el código compuesto se canonicalizaba, valía 0 y caía al camino canónico | Aceptado: una fusión con un prefijo de valor 0 lleva al camino canónico; los cinco casos como test con el valor de `main` |

Los dos Codex quedaron cortados por el límite de uso (hasta las 21:05): a (a)
le faltan `sameAs` contra K354, los demás casos del producto y los tiempos; (b)
solo leyó los tests de 017 y 018 (mantienen su intención, sin medir) y le falta
el resto. La ronda 2 se relanza completa sobre el árbol con la corrección del
prefijo cero.

Corregido por Sonnet (2026-12-10): `noteMerge` marca la fusión con un prefijo
de valor 0 y `productResult` cae al camino canónico, como `main`
(`TestZeroPrefixZeroExponentKeepsTheCanonicalUnit`, cinco casos con el valor
medido en un worktree de `main`); K360 quita ese desvío y muere; K359 pasa a
los tests de `productResult` con una unidad propia de valor 0
(`TestProductResultZeroValuedUnitKeepsTheCanonicalUnit`).

Ronda 2 relanzada completa (2026-12-10 21:55), dos Codex: (a) en `.cache/cr024e`,
la vía del producto y los tiempos; (b) en `.cache/cr024f`, tests, mutaciones
equivalentes, contrato y estilo.

| Revisor | Severidad | Hallazgo | Verificación | Resolución |
|---|---|---|---|---|
| (b) | media | K354 no es equivalente: un átomo propio con `Code="km"`, `CODE="ZZ"` y valor 2 m, leído como `ZZ` en un servicio sin mayúsculas, compone `km.m`, que se lee como kilo·m: sin la relectura, `Multiply(1 ZZ, 1 M)` da `1 km.m` en vez de `2 m2` y `Divide` da `1 km.m-1` en vez de `2 1`. Los tests de producto sobreviven al mutante | Reproducido en este árbol: la sonda pasa con `sameAs` y falla con K354 aplicado | Aceptado: el código es correcto, falta el test; K354 pasa a morir |
| (b) | baja | La godoc de `ErrValueTooLarge` dice que el error de `New` por `[pi]` viene envuelto en `ValidationError`/`ConversionError`; el constructor y la implementación no lo envuelven. La de `fhir.CanonicalKey` no dice que el error del valor no tiene envoltorio (§0a.9) | Leído en `errors.go` y `fhir/quantity.go`; el revisor midió `errors.As` falso en los dos | Aceptado: corregir la documentación |
| (a) | media | `productUnit.ratio()` eleva cada fusión de prefijos por separado y construye potencias enormes que después se cancelan: con el XML oficial, `pos` = 140 veces `m1000` y `neg` = 140 veces `m-1000`, `Multiply(1 pos, 1 ym.neg)` da `1 ym` y `Divide(1 pos, 1 ym0.pos)` da `1 1`, correctos pero lentos | Reproducido en este árbol: 6.1 s y 6.2 s (n=140), 2.7 s (n=100); (1e-21)^140000 se materializa antes de cancelarse | Aceptado: acumular un exponente entero por prefijo y elevar una vez al final |
| (b) | baja | El comentario de `TestBoundComposedBelowTwiceTheLimit` y el plan dicen 1 815 000 para `'1000.''1000.deg1000.gon1000`; son 1 839 000 | Medido con `termBound`: `'` 460, `''` 471, `deg` 449, `gon` 459, total 1 839 000 | Aceptado: corregir la cifra; el test sigue entre el tope y el doble |

(b) además aplicó a mano K192, K215, K219, K222, K330 y K357: sobreviven y su
equivalencia se sostiene. K329 da el mismo resultado pero no el mismo trabajo
(un ciclo junto a 1000 unidades: 12 asignaciones contra 2021); su anotación
dice «de resultado» y queda así.

Corregido por Sonnet (ronda 2, 2026-12-10): `productUnit.merges` pasa de una
lista de razones a un mapa `*model.Prefix` -> exponente neto: como
(menor/mayor)^E = menor^E·mayor^-E, `noteMerge` suma E al menor y resta E al
mayor (sin prefijo vale 1 y no se anota; la suma usa `addExponent` y un desborde
lleva al camino canónico), y `ratio()` eleva cada prefijo con exponente neto
distinto de 0 una sola vez. El reproductor (140 copias) baja de 6.4 s y 7.0 s a
0.24 ms y 0.17 ms ([evidencia](evidence/024-2026-12-07-probe.txt)); tests
`TestProductRatioCancelingPrefixMerges` (valores a mano, tope de 1 s, casos con
prefijos cruzados) y `TestProductRatioRaisesEachPrefixOnce` (tamaño del mayor
intermedio y tiempo de `ratio()`); K352/K353 reescritos sobre el código nuevo,
K361, K362, K363 (potencia con un intermedio enorme) y K364 matan, K365 (desborde
de la suma, equivalente bajo la cota) sobrevive. K354 pasa a morir con
`TestProductReadBackKeepsTheCanonicalUnit` (átomo propio `km`/`ZZ` = 2 m, los dos
órdenes de Multiply y Divide). Corregidas la godoc de `ErrValueTooLarge` (el
error de `New` no se envuelve), la de `fhir.CanonicalKey` y la cifra 1 839 000.

### Ronda 3 (2026-12-10)

Lanzada con dos Codex en `.cache/cr024g` y `.cache/cr024h` sobre el árbol con
las correcciones de la ronda 2; los dos quedaron cortados por el límite de uso
de Codex (hasta las 02:06 del 2026-12-11) sin hallazgos: (a) solo leyó el código
(la identidad de las fusiones le pareció correcta) y corrió la suite; (b)
comprobó a mano los valores esperados de los tests nuevos y los tiempos de los
reproductores (0.3 ms; cruzados 25-74 ms). Se relanza completa.

Relanzada completa el 2026-12-26 con los mismos encargos.

| Revisor | Severidad | Hallazgo | Verificación | Resolución |
|---|---|---|---|---|
| (b) | media | K363 sobrevive a veces: `TestProductRatioRaisesEachPrefixOnce` mide los bits de una potencia que calcula aparte, no los de `ratio()`; al mutante solo lo detecta el tope de 500 ms | Reproducido: con K363, tres corridas `GOMAXPROCS=1` tardan entre 0.52 y 2.5 s; la del revisor pasó una de dos. La cota de bits no mira `ratio()` | Confirmado; pendiente (ronda 3) |
| (b) | media | `TestProductRatioCancelingPrefixMerges` exige menos de 1 s por caso; con `-race` y cobertura (el job Test del CI) un caso correcto tardó 1.079 s | Medido con `-race -covermode=atomic -count=3`: los casos «extreme prefixes» llegan a 0.81 s; el tope queda sin margen | Confirmado; pendiente (ronda 3) |
| (b) | baja | La godoc dice «not wrapped» para `[pi]` en `New`: `errors.As` es falso, pero `errors.Unwrap` da una causa | Del informe del revisor | Pendiente |
| (b) | baja | El diagnóstico del test interno desreferencia `pu` cuando `productCode` falla (pánico en vez del mensaje) | Leído en el test: `pu.zeroPrefix` en el `Fatalf` | Pendiente |
| (b) | baja | Descripciones de K352 y K361, un comentario de `ZZ`/`km`, el factor 10⁻²⁴ y la cifra de bits de la ronda 2 no coinciden con lo que ejercitan; `um60000` se rechaza al leer el código, antes de `ratio()` | Del informe del revisor | Pendiente |
| (a) | media | `PowerThenReduce`/`ManyNetPowers`: dos prefijos propios cercanos (o 32 distintos) sobre un átomo; `Multiply`/`Divide` dan `1 qam1000` correcto en más de 1 s | Reproducido: 2.8 s/1.9 s y 0.33 s/2.5 s; en `main` 4.2 s/3.1 s y 2.4 s/2.7 s. Anterior a 024, que lo baja pero no bajo 1 s | Pendiente (ronda 3); no es regresión |
| (a) | media | `DifferentPowers`: el valor compuesto se va a cero y el camino canónico calcula otro cociente grande; `1 m49` correcto en más de 1 s | Reproducido: 1.1 s/1.25 s; en `main` 1.7 s/1.4 s. Anterior a 024 | Pendiente (ronda 3); no es regresión |
| (a) | media | `ReadBackRange`: con `km`/`ZZ` = 2 m, `1e308 ZZ` por o entre `1 M` da `ErrOutOfRange`; `main` da `2e305 km.m` y `2e305 km.m-1` | Reproducido (falla en este árbol) | Regresión de 024; pendiente (ronda 3) |
| (a) | media | `ReadBack`: dos prefijos propios con el mismo `Code` `zx` y `CODE` `QA`/`QB` (2 y 3): `1 QAM` por 1 da `1 zxm`, que se lee 3 m en vez de 2 m | Reproducido; `main` da `0.666… zxm`, que se lee ≈2 m | Regresión de 024; pendiente (ronda 3) |
| (a) | media | `BoundCache`: dos unidades con el mismo `Code`; la cota de `QA1000` cambia si antes se consultó `QB` (1 sin error, luego `ErrValueTooLarge` de 8 004 000 bits) | Reproducido; `main` da 1 las dos veces. La memoria de cotas se indexa por la grafía sensible | Regresión de 024; pendiente (ronda 3) |
| (a) | media | `Property`: `ValidateInProperty` con 16 unidades de calibración tarda 3 s la primera vez (µs después) | Reproducido: 3.6 s; en `main` 2.1 s. Anterior a 024, que lo empeora | Pendiente (ronda 3) |
| (a) | baja | `tools/costcodes` marca `10*-9999` como «convert … ok», pero `CanonicalRat` da `ErrExponentTooLarge` | Del informe del revisor | Pendiente |

La ronda 3 no convergió (2026-12-26): se para y se consulta al usuario, sin cuarta ronda.

**Decisión del usuario (2026-12-27): corregir y cerrar.** Sonnet corrige las tres
regresiones (`ReadBack`, `BoundCache`, `ReadBackRange`), los dos tests de costo
frágiles y las bajas, cada corrección con un test que falla antes; se verifica con
`make check` y `make mutations` completas, sin cuarta ronda. Las cuatro lentitudes
anteriores a 024 (`PowerThenReduce`, `ManyNetPowers`, `DifferentPowers`,
`Property`) quedan como pendiente para un incremento nuevo.

Corregido por Sonnet (ronda 3, 2026-12-27), con los valores esperados medidos en
un worktree de `main` o a mano:

- `ReadBack`: `sameAs` compara las unidades y los prefijos del modelo, no sus
  grafías, y juntar dos unidades distintas con el mismo `Code` se marca
  (`mixedUnits`): la razón de los prefijos no dice su diferencia. Ese segundo caso
  no lo había visto la revisión: `QA`·`QB` con `Code="[q]"` (2 m y 3 m) daba
  `1 [q]2`, que vale 9 m2 y no 6.
- `ReadBackRange`: si el código compuesto no se lee como la operación, se hace la
  cuenta de `main` (`factorResult`: canonicalizarlo, exigir la unidad canónica y
  dividir por su factor), con su cota revisada contra 2·`MaxValueBits`; el prefijo
  cero sigue igual. El test de K354 pasa a
  `TestProductReadBackScalesByTheComposedCode` (1 `ZZ`·1 `M` = 0.002 `km.m`).
- `BoundCache`: `atomBounds` se indexa por `*model.Unit`.
- Tests nuevos en `value_bound_collision_test.go`, que fallaban antes y pasan en
  `main`; mutaciones K366-K371.
- K363: `TestProductRatioRaisesEachPrefixOnce` mide lo que asigna `ratio()` (96 y
  7 488 bytes; la ronda 2 y el mutante, cientos de MB; tope 64 KiB), sin reloj.
- `TestProductRatioCancelingPrefixMerges`: tope de bytes por caso y reloj de 4 s
  como respaldo; la ronda 2 reconstruida falla los dos reproductores (624 MB,
  5.4-5.6 s). El caso cruzado que se rechazaba en el análisis (`um60000`) ahora
  llega a `ratio()`.
- Bajas: godoc de `New` en `errors.go`, descripciones de K352 y K361, comentarios
  de los tests, y `tools/costcodes` muestra `error` y el texto en los casos que
  terminan con un error que no es el tope.

**Pendiente, para un incremento nuevo** (anteriores a 024, solo con XML propio;
README, «Known limitations»). Segundos medidos el 2026-12-26 por la revisión y el
2026-12-27 con carga de fondo (load 6):

| Caso | `main` | 024 |
|---|---|---|
| `PowerThenReduce` | 3.1-4.2 y 1.7 | 1.9-2.8 y 1.6 |
| `ManyNetPowers` | 2.4-2.7 y 1.9-2.0 | 0.33-2.5 y 1.5-1.7 |
| `DifferentPowers` | 1.4-1.7 y 1.2 | 1.1-1.25 y 0.8 |
| `ValidateInProperty`, 16 unidades, primera vez | 2.1 y 1.8 | 3.6 y 1.8 |

Verificación: `make check` y `GOOS=linux GOARCH=386 go vet ./...` limpios;
`make mutations`, 403 mutaciones ok
([evidencia](evidence/024-2026-12-27-mutations.txt); K334 corrida aparte tras
actualizar su texto a buscar).

### Cierre (2026-12-27)

Verificado sobre el árbol final: `make check` verde; `make mutations` con 403 ok
([evidencia](evidence/024-2026-12-27-mutations.txt)); `make sweep` verde. Las sondas
del revisor `BoundCache` y `ReadBackRange` pasan; `ReadBack` da lo mismo que `main`
(`0.666… zxm`), y solo falla porque compara 2/3 en float64 con 2 exacto. Las
correcciones de la ronda 3 no pasaron por otra ronda de revisión, por decisión del
usuario.

Costo ([evidencia](evidence/024-2026-12-27-costcodes.txt)): el peor caso es
`Multiply` de dos cadenas de 839 bytes, de 0.40 s (2026-12-10) a 0.55-0.64 s de
mediana con la máquina cargada (una corrida suelta llegó a 0.997 s, y `New` con un
`[pi]` sobre la cota pasó una vez de 500 ms). No es una regresión: alternando el
código de la ronda 2 y el final, cinco veces cada uno, los dos asignan 76.5 MB y
tardan entre 0.29 y 0.50 s.

Pendiente para un incremento nuevo: las cuatro lentitudes anteriores a 024
(`PowerThenReduce`, `ManyNetPowers`, `DifferentPowers`, `Property`). Medidas con XML
propio; `Property` no mejora con 024.
