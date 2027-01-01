---
type: Reference
title: Hybrid Billing source wiki
description: Technical overview, document guide and source paths for console and API contributors.
status: draft
ticket: HYB-573
updated: 2026-12-31
---

# Hybrid Billing source wiki

New to the repository? [Build the application and run the local demo](install-and-build.md), then [follow a sample charge](../../README.md#review-a-customer-bill).

Start with the [menu reference](menus.md) to find a screen by its Korean or English name. Use the [module index](modules.md) to locate the code for a business rule. This wiki covers the tracked source tree on `origin/main` at the revision below, including supporting tools. It groups files by responsibility.

## How the system fits together

The [React and TypeScript console](../../apps/console/package.json) presents work by audience and operating profile. The [Go API](../../apps/api/cmd/hb-api/main.go) configures the HTTP server, data directory and source reader settings. Its [handlers](../../apps/api/server/) connect requests to domain operations. The [Python local FOCUS service](../../modules/focus_local/http_service.py) provides a separate path for local source data.

A supplier cost can enter through [FOCUS import](../../modules/focus_import/). [Normalization](../../modules/normalize/) maps input data, and [reconciliation](../../modules/reconcile/) compares records. [Allocation](../../modules/allocation/) splits costs. [Rating](../../modules/rating/) applies pricing to derive charges. A cost, a customer charge and an issued invoice answer different questions. Check [issuance](../../modules/issuance/) for a document and [ERP observations](../../modules/erpledger/) for downstream results. These are investigation paths. A given deployment may use only some of them.

With the scheduler enabled, the [primary demo](menus.md#msp-billing-from-scheduled-demo-deliveries) uses one verified four-month USD source for MSP, enterprise, group and personal views. Each profile allocates the same amounts independently. Adding their totals would count the same costs four times. See the [common basis](../../apps/api/server/demo_portfolio_basis.go). The [scheduled account view](../../apps/console/src/app/CollectedCosts.tsx) shows provider costs. The [pricing preview](../../apps/console/src/app/PortfolioMeter.tsx) compares estimated charges before settlement. The local demo ledger stores saved pricing and issued documents. A fresh checkout does not include the operator’s saved months.

For a [paired primary AWS account](install-and-build.md#primary-aws-account-in-the-private-console), the common scheduler checks verified current files. The private console uses signed service totals for [internal monthly statements](menus.md#personal-monthly-settlement). Private scheduled results omit sample product scenarios and the separate EC2 upload calculator.

## Trace a monthly bill

| Question | Console path | Implementation |
| --- | --- | --- |
| Which months have runs? | Billing → Bill runs, `#/billing-runs` | [List and detail client](../../apps/console/src/modules/calculation/pages/billing-runs/runs-api.ts) reads [GET /api/v1/bill-runs](../../apps/api/server/billrunread.go). Follow the next cursor for more results. |
| What blocks a close? | Open `#/billing-runs/<YYYY-MM>`. Select a contract with `?row=<contract>`. | [Month view](../../apps/console/src/modules/calculation/pages/billing-runs/MonthPage.tsx) uses period details. Check run blockers and close readiness separately from each row's status and hold reason. [Status derivation](../../apps/api/server/billrunstatus.go) |
| Where did a charge come from? | Open `#/billing-runs/<YYYY-MM>/<contract>`. | [Explanation client](../../apps/console/src/modules/calculation/pages/billing-runs/explain-api.ts) supplies the contract identifier to [GET /api/v1/bill-runs/{period}/customers/{id}](../../apps/api/server/billrunexplain.go). Compare amounts within each currency. |
| Who can close the month? | Closing (U02) shows progress. Bill runs (B08) contains the close actions. | The [screen specification](../ui/screens/B08/spec.md) separates proposal and approval between two people. Trace [controls](../../apps/console/src/modules/calculation/pages/billing-runs/CloseActions.tsx) and [server checks](../../apps/api/server/billrunclose.go). |

In the sample administrator’s MSP view, **All operations tools** keeps the portfolio month and common filters. Compare customer allocations, settlement and issued amounts with **Reconciliation → Odoo entries**. Separate exercises have their own records and an explicit return link.

For multiple customers, use [recurring MSP issuance](install-and-build.md#manage-the-schedule-in-connections) to follow an approved contract schedule from a locked allocation through independent finance posting. For invoices already issued manually, use **Invoice schedules and Odoo → Manual invoices** to request a separate transfer for a closed month.

To follow a sample invoice into accounting, use the [local Korean Odoo demo](install-and-build.md#manage-the-schedule-in-connections). The two schedule operators and the finance reviewer can compare the invoice and posting references without changing portfolio settlement.

## FOCUS requests during a trust hold

While the workspace is on hold, the [schedule handler](../../apps/api/server/focus_schedule.go) refuses POST requests for schedule actions and queries on both regular and demo routes. The [demo collection handler](../../apps/api/server/demo_collection_http.go) also refuses POST requests to change the collection or cycle. These checks return permission denied for an otherwise authorized request. They do not cancel work already admitted. Resolve the hold before retrying and check the current revision first.

## Verify an invoice tax split

The [integration record](../features/HYB-556/design.md) covers controlled fixtures. The server needs an injected resolver and journal. No live jurisdiction or external ERP connection is enabled.

The [offline tax calculator](../../modules/invoicetax/) tests synthetic inclusive and exclusive quotes separately from live billing. See the [calculation rules](../features/HYB-547/design.md) for rounding boundaries and unresolved tax. It has no API, demo or issuance integration.

The [internal invoice tax check](../../apps/api/server/invoicetax.go) revalidates sample charge evidence and checks supplier amounts separately from the customer quote. It requires approval view and candidate cost access. The [step B design](../features/HYB-548/design.md) covers fixture limitations. The check has no public endpoint and does not alter issued documents.

The [synthetic discount calculation](../../modules/invoicetax/discount.go) runs after sample charge reconciliation and before invoice tax. Only explicitly eligible lines participate. See the [allocation design](../features/HYB-549/design.md) for document boundaries and rounding. This check does not change live bills.

The [synthetic tax approval](../../apps/api/server/invoicetaxfreeze.go) requires a current approved charge and separate confirmation of the tax snapshot. The [design](../features/HYB-550/design.md) explains why evidence changes or insufficient gross coverage block use. The private sample coordinator has no HTTP endpoint or live issuance path.

The [sample self-issuance adapter](../../apps/api/server/invoicetaxissue.go) uses the latest confirmed [tax snapshot](../../apps/api/server/invoicetaxfreeze.go) after the private sample host attempts to open its journal. It holds external drafts when evidence is unavailable. The [HYB-551 design](../features/HYB-551/design.md) describes the limits of this in-memory experiment. No production route enables it.

The [sample ERP preparation path](../../apps/api/server/invoicetaxerp.go) checks a separate tax approval when the private sample journal is enabled. It checks the rated quote before deriving the approved net and tax for the ledger. This [experiment](../features/HYB-552/design.md) stops at preparation. It does not send an invoice or apply an external result.

In the [sample ERP tax workflow](../features/HYB-553/design.md), a private adapter records the accepted document and its reported gross before review. A timeout leaves the sale reserved. A corrected receipt needs a recorded investigation and new independent approval. The host must reopen its journal before use. Lost in-memory ownership blocks automatic resumption.

For a partial invoice credit, follow the [tax correction rules](../features/HYB-554/design.md). The sample server checks the remaining net and tax for each original component and reserves one correction at a time. A replacement carries only eligible balances.

## When a menu behaves differently

1. Check the [registered screens](../../apps/console/src/planning/registry.ts) and [route resolver](../../apps/console/src/planning/routing.ts) for the path, audience and viewable set. [Service navigation](../../apps/console/src/app/service-ia.ts) supplies the sidebar order and profile-specific names.
2. Inspect [screen selection](../../apps/console/src/app/live-screens.ts) for session, object and query conditions. For example, S06 with a signed-in user and an object selects input review. Without an object, a signed-in nonlocal request selects reconciliation.
3. Check [render order](../../apps/console/src/app/ScreenBody.tsx). An admin interim panel takes precedence even when a component exists, as on B11. Other branches can select [grouped screens](../../apps/console/src/app/RemainingScreens.tsx) or the [candidate workbench](../../apps/console/src/planning/CandidateWorkbench.tsx). A registered path alone gives no assurance of a working write.
4. Inspect the [session client](../../apps/console/src/service/api.ts), page-specific request and [server API descriptions](../../apps/api/server/openapi.go) before attributing a result to the backend.

## Supporting source and documents

| Location | What it answers |
| --- | --- |
| [Console entry](../../apps/console/src/main.tsx), [shared code](../../apps/console/src/shared/), [profiles](../../apps/console/src/profiles/), [extensions](../../apps/console/src/extensions/) | Where does the app start, and which shared controls, profile modules and extensions can it use? |
| [Demo loader](../../apps/api/cmd/hb-demo-load/), [loader code](../../apps/api/demoload/) | Where does prepared sample data enter the API? |
| [Contracts](../../packages/contracts/), [numeric primitives](../../packages/primitives/), [migrations](../../migrations/) | Where are FOCUS and onboarding artifacts, exact arithmetic and local schema changes? |
| [Local verification stack](../../deploy/local/verification/compose.yaml), [tools](../../tools/), [tests](../../tests/) | Where are local dependencies, data utilities, QA drivers and cross-module fixtures? Go and console tests also live beside their implementations. |
| [Planning](../planning/), [architecture](../architecture/), [contract documents](../contracts/) | What was requested, how are responsibilities divided and what behavior is specified? |
| [UI specifications](../ui/screens/), [design guide](../design-system.md), [shared assets](../../packages/design-system/), [reference notes](../../design-system-reference/) | Which screens have specifications and where do visual conventions come from? |
| [Feature records](../features/), [reviews](../reviews/), [validation](../validation/), [handoffs](../handoff/) | What changed on a ticket, what was checked at that revision and what remained open? |
| [Operations](../ops/), [contributing](../../CONTRIBUTING.md), [ticket tooling](../../scripts/), [licensing](../../LICENSING.md) | Where are installation notes, contribution steps, issue tracking and rights guidance? |

This reference describes source and documented intent. It does not certify deployment, browser acceptance, permissions in a particular workspace or live financial outcomes.

Source snapshot [1be2e7a6](https://github.com/myblueton-sw/hybrid_billing/tree/1be2e7a6f51c8a25784eeb04063d5858545fd959) · [HYB-539](https://linear.app/myblueton/issue/HYB-539). Runtime behavior remains UNVERIFIED.

## Ask about one collected source

In the scheduled [cost explorer](menus.md), authorized administrators select a verified delivery, billing month and currency. The [cost assistant](../../apps/console/src/app/CostAssistant.tsx) submits a pinned daily BilledCost query through the existing schedule API. No new permission is granted. The [analysis module](../../modules/focus_import/cost_assistant.py) computes exact net amounts. Forecasts assume the last seven days repeat. Daily or sparse deliveries often lack sufficient history.

For optional local analysis run Ollama with `qwen3:0.6b` on the API host at 127.0.0.1 port 11434. The model selects a topic and diagnostic. A non-demo request uses a fixed intent and categorical signals only. Demo receipt questions reach the local model as typed. Use no personal data. The server calculates money even if the model is unavailable.

For AWS EC2, enter one eligible SKU, region, term, quantity and no-upfront all-in hourly quotes. Verify scope, unused demand and fees before confirming. The comparison charges every hour of the receipt, applies each offer separately and excludes existing commitments. It requires a single identified subaccount, uniform on-demand prices and hour-aligned usage. Missing hours count as zero only under the completeness assumption. Estimates are conditional and do not authorize a purchase.

## Product cost analysis

Sign in as an authorized administrator with the scheduler enabled as described [below](#three-month-group-upload). Open `#/source-data?schedule=1` on localhost or HTTPS. Under **Product cost analysis**, select **Download sample CSV**, choose the saved file and select **Analyze**. Use synthetic data only. This version accepts the [sample layout](../../apps/console/src/app/product-sample.ts) for July through September 2026 UTC in USD. It sends a compressed file to the scheduled scenario endpoint, separately from supplier collection. No import or invoice is created.

The sample covers ten affiliates and ten products each for AWS, Azure, GCP, OCI, Alibaba and VMware. Filter the dashboard and expand a product for details. The October forecast uses the median weekly trend for each weekday over all 92 days. Compare the September estimate from July and August with actual September costs. The signed error uses the actual amount as denominator.

In **Compare providers**, select the leading product under a provider or choose any filtered product in **Product analysis**. Cost questions rank absolute September changes, forecasts rank October cost and savings questions rank positive modeled savings. The usage effect values each resource's quantity change at the preceding month's weighted average billed rate. The remainder is the effective rate effect, which may include discount changes. These figures do not establish operational causes. Check peak days against usage records.

Review the September backtest before using the October projection. An absolute error of at least 10% of positive actual cost prompts a demand review. No percentage is shown for zero actual cost. Compare each resource's offers independently. Unused hours, prepaid balances, minimum licensed cores and overlapping coverage can reduce savings. Qwen prioritizes checks from anonymous categories. The application calculates amounts and displays localized guidance, including exclusions, even when the local model is offline.

When the model is offline or exceeds its time budget, **Calculated analysis** uses the question category to rank the same filtered products. Forecast questions rank October estimates, cost questions rank the magnitude of the September change, and savings or commitment questions rank modeled savings. The model receives a normalized intent instead of the original question. Missing model checks do not remove the calculated figures. If the upload or calculation itself times out, retry the upload.

Sort by October savings and expand a product to see every modeled commitment, paid quantity or budget and net cost. The [policy table](../features/HYB-568/plan.md#policy-evidence) lists the ten matched products and synthetic one-year offers. Unsupported resources and mixed coverage stay at forecast cost. A dash means no eligible comparison. Zero means no positive alternative. Compare negative savings before committing. Monthly estimates assume uniform use within each day and separate resource scopes. The July–September repricing and usage reduction scenario is independent. Do not add those savings to October. Qwen selects a diagnostic from categories. All amounts are calculated separately.

## Three-month group upload

1. Use the [local installation](install-and-build.md) with the scheduler enabled. Pass absolute paths for `-focus-python` and `-focus-schedule` (the latter points to [tools/focus_schedule.py](../../tools/focus_schedule.py)) to hb-api. Use a signed-in authorized administrator.
2. Run `python3 tools/group_cost_csv.py hanul.csv` in the repository root with Python 3.13. The [generator](../../tools/group_cost_csv.py) creates a new CSV and refuses to overwrite. It uses fictional Hanul Group accounts and a FOCUS-style subset, not a provider export or conformance claim.
3. Open `#/source-data?schedule=1` in Cost explorer. Expand **AWS EC2 · RI and Savings Plans calculator**. Choose the file and review the question and assumed prices. Analyze sends the selected file compressed to POST on the schedule route ending in `/scenario`. Use a secure browser context such as localhost. This submission is separate from the tab-only private preview.
4. The template has 23,000 ordered records for five affiliates in July through September 2026 UTC. Keep the identifiers, timestamps and row order intact. Quantity times x_BilledUnitPrice must equal BilledCost. The server checks the template and returns aggregates without storing the CSV. Neither invoice nor ledger changes. Only categorical signals and fixed intent reach local Qwen.
5. Compare the three-month alternatives. The example assumes a shared 2,900-instance pool, one-year hypothetical RI and SP rates of USD 0.62 and 0.71 per instance-hour respectively. SP commits to USD 2,059 per hour. Switching term requires a corresponding rate change. The model does not fetch prices. See the [contract and verification](../features/HYB-558/plan.md).

## Customer invoice styles

The [customer invoice stylesheet](../../apps/console/src/modules/customer-portal/pages/workspace/customer-invoices.css) uses the shared input border for invoice search and the 20px, 16px and strong type tokens for the unavailable notice. Run the [token guard](../../apps/console/src/shared/style-tokens.test.ts) when changing these styles.
