---
type: Design
title: Asset register, cited power, measured bases, the customer's approval document, persistence, commands and billing use of on-premises cost pool shares for W-12
description: Records what of W-12 exists after HB-198 and the later energy, HawkEye, reconciliation, claims and rating designs, corrects the out-of-date ticket text, and designs an asset register with stated depreciation schedules capped by the acquisition price, power components that declare what they cover and cite their measurement, a measured energy basis whose unknown weights hold, a two-person record of the customer's approval document, single use of shares, a journal, commands, reads with a report that keeps internal cost, borne shares and sales apart, reconciliation wiring and shares as the basis of a fee, as fifteen steps with conservative root defaults, revised after design review round 1 (B1 to B3 and the non-blocking findings); screens are proposed as a follow-up.
status: draft
ticket: HYB-199
updated: 2026-12-05
tags: [HYB-199, W-12, costpool]
sources:
  - resource: ../HB-198/plan.md
  - resource: ../HB-198/verification.md
  - resource: ../HB-202/plan.md
  - resource: ../HYB-195/design.md
  - resource: ../HYB-201/design.md
  - resource: ../HYB-193/design.md
  - resource: ../HYB-205/design.md
  - resource: ../HYB-207/design.md
  - resource: ../HYB-209/design.md
  - resource: ../HYB-215/design.md
  - resource: ../HB-219/plan.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
---

# HYB-199 design

Written on 2026-12-05 in `/private/tmp/hyb199d` (branch `docs/HYB-199-design`, main `f5cc7a7c`). This is a design and step plan only; it contains no product code.

The marks follow [the HYB-215 design](../HYB-215/design.md):

- **F**: a fact read in code or records at that revision.
- **A**: an assumption.
- **U**: an unknown.
- **D**: a decision proposed here.
- **R**: a root default under the owner's direction of 2026-11-29 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). Every R is changeable, is listed as an owner question in section 11, and is provisional for the register HYB-453.

# 1. Goal and acceptance

**Goal.** Turn the in-memory model of HB-198 into an on-premises cost pool that can be operated and relied on:

- assets come from a register whose depreciation cannot exceed the acquisition price;
- power costs cite their measurement and cannot be counted twice with vCenter energy or HawkEye power;
- a basis can come from measured energy, and an unknown weight holds instead of becoming zero;
- the customer's approval is a document, recorded by a second person;
- a share is used at most once and is never added to a sale;
- everything survives a restart and is reached through commands, rights and reads.

**Acceptance criteria (ticket level).**

1. **Register.** A depreciation or lease component takes its amount from an approved schedule entry of a registered asset of the same pool. The entries of one asset add up to at most its acquisition price (depreciation) or stated lease total (lease). One entry backs at most one current version. So depreciation over versions never exceeds the acquisition price.
2. **Power.** A version with a power component declares what it covers: whole vCenter sources by default, hosts only with an explicit exclusion list for the source's other hosts, or HawkEye sources. A `measured` grade cites a HawkEye power claim or a confirmed evidence document. A covered host refuses vCenter energy uses, and a host with an active energy use refuses the cover. HawkEye power enters only through a claim (HYB-195 C5) and stays with the team's bearer (C6).
3. **Measured basis.** A basis measured from vCenter attribution records gives each organisation its measured energy, idle energy to the MSP and unattributed energy to `unattributed`. A day without a usable record makes the weights not known, and the version cannot be recorded. A not-known weight is never zero (DC01).
4. **Customer's approval.** A version becomes current only with a registered evidence document of kind `document`, kept by a bundle at least until the end of the pool period plus the final billing retention. That document is recorded by a holder of the approval right who did not open or fill the version, and the approval is labelled `operator_attested` wherever it is shown. A deleted document refuses use before charge approval. After the charge seal, the sealed copy is authoritative.
5. **Single use.** A share of a pool and period is used by at most one consumer. While a share of a version is used, that version can be neither withdrawn nor superseded. A use stranded by a restart is released by two people, and only when no claim depends on it.
6. **Separation (HB-12 acceptance).** A pool of 1,200,000 won with weights 60, 20 and 20 gives shares of 720,000, 240,000 and 240,000. A separate sale of 1,000,000 won to the first organisation is billed as 1,000,000, not 1,720,000. The report shows the internal cost, the borne shares and the sale in separate columns that are never summed.
7. **Billing use.** A share reaches billing only as the basis of a `basis_fee` under the direct path. It is never charged as a line, and its fee is claimed once through HYB-215's rule-level row. It also reaches reconciliation as the derived cost of an `internal_cost` run and as a final allocation for `BalancePool`.
8. **Persistence.** Every write survives a restart through one journal. Replay re-judges every invariant.
9. **Commands and rights.** Commands, rights and reads exist. Another workspace's pool, asset, version, document or use is indistinguishable from a missing one.
10. **Independent verification.** A DBA and QA, separate from the author, verify the above at system level. COM06, DC01 and SIM06 are covered at pool level, and the cost half of AUD-AR-10 is covered.

# 2. Facts

## 2.1 The ticket text is partly out of date (F)

| Ticket text | Actual state at `f5cc7a7c` |
| --- | --- |
| `modules/costpool` is "called by nothing", "no inventory or meter is read" | True. The only references outside the package are import-ban lists in `modules/vmhistory/source_test.go:17-19`, which forbid `vmhistory`, `vcentersim` and `energyuse` from importing it |
| "a PUE and power model fed by `modules/hawkeye`" | **Out of date.** HawkEye has no PUE, host or site. A line is `{Team, Cost, Currency, Measured, Energy}` keyed by team (`modules/hawkeye/types.go:83-89`, `registry.go:251`), and `PUE` appears only in `modules/costpool`. Single use of HawkEye power cost belongs to HYB-195's `powerclaims` ledger with the consumer kind `costpool_power_component` reserved for this ticket (`docs/features/HYB-195/design.md:95`). Only that design is merged (`6c19ba7e`); `modules/powerclaims` does not exist. Host energy comes from `vmhistory` and `energyuse` (HYB-201, merged), which the ticket does not name |
| "a basis computed from measured usage, where a weight can be not known" | A source now exists. A vmhistory attribution record per host and day carries `Energy`, `Shares` per organisation in microjoules, `Unattributed` and `Idle` (`modules/vmhistory/attribution.go:26-47`), read through `Attributions` and `AttributionRecords` (`attribution.go:333`, `:380`) |
| "the customer's approval as a document with `modules/evidence`" | Evidence artifacts have kind `document` (`modules/evidence/types.go:59`) and state `registered` or `deleted` (`types.go:119-124`). The server holds the registry in `preservation.go:48`. **No customer can write.** `customeraccess` has only `usage.read` and `usage.export` (`modules/customeraccess/types.go:24-27`) |
| "passing shares to a billing and keeping a version from being used twice, with the sequence number of `Counting`" | `Counting` returns the sequence, which every write to the pool raises (`docs/features/HB-198/plan.md:98`, `modules/costpool/read.go:35-51`). A use cannot be detected by comparing it, the same finding HYB-195 made for HawkEye (`HYB-195/design.md:99`). Four consumers wait truthfully for this ticket. See the table after this one |
| "keeping internal cost, what an organisation bears and an external sale apart in a report" | No report exists |
| "the product components and SLA credits of AR-10" | **Covered elsewhere.** Components with inclusions and SLA credits are `modules/components` (HB-219, `docs/features/HB-219/plan.md:3-4`), with no server caller; their integration is HYB-220. The rating half of AUD-AR-10 is HYB-205 step 4 (merged) |
| "Blocked on owner decisions … Not started; no machine claimed" | **Out of date.** The ticket is In Progress with label `machine:macbook_pro`. The owner's direction of 2026-11-29 turns undecided values into provisional defaults (handoff `:14`); section 3 records them |

The four consumers that wait truthfully for this ticket:

| Consumer | Where |
| --- | --- |
| reconcile `internal_cost` readiness, which always answers `cost_pool_unavailable` | `modules/reconcile/read.go:49-50` |
| reconcile `Pools` port, never wired by the server | `modules/reconcile/pools.go:55-80` |
| `energyuse` `PoolCoverage` port, unwired, so every vCenter energy take is refused `coverage_unavailable` | `apps/api/server/energyusejournal.go:134`; `HYB-201/design.md:391` |
| HYB-195 conditions C5 and C6 | `HYB-195/design.md:113-118` |

## 2.2 The module (F)

- **Registry.**
  - `Open(spec)` (`registry.go:156`), `PutAsset` (`:203`), `PutComponent` (`:277`), `SetBasis` (`:329`), `RecordApproval` (`approve.go:98`), `Withdraw` (`approve.go:222`).
  - Reads: `Standing`, `Counting`, `Version`, pages of assets, components, targets, asset sums and shares, and `Versions` (`read.go:8-249`).
- **No actor is taken anywhere.** `Approval` is `{Approver, Reference}`, two free identifiers (`types.go:158-161`), checked only for form (`approve.go:100`). The same caller may open, fill and record (`HB-198/plan.md:29`).
- **Caller-stated values.**
  - The acquisition price is per version and enters no sum (`types.go:94-99`; `HB-198/plan.md:57`).
  - A depreciation amount is any text the caller states (`types.go:117-125`).
  - Nothing compares depreciation across versions, and the same asset may appear in two pools (`HB-198/verification.md:336`).
- **Power model.** `Power{Grade, Source, PUE, From, To}` with grade `measured`, `estimated` or `not_known` (`types.go:101-115`). The grade is the caller's report.
- **Basis.**
  - Measures `reserved_capacity` and `fixed_agreement` are labels (`types.go:127-132`).
  - Weights must add up to the capacity, and an idle target may not be borne by `organization` (`HB-198/plan.md:76-78`).
  - A measured basis was deferred (`HB-198/plan.md:76`).
- **Approval and supersession.**
  - Recording sums, checks the quantum multiple, allocates with `LargestRemainderV1` and self-checks (`approve.go:115-215`).
  - Current versions of a pool never overlap. A superseding version must have the same period and currency (`HB-198/plan.md:51`, `:88-90`).
- **Exposure blocker.** What a workspace is remains open, and shares must not reach a customer-facing read (`HB-198/plan.md:39`).

## 2.3 Neighbours (F)

**Energy (HYB-201, merged).**

- `energyuse.Use{Source, Host, From, To, Microjoules, Consumer}` accepts only `vm_attribution` (`modules/energyuse/ledger.go:27`).
- `Take` asks `HawkEyeCoverage` and `PoolCoverage`. `covered` refuses `energy_claimed`; anything else, or an unwired port, refuses `coverage_unavailable` (`ledger.go:278-295`). `InUse(host, period)` is at `ledger.go:439`.
- The server wires only the HawkEye port, as `HostScope`, under `s.domain` (`energyusejournal.go:49-54`, `:134`; `vmenergy.go:29-31`).
- Profile `energy_charge` defaults to `off` (`HYB-201/design.md:141`).
- HYB-201 assigned to this ticket:
  - `PoolCoverage`;
  - a `costpool_power_basis` consumer kind;
  - refusing a pool power component over a host with an active `vm_attribution` use (`HYB-201/design.md:526`, `:532`).
- HYB-201 left open whether energy is billed separately or only as an input to the pool (`:542`).

**HawkEye (HYB-195, design only).**

- Claims of `{source, team, period}` with exactly one consumer (`HYB-195/design.md:95-96`).
- C5: every power component of a pool whose site and period are covered by a bound HawkEye source cites an active claim (`Power.Source = claim:<id>`) and takes its amount.
- C6: the team's bearer must be a pool target, and the allocation must not move that team's cost (`:113-118`, `:434-435`).
- Root default: HawkEye power is an input to the pool, not billed directly (`:121`).
- The claim ledger is HYB-195 step 6 (`:291`).

**Reconcile (HYB-193, merged).**

- An `internal_cost` run is `(customer, period, pool)` with a caller-stated cost and two evidence references (`modules/reconcile/registry.go:81-85`, `:127-137`).
- The server builds reconcile with `LinkedDocumentRunsOnly`, which refuses such runs (`registry.go:174`; `apps/api/server/reconcilejournal.go:52`, which also shows the shared decimal profile `s.chargeProducer.sourceProfile`).
- `Pools.Allocation(workspace, PoolRef{cost_pool, pool, version})` is designed to report a costpool idle share as a residual (`HYB-193/design.md:650-657`).
- The handoff records the block (`docs/handoff/2026-12-02-build-out-handoff.md:58`).

**Rating and billing (HYB-205, HYB-215).**

- Classes are `csp_usage`, `service_fee`, `licence` and `other` (`modules/rating/types.go:50-59`).
- The direct path charges only `service_fee`, and resale charges the policy's `Eligible` classes (`compile.go:280-293`).
- `basis_fee` accepts only `csp_usage` as a basis class (`basis.go:15-16`).
- The server refuses `BasisClasses` until HYB-205 8a (`apps/api/server/pricingpolicyjson.go:144-147`).
- Capture builds lines only from a normalize run (`approvalnormalized.go:384-399`) and accepts only the four classes (`:262`).
- Basis lines are not claimed; a `basis_fee` rule has one rule-level `interval` application (`HYB-215/design.md:153`, `:213`).

**Rights and parties.**

- Actions are a closed list in `modules/auth/types.go:42-98`, with groups such as `FXRights()` (`:141-151`).
- `organizations.Party` and `ContractParties` resolve parties of a workspace and contract (`modules/organizations/registry.go:159`, `query.go:15`).

**Requirement.**

- HB-12 is the conditional requirement for on-premises cost pools, with W-12, D-03, detail AR-10, acceptance COM06, DC01, SIM06 and AUD-AR-10, and screens B01, B03, O03 and S06 (`docs/planning/v1.16/planning-reconciliation.json:331-352`).
- Remaining decisions: "Cost-pool components/boundaries, idle responsibility and approved customer policies."

## 2.4 Assumptions and unknowns

- **A1.** A reconcile run's `Customer` and a charge contract's customer are `organizations` parties of the same workspace. The step 9 tests confirm it.
- **A2.** vmhistory attribution records are granule-additive, so `Σ Shares + Unattributed + Idle = Energy` per record (`HYB-201/design.md`, attribution section). The module re-checks this and refuses otherwise.
- **U1.** Whether the source chapters of HB-12 define "customer" as the owner of the infrastructure or as the MSP's buyer. The planning files carry only the summary.
- **U2.** The product database; persistence is a journal (R12).
- **U3.** Real asset registers, utility bills and depreciation methods (D07, synthetic only).

# 3. Root defaults

Each default is changeable and listed in section 11.

| No. | Decision | Root default | Evidence | Changes when |
| --- | --- | --- | --- | --- |
| R1 | What a workspace is (HB-198 open) | The MSP's operating scope. A pool, its assets, its organisation targets and the contracts that use it are in one workspace. Pools, shares and the report are read only with `view_cost` and never by a customer-facing read | handoff `:59` (customer from the workspace's own bindings); exposure blocker `HB-198/plan.md:39`; `customeraccess` reads only usage | Owner binds workspaces per customer |
| R2 | How a pool is split | One basis per version (HB-198 kept). Measures: `reserved_capacity` and `fixed_agreement` (stated), plus `measured_energy` (section 4.3). Ordered multi-step allocation stays with HYB-203 | HB-198 review F10; HYB-203 scope | Owner chooses another split |
| R3 | Idle capacity and rounding | Kept: an idle target is never borne by `organization`. In a measured basis, vCenter `Idle` is a target `:idle` borne by `msp`, and `Unattributed` is a target `:unattributed` borne by `unattributed`. **Rounding:** every `organization` target receives the floor of its exact proportion in quanta, and every unit left over goes to the basis's `msp` target. A basis without an `msp` target is refused `msp_target_missing`; its weight may be 0. So no organisation receives idle or rounding excess | `HB-198/plan.md:78`; `attribution.go:44-45`; review round 1 | Owner assigns idle or remainders to organisations |
| R4 | The customer's approval | A version can be recorded only with a registered evidence artifact of kind `document` in the session workspace, bound by identifier and digest. It is recorded by a holder of `record_cost_pool_approval` who is neither the opener nor any writer of the version. The approval stays a statement by the recording operator that the document is the customer's, and is labelled **`operator_attested`** in the version, the candidate and the report. No customer signs in the product. At record, the server keeps the document in a pool-approval bundle retained until the version's period end plus the `final` retention period, so it cannot be deleted meanwhile. Before charge approval the document is rechecked (`approval_document_unavailable`); after the charge seal, the sealed copy is authoritative | `customeraccess/types.go:24-27`; `evidence/types.go:59`, `:119-124`; bundled artifacts cannot be deleted (`evidence/artifact.go:453-458`); retention class `final` in `preservationseal.go:159-166`; two-person pattern of HYB-205 and HYB-215 | Owner adds a customer approval action |
| R5 | Who may record and withdraw | Rights: `propose_cost_pool` (register assets, open and fill versions, bind contracts), `record_cost_pool_approval` (approve register revisions and bindings, record the customer's approval), `withdraw_cost_pool` and `use_cost_pool` (measure a basis, open `internal_cost` runs). Reads need `view_cost`. Withdrawal is one person (it reduces) and is refused while a share is used. Releasing a stranded use is two-person (`cost_pool.release_use`) | Pattern of `FXRights()` and HYB-215 4.4 | Owner names roles |
| R6 | Depreciation | No computed schedule: straight-line division needs D03 precision and rounding. A schedule is a list of stated entries per period. Their sum is at most the acquisition price (or lease total), checked by addition. A component takes its entry's amount, and an entry backs at most one current version. An asset belongs to one pool | `HB-198/plan.md:31` (no rate); D03 open (handoff `:82`) | D03 decided, or owner asks for computed schedules |
| R7 | Power | PUE is recorded and shown, never multiplied: no uplift and no tariff, so no energy is turned into cost. `measured` requires a citation (`claim:` HawkEye claim, `document:` confirmed evidence document); otherwise the grade is `estimated` or `not_known`, as HB-198 allows. A version with a power component declares its covers. The default cover is a whole vCenter source (`vcenter_source`); a `host` cover needs an exclusion list naming every other host of that source. A host, vCenter source or HawkEye source is covered by at most one pool for any second | `HB-198/plan.md:31`; HYB-195 C5; HYB-201 `:526`; review round 1 B2 | Owner defines PUE uplift or tariffs |
| R8 | Unknown measured weights | Any day of the period without a usable attribution record for any covered host makes every weight of the basis not known. The basis is stored held (`weight_not_known`) and blocks the record. It is never zero and never a residual | DC01; sharedpool `weight_not_known` (`HB-202/plan.md:51`) | Owner accepts a partial period as unattributed |
| R9 | How shares reach billing | (a) The report, always. (b) The basis of a `basis_fee` under the direct path: new rating class `pool_share`, basis-only, refused in `Eligible`, so it is never charged. (c) The derived cost of an `internal_cost` reconcile run and a final `cost_pool` allocation for `BalancePool`. A share billed as its own line (chargeback) is **not built**; a binding that would need it is refused `pool_chargeback_not_supported`. Route (b) is **off by default**: the installation profile `pool_share_billing` is `off` and is switched on only by two persons. While `pool_share_billing` is `off`, `cost_pool.bind_contract` is refused `prerequisite_failed`, and switching the profile to `off` is refused while any approved pool binding is not withdrawn. A capture for a contract with an approved pool binding, or under a policy with a `basis_fee` on `pool_share`, is refused `prerequisite_failed` (finding `pool_share_billing_off`) while the profile is `off`, and refused `prerequisite_failed` (finding `pool_binding_missing`) when the profile is `on` but no approved binding covers the period. Capture never omits pool lines silently. | HB-12 acceptance (separate sale); AR-01 shape of HYB-205 4.3; HYB-215 4.2 basis lines | Owner asks for chargeback lines |
| R10 | Single use | A share is keyed by (pool, period, target), independent of the version. It has at most one active use of any kind: `charge_basis`, `cost_of_sale` or `pool_balance` (a whole-version use). A use records the `Counting` sequence for audit only and is rechecked as "Counting still returns this version". A used version can be neither withdrawn nor superseded; a correction releases first. A use stranded by a restart (its candidate gone) is released only by two persons and only when the claims ledger holds no pinned or confirmed application of that candidate | HYB-195 `:99`, `:104-106` (recheck); fail toward holding | Owner allows a share to be both a fee basis and a cost of sale |
| R11 | Currency | A share is used only in the pool's currency. A capture or run in another currency is refused `currency_mismatch`, with no FX | D03; HYB-209 converts only rated totals | Owner allows FX on internal cost |
| R12 | Persistence | `<data>/costpool/journal.jsonl` through `modules/appendjournal`, with a `settings` record first. `costpool_workspaces` bounds the workspaces the registry holds. Restore re-judges every invariant, and a violation is `ErrConfig` | `fxjournal.go`, `contractsjournal.go`; HYB-215 R13 | Owner names a database |
| R13 | Installation gate | Pool commands and reads are workspace-bound. Billing use follows the financial chain's gate: sample installation, boot workspace, human session | HYB-215 R14 | Chain opens |
| R14 | `costpool_power_basis` energy uses (HYB-201 `:134`) | **Not built.** Covers with cross-pool exclusivity and the wired `PoolCoverage` already keep a host's energy in one place. A measured basis bills no energy | `design-first.md` (no extension point without a consumer) | A consumer needs the record |

# 4. Model

## 4.1 Asset register and schedules (D, step 1)

**Registering an asset.**

- `RegisterAsset(workspace, Record{ID, External, Pool, Kind, Method, Currency, Cap, Evidence, Entries}, author)` creates a pending revision.
  - `External` is the asset's tag or serial, an identifier unique per workspace across assets (`asset_ref_taken`). It cannot change between revisions.
  - `Cap` is the acquisition price for `depreciation` and the lease total for `lease`. It is required, a non-negative amount, at most four places.
  - Each entry is `{From, To, Amount}`, with whole-second UTC edges, half-open and not overlapping. Amounts are non-negative with at most four places.
  - An entry's key is `(asset, From)`. Components cite it by that key, and the key is pinned in the format (step 6).
- `ApproveAsset(workspace, id, revision, approver)` needs an approver other than the author. There is one approved revision per asset at a time.
- **Revisions.** A new revision may:
  - add entries;
  - change entries that no recorded version uses.
  Changing a used entry, `Pool`, `Method` or `Currency` is rejected (`entry_in_use`, `asset_identity`).

**Checks at register and approval.**

- `Σ entries ≤ Cap`, compared exactly, with no rounding.
- The pool is fixed, so an asset belongs to one pool (`asset_in_other_pool` closes the HB-198 residual).

**Version parts.**

- `PutAsset` names an approved asset of the version's pool and currency. Kind, method and acquisition price are copied from the register, and a caller-stated price is refused.
- A `depreciation` or `lease` component names `{Asset, From}`, the entry key. The entry's period must equal the version's period, and the component takes the entry's amount. A caller-stated amount is refused.
- `RecordApproval` additionally requires that every cited entry belongs to the approved revision and backs no other current version. The named superseded version is the exception: the superseder takes the entry over.
- Invariants (stored and re-judged on restore): an entry backs at most one current version; an asset belongs to one pool; an external reference names one asset per workspace; a cited entry's period equals its version's period. So the depreciation over the current versions of an asset is at most `Cap`.

## 4.2 The customer's approval document and actors (D, step 2)

**Actors.**

- `Open`, `PutAsset`, `PutComponent`, `SetBasis` and `Withdraw` take an `actor`.
- A version keeps its opener and the set of its writers, bounded by `Limits.Components + Limits.Assets + 2`.

**The approval.**

- `Approval` becomes `{Approver, Reference, Document{Artifact, Digest}}`, all required.
- `RecordApproval` rejects with `self_approval` when the approver is the opener or a writer. An identical repeat stays a repeat.
- The module stores the document reference and never resolves it.
- The version view and every read of it carry `Attestation: operator_attested`. The label is fixed by this ticket; no other value exists until the owner adds a customer approval action (Q4).
- The server resolves the document through the evidence registry when recording:
  - the artifact must be in the session workspace, of kind `document`, in state `registered`, and with an equal digest; otherwise the record is refused `evidence_stale`;
  - the server keeps it in a pool-approval bundle (target `cp-<pool>-<version>`) with `RetainUntil` at least the version's period end plus the `final` retention period (`preservationseal.go:159-166`). When the retention policy is unavailable, or the bundle cannot be retained that long (`retention_not_ahead`), the record is refused `prerequisite_failed` with finding `document_retention_short`;
  - a bundled artifact cannot be deleted (`modules/evidence/artifact.go:453-458`), so deletion during the retention is refused.
- **Before charge approval** (capture, request, approval, reconciliation readiness) the document is rechecked. A deleted or unreadable document answers `approval_document_unavailable`, which is permanent for `deleted` and temporary when the port is unavailable.
- **After the charge seal** the candidate's sealed copy is authoritative (4.9). Re-rating, ERP preparation and issuance do not consult the live document.

## 4.3 Measured energy basis (D, steps 3 and 10)

**Module (step 3).**

- `SetMeasuredBasis(workspace, pool, version, Measured{ID, Capacity, Targets[{ID, Bearer, Quantity, Idle}], Provenance[]}, actor)` writes the basis once, with measure `measured_energy`.
- `Quantity` is an integer microjoule text or empty (not known).
- When every quantity is known:
  - they must add up to `Capacity` exactly;
  - `:idle` must be idle and borne by `msp`;
  - `:unattributed` must be borne by `unattributed`;
  - every other target must be borne by `organization`.
- With any quantity empty, the basis is stored `held` with reason `weight_not_known`:
  - `RecordApproval` rejects;
  - `Version` shows the number of targets without a weight;
  - a held basis is left by withdrawing the version.
- Provenance is a bounded list of attribution record identifiers with their revision, printed in the basis digest.
- A caller cannot type weights for this measure.

**Server (step 10).**

- `cost_pool.measure_basis` reads, under `s.domain`, the vmhistory attribution records of every host the version covers, for every day of the version's period:
  - a usable, recorded, not superseded record per host and day;
  - organisation shares summed per organisation;
  - `Idle` and `Unattributed` summed.
- One missing or unusable day makes every quantity empty (R8).
- Organisations must be parties of the workspace (`organizations.Party`); otherwise `target_unknown`.
- A later attribution correction does not change a stored basis. The pool is corrected by a superseding version.

## 4.4 Power covers, cited grades and direct components (D, steps 4 and 12)

**Covers.**

- `Spec.Covers []Cover{Kind, Source, ID, Excluding}` is immutable, `omitzero`, and bounded by `Limits.Covers`. Kinds:
  - `vcenter_source`, the whole connector source (`ID` empty). **This is the default for power components**;
  - `host`, one host of a vCenter source. A version with a `host` cover of a source must list in `Excluding` every other host of that source known to vmhistory over the version's period. The server checks the list against the source's inventory at open and at record (`cover_incomplete`);
  - `hawkeye_source`, a HawkEye source.
- A version with a power component needs at least one cover; otherwise `RecordApproval` rejects with `power_scope_missing`.
- `Open` rejects (`cover_in_other_pool`) a cover that overlaps in time a non-withdrawn version of **another** pool covering the same host or source. A `vcenter_source` cover overlaps every `host` cover of that source. Within one pool, versions may overlap as drafts and through supersession.
- `Covered(workspace, source, host, from, to)` answers `covered` when a power-bearing, non-withdrawn version of any pool overlaps the period and either covers the whole source without excluding the host, or covers the host. It answers `none` only when every such version excludes the host or covers another source.
- **Consequence of B2.** A host that a pool's `host` covers neither list nor exclude makes the pool unrecordable. A host that appears in the source after the version was recorded is covered by a `vcenter_source` cover, and is reported `covered` by a `host`-cover version of that source until the exclusion list is revised by a new version. So the pool never silently misses a host, and energy for that host is refused rather than billed twice.

**Citations.** `Power.Source` takes one of three forms:

- `claim:<id>`, a HawkEye power claim, from step 12;
- `document:<artifact>`, a registered evidence document;
- a plain identifier, as a statement.

`measured` requires one of the first two forms (`grade_uncited`). The server resolves a citation at put and at record.

**Direct components (C6).**

- A power component citing a claim names `Target`, which must be an `organization` target of the basis.
- At record, the allocation distributes `total − Σ direct` over the basis. Each direct amount is added to its target's share.
- Both `total − Σ direct` and every direct amount must be multiples of the quantum.
- The self-check is unchanged: the shares add up to the total, and the class sums do too.

**HawkEye (step 12).**

- When a version covers a HawkEye source, every power component must cite an active claim of that source for the version's period (C5). The component takes the claim's amount, and a stated amount is refused.
- The claim is taken with consumer `costpool_power_component:<pool>:<version>:<component>`. It is released only while the version is a draft or is withdrawn before any share is used.

**Energy guard (steps 8a and 9a).**

- `energyuse.PoolCoverage` is wired to `Covered(source, host)`. It answers for every host of a covered source, not only for listed hosts.
- `cost_pool.open` and `cost_pool.record_approval` refuse `energy_claimed` when `energyuse.InUse` reports an active use of a covered host over the version's period.
- Both run under `s.domain`, which serialises them against `vmEnergyTake` (`vmenergy.go:29-31`).

## 4.5 Share uses (D, step 5)

**Taking a use.**

- `UseShares(workspace, pool, version, targets, Consumer{Kind, ID}, actor)` is all or none. It requires:
  - the version is current;
  - `Counting` for its exact period returns it;
  - each target is an `organization` share, or, for kind `pool_balance`, the whole version;
  - no share key `(pool, start, end, target)` has an active use (`share_in_use`).
- The use records the sequence and the version.

**Releasing a use.**

- `ReleaseShares(workspace, consumer, actor)` releases all uses of a consumer. The server calls it on the consumer's own events (a candidate revoked or superseded before charge approval, a reconcile run voided).
- **Stranded uses (B1).** Charge candidates and approvals are in memory (HB-221), while uses are journaled. After a restart a use can name a candidate that no longer exists. `cost_pool.release_use(consumer)` releases it by two persons: a holder of `withdraw_cost_pool` proposes and another holder of `record_cost_pool_approval` approves. Both steps check, under `s.domain`:
  - the consumer is a `charge_basis` candidate that no longer exists in the server, or a `cost_of_sale` or `pool_balance` reconcile run that is voided or missing;
  - the claims ledger holds no pinned or confirmed application whose candidate is that consumer.
  Otherwise the command is refused `invalid_stage`. The release is journaled with both actors and the reason `consumer_missing`.

**What a use blocks.**

- `Withdraw` of a version with an active use rejects (`share_in_use`).
- `RecordApproval` of a version that names a superseded one rejects while the named version has an active use.

**Reads.** `Uses(workspace, pool, version)` and `UseOf(workspace, consumer)`.

**Invariant (re-judged on restore).** A share key has at most one active use, and every active use cites a current version.

## 4.6 Journal (D, steps 6 and 8a)

- **Ops.** One `Op` per successful write: kind, workspace, actor, time and request. `Restore(ops)` replays through the same judgement on a fresh registry with the recorded clock.
- **Invariants re-checked on restore.**
  - Current versions of a pool do not overlap.
  - An entry backs at most one current version.
  - Entries do not exceed the cap.
  - A cover is in at most one pool per second.
  - A share key has at most one active use.
  - An asset belongs to one pool, and an external reference to one asset per workspace.
  - A cited entry's period equals its version's period.
- **Format.** Entry keys `(asset, From)` are pinned. Pins are in `modules/costpool/format_test.go`. New members are `omitzero`.
- **Server (8a).** `costpoolsettings.go` exposes every `Limits` field as an `AccessSetting`, plus `costpool_workspaces` (1 to 4,096, default 1) and `costpool_journal_mib`. The recorder writes before memory changes, and a failed append stops writes (503).

## 4.7 Reconciliation (D, step 8b)

**Pools adapter.**

- `reconcile.UsePools` gets an adapter:
  - `cost_pool` refs read `Version` and `Shares`;
  - `Final` means the version is current and its document is live;
  - the `msp` share (idle plus the rounding remainder of R3) is reported as a single residual, and `unattributed` as a residual of its own; `organization` shares are allocations;
  - `shared_pool` answers `cost_pool_unavailable` until HYB-203.
- `BalancePool` takes a `pool_balance` use for the whole version.

**`internal_cost` runs.**

- Production `internal_cost` runs take their cost from the pool. `Open` with a caller-stated cost stays refused.
- A new server path `reconcile.open_internal_cost(customer, period, pool)` resolves the current version with exactly that period. It derives the cost as the sum of the shares of `organization` targets that are the customer's parties, and takes `cost_of_sale` uses for them. Pool and allocation evidence are the version digest and approval document.
- `LinkedDocumentRunsOnly` gains an exception for runs opened by this path only.
- `Readiness` of such a run is `ready` with cost `determined` while the version stays current and the document live. Otherwise the reason is `cost_pool_unavailable` or `approval_document_unavailable`.
- Voiding the run releases its uses.

## 4.8 Commands, rights and reads (D, steps 9a and 9b)

| Command | Right | Two-person | Trust hold |
| --- | --- | --- | --- |
| `cost_asset.register` | `propose_cost_pool` | — | refuse |
| `cost_asset.approve` | `record_cost_pool_approval`, not the author | yes | refuse |
| `cost_pool.open`, `.put_asset`, `.put_component`, `.set_basis` | `propose_cost_pool` | — | refuse |
| `cost_pool.measure_basis` (step 10) | `use_cost_pool` | — | refuse |
| `cost_pool.record_approval` | `record_cost_pool_approval`, not a writer | yes | refuse |
| `cost_pool.withdraw` | `withdraw_cost_pool` | — | allow (reduces) |
| `cost_pool.release_use`, `.approve_release` | `withdraw_cost_pool`, `record_cost_pool_approval`, not the proposer | yes | allow (reduces) |
| `cost_pool.bind_contract`, `.approve_binding` (step 11) | `propose_cost_pool`, `record_cost_pool_approval` | yes | refuse |
| `reconcile.open_internal_cost` (step 8b) | `run_reconciliation` and `use_cost_pool` | — | refuse |

**Common rules.**

- Every mutating command has a rationale and step-up.
- Actor and workspace come from the session.
- Refusal codes are the existing bare ones:
  - `invalid_request`, `not_found`, `permission_denied`, `self_approval_denied`;
  - `evidence_stale`, `revision_conflict`, `prerequisite_failed`, `invalid_stage`, `limit_exceeded`.
- A finding names the module reason, for example `share_in_use`, `weight_not_known`, `energy_claimed` or `entry_in_use`.

**Reads** (`x-reads`, `view_cost`).

- `GET /api/v1/cost-assets` and `/{id}`.
- `GET /api/v1/cost-pools` and `/{pool}/versions/{n}`, with view, blockers and figures.
- Pages under the version: `components`, `targets`, `asset-sums`, `shares` and `uses`.
- `GET /api/v1/cost-pools/{pool}/report?from&to`.

**Report (acceptance 6).**

- Per version: the internal cost (total, by kind, power by grade), the covers, and the approval's `operator_attested` label.
- Borne amounts (per target, by bearer class, idle and unattributed).
- For each used share: the consumer and, beside it in a separate column, the consumer's own amount:
  - the candidate's rated total for `charge_basis`, from step 11;
  - the run's document total, where linked, for `cost_of_sale`.
- No column sums a share with a sale.

## 4.9 Billing use (D, steps 7 and 11)

**Rating (step 7).**

- Class `pool_share` is added to `known()`.
- `Compile` refuses it in `Policy.Eligible`, so no path charges it.
- `basis_fee` accepts `BasisClasses` of exactly `[csp_usage]` or exactly `[pool_share]`.
- No other rule type, level or result changes, and the result pins stay unchanged.
- The server needs no change in this step. `parsePricingSpec` refuses every `BasisClasses` today (`pricingpolicyjson.go:145`). Normalize class maps refuse unknown classes (`approvalnormalized.go:262`).
- **Condition on HYB-205 8a:** when it lifts `BasisClasses`, it keeps refusing `pool_share` until step 11.

**Binding (step 11).** A `PoolBinding{Pool, Contract, BillingProfile, Targets}` is recorded in costpool:

- it is two-person;
- every target is an `organization` target whose organisation is a party of the contract (`organizations.ContractParties`);
- a pool target is bound to at most one contract for any period.

**Capture (step 11).** For a contract with an approved pool binding, capture for the period:

- resolves the current version with exactly that period;
- rechecks its document and writes `Pool.Approval{Artifact, Digest, Attestation: operator_attested}` into the candidate;
- takes `charge_basis` uses for the bound targets, with the candidate as consumer;
- appends one line per bound share:
  - `Class pool_share`, `ID` a digest of (workspace, pool, version, target);
  - `SKU` the pool, `Service` `cost_pool`;
  - `Cost` the share, `Quantity` `1`, `Currency` the pool's, `Usage` the share key.

The lines are added beside any normalize lines in the same candidate, so HYB-205 R23 (one live candidate per contract and period) is unchanged.

**Refusals at capture.**

- A policy that leaves a `pool_share` line excluded is refused, by the rule that refuses any exclusion (`approvalproducer.go:195`), which step 11 applies to pool lines as well. This covers a policy that is not direct or has no `basis_fee` on `pool_share`.
- A currency other than the pool's is refused (R11).
- No current version, or a dead document, is `prerequisite_failed` with the reason.

**Schema and later paths.**

- Candidate schema `hb_charge_candidate_v11` is v10 plus `Pool{Pool, Version, Sequence, Targets, Digest, Approval}`.
- **Seal (B3).** `prepareSeal` (`preservationseal.go:94-166`) adds the approval document as a bundle item of role `document`, so the charge bundle keeps it for the `final` retention. Charge request and charge approval recheck the live document before the seal. After the seal nothing rechecks it: re-rating, ERP preparation and issuance use the candidate's recorded artifact and digest, and the sealed bundle is the evidence.
- Re-rating rebuilds the lines from the recorded shares and answers `errCandidateConflict` when the version is no longer current or its shares differ.
- `claimable[]` is unchanged: `pool_share` lines are basis lines, so they give no row, and the fee's rule-level row claims the period once (`HYB-215/design.md:153`, `:213`).

**Releasing uses.** Uses are released when the candidate is revoked or superseded before charge approval. After approval they stay until the HYB-215 release events (R3 there), which step 11 hooks. A use stranded by a restart is released by `cost_pool.release_use` (4.5).

**Profile.** While `pool_share_billing` is `off`, `cost_pool.bind_contract` is refused `prerequisite_failed`, and switching the profile to `off` is refused while any approved pool binding is not withdrawn. A capture for a contract with an approved pool binding, or under a policy with a `basis_fee` on `pool_share`, is refused `prerequisite_failed` (finding `pool_share_billing_off`) while the profile is `off`, and refused `prerequisite_failed` (finding `pool_binding_missing`) when the profile is `on` but no approved binding covers the period. Capture never omits pool lines silently.

**Chargeback lines.** A binding with targets whose shares would have to be charged as lines is not expressible (R9).

# 5. Tenant boundaries and permissions (D)

**Binding to the session workspace.**

- Every asset, revision, version, part, basis, cover, binding, use and journal record carries the session workspace. No command takes a workspace or actor field.
- Documents, organisations, contracts, attribution records, energy uses, claims and reconcile runs resolve only within the session workspace through ports. Each port takes the workspace explicitly.
- `PoolCoverage`, `Pools.Allocation` and every read are bound to the workspace passed by the caller. The server passes only the session's.

**Indistinguishable refusals.**

- Another workspace's pool, version, asset, document, binding, use or run gives the same `not_found` body as a missing one, compared as bytes in tests.
- A covered host of another workspace is never reported.

**Rights and approvals.**

- Approvers and recorders are rechecked for their right when they act, not through a recorded flag.
- The author, opener or writer cannot approve their own act (`self_approval_denied`).

**Exposure blocker (R1).**

- No customer-facing read shows a pool, a share or the report.
- `customeraccess` gains nothing; a test asserts its action list is unchanged.

**Data.** Identifiers, codes and amounts only. Owners, approvers and targets are pseudonymous references (HB-198 obligation). Fixtures are synthetic.

**Recorded residual.** Within one workspace, a holder of `view_cost` sees every target's share. Per-organisation visibility waits for an owner decision on R1.

# 6. Public contract (D)

**Go API (`modules/costpool`).**

- Register types and functions (4.1).
- `actor` parameters on every write.
- `Approval.Document`.
- `measured_energy` and `SetMeasuredBasis`.
- `Spec.Covers`, `Covered`, `Component.Target` and citation forms.
- `UseShares`, `ReleaseShares`, `Uses`, `UseOf`, and the two-person stranded release.
- Cover kinds `vcenter_source`, `host` with `Excluding`, and `hawkeye_source`.
- `Attestation` with the single value `operator_attested`.
- `Record.External` and entry keys `(asset, From)`.
- `PoolBinding`.
- `Op` and `Restore`.
- New reasons: `entry_in_use`, `asset_identity`, `asset_in_other_pool`, `self_approval`, `weight_not_known`, `power_scope_missing`, `cover_in_other_pool`, `grade_uncited`, `share_in_use`, `pool_chargeback_not_supported`, `msp_target_missing`, `asset_ref_taken`, `cover_incomplete`, `consumer_missing`.

All existing callers are this package's tests.

**Other modules.**

- `modules/allocation`: a remainder rule that gives each target the floor of its proportion and every unit left over to one named target (R3), beside the unchanged `LargestRemainderV1`.
- `modules/rating`: class `pool_share` and the `basis_fee` basis rule. The algorithm label stays `rating_v1`, because existing policies cannot reach the new behaviour.
- `modules/reconcile`: the exception in `LinkedDocumentRunsOnly` for derived `internal_cost` runs, and readiness through the pools port.

**Server.**

- Four rights with gate aliases and `CostPoolRights()`.
- Fourteen commands, including `cost_pool.release_use` and its approval, and ten reads.
- Installation profile `pool_share_billing` (default `off`; switching it off is refused while an approved pool binding is not withdrawn).
- Settings and the journal format.
- `PoolCoverage` wired. This is a behaviour change: vCenter energy takes stop failing `coverage_unavailable` for hosts no pool covers, while `energy_charge` stays `off` by default.
- Candidate schema v11.
- Findings: `pool_share_billing_off`, `pool_binding_missing`, `approval_document_unavailable`, `document_retention_short`, `share_in_use`, `weight_not_known`, `energy_claimed` (existing), `currency_mismatch`, `cover_incomplete`.
- The approval label `operator_attested` in the version read, candidate v11 and the report.
- The charge bundle of a v11 candidate gains a `document` item.

**Unchanged.**

- Every existing rating result.
- Candidate envelopes v5 to v10.
- Reconcile runs of the other bases.
- `customeraccess`.

# 7. Steps

Every step follows these rules:

- one branch and one PR from `origin/main`;
- keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green, with the server suite run alone with `-timeout 40m`;
- keeps every file under 1,500 lines (`modules/costpool/property_test.go`, now 822 lines, is split by responsibility before it grows past 1,400);
- records its review in `docs/features/HYB-199/review.md`;
- merges after its review passes.

Module steps add properties against the `math/big.Rat` reference model of `modules/costpool/model_test.go` and run a mutation check summarised in `review.md`.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Asset register, schedules, entry backing (4.1) | ~1,200 | financial, DBA | — |
| 2 | Actors, the approval document, `operator_attested`, `self_approval` (4.2) | ~700 | financial, tenant | 1 |
| 3 | `measured_energy` basis, held `weight_not_known` (4.3); remainder to `msp` (R3) in `modules/allocation` | ~1,200 | financial, public contract | 2 |
| 4 | Covers with `vcenter_source` and exclusions, `Covered`, cited grades, direct components (4.4) | ~1,200 | financial | 3 |
| 5 | Share uses, their blocks and the two-person stranded release (4.5) | ~900 | financial, DBA | 4 |
| 6 | `Op`, `Restore`, format pins (4.6) | ~900 | DBA | 5 |
| 7 | Rating class `pool_share`, basis-only (4.9) | ~500 | financial, public contract | — (rating only) |
| 8a | Server registry, settings, journal, evidence (with the pool-approval bundle), organisations and vmhistory inventory ports, `PoolCoverage` wired | ~1,300 | tenant, DBA, security, financial | 6; HYB-215 step 4 and HYB-205 step 7b merged (shared files) |
| 8b | Reconcile adapter, derived `internal_cost` runs, `cost_of_sale` and `pool_balance` uses (4.7) | ~1,100 | financial, tenant, public contract | 8a |
| 9a | Rights and commands (4.8) including `release_use`, energy guard at open and record | ~1,300 | tenant, security, public contract, financial | 8b; HYB-215 step 5 merged (rights, trust hold) |
| 9b | Reads and the report | ~900 | tenant, public contract, financial | 9a |
| 10 | `cost_pool.measure_basis` from vmhistory attribution records | ~800 | financial, tenant | 9a |
| 11 | `pool_share_billing` profile, pool bindings, capture of `pool_share` lines with the approval copy, v11, seal item, re-rating, `charge_basis` uses, release hooks and the claims check of `release_use`, report sale column | ~1,500 | financial, tenant, public contract, DBA | 7, 9b; HYB-205 8b, HYB-215 6a and 6b, HYB-209 8, HYB-207 9b merged |
| 12 | HawkEye claims as power components (C5, C6) | ~800 | financial, tenant | 9a; HYB-195 step 6 merged |
| 13 | Independent QA and DBA verification | ~500 of records | QA, DBA (read-only, separate from author) | 11 (12 when built) |

No step changes a screen (section 9).

## 7.1 Step 1. Asset register (financial, DBA)

**Allowed files.** `modules/costpool/*` (new `register.go`, `register_test.go`), `docs/features/HYB-199/review.md`.

**Acceptance.**

- An asset of 20,000,000 with entries 400,000 per month is accepted. One more entry that would exceed the cap is refused, by exact comparison with no rounding.
- A component of the version for March takes March's entry. A stated amount is refused.
- Two current versions cannot back one entry; a superseding version takes it over.
- A used entry cannot be changed, and an asset cannot move pools.
- A second actor approves a revision, and the author approving is refused.
- The HB-198 acceptance cases are rewritten on registered assets and give 720,000, 240,000 and 240,000.
- Two assets with one external reference in a workspace are refused `asset_ref_taken`; another workspace may reuse it.
- A component citing `(asset, From)` of another period is refused.
- Property: over random histories, the depreciation over current versions of an asset is at most its cap.

## 7.2 Step 2. The approval document (financial, tenant)

**Allowed files.** `modules/costpool/*`, `review.md`.

**Acceptance.**

- An approval without a document, or with a malformed digest, is invalid.
- The opener or any writer recording is refused `self_approval`; another actor succeeds.
- Repeats compare the document.
- The actor of every write is kept in the view.
- The view carries `operator_attested`.
- Property: no recorded version has an approver among its writers.

## 7.3 Step 3. Measured basis and the remainder rule (financial, public contract)

**Allowed files.** `modules/costpool/*`, `modules/allocation/*` (a new remainder function and its tests; `LargestRemainderV1` unchanged), `review.md`.

**Acceptance.**

- Quantities 600, 200, 150 and 50 (idle) with capacity 1,000 allocate a pool of 1,200,000 as 720,000, 240,000, 180,000 and 60,000.
- One empty quantity stores a held basis, and the record is refused `weight_not_known`.
- `Version` counts the missing weights.
- A sum different from the capacity is invalid.
- `:idle` must be borne by `msp`, and `:unattributed` must be borne by `unattributed`.
- Weights stated by a caller for this measure are refused.
- Provenance is in the digest.
- Weights 1 and 1 for two organisations and 1 for `msp` over 100 with quantum 1 give 33, 33 and 34; a basis without an `msp` target is refused `msp_target_missing`.
- Property: a held basis never yields shares; no `organization` share exceeds the floor of its exact proportion.

## 7.4 Step 4. Covers and cited power (financial)

**Allowed files.** `modules/costpool/*`, `review.md`.

**Acceptance.**

- A power component without a cover blocks the record.
- A cover overlapping another pool's non-withdrawn version is refused; within one pool it is accepted.
- `Covered` is `covered` exactly over the covered seconds, for every host of a `vcenter_source` cover except excluded ones.
- A `host` cover whose exclusion list misses a host of the source is refused `cover_incomplete`.
- A `measured` grade with a plain source is refused `grade_uncited`.
- A direct component of 100,000 for target A, in a pool of 1,200,000 with weights 60, 20 and 20, gives A 100,000 + 660,000 and B and C 220,000 each.
- A direct amount that is not a multiple of the quantum is refused.
- Property: conservation with direct components.

## 7.5 Step 5. Share uses (financial, DBA)

**Allowed files.** `modules/costpool/*`, `review.md`.

**Acceptance.**

- A second use of a share by any kind is refused `share_in_use`.
- A use of a superseded or withdrawn version is refused.
- Withdrawal and supersession of a used version are refused, and accepted after release.
- `pool_balance` takes the whole version.
- `msp` and `unattributed` shares are refused for `charge_basis` and `cost_of_sale`.
- The recorded sequence is returned.
- Property: at most one active use per share key over random histories, including supersession.
- Race test: two consumers using one share at once; one wins.
- The stranded release needs two distinct actors and records both.

## 7.6 Step 6. Journal ops (DBA)

**Allowed files.** `modules/costpool/*` (new `op.go`, `restore.go`, `format_test.go`), `review.md`.

**Acceptance.**

- `Op` encodings are pinned.
- `Restore` equals live state over 4,000 seeded histories.
- Entry keys `(asset, From)` and the attestation label are pinned.
- A crafted op stream that violates each invariant of 4.6 is refused.
- Restore uses only the recorded clock.

## 7.7 Step 7. Rating class (financial, public contract)

**Allowed files.** `modules/rating/{types.go, compile.go, basis.go}`, `modules/rating/{basis_test.go, compile_test.go, property_test.go}`, `review.md`.

**Acceptance.**

- `pool_share` in `Eligible` is refused on both paths.
- A direct-path `basis_fee` on `pool_share` with rate 0.1 over shares 720,000 charges 72,000 and lists the share in `Basis`.
- Mixing `csp_usage` and `pool_share` in one rule is refused.
- A `pool_share` line under any other rule is `class_not_eligible`.
- Pins are unchanged, and the source-scan file count is updated.

## 7.8 Step 8a. Server foundation (tenant, DBA, security, financial)

**Allowed files.**

- New `apps/api/server/{costpooljournal.go, costpoolsettings.go, costpoolports.go}` and their tests.
- `apps/api/server/{server.go, settings.go, energyusejournal.go}` (the `Pool` port only).
- `review.md`.

**Acceptance.**

- Settings at their bounds, out of range and 0.
- Restart with every op kind.
- A truncated last record.
- A failed append stops writes.
- Evidence and organisations ports answer for the session workspace only.
- `PoolCoverage` is wired:
  - a vCenter energy take for a host of a source no pool covers no longer fails `coverage_unavailable`, while the HawkEye `HostScope` rule still applies;
  - a covered host is refused `energy_claimed`;
  - **a host of a `vcenter_source`-covered source that the pool neither lists nor excludes is refused `energy_claimed` (B2).**
- Recording an approval keeps the document in a bundle retained to the period end plus the `final` retention; a policy that cannot reach it refuses `document_retention_short`; deleting the document afterwards is refused.
- `costpool_workspaces` at its bound.
- Another workspace's cover is never seen.

## 7.9 Step 8b. Reconciliation (financial, tenant, public contract)

**Allowed files.**

- `modules/reconcile/{listing.go, read.go, pools.go}` and their tests.
- New `apps/api/server/costpoolreconcile.go` and its test.
- `apps/api/server/reconcilejournal.go` (wiring).
- `review.md`.

**Acceptance.**

- An `internal_cost` run opened through the pool for customer A over March:
  - has cost 720,000;
  - is `ready` with cost `determined`;
  - takes A's share.
- A second run for A over March is refused `share_in_use`.
- A caller-stated `internal_cost` run is still refused.
- A deleted document makes the run `approval_document_unavailable`.
- Voiding the run releases the share.
- `BalancePool` on a current version takes `pool_balance`, and reports the `msp` share (idle plus rounding remainder) as one residual.
- `shared_pool` is still `cost_pool_unavailable`.
- `reconcilecompat_test.go` is unchanged.

## 7.10 Steps 9a and 9b. Commands and reads (tenant, security, public contract, financial)

**Allowed files (9a).**

- New `apps/api/server/{costpoolcommands.go, costpoolauthority.go}` and their tests.
- `modules/auth/types.go`, `modules/gate/types.go`.
- `apps/api/server/{trusthold.go, trust_hold_test.go}` and the command-count pins.

**Allowed files (9b).**

- New `apps/api/server/{costpoolreads.go, costpoolreport.go}` and their tests.
- `boundary.go` (reads) and OpenAPI pins.

**Acceptance.**

- Every command with its right, step-up and rationale.
- Self-approval refused for asset revisions and pool approvals.
- `sample-admin-3`, non-grantees, an API client and the assistant are refused.
- Another workspace's objects give byte-identical `not_found`.
- The open and record energy guard against an active `vm_attribution` use.
- The report literal of acceptance 6, with the `operator_attested` label. Before step 11 its sale column comes from linked reconcile runs.
- `cost_pool.release_use` of a voided reconcile run's use by two persons; by one person refused; for a live run refused `invalid_stage`.
- Trust-hold rows are added, with the total recomputed at merge.
- The `customeraccess` action list is unchanged.

## 7.11 Step 10. Measured basis from vCenter (financial, tenant)

**Allowed files.** New `apps/api/server/costpoolmeasure.go` and its test, `costpoolcommands.go`, `review.md`.

**Acceptance.**

- Three hosts over a 30-day period with complete synthetic attribution records give quantities equal to the summed shares, idle and unattributed.
- One missing host-day holds the basis.
- A superseded attribution record is not used.
- An unknown organisation is `target_unknown`.
- Records of another workspace are never read.

## 7.12 Step 11. Billing use (financial, tenant, public contract, DBA)

**Allowed files.**

- `modules/costpool/{binding.go, binding_test.go}`.
- `apps/api/server/{approvalproducer.go, approvalnormalized.go, candidatecapture.go, financialsubject.go, evidencerestrict.go, preservationseal.go}`, `financialcharge.go` (release hooks only) and `costpoolcommands.go` (the claims check of `release_use`).
- New `apps/api/server/costpoolbilling.go` and their tests.
- `pricingpolicyjson.go` (accepting `pool_share`), `costpoolreport.go`, OpenAPI pins.
- `review.md`.

**Acceptance.**

- A direct contract with a `basis_fee` of 10% on A's bound share of 720,000 captures a v11 candidate with fee 72,000 and the share as a basis line. `claimable[]` shows the fee's rule-level row and no share row.
- A second contract bound to the same target is refused at approval.
- A second capture's use is refused `share_in_use`.
- The same contract also selling a 1,000,000 service fee bills 1,072,000, not 1,792,000.
- A resale policy or a missing `basis_fee` refuses the capture.
- Another currency is refused.
- Re-rating after a superseding version answers `errCandidateConflict`, and supersession is refused while the share is used.
- Revocation before approval releases.
- v5 to v10 bytes are unchanged, and v11 is not mistaken for v10.
- With `pool_share_billing` off, binding is refused `prerequisite_failed`.
- Switching the profile off while an approved pool binding is not withdrawn is refused.
- A capture under a policy with a `basis_fee` on `pool_share`, or for a contract with an approved binding, is refused `prerequisite_failed` with finding `pool_share_billing_off` while the profile is off, and with finding `pool_binding_missing` when the profile is on and no approved binding covers the period. No capture omits pool lines.
- **B3:** the document deleted (with the pool bundle released by a test-only path) before charge approval: request and approval refused `approval_document_unavailable`. After the seal, the bundle holds the document item; re-rating and issuance succeed unchanged, and a later attempt to delete it is refused.
- **B1:** after a restart that drops the candidate, `cost_pool.release_use` by two persons releases its use; while the claims ledger holds a pinned application for that candidate, it is refused `invalid_stage`.
- The candidate and the report show `operator_attested`.

## 7.13 Step 12. HawkEye power (financial, tenant)

**Allowed files.** `modules/costpool/*` (citation check only), new `apps/api/server/costpoolpower.go` and its test, `review.md`.

**Acceptance.**

- A version covering a HawkEye source without a claim-cited power component cannot be recorded.
- The claimed amount is taken.
- The claim is held with the costpool consumer; a second pool or a reconcile power part is refused.
- The component's target is the claim's bearer, and a mismatch is refused (C6).
- A stale claim makes the version unusable.

## 7.14 Step 13. Independent verification (QA, DBA)

**QA.** QA runs acceptance 1 to 9 through commands. COM06 holds at pool level (pool = organisations + MSP + unattributed), as do DC01 (no missing measurement as zero), SIM06 (pool conservation) and the cost half of AUD-AR-10 (power in a flat facility fee and a pool share never charged as usage).

**DBA.** The DBA reviews:

- the journal format and replay;
- record sizes;
- exact sums and caps;
- invariants on restore;
- capacity of the settings.

Both are separate from the author. Findings go to a correction step.

# 8. Sequencing against HYB-205, HYB-209, HYB-207 and HYB-215

| HYB-199 step | Shared files | Rule |
| --- | --- | --- |
| 1 to 6 | None: `modules/costpool/*` only | May start now, in parallel with HYB-205 6a to 8b, HYB-209 8 and 9, HYB-207 9b and 10 and HYB-215 1 to 3 |
| 7 | `modules/rating/*`. HYB-205 steps 6a to 8b do not change rating; HYB-205 step 9 adds only `source_examples_test.go` and `testdata/` | May start now; must not overlap a HYB-205 rating step in flight |
| 8a | `server.go`, `settings.go` with HYB-205 7a and 7b and HYB-215 step 4. `energyusejournal.go` with HYB-195 (its HawkEye port condition) | After HYB-205 7b and HYB-215 step 4. The later PR rebases and keeps both rows |
| 8b | `modules/reconcile/*` and `reconcilejournal.go` with HYB-195 step 8 (reconcile power part) and HYB-203 | Before or after HYB-195 step 8, never concurrently. The later rebases |
| 9a | `modules/auth/types.go`, `modules/gate/types.go`, `trusthold.go`, `trust_hold_test.go`, command-count pins with HYB-215 steps 4 and 5, HYB-205 7a and 7b and HYB-209 9 | After HYB-215 step 5. Pins move additively; the total is recomputed at merge |
| 9b, 10 | `boundary.go`, OpenAPI pins with HYB-205 7b and 8b and HYB-215 step 5 | After 9a; rebase rule as 9a |
| 11 | `approvalproducer.go`, `approvalnormalized.go`, `candidatecapture.go`, `financialsubject.go`, `evidencerestrict.go` with HYB-207 9b, HYB-209 8 and HYB-205 8a and 8b. `financialcharge.go` with HYB-215 6a. `preservationseal.go` with HYB-205 8b. `pricingpolicyjson.go` with HYB-205 8a. The claims read for `release_use` uses HYB-215 6b's pinned-application check | After HYB-207 9b, HYB-209 8, HYB-205 8b and HYB-215 6a and 6b, unconditionally. HYB-209 9 and HYB-215 6c order freely |
| 12 | `modules/powerclaims` (read only) | After HYB-195 step 6 |
| 13 | — | After 11. May share QA sessions with HYB-205 step 10, HYB-209 step 11 and HYB-215 step 7 |

**Chain.**

- Steps 1 to 7 run now.
- 8a waits for HYB-205 7b and HYB-215 4.
- 9a waits for HYB-215 5.
- 11 waits for the end of the capture chain: HYB-207 9b, then HYB-209 8, then HYB-205 8a and 8b, then HYB-215 6a and 6b.
- 12 waits for HYB-195 6.

**Conditions recorded for other tickets.**

- **HYB-205 8a** keeps `pool_share` refused in `BasisClasses` until HYB-199 step 11.
- **HYB-215 6a** adds no claimable row for `pool_share` lines. They are basis lines, as its 4.2 already states.
- **HYB-195 step 6** names the consumer `costpool_power_component` exactly as in its design.
- **HYB-203** reuses the costpool adapter shape for `shared_pool`, and may extract what the measured basis and sharedpool share.

At most four agents are active including root, with one writer per file.

# 9. Covered elsewhere, deferred and proposed split

| Item in the ticket | Where | Status |
| --- | --- | --- |
| PUE from HawkEye | HawkEye has no PUE (2.1) | PUE stated and shown only (R7) |
| `costpool_power_basis` energy uses | Covers and `PoolCoverage` (R14) | Not built |
| Product components and SLA credits of AR-10 | `modules/components` (HB-219), integration HYB-220. Rating half: HYB-205 step 4 | Out of scope; the cost half is tested in step 13 |
| Ordered allocation steps, computed weights from normalize and tags | HYB-203 | Out of scope |
| Chargeback lines of shares | R9 | Not built; owner question |
| Customer sign-in approval | R4 | Not built; owner question |
| Screens B01, B03, O03, S06 for pools, register, report | **Proposed follow-up ticket "W-12 cost pool screens"**, with `ui-designer` review and owner screen verification | Not created |

**Split.**

- The steps add up to about 14,900 lines in fifteen PRs.
- **Proposed:** keep steps 1 to 10 and 13 in HYB-199.
- If the owner prefers tickets that do not wait on other tickets, move step 11 to a follow-up "W-12 billing use of pool shares" and step 12 to a follow-up "W-12 HawkEye power". Both split cleanly after step 10.
- Screens are split in any case.

# 10. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| Wiring `PoolCoverage` (8a) unblocks vCenter energy takes for uncovered hosts | Energy can reach VM statements when `energy_charge` is switched on | Intended per HYB-201. The default stays `off`; covered hosts are refused; financial review of 8a |
| A pool's power covers a host it does not declare | Its power and the host's VM energy lines could both be billed | Closed for vCenter by B2: the default cover is the whole source and a host cover must exclude every other host; a residual remains for a source the pool does not name at all (a power cost of hardware outside any declared source) |
| A use stranded by a restart (B1) | A share stays blocked | Two-person `release_use`, refused while a claim depends on the candidate |
| The approval document's retention (B3) | A deleted document could undo issued billing | Pool bundle at record; seal item at charge approval; no live recheck after the seal |
| Stated schedules (R6) | A wrong entry is a wrong cost within the cap | Two-person register; the cap bounds the total |
| Strict single use (R10) | A share cannot be both a fee basis and a cost of sale | Fail toward holding; owner question Q10 |
| Measured basis all-or-nothing (R8) | One missing host-day blocks a pool | Visible in `Version`; owner question Q8 |
| Approvals not persisted (HB-221) while uses are | After restart a candidate's uses stay | Conservative; release by revocation |
| Step 11 waits on four tickets | Billing use comes late | Split option in section 9 |

# 11. Residuals and owner questions

**Residuals (not done by HYB-199).**

- Screens (follow-up).
- Chargeback lines.
- A customer sign-in approval.
- PUE uplift and tariffs.
- Computed depreciation (D03).
- Per-organisation visibility within a workspace.
- Power of hardware outside every declared vCenter or HawkEye source.
- Operator attestation instead of a customer's own act (`operator_attested`).
- A purchase or perpetual licence reported as a `licence` component beside its amortisation (HB-198 residual; the register covers only `depreciation` and `lease`).
- An included component's amount against its container (HB-198 residual).
- SQL constraints (U2).
- Operating systems other than macOS.

**Owner questions.**

| No. | Question | Default in force |
| --- | --- | --- |
| Q1 | What does a workspace mean relative to the MSP and its customers? | The MSP's operating scope; no customer-facing pool read (R1) |
| Q2 | How is a pool split? | One basis per version; stated or measured energy (R2) |
| Q3 | Who bears idle capacity and rounding remainders? | Never an organisation; vCenter idle and every remainder unit to the `msp` target (R3) |
| Q4 | Does an operator-attested document count as the customer's approval, or must the customer act in the product? | It counts, labelled `operator_attested` everywhere; no customer sign-in (R4) |
| Q4a | May customers be charged anything derived from pool shares at all? | Not by default: `pool_share_billing` is `off`; when on, only a `basis_fee` on shares, never the shares themselves (R9) |
| Q5 | Who may record and withdraw? | Four rights; withdrawal by one person, refused while used (R5) |
| Q6 | Are depreciation schedules computed, and with which method? | No; stated entries capped by the price (R6) |
| Q7 | Is PUE applied as an uplift, and is energy priced by a tariff? | No; PUE shown only (R7). This also answers HYB-201 question 4: energy is not billed separately by this ticket |
| Q8 | Can a partly measured period be allocated, with the gap unattributed? | No; the whole basis is held (R8) |
| Q9 | Are shares ever billed as their own lines (chargeback)? | No; basis of a fee and cost of sale only (R9) |
| Q10 | May one share be both a fee basis and a cost of sale? | No; one use (R10) |
| Q11 | May internal cost be converted to another currency? | No (R11) |
| Q12 | Product database | Journal (R12) |

# 12. Review classes for the design review

This design changes billing amounts (shares as a fee basis, derived internal cost, power, depreciation caps), tenant boundaries (new registry, ports, reads), permissions (four rights, two-person acts) and public contracts (rating class, reconcile runs, candidate v11, commands). It needs an independent read-only design review of these classes before step 1: financial, tenant, permission and public contract, with a DBA reading of 4.1, 4.5 and 4.6.

# 13. Verification of this document

- `python3 -m unittest tests/docs_format/test_okf_status.py`: run before commit. On main it already fails on seven HYB-341 documents unrelated to this file. This document's `status: draft` is valid.
- `git diff --check`: clean before commit.
- `git diff --name-only origin/main HEAD`: lists only this file.
- Line references were read at `f5cc7a7c` on 2026-12-05 on macOS. No code was run, and source inspection is not runtime verification.

# 14. Design review outcome

**Round 1** (independent read-only review of `ec4cf460`): CHANGES REQUIRED with three blocking findings and non-blocking findings. All are folded in above. A bounded re-review of these corrections is needed before step 1.

| Finding | Resolution | Where |
| --- | --- | --- |
| B1 a use stranded after restart (candidates in memory, uses journaled) | Two-person `cost_pool.release_use`, allowed only when the candidate no longer exists and the claims ledger holds no pinned or confirmed application for it; otherwise `invalid_stage`. Tests: release after restart; refusal while a pinned application exists | 1 (5); R5, R10; 4.5; 4.8; 6; steps 5, 9a, 11 |
| B2 an uncovered host double-counts power once `PoolCoverage` is wired | Cover kind `vcenter_source` (whole connector) as the default for power; a `host` cover needs an exclusion list of the source's other hosts (`cover_incomplete`); `PoolCoverage` answers `covered` for every host of a covered source unless excluded. Test: a host neither listed nor excluded is refused `energy_claimed` | 1 (2); R7; 4.4; 6; steps 4, 8a; 10 |
| B3 deleting the approval document breaks billing after issuance | Capture writes the document's artifact and digest into candidate v11; the charge seal adds it as a `document` item; the live document is rechecked only before charge approval, and the sealed copy governs after. `RecordApproval` keeps the document in a pool bundle retained to period end plus the `final` retention and refuses `document_retention_short` otherwise. Tests: deletion before approval refused; deletion after the seal changes nothing | 1 (4); R4; 4.2; 4.9; 6; steps 8a, 11; 10 |
| Rounding remainder | Root default: organisations receive the floor of their proportion; every leftover unit goes to the `msp` target (`msp_target_missing` otherwise); owner question Q3 | R3; step 3 |
| External asset reference | `Record.External`, unique per workspace (`asset_ref_taken`) | 4.1; step 1 |
| Entry key | `(asset, From)`, cited by components and pinned in the format | 4.1; 4.6; step 6 |
| Workspace bound and restore invariants | `costpool_workspaces`; restore checks asset-to-pool uniqueness, external references and entry period equal to version period | R12; 4.1; 4.6; step 8a |
| Step 11 dependencies | Also after HYB-215 6b | 7; 8 |
| Approval label | `operator_attested` in the version, candidate and report | R4; 4.2; 4.8; 4.9; 6 |
| Public contract entries | `release_use`, `vcenter_source` with exclusions, `operator_attested`, the allocation remainder rule, the `pool_share_billing` profile | 6 |
| Owner questions | Q1, Q3, Q4, Q4a (any charge derived from shares; default off), Q6, Q7, Q8 cover the listed questions | 11 |

Conservative changes beyond the findings: share-based billing (R9 route b) is now behind `pool_share_billing`, default `off`.

**Round 2** (bounded re-review of `9db11e4d`): B1, B2, B3 and every non-blocking item of round 1 are resolved. One new blocker remained: the `pool_share_billing` profile could silently drop an approved pool fee, because capture added no pool lines while the profile was `off`. It is corrected with the reviewer's exact text in R9 and the 4.9 "Profile" paragraph: switching the profile off is refused while an approved binding is not withdrawn, and a capture that would need pool lines is refused `prerequisite_failed` with finding `pool_share_billing_off` or `pool_binding_missing`, never silently omitted. Step 11 acceptance and the public contract carry the two findings. Also from round 2: the reconcile adapter (step 8b) reports the `msp` share, idle plus rounding remainder, as a single residual.
