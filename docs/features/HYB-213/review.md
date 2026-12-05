---
type: VerificationRecord
title: HYB-213 review record
description: Records the independent design review of the HYB-213 design and, per step, the change reviews, findings, resolutions and re-reviews; design review round 1 returned CHANGES REQUIRED and corrections F1 to F10 are folded in; holds the step table and the owner questions with the root default in force.
status: draft
ticket: HYB-213
updated: 2026-12-05
tags: [HYB-213, W-20, marketplace]
sources:
  - resource: design.md
---

# HYB-213 review record

## Design review round 1

Round 1 was held on 2026-12-05 by an independent read-only reviewer on revision `e14b1838`, covering financial, tenant and permission, public contract, DBA and security ([design](design.md) section 12). Outcome: **CHANGES REQUIRED**, design text only, with corrections F1 to F10 and non-blocking notes. All are folded into the design (section 14 there). A bounded re-review of F1 to F10 is required before step 1 starts.

| Round | Revision | Reviewer role | Outcome | Findings | Resolution |
| --- | --- | --- | --- | --- | --- |
| 1 | `e14b1838` | Independent read-only design reviewer | CHANGES REQUIRED | F1 to F10; non-blocking notes | Folded in |
| 2 | `156900e7` | Bounded re-review of F1 to F10 | CHANGES REQUIRED (text) | C1 to C4 | Folded in; see round 2 |

| Finding | Correction required | Where folded in |
| --- | --- | --- |
| F1 | Rebilling all or nothing: rebill commands refused whole with `prerequisite_failed` (`issuance_unwired`) until credit notes are wired; credit and re-issue captured, sealed and issued together; credit copies the issued original's converted lines and FX snapshot, never re-converted (P9) | design 4.8, 4.9, 6, 8.1 step 11b, 10 |
| F2 | Option (a): void approval refused while any ledger entry is reserved, approved, issued or `would_differ`; claims-source guard as P13 | design R9, 4.2, 4.9, 8.1 step 6c |
| F3 | Capture order ledger, claims, candidate under `s.domain`; fail closed; start-up finding for a reserved entry without candidate, released only by two people | design 4.8, 4.12, 5, 6, 8.1 step 11a2 |
| F4 | P2 by sign; combined bound `q_policy + q_currency`; who each rounding favours; partial-refund under-credit; "never overcharges" removed; Q6 open | design 1, R6, 4.1, 4.9, 10 |
| F5 | Σ refunds per original line ≤ charged; sealed revision of `Original.Month`; `would_differ` creates a U03 task | design R10, 4.3 |
| F6 | Hold `negative_total`, not dismissible; credited through the credit-note path | design 4.3, 4.7 |
| F7 | Member net > 0, clawback net < 0, payout currency; newer revision after membership makes `received` false; v2 label whenever `Net < 0` or `Kind`/`Reverses` set | design 4.5, P6, 6 |
| F8 | `permission_denied` for missing and other-workspace records on commands, `prerequisite_failed` for limits, reads 404 `unsupported_command` | design 1, 5, 6, 8.1 step 8 |
| F9 | Reserve kinds and sizing; batch bounds and size test, atomic batches; quanta versioned per snapshot; restale in the same transaction in step 10 | design 4.10, 4.11, 8.1 steps 7 and 10, 8.2 |
| F10 | Holds `outside_term` and `contract_not_active` | design 4.7, 8.1 step 6b |
| Non-blocking | 6b split into 6b and 6c; 11a split into 11a1 and 11a2; `note` in every write in step 7; A→B→A mapping gap recorded | design 8, 8.1, 8.2, 11 |

## Design review round 2

Bounded re-review on 2026-12-05 of revision `156900e7`. F1, F4 to F8, F9a, F9b, F9d and F10 are resolved. Four text corrections remain, all folded into the design:

| Correction | Required | Where folded in |
| --- | --- | --- |
| C1 | `rebill_request` with `mode: credit_only` (reasons `wrong_identity`, `negative_total`) issues only the credit note, all or nothing and two-person, leaves the original `corrected` with no new live entry; `ApproveVoid` allowed once every entry is `corrected` or `released`; a never-billed negative month stays held (residual) | design R9, 4.2, 4.3, 4.8, P13, 6, 8.1 steps 6c and 11b, 11 |
| C2 | `ledger_release_approve` reverses the entry's claims and releases it in one batch; refused only while a candidate exists; 11a2 fault test after step (2); reserve kind added | design 4.8, 4.10, 6, 8.1 steps 6c, 7 and 11a2 |
| C3 | Identity pins profile, label set, format version, limits and quanta-version history; a new quanta version at start is not a mismatch; `quanta_changed` stale marks in the same start batch | design A3, 4.10, 8.1 step 7 |
| C4 | Total about 22,200 lines; 11a1 capture refused `unsupported_capability` until 11a2 | design 8, 8.1 step 11a1, 9 |

## Steps

Each step is one branch `feat/HYB-213-step<N>` and one PR from `origin/main`. Allowed files and acceptance are in design section 8.1; sequencing with other tickets is in section 8.2.

| Step | Content | Size | Review class | Depends on | State |
| --- | --- | --- | --- | --- | --- |
| 1 | Currency quanta, charge v2, rounding once | ~800 | financial, public contract | design review | Not started |
| 2 | Transaction versions, voids, terms and support | ~1,300 | financial, tenant, public contract | 1 | Not started |
| 3 | Events, credit lines, tasks | ~1,200 | financial, public contract | 2 | Not started |
| 4a | Fee schedules and expected fees | ~900 | financial, public contract | 2 | Not started |
| 4b | Settlement v2: signed net, reversals | ~1,100 | financial, public contract | 4a | Not started |
| 5 | Payouts, clawbacks, settlement reconciliation read | ~1,100 | financial, public contract | 4b | Not started |
| 6a | Ports and dismissals | ~800 | financial, tenant, public contract | 3, 5 | Not started |
| 6b | Monthly snapshot, holds, release, stale marks | ~1,000 | financial, tenant, public contract | 6a | Not started |
| 6c | Issuance ledger, void guard, ledger release, rebill tasks | ~800 | financial, tenant, public contract | 6b | Not started |
| 7 | `Op`, `Restore`, registry identity, quanta versions, notes, batch bounds, reserve, format pins | ~1,300 | DBA | 6c | Not started |
| 8 | Server registry, settings, journal, rights, reads | ~1,400 | tenant, DBA, public contract, security | 7; HYB-211 7, HYB-215 4 | Not started |
| 9a | Transaction, version, void, statement and seal commands | ~1,200 | financial, tenant, public contract | 8 | Not started |
| 9b | Settlement, payout, remittance, event, policy and fee commands | ~1,300 | financial, tenant, public contract | 9a | Not started |
| 10 | Port adapters, restale in the same transaction, dismissal and snapshot commands, R2 gate | ~1,200 | financial, tenant, public contract | 9b; HYB-211 8 | Not started |
| 11a1 | Capture, snapshot binding, candidate v13, FX of `Exact`; capture refused until 11a2 | ~800 | financial, tenant, public contract | 10; HYB-211 10a, HYB-215 6a | Not started |
| 11a2 | Capture write order, fail-closed reserve, ledger release | ~700 | financial, tenant, public contract, DBA | 11a1 | Not started |
| 11b | Execution re-checks, v13 seal label, all-or-nothing rebilling, customer read | ~1,100 | financial, tenant, public contract | 11a2; HYB-209 9, HYB-207 10, HYB-215 6c | Not started |
| 12 | FOCUS export mapping | ~600 | public contract, tech-writer | 7 | Not started |
| 13a | B07 tabs and glossary rows | ~1,400 | `ui-designer`, tenant, tech-writer; owner screen verification | 10 | Not started |
| 13b | B11 rebilling panel | ~900 | as 13a | 13a, 11b | Not started |
| 13c | U03 marketplace tasks | ~800 | as 13a | 13a | Not started |
| 14 | Independent QA and DBA verification; MP01–MP04, AUD-DB-10 | ~500 of records | QA, DBA (read-only, separate from author) | 11b, 13b, 13c | Not started |

## Owner questions

Each root default is changeable and provisional for the register HYB-453. After round 1, Q1, Q3, Q4, Q6, Q10, Q12, Q13 and Q15 stay open with the owner; the others are root defaults, kept and reported. Details are in design sections 3 and 11.

| No. | Question | Root default in force | Status |
| --- | --- | --- | --- |
| Q1 | Pilot roles, channels and offer types | Buyer, marketplace, MSP collector, public and private offers; others hold `pilot_scope` | Owner question (open) |
| Q2 | HB-212 provisional discount rules | All kept; discount only | Root default, kept and reported |
| Q3 | Seller fee pass-through to customers | Never; fees only compared | Owner question (open) |
| Q4 | Settlement authority and posting | Report is authority; nothing posted | Owner question (open) |
| Q5 | Dismissible holds | Only `usage_overlap_unverified`, two-person | Root default, kept and reported |
| Q6 | Minor-unit table and rounding mode (D03) | FX default quanta, toward zero, once | Owner question (open) |
| Q7 | Correctable transaction fields | Identity fixed, others versioned; void for identity | Root default, kept and reported |
| Q8 | Instalments as separate charges | No; tasks only | Root default, kept and reported |
| Q9 | Account-to-customer source | `relationships` through the accounts port, first and last day | Root default, kept and reported |
| Q10 | Cross-module duplicates without evidence | Hold with two-person dismissal | Owner question (open) |
| Q11 | REC02 required; settlement reconciliation informational | Required; informational | Root default, kept and reported |
| Q12 | Rebilling by full reversal or delta | Full reversal and re-issue | Owner question (open) |
| Q13 | FOCUS column names in an export | Mapping pinned, no route | Owner question (open) |
| Q14 | Who releases a monthly marketplace result | `approve_marketplace_changes`, separated from preparer and cited authors and approvers | Root default, kept and reported |
| Q15 | Real offers, statements, settlements, payouts and fee schedules | Synthetic only | Owner question (open) |
| Q16 | Registry identity check meaning | Journal identity pin | Root default, kept and reported |

## Design verification

Run on 2026-12-05 in `/private/tmp/hyb213d` on macOS (MacBook Pro), on the design commit:

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (shell loop over the `sources` paths from the document's folder) |
| `git diff --check` | PASS (`git diff --cached --check`) |
| Only `docs/features/HYB-213/design.md` and `review.md` changed | PASS (`git diff --cached --name-only`) |
| `python3 -m unittest discover -s tests/docs_format -v` | FAIL, not from this document: files under `docs/features/HYB-341/` on main carry `active`, `implemented` or `verified`; no HYB-213 file is listed |

## Design review round 3 outcome

Root verified that C1 to C4 are folded in with the reviewer's exact text (credit-only correction and void after correction, ledger release reversing claims in one batch, quanta-version history in the identity with an atomic start batch, the 22,200-line total and the 11a1 capture refusal). The design is accepted for step 1. Owner questions Q1, Q3, Q4, Q6, Q10, Q12, Q13 and Q15 stay open; the other root defaults stand until the owner changes them.
