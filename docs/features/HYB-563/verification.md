---
type: VerificationRecord
title: Go suite and cost assistant verification
description: Repository test coverage and synthetic cost analysis boundaries.
status: draft
ticket: HYB-563
updated: 2026-12-30
---

# Go suite and cost assistant verification

On 2026-12-30 KST the owner requested repository-wide Go validation, fixes for any failures, a result view and architecture. Root owns QA and documentation on mac_mini at 7da24dae. Run go test -count=1 -json ./... with isolated temporary output. Separate failed, skipped and untested cases. Investigate failures before defining fixes and obtain independent review for sensitive changes. Verify the console with synthetic inputs and inspect the calculation and model paths. Remove test data after verification.

## Correction design

Four guards fail after fac2a2f0. Root owns the following changes. Preserve the rating source ban on time and random functions by checking valid ISO periods with day 01 at both ends and adjacent integer month indices in modules/rating/rate.go. Cover rollover, leap February, missing and partial periods in monthly_test.go. Keep price and fee logic unchanged. For protected/source_test.go and receivables/aging_test.go allow only the existing internal/demostate codec import in democheckpoint.go, matching issuance/source_test.go with negative boundary tests. Update reconcile/run_test.go to require all 19 production files including democheckpoint.go in its numeric safety scan. Verify through focused tests and full rerun. Independent financial and tenant review required.

## Cost assistant architecture

```mermaid
flowchart TD
  A[Collected supplier costs] -->|Pinned query and snapshot| C[S04 cost assistant]
  B[Hanul synthetic CSV] -->|Browser compresses file| C
  C -->|POST query or scenario| D[Go schedule API]
  D -->|Authorized request| E[Python schedule worker]
  E -->|query| F[Verify supplier coverage and currency]
  E -->|scenario| G[Validate CSV and aggregate in memory]
  F --> H[Decimal cost and hourly commitment calculations]
  G --> H
  H -->|Non-demo queries and CSV uploads use fixed intent and categories| I[Local Ollama Qwen]
  H -->|Demo supplier queries use question text and categories| I
  I -->|Topic and diagnostic| J[Validated response]
  H -->|Amounts and forecast| J
  J -->|Go response and client checks| K[Cost summary and independent RI and SP estimates]
```

The [console](../../../apps/console/src/app/CostAssistant.tsx) sends either a pinned supplier query or the defined synthetic upload. The [Go handler](../../../apps/api/server/focus_schedule.go) checks authorization and request bounds before invoking the [worker](../../../tools/focus_schedule.py). The [upload parser](../../../modules/focus_import/group_cost.py) validates the three-month input and does not persist it. The [supplier path](../../../modules/focus_import/cost_assistant.py) verifies the selection again after inference.

Non-demo queries and synthetic uploads send only fixed intent and categorical signals to local Qwen. A demo supplier query sends the question text and categories. If unavailable, the numeric results remain available. The seven-day projection repeats the last seven days of a complete UTC series with no negative daily totals. The [comparison](../../../modules/focus_import/commitment_scenario.py) subtracts the full hourly obligation from displaced on-demand cost for each offer independently. The two alternatives cover the same pool and cannot be added together. No purchase or billing mutation occurs.

## Isolated screen evidence

PASS using the Korean S04 component in Chromium, the Python worker and local qwen3:0.6b. The July to September 2026 synthetic file has 23,000 rows from five subsidiaries. It produced USD 9,800,386.56 in total, a USD 766,102.08 seven-day projection and hypothetical period savings of USD 2,013,552.96 for RI or USD 1,437,264.96 for SP. The browser harness routed the request directly to the worker. Authenticated end-to-end navigation, customer records and real quotes were not tested.

## API server correction design

Root owns changes under apps/api/server. Reuse clock.go every with nil wake for invoice scheduling. Register both read-only scenario routes alongside query in the step-up inventory with no new reauthentication requirement and assert all 24 routes. Preserve admin, hold and CSRF checks. Verify closing schedule_issue has the same action, refusal and reasons as issue_complete, and check 16 commands. Make the contract replay fixture use a private directory so startup reaches the missing-parties check. Expect the documented default 100 percent enterprise transfer when comparing to legacy summaries, preserving the rest of the comparison. Distinguish internalRecord.publish calling sharedpool.NewRegistry's local Publish from integration publishing with an exact source guard and negative tests. Recheck each failure and all packages.

## Review and verification

Independent financial, security and contract review passed for both designs. Change review required separating demo question text from private inputs in the diagram and verifying the actual import path behind the shared pool publisher. Both corrections passed bounded re-review. The focused Go runs passed the four module packages, all seven selected server tests and the final two publisher checks. The new publisher guard uses the parsed import, constructor, receiver and selector together.

Initial uncached runs exposed four module failures and six server failures. A capacity-limited scratch volume also produced write errors. A later concurrent run failed TestVerifyHolderTiming under load. Keep its implementation and threshold unchanged and verify again with bounded package parallelism. Intermediate runs that stopped early, used incomplete storage or used earlier revisions are excluded from the final tally.

### Initial results before optional environments were configured

- PASS on mac_mini, Go 1.26.2 darwin/arm64, branch based on 7da24dae. Ran `go test -p 3 -count=1 -timeout 90m -json ./...` with temporary storage on a case-sensitive RAM disk. Enabled VMHISTORY_MEASURE, HB_DOCUMENT_CLIENT_QA_OUTPUT, HB_SERVICE_QUERY_SAMPLES, HB_DRAFT_CLIENT_FIXTURE, HB_RESULT_CLIENT_FIXTURE and HB_RESULT_AUTHORITY_CLIENT_FIXTURE. Exit 0. Of 118 packages, 112 passed and six have no tests. Including subtests, 9,216 passed, zero failed and 26 skipped. TestVerifyHolderTiming passed without threshold changes.
- UNVERIFIED optional checks include 21 browser cases, four pinned FOCUS replay cases and one customer usage engine case. The isolated S04 capture does not replace those checks. No race detector or physical disk crash-durability claim.
- PASS when overlaying the three incoming server Go files from 5589aa3d using `go test -overlay=<temporary-map> -count=1 -v -run '^(TestCostTraceMeasurement|TestCostTraceScope|TestSampleTenantLedger|TestIntegrationActorsAndEffectsAreConfined)$' ./apps/api/server`. This was a separate compatibility check, not the full suite on that later revision.
- PASS 14 documentation checks via `python3 -B -m unittest discover -s tests/docs_format` and `git diff --cached --check`. Verified the standalone Korean report tabs and embedded images in Chromium at 390 and 1,100 CSS pixels.

## Extended verification and S04 design

The owner reopened HYB-563 on mac_mini after the first review, requiring the optional cases, cleanup, improved cost assistant presentation and conditional merge. Root owns isolated fixtures, test setup, the S04 assistant and verification. Reproduce failures before scoped corrections. Use the pinned public replay, a synthetic engine profile and local isolated browser runners. Preserve all authorization, calculation and response checks. Verify desktop and mobile layouts in English, Korean and Arabic.

S04 cost assistant visual scope: use [Carbon table guidance](https://carbondesignsystem.com/components/data-table/usage/) for legible headers and a consistent numeric grid and [Cloudscape dashboard guidance](https://cloudscape.design/patterns/general/service-dashboard/static-dashboard/) for related summary groups. Avoid unnecessary table actions or dashboard configuration for a fixed comparison. Keep neutral dividers, square geometry and visible focus throughout the input, recommendation and results. Preserve native controls and equivalent KO, EN and RTL Arabic behavior.

Claude CLI ui-designer was invoked with the prior synthetic capture and frontend-design instructions. It reported insufficient balance and provided no design or visual sign-off. Root proposes full-width neutral entry and quote groups, a separate Qwen recommendation, a three-month total beside the affiliate table, proportional monthly bars for nonnegative totals only, and paired cost comparisons that retain explicit loss labels. Use a common zero-based scale, exact original amount strings, and visual-only bars hidden from assistive technology. Stack groups on mobile, preserve the question, consent, rate fields, display order, and logical RTL layout. No new monetary calculations or permission changes.

The console style checks also flagged the ERP guide's raw 600 weight. Use the equivalent shared strong weight token. The desktop assistant uses the canonical dark header background token. Compact numeric cells and wrapped affiliate names keep all three monthly columns visible on phones. Preserve scroll for longer values.

### Integration and independent review

- PASS for the S04 design and source changes against b84a1d84. The independent reviewer checked monetary values, loss labels, input validation and permission boundaries. The reviewer inspected Korean desktop and phone captures and the Arabic phone capture. Owner visual acceptance remains separate.
- Incoming main c33790f1 added two calls to the removed invoice timer and a seventeenth closing command. Keep the shared one-second timer with no extra wake channel for automatic issuance and dispatch, and retain the automation permission check in the catalogue test. Independent source review of the scheduler and closing test integration at 6f130232 passed. The console test also identified three literal type declarations in the incoming administrator guide. Use the shared 16 px and strong weight tokens.
- Chromium rendered S04 at 1,320 and 390 CSS pixels in Korean, English and Arabic without page or affiliate table overflow. The Korean run used the 23,000-row synthetic CSV, the Python worker and local Qwen3 0.6B. The other layouts reused that response. This isolated component exercise included failure and retry handling. It does not verify a signed-in portal session.
- The pinned FOCUS replay used 5,488,359 public source rows and SHA-256 7275f24909840c81a22df03e0ff2f19dc664ed506ff334657daf6353171c462a. The usage gateway used two synthetic tenants, a read-only SQLite profile and Python Projection preflight and consumption. This covers the Go gateway, paging, export and revocation with that profile. It does not certify a PostgreSQL or ClickHouse deployment.
- The server clock guard caught a direct ERP timeout. Use the common deadline helper and verify the existing 25-second limit. The governance guard caught a direct installation check. Use explainRight for the same active human, action, workspace, timestamp and delegation exclusion. Neither guard was relaxed.
- Reproduced loss of the Chromium response body in the approval journey. Keep the actual upstream response bytes by request identity before fulfilling the route and check them with the matching browser response, retaining HTTP, row, detail and focus assertions. Independent review of both clock and browser changes and the subsequent governance correction against 6f130232 passed.

### Final integrated verification

Main eaccf6c4 integrated the same guide tokens and changed the cost navigation and enterprise invoice names. Three assertions still expected the old search template and chargeback terms. Check the screen label, search terms, B03 alias and screen ID in sequence, and use the enterprise I01 and B08 wording in the [product glossary](../../ui/terminology/product-glossary.md). MSP and group expectations remain unchanged.

The new TestAutomaticOdoo case used a disposable Odoo 19 installation, PostgreSQL 16.4 on a private Unix socket, loopback TLS and the repository hb_connect module. The USD fixture verified submission, status-only recovery, separate finance approval and the same posted move ID with a number. After the authority change, repeat on a fresh database. Both runs passed. No external ERP or live documents were involved.

- PASS on mac_mini, Go 1.26.2 darwin/arm64, integrated with eaccf6c4. Enumerate with `go list ./...` and run `go test -json -count=1 -p 2 -timeout 90m` for the 117 non-server packages. Run the server with exact anchored `-run` expressions in five ordinary groups, three Chromium groups and one Odoo group. Compare all top-level server run events to the compiled test list. All 2,855 entries ran once. Across all 118 packages, 112 passed and six had no test files. All 6,557 top-level tests passed, totaling 9,292 including subtests. No failed or skipped tests. All previously optional cases passed, including 21 Chromium journeys, four replay checks and one usage gateway check.
- PASS on `npm test` in apps/console with Go wire samples and draft, authority and ERP result fixtures. All 2,494 tests passed with zero skips. Type checking and production build passed with a large chunk advisory. All 14 documentation checks passed. The four local report tabs and embedded images passed at 390 and 1,100 CSS pixels.
- Stopped the isolated services and removed the temporary databases, public replay download, test logs, dependency copy, build output, virtual environments and RAM disk. Kept the requested report, screen captures and architecture diagram outside Git.
