---
type: Design
title: HYB-492 S7.2a corrections after close (server and I01)
description: Design note for step S7.2a (HYB-532). It records what correction code exists, how the rule "after close, money changes only by a credit note or a reissue that references the original" is enforced and which existing paths must be blocked, the correction model (one credit per document, full reissue chains, line amounts, currency, cap, FX and tax), four-eyes approval, the journal, the additive commands, reads and reasons, the effect on the bill-run read, U01 and I01, the files and the test plan. Design review round 1 (PASS-WITH-CHANGES, F1 to F8) and the owner and root decisions of 2026-12-13 are folded in, as are the two re-review decisions and the S7.2a-1 implementation deviations (section 15).
status: stable
ticket: HYB-532
updated: 2026-12-14
tags: [HYB-532, HYB-492, corrections, credit-note, reissue, closing, issuance, journal]
sources:
  - resource: design.md
  - resource: s7-1a.md
  - resource: ../HB-231/plan.md
  - resource: ../../ui/screens/I01/spec.md
  - resource: ../../ui/screens/B11/spec.md
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../reviews/HYB-490-console-review/report.md
  - resource: ../../../modules/corrections/types.go
  - resource: ../../../modules/corrections/registry.go
  - resource: ../../../modules/corrections/finals.go
  - resource: ../../../modules/closing/types.go
  - resource: ../../../modules/issuance/drafts.go
  - resource: ../../../modules/issuance/issue.go
  - resource: ../../../modules/issuance/types.go
  - resource: ../../../apps/api/server/approvalseed.go
  - resource: ../../../apps/api/server/financialdocument.go
  - resource: ../../../apps/api/server/financialissuancedraft.go
  - resource: ../../../apps/api/server/billrunissue.go
  - resource: ../../../apps/api/server/billrunclose.go
  - resource: ../../../apps/api/server/billrunread.go
  - resource: ../../../apps/api/server/billrunopenapi.go
  - resource: ../../../apps/api/server/closinghost.go
  - resource: ../../../apps/api/server/closingcommands.go
  - resource: ../../../apps/api/server/costpoolhost.go
  - resource: ../../../apps/api/server/costpoolcommands.go
  - resource: ../../../apps/api/server/fxcorrection.go
  - resource: ../../../apps/api/server/trusthold.go
  - resource: ../../../apps/api/server/admin.go
  - resource: ../../../apps/api/server/billrunclose_test.go
  - resource: ../../../apps/console/src/modules/issuance/pages/invoices/Live.tsx
  - resource: ../../../apps/console/src/modules/issuance/pages/invoices/Screen.tsx
---

# HYB-492 S7.2a corrections after close (server and I01)

This note covers step S7.2a of [design.md](design.md) (`design.md:1027-1032`), sub-ticket HYB-532. It is on branch `feat/HYB-492-7-corrections`, read at `80fae3a8` and stacked on HYB-527 (I01) and HYB-523 (S7.1a), machine `macbook_pro`. The review class is financial, tenant and public contract, with independent design review before code (`design.md:1031`). This note changes no source code.

**Split (root decision, 2026-12-13).** The step is split in two:
- **S7.2a-1 (server)** covers sections 3 to 7 and depends on HYB-523 being merged. Its branch must rebase onto `main` for `pinnedCommandReasons` (HYB-515).
- **S7.2a-2 (I01 screen)** covers the I01 part of section 8 and deviation D-6. It is reviewed by ui-designer and TW.

In this note, "document" means an issuance draft that is approved and that the issuance module holds as `matching_approved`. Numbering is not wired, so that is what the server counts as issued (`s7-1a.md:104`, `I01/spec.md:40`).

## 1. Requirements

| ID | Requirement | Source |
|---|---|---|
| A1 | After close, money changes only by a credit or a reissue (scorecard pattern 5, "Locked after approval; corrections by credit or reissue", Fail, not connected). | `design.md:1030`; `report.md:75` |
| A2 | No reopen after close. The B08 header says "Closed months cannot be reopened. Correct with a credit or reissue." | `design.md:395`, `:452`, P-7 `:1151`, Q-3 `:1169`; glossary `bill-run-close` `product-glossary.md:1071` |
| A3 | Wired with a journal; the I01 Corrections tab is live. | `design.md:1030`, module wiring pattern `design.md:612-640` |
| A4 | Post-finalization money changes are four-eyes. | OD-4 `design.md:94` |
| A5 | Issued corrections are immutable and reference the original. | `monthly-settlement-schema.md:14` (via `design.md:1151`); `B11/spec.md:48`, `:184` |
| A6 | Changes are additive and land in `openapi.go` in the same step. | `design.md:642-668` |
| A7 | Pre-issuance adjustments (S7.2b) and balances or cases (S7.3) are out of scope. | `design.md:1034-1053`; `B11/spec.md:73`, `:134` |
| A8 | At most one credit per document, never above the original; further change by reissue; a replacement may exceed the original. | Owner decisions Q1, Q2 and Q10, section 12 |

## 2. What exists today (Fact)

### 2.1 The corrections module

`modules/corrections` exists (HB-231, `../HB-231/plan.md`). Nothing in `apps/api` imports it (`design.md:68`). It provides:

- **Ports.** `Documents{DocumentOf, CreditsOf}` over issuance snapshots (`types.go:81-84`).
- **Request.** `Request(workspace, Correction{ID, Original, Key, Target, Reason, Evidence, Period}, actor)` states a target amount for an original (`registry.go:270-335`). The original must not be a credit (`not_original`, `registry.go:224-226`). Only decreases are allowed: a target equal to the effective amount gives `no_change`, a target above it gives `debit_unsupported` (`registry.go:315-318`). One open correction is allowed per original (`correction_pending`, `:313-314`). A repeat with the same ID and different content is `ErrConflict` (`:285-290`).
- **Approve.** A human other than the requester approves (`self_approval`, `registry.go:369-370`). The approval binds the request digest (`digest_changed`) and the base: the effective amount, the credit count and the credit-list digest (`base_changed`, `:376-378`).
- **Withdraw.** Any human may withdraw (`registry.go:383-418`).
- **Apply.** Apply links exactly one new credit document whose parties, currency, scale and classification match and whose total equals the absolute difference (`registry.go:420-476`).
- **Explain and RecordFinal.** `Explain` covers credits issued outside the ledger, and `RecordFinal` covers ERP final amounts (`finals.go:5-107`).
- **EffectiveOf.** Returns the effective amount and history (`finals.go:119-149`).
- **Reasons.** The reasons are `late_source`, `retroactive_change`, `quantity_error`, `price_error` and `other` (`types.go:30-34`). Refusals are at `types.go:43-65`.
- **No journal support.** There is no `Op`, `DecodeOp` or `Restore`. This differs from `costpool` and `sharedpool` (`design.md:621`).

### 2.2 Issuance credit kinds

- `modules/issuance` has credit kinds. A credit draft must name an `Original` (`drafts.go:237`). Its credit room is capped at the original total minus earlier credits (`exceeds_original`, `drafts.go:201-222`), and `Issue` appends it to the original's credit list (`issue.go:182-186`, `CreditsOf` `:257-268`).
- `creditRoom` requires the original to be an issued module document (`drafts.go:202-204`).
- The server never calls `Issue` or `RecordExternal` (S7.1a R2, `s7-1a.md:104`; only `Define`, `Submit`, `ApproveKind`, `ApproveReviewed` and `DraftOf` are called, `financialissuancedraft.go:75`, `:182`).
- The server's draft builder refuses credit kinds (`financialdocument.go:248`).
- **Consequence.** In the server today, `DocumentOf` answers not found for every document. No issuance credit note can be created. The module's `Documents` port therefore cannot be backed by `issuance.Registry` without wiring numbering.

### 2.3 Issuance state in the server

- Issuance exists only under the sample seed (`approvalseed.go:49-51`, `billrunissue.go:83-85`). It has one workspace and 100 drafts (`approvalseed.go:154`).
- No `financialissuance*.go` file uses `appendjournal`. Every start builds `financialIssuance` with an empty `drafts` map (`approvalseed.go:158`). After a restart, there are no drafts until new ones are submitted, and a new draft may reuse an earlier draft ID.

### 2.4 Reserved names and the current I01

- **Reserved names.** No command ID, right or reason named `correction*`, `credit_note*` or `reissue*` exists in `apps/api/server` or `modules/auth` (grep). The closest rights are `operate_closing` and `approve_closing` (`modules/auth/types.go:165-166`).
- **I01 today.** The live I01 (`Live.tsx:14-18`) has no corrections item. The legacy `Screen.tsx:177-211` (still imported by `app/screen-groups/finance.tsx:2`) shows a static "Corrections preserving the original" panel. I01's external reference defers corrections to this step (`I01/spec.md:55`).

### 2.5 Precedents

- **Journaled hosts.** The cost pool host has a versioned canonical record, a settings record, strict decode with re-encoding comparison, and a `failed` flag (`costpoolhost.go:73-118`). The closing host replays through the registry, with the clock set to the recorded time (`closinghost.go:93-101`, `:173-215`).
- **Monotonic clock.** `bill_run.issue_complete` clamps the record time to be no earlier than the host's last time (`billrunissue.go:52-56`).
- **Only the requester withdraws.** The closing waiver withdraw refuses anyone other than the requester with `not_requester` (`modules/closing/types.go:92`; `closingcommands.go:26`). `closingRefusal` maps the refusal to `prerequisite_failed` (`closingcommands.go:183-192`).
- **FX correction.** A recapture that names `Corrects` reuses the original charge's recorded snapshot and refuses voided observations (`fxcorrection.go:32-52`, `:79-104`). A recapture without a correction reason is not held to the original snapshot: `fxCorrection` returns nil when neither `correction` nor `corrects` is set (`fxcorrection.go:84-89`). The replacement's snapshot is therefore not enforced anywhere today, so the host checks it (design D6).

## 3. The invariant and the paths that must be blocked

**Invariant I.** For a bill run whose close record is `closed`, these hold:
1. Every document recorded as the `issue` evidence of a customer keeps its bytes and stays the evidence.
2. The amount owed under a document changes only in one of two ways:
   - one recorded credit note that names the document;
   - an applied reissue: a full credit note of whatever remains, plus one named replacement document.
3. Both credit notes and reissues pass a four-eyes approval.

| Path | Today (Fact) | Effect on I | Design |
|---|---|---|---|
| Reopen through the closing module | One `Reopen` call exists, inside `replaceIssue` (`billrunissue.go:214`), pinned by a type-checked guard (`billrunclose_test.go:71`, `:122`). No reopen command exists. | Safe, apart from the next row. | Unchanged. The corrections files call no closing mutation, and the guard keeps counting one call. |
| Swapping a closed run's `issue` evidence (`item_replace`) | Replacement happens when the done item's evidence is "stale" (`billrunissue.go:62-68`). After close, evidence is stale when its draft is missing (`billrunissue.go:117-125`, `:164-175`). Drafts start empty at every restart (section 2.3), so after a restart every closed run's evidence is stale and can be replaced. | **Breaks I.** One operator could make a new document the issued one, with no credit and no second person. | Refuse `bill_run.issue_complete` with `prerequisite_failed` / `run_closed` when the run is closed and the item is done. Repeating with the same document still returns the item. Deviation D-1, accepted. |
| Approve-stage and target writes after close | Refused with `run_closed` (`closingcommands.go:384-386`); a second close is refused (`billrunclose.go:188-193`). | Safe. | Unchanged. |
| Recapture for a closed period | `pricing_policy.capture` does not consult closing (grep: no `s.closing` use outside the closing, bill-run, settlement, customers and ledger files). | No document changes, but a new candidate appears. | Allowed. Recapture measures a late source or a price error, and the reissue path needs its candidate (design D8). |
| Issuance draft submit or approve for a closed period | Not checked against closing. | A new approved document for a closed period carries no link to the original. | It cannot become `issue` evidence: after close, `issuedDocument` admits only close-record candidates (`billrunissue.go:107-125`). It gains standing only as a named reissue replacement (design D8). The corrections read lists it as "Unlinked document after close" (design D11). Blocking it at submission is residual R3. |
| A re-created draft ID after a restart | Drafts start empty, so a new draft can take an old draft ID (section 2.3). | The ID alone would not prove it is the same document. | Identity checks in design D9 (F2). |
| A closed run's `charge` figure | Built from current candidates even after close (`billrunread.go:262-293`; documented at `billrunopenapi.go:18-19`). A recapture changes the closed run's displayed charge and adds `changed_after_close` (`billrunread.go:291-293`). | Not a document change, but it reads as "the closed month changed". | Deferred follow-up F-U1 (Q6, section 8). |

## 4. The model

### D1. Credit notes are corrections host records, not issuance documents

Section 2.2 shows that the server cannot issue an issuance credit kind today. The corrections host therefore records the credit note itself, and serves the module's `Documents` port from its own recorded facts (design D10):

- The original's snapshot comes from the approved draft, read at request time and recorded in the journal.
- The credit note's snapshot is created at approval: ID `cn-<correction>`, `Draft.Original` set to the original, and the original's kind, customer, entity, contract, currency, scale and classification.
- The module's `matches` check (`registry.go:464-476`) therefore holds by construction. Its amount check still binds the credit total to the approved difference.

The credit note has no number, because numbering is not wired. This is the same state as the original documents (residual R1).

### D2. Correction kinds

| Kind | Allowed when | Module | Server additions |
|---|---|---|---|
| `credit` | The document has no applied correction of any kind (Q1/Q2) | Target = effective amount − sum of the requested line amounts | Line amounts (design D3) |
| `reissue`, effective amount > 0 | The document is not replaced | Target = `0`: credits the whole remaining effective amount | A named replacement (design D8) |
| `reissue`, effective amount = 0 | The document is not replaced, and an earlier full credit brought its effective amount to 0 (Q10, F8) | Not called: there is nothing left to credit, and the module would refuse `no_change` | The replacement link only; no credit note is recorded. Its withdraw is also host-only and replays without the module (decision RR-1) |

- **One credit per document.** A second `credit` on the same document is refused with `prerequisite_failed` / `credit_used`. Any further change must be a reissue.
- **Replaced documents.** A replaced document accepts no correction (`original_replaced`). Further corrections go to the chain head (design D12).
- **Increases.** `debit_unsupported` stays in the module. An increase is always a reissue: the replacement carries the higher amount, and it may exceed the original (Q10).
- **One open correction.** The host keeps one open correction per document for both kinds. A reissue at zero does not pass through the module, so the host enforces this itself (`correction_pending`).

### D3. Lines and amounts

- A credit lists `lines`: `[{"line": n, "amount": "decimal"}]`, where `n` indexes the original's lines (`issuance.Line{Text, Amount, Tax}`).
  - The list has 1 to 200 entries, with no repeated index.
  - Each amount is canonical, greater than zero, and has at most the original's scale.
- A line's remaining amount is its amount minus the amount the document's one credit note took from it.
  - An amount above the remaining amount is refused with `line_exceeds_remaining`.
  - An index outside the original is refused with `line_unknown`.
  - More fraction digits than the scale is refused with `scale_mismatch`.
- A partial single credit is allowed (Q2). It may cover some lines, or part of a line.
- A reissue's credit note credits every line's remaining amount. These amounts are derived by the server; the request sends no `lines`.
- Credit note lines record the index, the amount and the tax flag, but not the line text.
- All arithmetic is exact, on decimal integers at the original's scale (`registry.go:140-163`). No rounding happens anywhere, so D03 is not touched.
- **Invariant P7.** At all times, the remaining amounts of a document's lines sum to its effective amount.

### D4. Currency and scale

The credit note uses the original's currency and scale only. No conversion happens at correction time. A replacement must have the original's currency and scale (`replacement_mismatch`).

### D5. Cap

- Per document, the one credit note is at most the document's total (Q1), and each line is capped at its own amount.
- A reissue's credit takes exactly the remaining amount. The credits on one document therefore never exceed its total. The module enforces this as well: targets are never negative and are always below the effective amount (`registry.go:315-318`).
- A replacement has no cap (Q10). It is a separate document under its own issuance four-eyes approval and under the correction four-eyes approval (section 5).

### D6. FX for converted charges (F6)

- The original's amounts are already in the document currency, so a credit takes no rate.
- A replacement comes from a recapture. Section 2.5 shows that no existing check holds a recapture to the original FX snapshot unless it names `Corrects`.
- **Snapshot equality.** When the original's candidate recorded an FX conversion (`Envelope.Input.FX`, as the bill-run read uses at `billrunread.go:286-288`), the host requires the replacement's candidate to record the same `FX.Snapshot`. Otherwise the request is refused with `replacement_mismatch`.
- **Unconverted originals.** When the original's candidate recorded no FX conversion, the replacement must record none either.
- **Source rule.** This is SP-03's rule that issued documents never change rate (S6.4a design A6, at HYB-528 revision `05889a53`, `docs/features/HYB-492/s6-4a-design.md:50`).

### D7. Tax lines (Q3, decided)

Tax stays out of scope, and I01 keeps "Tax not computed" (`design.md:1187`). Tax lines (`Tax: true`) are credited explicitly, as their own line amounts. The server derives no proportional tax. The approver sees net and tax separately.

### D8. Reissue replacement

The reissue request names `replacement` and `replacement_digest`. The replacement must meet all of these:

| Check | Refusal |
|---|---|
| In the session workspace and inspectable | `permission_denied` |
| `replacement_digest` equals the live draft digest, and equals the recorded digest when the host already holds a snapshot of that ID (F2) | `evidence_stale` |
| Approved and `matching_approved` | `replacement_not_issued` |
| Same contract, customer, entity, currency, scale and period as the original; same FX snapshot (design D6) | `replacement_mismatch` |
| Built from a candidate that differs from the original's candidate (the same candidate is allowed only when the original's effective amount is 0, decision RR-2) and is a current candidate of the contract, billing profile and period (`periodCandidates`, `billrunclose.go:41`) | `replacement_not_current` |
| Not the `issue` evidence of any closing item, not the replacement of another open or applied reissue, and not a document under correction | `replacement_in_use` |

Approval applies the credit (if any) and links the replacement in one record. The closed run's `issue` item keeps the original as evidence. The replacement never completes a closing item. It becomes the chain head (design D12) and can be corrected in turn, under the one-credit rule.

### D9. Eligibility and identity of an original (F2)

A document is eligible when one of these holds:
- it is the chain root: the last-completion evidence (`lastCompletion`, `billrunissue.go:152-162`) of the `issue` item of its contract in the bill run of its period, and that run is closed (`run_not_closed`, `document_not_evidence`);
- it is the chain head: the replacement of an applied reissue.

Identity rests on more than the draft ID:
- **Root.** The draft's source candidate and digest must be among the close record's candidates for its contract. This is the same `coveredCandidate` test that `issuedDocument` uses (`billrunissue.go:107-112`); otherwise `document_not_evidence`.
- **Head.** The draft's source candidate and digest must equal the replacement facts recorded when it was linked; otherwise `evidence_stale`.
- **Recorded digest.** When the host holds a recorded snapshot of the draft ID, the live draft digest must equal the recorded `draft_digest`; otherwise `evidence_stale`. A draft that a restart re-created under the same ID therefore cannot pose as the original.

Before close, there are no corrections (Q5): an issued document is replaced through `item_replace` (`s7-1a.md:69-77`), and unissued amounts go through S7.2b.

### D10. The documents adapter

`correctionDocuments` implements `corrections.Documents` from the host's own maps. `DocumentOf` returns the recorded original or credit snapshot, and `CreditsOf` returns the recorded credit note IDs of an original in application order. The adapter never calls issuance, so live operation and replay see the same facts (`.agents/rules/quality.md`, "Replay uses the recorded settings and recorded state").

### D11. Derived items on the read

The read derives two items. They are not records:
- **Changed after close.** A closed run's contract whose current candidates differ from the close snapshot (`billRunChangedAfterClose`, `billrunread.go:163-180`) is listed as a suggested correction. This is P-7's "correction proposal" (`design.md:452`). The module refuses system requesters (`registry.go:108-116`), so no request is created automatically.
- **Unlinked document after close.** An approved draft for a closed period that is neither evidence nor a replacement is listed.

### D12. Chains and totals (F1)

- **Chain.** A chain starts at a root (a closed run's evidence document) and follows applied reissues: root → replacement 1 → replacement 2. The last document is the head. A chain has at most 20 reissues (`limit`).
- **Per-document figures:**
  - `total`: the document's own total;
  - `credited`: the sum of its credit notes (at most two: one `credit` and one reissue credit);
  - `effective`: `total` − `credited`.
  - A replaced document's effective amount is 0, unless the reissue was at zero, in which case it was already 0.
- **Totals per currency, over chains:**
  - `invoiced` is the sum of root totals;
  - `reissued` is the sum of every replacement total in the chain;
  - `credited` is the sum of every credit note in the chain;
  - `net` is the sum of the heads' effective amounts.
- **Identity.** For each chain, `net = invoiced + reissued − credited`. Intermediate replacements count once, in `reissued`, and their full credit counts once, in `credited`, so nothing is counted twice.
- **Worked example:**
  - Root 100, credited 20 (effective 80).
  - Reissue to R1 = 120, crediting 80.
  - Reissue R1 to R2 = 90, crediting 120.
  - `invoiced` 100, `reissued` 210, `credited` 220, `net` 90 = R2's effective amount.

## 5. Four-eyes approval

| Step | Who | Rule |
|---|---|---|
| Request | A human with `operate_closing` and issuance draft `inspect` | Reads the original (and the replacement) through `inspectDraftRecord`, as `bill_run.issue_complete` does (`billrunissue.go:89`). |
| Approve | A human with `approve_closing` and draft `inspect` | Must differ from the requester (module `self_approval` → `self_approval_denied`). Must not be the approver of the original draft, nor the submitter or approver of the replacement draft (`self_approval_denied` / `original_approver`). |
| Credit note and link | The approver, in the same command | Approval and application are one decision, so no approved-but-unapplied state is kept. |
| Withdraw | The requester only, with `operate_closing` (F7) | Allowed while the correction is requested. Anyone else is refused with `prerequisite_failed` / `not_requester`, following the closing waiver precedent (section 2.5). Withdrawing is audited and moves no money. |

- A replacement above the original passes two four-eyes gates (Q10): the issuance draft approval by a separately granted reviewer (`s7-1a.md:39`), and this correction approval.
- Assistants and system actors are refused: the server requires a human answer before calling the module, as `billrunissue.go:41-43` does.
- The closing rights are reused (Q4, root decision). Close is the existing four-eyes money act on the same objects.
- The rule is described in a `correctionSeparation` map, like `closingSeparation` (`closingcommands.go:24-28`).

## 6. Journal

- **File.** `<data>/corrections/journal`, with a 64 MiB maximum.
  - Record kinds are `settings`, `request`, `approve` and `withdraw`.
  - Records are canonical JSON at version 1, with strict decode and a re-encoding comparison (`costpoolhost.go:98-118`).
  - A record holds at most `appendjournal.MaxLine − 256` bytes, and the journal holds at most 64 settings records.
- **Records.**

| Op | Body |
|---|---|
| `request` | `workspace`, `actor`, `at`, `rationale`. `correction{id, kind, reason, evidence, period}`. `original{draft, draft_digest, kind, class, region, tax, statutory, customer, entity, contract, currency, scale, total, lines[{amount, tax}], submitter, approver, period, cycle, candidate, candidate_digest, fx_snapshot}`. A credit adds `lines[{line, amount}]`. A reissue adds `replacement{…the same facts…}`. |
| `approve` | `workspace`, `actor`, `at`, `rationale`, `id`, `digest`, `credit{id, total, lines[{line, amount, tax}]}`. For a reissue at zero, `credit` is absent. |
| `withdraw` | `workspace`, `actor`, `at`, `rationale`, `id` |

- **Request digest.** The server digest `correction_request_v1` covers the module request digest (absent for a reissue at zero), the kind, the lines, the original's `draft_digest` and, for a reissue, the replacement and its digest. The approver confirms this digest, so the line split and the replacement are approved, not just the total.
- **Clock.** The record time is `max(clock, host.at)`, then stored as `host.at`, as in `billrunissue.go:52-56`. The module's clock returns `host.at`, as the closing host's does (`closinghost.go:95`).
- **Write order for request and withdraw.** Validate, call the module (or the host-only path) in memory, then append. If the append fails, the host marks itself failed, and later corrections commands and reads answer `dependency_unavailable`.
- **Write order for approve (F4).**
  1. Run the live re-checks in section 7.1.
  2. Call module `Approve`.
  3. Publish the credit snapshot to the adapter, so `CreditsOf` lists it.
  4. Call module `Apply`.
  5. Append the record.

  If `Apply` fails, the host removes the snapshot from the adapter, marks itself failed, and journals nothing. The module's approved state cannot be reverted in memory. After a restart, the correction is restored as requested. A reissue at zero runs only steps 1 and 5.
- **Replay.** At start, after the settings record:
  - Each record sets `host.at` to its `at`.
  - `request` calls `Request` with the recorded target, or records the host-only reissue at zero.
  - `approve` recomputes the credit from the recorded request and the recorded line remainders. The recomputed credit must equal the recorded `credit`; otherwise start fails with `ErrConfig`. Replay then runs steps 2 to 4.
  - `withdraw` calls `Withdraw`.
  - Replay reads no issuance, closing or pricing state.
  - Any module refusal during replay fails start with `ErrConfig`, as `errClosingReplay` does.
- **Tenant scoping.** Every record carries its workspace, taken from the session (`ctx.Workspace`) and never from a field. The module keys all state by workspace, and so do the host's maps.
- **Limits.**
  - `corrections.Limits{Workspaces: 64, Corrections: 10000, Records: 10000}`.
  - Per document, one `credit` (`credit_used`) and one reissue (`original_replaced`), so at most two credit notes.
  - Per chain, at most 20 reissues (`limit`). Per credit, at most 200 lines.
  - Read pages hold at most 100 rows.

## 7. Commands, reads and the OpenAPI contract (all additive)

### 7.1 Commands

| Command | Target | Fields | Right | Trust hold |
|---|---|---|---|---|
| `correction.request` | correction ID (at most 100 bytes, `[A-Za-z0-9._:-]`) | `original`, `original_digest`, `kind` (`credit`, `reissue`), `reason` (module reasons), `evidence` (ID), `lines` (text, credit only), `replacement` and `replacement_digest` (reissue only) | `operate_closing` | refuse, `reasonChange` |
| `correction.approve` | correction ID | `digest` | `approve_closing` | refuse, `reasonChange` |
| `correction.withdraw` | correction ID | none | `operate_closing`, and the requester only | allow, `reasonPending` |

- All three commands are mutating, need a rationale and require a human. The module key is the correction ID.
- `Explain` and `RecordFinal` are not wired. No credit arises outside the host, and ERP finals belong to S8.2.

**Request refusal order:**
1. dependency;
2. human;
3. form, including the kind and field combination;
4. repeat (see Idempotency);
5. original in workspace (`permission_denied`, the same as a missing original, as at `billrunissue.go:86-88`);
6. `inspect` and the original digest against the live draft and against any recorded snapshot (`evidence_stale`);
7. `document_not_issued`;
8. `run_not_closed`;
9. identity and eligibility (`document_not_evidence`, `evidence_stale` for a head);
10. `original_replaced`, then `correction_pending`, then `credit_used`;
11. line checks;
12. replacement checks in design D8 order, where `replacement_in_use` also counts open reissues;
13. the module.

**Approve live re-checks (F3), in order, before module `Approve`:**

| Re-check | Refusal |
|---|---|
| Repeat by the same approver with the same digest on an applied correction | Returns the applied correction; no journal line |
| State is not requested | `invalid_stage` / `not_requested` or `correction_applied` |
| Digest | `evidence_stale` |
| Separation | `self_approval_denied`, or `self_approval_denied` / `original_approver` |
| Original still in the workspace and `matching_approved` | `document_not_issued` |
| Original live digest equals the recorded `draft_digest` | `evidence_stale` |
| Root evidence still holds: still the issue evidence, candidate still covered by the close record | `document_not_evidence` |
| Replacement still `matching_approved` | `replacement_not_issued` |
| Replacement live digest equals the recorded digest | `evidence_stale` |
| Replacement candidate still current | `replacement_not_current` |
| Replacement not used by another open or applied reissue, and not issue evidence | `replacement_in_use` |
| Module base | `evidence_stale` / `base_changed` |

**Outcome fields.** `correction`, `state`, `kind`, `original`, `difference`, `effective`, `digest`, and after approval `credit_note` (absent for a reissue at zero) and `replacement`.

**Codes and reasons.** One list is declared on all three commands, as for the cost pool (`costpoolcommands.go:47-48`). It is pinned in `capturereasons_test.go` as `pinnedCorrectionReasons` in the `pinnedCommandReasons` map on `main`.

```
base_changed, correction_applied, correction_pending, credit_used, document_not_evidence, document_not_issued,
limit, line_exceeds_remaining, line_unknown, not_found, not_requested, not_requester, original_approver,
original_replaced, replacement_in_use, replacement_mismatch, replacement_not_current, replacement_not_issued,
run_not_closed, scale_mismatch
```

| Module or server result | Code / reason |
|---|---|
| `self_approval` | `self_approval_denied` |
| Approver approved the original, or submitted or approved the replacement | `self_approval_denied` / `original_approver` |
| `digest_changed`, or a stale original or replacement digest | `evidence_stale` |
| `base_changed` | `evidence_stale` / `base_changed` |
| `not_requested`; withdraw or approve after apply | `invalid_stage` / `not_requested`; `invalid_stage` / `correction_applied` |
| Withdraw by anyone other than the requester | `prerequisite_failed` / `not_requester` |
| Module `ErrConflict`, or a host repeat that differs (F5) | `invalid_stage` (section 15) |
| `correction_pending`, `scale_mismatch` | `prerequisite_failed` / that reason |
| Unknown correction in the session workspace | `prerequisite_failed` / `not_found` (identical for another workspace's ID) |
| `ErrLimit`, or a chain or line limit | `prerequisite_failed` / `limit` |
| `no_change`, `key_reused`, `document_mismatch`, `amount_mismatch`, `unlinked_credit`, `debit_unsupported`, `credit_issued` | Unreachable by construction. The host never requests a zero difference: a reissue at zero bypasses the module, and the key equals the ID. Mapped to `internal_error`, and the host is marked failed. |

`document_not_issued` already exists for `bill_run.issue_complete` (`billrunissue.go:20`) and is reused with the same meaning. `not_requester` reuses the closing name (`modules/closing/types.go:92`). All other names are new.

**Idempotency (F5).**
- The host keeps each correction's full request: kind, reason, evidence, lines, replacement, both digests and the requester.
- **Request repeats.** A repeat by the same requester with an identical full request returns the correction and appends nothing. Any difference, including another line split of the same total, is refused with `invalid_stage` (section 15). The host checks this before calling the module.
- **Approve repeats.** An identical repeat by the same approver with the same digest returns the applied correction. The host implements this itself, because the module answers `not_requested` once a correction is applied.

### 7.2 Reads

| Route | Result |
|---|---|
| `GET /api/v1/corrections?period=YYYY-MM[&after=]` or `?original=<draft>` | `corrections`: rows by request time then ID, each with `id`, `kind`, `state`, `original`, `contract`, `customer`, `period`, `currency`, `reason`, `evidence`, `difference`, `target`, `lines`, `credit_note{id, total, dated}`, `replacement{id, total}`, `requester`, `requested_at`, `approver`, `approved_at`, `withdrawn_at` and `digest`. `chains`: per chain, `root`, `head`, `documents[{draft, total, credited, effective, replaced_by}]` and `open`. `totals` per currency: `invoiced`, `reissued`, `credited` and `net` (design D12). `suggested` and `unlinked`: the derived items of design D11. `partial`. `next`. |
| `GET /api/v1/corrections/{id}` | One correction, including its credit note lines. |

- **Admission.** `closingReadRights` (`operate_closing`, `approve_closing`, `administer_installation`; `closingread.go:19`), with session, CSRF, and the session workspace only.
- **404.** An unknown ID, another workspace's ID, a malformed ID and an unknown period all answer the same 404 body, differing only in `request_id`.
- **422.** The query must name exactly one of `period` and `original`; anything else is `invalid_request`.
- **503.** `dependency_unavailable` while the host is absent or failed.
- **Partial.** Corrections, chains and totals come from the host alone. `suggested` and `unlinked` read closing, pricing and issuance live. When any of those is unavailable, `partial` is `true`, those two lists are empty, and no row is invented.
- **Period of a credit (Q9).** A credit counts in the original's bill-run period. `credit_note.dated` shows the approval date.

### 7.3 OpenAPI

- A new `correctionsopenapi.go` documents both read paths. It is called with one line from `openapi.go`, like `costPoolDocument` (`openapi.go:73`).
- The commands appear in the catalogue with `x-reasons`, and with a body note for `lines`, like `costPoolBodies` (`costpoolcommands.go:39`).
- `boundary.go` gets one line, `s.correctionRoutes(mux)`, like `billRunRoutes` (`boundary.go:119`).

## 8. Effects on the bill-run read, U01 and I01

**Bill-run read and U01.** No field changes in S7.2a.
- The closed run's status stays `closed`. Its `issue` items keep the root as evidence, and `counts.invoiced` does not move.
- Corrections never touch `charge` or `margin`. Those are charge figures from candidates, not document figures.

**Corrected figures** are document figures from the corrections read. They never replace a closed figure.

| Figure | Label (EN, draft for TW review) | Source |
|---|---|---|
| Root document total | Invoiced | `totals.invoiced`, document `total` |
| Credit notes | Credited (dated {date}) | `credited`, `credit_note.dated` |
| Document after its credits | Net of credits | `effective` |
| Replacement total | Reissued as {document} | `replacement.total`, `totals.reissued` |
| Sum over chain heads | Net invoiced after corrections | `totals.net` |
| A credit note before S7.3a | Not applied | Constant state until S7.3a (Q8) |

- **Closed-run header.** It keeps "Closed months cannot be reopened. Correct with a credit or reissue." (`design.md:395`).
- **Follow-up F-U1 (Q6, deferred by root).** Freeze a closed run's `charge` to the close-snapshot candidates, labelled "Closed charge". Today a recapture moves it (section 3). This is a separate bounded contract change in `billrunread.go` and `billrunopenapi.go`.
- **Follow-up F-U2.** Show "Credited after close: {amount}" on B08 and U01 from `totals.credited`, linked to I01. This needs console files outside S7.2a.

**I01 Corrections section (S7.2a-2, D-6).**
- **Placement.** On the document detail, after Bill run.
- **Contents.**
  - The document's chain, with Invoiced, Credited, Net of credits, and Reissued as.
  - Credit notes with their lines and dates, marked "Not applied".
  - The open correction, with its digest.
- **Actions.** Request credit, Request reissue, Approve and Withdraw. An action the viewer cannot take now stays visible and focusable, marked `aria-disabled`, with the reason and the remedy beside it (for example the one credit already used, a viewer who is not the requester, or a reissue with no unused replacement); it is not hidden (S7.2a-2, HYB-536). Each action has a rights line and refusal text.
- **List.** The list gets a "Corrected" marker.
- **Legacy panel.** The static panel in `Screen.tsx` stays until the legacy screen is removed.

## 9. Tenant boundary

- Commands take the workspace from `ctx.Workspace`, and reads take it from the session.
- Originals and replacements are checked against `financialIssuance.drafts[id].Workspace` before any other check (`billrunissue.go:86-88`).
- Correction IDs are looked up only in the session workspace. Another workspace's correction is indistinguishable from a missing one in commands and reads.
- The journal record's workspace never comes from input.
- Residual: issuance holds one workspace (`approvalseed.go:154`).

## 10. Files

**S7.2a-1, allowed by the step (`design.md:1032`):**
- New server files: `apps/api/server/corrections.go` (host, adapter, journal), `correctionscommands.go`, `correctionsread.go` and `correctionsopenapi.go`.
- Tests: `corrections_test.go`, `correctionshost_test.go` and `correctionsproperty_test.go`.
- One line each in `boundary.go` and `openapi.go`.

**S7.2a-2, allowed by the step:** new `apps/console/src/modules/issuance/pages/invoices/Corrections.tsx`, `corrections.ts` and `corrections.test.ts`.

**Deviations (root decisions, 2026-12-13):**

| ID | Step | File | Change | Decision |
|---|---|---|---|---|
| D-1 | S7.2a-1 | `billrunissue.go` | Refuse `item_replace` on a closed run (`run_closed`), as in section 3 | Accepted (review) |
| D-2 | S7.2a-1 | `admin.go` | One line in the definitions list (`admin.go:464-466`) | Accepted |
| D-3 | S7.2a-1 | `trusthold.go`, `trust_hold_test.go` | Three rows; the pinned count rises by 3 | Accepted |
| D-4 | S7.2a-1 | `capturereasons_test.go` | `pinnedCorrectionReasons` | Accepted |
| D-5 | S7.2a-1 | `server.go`, start and close paths | Open and release the corrections journal, as for the closing journal (`closinghost.go:152-189`, `:226-231`) | Accepted |
| D-6 | S7.2a-2 | `Detail.tsx`, `copy.ts`, `Live.tsx` (items list), `invoices.css`, `docs/ui/screens/I01/spec.md`, `README.md` | Mount and copy for the Corrections section | Assigned to S7.2a-2 |

The corrections files call no closing, issuance or pricing mutation. A type-checked guard test, modelled on the Reopen guard, enforces this.

## 11. Test plan

**Literal cases (S7.2a-1):**
- Every refusal in section 7.1, in order, including adjacent pairs:
  - missing original before stale digest;
  - not issued before not closed;
  - not closed before not evidence;
  - `original_replaced` before `correction_pending` before `credit_used`.
- **One credit.** A second `credit` on a document that already has an applied credit is refused with `prerequisite_failed` / `credit_used`. A reissue on the same document is accepted.
- **Reissue at zero.** A full credit, then a reissue at effective amount 0, is accepted without a credit note. The replacement exceeds the original (Q10).
- **Chain.** Root → R1 → R2, with credits on each, gives the worked example totals in design D12. Correcting the root or R1 afterwards is refused with `original_replaced`. The 21st reissue in a chain is refused with `limit`.
- **Re-created draft ID (F2).** After a restart, a new draft with an old draft ID gets `evidence_stale` when its digest differs from the recorded one. A root whose candidate is not in the close record gets `document_not_evidence`. The same applies to a replacement.
- **Approval after a change (F3):**
  - after a recapture makes the replacement's candidate not current: `replacement_not_current`;
  - after a competing reissue names the same replacement: the request gets `replacement_in_use`, as does the approval of the later one;
  - after the original's draft is gone: `document_not_issued`.
- **FX (F6).** A replacement whose FX snapshot differs from the original's: `replacement_mismatch`. A converted original with an unconverted replacement: `replacement_mismatch`.
- **Idempotency (F5):**
  - an identical request repeat;
  - a repeat with a different line split of the same total: `invalid_stage`;
  - a repeat with another `kind` or another replacement: `invalid_stage`;
  - an identical approval repeat after apply returns the correction, with no journal line.
- **Separation:**
  - self approval;
  - approval by the original's approver;
  - approval by the replacement's submitter, and by its approver;
  - withdraw by someone other than the requester: `not_requester`;
  - assistant and system callers.
- **Trust hold.** Request and approve are refused, and withdraw is allowed. The pinned trust-hold count rises by exactly 3.
- **Tenant.** Another workspace's correction answers exactly like a missing one: compare the command bodies, and compare the 404 bodies of both reads, apart from `request_id`.
- **Closed-run guard.** After a restart, `bill_run.issue_complete` on a closed run is refused with `run_closed` (D-1).
- **Limits.** 200 lines; 10,000 corrections; journal settings bound.
- **Partial read.** With the pricing journal failed, the read answers 200 with `partial: true`, empty `suggested` and `unlinked`, and unchanged `totals`.

**Journal:**
- Pinned canonical records per op, including a reissue at zero.
- Strict decode refuses unknown fields and non-canonical bytes.
- Replay after every op gives the same `EffectiveOf` and read body. Replay works with issuance empty.
- An append fault marks the host failed, and nothing is journaled.
- **Apply rollback (F4).** An injected `Apply` fault removes the credit snapshot from the adapter, marks the host failed and journals nothing. A restart restores the correction as requested.
- **Replay check.** An `approve` record whose `credit` differs from the recomputed credit fails start with `ErrConfig`.
- **Clock.** A clock that moves backwards still produces non-decreasing record times.
- The settings record is rewritten only when it changes.

**Properties.** Seeded `math/rand`, 200 seeds × 150 steps of credit, reissue (including at zero), withdraw, approve and recapture. The checks run against an independent cents model that does not use the host's code.
- P1: per document, credit notes sum to at most its total, and the effective amount is never below zero.
- P2: per line, the credited amount is at most the line amount.
- P3: a credit never raises the effective amount. Only a reissue adds money, and that money is the replacement's own total, which may exceed the original.
- P4: root and replacement draft records, module draft digests and closing `issue` evidence are byte-identical before and after any sequence. The test compares JSON encodings.
- P5: replay gives identical host state and read bodies.
- P6: `totals` equal the model's chain totals, and `net = invoiced + reissued − credited` per currency. Amounts are never summed across currencies.
- P7: per document, line remainders sum to the effective amount.
- P8: no document ever has more than one applied `credit`.

**Contract:**
- OpenAPI read paths, and catalogue entries with reasons.
- `pinnedCorrectionReasons`.
- The Reopen guard still counts one call.
- The no-mutation guard for `corrections*.go`.

**Console (S7.2a-2):**
- Model tests for figures and labels.
- Rendering for the states none, requested, credited, reissued, chain, denied and failed.
- The Request credit action shown blocked, with its reason, after the one credit is used.
- The narrow layout.

**Gates:**
- `go test ./apps/api/... -race`;
- the 1,500-line limit;
- the no-comments check.

## 12. Decisions

| # | Question | Decision | By |
|---|---|---|---|
| Q1 | May credits on one document exceed its total? | No. | Owner, 2026-12-13 |
| Q2 | Several partial credits? | No. One credit per document, which may itself be partial, with per-line caps. Any further change is a reissue. | Owner, 2026-12-13 |
| Q3 | Tax treatment | Tax lines are credited explicitly; no derived proportional tax. | Owner, 2026-12-13 |
| Q4 | Rights | Reuse `operate_closing` / `approve_closing`. | Root, 2026-12-13 |
| Q5 | Corrections before close? | No. | Root, 2026-12-13 |
| Q6 | Freeze a closed run's `charge` | Deferred; recorded as follow-up F-U1. | Root, 2026-12-13 |
| Q7 | Block closed-period drafts at issuance | Kept as residual R3. | Root, 2026-12-13 |
| Q8 | Credit application to future invoices | Not in S7.2a. Credit notes show "Not applied" and are applied in S7.3a. | Root, 2026-12-13 |
| Q9 | Reporting period of a credit | The original's bill-run period, with the credit's own date shown. | Owner, 2026-12-13 |
| Q10 | May a reissue replacement exceed the original? | Yes, under issuance four-eyes plus correction four-eyes. A fully credited document can be billed again by reissue, including when its effective amount is 0. | Owner, 2026-12-13 |
| RR-1 | How does a withdrawn reissue at zero replay? | Through the host-only path, never module `Withdraw`, because the module never held it. A replay test covers it. | Re-review, 2026-12-13 |
| RR-2 | May a reissue reuse the original's candidate? | Yes, only when the original's effective (remaining billable) amount is 0; otherwise `replacement_mismatch`. | Root, 2026-12-13 |
| F7 | Who may withdraw | The requester only (`not_requester`). The replacement's submitter may not approve the reissue. | Root, 2026-12-13 |

These decisions permit the money rules above for corrections after close. They grant no deployment, merge or real-account permission.

## 13. Residuals

- **R1.** Credit notes and replacements are not numbered or rendered. When numbering is wired, credit notes should become issuance credit-kind documents, and the adapter should switch to `issuance.Registry`.
- **R2.** Drafts start empty at every restart (section 2.3). A live request or approval on a document whose draft is gone answers `document_not_issued`. Journaled corrections still replay.
- **R3.** Approved drafts for closed periods are not blocked at issuance (Q7).
- **R4.** No receivables effect: a credit note does not reduce an outstanding receivable until S7.3a (`../HB-231/plan.md:57`).
- **R5.** Follow-ups F-U1 ("Closed charge") and F-U2 (B08 and U01 "Credited after close") are outside S7.2a.
- **R6.** There is still no line-level trace to charge lines (`s7-1a.md:103`).
- **R7.** Corrections inherit the sample-seed requirement of issuance drafts (section 15) and are not available on a non-sample installation until issuance is.

## 14. Review record

| Round | Reviewer | Outcome | Folded in |
|---|---|---|---|
| 1 | Independent design review (financial, tenant, public contract), via root | PASS-WITH-CHANGES. F1 (High): totals double-counted chained reissues. F2 (High): document identity rested on the draft ID across restart. F3: approval did not re-check live facts. F4: approve and apply order, rollback and replay check. F5: idempotency mapping and the `closed` name. F6: replacement FX snapshot. F7: withdraw and replacement-submitter separation. F8: reissue at effective amount 0. Section 2.3 fact. Base for the reasons pin. Missing tests. | F1: design D12, P6 against an independent model, chain test. F2: design D9 and D8 identity checks, re-created ID test. F3: section 7.1 re-check table, `replacement_not_current`, open reissues counted in `replacement_in_use`. F4: section 6 write order, rollback and replay recomputation, clock clamp. F5: `key_reused` dropped, `ErrConflict` → `idempotency_conflict`, full-request comparison, host approval repeat, `correction_applied`. F6: design D6, host check (not enforced elsewhere, section 2.5). F7: section 5, `not_requester`. F8: design D2, reissue at zero. Section 2.3 now Fact (`approvalseed.go:158`). Split and rebase noted at the top. Owner and root decisions in section 12. |
| 2 | Bounded re-review of the round 1 corrections | PASS, with two notes | RR-1 and RR-2 in section 12; status set to stable. |

## 15. S7.2a-1 implementation notes

The server step is in `apps/api/server/corrections*.go`. It differs from the sections above where the command framework leaves no other choice:

- **Repeats.** A handler cannot return `idempotency_conflict` (`modules/commands/types.go`). A repeat of a correction identifier with a different request, and a module `ErrConflict`, answer `invalid_stage`.
- **Reason transport.** Reasons travel only with `prerequisite_failed`. `not_requested` and `correction_applied` are therefore `prerequisite_failed` reasons. Separation refusals are `self_approval_denied` without a reason, so `original_approver` is not a reason.
- **Dropped reasons.** `key_reused`, `base_changed`, `original_approver` and `not_found` are not in the pin. An unknown correction resolves as not found, which the framework answers `403 permission_denied`; a stale original or replacement answers `evidence_stale`.
- **Pinned reasons.** `correction_applied`, `correction_pending`, `credit_used`, `document_not_evidence`, `document_not_issued`, `limit`, `line_exceeds_remaining`, `line_unknown`, `not_requested`, `not_requester`, `original_replaced`, `replacement_in_use`, `replacement_mismatch`, `replacement_not_current`, `replacement_not_issued`, `run_not_closed`, `scale_mismatch`.
- **Trust hold.** `correction.request` and `correction.approve` are refused under a hold; `correction.withdraw` is allowed.
- **Recorded document facts.** The journaled `original` and `replacement` (section 6) omit `class`, `region`, `tax`, `statutory` and `cycle`. The record holds `draft`, `draft_digest`, `kind`, `customer`, `entity`, `contract`, `currency`, `scale`, `total`, `lines[{amount, tax}]`, `submitter`, `approver`, `period`, `candidate`, `candidate_digest` and `fx_snapshot`; the cycle is derived as `bill-run-<period>`.
- **Outcome fields.** The command outcome carries `target` (the module target after the correction) instead of `effective`, plus `credit_total` beside `credit_note`. The read keeps `effective` per chain document.
- **Sample seed.** Corrections read originals and replacements through issuance drafts, which exist only under the sample seed (`financialissuancedraftaccess.go`). Without it, every request answers `unsupported_capability`; journaled corrections still replay.
- **Totals scale.** Totals per currency use the largest document scale among that currency's chains and rescale every amount to it.
