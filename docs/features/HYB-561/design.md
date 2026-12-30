---
type: Design
title: Regional invoice configuration and scheduled issuance
description: Add regional self issuance and time-based execution with live authority checks.
status: draft
ticket: HYB-561
updated: 2026-12-30
---

# Regional invoice configuration and scheduled issuance

Root on mac_mini owns server configuration, bill run execution, contract setup validation, browser tests and wiki. Claude Fable reviews financial and permission boundaries and renders. Start at dcbc42a3.

Support explicit US, KR, AE and SA settings bound to USD, KRW, AED and SAR. Use scales two, zero, two and two. Preserve UTC for existing US settings and use named regional zones for new regions. Preserve ERP settings, evidence, review gates and synthetic-only labels. Do not infer statutory rules, change amounts from language preferences or enable unsupported live billing.

Add an opt-in timer worker for one-shot scheduled approved self invoices. Accept a future instant through a dedicated command under the same closing permission. Validate document, digest, period, approval and scoped issue grant at submission. Keep a bounded in-process queue and only a session verifier reference. No persisted credentials. At execution recheck active session, current roles, step-up, holds, tax, configuration and closing prerequisites through the existing command path. Use an atomic expected-digest system issuance and separate scheduling attribution. Reject stale or expired work. No silently renewed access, automatic release, charge or external communication. A restart discards pending session-bound schedules. Document this constraint.

Exercise the same timer and issuance path with synthetic approved regional drafts, independent release permits, real portal handlers and visible Chrome. Verify idempotence, no early issue, cancellation on shutdown, wrong-scope denial, amounts, CSV, language and screen-size variants. Separately exercise the actual authenticated bill run path. The existing server gates that require SeedSample stay intact.

## Authority and recovery revision

A distinct bill_run.schedule_issue command schedules issuance only. It never marks the closing stage complete. The scheduler uses an issuance.KindSystem actor with a stable job ID and IssueApprovedSystem under the registry lock. Closing remains an explicit, independently authorized issue_complete action that can reconcile an existing snapshot without another number. Do not submit a command as the original user. Attribute the scheduling decision separately.

Under the server domain lock use a non-touching identity Peek for the exact scheduling session, owner, workspace and epoch. Recheck denial, expiry, role, trust, policy freshness, sensitive step-up, closing authority, document scope and issue grants, current source and configuration. Set the transient caller context only for these existing authorization checks and always restore it. Limit submission to a five-minute horizon and current step-up validity, with an execution grace of at most 30 seconds. Fail closed on restart, invalidation, checkpoint interruption or unavailable authorities. The caller must inspect the issued snapshot before resubmitting. A queue entry never authorizes release.

## Runtime integration

The existing tax freeze only opens in a non-checkpoint sample host. Keep that restriction explicit. Offer a separate opt-in command-line mode for fresh, isolated sample data with a trusted tax evidence file. Reject an existing checkpoint directory, replay and demo issuance combinations. The normal persistent demo and SeedNone remain unchanged. Read a bounded strict JSON envelope for the request on each recheck. Use the existing freeze journal, charge approval, independent preparer, original decision maker and step-up checks through an authenticated tax command. Preserve the current approved artifact for projection.

Release is explicit after issuance. A trusted scheduled_snapshot release record must identify the draft, draft digest, issued number, period, currency, workspace, customer and snapshot digest. Load authoritative lines and tax from the stored system snapshot. Validate grant membership on each request and require a separate download permission. The existing portal grant format stays available. Document the non-statutory and ephemeral limitations.

The resolver supplies only a revision and taxBundle. Existing taxFreeze.current reconstructs the full normalized snapshot on every read and confirmation and executeLocked compares the recalculated digest with the immutable journal digest for that revision. A changed bundle fails closed. Identity, decisions, preparer, step-up and confirmation always come from the authenticated server. The new invoice_tax.freeze command requires approval field visibility and existing tax operation authority.

Use the existing external portal grant authority. There is no release command in the server. Only the installation administrator responsible for the protected publication file may grant document.read and document.download in that file. The scheduler never writes the file. The server verifies membership, grant expiry and actual stored snapshot digest on every read and CSV request. The release issuer label must match the sample organization. Never authorize by invoice number alone.

## Operator readback

After successful system issuance, write the synthetic invoice number, draft ID, draft digest and snapshot digest to an exclusive owner-only receipt named after the server-generated job in the private data directory. No grant, account, customer or session data is included. A missing receipt requires reconciliation, never a second issuance. The receipt grants no access and is never read by the portal. An unexpected worker panic trips the existing trust hold. Require the evidence host for every scheduler.
