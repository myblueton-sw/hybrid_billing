---
type: Design
title: HYB-492 S7.2a corrections after close (server and I01)
description: Design note for step S7.2a (HYB-532). It records what correction code exists, how the rule "after close, money changes only by a credit note or a reissue that references the original" is enforced and which existing paths must be blocked, the correction model (credit note, full reissue, line amounts, currency, cap, FX and tax), four-eyes approval, the journal, the additive commands, reads and reasons, the effect on the bill-run read, U01 and I01, the files, the test plan and the money questions for the owner. Design only; no source code changes.
status: draft
ticket: HYB-532
updated: 2026-12-13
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

## 2. What exists today (Fact)

### 2.1 The corrections module

`modules/corrections` exists (HB-231, `../HB-231/plan.md`). Nothing in `apps/api` imports it (`design.md:68`). It provides:

- **Ports.** `Documents{DocumentOf, CreditsOf}` over issuance snapshots (`types.go:81-84`).
- **Request.** `Request(workspace, Correction{ID, Original, Key, Target, Reason, Evidence, Period}, actor)` states a target amount for an original (`registry.go:270-335`). The original must not be a credit (`not_original`, `registry.go:224-226`). Only decreases are allowed: a target equal to the effective amount gives `no_change`, a target above it gives `debit_unsupported` (`registry.go:315-318`). One open correction is allowed per original (`correction_pending`, `:313-314`), and keys are deduplicated per original (`key_reused`, `:291-300`).
- **Approve.** A human other than the requester approves (`self_approval`, `registry.go:369-370`). The approval binds the request digest (`digest_changed`) and the base: the effective amount, the credit count and the credit-list digest (`base_changed`, `:376-378`).
- **Withdraw** (`registry.go:383-418`).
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
- No `financialissuance*.go` file uses `appendjournal`; a grep found none. Drafts are memory-only (Fact for this revision). Whether the sample seed recreates them at start is not established (Unknown).

### 2.4 Reserved names and the current I01

- **Reserved names.** No command ID, right or reason named `correction*`, `credit_note*` or `reissue*` exists in `apps/api/server` or `modules/auth` (grep). The closest rights are `operate_closing` and `approve_closing` (`modules/auth/types.go:165-166`).
- **I01 today.** The live I01 (`Live.tsx:14-18`) has no corrections item. The legacy `Screen.tsx:177-211` (still imported by `app/screen-groups/finance.tsx:2`) shows a static "Corrections preserving the original" panel. Its text says a correction needs a connected service that verifies "the original, remaining scope and current authority" and that "the original is not deleted or overwritten". I01's external reference defers corrections to this step (`I01/spec.md:55`).

### 2.5 Precedents

- **Journaled hosts.** The cost pool host has a versioned canonical record, a settings record, strict decode with re-encoding comparison, and a `failed` flag (`costpoolhost.go:73-118`). The closing host replays through the registry, with the clock set to the recorded time (`closinghost.go:93-101`, `:173-215`).
- **FX correction.** A recapture that corrects a converted charge reuses the original charge's recorded snapshot (`Corrects`) and refuses voided observations (`fxcorrection.go:32-52`, `:79-104`). A corrected amount therefore never takes a new rate.

## 3. The invariant and the paths that must be blocked

**Invariant I.** For a bill run whose close record is `closed`, these hold:
1. Every document recorded as the `issue` evidence of a customer keeps its bytes and stays the evidence.
2. The amount owed under that document changes only through a recorded credit note that names the document, or through an applied reissue: a full credit note plus one named replacement document.
3. Both credit notes and reissues pass a four-eyes approval.

| Path | Today (Fact) | Effect on I | Design |
|---|---|---|---|
| Reopen through the closing module | One `Reopen` call exists, inside `replaceIssue` (`billrunissue.go:214`), pinned by a type-checked guard (`billrunclose_test.go:71`, `:122`). No reopen command exists. | Safe, apart from the next row. | Unchanged. The corrections files call no closing mutation; the guard keeps counting one call. |
| Swapping a closed run's `issue` evidence (`item_replace`) | Replacement happens when the done item's evidence is "stale" (`billrunissue.go:62-68`). After close, it is stale when the evidence draft is missing from `financialIssuance.drafts` (`billrunissue.go:117-125`, `:164-175`). Drafts are memory-only (section 2.3), so after a restart every closed run's evidence becomes stale, and a different document can replace it. | **Breaks I.** One operator could make a new document the issued one with no credit and no second person. | Refuse `bill_run.issue_complete` with `prerequisite_failed` / `run_closed` when the run is closed and the item is done. Repeating with the same document still returns the item. This is a two-line guard in `billrunissue.go`, outside the allowed files (section 10, deviation D-1). |
| Approve-stage and target writes after close | Refused with `run_closed` (`closingcommands.go:384-386`); a second close is refused (`billrunclose.go:188-193`). | Safe. | Unchanged. |
| Recapture for a closed period | `pricing_policy.capture` does not consult closing (no `s.closing` use outside the closing, bill-run, settlement, customers and ledger files; grep). | No document changes, but a new candidate appears. | Allowed. Recapture is how a late source or price error is measured, and the reissue path needs its candidate (design D8). Under `Corrects`, the recapture reuses the original FX snapshot (`fxcorrection.go:79-104`). |
| Issuance draft submit or approve for a closed period | Not checked against closing. | A new approved document for a closed period would carry no link to the original. | It cannot become `issue` evidence: after close, `issuedDocument` admits only close-record candidates (`billrunissue.go:107-125`). It gains standing only as a named reissue replacement (design D8). The corrections read lists it as "Unlinked document after close" (design D11). Blocking it at submission needs issuance file changes; this is open question Q7 and residual R3. |
| A closed run's `charge` figure | Built from current candidates even after close (`billrunread.go:262-293`; documented in `billrunopenapi.go:18-19`). A recapture changes the closed run's displayed charge and adds the blocker `changed_after_close` (`billrunread.go:291-293`). | Not a document change, but it reads as "the closed month changed". | Out of S7.2a files. Corrections leave the field as it is. Freezing it to the close snapshot is a separate contract change (Q6, section 8). |

## 4. The model (Proposal)

### D1. Credit notes are corrections host records, not issuance documents

Section 2.2 shows that the server cannot issue an issuance credit kind today: the original is not an issued module document, and the server refuses credit kinds. The corrections host therefore records the credit note itself. It serves the module's `Documents` port from its own recorded facts (design D10):

- The original's snapshot comes from the approved draft, read at request time and recorded in the journal.
- The credit note's snapshot is created at approval: ID `cn-<correction>`, `Draft.Original` set to the original, and the original's kind, customer, entity, contract, currency, scale and classification.
- The module's `matches` check (`registry.go:464-476`) therefore holds by construction. Its amount check still binds the credit total to the approved difference.

The credit note has no number, because numbering is not wired. This is the same state as the original documents, and it is residual R1.

### D2. Correction kinds

| Kind | Module request | Server additions |
|---|---|---|
| `credit` | Target = effective amount − sum of the requested line amounts | Line amounts (design D3) |
| `reissue` | Target = `0`: credits the whole remaining effective amount | A named replacement document (design D8); its total is not capped |

The `debit_unsupported` refusal stays. An increase is always a reissue, which credits the original in full and names a replacement with the higher amount. This fills the HB-231 residual "Debit documents" (`../HB-231/plan.md:28`) without a debit kind.

### D3. Lines and amounts

- A credit lists `lines`: `[{"line": n, "amount": "decimal"}]`, where `n` is an index into the original's lines (`issuance.Line{Text, Amount, Tax}`, `types.go` in issuance at `Draft.Lines`).
  - The list has 1 to 200 entries, with no repeated index. Each amount is canonical, greater than zero, and at most the original's scale.
  - A line's remaining amount is its amount minus every applied credit note's amount for that line.
  - Each requested amount must not exceed the line's remaining amount (`line_exceeds_remaining`). An index outside the original gives `line_unknown`, and more fraction digits than the scale give `scale_mismatch`.
- A reissue's credit note credits every line's remaining amount. The server derives these amounts, and the request sends no `lines`.
- Credit note lines record the index, amount and tax flag. They do not record the line text, which I01 reads from issuance.
- All arithmetic uses exact decimal integers at the original's scale (`registry.go:140-163`). The design performs no rounding at any point, so D03 (precision) is not touched.

### D4. Currency and scale

The credit note uses the original's currency and scale only. No conversion happens at correction time. A reissue replacement must have the original's currency and scale (`replacement_mismatch`).

### D5. Cap

For each original, the sum of its credit notes is at most its total. This follows from the module: targets are non-negative and below the effective amount, so the effective amount never goes below zero (`registry.go:315-318`). For each line, credits are at most the line amount (design D3). A replacement document has no cap, because it is a separate document with its own four-eyes issuance approval.

### D6. FX for converted charges

The original's amounts are already in the document currency. A credit takes no rate. A reissue replacement comes from a recapture. When the original charge was converted, that recapture must carry `Corrects` and so reuses the recorded snapshot (`fxcorrection.go:32-52`). This matches SP-03, "issued documents never change rate" (S6.4a design A6, at HYB-528 revision `05889a53`, `docs/features/HYB-492/s6-4a-design.md:50`). The corrections host does not re-check FX. It checks that the replacement's candidate is a current candidate of the contract and period, and the capture path already enforces the FX rule.

### D7. Tax lines

Tax is out of scope, and I01 keeps "Tax not computed" (`design.md:1187`). The requester credits tax lines (`Tax: true`) explicitly, as their own line amounts. The server derives no proportional tax. The approver sees the net and tax amounts separately (Q3).

### D8. Reissue replacement

The reissue request names `replacement` and `replacement_digest`. The replacement must be:
- an approved, `matching_approved` draft in the session workspace (`replacement_not_issued`);
- for the same contract, customer, entity, currency, scale and period as the original (`replacement_mismatch`);
- built from a candidate that differs from the original's candidate and is a current candidate of that contract, billing profile and period (`replacement_mismatch`; current candidates come from `periodCandidates`, `billrunclose.go:41`);
- not already the `issue` evidence of any closing item, the replacement of another correction, or an original under correction (`replacement_in_use`).

Approval applies the full credit and links the replacement in one record. The closed run's `issue` item keeps the original as evidence. The replacement never completes a closing item. A replacement can itself be corrected later as an original (design D9).

### D9. Which documents can be corrected

An original is eligible when one of these holds:
- it is the last-completion evidence (`lastCompletion`, `billrunissue.go:152-162`) of the `issue` item of its contract in the bill run of its period, and that run is closed (`run_not_closed`, `document_not_evidence`);
- it is the linked replacement of an applied reissue.

Before close, an issued document is replaced through `item_replace` (`s7-1a.md:69-77`), and unissued amounts go through S7.2b. Q5 asks the owner about this.

### D10. The documents adapter

`correctionDocuments` implements `corrections.Documents` from the host's own maps. `DocumentOf` returns the recorded original or credit snapshot. `CreditsOf` returns the recorded credit note IDs of an original in application order. It never calls issuance, so live operation and replay see the same facts (`.agents/rules/quality.md`, "Replay uses the recorded settings and recorded state").

### D11. Derived items on the read

The read derives two items. They are not records:
- **Changed after close.** A closed run's contract whose current candidates differ from the close snapshot (`billRunChangedAfterClose`, `billrunread.go:163-180`) is listed as a suggested correction. This is P-7's "correction proposal" (`design.md:452`). The module refuses system requesters (`registry.go:108-116`), so no request is created automatically.
- **Unlinked document after close.** An approved draft for a closed period that is neither evidence nor a replacement is listed.

## 5. Four-eyes approval

| Step | Who | Rule |
|---|---|---|
| Request | A human with `operate_closing` and issuance draft `inspect` | The request reads the original through `inspectDraftRecord`, as `bill_run.issue_complete` does (`billrunissue.go:89`). |
| Approve | A human with `approve_closing` and draft `inspect` | The approver is not the requester (module `self_approval` → `self_approval_denied`). The approver is not the approver of the original draft, nor of the replacement draft (`self_approval_denied` / `original_approver`). |
| Credit note record | The approver, in the same command | Approval and application are one decision, so no approved but unapplied state is kept. |
| Withdraw | A human with `operate_closing` | Withdrawal is allowed while the correction is requested. It is audited, and one person may do it, because it moves no money (OD-4). |

- Assistants and system actors are refused. The server requires a human answer before the module is called, as `billrunissue.go:41-43` does.
- The closing rights are reused, because close is the existing four-eyes money act on the same objects. New rights would need `modules/auth` changes (Q4).
- The separation rule is described in a `correctionSeparation` map, as `closingSeparation` is (`closingcommands.go:24-28`).

## 6. Journal

- **File.** `<data>/corrections/journal`, with a 64 MiB maximum. Record kinds are `settings`, `request`, `approve` and `withdraw`. Encoding is canonical JSON at version 1, with strict decode and re-encoding comparison (`costpoolhost.go:98-118`). The record maximum is `appendjournal.MaxLine − 256`. The journal holds at most 64 settings records.
- **Records.**

| Op | Body |
|---|---|
| `request` | `workspace`, `actor`, `at`, `rationale`, `correction{id, kind, reason, evidence, period}` and `original{draft, draft_digest, kind, class, region, tax, statutory, customer, entity, contract, currency, scale, total, lines[{amount, tax}], submitter, approver, period, cycle, candidate, candidate_digest}`. A credit adds `lines[{line, amount}]`; a reissue adds `replacement{…same facts…}`. |
| `approve` | `workspace`, `actor`, `at`, `rationale`, `id`, `digest`, `credit{id, total, lines[{line, amount, tax}]}` |
| `withdraw` | `workspace`, `actor`, `at`, `rationale`, `id` |

- **Request digest.** The server digest `correction_request_v1` covers the module request digest, the kind, the lines, the original's `draft_digest` and, for a reissue, the replacement and its digest. The approver confirms this digest, so the line split and the replacement are approved, not only the total.
- **Write order.** A command validates, calls the module in memory, then appends.
  - If the append fails, the host marks itself failed, and later corrections commands and reads answer `dependency_unavailable`.
  - Approve calls the module's `Approve` and then `Apply`. If `Apply` fails after `Approve` on the live path, the host is marked failed and nothing is journaled, as with `replaceIssue` (`billrunissue.go:217-220`). After a restart, the correction is restored as requested.
- **Replay.** At start, after the settings record:
  - Each record sets the host clock to its `at` value. `request` calls `Request` with the recorded target. `approve` rebuilds the credit snapshot, then calls `Approve` and `Apply`. `withdraw` calls `Withdraw`.
  - Replay reads no issuance, closing or pricing state.
  - A module refusal during replay fails start with `ErrConfig`, as `errClosingReplay` does.
- **Tenant scoping.** Every record carries its workspace, which comes from the session (`ctx.Workspace`) and never from a field. The module keys all state by workspace, and the host's maps are keyed by workspace too.
- **Limits.** `corrections.Limits{Workspaces: 64, Corrections: 10000, Records: 10000}`. Per original, at most 50 applied credit notes (`limit`). Per credit, at most 200 lines. Read pages hold at most 100 rows.

## 7. Commands, reads and the OpenAPI contract (all additive)

### 7.1 Commands

| Command | Target | Fields | Right | Trust hold |
|---|---|---|---|---|
| `correction.request` | correction ID (at most 100 bytes, `[A-Za-z0-9._:-]`) | `original`, `original_digest`, `kind` (`credit`, `reissue`), `reason` (module reasons), `evidence` (ID), `lines` (text, credit only), `replacement` and `replacement_digest` (reissue only) | `operate_closing` | refuse, `reasonChange` |
| `correction.approve` | correction ID | `digest` | `approve_closing` | refuse, `reasonChange` |
| `correction.withdraw` | correction ID | none | `operate_closing` | allow, `reasonPending` |

- All three commands are mutating, need a rationale, and require a human.
- The module key is the correction ID.
- `Explain` and `RecordFinal` are not wired: no credit arises outside the host, and ERP finals belong to S8.2 (`.agents/rules/design-first.md`, "no commands no requirement uses").

**Refusal order for request:**
1. dependency;
2. human;
3. form, including the kind and field combination;
4. original in workspace (`permission_denied`, the same answer as for a missing original, as in `billrunissue.go:86-88`);
5. `inspect` and digest (`evidence_stale`);
6. `document_not_issued`;
7. `run_not_closed`;
8. `document_not_evidence`;
9. the line checks;
10. the replacement checks;
11. the module.

**Outcome fields.** `correction`, `state`, `kind`, `original`, `difference`, `effective`, `digest`, and after approval `credit_note` and `replacement`.

**Codes and reasons.** One list is declared on all three commands, as for the cost pool (`costpoolcommands.go:47-48`). Pin it in `capturereasons_test.go` as `pinnedCorrectionReasons`, in the `pinnedCommandReasons` map that HYB-515 added on `main`.

```
base_changed, closed, correction_pending, document_not_evidence, document_not_issued, key_reused, limit,
line_exceeds_remaining, line_unknown, no_change, not_found, not_requested, original_approver,
replacement_in_use, replacement_mismatch, replacement_not_issued, run_not_closed, scale_mismatch
```

| Module or server result | Code / reason |
|---|---|
| `self_approval` | `self_approval_denied` |
| approver approved the original or the replacement | `self_approval_denied` / `original_approver` |
| `digest_changed`, or a stale original or replacement digest | `evidence_stale` |
| `base_changed` | `evidence_stale` / `base_changed` |
| `not_requested`, or `closed` (withdraw after apply) | `invalid_stage` / that reason |
| `key_reused`, `correction_pending`, `no_change`, `scale_mismatch` | `prerequisite_failed` / that reason |
| unknown correction in the session workspace | `prerequisite_failed` / `not_found` (identical for another workspace's ID) |
| `ErrLimit` | `prerequisite_failed` / `limit` |
| `document_mismatch`, `amount_mismatch`, `unlinked_credit`, `debit_unsupported`, `credit_issued` | unreachable by construction; mapped to `internal_error`, and the host is marked failed |

- `document_not_issued` already exists for `bill_run.issue_complete` (`billrunissue.go:20`). It is reused with the same meaning. Every other name is new.
- **Idempotency.** An identical repeat of a request by the same requester returns the correction (`registry.go:285-290`). An identical repeat of an approval by the same approver returns the applied correction. Neither appends a journal line.

### 7.2 Reads

| Route | Result |
|---|---|
| `GET /api/v1/corrections?period=YYYY-MM[&after=]` or `?original=<draft>` | `corrections`: rows by request time then ID, with `id`, `kind`, `state`, `original`, `contract`, `customer`, `period`, `currency`, `reason`, `evidence`, `difference`, `target`, `lines`, `credit_note{id, total}`, `replacement{id, total}`, `requester`, `requested_at`, `approver`, `approved_at`, `withdrawn_by`, `withdrawn_at` and `digest`. `originals`: per corrected original, `total`, `credited`, `effective`, `replaced_by` and `open`. `totals` per currency, over corrected originals: `original_total`, `credited`, `replacement_total` and `net`. `suggested` and `unlinked`: the derived items of design D11. `next`. |
| `GET /api/v1/corrections/{id}` | One correction, including its credit note lines. |

- **Admission.** `closingReadRights` (`operate_closing`, `approve_closing`, `administer_installation`; `closingread.go:19`), with a session, CSRF and the session workspace only.
- **Not found.** An unknown ID, another workspace's ID, a malformed ID and an unknown period answer the same 404 body.
- **Bad query.** Exactly one of `period` and `original` is allowed; anything else is 422 `invalid_request`.
- **Outage.** The read answers 503 `dependency_unavailable` while the host is absent or failed.
- **Live data.** `suggested` and `unlinked` read closing, pricing and issuance live. When any of these is unavailable, the read marks `partial: true` and never invents rows.

### 7.3 OpenAPI

- A new `correctionsopenapi.go` documents both read paths, called with one line from `openapi.go`, as `costPoolDocument` is (`openapi.go:73`).
- The commands appear through the catalogue with `x-reasons` and a body note for `lines`, as `costPoolBodies` has (`costpoolcommands.go:39`).
- `boundary.go` gets one line, `s.correctionRoutes(mux)`, as for `billRunRoutes` (`boundary.go:119`).

## 8. Effects on the bill-run read, U01 and I01

- **Bill-run read and U01.** No field changes in S7.2a.
  - The closed run's status stays `closed`, its `issue` items keep the original as evidence, and `counts.invoiced` does not move.
  - Corrections never touch `charge` or `margin`, which are charge figures from candidates, not document figures.
- **Figures and labels.** Corrected figures are document figures from the corrections read. They never replace a closed figure.

| Figure | Label (EN, draft for TW review) | Source |
|---|---|---|
| Original document total | Invoiced | original `total` |
| Sum of credit notes | Credited | `credited` |
| Original after credits | Net of credits | `effective` |
| Replacement total | Reissued as {document} | `replacement.total` |
| Period net over corrected documents | Net invoiced after corrections | `totals.net` |

- **Run header after close.** It keeps "Closed months cannot be reopened. Correct with a credit or reissue." (`design.md:395`).
- **Follow-up for B08 and U01 (Proposal, not this step).** One line under the money figures: "Credited after close: {amount}" from `totals.credited`, linking to I01. This needs B08 and U01 console files outside S7.2a.
- **Recapture moves the closed charge (Q6).** The existing contract shows a closed run's `charge` moving after a recapture. Root default: leave it in S7.2a and record it. A separate bounded change can freeze closed-run `charge` to the close-snapshot candidates and label it "Closed charge".
- **I01 Corrections section** (console, screen review class).
  - It goes on the document detail, after Bill run. It shows the document's corrections, Invoiced, Credited and Net of credits, credit notes with their lines, the replacement link, the open correction with its digest, and the actions Request credit, Request reissue, Approve and Withdraw. Each action carries its rights line and refusal text.
  - The list gets a "Corrected" marker per document.
  - The legacy static panel in `Screen.tsx` stays until the legacy screen is removed. Its wording no longer applies to the live I01.

## 9. Tenant boundary

- Commands take the workspace from `ctx.Workspace`, and reads take it from the session.
- Originals and replacements are checked against `financialIssuance.drafts[id].Workspace` before any other check (`billrunissue.go:86-88`).
- Correction IDs are looked up only in the session workspace, and another workspace's correction is indistinguishable from a missing one.
- The journal record's workspace is never taken from input.
- Residual: issuance holds one workspace (`approvalseed.go:154`), so a second workspace cannot create originals today.

## 10. Files

**Allowed by the step (`design.md:1032`):**
- New server files: `apps/api/server/corrections.go` (host, adapter, journal), `correctionscommands.go`, `correctionsread.go`, `correctionsopenapi.go`, and their tests `corrections_test.go`, `correctionshost_test.go` and `correctionsproperty_test.go`.
- One line in `boundary.go` and one line in `openapi.go`.
- New I01 files: `apps/console/src/modules/issuance/pages/invoices/Corrections.tsx`, `corrections.ts` and `corrections.test.ts`.

**Outside the allowed list. These need coordinator acceptance (precedent: `s7-1a.md:111-122`):**

| ID | File | Change |
|---|---|---|
| D-1 | `billrunissue.go` | Refuse `item_replace` on a closed run (`run_closed`), as in section 3. Needed for invariant I. |
| D-2 | `admin.go` | One line in the definitions list (`admin.go:464-466`). |
| D-3 | `trusthold.go`, `trust_hold_test.go` | Three rows, and the pinned count rises by 3. |
| D-4 | `capturereasons_test.go` | The `pinnedCorrectionReasons` pin. |
| D-5 | `server.go` and the start and close paths | Open and release the corrections journal, as for the closing journal (`closinghost.go:152-189`, `:226-231`). |
| D-6 | `Detail.tsx`, `copy.ts`, `Live.tsx` (items list), `docs/ui/screens/I01/spec.md`, `README.md` and `invoices.css` | Mount and copy for the Corrections section. |

- The corrections files call no closing, issuance or pricing mutation. A type-checked guard test, modelled on the Reopen guard, enforces this.
- **Recommendation.** Split S7.2a into S7.2a-1 (server; financial, tenant and public contract) and S7.2a-2 (I01; screen review with ui-designer and TW), so that each PR has one review class.

## 11. Test plan

**Literal cases (server):**
- Every refusal in section 7.1, in order, including adjacent pairs: missing original before stale digest, not issued before not closed, not closed before not evidence.
- Repeats: an identical request, an identical approval, and the same key with different content (`key_reused`).
- Self approval; approval by the original's approver and by the replacement's approver.
- An assistant or system caller.
- Trust hold refusing request and approve while allowing withdraw.
- Another workspace's correction answering exactly like a missing one, in the command and the read.
- `run_not_closed` before close.
- After restart, `bill_run.issue_complete` on a closed run refusing `run_closed` (D-1).

**Journal:**
- A pinned canonical record per op.
- Strict decode refusing unknown fields and non-canonical bytes.
- Replay after every op, giving the same `EffectiveOf` and read body.
- A replay with issuance empty, proving that replay needs no live document.
- Append fault that marks the host failed with nothing journaled.
- `Apply` fault after `Approve` marking the host failed, then a restart that restores the correction as requested.
- Settings record rewritten only on change.

**Properties (seeded `math/rand`, 200 seeds × 150 steps, against an independent cents model):**
- P1: for each original, the sum of credit note totals is at most the original total, and the effective amount is never below zero.
- P2: for each line, the credited amount is at most the line amount.
- P3: a credit never raises the effective amount. Only a reissue adds money, and that money is the replacement's own total, which may exceed the original.
- P4: the original's draft record digest, module draft digest and the closing `issue` evidence are byte-identical before and after any sequence. The test compares JSON encodings of `financialIssuance.drafts[id]` and `closing.Item`.
- P5: replaying the journal gives identical host state and read bodies.
- P6: `totals.net` equals `original_total − credited + replacement_total` per currency, and amounts are never summed across currencies.

**Contract:**
- OpenAPI read paths, and catalogue entries with reasons.
- `pinnedCorrectionReasons`.
- The Reopen guard still counts exactly one call.
- A new guard: no mutation call from `corrections*.go`.

**Console:** model tests for figures and labels, rendering for each state (none, requested, applied, reissued, denied and failed), and a narrow layout.

**Gates:** `go test ./apps/api/... -race`, the 1,500-line limit and the no-comments check.

## 12. Open questions for the owner (money rules)

| # | Question | Recommended default |
|---|---|---|
| Q1 | Cap: may credits on one document exceed its total? | No. The cap is the original total, and each line is capped at its own amount. An increase is a reissue. |
| Q2 | Partial credits: allow several partial credits? | Yes, one open at a time per document, up to 50 per document. |
| Q3 | Tax: must a net credit carry a proportional tax credit? | No derivation. The requester credits tax lines explicitly, and the approver sees net and tax apart. "Tax not computed" stays until tax is in scope. |
| Q4 | Rights: reuse `operate_closing` and `approve_closing`, or add correction rights? | Reuse. The approver must also differ from whoever approved the original or the replacement. |
| Q5 | May a document be corrected before its run closes? | No. Before close, use `item_replace` or S7.2b adjustments. |
| Q6 | Should a closed run's `charge` stay fixed to the close snapshot after a recapture? | Yes, in a separate bounded change labelled "Closed charge". S7.2a leaves the field unchanged. |
| Q7 | Should issuance refuse to approve a draft for a closed period unless it is a named reissue replacement? | Yes later, as an issuance change. Until then, such drafts are listed as "Unlinked document after close" and cannot become `issue` evidence. |
| Q8 | Credit application to future invoices (S7.3a balances): may an applied credit note be used against a later invoice? | Not in S7.2a. A credit note is recorded as "Not applied". S7.3a turns credit notes into balances, with its own four-eyes and the B11 rule that only confirmed application changes a balance (`B11/spec.md:36`, `:192`). |
| Q9 | Which period does a credit belong to in reporting? | The original's bill-run period for the figures, with the credit note's own date shown beside it. |

## 13. Residuals

- **R1.** Credit notes and replacements are not numbered or rendered. When numbering is wired, credit notes should become issuance credit-kind documents, and the adapter should switch to `issuance.Registry`.
- **R2.** Issuance drafts are memory-only (section 2.3). After a restart, a live request on an original whose draft is gone answers `document_not_issued`, but the journaled corrections still replay.
- **R3.** Q7: approved drafts for closed periods are not blocked at issuance.
- **R4.** No receivables effect: a credit note does not reduce an outstanding receivable until S7.3a (`../HB-231/plan.md:57`).
- **R5.** The B08 and U01 "Credited after close" line is a follow-up outside S7.2a files.
- **R6.** Line-level trace to charge lines is still absent (`s7-1a.md:103`).

## 14. Review record

| Round | Reviewer | Outcome |
|---|---|---|
| 1 | Independent design review (financial, tenant, public contract) | Pending |
