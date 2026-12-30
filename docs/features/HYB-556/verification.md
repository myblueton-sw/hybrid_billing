---
type: VerificationRecord
title: Invoice tax integration checks
description: Consolidated local verification and remaining release checks for HYB-546 through HYB-554.
status: draft
ticket: HYB-556
updated: 2026-12-30
---

# Invoice tax integration checks

Root on mac_mini, 2026-12-30 KST, feat/HYB-556-invoice-tax based on bf56aab7. See [scope and interfaces](design.md). Earlier records document their original revisions. Their open staging notes refer to the then missing references now reconstructed on the separate HYB-555 branch at 13027c04. Land that PR first.

## Integration evidence

- PASS for byte comparison of all 51 application and module files from the cumulative HYB-554 worktree. Each phase retains its own recorded review and limitations. See [A](../HYB-547/verification.md), [B](../HYB-548/verification.md), [C](../HYB-549/verification.md), [D](../HYB-550/verification.md), [E](../HYB-551/verification.md), [F](../HYB-552/verification.md), [G](../HYB-553/verification.md) and [H](../HYB-554/verification.md).
- Claude Fable 5.2 reviewed the integration plan, guard scope and changes independently from the supplied code. The first change review rejected mixing Delaware incorporation into the sample jurisdiction. The bounded re-review passed with US-CA-SF pinned independently and a fixed test clock. Static review did not execute the tests.
- The baseline checks identified checkpoint imports outside three module allowlists, unsynchronized wall time and stale expectations for adjustment reasons, sign-in backdating and invalid installation sessions. The last denial was reproduced on unchanged bf56aab7. The revised tests restrict the codec exception to its exact file and package, retain the authentication boundary and check VM permission masking separately. Scheduling uses the supplied tick and operation-specific deadlines. A delayed refresh may cause the next poll to start sooner after completion.

## Local verification

- PASS on Go 1.26.2 Darwin arm64 for go test -count=1 on approvals, issuance, erpledger and invoicetax with no skipped source guard. PASS for go vet on these modules and the API server.
- PASS for the focused API run covering corrections, tax, portal, issuance and the corrected server guards. PASS for the final focused race run covering the 52 [country cases](../../../apps/api/server/invoicetax_country_test.go), corrective credits, concurrent tax approval, sample ERP journey and recovery and self-issuance with and without discounts.
- PASS for 14 Python documentation tests, relative links and diff whitespace checks.

## Full API follow-up

The initial run exposed a missing fixture clock for TestConsoleCostIsolation. A later monolithic run stopped at the 40-minute timeout. The completed check uses named test groups and targeted reruns on Darwin arm64, including an isolated memory volume for temporary journals. The main branch advanced to d5d50e0a with no API changes.

- All 2,836 distinct top-level server tests have a passing result across the groups and follow-ups. Four other API packages passed. Two packages have no test files. The combined count includes opt-in checks and is not a single uninterrupted run.
- One concurrent run of TestAnApprovedChargePreviewsItsInvoiceWithoutTheERPStepAndChangesNothing reported changed recorded state. Its entire 472-test group passed on repetition. The preview also passed 12 and then 80 consecutive isolated repetitions with the original assertions. The transient cause is unresolved.
- The legacy price fixture reproduces all 11 pre-monthly-fee hashes. Only the allowed types changed in records 0, 1, 3 and 5. References changed in 2, 4, 6 and 10. Rollback of those differences reproduces the previous hashes. Restart retains the original journal bytes and approval digests and appends one settings record. The FX case checks USD 15 rated versus KRW 20,250 adjusted and no fabricated supplier margin.
- All 22 POST routes have explicit hold and step-up classifications. The hold tests cover collection, schedule and query rejection. All 35 targeted access, journal and session tests passed with the race detector, followed by a separate race pass on schedule, hold, route and pricing replay tests. Go vet passed. The 14 documentation tests passed again.
- The pinned [FOCUS sample](../../validation/reports/HB-27-focus-demo-inventory/summary.md) reproduced 5,488,359 rows. The projection, issuance roles, customer ERP mapping and tenant isolation, and portal membership tests passed. Input and generated summary stayed outside Git.
- Nineteen browser tests and four client or fixture checks passed across isolated runs. The HYB-556 API binary served synthetic state to Chromium with the HYB-557 console, using built preview for setup and the development server for the grant and decision suites. The checks include approval and rejection, issuance, ERP evidence, interruption recovery, revocation impact and replacements. The permission lists required a larger page and an expanded console grant disclosure. The tests still reject unrecognized refusals.
- Claude Fable 5.2 independently passed the bounded design and code reviews. It initially blocked the changed pricing pins until the historical replay test passed and was re-reviewed. The browser runner review passed separately. No live ERP, customer data, tax authority, deployment or owner browser acceptance was involved.
