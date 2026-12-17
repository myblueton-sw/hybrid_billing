---
type: Design
title: HYB-492 S7.2b pre-issuance adjustments (server and B11)
description: Design note for step S7.2b (HYB-537). It records what the adjustments module provides, which charge an adjustment targets and when, how it changes amounts, four-eyes and separation, the journal, the additive commands, reads and reasons, trust-hold rows, the proposal-store tally, how a released adjustment reaches the issued document and the bill run, what B11 shows, restart and replay, the files, the test plan and residuals. Section 13.1 records the owner decisions.
status: stable
ticket: HYB-537
updated: 2026-12-17
tags: [HYB-537, HYB-492, adjustments, pre-issuance, four-eyes, closing, issuance, journal, B11]
sources:
  - resource: design.md
  - resource: s7-1a.md
  - resource: s7-2a-design.md
  - resource: ../HB-222/plan.md
  - resource: ../HB-231/plan.md
  - resource: ../../ui/screens/B11/spec.md
  - resource: ../../ui/screens/B11/README.md
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../../modules/adjustments/types.go
  - resource: ../../../modules/adjustments/registry.go
  - resource: ../../../modules/adjustments/draft.go
  - resource: ../../../modules/adjustments/compute.go
  - resource: ../../../modules/adjustments/release.go
  - resource: ../../../modules/adjustments/flow_test.go
  - resource: ../../../modules/rating/types.go
  - resource: ../../../apps/api/server/approvalproducer.go
  - resource: ../../../apps/api/server/billrunread.go
  - resource: ../../../apps/api/server/billrunclose.go
  - resource: ../../../apps/api/server/billrunissue.go
  - resource: ../../../apps/api/server/financialdocument.go
  - resource: ../../../apps/api/server/financialsubject.go
  - resource: ../../../apps/api/server/fxcapture.go
  - resource: ../../../apps/api/server/correctionshost.go
  - resource: ../../../apps/api/server/correctionslive.go
  - resource: ../../../apps/api/server/closingread.go
  - resource: ../../../apps/api/server/trusthold.go
  - resource: ../../../apps/api/server/inputauthorityimpact.go
  - resource: ../../../apps/console/src/modules/history/pages/credits-cases/contract.ts
  - resource: ../../../apps/console/src/modules/history/pages/credits-cases/api.ts
  - resource: ../../../apps/console/src/app/interim-panels.ts
---

# HYB-492 S7.2b pre-issuance adjustments (server and B11)

This note covers step S7.2b of [design.md](design.md) (`design.md:1034-1039`), sub-ticket HYB-537, on branch `feat/HYB-492-7-adjustments` from `origin/main` `d166c9d5` (which contains HYB-532, HYB-535 and HYB-536). Drafted on `macbook_pro`. Work resumed on `mac_mini` at `a0e7ff11`, including main `1be2e7a6`. The review class is financial, tenant and public contract, with independent design review before code (`design.md:1038`, `design.md:670-679`). This note changes no source code.

It is the companion of [S7.2a](s7-2a-design.md). S7.2a changes money **after close** on an issued document, by credit note or reissue. S7.2b changes money **before issue** on a charge that is not yet on an issued document ("unissued amounts go through S7.2b", `s7-2a-design.md:214`). The two never overlap: an issued target is refused here and sent to the correction path (`B11/spec.md` action contract, "issued targets use the correction path").

Section 13.1 governs the financial decisions. Section 16 records the design gate.

## 1. Requirements

| ID | Requirement | Source |
|---|---|---|
| B1 | Pre-issuance adjustments under four-eyes; B11 Adjustments tab live. | `design.md:1037` |
| B2 | Wired like other modules: journal with pinned format and replay tests, commands, session-bound reads, OpenAPI entries, gate check. | `design.md:612-619` |
| B3 | Post-finalization and pre-issue money changes are four-eyes; non-money actions are not. | OD-4 `design.md:94` |
| B4 | An adjustment for an unissued target starts as a draft; an issued target uses the correction path; the draft never changes an issued document. | `B11/spec.md` field contract "Pre-issuance adjustment draft", action contract `adjustment.draft`, `adjustment.cancel` |
| B5 | Adjustments need contract, approval and original references, reason and evidence. "An outage alone cannot create an SLA discount." | `B11/spec.md` "Adjustment linkage", field contract |
| B6 | Exact decimal strings; currencies are never combined. | `B11/spec.md` "Authorization, editing and navigation" |
| B7 | All public-contract changes are additive and land in `openapi.go` in the same step. | `design.md:642-644` |
| B8 | Unknown is never zero; denied scope is never disclosed. | `B11/spec.md` "State and failure interpretation" |

## 2. What exists today (Fact)

### 2.1 The adjustments module

`modules/adjustments` exists (HB-222, `../HB-222/plan.md:29`). Nothing in `apps/api` imports it (`grep -rn modules/adjustments apps/` returns nothing; `../HYB-207/design.md:71`). One `Registry` per process, one mutex, an injected clock that never moves backwards (`registry.go:46-68`, `NewRegistry` `:54`, `enter` `:61`). All state is keyed by workspace; another workspace's draft is `ErrNotFound` (`registry.go:72-78`).

- **Draft.** `Open(workspace, Draft{ID, Customer, Contract, From, To, Base, Lines}, actor)` freezes a source (`draft.go:61-107`).
  - `Base{Run, Digest, Issued, Document, Currency, Scale, Mode}`: the result the draft adjusts, identified by `Run` and its `Digest` (`types.go:83-91`). `Issued` with a `Document` means the base is already on an issued document (`draft.go:9-12`).
  - `SourceLine{ID, Charge, Quantity, Price, Amount}`; `Price` is optional and `Amount` must fit the base scale (`draft.go:14-45`).
  - A repeat with the same draft and opener returns the draft; any difference is `ErrConflict` (`draft.go:71-77`).
- **Entries.** `Add(workspace, id, revision, Entry, actor)` and `Remove(...)` change a draft at an expected revision (`stale_revision`, `draft.go:164-262`).
  - Kinds: `quantity` (a target quantity on a priced line), `fixed` (a signed non-zero amount on a line or the total), `target_total` (a target amount for a line or the total) (`types.go:32-34`, `draft.go:113-144`).
  - Reasons: `source_error` (needs a `finding`), `contract_term`, `goodwill`, `rounding`, `measurement`, `other` (`types.go:36-41`, `draft.go:118-119`). Each entry needs at least one evidence ID and a date range inside the draft's (`outside_period`, `draft.go:200-202`).
  - Refusals while adding: `no_unit_price` for a quantity entry on an unpriced line, `zero_difference`, `negative_total` (`draft.go:203-216`).
- **Arithmetic.** `compute` applies active entries in order over exact fractions. A quantity entry re-rounds `quantity × price` at the base scale and mode, so rounding telescopes (`compute.go:15-76`). Outputs: per-entry `Difference{Current, Target, Quantity, Amount}`, per-line `Adjusted`, `Source`, `Adjustment` (signed sum), `Total` (source + adjustment) and `Gross` (sum of absolute changes) (`compute.go:5-13`, `:61-66`). Every value is bounded by the decimal profile (`compute.go:72-76`).
- **Validate (check).** `Validate(workspace, id, Check{Revision, Digest, Tax, Allocation, TaxAmount, Final}, actor)` records that tax and allocation were checked for the current revision; `Final` must equal `Total + TaxAmount` (`final_mismatch`), and an assistant cannot validate (`ai_not_allowed`) (`release.go:5-49`). It seals a `Subject` digest over the draft digest, base, tax, allocation, tax amount, final and gross (`release.go:51-56`).
- **Release.** `Release(workspace, id, Release{Request, Revision, Subject, Base, Approval, Approvers}, actor)` (`release.go:167-191`). The gate order (`release.go:101-158`): form; repeat; request reuse and approval reuse (`ErrConflict`); `already_released`; assistant caller; `withdrawn`; `stale_revision`; `not_validated`; `digest_changed`; `base_changed`; `base_consumed`; non-human approver (`ai_not_allowed`); `self_approval` when an approver opened the draft, wrote or removed an entry, or validated it (`involved`, `release.go:58-69`); then `nothing_to_adjust`, `zero_difference`, `negative_total`. `Ready` runs the same gate without consuming (`release.go:160-165`).
  - **One release per base.** A released draft consumes `Run`+`Digest`; a second draft on the same base gets `base_consumed` (`release.go:99`, `:144-146`; `scenarios_test.go:258-270`).
  - **Disposition.** Unissued base → `new_run`; issued base → `correction` with the document (`release.go:179-185`).
- **Withdraw.** Any human may withdraw an open draft (`release.go:193-214`).
- **No journal support.** No `Op`, `DecodeOp` or `Restore`, like `corrections` (`s7-2a-design.md:79`). Replay must go through the public calls with the recorded clock.
- **Approvals module.** The tests show the intended four-eyes source: an `approvals` request at `StageCharge` with `Amount = Gross` and `Digests{"result": Subject}`, whose deciders become `Approvers` (`flow_test.go:41-60`).

### 2.2 The charge an adjustment can attach to

- **Charge candidate.** `pricing_policy.capture` records a `chargeCandidate{Envelope{Input, Result, FXResult}, Digest}` per workspace and ID (`approvalproducer.go:78-88`). Its `rating.Result` carries `Currency`, `Quantum`, `Mode` and `Charges[]{Rule, Kind, Line, Amount}` (`modules/rating/types.go:253-258`, `:315-330`); its input lines carry `Quantity` (`types.go:179-191`). **No unit price is recorded per charge.** A converted candidate also carries `FXResult{Currency, Total, Charges}` with per-line converted amounts (`fxcapture.go:51-55`; `modules/fx/types.go:344-394`).
- **Charge approval.** `financial_charge.request|approve` runs an `approvals` subject at `StageCharge` over the candidate digest, with `Amount` the rated (or converted) total (`financialsubject.go:235-277`, `financialchargecommands.go:71-83`).
- **Bill run.** For a period and contract, the bill-run read lists the current and stale candidates with approval state (`billrunread.go:22-35`, `:122-161`, `:239-293`), from `periodCandidates` (`billrunclose.go:41-75`). Closing items `approve` and `issue` belong to `modules/closing` stages (`modules/closing/types.go:37-42`).
- **Document.** The issuance document builder requires the document net to equal the approved charge amount (`financialdocument.go:123`: `net.String() != subject.Amount` is refused). The issue item accepts only a document whose candidate is covered by the run (`billrunissue.go:84-125`).
- **Consequence.** Today no path can bill an amount other than the approved rated total. A released adjustment therefore needs an explicit integration into the document builder and the issue check (section 8). Without it, a released adjustment would be invisible to the issued document.

### 2.3 B11 today

- B11 is under a screen-wide interim panel until S7.3c (`interim-panels.ts:35-50`, no `tab` key, so every tab is interim).
- The console reads a synthetic producer at `/api/credit-case-review` (proxied to `127.0.0.1:8806`, `proxy-config.ts:19`; `api.ts:96-145`). `AdjustmentRecord` is a read-only synthetic shape (`adjustment_kind` credit/refund/quantity_reversal, `state` draft/pending/applied/rejected; `contract.ts:95-107`). No command is connected (`commands: "unconnected"`, `contract.ts:145`).
- The README states no authoritative producer is bound (`B11/README.md:5`).

### 2.4 Precedents reused

- **Journaled host with module replay** — the corrections host (`correctionshost.go`, journal dir `corrections` at `:20`), with the clock clamp, failed flag and replay through the module (`s7-2a-design.md:260-297`).
- **Read admission** — `closingReadRights` (`closingread.go:19`).
- **Trust-hold rows** — `trusthold.go:70-72` (corrections: request and approve refuse, withdraw allow).
- **Proposal-store tally** — `correctionProposalStores` (`correctionslive.go:118-137`), appended to `fallibleProposalStores` (`inputauthorityimpact.go:18`).
- **Requester-only withdraw** — closing waivers and corrections (`not_requester`, `s7-2a-design.md:250-256`).

## 3. The invariant

**Invariant J.** For a contract's bill run in a period:
1. An adjustment never changes a recorded charge candidate, a charge approval or an issued document. It is a separate, journaled, four-eyes record over one candidate digest.
2. At most one adjustment is released per candidate digest (module `base_consumed`).
3. Once the `issue` item is done or the run is closed, no adjustment is opened, changed or released for that contract and period; money changes go through S7.2a.
4. A document recorded as `issue` evidence for a contract whose current candidate has a released adjustment carries that adjustment, and its net equals the adjusted total (section 8). Otherwise the issue is refused.
5. Every figure keeps its currency; nothing is summed across currencies.

| Path | Today (Fact) | Effect on J | Design |
|---|---|---|---|
| Adjust after issue or close | No adjustment path exists. | — | Refuse `adjustment.open`, `add`, `remove`, `submit` and `release` with `prerequisite_failed` / `document_issued` when the contract's `issue` item is done, and `run_closed` when the run is closed. The module's `correction` disposition is never reached: the host always opens with `Issued=false`. |
| Recapture after release | `pricing_policy.capture` may record a new candidate for the same contract and period. | The released adjustment's base is no longer current. | Block issue and close until explicit replacement or four-eyes retirement (§8). |
| Release after an issuance draft was approved | Drafts are built from the approved charge. | An approved draft without the adjustment would not match. | The issue check refuses it with `adjustment_missing`; the bill-run read shows "Document does not include the released adjustment". A new draft must be prepared. |
| Open draft at close | — | A pending adjustment could be silently dropped. | Close is refused with the blocker `adjustment_pending` until the draft is released or withdrawn (deviation in section 11). |
| Charge approval after release | `financial_charge.approve` approves the rated total. | The approved charge and the billed amount differ by the adjustment. | Allowed and intended under OQ-1 option B: the charge approval approves the rated evidence; the adjustment release approves the difference. Both are four-eyes. |

## 4. The model

### E1. Target: one charge candidate digest

An adjustment targets exactly one current charge candidate of one contract in one period (OQ-1 settles the window). The host builds the module draft from recorded facts only:

| Module field | Source |
|---|---|
| `Draft.ID` | the adjustment ID (command target) |
| `Customer`, `Contract` | the candidate's attribution (customer ID and contract) |
| `From`, `To` | the candidate's binding period (first and last day of the bill-run month) |
| `Base.Run`, `Base.Digest` | candidate ID and candidate digest |
| `Base.Issued`, `Base.Document` | always `false`, `""` (section 3) |
| `Base.Currency` | the billed currency: the converted currency for a converted candidate, else the rating currency (OQ-7) |
| `Base.Scale`, `Base.Mode` | Decimal places in rating Quantum and rating Mode for domestic charges. For FX use the recorded conversion Rate.Quantum scale and Rate.AmountMode, identical across all lines. Missing or inconsistent conversion evidence gives `fx_unsupported`. |
| `Lines[]` | Use `documentBilled` (fxdocument.go:12-38) with the recorded billed amount and currency as subject, even before approval. Use the charge Line ID as ID, Rule as Charge, matching input quantity, empty Price and billed Amount including FX fee. |

Require one rated charge per input ID, no duplicates or omissions. Reject a negative input quantity with `negative_quantity`. Preserve the positive document quantity independently of input usage. Check all source amounts are strictly positive. Enforce the document cap at open and add (1–100 lines, financialdocument.go:20-39). No entry creates another line.

- **Unit price.** The rating result records no unit price (section 2.2). The host does not derive one. Quantity entries are therefore refused by the module with `no_unit_price` and are not offered on B11 (residual R1).
- **Sum check.** The host refuses to open when the line amounts do not sum exactly to the candidate's billed total (`candidate_mismatch`). This keeps `Source` equal to the approved figure.

### E2. Entry kinds offered

- Require a line for both signed nonzero `fixed` changes and `target_total` targets. Refuse a total-level entry with `line_required` to avoid inventing allocation across tax codes.

- Reasons are the module reasons. `source_error` requires a finding ID (the B11 form asks for it). Evidence is one to eight IDs.
- Entry dates default to the draft range and may be narrowed; they cannot leave it (`outside_period`).

### E3. Amount rules

- Use exact decimal values for all comparisons, including document net versus Total. Require source, changes, targets and resulting amounts to fit Base.Scale and the applicable connection scale (maximum 4) without rounding or truncation. Refuse `scale_unsupported` otherwise. Before a connection is known enforce the four-place ceiling and recheck the actual connection before release and document creation.
- Total = Source + Adjustment and Gross = Σ|change|. Both increases and decreases use the same approval. Simulate add and remove in entry order before mutation, including recomputing later targets. Preserve module negative_total for negative totals, then refuse any zero or negative final line with `nonpositive_line`, including a zero total. Never drop a line.

- **One currency per adjustment** (the candidate's). Lists and totals are per currency.

### E4. The check (module `Validate`)

The check is a server step, not a person:
- `adjustment.submit` (by a human) asks the host to validate the current revision. The host calls `Validate` as the system actor `adjustment-check`, so the check never counts as an approver's involvement and needs no second human.
- Hash UTF-8 compact Go JSON string arrays with SHA-256, lowercase hex, no newline. Tax input is `["adjustment_tax_v1",candidateDigest,"net_only"]` and Allocation input is `["adjustment_allocation_v1",candidateID,candidateDigest]`, substituting recorded values. TaxAmount is zero and Final equals Total. Assess tax once on the restated net.
- Submitted means the checked revision and digest match the current draft. An edit invalidates submission and keeps all historical submitters involved.

### E5. Release (the four-eyes act)

- `adjustment.release` is sent by the approver, who is the only `Approver` in the module `Release`; `Request` = `adjustment-release:<id>`, `Approval` = `adjustment-approval:<id>`.
- Follow §7.1. No amount-limit grant in this step.

### E6. Withdraw or decline

The opener may withdraw. An independent closing approver may decline an abandoned open or submitted draft. Both call Withdraw, require a rationale and remain available under trust hold, after recapture, waiver or issue, without live candidate checks. Neither changes released money.

### E7. Derived items on the read

- **Superseded.** A released adjustment whose candidate is no longer current for its contract and period.
- **Not on document.** A released adjustment whose contract has an approved issuance draft built without it.
- **Open at period end.** An open adjustment in a period whose run has a close proposal.

## 5. Four-eyes and separation

| Step | Who | Rule |
|---|---|---|
| Open, add, remove | A human with `operate_closing` | Becomes "involved" in the module (`release.go:58-69`). |
| Submit | A human with `operate_closing` | Runs the server check (E4). The submitter is the human sending the command; the check's actor is the system. The submitter is recorded and treated as involved by the host. |
| Release | A human with `approve_closing` | Must not be the opener, any entry author or remover (module `self_approval` → `self_approval_denied`), nor any past or present submitter (host check, same code). Assistants and system actors are refused before the module. |
| Withdraw | Opener with `operate_closing` | Audited. |
| Decline | Uninvolved human with `approve_closing` | Exclude opener, authors, removers and every submitter. |

- OD-4: release is a money action and is four-eyes; open, add, remove and submit are preparation.
- The approver of the candidate's charge (`financial_charge.approve`) **may** release the adjustment: these are two different decisions. OQ-4 retains this separation.
- The rule is described in an `adjustmentSeparation` map like `correctionSeparation` (`correctionscommands.go:21`) and `closingSeparation` (`closingcommands.go:24-28`).

## 6. Journal

- **File.** `<data>/adjustments/journal`, 64 MiB maximum; canonical JSON version 1, strict decode with re-encoding comparison; record size at most `appendjournal.MaxLine − 256`; at most 64 settings records (as `s7-2a-design.md:262-266`).
- **Records.**

| Op | Body |
|---|---|
| `settings` | module limits and decimal profile identity |
| `open` | `workspace`, `actor`, `at`, `rationale`, `id`, `draft{customer, contract, from, to, base{run, digest, currency, scale, mode}, lines[{id, charge, quantity, price, amount}]}`, `candidate{cycle, period, profile, fx_snapshot}`, optional `replaces{id,subject}` |
| `add` | `workspace`, `actor`, `at`, `rationale`, `id`, `revision`, `entry{id, kind, line, target, amount, reason, evidence[], finding, from, to}` |
| `remove` | `workspace`, `actor`, `at`, `rationale`, `id`, `revision`, `entry` |
| `submit` | `workspace`, `actor`, `at`, `rationale`, `id`, `check{revision, digest, tax, allocation, tax_amount, final}` |
| `release` | `workspace`, `actor`, `at`, `rationale`, `id`, `release{request, revision, subject, approval}`, `outcome{total, adjustment, gross, digest}` |
| `withdraw`, `decline` | `workspace`, `actor`, `at`, `rationale`, `id`, `revision` |
| `retire_request`, `retire_approve`, `retire_cancel` | Common workspace, human actor, timestamp, rationale, release ID, release subject and unique request ID. Approval and cancellation bind the recorded request digest. |

- **Clock.** Record time is `max(clock, host.at)`; the module clock returns `host.at` (as `s7-2a-design.md:272`).
- **Write order.** Validate the command, run the live checks, call the module in memory, then append. If the append fails, the host marks itself failed; later commands and reads answer `dependency_unavailable`. The module state cannot be rolled back in memory; a restart restores the last journaled state.
- **Replay.** Rebuild all submitter sets, check separation and revision, replay decline as Withdraw and apply §8 resolution records as host-only transitions with strict prior-state checks. Reject orphan, duplicate or inconsistent links. Each record sets `host.at` and calls the same module method with the recorded input: `open` → `Open`, `add` → `Add`, `remove` → `Remove`, `submit` → `Validate` (system actor), `release` → `Release`, `withdraw` → `Withdraw`. The `release` record's `outcome` must equal the replayed outcome; otherwise start fails with `ErrConfig`. Replay reads no pricing, closing or issuance state. Any module refusal during replay fails start with `ErrConfig`.
- **Tenant.** Every record carries the session workspace; the module and host maps are keyed by it.
- **Limits.** `adjustments.Limits{Workspaces: 64, Drafts: 10000, Lines: 100, Entries: 100, Evidence: 8}`; a candidate with more than 100 charge lines is refused with `limit`. Read pages hold at most 100 rows.

## 7. Commands, reads and the OpenAPI contract (all additive)

### 7.1 Commands

| Command | Target | Fields | Right | Trust hold |
|---|---|---|---|---|
| `adjustment.open` | adjustment ID (≤ 100 bytes, `[A-Za-z0-9._:-]`) | `candidate`, `candidate_digest`, optional `replaces` and `replaces_subject` together | `operate_closing` | refuse, `reasonChange` |
| `adjustment.add` | adjustment ID | `revision`, `entry`, `kind` (`fixed`, `target_total`), `line` (required), `amount` or `target`, `reason`, `evidence` (comma-separated IDs), `finding` (required for `source_error`), `from`, `to` (optional) | `operate_closing` | refuse, `reasonChange` |
| `adjustment.remove` | adjustment ID | `revision`, `entry` | `operate_closing` | refuse, `reasonChange` |
| `adjustment.submit` | adjustment ID | `revision`, `digest` | `operate_closing` | refuse, `reasonChange` |
| `adjustment.release` | adjustment ID | `revision`, `subject` | `approve_closing` | refuse, `reasonChange` |
| `adjustment.withdraw` | adjustment ID | revision | `operate_closing`, opener only | allow, `reasonPending` |
| `adjustment.decline` | adjustment ID | revision | `approve_closing`, independent | allow, `reasonPending` |
| `adjustment.retire_request` | release ID | subject, request | `operate_closing` | refuse, `reasonChange` |
| `adjustment.retire_approve` | release ID | subject, request, request_digest | `approve_closing` | refuse, `reasonChange` |
| `adjustment.retire_cancel` | release ID | subject, request, request_digest | `operate_closing`, requester only | allow, `reasonPending` |

All ten commands require a human, the indicated current right and a rationale. The first seven ship in S7.2b-1, the retirement commands in S7.2b-2. Apply dependency, authorization, form and workspace lookup before disclosing state. Exact repeats bind actor, target, operation, rationale and payload and return recorded results without appending. Conflicting reuse returns `invalid_stage` except for the release rule below.

**Open and live checks.** After repeat handling check candidate existence, digest (`evidence_stale`), current membership (`candidate_not_current`), matching cycle and contract target (`target_missing`), `run_closed`, `document_issued`, `contract_waived`, then replacement validity (§8), limit, FX, shape/sum (`candidate_mismatch`), quantity, scale and positivity. Apply the same live checks to edits, submit and release under the same serialized command boundary as capture, waiver, issue and close. Check submitted revision before release.

**Release.** On a released draft return the exact repeat first, otherwise `already_released` before Ready can report request reuse (release.go:113-121). For new releases run Ready, reject every involved submitter, repeat live checks, require the §8 document path, then Release and append. Before integration all otherwise ready releases return `document_path_unavailable`.

**Withdraw and decline.** After repeat handling check opener for withdraw (`not_opener`) or independence for decline (`self_approval_denied`), then released, withdrawn and stale revision in order. Journal the distinct action and remove the draft from the opener tally once.

**Mapping.**

| Module or server result | Code / reason |
|---|---|
| `self_approval` | `self_approval_denied` |
| `stale_revision`, `digest_changed`, `base_changed` | `evidence_stale` |
| `not_validated` | `prerequisite_failed` / `not_submitted` |
| `zero_difference`, `negative_total`, `nothing_to_adjust`, `no_unit_price`, `outside_period`, `entry_removed`, `base_consumed`, `released`, `withdrawn`, `already_released` | `prerequisite_failed` / that reason |
| `ai_not_allowed` | unreachable: the host refuses non-humans first; mapped to `internal_error`, host marked failed |
| `final_mismatch` | unreachable: the host computes `Final`; same treatment |
| `ErrConflict` | `invalid_stage` (the framework has no idempotency-conflict code, `s7-2a-design.md:567`) |
| `ErrNotFound` for the draft | `permission_denied`; for a line, `prerequisite_failed` / `line_unknown` |
| `ErrLimit` | `prerequisite_failed` / `limit` |
| `ErrInvalid` | `invalid_request` |
| Unknown removal entry (draft.go:231-234) | `prerequisite_failed` / `entry_unknown` |
| Withdraw by anyone but the opener | `prerequisite_failed` / `not_opener` |

**Pinned reasons** (`pinnedAdjustmentReasons` in `capturereasons_test.go`):

```
already_released, base_consumed, candidate_mismatch, candidate_not_current, contract_waived, document_issued,
document_path_unavailable, entry_removed, entry_unknown, fx_unsupported, limit, line_required, line_unknown,
negative_quantity, negative_total, no_unit_price, nonpositive_line, not_opener, not_submitted, nothing_to_adjust,
outside_period, released, run_closed, scale_unsupported, target_missing, withdrawn, zero_difference
```

Pin the applicable subset on each command. Use `prerequisite_failed` for named reasons only. Keep closingReasons unchanged. Pin `adjustment_missing` on issue, `adjustment_pending` on close proposal and approval, `adjustment_superseded` on both close commands and issue, and `adjustment_missing` on both close commands when checking completed evidence. Copy each slice before extending it (closingcommands.go:39-44, capturereasons_test.go:53-60).

`run_closed` reuses the closing name; `document_issued` is new and points the console to the I01 correction path.

**Outcome fields.** `adjustment`, `state`, `revision`, `digest`, `source`, `adjustment_total`, `total`, `gross`, `currency`, and after release `released_at`, `approver`.

### 7.2 Reads

| Route | Result |
|---|---|
| `GET /api/v1/adjustments?period=YYYY-MM[&contract=][&after=]` | `adjustments`: rows by open time then ID, each with `id`, `state` (`open`, `submitted`, `released`, `withdrawn`), `contract`, `customer`, `period`, `candidate`, `candidate_digest`, `currency`, `source`, `adjustment`, `total`, `gross`, `revision`, `opener`, `opened_at`, `submitter`, `submitted_at`, `approver`, `released_at`, `withdrawn_at`, `digest`, `subject`, `flags` (`superseded`, `not_on_document`, `open_at_close`). `totals` per currency: `source`, `adjustment`, `total` over released, current adjustments only. `partial`. `next`. |
| `GET /api/v1/adjustments/{id}` | One adjustment with `lines[{id, charge, quantity, amount, adjusted}]`, `entries[{id, kind, line, target, amount, reason, evidence, finding, from, to, author, written_at, active, removed_by, removed_at}]`, `differences[]`, `check`, `outcome`. |

- **Admission.** `closingReadRights`, session, CSRF, session workspace only.
- **404.** An unknown ID, another workspace's ID, a malformed detail ID answer the same body apart from `request_id`.
- A valid list month without a cycle returns 200 with empty rows, no totals and `no_bill_run: true`.
- **422.** `period` is required on the list; anything else malformed is `invalid_request`.
- **503.** `dependency_unavailable` while the host is absent or failed.
- **Partial.** Totals cover all matching rows before pagination only on complete reads. `flags` read pricing, closing and issuance live; if any is unavailable, `partial` is `true` and flags are unknown. Omit totals entirely, including on bill-run reads with incomplete adjustment data.

### 7.3 OpenAPI, catalogue and tally

- New `adjustmentsopenapi.go`, called with one line from `openapi.go`.
- The commands in §7.1 appear in the catalogue with `x-reasons` and body notes for `evidence` and the entry fields.
- `boundary.go` gets `s.adjustmentRoutes(mux)`.
- **Proposal-store tally.** `adjustmentProposalStores = []fallibleProposalStore{{name: "adjustment_drafts", prefix: "adjustment", rechecked: false, tally: adjustmentTally}}`, appended to `fallibleProposalStores`. The tally counts open and submitted drafts per opener and pending retirement requests per requester in the boot workspace, and answers `gate.ErrUnavailable` when the host is failed. `rechecked` is `false` because release does not re-check the opener's rights. A test pins the store and its flag, like `correctionsimpact_test.go`.

## 8. How a released adjustment reaches the bill run and the document

### 8.1 Binding and resolution

Use the session workspace, cycle, contract and month throughout. Enumerate all releases in that scope, excluding only explicitly replaced or retired records. Never infer retirement from an empty query. Fail closed on unavailable dependencies. Before close, use periodCandidates for liveness and distinguish missing approval from supersession. A new ID alone does not invalidate a still-current candidate (billrunclose.go:41-81). A stale or waived base leaves an unresolved release. Refuse both issue and close with `adjustment_superseded` until resolved. Block waiver approval over active releases with that same pinned reason. Existing drafts on waived targets can still be withdrawn or declined.

- Replacement requires an explicit reference at open to one unresolved release on a different stale base in the same scope and currency. Show the link to both humans. Bind it into the submitted approval subject by hashing the array of tag `adjustment_replace_v1`, module subject, old ID and old subject as in E4. Verify this external subject before passing the original module subject to Ready and Release. Recheck unresolved state at release. Invalid, foreign or already resolved links give `permission_denied` for absent/foreign and `evidence_stale` for changed local state. One release record atomically activates the new adjustment and resolves the old one. No amount transfers automatically.
- Retirement is available only for an unresolved superseded release before close, including after issue if recapture invalidated the evidence. An operator requests it and a different approver confirms it. Prior participation in the original adjustment, including release, does not disqualify either human. Compare authenticated human IDs and reject the retirement requester as approver even if that person has both rights. The E4 request digest covers tag `adjustment_retire_v1`, workspace, cycle, contract, release ID, subject, request ID, requester and rationale. Validate the link, pending request and digest on approval and recheck supersession. Refuse self-approval, stale evidence and conflicting transitions with `self_approval_denied`, `evidence_stale` and `invalid_stage` respectively. The requester can cancel before approval. A new request supersedes an abandoned pending request on the same release with a new unique ID, invalidating the earlier digest. Replacement also invalidates pending retirement. Cancellation alone never clears a blocker. Never mutate issued lines or unconsume a module base.
- Expose resolution state, linked IDs and subjects, pending request ID, digest, actors, times and reasons on the authorized detail read. Include retirement and replacement actions on B11 with these references and the §7.1 gates.

### 8.2 Document and issue

Keep release disabled in S7.2b-1. In S7.2b-2 require a supported external invoice connection and a constructible document shape. Refuse `document_path_unavailable` on an unsupported path or a second active release on a different current candidate for the same contract and cycle. The current builder covers one candidate. Preflight the same shape, mapping, scale, size and line rules as the builder. Missing approval alone does not preclude preparation under OQ-1. Recheck at issue even when a prior gate passed.

Keep documentCandidateShape's original subject validation. In financialDocumentBasis add an optional adjustment proof (omitempty) containing release ID, subject, base run and digest, currency, total and ordered line tuples of Line, billed source amount and adjusted amount. Include it in the document digest and issuance origin. Verify against the journaled release at creation and use. Replay from the recorded proof without consulting current pricing. Match exactly one line per original Line ID. Retain Rule, Kind, source mapping, Product, Unit, positive Quantity, TaxCode and Evidence. Keep original evidence and attach the release reference via the proof. Substitute the exact positive adjusted value for charge.Amount in both submission Net and the corresponding issuance amount calculation. Supply and review nonnegative Tax once on each adjusted net. Compare summed net to proof total and ExpectedNet by exact value. Preserve the unadjusted path (financialdocument.go:87-145,202-215). S7.2a reads the resulting issued line Amount and Tax. Its remaining balance is that Amount less credits, never the original rated value (correctionslive.go:39-54, correctionshost.go:292-295).

At issue, compute the binding set from **every** active release whose (Run, Digest) belongs to issueCandidates for the contract (billrunissue.go:120-146). Require existing coverage gates and exact proof-set equality, including amounts, line identities and subjects. Refuse `adjustment_missing` for a missing, extra, stale or mismatched proof, including an otherwise covered sibling document or an unrepresentable multi-base set. Rebuild the document. Apply this same predicate to documentCovered, issueEvidenceCurrent and stale evidence replacement (billrunissue.go:167-210). A prior completion cannot bypass verification.

### 8.3 Close and reporting

In S7.2b-1 already guard billRunSnapshot against open or submitted drafts (`adjustment_pending`) before skipping waived targets. In S7.2b-2 check unresolved releases before ordinary readiness, require every active release in the proposed coverage and verify any completed issue evidence as above. Recompute at proposal and approval under serialization. Store sorted release tuples (run, digest, ID, subject, currency, total, difference) inside each billRunCustomer as an omitempty slice covered by billRunDigest (billrunclose.go:125-181). Reject a changed proposal digest. After close, use only the frozen customer candidates and release tuples for binding and reporting, even after pricing changes. Missing referenced journal evidence fails closed. Old records with no field retain their bytes and digest.

Report per candidate in its bill-run month, grouped by billed currency. Keep charge rated. Add adjustments with IDs, states, totals, differences and flags. Compute charge_after_adjustments as charge plus each binding difference once, including goodwill with its reason. Use that amount for margin wherever consumed, including B08 and U01. Omit dependent figures on partial or unresolved coverage.

## 9. Tenant boundary

- Commands take the workspace from `ctx.Workspace`; reads from the session.
- The candidate is looked up in the session workspace before any other check; a missing and a foreign candidate answer the same `permission_denied`.
- Adjustment IDs are looked up only in the session workspace; foreign IDs are indistinguishable from missing ones in commands and reads.
- Journal records never take the workspace from input.
- The module keys every map by workspace (`registry.go:38-43`).

## 10. B11 Adjustments tab

**Scope.** Only the Adjustments tab goes live in S7.2b. The other B11 tabs keep the interim panel until S7.3c. `interim-panels.ts` changes from a screen-wide entry to per-tab entries for `balances`, `reservations`, `cases` and `payment-terms`.

**Live data.** For the administrator audience, the tab reads `GET /api/v1/adjustments` through the console's session client, not the synthetic `/api/credit-case-review` producer. The synthetic `AdjustmentRecord` view stays for other audiences until S7.3c.

**Layout (MSP).**
- **Scope bar.** Month (bill-run months), customer filter, Refresh.
- **Table.** Customer and contract · Charge (candidate) · Source total · Adjustment · Total after adjustment · State · Opened by. Amounts through the shared `Amount` component, decimal strings, currency always shown, no cross-currency sum. Flags as text badges: "Charge changed after release", "Not on the document yet", "Open at close".
- **Totals per currency.** Source, Adjustment, Total after adjustment, for released and current adjustments, with the note that currencies are never combined.
- **Detail** (on row open). Lines with source and adjusted amounts; entries with reason, evidence, finding, author and time, removed entries struck through with who removed them; differences; check; outcome.
- **Actions.**
  - "New adjustment": pick a contract and its current charge in an open month.
  - "Add change" (fixed amount or target), "Remove change", "Submit for approval", "Approve and release", "Withdraw".
  - Each blocked action stays visible and focusable (`aria-disabled`) with the reason and the remedy. Examples: "This month's bill run is closed. Correct the issued document instead." with a link to I01; "You opened or changed this adjustment, so another person must approve it."; "The opener can withdraw. An independent approver can decline."
- **Rights line.** Preparing and withdrawing need the closing-operator right. Declining and approving need the closing-approver right; the server checks again.

**Enterprise mode** (mode table; nouns only, amounts and actions unchanged).

| MSP | Single enterprise | Group |
|---|---|---|
| customer | department | group company |
| bill run | chargeback run | bill run |
| invoice / document | statement | invoice or statement |
| Correct the issued invoice | Correct the issued statement | Correct the issued document |

**States.**

| State | Shown |
|---|---|
| Loading | "Reading adjustments…" |
| Empty | "No adjustment in {month}. Charges are billed as rated." Not a zero amount. |
| Unknown (read failed, 503, partial flags) | "Adjustments could not be read, so they are unknown, not none." with the request ID; no actions. With `partial`, rows show and flags read "Not checked". |
| Denied (403, no closing read right) | "You need a closing right to see adjustments." No counts or totals. |
| No bill run for the month | "There is no bill run for {month}, so there is nothing to adjust." |
| Closed month | Rows show read-only, with "Closed months are corrected on the issued document" and a link to I01 Corrections. |

**Languages.** EN, KO and AR (RTL), with new terms added to the glossary (adjustment, source total, adjustment, total after adjustment, submit for approval, release). KO and AR are AI drafts pending TW and native-language review.

**Approval inbox.** B09 does not list adjustments in S7.2b (residual R5).

## 11. Files and step split

**Proposed split** (root decision, for review):
- **S7.2b-1 (server host).** Sections 4 to 7 and 9. Allowed by the step: new `apps/api/server/adjustments.go` (host and journal), `adjustmentscommands.go`, `adjustmentsread.go`, `adjustmentsopenapi.go`, `adjustmentslive.go` (live checks and tally), tests; one line each in `boundary.go` and `openapi.go`.
- **S7.2b-2 (document and bill-run integration).** Section 8. Deviations from the step's allowed files.
- **S7.2b-3 (B11 console).** Section 10.

| ID | Step | File | Change |
|---|---|---|---|
| D-1 | S7.2b-1 | `admin.go` | One line in the definitions list |
| D-2 | S7.2b-1 | `trusthold.go`, `trust_hold_test.go` | Seven rows in step 1 and three more in step 2 |
| D-3 | S7.2b-1 | `capturereasons_test.go` | `pinnedAdjustmentReasons` |
| D-4 | S7.2b-1 | `server.go` start and close paths | Open and release the adjustments journal |
| D-5 | S7.2b-1 | `inputauthorityimpact.go` | Append `adjustmentProposalStores` |
| D-6 | S7.2b-2 | `financialdocument.go`, `financialissuancedraft.go` | Restated lines, proof and expected net |
| D-7 | S7.2b-2 | `billrunissue.go` | `adjustment_missing` |
| D-8 | S7.2b-1 and 2 | `billrunclose.go`, `closingcommands.go` | `adjustment_pending` blocker; release tuples in close digest, waiver guard and command-specific pins |
| D-9 | S7.2b-2 | `billrunread.go`, `billrunopenapi.go` | Additive `adjustments` (and OQ-8 fields) |
| D-10 | S7.2b-3 | `apps/console/src/modules/history/pages/credits-cases/**`, `app/interim-panels.ts` (+ test), `app/ScreenBody.tsx`, `service/admin.ts` (`CommandId`), `docs/ui/screens/B11/*`, glossary | Live Adjustments tab |

A type-checked guard test, like the corrections no-mutation guard, keeps `adjustments*.go` free of closing, issuance and pricing mutations.

## 12. Test plan

**S7.2b-1 literal cases:**
- Every refusal of section 7.1 in order, with adjacent pairs: missing candidate before stale digest; not current before closed; closed before issued.
- **One release per candidate.** Two drafts on one candidate: the second release gets `base_consumed`; a draft on a recaptured candidate releases.
- **Separation.** Opener, entry author, remover and submitter cannot release (`self_approval_denied`); assistant and system callers are refused; withdraw by a non-opener gets `not_opener`.
- **Arithmetic.** Fixed and target entries on a line; removal recomputes; `zero_difference`, `negative_total`; reject total-level entries, zero totals and nonpositive lines, including after removal.
- **Lines.** Line amounts that do not sum to the candidate total: `candidate_mismatch`. A quantity entry is refused (`no_unit_price`).
- **FX.** A converted candidate opens in the converted currency with per-line converted amounts (OQ-7); a converted candidate without them gets `fx_unsupported`.
- **Idempotency.** Identical repeats of open, add, remove, submit and release return the same result with no journal line; a differing release on a released draft returns `already_released` before Ready. Other conflicting repeats get `invalid_stage`.
- **Trust hold.** Five refused, withdraw and decline allowed (+7). Step 2 adds two refused and cancellation allowed (+3).
- **Tenant.** Another workspace's candidate and adjustment answer exactly like missing ones (command bodies and read 404 bodies, apart from `request_id`).
- **Tally.** Open and submitted drafts are counted per opener; a failed host answers unavailable; the store's `rechecked` flag is pinned.
- **Release gate before integration.** `document_path_unavailable` while S7.2b-2 is absent.

**Journal:** pinned canonical records per op; strict decode; replay after every op gives the same views and read bodies with pricing empty; a release record whose outcome differs fails start; an append fault marks the host failed and journals nothing; a backwards clock still gives non-decreasing times.

**Properties** (seeded, 200 seeds × 150 steps of open, add, remove, submit, release, withdraw and recapture, against an independent cents model):
- P1: `total = source + Σ changes`, exactly, per adjustment.
- P2: per line, `adjusted = amount + Σ changes on that line`; Σ adjusted = total.
- P3: candidates, charge approvals and issuance drafts are byte-identical before and after any sequence.
- P4: at most one released adjustment per candidate digest.
- P5: replay gives identical host state and read bodies.
- P6: totals are per currency; no amount is summed across currencies.

**S7.2b-2:** document net equals the adjustment total and carries its lines; issue without them is `adjustment_missing`; close with an open draft is `adjustment_pending`; the close record lists released IDs; bill-run read fields; legacy close bytes and digest pins remain unchanged.

**S7.2b-3 (console):** model tests for figures, flags and gates; render tests for loading, empty, unknown, partial, denied, no bill run, closed month, open, submitted, released and withdrawn; blocked actions with reasons; EN/KO/AR and enterprise nouns; 1024 px table fit.

**Additional cases from round 1.** Test abandoned draft decline under hold, every historical submitter, stale check after edit, unavailable and waived targets, removal of unknown entries, exact repeat versus conflicting release, FX fee and scale boundaries, 100/101 lines, no-cycle and partial reads. After issue and recapture, have the original operator request retirement and the original releaser approve it. Reject self-approval. Verify issue and close remain blocked until approval, then recheck ordinary evidence gates and replay. Test recapture before and after issue, explicit replacement, retirement separation, superseded request replay, stale proposal, waived and sibling coverage, frozen close after recapture and legacy replay. Prove a restated line of 80 originally billed at 100 with 30 credited permits only 50 further credit. Exercise actual release success only with integration enabled.

**Gates:** `go test -race ./modules/adjustments/... ./apps/api/server/...`, the full API suite alone, console tests and build, the 1,500-line limit, the no-comments check, docs format tests.

## 13. Owner questions

These are historical options. Section 13.1 supersedes the recommendations.

| # | Question | Options | Recommendation |
|---|---|---|---|
| OQ-1 | When may an adjustment be made? | **A.** Only before the charge is approved; the charge approval then approves the adjusted figure (changes `financial_charge` semantics). **B.** From capture until the `issue` item is done or the run closes; the rated charge approval stays as is and the adjustment is a separate four-eyes difference. **C.** Only after the charge is approved and before issue. | **B.** The rated evidence and its approval stay immutable, the adjustment is a visible separate decision, and the window ends exactly where S7.2a begins. |
| OQ-2 | May a pre-issuance adjustment increase the amount? | **A.** Yes, under the same four-eyes. **B.** Yes, but an increase needs an approver with a pricing right as well. **C.** Decreases only. | **A.** Before issue the customer has not been billed; under-billing from a source error must be fixable, and both directions are four-eyes. |
| OQ-3 | How is tax treated? | **A.** Adjustments are net; tax is assessed once on the adjusted net when the document is prepared, as today. **B.** The adjustment carries its own tax difference entered at submit. | **A.** One tax assessment per document, no derived tax in the adjustment (consistent with S7.2a Q3, explicit tax lines). |
| OQ-4 | Who may release? | **A.** `approve_closing` plus module separation (opener, authors, removers, submitter). **B.** A also requires an `approvals` charge-stage authority grant whose limit covers `Gross`. **C.** A, and also not the approver of the candidate's charge. | **A** for S7.2b, with B as a follow-up when authority limits are configured for closing. |
| OQ-5 | What happens to a released adjustment when the charge is recaptured? | **A.** It stays on the old candidate and is flagged; the new candidate needs its own adjustment. **B.** It carries over automatically. | **A.** The basis changed; carrying a difference over could double-count. |
| OQ-6 | How does the adjustment appear on the document? | **A.** Separate lines "Adjustment: {reason}" referencing the adjustment. **B.** Charge lines restated at the adjusted amounts. | **A.** The customer and audit see the rated charge and the change separately. |
| OQ-7 | In which currency is a converted charge adjusted? | **A.** The billed (converted) currency, using the recorded per-line converted amounts. **B.** The rating currency, converted again at the recorded snapshot. **C.** Not allowed for converted charges. | **A**, refusing `fx_unsupported` when per-line converted amounts are not recorded. No new conversion happens. |
| OQ-8 | What do B08 and U01 report as charge and margin? | **A.** `charge` stays rated; add `charge_after_adjustments`; margin on the adjusted charge. **B.** `charge` becomes adjusted. **C.** Both rated; adjustments only on B11. | **A.** Additive; the rated figure keeps its meaning and margin reflects what is billed. |
| OQ-9 | Which period does an adjustment report in? | **A.** The candidate's bill-run month. **B.** The month it is released. | **A**, consistent with S7.2a Q9. |
| OQ-10 | Is `goodwill` reported separately (for example as a discount) from error corrections? | **A.** Same figure, reason shown. **B.** Separate "Goodwill" total per currency. | **A** for S7.2b; B when discount reporting is designed. |

### 13.1 Owner decisions (2026-12-14)

The owner answered every question. The decisions below govern sections 4 to 10.

| # | Decision |
|---|---|
| OQ-1 | **B.** An adjustment may be made from capture until the `issue` item is done or the run closes. The rated charge approval stays unchanged. |
| OQ-2 | **A.** Increases are allowed under the same four-eyes. |
| OQ-3 | **A.** Adjustments are net only. Tax is assessed once on the adjusted document. |
| OQ-4 | **A.** Release needs `approve_closing` plus module separation. Authority-limit grants are a follow-up. |
| OQ-5 | **Changed from the recommendation.** If a released adjustment's candidate is recaptured or superseded, issue and close are refused (`adjustment_superseded`) until one of two things happens: a replacement adjustment is released on the new candidate, or a journaled four-eyes retire is recorded. Nothing is carried over automatically, and nothing is dropped silently. This answers design review BL-2(a). |
| OQ-6 | **B.** Charge lines are restated at the adjusted amounts, so documents carry no negative lines and S7.2a's per-line remaining amount stays correct (design review BL-3). Each restated line references the rated amount and the adjustment. A total-level entry is either refused or allocated pro rata to the lines; the correction pass decides which and records it. |
| OQ-7 | **A.** The billed currency, from the document's billed lines (`documentBilled`, amount plus fee). No new conversion happens. |
| OQ-8 | **A.** `charge` stays rated. Add `charge_after_adjustments`. Margin is computed on the adjusted figure. |
| OQ-9 | **A.** The candidate's bill-run month. |
| OQ-10 | **A.** Goodwill sits in the same figure and is distinguished only by its reason. |

## 14. Root decisions proposed (for review)

| # | Decision |
|---|---|
| R-a | The host always opens with `Issued=false`; issued targets go to S7.2a (`document_issued`). |
| R-b | The check (`Validate`) is a server step by the system actor on `adjustment.submit`; the submitter cannot release. |
| R-c | Only the opener withdraws. An uninvolved approver can decline. |
| R-d | No unit price is derived; quantity entries are unavailable until rating records unit prices. |
| R-e | Release is refused with `document_path_unavailable` until S7.2b-2 lands. |
| R-f | Close is refused while an adjustment of the period is open or submitted. |
| R-g | Rights reuse `operate_closing` and `approve_closing`, as corrections do. |
| R-h | B11: only the Adjustments tab goes live; approval happens on B11, not B09, in S7.2b. |

These proposals grant no deployment, merge, payment or real-account permission.

## 15. Residuals

- **R1.** Quantity entries are unavailable: the rating result records no unit price.
- **R2.** Numbering is not wired; documents with adjustment lines are approved drafts counted as issued (`s7-1a.md:104`).
- **R3.** Issuance drafts exist only under the sample seed; S7.2b-2 document integration inherits that limit (`s7-2a-design.md:576`). Adjustments themselves need only candidates.
- **R4.** Enterprise chargeback statements: the document builder accepts only the external-invoice path (`financialdocument.go`, `organizations.ExternalInvoice`); release is gated until the statement path exists.
- **R5.** B09 does not list pending adjustments.
- **R6.** Shared-pool chargeback publication is not adjusted by this path.
- **R7.** No receivable or ERP effect; those follow S7.3 and S8.2.

- **R8.** Draft, entry and journal caps can exhaust capacity. Reject new work at the limit, reserve space for outstanding withdrawal or decline records before accepting writes and fail closed on I/O errors. No compaction in scope.

## 16. Review record

| Round | Reviewer | Outcome |
|---|---|---|
| 1 (2026-12-14) | Independent design review (financial, tenant, public contract) | FAIL. Three blockers: BL-1 close can stall (only the opener withdraws); BL-2 a released adjustment can drop off the bill; BL-3 §8 cannot be built as written and double-credits through S7.2a. Eight REQUIRED items, RQ-1 to RQ-8. All are listed in `docs/handoff/2026-12-16-hyb492-handoff.md` §3, at the handoff revision. |
| 2 (2026-12-17) | Independent financial/data and tenant/contract reviewers on mac_mini, blob `78a9e504` against `a0e7ff11` | FAIL. BL-1, BL-3 and RQ-2 through RQ-8 addressed at design level. BL-2 remains blocking. RQ-1 has a conflicting test expectation. |

**Historical findings at eec35d29.** After issue and recapture, §7.1 bars replacement and §8.1 excludes both original participants from retirement approval. A two-person team cannot clear the close blocker. On owner reopening, review permitting a distinct retirement requester and approver without excluding both solely for previous participation. Keep OQ-5 in force. Align §12's differing release repeat with §7.1's `already_released`. For FX preserve subject.Currency even though fxdocument.go:38 returns the source currency with converted charges.

**Verification on mac_mini, 2026-12-17.** Static source and contract review as above. PASS for `git diff --check` and Python checks of front matter, source paths, links, fences and credential patterns on the reviewed file. FAIL for `python3 -m unittest discover -s tests/docs_format -v` due to existing status values in HYB-341. Implementation and runtime checks remain pending.

**Owner reopening on 2026-12-17 (HYB-537, eec35d29, mac_mini).** The owner authorized the two-person retirement rule in §8.1. The original participants may act with current rights and distinct requester and approver identities. OQ-5 remains binding. Section 12 now follows §7.1 for differing releases.

**Reopening review (2026-12-17, mac_mini).** PASS by independent financial and permission/contract reviewers on blob `aacd6b4c` against `eec35d29` for BL-2 and RQ-1. Static design only. Implementation and runtime verification are pending.

### S7.2b-1 change evidence (mac_mini, 2026-12-17)

[Draft PR 948](https://github.com/myblueton-sw/hybrid_billing/pull/948) carries the host at `1a0db877`. Independent financial/data and tenant/permission/contract reviews initially failed on withdrawn resubmission, pending reservation accounting, approval refusal propagation and the quantity command enum. Bounded re-review passed after correction. An absent usage quantity stays absent in the original journal and detail response. Only the unpriced module copy uses a zero placeholder. Approval cannot release money in this step.

- FAIL on the initial change against `422321fe` with `go test -count=1 -timeout 8m ./apps/api/server -run '^Test(Adjustment.*|TheCaptureReasonsArePinnedInTheCatalogueAndDocument|HoldTableIsExplicitAndComplete|ProposalStoresCoverEveryProposingNamespace|SourceRules)$'`. Sample open failed on missing quantity and the source guard rejected the decimal import. The amount generator, proposal store coverage, trust-hold table and reason pins passed in this run.
- PASS on the corrected files at `1a0db877` with `go test -count=1 -timeout 8m ./apps/api/server -run '^Test(AdjustmentHTTP|AdjustmentReplayAndFault|SourceRules)$'`. Covers HTTP draft, quantity refusal, separation, release gate, close after proposal, decline, refused resubmission, journal restart and append fault. Reused the unchanged passing checks. Staged whitespace passed.
- UNVERIFIED for the remaining §12 scenarios, including full refusal ordering, multi-operation model properties, mutation guard, race and full suites. The amount generator covers line positivity only. Successful release, replacement, retirement, document and frozen snapshot integration belong to S7.2b-2. Console and owner screen verification belong to S7.2b-3.

### S7.2b-2 and S7.2b-3 evidence (2026-12-17, mac_mini)

The owner requested invoice integration through B11 followed by the FOCUS and MSP work. Draft PR 948 carries the server changes at `aaf4ed4a`. Independent financial/data and contract/permission reviews found lost frozen siblings, packet capacity, retirement succession and missing linked subjects. The bounded re-review passed. Release is enabled only on the supported synthetic document path.

- PASS on the initial server batch against `56ce92e0` with `go test -count=1 -timeout 8m ./apps/api/server -run '^Test(Adjustment.*|CustomerMoneyIsTheBillRunMoneyForTheSameCustomerAndPeriod|CustomerChangeIsExactAgainstThePreviousPeriod|CustomerChargeLeavesWaivedRowsOutAndNamesPartialSums|TheCaptureReasonsArePinnedInTheCatalogueAndDocument|HoldTableIsExplicitAndComplete|ProposalStoresCoverEveryProposingNamespace|SourceRules|FinancialDocumentPacketDerivesOwnedSnapshots|BillRunIssueCompletesTheClosingItemWithTheApprovedDocument|BillRunCloseRefusesIssueEvidenceOutsideTheSnapshot|ClosingRecordFormatIsPinned)$'`.
- PASS on the corrections at `aaf4ed4a` with `go test -count=1 -timeout 8m ./apps/api/server -run '^Test(AdjustmentDocumentBinding|BillRunReadFollowsTheStatusRuleThroughCloseAndLateData|BillRunIssueAfterCloseUsesTheClosedCandidates|BillRunReadsArePinnedInTheDocument|SourceRules)$'`. The adjusted synthetic packet has net 16 from rated 15. A fresh retirement request invalidates the old digest. The regression covers closing with late data. No full suite, real ERP or exhaustive §12 coverage. Direct replacement replay and full adjusted issuance through restart remain unverified.
- B11 routing, reads and commands are in the same commit as this record. PASS after correcting the interim tab heading assertion with `node_modules/.bin/tsx --test src/app/interim-panels.test.ts src/modules/history/pages/credits-cases/adjustments-api.test.ts src/shared/amount/amount.test.ts` under apps/console (19 tests). Scoped TypeScript initially omitted the preview declaration. PASS including it with `node_modules/.bin/tsc --noEmit --strict --skipLibCheck --target es2022 --module esnext --moduleResolution bundler --jsx react-jsx --resolveJsonModule --types vite/client,node src/app/ScreenBody.tsx src/app/interim-panels.test.ts src/modules/history/pages/credits-cases/adjustments-api.test.ts src/env.d.ts`. Static permission and financial terminology re-review passed for issue and waiver guards, identifier labels and net-only semantics. The three new amount meanings are additive for B11. Other screens retain their existing meanings.
- Claude CLI ui-designer inspected the isolated interim render and specified a full-width collection, contextual detail and aligned amounts. The [Cloudscape patterns](https://cloudscape.design/patterns/) and [CSP reconciliation guidance](https://learn.microsoft.com/en-us/partner-center/billing/read-your-bill) informed the scope controls and separation of customer charges from supplier cost. Isolated synthetic component renders used macOS 26.2, Node 26.7.0 and Chrome 159 at 390 and 1440 pixels, KO/EN/AR, normal, selected and partial states. Sampled computed bottom borders were neutral or transparent. The initial render harness needed SVG and module URL support and a visible table locator.
- Visual review FAIL after two passes. The 390px KO and EN adjustment ID overlaps the charge ID and the 1440px KO change amount is inset from its label. Deferred for owner review. Full app interaction, focus behavior, actual session command round trip, practitioner, native-language and owner acceptance are unverified. No merge or release of the machine claim.

### B11 reopened on 2026-12-17

The owner reopened both visual findings from de106b18. Root retained the reviewed Cloudscape composition and changed only adjustment CSS. Allowing mobile cells to grow removes the inherited 40px constraint. The adjustment ID has a separate full line and the isolated figure ends at its meaning label. PASS in isolated Chrome on mac_mini with synthetic rows, KO/EN/AR at 390 and 1440 px. DOM ranges measured 12–13 px between mobile identifiers and zero offset between figure and label ends. Claude CLI ui-designer passed the bounded KO/EN mobile and KO desktop comparison, with the original reference inferred. Session and owner verification remain pending.
