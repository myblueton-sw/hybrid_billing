---
type: Design
title: Cloud connection, FOCUS read path and per-CSP onboarding
description: Designs HYB-480, a read-only path that takes FOCUS exports the customer configured in AWS, Azure and Google Cloud into the existing FOCUS upload intake under the focus-exact profile, with per-CSP onboarding guide content, a credential and tenant boundary, seven steps whose first reads an owner real AWS account through to the counted input review on a non-sample installation, an evaluation standing that keeps unscanned or limited data from issuance, and the owner decisions it needs.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, onboarding, focus, connectors, security]
sources:
  - resource: ../HYB-185/design.md
  - resource: ../HYB-189/design.md
  - resource: ../HYB-481/design.md
  - resource: ../HYB-481/step2b-design.md
  - resource: ../HYB-481/demo-walkthrough.md
  - resource: ../../design-modules/03-onboarding/r2/guides/aws.md
  - resource: ../../design-modules/03-onboarding/r2/guides/azure.md
  - resource: ../../design-modules/03-onboarding/r2/guides/gcp.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
  - resource: step1a.md
  - resource: step1d.md
---

# HYB-480 design: cloud connection, FOCUS read path and per-CSP onboarding

Ticket: [HYB-480](https://linear.app/myblueton/issue/HYB-480/cloud-connection-focus-ingestion-and-onboarding-for-every-csp). Step 1 of the owner's first goal; steps 2 to 6 (FOCUS upload through the pre-issuance preview) are merged under HYB-481.

## 0. Owner direction (2026-12-06)

These override the ticket text where they differ. Faithful English rendering of the owner's words:

- "I won't provide separate sandbox accounts; we'll use real accounts." The ticket's "read-only sandbox accounts" is replaced by **owner-provided real accounts**.
- Every CSP is tested, AWS, Azure and Google Cloud first.
- Data arrives as FOCUS exports; onboarding carries each CSP's own export setup guide to the customer.
- Credentials are read-only. Credentials and downloaded data stay only in local files outside the repository. No call writes to the customer's cloud or creates an export: the customer configures the export from our guide and we only read it.
- Account IDs are masked in every log, document and ticket.
- Out of scope: ERP, payment, issuance, marketplace payouts.

What this permits: designing and, through ticketed steps, building a read path that the owner runs against accounts he provides. What it does not permit: any write, export creation or IAM change in a customer cloud; storing credentials or billing data in the repository, tickets or logs; deployment; issuance. Real-account runs still need the owner's explicit go per run (`decision-evidence.md`, "Owner decisions").

# 1. Facts from the code

Read on `origin/main` `453a8a8f` in `/private/tmp/hyb480`. "No caller" means `git grep` found no importer outside the package and tests.

## 1.1 Connectors, trust, envelopes, onboarding

- **Capability gate.** Support states are `verified|simulated|limited|unsupported` (`modules/connectors/types.go:103-106`). A `verified` declaration is refused while `AllowVerified` is false (`capability.go:13`), and the server fixes it false (HYB-185 B1, `../HYB-185/design.md`, section 4).
- **Bindings.** A binding names `Connection`, `TrustConnection`, `Provider`, `Mode`, `Profile`, `SourceAccount`, `AccountRole`, `Credential`, `Scopes` and validity (`bindings.go:25-39`). `Credential` is an ID, not a secret (`bindings.go:86`). A credential ID containing `root`, `admin`, `owner`, `superuser` or `full_access` is refused (`bindings.go:109-117`, `:164`). A provider binding needs an approved trust connection (`bindings.go:153`). A profile whose revision rule is undecided is refused with its alternative (`bindings.go:162-163`).
- **Profiles.** `aws-planning`, `azure-planning`, `gcp-planning`, `oci-planning` and others are built in with `RevisionUndecided` (`profiles.go:67-92`), so every real binding is refused today. Profile evidence already has `FocusDataset` and `FocusVersion` fields (`profiles.go:35-36`).
- **Adapter and collector.** `Adapter` has `Discover`, `ValidateConnection`, `FetchCosts`, `FetchInvoices` and `Checkpoint` (`adapter.go:68-74`). The only registered adapter is the simulator (`apps/api/server/connectorsettings.go:111`). The collector emits `sourceenvelope` lines (`adapter.go:52-55`).
- **Envelopes.** `sourceenvelope.Store.Apply` always returns `Blocked` (`modules/sourceenvelope/store.go:242-248`); RT-01 Apply prerequisites are open (handoff section 5). So the envelope path cannot feed billing; the merged HYB-481 steps use the intake upload path instead.
- **Trust.** Two-person connection approval, `Admit` and `People` exist (`modules/trust/registry.go:373`, `:415`). It holds no credential.
- **Onboarding.** Paths `existing_account`, `parent_operator`, `file_import`; stages `authenticated` → `operational_read` → `first_data` → `full_coverage` → `focus_conformance` → `reconciled` → `billing_open` (`modules/onboarding/types.go:31-55`); roles `setup`, `export_writer`, `collector_reader` (`types.go:114-118`). The server grants roles (`apps/api/server/onboardingroles.go:136-215`). `guidanceFor` returns `unknown` storage cost, query cost and expected period for every real provider (`onboardingroles.go:242-251`).
- **Egress.** Per-workspace destinations with two-person approval (`modules/egress/registry.go:102`, `:151`); metadata and blocked addresses are refused (`address.go:41-56`).
- **Python `focus_import`.** Its own deliveries and manifests (`modules/focus_import/collection.py:40-202`); no cloud read; the Go-to-Python join stays blocked (HYB-185 B3).

## 1.2 The upload intake the merged steps use

- **Endpoint.** `uploadSource` → `receiveFile` (`apps/api/server/intakeupload.go:114-199`) checks session, CSRF, the `import_sources` right in the session's workspace (`:130`), the size limit (`:135`) and builds the expectation from the adopted mapping revision (`:83-112`).
- **Allowed columns.** Only mapped source columns are allowed (`intakeupload.go:95-100`). Any other column makes the file refused with `unexpected_field` (`modules/sourcefile/parse.go:41-49`, `stream.go:387-392`).
- **Formats.** The checker knows JSON, CSV, XLSX, zip and gzip (`modules/sourcefile/stream.go:35-43`). **Parquet is not supported.**
- **Antivirus.** With no scanner the result is `scan_not_run` and the file is refused (`stream.go:375-377`, `checker.go:122-127`). The production default is no scanner; only a sample seed uses the synthetic scanner (`apps/api/server/intakesettings.go:77-84`). This is D07.
- **Limits.** 64 MiB per file (1–4096), 2,000,000 records per workspace, 20,000,000 cells per file (`intakesettings.go:28-31`, `:19`, `:70-74`).
- **Registration.** `storeChecked(workspace, uploader, fields, held)` (`intakeupload.go:284-346`) builds the artifact ID from subject, document, revision and file digest (`:297-306`); the same bytes again return the stored artifact (`:315-316`). The uploader is an `intake.Actor`; kinds include `human`, `system` and `connection` (`modules/intake/extraction.go:13-17`). Originals need sender, recipient, original number and stated totals (`modules/intake/registry.go:293`), and source-stated totals must equal the file sums exactly (`registry.go:264`, `:304-315`).
- **Publish.** A manifest is published per subject (provider, scope, period) by someone other than the uploader (`apps/api/server/intakecmds.go:319-343`). A connection-uploaded original's extraction approvers come from the trust connection and binding (`intakecmds.go:223-246`, `:290-294`).
- **Behind and same bytes.** Older revisions and identical bytes are blocked by default (`intakesettings.go:40-41`, `modules/intake/manifest.go:52-61`).

## 1.3 FOCUS 1.2 subset and `focus-exact`

- `focus-exact` revision 1: 20 integer digits, scale 18, 90 intermediate digits (`apps/api/server/normalizefocus.go:18-20`). It is used when the source version is `focus-1.2-export` (`normalizefocus.go:10`, `:58-63`).
- The target is `focus-1.2-subset` (`chargebindingroles.go:23`), built from `packages/contracts/focus/1.2.json` (digest pinned in `embed.go:10`), an unverified 30-field derivation of FOCUS 1.2 under CC-BY-4.0 (`packages/contracts/focus/NOTICE.md:3-26`).
- Subset source columns (read from `1.2.json`): BillingAccountId, SubAccountId, BillingCurrency, BillingPeriodStart/End, ChargePeriodStart/End, ChargeCategory, ChargeClass, ServiceName, ServiceCategory, CommitmentDiscountStatus, SkuPriceId, ResourceId, Tags, ProviderName, PublisherName, InvoiceIssuerName, BilledCost, EffectiveCost, ListCost, ContractedCost, ConsumedQuantity, PricingQuantity, ListUnitPrice, ContractedUnitPrice, ConsumedUnit, PricingUnit. Every one exists in FOCUS 1.0 too.
- **Mappings refuse real providers.** Only providers named `sample-provider-*` may declare a mapping (`apps/api/server/normalizemappings.go:21-23`, used at `normalizefocus.go:55`); the walkthrough confirms `aws` is refused (`../HYB-481/demo-walkthrough.md:99`).
- Cloud account attribution (O01 step 2b) takes the FOCUS `SubAccountId`, else `BillingAccountId`, as the source account (`../HYB-481/step2b-design.md:58`).

## 1.4 Sample-only financial path and scanner guard

- **Charge, approval and preview need a sample seed.** `financialChargeCommand.Apply` refuses unless `Seed == SeedSample` (`apps/api/server/financialchargecommands.go:31`); so do issuance draft commands (`financialissuancedraftcommands.go:23`) and the draft actor check (`financialissuancedraftaccess.go:48`). The sample charge reads only `sample-contract-01` and `synthetic-account-a` (`../HYB-481/demo-walkthrough.md:123`).
- **The sample scanner passes anything.** A sample seed uses `sourcefile.Synthetic` (`intakesettings.go:77-84`, `modules/sourcefile/scanner.go:23-28`). A real file in a sample install would record a scan that never happened.
- **`NotRun` is a fault in the shared intake guard.** `Register` turns `Scan`, `Syntax` or `Bodies` = `NotRun` into a blocking reason (`modules/intake/registry.go:338-348`); the checker refuses `scan_not_run` (`sourcefile/stream.go:375-377`, `checker.go:122-127`). The VM history collector registers windows with `Scan: NotRun` and relies on that guard (`apps/api/server/vmcollect.go:273`).
- **The counted input review caps a run at 1,000 rows** (`apps/api/server/inputreviewcounted.go:53`). It is not seed-gated.
- **S03 never consults the connectors capability.** `receiveFile` checks only the `import_sources` right and the mapping (`intakeupload.go:130`, `:164`).

## 1.5 Account IDs reach logs today

- `intake_manifest_published` logs `scope` (`apps/api/server/intakecmds.go:337`), and `collection_accepted` logs `scope` (`apps/api/server/collectrun.go:59`). Scope is the cloud account. With real accounts this breaks the masking direction.

## 1.6 Earlier designs and guides

- **HYB-185 (W-05 adapter).** Synthetic is a mode, never verification; a real provider can only be `limited` or `unsupported` (D07); bindings come from an approved trust connection; overlap that is not parent/member stays `overlapping` (D05) (`../HYB-185/design.md`, sections 2-4, 18).
- **HYB-189 (W-07 FOCUS target).** Pinned subset target, mappings with meanings, the counted run per subject and target, QA-07 role separation (`../HYB-189/design.md`, section 2).
- **O01 customer setup (HYB-481 step 2b).** Adds organizations, billing profiles and cloud account attribution. It has **no per-CSP export guide**.
- **HB-52 onboarding guides** (`docs/design-modules/03-onboarding/r2/guides/aws.md`, `azure.md`, `gcp.md`, plus `oci.md`, `alibaba.md`, `ibm.md`) record provider research from 2026-10-29 for a setup flow in which our side may create resources (HB-53 "stack-first", `aws.md:47`). The owner's no-write direction supersedes that route for this ticket; the guides' read, evidence and failure content stays valid input.
- **Console.** S01 Connections exists with sample provider profiles (`apps/console/src/modules/onboarding/profiles.ts`, `screens.json`).
- **Dependencies.** `go.mod` has no third-party modules; adding a cloud SDK is a new dependency and licence decision.

# 2. Facts from official CSP documentation

All pages were accessed on **2026-12-06**. Unconfirmed points are marked UNKNOWN.

## 2.1 AWS Data Exports

| # | Fact | Source |
| --- | --- | --- |
| A1 | Two FOCUS tables: `FOCUS_1_2_AWS` ("FOCUS 1.2 with AWS columns") and `FOCUS_1_0_AWS`. | [table dictionary](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-table-dictionary.html) |
| A2 | `FOCUS_1_2_AWS` adds `x_Discounts`, `x_Operation`, `x_ServiceCode`; configuration `TIME_GRANULARITY` = HOURLY, DAILY or MONTHLY. The page body also says "FOCUS 1.0", a documentation defect. | [FOCUS 1.2 AWS](https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws.html) |
| A3 | `FOCUS_1_0_AWS` adds `x_CostCategories`, `x_Discounts`, `x_Operation`, `x_ServiceCode`, `x_UsageType`. | [FOCUS 1.0 AWS](https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-0-aws.html) |
| A4 | A management account's export covers the organization; a member account's covers only itself. | A2, A3 pages |
| A5 | Formats: Parquet, gzip text/csv, zip text/csv. Refresh for billing tables: daily, up to once a day. File versioning: "Overwrite existing data export file" or "Create new data export file". | [create standard export](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-create-standard.html) |
| A6 | Data at `<prefix>/<export-name>/data/BILLING_PERIOD=YYYY-MM/`; create-new adds `<timestamp>-<execution-id>/`. Files `<export-name>-<00001>.csv.gz` or `.snappy.parquet`. Overwrite mode may overwrite surplus old files with empty data. | [delivery](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-export-delivery.html) |
| A7 | Manifest at `metadata/BILLING_PERIOD=YYYY-MM/<export-name>-Manifest.json`, delivered after all data files; in create-new mode the partition-level manifest points to the latest refresh. | A6 page |
| A8 | "AWS may update the export delivery for the previous billing period within the first two weeks after it ended." | A6 page |
| A9 | Manifest fields: `executionId`, `exportArn`, `columns[{name,type}]`, `dataFiles[]` (full S3 URIs; read this list to find files), `additionalOutputFiles[]`, `additionalInfo.rowCount`. | [manifest](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-manifest.html) |
| A10 | The writer is `bcm-data-exports.amazonaws.com` with `s3:PutObject`, conditioned on `aws:SourceArn` and `aws:SourceAccount`; choosing an existing bucket overwrites its bucket policy. | [bucket policy](https://docs.aws.amazon.com/cur/latest/userguide/dataexports-s3-bucket.html) |
| A11 | Reading SSE-KMS objects needs `kms:Decrypt`; AWS managed keys cannot be shared across accounts. | [SSE-KMS](https://docs.aws.amazon.com/AmazonS3/latest/userguide/UsingKMSEncryption.html) |
| A12 | Third-party access: a role trusted with `sts:ExternalId`; the external ID is chosen by us, unique per customer, not secret, 2–1,224 characters; test that the role cannot be assumed without it. | [third-party roles](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_common-scenarios_third-party.html), [confused deputy](https://docs.aws.amazon.com/IAM/latest/UserGuide/confused-deputy.html) |
| A13 | **Assumption:** the reader needs only `s3:ListBucket` on the bucket (prefix-conditioned) and `s3:GetObject` on the export prefix, plus `kms:Decrypt` under SSE-KMS. Standard S3 IAM; no page quoted. Step 1 confirms it by a denied write test. | — |

## 2.2 Azure Cost Management exports

| # | Fact | Source |
| --- | --- | --- |
| Z1 | "Cost and usage details (FOCUS)" versions: **1.2-preview**, **1.0** (also **1.0r2**, which only adds seconds to dates), 1.0-preview(v1). | [FOCUS dataset schema](https://learn.microsoft.com/en-us/azure/cost-management-billing/dataset-schema/cost-usage-details-focus) |
| Z2 | In 1.2-preview, CapacityReservation\*, CommitmentDiscountQuantity/Unit/Status and SkuPriceDetails are "Currently null/empty"; InvoiceId, PricingCurrency and SkuMeter replace 1.0's `x_` columns. | Z1 page |
| Z3 | Formats: CSV (none or gzip) or Parquet (none or snappy). File partitioning is always on, each uncompressed file under 1 GB. "Overwrite data" is on by default. | [improved exports](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports) |
| Z4 | Schedules: one-time; daily month-to-date; monthly last month; monthly last billing month. Data is expected within 4 hours of a run; first data can take 24 hours. | Z3 page |
| Z5 | In the first five days of a month a daily export runs a second time for the prior month, because late charges arrive "up to 72 hours after the calendar month is closed". | Z3 page |
| Z6 | Path `<container>/<directory>/<export-name>/<YYYYMMDD-YYYYMMDD>/<RunID>/`; with overwrite only the latest RunID is kept. | Z3 page |
| Z7 | `manifest.json`: `manifestVersion`, `byteCount`, `blobCount`, `dataRowCount`, `exportConfig{exportName, resourceId, dataVersion, apiVersion, type, timeFrame, granularity}`, `deliveryConfig{…}`, `runInfo{executionType, submittedTime, runId, startDate, endDate}`, `blobs[{blobName, byteCount, dataRowCount}]`. "Avoid hardcoding or guessing partition names." | Z3 page |
| Z8 | FOCUS exports are not supported at management group or MOSP scopes. Portal backfill 13 months; REST up to 7 years. | Z3 page |
| Z9 | Storage Blob Data Reader: "Read and list Azure Storage containers and blobs" (role ID `2a2b9908-6ea1-4ae2-8e65-a410df84e7d1`). | [storage built-in roles](https://learn.microsoft.com/en-us/azure/role-based-access-control/built-in-roles/storage) |
| Z10 | SAS: user delegation, service and account types; Microsoft recommends user delegation SAS, read-only permissions and near-term expiry. | [SAS overview](https://learn.microsoft.com/en-us/azure/storage/common/storage-sas-overview) |
| Z11 | Cross-tenant service principal sign-in for a reader: UNKNOWN (not read). | — |

## 2.3 Google Cloud FOCUS export

| # | Fact | Source |
| --- | --- | --- |
| G1 | A native **FOCUS export** (Preview, Pre-GA terms) creates an immutable linked BigQuery dataset `gcp_billing_immutable_<BILLING_ACCOUNT_ID>_<Location>` with table `gcp_billing_export_focus_<BILLING_ACCOUNT_ID>`. Storage is free; queries are billed; 2-year retention. **FOCUS version emitted: UNKNOWN** (not stated). | [FOCUS export setup](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-focus-setup) |
| G2 | Enabling needs Billing Account Costs Manager or Billing Account Administrator, plus Project IAM Admin and BigQuery Admin on the project. Multi-region datasets backfill current and previous month (up to 5 days); single-region datasets do not. The schema may change; query through views. No Cloud Storage file export is described. | G1 page |
| G3 | The older FOCUS BigQuery view over the detailed and price exports was adapted to FOCUS 1.0 GA on 2024-06-21; its docs URL now returns 404, so its status is UNKNOWN. | [Google Cloud blog](https://cloud.google.com/blog/topics/cost-management/cloud-costs-come-into-view-with-focus-v1-0-ga) |
| G4 | `roles/bigquery.dataViewer` can be granted on a dataset or table; `roles/bigquery.jobUser` runs jobs in a project and is granted at project level or above. Whether these roles work on the **linked immutable** FOCUS dataset: UNKNOWN. | [BigQuery access control](https://docs.cloud.google.com/bigquery/docs/access-control) |
| G5 | On-demand queries are billed to the project that runs them (search result, page not fetched). | [resource hierarchy](https://docs.cloud.google.com/bigquery/docs/resource-hierarchy) |
| G6 | Workload Identity Federation grants external workloads access without service account keys, which "can present a security risk". | [WIF](https://docs.cloud.google.com/iam/docs/workload-identity-federation) |
| G7 | Billing export: "no delivery or latency guarantees"; earlier records are not changed; corrections arrive as new line items on a later invoice; `export_time` marks the append. | [billing export tables](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables), [standard usage](https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-tables/standard-usage) |
| G8 | Whether `roles/billing.viewer` is needed to read the linked dataset: UNKNOWN. | — |

## 2.4 FOCUS specification and other CSPs

- Released versions listed: 1.4, 1.3, 1.2, 1.1, 1.0 ([FOCUS specification](https://focus.finops.org/focus-specification/)).
- 1.1 adds CapacityReservation\*, CommitmentDiscountQuantity/Unit, ServiceSubcategory, SkuMeter, SkuPriceDetails ([1.1 changelog](https://focus.finops.org/docs/specification/v1-1/changelog/)). 1.2 adds BillingAccountType, InvoiceId, PricingCurrency\*, SubAccountType ([1.2 changelog](https://focus.finops.org/docs/specification/v1-2/changelog/)). 1.3 adds ServiceProviderName and HostProviderName and deprecates ProviderName and PublisherName ([1.3 changelog](https://focus.finops.org/docs/specification/v1-3/changelog/)). 1.4 removes Provider and Publisher ([1.4 changelog](https://focus.finops.org/docs/specification/v1-4/changelog/)).
- Conflict: Azure lists BillingAccountType in its 1.0 export, while the changelog adds it in 1.2. Preserved as stated by each source.
- OCI: FOCUS CSV cost reports every six hours in an Oracle-owned Object Storage bucket, read through a `usage-report` endorse policy, kept one year; version UNKNOWN ([OCI cost reports](https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/costusagereportsoverview.htm)). Other CSPs: not researched.

## 2.5 Version mapping to `focus-1.2-subset`

| CSP output | Subset columns present | Gaps and notes |
| --- | --- | --- |
| AWS `FOCUS_1_2_AWS` | All 28 subset source columns are FOCUS 1.0–1.2 columns (A2) | Extra spec columns and `x_` columns are refused by today's checker (1.2). Parquet refused. |
| AWS `FOCUS_1_0_AWS` | All (1.0 has every subset column) | Needs its own source version `focus-1.0-export` and mapping; 1.0 semantics differ in places (assumption, checked per column in step 1). |
| Azure 1.0 / 1.0r2 | All | `x_`-prefixed InvoiceId, PricingCurrency, SkuMeter (Z2). HB-52 recorded provider gaps in ContractedCost and ContractedUnitPrice values (`guides/azure.md:34`): subset marks both required, so rows may be refused. |
| Azure 1.2-preview | All | Commitment columns null (Z2); CommitmentDiscountStatus is optional in the subset, so admissible. Preview. |
| Google FOCUS export | UNKNOWN version (G1) | No file; data is a BigQuery table. HB-52 recorded missing InvoiceId, commitment fields and Tags limits (`guides/gcp.md:36`), not re-verified. |

Our subset carries `ProviderName` and `PublisherName`, which 1.3 deprecates and 1.4 removes; no CSP above emits 1.3+ (fact for AWS and Azure; UNKNOWN for Google).

# 3. Per-CSP onboarding guide content (customer-facing, draft copy)

Rules for this copy: it quotes only menu names the cited pages use; it never asks the customer to share a password, access key or service account key in a ticket, chat or email; it tells the customer what we can and cannot do. Korean and Arabic versions are written in the screen step and need native review. Each guide ends with "What we will read" and "What we will never do".

Shared lead (all CSPs):

> We read your FOCUS billing export. You create the export and the read-only access in your own account by following these steps; we never create, change or delete anything in your cloud. Share only the values listed under "Send us", through the secure field in the console. Your first export can take up to 24 hours to appear.

## 3.1 AWS

1. Sign in to the account whose costs we bill: the management account for the whole organization, or a member account for that account only (A4).
2. In the Billing and Cost Management console, open **Data Exports** and choose **Create export**, then **Standard data export** (A5).
3. Enter an **Export name**. Under **Data table configurations**, choose **FOCUS 1.2 with AWS columns** (A1) and the MONTHLY time granularity unless told otherwise (A2). Leave **Column selection** at all columns.
4. Under **Data export refresh cadence** keep the daily refresh. Under **File versioning** choose **Create new data export file** (recommended, see section 4.1). Under **Compression type and file format** choose **gzip – text/csv** (Parquet is not supported yet).
5. Under **Data export storage settings** choose your S3 bucket and an **S3 path prefix**. If you choose an existing bucket, AWS replaces its bucket policy: check it first (A10). Choose **Create**.
6. Create an IAM role that our reader assumes. Trust our AWS principal (shown in the console) with the condition `sts:ExternalId` equal to the external ID we generated for you and show in the console (A12); do not choose your own. Give it read only: list the bucket under your prefix, get objects under your prefix, and `kms:Decrypt` on the key only if the bucket uses SSE-KMS with a customer managed key (A11, A13).
7. **Send us:** the role ARN, bucket name, prefix, export name and region. Nothing else.

## 3.2 Azure

1. Choose the billing scope: an EA enrollment or an MCA billing profile gives invoice-complete data; management group and MOSP scopes cannot export FOCUS (Z8; `guides/azure.md:24`).
2. In the Azure portal open **Cost Management**, select the scope, open **Exports** and choose **+ Create** (Z3).
3. On **Datasets** choose **+ Add export**, **Type of data** "Cost and usage details (FOCUS)", **Dataset version** 1.0r2 (or 1.2-preview if you prefer, noting its empty commitment columns, Z2), and an **Export name**. Choose "Daily export of month-to-date costs" (Z4).
4. On **Destination** choose your storage account, container and directory; **Format** CSV; **Compression type** Gzip; leave **Overwrite data** on. Then **Review + create**.
5. Give our reader read-only access to that container with a read-and-list, container-scoped, short-lived user delegation SAS (Z10), the default; or **Storage Blob Data Reader** on the container for our reader identity (Z9). Do not grant Contributor.
6. **Send us:** storage account name, container, directory, export name, and either the reader assignment confirmation or the SAS through the console's secure field.

## 3.3 Google Cloud

1. Your FOCUS export is a Preview feature (G1). In the Billing export page open the **BigQuery export** tab and choose **Enable FOCUS export**; pick a project, enable the BigQuery API if prompted, choose a multi-region data location (only multi-region backfills, and the location cannot be changed later), then **Save** (G2).
2. Enabling needs Billing Account Costs Manager or Billing Account Administrator plus Project IAM Admin and BigQuery Admin on that project (G2). Our reader needs none of these.
3. Grant our reader identity **BigQuery Data Viewer** on the created dataset only (G4). Whether we also need **BigQuery Job User** on one of your projects, which lets us create query jobs and temporary results there billed to you (G5), depends on Q11; we read at most one invoice month per query and report the bytes scanned.
4. Prefer Workload Identity Federation for our reader (G6). If you must use a service account key, upload it only through the console's secure field.
5. **Send us:** project ID of the dataset, dataset ID, table ID, query project ID, and the reader identity.

## 3.4 Other CSPs

OCI and others get a guide only after the owner lists them and their docs are read (section 7, Q9). The HB-52 guides (`oci.md`, `alibaba.md`, `ibm.md`) are research input, not customer copy.

# 4. Read path per CSP

Common model: **a reader turns one CSP delivery into intake artifacts through the same `storeChecked` path as an upload**, under source version `focus-1.2-export` (or `focus-1.0-export`), profile `focus-exact`, the same checker, digest, scan, preservation and two-person publish. The reader replaces only the transport of bytes; it never computes amounts and never writes to the cloud.

## 4.1 AWS

- **List.** Read the partition manifest `metadata/BILLING_PERIOD=YYYY-MM/<export>-Manifest.json` (A7). Never list `data/` to find files: use `dataFiles[]` (A9).
- **Complete delivery.** A delivery is complete when the manifest exists, every `dataFiles[]` object is readable, and the parsed row count equals `additionalInfo.rowCount`. Otherwise it is **held**: nothing is registered, and the reader records `partial` with the missing count. A missing manifest is `awaiting_first_export` (onboarding outcome, `types.go:100`).
- **Revision.** Document = `aws:<export-name>:<YYYY-MM>`. Each distinct `executionId` read is a new revision, numbered by the reader's local ledger in first-seen order. An `executionId` seen again is a no-op; identical bytes return the stored artifact (`intakeupload.go:315-316`). Under "Overwrite" the same S3 keys change in place, so the reader must read the manifest and its files within one `executionId`; a changed manifest during reading aborts the read. This is why the guide recommends "Create new".
- **Restatement.** Re-delivery of the prior month within two weeks (A8) arrives as a higher revision of the same document; intake's manifest supersedes, never sums (assumption to confirm in step 1: one document may hold several data-file artifacts per revision).
- **Gzip CSV.** The checker accepts gzip (`stream.go:42`); per-file 64 MiB and the 20,000,000-cell cap apply. A larger file is refused `too_large` and the delivery is held; raising `intake_max_file_mib` is an installation setting.

## 4.2 Azure

- **List.** List the export's directory for date-range folders, read each `manifest.json`, then the blobs it names (Z6, Z7). Never guess partition names.
- **Complete delivery.** `blobCount` equals blobs read, each blob's `byteCount` and `dataRowCount` match, the total equals `dataRowCount`. Else held.
- **Revision.** Document = `azure:<export-name>:<startDate-endDate>`; revision per `runId`. With "Overwrite data" on, only the latest run is present (Z6). The daily month-to-date run replaces the whole period each day, and the second run in days 1–5 restates the prior month (Z5); both are new revisions, never additions.
- **Period.** A month-to-date run is an open period; billing uses only a run after the month's close plus the Z5 window. Whether intake should accept open-period revisions at all is Q6.

## 4.3 Google Cloud

- **No file exists** (G1, G2). The reader runs one bounded query for one invoice month against the customer's table, in the job project chosen under Q11, with a maximum-bytes-billed cap, and writes the result to a local gzip CSV with the FOCUS column names.
- **Evidence differs.** That CSV is our derivative, not a CSP original. It is registered as the original of a document whose provenance records table ID, query text digest, job ID, bytes scanned and the maximum `export_time`; the query text is fixed per source version and reviewed. Whether a query result may stand as an original is Q5.
- **Revision.** Corrections arrive as new rows on later invoices and earlier rows do not change (G7), so a month is re-read until the owner-set close, each read a new revision keyed by maximum `export_time`.
- **Cost.** Every query is billed to the job project (G5): the customer's under Q11 (a), ours under Q11 (b). The cap and the scanned bytes are shown before and after.

## 4.4 Entering intake

1. The reader writes delivery files to the workspace's local download directory (section 5.1) and a delivery record: CSP, document, revision, manifest digest, file digests, row counts, state (`complete|partial|awaiting`).
2. **Step 1 (manual entry).** The operator selects the downloaded file in S03 Imports and uploads it with the existing command on a non-sample installation; subject provider `aws`, scope = account, period = billing month. Sample labels are forbidden for real data (section 6, step 1).
3. **Step 4 (reader entry).** The server's reader job calls `storeChecked` with `intake.Actor{Kind: connection, ID: <connection>}` for each file of a complete delivery; extraction approvers then come from the trust connection and binding (`intakecmds.go:290-294`). Publish stays a person other than the uploader.
4. **Columns.** A real export has columns beyond the subset (A2, Z2). Design: each mapping revision declares, besides mapped columns, a closed list of **known ignored columns** (encoded field `ignored_columns`, see 5.7) (the remaining FOCUS columns of that version and the CSP's documented `x_` columns). The checker allows mapped and ignored columns and still refuses any other column. The stored original keeps every byte, so its digest equals the CSP file digest. Rejected: projecting the file to the subset before intake, which would make our derivative the "original".
5. **Stated totals.** Originals need stated totals equal to the file sums (`registry.go:264`). A FOCUS file has no stated total. Step 1 keeps the upload rule (the operator states the per-currency total and the registration fails if it differs); Q7 decides the lasting rule.

## 4.5 Idempotency and duplicates (D05)

- Same delivery twice: same `executionId`/`runId`/`export_time` → no-op; same bytes → stored artifact returned.
- Successive revisions of one period: superseding, never summed.
- Two exports covering the same account (for example an AWS management export and a member export, or two Azure scopes): both stand `overlapping` and neither counts until the owner decides (D05; HYB-185 section 3). The reader refuses a second connection whose scope overlaps an active one in the same workspace, with the reason shown.
- A duplicate FOCUS row key inside one file: the subset has no row key; with `LocatorKeys` each row is keyed by file locator (`intakeupload.go:240`), so identical rows are kept as two rows. Choosing a key and keeping one row is D05.

# 5. Security and tenant boundary

## 5.1 Credentials and local files

- **Where.** In directories the operator names with flags, outside the repository and outside `--data`: `<secrets-dir>/<workspace>/<connection>.json` and `<downloads-dir>/<workspace>/<connection>/<document>/<revision>/`.
- **Start refusal.** The process refuses to start if either directory is inside a Git work tree (parents walked for `.git`), or is readable or writable by anyone but the running user. On POSIX the mode bits are checked. Where the check cannot run, including Windows until an ACL check is built and tested, the process **refuses to start** rather than warn.
- **Reference.** The binding's `Credential` field holds only `cred-<16 hex>` = the first 16 hex digits of SHA-256 over `<workspace>/<connection>` (`bindings.go:34`). Commands, journals, reads, logs and the console carry the reference, never the value (HYB-78 secret reference rule). No API returns the file's content.
- **Content.** AWS: role ARN, external ID, and a reference to the installation access key (5.2). Azure: user delegation SAS (default) or a reader identity reference. Google: WIF configuration, or a service account key file path. The reader reads the file per run and holds it only in memory.
- **Never.** No credential in code, docs, tickets, prompts, Linear comments, test fixtures or Git. Tests use synthetic values; the security check greps the diff for key patterns.

## 5.2 AWS identities

- **External ID (C1).** `hb-api focus-read init` generates it with `crypto/rand` (32 bytes, hex) once per workspace and connection, writes it to the connection's secrets file, and records its SHA-256 in `<secrets-dir>/external-ids.index`. It refuses to reuse a value already indexed for another workspace or connection, and it never accepts an external ID from the customer or from a flag. In step 1 the owner runs `init` on his installation; in step 4 the server generates it at binding proposal.
- **Installation access key (R2).** One IAM user in the installation operator's own AWS account whose only permission is `sts:AssumeRole`, optionally limited to the role ARNs of approved bindings. Its key lives in `<secrets-dir>/installation/aws.json` with the 5.1 permission rule, is rotated at most every 90 days (the reader warns at 80 and refuses after 90 days from the recorded creation date), and is never passed by environment variable or flag.
- **Listing (R1).** Options: (a) manifest only, with `s3:GetObject` on the export prefix; (b) also `s3:ListBucket` conditioned on the prefix. Without `ListBucket`, S3 answers a missing manifest with Access Denied, so `awaiting_first_export` and `denied` cannot be told apart. **Chosen: (b)**, prefix-conditioned, so a missing manifest is `awaiting` and a refused read is `denied`. The reader still takes file names only from `dataFiles[]`.

## 5.3 Least privilege and no writes

- The reader's HTTP client issues only `GET` and `HEAD` to storage, `POST` only to token endpoints (AWS STS, Entra, Google STS/OAuth) and to BigQuery `jobs.query`. It never calls export, IAM or bucket-policy APIs. A test asserts the request method and path allow-list per CSP.
- AWS: list and get under the prefix only, `kms:Decrypt` only when needed (A13). Azure: read+list user delegation SAS by default (Z10), or Storage Blob Data Reader (Z9). Google: dataViewer on the dataset; jobUser only under Q11 (a).
- **Read-only evidence (B3).** No verification step writes to a customer cloud, not even an expected-to-fail write. Least privilege is shown by the owner either running the IAM policy simulator for the reader role against `s3:PutObject`, `s3:DeleteObject` and `s3:PutBucketPolicy` on the prefix, or reviewing the role's policy document against A13; root receives only the masked outcome. The one denial test kept is an `sts:AssumeRole` without the external ID, which writes nothing.
- A credential reference with a broad marker is refused (`bindings.go:109-117`). This is a name check and proves nothing about privilege.

## 5.4 Egress allow-list

- The reader dials only hosts derived from the binding and matched against a fixed per-CSP pattern: AWS `sts.amazonaws.com`, `sts.<region>.amazonaws.com`, `<bucket>.s3.<region>.amazonaws.com`; Azure `<account>.blob.core.windows.net`, plus `login.microsoftonline.com` only for an identity reader; Google `sts.googleapis.com`, `oauth2.googleapis.com`, `bigquery.googleapis.com`. Any other host, a redirect to another host, or a private or metadata address (`modules/egress/address.go:41-56`) is refused.
- In step 4 each binding's hosts are registered as egress destinations with two-person approval (`egress/registry.go:102`, `:151`). Proxies: an installation proxy flag only.

## 5.5 One workspace per read, and IDs

- A connection, its credential file, download directory, delivery ledger and intake artifacts carry one workspace. The **server** takes the workspace from the session (S03) or from the binding (step 4), never from a file, flag or request body.
- **IDs (C5).** Workspace and connection IDs used by the reader match `[a-z0-9][a-z0-9-]{2,62}` and must not contain `root`, `admin`, `owner`, `superuser`, `full_access` or `fullaccess`; `init` refuses such an ID with the reason, so `broad()` never refuses a reference by accident. The reference itself is hex (5.1), which contains none of those markers.
- The reader refuses a delivery whose `BillingAccountId`/`SubAccountId` values fall outside the binding's `SourceAccount` and `Scopes` (`bindings.go:35`), counting refused rows without logging their values.
- A reference to another workspace's connection or delivery answers `not_found`, the same as a missing one.

## 5.6 Masking and who sees real data (C2)

- **Display rule (docs, tickets, verification records, console summaries):** last four characters kept, the rest `*` (`********9012`). Azure GUIDs and Google billing account IDs follow the same rule.
- **Log rule:** `acct:<12 hex>` = HMAC-SHA256 of the ID under a per-installation key in the secrets directory. Applied in step 1 to `intake_manifest_published` (`intakecmds.go:337`) and `collection_accepted` (`collectrun.go:59`), and to every reader log. Role ARNs, bucket, storage account and project names are logged as the connection ID.
- **Root and agents never receive** raw downloads, the data or downloads directories, unmasked logs, console screenshots, or S03, S04, input review and preview rows that show account IDs or amounts of real data. Debugging uses masked excerpts the owner chooses to share: column names, counts, refusal reasons, digests and masked IDs.
- Intake keeps the real scope, since it is the billing key.

## 5.7 Public contracts

- **`hb-api focus-read` (C4).** Subcommands `init` and `read`. Flags: `--provider` (`aws` in step 1), `--workspace`, `--connection`, `--secrets-dir`, `--downloads-dir`, `--period YYYY-MM`, `--proxy`. `--workspace` only selects local directories; it grants nothing and the server never trusts it. Output is a masked summary and exit codes `0` complete, `2` partial, `3` awaiting, `4` denied, `1` other. Changing a flag or code later is a contract change.
- **`ignored_columns` (C3).** A new field of a normalize mapping revision: a sorted, deduplicated list of column names. Encoded with `omitempty`, so existing revisions, the pinned FOCUS contract digest (`packages/contracts/focus/embed.go:10`) and existing mapping digests are unchanged. The normalize declare command gains the field `ignored_columns`, and OpenAPI documents it as additive.
- **`evaluation` (B2).** See 5.8.

## 5.8 Evaluation standing (B2)

Unscanned files, real providers admitted as `limited` (Q1 b), and open periods (Q6 b) must never reach issuance. One carrier holds this through every stage:

| Stage | Field | Set by | Rule |
| --- | --- | --- | --- |
| Installation | setting `intake_admit_unscanned` (0 or 1, **default 0**) | operator | `1` is refused at start with a sample seed. |
| Checker | `sourcefile.Expect.AdmitUnscanned` | server, from the setting | Only then is `scan_not_run` not a refusal; every other reason still refuses. |
| Intake artifact | `intake.Spec.Evaluation []string` (`omitempty`), values `unscanned`, `provider_limited`, `open_period` | server only, never the client | `Register` admits `Scan=NotRun` only when `Evaluation` holds `unscanned` and the registry limit `AdmitUnscanned` is on. A spec without it keeps today's fault, so VM windows (`vmcollect.go:273`) are unchanged. |
| Intake manifest | union of its artifacts' `Evaluation` | intake | Cannot be cleared by publish. |
| Normalize run | `normalize.RunSpec.Input.Evaluation` (`omitempty`) | normalize, from the manifest | A caller-supplied value is ignored; a run over an evaluation manifest carries it. |
| Charge candidate and preview | `Evaluation` copied from the run | server | Shown, never cleared (later step). |
| Issuance | — | — | Refused. |

Refusal sites, each with a negative test:

1. `sourcefile.Checker.Check`: without `AdmitUnscanned`, an unscanned file is refused `scan_not_run`.
2. `intake.Registry.Register`: `Scan=NotRun` without `unscanned`, or with it while the limit is off, is refused as today.
3. Server registration (`storeChecked`): sets `unscanned` when the scanner is absent, `provider_limited` for a real provider, `open_period` for a month not yet closed (Q6). A client field named `evaluation` is refused as `invalid_request`.
4. Sample guard: under a sample seed a real provider name, and with real providers a provider or scope starting with `sample-` or `synthetic-`, are refused.
5. Normalize run open: a run cannot drop the manifest's `Evaluation`.
6. Issuance draft, approval request and final preview (later step 6): any candidate with non-empty `Evaluation` is refused `prerequisite_failed`, reason `evaluation_source`.

**Gate G-E1 (tracked precondition).** Issuance must not be enabled on any non-sample seed until site 6 is implemented and its negative tests pass. Today charge, approval and preview are refused without `Seed == SeedSample` (1.4), and a sample seed cannot admit unscanned files (`intake_admit_unscanned` = 1 stops the start). The change that lifts the sample-only refusal must also land site 6 and cite G-E1 in its review record. Any change that opens issuance without both fails review.

**Open item for the step 2 design: closing `open_period`.** As written, `Evaluation` is never cleared, so a month read while open stays marked after it closes. Step 2 must choose and get reviewed either (a) a post-close revision of the same document, read after the restatement window (A8, Z5), that supersedes the open revisions and carries no `open_period`, or (b) a recorded close that clears only `open_period` and never `unscanned` or `provider_limited`. Root's lean is (a), since supersession already exists and nothing is edited.

## 5.9 OS-independent run model

- The reader uses the Go standard library only (`net/http`, `crypto/hmac`, `crypto/sha256`, `crypto/rsa`, `compress/gzip`, `encoding/json`): AWS SigV4, Azure SAS or bearer token, Google OAuth JWT or STS exchange. No CSP CLI, shell, keychain, registry or service manager is needed (root decision Q8).
- Step 1 ships it as `hb-api focus-read` (5.7); step 4 runs the same code as a server job. Paths come only from flags.
- Tested combination for step 1: macOS on `macbook_pro`. Linux is an UNVERIFIED design target; Windows refuses to start until its ACL check exists (5.1).

# 6. Steps

Each step: one branch, one PR, worktree from `origin/main`, server suite run alone, review recorded in `docs/features/HYB-480/review.md`. Real-account runs need the owner's go per run, record masked results only, and are run by the owner (Q3).

## Step 0: Rights on a non-sample installation

Ticket: HYB-480   Branch: `feat/HYB-480-step0-rights`
Finding (read on `453a8a8f`): a `--seed none` install has only the bootstrap administrator, and the path's rights cannot all be given with existing commands.

| Need | Existing route | Status |
| --- | --- | --- |
| First administrator | one-time activation link; `Bootstrap` then grants installation, trust, bulk and integration rights (`apps/api/server/seed.go:94-95`, `signin.go:511-529`) | exists |
| Second person | `invite` command (`apps/api/server/admin.go:245`, `:273`) | exists |
| `import_sources`, `verify_extractions`, `publish_inputs` (`modules/auth/types.go:101-103`) | `grantIntake` writes a console-client grant and a person grant, called only by the sample seed (`intakecmds.go:445-467`, `seed.go:122`) | missing on non-sample |
| `declare_mappings`, `adopt_mappings`, `run_normalization` (`auth/types.go:105-107`) | `grantNormalize`, sample seed only (`normalizecmds.go:529-548`, `seed.go:122`) | missing on non-sample |
| Input review prepare and confirm (`inputauthority.Confirm`) | demo two-person grants, sample seed with `DemoGrants` only (`demogrants.go:35-46`); the input authority grant flow (`grantauthorityfacts.go:121-140`) is not checked for a non-sample install | UNVERIFIED |
| Person grants after activation | access request apply adds a person grant only, with no console-client grant (`accessrequests.go:308-321`) | not enough alone |

Goal: activation on a non-sample install also creates the intake and normalize console-client grants and the bootstrap administrator's own intake and normalize grants, as `grantInstallation` already does; a second invited person then receives intake, normalize and input review rights only through the existing two-person access request. Input review authority is checked and, if missing, given the same treatment.
Acceptance criteria:
- [ ] On `--seed none`, after activation, the bootstrap administrator can upload, declare and adopt a mapping proposal and run normalization; nothing changes under the sample seed.
- [ ] A second person gets the rights only through an approved access request, cannot approve their own, and the uploader still cannot publish their own upload (`intakecmds.go:325-329`).
- [ ] Input review prepare and confirm work for two different people on a non-sample install, or the missing route is recorded and built here.
Verification: server tests on a `SeedNone` server for each right, with negative tests for an ungranted person; server suite alone.
Review class: security, tenant (permission change)
Allowed files: `apps/api/server/{signin,intakecmds,normalizecmds,accessrequests,grantauthorityfacts}.go` and their tests, `docs/features/HYB-480/`
Size: M

Owner path after step 0, on screens that exist: activate the first administrator from the activation link; invite the second person; the second person requests intake, normalize and input review rights and the first approves; person A uploads in S03, person B publishes; A declares the mapping and B adopts it in S04; a run is opened in S04; the input review is prepared by one and confirmed by the other.

## Step 1: AWS real-account read to the counted input review

Ticket: HYB-480   Branch: `feat/HYB-480-step1-aws`
Goal: on a **non-sample** installation (`--seed none`, `intake_scanner=none`, `intake_admit_unscanned=1`), the owner configures a FOCUS 1.2 export in his AWS account from guide 3.1, `hb-api focus-read` reads it to local files, he uploads it in S03, adopts the `aws` FOCUS mapping in S04, runs normalization to a counted run and opens the counted input review. Charge and preview are step 6.
Acceptance criteria:
- [ ] `init` generates the external ID (5.2); `read` uses the manifest and `dataFiles[]` under an assumed role, writes only under the downloads directory, returns complete, partial, awaiting or denied, and never issues a write (method/path test).
- [ ] The mapping's `ignored_columns` admit the documented extra columns, an unknown column is still refused, and the stored original's digest equals the downloaded file's.
- [ ] The artifact and run carry `Evaluation` [`unscanned`, `provider_limited`] with refusal sites 1–5 of 5.8 tested; sample labels on real data are refused; the two logs mask account IDs.
Verification:
- [ ] focused: `go test -count=1 ./modules/sourcefile/... ./modules/intake/... ./modules/normalize/... ./modules/focusread/... ./apps/api/cmd/...` with a synthetic `httptest` S3 stub
- [ ] server suite alone: `go test -count=1 -timeout 40m ./apps/api/...`
- [ ] owner run: complete delivery; assume-role without external ID denied; read-only policy evidence (5.3); S03 upload; counted run; input review opened when the run has at most 1,000 rows (`inputreviewcounted.go:53`), otherwise the recorded refusal. Masked record in `docs/features/HYB-480/verification.md`.
Review class: security, tenant, financial, dba and data accuracy (ignored columns, evaluation carrier), public contract (CLI, `ignored_columns`, `evaluation`)
Dependencies: step 0; Q1, Q2, Q3; the owner's account and role
Allowed files: `apps/api/cmd/hb-api/`, new `modules/focusread/`, `modules/sourcefile/`, `modules/intake/`, `modules/normalize/`, `apps/api/server/{intakeupload,intakesettings,normalizemappings,normalizefocus,normalizecmds,intakecmds,collectrun}.go`, the OpenAPI document, `docs/features/HYB-480/`
Size: L. Reason: the read is only usable with column admission and the evaluation carrier in the same change; if review finds it too large, the carrier (modules/intake, modules/normalize) splits into a preceding step 1a.

## Step 2: Azure reader

Branch: `feat/HYB-480-step2-azure`. Goal: guide 3.2 and read path 4.2 with a user delegation SAS by default; `focus-1.0-export` mapping if the export is 1.0r2. Acceptance: manifest-driven complete/partial; run-ID revisions never summed; month-to-date revisions carry `open_period`. Verification: synthetic Blob stub; owner run masked. Review: security, tenant, financial, dba. Size: M.

## Step 3: Google Cloud reader

Branch: `feat/HYB-480-step3-gcp`. Goal: guide 3.3 and read path 4.3 with byte cap, fixed reviewed query and provenance, the job project per Q11. Acceptance: one invoice month per query; cap enforced before the job; provenance recorded; owner run masked. Review: security, tenant, financial, dba, public contract (Q5). Dependencies: Q5, Q11, and G4's UNKNOWN resolved by the owner run. Size: M–L.

## Step 4: Reader job into intake as a connection

Branch: `feat/HYB-480-step4-job`. Goal: the server runs the reader per approved binding and registers files as `connection` uploads (4.4 item 3), egress destinations approved (5.4). Acceptance: workspace only from the binding; overlap refused (4.5); refusals indistinguishable across workspaces; delivery ledger survives restart. Review: tenant, security, financial; re-review required. Dependencies: steps 1–3; D05; **a revision rule for the real profiles** (`profiles.go:67-92`, `bindings.go:162-163`) decided with Q1 (R3). Size: L.

## Step 5: Onboarding guide screens

Branch: `feat/HYB-480-step5-guides`. Goal: S01 shows the per-CSP guide (section 3), "Send us" fields as secret references, waiting states, masked IDs, and the evaluation standing. EN/KO/AR. Review: ui-designer, technical writing, security. Owner screen acceptance not claimed. Size: M.

## Step 6: Real charge and preview route

Branch: `feat/HYB-480-step6-charge`. Goal: evaluation data reaches the charge candidate and the pre-issuance preview on a non-sample installation, with issuance refused. Server work:
- replace the `Seed == SeedSample` gates for charge, approval read and preview (`financialchargecommands.go:31`, `financialissuancedraftcommands.go:23`, `financialissuancedraftaccess.go:48`) with a capability tied to an approved contract, keeping issuance and approval execution refused for `Evaluation`;
- read the contract and the O01 cloud account attribution instead of `sample-contract-01` and `synthetic-account-a`;
- raise or page the 1,000-row input review cap (`inputreviewcounted.go:53`);
- refusal site 6 of 5.8 with tests.
Review: financial, tenant, public contract; re-review required. Dependencies: step 1, HYB-481 attribution and contract commands, Q1, Q7. Size: L, may split.

## Step 7: Further CSPs

One step per CSP the owner lists, each with docs read, a guide, a reader and an owner run. Size: M each.

# 7. Decisions and owner questions

## 7.1 Decided by root (2026-12-06)

- **Q8, standard library, not CSP SDKs.** No new dependency tree or per-CSP licence review. Revisit if a CSP signing scheme cannot be done safely with the standard library.
- **Q10, gzip CSV for now, no Parquet.** The checker has no Parquet decoder; the guides ask for gzip CSV. Revisit when an export cannot be produced as CSV.

## 7.2 For the owner

Each question stands alone; the recommendation is root's, not a decision.

- **Q1 (D07). May the real provider names `aws`, `azure` and `gcp` be used for mappings and bindings?** Today only `sample-provider-*` may declare a mapping and every real binding is refused. Options: (a) keep refusing, so no real data enters; (b) admit them as `limited`, never `verified`, with every artifact marked `provider_limited` and refused at issuance; (c) admit them as `verified`. **Recommendation: (b)**; it matches HYB-185, and issuance is out of scope.
- **Q2 (D07 antivirus). How do real files pass the virus-scan check?** Today a file is refused `scan_not_run` without a scanner. Options: (a) build a scanner adapter first, for example clamd over TCP; (b) an installation setting `intake_admit_unscanned`, off by default, admits unscanned files marked `unscanned` and refused at issuance; (c) a sample install with the synthetic scanner. **Recommendation: (b) for steps 1–3, (a) before any customer onboarding.** (c) would record a scan that never happened.
- **Q3. Who runs the real-account steps?** Options: (a) the owner on his own machine, sharing only masked results; (b) root with credentials handed over. **Recommendation: (a).** Root and agents never see credentials or real rows (5.6).
- **Q4 (D05). Which export counts when two cover the same account, and what happens to duplicate rows?** Options: (a) both stay `overlapping` and neither counts; (b) a management or payer export wins over member exports; (c) one connection per account, a second refused at binding. **Recommendation: (c), with (a) as the fallback;** (b) only with HB-05 evidence.
- **Q5. May a Google query result stand as the original of a billing month?** Google offers no file. Options: (a) yes, labelled a query extract with job provenance; (b) only as derived data with the CSP invoice as the original; (c) defer Google. **Recommendation: (a)**; the invoice still reconciles it.
- **Q6. May month-to-date data enter intake?** Options: (a) only closed months after the restatement window (A8, Z5); (b) all revisions, marked `open_period` and refused at issuance like Q1 (b). **Recommendation: (b)** for early visible data; supersession prevents summing.
- **Q7. What is a FOCUS file's "stated total"?** Today the operator types a per-currency total that must equal the file. Options: (a) keep that; (b) the CSP manifest row count is the source-stated fact, amounts are computed, and the CSP invoice is compared in reconciliation. **Recommendation: (b)** after step 1; step 1 keeps (a).
- **Q9. Which CSPs follow AWS, Azure and Google, and in what order?** **Recommendation:** OCI first if you list it, since it publishes FOCUS reports.
- **Q11. Where do Google query jobs run?** Options: (a) in the customer's project, which needs `jobUser` there, creates jobs and temporary results in it and bills the customer; (b) in our own project, with only `dataViewer` granted on the customer's dataset, and the query cost borne by us. **Recommendation: (b)**, because it asks the customer for less access; it needs a project and a cost cap of ours.
- **D06. How long are local downloads and credentials kept?** Options: (a) delete downloads after intake commits, keep credentials until the binding retires; (b) keep downloads for the intake retention (3,650 days, provisional). **Recommendation: (a).**
- **Write-shaped verification consent.** This design runs no write against a customer cloud, including expected-to-fail writes (5.3). **Question:** confirm that read-only policy evidence (simulator or policy review) is enough; if you want a live write-denial test, it needs your explicit consent per account.
- **D03.** No change: `focus-exact` keeps 18 fractional digits; final rounding stays open.

## 7.3 Decided by root (2026-12-07)

Made under the owner's standing delegation; conservative and changeable. The implementation record is [step1a.md](step1a.md).

- **Q2: option (b).** With `intake_admit_unscanned` = 1 (default 0, refused with a sample seed), unscanned files may be admitted. They carry the evaluation marker `unscanned`, which keeps them out of issuance at the refusal sites of 5.8.
- **Q7: two rules.** An operator upload keeps today's stated-total rule. A connection-registered file (step 1d) uses option (b): the CSP manifest row count is the source-stated fact, amounts are computed, and the CSP invoice is compared in reconciliation. Such files carry the evaluation marker.
- **Q1: not now.** Real provider names are not admitted yet; the demo uses sample providers. The step 1a marker vocabulary has only `unscanned`; `provider_limited` and `open_period` are added by the steps that set them.
- **D03: no change.**

Added for step 1d (root, 2026-12-07, same delegation; conservative and changeable; implementation record [step1d.md](step1d.md)):

- **Q7 applied.** A connection-registered file's source-stated fact is the CSP manifest row count (`intake.Spec.StatedRows`); amounts are computed (`Totals = caller_computed`), and no operator-typed total exists. Every such file carries the new evaluation marker `computed_totals`, independent of scanning, because with a scanner configured `unscanned` would not be set and the file would otherwise carry no marker. `unscanned` is still added when the file was not scanned. Gate G-E1 keeps marked files out of issuance.
- **Q4 / D05: option (c).** One active connection per account scope per workspace. A registration whose scope overlaps an active one is refused with the reason: the same account (`overlap_same_account`), or an organization scope beside an account scope, since organization membership is unknown before data arrives (`overlap_organization_scope`). Option (a), `overlapping`, stays the fallback for overlaps discovered in data (not built in 1d).
- **Registration fields are derived, not asked.** Grain `month`; one domain from the setup's account ID and scope; window start = the month of registration, end open; lateness 604,800 s (7 days, the contract cap); replacement limit 10 (the maximum), which carries AWS restatements. They are shown read-only.
- **No S3 transport in the server yet.** The step 1d reader job reads only a local bucket copy (`--focus-source-dir`); egress approval (5.4) and a proxy flag are hard prerequisites before the job reads S3 or any real account. On the sample seed, `computed_totals` runs can reach the sample charge and preview path (synthetic data only); G-E1 governs non-sample seeds.
- **InvoiceId stays ignorable.** Mapping it needs a field in `packages/contracts/focus/1.2.json`, which would change the pinned digest; it is recorded as a residual instead (step1a.md section 6).

The Q1, Q2 and Q7 entries of 7.2 stay open to the owner; these decisions stand until the owner decides otherwise.

# 8. Risks and residuals

- **Real data on a development machine.** Directories outside the repo, owner-only permissions, deletion after commit (D06). Disk encryption and backups are the owner's settings, UNVERIFIED.
- **Durable bytes.** Intake bytes are in memory; after restart an original is `bytes_unavailable` until reattached (handoff section 5, HYB-462).
- **Size.** 64 MiB and 20,000,000 cells per file, and 1,000 rows for the input review, are small for real exports; MONTHLY granularity helps (A2).
- **Column semantics.** Admitting ignored columns verifies nothing about their values. Azure ContractedCost gaps may refuse rows (2.5).
- **Vendor changes.** Google's export is Preview (G1, G2); the AWS 1.2 page has a "FOCUS 1.0" defect (A2). Re-read the pages before each owner run.
- **Least privilege unproven by documents.** A13 stays an assumption until the step 1 policy evidence.
- **Unscanned files.** Under Q2 (b) files are parsed without antivirus; the checker's syntax and size guards remain.
- **Python path.** Not connected; "nothing may read both for one period" stays.
- **Windows and Linux.** Untested; Windows refuses to start until the ACL check exists (5.1).

# 9. Review record

- **Round 1** (independent design review of `9ebdb101`): FAIL with blocking B1 (preview needs a sample seed), B2 (no enforcement for "not scanned" and "never issuable"), B3 (write-shaped test), conditions C1–C5 and recommendations R1–R6. Folded in: B1 → step 1 rescoped, step 6 added, 1.4; B2 → 5.8; B3 → 5.3; C1 → 5.2; C2 → 5.6; C3, C4 → 5.7; C5 → 5.5; R1, R2 → 5.2; R3 → step 4; R4 → guide 3.2 and step 2; R5 → 5.1; R6 → Q11; G4 marked UNKNOWN; dba review class added; Q8 and Q10 decided by root. Bounded re-review of these corrections is required before step 1.
- **Round 2** (bounded re-review of `b31905d8`): PASS WITH CONDITIONS. (1) Non-sample bootstrap and rights: checked in the code; intake and normalize rights exist only under the sample seed, so step 0 is added with its scope and the owner path, and step 1 depends on it. (2) `open_period` close-out: recorded in 5.8 as an open item for the step 2 design. Status stays `draft` until the owner answers 7.2; step 0 itself needs a security and tenant design review.

# 10. Verification of this document

- `python3 -m unittest discover -s tests/docs_format`: only the known HYB-341 failures.
- No real account data, credential or unmasked account ID appears here.
