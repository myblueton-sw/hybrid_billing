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
