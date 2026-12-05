---
type: Review
title: HYB-207 review and verification record
description: Records the verification of HYB-207 step 1, where rating and formula move onto packages/primitives/exact, with result pins, the legacy differential, server pin runs and hand mutants; later steps append their own sections.
status: draft
ticket: HYB-207
updated: 2026-12-04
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

# Step 2b. Row scope and pool sums

Author's verification on 2026-12-03, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2072b`, branch `feat/HYB-207-step2b` from main `6de72881`. The independent financial change review has not run yet.

## What changed

- `types.go`: node kind `sum` with arity 1; findings `row_outside_sum`, `nested_sum`, `reference_in_sum` and `too_much_work`, ordered after `rank_conflict` in that order; `Set.Rows`; `Limits.Rows` (1 to 100,000) and `Limits.Work` (1 to 100,000,000), both required for every set, v1 included. The 2a `conditionals` set is now `laterKinds` and includes `sum`.
- `compile.go`:
  - Rows are declared like variables. Names are unique across variables and rows, and a clash is `malformed`. Rows count with variables against `Limits.Variables` (`too_many`). Rows are sorted by name.
  - A row variable outside a `sum` is `row_outside_sum`. A `sum` under a `sum` is `nested_sum`. A reference under a `sum` is `reference_in_sum`. Each still types, so the other findings of the formula are reported too.
  - `sum` has the type of its operand. An operand of kind `condition` is `type_mismatch`.
  - Work: `(*Compiled).Work(target, rows)` and `(*Compiled).Limits()` are new. The check adds `too_much_work` for every formula whose work at `Limits.Rows` exceeds `Limits.Work`.
- `evaluate.go`: `EvaluateRows(target, inputs, rows)`; `Evaluate` is `EvaluateRows` with no rows. A `sum` evaluates its operand once per row in the given order, adds exactly, and applies the digit limit after every addition. The first reason or limit error in a row is the sum's result. Over zero rows the sum is zero.
- `digest.go`: `semantics` is `formula_v2` when a row is declared or any later kind (`if`, `lt`, `le`, `eq`, `sum`) is used. The v2 print writes the row count and then each row as name, kind, currency and unit, in name order. A v2 set without rows still prints the count 0, so the 2a digests are unchanged. `cloneSet` copies rows.
- No change to the registry, `RunCheck`, `read.go`, rating, the server or `packages/primitives`. `RunCheck` reports `too_much_work` through `compile`, and the compiled revision keeps its limits.

## Work budget

For one formula, the local work counts 1 for each node outside any `sum`, the `sum` node included. It adds the node count of each `sum` operand times the rows bound. Every branch of an `if` is counted, so the bound does not depend on the data. The work of a formula is the sum of the local work of the formula and of every formula it reaches through references, each counted once even when it is reached by more than one path. The check uses the rows bound `Limits.Rows`. `Work(target, rows)` computes the same quantity for the formula a target selects, with any rows bound of 1 or more, which is what `rating.CompileWith` needs in step 5. The arithmetic is `int64` and saturates at 2^62, so a large bound cannot overflow on any platform.

## Order of holds and refusals in `EvaluateRows`

1. More rows than `Limits.Rows` gives `ErrLimit`, before any row is read.
2. Then the inputs: more than `Limits.Variables` gives `ErrLimit`. A malformed or duplicate entry gives `ErrInvalid`, as does a name that is not a scalar variable.
3. Then each row in order: more entries than `Limits.Variables` gives `ErrLimit`. A malformed or duplicate entry gives `ErrInvalid`, as does a name that is not a row.
4. Then the target: a malformed name gives `ErrInvalid`, and an unknown one gives `ErrNotFound`.
5. Evaluation follows, with references first as in HB-206 and 2a, and the rows of a `sum` in the given order. In a `sum`, a row value that is missing or empty gives `variable_not_known` when it is evaluated. It never counts as zero. An unknown value in an untaken branch of an `if` inside the sum is not evaluated (R4), so the sum keeps its value. A sum over zero rows is zero.

## Results

- **Example tests** (`sum_test.go`):
  - Sums over 0 rows, 1 row and `Rows` rows, and with no rows argument at all. One row beyond the limit is `ErrLimit`, even when every row is malformed.
  - A missing or empty row value, in the first or a later row, is `variable_not_known`. A sum over zero rows is zero.
  - Row and input validation, each with its error kind.
  - The digit limit after every addition: rows 999, 1, −1 under 3 digits give a limit error, while 999, −1, 1 give 999.
  - Three amounts of 0.004 USD sum to 0.012 and round once to 0.01. A referenced sum is seen at its quantum. Dollars added to won is `type_mismatch`.
  - The whole-volume example over rows at 999, 1,000 and 1,001 gb (9,990, 10,000 and 8,008 KRW), at 1,000.5 and 999.95, over no rows, and with an unknown row.
  - Lazy branches inside and around a sum, with the result pinned: an unknown row value in the branch taken is `variable_not_known`, and in the branch not taken the sum has a value. A sum in an untaken branch is not evaluated. A per-row division by zero is guarded in one case and exposed in the other.
  - Each new finding alone, all three in code order, and after every earlier finding. Also: a row after a nested sum; a sum of a condition, alone and used as a condition; a reference beside a sum (allowed).
  - Malformed sums of 0 and 2 operands, or with a number, name, type or formula. Malformed row declarations: a condition type, a bad name or type, a name clash with a variable or another row. Rows counted with variables for `too_many`.
  - Work exactly at `Work` and one above for:
    - a scaled sum (13);
    - a sum over both branches of an `if` (33);
    - a reached formula (10);
    - a diamond of references, each counted once (14);
    - a sum with no rows declared;
    - a set without sums;
    - `too_much_work` after the other findings.
  - `Work(target, rows)` at 1, 4, 1,000 and 100,000 rows, saturating at the largest `int`, with invalid and unknown targets. The work of a ranked target. `Limits()`. `RunCheck` gives `check_failed` with `too_much_work@f`.
  - v2 prints built by hand:
    - a sum over rows;
    - rows declared with neither a sum nor a choice, row count 2 (the 2a review condition);
    - independent of row order;
    - changed when a row moves to the variables.
  - A sum without rows is v2. The result label is v2. Rows are copied on draft and read.
- **Properties** (`sum_property_test.go`):
  - 30,000 cases with seed 2072 extend the HB-206 and 2a generator with `sum` over row variables, together with `if` and comparisons. Each has 0 to 7 random rows, under a limit of 6, with missing and empty row values. Each is checked against the independent lazy `math/big.Rat` oracle, extended with `sum`, and the result label is checked too. Counts:
    - 16,858 targets with a sum;
    - 7,523 sums over zero rows;
    - 8,704 sums stopped by a row;
    - 125 sums over the digit limit;
    - 728 unknown row values in a taken branch, which become `variable_not_known`;
    - 799 unknown row values in an untaken branch, where the value is kept;
    - 3,368 row counts over the limit;
    - 1,580 limit errors.
  - 10,000 cases with seed 2073 compare `too_much_work` and `Work(target, rows)` with an independent counter over the node trees. The budget is set at, one below and one above each formula's work. 6,331 were refused and 3,669 accepted; 967 reached a formula and 1,006 had a sum beside a choice.
  - 8,000 cases with seed 2074 cover digests:
    - Independent of the order of variables, rows and formulas.
    - No two contents share a digest; there were 7,886 distinct prints.
    - All 1,514 v1 sets match the frozen v1 printer.
    - All 1,161 sets with a choice and no rows match a frozen copy of the 2a v2 printer.
    - None of the 5,325 sets with rows (2,989 with a sum) matches it, and removing the rows changes the digest.
  - The 2a property counts are unchanged (2,623 v1 and 3,377 v2 sets; 25,354 sets with a choice), so the generator change leaves existing draws as they were. The step-1 pins and the 2a v1 and v2 digest pins pass unchanged.
- **Commands.**
  - `gofmt -l modules packages` returned nothing.
  - `go vet ./modules/... ./packages/...` and `go build ./...` were clean.
  - `go test -race -count=1 ./modules/formula/... ./modules/rating/... ./packages/primitives/...` passed.
  - No package outside `modules/formula` imports it.

## Hand mutants

A script outside the repository applied 47 mutants in place. For each it ran `go test -count=1 ./modules/formula/` and restored the file. All 47 were killed. Five needed a second pass:

- Three first versions did not compile, so they were rewritten in a form that compiles and then killed: `inSum` not restored to the outer value, `inSum` left set, and work never checked.
- Two survived the first pass:
  - A sum of a condition was allowed. The output type check had hidden it, so a test now uses that sum as a condition, and the mutant is killed.
  - The first version of "digits checked only at the end" kept the per-addition check, so it was not a real mutant. The rewritten version is killed.

The killed mutants cover:

- **Print:** the label ignoring rows; the row count fixed at 0; row names or types omitted; `sum` not a later kind; `sum` arity 2.
- **Declaration:** rows not counted for `too_many`; rows not sorted; names not unique; rows declared as variables.
- **Findings:** each new finding dropped; the scope not restored; the sum typed as a number; a row step without its flag; the finding order swapped; `too_much_work` first.
- **Work:**
  - work at the budget refused, or never checked;
  - rows ignored, or the limits' rows used instead of the argument;
  - reached formulas not counted, or counted twice;
  - the `sum` node counted per row, or nodes outside sums ignored;
  - no saturation;
  - rows of 0 accepted.
- **Limits:** the bounds of `Rows` and `Work`.
- **Evaluation:**
  - the row limit off by one, or checked after reading;
  - rows read as scalars and inputs read as rows;
  - row values taken from scalars;
  - digits not checked, or only at the end;
  - a reason in a row skipped;
  - zero rows treated as not known;
  - only the first row summed;
  - an unknown row value treated as zero;
  - rows ignored.
- **Copies:** cloned content sharing its rows.

## Deviations from the design

- `too_much_work` is computed in `compile`, so `Compile` and `RunCheck` both report it, and it is ordered last, after `reference_in_sum`. Design 4.3 names `RunCheck` and does not place the code in the order.
- A formula reached by several paths counts once in the work, matching evaluation, which computes each needed formula once. Design 4.3 says "the work of every formula it reaches" without settling repeats.
- Two accessors are added: `(*Compiled).Work(target, rows)` for step 5's rebinding check and `(*Compiled).Limits()`. The registry does not yet store the work or the limits separately; recorded limits on the revision belong to step 4, and here the compiled revision keeps them.
- `Registry.EvaluateRevision` takes no rows; nothing in 2b needs it.
- Design 4.3 says an unknown row value inside a `sum` is `variable_not_known`. Under R4 that applies only when the value is evaluated: in an untaken branch of an `if` inside the sum, the sum keeps its value. This is pinned by tests and counted in the property. It relies on rating holding a rule with an unknown row value before the formula runs (step 5 condition from the 2a review).
- `compile_test.go` now reads `len(arity)-len(laterKinds)`. Several tests gained `Rows` and `Work` in their `Limits` literals. `property_test.go` gained the `rows` and `inSum` grower flags and the oracle's row lookup; `conditional_property_test.go` gained the row-value counters in `choose`.

## Not verified

- The full `go test -race ./...` and the server suite. Nothing outside `modules/formula` imports it.
- Operating systems other than macOS. 32-bit platforms were not run; the work arithmetic is `int64` with saturation.
- Memory and time at `Rows` 100,000 with large row sets. The limits bound only counts.
- The independent financial change review.

### Step 2b financial change review

Independent read-only financial change review of 28a7961d: APPROVE WITH CONDITIONS. The 2a conditions for 2b are met (rows or `sum` print v2; the lazy oracle covers rows with an unknown value in taken and untaken branches; work counts every branch). Requiring `Limits.Rows` and `Limits.Work` breaks no caller, because nothing imports `modules/formula` and no set is stored. A pool is summed exactly, digit-checked after each addition, and rounded once at the output quantum, with no pre-rounded reference inside a sum. Evaluation cannot exceed the static work bound.

- **Before merge, done.** The commit is retitled. The full suite was not rerun because nothing outside `modules/formula` imports it; `go test -race` on `modules/...` and `packages/...` ran instead. The known HYB-466 server failure is unaffected.
- **Step 3.** `sum` round-trips, a `row` statement prints sorted and re-parses to the same digest, a set whose only v2 feature is a row prints `formula_v2`, and depth counting applies inside `sum` and `if`.
- **Step 4.** Store `Limits`, including `Rows` and `Work`, with the revision, so a later settings change cannot move a checked revision across the bound; test it.
- **Step 5.**
  - Rating holds the rule on any unknown declared row value before calling `EvaluateRows`, including a value only in an untaken branch.
  - Pass only the declared rows, since the work budget does not count row parsing.
  - Refuse the binding when `Work(target, Lines)` exceeds the recorded work.

# Step 3. Text syntax

Author's verification on 2026-12-03, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2073`, branch `feat/HYB-207-step3` from main `2b6083e6`. The independent public contract and security review has not run yet.

## What changed

- `syntax.go`: `Parse(profile, limits, textBytes, text) (Set, *SyntaxError, error)` and `SyntaxError{Code, Offset}`. Codes `syntax_unexpected`, `syntax_byte` and `syntax_too_long` are new; `too_large` and `too_deep` are the HB-206 codes. `MinTextBytes` 256 and `MaxTextBytes` 4,096 bound `textBytes` (`formula_text_bytes`, design 4.10).
- `print.go`: `Print(set) string`.
- No change to compile, evaluation, digests, the registry, rating, the server or `packages/primitives`.

## Grammar as implemented

The grammar of design 4.5, with these readings:

- A statement keyword, `target`, `rank`, `output`, `quantum`, `mode` and a type word are recognised only where the grammar expects them, so any of them can be a name, a target or a formula identifier.
- `num(N)` is a `number` constant. `num(N, number)` parses to the same tree and prints as `num(N)`.
- Every call has exactly the arity of its kind: two for `add`, `sub`, `mul`, `div`, `min`, `max`, `gross_up`, `lt`, `le` and `eq`; three for `if`; one for `sum`. A missing or extra operand is `syntax_unexpected` at the token where it shows.
- Parse refuses at the token everything `structure` would call malformed in one statement: a name, target, identifier or unit that is not a valid identifier; a currency other than three capital letters; a rank other than 1 to 999 written without a sign or leading zero; a quantum outside the quantum table or not readable under the profile; an unknown mode; a number the profile cannot read. Duplicate names and the counts of variables and formulas stay with `Compile` (`malformed`, `too_many`).
- Parse returns statements in text order. `Print` sorts.

## Bounds and errors

1. Configuration: a profile or limits that are not valid, or `textBytes` outside 256 to 4,096, return `ErrInvalid`.
2. A text longer than `textBytes` is `syntax_too_long` at offset 0 before any byte is read.
3. The lexer reads one token ahead and allocates no token list. A word longer than 128 bytes (the identifier limit) is `syntax_unexpected` at its first byte. A byte outside words, punctuation and the four whitespace bytes is `syntax_byte` at that byte.
4. A number token longer than 64 bytes is refused before `decimal.Parse`.
5. Nodes are counted per formula in preorder, as `structure` counts them. At each call the node count is checked first (`too_large`), then the depth (`too_deep`), both before any operand is read. Recursion therefore stops at `Limits.Depth` + 1 frames, at most 101.
6. Errors are reported in text order. A token is checked before the lexer moves past it, so an earlier error always wins over a later one.
7. When the canonical print of the parsed set is longer than `textBytes`, the result is `syntax_too_long` at offset 0. A successful parse therefore always prints within the limit.
8. `SyntaxError.Error()` is `formula syntax <code> at byte <offset>`. It carries no text from the input.

## Canonical form

- Statements are printed in digest order: variables by name, rows by name, then formulas by identifier. Each statement is on its own line and ends with `;`.
- Words are separated by single spaces, ` = ` precedes the expression, and operands are separated by `", "`. There is no space inside parentheses, and a `price` type prints as `price(CUR, unit)`.
- Number text keeps its written form, so `1.5` and `1.50` give different content digests.
  - The digest already treated the two as different contents, and `TestNumberTextKeepsItsWrittenForm` pins this.
  - Each spelling is its own revision and is approved separately.
  - Normalising number text would change the digests, so it would need a new semantics label.
- `Print(Parse(text))` is a fixed point. For a valid set, `Parse(Print(set))` gives the same content digest, and its `structure` copy equals the original copy.

## Results

- **Example tests** (`syntax_test.go`):
  - A literal grammar table covers each statement, each type form, each of the twelve operators, typed and untyped constants, `num(N, number)`, a reference, loose whitespace including tab and CRLF, statements printed in digest order, keywords used as names, and identifiers containing every word byte. Each case is checked to print canonically and to be a fixed point, and one parsed tree is compared field by field.
  - 44 refusals, each pinned with its code and offset. They include:
    - bytes outside the set: `$`, `#`, `+`, non-ASCII, NUL and vertical tab;
    - every misplaced keyword or punctuation mark;
    - wrong arity for `add`, `if` and `sum`;
    - ranks 0, 01, 1000 and -1;
    - an unknown quantum or mode, an unreadable number, and a number beyond the profile;
    - infix text and a comment;
    - end of text;
    - ordering between an unexpected token and a byte outside the set, in both orders.
  - The text limit: 256 bytes are accepted, and 257 bytes are refused before a leading `$` is read. The same holds at 4,096 and 4,097. A limit of 255 or 4,097 is `ErrInvalid`, as are invalid limits and an invalid profile.
  - The canonical print: a 244-byte text whose print is 257 bytes is refused, and a print of exactly 256 bytes is accepted.
  - Nodes and depth at the limit and one beyond:
    - depth inside `sum`, inside an `if` branch, inside a comparison, and inside a `sum` inside an `if`;
    - nodes inside a `sum`;
    - a node that exceeds both limits, which gives `too_large` as `Compile` does;
    - nodes counted per formula, not across formulas.
    - Each case gives the same code from `Compile`.
  - 100,000 nested calls give `syntax_too_long` through `Parse`. Fed to the internal parser without the byte limit, they give `too_deep` at byte 63 + 4 × `Depth`, and the parser read no further. 800 nested `sum` calls within 4,096 bytes give `too_deep`.
  - A 64-byte number is accepted under a profile wide enough for 65 bytes, and a 65-byte number is refused.
  - A 128-byte identifier and unit are accepted, and 129 bytes are refused.
  - Error text never contains the input.
  - The step 2a review condition: an `if` nested inside a comparison branch, together with `if` under `if`, prints its operands in order. It round-trips to the same digest, the operands are checked by position, and swapped branches change the digest.
  - The step 2b review conditions:
    - `sum` round-trips;
    - rows print sorted after the variables and re-parse to the same digest from any order;
    - a set whose only v2 feature is a row prints and labels `formula_v2`, and differs from the same name declared as a variable;
    - the whole-volume example re-parsed from its print evaluates to 8,008 at 1,001.
  - `Print` leaves the caller's slices in their order.
  - A quantum outside the profile's scale is refused at its offset.
  - A set whose only v2 feature is a row statement prints, re-parses, and the parsed set is labelled `formula_v2`. The test asserts the label on the `structure` copy and in the evaluation result, and checks that the digest is unchanged (`TestARowAloneIsLabelledV2AfterAPrintAndAParse`).
- **Properties** (`syntax_property_test.go`):
  - 20,000 sets with seed 2075, generated by the HB-206, 2a and 2b grower in turn: v1, with conditionals, and with rows, sums and conditionals.
    - Declarations are shuffled, ranks run from 1 to 999, every quantum and mode appears, and the identifiers and targets include keywords.
    - `Print` does not depend on the order of declaration.
    - `Parse(Print(set))` returns the same print, the same content digest, the same label and an equal `structure` copy.
    - The same print with random whitespace, which can be none next to punctuation, and with random `, number` added to untyped constants, parses to the same print.
    - Counts: 8,978 sets labelled v1 and 11,022 labelled v2; 19,998 round trips through whitespace-changed text. Two whitespace-changed texts were over the limit and skipped. No print was over 4,096 bytes, so that branch was not reached here; the example tests cover it.
  - 10,000 single-formula sets with seed 2076 under random `Nodes` 1 to 30 and `Depth` 1 to 6. Parsing the print gives the code `structure` gives, or none when `structure` gives none: 4,058 accepted, 4,156 `too_deep` and 1,786 `too_large`.
  - 20,000 printed sets with seed 2077 and one to three random mutations: byte deletion, insertion from an alphabet of punctuation, control and non-ASCII bytes, random byte replacement, slice duplication and slice deletion. Each mutated text is either refused or parsed. A refusal must carry a known code, an offset within the text and no content. It is also checked by code:
    - `syntax_byte` points at a byte outside the set;
    - `too_large` and `too_deep` point at a call word;
    - `syntax_unexpected` points at a token start or the end;
    - `syntax_too_long` is at offset 0.
    - A parsed text must print within the limit as a fixed point, with equal `structure` findings and an equal digest.
    - Counts: 621 parsed, 16,931 `syntax_unexpected`, 2,433 `syntax_byte`, 12 `too_deep` and 3 `syntax_too_long`.
- **Fuzzing** (`syntax_fuzz_test.go`): `FuzzParse` applies the same checks as the mutation property, with `Nodes` 60 and `Depth` 10.
  - The seed corpus has ten `f.Add` seeds and ten committed files under `testdata/fuzz/FuzzParse`.
  - The first 60 s run found a defect in the test's own offset check: whitespace between a call word and `(` was read as part of the word. The parser was correct. The check was fixed, and the input is kept as `space_before_call`.
  - Then `go test -run '^$' -fuzz '^FuzzParse$' -fuzztime 60s ./modules/formula/` passed: 5,467,480 executions, with 97 entries in the corpus cache at the end.
  - A second 90 s run passed: 11,495,533 executions on 11 workers, with 110 entries in the cache.
  - The execution rate stalled for about 10 s in both runs and then resumed; no failure or hang was reported.
- **Commands.** `gofmt -l modules packages` returned nothing. `go vet ./modules/...` and `go build ./...` were clean. `go test -race -count=1 ./modules/formula/...` passed in 97.7 s. The source scan's file count moves from six to eight.

## Hand mutants

A script outside the repository applied 50 mutants in place. For each it ran `go test -count=1 ./modules/formula/` and restored the file. 47 were killed and 3 survived as equivalent.

- **Second pass.** Two first versions did not compile: mode not checked, and print operands reversed. They were rewritten in a form that compiles, and both were killed.
- **Killed after a new test.** "Quantum not read under the profile" survived the first pass, because every quantum in the table was readable under the test profile. `TestAQuantumIsReadUnderTheProfile` now refuses `0.001` under a profile of scale 2, and the mutant is killed.
- **Survived, equivalent (3).**
  - The lexer's 128-byte word limit off by one.
  - `validID` not checked for `var` names.
  - `validID` not checked for units.

  The word bytes are exactly the identifier bytes, so in each case the other check refuses the same word at the same offset with the same code. The checks are kept as a second guard.
- **Killed mutants by gate:**
  - **Text bounds:** the text limit off by one; the print length not checked; the `textBytes` range at either end; profile or limits not checked.
  - **Node and depth bounds:**
    - nodes or depth off by one, or checked one early;
    - either check removed;
    - depth checked before nodes;
    - the count not reset per formula;
    - depth not increased;
    - the `too_deep` offset moved;
    - the `too_large` code changed.
  - **Tokens:**
    - the number length off by one, or not checked;
    - the number not read under the profile;
    - the quantum table or profile not checked;
    - ranks with a leading zero or four digits;
    - mode, currency or typed constant not checked;
    - arity fixed at two;
    - operands reversed;
    - `syntax_byte` reported as unexpected, or at the wrong offset;
    - tab or CR not whitespace;
    - `=` not punctuation;
    - the end offset moved;
    - rows read as variables;
    - the error text without its offset;
    - `:` not a word byte.
  - **Print:**
    - variables or formulas not sorted;
    - the `number` type printed;
    - `,` without a space;
    - price unit and currency swapped;
    - rows before variables;
    - rows printed as variables;
    - no newline after a formula;
    - operands reversed.

## Deviations from the design

- The signature is `Parse(profile, limits, textBytes, text) (Set, *SyntaxError, error)`. Design 4.5 has `Parse(profile, limits, text) (Set, *SyntaxError)`. `formula_text_bytes` is an installation setting, not part of `Limits`, which revisions will record in step 4, so it is passed separately. The third return value is `ErrInvalid` for a configuration that is not valid, which is not a syntax error and has no offset.
- Parse checks the canonical print against `textBytes` itself. Design 4.5 places that check in `formula.parse` and `formula.draft`; the server still needs it in step 6 for a draft given as a tree.
- Parse refuses, at their token, the per-statement errors that `structure` calls `malformed`, and fixes call arity. Design 4.5 lists the codes but does not say which semantic checks happen in Parse.
- An identifier longer than 128 bytes is refused by the lexer with `syntax_unexpected`, before the parser sees it.

## Not verified

- The independent public contract and security review.
- Fuzzing beyond the two runs above. Coverage-guided fuzzing on platforms other than macOS arm64.
- Operating systems other than macOS.
- The full `go test -race ./...` and the server suite. Nothing outside `modules/formula` imports it.

### Step 3 review outcome

Public-contract and security review of 02240d36 (with the follow-up tests): APPROVE WITH CONDITIONS. The parser is bounded and linear, has no panic path and accepts nothing Compile reads differently; the four deviations are accepted. Pre-merge conditions met: the commit is retitled at squash, the row-only `formula_v2` literal test and the written-form number property are added, and the full server suite is not run because no package outside `modules/formula` imports it (the change cannot alter server behaviour); `go build ./...` and `-race` on the module are run.

**Conditions for steps 4 to 6.**

- **Step 4.** The journal draft record carries the canonical print; `Restore` re-parses it with the recorded `textBytes` and limits, not the current ones, and requires the same content digest.
- **Step 6.** `formula.draft` accepts text only, and any tree path applies `len(Print(set)) <= formula_text_bytes`; `formula.parse` and `draft` return only the code and offset of a `SyntaxError`, in responses and logs; `textBytes` comes from `formula_text_bytes`, and the 4,096 command value cap is not raised for this field; the command contract tests pin the error codes and offsets.

# Step 4a. Registry v2 rules

Author's verification on 2026-12-03, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2074`, branch `feat/HYB-207-step4` from main `6266869f`. Step 4b, the format (`Op`, `Restore`, pins), was not started. 4a alone changes about 1,600 lines, so the two together would exceed the step size. The independent financial and DBA review has not run yet.

## What changed

- **`types.go`:**
  - `Difference{Subject, SubjectDigest, State, Baseline, New, Delta}` with the states `changed`, `without_value` and `failed`.
  - `Impact` gains `ResultDigest`, `Currency`, `Absolute`, `Requester` and `Differences`.
  - `Approval` is now `{Request, RequestDigest, Policy, Requester, Approvers, Subject, Amount, At}`.
  - `ImpactRecord` gains `RecordedBy`, `ResetBy` and `ResetAt`.
  - `RevisionView` gains `Limits`, `ProfileID`, `ProfileRevision`, `ActivatedBy`, `EffectiveFrom` and `WithdrawnBy`.
  - `RegistryLimits` gains `Subjects` (1 to 100,000) and `TextBytes` (256 to 4,096).
- **Signatures:**
  - `RecordImpact(ws, set, n, actor, impact)`
  - `RecordApproval(ws, set, n, approval)`
  - new `ResetApproval(ws, set, n, actor)`
  - `Activate(ws, set, n, actor, effectiveFrom)`
  - `Withdraw(ws, set, n, actor, reason)`
- **`Draft`** refuses with `ErrLimit` a set whose canonical print exceeds `TextBytes`.
- **`RunCheck`** stores the limits and profile identity it checked under, and returns `ErrInvalid` without recording anything when `compile` fails internally (step 1 review condition).
- **New files:** `impact.go` holds impact validation and `RecordImpact`; `approval.go` holds approval, reset, activation and withdrawal.

## Rules

- **Impact.** In order, a call is refused:
  1. `ErrInvalid` for a malformed header. The header fields are the counts (`changed + without + failed <= evaluated`), result digest, currency, requester and actor.
  2. `ErrLimit` when there are more differences than `Subjects`, before any entry is read.
  3. `ErrInvalid` for a malformed entry. Each entry needs a valid, unique subject and a subject digest. Its baseline must be readable under the registry profile. A `changed` entry must have readable `New` and `Delta` with `New − Baseline = Delta` exactly and `Delta ≠ 0`. The other states must have empty `New` and `Delta`. The per-state counts must equal `Changed`, `WithoutValue` and `Failed`. `Absolute` must equal the exact sum of the absolute deltas.
  4. Then not found, repeat, conflict, rejected and history limit, as in HB-206.
  - An identical repeat by another actor is `ErrConflict`.
  - A replaced impact goes to the history without its differences; its counts, subject and actors are kept.
- **Subject `formula_approval_subject_v2`.** It prints:
  - the v1 fields;
  - result digest, currency, absolute and requester;
  - the recorded-limits digest (`formula_recorded_limits_v1`: profile ID, profile revision and the seven `Limits` values);
  - the count of differences and each difference's six fields in order.
- **Approval.**
  - `ErrInvalid` for a malformed request, request digest, policy, requester or subject; for zero, duplicate or more than three approvers; or for an amount that is not readable and positive.
  - `ErrRejected` when the state is not `impact_recorded`, for an impact of another epoch, a sample, a `without_value` or `failed` entry, another subject, a requester other than the impact's, or any approver who is the author or the requester.
  - An identical repeat writes nothing. A difference in any field, approver order included, is `ErrConflict`.
- **`ResetApproval`.** It applies only to `approval_recorded` in the current epoch; anything else is `ErrRejected`. It is `ErrLimit` when the history is full. It moves the record to the history with `ResetBy` and `ResetAt` and without differences. The impact in force, its subject and its differences stay, so a new approval of the same subject is accepted.
- **`Activate`.**
  - Any repeat on an active revision with a different actor or date is `ErrConflict`.
  - The effective-from date must be a UTC midnight from today (by the UTC date of the registry clock) to today + 3,660 days, else `ErrInvalid`. A time at midnight in another location, even the same instant, is refused.
  - The author is `ErrRejected`.
  - A superseded revision keeps its actor and date.
- **`Withdraw`.** A repeat by another actor is `ErrConflict`.

## Results

- **New example tests** (`impact_test.go`, `approval_test.go`):
  - Every refusal above, alone.
  - The limit at and beyond `Subjects`, ahead of a malformed entry but after a malformed header.
  - The v2 subject printed by hand, including a negative delta, and a v1 print never matching it.
  - The subject changing with each new field, the order of differences, `Rows`, `Work` and the profile.
  - A check under changed registry limits records them for that revision only, and the subject carries each revision's own recorded limits.
  - A draft print at 256 and 257 bytes.
  - Three approvers, and copies that never share slices.
  - `ResetApproval` from all nine states, with its history entry, a second reset, a new approval after a reset, and the full history.
  - Activation:
    - the effective-date bounds (yesterday, not midnight, KST midnight, UTC midnight in KST, beyond 3,660 days, zero, today at the last instant, the far bound);
    - the author refused;
    - repeats and conflicts;
    - actors in the views.
- **Existing tests** were adapted to the new signatures. `TestRecordImpact` and `TestRecordApproval` were replaced by the new files. `TestStates`, the activation, withdrawal and tenant tests, the concurrency tests and the HB-206 model property pass with the new arguments.
- **Properties:**
  - `TestHistoriesAgainstAModel` (seed 2062, 4,000 histories of 60 steps) now includes `ResetApproval`, with its outcomes `ok`, `not_found`, `rejected` and `limit` all met. Its forced opening phase now runs revisions 1 and 2 in turn, so `superseded` is still reached.
  - `TestDifferencesAgainstAnExactReference` (seed 2078, 5,000 impacts of up to seven differences) checks acceptance against a `math/big.Rat` reference of each delta and the sum of magnitudes, with one in four cases perturbed (absolute shifted, or one delta negated). Counts: 2,777 accepted, 2,223 refused, 3,960 with changes.
- **Commands.**
  - `gofmt -l modules packages` returned nothing.
  - `go vet ./modules/...` and `go build ./...` were clean.
  - `GOOS=linux GOARCH=386 go test -c ./modules/formula/` compiled.
  - `go test -race -count=1 ./modules/formula/...` passed in 105.6 s.
  - The source-scan file count moves from eight to ten.

## Hand mutants

A script outside the repository applied 61 mutants in place, one at a time, running `go test -count=1 ./modules/formula/` and restoring the file each time.

- **First pass.** 50 were killed and 4 did not compile; the 4 were rewritten in a form that compiles and killed.
- **Survivors.** Six survived and were killed after new tests:
  - a baseline of a `without_value` or `failed` entry, which was not read before;
  - an unknown state whose counts add up;
  - a zero delta with a matching absolute;
  - the without-value count;
  - repeats that differ only in requester or in one entry;
  - UTC midnight given in another location.
- **Removed guard.** One check survived because it repeated the per-state counts: the entry count equal to `changed + without + failed`. The guard was removed, which made the unknown-state guard necessary, and that guard is now killed.
- **Two more mutants** were added and killed: the changed and failed counts unchecked.
- **Covered gates:**
  - impact form, bound, entries and arithmetic;
  - repeat and conflict;
  - history without differences;
  - each subject and limits field;
  - draft print length;
  - recorded limits in the view and in the subject;
  - approval form, count, duplicates, amount and repeat fields;
  - segregation of author and requester;
  - copies;
  - reset epoch, history, actor, state and sequence;
  - effective-from bounds, midnight and location;
  - activation by the author, and its repeats;
  - withdrawal repeat.

## Deviations from the design

- `Amount` is in `Approval`, recorded with the request, and not in `Impact`. Design 4.6 lists `Amount` in `Impact`, but R24 as revised in round 2 fixes it at request time, outside the impact subject.
- Subject v2 also prints every recorded difference, not only the result digest. The module cannot recompute the server's result digest, because unchanged subjects are not stored. Printing the entries binds what the registry holds to the approved subject.
- `RegistryLimits.TextBytes` is new. `Draft` enforces the print length, so step 4b's `Restore` can re-parse the draft print under the recorded value (step 3 review condition).
- `RunCheck` takes no actor; the journal envelope records the actor in step 6.
- Approval requires the impact's requester as `Approval.Requester`; the server condition in design 4.8 becomes a module refusal.
- Refusal kinds: an effective-from date out of range is `ErrInvalid`, checked after the lookup because it depends on the clock. Approvers equal to the author or requester are `ErrRejected`.
- The step 2b condition is met in part. Limits are stored per revision and used for the subject, and compiled revisions keep theirs. A changed limit is exercised by setting the registry's limits inside the test; the settings path, a restart restoring under new limits, belongs to step 4b.

## Not verified

- Step 4b: `Op`, `Restore`, the draft print re-parsed under the recorded `TextBytes` and limits, encoding pins, journal-prefix and forged-op properties.
- The `RunCheck` `ErrInvalid` path, which is unreachable: `compile` reports an internal error only when `exact.Of` refuses a parsed decimal.
- The full `go test ./...` and the server suite. Nothing outside `modules/formula` imports it; `go build ./...` passes.
- Operating systems other than macOS, and running on 32-bit; only the `linux/386` test build was checked.
- The independent financial and DBA review.

### Step 4a review outcome

Financial and DBA review of 03f87363: APPROVE WITH CONDITIONS, with no blocking issues. Impact amounts are exact, and separation of duties matches R8. No two different impacts can share a subject digest, because every field is length-prefixed. A reset cannot let a stale impact be approved. Activation dates are bounded. All seven deviations are accepted.

**Recorded before merge.**

- An Absolute or sum that overflows the profile's result bound is refused as `ErrInvalid`. This is safe but unexplained.
- Only the impact in force keeps its differences; history drops them. The journal must therefore keep them, or a historical subject digest cannot be recomputed.
- Profile identity in the limits digest relies on the convention that the profile revision is bumped whenever the profile changes.

**Conditions.**

- **4b.** Re-parse the canonical print under each revision's recorded limits and profile, and test a limits change after check.
- **5 and 6.**
  - Map an overflowing Absolute or sum to a distinct, explained refusal.
  - The journal records the actor of check, impact, reset, activate and withdraw, and stores impacts as a header plus parts of 250 differences.
  - Pin the subject v2 and limits v1 encodings, and prove that replay recomputes the same subject digest.
  - Enforce the impact-room reservation (4.9) before a 100,000-subject impact, and measure its size and memory at the limit.
- **8 and 9.**
  - `request_approval` requires the actor to be the impact's requester, recomputes the manifest, refuses mixed currencies, and takes the Amount as the top authority limit.
  - `activate` checks epoch, subject and manifest under one lock before `approvals.Execute`, and computes `effective_from` in UTC.
  - A revision that is not active is withdrawn only by holders of `author_formulas`.

## Step 4b: journal, Restore and format pins

### What changed

- `journal.go` adds the journal:
  - `Op` with the format label `formula_op_v1`, plus `EncodeOp` and `DecodeOp`. `DecodeOp` refuses unknown members, trailing data and any other format.
  - The `Recorder` interface, `ErrJournal` and `ErrNotRecorded`, and `Failed`.
  - `Restore` and replay.
- Every write records its op before mutating anything, following the `modules/fx` pattern:
  - `ErrNotRecorded` passes through and leaves the registry usable.
  - Any other recorder error makes the registry fail, and the failure is sticky.
- `RunCheck` now takes an actor. `RevisionView.CheckedBy` reports it.
- During replay, `Draft` and `RunCheck` use the op's recorded limits and `TextBytes` instead of the registry's current ones.

### Op format

- Every record carries `format`, `kind`, `at` (UTC), `workspace`, `set`, `revision` and `sequence`. `sequence` is the family sequence after the write.
- Kinds and their members:

| Kind | Members |
| --- | --- |
| `draft` | `actor` (author), `digest`, `print` (canonical text), `text_bytes`, `limits`, `profile` (id, revision) |
| `check` | `actor`, `limits`, `profile`, `check` (the resulting `state`, `checked` or `check_failed`; the `findings` count; and `findings_digest`, labelled `formula_check_findings_v1`) |
| `impact` | `actor`, then `impact`: the header fields, `parts` and the `subject` digest |
| `impact_part` | `part` (`index` from 1, up to 250 `differences`) |
| `approval` | `approval` (request, request digest, policy, requester, approvers, subject, amount) |
| `approval_reset` | `actor` |
| `activate` | `actor`, `effective` (`YYYY-MM-DD`) |
| `withdraw` | `actor`, `reason` |

- An impact is written to the recorder as one batch: the header followed by its parts.
- Every kind is pinned literally, as are the subject v2, limits v1 and check-findings v1 digests.

### Replay

- `Restore(ops, recorder)` accepts only a fresh registry: no recorder, never restored, not failed, and no clock read. It groups an impact header with its declared parts. The part count is bounded by 100,000 / 250, which also keeps the arithmetic from overflowing.
- Each batch calls the public write with the recorded arguments, at the recorded time:
  - A draft re-parses its print under the recorded limits and `TextBytes`.
  - An impact rebuilds its differences from the parts.
- The write regenerates its own op or batch, which must match the record exactly. That one comparison refuses all of the following:
  - a changed content digest, because the digest is recomputed from the re-parsed text;
  - a changed subject, because it is recomputed from the journaled differences;
  - a missing, reordered or misplaced part;
  - another sequence or workspace;
  - another profile revision;
  - a time that goes backwards, because the regenerated time is the high-water mark;
  - a check outcome that differs from the recorded one, for example after a code change alters a compile decision.
- A record that the registry accepts without writing anything (a repeat) is refused. So is a write the rules reject.
- Any failure makes the restored registry fail permanently.

### Results

- `gofmt -l modules packages`: no output. `go vet ./modules/...`, `go build ./...` and `GOOS=linux GOARCH=386 go test -c` pass.
- `go test -race -count=1 ./modules/formula/...` passes in 165 s.
- **Pins.** All 8 kinds are pinned, and each round-trips through `DecodeOp`. Part counts are checked for 0, 2, 500 and 501 differences. The limits v1 and subject v2 digests are pinned. `DecodeOp` is tested against 12 refused inputs.
- **Prefix and replay-equality property** (seed 2079, 250 histories of 60 random steps over three families). After every recorded batch, a registry restored from exactly that prefix of decoded records has the same full state:
  - views, `Content` print and evaluation result of every revision;
  - the active view, with epoch and sequence.

  Each record's kind, sequence and time match the live write. Cutting the last part of an impact is refused. The run covered 4,319 prefixes, 1,023 multi-part impacts, 79 activations and 57 resets.
- **Forgery property** (seed 2080, 100 histories, 22 forgeries each applied to a random fitting record). Every forgery is refused with `ErrJournal`, and later writes fail. The forgeries are:
  - a changed digest, print or subject;
  - invalid recorded limits;
  - a changed difference;
  - a missing, reordered, other-revision or overflowing part;
  - activation by the author, or approval by the requester;
  - an invalid actor;
  - another workspace or sequence;
  - time going backwards, or a non-UTC time;
  - a repeated record;
  - another format, an unknown kind, or another effective date;
  - a changed check state, or changed check findings.
- **Check outcome.** A recorded outcome that differs from the recomputed one is refused, for both a passing and a failing check. The test simulates a compile decision changed by code by editing the record: the other state, another findings count, another findings digest, or no outcome at all.
- **Limits change after check.** The journal is restored under smaller limits (nodes 3, depth 2, work 50, `TextBytes` 256), which the content no longer fits. It restores the same state with the recorded limits, and new drafts and checks use the current limits. A restore under wider limits is also identical. A profile with another revision is refused.
- **100,000-subject impact.** 401 records totalling 15,647,899 bytes. The header is 592 bytes and the largest part is 42,667 bytes, against design 4.9's 4 KiB and 160 KiB. Recording took about 118 ms and restoring about 238 ms on this Mac.

### Hand mutants

The script is `mutants4b.py` in the session scratchpad. 25 of 25 were killed:

- **Decoding:** unknown members, trailing data and format.
- **Recorder:** a refusal failing the registry, a non-sticky failure, record after mutate for check and for impact.
- **Replay:**
  - no comparison;
  - restoring after a clock read;
  - an unbounded part count;
  - an absent part (panics);
  - an accepted repeat;
  - a non-sticky failed restore;
  - the draft or check using current limits;
  - accepting a non-UTC time;
  - replay time below the high-water mark.
- **Content:**
  - the check actor not recorded;
  - the draft without its profile;
  - parts of 251;
  - no subject in the header;
  - withdraw replayed without its reason;
  - reset or activate without its actor or date;
  - withdraw without its sequence.

In the first run, seven structural guards survived. Each was redundant with the regenerate-and-compare check, so they were removed rather than kept as untested code:

- the part index, workspace and time checks;
- the time-going-backwards check;
- the used-registry check;
- the draft `TextBytes` bound, which `Parse` already enforces.

- **Check-outcome mutants.** A second script, `mutants4b_outcome.py`, killed 6 of 7: the op without an outcome, a constant state, a zero count, the digest of nothing, the digest ignoring the formula, and the digest ignoring the count. The survivor recomputes the state after recording. It is equivalent, because it yields the same state from the same compile result.

### Deviations

- The journal is not authenticated. A coordinated edit that renames an actor to another valid actor who still satisfies separation of duties will replay. Refusal covers actors that break a rule or are invalid. Integrity of the stored records belongs to the storage layer.
- `Recorder.Record` takes a batch (`[]Op`) so that an impact header and its parts are appended together. `modules/fx` takes a single op.
- Only the per-revision limits and `TextBytes` are recorded. Registry-wide counts are checked with current values during replay: sets, revisions, history and subjects. A restore under lower counts is therefore refused rather than truncated.
- The profile is checked, not reconstructed. Replay requires the registry's profile id and revision to equal the recorded ones.
- New members use `omitempty` on strings, which is equivalent to `omitzero` for them.
- The `approval` op names its approvers in the record and has no separate `actor`. Parts carry no actor; the header carries it.

### Not verified

- Memory use at 100,000 subjects; only time and encoded size were measured.
- A storage backend, fsync behaviour and a torn final record. `Restore` refuses an impact with a missing part, but nothing truncates a torn tail.
- The independent financial and DBA review of step 4b.
- Operating systems other than macOS; only the `linux/386` test build was checked.

### Step 4b review outcome

Financial and DBA review: APPROVE WITH CONDITIONS. The pre-merge condition was to record the check outcome in the `check` op and verify it byte for byte; it is addressed in this step.

**Known limitations.**

- The sequence is per set. The format cannot detect deleted trailing records of a set or a truncated file. For example, dropping a final `withdraw` reactivates a formula.
- Restore fails in two cases:
  - registry-wide limits lowered below current usage;
  - a changed profile revision.

**Conditions for step 6.**

- **Durable appends.**
  - Write through `modules/appendjournal` and verify its hash chain at start; a broken chain refuses start.
  - Keep a tail anchor, the externally kept last sequence and hash, or record the missing tail anchor as an owner residual.
  - Add a test that dropping a final `withdraw` is detected.
  - One impact batch is one durable append. An incomplete final batch is dropped and reported; an incomplete batch anywhere else refuses start.
- **Settings.**
  - Lowering `formula_sets`, `revisions`, `history` or `subjects` below usage is refused at the setting change, naming the usage.
  - A profile revision change needs a migration or is refused.
  - Start errors name the setting.
- **Impact requests.** The request body is bounded by Subjects × the per-difference maximum, and memory is measured at the limit.

**Conditions for steps 7 to 9.**

- An approval is journaled only after `approvals.Decide` approves.
- `activate` journals after `approvals.Execute`, under one lock.
- A failed append after execution marks the journal failed and answers 503.

# Step 5. Rating formula rule

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2075`, branch `feat/HYB-207-step5` from main `605ae9ba`. The independent financial and public contract review has not run yet.

## What changed

- **`modules/rating`.**
  - **New types.**
    - Type `formula`, and `Rule.Formula *FormulaRef` (`json:",omitempty"`). `FormulaRef{Set, Target, Revision, Digest}` is the reference.
    - `FormulaRevision{Set, Revision, Digest, Epoch, Compiled}`.
    - `Result.Formulas []FormulaUse` (`omitempty`).
    - `Line.Unit` (`omitempty`).
    - Trace steps `formula` and `formula_held`.
    - Hold reasons `quantity_unit_differs`, `negative_cost`, `negative_output` and `zero_weight`.
  - **`CompileWith(profile, limits, policy, formulas)`.** `Compile` refuses a `formula` rule, and refuses a `Formula` reference on any other rule type.
  - **`formula.go`** holds the binding check, the evaluation and the distribution. `Rate` now asks a rule which line values it needs.
  - Existing rules behave and encode exactly as before. The algorithm label stays `rating_v1`.
- **`modules/formula`.** `Compiled` gains five accessors that rating reads:
  - `Digest()`, the content digest computed from the compiled set and equal to the registry's digest for the same content;
  - `Profile()`;
  - `Variables()` and `Rows()`, both copies;
  - `Signature(target)`, giving the selected formula, its output type, quantum and mode.

  There is no change to evaluation, digests, the registry or the journal.
- No file outside `modules/` changed.

## Rule format and binding (`ErrInvalid` unless stated)

- A formula rule takes no rate, margin, price, amount, included quantity, tiers, discounts, minimum or maximum (R22). It may sit at any level.
- `CompileWith` checks every given revision:
  - a valid set and a revision of 1 or more;
  - a lowercase 64-hex digest and an epoch of 0 or more;
  - a non-nil `Compiled` whose `Digest()` equals the given digest;
  - the same profile id and revision as rating's profile.
- No set and revision may be given twice. Every given revision must be bound by a rule, and every rule must find its set, revision and digest among the given revisions.
- The bound set must have:
  - no scalar variable;
  - rows that are a subset of `cost`, money in the policy currency, and `quantity` of kind quantity (the formula module already requires a unit).
- Its target must exist, with output money in the policy currency and the policy's quantum and mode.
- `Work(target, Limits.Lines)` must not exceed the compiled revision's recorded `Limits.Work`.

## Rating

- **Needed values.**
  - A formula rule needs each line's `cost` when the set has a `cost` row, or when the set has no `quantity` row, because the distribution is then by cost.
  - It needs `quantity` when the set has a `quantity` row.
  - A missing needed value holds the rule exactly as today (`cost_not_known`, `quantity_not_known`, `rule_held`, trace `held`). This happens before the formula is evaluated, including for a value used only in an untaken branch (the 2a condition).
- **Holds before evaluation.** These hold the rule with trace `formula_held(set/revision; digest) = reason`, and every line is `rule_held`:
  - a line whose `Unit` is not the set's quantity unit, including an empty unit, or a pool of mixed units;
  - a negative needed cost;
  - a zero total weight.
- **Evaluation.**
  - Only the declared rows are passed to `EvaluateRows`, as the 2b condition requires.
  - More lines than the compiled revision's `Rows` give `ErrLimit` for the whole call.
  - A formula reason, or a negative output, holds the rule.
- **Distribution.** The value is distributed by the existing largest-remainder allocation, by quantity when the set has a `quantity` row and by cost otherwise. The trace is `formula(set/revision; digest) = amount` followed by `total`.
- **`Result.Formulas`** lists each revision bound by a rule that had lines, whether rated or held, with its digest and epoch, sorted by set and then revision.

## Results

- **Commands.**
  - `gofmt -l modules packages apps` reported nothing.
  - `go vet ./modules/... ./packages/... ./apps/api/...` and `go build ./...` passed.
  - The `linux/386` test builds of formula and rating passed.
  - `go test -race -count=1 ./modules/formula/... ./modules/rating/...` passed.
  - `go test ./modules/pricingpolicy/... ./modules/vmhistory/...` passed.
  - Server tests matching `Pricing|ApprovalProducer|CandidatePricing|Normalized|VMStatement` passed with `-race`: 48 tests, 44 s.
- **Existing results unchanged.**
  - All 32 rating pins pass unchanged.
  - `Compile` and `CompileWith(…, nil)` give byte-identical results for every pin case.
  - The JSON of a rule without `Formula`, a line without `Unit`, and a result without formulas are pinned literally.
  - A formula rule encodes `"Formula":{"Set":…,"Target":…,"Revision":…,"Digest":…}` after `Maximum`.
- **New pins.** Six SHA-256 pins of the JSON `Result`: whole volume in the first and third tier, cost markup, a unit hold, a formula-reason hold, and an unknown-value hold.
- **Acceptance of 7.5.**
  - `Compile` refuses a formula rule. Every binding refusal is covered, 37 cases.
  - A pool is priced by the whole-volume set at 60, 600 and 6,000 gb, with the results checked by hand: 600 as 200 and 400; 4,800 as 800 and 4,000; 36,000 as 6,003 and 29,997. It is distributed by quantity, and by cost (147 as 110 and 37). A set with both rows is distributed by quantity.
  - Held: zero weight, a negative cost (cost-weighted, and under a cost row weighted by quantity), a negative output, another unit, a missing unit, mixed units, and a formula reason (`division_by_zero`).
  - An unknown row value holds before evaluation.
  - A binding one line above the recorded work is refused; at the bound it is accepted.
  - A revision or digest mismatch is refused.
  - RATE01 at module level: three recompilations with the input lines reordered give identical bytes.
- **Property** (seed 2075, 3,000 pools of 1 to 8 lines), against two independent oracles:
  - A `big.Rat` recomputation of the formula with half-even rounding at quantum 1 or 0.01. The shares sum to the total, and each share is within one quantum of its exact proportional share.
  - A differential against the built-in rules. A whole-volume formula equals rating's `volume` rule. A cost markup with a factor of 1 or more equals the `markup` rule, charge for charge.
  - Counts: 199, 413 and 686 pools in the three tiers; 1,272 cost pools, 833 of them compared with `markup`; 171 mixed-unit, 45 zero-quantity, 169 negative-cost and 45 zero-cost holds.

## Hand mutants

The script is `mutants5.py` in the session scratchpad. 44 of 45 were killed:

- **Rule shape:** a stray reference, discounts, minimum and maximum.
- **Binding:**
  - the rule digest, scalar variables, cost row type and currency, quantity row kind, unknown rows;
  - output type, quantum and mode;
  - the work bound (removed, off by one, measured at the formula rows);
  - given entries, epoch, compiled digest, profile id and revision, duplicates, unused revisions.
- **Evaluation:**
  - which values are needed (both directions);
  - the unit, negative-cost and zero-weight holds;
  - the weighting by quantity;
  - the cost row passed;
  - the formula limit as `ErrLimit`;
  - the negative-output hold, quanta padding and sign.
- **Trace and result:** the formula step, the label, the epoch in the use, the use recorded at all, `NoRuleHeld` on a hold, and the rule total added.
- **Formula accessors:** the digest, shared rows, the signature quantum, and variables swapped for rows.

The survivor is the self-check that the distributed charges sum to the formula amount. It is unreachable because the allocation is exact; the same check guards the built-in rules.

Two guards survived the first run and were removed as redundant:

- the reference-field check, because an invalid reference can never match a validated given revision, and `Signature` validates the target;
- a row-count check before `EvaluateRows`, which refuses the same case with `ErrLimit`.

A third survivor, cost needed only with a cost row, led to a new test: a set without rows is distributed by cost and holds a line without a cost.

## Deviations from the design

- `Line.Unit` is new, because 4.11 compares a line's quantity unit with the set's and rating lines had no unit. Until the server fills it (step 9), any formula rule with a `quantity` row holds, which fails toward not billing.
- `CompileWith` is stricter than 4.11:
  - it checks that each compiled revision's own digest and profile match;
  - it refuses duplicate and unbound revisions.
- A set with neither row is distributed by cost (R22's "else by cost"), so it needs each line's cost.
- A zero total weight holds the rule even when the formula's value is zero (R22).
- Holds that are not formula reasons, such as unit, negative cost, zero weight and negative output, use `formula_held` with a rating reason. Their lines are `rule_held`.
- `FormulaRevision` carries no state. The rule binds the given compiled revision by digest, profile and epoch. Checking that the revision is active and approved, and that the usage period starts on or after its effective-from date, is the caller's job in step 9 (4.11 server bullet).

## Not verified

- **4a condition.** An overflowing Absolute or sum should get a distinct, explained refusal. Step 5 does not touch the impact amount path (`formula/impact.go` `amount`), so this stays open for steps 6 and 7.
- **`pricingpolicy`.** Its `bounded` walk does not follow the `Formula` pointer, and its copy of rules is shallow. Formula rules are still refused there, because `pricingpolicy` compiles with `Compile`. Step 9 must bound and deep-copy `FormulaRef`.
- **Tests not run.** The full `go test ./...` and the full server suite; only the targeted server tests ran.
- **Platforms.** Operating systems other than macOS; only the `linux/386` test builds were checked.
- **Review.** The independent financial and public contract review.

### Step 5 review outcome

Financial and public-contract review of 2978dacc: APPROVE WITH CONDITIONS, with no blocking issues.

**What the review confirmed.**

- **Rounding.** The formula output is rounded once at the policy's quantum and mode.
- **Allocation.** Shares sum exactly through the existing largest-remainder allocation.
- **Binding.** The binding refuses every unsupported shape. A policy without formula rules compiles byte-identically, so keeping `rating_v1` is safe.
- **Public contract.** The new JSON members are `omitempty`, and the existing encodings are pinned.
- **Deviations.** All five are accepted.

**Recorded before merge.**

- **Credits.** A credit with a negative cost always holds under a formula rule. Pricing credits through formulas is an owner decision; until then a held credit is shown, never dropped.
- **Epoch.** `Result.Formulas` carries the epoch, so re-rating must pass the recorded revision and epoch, never the current ones.
- **Gap in `pricingpolicy`.** `bounded` does not follow the `Rule.Formula` pointer, and rule copies are shallow. This cannot be reached today, because `pricingpolicy` compiles through `rating.Compile`, which refuses formula rules.

**Conditions.**

- **Before `pricingpolicy` accepts formula rules (step 9).**
  - `bounded` follows pointers, and `Rule.Formula` is deep-copied on record and on read.
  - Tests cover aliasing and the size bound.
- **Step 9.**
  - **Capture.** Capture binds a revision only while it is active, approved and in the current epoch, and only when usage starts on or after its effective-from date.
  - **Re-rating.** Re-rating resolves the recorded revision in any state, checks its digest and passes the recorded epoch. A different binding or an inactive recorded revision answers `errCandidateConflict`.
  - **Tests.** Withdrawn and superseded revisions are tested.
  - **Units.** `Line.Unit` is filled from the usage unit, with a mixed-unit hold test.
  - **Candidate schema.** Schema v8 is used only when a formula rule is present, and the v5 to v7 bytes are unchanged.
- **Steps 6 to 8.**
  - The trace steps `formula` and `formula_held` and the hold words `quantity_unit_differs`, `negative_cost`, `negative_output` and `zero_weight` go through terminology review.
  - Reads show the set, revision, digest and epoch for each rule.

# Step 6a. Formula settings, workspace bound and journal

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2076a`, branch `feat/HYB-207-step6a` from main `662bb4fc`. The independent tenant, DBA, public-contract and security review has not run yet.

## Split

- **Step 6a (this change).**
  - The sixteen `formula_*` settings, with the journal capacity check.
  - The workspace bound in the registry.
  - The distinct amount refusal `ErrAmount`.
  - The persistent formula journal through `modules/appendjournal`, with restore at start.
- **Step 6b.**
  - The rights `author_formulas`, `run_formula_impact`, `approve_formula_changes` and `activate_formulas`.
  - The commands parse, draft, check and withdraw. Activation stays out of step 6.
  - The reads (`GET /api/v1/formulas`, `/formulas/{set}`, `/formulas/{set}/revisions/{n}`, `.../impact`), OpenAPI pins and terminology entries.
- **Shared server files.** The server files shared with HYB-209 get only small edits:
  - `settings.go`: the fields, the group entry and one `validate` line.
  - `server.go`: one field.
  - `seed.go`: one start step and one release.
  - `ledger.go`: one `Close`.
  - `trust_hold_test.go` and the OpenAPI pins are untouched; the count stays 334.

## Settings

The settings follow design 4.10: names, ranges and defaults, and the `formula-prelaunch` profile revision 1 (input 14.8, result 16.8, intermediate 80). A start with a value outside a range, or with a capacity that does not fit, fails with `ErrConfig` naming the setting:

- **`formula_journal_reserve_mib`.** The reserve must hold one 4 KiB withdrawal for every set: workspaces × sets × (4 KiB + 256 bytes of line overhead).
- **`formula_journal_mib`.** The journal must hold the reserve, the room for one impact at `formula_impact_subjects` (4 KiB + ⌈subjects/250⌉ × 160 KiB, each with 256 bytes of overhead) and 1,024 settings records.

## Journal and restore

- **Location and records.**
  - The journal is `<data>/formula/journal.jsonl`. Its first record is `settings`.
  - Every formula op is one `command` record `{actor, reason, op}`, appended with its own fsync. Impact parts omit the reason, which the header carries.
  - `discard` marks a dropped impact.
- **Before any append.** A write encodes all its records first. It is refused with `formula.ErrNotRecorded` when:
  - a record exceeds its kind's maximum: settings 1 KiB, draft 8 KiB, approval reset 2 KiB, impact header 4 KiB, part 160 KiB, every other kind 4 KiB;
  - the batch would enter the reserve, unless it is a single withdrawal;
  - the write names no actor.

  A refused write leaves the registry usable.
- **Append failure.** A failed append marks the host and the registry failed. Every later write answers `formula.ErrJournal`.
- **Integrity at start.**
  - `appendjournal` verifies the hash chain. A changed byte gives `ErrCorrupt`, and start is refused.
  - The `.head` file is the tail anchor (last sequence and hash). A removed final record, such as a dropped final withdrawal, gives `ErrTruncated`, as does a torn final line that `.head` had already confirmed. Both refuse start; tests cover both on a real file.
  - The journal opens with `DropTorn`. An unconfirmed torn final line is truncated and logged with its byte count. If that line was an impact part, the batch becomes an incomplete final impact, which start discards durably (test `TestATornFinalPartBecomesAnIncompleteImpactAndIsDiscarded`).
- **Impact batches.** An impact and its parts form one batch.
  - **Incomplete at the end.** The batch is dropped: start appends a durable `discard {from, records}` and logs a warning naming both.
  - **Incomplete elsewhere.** An incomplete batch followed by anything other than its matching discard refuses start, as does a stray or mismatched discard, a part outside its impact, a first record other than settings, an unknown kind and a command without an actor.
- **Usage against settings.** Before restore, the usage the journal holds is compared with the settings. Start is refused with `ErrConfig` naming the setting and the usage, for example `it holds 2 workspaces, more than the setting allows (1) …: formula_workspaces`:
  - workspaces;
  - sets in one workspace;
  - revisions of one set;
  - replaced impacts of one revision (impacts − 1 + approval resets);
  - subjects in one impact.
- **Profile.** A draft or check recorded under a profile other than the current profile ID and revision refuses start with `ErrConfig` naming the `formula profile`. A profile change therefore needs a migration.
- **Restore.** The ops are replayed through `formula.Registry.Restore`, which re-verifies every transition, digest and check outcome. A changed settings record is appended once; an unchanged restart appends nothing.

## Module changes

- **`RegistryLimits.Workspaces` (1–4096).** A draft that would create a new workspace beyond the limit answers `ErrLimit`.
- **`ErrAmount`.** Some bound failures now answer `ErrAmount`, "an impact amount or the sum of its differences exceeds the profile's bounds", instead of `ErrInvalid`:
  - **`ErrAmount`:** a running sum of the deltas beyond the result bound, a `New − Baseline` subtraction beyond the bounds, and an `Absolute` beyond the input bound. The absolute is parsed under the input bound, so a sum inside the result bound but beyond the input bound is refused with `ErrAmount`.
  - **Still `ErrInvalid`:** an individual baseline, new value or delta beyond the input bound, and any unreadable number. `impact_test.go` pins this ("a delta beyond the input bound").
- **`MaxParts`.** The constant is exported for the journal reader.

## Measurements

**Widest records.** All IDs are 128 bytes, numbers have 24 characters, and the print is 4,096 bytes of `row a number;\n`. The reason is either 256 bytes of `"`, which escapes to 512 bytes, or 256 plain bytes.

| Kind | Bytes (256 `"`) | Bytes (256 plain) | Maximum |
| --- | --- | --- | --- |
| draft | 6,115 | 5,859 | 8,192 |
| check | 1,725 | 1,469 | 4,096 |
| impact header | 1,941 | 1,685 | 4,096 |
| impact part (250 differences) | 89,985 | 89,985 | 163,840 |
| approval | 2,259 | 2,003 | 4,096 |
| approval reset | 1,252 | 996 | 2,048 |
| activate | 1,244 | 988 | 4,096 |
| withdraw | 1,259 | 1,003 | 4,096 |
| settings | 558 | — | 1,024 |

**Largest impact.** The run recorded a 100,000-subject impact: 401 records, 28,557,425 journal bytes, inside the room check. It used 304 MB of total allocation, 108 MB of heap in use after the append, and 4.1 s. Restoring it at start took 671 MB of total allocation and 0.63 s. These are single runs on the development machine, not a capacity certification.

## Tests

- **Module.**
  - `TestAnImpactBeyondTheProfileIsRefusedWithItsOwnReason`.
  - `TestTheWorkspaceBound`.
  - Limits cases for workspaces 0 and 4097.
- **Server.**
  - `formulajournal_test.go`:
    - restart byte equality over draft, check, impact (three parts), approval, reset, a second impact, approval, activate, a second draft and withdraw;
    - ten damage cases;
    - an incomplete final impact dropped and reported, then later writes and a second restart;
    - an incomplete impact before other records;
    - a torn final part that is discarded;
    - exactly 1,023 and 1,024 settings records;
    - lowering each of five settings, with history counting an approval reset;
    - a profile change for a draft and for a check.
  - `formulajournal_size_test.go`: widest records, oversized and reserve refusals with no append, the unattributed write, and the largest-impact measurement.
  - `formulasettings_test.go`: ranges, flags, the capacity boundaries and a failed append.
- **Hand mutants.** The script `mutants6a.py` sits in the scratchpad, outside the repository. All 28 mutants are killed. The first run left three survivors and five that did not compile:
  - The reserve `<` to `<=` and the impact parts rounded down survived. Exact-boundary capacity cases now kill them: 4,096 × 1 sets at 17 and 16 MiB, and 1,000 and 1,001 subjects in a 3 MiB journal.
  - Resets left uncounted in history survived. The lowering test now records an approval reset, and the case expects 3 replaced impacts.
  - The five non-compiling mutants were rewritten. Four of them had failed only because the disk was briefly full.

## Deviations

- **Durable append per impact batch.** An impact batch is not a single durable append. A 100,000-subject impact is about 28 MB, beyond `appendjournal`'s 1 MiB line limit. Each record is its own fsynced append. An incomplete final batch is dropped through a durable `discard` record and reported, and an incomplete batch anywhere else refuses start.
- **Tail anchor (owner residual).** The tail anchor is `appendjournal`'s `.head` file in the same directory. Deleting the journal and `.head` together, or rolling both back to an earlier consistent pair, is not detected. An externally kept last sequence and hash is an owner residual.
- **Usage refusals.** Usage limits are refused at start, which is when settings changes take effect, not at a separate runtime setting change.
- **Profile refusal.** The profile refusal covers drafts as well as checks under the old profile.

## Deferred to step 6b or later

- **Step 6b.**
  - **Request limits.** The impact request body bound (subjects × per-difference maximum) and its memory measurement at the HTTP limit.
  - **Commands.** `formula.draft` taking text only, parse and draft errors returning only the `SyntaxError` code and offset, `textBytes` from `formula_text_bytes` under the unchanged 4,096 command value cap, and command contract pins.
  - **Reads and copy.** The reads showing set, revision, digest and epoch, and the terminology entries.
- **Command reason.** The reason a command records must be capped at 256 bytes (`maxRationale`) so that the measured maxima hold.

## Not verified

- No independent review has run.
- No HYB-209 step 5a merge interaction was tested.
- No test covers power loss between fsync and the `.head` update beyond `appendjournal`'s own tests.
- The memory figures come from a single run each.

## Step 6a review outcome

Tenant, DBA, public-contract and security review: APPROVE WITH CONDITIONS.

**Resolved before merge.**

- **P1. `ErrAmount` wording.** The module change now matches the code. A sum, subtraction or absolute beyond the bounds answers `ErrAmount`; an individual baseline, new value or delta beyond the input bound stays `ErrInvalid`.
- **M1. Merge with main.** `origin/main` was merged in, bringing HYB-209 step 5a and HYB-179 step 10 (`d400eeeb`). The result is squashed into one commit on top of `d400eeeb`.
  - `seed.go` keeps both the `fx-journal` and `formula-journal` start steps and both releases.
  - `settings.go` keeps both field blocks, both groups and both `validate` lines.
  - The trust-hold count stays at main's value, because step 6a registers no hold entries.
- **M2. `DropTorn`.** The formula journal opens with `DropTorn`. An unconfirmed torn final line is dropped and logged. A torn final part becomes an incomplete batch followed by a durable discard, and a test covers it.
- **6b-5, done now.** A test covers exactly 1,023 and 1,024 settings records: the 1,024th is appended, and a change beyond it refuses start.

**Conditions for steps 6b to 9.**

- **6b-1. Reserve.** The reserve serves only withdrawals of active revisions, or it is sized for the set that may use it. A test shows that withdrawing stale revisions cannot exhaust it.
- **6b-2. Startup cost.** Restore currently allocates about 23 times the journal size and grows with the whole journal, so C3 is not met. One of these is required:
  - measure peak heap and time at a full default journal;
  - cap `formula_journal_mib` to a measured bound;
  - stream the restore.
- **6b-3. Command input bounds.**
  - The command reason is at most 256 bytes.
  - The impact request body is bounded.
- **6b-4. Lowered per-formula limits.** Document that lowering a per-formula limit does not refuse start, and that old revisions keep their recorded limits.
- **Step 7. Append failure in an impact batch.** A journal append failure inside an impact batch is an unknown outcome, because a restart may apply the complete batch. A test covers it.
- **Tenant.** Before `formula_workspaces` exceeds 1, each workspace gets its own share of the journal bytes and the reserve.
- **Owner residual.** Rolling back the journal and `.head` together is not detected.

# Step 6b. Formula rights, commands and reads

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2076b`, branch `feat/HYB-207-step6b` from main `175cee30`. The independent tenant, DBA, public-contract and security review has not run yet.

## Scope

- **Not split.** This step is one change of about 1,450 lines: rights, commands, reads, OpenAPI read paths, terminology and the step 6a conditions.
- **Still out of scope.** `formula.impact_start`, `request_approval`, `approve`, `reject` and `activate`, the approval stage and `viewer_may_approve` belong to steps 7 to 9.

## Rights and seed grants

- **Installation actions.** Four actions are added (36 to 40): `author_formulas`, `run_formula_impact`, `approve_formula_changes` and `activate_formulas`. `gate.FormulaRights()` lists them.
- **Seed grants.** The seed grants the four rights to `sample-admin` and `sample-admin-2` in the boot workspace, plus console client grants. `sample-admin-3` and members hold none, and no grant reaches another workspace.

## Commands

| Command | Right | Mutating | Fields | Trust hold |
| --- | --- | --- | --- | --- |
| `formula.parse` | `author_formulas` | no (no rationale) | `text` | allowed (read-only list) |
| `formula.draft` | `author_formulas` | yes | `set`, `revision`, `text` | refused, changes state |
| `formula.check` | `author_formulas` | yes | `set`, `revision` | refused, changes state |
| `formula.withdraw` | `author_formulas`; an active revision also needs `activate_formulas` | yes | `set`, `revision`, `reason` (`mistake`, `replaced`, `refused`, `stopped`) | allowed, stops an effect |

- **Where commands run.**
  - Commands run only in the boot workspace against target `formulas`. Another workspace or target does not resolve.
  - Commands need the console client and a human session.
  - The rationale is at most 256 bytes and must be printable text.
  - Mutating commands need step-up.
- **The trust-hold table.** It grows from 334 to 337 rows. `formula.parse` is non-mutating, so it is allowed during a hold through the read-only list instead.
- **Text handling.**
  - `formula.Prepare` parses the text under `formula_text_bytes`. `Parse` refuses a canonical print longer than the setting with `syntax_too_long` at offset 0. `Registry.Draft` keeps its own print bound for any tree, so the bound applies on every path.
  - An earlier copy of the print check in `Prepare` was redundant, and its mutant survived, so it was removed.
  - The command value cap stays at 4,096 bytes: a longer `text` is `invalid_request` with fields `[text]`.
  - `formula.draft` accepts text only.
- **Parse answers.**
  - **Accepted text:** `outcome=parsed`, `print`, `digest`, `findings` (`code:formula`, comma-separated, cut to 4,096 bytes) and `findings_count`.
  - **Syntax error:** exactly `outcome=syntax_error`, `syntax_code` and `syntax_offset`.
- **Draft syntax error.** A draft with a syntax error is refused `invalid_request` with fields `[text]`.
- **What is logged.** The log line `formula_syntax` holds the code, offset, command and user. The text is never echoed or logged, and tests check both.
- **Refusal codes.** Codes follow the commands catalogue:

  | Error | Code |
  | --- | --- |
  | `ErrInvalid` | `invalid_request` |
  | `ErrNotFound` | `invalid_stage` |
  | `ErrConflict` | `revision_conflict` |
  | `ErrRejected`, `ErrLimit`, `ErrNotRecorded`, `ErrAmount` | `prerequisite_failed` |
  | A failed journal | `dependency_unavailable` |
  | A missing right | `permission_denied` |

- **Command answers.** A mutating command answers `set`, `revision`, `state`, `digest`, `epoch`, `findings` and `findings_count`, and journals `{actor, reason, op}`.

## Reads

The reads are listed under `x-reads`, require `administer_installation` admission, and refuse a `workspace` parameter with `invalid_request`.

| Read | Answer |
| --- | --- |
| `GET /api/v1/formulas?after=&limit=` | Sets ordered by name, each with `active_revision`, `active_digest`, `epoch` and `revisions`; `next` |
| `GET /api/v1/formulas/{set}?after=&limit=` | `active_revision`, `active_digest`, `epoch` and one page of revisions with their states |
| `GET /api/v1/formulas/{set}/revisions/{revision}` | `state`, `digest`, `epoch`, canonical `print`, `findings`, actors, withdrawal, recorded profile and limits, effective date, times, impact summary with approval, `replaced_impacts` and `viewer_rights` |
| `GET .../impact?after=&limit=` | Listed differences in manifest order, each labelled `would_differ`, paged by position; 404 when no impact is recorded |

- **Paging.** `limit` defaults to `formula_page` and may not exceed it.
- **Tenant boundary.** Another workspace's set answers the same bytes as a missing one, 404 `unsupported_command`. Tests compare the bodies for the set, revision and impact reads.

## Step 6a conditions

- **6b-1. Reserve for active-revision withdrawals only.**
  - The registry marks a withdraw op `was_active` when the revision was active. Replay re-derives the mark, so a flipped mark refuses start. A new forgery kind and a pin cover this.
  - Only a single `was_active` withdrawal may enter the reserve, and at most one revision per set is active. The reserve of workspaces × sets × 4 KiB therefore covers every possible stop.
  - A test fills the journal to the reserve. Withdrawals of two stale drafts and a later draft, and a new draft, are refused with no append. Stopping the active revision is admitted.
- **6b-2. Startup cost.** A full default journal was measured, with no cap and no streaming: 1,074,338,731 bytes, 657 impacts of up to 10,000 subjects.

  | Measure | Value |
  | --- | --- |
  | Restore time | 35.2 s |
  | Peak heap | 5.08 GB (4.7× the journal) |
  | Total allocated | 27.2 GB |
  | Live after start | 202 MB |

  - The default test run measures 16 MiB: 0.49 s and 4.5× peak.
  - It fails if the heap still live after start exceeds the journal size. The peak heap is only logged, because it depends on collector timing and the rest of the test process: one targeted run measured 17.8× at 16 MiB.
  - Set `HYB_FORMULA_RESTORE_MIB` to measure another size.
  - **Root decision after review.**
    - `formula_journal_mib` now defaults to 256 MiB, down from 1,024.
    - Its maximum is 1,024 MiB, down from 65,536. That is the largest measured size.
    - A larger value refuses start, for example `configuration is invalid: 4096 is outside 1 to 1024: formula_journal_mib`. Every out-of-range setting error now names the value and the range before the setting name.
    - The default still holds the reserve, one 100,000-subject impact (about 64 MiB) and 1,024 settings records. With 100,000 subjects, the reserve may be at most 192 MiB, and the boundary cases are tested.
  - **Sizing guidance.**
    - The measured peak heap is 4.7× the journal at 1,024 MiB, about 5 GB.
    - The worst observed peak was 17.8× under test-process load. By that ratio, 256 MiB may need about 4.5 GB, and 1,024 MiB about 18 GB.
    - Restore time grows with the journal: 35 s at 1,024 MiB.
    - Raising the maximum needs either a streaming restore or a new measurement at the new size.
- **6b-3. Rationale cap and request size.**
  - The rationale is capped at 256 bytes; a test covers the cap.
  - Impact differences never arrive in a request body. `formula.impact_start` takes only set, revision and expected epoch in step 7, and the worker reads candidates. Every command body is capped at 1 MiB (`maxBodyBytes`), and a test covers the refusal of a larger body.
  - At the 4,096-byte value cap, with an 18-level nested formula and a 256-byte rationale, a parse allocated 89,880 bytes and a draft 196,437 bytes in one run.
- **6b-4. Lowered per-formula limits.**
  - Lowering `formula_variables`, `formula_formulas`, `formula_nodes`, `formula_depth`, `formula_digits`, `formula_rows`, `formula_work` or `formula_text_bytes` does not refuse start.
  - Each stored revision keeps the limits and `text_bytes` it was drafted and checked under. Replay and every later use apply the recorded values.
  - The new values apply only to new parses, drafts and checks. A draft checked after the change is checked under the new limits and records them.

## Step 3 and step 5 conditions

- **Step 3.** Done in this step:
  - `formula.draft` accepts text only, and the print bound applies on every path.
  - Parse and draft return and log only the syntax code and offset.
  - `textBytes` comes from `formula_text_bytes`, and the 4,096 command value cap is not raised.
  - Contract tests pin the codes and offsets: `syntax_byte` 31, `syntax_unexpected` 24 and 30, and `syntax_too_long` 0 for text and for a print.
- **Step 5.** Done in this step:
  - The trace steps `formula` and `formula_held` and the hold words have glossary entries.
  - The formula reads show set, revision, digest and epoch.
  - Not done here: showing them for each priced rule. That waits for the rating and pricing-policy reads of step 9.

## Terminology

The product glossary gains "Formula sets and revisions (HYB-207 step 6b)". The entries are AI drafts in Korean, English and Arabic for the formula concepts, states, rights, reasons, trace steps and hold words, with open questions. No native-speaker, practitioner or technical-writing review has run.

## Tests

- **Module.**
  - `TestPrepareGivesTheDraftsPrintDigestAndFindingsOrOnlyACodeAndOffset`.
  - `TestSetsAreListedInOrderWithTheirActiveRevisionPerWorkspace`.
  - The active-withdraw pin.
  - The `was_active` forgery kind.
- **Server.**
  - `formulacommands_test.go`: catalogue, rights, hold rows, seed holders and resolution; parse codes, offsets and logs; the draft, check and withdraw flows with refusals; journal attribution; the active withdrawal and restart; request size and memory.
  - `formulareads_test.go`: routes documented, paging, refusals, member denial, viewer rights and byte-identical tenant 404.
  - `formulajournal_size_test.go`: the 6b-1 reserve and the restore measurement.
- **Auth.** The action count is 40, and the formula rights are kept separate.
- **Source scan.** The formula source scan now reads 12 files, with `preview.go` added.

## Hand mutants

The script `mutants6b.py` sits in the scratchpad, outside the repository. All 20 mutants are killed:
- **Journal:** the reserve opened to any withdrawal; a withdrawal never marked active.
- **Text:** the print bound in `Parse` removed; the value cap used instead of `formula_text_bytes`; the syntax log carrying the text; the syntax refusal naming no field.
- **Commands:** the rationale cap removed; an active withdrawal without the activate right; another workspace resolving; a missing set answered as an invalid request.
- **Grants and hold:** the second administrator not granted; `formula.parse` refused during a hold.
- **Reads:** a `workspace` parameter accepted; a page above the setting; impact rows not labelled; impact paging ignoring `after`; `next` on a short page; viewer rights all true.
- **Registry:** the set list ignoring `after`; the set list unbounded.

Three mutants survived the first run and were fixed:
- The print check in `Prepare` was redundant and was removed.
- A test now refuses `limit=101` on the set and impact reads.
- One mutant that did not compile was rewritten.

## Deviations

- **Missing refusal codes.** The design lists `not_found` and `limit_exceeded`, but the commands catalogue has neither code. Following FX, a missing set or revision is `invalid_stage`, and a registry limit is `prerequisite_failed`. Reads use 404 `unsupported_command`.
- **Syntax refusals.** `formula.draft` refuses a syntax error with fields `[text]` and does not return the code and offset; `formula.parse` gives those.
- **Withdraw right.** `formula.withdraw` is catalogued under `author_formulas`. The `activate_formulas` check for an active revision happens in the handler, so the catalogue shows one permission.
- **Impact page `after`.** The impact page's `after` is a position, not a subject identifier.

## Not verified

- No independent review has run.
- There is no screen, so the terminology has not been reviewed in rendered context.
- Interaction with HYB-209 step 5b is untested; it is expected to conflict in the auth action count, `trusthold.go`, `trust_hold_test.go`, `admin.go` and `seed.go`.
- The restore measurement is a single run on the development machine with 18 GiB of memory.

## Step 6b review outcome

Tenant, DBA, public-contract and security review: APPROVE WITH CONDITIONS.

**Resolved before merge.**

- **C3, root decision.** `formula_journal_mib` defaults to 256 MiB and its maximum is 1,024 MiB.
  - The settings pins and the capacity tests are updated.
  - The default still holds one 100,000-subject impact with the reserve and settings records.
  - A value above 1,024 refuses start, and the error names the setting, the value and the range.
  - The restore measurement caps its size at 960 MiB.
- **Sizing guidance.** Recorded in 6b-2 above: 4.7× measured peak heap and a worst observed 17.8×. Raising the maximum needs a streaming restore or a new measurement.
- **Merge.** `origin/main` (`66d60750`) is merged. The result is squashed to one commit, and the diff touches only this step's files.

**Conditions for later steps.**

- **Step 7.**
  - A journal failure during an impact batch is an unknown outcome, because a complete batch on disk applies at restart. A test covers it.
  - The journal room check is rechecked against the new 256 MiB default.
- **Step 8.** Activation, and any path other than a command that changes revision state, takes `s.domain.Lock()`.
- **Step 9.** The formula reads answer 503 after a registry or journal failure, as the FX reads do.
- **Terminology.** The glossary entries remain AI drafts until technical-writing and native-speaker review.

# Step 7. Formula impact

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2077`, branch `feat/HYB-207-step7` from main `56ccddda`. The independent financial, tenant, DBA and security review has not run yet.

## Scope

- **Not split.** The step changes about 1,200 lines.
- **Command.** `formula.impact_start` takes `set`, `revision` and `expected_epoch`.
  - It needs `run_formula_impact`, a rationale and step-up.
  - The trust hold refuses it, as a change.
  - There are now 5 formula commands, and the hold count is 349, which is main's 348 + 1.
- **Job kind.** `formula_impact` is added: `PerType` 2, `PerWorkspace` 1, `Batch` 1, not repeatable, cancellable through `jobs.cancel`, worker `system:formula-impact`. It is drained in the worker loop beside bulk cleanup.
- **Reads.** The reads are unchanged. The step 6b impact read already pages the recorded differences.

## Start

- **Checks.** The revision must be `checked`, `impact_recorded` or `approval_recorded`. `expected_epoch` must equal the set's epoch, otherwise `revision_conflict`. The set's money and price types must name exactly one currency.
- **Manifest.**
  - It holds the session workspace's candidates whose policy has a formula rule for the set, sorted by identifier, with their envelope digests.
  - The digest is SHA-256 over 8-byte big-endian length-prefixed fields: `formula_impact_manifest_v1`, workspace, set, revision, epoch, count, then each identifier and digest. A test builds it by hand.
- **Refusals, all `prerequisite_failed`.** The command framework renders refusal fields only for `invalid_request`, so the reason is the handler's failure field. Tests read it through the handler.
  - `limit_exceeded`: more subjects than `formula_impact_subjects`, more parts than `jobs.Limits.Tasks`, or an unfinished impact job in the workspace. The jobs module bounds only leasing per workspace, so the server checks for a running job itself.
  - `journal_room`: the room before the reserve is less than `formulaImpactBytes(subjects)`.
- **Journal record.** `impact_started` is a new server record kind: actor, reason, workspace, set, revision, epoch, attempt, job, manifest digest, subject count and time. It is at most 2 KiB, is checked against the reserve, and is written before the job is created.
  - At start, the attempts of each revision must count 1, 2, 3 in order, otherwise start is refused. A test repeats a record.
  - The attempt survives a restart.
- **Job.** The job ID is `formula-impact:<24 hex of the manifest digest>:<attempt>`. It has one task per part of at most 250 subjects. An empty manifest gets one task, `0:0`.

## Parts and finish

- **Each subject.**
  - The candidate is re-read in the job's workspace. A missing candidate or a changed digest fails the part with `impact_stale`.
  - The input's formula binding for the set is replaced by the revision under impact. Bindings to other sets use their recorded revision and epoch.
  - Each bound revision is compiled under the candidate's profile and the revision's recorded limits, then rated with `rating.CompileWith`.
  - States: a `formula_held` trace step gives `without_value`, and a compile or rate error gives `failed`. Otherwise the total is compared with the recorded total, giving `unchanged` or `changed` with the new total and the delta.
- **Result digest.** SHA-256 over the same encoding: `formula_impact_result_v1`, the manifest digest, then each subject's identifier, digest, state, baseline, new, delta and currency. Non-changed subjects have empty new and delta. A test builds it by hand.
- **Finish.** After the last part, under the domain lock:
  - The set's epoch and the revision's state and digest must still be those at start, otherwise `impact_superseded`.
  - Every subject must be in the set currency, otherwise `impact_mixed_currency`. This is stricter than R12, which names only changed amounts.
  - The absolute sum must fit the formula profile, otherwise `impact_amount_unheld`.
  - The impact is then recorded in one journal batch: full coverage, requester and recorder the starter, reason the start rationale.
  - A refusal from the registry gives `impact_not_recorded`.
- **Reasons on the job.** Each reason is the failed task's code, and later parts of the same run fail with the same code. A cancelled job records nothing.
- **6a condition: a journal failure in a batch.**
  - An append failure during the finish leaves the task `unknown` (`impact_journal_failed`), and the job waits with `outcome_unknown`.
  - The formula journal is failed, and writes answer 503.
  - A new test fault, `formula-append`, fires after each append. The first case puts the complete header-only batch on disk, and after a restart the impact is recorded. The second leaves the header without its part, and after a restart it is dropped and discarded.
- **6b condition: room at the 256 MiB default.** `formulaImpactBytes` now includes the start record: 2,048 + 4,096 + 2 × 256 + parts × (160 KiB + 256). At 100,000 subjects that is 65,645,056 bytes. With the 16 MiB reserve and 1,024 settings records it fits 256 MiB, and a test pins the value. The settings boundary tests are unchanged.
- **Restart.** Jobs and runs are held in memory. After a restart the old job no longer exists and nothing is recorded. A new start gets attempt 2 and records.

## Tests

`formulaimpact_test.go` covers every acceptance item of design 7.7:

- manifest and result digests built by hand;
- an empty manifest recording a full zero-subject impact with currency USD, absolute 0 and the requester;
- parts at 249, 250 and 251 subjects;
- a part failure, a cancellation, a stale subject, a mixed currency and a withdrawal between start and finish, each recording nothing, with attempt 2 then recording;
- an activation between start and finish;
- parts beyond `jobs.Limits.Tasks` (refused at 25,001 subjects, accepted at 25,000);
- a second job in the workspace;
- no journal room;
- another workspace's candidate never entering the manifest;
- a restart with a leased part;
- the journal-failure outcomes;
- the attempt order at start;
- held, failed and unchanged subjects.

No candidate can bind a formula until step 9, so the tests put candidates directly into the in-memory store. Their baseline is rated with revision 1 under a test profile.

## Hand mutants

25 mutants, all killed:

- manifest and result fields;
- part size;
- the workspace-job, task-limit and room checks;
- the start record left out of the room;
- the attempt counter, its restore and its order check;
- the workspace filter;
- cancellability;
- the stale, currency, epoch and state checks;
- unknown versus failed;
- the part fault;
- the revision replacement;
- the held, unchanged and failed counting;
- the append fault;
- the command right.

## Deviations

- Limit and room refusals are `prerequisite_failed` with reasons `limit_exceeded` and `journal_room`, because the commands module has no `limit_exceeded` code.
- A set without exactly one currency is refused at start, rather than recording an impact whose currency is invalid.
- Every subject must be in the set currency, not only the changed ones.

## Not verified

- Full server suite: only the targeted run.
- Behaviour with real bound candidates arrives in step 9.
- Lease expiry within one process: parts run under the domain lock in one worker, so a part cannot be left leased without a restart.

## Step 7 review outcome

Financial, tenant, DBA and security review: APPROVE WITH CONDITIONS.

**Pre-merge condition, met.** `TestTheWidestFormulaRecordsFitTheirMaxima` now encodes the widest `impact_started` record and asserts it fits `formulaStartMax`. The record uses 128-byte identifiers, a 256-byte rationale of `"` characters, and the largest attempt, epoch and subject count. It measures 1,303 of 2,048 bytes. A mutant that lowers the maximum to 1 KiB is killed.

**Documented behaviours.**

- **A candidate added between start and finish is not detected at finish.** The impact is still recorded as `full` over the frozen manifest. Step 8's recompute of the manifest at `request_approval` and `activate` catches it.
- **A delta with a scale above 8** cannot be held by the formula profile. It is reported as `impact_amount_unheld` for the whole run, not as a failed subject. This fails safe: nothing is recorded.
- **Two impact jobs in different workspaces** can both pass the room check at start. The second may then fail with `impact_not_recorded`, and nothing is recorded.
- **A retry after a crash that followed the append** replaces the earlier impact of that revision, using one history slot. It never adds a second current impact.
- **Owner-visible deviation.** The limit and room refusals stay `prerequisite_failed`, with the handler field `limit_exceeded` or `journal_room`.

**Conditions for later steps.**

- **Step 8.**
  - Recompute `formulaManifestDigest` at `request_approval` and at `activate`. Refuse `evidence_stale` on any difference, including an added candidate.
  - Activation and approval reset take `s.domain.Lock()`.
  - A superseding impact replaces any pending request (R9).
- **Step 9.**
  - Add an end-to-end test with candidates created through the real binding path.
  - Re-measure the time of one part under the domain lock at 250 subjects.
  - State the behaviour for a scale above 8.

## Step 8. Formula approval

### Scope

Step 8 adds the approval request and the approve and reject decisions for a recorded formula impact. It uses the approvals stage `formula_activation`.

Activation stays in step 9, as design table row 9 and section 7.9 place it there. The recompute of the manifest at `activate` is therefore a step 9 condition.

### Public contract added

**Approvals module.** `modules/approvals/types.go` gains `StageFormula = "formula_activation"` and its entry in the `stages` map. That is the whole approvals edit: `policyForm` in `modules/approvals/admin.go` is untouched, so HYB-209 step 7 can edit it without a conflict.

**Formula commands.** These are on target `formula` and take fields `set`, `revision` and `subject_digest`:

- `formula.request_approval`:
  - Right: `run_formula_impact`.
  - Declared refusal: `evidence_stale`.
  - Answers `set`, `revision`, `state` (`approval_requested`), `revision_state`, `request`, `request_state`, `request_digest`, `policy_revision`, `amount`, `currency` and `subject_digest`.
- `formula.approve`:
  - Right: `approve_formula_changes`.
  - Declared refusals: `evidence_stale` and `self_approval_denied`.
  - Answers `set`, `revision`, `state`, `request`, `request_state`, `amount`, `currency` and `subject_digest`.
- `formula.reject`:
  - Takes `reason`, an enum of `incorrect_amount`, `missing_evidence`, `other` and `policy_violation`.
  - Same right, refusals and answer as `formula.approve`.

**Policy and authority commands.** These reuse the stage-parameterised financial commands with stage `formula_activation`, under `administer_installation` and the governor checks:

- `formula_policy.propose`, `formula_policy.confirm`, `formula_policy.inspect` and `formula_policy.current`;
- `formula_authority.propose`, `formula_authority.confirm`, `formula_authority.inspect` and `formula_authority.revoke`.

A formula policy must require exactly `input,result,rule`. Any other set is refused `invalid_request`.

**Revision read.** `GET /{set}/revisions/{revision}` gains:

- `impact.approval_request`, with members `request`, `state`, `policy_revision`, `requester`, `amount`, `currency` and `request_digest`;
- `viewer_may_approve` at the top level.

**Seed.** The sample seed confirms policy revision 1 of `formula_activation`. It requires `input`, `result` and `rule`, and its validity is seven days (R8).

**Trust hold.**

- `formula.request_approval`, `formula.approve` and the four policy and authority propose and confirm commands are refused with reason `change`.
- `formula.reject` is allowed with reason `pending`.
- `formula_authority.revoke` is allowed with reason `reduce`.
- The three inspect and current commands are read-only allows.

The hold table has 359 rows: main's 351 plus these 8 mutating rows.

### Request

`formula.request_approval` checks the following, in order:

1. The revision is valid and has an impact.
2. `subject_digest` equals the current impact subject, otherwise `evidence_stale`.
3. The caller is the impact requester, otherwise `permission_denied`.
4. **If the revision is `approval_recorded`:**
   - If the recorded request is still approved in the approvals registry, the call is refused `invalid_stage`.
   - Otherwise the approval is reset with a journaled `approval_reset` (R19, after a restart). This happens inside the command, under `s.domain`, so `finishImpact`'s recheck stays atomic (6b).
5. The revision must be `impact_recorded`, the impact epoch must equal the active epoch, coverage must be `full`, and no subject may be failed or without a value. Otherwise the call is refused `prerequisite_failed`.
6. `formulaManifestDigest` is recomputed over the current candidates with the impact's epoch and the same pair rules. Any difference is refused `evidence_stale`, including a candidate added after the impact started.
7. The confirmed `formula_activation` policy must exist and require exactly `input,result,rule`, otherwise `prerequisite_failed`.

The amount (R24) is the highest limit among the confirmed formula authorities in the impact currency. Candidates are iterated in sorted ID order and compared pairwise with `CheckAuthorityCoverage`, so no decimal import is needed. If no such authority exists, the call is refused `prerequisite_failed`.

The approvals request has:

- ID `formula-` followed by the first 32 hex characters of the subject;
- target `frev-` followed by the first 40 hex characters of a SHA-256 over the length-prefixed set and revision;
- the revision author;
- digests `input` (manifest digest), `result` (result digest) and `rule` (revision content digest), taken from the policy's required list.

### Decisions

`formula.approve` and `formula.reject` re-validate `subject_digest`. If the request for the current subject is missing or belongs to another stage or target, the call is refused `evidence_stale`.

Approvals refusals are mapped as follows:

| Approvals refusal | Command code |
| --- | --- |
| `self_approval` | `self_approval_denied` |
| `ai_not_allowed`, `no_authority` | `permission_denied` |
| `no_policy` | `prerequisite_failed` |
| other refusals | `invalid_stage` |
| not found, conflict | `evidence_stale` |

An approved request on an `impact_recorded` revision records the formula approval. The approval carries the policy `formula_activation-r<revision>`, the requester, the subject, the amount and the approvers.

### Superseding (R9)

When a new impact replaces the subject, `finishImpact` withdraws the earlier subject's pending or approved request on behalf of its requester. Approving the earlier subject is refused `evidence_stale`.

### Tests

`apps/api/server/formulaapproval_test.go` holds the step 8 tests:

- `TestFormulaPolicyAndAuthorityCommandsReuseTheStageCommands`
- `TestFormulaApprovalRequestAndDecisions`
- `TestARejectionAndASupersedingImpactEndTheRequest`
- `TestAnImpactWithFailedSubjectsOrWithoutAPolicyIsNotApprovable`
- `TestOnlyACurrentFullValuedImpactUnderTheExactPolicyIsApprovable`
- `TestNeitherTheAuthorNorTheRequesterMayApprove`

`formulacommands_test.go` and `trust_hold_test.go` are updated for the new commands and rows.

### Hand mutants

30 mutants were applied, each run against the step 8 tests. 25 were killed:

- the requester check;
- the subject digest;
- the manifest recompute;
- failed subjects;
- subjects without a value;
- the `impact_recorded` state;
- the epoch;
- `full` coverage;
- the server and policy-spec required-set checks;
- the top limit;
- the reset path;
- the live-approval check;
- approval recorded only when the request is approved;
- the superseding call and its approved-state case;
- each of the four `viewer_may_approve` terms;
- the `self_approval`, `no_authority` and conflict mappings;
- the request and decision rights.

Five survive. Each is equivalent or unreachable:

- **The currency filter and the confirmed-state filter in the authority scan.** `CheckAuthorityCoverage` already refuses another currency and an authority that is not installed. The filters are kept as a defence.
- **The target check in `decide`.** The request ID is derived from the subject, which binds the set and revision.
- **Approvers taken from approve verdicts only.** A reject ends a request, so an approved request holds only approve decisions.
- **The `no_policy` mapping.** The request path checks `PolicyOf` first, and a policy cannot be removed.

### Deviations

- The design lists `propose`, `confirm` and `revoke`. The read-only `formula_policy.inspect`, `formula_policy.current` and `formula_authority.inspect` come with the shared stage commands.
- `no_authority` at decision time is `permission_denied`, the same as for the other financial stages.
- A superseding withdrawal is performed by the system, not by the requester. The approvals `Withdraw` accepts only the requester as actor, so the registry records the original requester as `ended_by`. The single helper `supersedingWithdrawer` in `apps/api/server/formulaapproval.go` chooses this actor, for reuse by other stages. An audit read must not present it as the requester's act. It must present it as a system withdrawal caused by the superseding impact.
- The seed policy is installed in the approvals registry. Like the other sample stages, it has no command binding.

### Not verified

- Full server suite: only the targeted run.
- Activation, and the manifest recompute at `activate`: step 9.
- The approvals registry is in memory. After a restart, the request is gone and the next request resets the approval (R19). That reset is tested.

## Step 8 review outcome

Financial, tenant and security review: APPROVE WITH CONDITIONS.

**Pre-merge conditions, met.**

- **Superseding withdrawal.** The approvals module has no system actor for withdrawal: `Withdraw` accepts only the requester. The Deviations section therefore records that the withdrawal is performed by the system, and that the audit read must not present it as the requester's act.
- **A request again after a rejection with the same subject** is refused `prerequisite_failed`, because a new impact is required. `TestARejectionAndASupersedingImpactEndTheRequest` pins this. Before the fix, the call answered `approval_requested` with `request_state` `rejected`.

**Equivalent mutants.** Five hand mutants survive, and each is equivalent or unreachable:

- the currency filter in the authority scan;
- the confirmed-state filter in the authority scan;
- the target check in `decide`;
- approvers taken from approve verdicts only;
- the `no_policy` mapping.

The reasons are in "Hand mutants" above. The review accepts them.

**Conditions for step 9.**

- `activate` recomputes `formulaManifestDigest` and checks the impact epoch against the active epoch.
- `activate` checks that the request is still approved and not expired (`formulaRequestLive`).
- Execute, then append, then Report run under `s.domain.Lock()`.
- An append failure reports failed (`external_error`) and marks the journal failed.
- The activator holds `activate_formulas` and is not the author.
- Pricing-policy re-approval (R14) is in place before rating binds formulas.
- Per-workspace authority bindings and the cap of 100 come before there is more than one formula workspace.

## Step 9a. Formula activation and pricing-policy binding

### Scope and split

Step 9 is split, as design table row 9 allows:

- **9a (this change):**
  - `formula.activate`;
  - the pricing-policy binding of a formula revision at proposal and approval (R14);
  - the R14 activation refusal;
  - the step 9 governance conditions from the step 8 review.
- **9b:**
  - capture with schema `hb_charge_candidate_v8`;
  - `formula_unavailable` and `formula_not_effective` at capture;
  - re-rating by the recorded revision, with `errCandidateConflict`;
  - the formula half of AUD-AR-07;
  - byte-identical v5 to v7 envelopes.

Until 9b, `rateCandidateInput` still refuses a formula rule, so no candidate can be captured under a formula binding. That direction fails toward not billing.

### Public contract added

**`formula.activate`** on target `formula`:

- Fields: `set`, `revision`, `subject_digest`, `expected_epoch` and `effective_from` (a `YYYY-MM-DD` date).
- Right: `activate_formulas`.
- Declared refusals: `evidence_stale` and `self_approval_denied`.
- Answers `set`, `revision`, `state` (`active`), `epoch`, `effective_from`, `execution` and `subject_digest`.
- Trust hold: refused with reason `change`. The hold table has 381 rows: main's 380 plus 1.

**Pricing policies.**

- A pricing-policy `spec` may hold a rule of type `formula` with a `Formula` member (`Set`, `Target`, `Revision`, `Digest`). The spec JSON shape check now accepts that object member. A `null` is refused.
- If the bound revision is not `approval_recorded` or `active` with that digest, `pricing_policy.prepare`, `pricing_policy.propose` and `pricing_policy.approve` refuse it `prerequisite_failed`. The same applies when it does not compile under the policy's profile.
- `pricing_policy.approve` re-runs the compile, so a revision withdrawn or superseded after the proposal is refused at approval.

**`modules/pricingpolicy`.**

- Adds the `Formulas` port (`Revisions(workspace, profile, policy)`), `Registry.UseFormulas` (once; a nil port is `ErrInvalid` and a second port is `ErrConflict`) and `ValidateSpecWith`.
- `ValidateSpec` keeps its behaviour.
- A policy without a formula rule never calls the port.
- `bounded` now walks pointers.

### Activation

`formula.activate` runs inside the command, under `s.domain.Lock()` (commands.go:225). Its checks, in order:

1. `effective_from` is a UTC date from today to 3,660 days ahead, otherwise `invalid_request`.
2. `subject_digest` is the current impact subject, otherwise `evidence_stale`.
3. `expected_epoch` is the active epoch, otherwise `revision_conflict`.
4. The revision is `approval_recorded`, and its impact epoch is the active epoch, otherwise `prerequisite_failed`.
5. The caller is not the author, otherwise `self_approval_denied`.
6. The recorded request is live, otherwise `prerequisite_failed`. Live means approved, under the current policy revision and within the policy's validity.
7. `formulaManifestDigest` is recomputed with the same epoch and pair rules, otherwise `evidence_stale`.
8. No approved pricing policy of the workspace binds the set at another revision (R14), otherwise `prerequisite_failed`.
9. The journal has room for one command record outside the reserve (`formulaCommandMax` plus `formulaLineOverhead`), otherwise `prerequisite_failed` with handler field `journal_room`.

Every check runs before `approvals.Execute`, so a refusal does not consume the approval. The execution then proceeds as follows:

- **Execution identity.** The execution ID is `formula-run-` followed by the first 32 hex characters of the subject. Its digests are taken from the current evidence, under the request's digest kinds.
- **One instant (review F1).**
  - `formula.Registry.ActivateAfter` runs the module's checks under its own lock and one `now`: the effective-from day, the state, the epoch and the author.
  - Only then does it call the hook that runs `approvals.Execute`, and after the hook it writes the journal record.
  - A UTC midnight between the server's date check and the module's therefore refuses `invalid_request` before `Execute`.
  - `Activate` keeps its behaviour, including during replay; it is `ActivateAfter` with no hook.
- **Order.** The module checks run first, then `Execute`, then the journal append and state change, then `Report`.
- **Failure after `Execute`.** Only the journal record can fail after `Execute`:
  - The server reports the execution `failed` (`external_error`) and logs `formula_activation_not_recorded`.
  - On `formula.ErrJournal` it marks the formula journal failed (the recorder has already done so) and answers `dependency_unavailable`. Later writes answer the same until a restart.
  - Any other error (`ErrNotRecorded`, which the room check makes unreachable) is mapped as usual, and later writes continue.
  - The approval is consumed; this is the cost the design states.

### Step 9 conditions (step 8 review)

| Condition | Status |
| --- | --- |
| `activate` recomputes the manifest digest and checks the epoch | Met: steps 3, 4 and 7 |
| `activate` checks the request is still approved and not expired (`formulaRequestLive`) | Met: `formulaRequestLive` also checks the policy revision and validity, and `request_approval` uses the same check |
| Execute, append and Report under `s.domain.Lock()` | Met: the command path holds the lock |
| An append failure reports `failed` (`external_error`) and marks the journal failed | Met: tested with the `formula-append` fault |
| The activator holds `activate_formulas` and is not the author | Met |
| R14 re-approval is in place before rating binds formulas | Met in 9a; rating binds formulas in 9b |
| Per-workspace authority bindings and the cap of 100 before more than one formula workspace | Carried forward. Formula commands run only in the boot workspace (R18), so there is still one formula workspace |

### Tests

- `apps/api/server/formulaactivate_test.go`:
  - `TestActivationConsumesTheApprovalOnceAndAdvancesTheEpoch` covers:
    - refusals for the author, a member, a stale epoch, out-of-range dates, a tampered subject and a candidate added after the impact;
    - no execution after a refusal;
    - the activation fields and the succeeded execution;
    - the journal `activate` record;
    - a second activation refused;
    - an approval from an earlier epoch refused without execution;
    - revision 2 activated after revision 1, with revision 1 superseded;
    - a withdrawn approved revision refused without execution.
  - `TestActivationNeedsALiveUnexpiredApproval` covers a restart, the expiry after seven days and a changed policy revision.
  - `TestAnAppendFailureAfterExecutionReportsFailedAndStopsWrites`.
  - `TestActivationIsRefusedBeforeExecutionWithoutJournalRoom`: refused with no execution, and the approval still executes afterwards.
  - `TestANonJournalFailureAfterExecutionDoesNotStopWrites`: a non-journal error leaves later writes working; a journal error stops them.
  - `TestOnlyABindingOfTheSameSetBlocksActivation`: a policy bound to another set does not block.
  - `TestPricingPoliciesBindOnlyAnApprovedRevisionAndActivationWaitsForReapproval` covers:
    - a checked revision and another digest refused;
    - binding an approval-recorded revision and the active revision;
    - activation refused while the revision 1 policy is approved;
    - overlap refused;
    - revoke, approve and activate;
    - superseded, withdrawn and withdrawn-active revisions refused at proposal or approval.
- `modules/formula/activateafter_test.go`: a UTC midnight that has passed, and the author, refuse before the hook. A refusing hook leaves the revision unchanged. A refused record after the hook leaves it unchanged without failing the registry.
- `modules/pricingpolicy/formulas_test.go`: the port, its single use, propagation of its refusal, and no call for a policy without a formula rule.
- `formulacommands_test.go` and `trust_hold_test.go` are updated for the new command and row. `pricingpolicyjson_test.go` passes a nil port.
- `source_test.go`: `formulapricing.go` joins the decimal-import allowlist. It only passes the policy profile to `formula.Compile`.

### Hand mutants

28 mutants were run against the step 9a tests and the formula and pricingpolicy module tests, after the review fixes. The script is outside the repository. 21 were killed:

- the expected epoch;
- the author;
- liveness;
- the expiry;
- the manifest recompute;
- the R14 refusal;
- the R14 other-revision, approved-only and set filters;
- the `failed` report;
- `failed = true` only on a journal error;
- the room check;
- the module date check before the hook;
- the hook before the journal record;
- the binding state, including `active` being allowed;
- the binding digest;
- the approval-time recompile;
- the `prerequisite_failed` mapping;
- the module port use;
- the activate right.

Seven survive. Each is equivalent:

- **The server's state, impact-epoch and two effective-date checks.** `ActivateAfter` repeats them under the registry lock before the hook, with the same codes. The server checks stay as early refusals.
- **The policy-revision term in `formulaRequestLive`.** Confirming a new policy revision already ends the approved request.
- **Execution digests taken from the current evidence.** The subject digest check and the manifest recompute run first, so both sources give the same values.
- **The boot-workspace term in the formula port.** Pricing-policy commands resolve only in the boot workspace.

### Deviations

- `formula.activate` answers `dependency_unavailable` after an append failure. A request that runs after the failure is refused the same way by the command guard.
- **The non-journal failure after `Execute` is tested by calling `formulaActivationFailed` directly.** The room check makes it unreachable through the command.
- **A formula-bound policy is validated under its own numeric profile.** A formula set that does not compile under that profile is refused `prerequisite_failed` at proposal.

### Not verified

- Full server suite: only the targeted run.
- 9b items: capture, `formula_unavailable`, `formula_not_effective`, v8, re-rating by the recorded revision, AUD-AR-07 and the v5 to v7 envelope bytes.
- Activation effects on rating, since nothing binds rating to a formula until 9b.

## Step 9a review outcome

Financial, tenant, public contract and DBA review: CHANGES REQUIRED. Both findings were taken in the same commit.

**F1. A failure after `Execute` was reachable.** Two paths led to it: a journal without room, and a UTC midnight between the server's date check and the module's.

- **Room.** The activation refuses `prerequisite_failed` (`journal_room`) before `Execute` when one command record does not fit outside the reserve.
- **One instant.** `formula.Registry.ActivateAfter` makes the module's checks and `Execute` share one lock and one `now`. `Execute` runs as the last step before the journal record.
- **Stopping writes.** The server marks the formula journal failed only on `formula.ErrJournal`. Any other failure after `Execute` reports `failed` and returns, without stopping writes.
- **Tests:** room, midnight (module level, with an injected clock) and the non-journal failure.

**F2. The R14 set filter was a test gap.** `TestOnlyABindingOfTheSameSetBlocksActivation` now shows that a policy bound to another set does not block. The existing test shows that a policy bound to another revision of the same set does block. The set-filter mutant is killed, and so is the `failed = true` mutant, now as `failed = true` only on a journal error.

**Step 9 conditions.**

- Conditions 1 to 6 are met, as the table above shows.
- Condition 7, per-workspace authority bindings and the cap of 100, is carried forward safely: every formula command and pricing-policy command runs only in the boot workspace.

**Conditions for 9b.**

- Rate only with a revision that is active and effective for the usage period. Otherwise refuse `formula_not_effective`, or `formula_unavailable` when the revision is not active.
- Record the rated revision and epoch on the candidate, and re-rate stored candidates by the recorded revision.
- Replace the `rateCandidateInput` refusal of formula rules only together with the full checks.

## Step 9a re-review outcome

Bounded re-review of the F1 and F2 fixes (037ffc04): PASS. The only failure reachable after `Execute` is a real journal append error, which stops formula writes as intended; journal room is checked under the exclusive domain lock, the record size is bounded, and effective day, state, epoch and author are judged with one `now` under the registry lock before the hook. Running `Execute` inside the registry lock is acceptable: the lock order is domain, formula registry, approvals registry, and approvals has no path back into formula. Replay skips the hook. Note, not blocking: an already-active identical repeat answers `prerequisite_failed`; idempotency replays the stored result for the same key.

## Step 9b. Formula capture under schema v8

### Scope

9b implements capture under a formula binding and closes the 9b conditions from the step 9a review.

### Capture

- **Binding.** `chargeCandidates.bindFormulas` (`apps/api/server/formulacandidate.go`) runs after the governed input is prepared and before the store (`candidatepricing.go`). For every formula rule of the bound policy:
  - the referenced revision and digest must equal the set's active revision;
  - the revision must be in state `active`;
  - the usage period must start on or after its effective-from date.
- **Refusals.** A failure refuses `prerequisite_failed` with field `formula_unavailable` (no active revision, another revision active, digest mismatch, formula journal failed, or another workspace) or `formula_not_effective` (usage before effective-from). No candidate is stored.
- **Recorded binding.** `chargeInput.Formulas` records set, revision, digest and epoch, deduplicated and sorted by set. The member is `omitempty`, so input without a formula rule serializes as before.

### Schema precedence

`candidateSchema` tests for `Formulas` first:

1. A formula rule with no recorded `Formulas` is refused by `rating.Compile`; schema v8 is never inferred from the policy alone.
2. Recorded `Formulas` give `hb_charge_candidate_v8`, before the v7 `CaptureAuthor` branch.
3. HYB-205 contract-level members are refused unless the schema is v10. A v8 input that also carries those members is therefore refused by the `ratingMembers` backstop in `capture`. v10 is not produced yet, so the combination waits for HYB-205.

### Rating by the recorded revision

- `rateCandidateInput(in, formulas)` uses `rating.Compile` when `Formulas` is empty. Otherwise it resolves each recorded revision in any state, checks the digest, compiles it and calls `rating.CompileWith` with the recorded epoch. A missing resolver refuses.
- **Financial subject.** `financialsubject.go` accepts v7 and v8 only when the stored schema equals `candidateSchema(in)`. The rebuilt input binds `Formulas` again with the current registry. A bind failure (the recorded revision is no longer active or effective) or a different binding answers `errCandidateConflict`. The stored result is then re-rated by the recorded revision.
- **Impact.** `rateUnderImpact` uses the shared `compiledFormula` helper and takes the epoch from the input's recorded `Formulas`, so the impact rates a v8 input as capture did.
- **Evidence re-render.** `chargeRater` passes no resolver, so a v8 envelope is refused there. This fails toward not rendering.

### Acceptance evidence

All tests are in `apps/api/server/formulacapture_test.go`.

- **`TestAFormulaCaptureRecordsTheActiveRevisionUnderV8`:**
  - real HTTP capture records the revision 1 binding with epoch 1 under v8, totalling 30;
  - re-rating reproduces the result; without a resolver or without `Formulas` it refuses;
  - a v8 candidate relabelled v5, v6 or v7 is not read;
  - formula plus HYB-205 members is refused before v10.
- **`TestAFormulaCaptureBeforeTheEffectiveDateOrWithoutAnActiveRevisionIsRefused`:** `formula_not_effective`, then `formula_unavailable` after withdrawal; nothing is stored.
- **`TestARevisionTwoActivationEndsTheOldCandidateAndARecaptureIsANewSubject`:**
  - revision 2's impact labels the v8 candidate changed, 30 to 45;
  - after revision 2 activates, the old candidate is no longer approvable;
  - the old result still re-rates exactly under revision 1;
  - AUD-AR-07 formula half: the charge approval of the old candidate is refused `subject_changed` when executed against the recapture's subject;
  - after revision 2 is withdrawn, the recapture answers `errCandidateConflict`;
  - a recorded digest that differs does not resolve.
- **`TestABindingRefusesAnotherWorkspaceAndTwoRevisionsOfOneSet`:** a repeated reference binds once; two revisions of one set, another workspace and a period before effective-from are refused.
- **Byte identity.** `TestAPolicyWithoutAFormulaRuleKeepsV7Bytes`, plus the existing v5 and v6 pins (`TestCandidateCapturePreservesV5Bytes`, `TestCandidateAuthorPreservesV6Bytes`), which are unchanged and pass.

### Mutants

Killed: effective-from, recorded epoch, repeated set, recorded digest on resolution, v8 schema branch, `Formulas`-only `CompileWith`, capture bind, subject rebind, subject v8 acceptance, capture reason mapping, and the active-revision and state guards removed together.

Equivalent, not killed:
- the active-revision guard alone and the state guard alone, which back each other up;
- the workspace guard, since the registry holds no other workspace's sets;
- the subject's schema equality, since the schema is inside the digested envelope;
- rating `rebuilt` instead of `in`, since the two are equal after the DeepEqual check.

### Deferred to step 10

- **Issuance of a v8 candidate.** `financialissuancesource.go` requires v7, so issuance refuses v8. The file was outside 9b's allowed files.
- **Preservation and evidence re-render of v8.** `preservationseal.go` pins v7, and `chargeRater` has no resolver, so both refuse v8.
- **Step 7 performance condition.** The timing of one part under the domain lock at 250 subjects with real-path v8 candidates has not been re-measured.

## Step 9b review outcome

Independent financial, tenant, public-contract and DBA review of 647dc5a9: APPROVE WITH CONDITIONS, no pre-merge code change. A candidate cannot be billed with a revision other than the one recorded: capture binds the active, effective revision with its digest and epoch, the subject bind rebinds and requires equality, a recapture is a new subject (`subject_changed`), and an unbound path refuses. Re-rating by the recorded revision is consistent with R14 and AUD-AR-07. Refusing v8 at issuance, preservation and evidence re-render is fail-closed. The `source_test.go` decimal allowlist entry for `formulacandidate.go` is accepted as a test-scope deviation. The five survivors are equivalent; the workspace guard stays as defence in depth.

Conditions for step 10:

1. Stored SHA-256 pins for one v7 and one v8 record, input and envelope, freezing the untagged `chargeFormula` member names.
2. Issuance, preservation and evidence re-render accept v8 only through the rebind and recorded-revision path with a resolver, never a nil resolver.
3. Re-measure one part under the domain lock at 250 subjects with real v8 candidates.
4. A ticket-tracked follow-up gives `prerequisite_failed` a user-visible reason, so `formula_not_effective` (wait) is distinguishable from `formula_unavailable` (re-pin the policy); today the reason is in the log only.
5. HYB-205 v10 decides whether it carries `Formulas` or a combined schema is defined; a v10-first precedence never drops the formula binding.

## Step 10. v8 downstream wiring and QA

### Scope

Design 7.10 is a read-only verification step with no file list. The coordinator redefined step 10 to wire v8 into the seal, issuance and evidence re-render, and to close the step 9b review conditions and HYB-209 8b's v8 seal condition. Files changed: `formulacandidate.go`, `preservationseal.go`, `preservation.go`, `evidencerestrict.go`, `financialissuancesource.go` (all in `apps/api/server`), the new test file `formulaseal_test.go` and this file. Each production change is the smallest one that routes v8 through the shared check below.

### One verified path

- **`formulaEnvelope`** (`formulacandidate.go:135`) runs the resolver recheck. It requires recorded `Formulas` and `candidateSchema(in) == v8`. It rebinds with the current registry (`:143`): the bound set, revision, digest and epoch must equal the recorded ones, which refuses a superseded, withdrawn or not yet effective revision. It re-rates by the recorded revision through the resolver and re-encodes `chargeEnvelope{v8, in, result}`. The bytes must equal the stored envelope (`:152`). Any failure is `errCandidateConflict`.
- **`sealable`** (`formulacandidate.go:158`) accepts the v7 label as before. It accepts the v8 label only when `formulaEnvelope` passes, and refuses every other label, including v9, v10, v6, v5 and empty.

### Decisions

- **Seal: accept v8 through the verified path.** `prepareSeal` (`preservationseal.go:97`) calls `sealable` as its first statement, so a refused envelope keeps nothing and answers `evidence_stale`. The result item is kept under the envelope's own label (`:137`): `hb_charge_candidate_v8` for v8. For v7, the check and the item bytes are unchanged. v9 stays refused; HYB-209 step 9 owns its label.
- **Issuance: accept v8 through the same path.** `financialIssuanceSourceLocked` (`financialissuancesource.go:66`) now reads the stored envelope bytes through `financialRecord` and calls `sealable` in place of the v7-only test. A v8 candidate whose revision is no longer active and effective, or whose envelope the resolver does not reproduce, answers `evidence_stale`. v9 stays refused at issuance.
- **Evidence re-render: accept v8 by the recorded revision, with a resolver and without a rebind.** `chargeRater` gains the candidate store (`evidencerestrict.go:52`), wired at `preservation.go:95`. `Rate` resolves through it (`evidencerestrict.go:124`), never with a nil resolver. A missing resolver or a failed formula journal therefore refuses. `Rate` also refuses a formula input under any label other than v8, and a v8 label without recorded formulas (`:93`). Re-render deliberately does not rebind. A sealed bundle is historical evidence, and R14 requires that the old candidate re-rate under revision 1 after revision 2 is active. Rebinding would make every sealed v8 bundle unreproducible once its revision is superseded. The recorded digest is still checked against the registry (`compiledFormula`).

### Conditions

| Condition | Where | Evidence |
|---|---|---|
| 9b-1 / HYB-209 S1 pins: v7, v8 and v9 records, input and envelope SHA-256, and the untagged `chargeFormula` member names | `formulaseal_test.go:197`, pins at `:234` | `TestTheV7V8AndV9RecordsKeepTheirPinnedBytes`; the v8 case also asserts the literal `"Formulas":[{"Set":…,"Revision":1,"Digest":…,"Epoch":1}]` in both input and envelope |
| 9b-2 / 8b: v8 seal label; resolver recheck before the seal with a byte comparison; v7 byte-identical; v9 refused | `preservationseal.go:97`, `:137`; `formulacandidate.go:135-166` | `TestAFormulaChargeSealsUnderTheV8LabelAndReproducesByTheRecordedRevision` (real HTTP request and approval; the result item is labelled v8 and equals the candidate envelope; the bundle reproduces, and still reproduces after the revision is withdrawn; re-render without a resolver does not reproduce; a formula input relabelled v7 is refused); `TestTheSealAcceptsAV8EnvelopeOnlyWhenTheResolverReproducesItsBytes` (changed total, another epoch, no recorded formulas, trailing byte, bad date, no resolver, and v9, v10, v6, v5 and empty labels are refused; a refused `prepareSeal` keeps no result artifact); `TestAV8ChargeIsRefusedAtTheSealAfterAnotherRevisionActivates`; existing `TestAV7EnvelopeStillSealsItsExactBytes` |
| 9b-2 issuance and re-render | `financialissuancesource.go:66`; `evidencerestrict.go:93`, `:124` | See the decisions above. Issuance shares `sealable` with the seal; see "Not verified" |
| 9b-3 performance | `formulaseal_test.go:239` | `TestOneImpactPartOfRealV8CandidatesUnderTheDomainLock`: one HTTP-captured v8 candidate and 249 copies of its real input and result (only the ID differs), and one part of 250 under `s.domain.Lock()`, including the journal record. Every difference is changed, 30 to 45. Measured on this Mac: 43 ms and 76 ms without `-race`, and 346 to 386 ms over three `-race` runs |
| 9b-4 user-visible reason for `prerequisite_failed` | not implemented | `modules/commands` (`execute.go:405-418`) surfaces failure fields only for `invalid_request`, so the reason needs a public error-contract change in a shared module. The review asks for a ticket-tracked follow-up; root files it. No ticket was created in this step |
| 9b-5 v10 precedence | `approvalproducer.go:195`, `:277` | Unchanged and carried to HYB-205. Formula with FX is refused (`fx_with_formula`, and the capture backstop, `fxcapture_test.go:231-238`). Formula with contract-level members is refused before v10 (`TestAFormulaCaptureRecordsTheActiveRevisionUnderV8`). Rating is driven by recorded `Formulas`, never by the label, and `sealable` and `Rate` refuse any label other than v8 for a formula input, so a future v10 cannot be sealed, issued or re-rendered with formulas until HYB-205 defines it |
| Step 7 performance (deferred to step 10) | as 9b-3 | as 9b-3 |

### Hand mutants

The mutants ran with `go test -count=1 -p 1 -timeout 60s` over the new tests and the v7 seal, v8 capture, v9 capture and issuance-source tests. After the runs, `git diff --stat` showed only the intended change and no `.bak` files remained.

**Killed:**
- `sealable` v8 without the recheck;
- the rebind equality, after the "another epoch with its own envelope" case was added;
- the byte comparison;
- v9 accepted;
- v7 label on the v8 item;
- the seal restricted to v7 again;
- the `Rate` label guard removed;
- `Rate` with a nil resolver;
- the rater not wired;
- v7 refused by `sealable`.

**Equivalent:**
- the `len(in.Formulas) == 0` guard alone and the `candidateSchema` guard alone: with FX nil, v8 implies recorded formulas, and FX with formulas is refused at capture;
- ignoring the re-rating error: a zero result never re-encodes to the stored bytes.

**Survived:** the two issuance call-site mutants. Both are resolved in the review outcome below.

### Validation

- `gofmt`, `go vet` and `GOOS=linux GOARCH=386 go vet` on `apps/api/server`: clean. `TestSourceRules` passes.
- Targeted `-race` with `-run 'Formula|Seal|Preserv|Issuance|Financial|FX|Recheck|Evidence|Charge|Candidate|Capture|Reproduc|Normalize|Pricing'`: zero data races.
  - Every test passed except two:
    - `TestAV8ChargeIsRefusedAtTheSealAfterAnotherRevisionActivates`: the test used stale sessions. Fixed by refreshing the actors in `formulaChargeWorld`. The five new tests then passed three times under `-race`.
    - `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477): every pinned line, including `result=a17508f0…`, matches; only the toolchain-dependent `engine=` line differs. It is not counted as passing.
- The full server suite was not run.

### Not verified

- Memory at 250 subjects; only time was measured, on one Mac.
- The follow-up ticket for condition 9b-4, filed afterwards as HYB-478.

## Step 10 review outcome

Financial and public-contract review of b410a59b: APPROVE with one pre-merge condition. Root added two code items. All three items were addressed in the amended commit.

**1. v8 issuance chain test (pre-merge condition).** `formulaIssuanceWorld` (`apps/api/server/formulaissuance_test.go:24`) runs the `issuanceSourceWorld` chain on the formula fixture's v8 candidate. The chain is: charge request and approval with the seal, document evidence, ERP preparation, ERP result (20.5 and 9.5 net, 0.25 and 0.75 tax), result application, final policy and authority (31), and final approval.

- `TestAFormulaChargeReachesTheIssuanceSourceUntilAnotherRevisionActivates` (`:117`):
  - the issuance source answers for the v8 charge with amount 31, net 30.00, tax 1.00 and the two rows;
  - after the final approval, revision 2 is activated as in `formulaseal_test.go:172`, and issuance answers `evidence_stale`.
- Mutants:
  - **"v7-only" is killed.**
  - **"Accept any" survives, and it is equivalent on every reachable state.** Every issuance read rechecks the charge evidence upstream before line 66:
    1. `financialissuancesource.go:36`
    2. `financialfinalcurrent.go:63`
    3. `financialfinalsubject.go:65`
    4. `financialcurrent.go:57`
    5. `financialEvidenceLocked`, which rebinds (`financialsubject.go:141`) and re-rates (`:150`) with DeepEqual.

    That recheck refuses the superseded revision first. At issuance, `sealable` differs from it only by comparing bytes rather than decoded values, and no reachable state tells the two apart. The check stays as defence in depth.

**2. Sealed result label at issuance (root decision).**
- `preservation.sealedResult` (`preservationseal.go:189`) reads the charge bundle `bundleID(workspace, request)`. It requires exactly one result item, and that item must be the candidate envelope itself (`rs-` content ID). It returns that item's `Version`.
- Issuance refuses when preservation is missing (`dependency_unavailable`, `financialissuancesource.go:69`). It refuses with `evidence_stale` when the bundle is missing, the result item is not the candidate envelope, or the label differs from the envelope schema (`:72`). This closes the pre-8b residual: a v8 envelope sealed under the v7 label is not issued.
- `TestIssuanceRefusesAV8ChargeWhoseSealedResultCarriesTheV7Label` (`formulaissuance_test.go:180`) swaps in copies of the sealed bundle made by `copiedPreservation` (`:140`):
  - a faithful copy is accepted;
  - a copy whose result item is labelled v7 is refused;
  - a copy whose result is another envelope is refused;
  - a copy with a second result item is refused;
  - no preservation answers `dependency_unavailable`;
  - the original bundle is accepted again.
- Mutants:
  - the label comparison, the result identity and the nil check are killed;
  - the duplicate-result check is equivalent, because the identity check refuses the second item;
  - the empty-label check is equivalent, because an empty label never equals a schema.

**3. v7 hardening.**
- `sealable` accepts the v7 label only when `candidateSchema(in)` is v7 (`formulacandidate.go:161`).
- `TestTheSealAcceptsAV8EnvelopeOnlyWhenTheResolverReproducesItsBytes` now shows that a v8 input under the v7 label is refused.
- The mutant that accepts the v7 label without the check is killed.

**Validation of the amendment.** gofmt, `go vet`, `linux/386` vet and `git diff --check` are clean. `-race -run 'Formula|Seal|Issuance|Evidence'` (378 s) had zero data races, and every test passed except the HYB-477 test below.

**HYB-477.** `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` fails on main and on this branch. Only its toolchain-dependent `engine=` line differs; every other pinned item, including `result=`, matches. It is not counted as passing.

**HYB-478** is filed for user-visible `prerequisite_failed` reasons (condition 9b-4).

Conditions for HYB-209 step 9 (v9):

1. v9 is added to `sealable` only through a `formulaEnvelope`-like check. That check requires `fxCandidateUsable` (the current released snapshot with unchanged digests and no pending recheck), re-rates and reconverts, and compares the re-encoded envelope with the stored bytes.
2. The bundle's result item carries the v9 label, so the issuance label check accepts it.
3. `Rate` refuses FX input under any label other than v9.
4. An issuance chain test covers the positive case and a snapshot withdrawn after the final approval.
5. v9 bytes stay pinned (`TestTheV7V8AndV9RecordsKeepTheirPinnedBytes`).

Conditions for HYB-205 (v10):

1. The same pattern applies against the recorded policy revision: rebind, re-rate and compare bytes before the seal and at issuance, with the result item under the v10 label.
2. Re-render resolves by the recorded revision and digest, with no rebind.
3. An issuance chain test covers the positive case and a policy change after the approval.
4. If v10 contains nested v8 or v9 members, every nested check must pass.

Common conditions:

- Formula revisions, FX snapshots and policy revisions that a retained sealed bundle cites are never purged while the bundle is retained.
- A charge stranded at issuance (`evidence_stale` after a revision change) is recovered by recapture and a new approval. The operator copy is tracked in HYB-478.

## Step 10 correction re-review outcome

Bounded independent re-review of 726e39ad against b410a59b: APPROVE, no correction. The surviving "accept any" issuance mutant is equivalent on every reachable state: before line 66 the issuance read rebinds and re-rates with `DeepEqual` against envelope bytes that are sha256-checked and pinned to the approved candidate digest, so a value-equal re-rating cannot differ in bytes in a way that affects money. `sealedResult` passes v7 bundles sealed before HYB-209 step 8b and refuses only v8 or v9 bodies sealed under the v7 label; it holds the financial then registry lock order of the seal path; its two survivors are equivalent. The four guard failures in the targeted run (HYB-479) and HYB-477 predate this commit. Condition added for HYB-209 step 9 (v9) and HYB-205 (v10): each new label is also checked at issuance through `sealedResult`.
