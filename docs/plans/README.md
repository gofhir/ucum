# Punto de reanudación

**Incremento activo:** [033 — la precisión de una suma](033-decimal-sum-precision.md), rama `fix/decimal-declared-precision`: implementado y revisado el 2027-01-01, falta publicarlo. Cerrados:
- [032 — componer la unidad de un producto](032-compose-unit.md): cerrado e integrado el 2027-01-01 (#139);
  code review convergido en la ronda 3 (§14); después, un test inestable corregido (#141, §15). Sale en v4.7.0 (#140).
- [031 — `Decimal.String` pierde el valor](031-decimal-string-value.md):
  cerrado e integrado el 2027-01-01 (#137); code review convergido en la ronda 2 (§8 y §9).
- [030 — el prefijo más largo ante un corchete](030-prefix-before-bracket.md):
  cerrado e integrado el 2026-12-30 (#134); code review convergido en la ronda 2 (§10 y §11).
- [029 — un entero en lugar de una unidad es positivo y sin signo](029-positive-integer.md):
  cerrado e integrado el 2026-12-30 (#132); la ronda 3 del code review no convergió (solo tests) y el usuario
  aprobó corregir y cerrar sin cuarta ronda (§10 y §11).
- [028 — las formas de una propiedad salen de sus unidades](028-property-by-unit.md):
  cerrado e integrado el 2026-12-29 (#130); la ronda 3 del code review no convergió (solo tests) y el usuario
  aprobó corregir y cerrar sin cuarta ronda (§10 y §11).
- [027 — una definición que usa una escala especial se lee como un código](027-special-in-definition.md):
  cerrado el 2026-12-28 e integrado el 2026-12-29 (#128); la ronda 3 del code review no convergió (solo tests) y el usuario
  aprobó corregir y cerrar sin cuarta ronda (§9 y §10).
- [026 — el coeficiente de una escala especial es un número](026-special-coefficient.md):
  cerrado e integrado el 2026-12-28 (#126); code review convergido en la ronda 3.
- [025 — no reducir lo que solo se redondea](025-unreduced-quotient.md):
  cerrado e integrado el 2026-12-28 (#124); la ronda 3 del code review no convergió y el
  usuario aprobó corregir y cerrar sin cuarta ronda (§10 y §11).
- [024 — una cota al tamaño de los valores exactos](024-value-bound.md):
  cerrado e integrado el 2026-12-27 (#122); la ronda 3 del code review no convergió y el
  usuario eligió corregir y cerrar sin cuarta ronda (§11 «Cierre»).
- [019 — el costo de los racionales exactos sin cota](019-exact-cost.md):
  achicado por decisión del usuario (2026-11-16); cerrado e integrado el 2026-12-02
  (#119); code review convergido en la ronda 3 (§3k), corrección del barrido tras el CI
  (§3l). El tope de tamaño queda para un rediseño (§10).
- [023 — los valores del XML se leen sin gramática](023-strict-xml-values.md):
  cerrado e integrado el 2026-11-17 (#117); code review convergido en la ronda 2.
- [022 — entradas de dos códigos](022-two-code-inputs.md):
  cerrado e integrado el 2026-11-16 (#114); code review convergido en la ronda 3, con
  `Add`/`Sub` como en v4.5.1 por decisión del usuario.
- [021 — `Log10Rat` cuadrático](021-log10rat.md):
  cerrado e integrado el 2026-11-14 (#112); la ronda 3 del code review no convergió y el
  usuario eligió probar el cociente directamente.
- [020 — `fhir.Decimal` cuadrático en el exponente decimal](020-decimal-string.md):
  cerrado e integrado el 2026-11-07 (#108).
- [018 — el exponente canónico desborda `int` sin error](018-exponent-overflow.md):
  cerrado e integrado el 2026-11-06 (#105).
- [017 — una definición compartida se expande una vez](017-definition-dag.md):
  cerrado e integrado el 2026-11-05 (#102).
- [016 — un prefijo o una unidad de valor 0 dividen por cero](016-zero-prefix.md):
  cerrado e integrado el 2026-11-04 (#98).
- [015 — un factor canónico negativo en la vía log10](015-negative-factor.md):
  cerrado e integrado el 2026-11-03 (#95).
- [014 — un ángulo fuera de (-π/2, π/2) hacia una escala de tangente](014-tan-domain.md):
  cerrado e integrado el 2026-11-02 (#92).
- [013 — un valor negativo en una escala de raíz cuadrada](013-sqrt-negative.md):
  cerrado e integrado el 2026-11-02 (#88).
- [012 — las escalas de temperatura en la vía float64](012-offset-float.md):
  cerrado e integrado el 2026-11-02 (#85).
- [011 — un solo redondeo con el factor de la unidad (#75, opción B)](011-log-factor.md):
  cerrado e integrado el 2026-11-02 (#82).
- [010 — potencia exacta cuando el intermedio no es normal (#75)](010-log-nonnormal.md):
  cerrado e integrado el 2026-10-31 (#79).
- [009 — potencia exacta en las escalas logarítmicas (#75)](009-log-pow.md):
  cerrado e integrado el 2026-10-30 (#76).
- [008 — `CanonicalKey` acepta NaN y ±Inf (#55)](008-nonfinite-key.md):
  cerrado e integrado el 2026-10-29 (#72).
- [007 — aliasing de `*big.Rat` sin test (#56)](007-exact-aliasing.md):
  cerrado e integrado el 2026-10-28 (#70).
- [006 — la caché retiene la entrada (#61)](006-cache-key-retention.md):
  cerrado e integrado el 2026-10-28 (#68).
- [005 — llaves anidadas en una anotación (#65)](005-nested-braces.md):
  cerrado e integrado el 2026-10-28 (#67).
- [004 — espacio dentro de una anotación (PR #52)](004-annotation-space.md):
  cerrado e integrado el 2026-10-28 (#64).
- [003 — resultados fuera de `float64` (#59)](003-float-range.md):
  cerrado e integrado el 2026-10-28 (#62).
- [001 — `CanonicalKey` exacto (issue #54)](001-canonicalkey-exact.md):
  cerrado e integrado el 2026-10-26 (#57).
- [002 — Comparación ejecutable contra Ucum-java](002-compare-java.md):
  cerrado e integrado el 2026-10-27 (#60).

**Próximo paso:** merge del 033 (PR #142, rebasado sobre v4.7.0) y release; los hace el usuario. Después, elegir el siguiente. Pendiente menor: el README dice que una conversión multiplica por un factor exacto, y `Cel` a `K` además suma un desplazamiento. La máquina la usan varios proyectos a la vez: toda corrida pasa por `~/.claude/bin/polite.sh` (`light` o `heavy`), que espera a que baje la carga y comparte turno. Falta avisar a la sesión de fhirpath que el entero 0 y los enteros con signo se rechazan desde v4.6.5 (el 2026-12-30 no estaba abierta; conoce hasta v4.6.1). Candidatos, reproducidos en v4.6.3 (028 §6), todos solo con XML propios: `IsComparable`/`Convert` por texto (con las 48 bases oficiales no hay ningún choque de texto, medido el 2026-12-31), `rad` de las tangentes por texto y códigos repetidos; y (029 §6) la posición de un error dentro de una definición y los símbolos con dígitos antes de un corchete (`2[tag]`), y un prefijo con corchete en el código, que se carga aunque §5 lo prohíbe (030 §6). Mutaciones: entre rondas, solo las afectadas (`MUTATIONS_ONLY`); todas, una vez, al cierre (así se hizo en 025). El entero 0, reportado por fhirpath el 2026-12-27, se rechaza desde el 029. CI tiene el job «Sweep» (`make sweep`, cerca de 1 min, en paralelo con Test). Pendiente de 023: la cota de tamaño de la mantisa no existe (crece con el XML del llamador, sin amplificación). Pendientes de 022 §7: dos códigos iguales se expanden dos veces (`IsComparable(exp, exp)`, 2.7 s) y `ValidateCanonicalUnits` (a propósito). Go mínimo 1.26 desde el 2026-11-09 (las dos versiones con soporte, 1.26 y 1.27; CI con 1.26 y stable). Pendientes de 021 §7: el doble redondeo de `Log10Rat` (puede errar en un ulp; arreglarlo cambia la salida) y `Float.Quo` n^1.5 con num ≫ den. Candidato, además de los de abajo: la precisión declarada de `fhir.Decimal` en sumas (031 §4). Pendiente (020 §7), parte de eso, alcanza la API pública sin XML propio: `fhir.Decimal` 9.5 con una cifra da `"10"`, y 10 con una cifra da `"1e1"` (reproducido en v4.6.6). El `CanonicalKey` lento de un `Exact` diminuto (020 §10) lo resolvió `MaxInputBits` (024): 1e-999999 da `ErrValueTooLarge` en microsegundos (medido el 2026-12-31). 019 bajó `'1000.'1000.'1000.'1000.'1000` (29 bytes, XML oficial) de 1.8 s a 0.68 s; 024 le puso cota (`MaxValueBits`, `ErrValueTooLarge`). `Validate`/`Analyze` de una unidad cíclica no es un defecto (2026-11-05): `Validate` es sintáctico por diseño y toda definición rota de un XML propio (ciclo, unidad desconocida, sintaxis) se detecta al canonicalizar; validarlas al cargar costaría ~40 % de `New` (0.71 ms sobre 1.74 ms) y cambiaría el contrato, documentado en el README. Token de release-please (2026-11-05): evaluado y postergado, el truco de cerrar y reabrir cuesta un comando por release; retomar con una GitHub App si las releases dejan de ser manuales o se suman repos. Un PR de release-please no dispara el CI (lo abre `GITHUB_TOKEN`) y el ruleset lo bloquea: cerrarlo y reabrirlo lo dispara (#93). Pendientes sin issue: el signo del cero (010 §10; 011 §12); los de 014 §6 (tangente a tangente, ángulo diminuto); las citas de temperatura de 012 dicen §21-22 y los orígenes están en §30 ■4 y §43 (013 §6); los límites de 012 §6. v4.4.11 publicada el 2026-11-09 (#109); v4.5.0 (Go 1.26, #110) el 2026-11-14 (#111); v4.5.1 (021, #112) el 2026-11-15 (#113); v4.5.2 (022, #114) el 2026-11-16 (#115); v4.5.3 (023, #117) el 2026-11-17 (#118); v4.5.4 (019, #119) el 2026-12-04 (#121); v4.6.0 (024, #122) el 2026-12-27 (#123); v4.6.1 (025, #124) el 2026-12-28 (#125); v4.6.2 (026, #126) el 2026-12-28 (#127); v4.6.3 (027, #128) el 2026-12-29 (#129); v4.6.4 (028, #130) el 2026-12-30 (#131); v4.6.5 (029, #132) el 2026-12-30 (#133); v4.6.6 (030, #134) el 2026-12-30 (#135); v4.6.7 (031, #137) el 2027-01-01 (#138); el ruleset de `main` exige «Test (Go 1.26)» en vez de 1.24 y 1.25. CI y `make check` usan golangci-lint 2.15.0 (`GOLANGCI_LINT_VERSION`). Los defectos de Ucum-java quedaron
redactados en [002-java-issues.md](002-java-issues.md), sin publicar.
Issues abiertos: ninguno propio (#75 cerrado por 011; PR #53 espera a su autor).
**Integrado:** PR #137, *rebase and merge* en `main` (2027-01-01): `fix:` (plan 031, `Decimal.String` conserva el valor);
sale en v4.6.7 (#138, publicada el 2027-01-01). PR #134, *rebase and merge* en `main` (2026-12-30): `fix:` (plan 030, el prefijo más largo ante un corchete);
sale en v4.6.6 (#135, publicada el 2026-12-30). PR #132, *rebase and merge* en `main` (2026-12-30): `fix:` (plan 029, enteros positivos y sin signo);
sale en v4.6.5 (#133, publicada el 2026-12-30). PR #128, *rebase and merge* en `main` (2026-12-29): `fix:` (plan 027, una escala especial en una definición);
sale en v4.6.3 (#129, publicada el 2026-12-29). PR #126, *rebase and merge* en `main` (2026-12-28): `fix:` (plan 026, coeficiente de una escala especial);
sale en v4.6.2 (#127, publicada el 2026-12-28). PR #88, *rebase and merge* en `main` (2026-11-02): `fix:` (plan 013, negativos en `sqrt`) y `ci:` (golangci-lint 2.15.0);
sale en v4.4.5 (#89, publicada el 2026-11-02). PR #85, *rebase and merge* en `main` (2026-11-02): `fix:` (plan 012, temperatura en la vía float64);
sale en v4.4.4 (#86, publicada el 2026-11-02). PR #82, *rebase and merge* en `main` (2026-11-02): `fix:`; cierra #75 (opción B);
sale en v4.4.3 (#83, publicada el 2026-11-02). PR #79, *rebase and merge* en `main` (2026-10-31): `fix:`; refiere #75 (tramo no normal);
sale en v4.4.2 (#80, publicada el 2026-10-31). PR #76, *rebase and merge* en `main` (2026-10-30): `fix:` y
`docs:`; refiere #75 (opción A); sale en v4.4.1. PR #72, *rebase and merge* en `main` (2026-10-29): `feat(fhir)`
y `docs:`; cierra #55; sale en v4.4.0 (#73, publicada el 2026-10-29). PR #70, *rebase and merge* en `main` (2026-10-28): `d73d3b9`
(`fix:`), `94f1415` (`docs:`) y `2368b6f`; cierra #56; sale en v4.3.5 (#71,
publicada el 2026-10-28). PR #68, squash `672635f` en `main` (2026-10-28), cierra #61;
sale en v4.3.4 (#69, publicada el 2026-10-28). PR #67, squash `cd0d2bd` en `main` (2026-10-28), cierra #65;
sale con #64 en v4.3.3 (#66, publicada el 2026-10-28). PR #64, *rebase and merge* en `main` (2026-10-28): `bd014cb`
(kaptinlin), `41e983d` y `c93f36d`; cierra #52. PR #57, squash `9691ced` en `main` (2026-10-26), cierra #54;
publicado como v4.3.1 (#58). PR #60, squash `30048dc` en `main`
(2026-10-27); es `test:`, no genera release. PR #62, squash `959d6b1` en
`main` (2026-10-28), cierra #59; publicado como v4.3.2 (#63). PR #49
(actions, con `govulncheck` en Go estable), squash `c178b4c` (2026-10-28).
**Decisiones pendientes del usuario:** ejecutar ucum-lhc 8.0.1 o no. #53 espera un issue de diseño del autor. Java lo
ejecuta el usuario (`make java-dump`).
**Evidencia:** 001 a 005 en [`evidence/`](evidence/).
