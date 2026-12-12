---
type: Runbook
title: HYB-481 step 9, demo walkthrough for owner acceptance
description: Guides the owner through the first goal on a local sample start, from FOCUS ingestion to the pre-issuance preview, playing the three demo administrators, and lists the known limitations and the rendered checks owed for owner screen acceptance.
status: draft
ticket: HYB-481
updated: 2026-12-12
tags: [HYB-481, demo, runbook, owner-acceptance]
sources:
  - resource: step8-design.md
  - resource: step5b-design.md
  - resource: step2b-design.md
  - resource: step6-design.md
  - resource: ../HYB-209/step10-design.md
  - resource: ../../../apps/api/cmd/hb-api/main.go
  - resource: ../../../apps/console/proxy-config.ts
  - resource: ../HYB-484/design.md
  - resource: ../HYB-480/step1f.md
  - resource: ../HYB-489/design.md
---

# HYB-481 demo walkthrough

**Reader:** the owner.
**Goal:** walk the first goal on screens and record screen acceptance.

The first goal has five parts:

1. FOCUS ingestion
2. Customer onboarding
3. Pricing and calculation
4. Review and approval
5. Pre-issuance preview

The run is a local sample start with synthetic data only. Real accounts, payments, messages and issuance are out of scope.

Facts come from main `6c488b98`; step 5b-6 updated the sample file, the B04 examples and the customer note from main `0d6b5e0c`. Each section is marked either **observed** or **from code, not run**. Section 8 says what was actually run. The path:line evidence is in section 9.

# 1. Before you start

- **Tools.** Go, and Node.js 22.12 or later with npm (`apps/console/package.json` `engines`). Install the console once from `apps/console` with `npm ci --ignore-scripts` (`apps/console/README.md`).
- **Browser profiles.** The console keeps one signed-in session per browser profile. Use three separate browser profiles, one per demo user, or sign out and sign in again each time you switch users.
- **Sample FOCUS file.** Upload `tests/fixtures/focus/demo-1.2-2027-01.csv` as it is. It is synthetic only: three rows for account `synthetic-account-a`, billing period January 2027, billed total `USD 0.200000000000000001`.
  - **Why January 2027.** A pricing policy or charge binding must start after the current UTC day (`modules/pricingpolicy/version.go:150`), and the started API uses the wall clock. The server tests run with a clock in November 2026, so they move the October fixture to December 2026 in memory (`candidatefocus_test.go:37`, `step5a-design.md` section 1). On a live start on or after 2026-12-01, December can no longer be priced.
  - **Content.** The demo file has the same bytes as the tested December upload, including the extra 18-digit row `focusFineRow`, with every date one month later. The October fixture `synthetic-1.2.csv` and its tests are unchanged.
  - **Valid until 2026-12-31 (UTC).** From 2027-01-01, a January start is refused. Then shift every date in a copy of the file, and the dates in sections 4.1 and 4.3, to the next month that starts after today. The demo data loader (HYB-484) does this by itself: it moves its built-in copy to the first month after today.

# 2. Start the servers (from code, not run on the owner ports)

Run each command from the repository root in its own terminal.

**API (port 8820).**

```sh
go run ./apps/api/cmd/hb-api -data <new-empty-directory> -console-origin http://127.0.0.1:8831
```

- **Defaults.** The API listens on `127.0.0.1:8820` and uses the `sample` seed. It accepts loopback addresses only.
- **Demo grants.** A sample start turns on the step 8 demo grants. They are valid for 24 hours from the start, and a restart provisions them again.
- **`-console-origin` is required for 8831.** Without it, only the 5173 and 4173 Vite origins are allowed. The activation links also take their address from the first `-console-origin`.
- **Data directory.** Give a path that does not exist yet. The API creates it with owner-only permissions. An existing directory must belong to you and be owner-only, and a symlink is refused. Use a new directory for each clean walk.
- **Ready.** The log shows `demo grants active for sample users` with `hours=24`, then `activation links written` and `listening`.

**Console (port 8831).** From `apps/console`:

```sh
HB_GATED=1 npm run dev -- --port 8831 --strictPort
```

- **Proxy.** The console sends `/api/v1` and `/api/approval-review` to `http://127.0.0.1:8820` (`proxy-config.ts`), which matches the API port. `HB_GATED=1` sends the six FOCUS reader paths to the API as well, instead of to Python readers that this walk does not start.
- **Windows.** The `VAR=value` prefix is POSIX shell syntax. In PowerShell, set `$env:HB_GATED="1"` first, then run the npm command.
- **Address.** Open `http://127.0.0.1:8831/?service=api&lang=en`. Use `lang=ko` or `lang=ar` for the other languages. `service=api` selects the signed-in service mode.

# 3. Sign in as the demo users (HYB-483)

1. Open the sign-in page. Under **Demo accounts**, choose the login to play. The button fills workspace `sample-workspace`, the login and the password made at this start, and signs in ([HYB-483 design](../HYB-483/design.md)).
2. When a command asks for the password again (step-up), choose **Use demo password**.
3. Each start makes new passwords. The activation file now holds only the member's link.

The member login is not used. Its invitation is not accepted during the start, so it holds no demo right.

| Short name | Login | Role in the walk |
| --- | --- | --- |
| admin | `admin@example.invalid` | uploads, runs, prepares, sets up the customer, approves the charge |
| admin2 | `admin2@example.invalid` | approves the mapping, publishes, confirms the input, activates the attribution, proposes billing setup, links the run, captures |
| admin3 | `admin3@example.invalid` | approves billing setup, requests charge approval |

## Optional: preload the path (HYB-484)

To review screens with records already present, load the demo data instead of walking section 4 by hand. There are two ways:

- **In the console.** Sign in as admin, admin2 or admin3. In the header, choose **Generate demo data** (데모 데이터 생성). The status line shows progress. When it says the data is ready, choose **Reload screen**.
- **From the command line.** From the repository root, after the API is ready:

```sh
go run ./apps/api/cmd/hb-demo-load -api http://127.0.0.1:8820
```

- **Same path for both.** The command line loader asks the API to run the same load as the button and prints its steps (HYB-489). Flags: `-api`, `-origin` and `-approve`.
- **What it loads (HYB-489).** A synthetic multi-cloud data set: four providers shown as AWS, Microsoft Azure, Google Cloud and VMware vSphere (on-premises), four customers (`sample-le-north` and the new `demo-retail`, `demo-fintech` and `demo-media`, each with a billing profile and a resale contract), nine billing accounts and four months: two months before the current one, the current month, and the next month, which is the chargeable one. About 3,200 FOCUS 1.2 rows in USD with compute, storage, database, network and support charges, some credits, and tax in the first three months. All names say "(synthetic)"; the data is generated, not copied from a provider.
- **How.** It signs in as the three demo users and runs real commands through the public API: two AWS cloud setups (one finished, one in progress), four FOCUS mappings, the three new customers and contracts, one upload, publication and normalization run per account and month, the input review and charge path of sections 4.1 to 4.4a for one account per customer, and the demo customer of 4.2. Each step gives one line. Passwords are never shown.
- **Connected source (HYB-480 step 1f).** The finished setup registers a FOCUS connection for the north AWS account (`111122223333`). Synthetic AWS exports for the current and the next month land in the reader's local source directory, **Check now** runs, and the connection registers both deliveries instead of a hand upload. Onboarding then shows the connection as Receiving data with its last delivery. The other months and accounts are uploaded by hand. With no `--focus-*` flags, the API derives `<data>-focus/` next to the data directory for this; give a data directory outside the repository (for example under your home directory), because directories inside a Git work tree are refused and the loader then uploads every file by hand and says so in its steps. Delete `<data>-focus/` together with the data directory.
- **Month.** The chargeable month is the first month after today, so the load works on any date. In December 2026 the months are 2026-10 to 2027-01 and the north IDs are `focus-2027-01-…`; the other runs are `demo-<month>-<account>`.
- **Result.** Four charge requests wait for admin in B09 Approvals, one per customer: `focus-2027-01-charge` (north, pass-through) and `demo-2027-01-retail-gcp-charge`, `demo-2027-01-fintech-azure-charge` and `demo-2027-01-media-vsphere-charge` (markup) in December 2026. You can do 4.4b yourself. With the command line, `-approve` has admin approve the north request, so its 4.5 preview opens.
- **Closing (HYB-492 S2.4).** Admin proposes the closing calendar `demo-calendar` (UTC, weekends off, close at 18:00) and admin2 approves it. Admin then opens one bill run, `bill-run-<chargeable month>`, with the four customers' contracts as its customers. B08 Bill runs therefore lists the chargeable month as In review with four approvals pending, and U02 Closing (`#/closing`) shows its four closing steps with their due dates. No earlier month has a bill run: closed history months are deferred to HYB-505, because the new customers' contracts cannot start before the load day and the history files carry tax rows that capture refuses.
- **After an API restart.** Charges and approvals are kept in memory (HYB-503), while the closing records are journaled. After a restart the bill run therefore stays listed without its charges. This was not checked on a restart; load again on a new data directory.
- **Screens.** U01, S04 collected data, B01 and B08 show the provider display name next to each provider ID, for example "AWS sample-provider-01".
- **Skipped.** Activating the attribution in 4.2 (2b) is skipped, because the started API computes no plan impact, so the plan stays proposed.
- **Time.** About 35 to 50 seconds: commands are limited to 60 at once and one per second per user, and the loader waits when it reaches the limit.
- **Runs once per start.** A second run reports the finished load again and changes nothing. A data directory that already holds an earlier demo load (for example the three-row one) is reported as earlier data and the load fails without changing it. For a fresh load, restart the API with a new data directory.

Details and known gaps: [HYB-484 design](../HYB-484/design.md) and [HYB-489 design](../HYB-489/design.md).

# 4. The path (from code, not run)

Routes are hash URLs after `http://127.0.0.1:8831/?service=api&lang=en`. A tab is chosen with `view=`.

The values below are the ones the server tests use, moved from December 2026 to January 2027 (section 1). IDs such as `focus-jan` are only examples; you may choose your own.

## 4.1 FOCUS ingestion

| # | Screen and route | User | Do | Expect |
| --- | --- | --- | --- | --- |
| 1a | S04 Normalization service, Mappings: `#/source-data?view=fields` | admin | Provider `sample-provider-01`; replace the default source version `synthetic-cloud` with `focus-1.2-export`. Declare the mapping, then propose its adoption. | Mapping revision 1, adoption pending. A real provider name such as `aws` is refused. |
| 1b | same | admin2 | Approve the adoption. | Adopted. The approve panel tells the proposer that a second person must approve. |
| 1c | S03 Source file intake, Imports: `#/imports` | admin | Subject: provider `sample-provider-01`, scope `synthetic-account-a`, period `2027-01`. Upload the demo file with: document `invoice-2027-01`, revision `1`, sender and recipient (any text), original number `INV-2027-01`, stated totals `USD=0.200000000000000001`, source version `focus-1.2-export`, mapping target `focus-1.2-subset`, mapping revision `1`, cost field `BilledCost`, currency field `BillingCurrency`. | Accepted under the `focus-exact` profile. An upload made before step 1b is refused (`invalid_request`). |
| 1d | S03, Completeness: `#/imports?view=completeness` | admin2 | Publish the subject. | Manifest 1 published. **Four eyes:** admin is refused, because the uploader of a sealed file cannot publish it. |
| 1e | S04, Runs: `#/source-data?view=rows` | admin | Same subject. Run with run ID `focus-jan`, source version `focus-1.2-export`, manifest `1`, cost field `BilledCost`, currency field `BillingCurrency`, expected `USD=0.200000000000000001`. | Run closed, subset conformant, billing ready, standing **counted**. |
| 1f | S04, Counted: `#/source-data?view=usage` | admin | Under the counted run, choose Prepare input review: document `provider-invoice-1`, document revision `1`, currency `USD`, cost column `billed_cost`, total equal to the run total. | Review awaiting confirmation. The receipt gives the review ID and the link "Review link for the confirmer" to `#/reconciliation/<review>`. |
| 1g | S06 Input review: `#/reconciliation/<review>` | admin2 | Confirm and publish, with a reason. | Eligible; "Next: pricing setup for this contract." **Four eyes:** admin sees "You cannot confirm this review…", and the server refuses with `permission_denied`. |

## 4.2 Customer onboarding

| # | Screen and route | User | Do | Expect |
| --- | --- | --- | --- | --- |
| 2a | O01 Organizations, Customer setup: `#/organizations?view=customer-setup` | admin | Add a legal entity, for example `demo-customer`. Add a billing profile (external invoice; issuer your own legal entity, such as `sample-le-seller`; buyer the new customer; a currency). Propose an attribution of a new source account ID to the new customer, starting today (UTC) or later. | Created. The attribution status shows the plan and a link to `#/organization-changes?view=approval&plan=<plan>`. A start date in the past is refused (`invalid_request` `from`). |
| 2b | O02 Organization changes, Approval: `#/organization-changes?view=approval&plan=<plan>` | admin2 | Activate the plan. | Active. **Four eyes:** admin, the proposer, is refused (`prerequisite_failed`). |

**Which customer is charged.** The charge in section 4.3 goes to the seeded customer `sample-le-north` (buyer of `sample-profile-north`) under `sample-contract-01`. To charge the customer created in 2a instead, give it a contract in the console first (HYB-496):
- In O03 Contracts (`#/contracts`), under **Contracts not started yet**, enter a new contract ID and choose **Propose contract terms** as admin. Choose the new billing profile; the customer and seller are filled in from its buyer and issuer, and the form says whether they match. Capture requires that match (`apps/api/server/approvalnormalized.go:210-211`).
- admin2 opens the same contract ID (`#/contracts?pending=<contract>`) and approves the terms. The proposer cannot approve their own proposal.
- admin chooses **Propose contract start** (`contract.start_propose`) with a name, the billing profile and a start day. admin2 approves the start; the contract then appears in the contract list.
- Sections 4.3 to 4.5 then work for the new customer with its contract and billing profile. Only external invoice billing profiles are offered for this flow.
- In 2a, attribute a new account such as `demo-account`, as the step 8 walk test does. Do not attribute `synthetic-account-a`; the charge reads it for `sample-le-north`.
- Activating the attribution (2b) does not feed the charge.

## 4.3 Pricing and calculation

| # | Screen and route | User | Do | Expect |
| --- | --- | --- | --- | --- |
| 3a | B04 Sales pricing, Billing setup, Charge bindings: `#/rates?view=setup` | admin2 | Prepare and propose a binding. Choose "Insert example" without changing anything. It chooses source version `focus-1.2-export · FOCUS 1.2` and picks class `charge_category`, quantity `pricing_quantity`, SKU `sku_price_id`, service `service_name` and usage `sku_price_id`. The JSON gets contract `sample-contract-01`, customer `sample-le-north`, entity `sample-le-seller`, billing profile `sample-profile-north`, from `2027-01-01`, to `2027-02-01`, accounts `["synthetic-account-a"]` and classes `{"Usage": "csp_usage"}`. | Pending. The picker lists only fields that capture accepts; on FOCUS it recommends `pricing_quantity`. |
| 3b | same | admin3 | Approve the binding. | Approved. **Four eyes:** admin2 sees "You proposed this record. A second person approves it." and the server refuses with `permission_denied`. |
| 3c | B04 Billing setup, Pricing policies: `#/rates?view=setup` | admin2 | Prepare and propose a policy without a template. Keep "Example for" on "FOCUS 1.2 demo file, January 2027" and choose "Insert example". It gives From `2027-01-01T00:00:00Z`, To `2027-04-01T00:00:00Z`, the rating profile `focus-rating` revision 1 (input 20 integer and 18 fractional digits, result 26 and 18, 80 intermediate digits) and intermediate limit 80, as the tested FOCUS policy uses. | Pending. A policy without a UTC `From` ending in `Z` is refused before sending. |
| 3d | same | admin3 | Approve the policy. | Approved. admin2 is refused, as in 3b. |
| 3e | B04, the approved binding's detail | admin2 | Link the run: choose `focus-jan`; the period start fills in as `2027-01-01`. | Linked; the run is listed under Linked runs. |
| 3f | B08 Billing runs, Charges: `#/billing-runs?view=charges` | admin2 | Check and capture: the approved policy and binding, the review from "Confirmed input review" (the newest confirmed reviews with run, account, period and who confirmed), and a new candidate ID. | Captured. The candidate shows period, totals, lines and the binding recorded at capture. A refusal lists each reason with its next action. |
| 3g | B05 FX and rounding, FX records: `#/exchange-rates?view=records` | admin or admin2 | Optional: read status, rates, policies and snapshots. | Read-only. FX conversion is not part of this path: the FOCUS charge stays in USD, and FX capture with FOCUS (v10) charges is refused. |

## 4.4 Review and approval

| # | Screen and route | User | Do | Expect |
| --- | --- | --- | --- | --- |
| 4a | B08 Charges, candidate detail | admin3 | Open the candidate and choose Request financial approval, with a reason and a new request ID. | Pending. The receipt links to `#/approvals?view=pending&approval-q=<request>` and offers Pre-issuance preview. |
| 4b | B09 Approvals, Pending: `#/approvals?view=pending&approval-q=<request>` | admin | Approve the request. | The approval seals the charge from the kept upload original (step 5e, PR #875). **Four eyes:** admin2 (the candidate's author) and admin3 (the requester) are refused with `permission_denied`. |

## 4.5 Pre-issuance preview

| # | Screen and route | User | Do | Expect |
| --- | --- | --- | --- | --- |
| 5a | B08 Charges, preview: `#/billing-runs?view=charges&request=<request>` | any of the three | Load the preview. | The preview opens with the bold label "Not issued.", then shows parties, net with currency, tax "Not computed — set by the ERP at issuance", the lines, and the v10 billing period, run, account, binding and claim rows. The step 5e test expects net `0.2` USD. Before approval the preview answers `prerequisite_failed` `charge_not_current`, and the screen links to the request in Approvals. |

# 5. Known limitations

- **Older input reviews are typed by ID.** The B08 list holds at most the newest 100 confirmed reviews and has no further pages; an older review is entered under "Use an older review by its ID".
- **Legacy candidates have no recorded binding.** A candidate captured without a linked binding shows "Not recorded for this candidate."
- **The request receipt is lost when you close the candidate detail.** Only the `request` URL link survives.
- **FOCUS bundles are not reproducible.** With 5e, a FOCUS bundle is sealed without a `Linked` proof, and `preservation.reproduce` answers `not_reproducible` with reason `not_linked`.
- **Nothing is issued, and tax is not computed.** The preview is labelled `preview_not_issued`. Tax comes from the ERP result at issuance. The ERP document also still needs one rated charge per input line.
- **Policy and binding options show only ID, version and start date.** The list reads carry no contract scope.
- **Policies are edited as JSON text.** There is no structured policy editor and no revoke panel.
- **Restarts.** Each start rewrites `activation.txt`, and the demo grants last 24 hours. Restart, or use a new data directory, after that.

# 6. Acceptance checklist (owed, none claimed)

Repeat each check in **en**, **ko** and **ar**. Use desktop widths of 1920, 1440, 1280 and 1024 px, and mobile at 390 px.

- **All screens on the path**
  - [ ] The layout uses the full viewport width.
  - [ ] No decorative colored border or accent edge strip; notices use neutral borders.
  - [ ] Arabic is RTL, while IDs, codes, dates and amounts stay LTR and isolated.
  - [ ] Amounts are exact strings, right-aligned and unwrapped.
  - [ ] Every refusal shows its next action.
- **O01 Customer setup**
  - [ ] Each form's status region sits at the top of its form column.
  - [ ] The form splits from 1024 px, controls are at most 32 rem and the currency field is 8 rem.
  - [ ] The plan link goes to O02.
- **S04 Counted section and S06 Input review**
  - [ ] The prepare form sizes the short fields and formats the total.
  - [ ] Check the Arabic total field and the 8 rem currency select.
  - [ ] The confirmer link reads clearly.
  - [ ] S06 reads again automatically after the second person confirms.
- **B04 Billing setup**
  - [ ] The read-only specification `pre` and the required-member list render in RTL and at 390 px.
  - [ ] Focus moves to the detail heading and to the new-version title.
  - [ ] Against a live server, the link prefill and "Insert example" behave as described.
  - [ ] The field picker's loading, denied and failed notes show.
- **B08 Charges**
  - [ ] Focus moves to the request receipt and to the preview heading.
  - [ ] The confirmed review picker shows its loading, denied, failed and empty states, and the older-review section opens.
  - [ ] The candidate shows the recorded binding, or "Not recorded for this candidate."
  - [ ] The 10-column preview table works on mobile.
  - [ ] Notices have neutral borders.
  - [ ] The "Not issued." label comes first.
- **B05 FX records and the B09 conversion block**
  - [ ] The view is written to `?fx=` and focus moves to the view heading.
  - [ ] Number columns are right-aligned.
  - [ ] The Arabic arrow direction is correct.
- **Language review**
  - [ ] Native-language and technical-writing review is still open.
  - [ ] Korean terms are still open: the review ID wording (확인 대상 ID versus 입력 데이터 확인), 청구 프로필 versus 발행 프로파일, and 연결 for both binding and link.
  - [ ] The Arabic term إعداد is still open: it is used for both Prepare and Billing setup.
- **Owner screen acceptance**
  - [ ] Recorded per screen by the owner. It is not implied by design review or by this document.

# 7. Removals

None. This document supersedes no earlier document.

# 8. Verification

**Observed on 2026-12-06** (macbook_pro, macOS):

- `hb-api` was built from this branch (main `6c488b98`) into the scratchpad.
- It was started with `-listen 127.0.0.1:8860 -data <scratch>/demo9/data -console-origin http://127.0.0.1:8861`. Ports 8820 and 8831 were not touched.
- The log showed `demo grants active for sample users` with `hours=24`, then `activation links written`, `decision_ledger_opened` and `listening` with seed `sample`.
- `activation.txt` had mode `-rw-------` and four lines, for admin, admin2, admin3 and member in that order, each with a link on `http://127.0.0.1:8861/activate#`. The tokens were redacted when read.
- The server was stopped by its process ID, and the scratch data was deleted.

**Not run:**

- the console;
- an upload of `demo-1.2-2027-01.csv` to a running server (its bytes are the tested December upload moved one month; step 5b-6);
- sign-in;
- any step of section 4;
- the 8820 and 8831 ports.

Section 4 comes from the console source and from the server tests `TestDemoUsersWalkTheFocusPathWithFourEyes`, `TestTheFocusFixtureNormalizesAndCountsThroughTheCommands` and `TestAnEligibleFocusRunCapturesAnExactCandidateThatCanBeRequested`. This document did not re-run those tests.

`python3 -m unittest discover -s tests/docs_format` passes for this document; it fails only on the existing HYB-341 documents, as on main.

# 9. Evidence

| Claim | Source |
| --- | --- |
| Listen default `127.0.0.1:8820`, data, seed default `sample`, `-console-origin`, loopback only | `apps/api/cmd/hb-api/main.go:34`, `:35`, `:37`, `:42`, `:54-56` |
| Demo grants on exactly when the seed is `sample` | `apps/api/cmd/hb-api/main.go:76`; `apps/api/server/demogrants.go:46`; `apps/api/server/server.go:338` |
| Default origins 5173 and 4173 | `apps/api/server/server.go:75` |
| Data directory checks | `apps/api/server/seed.go:51-64` |
| `activation.txt` removed at start, written owner-only, one line per login on the first origin | `apps/api/server/seed.go:18`, `:66-73`, `:82-85`, `:130-134`, `:165`, `:223-234` |
| Logins and workspace | `apps/api/server/seed.go:19-28` |
| Link validity 7 days | `apps/api/server/signin.go:35`; `apps/api/server/admin.go:190-197` |
| Demo grants 24 hours; who does what; member unused | `step8-design.md` sections 2 and 5 |
| Proxy to 8820; gated mode | `apps/console/proxy-config.ts:3`, `:15`, `:21`, `:27-30`; `apps/console/vite.config.ts:46`, `:52-53` |
| `npm run dev`, Node engine | `apps/console/package.json` (`scripts.dev`, `engines`) |
| Service mode `?service=api` and `/activate` | `apps/console/src/service/helpers.ts:4-6`, `:18-23`; `apps/console/src/service/Service.tsx:393`, `:496` |
| Sign-in fields workspace, email, password | `apps/console/src/service/Service.tsx:167`, `:184-192` |
| Tab chosen by `view` | `apps/console/src/app/App.tsx:147-150`; `apps/console/src/planning/routing.ts:115-131` |
| Live screens when signed in | `apps/console/src/app/live-screens.ts:12`, `:36-40`, `:53-58`, `:69-73`; `apps/console/src/app/ScreenBody.tsx:85-86`, `:114-115`, `:122-123`, `:152` |
| S04 sections rows, fields, usage | `apps/console/src/modules/sources/pages/normalized-runs/Screen.tsx:59-62`; `model.ts:3`, `:10` |
| Mapping declare, propose, approve | `apps/console/src/modules/sources/pages/normalized-runs/Mappings.tsx:99-111` |
| FOCUS mapping and upload values; refusal before adoption; real provider refused | `apps/api/server/normalizefocus_test.go:14`, `:25-43`, `:45-47`, `:51-53`, `:86` |
| Upload fields | `apps/console/src/modules/sources/pages/imports-service/Upload.tsx:16-29` |
| Publish on Completeness; uploader cannot publish | `apps/console/src/modules/sources/pages/imports-service/Completeness.tsx:64`; `copy.ts:114` |
| Run fields | `apps/console/src/modules/sources/pages/normalized-runs/Runs.tsx:93-99` |
| Prepare fields and review link | `apps/console/src/modules/sources/pages/normalized-runs/prepare-model.ts:3`, `:62`; `apps/api/server/inputreviewcounted_test.go:30-32` |
| Preparer cannot confirm | `apps/console/src/modules/sources/pages/input-review/Screen.tsx:94`; `copy.ts:22`; `apps/api/server/demogrants_test.go:215` |
| December fixture, extra row, total; the January demo file | `apps/api/server/candidatefocus_test.go:19-22`, `:37-49`; `tests/fixtures/focus/synthetic-1.2.csv`; `tests/fixtures/focus/demo-1.2-2027-01.csv`; `step5b-design.md` section 5 (5b-6) |
| Start after today; test clock | `modules/pricingpolicy/version.go:149-151`; `step5a-design.md` section 1 ("Fixture period") |
| FOCUS examples in B04 | `apps/console/src/modules/pricing/pages/billing-setup/examples.ts`; `target-fields.ts` (`defaultPicks`) |
| Charged customer | `apps/api/server/approvalnormalized.go:190-223`; contract start in the console: `apps/console/src/modules/organizations/pages/contracts/LiveStart.tsx`, `apps/api/server/contractstart.go` |
| Binding values | `apps/api/server/candidatefocus_test.go:57-65`; `apps/api/server/chargebinding_http_test.go:18-24` |
| Policy values and FOCUS profile | `apps/api/server/candidatebilling_http_test.go:52-58`; `apps/api/server/candidatefocus_test.go:67-76`; `apps/api/server/pricingpolicy_http_test.go:16-21` |
| Template optional | `apps/console/src/modules/pricing/pages/billing-setup/model.ts:75`; `apps/api/server/demogrants_test.go:229` |
| Proposer sentence | `apps/console/src/modules/pricing/pages/billing-setup/copy.ts:109` |
| Customer setup and O02 link | `apps/console/src/modules/organizations/pages/customers/model.ts:212-222`; `step2b-design.md` section 2 |
| Attribution two people; past start refused | `design.md` section 3; `apps/api/server/demogrants_test.go:217-221` |
| The full walk with four-eyes refusals | `apps/api/server/demogrants_test.go:191-256` |
| Capture, request, inbox and preview links | `apps/console/src/modules/calculation/pages/charge-capture/model.ts:46-56`; `Capture.tsx:45`; `step5b-design.md` section 5 (5b-3) |
| Approval `evidence_stale` and preview `charge_not_current` before 5e | `step8-design.md` section 5; `step5e-design.md` section 2 |
| 5e preview net 0.2 USD; FOCUS not reproducible | `step5e-design.md` sections 2 and 4 |
| Not issued, tax not computed | `step6-design.md` decisions 2 and residuals |
| FX with v10 refused | `step5a-design.md` residuals |
| Rendered checks owed | `step2b-design.md` sections 9 and 10; `step5b-design.md` sections 10 and 12; `../HYB-209/step10-design.md` sections 4, 10, 12 and 13 |
