---
type: Design
title: HYB-492 billing-centred console design and step plan
description: Redesigns the console around the monthly settlement chain (cost, charge, approval, invoice, correction) for the MSP billing operator, maps all 50 existing screens to a billing-centred navigation with customer-type modes, specifies the bill-run month page, settlement home, customer hub, charge explanation and approval inbox, and plans the backend wiring and the dependency-ordered steps that connect every screen. Revision 2 folds in the first review round.
status: draft
ticket: HYB-492
updated: 2026-12-11
tags: [HYB-492, console, information-architecture, billing, bill-run, design, plan]
sources:
  - resource: ../../reviews/HYB-490-console-review/report.md
  - resource: ../../reviews/HYB-491-competitors-and-intent/planning-alignment.md
  - resource: ../../reviews/HYB-491-competitors-and-intent/competitors.md
  - resource: ../../planning/planning-completion.md
  - resource: ../../planning/recent-owner-requirements.md
  - resource: ../../architecture/data-ownership/monthly-settlement-schema.md
  - resource: ../../ui/screens/U01/spec.md
  - resource: ../../ui/screens/U02/spec.md
  - resource: ../../ui/screens/B09/spec.md
  - resource: ../../ui/screens/B10/spec.md
  - resource: ../../ui/screens/B11/spec.md
  - resource: ../../ui/screens/I04/spec.md
  - resource: ../../ui/screens/S02/spec.md
  - resource: ../../ui/screen-binding-register.md
  - resource: ../HYB-489/design.md
  - resource: ../HYB-481/demo-walkthrough.md
  - resource: ../../../apps/console/src/app/service-ia.ts
  - resource: ../../../apps/console/src/app/ServiceNavigation.tsx
  - resource: ../../../apps/console/src/app/live-screens.ts
  - resource: ../../../apps/console/src/app/remaining-screens.ts
  - resource: ../../../apps/api/server/boundary.go
  - resource: ../../../apps/api/server/candidateread.go
  - resource: ../../../apps/api/server/approvalrows.go
  - resource: ../../../apps/api/server/chargebindingcommands.go
  - resource: ../../../apps/api/server/trusthold.go
  - resource: ../../../apps/api/demoload/customers.go
  - resource: ../../../modules/closing/types.go
  - resource: ../../../modules/closing/registry.go
  - resource: ../../../modules/organizations/types.go
  - resource: ../../../modules/pricingpolicy/binding.go
---

# HYB-492 billing-centred console design and step plan

Step 1 of [HYB-492](https://linear.app/myblueton/issue/HYB-492). Branch `feat/HYB-492-design` from `origin/main` at `21cb752d`. Machine `macbook_pro`. This step changes documentation only; no source code changes.

**Evidence labels.** All repository citations are `path:line` at `21cb752d`.
- **Fact** means observed in a cited file or report.
- **Proposal** means this design's choice, open to review.
- **Provisional** means a decision root makes now that stays changeable (section 7.1).
- **Owner-only** means it needs the owner (section 7.2).
- Owner statements that exist only in root's memory notes, not in Git, are marked **memory record**. The 2026-12-11 decisions were relayed by root in the HYB-492 brief, and this document is their Git record (section 1.2).
- **Spelling.** American English throughout. Korean and Arabic labels named here are drafts until native-language review (section 2.6).

# 1. Problem and owner decisions

## 1.1 Problem (Fact)

- **Billing is not visible.** The console is "restyled consistently, and meaningful for cost and data collection. It is not yet meaningful as a billing product" (`docs/reviews/HYB-490-console-review/report.md:27`).
  - 149 of 227 tab views (66%) are not connected, denied, error or empty (`report.md:33`).
  - None of the four persona jobs can be completed end to end (`report.md:34`, `:60-65`).
  - The external scorecard is 0 pass, 5 partial and 7 fail (`report.md:35`, `:67-82`).
  - "The owner's original observation, that nobody can tell where billing happens, is still true of the rendered product" (`report.md:37`).
- **No period or customer backbone.** "Screens follow pipeline stage and evidence type, not 'January 2027 for customer X'" (`report.md:86`).
  - The plan itself has no bill-run object or customer hub. The planned B08 is adjustment application (`docs/reviews/HYB-491-competitors-and-intent/planning-alignment.md:88-91`; `docs/ui/screen-binding-register.md:33`).
- **The home page drifted.** U01 was specified as a *Settlement overview*: "understand settlement progress and blockers … and open the next closing, approval or document action" (`docs/ui/screens/U01/spec.md:13`, `:17`). It was built as a cost overview with "no charges, no margin, no bill-run status and no actions needed" (`report.md:54`).
- **The money-out code exists but is not reached.** These modules are not imported by `apps/api`:
  - `closing` (1,346 non-test lines), `allocation` (385), `costpool` (2,828) and `sharedpool` (2,595);
  - `corrections` (811), `cases` (1,180), `balances` (1,484) and `adjustments` (1,137);
  - `delivery` (836), `exports` (959), `erpadapters` (804) and `recognition` (1,448);
  - `customerusage` (607), `disclosure` (1,388) and `customeraccess`.

  The count comes from `grep -rl "hybrid_billing/modules/<m>\"" apps/api | grep -v _test`, run on 2026-12-11 at `21cb752d`. `issuance` (20 importing files), `receivables` (12), `claims` (9), `approvals` (32), `rating` (20), `pricingpolicy` (20), `fx` (14) and `erpledger` (15) are imported. This agrees with `planning-alignment.md:62`.
- **Charges reach one account per customer.** Only 4 of the 9 demo accounts are charged (`report.md:62`).
  - The demo charges only each customer's primary account. It records "one live link per scope and period" as the existing rule (`docs/features/HYB-489/design.md:108`).
  - In the engine, a second run link in the same scope and period is refused only when a live candidate already exists for that contract, billing profile and period (`modules/pricingpolicy/binding.go:148-150`; `apps/api/server/chargebindingcommands.go:288-300`).
  - The scope is workspace, customer, entity, contract and billing profile (`modules/pricingpolicy/types.go:36`).
- **Contract start is missing in the console, not held on the server.**
  - The HYB-481 walkthrough says `contract.start_propose` "is held" (`docs/features/HYB-481/demo-walkthrough.md:138`). Re-diagnosis: the trust-hold table lists the command (`apps/api/server/trusthold.go:256`), but that table applies only while the server is in a trust hold (`trusthold.go:474`, `:483`).
  - The demo loader proposes and approves contract starts through the server (`apps/api/demoload/customers.go:42-46`).
  - The console offers approve and withdraw labels for a start, but no propose action (`apps/console/src/modules/organizations/pages/contracts/proposal-copy.ts:31-32`).
  - The gap is a console flow, and the charge also needs the contract's customer and seller to match the billing profile's buyer and issuer (`apps/api/server/approvalnormalized.go:210-211`).
- **Navigation defects.**
  - The menu shows "Billing inquiries" as a second entry for the same B11 route (`apps/console/src/app/ServiceNavigation.tsx:63-65`, `:108-111`; `report.md:94`).
  - Menu labels differ from page titles (`report.md:93`). For example, B08's KO menu label is "정산 실행" (`apps/console/src/app/service-ia.ts:99`), while its page title is "청구 실행·전후 비교" (`apps/console/src/modules/calculation/screens.json:55`).
  - B10 and B11 call `/api/claim-history` and `/api/credit-case-review`, which no server route serves. The only matching server route is `GET /api/approval-review` (`apps/api/server/boundary.go:21`); the claims reads live under `/api/v1/claims/*` (`apps/api/server/claimsreads.go:405-407`). HYB-491 records B10 and B11 as returning 404 (`planning-alignment.md:38`).

## 1.2 Owner decisions this design follows

| # | Date | Decision (faithful English rendering) | Permits | Does not permit | Record |
|---|---|---|---|---|---|
| OD-1 | 2026-12-11 | The MSP billing operator is the primary persona. Enterprise and corporate-group customers stay in scope. The navigation flow varies by customer type, as an installation or workspace mode (MSP resale, enterprise chargeback, group), but the essence is the same monthly settlement chain: cost → charge → approval → invoice → correction. | Mode-dependent labels, home cards, default lists and in-section order over shared objects | Different amounts, rules or authority per mode | HYB-492 brief; answers `report.md:123` |
| OD-2 | 2026-12-11 | The console is billing-centred. | Restructuring the navigation around billing objects | Changing screen IDs or routes without need | HYB-492 brief; answers `report.md:124` |
| OD-3 | 2026-12-11 | Every screen gets built and connected. Hiding unconnected screens is not the end state. A temporary "not yet in this build" state is allowed only while a later step is pending. | One shared interim state per screen, tracked to its step | Leaving any screen permanently unconnected or hidden | HYB-492 brief; answers `report.md:125` and supersedes the hide proposal in `planning-alignment.md:97` |
| OD-4 | 2026-12-06 | Permissions are RBAC plus audit plus an optional approval policy. Four-eyes applies only to money actions (invoice finalization, pricing, markup and discount changes, post-finalization adjustments, FX approvals) and to access that crosses a tenant boundary. | Single-administrator grants with audit; four-eyes on money | Mandatory four-eyes for non-money actions | memory record `permission-model-simplified.md`; `planning-alignment.md:41` |
| OD-5 | 2026-12-08 | The console follows the AWS/Azure enterprise console visual direction. | The current `docs/design-system.md` system | Decorative colored borders or accent strips (AGENTS.md MUST rules stay) | `docs/design-system.md:13` |
| OD-6 | 2026-12-10 | Real provider names may label synthetic demo data. | AWS, Microsoft Azure, Google Cloud and VMware vSphere as labels | Real accounts, real prices or customer data | `docs/features/HYB-489/design.md:41`, `:48` |
| OD-7 | 2026-12-06 | First goal: FOCUS ingestion → customer onboarding → pricing and calculation → candidate review and approval → pre-issuance invoice, completed on screens; real account connection afterwards. ERP, payment and real issuance are outside that first goal. | Ordering ERP after the in-product chain | Real ERP, payment or issuance | memory record `cloud-onboarding-priority.md`; `planning-alignment.md:17` |

None of these decisions grants deployment, payment, message, merge, real-account or customer-data permission (`AGENTS.md`, "Current stage").

## 1.3 Scope of HYB-492

- **In scope.** The IA, the customer-type modes, the five core screens, the wiring of the listed modules, demo coherence, and connecting all 50 screens through later steps of this ticket.
- **Out of scope.** Real provider accounts, real ERP, tax or e-invoicing policy, payment collection, the AI usage sources (W-10/W-11, deferred on 2026-12-03, memory record `build-out-order.md`), and the production installer.
  - Where a screen needs one of these to be fully meaningful, it is built against synthetic adapters and says so (section 4.7).

# 2. Billing-centred information architecture

## 2.1 Principles (Proposal)

1. **Billing nouns form the top navigation:** Home, Billing, Customers, Pricing, Costs, Data collection, Reports and Administration.
   - The order is fixed in every mode (section 3).
   - This is HYB-490 change 8 (`report.md:112`) and scorecard pattern 2 (`report.md:72`).
2. **Period and customer form the backbone.** Every billing screen opens in a period scope and accepts a customer scope. Both carry across the screens in the same scope token that U01 already requires (`U01/spec.md:31`).
3. **Stable identifiers.** Screen IDs, routes and tab keys stay routable. Display labels change through `navigationLabels` and the glossary (`.agents/rules/product-terminology.md`, "Keep canonical screen IDs, routes …").
   - There is one new screen ID, O04 Customers, because no existing screen is a customer hub (`planning-alignment.md:90`).
   - A routable key need not be a visible tab (section 4.0).
4. **One entry per route,** and the menu label equals the page title. A tab is a deep link from a context, not a second menu entry.
5. **Contextual children follow the job.** A screen's contextual parent is the screen from which its job starts, not the pipeline stage that produced its data.

## 2.2 Top-level navigation (Proposal; MSP-mode labels)

| # | Section key | Label (EN) | Entries in order (screen ID, label) | Contextual children (reached from the parent, not listed) |
|---|---|---|---|---|
| 1 | `home` (direct) | Home | U01 Home | U04 All actions needed |
| 2 | `billing` | Billing | B08 Bill runs; B09 Approvals; I01 Invoices; B11 Credits and inquiries; I02 Handoff and delivery | U02 Closing calendar and S06 Reconciliation under B08; B10 Billing coverage ledger under I01; I03 File handoff and I04 Delivery packages under I02 |
| 3 | `customers` | Customers | O04 Customers; O03 Contracts; O01 Organization structure | O02 Organization changes under O01 |
| 4 | `pricing` | Pricing | B04 Pricing rules; B05 Exchange rates and rounding | — |
| 5 | `costs` | Costs | S04 Cost explorer; B01 Infrastructure cost pools; B03 Allocation; B06 Commitments; B07 Marketplace | B02 Metering and asset history under B01 |
| 6 | `data` | Data collection | S01 Connections; S03 Received inputs | S02 Onboarding under S01; S05 Evidence under S03 |
| 7 | `reports` (direct) | Reports | R01 Reports | R02 History and audit |
| 8 | `administration` | Administration | M01 Users and access; P02 Integrations; P01 Installation and operations | M02, M03 and M04 under M01; P03 to P07 under P01 |

- **Home naming.** The menu label and the page title are both "Home". The page's first heading reads "Settlement for {month}".
- **Outside the side navigation (Fact for the current list, Proposal for the placement).** These are already outside it (`service-ia.ts:64-74`):
  - the sign-in entry, L01, L02 and L03 (pre-sign-in);
  - M05, in the account menu;
  - U03 My work and A01 Assistant, which the proposal puts in the header;
  - C01 to C03, which serve the customer-portal audience (`apps/console/src/app/remaining-screens.ts:37`).
- **Why B08, not U02, is the bill run (Proposal).**
  - B08 already owns `/billing-runs` and the Charges tab where real charge candidates live (`report.md:52`; `demo-walkthrough.md`, rows 3f, 4a and 5a).
  - U02 is a deadline and completion calendar (`docs/ui/screens/U02/spec.md:4`). It becomes the bill run's schedule view.

## 2.3 Mapping of all 50 screens

The 49 entries come from `apps/console/src/modules/*/screens.json` at `21cb752d`, plus the sign-in entry that HYB-490 counts as SIGNIN (`report.md:45`). The current section and parent come from `service-ia.ts:8-74`.

- **Now** gives the HYB-490 verdict (`report.md:43-49`).
- **Connects in** names the step in section 6 that makes the screen live with real or demo data.
- Routes do not change unless the Route column says so.
- Labels are MSP-mode English drafts. B10 and I02 are TW rename proposals.

| ID | Route | Current place | New section › entry or parent | New label (EN) | Now | Connects in |
|---|---|---|---|---|---|---|
| SIGNIN | entry-login | pre-sign-in | outside | Sign in | Meaningful | already live |
| L01 | /login | outside | outside | Sign in | Empty or not connected | S10.4 |
| L02 | /activate | outside | outside | Accept invitation | Empty or not connected | S10.4 |
| L03 | /recover | outside | outside | Account recovery | Empty or not connected | S10.4 |
| U01 | /home | Overview (direct) | Home (direct) | Home | Meaningful as a cost view only | S3.2 |
| U04 | /billing-findings | under U01 | Home › under U01 | All actions needed | Empty | S10.2 |
| U03 | /tasks | outside | header | My work | Empty | S10.2 |
| U02 | /closing | Settlement | Billing › under B08 | Closing calendar | Cosmetic, 1,200 placeholders | S2.4 |
| B08 | /billing-runs | Settlement | Billing › entry 1 | Bill runs | Cosmetic, runs tab not connected | S2.3 |
| S06 | /reconciliation | Settlement | Billing › under B08 | Reconciliation | Meaningful, separate fixture | S10.3 |
| B09 | /approvals | Settlement | Billing › entry 2 | Approvals | Cosmetic, 33 counted against 4 pending | S4.7 |
| I01 | /invoices | Billing | Billing › entry 3 | Invoices | Empty | S7.1 |
| B10 | /claims | under B08 | Billing › under I01 | Billing coverage ledger | Empty, 404 | S7.4 |
| B11 | /credits-cases | Billing (two entries) | Billing › entry 4 (one entry) | Credits and inquiries | Empty, 404 | S7.3 |
| I02 | /submissions | Settlement | Billing › entry 5 | Handoff and delivery | Empty | S8.2 |
| I03 | /handoffs | under I02 | Billing › under I02 | File handoff | Empty | S8.1 |
| I04 | /exports | under I01 | Billing › under I02 | Delivery packages | Empty | S8.1 |
| O04 | /customers (new) | — | Customers › entry 1 | Customers | new | S5.2 |
| O03 | /contracts | Organizations and contracts | Customers › entry 2 | Contracts | Meaningful | already live; S4.5 adds contract start |
| O01 | /organizations | Organizations and contracts | Customers › entry 3 | Organization structure | Meaningful | already live; S10.1 shows the 9 demo accounts |
| O02 | /organization-changes | under O01 | Customers › under O01 | Organization changes | Cosmetic | already live |
| B04 | /rates | Organizations and contracts | Pricing › entry 1 | Pricing rules | Meaningful | S4.1 removes the administrator 403 |
| B05 | /exchange-rates | Organizations and contracts | Pricing › entry 2 | Exchange rates and rounding | Cosmetic | S6.4 |
| S04 | /source-data | Costs | Costs › entry 1 | Cost explorer | Cosmetic, text collisions | S3.3 |
| B01 | /cost-pools | Costs | Costs › entry 2 | Infrastructure cost pools | Cosmetic | S6.2 |
| B02 | /meters | under S04 | Costs › under B01 | Metering and asset history | Empty, says no vSphere source | S10.1 |
| B03 | /allocations | Costs | Costs › entry 3 | Allocation | Cosmetic | S6.3 |
| B06 | /commitments | under S04 | Costs › entry 4 | Commitments | Cosmetic | S10.3 |
| B07 | /marketplace | under S04 | Costs › entry 5 | Marketplace | Empty | S10.3 |
| S05 | /evidence | under S04 (hidden) | Data collection › under S03 | Evidence | Broken rendering | S10.1 |
| S01 | /connections | Data collection | Data collection › entry 1 | Connections | Meaningful | already live |
| S02 | /onboarding | under S01 | Data collection › under S01 | Onboarding | Cosmetic, competing mock flow | S10.1 |
| S03 | /imports | Data collection | Data collection › entry 2 | Received inputs | Meaningful, clipped column | already live; S10.1 fixes layout |
| R01 | /reports | Reports (direct) | Reports (direct) | Reports | Empty | S9.3 |
| R02 | /history | under R01 | Reports › under R01 | History and audit | Partial | S9.4 |
| M01 | /users | Administration | Administration › entry 1 | Users and access | Meaningful | already live |
| M02 | /authentication | under M01 | Administration › under M01 | Sign-in methods | Partial | already live |
| M03 | /access | under M01 | Administration › under M01 | Roles and grants | Meaningful | already live; S4.1 grants |
| M04 | /service-accounts | under M01 | Administration › under M01 | Service accounts | Empty | S10.4 |
| M05 | /my-security | outside | account menu | My security | Meaningful | already live |
| P02 | /integrations | Administration | Administration › entry 2 | Integrations | Meaningful | already live |
| P01 | /installation | Administration | Administration › entry 3 | Installation and operations | Meaningful | already live |
| P03 | /recovery | under P01 | Administration › under P01 | Recovery | Meaningful | already live |
| P04 | /retention | under P01 | Administration › under P01 | Data retention | Meaningful | already live |
| P05 | /release-evidence | under P01 | Administration › under P01 | Release evidence | Cosmetic, text collisions | S10.4 |
| P06 | /demo | under P01 | Administration › under P01 | Demo data | Empty | S10.5 |
| P07 | /licenses | under P01 | Administration › under P01 | Licenses | Empty | S10.4 |
| A01 | /assistant | outside | header | Assistant | Empty | S10.6 |
| C01 | /portal/overview | outside (portal) | customer portal | My billing | Empty | S9.2 |
| C02 | /portal/documents | outside (portal) | customer portal | My invoices and usage | Empty | S9.2 |
| C03 | /portal/cases | outside (portal) | customer portal | My inquiries | Empty | S9.2 |

**Count check.** The table has 51 rows: the 49 registered screens, the sign-in entry, and the new O04.

## 2.4 Contextual parent fixes (Proposal)

| Screen | Current parent (`service-ia.ts`) | New parent | Reason |
|---|---|---|---|
| B10 | B08 (`:56`) | I01 | B10 traces applied coverage "through charge lines and submissions" (`docs/ui/screens/B10/spec.md:4`). It is a document-side ledger. |
| I04 | I01 (`:57`) | I02 | I04 builds recipient packages and delivery (`docs/ui/screens/I04/spec.md:4`), which is handoff work. |
| B02 | S04 (`:55`) | B01 | On-premises metering feeds infrastructure cost pools (binding register B02 rows, HB-22 section). |
| B06, B07 | S04 (`:55`) | top entries under Costs | Commitment benefits and marketplace transactions are cost views in their own right. |
| S05 | S04, filtered out of the navigation (`:95`, `:161`) | S03 | Evidence documents attach to received inputs. The filter is removed. |
| U02 | Settlement section entry (`:23`) | B08 | U02 becomes the bill run's deadline calendar. |
| S06 | Settlement section entry (`:23`) | B08 | Reconciliation differences are bill-run blockers. |
| I02 | Settlement section entry (`:23`) | Billing entry 5 | I02 is the handoff step after invoices. |
| U03 | outside | header | It is personal work, not a billing object. |

`relatedScreens` special-cases I01 to add I03 (`service-ia.ts:94`). That special case is removed, because I03 is now reached through I02.

## 2.5 Duplicate and inconsistent route fixes (Proposal)

1. **B11 has two menu entries.** `ServiceNavigation.tsx:108-111` renders B11 twice, once with `view=balances` and once with `view=cases` under the label "Billing inquiries" (`:63-65`). `aria-current` then needs a B11 special case (`:50-51`).
   - **Fix:** one entry, "Credits and inquiries". Inquiries are reached from the B11 tab, the customer hub's Inquiries tab and the home page's actions list. The `view=cases` deep link keeps working.
2. **Menu labels differ from page titles** (section 1.1).
   - **Fix:** the menu label and the page `<h1>` come from one label source per screen and mode. A unit test asserts they are equal for every screen.
3. **B10 and B11 call endpoints that do not exist.**
   - **Fix:** B10 reads `/api/v1/claims/*` (S7.4). B11 reads the new balances and cases routes (S7.3). Until then, both show the interim state (section 4.7), never a 404 panel.
4. **Two onboarding flows** (`report.md:65`).
   - **Fix:** S01 "Connect a cloud" is the one entry. S02 becomes the onboarding wizard opened from a connection and adds the on-premises source type (S10.1). The mock path is removed.
5. **Legacy deep links.** `#/billing-runs?view=charges&request=<id>` (`demo-walkthrough.md`, row 5a) and `#/approvals?view=pending&approval-q=<id>` (row 4b) keep resolving. Section 4.0 lists where each legacy key lands.
6. **The query key `mode` is already taken.** It selects the synthetic or review presentation (`apps/console/src/app/App.tsx:107`; `apps/console/src/app/service-navigation.ts:7`). The customer-type mode never uses a URL parameter (section 3.1).

## 2.6 Implementation shape and terminology (Proposal, for S2.5 and S5.3)

- **One data structure.** `service-ia.ts` keeps one data structure.
  - Each section has `{key, screens, direct}`. Each entry has its label per mode, `label: Record<OperatingProfile, Tr>`, where `Tr` is the existing KO/EN/AR tuple (`service-ia.ts:1`).
  - Section order is one fixed list. In-section entry order may vary per mode (section 3.2). No component branches on the mode.
- **B11 special cases removed.** `ServiceNavigation.tsx` loses them (`:50-51`, `:63-65`, `:108-111`).
- **Glossary decisions before S2.5.** These are recorded in `docs/ui/terminology/product-glossary.md` with definitions and forbidden implications, then pass a separate read-only TW review (`.agents/rules/product-terminology.md`):

| Concept | EN | KO draft | Note |
|---|---|---|---|
| One month's settlement of all customers | Bill run (not "billing run") | 청구 실행 | 정산 is kept for the monthly settlement concept ("Settlement for {month}", 정산), not for the run object |
| Comparing source, sales and ERP totals and confirming inputs | Reconciliation (one term; "input review" is no longer a user label) | 대사 | The actions item and blocker both say "reconciliation" |
| Approved charge minus cost | Margin (amount and %) | 마진 | Resale only (section 3.3) |
| B10 | Billing coverage ledger | 청구 적용 원장 | TW rename proposal |
| I02 | Handoff and delivery | 인계·전달 | TW rename proposal |
| Enterprise customers section | Departments | 부서 | TW draft; owner confirmation required (Q-4) |

- **Native review.** KO and AR labels stay AI drafts until native-language review (`docs/ui/design-system/terminology.md`, rule 7).

# 3. Customer-type navigation modes

## 3.1 Where the mode comes from (Fact plus Proposal)

- **Fact.** The workspace already carries an operating profile: `msp`, `single_enterprise` or `group` (`modules/organizations/types.go:14-19`, `:54-58`).
  - The organizations read returns it as `workspace.profile` (`apps/api/server/organizations.go:94`, `:226`). The sample seed sets `msp` (`apps/api/server/orgseed.go:34`).
  - Parties are `legal_entity` or `internal_unit`; issuance paths are `external_invoice` or `internal_chargeback`; transaction paths are `direct` or `resale` (`modules/organizations/types.go:29-46`).
- **Fact.** The planning treats profile as presentation: "MSP, standalone-enterprise and group-company profiles alter the default view, never authority" (`U01/spec.md:29`). Changing the profile is an activation-draft action that "never creates an MSP or legal entity" (`docs/ui/screens/S02/spec.md:74`).
- **Proposal.** The console reads the mode from the session's workspace profile (S5.1).
  - It never reads the mode from the URL, browser storage or the language setting.
  - A missing or unrecognized profile renders MSP labels with a single notice line: "Operating profile not set. Labels follow the MSP layout; amounts are unaffected."
  - Changing the profile stays where it is specified (S02 activation draft) and is audited. Under OD-4 it is not a money action.

## 3.2 What changes by mode (Proposal)

The section order is the same in every mode: Home, Billing, Customers, Pricing, Costs, Data collection, Reports, Administration. B03 Allocation stays in Costs. A mode changes only labels, home cards, O04's default list and the order of entries inside a section.

| Element | MSP resale (`msp`) | Enterprise chargeback (`single_enterprise`) | Corporate group (`group`) |
|---|---|---|---|
| Customers section label | Customers | Departments | Group companies |
| O04 default list | External customers: legal entities buying from the workspace's selling entity | Internal units (`internal_unit`) that receive chargeback | Group legal entities with their parent, plus internal units |
| B08 label | Bill runs | Chargeback runs | Bill runs |
| I01 label | Invoices | Chargeback statements | Invoices and internal statements |
| Home cards | Cost, Charge, Margin (amount and %) | Cost, Charged back, Not yet charged back | Cost and Charge per legal entity, Intercompany (status only) |
| Order inside Customers | O04, O03, O01 | O04, O01, O03 | O01, O04, O03, because the hierarchy comes first |
| Order inside Costs | S04, B01, B03, B06, B07 | B03, S04, B01, B06, B07 | S04, B01, B03, B06, B07 |
| Portal (C01 to C03) | Customer portal | Department view | Group company portal |

- **Group intercompany.** "Intercompany (status only)" is shown because settlement between legal entities without an invoice is undecided in the engine (`modules/organizations/types.go:10`, `ErrIntercompanyUndecided`). This is owner-only (Q-1).

## 3.3 What never changes with the mode or the language

- **Amounts and rules.** Amounts, rates, rounding, FX and tax treatment, approval rules, four-eyes, permissions and tenant scope do not change. The mode is presentation only (`U01/spec.md:29`).
- **Jurisdiction, currency, legal entity and document type.**
  - The document noun comes from the billing profile's issuance path (`modules/organizations/types.go:33-37`), not from the mode label.
  - An MSP workspace that also does internal chargeback shows "Chargeback statement" for those documents.
- **Language.** Selecting English, Korean or Arabic never changes the mode, currency, entity, tax profile or business meaning (`AGENTS.md`, "Core rules"; `terminology.md`, rule 8).
- **Margin.** Margin appears only where a selling price exists (resale). In chargeback, the third figure is the uncharged remainder, never a relabelled "margin".

## 3.4 Edge cases (Proposal)

- **Profile changes mid-period.** Labels switch on the next read. Closed bill runs keep their recorded document types; nothing is recomputed.
- **Mixed workspaces.** In an MSP workspace with internal units, O04 shows a "Type" column (External customer or Internal unit).
- **Test.** A test renders identical amounts and actions across the three modes for the same data.

# 4. Core screens

## 4.0 Shared information design (Proposal)

**Money.**
- Money is right-aligned in tabular numerals with its currency code. It shows at currency precision, with "Show exact" for source precision (`report.md:89`, `:119`).
- Display precision never changes a stored or computed amount. Rounding shown in a pricing layer is only the rule recorded on the candidate's policy, never a display rounding.
- Cost, charge and margin are three named figures, never summed across currencies (`U01/spec.md:64-66`). Each states its basis, for example "Cost (billed cost)" (glossary `docs/ui/terminology/product-glossary.md:26`).
- **Margin** is shown as an amount and a percentage of charge. It is computed only when:
  - cost and charge are in the same currency, using the same cost basis as the Cost figure beside it; or
  - the candidate recorded an FX conversion (`converted_total`, `converted_currency`, `fx_snapshot`, `apps/api/server/candidateread.go:29-31`), using that recorded snapshot only, never a current rate.

  Otherwise the margin cell reads "—" with the reason "Different currencies, no recorded conversion". Financial review covers this rule (S2.2).

**Rows and text.**
- Names lead and IDs follow. Hash IDs sit in a detail "Evidence" disclosure (`report.md:88`).
- Long names truncate with an ellipsis, and the full name stays the accessible name and appears on focus or hover.
- Text blocks are at most 72 characters wide, inside the full-width layout.
- States use words and weight, never color alone, with no accent strips or colored borders (`.agents/rules/usability.md`; `.agents/rules/service-screen-style.md`).
- Unknown is never zero; missing data reads "Not received" or "Not calculated" (`.agents/rules/usability.md`, rule 3).

**Page chrome.**
- The rights line under the title states what the viewer can do. A blocked action says why, beside the action (`.agents/rules/usability.md`, rules 1-2).
- **Scope bar.** A persistent scope bar under the header holds period, customer and currency. A change applies immediately (no Apply button) and invalidates selections (`U01/spec.md:135`).
- **Notices.** At most one notice line per page; further detail sits in an "About this data" disclosure (as-of time, sources, sample-record counts).
- **Demo chrome.** The demo banner and header badge follow the same rule (fixed in S2.5; `report.md:91-92`).

**Visible tabs and routable keys (all existing keys stay routable).**

| Screen | Visible structure | Routable keys that are not visible tabs, and where they land |
|---|---|---|
| U01 | One scrolling page with in-page anchors: Money, Bill run, Actions needed, Due dates and overdue, Recent changes. No tab strip. | `settlement` → Money; `tasks` → Actions needed; `payment-terms` → Due dates and overdue; `changes` → Recent changes |
| B08 list | Month table. No tabs. | `runs` → the list |
| B08 month | Customer table and detail. No tab strip. A "Month details" disclosure at the bottom holds Inputs, Rule trace, Source comparison, Pre-billing checks and Recognition. | `inputs`, `trace`, `comparison`, `validation`, `recognition` → open that "Month details" section; `charges` → the month table, or with `request` or a candidate ID, the owning customer's detail |
| B09 | Tabs: Pending, Decided, History | `pending` → Pending; `decisions` → Decided; `history` → History; `drafts` → Pending filtered to document drafts; `results` → History filtered to result cards; `delegation` → a "Delegation" disclosure on History (interim until S10.4); `recognition` → Pending filtered to recognition (interim until S8.2) |
| O04 detail | Tabs: Summary, Accounts, Charges, Approvals, Invoices, Inquiries. Contract and pricing sit in the Summary as panels with links to O03 and B04. | `contract`, `pricing` → those Summary panels |
| Charge explanation | Sections, no tabs | — |

**Responsive composition** (applies to B08, B09 and O04; the ui-designer refines it in each screen step):
- **1280 px and wider.** List-detail split. The table takes at least 60% of the width, and the detail pane takes about 40% and can be resized.
  - B08 table columns: Customer, Status, Accounts, Charge, Margin, Change, Blockers. Contract, Cost and Approval move to the detail pane.
  - B09: approval table with the charge explanation in the detail pane.
  - O04: customer table with the customer summary in the detail pane.
- **768 to 1279 px.** Table only; selecting a row opens the detail as a full page with a Back link that restores focus to the row.
- **767 px and narrower.** A stacked list. Each item shows name, status, charge and the first blocker; the detail is a full page.
- **Width.** Full viewport width at every size (`.agents/rules/service-screen-style.md`).

**External references** (re-used from the HYB-490 research and HYB-491 sources). The ui-designer records which pattern each screen adopts or rejects before the screen step.

| Pattern | Source | Adopted for |
|---|---|---|
| Invoice states Awaiting approval → Approved and sent, per calendar month | Vantage, https://docs.vantage.sh/msp_invoicing (`competitors.md:51`, `:157`) | Bill-run states, approval |
| Pending → Approved → Locked; recalculation reopens to Pending | m3ter, https://docs.m3ter.com/guides/billing-and-usage-data/running-viewing-and-managing-bills/approving-and-locking-bills-managing-bill-lifecycle (`competitors.md:56`, `:170`) | Lock after close (no reopen, P-7) |
| Bill run, draft → post | Zuora, https://docs.zuora.com/en/zuora-billing/bill-your-customer/collect-payments/billing-and-payments-workflow (`competitors.md:54`, `:167`) | One run per period |
| Grace period for draft review | Lago, https://docs.getlago.com/guide/invoicing/invoicing-settings/grace-period (`competitors.md:57`, `:171`) | "Late usage" blocker and close deadline |
| Draft → finalized; credit notes | Stripe, https://docs.stripe.com/billing/invoices/workflow (`competitors.md:55`, `:168`) | Corrections after close |
| Pricing plans, pro forma margin per billing group | AWS Billing Conductor, https://docs.aws.amazon.com/billingconductor/latest/userguide/what-is-billingconductor.html (`competitors.md:26`, `:141`) | Cost, charge and margin; applied rule |
| Repricing per customer | Google Channel Services, https://docs.cloud.google.com/channel/docs/rebilling/manage-repricing-configurations (`competitors.md:28`, `:150`) | Pricing on the customer hub |
| Fixed price-book order | CloudHealth, https://knowledge.broadcom.com/external/article/282954/partner-generated-billing-pgb-order-of-o.html (`competitors.md:86`, `:156`) | Pricing layer order on the charge |

## 4.1 Bill-run month page (B08, `/billing-runs`)

**Job.** The billing operator closes a month: sees which customers are ready, what blocks the others, and moves the month to approval and close. This is HYB-490 change 1 (`report.md:98-101`) and scorecard patterns 3, 5, 6 and 7.

**List view `#/billing-runs`.**
- One row per month, newest first.
- Columns: Period, Status, Customers ready (for example "3 of 4 approved"), Charge, Margin, Approvals pending, Close deadline. After close, a "Invoiced 2 of 4" column appears.
- "Open next month's run" is shown to a user with the closing-operator right. Otherwise a sentence names who can open it.

**Month view `#/billing-runs/<YYYY-MM>`** (route object ID; route base unchanged; no tab strip):

1. **Header.**
   - Period, as-of time, and the status flow as a stepper with the current step in bold text: Open → Calculated → In review → Approved → Closed.
   - The rights line follows, for example: "You can calculate and request approval. Approving needs a second person."
2. **Summary figures.** Cost, Charge and Margin (amount and %) per currency with basis; customers by status (counts always shown); accounts charged; blockers.
3. **Customer table** (one row per customer, department or group company):

| Column | Meaning | Source (section 5) |
|---|---|---|
| Customer | Name, then type in mixed workspaces | organizations parties |
| Status | Row status (section 4.1.1) | closing items, candidates, approvals |
| Accounts | "1 of 2 charged"; the detail adds "2 attributed, 2 with data" | organizations attribution, normalization counted runs, pricing links |
| Charge | Sum of the customer's current candidates' rated totals (`rating_total`) per currency | charge candidates |
| Margin | Amount and % per section 4.0 | derived, display only |
| Change | Charge difference and % against the previous month's approved charge | previous run |
| Blockers | In words, for example "Azure account has data but no charge", "Reconciliation not confirmed", "Changed after calculation", "Late usage after the close deadline" | derived |
| Contract, Cost, Approval | Detail pane at 1280 px and wider; full-page detail below 1280 px; never table columns | contracts, candidates, approvals |

4. **Detail.** Selecting a row opens the charge explanation (section 4.4) in the detail pane. "Open full page" goes to `#/billing-runs/<YYYY-MM>/<customer>`.
5. **Month actions,** each with its own right and refusal text:
   - "Calculate missing charges" is a capture job with visible per-customer results.
   - "Request approval for calculated customers" sends N existing `financial_charge.request` calls.
   - "Propose close" and "Approve close" (section 4.1.2).
6. **After close.** No Reopen action exists. Where it would be, the header states: "Closed months cannot be reopened. Correct with a credit or reissue." It links to I01 and B11.
7. **"Month details" disclosure.** The existing panels for Inputs, Rule trace, Source comparison, Pre-billing checks and Recognition, scoped to the month (section 4.0 table).

### 4.1.1 Status derivation (the one authoritative rule; financial review)

**Row status per customer.** The first matching rule wins:

| Order | Row status | Condition |
|---|---|---|
| 1 | Held | A closing item for this customer is `held` (`modules/closing/types.go:58`). Shows its reason. |
| 2 | Waived | The customer's `approve` item is `waived` through an approved waiver. Waivers are money decisions under four-eyes; the module refuses self-approval (`modules/closing/items.go:208`). |
| 3 | Invoiced | The `issue` item is done with an issued document as evidence (from S7.1) |
| 4 | Approved | The current candidate's charge approval is approved |
| 5 | In review | An approval request for the current candidate is pending |
| 6 | Calculated | A current captured candidate exists with no pending or approved request. A rejected request leaves the row Calculated with the blocker "Approval rejected". |
| 7 | Not calculated | No current candidate. This includes a candidate made stale by changed inputs, which carries the blocker "Changed after calculation"; any pending request on it answers `evidence_stale` and cannot be approved. |

**Run status.**
- Each row status has a rank:

| Rank | Row statuses |
|---|---|
| 0 | Not calculated, Held |
| 1 | Calculated |
| 2 | In review |
| 3 | Approved, Waived, Invoiced |

- No closing cycle for the period: **No bill run**.
- A recorded close exists: **Closed**, whatever later facts say.
- Otherwise the run status is the lowest rank over all rows: 0 is Open, 1 Calculated, 2 In review, 3 Approved.
- A cycle with no customer in scope is Open, with the blocker "No customers in scope".
- The counts per row status are always shown, so one held customer is visible.

**Table tests (S2.2, required):**

| Rows | Run status |
|---|---|
| Not calculated, Approved | Open |
| Calculated, In review | Calculated |
| In review, Approved | In review |
| Approved, Waived | Approved |
| Approved, Invoiced | Approved |
| Waived, Waived | Approved |
| Approved, Held | Open; close refused |
| none | Open, blocker "No customers in scope"; close refused |
| Stale candidate with a pending request, Approved | Open; the stale row shows "Changed after calculation" |
| Rejected request, Approved | Calculated; the rejected row shows "Approval rejected" |
| Close recorded, then late data for a customer | Closed; the next month's run gets the blocker, and a correction proposal is made |
| Close recorded, Invoiced 2 of 4 | Closed, with "Invoiced 2 of 4" |

### 4.1.2 Closing the month (financial, security review)

- **A separate record.** Close is a money finalization action, so it uses four-eyes:
  - `bill_run.close_propose` by one person, then `bill_run.close_approve` by a different person, with `bill_run.close_withdraw` available before approval.
  - The close record is a separate journaled record (period, approved customers, their candidate and approval digests, proposer, approver, time).
  - It does not complete closing `issue` items, and it never records issuance evidence. Issuance completes `issue` items with the issued document in S7.1.
- **Preconditions.** Every row is Approved, Waived or Invoiced, and no row is Held. A Held row refuses close with "Release or waive {customer} before closing" (root default; owner may change, Q-3).
- **After close.** No reopen. A late source revision raises a blocker on the next run and a correction proposal (P-7).

## 4.2 Home (U01, `/home`)

**Job.** See this period's money and what needs action. This is the U01 specification (`U01/spec.md:17`, `:29-31`), rebuilt as HYB-490 change 2 (`report.md:102`) and scorecard pattern 1. The page is one scrolling page with anchors and no tab strip (section 4.0). Desktop order:

1. **Scope bar** (persistent): period (defaults to the open bill run's month), customer, currency.
2. **Heading.** "Settlement for {month}" with the as-of time.
3. **Money.** Cost, Charge and Margin (amount and %) per currency, each with its basis and month-over-month change. Counts such as "2 customers not calculated" appear beside them, never a zero.
4. **Bill run.** The stepper for the current month with "3 of 4 approved" and the previous month's status, for example "Closed, invoiced 4 of 4". Links to B08.
5. **Actions needed.** A ranked list with counts and deep links; each item states who can act. A "See all" link goes to U04 "All actions needed".

| Action item | Deep link |
|---|---|
| "{n} approvals waiting for you" | B09 Pending, assigned to the viewer |
| "{n} accounts with data but no charge" | B08 month, Blockers filter |
| "{n} customers not calculated" | B08 month |
| "{n} reconciliations to confirm" | S06 |
| "{n} inquiries open" | B11, `view=cases` |
| "{n} invoices not issued after close" | I01 |
| "Close deadline in {d} days" | U02 |
| "Data not received for {n} accounts" | S03, completeness tab |

6. **Due dates and overdue.** Reads receivables; "Unknown" stays separate (`U01/spec.md:176-180`).
7. **Recent changes.**

- **Mobile.** Actions first, then Money, then Bill run (`U01/spec.md:31`).
- **Moved away.** The cost trend, organization breakdown and FOCUS chart move to S04's new tab `overview` ("Cost explorer"), per HYB-490 change 2.

## 4.3 Customer hub (O04, `/customers`, new)

**Job.** Answer "everything about customer X" in one place. This is HYB-490 change 3 (`report.md:103`), scorecard pattern 9, and Google's per-customer repricing.

**List `#/customers`.**
- Columns: Name, Type (mixed workspaces), Accounts ("1 of 2 charged"), This month's charge, Change, Status in the open run, Open inquiries, Next action.
- Server search and paging. The responsive rules of section 4.0 apply.

**Detail `#/customers/<id>`.**
- **Header.** Name, legal entity, billing profile (issuer → buyer → payer), currency.
- **Tabs** (section 4.0):

| Tab | Content | Source |
|---|---|---|
| Summary | This month's cost, charge and margin with change; run status; actions for this customer. Contract panel: terms, start, payment terms, link to O03. Pricing panel: applied rule and layer order, link to B04. | bill-run read, contracts, pricingpolicy |
| Accounts | Provider, account name and ID, attribution interval, data per month, charged yes or no with reason | organizations attribution, normalization runs, pricing links |
| Charges | One row per month: cost, charge, margin, status, link to the charge explanation | bill-run read |
| Approvals | Requests for this customer | approvals |
| Invoices | Documents and corrections | issuance, corrections |
| Inquiries | Cases and credits | cases, balances |

- **Adding a customer.** "Add customer" opens the existing O01 `customer-setup` flow.

## 4.4 Charge explanation (B08 detail, `#/billing-runs/<YYYY-MM>/<customer>`)

**Job.** Explain any charged amount: for an inquiry, an approval decision or an audit. This is HYB-490 changes 4 and 6 (`report.md:104`, `:110`) and scorecard patterns 10 and 11. Sections, in order:

1. **Top.** Cost, Charge and Margin per section 4.0. Then status, approval and as-of time.
2. **Pricing layer order.** A numbered list read from each candidate's trace `steps[]`, with `name`, `basis`, `parameter` and `outcome` (`candidateread.go:57-68`). For example:
   1. Base: source cost, billed cost, by service class.
   2. Markup 8%, rule `demo-retail-policy` revision 1.
   3. FX: none, or the recorded snapshot and rate.
   4. Rounding: the recorded rule (quantum 0.01, half-even).
   - A held rule is stated (`has_held_rule`, `candidateread.go:28`).
3. **Lines table.** Columns: Account, Service, SKU, Quantity, Unit cost, Cost, Rule and rate, Charge, Source.
   - Lines (`candidateLine`, `candidateread.go:34-43`) are joined with charges (`candidateCharge`, `:45-50`) by line ID on the server.
   - The line gains an additive `account` field (S4.4). A customer with several accounts has several candidates, which the read concatenates and labels by account.
   - **Unit cost** is cost divided by quantity, for display only.
   - **Source** links to the S04 row (`candidateOriginRow`, `:70-78`).
   - Excluded lines are grouped with their reason (`:52-55`).
   - Lines page on the server, and totals come from the server (`U01/spec.md:143`).
4. **Accounts not charged.** Each with its reason and, where the viewer has the right, the fixing action.
5. **Evidence disclosure.** Input and result digests, binding, run and provenance (`candidateread.go:80-86`).

## 4.5 Approval inbox (B09, `/approvals`)

**Job.** Decide money requests quickly and with information. This is HYB-490 change 5 (`report.md:105-109`) and scorecard pattern 4.

**Visible tabs.** Pending, Decided and History (section 4.0).
- Pending shows actionable pending requests. Sample records carry a "Sample" tag and are not removed by default (section 5.6).

**Rows:**

| Column | Source |
|---|---|
| Customer | target `customer` (`approvalrows.go:15-21`), resolved to a name |
| Period | target `period`, filled from the candidate in S4.2 (today "Not provided by source", `report.md:53`) |
| Kind | Charge, Pricing rule, FX, Adjustment |
| Amount | `approvalAmount.candidate` with currency (`approvalrows.go:22-29`) |
| Change | Against the previous approved month for the same customer |
| Prepared by / Requested by | author and requester (`approvalrows.go:53-60`) |
| Waiting since | request time |
| Blockers | evidence blockers (`approvalrows.go:35-47`) |

**Detail.** At 1280 px and wider, the charge explanation (section 4.4) is shown in a split pane next to the table, with the four-eyes line: "Prepared by A, requested by B. You can approve."

**Bulk approve. No new server command.**
- The console sends one existing `financial_charge.approve` call per selected row (`apps/api/server/financialchargecommands.go:108`).
- Each call is checked on its own: step-up re-authentication (`apps/api/server/stepup.go:45`, `:81`), the approver's authority and limit, `evidence_stale`, and the trust hold (`trusthold.go:72`).
- **Before sending.** Rows the viewer authored or requested are excluded from the selection, with the reason shown. The confirmation lists customer, period and amount per row and the total per currency.
- **Step-up.** When step-up is required, the console asks for re-authentication once before the first call. If a later call still needs it, that row fails visibly.
- **Pacing.** Calls are paced to the command rate limit (burst 60, one per second; `docs/features/HYB-489/design.md:100`). Progress and per-row results are announced in a live region; a failed row stays visible.

## 4.6 Other rebuilt screens (summary; detailed per step)

- **U02 Closing calendar** reads closing cycles instead of the 1,200 generated targets (`apps/console/src/modules/operations/pages/core-index-close/model.ts:58-61`; `report.md:55`).
- **I01 Invoices** shows issuance drafts and issued documents per customer and month, with corrections.
- **B11 Credits and inquiries** shows balances, reservations, cases and adjustments.
- **S04 Cost explorer** gains the `overview` tab moved from U01.

## 4.7 The interim state (Proposal; OD-3)

A screen or tab whose data path is in a later step renders one shared panel with this plain copy:

> Not available in this build yet. This page will {one-sentence purpose}. Meanwhile: {link to the nearest live screen}.

- **Step tracking.** The step ID is never shown to the user. It sits in a `data-step` attribute and in a test registry. The test fails if a registered step has merged while its panel remains, and the registry must be empty by S10.7.
- **Menu entries and tabs** for such screens carry the muted text suffix "(not yet available)" in the secondary text color, with no color fill or border.
- **Other states.** The panel never replaces a permission refusal; the panel replaces any 403, 404 or 501 caused by an unbuilt path.

# 5. Backend wiring plan

## 5.1 Data sources per core screen (Fact for existing, Proposal for new)

| Screen | Existing reads and modules | Missing |
|---|---|---|
| B08 month page | `GET /api/v1/charge-candidates[/{id}]` (`boundary.go:112-113`); preview `GET /api/v1/financial-charges/{id}/preview` (`:114`); approvals; normalization runs (`:26-28`); organizations and attribution; FOCUS overview (`apps/api/server/readers.go:29`) | Closing store and commands (module `closing`); bill-run close record; a bill-run read model per period and customer |
| U01 home | as B08, plus receivables (wired) | Settlement summary read |
| O04 hub | organizations, contracts, pricing policies, approvals, claims | Customer read model with per-account data and charged flags |
| Charge explanation | candidate detail with lines, charges, traces and origins (`candidateread.go:16-86`) | Server join of lines and charges; line `account`; previous-month comparison |
| B09 inbox | `GET /api/approval-review` (`boundary.go:21`; rows `approvalrows.go:53-60`); `financial_charge.approve` | Customer name, period from the candidate, previous approved amount; optional `origin` filter |

## 5.2 New reads and commands (Proposal)

All reads and commands take the workspace from the session only (`.agents/rules/tenant-security.md`). Another workspace's object and a missing object both answer `not_found`.

| Name | Kind | Shape (summary) | Step |
|---|---|---|---|
| `closing.calendar_propose`, `closing.calendar_approve` | commands | Wrap `ProposeCalendar` and `ApproveCalendar` (`modules/closing/registry.go:201`, `:249`), with the S2.1a module change below | S2.1a |
| `closing.cycle_open`, `closing.targets_add` | commands | Wrap `OpenCycle` and `AddTargets` (`registry.go:330`, `:399`) | S2.1a |
| `closing.item_complete`, `closing.item_hold`, `closing.item_release`, `closing.waiver_request`, `closing.waiver_approve`, `closing.waiver_withdraw` | commands | Wrap `items.go:36`, `:145`, `:152`, `:156`, `:227`, `:231`. Waiver approval is four-eyes (`items.go:208`). | S2.1a |
| `bill_run.close_propose`, `bill_run.close_approve`, `bill_run.close_withdraw` | commands | Separate close record, four-eyes (section 4.1.2) | S2.1a |
| `GET /api/v1/closing/cycles[/{id}]` | read | Cycle, stages, items, progress (`ProgressView`) | S2.1b |
| `GET /api/v1/bill-runs`, `GET /api/v1/bill-runs/{period}` | reads | Periods; per-customer rows per section 4.1; statuses per section 4.1.1 | S2.2 |
| `GET /api/v1/bill-runs/{period}/customers/{id}` | read | Charge explanation (section 4.4) | S4.4 |
| `GET /api/v1/settlement/summary` | read | Home figures and actions-needed counts | S3.1 |
| `GET /api/v1/customers[/{id}]` | read | Hub list and detail | S5.1 |
| `GET /api/approval-review` additions | read change | Row fields `customer_name`, `period` (filled), `previous_approved`; optional `origin` filter | S4.2 |
| `GET /api/v1/session` addition | read change | `workspace.profile` | S5.1 |

**Calendar approval (security review, S2.1a).**
- The module refuses self-approval of a calendar (`modules/closing/registry.go:270`). It also refuses a system actor, because `ApproveCalendar` requires a human (`registry.go:119-127`, `:255-257`).
- The first design's system-actor proposal is therefore dropped.
- **Module change.** When the workspace's optional approval policy is off, the proposer may approve their own calendar. A calendar is not a money action (OD-4). The approval records the reason `policy_off` and is audited. When the policy is on, a second human approves, as today.

**Closing stages.**
- `closing` stages are `collect`, `validate`, `approve`, `issue`, `deliver` and `settle` (`types.go:37-42`), with item states `open`, `done`, `waived` and `held` (`:55-58`).
- The bill run uses one cycle per period, with one target per in-scope customer (contract plus billing profile). Section 4.1.1 is the only status mapping.
- Item evidence uses the module's `Evidence{Kind, Reference}`: `internal_approval` with the approval ID for `approve`, and the issued document for `issue` (`types.go:48-50`).
- `deliver` and `settle` are post-close tasks shown on I01 and U01's due-dates section, not run statuses.

## 5.3 Module wiring (Proposal)

The pattern follows the existing hosts that wrap a module registry: `claims *claimsHost`, `pricing *pricingHost` and `contracts *contractStore` (`apps/api/server/server.go:156-165`), with journals such as `orgJournal` and `contractJournal`. Every wired module gets:
1. a journal with a pinned format test and replay test;
2. commands under `POST /api/v1/commands/{command}` (`boundary.go:56`);
3. session-bound reads;
4. OpenAPI entries (`apps/api/server/openapi.go`);
5. the gate check.

`costpool` and `sharedpool` already define `Op`, `DecodeOp` and `Restore` (`modules/sharedpool/op.go`, `restore.go`; `modules/costpool/op.go`, `restore.go`).

| Module | Step | Screens | Notes |
|---|---|---|---|
| closing | S2.1a, S2.1b | B08, U02, U01 | Calendar module change above |
| costpool | S6.1a | B01, B02 | |
| sharedpool, allocation | S6.1b | B03 | `allocation` is a pure calculator (`modules/allocation/allocation.go:90`, `residual.go:26`) |
| fx on charge | S6.4a | B05, charge explanation | FX capture with FOCUS v10 charges is refused today (`demo-walkthrough.md`, row 3g) |
| issuance (wired) | S7.1a | I01 | `issuance_draft.list` answers 403 to the administrator (`planning-alignment.md:36`) |
| corrections | S7.2a | I01 corrections | |
| adjustments | S7.2b | B11 adjustments | |
| balances | S7.3a | B11 balances | |
| cases | S7.3b | B11 inquiries, O04, C03 | Customer boundary (`modules/cases/cases_test.go:200`) |
| claims (wired) | S7.4 | B10 | Console only |
| exports | S8.1a | I03 | XLSX (`modules/exports/xlsx.go`) |
| delivery | S8.1b | I04 | |
| erpadapters | S8.2a | I02 | Synthetic ERP profile only |
| recognition | S8.2b | B09 recognition | |
| disclosure | S9.1a | C02, I04 | Customer projection leaks nothing internal (`modules/exports/scenarios_test.go:120`) |
| customerusage, customeraccess | S9.1b | C01 to C03 | Portal session-to-customer mapping (residual, section 7.4) |

## 5.4 Public-contract changes (complete list; Proposal)

All changes are additive. Existing fields and routes keep their meaning, and each change lands in `openapi.go` in the same step. No tracked Python file reads these API paths (`git ls-files '*.py' | xargs grep -l "/api/v1"` returns nothing at `21cb752d`), so the console and the Go demo loader are the only consumers.

| Change | Step |
|---|---|
| Commands `closing.*` (section 5.2) and their journal format (new, pinned) | S2.1a |
| Commands `bill_run.close_propose`, `close_approve`, `close_withdraw` and the close-record journal format | S2.1a |
| Read `GET /api/v1/closing/cycles[/{id}]` | S2.1b |
| Reads `GET /api/v1/bill-runs`, `/{period}` | S2.2 |
| Read `GET /api/v1/settlement/summary` | S3.1 |
| `GET /api/approval-review`: new fields and optional `origin` parameter (`sample` or `live`; absent means unchanged behavior) | S4.2 |
| Read `GET /api/v1/bill-runs/{period}/customers/{id}`; candidate line `account` field on `GET /api/v1/charge-candidates/{id}` | S4.4 |
| None on the server for contract start: `contract.start_propose` already exists (section 1.1). The console adds the propose flow. | S4.5 |
| None on the server for per-account charging under the root default (section 7.1, P-13). The pricing binding journal is unchanged. | S4.6 |
| Read `GET /api/v1/customers[/{id}]`; `workspace.profile` on `GET /api/v1/session` | S5.1 |
| Cost-pool and shared-pool commands, reads and journals | S6.1a, S6.1b |
| `pricing_policy.capture` accepts FX conversion for FOCUS v10 charges against an approved snapshot; candidate FX fields | S6.4a |
| Corrections, adjustments, balances and cases commands, reads and journals | S7.2, S7.3 |
| Exports, delivery, ERP adapter and recognition commands and reads | S8.1, S8.2 |
| Portal reads | S9.1 |
| Optional `origin` parameter on other reads that return sample-seed records | S10.5 |

**Console routes** (client contract for bookmarks):
- `#/billing-runs/<YYYY-MM>` and `#/billing-runs/<YYYY-MM>/<customer>`;
- `#/customers` and `#/customers/<id>`;
- every legacy tab key, per section 4.0.

## 5.5 Review needs (Proposal)

| Topic | Why | Steps | Review |
|---|---|---|---|
| Money derivation | Margin (amount and %), change, unit cost and run totals inform approval | S2.2, S3.1, S4.2, S4.4 | financial |
| Money behavior | Close record and its four-eyes, waivers, per-account charging, FX on charge, corrections, credits | S2.1a, S4.6, S6.4a, S7.2, S7.3 | financial; independent design review before code (`.agents/rules/design-first.md`) |
| Tenant boundary | Every new read and command; the customer portal | all server steps; S9.1 especially | tenant |
| Permission | Administrator 403s; calendar self-approval when the policy is off; bulk approval exclusions and step-up | S2.1a, S4.1, S4.7 | security |
| Public contract | Section 5.4 | the steps listed there | public contract |
| Screens | Composition, responsive rules and copy | every console step | ui-designer and a separate TW review; owner screen acceptance is separate |

## 5.6 Demo data and sample fixtures (Proposal)

- **Closing cycles.** The demo load opens an approved calendar and one cycle per demo month M-2, M-1, M and M+1 (`docs/features/HYB-489/design.md:54`), with the 4 demo customers as targets.
  - M-2 and M-1 are produced as Closed through the real commands, with synthetic approvals and the four-eyes close.
  - M is In review and M+1 is Open (P-8).
- **All 9 accounts charged.** Under the root default (P-13), each attributed account gets its own link and candidate, and the bill-run read aggregates per customer.
  - Until S4.6 merges, the month page shows "Account has data but no charge" for the 5 uncharged accounts (`docs/features/HYB-489/design.md:59-69`).
- **Sample fixtures, opt-in filter only.** The default read behavior does not change.
  - The server sample seed (`Config.Seed`, `SeedSample`, `apps/api/server/server.go:60`, `:80`) contributes, for example, the 29 sample approvals (`apps/api/server/approvalseed.go:113-118`), sample accounts and the S06 reconciliation sample (`server.go:97`).
  - Records created by that seed path carry `origin: sample`. The origin is set only by the server seed path and is immutable. Records from commands carry `origin: live`.
  - Reads accept an optional `origin` filter. The console tags sample rows "Sample" and offers an opt-in "Show only live records" filter.
  - When the filter is on, the page always states "{n} sample records hidden" in the "About this data" disclosure and in the count line.
  - B09's 33-against-4 problem is solved by the Pending tab (actionable pending only), not by hiding samples.
  - The U02 browser generator of 1,200 targets is deleted when U02 reads cycles (S2.4).
- **Accounts.** The 9 demo accounts are attributed to the demo customers, so O01 shows them (`report.md:65`).

# 6. Step plan

All steps use ticket HYB-492. Root holds the Linear claim and machine `macbook_pro` and creates one Linear sub-item per step. Each step is one branch and one PR, named `feat/HYB-492-<n>-<short>` from `origin/main`. Large steps are split up front (S2.1, S6.1, S6.4, S7.1 to S7.3, S8.1, S8.2, S9.1).

**Verification per step:**
- server: `go test -count=1 ./modules/<m>/... ./apps/api/server/...`, and the full suite run alone, `go test -count=1 -timeout 40m ./apps/api/...` (`.agents/skills/planner/SKILL.md`, step 3);
- console: `npm --prefix apps/console test` and `npm --prefix apps/console run build`;
- screens: rendered EN, KO and AR at 1440, 1024 and 390 with `style-tokens.test.ts` and `contrast.test.ts` (`.agents/rules/design-system.md`);
- docs: `python3 -m unittest discover -s tests/docs_format -v` and `git diff --check`.

**Review classes:** none, financial, tenant, security, public contract. "Screen" adds ui-designer and TW review. The owner performs screen acceptance; no step marks it done.

**Shared-file lane rule** (stated in every delegation brief):
- These files have one writer lane at a time, named in the brief: `apps/api/server/boundary.go`, `openapi.go`, `server.go`, `commands.go` (command catalogue), `apps/console/src/app/service-ia.ts`, `ServiceNavigation.tsx` and `docs/ui/terminology/product-glossary.md`.
- The lane merges `origin/main` before opening its PR. Another lane needing the file waits or hands its change to the owning lane.

## Dependency graph

```
S1 design
 ├─ S2.1a closing commands + close record ── S2.1b closing reads ── S2.2 bill-run read ─┬─ S2.3 B08 ── S2.4 U02 + demo cycles
 ├─ S2.5 navigation, interim panel, chrome (parallel with S2.1a)                        ├─ S3.1 summary ── S3.2 U01
 ├─ S4.1 admin grants (parallel with S2.1a)                                             ├─ S3.3 S04 overview (after S2.5)
 │                                                                                      ├─ S4.2 approvals read ─┐
 │                                                                                      ├─ S4.4 explanation read ┴─ S4.7 B09 + B08 detail
 │                                                                                      ├─ S4.6 per-account charging (after S4.5)
 │                                                                                      └─ S5.1 customer read ── S5.2 O04 ── S5.3 modes
 ├─ S4.5 contract start in the console (after S4.1)
 ├─ S6.1a costpool ── S6.2 B01;  S6.1b sharedpool ── S6.3 B03   (lane C, after S2.2)
 ├─ S6.4a FX on charge (after S4.4) ── S6.4b B05
 ├─ S7.1a issuance reads (after S4.7) ── S7.1b I01 ── S7.2a corrections ── S7.2b adjustments ── S7.3a balances ── S7.3b cases ── S7.3c B11
 ├─ S7.4 B10 (after S2.5)
 ├─ S8.1a exports + I03 (after S7.1b) ── S8.1b delivery + I04 ── S8.2a ERP + I02 ── S8.2b recognition
 ├─ S9.1a disclosure (after S7.3b) ── S9.1b portal access ── S9.2 C01-C03;  S9.3 R01 (after S2.2, S6.4a);  S9.4 R02 (after S2.5)
 └─ S10.1 to S10.6 ── S10.7 persona walkthrough gate
```

**Parallel lanes** (at most four agents including root):
- **Lane A, server money chain:** S2.1a, S2.1b, S2.2, S3.1, S4.2, S4.4, S5.1.
- **Lane B, console:** S2.5, then each screen step after its read merges.
- **Lane C:** S4.1, S4.5, S4.6, then S6.1a and S6.1b.
- Lanes follow the shared-file lane rule.

## Step S1: Design and step plan (this document)

- **Branch:** `feat/HYB-492-design`.
- **Goal:** a reviewed IA, mode, screen and wiring design with this step plan.
- **Acceptance criteria:**
  - [ ] All 50 screens and O04 are mapped.
  - [ ] Every core screen has its sources and missing reads.
  - [ ] Decisions are listed.
- **Verification:** docs format test; `git diff --check`; sources resolve.
- **Review class:** financial, tenant, public contract (design), plus ui-designer and TW. Round 1 FAIL, corrections in section 9; round 2 is a bounded re-review of section 9.
- **Allowed files:** `docs/features/HYB-492/design.md`. **Size:** S.

## Step S2.1a: Closing commands, calendar change and close record

- **Branch:** `feat/HYB-492-2-closing-cmd`.
- **Goal:** closing calendars, cycles, targets, items, waivers and the bill-run close record are durable and reachable through commands.
- **Acceptance criteria:**
  - [ ] The commands of section 5.2 exist. Refusals map to the module reasons (`modules/closing/types.go:76-92`). Waiver and close approval refuse the same person.
  - [ ] Calendar self-approval is allowed only with the optional approval policy off, records `policy_off`, and is audited.
  - [ ] Journals restore the same state; the cross-workspace ID answers `not_found`.
- **Verification:** focused server tests; module tests; full suite alone.
- **Review class:** financial (close, waivers), security (calendar), tenant, public contract. Independent design review before code.
- **Allowed files:** `modules/closing/registry.go`, `modules/closing/types.go` and tests; new `apps/api/server/closing*.go`, `billrunclose*.go` and tests; `server.go`; `commands.go`; `openapi.go`. Lane A owns the shared files.
- **Size:** L. Reason: module change, two journals and commands; the reads are split out into S2.1b.

## Step S2.1b: Closing reads

- **Branch:** `feat/HYB-492-2-closing-read`.
- **Goal:** `GET /api/v1/closing/cycles[/{id}]`.
- **Acceptance criteria:**
  - [ ] Session-bound and paged.
  - [ ] Progress uses the module's `ProgressView`.
- **Review class:** tenant, public contract.
- **Dependencies:** S2.1a. **Allowed files:** `apps/api/server/closingread*.go`; `boundary.go`; `openapi.go`. **Size:** S.

## Step S2.2: Bill-run read model

- **Branch:** `feat/HYB-492-2-billrun-read`.
- **Goal:** `GET /api/v1/bill-runs` and `/{period}` per sections 4.1 and 4.1.1.
- **Acceptance criteria:**
  - [ ] Row and run statuses follow section 4.1.1. All table tests listed there exist and pass.
  - [ ] Charge aggregates the customer's current candidates per currency. Margin follows section 4.0 (same basis, FX snapshot only, absent across currencies).
  - [ ] Bounded pages; totals come from one snapshot.
- **Verification:** status table tests; property test (margin = charge − cost per currency and basis; customer charge = sum of its candidates); tenant tests.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.1b. **Allowed files:** new `apps/api/server/billrun*.go` and tests; `boundary.go`; `openapi.go`. **Size:** M.

## Step S2.3: B08 list and month page (console)

- **Branch:** `feat/HYB-492-2-b08`.
- **Goal:** B08 per section 4.1, with the responsive rules of section 4.0.
- **Acceptance criteria:**
  - [ ] List and month views from live reads, with no tab strip on the month page; legacy keys land per section 4.0.
  - [ ] The close actions show their four-eyes line and refusals; Closed months show the no-reopen text.
  - [ ] Layout at 1440, 1024 and 390 follows section 4.0.
- **Verification:** console tests for the model and redirects; build; rendered EN, KO and AR.
- **Review class:** screen.
- **Dependencies:** S2.2, S2.5. **Allowed files:** `apps/console/src/modules/calculation/pages/billing-runs/**`, `apps/console/src/modules/calculation/screens.json`; new `docs/ui/screens/B08/spec.md`. **Size:** M.

## Step S2.4: U02 on closing cycles, and demo cycles

- **Branch:** `feat/HYB-492-2-u02-demo`.
- **Goal:** U02 reads cycles; the demo load creates the calendar, cycles and closes of section 5.6.
- **Acceptance criteria:**
  - [ ] The 1,200-target generator is removed.
  - [ ] After a demo load, M-2 and M-1 are Closed, M is In review and M+1 is Open.
  - [ ] The demo dataset test pins them.
- **Verification:** `go test ./apps/api/demoload/...`; console tests; rendered check.
- **Review class:** screen; financial.
- **Dependencies:** S2.2, S2.3. **Allowed files:** `apps/api/demoload/*`; `apps/console/src/modules/operations/pages/core-index-close/**`. **Size:** M.

## Step S2.5: Navigation, interim panel and chrome

- **Branch:** `feat/HYB-492-2-nav`.
- **Goal:** sections 2.2 to 2.6 with MSP labels; the section 4.7 panel and suffix; the demo banner and badge fixes; the persistent scope bar shell; the glossary decisions of section 2.6.
- **Acceptance criteria:**
  - [ ] Every route appears at most once; the menu label equals the page title. Tests assert both.
  - [ ] No screen shows 403, 404 or 501 for an unbuilt path. The panel registry test exists.
  - [ ] Banner and badge state the data source in at most one notice line.
- **Verification:** `service-navigation.test.ts`, the panel registry test; rendered nav in EN, KO and AR.
- **Review class:** screen (ui-designer, TW).
- **Dependencies:** S1. Parallel with S2.1a.
- **Allowed files:** `apps/console/src/app/service-ia.ts`, `ServiceNavigation.tsx`, `service-navigation*.ts`, `remaining-screens.ts`, `RemainingEntryShell.tsx`, `ServiceHeader.tsx`, `DemoData.tsx`, `DataSource.tsx` and tests; `docs/ui/terminology/product-glossary.md`. Lane B owns the shared files.
- **Size:** L. Reason: the shell pieces must change together for one coherent state.

## Step S3.1: Settlement summary read

- **Branch:** `feat/HYB-492-3-summary`.
- **Goal:** `GET /api/v1/settlement/summary?period=`.
- **Acceptance criteria:**
  - [ ] Counts come from the same derivations as B08, B09, S06, B11 and I01.
  - [ ] Counts hidden by permission are omitted, not zero.
  - [ ] Unknown is distinct from zero.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.2. **Allowed files:** new `apps/api/server/settlement*.go`; `boundary.go`; `openapi.go`. **Size:** S.

## Step S3.2: U01 Home

- **Branch:** `feat/HYB-492-3-u01`.
- **Goal:** U01 per section 4.2, as one scrolling page with anchors.
- **Acceptance criteria:**
  - [ ] Money, Bill run and Actions needed come from live reads.
  - [ ] Each action deep-links to a filtered target.
  - [ ] Legacy tab keys scroll to their anchors.
- **Review class:** screen.
- **Dependencies:** S3.1, S2.3. **Allowed files:** `apps/console/src/modules/operations/pages/overview/**`, except the chart files moved by S3.3. **Size:** M.

## Step S3.3: Cost explorer moves to S04

- **Branch:** `feat/HYB-492-3-s04`.
- **Goal:** the FOCUS cost overview becomes S04 tab `overview`; the S04 text collisions are fixed (`report.md:48`).
- **Acceptance criteria:**
  - [ ] Charts render under S04 with the same data.
  - [ ] U01 no longer hosts them.
  - [ ] No clipped or overlapping columns.
- **Review class:** screen.
- **Dependencies:** S2.5. Parallel with S3.2, with disjoint files named in both briefs.
- **Allowed files:** `apps/console/src/modules/sources/**`; the chart files `CostTrend.tsx`, `FocusChart.tsx`, `OrgBreakdown.tsx`, `chart-scale.ts` and `focus-values.ts` moved from `operations/pages/overview/`. **Size:** M.

## Step S4.1: Administrator grants for pricing setup and capture

- **Branch:** `feat/HYB-492-4-grants`.
- **Goal:** the administrator can set up pricing and capture charges under OD-4. Four-eyes stays on approving pricing and charges.
- **Acceptance criteria:**
  - [ ] No 403 on pricing setup and capture for the administrator (`report.md:92`).
  - [ ] Self-approval is still refused.
  - [ ] Grants are audited.
- **Review class:** security, tenant.
- **Dependencies:** S1. **Allowed files:** `apps/api/server/demogrants*.go`, `pricingaccess*.go`, related role-mapping tests. **Size:** S.

## Step S4.2: Approval inbox read additions

- **Branch:** `feat/HYB-492-4-approvals-read`.
- **Goal:** customer name, filled period, previous approved amount, optional `origin` filter.
- **Acceptance criteria:**
  - [ ] The period is filled from the candidate for charge approvals.
  - [ ] `origin=live` excludes seed records; absent `origin` is unchanged behavior.
  - [ ] The change figure uses the previous approved month only.
- **Review class:** financial, public contract.
- **Dependencies:** S2.2. **Allowed files:** `apps/api/server/approvalread.go`, `approvalrows.go`, `approvalseed.go` and tests; `openapi.go`. **Size:** M.

## Step S4.4: Charge explanation read

- **Branch:** `feat/HYB-492-4-explain-read`.
- **Goal:** `GET /api/v1/bill-runs/{period}/customers/{id}` per section 4.4, and the line `account` field.
- **Acceptance criteria:**
  - [ ] Lines are joined with charges by line ID, and the layer order comes from the trace.
  - [ ] Several candidates per customer are concatenated by account.
  - [ ] Unlinked accounts are listed with reasons.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.2. **Allowed files:** new `apps/api/server/billrunexplain*.go`; `candidateread.go`; `boundary.go`; `openapi.go`. **Size:** M.

## Step S4.5: Contract start in the console

- **Branch:** `feat/HYB-492-4-contract-start`.
- **Goal:** a customer created in the console gets contract terms and a start through the existing server commands (section 1.1 re-diagnosis).
- **Acceptance criteria:**
  - [ ] O03 offers "Propose contract start" calling `contract.start_propose`. Approval by a second person, because terms carry prices (OD-4).
  - [ ] The form checks that the contract customer and seller match the billing profile's buyer and issuer (`approvalnormalized.go:210-211`) and says so before submitting.
  - [ ] HYB-481 walkthrough rows 2a to 5a pass for a newly created customer.
- **Review class:** financial, screen. No server public-contract change.
- **Dependencies:** S4.1. **Allowed files:** `apps/console/src/modules/organizations/pages/contracts/**`. **Size:** M.

## Step S4.6: Charge every attributed account (no engine change)

- **Branch:** `feat/HYB-492-4-per-account`.
- **Goal:** each attributed account gets its own link and candidate, and the bill-run read aggregates per customer (P-13).
- **Acceptance criteria:**
  - [ ] Before code, a test establishes whether the existing engine accepts a second account's link in the same scope and period. It is refused only when a live candidate already exists (`binding.go:148-150`; `chargebindingcommands.go:288-300`).
    - If it is accepted, the loader links and captures per account in that order.
    - If it is refused, the step stops and returns to root and the owner (Q-2). It does not change the engine.
  - [ ] After a demo load, all 9 accounts are charged. No run or row is counted twice.
  - [ ] The demo dataset golden is updated.
- **Review class:** financial.
- **Dependencies:** S4.5, S2.2. **Allowed files:** `apps/api/demoload/*`; tests under `apps/api/server/` for the link behavior. **Size:** M.

## Step S4.7: B09 inbox and B08 charge detail (console)

- **Branch:** `feat/HYB-492-4-b09`.
- **Goal:** sections 4.4 and 4.5 rendered, with bulk approval as N existing approve calls.
- **Acceptance criteria:**
  - [ ] Tabs Pending, Decided and History, with legacy keys per section 4.0. The split pane appears at 1280 px and wider.
  - [ ] Bulk approval excludes own rows, re-authenticates once, paces calls to the rate limit and reports per-row results in a live region.
  - [ ] The charge detail shows layer order, joined lines and source links.
- **Review class:** screen; security (step-up and exclusions); financial (confirmation totals).
- **Dependencies:** S4.2, S4.4, S2.3. **Allowed files:** `apps/console/src/modules/issuance/pages/approval-inbox/**`, `apps/console/src/modules/calculation/pages/billing-runs/**`. **Size:** M.

## Step S5.1: Customer read and session profile

- **Branch:** `feat/HYB-492-5-customer-read`.
- **Goal:** `GET /api/v1/customers[/{id}]`, and `workspace.profile` on the session.
- **Acceptance criteria:**
  - [ ] Hub data per section 4.3.
  - [ ] Per-account data and charged flags.
  - [ ] The profile is read from the organizations registry.
- **Review class:** tenant, public contract.
- **Dependencies:** S2.2. **Allowed files:** new `apps/api/server/customers*.go`; `session.go`; `openapi.go`. **Size:** M.

## Step S5.2: O04 customer hub (console)

- **Branch:** `feat/HYB-492-5-o04`.
- **Goal:** O04 at `/customers`, with list and detail, per sections 4.0 and 4.3.
- **Acceptance criteria:**
  - [ ] Registered in `organizations/screens.json` with a new spec.
  - [ ] Tabs live or showing the interim panel.
  - [ ] Responsive rules as in section 4.0.
- **Review class:** screen.
- **Dependencies:** S5.1. **Allowed files:** `apps/console/src/modules/organizations/pages/customers/**` (new), `apps/console/src/modules/organizations/screens.json`, new `docs/ui/screens/O04/spec.md`. **Size:** M.

## Step S5.3: Mode-aware labels and order

- **Branch:** `feat/HYB-492-5-modes`.
- **Goal:** section 3: fixed section order, mode labels, home cards, O04 default list and in-section order.
- **Acceptance criteria:**
  - [ ] Labels follow the session profile; an unknown profile uses MSP labels with one notice line.
  - [ ] The section order is identical in all modes.
  - [ ] Amounts and actions are identical in all modes (test).
- **Review class:** screen, TW; owner confirmation of "Departments" (Q-4).
- **Dependencies:** S5.2, S2.5. **Allowed files:** `apps/console/src/app/service-ia.ts`, `ServiceNavigation.tsx`, `shell-copy.ts`; the glossary. Lane B owns the shared files. **Size:** S.

## Step S6.1a: Wire `costpool`

- **Branch:** `feat/HYB-492-6-costpool`.
- **Goal:** cost pools are durable with commands and reads.
- **Acceptance criteria:**
  - [ ] Journal replay restores the same state.
  - [ ] Covers never cover a host twice.
  - [ ] Tenant-bound reads.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.2. **Allowed files:** new `apps/api/server/costpool*.go`; `server.go`; `boundary.go`; `openapi.go`. Lane C owns the shared files. **Size:** M.

## Step S6.1b: Wire `sharedpool` and `allocation`

- **Branch:** `feat/HYB-492-6-sharedpool`.
- **Goal:** shared-pool runs, shares and chargeback publication.
- **Acceptance criteria:**
  - [ ] Allocated plus unallocated equals the pool total per currency (binding register B03 row).
  - [ ] Journal replay.
  - [ ] Tenant-bound reads.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S6.1a. **Allowed files:** new `apps/api/server/sharedpool*.go`; `server.go`; `boundary.go`; `openapi.go`. **Size:** M.

## Step S6.2: B01 on live data

- **Branch:** `feat/HYB-492-6-b01`.
- **Goal:** B01 shows pools, assets and covers, with idle and unattributed cost explicit and a calculation-not-ready state.
- **Review class:** screen.
- **Dependencies:** S6.1a. **Allowed files:** `apps/console/src/modules/pricing/pages/infrastructure-cost/**`. **Size:** M.

## Step S6.3: B03 on live data

- **Branch:** `feat/HYB-492-6-b03`.
- **Goal:** B03 shows allocation runs, shares and publication, with conserved totals.
- **Review class:** screen.
- **Dependencies:** S6.1b. **Allowed files:** `apps/console/src/modules/pricing/pages/allocation-policies/**`. **Size:** M.

## Step S6.4a: FX on the charge (server)

- **Branch:** `feat/HYB-492-6-fx-charge`.
- **Goal:** capture converts a v10 charge through an approved FX snapshot, and the FX step appears in the trace.
- **Acceptance criteria:**
  - [ ] Capture with FX succeeds against an approved snapshot and records it.
  - [ ] Cost, charge and FX difference stay separate (binding register R01, SP-03).
  - [ ] FX approval remains four-eyes.
- **Review class:** financial, public contract. Independent design review before code.
- **Dependencies:** S4.4. **Allowed files:** `apps/api/server/fx*.go`, `candidatecapture*.go` and tests; `openapi.go`. **Size:** M.

## Step S6.4b: B05 on live FX

- **Branch:** `feat/HYB-492-6-b05`.
- **Review class:** screen.
- **Dependencies:** S6.4a. **Allowed files:** `apps/console/src/modules/pricing/pages/fx-rounding/**`, `fx-records/**`. **Size:** M.

## Step S7.1a: Issuance reads and grants

- **Branch:** `feat/HYB-492-7-issuance-read`.
- **Goal:** the administrator 403 on `issuance_draft.list` is resolved under OD-4; issuance completes closing `issue` items with the document as evidence.
- **Review class:** financial, security, public contract.
- **Dependencies:** S4.7, S2.1a. **Allowed files:** `apps/api/server/financialissuancedraftread.go`, `financialissuancedraftaccess*.go`, new `apps/api/server/billrunissue*.go`. **Size:** M.

## Step S7.1b: I01 invoices (console)

- **Branch:** `feat/HYB-492-7-i01`.
- **Goal:** document lines trace to the charge; "Invoiced n of N" appears on B08 and U01.
- **Review class:** screen.
- **Dependencies:** S7.1a. **Allowed files:** `apps/console/src/modules/issuance/pages/invoices/**`. **Size:** M.

## Step S7.2a: Corrections

- **Branch:** `feat/HYB-492-7-corrections`.
- **Goal:** after close, money changes only by credit or reissue (scorecard 5). Wired with a journal; I01 Corrections tab live.
- **Review class:** financial, tenant, public contract. Independent design review before code.
- **Dependencies:** S7.1b. **Allowed files:** new `apps/api/server/corrections*.go`; `boundary.go`; `openapi.go`; the I01 page corrections files. **Size:** M.

## Step S7.2b: Adjustments

- **Branch:** `feat/HYB-492-7-adjustments`.
- **Goal:** pre-issuance adjustments under four-eyes; B11 Adjustments tab live.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S7.2a. **Allowed files:** new `apps/api/server/adjustments*.go`; `boundary.go`; `openapi.go`. **Size:** M.

## Step S7.3a, S7.3b, S7.3c: Balances, cases and B11

- **Branches:** `feat/HYB-492-7-balances`, `-cases`, `-b11`.
- **Goal:** `balances` (S7.3a) and `cases` (S7.3b) wired with journals; B11 one entry with live tabs; O04 Inquiries live (S7.3c).
- **Acceptance criteria:**
  - [ ] Inquiry and credit states are separate (`docs/ui/screens/B11/spec.md:4`).
  - [ ] The customer boundary is enforced.
  - [ ] No interim panel remains on B11.
- **Review class:** S7.3a and S7.3b are financial, tenant and public contract; S7.3c is screen.
- **Allowed files:**
  - S7.3a: new `apps/api/server/balances*.go`;
  - S7.3b: new `apps/api/server/cases*.go`;
  - S7.3c: `apps/console/src/modules/history/pages/credits-cases/**`.
- **Size:** M each.

## Step S7.4: B10 on the claims reads

- **Branch:** `feat/HYB-492-7-b10`.
- **Goal:** B10 reads `/api/v1/claims/*` (`claimsreads.go:405-407`).
- **Review class:** screen.
- **Dependencies:** S2.5. **Allowed files:** `apps/console/src/modules/calculation/pages/claim-history/**`. **Size:** S.

## Step S8.1a: XLSX exports and I03

- **Branch:** `feat/HYB-492-8-exports`.
- **Goal:** `exports` wired; I03 file handoff live.
- **Review class:** financial, tenant, security, public contract, screen.
- **Dependencies:** S7.1b. **Allowed files:** new `apps/api/server/exports*.go`; `boundary.go`; `openapi.go`; `apps/console/src/modules/delivery/pages/handoffs/**`. **Size:** M.

## Step S8.1b: Delivery and I04

- **Branch:** `feat/HYB-492-8-delivery`.
- **Goal:** `delivery` wired; I04 packages and attempts live with synthetic recipients.
- **Review class:** tenant, security, public contract, screen.
- **Dependencies:** S8.1a. **Allowed files:** new `apps/api/server/delivery*.go`; `boundary.go`; `openapi.go`; `apps/console/src/modules/delivery/pages/exports/**`. **Size:** M.

## Step S8.2a: Synthetic ERP and I02

- **Branch:** `feat/HYB-492-8-erp`.
- **Goal:** `erpadapters` wired against a synthetic profile; I02 live; automatic posting off by default (binding register I02, EI-02).
- **Review class:** financial, security, public contract, screen.
- **Dependencies:** S8.1b. **Allowed files:** new `apps/api/server/erpadapters*.go`; `boundary.go`; `openapi.go`; `apps/console/src/modules/delivery/pages/submissions/**`. **Size:** M.

## Step S8.2b: Recognition

- **Branch:** `feat/HYB-492-8-recognition`.
- **Goal:** `recognition` wired; the B09 recognition filter live; the 501 removed (`approvalread.go:108-110`).
- **Review class:** financial, public contract, screen.
- **Dependencies:** S8.2a. **Allowed files:** new `apps/api/server/recognition*.go`; `approvalread.go`; `boundary.go`; `openapi.go`. **Size:** M.

## Step S9.1a: Customer disclosure projection

- **Branch:** `feat/HYB-492-9-disclosure`.
- **Goal:** `disclosure` wired. Internal fields such as supplier cost and margin never reach a customer projection.
- **Review class:** tenant, security, public contract. Independent design review before code.
- **Dependencies:** S7.3b. **Allowed files:** new `apps/api/server/disclosure*.go`; `boundary.go`; `openapi.go`. **Size:** M.

## Step S9.1b: Portal access and usage

- **Branch:** `feat/HYB-492-9-portal-access`.
- **Goal:** `customeraccess` and `customerusage` wired. A portal session maps to exactly one customer party; another customer's ID answers `not_found`.
- **Review class:** tenant, security, public contract. Independent design review before code.
- **Dependencies:** S9.1a. **Allowed files:** new `apps/api/server/portal*.go`; `boundary.go`; `openapi.go`. **Size:** M.

## Step S9.2: C01 to C03 customer portal

- **Branch:** `feat/HYB-492-9-portal`.
- **Review class:** screen.
- **Dependencies:** S9.1b. **Allowed files:** `apps/console/src/modules/customer-portal/**`. **Size:** M.

## Step S9.3: R01 reports

- **Branch:** `feat/HYB-492-9-r01`.
- **Goal:** cost, charge and margin by customer, provider and month, with the FX difference as its own component.
- **Review class:** financial, public contract, screen.
- **Dependencies:** S2.2, S6.4a. **Allowed files:** new `apps/api/server/reports*.go`; `boundary.go`; `openapi.go`; `apps/console/src/modules/analytics/pages/reports/**`. **Size:** M.

## Step S9.4: R02 history and audit

- **Branch:** `feat/HYB-492-9-r02`.
- **Goal:** R02 reads the command journal for billing objects (`planning-alignment.md:42`).
- **Review class:** tenant, screen.
- **Dependencies:** S2.5. **Allowed files:** `apps/console/src/modules/history/pages/activity-history/**`; a read in new `apps/api/server/historyread*.go` if needed. **Size:** M.

## Step S10: Remaining screens and demo coherence

Each sub-step is one branch, `feat/HYB-492-10-<n>`.

| Sub-step | Scope | Review |
|---|---|---|
| S10.1 | Sources coherence: one onboarding flow from S01 with an on-premises source type; B02 detects the loaded vSphere data (`report.md:56`); S05 rendering; S03 column fix; O01 shows the 9 demo accounts | screen; tenant |
| S10.2 | U03 My work and U04 All actions needed, from the same derivations as U01 | screen |
| S10.3 | B06 Commitments, B07 Marketplace and S06 on demo data, sample rows tagged | screen; financial for B06 |
| S10.4 | L01 to L03, M04, P05, P07 and the B09 delegation disclosure | screen; security |
| S10.5 | P06 demo page; the `origin` filter on remaining reads with sample records | screen; public contract |
| S10.6 | A01 Assistant on read-only billing context, advisory only | security, screen |
| S10.7 | Persona walkthrough gate: an independent reviewer re-runs the four HYB-490 persona jobs (`report.md:60-65`) and the twelve-pattern scorecard; the interim-panel registry is empty. Owner screen acceptance follows separately. | independent review |

# 7. Decisions, risks and residuals

## 7.1 Provisional decisions made by root (conservative, changeable)

| # | Decision | Why | How to change |
|---|---|---|---|
| P-1 | B08 becomes the bill run; U02 its calendar | B08 owns the route and the charges | Swap roles in `service-ia.ts` |
| P-2 | New screen ID O04 Customers | O01 is the structure tree | Fold into O01 tabs |
| P-3 | B11 keeps one menu entry, "Credits and inquiries" | Removes the duplicate route | Split inquiries into its own screen later |
| P-4 | The mode comes from the workspace operating profile, with MSP fallback and one notice line. It is never a URL or language setting. | Existing fact (`modules/organizations/types.go:14-19`); `mode` is taken in the URL | Change only the S5.1 read |
| P-5 | Margin only for resale; chargeback shows the uncharged remainder | No false margin for internal allocation | Label change |
| P-6 | Calendar approval: the proposer may self-approve with `policy_off` when the optional approval policy is off; a second human when it is on. Needs a module change in S2.1a. The system-actor idea is dropped. | OD-4: a calendar is not money; the module refuses system actors (`registry.go:119-127`, `:255-257`) | Security review in S2.1a |
| P-7 | No reopen after close; corrections by credit or reissue | Lock-after-close pattern; immutable issued corrections (`monthly-settlement-schema.md:14`) | Owner (Q-3) |
| P-8 | Demo history months are produced through the real commands | Honest, replayable demo | Adjust the loader |
| P-9 | Sample records: origin is set by the server seed path only and is immutable; opt-in "Show only live records" filter; hidden counts always shown; defaults unchanged | No silent default change; fixes the mixing (`report.md:87`) | Change the default later with evidence |
| P-10 | Bulk approval is N existing `financial_charge.approve` calls; no new command | Keeps every per-charge check and no new public contract | Financial and security review in S4.7 |
| P-11 | Status rules per section 4.1.1 (first-match row status; lowest-rank run status) | One rule; no hidden held customer | Financial review in S2.2 |
| P-12 | Cost uses the candidate's recorded cost basis and says which; margin uses the same basis | No conflation of cost meanings | Follows the contract basis |
| P-13 | One link and candidate per account; the bill-run read aggregates per customer; no engine change | Smallest change; the engine refuses only after a live candidate exists | Owner (Q-2); S4.6 stops if the engine refuses |
| P-14 | Close is four-eyes with a separate close record; close is refused while any customer is Held | Close finalizes money (OD-4) | Owner and financial review (Q-3) |
| P-15 | Waivers are money decisions under four-eyes (`items.go:208`) | A waiver removes a customer from the charge | Owner |
| P-16 | Fixed section order in every mode; B03 stays in Costs | Predictable navigation across modes | Owner |
| P-17 | TW drafts: "Departments", "Billing coverage ledger", "Handoff and delivery", "Bill run" / 청구 실행 | Section 2.6 | TW review; owner confirms "Departments" |

## 7.2 Owner-only questions

| # | Question | Default until answered |
|---|---|---|
| Q-1 | In group mode, how is intercompany settlement shown and done? The engine records it as undecided (`modules/organizations/types.go:10`). | Status only; no amounts |
| Q-2 | One charge per account aggregated per customer (P-13), or one charge covering all accounts? | P-13 |
| Q-3 | May a run be closed with Held customers, and may a closed run ever reopen? | Refuse close while Held (P-14); never reopen (P-7) |
| Q-4 | Confirm "Departments" (against, for example, "Cost centers") for the enterprise mode. | TW draft "Departments" |

## 7.3 Risks

- **Scope size.** About 45 PRs. Each step leaves main working, and the order front-loads the money chain (S2 to S4).
- **Derived money figures could mislead an approver.** Financial review and property tests in S2.2, S4.2 and S4.4.
- **Per-account charging may be refused by the engine.** S4.6 tests this first and stops rather than changing the engine.
- **Permission drift.** S4.1 keeps four-eyes on money; tests assert self-approval refusal. The calendar change is limited to non-money approval with the policy off.
- **Bulk approval and the rate limit.** Large selections take N seconds; the console paces calls and shows progress.
- **Server file growth.** Every file stays under 1,500 lines (`AGENTS.md`).
- **Shared files.** The lane rule in section 6 governs edits.
- **Mode and KO/AR labels without native review.** They stay drafts (`terminology.md`, rule 7).

## 7.4 Residuals

- **Local specs.** B08, I01, I02, I03, C01 to C03 and R01 have local, untracked specs (`planning-alignment.md:118`). Each screen step publishes the spec it changes.
- **Portal tenant mapping.** How a portal session maps to exactly one customer party is not designed yet. `customeraccess` is not imported by `apps/api` (0 files at `21cb752d`). This is a tenant residual to close in S9.1b's design review before any portal read ships.
- **Tax and e-invoicing.** Out of scope (`competitors.md:122`). I01 keeps "Tax not computed" (`demo-walkthrough.md`, row 5a).
- **AI sources.** TokenMeter and HawkEye stay unwired (W-10/W-11 deferred).
- **Real providers and ERP.** These stay behind owner decisions D03, D05, D06 and D07.
- **Owner acceptance.** Owner screen acceptance is outside every step's definition of done.
- **HYB-481 walkthrough.** `demo-walkthrough.md:138` states the contract-start hold incorrectly (section 1.1). S4.5 corrects that document.

# 8. Verification of this document

Run on 2026-12-11, machine `macbook_pro`, branch `feat/HYB-492-design` at base `21cb752d`:

- `git diff --cached --check`: PASS, no output.
- `python3 -m unittest discover -s tests/docs_format -v`: 9 tests, 1 FAIL.
  - The failure is `test_okf_status`. It names only tracked `docs/features/HYB-341/*.md` files with the status values `active`, `implemented`, `verified` or empty, already on `origin/main` at `21cb752d`.
  - This document uses `status: draft` and is not named. The HYB-341 failure is a pre-existing residual outside this ticket.
- Front matter `sources`: all 30 relative paths resolve from this folder (script check).
- Screen count: `screens.json` files list 49 screens. With the sign-in entry and O04, the section 2.3 table has 51 rows.

No code, tests or rendered screens were changed or run for behavior.

# 9. Review record

## Round 1 (on `f56d74b7`): both reviews FAIL, direction sound

**Money, tenant and contract review.**

| Finding | Resolution |
|---|---|
| B1 system actor cannot approve a calendar | Dropped; module change for `policy_off` self-approval (section 5.2, P-6, S2.1a) |
| B2 Closed conflated with issuance | Separate four-eyes close record; issuance completes `issue` in S7.1a (section 4.1.2, 5.2, P-14) |
| B3 status rules inconsistent | One first-match row rule, lowest-rank run rule, table tests (section 4.1.1, P-11) |
| B4 bulk approval as a new command | N existing approve calls with per-call checks (section 4.5, P-10, S4.7) |
| B5 sample exclusion by default | Opt-in filter, immutable seed-path origin, hidden counts shown (section 5.6, P-9) |
| N6 cited evidence errors | Contract start re-diagnosed (section 1.1, S4.5, 7.4); `report.md:93` example now cites `screens.json:55` and `service-ia.ts:99`; HYB-489 line `:108`; seed constants `server.go:60`, `:80` |
| N7 rounding display | Only the recorded rule is shown; display never changes stored amounts (section 4.0, 4.4) |
| N8 margin rules | Same basis, absent across currencies, recorded FX snapshot only, financial review (section 4.0, S2.2) |
| N9 dependencies | S5.1 depends on S2.2; S4.6 no longer blocks; S6.4a depends on S4.4 (section 6 graph) |
| N10 public-contract list | Complete list, console routes, no Python consumer (section 5.4) |
| N11 Reopen | Refusal text after close; no Reopen command (section 4.1 item 6) |
| N12 waiver four-eyes | P-15, section 4.1.1, 5.2 |
| N13 allowed files and L splits | Splits decided up front; allowed files for S8 and S9 (section 6) |
| N14 shared-file lane rule | Section 6 |
| N15 portal mapping | Tenant residual (section 7.4), S9.1b |

**IA and screen review.**

| Finding | Resolution |
|---|---|
| B1 visible tabs vs routable keys | Section 4.0 table |
| B2 interim panel copy and suffix | Section 4.7 |
| B3 fixed section order | Section 2.1, 3.2, P-16 |
| B4 responsive composition | Section 4.0 responsive rules, 4.5 split pane |
| N5 accounts wording | "1 of 2 charged" (section 4.1, 4.3) |
| N6 menu label equals title | "Home" (section 2.2), test in S2.5 |
| N7 U04 label | "All actions needed" |
| N8 TW renames and one term | B10, I02, reconciliation; glossary decisions before S2.5 (section 2.6) |
| N9 chrome, scope bar, notices | Section 4.0; banner and badge in S2.5 |
| N10 margin %, invoiced count, B09 split pane | Sections 4.0, 4.1, 4.2, 4.5 |

**S2.1a addendum (2026-12-12).** S2.1a uses one closing journal instead of the "two journals" in its size line. Its commands answer `permission_denied` for a foreign or missing target ID, the command-framework rule, instead of section 5.2's `not_found`; the reads keep `not_found` ([s2-1a.md](s2-1a.md), section 9a). R-4 is carried as a HYB-492 residual: without the HYB-480 R0b policy, one administrator can create a second identity and satisfy four-eyes alone.

**S2.2 addendum (2026-12-12, HYB-501).** Root records these as provisional financial decisions for the bill-run read; the owner confirms or changes them.
- **Cost rule `candidate_input_cost`.** The Cost figure and margin use the sum of every input line cost the candidate recorded, on the candidate's cost basis and in its rating currency. Lines the rating excluded or did not sell are included, because they are cost the MSP carries for that charge. It is not a live FOCUS read.
- **Margin percentage.** `margin_percent` is margin divided by charge, times 100, rounded half-even to 2 decimals, per currency and cost basis. It is absent when the charge is zero or the margin is absent.
- **Run totals.** Waived rows leave the run's charge, cost and margin and appear as a separate `waived` charge per currency. Held rows stay in the totals because they are still to be billed.
- **Row blockers added in review.** `closing_approval_not_recorded` marks an Approved row whose closing `approve` item is still open (the `closing.item_complete` action is due). `approval_stale` marks a Calculated row whose approved request no longer passes the current-evidence check or was superseded after approval.
- **Residual (read cost).** Both reads take the exclusive domain lock, because the approval-currency check assumes it. Each run summary checks approval evidence for every target, and again in the close-readiness snapshot. At the bounds that is up to 24 runs per list page times up to 10,000 targets per installation, with two evidence checks per current candidate. A per-read evidence cache was not added, because the close snapshot path is shared with `bill_run.close_*`.

**S2.4 addendum (2026-12-12, HYB-504).** Root re-scoped S2.4. This is a deviation from P-8 and section 5.6.
- **Demo load.** The demo load creates one approved calendar, `demo-calendar` (proposed by admin, approved by admin2), and one cycle, for the chargeable month M+1, with the 4 demo customers' contracts as targets. B08 shows M+1 as In review with 4 pending requests, which `TestDemoLoadRunsOnceThroughThePublicCommands` pins through `GET /api/v1/bill-runs`.
- **No history cycles.** M-2, M-1 and M get no cycle, because cycles without charges would only show "Not calculated".
- **Closed history deferred to HYB-505,** for two reasons.
  - Contract starts cannot be backdated: `contract.start_propose` refuses a `from` before today (`apps/api/server/contractstart.go:133`, and `:225` at approval). The three new demo contracts therefore start on the load day, and capture needs an active contract for every day of the billed month (`candidatelifecycle.go:79-100`, `approvalnormalized.go:324`).
  - The M-2, M-1 and M files carry a `Tax` row without pricing quantity or SKU (HYB-489 design, Charge categories). Capture refuses a row whose quantity is not a value or whose class is unmapped (`approvalnormalized.go:388`, `:393`).
- **U02.** U02 reads `GET /api/v1/closing/cycles[/{id}]` and has no close actions. The 1,200-target browser generator is deleted.
- **U02 read-contract gaps (screen review, 2026-12-12).** Items carry no due date of their own: the cycle read gives each stage `progress.current_due` and the counts `open_past_due` and `held_past_due`, but no per-item due or postponement. Every customer of a stage shares that due date, so U02 shows "Past due since {stage due}" on an open (or held) item exactly when the stage's matching past-due count is above zero; a per-item postponement would need an item-level due in the read. The cycle list read has no stage progress, so the month list cannot show "Done n of total" or a past-due count per month without one detail read per month; it does not show them.

**S9.3 addendum (2026-12-13, HYB-535).** The R01 design is [s9-3-design.md](s9-3-design.md); its section 10 records every decision.
- **Owner decisions (OWNER-1 to OWNER-4).** Closed months count exactly the candidates the close record approved (Final); open and close-pending months count the live current candidates (Provisional); the two are never summed. Margin stays in the rating currency and cost is never converted. Internal chargeback has no margin and no uncharged remainder. The FX difference is shown as "Converted at quoted rate + Spread + FX fee = Billed total", with line rounding beside it as included.
- **Root decisions (ROOT-1 to ROOT-9, ROOT-R1 to ROOT-R6).** The allowed files are widened to the I01 set plus the glossary and this addendum. The read uses `closingReadRights`. R01 has in-screen tabs By month, By customer and By provider, and every legacy key lands on By month. The range is at most 12 months, six by default. A closed month with any missing candidate is wholly unavailable. Cost pools stay out (residual). `kind` and the resale rule come from the candidate's recorded billing-profile path and policy path.
- **Allowed files.** Besides the S9.3 list, HYB-535 changes `live-screens.ts`, `ScreenBody.tsx`, `interim-panels.ts` and its test, `purposes.ts`, `docs/ui/screens/R01/README.md`, the product glossary and the console `package.json` test list.
