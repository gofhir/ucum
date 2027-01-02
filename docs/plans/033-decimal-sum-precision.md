# 033 — Una suma se muestra con los decimales del sumando menos preciso

**Estado:** plan escrito el 2027-01-01, tres rondas adversariales (§7); la tercera dejó hallazgos, resueltos sin otra ronda. Aprobado por el usuario e implementado el 2027-01-01 (§8).

## 1. Problema

El README y el godoc dicen que una suma tiene los decimales del sumando menos preciso. `fhir.Decimal` no lo cumple: en la
[sonda](evidence/033-2027-01-01-probe.md), 300 de 2720 sumas y restas dan otro texto, y 130 muestran otro número.

| Caso | v4.6.7 | Regla |
|---|---|---|
| `1.23 + 0.0` | `"1"` | `"1.2"` |
| `4.5 + 0.0` | `"5"` | `"4.5"` |
| `4.5 + 5.45` | `"10"` | `"10.0"` |
| `1.0 - 1.0` | `"0.00"` | `"0.0"` |
| `1.0 - 0.95` | `"0.05"` | `"0.1"` |
| `1.0 - 0.96` | `"0.04"` | `"0.0"` |
| `1.5e3 - 1.46e3` | `"4e1"` | `"0e2"` |

## 2. Revisión previa

- **FHIR** (`decimal`, R4, R4B, R5): obliga a conservar la precisión al presentar, y deja libre el cálculo: «Implementations
  are not required to perform calculations with these numbers differently, though they may choose to do so (i.e. preserve
  significance)» (R4). La regla de sumas es la documentada por esta librería; este plan la hace cierta.
- **Otras librerías**, ejecutadas con los mismos pares: Ucum-java 1.0.11 usa cifras significativas al sumar (su propio TODO lo
  reconoce) y difiere en 1451 casos; `BigDecimal` suma exacto, con todos los decimales. Ninguna sirve de oráculo.
- **`gofhir/server`:** no aplica; la pieza es de esta librería.
- **Causas:** (1) `decimalPlaces` toma el exponente de un cero como 1, así que `0.0` queda con cero decimales, y
  `figuresForPlaces` hace lo mismo con un resultado cero; (2) el
  resultado se guarda como cifras significativas, y al redondear hacia una cifra más o bajo su resolución la cuenta ya no dice
  los lugares.

## 3. Diseño

Solo `fhir/decimal.go`; sin API nueva ni dependencias.

1. `Decimal` recuerda, en dos campos privados, que su precisión son lugares (`resolved`) y cuántos (`places`, negativo si es
   más gruesa que las unidades). Solo los pone `additive`. Los demás valores siguen con cifras significativas.
2. `additive`: los lugares son el menor de los dos operandos; uno sin precisión declarada no limita.
3. `decimalPlaces`: los de una suma son `places`; los de un cero son sus cifras declaradas (`0.00` tiene dos); el resto, como hoy.
   Sumar en cadena conserva los lugares exactos, sin pasar por cifras.
4. `String` de una suma redondea a `places` una sola vez, desde el valor exacto, con la mitad alejándose del cero. Con `places`
   negativo usa notación científica (`0e2`, `1e2`). Un resultado que redondea a cero no lleva signo. El valor guardado no se
   redondea: `(1.5e3 - 1.46e3) + 40` da `"1e2"`. Un cero exacto se escribe sin calcular la potencia de diez.
5. `SignificantFigures` de una suma sigue como hoy (lugares más la posición del primer dígito, mínimo 1), salvo en cero, donde
   son los lugares, mínimo 1: así `(1.0 - 1.0) * 3.0` da `"0.0"`, igual que `0.0 * 3.0`, y `(1.00 - 1.00) * 3.00`, `"0.00"`.
   Las cifras se cuentan sobre el valor exacto, no sobre el texto redondeado, como en todo el tipo: `4.5 + 5.45` se muestra
   `"10.0"` y tiene dos cifras, así que multiplicarlo por 1 o convertirlo da `"10"`. Se documenta y se prueba.
6. Las cifras declaradas tienen un límite, 2^30, en los dos lugares donde nacen: `NewDecimal` y la cuenta de las cifras de una
   suma. Hoy `NewDecimal` acepta cualquier `int`, y con `MaxInt` las cuentas entre cifras y lugares se desbordan:
   `NewDecimal(1/100, MaxInt) + 1.0` perdería el valor. Con los dos límites, encadenar operaciones no acumula cifras y convertir
   de `m` a `m` conserva la cuenta. Se documenta. Un texto de 2^30 cifras ya ocupa 1 GB. Un literal leído no llega al límite:
   sus cifras son las de su texto.
7. La división entera de `mantissa` pasa a una función que comparten las dos notaciones.
8. Godoc de `String`, `Add`, `Sub`, `SignificantFigures` y del bloque de aritmética, y el README: un resultado menor que la
   mitad de su resolución se muestra como cero, y `Rat` conserva el valor. El README dice que releer recupera valor y precisión:
   se acota, porque un resultado como `"0e2"` o `"10"` se relee sin precisión. También el de `ConvertDecimal`
   (`fhir/quantity.go`): conserva las cifras, no los lugares.

**Decidido por el usuario (2027-01-01):** `1.0 - 0.96` se muestra `"0.0"`, no `"0.04"`.

**Cambios de salida:** solo el texto de sumas y restas con precisión declarada, `SignificantFigures` cuando el resultado es
cero o un operando es cero, las cifras declaradas por encima de 2^30, y lo que se derive de ellos. `Rat` y `Float64` no cambian.

**Un test existente cambia su oráculo:** `TestDecimalExpAdditivePrecision` (020) calcula las cifras de un cero con un dígito
entero que no tiene, el mismo error de la causa 1. Hoy no genera ningún cero, así que pasa antes y después; se corrige la
fórmula para que no fije el defecto. Ninguna otra expectativa cambia.

El prototipo cumple los 2720 casos y pasa `go test ./fhir`.

## 4. Fuera de alcance

- 9.5 con una cifra da `"10"`, y `"1e1"` se relee sin precisión: no son sumas (031 §4).
- Un entero sin punto sigue sin declarar precisión, también cuando es el texto de una suma (`4.5 + 9.5e1` da `"100"`).
- `Mul`, `Div` y `ConvertDecimal` leen cifras, no lugares: convertir `1.0 - 0.96` mg a ug da `"4e1"`, una cifra, como hoy.
- El signo de un cero que no viene de una suma.
- Un cero escrito con exponente (`0.0e3`, `0.00e-3`): `ParseDecimal` cuenta sus cifras sin mirar el exponente y lo muestra
  `"0.0"`, `"0.00"`. En una suma pesa lo que muestra: `0.0e3 + 12.3` da `"12.3"`. Llevar el exponente permitiría que
  `0.0e-999999999`, 14 bytes, produjera un texto de 1 GB. Se fija con un test.

## 5. Tests primero

Un archivo nuevo, `fhir/decimalsum_test.go`. Los esperados salen de la aritmética a mano o de un oráculo de división entera sobre
los literales (los lugares se leen del texto), sin `String`, `FloatString` ni funciones de `decimal.go`. Texto completo.

1. Los casos de §1, con sus opuestos.
2. Todos los pares ordenados de unos 40 literales, suma y resta, contra el oráculo: ceros con uno y dos lugares, negativos,
   notación científica con lugares negativos, mitades exactas, `9.96`, `99.95`, enteros sin precisión. Los pares ya prueban el
   cambio de orden y el cero como neutro. Lugares de un literal: decimales menos exponente; los de un cero, sus decimales (§4).
   Si los dos operandos no declaran precisión, el resultado sigue la regla del 031 y queda fuera del oráculo.
3. Tres operandos: el mismo texto en cualquier orden y agrupación (`9.96`, `0.0`, `0.04` y otros).
4. Cadenas: `(1.5e3 - 1.5e3) + 49` → `"0e2"`; `(1.5e3 - 1.46e3) + 40` → `"1e2"`, con `Rat` 40 en el paso intermedio;
   `(1.0 - 1.0) * 3.0` → `"0.0"`; `(1.00 - 1.00) * 3.00` → `"0.00"`; `(4.5 + 5.45) * 1`, `/ 1` y de `m` a `m` → `"10"`.
5. Doble redondeo: `0.0 + 0.0499999999999999999999999` → `"0.0"`.
6. Límite de cifras: con `MaxInt`, `MaxInt - 1`, 2^30 y 2^30 - 1, `NewDecimal(1, n)` declara exactamente `min(n, 2^30)`, y
   `NewDecimal(1/100, n) + 1.0` tiene un lugar y da `"1.0"` (los lugares se comprueban antes de escribir, para que un defecto no
   pida un texto de 1 GB). `NewDecimal(1, 2^30) + 9` declara 2^30 cifras, y lo mismo después de convertirlo de `m` a `m`.
7. `-1.5e3 + 0` escrito dos veces → `"-1.5e3"` las dos, y `Rat` conserva el signo. `Decimal{} - 1.0` → `"-1.0"`.
   `1.5e3 + 49.99999999999999999` → `"1.5e3"`. `(9.9 + 0.1) * 1` → `"10.0"`.
8. En `TestDecimalExpAdditivePrecision`, `0.0 + 1.23` (cero como operando) y `1.00 - 1.00` (cero como resultado), por separado:
   hoy la semilla no genera ninguno.
9. Ceros con exponente (§4): `0.0e3 + 12.3` → `"12.3"`; `0.00e-3 + 1.234567` → `"1.23"`.
10. Toda salida cumple la expresión regular de R4, con exponente, y la que muestra cero no lleva signo.
11. Costo: `1.0e100000 - 1.0e100000` da `"0e99999"`; escribir la diferencia ya hecha asigna menos de 8 KiB (el
   prototipo, 16 bytes; con la potencia, 232 KB). No se mide tiempo.

**Costo de los tests:** el archivo suma menos de 1 s y 50 MB. Toda corrida pasa por `~/.claude/bin/polite.sh`.

**Mutaciones** desde K509: el cero con un dígito entero; el máximo en vez del mínimo de los lugares; volver a cifras en el
resultado; truncar; conservar el signo del cero; un operando sin precisión que limita; perder los lugares al sumar en cadena;
lugares negativos tratados como cero; exponente corrido en uno; cifras de un resultado cero sin ajustar, o fijas en una; cifras de
un cero leídas antes que sus lugares; guardar el valor redondeado; redondear antes a 20 lugares; `NewDecimal` sin límite de cifras, o con uno menos; la suma sin límite de cifras; cero
grueso que calcula la potencia; el valor absoluto tomado sobre el receptor; la resta desde un `Decimal` vacío; redondear como
`float64`; las cifras del primer operando en vez de las de la suma.

## 6. Criterio de salida

Toda suma o resta de los pares y cadenas de §5 coincide con su esperado. No cambia ninguna expectativa existente, salvo la
fórmula del test del 020 (§3). Mutaciones
detectadas. `make check`, `make sweep` y `make check-packages` en verde. Sin excepciones a la regla 5.

## 7. Revisión adversarial del plan

### Ronda 1 (dos Codex, 2027-01-01)

| Hallazgo | Revisor | Resolución |
|---|---|---|
| Con `MaxInt` cifras la cuenta de lugares se desborda y se pierde el valor | a (alta) | **Aceptado:** primero con cuentas saturadas; la ronda 2 lo cambió por un límite (§3.6, §5.6) |
| Un cero con exponente pierde sus lugares al leerse | a, b (alta) | **Fuera, documentado:** §4, con el riesgo del texto de 1 GB; §5.9 |
| Cuatro defectos sobreviven a los tests planeados | b (alta) | **Aceptado:** §5.4, §5.5 y mutaciones |
| La fórmula del test del 020 fija el defecto del cero | a, b (media) | **Aceptado:** §3 |
| El texto `"10.0"` y sus dos cifras no coinciden | a (media) | **Aceptado como consecuencia documentada:** §3.5, §3.8, §5.4 |
| «x + 0 da el texto de x» no vale si x redondea a una cifra más | a (media) | **Aceptado:** se quita; lo cubre el oráculo |
| «Menor que su resolución» debe ser menor que la mitad | a (media) | **Aceptado:** §3.8 |
| Un cero grueso calcula la potencia de diez | a (media) | **Aceptado:** §3.4, §5.11 |
| `Decimal` pasa de 16 a 32 bytes | a (media) | **Rechazado:** el valor es un `big.Rat` aparte, mucho mayor; un solo campo con etiqueta ahorra 8 bytes y oculta qué cuenta |
| Las cifras de la sonda no se pueden reproducir | b (media) | **Aceptado:** literales y oráculo en la evidencia |

### Ronda 2 (dos Codex, 2027-01-01)

Reproducidos los totales de la sonda (300, 130 y 96) y todos los esperados de §5.

| Hallazgo | Revisor | Resolución |
|---|---|---|
| La saturación llega a una resta sin control en `String` (`"0.e-2"`) | a (alta) | **Aceptado:** se quita; `NewDecimal` limita las cifras (§3.6) |
| Una suma con `MaxInt` cifras pide un texto imposible | a (alta) | **Aceptado en parte:** con el límite pide 1 GB, igual que `NewDecimal(1, 2^30)` hoy. No se agrega otra forma de escribir |
| La saturación pierde cifras en la cuenta inversa | a (media) | **Aceptado:** desaparece con el límite |
| README y godoc de `ConvertDecimal`: cifras no es lo mismo que lugares | a (baja) | **Aceptado:** §3.8 |
| Dos defectos sobreviven a todo: el signo perdido al segundo texto y la resta desde un `Decimal` vacío | b (alta) | **Aceptado:** §5.7 |
| Otros dos solo los detecta un test ajeno | b (media) | **Aceptado:** §5.7 |
| La fórmula corregida del 020 es correcta, pero ningún cero la ejercita | b (media) | **Aceptado:** §5.8 |

### Ronda 3 (dos Codex, 2027-01-01, acotada a lo que cambió)

Detectadas las 20 mutaciones de §5 con los tests planeados. Es la última ronda: las resoluciones de abajo se probaron en el
prototipo, pero no las volvió a ver un revisor.

| Hallazgo | Revisor | Resolución |
|---|---|---|
| Encadenar 262 144 sumas y divisiones desde 2^30 cifras desborda un `int` de 32 bits (simulado) | a (alta) | **Aceptado:** el límite también en las cifras de una suma (§3.6) |
| Convertir de `m` a `m` una suma con más de 2^30 cifras baja la cuenta en una | a (media) | **Aceptado:** lo resuelve el mismo límite; §5.6 |
| §5.6 no distingue un límite de 2^30 - 1 | a (baja), b (media) | **Aceptado:** igualdad exacta |
| El defecto del máximo de lugares pediría un texto de 1 GB antes de fallar | b (alta) | **Aceptado:** se comprueban los lugares antes |
| `0.00 + 0.00` no detecta la fórmula vieja del 020 | b (media) | **Aceptado:** dos casos separados, §5.8 |
| El costo debe medir solo la escritura | b (baja) | **Aceptado:** §5.11 |

## 8. Implementación y code review

Tests primero: 8 fallaron antes del cambio por el motivo esperado (`1.23 + 0.0` daba `"1"`). K509–K530 detectadas; K74 se adaptó
a la línea nueva de `NewDecimal`, con el mismo defecto.

### Ronda 1 (dos Codex, 2027-01-01)

Un oráculo independiente aprobó 10 404 sumas, restas y cadenas, y 21 360 textos que no son sumas no cambiaron.

| Hallazgo | Revisor | Resolución |
|---|---|---|
| En 32 bits la cuenta de cifras se desborda antes de aplicar el límite | a (media) | **Aceptado:** se compara antes de sumar; se prueba con `MaxInt` en 64 bits (K539) |
| Escribir un resto de 1 con resolución 10^99999 asigna 411 KB; antes, 128 bytes | a (media) | **Aceptado:** lo que está bajo una décima de la resolución es cero sin la potencia (K537, K538) |
| `ParseDecimal` no aplica el límite | a (media) | **Rechazado:** exige un literal de más de 1 GB y ningún test barato lo cubriría. El README dice ahora que el límite es de `NewDecimal` y de las sumas |
| El godoc de `SignificantFigures` omite las sumas sin precisión y el límite | a (baja) | **Aceptado** |
| README: una conversión con desplazamiento (`Cel` a `K`) no es solo un factor | a (baja) | **Pendiente, anterior a este cambio** |
| Cinco defectos sobreviven: signo con un dígito, lugares del segundo operando de una resta, receptor sobrescrito, lugares con límite, cifras de un cero sin límite | b (media) | **Aceptado:** un caso para cada uno; K531–K535 |
| Si `Add` escribiera el texto, el test del límite pediría 1 GB | b (media) | **Aceptado:** se comprueba antes con 2^17 cifras (K540) |
| `E` mayúscula, `0.0e3 + 12.34` y redondeo por `float64` en la rama gruesa | b (baja) | **Aceptado:** casos y K536 |

### Ronda 2 (dos Codex, 2027-01-01, sobre lo corregido)

Confirmado: el atajo no cambia ningún texto (432 comparaciones con un oráculo independiente) y los cinco defectos de la ronda 1
se detectan.

| Hallazgo | Revisor | Resolución |
|---|---|---|
| La comparación previa al límite también se desborda en 32 bits | a (media) | **Aceptado:** la cuenta va en `int64` (K539) |
| El atajo busca el exponente, que puede costar más que dividir (1,7 MB contra 331 KB) | a | **Aceptado:** compara longitudes en bits, sin asignar memoria (K541) |
| El ejemplo del godoc de `SignificantFigures` debe decir `m` a `m` | a (baja) | **Aceptado** |
| Un `Add` que escribiera el texto solo al pasar el límite evade la comprobación previa | b (alta) | **Rechazado:** el código ya no tiene esa rama, y cubrirlo exige un límite configurable solo para el test |
| Ningún caso tiene más lugares que el límite y menos cifras | b (media) | **Aceptado:** K542 |
| Los topes de memoria fallan si otra rutina asigna a la vez | b (baja) | **Rechazado:** esos tests no son paralelos; 80 repeticiones normales y 80 con `-race` pasaron |
| K538 no cubría la mitad exacta | b (baja) | **Aceptado:** `1.5e3 - 1.45e3` |

### Ronda 3 (dos Codex, 2027-01-01, sobre lo corregido)

604 604 casos coinciden con un oráculo independiente y el atajo quedó demostrado. Es la última ronda: las dos correcciones de
abajo no las volvió a ver un revisor.

| Hallazgo | Revisor | Resolución |
|---|---|---|
| En 32 bits el `+2` del atajo se desborda con un numerador de 2^31 - 1 bits (simulado) | a (media) | **Aceptado:** el 2 pasa al otro lado; es la misma condición |
| `figuresForPlaces` con `MaxInt` lugares se desborda en 64 bits | a, b (baja) | **Rechazado:** ninguna operación pública llega a ese valor |
| La constante del atajo puede cambiar sin que un test lo note | b (media) | **Aceptado:** `1.0e2 - 95` → `"1e1"` (K543) |
| `<` por `<=`, u omitir la otra longitud, solo cuestan más memoria y no se detectan | b (media) | **Aceptado:** resto 2^99997 (K544, K545) |

### Cierre (2027-01-01)

`make check`, `make sweep` y `make check-packages` en verde; las 566 mutaciones dan lo esperado, K509–K545 incluidas
(`scripts/mutations.py`).

Al rebasar sobre v4.7.0 pasó de 032 a 033 y sus mutaciones de K494–K530 a K509–K545, porque el plan de componer unidades ya
usaba esos números. Las cifras de arriba son de antes del rebase; después se repitieron `make check`, `make sweep`,
`make check-packages` y las 37 mutaciones propias.
