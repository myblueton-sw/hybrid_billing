---
type: Design
title: HYB-481 step 6, the pre-issuance invoice preview without the ERP step
description: Designs a read-only GET preview of an approved charge request's invoice, derived from the approved charge and its sealed candidate through the existing current-charge, sealable, seal-label and documentBilled checks, labelled preview_not_issued, while issuance and the issuance source keep requiring the ERP final and an applied ERP result.
status: draft
ticket: HYB-481
updated: 2026-12-06
---

# HYB-481 step 6: pre-issuance invoice preview

## Facts

Read on 2026-12-06 in `/private/tmp/hyb4816` (branch `feat/HYB-481-step6`), rebased onto main `9d2e1c64`, which includes HYB-205 step 8b (`63a14475`), the hold-table fix (#857) and HYB-481 step 2a.

- The owner decided on 2026-12-06 that the pre-issuance invoice may be shown without the ERP step. Real issuance still follows the ERP final and an applied ERP result.
- The issuance source requires an approved, current ERP final, an applied ERP result and its receipt (`apps/api/server/financialissuancesource.go:36-50`). The ERP connection supplies the scale and the ERP result the tax (`financialdocument.go:155-220`, `financialissuancesource.go:73-79`).
- `currentFinancialChargeLocked` checks an approved charge request without consuming it: the single approve decision, the approver's authority, the approval policy, the evidence rebuild and `CheckCurrent` (`financialcurrent.go:10-65`). `TestCurrentFinancialChargeDoesNotConsumeOrAuthorizeConsumer` pins that it does not execute.
- `sealable` accepts v7, v8, v9 and, since HYB-205 step 8b, v10 through `billingEnvelope` (`formulacandidate.go:158`, `financialsubject.go:88`). `billingEnvelope` refuses an unusable pricing journal, a revoked or out-of-window pricing version, a mapping not in force, and any re-rating that differs from the envelope bytes. `sealedResult` returns the sealed label of a request's result (`preservationseal.go:189`).
- `candidateClaimable` projects a v10 candidate onto claim rows without reserving anything (`candidateread.go:195`). The candidate detail read shows those rows with provider cost under `view_cost`.
- `documentBilled` and `documentFXFacts` (`fxdocument.go`) give the billed lines and the 9d `fx` header and row members.
- There is no GET read of charge requests. `financial_charge.review` is a read-only command gated on `view` of `approval_review` with the field `approval_evidence` (`financialchargecommands.go:66`).

## Design

- **Route.** `GET /api/v1/financial-charges/{id}/preview`, operation `financial_charge.preview`. It needs a session and CSRF. Every query parameter is refused `invalid_request`.
- **Permission.** The preview needs both rights below. Both are checked before the request is looked up, so a refusal is `403 permission_denied` (or `503 authority_unavailable`) for an existing and a missing request alike.
  - `view_cost` on `charge_candidate` / `charge_evidence`: the candidate detail read (`candidateread.go:415`) uses the same pattern. The ERP document context (`financialdocumentcontext.go:41`) also requires `view_cost`. Line kinds, rules, products, quantities and amounts are line-level cost-bearing facts: a `passed_at_cost` amount is the provider cost (`modules/rating/rate.go:191-201`).
  - `view` on `approval_review` / `approval_evidence`: the right `financial_charge.review` requires.
- **Tenant.** The request is looked up in the session workspace only. A missing request, or one of another workspace, is `404 unsupported_command`, byte-identical.
- **Current charge.** Under the domain lock, with the session as caller, the preview runs `currentFinancialChargeLocked` with the request's recorded digest and the session user as consumer. A refusal keeps its code and adds one reason in `fields`:
  - `charge_not_current` for `prerequisite_failed`: the approval, its policy or limit, or a prerequisite inside the charge evidence check is no longer current. `currentFinancialChargeLocked` returns one code for all of these, so the reason does not tell them apart (see residuals);
  - `charge_evidence_changed` for `evidence_stale`;
  - other codes carry no reason.
- **Candidate.** `financialRecord` with the recorded candidate digest. `sealable` must hold, and `sealedResult` must return the envelope's own schema. Otherwise the answer is `evidence_stale` with `candidate_not_sealable` or `seal_missing`. A v10 whose pricing journal is unusable is refused `candidate_not_sealable`.
- **Document shape.** `documentBilled` with the approved subject gives the source currency and billed lines. Every input line must be in the source currency, there must be 1 to `financialDocumentLimit` billed charges, nothing may be excluded, and the billed charges must sum to the approved amount. A charge with a line must name a known input line. A rule-level charge (flat, discount, minimum top-up, maximum cap, basis fee) has no line; a rated or passed-at-cost charge without a line is refused. Otherwise the answer is `evidence_stale` with `document_shape`.
- **9d H1 (shared code).** `documentBilled` gains the local check: each converted line has `Total = Amount + Fee`, the line amounts sum to the group `Amounts`, the fees to `Fees`, and `Amounts + Fees` equals the group `Total`. The issuance source and the ERP document use the same function, so they become stricter in the same way.
- **9d H2 (shared code).** `documentFXFacts` adds `rate` to the `fx` header: policy, version, level, method, date, date used, quoted rate, unit, sales rate, fee, quantum and amount mode. It is added only when every line carries the same rate. The ERP document context shares the function, so it gains the same additive member.
- **Body** `hb_charge_preview_v1`:
  - `state` `preview_not_issued`, with no document number and no issuance state;
  - the request and its digest, the candidate and its digest, and the seal label;
  - parties: the issuer legal entity, the buyer legal entity, the customer, the contract and its revision, the billing profile and its revision;
  - the period with from and to, and the currency;
  - `net` (the approved amount), `tax` `not_computed`, because tax comes from the ERP result at issuance;
  - lines `{line, kind, rule, sku, service, quantity, unit, amount}`, ordered as rated; a rule-level charge has no line and no input facts; two charges that name the same line are refused `document_shape`;
  - for v10, `billing`:
    - from, to (exclusive), run, account, and the mapping binding with its version and digest;
    - the not-sold lines with their outcome, the netted lines with the line they were netted into, and the covered lines with their rule;
    - the claim projection rows `{row, rule, mode, component, instance, start, end, credit, state}`, with no cost, quantity or fingerprint, so that viewers of approvals do not see provider cost.
  - for a converted candidate, the `fx` header and per line `source_amount`, `converted_amount` and `fee`. `documentFXFacts` returns these facts in charge order (`fxdocument.go`), so several rule-level charges without a line each keep their own facts. The ERP document context rebuilds its by-line map from the same order. It still requires unique lines, so its bytes are unchanged.
  Amounts are the recorded decimal strings. The ERP scale is applied only at issuance.
- **Deterministic bytes.** The body holds no clock, request id or revision, so the same recorded state gives the same bytes.
- **Paging.** The preview answers one request. Its lines are bounded by `financialDocumentLimit` (100), so it is not paged. A list of previewable requests is left to the screens step.
- **No effects.** The preview writes no journal, approval, execution, reservation, issuance record or ERP record. The test compares the server revision, the charge request's executions and the journals before and after.
- **Issuance unchanged.** The issuance source, the ERP document and issuance keep their ERP requirements. A test shows a previewed charge still has no issuance source without an ERP final.
- **OpenAPI.** One `x-reads` entry documents the operation, right, scope, body members and refusal reasons.

## Decisions taken by the author (for review)

1. A GET under the domain write lock. The current-charge check reads the session through `s.caller` and `s.answer`, as the command path sets them. A read lock would race with them.
2. Tax is shown as `not_computed`. Tax is an ERP result today, and computing it here would be a second tax engine.
3. The approval policy and limit are checked, but not the ERP final policy. The preview precedes the ERP step.
4. H1 and H2 are done here, because the preview shares `documentBilled` and `documentFXFacts`.
5. Rule-level charges are previewed as lines. They are real charges on the invoice, so refusing them would hide amounts the customer will be billed.
6. The claim projection is shown without cost, quantity or fingerprint. The preview now requires `view_cost` as well (decision 7), but the claim facts the invoice view does not need stay out.
7. **(Review B1)** The whole preview requires `view_cost` in addition to the approval `view` right, matching the other line-level reads. A holder of `view` alone is refused before lookup.

## Residuals

- **R1.** Every preview GET takes the domain write lock (decision 1), so concurrent previews serialize with commands.
- **R2.** The preview does not go through `execute`, so it skips `sweepRoles`, the trust hold table and step-up, as `financial_charge.review` does for a read. Admission, rights and the current-charge check still run.
- **R4.** `charge_not_current` does not separate an approval that is no longer current from a prerequisite failure inside the evidence check. Separating them needs `currentFinancialChargeLocked` to return the source.

- The ERP document still requires one rated charge per input line (`documentCandidateShape`). A v10 with rule-level charges or not-sold lines previews but cannot yet go to ERP. Converging the two is left to the issuance wiring.
- A list read of previewable requests, and the screens, belong to the next HYB-481 steps.
- A non-zero FX fee through the HTTP chain remains 9d condition I3.

## Acceptance

- v7, v8 and v9 (converted) previews: lines, totals, currency, parties and the `fx` header with `rate`.
- v10: the billing period, binding and claim projection shown without cost; refused `candidate_not_sealable` with an unusable pricing journal and `charge_evidence_changed` after the pricing version is revoked.
- A replaced approval policy or a revoked limit refused with `charge_not_current`.
- A holder of `view` without `view_cost` refused `403` before lookup, the same for an existing and a missing request.
- Two converted rule-level charges each keep their own source, converted and fee amounts, and the lines add up to the `fx` header.
- Another workspace's request and a missing request: 404, byte-identical.
- Two reads give identical bytes.
- No effects, and no issuance source without an ERP final.
- H1 tamper cases refused at `documentBilled`.

## Verification

Run on 2026-12-06 in `/private/tmp/hyb4816` after the review correction pass and the rebase onto `9d2e1c64`. Each server run started after `pgrep -x server.test` was empty.

- **Tests** in `apps/api/server/financialpreview_test.go`: PASS.
  - **v7:**
    - content, and identical bytes on two reads;
    - no effects: server revision, executions, ERP finals, and the size of every file under the data directory;
    - no issuance source;
    - 404 byte-identical for missing and foreign requests;
    - query, CSRF and member refused.
  - **Permission:** a holder of the approval view without `view_cost` is refused `403 permission_denied`, byte-identical for an existing and a missing request, while the charge review read still answers.
  - **Charge not current:** a replaced approval policy and a revoked limit are refused `prerequisite_failed` `charge_not_current`.
  - **v8:** two rated lines.
  - **v9:** KRW from USD, the `fx` header with `rate`, and per-line source, converted and fee amounts.
  - **Two converted rule-level charges** (a discount and a minimum top-up, both without a line): each preview line carries its own source, converted and fee amounts, the lines sum to the `fx` header, and facts of the wrong length are refused.
  - **v10:**
    - the billing period, run, account and binding, and the not-sold, netted and covered lists;
    - claim rows inside the period with a mapped or unmapped state, and no cost, quantity or fingerprint;
    - identical bytes on two reads;
    - `candidate_not_sealable` with an unusable pricing journal, and `charge_evidence_changed` after the pricing version is revoked.
  - **H1 tamper cases:** line amount, line fee, group amounts, group fees, an unparsed fee, and a total moved between lines with every sum intact.
  - **Seal missing and document shape:** lines that do not add up, a line in another currency, another workspace, an unknown line, a rated charge without a line, and two charges on one line.
- **Changed fixture.** The 9d fee case in `fxissuance_test.go` now sets the group `Fees` its per-line fees imply. Without that, the fixture was inconsistent under H1.
- **Targeted `-race`**, run once after the last fix (`Preview|Document|Issuance|Current|FX|Fx|OpenAPI|Candidate|Claim|Hold` plus the guard set, 748 s): PASS, no data race. ERP document tests are in this set, so the ERP context bytes are unchanged by the index-keyed facts. HYB-477 is not in this set.
- **Hand mutants** (`-timeout 60s -p 1`, files restored, no `.bak` files, only intended paths changed).
  - **Review correction pass:** 4 killed.
    - `view_cost` removed from the rights check;
    - every line given the first row's fx facts;
    - the fx-facts length check removed;
    - a second charge on the same line accepted.
    - One mutant first failed to build (an unused variable) and was rewritten; no build failure is counted as killed.
  - **Earlier pass:** 22 killed, 1 equivalent.
    - access: the gate, CSRF, the query refusal, not found as stale;
    - current charge: the check skipped, the reason dropped;
    - candidate: `sealable` ignored, the seal ignored;
    - shape: the total, the workspace and the line currency ignored, an unknown line accepted, a rated charge without a line accepted;
    - content: the FX row facts dropped, the state relabelled, the v10 billing member omitted, the claim rows dropped;
    - H1 removed, the H1 line total, the H1 amounts, the H1 fees, H2 removed.
    - **Equivalent:** the candidate digest check ignored. `currentFinancialChargeLocked` → `financialEvidenceLocked` refuses any candidate whose digest differs from the recorded one first. The check stays as defence in depth.
- **Static checks:** gofmt, `go vet`, `linux/386` vet and `git diff --check`: PASS.
- **`tests/docs_format`:** FAIL on seven HYB-341 documents with non-OKF status values. This document is not among them; the failure is pre-existing and outside this change.
- **UNVERIFIED:**
  - the full server suite;
  - owner screen acceptance (no screen in this step);
  - a v10 with rule-level charges or not-sold lines through the HTTP chain (the fixture has neither; rule-level fx facts are covered at function level only).
