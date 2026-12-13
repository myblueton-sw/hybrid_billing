---
type: Design
title: HYB-492 S6.4a FX on the charge (server)
description: Design note for step S6.4a (HYB-528). It records why capture refuses FX on a v10 charge today, the smallest change that converts a v10 charge through a released FX snapshot and records the snapshot, where the FX step appears in the charge explanation, how cost, charge and FX difference stay separate, and the files and owner decisions the change needs. Design only; independent design review is pending.
status: draft
ticket: HYB-528
updated: 2026-12-13
tags: [HYB-528, HYB-492, fx, capture, candidate-v10, charge-explanation]
sources:
  - resource: design.md
  - resource: ../../contracts/billing/source-pricing-and-cost-obligations.md
  - resource: ../../ui/screen-binding-register.md
  - resource: ../HYB-205/review.md
  - resource: ../HYB-481/demo-walkthrough.md
  - resource: ../../../apps/api/server/candidatecapture.go
  - resource: ../../../apps/api/server/candidatepricing.go
  - resource: ../../../apps/api/server/approvalproducer.go
  - resource: ../../../apps/api/server/fxcapture.go
  - resource: ../../../apps/api/server/fxseal.go
  - resource: ../../../apps/api/server/fxdocument.go
  - resource: ../../../apps/api/server/fxrecheck.go
  - resource: ../../../apps/api/server/fxsnapshot.go
  - resource: ../../../apps/api/server/fxapproval.go
  - resource: ../../../apps/api/server/financialsubject.go
  - resource: ../../../apps/api/server/billrunexplain.go
  - resource: ../../../apps/api/server/billrunexplainopenapi.go
  - resource: ../../../apps/api/server/billrunread.go
  - resource: ../../../modules/fx/convert.go
  - resource: ../../../modules/fx/state.go
  - resource: ../../../modules/pricingpolicy/registry.go
---

# HYB-492 S6.4a FX on the charge (server)

Step S6.4a of [design.md](design.md) (`design.md:996-1005`), sub-ticket HYB-528, branch `feat/HYB-492-6-fx-charge` from `origin/main` at `0efb8004`, machine `macbook_pro`. The step's review class is financial and public contract, with independent design review before code (`design.md:1004`, `design.md:675`). This note changes no source code.

## 1. Requirements

| ID | Requirement | Source |
|---|---|---|
| A1 | Capture with FX succeeds against an approved snapshot and records it. | `design.md:1001` |
| A2 | Cost, charge and FX difference stay separate (binding register R01, SP-03). | `design.md:1002`; `screen-binding-register.md:75`; `source-pricing-and-cost-obligations.md:58-69` |
| A3 | FX approval remains four-eyes. | `design.md:1003`; OD-4 at `design.md:94` |
| A4 | The FX step appears in the trace, and the explanation shows "FX: none, or the recorded snapshot and rate". | `design.md:999`, `design.md:512` |
| A5 | Margin uses the recorded snapshot only, never a current rate, and is absent across currencies. | `design.md:308-314`, `design.md:1221` |
| A6 | SP-03: conversion at the contract stage after provider-currency cost work; billing and prepay rates are separate snapshot versions; an FX change after approval needs recalculation and reapproval; issued documents never change rate. | `source-pricing-and-cost-obligations.md:62-67` |

## 2. What exists today

**FX capture exists for the legacy (version 1 policy) path.**
- `pricing_policy.capture` sends a version 1 policy to `capture` and a versioned policy to `captureVersioned` (`candidatecapture.go:171-175`).
- The legacy path binds FX after formulas (`candidatepricing.go:164-172`). `bindFX` converts only when the billing-profile currency differs from the policy currency (`fxcapture.go:62-78`).
- `fxCandidates.bind` looks for exactly one released snapshot that holds the capture need `{billing, source, target, customer, contract, period last day}` (`fxcapture.go:80-83`, `:107-153`).
  - Two candidates refuse `fx_snapshot_ambiguous`; none refuses `fx_snapshot_not_released` (`evidence_stale`).
  - An unapproved feed rate refuses `unapproved_feed_rate` unless the provider is synthetic.
- At capture, `chargeCandidates.capture` rates in the policy currency and then converts the rated charges (`approvalproducer.go:244-252`). It stores the conversion in `FXResult` and the snapshot in the record's `use.snapshot` (`approvalproducer.go:253`, `:263-265`).
  - `conversion` converts every rated charge line through `ConvertCharges` (`fxcapture.go:174-216`). A held entry refuses `fx_line_held`; anything else that is not converted refuses `fx_not_converted`.
- The legacy FX candidate is labelled `hb_charge_candidate_v9` (`fxcapture.go:17`, `approvalproducer.go:324-326`).
- Reads repeat the recorded conversion as `converted_total`, `converted_currency` and `fx_snapshot`: the candidate read (`candidateread.go:29-31`, `:344-346`) and the bill-run row (`billrunread.go:32-34`, `:283-285`).

**FX on a v10 charge is refused, and the refusal is not reachable through the command.**
- `fx_with_v10` is `billingFX` (`approvalproducer.go:392`). `captureBillingLocked` returns it when the input converts on the v10 path (`candidatepricing.go:154-161`).
- `billingUse` also refuses any v10 input with `FX` (`approvalproducer.go:409-411`). `capture` rejects a v10 label that fails `billingUse` (`approvalproducer.go:222-225`).
- **Why v10 refuses FX.** HYB-205 step 8a defined v10 without FX. It met the HYB-209 condition "`fxCandidateUsable` before a v10 subject is used with FX" by refusal: no v10 candidate carries a snapshot, so no FX binding is dropped (`HYB-205/review.md:1090`, `:1095`).
- **Why it is unreachable.** HYB-205 review recorded: "a v10 scope's target currency is the billing-profile currency, so the case is not reachable through the command" (`HYB-205/review.md:1154`, `:1192`). The chain:
  - A policy's currency must equal the pricing target currency (`modules/pricingpolicy/registry.go:81`, `version.go:241`).
  - The target currency comes from `scopeSourceCurrency`, which reads only legacy capture bindings and falls back to the billing-profile currency (`candidatepricing.go:98-102`, `fxcapture.go:228-262`). A v10 capture retains no capture binding (`candidatecapture.go:292-372`).
  - A v10 capture requires the counted source document's currency to equal the policy currency (`candidatecapture.go:160`).
  - So in a v10 scope with a USD source and a KRW profile, the policy currency is KRW, and capture refuses `input_review_mismatch` before FX is considered.
- The demo confirms this: "the FOCUS charge stays in USD, and FX capture with FOCUS (v10) charges is refused" (`demo-walkthrough.md:157`).

**Downstream checks name only v9 for FX.**
- `fxEnvelope` (seal re-check) requires the v9 label (`fxseal.go:10`).
- `documentBilled` (preview and issuance amounts) requires `Schema == chargeFXSchema` (`fxdocument.go:17`).
- `billingEnvelope` (v10 seal re-check) rebuilds the envelope without `FXResult` (`financialsubject.go:112`).

**Paths that already handle v10 with FX generically.**
- Financial evidence calls `fxCandidateUsable` for every schema (`financialsubject.go:164`). It rebinds FX for v10 too (`financialsubject.go:215-218`) and uses the converted amount and currency as the approval subject (`financialsubject.go:232-241`).
- The evidence re-rater (`evidencerestrict.go:93`, `:131-140`), the candidate read and the bill-run read key on `Input.FX` and `FXResult`, not on the label.
- The R23 live rule already ignores a candidate on a withdrawn, stale or recheck-pending snapshot (`approvalproducer.go:484-487`, `candidatecapture.go:222-228`).

## 3. Design

The smallest change keeps the v10 label, adds the existing FX binding to the v10 path, and makes the v10 seal, document and explanation paths carry the conversion that v9 already carries. It adds no command, right or reason.

### D1. A v10 scope prices in its source currency

`scopeSourceCurrency` (`fxcapture.go:228`) also counts the source currency of each run linked to the scope whose link window overlaps `[from, to)`. That currency is the counted input-review document's currency, the value capture compares at `candidatecapture.go:160`. Several currencies refuse, as they do today (`fxcapture.go:253-261`). With no link, the result falls back to the billing-profile currency, as today.

- **Constraint.** `Current` runs under the pricing registry's lock (`registry.go:69-77`, `journal.go:193-196`). D1 must not call `pricingpolicy.Registry.Links` or any other registry method from inside it, because that would deadlock.
  - It reads a server-side index of links (scope to run and window). The `charge_link.record` handler writes the index after `RecordLink` returns (`chargebindingcommands.go:298-306`). The index is rebuilt from `Links` once the pricing journal has replayed; replay takes targets from the journal, not from `Current` (`journal.go:194-200`).
  - The index holds derived facts only, and it is not journaled.
- **Effect.** A scope whose source and billing currencies are equal is unchanged.
  - Once a scope links a run in a different source currency, its target currency becomes the source currency.
  - An approved policy of that scope in the billing currency then no longer resolves (`evidence_stale`). A source-currency policy must be proposed and approved, with four-eyes.
  - This is a money-rule effect; see Q2.

### D2. v10 capture binds FX

In `captureBillingLocked`'s v10 branch (`candidatepricing.go:154-163`), the order becomes:

1. Keep the `formula_with_v10` refusal first.
2. Replace the `fx_with_v10` refusal with `input.FX, err = p.candidates.bindFX(input)`, the same call as the legacy path (`candidatepricing.go:170`).
3. Call `p.candidates.capture(input)`.

The binding is a billing use with no `Corrects`; `captureVersioned` passes no correction (`candidatecapture.go:275`).

### D3. The v10 billing-use check admits a billing FX binding

The FX term of `billingUse` (`approvalproducer.go:411`) becomes: refuse `FX` when `FX.Corrects` is set or the input does not convert. `capture` keeps its invariant that an input converts exactly when it carries FX (`approvalproducer.go:196`).

### D4. The label stays `hb_charge_candidate_v10`

`candidateSchema` already answers v10 before v9 when a period, template or binding is present (`approvalproducer.go:320-326`). `FX` and `FXResult` are `omitempty` (`approvalproducer.go:58`, `:82`), so the bytes and digests of existing v10 candidates do not change. A new v11 label would need every label switch to learn it (`formulacandidate.go:158-170`, `financialsubject.go:161`, `evidencerestrict.go:93`) for no behaviour gain; see Q4.

### D5. Refusal mapping in `captureVersioned`

`captureVersioned` maps errors through `billingError`, which knows only `billingRefusal` (`candidatecapture.go:232-238`, `:277-282`). D5 adds the `fxCaptureError` branch that `capture` already has (`candidatecapture.go:199-208`): log `fx_capture_refused` with the reason, then `refuse(code, reason)`.

### D6. Receipt

When the candidate converted, the `captureVersioned` outcome (`candidatecapture.go:284-288`) adds `fx_snapshot`, `fx_snapshot_digest`, `converted_total` and `converted_currency`, taken from `Input.FX` and `FXResult`.

### D7. Seal and document paths carry the conversion

- **Seal.** `billingEnvelope` (`financialsubject.go:88-117`) rebuilds `FXResult` when `Input.FX` is set.
  - It first checks `fxCandidateUsable` and that `bindFX` reproduces the recorded binding.
  - It then rebuilds through `fx.convert`, as `fxEnvelope` does (`fxseal.go:13-28`).
  - The shared helper lives in `fxseal.go`; `financialsubject.go` changes by one call.
- **Document.** `documentBilled` (`fxdocument.go:17`) accepts `chargeBillingSchema` as well as `chargeFXSchema` when `Input.FX` and `FXResult` are both present. Every other check stays.
- **Issuance.** Issuing a converted v10 charge is not verified in this step; see residual R1.

### D8. Charge explanation FX member

Each `layers[]` entry of `GET /api/v1/bill-runs/{period}/customers/{id}` gains an optional `fx` object, present only when the candidate recorded a conversion (`billrunexplain.go:45-50`, `:152-160`).

- Members come from the recorded `FXResult`, using the same keys as the preview's `fx` header (`fxdocument.go:69-87`), plus the target `currency`:
  - `snapshot`, `snapshot_digest`, `content_digest`, `use`;
  - `source_currency`, `source_total`;
  - `currency`, `amounts`, `amount_once`, `amount_difference`;
  - `fees`, `fee_once`, `fee_difference`, `total`;
  - `rate`, present when all lines share one rate: `level`, `policy`, `version`, `method`, `date`, `date_used`, `month`, `quoted_rate`, `unit`, `sales_rate`, `fee`, `quantum`, `amount_mode`.
- No current rate is read.

## 4. Trace placement and the explanation

- The rating trace already holds the source-currency rounding. Each rule's `base_amount` step rounds to the policy quantum (`modules/rating/rate.go:188`, `:277`; `basis.go:66`). FX converts the rated charges afterwards (`approvalproducer.go:229`, `:244-252`).
- The order the explanation shows is therefore:
  1. the rating trace steps, verbatim;
  2. the FX conversion, with its own rounding at the target quantum.
- `traces[].steps[]` stay the rating trace verbatim. The explanation rule says steps are "in the order the candidate's rating trace recorded, never re-sorted" (`billrunexplainopenapi.go:15`).
  - A synthetic FX step inside `steps[]` would break that rule.
  - It would also change `rating.Result`, which is part of the candidate digest.
- The FX step is the layer's `fx` member (D8), defined to follow all traces of that layer. The console numbers it after the last trace step, or shows "FX: none" when `fx` is absent.
- `x-layers` gains one sentence for `fx`. Existing members, their order and `schema: 1` are unchanged, so the contract change is additive.
- `top` already carries the conversion through the row's `candidates[].converted_total`, `converted_currency` and `fx_snapshot` (`billrunread.go:283-285`); this step does not change it.
- Layers stay visible when the viewer lacks `view_cost` (`billrunexplainopenapi.go:41`). `fx` holds charge-side figures and rate facts, not cost, so it stays with the layers.
- **Example in section 4.4.** `design.md:510-513` lists "Markup, FX, Rounding". In the actual order, rounding to the policy quantum happens inside the rating trace, before FX, and FX rounds again at the target quantum. Root may correct the example (Q6).

## 5. Cost, charge and FX difference (R01, SP-03)

| Figure | Stored in | Currency | Rounding |
|---|---|---|---|
| Cost | input lines `Lines[].Cost` (`approvalproducer.go:56`); bill-run `cost` by `candidate_input_cost` (`billrunopenapi.go:25`) | source (provider) currency; never converted | none; recorded source precision |
| Rated charge | `Result.Total`, `Result.Charges[]` | policy currency = source currency (D1) | rating: per rule at the policy quantum and mode; the quantum must equal `fx_currency_quanta` for that currency (`candidatecapture.go:339-341`) |
| Billed charge | `FXResult.Total`, `FXResult.Currency`; per line `Charges.Lines[].Total` | billing-profile currency | FX: per rated line, `exact = amount × sales_rate`, rounded to the target quantum with the entry's amount mode; `fee` rounded the same way; `total = amount + fee` (`modules/fx/convert.go:109-130`). The snapshot entry's quantum must equal `fx_currency_quanta` for the target, or the entry is held (`modules/fx/resolve.go:174-176`) and capture refuses `fx_line_held` |
| FX components | per line `AtQuoted` (at the quoted rate), `Amount` (at the sales rate), `Fee`, `Exact`, `Rate`; group `Amounts`, `AmountOnce`, `AmountDifference`, `Fees`, `FeeOnce`, `FeeDifference` (`modules/fx/types.go:344-388`, `convert.go:167-194`) | billing-profile currency | the group difference is "sum of rounded lines − round once", bounded by lines × quantum, else `ErrSelfCheck` (`convert.go:178-182`) |

- **Separate stores.** Cost, rated charge and billed charge sit in three separate places, and none overwrites another. SP-03 rule 1 holds: cost work stays in the provider currency (`source-pricing-and-cost-obligations.md:62`).
- **Margin unchanged.** The bill-run margin stays charge minus cost in the rating currency on one cost basis (`billrunread.go:287`, `billrunfigures.go:144-190`, `billrunopenapi.go:19-22`). It never uses a converted figure or a current rate, so A5 holds.
- **Approval amount.** The charge approval subject and the issued amount are the billed charge in the billing currency (`financialsubject.go:241`, `fxdocument.go:12-38`).
- **Recorded FX difference.**
  - The candidate records the selling-side FX components above. They are signed components and not subject to the positive-rate check (`source-pricing-and-cost-obligations.md:69`).
  - The explanation reports them through `fx` (D8).
  - This step converts no cost. A cost-basis conversion and the decomposition of the margin difference into cost FX, selling FX, markup and fees belong to the R01 report, S9.3 (`design.md:1112-1117`, `source-pricing-and-cost-obligations.md:64`). What counts as "the FX difference" there is Q1.
- **Realized FX difference at payment.** SP-03 rule 5 (`source-pricing-and-cost-obligations.md:66`) is out of scope.

## 6. Approvals and later changes to the snapshot

S6.4a adds or removes no approval. Five gates apply before a converted v10 charge can be invoiced:

| Gate | Four-eyes rule | Evidence |
|---|---|---|
| Rate observation | the approver is not the recorder | `modules/fx/registry.go:258` |
| FX policy version | the approvers exclude the author; the command refuses self-approval | `modules/fx/registry.go:500-504`; `fxapproval.go:204-240` |
| Snapshot release | the releaser is not the preparer; release needs an approved `StageFXSnapshot` request under the snapshot approval policy and authority limit | `modules/fx/state.go:32`; `fxsnapshot.go:171-195`; `fxapproval.go:91-112` |
| Unapproved feed rates | capture, request and release refuse them unless the provider is synthetic | `fxcapture.go:149-151`; `fxsnapshot.go:167-170` |
| Charge approval | the `StageCharge` subject carries the converted amount and currency; the author is the capture author | `financialsubject.go:241-247` |

Capture uses only a snapshot in state `released` (`fxcapture.go:101-103`, `:126`). What happens to the snapshot after capture:

- **Withdrawn, recheck pending or stale.** A rate revision makes the snapshot recheck pending and then stale (`modules/fx/state.go:157-211`); a withdrawal makes it withdrawn. Then:
  - the candidate stops being current (`approvalproducer.go:484-487`), so the bill run drops it (`billrunopenapi.go:18`), and R23 admits a recapture;
  - approval evidence refuses it through `fxCandidateUsable` (`fxrecheck.go:63-75`, `financialsubject.go:164`), so its approval is stale;
  - recovery needs a new snapshot released under four-eyes, a recapture and a new charge approval. That is SP-03 rule 6 (`source-pricing-and-cost-obligations.md:67`).
- **Corrected.** A correction that keeps the original rate (`Corrects`, `fx.UseCorrection`, `fxcorrection.go:18-52`) is not offered for v10: D3 refuses `Corrects` on v10. Corrections of converted v10 charges are residual R2.
- **Issued documents** are sealed and never re-rated to a later rate (SP-03 rule 6).

## 7. Public contract changes

| Change | Where | Additive |
|---|---|---|
| A converting v10 capture succeeds instead of being refused | `pricing_policy.capture` behaviour | Behaviour change for a case that is unreachable today (section 2); no field removed |
| Receipt fields `fx_snapshot`, `fx_snapshot_digest`, `converted_total`, `converted_currency` on converted v10 captures | command outcome (D6) | Yes |
| v10 candidate may carry `FX` and `FXResult` | candidate envelope, `GET /api/v1/charge-candidates[/{id}]` already exposes `converted_total`, `converted_currency`, `fx_snapshot` | Yes; existing v10 bytes and digests unchanged (D4) |
| `layers[].fx` object | `GET /api/v1/bill-runs/{period}/customers/{id}` and its `x-layers` rule (D8) | Yes; optional member, `schema` stays 1 |
| A v10 scope's pricing target currency follows its linked source currency | `pricing_policy.propose`, `.approve`, `.capture` behaviour (D1) | Behaviour change for scopes whose source and billing currencies differ; see Q2 |
| Declared reasons of `pricing_policy.capture` | `captureReasons` (`candidatecapture.go:29-32`), pinned in `capturereasons_test.go:17-23` | Unchanged. The existing FX reasons now also come from the v10 path. `fx_with_v10` stays declared; see Q3 |
| New commands, rights or reasons | none | — |

## 8. Tenant boundaries and journal replay

**Tenant boundaries.**
- The workspace comes from the session, as today.
  - The FX registry serves only the boot workspace; any other workspace refuses `fx_unavailable` (`fxcapture.go:85-91`, `fxrecheck.go:67-68`). This bound exists today and is unchanged.
  - Snapshot lookup, candidate keys and the explanation read are keyed by workspace (`approvalproducer.go:210`, `billrunexplain.go:162-185`).
- The D1 index is keyed by the full pricing scope, including the workspace, and is read only for that scope.
- A foreign or missing policy, binding or review keeps its existing indistinguishable refusals (`candidatecapture.go:243-266`).

**Journal replay.**
- **Not journaled.** Charge candidates are still in memory and not journaled (HYB-205 residual F4, `HYB-205/design.md:193`, `:319`). S6.4a journals nothing new.
- **Replay of the FX state.** The FX journal replays snapshots, approvals and releases (`fxjournal.go`). A released snapshot's content is fixed by `ContentDigest`, so re-rating reproduces the same `FXResult`:
  - the seal checks of D7;
  - the evidence re-rater (`evidencerestrict.go:136`);
  - the financial evidence check (`financialsubject.go:234`).
- **D1 index.** It is derived and is rebuilt from `Links` after the pricing journal replays (D1). During replay the pricing registry takes targets from the journal (`journal.go:194-200`), so replay does not depend on the index.

## 9. Test plan

Server tests use synthetic data: a USD source, a KRW profile and an installation quanta table holding USD 0.01 and KRW 1.

1. **Happy path (A1).** A v10 scope with a USD source and a KRW profile is captured with one released billing snapshot.
   - The receipt carries the D6 fields.
   - The candidate is labelled v10 with `FX` and `FXResult`.
   - `use.snapshot` is set.
   - `converted_total` equals the sum of line totals.
2. **Refusals on the v10 path.** One case each:
   - FX disabled: `fx_unavailable`;
   - two released snapshots holding the need: `fx_snapshot_ambiguous`;
   - none released: `evidence_stale` with `fx_snapshot_not_released`;
   - an unapproved feed rate with a non-synthetic provider: `unapproved_feed_rate`;
   - a held entry (quantum mismatch): `fx_line_held`;
   - formulas: `formula_with_v10`, which keeps priority.
3. **Unchanged cases.**
   - A v10 scope with equal source and billing currencies captures with no FX and the same digest as on `main`.
   - Legacy v9 capture is unchanged.
   - `TestV10IsOnlyUsedWithItsMembersAndNeverMistaken` is updated: v10 with a billing FX binding is accepted; v10 with `Corrects` and v10 with FX on a non-converting input are refused.
4. **D1 currency.**
   - `Current` returns the linked run's source currency.
   - Several source currencies refuse.
   - With no link, the result falls back to the billing currency.
   - No deadlock: a test proposes and approves a policy after a link exists.
   - The index survives a restart (rebuilt after pricing replay).
5. **Separation (A2, A5).**
   - Bill-run `charge` and `margin` stay in USD from `rating_total` and `candidate_input_cost`.
   - The row candidate repeats `converted_*` and the snapshot.
   - The charge approval subject is the KRW total.
6. **Rounding.** A property test over many lines, against the existing fx property tests (`modules/fx/charges_property_test.go`):
   - each line total equals amount plus fee;
   - the group totals equal the line sums;
   - `|amount_difference|` and `|fee_difference|` are at most lines × quantum.
7. **Lifecycle (A3, A6).**
   - Withdraw the snapshot after capture: the candidate leaves the bill run, approval evidence refuses it, and R23 admits a recapture.
   - Mark the snapshot stale: the same three outcomes.
   - Snapshot release by its preparer: `self_approval_denied`.
8. **Seal and document.**
   - `sealable` accepts the converted v10 envelope and refuses it if any of these changed: a converted total, the snapshot digest, a missing `FXResult`, or a withdrawn snapshot.
   - `documentBilled` returns the KRW lines.
   - The financial preview shows the FX header for a v10 charge.
9. **Explanation (A4).**
   - `layers[].fx` is present with the D8 members for a converted candidate and absent otherwise.
   - `traces` are byte-identical to the candidate read.
   - The layer stays visible with lines withheld.
   - The OpenAPI document lists `fx` in `x-layers`.
10. **Pins.** `capturereasons_test.go` is unchanged. Note: it already fails on `main` for unrelated declared reasons (`s6-1a.md`, residual R5).

## 10. Files

**Within the allowed files.**

| File | Change |
|---|---|
| `apps/api/server/fxcapture.go` | D1 `scopeSourceCurrency` reads the link index |
| `apps/api/server/fxseal.go` | D7 shared helper that re-derives `FXResult` for a v10 envelope |
| `apps/api/server/fxdocument.go` | D7 `documentBilled` accepts v10; D8 the `fx` member builder (header plus `currency`) |
| `apps/api/server/candidatecapture.go` | D5 refusal mapping; D6 receipt fields |
| `apps/api/server/fx*_test.go`, `candidatecapture*_test.go` | tests 1-8 |
| `apps/api/server/openapi.go` | no change expected; the capture command document comes from the catalogue |

**Outside the allowed files (flagged for root).** The step cannot meet A1 and A4 without these.

| File | Change | Why |
|---|---|---|
| `apps/api/server/candidatepricing.go` | D2: bind FX on the v10 branch instead of refusing | the refusal lives here (`candidatepricing.go:154-161`) |
| `apps/api/server/approvalproducer.go` | D3: the `billingUse` FX term | backstop refusal (`approvalproducer.go:411`) |
| `apps/api/server/financialsubject.go` | D7: one call in `billingEnvelope` | the v10 seal drops `FXResult` (`financialsubject.go:112`) |
| `apps/api/server/chargebindingcommands.go`, `pricingjournal.go` | D1 link index write and rebuild | `Current` cannot call the registry under its lock |
| `apps/api/server/billrunexplain.go`, `billrunexplainopenapi.go` | D8 `layers[].fx` and the `x-layers` sentence | the explanation read and its contract live here |
| `apps/api/server/candidatebillinguse_test.go`, `candidatebilling_test.go`, `billrunexplain_test.go`, `financialsubject_test.go` | tests 3, 8, 9 | existing pins of the v10 FX refusal and the explanation |

No module changes are needed: `modules/fx` and `modules/pricingpolicy` stay as they are. Each file stays under 1,500 lines.

## 11. Open questions

| ID | For | Question | Proposal |
|---|---|---|---|
| Q1 | owner (HYB-501 money rules) | Which recorded components make up "the FX difference" reported beside cost and charge? Choices: (a) sales-rate spread `amount − at_quoted`; (b) the FX fee; (c) the rounding difference; or a combination. | Record all three as recorded now; let S9.3 define the reported decomposition. S6.4a computes no new money figure. |
| Q2 | owner (HYB-501) and root | D1 makes a v10 scope with differing currencies price in its source currency. An approved billing-currency policy of such a scope then stops resolving and needs a new four-eyes approval. Is a source-currency pricing policy the intended contract stage (SP-03 rule 1)? | Yes, matching the legacy v9 rule; no such scope exists in the demo today. |
| Q3 | root | `fx_with_v10` becomes unreachable. Keep it declared, which is additive, or retire it, which is a contract removal that the console maps (`HYB-481/step5b-design.md:311`)? | Keep it declared in S6.4a; retire it in a later contract cleanup. |
| Q4 | root | Keep the v10 label for converted v10 charges (D4), or add v11? | Keep v10; existing bytes are unchanged and no consumer needs the label to tell. |
| Q5 | root | Widen the step's allowed files to the section 10 list, or split D1 and D8 into their own steps? | Widen; each listed file changes by a few lines. |
| Q6 | root | Correct the section 4.4 example order to "Base, Markup, Rounding (policy quantum), FX (target quantum)"? | Yes, in the HYB-492 design addendum. |
| Q7 | root | `captureVersioned` ignores a supplied `corrects` field (`candidatecapture.go:275`). Refuse it on v10? | Out of scope; keep as residual R2. |
| Q8 | owner | Bill-run `charge` stays the rated total in the source currency, while the approval and the invoice use the billing currency. Show the billed total as the row's charge? | Keep the current read rule (`billrunopenapi.go:19-22`); S6.4b and S9.3 present the billed total. |

## 12. Residuals

- **R1 issuance.** Issuing a converted v10 charge (`financialissuancesource.go:66` and the issuance packet) is not verified here; S7.1 must cover it.
- **R2 v10 corrections.** Corrections of converted v10 charges are not available; S7.2 and S7.3 own corrections.
- **R3 single FX workspace.** FX serves only the boot workspace (unchanged).
- **R4 candidate persistence.** Candidates are still in memory (F4).

## 13. Review record

| Round | Reviewer | Scope | Outcome |
|---|---|---|---|
| 1 | pending (independent financial and public-contract design review) | this note at its commit | — |

Verification: UNVERIFIED. No code was changed or run for this note. The line references were read at `0efb8004`.
