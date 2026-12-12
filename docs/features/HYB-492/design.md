---
type: Design
title: HYB-492 billing-centred console design and step plan
description: Redesigns the console around the monthly settlement chain (cost, charge, approval, invoice, correction) for the MSP billing operator, maps all 50 existing screens to a billing-centred navigation with customer-type modes, specifies the bill-run month page, settlement home, customer hub, charge explanation and approval inbox, and plans the backend wiring and the dependency-ordered steps that connect every screen.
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
  - resource: ../../../modules/closing/types.go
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
  - `modules/closing` (1,346 non-test lines), `allocation` (385), `costpool` (2,828) and `sharedpool` (2,595);
  - `corrections` (811), `cases` (1,180), `balances` (1,484) and `adjustments` (1,137);
  - `delivery` (836), `exports` (959), `erpadapters` (804) and `recognition` (1,448);
  - `customerusage` (607) and `disclosure` (1,388).

  The count comes from `grep -rl "hybrid_billing/modules/<m>\"" apps/api | grep -v _test`, run on 2026-12-11 at `21cb752d`. `issuance` (20 importing files), `receivables` (12), `claims` (9), `approvals` (32), `rating` (20), `pricingpolicy` (20), `fx` (14) and `erpledger` (15) are imported. This agrees with `planning-alignment.md:62`.
- **Charges reach one account per customer.** Only 4 of the 9 demo accounts are charged (`report.md:62`). The cause is that the engine allows one live run link per pricing scope and period (`modules/pricingpolicy/binding.go:148-150`). The scope is workspace, customer, entity, contract and billing profile (`modules/pricingpolicy/types.go:36`), as `docs/features/HYB-489/design.md:113` records.
- **Navigation defects.** The menu shows "Billing inquiries" as a second entry for the same B11 route (`apps/console/src/app/ServiceNavigation.tsx:63-65`, `:108-111`; `report.md:94`). B10 and B11 call `/api/claim-history` and `/api/credit-case-review`, which no server route serves. The only matching server route is `GET /api/approval-review` (`apps/api/server/boundary.go:21`); the claims reads live under `/api/v1/claims/*` (`apps/api/server/claimsreads.go:405-407`). HYB-491 records B10 and B11 as returning 404 (`planning-alignment.md:38`).

## 1.2 Owner decisions this design follows

| # | Date | Decision (faithful English rendering) | Permits | Does not permit | Record |
|---|---|---|---|---|---|
| OD-1 | 2026-12-11 | The MSP billing operator is the primary persona. Enterprise and corporate-group customers stay in scope. The navigation flow varies by customer type, as an installation or workspace mode (MSP resale, enterprise chargeback, group), but the essence is the same monthly settlement chain: cost → charge → approval → invoice → correction. | Mode-dependent labels, entry points and ordering over shared objects | Different amounts, rules or authority per mode | HYB-492 brief; answers `report.md:123` |
| OD-2 | 2026-12-11 | The console is billing-centred. | Restructuring the navigation around billing objects | Changing screen IDs or routes without need | HYB-492 brief; answers `report.md:124` |
| OD-3 | 2026-12-11 | Every screen gets built and connected. Hiding unconnected screens is not the end state. A temporary "not yet in this build" state is allowed only while a later step is pending. | One shared interim state per screen, naming its step | Leaving any screen permanently unconnected or hidden | HYB-492 brief; answers `report.md:125` and supersedes the hide proposal in `planning-alignment.md:97` |
| OD-4 | 2026-12-06 | Permissions are RBAC plus audit plus an optional approval policy. Four-eyes applies only to money actions (invoice finalization, pricing, markup and discount changes, post-finalization adjustments, FX approvals) and to access that crosses a tenant boundary. | Single-administrator grants with audit; four-eyes on money | Mandatory four-eyes for non-money actions | memory record `permission-model-simplified.md`; `planning-alignment.md:41` |
| OD-5 | 2026-12-08 | The console follows the AWS/Azure enterprise console visual direction. | The current `docs/design-system.md` system | Decorative coloured borders or accent strips (AGENTS.md MUST rules stay) | `docs/design-system.md:13` |
| OD-6 | 2026-12-10 | Real provider names may label synthetic demo data. | AWS, Microsoft Azure, Google Cloud and VMware vSphere as labels | Real accounts, real prices or customer data | `docs/features/HYB-489/design.md:41`, `:48` |
| OD-7 | 2026-12-06 | First goal: FOCUS ingestion → customer onboarding → pricing and calculation → candidate review and approval → pre-issuance invoice, completed on screens; real account connection afterwards. ERP, payment and real issuance are outside that first goal. | Ordering ERP after the in-product chain | Real ERP, payment or issuance | memory record `cloud-onboarding-priority.md`; `planning-alignment.md:17` |

None of these decisions grants deployment, payment, message, merge, real-account or customer-data permission (`AGENTS.md`, "Current stage").

## 1.3 Scope of HYB-492

- **In scope.** The IA, the customer-type modes, the five core screens, the wiring of the listed modules, demo coherence, and connecting all 50 screens through later steps of this ticket.
- **Out of scope.** Real provider accounts, real ERP, tax or e-invoicing policy, payment collection, the AI usage sources (W-10/W-11, deferred on 2026-12-03, memory record `build-out-order.md`), and the production installer.
  - Where a screen needs one of these to be fully meaningful, it is built against synthetic adapters and says so (section 4.7).

# 2. Billing-centred information architecture

## 2.1 Principles (Proposal)

1. **Billing nouns form the top navigation:** Home, Billing, Customers, Pricing, Costs, Data collection, Reports and Administration. This is HYB-490 change 8 (`report.md:112`) and scorecard pattern 2 (`report.md:72`).
2. **Period and customer form the backbone.** Every billing screen opens in a period scope and accepts a customer scope. Both carry across the screens in the same scope token that U01 already requires (`U01/spec.md:31`).
3. **Stable identifiers.** Screen IDs, routes and tab keys stay. Display labels change through `navigationLabels` and the glossary (`.agents/rules/product-terminology.md`, "Keep canonical screen IDs, routes …"). There is one new screen ID, O04 Customers, because no existing screen is a customer hub (`planning-alignment.md:90`).
4. **One entry per route.** No route appears twice in the navigation. A tab is a deep link from a context, not a second menu entry.
5. **Contextual children follow the job.** A screen's contextual parent is the screen from which its job starts, not the pipeline stage that produced its data.

## 2.2 Top-level navigation (Proposal; MSP-mode labels)

The table lists the order shown in MSP mode. Section 3 gives the other modes.

| # | Section key | Label (EN) | Entries in order (screen ID, label) | Contextual children (reached from the parent, not listed) |
|---|---|---|---|---|
| 1 | `home` (direct) | Home | U01 Settlement home | U04 Items needing attention |
| 2 | `billing` | Billing | B08 Bill runs; B09 Approvals; I01 Invoices; B11 Credits and inquiries; I02 ERP and file handoff | U02 Closing calendar and S06 Reconciliation under B08; B10 Billing application history under I01; I03 File handoff and I04 Delivery packages under I02 |
| 3 | `customers` | Customers | O04 Customers; O03 Contracts; O01 Organization structure | O02 Organization changes under O01 |
| 4 | `pricing` | Pricing | B04 Pricing rules; B05 Exchange rates and rounding | — |
| 5 | `costs` | Costs | S04 Cost explorer; B01 Infrastructure cost pools; B03 Allocation; B06 Commitments; B07 Marketplace | B02 Metering and asset history under B01 |
| 6 | `data` | Data collection | S01 Connections; S03 Received inputs | S02 Onboarding under S01; S05 Evidence under S03 |
| 7 | `reports` (direct) | Reports | R01 Reports | R02 History and audit |
| 8 | `administration` | Administration | M01 Users and access; P02 Integrations; P01 Installation and operations | M02, M03 and M04 under M01; P03 to P07 under P01 |

**Outside the side navigation (Fact for the current list, Proposal for the placement).** These are already outside it (`apps/console/src/app/service-ia.ts:64-74`):
- the sign-in entry, L01, L02 and L03 (pre-sign-in);
- M05, in the account menu;
- U03 My work and A01 Assistant, which the proposal puts in the header as a work indicator and an assistant button;
- C01 to C03, which serve the customer-portal audience (`apps/console/src/app/remaining-screens.ts:37`).

**Why B08, not U02, is the bill run (Proposal).**
- B08 already owns `/billing-runs` and the Charges tab where real charge candidates live (`report.md:52`; `docs/features/HYB-481/demo-walkthrough.md`, rows 3f, 4a and 5a).
- U02 is a deadline and completion calendar (`docs/ui/screens/U02/spec.md:4`). It becomes the bill run's schedule view.

## 2.3 Mapping of all 50 screens

The 49 entries come from `apps/console/src/modules/*/screens.json` at `21cb752d`, plus the sign-in entry that HYB-490 counts as SIGNIN (`report.md:45`). The current section and parent come from `service-ia.ts:8-74`.

- **Now** gives the HYB-490 verdict (`report.md:43-49`).
- **Connects in** names the step in section 6 that makes the screen live with real or demo data.
- Routes do not change unless the Route column says so.
- Labels are MSP-mode English. Korean and Arabic labels follow the glossary process (section 2.6).

| ID | Route | Current place | New section › entry or parent | New label (EN) | Now | Connects in |
|---|---|---|---|---|---|---|
| SIGNIN | entry-login | pre-sign-in | outside | Sign in | Meaningful | already live |
| L01 | /login | outside | outside | Sign in | Empty or not connected | S10.4 |
| L02 | /activate | outside | outside | Accept invitation | Empty or not connected | S10.4 |
| L03 | /recover | outside | outside | Account recovery | Empty or not connected | S10.4 |
| U01 | /home | Overview (direct) | Home (direct) | Settlement home | Meaningful as a cost view only | S3.2 |
| U04 | /billing-findings | under U01 | Home › under U01 | Items needing attention | Empty | S10.2 |
| U03 | /tasks | outside | header | My work | Empty | S10.2 |
| U02 | /closing | Settlement | Billing › under B08 | Closing calendar | Cosmetic, 1,200 placeholders | S2.4 |
| B08 | /billing-runs | Settlement | Billing › entry 1 | Bill runs | Cosmetic, runs tab not connected | S2.3 |
| S06 | /reconciliation | Settlement | Billing › under B08 | Reconciliation | Meaningful, separate fixture | S10.3 |
| B09 | /approvals | Settlement | Billing › entry 2 | Approvals | Cosmetic, 33 counted against 4 pending | S4.3 |
| I01 | /invoices | Billing | Billing › entry 3 | Invoices | Empty | S7.1 |
| B10 | /claims | under B08 | Billing › under I01 | Billing application history | Empty, 404 | S7.4 |
| B11 | /credits-cases | Billing (two entries) | Billing › entry 4 (one entry) | Credits and inquiries | Empty, 404 | S7.3 |
| I02 | /submissions | Settlement | Billing › entry 5 | ERP and file handoff | Empty | S8.2 |
| I03 | /handoffs | under I02 | Billing › under I02 | File handoff | Empty | S8.1 |
| I04 | /exports | under I01 | Billing › under I02 | Delivery packages | Empty | S8.1 |
| O04 | /customers (new) | — | Customers › entry 1 | Customers | new | S5.2 |
| O03 | /contracts | Organizations and contracts | Customers › entry 2 | Contracts | Meaningful | already live; S4.5 adds contract start |
| O01 | /organizations | Organizations and contracts | Customers › entry 3 | Organization structure | Meaningful | already live; S10.1 shows the 9 demo accounts |
| O02 | /organization-changes | under O01 | Customers › under O01 | Organization changes | Cosmetic | already live |
| B04 | /rates | Organizations and contracts | Pricing › entry 1 | Pricing rules | Meaningful | S4.1 removes the administrator 403 |
| B05 | /exchange-rates | Organizations and contracts | Pricing › entry 2 | Exchange rates and rounding | Cosmetic | S6.4 |
| S04 | /source-data | Costs | Costs › entry 1 | Cost explorer | Cosmetic, text collisions | S3.3, which moves the U01 chart here |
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
| P07 | /licenses | under P01 | Administration › under P01 | Licences | Empty | S10.4 |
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
| B02 | S04 (`:55`) | B01 | B02 is on-premises metering that feeds infrastructure cost pools (binding register B02 rows, `docs/ui/screen-binding-register.md`, HB-22 section). |
| B06, B07 | S04 (`:55`) | top entries under Costs | Commitment benefits and marketplace transactions are cost views in their own right. They stop being hidden children once connected. |
| S05 | S04, and filtered out of the navigation (`:95`, `:161`) | S03 | Evidence documents attach to received inputs. The filter that hides S05 is removed. |
| U02 | Settlement section entry (`:23`) | B08 | U02 becomes the bill run's deadline calendar. |
| S06 | Settlement section entry (`:23`) | B08 | Reconciliation differences are bill-run blockers. |
| I02 | Settlement section entry (`:23`) | Billing entry 5 | I02 is the handoff step after invoices. |
| U03 | outside | header | It is personal work, not a billing object. |

`relatedScreens` special-cases I01 to add I03 (`service-ia.ts:94`). That special case is removed, because I03 is now reached through I02.

## 2.5 Duplicate and inconsistent route fixes (Proposal)

1. **B11 has two menu entries.** `ServiceNavigation.tsx:108-111` renders B11 twice, once with `view=balances` and once with `view=cases` under the label "Billing inquiries" (`:63-65`). `aria-current` then needs a B11 special case (`:50-51`).
   - **Fix:** one entry, "Credits and inquiries". Inquiries are reached from the B11 tab, the customer hub's Inquiries tab (section 4.3) and the settlement home's actions list (section 4.2).
   - The `view=cases` deep link keeps working.
2. **Menu labels differ from page titles** (`report.md:93`). For example, B08's menu says "Billing runs" while its page title says "청구 실행·전후 비교".
   - **Fix:** the menu label and the page `<h1>` come from one label source per screen and mode. A unit test asserts they are equal for every screen.
3. **B10 and B11 call endpoints that do not exist** (section 1.1).
   - **Fix:** B10 reads `/api/v1/claims/*` (S7.4). B11 reads the new balances and cases routes (S7.3).
   - Until then, both show the "not yet in this build" state (section 4.7), never a 404 panel.
4. **Two onboarding flows** (`report.md:65`).
   - **Fix:** S01 "Connect a cloud" is the one entry. S02 becomes the onboarding wizard opened from a connection and adds the on-premises source type (S10.1). The mock path is removed.
5. **Legacy deep links.** `#/billing-runs?view=charges&request=<id>` (`demo-walkthrough.md`, row 5a) and `#/approvals?view=pending&approval-q=<id>` (row 4b) keep resolving.
   - B08 redirects a `request` or candidate link to the owning month and customer (section 4.1).
6. **The query key `mode` is already taken.** It selects the synthetic or review presentation (`apps/console/src/app/App.tsx:107`; `apps/console/src/app/service-navigation.ts:7`).
   - The customer-type mode therefore never uses a URL parameter (section 3.1).

## 2.6 Implementation shape (Proposal, for S2.5 and S5.3)

- `service-ia.ts` keeps one data structure. Each section has `{key, screens, direct}` and each entry has its label set per mode: `label: Record<OperatingProfile, Tr>`, where `Tr` is the existing KO/EN/AR tuple (`service-ia.ts:1`).
- Section order is a per-mode list of section keys. No component branches on the mode.
- `ServiceNavigation.tsx` loses the B11 special cases (`:50-51`, `:63-65`, `:108-111`).
- **Terminology.** Every new or changed label gets a product-glossary entry with KO/EN/AR, definition and forbidden implications before implementation (`.agents/rules/product-terminology.md`). A separate read-only TW review runs per screen step. KO and AR stay AI drafts until native-language review (`docs/ui/design-system/terminology.md`, rule 7).

# 3. Customer-type navigation modes

## 3.1 Where the mode comes from (Fact plus Proposal)

- **Fact.** The workspace already carries an operating profile: `msp`, `single_enterprise` or `group` (`modules/organizations/types.go:14-19`, `:54-58`).
  - The organizations read returns it as `workspace.profile` (`apps/api/server/organizations.go:94`, `:226`).
  - The sample seed sets `msp` (`apps/api/server/orgseed.go:34`).
  - Parties are `legal_entity` or `internal_unit`; issuance paths are `external_invoice` or `internal_chargeback`; transaction paths are `direct` or `resale` (`modules/organizations/types.go:29-46`).
- **Fact.** The planning already treats profile as presentation: "MSP, standalone-enterprise and group-company profiles alter the default view, never authority" (`docs/ui/screens/U01/spec.md:29`).
  - Changing the profile is an activation-draft action that "never creates an MSP or legal entity" (`docs/ui/screens/S02/spec.md:74`).
- **Proposal.** The console reads the mode from the session's workspace profile, which the server returns on the session read (S5.1).
  - It is never read from the URL, browser storage or the language setting.
  - A missing or unrecognised profile renders the MSP layout with a banner: "Operating profile not set. Labels follow the MSP layout; amounts are unaffected." It never guesses another mode.
  - Changing the profile stays where it is specified (S02 activation draft) and is audited. Under OD-4, it is not a money action and needs no second person.

## 3.2 What changes by mode (Proposal)

| Element | MSP resale (`msp`) | Enterprise chargeback (`single_enterprise`) | Corporate group (`group`) |
|---|---|---|---|
| Customers section label | Customers | Departments | Group companies |
| O04 lists | External customers: legal entities that buy from the workspace's selling entity | Internal units (`internal_unit`) that receive chargeback | Group legal entities with their parent, plus internal units |
| B08 label | Bill runs | Chargeback runs | Settlement runs |
| I01 label | Invoices | Chargeback statements | Invoices and internal statements |
| Home cards | Cost, Charge, Margin | Cost, Charged back, Not yet charged back | Cost and Charge per legal entity, Intercompany (status only) |
| Pricing section | B04 Pricing rules, B05 | B03 Allocation rules first, then B04 Rates, then B05 | B04, B05 |
| Costs section | B03 Allocation is in Costs | B03 moves to Pricing | B03 is in Costs |
| Section order | Home, Billing, Customers, Pricing, Costs, Data, Reports, Admin | Home, Costs, Billing, Departments, Pricing, Data, Reports, Admin | Home, Billing, Group companies, Pricing, Costs, Data, Reports, Admin |
| Customers order | O04, O03, O01 | O04, O01, O03 | O01, O04, O03, because the hierarchy comes first |
| Portal (C01 to C03) | Customer portal | Department view | Group company portal |

Notes on the table:
- **Group intercompany.** "Intercompany (status only)" is shown because settlement between legal entities without an invoice is undecided in the engine (`modules/organizations/types.go:10`, `ErrIntercompanyUndecided`). It is an owner-only item (section 7.2).
- **Same objects.** All modes use the same objects, routes, screen IDs, commands and the same settlement chain (OD-1). Only labels, entry order, section order and default home cards change.

## 3.3 What never changes with the mode or the language

- **Amounts and rules.** Amounts, rates, rounding, FX and tax treatment, approval rules, four-eyes, permissions and tenant scope. The mode is presentation only (`U01/spec.md:29`).
- **Jurisdiction, currency, legal entity and document type.** The issuance path comes from the billing profile (`modules/organizations/types.go:33-37`), not from the mode label.
  - An MSP workspace that also does internal chargeback shows "Chargeback statement" for those documents, because the document's issuance path, not the mode, decides the noun.
- **Language.** Selecting English, Korean or Arabic never changes the mode, currency, entity, tax profile or business meaning (`AGENTS.md`, "Core rules"; `docs/ui/design-system/terminology.md`, rule 8).
- **Margin.** Margin is shown only where a selling price exists (resale). In chargeback the third figure is the uncharged remainder, never a "margin" relabelled.

## 3.4 Edge cases (Proposal)

- **Profile changes mid-period.** Labels switch on the next read. Closed and approved bill runs keep their recorded document types; nothing is recomputed.
- **Mixed workspaces.** In an MSP workspace with internal units, O04 shows a "Type" column (External customer or Internal unit) instead of switching modes.
- **Unknown profile.** Falls back to MSP labels with the banner from section 3.1. A test asserts that amounts and actions are identical across the three modes for the same data.

# 4. Core screens

## 4.0 Shared information design (Proposal)

- **Money.**
  - Money shows at currency precision with the currency code. Exact source precision is available on request ("Show exact"), never six-decimal KPIs (`report.md:89`, `:119`).
  - Cost, charge and margin are three named figures, never summed across currencies (`U01/spec.md:64-66`).
  - Each figure states its basis, for example "Cost (billed cost)" against "Cost (effective cost)" (glossary `docs/ui/terminology/product-glossary.md:26`; `.agents/rules/product-terminology.md`, financial meanings).
- **Names before IDs.** Customer and account names lead the row. Hash IDs move into a detail "Evidence" disclosure (`report.md:88`).
- **States in words.** States use words and weight, never colour alone. There are no accent strips (`.agents/rules/usability.md`; `.agents/rules/service-screen-style.md`).
- **Unknown is not zero.** Missing data reads "Not received" or "Not calculated", never 0 (`.agents/rules/usability.md`, rule 3).
- **Rights first.** What the viewer can do is stated once under the title. Every blocked action says why, beside the action (`.agents/rules/usability.md`, rules 1-2).
- **Layout.** Full viewport width, AWS/Azure console density, list-detail layout (OD-5).
- **External references.** These are re-used from the HYB-490 research and HYB-491 sources. Before each screen step, the ui-designer role records which pattern it adopts or rejects (`.agents/rules/service-screen-style.md`).

| Pattern | Source | Adopted for |
|---|---|---|
| Invoice states Awaiting approval → Approved and sent, per calendar month | Vantage MSP invoicing, https://docs.vantage.sh/msp_invoicing (`competitors.md:51`, `:157`) | Bill-run states, approval |
| Bill states Pending → Approved → Locked; recalculation reopens to Pending | m3ter, https://docs.m3ter.com/guides/billing-and-usage-data/running-viewing-and-managing-bills/approving-and-locking-bills-managing-bill-lifecycle (`competitors.md:56`, `:170`) | Bill-run lock and reopen rules |
| Bill run, draft → post | Zuora, https://docs.zuora.com/en/zuora-billing/bill-your-customer/collect-payments/billing-and-payments-workflow (`competitors.md:54`, `:167`) | One run per period |
| Grace period for draft review | Lago, https://docs.getlago.com/guide/invoicing/invoicing-settings/grace-period (`competitors.md:57`, `:171`) | "Late usage" blocker and closing deadline |
| Draft → finalized; credit notes | Stripe, https://docs.stripe.com/billing/invoices/workflow (`competitors.md:55`, `:168`) | Corrections after approval |
| Pricing plans and rules, pro forma margin per billing group | AWS Billing Conductor, https://docs.aws.amazon.com/billingconductor/latest/userguide/what-is-billingconductor.html (`competitors.md:26`, `:141`) | Cost, charge and margin; applied rule |
| Repricing configured per customer | Google Channel Services, https://docs.cloud.google.com/channel/docs/rebilling/manage-repricing-configurations (`competitors.md:28`, `:150`) | Pricing on the customer hub |
| Fixed price-book order | CloudHealth partner-generated billing, https://knowledge.broadcom.com/external/article/282954/partner-generated-billing-pgb-order-of-o.html (`competitors.md:86`, `:156`) | Pricing layer order on the charge |

## 4.1 Bill-run month page (B08, `/billing-runs`)

**Job.** The billing operator closes a month: sees which customers are ready, what blocks the others, and moves the month to approval and close. This is HYB-490 change 1 (`report.md:98-101`) and scorecard patterns 3, 5, 6 and 7.

**List view `#/billing-runs`** (tab key `runs`, kept):
- One row per month, newest first. Columns: Period, Status, Customers ready / in scope, Cost, Charge, Margin, Approvals pending, Close deadline.
- Counts follow `.agents/rules/usability.md`: "{n} shown; more may exist".
- An action "Open next month's run" appears for a user with the closing-operator right. Otherwise the sentence says who can open it.

**Month view `#/billing-runs/<YYYY-MM>`** (route object ID; the route base is unchanged):

1. **Header.** Period, workspace, currency set, the as-of time of the read, and the status flow as a stepper with the current step in bold text: **Open → Calculated → In review → Approved → Closed**.
   - The rights line follows, for example: "You can calculate and request approval. Approving needs a second person (four-eyes on money)."
2. **Summary figures.** Cost, Charge and Margin per currency, each with its basis. Then: Customers ready / in scope, Accounts charged / with data / attributed, and Blockers.
3. **Customer table.** One row per customer (or department or group company, by mode). Columns:

| Column | Meaning | Source (section 5) |
|---|---|---|
| Customer | Name, then type in mixed workspaces | organizations parties |
| Contract | Contract name and revision | contracts |
| Accounts | "charged / with data / attributed", for example 1 / 2 / 2 | organizations attribution, normalization counted runs, pricing links |
| Cost | Source cost of charged lines, basis stated | charge candidate lines |
| Charge | Rated total | charge candidate `rating_total` |
| Margin | Charge minus cost in the same currency; "—" with a reason otherwise | derived, display only |
| Change vs last month | Charge difference and percentage | previous month's run |
| Status | Customer step: Not calculated, Calculated, In review, Approved, Invoiced | closing items plus approvals |
| Blockers | Words, for example "Azure account has data but no charge", "Input review not confirmed", "Late usage after close deadline" | derived |
| Approval | Pending since, requester, approver once approved | approvals |

4. **Row action and detail.** Selecting a row opens the charge explanation for that customer and month (section 4.4) in a detail panel. "Open in full page" goes to `#/billing-runs/<YYYY-MM>/<customer>`.
5. **Month actions,** each with its own right and refusal text:
   - "Calculate missing charges" runs capture for ready customers. It is a job, and the results stay visible.
   - "Request approval for calculated customers" is a bulk request.
   - "Close month" is enabled only when every in-scope customer is Approved, Waived or Held with a reason.
   - "Reopen" is refused after Closed. The refusal text points to "Correct with a credit or reissue" (B11 and I01).
6. **Tabs kept for the month.** These are deep links only: `inputs`, `trace`, `comparison`, `validation`, `recognition` and `charges`. They are scoped to the month and show the existing panels until their content folds into the customer detail.
   - `charges&request=<id>` redirects to the owning customer row (section 2.5 item 5).

**Status rules (Proposal; financial review).**

| Run status | Condition over in-scope customers |
|---|---|
| Open | A closing cycle exists for the period. At least one customer is not yet calculated. |
| Calculated | Every customer has a current captured charge, or is waived or held with a reason. No approval has been requested. |
| In review | At least one approval request is pending. |
| Approved | Every customer is approved, waived or held with a reason. |
| Closed | Close recorded. From here only credits and reissue change money. A late source revision raises a blocker on the next run and a correction proposal; it never edits the closed run. This is the m3ter and Stripe pattern, not reopening. |

A customer's status is computed per row. The run status is the least advanced row status, and the counts per status are always shown, so a single held customer is visible.

**Refusals and states.**
- A period with no cycle shows "No bill run for this month yet", with the open action or the reason it is unavailable.
- Rows the viewer may not see are not counted (`U01/spec.md:68`).
- Data that arrives after Calculated marks the row "Changed after calculation" and blocks approval of the old candidate. This follows "Mapping change invalidates affected unissued candidate/result review" (`docs/architecture/data-ownership/monthly-settlement-schema.md`, the `SourceServiceMappingRevision` row).

## 4.2 Settlement home (U01, `/home`)

**Job.** See this period's money and what needs action. This is the U01 specification (`U01/spec.md:17`, `:29-31`) rebuilt as HYB-490 change 2 (`report.md:102`) and scorecard pattern 1.

**Layout, desktop:**

1. **Scope bar.** Workspace, period (defaults to the open bill run's month), currency and as-of time (`U01/spec.md:44`).
2. **Money row.** Cost, Charge and Margin for the period, per currency (mode labels in section 3.2), each with its basis and month-over-month change. "Not calculated" counts appear beside them, never a zero.
3. **Bill-run strip.** The stepper for the current month with "customers ready / in scope", plus the previous month's status. A link opens B08 for that month.
4. **Actions needed.** A ranked list with counts and deep links. Each item states who can act.

| Action item | Deep link |
|---|---|
| "{n} approvals waiting for you" | B09, filtered to pending and assigned |
| "{n} accounts with data but no charge" | B08 month, Blockers filter |
| "{n} customers not calculated" | B08 month |
| "{n} input reviews to confirm" | S06 |
| "{n} inquiries open" | B11, `view=cases` |
| "{n} invoices not issued after approval" | I01 |
| "Close deadline in {d} days" | U02 |
| "Data not received for {n} accounts" | S03, completeness tab |

5. **Due dates and overdue.** The existing `payment-terms` tab, kept, reading receivables. "Unknown" stays separate (`U01/spec.md:176-180`).
6. **Recent changes.** The existing `changes` tab.

- **Mobile.** Actions first, then the money row, then the strip (`U01/spec.md:31`).
- **Moved away.** The cost trend, organization breakdown and FOCUS chart move to S04's new first tab `overview` ("Cost explorer"). This is HYB-490 change 2, "The cost explorer moves under Costs".
- **Kept.** The U01 tab keys `settlement`, `tasks`, `changes` and `payment-terms` stay.

## 4.3 Customer hub (O04, `/customers`, new)

**Job.** Answer "everything about customer X" in one place: an account question, a charge question or an inquiry. This is HYB-490 change 3 (`report.md:103`), scorecard pattern 9, and Google's per-customer repricing (section 4.0).

- **List `#/customers`.** Name, type, contract, accounts (charged / with data / attributed), this month's charge, change, status in the open run, open inquiries and the next action.
  - Server search and paging; names first.
- **Detail `#/customers/<id>`.** Header: name, legal entity, billing profile (issuer → buyer → payer), currency and contract. Tabs:

| Tab key | Content | Source |
|---|---|---|
| `summary` | This month's cost, charge and margin with change; run status; actions for this customer | bill-run read |
| `accounts` | Provider, account name and ID, attribution interval, data received per month, charged yes or no with reason | organizations attribution, normalization runs, pricing links |
| `contract` | Contract terms, start, billing profile, payment terms | contracts |
| `pricing` | Applied pricing rule and layer order (section 4.4); history of revisions | pricingpolicy |
| `charges` | One row per month: cost, charge, margin, status, link to the charge explanation | bill-run read |
| `approvals` | Requests for this customer | approvals |
| `invoices` | Documents and corrections | issuance, corrections |
| `inquiries` | Cases and credits | cases, balances |

- **Customer setup.** The existing O01 `customer-setup` flow is reached from "Add customer" on the list. O01 stays the structure tree.

## 4.4 Charge explanation (B08 detail, `#/billing-runs/<YYYY-MM>/<customer>`)

**Job.** Explain any charged amount to the cent: an inquiry, an approval decision or an audit. This is HYB-490 changes 4 and 6 (`report.md:104`, `:110`) and scorecard patterns 10 and 11.

1. **Top.** Cost, Charge and Margin with basis and currency. Then the status, approval and as-of time.
2. **Pricing layer order.** A numbered list of the applied steps, read from the candidate trace `steps[]` with `name`, `basis`, `parameter` and `outcome` (`apps/api/server/candidateread.go:57-68`). For example:
   1. Base: source cost, billed cost, by service class.
   2. Markup 8% (rule `demo-retail-policy`, revision 1).
   3. FX: none, USD to USD (or the snapshot ID and rate).
   4. Rounding: 0.01, half-even.

   It shows the rule name and revision with a link to B04. A held rule is stated (`has_held_rule`, `candidateread.go:28`).
3. **Lines table.** Columns: Account, Service, SKU, Quantity, Unit cost, Cost, Rule and rate, Charge, Source.
   - Lines come from `candidateLine` (`candidateread.go:34-43`) joined with `candidateCharge` (`:45-50`) by line ID on the server, not by hash in the browser.
   - **Unit cost** is cost divided by quantity for display, with "Show exact".
   - **Source** links to the S04 row through `candidateOriginRow` (`:70-78`).
   - Excluded lines appear in a separate group with their reason (`candidateExclusion`, `:52-55`).
   - Large line sets page on the server; totals come from the server, not from the page (`U01/spec.md:143`).
4. **Accounts not charged.** Listed with the reason, for example "Not linked to the pricing scope for this month", and the action that fixes it if the viewer has the right.
5. **Evidence disclosure.** Input digest, result digest, binding, run and provenance (`candidateread.go:80-86`).

## 4.5 Approval inbox (B09, `/approvals`)

**Job.** Decide money requests quickly and with information. This is HYB-490 change 5 (`report.md:105-109`) and scorecard pattern 4.

- **Default view.** `pending` shows only actionable pending requests. Sample and fixture items are excluded from the default read (section 5.6). Rows:

| Column | Source |
|---|---|
| Customer | approval target `customer` (`apps/api/server/approvalrows.go:15-21`), resolved to a name |
| Period | target `period`. Today it reads "Not provided by source" (`report.md:53`); S4.2 fills it from the candidate. |
| Kind | Charge, Pricing rule, FX, Adjustment |
| Amount | `approvalAmount.candidate` with currency (`approvalrows.go:22-29`) |
| Change | Difference against the previous approved month for the same customer |
| Requested by / Prepared by | requester and author (`approvalrows.go:53-60`) |
| Waiting since | request time |
| Blockers | evidence blockers (`approvalrows.go:35-47`) |

- **Detail.** The charge explanation (section 4.4) inline, plus the four-eyes line: "Prepared by A, requested by B. You can approve" or "You cannot approve your own request".
- **Bulk approve.** Over selected rows, within four-eyes.
  - Rows the viewer authored or requested are excluded from the selection, with the reason shown. The confirmation lists customer, period and amount per row and the total per currency.
  - Each approval is a separate server decision with its own digest. Partial failures stay visible (`.agents/rules/usability.md`, live region).
- **Kept.** Tab keys `pending`, `decisions`, `delegation`, `history`, `drafts`, `recognition` and `results` stay.
  - `delegation` and `recognition` currently answer 501 (`apps/api/server/approvalread.go:108-110`). They show the interim state until S7 and S9.

## 4.6 Other rebuilt screens (summary; detailed per step)

- **U02 Closing calendar.** Reads closing cycles for real periods instead of the 1,200 generated targets (`apps/console/src/modules/operations/pages/core-index-close/model.ts:58-61`; `report.md:55`).
- **I01 Invoices.** Issuance drafts and issued documents per customer and month, with corrections.
- **B11 Credits and inquiries.** Balances, reservations, cases and adjustments.
- **S04 Cost explorer.** Gains the `overview` tab moved from U01.

## 4.7 The "not yet in this build" state (Proposal; OD-3)

A screen or tab whose data path is in a later step renders one shared panel:
- the title;
- "Not yet in this build. Connected in step {S-id}: {step title}.";
- what the screen will do, in one sentence;
- a link to the nearest live screen.

It never shows 403, 404, 501 or an empty table for this reason. A test lists every screen and tab that renders the panel, and the list must shrink to empty by S10.7. The panel is not used for permission refusals; those keep the shared refusal behaviour.

# 5. Backend wiring plan

## 5.1 Data sources per core screen (Fact for existing, Proposal for new)

| Screen | Existing reads and modules | Missing |
|---|---|---|
| B08 month page | charge candidates `GET /api/v1/charge-candidates[/{id}]` (`boundary.go:112-113`); preview `GET /api/v1/financial-charges/{id}/preview` (`:114`); approvals; normalization runs (`:26-28`); organizations and attribution (`/api/v1/organizations*`); FOCUS overview `/api/focus-overview` (`apps/api/server/readers.go:29`) | Closing cycle store and commands (module `closing`, not wired); a bill-run read model joining them per period and customer |
| U01 home | as B08, plus receivables (wired) | A settlement summary read; the actions-needed counts |
| O04 hub | organizations, contracts, pricing policies, approvals, claims | A customer read model; attribution per customer with data and charged flags |
| Charge explanation | candidate detail, with lines, charges, traces and origins (`candidateread.go:16-86`) | A server-side join of lines and charges with unit cost; previous-month comparison |
| B09 inbox | `GET /api/approval-review` (`boundary.go:21`; rows `approvalrows.go:53-60`) | Pending-only and sample-excluding filter; customer name and period from the candidate; change against the previous month; bulk decision command |

## 5.2 New read models and commands (Proposal)

All reads take the workspace from the session only, never from the client (`.agents/rules/tenant-security.md`). Another workspace's object and a missing object both answer `not_found`.

| Name | Kind | Shape (summary) | Step |
|---|---|---|---|
| `GET /api/v1/bill-runs` | read | Periods with status, counts, and per-currency cost, charge and margin; bounded pages | S2.2 |
| `GET /api/v1/bill-runs/{period}` | read | Run header, stepper, per-customer rows (section 4.1 columns), blockers, viewer rights | S2.2 |
| `GET /api/v1/bill-runs/{period}/customers/{id}` | read | Charge explanation: figures, steps, joined lines (paged), unlinked accounts, evidence | S4.4 |
| `closing.calendar_propose`, `closing.calendar_approve` | commands | Wrap `Registry.ProposeCalendar` and `ApproveCalendar` (`modules/closing/registry.go:201`, `:249`) | S2.1 |
| `closing.cycle_open`, `closing.targets_add` | commands | Wrap `OpenCycle` and `AddTargets` (`registry.go:330`, `:399`) | S2.1 |
| `closing.item_complete`, `item_hold`, `item_release`, `waiver_request`, `waiver_approve` | commands | Wrap `items.go:36`, `:145`, `:152`, `:156`, `:227` | S2.1 |
| `bill_run.close` | command | Completes the issue-stage items for approved customers; refused unless every row is Approved, Waived or Held | S2.1 |
| `GET /api/v1/closing/cycles[/{id}]` | read | Cycle, stages, progress (`ProgressView`, `modules/closing/types.go`) | S2.1 |
| `GET /api/v1/settlement/summary` | read | Home figures and actions-needed counts for a period | S3.1 |
| `GET /api/v1/customers[/{id}]` | read | Hub list and detail (section 4.3) | S5.1 |
| `GET /api/approval-review?status=pending&origin=live` | read change | New filters; rows gain customer name, period, previous approved amount | S4.2 |
| `financial_charge.approve_many` | command | Bulk approval as N independent decisions with per-row results; four-eyes per row | S4.3 |
| session read `workspace.profile` | read change | Adds the operating profile to `GET /api/v1/session` | S5.1 |

**Mapping closing stages to bill-run status (Proposal; financial review).**
- `modules/closing` defines the stages `collect`, `validate`, `approve`, `issue`, `deliver` and `settle` (`types.go:37-42`), and the item states `open`, `done`, `waived` and `held` (`:55-58`).
- The bill run uses one closing cycle per period, with one target per in-scope customer (contract plus billing profile).
- Completion evidence uses the module's `Evidence{Kind, Reference}`: `internal_approval` with the approval ID, `erp_posting` or `file_receipt` (`types.go:48-50`).

| Run status | Closing facts |
|---|---|
| Open | Cycle exists; at least one `collect` or `validate` item open |
| Calculated | `validate` items done; complete when a current captured candidate exists |
| In review | Approval request pending for an `approve` item |
| Approved | Every `approve` item done, waived or held |
| Closed | Every `issue` item done, waived or held, by `bill_run.close` or by issuance |

`deliver` and `settle` are tracked as post-close tasks on I01 and U01's payment-terms view, not as bill-run statuses.

## 5.3 Module wiring (Proposal)

Pattern: follow the existing hosts that wrap a module registry with a journal, commands in the command catalogue and session-bound reads. Examples are `claims *claimsHost`, `pricing *pricingHost` and `contracts *contractStore` (`apps/api/server/server.go:156-165`), and the `orgJournal` and `contractJournal` journals. Every wired module gets:
1. a journal for durability and replay;
2. commands registered in the catalogue under `POST /api/v1/commands/{command}` (`boundary.go:56`);
3. reads registered in `Handler()`;
4. OpenAPI entries (`apps/api/server/openapi.go`);
5. the session-actor and gate check.

`costpool` and `sharedpool` already define `Op`, `DecodeOp` and `Restore` for journaling (`modules/sharedpool/op.go`, `restore.go`; `modules/costpool/op.go`, `restore.go`).

| Module | Wired in | Screens | Notes |
|---|---|---|---|
| closing | S2.1 | B08, U02, U01 | The calendar approval refuses self-approval (`types.go:79`). See provisional decision P-6. |
| costpool, sharedpool, allocation | S6.1 | B01, B03, B02 | `allocation` is a pure calculator (`modules/allocation/allocation.go:90`, `residual.go:26`) used by sharedpool runs |
| fx (on charge) | S6.4 | B05, charge explanation | Today, FX capture with FOCUS v10 charges is refused (`demo-walkthrough.md`, row 3g) |
| issuance (already wired) | S7.1 | I01 | Drafts exist; `issuance_draft.list` answers 403 to the administrator (`planning-alignment.md:36`) |
| corrections, adjustments | S7.2 | I01 corrections, B11 adjustments | Post-approval change only by credit or reissue |
| balances, cases | S7.3 | B11, O04 inquiries, C03 | `cases` has a customer boundary (`modules/cases`, `TestCustomerBoundary`) |
| claims (already wired) | S7.4 | B10 | Console moves to `/api/v1/claims/*` |
| exports, delivery | S8.1 | I03, I04 | XLSX workbook (`modules/exports/xlsx.go`) |
| erpadapters, recognition | S8.2 | I02, B09 recognition | Synthetic ERP profile only |
| disclosure, customerusage | S9.1 | C01 to C03, I04 | Customer-facing projection keeps internal fields out (`modules/exports`, `TestCustomerPolicyLeaksNothingInternal`) |

## 5.4 Public-contract changes (Proposal)

- New reads: `bill-runs`, `closing/cycles`, `settlement/summary` and `customers`, plus the later module reads. New commands: `closing.*`, `bill_run.close` and `financial_charge.approve_many`, plus the later module commands. Additive fields: the approval rows and `workspace.profile` on the session.
- Every change is additive. Existing fields and routes keep their meaning, and each is added to `openapi.go` in the same step.
- The B10 and B11 console client changes (from unserved paths to `/api/v1/*`) are client-only.
- Each step with a public-contract change gets the public-contract review class (section 6).

## 5.5 Review needs (Proposal)

| Topic | Why | Steps | Review |
|---|---|---|---|
| Money derivation | Margin, change versus last month, unit cost and run totals are displayed derived amounts. They are not stored, but they inform approval. | S2.2, S3.1, S4.2, S4.4 | financial |
| Money behaviour | Charging all accounts per customer (multi-run scope), contract start, FX on charge, corrections, credits, bulk approval | S4.3, S4.5, S4.6, S6.4, S7.2, S7.3 | financial, independent design review before code (`.agents/rules/design-first.md`) |
| Tenant boundary | Every new read and command; the customer portal | all server steps; S9.1 especially | tenant |
| Permission | Administrator 403s on pricing setup and capture; calendar approval; bulk approval exclusions | S2.1, S4.1, S4.3 | security |
| Public contract | Section 5.4 | the steps listed there | public contract |
| Screens | Visual composition and copy | every console step | ui-designer and a separate TW review; the owner performs screen acceptance |

## 5.6 Demo data (Proposal)

- **Closing cycles.** The demo load opens an approved calendar and one closing cycle for each demo month M-2, M-1, M and M+1 (`docs/features/HYB-489/design.md:54`), with the 4 demo customers as targets.
  - M-2 and M-1 load as Closed, with approved and issued synthetic charges, so month-over-month change has a base. M loads as In review and M+1 as Open.
  - **Provisional (P-8).** History months are generated with the same commands, not written directly.
- **All 9 accounts charged.** Once multi-run capture exists (S4.6), each customer's charge covers all its attributed accounts. Until then, the month page shows the honest blocker "Account has data but no charge" for the 5 uncharged accounts (`docs/features/HYB-489/design.md:59-69`).
- **Fixtures separated.**
  - The server sample seed (`Config.Seed`, `SeedSample`, `apps/api/server/server.go:345`) contributes the 29 sample approvals, the 6 sample accounts and the S06 reconciliation sample (`server.go:97`).
  - The U02 screen generates 1,200 targets in the browser (`core-index-close/model.ts:58-61`).
  - **Proposal.** Records carry an origin (`sample` or `live`). Default reads return only `live`. A visible filter "Include sample records", labelled "Sample", shows the rest. The U02 generator is deleted when U02 reads cycles (S2.4).
- **Chrome.** The demo banner and the header data badge are corrected in S10.5 (`report.md:91-92`).
- **Accounts.** Accounts are assigned to the demo customers in O01, so the 9 real accounts appear (`report.md:65`).

# 6. Step plan

All steps use ticket HYB-492. Root holds the Linear claim and machine `macbook_pro` and creates one Linear sub-item per step. Each step is one branch and one PR. Branches are `feat/HYB-492-<n>-<short>` from `origin/main`.

Verification commands per step:
- server: `go test -count=1 ./modules/<m>/... ./apps/api/server/...`, and the full suite run alone, `go test -count=1 -timeout 40m ./apps/api/...` (`.agents/skills/planner/SKILL.md`, step 3);
- console: `npm --prefix apps/console test` and `npm --prefix apps/console run build`;
- screens: rendered EN, KO and AR at 1440 and 390 with `style-tokens.test.ts` and `contrast.test.ts` (`.agents/rules/design-system.md`);
- docs: `python3 -m unittest discover -s tests/docs_format -v` and `git diff --check`.

Review classes: none, financial, tenant, security, public contract. "Screen" adds ui-designer and TW review; the owner performs screen acceptance, and no step marks it done.

## Dependency graph

```
S1 design
 ├─ S2.1 closing wiring ── S2.2 bill-run read ──┬─ S2.3 B08 console ── S2.4 U02 + demo cycles
 │                                              ├─ S3.1 summary read ── S3.2 U01 console
 ├─ S2.5 navigation regroup + interim panel     │                     └─ S3.3 S04 overview tab (parallel with S3.2)
 │       (parallel with S2.1)                   ├─ S4.2 approvals read ── S4.3 bulk approve ── S4.4 charge explanation read ── S4.7 B09 + B08 detail console
 ├─ S4.1 admin grants (parallel with S2.1)      └─ S4.5 contract start ── S4.6 multi-account charge
 │
 └─ (after S4.6) S5.1 customer read ── S5.2 O04 console ── S5.3 mode-aware IA
      └─ S6.1 cost pool wiring ── S6.2 B01 ── S6.3 B03;  S6.4 FX on charge (parallel with S6.2)
           └─ S7.1 I01 ── S7.2 corrections ── S7.3 B11; S7.4 B10 (parallel)
                └─ S8.1 XLSX handoff ── S8.2 ERP synthetic
                     └─ S9.1 portal projection ── S9.2 C01-C03; S9.3 R01; S9.4 R02
                          └─ S10.1 to S10.6 remaining screens ── S10.7 persona walkthrough gate
```

**Parallel lanes** (at most four agents including root; one writer per file):
- **Lane A, server money chain:** S2.1, S2.2, S3.1, S4.2 to S4.6.
- **Lane B, console:** S2.5, then each screen step after its read merges.
- **Lane C:** S4.1 at first. From S5 onward, S6.1 may start once S2.2 is merged, because the cost-pool modules share no files with lane A.
- Sequential by nature: journaled types and shared contracts. The OpenAPI file `openapi.go` is edited by one lane at a time.

## Step S1: Design and step plan (this document)

- **Ticket:** HYB-492. **Branch:** `feat/HYB-492-design`.
- **Goal:** a reviewed IA, mode, screen and wiring design with this step plan.
- **Acceptance criteria:**
  - [ ] All 50 screens and the new O04 are mapped (section 2.3).
  - [ ] Every core screen has its sources and missing reads (section 5.1).
  - [ ] Provisional and owner-only decisions are listed (section 7).
- **Verification:** docs format test; `git diff --check`; front matter and sources resolve.
- **Review class:** financial, tenant, public contract (design), plus ui-designer and TW for sections 2 to 4. One independent read-only review round per `AGENTS.md`, "Minimize repeated reviews".
- **Dependencies:** OD-1 to OD-7. **Allowed files:** `docs/features/HYB-492/design.md`. **Size:** S.

## Step S2.1: Wire `modules/closing` into the API

- **Branch:** `feat/HYB-492-2-closing`.
- **Goal:** closing calendars, cycles, targets and items are durable and reachable through commands and reads, bound to the session workspace.
- **Acceptance criteria:**
  - [ ] The closing commands and reads in section 5.2 exist; refusals map to the module's refusal reasons (`modules/closing/types.go:76-92`).
  - [ ] A journal restores the same state after restart (replay test).
  - [ ] A cross-workspace ID answers `not_found`, the same as a missing one.
- **Verification:** focused `go test ./apps/api/server/ -run Closing`; full server suite alone.
- **Review class:** tenant, security (calendar approval, P-6), public contract.
- **Dependencies:** S1. **Allowed files:** new `apps/api/server/closing*.go` and tests; `server.go` (fields and init); `boundary.go` (routes); `openapi.go`; command catalogue registration.
- **Size:** L. Reason: new host plus journal plus commands. Split the reads into S2.1b if the PR exceeds 8 files.

## Step S2.2: Bill-run read model

- **Branch:** `feat/HYB-492-2-billrun-read`.
- **Goal:** `GET /api/v1/bill-runs` and `/{period}` return the section 4.1 rows from closing, candidates, approvals, normalization runs and attributions.
- **Acceptance criteria:**
  - [ ] Statuses follow section 5.2. Each row carries accounts charged / with data / attributed.
  - [ ] Cost, charge and margin are exact decimals per currency. Margin is absent with a reason when the currencies differ.
  - [ ] Bounded pages; server totals come from the same snapshot.
- **Verification:** table tests over the status rules; property test that margin = charge − cost per currency; tenant tests.
- **Review class:** financial (derived amounts and status rules), tenant, public contract.
- **Dependencies:** S2.1. **Allowed files:** new `apps/api/server/billrun*.go` and tests; `boundary.go`; `openapi.go`. **Size:** M.

## Step S2.3: B08 bill-run list and month page (console)

- **Branch:** `feat/HYB-492-2-b08`.
- **Goal:** B08 renders sections 4.1 items 1 to 6 from S2.2. The legacy tabs and deep links keep working.
- **Acceptance criteria:**
  - [ ] List and month views from live reads. No fixture rows.
  - [ ] The old `view=charges&request=` link lands on the owning month and customer.
  - [ ] Every unavailable action states its reason beside the action.
- **Verification:** console unit tests for the model and redirects; build; rendered EN, KO and AR at 1440 and 390.
- **Review class:** screen (ui-designer, TW). Uses the reads reviewed in S2.2.
- **Dependencies:** S2.2. **Allowed files:** `apps/console/src/modules/calculation/pages/billing-runs/**`, `apps/console/src/modules/calculation/screens.json`. **Size:** M.

## Step S2.4: U02 on closing cycles, and demo cycles

- **Branch:** `feat/HYB-492-2-u02-demo`.
- **Goal:** U02 reads cycles; the demo load creates the calendar and the cycles of section 5.6.
- **Acceptance criteria:**
  - [ ] The 1,200-target generator is removed (`core-index-close/model.ts:58-61`).
  - [ ] After a demo load, M-2 and M-1 are Closed, M is In review and M+1 is Open.
  - [ ] The demo dataset test pins the cycle counts.
- **Verification:** `go test ./apps/api/demoload/...`; console tests; rendered check.
- **Review class:** screen; financial (history months use real commands).
- **Dependencies:** S2.1, S2.2. **Allowed files:** `apps/api/demoload/*`; `apps/console/src/modules/operations/pages/core-index-close/**`. **Size:** M.

## Step S2.5: Navigation regroup and the interim panel

- **Branch:** `feat/HYB-492-2-nav`.
- **Goal:** sections 2.2, 2.4 and 2.5 implemented with MSP labels, plus the section 4.7 panel for every not-yet-connected screen and tab.
- **Acceptance criteria:**
  - [ ] Every route appears at most once. A test asserts this.
  - [ ] Menu label equals page title for every screen. A test asserts this.
  - [ ] No screen shows 403, 404 or 501 for an unbuilt path. The panel names its step.
- **Verification:** `service-navigation.test.ts`, the new panel test; rendered nav check in EN, KO and AR.
- **Review class:** screen (ui-designer, TW).
- **Dependencies:** S1, parallel with S2.1. **Allowed files:** `apps/console/src/app/service-ia.ts`, `ServiceNavigation.tsx`, `service-navigation*.ts`, `remaining-screens.ts`, `RemainingEntryShell.tsx` and tests; `docs/ui/terminology/product-glossary.md`. **Size:** M.

## Step S3.1: Settlement summary read

- **Branch:** `feat/HYB-492-3-summary`.
- **Goal:** `GET /api/v1/settlement/summary?period=` returns the money row and the actions-needed counts of section 4.2.
- **Acceptance criteria:**
  - [ ] Counts are derived from the same reads as B08, B09, S06, B11 and I01.
  - [ ] Counts hidden by permission are omitted, not zero.
  - [ ] Unknown is distinct from zero.
- **Verification:** server tests, including a permission-reduced actor.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.2. **Allowed files:** new `apps/api/server/settlement*.go` and tests; `boundary.go`; `openapi.go`. **Size:** S.

## Step S3.2: U01 settlement home

- **Branch:** `feat/HYB-492-3-u01`.
- **Goal:** U01 per section 4.2.
- **Acceptance criteria:**
  - [ ] Money row, bill-run strip and actions list come from live reads.
  - [ ] Every action item deep-links to a filtered target.
  - [ ] The payment-terms tab is kept.
- **Verification:** console tests; rendered check, desktop and mobile order.
- **Review class:** screen.
- **Dependencies:** S3.1, S2.3. **Allowed files:** `apps/console/src/modules/operations/pages/overview/**` (U01 parts). **Size:** M.

## Step S3.3: Cost explorer moves to S04

- **Branch:** `feat/HYB-492-3-s04`.
- **Goal:** the FOCUS cost overview becomes S04's first tab `overview`, and the text collisions in S04 are fixed (`report.md:48`).
- **Acceptance criteria:**
  - [ ] The cost charts render under S04 with the same data.
  - [ ] U01 no longer hosts them.
  - [ ] No clipped or overlapping columns at 1440 and 390.
- **Verification:** moved tests pass in their new location; rendered check.
- **Review class:** screen.
- **Dependencies:** S2.5. Parallel with S3.2 because the files are disjoint: S3.3 moves only the chart files, and S3.2 edits only the settlement parts. Split ownership is recorded in both briefs.
- **Allowed files:** `apps/console/src/modules/sources/**`; the moved chart files. **Size:** M.

## Step S4.1: Administrator grants for pricing setup and capture

- **Branch:** `feat/HYB-492-4-grants`.
- **Goal:** the demo administrator can set up pricing and capture charges, as RBAC with audit under OD-4. Four-eyes stays on approving pricing and charges.
- **Acceptance criteria:**
  - [ ] Pricing setup and charge capture no longer answer 403 to the administrator role (`report.md:92`).
  - [ ] Approving one's own pricing rule or charge is still refused.
  - [ ] Every grant is audited.
- **Verification:** server permission tests; demo grant tests.
- **Review class:** security, tenant.
- **Dependencies:** S1. **Allowed files:** `apps/api/server/demogrants*.go`, `pricingaccess*.go` and related role mapping tests. **Size:** S.

## Step S4.2: Approval inbox read

- **Branch:** `feat/HYB-492-4-approvals-read`.
- **Goal:** pending-only and origin filters; customer name, period and previous approved amount on each row.
- **Acceptance criteria:**
  - [ ] The default view returns the 4 real pending demo requests, not 33.
  - [ ] Period is filled from the candidate for charge approvals.
  - [ ] Sample rows appear only with `origin=sample`.
- **Verification:** server tests over `approvalrows.go`.
- **Review class:** financial (change figure), public contract.
- **Dependencies:** S2.2. **Allowed files:** `apps/api/server/approvalread.go`, `approvalrows.go`, `approvalseed.go` and tests; `openapi.go`. **Size:** M.

## Step S4.3: Bulk approval command

- **Branch:** `feat/HYB-492-4-bulk-approve`.
- **Goal:** `financial_charge.approve_many` decides N requests independently, under four-eyes per row.
- **Acceptance criteria:**
  - [ ] Each row is its own decision with its own digest.
  - [ ] Rows authored or requested by the actor are refused individually.
  - [ ] Partial results are returned per row; no all-or-nothing claim.
- **Verification:** server tests including concurrency and replay.
- **Review class:** financial, security, public contract (independent design review before code).
- **Dependencies:** S4.2. **Allowed files:** `apps/api/server/financialcharge*.go` and tests; `openapi.go`. **Size:** M.

## Step S4.4: Charge explanation read

- **Branch:** `feat/HYB-492-4-explain-read`.
- **Goal:** `GET /api/v1/bill-runs/{period}/customers/{id}` per section 4.4.
- **Acceptance criteria:**
  - [ ] Lines are joined with charges by line ID on the server, with unit cost.
  - [ ] Layer order comes from the trace steps.
  - [ ] Unlinked accounts are listed with a reason.
- **Verification:** server tests including large line sets and paging.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.2. **Allowed files:** new `apps/api/server/billrunexplain*.go` and tests; `boundary.go`; `openapi.go`. **Size:** M.

## Step S4.5: Contract start for new customers

- **Branch:** `feat/HYB-492-4-contract-start`.
- **Goal:** a customer created in the console can start a contract and be charged. `contract.start_propose` is held today (`apps/api/server/trusthold.go:256`; `demo-walkthrough.md`, section 4.2).
- **Acceptance criteria:**
  - [ ] Contract start is proposable from O03 and approvable by a second person, because it carries pricing terms (OD-4).
  - [ ] A newly onboarded customer reaches a captured charge in a test.
- **Verification:** server tests; HYB-481 walkthrough rows 2a to 5a re-run on the new customer.
- **Review class:** financial, security, public contract.
- **Dependencies:** S4.1. **Allowed files:** `apps/api/server/trusthold.go`, `contractstart*.go` and tests; `apps/console/src/modules/organizations/pages/contracts/**`. **Size:** M.

## Step S4.6: One charge covers all attributed accounts of a customer

- **Branch:** `feat/HYB-492-4-multi-account`.
- **Goal:** a customer's monthly charge includes every attributed account's counted run. Today one live link per scope and period allows one account (`modules/pricingpolicy/binding.go:148-150`).
- **Acceptance criteria:**
  - [ ] Capture accepts several runs under one scope and period with no double counting of a run or row.
  - [ ] The candidate lines carry their account.
  - [ ] After a demo load, all 9 accounts are charged.
- **Verification:** property test (no run counted twice; total = sum of per-run rated totals); demo dataset golden updated.
- **Review class:** financial, public contract (independent design review before code; DBA role for the journal format).
- **Dependencies:** S4.5. **Allowed files:** `modules/pricingpolicy/*`, `modules/rating/*` (if needed), `apps/api/server/candidatecapture*.go`, `apps/api/demoload/*`. **Size:** L. Reason: module plus journal plus capture; split module and server if over 8 files.

## Step S4.7: B09 inbox and B08 charge detail (console)

- **Branch:** `feat/HYB-492-4-b09`.
- **Goal:** sections 4.4 and 4.5 rendered.
- **Acceptance criteria:**
  - [ ] Inbox columns per section 4.5; bulk approve with per-row results in a live region.
  - [ ] Charge detail with layer order, joined lines and source links.
  - [ ] The approval detail shows the charge explanation inline.
- **Verification:** console tests; rendered check.
- **Review class:** screen.
- **Dependencies:** S4.3, S4.4, S2.3. **Allowed files:** `apps/console/src/modules/issuance/pages/approval-inbox/**`, `apps/console/src/modules/calculation/pages/billing-runs/**`. **Size:** M.

## Step S5.1: Customer read and the session profile

- **Branch:** `feat/HYB-492-5-customer-read`.
- **Goal:** `GET /api/v1/customers[/{id}]`, and `workspace.profile` on the session read.
- **Acceptance criteria:**
  - [ ] Hub tabs' data per section 4.3.
  - [ ] Attribution per account with data and charged flags.
  - [ ] The profile is read from the organizations registry.
- **Verification:** server tests including mixed external and internal parties.
- **Review class:** tenant, public contract.
- **Dependencies:** S4.6. **Allowed files:** new `apps/api/server/customers*.go`; `session.go` or `self.go` (profile field); `openapi.go`. **Size:** M.

## Step S5.2: O04 customer hub (console)

- **Branch:** `feat/HYB-492-5-o04`.
- **Goal:** the new screen O04 at `/customers`, with list and detail.
- **Acceptance criteria:**
  - [ ] Registered in `organizations/screens.json` with its spec.
  - [ ] All tabs live or showing the interim panel with their step.
  - [ ] "Add customer" opens the O01 customer setup.
- **Verification:** console tests; rendered check.
- **Review class:** screen.
- **Dependencies:** S5.1. **Allowed files:** `apps/console/src/modules/organizations/pages/customers/**` (new), `apps/console/src/modules/organizations/screens.json`, new `docs/ui/screens/O04/spec.md`. **Size:** M.

## Step S5.3: Mode-aware labels and ordering

- **Branch:** `feat/HYB-492-5-modes`.
- **Goal:** section 3 implemented.
- **Acceptance criteria:**
  - [ ] Labels and order follow the session profile.
  - [ ] An unknown profile uses MSP with the banner.
  - [ ] A test renders identical amounts and actions in all three modes.
- **Verification:** console tests per mode; rendered check per mode in EN.
- **Review class:** screen, TW (glossary entries for Departments, Group companies, Chargeback runs and Chargeback statements).
- **Dependencies:** S5.2, S2.5. **Allowed files:** `apps/console/src/app/service-ia.ts`, `ServiceNavigation.tsx`, `shell-copy.ts`; the glossary. **Size:** S.

## Step S6.1: Wire `costpool`, `sharedpool` and `allocation`

- **Branch:** `feat/HYB-492-6-pools`.
- **Goal:** cost-pool and shared-pool registries are durable with commands and reads.
- **Acceptance criteria:**
  - [ ] Journals restore the same state.
  - [ ] Allocated plus unallocated equals the pool total per currency (binding register B03 row).
  - [ ] Tenant-bound reads.
- **Verification:** server tests; existing module property tests.
- **Review class:** financial, tenant, public contract.
- **Dependencies:** S2.2. Lane C may start it in parallel with S5. **Allowed files:** new `apps/api/server/costpool*.go`, `sharedpool*.go`; `server.go`; `boundary.go`; `openapi.go`. **Size:** L. Reason: two modules; split per module if over 8 files.

## Step S6.2: B01 infrastructure cost pools on live data

- **Branch:** `feat/HYB-492-6-b01`.
- **Goal:** B01 reads S6.1. Idle and unattributed cost is explicit (scorecard 12).
- **Acceptance criteria:**
  - [ ] Pools, assets and covers from live reads.
  - [ ] Idle and unattributed lines shown.
  - [ ] Calculation-not-ready state without an approved policy.
- **Review class:** screen.
- **Dependencies:** S6.1. **Allowed files:** `apps/console/src/modules/pricing/pages/cost-pools/**` (B01 files). **Size:** M.

## Step S6.3: B03 allocation on live data

- **Branch:** `feat/HYB-492-6-b03`.
- **Goal:** B03 reads allocation policies and shared-pool runs.
- **Acceptance criteria:**
  - [ ] Allocation runs and shares live.
  - [ ] Totals conserve.
  - [ ] Chargeback publication visible.
- **Review class:** screen.
- **Dependencies:** S6.1. **Allowed files:** the B03 page files. **Size:** M.

## Step S6.4: FX on the charge

- **Branch:** `feat/HYB-492-6-fx-charge`.
- **Goal:** a charge whose selling currency differs from its cost currency converts through an approved FX snapshot. The FX step appears in the layer order. The refusal for FOCUS v10 charges is lifted (`demo-walkthrough.md`, row 3g).
- **Acceptance criteria:**
  - [ ] Capture with FX on a v10 charge succeeds against an approved snapshot.
  - [ ] Cost, charge and FX difference are shown separately (binding register R01 row, SP-03).
  - [ ] B05 is cosmetic no longer.
- **Review class:** financial, public contract (independent design review before code).
- **Dependencies:** S4.6. **Allowed files:** `apps/api/server/fx*.go`, `candidatecapture*.go`; the B05 page files. **Size:** L. Reason: server and screen; split if over 8 files.

## Step S7.1: I01 invoices from issuance

- **Branch:** `feat/HYB-492-7-i01`.
- **Goal:** I01 lists issuance drafts and documents per customer and month. The issue stage of the closing cycle completes on issuance.
- **Acceptance criteria:**
  - [ ] The administrator 403 on `issuance_draft.list` is resolved under OD-4.
  - [ ] The document view shows lines that trace to the charge.
  - [ ] Closing `issue` items complete with the document as evidence.
- **Review class:** financial, security, public contract, screen.
- **Dependencies:** S4.7. **Allowed files:** `apps/api/server/financialissuance*.go` (read paths); the I01 page files. **Size:** L. Reason: read plus screen; split if over 8 files.

## Step S7.2: Corrections and adjustments

- **Branch:** `feat/HYB-492-7-corrections`.
- **Goal:** after approval or issuance, money changes only by credit or reissue through `corrections` and `adjustments` (scorecard 5).
- **Acceptance criteria:**
  - [ ] Wired modules with journals.
  - [ ] I01 Corrections tab and B11 Adjustments tab live.
  - [ ] A closed run is never edited.
- **Review class:** financial, tenant, public contract (independent design review before code).
- **Dependencies:** S7.1. **Allowed files:** new `apps/api/server/corrections*.go`, `adjustments*.go`; `boundary.go`; `openapi.go`; the I01 and B11 page files. **Size:** L, split per module.

## Step S7.3: Balances and inquiries (B11)

- **Branch:** `feat/HYB-492-7-b11`.
- **Goal:** `balances` and `cases` wired. B11 has one entry with its tabs live. O04 Inquiries is live.
- **Acceptance criteria:**
  - [ ] Inquiry and credit states are kept separate (`docs/ui/screens/B11/spec.md:4`).
  - [ ] The customer boundary is enforced.
  - [ ] The interim panel is gone from B11.
- **Review class:** financial, tenant, public contract, screen.
- **Dependencies:** S7.2. **Allowed files:** new `apps/api/server/balances*.go`, `cases*.go`; the B11 page files. **Size:** L, split per module.

## Step S7.4: B10 on the claims reads

- **Branch:** `feat/HYB-492-7-b10`.
- **Goal:** B10 reads `/api/v1/claims/*` (`claimsreads.go:405-407`) instead of the unserved `/api/claim-history`.
- **Acceptance criteria:**
  - [ ] Ledger, partial and reversal tabs live.
  - [ ] No 404.
  - [ ] Parent I01.
- **Review class:** screen. The reads already exist.
- **Dependencies:** S2.5. Parallel with S7.1 to S7.3. **Allowed files:** `apps/console/src/modules/calculation/pages/claim-history/**`. **Size:** S.

## Step S8.1: XLSX handoff and delivery packages

- **Branch:** `feat/HYB-492-8-xlsx`.
- **Goal:** `exports` and `delivery` wired. I03 file handoff and I04 packages live with synthetic recipients.
- **Acceptance criteria:**
  - [ ] Workbook generation and confirmation.
  - [ ] The customer allowlist leaks nothing internal.
  - [ ] Delivery attempts are recorded.
- **Review class:** financial, tenant, security, public contract, screen.
- **Dependencies:** S7.1. **Size:** L, split exports and delivery.

## Step S8.2: ERP handoff against a synthetic adapter

- **Branch:** `feat/HYB-492-8-erp`.
- **Goal:** `erpadapters` and `recognition` wired. I02 and B09 `recognition` live against a synthetic ERP profile only. Real ERP stays out (OD-7).
- **Acceptance criteria:**
  - [ ] Submissions and results are visible.
  - [ ] Automatic posting is off by default (binding register I02, EI-02).
  - [ ] The 501 on recognition approval is gone.
- **Review class:** financial, security, public contract, screen.
- **Dependencies:** S8.1. **Size:** L, split per module.

## Step S9.1: Customer-facing projection

- **Branch:** `feat/HYB-492-9-portal-read`.
- **Goal:** `disclosure` and `customerusage` wired. Portal reads are bound to the customer's own scope.
- **Acceptance criteria:**
  - [ ] A portal user sees only their own documents, usage and cases.
  - [ ] Hidden fields such as supplier cost and margin never reach the browser.
  - [ ] Another customer's ID answers `not_found`.
- **Review class:** tenant, security, public contract (independent design review before code).
- **Dependencies:** S7.3. **Size:** L.

## Step S9.2: C01 to C03 customer portal

- **Branch:** `feat/HYB-492-9-portal`.
- **Goal:** portal screens on S9.1.
- **Review class:** screen.
- **Dependencies:** S9.1. **Size:** M.

## Step S9.3: R01 reports

- **Branch:** `feat/HYB-492-9-r01`.
- **Goal:** cost, charge and margin reports by customer, provider and month, with the FX difference as its own component (binding register R01, SP-03).
- **Review class:** financial, public contract, screen.
- **Dependencies:** S2.2, S6.4. **Size:** M.

## Step S9.4: R02 history and audit

- **Branch:** `feat/HYB-492-9-r02`.
- **Goal:** R02 reads the command journal for the billing objects (HYB-292 journal; `planning-alignment.md:42`).
- **Review class:** tenant, screen.
- **Dependencies:** S2.5. **Size:** M.

## Step S10: Remaining screens and demo coherence

Each sub-step is one branch: `feat/HYB-492-10-<n>`.

| Sub-step | Scope | Review |
|---|---|---|
| S10.1 | Sources and onboarding coherence. One onboarding flow from S01 with an on-premises source type. B02 detects the loaded vSphere data (`report.md:56`). S05 rendering fixed. S03 column fix. O01 shows the 9 demo accounts. | screen; tenant |
| S10.2 | U03 My work and U04 Items needing attention, from the same action sources as U01 | screen |
| S10.3 | B06 Commitments, B07 Marketplace and S06 on demo data with fixtures separated | screen; financial for B06 |
| S10.4 | L01 to L03, M04, P05 and P07: remaining identity and platform screens connected or fixed | screen; security |
| S10.5 | P06 demo page and the chrome: banner and badge (`report.md:91-92`); sample-origin filter everywhere | screen |
| S10.6 | A01 Assistant on read-only billing context. Advisory only; no money action. | security, screen |
| S10.7 | Persona walkthrough gate: re-run the four HYB-490 persona jobs (`report.md:60-65`) and the twelve-pattern scorecard by an independent reviewer. The interim-panel list must be empty. Owner screen acceptance follows separately. | independent review |

# 7. Decisions, risks and residuals

## 7.1 Provisional decisions made by root (conservative, changeable)

| # | Decision | Why | How to change |
|---|---|---|---|
| P-1 | B08 becomes the bill run; U02 becomes its calendar | B08 owns the route and the charges (section 2.2) | Swap roles in `service-ia.ts`; no ID or route change |
| P-2 | New screen ID O04 Customers at `/customers` instead of extending O01 | O01 is the structure tree; the hub needs its own list and detail | Fold into O01 tabs if the owner prefers |
| P-3 | B11 keeps one menu entry "Credits and inquiries"; inquiries are reached from tabs and contexts | Removes the duplicate route (section 2.5) | Split inquiries into its own screen ID later |
| P-4 | The mode comes from the existing workspace operating profile, falls back to MSP labels with a banner, and is never a URL or language setting | Uses an existing fact (`modules/organizations/types.go:14-19`); `mode` is taken in the URL | A different source needs only the S5.1 read |
| P-5 | Margin shown only for resale; chargeback shows the uncharged remainder | Avoids a false "margin" for internal allocation (`monthly-settlement-schema.md`, allocation-only operation) | Label change only |
| P-6 | Closing calendar approval: the module refuses self-approval (`modules/closing/types.go:79`). Calendar approval is not a money action under OD-4. Proposal: when the workspace's optional approval policy is off, the server records the proposer's approval through a system actor with full audit; when it is on, a second person approves. | Respects OD-4 without editing the module | Security review in S2.1 may require a module change instead |
| P-7 | A closed run is never reopened; late data creates a blocker on the next run and a correction proposal | Locked-after-approval pattern (m3ter, Stripe); immutable issued corrections (`monthly-settlement-schema.md:14`) | Owner may allow reopen before issuance (section 7.2 Q-3) |
| P-8 | Demo history months M-2 and M-1 are produced as Closed through the real commands, not written directly | Keeps demo data honest and replayable | Adjust the demo loader |
| P-9 | Sample-seed records carry an origin and are excluded from default reads, with a visible "Include sample records" filter | Fixes the mixing of fixtures and demo data (`report.md:87`) | Remove the sample seed in demo installs instead |
| P-10 | Bulk approval is N independent four-eyes decisions, not one batch decision | Keeps per-charge digests and audit | Financial review in S4.3 |
| P-11 | Run status is the least advanced customer status, with counts per status | Never hides a held customer | Display rule only |
| P-12 | Cost uses the candidate's recorded cost basis and states it (billed or effective) | Avoids conflating cost meanings (glossary) | Follows the contract's cost basis |

## 7.2 Owner-only questions

| # | Question | Blocks |
|---|---|---|
| Q-1 | In corporate-group mode, how is intercompany settlement shown and done? The engine records it as undecided (`modules/organizations/types.go:10`). | The group intercompany card (section 3.2); is not needed for MSP |
| Q-2 | Is one monthly charge per customer covering all its accounts the intended commercial model, or should some accounts bill separately, for example per billing profile? | S4.6 design |
| Q-3 | May an approved but not yet issued run be reopened for late usage (a grace window, scorecard 6), or only corrected after close (P-7)? | S2.2 status rules, S7.2 |
| Q-4 | Which labels does the owner prefer for the enterprise and group modes, for example "Departments" against "Cost centres"? | S5.3 copy; TW proceeds with drafts |
| Q-5 | Tax and e-invoicing for invoices (`competitors.md:122`). Out of scope for HYB-492; I01 shows "Tax not computed" as today (`demo-walkthrough.md`, row 5a). | Real issuance beyond HYB-492 |

## 7.3 Risks

- **Scope size.** About 35 PRs. Mitigation: each step leaves main working, with the interim panel shrinking. The order front-loads the money chain (S2 to S4), which answers the owner's complaint first.
- **Money correctness in derived figures.** Margin and change are display derivations. Wrong figures could mislead an approver. Mitigation: financial review and property tests in S2.2 and S4.2.
- **Engine change in S4.6.** Multi-run capture touches the pricing journal format. Mitigation: independent design review before code, and a journal compatibility test.
- **Permission drift.** Removing administrator 403s could weaken four-eyes. Mitigation: S4.1 keeps four-eyes on money approval, and tests assert self-approval refusal.
- **Server file growth.** New hosts must keep each file under 1,500 lines (`AGENTS.md`).
- **Parallel edits to `boundary.go` and `openapi.go`.** Mitigation: one lane edits them at a time; merges from `origin/main` happen before each PR.
- **Mode labels without native review.** KO and AR stay AI drafts until reviewed (`docs/ui/design-system/terminology.md`, rule 7).

## 7.4 Residuals

- **Local specs.** The specs for B08, I01, I02, I03, C01 to C03 and R01 are local companions, not in Git (`planning-alignment.md:118`). Each screen step publishes or updates the spec it changes, starting with B08 in S2.3 and O04 in S5.2.
- **AI sources.** TokenMeter and HawkEye stay unwired (W-10/W-11 deferred). S10.1 adds an on-premises source type only.
- **Real providers and ERP.** These stay behind owner decisions D03, D05, D06 and D07.
- **Owner acceptance.** Owner screen acceptance is not part of any step's definition of done.

# 8. Verification of this document

Run on 2026-12-11, machine `macbook_pro`, branch `feat/HYB-492-design` at base `21cb752d`:

- `git diff --cached --check`: PASS, no output.
- `python3 -m unittest discover -s tests/docs_format -v`: 9 tests, 1 FAIL.
  - The failure is `test_okf_status`. It names only tracked `docs/features/HYB-341/*.md` files with the status values `active`, `implemented`, `verified` or empty, all already on `origin/main` at `21cb752d`.
  - This document uses `status: draft` and is not named. The HYB-341 failure is a pre-existing residual outside this ticket.
- Front matter `sources`: all 26 relative paths resolve from this folder (checked with a script).
- Screen count: `screens.json` files list 49 screens. With the sign-in entry and the new O04, the section 2.3 table has 51 rows.
- Module import counts: the command in section 1.1.

No code, tests or rendered screens were changed or run for behaviour. This design has had no independent review yet; S1's review is pending (section 6).
