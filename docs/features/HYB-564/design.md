---
type: Design
title: Monthly automatic issuance, ERP draft dispatch and global help
description: Authorize monthly system execution without retaining human sessions, then reconcile ERP drafts.
status: draft
ticket: HYB-564
updated: 2026-12-30
---

# Monthly automatic issuance, ERP draft dispatch and global help

Root on mac_mini owns apps/api, integrations/odoo verification, console shell and guide, tools and wiki. Claude Fable reviews design and implementation. Use main 7da24dae, synthetic sample authority only, no production credentials. External effects limited to a local disposable Odoo 19 database. The owner requires separate human approval of posting.

## Authority

Keep interactive scheduling intact. Add a separate opt-in unattended worker on the existing isolated monthly plan host. A private administrator policy for each contract binds workspace, issuer, customer, contract, currency, start and end period, designated responsible human subject and exact approved configuration digest. Require current closing and scoped issue rights of that subject via the authority registry at dispatch. No impersonation, retained human session, synthetic login or general service access. Only independently approved, original, unissued self drafts qualify. Select exactly one eligible draft and open cycle for that scope and previous month. Reject duplicates, holds, adjustments, invalid dates and changes to evidence. Recompute approved charge and tax from live inputs, check preparer, decision, draft reviewer, configuration and close readiness under the domain lock. Use the existing system issuance registry, stable job digest, plan due day and exclusive permanent period claim. Before the due time wait, after the day never catch up automatically. An approved invoice can issue with all human sessions signed out. No automatic closing or publication.

## Dispatch

An optional ERP route in the policy pins one exact scope including mapped product, customer, currency, tax, company, provider, endpoint and database. Require explicit aggregation of service lines into one product and one exclusive tax for this first adapter. Share the existing Connect transport. Build exact net, tax, gross and local date from the issued snapshot. Never issue a second original because transmission failed. Persist a private outbox record before network I/O. Sync exclusive files and use a stable per-issue submission key. Only one worker may attempt a send. Never hold the domain lock for network I/O. After an ambiguous attempt or restart use status with the same payload, never create a replacement key. Recheck policy, standing, holds and route before sending. Block live submission if authority is missing on restart. Missing receipts or uncertain claims require reconciliation. Poll draft status to observe independent posting, never post, send or release from the worker. Test with a local authenticated Odoo add-on and Chrome, negative tests for denial, scope, stale evidence, duplicate, concurrent claim, lost response and restart.

## Global guide

Provide a site-wide administrator guide accessible from the common shell with English, Korean and Arabic topics for source connections, monthly automation, Odoo, troubleshooting and portal access. Keep four task topics. Place Odoo 19 setup in a closed native disclosure under Connections in the shared guide. Remove the vendor shortcut from S01. Use a full-width 44px keyboard target with a neutral separator, visible focus and no accent edges. No secret or real connection state in help. Preserve keyboard, focus, RTL and mobile use. Validate through visible browser sessions. Review owner acceptance separately.

## Review corrections

The installation explicitly enables unattended mode and supplies a private canonical policy and plan. Refuse Windows until ACL support exists and require nonempty owner-only directories. One sensitive bill_run.automation command records accept, confirm or revoke on an open cycle with rationale and expected policy digest. The digest covers both plan and policy including allowed period range, exact configuration and ERP binding. Responsible operator accepts using current closing and scoped issue permission. A different closing operator confirms. Both must remain active and authorized. Separate the responsible operator from the tax preparer and invoice reviewer. Enroll once for an active range, never per invoice. The server records decisions without credentials. Revoke or remove/change active files to stop. Authorizations are process-bound because this isolated sample authority cannot restore users safely. After fresh host bootstrap require policy reapproval. Previous period claims remain permanent.

Require exact equality with approved charge and recalculated tax snapshot. Any discrepancy blocks and recomputed amounts are never issued. After a claim, any interrupted result stays held. An administrator and independent finance reviewer must reconcile it against the authoritative issued snapshot and numbered receipt. Rebuild missing dispatch only from the original matching snapshot and original key after reconciliation. No automatic reissue or automatic release of uncertain claims. The existing Odoo companion enforces unique workspace/entity/connection/key and payload identity. Add verified amount readback on submit and status. Reject differences in tax, net, gross or currency even after posting. No rounding adjustments. Use bounded status reconciliation on uncertainty. No automated post.
