---
type: Review
title: HYB-205 review and verification record
description: Records the verification of HYB-205 step 1, netting of the lines of one usage in modules/rating before rating, with literal tests, property tests, server runs and hand mutants; later steps append their own sections.
status: draft
ticket: HYB-205
updated: 2026-12-06
tags: [HYB-205, W-16, rating]
sources:
  - resource: design.md
---

# Step 1. Netting of one usage

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2051`, branch `feat/HYB-205-step1` from main `da8d001c`. Design: [design.md](design.md) R10, 4.1 and 7.1. The independent financial change review of the first round returned CHANGES REQUIRED; see "Step 1 review outcome".

## Change

- `rating.Line.Usage` (`json:",omitempty"`), a valid identifier when present. A quantity below zero is accepted only on a line with a usage key; without one it stays `ErrInvalid`, as in HB-204.
- `modules/rating/net.go`: after the lines are read and sorted, lines with the same usage key are netted into the one with the smallest identifier. Costs and quantities are added exactly through the decimal primitive, and a bound error is the limit error. An unknown cost or quantity in any member makes that sum unknown, so the rule is held as in HB-204. Members must agree on class, SKU, service, group, unit and currency, else the call is `ErrInvalid`. The other members are listed once in `Result.Netted{Line, Into}` (`omitempty`), ordered by line.
- A rule with a member whose net quantity is below zero is held: every line of the rule is excluded `rule_held`, the trace has one step `held` with parameter `negative_net` and the count of such members, the total is zero and `NoRuleHeld` is false. A net cost below zero is a credit, passed at cost as in HB-204.
- The source scan in `compile_test.go` now counts five source files.

## Deviations and notes

- Aliases and outcomes do not exist yet. Step 5a maps aliases before netting and adds the outcome to the members' agreement (design 4.1, 4.5). Here the SKU is compared as given.
- The refusal of a cost credit without a usage key is a server rule (design R10). **Step 8a must carry that refusal and its test** (a capture whose binding names no usage field and whose result has a `passed_at_cost` charge is refused `prerequisite_failed`). In the module a cost below zero without a key remains a credit passed at cost. The property "a credit without a usage key is refused" is therefore tested for quantity credits; the same credit with a key is rated.
- A held `negative_net` rule applies to every rule type, cost-based included (conservative; design R10 says "holds the rule").

## Tests

| File | Content |
| --- | --- |
| `net_test.go` | 100 and −100 of one usage under a markup and a target margin of 20% rate to 0; 100, −100 and 30 give 36 and 37.5 (quantum 0.1); lines without a key, or with different keys, are not netted (20 as before); a net credit is passed at cost; quantities 10 and −4 net to 6; a net quantity below zero holds `negative_net` also for one line and for a cost-based rule; a net of zero is rated; each disagreeing member (class, SKU, missing SKU, service, group, unit) refused; a quantity below zero without a key, a malformed and an overlong key refused; an unknown cost or quantity in a member, the representative or not, makes the net unknown; a netted line appears once when its representative is excluded; `Netted` ordered; encodings without a key or netting unchanged |
| `net_property_test.go` | Fixed seeds, exact decimals in cents over five policies (pass-through, markup, target margin, unit price, graduated with a minimum). Partition: 3,000 rounds, every usage cut into up to five parts of any sign that add up exactly rates like the whole, apart from `Netted` and the line count; every line appears once. Order: the parted lines shuffled give an equal result. Reversal: 2,000 rounds, an original and its reversal rate like one line of zero. Credit: 1,000 rounds, a quantity credit without a key is `ErrInvalid` and with a key is rated. Negative net: 2,000 rounds, usages with a net quantity below zero hold the rule with the exact count, no charge, every rated line `rule_held` |

Every existing pin (`result_pin_test.go`, the server candidate pins) is unchanged without edits.

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/rating` | PASS (no output) |
| `go vet ./modules/rating/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/rating/` | PASS |
| `GOOS=linux GOARCH=386 go build ./...` | PASS |
| `go test -race -count=1 ./modules/rating/...` | PASS (61 s) |
| `go test -count=1 -timeout 40m ./apps/api/server/ -run 'Rating\|Candidate\|Formula\|ResultAuthority\|SourceRules'` | PASS (90 s) |
| `git diff --check origin/main` | PASS |

## Validation

This covers the final revision, rebased on main `57939490` (HYB-209 9b) and including the review corrections.
- `gofmt -l`, `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet ./apps/api/server`: clean.
- `go test ./modules/rating/... ./modules/pricingpolicy/...`: pass.
- `go test -race -timeout 60m` on the server tests matching billing, capture, candidate, pricing, policy, charge, template, binding, link, financial, seal, issuance, formula, FX, normalized, recheck, rate, snapshot, subject, document, author, approval and correction: one failure, `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which also fails on main (HYB-477).
- The guard set (`TestProposalStoresCoverEveryProposingNamespace`, `TestOneServerClock`, `TestIntegrationActorsAndEffectsAreConfined`, `TestGrantChangesHaveFixedCallSites`, `TestSourceRules`) with `-race`: pass.
- Before the 9b rebase, the whole server package without `-race` failed only HYB-477 and the HYB-479 guards. It was not run in full again after the rebase.
- The review corrections were checked with 17 more hand mutants (`-timeout 60s -p 1`), all killed:
  - the legacy live refusal, its exception and its period end;
  - each snapshot state, the unusable-FX fail-closed path and the nil check;
  - the snapshot and `corrects` index;
  - the refusal mapping;
  - the proposal field-name and class checks;
  - the correction exception, the sibling corrections and the workspace check.

## Hand mutants

Applied one at a time with `go test -overlay`, so the worktree was never changed; results appended to a scratch file outside the repository.

| No. | Fault | Result |
| --- | --- | --- |
| 1–5 | Class, SKU, service, group or unit not compared | Caught |
| 6 | No agreement check | Caught |
| 7 | An unknown member cost ignored | Caught |
| 8 | An unknown cost kept known | Caught |
| 9 | An unknown quantity kept known | Survived the first run; caught after the unit-price case with an unknown member quantity was added |
| 10 | Cost replaced instead of summed | Caught |
| 11 | Quantity not summed | Caught |
| 12 | Netted lines not listed | Caught |
| 13 | Netted lines in reverse order | Caught (first written as a removed sort, which did not compile) |
| 14 | Nothing netted | Caught |
| 15 | A negative net never found | Caught |
| 16 | The count of negative members wrong | Caught |
| 17 | One negative member does not hold | Caught |
| 18 | The hold reason missing | Caught |
| 19 | A negative quantity refused with a key | Caught |
| 20 | A negative quantity allowed without a key | Caught (first written so that it did not compile) |
| 21 | The usage key unchecked | Caught |
| 22 | `Netted` absent from the result | Caught (first written so that it did not compile) |
| 23 | The netting result unused | Caught |

## Not verified

The financial change review; operating systems other than macOS (linux/386 is vetted and built, not tested); server capture with a usage key, which is step 8a.

## Step 1 review outcome

Round 1 (2026-12-04, independent read-only financial change review of `2d9aee52`): **CHANGES REQUIRED**, one blocking defect.

- **Defect.** Under a formula rule the representative line was priced at its own text values: `net.go` summed into the parsed cost and quantity but left `line.Cost` and `line.Quantity` untouched, and `formula.go:167` and `:170` build the formula rows from that text while the weights (`formula.go:160-162`) used the net. Example: 100 and −40 of one usage under a formula markup of 1.1 rated 110 instead of 66. Formula pools were not covered by the first round's tests or property model, which used only the seven HB-204 types.
- **Fix (root's choice).** When a group nets, the representative's `line.Cost` and `line.Quantity` are set to the canonical text of the net sum, or to empty when the sum is unknown (`restate` in `net.go`). Inputs read later then carry the net. A search of the non-test sources finds no other reader of the line texts: `rate.go` parses them once in `read`, before netting, and `formula.go:167`, `:170` read them after.
- **Tests added.** `TestNettingUnderAFormulaPoolUsesTheNet`: 100 and −40 under the formula markup 1.1 give 66; quantities 10 and −4 of one usage plus 1 under a formula price of 10 per gb give 70 (60 and 10); an unknown member under a formula rule holds as `cost_not_known`. `TestTheRepresentativeCarriesTheNetText` checks the restated text (59.5, and empty for an unknown quantity). `TestNettingUnderAFormulaPoolAgainstAModel` extends the property model to formula pools: 2,000 rounds with fixed seed, usages cut into parts of any sign, against a `math/big.Rat` model of the markup set (1.1 times the net cost) and the whole-volume set (the net quantity times its tier price), rounded `half_even` to the quantum 1; the parted pool also rates like the whole.
- **Mutants of the fix** (`go test -overlay`): the representative keeping its own text, the net cost text not restated and the net quantity text not restated were caught; an unknown sum keeping its text first survived, because no current reader uses the text of an input whose sum is unknown (a rule that needs it is held before pricing), and was caught after the white-box test of the restated text was added.
- **Checks rerun:** `gofmt -l`, `go vet`, `GOOS=linux GOARCH=386 go vet` on `modules/rating`: PASS; `go test -race -count=1 ./modules/rating/...`: PASS; the server run `-run 'Rating|Candidate|Formula|ResultAuthority|SourceRules'`: PASS; `git diff --check origin/main`: PASS.

A bounded re-review of the fix is required before merge.

# Step 2. Contract level and composition

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2052`, branch `feat/HYB-205-step2` from main `8f6fbdb8`. Design: [design.md](design.md) R4, R5, 4.2 and 7.2. Review classes: financial and public contract. The independent review has not run yet.

## Change

- `Compiled.match` tries SKU, service, contract, group, default. A `contract` rule has no key; at most one is accepted, a second is `ErrInvalid`, a key on it is `ErrInvalid`. A flat fee at contract level is `ErrInvalid`, like at default level (review condition C2; see "Step 2 review outcome").
- `Rule.Source` is checked at compile: empty, `contract` or `template`; a `template` rule only at group or default level. Anything else is `ErrInvalid`.
- When `Source` is set, every trace of the rule, held traces included, starts with the step `source` whose outcome is the label. Without `Source` the trace is unchanged.
- New `compose.go`, `rating.Compose(contract, template Policy) (Policy, error)`. Pure, no profile or limits. Refused with `ErrInvalid`: a different currency, quantum (compared as text), mode, cost basis or path; a template rule at any level other than group or default; a rule identifier used twice anywhere in the two inputs, a shadowed template rule included; an input rule that already has a `Source`. The result keeps the contract's identifier, version and eligible classes, labels contract rules `contract`, adds each template rule whose level and key the contract does not define, labelled `template`, and orders rules by identifier. Slices and the formula reference are copied, so the result shares no storage with its inputs. Compose does not compile; the composed policy is compiled at approval like any other.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `rating.Level` | New value `Contract` = `"contract"`, keyless | A rule with `"Level":"contract"` was `ErrInvalid` before and now compiles |
| `rating.Rule.Source` | New `string` field | `json:",omitempty"`: a rule without it encodes byte-identically |
| `rating.StepSource` | New step name `"source"` | Only in traces of labelled rules |
| `rating.FromContract`, `rating.FromTemplate` | New constants `"contract"`, `"template"` | Values of `Source` |
| `rating.Compose` | New function | Not called by the server yet |
| `pricing_policy.prepare`, `pricing_policy.propose` | A policy with a `contract`-level rule is accepted | Was `invalid_request` before |
| `pricing_policy.prepare`, `pricing_policy.propose` | A rule with `Source` is refused `invalid_request` (C1) | `parsePricingSpec` refuses it after decoding |

`Policy`, `Result`, `Line` and `Trace` have no new fields. Every pin in `result_pin_test.go` and the server candidate pins pass unchanged without edits.

## Deviations and notes

- **Submitted `Source` refused (C1).** `parsePricingSpec` (`apps/api/server/pricingpolicyjson.go`) checks the shape of `rating.Policy` by reflection, so it would have accepted `Source`. It now refuses any rule with a `Source` as `ErrInvalid`, permanently: labels come only from `Compose` at approval. The allowed files of this step were widened to `pricingpolicyjson.go` and `pricingpolicyjson_test.go` for this.
- **Unreachable rules.** With a contract rule present, the policy's own group and default rules and any template group and default rules can never match. Step 6a decides whether prepare reports them or `Compose` skips them.
- The template's eligible classes, identifier and version are not used by `Compose`; step 6a records the template's identity in the policy record.
- A labelled input is refused instead of relabelled, so a composed policy cannot be composed again by mistake.
- The test-only rating model in `property_test.go` now has the contract level, and its generator places a contract rule in about three of eight policies, never a flat one; the generated sequences of that test changed accordingly.

## Tests

| File | Content |
| --- | --- |
| `compose_test.go` | One line named by SKU, service, contract, group and default rules is taken by each in turn as rules are removed, and lines without SKU or service go to the contract rule over group and default; a second contract rule and a flat fee at contract level refused, a markup at contract level compiles; Compose refusals (template rule at SKU, service, contract or no level; currency, quantum, mode, cost basis, path; an identifier the contract uses, a shadowed identifier, a repeated identifier in either input; a labelled contract or template rule); the contract wins at one level and key, the template adds the rest, a contract default shadows the template default, a contract-level rule shadows no group or default key; the result shares no storage with its inputs; traces show `source`, an unlabelled policy prints and encodes as before, and labels do not change money |
| `compose_property_test.go` | 3,000 rounds with fixed seeds over generated contracts and templates of the same quantum: the rule each line reaches in the composed policy equals an independent two-policy precedence model (each level, contract before template); shuffled input order gives an identical composition; rules ordered by identifier; the labelled result equals the unlabelled result once the `source` steps are removed; the total equals the `math/big.Rat` rating model. Each level and source the property needs is reached at least 50 times |
| `property_test.go` | The existing model and invariants test (4,000 rounds) now includes contract-level rules |
| `pricingpolicyjson_test.go` | A submitted `Source` (`contract` or `template`) is `ErrInvalid` in `parsePricingSpec` and `invalid_request` (422) on `pricing_policy.prepare` and `pricing_policy.propose`, and no record is stored; a policy with a contract-level markup is prepared and proposed (pending) |
| `compile_test.go` | Refusals: unknown level, contract level with a key, unknown source, template label at SKU and service level; the source scan counts six source files |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/rating` | PASS (no output) |
| `go vet ./modules/rating/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/rating/` | PASS |
| `GOOS=linux GOARCH=386 go build ./...` | PASS |
| `go test -race -count=1 ./modules/rating/` | PASS (56 s; 55 s after the conditions) |
| `go test -count=1 -timeout 40m ./apps/api/server/ -run 'Rating\|Candidate\|Formula\|Pricing\|ResultAuthority\|SourceRules'` | PASS (210 s; 128 s after the conditions) |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time with `go test -overlay`; the worktree was never changed.

| No. | Fault | Result |
| --- | --- | --- |
| 1 | The contract rule never matched | Caught |
| 2 | Contract above service | Caught |
| 3 | Contract below group | Caught (first written so that the original check stayed, an equivalent mutant; rewritten as a move) |
| 4 | A second contract rule accepted | Caught |
| 5 | The contract level refused | Caught |
| 6 | The contract level keyed | Caught |
| 7 | `Source` unchecked | Caught |
| 8 | A template label at any level | Caught |
| 9 | An unknown label accepted | Caught |
| 10–12 | No `source` step; a `source` step always; a wrong outcome | Caught |
| 13–17 | Currency, quantum, mode, cost basis or path unchecked | Caught |
| 18–19 | A labelled contract or template rule accepted | Caught |
| 20–21 | A repeated contract identifier or a colliding template identifier accepted | Caught |
| 22–24 | A template rule at SKU, service or contract level accepted | Caught |
| 25–27 | Template rules not shadowed; shadowing ignores the key; the template wins | Caught |
| 28 | Rules not ordered | Caught (first written as a removed sort, which did not compile; rewritten as a no-op order) |
| 29–30 | Contract rules unlabelled; template rules labelled `contract` | Caught |
| 31–32 | Tiers or eligible classes shared with the input | Caught |
| 33 | The template's header kept | Caught |
| C1-1 | A submitted `Source` accepted | Caught (first written so that it did not compile) |
| C1-2 | A submitted `contract` label accepted | Caught |
| C2-1 | A flat fee at contract level accepted | Caught |
| C2-2 | A flat fee at default level accepted | Caught |

## Not verified

The independent financial and public-contract review; operating systems other than macOS (linux/386 is vetted and built, not tested); server use of `Compose`, which is step 4.6.

## Step 2 review outcome

Round 1 (2026-12-04, independent financial and public-contract review of the step 2 commit): **APPROVE WITH CONDITIONS**.

- **C1.** A client-supplied `Source` is refused permanently: `parsePricingSpec` returns `ErrInvalid` for any rule with a `Source`, so `pricing_policy.prepare` and `pricing_policy.propose` answer `invalid_request`. Test: `TestPricingPolicyRefusesASubmittedSourceAndTakesTheContractLevel`. The acceptance of the `contract` level by `pricing_policy.propose` is listed as a public-contract change.
- **C2.** A flat fee at contract level is refused in `parser.rule` beside the default-level check; the test that accepted it now expects the refusal. **Amendment to design 4.2:** "flat is allowed at `contract` level" is replaced by "flat is refused at `contract` level". Step 4 may allow a contract-level flat rule only when it lists `Includes`; otherwise a catch-all flat fee needs the owner's explicit acceptance.
- **Notes recorded:** unreachable rules under a contract rule (step 6a decides between a prepare report and skipping in `Compose`); `Compose` ignores the template's eligible classes, identifier and version, and step 6a records the template's identity in the policy record.
- **Checks rerun after the conditions:** see the commands table above; mutants C1-1 to C2-2 caught.

# Step 3. Fee on a basis

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2053`, branch `feat/HYB-205-step3`, rebased onto main `042e089e` (HYB-207 step 8). Design: [design.md](design.md) R6, 4.3 and 7.3. Review class: financial. The first review returned CHANGES REQUIRED; see "Step 3 review outcome". Allowed files: `modules/rating/*` and this record, widened by the review to `apps/api/server/pricingpolicyjson.go`, `apps/api/server/approvalproducer.go` and their tests.

## Change

- New type `basis_fee` with `Rate` (at least 0) and `Rule.BasisClasses` (`omitempty`). It is refused at compile unless the policy path is `direct`; resale stays refused (owner question OQ4). `BasisClasses` is required on `basis_fee` and refused on every other type; its only allowed value is `csp_usage`, listed once. `Included`, `Margin`, `Price`, `Amount`, `Tiers` and a formula are refused as on cost-based types. Keyed at any level, including `contract`; the step 2 template rule (group or default only) applies.
- Eligibility: a line whose matched rule is a `basis_fee` passes the class test only when its class is in the rule's `BasisClasses`, even though the direct path does not charge `csp_usage`; a line of such a rule outside `BasisClasses` (for example `service_fee`) is excluded `class_not_eligible`. Lines of other rules are tested as before.
- Rating, in `basis.go`: the net basis is the exact sum of the members' costs, credits included, after step 1 netting. An unknown cost holds the rule as before (`cost_not_known`, others `rule_held`). A net basis below zero holds it: every member is excluded `rule_held`, the trace has one step `held` with parameter `negative_basis` and the net sum, the total is zero and `NoRuleHeld` is false. Otherwise the fee is the rate times the net basis as an exact fraction rounded once to the quantum in the policy mode; it is one rule-level charge of kind `basis_fee` (no line) when not zero, followed by discounts, minimum and maximum as for the other types. Trace steps: `basis_costs`, `base`, `base_amount`, then as HB-204 N6.
- Every member of a rated fee is listed once in `Result.Basis{Line, Rule}` (`omitempty`), ordered by line, and is never charged or excluded. A member netted into another line appears in `Netted`, not in `Basis`.
- `Compose` copies `BasisClasses`, so a composed policy shares no storage with its template. The source scan in `compile_test.go` now counts seven source files.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `rating.Type` | New value `BasisFee` = `"basis_fee"` | Was `ErrInvalid` before |
| `rating.Rule.BasisClasses` | New `[]Class` field, last in the struct | `omitempty`: rules without it encode byte-identically |
| `rating.Result.Basis`, `rating.BasisLine{Line, Rule}` | New list | `omitempty`: results without basis lines encode byte-identically |
| `rating.BasisFeeCharge` | New charge kind `"basis_fee"` | Only from `basis_fee` rules |
| `rating.HeldNegativeBasis`, `rating.StepBasisCosts` | New hold `"negative_basis"`, trace step `"basis_costs"` | Only from `basis_fee` rules |
| `pricing_policy.prepare`, `pricing_policy.propose` | A rule of type `basis_fee` or with `BasisClasses` is refused `invalid_request` by `parsePricingSpec` until step 8a | Unchanged for every policy accepted before |
| Charge candidate capture | `chargeCandidates.capture` refuses a result with `Basis` lines unless the schema is `hb_charge_candidate_v10` (`errCandidateInvalid`); no schema before v10 exists, so every such capture is refused | v5 to v7 bytes unchanged |
| Trace step names | A fee reuses `base` (basis: the net basis, parameter: the rate) and `base_amount`, the names of the HB-204 types, after its own `basis_costs` | Readers that interpret `base` by rule type must read the rule type |
| Eligibility | A line matched by a `basis_fee` rule whose class is not a basis class is excluded `class_not_eligible`, even when the path admits that class (for example `service_fee` under `direct`) | Only for `basis_fee` rules |

Every pin in `result_pin_test.go` and the server candidate pins pass unchanged without edits.

## Deviations and notes

- **Server capture (corrected after review).** The first note said the direct-path capture excludes CSP usage before rating. That was wrong: the server builds one `rating.Line` per normalized row with its bound class (`apps/api/server/approvalnormalized.go:401`), so after this step CSP usage under a `basis_fee` rule would have become basis lines and a v7 candidate could have been captured without R10 (credits without a usage key), R12, R21 or R23. Two refusals now close that: `parsePricingSpec` refuses `basis_fee` and `BasisClasses` (no such policy can be prepared, proposed or approved), and `chargeCandidates.capture` refuses any rated result with `Basis` lines before schema v10, as a backstop for inputs that do not come through a policy record. **Step 8a lifts both refusals together**, with R10, R12 and R23 and candidate v10.
- A candidate whose `basis_fee` rule is held (negative or unknown basis) has no `Basis` lines and no fee charge, so the backstop does not refuse it; a governed capture refuses it already because the rule is held, and an ungoverned v5 input carries no money for it. Such policies cannot be submitted (first refusal).
- **Installation allowlist.** R1's `rating_types` setting, which would let an installation refuse `basis_fee` proposals, is not part of this step.
- **"Counts as a service fee"** (R6) is a classification for the billing side (steps 8 to 10). The module marks it only by the charge kind `basis_fee`.
- The hold outcome is the net sum, not a count of lines, since the hold is about the sum.
- A fee of zero (rate 0, or a basis that rounds to zero) is rated, not held: the lines are listed in `Basis` and no `basis_fee` charge is written. A minimum still tops it up.

## Tests

| File | Content |
| --- | --- |
| `basis_test.go` | The 4.3 example (600,000 and 400,000 KRW at 0.1 give 100,000; both lines in `Basis`; no exclusion; `NoRuleHeld`); rounding once (three lines of 1 at 0.5 give 2, not 0); a credit netted in the basis (1,000 and −400 give 60); a netted usage listed once in `Basis` and once in `Netted`; a basis of zero with a minimum; a net basis below zero held `negative_basis`; an unknown cost held; minimum, maximum and discounts on a fee; service fee, licence and SKU-matched CSP lines `class_not_eligible`, a service fee under a SKU markup still charged; a contract-level fee above a group fee; refusals (resale, `service_fee`, `licence` or an unknown class as basis, a class twice, no class, no rate, a negative or malformed rate, included quantity, margin, amount, price, a formula, `BasisClasses` on a markup or pass-through, a template fee at SKU level); a fee composed from a template, with its `source` step and unshared `BasisClasses`; encodings without a fee unchanged |
| `approvalproducer_test.go` | `TestChargeCandidateRefusesABasisFeeBeforeV10`: a v5 input whose rating has two basis lines and no exclusion is refused `errCandidateInvalid` and not stored, and the same input without the fee is captured. `TestChargeCandidateRefusesABasisFeeInEverySchemaBeforeV10`: governed v6 and v7 inputs taken from a real capture, rewritten to a direct fee over CSP lines that would otherwise pass every capture check, are refused. Both fail without the backstop (mutant S4) |
| `pricingpolicyjson_test.go` | `TestPricingPolicyRefusesABasisFeeUntilCapture`: a `basis_fee` rule and `BasisClasses` on a pass-through are `ErrInvalid` in `parsePricingSpec`; prepare and propose with a fee answer 422 `invalid_request` and store nothing |
| `basis_property_test.go` | 3,000 fixed-seed rounds of direct policies (a fee at default or contract level, a SKU markup, every mode, quanta 1 to 0.01, seven rates) with CSP, service fee and licence lines, credits included, against a `math/big.Rat` model: the fee equals the rate times the net basis rounded once; a negative net holds with the exact sum; `Basis` is exactly the members, ordered; a basis line is never charged; every line appears exactly once across charges, covered, excluded, `Basis` and `Netted`; a result with basis lines and no exclusion has `NoRuleHeld`. Partition: 2,000 rounds, each basis line cut into up to four parts of any sign that add up exactly, shuffled, with or without a shared usage key, give the same fee, total and `NoRuleHeld`; with a usage key the `Basis` list has as many lines as the whole |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/rating apps/api/server` | PASS (no output) |
| `go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go build ./...` | PASS |
| `go test -race -count=1 ./modules/rating/` | PASS (55 s; 57 s after the review) |
| `go test -count=1 -timeout 40m ./apps/api/server/ -run 'Rating\|Candidate\|Formula\|Pricing\|ResultAuthority\|SourceRules'` | PASS (195 s; 161 s after the review) |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time with `go test -overlay`; the worktree was never changed.

| No. | Fault | Result |
| --- | --- | --- |
| 1 | A fee accepted under resale | Caught |
| 2–3 | Any class as basis; a basis class twice | Caught |
| 4 | A line outside the basis classes admitted when eligible | Caught |
| 5 | Basis lines not admitted | Caught |
| 6 | The basis not summed | Caught |
| 7 | The rate applied as a markup (one plus the rate) | Caught |
| 8 | The policy mode ignored | Caught |
| 9 | The wrong charge kind | Caught |
| 10 | A fee of zero charged | Caught |
| 11 | No `basis_costs` step | Caught |
| 12 | A negative basis rated | Caught |
| 13 | A basis of zero held | Survived the first run; caught after the zero-basis test with a minimum was added |
| 14 | The hold outcome wrong | Caught |
| 15 | A hold keeps `NoRuleHeld` | Caught |
| 16–17 | Basis lines listed twice; not listed | Caught |
| 18 | `Basis` in reverse order | Caught |
| 19 | An unknown cost not held | Caught |
| 20 | A fee without the rate check | Caught |
| 21 | `BasisClasses` accepted on any type | Caught |
| 22 | `BasisClasses` shared by `Compose` | Caught |
| S1 | `parsePricingSpec` accepts `basis_fee` and `BasisClasses` | Caught |
| S2 | Only the `basis_fee` type check removed | Survived: equivalent, because a fee without `BasisClasses` is refused by compilation in `ValidateSpec` and every valid fee has `BasisClasses` |
| S3 | Only the `BasisClasses` check removed | Survived: equivalent, because `BasisClasses` on any other type is refused by compilation in `ValidateSpec`. The two checks are kept together as one clause; S1 removes both |
| S4 | The capture backstop removed | Caught (both backstop tests fail: "a basis fee captured before v10" for v5, and for v6 and v7) |
| S5 | The backstop needs more than two basis lines | Caught |
| S6 | The backstop admits everything but v7 | Survived the first run (the first test used only v5); caught after the v6 and v7 test was added |
| S7 | The backstop refuses every candidate | Caught |

## Not verified

The independent financial review; operating systems other than macOS (linux/386 is vetted and built, not tested); capture of CSP usage under a fee, which is step 8a.

## Step 3 review outcome

Round 1 (2026-12-04, independent financial review of `71720cb6`): **CHANGES REQUIRED**. The rating logic was found sound; the blocking finding was on the server.

- **Finding.** The server builds every normalized row into a line with its bound class (`approvalnormalized.go:401`), so `csp_usage` stops being excluded under a `basis_fee` rule in this step, and a v7 candidate could be captured while bypassing R10, R12, R21 and R23. The step's "Server capture" note was wrong.
- **Fix.** `parsePricingSpec` refuses a rule of type `basis_fee` or with `BasisClasses` (`pricingpolicy.ErrInvalid`, `invalid_request`), next to the `Source` refusal; `chargeCandidates.capture` refuses a rated result with `Basis` lines unless the schema is v10 (`errCandidateInvalid`). Step 8a lifts both refusals together with R10, R12 and R23. The note is corrected, and the public-contract list now includes the server refusals, the reuse of the `base` and `base_amount` step names and the exclusion of non-basis classes under a fee even where the path admits them.
- **Tests and mutants.** Server tests as listed under Tests; mutants S1 to S7 (S2 and S3 equivalent, S6 caught after the v6 and v7 test).
- **Rebase.** Onto main `042e089e` (HYB-207 step 8), with no conflict.

A bounded re-review of the server diff is required before merge.

# Step 4. Flat inclusions

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2054`, branch `feat/HYB-205-step4` from main `fae96f51`, rebased onto `e94be2e7` (HYB-209 step 7). Design: [design.md](design.md) R7, 4.4 and 7.4; AUD-AR-10 for its rating half; the step 2 amendment to 4.2 (C2). Review class: financial. The independent review returned APPROVE WITH CONDITIONS; see "Step 4 review outcome". Allowed files: `modules/rating/*`, this record, and `apps/api/server/pricingpolicyjson.go`, `apps/api/server/approvalproducer.go` and their tests for the server refusals below; widened by the review to a bounded edit of `design.md` (R11, 8a acceptance, OQ10a).

## Change

- `Rule.Includes []Inclusion{Level, Key}` (`omitempty`), only on `flat` rules; each inclusion is at level `sku` or `service` with a valid key. Anything else is `ErrInvalid`.
- New file `include.go`. After all rules are read, compile refuses with `ErrInclusionOverlap` (which wraps `ErrInvalid`, so `errors.Is(err, ErrInvalid)` holds) when one level and key is included twice, by two flat rules or twice by one, or when any other rule sits at an included level and key. A flat rule may include its own level and key.
- `match` tests inclusions first (SKU, then service), then the precedence of step 2. An included line is a member of the flat rule and is listed in `Covered`, never charged as usage. The class test still comes first: an included line of a class the policy does not admit is excluded `class_not_eligible`.
- **Contract-level flat rule (step 2 amendment).** A `flat` rule at `contract` level is accepted only when it lists `Includes`, and then it covers only its inclusions: it does not take the contract slot of the precedence, so lines that no rule names still fall to group, default or `no_rule`. A catch-all flat fee at contract level stays refused; **the owner must explicitly accept a catch-all flat fee** before it is allowed. At most one rule of any type at `contract` level is still allowed.
- **Templates carry no inclusions (review C1).** `Compose` refuses a template rule with `Includes`, and compile refuses a rule labelled `template` with `Includes`, because inclusions are tested before precedence and a template inclusion would override contract prices and under-charge. Contract rules may carry inclusions; `Compose` copies them.
- The source scan in `compile_test.go` now counts eight source files.

## Server exposure and refusals

The step 3 lesson was checked against the current server:

- **Proposal path.** `parsePricingSpec` (`apps/api/server/pricingpolicyjson.go:125-156`) checks the JSON shape against `rating.Policy` by reflection, so a submitted `Includes` would have been accepted, and `pricing_policy.prepare`, `pricing_policy.propose` and approval would have recorded it. It now refuses any rule with `Includes` (`pricingpolicy.ErrInvalid`, `invalid_request`), in the same clause as the `Source`, `basis_fee` and `BasisClasses` refusals (`:141-145`).
- **Capture path.** `chargeCandidates.capture` (`apps/api/server/approvalproducer.go:160`) rates any input through `rateCandidateInput` (`:218-228`), and the governed capture builds that input from the approved policy and normalized rows (`approvalnormalized.go:401`). A capture carrying `Includes` would put a new member into a v5 to v7 envelope, against R21. The step 3 backstop now also refuses an input whose policy has any rule with `Includes` unless the schema is v10 (`:195`, helper `includesAny`), whether or not an inclusion matched a line.
- `formulaimpactrun.go:159` re-rates only inputs already captured, so it cannot meet `Includes` while both refusals stand.
- **Step 8a lifts both refusals**, with the fixed `inclusion_overlap` finding on proposal (design 4.9), together with the step 3 refusals.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `rating.Rule.Includes`, `rating.Inclusion{Level, Key}` | New field, last in the struct | `omitempty`: rules without it encode byte-identically |
| `rating.ErrInclusionOverlap` | New error wrapping `ErrInvalid`, text ending `inclusion_overlap` | Callers testing `ErrInvalid` see no change |
| Contract-level `flat` | Accepted with `Includes`, covering only them; still refused without | Was refused in step 2 |
| Matching | Inclusions before precedence | Only for policies with `Includes` |
| `pricing_policy.prepare`, `pricing_policy.propose` | A rule with `Includes` is refused `invalid_request` until step 8a | Unchanged for every policy accepted before |
| Charge candidate capture | An input policy with `Includes` is refused `errCandidateInvalid` before schema v10 | v5 to v7 bytes unchanged |
| Contract-level `flat` validity | Valid only with `Includes`, and then covers only what it includes (no catch-all) | A catch-all flat fee at contract level needs the owner's explicit acceptance |
| Inclusion precedence | An inclusion takes a line before any SKU or service rule, and before contract, group and default | Only for policies with `Includes` |
| Template inclusions | `Compose` refuses a template rule with `Includes`; compile refuses a `template`-labelled rule with `Includes` | Templates without inclusions compose as before |

Every pin in `result_pin_test.go` and the server candidate pins pass unchanged without edits.

## Deviations and notes

- **Residual: a flat fee is charged only when it has a member line**, as in HB-204. An inclusion-only contract fee (for example a rack fee that includes power) is therefore not charged in a period with no included line. Recorded in design R11 and the step 8a acceptance: step 8a must make an approved flat rule with no matched line in the period visible, by refusing the capture `prerequisite_failed` or by reporting it in the result through a new `omitempty` member; silent omission is not acceptable. Owner question OQ10a (charge or hold a fixed fee with no matched line) is added next to OQ10.
- **Note for step 6a.** Two flat rules can claim one line through a SKU inclusion on one and a service inclusion on the other (a line with the included SKU and the included service goes to the SKU inclusion). Compile cannot see this, because it depends on the lines; the prepare dry run in step 6a must show it.
- Inclusions are unlimited in quantity; a limited allowance is a `unit_price` with an included quantity (R7, OQ10 open).
- The number of inclusions is not bounded by `rating.Limits`; the server field size bounds it, and the server refuses inclusions until step 8a. Step 8a should decide whether a limit is needed.
- The design's "unique across the policy" is enforced as overlap: the same key twice in one rule is `inclusion_overlap`, not a different refusal.

## Tests

| File | Content |
| --- | --- |
| `include_test.go` | AUD-AR-10 rating half: a contract rack fee including service `power`, a SKU rule for `gpu1` and a default rule; the `gpu1` line of power is covered by the fee, the other `gpu1` line is rated by the SKU rule; the contract fee with inclusions is no catch-all (`no_rule`); a SKU inclusion before a service inclusion; a flat rule covering its own key and its inclusions; a flat rule including its own key; the class test before inclusion. Overlaps refused as `ErrInclusionOverlap` (a service rule beside the inclusion, a SKU rule for an included SKU, two fees including one key, one key twice in one fee, a flat fee at an included key). Other refusals as plain `ErrInvalid` (group, contract, default or unknown inclusion level, no key, malformed key, inclusions on a markup, on a fee on a basis or on an unknown type, a contract flat fee without inclusions, a default flat fee with them, a second contract rule). `Compose` refuses a template flat fee with inclusions; a contract inclusion composes with a template flat fee and is not shared; a `template`-labelled rule with inclusions is refused at compile (plain `ErrInvalid`) and the same rule labelled `contract` compiles; a contract rule at a key the contract includes is refused at compile; encodings without inclusions unchanged |
| `include_property_test.go` | 3,000 fixed-seed rounds: six SKU and service keys each left free, given a markup rule or included by a contract or group flat fee; random lines with SKU, service and group from small pools; every line reaches the rule a reference model gives (SKU inclusion, service inclusion, SKU rule, service rule, group, default); a covered line is never charged; each flat fee is charged exactly once when it has members and not at all otherwise. Each fee is reached at least 500 times |
| `pricingpolicyjson_test.go` | `TestPricingPolicyRefusesInclusionsUntilCapture`: `ErrInvalid` in `parsePricingSpec`; prepare and propose 422 `invalid_request`; nothing stored |
| `approvalproducer_test.go` | `TestChargeCandidateRefusesInclusionsBeforeV10`: a v5 input with an inclusion that covers a line, and one whose inclusion matches nothing, are refused and not stored; a governed v7 input from a real capture with an unused inclusion, which passes every other capture check, is refused |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/rating apps/api/server` | PASS (no output) |
| `go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go build ./...` | PASS |
| `go test -race -count=1 ./modules/rating/` | PASS (53 s; 55 s after the rebase) |
| `go test -count=1 -timeout 40m ./apps/api/server/ -run 'Rating\|Candidate\|Formula\|Pricing\|ResultAuthority\|SourceRules'` | PASS (217 s; 186 s after the rebase) |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time with `go test -overlay`; the worktree was never changed.

| No. | Fault | Result |
| --- | --- | --- |
| 1 | Inclusions accepted on any type | Caught |
| 2 | A group inclusion accepted | Caught |
| 3 | The inclusion key unchecked | Caught |
| 4 | One key included twice accepted | Caught |
| 5 | An overlapping markup accepted | Caught |
| 6 | No overlap check | Caught |
| 7 | A flat rule's own key refused as overlap | Survived the first run; caught after the own-key test was added |
| 8 | The overlap not named `inclusion_overlap` | Caught |
| 9–10 | SKU or service inclusions ignored | Caught |
| 11 | Inclusions after precedence | Caught |
| 12 | A contract flat fee with inclusions refused | Caught |
| 13 | A contract flat fee without inclusions accepted | Caught |
| 14 | A contract flat fee with inclusions made a catch-all | Caught |
| 15 | A second contract rule beside a contract flat fee accepted | Caught (first written so that it did not compile) |
| 16 | Inclusions shared by `Compose` | Caught |
| 17 | Submitted inclusions accepted by `parsePricingSpec` | Caught |
| 18 | The inclusion backstop removed | Caught |
| 19 | The backstop needs two inclusions in one rule | Caught |
| C1-1 | `Compose` accepts a template rule with inclusions | Caught |
| C1-2 | Compile accepts a `template`-labelled rule with inclusions | Caught |
| C1-3 | A `template` label accepted at any level when it has no inclusions | Caught |

## Not verified

The independent financial review; operating systems other than macOS (linux/386 is vetted and built, not tested); capture with inclusions and the `inclusion_overlap` finding on proposal, which are step 8a.

## Step 4 review outcome

Round 1 (2026-12-04, independent financial review of the step 4 commit): **APPROVE WITH CONDITIONS**.

- **C1.** A template flat rule with `Includes` would be tested before precedence and override contract prices, under-charging silently. `Compose` now refuses a template rule with `Includes` (beside the level check), and `labelled` in `compile.go` refuses a `template` rule with `Includes`. Tests in `TestInclusionsComposeAndEncode`; mutants C1-1 to C1-3 caught.
- **C2.** "A flat fee only when it has lines" is recorded as a residual here, in design R11 and in the step 8a acceptance (bounded `design.md` edit), with owner question OQ10a.
- **Public contract.** Three entries added: contract-level `flat` valid only with `Includes` and covering only them; inclusions before SKU and service rules; templates refused with `Includes`.
- **Note for 6a.** Two flat rules claiming one line through a SKU inclusion against a service inclusion is shown in the prepare dry run.
- **Checks rerun:** `gofmt`, `go vet` and linux/386 `go vet` on `modules/rating` and `apps/api/server`: PASS; `go test -race -count=1 ./modules/rating/`: PASS (56 s); the server run: PASS (134 s); `git diff --check origin/main`: PASS. `python3 -m unittest tests/docs_format/test_okf_status.py` fails on seven HYB-341 documents on main as well (unchanged by this step); the HYB-205 documents pass.

# Step 5a. Aliases and sellable outcomes

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2055a`, branch `feat/HYB-205-step5a` from main `ade45efb`, rebased onto `d8ee51e2` (HYB-209 step 7b, no file of this step touched). Design: [design.md](design.md) R8, 4.5 and 7.2 (5a); AUD-AR-04 for its rating half. Review classes: financial and public contract. The independent review has not run yet. Allowed files: `modules/rating/*`, `apps/api/server/pricingpolicyjson.go`, `apps/api/server/approvalproducer.go`, their tests and this record.

## Change

- **Period and `RateIn`.** `Period{From, To}` is a half-open range of days `[From, To)`, both required as `YYYY-MM-DD`, `From` before `To`. `(*Compiled).RateIn(period, lines)` rates with a period; `Rate(lines)` is `RateIn` with no period and refuses a policy with aliases (`ErrInvalid`). Days are checked without the `time` package, which the source scan bans.
- **Aliases** (new file `alias.go`). `Policy.Aliases []Alias{Alias, Key, From, To}` (`omitempty`; `From` and `To` optional, `omitempty`, half-open). Compile refuses: a malformed alias or key, an alias equal to its key, a malformed or non-existent day, `From` not before `To`, two entries of one alias that overlap (open ends included), a chain (a key that is itself an alias), and a SKU rule or a SKU inclusion keyed on an alias, which no line could reach. Before netting, a line whose SKU is an alias takes the key of the one entry that covers the whole period; if none covers it, the line is excluded `alias_not_effective` and falls through to no other rule. Period alignment of alias boundaries (R13) is a server check (6a and 8a).
- **Outcomes.** `Line.Outcome` (`omitempty`) from the closed list `succeeded`, `failed`, `cancelled`, `stream_incomplete`; `Policy.Sellable []string` (`omitempty`) from the same list, each once. **No default:** a call with any line carrying an outcome against a policy without `Sellable` is `ErrInvalid`, as is an unknown outcome. After netting, a line whose outcome is not sellable is listed in `Result.NotSold []Unsold{Line, Outcome}` (`omitempty`, ordered by line) and is neither charged nor excluded; lines without an outcome are unaffected.
- **Netting.** Members of one usage must also agree on `Outcome`. Aliases are mapped first, so an alias and its key under one usage net.
- **Order per line:** alias, netting, outcome, class, inclusion, precedence (design 4.5; price windows follow in 5b).
- Exclusion counts list `alias_not_effective` after `quantity_not_known` and before `rule_held`.
- `Compose` refuses a template with `Aliases` or `Sellable` and copies the contract's. The source scan now counts nine source files.

## Server exposure and refusals

- **Proposal path.** `parsePricingSpec` (`apps/api/server/pricingpolicyjson.go:125-159`) checks the shape of `rating.Policy` by reflection, so `Aliases` and `Sellable` would have passed prepare, propose and approval. It now refuses a policy with either (`:141-143`, `invalid_request`), before the rule-level refusals of steps 2 to 4.
- **Capture path.** `chargeCandidates.capture` (`apps/api/server/approvalproducer.go:160`), whose only caller is the governed capture (`approvalnormalized.go:290`), now checks the input before rating (`:187-190`): `ratingMembers` (`:256`) is true for a policy with `Aliases`, `Sellable` or any rule with `Includes` (moved here from the step 4 check), or any line with an `Outcome`, and such an input is refused `errCandidateInvalid` unless the schema is v10. The step 3 check on `Result.Basis` stays after rating (`:198`). Normalized lines (`approvalnormalized.go:401`) carry no outcome today; the check guards any other construction of an input.
- **Step 8a lifts these refusals** with the binding's outcome field, the `prerequisite_failed` refusal of an outcome field without an explicit non-empty `Sellable`, and alias alignment.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `rating.Policy.Aliases`, `rating.Alias{Alias, Key, From, To}` | New | `omitempty`; `From`, `To` `omitempty` |
| `rating.Policy.Sellable` | New | `omitempty` |
| `rating.Line.Outcome` | New, closed list | `omitempty` |
| `rating.Result.NotSold`, `rating.Unsold{Line, Outcome}` | New | `omitempty` |
| `rating.Period`, `(*Compiled).RateIn` | New; `Rate` is `RateIn` with no period | `RateIn` without aliases equals `Rate` |
| `rating.AliasNotEffective` | New exclusion `"alias_not_effective"`, counted before `rule_held` | Only with aliases |
| `Rate` | Refuses a policy with aliases; refuses a line with an outcome when the policy has no `Sellable` | Unchanged for policies and lines without them |
| Netting agreement | Members of one usage must agree on `Outcome` | Unchanged without outcomes |
| `Compose` | Refuses a template with `Aliases` or `Sellable` | Unchanged otherwise |
| `pricing_policy.prepare`, `pricing_policy.propose` | A policy with `Aliases` or `Sellable` is refused `invalid_request` until 8a | Unchanged for every policy accepted before |
| Charge candidate capture | An input with `Aliases`, `Sellable`, `Includes` or a line `Outcome` is refused `errCandidateInvalid` before schema v10, now before rating | v5 to v7 bytes unchanged |

Every pin in `result_pin_test.go` and the server candidate pins pass unchanged without edits.

## Deviations and notes

- **`RateIn` moved from 5b to 5a**, because an alias is valid only for a period that it covers whole. Step 5b adds price windows to `RateIn` and makes `Rate` refuse windows too.
- **An expired alias takes its whole usage.** When a line is excluded `alias_not_effective` and carries a usage key, every line of that usage is excluded `alias_not_effective` too, so a reversal is never netted against part of its usage or passed alone as a credit. This is stricter than the design, which only orders alias before netting.
- **`NotSold` does not refuse a capture.** R22 refuses a capture on exclusions and holds; a line not sold is a decision of the approved policy and is listed, not excluded. The financial review should confirm this reading.
- **"No default" in the module** is the refusal of an outcome without `Sellable` (`ErrInvalid`); the server form (a binding with an outcome field and a policy without `Sellable` refused `prerequisite_failed`) is step 8a.

## Tests

| File | Content |
| --- | --- |
| `alias_test.go` | An alias valid for the whole period maps; one ending mid-period excludes `alias_not_effective`, counted, with no fall-through to the service rule; an alias that moves from one key to another at a period boundary maps to each in its period, and a period across the change is excluded; an alias and its key under one usage key net (100 and −40 at markup 0.2 give 72); an expired alias takes its whole usage. Refusals: overlapping, open and nested entries; an alias of itself; a chain; malformed alias, missing key, malformed and non-existent days, a reversed or empty window, a leap-year boundary; a SKU rule or a SKU inclusion on an alias; unknown or repeated sellable outcomes; `Rate` with aliases; reversed, empty, half-open and malformed periods. `RateIn` without aliases equals `Rate`. Outcomes outside `Sellable` listed `NotSold` and not excluded; a policy selling `failed` charges it; lines without outcome charged; an outcome without `Sellable` and an unknown outcome refused; two outcomes under one usage refused; a netted usage not sold listed once. `Compose` refuses a template with aliases or outcomes and does not share the contract's; encodings without the new members unchanged |
| `alias_property_test.go` | Alias invariance, 3,000 fixed-seed rounds over the generated policies and lines of `property_test.go`: aliases that no line uses leave the result equal to `Rate`; renaming any SKU to an alias of it gives an identical result. Netting across aliases, 3,000 rounds: lines cut into two parts of one usage key, cost and quantity split exactly with parts of any sign, each part named by the alias or the key at random and shuffled, give the same result as the whole apart from `Netted` and the line count |
| `pricingpolicyjson_test.go` | `TestPricingPolicyRefusesAliasesAndOutcomesUntilCapture`: `ErrInvalid` in `parsePricingSpec` for aliases and for `Sellable`; prepare and propose answer 422 `invalid_request` for each; nothing stored |
| `approvalproducer_test.go` | `TestChargeCandidateRefusesAliasesAndOutcomesBeforeV10`: v5 inputs with aliases, with `Sellable`, with a line outcome, and with outcomes sold and not sold are refused `errCandidateInvalid` and not stored; a governed v7 input from a real capture with `Sellable` and outcomes on every line, which rates with no exclusion and nothing unsold, is refused |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/rating apps/api/server` | PASS (no output) |
| `go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go build ./...` | PASS |
| `go test -race -count=1 ./modules/rating/` | PASS (59 s; 58 s after the rebase) |
| `go test -count=1 -timeout 40m ./apps/api/server/ -run 'Rating\|Candidate\|Formula\|Pricing\|ResultAuthority\|SourceRules'` | PASS (158 s; 159 s after the rebase) |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time with `go test -overlay`; the worktree was never changed.

| No. | Fault | Result |
| --- | --- | --- |
| 1–3 | Alias start ignored; alias end ignored; an alias need not cover the whole period | Caught |
| 4 | Overlapping entries accepted | Caught (first written so that it did not compile) |
| 5 | An open end not seen as overlapping | Caught |
| 6 | An alias equal to its key accepted | Survived: equivalent, because such an entry is also a chain (its key is an alias) and the chain check refuses it |
| 7 | A chain accepted | Caught |
| 8–9 | A SKU rule or a SKU inclusion on an alias accepted | Caught |
| 10 | An empty alias window accepted | Caught |
| 11 | Every February taken as leap | Caught |
| 12–13 | An unknown or repeated sellable outcome accepted | Caught |
| 14 | An alias not mapped to its key | Caught |
| 15 | Usage partners of an expired alias kept | Caught |
| 16 | An empty period accepted | Caught (first written against the wrong text, rewritten) |
| 17 | `Rate` accepts aliases | Caught |
| 18 | An outcome without `Sellable` accepted | Caught |
| 19 | An unknown outcome accepted | Caught |
| 20 | Unsold lines charged | Caught |
| 21 | The `alias_not_effective` exclusion dropped | Caught |
| 22 | The new reason not counted | Caught |
| 23 | Aliases skipped | Caught |
| 24 | Outcomes not part of the netting agreement | Caught |
| 25–26 | A template with aliases or `Sellable` accepted | Caught |
| 27 | Aliases or outcomes shared by `Compose` | Caught |
| 28–29 | Submitted aliases or `Sellable` accepted by `parsePricingSpec` | Caught |
| 30 | The capture backstop removed | Caught |
| 31 | Policy members not checked by `ratingMembers` | Caught |
| 32 | Line outcomes not checked | Caught |
| 33 | Inclusions not checked (step 4 member moved here) | Caught |

## Not verified

The independent financial and public-contract review; operating systems other than macOS (linux/386 is vetted and built, not tested); alias alignment with billing periods and the outcome binding, which are steps 6a and 8a.

## Step 5a review outcome

Independent financial and public-contract review of b9dfcdd8: APPROVE WITH CONDITIONS, nothing blocking. `go test -race ./modules/rating/...` passed for the reviewer.

- Aliases cannot double-charge or silently under-charge: overlaps, chains, an alias equal to its key and an alias naming a SKU rule or inclusion are refused at compile; an alias that changes key mid-period excludes the line (`alias_not_effective`) with no fall-through, and capture refuses any exclusion (R22).
- The whole-usage exclusion for an expired alias is accepted as a recorded deviation, stricter than the design.
- `NotSold` not refusing capture is accepted because sellable outcomes are an explicit, two-person-approved term; it hides absorbed cost, so step 8a must show it (below). `NotSold` lines are outside any `basis_fee` basis, because the outcome test precedes the class and basis tests.
- Moving `RateIn` into 5a is sound; the server backstop is complete for today's paths; the public-contract list is complete.

Conditions for step 8a:

1. Alias `From` and `To` aligned to billing-period first days, checked at propose and approve (R8, R13).
2. When the binding names an outcome field, a line missing that field is refused or excluded, never sold by default.
3. The candidate or capture read shows `NotSold` with a line count and the source cost total per currency.
4. The server refusal codes for `alias_not_effective` and the `NotSold` presentation are pinned in the capture contract.

# Step 5b. Price windows

Author's verification on 2026-12-04, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2055b`, branch `feat/HYB-205-step5b` from main `7c9e9fcf`. Design: [design.md](design.md) R9, R13, 4.5 and 7.2 (5b); AUD-AR-04 for its rating half. Review classes: financial and public contract. The independent review has not run yet. Allowed files: `modules/rating/*`, `apps/api/server/pricingpolicyjson.go`, `apps/api/server/approvalproducer.go`, their tests and this record.

## Change

- `Rule.From` and `Rule.To` (`omitempty`): a half-open window of days `[From, To)`, either open, `From` before `To`; malformed, non-existent and empty windows are `ErrInvalid`. Shared helpers in the new file `window.go` (`validWindow`, `covering`, `overlapping`) also serve the step 5a aliases.
- **Several rules per level and key.** Compile now keeps every rule of one level and key (contract and default included) and refuses two whose windows overlap; an open rule overlaps every other, so without windows the old rule of one rule per level and key is unchanged. A rule with `Includes` may not carry a window, and a contract flat fee with inclusions still counts as a contract rule for the overlap check.
- **Matching with a period.** Precedence still runs SKU, service, contract, group, default. At the first level and key that has rules, the rule whose window contains the whole `RateIn` period applies; if none does, the line is excluded `price_not_effective` and **never falls through** to a less specific rule. A period that straddles a window change is therefore excluded, never blended.
- The class test comes first; a late `basis_fee` rule still judges the class, so a CSP line under an out-of-window fee is `price_not_effective`, not `class_not_eligible`.
- `Rate` refuses a policy with any window (`ErrInvalid`), as with aliases; `RateIn` with a period reuses the step 5a `Period`.
- Exclusion counts list `price_not_effective` after `alias_not_effective` and before `rule_held`.
- `Compose` is unchanged: a contract rule at a level and key shadows every template window there. The source scan now counts ten source files.

## What the module does not check

- **Period alignment and future-only.** Window boundaries must be first days of billing periods of the contract cycle in force and later than today (R9, R13). The module has no contract cycle and no clock (the source scan bans `time.`), so both checks belong to the server at propose and approve (steps 6a and 8a). The module only enforces well-formed, non-overlapping windows and the whole-period rule.

## Server exposure and refusals

- **Proposal path.** `parsePricingSpec` (`apps/api/server/pricingpolicyjson.go:125-159`) would have accepted `From` and `To` through its reflection shape check. The rule-level refusal (`:145`) now also refuses a rule with `From` or `To` (`invalid_request`).
- **Capture path.** `chargeCandidates.capture` (`apps/api/server/approvalproducer.go:160`) checks the input before rating (`:188`); `ratingMembers` (`:256`) now also returns true for a rule with `From` or `To` (`:261`), so such an input is refused `errCandidateInvalid` unless the schema is v10. The capture rates with `Rate`, which would refuse a windowed policy anyway; the backstop makes the refusal explicit and uniform.
- **Step 8a lifts these refusals** together with the alignment and future-only checks and `RateIn` over the capture period.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `rating.Rule.From`, `rating.Rule.To` | New, half-open window | `omitempty`: rules without a window encode byte-identically |
| Rules per level and key | Several when their windows do not overlap | Unchanged without windows |
| `rating.PriceNotEffective` | New exclusion `"price_not_effective"`, counted after `alias_not_effective` | Only with windows |
| `Rate` | Also refuses a policy with windows | Unchanged without windows |
| `pricing_policy.prepare`, `pricing_policy.propose` | A rule with `From` or `To` is refused `invalid_request` until 8a | Unchanged for every policy accepted before |
| Charge candidate capture | An input with a windowed rule is refused `errCandidateInvalid` before v10 | v5 to v7 bytes unchanged |

Every pin in `result_pin_test.go` and the server candidate pins pass unchanged without edits.

## Tests

| File | Content |
| --- | --- |
| `window_test.go` | Two windows of one SKU rule: September and October each take their price; a period across the change is `price_not_effective`, counted, with no fall-through to the service or default rule; an ended price and a price not yet started are `price_not_effective`; windows at contract and default level behave alike; AUD-AR-04 rating half: token prices per 1,000,000 (2.5 then 3) give 7.5 and 9 for 3,000,000 tokens. The class test before the window; a fee on a basis out of its window is `price_not_effective` and lists no basis, in its window it charges. Refusals: overlapping, open beside windowed, two open, nested and overlapping contract windows; malformed, non-existent, reversed and empty windows; a window on inclusions; an inclusion beside contract windows; `Rate` with windows. A contract rule shadows every template window at its place; encodings without windows unchanged |
| `window_property_test.go` | Window invariance, 3,000 fixed-seed rounds over the generated policies of `property_test.go`: windows that cover the period, with extra rules at the same level and key before and after them, rate identically to the policy with no windows. A period across a change, 3,000 rounds: every rule split at 1 October charges nothing for a straddling period, every line excluded with its previous reason or `price_not_effective`; in September only the earlier rules and in October only the later rules charge |
| `compose_property_test.go` | Uses the new `match(line, period)` |
| `pricingpolicyjson_test.go` | `TestPricingPolicyRefusesPriceWindowsUntilCapture`: a window start and a window end each `ErrInvalid` in `parsePricingSpec` and 422 `invalid_request` on prepare and propose; nothing stored |
| `approvalproducer_test.go` | `TestChargeCandidateRefusesPriceWindowsBeforeV10`: v5 inputs with a window start or end refused and not stored; a governed v7 input from a real capture with windows on its rules refused |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/rating apps/api/server` | PASS (no output) |
| `go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/rating/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go build ./...` | PASS |
| `go test -race -count=1 ./modules/rating/` | PASS (109 s) |
| `go test -count=1 -timeout 40m ./apps/api/server/ -run 'Rating\|Candidate\|Formula\|Pricing\|ResultAuthority\|SourceRules'` | PASS (142 s) |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time with `go test -overlay`; the worktree was never changed. All 21 were caught.

| No. | Fault |
| --- | --- |
| 1–3 | Window start ignored; window end ignored; a window need not cover the whole period |
| 4–5 | An open end not seen as overlapping; overlapping windows accepted |
| 6–7 | An empty window accepted; the start day unchecked |
| 8 | A late price falls through to a less specific rule |
| 9 | Windows not noted, so `Rate` accepts them |
| 10 | A contract flat fee with inclusions placed in the precedence |
| 11 | Precedence order changed |
| 12 | Windows on inclusions accepted |
| 13 | `Rate` accepts windows |
| 14 | A late price not excluded |
| 15 | The class judged without the late rule |
| 16 | The new reason not counted |
| 17 | A SKU rule on an alias accepted (moved to the new placement map) |
| 18–19 | Submitted windows, or a window end alone, accepted by `parsePricingSpec` |
| 20–21 | Windows, or a window end alone, missing from the capture backstop |

## Not verified

The independent financial and public-contract review; operating systems other than macOS (linux/386 is vetted and built, not tested); period alignment, future-only and capture with `RateIn`, which are steps 6a and 8a.

## Step 5b review outcome

Independent financial and public-contract review of 883b83b7: APPROVE WITH CONDITIONS, nothing blocking. `go test -race ./modules/rating/...` passed for the reviewer.

- No double or silent under-charge: one rule per line, overlapping windows refused (an open rule overlaps every other), a straddling period excluded with no fall-through and never blended; capture refuses any exclusion, so it holds.
- A contract rule whose windows miss the period shadows a covering template rule and answers `price_not_effective`: conservative and consistent with R5.
- A gap in the first level with rules holds rather than falling through (R9).
- Aliases map before matching; a rule with `Includes` carries no window.
- The server backstop is complete.

Public-contract additions:

1. At most one rule per level and key (contract and default included) becomes non-overlapping windows; without windows the behaviour is unchanged.
2. `RateIn` with a zero period refuses a policy with windows; `price_not_effective` is counted between `alias_not_effective` and `rule_held`.

Conditions for step 8a:

1. Period alignment: at `pricing_policy.propose` and again at `approve`, every non-empty rule and alias `From`/`To` is the first day of a billing period of the contract cycle in force on that day, read through the contract reference port; otherwise `invalid_request`. Tests cover a misaligned window and a cycle change between propose and approve.
2. Future only: a version's `From` is after today (UTC) at propose and again at approve, the approve check using the approver's day.
3. Capture rates with `RateIn` over the capture period `[From, To+1 day)`; a `price_not_effective` exclusion refuses the capture with the reason pinned in the capture contract.
4. The `parsePricingSpec` `From`/`To` refusal and the `ratingMembers` backstop are lifted only in the change that adds conditions 1 to 3 and v10, with a test that a windowed policy is captured only as v10.

# Step 6a. Pricing registry v2

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2056a`, branch `feat/HYB-205-step6a`. Design: [design.md](design.md) 4.6 and 7.3 (6a), R1 to R3, R9, R13 and R25; the step 5b conditions 1 and 2 for alignment and future-only. Review class: financial, tenant and DBA.

## Change

- **Records.** `Proposal` gains `Kind` (`policy`, `template`, `binding`), `Family`, `Number`, `Supersedes` (id and digest), `Template` (id, number and digest), `Binding` and `Guards`, all `omitzero`. A v1 record has none of them and keeps its digest; the `setup` fixture digest `1fc8d200…0446` is pinned. `Record` gains `Until` and `SupersededBy`, outside the digest, and the state `superseded`.
- **Entry points.** `Propose` is unchanged and still writes v1 records. `ProposeDraft(id, actor, reason, Draft)` writes v2 records; `UseCycles(Cycles)` binds the contract reference port once, like `UseFormulas`.
- **ProposeDraft order.** Form (`ErrInvalid`): kind, family, references, guards, midnight UTC `From`/`To`, and the per-kind form (a template has a workspace-only scope, group and default rules only, no inclusions, aliases or sellable outcomes; a binding has an empty policy, profile and limits and a valid mapping). Then authority; the superseded record and the template (`ErrNotFound`; a record of another workspace or of another kind is not found); template number and digest (`ErrConflict`); `rating.Compose(contract, template)`; the target (policy kind only); the digest of the composed proposal; guards (`ErrInvalid`) and `compile` through the `Formulas` port; the identifier repeat rule (same digest returns the stored record, else `ErrConflict`); superseded digest, kind, family and scope, or a second first version of a family (`ErrConflict`); a superseded record or template that is not approved (`ErrRejected`); timing; one content per `Policy.ID` and `Version` across the workspace's policy and template records, as in v1 (`ErrConflict`; bindings carry no policy and are skipped); the limit.
- **Timing.** Every policy and binding version, the first included, and every superseding template version has a `From` after today (UTC) (`ErrRejected`; no retroactive first version). A superseding version's `From` is also after the superseded `From` and before its effective end, and its `To` is not before that end, so supersession leaves no gap (`ErrRejected`). For policies and bindings every boundary (`From`, `To`, each rule window and alias boundary) must be a period start of the contract cycle read through `Cycles.Starts` (`ErrInvalid`, matching the step 5b condition 1 `invalid_request`); a missing port is `ErrRejected` and a port error is returned as is.
- **Guards.** `Types` (R1), `Discounts` per rule, at least 1 (R2), and `Quanta[currency]` equal to the policy quantum as text (R3) are recorded in the proposal; the composed policy must satisfy them.
- **Approve.** Two-person as before. A v2 record re-checks that the superseded record is still approved with the same digest, that the template is approved or superseded with the same digest, and the timing and alignment against the approver's instant. The overlap rule covers policy kinds only, uses effective ends, and counts the superseded record as ending at the new `From`. On success the superseded record becomes `superseded` with `Until` set to the new `From` and `SupersededBy` set, in the same critical section.
- **Bindings.** At approve, refused `ErrConflict` when another in-force binding of the workspace overlaps for the same contract and billing profile, or for the same provider with a shared account. `Binding(scope, from, to)` returns the in-force binding covering the window. `RecordLink(scope, actor, Run, live)` takes the run facts: use authority; an exact repeat returns the stored link and a repeat with another scope or account is `ErrConflict`; no covering binding, an open run or a run not counted effective is `ErrRejected`; another provider, source version, mapping revision or an account outside the mapping is `ErrConflict`; a window that is not one billing period (`Cycles.Period`) is `ErrRejected`; the run already linked for an overlapping period, or another run for the same scope while a live candidate is reported, is `ErrConflict`. Links are immutable; `Links(workspace)` reads them.
- **Revoke** applies to approved and superseded records. **Resolve and `CheckEvidence`** accept policy kinds only, in state approved or superseded, for an interval inside `[From, effective end)`, and refuse a policy whose template is revoked.
- **Prepare.** `Prepare(policy) Report` lists rules made unreachable by a contract rule (group and default) and pairs of flat rules where one includes a SKU and the other a service, the two 6a items from earlier reviews. `Compose` is unchanged; the template identity is recorded in the proposal.

## Deviations from the design text

1. Templates have no contract cycle, so their boundaries are not aligned at propose; the composed policy's boundaries are, at its own propose and approve.
2. The spec `To` must also be a period start.
3. The guard quantum is compared as text, the same text `fx_currency_quanta` holds.
4. Composition happens inside the registry, so the stored and digested policy is the composition.
5. `Op` and `Restore` are step 6b.
6. No server file changed: every existing signature is unchanged, and the server still writes v1 records only. The step 3 to 5b server refusals stay until 8a.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `Proposal` | `Kind`, `Family`, `Number`, `Supersedes`, `Template`, `Binding`, `Guards` | `omitzero`: v1 digests unchanged |
| `Record` | `Until`, `SupersededBy`; state `superseded` | `omitzero`, outside the digest |
| `Registry` | `UseCycles`, `ProposeDraft`, `Binding`, `RecordLink`, `Links` | New |
| `Prepare`, `Report` | New dry-run report | New |
| `Revoke` | Also from `superseded` | Unchanged for v1 |
| `Resolve`, `CheckEvidence` | Effective end; policy kinds only; revoked template refuses | Unchanged for v1 |
| Types `Draft`, `Ref`, `Guards`, `BindingMapping`, `Run`, `BindingLink` | New; `Ref`, `Guards` and `BindingMapping` are encoded inside the proposal digest (`Ref.Number` `omitzero`; `Guards.Types` and `BindingMapping.Accounts` sorted before digesting) | New |
| Interface `Cycles` | `Starts(scope, day)` and `Period(scope, from, to)`, bound once by `UseCycles` | New |
| Constants `KindPolicy`, `KindTemplate`, `KindBinding`, `Superseded` | `"policy"`, `"template"`, `"binding"`, `"superseded"` | New |
| `Number` | 1 for the first version of a family, the superseded record's `Number` plus 1 otherwise; set by the registry, never by the caller; `Supersedes` carries no number, `Template` carries the template's number | New |
| Error mapping | `ErrInvalid`: form, guards, compile, or a boundary that is not a period start (step 5b condition 1 `invalid_request`). `ErrNotFound`: superseded record or template missing, of another workspace, or not a template. `ErrConflict`: digests, kind, family, scope, a second first version, one `Policy.ID` and `Version` with two contents, overlap, binding conflicts, link conflicts. `ErrRejected`: authority, a record not approved, after-today, supersession order or gap, no cycles port, an open or ineffective run, a window not one period. `ErrLimit`: registry full | New |
| `Prepare` | Reports rules made unreachable by a contract rule and contested flat inclusions; `Compose` still keeps them, it does not skip them | New |

## Tests

| File | Content |
| --- | --- |
| `version_test.go` | The v1 digest pin; a first policy and binding version from today or the past refused at propose and at approve; a successor ending before its predecessor refused; one `Policy.ID` and `Version` with other rules or limits refused for v2 and for a v1 proposal after a v2 one, the same content accepted, bindings skipped; supersession at a period start with the shortened window, a spanning interval refused on both versions, the proposer refused, revocation of the active and of the superseded version; 24 propose refusals with their errors; a proposal made yesterday for today refused at approve; a From, window and alias boundary that stop being period starts refused at approve; the cycle port asked for every boundary; templates (pending, another workspace, missing, a policy named as one, wrong digest or number, composition stored and digested, identifier collision, superseded template keeps its policies, revoked template stops them); bindings (approve conflicts, the window lookup across a supersession, 13 link refusals, a run linked for another contract, a second run without a live candidate, links per workspace, 10 form refusals); `Prepare` |
| `version_property_test.go` | 300 fixed seeds of 40 random steps (propose with aligned and misaligned boundaries, approve, revoke, clock moves) over two contracts and four families: no two in-force policies of one contract overlap; a superseded record's `Until` equals its successor's `From` and lies inside its window; no version takes effect on or before its approval day; `Resolve` matches the model for random one- and two-month intervals; at every successful supersession the monthly coverage of the old and new version together equals the old coverage plus the new window, so no month is lost. Reach floors on every outcome |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/pricingpolicy` | PASS (no output) |
| `go vet ./modules/pricingpolicy/ ./apps/api/server/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/pricingpolicy/` | PASS |
| `go test -race -count=1 ./modules/pricingpolicy` | PASS |
| `go test -count=1 -timeout 40m -run 'Pricing\|Formula\|Candidate\|Hold\|SourceRules' ./apps/api/server/` | PASS |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time and restored; 54 of 55 were caught. The survivor, bindings counted in the `Policy.ID` and `Version` check, is equivalent: a binding's policy is empty and a policy or template needs an identifier, so the two never meet. Caught: after-today, after the old start and before the old end each removed; the cycle answer ignored; rule windows, aliases or all alignment skipped; approve skipping version checks; the superseded record left approved or its window not shortened; `Resolve` ignoring the shortened window, refusing superseded records, ignoring a revoked template or resolving other kinds; the overlap counting the superseded record whole, ignoring superseded records or including templates; `Revoke` refusing superseded records; quantum, currency, types and discounts guards weakened; family reuse, superseded digest, family, scope and kind unchecked; template number unchecked, a policy accepted as a template, a pending template or pending prior accepted; approve over a superseded prior; both binding conflicts removed; open and ineffective runs accepted; provider, account and period unchecked; the live candidate or run reuse ignored; a repeat across contracts; the binding lookup ignoring the shortened window or the scope; three `Prepare` weakenings; midnight and guard bounds unchecked; for the conditions, first versions not after today, today accepted, bindings exempt from after-today, a successor gap accepted, the content check removed or blind to limits.

## Not verified

The independent financial, tenant and DBA review; operating systems other than macOS; persistence of v2 records and links (the registry is in memory; storage is a later step); the server use of `ProposeDraft`, `UseCycles` and `RecordLink`, which lands with the server change that lifts the step 3 to 5b refusals.

## Residuals

- Revoking a version leaves its periods held: the superseded record keeps its shortened window, nothing reopens it, and the family cannot be recovered after its successor is revoked, because a new version must name an approved predecessor and a second first version of the family is refused.
- A v1 record cannot be superseded by a v2 version; v1 records have no family.
- Account exclusivity holds within a workspace only; two workspaces can bind the same provider account.
- The binding prepare dry run is not built; it belongs to 8a.
- The server must source the guards (`rating_types`, `rating_discounts_per_rule`, `fx_currency_quanta`) and the run facts (closed, counted effective, provider, account scope, source version, mapping revision, window) from its own state, never from the request; 8a.

## What step 6b must pin

- An atomic approve `Op` that carries the new record and the predecessor's `Until` and `SupersededBy`, applied together or not at all.
- `Restore` never asks the `Cycles`, `Targets` or `Formulas` ports again; it replays the recorded outcomes.
- Persisted keys: unique (workspace, id); unique (workspace, family, number); one first version per family; at most one `SupersededBy` per record; unique link (workspace, run, from, to); (workspace, `Policy.ID`, `Version`) mapped to one content; and the state machine pending to approved to superseded or revoked, approved or superseded to revoked, nothing else.
- Encoding pins for v1 and v2 proposals and records, including the v1 digest pinned here.

## Step 6a review outcome

Independent financial, tenant and DBA review of 8a8b6e4b: APPROVE WITH CONDITIONS. All five conditions were applied in the amended commit:

1. C1. Every policy and binding version, the first included, starts after today at propose and at approve; no retroactive first version.
2. C2. A successor whose `To` is before its predecessor's end is refused; the property test checks that coverage is kept across each supersession.
3. C3. One content per (workspace, `Policy.ID`, `Version`) for v2 policy and template records, as in v1.
4. C4. The public-contract table lists the new types, the `Cycles` interface, the constants, `Number`, the error mapping and `Prepare`.
5. C5. The residuals and the step 6b pins above.

# Step 6b. Registry journal operations and restore

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2056b`, branch `feat/HYB-205-step6b` from main `c0666a50`. Design: [design.md](design.md) 4.6 (`Op` and `Restore`), 4.8 and 7.3 (6b); the step 6a section "What step 6b must pin". Pattern: the HYB-215 step 3 claims journal (`modules/claims/journal.go`). Review class: DBA.

## Change

- **Op.** One `Op` per successful write, with `kind`, `at` (the registry's instant), `workspace` and `actor`, and per kind: `propose` (identifier, reason, `spec`, the recorded `target`, the resulting `digest`); `draft` (identifier, reason, the caller's `draft`, the recorded `target` for a policy, the resulting `digest`); `approve` (identifier, reason, `digest`, and for a version the `predecessor` reference, its new `until` and its `superseded_by`); `revoke` (identifier, reason, `digest`); `link` (`scope`, `run`, `live`, the resolved `binding` reference). Members are `omitzero`. A repeat that changes nothing writes no `Op`.
- **Judge, record, apply.** Every write judges fully, builds its `Op`, hands it to the `Recorder`, and changes memory only after the recorder accepts. `ErrNotRecorded` from the recorder refuses the write and leaves the registry usable; any other recorder error fails the registry closed: that write and every later write answer `ErrJournal`, reads continue. The approval and the predecessor's `Superseded` state, `Until` and `SupersededBy` are applied together under one lock after one `Op`, and the predecessor fields are taken from that `Op`.
- **Restore(ops, recorder).** Only once and only on a registry without records (reads before it are allowed): otherwise `ErrConflict`; a nil recorder is `ErrInvalid`. Each `Op` instant becomes the registry clock, so the existing clock rule refuses a missing, non-UTC or earlier instant; the `Op` is replayed through the same public write, which rebuilds its `Op` at record time; the rebuilt `Op` must be byte-identical (canonical JSON) to the stored one, and the write must succeed and change state. Then the stored invariants are checked. Any failure answers `ErrConfig` naming the record and leaves the registry failed, so it takes no writes. After success the recorder is attached.
- **Ports: never asked again.** During replay no port is called: authority, `Targets`, `Cycles` and `Formulas` checks are skipped, the clock is the `Op` instant. Where a write stored a port answer in its record (the proposal `Target`), replay takes it from the `Op`; checks whose answer was only a yes (authority, approval-time target, period starts, one billing period, formula binding) are not repeated, because the `Op` exists only after they said yes. Deterministic checks are repeated: form, guards, composition, digests, timing against the `Op` instant, overlap and binding conflicts, link rules, limits, and `rating.Compile` for policies without a formula rule.
- **DecodeOp** is strict: unknown members at any depth, trailing data or a non-object are `ErrInvalid`.
- **Stored invariants checked on restore** (`verify.go`): records and links within the limit; key equal to (workspace, proposal identifier); schema and digest of the proposal; proposal instant set, approver not the proposer, approval not before the proposal, revocation only after an approval; the state machine (pending without decisions or window; approved with an approval only; superseded with an approval, `Until` and `SupersededBy`; revoked with approval and revocation; no other state); a v1 record without any v2 member; v2 kind known, `Number` 1 exactly when nothing is superseded; unique (workspace, family, number) among approved records and first versions; at most one approved successor per record, and `SupersededBy` naming it with its number and digest and its `From` equal to `Until` inside the old window; predecessor of the same kind, family and scope with number one less and matching digest; template reference to a template with matching number and digest; one content per (workspace, `Policy.ID`, `Version`) for policies and templates; no two in-force policies of one contract and no two in-force bindings of one contract and billing profile or sharing a provider account for one period; unique link (workspace, run, from, to), no run linked twice for overlapping periods, and each link naming an approved binding of its scope by number and digest, inside its window, holding its account.

## Deviations and decisions

1. Uniqueness of (workspace, family, number) holds for approved records (and for first versions); two pending proposals may compete for one successor number, as step 6a allows, and only one can be approved. Making it unique at propose would let an abandoned pending successor block its family, because there is no withdrawal.
2. Authority is not asked during replay either, so a later role change does not stop a restart.
3. Writes check the failed state first, so a failed registry answers `ErrJournal` before authority or port checks.
4. A dropped independent record or a changed actor on a proposal or link is not detectable by replay; journal integrity (checksums, truncation) is the server journal's job in step 7a.
5. Restore needs neither the cycles nor the formulas port to be bound.

## Public-contract changes

| Item | Change | Encoding |
| --- | --- | --- |
| `Op`, `OpPropose`, `OpDraft`, `OpApprove`, `OpRevoke`, `OpLink` | New | snake-case members, `omitzero`; nested proposal types keep their Go names; pinned in `journal_format_test.go` |
| `Recorder`, `Restore`, `Failed`, `DecodeOp` | New | |
| `ErrJournal`, `ErrNotRecorded`, `ErrConfig` | New | |
| Every write | May answer `ErrJournal` or `ErrNotRecorded` once a recorder is attached | Unchanged without a recorder |

## Tests

| File | Content |
| --- | --- |
| `journal_test.go` | Every kind (v1 proposal, template, composed policy, successor, binding, link, two revocations) restores to byte-identical reads with zero port calls, and the approval `Op` carries the predecessor reference, `Until` and `SupersededBy`; restore under a smaller limit is `ErrConfig`; a formula-bound record replays without the formulas port, and a record that passes the form but not `rating.Compile` is refused; restore without the cycles and formulas ports; a second restore after a failed one is refused; 24 broken journals (repeats, earlier, local and missing times, unknown kind, another workspace, digests, target changed, missing or extra, missing payloads, predecessor and successor changed, linked binding changed, revocation before its approval, approval by the proposer, a dropped dependency) are `ErrConfig`, leave the registry failed and refuse later writes; restore preconditions; every write refused by `ErrNotRecorded` leaves the registry unchanged, a failed recorder closes it, and the journal still restores to the live state; strict decoding |
| `journal_format_test.go` | All 13 `Op` encodings of the scripted history, decoded and re-encoded byte-identically; a v1 record encodes none of the v2 members, a superseded v2 record encodes them, a binding encodes its mapping, a link and a plain approval encode no optional member |
| `journal_verify_test.go` | 50 corruptions of a live state, each found by the invariant check with the expected message, so no check is masked by another |
| `journal_property_test.go` | 4,000 seeded histories of 10 to 39 random steps over v1 proposals, policy, template and binding drafts with successors, approvals (some by the proposer), revocations and links: the restore equals the live registry with no port call; a random prefix restores; a duplicated record, a swap that puts a later record first, another workspace and another digest are each `ErrConfig`. Reach floors on every outcome and on supersessions of each kind |

The step 6a pin of the v1 digest (`1fc8d200…0446`) is unchanged.

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l modules/pricingpolicy` | PASS (no output) |
| `go vet ./modules/pricingpolicy/` | PASS |
| `GOOS=linux GOARCH=386 go vet ./modules/pricingpolicy/` | PASS |
| `go test -race -count=1 ./modules/pricingpolicy` | PASS |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time and restored (`mut2056b.py` in the author's scratchpad); 76 of 77 were caught: replay not compared; recorder failure not closing or `ErrNotRecorded` closing; restore twice or over records; unused records accepted; halt not failing; each port (authority, targets at propose and at approve, formulas, cycles, period) asked during replay; formula-bound records compiled without the port; replay skipping compile; the failed state not closing writes; lax or trailing decoding; the replay clock; each write ignoring its recorder or recording a wrong `Op` (propose, draft target, approve predecessor, revoke, link); replay needing the cycles port; and weakenings of each single invariant check in `verify.go`. The survivor removes the invariant check after replay: every invariant is also enforced by the writes that replay goes through, so no journal reaches the check with a broken state; it stays as the backstop the design asks for and is tested directly by `journal_verify_test.go`.

## Not verified

The independent DBA review; operating systems other than macOS; the server journal file, settings record and restart (step 7a).

## Step 6b review outcome

Independent DBA and financial review of 46608c9b: APPROVE WITH CONDITIONS, no pre-merge change. Every 6a pin is met: the approve op carries the predecessor reference, `Until` and `SupersededBy` and is applied atomically; no port is re-asked on replay and the one port answer that becomes state (the proposal target) comes from the op and is covered by the digest; persisted keys, link uniqueness, one content per policy identifier and version and the state machine are verified. Deviation 1 is accepted, with a residual: a pending proposal has no withdrawal and stays against the record limit (later withdraw or expire item). The `verify` survivor is equivalent and stays as a regression guard. Optional hardening not taken: compiling formula policies on replay with a permissive resolver, and a stricter `Restore` precondition; condition 2 below covers the latter.

Conditions for step 7a:

1. `appendjournal` with the hash chain and head anchor detects a dropped or edited record and truncation; `DropTorn` only for the final torn line; `DecodeOp` with a kind check; on `ErrConfig` reads and writes answer 503.
2. At startup the ports are bound, then `Restore(ops, recorder)` runs with a non-nil recorder before any read or write, even for an empty journal.
3. The recorder appends and syncs synchronously with no callback and no retry, admits the largest op (a full draft, or a binding with all accounts), refuses before writing as `ErrNotRecorded`, and reports `ErrJournal` as an unknown outcome.
4. A command writing the pricing registry together with another journal keeps one order under the domain lock and records before applying.
5. Restore runs no authority check; the audit view shows the actor exactly as recorded.
6. Settings refuse a record limit below what the journal holds.
7. Formula-bound policies restore without the formulas port; capture still binds an active formula revision (HYB-207 9b).

# Step 7a. Server settings, pricing journal, template commands and proposal fields

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2057a`, branch `feat/HYB-205-step7a` from main `a962ccc5`, rebased on `481c0a8c`. Design: [design.md](design.md) 4.8, 4.9, 5, 6 and 7.4 (7a); the step 6b review conditions 1 to 7 and the HYB-209 step 8a conditions for this step. Pattern: the HYB-207 formula journal (`formulajournal.go`). Review class: tenant, DBA, public contract and security.

## Change

- **Settings** (`pricingsettings.go`, `settings.go`): `pricing_workspaces` 1 to 4,096 (1), `pricing_records` per workspace 1 to 100,000 (1,000), `pricing_versions` per family 1 to 9,999 (100), `rating_discounts_per_rule` 1 to 1,000 (1), `pricing_journal_mib` 1 to 1,024 (256) and `pricing_journal_reserve_mib` 1 to 1,024 (16), all `AccessSetting` rows with start flags, 0 meaning the default; `rating_types` is a text setting, a comma-separated list of the nine rating types (default all nine), with no start flag yet (see residuals). The capacity check refuses a reserve smaller than one revocation of every record (`pricing_workspaces` × `pricing_records` × (8 KiB + 256)) and a journal smaller than the reserve, one largest command and 1,024 settings records. The registry record limit is `pricing_workspaces` × `pricing_records`; the per-workspace, workspace-count and per-family limits are enforced by the recorder.
- **Journal** (`pricingjournal.go`): `<data>/pricing/journal.jsonl` through `modules/appendjournal` (hash chain and head anchor, `DropTorn` only for an unconfirmed final line). A `settings` record first and whenever the settings change, then one `command` record `{actor, reason, op}` per successful write, where `actor` and `reason` equal the operation's. Reading decodes the envelope strictly, then the operation with `pricingpolicy.DecodeOp`, and checks the kind against the five known kinds and the actor and reason against the operation. The stored counts are checked against the settings before `Restore`; a limit below them refuses start naming the setting. Any read, decode, count or replay failure is `ErrConfig` and refuses start.
- **Recorder.** Synchronous: it refuses before writing, as `ErrNotRecorded`, a write whose actor is not the command's actor, one that exceeds a pricing setting, one larger than its maximum (32 KiB for proposals, drafts, approvals and links; 8 KiB for revocations), and a non-revocation that would enter the reserve; a revocation may use the reserve but not pass the journal bound. It appends once with no callback and no retry; an append failure fails the host and the registry, and the outcome is unknown (the record may be on disk and is replayed at the next start).
- **Wiring** (`server.go`, `seed.go`, `ledger.go`): the registry gets its formulas and cycles ports in `New`; the start step `pricing-journal` runs after `formula-journal` and before any seed or command, opens the journal and calls `Restore(ops, host)` with the host as recorder even for an empty journal; `Close` and the start failure path close the journal. With `SeedNone` there is no registry and no pricing journal, as before.
- **Commands** (`pricingpolicycommands.go`, `pricingtemplatecommands.go`): `pricing_policy.propose` gains the optional `template`, `template_digest`, `supersedes`, `supersedes_digest` and `from`; without them it writes a version 1 proposal as before, with any of them a `policy` draft through `ProposeDraft` (family: the predecessor's, else the proposal identifier; template number read from the template record; `from` must equal the specification's first day; guards from `rating_types`, `rating_discounts_per_rule` and the live FX quantum table). New `pricing_template.prepare`, `.inspect` (`ViewCost` with the evidence field), `.propose`, `.approve` and `.revoke`. Every pricing command refuses an API client and a non-human answer `permission_denied`, answers `dependency_unavailable` when the journal is not open, and refuses every write `dependency_unavailable` once the journal or registry has failed. Template commands see only template records and policy commands only policy records; another kind, a missing record and another workspace all answer the same `permission_denied` body. `pricing_policy.inspect` reports `kind`, `family`, `version`, `from`, `to` (the shortened end of a superseded version), and the `supersedes`, `template` and `superseded_by` references for versioned records; a version 1 record reads as before.
- **Cycles port** (`pricingpolicyauthority.go`): period starts and one billing period from the contract reference port's policy cycle for the day.
- **Trust hold** (`trusthold.go`): `pricing_template.propose` and `.approve` refuse, `.revoke` is allowed (reduces), `.prepare` and `.inspect` are reads. The hold pins move from 381 to 384 rows.

## Conditions

| Condition | Where |
| --- | --- |
| 6b-1 hash chain, head anchor, final torn line only, `DecodeOp` and kind check, `ErrConfig` | `pricingjournal.go` `openPricingJournal`, `decodePricingCommand`, `readPricingJournal`; start is refused, and with a failed journal every write answers 503 |
| 6b-2 ports bound, then `Restore` with a non-nil recorder before any read or write, even empty | `server.go` (`UseFormulas`, `UseCycles`), `seed.go` step `pricing-journal`, `restorePricing` |
| 6b-3 synchronous recorder, largest op admitted, refusal before writing, unknown outcome | `pricingHost.Record`; largest draft measured at 10,428 bytes and largest revocation at 4,573 bytes (`TestPricingRecordSizesAndTheReserve`) |
| 6b-4 one order under the domain lock, recorded before apply | commands run under `s.domain`; `pricingWrite` sets the actor; the module records before applying |
| 6b-5 no authority on restore; actor as recorded | module replay; reads show the replayed actors; the envelope actor must equal the operation actor |
| 6b-6 settings refuse limits below the journal | `pricingStoredUsage` |
| 6b-7 formula policies restore without the formulas port | module replay; `TestFormulaBoundPoliciesRestoreThroughTheJournal` |
| 6b F5 restore precondition | Decided by start ordering: the registry is created in `New` without a recorder and is not reachable by commands before the start step (the handler answers 503 while the host is absent), the step runs once and refuses a second open; `modules/pricingpolicy` is outside the 7a files |
| HYB-209 T1 draft and template paths keep the specification refusals | `decodePricingSpec` shared by `parsePricingSpec` and `parseTemplateSpec` (source, `basis_fee`, basis classes, inclusions, rule windows, aliases, sellable; `pool_share` through compile) |
| HYB-209 T2 target with `scopeSourceCurrency`, policy currency equal, same function at approval | `candidatePricingTargets.Current` at preparation, at `ProposeDraft` and in `Registry.Approve` |
| HYB-209 T3 target from the op; public-contract note | module replay takes `op.Target`; [design.md](design.md) section 6 |
| HYB-209 T4 v10 combinations refused | `pricing_policy.capture` of a versioned record answers `prerequisite_failed` before the capture path |
| HYB-209 8b condition 1, period-dependent source currency | 7a never calls `scopeSourceCurrency` directly: every target comes from `candidatePricingTargets.Current(scope, spec.From, spec.To)` with the policy's own window, at preparation, at proposal (`Propose` and `ProposeDraft` through the registry's target port) and at approval (`Registry.current`), and the policy currency must equal the target currency in all three. When HYB-209 8b passes the window into `scopeSourceCurrency` inside `Current`, all three follow without a 7a change |
| HYB-209 8b T5, `fxCandidateUsable` before a v10 subject is used with FX | Met by refusal: a versioned record is refused before `h.capture`, so no v10 candidate or subject exists; version 1 captures keep the existing FX path unchanged |
| Scope `To` exclusive | `Spec.To` is an exclusive midnight: `pricingDays` builds the interval `[From, To)`, the capture binding's last day is `To` minus one day, a successor's `From` equals the predecessor's shortened `Until`, and `inspect` reports `to` as that exclusive day |

## Deviations and decisions

1. `seed.go` (one step and one release line) and `ledger.go` (`Close`) were changed for the wiring, as the formula journal is wired; they are not in the 7a file list, which names `server.go` for wiring.
2. The refusal for a missing record and for another workspace is `permission_denied` (the existing pricing-policy mapping); the command layer has no `not_found` code. Bodies are byte-identical.
3. `pricing_template.prepare` returns a preparation digest of the identifier and specification; `propose` requires it.
4. Capture of any versioned record (v2) is refused until step 8a defines v10.

## Public-contract changes

| Item | Change |
| --- | --- |
| `pricing_policy.propose` | Optional `template`, `template_digest`, `supersedes`, `supersedes_digest`, `from` |
| `pricing_policy.inspect` | For versioned records: `kind`, `family`, `version`, `from`, `to`, `supersedes*`, `template*`, `superseded_by*` |
| `pricing_template.prepare`, `.propose`, `.approve`, `.revoke`, `.inspect` | New |
| Pricing commands | API clients and non-human answers refused `permission_denied`; 503 while the journal is absent or failed; `prerequisite_failed` when the recorder refuses |
| `pricing_policy.capture` | A versioned policy refuses `prerequisite_failed` |
| Settings | Seven settings; start flags for the six numeric ones |
| Pricing journal | `settings` and `command` records, pinned in `pricingjournal_format_test.go` |
| `Target.Currency` | Documented in design section 6 |

## Tests

| File | Content |
| --- | --- |
| `pricingsettings_test.go` | Registered ranges, defaults valid, 0 is the default, bounds at minimum and maximum, out of range per setting, capacity and reserve edges, `rating_types` parsing, guards from settings |
| `pricingjournal_test.go` | Twelve damaged journals refuse start with their message (changed byte, dropped and truncated final record, removed middle record, command before settings, unknown record kind, unknown entry and operation members, unknown operation kind, actor mismatch, missing actor, forged self-approval); settings record first, unchanged restart appends nothing, a settings change is recorded, guards follow the settings, lowered `pricing_records` and `pricing_versions` refuse start, the recorder's per-family and per-workspace limits answer `prerequisite_failed`; record maxima measured, oversized and unattributed writes refused before append, the reserve admits a revocation and refuses a proposal, a failed host takes no write; a failed append answers 503, stops later writes and is restored after restart; a formula-bound policy restores |
| `pricingjournal_format_test.go` | Every record of the scripted history pinned by digest, four bodies byte for byte, every command re-encodes identically |
| `pricingtemplate_http_test.go` | Template, composed policy, successor, version 1 policy, revocations; inspection of versions and the shortened `to`; restart through the real journal with byte-identical reads and the record sequence; writes after restart; revoked template refuses composition; template refusals (fee on a basis, pool share, source, rule window, contract rule, contract scope, sellable); approver and non-grantee refused; stale preparation; half lineage; cross-kind lineage; missing, other kind and other workspace give identical refusals; wrong `from`, a version from today, a version not on a period start; capture of a versioned policy refused; API client and non-human answers; hold rules; concurrent proposals under `-race` |

## Commands run

| Command | Result |
| --- | --- |
| `gofmt -l apps modules` | PASS (no output) |
| `go vet ./apps/api/...` | PASS |
| `GOOS=linux GOARCH=386 go vet ./apps/api/server` | PASS |
| `go test -race -count=1 -timeout 40m ./apps/api/server -run 'Pricing|Policy|Binding|Formula|Settings|Journal|Restart|SourceRules|Hold|StepUp|Capture|Candidate'` | PASS |
| `git diff --check origin/main` | PASS |

## Hand mutants

Applied one at a time and restored (scripts in the author's scratchpad, deleted after the run), each against the pricing, journal, settings and hold tests: 47 of 50 were caught. They cover each recorder refusal (failed host, actor, capacity per workspace, workspace count and family, maximum per kind, reserve and revocation bound, fault, usage count), strict reading (first record, record kind, envelope and operation decoding, kind, actor and reason), stored-count checks, settings append, restore, the write actor, the client and human checks separately, the failed-journal and absent-journal answers, the capture refusal of versioned records, the kind filter, the error mapping, `from`, lineage kind, guards from settings and the FX table, the template preparation digest, template level and scope checks, the rule source check, the cycles port, both capacity checks, `rating_types` parsing and defaulting, the hold rows and reads, `UseCycles` and the start step. Three survivors are masked by an equivalent earlier or later check: the failed check inside `pricingWrite` (the command refuses first), the template-kind check in `proposePolicy` (`ProposeDraft` refuses the same with `ErrNotFound`), and the `basis_fee` type in `decodePricingSpec` (a fee on a basis needs exactly one basis class, which the basis-class refusal rejects first).

## Not verified

The full server suite; operating systems other than macOS; independent review.

## Residuals

- `rating_types` has no start flag: `apps/api/cmd/hb-api/main.go` is outside the 7a files.
- Binding mappings with many accounts (step 7b) must be measured against the 32 KiB command maximum.
- The cycles port's `Period` is first used by links in step 7b.

## Step 7a review outcome

Independent tenant, DBA, public-contract and security review of the first 7a commit: CHANGES REQUIRED, one blocking finding (P1) and one note (P2).

- **P1: a failed append left pricing policies in use.** After the pricing host failed, capture (`Resolve`), the financial evidence check (`CheckEvidence`) and the reconcile price evidence still read the registry, so a revocation on disk but not applied in memory could still bill. Fix:
  - `Server.pricingUsable` (journal open, host not failed, registry not failed);
  - `pricing_policy.capture` joins the write gate and answers `dependency_unavailable` (503);
  - the governed capture in the producer refuses a failed registry with `ErrJournal`;
  - the financial evidence answers `dependency_unavailable` before `CheckEvidence`;
  - the reconcile price evidence answers `inputs_unavailable`, its existing unavailable standing.
  - Test `TestAFailedRevocationStopsEveryUseOfPricingPolicies`: a revocation whose append fails, then capture 503, financial evidence `dependency_unavailable`, reconcile `inputs_unavailable`, the producer refusal, and the revocation restored after restart.
  - Re-verification: `gofmt -l`, `go vet ./apps/api/...`, `GOOS=linux GOARCH=386 go vet ./apps/api/server`, `git diff --check` PASS; `go test -race -count=1 ./apps/api/server -run 'Pricing|Policy|Capture|Financial|Reconcile|Journal|Hold'` PASS.
  - Gate mutants: 4 of 7 caught (the producer, financial and reconcile gates and `pricingUsable` as a whole). Each of the three survivors is masked by an equivalent check: dropping either failed flag from `pricingUsable` (a failed append always sets both), and dropping capture from the command gate (the producer refuses the failed registry and the answer is the same 503).
  - The reconcile and producer gates check the registry's failed state, which the host failure always sets, because a failed append returns an error the registry treats as a journal failure. The reconcile unit fixture has no server.
- **P2: settings space is not reserved (no code change, root decision).** A full journal can refuse the next settings change at start with `ErrFull`; the operator recovers by raising `pricing_journal_mib`. The formula journal has the same pattern. HYB-205 step 8b, the hardening step, reserves the settings allowance in the command limit.
- **Checked without findings:** one record per write before apply; append and sync with no retry; restore ordering (ports bound, restore before any use); tenant-uniform `permission_denied`; size bounds; template specification limits; the T2 window carried through preparation, proposal and approval; the cycles port; the `seed.go` and `ledger.go` wiring deviation, which is accepted.

Conditions for step 7b:

1. `RecordLink` goes through `pricingWrite` with a real actor, and link records stay within 32 KiB, measured with the largest account mapping.
2. The v10 capture path calls `fxCandidateUsable` and `pricingUsable` before the refusal of versioned records is lifted.
3. A start flag for `rating_types`.
4. A quarterly boundary test for the first link that uses `Period`.

# Step 7b. Binding mapping and link commands, reads, trust-hold and command pins

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2057b`, branch `feat/HYB-205-step7b` from main `f3ebdcca` (step 7a merged), rebased onto `bca4949a` (HYB-209 step 8b and HYB-203 step 8; no file of this step touched). Design: [design.md](design.md) R14, 4.6, 4.9, 5, 6 and 7.4 (7b); the step 7a review conditions for step 7b. Review class: tenant, public contract and security. The independent review has not run yet.

## Change

- **Binding commands** (`chargebindingcommands.go`): `charge_binding.prepare` and `.inspect` (`ViewCost` with the evidence field), `.propose` (`ProposePricingPolicy`), `.approve` (`ApprovePricingPolicy`) and `.revoke` (`RevokePricingPolicy`). They share the 7a pricing handler, so the console-only, human-only, journal-open, journal-usable and authority checks are the 7a ones. The `binding` field is one JSON object of at most 4,096 bytes (`customer`, `entity`, `contract`, `billing_profile`, `from`, `to`, `provider`, `source_version`, `mapping_revision`, `accounts`, `fields`, `classes`, `usage`, `outcome`). It is decoded strictly: duplicate keys, unknown members, trailing values, unknown classes, repeated accounts and an empty window are all refused `invalid_request`. The scope must name a known, non-voided contract of the session workspace whose billing profile, customer and seller are those given. `prepare` returns a preparation digest of the identifier and the canonical mapping, and `propose` requires it. A proposal is a `binding` draft through `ProposeDraft` (family and `supersedes` as for templates; no guards). Approval and revocation go through the 7a `decide` path restricted to binding records, so a binding approved by its proposer is `self_approval_denied`, and a clash at approve (same contract and billing profile, or an account held by another in-force mapping for an overlapping period) is the module's `ErrConflict`, answered `evidence_stale`.
- **Link command**, `charge_link.record` (`UsePricingPolicy`, target = a binding record, fields `run` and `period`). The server reads the run from `modules/normalize` in the session workspace. A missing run, or a run of another workspace, answers the same `permission_denied` body as a missing binding. The run's facts are passed to `RecordLink`, which applies the module checks of 6a:
  - closed: `State == Closed`;
  - counted-effective: `normalize.Effective` for the run's count key is `counted`, usable, and names this run;
  - provider, account scope, source version and mapping revision;
  - the window.

  `period` must equal the run's window start (`evidence_stale` otherwise). The scope is the named binding record's scope; the module resolves the version in force for the run's window, so a link never selects between mappings. `live` is true when the session workspace holds a candidate for the same contract and billing profile whose period overlaps the run window and whose pricing record is not revoked; a candidate without a pricing record is always live. The write goes through `pricingWrite(ctx.User, …)`. Refusals: `ErrConflict` is `revision_conflict` (a run already linked for another contract, a relink of the contract and period while a candidate is live, or a mapping mismatch); `ErrRejected` is `prerequisite_failed` (not closed, not counted-effective, no mapping in force for the window, or a window that is not one billing period of the contract's cycle on its first day).
- **Reads** (`pricingreads.go`, routes in `boundary.go`, OpenAPI `x-reads` in `openapi.go`):
  - Routes: `GET /api/v1/pricing-policies`, `/pricing-templates` and `/charge-bindings`, each with a `/{id}` detail.
  - Admission: session, CSRF, then `ViewCost` on the pricing resource with the evidence field.
  - Lists are pages of at most 1,000 summaries ordered by identifier, with `after` and `limit`; any other parameter, or a repeated one, is `invalid_request`. Details refuse every query parameter.
  - A detail gives:
    - the summary, the scope, the lineage, approval and revocation;
    - every version of the family;
    - for policies and templates, each rule with its level, type and source;
    - for a policy, the recorded target with `current` (`matched`, `changed` or `unavailable`);
    - for a binding, the mapping and the links recorded against that version.
  - A missing record, a record of another kind and another workspace's record all answer the same 404 `unsupported_command` body, as the candidate and formula reads do.
- **Trust hold** (`trusthold.go`): `charge_binding.propose`, `.approve` and `charge_link.record` refuse; `charge_binding.revoke` is allowed (it reduces); `.prepare` and `.inspect` are reads. The hold pins move from 384 to 388 rows. Together with the five commands of step 7a, the eleven new commands of design 4.9 are registered.
- **Start flag** (`cmd/hb-api/main.go`): `--rating-types`, recorded as given, validated at start by the 7a `rating_types` check.

## Conditions

| Condition | Where |
| --- | --- |
| 7a-1 `RecordLink` through `pricingWrite` with a real actor | `chargebindingcommands.go:335-336`; the recorder refuses any actor other than the command's (7a) |
| 7a-1 link records within 32 KiB with the largest account mapping | `chargebinding_size_test.go:33`. The largest mapping the 4,096-byte command field can carry has 100 accounts with every other member at 128 characters. Measured: its draft record is 9,827 bytes and the largest link record is 2,291 bytes; both are recorded. A module-maximum mapping (100 accounts and 100 fields of 128 characters) cannot arrive through the command, and the recorder refuses it before append (`errPricingTooLarge`) |
| 7a-2 v10 capture calls `fxCandidateUsable` and `pricingUsable` before the refusal is lifted | Not lifted in 7b: `pricingpolicycommands.go:174` still refuses capture of any versioned record `prerequisite_failed`, ahead of `h.capture`. Step 8a, which defines v10, must add both checks when it lifts it |
| 7a-3 start flag for `rating_types` | `cmd/hb-api/main.go:166`; `main_test.go` `TestRatingTypesFlag` (default, given, three invalid values refuse start naming `rating_types`) |
| 7a-4 quarterly boundary for the first link using `Period` | `chargebinding_http_test.go:321`: the contract becomes quarterly from 2027-01-01, then: a monthly December run links; one month of the quarter is refused; a quarter off its start is refused; January to April links |
| Binding refused for an account the mapping does not hold | `chargebinding_http_test.go:175` (`revision_conflict`) |
| Binding refused for another mapping revision or source version | `:191` (the February run against the version 2 mapping revision) and `:212` (another source version) |
| Binding refused for a run that is not closed or not counted-effective | `:177` (an open run) and `:178` (a closed run whose billing check fails, so it is not counted) |
| Binding refused for a window that is not one billing period | `:176` and the quarterly test (`:333-334`) |
| Second mapping refused at approve: same contract and billing profile; another contract on the same account | `:160` and `:162` |
| One run linked to two contracts | `:210` (`revision_conflict` after the first mapping is revoked and another contract's mapping approved) |
| A superseding version resolves for later periods only | `:189` (January resolves version 1) and `:191` (February resolves version 2) |
| Relink with a live candidate | `:202` refused `revision_conflict`; `:204` accepted after the candidate's policy is revoked |
| Links survive restart unchanged; boots identically twice | `:244` and `:248`: two restarts keep links and records equal, and the pricing journal is byte-identical |
| Another workspace's mapping or run: identical `not_found` body | `:218` and `:221`; reads in `chargeBindingReads` |
| A binding approved by its proposer is refused | `:150` (`self_approval_denied` on the server's approval path) |
| A candidate without a pricing record stays live | quarterly test, `revision_conflict` for a second December run |

## Deviations and decisions

1. **Files outside the 7b list**, each a minimal edit:
   - `pricingpolicycommands.go`: a `binding` flag on the shared handler; `link` added to the usable-journal gate and to the use action; the receipt names a binding `binding`; `inspect` of a binding returns `mapping` instead of a target; the binding definitions are registered.
   - `trusthold.go` and `trust_hold_test.go`: the hold rows and pins that the step table in design section 7 assigns to 7b.
   - `openapi.go`: one loop registering the reads.
   - `cmd/hb-api/main.go` and `main_test.go`: the flag, allowed by the step 7a outcome.
2. **`retainCaptureBindingLocked` from the approved binding is not wired in 7b.** The retained capture binding is per account and period and lives only in memory. Retaining it from a link would need a rebuild from the journal at start, and it would change `pricing_policy.capture` before step 8a defines v10 and its R12 and R23 checks. 7b therefore leaves `candidatecapture.go` unchanged, and links are recorded and read only. Step 8a should derive the capture binding from the link and the in-force mapping version at capture time, not from a retained copy.
3. **The seed is unchanged and creates no registry binding.** A first binding version must start after the approval day, and approval needs two live human sessions holding pricing authority. A seed can satisfy neither without an authority bypass, which this step does not add. The sample's capture binding stays the seeded capture-only binding. The registry starts empty, and two boots of a populated journal are identical (condition above). The root should confirm this, or decide a seeded binding as an owner decision.
4. `not_found` is expressed as the existing codes: `permission_denied` for commands (as in 7a) and 404 `unsupported_command` for reads (as the candidate and formula reads). Bodies are identical apart from `request_id`.
5. A mapping mismatch is `revision_conflict`: the module returns one `ErrConflict` for mismatches and link conflicts.
6. Scope validation uses the contract reference port, the contract store and the contract revision in force on the binding's first day. It does not use the pricing target, because a binding has no target or currency.
7. `candidatecapture.go`, `candidateseed.go` and `candidatepricing.go` are not changed, so there is no conflict with the HYB-209 8b change at `candidatepricing.go:98`.

## Public-contract changes

| Item | Change |
| --- | --- |
| `charge_binding.prepare`, `.propose`, `.approve`, `.revoke`, `.inspect` | New |
| `charge_link.record` | New; fields `run`, `period`; receipt `binding`, `binding_version`, `binding_digest`, `run`, `account`, `contract`, `billing_profile`, `from`, `to` |
| Reads | `GET /api/v1/pricing-policies`, `/pricing-templates`, `/charge-bindings`, each with `/{id}` |
| Start flag | `--rating-types` |
| Trust hold | Four rows (388) and two reads |

## Tests

| File | Content |
| --- | --- |
| `chargebinding_http_test.go` | Covers the following, against real normalize runs built like the seed's:<ul><li>Eight malformed binding requests and another billing profile.</li><li>A stale preparation; self-approval; the proposer without the approval right.</li><li>Inspect; both approve clashes; supersession.</li><li>Every link refusal above; the approver without the use right.</li><li>Idempotent relink; a second run without a live candidate; the live-candidate relink; one run for two contracts.</li><li>Identical refusal bodies.</li><li>Reads: pages, `after`, details, kinds, five refused queries, a non-grantee, no session, and `x-reads`.</li><li>Two restarts with identical links, records and journal.</li></ul> The quarterly boundary test |
| Mutants | 21 hand mutants run with `-timeout 60s -p 1` over the binding, link, read and hold tests. 19 are killed: the revocation and overlap terms of the live check, an unpriced candidate's liveness, the scope customer and billing profile, the period match, the conflict code, the binding kind filter, duplicate keys, unknown members, repeated accounts, the preparation digest, the read kind filters, the query refusal, the link-by-version filter, read admission, the link's use action and the link's hold row. Two survive, an equivalent pair: dropping `Closed` and dropping the counted run's identity each survive alone, because normalize counts only closed eligible runs and refuses a second closed run for one count key. A run is accepted only when both hold, and each refusal is reached by the other term |
| `chargebinding_size_test.go` | The largest command mapping and link measured and recorded; a module-maximum mapping refused before append |
| `cmd/hb-api/main_test.go` | `TestRatingTypesFlag` |
| `trust_hold_test.go` | 388 rows, with the new rows in their rule lists |

## Verification

- `gofmt -l`, `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet` are clean, and so is `git diff --check`. Every file is under 1,500 lines.
- `go test -race ./modules/pricingpolicy/` passes. `go test ./apps/api/cmd/hb-api/` passes.
- A targeted server `-race` run (`Pricing|Policy|Charge|Capture|Hold|Template|Candidate|Journal|OpenAPI|Document|Reads|Financial|Reconcile|Seed|Restart`, 1,681 s) passed except `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`. That test pins the engine digest of the Go build information, and it fails the same way on unchanged main `193e5832`. It is not caused by this step and is left for the root.
- After the rebase, the binding, link, hold and template tests pass again under `-race`.
- The full server suite was not run, to share memory with the other agents.

## Step 7b review outcome

**Verdict: APPROVE WITH CONDITIONS.** The independent tenant, DBA, public-contract and security review approved step 7b with the corrections below, which are applied in the amended wip commit.

1. **P2, reads after a journal failure (fixed).** The pricing reads answer 503 `dependency_unavailable` when `!s.pricingUsable()`, as the commands do (`pricingreads.go:265`; documented at `pricingreads.go:309`).
   - Test: the quarterly test makes a link fail with the `pricing-append` fault, then reads both lists and both details, and every read answers 503 (`chargebinding_http_test.go:352-355`).
   - Mutant: removing the term is killed.
2. **P3, duplicate keys (fixed).** `uniqueJSONKeys` compares top-level keys case-folded with `strings.EqualFold` (`chargebindingcommands.go:49`), because `encoding/json` matches struct members case-insensitively. Keys inside the `fields` and `classes` maps stay exact, because two normalize field names may differ only in case.
   - Test: `chargebinding_http_test.go:128` (`customer` and `CUSTOMER` refused `invalid_request`).
   - Mutant: removing the folding is killed.
3. **P3, `Current` under the read lock (checked, no change).** `candidatePricingTargets.Current` (`candidatepricing.go:33`, called at `pricingreads.go:202`) writes no shared state. It reads through:
   - `organizations` and `contracts` registry reads, which use their own mutexes (`Sequence` and `SegmentsAt`, from `modules/contracts/registry.go:365`);
   - `attribution` and `activeParty` (`approvalnormalized.go:187`, `:167`);
   - `lifecycleCoverage` (`candidatelifecycle.go:24`);
   - `scopeSourceCurrency` (`fxcapture.go:199`), which only iterates `captureBindings` and `sources`. Those maps are written only under the domain write lock.

   Concurrent readers under `s.domain.RLock` are therefore safe, as for the candidate reads.
4. **P2, detail size (root decision: documented, not paged).** The read paths state that a detail's `versions` are bounded by `pricing_versions` and that a binding's `links` grow by one per linked period and are not paged (`pricingreads.go:317`, `x-detail-bounds`). Paging both arrays is a step 8b residual.

**P1, residual: a live candidate can stay live for ever.**
- **The problem.** A candidate counts as live for ever when it has no pricing record or its policy record is not found, because candidates are never retired. After a corrected run, that can permanently block relinking a scope and period.
- **Severity.** The failure is closed: there is no money risk, only a stuck period.
- **The fix, in step 8a.** Narrow "live" to candidates whose recorded source run is the linked run, and keep unpriced candidates fail-closed.

**Root decisions accepted:**
1. No seed binding. This remains a residual.
2. Step 8a derives the capture binding.
3. Refusal codes: `permission_denied` for commands, 404 `unsupported_command` for reads, and `revision_conflict` for a mapping mismatch.

**The scope deviations are accepted:** `pricingpolicycommands.go`, `trusthold.go`, `trust_hold_test.go`, `openapi.go`, `cmd/hb-api/main.go` and `main_test.go`.

Conditions for step 8a:

1. Derive the capture binding from a link whose run is still `normalize.Effective`, counted and usable. Choose deterministically, refuse when the choice is ambiguous, and record the link reference in the candidate.
2. Pricing evidence includes the binding version and digest. Capture refuses when the binding was revoked or superseded for the bound period.
3. `pricingUsable` and `fxCandidateUsable` run before any v10 capture. The refusal of versioned records is lifted only together with tests for both.
4. The candidate envelope carries the source run, so that `live()` can match it (P1).
5. Measure `live()` at `pricing_records` scale, or index it.

Residuals for step 8b: page the detail `versions` and `links` arrays.

# Step 8a. Capture and billing use, candidate v10

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2058a`, branch `feat/HYB-205-step8a` from main `5b89d5cb`. Design: [design.md](design.md) 4.7, 7.5 (8a), R3, R5, R8 to R14, R22, R23, B1, B2, B5 and OQ10a; every condition addressed to step 8a in this record; the HYB-207 and HYB-209 conditions for v10. Review class: financial, tenant, public contract and DBA. The independent review has not run yet.

## Change

- **Candidate v10** (`approvalproducer.go`). `chargeInput` gains `Period`, `Template` and `Binding` (the link reference: mapping identifier, version and digest, run, account, period), all `omitempty`. `candidateSchema` answers `hb_charge_candidate_v10` when any of them is present, before every other label (`:24`, `candidateSchema`). `capture` refuses a v10 label whose input fails `billingUse` (`:216`, `:399`): a period other than `[From, To+1 day)`, a link reference that disagrees with the run, account, mapping or period, no pricing record or a version 1 record, a template reference that differs from the record's, FX or formulas. `rateCandidateInput` rates with `RateIn` over the period when one is recorded (`:292`). After rating, `billingResult` (`:414`) refuses an exclusion or hold with its reasons, a `passed_at_cost` charge when the binding names no usage field (R10, `:425`) and an approved flat rule whose window meets the period but which has no trace (R11, `:435`). The rating-members backstop now also covers `basis_fee`, basis classes and a line `Usage` (`ratingMembers`, `:358`).
- **Capture** (`candidatecapture.go`). `pricing_policy.capture` of a versioned record goes to `captureVersioned` (`:161`, `:210`); the step 7a refusal in `pricingpolicycommands.go` is removed. Fields are unchanged: `binding` names the charge binding record, `input_review` gives the source run through its document binding. `billingCapture` (`:262`): exactly one link of the policy scope for that run (`link_missing`, `:277`); the named binding must be the link's (`evidence_stale`, `:281`); the mapping version in force for the link window must be the one the link names (`binding_not_in_force`, `:285`); R12 (`:290`); R23 single run (`:294`); R23 one live candidate (`revision_conflict`, `:303`); R8 `Sellable` (`:307`); R3 quantum against the live `fx_currency_quanta` table (`:310`); R5 revoked template (`:315`); mapping field names limited to `class`, `quantity`, `sku`, `service` and `group` (`binding_fields`, `:324`, `:333`). The capture binding is built from the in-force mapping, the link and the policy target; `eligibleCaptureInput` then applies the existing input-review checks. The receipt adds `schema`, `binding`, `binding_version`, `binding_digest`, `run`, `not_sold_lines` and `not_sold_cost`.
- **Period** (`candidatelifecycle.go:80`, `:102`). Every day of the period must have a monthly cycle in force (else `quarterly_cycle`); the first day must start a period and the period must be exactly one month (else `billing_period`).
- **Single run** (`candidatecapture.go:344`). Every live normalize run of the mapping's provider and target whose account is one of the mapping's accounts and whose window overlaps the period, other than the linked run, refuses the capture (`several_runs`) when its standing is `counted`. Runs are read from normalize, never from links.
- **Usage and outcome** (`approvalnormalized.go`). `normalizedBinding` gains `Usage` and `Outcome` (`omitempty`, `:53`); both must name text fields (`:242`); a row without a value, or with an empty value, for either named field refuses the capture (`:391`). Inclusions and aliases need their SKU or service field (`:258`, `:263`).
- **Proposal path.** `decodePricingSpec` no longer refuses `basis_fee`, basis classes, inclusions, windows, aliases or sellable outcomes; it still refuses a submitted `Source` and a pool-share basis class (`pricingpolicyjson.go:149`). A version 1 proposal with any of these members is refused `invalid_request` (`pricingtemplatecommands.go:64`), so they reach capture only as v10. Templates still refuse aliases, sellable outcomes and inclusions and may carry windows (`pricingpolicyjson.go:193`). An inclusion overlap is refused `invalid_request` with the finding `inclusion_overlap` (`pricingpolicyjson.go:157` through `inclusionOverlap` in `approvalproducer.go:513`, and `pricingpolicycommands.go:34`).
- **Live candidates** (`approvalproducer.go:441`). Each record carries an index (contract, billing profile, period, run, policy) written at capture (`:254`). `live` reads only the index. A priced candidate is live unless its policy version is revoked, or is superseded and the period ends at or after the shortened end. An unpriced candidate is always live. `charge_link.record` passes the runs of the links already recorded for the scope and period (`chargebindingcommands.go:282`, `:288`).

## Conditions

| Condition | Where |
| --- | --- |
| R10: credit without a usage key refused `prerequisite_failed` (:27) | `approvalproducer.go:425`; `TestABillingCandidateRatesInItsPeriodUnderV10`, HTTP case "a credit without a usage field" |
| Lift the `basis_fee` and `BasisClasses` refusals and the `Basis` backstop together with R10, R12, R23 and v10 (:221, :292) | Lifted only for versioned policies; `Basis` before v10 still refused; `TestADirectContractCapturesCSPUsageUnderAFee` (600,000 and 400,000 at rate 0.1 gives 100,000; both lines are basis lines) |
| Inclusions and the `inclusion_overlap` finding (:318) | See the proposal path above; `TestPricingPolicyTakesTheStep8aMembersOnlyInVersions` |
| Whether inclusions need a limit (:341) | Decision: no new limit. A specification is at most 4,096 bytes (`pricingPolicyFieldBytes`), and rules are bounded by `rating.Limits` |
| R11 flat rule with no matched line (:338, OQ10a) | Root decision: refused `prerequisite_failed` (`flat_without_lines`). A windowed flat rule whose window does not meet the period is exempt |
| 5a-1 alias boundaries aligned at propose and approve | Module 6a `boundaries` through `Cycles`; `TestBillingPolicyBoundariesAreAlignedAtProposeAndApprove` |
| 5a-2 a line missing the outcome field is never sold | `approvalnormalized.go:391`; `TestTheBindingUsageAndOutcomeFieldsFillEveryLine` |
| 5a-3 `NotSold` with a line count and cost per currency | Capture receipt `not_sold_lines`, `not_sold_cost` (`notSoldFields`, `approvalproducer.go:470`); `TestABillingCaptureShowsWhatIsNotSold` (2 lines, `USD:8`). The candidate read belongs to 8b |
| 5a-4, 5b-3 refusal reasons `alias_not_effective` and `price_not_effective` pinned | `prerequisite_failed` with the counted exclusion reasons; HTTP cases "an expired alias" and "a price window that misses the period", unit cases including a straddled window |
| 5b-1, 5b-2 alignment and future-only at propose and approve | Module 6a; HTTP test above (window and alias off a period start refused `invalid_request`; a cycle change between propose and approve refused, see decision 9) |
| 5b-4 windows captured only as v10 | `TestV10IsOnlyUsedWithItsMembersAndNeverMistaken` |
| 6a: guards and run facts from server state | Quantum from the live FX table; runs, standing and windows from normalize |
| 7a-2, 7b-3: `pricingUsable` and `fxCandidateUsable` before v10 | `pricingUsable` gates `capture` in `Apply`, and the producer checks `Failed()`: HTTP case "a failed pricing journal" (503). FX is met by refusal: v10 refuses FX (`candidatepricing.go:165` and the `billingUse` backstop), so no v10 candidate carries a snapshot, as for 7a T5 |
| 7b-1 derive the binding from the link; deterministic choice; ambiguity refused; link in the candidate | `billingCapture`; `chargeInput.Binding`; `prepareEvidenceInputLocked` still requires the run to be counted, usable and effective |
| 7b-2 binding version and digest in the evidence; revoked or superseded binding refused | `chargeInput.Binding.Binding`; HTTP cases "a revoked mapping" and "a link to a mapping version no longer in force" |
| 7b-4, P1 source run in the candidate; narrowed `live` | `Normalized.Run` and the index; `TestChargeBindingCommandsLinksAndRestart` (a candidate of an unlinked run does not block) |
| 7b-5 `live` at scale | Indexed: no envelope decoding; one registry read per matching priced candidate; at most 1,000 records |
| HYB-209 T4, HYB-207 9b-5 and step-9 condition 5: v10 with v8 and v9 | v10 carries neither `Formulas` nor `FX`; both combinations are refused (`formula_with_v10`, `fx_with_v10`), so no formula or FX binding is ever dropped |
| HYB-207 conditions for HYB-205 (seal, issuance) | 8b. In 8a, `sealable` refuses v10 under every label and the charge subject refuses v10 (`TestV10IsOnlyUsedWithItsMembersAndNeverMistaken`, `TestABillingCaptureDerivesItsBindingFromTheLink`) |

Acceptance (8a), covered by `candidatebilling_test.go` and `candidatebilling_http_test.go`:
- a direct contract with a fee on CSP usage;
- netting a reversal under a usage field;
- a credit without a usage field;
- a period that is not one billing period, a straddled cycle change and a quarterly contract (unit cases, and HTTP for a contract that became quarterly);
- a second effective run that was never linked;
- one live candidate per period, accepted again after revocation, and after supersession for a later period;
- an outcome field without `Sellable`;
- a link to a mapping version no longer in force;
- a changed currency quantum (`fx_currency_quanta`);
- a revoked template;
- a price window that misses the period, a straddled window and an expired alias;
- v10 only with its members, never sealable, and never reaching the charge subject;
- a composed policy's template digest in the candidate;
- a flat rule with no line.

## Decisions for the reviewer

1. v10 is produced only for versioned policy records. Version 1 records keep the existing path through retained capture bindings (the sample seed), and their v5 to v7 envelopes are unchanged. That path is not subject to R10 to R23. A v10 capture counts any candidate of that path for the contract and period as live.
2. R23 "one live candidate" is per workspace, contract and overlapping period, across billing profiles.
3. In v10, exclusions and holds answer `prerequisite_failed` (in v7 they answer `invalid_request`).
4. Reasons are carried in the handler failure and logged as `billing_capture_refused` with the code and reasons. The command layer sends `prerequisite_failed` bodies without fields and filters `invalid_request` fields to declared field names, so on the wire the codes are bare and `inclusion_overlap` is not visible. Both are pinned at handler level.
5. Mapping field names are checked at capture, not at `charge_binding.propose` (a 7b file).
6. The cycle check is made day by day over at most three months.
7. A missing, foreign or wrong-kind binding or policy answers the same `permission_denied` body; a binding of the scope other than the link's answers `evidence_stale`.
8. The repeat of the same candidate identifier is excluded from the live check, so an identical repeat returns the stored candidate.
9. A contract cycle change between propose and approve is refused `evidence_stale`, because the target fingerprint changes and is checked before the alignment check (the record stays pending).

## Files outside the 8a list

All are minimal edits, needed to lift the refusals and to satisfy the conditions:
- `pricingpolicyjson.go`: lift the refusals; keep the pool-share and `Source` refusals; template-only refusals; the overlap finding.
- `pricingpolicycommands.go`: remove the versioned-capture refusal; map the overlap finding.
- `pricingtemplatecommands.go`: refuse version 1 proposals with the new members.
- `chargebindingcommands.go`: move `live` to the index and narrow it (P1).
- `chargebindingcommands.go` (review P2): refuse mapping field names that no capture can use.
- `candidateseed.go` (review P1): wire the FX snapshot check into the candidate store, next to the existing FX wiring.
- `fxcapture.go` (9b): `candidateFX` gains `corrected`, which names the candidate of a corrected request.
- `fxseal_test.go`, `fxcorrection_test.go`: retire the earlier candidate in the test world before a second capture.

Tests: `chargebinding_http_test.go` (index injection), `pricingpolicyjson_test.go` (four refusal tests replaced by one), `pricingtemplate_http_test.go` (template members, capture of a versioned policy without a binding record).

## Hand mutants

45 mutants, applied one at a time and restored (`-timeout 60s -p 1`; the script lived in the author's scratchpad and was deleted). 43 were killed. They covered:
- every new refusal and each `billingUse` term;
- the v10 label and `RateIn`;
- the usage member and the live index (narrowing, supersession, except);
- the period checks (cycle, start, one month, wiring);
- the single-run check (standing, account filter);
- the live wiring, `Sellable`, quanta, template, in force, link and binding identity, field names;
- the not-sold netting;
- the empty outcome, usage kind, inclusion and alias fields;
- the overlap finding and mapping, the pool-share basis, template aliases and version 1 members.

Two survived, each masked:
- the `fxConverts` refusal in `captureBillingLocked`: a v10 scope's target currency is the billing-profile currency, so the case is not reachable through the command, and the `billingUse` FX term refuses the same input (killed);
- the template inclusion term in `parseTemplateSpec`: the specification check refuses the same template later, and prepare still answers 422.

## Not verified

- the full server suite;
- operating systems other than macOS (linux/386 is vetted, not tested);
- 8b: charge approval, ERP and issuance of v10, the candidate read, `claimable[]`, and the formula impact;
- independent review.

## Residuals

- The version 1 capture path stays outside R10 to R23 (decision 1).
- Refusal reasons are not visible in HTTP bodies (decision 4).
- `fields` keys are not validated at mapping proposal (decision 5).

## Step 8a review outcome

The independent review returned CHANGES REQUIRED with two blocking findings. Both are corrected in the amended step 8a commit.

- **P1, R23 on the legacy path.** The version 1 capture bypassed the one-live-candidate rule.
  - Root decided that R23 applies to the legacy path in full, version 1 against version 1 included, because two live candidates for one contract and period are a double charge whatever the schema.
  - The legacy `pricing_policy.capture` now asks `live` for the contract and the binding window, excluding the same candidate identifier. A live candidate is refused `revision_conflict`.
  - The check runs after the formula and FX bindings, so their refusals keep priority (`candidatepricing.go`, `captureBillingLocked`; `errCandidateLive` mapped in `candidatecapture.go`, `capture`). It applies to every command capture; seeds and fixtures without input eligibility do not reach it.
  - Seeded records are not exempt: the sample candidate `sample-charge-01` blocks a second capture of its period.
  - Tests that captured a second candidate for the same period now show the refusal. They retire the first candidate in the test world (`retireCandidate`) before the second capture. `captureHTTPWorld` retires the seeded candidate.
  - `TestR23HoldsAcrossTheLegacyAndBillingPaths` covers four cases: two legacy captures, the seeded candidate, billing then legacy, and legacy then billing.
  - A versioned policy starts after today, while the legacy binding covers a past period, so the two paths cannot capture the same period through commands. The cross-path cases therefore place the other path's candidate in the index directly.
- **P2, field names at proposal.** `parseChargeBinding` refuses a mapping field other than `class`, `quantity`, `sku`, `service` or `group`, and refuses a mapping without a `class` field (`chargebindingcommands.go`).
  - `TestTheChargeBindingProposalRefusesFieldsNoCaptureCanUse` covers the proposal check.
  - The capture check is kept for mappings recorded before step 8a. `TestACaptureRefusesARecordedMappingWithAFieldItDoesNotKnow` covers it.
  - `TestChargeBindingAndLinkRecordSizes` now sizes the largest mapping with all five fields.
- **Accepted decisions.**
  - Decisions 2, 7 and 9 are accepted.
  - The exemption of a windowed flat rule whose window does not meet the period is accepted.
  - Decision 4 is accepted on one condition for the step 10 screens: a read or prepare must return the `billingRefusal.reasons` codes, so that the operator can see why a capture was refused.
- **7b P1.** The narrowed `live` (index only, linked runs on relink) resolves the step 7b P1 condition.
- **Masked mutant survivors.**
  - The `fxConverts` refusal in `captureBillingLocked` is masked by the `billingUse` FX term. `TestV10IsOnlyUsedWithItsMembersAndNeverMistaken` (a real FX binding with a KRW profile) pins that term.
  - The template inclusion term in `parseTemplateSpec` is masked by the later specification check. The "an inclusion" case of `TestPricingTemplateHTTPRefusals` pins it.
- **FX snapshots in R23 (root decision, option 1).**
  - The index records the candidate's FX snapshot.
  - A candidate does not count as live while its snapshot is withdrawn, stale or awaiting its recheck, because it cannot be approved then. `live` reads the state through the usable FX registry (`fxRetired` in `candidatecapture.go`). If FX is unusable, or the snapshot cannot be read, the candidate counts as live.
  - So the HYB-209 8b recapture after a rate change passes R23.
- **R23 backstop.** A stale or recheck-pending snapshot can clear back to released after an unchanged recheck, and then both candidates exist.
  - Two released snapshots then cover the same FX need, so binding FX is ambiguous. Both candidates are refused as charge subjects, a request for either is refused `evidence_stale`, and a further capture is refused `prerequisite_failed`.
  - Once one snapshot is withdrawn, its candidate stops being live, and a new request for the target supersedes the earlier one, so at most one request is current.
  - `TestR23LetsARecaptureOutOfAnUnapprovableSnapshotAndOneRequestStaysCurrent` proves this, and also that a store without the FX check counts the candidate live.
- **HYB-209 9b corrections.** 9b merged first (`57939490`), and step 8a is rebased on it.
  - A candidate whose snapshot is still released stays live whatever the state of its charge request. A correction's original normally keeps a released snapshot, so the correction is exempted through the `except` argument of `live`.
  - A capture whose `corrects` names a request passes that request's candidate (`fxCandidates.corrected`, workspace-checked) and every candidate that corrects the same request (the index records `corrects`; `chargeCandidates.correcting`).
  - 9b's checks still decide whether the correction is allowed: the request must be the target's current sealed charge, the snapshot unvoided and the target the same.
  - Two corrections of one request may both be captured. Request supersession, already proved by `TestASecondCorrectionRequestSupersedesTheFirstAndOnlyOneSeals`, keeps only one of them current, which is the same backstop as for snapshots.
  - A capture without `corrects` is still refused `revision_conflict` beside the original and beside the corrections.
  - `TestR23LetsACorrectionOfTheCurrentRequestThroughAndRefusesAPlainSecondCapture` covers this. `TestACorrectionWithoutAKnownSnapshotIsRefused` now shows the plain capture refused before it retires the original in the test world.
- **Residual.**
  - No command retires a candidate. After a legacy capture, a new capture of the same contract and period, for example on newly published input, needs the policy version to be revoked or superseded first.

## Step 8a re-review outcome

Bounded independent re-review of aa1d4d47: APPROVE. P1 (R23 on the legacy command path after the formula and FX bindings, seeds not exempt), the root option (1) rule with its backstop (a cleared stale snapshot makes the FX binding ambiguous; overlapping live links are refused, so two live candidates share one financial target and request supersession keeps one current), the 9b correction exemption (workspace-scoped, limited to the corrected request's candidate and sibling corrections) and P2 are sound, and the test edits weaken no assertion. Conditions: a future retire or revoke command brings its own R23 tests; if snapshot or link rules ever allow overlapping windows with different targets for one contract, `financial_charge.request` adds an R23 `live` recheck.

# Step 8b. Billing use of candidate v10 and the claim projection

## Change

- **Seal** (`formulacandidate.go:166`). `sealable` accepts v10 under its own label, only through `chargeCandidates.billing` (`approvalproducer.go:103`, wired in `candidateseed.go:46`). The check is `billingEnvelope` (`financialsubject.go:88`):
  - it rebinds by the recorded policy version: `CheckEvidence` over the candidate period, the same digest, proposal and approval (`sameVersion`, `:84`), and the same template;
  - the mapping in force for the period must be the recorded link reference;
  - it re-rates the recorded input with `RateIn` and compares the v10 envelope byte for byte.

  Like `formulaEnvelope` and `fxEnvelope`, a v10 candidate enters `sealable` only after rebind, re-rate and byte comparison. Issuance goes through `sealedResult` unchanged (`financialissuancesource.go:72` compares the sealed label with the envelope schema). `preservationseal.go` and `financialissuancesource.go` needed no edit.
- **Charge subject** (`financialsubject.go:161`, `:189`, `:210`).
  - `financialEvidenceLocked` admits `hb_charge_candidate_v10`.
  - A v10 candidate's evidence is rebuilt by `billingEvidenceLocked` (`:64`). It checks the recorded version (`sameVersion`) and reads the recorded mapping record. `billingCapture` then rederives the binding use: the link, the mapping in force, R12, R23, `Sellable`, the quanta and the template.
  - The v10 members are restored on the rebuilt input by `billingMembers` (`:55`), which capture now shares (`candidatepricing.go:155`).
  - A superseded version re-rates only while the period lies inside its shortened window. A revoked version always answers `errCandidateConflict`.
- **Rate** (`evidencerestrict.go:93`). `chargeRater.Rate` treats a v10 envelope or v10 input as labelled. It refuses it like the v8 and v9 labels, so a v10 candidate is never re-rendered as v7.
- **Formula impact** (`formulaimpactrun.go:163`). `rateUnderImpact` rates with `RateIn` and the recorded period when the input carries one, as capture does.
- **Claim projection** (`candidateread.go`).
  - The candidate detail gains `not_sold` and `claimable` (`:115`, `:116`), filled by `candidateClaimable` (`:195`, called at `:457`).
  - Its rows carry the HYB-215 4.2 members.
  - Component and instance come from the first approved claims revision covering the period (`claimRuleScopes`, `:161`). A rule bound by none or by two components is `unmapped`.
  - The OpenAPI description of the candidate read names both arrays (`:476`).

## Conditions

| Condition | Where |
| --- | --- |
| Design 7.5 and step row 8b: re-rating paths including `formulaimpactrun.go` | `formulaimpactrun.go:163`; `TestTheFormulaImpactRatesAV10InputLikeCapture` |
| Charge subject, issuance source and seal accept v10 | `financialsubject.go:161`, `:189`, `:210`; `formulacandidate.go:166`; `TestAV10ChargeSealsUnderItsLabelAndReRatesByTheRecordedVersion`, `TestAV10ChargeReachesTheIssuanceSourceInItsSourceCurrency` |
| Re-rating by the recorded version inside the shortened window; outside, `errCandidateConflict`; revoked, always `errCandidateConflict` | `financialsubject.go:64`, `:84`, `:88`; first test above (successor from 2027-01-01: December re-rates and seals, January answers `errCandidateConflict`; revocation answers `errCandidateConflict` and is not sealable) |
| HYB-207 step 10: v10 enters `sealable` only through rebind, re-rate and byte comparison, under its own label; `Rate` refuses other labels | `financialsubject.go:88`; `evidencerestrict.go:93`; `TestTheV10SealAndRateRefuseEveryOtherShape` (a v10 input under the v7, v8 and v9 labels, a re-rating that differs from the bytes, a mapping version not in force, no wiring, an unusable pricing journal; `Rate` refuses a v10 input under a v7 or empty label and a v7 input under the v10 label) |
| HYB-207 step 10: issuance through `sealedResult`, positive case and stale after the final approval | `financialissuancesource.go:72` (unchanged); `TestAV10ChargeReachesTheIssuanceSourceInItsSourceCurrency`, `TestAPolicyChangeAfterTheFinalApprovalRefusesTheV10IssuanceSource` (`evidence_stale`) |
| 8a D4: the step 10 screens can show `billingRefusal.reasons` | Not added in 8b; see decision 1 |
| HYB-209 9d: converted document path | v10 is unconverted: capture refuses FX with v10 (`fx_with_v10`), so a v10 candidate keeps the source-currency document path. The issuance test reads net `15.00` USD |
| HYB-215 4.2 `claimable[]` members and row rules | `candidateread.go:195`; `TestTheClaimProjectionFollowsTheRowRules`, `TestTheCandidateDetailCarriesTheClaimProjection` |
| Another workspace's candidate is not found | `TestTheCandidateDetailCarriesTheClaimProjection`: the same 404 as a missing candidate; another workspace's rule map is never applied |

Row rules, with references in `candidateread.go`:

- Usage rows (`:242`) are one per `csp_usage` or `licence` line with a `rated` or `passed_at_cost` charge. They use `source` mode, the row identifier `usage:<line>`, and the line's currency. Quantity and amount are the net values including netted members. `cap_quantity` and `cap_amount` equal them.
- The fingerprint (`:256`) is a normalized digest of provider, account scope, period, class, SKU, service and usage.
- Covered, basis and not-sold lines (`:213` to `:219`) and netted absorbed lines produce no row.
- A negative net cost marks the row as `credit` and `unmapped` (`:262`, `:263`).
- Rule-level rows have the identifier `rule:<rule>`, use `interval` mode, the instance `<instance>.rule`, quantity 1, and the result currency.
  - A row appears for every rule with rule-level terms (flat, basis fee, minimum, maximum, discounts; `claimRuleLevel`, `:191`) or with a charge outside usage rows. Fee lines (`service_fee`, `other`) count toward their rule (`:268`).
  - The amount is signed, and `credit` is set when it is negative.
  - Rows follow policy order, then extra rules in sorted order. A rule with no charge in the period carries `0`.

HYB-215 step 6a depends on 8b for `candidateread.go` (`claimable[]`) and the `financialsubject.go` read (HYB-215 design, section 8). 8b emits the 4.2 members and leaves judgment, reservation and deterministic identifiers across restart to 6a.

## Decisions for the reviewer

1. D4: no read or prepare belongs naturally in 8b. A refused capture creates no candidate, so there is nothing for the candidate read to carry. A capture prepare (dry run) returning the reasons, or a `reasons` field in the `prerequisite_failed` body, belongs to step 10 or a follow-up ticket. The condition stays open for the step 10 screens.
2. The v10 evidence rebuild for the charge subject rederives the binding use through `billingCapture`. The seal and issuance check (`billingEnvelope`) does not repeat R23 and the link checks. It rebinds by the recorded version, checks the mapping reference in force and the template, and compares the re-rated bytes. R23 and the link are capture-time and approval-time facts that the subject check repeats.
3. `sameVersion` compares the digest, proposal and approval, not `State` and `Until`. Inside its shortened window, a superseded record differs from the recorded record only in those two fields.
4. The claim projection is emitted for every candidate schema, not only v10, because the 4.2 rows follow from the rating result. The period of a pre-v10 candidate is `From` to `To` plus one day.
5. Charge approval and ERP final preparation are reached through the existing paths once the subject and seal accept v10, with no changes to their files.

## Files outside the 8b list

These are minimal edits, needed to wire the v10 check:
- `approvalproducer.go`: the `billing` field of `chargeCandidates` (`:103`);
- `formulacandidate.go`: the v10 case of `sealable` (`:166`);
- `candidateseed.go`: wiring `billingEnvelope` (`:46`);
- `candidatepricing.go`: capture uses the shared `billingMembers` (`:155`), with no change in behavior;
- `approvalproducer.go`: `candidateAmount` and `candidateAmountAdd` (`:545`, `:557`). The source rules allow the `decimal` import only in listed files, so the claim projection's exact sums live here rather than widening the allowlist to `candidateread.go`.

Tests:
- `candidatebilling_http_test.go`: the 8a assertion that the subject refuses v10 is reversed;
- new `candidatebillinguse_test.go`.

## Validation

On macOS, at the 8b revision rebased on `f106819e`:
- `gofmt -l` is clean; `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet ./apps/api/server` pass.
- First `-race -count=1 -timeout 60m` run, over the billing, capture, candidate, pricing, seal, issuance, formula, FX, subject, document, approval, correction, claim, OpenAPI, impact, evidence, ERP and final tests:
  - the only failure was the known `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477);
  - the guard set failed `TestSourceRules` on the `decimal` import in `candidateread.go`. The fix moves the arithmetic into `approvalproducer.go`, which is in the allowlist (see files outside the list).
- Second `-race -count=1` run, after that fix and the added rule-level and foreign-map assertions: the candidate, billing, v10, claim, impact and OpenAPI tests, together with the guard set (`TestProposalStoresCoverEveryProposingNamespace`, `TestOneServerClock`, `TestIntegrationActorsAndEffectsAreConfined`, `TestGrantChangesHaveFixedCallSites`, `SourceRules`), pass.

## Hand mutants

28 mutants were applied one at a time and restored (`-timeout 60s -p 1`; the script lived in the author's scratchpad and was deleted). All 28 were killed. They covered:
- the v10 case of `sealable` (forced true, forced false);
- each `billingEnvelope` term: version, template, mapping reference in force, byte comparison;
- `sameVersion` in the evidence rebuild, and its digest and approval terms;
- the subject's v10 schema admission and the member restore;
- both `Rate` label terms and the impact `RateIn`;
- the claim projection: the covered, basis and not-sold skips; the credit `unmapped` state; the usage and rule-level sign; the `.rule` suffix; fee-line routing; the flat term of `claimRuleLevel`; the exactly-once mapping count; the approver requirement; netted members; duplicate usage lines; rule-level rows without charges.

## Not verified

- the full server suite;
- operating systems other than macOS (linux/386 is vetted, not tested);
- step 9 examples and step 10 QA;
- independent review.

## Residuals

- D4 refusal reasons remain invisible to the screens (decision 1).
- 7a and 7b residuals that the 8b row did not cover (the settings reservation hardening, paging of detail versions and links) remain open.
- Claimable rows are provisional until HYB-215 step 6a judges and reserves them; identifiers across restart are 6a's.

## Step 8b review outcome

Independent financial, tenant and public-contract review of 463ad402: APPROVE WITH CONDITIONS. Decisions 2 (no R23 or link recheck at seal and issuance, because approval rebuilds through `billingCapture` and issuance calls `sealable` again) and 3 (`sameVersion` ignores State and Until, because `CheckEvidence` refuses revoked versions and periods past a superseded version's end) are sound; the claim projection is tenant-safe and its signs and netting are correct; `claimable` for older schemas is additive.

P2 applied by root: `claimRuleScopes` maps nothing while the claims journal is not usable, so every row reads `unmapped`, tested with a failed journal and a mutant removing the gate (killed).

| Condition | Step | Requirement |
| --- | --- | --- |
| R1 | HYB-215 6a | Capture uses `claimsTermsCurrent` and the R1 approver rule; the projection is never reservation input without that check |
| R2 | before corrections are wired | A non-FX correction recapture of a sealed v10 month is refused by R23; exempt `corrects` captures for v10 as in HYB-209 9b, or record the residual |
| R3 | when templates gain windows | A v10 impact rerun crossing a template window gets its own test |
| D4 | HYB-481 step 5 | Capture refusal reasons reach the screens through a prepare or the `prerequisite_failed` body |
