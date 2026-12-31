---
type: Design
title: Product evidence in Qwen Assistant
description: S04 diagnostics and verification
status: draft
ticket: HYB-572
updated: 2026-12-30
---

# Product evidence

[HYB-572](https://linear.app/myblueton/issue/HYB-572) records the owner's request for product drivers, forecast evidence, recommendations and risks. Base dcf39ec7. Root owns modules/focus_import/product_cost.py, cost_assistant.py and product diagnostics, apps/console/src/app product dashboard and analysis, their tests and wiki. Independent review covers arithmetic and model boundaries. Claude ui-designer leads composition if available.

For validated Q3 synthetic CSV (product_cost.py:30–63), append two signed USD micro-precision quantity effects per stream to product-v1. Multiply change in total quantity by previous month's quantity-weighted billed rate using exact ratios and half-even rounding. Attribute the residual monthly delta to effective rate including mix. This explains arithmetic, not operational causation. Sum only filtered streams. Never conflate historical scenario fields with drivers. Keep the October weekday projection and September holdout (product_outlook.py:25–39), best positive per resource and signed alternatives (product-analysis.ts:62–92). Show forecast change, error, fixed exposure by offer type, exclusions and rejection reasons. No writes or live prices.

Extend the local constrained selector (cost_assistant.py:54–88) with a single bounded batch of distinct anonymous stream profiles (dominant September driver, holdout error flag at 10%, positive offer or not, coverage status). Ask Qwen to prioritize a check per profile from a closed vocabulary. No names, amounts, CSV, raw questions or free model text. Reject malformed responses and irrelevant checks. Add optional diagnostic enum per stream, with deterministic evidence available offline and older reports marked unavailable. Model output cannot affect totals or purchase decisions.

Replace the one-line emphasis (ProductDashboard.tsx:328–453) with a full-width provider comparison and product drill-down following [Cloudscape](https://cloudscape.design/patterns/general/service-dashboard/static-dashboard/) summary hierarchy and [Carbon](https://carbondesignsystem.com/components/data-table/usage/) progressive disclosure. Avoid dense mobile grids and decorative borders. Verify reconciliation, signed alternatives, invalid model responses, scope changes, six-provider CSV, KO/EN/AR and desktop/mobile rendering. Owner acceptance remains separate.

Independent review identified zero September actuals. Only for positive actuals flag 10 × absolute forecast error ≥ actual. For zero actuals show signed USD error only, omit percentage and error-based guidance, and test zero and positive predictions. Claude CLI ui-designer inspected HYB-568 desktop and mobile renders and specified a neutral provider matrix with sticky labels, 44px controls, and four product sections stacking on small screens. The CLI did not load frontend-design. Root consulted both design references directly.

## Verification

On 2026-12-30, machine:mac_mini, the independent reviewer passed the revised zero-actual design. Initial change review found inaccessible middle choices and hourly advice for non-hourly offers. The final named cases use one constrained letter per profile and distinct annual and core guidance. The reviewer passed both fixes and checked the A–D mapping. Direct word selection in local Qwen had repeated usage across every profile. The final Korean upload produced 98 usage, 7 idle capacity, 6 rate, 6 coverage, 2 credit and 1 inventory checks. Qwen selects priorities. It neither computes money nor authors unrestricted prose.

Claude CLI ui-designer initially flagged Arabic sign placement and rounded corners. Explicit LTR numeric isolation, square surfaces, numeric alignment and mobile dividers were checked in Chromium. Bounded Claude re-review passed both blockers. The owner has not signed off on the rendered screens.

PASS on the HYB-572 working revision based on dcf39ec7. Python pytest ran 53 cases across test_product_cost, test_cost_assistant and test_group_cost. The console cost-assistant test file passed five cases. The production build passed with a bundle-size warning. Fourteen docs_format cases passed. Chromium uploaded 11,040 synthetic records through ProductIntelligence to a test bridge invoking the real Python uploaded function and local qwen3:0.6b. Verified 120 checks per language, 60 product options, provider links, filtered GCP scope and viewport overflow at 1440 and 390 pixels for KO, EN and AR. This component exercise did not run the authenticated Go gateway or a new full repository suite. No customer data, actual contract prices, deployment or purchase.
