---
type: Review
title: HYB-207 review and verification record
description: Records the verification of HYB-207 step 1, where rating and formula move onto packages/primitives/exact, with result pins, the legacy differential, server pin runs and hand mutants; later steps append their own sections.
status: draft
ticket: HYB-207
updated: 2026-12-03
tags: [HYB-207, W-17, formula, rating]
sources:
  - resource: design.md
---

# Step 1. Shared exact primitive

Author's verification on 2026-12-03, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2071`, branch `feat/HYB-207-step1` from main `fb48517e`. Commit A `533c4923` adds the pins on the unchanged code. Commit B `96e6cd0d` switches the modules. The independent financial change review has not run yet.

## Mapping used

| Old (rating and formula) | New |
| --- | --- |
| `fraction`, `whole(n)` | `exact.Fraction`, `exact.Whole(n)` |
| `of(d)` | `exact.Of(d)`. In rating the `of` helper (`compile.go`) maps `!ok` to `ErrSelfCheck`. In formula, `Evaluate` returns `ErrInvalid`, and `compile` marks the builder broken and returns `ErrInvalid` |
| `lowest(units, power(scale))` | `exact.Units(units, scale)`, with `!ok` giving `ErrInvalid` |
| `plus`, `minus`, `times`, `sign`, `less`, `text`, `digits` | `Plus`, `Minus`, `Times`, `Sign`, `Less`, `Text`, `Digits` |
| `over(x)` | `Over(x)`. In rating, `!ok` gives `ErrSelfCheck` for the target margin and for `per`. In formula, `run.divided` returns `ErrInvalid`, and the zero check that gives `division_by_zero` still runs first |
| `f.quanta(scale, mode)` | `Quanta(scale, mode)`. In rating the `quanta` helper maps `!ok` to `ErrSelfCheck`; in formula it gives `ErrInvalid` |
| `round(left × rate.num, rate.den, mode)` | `exact.Units(left, 0).Times(rate).Quanta(0, mode)`, where a refused `Units` gives `ErrSelfCheck` |
| `modes` maps | `exact.ValidMode` |

Rating's `parser.rule`, `price` and `quanta` now return an error instead of a flag, so `ErrSelfCheck` can come from compile. Every malformed input still returns `ErrInvalid`. `bigZero` and `bigOne` moved to `rate.go`. Formula's `quanta` table moved to `compile.go`. In `evaluate.go` the local variable `exact` is now `value`.

## Results

- **Pins.** Rating has 32 pinned cases: SHA-256 of the JSON `Result` with its total, covering the seven types, included quantity, `per` of 1, 1,000 and 1,000,000, the discounts, minimum and maximum, negative costs, quanta 1 and 0.0001, a held rule, and ties above and below zero in each of the six modes. Formula has 34 pinned cases: content digest plus value and exact text for every node kind, each mode at quanta 1, 0.01 and 0.0001, a referenced amount and a referenced share, and each reason. Every pin was recorded in commit A and passes unchanged in commit B; neither pin file changed.
- **Differential.** `legacy_rounding_test.go` in each module copies the removed arithmetic and rounding from base `0235684c`, which is unchanged at `fb48517e`. It compares the copy with `exact` over 50,000 seeded cases (seed 207). Each case covers:
  - an unreduced numerator and positive denominator, including zero numerators, at scales 0 to 8 under all six modes, comparing text, sign and quanta;
  - a composed chain of 1 to 4 steps of `plus`, `minus`, `times` and division by `per` (1,000 or 1,000,000), by `1 − margin` or by a decimal, followed by the same rounding comparison;
  - in rating, the discount size against the new expression with unreduced rates;
  - in formula, the rounded amount a reference sees, and digit counts.

  Counts in rating: 5,420 ties (2,625 below zero), 6,980 zeros, 18,310 margin divisions and 26,835 unreduced rates. Counts in formula: 5,317 ties (2,684 below zero), 7,086 zeros, 18,416 margin divisions and 23,443 unreduced amounts. No difference was found.
- **Rewritten tests.** `TestRoundingAgreesWithThePrimitive` in both modules now runs through `Compile` and `Rate` or `Evaluate` against `decimal.DivideRound` and `big.Rat`. Rating runs 2,000 rounds × 5 quanta × 6 modes; formula runs 5,000 rounds × 30 targets.
- **Source scans.** Both scans ban `QuoRem`. Rating now reads 3 source files, formula 6. Neither module's non-test sources contain `QuoRem`, and neither module has a `fraction.go`.
- **Commands.** `gofmt -l` returned nothing. `go vet ./modules/... ./packages/... ./apps/api/...` and `go build ./apps/api/...` were clean. `go test -race -count=1 ./modules/rating/... ./modules/formula/... ./packages/primitives/...` passed.
- **Server pins.** No server file was edited. The 55 server tests in the files that use rating or the candidate schemas ran with `-race` at commit A and at commit B. The files are `approvalproducer`, `approvalnormalized`, `candidateauthor`, `candidatecapture_http`, `candidatecapture_edges`, `candidatepricing`, `financialdocument`, `financialdocumentshape`, `financialissuancesecondinvoice`, `financialsubject`, `normalizecompat`, `pricingpolicy_http` and `vmstatement`. At both commits 54 tests passed and 1 failed with identical output: `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (`normalizecompat_test.go:67`). Only its `engine` digest differs from the pin. That digest comes from the running build's information (`evidencerestrict.go:22`, `preservationseal.go:132`); the `result`, `policy` and `input_manifest` digests match. The failure predates this change and does not come from it. An earlier unfiltered run of `^Test(Candidate|ApprovalProducer|Financial|Evidence)` hit the default 10-minute timeout and gave no result.

## Hand mutants

A script outside the repository applied 49 mutants to a clone of commit B. For each one it ran `go vet` and `go test -count=1` on the package, then restored the file. 36 were killed and 13 survived.

- **Killed in rating.** Discount path (`rate.go`, formerly `:253`): mode set to `toward_zero` or `half_up`, scale 1, rate dropped, base at scale 1. Each rounding site with its mode fixed (cost base, passed at cost, quantity base), quantity base at scale 0, `per` ignored, target margin multiplying, markup ignored, mode validation removed, factor signs flipped, the margin, discount and tier bounds negated, malformed inputs reported as `ErrSelfCheck`, and all rule errors reported as `ErrSelfCheck`.
- **Killed in formula.** Result mode fixed, result at scale 0, referenced amount at scale 0 or not rounded, division turned into multiplication, gross-up sign, digit bound loosened, zero check removed, negative margin accepted, `min` turned into `max`, mode validation removed, and the constant zero and margin checks.
- **Survived, equivalent (1).** In rating's `parser.quanta`, changing `toward_zero` to `away_from_zero` has no effect. The function is reached only when the decimal's scale is at most the quantum's, so the value is a whole count of quanta and every mode gives the same count. The old code behaved the same way.
- **Survived, unreachable error paths (12).** Rating: `Of` refused reported as `ErrInvalid`; `Quanta` refused returning zero; margin division, `per` division and discount `Units` refused reported as `ErrInvalid`. Formula: `Over` refused turned into a reason; `Quanta`, `Units` and input `Of` refused reported as `ErrLimit`; the broken-builder check removed or never set. These paths are reached only with an invalid decimal, a zero divisor or a negative scale. Validation before each call rules those out: decimals come from the profile's parser, divisors are positive or zero-checked first, and scales come from fixed tables. Design 7.1 already says no test produces them.

## Deviations from design 7.1

- Rating's source scan count changes from 4 to 3 (`compile_test.go`). The design names only formula's count; the count follows from deleting `fraction.go`.
- Formula's `compile_test.go` is not in the allowed files but still ranges over `modes`. A test-only `modes` map was added to `helpers_test.go` instead of editing `compile_test.go`.
- In formula, an `Of` refusal at compile returns `ErrInvalid` from `compile`. `RunCheck` (`registry.go`) ignores that error and would record `check_failed` with no findings. `registry.go` is unchanged because the path is unreachable.
- Rating's parse helpers now return errors instead of flags so the mapped `ErrSelfCheck` is possible at compile. Every refusal that can happen still returns `ErrInvalid`.

## Not verified

- The full `go test -race ./...` and the whole server package. Only the filtered server set above ran.
- Operating systems other than macOS.
- The independent financial change review.

# Step 1 change review

Independent financial change review of commits 533c4923 (pins) and 96e6cd0d (switch): APPROVE WITH CONDITIONS. Every rounding site maps to the same value, mode and scale; the legacy copies match the deleted `fraction.go` files; the 66 pins are byte-identical across the switch; no input moves between held, refused and priced. Conditions: run the full `-race` suite and the full server package and record the results, with the known HYB-466 failure shown as pre-existing; use repository commit subjects; if step 4 touches `RunCheck`, propagate `ErrInvalid` instead of recording an empty `check_failed`.

**Full-suite condition met.** `go test -race -count=1 -timeout 180m ./...` at ddefd2cb: 95 packages passed; the only failure is the server package's `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, the pre-existing HYB-466 engine-digest failure described above (server package 8,780 s). Every other server test passed, including those that use rating, formula and the candidate schemas.

# Step 2a. Conditionals, condition type, formula_v2 print

Author's verification on 2026-12-03, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2072a`, branch `feat/HYB-207-step2a` from main `1c884c62`. The independent financial change review has not run yet.

## What changed

- `types.go`: kinds `if`, `lt`, `le`, `eq`; type kind `condition`; label `SemanticsV2 = "formula_v2"`; an `arity` table (seven binary operations and the comparisons 2, `if` 3) replaces the `operations` set.
- `compile.go`: the structure walk checks each kind's arity, so a wrong arity is `malformed`. `rule` refuses any `condition` operand, and a comparison of two equal non-condition types gives `condition`. `builder.choice` builds the condition and both branches and records `type_mismatch` if the condition is not a `condition`, the branches differ, or a branch is a `condition`. `validType` already refuses a declared `condition`, which is `malformed`. `Compiled` records the content's label.
- `evaluate.go`: `if` evaluates its condition first, and a reason or error from the condition is the `if`'s result. Only the selected branch is evaluated (R4). Comparisons are exact and evaluate left before right. References are computed first, as in HB-206, so a limit error stays visible even when the reference is in a branch that is not taken. `Result.Semantics` is the content's label.
- `digest.go`: v1 content prints byte-identically. Content with any new kind prints `formula_v2`, then the variables, then a row count (always 0 in 2a), then the formulas. Nodes print their operands in order. `cloneNode` copies any number of operands.
- No new finding or reason code. No change to the registry, `RunCheck`, rating, the server or `packages/primitives/exact`.

## Results

- **Example tests** (`conditional_test.go`):
  - The whole-volume example at 999, 1,000 and 1,001 gb gives 9,990, 10,000 and 8,008 KRW, matching values worked out by hand. 1,000.5 and 999.95 also match.
  - Comparisons are exact, including a referenced amount compared as rounded and a share compared as exact.
  - Lazy branches: a division by zero, a margin out of range or an unknown value is ignored in the branch not taken and is the result in the branch taken. A reason in the condition is the `if`'s reason.
  - Digit limits are not checked in a branch that is not taken, but a reference in that branch is still computed and its limit error is returned.
  - Type and arity rules are refused, alone and together with other findings in code order. Node and depth limits are tested at and beyond the bound.
  - The v1 and v2 prints are built by hand with the existing `printed` helper and pinned as hex.
  - Content and compiled copies are deep copies.
- **Properties** (`conditional_property_test.go`):
  - 30,000 cases with seed 2070 use the HB-206 generator extended with `if` and comparisons. Each is checked against an independent `math/big.Rat` oracle with lazy branches, and the result label is checked too. Counts: 25,354 sets with a choice, 3,604 equalities that hold, 15,573 conditions with a reason or limit, 7,847 branches not taken that hold a reason or limit, 1,123 limit errors.
  - 6,000 cases with seed 2071 cover the digest:
    - It is independent of declaration order and of the call.
    - No two different contents share a digest.
    - All 2,623 v1 sets match a frozen copy of the step-1 v1 printer.
    - None of the 3,377 v2 sets matches that printer, and each returns to the frozen v1 print once its choices are removed.
  - The step-1 pins (`result_pin_test.go`) pass unchanged.
- **Commands.** `gofmt -l` returned nothing. `go vet ./modules/... ./packages/...` and `go build ./...` were clean. `go test -race -count=1 ./modules/formula/... ./modules/rating/... ./packages/primitives/...` passed. No package outside `modules/formula` imports it.

## Hand mutants

A script outside the repository applied 32 mutants in place, ran `go test -count=1 ./modules/formula/` for each and restored the file. All 32 were killed. Four needed a second pass:

- Two first versions did not compile, so they were rewritten in a form that compiles and then killed: the condition-type check removed, and the branch-type check removed.
- Two survived the first pass and were killed after tests were added: a `condition`-typed `if` used as a condition, and branches not typed when the condition is untyped.

The killed mutants cover:

- **Comparisons:** `lt` read as `le`, `le` as `lt`, `eq` one-sided, `eq` inverted.
- **Evaluation:** branches swapped; a reason or limit error from the condition ignored; branches evaluated eagerly.
- **Typing:** condition operands allowed; comparisons of any type or of the same kind only; the `if` given the condition's type.
- **Arity and new kinds:** `if` arity 2, comparison arity 3, arity not checked, `eq` or `if` not counted as a new kind.
- **Label:** taken from the root only or from the first formula only; always v2; always v1.
- **Print:** row count omitted, printed in v1 too, or printed after the formula count; only two operands printed.
- **Result and copies:** result label fixed; clone copies two operands; clone shares operands.

## Deviations from the design

- The whole-volume example in design 4.2 writes `le(..., num(1000))`. In 4.5, `num` without a type is a number, so comparing it with a quantity is `type_mismatch` under the rule "two operands of equal type". The tests use `num(1000, quantity(gb))` and pin the literal form as `type_mismatch`. Design 4.2 and later examples should write the typed threshold.
- 2a has no `sum`, so the example binds `quantity` as a scalar variable. The pool form belongs to 2b.
- The v2 print already includes the row count, as 0, so that adding rows in 2b leaves a row-less v2 set with the same digest.
- `compile_test.go` changed by one line: its operation count now reads `len(arity)-len(conditionals)`. `property_test.go` gained a `conditionals` flag on the grower, the `if` case in the oracle and a counter map. Existing draws are unchanged when the flag is off.

## Not verified

- The full `go test -race ./...` and the server suite. The server does not import `modules/formula`.
- Operating systems other than macOS.
- The independent financial change review.

### Step 2a financial change review

Independent read-only financial change review of da0dfdce and 325c5ddc: APPROVE WITH CONDITIONS. No path bills a different amount than the tree says and no hold is skipped: a `condition` never reaches arithmetic, an output, a variable or a constant; all three `if` operands are typed at compile; only the selected branch is evaluated, which is correct under R4 because rating binds only row variables and holds the rule on an unknown row value before the formula runs; comparisons are exact under R5; the v1 print and pins are unchanged and v2 is prefix-free.

- **Before merge, done.** Commits squashed to the repository convention. The full suite was not rerun: nothing outside `modules/formula` imports it, so `go test -race` on `modules/...` and `packages/...` was run instead and the server package was not; the known HYB-466 failure is in the server package and unaffected. The design 4.2 example now uses the typed threshold `num(1000, quantity(gb))`.
- **2b.** `semantics(set)` also prints v2 when any row is declared or `sum` is used (R6), with a test of a set with rows and no conditional; extend the lazy oracle property to `sum` over random rows with an unknown row value in a taken and an untaken branch; count the work budget over every branch of an `if`.
- **Step 3.** `print`/`parse` emit `if` operands in order, with a round trip of an `if` nested inside a comparison branch.
- **Step 5.** A rating test confirms the unknown-row hold comes before formula evaluation.
