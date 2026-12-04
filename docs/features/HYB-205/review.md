---
type: Review
title: HYB-205 review and verification record
description: Records the verification of HYB-205 step 1, netting of the lines of one usage in modules/rating before rating, with literal tests, property tests, server runs and hand mutants; later steps append their own sections.
status: draft
ticket: HYB-205
updated: 2026-12-04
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
