---
type: Design
title: Reconcile authoritative ERP tax receipts
description: Retain accepted ERP evidence and prevent duplicate sales in the private sample flow.
status: draft
ticket: HYB-553
updated: 2026-12-29
---

# Reconcile authoritative ERP tax receipts

[HYB-553](https://linear.app/myblueton/issue/HYB-553) covers HYB-546 G after local HYB-547 through HYB-552. Root owns apps/api/server, tests, ticket documents and wiki. Claude Fable reviews finance, access, storage and contracts. The private sample host must reopen its trusted journal before serving. No network adapter, production activation, public receipt endpoint or full recovery of volatile domain objects.

Under the server domain lock append a reservation to the existing single-writer tax journal before ledger preparation. Bind workspace, candidate, contract and period, request, connection, original source IDs, exact submission, key, approved digest and actor. Preserve existing F authority and self-route exclusion. Reject a new owner or different key for the same economic sale, including after restart, and block self issuance. Permit only exact existing in-memory owner recovery. Journal the preparation digest before exposing success. If the host loses its volatile ownership or evidence, hold for investigation. Missing response means unknown, never resend. No ERP send operation exists.

Only an internal trusted synthetic adapter can supply an authoritative accepted receipt. It supplies workspace, preparation key and digest, strict raw result packet with external number and revision, and separately reported canonical gross. Persist structurally valid correlated packets before human review including mismatches. Scope external identity by workspace and connection. Retain every revision and ignore exact duplicates, including late arrivals. A conflicting identity or revision holds the sale. A correction before application requires the same external document, a higher revision and an investigation reference, followed by fresh independent result proposal and confirmation. A changed tax split cannot apply against the old approval. After application starts hold new contradictory evidence for manual correction. Preserve the accepted document and never issue a new sale to resolve discrepancies.

Require exact raw packet and current journal receipt digest at proposal, confirmation, application, final approval and issuance. Rebuild F approval with current human access and mapping checks. Compare all line identities, product, quantity, unit, net and tax, coverage, scale, currency, customer, period and preparation. Cross-check reported gross with summed net plus tax and approved gross. Preserve ERP external identity and accepted tax through final approval and issuance, with no second tax calculation on gross. Keep legacy untagged flows unchanged outside the experiment.

Persist application intent before ledger effects and completion digest before publishing. Resume only the same actor, result and review digest. Retain earlier records on conflicts. Reject invalid replay transitions and stop on storage errors. Test mismatch and correction, stale approval, independent review, lost responses, duplicate deliveries, failed writes, reopening the journal and cold restart holds. Verify focused regressions and race checks. No automatic recovery of a lost ledger.

## Binding decisions after review

- Sale uniqueness is workspace, customer, contract and period plus independent rejection of overlapping source IDs, duplicate candidate digest or key, across connections. Check the reservation before preparation and in self issuance through adjustmentPrepared. An opened or failed sample host cannot take the untagged path. A cold host must reopen the same directory. Production and other servers without that directory cannot claim this guarantee.
- Replay invoice_tax_v1 and erp_tax_sale_v1 in order. ERP transitions are reserve, ready, receipt, investigation, intent and completion, plus permanent hold on conflicts or overflow. Only a prepared sale can receive packets. Limit to 100 sales and eight distinct receipts per sale, 64 KiB per raw packet. Tax entries keep their own 4096 limit. Keep the final 2 MiB of 32 MiB for small ready, hold, intent and completion entries only, each under 4 KiB including framing. Stop ordinary writes before consuming that reserve. Persist a permanent hold and refuse overflow without acknowledging the new packet. Replay checks canonical encoding, bounds, scope and transition order.
- Record a higher revision before use. Require a human with current result proposal and evidence read permissions to journal a separate investigation reference bound to previous and new receipt digests and external identity. Require that investigator to propose and a different human to confirm the corrected result. Access is rechecked at use. A receipt cannot authorize itself.
- Known identical receipts are no-ops. Preserve an unseen lower revision, wrong preparation digest, conflicting external identity or same-revision mutation as non-current evidence and permanently hold. Conflicting external ownership holds both. Retain post-intent conflicts without replacing the ledger document. Incorrectly scoped or malformed input is refused without acknowledgment.

## Implementation boundaries

The strict result parser imposes a narrower 4096-byte packet limit. Receipt identity covers the exact bytes and the reported gross. Distinct lower revisions, different preparation digests, changes after application intent and ambiguous identities stop completion and downstream use. Receipts are never rewritten. A failed write stops the book and the adapter must retry unacknowledged input after recovery. An investigation requires continued investigator standing. A revoked investigator blocks further use of a corrected sale.

Also check raw and projected provider row keys scoped by workspace, provider and account, independent of contract and period. Empty or unavailable source rows cannot establish uniqueness and hold while reservations exist. The journal separates tax entry counts from bounded sale transitions. Only one ready, hold, intent and completion per sale can use reserved space. New hosts without a journal are outside this private experiment. The adapter is trusted local code, with no provider authentication or transport implemented here.
