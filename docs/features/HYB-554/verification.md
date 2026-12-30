---
type: VerificationRecord
title: Tax correction review and verification
description: Scope, review decisions, local evidence and remaining release dependencies for phase H.
status: draft
ticket: HYB-554
updated: 2026-12-30
---
# Tax correction review and verification

Root integrated local HYB-547 through HYB-553 changes on 1091e6a4 and fast-forwarded to bf56aab7 after a console-only change with documentation. The feature remains uncommitted on feat/HYB-554-tax-credits.

## Independent review

Claude Fable 5.2 reviewed the [design](design.md) and supplied implementation excerpts without runtime access. Design review initially failed on sign, arithmetic, reservation, case, scope and separation requirements. The bounded re-review passed revision e5ebee8c. Change review initially failed on case reuse across legacy and tagged documents and missing jurisdiction. The focused re-review of correctionstax.go c5d36886 passed conditionally on proving the original exists during recovery.

The [journal host](../../../apps/api/server/correctionshost.go) replays each request through applyRequest. Its validCorrectionDoc guard rejects a nil original before the sole insertion into the entry map. Recovered approvals and withdrawals cannot insert entries. TestCorrectionTaxCaseBoundary also reopens after withdrawal with both document orders. Failed requests reserve nothing. Withdrawal is the only persisted cancellation. The existing validRequestID guard rejects empty jurisdiction. The receipt is returned by value. Non-reissue requests reject a reversal, and replacementRule rejects a reserved target.

## Local checks

Go 1.26.2 on Darwin arm64, synthetic data only. The [phase tests](../../../apps/api/server/correctionstax_test.go) cover concurrent requests, cumulative rounding, case reuse, withdrawal, ERP proof checks, replacement and restart. A credit of 11 consumes 10 net and 1 tax from 110, leaving 90 net and 9 tax. The second component retains 110 net and 11 tax. Self and ERP fixtures exercise confirmed evidence and held sales.

The final server selection passed TestCorrection, TestInvoiceTax and TestSelfInvoice prefixes and TestSourceRules. All 14 documentation format tests and the changed link checks passed. The race detector passed the correction and tax selection and a focused rerun covering the final phase tests and affected source fixtures. Go vet passed for the server, issuance and corrections. Issuance, corrections, invoicetax and erpledger passed with TestSourceRules excluded. The issuance source rule fails on the demostate import in democheckpoint.go, reproduced from the unchanged 1091e6a4 issuance tree.

## Limits

The sample uses a synthetic cumulative half-up rule. The server rejects ERP credits without a trusted injected proof lookup. No production adapter, real account, payment or deployment was exercised. The standalone issuance registry refuses direct credits against digest-identified detail artifacts, which can also cover legacy artifacts formatted as digests. Legacy gross-only drafts retain their existing contract. Missing docs/git-policy.md and docs/artifact-layout.md still block staging and PR preparation. The committed wiki check and merge read-back remain pending.
