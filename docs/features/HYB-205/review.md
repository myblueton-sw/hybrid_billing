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
