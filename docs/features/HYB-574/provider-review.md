---
type: Report
title: Provider coverage in connection setup
description: Comparison of administrator entry, authorization, collection and monitoring with the existing provider contracts.
status: draft
ticket: HYB-574
updated: 2026-12-31
---

# Provider coverage in connection setup

**Changes required.** [HYB-574](https://linear.app/myblueton/issue/HYB-574) · [PR 1003](https://github.com/myblueton-sw/hybrid_billing/pull/1003) · 6f07cc221943da0de6716d58b786ac02627f513c · mac_mini · 2026-12-31. Root traced the standard, private and demo routes and tested the local sample. Claude CLI ui-designer (claude-fable-5-2) independently reviewed the journey against three Korean renders and selected route, setup and design sources. The [earlier checks](verification.md) cover layout and the paths exercised. They missed provider reachability.

## Where coverage diverged

The [onboarding design](../HYB-538/focus-onboarding.md) lines 18 and 32–43 requires an operator without AWS to start with a qualified provider. The [provider work](../HYB-538/provider-contracts.md) lines 12–24 explicitly left UI integration outside its scope. The [redesign](design.md) then specified AWS and practice as the add choices. This lost the provider-first requirement before implementation.

The 21 [display IDs](../../../apps/console/src/app/provider-names.ts) match the [approval fields](../../../tools/focus_approve.py) lines 21–54. [FirstRead.fetch](../../../modules/focus_import/first_read.py) lines 423–477 dispatches all four collection methods. Each still requires appropriate configuration, permissions and source evidence.

| Method | Providers | Required distinction |
| --- | --- | --- |
| Object storage | AWS, Azure, OCI, Alibaba Cloud, Huawei Cloud, Nebius, OVHcloud, STACKIT, Tencent Cloud | Verify export scope and complete delivery |
| Query | Google Cloud, Snowflake, Databricks | Confirm account, view, period and query cost |
| Direct API | Cloudflare, CoreWeave, Grafana Cloud, IBM Cloud, Magalu Cloud, Vercel | Distinguish usage from billable amounts |
| Generated report | MongoDB Atlas, Pinecone, Redis Cloud | Distinguish a submitted request from a verified download |

## Blocking findings

1. **Add excludes qualified alternatives.** [App](../../../apps/console/src/app/App.tsx) lines 205–225 limits the chooser to demo administrators. [ConnectionJourney](../../../apps/console/src/app/ConnectionJourney.tsx) lines 90–143 offers AWS and synthetic practice. The standard wizard [starts with AWS](../../../apps/console/src/modules/onboarding/setup/Start.tsx) and the [wizard contract](../../../packages/contracts/onboarding/csp-rules.json) contains only AWS. Adding provider buttons to that wizard would misroute users. Offer provider selection first, derive actions from actual capability and role, and keep practice separate. Demo bulk selection and version badges cannot establish eligibility.
2. **Approval and setup are disconnected.** The private [directory](../../../apps/console/src/app/FocusDirectory.tsx) lines 11–91 branches to guided setup for AWS, Azure, Google Cloud and OCI. The other 17 have guidance and file preview there. [ProviderSetup](../../../apps/console/src/app/ProviderSetup.tsx) lines 6–98 expects technical profiles and out-of-band help. [Automatic collection](../../../apps/console/src/app/CollectionSchedule.tsx) lines 297–398 can stop at a missing-worker notice or show manual instructions alongside approval commands. For example, the CoreWeave [file guidance](../../../apps/console/src/app/focus-access.ts) is inappropriate for a JSON API read. Identify the missing dependency, offer a scoped expiring administrator handoff and resume after verification. Keep secret provisioning outside the console.
3. **Ambiguous accounts look selected.** CollectionSchedule lines 112–132 and 324–365 select the first pinned item or first matching account. [Collector links](../../../apps/console/src/app/CollectedCosts.tsx) lines 38–48 lose practice context. Require explicit choice for multiple matches and preserve the return context. Selection alone did not start a job.
4. **Monitoring splits across destinations.** [Hub](../../../apps/console/src/modules/onboarding/setup/Hub.tsx) lines 82–126 and [CloudConnections](../../../apps/console/src/modules/onboarding/setup/CloudConnections.tsx) lines 332–350 use setup records. The nine navigation links include import history, while automatic receipts live in CollectionSchedule lines 590 onward. Show each authorized connection's scope, last verified delivery, actual next attempt and one relevant action together. Reserve settlement and invoicing for secondary tasks. Replace fixed timing promises with worker state and distinguish provider publication from polling.

## Evidence and acceptance

- The six offline suites under [focus_import](../../../tests/focus_import) passed 122 tests on Python 3.12 with the [service dependencies](../../../tools/console-service-requirements.txt). Suites covered direct, object, report/query, first read, schedule and scheduled connections.
- Korean Chromium at 1440 px on the isolated local sample showed nine navigation links, AWS plus practice, 21 demo rows and the worker dependency message with scheduling disabled. A separate intercepted demo schedule GET returned synthetic Azure and two Google Cloud records. Switching to Google Cloud selected gcp--a and dropped practice=1. No scheduler command was sent.
- Before acceptance, test a standard Azure-only workspace without AWS, each collection method, competing scopes, missing worker, denied access, expired approval, resumed setup, delayed first delivery and a second unattended check. Verify return to the same account and receipt across roles, languages, RTL and narrow screens. Keep usage-only and estimated records out of billing. Recheck changed design and behavior with independent reviewers.
- No live provider, grant, financial action or deployment was exercised. Private and standard routing findings came from source inspection. Owner screen acceptance remains open.
