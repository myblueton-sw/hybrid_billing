---
type: VerificationRecord
title: ERP receipt reconciliation and recovery evidence
description: Local verification of approved ERP amounts, receipt retention, duplicate prevention and restart holds.
status: draft
ticket: HYB-553
updated: 2026-12-29
---

# ERP receipt reconciliation and recovery evidence

[HYB-553](https://linear.app/myblueton/issue/HYB-553) on mac_mini, 2026-12-29 KST. Go 1.26.2 darwin/arm64, branch feat/HYB-553-tax-result from 1091e6a4. The [design](design.md) describes the private sample host. Uncommitted local dependencies HYB-547 through HYB-552 were copied for integration. Only the G delta belongs in this PR on their reviewed base.

## Independent inspection

Claude Fable 5.2 read supplied text. Root ran the checks. Design 9d781341 failed on economic uniqueness, journal capacity, investigation authority and late evidence. Revised 815a4e25 passed the bounded review. The final text records the stricter packet bound, continued standing and provider key checks.

Initial implementation delta a5818ebe failed review on self-route source overlap and final approval after a hold. The [existing final path](../../../apps/api/server/financialfinalsubject.go) already invoked current result checks. Added explicit hold and external revision checks and negative final tests. Added raw and projected row digest and economic source matching, propagated investigation digest failure and provided a permission-checked history read. Bounded re-review passed for 7d44934a, 031328af, 06263414, 81826181 and 576534a2. A further change addresses rebinding with both altered row contents and altered contract or period.

## Executed checks

- The [result tests](../../../apps/api/server/invoicetaxresult_test.go) exercised preparation, independent approval and final issuance source with 13.64 net, 1.36 tax and 15 gross. A missing response kept the sale reserved. After a lost acknowledgment, journal reopen and exact replay returned one application receipt. Conflicting gross after completion blocked a new final request and downstream use while retaining the external document.
- A swapped tax split required an investigated higher revision and fresh independent confirmation. A late duplicate of the first receipt left the correction current. An unseen lower revision during interrupted application held the sale after reopen. Wrong currency, incorrect gross, mismatched preparation digest, cross-workspace access, receipt overflow, storage failure before intent and invalid replay were checked. The first investigation test exposed a missing evidence field in the standing check. Specifying the same field as the live result read fixed it.
- A separate sample server reopened the same journal, read retained evidence and refused duplicate preparation. This checks durable exclusion and recovery of evidence. Volatile application ownership and ledger reconstruction, power loss and live ERP callbacks remain unverified.
- PASS before the last hardening changes for 90 tests with `go test -count=1 -timeout 15m -run '^Test(FinancialERPResult|FinancialIssuanceSource|FinancialFinal|FinancialERPActualPreparation|FinancialERPRecoversOwned|InvoiceTax|SelfInvoice|SourceRules)' ./apps/api/server`. PASS for `go test -count=1 ./modules/appendjournal` and `go vet ./apps/api/server ./modules/appendjournal ./modules/erpledger`. Full API suite unverified.
- PASS on the updated receipt, preparation and server source checks. The [revision-order property](../../../apps/api/server/invoicetaxsale_test.go) used seeds 0 through 127, checking order preservation, refusal of duplicate journal transitions and permanent hold on an unseen older revision. No failing seed.
- PASS for the bounded source key follow-up on [sale journal](../../../apps/api/server/invoicetaxsale.go) 6a8b141a and preparation 2aa3d6a3. Source keys assume a stable provider and account namespace. Cross-provider remapping is unverified. The approved submission checks workspace and candidate digest before reservation. A changed projection digest holds. Reservations can use 128 KiB including up to 200 source keys. The cold-host negative control accepts unrelated keys. Projected-only overlap was not isolated in a separate fixture.
- PASS on the final `go vet ./apps/api/server` and `go test -race -count=1 -timeout 8m -run '^TestInvoiceTax|^TestFinancialERPResultActualApplicationAndBoundaryRecovery|^TestSelfInvoice|^TestSourceRules$' ./apps/api/server`. PASS on whitespace, 14 documentation format tests, draft metadata and changed local links. The [wiki overview](../../wiki/README.md) and [module index](../../wiki/modules.md) reflect the sample host contract.

## Handoff

Obtain the authorized docs/git-policy.md and docs/artifact-layout.md before staging. Reconcile A–F on their reviewed base and rerun the checks including the committed wiki gate. No staging, commit, PR, live ERP, deployment or merge. The committed wiki gate is unverified.
