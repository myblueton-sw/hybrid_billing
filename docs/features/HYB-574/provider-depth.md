---
type: Report
title: Provider connection depth and release gaps
description: Per-provider activation, scheduler, receipt, navigation and prerequisite results for 21 synthetic accounts.
status: draft
ticket: HYB-574
updated: 2026-12-31
---

# Provider connection depth and release gaps

[HYB-574](https://linear.app/myblueton/issue/HYB-574) · [PR 1003](https://github.com/myblueton-sw/hybrid_billing/pull/1003) · 81eac5e114bbed366e4316c6600ca3e9a42315d5 · mac_mini · 2026-12-31

**Internal flow passed for 21 of 21. Live qualification remains open for 21 of 21.** This review adds coverage to the [activation verification](verification.md#simple-activation-verification-after-dc534b73). The earlier AWS local inventory used no remote S3 account. No live credentials, provider calls, postings or release approval were involved.

## What ran

Root exercised the compiled console in Chromium with a fresh seed-none Go server, one synthetic administrator and 21 separate installation-bound approvals staged using the [approval function](../../../tools/focus_approve.py). The operator opened each provider, checked its exact masked account, started it in the UI and inspected the real schedule POST and response. For each account the runner opened management, checked two delivered rows, used Check now, opened cost exploration and then billing inputs, and verified the selected connection ID in both views. The final worker results contained exactly one two-row entry per account, with no extra entry after the repeated read.

The temporary runner used the [real worker](../../../tools/focus_schedule.py) with outbound sockets blocked and the same three substitutions as [the scheduled tests](../../../tests/focus_import/test_scheduled_connections.py) lines 106–161. Synthetic HTTP responses, object listing and reads, and query rows replace provider boundaries. This exercises the actual console, Go authorization, worker queue, persistence, reporting delay, filtering and navigation. It cannot establish real export setup, provider authorization, remote schema compatibility or pricing. The repeat used an explicit command. The previous isolated Azure sample separately demonstrated unattended checks.

## Per-provider results

All rows passed UI selection, explicit activation, receipt, repeat, cost explorer and billing-account routing. First and repeat show worker outcomes. The dependency column records what the base [service packages](../../../tools/console-service-requirements.txt) lacked on Python 3.12. The last column names a live check still required for each provider. All checks there are unverified.

| Provider | Method | First | Repeat | Additional SDK | Outstanding live check |
| --- | --- | --- | --- | --- | --- |
| AWS | Storage | Verified | Unchanged | None | STS principal, export ARN and S3 manifest |
| Microsoft Azure | Storage | Verified | Unchanged | azure-identity, azure-storage-blob | Entra identity, Blob listing and manifest count |
| Oracle Cloud | Storage | Verified | Unchanged | oci | Tenancy, home region and report access |
| Alibaba Cloud | Storage | Verified | Unchanged | oss2 | OSS scope and archive completeness |
| Huawei Cloud | Storage | Verified | Unchanged | esdk-obs-python | OBS delivery and local month |
| Nebius | Storage | Verified | Unchanged | None | Regional bucket and inventory |
| OVHcloud | Storage | Verified | Unchanged | None | S3 endpoint and export prefix |
| STACKIT | Storage | Verified | Unchanged | None | Object scope and delivery completeness |
| Tencent Cloud | Storage | Verified | Unchanged | cos-python-sdk-v5 | COS access and final monthly delivery |
| Google Cloud | Query | Verified | Unchanged | google-cloud-bigquery | BigQuery view, job rights and byte cap |
| Snowflake | Query | Verified | Unchanged | snowflake-connector-python | OAuth, billing role and warehouse |
| Databricks | Query | Verified | Unchanged | databricks-sql-connector | Warehouse, estimated view and billing exclusion |
| Cloudflare | API | Verified | Unchanged | None | Cost entitlement and tier coverage |
| CoreWeave | API | Verified | Unchanged | None | Organization, usage pages and absence of monetary charges |
| Grafana Cloud | API | Verified | Unchanged | None | Organization read scope and hourly boundaries |
| IBM Cloud | API | Verified | Unchanged | None | Enterprise permission and compressed report |
| Magalu Cloud | API | Verified | Unchanged | None | Consumption entitlement and pagination |
| Vercel | API | Verified | Unchanged | None | Team or organization scope and calendar |
| MongoDB Atlas | Report | Pending then verified | Pending then unchanged | None | Invoice, task status and download |
| Pinecone | Report | Pending then verified | Pending then unchanged | None | Enterprise entitlement and export completion |
| Redis Cloud | Report | Pending then verified | Pending then unchanged | None | Account and user credentials, report polling |

## Separate checks and gaps

- The [direct](../../../tests/focus_import/test_direct_contracts.py), [storage](../../../tests/focus_import/test_object_contracts.py), [report and query](../../../tests/focus_import/test_report_query_contracts.py), first-read, schedule and scheduled-connection suites passed 145 tests. The synthetic projection produced USD 10.02 for each of 19 eligible inputs, usage only for CoreWeave and an estimate for Databricks. No invoice was issued.
- Eight providers needed separate packages, as the [installation guide](../HYB-538/focus-onboarding.md#scheduled-collection) anticipates. In a disposable environment on the same machine, the nine packages in the table installed alongside the base requirements. The 13 module and symbol probes passed. Import success establishes no network or permissions result. No deployment environment was modified.
- In separate temporary directories, missing credential bundles for 18 providers and missing Google Cloud credentials produced identity failures without cost entries. With the extra SDKs installed and empty profiles, AWS and OCI reported the generic failed state and produced no costs. This is a diagnosis gap in [worker failure handling](../../../modules/focus_import/schedule.py) lines 378–387 and [console labels](../../../apps/console/src/app/schedule-view.ts). Removing approvals for all 21 withheld the corresponding accounts from activation and exposed no costs. These probes used no earlier verified delivery.
- For release, obtain explicit authorization for each test account and its bounded cost exposure. Use a real least-privilege identity, verify a single declared period against provider evidence, observe a second unattended read, and check permission removal and recovery. Keep customer billing disabled for unqualified amounts. The [provider contracts](../HYB-538/provider-contracts.md) describe the underlying source limits.
