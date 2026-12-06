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
