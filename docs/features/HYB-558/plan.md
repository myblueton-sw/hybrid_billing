---
type: ImplementationPlan
title: Qwen in the cost explorer
description: Scope and verification for a read-only cost assistant.
status: draft
ticket: HYB-558
updated: 2026-12-30
---

# Qwen in the cost explorer

On 2026-12-30 KST the owner requested Qwen analysis, forecasts and commitment and other savings options for each cost source. [HYB-558](https://linear.app/myblueton/issue/HYB-558) on mac_mini starts at d5d50e0a, using the HYB-555 baseline at 13027c04. Root owns integration, tests, documentation and QA. Independent reviewer covers money, data, tenancy, permissions and API. Claude UI designer leads S04 composition. Root owns terminology with independent copy review. No purchases, writes, remote model, customer data, deployment or merge.

## Scope and contract

Use the actual selected source in S04 (apps/console/src/app/CollectedCosts.tsx:153-205), since A01 remains pending (docs/wiki/menus.md:131). Add an explicit question field and submit action in S04:schedule:assistant only, reset on selection, revision, refresh or session change. Show loading, unavailable, retry and evidence in KO, EN and AR. Leave B08 untouched. Owner screen acceptance pending.

Extend the existing authenticated POST focus-schedule/query in tools/focus_schedule.py:24. Extract optional assistant object with only question (trimmed 1–300 characters, no controls). Reject invalid input. Reuse execute unchanged (modules/focus_import/charge_query.py:193), single receipt pinned by revision and exact UTC window, BilledCost, one BillingMonth and BillingCurrency, daily buckets, ServiceName groups, no details or additional filters. Existing scope, overlap, archive, workspace, admin and CSRF checks apply before reading, authorization rechecked before response (apps/api/server/focus_schedule.go:131,181-259). Recheck query release vector after inference. Require one complete supplier partition, matching currency and exact group and bucket reconciliation. Reject estimates and missing basis. Revalidate displayed sum and source revision in UI. No persistence.

Compute exact decimal results at precision 100. Identify largest positive service cost and first/last day change only for comparable contiguous days. Offer next seven days at trailing seven-day total only when all seven consecutive UTC day buckets fall fully within the receipt, end exactly at its midnight boundary, are nonnegative and have complete values. This is a charge-start scenario, not a complete usage guarantee. Withhold for gaps or credits. No FX or invoice claim. For savings, suggest checking scheduling, utilization and storage lifecycle before commitments. For RI or Savings Plans require eligible hourly demand, existing coverage, rates, fees and terms before quoting savings. No fabricated savings figures.

Opt-in via explicit submit. Only in synthetic demo send question (warn against sensitive input), positive service share band and trend/forecast availability flags to fixed loopback Ollama qwen3:0.6b, no source strings or amounts, redirects, proxy, history or tools. Outside demo use deterministic analysis only. Bound body, timeout and output. Model selects ordered focus from an allowlist of cost, forecast, commitments or operations. Render server facts and fixed localized guidance only. Unavailable or invalid output visibly falls back. No raw generated text. Root owns modules/focus_import/cost_assistant.py, tools/focus_schedule.py, tests/focus_import/test_cost_assistant.py, CollectedCosts and adjacent assistant component/tests, relevant wiki, design guides, glossary and this folder.

## Validation

Exercise actual synthetic collection, missing data, stale revision, duplicates, mixed units, generated exact amounts, model failure and live synthetic inference. Run existing authorization and scope tests, console typecheck, component logic, documentation and wiki checks. Record review and residuals. No change to JEV or environment provenance required.

## Review corrections

Independent review requested two changes. Superseding the credit rule above, all calculations use net daily billed cost including embedded credits. Any negative daily net suppresses the scenario. Clearly disclose embedded credits and test both cases. Require contiguous full UTC dates spanning the selected receipt for change and forecast. Preserve exact day evidence.

The existing response adds assistant only on request, with focus (cost, forecast, commitments, operations or null on fallback), top (positive group or null), change and nextSeven (decimal strings or null), month and question-independent source evidence in partitions and releases. Preserve existing Hold errors (400 invalid, 409 conflict) and generic unavailable. Capture the daily query snapshot then repeat execute with that snapshot after model selection to detect changes before returning, preserving final Go authorization. UI pins snapshot to the initial daily query and checks single release connection/revision/start/end, month, currency, exact expected total, groups and buckets against the displayed source query. Errors clear results. No model input outside demo.

## Implementation and visual scope

The two corrections passed bounded independent re-review before code. The isolated branch fast-forwarded to c99b6fb6 including HYB-555 without changes to the affected code. Explicit commitment terms prioritize commitments following valid model output because local inference sometimes misclassified RI. Qwen orders topics, with deterministic results and advisory text. Outside the sample, use a fixed overview request without a free-text prompt.

S04:schedule:assistant follows the service table. A question of up to 300 characters, Analyze and Retry share one form. Evidence changes clear results. No conversation history. The [Cloudscape prompt input](https://cloudscape.design/components/prompt-input/) groups question and send. Adopt this grouping with local controls, retaining the source table and avoiding a separate chat overlay. The Claude CLI ui-designer reviewed the existing isolated desktop EN and mobile KO renders and proposed a full-width section with a neutral divider, 48rem form, counter and two-column results collapsing below 820px. Initial API credit failure recovered through the signed-in CLI. The follow-up compared six synthetic isolated KO, AR and EN renders at 390 and 1280 and passed the assistant section. No owner confirmation, native acceptance or full shell verification. Existing mobile amount spacing and Arabic window order outside this section remain open.

## Evidence-based next check

Extend the response with assistant.check, null on fallback. In demo only, a second constrained Qwen selection chooses one applicable diagnostic for the selected focus using only the same coarse flags and focus, never names or amounts. The server permits concentration review only if a service accounts for at least half of positive net service sums, change review only on a nonzero comparable endpoint difference, history review only when the forecast is missing, baseline review only for a valid repeat scenario. Always offer a rate versus quantity check. For commitments allow a coverage check, for operations a utilization check. No new estimates, storage or authority. One short additional local call within the existing outer timeout, followed by snapshot revalidation. Show the chosen check with server evidence in localized copy, never model prose. Recognize RI and SP with Korean suffixes. Verify allowed and denied choices, evidence boundaries, fallback, and local synthetic inference. Same files and reviewer.

## Verification and handoff

2026-12-30 KST, mac_mini, macOS arm64, c99b6fb6 plus the HYB-558 working diff. PASS independent review of financial logic, tenant binding, API, data and technical wording. The next-check design and implementation passed bounded independent review including KO, EN and AR mobile copy. Explicit RI and SP recognition now handles Korean suffixes. Final model selection remains fallible and all result topics stay visible.

- PASS Python 3.13 with the pinned console service dependencies, `python -m pytest -q tests/focus_import/test_{cost_assistant,charge_query,report_query_contracts,schedule,scheduled_connections}.py` (84 tests, including 100 generated seeds). The schedule query, owner binding, no-AWS and source guards passed via targeted Go server tests on the original base. The full server suite was not run.
- PASS synthetic Cloudflare receipt via Python isolated mode and tools/focus_schedule.py with local Ollama qwen3:0.6b. Four prompts prioritized commitments, forecast, operations and cost respectively. Recommendations included checking coverage, missing history and service concentration. One day produced no forecast. No hosted inference or real account.
- PASS console npm run build with large chunk warning and the assistant evidence test. FAIL combined contrast, style and assistant run via tsx (22 of 23 passed). The sole duplicate declaration failure in customer-invoices.css reproduced on clean c99b6fb6 (21 of 22 passed). No edits to customer portal CSS.
- PASS isolated Chromium fixture of CollectedCosts with synthetic network responses, 390 and 1280 CSS pixels in three languages, no horizontal overflow. Full application and owner browser acceptance UNVERIFIED. No production usage, real savings calculation, automatic changes or owner FIX.
- PASS documentation format suite (14 tests). Changes are for review only. Keep the issue open for owner verification and authorized integration.
