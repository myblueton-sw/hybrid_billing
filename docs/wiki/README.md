---
type: Reference
title: Hybrid Billing source wiki
description: Technical overview, document guide and source paths for console and API contributors.
status: draft
ticket: HYB-539
updated: 2026-12-28
---

# Hybrid Billing source wiki

New to the repository? [Build the application and run the local demo](install-and-build.md), then [follow a sample charge](../../README.md#review-a-customer-bill).

Start with the [menu reference](menus.md) to find a screen by its Korean or English name. Use the [module index](modules.md) to locate the code for a business rule. This wiki covers the tracked source tree on `origin/main` at the revision below, including supporting tools. It groups files by responsibility.

## How the system fits together

The [React and TypeScript console](../../apps/console/package.json) presents work by audience and operating profile. The [Go API](../../apps/api/cmd/hb-api/main.go) configures the HTTP server, data directory and source reader settings. Its [handlers](../../apps/api/server/) connect requests to domain operations. The [Python local FOCUS service](../../modules/focus_local/http_service.py) provides a separate path for local source data.

A supplier cost can enter through [FOCUS import](../../modules/focus_import/). [Normalization](../../modules/normalize/) maps input data, and [reconciliation](../../modules/reconcile/) compares records. [Allocation](../../modules/allocation/) splits costs. [Rating](../../modules/rating/) applies pricing to derive charges. A cost, a customer charge and an issued invoice answer different questions. Check [issuance](../../modules/issuance/) for a document and [ERP observations](../../modules/erpledger/) for downstream results. These are investigation paths. A given deployment may use only some of them.

With the scheduler enabled, the [primary MSP demo](menus.md#msp-billing-from-scheduled-demo-deliveries) uses four months of verified sample deliveries. The [scheduled account view](../../apps/console/src/app/CollectedCosts.tsx) shows provider costs. The [pricing preview](../../apps/console/src/app/PortfolioMeter.tsx) compares estimated charges before settlement. The local demo ledger stores saved pricing and issued documents. A fresh checkout does not include the operator’s saved months.

## Trace a monthly bill

| Question | Console path | Implementation |
| --- | --- | --- |
| Which months have runs? | Billing → Bill runs, `#/billing-runs` | [List and detail client](../../apps/console/src/modules/calculation/pages/billing-runs/runs-api.ts) reads [GET /api/v1/bill-runs](../../apps/api/server/billrunread.go). Follow the next cursor for more results. |
| What blocks a close? | Open `#/billing-runs/<YYYY-MM>`. Select a contract with `?row=<contract>`. | [Month view](../../apps/console/src/modules/calculation/pages/billing-runs/MonthPage.tsx) uses period details. Check run blockers and close readiness separately from each row's status and hold reason. [Status derivation](../../apps/api/server/billrunstatus.go) |
| Where did a charge come from? | Open `#/billing-runs/<YYYY-MM>/<contract>`. | [Explanation client](../../apps/console/src/modules/calculation/pages/billing-runs/explain-api.ts) supplies the contract identifier to [GET /api/v1/bill-runs/{period}/customers/{id}](../../apps/api/server/billrunexplain.go). Compare amounts within each currency. |
| Who can close the month? | Closing (U02) shows progress. Bill runs (B08) contains the close actions. | The [screen specification](../ui/screens/B08/spec.md) separates proposal and approval between two people. Trace [controls](../../apps/console/src/modules/calculation/pages/billing-runs/CloseActions.tsx) and [server checks](../../apps/api/server/billrunclose.go). |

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
