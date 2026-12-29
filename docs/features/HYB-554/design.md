---
type: Design
title: Tax credit continuity
description: Phase H of HYB-545 under the HYB-546 plan.
status: draft
ticket: HYB-554
updated: 2026-12-30
---
# Tax credit continuity

Root owns integration, server corrections, tax history, tests and wiki. Claude Fable reviews design and changes independently. Use synthetic local fixtures only.

Resolve an issued draft against historical confirmed tax evidence. Bind its digest, stable component ID, tax point, jurisdiction, treatment, price basis and net and tax indexes. Fail closed on missing evidence. Keep legacy records byte compatible. Use the existing correction journal and domain lock for single open reservations, separate human approval, withdrawal, recovery and positive credit amounts. Bind case evidence, original and replacement snapshots and allocation to the request digest. Prevent case reuse across documents in a workspace.

For this synthetic profile only, require cumulative tax equal to half-up rounding of cumulative gross times frozen tax over frozen gross per component. Use exact integer arithmetic. Bound net, tax and gross per component and document. Reissue reverses the remaining balance atomically and carries at most that balance by matching component and tax facts. Preserve both documents. Require an approved ERP correction reference bound to the exact operation through a trusted internal lookup at request and approval. Reject reuse and missing lookup. No production adapter or jurisdiction approval is assumed.

Test races, restart, skew, case and ERP reuse, isolation and replacement continuity with the existing correction and issuance suites.

## Decision details

Reject negative amounts and zero gross components. Require positive net, nonnegative tax and gross equal to their sum. Use big integers throughout allocation and rounding. Under one domain lock shared by reissue and credit, reject any open reservation on the original or competing use of the replacement, recheck at approval and journal one transition. Require a distinct approver. Only ERP sales require the lookup, scoped by workspace, with uniform stale evidence errors. Reserve ERP and case identifiers per workspace for one operation covering both documents, release on withdrawal or rejection, retain after application. Hash workspace, operation ID, document IDs and snapshots, case, actor, reason, lines and ERP evidence.
