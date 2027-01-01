---
type: VerificationRecord
title: AWS read verification and live connection requirements
description: Scope of the private AWS read and what each remaining provider needs before live qualification.
status: draft
ticket: HYB-538
updated: 2027-01-01
---

# Live collection readiness

[HYB-538](https://linear.app/myblueton/issue/HYB-538) · main after [#1005](https://github.com/myblueton-sw/hybrid_billing/pull/1005) · 2027-01-01 UTC

## AWS verification boundary

**PASS** for the existing private read and preview using `hb-aws-connect --view-costs`, `hb-aws-connect --console` and Playwright with Chromium.

The existing private AWS reader authenticated with its configured profile, checked the existing stack and [FOCUS 1.2 export](https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws.html) and read the S3 delivery. No infrastructure creation or permission changes were requested. The local reader was initially stopped. The [operator](../../../apps/api/cmd/hb-aws-connect/main.go) checks again after 15 minutes on success while running. AWS produces reports on its own schedule.

Chromium displayed four consecutive periods in the private console. Each selected month matched an independent decimal sum of BilledCost from the latest local delivery. The newest month is partial. The allocation view showed unassigned costs. In the separate AWS review screen, two synthetic contracts split the current and preceding periods 60/40. Service totals, rounding and the allocated sum reconciled in preview. The optional save control stayed unchecked and the local internal cost journal checksum was unchanged. No real mappings, settlement writes, supplier reconciliation or close were performed. The personal workspace does not provide monthly billing runs.

**UNVERIFIED** for live scheduled worker connections. This exercise covers the existing Go reader. The [multi-provider worker](../../../tools/focus_schedule.py) needs separate approval and a live read even for AWS. The [previous checks](qualification.md) used sample billing data. No live credentials were exercised for the 20 providers below.

## Verification record

- **PASS** on `9cea529f`. After the initial read the operator checked all four periods again unattended. Chromium showed an advanced check time, unchanged revisions, row counts and service amounts. This tested an unchanged delivery. The temporary processes were stopped. Continuous operation after restart remains unverified.
- **PASS** for the original demo guard. `shasum -a 256 -c before70.sha` against the local baseline and a read-only ledger check confirmed February 2026 remained open.
- **PASS** for independent source review of the permission and preview boundary. Claude Fable 5.2 checked configuration against the worker and passed the six corrected statements on delivery proof, month boundaries, report scope, window limits, OCI and preview persistence. Reviewers did not authenticate to provider accounts.

## Common handoff

Follow [scheduled collection](focus-onboarding.md#scheduled-collection). Install the required provider SDKs. Approve one installation, billing `account`, provider alias and time window per connection using the [approval fields](../../../tools/focus_approve.py). Use `provider--alias` with the provider code in each row. Approval starts collection by default. Use `--manual-start` to require activation in the console. Use monthly rollover only where supported. Each read spans at most 31 days. IBM requires a complete UTC calendar month. Magalu, Redis and Pinecone require endpoints at UTC midnight. Store credentials in the worker's private identity store or environment. Never include credentials in approval JSON or tickets.

Before enabling downstream use, verify the first complete delivery, the next unattended check and a repeat without duplicate cost. Reconcile each billing account and currency to its provider report. Check corrections separately. A successful login alone cannot prove coverage. Keep incomplete deliveries, unpriced usage and estimates out of settlement.

## Direct APIs

| Official guide | Access and connection settings | First delivery check |
| --- | --- | --- |
| [Cloudflare](https://developers.cloudflare.com/api/billing/usage/methods/query/) · `cloudflare` | Confirm restricted v2 access. Give the account token `#billing:read`. | POST a bounded cost query to `billable/usage`. Check product coverage and reject a truncated result. |
| [CoreWeave](https://docs.coreweave.com/billing/focus-export-api) · `coreweave` | Enable FOCUS for the organization and issue a Billing Viewer token. | Read `/v1/billing/focus` by location through the last page token. Reconcile quantities only. Keep usage out of payable totals. |
| [Grafana Cloud](https://grafana.com/docs/grafana-cloud/platform/cost-management-and-billing/set-up/focus-api-access/) · `grafana` | Issue a Cloud Access Policy token with `org-billing-focus:read` for `org`. | Read hourly CSV in slices of at most 30 days. Check for missing or repeated boundary hours. |
| [IBM Cloud](https://cloud.ibm.com/docs/apis/enterprise-apis/resource-usage-reports) · `ibm` | Use IAM Usage Reports Viewer for `enterprise`. Supply an IAM API key for exchange or rotate the token. Select `ibmEndpoint` if private. | Fetch the beta `/v1/focus-reports` gzip CSV. Match the approved BillingAccountId before publishing any rows. |
| [Magalu Cloud](https://docs.magalu.cloud/docs/finops/bss/billing-info/consumption-api) · `magalu` | Authorize the key for `tally-consumption-api`. The worker sends it as `x-api-key`. | Check the dates and BRL billing context. Follow offsets until the returned count matches the reported total. |
| [Vercel](https://vercel.com/docs/rest-api/billing/list-focus-billing-charges) · `vercel` | Use a billing-authorized token for one `team` or one `org`. For an organization use JSON approval and match the invoiced account. | Check gzip JSONL from `/v1/billing/charges`, including team SubAccountId and the Pacific month boundary. Exclude overlapping team and organization feeds. |

## Generated reports

For Atlas and Pinecone use a service client ID and secret or a valid token. Reconcile an uncertain submission before creating another job.

| Official guide | Access and connection settings | First delivery check |
| --- | --- | --- |
| [MongoDB Atlas](https://www.mongodb.com/docs/atlas/billing/focus-report/) · `atlas` | Authorize an Organization Billing Viewer or equivalent service identity. Bind `invoice` and the exact `download_host`. | Request the invoice CSV, retain the job ID and poll to completion. Match the invoice scope and reapprove each new invoice and window. |
| [Pinecone](https://docs.pinecone.io/admin/billing/download-usage-report) · `pinecone` | Confirm Enterprise API access and an authorized Admin API service account for `org`. Pin `download_host`. | Poll the last completed month. Check all numbered CSV parts inside the ZIP against the report count and dates. Manual export is outside this scheduled path. |
| [Redis Cloud](https://redis.io/docs/latest/operate/rc/api/examples/generate-cost-report/) · `redis` | Use a permitted billing reader with both an account key and a user key. | Submit `/v1/cost-report` with the correct inclusive final day. Follow the task to its report ID. Check subscription coverage. |

## Export storage

Bind `region`, `bucket` or container and a precise `prefix`. For the six services after OCI provision a separate access ID and secret for list and read. Check a supported manifest or trusted inventory. Azure requires a manifest or a pinned inventory for a fixed window and cannot rely on a closed prefix. For other providers in this table, authorize a closed prefix only with independent evidence that delivery is complete. A successful listing alone cannot prove completeness.

| Official guide | Access and connection settings | First delivery check |
| --- | --- | --- |
| [Microsoft Azure](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports) · `azure` | Enable a supported Cost Management FOCUS export. Grant the runtime Entra application Storage Blob Data Reader separately from producer write access. Bind `tenant`, `client` and `storage` with a client secret. | Confirm network access. Validate the manifest, every partition, aggregate counts and subscription coverage. |
| [Oracle Cloud](https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/costusagereportsoverview.htm) · `oci` | Use a read-enabled SDK `profile` in the tenancy home region. Bind the subscription as account and tenancy OCID as bucket. The reader fixes the namespace to `bling`. | Check every report part and tenancy. List permitted `subAccounts` explicitly for multiple tenancies. Check for late adjustments. |
| [Alibaba Cloud](https://www.alibabacloud.com/help/en/user-center/user-guide/export-alibaba-cloud-standard-billing-focus) · `alibaba` | Confirm preview eligibility and subscribe to Standard Bill FOCUS 1.0 in OSS. Grant RAM list and read access to that path. | Check ZIP rows at both boundaries against the worker's UTC window, allowing for the provider's UTC+8 publication schedule. Reconcile the final publication after month end. |
| [Huawei Cloud](https://support.huaweicloud.com/intl/en-us/usermanual-cost/costcenter_000002_03_04.html) · `huawei` | Enable Cost Center FOCUS delivery to OBS and grant an OBS reader access to the destination. | Check the daily UTC+8 cut and revisions under the same object name. Replace a revised period without appending it twice. |
| [Nebius](https://docs.nebius.com/signup-billing/usage/export) · `nebius` | Enable periodic export for the specific contract. Scope the Object Storage reader to that bucket with `storage.viewer` or equivalent. | Check the regional S3 endpoint and confirm the CSV belongs to the contract and covers the intended period. |
| [OVHcloud](https://docs.ovhcloud.com/en/guides/manage-and-operate/cost-center/export-billing-data-to-bucket) · `ovh` | Configure `/finops/bucketExport` with producer access. Wait for READY and give the reader a separate regional S3 identity. | Confirm the export format and schedule. Reconcile the latest cumulative monthly object instead of adding successive snapshots. |
| [STACKIT](https://docs.stackit.cloud/platform/cost-and-billing/focus/) · `stackit` | Have a Cost Management administrator enable the agreed FOCUS report version. Limit the reader to the export bucket. | Inspect ZIP and CSV parts. Check whether delivery covers a day or the month to date before reconciling. |
| [Tencent Cloud](https://intl.cloud.tencent.com/document/product/555/67495) · `tencent` | Enable FOCUS 1.0 Bill Storage delivery to COS. Limit CAM list and read rights to the destination. | Verify UTC+8 boundaries and the finalized monthly file. Check for parent and member account overlap. |

## Query services

Authorize read access and query execution separately. Limit the account, time range and compute cost before the first run.

| Official guide | Access and connection settings | First delivery check |
| --- | --- | --- |
| [Google Cloud](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/focus-export) · `gcp` | Enable the linked BigQuery FOCUS export. Bind `project`, `location`, `view` and `max_bytes`. Use a service account with data read and query job rights. | Verify the linked view, location and dry-run bytes before querying. Reconcile the account, currency and charge interval. |
| [Snowflake](https://docs.snowflake.com/en/sql-reference/billing/focus_cost_usage_v1_3) · `snowflake` | Use OAuth in an organization-enabled account. Bind `org_account`, `user`, `role` and `warehouse`. Grant `SNOWFLAKE.ORGANIZATION_BILLING_VIEWER` and warehouse usage. | Query `SNOWFLAKE.BILLING.FOCUS_COST_USAGE_V1_3`. Check case-sensitive columns, account scope and late changes. |
| [Databricks](https://docs.databricks.com/aws/en/admin/system-tables) · `databricks` | Bind an AWS workspace `host`, SQL `warehouse` and reviewed three-part `view`. Give the token identity warehouse use, catalog and schema use and SELECT on the view. | Validate [usage corrections](https://docs.databricks.com/aws/en/admin/system-tables/billing) and price provenance against the [mapping SQL](https://github.com/databricks-solutions/cloud-infra-costs/tree/main/focus). Keep estimates outside chargeable costs. |
