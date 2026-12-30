---
type: Report
title: Monthly invoice and ERP delivery verification
description: Independent review findings and isolated browser, API and adapter evidence.
status: draft
ticket: HYB-564
updated: 2026-12-30
---

# Monthly invoice and ERP delivery verification

Root verified the [design](design.md) on mac_mini with synthetic data. The initial base was 7da24dae. Final integration used 5589aa3d. No production connection, statutory filing or customer communication was exercised.

## Independent review

Claude Fable reviewed authority and recovery before implementation. Its design corrections required independent confirmation, current financial and tax facts, private storage, separate posting and amount verification. The corrected design passed. Implementation review identified authority resumption, amount echo and interrupted claims. The revision invalidates observed standing loss, derives the amounts from the Odoo move and uses the synced claim as intent with a separate durable completion receipt. Bounded re-review passed subject to the plan directory guard. Root verified that validAutomationHost requires a nonempty owner-only plan directory both during construction and in activeMandate before claim. Registry.Exchange validates receipt state, key, ID and posting number. monthlyPlan.due binds the legal zone.

The Fable UI designer reviewed the common guide design and four desktop and mobile captures. Direction and horizontal fit passed. Navigation alignment was adjusted to the start edge. Technical-writing review clarified manual submission, revocation and the difference between an issued invoice and its ERP draft across all three languages. Browser checks below followed the corrections. Fable reviewed the simplified four-topic guide in five captures. The disclosure was widened and the heading gap adjusted. Browser assertions verified the full row width and minimum height after correction. Owner visual acceptance remains open.

## Verification

- PASS on 42 targeted server tests including interactive scheduling, claims across workers, interrupted claims, automatic issuance after logout, stale tax evidence, changed plans, scope, revocation, duplicate protection, command and hold catalogues. The catalogue count and sorted expectation were corrected during verification.
- PASS on the API and ERP command packages and ERP adapter, including inconsistent totals. After local disk pressure and an API startup timeout, verification used a separate temporary build volume and the command packages passed on rerun.
- PASS on the console build and 71 shell and onboarding tests. Visible Chromium verified common help, the four task topics, removal of the vendor shortcut, a collapsed Odoo setup section, the 44px target, focus outline, separator width, keyboard dismissal, JSON clipboard, text direction and horizontal fit at 390 and 1440 pixels in English, Korean and Arabic.
- PASS on 24 visible Chromium journeys across USD, KRW, AED and SAR in the three languages and two widths. The API used a controlled clock and the live scheduler tick with approved sample inputs. Each journey checked portal access and CSV after a separate customer grant.
- PASS on a disposable Odoo 19 USD company with PostgreSQL, local TLS and the JSON-2 adapter. A fresh connection received one draft. Removing the test receipt and rebuilding in-memory pending work from disk exercised status-only recovery. A separate reviewer used the visible browser to approve and post. The API read the same move ID and a posted number. A repeated fixture using an existing connection and key with changed customer data was rejected with HTTP 422. The companion verification also covered denied direct posting and changed drafts.

Only the USD fixture exercised Odoo. Recovery simulated loss of pending state, without a full host reboot. Windows ownership checks, real tenant configuration and external ERP installations remain unverified. The [runbook](../../wiki/install-and-build.md#unattended-monthly-issuance) describes policy reapproval and reconciliation.
