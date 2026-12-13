---
type: Design
title: HYB-492 S6.4a FX on the charge (server)
description: Design note for step S6.4a (HYB-528). It records why capture refuses FX on a v10 charge today, the smallest change that converts a v10 charge through a released FX snapshot and records the snapshot, where the FX step appears in the charge explanation, how cost, charge and FX difference stay separate, and the files and owner decisions the change needs. Design review round 1 (F1 to F10) and the bounded re-review finding B1 are folded in, and the owner decided Q1, Q2 and Q8 on 2026-12-13. Round 3 amends the D1 effectiveness rule after the implementation probe. Design only.
status: stable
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
  - resource: ../../../modules/normalize/types.go
  - resource: ../../../apps/api/server/chargebindingcommands.go
  - resource: ../../../apps/api/server/pricingpolicycommands.go
  - resource: ../../../apps/api/server/financialpreview.go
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

The smallest change keeps the v10 label, adds the existing FX binding to the v10 path, and makes the v10 seal, document and explanation paths carry the conversion that v9 already carries. It adds no command or right. It adds one reason, `source_currency_mixed` (D1).

### D1. A v10 scope prices in its source currency

`scopeSourceCurrency` (`fxcapture.go:228`) also counts the source currency of the v10 runs that price the scope. Legacy capture bindings are read as today. With no qualifying run, the result falls back to the billing-profile currency, as today.

- **Which runs count (review F2).** Links accumulate in the pricing registry and cannot be removed.
  - A linked run counts only while it is the effective run of its count key: `Effective().Run` is the run, and `Standing` is `Counted` or `OriginalsUnavailable` (root decision (b), round 3).
  - `OriginalsUnavailable` is admitted because a restart leaves `p.sources` empty, and normalize then reports the effective run as `originals_unavailable` with `Usable` false. The implementation probe showed this; the earlier rule (`linkRun`'s `Standing == Counted` and `Usable`) made every such scope fall back to the billing currency after a restart.
  - Every other standing (held, rejected, not counted) still excludes the run, so such a run never prices the scope.
  - Its link window must overlap `[from, to)`.
  - A run that is re-linked, recounted or superseded therefore stops counting without removing its link.
  - Two effective runs of the scope in the window (for example two accounts) both count. One currency gives that currency; more than one refuses (below).
- **Where the currency comes from (review F1).** The currency comes from the journaled normalized run, not from the input-review document or `p.sources`.
  - The input-review document currency is typed in later. `p.sources` is not restored at restart.
  - The value used is the set of currency keys of `p.normal.Run(ws, run).Spec.Expected[costField]` (`modules/normalize/types.go:210-219`).
  - `costField` is the run target's single cost field whose basis is billed, as in `costField` (`inputreviewcounted.go:171-188`); v10 capture accepts only the billed basis (`candidatecapture.go:160`).
  - The capture check of the counted document's currency against the policy currency stays as the backstop (`candidatecapture.go:160`).
- **Mixed currencies (review F7).** Today a mixed set returns `errCandidateInvalid` (`fxcapture.go:261`). The commands map that to a generic `invalid_request` (`pricingpolicycommands.go:35`), which tells the user nothing.
  - D1 returns a dedicated sentinel instead. `pricingPolicyError` maps it to `prerequisite_failed` with the reason `source_currency_mixed`.
  - The reason applies to `pricing_policy.propose`, `.approve` and `.capture`, because all three resolve the target.
  - **Declared on all three (re-review B1).** The command framework keeps only declared reasons (`modules/commands/execute.go:420-421`, `modules/commands/reasons.go:37-47`). Today only capture declares any (`pricingpolicycommands.go:283-287`). D1 therefore:
    - sets `Reasons: [source_currency_mixed]` on `pricing_policy.propose` and `.approve`;
    - adds the reason to `captureReasons` on `.capture`.
    - Each command's OpenAPI entry then lists its declared reasons; for propose and approve that list is new.
  - **Mapping order.** In `pricingPolicyError`, the sentinel is tested before the `errCandidateInvalid` case (`pricingpolicycommands.go:35`). A wrapped error that matches both then still answers `source_currency_mixed`.
  - The legacy path produces the same reason for the same condition.
- **Link index and locks (review F3).**
  - `Current` runs inside the pricing registry's lock (`modules/pricingpolicy/registry.go:69-77`, `journal.go:193-196`). It must not call `Links` or any other registry method, because the mutex is not reentrant.
  - D1 therefore reads a server-side link index. The index maps the pricing scope (workspace included) to `{run, from, to}`. It holds no currency or standing; both are read live from the normalize registry.
  - **Lock order:** domain lock, then pricing registry, then normalize registry or index. The index has its own mutex, held only to copy entries out, and never held while calling anything else. The normalize registry never calls into pricing. Reading a run's effective standing inside `Current` may record `OpSupersede` in the normalize journal; the locks are still always taken pricing first, then normalize, and nothing calls back into pricing.
  - **Serialization:** every command runs under the domain write lock (`commands.go:225-227`). Index writes therefore never race a capture or a propose. Reads that resolve pricing evidence also take the exclusive domain lock (S2.2 addendum, `design.md:1252`).
  - **Construction:** every `normalizedCharges` constructor creates the index empty (`approvalnormalized.go:158`). `newPricingPolicies` (`candidatepricing.go:104-114`) and the pricing journal open rebuild it from `Links` once replay ends (`server.go:516`). Replay takes targets from the journal, not from `Current` (`journal.go:194-200`). After a successful `RecordLink` (`chargebindingcommands.go:298-306`), the `charge_link.record` handler appends the new link.
  - The index is derived and is not journaled.
- **Effect.** A scope whose source and billing currencies are equal is unchanged.
  - Once a scope has an effective run in a different source currency, its target currency becomes the source currency.
  - An approved policy of that scope in the billing currency then no longer resolves (`evidence_stale`). A source-currency policy must be proposed and approved, with four-eyes.
  - This is a money-rule effect; see Q2. In the walkthrough, the link must come before the policy proposal.

### D2. v10 capture binds FX

In `captureBillingLocked`'s v10 branch (`candidatepricing.go:154-163`), the order becomes:

1. Keep the `formula_with_v10` refusal first.
2. Replace the `fx_with_v10` refusal with `input.FX, err = p.candidates.bindFX(input)`, the same call as the legacy path (`candidatepricing.go:170`).
3. Call `p.candidates.capture(input)`.

The binding is a billing use with no `Corrects` (D5).

### D3. The v10 billing-use check admits a billing FX binding

The FX term of `billingUse` (`approvalproducer.go:411`) becomes: refuse `FX` when `FX.Corrects` is set or the input does not convert. `capture` keeps its invariant that an input converts exactly when it carries FX (`approvalproducer.go:196`).

### D4. The label stays `hb_charge_candidate_v10`

`candidateSchema` already answers v10 before v9 when a period, template or binding is present (`approvalproducer.go:320-326`). `FX` and `FXResult` are `omitempty` (`approvalproducer.go:58`, `:82`), so the bytes and digests of existing v10 candidates do not change. A new v11 label would need every label switch to learn it (`formulacandidate.go:158-170`, `financialsubject.go:161`, `evidencerestrict.go:93`) for no behaviour gain; see Q4.

### D5. Refusals in `captureVersioned`

- **FX refusals.** `captureVersioned` maps errors through `billingError`, which knows only `billingRefusal` (`candidatecapture.go:232-238`, `:277-282`). D5 adds the `fxCaptureError` branch that `capture` already has (`candidatecapture.go:199-208`): log `fx_capture_refused` with the reason, then `refuse(code, reason)`.
- **`corrects` on v10 (review F4).** Today `captureVersioned` silently ignores a supplied `corrects` field (`candidatecapture.go:275`). D5 refuses it with `prerequisite_failed`, using existing declared reasons:
  - a converting v10 capture refuses `fx_correction_unknown`, because no correction of a converted v10 charge is wired;
  - a non-converting v10 capture refuses `fx_correction_unconverted`, as the legacy path does for the same input (`fxcapture.go:68-71`).
  - This is a behaviour change for callers that send `corrects` today (section 7).
- **Size.** Exceeding the candidate size bound keeps its existing mapping (D9).

### D6. Receipt

When the candidate converted, the `captureVersioned` outcome (`candidatecapture.go:284-288`) adds `fx_snapshot`, `fx_snapshot_digest`, `converted_total` and `converted_currency`, taken from `Input.FX` and `FXResult`.

### D7. Seal and document paths carry the conversion

- **Seal.** `billingEnvelope` (`financialsubject.go:88-117`) rebuilds `FXResult` when `Input.FX` is set.
  - It first checks `fxCandidateUsable` and that `bindFX` reproduces the recorded binding.
  - It then rebuilds through `fx.convert`, as `fxEnvelope` does (`fxseal.go:13-28`).
  - The shared helper lives in `fxseal.go`; `financialsubject.go` changes by one call.
- **Document.** `documentBilled` (`fxdocument.go:17`) accepts `chargeBillingSchema` as well as `chargeFXSchema` when `Input.FX` and `FXResult` are both present. Every other check stays.
- **Preview labels (review F9).** For a converted v10 charge, the preview has three currencies to keep apart:
  - `currency` is the billing currency, `source_currency` is the rating currency, and line `amount` is in `currency` (`financialpreview.go:207-222`);
  - the v10 `billing` block (`financialpreview.go:53-64`, `:228-233`) carries no amounts. Its not-sold, netted, covered and claim rows refer to source-currency rating lines.
  - The preview OpenAPI description (`financialpreview.go:307`) gains one sentence saying so.
- **Issuance.** Issuing a converted v10 charge is not verified in this step; see residual R1.

### D8. Charge explanation FX member

Each `layers[]` entry of `GET /api/v1/bill-runs/{period}/customers/{id}` gains an optional `fx` object (`billrunexplain.go:45-50`, `:152-160`).

- **When present (review F8).** `fx` is present for every candidate that recorded a conversion, so legacy v9 candidates that are current in a bill run get it as well as v10 ones. It is absent otherwise.
- **Currencies.** `layers[].currency` stays the rating currency (`billrunexplain.go:155`). `fx.currency` is the target (billing) currency.
- **Members.** They come from the recorded `FXResult`, using the same keys as the preview's `fx` header (`fxdocument.go:69-87`), plus the target `currency`:
  - `snapshot`, `snapshot_digest`, `content_digest`, `use`;
  - `source_currency`, `source_total`;
  - `currency`, `amounts`, `amount_once`, `amount_difference`;
  - `fees`, `fee_once`, `fee_difference`, `total`;
  - `rate`, present when all lines share one rate: `level`, `policy`, `version`, `method`, `date`, `date_used`, `month`, `quoted_rate`, `unit`, `sales_rate`, `fee`, `quantum`, `amount_mode`.
- No current rate is read.

### D9. Candidate size with `FXResult` (review F5)

- The envelope, including `FXResult`, must fit `candidateBytes` = 1 MiB (`approvalproducer.go:25`, `:257-258`). A v10 candidate may hold up to 1,000 lines (`approvalproducer.go:151`).
- **Estimate.** A converted line with its `Rate` encodes to about 0.5 KiB. A synthetic sample line measured 534 bytes, with no JSON tags on `fx.Converted` and `fx.Rate` (`modules/fx/types.go:344-371`). So `FXResult` adds about 0.5 MiB at 1,000 lines. Long exact fractions in `Exact` add more.
  - A maximal candidate (1,000 lines, traces and `FXResult`) may therefore exceed the bound. Legacy v9 has the same exposure today.
- **Refusal.** Exceeding the bound returns `errCandidateLimit` before any record is stored (`approvalproducer.go:257-258`). That maps to `prerequisite_failed` (`pricingpolicycommands.go:43`), on the v10 path through `billingError`. No partial candidate is ever kept.
- The test at maximum lines (test 11) records the actual size. A dedicated reason for this refusal is not added in this step.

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
- **Rounding difference (review F10).** `amount_difference` and `fee_difference` cover only target-side rounding: the sum of per-line rounded converted amounts (or fees) minus the once-rounded group value (`convert.go:167-182`).
  - Source-side rounding to the policy quantum is in the rating trace.
  - The sales-rate spread (`Amount − AtQuoted` per line) is not part of either difference.
- **Recorded FX difference.**
  - The candidate records the selling-side FX components above. They are signed components and not subject to the positive-rate check (`source-pricing-and-cost-obligations.md:69`).
  - The explanation reports them through `fx` (D8).
  - This step converts no cost. A cost-basis conversion and the decomposition of the margin difference into cost FX, selling FX, markup and fees belong to the R01 report, S9.3 (`design.md:1112-1117`, `source-pricing-and-cost-obligations.md:64`). What counts as "the FX difference" there is Q1.
- **Realized FX difference at payment.** SP-03 rule 5 (`source-pricing-and-cost-obligations.md:66`) is out of scope.

## 6. Approvals and later changes to the snapshot

S6.4a adds or removes no approval. Five gates apply before a converted v10 charge can be invoiced:

| Gate | Four-eyes rule | Evidence |
|---|---|---|
| Rate observation | the approver is not the recorder | `modules/fx/registry.go:255` |
| FX policy version | the approvers exclude the author; the command refuses self-approval | `modules/fx/registry.go:505-509`; `fxapproval.go:204-240` |
| Snapshot release | the releaser is not the preparer; release needs an approved `StageFXSnapshot` request under the snapshot approval policy and authority limit | `modules/fx/state.go:32`; `fxsnapshot.go:171-195`; `fxapproval.go:91-112` |
| Unapproved feed rates | capture, request and release refuse them unless the provider is synthetic | `fxcapture.go:149-151`; `fxsnapshot.go:167-170` |
| Charge approval | the `StageCharge` subject carries the converted amount and currency; the author is the capture author | `financialsubject.go:241-247` |

Capture uses only a snapshot in state `released` (`fxcapture.go:101-103`, `:126`). What happens to the snapshot after capture:

- **Withdrawn, recheck pending or stale.** A rate revision makes the snapshot recheck pending and then stale (`modules/fx/state.go:157-211`); a withdrawal makes it withdrawn. Then:
  - the candidate stops being current (`approvalproducer.go:484-487`). The bill run drops it (`billrunopenapi.go:18`), and the row shows `not_calculated` with `changed_after_calculation` (`billrunopenapi.go:13`). R23 admits a recapture.
  - the charge request's evidence check refuses it through `fxCandidateUsable` (`fxrecheck.go:63-75`, `financialsubject.go:164`), so the request cannot be approved or executed.
  - `approval_stale` is the blocker for a candidate that stays current while its evidence fails; see the next case.
  - recovery needs a new snapshot released under four-eyes, a recapture and a new charge approval. That is SP-03 rule 6 (`source-pricing-and-cost-obligations.md:67`).
- **A second released snapshot holding the same need (review F6).** The first snapshot stays released, so the candidate stays current. But the evidence check rebinds FX (`financialsubject.go:215-218`), and the rebinding is now ambiguous (`fxcapture.go:136-138`). As a result:
  - the evidence check refuses, and an approved row shows `approval_stale`;
  - the seal re-check of D7 refuses;
  - a recapture is refused, by R23 (`revision_conflict`) and by `fx_snapshot_ambiguous`.
  - The charge is stuck until one of the two snapshots is withdrawn, which is a recorded `fx.snapshot_withdraw` with a reason (`fxsnapshot.go:136-150`):
    - withdrawing the second snapshot unblocks the charge without a recapture: the candidate's own snapshot is again the only released one, so the evidence check and the seal pass;
    - withdrawing the first makes the candidate non-current, and a recapture then binds the remaining snapshot.
  - Legacy v9 behaves the same way. The recovery path is documented here and tested (test 7); automatic preference between snapshots is not added.
- **Corrected.** A correction that keeps the original rate (`Corrects`, `fx.UseCorrection`, `fxcorrection.go:18-52`) is not offered for v10: D3 and D5 refuse `corrects` on v10. Corrections of converted v10 charges are residual R2.
- **Issued documents** are sealed and never re-rated to a later rate (SP-03 rule 6).

## 7. Public contract changes

| Change | Where | Additive |
|---|---|---|
| A converting v10 capture succeeds instead of being refused | `pricing_policy.capture` behaviour | Behaviour change for a case that is unreachable today (section 2); no field removed |
| `corrects` on a v10 capture refuses `prerequisite_failed` with `fx_correction_unknown` (converting) or `fx_correction_unconverted` (not converting) instead of being ignored | `pricing_policy.capture` behaviour (D5) | No: behaviour change for callers that send `corrects` with a versioned policy; both reasons are already declared |
| Receipt fields `fx_snapshot`, `fx_snapshot_digest`, `converted_total`, `converted_currency` on converted v10 captures | command outcome (D6) | Yes |
| v10 candidate may carry `FX` and `FXResult` | candidate envelope; `GET /api/v1/charge-candidates[/{id}]` already exposes `converted_total`, `converted_currency`, `fx_snapshot` | Yes; existing v10 bytes and digests unchanged (D4) |
| `layers[].fx` object, for v9 and v10 converted candidates | `GET /api/v1/bill-runs/{period}/customers/{id}` and its `x-layers` rule (D8) | Yes; optional member, `schema` stays 1 |
| Preview description sentence on the currencies of a converted v10 charge | `GET /financial-charges/{id}/preview` description (D7) | Yes; text only |
| A v10 scope's pricing target currency follows its effective linked runs' source currency | `pricing_policy.propose`, `.approve`, `.capture` behaviour (D1) | No: behaviour change for scopes whose source and billing currencies differ; see Q2 |
| New reason `source_currency_mixed` with `prerequisite_failed` | `pricing_policy.propose`, `.approve`, `.capture`; declared in `Reasons` on all three and pinned in `capturereasons_test.go` (D1) | Yes for the reason list. The condition used to answer `invalid_request`, so the code it answers changes |
| Declared-reasons list on `pricing_policy.propose` and `.approve` (only `source_currency_mixed`) | command catalogue and each command's OpenAPI entry (D1, re-review B1) | Yes; a new list on commands that declared none |
| Size refusal of a converted candidate | `prerequisite_failed` through `errCandidateLimit` (D9) | Unchanged mapping |
| `fx_with_v10` | `captureReasons` (`candidatecapture.go:29-32`) | Stays declared, now unreachable; see Q3 |
| New commands or rights | none | — |

## 8. Tenant boundaries and journal replay

**Tenant boundaries.**
- The workspace comes from the session, as today.
  - The FX registry serves only the boot workspace; any other workspace refuses `fx_unavailable` (`fxcapture.go:85-91`, `fxrecheck.go:67-68`). This bound exists today and is unchanged.
  - Snapshot lookup, candidate keys and the explanation read are keyed by workspace (`approvalproducer.go:210`, `billrunexplain.go:162-185`).
- The D1 index is keyed by the full pricing scope, including the workspace. Normalized runs are read through `p.normal.Run(ws, run)` with the scope's own workspace.
- A foreign or missing policy, binding or review keeps its existing indistinguishable refusals (`candidatecapture.go:243-266`).

**Journal replay.**
- **Not journaled.** Charge candidates are still in memory and not journaled (HYB-205 residual F4, `HYB-205/design.md:193`, `:319`). S6.4a journals nothing new.
- **Replay of the FX state.** The FX journal replays snapshots, approvals and releases (`fxjournal.go`). A released snapshot's content is fixed by `ContentDigest`, so re-rating reproduces the same `FXResult`:
  - the seal checks of D7;
  - the evidence re-rater (`evidencerestrict.go:136`);
  - the financial evidence check (`financialsubject.go:234`).
- **D1 inputs after restart.** D1 reads only journaled state:
  - links, through the index rebuilt from the pricing journal;
  - run specification, effective run, standing and expected totals, from the normalize journal.
  - It never reads `p.sources` or the input-review document. After a restart the effective run's standing becomes `OriginalsUnavailable`, which D1 admits, so the result is the same before and after a restart.
  - During replay the pricing registry takes targets from the journal (`journal.go:194-200`), so replay does not depend on the index.

## 9. Test plan

Server tests use synthetic data: a USD source, a KRW profile and an installation quanta table holding USD 0.01 and KRW 1.

1. **Happy path (A1).** A v10 scope with a USD source and a KRW profile: link, then propose, approve and capture with one released billing snapshot.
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
4. **D1 currency (F1, F2, F3, F7).**
   - **Currency source:** `Current` returns the currency of the effective run's `Expected` cost field.
   - **Restart (F1):** after a restart with empty `p.sources` and no input-review document typed in, the effective run's standing is `OriginalsUnavailable`; `Current` returns the same currency, and an approved policy still resolves.
   - **Re-link and recount (F2):** link run A (USD), then recount the account so that run B (EUR) becomes the effective run, and link B. `Current` follows B only, and A's surviving link no longer counts. A run whose standing is neither `Counted` nor `OriginalsUnavailable` never counts.
   - **Mixed (F7):** two effective runs of the scope in different currencies refuse `prerequisite_failed` with `source_currency_mixed`, on propose, approve and capture.
   - **Fallback:** with no qualifying run, `Current` falls back to the billing currency.
   - **Approve after link (F3):** propose before the link, link, then approve. The approval refuses `evidence_stale` because the target changed, and no deadlock occurs. Then propose and approve after the link, which succeeds; both run under the race detector.
   - **Index lifecycle:** the index is rebuilt after pricing replay, and is empty but present in a server built without a pricing journal.
5. **Separation (A2, A5).**
   - Bill-run `charge` and `margin` stay in USD from `rating_total` and `candidate_input_cost`.
   - The row candidate repeats `converted_*` and the snapshot.
   - The charge approval subject is the KRW total.
6. **Rounding.** A property test over many lines, including negative lines, credits and `passed_at_cost` lines, against the existing fx property tests (`modules/fx/charges_property_test.go`):
   - each line total equals amount plus fee;
   - the group totals equal the line sums;
   - `|amount_difference|` and `|fee_difference|` are at most lines × quantum;
   - signs are preserved per line.
7. **Lifecycle (A3, A6, F6).**
   - **Withdrawn snapshot:** withdraw it after capture. The candidate leaves the bill run, and the row shows `changed_after_calculation`. The pending charge request cannot be approved (`evidence_stale`, `fx_snapshot`). R23 admits a recapture.
   - **Stale snapshot:** the same outcomes.
   - **Approved, then withdrawn:** approve the charge, then withdraw the snapshot. The candidate is no longer current, and the approved request no longer passes its evidence check.
   - **Second released snapshot (F6):** after capture and approval, release a second snapshot holding the same need. The row shows `approval_stale`; the seal and a recapture both refuse. Withdrawing only the second restores the seal without a recapture. Withdrawing only the first makes the candidate non-current, and a recapture binds the second.
   - **Self-release:** snapshot release by its preparer refuses `self_approval_denied`.
8. **Seal, document and preview (F9).**
   - `sealable` accepts the converted v10 envelope and refuses it if any of these changed: a converted total, the snapshot digest, a missing `FXResult`, or a withdrawn snapshot.
   - `documentBilled` returns the KRW lines.
   - The financial preview of a converted v10 charge has `currency` KRW, `source_currency` USD, line `amount` in KRW with `source_amount`, `converted_amount` and `fee`, the `fx` header, and a `billing` block without amounts.
   - The preview description states the currency of each block.
9. **Explanation (A4, F8).**
   - `layers[].fx` is present with the D8 members for a converted v10 candidate and for a converted v9 candidate, and absent otherwise.
   - `layers[].currency` is USD and `fx.currency` is KRW.
   - `traces` are byte-identical to the candidate read.
   - The layer stays visible with lines withheld.
   - The OpenAPI document lists `fx` in `x-layers`.
10. **`corrects` on v10 (F4).** A versioned capture with `corrects` refuses `fx_correction_unknown` on a converting scope and `fx_correction_unconverted` otherwise. No candidate is stored in either case.
11. **Size (F5).** A converted v10 candidate at 1,000 lines, with long exact fractions:
    - either it is stored and its envelope size is asserted under 1 MiB and recorded in the verification note,
    - or it refuses `prerequisite_failed` with no candidate, no record and no snapshot use stored.
12. **Pins.** `capturereasons_test.go` gains `source_currency_mixed` for capture, and `pinnedCommandReasons` gains `pricing_policy.propose` and `pricing_policy.approve`, each pinned to exactly `[source_currency_mixed]`. The catalogue and OpenAPI comparison in `TestTheCaptureReasonsArePinnedInTheCatalogueAndDocument` then covers both (re-review B1). A mixed scope's propose and approve replies carry the reason in `fields`; test 4 asserts it. The test passes on `main` at `1c6a4e29`, so this step keeps it green.

## 10. Files

**Within the allowed files.**

| File | Change |
|---|---|
| `apps/api/server/fxcapture.go` | D1 `scopeSourceCurrency` reads the index and the normalized runs; the mixed-currency sentinel |
| `apps/api/server/fxseal.go` | D7 shared helper that re-derives `FXResult` for a v10 envelope |
| `apps/api/server/fxdocument.go` | D7 `documentBilled` accepts v10; D8 the `fx` member builder (header plus `currency`) |
| `apps/api/server/candidatecapture.go` | D5 refusal mapping and the `corrects` refusal; D6 receipt fields; D1 reason in `captureReasons` |
| `apps/api/server/fx*_test.go`, `candidatecapture*_test.go` | tests 1-8, 10, 11 |
| `apps/api/server/openapi.go` | no change expected; the capture command document comes from the catalogue |

**Outside the allowed files (flagged for root).** The step cannot meet A1, A4 and the review findings without these.

| File | Change | Why |
|---|---|---|
| `apps/api/server/candidatepricing.go` | D2: bind FX on the v10 branch instead of refusing; D1: rebuild the index in `newPricingPolicies` | the refusal lives here (`candidatepricing.go:154-161`) |
| `apps/api/server/approvalproducer.go` | D3: the `billingUse` FX term | backstop refusal (`approvalproducer.go:411`) |
| `apps/api/server/approvalnormalized.go` | D1: the index field and its mutex, created in the constructor | every constructor must create the index (F3) |
| `apps/api/server/financialsubject.go` | D7: one call in `billingEnvelope` | the v10 seal drops `FXResult` (`financialsubject.go:112`) |
| `apps/api/server/chargebindingcommands.go`, `pricingjournal.go` | D1: index append after `RecordLink`; rebuild after replay | `Current` cannot call the registry under its lock |
| `apps/api/server/pricingpolicycommands.go` | D1: map the mixed-currency sentinel to `source_currency_mixed`, tested before `errCandidateInvalid`; declare `Reasons` on `pricing_policy.propose` and `.approve` (re-review B1) | the command error mapping and the definitions live here (`pricingpolicycommands.go:31-47`, `:283-287`) |
| `apps/api/server/billrunexplain.go`, `billrunexplainopenapi.go` | D8 `layers[].fx` and the `x-layers` sentence | the explanation read and its contract live here |
| `apps/api/server/financialpreview.go` | D7: one description sentence | preview currency labels (F9) |
| `apps/api/server/capturereasons_test.go`, `candidatebillinguse_test.go`, `candidatebilling_test.go`, `billrunexplain_test.go`, `financialsubject_test.go`, `financialpreview_test.go` | tests 3, 4, 8, 9, 12 | existing pins of the v10 FX refusal, the reasons, the explanation and the preview |

No module changes are needed: `modules/fx`, `modules/pricingpolicy` and `modules/normalize` stay as they are. Each file stays under 1,500 lines.

## 11. Open questions

| ID | For | Question | Recommended default | State |
|---|---|---|---|---|
| Q1 | owner (HYB-501 money rules) | What does "the FX difference" reported beside cost and charge consist of? | S6.4a only records: per-line `AtQuoted`, `Amount`, `Fee`, and the group rounding differences. S9.3 reports the sales-rate spread, the FX fee and the target-side rounding difference as three separate signed components, never netted into one figure. S6.4a computes no new money figure. | resolved: owner decided 2026-12-13. Spread, fee and rounding are recorded separately; S9.3 reports them as three separate figures, not netted |
| Q2 | owner (HYB-501) and root | Should a v10 scope whose source and billing currencies differ price in its source currency (SP-03 rule 1)? An approved billing-currency policy of such a scope then stops resolving and needs a new four-eyes approval. | Price in the source currency, as legacy v9 does, under three conditions: (1) the currency comes from the journaled normalized run (D1, F1); (2) only the effective counted run counts (D1, F2); (3) mixed currencies refuse with `source_currency_mixed` (F7). The demo walkthrough gains a "link before proposing the policy" step. No demo scope is affected today. | resolved: owner decided 2026-12-13. Price in the source currency, under F1, F2, `source_currency_mixed` and the link-before-propose walkthrough step |
| Q3 | root | `fx_with_v10` becomes unreachable. Keep it declared (additive), or retire it (a contract removal the console maps, `HYB-481/step5b-design.md:311`)? | Keep it declared in S6.4a; retire it in a later contract cleanup. | open |
| Q4 | root | Keep the v10 label for converted v10 charges (D4), or add v11? | Keep v10; existing bytes are unchanged and no consumer needs the label to tell. | open |
| Q5 | root | Widen the step's allowed files to the section 10 list, or split D1 and D8 into their own steps? | Widen; each listed file changes by a few lines. | open |
| Q6 | root | Correct the section 4.4 example order to "Base, Markup, Rounding (policy quantum), FX (target quantum)"? | Yes, in the HYB-492 design addendum. | open |
| Q7 | root | Refuse `corrects` on v10 (D5)? | Resolved by review F4: refuse, as in D5. | resolved |
| Q8 | owner | Bill-run `charge` is the rated total in the source currency, while the approval and the invoice use the billing currency. | Keep `charge` as the rated total (`billrunopenapi.go:19-22`). S6.4b shows the billed total as its own labelled figure with its currency, beside the charge and never summed with it. | resolved: owner decided 2026-12-13. `charge` stays the rated total; S6.4b shows the billed total as a separate labelled figure (Rated USD / Billed KRW) |

## 12. Residuals

- **R1 issuance.** Issuing a converted v10 charge (`financialissuancesource.go:66` and the issuance packet) is not verified here; S7.1 must cover it.
- **R2 v10 corrections.** Corrections of converted v10 charges are not available; D5 refuses `corrects` on v10. S7.2 and S7.3 own corrections.
- **R3 single FX workspace.** FX serves only the boot workspace (unchanged).
- **R4 candidate persistence.** Candidates are still in memory (F4 of HYB-205).
- **R5 two released snapshots.** No automatic preference between snapshots; recovery is a withdrawal (section 6).
- **R6 size.** A converted v10 candidate at 1,000 lines measured 1,152,676 bytes, over the 1 MiB bound, and refuses `prerequisite_failed` as a whole (D9, test 11). The threshold is about 900 lines. The size refusal carries no reason.
- **R7 restart and conflicts (M2).** After a restart, a count key whose standing is in conflict also shows as `originals_unavailable`, so D1 counts its effective run.
- **R8 prepare read.** The `pricing_policy.prepare` read refuses a mixed scope `prerequisite_failed` without a reason; reads declare no reasons. Propose, approve and capture carry `source_currency_mixed`.

## 13. Owner decisions

Decided by the owner on 2026-12-13 (recorded in section 11):
- **Q1.** Spread, fee and rounding are recorded separately. S9.3 reports them as three separate figures, not netted.
- **Q2.** A v10 scope with differing currencies prices in its source currency, under F1, F2, the `source_currency_mixed` reason and the link-before-propose walkthrough step.
- **Q8.** The bill-run `charge` stays the rated total. The billed total is a separate labelled figure (Rated USD / Billed KRW) in S6.4b.

## 14. Review record

| Round | Reviewer | Scope | Outcome |
|---|---|---|---|
| 1 | independent financial and public-contract design reviewer (via root) | `b3fb7c8b` | PASS-WITH-CHANGES. Majors F1 (D1 currency not replay-safe) and F2 (accumulating links). Mediums F3 (locks and index construction), F4 (`corrects` on v10 is a contract change), F5 (`FXResult` size). Minors F6 to F10. |
| 1 fold-in | author | this revision | F1, F2, F3, F7: D1 and tests 4 and 12. F4: D5, section 7 and test 10. F5: D9 and test 11. F6: section 6 and test 7. F8: D8 and test 9. F9: D7 and test 8. F10: section 5. Q1, Q2 and Q8 reframed with recommended defaults, awaiting owner. Bounded re-review of these corrections pending. |
| 2 | bounded re-review (via root) | `8cfbd14d`, the round 1 corrections | FAIL on B1: `source_currency_mixed` is dropped on propose and approve, which declare no reasons. Non-blocking: test the sentinel before `errCandidateInvalid`. |
| 2 fold-in | author | this revision | B1: D1 declares the reason on propose and approve, with section 7, section 10 and test 12. The non-blocking point is folded into D1's mapping order. Owner decisions Q1, Q2 and Q8 of 2026-12-13 are recorded in sections 11 and 13. Status set to `stable`. |

| 3 | author, root decision | implementation probe | D1 rule amended after the implementation probe; root decision (b): a linked run counts when it is the effective run and its standing is `Counted` or `OriginalsUnavailable`. D1, "D1 inputs after restart" and test 4 updated. Test 12's note corrected: the pin test passes on `main`. Bounded re-review pending. |
| 3 change review | independent reviewer (via root) | `fe4e3f3d` | PASS with minors. M1 (standing constant), M3 (`OpSupersede` note) and the section 6 second-snapshot wording fixed; M2, the prepare read and R6 measurements recorded as R6 to R8. M4 needs no fix. |

Verification: UNVERIFIED. No code was changed or run for this note. The line references were read at `0efb8004`. The size estimate in D9 comes from encoding one synthetic line, not from the server.
