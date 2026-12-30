---
type: Report
title: Administrator invoice automation verification
description: Evidence for monthly scheduling, ERP Connect mapping, consent and independent Odoo posting.
status: draft
ticket: HYB-567
updated: 2026-12-30
---

# Administrator invoice automation verification

Root implemented the [design](design.md) on mac_mini and integrated main through 17251627. Claude Fable reviewed the design, the staged implementation and bounded corrections. Its ui-designer role reviewed the rendered administrator dialog. The review required both operators to hold direct issue rights for the customer, entity, contract and month, a server-derived policy, separate short-lived checks, and a single storage mode. The implementation review identified an unresolved outbox risk after restart and missing wiki coverage. Fable cleared both after reviewing the persisted outbox guard and wiki changes. The server checks the candidate policy digest against outstanding records before writing under the existing command lock. A confirmed posted receipt permits a replacement.

## Browser and accounting evidence

Headed Chromium opened the built console against the authenticated Go service. Two distinct synthetic accounts used Connections, set or reviewed the schedule, checked the server-pinned mapping, requested and approved the policy and reloaded the active state. Controlled time advanced through the scheduled minute. The isolated Odoo 19 installation used real accounting charts, a local TLS bridge and a separate browser session for finance. The service received a draft, the reviewer posted in Odoo and the status API returned the posted result. Each database contained a single invoice.

| Currency | Net | Tax | Gross | Rounding |
| --- | ---: | ---: | ---: | --- |
| KRW | 14 | 1 | 15 | Per line |
| AED | 14.28 | 0.72 | 15.00 | Per line |
| SAR | 13.04 | 1.96 | 15.00 | Aggregate |

The automation runner also selected an invalid tax ID and verified that submission stayed unavailable until a corrected check. Delivery defaulted to off. The form was exercised at 390 and 1440 pixels in Korean, English and Arabic. Fable confirmed the corrected Arabic month label, error recovery layout and desktop separation of revoke and approve. The final error wording names the retry action. Owner acceptance remains separate. The latest full browser run used AED. KRW and SAR ran earlier in the same change before the final outbox guard and layout refinements.

## Regression and limits

51 top-level server tests passed across settings, restart, check expiry, access, closing, claims, scheduling, tax, holds, OpenAPI and delivery. ERP Connect adapter and CLI packages passed. The console build and 71 onboarding and shell tests passed. USD was exercised by scheduler tests only. The browser runner uses tools/invoice-settings-qa.mjs and the existing regional Odoo harness with disposable data.

The [installation guide](../../wiki/install-and-build.md#manage-the-schedule-in-connections) describes host prerequisites, the new companion and independent approvals. Only approved original self-issued invoices qualify. Activation is in memory. After restart, reapprove eligible periods and reconcile any unresolved ERP records with their original keys. No production rollout, live customer data, automatic posting, statutory submission or owner screen acceptance is claimed.
