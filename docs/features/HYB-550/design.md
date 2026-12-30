---
type: Design
title: Approve a frozen synthetic invoice tax calculation
description: Bind a separately reviewed tax snapshot to a current approved charge and recover its decision from a bounded journal.
status: draft
ticket: HYB-550
updated: 2026-12-29
---

# Approve a frozen synthetic invoice tax calculation

[HYB-550](https://linear.app/myblueton/issue/HYB-550) covers [HYB-546](https://linear.app/myblueton/issue/HYB-546) step D and [HYB-545 line 29](https://github.com/myblueton-sw/hybrid_billing/blob/5156deb22fca1cfc4c4f321f75d704013ea79b4f/docs/features/HYB-545/design.md#L29). Root owns new apps/api/server/invoicetaxfreeze*.go files, this folder and the wiki. Claude Fable independently reviews design and change. Base 83293d8c plus HYB-547 through HYB-549 local calculator and adapter blobs 4b300bfc, 179eb11a and 282031f3. This private sample-only feature does not change existing approval digests, existing checkpoints, public commands, production storage, tax policy, issuance or payments.

## Decision boundary

One private coordinator owns a dedicated [append journal](../../../modules/appendjournal/journal.go#L94) per sample server workspace. The host supplies an owner-only directory and a trusted current evidence resolver under Server.domain. Resolve by session workspace and charge request, never from caller tax values. Require a strictly increasing source revision on every material change including rollback. Revalidate session, trust hold, current charge and approver through [currentFinancialChargeLocked](../../../apps/api/server/financialcurrent.go#L10) and the existing [tax preview](../../../apps/api/server/invoicetax.go#L54) approval-view and cost gates for every prepare, confirmation, retry and read. Check exact request digest, customer and candidate binding. Refuse missing and foreign references identically. Keep protected inputs internal.

The current charge check admits exactly one affirmative decision with no entries or exclusions and rejects every other shape. Bind that decision, the charge stage, currency and entire document gross. The authority in the snapshot is the fixed synthetic tax authority with its rule version and jurisdiction only. Grant coverage is a live gate over the complete gross, never per item. No grant ID enters the digest. Collapse all lookup and coverage errors to one refusal.

Prepare appends a pending snapshot, or a blocked record with unresolved reasons and absent amounts. Only the original independent charge decider, distinct from preparer, author and requester, may confirm the displayed digest. Require fresh charge approval permission, step-up and authority coverage for the gross in addition to the original charge. Require subject stage charge and exact currency agreement across subject, scope and calculation. The original decision carries an actor and no authority ID. Use [server-owned grants](../../../apps/api/server/financialauthoritycoverage.go#L10) for that recorded decider, charge stage and subject currency at the exact frozen gross on confirmation, retries and use. No caller-supplied authority is accepted. CheckCurrent validates the execution and current authority without excluding the approver as consumer. An affirmative tax decision is separate from charge approval. Consumers can read only a current, confirmed snapshot. No external provider or ERP. Use a fixed synthetic local authority, explicit rule version and jurisdiction. No default rule or inferred zero.

## Snapshot and retry contract

Canonical JSON binds schema, workspace, request and approval digest, original decision, authority, source revision, full detached preview, line references, category, location, point, treatment, reason, original quote, discount shares, amount presence and totals. Sort unordered lists by stable identities. Exact originals, adjusted amounts, allocations, profile, rate, residual order and splits make rounding reproducible. Bind decisions to the snapshot digest. Keep the original inputs for historical recovery. Reject stale or reused revisions and require fresh preparation after any change. A newer accepted revision supersedes all earlier approvals for that request including when blocked. A failed current dependency always denies use.

Serialize validation through append and publication under the domain lock. One deterministic operation key per workspace, issuer, request, fixed route, source revision and action. Confirmation also requires the prepared digest. Bind actor, payload and expected digest. At each use or retry resolve current data again, rebuild the canonical snapshot and require the current revision and digest to equal the recorded values under the same lock. Refuse superseded keys even on replay. Identical current retries return recorded results. A changed payload or competing decision fails. Cap journal bytes, record size and entry count. Stop access after any write failure until recovery. Replay verified records in sequence without consulting present defaults, validate digest, scope, transition and uniqueness, and recheck current evidence before returning any frozen result. The local journal assumes trusted storage and a stable directory. It is not a production authority or an anti-rollback service.

## Verification

Test the approved sample charge path, altered inputs and unchanged totals, holds, actor and authority revocation, amount ceilings, duplicate races, stale confirmation, failure before publication, restart, tampering, isolated legacy records and source rules. Run focused race and vet checks, document checks and the API suite separately. D03 and D06 and real provider approval remain open.
