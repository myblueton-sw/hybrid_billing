---
type: Design
title: Personal settlement from verified AWS billing periods
description: Bind the primary AWS reader to recurring ingestion and organization-level internal statements.
status: draft
ticket: HYB-538
updated: 2027-01-02
---

# Personal monthly settlement

[HYB-538](https://linear.app/myblueton/issue/HYB-538) on 90244c34. The owner asked to resolve the remaining primary AWS integration and personal settlement gaps after PR 1005. Root owns code, terminology, isolated QA and integration on mac_mini. Preserve the demo ledger. No cloud modifications or additional live grants.

## Collection

[Operator](../../../apps/api/cmd/hb-aws-connect/main.go#L109) currently publishes one signed summary. Publish the verified current and available historic summaries in one authenticated receipt with the same workspace, account, export and check time. Keep current raw part names and hashes in the signed payload only. Keep [existing freshness and revision checks](../../../modules/focusread/console.go#L70) for each period. Reject unexpected times, ledger changes and invalid scopes. Never send raw paths or secrets to the client.

Allow explicit private operator approval for the primary paired AWS account as a monthly connection in [the scheduled worker](../../../modules/focus_import/schedule.py#L326). Read current verified local parts through the same bounded stream and row controls. Bind the approval to the installation's console identity and export. Verify the receipt, current month, ledger, safe paths, byte digests, row count and unchanged generation on publication. Do not scan arbitrary paths or request another cloud token. Deny duplicate account approvals. Retain existing schedules and fixed offline imports. Provide a portable foreground supervisor for the existing reader and workspace with restart on exit and explicit stop. The installer chooses service registration. Do not register a persistent job on the owner's host.

## Internal settlement

[Private cost inventory](../../../apps/api/cmd/hb-aws-connect/showback.go#L39) must retain the same primary row IDs and support verified history. Reuse B03 services, organization, cost center and explicit recurring rules. Never assign a real organization by guessing. B08 uses the same paired work endpoint and journal under its mutex. Server selects source, month and currency, recalculates service assignments with B03 precedence, and stores an immutable internal result with exact decimal amounts, source and allocation evidence for completed months only. Current period is preview. Reject empty, stale revision or snapshot, conflict, expired target and unassigned rows even for zero net. Idempotent replay must not duplicate a statement. Show a changed calculation separately from the last saved record and require explicit confirmation to save its next version. Limit journal size. No invoicing, close, payment or external posting.

## Screen and verification

B03:period and B08:period preserve source, month and currency between mapping and settlement. B08:result shows review status and amounts by organization, service and center. B08:save requires deliberate confirmation with matching selection. Reuse the [Cloudscape table pattern](https://cloudscape.design/patterns/resource-management/view/table-view/) for filters above rows and aligned amounts. Omit bulk actions because one statement covers one selected scope. Use existing full-width responsive controls, keyboard focus and semantic tables in Korean, English and Arabic. Handle loading, unavailable, stale and save errors explicitly.

Check signed delivery and worker authorization, duplicate reads, exact totals, rule precedence, unmapped rows, revision conflict, repeat save and restart. Exercise the paired console in isolated Chromium with synthetic months on desktop and mobile. Independent finance and permission review precedes code and covers the resulting changes. Browser QA does not grant owner acceptance.

## Verification and handoff

- PASS for independent design review. The independent implementation reviewer initially blocked separate historical writes. The targeted re-review passed the single authenticated replacement and matching 1 MiB bounds. The failed publication regression preserves the preceding receipt. A ledger that has already advanced still invalidates stale evidence.
- PASS for focused Go tests in `./modules/focusread` and `./apps/api/cmd/hb-aws-connect` with `-run 'Test(ConsoleCostsBinding|ConsoleConnectionStatus|PrivateSettlement|ShowbackConnect|SourceRules)$'`, both API builds, Python `tests/focus_import/test_primary_console.py` (2 tests), the console owner workspace and service navigation tests (18 tests), and TypeScript checking.
- PASS in isolated Chromium. Synthetic October, November and December 2026 net amounts of 68.75, 78.75 and 88.75 USD saved after explicit recurring mapping. The January 2027 preview and scheduled explorer and billing inputs all showed 98.75 USD including a discount of 1.25 USD. Unmapped rows prevented saving. Switching months cleared confirmation. A restarted workspace returned the saved December version. An invalid currency blocked mapping until explicit recovery. The existing February 2026 demo remained open.
- Initial Claude Fable UI re-review held the Arabic caption. The private scope, version duplication, header alignment and connection clipping passed for Korean, English and Arabic at 375 and 1440 pixels. The Arabic day was detached from the saved UTC date at both widths. The timestamp in storage was intact. Owner acceptance and native terminology review remain open.
- No new live provider authentication, organization assignment to actual charges, background installation, closing or accounting integration was performed. The isolated tests establish local behavior only.

## Arabic saved date follow-up

On 2027-01-02 the owner reopened the Arabic caption on PR 1007 at 299d8af0 and authorized merge after verification. Keep the timestamp in UTC. Use the Arabic month name in RTL order and isolate the 24-hour clock and UTC marker together in LTR order. The machine-readable instant stays unchanged.

PASS in Chromium at 375 and 1440 pixels for a saved synthetic statement. The day, January and year stay together. The clock reads 22:38 UTC. English and Korean retain their previous display. No document overflow in any of the six renders. TypeScript checking passed. Claude Fable 5.2 independently cleared the Arabic display blocker on both widths and inspected the English and Korean mobile captions. No native-language or assistive technology acceptance is claimed.
