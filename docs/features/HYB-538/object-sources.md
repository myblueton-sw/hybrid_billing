---
type: VerificationRecord
title: Scheduled FOCUS object sources
description: Published formats, identity boundaries and offline cases for the nine object readers.
status: draft
updated: 2026-12-29
ticket: HYB-538
---

# Scheduled FOCUS object sources

On 2026-12-29 KST the maintainer compared the [provider profiles](focus-onboarding.md) with the object readers at `991294e4`. The findings below cover already provisioned exports. The worker reads objects under an installation-approved connection. It does not confer IAM roles, create exports or change producer credentials. A server-side profile or secret is required even when the delivery itself is automated.

[Reader](../../../modules/focus_import/first_read_sources.py), [delivery checks](../../../modules/focus_import/delivery_stream.py), [provider rules](../../../modules/focus_import/object_formats.py) and [offline cases](../../../tests/focus_import/test_object_contracts.py) use the following contracts. Examples use replacement identifiers and reduced rows. Where only a dictionary or file path was available the tests construct the payload from that description. That proves the cases listed, without certifying all optional columns or an actual delivery.

## 10. AWS

The [IAM guide](https://docs.aws.amazon.com/cur/latest/userguide/bcm-data-exports-access.html) separates export management from object access. The runtime uses an approved profile and checks both STS account and principal. Grant the role read access to the [metadata and data paths](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-export-delivery.html) and the appropriate decryption rights. The native path reads the latest monthly [manifest](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-manifest.html) and its exact objects, including versioned deliveries. Scheduled ingestion compares declared columns, if present, to observed names and verifies the row count. An explicit missing key permits the alternative Manifest.json name. Require the exact approved export ARN and payer. Use the [approved member list](focus-onboarding.md#native-aws-export-layout) for consolidated exports.

The [FOCUS 1.2 table](https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws-columns.html) uses double amounts and millisecond timestamps. The previous common checker refused the decoded doubles. The Parquet reader converts finite doubles via their round-trip decimal text before calculations. This cannot restore precision already lost upstream. Zone-free AWS Parquet date-time values in the four FOCUS charge and billing bounds use the UTC convention. `test_aws_manifest_parquet_fields_and_numeric_types` adapts the published manifest structure with Snappy Parquet, separate billed and effective values, and a column mismatch. The example in the manifest reference uses CUR names, so the fixture supplies FOCUS columns from the table.

## 11. Microsoft Azure

Use an Entra client credential scoped to the [Blob data plane](https://learn.microsoft.com/en-us/azure/storage/common/authorize-data-access) of the approved storage container. The [export tutorial](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports) specifies a JSON manifest, partitions, and total and per-blob byte and data-row counts. The worker previously checked only the list and optional byte sizes. It now reconciles counts before publication and separates runs by submission time only when their resource, parent directory, type, version and coverage agree. For MonthToDate exports under automatic monthly collection, the end may grow with submission time within the approved window. Other changes in coverage require a pinned run.

`test_azure_manifest_run_counts` adapts the tutorial's reservation manifest to the [FocusCost export type](https://learn.microsoft.com/en-us/azure/templates/microsoft.costmanagement/2025-03-01/exports) and [1.2 preview fields](https://learn.microsoft.com/en-us/azure/cost-management-billing/dataset-schema/cost-usage-details-focus). The example uses CSV. BillingAccountId can denote a billing profile. Preserve x_BillingProfileId and subscription details. Legacy minimal manifests remain readable. The full published example is not a FOCUS payload.

## 12. Oracle Cloud Infrastructure

The [listing API](https://docs.oracle.com/en-us/iaas/Content/Billing/Tasks/list-cost-usage-report.htm) uses the home region, namespace `bling`, and tenancy OCID as bucket. Grant report read access in the Oracle-owned tenancy as described in [cost reports](https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/costusagereportsoverview.htm). The former profile check treated a subscription as the tenancy. Configure the subscription as account, the tenancy as bucket and the FOCUS Reports path as prefix. The profile tenancy must match the bucket. Every row in an SDK delivery must match both the subscription in BillingAccountId and a permitted tenancy in SubAccountId. The SDK defaults to the bucket tenancy. An approved subAccounts list replaces that default. Any out-of-scope row holds the report. `test_oci_tenancy_bucket_and_subscription` uses a mock OCI SDK and gzip CSV based on the mapping, preserving UsageQuantity and UsageUnit. No entitlement to a specific preview revision was tested.

## 13. Alibaba Cloud

Use an authorized [OSS list and read identity](https://help.aliyun.com/en/oss/developer-reference/listobjectsv2) on the approved [bill subscription](https://www.alibabacloud.com/help/en/user-center/user-guide/export-alibaba-cloud-standard-billing-focus). FOCUS 1.0 can arrive in ZIP archives. `test_alibaba_oss_zip_inventory_and_snapshot_isolation` models CSV in ZIP with X_InstanceID and X_CommodityCode, checking pinned first read and scheduled ingestion. Multiple generation directories are held. The documented UTC+8 export schedule alone does not establish the billing timestamp convention. The illustrated path uses the published directory pattern and an illustrative FOCUS filename.

## 14. Huawei Cloud

The [OBS export guide](https://support.huaweicloud.com/intl/en-us/usermanual-cost/costcenter_000002_03_04.html) describes a billing cycle, timestamped push directory and numbered ZIP files. Use the approved OBS reader access key and secret for list and get. `test_huawei_push_time_and_ordinal` adapts the published July push and [1.0 field examples](https://support.huaweicloud.com/intl/en-us/usermanual-cost/costcenter_000002_03_07.html). Preserve CommitmentDiscountID and x_CostUnit. A cycle may contain repeated cumulative pushes. Select one latest run with continuous ordinals, without adding prior pushes. The published UTC+8 period example ends on the last included second. ZIP member contents are modeled CSV.

## 15. Nebius

The [periodic export](https://docs.nebius.com/signup-billing/usage/export) requires a contract-scoped export and at least storage.viewer on the destination. Use a separate access key and secret for regional S3 reads. Keep overlapping historical one-time reports outside this prefix. `test_s3_compatible_readers` uses documented [1.2 CSV fields](https://docs.nebius.com/signup-billing/usage/focus-fields), including x_ContainerId, x_ContractPriceId and x_UsageBasedDiscountIds, and verifies the endpoint and the original extension value. The CSV filename is illustrative. Without a manifest or approved inventory, hold multiple files because their replacement or incremental semantics cannot be inferred from their names.

## 16. OVHcloud

The [bucket API](https://docs.ovhcloud.com/en/guides/manage-and-operate/cost-center/export-billing-data-to-bucket) uses an authorized FinOps token and producer credentials. The runtime uses its own list and get keys against an [OVHcloud S3 endpoint](https://docs.ovhcloud.com/en/guides/storage-and-backup/object-storage/s3-location). Other destination hosts are outside this reader. FOCUS 1.3 CSV files at each daily or hourly CREATE path contain the month to date. Combining every object overstated costs. The reader selects the latest valid UTC path under one account/month and supports a single REPLACE file. `test_s3_compatible_readers` adapts the published hourly keys and verifies the latest amount alone. The vendor path example does not supply a full row.

## 17. STACKIT

A customer account owner or cost admin sets up the [schedule](https://docs.stackit.cloud/platform/cost-and-billing/focus/create-focus-export-schedule/). Use separate read credentials for the [regional S3 endpoint](https://docs.stackit.cloud/products/storage/object-storage/basics/architecture/). For a single schedule and billing range, the [report layout](https://docs.stackit.cloud/platform/cost-and-billing/focus/report-storage-and-updates/) allows later generations with invoice and credit updates. The reader selects one generation and checks gzip CSV part numbering. `test_s3_compatible_readers` and `test_stackit_example_preserves_both_periods` cover replacement and a reduced projection of the [downloadable example](https://docs.stackit.cloud/_astro/focus_example.csv.CR0-ZXSd.zip) linked from the [report guide](https://docs.stackit.cloud/platform/cost-and-billing/focus/). The actual public CSV header contains 61 fields. Its first row has different billing and charge months, which remain distinct in the fixture. The sample download is a ZIP, scheduled reports use gzip.

## 18. Tencent Cloud

Configure bill delivery with [CAM](https://www.tencentcloud.com/document/product/555/43522) and read the bucket with separate COS credentials. The [COS file examples](https://intl.cloud.tencent.com/zh/document/product/555/43521?has_map=1) distinguish daily cumulative and final monthly FOCUS ZIP files. Use an isolated standard-bill prefix for one payer and month. Select the final month if present, otherwise the latest daily snapshot. Reject mixed payers and allocation exports. `test_tencent_prefers_final_month_over_daily` adapts the names and [1.0 conversion table](https://intl.cloud.tencent.com/document/product/555/67495) for a UTC+8 period and x_OwnerAccountID. Member CSV data is illustrative. An empty BilledCost on a credit is not proof of a zero credit.

## Limits and verification

The scheduled worker requires closed-prefix attestation or a pinned inventory for unmanifested deliveries. A continuous sequence cannot detect a missing final part by itself. An immutable inventory must agree with the whole selected set. Archive extraction stays in memory with a byte budget, at most 128 plain CSV entries, no nesting, no path traversal and no repeated member names. The generic archive cases cover path escape, duplicate names, nesting and budget exhaustion. Mixed windows, unknown formats, incomplete metadata and unsupported account arrangements require operator review. These tests do not measure supplier-side readiness or completeness.

HYB-538 on mac_mini, 2026-12-29 KST, object changes over 991294e4. PASS for `python -m pytest -q --noconftest -p no:cacheprovider tests/focus_import/test_object_contracts.py` with 15 cases. Default test discovery had stopped before collection because the shared database fixture requires psycopg. The isolated reader cases use no database. PASS for Ruff and whitespace checks. UNVERIFIED for live authentication, unobstructed delivery, provider-issued invoices and end-to-end billing.
