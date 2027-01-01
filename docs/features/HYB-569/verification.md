---
type: Report
title: US monthly invoicing and Odoo verification
description: Evidence for Pacific scheduling, a Delaware seller with San Francisco operations and independent Odoo posting.
status: draft
ticket: HYB-569
updated: 2026-12-30
---

# US monthly invoicing and Odoo verification

Root integrated main through ce418688 on mac_mini. The [design](design.md) preserves UTC for existing plans and uses a selected Pacific clock only for managed USD schedules. The [operator guide](../../wiki/install-and-build.md#manage-the-schedule-in-connections) covers this choice.

## Evidence

The disposable Odoo 19 database used a US generic chart, a synthetic Delaware company registration, a San Francisco operating address, and a service customer and shipping address in San Francisco, CA 94105. The approved US-CA-SF test evidence used 82500 ppm. No live rate lookup, taxability determination, statutory submission or production transaction took place.

Two distinct administrator accounts used the built console in headed Chromium. The operator selected October 2026 and America/Los_Angeles, checked that delivery defaulted to off, then explicitly enabled automatic drafts. The November 1 repeated 01:30 was refused. An invalid tax mapping prevented submission. Both operators checked the corrected mapping independently. The reviewer verified the locked schedule and mapping, approved, then reloaded the active policy. The application clock advanced one minute to 23:45 Pacific on November 17, November 18 in UTC. The Odoo invoice date remained November 17.

| USD | Net | Tax | Gross |
| --- | ---: | ---: | ---: |
| First charge | 9.47 | 0.78 | 10.25 |
| Second charge | 4.39 | 0.36 | 4.75 |
| Invoice | 13.86 | 1.14 | 15.00 |

An initial assertion used an incorrect 10 and 5 split. The runner now compares against the original 10.25 and 4.75 charge inputs. A separate rolled-back two-line case at 0.07 net per line distinguishes 0.02 per-line tax from 0.01 aggregate tax. The harness verified that no record survived that control.

The ERP submission account could not approve. Ordinary posting was denied. A separate finance user used the Odoo approval action in headed Chromium. Status readback verified the same ID, key, posted number, totals, single invoice and approver. The harness also rejected repeated approval and recovered a missing draft receipt through status.

## Review and regression

Claude Fable reviewed the plan and implementation, including the scheduler's original UTC assumption. Bounded corrections covered Pacific month rollover, a zone-only file change after confirmation, manual plan refusal, per-line rounding, locked controls and direct comparison against the expected local date. The ui-designer review led to stronger contrast, RTL alignment, explicit clock guidance and feedback adjacent to the time input. English, Arabic and Korean renders were exercised at 390 and 1440 pixels. Owner acceptance remains separate.

The final run passed 55 top-level server tests covering settings, calendar, scheduling, claims, tax, closing, hold and OpenAPI, 71 console onboarding and shell tests and both ERP Connect packages. The console built successfully. The final mobile Arabic image shows the customer label and the time column ending at the same inline edge within the scrollable dialog. For the integration, use a new isolated hyb566us database with the US generic chart, HB Regional Test US as its initial company name, per-line tax rounding, no invoices, no mail server and the current companion installed. Use the regional harness with the server test binary, local headed Chromium and HB_SETTINGS_BROWSER pointing at the private output directory. Keep disposable credentials outside the repository.

## Integration on 2027-01-01

On mac_mini the owner authorized merging #990. Integrating 7cd69c0e with 83726dde kept draft-only checks, the US chart check and both settings style groups. The independent integration reviewer identified the changed Connections route and an ignored KRW clock override. The browser helper now selects the invoice task and the KRW probe refuses a nonempty override. Bounded re-review passed. Scoped server tests for invoice settings, calendars, automatic and scheduled countries, guards, recurring MSP and source rules passed. TestLocalDemoOdooSchedule passed with the added refusal. Console type checking, nine style tests, Python parsing and the JavaScript syntax check passed. The previous regional posting evidence is separate from this integration check.
