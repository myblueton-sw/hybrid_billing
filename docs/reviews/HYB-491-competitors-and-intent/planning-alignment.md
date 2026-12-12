---
type: Review Report
title: HYB-491 alignment of the built product with the original planning intent
description: Read-only assessment of whether the product on main matches the planned purpose, users, monthly settlement value chain and phase order, with capability status, drift, the cause of the unclear billing surface and ordered steps back to the intent.
status: stable
tags: [HYB-491, planning, alignment, review]
---


Read-only assessment, 2026-12-11, main `900ecffc`. Nothing was edited, Linear was not touched, and the running demo was not used. Labels: **Fact** means cited from a file, command output or the HYB-490 report. **Inference** means my judgement. Owner decisions recorded only in root's memory files (not in Git) are marked **memory record**.

## 1. Original intent

- **Purpose (Fact).** "A self-hosted, installation-based billing platform … for reconciling provider costs, calculating customer charges, allocating internal costs, and handing approved billing results to ERP systems or controlled document workflows" (`README.md:3`). Customers run it themselves; it is not a SaaS service (`README.md:9`).
- **Primary users (Fact).** "Managed service providers, individual enterprises, and corporate groups across cloud, on-premises, data-center, and AI usage sources. Provider cost, customer selling price, and internal allocation remain separate business concepts" (`README.md:5`). The planned home screen is a *Settlement overview* for "BL settlement operator, AP approver, CP customer policy administrator, AU auditor" (`docs/ui/screens/U01/spec.md:13,19`). Its job is to "understand settlement progress and blockers … and open the next closing, approval or document action" (`U01/spec.md:17`).
- **Core value chain (Fact).** "Monthly settlement means finalizing usage and customer charges for a defined service period … Actual usage is the central input" (`docs/architecture/data-ownership/monthly-settlement-schema.md:16`). The flow runs usage → service mapping → contract rate binding → provisional calculation → monthly close revision → base charge lines and rule trace → adjustment → final lines → independent amount approval → claim reservation and issuance → issued document → linked correction (`monthly-settlement-schema.md:23-37`).
- **"Done" for a first release (Fact).** Stage F, "customer-supported release": "selected paths through B–E; supported combinations and agreed operational capacity", with independent evidence and an owner release decision (`docs/architecture/architecture-readiness.md:104`). The owner also told the team not to shrink the scope to a first target (`docs/planning/recent-owner-requirements.md:45,49`). A nearer goal was set on 2026-12-06 (**memory record**, `cloud-onboarding-priority.md`): an end-to-end path of (2) FOCUS ingestion, (3) customer onboarding, (4) pricing and calculation, (5) candidate review and approval, (6) a pre-issuance invoice, completed "on screens", with real account connection after that.
- **Phase order (Fact).** P planning closure → A contract freeze → B installation and ingestion → C calculation and reconciliation → D approval and external handoff (ERP, numbering, Payment Terms, recognition) → E operations and intelligence (admin and security "begin in B") → F release (`architecture-readiness.md:94-104`). The later owner-requested screen-binding plan (2026-11-16) set a different order: identity and sign-in first, then M01–M05, O01–O03, P01–P07; B09–B11, I01–I04, C01–C03 and R01/R02/U03/U04 came last as phases 6–9, "not yet ticketed" (`docs/features/HB-257/plan.md:162-173`).

## 2. Requirement-level alignment

Status key: **VISIBLE** means built and shown with data; **BACKEND** means built backend-only, with no connected screen; **PARTIAL**; **NOT BUILT**; **DRIFTED** means built differently from the plan. Wiring facts come from `grep "/modules/<m>\""` over `apps/api` (non-test Go files). Screen facts come from the HYB-490 report (`docs/reviews/HYB-490-console-review/report.md`).

| Capability | Status | Evidence |
|---|---|---|
| Ingest / FOCUS | VISIBLE (strongest area) | normalize, intake, reconcile and focusconn are wired (34/28/15/5 imports). S01, S03, S06 and S04 are judged meaningful (report:45). Completeness is derived from file names only (report:62). |
| Cloud connection / onboarding (HYB-480) | PARTIAL, two competing flows | "Connect a cloud is clear. A second, mock onboarding flow competes with it" (report:65). The account-to-customer map shows 6 sample accounts instead of the 9 real ones (report:65). |
| On-prem / VMware | BACKEND, DRIFTED on screen | `modules/vmhistory` (8,895 lines) is wired with about 20 `/api/v1/vmhistory/*` routes. B02 still says there is no VM history source although vSphere data is loaded (report:56). The cost-pool modules `costpool` and `sharedpool` (about 5,400 lines) are not imported by the API. B01 is judged "cosmetic". |
| AI usage (TokenMeter / HawkEye) | BACKEND only, deferred | `modules/tokenmeter` and `modules/hawkeye` are not imported by the API. The owner deferred W-10/W-11 on 2026-12-03 (memory `build-out-order.md`). Onboarding has "no on-premises or AI source type" (report:65). |
| Contracts | VISIBLE | contracts wired (24). O03 is meaningful (report:45). A new customer cannot start a contract from the console: `contract.start_propose` is held (`docs/features/HYB-481/demo-walkthrough.md:138`). |
| Rating / markup | PARTIAL | `modules/rating` and `pricingpolicy` are wired. The administrator gets 403 on pricing setup and charge capture (report:92). The rule and rate are hidden from the charge (report:64). Charges exist for 4 of 9 accounts (report:62). |
| Allocation | BACKEND only | `modules/allocation` is not imported by the API. B03 is "cosmetic" (report:46). |
| FX | PARTIAL | `modules/fx` is wired with about 15 routes. B05 is "cosmetic". FX capture with FOCUS charges is refused (`HYB-481/demo-walkthrough.md:152`). |
| Monthly close | DRIFTED / placeholder | `modules/closing` is not imported by the API. U02 shows 1,200 placeholder contracts for 2026-09/10 only (report:55). No bill-run object exists, and the B08 runs tab is not connected (report:52). |
| Approval | PARTIAL | approvals wired (32). The queue counts 33, but only 4 are actually pending. Rows lead with hash IDs and show no customer or amount (report:53). The admin gets 501 on recognition approval (index notes). |
| Invoice issuance | PARTIAL (preview only) | A pre-issuance preview exists behind B08 Charges (`HYB-481/demo-walkthrough.md:165`). I01 Invoices is empty or not connected (report:47). `issuance_draft.list` returns 403 to the admin (index notes). |
| ERP handoff | BACKEND (commands without a working screen) | erpledger is wired (15) and the `erp_final.*`, `erp_result.*` and `erp_preparation.*` commands exist. `modules/erpadapters` and `exports` are not imported. I02–I04 are empty (report:47). ERP was explicitly put after the first goal (memory record). |
| Corrections / credits / inquiries | BACKEND only | `corrections`, `cases`, `balances` and `adjustments` (about 4,600 lines) are not imported. B10 and B11 return 404 (index notes). The "Billing inquiries" menu entry duplicates the credits route (report:94). |
| Customer portal | NOT BUILT on the service | C01–C03 are empty or not connected (report:47). `customerusage` and `disclosure` are not imported. |
| Reports | NOT BUILT | R01 is empty (report:47). There is no `modules/analytics` (0 lines). Cost, charge and margin never appear together (report:62, scorecard #7 Fail). |
| Tenant isolation / permissions | VISIBLE, over-built then reversed | identity is imported 97 times. M01, M03 and M05 are meaningful. The commands include 8-command authority families such as `issuance_draft_authority.*`, `issuance_term_authority.*` and `issuance_protected_authority.*`, plus `*_request_permission.*`, all with `propose_console`/`propose_human` (command list; 127 commands in total). The owner simplified to RBAC + audit + optional approval, with four-eyes kept only for money (2026-12-06, memory `permission-model-simplified.md`). The demo has no member role (index notes). |
| Audit | PARTIAL | A command journal exists (HYB-292). R02 history is "partial" (report:49). |
| Localisation EN/AR/KO | VISIBLE | Captures in EN, KO and AR (report:14), with navigation rendered in all three languages (index). |
| Platform independence / self-hosting | PARTIAL | The installer, recovery and retention modules have screens P01–P04. The Go service uses only the standard library: `go.mod` has no database dependency, and HB-257 deferred durable storage to the owner's database decision (`HB-257/plan.md:4`). There is a local Docker stack for FOCUS (`README.md:21`). No production installer exists (`README.md:11`). |

**Overall (Fact plus inference).** Of roughly 19 capability lines, about 4 are VISIBLE and coherent: ingest, contracts, identity and localisation. About 7 are PARTIAL. About 6 are backend-only or not built. All of the money-out end of the chain sits in the last two groups: close, issuance, ERP, corrections, portal and reports. The HYB-490 numbers agree: 149 of 227 tab views (66%) are not connected, denied or empty, and no persona job can be completed end to end (report:33-34).

## 3. Drift

**Where the effort went (Fact).** There were 354 distinct tickets after planning completion: 55 commits in Oct, 831 in Nov, 308 in Dec (`git log`). A keyword classification of each ticket's first commit subject (**Inference**, approximate) gives:

- identity/access/security about 73;
- UI, QA and documentation process about 60;
- ingest/sources about 49;
- platform/ops (installation, retention, recovery, release evidence, licences) about 41;
- organisations/contracts about 32;
- pricing, rating, approval and FX about 29;
- issuance, ERP, invoice, portal and reports about 8.

Specific patterns:

1. **Library-first build-out (Fact).** In two days (2026-11-13 to 11-15) the team built about 30 domain modules as in-memory Go registers, including rating, closing, allocation, issuance, ERP ledger, delivery, assistant and installer. HB-257 states "None is served over HTTP or persisted" (`HB-257/plan.md:29`). Many are still not imported by `apps/api`: closing, allocation, costpool, sharedpool, corrections, cases, balances, adjustments, disclosure, delivery, exports, erpadapters, recognition, assistant, tokenmeter and hawkeye, about 20,000 non-test lines in total. Code exists for most of the chain, but the product does not reach it.
2. **Screen binding order inverted the value chain (Fact).** HB-257 bound sign-in, user administration, organisations and platform screens (P01–P07: installation, integrations, recovery, retention, release evidence, demo, licences) before any money-out screen. Phases 6–9 were never ticketed (`HB-257/plan.md:166-172`). After phase 3, many tickets polished M01–M05, O02/O03 and P02–P05 copy, focus rings, paging and read-time labels, for example HYB-363 to HYB-448 in late November (`tickets.txt`). Planned stage C/D money work instead arrived as design documents from 2026-11-30 to 12-05: HYB-179, 191, 193, 195, 203, 209, 213 and 215.
3. **Governance meta-layers (Fact plus inference).** Authority-over-authority command families (permission to propose a permission, console and human proposal variants) and four-eyes onboarding (the HYB-480 step-0 governor with 3 people and 6 approvals, not merged) took effort that the plan's HB-03 ("distinct authority … author/approver separation") did not require at that depth. The owner reversed this on 2026-12-06.
4. **Visual system (Fact).** HYB-488 ran a 7-step restyle (tokens, shell, primitives, DataTable, KPI tile) from 2026-12-08 to 12-10, on owner direction. HYB-490 judges it consistent but "not yet meaningful as a billing product" (report:27).
5. **Evidence and release scaffolding (Fact).** P05 release evidence, scale gate, third-party register and licence-mode screens are stage F items in the plan (`architecture-readiness.md:104`). They were built before stages C and D were usable.

**Planned priorities not delivered (Fact).**

- Stage C has no screens. Allocation, the monthly close revision and conservation are not reachable.
- Stage D stops at a preview. Claims and numbering are partly reachable, while ERP, Payment Terms and recognition are not.
- U01 drifted from the planned "Settlement overview" (closing, approval and document actions) to a cost overview. It shows "no charges, no margin, no bill-run status and no actions needed" (report:54).
- The owner's 2026-12-06 first goal (steps 2–6 on screens) is only partly met. The HYB-481 walkthrough reaches a preview using seeded customers only: "The charge … goes to the seeded customer … not to the customer created here" (`demo-walkthrough.md:137`). HYB-490 found the operator and inquiry jobs not completable as an administrator.

**Was the phase order followed?** Partly (**Inference**). The modules were written roughly in A→F order in one burst, which follows the plan at library level. The product surface (API wiring plus screens) followed HB-257, which reversed the plan's B→C→D money priority. It put E/F-type administration and platform screens first and left C/D screens last and unticketed. From 2026-12-02 the handoff order returned to phases B and C (`docs/handoff/2026-12-02-build-out-handoff.md:67-68`). That was mostly backend and design work, so it did not yet change what is visible.

## 4. Why "can't tell where billing happens"

The causes in order of weight (**Inference**, supported by the facts above):

1. **Implementation order (main cause).** The billing-out screens were scheduled last and never bound. As a result the navigation holds Billing runs, Invoices, Balances and credits, Reports and Portal entries that are empty or show 403/404/501 at the same level as working screens (report:89).
2. **IA as built (strong contributing cause).**
   - U01 was built as a cost explorer instead of the specified settlement overview.
   - Charges sit on the seventh tab of B08, under a 403 panel (report:52).
   - Fixtures and demo data are mixed together (report:87).
   - Hash IDs lead rows (report:88).
   These are deviations from the specs, not from the plan.
3. **The plan itself (real but secondary).**
   - The 49-screen plan is organised by pipeline stage and evidence type: S sources, B calculation inputs, I issuance, R reports.
   - It has no bill-run object or customer hub. The planned B08 is about adjustment application and month-to-quarter invalidation (`docs/ui/screen-binding-register.md:33`), not about "the January run".
   - HYB-490's structural problem #1, "No period or customer backbone" (report:86), is therefore inherited partly from the plan.
   - The plan's heavy emphasis on authority, evidence and NOT_RUN gating also made governance screens look as important as the billing screens.
   - The plan did put settlement first on the home screen (`U01/spec.md:17,29`). Built faithfully, it would have answered much of the complaint.

## 5. Steps back to intent (ordered)

1. **Owner decisions first (small, blocking).** Confirm the MSP billing operator as the primary persona, with enterprise chargeback as a mode. Confirm the billing-centred navigation. Confirm that unconnected screens are hidden in demo builds. These are the HYB-490 open decisions (report:123-125).
2. **Make the period/customer backbone a first-class object.** Add a billing-month (bill run) page with the states Open → Calculated → In review → Approved → Closed, and one row per customer showing accounts covered against expected, cost, charge, margin, blockers and approval. Back it by wiring `modules/closing` into `apps/api` rather than new code. Update the B08 and U02 specs, because the existing plan lacks this object.
3. **Close the owner's 2–6 path for any customer, under the simplified permissions.**
   - Remove the administrator 403s on pricing and capture, applying four-eyes only to money approval.
   - Unhold contract start.
   - Charge all 9 demo accounts.
   - Put the applied rule and rate, and cost, charge and margin, on each charge.
4. **Rebuild U01 to its specification:** this month's money and the actions needed. Move the cost explorer under Costs.
5. **Wire the stage C modules that already exist into the API and screens:** allocation, costpool/sharedpool and FX on the charge. Do this before adding any new administration or platform work.
6. **Bind stage D: I01 issuance draft and issued document, B10/B11 claims, corrections and credits, then ERP handoff and XLSX export.** These modules exist but are not imported. Real ERP stays after the first goal.
7. **Clean the demo and the IA:**
   - one onboarding flow, with on-prem and AI source types;
   - fixtures separated or labelled;
   - unconnected screens behind one "not available in this build" page;
   - names before IDs, and money at currency precision.
8. **Then the customer portal (C01–C03) and margin/AI reports (R01).** Freeze new identity, platform and release-evidence work, apart from defects, until steps 2–6 pass a persona walkthrough. Re-run the HYB-490 persona jobs as the acceptance gate.

## Limits

- No tests were run and the demo was not opened. Screen states come from HYB-490 (administrator only).
- Ticket theme counts are heuristic.
- Only the 11 screen specs in Git were read; the rest are local, untracked companions.
- "Not imported by `apps/api`" does not rule out indirect use.
- Memory records are notes, not Git-tracked decisions.
