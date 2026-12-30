---
type: Design
title: Product cost intelligence
description: S04 analysis boundaries, delivery and verification.
status: draft
ticket: HYB-565
updated: 2026-12-30
---

# Product cost intelligence

The owner requested the proposed six-provider analysis, synthetic CSV validation, full redesign, cleanup and merge on green. Root owns integration, tests and wiki on mac_mini. Independent reviewer covers amounts, scope, contract and terminology. Owner retains visual acceptance. No deployment.

## Scope

- Keep apps/api/server/focus_schedule.go:188-268 authorization, size checks, no-store and recheck. Preserve the legacy CSV and offer in modules/focus_import/group_cost.py:151-188. Add a discriminated version product-v1 to the same compressed synthetic scenario request, with csv and question only alongside version. No storage, real connections or tenant identifiers. Refuse invalid data as a whole with a generic error. Bind the reply to the exact raw digest and version. Keep the real supplier query scoped to its existing pinned month, currency and authorization (cost_assistant.py:180-215). Surface every returned service there. Do not apply hypothetical rates to live data.
- Browser-generated downloadable UTF-8 synthetic CSV, July to September 2026, ten affiliate aliases and 60 products across AWS, Azure, GCP, OCI, Alibaba and VMware. Use daily UTC rows, at least two affiliate streams per product, SKU, region, unit and standard or already committed usage. Include spike, expiring coverage and overlapping covered and standard demand. No real names or billing IDs. Bounded versioned import accepts other safe product names, groups by provider and service, validates unique daily series by affiliate, SKU, region and pricing attributes, positive quantity, USD unit price and exact billed multiplication, dates, completeness and consistent IDs. Limit raw input to existing 12 MiB and compressed envelope, 120 products and 240 series. Missing optional evidence means unavailable, never zero savings. Refuse mixed currencies or invalid quantities.
- In modules/focus_import use Decimal with precision 100 and bounded inputs. For every stream, sum billed USD by month, use last seven complete UTC days as next seven baseline and compare the last two complete monthly totals for change. On standard usage compare one synthetic alternate same-unit rate with billed price, after removing only explicitly evidenced redundant units. Show volume and price components separately with no double counting. Preserve signed losses. Exclude existing commitments. If a standard row lacks evidence mark that estimate and containing totals unavailable. Distinguish rate-only, waste-only and combined scenarios with explicit assumptions. These are hypothetical repricing and usage reductions, not official contract quotes. Retain legacy EC2 RI and SP as separate alternatives. Reconcile totals with per-product and affiliate values. Qwen receives only fixed intent and categorical signals via cost_assistant.py:12-83, never raw data. Use its selected diagnostic with computed leaders, fall back explicitly on failure.
- Replace the hidden upload entry in apps/console/src/app/CollectedCosts.tsx:253 with a prominent workspace, separate CSV setup and legacy mode. Full width, fine neutral rules, graphic trend and ranked provider comparison, product table with filters, search, drill-down, Qwen question and evidence. Use [Cloudscape](https://cloudscape.design/patterns/general/service-dashboard/static-dashboard/) grouping and [Carbon](https://carbondesignsystem.com/components/data-table/usage/) table guidance. Preserve keyboard focus, RTL, phone readability, safe numbers, stale result clearing on change and request cancellation. Claude CLI ui-designer received the prior capture and references but reported insufficient credit. Root owns the proposal and implementation.
- Verify product and total equality independently from source, incomplete evidence, malformed, duplicate and stale inputs, real local Qwen and responsive layouts. Run full Go with optional environments, Python scenario tests, console suite and build, docs and wiki. Remove temporary installations, inputs, logs and test outputs. Keep requested result images.

## Review corrections

Independent design review requested stable daily identity and explicit unknowns. A stable stream key is provider, service, affiliate, region, SKU, unit and resource ID. Require exactly one row per UTC day per stream, irrespective of daily price or coverage. Concurrent standard and covered demand use different resources. Each resource ID maps to one stream per provider. Require a nonnegative billed price and positive quantity. Reject missing actual prices. Enforce zero through quantity for explicit redundant units and nonnegative alternate prices including zero. Volume savings equal redundant units times actual price. Rate savings equal remaining units times actual minus alternate price. Combined savings equal their sum. A missing reduction makes volume, rate and combined unavailable. A missing alternate makes rate and combined unavailable while retaining volume. Propagate each unknown through its column independently. Explicit zero reduction or unchanged alternate permits a single intervention. Covered rows have no applicable reduction and contribute zero to both. Label scenarios and losses.

Independent reviewer passed both corrections before implementation. Product-v1 uses explicit three-decimal maximum for quantities and rates and six for costs. The browser sums scaled integers. Qwen selects a diagnostic for the upload, while filtered local rankings use only the selected rows.

## Bounded integration corrections

Change review found three presentation issues. Compare peak micros as integers even past the safe JS integer range. Describe the observed transition from committed to standard pricing without claiming termination. Use flat chart fills and shared Icon assets.

Two existing restore tests at tests/focus_import/test_lifecycle.py:172,340 exposed a denied schema read for revoked actors escaping as a raw PostgreSQL exception. In modules/focus_import/collection.py:29 translate only psycopg.errors.InsufficientPrivilege during journal readiness for query access to Rejected("permission") without the driver message. Never treat denied access as an absent checkpoint. Preserve all ACLs, revocation policy, non-query errors, exceptions raised after readiness and the finally cleanup. Test revoked tenant, revoked company, retained reader and independent source permissions on a disposable stack. No grant or data change.

The full Go run exposed a scheduling dependency in modules/tokenmeter/property_test.go. Only seven of forty rounds reached the minimum ten concurrent void checks. Preserve all forty unrestricted races and add ten rounds in which the closer waits for one poster. Keep the minimum and all production behavior unchanged. Root owns this test adjustment and the reviewer checks coverage.

The local registry revision test copied unrelated 1.5 import contracts into its external registry, where they are deliberately invalid. Root will use the local coordinator's supported versions for the copied fixture in tests/local_focus/test_integration.py. Preserve explicit external rejection tests and the original policy and digest assertions.

## Verification and limitations

Independent design review passed after narrowing the synthetic contract and clarifying savings evidence. Independent change review passed after the three presentation corrections above, including terminology. Independent review also accepted the scoped permission mapping and test coverage corrections. The registry test now mutates the actual revision and restores the original bytes because the bundled revision has advanced to 3.

In isolated Chromium the S04 React component downloaded and uploaded 11,040 rows through an authenticated local Go scenario handler, the Python scheduler and loopback Qwen3 0.6B. A separate calculation reconciled the snapshot and each of 60 provider-product combinations in Korean, Arabic and English, including their three monthly sums, forecast and signed savings. Checked 390 and 1440 pixel layouts, empty results, provider selection, pagination, detail expansion and stale result removal after a malformed replacement. This component harness and automated checks do not establish owner acceptance or a production deployment.

| USD | July | August | September | Quarter | Next seven days | Quarter savings |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Synthetic group | 2076079.799 | 2182578.907 | 2426172.402 | 6684831.108 | 564362.132 | 1504950.710 |

The 353693.332 volume reduction and 1151257.378 remaining price difference are modeled from supplied evidence. Qwen selects a diagnostic. The calculation does not infer supplier quotes, hourly commitment fit or realized savings.

Console tests passed 2499 cases and the production build completed with the existing chunk-size advisory. Python suites passed 1041 cases across FOCUS import, local coordinator, engine probes, console service, control lock, collection status, commitments, connections, marketplace, overview, receipts and documentation. Ran suites separately for duplicate module names. Initialized an isolated synthetic local profile and exercised the HTTP unresolved-operation case before connection inspection. Used local PostgreSQL 16.4, ClickHouse 26.8 and SeaweedFS 4.48, with the default and configured ClickHouse policies tested separately. The Go gateway check used a synthetic SQLite profile and a Python projection adapter. Odoo 19 used a disposable USD database and separate local finance approval. No live supplier or customer accounts were used.

Go verification covered all 118 packages in batches with 6562 top-level tests and 9297 passes including subtests. Six packages contain no tests. All 26 previously gated cases ran, with zero test skips or failures in the final results. After integrating 50a84bbd, reran the regular server batches, ERP connector packages, Odoo, guide and country portal browser checks, console tests and build. Reused passing unaffected suites. The corrected concurrent void test also passed ten single-processor repetitions and three race-detector repetitions.
