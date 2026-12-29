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
- The first full API run stopped at TestConsoleCostIsolation because its manually constructed server lacked a clock. A fixed clock resolved that failure in the focused run. The full rerun with go test -count=1 -timeout 40m ./apps/api/... was still running at this checkpoint. Do not infer a full pass from focused checks.
- No external ERP or live jurisdiction was tested. The UI review and local portal fixture results are tracked under HYB-557. Remote PR checks, merge and read-back are pending.
