---
type: VerificationRecord
title: Scheduled provider collection and MSP billing checks
description: Readiness checks for approved connections and the isolated sample ledger.
status: draft
ticket: HYB-538
updated: 2027-01-01
---

# Scheduled collection and billing

On 2027-01-01 the owner requested per-provider validation and integration through Odoo after #1003, #992 and #990. Root owns implementation and browser QA on mac_mini at cee19947 for [HYB-538](https://linear.app/myblueton/issue/HYB-538). Retain the open February ledger.

The [provider findings](../HYB-574/provider-depth.md) lines 22–55 identify eight optional SDK installations and generic errors for missing AWS and OCI profiles. In [the storage reader](../../../modules/focus_import/first_read_sources.py) lines 185–195 and 253–258, translate known profile and credential failures to the existing identity hold and explicit authentication or authorization failures to identity or permission. Keep other failures distinct. Preserve the [worker](../../../modules/focus_import/schedule.py) lines 377–387 SDK distinction. No secret, raw provider message or new state should reach the console. Keep the existing tenant, account, region and grant checks. Provide a reproducible optional worker requirements file and update the installation wiki. Review for security and data integrity before and after changes.

Exercise the direct, storage, report and query contracts, both schedule starts, missing profiles and repeats. Compare against published source contracts. Use disposable synthetic data and a local Odoo instance for Chromium collection, analysis, allocation, settlement, issuance and receipt checks. No live accounts without approved connections. Do not change original demo records.

## Published contracts and January results

The links identify the provider sources checked against the [direct, storage and report adapters](../../../modules/focus_import). The amounts below are USD from the January 2026 MSP demo in Chromium. Each row used a separate provider selection. The source amounts reconcile to the stored FOCUS facts and the charges reconcile to the settlement lines. The sample amounts and currencies do not represent provider prices or actual account entitlements. All 21 live connections remain unverified. The [onboarding guide](focus-onboarding.md) lists the required grants and the [earlier provider review](../HYB-574/provider-depth.md) lists the open live checks.

| Provider guide | Collection boundary | Source cost | Calculated charge |
| --- | --- | ---: | ---: |
| [Cloudflare](https://developers.cloudflare.com/api/billing/usage/methods/query/) | Restricted v2 usage query, entitled cost fields | 55429.08 | 61399.25 |
| [CoreWeave](https://docs.coreweave.com/billing/focus-export-api) | Location and page token, usage only | Excluded | Excluded |
| [Grafana Cloud](https://grafana.com/docs/grafana-cloud/platform/cost-management-and-billing/set-up/focus-api-access/) | Hourly CSV by organization and bounded UTC range | 12767.05 | 14125.11 |
| [IBM Cloud](https://cloud.ibm.com/docs/apis/enterprise-apis/resource-usage-reports) | Enterprise usage report, compressed account export | 26441.61 | 29231.38 |
| [Magalu Cloud](https://docs.magalu.cloud/docs/finops/bss/billing-info/consumption-api) | Consumption API, page metadata and BRL | 36573.71 | 40460.14 |
| [Vercel](https://vercel.com/docs/rest-api/billing/list-focus-billing-charges) | Team or organization, compressed JSON lines | 60966.25 | 67391.81 |
| [MongoDB Atlas](https://www.mongodb.com/docs/atlas/billing/focus-report/) | Invoice export job, polling and CSV | 12422.77 | 13766.43 |
| [Pinecone](https://docs.pinecone.io/admin/billing/download-usage-report) | Asynchronous report with numbered CSV members in ZIP | 50337.36 | 55774.68 |
| [Redis Cloud](https://redis.io/docs/latest/operate/rc/api/examples/generate-cost-report/) | Account and user keys, inclusive end day and task polling | 18334.42 | 20272.45 |
| [AWS](https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws.html) | STS identity and S3 export manifest with Parquet parts | 21576.39 | 23862.86 |
| [Microsoft Azure](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports) | Entra identity and Blob export, manifest run totals | 22884.05 | 25267.18 |
| [Oracle Cloud](https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/costusagereportsoverview.htm) | Tenancy and region, subscription reports in bling | 25059.96 | 27748.91 |
| [Alibaba Cloud](https://www.alibabacloud.com/help/en/user-center/user-guide/export-alibaba-cloud-standard-billing-focus) | OSS bill ZIP and snapshot boundaries | 16345.75 | 18062.96 |
| [Huawei Cloud](https://support.huaweicloud.com/intl/en-us/usermanual-cost/costcenter_000002_03_04.html) | OBS overwrite and UTC+8 month boundary | 23623.95 | 26182.77 |
| [Nebius](https://docs.nebius.com/signup-billing/usage/export) | Regional object export and CSV inventory | 13168.71 | 14603.10 |
| [OVHcloud](https://docs.ovhcloud.com/en/guides/manage-and-operate/cost-center/export-billing-data-to-bucket) | S3 bucket export and month-to-date delivery | 36893.83 | 40817.81 |
| [STACKIT](https://docs.stackit.cloud/platform/cost-and-billing/focus/) | Compressed CSV with 1.1 or 1.2 fields | 43199.59 | 47780.59 |
| [Tencent Cloud](https://intl.cloud.tencent.com/document/product/555/67495) | COS final monthly export | 48362.28 | 53568.22 |
| [Google Cloud](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export) | BigQuery view, dry run and maximum bytes billed | 32253.60 | 35676.83 |
| [Snowflake](https://docs.snowflake.com/en/sql-reference/billing/focus_cost_usage_v1_3) | OAuth and case-sensitive billing view 1.3 | 39658.64 | 43937.26 |
| [Databricks](https://docs.databricks.com/aws/en/admin/system-tables) | SQL warehouse and mapped view, estimates only | Excluded | Excluded |

## Reconciliation

The isolated January rerun used a copy of the original sample data with January settlement removed before startup. The cost explorer, collection, analysis, allocation and settlement pages agreed on 596,299.00 USD for 6,000 allocations. Direct cost was 537,790.58 USD and shared cost was 58,508.42 USD. A markup of 63,630.74 USD brought the charge to 659,929.74 USD for 1,000 customers.

Only January was settled and closed in the copy. Two distinct demo administrators proposed and approved a January-only recurring rule for C0001-02 on day 31 at 13:35 UTC. A separate finance user approved both draft entries in a local Odoo 19 instance. The returned postings matched the customer, source account, issue date, currency, amount, document key and move ID. The browser showed DEMO-340002 for OCI at 57.81 USD as INV/2027/00001 and DEMO-340004 for Tencent at 91.71 USD as INV/2027/00002. The posting numbers reflect the test issue year. The test used zero tax and no external ERP. No other contract was issued in this run.

## Recovery and evidence

Four disabled synthetic schedules for Redis and Vercel retained verified costs but displayed an approval hold. A matching disabled sample profile can now be started explicitly. A missing pin, changed scope or real profile does not qualify for this recovery. Starting both Vercel accounts exposed a second fault. Replacing a project ID with the generic sample team invalidated the sealed origin and caused a 503. The demo now fully verifies the earliest active window for that account and profile before reproducing either known team format. No stored ledger or approval hash was rewritten.

In Chromium all four accounts resumed and the following scheduled checks found unchanged data. Both Redis reports completed after polling. The clone had 42 enabled schedules and 168 verified monthly entries. For each month the 19 cost feeds reconciled individually to the allocated source facts. The four settlement screens showed 335,665.00 USD in November, 477,829.00 USD in December, 596,299.00 USD in January and 647,636.00 USD in February. February remained unsettled. Three original ledger files matched their initial checksums.

The private Python 3.12 environment passed dependency checks and imports for the optional SDKs. The six scoped Python test files initially had one OCI mock failure. Explicitly preserving existing holds fixed it. The affected AWS and OCI subset passed, as did the separate demo restart, private scope and Vercel compatibility tests. The optional SDK tests require installed dependencies. The [requirements file](../../../tools/focus-provider-requirements.txt) pins direct SDK versions only. Unrecognized SDK responses, including ambiguous authorization or missing object errors, retain generic failure handling.

Independent review covered the permission and attribution boundaries. Claude Fable 5.2 independently summed the synthetic provider results and checked screenshots of collection, analysis, allocation, settlement and Odoo posting. The full ledger was settled in the clone, but the financial posting check covers one contract. The tests do not demonstrate production authorization, provider availability or production Odoo configuration.
