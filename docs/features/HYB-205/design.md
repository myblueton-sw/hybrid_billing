---
type: Design
title: Contract-level rules, policy sources, fees on a basis, inclusions, aliases and price validity, netting, stored policy versions and billing use of rating for W-16
description: Records what of W-16 exists after HB-204 and the later server capture path, and designs netting of one usage, a contract level with template sources composed at approval, a fee on a basis that is not charged (AR-01), flat-fee inclusions (AR-10), model aliases, sellable outcomes and price validity (AR-04), journaled and versioned pricing policies and capture bindings, capture with a contract billing period and candidate v10, and a read-only claim projection for W-21, as ten steps with root defaults for the four HB-204 owner decisions; AR-07 adjustments, proration, screens and candidate persistence are proposed as follow-up tickets; revised after design review round 1.
status: draft
ticket: HYB-205
updated: 2026-12-05
tags: [HYB-205, W-16, rating]
sources:
  - resource: ../HB-204/plan.md
  - resource: ../HB-204/verification.md
  - resource: ../HYB-207/design.md
  - resource: ../HYB-209/design.md
  - resource: ../HYB-179/design.md
  - resource: ../HYB-179/review.md
  - resource: ../HB-222/verification.md
  - resource: ../HB-219/plan.md
  - resource: ../HB-196/plan.md
  - resource: ../HYB-340/pricing-evidence-plan.md
  - resource: ../../contracts/billing/claim-and-numeric.md
  - resource: ../../contracts/billing/source-erp-and-issuance-obligations.md
  - resource: ../../architecture/data-ownership/monthly-settlement-schema.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../reviews/HB-15-full-planning/verification.md
  - resource: ../../reviews/HB-15-full-planning/findings.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
---

# HYB-205 design

Written on 2026-12-04 in `/private/tmp/hyb205d` (branch `docs/HYB-205-design`, main `1a2d2f77`). Design and step plan only; no product code. Marks: **F** fact read in code or records at that revision, **A** assumption, **U** unknown, **D** decision proposed here, **R** root default under the owner's delegation (section 3). Every **R** is "root default, changeable" and is also provisional for the register HYB-453 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). Format, step structure and review classes follow [the HYB-207 design](../HYB-207/design.md).

# 1. Goal and acceptance

**Goal.** Make the W-16 rating engine price real contract pools through the existing governed capture path: rules of the contract and of a template are composed and approved before use; a direct contract's management fee is charged on CSP usage that is not itself charged; a flat fee says what it includes; AI model aliases, sellable outcomes and price validity are explicit; corrections of one usage are netted before rating; policies and bindings survive restart with versions; captured charges pass to the existing charge-approval, ERP-final and issuance chain and are offered read-only to the W-21 claim ledger. Every unresolved input holds or refuses; nothing is billed by a guess and nothing is written off.

**Acceptance criteria (ticket level).**

1. Every existing `modules/rating` result pin, trace text and candidate envelope of schemas v5 to v9 stays byte-identical for policies and lines without the new members (pins `modules/rating/result_pin_test.go`, `apps/api/server/candidateauthor_test.go:40`, `apps/api/server/candidatecapture_http_test.go:169`).
2. A cost of 100 and its reversal of −100 for the same usage under a markup of 20% rate to 0, not 20 (`docs/features/HB-204/plan.md:86`).
3. Precedence is SKU, service, contract, group, default; a template's rules fill only levels the contract does not define; a template change never changes an approved contract policy.
4. Under a direct contract a management fee of a rate times the CSP usage is charged and the CSP usage lines are listed as its basis, not charged and not excluded, so the capture is accepted (AUD-AR-01, rating half).
5. A flat fee that includes a service makes a policy with any other rule for that service invalid (AUD-AR-10, rating half).
6. Token prices state their denominator; an alias or price outside its validity, or an outcome the policy does not sell, is never charged (AUD-AR-04, rating half).
7. Pricing policies, templates and capture bindings are journaled, replay to the same state, are two-person, and a new version takes effect only from a future day.
8. A capture covers exactly one monthly billing period of the contract's cycle in force, at most one live candidate exists per workspace, contract and billing period, and the candidate (`hb_charge_candidate_v10`) passes the existing charge-approval and issuance-source gates.
9. A read-only claim projection per captured charge is available for HYB-215; nothing is reserved in `modules/claims` by this ticket.
10. Another workspace's policy, template, binding or candidate is indistinguishable from a missing one.
11. QA and DBA, separate from the author, verify the above at system level; the source's three examples run only if their inputs are supplied (R20).

# 2. Facts

## 2.1 The ticket text is partly out of date (F)

The ticket (migrated from HB-205) says nothing calls `modules/rating`. Since then:

- The server rates charge candidates in `rateCandidateInput` (`apps/api/server/approvalproducer.go:215-225`) and in the formula impact (`apps/api/server/formulaimpactrun.go:159`). Candidates are a SHA-256-hashed JSON envelope, at most 1,000 per process and in memory (`approvalproducer.go:184`, `:195-203`), schemas v5 to v7 (`approvalproducer.go:239-247`); v8 is reserved by HYB-207 (`docs/features/HYB-207/design.md` 4.11) and v9 by HYB-209 (`docs/features/HYB-209/design.md` 4.5).
- `modules/pricingpolicy` stores synthetic pricing policies (a `rating.Policy`, a decimal profile, limits, a scope of workspace, customer, entity, contract and billing profile, and a `[From, To)` interval) with states pending, approved and revoked (`modules/pricingpolicy/types.go:20-76`). Approval refuses the proposer (`modules/pricingpolicy/registry.go:108`) and a second approved policy of the same contract over an overlapping interval (`registry.go:136-141`). It is in memory, with no versions or journal; only mode `synthetic` is accepted (`modules/pricingpolicy/shape.go:82`).
- Commands `pricing_policy.prepare|propose|approve|revoke|inspect|capture` exist (`apps/api/server/pricingpolicycommands.go:194-228`) with trust-hold rows (`apps/api/server/trusthold.go:127-130`). They run only in a sample installation, in the boot workspace, for a human session (`apps/api/server/pricingpolicyauthority.go:37`), under the gate actions `ProposePricingPolicy`, `ApprovePricingPolicy`, `RevokePricingPolicy`, `UsePricingPolicy` and `ViewCost` (`pricingpolicyauthority.go:12-23`).
- A governed capture resolves the approved policy, checks the contract and billing revisions (`apps/api/server/candidatepricing.go:122-139`), builds one `rating.Line` per row of a closed `modules/normalize` cost run (`apps/api/server/approvalnormalized.go:302-401`), and requires input eligibility whose basis is a closed `modules/reconcile` run with a matching comparison (`apps/api/server/candidatebasiscurrent.go:23-60`, `apps/api/server/candidatecapture.go:96-160`). Every day of the period must be `active` under one contract revision; a partial period is refused (`apps/api/server/candidatelifecycle.go:67`).
- A governed capture is refused when any line is excluded or any rule held (`approvalproducer.go:191`); the charge subject repeats the check (`apps/api/server/financialsubject.go:96`). Under a direct path only `service_fee` is eligible (`modules/rating/compile.go:265-269`) and every other line is excluded `class_not_eligible` (`modules/rating/rate.go:407-408`), so **a direct contract whose run holds CSP usage cannot be captured today**.
- Capture bindings, which map normalize fields to line fields and source classes to rating classes, are created only by the sample seed (`apps/api/server/candidatecapture.go:33`, `apps/api/server/candidateseed.go:85`); no command creates one.
- Downstream, the charge subject re-rates the stored candidate (`financialsubject.go:138`), the evidence restriction re-rates it (`apps/api/server/evidencerestrict.go:118`), and the issuance source accepts only `hb_charge_candidate_v7` (`apps/api/server/financialissuancesource.go:66`; also `apps/api/server/preservationseal.go:17`). Net and tax of a document come from the ERP result rows (`apps/api/server/financialerpresultpacket.go:91`, `:171`).

## 2.2 Rating engine (F)

- Levels SKU, service, group and default, one rule per level and key, first match wins (`modules/rating/compile.go:127-128`, `:312-321`); a flat rule is refused at the default level (`compile.go:192`) and covers every line it is matched to (`rate.go:472-475`).
- Seven HB-204 types plus `formula` (`modules/rating/types.go:68-79`); `unit_price` and tiers carry an explicit denominator of 1, 1,000 or 1,000,000 (`docs/features/HB-204/plan.md:53`).
- New encoded members must be `omitempty` so pinned digests stay (`docs/handoff/2026-12-02-build-out-handoff.md` section 6); `Rule.Formula` and `Result.Formulas` follow this (`types.go:123`, `:276`).

## 2.3 Related modules without a server caller (F)

| Module | Relevant content | Owner of integration |
| --- | --- | --- |
| `modules/adjustments` (HB-222, AR-07) | Draft over a base run with quantity, fixed and target-total entries as difference lines; release under the approved digest (`modules/adjustments/types.go:82-200`); integration layer, tax and allocation recomputation and persistence not built (`docs/features/HB-222/verification.md:107-117`) | HYB-225 (integration layer); rating recomputation of a quantity entry: follow-up F1 (section 9) |
| `modules/claims` (HB-214, W-21) | Eligibility revisions, applications per contract, component and instance with quantity and amount (`modules/claims/types.go:74-125`) | HYB-215 ("use from billing runs and invoice issuance", Linear, read 2026-12-04) |
| `modules/components` (HB-219, AR-10) | Fixed components declaring `Includes` meters; `inclusion_overlap` refusal (`modules/components/types.go:49`, `:74-90`) | HYB-220 |
| `modules/contracts` `ProrateAt` | Prorates a fixed amount for one billing period of the cycle in force with the caller's scale and mode (`modules/contracts/policy.go:200-230`); HYB-179 R13 makes rating the caller | Conditions for HYB-205 before use (`docs/features/HYB-179/review.md:89`); follow-up F2 |

## 2.4 Requirement sources (F)

| Source | Text relied on | Location |
| --- | --- | --- |
| HB-16 | Seven types told apart; precedence SKU exception, service or contract, explicit group template, default; remaining decisions: precision and rounding, discount stacking, component policies | `docs/planning/v1.16/planning-reconciliation.json:435-460`; `docs/features/HB-204/plan.md:16-18` |
| AR-01, MS-03 | Under a direct contract CSP usage is a basis and is not charged again; resale sells only approved, eligible components | `HB-204/plan.md:19`; `docs/architecture/data-ownership/monthly-settlement-schema.md:121` |
| AR-04, MS-04 | Explicit token denominator; whether a status may be sold is judged under the customer contract; validity of model aliases and prices is stated | `docs/features/HB-196/plan.md:19`; `monthly-settlement-schema.md:122` |
| AR-07, MS-05 | Adjustments are explicit difference lines over immutable sources; a quantity correction recalculates the affected pricing pools | `monthly-settlement-schema.md:88-98`, `:123` |
| AR-10 | Power or services included in a fixed fee are never charged again as usage | `docs/features/HB-219/plan.md:16-20` |
| Numeric contract | Quantum and mode come from the approved policy; no universal currency scale | `docs/contracts/billing/claim-and-numeric.md:45`, `:49` |
| Tax | ERP-determined tax values are marked not final; no example tax rate is supplied | `docs/contracts/billing/source-erp-and-issuance-obligations.md:61`; `monthly-settlement-schema.md:98` |
| Source examples | 1,160,000 (resale), 850,000 (DC) and 14,000 (AI) won were checked by the HB-15 DBA with Python Decimal against the original source | `docs/reviews/HB-15-full-planning/verification.md:39` |

## 2.5 Assumptions and unknowns

- **U1.** The inputs of the three source examples. They are not in the repository; HB-15 cites a local `.local/planning/source.txt` (`docs/reviews/HB-15-full-planning/findings.md:28`), which is absent on this machine (`.local` holds only `datasets`, `focus-*` entries, listed 2026-12-04).
- **U2.** SIM03: its text is not in the planning files (`docs/features/HB-196/plan.md:17`).
- **U3.** Screen specifications B04, B06, B07 and O03 for pricing: `docs/ui/screens` holds only B09, B10, B11, I04, M02, S02, S03, S04, S06, U01, U02 (listed 2026-12-04).
- **A1.** A normalize text field named by a binding identifies one provider usage across its corrections; normalize carries no charge identity of its own (`docs/handoff/2026-12-02-build-out-handoff.md` section 3, HB-09-D). The binding's statement is relied on, not verified.
- **A2.** HYB-207 step 9 may change `modules/pricingpolicy` as well as the server pricing commands (its R14 refuses proposals for unapproved formula revisions). Steps 6 and 7 are therefore sequenced after it.

# 3. Root defaults

**Delegation (F).** On 2026-12-03 the owner delegated pending build-out decisions to root ("go ahead; make the decisions that are needed", `docs/features/HYB-179/design.md:84`); root decides with conservative, changeable defaults and reports them. Here "conservative" means: hold or refuse rather than bill on an undecided reading; keep implemented and reviewed semantics; change no approved amount silently; two people for anything that sets a price. None closes D-03, which stays OPEN.

## 3.1 The four owner decisions of HB-204

| No. | Owner decision (HB-204 verification) | Root default, changeable | Evidence | How to change it |
| --- | --- | --- | --- | --- |
| R1 | Charge types at launch | The seven HB-16 types, `basis_fee` (R6) and `formula` (under HYB-207's own gate). Installation setting `rating_types` (an allowlist, default all nine) narrows them; a proposal using a type outside it is refused `invalid_request` (`spec`) | HB-16 names all seven (`planning-reconciliation.json:435-460`); each is implemented and tested (`docs/features/HB-204/verification.md:10`); AR-01 needs the fee on a basis | Setting change, recorded in the journal; existing approved policies keep rating; new proposals are checked |
| R2 | How discounts stack | **At most one discount per rule** in server-approved policies (setting `rating_discounts_per_rule`, default 1, range 1 to the policy's limit). With one discount every reading of stacking gives the same amount. Raising the setting enables the module's sequential stacking on what is left, before the bounds (`docs/features/HB-204/plan.md:60`); additive stacking would bill less and is not implemented | Stacking is undecided (`planning-reconciliation.json` HB-16 remaining decision; `HB-204/verification.md` provisional choices) | Owner chooses stacking; a raise of the setting or a new algorithm label |
| R3 | Digits of amounts and quantities, rounding mode | **No installation default.** Each policy states quantum and mode, as today (`HB-204/plan.md:38-44`); the server additionally refuses a policy whose currency is not in `fx_currency_quanta` or whose quantum differs from it (`apps/api/server/fxsettings.go:12`: KRW 1, JPY 1, USD 0.01, EUR 0.01); profile digits stay within 1 to 80 (`modules/pricingpolicy/shape.go:85`); quantities are read at the policy profile's input scale. An approved policy whose quantum no longer matches the table after a change of `fx_currency_quanta` is refused at capture (`prerequisite_failed`, naming the setting) until a new version is approved. The sample policy uses `half_even` (`apps/api/server/candidateseed.go:80`) | The numeric contract forbids a universal scale or mode (`claim-and-numeric.md:45`, `:49`); one table already governs currency quanta (HYB-209 R7) | Owner names D-03 values; table or policy changes |
| R4 | Meaning of the precedence levels | Order **SKU, service, contract, group, default**. `contract`: a rule without key in the contract's policy that applies to every line of the contract not matched at SKU or service level. `group`: unchanged from HB-204, a group the line names. The requirement's "explicit group template" is a template source (R5) that may supply only `group` and `default` rules. The first matching rule wins; rules are never combined | Requirement order (`HB-204/plan.md:16`); HB-204 recorded its reading of `group` as an assumption (`:30`, `:86`); keeping it preserves pins | Owner reading; a new level or a changed source rule is a public-contract change |

## 3.2 Further root defaults

| No. | Root default (2026-12-04), changeable | Reason | Evidence | How to change it |
| --- | --- | --- | --- | --- |
| R5 | **Sources compose at approval, never at rating.** A contract policy may name one approved template of its workspace by identifier and digest. The proposal copies the template's `group` and `default` rules that the contract policy does not define at the same level and key, labels each rule's `Source` (`contract` or `template`), and the composed policy is what is digested, approved and rated. A template with a rule at another level is refused. A new template version changes no approved policy: contract policies composed from the old version keep rating until they are revoked or superseded, and a recomposition is a new proposal through two people. A **revoked** template makes every contract policy composed from it non-capturable (`prerequisite_failed`) until a recomposed policy is approved | No silent price change; one policy per capture keeps RATE01 reproducible; same pattern as HYB-207 R14 | HB-23 renewed approval (`planning-reconciliation.json:619-638`) | Owner may ask for automatic recomposition with re-approval |
| R6 | **Fee on a basis (AR-01)** as a new type `basis_fee`, **allowed only on the `direct` path** (refused under `resale`, owner question OQ4): the fee is the rule's rate times the net sum of the costs of the lines of the rule's declared basis classes; those lines are listed in `Result.Basis` and are never charged or excluded. Only `csp_usage` may be a basis class. A net basis below zero holds the rule (`negative_basis`); an unknown cost holds it; discounts and bounds apply as for other types; the fee is a rule-level charge of kind `basis_fee` and counts as a service fee | Charges the management fee without charging the CSP usage again; a negative net basis is a credit question for the owner, so it holds | `HB-204/plan.md:19`, `:30`; `monthly-settlement-schema.md:121`; the capture refusal at `approvalproducer.go:191` | Owner on fees over negative bases |
| R7 | **Flat inclusions (AR-10).** A flat rule may list `Includes` (level `sku` or `service` and a key). Lines matching an inclusion are covered by that flat rule whatever more specific rule exists; a policy that also has a rule at the same level and key is refused (`inclusion_overlap`). Inclusions are unlimited in quantity; a limited allowance is a `unit_price` with an included quantity. Without `Includes` a flat rule covers what the precedence gives it, as today | Precedence alone lets a more specific rule charge usage a fixed fee includes; refusing the overlap matches `modules/components` (`types.go:49`) | `HB-219/plan.md:16-20` | Owner on limited inclusions |
| R8 | **Aliases and sellable outcomes (AR-04).** A policy may carry `Aliases` (alias, canonical SKU key, `[From, To)` days); a line's SKU that is an alias is replaced by its canonical key before precedence when one alias entry covers the whole capture period, else the line is excluded `alias_not_effective`. Overlapping entries for one alias are refused. Alias boundaries (`From`, `To`) must be first days of billing periods of the contract cycle in force (checked at propose and at approve through the contract reference port, R13). A line may carry an `Outcome`; a policy may carry `Sellable` outcomes. **There is no default:** when the binding names an outcome field, the approved policy must carry an explicit non-empty `Sellable`, else the capture is refused `prerequisite_failed`; a line whose outcome is not in `Sellable` is listed in `Result.NotSold` and not charged | The alias and the status decision are explicit and approved with the policy; an out-of-window alias bills nothing; which AI statuses may be sold is the owner's (OQ1) | `HB-196/plan.md:19`, `:64`; `monthly-settlement-schema.md:122` | Owner names sellable statuses per contract |
| R9 | **Price validity (AR-04).** A rule may carry `From` and `To` (days); several rules may share a level and key when their windows do not overlap. Window boundaries must be first days of billing periods of the contract cycle in force (checked at propose and at approve, R13). A capture is rated with its period (`RateIn`); the rule whose window contains the whole period applies. When a level and key match but no window contains the whole period, the line is excluded `price_not_effective`; it never falls through to a less specific rule. `Rate` refuses a policy with windows or aliases (`ErrInvalid`) | No silent fallback to another price; a straddled period bills nothing until the owner splits it | `HB-196/plan.md:19` | Owner may allow period splits by validity |
| R10 | **Netting of one usage before rating.** A line may carry `Usage`. After alias mapping (R8), lines with the same usage key are netted into one before precedence: costs and quantities summed exactly; class, SKU, service, group, unit, currency and outcome must agree (else `ErrInvalid`); the representative is the line with the smallest identifier and the others are listed in `Result.Netted`. A net quantity below zero holds the rule (`negative_net`). On the server a binding names its usage field; **a capture whose binding names none is refused `prerequisite_failed` when the result has any `passed_at_cost` charge** | 100 and −100 for one usage under a markup now rate to 0; without a usage key a credit cannot be told from a correction | `HB-204/plan.md:86`; A1 | Owner on usage identity (HB-09-D) |
| R11 | **One rule for a fixed fee prorated in contracts and flat in rating.** A periodic fixed fee is charged only by a rating `flat` (or `basis_fee`) rule; `modules/contracts` computes no money (`docs/features/HYB-179/design.md:115`) and `ProrateAt` has rating capture as its only future caller. Until the HYB-179 conditions for HYB-205 hold (persisted capture state; policy `from` after the last issued period; approved corrections for periods captured in advance, `HYB-179/review.md:89`), a partial period stays refused (`candidatelifecycle.go:67`): a flat fee is charged only for a whole active billing period and never prorated. Unbilled partial periods wait; nothing is written off. **A flat rule with no matched line in the period is not charged** (HB-204 behaviour, residual recorded in step 4); step 8a makes it visible, either by refusing the capture `prerequisite_failed` or by reporting the rule in the result through a new `omitempty` member, never by silent omission (OQ10a) | One path, no double charge; the conditions need persistence that does not exist | `HYB-179/design.md:100` (R13) | Follow-up F2 |
| R12 | **Billing period.** A capture's `[From, To)` must be exactly one billing period of the contract's cycle in force on `From`, read through the contract reference port (`apps/api/server/contractrefs.go:26`). A contract whose cycle in force is `quarterly` (HYB-179 R17) is refused `prerequisite_failed` (R23) | Prevents missed or doubled money across periods (REV01 money side) | `HYB-179/verification.md:95` | Owner on billing anchors |
| R13 | **Pricing policies and templates: versions and persistence.** A record has a family and a version number; a new version names the version it supersedes and its `From`, which must be after today (UTC) and the first day of a billing period of the contract cycle in force; both are checked at propose and **again at approve** through the contract reference port; on approval the superseded version's `To` becomes that `From`. Approval stays two-person under the existing gate actions. **Revoke** keeps today's meaning: a revoked version always refuses capture and re-rating. Only a **superseded** version keeps resolving, for periods inside its shortened window (HYB-207 R25). Everything is journaled (section 4.8) | Survives restart; no retroactive price; versions, windows and aliases align with billing periods, so no period is priced by two versions; the supersession is atomic, so no gap and no overlap | `registry.go:108`, `:136-141`; HYB-179 policy `from` rule (`HYB-179/review.md:38`) | Owner may allow same-day versions |
| R14 | **Capture bindings by command, two-person, split in two.** The durable **binding mapping** is a module-level type in `modules/pricingpolicy` (not the server's `normalizedBinding`) and carries the **source scope** as today's binding does: provider, source version, mapping revision and the provider account scope or scopes (`approvalnormalized.go:302-305`, `candidatecapture.go:119-120`), plus normalize fields, class map, usage and outcome fields, contract and billing profile. Assigning accounts to a contract therefore needs two people. It is proposed and approved like a policy under the same gate actions and journaled with them. **At most one approved mapping is in force** per workspace, contract and billing profile for a period; a change is a new version with period-aligned supersession (R13), and a second mapping overlapping an approved one is refused at approve. A provider account scope belongs to at most one approved mapping in force per workspace and period, across all contracts and billing profiles; an overlap is refused at approve. The **per-period link** (`charge_link.record`: contract, run, period) is single-person by a holder of `UsePricingPolicy`, in the session workspace, and **never selects between mappings**: it is accepted only when the run is closed and counted-effective, its provider, account scope, source version and mapping revision equal the in-force mapping's, and its window equals one billing period of the contract's cycle in force. Links are immutable and journaled; a relink of the same contract and period is refused `revision_conflict` while a live candidate exists, and as a backstop `charge_link.record` refuses a run already linked to another contract for that period with `revision_conflict`. A `charge_binding.prepare` dry run is provided, as for policies | A binding decides whose usage is charged to which customer and as what class; it is as financial as a policy. Without the scope in the mapping one person could bill one customer for another's usage, choose a mapping to change the amount, or under-bill by omitting a link | `candidatecapture.go:33`; `approvalnormalized.go:222-270`, `:302-305`; `candidatecapture.go:119-120` | — |
| R15 | **Charges to billing (W-21).** Captured charges continue through charge approval, ERP final and issuance; those gates accept v10 (step 8b). Toward `modules/claims` HYB-205 adds only a read-only claim projection `claimable[]` with the members and row rules of [the HYB-215 design](../HYB-215/design.md) 4.2; it reserves nothing. HYB-215 consumes it. F5 must not lift R23 before HYB-215 step 6a claims usage lines and rule-level charges | One owner per ledger write; claims has no caller yet | HYB-215 design 4.2 (keys and units, R2 there) | HYB-215 design changes |
| R16 | **Taxes.** Rating computes net amounts only; tax stays the ERP result's (`financialerpresultpacket.go:91`) and is marked not final where the ERP determines it | No tax rate or rule is supplied | `source-erp-and-issuance-obligations.md:61`; `monthly-settlement-schema.md:98` | Owner tax policy; a later ticket |
| R17 | **Manual adjustments (AR-07)** are not built in HYB-205: a correction before issue is a recapture with a new candidate and a new charge approval; nothing edits a candidate. Drafting through `modules/adjustments` is follow-up F1 | The register's integration layer, stage prerequisites and persistence belong to HYB-225 | `HB-222/verification.md:107-117`; HYB-225 scope | F1 |
| R18 | **Rights and confinement.** No new action: templates and bindings use `ProposePricingPolicy`, `ApprovePricingPolicy`, `RevokePricingPolicy`; capture `UsePricingPolicy`; reads `ViewCost` with the evidence field. Commands stay in the sample installation, boot workspace and human sessions (`pricingpolicyauthority.go:37`); setting `pricing_workspaces` default 1 | Same people already set prices; smallest surface | HYB-207 R18 | Per-workspace rights with HYB-193 Q2 |
| R19 | **Screens are not in HYB-205.** Follow-up F3 with the `ui-designer` role once specifications exist (U3) | AGENTS: missing inputs stop dependent work | U3 | F3 |
| R20 | **Source examples.** Step 9 runs only when the inputs of the three examples are supplied as a synthetic fixture with their source locators (owner or root from the authorized local source); otherwise the step records NOT_RUN and the ticket can close with that residual | No invented inputs | U1; `HB-15-full-planning/verification.md:39` | Owner supplies inputs |
| R21 | **Candidate v10.** Schema `hb_charge_candidate_v10` is used only when a capture carries any HYB-205 member; it contains the v9 members (or v8 or v7 ones as applicable) plus the new ones; `candidateSchema` tests v10 first; v5 to v9 bytes unchanged | Same rule as HYB-207 v8 and HYB-209 v9 | `approvalproducer.go:239-247` | — |
| R22 | **No write-off.** An excluded line, held rule, out-of-window price or alias, or refused partial period refuses the capture and leaves the usage unbilled and visible; retention never removes it. A credit that holds (`negative_net`, or `negative_basis` from a prior-period reversal) also refuses the capture; resolving it is a residual owned by F1 | As HYB-207 R25 and HYB-209 R23 | — | Owner decision |
| R23 | **One live candidate per workspace, contract and billing period.** A second capture for the same key is refused (`revision_conflict`) until the first is revoked or superseded. Captures of a contract with more than one normalize run in the period, or with a `quarterly` cycle, are refused `prerequisite_failed`. Runs are counted from approved data: the in-force mapping's approved account scopes and the normalize runs effective for the period, never from recorded links. Residual and follow-up F5 | Prevents doubled money for one period (REV01) without a multi-run or quarterly aggregation rule, which is undecided | `candidatelifecycle.go:67`; SP-07 (`docs/contracts/billing/source-pricing-and-cost-obligations.md:108`) | Owner on multi-run and quarterly billing (OQ3) |

# 4. Model

## 4.1 Netting (D, step 1)

- `rating.Line.Usage string` (`json:",omitempty"`), a valid identifier.
- After alias mapping (4.5) and before eligibility and precedence, `Rate` groups lines by `Usage`; a group of two or more must agree on class, SKU, service, group, unit, currency and outcome (`ErrInvalid` otherwise). Costs add exactly; an unknown cost or quantity in any member makes the sum unknown. The representative keeps its identifier and carries the sums; the others appear once in `Result.Netted{Line, Into}` (`omitempty`), ordered by line.
- A net quantity below zero holds the representative's rule with trace step `held` and reason `negative_net`. A net cost below zero is a credit as in HB-204. Quantities below zero are allowed only on lines with a usage key.
- Properties: splitting a usage into a cost and its reversal plus a remainder gives the result of the remainder alone; order independence holds.

## 4.2 Contract level and template composition (D, step 2)

- `Level` gains `contract` (no key), ranked after `service` and before `group`; `Compiled.match` tries SKU, service, contract, group, default. At most one `contract` rule; flat is allowed at `contract` level (it is not the default).
- `Rule.Source string` (`omitempty`): empty, `contract` or `template`, a label repeated in the trace header step `source` when present.
- `rating.Compose(contract Policy, template Policy) (Policy, error)`: pure; refuses a template rule at a level other than `group` or `default`, a currency, quantum, mode, cost basis or path that differs, and a rule identifier that collides; adds template rules whose level and key the contract does not define; the result is ordered by rule identifier. The server records the template's identifier, version and digest in the policy record (4.6), not in `rating.Policy`.

## 4.3 Fee on a basis (D, step 3)

- Type `basis_fee`, refused at compile unless the path is `direct`, with `Rate` (at least 0) and `BasisClasses []Class` (`omitempty`, at least one, no `service_fee`); keyed at any level; not combinable with `Includes`.
- Eligibility test: a line whose class is in its rule's `BasisClasses` passes the class test even though the direct path does not charge that class; the only allowed basis class is `csp_usage` (refused at compile otherwise).
- Base: the rate times the net sum of the basis lines' costs, as an exact fraction rounded once; a net sum below zero holds the rule (`negative_basis`); a line of the rule outside `BasisClasses` is excluded `class_not_eligible` as before. Discounts and bounds follow. Charges: one `basis_fee` charge of the rule (no line) when not zero, then discounts, minimum and maximum as today; `Result.Basis{Line, Rule}` lists every basis line. Trace steps `basis_costs`, `base`, `base_amount`, then as HB-204 N6.
- Example (acceptance): direct path, CSP usage lines 600,000 and 400,000 KRW, quantum 1, rate 0.1: fee 100,000; both lines in `Basis`; no exclusion; capture accepted.

## 4.4 Flat inclusions (D, step 4)

- `Rule.Includes []Inclusion{Level, Key}` (`omitempty`), only on `flat` rules, levels `sku` and `service`, unique across the policy.
- Compile refuses `inclusion_overlap` (as `ErrInvalid`, with a fixed finding in the server refusal) when any other rule has the same level and key, or two flat rules include the same key.
- `match` first checks inclusions (SKU, then service), then the precedence. Included lines are `Covered` by the flat rule.

## 4.5 Aliases, outcomes and price validity (D, steps 5a and 5b)

- `Policy.Aliases []Alias{Alias, Key, From, To}` and `Policy.Sellable []string` (`omitempty`); `Line.Outcome string` (`omitempty`, closed list `succeeded`, `failed`, `cancelled`, `stream_incomplete`, the HB-196 assumed names).
- `Rule.From`, `Rule.To` (`omitempty`, `YYYY-MM-DD`, `From` before `To`, either may be empty for open).
- `(*Compiled).RateIn(period Period, lines []Line)` with `Period{From, To}` days. Order of tests per line: alias (`alias_not_effective`), netting (4.1), outcome (`NotSold`), class, inclusion, precedence with windows (`price_not_effective`), then as HB-204. `Rate(lines)` is `RateIn` with no period and refuses a policy with windows or aliases.
- Exclusion reasons are appended after HB-204's in the counted order: `alias_not_effective`, `price_not_effective`, then `rule_held` last.

## 4.6 Pricing registry v2 (D, steps 6a and 6b)

- `pricingpolicy.Record` gains `Family`, `Number` (version, from 1), `Supersedes` (identifier and digest), `Template` (identifier, number and digest) and `Kind` (`policy`, `template`, `binding`), all `omitzero`; templates have a workspace-only scope; bindings use a module-level `BindingMapping` type (provider, source version, mapping revision, account scopes, fields, class map, usage and outcome fields, contract, billing profile) with families, versions and period-aligned supersession as policies (R13), at most one approved per workspace, contract and billing profile for any period (checked at approve). A provider account scope belongs to at most one approved mapping in force per workspace and period, across all contracts and billing profiles; an overlap is refused at approve. Per-mapping checks: per-period links are an immutable `BindingLink` (contract, mapping version resolved for the period, run, period). `RecordLink` takes the run's facts from the server (closed, counted-effective, provider, account scope, source version, mapping revision, window) and refuses any that differ from the in-force mapping or a window that is not one billing period; a second link for the same contract and period is refused `ErrConflict` while the server reports a live candidate, and a run already linked to another contract for that period is refused `ErrConflict` (`revision_conflict` on the server).
- Propose: the composed policy (4.2) is validated with `ValidateSpec` and the R1 to R3 guards passed by the server as a recorded `Guards{Types, Discounts, Quanta}`; a version proposal names the approved version it supersedes and a `From` after today that is the first day of a billing period; rule windows and alias boundaries must also be period starts (the server passes the cycle from the contract reference port); a template must be approved and of the same workspace.
- Approve: two-person as today; the after-today and period-start checks run again against the approver's day and the cycle then in force; for a version, the superseded record's `To` becomes the new `From` in the same operation; the overlap rule (`registry.go:136-141`) then holds by construction. `Resolve` refuses a revoked version always and a superseded version for periods outside its shortened window.
- `Op` and `Restore(ops)` as in HYB-207 4.6: each write yields an `Op` with sequence and recorded time; replay on a fresh registry with the recorded clock and guards must give equal records.

## 4.7 Capture and billing use (D, steps 8a and 8b)

- Binding members `Usage` and `Outcome` name normalize text fields (`omitempty`); `prepareEvidenceInputLocked` fills `Line.Usage` and `Line.Outcome` from them, maps aliases through the policy, and rates with `RateIn` over the capture period.
- Before rating: R12 period check through the contract reference port, the R23 one-capture, single-run and monthly-cycle checks, the R8 `Sellable` check and the R3 quantum check; after rating: refusal when any line is excluded or rule held (unchanged), and the R10 check.
- `chargeInput` gains `Period`, `Template` and `Binding` references (`omitempty`); envelope schema v10 (R21). The charge subject amount remains `Result.Total` in the policy currency (or the converted total under HYB-209).
- Re-rating paths (`financialsubject.go:125-143`, `evidencerestrict.go:118`, `rateCandidateInput`) rebuild the input from the recorded policy version and binding in any state that existed at capture, check digests, and compare results; a revoked version always answers `errCandidateConflict`; a superseded version keeps resolving when its shortened window still contains the capture period, else `errCandidateConflict`. The formula impact (`formulaimpactrun.go:159`) rates v10 inputs the same way.
- The issuance source and preservation seal accept v10 (`financialissuancesource.go:66`, `preservationseal.go:17`) through one schema-set helper shared with HYB-207 and HYB-209 if either has introduced one.
- Claim projection (read-only, R15): `GET /api/v1/charge-candidates/{id}` detail gains `claimable[]` with the HYB-215 design 4.2 members (`row`, `contract`, `rule`, `component`, `instance`, `mode`, `start`, `end`, `source`, `fingerprint`, `cap_quantity`, `cap_amount`, `quantity`, `amount`, `credit`, `currency`, `state`); no write to `modules/claims`. Rows: one `source` row per line with a line-level charge, whose amounts sum to the net costs of the claimed lines; one rule-level row per rule (`interval` mode on the rule-level scope `<instance>.rule`) for every rule whose terms include `flat`, `basis_fee`, a minimum, a maximum or a discount and every fee rule, whose signed amount equals the rule's rule-level charges plus, for a fee rule, its fee lines' charges, written even at 0 and carrying `credit` when negative; fee lines produce no usage row; `Netted` absorbed lines are not claimed (the representative line claims the net); `Covered` lines under a flat fee are not claimed as sources (the flat rule's interval row claims the period); `Basis` lines are not claimed; `NotSold` lines are not claimed; a credit usage row (negative net cost) is `unmapped`.

## 4.8 Persistence and settings (D, steps 7a and 7b)

- `<data>/pricing/journal.jsonl` through `modules/appendjournal`: a `settings` record first and on change, then one `command` record `{actor, reason, op}` per successful write; recorder before memory; a failed append stops writes (503); replay with recorded settings and guards; a corrupt or settings-less journal is `ErrConfig` (HYB-179 and HYB-207 pattern). Encodings pinned in `pricingjournal_format_test.go`. Measured maximum record sizes are recorded in step 7a; a policy record is bounded by `pricingpolicy.MaxBytes` (1 MiB, `types.go:29`).
- Settings (installation, `AccessSetting`, 0 means default): `pricing_workspaces` 1 to 4,096 (1); `pricing_records` per workspace 1 to 100,000 (1,000, the constant in `candidatepricing.go:104`); `pricing_versions` per family 1 to 9,999 (100); `rating_types` (all nine); `rating_discounts_per_rule` 1 to 1,000 (1); `pricing_journal_mib` 1 to 1,024 (256); `pricing_journal_reserve_mib` 1 to 1,024 (16), usable by revocations only.
- Charge candidates stay in memory (residual, follow-up F4).

## 4.9 Commands, rights and reads (D)

| Command | Right | Mutating | Trust hold |
| --- | --- | --- | --- |
| `pricing_policy.propose` gains optional `template`, `template_digest`, `supersedes`, `supersedes_digest`, `from` | `ProposePricingPolicy` | yes | unchanged (refuse) |
| `pricing_template.prepare`, `.inspect` | `ViewCost` with evidence field | no | allow |
| `pricing_template.propose`, `.approve` | `ProposePricingPolicy`, `ApprovePricingPolicy` | yes | refuse |
| `pricing_template.revoke` | `RevokePricingPolicy` | yes | allow (reduces) |
| `charge_binding.propose`, `.approve` | `ProposePricingPolicy`, `ApprovePricingPolicy` | yes | refuse |
| `charge_binding.revoke` | `RevokePricingPolicy` | yes | allow (reduces) |
| `charge_binding.prepare`, `.inspect` | `ViewCost` with evidence field | no | allow |
| `charge_link.record` (mapping, run, period) | `UsePricingPolicy` | yes | refuse |

Every mutating command has a rationale and step-up; refusal codes are the bare existing ones (`invalid_request`, `not_found`, `permission_denied`, `self_approval_denied`, `evidence_stale`, `revision_conflict`, `prerequisite_failed`, `limit_exceeded`, `unsupported_capability`). Reads (`x-reads`, `ViewCost` with the evidence field): `GET /api/v1/pricing-policies` and `/{id}` (family, versions, source of each rule, template reference, current target), `GET /api/v1/pricing-templates` and `/{id}`, `GET /api/v1/charge-bindings` and `/{id}`. Under versions, `pricing_policy.revoke` revokes one version (it refuses capture and re-rating from then on) and never reopens the version it superseded; `pricing_policy.inspect` reports the family, the version's state (`pending`, `approved`, `superseded` with its shortened `To`, `revoked`) and the current target. The command and trust-hold pins move by eleven.

# 5. Tenant boundaries (D)

- Every policy, template, binding, candidate and journal record carries the session workspace; no command takes a workspace or actor field. Commands run only in the boot workspace of a sample installation (R18); `pricing_workspaces` bounds the registry.
- A template or binding of another workspace and a missing one answer the same `not_found` with identical bodies, for commands and reads; composition and capture resolve only within the session workspace; tests compare bytes.
- The claim projection reads only the session workspace's candidates.
- Policies, templates and bindings hold identifiers, codes and numbers only; logs hold identifiers. Fixtures are synthetic.

# 6. Public contract (D)

- `modules/rating`: level `contract`; type `basis_fee`; members `Rule.Source`, `Rule.Includes`, `Rule.BasisClasses`, `Rule.From`, `Rule.To`, `Policy.Aliases`, `Policy.Sellable`, `Line.Usage`, `Line.Outcome`, `Result.Basis`, `Result.NotSold`, `Result.Netted`, all `omitempty`; charge kind `basis_fee`; reasons `alias_not_effective`, `price_not_effective`; holds `negative_basis`, `negative_net`; trace steps `source`, `basis_costs`; functions `Compose` and `RateIn`. The algorithm label stays `rating_v1`; a new label is not needed because every new behaviour is reached only through new members.
- `modules/pricingpolicy`: record members of 4.6, `Op`, `Restore`, guards.
- Server: eleven new commands (including `charge_binding.prepare` and `charge_link.record`), five new fields on `pricing_policy.propose`, six reads, seven settings, the pricing journal format, candidate schema v10 and `claimable[]` (members fixed by the HYB-215 design 4.2).
- Capture behaviour changes for new captures: a credit without a usage field refuses (R10); the period must be one monthly billing period (R12); one live candidate per contract and period, single run only (R23); an outcome field needs an explicit `Sellable` (R8); a quantum that no longer matches `fx_currency_quanta` refuses (R3); a revoked template blocks its composed policies (R5).
- Refusal finding `inclusion_overlap` on proposal (R7).
- Meaning of `pricing_policy.revoke` and `.inspect` under versions (4.9).
- Target currency (HYB-209 step 8a, recorded by step 7a): the proposal `Target.Currency` is the source cost currency of the scope's captured source runs (`scopeSourceCurrency`), falling back to the billing-profile currency when the scope has none, and the target is invalid when the runs carry more than one currency. A policy's currency must equal it at proposal and again at approval, both through `candidatePricingTargets.Current`; the journal stores the target from the proposal operation, so a restart never recomputes it.
- Unchanged: every existing rating result, candidate envelope v5 to v9, approvals subject and command.

# 7. Steps

Each step is one branch and one PR from `origin/main`, keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green (server suite alone with `-timeout 40m`), keeps files under 1,500 lines, records its review in `docs/features/HYB-205/review.md`, and is merged after its review passes and blocking findings are re-reviewed. Every module step keeps the rating result pins unchanged and adds properties against the `math/big.Rat` reference model of `modules/rating/property_test.go`.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Netting of one usage: `Line.Usage`, `Result.Netted`, `negative_net` | ~700 | financial | — |
| 2 | Level `contract`, `Rule.Source`, `Compose` | ~900 | financial, public contract | 1 |
| 3 | Type `basis_fee`, `Result.Basis` (AR-01) | ~900 | financial | 2 |
| 4 | Flat `Includes`, `inclusion_overlap` (AR-10) | ~600 | financial | 2 |
| 5a | Aliases and sellable outcomes, `Result.NotSold` (AR-04) | ~900 | financial, public contract | 1 |
| 5b | Price windows and `RateIn` (AR-04) | ~900 | financial, public contract | 5a |
| 6a | Pricing registry v2 rules: families, versions, supersession, templates, bindings, guards | ~1,200 | financial, tenant, DBA | 2, 3, 4, 5b; HYB-207 step 9 merged (A2) |
| 6b | Registry `Op` and `Restore`, format pins | ~900 | DBA | 6a |
| 7a | Server settings, pricing journal and replay, template commands, `pricing_policy.propose` fields | ~1,300 | tenant, DBA, public contract, security | 6b; HYB-209 step 8 merged |
| 7b | Binding mapping and link commands, reads, trust-hold and command pins | ~1,200 | tenant, public contract, security | 7a; HYB-209 step 8 merged |
| 8a | Capture: binding usage and outcome, aliases, `RateIn` with the period, R3, R8, R10, R12 and R23 checks, candidate v10 | ~1,300 | financial, tenant, public contract, DBA | 7b; HYB-209 step 8 merged |
| 8b | Re-rating paths (including `formulaimpactrun.go`), charge subject, issuance source and seal accepting v10, claim projection read | ~1,100 | financial, tenant, public contract | 8a; HYB-209 step 9 merged; HYB-215 design approved |
| 9 | The source's three examples (R20) | ~300 | financial, DBA | 8b; inputs supplied |
| 10 | Independent QA and DBA verification | ~500 of records | QA, DBA (read-only, separate from author) | 8b (and 9 when run) |

No step needs the `ui-designer` role (R19).

## 7.1 Step 1. Netting (financial)

**Allowed files.** `modules/rating/{types.go, rate.go, compile.go as needed}`, new `modules/rating/net.go`, `modules/rating/{net_test.go, rate_test.go, property_test.go, result_pin_test.go}`, `docs/features/HYB-205/review.md`.

**Acceptance.** 100 and −100 for one usage under markup 20% and target margin 20% give 0 and 0; 100, −100 and 30 give 36 and 37.5 rounded per the policy; disagreeing members refused `ErrInvalid`; an unknown member makes the net unknown and holds as HB-204; net quantity below zero holds `negative_net`; a negative quantity without a usage key refused; `Netted` ordered and every line appears once; pins unchanged; property: a usage split into a cost, its reversal and the remainder rates like the remainder alone; order independence; mutation run summarised in `review.md`.

## 7.2 Steps 2 to 5b. Rating extensions (financial; 2, 5a and 5b also public contract)

**Allowed files.** `modules/rating/*` only, `docs/features/HYB-205/review.md`. One new source file per capability (`compose.go`, `basis.go`, `include.go`, `alias.go`, `window.go`), each under 1,500 lines.

- **2.** A line named by SKU, service, contract, group and default rules takes each in turn as rules are removed; a second `contract` rule refused; `Compose` refuses a template rule at SKU, service or contract level, a different currency, quantum, mode, cost basis or path, and a colliding identifier; the contract wins at the same level and key; the trace shows `source`; a policy without `Source` prints as before.
- **3.** The example of 4.3; `basis_fee` under resale refused; a net basis below zero held; a credit and a cost netted in the basis; `service_fee` as basis refused; a basis class other than `csp_usage` refused; a minimum and a maximum on a fee; the `Basis` list; the capture-level invariant that a result with basis lines and no exclusion has `NoRuleHeld`.
- **4.** A flat rule including service `power` with a SKU rule for a power SKU: the SKU line is covered; a policy with a `service:power` rule beside the inclusion refused; two flat rules including one key refused; AUD-AR-10 rating half as a literal case.
- **5a.** An alias valid for the whole period maps; one ending mid-period excludes `alias_not_effective`; overlapping alias entries refused; outcomes outside `Sellable` listed `NotSold`; a policy selling `failed` charges it; lines without outcome unaffected; an alias applied before netting, so an alias and its canonical SKU under one usage key net.
- **5b.** Two windows of one SKU rule, a period in each and one straddling (`price_not_effective`, no fall-through to the service rule); `Rate` refusing windows or aliases; `RateIn` with no windows equal to `Rate` (pins); a denominator of 1,000,000 with a token price (AUD-AR-04 rating half).

## 7.3 Steps 6a and 6b. Pricing registry v2 (financial, tenant and DBA; 6b DBA)

**Allowed files.** `modules/pricingpolicy/*`, `docs/features/HYB-205/review.md`. No server file.

**Acceptance.** Every refusal of 4.6 with its error and order; composition stored and digested; a template of another workspace `ErrNotFound`; a version with `From` today or earlier refused, at propose and at approve (a proposal made yesterday for today refused at approve); a version `From`, rule window boundary or alias boundary that is not the first day of a billing period refused at propose and at approve; approval of a version moves the superseded `To` atomically and a capture interval spanning the change is refused by `Resolve`; proposer approving refused; revocation of the active version stops `Resolve` for every period; a superseded version resolves for a period inside its shortened window and refuses one outside it; a revoked template makes its composed policies refuse; guards refuse an excluded type, two discounts with the default setting and a quantum differing from the table; `Op` encoding pinned; `Restore` equal to live state over 4,000 seeded histories; a v1 record (no new members) keeps its digest.

## 7.4 Steps 7a and 7b. Server foundation (tenant, DBA, public contract and security)

**Allowed files (7a).** `apps/api/server/pricingpolicycommands.go`, `pricingpolicyjson.go`, `pricingpolicyauthority.go`, `candidatepricing.go` (`newPricingPolicies` only), new `pricingjournal.go`, `pricingsettings.go`, `pricingtemplatecommands.go`, their tests, `trusthold.go`, `server.go` (wiring), the command-count and trust-hold pins, `docs/features/HYB-205/review.md`. **(7b)** new `chargebindingcommands.go` (mapping propose, approve, revoke, prepare, inspect; `charge_link.record`, which reads the run from `modules/normalize` in the session workspace and checks it is closed and counted-effective through `normalize.Effective`), `pricingreads.go`, their tests, `candidatecapture.go` (`retainCaptureBindingLocked` called from the approved binding), `candidateseed.go`, `boundary.go` (reads), OpenAPI pins.

**Acceptance.** Settings at bounds, out of range and 0; restart with every record kind; over-maximum record refused before append; the reserve admits a revocation and refuses a proposal; truncated last record; settings change recorded; another workspace byte-identical `not_found`; `sample-admin-3` and non-grantees refused; an API client and the assistant refused; a binding approved by its proposer refused; the seed creates its binding through the same approval path and boots identically twice; `-race` on concurrent proposals. Binding (7b): a link to a run under an account scope the mapping does not hold refused; a run whose mapping revision or source version differs refused; a run that is not closed or not counted-effective refused; a run window that is not one billing period refused; a second mapping for the same contract, billing profile and period refused at approve; a second mapping of another contract claiming the same account for an overlapping period refused at approve; linking one run to two contracts refused `revision_conflict`; a mapping version superseding from a period start resolves for later periods only; a relink of the same contract and period refused `revision_conflict` while a candidate is live and accepted after it is revoked; links survive restart unchanged; another workspace's mapping or run gives an identical `not_found` body.

## 7.5 Steps 8a and 8b. Billing use (financial, tenant, public contract; 8a also DBA)

**Allowed files (8a).** `apps/api/server/approvalproducer.go` (`chargeInput`, `rateCandidateInput`, `candidateSchema`), `approvalnormalized.go` (`fields`, `prepareEvidenceInputLocked`), `candidatecapture.go`, `candidatepricing.go`, `candidatelifecycle.go`, their tests. **(8b)** `financialsubject.go`, `evidencerestrict.go`, `formulaimpactrun.go`, `financialissuancesource.go`, `preservationseal.go`, `candidateread.go`, their tests, OpenAPI pins.

**Acceptance (8a).** A direct contract with CSP usage and a fee on it is captured and the CSP lines are basis lines; a capture with a reversal and a usage field nets; without a usage field and with a credit, refused `prerequisite_failed`; a period that is not one billing period, or straddles a cycle change, refused; a quarterly contract refused `prerequisite_failed`; a contract with two normalize runs in the period refused `prerequisite_failed`; a second capture for the same workspace, contract and period refused `revision_conflict` and accepted after the first is revoked or superseded; a binding with an outcome field and a policy without `Sellable` refused `prerequisite_failed`; a second effective run under one of the mapping's account scopes that was never linked still triggers the R23 refusal; a capture whose link names a mapping version not in force for the period refused; a policy whose quantum no longer matches `fx_currency_quanta` refused naming the setting; a policy composed from a revoked template refused; a straddled price window and an expired alias refuse the capture; v10 used only with new members, v5 to v9 bytes unchanged, v10 not mistaken for v7, v8 or v9; a composed policy's template digest in the candidate; an approved flat rule with no matched line in the period refused `prerequisite_failed` or reported in the result, never silently omitted (R11).
**Acceptance (8b).** A v10 candidate passes charge approval, ERP final preparation and the issuance source; its re-rating uses the recorded policy version after a newer version is approved, while the period lies inside the superseded version's shortened window; a candidate whose period lies outside that window answers `errCandidateConflict`; a candidate of a revoked version always answers `errCandidateConflict`; the formula impact rates a v10 input like capture; `claimable[]` carries the HYB-215 4.2 members: usage rows sum to the net costs of the claimed lines, one rule-level row per rule equals that rule's rule-level charges plus its fee lines' charges, netted absorbed, covered, basis and not-sold lines produce no row, and a credit usage row is `unmapped`; another workspace's candidate is not found.

## 7.6 Step 9. Source examples (financial and DBA)

Runs only under R20. Allowed files: `modules/rating/source_examples_test.go`, the fixture under `modules/rating/testdata/`, `docs/features/HYB-205/review.md`. Acceptance: 1,160,000, 850,000 and 14,000 won reproduced from the supplied inputs with expected values recomputed independently by the DBA reviewer; the fixture records its source locator and is synthetic. Otherwise the step writes NOT_RUN with the missing inputs into `review.md`.

## 7.7 Step 10. Independent verification (QA and DBA, read-only)

QA plans and runs the acceptance of section 1 through commands, and at system level COM07 (120 against 125), RATE01 (same input and version, same bytes; a new version changes only later periods), AUD-AR-01, AUD-AR-04 and AUD-AR-10 for their rating halves, and the REV01 money side for whole periods. The DBA reviews the journal format, replay, record sizes, exact-money invariants of netting, the fee on a basis and composition, and capacity. Both are separate from the author; findings go to a correction step. SIM03 stays NOT_RUN (U2).

# 8. Sequencing against HYB-207 and HYB-209

| Shared file | HYB-207 | HYB-209 | HYB-205 |
| --- | --- | --- | --- |
| `modules/rating/*` | step 5 merged; steps 8 to 10 do not change it (`HYB-207/design.md` 7.8 to 7.10) | step 4 merged (reads `rating.Charge`); steps 6 to 9 do not change it | steps 1 to 5b, may start now |
| `modules/pricingpolicy/*` | step 9 (A2) | — | 6a, 6b after HYB-207 step 9 |
| `pricingpolicycommands.go` and the pricing-policy commands | step 9 | — | 7a after HYB-207 step 9 |
| `modules/approvals/*`, `financialpolicystage.go`, `financialauthority*` | step 8 (in progress, `/private/tmp/hyb2078`) | step 7 | not touched |
| `approvalproducer.go`, `approvalnormalized.go`, `candidatecapture.go`, `candidatepricing.go` | step 9 | step 8 | 8a after HYB-209 step 8 |
| `financialsubject.go`, `evidencerestrict.go` | step 9 | step 8 | 8b after HYB-209 step 8 |
| `financialissuancesource.go`, `preservationseal.go`, `formulaimpactrun.go` | step 9 (re-rating) | step 9 may (correction rate) | 8b after HYB-209 step 9 |
| `trusthold.go`, `server.go`, command-count pins | steps 8, 9 | steps 6, 7, 8, 9 | 7a, 7b after HYB-209 step 8; pins move additively |
| FX fetch files (`fx*.go`) | — | step 6 (in progress, `/private/tmp/hyb2096`) | not touched |

So: steps 1 to 5b run in parallel with HYB-207 steps 8 to 10 and HYB-209 steps 6 to 9; 6a waits for HYB-207 step 9 (A2); 7a, 7b and 8a wait for HYB-209 step 8; 8b waits for HYB-209 step 9. At most four active agents including root (`AGENTS.md`); one writer per file.

# 9. Proposed split (follow-up tickets, not created)

The ticket's scope is larger than one ticket of about ten steps. Root proposes keeping sections 4.1 to 4.9 in HYB-205 and filing the tickets below. They are not created by this design; **F1 to F5 must be created before HYB-205 closes**, and moving them out of scope is root-accepted pending the owner's confirmation (OQ5).

| Proposed ticket | Content | Depends on | Why apart |
| --- | --- | --- | --- |
| F1 W-16/W-23: AR-07 adjustment drafts over charge candidates | Server integration of `modules/adjustments` over unissued candidates; quantity entries recomputed through rating on the whole pool; fixed and target-total entries as difference lines; release as a new candidate under a new charge approval; journal; commands; AUD-AR-07 adjustment half | HYB-205 step 8b; HYB-225 stage prerequisites and integration layer | HYB-225 owns the register's integration layer (`HB-222/verification.md:107-117`) |
| F2 W-16/W-15: prorated fixed fees in partial periods | `ProrateAt` called by capture for flat rules; partial-period captures; corrections of periods captured in advance | F4; HYB-179 conditions (`HYB-179/review.md:89`) | Needs persisted capture and issued-period state (R11) |
| F3 W-16 screens: pricing policies, templates, bindings and capture results (B04, B06, B07, O03) | Screens with the `ui-designer` role and owner verification | Specifications (U3); HYB-205 step 7b | Specifications are missing (AGENTS missing-input rule) |
| F4 Persistence of charge candidates | Journal or store for candidates beyond 1,000 in memory (`approvalproducer.go:184`), replay of envelopes and digests | HYB-205 step 8a | Needed by F2 and by HYB-215 consumption; not a rating rule |
| F5 W-16: multi-run and quarterly billing periods | Aggregating several normalize runs into one capture; quarterly cycles; lifting the R23 refusals, which must not happen before HYB-215 step 6a claims usage lines and rule-level charges; SP-07 contract pools and allowances | Owner decision OQ3; F4; HYB-215 step 6a | Needs an aggregation rule and persisted candidates (R23) |

Taxes get no ticket until the owner supplies a tax policy (R16). Use from the claim ledger stays with HYB-215 (R15).

# 10. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| New rating members change pinned bytes | A changed amount or digest | `omitempty` everywhere; pins run in every step; v10 only with new members |
| Netting depends on a stated usage field (A1) | A wrong usage key nets two different usages | The binding is two-person (R14); members must agree on keys and class; DBA review |
| Refusing credits without a usage field (R10) | Some captures wait | Stated cost; bills less and stays visible (R22) |
| One discount per rule (R2) | Policies with combined discounts must combine them by hand | Setting raises the limit once the owner decides |
| Partial periods stay refused (R11) | Contracts starting or ending mid-period bill nothing for that period until F2 | Stated; nothing written off |
| Sequencing behind HYB-207 step 9 and HYB-209 steps 8 and 9 | Server steps wait | Module steps 1 to 5b proceed in parallel |
| Candidates in memory | Restart loses captured candidates | Residual F4 |
| Pricing commands only in sample installations | Not operable outside the sample seed | Residual as HYB-179 N7 and HYB-207 R18 |
| Quarterly and multi-run contracts refused (R23) | Those contracts bill nothing through capture until F5 | Stated; nothing written off |
| Period-aligned versions only (R13) | A mid-period price change waits for the next period | Stated; OQ2 |

# 11. Residuals and owner questions

**Residuals (not done by HYB-205).** AR-07 adjustments (F1); proration (F2); screens (F3); candidate persistence (F4); taxes (R16); reservation in `modules/claims` (HYB-215); the cross-module rule between rating flat rules and `modules/components` fixed fees, so one fee is not charged by both (HYB-220); the three source examples if their inputs stay missing; SIM03; credits that hold (`negative_net`, `negative_basis` from a prior-period reversal) and refuse the capture (F1); multi-run and quarterly periods (F5); SP-01 selling methods and savings basis (`docs/contracts/billing/source-pricing-and-cost-obligations.md:17`) and SP-07 contract pools and allowances (`:108`), neither delivered; per-workspace rights; operating systems other than macOS.

**Owner questions (open; each with the root default in force).**

| No. | Question | Root default in force | State |
| --- | --- | --- | --- |
| OQ1 | Which AI outcomes may be sold, per contract | No default: an outcome field requires an explicit non-empty `Sellable`, else the capture is refused (R8) | Open |
| OQ2 | Retroactive price changes and correction of past periods | Future-only, period-aligned versions, windows and aliases (R13, R9, R8); past periods only through F1. This default conflicts with the B04 binding expectation (B04 specification not available in this clone, U3); the owner decides | Open |
| OQ3 | Multi-run or quarterly billing | Refused `prerequisite_failed` (R23); F5 | Open |
| OQ4 | A management fee over a negative net basis; `basis_fee` under resale | Held (`negative_basis`); refused under resale (R6) | Open |
| OQ5 | Moving AR-07 adjustments, screens and taxes out of HYB-205 | Root-accepted (F1, F3, R16), pending owner confirmation | Open |
| OQ6 | Reading of the precedence and meaning of the group template | SKU, service, contract, group, default; template supplies group and default (R4, R5); kept open in the HYB-453 register | Open |
| OQ7 | Charge types at launch | All nine, narrowed by `rating_types` (R1) | Open |
| OQ8 | How discounts stack | One discount per rule; sequential if raised (R2) | Open |
| OQ9 | Digits and rounding mode | Per policy; quantum from the currency table (R3) | Open |
| OQ10 | Limited inclusions in a flat fee | Not at launch (R7) | Open |
| OQ10a | Charge or hold a fixed fee with no matched line in the period | Not charged today; step 8a refuses or reports it, never omits it silently (R11) | Open |
| OQ11 | Usage identity for netting (HB-09-D) | A two-person binding mapping names the field (R10, R14) | Open |
| OQ12 | Billing anchors and proration of fixed fees | Calendar periods; no proration until F2 (R11, R12) | Open |
| OQ13 | Tax policy | Rating computes net only (R16) | Open |
| OQ14 | Inputs of the three source examples | Step 9 NOT_RUN until supplied (R20) | Open |

# 12. Verification of this document

Run on 2026-12-04 in `/private/tmp/hyb205d` on macOS (MacBook Pro):

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (script over the front matter) |
| Backtick paths under `docs/`, `modules/`, `apps/` exist | PASS, except the files that steps create (`docs/features/HYB-205/review.md`, `modules/rating/net.go`, `modules/rating/source_examples_test.go`, `modules/rating/testdata/`) and the branch name |
| Balanced code fences; `git diff --check` | PASS |
| `python3 -m unittest tests/docs_format/test_okf_status.py` | FAIL, not from this document: `docs/features/HYB-209/review.md` and seven files under `docs/features/HYB-341/` on main carry `active`, `implemented`, `verified` or an empty status; this document is not listed |

Cited line numbers were read at main `1a2d2f77`. Source inspection only; no product test ran for this document. This design has not yet had its independent design review; financial, tenant and public-contract review of the design is required before step 1 starts.

# 13. Design review outcome

Round 1 (2026-12-04, independent read-only reviewer, revision `0e47a260`): **CHANGES REQUIRED**. All findings were taken into this revision:

| Finding | Resolution | Section |
| --- | --- | --- |
| B1 versions, rule windows and aliases not aligned with billing periods; "after today" not rechecked | Version `From`, window and alias boundaries must be first days of billing periods of the cycle in force, checked at propose and approve through the contract reference port; "after today" rechecked at approve; tests in 6a and 8a | R8, R9, R13, 4.6, 7.3, 7.5 |
| B2 several candidates for one period | One live candidate per workspace, contract and period; multi-run and quarterly contracts refused; residual and F5; 8a tests, quarterly acceptance replaced by the refusal | R12, R23, 4.7, 7.5, 9 |
| B3 revoked versions resolving | A revoked version always refuses; only a superseded version resolves inside its shortened window (HYB-207 R25); 8b tests | R13, 4.6, 4.7, 7.5 |
| B4 default sellable outcome | No default; an outcome field needs an explicit non-empty `Sellable`, else `prerequisite_failed` | R8, 4.7, 7.2 |
| Sequencing | 7a and 7b wait for HYB-209 step 8; 8b waits for HYB-209 step 9; A2 kept | 7, 8 |
| Template revocation | Composed policies non-capturable until recomposed | R5 |
| Credits that hold | Residual owned by F1 | R22, 11 |
| Formula impact | `formulaimpactrun.go` in 8b | 4.7, 7.5 |
| Alias before netting | Aliases mapped first | R10, 4.1, 4.5 |
| `basis_fee` under resale | Restricted to direct; owner question | R6, 4.3, OQ4 |
| Public contract | Capture behaviour changes, `inclusion_overlap`, revoke and inspect under versions, `charge_binding.prepare` | 4.9, 6 |
| `claimable[]` | Members and row rules fixed by the HYB-215 design 4.2 (amended 2026-12-04 under the HYB-215 design review, root-authorised) | R15, 4.7, 6 |
| Binding type and approval cadence | Module-level `BindingMapping`; per-period `BindingLink` single-person | R14, 4.6, 4.9 |
| Quantum table change | Capture refused naming `fx_currency_quanta` | R3, 7.5 |
| SP-01, SP-07 | Listed as residuals | 11 |
| Follow-ups | F1 to F5 to be created before close | 9 |
| Owner questions | Recorded as open with root defaults | 11 |

A bounded re-review of these corrections is required before step 1 starts.

Round 2 (2026-12-04, bounded re-review of `103b93ae`): B1 to B4 resolved. One new blocking finding, resolved in this revision:

| Finding | Resolution | Section |
| --- | --- | --- |
| B5 the mapping and link split let one person bill one customer for another's usage, pick between mappings to change the amount, or under-bill by omitting a link | The mapping carries provider, source version, mapping revision and account scopes (two-person); `charge_link.record` validates a closed, counted-effective run with equal scope, version and revision and a one-period window in the session workspace; at most one approved mapping in force per workspace, contract and billing profile and period, changed only by period-aligned versions; links immutable and journaled, relink refused while a candidate is live; R23 counts runs from approved scopes and effective runs, never links; tests in 7b and 8a | R14, R23, 4.6, 7.4, 7.5 |

A bounded re-review of B5 is required before step 1 starts.

Round 3 (2026-12-04, re-review of B5): all six corrections passed; one gap, the same account billable under two contracts, resolved by refusing at approve an account scope claimed by two mappings in force for overlapping periods across contracts and billing profiles, with a `charge_link.record` backstop refusing a run linked to another contract (`revision_conflict`) and two 7b tests (R14, 4.6, 7.4).
