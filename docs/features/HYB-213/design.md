---
type: Design
title: Marketplace fees, refunds and renewals, payout aggregation, issuance ledger, reconciliation and use from billing for W-20
description: Records what of W-20 exists after HB-212 and designs minor-unit rounding, transaction versions and voids, refunds, renewals, ends, excess usage and instalments as facts and tasks, fee schedules and expected fees, signed settlements with reversals and clawbacks, payout aggregation, account-to-customer mapping, REC01 and REC02 reconciliation, cross-module duplicate holds, a monthly billing snapshot with an issuance ledger and rebilling after correction, a journal, rights, commands, reads, FOCUS mapping and screens B07, B11 and U03, as dependency-ordered steps with conservative root defaults and owner questions.
status: draft
ticket: HYB-213
updated: 2026-12-05
tags: [HYB-213, W-20, marketplace]
sources:
  - resource: ../HB-212/plan.md
  - resource: ../HB-212/verification.md
  - resource: ../HYB-211/design.md
  - resource: ../HYB-215/design.md
  - resource: ../HYB-209/design.md
  - resource: ../HYB-209/review.md
  - resource: ../HYB-207/design.md
  - resource: ../HYB-207/review.md
  - resource: ../../architecture/data-ownership/source-relationship-bindings.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../ui/design-system/terminology.md
  - resource: ../../ui/screen-binding-register.md
  - resource: ../../ui/screens/B11/spec.md
---

# HYB-213 design

Written on 2026-12-05 in `/private/tmp/hyb213d` (branch `feat/HYB-213-design`, at main `dfa852fa`; revised after design review round 1, corrections F1 to F10, section 14). Design and step plan only; no product code. Marks: **F** fact read in code or records at that revision, **A** assumption, **U** unknown, **D** decision proposed here, **R** root default under the owner's delegation (section 3). Every **R** is "root default, changeable", is repeated as an owner question in section 11, and is provisional for the register HYB-453 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). Structure, step format and review classes follow [the HYB-211 design](../HYB-211/design.md). Paths without a folder are under `modules/marketplace/`; server paths are under `apps/api/server/`.

# 1. Goal and acceptance

**Goal.** Make marketplace customer charges usable from billing without inventing, dropping, re-discounting or double billing money:

- a customer charge from a marketplace transaction exists only when its buyer charge statement is sealed, reconciled with the provider invoice, mapped to the customer who is billed and free of any duplicate in another module;
- a charge is billed once; a correction after issue never changes the issued document and is rebilled only through a two-person correction;
- seller fees, settlements, payouts, reversals and clawbacks are kept, checked and aggregated apart from customer charges and never reach a customer;
- every amount is exact, rounded to a currency's minor unit once, and every unknown or held value stays visible as held, never as 0;
- every input that moves money is approved by two people.

**Acceptance criteria (ticket level).**

1. MP01 to MP04 and AUD-DB-10 pass at system level through commands (step 14).
2. A customer line is rounded to the currency's minor unit exactly once, with `|Amount| ≤ |Exact|`, `|Exact − Amount| < q` and Σ Amount + Σ Residue = Σ Exact (P2).
3. A settlement keeps gross = fee + refund + tax + hold + net with a signed net; a negative net is never `received`; reversals and clawbacks link to their original (P5, P6).
4. One live issuance-ledger entry per workspace, transaction and month; a later different sealed revision reads `would_differ` and is rebilled only by a two-person correction (P8, P9).
5. A month bills only after REC02 readiness, account-to-customer mapping and the cross-module duplicate check; each failure is a named hold (4.7).
6. Every record is in exactly one workspace; a command naming another workspace's record answers `permission_denied` and a read answers 404 `unsupported_command`, byte-identical to a missing record (section 5).
7. The journal replays to the same state and refuses a journal of another registry identity (4.10).
8. Screens B07, B11 and U03 show these states in words, with unknown distinct from 0, verified by the owner (section 7).

# 2. Facts

## 2.1 The ticket text (F)

HYB-213 (read with `scripts/linear_workspace.py show HYB-213` on 2026-12-05) lists: fee schedules and expected fees per contract, product, channel and region; refunds, renewals, ends, excess usage and instalments as facts and tasks; payout aggregation, reversals, clawbacks and a negative net; an issuance ledger and rebilling after a sealed statement is corrected post-issue; account-to-customer mapping; minor-unit rounding; REC01 and REC02 with W-21; duplicates across modules; FOCUS column mapping; public and private terms and support by contract validity; corrections of transactions; a registry identity check; persistence, commands and screens B07, B11 and U03; independent DBA and QA verification; MP01 to MP04 and AUD-DB-10 at system level. The product's own marketplace sales and AUD-DB-14 stay with W-40. It is blocked on the owner decisions listed in `docs/features/HB-212/verification.md:140-154`.

## 2.2 Requirement sources (F unless marked)

- HB-20, DB-10, DB-14 and the source example (1,000 list, 800 private offer, 200 infrastructure, fee 3% = 24, settlement 776, recognition 800 not a discount): `docs/features/HB-212/plan.md:16-20`.
- MP01 to MP04 and AUD-DB-10 texts: `HB-212/plan.md:19` and `:17`; all NOT_RUN (`HB-212/verification.md:158`). AUD-DB-10 is also an acceptance reference of B11 (`docs/ui/screens/B11/spec.md:25`, `:185`).
- W-20 planning entry and design task HB-20-D (DRAFT): `docs/planning/v1.16/planning-reconciliation.json:543-566`; `HB-212/verification.md:170`.
- REC01 and REC02: the source text is not in the repository (`docs/features/HB-192/plan.md:17`). `docs/architecture/data-ownership/source-relationship-bindings.md:291` cites both as source tests (B0743.R005, R006); `:300` restates REC02: "unexplained difference blocks issuance where the contract requires the supplier document". REC01 is read here as "supplier originals stay immutable and corrections are new revisions" (**A**, consistent with `:23`); the exact source wording is **U**.
- B07 binding residuals: required transaction type, discount inheritance and Marketplace exclusion, late seller settlement never changes a customer invoice (`docs/ui/screen-binding-register.md:57`).
- Glossary: a publisher and issuer name inequality is a reporting signal and does not establish Marketplace purchasing (`docs/ui/terminology/product-glossary.md:60-63`).
- Open decisions: D03 final precision and rounding, D05 duplicate-key authority, D06 retention, D07 real providers, HB-09-D reconciliation scope, FOCUS rights review (`docs/handoff/2026-12-02-build-out-handoff.md:76-87`).

## 2.3 The module at `dfa852fa` (F)

`modules/marketplace` has 1,582 non-test lines in eight files (largest `types.go` 346, `statement.go` 293) and 1,942 test lines.

- **Registry.** `NewRegistry(profile, limits, clock)` (`registry.go:80`). One `sync.Mutex` for all workspaces (`registry.go:72`); the clock only moves forward (`registry.go:89-93`). Everything is in maps; there is no journal, `Op`, `Restore` or `context` (no match in non-test files). Nothing outside the package imports it; the server only proxies the reader path `/api/focus-marketplace` (`apps/api/server/readers.go:28`).
- **Transactions** are write-once; a different struct under an existing ID is `ErrConflict` (`registry.go:147-160`). There is no region, contract link, support field, version or void (`types.go:93-123`).
- **Statements.** Revisions 1..1000, gap refused, earlier `written` revisions become `superseded` (`statement.go:82-123`). `Seal` holds on `duplicate_source` and `recognition_exceeds_charge` (`statement.go:151-168`). `Current` gives `sealed`, `correction_held` or `not_judged` (`statement.go:200-212`). `Statement` returns only the highest sealed revision (`statement.go:274-290`).
- **Duplicates.** Key = provider and `Line.Source`, across all transactions and months of one workspace, against the highest and last sealed revision of every other statement, judged only at seal (`statement.go:172-198`).
- **Settlements.** Reseller and seller only; gross, fee, refund, tax, hold, net, all ≥ 0 (`registry.go:103`); `net_not_preserved` unless gross = fee + refund + tax + hold + net; `received_differs` when paid and received ≠ net; state rank never moves back (`settlement.go:3-98`). `payout_reused` matches any other settlement of the same provider with the same paid payout ID (`settlement.go:44-60`). There is no negative net, reversal, clawback or payout record.
- **Policies.** Two-person (`policy.go:142-144`), one approved per transaction and month, supersession by a later first month of the same ID (`policy.go:150-169`), rate < 1 with at most 8 decimals (`policy.go:13`, `:46`).
- **Charge.** `ComputeCharge` holds `seller_transaction`, `collected_elsewhere`, `source_discount_unknown` in that order (`charge.go:104-111`). The discount is `charged × rate` quantised toward zero to the policy quantum (`charge.go:122-126`). Customer amounts keep the provider's scale; no currency is mapped to a minor unit. A held charge carries no amounts (`charge.go:112-115`). Label `marketplace_charge_v1` (`types.go:23`). `ViewForCustomer` drops cost, margin, list, source discount, recognitions and policy fields (`charge.go:155-167`).
- **AgreementCharges** sums Charged per kind of sealed entries and marks the view incomplete otherwise (`agreement.go:35-105`).
- Limits are all caller-supplied and bounded (`types.go:288-302`). Identifiers are `[A-Za-z0-9._:-]{1,128}` (`types.go:304-315`).

## 2.4 Neighbours (F)

- **Issuance path.** Financial issuance is built only for `SeedSample` (`apps/api/server/approvalseed.go:108-110`). The server path goes charge candidate → charge subject → charge approval with the preservation seal → ERP document and result → ERP final approval → issuance source → issuance draft submit and approve. It never calls `issuance.Registry.Issue`, `Reserve`, `Cancel`, `CreditsOf` or `Render`. The issuance source and the seal accept only `hb_charge_candidate_v7` (`financialissuancesource.go:66`; `preservationseal.go:17`, `:94-99`). `candidateSchema` chooses the schema (`approvalproducer.go:276-291`).
- **Seal labels.** HYB-209 review 8b found v9 sealed under the v7 label; condition S1: the seal accepts v9 only under its own label (`docs/features/HYB-209/review.md:862`, `:889`); the v8 label belongs to HYB-207 step 10 and the v9 label to HYB-209 step 9 (`HYB-209/review.md:901`; `HYB-207/review.md:1812-1828`). Neither is merged at `dfa852fa`.
- **Candidate schema numbering.** v10 HYB-205, v11 HYB-199, v12 HYB-211 (`HYB-211/design.md:130`). v13 is the next free number.
- **Claims (W-21, HYB-215).** `Application{Scope{Contract, Component, Instance}, Source, Corrects, …}` (`modules/claims/types.go:124-153`); `already_claimed` and `source_in_other_scope` (`modules/claims/reserve.go:113-143`, `types.go:76-78`). Claims is not wired into the server; HYB-215 steps 4 to 6c wire it (`HYB-215/design.md:329-337`).
- **Corrections.** `modules/corrections` has `Request`, `Approve`, `Apply`, reasons `late_source`, `retroactive_change`, `quantity_error`, `price_error`, directions `credit` and `debit` (`modules/corrections/types.go:24-36`); not wired.
- **Issuance credit notes.** A credit kind requires `Draft.Original` and refuses `original_not_issued`, `credit_mismatch`, `exceeds_original` (`modules/issuance/drafts.go:204-237`).
- **Reconcile.** A run verdict is `explained` only when `total − internal − explained` is zero, with category `marketplace` among explanation categories (`modules/reconcile/registry.go:384-433`, `types.go:109-116`). Commitment asks reconcile through the port `Reconciliation.Ready(workspace, provider, payer, month, currency)` (`modules/commitment/ports.go:28-30`); no adapter exists.
- **Accounts.** `relationships` has no customer kind; commitment's `Accounts.Customer(workspace, account, day)` port has no adapter (`modules/commitment/ports.go:20-22`; `HYB-211/review.md:612`). `contracts` has no customer or account field.
- **FX.** Quanta are a configurable map with default `EUR:0.01,JPY:1,KRW:1,USD:0.01` (`apps/api/server/fxsettings.go:16`); allowed quanta 1 to 0.0001 (`modules/fx/types.go:114`). No ISO 4217 table exists; HYB-209 A1 states KRW 0, JPY 0, USD 2, EUR 2 as general knowledge (`HYB-209/design.md:82`).
- **FOCUS.** Column registries: `packages/contracts/focus_import/versions.json` and `consumed.json`; marketplace fields read from source JSON (`modules/focus_import/marketplace_fields.py:7-10`); classification is `collected-marketplace-evidence-only` with `financial_authority: False` (`modules/focus_import/marketplace.py:117-147`).
- **Journal pattern.** `appendjournal.Open(Options{Dir, Name, MaxBytes, DropTorn})` (`modules/appendjournal/journal.go:32-37`, `:94`); the pricing host checks capacity and reserve before `AppendPlain` and marks itself failed on error (`apps/api/server/pricingjournal.go:110-158`). `ErrJournal` and `ErrConfig` map to `dependency_unavailable` 503 (`pricingpolicycommands.go:40-41`; `errors.go:90`). Start order is set in `seed.go:90`.
- **Rights.** `modules/auth/types.go:111-215`; the FX set `approve_fx_rates`, `approve_fx_changes`, `activate_fx` at `:141-150`. No marketplace rights exist.
- **Screens.** B07 is `/marketplace` in `apps/console/src/modules/pricing/screens.json:243-247` (page `apps/console/src/modules/pricing/pages/marketplace/`, evidence-only FOCUS view). B11 is `/credits-cases` (`apps/console/src/modules/history/screens.json:3-7`). U03 is `/tasks` (`apps/console/src/modules/operations/screens.json:122-126`).

## 2.5 Assumptions and unknowns

- **A1.** A provider does not reuse a line source identifier within one account (HB-212 F8, `HB-212/plan.md:134`). Checked against real samples only (U1).
- **A2.** An infrastructure line of a marketplace statement and a usage row from FOCUS for the same provider charge can be matched by a common key `{provider, account, source}` if both sources expose the provider's line identifier. Not verified; R12 holds when they cannot be matched.
- **A3.** "A registry identity check" in the ticket means the journal's settings record pins the registry's identity (decimal profile ID and revision, label set, format version, limits and the quanta-version history) and restore refuses a journal of another identity; appending a new quanta version is not an identity change (4.10). Owner question Q16.
- **A4.** "Support by contract validity" means whether vendor support is included in the offer while its term is in force; it is shown, not billed.
- **U1.** Real provider statements, settlement reports, payout documents and fee schedules (none seen, `HB-212/verification.md:168`).
- **U2.** The exact REC01 and REC02 texts.
- **U3.** Whether HYB-209 step 9 and HYB-207 step 10 introduce one seal-label mechanism per schema or one per binding kind. Step 11b follows whichever merges.
- **U4.** The storage decision (SQL constraints); this design uses the journal with restore invariants, as HYB-211 4.9.
- **U5.** FOCUS rights review (`LICENSING.md`), open with the owner.

# 3. Root defaults

Each default is changeable and listed as an owner question in section 11.

| No. | Decision | Root default | Evidence | Changes when |
| --- | --- | --- | --- | --- |
| R1 | HB-212 provisional choices | **Keep every one** (`HB-212/verification.md:140-154`): closed lists, source-discounted lines, discount only, toward-zero discount per line, holds, recognition check, duplicate key, settlement formula, one policy per month | Owner direction 2026-11-29 | Owner decides HB-20-D |
| R2 | Real offers and accounts | **Synthetic only.** Setting `marketplace_source` is `off` (default) or `synthetic`; `synthetic` outside a sample install is `ErrConfig` at start. `marketplace_owner_decisions` is `unnamed`. Snapshot release and billing use refuse `unsupported_capability` unless the source is `synthetic`. Nothing in this ticket sets `named` | As HYB-211 R2 and the FX gate (`fxjournal.go:155-156`) | Owner supplies samples and answers Q1 to Q5 |
| R3 | Pilot roles and channels | Billing use only for role `buyer`, channel `marketplace`, collector `msp`, types `public_offer` and `private_offer`. Every other combination is recorded and kept, and its monthly snapshot holds `pilot_scope`. Reseller transactions keep settlements; seller transactions keep settlements and stay `seller_transaction` | Narrowest path of the source example (`HB-212/plan.md:20`, F6) | Owner names the pilot (Q1) |
| R4 | Fees | Fee schedules are recorded, two-person, and used only to compute an **expected fee** compared with the reported fee (`fee_differs`). **No fee ever enters a customer charge**: there is no input that carries a fee into `ComputeCharge`, and a policy has no fee member. Sample schedule: 3% of gross on the synthetic transaction (source example) | DB-10 "a seller's fee is not passed to a customer without a contract and approval"; AUD-DB-10 | Owner decides fee pass-through by contract (Q3) |
| R5 | Settlement authority | The marketplace (or distributor) report is the authority for settlement figures; the MSP records them as given. A settlement never changes a charge, a snapshot or a document. `received` needs a payout record whose amount and members match (4.5). Nothing is posted to receivables or the ERP | DB-10 "a late settlement does not change a customer document, and an unpaid settlement is never shown as received" | Owner names settlement posting (Q4) |
| R6 | Minor-unit rounding | Provisional, tied to D03. Setting `marketplace-currency-quanta`, default equal to the FX default `EUR:0.01,JPY:1,KRW:1,USD:0.01`. Each customer line amount is rounded **once**, **toward zero**, to the currency quantum; the residue is recorded. Who is favoured: rounding the discount toward zero (`charge.go:122`) favours the MSP; rounding the amount toward zero favours the customer; the combined error per line is below `q_policy + q_currency` (P2). A partial refund rounded toward zero is under-credited by less than `q`. A currency without a quantum holds `currency_quantum_unknown`. When the line is converted by FX, marketplace rounding is skipped and FX rounds once. Quanta are versioned per snapshot (4.10) | HYB-209 A1 (`HYB-209/design.md:82`); D03 open (`handoff:82`) | D03 is decided (Q6) |
| R7 | Provisional discount rules | As R1. A policy rate stays a discount only; markups are not offered | `HB-212/verification.md:143-144` | Q2 |
| R8 | Hold rules | Holds never become 0. A held statement, charge, settlement or month has no amount in any total; aggregates over a held member read `complete: false` with no total. Every hold is listed with its fix, never only the first. Dismissal is possible only for the holds marked dismissible in 4.7, by two people | AUD-DB-10 "unknown eligibility never becomes 0"; usability rule "unknown and withheld are distinct from empty and 0" | Q5 |
| R9 | Transaction corrections | Identity fields stay write-once: provider, agreement, role, type, product, offer. Mutable fields are versioned, two-person, effective from a first month: channel, collector, participants, references other than product and offer, term end, region, contract link, support. A wrong identity is corrected by a two-person **void** and a new transaction; a voided transaction's months hold `transaction_voided`. **Root decision (review F2, option a):** void approval is refused while any ledger entry of the transaction is `reserved`, `approved`, `issued` or `would_differ`; an issued month is first corrected through rebilling (R15), with a re-issue or, for reason `wrong_identity`, a **credit-only** correction (review round 2 C1). `ApproveVoid` is allowed once every entry is `corrected` or `released`. A replacement transaction cannot capture a month whose source claims are still active (P13) | DB-10; REC01 "corrections are new revisions" | Q7 |
| R10 | Refunds, renewals, ends, excess usage, instalments | Recorded as **events** (facts) with source, month and evidence; each derives a **task** with a due month. A refund links to an original statement line; the refunds of one original line never exceed its charged amount in total; the refund requires a credit line in a sealed revision of the original line's month (`Original.Month`); until one is sealed that month holds `refund_unapplied`. Renewal and end change nothing by themselves; a renewal needs a transaction version with the new term. Excess usage is a statement line of kind `other` with event evidence. Instalments are shown as tasks only; the charge is the statement's | DB-10 "renewal, end, excess, instalments and refunds are tasks"; source "refunds link to the original and are separate corrections" (`HB-212/plan.md:20`) | Q8 |
| R11 | Account-to-customer mapping | Every line account of a statement must map to the policy's customer on the first and the last day of the month through the `Accounts.Customer` port (the same port shape as commitment, `modules/commitment/ports.go:20-22`). Unmapped holds `account_unmapped`; another customer holds `account_customer_mismatch`. Not dismissible. Known gap: a mapping that changes A→B→A within the month passes both day checks (section 11 residuals) | HB-212 F10; buyer and seller data are not joined to widen a customer's view (`HB-212/plan.md:16`) | Q9 |
| R12 | Duplicates across modules | Every billable line reserves a claims source equal to the SHA-256 hex of the length-prefixed fields (`marketplace_source_v1`, provider, account, source), which fits the identifier rule. A commitment or usage charge of the same provider line collides only if its key is built the same way (A2; HYB-211 R19 builds commitment keys). Until A2 is confirmed, a month whose line accounts also have a **counted usage run** for the same provider and month holds `usage_overlap_unverified`; a two-person dismissal records an evidence digest that the usage capture excluded those rows | HB-212 F8 (`HB-212/plan.md:134`); `docs/architecture/data-ownership/focus-consumed-columns.md:57` double counting | A2 confirmed; Q10 |
| R13 | REC02 | Every billable month needs a reconcile run of basis `provider_document` that is ready for `{provider, account, month, currency}` (`reconcile_not_ready` otherwise). Not dismissible | REC02 restatement (`docs/architecture/data-ownership/source-relationship-bindings.md:300`); as HYB-211 R13 | Q11 |
| R14 | Settlement reconciliation | For a reseller transaction, a settlement's gross is compared with the sum of charged amounts of the sealed statement of the same month; a difference is `gross_differs_from_charges`, a finding on the settlement only. It never blocks a customer charge | MP02 "charge, fee and net settlement apart" | Q11 |
| R15 | Issuance ledger and rebilling | The ledger is in the marketplace registry. One live entry per (workspace, transaction, month). A newer sealed revision whose charge digest differs marks the entry `would_differ`; the issued document is never changed. Rebilling is **full reversal and re-issue** (credit of the original amount and a new charge), through a two-person correction request with reason `late_source` | HYB-211 corrections pattern (HYB-215 4.2 item 7); `modules/corrections/types.go:24-36` | Owner prefers delta rebilling (Q12) |
| R16 | Payout aggregation | A payout record names its members (settlement and revision) and their amounts. `payout_reused` is replaced, for settlements that a payout record names, by the membership check; a paid settlement whose payout ID has no record stays held `payout_unrecorded` | HB-212 provisional choice "aggregated payouts stay held until payout aggregation is delivered" (`HB-212/verification.md:153`) | — |
| R17 | Negative net and clawbacks | Net may be negative (settlement label v2). A negative net is never `paid`; it is `offset` by a clawback on a later payout or `remitted` with evidence. A reversal links to the settlement it reverses and carries the negated figures | Ticket scope | Q4 |
| R18 | FOCUS mapping | An **export mapping only**, read from the module, using FOCUS column names where the meaning matches and `x_hb_*` columns otherwise. The FOCUS names are used only after the FOCUS rights review; until then the read is pinned in tests but not exposed by a route | `handoff:86`; U5 | FOCUS rights review closes (Q13) |
| R19 | Lock | Keep the one registry lock in steps 1 to 7. Lock narrowing is measured in step 8 and deferred if not needed | HYB-211 step 1 shows the cost of a lock change | Measurement shows contention |
| R20 | Snapshot release separation | Preparer holds `operate_marketplace`; releaser holds `approve_marketplace_changes` and is not the preparer and not the author or approver of any policy, transaction version, mapping, dismissal or fee schedule the snapshot cites | HYB-211 R20, review C5 | Q14 |
| R21 | Statement source | Statements are recorded by command only when `marketplace_source` is `synthetic`. Derivation from a counted normalize run of a `marketplace_statement` target is designed (4.11) but its command refuses `unsupported_capability` until D07 | D07 open; HYB-211 R3 pattern | D07 decided |

# 4. Model

## 4.1 Minor-unit rounding (D, step 1)

- New `Quanta` in the registry: a currency → quantum map, each quantum one of `1`, `0.1`, `0.01`, `0.001`, `0.0001` (the existing `quanta` set, `types.go:90`). Supplied at construction; invalid map is `ErrInvalid`.
- `ComputeCharge` gains a v2 result (`marketplace_charge_v2`) used when the registry has quanta: per line `Exact = Charged − Discount` (as v1), then `Amount = towardZero(Exact, q)` and `Residue = Exact − Amount`. `Total = Σ Amount`, `ExactTotal = Σ Exact`, `Residue = Σ Residue`.
- Rounding happens once. `Amount` is never re-rounded. A billing path that converts currency takes `Exact` and lets FX round (`modules/fx/convert.go:200-209`); the snapshot records which path rounded.
- A line whose `Exact` already has scale ≤ the quantum's scale has `Residue = 0`.
- v1 results and digests stay byte-identical when no quanta are supplied; the v1 pins are kept.
- The customer view shows `Amount` and `Total` only.
- **Sign and bounds (review F4).** For a charge line `Exact ≥ 0`; for a credit line (4.3) `Exact ≤ 0`; toward zero gives `|Amount| ≤ |Exact|` and `|Exact − Amount| < q` on both signs. Combined with the discount rounding (P1): `|Amount − (Charged − Charged × Rate)| < q_policy + q_currency`.
- **Who is favoured.** The discount rounded toward zero is smaller, which favours the MSP; the amount rounded toward zero is smaller in magnitude, which favours the customer on a charge and the MSP on a credit: a partial refund is under-credited by less than `q`. Q6 stays with the owner.
- **Quanta per snapshot.** Each snapshot records the quanta version it used (4.10).

## 4.2 Transaction versions, voids, terms and support (D, step 2)

- `TransactionVersion{Transaction, Number, First, Channel, Collector, Participants, References (Subscription, Order), TermEnd, Region, Contract, Support, Evidence}`. Number 1 is derived from the write-once transaction with `First = Term.Start`, `Region` empty and `Support = unknown`.
- `ProposeVersion` and `ApproveVersion`: author ≠ approver; `First` within the term; numbers without gap; a later version may not start before the previous one. The version in force for a month is the highest approved with `First ≤ month`.
- The form rules of `registry.go:118-145` apply to each version (collector `msp` for buyer, channel and collector consistency). `Region` is an identifier or empty; empty makes a fee schedule keyed by region not match (4.4).
- `Contract` is an optional contract identifier in the same workspace. When set, the terms read asks `contracts` for the state on the month (`StateOn`, `modules/contracts/registry.go:376-407`) through a port.
- `Support` is `included`, `not_included` or `unknown` (A4).
- `VoidTransaction` and `ApproveVoid`: two-person, with reason `wrong_identity` or `withdrawn` and evidence. `ApproveVoid` is refused `ErrRejected` while any ledger entry (4.8) of the transaction is `reserved`, `approved`, `issued` or `would_differ`; an issued month is first corrected through rebilling, either with a re-issue or with a credit-only correction (`mode: credit_only`, reason `wrong_identity`, 4.8), which leaves its entries `corrected` (review F2, option a; round 2 C1). `ApproveVoid` is allowed once every entry of the transaction is `corrected` or `released`. A voided transaction keeps all records; new statements, settlements and policies are refused `ErrRejected`; snapshots of its months hold `transaction_voided`.
- A replacement transaction for the same provider lines reserves the same claims sources (R12); while the voided transaction's claims are active it cannot capture that month (P13); a credit-only correction reverses those claims.
- `Terms(workspace, transaction, month)` returns type, the version in force, term state (`not_started`, `active`, `ended`), contract state or `contract_unlinked`, and support. Private-offer terms are never in the customer view.
- Digest label `marketplace_version_v1`.

## 4.3 Events and tasks (D, step 3)

- `Event{ID, Transaction, Kind, Month, Source, Amount, Currency, Original{Month, Revision, Source}, Due, Evidence}`, kind `refund`, `renewal`, `end`, `excess`, `instalment`. Written once per ID; same as transactions for repeats.
  - `refund`: `Original` names a line of a sealed revision; Σ `Amount` of all refund events naming that original line ≤ the line's charged amount (`ErrRejected` otherwise). Until a sealed revision of `Original.Month` (the original line's month, not the event month) carries a credit line with `Source` equal to the event source, that month holds `refund_unapplied`.
  - `renewal`: requires `Due` ≤ term end; resolved by a transaction version whose `TermEnd` is later.
  - `end`: resolved when the version in force has `TermEnd` ≤ the event month.
  - `excess`: resolved when a sealed revision of the month has a line with the event source.
  - `instalment`: `Amount` and `Due`; resolved when the statement of the due month is sealed. Shown only; it is not a charge.
- Statement lines gain an optional credit marker: `Line.Credit` (bool). A credit line reduces `Charged` sums; `ComputeCharge` applies the same discount rate to a credit line, so a refund of a discounted line credits the discounted amount. A month whose charge total is negative holds `negative_total` (not dismissible); a negative month is credited only through a credit-only correction (reason `negative_total`, 4.8) against an issued month, never as a negative charge. A negative month that was never billed has nothing to credit and stays held (section 11 residual).
- `Tasks(workspace, filter)` derives open tasks from events, and from every ledger entry in `would_differ` (kind `rebill`, resolved when the entry is `corrected`), with due month, transaction, kind, state (`open`, `resolved`) and the resolving record. Tasks are reads, not stored state; acknowledging a task is not offered (it moves no money and U03 shows the derived state).
- Digest label `marketplace_event_v1`; the statement digest gains the credit marker under `marketplace_statement_v2` only when any line is a credit.

## 4.4 Fee schedules and expected fees (D, step 4a)

- `FeeSchedule{ID, Version, Provider, Agreement, Product, Channel, Region, First, Last, Rate, Fixed, Currency, Evidence}`. `Agreement`, `Product` and `Region` may be `*` (any). Rate < 1 with at most 8 decimals; `Fixed` ≥ 0 in the schedule currency. Two-person (`ProposeFee`, `ApproveFee`).
- Match: the most specific approved schedule for the settlement's transaction and month, ordered agreement, product, region; two equally specific schedules overlapping in months are refused at approval (`ErrRejected`), as policy overlap (`policy.go:150-152`).
- `ExpectedFee = towardZero(Gross × Rate, q) + Fixed` with the currency quantum of 4.1; currency must equal the settlement currency.
- No schedule: finding `fee_schedule_missing` (the settlement is not judged against a fee). Differs: `fee_differs` with both amounts. Findings are on the settlement only.
- Digest label `marketplace_fee_v1`.

## 4.5 Settlements v2, reversals, clawbacks and payouts (D, steps 4b and 5)

- `SettlementFacts` gains `Kind` (`settlement`, `reversal`), `Reverses{Settlement, Revision}` and signed `Net`. Gross, fee, refund, tax and hold stay ≥ 0 for kind `settlement`; for `reversal` every figure is the negation of the reversed revision's figures and must match exactly (`reversal_mismatch`).
- `net_not_preserved` is unchanged with a signed net.
- Label `marketplace_settlement_v2` applies whenever `Net < 0`, or `Kind` or `Reverses` is set; v1 digests are kept otherwise.
- A negative net: state `paid` is refused (`ErrRejected`); the settlement becomes `offset` when a payout record names it as a clawback, or `remitted` with a remittance evidence digest (two-person, `operate_marketplace` then `approve_marketplace_changes`).
- `Payout{ID, Provider, Currency, Date, Amount, Members[{Transaction, Settlement, Revision, Amount}], Clawbacks[{Transaction, Settlement, Revision, Amount}], Evidence}`: each member amount equals that revision's net, which must be > 0; each clawback amount equals the negated net of a revision whose net is < 0; every member and clawback currency equals the payout currency (`ErrInvalid` otherwise); `Amount = Σ members − Σ clawbacks` exactly, else `payout_differs`. A settlement revision is a member of at most one payout (`payout_member_reused`).
- A `paid` settlement names a payout ID. If a payout record with that ID names it with the same amount, `received` may be true; if no record exists, `payout_unrecorded`; if the record omits it, or a newer revision of the settlement was recorded after the payout named an earlier one, `payout_member_missing` and `received` is false. `payout_reused` stays for settlements without payout records (v1 behaviour).
- Received = `paid` and consistent and every finding empty; `Received` never derives from state alone.
- v1 settlement pins kept. Payout label `marketplace_payout_v1`.

## 4.6 Approved inputs and port answers (D, step 6a)

Ports, all asked outside the registry lock with the session workspace, answers recorded in the snapshot op and rechecked at use:

- `Accounts.Customer(workspace, account, day) (customer, ok, err)`: same shape as commitment; the server adapter is shared with HYB-211 step 8.
- `Reconciliation.Ready(workspace, provider, account, month, currency) (ReconcileAnswer, error)`: same answer shape as `modules/commitment/ports.go:52-67`. A ready answer with no runs is refused.
- `Usage.Counted(workspace, provider, account, month) (counted bool, run, manifest string, err)`: whether a counted normalize run exists for that scope (`modules/normalize/counted.go:136`).
- `Contracts.StateOn(workspace, contract, day)` for terms (4.2).

Dismissals: `DismissFinding(workspace, transaction, month, hold, evidence)` and `ApproveDismissal`, two-person. Only `usage_overlap_unverified` is dismissible (R8); `fee_differs` and the other settlement findings are not charge holds. Label `marketplace_dismissal_v1`.

## 4.7 Monthly billing snapshot and holds (D, step 6b)

`PrepareSnapshot(workspace, transaction, month, answers)` builds one snapshot per transaction and month:

- cites the transaction version, the sealed statement revision and digest, the policy and its digest, the quanta, the port answers, dismissals and events;
- computes the v2 charge (4.1);
- lists **every** hold, in this fixed order:

| Hold | Cause | Dismissible |
| --- | --- | --- |
| `transaction_voided` | 4.2 | No |
| `pilot_scope` | R3 | No |
| `outside_term` | the month is outside the term of the version in force (4.2) | No |
| `contract_not_active` | a linked contract is not `active` on the month (4.2) | No |
| `statement_not_sealed` | no sealed highest revision | No |
| `seller_transaction`, `collected_elsewhere`, `source_discount_unknown` | charge holds (`charge.go:104-111`) | No |
| `policy_missing` | no approved policy for the month | No |
| `currency_quantum_unknown` | R6 | No |
| `account_unmapped`, `account_customer_mismatch` | R11 | No |
| `reconcile_not_ready` | R13 | No |
| `usage_overlap_unverified` | R12 | Yes, two-person with evidence |
| `refund_unapplied` | R10 | No |
| `negative_total` | charge total < 0 (4.3) | No |

- `ReleaseSnapshot` (R20) only when the hold list is empty; under the lock it compares every cited item with the current state and refuses `evidence_stale` otherwise. One released, non-stale snapshot per (workspace, transaction, month).
- A later change of any cited item (newer sealed revision, policy supersession, transaction version or void, mapping answer at recheck) marks the snapshot `stale` with its cause. A stale snapshot is not usable; it is not deleted.

## 4.8 Issuance ledger and rebilling (D, steps 6c, 11a1, 11a2 and 11b)

- `LedgerEntry{Transaction, Month, Snapshot, ChargeDigest, Candidate, State, Corrects}` with states `reserved` (bound to a captured candidate), `approved` (charge approval sealed), `issued` (the furthest server stage reached: issuance draft approved, since the server does not call `Issue`), `would_differ`, `corrected`, `released` (candidate withdrawn before approval).
- At most one entry in `reserved`, `approved`, `issued` or `would_differ` per (workspace, transaction, month): a second capture is refused `already_issued`. The claims source key (R12) is reserved at capture as the second guard.
- **Capture write order (review F3).** Under `s.domain`: (1) ledger reserve, (2) claims reserve, (3) candidate write. If (2) or (3) fails, the entry stays `reserved`, so the month fails closed and no second capture can start. At start, after restore, a `reserved` entry with no candidate is listed as the held finding `ledger_reserved_without_candidate`; only a two-person `ledger_release` (`operate_marketplace` then `approve_marketplace_changes`) releases it. Release is refused only while a candidate exists for the entry. `ledger_release_approve` writes one batch that (1) reverses the claims the entry reserved (HYB-215 6c reversal) and (2) releases the entry (round 2 C2).
- When a new snapshot is released for a month whose entry is `issued` and whose charge digest differs, the entry becomes `would_differ` and the read shows both digests and the difference per line. Nothing changes the issued document (DB-10).
- Rebilling (R15) is **all or nothing** (review F1). `rebill_request` and `rebill_approve` are refused as a whole with `prerequisite_failed` (`issuance_unwired`) until credit-note issuance is wired; there is no partial path. Once wired: a two-person correction request (`late_source`) names the entry; on approval the server captures, seals and issues the credit and the re-issue **together**: the credit is a credit note against the original (`modules/issuance/drafts.go:204-237`) that copies the issued original's converted line amounts and its FX snapshot exactly and is never re-converted; the re-issue is a new candidate from the new snapshot with `Corrects` set to the original candidate; the original claims are reversed (HYB-215 6c). If any part fails, nothing is issued and the entry stays `would_differ`. The original entry becomes `corrected`; the new entry links `Corrects`.
- **Credit-only correction (round 2 C1).** `rebill_request` with `mode: credit_only` and reason `wrong_identity` (before a void) or `negative_total` issues only the credit note against an issued entry, under the same all-or-nothing and two-person rule and the same `issuance_unwired` refusal. It reverses the entry's claims, leaves the original `corrected` and creates no new live entry. An entry in `issued` or `would_differ` may take it.
- A settlement, fee or payout never touches the ledger (P4).
- Label `marketplace_ledger_v1`.

## 4.9 Money rules and invariants (D, every module step)

All arithmetic is `exact.Fraction`; no floating point (enforced, `refusal_test.go:595`). Amounts are canonical decimal text. No sum crosses currencies; every total is grouped by currency.

| No. | Property | Step |
| --- | --- | --- |
| P1 | Per line `0 ≤ Discount ≤ Charged × Rate`, `Discount = towardZero(Charged × Rate, policy quantum)`, `Exact = Charged − Discount`; source-discounted lines have discount 0 unless `included` with basis (MP01); out-of-scope lines 0 (MP04); recognitions never change an amount (MP03) | 1 |
| P2 | `Amount = towardZero(Exact, q)`; per line on either sign `|Amount| ≤ |Exact|` and `|Exact − Amount| < q`; `Σ Amount + Σ Residue = Σ Exact`; combined with P1, `|Amount − (Charged − Charged × Rate)| < q_policy + q_currency`; rounding applied once (no rounded value is rounded again; the FX path skips it) | 1 |
| P3 | A credit line of amount c with the same policy gives `Exact = −(c − towardZero(c × Rate, q_p))`; charge plus refund of the same line nets to 0 at the `Exact` level | 3 |
| P4 | Charge and snapshot digests are independent of every settlement, fee, payout and event other than refund (MP02, AUD-DB-10): recomputed with any settlement state the bytes are identical | 4b, 6b |
| P5 | `Gross = Fee + Refund + Tax + Hold + Net` exactly with signed net; a reversal plus its original sums to zero in every figure; a negative net is never received | 4b |
| P6 | `Payout.Amount = Σ member nets − Σ clawbacks`; every member net > 0 and every clawback net < 0; all in the payout currency; every settlement revision belongs to at most one payout; a newer revision after membership makes `received` false | 5 |
| P7 | A held, unknown or stale member never contributes to a total; any aggregate with one has `complete: false` and no total | 3, 5, 6b |
| P8 | At most one live ledger entry per (workspace, transaction, month) under concurrent capture; a failed capture leaves the entry `reserved` (fail closed) | 6c, 11a2 |
| P9 | Rebilling: original + credit + new = new, line by line and in total; the credit equals the issued original's converted line amounts exactly, with the original's FX snapshot, never re-converted; credit and re-issue are issued together or not at all | 11b |
| P10 | `ExpectedFee = towardZero(Gross × Rate, q) + Fixed`; `fee_differs` iff reported ≠ expected | 4a |
| P11 | Replay of the journal gives the same state digest as the live registry | 7 |
| P12 | Every record and every index belongs to exactly one workspace; a reference to another workspace is `ErrNotFound` in the module (server mapping in section 5) | every step |
| P13 | Claims-source guard: a month cannot be captured while any claims source of its lines is active for another ledger entry, including one of a voided transaction; a void is refused while any ledger entry is `reserved`, `approved`, `issued` or `would_differ`, and allowed once all are `corrected` or `released`; a credit-only correction and a ledger release each reverse the entry's claims (F2, C1, C2) | 2, 6c, 11a2, 11b |

Each module step extends `property_test.go` with a `math/big.Rat` reference and runs a hand-mutation pass summarised in `review.md`.

## 4.10 Journal and restore (D, step 7)

- `Op` per command kind (transaction, version, version_approval, void, void_approval, statement, seal, settlement, payout, event, policy, policy_approval, fee, fee_approval, dismissal, dismissal_approval, snapshot_prepare, snapshot_release, snapshot_withdraw, restale, ledger), with recorded port answers inside `snapshot_prepare` (as HYB-211 4.9).
- `Recorder{Record(ops []Op) error}`: one call per command; all ops of a command form one batch. Every write carries a `note` (actor, command, request key), as commitment's `note` (`modules/commitment/journal.go`).
- **Batch atomicity (F9b).** A batch is one unit across its header and its parts, as HYB-211 step 6 P1: it is written whole, or an unfinished trailing batch is dropped whole at start.
- **Bounds (F9b).** The largest `snapshot_prepare` batch is bounded from the limits: lines × line size + recognitions + events + the port answers (accounts × 2 days, one reconcile answer with its runs and purchase lines, one usage answer, one contract answer). The largest `ledger` op (one entry with its claims sources: lines × source size) and the largest `payout` op (members + clawbacks at the settlements limit) are bounded the same way. `MaxBytes` and every record bound fit the largest whole batch; step 7 has a size test that builds each at the limits.
- **Reserve (F9a, C2).** Only reductions may use the reserve: `snapshot_withdraw`, `ledger_release`, `ledger_release_approve` (claims reversal and release in one batch) and `restale`. Every other kind needs `bound − reserve`. The reserve is sized from the limits (the largest reduction batch times the number of live snapshots and reserved ledger entries the limits allow), as HYB-215 step 4 P2.
- File `<data>/marketplace/journal.jsonl` through `modules/appendjournal` with `DropTorn`. The first record is `settings`: registry identity (A3, round 2 C3) = decimal profile ID and revision, label set, format version, limits and the quanta-version history. Restore refuses with `ErrConfig` a different profile, label set, format version or limits, or a changed or removed earlier quanta version. A new quanta version appended at start is not an identity mismatch.
- **Quanta versions (F9c).** Quanta are versioned: a settings change appends a new quanta version; each snapshot records the version it used. New quanta apply only to snapshots prepared afterwards; released snapshots that are not yet issued go `stale` (cause `quanta_changed`); issued ones keep their version. At start the new version's settings record and those stale marks are written as one start batch under the atomic-batch rule (C3).
- `Restore(ops, host)` runs at start even for an empty journal; replays through the same code paths with the recorded clock and recorded answers; re-checks invariants P5 to P8, P12 and P13; refuses on any mismatch with `ErrConfig`.
- The HYB-211 step 6 conditions apply: a torn trailing batch is dropped whole at start (not one line); batches are serialized across workspaces; `MaxBytes` and the reserve fit the largest whole batch; `ErrConfig` and `Failed` map to 503; `ErrJournal` maps to "outcome unknown"; journal order follows the server's `s.domain` lock (`apps/api/server/server.go:140`).
- Ports are not asked at restore.

## 4.11 Server (D, steps 8 to 10)

- Settings `marketplace_source` (`off`, `synthetic`), `marketplace_owner_decisions` (`unnamed`), flag `marketplace-currency-quanta`, `MarketplaceJournalMiB`. Registry built only under `SeedSample`; journal opened after `pricing` in the `seed.go:90` step list.
- Rights (`modules/auth/types.go`): `view_marketplace`, `view_marketplace_settlements`, `operate_marketplace`, `author_marketplace_changes`, `approve_marketplace_changes`; all human only, each added to `actions`, `InstallationAction` and `directHuman`. Seed grants in the sample install only.
- Statement derivation (R21): a counted normalize run of target `marketplace_statement` with fields provider, account, source, kind, charged, list, discount state and evidence; the revision records the count key, run and manifest. The command exists and refuses `unsupported_capability` until D07.
- Ports adapters (step 10): accounts through `relationships` (shared with HYB-211 step 8; if HYB-211 has merged it, reuse), reconcile through `reconcile.Readiness`, usage through `normalize.Effective`, contracts through `StateOn`.
- **Restale in the same transaction (F9d).** Step 10 calls `Restale` under `s.domain` in the same command transaction as a normalize counted-pointer supersession, a reconcile verdict change (close, void, supersede) and an accounts-mapping change (relationships revision activation), so a snapshot citing the old answer is stale before any capture can read it. The recheck at use stays as the second guard.

## 4.12 Billing use (D, steps 11a1, 11a2 and 11b)

- **11a (planned split: 11a1 schema and binding, 11a2 ledger and claims writes).** A capture for a contract and period may bind released marketplace snapshots whose policy customer is the contract's customer. Schema `hb_charge_candidate_v13`: v12 plus `Marketplace{Snapshots[{Snapshot, Transaction, Month, ChargeDigest, Lines[{Source, Kind, Amount, Exact, Currency}], Total, Residue, Rounded}]}`, members `omitzero`, v5 to v12 bytes unchanged; `candidateSchema` tests v13 first and keeps every earlier binding. Ledger `reserved` and claims sources are written in the capture in the order of 4.8 (ledger, claims, candidate, under `s.domain`). Lines in another currency than the contract's billing currency take FX conversion of `Exact` (HYB-209 `ConvertCharges`, use `billing`). Charge approval refuses marketplace-bound candidates (`unsupported_capability`) until 11b.
- **11b execution.** Re-check at subject, seal and issuance source: snapshot still released and not stale, ledger entry matches, port answers rechecked. The preservation seal and issuance source accept v13 only under its own label, through the mechanism HYB-209 step 9 (S1) and HYB-207 step 10 introduce (U3). Ledger moves to `approved` and `issued`. Rebilling (4.8) and the customer read (`ViewForCustomer` v2 fields only).

# 5. Tenant boundaries and permissions (D)

**Tenant boundaries.**

- The workspace comes only from the session. Every record (transaction, version, void, statement, settlement, payout, event, policy, fee schedule, dismissal, snapshot, ledger entry) maps to exactly one workspace, and every index and duplicate scan is per workspace (P12).
- Another workspace's record answers exactly as a missing one, using the repository's codes (review F8): a command answers `permission_denied` (`modules/commands/commands_test.go:359-361`), a read answers 404 `unsupported_command` (`modules/commands/document_test.go:189`). Payout members, refund originals, reversal targets and contract links in another workspace are refused the same way. The module's `ErrNotFound` maps to these; there is no `not_found` code.
- Ports pass the session workspace; an account, run or contract of another workspace is answered as missing, with no detail.
- Buyer and seller data are never joined to widen what a customer sees. Settlement, fee, payout, margin, list, source discount and private-offer terms need `view_marketplace_settlements` or `view_marketplace` and never appear in a customer view or a model input.

**Two-person rules.**

| Act | Author right | Approver | Why money moves |
| --- | --- | --- | --- |
| Customer charge policy | `author_marketplace_changes` | `approve_marketplace_changes`, not the author | Decides customer amounts |
| Transaction version and void | `author_marketplace_changes` | `approve_marketplace_changes`, not the author | Changes collector, term or who is billed |
| Fee schedule | `author_marketplace_changes` | `approve_marketplace_changes`, not the author | Decides expected fees |
| Finding dismissal | `author_marketplace_changes` | `approve_marketplace_changes`, not the author | Lets a held month bill |
| Negative-net remittance | `operate_marketplace` | `approve_marketplace_changes`, not the recorder | Settles an amount owed |
| Release of a reserved ledger entry without candidate (F3) | `operate_marketplace` | `approve_marketplace_changes`, not the requester | Reopens a month for capture |
| Snapshot release | `operate_marketplace` (preparer) | `approve_marketplace_changes`, not the preparer and not an author or approver of anything cited (R20) | Makes charges billable |
| Rebilling correction | `author_marketplace_changes` | `approve_marketplace_changes`, not the author | Credits and re-bills a customer |

- Approvers are rechecked for their right at approval time.
- Single-person acts that move no money: recording a transaction, statement, settlement, payout or event; sealing; preparing or withdrawing a snapshot; withdrawing a pending proposal.
- Assistants and API clients are refused on every write.

# 6. Public contract (D)

**`modules/marketplace` API additions.** `Quanta` in construction; `ChargeView` v2 members (`Exact`, `Residue`, `ExactTotal`); `TransactionVersion`, `ProposeVersion`, `ApproveVersion`, `VoidTransaction`, `ApproveVoid`, `Terms`; `Event`, `RecordEvent`, `Tasks`; `Line.Credit`; `FeeSchedule`, `ProposeFee`, `ApproveFee`, `ExpectedFee`; `SettlementFacts.Kind`, `.Reverses`, signed `Net`; `Payout`, `RecordPayout`, `Remit`, `ApproveRemit`; port interfaces; `DismissFinding`, `ApproveDismissal`; `PrepareSnapshot`, `ReleaseSnapshot`, `WithdrawSnapshot`, `Restale`, `Snapshot`; `Ledger`, `ReserveLedger`, `AdvanceLedger`; `Op`, `Recorder`, `Restore`. The six error kinds stay (`types.go:8-15`).

**Labels.** New: `marketplace_charge_v2`, `marketplace_statement_v2` (only with credit lines), `marketplace_settlement_v2` (whenever `Net < 0` or `Kind` or `Reverses` is set), `marketplace_version_v1`, `marketplace_event_v1`, `marketplace_fee_v1`, `marketplace_payout_v1`, `marketplace_dismissal_v1`, `marketplace_snapshot_v1`, `marketplace_ledger_v1`. Every v1 digest stays byte-identical and pinned.

**Commands.** All mutating, with idempotency key, rationale and step-up. Each can also answer `permission_denied` (including a missing record or another workspace's record), `prerequisite_failed` for a limit (there is no `limit_exceeded`), and `dependency_unavailable` (journal, 503).

| Command | Right | Refusal codes (findings) |
| --- | --- | --- |
| `marketplace.transaction_record` | `operate_marketplace` | `invalid_request`, `revision_conflict`, `prerequisite_failed` (limit) |
| `marketplace.version_propose`, `.version_approve`, `.void_propose`, `.void_approve` | `author_marketplace_changes`; `approve_marketplace_changes` | `self_approval_denied`, `invalid_stage` (`version_not_next`, `outside_term`, `transaction_voided`) |
| `marketplace.statement_record` (synthetic only), `.statement_derive` | `operate_marketplace` | `unsupported_capability`, `invalid_request`, `revision_conflict`, `prerequisite_failed` (`source_not_counted`) |
| `marketplace.statement_seal` | `operate_marketplace` | `invalid_stage` (not highest) |
| `marketplace.settlement_record`, `.payout_record`, `.remit`, `.remit_approve` | `operate_marketplace`; `approve_marketplace_changes` | `invalid_request` (`reversal_mismatch`), `invalid_stage` (`negative_net_not_payable`, `state_backwards`), `self_approval_denied` |
| `marketplace.event_record` | `operate_marketplace` | `invalid_request` (`refund_exceeds_charge`), `permission_denied` (original missing) |
| `marketplace.policy_propose`, `.policy_approve`, `.fee_propose`, `.fee_approve` | `author_marketplace_changes`; `approve_marketplace_changes` | `self_approval_denied`, `invalid_stage` (`overlap`) |
| `marketplace.finding_dismiss`, `.dismiss_approve` | `author_marketplace_changes`; `approve_marketplace_changes` | `invalid_request` (not dismissible), `self_approval_denied` |
| `marketplace.snapshot_prepare`, `.snapshot_release`, `.snapshot_withdraw` | `operate_marketplace`; `approve_marketplace_changes` | `evidence_stale`, `invalid_stage` (held, stale, `snapshot_in_use`), `self_approval_denied`, `unsupported_capability` (R2) |
| `marketplace.rebill_request`, `.rebill_approve` | `author_marketplace_changes`; `approve_marketplace_changes` | `prerequisite_failed` (`issuance_unwired`: the whole command, until credit-note issuance is wired), `invalid_stage` (entry not `would_differ`; `credit_only` entry not `issued` or `would_differ`, or reason not `wrong_identity` or `negative_total`), `self_approval_denied` |
| `marketplace.ledger_release`, `.ledger_release_approve` | `operate_marketplace`; `approve_marketplace_changes` | `invalid_stage` (entry not `reserved`, or a candidate exists), `self_approval_denied`; approval reverses the entry's claims and releases it in one batch |

The trust-hold table gains one row per command; approvals, withdrawals and reversals are allowed during a hold.

**Reads.** All workspace-bound and pinned in OpenAPI `x-reads`. `view_marketplace`: `GET /api/v1/marketplace/transactions` (paged) and `/{id}` with versions, terms, events and tasks; `/{id}/statements/{month}` with revisions; `/marketplace/policies`; `/marketplace/snapshots?transaction&month` with holds, stale cause and ledger state; `/marketplace/tasks`. `view_marketplace_settlements`: `/{id}/settlements`, `/marketplace/payouts`, `/marketplace/fees`, `/{id}/settlements/{s}/reconciliation`. The customer read (11b) returns `ViewForCustomer` fields only. A missing record or another workspace's record answers 404 `unsupported_command`.

**Server findings.** Capture refuses `prerequisite_failed` with `marketplace_<hold>` and `already_issued`; executions refuse `evidence_stale`.

**Unchanged.** Candidate envelopes v5 to v12 and their digests; claims reasons; reconcile, normalize, relationships and contracts APIs; the `/api/focus-marketplace` reader path.

## 6.1 FOCUS column mapping (D, step 12)

Export-only (R18). Each row is one customer or statement line.

| Marketplace field | FOCUS column | Note |
| --- | --- | --- |
| Transaction `Provider` | `ServiceProviderName` (1.3) / `ProviderName` (1.0, 1.2) | `packages/contracts/focus_import/versions.json` |
| Participant `Issuer` | `InvoiceIssuerName` | `consumed.json:286` |
| Participant `SoftwareProvider` | `PublisherName` | 1.0 name; legacy in 1.3 (`consumed.json:273`) |
| Line `Account` | `BillingAccountId` / `SubAccountId` | by the provider's account level |
| Statement month | `BillingPeriodStart`, `BillingPeriodEnd` | UTC month bounds |
| Line `Charged` | `BilledCost` | provider charged amount |
| Line `List` | `ListCost` | |
| Customer `Exact` | `x_hb_customer_exact` | not a FOCUS cost; `EffectiveCost` is not forced to it |
| Customer `Amount` | `x_hb_customer_amount` | rounded once |
| Term `Currency` | `BillingCurrency` | |
| Line `Kind` | `x_hb_line_kind` | not `ServiceCategory` |
| Discount state | `x_hb_source_discount_state` | applied, not_applied, unknown |
| References `Product`, `Offer` | `x_hb_product`, `x_hb_offer` | `SkuId` meaning not confirmed |
| Line `Source` | `x_hb_source_line` | |
| Credit marker | `ChargeClass` = `Correction` | only for credit lines |
| Recognition | `x_hb_recognition_*` | never `CommitmentDiscountId` (MP03) |

Settlement, fee and payout fields are never in this export.

# 7. Screens (D, steps 13a to 13c)

The screens follow `.agents/rules/usability.md`, `design-system.md`, `service-screen-style.md`, `product-terminology.md`, `docs/design-system.md`, `docs/design-build-guide.md` and the terminology guide. The `ui-designer` role leads visual composition; tech-writer reviews copy and adds glossary rows (KO, EN, AR) before implementation; owner screen verification is recorded as pending, not done.

- **B07 Marketplace transactions** (`/marketplace`, pricing module). The existing evidence view of FOCUS candidate rows stays, labelled as evidence that does not establish Marketplace purchasing (glossary `:60-63`). New tabs: Transactions (role, channel, type, collector, term, contract state, support, version history, void), Statements (revisions, seal reasons, duplicates), Policies and fees (two-person states), Settlements and payouts (separate right; findings `fee_differs`, `payout_differs`, negative net state), Monthly results (snapshot holds listed all at once with their fix, ledger state, `would_differ` with per-line difference). Binding residuals of `screen-binding-register.md:57` are closed: transaction type required, inheritance and exclusion shown, late settlement never changes a customer document.
- **B11 Credits and billing inquiries** (`/credits-cases`, history module). A panel for marketplace rebilling: entries `would_differ`, the correction request and approval, the credit and re-issue lines. AUD-DB-10 copy: unknown eligibility is not 0; a fee is never passed through; an unpaid settlement is never "received".
- **U03 My work and notifications** (`/tasks`, operations module). Marketplace tasks (renewal, end, instalment, refund unapplied, excess) and pending two-person approvals assigned to the viewer, with due month and the record that resolves them.
- Rules applied: rights and available actions stated before content; every unavailable action says why with `aria-disabled`; held and unknown are words, not colours and never 0; counts never claim totals; full-viewport layout; no decorative colour borders; KO, EN and AR rendered.

# 8. Steps

Each step is one branch (`feat/HYB-213-step<N>`) and one PR from `origin/main`. Every step:

- keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green, with the server suite run alone under `-timeout 40m`;
- keeps every file under 1,500 lines;
- records its review in `docs/features/HYB-213/review.md`;
- is merged only after its review passes and blocking findings are re-reviewed.

Module steps extend the property test and the `math/big.Rat` reference and run a hand-mutation pass. Sizes include tests.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Currency quanta, charge v2 with rounding once and residue (4.1); P1, P2 | ~800 | financial, public contract | — |
| 2 | Transaction versions, voids, region, contract link, support, `Terms` (4.2) | ~1,300 | financial, tenant, public contract | 1 |
| 3 | Events, credit lines, statement v2, `Tasks` (4.3); P3, P7 | ~1,200 | financial, public contract | 2 |
| 4a | Fee schedules and expected fees (4.4); P10 | ~900 | financial, public contract | 2 |
| 4b | Settlement v2: signed net, reversals, negative-net states (4.5 first part); P4, P5 | ~1,100 | financial, public contract | 4a |
| 5 | Payouts, clawbacks, membership checks, settlement reconciliation read (4.5, R14); P6 | ~1,100 | financial, public contract | 4b |
| 6a | Port interfaces, dismissals (4.6) | ~800 | financial, tenant, public contract | 3, 5 |
| 6b | Monthly snapshot, holds, release, stale marks (4.7) | ~1,000 | financial, tenant, public contract | 6a |
| 6c | Issuance ledger, void guard, ledger release, rebill tasks (4.8 module part); P8, P13 | ~800 | financial, tenant, public contract | 6b |
| 7 | `Op`, `Restore`, registry identity, quanta versions, notes, batch bounds and reserve, format pins (4.10); P11 | ~1,300 | DBA | 6c |
| 8 | Server registry, settings, journal and replay, rights, seed grants, reads, trust-hold rows; lock measurement | ~1,400 | tenant, DBA, public contract, security | 7; HYB-211 step 7 and HYB-215 step 4 merged |
| 9a | Transaction, version, void, statement, derive (refusing) and seal commands | ~1,200 | financial, tenant, public contract | 8 |
| 9b | Settlement, payout, remittance, event, policy and fee commands | ~1,300 | financial, tenant, public contract | 9a |
| 10 | Port adapters, dismissal and snapshot commands, R2 gate | ~1,200 | financial, tenant, public contract | 9b; HYB-211 step 8 merged (accounts adapter) |
| 11a1 | Capture: snapshot binding, candidate v13, FX of `Exact`; capture refused `unsupported_capability` until 11a2; approval refuses marketplace candidates | ~800 | financial, tenant, public contract | 10; HYB-211 step 10a, HYB-215 step 6a merged |
| 11a2 | Capture writes in order ledger, claims, candidate under `s.domain`; fail-closed reserve; start-up finding `ledger_reserved_without_candidate` and ledger release commands | ~700 | financial, tenant, public contract, DBA | 11a1 |
| 11b | Execution re-checks, v13 seal label and issuance source, ledger advance, rebilling commands (refused whole until credit notes are wired), customer read | ~1,100 | financial, tenant, public contract | 11a2; HYB-209 step 9, HYB-207 step 10, HYB-215 step 6c merged |
| 12 | FOCUS export mapping (6.1), pinned, unrouted until Q13 | ~600 | public contract, tech-writer | 7 |
| 13a | B07 tabs and glossary rows | ~1,400 | `ui-designer` design review, tenant; tech-writer; owner screen verification | 10 |
| 13b | B11 rebilling panel | ~900 | same as 13a | 13a, 11b |
| 13c | U03 marketplace tasks and approvals | ~800 | same as 13a | 13a |
| 14 | Independent QA and DBA verification; MP01–MP04 and AUD-DB-10 at system level; source example | ~500 of records | QA, DBA (read-only, separate from author) | 11b, 13b, 13c |

## 8.1 Step acceptance and allowed files

**Step 1.**

- **Allowed files.** `modules/marketplace/{types.go, registry.go, charge.go, digest.go}`, new `quanta.go`, tests `rounding_test.go`, `property_test.go`, `helpers_test.go`, `digestfields_test.go`, and `docs/features/HYB-213/review.md`.
- **Acceptance.**
  - Every v1 test and digest pin passes unchanged without quanta.
  - The source example (800, infrastructure 200) gives totals 800 and 200 with residue 0 in USD.
  - A line 10.005 USD rounds to 10.00 with residue 0.005; 1 KRW quantum gives integers.
  - P2 holds on 1,500 random charges against `big.Rat`.

**Step 2.**

- **Allowed files.** `modules/marketplace/{types.go, registry.go, digest.go}`, new `version.go`, `terms.go`, tests `version_test.go`, `property_test.go`, `helpers_test.go`, `review.md`.
- **Acceptance.**
  - Version refusals: self-approval, gap, earlier `First`, outside term, buyer with non-MSP collector.
  - A void blocks new statements, settlements and policies of the transaction, and is two-person.
  - `Terms` gives `not_started`, `active`, `ended` across months, and `contract_unlinked` without a contract.

**Step 3.**

- **Allowed files.** `modules/marketplace/{types.go, statement.go, charge.go, digest.go}`, new `event.go`, `tasks.go`, tests `event_test.go`, `property_test.go`, `helpers_test.go`, `review.md`.
- **Acceptance.**
  - A refund event without a credit line keeps its task open; a sealed credit line resolves it; P3 nets to 0.
  - Renewal, end, excess and instalment tasks resolve by the record named in 4.3.
  - `statement_v1` digests are unchanged when no line is a credit.

**Step 4a.**

- **Allowed files.** `modules/marketplace/{types.go, digest.go}`, new `fee.go`, tests `fee_test.go`, `property_test.go`, `review.md`.
- **Acceptance.**
  - Source example: gross 800 at 3% gives expected fee 24; a reported 25 gives `fee_differs`.
  - Most specific schedule wins; equal-specificity overlap is refused at approval.
  - Self-approval refused.

**Step 4b.**

- **Allowed files.** `modules/marketplace/{types.go, settlement.go, digest.go}`, tests `settlement_test.go`, `property_test.go`, `review.md`.
- **Acceptance.**
  - A negative net cannot be `paid`; reversal figures must negate the original (`reversal_mismatch`).
  - P4: a charge digest is identical across all settlement states.
  - v1 settlement digests unchanged.

**Step 5.**

- **Allowed files.** `modules/marketplace/{types.go, settlement.go, digest.go}`, new `payout.go`, tests `payout_test.go`, `property_test.go`, `review.md`.
- **Acceptance.**
  - A payout of two settlements of 776 and 300 with a clawback of 50 has amount 1,026; any other amount gives `payout_differs`.
  - A revision in two payouts is refused; a paid settlement without a payout record holds `payout_unrecorded`.
  - The reseller reconciliation read reports `gross_differs_from_charges` without changing any charge.

**Step 6a.**

- **Allowed files.** `modules/marketplace/{types.go}`, new `ports.go`, `dismissal.go`, tests `ports_test.go`, `review.md`.
- **Acceptance.**
  - Port answers with another workspace's identifiers are refused; a ready reconcile answer without runs is refused.
  - Only `usage_overlap_unverified` is dismissible; self-approval refused.

**Step 6b.**

- **Allowed files.** `modules/marketplace/{types.go, registry.go, digest.go}`, new `snapshot.go`, tests `snapshot_test.go`, `property_test.go`, `review.md`.
- **Acceptance.**
  - Every hold of 4.7, including `outside_term`, `contract_not_active` and `negative_total`, is tested alone and listed in order with all others.
  - Release refuses the preparer and the author or approver of anything cited; a changed cited item gives `evidence_stale`; a second release for the same month is refused.

**Step 6c.**

- **Allowed files.** `modules/marketplace/{types.go, registry.go, digest.go, version.go, tasks.go}`, new `ledger.go`, tests `ledger_test.go`, `concurrency_test.go`, `property_test.go`, `review.md`.
- **Acceptance.**
  - A newer sealed revision with another charge digest turns an `issued` entry into `would_differ` and opens a `rebill` task; P8 under `-race`.
  - `ApproveVoid` is refused while an entry is `reserved`, `approved`, `issued` or `would_differ`, and allowed once every entry is `corrected` or `released`; P13 for a replacement transaction.
  - A credit-only correction leaves the original `corrected`, reverses its claims and creates no live entry.
  - A `reserved` entry is released only by two people and only while no candidate exists; the approval batch reverses its claims and releases it.

**Step 7.**

- **Allowed files.** `modules/marketplace/*` (new `journal.go`, `restore.go`), tests `restore_test.go`, `format_test.go`, `review.md`.
- **Acceptance.**
  - Replay of a recorded run gives the same state digest (P11), including an empty journal.
  - A journal with another profile, label set, format version or limits, or a changed or removed earlier quanta version, is refused `ErrConfig`; a new quanta version appended at start is accepted and written with its stale marks in one start batch.
  - A torn trailing batch is dropped whole (header and parts as one unit); a size test builds the largest `snapshot_prepare` (with accounts × 2 days of answers), `ledger` and `payout` batches at the limits and they fit the record bound and `MaxBytes`.
  - Only `snapshot_withdraw`, `ledger_release`, `ledger_release_approve` and `restale` may use the reserve; the reserve is computed from the limits.
  - Every write carries a `note`; a quanta change appends a version and marks released-but-unissued snapshots stale in the same batch.

**Step 8.**

- **Allowed files.** `apps/api/server/` new `marketplacesettings.go`, `marketplacejournal.go`, `marketplacereads.go` and tests; shared `settings.go`, `server.go`, `seed.go`, `approvalseed.go`, `trusthold.go`, `trust_hold_test.go`, `boundary.go`, `openapi.go`, `admin.go`; `modules/auth/types.go`; `apps/api/cmd/hb-api/main.go`; `review.md`.
- **Acceptance.**
  - `synthetic` outside a sample install stops start with `ErrConfig`.
  - Reads of a missing record and of another workspace's record answer byte-identical 404 `unsupported_command`; commands answer `permission_denied`; a limit answers `prerequisite_failed`.
  - Restart restores the state; a journal failure answers 503 with outcome unknown.
  - Start-up time with a full journal is measured and recorded.

**Steps 9a and 9b.**

- **Allowed files.** `apps/api/server/` new `marketplacecommands.go`, `marketplacesettlementcommands.go` and tests; `trusthold.go`, `trust_hold_test.go`, `admin.go`; `review.md`.
- **Acceptance.** Every command row of section 6 with its refusals; `statement_derive` refuses `unsupported_capability`; assistants and API clients refused on every write.

**Step 10.**

- **Allowed files.** `apps/api/server/` new `marketplaceports.go`, `marketplacesnapshotcommands.go`, `marketplacerestale.go` and tests; `trusthold.go`, `trust_hold_test.go`; the restale call sites `normalizecmds.go`, `reconcilecmds.go`, `relplans.go`; `review.md`.
- **Acceptance.**
  - A normalize supersession, a reconcile verdict change and a relationships revision activation mark citing snapshots stale in the same command transaction (F9d).
  - The source example in a sample install reaches a released snapshot only after mapping, reconcile and dismissal of `usage_overlap_unverified`.
  - Release refuses `unsupported_capability` when the source is `off`.

**Step 11a1.**

- **Allowed files.** `apps/api/server/{approvalproducer.go, candidateread.go, financialsubject.go}`, new `marketplacecapture.go` and tests; `review.md`.
- **Acceptance.** v5 to v12 pins unchanged; `candidateSchema` reads v13 first; FX converts `Exact` once; the capture command for marketplace snapshots stays refused with `unsupported_capability` until 11a2 lands (C4); approval refuses marketplace candidates.

**Step 11a2.**

- **Allowed files.** `apps/api/server/marketplacecapture.go`, new `marketplaceledger.go` and tests; `trusthold.go`, `trust_hold_test.go`; `review.md`.
- **Acceptance.** Writes in order ledger, claims, candidate under `s.domain`; a fault injected after each step leaves the entry `reserved` and a second capture `already_issued`; after restart the entry is listed as `ledger_reserved_without_candidate`; two-person release; after a fault following step (2) the release reverses the reserved claims (C2).

**Step 11b.**

- **Allowed files.** `apps/api/server/{financialcharge.go, preservationseal.go, financialissuancesource.go, financialerpprepare.go}`, new `marketplacebilling.go`, `marketplacerebill.go` and tests; `review.md`.
- **Acceptance.** The v13 label is accepted only through the label mechanism of HYB-209 step 9 and HYB-207 step 10; `rebill_request` and `rebill_approve` refuse as a whole with `issuance_unwired` while credit notes are unwired; once wired, P9 with the original's FX snapshot and a fault in any part issuing nothing; a `credit_only` correction (reasons `wrong_identity`, `negative_total`) issues only the credit, leaves the original `corrected`, reverses its claims and creates no live entry; the customer read shows no settlement, fee, margin, list or source-discount field.

**Step 12.**

- **Allowed files.** `modules/marketplace/` new `focus.go`, `focus_test.go`; `docs/features/HYB-213/review.md`.
- **Acceptance.** Every mapped column pinned; no settlement field appears; no route until Q13.

**Steps 13a to 13c.**

- **Allowed files.** 13a `apps/console/src/modules/pricing/pages/marketplace/*`, `apps/console/src/modules/pricing/screens.json`, `docs/ui/terminology/product-glossary.md`; 13b `apps/console/src/modules/history/pages/credits-cases/*`; 13c `apps/console/src/modules/operations/pages/tasks/*`; each with its tests and `review.md`.
- **Acceptance.** Usability and design-system rules of section 7; KO, EN and AR rendered at desktop and mobile; `ui-designer` review passes; owner verification recorded as pending.

**Step 14.** QA runs section 1 through commands and fills the MP01–MP04 and AUD-DB-10 matrix with explicit cells for an unknown source discount, a fee schedule mismatch, a late settlement after issue, an unpaid settlement, a negative net with clawback, a refund after issue and rebilling. Each cell is a named system test, unsupported by the synthetic source with evidence, or a residual with a ticket. The DBA reviews the journal, restore invariants, limits and capacity arithmetic. Both are separate from the author.

## 8.2 Sequencing

| HYB-213 steps | Shared files or prerequisites | Rule |
| --- | --- | --- |
| 1 to 7 (with 6b and 6c) | None: `modules/marketplace/*` only | May start now, in parallel with every open step of HYB-211, HYB-215, HYB-209, HYB-207, HYB-205 and HYB-199. Sequential among themselves (4a may run beside 3 only in a separate worktree, since both touch `types.go` and `digest.go`: rebase rule) |
| 8 | `settings.go`, `server.go`, `seed.go`, `approvalseed.go`, `trusthold.go`, `trust_hold_test.go`, `boundary.go`, `openapi.go`, `admin.go`, `modules/auth/types.go`, `cmd/hb-api/main.go` with HYB-211 7, HYB-215 4 and 5, HYB-209 and HYB-205 server steps | After HYB-211 step 7 and HYB-215 step 4 merge. A later PR rebases, keeps both rows and recomputes the trust-hold total |
| 9a, 9b, 10 | Trust-hold files; step 10 adds restale calls to `normalizecmds.go`, `reconcilecmds.go`, `relplans.go` (also touched by HYB-211 step 8 restale hooks) | 10 after HYB-211 step 8 (accounts adapter and restale call sites shared; the later of the two rebases and keeps both calls) |
| 11a1, 11a2 | `approvalproducer.go`, `candidateread.go`, `financialsubject.go` with HYB-211 10a, HYB-215 6a, HYB-205 8b, HYB-199 11 | After HYB-211 10a (v12) and HYB-215 6a, unconditionally; 11a2 after 11a1 |
| 11b | `financialcharge.go`, `preservationseal.go`, `financialissuancesource.go`, `financialerpprepare.go` with HYB-211 10b, HYB-209 9, HYB-207 10, HYB-215 6b and 6c | After HYB-209 9, HYB-207 10 and HYB-215 6c, unconditionally; after HYB-211 10b if it touches the same files |
| 12 | None | After 7 |
| 13a, 13b, 13c | Console B07, B11, U03 folders; glossary | 13a after 10; 13b after 11b and 13a; 13c after 13a |
| 14 | — | After 11b, 13b and 13c (all module steps through 6c); may share QA sessions with HYB-211 12 and HYB-215 7 |

At most four active agents including root. One writer per file.

# 9. Covered elsewhere and deferred

| Item | Where | Status |
| --- | --- | --- |
| The product's own marketplace sales, AUD-DB-14 | W-40 | Out of scope |
| Fee pass-through to customers | R4 | Blocked; Q3 |
| Markups and margin model | R7 | Not offered |
| Posting settlements to receivables or ERP | R5 | Not built; Q4 |
| Real providers and statement derivation | D07, R21 | Command refuses |
| Delta rebilling | R15 | Not built; Q12 |
| Lock narrowing | R19 | Measured in step 8 |
| FOCUS export route | R18 | After the FOCUS rights review |
| Retention of marketplace records | D06 | Nothing is evicted |
| SQL constraints | U4 | Journal with restore invariants |

**Split.** Steps 1 to 14 come to about 22,200 lines in twenty-two PRs. Module steps 1 to 7 split cleanly from server, billing and screens (8 to 14) if the owner prefers smaller tickets.

# 10. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| Holds everywhere (R11 to R13) | Months never bill with imperfect data | Every hold listed at once with its fix; QA measures hold rates on synthetic data |
| Cross-module key unverified (A2) | A line billed through marketplace and usage, or held forever | `usage_overlap_unverified` hold with two-person dismissal; claims source key as second guard |
| Seal-label mechanism not yet defined (U3) | 11b cannot land or seals v13 under a wrong label | 11b waits for HYB-209 9 and HYB-207 10 unconditionally |
| Server never issues documents | `issued` means draft approved, not a statutory document; credit notes unreachable | Ledger names the stage; rebilling is all or nothing and refuses `issuance_unwired` as a whole until credit notes are wired (F1); a negative month holds `negative_total` |
| Rounding default before D03 (R6) | A later D03 changes customer amounts | Quanta versioned per snapshot; new quanta make released-but-unissued snapshots stale; issued ones keep their version (F9c) |
| Toward-zero rounding twice (discount, then amount) | Per line the result differs from `Charged − Charged × Rate` by less than `q_policy + q_currency`; the discount rounding favours the MSP, the amount rounding favours the customer on a charge; a partial refund is under-credited by less than `q` | Residue recorded; Q6 |
| Capture fails between ledger and candidate | A month stays reserved | Fail closed by design; start-up finding and two-person release (F3) |
| Void with issued months | Charges billed under a wrong identity stay issued | Void refused until rebilled (F2) |
| Many prerequisite tickets | Steps 8 to 14 wait long | Steps 1 to 7 and 12 do not wait |
| One registry lock | Contention when wired | Measured in step 8 (R19) |
| Shared adapter with HYB-211 | Two tickets write the same file | Sequenced: the later reuses the earlier |

# 11. Residuals and owner questions

**Residuals.** REC01 and REC02 texts (U2); real samples (U1); storage (U4); FOCUS rights (U5); operating systems other than macOS for tests; HB-20-D stays DRAFT. R11 checks the first and last day only, so an account mapped A→B→A within one month is not detected (review non-blocking note). A negative month that was never billed has no issued entry to credit and stays held `negative_total` (round 2 C1).

**Owner questions.**

| No. | Question | Root default in force | Status |
| --- | --- | --- | --- |
| Q1 | Which roles, channels and offer types form the pilot? | Buyer, marketplace, MSP collector, public and private offers; others hold `pilot_scope` (R3) | Owner question (open) |
| Q2 | Confirm the HB-212 provisional discount rules | All kept; discount only (R1, R7) | Root default, kept and reported |
| Q3 | May a seller fee ever be passed to a customer, and under which contract term? | Never; fees only compared (R4) | Owner question (open) |
| Q4 | Who is the settlement authority, and should settlements, negative nets or remittances post to receivables or the ERP? | Report is authority; nothing posted (R5, R17) | Owner question (open) |
| Q5 | Which holds may be dismissed, and by whom? | Only `usage_overlap_unverified`, two-person (R8) | Root default, kept and reported |
| Q6 | Minor-unit table and rounding mode for customer lines (D03) | FX default quanta, toward zero, once (R6) | Owner question (open) |
| Q7 | Which transaction fields may be corrected by version? | Identity fixed, others versioned; void for identity (R9) | Root default, kept and reported |
| Q8 | Should instalments create separate charges? | No; tasks only (R10) | Root default, kept and reported |
| Q9 | Which source maps a provider account to a customer? | `relationships` through the accounts port, checked on first and last day (R11) | Root default, kept and reported |
| Q10 | May marketplace lines be trusted not to appear as usage without evidence? | No; hold with two-person dismissal (R12) | Owner question (open) |
| Q11 | Must every marketplace month be reconciled with the provider invoice (REC02), and is settlement reconciliation informational? | Required; settlement findings informational (R13, R14) | Root default, kept and reported |
| Q12 | Rebill by full reversal and re-issue, or by delta? | Full reversal and re-issue (R15) | Owner question (open) |
| Q13 | May FOCUS column names be used in an export (rights review)? | Mapping pinned, no route (R18) | Owner question (open) |
| Q14 | Who may release a monthly marketplace result? | `approve_marketplace_changes`, not preparer nor author or approver of anything cited (R20) | Root default, kept and reported |
| Q15 | Provide real offers, statements, settlement reports, payouts and fee schedules per provider | Synthetic only (R2, R21) | Owner question (open) |
| Q16 | Is the "registry identity check" the journal identity pin (A3)? | Yes (4.10) | Root default, kept and reported |

# 12. Review classes and what the design review must check

**Review classes.** One independent read-only reviewer may cover all.

- **Financial:** P1 to P10, rounding once, fee separation, signed settlements, payouts, holds never 0, ledger and rebilling.
- **Tenant and permission:** per-workspace records and scans, ports, `permission_denied` and 404 `unsupported_command` for missing and other-workspace records, two-person table, customer view.
- **Public contract:** module API, v2 labels with v1 pins, commands and refusals, reads, candidate v13, FOCUS mapping.
- **DBA:** journal, identity pin, restore invariants, limits, capacity.
- **Security:** no network calls, human-only writes, synthetic gate.

**The review should check in particular:**

1. Whether rounding toward zero on top of a toward-zero discount is acceptable, and whether FX skipping marketplace rounding keeps "rounding once" on every path.
2. Whether a credit line with the same discount rate (P3) is the right refund treatment.
3. Whether the signed settlement, reversal, clawback and payout rules cover every settlement case of DB-10.
4. Whether the ledger states and `would_differ` are enough given that the server stops at issuance draft approval.
5. Whether `usage_overlap_unverified` is the right conservative guard until A2 is confirmed.
6. Whether the step 11a1, 11a2 and 11b gates are complete and no billing step can land before HYB-211 10a, HYB-215 6a and 6c, HYB-209 9 and HYB-207 10.
7. Whether settlement data can reach a customer view or a model input through any read.

# 13. Verification of this document

Run on 2026-12-05 in `/private/tmp/hyb213d` on macOS (MacBook Pro):

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (shell loop over the `sources` paths from the document's folder) |
| `git diff --check` | PASS |
| Only `docs/features/HYB-213/design.md` and `review.md` changed | PASS |
| `python3 -m unittest discover -s tests/docs_format -v` | FAIL, not from this document: files under `docs/features/HYB-341/` on main carry `active`, `implemented` or `verified`; no HYB-213 file is listed |

Cited line numbers were read at main `dfa852fa`. This is source inspection only; no product test ran for this document.

# 14. Design review outcome

Round 1 (2026-12-05, independent read-only reviewer, revision `e14b1838`): CHANGES REQUIRED, design text only. Corrections F1 to F10 and the non-blocking notes are folded in; a bounded re-review of F1 to F10 is required before step 1 starts. The record is in `docs/features/HYB-213/review.md`.

| Finding | Resolution | Sections |
| --- | --- | --- |
| F1 rebilling all or nothing | Rebill commands refused whole with `issuance_unwired` until credit notes are wired; credit and re-issue captured, sealed and issued together; credit copies the issued original's converted lines and FX snapshot, never re-converted | 4.8, P9, 6, 8.1 step 11b, 10 |
| F2 void with live ledger entries | Root decision option (a): void approval refused while an entry is reserved, approved, issued or `would_differ`; P13 claims-source guard for a replacement transaction | R9, 4.2, 4.9, 8.1 step 6c |
| F3 capture write order | Ledger, claims, candidate under `s.domain`; fail closed; start-up finding `ledger_reserved_without_candidate`, two-person release | 4.8, 4.12, 5, 6, 8.1 step 11a2 |
| F4 rounding by sign | P2 restated with absolute values; combined bound `q_policy + q_currency`; who each rounding favours; partial refund under-credit; "never overcharges" removed; Q6 open | 1, R6, 4.1, 4.9, 10 |
| F5 refunds | Σ refunds per original line ≤ charged; credit line in `Original.Month`; `would_differ` opens a U03 `rebill` task | R10, 4.3 |
| F6 negative month | Hold `negative_total`, not dismissible; credited only through the credit-note path | 4.3, 4.7 |
| F7 payouts | Member net > 0, clawback net < 0, one currency; newer revision after membership makes `received` false; v2 label whenever `Net < 0`, `Kind` or `Reverses` | 4.5, 4.9 P6, 6 |
| F8 repository error codes | Commands `permission_denied` for missing and other-workspace records; limits `prerequisite_failed`; reads 404 `unsupported_command`; no `not_found` or `limit_exceeded` | 1, 5, 6, 8.1 step 8 |
| F9 journal | (a) reserve only for `snapshot_withdraw`, `ledger_release`, `restale`, sized from limits; (b) batch bounds with accounts × 2 days, ledger and payout ops, size test, atomic batches; (c) quanta versioned per snapshot; (d) restale in the same transaction in step 10 | 4.10, 4.11, 8.1 steps 7 and 10, 8.2 |
| F10 term and contract holds | `outside_term` and `contract_not_active` | 4.7, 8.1 step 6b |
| Non-blocking | Step 6b split into 6b and 6c; 11a split into 11a1 and 11a2; step 7 places a `note` in every write; A→B→A mapping gap recorded | 8, 8.1, 8.2, 11 |

Round 2 (2026-12-05, bounded re-review of F1 to F10 on revision `156900e7`): F1, F4 to F8, F9a, F9b, F9d and F10 resolved; four text corrections C1 to C4 folded in: credit-only correction and void after correction (C1: R9, 4.2, 4.3, 4.8, P13, 6, steps 6c and 11b); ledger release reverses claims in one batch, refused only while a candidate exists (C2: 4.8, 4.10, 6, steps 6c, 7 and 11a2); identity pins with quanta-version history and the start batch (C3: A3, 4.10, step 7); total about 22,200 lines and 11a1 capture refused until 11a2 (C4: 8, 8.1, 9).

Owner questions Q1, Q3, Q4, Q6, Q10, Q12, Q13 and Q15 stay open; Q2, Q5, Q7, Q8, Q9, Q11, Q14 and Q16 are root defaults, kept and reported (section 11).
