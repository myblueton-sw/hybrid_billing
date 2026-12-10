---
type: Design
title: HYB-489 PR B, multi-cloud synthetic demo data set
description: Replaces the three-row demo file with a deterministic synthetic data set of four providers, four customers, nine billing accounts and four months (about 3,200 FOCUS 1.2 rows), loaded through the existing upload, connection, normalization, pricing and charge commands. The console button and hb-demo-load now take the same server path, an earlier store is reported honestly, and the collected FOCUS overview gains an additive provider_names field that the console shows next to each provider ID.
status: draft
ticket: HYB-489
updated: 2026-12-10
tags: [HYB-489, demo, focus, overview, console, synthetic-data]
sources:
  - resource: ../HYB-480/step1f.md
  - resource: ../HYB-481/demo-walkthrough.md
  - resource: ../HYB-484/design.md
  - resource: ../HYB-485/design.md
  - resource: ../../../apps/api/demoload/catalog.go
  - resource: ../../../apps/api/demoload/dataset.go
  - resource: ../../../apps/api/demoload/flow.go
  - resource: ../../../apps/api/demoload/customers.go
  - resource: ../../../apps/api/demoload/charge.go
  - resource: ../../../apps/api/demoload/connection.go
  - resource: ../../../apps/api/demoload/remote.go
  - resource: ../../../apps/api/demoload/steps.go
  - resource: ../../../apps/api/cmd/hb-demo-load/main.go
  - resource: ../../../apps/api/server/demoload.go
  - resource: ../../../apps/api/server/focusoverview.go
  - resource: ../../../apps/api/server/focusoverviewbody.go
  - resource: ../../../apps/console/src/modules/sources/collected-focus/provider-label.tsx
  - resource: ../../../apps/console/src/modules/sources/collected-focus/api.ts
  - resource: ../../../packages/contracts/focus/1.2.json
---

# HYB-489 PR B: multi-cloud synthetic demo data set

**Problem.** After a demo load the console's cloud cost screens showed one account, one month and three rows, so they looked empty (owner, 2026-12-10). This change fills them with a meaningful, still synthetic, data set.

Branch `feat/HYB-489-demo-dataset` from `origin/main` at `81ffec83`. Machine `macbook_pro`.

# 1. Decisions

| # | Decision | By |
| --- | --- | --- |
| D1 | Real provider display names (AWS, Microsoft Azure, Google Cloud) may appear on synthetic data; the data stays synthetic and every account and subaccount name says "(synthetic)". | Owner, 2026-12-10 |
| D2 | Four providers `sample-provider-01..04` labelled AWS, Microsoft Azure, Google Cloud and VMware vSphere (on-premises): the hybrid story. | Root |
| D3 | The chargeable month stays the first month after today; no billing rule changes. | Root |
| D4 | New demo customers are created only through existing commands (`organization.*`, `contract.terms_*`, `contract.start_*`). | Root |
| D5 | FOCUS 1.2 commitment and marketplace mapping is out of scope. | Root |
| D6 | `.local/datasets/focus/six-provider.csv` is not reused (FOCUS 1.0, mixed licence, no attribution record). The data is generated. | Root |

What D1 permits: the four display names in `ProviderName`, `PublisherName`, `InvoiceIssuerName` and the overview label. It does not permit real accounts, real prices as a claim, or any customer data. Unit prices are plausible round figures, not quotes of any provider's price list. AWS-style account IDs are only the documented placeholders `111122223333`, `444455556666` and `777788889999`, used as both billing account and subaccount; a test keeps it so.

# 2. Data set (`apps/api/demoload/catalog.go`, `dataset.go`)

`BuildDataset(today)` is a pure function of the reference day and the fixed seed `4890001` (PCG from `math/rand/v2`, integer arithmetic only). Version marker `hb-demo-multicloud-1`.

- **Months.** M+1 is `FirstMonthAfter(today)`, the loader's existing rule. The set holds M-2, M-1, M (history and current) and M+1 (chargeable, future-dated as before).
- **Providers.** `sample-provider-01` AWS, `-02` Microsoft Azure, `-03` Google Cloud, `-04` VMware vSphere (on-premises). Each has 6 to 9 services with realistic names (compute, containers, storage, databases, network, analytics, monitoring) and 2 or 3 regions.
- **Customers.** `sample-le-north` (existing, contract `sample-contract-01`, pass-through) and three new ones created by the loader: `demo-retail` (markup 0.08), `demo-fintech` (markup 0.12), `demo-media` (markup 0.1), each with a billing profile `demo-<name>-profile` and a resale contract `demo-contract-<name>` issued by `sample-le-seller`.
- **Accounts (9).** Exactly one per customer is the charged (primary) account.

| Key | Customer | Provider | Billing account | Charged |
| --- | --- | --- | --- | --- |
| north-aws | sample-le-north | AWS | `111122223333` (the connection account) | yes |
| north-azure | sample-le-north | Microsoft Azure | `synthetic-ea-north-01` | |
| retail-aws | demo-retail | AWS | `444455556666` | |
| retail-gcp | demo-retail | Google Cloud | `0SYNTH-RETAIL-000001` | yes |
| fintech-azure | demo-fintech | Microsoft Azure | `synthetic-ea-fintech-01` | yes |
| fintech-vsphere | demo-fintech | VMware vSphere | `vsphere-synthetic-fintech-dc1` | |
| fintech-aws | demo-fintech | AWS | `777788889999` | |
| media-gcp | demo-media | Google Cloud | `0SYNTH-MEDIA0-000002` | |
| media-vsphere | demo-media | VMware vSphere | `vsphere-synthetic-media-dc2` | yes |

- **Rows.** 60 to 120 per account-month, 36 files. On the reference day 2026-12-10 the set has 3,169 rows (hard limit below 10,000, the overview's counted-row bound).
- **Charge categories.** `Usage` for most rows; one `Purchase` row (the provider's support plan, about 4 %); one `Tax` row (about 3 %) in M-2, M-1 and M only; a `Credit` row in about a third of the files. No `Tax` row in M+1, because capture needs a pricing quantity and SKU on every row and the FOCUS 1.2 contract forbids both on `Tax` rows.
- **Amounts.** USD only. A per-account base of USD 2,500 to 30,000 per month grows 0 to 8 % per month with ±3 % noise. Unit prices have 4 decimals and quantities 2, so `ListCost = ListUnitPrice x PricingQuantity` and `ContractedCost = ContractedUnitPrice x PricingQuantity` hold exactly (the contract's product checks); costs have 2 to 6 decimals. `BilledCost = EffectiveCost = ContractedCost`, except a credit's negative billed cost against zero list and contracted cost.
- **Columns.** Only FOCUS 1.2 headers. The mapped ones are those of `packages/contracts/focus/1.2.json`; `BillingAccountName`, `ChargeDescription`, `RegionId`, `RegionName`, `SkuId` and `SubAccountName` are also written and declared as `ignored_columns` on each mapping, an existing option of `normalization.mapping_declare`. Regions are therefore in the raw files but not shown on screens (no region field exists in the contract).

Totals per provider and month on the reference day 2026-12-10 (exact sums of `BilledCost`, USD):

| Provider | 2026-10 | 2026-11 | 2026-12 | 2027-01 |
| --- | --- | --- | --- | --- |
| AWS | 27213.690191 (237 rows) | 29188.052015 (251) | 31087.161495 (294) | 32550.521337 (272) |
| Microsoft Azure | 29558.749483 (187) | 29455.452315 (202) | 31812.931422 (168) | 32738.575813 (172) |
| Google Cloud | 37635.393824 (205) | 39488.699335 (200) | 40422.708502 (142) | 42933.351274 (192) |
| VMware vSphere | 20926.999485 (148) | 21082.90948 (180) | 20556.622645 (151) | 20227.66656 (168) |
| All | 115334.832983 (777) | 119215.113145 (833) | 123879.424064 (755) | 128450.114984 (804) |

The set moves with the reference day, so these figures hold only for a reference day in December 2026; the golden digest test pins them.

# 3. Delivery

| Account-month | Path |
| --- | --- |
| north-aws M and M+1 | the step 1f connection: `conn-1` from `setup-1`, one AWS Data Exports layout per month written to the reader's source directory, one Check now, the loader waits until both months are registered deliveries. The connection window starts at the current month (`modules/focusconn/store.go`), and on the sample seed a Check now also reads the next month (step 1f section 3), so M-1 and M-2 cannot come through it. |
| north-aws M-2, M-1, and all other accounts | `intake.source_upload` by hand (admin). Only one account has a cloud setup; registering eight more AWS-only setups would not reach the Azure, Google Cloud and vSphere accounts either. |
| any account, when no reader job runs | by hand, with the existing `skip connection: <reason>; every file is uploaded by hand instead` step. |

Every file is then published (`intake.source_publish`, admin2) and normalized (`normalization.normalization_run`, admin) with the file's exact total as `expected`; every run must end `closed` and `counted`. The overview counts one run per provider, account and month, so the load gives 36 counted runs.

**Who does what.** admin3 runs the two cloud setups and creates the three parties and billing profiles; admin declares mappings, proposes contract terms and starts, uploads, runs and prepares input reviews; admin2 approves mappings and contracts, publishes, confirms reviews and proposes bindings and policies; admin3 approves bindings and policies and requests charge approval. The roles stay four-eyes as before.

**Rate limit.** Commands are limited per user to a burst of 60 and one per second (`server.go` `CommandLimits`). The load needs about 93 admin and 75 admin2 commands, so the client now waits and retries on `rate_limited`, using `retry_after_ms` clamped to 100 ms to 1 s, at most 30 times per command.

**Time budget.** The server runs the whole load under one context with `demoload.LoadBudget` (2 minutes); every API call checks it first, and a load that runs over ends `failed` with "the demo load did not finish within 2m0s". Stopping the API cancels the same context. `hb-demo-load` reads the job for the budget plus 30 seconds (600 reads, 250 ms apart) before it gives up.

**Timing evidence.** The load time is measured only on real binaries (section 8): 34 s for the console endpoint and 34 s for `hb-demo-load`. The server tests advance a fake clock by one second per poll so that the rate limit refills, so their durations are not timing evidence.

# 4. Charges

For each customer and only its charged account's M+1 run: binding (`Usage` to `csp_usage`, `Purchase` to `service_fee`, `Credit` to `csp_usage`; class, quantity and SKU fields; one provider, one account), policy (pass-through for north, markup for the others; `Eligible` `csp_usage` and `service_fee`; quantum 0.01 half-even, unchanged profile), `charge_link.record`, input review prepare and confirm, `pricing_policy.capture`, `financial_charge.request`. Four requests stay pending in the approval inbox. One charge per customer is the existing rule: one live link per scope and period (`modules/pricingpolicy/binding.go`), so the other eight accounts' M+1 data is collected and shown but not charged.

Credit rows are mapped to `csp_usage`, so under the existing rating behaviour a customer's markup applies to its credits as well as its usage (a credit lowers the marked-up total by the credit plus its markup). This is the current engine's behaviour, not a new rule.

The binding no longer maps `service`: the rating engine accepts only ID-shaped service keys (`modules/rating/rate.go` `read`), and real service names such as "Amazon Elastic Compute Cloud" contain spaces. No calculation, rounding, FX or permission rule changed.

IDs: north keeps the earlier names (`focus-<M+1>`, `-review`, `-binding`, `-policy`, `-candidate`, `-charge`); every other run is `demo-<month>-<account key>` and the other customers' charge IDs add the same suffixes to their charged run.

# 5. One path for the button and the command line

- `hb-demo-load` now signs in as admin, posts `/api/v1/demo/load` and prints the server's steps as they arrive (`demoload.Remote`). The command line and the console button therefore run the same loader inside the server, with the same connection path. Flags: `-api`, `-origin`, and `-approve`, which after the load approves the pending `focus-<month>-charge` request as admin and reads its preview. `-fixture` is removed: the server loader has no file input.
- The embedded copy of the three-row file (`apps/api/demoload/demo-1.2-2027-01.csv`) and its shift helpers are removed. `tests/fixtures/focus/demo-1.2-2027-01.csv` stays; other tests and the manual walkthrough use it.

**Earlier stores.** `loadedBefore` now looks for the data set's marker run, `demo-<M-2>-north-aws`. If it exists the loader stops with `already loaded` and the job ends `done`, as before. If only earlier artifacts exist (run `focus-<M+1>` or the demo setups), the loader stops with `earlier data: ... exist on this start without the hb-demo-multicloud-1 data set` and the job ends `failed` with "this start holds earlier demo data, not the multi-cloud demo data set; restart the demo server with a new data directory". If the marker run exists but the last charge request of the load (`demo-<M+1>-media-vsphere-charge`) does not, an earlier load stopped part way: the loader stops with `partly loaded: ...` and the job ends `failed` with the existing "demo data was partly loaded by an earlier run" line, instead of `done`. A retry after a failed run still ends `failed` with that line. The job keeps up to 160 step lines (was 64); a full load writes 72. The console reads the same limit (`demoLoadMaxSteps` in `apps/console/src/service/demo-load.ts`), and a server test fails when the two differ; before this the console refused any answer over 64 steps, so the button never reported a full load as ready.

# 6. Public contract: `provider_names` on the overview

`GET /api/focus-overview` (native `hb-api` handler, HYB-485) gains one top-level field. It is additive; no existing field changes, and the snapshot formulas are unchanged.

```json
"provider_names": [
  {"provider": "sample-provider-01", "name": "AWS"},
  {"provider": "sample-provider-02", "name": "Microsoft Azure"}
]
```

- One entry per provider in `options.providers` whose authorized counted rows carry exactly one distinct, non-blank FOCUS `ProviderName` (normalized field `service_provider_name`) of at most 128 Unicode code points; other providers are left out. Sorted by provider. An empty list when there are no rows.
- Trimming and blankness follow JavaScript `String.prototype.trim`: Unicode white space and U+FEFF are removed from both ends, U+0085 is kept. A name of only U+FEFF is blank. The server and the console both count code points, so a name of 128 astral-plane characters (256 UTF-16 units) is kept on both sides.
- It is computed from all authorized rows of the session workspace, not from the selection, so the label does not change with a filter.
- It is not part of `source_snapshot` or `snapshot`: those keep their HYB-485 formulas (pinned against Python), so a pinned page stays valid. A changed name with unchanged rows is impossible here, because the name comes from the same counted rows.
- The Python reader does not send the field. The console treats an absent field as no names (section 7). The console golden `native-overview.fixture.json`, written by the Go test, now carries `[{"name": "SyntheticProvider", "provider": "sample-provider-01"}]`.

# 7. Console

`collected-focus/provider-label.tsx` never refuses an overview because of this field. It keeps only entries that name a listed provider once with a non-blank name of 1 to 128 code points, and drops the rest; a field that is not a list gives no names. It renders `ProviderLabel`: the display name followed by the provider ID in muted text, both isolated with `bdi` (the ID left-to-right) for Arabic. Without a name the ID shows exactly as before. Filter options read "AWS (sample-provider-01)" with the ID as the value.

Where: U01 overview (provider filter, provider amounts, account and row provider cells), S04 collected view (filter, account list, usage table, row detail header), B08 billing runs (filter, account scope line), B01 infrastructure cost (filter, row identity line only). `shared/PermittedOptions.tsx` gains an optional `label` prop for the option text. No new visible copy.

In U01 the account table's provider cell now wraps and the provider ID never breaks inside itself; the narrow-screen provider card row grows to fit a two-line label (`overview/focus.css`, three rules). Without these the longest label overlapped the next column at 1440 px and the next card line at 390 px.

**Existing behavior, not changed here.** B01 sends `provider=VMware` when no provider is chosen (`infrastructure-cost/Screen.tsx`, since HB-101), which the API refuses as `selection_unavailable`, so the B01 summary opens with "source unavailable" until a provider is chosen. B01, B04 and B05 defaults belong to a separate change in progress.

# 8. Verification

See the change report for the commands and counts; summary on `macbook_pro`, darwin/arm64:

- `go vet ./...` and `go test ./...` in `apps/api`: recorded in the change report.
- Demo package: golden digest `5be1310d…282c65` for 2026-12-10; every file parses as one account, currency and month; exact per-file sums; 60-120 rows; rows inside their billing period; FOCUS 1.2 headers only; the product checks; tax rows only before M+1; USD 2,000 to 40,000 per account-month.
- Server: the console endpoint load reaches `done` with 36 counted runs, four providers with their names, four months, nine accounts, 3,169 authorized rows with the exact grand total, no rows in another workspace, three started contracts and four pending charge requests; the connection path registers two deliveries (101 and 62 rows); without a reader every file is uploaded.
- `hb-demo-load` against its in-process test server, then `-approve` approves `focus-2027-01-charge` and the preview reads `preview_not_issued`.
- Real binaries on a scratch data directory outside the repository: the console endpoint load finished `done` in 34.1 s (server log, start to finish); `hb-demo-load` on a second fresh data directory finished in 34 s with 74 lines, 34 files by upload and 2 by connection; a second run with `-approve` reported the earlier load and approved `focus-2027-01-charge`.
- Console button path after the step-limit fix, real `hb-api` on a fresh data directory: Generate demo data, then "Demo data is ready" after 35.0 s with no "did not answer" line; Reload screen shows 3,169 rows and four providers, and a fresh page load still shows the ready status. Before the fix the same run never reached the ready text, because the console refused the 72-step answer.
- Rendered with headless Chromium against Vite: U01, B01 (summary and cost items with a provider chosen), S04 collected, B08, B09 and S01 in English, Korean and Arabic at 1440 and 390 px. Owner screen acceptance is not claimed.

# 9. Facts, assumptions, limits

- **Fact.** Admins hold different rights: uploads and runs need admin's preparer bundle (an upload as admin3 answered 403), publishing and confirming need admin2, contract approvals need admin2 (admin3 lacks `ApproveContractChanges`).
- **Fact.** `apps/api/server/demofocus.go` is unchanged; the delivery function already accepted several objects in one call.
- **Assumption.** The display names are accurate enough for a demo; they are labels on synthetic rows, not claims about any provider's prices or bills.
- **Limit.** One charge per customer (section 4). Regions are only in the raw files. The connection covers one AWS account. Load time is bounded by the per-user command rate (about 35-50 s). A restart in a later month moves every ID and month; use a new data directory.
- **Limit.** `step1f.md` and the HYB-484 design describe the earlier three-row file; they are step records and are not rewritten. The walkthrough is updated.
- **Residual.** Owner screen acceptance and native-language review of the screens remain open.
