# ucum

A [UCUM](https://ucum.org/) (Unified Code for Units of Measure) implementation in Go: validation, conversion, canonical forms and dimensional analysis, with no dependencies outside the standard library.

The UCUM definitions (`ucum-essence.xml`) are embedded, so there is nothing to fetch at runtime.

```
go get github.com/gofhir/ucum/v4
```

## Scope

This library is a UCUM engine and the FHIR-facing pieces built on it. It is deliberately **not** a terminology server, and it does not carry a browsable catalogue of units.

That division follows from how UCUM works. Its FHIR CodeSystem is declared `content: not-present` — UCUM is a *grammar*, not a list, and it generates arbitrarily many valid codes (`mg/dL`, `mg/dL/h`, `10*3/uL`, …). There is no complete set to enumerate. So the operations split cleanly:

| concern | belongs to |
|---|---|
| `$expand`, `$validate-code`, `$lookup` | a terminology server |
| the grammar, conversion, canonical forms, exactness | this package |
| the FHIR value set, calendar durations, Quantity comparison | `ucum/fhir` |

A server implementing `$validate-code` over UCUM calls `Validate`, precisely because a `not-present` CodeSystem cannot be checked against a table. One implementing `$expand` over `ucum-common` reads `fhir.CommonCodes()`. This package supplies what those operations cannot invent; it does not perform them.

The consequence for callers is that "which units…" questions are answered by combining the value set with the engine, not by a catalogue API:

```go
// Units in the value set that a value in mg/dL can be converted to.
for _, code := range fhir.CommonCodes() {
    if ok, err := svc.IsComparable("mg/dL", code); err == nil && ok {
        // 21 of them: g/L, g/dL, mg/L, ng/mL, ...
    }
}
```

Search by display name and filtering by property work the same way, over `fhir.CommonDisplay` and `ValidateInProperty`.

The definitions themselves are internal, as is everything else. The root package is two files — the interfaces, the constructors and the error types — and the implementation sits under `internal/`, split by layer:

```
internal/ucumerr   the error types and sentinels
internal/decimal   exact rational arithmetic
internal/model     the definitions in memory, with their indexes
internal/essence   ucum-essence.xml and its reader
internal/expr      the grammar: lexer, parser, AST, composer
internal/special   the conversions for the non-ratio scales
internal/engine    canonicalization and conversion
```

The public surface is `Service`, `ExactService`, `Identified`, `PropertyLister`, `UnitComposer`, `Pair`, `RatPair`, `Definitions`, the two error types and the sentinels below. `Model` and its friends used to be exported — a leftover of the port from Java — but nothing could be done with them, and they are gone.

## Quickstart

```go
svc, err := ucum.New()
if err != nil {
    return err
}

svc.Validate("mg/dL")                          // nil
svc.Convert(1, "mg/dL", "g/L")                 // 0.01
svc.Canonical(1, "mg/dL")                      // {10, "g.m-3"}
svc.IsComparable("mg/dL", "g/L")               // true
svc.IsComparable("cm2", "cm")                  // false
svc.Analyze("kg.m/s2")                         // "(kilogram) * (meter) / (second ^ 2)"
svc.Multiply(ucum.Pair{Value: 2, Code: "m"}, ucum.Pair{Value: 3, Code: "m"})   // {6, "m2"}
svc.Divide(ucum.Pair{Value: 1.5, Code: "g"}, ucum.Pair{Value: 2, Code: "m"}) // {0.75, "g.m-1"}
svc.ValidateInProperty("N", "force")           // nil
```

`Multiply` and `Divide` write the result in the operands' own units, not in base units, as FHIRPath does: `12 cm * 3 cm` is `{36, "cm2"}`, not `{0.0036, "m2"}`. The same atom adds its exponents, and where it carries two prefixes both are read in the smaller one, so `2 cm * 2 m` is `{400, "cm2"}` in either order and `1 km / 1 m` is `{1000, "1"}`. Different atoms stay apart even when they share a dimension (`L * dm3` is `"L.dm3"`), annotations are dropped, and the result is always commensurable with, and equal in value to, the canonical one. An operand with a special unit (`Cel`, `[pH]`, `Cel/min`) or an arbitrary unit (`[IU]`), or a value that is not finite, keeps the canonical result.

To write the unit of a product or a quotient in the operands' own atoms, as FHIRPath composes it, without converting anything, use `UnitComposer`, which the services of every constructor satisfy:

```go
c := svc.(ucum.UnitComposer)
c.ComposeQuotient("mg/kg", "d")    // "mg/(kg.d)"
c.ComposeProduct("km/g", "km/g")   // "km2/g2"
c.ComposeQuotient("[IU]", "mL")    // "[IU]/mL", where Divide gives [IU].m-3
c.ComposeQuotient("L", "l")        // "L/l": different atoms stay apart
```

An atom is a unit with its prefix; exponents are added for a product and subtracted for a quotient, atoms left at zero are removed, and nothing is converted. Exponents are written positive, with the denominator after a solidus and in parentheses when it has more than one factor. Numbers are kept as a reduced fraction (`2.m` by `m` is `"2"`), annotations are dropped, and with nothing left the code is `"1"`. An invalid operand is a `*ValidationError`; a special unit, or a result that cannot be written as a code, is `ErrNotComposable`.

Composing neither computes values nor expands definitions, which leaves three limits:

- When both operands have a value and the divisor is not zero, the composed code is worth exactly their product or quotient. A unit of value zero or with a broken definition, possible only with a custom XML, is not detected: `[zero]` by `[zero]` gives `"1"`, though `Divide` is an error.
- `MaxValueBits` is not checked, on the operands or on the result, which can be above it. `Validate` accepts such a code, and a method that expands it rejects it.
- A case-insensitive service reads its own vocabulary and writes the case-sensitive one, as `Multiply` does, so its result is not to be given back to it: `GS` (gauss) is written `G`, which it reads as gram.

A `Service` is safe for concurrent use and caches parsed expressions internally, so build one and share it.

To report which UCUM release you are running against — a FHIR server declaring the version of the code system it supports, for instance:

```go
defs := svc.(ucum.Identified).Definitions()
defs.Version       // "2.2"
defs.RevisionDate  // "2024-06-17"
```

## The two vocabularies

UCUM defines a case-insensitive variant of every symbol, "to be used when there is a risk of upper and lower case to be confused", and states that the two are **incompatible**. They are parallel vocabularies, chosen at construction and never mixed:

```go
cs, _ := ucum.New()                  // case-sensitive: what FHIR uses
ci, _ := ucum.NewCaseInsensitive()   // case-insensitive

cs.Canonical(1, "G")   // Gauss
ci.Canonical(1, "G")   // gram
```

That is why they cannot be mixed: `G` is *giga* or *Gauss* case-sensitively and *gram* case-insensitively, and the specification devotes a section, *Summary of Conflicts*, to such collisions. Within the case-insensitive variant case carries no meaning, so `MG/DL`, `mg/dl` and `Mg/Dl` are one code.

Use it for data from a system that cannot preserve case. **FHIR uses the case-sensitive form**, so `New` is the right choice there.

Two details worth knowing:

- **Canonical forms are always reported in case-sensitive codes**, in both variants, so that a canonical form is a stable comparison key no matter which vocabulary produced it.
- **The case-insensitive variant cannot distinguish two pairs** that the case-sensitive one can: `l`/`L` (both the liter, so nothing is lost) and `[iU]`/`[IU]` (distinct arbitrary units, so one is unreachable there). That follows from it being, as the specification puts it, the greatest common denominator.

## Conformance

The official HL7 test suite (`UcumFunctionalTests.xml`, the one used by `FHIR/Ucum-java`) runs as part of `go test`. All **573 cases pass with zero skips**: 529 validation, 30 conversion, 9 display-name generation, 3 division, 2 multiplication.

The grammar rules of §7 to §13 are checked individually too — integer factors, exponents, nested terms, the solidus, annotations — and there is one place where the specification's prose and its own conformance suite disagree. The prose of §9 reads as though an integer factor could be raised to a power ("2+10 means 2^10 = 1024"), while case 1-108 marks `10+3/ul` invalid with the reason "10 is not a valid unit", and case 1-107 shows the correct form, `10*+3/ul`. The suite governs: an integer is a number, not a unit atom. `TestIntegerFactorTakesNoExponent` pins that, because implementing the prose reading breaks 1-108 — which is how the disagreement was found.

That integer is positive and unsigned (§8: "A positive integer number may appear in place of a simple unit symbol", and only "a pure string of decimal digits" is read as a number), so `0`, `g/0`, `-2` and `m.+2` are syntax errors. Leading zeros (`01`) and signed or zero exponents (`m-2`, `m0`) are valid, and so is the implicit 1 of `/m` and `{a}`.

Inside an annotation only the characters 33–126 are allowed (§6), so a space makes the code invalid: `{delivered dose}` is rejected, `{delivered_dose}` is not. Ucum-java accepts the space, and the R4 and R4B versions of the FHIR `ucum-common` value set list eleven codes with one, such as `{# of fetuses}`; R5 no longer does. Curly braces must not be nested either (§6), so `m{a{b}` is invalid; Ucum-java accepts it.

All 21 special units are additionally checked against the specification's normative definition tables — `TestAllSpecialHandlersAgainstSpec` pins each one to an independently verifiable reference point, such as pH 7 being 1e-7 mol/L or a 100% slope being a 45 degree incline.

Two fuzz targets share a base corpus. `FuzzValidate` states that a code either parses or returns a `*ValidationError` whose offset lies inside it, that no accepted code has a zero or signed integer in place of a unit, and that whatever parses either fails canonicalization with a `*ValidationError` or is comparable with itself and converts to itself: exactly 1 when the unit is linear. `FuzzComposeRoundTrip` states that rendering an AST and re-parsing it yields the same unit — which is how the dropped parentheses in `mL/(kg.min)` were found, in the first second of the first run.

Be aware of what the official suite does *not* cover, since a green run is easy to over-read: its conversion cases are compared with `1e-6` relative tolerance after significant-figure rounding, none of its 30 conversion cases involves a special unit, none of its 529 validation cases contains a zero or signed integer in place of a unit, and it has no canonicalization section at all. The tests in this repository go beyond it deliberately, asserting exactness as a property rather than comparing against tolerances.

## Exact arithmetic

The definitions are exact internally — a `big.Rat` under the hood — but `float64` results are rounded. Where that matters, `ExactService` exposes the exact values:

```go
ex, err := ucum.NewExact()

ex.ConversionFactor("L", "mL")                       // 1000, exactly
ex.ConvertRat(big.NewRat(100, 1), "[degF]", "Cel")   // 340/9, exactly
ex.CanonicalRat(big.NewRat(1, 1), "Cel")             // {5483/20, "K"}
```

`ConversionFactor` returns a factor you can cache and compose. The API is additive: `Service` behaves the same as before, and the value returned by `New` also satisfies `ExactService`, so a type assertion works on a `Service` you already hold:

```go
exact := svc.(ucum.ExactService)
```

`*big.Rat` rather than a decimal library keeps the dependency set empty; build whatever decimal type you need on top of it.

### Three classes of unit, not two

Which exact operation applies depends on the scale a unit lives on:

| class | example | `ConversionFactor` | `ConvertRat` |
|---|---|---|---|
| ratio scale | `L`, `mg/dL`, `mm[Hg]` | exact factor | exact |
| affine, rational | `Cel`, `[degF]`, `[degRe]` | `ErrNotLinear` | exact |
| not rational | `[pH]`, `B`, `B[V]`, `[p'diop]` | `ErrNotLinear` | `ErrNotRational` |

Between `Cel` and `[degF]` the relation is affine — `Cel = ([degF] − 32) × 5/9` — so no single multiplicative factor describes it, and `ConversionFactor` refuses rather than returning a misleading number. `ConvertRat` handles it exactly, because those constants are rational.

Logarithmic and trigonometric scales have no exact rational form at all: `10^-pH` and `atan` are irrational in general. `ConvertRat` returns `ErrNotRational` instead of a rounded value dressed up as a `*big.Rat`. Use the `float64` API for those:

```go
svc.Convert(7, "[pH]", "mol/L")   // 1e-07
```

Both errors are comparable with `errors.Is`.

## Special units

The 21 special units (temperature, pH, bel, prism diopter, homeopathic potencies) sit on non-ratio scales, and both `Convert` and `Canonical` apply their handler:

```go
svc.Canonical(100, "[degF]")   // {310.9277777777778, "K"}
svc.Canonical(50, "Cel")       // {323.15, "K"}
```

That matters if you normalize before comparing, which is the natural thing to do: 100 °F is *colder* than 50 °C, and the canonical values say so.

**A prefix scales the argument of the conversion, not its result.** UCUM §22.3 allows the prefix and §22.4 says where it applies: a scaled special unit is `s = (u, f_s, f_s-1, α)` with `x = f_s-1(α x')`. Scaling the result instead would move the origin of the scale along with the prefix.

```go
svc.Canonical(0, "mCel")      // {273.15, "K"}  — 0 mCel is 0 Cel
svc.Canonical(1, "kCel")      // {1273.15, "K"}
svc.Convert(1, "dB", "1")     // 1.2589…  — a gain of 1 dB is 10^0.1
svc.Convert(20, "dB", "1")    // 100
```

**In an algebraic term a special unit denotes a difference**, so the offset cancels and only the scale remains: `Convert(1, "Cel/min", "K/min")` is 1. That reading is refused where a difference has no meaning — `[pH]/min` and `B/s` are errors, since `10^-pH` does not decompose into a factor times a value.

Note that a *quantity* is not a unit. `Divide(Pair{1, "Cel"}, Pair{1, "min"})` divides a temperature, which is a point on its scale, by a time, and gives 4.569 K/s. Both readings are right for the question asked; `TestGradientReadingDependsOnTheQuestion` pins them side by side.

Parentheses are not an operation, so `(Cel)` is the same code as `Cel` and means the same thing.

## Arbitrary units

UCUM makes arbitrary units (`[IU]`, `[iU]`, `[arb'U]`, `[PFU]`, …) commensurable with nothing — not even with a different arbitrary unit, since the ratio between them depends on a biological assay. Each one is therefore its own dimension:

```go
svc.Convert(1, "[arb'U]", "[IU]")      // error: not comparable
svc.IsComparable("[IU]", "mol")        // false
svc.Convert(5, "[IU]/L", "[IU]/mL")    // 0.005 — only the volume rescales
```

## Properties

`ValidateInProperty` checks that a unit measures a named quantity. An atomic unit is judged by the property UCUM declares for it, strictly. A compound expression, or a unit of your own that declares no property, is judged dimensionally against the units that do declare one. A property is described by the definitions of those units, even where the code of one of them, read as a code, is something else:

```go
svc.ValidateInProperty("N", "force")            // nil
svc.ValidateInProperty("g/L", "mass concentration")  // nil
svc.ValidateInProperty("m", "mass")             // error
svc.ValidateInProperty("mol", "fraction")       // error — mol declares "amount of substance"
```

`Properties()` enumerates the 101 the definitions declare, which is what makes the check usable: the names come from `ucum-essence.xml`, so nothing otherwise tells a caller that the spelling is `mass concentration` and not `concentration`, and a wrong guess is reported as an unknown property rather than as a unit that does not measure it.

```go
props := svc.(ucum.PropertyLister).Properties()  // ["(unclassified)", "acceleration", "acidity", …]
```

The same question asked dimensionally is `ValidateCanonicalUnits`, a free function rather than a method, since it needs nothing the interface does not already expose:

```go
ucum.ValidateCanonicalUnits(svc, "N", "g.m.s-2")   // nil
ucum.ValidateCanonicalUnits(svc, "kg", "kg")       // error: the canonical mass unit is the gram
```

The dimensional half of `ValidateInProperty` is not airtight, and cannot be: UCUM gives 15 canonical forms to more than one property. `"1"` is claimed by 11 of them, so for a compound dimensionless expression the check cannot tell `amount of substance` from `fraction`. Atomic units with a property never take that path.

## Errors

Every failure carries a typed error, and the sentinel behind it survives the wrapping. A bad code is a `*ValidationError`; a failed conversion between two codes is a `*ConversionError`.

```go
var ve *ucum.ValidationError
if errors.As(err, &ve) {
    // ve.Code, ve.Message, and ve.Offset: the byte position in the code, or -1
    // when the failure has no single position.
}

var ce *ucum.ConversionError
if errors.As(err, &ce) { /* a bad code, incommensurable units, or a zero divisor */ }

if errors.Is(err, ucum.ErrDivisionByZero) { /* a zero divisor value, or a unit or prefix of value 0 */ }
```

```
Validate("m/")        invalid UCUM code "m/" at position 2: parse "m/": unexpected end of expression
Validate("nope")      invalid UCUM code "nope" at position 0: parse "nope": unknown unit "nope"
Convert(1, "m", "s")  cannot convert "m" to "s": units are not comparable: m vs s
Canonical(1, "m/0")   invalid UCUM code "m/0" at position 2: parse "m/0": a factor must be a positive integer
```

`ErrNotComposable` comes from the methods of `UnitComposer` when both operands are valid and the unit of the result cannot be written; it is not a `*ValidationError`, and the error also matches the cause when it has a sentinel, such as `ErrExponentTooLarge` or `ErrCodeTooLong`.

A code cannot write a zero divisor: `Validate("m/0")` rejects it, because an integer in place of a unit is positive. `ErrDivisionByZero` comes from a divisor whose canonical value is zero, as in `Divide` by `0 m` (not by `0 Cel`, which is 273.15 K), and from a custom XML that defines a unit or a prefix with value 0. With such a unit, say `[zero]`, `Validate("m/[zero]")` accepts the code and canonicalization is where it fails, with an error and not a panic. So it can come out of `Canonical`, `Convert`, `IsComparable`, `Multiply`, `Divide`, `ValidateInProperty` and all three exact methods; `errors.Is` matches it on every one.

Codes stored by an earlier version may no longer be read: it accepted `0` and signed integers in place of a unit, and could compose them (`Multiply` of `-2.m` by `s` gave `-2.m.s`). A custom XML whose definition uses one of them fails when that unit is expanded, and a property loses that unit; an arbitrary unit and a tangent do not change, since that part of their definition is not read.

Before a bracket, a prefix now follows the longest-prefix rule of §4 ■4 as everywhere else, so the case-insensitive `MA[IU]` (mega-international unit) is read. With a custom XML where a code had two readings, that code, or a stored code built with it, can now change value: with a metric `[leaf]` and `a[leaf]`, `da[leaf]` was a deci-`a[leaf]` and is a deka-`[leaf]`.

### Bounds

UCUM states no limit on the size of a code, because it describes a notation rather than an implementation. One that takes codes from the network needs limits anyway: without them a short string exhausts the process. `"m2000000000"` spent minutes building an integer of billions of digits, and two hundred nested parentheses crashed canonicalization with a Go stack overflow, which `recover` cannot catch.

| constant | value | error |
|---|---|---|
| `MaxCodeLength` | 1024 bytes | `ErrCodeTooLong` |
| `MaxNestingDepth` | 100 | `ErrCodeTooComplex` |
| `MaxExponent` | ±1000 | `ErrExponentTooLarge` |
| `MaxValueBits` | 2^20 = 1 048 576 bits | `ErrValueTooLarge` |
| `MaxInputBits` | 2^14 = 16 384 bits | `ErrValueTooLarge` |

The first three sit far above anything real: the longest code in the official suite is 17 bytes, the longest in `ucum-common` is 21, the deepest nesting in either is one, and no definition uses an exponent outside [-4, 4].

The last two bound the size of an exact value, which is what the cost of the exact arithmetic follows (plan [024](docs/plans/024-value-bound.md)). The size of a rational is `bits(numerator) + bits(denominator)`, counting 1 for the denominator of an integer.

**`MaxValueBits` bounds a code, and it bounds a sum, not the result.** Before expanding a code, the library computes a bound from its syntax alone, with no arithmetic: the sum over its symbols of |exponent| times (the size of the prefix plus the bound of the unit), and the size of its numeric factors. The bound of a defined unit is the size of its numeric value plus the bound of its definition (for a special unit, the coefficient and the unit of its conversion function, or 1 and the fixed unit of a function that has one, such as radians for the tangents), where a definition that is just `1` adds nothing; an exponent of 0 counts as 1, since the definition is expanded before it is raised. It is at least the size of every value the expansion builds. A code above `MaxValueBits` is `ErrValueTooLarge` from every method that expands it (`Canonical`, `Convert`, `IsComparable`, `ValidateInProperty`, `Multiply`, `Divide` and the three exact methods), in a `ValidationError` or a `ConversionError` like the other errors of a code; `Validate` and `Analyze` do not expand and accept it. Each side of a conversion is bounded on its own, so `ConversionFactor("YLmb1000", "yLmb1000")` converts. `Multiply` and `Divide` also check the code they compose for the result, against twice `MaxValueBits`, because merging two prefixes of the same atom can build a code far larger than either operand.

Because it is a sum, it rejects some codes whose result is small: `'1000.'1000.'1000`, 146 factors of `Ym1000`, a long alternating chain such as `'40/'-40.'40/'-40…`, and `'1000/'1000.'1000`, which reduces to `'1000`. Every unit of the official definitions, alone, with a prefix or without and with an exponent from -1000 to 1000, is within the bound, and every code of the official suites and of the FHIR value set is far below it. The bound counts a definition once per use, ignoring that it cancels: a **custom XML** with a deep DAG of definitions that cancel, such as `[e_i] = 2·[e_{i+1}]/[e_{i+1}]`, has a bound that doubles per level and is rejected from about 17 levels, though its value is 2; and a chain of definitions that squares, which could once reach `ErrExponentTooLarge` through a canonical exponent that overflows an int, is now `ErrValueTooLarge` first, since such an exponent needs a bound above 2^63. `ErrExponentTooLarge` remains as a defense, and for an exponent above `MaxExponent`. A definition above the bound fails where it is expanded; `New` expands only `[pi]`, so a `[pi]` above the bound makes `New` return `ErrValueTooLarge`, and a broken definition of any other unit is still found when it is canonicalized.

**`MaxInputBits` bounds the `*big.Rat` a caller passes to the exact API:** `ConvertRat` and `CanonicalRat`, and through them `ConvertDecimal`, `CanonicalKey` and `Compare` of package `fhir` (for a `Quantity`, its `Exact`; a `Value` is a float64 and never passes about 2 100 bits). `2^16382` (16 384 bits) passes, `2^16383` does not; `1/2^16383` and `(2^8192+1)/2^8192` do not either, and `2^8191/(2^8192-1)` does. The value is checked first, right after the nil check and before every code, so it wins over an invalid code, over a division by zero and over `ErrNotRational` (a value of 16 385 bits in `[pH]` is `ErrValueTooLarge`, not a float64 key). In `fhir`, `checkSystems` and `checkFinite` come before it, since they are checks of the quantity, and `Compare` checks both quantities before choosing the exact or the float64 path, so the result does not depend on the order of the operands. This error names the function (`ucum: ConvertRat: value is too large: …`) and is neither a `ConversionError` nor a `ValidationError`: `errors.As` does not find them, as with `ErrNilValue`. The two bounds are independent: a value of `MaxInputBits` bits converts with a code of any bound up to `MaxValueBits`.

Measured on an Apple M4 Pro with Go 1.27 (`go run ./tools/costcodes`, output in [`docs/plans/evidence/024-2026-12-27-costcodes.txt`](docs/plans/evidence/024-2026-12-27-costcodes.txt)), every case that converts ends in under a second (the worst, `Multiply` of two 839-byte chains of `'12.''12.deg12.gon12`, in 0.4 to 0.7 s depending on the load of the machine) and every rejection of a code in milliseconds.

`MaxCacheEntries` (4096 per generation) bounds the parse cache for the same reason — an annotation is free text, so `mg/dL{lot17}` is a valid code and there are unboundedly many of them. Eviction costs a reparse, not an error, and a code that stays in use stays cached.

## Performance

Measured on an M-series laptop, 2000 iterations:

| operation | ns/op |
|---|---|
| `Validate` | 11–16 |
| `IsComparable` | 385 |
| `ConvertSimple` | 798 |
| `Canonical` | 1443 |
| `ConvertSpecial` | 3029 |
| `New` | 1702658 |

`New` parses the embedded definitions, so call it once. Everything else is cheap and the parse cache makes repeated codes cheaper: a cache hit is a `sync.Map` load, with no lock and no write, which is why `Validate` stays in the tens of nanoseconds even under a flood of distinct codes.

## Custom definitions

```go
svc, err := ucum.NewFromReader(myDefinitions)   // same schema as ucum-essence.xml
exact := svc.(ucum.ExactService)
```

`NewFromReader` checks the schema, not each definition: canonicalizing every unit at load would add about 40% to construction for definitions that are mostly never used. A unit whose definition is broken — it names an unknown unit, is not valid syntax, or is part of a definition cycle — is still a well-formed code, so `Validate` and `Analyze` accept it, and the error comes from the first call that canonicalizes it (`Canonical`, `Convert`, `IsComparable`, `ValidateInProperty`, `Multiply`, `Divide` and the exact methods), naming the unit:

```
Validate("[cyc]")      nil
Canonical(1, "[cyc]")  invalid UCUM code "[cyc]": unit "[cyc]" is part of or leads to a definition cycle
```

Two exceptions to "the error comes from the first call that canonicalizes it": `New` and `NewFromReader` expand `[pi]` while loading, to know the angle where a tangent scale ends, so a `[pi]` whose bound is above `MaxValueBits` makes them return `ErrValueTooLarge`; and a definition whose bound is above `MaxValueBits`, which a custom XML can write with a deep chain, fails with `ErrValueTooLarge` in the first call that expands it, before any arithmetic (see Bounds).

A definition is a UCUM code (§29 ■2) and is read as one. The definition of an arbitrary unit is not expanded. A special unit in a definition, even alone, is read as in an algebraic term (see Special units): it denotes a difference, and its prefix counts. The same holds for the reference quantity of a special unit whose function uses it (the tangents do not: they give radians). So a unit defined as `3 mCel` is 0.003 K, while one defined with a non-linear scale (`3 dB`, `m.B`, `[pH]`) or with an exponent other than 1 on a special unit (`Cel2`, `Cel0`) is broken: the first call that canonicalizes it fails, and `ValidateInProperty` leaves it out when it judges a compound code against its property. For a logarithmic scale of your own, declare a special unit with its `<function>` and `isMetric="yes"`, and put the prefix on the code you write.

A code of your own that by itself reads as a prefix and a metric atom (§4 ■4), or as an atom and an exponent (§9 ■1), denotes that and not the unit you defined: with a metric `[leaf]`, `m[leaf]` is a milli-`[leaf]` whatever a unit of that code is defined as. Such a unit can still be written in two cases: with another prefix, if it is metric and its code reads as a prefix and an atom (`kdax` for a `dax` that reads as deci-`ax`), or, in a case-insensitive service, with a `CODE` that reads as it. Each unit needs a code of its own; with a repeated one the result is undefined.

To check a set of definitions up front, canonicalize every code it defines once after loading. A code that reads as something else is not checked that way, since canonicalizing it does not expand its own definition.

## FHIR

The root package implements UCUM and nothing else. The FHIR-specific rules that UCUM cannot infer live in a subpackage:

```
go get github.com/gofhir/ucum/v4/fhir
```

**The ucum-common value set**, embedded from the published FHIR resource (version 5.0.0, 840 distinct codes):

```go
fhir.InCommonUnits("mg/dL")     // true
fhir.InCommonUnits("kOhm")      // false — valid UCUM, just not in the subset
fhir.CommonDisplay("%[slope]")  // "percent of slope", true
```

The value set is extensible in FHIR, so a code outside it is not invalid. Use `Validate` for validity and this for "is it a code FHIR expects commonly". Every one of the 840 codes is checked against the engine by a test.

**Calendar durations.** FHIRPath layers calendar duration keywords over the UCUM time units, and the relationship is equivalence rather than equality for everything above seconds — a UCUM year is exactly 365.25 days, a calendar year is 365 or 366:

```go
fhir.CalendarEquivalentOf("a")            // {Keyword: "year", Equal: false}
fhir.CalendarEquivalentOf("s")            // {Keyword: "second", Equal: true}
fhir.AllowedInDateTimeArithmetic("a")     // false — a calendar year varies in length
fhir.AllowedInDateTimeArithmetic("wk")    // true  — a week is seven days either way
```

Those two answer different questions. The equivalence table says how a UCUM quantity relates to a calendar keyword; the arithmetic rule says whether it can be added to a date. A week is only *equivalent* to a calendar week and is still valid in arithmetic, because both are exactly seven days. Only the year and the month are barred, being the two whose calendar length varies.

That follows the conformance suite rather than the prose: FHIRPath says an error is signalled for "a definite-quantity duration above seconds", but `r4/fhirpath/tests-fhir-r4.xml` evaluates `+ 1 'd'`, `+ 1 'wk'`, `+ 1 'h'` and `+ 1 'min'` without error and marks only `'a'` and `'mo'` invalid.

**Quantity comparison**, which is what a server needs for a quantity search with `gt`/`lt`, and which is exact wherever the units allow it:

```go
c, _ := fhir.NewComparator()
c.Compare(fhir.Quantity{Value: 100, Code: "[degF]"},
          fhir.Quantity{Value: 50, Code: "Cel"})   // -1: 100 °F is colder
c.CanonicalKey(fhir.Quantity{Value: 1, Code: "L"}) // "m3", 0.001 — an index key
```

**Quantity arithmetic**, which FHIRPath defines over quantities and requires to follow UCUM. The right operand is converted to the unit of the left one, exactly:

```go
c.Add(fhir.Quantity{Value: 1, Code: "m"},
      fhir.Quantity{Value: 50, Code: "cm"})        // 3/2 m, exactly
c.Add(fhir.Quantity{Value: 1, Code: "mg/dL"},
      fhir.Quantity{Value: 1, Code: "g/L"})        // 101 mg/dL, exactly
```

Both `Add` and `Sub` refuse a non-ratio scale with `ucum.ErrNotLinear`, because there is no answer to give: 20 Cel + 20 Cel is 40 Cel, while the same sum carried out in kelvin is 313.15 Cel, and neither is more correct. Where a rate or a gradient is meant, name the compound unit instead — `Convert(1, "Cel/min", "K/min")` — which is the reading in which the offset cancels.

A FHIR `decimal` arrives as text, and the `float64` nearest `0.01` is not `1/100`, so an exact comparison of a `float64` reports differences the source data does not have. Carry the decimal instead:

```go
v, _ := new(big.Rat).SetString("0.01")
c.Compare(fhir.Quantity{Value: 1, Code: "mg/dL"},
          fhir.Quantity{Exact: v, Code: "g/L"})    // 0: equal, as the data says
```

**Precision.** FHIR requires that implementations preserve the precision a decimal was written with — `0.010` is a different value from `0.01`, even though they are the same number. `fhir.Decimal` carries both:

```go
d, _ := fhir.ParseDecimal("0.010")
d.SignificantFigures()   // 2
d.String()               // "0.010", not "0.01"

out, _ := c.ConvertDecimal(d, "L", "mL")
out.String()             // "10", still 2 significant figures
out.Rat()                // exact underneath, whatever the rendering
```

A unit conversion multiplies by an exactly known factor, so it neither adds nor removes significant figures — the result carries the input's figures. It does not carry the decimal places of a sum: `1.0 - 0.96` is `"0.0"`, and converting it from `mg` to `ug` gives `"4e1"`. `ConvertDecimal` refuses the non-rational scales (`[pH]`, bel, prism diopter), where the result is an approximation and claiming the input's precision for it would be false.

Arithmetic propagates precision by the ordinary rules of measurement, which differ between the two families of operation:

```go
a, _ := fhir.ParseDecimal("1.23")
b, _ := fhir.ParseDecimal("4.5")

a.Mul(b).String()   // "5.5"  — significant figures: the smaller count wins
a.Add(b).String()   // "5.7"  — decimal places: the coarser addend wins
```

Conflating the two is a common mistake: a sum is only as resolved as its coarsest addend, so `1.23 + 4.5` is `5.7` and not `5.73`. The value underneath stays exact regardless — `1.0 / 3.0` holds `1/3`, and only the rendering is rounded.

A sum or difference is rounded once, from the exact value, to those places, with halves going away from zero: `4.5 + 5.45` is `"10.0"`, and `1.0 - 0.96` is `"0.0"`. A result smaller than half of the resolution is shown as zero, and `Rat` keeps the value. The figures are still counted on the exact value, so `4.5 + 5.45` has two and multiplying it by `1` gives `"10"`. `NewDecimal` and sums declare at most 2^30 figures.

When the precision is coarser than the integer part, plain notation cannot express it, so the value renders in scientific notation: 150 to two significant figures is `"1.5e2"`, not `"150"`, which would claim three. Re-parsing recovers the precision, and the value as far as it was written. A sum whose resolution is coarser than the units is written the same way (`"1e2"`, `"0e2"`), but a result such as `"0e2"` or `"10"` declares no precision when it is read again.

Every rule in the subpackage cites the document it comes from, and where FHIR and UCUM disagree the disagreement is documented rather than silently resolved — FHIR R5's prose says UCUM defines a month as 30 days, while UCUM defines it as 30.4375, and this library follows UCUM.

## Known limitations

**The property of a compound expression can be ambiguous.** `ValidateInProperty` judges an atomic unit by the property UCUM declares for it, which is exact. A compound expression has no declared property, so it is judged dimensionally — and UCUM gives 15 canonical forms to more than one property. `"1"` is claimed by 11 of them, so a dimensionless compound cannot be distinguished as `amount of substance` rather than `fraction`. No amount of implementation fixes that; the reference implementation resolves it with a hardcoded special case for `concentration`.

**A result outside the range of float64 is an error.** `Canonical(1000, "B")` is 10^1000 and `Canonical(1e-300, "ym")` is 10^-324 m: neither has a float64 representation, so `Canonical`, `Convert`, `Multiply`, `Divide`, `fhir.Comparator.CanonicalKey` and `Compare` return an error wrapping `ErrOutOfRange` rather than `+Inf` or a 0 that looks like a value. A value with no image on the destination scale — 0 or a negative number into `B` or `[pH]`, a negative number into a square-root unit, an angle of π/2 radians or more in absolute value into `[p'diop]` or `%[slope]` (UCUM §44 ■4: arctan returns only (-π/2, π/2); π is the `[pi]` of the definitions, and the domain is checked before the range, so `1e300 Yrad` is `ErrOutOfDomain`) — wraps `ErrOutOfDomain`, and so does a negative number *given* in a square-root unit, which is no value of that scale (the image of the square root is [0, ∞), UCUM §47 ■4): `Canonical`, `Convert`, `Multiply`, `Divide`, `CanonicalKey` and `Compare` of `-2 [m/s2/Hz^(1/2)]` are errors, and a negative number of any magnitude (`-1e200`, `-1e-310`) is `ErrOutOfDomain`, never `ErrOutOfRange`; a value of -Inf in that unit gives +Inf, as before (#55). With a prefix of its own whose value is negative (only through `NewFromReader`), the sign of the prefix times the value decides. The exact API gives `ErrNotRational` for any value of that unit, since the square root is not rational in general; for a tangent unit (`[p'diop]`, `%[slope]`) it gives `ErrNotRational` too (`ConvertRat(2, "rad", "[p'diop]")`), as tan is not rational. A model with no `[pi]`, or whose `[pi]` is not a positive number without dimension or has a cyclic definition, has no tangent domain check. A subnormal result is returned as a value, not an error (on a linear scale, the correctly rounded one), and an input that is already NaN or ±Inf is passed through. The `fhir` package does not pass it: FHIR's `decimal` has no such values, so `Comparator.CanonicalKey`, `Compare`, `Add` and `Sub` return `fhir.ErrNotFinite` for a `Value` of NaN or ±Inf with no `Exact`. On a scale compared in float64 (`[pH]`, `B`), `CanonicalKey` and `Compare` read an `Exact` that does not fit in a float64 as the nearest finite, non-zero one, so the range rule applies to the result: `1e400 B` is `ErrOutOfRange` rather than `+Inf`, while `1e400 [p'diop]` is π/2. There `Compare` rounds each operand as `CanonicalKey` does, so it returns 0 exactly when the two keys are equal; a linear operand with an `Exact` is rounded once from its exact value. The value of a logarithmic scale is correctly rounded when its exponent is an integer, and not otherwise (below). So `Compare(1 [pH], Exact 0.1 mol/L)` is 0, since both are 10^-1 mol/L; against a `Value` of `0.1` it is -1, because a `Value` is read as its exact binary, which is above 1/10. The stored `CanonicalKey` values of those units change by 1 ulp for about one integer exponent in ten where the unit has a factor other than 1 (`[pH]`, `B[SPL]`, `B[W]`…), so keys stored by a version before 4.4.3 should be regenerated. Only the final result has to fit: `Canonical(618, "B[SPL]")` passes through 10^309 and is 2×10^307, and `Convert(1000, "B", "dB")` is 10000. A conversion between two logarithmic units is rounded once, so between scales of base 10, 100 or 1000 it is correctly rounded (`60 dB[mV]` in `B[V]` is exactly 0); where a base is irrational, as for `Np` or `bit_s`, it can be 1 ulp off, since the base's logarithm is itself a rounded float64. On a scale of integer base (`B`, `[pH]`, `[hp'_C]`, `bit_s`; not `Np`), a value whose exponent is an integer is mapped through the exact power, and that power is rounded once together with the unit's factor and, in a product or a quotient, the other operand: `Canonical(-300, "B")` is `1e-300`, `Canonical(-2900, "dB")` is `1e-290`, `Canonical(1, "[pH]")` is `6.02214076e+25` and `Multiply(-1 B, 3 1)` is the float64 nearest 3/10. The exact power is computed up to 10^±5000; beyond that cost cap a product goes through logarithms and can be 1 ulp off (`Divide(10002 B[SPL], 4991 B)` is `200000000.00000003`, not 2×10^8). The exponent is the float64 one that `math.Pow` would receive, so two values with the same float64 exponent give the same result and `Canonical` stays monotonic (`0.3 kB` is `1e300`, like `300 B`); where a prefix makes that product inexact (`n`, `f`, `a`, `z`), the exact exponent decides. Where the value would otherwise be rebuilt from its logarithm — a power outside the normal range, as in `618 B[SPL]`, which passes through 10^309, or a product of two values whose result is not normal — the exact power times the factor is rounded once: `Convert(618, "B[SPL]", "Pa")` is 2×10^304 and `-308 B` is `1e-308`. There, a non-integer exponent e = n + f, with n the nearest integer, is split into the exact power base^n times `math.Pow(base, f)`. The result is then a few ulps from base^e (up to 3 for bases 2 and 10, up to 6 for 100, 1000 and 50000), and still monotonic; e is the float64 exponent, so a prefix whose factor is not a float64 (`zB`) adds the rounding of e, as on the direct path. Elsewhere a non-integer exponent goes through `math.Pow`, which is not correctly rounded (#75); in a product, its float64 enters as its exact binary value, as any linear operand does. On a square-root scale such as `[m/s2/Hz^(1/2)]`, a square outside the normal range is exact, rounded once. A temperature in a product with a non-rational scale, or converted to or from one, is rounded once from its exact value, not from a float64 sum: `Multiply(3 B, -273.15 Cel)` is 10^3 times the 2.3×10^-14 K that the float64 -273.15 really is, and `-273150 mCel` is exactly 0 K. For linear units the exact API (`NewExact`) gives the value as a `*big.Rat`; it refuses the logarithmic scales with `ErrNotRational`, since their results are irrational.

**A numeric factor multiplying a special unit is read as a difference.** UCUM §22.3 says a special unit may be scaled "trough a prefix *or an arbitrary numeric factor*", so `2.Cel` should denote a scale with α = 2. A prefix is handled that way; a numeric factor is not, and `1.Cel` takes the algebraic reading instead, where the offset cancels. `Cel` and `(Cel)` are unaffected, and no code in the official suite or the FHIR value set has this shape.

**The bound on the size of a code is a sum, and rejects some codes that would reduce well.** The cost of an exact value follows its size, and `MaxValueBits` caps a bound that is at least the size of every intermediate value, so with the official definitions no accepted code we measured takes a second: the worst on an Apple M4 Pro with Go 1.27 takes 0.4 to 0.7 s (`go run ./tools/costcodes`, plan [024](docs/plans/024-value-bound.md)). The price is that the sum cannot see a cancellation: see Bounds for the valid codes it rejects (`'1000.'1000.'1000`, `'1000/'1000.'1000`, long chains of units with `[pi]` and exponents in the hundreds) and for the custom XML with deep cancelling definitions. A `float64` conversion near the bound is still the cost of the exact value it rounds.

**Some custom XML still makes the bound allow results that take more than a second.** The bound caps the size of the values, not the number or the kind of large operations on them. `Multiply`, `Divide` and `Convert` of finite values between ratio units round their quotient without reducing it, and `ValidateInProperty` expands the definitions of a property without their values, but three shapes remain, all only with definitions of your own (`NewFromReader`). The exact API (`CanonicalRat`, `ConvertRat`) returns a reduced fraction, and so can, on the way, the `float64` methods when an operand is an infinity or a NaN and `Convert` when either side is a special scale; reducing costs a GCD that grows with the square of the size, so with prefixes of about 1000 bits these take from a few hundred milliseconds to a few seconds. And long chains of hundreds of neutral factors over a value near the bound do hundreds of large operations: about a second, and gigabytes allocated in total. And the first `ValidateInProperty` that needs the units of a property expands every definition that declares it: with 20,000 definitions of about 80 factors each it takes 0.9 to 1.3 s, as it did in 4.6.0 (later calls are cached; with 20,000 definitions that are just `m` it takes under 0.1 s).

**The values of a custom XML follow a strict grammar.** `NewFromReader` reads the `value` attribute of every `<prefix>`, `<unit>` and `<function>` as `-?(D+(.D+)?|.D+)([eE]-?D+)?`, with D an ASCII digit: `5280`, `.5`, `-5`, `9.9e-9`, `1E3`. An empty or omitted value is 1. Anything else — `+5`, `5.`, `1e+3`, `0x10`, `1_000`, `1/3`, a value with spaces or non-ASCII digits, or a bare `-` — makes the load fail with an error that names the prefix or unit and quotes the literal; before 4.5.3 an invalid unit value loaded silently as 1. The exponent is limited to ±9999, so a literal of a few bytes cannot build an arbitrarily large number at load time. Ucum-java reads a bare `-` as 0 and accepts non-ASCII digits; this library rejects both (plan: [docs/plans/023-strict-xml-values.md](docs/plans/023-strict-xml-values.md)).

## Differences from the Java reference

The lexer and parser are ports of [FHIR/Ucum-java](https://github.com/FHIR/Ucum-java), and the shape of the service follows it, but the behaviour has diverged. The table is backed by an executable comparison against Ucum-java 1.0.10: 11,235 cases drawn from `ucum-essence.xml`, the official suite, the `ucum-common` value set, Java's own `UcumCommonUnitsTest` and the UCUM quantities of the R4, R4B and R5 examples. Java's answers are committed, so `go test` replays them without Java; every difference falls in exactly one class, each class names the evidence for both sides. One class is a deliberate difference on this side: a special-unit value outside the range of `float64`, as in `canonical 1000 B` (10^1000) and `canonical 1000 [pH]` (about 6×10^-974 m-3), is `ErrOutOfRange` here, where Java returns a finite value that is wrong because it treats the unit as linear (class `ours-out-of-range`, 9 cases; see Known limitations). The [latest report](docs/plans/evidence/002-2026-10-27-compare-java.md) has the counts and examples; `make compare-java` regenerates it, and `make java-dump` re-runs Java (plan: [docs/plans/002-compare-java.md](docs/plans/002-compare-java.md)).

| | Ucum-java | here | class (cases) |
|---|---|---|---|
| Special-unit conversion | `HoldingHandler` holds the code and units without converting, so `[pH]`, `B`, `Np`, `bit_s`, `[p'diop]` and the homeopathic potencies reduce to base units with a factor of 1: 1 `[pH]` is 1 mol/l, where the specification gives 0.1 mol/l | all 21 convert, each checked against the function the specification defines | `java-special-as-linear` (172) |
| Temperature | `Converter` raises `Not handled yet (special unit with offset from 0 at intersect)`; its comment notes that fixing it *"requires a total rework of the architecture"* | works, including `[degRe]` | `java-offset-unsupported` (59) |
| Reading the definitions, registered handlers | `XmlDefinitionsParser` does not read the `<function>` element, so the handlers are a hardcoded list. Missing `[degRe]`, `B[10.nV]`, `[hp'_M]` and `[hp'_Q]`, which raise `Not handled yet (special unit)`, and registering `[hp_X]`/`[hp_C]` (arbitrary-unit codes) for the special units | built from the function each definition declares; an unknown function name is a construction error | `java-special-unregistered` (99) |
| Arbitrary units | `isArbitrary` is not in its model: they drop out of canonical forms, so `[hp_X]` converts to `[hp_C]` and `/[IU]` canonicalizes to the empty unit | each is its own dimension, per UCUM §24 | `java-arbitrary-dimensionless` (726) |
| `ValidateInProperty` | requires the canonical form to be a single base unit, plus a hardcoded case for `concentration`, so `J` is not an energy and `l` not a volume | declared property for atoms, dimensional for compounds | `java-inproperty-base-only` (212) |
| Decimal precision | propagated through every operation, in a bespoke numeric type: 1 `[qt_us]` is 0.000946 m3 (exactly 0.000946352946), and 2.5 m / 4 s is 0.63 m/s | exact `big.Rat` core, precision in `fhir.Decimal` — better for conversion, weaker for arithmetic | `java-decimal-precision` (435) |
| Case-insensitive codes | kept as data (`CODE`, so `M` for metre), but the parser does not accept them | resolved through `NewCaseInsensitive` — see [The two vocabularies](#the-two-vocabularies) | `java-no-case-insensitive` (251) |
| Square-bracket atoms with a solidus | the lexer ends `[m/s2/Hz^(1/2)]` at the first `/` and reports the unknown unit `[m` | read as the atom `ucum-essence.xml` defines | `java-lexer-bracket` (15) |
| Syntax | accepts `""`, `m//s`, `m)` and `{a}{b}`, which the grammar of UCUM (§7, §10) and the official suite (case 1-103) reject | rejected | `java-accepts-invalid-syntax` (4) |
| Zero and signed integers in place of a unit | accepts `0`, `0.g`, `-2` and `m.-2`, and fails on `g/0` only when it divides | syntax errors, as UCUM §8 asks for a positive integer | — (no case) |
| Division | `convert(2.5, [bu_us], [pk_us])` returns 1.00; Java's own values for the two units give 9.9997 | 10, exactly | `java-decimal-shift` (1) |

Where Java is ahead:

- It has always enforced UCUM §11 (prefixes only on metric atoms), which this package only started doing in v3.0.0.
- Precision propagates through its arithmetic; here it is a layer in `fhir.Decimal` (see Known limitations).

`TestFunctionalSpecialUnitsJavaFails` documents the conversions that raise in Java and work here.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). The short version: every claim about UCUM cites the section of the specification that makes it, no figure the definitions already carry is restated in Go, and `make all` runs what CI runs. Vulnerability reports go through [SECURITY.md](SECURITY.md), which explains why a panic on a parsed code is treated as one.

## License

BSD 3-Clause; see [LICENSE](LICENSE).

Third-party material travels with its own terms, recorded in [NOTICE](NOTICE):

- **`lexer.go` and `parser.go`** are ports of `Lexer.java` and `ExpressionParser.java` from [FHIR/Ucum-java](https://github.com/FHIR/Ucum-java), BSD 3-Clause, © Health Intersections Pty Ltd. Everything else — the canonicalizer, the exact arithmetic, the special-unit handlers, the FHIR subpackage — is original.
- **`ucum-essence.xml`** is published by Regenstrief Institute and the UCUM Organization under the [UCUM 1.0 License](https://ucum.org/license), which **forbids modifying it**. It is embedded verbatim and never rewritten; updating to a newer UCUM release means replacing the file, not editing it.
- **`fhir/ucum-common.tsv`** is extracted from the FHIR `ucum-common` ValueSet, which HL7 dedicates to the public domain under CC0 1.0.
