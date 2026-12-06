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

## Step 1

Branch `feat/HYB-213-step1` from main `8ac9f799`, on macOS (MacBook Pro). Scope: currency quanta and a v2 charge rounded once with its residue (design 4.1). Files: `modules/marketplace/{quanta.go (new), types.go, registry.go, charge.go, digest.go}`, tests `rounding_test.go` (new), `property_test.go`, `digestfields_test.go`, and this record.

**Decisions.**

- Rounding is a separate pure function, `RoundCharge(Charge, Quanta)`, applied to a v1 charge. `ComputeCharge` is unchanged, so v1 bytes cannot move. A charge that already carries the v2 label is refused (`ErrInvalid`), so rounding happens once by construction.
- `Quanta` is an opaque, versioned value from `NewQuanta` or `ParseQuanta`. `DefaultCurrencyQuanta` equals the FX default `EUR:0.01,JPY:1,KRW:1,USD:0.01`; a test pins it against `apps/api/server/fxsettings.go`. A registry takes one table through the option `WithQuanta`. `NewRegistry` stays source-compatible because options are variadic. A v2 charge records `QuantaVersion`, so a snapshot (step 6b) can record the version it used.
- A currency missing from the table gives the hold `currency_quantum_unknown`. It applies only when no earlier hold exists. A held v2 charge has no lines or amounts.
- FX path: `ConversionLines` returns the unrounded `Exact` amounts (for v1, the amount, which is exact), never a rounded amount. A converting caller therefore rounds only in FX.
- The v2 digest (`marketplace_charge_v2`) adds the following to the v1 fields: currency, quanta version, quantum, per-line exact and residue, exact total and residue total. v1 views and digests are unchanged.
- Credit lines arrive in step 3. P2 by sign is proven on the rounding function with negative values; at the charge level every exact amount is ≥ 0 in this step.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace` | PASS |
| v1 pins (`refusal_test.go` `TestDigests`) unchanged | PASS |
| P2 by sign on 3,000 signed values against `big.Rat` (`property_test.go` `TestRoundingOnceBySignAgainstAReference`) | PASS |
| 1,500 random charges in six currencies with quanta 1 to 0.0001 plus an unknown currency, against a `big.Rat` reference, including the combined bound (`TestRandomRoundedChargesAgainstAReference`) | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | 58 mutants. First run: 54 mutants, 46 killed and 8 survived. Of the 8, four were unreachable self-checks or redundant guards, removed (the empty-text check, the magnitude and step checks, the sum identity, `!c.made`). Three were killed by new tests (a held charge rounded twice; the first hold kept for a seller in CHF; the currency kept on a held charge). The eighth was the `ok` branch of `roundOnce`, removed as unreachable. Re-run of the 45 that still applied: 45 killed. Four mutants on the revised lines: 4 killed. Result: 0 survivors |
| `git diff --check`; files under 1,500 lines; no comments or floating point (`TestTheSourceHasNoFloatingPointOrComments`) | PASS |

Review: financial and public contract, pending.

## Step 1 review outcome

Independent financial and public-contract review of `9a6f3275`: **APPROVE**, with one point P3 that root applied.

- **P3.** `roundOnce` now returns the flags of `value.Quanta` and `exact.Units`. `RoundCharge` maps a false flag to `ErrSelfCheck` (`modules/marketplace/quanta.go`). Reachability:
  - At function level, a negative scale makes `Quanta` refuse. This is pinned by `TestRoundingRefusesAScaleItCannotUse` in `rounding_test.go`.
  - The `exact.Units` flag cannot be reached, because `Quanta` already refuses a negative scale and never returns nil units.
  - Through `RoundCharge`, neither flag can be reached: the scale comes from the fixed quantum set (0 to 4) and the mode is a constant. The mapping stays as a guard and has no `RoundCharge` test.

**Decisions accepted.**

1. Rounding is the separate pure function `RoundCharge` over a v1 charge. A v2 charge is refused, so rounding happens once.
2. `Quanta` is an opaque versioned value. `DefaultCurrencyQuanta` is pinned to the FX default. The registry takes one table through `WithQuanta`, with variadic options.
3. `currency_quantum_unknown` applies only when no earlier hold exists. A held v2 charge has no amounts.
4. `ConversionLines` returns `Exact` only, so FX rounds once.
5. The v2 digest adds currency, quanta version, quantum, per-line exact and residue, exact total and residue total; v1 bytes are unchanged.

**Conditions for later steps.**

| No. | Step | Condition |
| --- | --- | --- |
| C1 | 6b, 11a | Billing use accepts only `ChargeLabelV2` charges and refuses v1 with `ErrInvalid`, pinned by a test |
| C2 | 6b | `RoundCharge` is called only with `r.Quanta()`; the snapshot cites `QuantaVersion` and `Quantum`; a snapshot built under another quanta version is stale or refused, with a test |
| C3 | 3 | Credit lines go through `RoundCharge`; negative P2 is asserted on real credit charges; `negative_total` applies before any customer use |
| C4 | 7 | Replay of `RoundCharge` with the recorded quanta version reproduces the v2 digest |
| C5 | 11a | A converted charge records that FX rounded it, so the v2 rounded `Amount` and `Total` are never also issued |

After P3: `gofmt -l`, `go vet` and linux/386 `go vet` on marketplace, `go test -race -p 1 -count=1 ./modules/marketplace`, and `git diff --check` all PASS.

## Step 2

Branch `feat/HYB-213-step2` from main `ffceea53`, on macOS (MacBook Pro). Scope: transaction versions, voids, region, contract link, support and `Terms` (design 4.2).

**Files.**
- In the step 2 list: `modules/marketplace/{version.go (new), terms.go (new), types.go, registry.go, digest.go}`, tests `version_test.go` (new) and `property_test.go`, and this record.
- **Scope deviation.** The acceptance requires that a void block new statements, settlements and policies, but the write paths live outside the step 2 list. Each of `statement.go`, `settlement.go` and `policy.go` therefore gains one `st.voided()` condition on its existing `ErrRejected` branch (`RecordStatement`, `RecordSettlement`, `RecordPolicy`, `ApprovePolicy`). Nothing else in those files changed.

**Decisions.**

- Version 1 is derived from the write-once transaction when it is recorded: approved, no author, `First = Term.Start`, `Support = unknown`, no region, contract or evidence. Proposals are numbered from 2 with no gap, and at most one may be pending. A later version may not start before the version in force at the end of the history, nor after that version's term end. Approval is by another person. The version in force for a month is the highest approved version with `First ≤ month`.
- Identity fields (provider, agreement, role, type, product, offer, currency, accepted and start month) are not version members, so they stay write-once (R9). Every version is checked with the transaction form rules on the merged transaction, for example a buyer must keep collector `msp`.
- `WithdrawVersion` and `WithdrawVoid` were added, by the author only and single-person, so a pending proposal cannot block a transaction for ever. They move no money.
- A void is two-person and only an approved void blocks anything. A pending void blocks nothing. After approval, the following are refused `ErrRejected`: new statements and revisions, settlements and their revisions, policies and policy approvals, version proposals and approvals. A repeat of an existing revision writes nothing and is still answered. Sealing a recorded revision is still allowed, because a seal is a judgement and not a new fact. Reads keep working.
- **Ledger hook (F2a, C1).** Step 2 has no issuance ledger, so no ledger entry can exist and `ApproveVoid` has no ledger guard yet. Step 6c adds the guard inside `ApproveVoid`, with a test:
  - refuse `ErrRejected` while any entry of the transaction is `reserved`, `approved`, `issued` or `would_differ`;
  - allow once every entry is `corrected` or `released`;
  - keep P13 for a replacement transaction.
- **`outside_term` and `contract_not_active`** are snapshot holds of step 6b (design 4.7), not step 2. `Terms` supplies the data:
  - the term state: `not_started` before the start, `ended` after the term end of the version in force, `active` otherwise;
  - the contract link, which reads `contract_unlinked` without a contract and `contract_unchecked` with one. The contracts port arrives in step 6a and the `contract_not_active` hold in 6b.
- `Terms` returns no amount and no customer view. Private-offer terms appear only in this operator read.
- Versions per transaction count against `Limits.Revisions`.
- **Residual.** Statement and policy month bounds still use the write-once term. A renewal version that extends the term end does not yet allow statements after the original end, which is conservative. This is to be revisited with step 6b's `outside_term`.
- **Step 1 conditions.** C1 to C5 belong to steps 3, 6b, 7 and 11a. No amount path changed in this step, and the v1 and v2 charge pins pass unchanged.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace` | PASS |
| v1 pins (`TestDigests`) and v2 pin (`TestTheV2DigestIsPinned`) unchanged; version digest pinned and every field changes it (`TestEveryVersionFieldChangesItsDigest`) | PASS |
| Version history property: 200 random histories of proposals, approvals, withdrawals and voids against a reference model, `Terms` compared for 60 months (`TestRandomVersionHistoriesAgainstAReference`) | PASS |
| Tenant: every new call on another workspace or an unknown one answers `ErrNotFound` (`TestAnotherWorkspaceIsAMissingTransaction`) | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | First run: 78 mutants, 69 killed, 9 survived. Two checks were redundant and removed (`First < Term.Start`, already implied by the version in force; `validMonth(TermEnd)`, already in the transaction form). `latest` was replaced by `inForce("9999-12")`. The rest were killed by new tests (subscription form, an end before the term, a month `2026-00`, void conflicts by evidence and by author, a repeat withdrawal by another author). Final: 79 mutants listed, 75 applicable, 75 killed, 0 survived |
| `git diff --check`; files under 1,500 lines; no comments or floating point | PASS |

Review: financial, tenant and public contract, pending.

## Step 2 review outcome

The independent financial, tenant and public-contract review of `3491122b` returned **APPROVE WITH CONDITIONS**. Root applied P1.

**P1.** `duplicate` in `modules/marketplace/statement.go` now skips the statements of another transaction once its void is approved (`st != own && st.voided()`). A replacement transaction with the same provider lines therefore seals without `duplicate_source`. A voided transaction's own months still count against each other. A duplicate of a live transaction is still held. P13 claims remain the guard across captures.
- The test is `TestAVoidedTransactionDoesNotHoldItsReplacement` in `version_test.go`.
- Mutants on the new condition (`false`, `st.voided()`, `st != own`): 3 of 3 killed.

**Decisions accepted.**

1. Version 1 is derived from the write-once transaction. Proposals follow the rules recorded in Step 2: numbered without gap, one pending at a time, a `First` no earlier than the version in force, two-person approval.
2. Identity fields are not version members (R9). Each version is checked with the transaction form rules.
3. `WithdrawVersion` and `WithdrawVoid` are author-only and single-person.
4. Only an approved void blocks writes. A repeat of an existing revision is still answered, sealing stays allowed and reads keep working. `Limits.Revisions` now also bounds the versions of each transaction: one limit shared per transaction for statement revisions, settlement revisions and versions.

**Scope deviation accepted.** `statement.go`, `settlement.go` and `policy.go` each gained one `st.voided()` condition, which the void acceptance needs. P1 adds one condition to `statement.go`.

**Conditions for later steps.**

| No. | Step | Condition |
| --- | --- | --- |
| C1 | 6b | Charge, statement and policy month bounds and the snapshot use `applyVersion(st.t, inForce(month))`; collector and channel changes reach the `collected_elsewhere` and `seller_transaction` holds; a renewal extends the statement range |
| C2 | 6b | The snapshot holds `transaction_voided` first; `ComputeCharge` and the v2 rounding on a voided transaction hold or are refused |
| C3 | 4b | Settlement reversals and new revisions of a voided transaction's existing settlements stay recordable (R5: provider facts); `settlement.go:90` is relaxed in 4b |
| C4 | 6a, 10 | `contract_unchecked` is resolved through the contracts port, so `contract_not_active` can hold |
| Void guard | 6c | The ledger guard sits in `ApproveVoid` before the state becomes `approved` and is judged at approval; it works with the credit-only correction |

After P1, these all pass: `gofmt -l`, `go vet`, linux/386 `go vet`, `go test -race -p 1 -count=1 ./modules/marketplace` and `git diff --check`.

## Step 3

Branch `feat/HYB-213-step3` from main `57939490`, on macOS (MacBook Pro). Scope: events, credit lines, statement v2 and `Tasks` (design 4.3), P3 and P7.

**Files.**
- In the step 3 list: `modules/marketplace/{types.go, statement.go, charge.go, digest.go}`, new `event.go` and `tasks.go`, new test `event_test.go`, `property_test.go`, and this record. `helpers_test.go` needed no change.
- **Scope exceptions.**
  - `quanta.go` (4 lines): `RoundCharge` holds `negative_total` when the rounded total is below zero (`quanta.go:115`). Toward-zero rounding can turn a non-negative exact total negative (charges 0.009 + 0.009, credit 0.01: exact 0.008, rounded −0.01), so C3 cannot be met in `charge.go` alone.
  - `registry.go` (1 line): `stored` gains `events`.
  - `agreement.go` (8 lines): credit lines reduce kind sums (`agreement.go:79`), and P7 omits the total of a (role, currency) group that has a missing or unsealed member (`agreement.go:92`).

**Decisions.**

- **Credit lines.** `Line.Credit` marks a credit. `Charged` stays a positive magnitude, and a zero credit is refused `ErrInvalid` (`statement.go:29`). `Seal` judges recognitions against the signed charged total (`statement.go:174`).
- **Statement v2.** The `marketplace_statement_v2` label and a per-line `charge`/`credit` marker are printed only when a line is a credit (`digest.go:45-61`). Without credits the bytes are the v1 bytes, and the `TestDigests` pin is unchanged. The v2 digest is pinned, and flipping the marker on any line changes it (`event_test.go:84`).
- **Credit charge (P3).** A credit line is computed exactly as a charge line, with the same discountability and the same policy rate and quantum, and then negated (`charge.go:137-140`). The view shows signed `Charged`, `Discount` and `Amount`, so `Exact = Charged − Discount` holds on both signs. No new `ChargeLine` member is needed: the sign carries the credit, and the statement hash in the charge digest carries the marker. The v1 charge label is kept. The `cost.Less(total)` self-check applies only when no line is a credit (review P3.1).
- **`negative_total` (C3).** A v1 charge whose exact total is below zero holds `negative_total` with no lines, recognitions or totals (`charge.go:152`, `charge.go:167`). `RoundCharge` keeps that hold, and it also holds when only the rounded total is negative (`quanta.go:115`). `ViewForCustomer` and `ConversionLines` therefore refuse both cases `ErrRejected`. A zero total is not held. Because a v1 hold comes first, a negative month in a currency without a quantum shows `negative_total`, not `currency_quantum_unknown`. The 6b snapshot lists every hold.
- **Events** (`event.go:111`). An event is written once per ID within its transaction. A repeat returns the stored event and a different fact is `ErrConflict`.
  - Form: `Amount`, `Currency` and `Due` are allowed only on the kinds that use them. A refund and an instalment need `Amount > 0` in the transaction currency, otherwise `ErrInvalid`.
  - Bounds: the month must lie in the term of the latest version, and `Due` must not be after its end. An instalment's `Due` must not be before the start.
  - After an approved void, new events are refused `ErrRejected`; repeats are still answered.
  - Events per transaction are bounded by `Limits.Lines`, so `Limits` gains no member.
- **Refunds** (`event.go:80`).
  - The original is the (month, source) line of a named revision. A missing statement, revision or line, or another workspace, is `ErrNotFound`. A revision that is not sealed, or a credit line as original, is `ErrRejected`.
  - Σ refunds per (`Original.Month`, `Original.Source`) across revisions must be ≤ the named line's `Charged`, otherwise `ErrRejected` (`refund_exceeds_charge`).
  - The refund `Source` must differ from the original source and from every other refund of the transaction, so one credit line can resolve only one refund.
- **Resolution** (`tasks.go:38-78`).
  - `refund`: the highest revision of `Original.Month` is sealed and has a credit line with the event source, equal amount, and the original's kind and discount state. A credit in the event month does not count. A newer unsealed or credit-less revision reopens the task.
  - `renewal`: an approved version newer than the one in force at recording, with a later term end.
  - `end`: `inForce(Month).TermEnd ≤ Month`. A later renewal reopens it.
  - `excess`: the highest sealed revision of the month has a non-credit line of kind `other` with the source (R10).
  - `instalment`: the due month's highest revision is sealed.
  - Resolving records read `statement:<month>:<revision>` or `version:<n>`.
- **`Tasks`** (`tasks.go:90`). Tasks are derived reads, sorted by transaction and event, with a filter on transaction, kind and state. The due month is `Original.Month` for a refund, `Due` for a renewal or instalment, and the month otherwise. A filter on another workspace's or a missing transaction is `ErrNotFound`. An unknown workspace and an empty one both answer an empty list. Tasks carry no amounts. The `rebill` kind comes with the ledger in step 6c.
- **`EventHolds`** (`event.go:178`) returns `refund_unapplied` for `Original.Month` while any refund naming that month is unresolved. It is for the step 6b snapshot.
- **P7.** Held charges, including `negative_total`, carry no lines or totals. `AgreementCharges` omits the total of any group with a missing or unsealed member and keeps `Complete: false`. Per-entry sums of sealed members stay. `refund_unapplied` is a snapshot hold (6b) and does not taint the provider-statement aggregate.
- **Step 1 C3.** Credit lines pass through `RoundCharge`. Negative P2 (`|Amount| ≤ |Exact|`, `|Exact − Amount| < q`, residue sign) is asserted on real credit charges. `negative_total` is held before any customer use or conversion.
- **Step 2 conditions.** None is addressed to step 3. The version and void pins and tests pass unchanged.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| v1 pins (`TestDigests`), v2 charge pin (`TestTheV2DigestIsPinned`), version pin unchanged | PASS |
| Statement v2 and event digests pinned; every new member changes its digest (`event_test.go:84`, `event_test.go:580`) | PASS |
| Acceptance: a refund without a credit stays open, a sealed credit resolves it (`event_test.go:348`); P3 nets to 0 (`event_test.go:124`, property) | PASS |
| Acceptance: renewal, end, excess and instalment resolve by their record (`event_test.go:406`, `event_test.go:607`) | PASS |
| Acceptance: `statement_v1` digests unchanged without credits (`TestDigests`, `event_test.go:84`) | PASS |
| 1,500 random charges with credit lines and full-refund twins in five currencies against a `big.Rat` reference: P1 by sign, P3 twin nets to 0, exact totals, `negative_total` on exact and rounded totals, P2 by sign, combined bound, customer total (`property_test.go:480`) | PASS |
| 200 random refund histories against a reference cap model, with task and `refund_unapplied` states after random credit application (`property_test.go:628`) | PASS |
| Tenant: every new call on another or an unknown workspace answers `ErrNotFound`, and `Tasks` without a transaction answers an empty list (`event_test.go:480`) | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | First run: 117 mutants, 107 killed, 10 survived. Two were redundant code and were removed: the kind check in `EventHolds` and the clearing of `ExactTotal` and `Residue` in `negative`. Seven were killed by new tests: an unknown kind with no amount, an instalment without a currency, a non-refund event sharing a source, the same source in two months, excess on a software line, an instalment due after its month, and a negative month with a recognition. Final: 116 mutants, 115 killed. One survivor, `inForce(Month)` changed to `inForce("9999-12")` in the `end` rule, is equivalent: a version starting after the event month must start no later than the previous term end, so both choices give the same answer |
| `git diff --check`; files under 1,500 lines; no comments or floating point | PASS |

Review: financial and public contract, pending.

## Step 3 review outcome

The independent financial and public-contract review of `692ca3d8` returned **CHANGES REQUIRED**. Root applied C1, C2 and P3 in an amended commit.

**C1. A credit line must match a refund.** `Seal` adds the hold `credit_unmatched` (`modules/marketplace/statement.go:182`, `statement.go:192`) unless a refund event of the transaction matches every credit line. The predicate is `creditMatches` (`tasks.go:40`), which `refundApplied` also uses. It requires all of these:
- the same source;
- `Original.Month` equal to the statement month;
- an equal amount;
- the original line's kind and discount state.

The check `Kind == refund` was left out because only a refund carries `Original.Month`. Tests in `event_test.go:673` each give `credit_unmatched`:
- a credit with no refund;
- a credit sharing its source with an `excess` event only;
- a credit larger and one smaller than its refund;
- another kind;
- another discount state;
- a credit in another month than the refund's original.

A matching credit seals.

**C2. The refund cap uses the current revision.** `Original.Revision` must be the highest revision of `Original.Month`, and sealed (`event.go:90`); otherwise the refund is refused `ErrRejected`. Test `event_test.go:710`, with revision 1 at 100 and revision 2 at 50:
- citing revision 1 is rejected, before and after revision 2 is sealed;
- citing revision 2 while it is unsealed is rejected;
- 60 citing revision 2 is rejected;
- 50 citing revision 2 is accepted.

Consequence: a refund must be recorded before the revision that carries its credit is written. A revision that is held `credit_unmatched` blocks new refunds for its month until a sealed revision follows it.

**P3.**
1. **Self-check kept.** `cost.Less(total)` stays when no line is a credit (`charge.go:159`). It cannot be reached, and its mutant survives as expected.
2. **Discount per pair.** C1 matches kind and discount state, so under one policy a credit gets the same discountability and rate as its original: a full refund has the same discount, and a partial refund a proportional one (P3, property test). Seal has no policy. **Residual for 6b:** the snapshot checks that the policy version which charges the credit month is the one that charged the original line's issued month.
3. **`Tasks` is paged.** At most `Limits.Lines` rows are returned, after the cursor `AfterTransaction`/`AfterEvent` (`tasks.go:122-130`). `AfterEvent` needs `AfterTransaction`. One transaction's tasks always fit one page, because events per transaction are bounded by `Limits.Lines`. Test `event_test.go:739`.

**Decisions 1 to 8 accepted** (Step 3 decision list): credit representation and the v1 charge label; the self-check (now kept for charge-only statements); `negative_total` on exact and rounded totals ahead of `currency_quantum_unknown`; event storage and bounds; refund strictness (now with C2); resolution rules; `EventHolds` and `Events`; P7 per group.

**Rounding note.** Toward-zero rounding can make a non-negative exact total negative, so `RoundCharge` holds `negative_total` on its own. A partial credit is under-credited by less than `q` (Q6 open).

**Tenant note.** Every new call, including the paged `Tasks`, answers another workspace's record exactly as a missing one.

**Test changes.** Credit fixtures now seal revision 1 with the original lines, record the refunds, then seal revision 2 with the credits (`refundedStatement`, `event_test.go:24`). The credit property test generates three cases with a reference model, and its floors are all met:
- an original kept with no credit;
- an original kept with a full or partial credit;
- an original dropped and fully credited, which gives negative and rounded-negative months.

**Verification after the corrections.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| Mutants on the new checks (`-timeout 30s -p 1`) | 25 mutants, 24 killed. Each part of the C1 predicate, the hold, the loop, C2, the cap and the `Tasks` paging guards was mutated. The survivor is the unreachable `cost.Less(total)` self-check kept under P3.1 |
| Re-run of the step 3 credit, rounding, `negative_total`, P7 and resolution mutants against the rewritten tests | 26 mutants, 26 killed |
| `git diff --check`; files under 1,500 lines; no comments or floating point | PASS |

## Step 3 root acceptance

Root verified C1 (`credit_unmatched` at `Seal` through `creditMatches`) and C2 (a refund cites the highest sealed revision of its original month) against the reviewer's exact corrections, and accepted P3. Root accepts the ordering consequence of C2: a refund is recorded before the revision carrying its credit, and a month whose latest revision is held `credit_unmatched` takes no new refund until a later sealed revision follows; this is conservative and is listed for the step 11b operator copy.

## Step 4a

Branch `feat/HYB-213-step4a` from main `81276454`, on macOS (MacBook Pro). Scope: fee schedules and expected fees (design 4.4), P10. No earlier review condition is addressed to 4a.

**Files.**
- In the step 4a list: `modules/marketplace/{types.go, digest.go}`, new `fee.go`, new test `fee_test.go`, `property_test.go`, and this record.
- **Scope exception.** `registry.go` (1 line): `space` gains `fees`. Fee schedules are per workspace and not per transaction, as policies are.

**Decisions.**

- **Schedules.** `ProposeFee` and `ApproveFee` are two-person, with self-approval refused `ErrRejected` (`fee.go:140`). A schedule is identified by ID and version within the workspace. A repeat returns the stored state; another fact or another author is `ErrConflict`.
  - Form (`fee.go:71`): `Agreement`, `Product` and `Region` are `*` or an identifier. `Provider` and `Channel` are concrete. `0 ≤ Rate < 1` with at most 8 decimals. `Fixed ≥ 0` is kept as given, and is not checked against the currency quantum.
  - The schedule count per workspace is bounded by `Limits.Policies`, so `Limits` gains no member.
- **Overlap at approval** (`fee.go:144-157`), as policy overlap:
  - an approved schedule with the same selector (provider, agreement, product, channel, region, currency) and overlapping months is refused `ErrRejected`;
  - the same ID with a later `First` supersedes the earlier version instead, whose `EffectiveLast` becomes the month before.
  - Two schedules of equal specificity but different selectors can never both match one transaction, so the identical selector is the exact conflict.
- **Match** (`fee.go:185`). The transaction version in force for the month supplies channel and region; provider, agreement and product come from the transaction.
  - An empty region matches only `*`.
  - A month before the term start matches nothing.
  - Among the approved schedules that match on currency and month (within `EffectiveLast`), specificity ranks agreement 4, product 2, region 1 (`fee.go:173`). The order is therefore agreement, then product, then region.
  - **Currency is part of the match.** A settlement in another currency than the schedule gets `fee_schedule_missing` rather than an error.
- **Expected fee (P10)** (`fee.go:204`). `towardZero(Gross × Rate, q) + Fixed`, where `q` is the registry's currency quantum. The sign is symmetric: a negative gross (the 4b reversal) gives `towardZero(Gross × Rate, q) − Fixed`, the exact negation. A currency without a quantum gives the finding `currency_quantum_unknown` and no expected amount.
- **Reads.**
  - `ExpectedFee(workspace, transaction, month, currency, gross)` (`fee.go:253`) takes a signed gross.
  - `CheckFee(workspace, transaction, settlement, month)` (`fee.go:267`) judges the highest settlement revision. It gives `fee_schedule_missing`, or `fee_differs` with the expected and reported amounts (`fee.go:288`).
  - The findings are on this read only: the settlement judgement, its digest and every charge are unchanged (`fee_test.go:67`, `fee_test.go:419`).
  - **The month is an argument**, because a v1 settlement records none. **Condition for 4b:** settlement v2 binds its month, and `CheckFee` takes it from the revision.
- **Label.** `marketplace_fee_v1` prints the workspace, every schedule field and the author (`digest.go:148`). No existing print changed.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| v1, v2, version and event pins unchanged; fee digest pinned and every field, the workspace and the author change it (`fee_test.go:386`) | PASS |
| Acceptance: gross 800 at 3% gives 24; a reported 25 gives `fee_differs` (`fee_test.go:67`) | PASS |
| Acceptance: the most specific schedule wins, with region from the version in force and channel changes (`fee_test.go:201`); equal-specificity overlap refused at approval, with supersession (`fee_test.go:295`); self-approval refused (`fee_test.go:111`) | PASS |
| Both signs: 800, −800, 10.009, −10.009, 0 and 0.3 at 3.3% + 0.5 (`fee_test.go:87`) | PASS |
| 1,000 random schedule histories against a reference model of approval, supersession and specificity. In each, 12 months with a signed random gross are compared with a `big.Rat` expected fee, with bound `|expected − (G·r ± Fixed)| < q`, and P10 `fee_differs` iff reported ≠ expected on a recorded settlement (`property_test.go:746`) | PASS |
| Tenant: another or an unknown workspace answers `ErrNotFound` exactly as a missing record; another workspace's schedule never matches (`fee_test.go:342`) | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | First run: 75 mutants, 69 killed, 6 survived. Four were killed by new or corrected tests: month forms that the order check had masked, an effective-last gap after supersession, and a month before the term (the fallback to version 1 was replaced by no match). Final: 75 mutants, 73 killed. Two survivors are equivalent. (1) `>` changed to `>=` in the specificity choice: two matching schedules never tie. (2) The byte-length guard in `signedAmount`: the profile refuses a longer number in any case, and a 65-byte input is tested |
| `git diff --check`; files under 1,500 lines; no comments or floating point | PASS |

Review: financial and public contract, pending.

## Step 4a review outcome

Independent financial and public-contract review of bfc17882: APPROVE WITH CONDITIONS, no blocking finding. Decisions 1 to 8 accepted; equal specificity implies identical concrete fields, so overlap refusal on identical selectors is complete and `feeFor` has no tie; a zero gross yields `Fixed`, as intended. Tenant scoping, two-person approval and idempotency verified. Root folds the two optional items into step 4b.

| Condition | Step | Requirement |
| --- | --- | --- |
| F1 | 4b | `CheckFee` takes the month from settlement v2 and judges the highest sealed settlement revision, not the last revision in any state (`fee.go:281`) |
| F2 | 4b | `ProposeFee` refuses a `Fixed` finer than the currency quantum when the quantum is known |
| F3 | 4b | A superseding fee version whose `Last` is earlier than the superseded version's is refused, so supersession leaves no gap |
| F4 | when findings are recorded or exposed | Pin the schedule digest and its effective window (`EffectiveLast` is outside `feeDigest`); a later version must not silently change findings already recorded |
| F5 | server reads | `marketplace_fee_v1`, `fee_schedule_missing` and `fee_differs` appear in the read contract |

## Step 4b

Branch `feat/HYB-213-step4b` from main `4e168b8a`, on macOS (MacBook Pro). Scope: settlement v2 with signed net, reversals and negative-net states (design 4.5, first part), P4 and P5. Folded conditions: step 2 C3 and step 4a F1 to F3.

**Files.**
- In the step 4b list: `modules/marketplace/{types.go, settlement.go, digest.go}`, new test `settlement_test.go`, `property_test.go`, and this record.
- **Scope exceptions.**
  - `registry.go` (1 line): `settlement` gains `remits`.
  - `fee.go` and `fee_test.go`: the 4a conditions F1 to F3.
  - Two test lines that encoded behaviour this step changes:
    - `refusal_test.go`: the "net" form variant is now a malformed number, because a negative net is a valid form;
    - `version_test.go`: a new revision of an existing settlement after a void is now expected to succeed (C3).

**Decisions.**

- **Forms** (`settlement.go:26`).
  - `Kind` is empty (v1), `settlement` or `reversal`. `Month` is empty or a month. `Reverses` is set if and only if the kind is `reversal`.
  - For a settlement, gross, fee, refund, tax and hold are ≥ 0 and the net is signed. For a reversal, every figure is signed. `Received` stays ≥ 0.
- **Signed net (P5).** `net_not_preserved` is unchanged and checked with the signed net. A paid revision with net < 0 is refused `ErrRejected` (`settlement.go:160`). `Received` still needs `paid` and `consistent`, so a negative net is never received. A zero net may be paid.
- **Reversals** (`settlement.go:93`).
  - A reversal is its own settlement ID within the transaction. Missing target → `ErrNotFound`.
  - The target must be the highest revision of a non-reversal settlement, otherwise `ErrRejected`. At most one settlement may reverse a given (settlement, revision), also `ErrRejected`.
  - Every figure must be the exact negation of the target's, otherwise `ErrInvalid` (`reversal_mismatch`).
  - Later revisions of a settlement keep its `Reverses` (`settlement.go:165`), so a settlement never turns into a reversal or back.
  - A reversal of a negative-net settlement has a positive net and may be paid.
- **Negative-net states.** `SettlementView.Disposition` is empty for net ≥ 0. For net < 0 it is `open`, or `remitted` once a remittance of that revision is approved.
  - `Remit` and `ApproveRemit` (`settlement.go:228`, `:255`) are two-person, with an evidence digest. They need the highest revision, judged `consistent`, with net < 0. One remittance per revision.
  - A newer revision reopens the disposition, and the approval of a superseded revision is refused.
  - `offset` (clawback) belongs to step 5.
- **Label** (`digest.go:71`). `marketplace_settlement_v2` applies when `Kind`, `Month` or `Reverses` is set or the net is negative. It appends kind, month and target. Otherwise the v1 bytes are unchanged and the `TestDigests` pin passes.
- **C3 (step 2).** After an approved void, a new non-reversal settlement ID is refused. New revisions of existing settlements, and reversals, stay recordable (`settlement.go:157`).
- **F1 (4a).** `CheckFee(workspace, transaction, settlement)` takes the month from the revision. It refuses `ErrRejected` unless the highest revision is judged `consistent` and carries a month (`fee.go:289`). Settlements have no sealed state, so `consistent` stands in for "sealed": an earlier consistent revision under a held highest one is not used, as for statements. A reversal gets a negative expected fee.
- **F2 (4a).** `Fixed` with more decimals than the known currency quantum is `ErrInvalid` (`fee.go:86`). A currency without a quantum keeps any `Fixed`.
- **F3 (4a).** A superseding version whose `Last` is earlier than the superseded version's effective last is refused (`fee.go:154`).
- **P4.** No settlement path reads or writes a charge. A charge computed before and after settlements, a reversal, a paid revision and a remittance is identical (`settlement_test.go:354`).

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| v1 settlement pin (`TestDigests`) unchanged; v2 pinned; kind, month, target, target revision and a negative net each change it (`settlement_test.go:49`) | PASS |
| Acceptance: a negative net cannot be paid (`settlement_test.go:86`); reversal figures must negate the original, each figure tested (`settlement_test.go:148`); P4 (`settlement_test.go:354`) | PASS |
| C3 (`settlement_test.go:230`, `version_test.go`), F1 and F2 (`settlement_test.go:379`), F3 (`fee_test.go` overlap test) | PASS |
| 400 random settlements and reversals against a reference (`property_test.go:878`). Checked: judgement, received, label and full v1 or v2 print, disposition, a refused negative paid net, `reversal_mismatch` on each perturbed figure, and P5 zero sums of reversal plus original. The fee property now also models F3 | PASS |
| Tenant: another or an unknown workspace answers `ErrNotFound` for `Remit` and `ApproveRemit`, as a missing record | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | First run: 55 mutants, 50 killed, 5 survived. Three were redundant checks, now removed: the kind comparison across revisions and `kindOf` (the `Reverses` equality implies it), and the `Kind == reversal` test in the uniqueness scan (only reversals carry `Reverses`). Two were killed by new tests: a reversal of a superseded revision, and a remittance of a superseded revision. Final: 53 mutants, 53 killed |
| `git diff --check`; files under 1,500 lines; no comments or floating point | PASS |

Review: financial and public contract, pending.

## Step 4b review outcome

The independent financial and public-contract review of `ab2aee3d` returned **CHANGES REQUIRED**. Root accepted decisions 1 (F1 interpretation), 4 (error kinds) and 5 (sign rules). Decision 2 (remittance in 4b with `Disposition`) was accepted together with C3. The implementer applied C1–C3 and P3 in an amended commit.

**C1. A reversed settlement is final.** A new revision of a settlement is refused `ErrRejected` once any settlement's facts carry `Reverses.Settlement` equal to its ID (`modules/marketplace/settlement.go:144`, `settlement.go:202`). Test `settlement_test.go:201`: after `r1` reverses `s1` revision 1, revising `s1` is refused. The same holds for a settlement reversed at its second revision (`settlement_test.go:231`).

**C2. One reversal per settlement.** The uniqueness scan compares `Reverses.Settlement`, not the whole reference (`settlement.go:107`). Test `settlement_test.go:207`: a second reversal of `s1` is refused. A reversal of `s1` at another revision answers `ErrNotFound`, because C1 keeps `s1` at one revision. With C1 in place, every other reversal of one settlement cites the same revision, so a mutant restoring the whole-reference comparison survives as equivalent. The check is kept as a guard.

**C3. A remitted settlement keeps its figures** (root decision, option a). After an approved remittance, a revision that changes any of gross, fee, refund, tax, hold or net is refused `ErrRejected` (`settlement.go:125`, `settlement.go:205`). Corrections go through a reversal and a new settlement.
- `disposition` stays `remitted` for the approved revision and every later revision (`settlement.go:155`). An earlier revision than the remitted one stays `open`.
- `Remit` is refused once a remittance of the settlement is approved (`settlement.go:285`), so one settlement is remitted at most once.
- A remittance of a superseded revision stays refused.

Tests in `settlement_test.go:265`:
- revision 2 with net −12 after an approved remittance at net −10 is refused (`settlement_test.go:346`), and so is each single changed figure;
- a figure-preserving revision (a new report) is recorded and stays `remitted` (`settlement_test.go:363`);
- a second remittance at that revision is refused (`settlement_test.go:366`).

Void note: the C1 freeze also stops the reversed settlements of a voided transaction from drifting, because the reversed original can no longer be revised.

**P3. One form for the settlement kind.** `settlementForm` turns an explicit `Kind: "settlement"` into `""` (`settlement.go:47`), so the same facts never have two digests. Tests:
- `settlement_test.go:67`: an explicit kind repeats the empty-kind revision with the same digest, and a non-negative net keeps the v1 label;
- the random property repeats each recorded revision with an empty kind and expects the same digest (`property_test.go:946`).

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| Hand mutation pass on the new checks (`-timeout 30s -p 1`) | First run: 12 mutants, 10 killed, 2 survived. Survivor 1 was the net-only figure comparison; it was killed by a new net-only test. Survivor 2 was the C2 whole-reference comparison, which is equivalent under C1. Two redundant conditions were removed: the earliest-number choice in `remittedAt` (only one approval can exist) and the `other != id` test in `reversed` (a settlement cannot reverse itself). Final: 12 mutants, 11 killed, 1 equivalent |
| `git diff --check`; files under 1,500 lines | PASS |

**A reversed settlement is not remitted** (root decision). A reversed settlement owes nothing, so a remittance would pay twice. `Remit` (`settlement.go:285`) and `ApproveRemit` (`settlement.go:310`) refuse `ErrRejected` once the settlement has been reversed. Root also accepted the rule that a settlement has at most one approved remittance. Tests in `settlement_test.go:398` and `settlement_test.go:404`:
- revision 1 has net −100 and is reversed, then a remittance is refused;
- a reversal recorded between `Remit` and `ApproveRemit` makes the approval refused, and the pending remittance still repeats.

Both checks were mutated and both mutants were killed.

## Step 4b root acceptance

Root verified C1 (a reversed settlement takes no new revision), C2 (one reversal per settlement), C3 option (a) (no figure change after an approved remit) and P3 (explicit `settlement` kind canonicalised) against the reviewer's corrections. The two rules root added beyond the review only add refusals and cannot create or move money: one approved remit per settlement, and no remit or remit approval for a reversed settlement. They are pinned by tests and killed mutants, so no further review round is run for them.

## Step 5

Step 5 adds payouts, clawbacks (`offset`), membership checks and the settlement reconciliation read (design 4.5, R14, P6). It also folds in the clawback disposition deferred from step 4b. No other review condition is addressed to step 5.

**Decisions.**

1. **Payout record** (`modules/marketplace/payout.go:156`). `RecordPayout` is single-person and records a provider fact (design section 5).
   - Form (`payout.go:62`):
     - `Amount` and every entry amount are canonical and ≥ 0; a clawback entry carries the owed amount, the negated net;
     - `Date` is `YYYY-MM-DD`;
     - at least one member;
     - no settlement twice in one payout, across members and clawbacks;
     - entries are sorted, so the order does not change the digest.
   - A repeat with the same digest is answered; any other change under the same ID is `ErrConflict`.
   - Limits reuse the existing fields: payouts per workspace ≤ `Limits.Policies`, entries per payout ≤ `Limits.Lines`, otherwise `ErrLimit`.
2. **Entry checks** (`payout.go:92`). All entries are checked before anything is stored, so a refused payout claims nothing.
   - `ErrNotFound`: a missing or other-workspace transaction, settlement or revision.
   - `ErrInvalid` (design 4.5):
     - another currency;
     - a member net ≤ 0 or an amount other than its net;
     - a clawback net ≥ 0 or an amount other than its negated net.
   - `ErrRejected`:
     - another provider;
     - a revision that is not the settlement's highest;
     - a member whose revision does not name this payout ID. Only `paid` revisions carry a payout ID, so this also requires `paid`; a separate state check was an equivalent mutant and was removed.
3. **One payout per settlement** (`payout_member_reused`, refused `ErrRejected`). This holds across revisions, not only per revision, so a corrected settlement cannot be paid twice. A corrected amount goes through a reversal and a new settlement, as with C3 in step 4b.
4. **`payout_differs` is a finding, not a refusal.** The payout is stored `held` with `Expected` = Σ members − Σ clawbacks.
   - Its members show `payout_differs` and are not received.
   - Its clawbacks show `payout_differs` and stay `open`, not `offset`.
   - Its claims still count: the revisions cannot join another payout and cannot be remitted.
5. **Received** (`settlement.go:172`, `payout.go:242`). `Received` = `paid` and `consistent` and no finding. `SettlementView.Findings` is computed at read time:
   - `payout_unrecorded`: no payout record with that ID;
   - `payout_member_missing`: the record omits this revision, or a newer revision was recorded after the payout named an earlier one;
   - `payout_differs`: the payout is held.

   This changes the result for v1 callers: a paid settlement without a payout record is no longer received. Digests are unchanged. A paid settlement with a zero net can never be a member (net > 0), so it is never received.
6. **`payout_reused`** stays for settlements without payout records (`settlement.go:232`).
   - It is not judged when a record with that payout ID already exists. A settlement the record omits then shows `payout_member_missing` instead.
   - When a record names a revision that was held only for `payout_reused`, that reason is removed and the revision becomes `consistent` (`payout.go:143`). Other reasons stay. This is the only change to a stored judgement.
7. **Offset is a closing disposition.** It follows the 4b rules:
   - A clawback needs the highest revision, judged `consistent`, with net < 0.
   - It is refused for a settlement that has been reversed, has an approved remittance, or already has a clawback, at any revision.
   - `Remit` and `ApproveRemit` are refused once a clawback exists (`settlement.go:295`, `settlement.go:320`); a pending remittance can no longer be approved.
   - `closedAt` (`payout.go:261`) extends the 4b figure freeze to an offset (`settlement.go:214`). The disposition stays `offset` for the clawed revision and later ones (`settlement.go:159`). An earlier revision stays `open`.
   - A reversal of an offset settlement stays allowed. It makes the original final (4b C1), and its positive net can be paid back as a member.
8. **Reconciliation read** (`settlement.go:342`, R14). `ReconcileSettlement(workspace, transaction, settlement)` reads the highest settlement revision.
   - `ErrRejected` unless the transaction is a reseller's, the revision is not a reversal, and it carries a month.
   - The month's statement must exist with a sealed highest revision. Otherwise the result has `Complete: false` and no totals (P7).
   - `Charges` is the signed sum of charged amounts, with credit lines subtracted; `Difference` = gross − charges.
   - A non-zero difference gives `gross_differs_from_charges`. The finding is returned only; nothing is stored and no charge is touched.
9. **Labels.** `marketplace_payout_v1` (`digest.go:87`) prints workspace, ID, provider, currency, date, amount, the counted members and clawbacks (transaction, settlement, revision, amount) and the evidence. Settlement v1 and v2 bytes are unchanged.

**Scope deviation.** Besides the allowed files:
- `registry.go` gained the `payouts` map on a workspace and the `member` and `offset` claims on a settlement. They have to live with the existing structs.
- `example_test.go`, `gaps_test.go`, `refusal_test.go`, `rules_test.go` and `settlement_test.go` have nine assertions changed from "received" to "not received with `payout_unrecorded`". This follows decision 5.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace), `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| Acceptance: 776 + 300 − 50 = 1,026 with digest pin; amounts 1,025, 1,027, 1,026.0001, 1,076 and 0 give `payout_differs` (`payout_test.go:54`) | PASS |
| Acceptance: a revision in a second payout is refused, across revisions too; a paid settlement without a record shows `payout_unrecorded`; a newer revision after membership shows `payout_member_missing` (`payout_test.go:162`) | PASS |
| Acceptance: the reconciliation read reports `gross_differs_from_charges` on both signs, subtracts credit lines, and leaves the charge digest unchanged after reconciliation and a payout (`payout_test.go:309`) | PASS |
| Forms and refusals per entry (`payout_test.go:109`); a record explains a shared payout ID (`payout_test.go:235`); offset rules (`payout_test.go:255`); limits (`payout_test.go:384`) | PASS |
| P6: 300 random payouts against a `big.Rat` reference (`property_test.go:985`). Checked: expected amount, `payout_differs` iff the amount differs, member received and clawback offset iff consistent, and `ErrInvalid` on a perturbed member amount | PASS |
| Tenant: a payout naming another workspace's settlement, a payout in an unknown workspace and a payout read from another workspace answer `ErrNotFound`; an unknown workspace lists no payouts | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | First run: 47 mutants, 45 killed. The `paid` state check on members was equivalent and was removed. The credit sign in the reconciliation survived and was killed by a new sealed-credit test. Final: 46 mutants, 46 killed. The payout list sort mutant is killed by a three-payout order check, which depends on map order |
| `git diff --check`; files under 1,500 lines (largest `property_test.go`, 1,058); no comments or floating point | PASS |

Review: financial and public contract, pending.

## Step 5 review outcome

The independent financial and public-contract review of `7777f48a` returned **APPROVE WITH CONDITIONS**. Root accepted decisions 1 to 9 of the step 5 section and chose to apply every item now. C1 amends decision 7, C2 extends decision 3, and P3 replaces the basis of decision 8. The implementer applied them in an amended commit.

**C1. A held offset has an exit.** `offsetFinal` (`modules/marketplace/payout.go:270`) is true only for an offset whose payout is not held.
- `Remit` (`settlement.go:295`) and `ApproveRemit` (`settlement.go:320`) are refused only for such a final offset.
- When the offset's payout is held (`payout_differs`), a remittance may proceed. Its approval voids the held offset in the same step (`settlement.go:323`), so the disposition becomes `remitted`. After that the figures stay frozen by the remittance.
- Tests:
  - held case (`payout_test.go:104`, `payout_test.go:110`): for each differing amount, the remittance proceeds, stays `open` while pending, and becomes `remitted` with no finding once approved; a later figure change is refused;
  - not-held case: the offset test still refuses `Remit` and `ApproveRemit` after a consistent payout's clawback.

**C2. Membership freezes the figures.** `closedAt` (`payout.go:274`) also returns the member revision (`payout.go:278`). A later revision of a member settlement that changes any of the six figures is refused `ErrRejected`.
- Tests at `payout_test.go:235`: a changed fee, gross or net is refused.
- A figure-preserving revision (a new report) is recorded and shows `payout_member_missing`.

**C3. `Payouts` is bounded.** `Payouts(workspace, after)` (`payout.go:220`) returns payouts sorted by ID after the `after` cursor, at most `Limits.Lines` rows (`payout.go:239`). An empty cursor starts at the beginning; a malformed cursor is `ErrInvalid`. Test `payout_test.go:453`:
- ten payouts are paged 8 + 2 + 0, in ID order;
- a cursor naming an existing ID and one naming a missing ID both start after it.

**P3. Separate reconciliation bases** (`settlement.go:373`).
- `Charges` is the sum of non-credit charged amounts, compared with `Gross` (`GrossDifference`, `gross_differs_from_charges`, `settlement.go:390`).
- `Credits` is the sum of credit amounts as a positive magnitude, compared with `Refund` (`RefundDifference`, `refund_differs_from_credits`, `settlement.go:393`).
- Each difference is reported separately.
- Tests:
  - a month with a refund credit reconciles cleanly (`payout_test.go:405`): charges 100, credits 30, settlement gross 100 and refund 30;
  - only the refund differs, both differ, and only the gross differs;
  - a refund difference of −10 (`payout_test.go:423`).

**Condition for later steps.**

| Condition | Step | Requirement |
| --- | --- | --- |
| Received meaning | server reads (9b and later) | The read contract states that `Received` is true only when the settlement is `paid` and `consistent` and has no finding (`payout_unrecorded`, `payout_member_missing`, `payout_differs`). A paid settlement without a payout record is not received. |

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace), `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| Hand mutation pass on the new checks (`-timeout 30s -p 1`): held offset proceeds or blocks in `Remit` and `ApproveRemit`, the void, `offsetFinal`, the member freeze, cursor bounds and the page bound, credit and charge separation, both finding conditions and their signs, the refund basis | 16 mutants, 16 killed |
| `git diff --check`; files under 1,500 lines | PASS |

## Step 5 root acceptance

Root verified C1 (a held offset yields to an approved remit, which voids it), C2 (payout membership freezes the figures), C3 (`Payouts` paged after an ID cursor) and P3 (gross against non-credit charges, refund against credits) against the reviewer's corrections; C1 follows the reviewer's third option. Decisions 1 to 9 are accepted as amended by C1, C2 and P3.

## Step 6a

Step 6a adds the port interfaces, the port answers and the two-person dismissal (design 4.6). It also folds in step 2 C4: a linked contract is resolved through the contracts port, so step 6b can hold `contract_not_active`. No other review condition is addressed to step 6a.

**Decisions.**

1. **Port shapes** (`modules/marketplace/ports.go:14`).
   - `Accounts.Customer` keeps the commitment shape `(customer, ok, err)` so the server adapter can be shared with HYB-211.
   - `Reconciliation.Ready` returns the commitment `ReconcileAnswer` shape: ready, runs and purchase lines.
   - `Usage.Counted` returns `(counted, run, manifest, err)`.
   - `Contracts.StateOn(workspace, contract, day)` returns `(state, found, err)`, with the states of `modules/contracts` (`not_started`, `active`, `suspended`, `lapsed`, `ended`).
2. **`Ask`** (`ports.go:201`) reads the scope under the lock, then asks the ports outside it with the session workspace.
   - The scope (`ports.go:84`) is: provider, currency, the contract of the version in force for the month, and the distinct accounts of the month's sealed highest statement revision, sorted. A month without a sealed highest revision asks no account.
   - Per account, it asks the customer on the first and last day of the month. `Mapped` is true only when both days name the same customer; an unmapped account carries no customer. It then asks reconcile readiness and counted usage.
   - The contract is asked on the first and last day (`ports.go:175`). The result is `active` only when both days are active. Otherwise it is the first day's non-active state, or `contract_missing` when the contract is not found. An unlinked version reads `contract_unlinked` and asks no port.
   - The result `Answers` is stamped with workspace, transaction and month.
3. **Error kinds.** The six kinds stay. Two new sentinels wrap existing kinds, so the server can tell a port failure apart without a seventh kind:
   - `ErrPortUnavailable` wraps `ErrRejected`: a missing port or a port error;
   - `ErrPortAnswer` wraps `ErrInvalid`: a malformed answer, or answers that do not fit.
   - Malformed answers (`ports.go:110`, `ports.go:132`, `ports.go:175`) are:
     - a ready reconcile answer without runs;
     - a duplicate or malformed run or verdict;
     - a malformed purchase line;
     - a mapped customer that is not an identifier, or a customer without a mapping;
     - counted usage without a run and manifest, or a run or manifest without counting;
     - an unknown contract state, or a state for a contract that was not found.
4. **Answers that do not fit are refused** (`ports.go:229`). Answers used for another workspace, transaction or month are refused with `ErrPortAnswer`, and so are answers that no longer match the current scope. That covers another provider, currency or contract; a contract state inconsistent with the link; a changed account set, for example after a newer sealed revision; a ready reconcile answer without runs; and a mapping flag inconsistent with the customer. This is the acceptance "port answers with another workspace's identifiers are refused". It is also the recheck that step 6b runs when it prepares and releases snapshots.
5. **C4 (step 2).** `TermsAnswered(workspace, transaction, month, answers)` (`ports.go:248`) returns the terms read with `ContractState` taken from fitting answers. The plain `Terms` read keeps `contract_unchecked`, because it cannot ask a port under the lock. `terms.go` was split into `Terms` and `termsFor` (`terms.go:33`) for this. Step 6b holds `contract_not_active` when the answered state is neither `active` nor `contract_unlinked`.
6. **Dismissals** (`dismissal.go:58`).
   - Key: transaction, month and hold. Only `usage_overlap_unverified` is accepted (`ErrInvalid` otherwise), with an evidence digest.
   - `ApproveDismissal` is by another person; self-approval is `ErrRejected`. A repeat answers; another approver of an approved dismissal is `ErrConflict`.
   - `WithdrawDismissal` (`dismissal.go:111`) is by the author, for a pending dismissal only. A withdrawn dismissal can be replaced by a new one, numbered from 1 per key. Records per key are bounded by `Limits.Revisions`.
   - A voided transaction takes no new dismissal and no approval; a repeat is still answered.
   - Rights are rechecked at approval by the server (design 5).
   - Label `marketplace_dismissal_v1` (`dismissal.go:146`): workspace, transaction, month, hold, number, evidence and author.
7. **Not stored.** Answers are a value. Step 6b records them in the snapshot op and rechecks them at use. Step 6a stores only dismissals.

**Scope deviation.** Besides the allowed files:
- `registry.go` gained the `dismissals` map on a transaction;
- `terms.go` was split into `Terms` and `termsFor` (decision 5).

`dismissalDigest` lives in `dismissal.go`, so `digest.go` is unchanged.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace), `go build ./...` | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| `Ask` gathers every answer with the session workspace, provider, currency and both month days; sorted runs and canonical amounts; no account without a sealed highest revision; no port for an unlinked contract (`ports_test.go:94`) | PASS |
| Contract states through the port, including mid-month ends and a missing contract (`ports_test.go:144`) | PASS |
| Acceptance: malformed answers, including a ready reconcile answer without runs, give `ErrPortAnswer`; a missing or failing port gives `ErrPortUnavailable` (`ports_test.go:168`) | PASS |
| Acceptance: answers of another workspace, transaction, month, provider, currency, contract or account set are refused, also after a newer sealed revision or a contract change (`ports_test.go:279`) | PASS |
| Acceptance: only `usage_overlap_unverified` is dismissible; self-approval refused; digest pinned; tenant reads and writes answer `ErrNotFound` (`ports_test.go:339`); withdrawal, limit and void (`ports_test.go:428`) | PASS |
| 1,200 random contract-day states and customer pairs against a reference resolution (`ports_test.go:467`) | PASS |
| Hand mutation pass (`-timeout 30s -p 1`) | First run: 56 mutants, 53 killed. The survivors were the sealed-scope check, an unknown state of a contract that was not found, and a state without a linked contract; each was killed by a new test. Final: 56 mutants, 56 killed |
| `git diff --check`; files under 1,500 lines; no comments or floating point | PASS |

Review: financial, tenant and public contract, pending.

## Step 6a review outcome

The independent financial, tenant and public-contract review of `458505ff` returned **CHANGES REQUIRED**. The implementer applied D1 and D2 in an amended commit.

**D1. An approval names what it approves** (blocking).
- `ApproveDismissal(workspace, transaction, month, hold, digest, approver)` (`modules/marketplace/dismissal.go:100`) takes the digest of the dismissal being approved. A malformed digest is `ErrInvalid`. A digest other than the latest record's is `ErrConflict` (`dismissal.go:114`), checked before the idempotent repeat. A repeat with the same digest and approver is still answered.
- Test `ports_test.go:526`: E1 is proposed and withdrawn, then E2 is proposed. Approving with E1's digest is refused `ErrConflict` and nothing is approved. Approving with E2's digest succeeds, and a later call naming E1 is refused.

**D2. A dismissal is bound to the statement revision it judged** (root decision).
- The dismissal stores the sealed highest statement revision of the month (`sealedHighest`, `dismissal.go:52`; stored at `dismissal.go:94`). It is printed after the number in `marketplace_dismissal_v1` (`dismissal.go:166`). `DismissalState.Statement` shows it.
- A month without a sealed highest revision takes no dismissal (`ErrRejected`, `dismissal.go:85`).
- A dismissal of an older revision is not answered as a repeat; a new proposal for the current revision gets the next number (`dismissal.go:79`).
- Approving a dismissal of an older revision is refused `ErrRejected` (`dismissal.go:120`).
- `DismissalApplies(workspace, transaction, month, hold)` (`dismissal.go:171`) is true only while the latest dismissal is approved and its revision is still the sealed highest one.
- Test `ports_test.go:557`:
  - a pending dismissal does not apply, and an approved one does;
  - a newer unsealed revision and a newer sealed revision (`ports_test.go:586`) both end it;
  - a proposal while the highest revision is unsealed is refused, and a new proposal binds revision 2;
  - approving a pending dismissal after a newer sealed revision is refused;
  - invalid and other-workspace reads are covered.

**Conditions for step 6b.**

| No. | Condition |
| --- | --- |
| C1 | The server calls `Ask` fresh inside the command. It never accepts `Answers` from request input or a cache |
| C2 | A snapshot binds the digest of the answers it used |
| C3 | `ErrPortUnavailable` and `ErrPortAnswer` are checked before the generic error kinds and map to `dependency_unavailable`, pinned by a test |
| C4 | Authority is rechecked at approval, for dismissals and every other two-person act |
| C5 | `contract_not_active` is based only on a fresh `TermsAnswered`, never on the plain `Terms` read |

**Residual P3.** Customer mapping and contract state are sampled only on the first and last day of the month (`ports.go:105`). A change that starts and ends between those days is not seen. This matches the commitment module's sampling.

**Verification.**

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet`, linux/386 `go vet` (marketplace) | PASS |
| `go test -race -p 1 -count=1 ./modules/marketplace/...` | PASS |
| Hand mutation pass on the new checks (`-timeout 30s -p 1`): digest comparison and form, the repeat bound to the revision, the unsealed month, the stored and printed revision, the stale approval, the two `DismissalApplies` conditions, the sealed-only revision and the hold form | First run: 11 mutants, 10 killed. The sealed-only check in `sealedHighest` survived and was killed by a new test that refuses a proposal while the highest revision is unsealed. Final: 11 mutants, 11 killed |
| `git diff --check`; files under 1,500 lines | PASS |

## Step 6a root acceptance

Root verified D1 (approval names the digest it approves, `ErrConflict` otherwise) as the reviewer specified, and D2 as root decided (a dismissal binds the sealed highest statement revision; `DismissalApplies` holds only while it is still that revision). The author's D2 additions only refuse (no sealed revision, stale approval) or reopen the month for a fresh proposal bound to the newer revision, so they keep the two-person rule; no re-review. Conditions C1 to C5 bind step 6b. Per the owner's first goal of 2026-12-06, HYB-213 pauses after this step.
