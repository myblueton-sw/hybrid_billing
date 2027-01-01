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

## HYB-538 scheduled draft delivery

Exercise the existing regional fixture with an explicit draft-only boundary. Require both settings and portal browsers, independent operators and a disposable local database. Match the automatic issuer key and the original move ID through status-only recovery. Read the move independently before and after browser inspection. Do not invoke a posting action or approve the move in this mode. Keep the full regional approval path available for separate tests.

On 2026-12-30 the independent change review passed. Chromium exercised a rejected sales tax mapping, a corrected check, a pending proposal, independent approval and active state after reload. The controlled clock reached 17 November 2026 at 18:34 in Seoul for October service. The scheduler issued one invoice. Portal and CSV checks passed in Korean, English and Arabic at 390 and 1440 pixels. The test granted the synthetic portal user access to the issued snapshot. A separate Chromium session opened the Odoo 19 draft. Its two tax-inclusive lines were KRW 10 and 5. Portal lines excluded tax at KRW 9 and 5. Both showed KRW 14 net, 1 tax and 15 total. After removing local draft evidence the status check recovered the same move. One receipt and one unposted move remained, with no approver or automatic posting. The existing MSP demo showed February 2026 before settlement and no invoices. No standing policy was installed there.

Claude Fable 5.2 independently compared seven synthetic browser captures. The schedule, two operators, connection checks, tax totals and draft state agreed. The review flagged nonblocking ambiguity in the local time label, failure guidance and reason field. This review did not verify live credentials or a running tenant.

## HYB-538 persistent demo posting

The owner authorized merging #993 and testing financial approval, posting and result readback against local Odoo in the existing demo. Keep February 2026 open. The demo host at a82def76 retains its workspace and portfolio. Independent design review required one explicitly enabled synthetic KRW contract and month, loopback TLS with a dedicated Korean lab database, scoped issue rights for two direct operators, verified mappings, an exclusive claim, a separate finance decision and receipt identity checks. Reuse the monthly scheduler, issuance registry, dispatch and status checks. Keep fresh evidence mode separate. Claude Fable proposed a compact issue result with the two document numbers, textual status and refresh.

On 2026-12-30 Chromium opened the existing local demo at port 5291. Two sample administrators checked the connection and proposed and approved the November schedule in separate sessions. The active policy survived a page reload. At 15:05 Asia/Seoul the scheduler issued ODOO-202611 for KRW 15. The billing dialog showed a draft without a final number. A finance reviewer used **Approve and post** in local Odoo 19. Status polling returned INV/2026/00001. The independent database read matched the original dispatch key, company, partner, currency, move ID 2, reviewer, final entry number and KRW 14 net plus 1 tax. The earlier move remained a draft. All three portfolio state files were unchanged. The MSP browser showed February 2026 before settlement and no issued February invoices.

Independent implementation review identified a missing status recovery path. The scoped correction passed re-review. The API build, console type check and server tests TestLocalDemoOdooSchedule, TestSourceRules, TestInvoiceSettings and TestOneServerClock passed. Recovery after lost in-memory state and polling exhaustion was simulated in Go. No server restart occurred during the browser run.

Claude Fable 5.2 compared eleven synthetic captures and passed the bounded visual check. The result was exercised at 390 and 1440 pixels in Korean, English and Arabic. The reviewer flagged ambiguous document prefixes, different sample customer labels, result emphasis, spacing and Arabic number alignment. Screenshots alone cannot establish record identity. Use the dispatch key and move ID for that check. This local, single-period demonstration does not enable recurring issues for portfolio customers, send external mail, establish a live connection or constitute owner acceptance.
