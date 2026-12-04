---
type: Design
title: Rate fetching, a business-day calendar, approvals and re-approval, corrections, the ERP accounting rate and billing use of FX snapshots for W-18
description: Records what of W-18 exists after HB-208 and designs a provider port with a synthetic provider and recorded fetch outcomes kept apart from missing rates, a two-person business-day calendar, two-person approval of FX policy versions and snapshots through modules/approvals, re-approval of affected charges when a rate changes, the correction rate, the line and total rounding difference (COM08), the ERP accounting rate as a recorded posting intent, per-line rates, conversion of rated charges from released snapshots, a journal, rights, reads and bounded settings, as eleven mergeable steps with root decisions taken under the owner's delegation; revised after design review round 1.
status: draft
ticket: HYB-209
updated: 2026-12-03
tags: [HYB-209, W-18, fx]
sources:
  - resource: ../HB-208/plan.md
  - resource: ../HB-208/verification.md
  - resource: ../HB-204/plan.md
  - resource: ../HB-221/plan.md
  - resource: ../HYB-207/design.md
  - resource: ../HYB-179/design.md
  - resource: ../HYB-201/design.md
  - resource: ../../contracts/billing/claim-and-numeric.md
  - resource: ../../contracts/billing/inputs-pricing-and-erp.md
  - resource: ../../contracts/commands/planning-actions.md
  - resource: ../../architecture/data-ownership/logical-data-schema.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../planning/v1.16/remediation-trace.json
  - resource: ../../planning/v1.16/planning-decisions.md
  - resource: ../../ui/screens/B09/spec.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
---

# HYB-209 design

Written on 2026-12-03 in `/private/tmp/hyb209` (branch `design/HYB-209`, main `e6425b36`). Design and step plan only; no product code. Marks: **F** fact read in code or records at that revision, **A** assumption, **U** unknown, **D** decision proposed here, **R** root decision under the owner's delegation (section 3). Every **R** is also provisional for the register HYB-453 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). The structure, the approval-stage pattern, the approval amount, effective dates and the no-write-off rule follow [the HYB-207 design](../HYB-207/design.md) so that both tickets read the same way.

# 1. Goal and acceptance

**Goal.** Make W-18 usable from billing: rates arrive from a provider on a schedule through an adapter, a failed call is recorded as a failure and never as a rate or as "no rate", a business-day calendar decides the previous business day, two people approve every policy version and every snapshot, nothing is converted for billing without a released snapshot, a changed rate makes affected charges need a new approval instead of changing an amount silently, and everything fails toward holding.

**Acceptance criteria (ticket level).**

1. `modules/rating` and `modules/formula` compute with `packages/primitives/exact` only. This is delivered by HYB-207 step 1 (branch `feat/HYB-207-step1`, [HYB-207 design 7.1](../HYB-207/design.md)); HYB-209 builds nothing for it and records the merge as its evidence.
2. Rates are fetched only through the `fx.Provider` port; the only implementation in the repository is the synthetic `modules/fxsim`; no network call, account or credential is configured. Each fetch attempt is recorded with an outcome `fetched`, `not_published` or `failed`; an entry whose date has only a failed attempt holds with `rate_fetch_failed`, distinct from `rate_not_published` and `no_rate_recorded`.
3. A business-day calendar, approved by a person other than its author, decides the previous business day and the days of a monthly average; a day outside the calendar holds.
4. Every FX policy version and every snapshot used for billing is approved through `modules/approvals` (stages `fx_policy_approval` and `fx_snapshot_approval`) by an eligible human who is neither the author nor the requester, and is activated or released by a holder of `activate_fx` who is not the author.
5. A charge candidate in a currency other than its cost document's is converted only from a released snapshot after rating in the source currency; the candidate records the snapshot, both digests and a rate reference per line; the line and total rounding difference is recorded and bounded (COM08).
6. A rate change after release (corrected observation, approved void, calendar or policy change) marks the affected released snapshots `recheck_pending` in the same journaled write, and a recheck then clears the mark or marks them `stale`; captures and executions bound to a snapshot that is `recheck_pending`, `stale` or `withdrawn` are refused `evidence_stale`, so the charge must be recaptured with a new snapshot and approved again; issued documents are never changed and are listed `would_differ`.
7. A correction of an issued converted document converts with the original document's snapshot; the ERP accounting rate comes from its own approved `accounting` snapshot and is recorded as a posting intent, never sent.
8. Every write records its actor, survives restart through one journal, and replay reproduces the registry; settings are bounded and 0 means the default.
9. Another workspace's observation, calendar, policy or snapshot is indistinguishable from a missing one on every command and read.
10. RATE01, COM08 and AUD-AR-06 run at system level in step 11, with DBA and QA verification by reviewers separate from the author.

# 2. Facts

## 2.1 Requirement sources (F)

| Source | Text relied on | Location |
| --- | --- | --- |
| HB-18 (W-18) | Original, sales, display and ERP accounting FX remain distinct; fixed, dated and monthly-average policies keep quotation units and calendar meaning; acceptance COM08, RATE01, AUD-AR-06; open: provider, date, average method, currency scales, correction FX; screens B05, B08, O03; decision packet D-03 | `docs/planning/v1.16/planning-reconciliation.json:489-512`; `docs/planning/v1.16/remediation-trace.json:752-769` |
| HB-18 acceptance | USD 900 at 1350 is 1,215,000 won; 1360 gives a difference of 9,000 won; a unit of 100 JPY, an inverse rate, rounding and re-approval verified | `docs/features/HB-208/plan.md:17` |
| AR-06 | Precedence customer exception, contract default, MSP default; a holiday or a failure uses the approved previous business day within a maximum of elapsed days, or holds; no arbitrary latest value; manual entry and CSV need evidence and a separate approval; quoted value, sales addition and fee separate; convert after discounts and fees in the source currency; no second conversion of a same-currency fee or of an amount the provider already converted | `docs/features/HB-208/plan.md:19` |
| HB-23 (W-23) | Billing approval, ERP final approval, issuance and delivery differ; explicit human approval and segregation; affected revisions require renewed approval; acceptance includes AUD-AR-06 | `planning-reconciliation.json:620-642` |
| AUD-AR-06 | Customer exception and default conflicts, holidays, missing published rates, API failure, manual import, markup disguised as raw rates, duplicate conversion of same-currency fees; already-converted provider amounts not converted again; discounts and fees before conversion | `docs/ui/screens/B09/spec.md:202` |
| COM08 | Rounding differences between lines and totals and FX versions (named in the HB-210 restatement; the source text of the case is not in the repository, **U**) | `docs/features/HB-210/plan.md:30`; `planning-reconciliation.json:505` |
| RATE01 | The same result for the same input under versions | `docs/features/HB-204/plan.md:17` |
| FX validity | A rate enters a final candidate or approval only when above zero, with a positive unit, the right pair and direction, an approved policy revision and an as-of inside the policy's date, timezone and staleness rule; never an arbitrary latest value; no second conversion of already converted amounts or customer-currency fixed fees; precision, scales and residual allocation belong to a named finance decision | `docs/contracts/billing/inputs-pricing-and-erp.md:41`; cases H23-S07 to H23-S10 `:87-90`; `docs/architecture/data-ownership/logical-data-schema.md:105`, `:107` |
| Calculation order | Quantity, base price, discount, fees, minimum and maximum, currency conversion, tax and rounding | `docs/contracts/billing/inputs-pricing-and-erp.md:35` |
| FX commands | A raw rate that already contains a markup is a validation finding, not a rate; zero markup and fee are valid | `docs/contracts/commands/planning-actions.md:106` |
| Numeric contract | Changing quantum or residual behaviour creates a policy revision and invalidates draft approvals; no hidden tolerance replaces zero unexplained difference; `largest_remainder_v1` allocation | `docs/contracts/billing/claim-and-numeric.md:45`, `:51`, `:53-57` |
| D-03 | Owner packet for financial policies, OPEN | `docs/planning/v1.16/planning-decisions.md:34` |

## 2.2 Code at main `e6425b36` (F)

- `modules/fx` (HB-208) is an in-memory registry: observations with revisions of which only the highest decides (`modules/fx/registry.go:139`), manual and file entries and voids approved by another actor (`registry.go:187`, `:211`, `:232`), policy versions at three levels with only `fixed` versions awaiting approval (`registry.go:327`, `:391`), `Prepare` that resolves needs once and stores an immutable snapshot (`modules/fx/snapshot.go:119`), and `Convert` that reads only a stored snapshot (`modules/fx/convert.go:10`). The dated rule is `hold` or `previous_recorded` (`modules/fx/types.go:56-57`); the search goes back over recorded days (`modules/fx/resolve.go:192-242`). Content digest label `fx_snapshot_content_v1` (`modules/fx/snapshot.go:26`). Approvals take one approver (`registry.go:187`, `:391`). Nothing imports the package (`grep` for `modules/fx"` over `*.go` returns nothing).
- HB-208 provisional choices: `docs/features/HB-208/verification.md:930`; not delivered: `docs/features/HB-208/plan.md:30`, `:147`; not verified: `verification.md:938`.
- Moving `modules/rating` and `modules/formula` onto `packages/primitives/exact` is HYB-207 step 1 (`docs/features/HYB-207/design.md` 7.1); HB-208 named it as a follow-up (`verification.md:934`).
- `modules/approvals` (HB-221): a closed map of four stages (`modules/approvals/types.go:32-35`, `:78`) and the digest kinds `input`, `rule`, `mapping`, `fx`, `attribution`, `erp_draft`, `result` (`types.go:79`); a request's digests must match the policy's `Required` list (`modules/approvals/requests.go:102-109`); executions are keyed per stage and target (`modules/approvals/execute.go:73-78`); a policy allows one to three approvals (`modules/approvals/admin.go:55`); `Subject` carries amount and currency (`types.go:150-159`). Wired in the server in memory, not journaled (`apps/api/server/approvalseed.go:41`); stage-parameterised policy commands (`apps/api/server/financialpolicystage.go:21-31`). HYB-207 adds stage `formula_activation` (`HYB-207/design.md` 4.8).
- Billing today: the pricing binding takes the billing profile's currency as the policy currency (`apps/api/server/candidatepricing.go:58`, `:98`); a capture refuses a cost document in another currency (`apps/api/server/candidatecapture.go:142`); the charge subject's amount and currency are the rating total and currency (`apps/api/server/financialsubject.go:153`); candidates are hashed envelopes with schemas `hb_charge_candidate_v5` to `v7` (`apps/api/server/approvalproducer.go:239-247`), and HYB-207 reserves `v8`. The billing profile has a currency (`modules/organizations/types.go:78`).
- `modules/rating.Result` has per-line `Charges` with amounts in the policy currency (`modules/rating/types.go:186-191`, `:222-241`).
- `modules/jobs` runs leased tasks; the collector is the pattern (`apps/api/server/collectrun.go:51-105`); the server's periodic loop is `every` (`apps/api/server/clock.go:97`). A synthetic external system with fixtures and a fault plan exists as `modules/vcentersim` (`docs/features/HYB-201/design.md` step 5).
- `modules/corrections` handles issued-document corrections with credit and debit directions (`modules/corrections/types.go`); `modules/erpledger` tracks ERP documents with a connection scale of 0 to 4 (`apps/api/server/financialdocument.go:78`).
- Command field values are at most 4,096 bytes (`apps/api/server/server.go:269`); mutating commands need step-up (`apps/api/server/stepup.go:44`); every command has a trust-hold row (`apps/api/server/trusthold.go`).

## 2.3 Assumptions and unknowns

- **A1.** ISO 4217 minor units: KRW 0, JPY 0, USD 2, EUR 2 (general knowledge, not checked against a pinned source here); used only as the seed of R7 and confirmed or replaced by the owner.
- **A2.** A cost document's currency is the provider's billing currency, so "already converted by the provider" means document currency equals billing profile currency.
- **A3.** `modules/corrections` takes amounts per line in the document currency; step 9 starts by confirming the entry point and records a deviation if not.
- **U1.** The real provider, its publication time, its holiday behaviour and its terms (owner decision Q1).
- **U2.** The source text of COM08; the design follows its restatement.
- **U3.** Screen specifications B05, B08 and O03 are not in `docs/ui/screens/` (only B09 to B11 and others are).
- **U4.** Whether approvals will be persisted (HB-221 residual); as in HYB-207 R19 this design does not depend on it.

# 3. Root decisions

**Delegation (F).** The owner delegated the pending build-out decisions to root on 2026-12-03 ("go ahead; make the decisions that are needed", `docs/features/HYB-179/design.md:84`). Each decision below is "Root decision (2026-12-03), changeable", chosen to hold rather than bill, change no amount silently, require two people, convert nothing without an approved snapshot and never treat an interface failure as a rate or as "no rate". None closes D-03, which stays OPEN.

| No. | Root decision (2026-12-03), changeable | Reason | How to change it |
| --- | --- | --- | --- |
| R1 | **Provider.** No real provider. The port `fx.Provider` (4.2) and the synthetic `modules/fxsim` (embedded fixtures, fault plan, no network) are the only implementation; the server wires `fxsim` only when the installation's provider setting is `synthetic`, otherwise fetching is off | A real provider, its terms and any credential are owner decisions; the build-out uses synthetic external systems (`2026-12-02-build-out-handoff.md:14`) | Owner names a provider; an adapter with a secret reference under its own ticket |
| R2 | **Fetch outcomes are facts apart from rates.** Each attempt records `fetched`, `not_published` or `failed` with a failure kind (`timeout`, `unavailable`, `refused`, `malformed`, `invalid_value`). A date whose latest attempt `failed` holds with `rate_fetch_failed`; `not_published` on a business day holds with `rate_not_published`; no attempt and no value holds with `no_rate_recorded`. Root decision (2026-12-03), changeable: these attempt reasons apply only to keys without a value; a recorded value followed by a failed or not-published refetch still gives that value, and a changed value still goes `awaiting_approval` (R3). **No fallback on a failure:** a failure never leads to the previous business day | AR-06 allows a fallback on failure, but a failed call says nothing about whether a rate exists; holding is the conservative reading; a human can enter an approved manual rate | Owner may allow the previous business day after a failure (Q2) |
| R3 | **Feed values.** A first feed value for a key is `recorded` without a per-value approval (the snapshot approval covers it, R13). A refetch that returns a different value records the next revision as `awaiting_approval`; an equal value writes nothing. A value at or below zero, a unit outside 1, 10, 100, 1,000, 10,000, or a pair or direction other than asked is a `failed` outcome of kind `invalid_value`, never an observation | No silent amount change by a republished rate; H23-S07 and H23-S08 (`inputs-pricing-and-erp.md:87-88`) | Owner may accept provider corrections without approval |
| R4 | **Business-day calendar** (4.3): recorded data per workspace with revisions, weekend days and holidays over a covered date range, evidence, and approval by one to three people other than its author; only the highest revision decides and one awaiting approval holds; no external calendar source | The calendar decides which rate is used, so it is an input under two-person control | Owner may name an official calendar source |
| R5 | **Date of a need:** the last day of the line's usage period (`period_end`), in the installation's FX calendar offset `fx_offset_minutes` (default 0, UTC, the latest-reaching guard). Policies created by commands use the dated rule `hold` or `previous_business_day` only; `previous_recorded` stays in the module for HB-208 tests and cannot be chosen through a command | The period end is known when the period closes and is the same for every line of the period; an offset of 0 waits longest before a date counts as reached | Owner decides the date basis and offset (Q3) |
| R6 | **Averaging:** `monthly_average` versions created by commands use `arithmetic_mean_of_business_days`, which needs a value on every business day of the month per the calendar (else `not_enough_days`); a cross is the quotient of the means of its legs (HB-208), not the mean of daily cross rates | Fixes the days used and the method as AR-06 asks; no partial average | Owner decides the method, a least number of days and the cross construction (Q4) |
| R7 | **Precision per currency:** an installation table `fx_currency_quanta` seeded `KRW:1, JPY:1, USD:0.01, EUR:0.01` (A1); a policy version whose target is not in the table, or whose amount quantum differs from the table's, is refused; the quote scale stays per version (0 to 8) with the HB-208 tolerance at most 0.01; the table is recorded in the journal's settings record and replay uses the recorded table. A change of the table never leaves an approved version with a quantum that no longer matches: such a version holds with `quantum_mismatch` until a new version is approved (step 3). **Provisional default only (revised in round 1):** no real (non-synthetic) billing in another currency may proceed until the owner names the precision per currency (R26) | One quantum per currency, no silent choice by a database type; precision is a named finance decision (`inputs-pricing-and-erp.md:41`, `claim-and-numeric.md:45`) | Owner decides the table (Q5) |
| R8 | **Correction rate:** a correction of an issued converted document converts with the original document's snapshot, released or since stale or withdrawn; a correction never takes a current rate | A correction then reverses exactly what was issued; no silent repricing. An exact reversal negates the issued rounded amounts, fees and differences; it never reconverts negated source amounts, which under `floor` and `ceiling` would not cancel (449 issued against −450 reconverted) | Owner decides whether rate errors are corrected at the new rate (Q6) |
| R9 | **Correcting rates:** a corrected rate is a new observation revision (manual, file or changed feed) needing approval; it never changes a prepared snapshot; it triggers a recheck of released snapshots that used the key (4.8); a changed result marks them `stale`; issued documents are listed `would_differ` and nothing is corrected automatically | Snapshots are immutable (HB-208); HB-23 asks renewed approval; prospective only, as HYB-207 R13 | Owner decides retroactive rate corrections (Q6) |
| R10 | **Spread for inverse quotes:** as HB-208: the customer pays more target per unit of source; a direct, fixed or cross quote is multiplied by one plus the spread, an inverse quote divided by it | The spread is a selling markup; the direction must not depend on how the source quotes | Owner (Q7) |
| R11 | **Fee on credits:** as HB-208: a negative line has a negative fee, refunded with the charge | Bills less; a credit reverses the whole charge | Owner (Q7) |
| R12 | **Policy versions need two people.** Every version of every method, `ended` and `default_allowed` included, is `awaiting_approval` until an approved `fx_policy_approval` request is executed by `fx.policy_activate` (holder of `activate_fx`, not the author); a selection that reaches a version awaiting approval holds with `awaiting_approval`. A new version's effective date is the recording date in `fx_offset_minutes` or later (no retroactive version); accounting versions must have spread 0 and fee 0 | HB-208 approved fixed versions only, stated as not conservative (`HB-208/verification.md:930`); a version changes which rate applies | Owner (Q8) |
| R13 | **Snapshots need two people.** A snapshot is `prepared` by a holder of `author_fx_policies`, approved through `fx_snapshot_approval` by someone other than the preparer and the requester, and `released` by `fx.snapshot_release` (holder of `activate_fx`, not the preparer). Only a released snapshot converts for billing; a snapshot has one purpose and one target currency (`snapshot_mixed_target` otherwise); held entries may be released and their lines are held | "Nothing converted without an approved snapshot"; one currency per approval as HYB-207 R12 | Owner (Q8) |
| R14 | **Approval amount:** as HYB-207 R24: every FX policy or snapshot request carries the highest limit among the stage's active authorities in the target currency, fixed and recorded with the request; only an approver at that limit can decide | A rate applies to unknown future amounts | Owner (Q8) |
| R15 | **Re-approval after a rate change (revised in round 1):** a triggering write (approved observation revision or void, recorded changed feed value, approved calendar revision, policy activation or withdrawal) marks every released snapshot that the index links to the key, calendar or policy `recheck_pending` under the same lock and in the same journal record (4.8); a snapshot that is `recheck_pending`, `stale` or `withdrawn` refuses new captures, and a charge, ERP final, issue or deliver execution whose candidate used it is refused `evidence_stale` by a server check at execution; the charge is recaptured with a new released snapshot, giving a new candidate digest and a new approval request (the old one does not cover it, `subject_changed`) | HB-23: affected revisions require renewed approval; recorded flags are rechecked at use | Owner may accept unaffected-amount changes without re-approval |
| R16 | **COM08, lines and total:** each converted line and its fee are rounded once; the target total is the sum of the rounded lines and fees; per need two rounding differences are computed, recorded and shown as explained components, not billed as lines: for amounts, the sum of rounded line amounts minus the exact converted source total rounded once; for fees, the sum of rounded line fees minus the exact total fee rounded once; each absolute value above lines × quantum is a self-check failure. **Provisional default only (revised in round 1):** under `half_up` this method can bill up to lines / 2 quanta more than converting the total once, so no real (non-synthetic) billing in another currency may proceed until the owner names the COM08 method (R26) | The invoice adds up line by line; the difference is explained, never a hidden tolerance (`claim-and-numeric.md:51`); residual allocation is a named finance decision (`inputs-pricing-and-erp.md:41`) | Owner may choose convert-then-allocate with `largest_remainder_v1` (Q9) |
| R17 | **Rates per line item:** every converted line names its need; needs are per purpose, pair, customer, contract and date, so lines of different usage periods have their own rate; each line's read shows policy, version, date used, quoted rate, unit, sales rate and fee rate | Each line's rate is traceable and reproducible (RATE01) | — |
| R18 | **Billing path:** when the cost document currency differs from the billing profile currency, rating runs in the document (source) currency under a pricing policy of that currency, and the rated charges are converted afterwards into the billing profile currency (PC-01 order, AR-06 default template). A document already in the billing currency is not converted (`same_currency`); a fee already in the target currency is not representable in a rating policy today and is a residual. This moves pricing policies, minimums, maximums and flat amounts of such contracts into the source currency; the owner confirms it under Q3 | Converting after discounts and fees in the source currency is the default; no second conversion | Owner may approve another order per contract (Q3) |
| R19 | **ERP accounting rate:** purpose `accounting` policies and snapshots with the same approval and release; at ERP preparation an accounting snapshot of the document's lines gives accounting amounts; `fx.posting_record` writes a posting intent (document, snapshot, digests, source, billing and accounting amounts per line, state `recorded_not_sent`); nothing is sent to an ERP | The accounting rate stays apart from the sales rate; external posting needs owner authorization | ERP posting under HB-24 with owner authorization |
| R20 | **Rights and confinement:** five installation actions (4.12); commands only in the boot workspace, `fx_workspaces` default 1; reads under `administer_installation`; sample seed grants to `sample-admin` and `sample-admin-2` only | Same confinement as formulas and contracts (HYB-207 R18) | Per-workspace rights later |
| R21 | **Persistence:** one FX journal; a recorded approval is evidence, not authority; a release, activation, `recheck_pending` mark (inside the triggering write's record), cleared mark or stale mark is journaled in the FX journal when it happens, so it survives restart, and replay re-enqueues a recheck for every snapshot still `recheck_pending`; a pending approval request lost at restart is reset by a journaled `approval_reset` on the next request (HYB-207 R19) | Approvals are not persisted (U4) | When approvals are persisted the reset is not reached |
| R22 | **Manual and file rates (revised in round 1):** evidence and approval by another person (HB-208); the manual or file value is compared with the feed value of the same key and date, or, when there is none (for example `fx_provider` `off`), with the last approved value of the same source, series and pair on an earlier date; a relative difference above `fx_manual_deviation_bps` refuses the recording with `prerequisite_failed` (finding `deviates_from_reference`), and no approval can accept it; a value with no reference at all is recorded and approved as today | A raw rate that already contains a markup is a validation finding, not a rate (`planning-actions.md:106`) | Owner may relax the refusal to an acknowledgment (Q11) |
| R23 | **No write-off:** a stale or withdrawn snapshot never drops usage; affected lines wait for a new snapshot and approval; retention never removes an unbilled conversion | As HYB-201 C1 and HYB-207 R25 | Owner decision |
| R24 | **Display rate:** the purpose `display` stays a label; nothing is built for it | No current consumer (`design-first.md`) | A later ticket |
| R25 | **Screens** come as step 10 with the `ui-designer` role; earlier steps have no screen | Ticket scope names screens; they depend on commands and reads | — |
| R26 | **Synthetic only until the owner decides (new in round 1):** conversion for billing runs only in synthetic installations: the server refuses `fx.snapshot_release` of a `billing` or `accounting` snapshot with `unsupported_capability` unless `fx_provider` is `synthetic` or the setting `fx_owner_decisions` is `named`; nothing in this ticket sets `named`, so with fetching `off` (manual rates only) no snapshot is released | Precision per currency and the COM08 method are a named finance decision (`inputs-pricing-and-erp.md:41`); lines-then-total under `half_up` can bill up to lines / 2 quanta more | Owner names Q5 and Q9; a ticket then enables the setting |

# 4. Model

## 4.1 Shared exact primitive (F, HYB-207 step 1)

Delivered by HYB-207 step 1; HYB-209 records the merge commit in its review record and changes nothing in `modules/rating`, `modules/formula` or `packages/primitives/exact` for it.

## 4.2 Provider port and synthetic provider (D, step 2)

```go
type Provider interface {
	Fetch(ctx context.Context, request FetchRequest) (FetchResponse, error)
}

type FetchRequest struct {
	Source, Series, Base, Quote, Date string
}

type FetchResponse struct {
	Published bool
	Unit      int
	Value     string
}
```

- In `modules/fx`, standard library only. An error maps to a failure kind through `fx.FailureKind(err)`: `context.DeadlineExceeded` → `timeout`; `fx.ErrUnavailable` → `unavailable`; `fx.ErrRefused` → `refused`; anything else → `malformed`. A response with `Published` and a value that is not a positive canonical number, or a unit outside the list, is `invalid_value`.
- `RecordFetchOutcome(workspace, FetchOutcome{Key, Attempt, Outcome, Failure, Provider, Actor})`: attempts per key and date numbered from 1 without a gap, at most `Limits.Attempts`; `fetched` also records the observation per R3 in the same call; an identical repeat writes nothing.
- Resolution adds three hold reasons judged per key and date after the observation states: `rate_fetch_failed` (latest attempt failed), `rate_not_published` (latest attempt not published, on a business day), `no_rate_recorded` (no attempt). A failure never gives a value and never ends a search as "no rate".
- `modules/fxsim`: `New(plan FaultPlan)`, embedded fixtures (USD/KRW direct, JPY/KRW per 100, KRW/USD inverse, EUR and KRW in USD for a cross, 2025-01 to 2025-03 business days with a holiday), a `FaultPlan` of timeout, unavailable, refused, malformed, zero, negative, wrong pair, not published, and a changed value on refetch, each per key and date; `Fixture()` digest pin. A source scan refuses `net`, `net/http`, `os/exec` and `os` imports.

## 4.3 Business-day calendar (D, step 1)

Defined fully in section 7.1. A calendar revision covers `From` to `To` (at most 3,660 days), names weekend weekdays (0 Sunday to 6 Saturday, at most six) and holiday dates inside the range. A business day is a covered date that is neither a weekend day nor a holiday. Policy versions name a calendar for the dated rule `previous_business_day` and the averaging `arithmetic_mean_of_business_days`.

## 4.4 Policy and snapshot approval (D, steps 3 and 7)

- **Version digest** `fx_policy_version_v1`: SHA-256 of the length-prefixed print (HB-208 printer, `snapshot.go:13-24`) of the label, workspace, policy identifier, the five attributes and every `VersionInput` field in declaration order, numbers in canonical text.
- **Module.** Every new version is `awaiting_approval`; `RecordPolicyApproval(workspace, id, version, Approvals{Approvers []string, Reference string})` with one to three approvers, none the author; a selection reaching a version awaiting approval holds with `awaiting_approval` (the existing reason). HB-208 single-approver calls are replaced; nothing outside the package calls them.
- **Snapshot states** in the module: `prepared` → `released` (`ReleaseSnapshot(workspace, id, actor, reference)`, actor not the preparer) → `stale` (`MarkStale(workspace, id, needs []string)`) or `withdrawn` (`WithdrawSnapshot(workspace, id, actor, reason)`, reason `mistake`, `replaced` or `stopped`). `Prepare(workspace, id, preparer, needs)` records the preparer. State is not part of either digest.
- **Approvals stages.** `fx_policy_approval` with `Required` exactly `[rule]` (version digest) and `fx_snapshot_approval` with `Required` exactly `[fx]` (snapshot content digest) are added to the closed map. Targets: `fxpv-` + first 40 hex of SHA-256 of the length-prefixed workspace, policy and version; `fxsn-` + first 40 hex of SHA-256 of the length-prefixed workspace and snapshot. Each is executed once (`execute.go:73-78`). Subject author: version author or snapshot preparer; amount and currency per R14.
- **Flow.** `request_approval` (requester holds `author_fx_policies`) → `approve`/`reject` (`approvals.Decide`; holder of `approve_fx_changes` with an authority; human; not author or requester) → `fx.policy_activate` or `fx.snapshot_release`: under one server lock the module state is checked, `approvals.Execute` runs, the journal record is appended, then the module records the approval or release. An append failure after execution reports `failed` (`external_error`), marks the FX journal failed (writes answer 503) and the approval is consumed (cost, stated as HYB-207 4.8).

## 4.5 Billing use of snapshots (D, steps 4 and 8)

- **Needs of a capture.** When the cost document's currency differs from the billing profile's, the server derives one need per distinct line usage-period end: purpose `billing`, source the document currency, target the billing profile currency, the capture's customer and contract, date per R5, offset `fx_offset_minutes`. Need identifiers are `n-` + first 24 hex of SHA-256 of the length-prefixed fields.
- **Snapshot for a run.** `fx.snapshot_prepare` takes a capture scope (customer, contract, billing profile, period) and prepares a snapshot of exactly the derived needs; it is then approved and released. A capture names the snapshot; the server re-derives the needs and refuses `evidence_stale` unless the snapshot is `released` and holds every derived need.
- **Conversion.** `fx.ConvertCharges(workspace, snapshot, use, lines)` with `use` `billing` (released only) or `correction` (released, stale or withdrawn after a release); each rated `Charge` is a line in state `source`; the result per line is the HB-208 `Converted` plus the need's rate reference (R17), and per need a group: lines, exact source total, sum of rounded amounts, the exact converted total rounded once, sum of rounded fees, the exact total fee rounded once, and the two rounding differences of R16 (amounts and fees), with `ErrSelfCheck` when either absolute value exceeds lines × quantum.
- **Candidate.** `chargeInput` gains `FX *fxBinding{Snapshot, Digest, ContentDigest}` (`omitempty`) and the envelope `FXResult` (`omitempty`); schema `hb_charge_candidate_v9` only when present (`v8` is reserved by HYB-207; a candidate with both uses `v9`); `candidateSchema` tests `v9` first; v5 to v8 bytes unchanged. The charge subject's amount and currency are the converted total and target currency (`financialsubject.go:153`). A held conversion line makes the capture refused `prerequisite_failed`, so nothing partially converted is approvable.
- **Re-rating paths** (`financialsubject.go:125-143`, `evidencerestrict.go:118`) re-convert with the recorded snapshot only; a recorded snapshot that is no longer `released`, or is `recheck_pending`, answers `errCandidateConflict` (R15).

## 4.6 Correction rate (D, step 9)

A correction request for an issued document whose candidate carries an FX binding converts its lines with `use` `correction` on that snapshot (R8) and records the snapshot and digests in the correction's subject; a correction of a converted document without a known snapshot is refused `prerequisite_failed`.

## 4.7 ERP accounting rate and posting intent (D, step 9)

An `accounting` snapshot (purpose `accounting`, target the books currency from `fx_books_currency`, default empty meaning off) for the document's need is prepared, approved and released like a billing snapshot. `fx.posting_record(document, snapshot)` (holder of `activate_fx`) is refused unless the document's ERP final approval was executed, the snapshot is released and holds the document's need, and the quantum of the books currency (`fx_currency_quanta`) equals the ERP connection scale (`financialdocument.go:78`, 0 to 4), else `prerequisite_failed`; it records a posting intent `{document, snapshot, digests, lines: [line, source, billing, accounting]}` with state `recorded_not_sent`. No adapter, connector or network call is made; HB-24 consumes intents later under owner authorization.

## 4.8 Recheck and stale snapshots (D, steps 3 and 8; revised in round 1 for B1)

- **Snapshot states** gain `recheck_pending` between `released` and `stale`: `released` → `recheck_pending` → `released` (mark cleared) or `stale`; `withdrawn` from any of them.
- **Index.** The module keeps, per workspace, an index from each observation key, calendar and policy to the released snapshots whose entries name it (an entry's observations, calendar and selected or allowing policy). The index is part of the module state, so `Restore` rebuilds it by replaying the same writes.
- **Mark in the triggering write.** The module operations that change a rate input (`RecordObservationApproval`, `RecordVoidApproval`, `RecordFetchOutcome` with a new or changed value, `RecordCalendarApproval`, `RecordPolicyApproval`, `WithdrawPolicyVersion`) mark, inside the same call and under the same lock, every `released` snapshot the index links to the changed key, calendar or policy `recheck_pending`. The server appends the triggering write's journal record before memory changes (4.9); the marks are a deterministic consequence of that write, so the same record carries them and replay reproduces them without listing snapshot identifiers (record sizes unchanged).
- **Use.** Captures refuse a snapshot that is `recheck_pending`, `stale` or `withdrawn`; a charge, ERP final, issue or deliver execution whose candidate's snapshot is in one of those states is refused `evidence_stale` by the server check at execution, under the domain lock (R15). So no execution can pass in the gap between a trigger and its recheck.
- **Recheck job.** Each trigger that marked at least one snapshot creates a job `fx-recheck:<workspace>:<journal sequence>` (kind `fx_recheck`, `PerType` 1, `PerWorkspace` 1, `Batch` 1) with one task per marked snapshot. A task runs `Recheck(workspace, id) (RecheckResult{ContentDigest string, Changed []string}, error)`, which re-resolves the needs against current facts and the current time without storing anything, then under the lock calls `ClearRecheck(workspace, id)` when the content digest is unchanged or `MarkStale(workspace, id, changed)` otherwise; either is journaled. A snapshot marked again while its task runs stays `recheck_pending` (the clear is refused when a newer mark sequence exists) and the newer job rechecks it.
- **Restart.** After replay the server creates one recheck job for every snapshot still `recheck_pending`, so a restart between a trigger and its recheck loses nothing; executions remain refused until the job finishes.
- **Choice recorded.** Root decision (2026-12-03), changeable: mark synchronously and recheck asynchronously rather than run `Recheck` synchronously at every execution. Reason: the mark is constant work per linked snapshot inside a write already under the lock, while a synchronous recheck would re-resolve up to `fx_needs` needs (1,000 by default, 10,000 at the bound) inside every execution under the domain lock and its outcome would itself need journaling to be reproducible; both refuse the same executions in the gap.
- **Reads.** The snapshot read shows `recheck_pending` and `stale` with the changed needs, and lists bound candidates as `awaiting_reapproval` (not executed) or `would_differ` (issued).

## 4.9 Persistence, journal and capacity (D, step 5)

- `<data>/fx/journal.jsonl` through `modules/appendjournal`; a `settings` record first and again on change (including `fx_currency_quanta` and `fx_offset_minutes`); then one `command` record per successful write `{actor, reason, op}` with the module `Op`; fetch outcomes with actor `fx-fetch` (kind system). A snapshot record carries the needs, preparer and content digest, not the entries: replay re-resolves with the recorded clock and refuses start-up (`ErrConfig`) when the digest differs. Large records are a header plus parts of at most 250 needs or lines. Encodings pinned in `fxjournal_format_test.go`; new members `omitzero`.
- Recorder before memory; refusals and identical repeats not recorded; a failed append fails the registry; corrupt or settings-less journals give `ErrConfig` (HYB-179 9).
- Maximum encoded size per record: settings 4 KiB; observation, approval, void, fetch outcome 1 KiB; policy version 2 KiB; calendar revision 1 KiB + 12 B per holiday (at most 13 KiB at `fx_holidays` 1,000); snapshot header 2 KiB and part 128 KiB (250 × 512 B); stale mark 2 KiB + 130 B per changed need; posting intent header 2 KiB and part 160 KiB (250 × 640 B). Measured in step 5.
- **Room.** Ordinary records are refused when they would enter `fx_journal_reserve_mib`; snapshot withdrawals, cleared marks and stale marks may use it; `fx.snapshot_prepare` is refused `prerequisite_failed` unless the free bytes before the reserve hold `2 KiB + ceil(needs / 250) × 128 KiB`. Fetch volume at the defaults is at most 20 pairs × 5 attempts × 1 KiB per day, about 36 MiB a year.
- Memory: the journal is read whole at start (residual as HYB-207 C3; step 5 records the start-up read time at `fx_journal_mib`).

## 4.10 Settings (D, steps 5 and 6)

| Setting | Range | Default |
| --- | --- | --- |
| `fx_workspaces` | 1 to 4,096 | 1 |
| `fx_keys` (observation keys per workspace) | 1 to 1,000,000 | 100,000 |
| `fx_revisions` (per key, calendar) | 1 to 1,000 | 50 |
| `fx_attempts` (fetch attempts per key) | 1 to 20 | 5 |
| `fx_policies` (per workspace) | 1 to 100,000 | 1,000 |
| `fx_versions` (per policy) | 1 to 10,000 | 100 |
| `fx_calendars` (per workspace) | 1 to 1,000 | 10 |
| `fx_holidays` (per calendar revision) | 1 to 1,000 | 200 |
| `fx_needs` (per snapshot) | 1 to 10,000 | 1,000 |
| `fx_snapshots` (per workspace) | 1 to 100,000 | 10,000 |
| `fx_lines` (per conversion) | 1 to 100,000 | 10,000 |
| `fx_digits` | 1 to 10,000 | 200 |
| `fx_page` | 1 to 1,000 | 100 |
| `fx_offset_minutes` | −720 to 840 | 0 |
| `fx_provider` | `off`, `synthetic` | `off` |
| `fx_fetch_interval_minutes` | 15 to 1,440 | 60 |
| `fx_fetch_backoff_minutes` | 1 to 1,440 | 30 |
| `fx_fetch_lookback_days` | 0 to 31 | 7 |
| `fx_fetch_pairs` (per plan) | 1 to 100 | 20 |
| `fx_fetch_timeout_seconds` | 1 to 300 | 30 |
| `fx_manual_deviation_bps` | 1 to 10,000 | 200 |
| `fx_currency_quanta` | 1 to 50 entries `CUR:quantum`, quantum one of `1`, `0.1`, `0.01`, `0.001`, `0.0001` | `KRW:1,JPY:1,USD:0.01,EUR:0.01` |
| `fx_books_currency` | empty or a currency in `fx_currency_quanta` | empty |
| `fx_owner_decisions` | `pending`, `named` (nothing in this ticket sets `named`, R26) | `pending` |
| `fx_journal_mib` | 1 to 65,536 | 1,024 |
| `fx_journal_reserve_mib` | 1 to 1,024 | 16 |

Registered with `AccessSetting`; 0 or empty means the default. Module profile `fx-prelaunch` revision 1 (input 14.8, result 16.8, intermediate 80 digits, as `approvalseed.go:30`).

## 4.11 Schedule (D, step 6)

- A fetch plan per workspace, set by `fx.feed_configure` (`source`, `series`, `calendar`, up to `fx_fetch_pairs` pairs as `BASE/QUOTE`), journaled; a pair's base, quote and direction are what the provider is asked for.
- The server loop `every(fx_fetch_interval_minutes)` (`clock.go:97`), when `fx_provider` is `synthetic`, creates for each planned key and each business day of the plan's calendar from today − `fx_fetch_lookback_days` to today (in `fx_offset_minutes`) that has no `fetched` outcome, fewer than `fx_attempts` attempts and whose last attempt is older than `fx_fetch_backoff_minutes`, one task of a job `fx-fetch:<workspace>:<sequence>` of kind `fx_fetch` (`PerType` 1, `PerWorkspace` 1, `Batch` 1). A `not_published` answer for today is not recorded (retried on the next interval). `fx.feed_run` wakes the loop.
- The worker calls the provider outside the domain lock with `fx_fetch_timeout_seconds`, then records the outcome under the lock (collector pattern, `collectrun.go:79-105`). A failed or expired lease records nothing; the attempt is retried.

## 4.12 Commands, rights and reads (D)

Installation actions: `maintain_fx_rates`, `approve_fx_rates`, `author_fx_policies`, `approve_fx_changes`, `activate_fx`.

| Command | Right | Mutating | Trust hold |
| --- | --- | --- | --- |
| `fx.observation_record` (`source`, `series`, `base`, `quote`, `date`, `revision`, `unit`, `value`, `origin` `manual`/`file`, `evidence`) | `maintain_fx_rates` | yes | refuse |
| `fx.observation_approve` (key, `revision`) | `approve_fx_rates` | yes | refuse |
| `fx.observation_void` (key, `revision`, `evidence`, `reason`) | `maintain_fx_rates` | yes | allow (stops an effect) |
| `fx.void_approve` (key, `revision`) | `approve_fx_rates` | yes | allow |
| `fx.calendar_record` (`calendar`, `revision`, `from`, `to`, `weekend`, `holidays`, `evidence`) | `maintain_fx_rates` | yes | refuse |
| `fx.calendar_approve` (`calendar`, `revision`) | `approve_fx_rates` | yes | refuse |
| `fx.feed_configure`, `fx.feed_run` | `maintain_fx_rates` | yes | refuse |
| `fx.policy_record` (`policy`, attributes, version fields) | `author_fx_policies` | yes | refuse |
| `fx.policy_withdraw` (`policy`, `version`, `reason`) | `author_fx_policies` | yes | allow |
| `fx.policy_request_approval`, `fx.snapshot_request_approval` | `author_fx_policies` | yes | refuse |
| `fx.policy_approve`, `fx.snapshot_approve` | `approve_fx_changes` + authority | yes | refuse |
| `fx.policy_reject`, `fx.snapshot_reject` | `approve_fx_changes` | yes | allow |
| `fx.policy_activate`, `fx.snapshot_release` | `activate_fx` | yes | refuse |
| `fx.snapshot_prepare` (capture scope), `fx.snapshot_check` | `author_fx_policies` | yes | refuse |
| `fx.snapshot_withdraw` (`snapshot`, `reason`) | `activate_fx` | yes | allow (stops an effect) |
| `fx.posting_record` (`document`, `snapshot`) | `activate_fx` | yes | refuse |
| `fx.quanta_set` (`currency_quanta`), `fx.offset_set` (`offset_minutes`) (root-accepted deviation in step 5b, for owner visibility) | `administer_installation` | yes | refuse |
| `financial_policy.*` and `financial_authority.*` for stages `fx_policy_approval`, `fx_snapshot_approval` | as today | yes | as today |

`fx.quanta_set` and `fx.offset_set` are installation configuration and need one person: under R7 a quanta change only moves approved versions toward holding with `quantum_mismatch` and never re-rounds issued amounts.

Every mutating command has a rationale and step-up; the workspace and actor come from the session only. Refusal codes are bare: `invalid_request`, `not_found`, `permission_denied`, `revision_conflict`, `prerequisite_failed`, `self_approval_denied`, `evidence_stale`, `limit_exceeded`, `unsupported_capability`. Reads (`x-reads`, `administer_installation`): `GET /api/v1/fx/observations` (paged by the cursor `source/series/base/quote/date`) and `/fx/observations/{source}/{series}/{base}/{quote}/{date}` (revisions, fetch attempts, and for each revision the R22 reference it was recorded and approved against with its source); `/fx/calendars/{id}`; `/fx/policies` and `/fx/policies/{id}` (versions, digests, approval request and state); `/fx/snapshots` and `/fx/snapshots/{id}` (state, entries with per-need rate detail, approval, stale needs, bound candidates as `awaiting_reapproval` or `would_differ`, `viewer_rights`, `viewer_may_approve`); `/fx/fetches` (outcomes paged); `/fx/postings` (intents paged).

# 5. Tenant boundaries (D)

- Every observation, fetch outcome, calendar, policy, snapshot, approval request, job, posting intent and journal record carries the session workspace; the client never supplies one. Commands run only in the boot workspace (R20); `fx_workspaces` bounds the module.
- An identifier of another workspace and a missing one answer the same `not_found` with identical bodies on commands and reads; tests compare bytes.
- The provider is an installation-level port; its answers are recorded into the workspace whose plan asked; the worker rechecks the job's workspace.
- Needs are derived from the session workspace's capture scope only; a capture cannot name another workspace's snapshot.
- Approval subjects live in the workspace's approvals space; an authority of another workspace never covers.
- Records hold identifiers, codes, dates and numbers; evidence is an identifier of a document kept elsewhere; no customer name or credential appears.

# 6. Public contract (D)

- New commands (23 `fx.*` in 4.12) with trust-hold rows; five installation actions; the command and action count pins move by those numbers in the steps that add them.
- `modules/approvals` gains stages `fx_policy_approval` and `fx_snapshot_approval` (additive to the closed map); no new digest kind; `policyForm` (`admin.go:54-66`) no longer requires `result` for these two stages only (step 7).
- `modules/fx`: calendars, rule `previous_business_day`, averaging `arithmetic_mean_of_business_days`, hold reasons `calendar_awaiting_approval`, `calendar_not_covered`, `business_day_out_of_range`, `rate_fetch_failed`, `rate_not_published`, `quantum_mismatch`; content label `fx_snapshot_content_v2` for snapshots that use a calendar; version digest `fx_policy_version_v1`; snapshot states `prepared`, `released`, `recheck_pending`, `stale`, `withdrawn`; `Provider`.
- Candidate schema `hb_charge_candidate_v9`; charge subjects of converted candidates in the target currency.
- Journal format (4.9) pinned. Read members are additive.
- Unchanged: every existing rating result, candidate envelope v5 to v8, approvals subject and command; HB-208 snapshots without a calendar keep `fx_snapshot_content_v1` bytes.

# 7. Steps

Each step is one branch and one PR from `origin/main`, keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green (server suite with `-timeout 40m`), keeps files under 1,500 lines, and records its review in `docs/features/HYB-209/review.md`. Merge after review passes and blocking findings are re-reviewed.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| — | Rating and formula on `packages/primitives/exact` | — | done by HYB-207 step 1 | — |
| 1 | Business-day calendar in `modules/fx` | ~900 | financial | — |
| 2 | Fetch outcomes, feed revision rule, `Provider` port; `modules/fxsim` (split 2a module, 2b fxsim) | ~1,100 | financial, security | 1 |
| 3 | Approvals of every version, version digest, snapshot states with `recheck_pending` and the index, `Recheck`, currency quanta, `Op`/`Restore` (split 3a rules, 3b format) | ~1,300 | financial, DBA | 2 |
| 4 | `ConvertCharges` with per-line rate references, COM08 groups and self-check, `use` correction, accounting versions | ~800 | financial | 3 |
| 5 | Server settings, rights, workspace bound, FX journal and replay, reads; observation, void, calendar and policy record/withdraw commands (split 5a, 5b) | ~1,300 | tenant, DBA, public contract, security | 3 |
| 6 | Fetch plan, scheduler, `fx_fetch` jobs wired to `fxsim` only, retries and outcome journal | ~900 | security, DBA, tenant | 2, 5 |
| 7 | Approvals stages, policy activation, snapshot prepare/approve/release/withdraw/check, stage policy and authority commands (split 7a policy, 7b snapshot) | ~1,200 | financial, tenant, public contract | 5 |
| 8 | Billing use: source-currency pricing, need derivation, conversion in capture, candidate v9, target-currency charge subject, recheck jobs, stale marks, recheck at execution and re-approval (split 8a capture, 8b recheck) | ~1,400 | financial, tenant, public contract, DBA | 4, 6, 7 and HYB-207 step 9 merged |
| 9 | Correction rate; accounting snapshots and posting intents | ~900 | financial, tenant, public contract | 8 |
| 10 | Screens for rates, calendars, policies, snapshots and re-approval (B05, B08, O03 per HB-18) | ~1,200 | `ui-designer` design review; owner screen verification | 7, 8, 9 |
| 11 | Independent QA and DBA verification; RATE01, COM08, AUD-AR-06 at system level | ~500 of records | QA, DBA (read-only, separate from author) | 9, 10 |

## 7.1 Step 1. Business-day calendar (~900; financial review)

**Allowed files.** `modules/fx/{types.go, registry.go, resolve.go, snapshot.go, helpers_test.go, registry_test.go, bounds_test.go, property_test.go}` (`registry_test.go:39`, `:43`, `:119` and the helper build `Limits` literals that gain the two fields; `bounds_test.go` only if its bound tables cover `Limits`); new `modules/fx/{calendar.go, calendar_test.go, calendar_resolve_test.go}`; `docs/features/HYB-209/review.md`. No other package, no server file.

**Types (additions).**

```go
type CalendarInput struct {
	Revision int
	From     string
	To       string
	Weekend  []int
	Holidays []string
	Evidence string
	Author   string
}

type Approvals struct {
	Approvers []string
	Reference string
	At        time.Time
}

type CalendarRevisionView struct {
	CalendarInput
	State      string
	RecordedAt time.Time
	Approval   *Approvals
}

type CalendarView struct {
	ID        string
	Revisions []CalendarRevisionView
}
```

- Constants: `RulePreviousBusinessDay = "previous_business_day"`, `AveragingBusinessDays = "arithmetic_mean_of_business_days"`, `ReasonCalendarAwaiting = "calendar_awaiting_approval"`, `ReasonCalendarNotCovered = "calendar_not_covered"`, `ReasonBusinessDayOutOfRange = "business_day_out_of_range"`, `ContentLabelV2 = "fx_snapshot_content_v2"`; `maxCalendarDays = 3660`, `maxApprovers = 3`. States reuse `awaiting_approval` and `approval_recorded`.
- `Limits` gains `Calendars` (1 to 1,000) and `Holidays` (1 to 1,000, the same range as the server setting `fx_holidays`, 4.10); `valid()` requires both. Calendar revisions per calendar use `Revisions`.
- `VersionInput` gains `Calendar string`. `Entry` gains `Calendar string` and `CalendarRevision int`.

**Operations.**

- `RecordCalendarRevision(workspace, id string, in CalendarInput) (CalendarRevisionView, error)`. Judged in the HB-208 order (`plan.md:122`): sizes, `len(Holidays) > Limits.Holidays` → `ErrLimit`; form → `ErrInvalid`: workspace and id identifiers; `Revision` from 1 to `Limits.Revisions`; `From` and `To` dates, `From ≤ To`, `To − From ≤ 3,660` days; `Weekend` strictly ascending values 0 to 6, at most six; `Holidays` strictly ascending dates inside `[From, To]`; `Evidence` and `Author` identifiers; lookup: revision above 1 of a calendar that does not exist → `ErrNotFound`; repeat: an identical stored revision returns it and writes nothing, a different one → `ErrConflict`; rule: a revision beyond the next → `ErrRejected`; room: a new calendar beyond `Limits.Calendars` → `ErrLimit`. A new revision is `awaiting_approval`.
- `RecordCalendarApproval(workspace, id string, revision int, approvers []string, reference string) (CalendarRevisionView, error)`: form: one to three distinct identifiers and an identifier reference; lookup: missing calendar or revision → `ErrNotFound`; repeat: `approval_recorded` with the same approvers in the same order and reference writes nothing, anything else → `ErrConflict`; rule: an approver equal to the author → `ErrRejected`.
- `Calendar(workspace, id) (CalendarView, error)`: a copy made under the lock.
- The highest revision decides: `approval_recorded` gives its days; `awaiting_approval` gives `calendar_awaiting_approval`. A business day is a date in `[From, To]` whose weekday is not in `Weekend` and which is not in `Holidays`.

**Policy versions.** `validVersion` requires `Calendar` to be an identifier exactly when the rule is `previous_business_day` or the averaging is `arithmetic_mean_of_business_days`, and empty otherwise; `previous_business_day` requires `MaxDays` 1 to 31; business-day averaging requires `LeastDays` 0. `RecordPolicyVersion` refuses a calendar that does not exist with `ErrNotFound` at the lookup stage.

**Dated rule `previous_business_day`** for a need dated D with local date L (HB-208: registry time plus the need's offset):

1. D > L already holds `date_not_reached` before selection (`modules/fx/resolve.go:149`), so a future-dated value, manual or not, is never used early; this step changes nothing there. For D = L: `date_not_reached`, unless D is a business day of the deciding approved revision and every key gives a value on D. A non-business D = L holds `date_not_reached` on purpose: its rate is that of P, which is used from the next day (a one-day delay, stated).
2. Calendar awaiting approval → `calendar_awaiting_approval`; D outside `[From, To]` → `calendar_not_covered`.
3. D a business day: the date used is D. D not a business day: P is the latest business day before D inside `[From, To]`; none → `calendar_not_covered`; `D − P > MaxDays` → `business_day_out_of_range`; the date used is P, and the entry records `DateUsed` and `DaysElapsed`. A value recorded on a non-business D is not used.
4. On the date used, keys in construction order: a pending revision → `awaiting_approval`; an approved void counts in `VoidsPassed` and gives no value; every key with a value → the rate; otherwise `no_rate_recorded`. No earlier date is searched.

**Averaging `arithmetic_mean_of_business_days`.** After `month_not_ended`: calendar awaiting → `calendar_awaiting_approval`; any date of the month outside `[From, To]` → `calendar_not_covered`; no business day in the month → `not_enough_days`; over the business days in order and keys in construction order, the first pending revision → `awaiting_approval`; any business day on which a key gives no value (missing or approved void) → `not_enough_days`; otherwise the HB-208 mean of normalised values (N1) over the business days, values on other days ignored and not listed.

**Hold order** (HB-208 N6 extended): date guards; selection reasons; fixed `awaiting_approval`; `calendar_awaiting_approval`; `calendar_not_covered`; `business_day_out_of_range`; observation states by date and key; `no_rate_recorded` or `legs_not_on_one_date`; `not_enough_days`; `rate_rounds_to_zero`; `rate_precision_lost`.

**Digest.** A snapshot none of whose entries has a calendar prints `fx_snapshot_content_v1` exactly as today. Otherwise the print starts with `fx_snapshot_content_v2` and each entry prints, right after the maximum days, its calendar and calendar revision; everything else as v1.

**Tests.**

- Literal tables with a test clock: every refusal of both calendar operations in judgment order; revisions and gaps; identical repeats and conflicts; approvers equal to the author; one to three approvers and four; coverage at `From`, `To`, one day outside and a span of 3,660 and 3,661 days; weekend sets of zero and six days and seven refused.
- Resolution: a business day with a value; a Saturday and a Sunday falling back to Friday; a Monday holiday falling back over the weekend at `MaxDays` 3 (used) and 2 (`business_day_out_of_range`); a value recorded on a holiday not used; P without a value (`no_rate_recorded`, no further search); P with a pending revision; P with an approved void; D ≥ L non-business (`date_not_reached`); calendar awaiting approval; a newer revision awaiting approval hiding an approved one; D and P outside coverage; a cross on P; ties between every adjacent pair of hold reasons.
- Average: a month with every business day valued; one business day missing; one approved void on a business day; values on weekends ignored; a month partly covered; a month with no business day; 28, 29 (2024), 30 and 31 days; a pending revision on the last business day.
- Digest: a hand-built HB-208 snapshot (no calendar) whose v1 content digest bytes are pinned against a print built in the test, unchanged by this step; a v2 print built by hand; two calendars with the same days but different identifiers, and two revisions of one calendar with the same days, giving different v2 digests.
- Properties: the HB-208 reference extended with random calendars (coverage, weekends, holidays) over 400 rounds with fixed seeds, comparing kind, reason, date used and sales rate of every entry; the run fails unless each new reason was reached.
- Concurrency under `-race`: a calendar approved while a snapshot is prepared, the entry using one revision wholly.
- Source scans unchanged (no floating point, no comments); `GOOS=linux GOARCH=386 go test -c ./modules/fx`.

**Acceptance.** Every test above passes; HB-208 tests pass unchanged except `Limits` literals gaining the two fields; no file of `modules/fx` above 1,500 lines; nothing outside `modules/fx` imports it.

## 7.2 Step 2. Fetch outcomes and the synthetic provider (financial and security review)

2a acceptance: every outcome and failure kind recorded and read; a failed date holds `rate_fetch_failed` and never falls back (R2); `rate_not_published` on a business day; `no_rate_recorded` without an attempt; a refetch with an equal value writes nothing and with a different value records a revision awaiting approval (R3); `invalid_value` for zero, negative, wrong unit and wrong pair, never an observation (H23-S07, H23-S08); attempt numbering, gaps and `Limits.Attempts`; a provider `Value` longer than 64 bytes is `invalid_value` before `decimal.Parse` is called; `Source` and `Series` of a request and of a response must be identifiers (letters, digits, `. _ : -`, at most 128 bytes) or the outcome is `malformed`; `FailureKind` returns only the fixed kind and no outcome, record, log line or read contains the provider's error text. 2b acceptance: every fault of the plan reproducible; fixture digest pin; import scans in `modules/fxsim` and in the server's FX path refuse `net`, `net/http`, `os` and `os/exec`.

## 7.3 Step 3. Approvals, snapshot states and format (financial and DBA review)

Adds the snapshot state `recheck_pending`, the index and the marks inside the triggering operations of 4.8, `ClearRecheck` and `MarkStale`. `Recheck` re-resolves with current facts and the current time, so an entry held with `date_not_reached` (or any hold) that now resolves counts as changed and makes the snapshot `stale`. A change of `fx_currency_quanta` is applied through `SetQuanta(table)`: an approved version whose target's quantum no longer matches is not changed and holds with `quantum_mismatch` (a new reason after `awaiting_approval` in the selection) until a new version is approved; every released snapshot with such an entry is marked `recheck_pending` (`claim-and-numeric.md:45`: a quantum change is a policy revision). Acceptance: every version method awaiting approval and holding until approved; a quanta change holding the affected versions and marking their snapshots; each triggering operation marking exactly the linked released snapshots and no prepared, stale or withdrawn one; a mark during a recheck surviving the clear; approvers equal to the author refused; effective date before the recording date refused; accounting versions with spread or fee refused; targets outside `fx_currency_quanta` and quantum mismatches refused; version digest built by hand and changed by each field; snapshot state transitions and refusals (release by the preparer, release of a stale snapshot, withdrawal twice); `Recheck` unchanged, changed by a corrected observation, an approved void, a calendar revision and a policy version, and by a held entry that now resolves; `Op` encoding pinned and `Restore` equal to live state over 4,000 seeded histories.

## 7.4 Step 4. Conversion for billing (financial review)

Acceptance: HB-18 figures through `ConvertCharges` (USD 900 at 1350 is 1,215,000 won; 1360 gives 9,000 more in a new snapshot); a per-100 JPY quote; an inverse; per-line rate references; COM08 groups worked by hand, the amount and fee differences defined and bounded separately (each at most lines × quantum): three lines of USD 0.333 at a sales rate of 1350.5 with quantum 1 under `half_up` give rounded lines 450 each (1,350 in all) against a total converted once of 1,349 (`0.999 × 1350.5 = 1349.1495`), amount difference +1; with a fee rate of 0.1 each fee is 45 (`44.97165`), 135 in all, against the total fee rounded once of 135 (`134.91495`), fee difference 0; a case where the fee difference is non-zero; each bound at and above its limit through a test double; a negative line under `floor` and `ceiling`; the fee per line and its sum; `use` `billing` refusing a snapshot that is not released, `correction` accepting stale and withdrawn ones that were released; the self-check bound by property over 20,000 seeded cases against `math/big.Rat`.

## 7.5 Steps 5 to 9 (server)

- **5** acceptance: settings at bounds, out of range and 0; five actions and seed grants; `sample-admin-3` and non-grantees refused; another workspace byte-identical `not_found`; journal restart with every record kind, an over-maximum record refused before append, the reserve admitting a withdrawal and refusing a policy record, a truncated last record, a snapshot whose replayed digest differs giving `ErrConfig`, pinned as an invariant: any change to the resolver that changes a stored snapshot's content digest stops start-up with `ErrConfig` rather than replaying a different rate, so such a change must ship with a journal migration or the snapshot record must carry its bounded entries (the step records which; without either it is a blocking finding); a `recheck_pending` mark surviving restart and its recheck job recreated; `fx.observation_record` without evidence refused; approval by the recorder refused; a manual value deviating from the feed beyond `fx_manual_deviation_bps` refused, and with `fx_provider` `off` one deviating from the last approved value of the same source, series and pair refused (R22); `previous_recorded` and recorded-days averaging refused by `fx.policy_record`.
- **6** acceptance: the loop creates tasks only for business days without a `fetched` outcome and with attempts left; backoff respected; `fx_provider` `off` creates nothing; each `fxsim` fault recorded as its outcome; a lease lost records nothing and the attempt is retried; a second job in the workspace refused; another workspace's plan never fetched for this one; no network import in the server path (scan).
- **7** changes `policyForm` in `modules/approvals/admin.go:54-66`, which today requires `result` among the required digests, so that a policy of stage `fx_policy_approval` requires exactly `[rule]` and one of `fx_snapshot_approval` exactly `[fx]`, while the four existing stages keep requiring `result`. This is an approvals public-contract change, reviewed as such. Acceptance: existing stage policies unchanged; no stage policy refuses; policies not requiring exactly `[rule]` or `[fx]` refused at proposal; author, requester, AI and system actors refused; authority below the R14 amount and currency mismatch refused; activation and release by the author or preparer refused; each target executed once and a later version activated after an earlier one; a changed digest after approval refused (tampered subject); an append failure after execution reports `failed` and stops writes; after restart a pending request is reset by `approval_reset`; a snapshot with two target currencies refused at request; release refused `unsupported_capability` with `fx_provider` `off` and `fx_owner_decisions` `pending` (R26).
- **8** is sequenced after HYB-207 step 9, which changes the same files. Allowed files: `apps/api/server/approvalproducer.go` (`chargeInput`, `rateCandidateInput`, `candidateSchema`), `apps/api/server/financialsubject.go`, `apps/api/server/evidencerestrict.go`, `apps/api/server/approvalnormalized.go` (`prepareEvidenceInputLocked`), `apps/api/server/candidatecapture.go`, `apps/api/server/candidatepricing.go`, the approval execution paths of `apps/api/server/financialcurrent.go`, new `apps/api/server/fxcapture.go` and `apps/api/server/fxrecheck.go`, their tests, and `docs/features/HYB-209/review.md`. Schema `hb_charge_candidate_v9` is the v8 members plus `FX` and `FXResult`; conversion applies only to candidates of the boot workspace (R20). Acceptance: an execution between a trigger and its recheck job refused `evidence_stale`; a restart between a trigger and its recheck job, then the execution refused `evidence_stale` until the recreated job clears or stales the snapshot; a cross-currency capture rated in the source currency and converted after rating; a same-currency document not converted; a capture naming a snapshot that is not released, stale, withdrawn or missing a derived need refused `evidence_stale`; a held line refusing the capture; v9 not mistaken for v7 or v8, v5 to v8 bytes unchanged; the charge subject in the target currency; a corrected observation approved after release making the snapshot stale through the recheck job, the pending charge execution refused `evidence_stale`, a recapture with a new released snapshot giving a new candidate and a new request, the old request not covering it (`subject_changed`); an issued document listed `would_differ` and unchanged; re-rating with the recorded snapshot.
- **9** acceptance: a correction converts with the original snapshot after it went stale; a correction without a known snapshot refused; a posting intent recorded only after the ERP final execution with a released accounting snapshot; a books-currency quantum that differs from the ERP connection scale refused; no call leaves the process (scan and test double that fails on any call).

## 7.6 Step 10. Screens (`ui-designer`)

Screens for observations with fetch outcomes and refused deviations, calendars, policy versions, snapshots with per-line rates, stale state and re-approval, and posting intents, under `.agents/rules/service-screen-style.md`, `screen-review.md` and the product terminology rules; the `ui-designer` leads visual design and the owner verifies the screens. The B05, B08 and O03 specifications are written in that step (U3).

## 7.7 Step 11. Independent verification (QA and DBA, read-only)

QA plans and runs the acceptance of section 1 through commands, and RATE01 (same capture, same snapshot, same bytes), COM08 (the step 4 figures at system level; across two FX versions, including a case where the second version awaits approval and the affected line holds rather than converting with either version) and AUD-AR-06 (customer exception against default, a holiday, a missing published rate, an API failure, a manual import with and without approval, a manual rate deviating from the feed refused, a same-currency fee and an already-converted provider amount not converted, discounts and fees before conversion). A DBA reviews the journal format, capacity arithmetic, replay and exact-money invariants. Both are separate from the author.

# 8. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| No fallback after a fetch failure (R2) | Billing holds until a retry succeeds or a manual rate is approved | Stated cost; owner question Q2 |
| Every policy version and snapshot needs two people (R12, R13) | Slower operation; one person cannot bill in another currency | Intended; seed grants two admins |
| Stale snapshots stop pending charges (R15) | A corrected rate delays approvals | Fails toward holding; reads list what awaits re-approval |
| A trigger marks many snapshots (4.8) | Executions bound to them wait for the recheck job | Intended: no execution with a superseded rate; the job is bounded by `fx_snapshots` |
| A resolver change alters stored snapshot digests | Start-up stops with `ErrConfig` | Pinned invariant; migration or stored entries (step 5) |
| Changing candidate currency logic (R18) | A wrong amount on the main billing path | Separate schema v9, pins of v5 to v8, financial review of step 8 |
| Calendar data entered by people (R4) | A missing holiday makes a business day hold with `rate_not_published` | Holds rather than bills; two-person calendar |
| Approvals not persisted (U4) | Pending requests lost at restart | `approval_reset` (R21) |
| Journal read whole at start | Start-up time at large sizes | Measured in step 5 (residual) |
| Approval amount at the top limit (R14) | Only top-limit approvers can decide | Owner question Q8 |

# 9. Residuals and what needs the owner

**Residuals (not done by HYB-209).** A real provider and its credential handling; the display rate (R24); fees already in the target currency inside a rating policy (R18); sending posting intents to an ERP (HB-24); automatic corrections of issued documents after a rate change (R9); persistence of approvals (HB-221); per-workspace rights; operating systems other than macOS; the limits at their upper bounds in time and memory.

**Owner questions.**

| No. | Question | Default in force |
| --- | --- | --- |
| Q1 | Which rate provider (and series) is used, under which terms | None; synthetic only (R1) |
| Q2 | May an interface failure fall back to the previous business day | No; hold (R2) |
| Q3 | Which date and timezone fix a need's rate (period end, invoice date, usage date); and confirm rating in the source currency then converting, which moves pricing policies, minimums, maximums and flat amounts of cross-currency contracts into the source currency | Period end in UTC (R5); rate then convert (R18) |
| Q4 | Which averaging method and least number of days, and whether a cross average is the quotient of the legs' means | Mean of every business day; quotient of means (R6) |
| Q5 | The precision per currency (required before any real billing in another currency, R26) | `KRW:1, JPY:1, USD:0.01, EUR:0.01`, synthetic use only (R7) |
| Q6 | Which rate corrections use, and whether issued documents are corrected after a rate correction | The original snapshot; no automatic correction (R8, R9) |
| Q7 | Direction of the spread for inverse quotes; the fee on credits | HB-208 direction; fee refunded (R10, R11) |
| Q8 | Approvers, authorities and limits for FX policies and snapshots, and how limits are measured | One approver besides author and requester; top limit (R12 to R14) |
| Q9 | Lines then total, or total then allocation (COM08); lines then total under `half_up` can bill up to lines / 2 quanta more (required before any real billing in another currency, R26) | Lines then total, differences recorded, synthetic use only (R16) |
| Q10 | The ERP accounting rate policy, books currency and posting | Own approved snapshot; intent only (R19) |
| Q11 | Whether a manual rate deviating from the feed (or from the last approved value) is refused or may be acknowledged, and the threshold | Refused above 200 basis points (R22) |
| Q12 | When real billing in another currency may start | Not before Q5 and Q9 are named (R26) |

# 10. Review classes for the design review

Financial (rates, rounding, conversion, COM08, the billing path), tenant and permission (rights, confinement, `not_found`), public contract (commands, approvals stages, candidate schema, module API), DBA (journal, replay, capacity) and security (provider port, no network, no credential). One independent read-only reviewer may cover all five; step 1 needs financial review only.

# 11. Verification of this document

Run on 2026-12-03 in `/private/tmp/hyb209` on macOS (MacBook Pro):

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (script over the front matter) |
| Local Markdown links resolve | PASS |
| Backtick paths under `docs/`, `modules/`, `apps/`, `packages/` exist | PASS, except `modules/fxsim`, `apps/api/server/fxcapture.go`, `apps/api/server/fxrecheck.go` and `docs/features/HYB-209/review.md`, which steps create (round 1 run included) |
| Balanced code fences | PASS |
| `git diff --cached --check` and a single newline at end of file | PASS |
| `python3 -m unittest discover -s tests/docs_format -v` | FAIL, not from this document: seven files under `docs/features/HYB-341/` on main carry `active`, `implemented` or `verified`; this document is not listed |

Cited line numbers were read at main `e6425b36`. Source inspection only; no product test ran for this document.

# 12. Design review

Round 1 (2026-12-03, independent read-only reviewer, revision `aadd947c`): FAIL on B1 only; step 1 may start. Resolution:

| Finding | Resolution | Section |
| --- | --- | --- |
| B1 stale marking only through an asynchronous, unjournaled recheck job: an execution could pass with a superseded rate in the gap, and a restart lost the recheck | The triggering write marks linked released snapshots `recheck_pending` under the same lock and journal record; captures and executions refuse `recheck_pending`; the job clears or stales with a journaled record; replay recreates a job for every snapshot still pending; choice of mark-then-recheck over a synchronous recheck recorded with its reason; tests for an execution in the gap and after a restart in the gap | R15, R21, 4.8, steps 3, 5 and 8 |

Root decisions changed in round 1 (each "Root decision (2026-12-03), changeable"): R7 and R16 are provisional defaults and new R26 forbids real billing in another currency until the owner names Q5 and Q9; R16 defines the amount and fee differences separately; R22 refuses a deviating manual rate, comparing with the last approved value when there is no feed; R18 goes to the owner under Q3; R6 adds the cross construction to Q4; 4.8 records the mark-then-recheck choice. Step conditions written into steps 1 to 5, 7, 8, 9 and 11. A bounded re-review of these corrections is required before step 2 starts.

## 12.2 Round 2

The bounded re-review of fa732453 returned PASS WITH CONDITIONS: B1 and the four escalations resolved, step 1 may start. Its conditions bind the named steps (root decisions 2026-12-03, changeable):

- **C1 (step 3).** The recheck index covers every key the resolver consulted, including keys a held entry asked for but did not use and every business day of an average, and each need's selection scope (customer, contract, MSP level); any policy write at a level that could be selected for that scope marks the snapshot. Tests: a newly approved higher-precedence policy, and a first value for a key a held entry asked for.
- **C2 (step 5).** In HYB-209 `fx_owner_decisions` accepts only `pending`; the follow-up ticket after the owner answers Q5 and Q9 widens it. Test that `named` is refused.
- **C3 (step 8).** The snapshot-state check (`recheck_pending`, `stale`, `withdrawn`) runs before `approvals.Execute`, so a refused execution does not consume the approval.
- **C4 (R22, step 2 or 5).** The reference for a manual rate is limited to approved values within `fx_fetch_lookback_days`; an older value gives no reference and the rate follows the normal two-person approval. Noted under Q11.
