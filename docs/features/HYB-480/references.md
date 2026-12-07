---
type: Research
title: HYB-480 external references for cloud connection and permissions
description: Records the vendor comparison and the per-CSP billing environment matrix that the HYB-480 redesign is based on. Outcome is that no FinOps vendor reviewed uses four-eyes approval for permission grants, and that each CSP needs its own branch of the connection wizard.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, research, onboarding, permissions, aws, azure, gcp]
sources:
  - resource: https://docs.vantage.sh/connecting_aws
  - resource: https://docs.vantage.sh/rbac
  - resource: https://docs.cloudzero.com/docs/connections-aws-automated
  - resource: https://help.doit.com/docs/integrations/cloud-connect/link-aws-account/link-account
  - resource: https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws.html
  - resource: https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/tutorial-improved-exports
  - resource: https://docs.cloud.google.com/billing/docs/how-to/export-data-bigquery-focus-setup
---

# HYB-480 external references

Research ran on 2026-12-06 and 2026-12-07 through two read-only web research passes and one read-only console audit. Labels: **[D]** means the cited official page states it. **[I]** means inference. **[U]** means not found or not verified. A missing feature is "not found in the pages read", not proof of absence.

# 1. Vendor comparison

| Vendor | AWS connection | External ID | Waiting state | Roles | Approval for permission grants | Maker-checker |
| --- | --- | --- | --- | --- | --- | --- |
| Vantage [D] | Prefilled CloudFormation stack, CLI, Terraform, StackSet | not stated | Up to 24 h; Importing → Stable, email, "Run Checks" | 4 organization roles + 3 team roles | None; only Owners invite and change roles | MSP invoice "Awaiting Approval → Approve & Send", by a single Owner |
| CloudZero [D] | "Automated Setup" redirects to CloudFormation, about 5 min | yes | Within 24 h; green status | Custom + Organizer | None found | Not found |
| DoiT [D] | CloudFormation, CloudShell, Terraform, StackSet by OU | yes | Link within about 30 s; Healthy | 9 built-in + custom | None; Users Manager grants | Not found |
| Finout [D, excerpts] | CUR + CloudFormation for S3 access | yes | n/a | not researched | not researched | not researched |
| CloudHealth [D] | not researched | — | — | Administrator, Power User, Standard + FlexOrgs | None found | Not found |
| AWS Billing Conductor [D] | n/a | n/a | Pricing changes up to 24 h | IAM | None | None |
| Microsoft GDAP / PIM [D] | n/a | n/a | n/a | Entra roles | GDAP: the customer approves access across tenants. PIM: optional approval per privileged role, no self-approval, 24 h expiry | — |
| Chargebee [D] | n/a | n/a | n/a | roles | Not found | Quotes and price points, configurable |

Not reachable or not researched: Cloudability official docs, Flexera One, nOps, Spot/CloudCheckr, Pax8, Google partner billing.

Patterns:

- **Connection [D]:** the connection starts inside the app. The app opens a prefilled CloudFormation stack that creates a read-only cross-account role with an external ID the vendor generated. The management or payer account connects first. The app then shows an explicit status and "data within about 24 h".
- **Permission grants [D]:** single-administrator RBAC, with SSO group-to-role mapping and a default role.
- **Not found [D, limited to the pages read]:** four-eyes approval for permission grants, and a mandatory second administrator at installation.
- **Where approval does appear:**
  - steps before money goes out: Vantage invoice approval, Chargebee quote and price approval;
  - access that crosses an organization, which Microsoft GDAP requires.

# 2. Current console audit (read-only, source inspection)

The audit was done by the ui-designer role on `main` at `b6e89016`. It is a judgment from source inspection, not a rendered review.

The ranked blockers on the owner path are:

1. Only sample providers can declare a mapping (`apps/console/src/modules/sources/pages/normalized-runs/copy.ts:241`).
2. Intake refuses the CSP's extra `x_*` columns (design.md section 1).
3. A counted input review is capped at 1,000 rows.
4. The path needs 9 to 10 separate rights, each requested on its own, some shown as raw keys (`apps/console/src/modules/identity/pages/access/live-model.ts:38-40`).
5. The upload form asks for 10 required values before it reads the file (`apps/console/src/modules/sources/pages/imports-service/Upload.tsx:158-208`).
6. Hand-offs to the colleague are invisible: there is no to-do list, and confirmation is reachable by link only.
7. The S04 tabs are mislabelled (`apps/console/src/planning/copy.ts:304-312`).
8. The subject is re-typed on every screen.
9. S01 is a status page with no guide.

The estimate is about 80 interactions and 27 typed fields for one month with two people.

# 3. Per-CSP environment matrix

## 3.1 AWS

Facts [D] (AWS Data Exports user guide, FOCUS 1.2 GA on 2025-11-19):

- **Tables and extra columns:**
  - `FOCUS_1_2_AWS` adds `x_Discounts`, `x_Operation` and `x_ServiceCode`, and has a time granularity of hourly, daily or monthly.
  - `FOCUS_1_0_AWS` also adds `x_CostCategories` and `x_UsageType`.
  - A billing view allows 2 exports per FOCUS table.
- **Export location and format:** the export is created in us-east-1. First delivery takes up to 24 h, then it refreshes at least daily. Formats are Parquet, gzip CSV or zip CSV, and a file either overwrites or adds a new version.
- **Scope:** a management account covers the whole organization. A member account covers itself only, and only since it joined the organization.
- **Bucket policy:** the bucket must grant `bcm-data-exports.amazonaws.com` `s3:PutObject` with source conditions. If the policy or the bucket owner changes later, the console shows "Invalid bucket".
- **Billing transfer (reseller model):** the bill-source account loses billed cost data, and its existing exports become "Unhealthy". The bill-transfer account gets "My view" and a showback view for each source.
- **Billing Conductor pro forma:** documented for CUR 2.0 through a billing-group view. Custom billing views are not supported, and split cost allocation must be off.
- **Quick-create link:** `https://{region}.console.aws.amazon.com/cloudformation/home?region={region}#/stacks/create/review?templateURL=…&stackName=…&param_X=…`. The template is hosted in S3, `NoEcho` parameters are ignored, and the user must still acknowledge IAM and press "Create stack".
- **Console path:** Billing and Cost Management → Data Exports → Create.

Unverified [U]:

- FOCUS with a billing-group (pro forma) view;
- CloudFormation `AWS::BCMDataExports::Export`;
- SSE-KMS bucket delivery;
- a deep link that prefills the Data Exports form.

Inference [I]:

- A deterministic role name plus a prefilled account ID and external ID lets the app build the role ARN and poll `AssumeRole`, so no ARN has to be pasted back.
- Vantage's `VantageHandshakeID` and `VantagePingbackArn` parameters suggest a callback, but how it works is not documented.

| Question | Options | Valid when | Result |
| --- | --- | --- | --- |
| A1 Billing role | Standalone, organization management, member, bill-transfer, bill-source | always | — |
| A2 Scope | Whole organization, this account, billing group or transfer customer | Whole organization: management or bill-transfer only. Billing group: Billing Conductor or bill-transfer only | Member and bill-source accounts get their own scope only |
| A3 Price basis | Billed, pro forma | A bill-source account cannot get billed data [D]. Pro forma needs a billing view | Pro forma with FOCUS is [U] |
| A4 Table | FOCUS 1.2 (default), FOCUS 1.0, CUR 2.0 | quota 2 per table | — |
| A5 Bucket | New, existing | Existing: warn that the policy is overwritten [D] | Quick-create stack |
| A6 Access | Cross-account role with external ID | always | Read-only on the prefix; `kms:Decrypt` if KMS [I] |

## 3.2 Azure

Facts [D] (Microsoft Learn: improved exports, dated 2025-06-26; supported offers, updated 2026-06-02; partners, 2026-01-08):

- **Dataset:** "Cost and usage details (FOCUS)", versions 1.0, 1.0r2 and 1.2-preview. Extra columns include `x_BilledCostInUsd`, `x_ResellerId`, `x_PartnerCreditApplied` and `x_SkuMeterId`.
- **FOCUS scopes:**
  - EA: enrollment, department, account, subscription;
  - MCA: billing account, billing profile, invoice section, subscription;
  - MPA: customer, subscription.
- **Not supported for FOCUS:** MOSP pay-as-you-go, management-group scope, classic CSP and sponsorship offers.
- **Destination and format:** blob storage, CSV or Parquet. Output is always partitioned with a `manifest.json`, under `container/dir/ExportName/YYYYMMDD-YYYYMMDD/RunID/`.
- **Timing:**
  - Daily month-to-date runs, which run twice a day on days 1 to 5.
  - Latency is 8 to 24 h for EA and MCA, and up to 72 h for pay-as-you-go.
  - The month closes about 72 h after it ends.
- **Firewalled storage:** must be in the same tenant. It needs the role-assignment write permission, the export's managed identity, and "Allow trusted Azure services". Without the permission the error is "Unauthorized … roleAssignments/write".
- **Price visibility:** customer-tenant users see retail prices only when the partner turns on the cost visibility policy (default No). They do not see partner earned credit.
- **Deploy to Azure:** `https://portal.azure.com/#create/Microsoft.Template/uri/{encoded template URL}`. The template must be public, Bicep is not supported, and the URL cannot prefill parameters.
- **Console path:** Cost Management → billing scope → Exports → + Create → Basics → Datasets → Destination → Review + create. The run state is shown in Run history, with "Run now".

Unverified [U]: billing-account scope through the ARM `scope` property. The Entra multi-tenant consent pages were not read.

| Question | Options | Valid when | Result |
| --- | --- | --- | --- |
| Z1 Agreement | EA, MCA direct, MCA through a partner, CSP partner (MPA), MOSP, classic CSP | can be detected after consent [I] | classic CSP: not supported [D] |
| Z2 Scope | as allowed by Z1 | Management group is not valid. MOSP has no FOCUS | MOSP: actual or amortized export, or move to MCA |
| Z3 Price basis | Invoiced (partner), retail (customer) | Retail only with the visibility policy on | Explain that the file carries no partner margin or credit |
| Z4 Storage | New, existing, firewalled | Firewalled: same tenant, plus the role-assignment permission | ARM template |
| Z5 Our read access | Multi-tenant app with consent and Storage Blob Data Reader, SAS, or federated credential | always | [I] |

## 3.3 Google Cloud

Facts [D] (Cloud Billing BigQuery export pages):

- **The FOCUS export is in Preview.**
  - It is a Google-managed, immutable linked dataset `gcp_billing_immutable_<billing account>_<location>`.
  - A system service account owns it and must not be removed.
  - Data is kept for 2 years, and row-level security cannot be applied.
- **Setup roles:** Billing Account Costs Manager or Billing Account Administrator, plus BigQuery Admin and Project IAM Admin.
- **Location:**
  - The US or EU multi-region backfills from the start of the previous month, over up to 5 days.
  - A regional location starts at the enable date.
  - The location cannot be changed.
- **Resellers:** a separate reseller rebilling export with repricing.
- **Third-party access:** an authorized view, with BigQuery Data Viewer on the view and BigQuery Job User.
- **Open in Cloud Shell:** only GitHub or Bitbucket repositories are allowed, and a repository that is not allow-listed runs without credential access.
- **Console path:** Billing → Billing export → BigQuery export → Enable → Save.

| Question | Options | Valid when | Result |
| --- | --- | --- | --- |
| G1 Account | Direct billing account, reseller, reseller sub-account | Reseller: offer the rebilling export | Whether a sub-account can create the FOCUS export is [U] |
| G2 Export | FOCUS (Preview), detailed + pricing | Preview: warn about the pre-GA terms | — |
| G3 Location | US or EU multi-region, regional | Regional: warn that there is no history | — |
| G4 Access | Authorized view + our principal | always | gcloud script |

## 3.4 Oracle and Alibaba (brief)

- **Oracle [D]:**
  - FOCUS cost reports are CSV.gz in an Oracle-owned bucket.
  - They are generated every 6 h, up to 24 h late, and kept for 1 year.
  - Access is through a cross-tenancy endorse policy.
- **Alibaba [D, search summary only]:**
  - FOCUS 1.0 export is in invitation-only preview.
  - The data is "for analysis only, not for reconciliation".

## 3.5 Failure states a wizard must detect

- **AWS:**
  - `AssumeRole` denied or wrong external ID;
  - "Invalid bucket";
  - no objects after 24 h;
  - exports "Unhealthy" after a billing transfer;
  - KMS decrypt denied [I].
- **Azure:**
  - "Unauthorized … roleAssignments/write";
  - a failed run in Run history;
  - storage firewall;
  - a new subscription, which can wait up to 48 h for Cost Management.
- **GCP:**
  - "Invalid dataset region";
  - a CMEK organization-policy failure;
  - the system service account removed;
  - backfill pending for up to 5 days.
