---
type: Design
title: Approved ERP submission amounts
description: Separate quote replay, tax approval and ERP preparation for sample direct invoices.
status: draft
ticket: HYB-552
updated: 2026-12-29
---

# Approved ERP submission amounts

[HYB-552](https://linear.app/myblueton/issue/HYB-552) implements HYB-546 F on the uncommitted HYB-547 through HYB-551 stack. Root owns apps/api/server, modules/erpledger, ticket docs, wiki and QA. Claude Fable reviews finance, access and contracts. Only volatile private sample servers with the E latch, USD scale two and synthetic direct invoices qualify. Never send to ERP. No new endpoint.

Require an explicit ERP flag in the trusted resolver for this route. Reject ERP receipts for self issuance and vice versa. Preserve D human reads, charge approval, scoped permissions, digest, latest revision, confirmation and gross authority. Recompute from sealed charges. Validate raw sum against charge, then separately validate current adjustment proof, line sources and adjusted total. Bind its digest in the snapshot. Reject adjustment plus extra discounts. Otherwise use D proportional allocations once. For a validated monthly rule require a separate reserved fee line with explicit classification, jurisdiction, basis and tax point, linked to the monthly source digest. No invented supplier cost for that fee. Reject missing or unresolved splits. Retain the original charge and proof separately.

On packet construction attach the current receipt digest and gross to the internal basis. Validate again on proposal, confirmation and preparation under domain lock. A latched server rejects unbound legacy submissions, including pre-existing reviews. No fallback after a failed open. Check every line ID, quote after adjustment, any discount, positive net, supplied tax, tax code, product, quantity, mapping and document totals. Bind all packet metadata through existing independent document confirmation. Match ERP line tax codes to explicit per-line resolver evidence. Keep quote sum checks independent from approved net. Pure legacy conversion refuses tagged packets, leaving taxed result handling closed until G.

Use a separate ledger binding over workspace, key, invoice identity, approval digest, gross and every ordered outbound field. Validate it during check and preparation, include it in replay identity and receipt digest, and independently add net and tax at connection scale. This is an integrity check. The server authenticates the approval. Keep legacy hashes unchanged and preserve economic source identities across revisions. Verify mixed 220 quote, 210 net, 21 tax and 231 gross, equal-total tampering, missing or stale evidence, monthly and adjusted quotes, retry and legacy regressions.

## Binding and duplicate controls

The ERP flag, per-line ERP product, unit, quantity and tax code are fields of taxBundle and its lines inside taxSnapshot.Preview.Evidence, included in normalizedDigest. A route change requires a newer revision and fresh confirmation. Read recomputes the digest and explicitly checks the flag. Require the registered server ERP instance. Preserve selfReserved, selfConfiguration and adjustmentPrepared checks in both directions, including uncertain ownership. Reject any other preparation key for the same workspace and candidate digest, including pending ownership. In the ledger keep workspace and key as identity, compare the complete binding on same-key retry, and retain source uniqueness independently of revision.

Require exact ID bijection across frozen lines, input charges, packet and splits including the reserved fee. Match each post-adjustment quote and each approved net and tax, reject nonpositive net, missing splits, duplicates and leftovers. Require USD throughout subject, scope, profile and connection with profile and connection scale exactly two. The binding includes candidate digest and approval digest. A changed binding conflicts even if every amount stays the same.
