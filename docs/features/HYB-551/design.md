---
type: Design
title: Self issuance from approved sales tax
description: Bind sample self drafts and net detail to one confirmed revision.
status: draft
ticket: HYB-551
updated: 2026-12-29
---

# Self issuance from approved sales tax

[HYB-551](https://linear.app/myblueton/issue/HYB-551) implements HYB-546 step E on the local A–D stack. Root owns implementation and QA in modules/issuance, apps/api/server and the ticket and wiki pages. Claude Fable reviews money, access, data and contracts.

Attempting to open the private sample freeze at initialization selects taxed external self issuance for that server. Allow one active book. Closing or failing the book holds the path until reopened. No automatic production activation, new routes or persistent server configuration. A fresh sample process must open its book before serving this experiment. Existing untaxed fixtures that never attempted an open, ERP and internal showback remain separate. No tax path for adjustments, monthly fees, FX or unsupported precision.

Keep sealed charge replay and raw quote sum verification. Under the domain lock read the latest confirmed receipt with the current human session, workspace, charge review and cost permissions, fresh recomputation, decision and gross authority checks from D. Keep the preparer among contributors. Bind the approval digest and gross into optional source fields and match each stable source line ID to exactly one approved split with positive net. Preserve original quotes in sealed evidence and journal. Require USD scale two. Reject unmatched splits, duplicate IDs and non-positive line nets. Emit each positive net and tax once through existing draft conversion and check gross. Rebuild and compare the full source before first issue. Preserve draft separation, calendar, issue grants, statutory checks and immutable issued retries.

Build canonical independent net detail bytes in issuance from ordered stable line IDs and canonical net amounts, workspace, currency, scale and approval digest. Use workspace and approval digest as the artifact lookup key and hash the distinct bytes for detail digest. Require the descriptor on every taxed conversion. Resolve facts separately by regenerating from the workspace confirmed journal snapshot, never from submitted totals. Registry checks must still compare non-tax sum, digest, count, currency and scale. No preview writes or external artifact store.

Verify mixed quotes 220, net 210, tax 21 and gross 231, wrong detail, denied access, missing and stale evidence, synthetic issue and retry, unchanged legacy behavior. No real issuance, publication or customer data.

## Binding decisions after review

* Limit the private experiment to volatile sample servers without checkpoint recovery. A new process has no preserved charge approvals or drafts to downgrade. The first open attempt latches required mode before journal I/O, even if it fails. Only the same directory may reopen. Every external self charge on that instance requires current evidence. Missing, closed, pending, adjusted, monthly, unsupported or mismatched inputs hold, with no legacy fallback. Production restart support requires durable opt-in and remains excluded.
* Factor executeLocked from execute. Take Expected and Revision from latest[request] including a newer pending revision. Require confirmed status. Do not reacquire the lock. Match by row.Line, never service ordinal. Reject nil splits. Use D's frozen proportional allocations exactly once, checking OriginalMinor against each sealed quote and AdjustedMinor against the corresponding split input. Without discounts match QuoteMinor directly.
* expectedDocumentAmount and draft context total use bound gross for taxed sources. Require net detail even with zero tax. Keep quote checks separate.
* Uncommitted local dependencies HYB-547, HYB-548, HYB-549 and HYB-550 are copied for testing. Exclude their unchanged files from the E PR and apply E deltas on their eventual reviewed base. No dependency PR is assumed merged.
