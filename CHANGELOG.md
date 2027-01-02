# Changelog

## [4.7.1](https://github.com/gofhir/ucum/compare/v4.7.0...v4.7.1) (2027-01-02)


### Bug Fixes

* show sums with the decimal places of the coarsest addend ([b6beb9e](https://github.com/gofhir/ucum/commit/b6beb9ee615e09665de9945fa5708dd07f152e5d))

## [4.7.0](https://github.com/gofhir/ucum/compare/v4.6.7...v4.7.0) (2027-01-02)


### Features

* compose the unit of a product or a quotient in the operands' atoms ([#139](https://github.com/gofhir/ucum/issues/139)) ([c6cf086](https://github.com/gofhir/ucum/commit/c6cf0864352c28e14493f5f35fde0960c406341a))

## [4.6.7](https://github.com/gofhir/ucum/compare/v4.6.6...v4.6.7) (2027-01-01)


### Bug Fixes

* keep the value of decimals with unlimited precision ([44732df](https://github.com/gofhir/ucum/commit/44732df80cd6acfddc11b037cce8eeddc0c3e95e))

## [4.6.6](https://github.com/gofhir/ucum/compare/v4.6.5...v4.6.6) (2026-12-30)


### Bug Fixes

* take the longest prefix before a square bracket ([8c01ea3](https://github.com/gofhir/ucum/commit/8c01ea300f9e248257fa1dcb4d0de371540bd1ab))

## [4.6.5](https://github.com/gofhir/ucum/compare/v4.6.4...v4.6.5) (2026-12-30)


### Bug Fixes

* reject a zero or signed integer in place of a unit ([ec32349](https://github.com/gofhir/ucum/commit/ec323493c1e2e0149243dfa8aba2febc7490361f))

## [4.6.4](https://github.com/gofhir/ucum/compare/v4.6.3...v4.6.4) (2026-12-30)


### Bug Fixes

* describe a property by its units, not by their codes ([323f3d4](https://github.com/gofhir/ucum/commit/323f3d445f1a6a5c493e733a176ade451d74a51b))

## [4.6.3](https://github.com/gofhir/ucum/compare/v4.6.2...v4.6.3) (2026-12-29)


### Bug Fixes

* read a special unit in a definition as a code does ([6436232](https://github.com/gofhir/ucum/commit/643623207e593421ec20424d42cf2ccf94956811))

## [4.6.2](https://github.com/gofhir/ucum/compare/v4.6.1...v4.6.2) (2026-12-28)


### Bug Fixes

* read the coefficient of a special unit as a number ([6b54ca0](https://github.com/gofhir/ucum/commit/6b54ca0185ef46901ef91c3645ed4684f32d1196))

## [4.6.1](https://github.com/gofhir/ucum/compare/v4.6.0...v4.6.1) (2026-12-28)


### Performance Improvements

* round large quotients without reducing them ([2ac709b](https://github.com/gofhir/ucum/commit/2ac709b3d40ef70de59d1b5af2ff4c94857a49e4))

## [4.6.0](https://github.com/gofhir/ucum/compare/v4.5.4...v4.6.0) (2026-12-27)


### Features

* bound the size of exact values ([d8149ab](https://github.com/gofhir/ucum/commit/d8149aba68f364b0a7bb13064b5f9ef2a32e3be5))

## [4.5.4](https://github.com/gofhir/ucum/compare/v4.5.3...v4.5.4) (2026-12-02)


### Performance Improvements

* cut the cost of exact multiplication, division and powers ([33b9bdf](https://github.com/gofhir/ucum/commit/33b9bdf19009521ab695e44cd2751fdc92a4c750))

## [4.5.3](https://github.com/gofhir/ucum/compare/v4.5.2...v4.5.3) (2026-11-17)


### Bug Fixes

* read the value literals of the definitions with a strict grammar ([40d3b53](https://github.com/gofhir/ucum/commit/40d3b539e0b8eae63ed362679006926f897ab8ce))

## [4.5.2](https://github.com/gofhir/ucum/compare/v4.5.1...v4.5.2) (2026-11-16)


### Bug Fixes

* parse both codes before expanding either in two-code entry points ([5525b78](https://github.com/gofhir/ucum/commit/5525b78ec88c9182a658df987f0ae9789a1ba65b))

## [4.5.1](https://github.com/gofhir/ucum/compare/v4.5.0...v4.5.1) (2026-11-15)


### Bug Fixes

* compute Log10Rat in subquadratic time ([3d4ffe0](https://github.com/gofhir/ucum/commit/3d4ffe06ee029fbb4e4ed1f857f35f270c337c98))

## [4.5.0](https://github.com/gofhir/ucum/compare/v4.4.11...v4.5.0) (2026-11-14)


### Features

* require Go 1.26, the oldest release still supported ([1c2290b](https://github.com/gofhir/ucum/commit/1c2290bf06fc7a2265d256996b91c39a3a92ef0d))

## [4.4.11](https://github.com/gofhir/ucum/compare/v4.4.10...v4.4.11) (2026-11-09)


### Bug Fixes

* render fhir decimals in time linear in their exponent ([f6f5cc8](https://github.com/gofhir/ucum/commit/f6f5cc86530531c5973b8cebf461cbeeb3fb23d5))

## [4.4.10](https://github.com/gofhir/ucum/compare/v4.4.9...v4.4.10) (2026-11-06)


### Bug Fixes

* report canonical exponents that overflow int ([ae93f6a](https://github.com/gofhir/ucum/commit/ae93f6a266ff495a18356928590d93aeff53ed4e))

## [4.4.9](https://github.com/gofhir/ucum/compare/v4.4.8...v4.4.9) (2026-11-05)


### Bug Fixes

* expand each unit definition once per service ([109fc52](https://github.com/gofhir/ucum/commit/109fc52c29f8bbc81e9336954d9394bfa70a2870))

## [4.4.8](https://github.com/gofhir/ucum/compare/v4.4.7...v4.4.8) (2026-11-04)


### Bug Fixes

* return ErrDivisionByZero for a zero-value prefix instead of panicking ([d721ec8](https://github.com/gofhir/ucum/commit/d721ec82e95683b5f6f9cf4e88b6fff992936edd))

## [4.4.7](https://github.com/gofhir/ucum/compare/v4.4.6...v4.4.7) (2026-11-03)


### Bug Fixes

* keep the sign of a negative canonical factor on the log10 path ([e061b4d](https://github.com/gofhir/ucum/commit/e061b4d126ea214a58f87d233ee688f5fd9558f6))

## [4.4.6](https://github.com/gofhir/ucum/compare/v4.4.5...v4.4.6) (2026-11-03)


### Bug Fixes

* reject an angle outside (-π/2, π/2) for a tangent scale ([3e7c658](https://github.com/gofhir/ucum/commit/3e7c658ff899ff25a2430a2bebf01cf915521fa2))

## [4.4.5](https://github.com/gofhir/ucum/compare/v4.4.4...v4.4.5) (2026-11-02)


### Bug Fixes

* reject a negative value on a square-root scale with ErrOutOfDomain ([72ea42e](https://github.com/gofhir/ucum/commit/72ea42e809d48640e1c24b3565ab2ddb92e32e08))

## [4.4.4](https://github.com/gofhir/ucum/compare/v4.4.3...v4.4.4) (2026-11-02)


### Bug Fixes

* round temperature scales once from their exact value on the float64 path ([65889c1](https://github.com/gofhir/ucum/commit/65889c18b19d92edc8fcb884ca7c1af87f832acb))

## [4.4.3](https://github.com/gofhir/ucum/compare/v4.4.2...v4.4.3) (2026-11-02)


### Bug Fixes

* round log scales once with the unit's factor ([54c0ff1](https://github.com/gofhir/ucum/commit/54c0ff1de67e3efff8b611949b3691138e34e444))

## [4.4.2](https://github.com/gofhir/ucum/compare/v4.4.1...v4.4.2) (2026-10-31)


### Bug Fixes

* round log scales once when the intermediate is not a normal float64 ([a478c84](https://github.com/gofhir/ucum/commit/a478c84bddaa61612c2044cf84c3e0784e2cb2d7))

## [4.4.1](https://github.com/gofhir/ucum/compare/v4.4.0...v4.4.1) (2026-10-30)


### Bug Fixes

* map integer exponents of log scales through the exact power ([54fe288](https://github.com/gofhir/ucum/commit/54fe288cc790fdfa59b4d23ec85983d3d2a962d2))

## [4.4.0](https://github.com/gofhir/ucum/compare/v4.3.5...v4.4.0) (2026-10-29)


### Features

* **fhir:** reject non-finite values with ErrNotFinite ([6e7acd7](https://github.com/gofhir/ucum/commit/6e7acd7852fc6263653fa13af7fca579a3e59b87))

## [4.3.5](https://github.com/gofhir/ucum/compare/v4.3.4...v4.3.5) (2026-10-29)


### Bug Fixes

* copy Quantity.Exact before CanonicalKey hands it to the service ([d73d3b9](https://github.com/gofhir/ucum/commit/d73d3b9abd59d753e308dd8ed1e57abec54e8fea)), closes [#56](https://github.com/gofhir/ucum/issues/56)

## [4.3.4](https://github.com/gofhir/ucum/compare/v4.3.3...v4.3.4) (2026-10-29)


### Bug Fixes

* copy cache keys so a sliced code does not retain the caller's input ([#68](https://github.com/gofhir/ucum/issues/68)) ([672635f](https://github.com/gofhir/ucum/commit/672635f57fa8d9528bac34f077d61591fbb52c3a))

## [4.3.3](https://github.com/gofhir/ucum/compare/v4.3.2...v4.3.3) (2026-10-28)


### Bug Fixes

* reject a curly brace nested inside an annotation ([#67](https://github.com/gofhir/ucum/issues/67)) ([cd0d2bd](https://github.com/gofhir/ucum/commit/cd0d2bd8e2aee4966343ccb0ba37029a2c8b8ef5))
* reject spaces inside unit annotations ([bd014cb](https://github.com/gofhir/ucum/commit/bd014cb9e54553f77d3c48e7affe0bd4049ddaa8))

## [4.3.2](https://github.com/gofhir/ucum/compare/v4.3.1...v4.3.2) (2026-10-28)


### Bug Fixes

* report results outside the range of float64 as errors ([#62](https://github.com/gofhir/ucum/issues/62)) ([959d6b1](https://github.com/gofhir/ucum/commit/959d6b1d82ae92ad91751ede23c1912262116454)), closes [#59](https://github.com/gofhir/ucum/issues/59)

## [4.3.1](https://github.com/gofhir/ucum/compare/v4.3.0...v4.3.1) (2026-10-26)


### Bug Fixes

* CanonicalKey uses Quantity.Exact as given and rounds once ([#57](https://github.com/gofhir/ucum/issues/57)) ([9691ced](https://github.com/gofhir/ucum/commit/9691ced3751286d34a963aa8635af2dbc09d8df5)), closes [#54](https://github.com/gofhir/ucum/issues/54)

## [4.3.0](https://github.com/gofhir/ucum/compare/v4.2.0...v4.3.0) (2026-10-16)


### Features

* Multiply and Divide write the result in the operands' own units ([#50](https://github.com/gofhir/ucum/issues/50)) ([00124e9](https://github.com/gofhir/ucum/commit/00124e9e575c6493c17f6c05c7f2e419d0fab283))

## [4.2.0](https://github.com/gofhir/ucum/compare/v4.1.0...v4.2.0) (2026-08-03)


### Features

* bound code size so a short string cannot exhaust the process ([fde2013](https://github.com/gofhir/ucum/commit/fde2013e2e98d1f81ced37fcefd4f1aade7c21ca))
* bound the parse cache, which caller input could grow without limit ([cf7cf3c](https://github.com/gofhir/ucum/commit/cf7cf3c64c4eee84bde264e2d7be7fd4abc79312))
* close the three gaps against Java and FHIRPath ([db0a63b](https://github.com/gofhir/ucum/commit/db0a63b545e50e7ae44443270713485f0c71615e))
* export ErrDivisionByZero, and report where a code broke ([22275c7](https://github.com/gofhir/ucum/commit/22275c70fa08251bd478f6bcc4ca546559487998))


### Bug Fixes

* apply a special unit's prefix to the function argument, per §22.4 ([35a2111](https://github.com/gofhir/ucum/commit/35a21119fde531cca77c98a793e54419dda96646))
* look through parentheses in ValidateInProperty, and pin the gradient reading ([73e64e8](https://github.com/gofhir/ucum/commit/73e64e832fdb5435cc09d2de181392573bdea777))

## [4.1.0](https://github.com/gofhir/ucum/compare/v4.0.0...v4.1.0) (2026-08-01)


### Bug Fixes

* **fhir:** allow wk, d, h and min in date/time arithmetic ([#45](https://github.com/gofhir/ucum/issues/45)) ([57bbd3f](https://github.com/gofhir/ucum/commit/57bbd3f563db7c5a83db9f9a4f5b5fa6be0cde5b))

  `AllowedInDateTimeArithmetic` rejected four units that the official conformance suite accepts. From `FHIR/fhir-test-cases`, `r4/fhirpath/tests-fhir-r4.xml`, where an expression without `invalid=` must evaluate without error:

  ```
  valid    @1973-12-25 + 1 'd'      valid    + 1 'wk'    valid  + 1 'min'   valid  + 1 'h'
  INVALID  @1973-12-25 + 1 'mo'     INVALID  + 1 'a'
  ```

  Only `'a'` and `'mo'` are rejected, and the reason is not magnitude: those are the two units whose calendar length varies. A week is above seconds and is exactly seven days in both systems, so it is allowed.

  The specification's prose says otherwise — an error is signalled for "a definite-quantity duration above seconds" — but the suite is what conformance is measured against, and its rule is also the one that holds up.

  **This is a behavioural change, and deliberately not a major release.** The previous answer was a bug that contradicted the suite, so no caller can reasonably have depended on it, and nothing in the API surface moves. A `wk`, `d`, `h` or `min` that was rejected before is now accepted. `CalendarEquivalentOf` is unchanged.

  Reported by the [gofhir/fhirpath](https://github.com/gofhir/fhirpath) engine while upgrading.

## [4.0.0](https://github.com/gofhir/ucum/compare/v3.3.0...v4.0.0) (2026-08-01)


### Migration

The import path changes, as it does for every Go major:

```go
import "github.com/gofhir/ucum/v4"
import "github.com/gofhir/ucum/v4/fhir"
```

The only behavioural change is `fhir.Decimal.String`, and only for a value whose declared precision is coarser than its integer part:

```go
d := fhir.NewDecimal(big.NewRat(150, 1), 2)
d.String()   // v4: "1.5e2"     v3: "150"
```

Plain notation could not express two significant figures of 150 — `"150"` claims three — so it now renders in scientific notation, which re-parses back to the same value and precision. Values whose precision fits in plain notation are unchanged, so `1.50` still renders `"1.50"` and `150` at three figures still renders `"150"`.

Everything else is additive: `Mul`, `Div`, `Add` and `Sub` on `fhir.Decimal` are new, and the rest of the API is untouched.

### ⚠ BREAKING CHANGES

* **fhir:** Decimal.String returns scientific notation for a value whose declared precision is coarser than its integer part. It previously returned plain notation, overstating the precision.

### Features

* **fhir:** propagate precision through arithmetic, and render it honestly ([#42](https://github.com/gofhir/ucum/issues/42)) ([b97722f](https://github.com/gofhir/ucum/commit/b97722f4d0e4fff1a3e70285480d5d73ee872540))

  `Decimal` gains `Mul`, `Div`, `Add` and `Sub`, propagating precision by the rules of measurement — which differ between the two families and are easy to conflate:

  ```go
  a, _ := fhir.ParseDecimal("1.23")
  b, _ := fhir.ParseDecimal("4.5")

  a.Mul(b).String()   // "5.5"  significant figures: the smaller count wins
  a.Add(b).String()   // "5.7"  decimal places: the coarser addend wins
  ```

  A sum is only as resolved as its coarsest addend, so `1.23 + 4.5` is `5.7` and not `5.73`. The value underneath stays exact throughout — `1.0 / 3.0` holds `1/3` — and only the rendering is rounded. An operand written without a decimal point has unlimited precision and does not constrain the result.


### Bug Fixes

* move the module path to /v4 ahead of the major release ([#44](https://github.com/gofhir/ucum/issues/44)) ([9d1348e](https://github.com/gofhir/ucum/commit/9d1348e6da21e221b3abefee21eaeccd4cd7dbc1))

## [3.3.0](https://github.com/gofhir/ucum/compare/v3.2.0...v3.3.0) (2026-08-01)


### Features

* support UCUM's case-insensitive vocabulary ([#40](https://github.com/gofhir/ucum/issues/40)) ([a435a8f](https://github.com/gofhir/ucum/commit/a435a8f8617d1fae1593f7fe9c9a6b05bc20adf1))

  UCUM defines a case-insensitive variant of every symbol and calls the two variants incompatible. Only the case-sensitive half was implemented; `NewCaseInsensitive` and `NewCaseInsensitiveFromReader` provide the other.

  ```go
  cs, _ := ucum.New()                  // case-sensitive: what FHIR uses
  ci, _ := ucum.NewCaseInsensitive()

  cs.Canonical(1, "G")   // Gauss
  ci.Canonical(1, "G")   // gram
  ```

  The vocabularies are chosen at construction and never mixed — that example is why. Within the case-insensitive variant case carries no meaning, so `MG/DL`, `mg/dl` and `Mg/Dl` are one code. Nothing changes for existing callers: `New` still resolves the case-sensitive vocabulary, which is what FHIR uses.

  Canonical forms are reported in case-sensitive codes in both variants, so a canonical form remains a stable comparison key regardless of which vocabulary produced it. Two pairs cannot be told apart case-insensitively: `l`/`L`, which are synonyms, and `[iU]`/`[IU]`, which are distinct arbitrary units — a consequence of that variant being, as the specification puts it, the greatest common denominator.

  With this the package covers the standard's vocabulary in full: every one of the 305 defined units resolves in both variants, verified by a self-check rather than assumed.

## [3.2.0](https://github.com/gofhir/ucum/compare/v3.1.0...v3.2.0) (2026-08-01)


### Features

* report which UCUM release the definitions declare, and self-check them ([#36](https://github.com/gofhir/ucum/issues/36)) ([16df466](https://github.com/gofhir/ucum/commit/16df466684d62bb9845b11eb8e00f3e5240ac5cc))

  The definitions declare a version, a revision and a release date, and all three were parsed and then unreachable. `Definitions()` on the new `Identified` interface returns them, so a consumer that has to state which UCUM release it implements — a FHIR server declaring the version of the code system it supports — can read them, and one using `NewFromReader` can tell what it just loaded.

  ```go
  defs := svc.(ucum.Identified).Definitions()
  defs.Version       // "2.2"
  defs.RevisionDate  // "2024-06-17"
  ```

  It is a separate interface rather than a method on `Service` deliberately: a method there would break every implementation of that interface and force a major version, making every consumer edit an import path for the sake of a getter.

  The definitions are also now self-checked, the equivalent of `validateUCUM()` in the Java reference. All 305 defined units validate and canonicalize, all 7 base units resolve to themselves, and all 24 prefixes apply and scale by the right factor. That matters because taking up a new UCUM release means replacing `ucum-essence.xml` wholesale — its license forbids editing it — and this is what catches a unit that stopped resolving.

### Tests

* the failure paths of the public API are now covered, checking that an error names the code at fault rather than merely that a line executes. No bugs surfaced; the behaviour is pinned in place rather than repaired. Coverage 90.2% to 92.7%.

## [3.1.0](https://github.com/gofhir/ucum/compare/v3.0.0...v3.1.0) (2026-08-01)


### Features

* **fhir:** model decimal precision, and add LICENSE and NOTICE ([#33](https://github.com/gofhir/ucum/issues/33)) ([5b5f469](https://github.com/gofhir/ucum/commit/5b5f469afd3c94dee5016936bdc988aa754f3ed6))

  **`fhir.Decimal`** carries a value together with the precision its source declared, which FHIR requires implementations to preserve: `0.010` is a different value from `0.01` even though it is the same number, and neither a `float64` nor a `big.Rat` can express the difference.

  ```go
  d, _ := fhir.ParseDecimal("0.010")   // 2 significant figures
  out, _ := c.ConvertDecimal(d, "L", "mL")
  out.String()                         // "10", still 2 significant figures
  ```

  `ConvertDecimal` converts exactly and preserves the input's significant figures, since a unit conversion multiplies by an exactly known factor. It refuses the non-rational scales, where the result is an approximation.

### Licensing

* the repository now carries a **LICENSE** (BSD 3-Clause) and a **NOTICE**. It previously had neither, which left users without permission to use a published module, and left two obligations unmet: the BSD-3 notice for the `lexer.go` and `parser.go` ports from FHIR/Ucum-java, and the notices the UCUM 1.0 License requires for the embedded `ucum-essence.xml`. That licence also forbids modifying the file, which is recorded in NOTICE because it constrains how future UCUM releases are taken up.

## [3.0.0](https://github.com/gofhir/ucum/compare/v2.2.0...v3.0.0) (2026-08-01)


### Migration

The import path changes, as it does for every Go major:

```go
import "github.com/gofhir/ucum/v3"
import "github.com/gofhir/ucum/v3/fhir"
```

Then, in order of how likely they are to affect you:

1. **Codes that were accepted and should not have been now fail.** A prefix on a non-metric unit (`k[ft_i]`, `m[lb_av]`, `c[pi]`) is invalid per UCUM §11 ■1 and is rejected by `Validate`, `Convert` and `Canonical`. A special unit with an exponent (`Cel2`) or on a non-linear scale inside an algebraic term (`[pH]/L`, `B.m`) now returns an error rather than a number.

2. **Temperature gradients change value, because they were wrong.** `Convert(1, "[degF]/min", "K/min")` returned `1` and now returns `5/9`; `[degRe]` gradients change likewise. A rate of change in Fahrenheit was being converted as though a Fahrenheit degree were a kelvin. If you have stored results computed with the old behaviour, they are wrong by a factor of 1.8 (or 1.25 for Réaumur).

3. **The definitions model is no longer public.** `Model`, `Unit`, `BaseUnit`, `DefinedUnit`, `Prefix`, `UnitValue` and `FunctionDef` are internal, along with `UnitValue.Rat` and `Prefix.Rat`. Nothing could be built with them — no exported function accepted a `Model` — so the likely impact is nil. For exact numbers use `ExactService`, which resolves the whole definition chain.

Everything else is unchanged: `Service`, `ExactService`, `Pair`, `RatPair`, the error types and the constructors keep their shape.

### ⚠ BREAKING CHANGES

* Model, Unit, BaseUnit, DefinedUnit, Prefix, UnitValue and FunctionDef are no longer exported, along with UnitValue.Rat and Prefix.Rat.
* **special:** gradients in [degF] and [degRe] change value — they were wrong. Cel2, [degF]2, [pH]/L, B.m and similar now return an error.
* **parser:** codes combining a prefix with a non-metric atom no longer validate, and no longer convert or canonicalize. They were never valid UCUM.

### Bug Fixes

* move the module path to /v3 ahead of the major release ([#32](https://github.com/gofhir/ucum/issues/32)) ([df90ce9](https://github.com/gofhir/ucum/commit/df90ce9a23e114faf8d83992aeee50bd235ca6fb))
* **parser:** enforce UCUM §11, only metric atoms take a prefix ([#28](https://github.com/gofhir/ucum/issues/28)) ([80128f9](https://github.com/gofhir/ucum/commit/80128f906f1a6a052a7e07a94a78d9b3c7d58ef7))
* **special:** read every special-unit parameter from the definitions ([#30](https://github.com/gofhir/ucum/issues/30)) ([966c748](https://github.com/gofhir/ucum/commit/966c748de7424af2187e37d872345462df2537c7))


### Code Refactoring

* unexport the definitions model ([#31](https://github.com/gofhir/ucum/issues/31)) ([abd6d33](https://github.com/gofhir/ucum/commit/abd6d339ef6708f5e4ba2ea3d5bf851eecee165d))

## [2.2.0](https://github.com/gofhir/ucum/compare/v2.1.0...v2.2.0) (2026-08-01)


### Features

* add exact accessors for the model's numeric values ([#23](https://github.com/gofhir/ucum/issues/23)) ([c51681e](https://github.com/gofhir/ucum/commit/c51681e803b65a12ce9eea5476261b0b765f25bf))

  `UnitValue.Value` and `Prefix.Value` are exported fields typed with the unexported type `decimal`, so they could be read but not used — their only exported method formats to ten decimal places, rendering the milli prefix as `"0.0010000000"`. `UnitValue.Rat()` and `Prefix.Rat()` return the same numbers as exact `*big.Rat`, with a defensive copy and a nil-safe receiver.

  The fields are now marked `Deprecated` and will be unexported in the next major version, along with the rest of `Model`: no exported function accepts a `Model`, so it is inert and exists only to be inspected.


## [2.1.0](https://github.com/gofhir/ucum/compare/v2.0.2...v2.1.0) (2026-08-01)


### Features

* **fhir:** add a FHIR subpackage ([#20](https://github.com/gofhir/ucum/issues/20)) ([9ce2ef4](https://github.com/gofhir/ucum/commit/9ce2ef41b83b1d24586c4268ed87ad4005b77f4f))

  `github.com/gofhir/ucum/v2/fhir` carries the FHIR-specific rules a UCUM engine cannot infer. The root package is unchanged.

  - **ucum-common value set**, embedded from the published resource (version 5.0.0): `InCommonUnits`, `CommonDisplay`, `CommonCodes`. All 840 distinct codes are checked against the engine by a conformance test. The published resource lists 848 concepts but repeats eight codes.
  - **Calendar durations**: `CalendarEquivalentOf`, `MappedByFHIRQuantityConversion`, `AllowedInDateTimeArithmetic`, `IsDefiniteDuration`. FHIRPath pairs eight UCUM time units with calendar keywords and distinguishes equality from equivalence — only `s` and `ms` are equal, since a UCUM year is exactly 365.25 days. FHIR R5's implicit `Quantity` mapping is a narrower six codes, kept as a separate table.
  - **Quantity comparison**: `Comparator.Compare`, `Comparable` and `CanonicalKey`, for quantity search. Exact wherever the units allow, with a `float64` fallback for the non-rational scales. `Quantity.Exact` carries a FHIR decimal without float64 rounding, which matters because the float64 nearest `0.01` is not `1/100`.

  Every rule cites the specification it comes from. Where FHIR and UCUM disagree the disagreement is documented rather than resolved: FHIR R5's prose says UCUM defines a month as 30 days, while UCUM defines `mo` as a twelfth of a Julian year (30.4375 days), and this library follows UCUM.

### Documentation

* the repository now has a README, covering the exact API, the three classes of unit scale, the FHIR subpackage and the known limitations. Every snippet in it was compiled and run against the published module.

## [2.0.2](https://github.com/gofhir/ucum/compare/v2.0.1...v2.0.2) (2026-08-01)


### Bug Fixes

* **make ValidateInProperty resolve real properties** ([#15](https://github.com/gofhir/ucum/issues/15)) ([dda7f54](https://github.com/gofhir/ucum/commit/dda7f5482ca59b9f43db2d3a76f34e4650f13e0c))

  The method only worked for units canonicalizing to a single base unit with exponent 1. Everything else compared a canonical unit string against a property name, so it could never match: `ValidateInProperty("N", "force")` reported `has property "g.m.s-2"`, and `("L", "volume")`, `("mm[Hg]", "pressure")` and `("mol", "amount of substance")` failed the same way. It was exported with 0% test coverage.

  Behaviour changes in three ways. Units that genuinely have the requested property are now accepted — atomic units against the property UCUM declares for them, compound expressions dimensionally against the units that declare it (`m/s2` as acceleration, `kg.m/s2` as force, `g/L` as mass concentration). An atomic unit is judged *strictly* by its declared property, so `mol` is no longer accepted as a `fraction` even though both are dimensionless in UCUM. And an unknown property name is now an error rather than a silent mismatch.

  Properties cannot be resolved dimensionally alone: UCUM gives 15 canonical forms to more than one property — `"1"` to 11 of them, `"m"` to 4 — so the residual ambiguity for compound expressions is documented on the method.

## [2.0.1](https://github.com/gofhir/ucum/compare/v2.0.0...v2.0.1) (2026-08-01)


### Bug Fixes

* add the /v2 major version suffix to the module path ([#13](https://github.com/gofhir/ucum/issues/13)) ([442e6f4](https://github.com/gofhir/ucum/commit/442e6f443d1dc052b8d676a4feef7c8f8fc106a7))

## [2.0.0](https://github.com/gofhir/ucum/compare/v1.0.1...v2.0.0) (2026-08-01)


### ⚠ BREAKING CHANGES

* **Analyze** returns a different string for every input. It now renders the display format of the official HL7 test suite: `Analyze("m3.kg-1.s-2")` was `"meter3.kilogram-1.second-2"` and is now `"(meter ^ 3) * (kilogram ^ -1) * (second ^ -2)"`. It is a human-readable description rather than a parseable code, but anything asserting on or displaying it will see the change. `Analyze("")` also returns `"(unity)"` instead of an error, as the suite requires; `Validate("")` still rejects it.
* **Divide** is added to the `Service` interface, next to `Multiply`. Code that calls the interface is unaffected; code that *implements* `ucum.Service` — a test double, for instance — must add the method.
* **Arbitrary units** ([IU], [iU], [arb'U], ...) are now each their own dimension, as UCUM requires. Conversions and comparisons between different arbitrary units, or between an arbitrary unit and a dimensionless one, now fail instead of returning a meaningless number: `Convert(1, "[arb'U]", "[IU]")` was `1` and is now an error, and `IsComparable("[IU]", "mol")` was `true` and is now `false`. `Canonical` reports the arbitrary unit as its own canonical code rather than `"1"`. Conversions that only rescale the rest of the expression still work, such as `Convert(5, "[IU]/L", "[IU]/mL")`.
* **Numeric results change in the last bits** wherever a conversion is now exact. `Convert(1, "L", "mL")` was `1000.0000000000001137` and is `1000`; `Convert(100, "[degF]", "Cel")` was `37.777777777777828` and is `37.777777777777778`. Any test asserting on the old inexact values will fail.
* **Canonical applies the special-unit handler**, which it previously skipped. `Canonical(1, "Cel")` was `{1 K}` and is `{274.15 K}`. Code that compared canonical forms of special units was silently comparing raw scale values.
* **Conversions involving a zero divisor now return an error** instead of panicking or returning `+Inf`. `Canonical(1, "m/0")` panicked; `Convert(1, "1", "0")` returned `+Inf`.

### Features

* **exact rational API.** `ExactService` adds `ConversionFactor(from, to) (*big.Rat, error)`, `ConvertRat(value *big.Rat, from, to)` and `CanonicalRat(value *big.Rat, code)`, for callers that need results free of `float64` rounding. Additive and behind its own interface, so `Service` keeps its shape; the value returned by `New` also satisfies it. `big.Rat` is stdlib, so the dependency set stays empty. Errors distinguish the three classes a unit can fall into: `ErrNotLinear` for the affine scales, where no single factor exists but `ConvertRat` is still exact, and `ErrNotRational` for the logarithmic and trigonometric ones, where no exact rational result exists at all ([#3](https://github.com/gofhir/ucum/issues/3))
* **`Divide`** on `Service`, mirroring `Multiply` including the exact path ([#3](https://github.com/gofhir/ucum/issues/3))
* the full official HL7 test suite now runs: all 573 cases across validation, conversion, multiplication, division and display-name generation. The `<division>` and `<displayNameGeneration>` sections, 12 cases, were previously skipped in silence because the XML structs did not map them ([#3](https://github.com/gofhir/ucum/issues/3))

### Bug Fixes

* exact arithmetic, special-unit canonicalization, a zero-divisor panic, and full official-suite coverage ([#3](https://github.com/gofhir/ucum/issues/3)) ([ba5cac4](https://github.com/gofhir/ucum/commit/ba5cac48de2abbe8c60c84bf47f0eed8392a35a8))
* **special:** `[degRe]` used the Celsius offset, putting `0 °Ré` at `341.4375 K` instead of `273.15 K` ([#3](https://github.com/gofhir/ucum/issues/3))
* **special:** the five units defined with `lgTimes2` computed `10^(2v)` instead of `10^(v/2)` ([#4](https://github.com/gofhir/ucum/issues/4))
* **special:** `B[SPL]` lost the `2` in its `2×10⁻⁵ Pa` reference level ([#5](https://github.com/gofhir/ucum/issues/5))
* **special:** `%[slope]` returned radians labelled as degrees, off by `180/π` ([#6](https://github.com/gofhir/ucum/issues/6))
* **special:** restore the 10 in the B[10.nV] reference level ([#9](https://github.com/gofhir/ucum/issues/9)) ([c87c946](https://github.com/gofhir/ucum/commit/c87c946f2dcc64c931fce04720001fd045e3e296))

## [1.0.1](https://github.com/gofhir/ucum/compare/v1.0.0...v1.0.1) (2026-03-29)


### Bug Fixes

* resolve all 52 golangci-lint issues with full config ([19c2f9c](https://github.com/gofhir/ucum/commit/19c2f9cc4ca2714b0ca6b5bc7ae0a31aed727071))

## 1.0.0 (2026-03-29)


### Features

* add converter and full service implementation with special unit support ([69db35f](https://github.com/gofhir/ucum/commit/69db35f7fbe61755aa6b4cee2c0cea69b212d493))
* add expression parser, composer, and canonical types ([f13bf9b](https://github.com/gofhir/ucum/commit/f13bf9ba229a554da33df5e48894d5333a2de4b9))
* initial implementation - scaffolding, decimal, AST, model, lexer, special handlers ([f17d310](https://github.com/gofhir/ucum/commit/f17d310f9da9a30c480c0249538bc6eeb0611b0d))


### Bug Fixes

* resolve all 19 skipped functional tests ([a079bc1](https://github.com/gofhir/ucum/commit/a079bc142b5f03c6ab6ffbaddf797cab694352a1))
* resolve lint issues (errcheck, unused, empty branch) ([e65fdfb](https://github.com/gofhir/ucum/commit/e65fdfb46b23ff385942510059be013124ca98eb))
