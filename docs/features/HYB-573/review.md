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
