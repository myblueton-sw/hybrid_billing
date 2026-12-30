---
type: Review
title: Qwen Assistant post-merge review
description: Deadline and offline ranking findings on the HYB-572 integration
status: draft
ticket: HYB-573
updated: 2026-12-31
---

# Qwen Assistant post-merge review

[HYB-573](https://linear.app/myblueton/issue/HYB-573) records the owner's requested re-review of [PR 996](https://github.com/myblueton-sw/hybrid_billing/pull/996). Scope is the merged behavior at 8f82886e51793142c02a1185341f6339aed1d10f on machine:mac_mini, 2026-12-31 KST. Root owns the report. Independent source review and root reproduction found two unresolved issues. The merge tree matched the precomputed integration tree. Both wiki changes survived. No runtime changes in this report.

## High priority — budget for optional inference

[Product analysis](../../../modules/focus_import/product_cost.py#L99) runs two classification calls and one diagnostic batch. [Each socket timeout](../../../modules/focus_import/cost_assistant.py#L61) is eight seconds. The [gateway](../../../apps/api/server/focus_schedule.go#L234) shares [24 seconds](../../../apps/api/server/clock.go#L143) across waiting, process startup, computation and model access.

On the six-provider sample, replace the selector in an isolated process with a 7.95-second delay for each call, returning valid choices twice and then no diagnostics. The Python analysis took 24.10 seconds. This demonstrates budget exhaustion. An HTTP 503 through the authenticated gateway was not directly observed. The normal local Qwen run through tools/focus_schedule.py completed in 2.18 seconds with 120 resource checks.

Use a shared inference deadline within the remaining request budget and reserve time to return calculated results. Verify slow connections through the authenticated gateway with queued requests and ensure no model output can change amounts.

## Medium priority — missing question intent

[Focus selection](../../../modules/focus_import/cost_assistant.py#L26) returns no focus on model failure. [Ranking](../../../apps/console/src/app/ProductBrief.tsx#L310) and its [label](../../../apps/console/src/app/ProductBrief.tsx#L376) default to savings. In Chromium, ask for a next-month forecast in Korean using the same 11,040-row sample. The online report ranks highest forecast. With the selector returning no result, the heading switches to highest savings. EC2 leads both on this sample, so the selected product alone hides the change.

Preserve deterministic question intent independently of model availability or expose an explicit ranking control. Verify offline forecast, cost and savings questions with different leaders, stable totals and visible model status.

## Verification limits

PASS for 53 Python tests in test_product_cost, test_group_cost and test_cost_assistant and five console cost-assistant tests from the merged tree. The isolated test archive initially lacked imported tools. Rerunning with the tools directory restored passed. The Chromium check rendered ProductDashboard from the merged source with online and simulated offline responses. No full Go suite, production access or new owner visual acceptance.

## Owner extension and implementation plan

On 2026-12-31 the owner extended HYB-573 and PR 999 to correct both findings, run every Go test without skips, merge on green and clean up generated artifacts. The report above describes the pre-fix revision. Root owns the schedule gateway, product-v1 inference, offline ranking, focused tests and affected wiki pages. Independent review covers the deadline and contract.

Pass the existing request deadline as a trusted process environment value from apps/api/server/focus_schedule.go for scenario jobs only. Never accept budget input from CSV or JSON. In modules/focus_import/product_cost.py and a scoped Python helper, compute the baseline on the calling thread. Bound optional local model work across all three calls with a single 12-second wait capped by the remaining gateway time minus a two-second return reserve. If time is exhausted, skip inference. Keep late results isolated from the response and stop initiating subsequent calls once expired. Do not extend the 24-second limit or change authentication. Handle missing local model and malformed responses as unavailable.

Keep model focus and diagnostics nullable. Add a separate deterministic ranking field from the same private keyword rules for forecast, cost, operational savings and commitment questions. Honor valid model intent when available and handle older responses in ProductBrief.tsx. Preserve all money, coverage, currency and authorization logic. Verify deadlines with slow calls through a gateway fixture, fallback and response isolation, multi-language ranking, model availability, console build, wiki and complete Go inventory. No deployment or customer data.

Full console verification also exposed three design-system failures in the HYB-572 product-brief.css panel. Use existing type, spacing and sticky tokens, preserving the original text and spacing sizes. Do not change test allowances. Verify the sticky heading and all three locales.

The full suite additionally exposed an unregistered pair of grant call sites in merged demo_odoo.go:78 and demo_recurring.go:107. Both require issuanceDemo (SeedSample, DemoGrants and DemoIssuance), explicit local ERP configuration and a checkpoint before granting. Keep runtime permissions unchanged. Register only those exact file, function and method tuples in revocations_test.go, pin one call apiece and check the issuance guard rejects before each grant. Keep the global unknown-site and missing-site checks. The same console type check also identified a literal regular weight in recurring-invoices.css. Replace it with the matching token without changing the weight.

## Resolution and re-review

On 2026-12-31, machine:mac_mini, the independent reviewer passed the design. The first change review identified a delayed-consumer race. Rechecking the monotonic deadline immediately after dequeue prevents a late result from changing the report. A controlled-clock test exercises that path. Bounded re-review passed. The reviewer confirmed both demo grant scopes and passed the exact site and early-return checks. A token re-review identified an unintended stacking change. Using the raised token preserves the original value of one. Bounded re-review passed. No grant, purchase or deployment behavior changed.

An authenticated Go scenario request through a disposable test overlay used the real Python upload handler and the 11,040-row sample. The test set an eight-second parent deadline, delayed the selector by 30 seconds and verified entry into inference. The request returned HTTP 200 with the unchanged total and forecast ranking. The final Go invocation took 7.013 seconds including setup. The test-only overlay was outside the repository. Normal local model operation and simulated unavailability were checked separately. Chromium rendered forecast, cost and savings rankings in Korean, English and Arabic at 1440 and 390 pixels. All 18 combinations retained the correct heading, sticky labels and viewport fit. No owner visual acceptance inferred.

Full Go verification used uncached package runs, disjoint server batches and complete reruns of failed parent tests. The console build was initially missing for the invoice settings and country tests. Both passed after the build. Document browser preparation timed out during development server reloads and passed in an isolated rerun. The corrected grant-site check passed. The union of actual passing test names matched all runs, including every failed subtest and all 2,867 server test names. PASS for 6,570 unique top-level Go tests and 9,305 including subtests. No individual skips. All 118 packages were accounted for, 112 with tests and six confirmed by go list to have no test files. The 27 environment checks included pinned FOCUS replay, Chromium, an isolated PostgreSQL, ClickHouse and SeaweedFS customer usage gateway, and automatic Odoo 19 dispatch with separate finance approval and API readback.

PASS for all 2,499 console tests with generated Go fixtures and zero skips, 61 focused Python cases, 14 document format tests and the console production build with the existing chunk-size warning. The initial test for decimal formatting was corrected to compare the billed amount numerically. The model returned 120 checks in the online sample. Only the synthetic installation on macOS was tested.

After the full run, main advanced to b40cf7f7 (PR 1000). The two wiki ticket headers were resolved with both bodies retained. Its only Go changes were in demo_recurring.go, demo_recurring_dispatch.go and demo_recurring_test.go. The integrated tree passed 24 targeted Go cases including the one new TestRecurringStatusFairness, with no skips. Across the full run and integration checks, 9,306 distinct Go tests including subtests passed. The integrated console rerun passed all 2,499 cases without skips and the production build passed. No second full run of unaffected packages is claimed.
