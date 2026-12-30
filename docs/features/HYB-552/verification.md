---
type: VerificationRecord
title: ERP preparation and approved tax checks
description: Evidence for synthetic ERP preparation, line integrity and duplicate controls.
status: draft
ticket: HYB-552
updated: 2026-12-29
---

# ERP preparation and approved tax checks

[HYB-552](https://linear.app/myblueton/issue/HYB-552) on mac_mini, 2026-12-29 KST, Go 1.26.2 darwin/arm64. The [design](design.md) describes the volatile sample scope. Branch feat/HYB-552-tax-erp uses origin/main 83293d8c and local uncommitted prerequisites HYB-547 through HYB-551. Only the F delta belongs in this PR after integration.

## Review

Claude Fable 5.2 inspected supplied text. Root ran verification. The first design 06e8f5eb failed on route identity, duplicate preparation and exact line and precision requirements. Revision 547ba277 passed the bounded re-review.

The implementation review of delta 0716053c raised three concerns. The [original quote guard](../../../apps/api/server/financialdocument.go) already checks the rated sum and [adjustment replay](../../../apps/api/server/adjustmentsrelease.go) checks the effective total before conversion. Separate total branches and negative tests make this explicit. The [journal latch](../../../apps/api/server/invoicetaxfreezejournal.go) stays closed after a failed eligible open. A new ERP journey verifies that refusal. The [tax calculator adapter](../../../apps/api/server/invoicetax.go) now checks each ERP line jurisdiction directly in addition to the existing freeze check.

## Verification scope

- The [server tests](../../../apps/api/server/invoicetaxerp_test.go) cover a governed synthetic charge, approved receipt, document proposal, separate confirmation, preparation and exact retry. They verify denial after route or revision changes, a swapped tax split, cross-route use and a second key during uncertain and confirmed ownership. The sample journey prepares 13.64 net and 1.36 tax on 15 quoted.
- Separate conversion fixtures verify mixed quotes of 220 with net 210, tax 21 and gross 231, adjusted quotes of 210 with net 200 and gross 220, discounted gross of 13.50, pending classification, missing splits and changed metadata. The [monthly fixture](../../../apps/api/server/monthlydocument_test.go) adds a reserved monthly-service-fee line to reach 40 and rejects missing evidence. These fixtures exercise conversion directly without simulating a live approval of those amounts.
- The [ledger tests](../../../modules/erpledger/taxbinding_test.go) verify the preflight and write paths, binding to workspace, ordered lines, candidate, approval and gross, exact replay and conflicting approvals. The [ledger digest](../../../modules/erpledger/taxbinding.go) is an integrity check. The [server](../../../apps/api/server/invoicetaxerp.go) enforces authority.
- PASS on the initial 83 server tests selected by InvoiceTax, MonthlyDocument, FinancialDocument, FinancialERP, DocumentCandidateShape, SelfInvoice and SourceRules prefixes. PASS on the additional discount and hold case and the corrected ERP and monthly selection.
- PASS for modules/invoicetax and modules/erpledger excluding TestSourceRules. The full ERP package failed that guard on the existing democheckpoint.go import of internal/demostate. The same failure reproduced on archived 83293d8c. The isolated guard passed for changed ledger files. Full API suite unverified.
- PASS on the bounded F re-review of 328218f5, 093d5ba3, 354749d3 and e1723e9e for the three findings. Server adapter 2577af74 and ledger binding e3cdb5f2 remained unchanged. The re-review covered only the findings. The command dispatcher holds the domain lock across ownership checks and preparation.
- PASS for focused server and ledger race tests on the revised implementation and go vet on server, invoicetax and erpledger. Additional test-only changes f162d376 pin ineligible hosts, failed reopen and foreign jurisdiction. The final TestInvoiceTaxERP prefix, server TestSourceRules and server vet passed after those additions.
- PASS for git diff whitespace checks, 14 docs format tests, separate draft metadata and changed local links. The [wiki overview](../../wiki/README.md) and [module index](../../wiki/modules.md) describe the sample boundary. The committed wiki gate remains unverified.

## Handoff

Obtain the authorized docs/git-policy.md and docs/artifact-layout.md before staging. Integrate reviewed A–E dependencies and rerun verification including the committed wiki gate. The private journal requires an explicit ERP resolver and a volatile sample host. No production activation, real submission, live ERP result, deployment, PR or merge. Reconciliation of taxed ERP results remains gated until step G.
