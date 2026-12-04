---
type: Design
title: vCenter adapter, counter kinds, boundary settlement, attribution, single-use energy and persistence for W-13
description: Records what of W-13 exists after HB-200 and designs a read-only synthetic vCenter collected as stream-day Pages subjects whose windows survive restarts as interruptions, one rowless intake artifact per window, provenance from every fact to its intake artifact, counters by measured quantity in exact units, observation bases, profile-governed boundary and reset settlement, two-person daily aggregates, granule-additive host-to-VM and VM-to-organisation attribution, a neutral single-use energy ledger with HawkEye and cost-pool ports that answer truthfully, a capacity-derived journal, commands and a screen, as fourteen mergeable steps with conservative provisional defaults; revised after design review rounds 1 to 3; section 11 designs the step 12d vCPU, memory and disk quantity statements, their claims and lines.
status: draft
ticket: HYB-201
updated: 2026-12-03
---

# 1. Facts

Read on 2026-12-03 in `/private/tmp/hyb201` (branch `docs/HYB-201-design`, main `b824d946`). Marks: **F** fact read in code or records, **A** assumption, **U** unknown, **D** decision proposed here, **P** provisional default under the owner's 2026-11-29 direction (`docs/handoff/2026-12-02-build-out-handoff.md` section 1) and the owner's direction for this ticket that vCenter proceeds now while W-10 and W-11 are deferred; every **P** is recorded for the provisional-decisions register HYB-453. The front matter key `ticket` is an optional OKF field (`.agents/rules/knowledge-format.md:11`).

- **Planning (F).**
  - HB-13 "VMware measurement history": period charges use historical configuration and observations; current VM size or CPU utilisation cannot fabricate past monthly charges (`docs/planning/v1.16/planning-reconciliation.json:356-358`).
  - Acceptance DC01, PO06 and SIM06; remaining evidence "vCenter/counter history evidence, metering units and allocated-versus-consumed policy"; decision packets D-02 and D-03; screens B02, P06, S01 and S04; all NOT_RUN (`planning-reconciliation.json:373-379`).
  - The HB-13 direction asks for counters with kind, unit, interval, reset or replacement and gaps, an approved local daily aggregate where source retention is short, and split query windows with checkpoints (`docs/features/HB-200/plan.md:16`).
- **HB-200 records (F).** Deferred list: `docs/features/HB-200/plan.md:97`. Not delivered and not conservative, including "a meter that stood still reads as zero energy": `docs/features/HB-200/verification.md:14`, `:332`. QA and domain verification were not done (`verification.md:328`).

## `modules/vmhistory` (HB-200, no caller)

- **No caller (F).** No Go file outside `modules/vmhistory` imports it (repository grep, 2026-12-03). No vCenter is called.
- **API (F).** `NewRegistry(limits, clock)` (`modules/vmhistory/registry.go:67`). Writes `PutAsset`, `PutSpan`, `VoidSpan`, `PutCounter`, `VoidCounter`, `PutReadings`, `VoidReading` (`registry.go:128-416`). Reads `Assets`, `Spans`, `Counters`, `Readings` (`read.go:8-84`) and `Usage` (`usage.go:210`).
- **Facts (F).** `Asset{ID, Kind vm|host, Created, Deleted, Revision}`, `Span{..., CPUs, Memory, Disk, Organization}`, `Counter{ID, Asset, Unit, MaxGap}`, `Reading{At, Value, Generation, Revision}` (`types.go:54-90`). No fact carries a source artifact, an observation basis, a measured quantity or a placement of a VM on a host.
- **Energy (F).** Only cumulative counters in `Wh`, `kWh`, `MWh` (`number.go:20-24`); kept internally as micro-watt-hours (`number.go:53-80`). A segment is `reset`, `decrease`, `gap` or `paired` in that order (`usage.go:163-176`). A paired segment that crosses a window edge is `boundary_not_read` (`usage.go:171-174`). Every live counter of an asset enters one energy total, and overlapping counters withhold it (`usage.go:135-207`).
- **Concurrency and limits (F).** One mutex for all workspaces (`registry.go:58-59`). `Limits{Sources, Assets, Spans, Counters, Readings, Batch, Page, MaxPeriod, MaxGap}`; voided facts count for good (`types.go:203-217`). No journal; registry time is the highest clock read (`registry.go:82-83`).

## Neighbours

- **Connectors (HYB-185, F).**
  - `vmware-planning` has revision rule `undecided` and alternative `approved_local_aggregate` (`modules/connectors/profiles.go:83`), so a real binding is refused (`bindings.go:162-163`).
  - A subject is valid only for operations `fetch_costs` or `fetch_invoices` and kinds `provider_original`, `pro_forma`, `distributor_sales` (`types.go:57`, `:72`, `:303-306`). A scope must be listed in the binding's `Scopes` or `Members` (`bindings.go:290-306`), at most 1,000 (`bindings.go:16`, `:89`).
  - Only the first completed collection of a subject becomes effective; later ones need `Adopt` (`registry.go:593-595`, `:602-621`). Effective collections are never evicted (`retention.go:61-62`).
  - A second binding is refused only per connection or trust connection (`bindings.go:175-209`), not per source account.
  - The `Adapter` interface is cost-shaped (`adapter.go:68-74`); the collector stores lines into `sourceenvelope` (`apps/api/server/collector.go:179`, `:427-442`). Only `sourcesim` is registered (`connectorsettings.go:65`, `:103-107`). `connector_collections` defaults to 10,000 per workspace (`connectorsettings.go:44`). `collectionReferenced` consults only the charge producer's intake (`connectorjournal.go:198-200`).
- **Intake (HYB-187, F).** An artifact `Spec` carries `Collection`, `Holds` and `Chunks` (`modules/intake/types.go:136-160`); `Subject.Purpose` is `""` or `document` (`types.go:71-88`). `intake_artifacts` 10,000 and `intake_records` 2,000,000 per workspace (`apps/api/server/intakesettings.go:30-31`).
- **Cost pool (HB-198, F).** `Power{Grade, Source, PUE, From, To}` (`modules/costpool/types.go:109-125`); measures `reserved_capacity`, `fixed_agreement`; bearers `organization`, `msp`, `unattributed` (`types.go:127-160`). No server caller.
- **HawkEye (HB-194, F).** Lines carry `Team`, `Cost`, `Measured`, `Energy` (`modules/hawkeye/types.go:83-89`). `modules/powerclaims` (HYB-195 design) does not exist; W-10 is deferred.
- **Rating (F).** Classes `csp_usage`, `service_fee`, `licence`, `other` (`modules/rating/types.go:44-50`). Quantity-based rule types are `unit_price`, `graduated`, `volume`; a cost-based rule over a line without cost excludes it as `cost_not_known` (`types.go:76-78`; `rate.go:376-391`).
- **Patterns (F).** Per-workspace locks and atomic caps (`modules/reconcile/locks.go:11-119`); versioned two-person profile (`reconcile/profile.go:122-250`); journal (`modules/appendjournal/journal.go:91`, `:219`); commands under `s.domain.Lock()` (`apps/api/server/commands.go:224-225`); refusal order, rights and two-person flows (`docs/features/HYB-193/design.md` 11.2-11.4).

## vCenter (A and U)

- **A, general vSphere knowledge, not verified here.** Real-time 20-second samples are kept about an hour; rollups of 300, 1800, 7200 and 86400 seconds about a day, a week, a month and a year. Host energy is a per-interval amount in joules (`power.energy.summation`); power an average level in watts (`power.power.average`); used CPU an average level in MHz (`cpu.usagemhz.average`); consumed memory an average level labelled `KB` meaning KiB (`mem.consumed.average`). VM-level power is a model estimate. Each VM and host has an instance UUID. Configuration events have their own configurable retention.
- **A, sizes.** About 120 bytes of journal per reading and 80 bytes of source bytes per sample; measured in step 4 and step 6 and the capacity table corrected then.
- **U.** Deployed versions, statistics levels, configured retention, whether power counters are enabled, event retention (owner question 1).

# 2. Decision

## Ownership and ports (D)

- `modules/vmhistory` owns facts, counters, bases, settlement, aggregates, attribution records, the profile, checkpoints and its journal.
- New `modules/vcentersim` is the synthetic vCenter: in-process, embedded fixtures, no network.
- `modules/connectors` owns binding, trust and the collection ledger; it gains an additive operation and kind (below) and profile `vcentersim-v1` (provider `synthetic-vcenter`, mode synthetic). `vmware-planning` stays `undecided`.
- `modules/intake` keeps the original bytes of each stream-day (purpose `vm_history`).
- **New neutral `modules/energyuse` owns single use of energy, with its own journal under `<data>/energyuse/`.** It imports none of vmhistory, hawkeye, costpool, reconcile or rating. HYB-199 and W-10 write their uses through its API from the server, so the records stay in that one module and journal.
- Ports, composed by the server: `vmhistory.Reader` (read-only: `Inventory`, `Events`, `Samples`, each with a window and cursor); `energyuse.HawkEyeCoverage` and `energyuse.PoolCoverage`, both answering `unavailable` until W-10 and HYB-199; `vmhistory.Organisations` (`modules/organizations`).

## Collection subjects, windows and checkpoints (B1, D)

- **Connectors changes (additive, step 5).** Operation `fetch_vm_history`, paired only with new kind `source_history`; `Subject.valid` and `paired` accept that pair; `Kind.data()` stays unchanged for every existing caller. Journal pins for existing ops and the HYB-185 profile list stay unchanged; new values only.
- **Subject.** One subject per binding, stream and day: `ScopeID` = stream (`inventory`, `events`, `samples`), listed in the binding's `Scopes`; period = the UTC day. Three scopes per binding, far below the 1,000 limit.
- **Windows as pages (K1).** The day's collection has `Shape = Pages`, one page per window of `query_window` seconds: cursor = window start, next = the next window's start, and `""` after the day's last window (`modules/connectors/registry.go:375-415`). `Spec.Cursor` at `Start` is the checkpoint's window, so a day started mid-day begins there. A Files manifest is not used: it needs every part's bytes, rows and checksum up front (`registry.go:255-257`, `:276-330`), which future windows cannot give. Totals are not declared, so `gaps()` needs only the ended chain (`registry.go:519-527`). The canonical window bytes carry the window's bounds, so two windows never share a checksum (`registry.go:406-408`). Windows are whole multiples of the stream interval and end at least `window_lag` before now.
- **Expired window.** A window that has passed the profile's source retention before it was fetched is received as a zero-row page whose content is the canonical marker `window_expired` with the window's bounds (its own checksum). The chain still ends and the day can complete; vmhistory marks the window `window_expired`, and every result over it is `incomplete` with `source_retention_exceeded`. Nothing is fetched at a coarser interval silently.
- **Checkpoint.** Per binding and stream, the end of the last window applied, a journaled vmhistory op written after the window's facts under `s.domain`. The day's collection is completed after the day's last window, then the checkpoint moves to the next day.
- **Restart (R1).** Today the server abandons every running collection at start with reason `restarted` (`apps/api/server/connectorjournal.go:143-147`), and `Resume` works only from `Interrupted` after `AccessLost` (`modules/connectors/registry.go:437-478`). A day subject is open for about 24 hours, so a restart would abandon almost every day. Change (connectors and server, step 6, with pins): a new `LossReason` `process_restarted`; at start, a `fetch_vm_history` collection in state `Collecting` is recorded as `AccessLost(next interruption, process_restarted)` instead of `Abandon`; one already `Interrupted` is left as it is, since `AccessLost` would refuse it (`registry.go:450-451`) and the start loop would fail (`connectorjournal.go:144-146`) (K3). The collector then calls `Resume` and continues from the vmhistory checkpoint. If `Resume` is refused because the capability is no longer permitted, the collection is abandoned when its binding is retired; otherwise it stands `resume_not_permitted` (temporary), the alert names the operator step (renew the capability declaration, or abandon the day by the `vmhistory.collection_abandon` command), and no fetch runs. Facts already applied are repeats. Every other operation keeps the existing `Abandon`. Abandon remains only for a retired binding or an explicit operator step; the day is then re-collected, and windows already past retention arrive as `window_expired` markers, so the facts of the abandoned collection that are not redelivered stand `collection_superseded` truthfully.
- **Tenant.** Workspace, connection and source come only from the binding: `source = connectors.EnvelopeSource(provider, account)`. In a workspace a second active binding for the same provider and account is refused (`source_bound_elsewhere`, step 6, C5). One real source in one workspace of the installation is a precondition for any real profile (owner question 6); synthetic sources may repeat because they are never countable.

## Provenance and countability (B2, D)

- **Intake shape (R2).** One rowless original intake artifact per window: purpose `vm_history`, `LocatorKeys`, `Holds = empty` (it holds no cost rows), `Chunks = 0`, the whole window's digest, `Size` and `Expanded` known at registration (`modules/intake/registry.go:187-241`). This needs only the new purpose and a separate artifact cap, against a new appendable artifact kind that would change intake's digest, chunk and sum rules. Window artifacts count against `intake_vm_history_artifacts`, not `intake_artifacts`. Intake keeps bytes in memory (HYB-191), so after a restart a window's bytes are `bytes_unavailable`; durable bytes depend on HYB-462. Provenance then still names the artifact and its digest, and facts stay countable through their collection. Registration states `Uploader = {system:collector, system}`, `Scan = not_run` (no scanner, D07), `Syntax = passed` (the collector parsed the window) and `Bodies = not_run` (`modules/intake/registry.go:199`, `:221`; `extraction.go:66-74`) (K5).
- **Origin.** Every collected fact carries `Origins`: the set of `{Collection, Artifact, Record}` that delivered it (`Record` is the line index within the window's bytes), outside the print. A repeat appends its collection by a journaled `origin_add` op only when no current origin is an effective collection of its subject, which happens only after an abandonment or a re-collection; at most 4 origins are kept and the oldest non-effective one is dropped first.
- **Use check.** A collected fact counts only while its subject (stream, day) has an effective, completed, countable collection and the fact's `Origins` contains it. The check reads `Effective` at use, never a recorded flag.
- **Standings.** `collection_running` (temporary: the day's collection is open); `collection_not_countable` (synthetic, permanent for that fact); `collection_superseded` (permanent: the effective collection did not redeliver the fact, so the source no longer reports it; it is listed for an adapter void).
- **Re-collection.** If a collection is abandoned (retired binding or operator step), the next completed one becomes effective without `Adopt` (`registry.go:593-595`), and redelivered facts gain it by `origin_add`. A later re-collection of a completed day stands `Newer` or `Duplicate`, and the collector never calls `Adopt`.
- **Operator facts (C3).** `operator` spans, `AcceptLoss`, `MeterGroup`, `HostScope` and organisation mappings carry `Origin{Proposal}` and count only after two-person approval; they are subject to `fact_in_use` like collected facts. Tests of countable paths use a test-only provider-mode profile passed through `connectors.Config.Profiles` in `_test.go` files, never registered by the server.
- **Retention links (C6).** Intake `Subject.valid` accepts `PurposeVMHistory` explicitly. When intake or connectors eviction is wired, `keep` must ask vmhistory whether an `Origins` entry names the artifact or collection; `collectionReferenced` gains that check.

## Counters by measured quantity (B4, D)

- **Quantity.** `Counter.Quantity` is required: `energy`, `power`, `cpu_used`, `memory_used`.
- **Kind.** `cumulative` (HB-200), `interval` (the amount of `[At - Interval, At)`) or `level` (the average level over `[At - Interval, At)`). Allowed pairs: energy with cumulative or interval; power, cpu_used and memory_used with level.
- **Units, all exact.** Energy `J`, `kJ`, `MJ`, `Wh`, `kWh`, `MWh` in microjoules; power `W`, `kW`; cpu_used `MHz`, `GHz`; memory_used the HB-200 size list. Profile label map turns a source label `KB` into `KiB` explicitly.
- **Integration.** A level reading gives level × seconds: power to microjoules, cpu_used to MHz-seconds, memory_used to byte-seconds. Literal test: 350.25 W over 300 s is 105,075 J; 2,400.5 MHz over 300 s is 720,150 MHz-s; 4,194,304 KiB over 300 s is 1,288,490,188,800 byte-s.
- **Groups.** Energy totals take `energy` and `power` counters; used CPU and used memory are separate totals. Overlap checks, roles and meter groups are scoped per group, so a used series never enters energy or triggers `counters_overlap` there.
- **Role (C2).** Required: `primary`, `redundant` (cross-check, never summed), `estimate` (never billed). The empty value is not summed and makes its group `incomplete` with `role_unstated`.
- **Parallel meters.** Two primary counters of one group that overlap withhold its total (HB-200). A two-person `MeterGroup{asset, group, members, additive}` declares disjoint meters that are summed. A redundant counter is compared with the primary at a profile tolerance and flags `meters_disagree`.
- **Still meter (C7).** A primary energy counter whose paired readings sum to zero over at least `still_seconds` while its host is alive adds `meter_still`; the result is `incomplete` until a two-person `AcceptLoss` settles it.
- **Epochs.** A counter that reaches `vm_readings` continues under a new id with the same meter identity, rolled at a day edge; epochs touch at one instant and never overlap.

## Observation basis, placements and identity (D)

- **Span basis (C2).** `event` (edges from events), `bracketed` (two equal snapshots with complete event coverage between), `extended` (filled from a present state), `operator` (two-person). The empty basis is not billable. Only `event`, `bracketed` and `operator` are billable; others make configuration `incomplete` with `basis_not_billable`. This closes the HB-200 gap where today's size becomes a past month.
- **Placement.** `Placement{VM, Host, From, To, Basis}`; a VM is on at most one host at a time.
- **Identity (C4).** `Asset.InstanceUUID` (`omitempty`). A live asset whose UUID matches a live asset of another source in the workspace with an overlapping lifetime is refused `asset_seen_elsewhere`.

## Settlement of boundaries, resets and replacements (D)

- **`boundary_rule`.** `none` (P default) keeps `boundary_not_read`. `pro_rata_seconds` splits a crossing paired segment or interval reading of `delta` microjoules over `[a, a + s)` by the cumulative function `F(t) = floor(delta × (t − a) / s)`; the part over `[t1, t2)` is `F(t2) − F(t1)`, so parts are non-negative and any split of `[a, a + s)` sums to `delta` exactly (C7). A settled result is `settled` with `boundary_settled`.
- **Alignment (C8).** At runtime a period edge or aggregate day edge that is not a multiple of a counter's interval from the Unix epoch, or not a multiple of 900 seconds, is `boundary_not_read` under `none` and `aggregate_misaligned` for aggregates; no zone offset is assumed.
- **Reset, replacement, gap.** Never estimated. A two-person `AcceptLoss{asset, group, from, to, reference}` settles those seconds as `unbilled`: the result is `settled` with `unbilled_seconds` and no energy is added; without it the result stays `incomplete`.

## Results and standings (D)

| Standing | Meaning | Billable |
| --- | --- | --- |
| `complete` | every second covered by billable, countable facts; no reason | yes |
| `settled` | covered except seconds settled by `boundary_settled` or `unbilled_seconds` under the recorded profile | yes, settlement shown |
| `incomplete` | any other reason: `basis_not_billable`, `role_unstated`, `meter_still`, `source_retention_exceeded`, `not_read`, `counters_overlap` and the HB-200 reasons | no |
| `not_applicable` | empty window | no |

Temporary refusals recover on recheck: `collection_running`, `use_pending`, `coverage_unavailable`, `energy_unavailable`, `dependency_unavailable`, `capacity_exhausted`. Permanent ones only release or supersede: `collection_superseded`, `collection_not_countable`, `energy_stale`, `facts_changed`, `fact_in_use`, `quantity_claimed`, `aggregate_overlap`, `period_not_whole_days`. A refusal names only what was checked.

## Daily aggregates and their approval (D)

- **Why.** Source retention is short (A); the aggregate is the reviewed, frozen record of a day.
- **Day edges (C9).** The server computes day edges from the workspace's billing zone (`vm_billing_zone`, default `UTC`, two-person change); a caller cannot supply days. Two aggregates of one asset never overlap, also after a zone change (`aggregate_overlap`); the day straddling a zone change is read from raw facts.
- **Content.** Per asset and day: configuration integrals per organisation and basis; used integrals; energy per primary group in microjoules; per-granule attribution shares for hosts (below); covered, uncovered and unbilled seconds; reasons; result; profile version and source sequence.
- **Lifecycle.** `ProposeAggregate` no earlier than `seal_after` past the day end; `ApproveAggregate` by a second person with `approve_vm_history_changes` rechecks the change number (`facts_changed`). Nothing approves automatically (owner question 5).
- **Correction.** A late fact for an approved day shows `superseded_pending` and needs a new revision by two persons; sealed consumers of the old revision are not changed.
- **Use.** Per day either the approved aggregate or raw facts, never both.

## Attribution (B3, D)

- **Granule.** The host energy counter's interval (300 s, P), aligned per C8. All attribution is computed per granule; a period is a whole number of granules, else `boundary_not_read`.
- **Host to VMs per granule.** A VM's weight is its allocated vCPU-seconds on that host in the granule (placement × span). Capacity is the host span's CPUs in logical CPUs (hardware threads, P, C10) × granule seconds. A VM's share of the granule's host energy is `floor(energy × weight / max(capacity, sum of weights))` microjoules. Idle is the rest and goes to bearer `msp`; it receives every floor remainder, so no customer is rounded up (P, C-f). Per granule `sum(VM shares) + idle = host energy` exactly.
- **Additivity.** A period's attribution is the sum of its granules' shares, so attribution(A) + attribution(B) = attribution(A ∪ B) for every organisation and for idle, exactly.
- **VM to organisation.** A granule's VM share goes to the organisation of the VM span covering the granule; a span change inside a granule splits it by `F` above. Seconds without organisation go to `unattributed`. Organisation keys map to ids by a two-person, effective-dated mapping checked through `vmhistory.Organisations` (`organisation_unmapped`).
- **Blocking (C10).** A host whose energy group or own configuration (CPUs not stated, `extended` basis) is not `complete` or `settled`, or any VM on it that is not, attributes nothing for that granule; the read lists the blockers (`host_capacity_unknown`, `vm_incomplete`).
- **Record (C-e).** One `Attribution{host, day, profile version, per-organisation and idle sums}` per host and billing-zone day, journaled in vmhistory; it is the single consumer of that host-day's energy use. A statement for any period of whole days (for example 15 December to 14 January) cites the records of those days, so a partial share is never needed; a period that is not whole days is refused `period_not_whole_days`.

## Single use of energy and of quantities (D)

- **Energy use.** `energyuse.Use{workspace, source, host, from, to, microjoules, consumer {kind, id}}`, `active` or `released`. Kinds: `vm_attribution` now (the attribution record); `costpool_power_basis` from HYB-199; `hawkeye_power_claim` for W-10.
- **Invariant.** In a workspace, no two active uses share a host with overlapping time, across all consumers.
- **At use.** Under `s.domain`: the host's energy over the period is `complete` or `settled` and equals the stated microjoules; `HawkEyeCoverage` and `PoolCoverage` answer `none`. `unavailable` refuses `coverage_unavailable`.
- **HawkEye now.** The port answers `unavailable` for every host except those two persons declared `HostScope none` for a period. That declaration is the only way energy is used now.
- **Statements cite shares.** A per-organisation usage statement cites, per day, the record's share for that organisation; any number of organisations cite one record. A record and its use are released only while no citing statement is sealed.
- **Write order (C-d, K6).** Each record states `UseExpected`, true exactly when `energy_charge` was on when it was written. The record is appended to the vmhistory journal first, then, when expected, the use to the energyuse journal, both under `s.domain`. At start a reconciliation compares the two only for records that expect a use: such a record without its use stands `use_pending` and can be cited for energy by no statement until the use is taken again or the record released by an explicit step; a use whose record is missing answers `energy_stale` and is released only by an explicit step. A record with `UseExpected = false` is never `use_pending`. Neither is repaired silently.
- **Recheck.** At readiness, link and seal: `energy_stale` (permanent: a fact, aggregate, mapping or record changed) apart from `energy_unavailable` (temporary: port or collection).
- **Energy charge off.** Profile `energy_charge = off` (P): records are computed and shown with `UseExpected = false` and take no energy use, so nothing blocks a later cost-pool or HawkEye consumer, and no statement carries an energy line. Switching it on (two persons) applies to records written afterwards; an older record must be superseded by a new record of the same host-day before its energy can be cited.
- **Allocated against used.** Profile `cpu_basis`, `memory_basis`: `allocated` (P) or `used`, one per dimension, never both.
- **Quantities.** In a workspace a VM, dimension and second appear in at most one sealed statement (`quantity_claimed`).

## Billing units and rates (D)

- **Units (P).** vCPU-hour, memory GiB-hour, disk GiB-hour, energy kWh; quantum `0.000001`, `floor` per line, remainder recorded on the line.
- **Rating (C11).** Statements become `rating.Line` with class `other` and SKUs `vm.vcpu_hour`, `vm.memory_gib_hour`, `vm.disk_gib_hour`, `vm.energy_kwh`, and an empty `Cost`. Only quantity-based rules (`unit_price`, `graduated`, `volume`) can price them; a cost-based rule excludes them as `cost_not_known`, which is shown truthfully. No rate is set here (owner question 3); no production billing consumer is wired.

## Corrections (C12, D)

- **Voids.** The adapter voids with `withdrawn_at_source`. `wrong_report` and `operator` voids, `AcceptLoss`, `MeterGroup`, `HostScope`, mappings, zone and profile changes, and `operator` spans need two persons.
- **In use.** A fact inside an approved aggregate or an active energy use is refused `fact_in_use` at propose and again at approve and apply, under the same lock.
- **Refusals.** Order, bare codes, rights, proposer recheck and lost-right close follow HYB-193 11.2-11.4; assistants and API clients are refused for proposals and approvals.

## Profile (D)

`vmhistory-profile-v1`, versioned, two-person change, recorded per aggregate, settlement and attribution record: counter label map (name to quantity, kind, unit, role, interval), streams collected, retention per interval, `boundary_rule`, billable bases, `still_seconds`, redundant tolerance, `energy_charge`, `cpu_basis`, `memory_basis`, granule, capacity unit, quantum and `seal_after`. A profile change never changes an approved aggregate or a sealed statement.

## Capacity, persistence, journal and replay (B5, D)

**Capacity per binding per year** (reference: 50 hosts, 500 VMs, 300 s samples; defaults collect inventory once a day, events and samples hourly, host primary energy only, P). Byte figures are assumptions (section 1) measured in steps 4 and 6; step 4 measurements are marked *measured* and keep the conservative assumption where it is larger.

| Item | Formula | Default collection | With used and redundant series |
| --- | --- | --- | --- |
| Connector collections | 3 streams × 365 days | 1,095 | 1,095 |
| Restart allowance (connectors journal) | 365 restarts × 3 running collections × 2 ops × about 600 B | about 1.3 MB | about 1.3 MB |
| Connectors journal: pages and ops | about 70 records per binding-day × about 400 B × 365 | about 10 MB | about 10 MB |
| Window intake artifacts | inventory 365 + events 8,760 + samples 8,760 | 17,885 | 17,885 |
| Intake journal | artifacts × about 1 KB | about 18 MB | about 18 MB |
| Intake records | none: rowless artifacts | 0 | 0 |
| Intake bytes in memory | held only until the window is applied (below) | at most one window per running collection | same |
| Samples per day | series × 288 | 14,400 | 316,800 |
| Readings per year | samples × 365 | 5.3 million | 116 million |
| vmhistory journal: readings | readings × 120 B (*measured* 57 B in window records, `TestMeasuredJournalBytesPerReadingAndOrigin`) | about 630 MB (*measured* about 300 MB) | about 13.9 GB (*measured* about 6.6 GB) |
| vmhistory journal: inventory and events | about 200 changes a day × 300 B | about 22 MB | about 22 MB |
| vmhistory journal: checkpoints and window markers | 17,885 × 2 × 100 B | about 4 MB | about 4 MB |
| vmhistory journal: `origin_add` allowance | 12 re-collected days × (1,100 spans and placements + 14,400 readings) × 100 B (*measured* 57 B per re-delivered reading; spans and placements carry their whole form, about 250 B, not measured) | about 19 MB | about 380 MB |
| Origins per fact | 1 to 4 kept, oldest non-effective dropped first; each extra origin about 50 B of memory per reading (*measured*: 354 B with one, 402 B with two) | 1 | at most 4 |
| Retained proposals | pending at most 10,000 per source (`ErrLimit`); decided proposals stay and are bounded only by `vm_workspace_journal_mib`, about 300 to 700 B per proposal and decision record | small | small |
| vmhistory journal: daily aggregates | (50 hosts + 500 VMs) × 365 approved days × (proposal + approval + 2 × 200 B framing); *measured* 767 B per host proposal with one energy counter and 1,373 B per VM proposal with two organisations and two used series, 112 B per approval (step 8); `vmAggregateBytesPerSourceYear` = 50 × 365 × (767 + 112 + 400) + 500 × 365 × (1,373 + 112 + 400) = 367,354,250 B | about 367 MB | about 380 MB or more |
| vmhistory journal: attribution records | 50 hosts × 365 × (record + 200 B framing); *measured* 1,252 B for ten organisations (step 9), counted as 1,300 B; `vmAttributionBytesPerYear` = 27,375,000 B | about 27 MB | about 27 MB |
| vmhistory journal total | sum (`vmJournalBytesPerSourceYear` = 1,069,526,250 B) | about 1,070 MB | about 14.7 GB |
| Start-up memory | whole journal read by `load()` plus about 200 B per reading held (*measured* about 354 B with one origin and 402 B with two; the capacity read now uses 400 B, which is not conservative at 3 or 4 origins, about 450 to 500 B) | journal size + about 1.1 GB per binding-year (*measured* about 2.1 GB) | not supported at defaults |
| Start-up time | replay of every op | *measured* replay of one reference day (14,400 readings) in about 16 to 30 ms on the development machine, so about 6 to 11 s per binding-year, journal reading and decoding not included | not supported at defaults |

- **Derived defaults.** Sources per workspace 1 (2 before the step 8 review); workspaces 2; 1,024 MiB per workspace; 2,048 MiB in total. `connector_collections` must be at least sources × 1,095 × retained years. Window artifacts use their own cap `intake_vm_history_artifacts` 40,000 per workspace (1,000–1,000,000), about 1.1 years for two bindings. One source at reference size, daily aggregates and attribution records included, reaches the 1,024 MiB workspace budget in 366 days (376 before step 9); two sources would reach it in 188 days, so the default is one source. Start is refused (`ErrConfig`, named `vm_sources`) when `vm_workspace_journal_mib` × MiB × 365 / (`vm_sources` × 1,069,526,250 B) is below 365 days; at least 1,020 MiB per workspace holds one source-year (994 before step 9). The used and redundant series are off; switching them on is refused when the capacity check fails.
- **Bounds (C-b).** `vmhistory_journal_max_mib` is capped at 4,096 like the connectors and intake journals (`connectorsettings.go:52`, `intakesettings.go:42`). `load()` reads the whole journal into memory (`modules/appendjournal/journal.go:130-136`), so the installation needs memory for the journal plus the held readings; the `capacity` read states both.
- **Intake bytes (R2, K5).** `MarkUnavailable` only flags an artifact (`modules/intake/journal.go:218-236`). Window bytes are therefore never handed to the server keeper (`keepFile`, `apps/api/server/intakeupload.go:320`): they live only in the collector's buffer for the window, are dropped after the facts are applied and the artifact marked unavailable, and at start `holdsSource` finds nothing for them (`apps/api/server/intakejournal.go:112-114`). This bounds memory. Re-verification of bytes waits for durable bytes (HYB-462).
- **Start-up check.** `ErrConfig` when `vm_workspace_journal_mib × vm_workspaces > vmhistory_journal_max_mib`; when collections or window artifacts per workspace are below one year of the configured sources and streams; or when `vm_batch` × 256 B (`vmBatchSanityFactBytes`, a typical fact, not the largest) exceeds half of `appendjournal.MaxLine` (524,288 B), which is why `vm_batch` defaults to 2,000 within 1–2,048 (K2). This is a loose sanity bound only: the guard is that step 4 splits every window record by bytes as well as by `vm_batch`, so no record passes `RecordBound` whatever the fact size.
- **Shared journals (K4).** vm collection also writes the intake journal (256 MiB default; about 1 KB × 17,885 artifacts, about 18 MB per binding-year) and the connectors journal (256 MiB default; about 49 pages plus about 20 ops per binding-day, about 10 MB per binding-year). vm_history may use at most `vm_intake_journal_share` percent of the intake journal (30, range 1–50, P) and `vm_connector_journal_share` percent of the connectors journal (25, range 1–50, P); two workspaces of two sources need 73,256,960 B of intake journal a year, which fits 30% of 256 MiB (80,530,636 B) and not 25%. The check (`vmSharedJournalError`) refuses a configuration whose sources need more than that share for one year, and collection is refused with `capacity_exhausted` before the share is passed, so cost uploads and cost collection are never starved. The `capacity` read shows both shares.
- **At a cap (C-c).** Writes are refused before append with `capacity_exhausted` (temporary), so a budget never becomes a failed append that stops every workspace. The collector stops for that workspace only and raises an operator alert through the job failure record that names the action: raise `vm_workspace_journal_mib`, `intake_vm_history_artifacts`, `connector_collections`, a journal share or the intake or connectors journal bound in the installation settings within `vmhistory_journal_max_mib` (at most 4,096) and restart. While `Evict` is unwired no other step clears it; past 4,096 MiB nothing does until D06. The `checkpoints` read lists windows at risk: those whose source retention ends within `window_lag` × 6.
- **Journal records (C-a).** `appendjournal.MaxLine` is 1 MiB (`journal.go:18`). A window's facts are validated whole, then appended as records of at most `vm_batch` facts each (each under half of `MaxLine`), then a closing `window_applied` marker, then applied. Replay applies a window only when its marker is present; a crash before the marker leaves nothing applied, and the window is fetched again as repeats.
- **Journals.** One `appendjournal` journal under `<data>/vmhistory/` and one under `<data>/energyuse/`. Settings and the profile first, then ops, each with its applied time.
- **Failure and replay.** A failed append stops writes (503). Replay uses the recorded settings, profile and times and reproduces sequence and change numbers. Corrupt, truncated or settings-less journals give `ErrConfig`.
- **Locks.** Per-workspace mutexes and atomic global caps as in `reconcile/locks.go`.
- **Encoding.** New fields `omitempty`; pins per op; connectors, intake and HB-200 results unchanged.

## Retention (D)

`Evict` removes voided facts and raw readings older than retention that lie wholly inside approved, unsuperseded aggregates with no active energy use, leaving tombstones; ids are never reused. HYB-193 step 10 lessons F1 (recheck `keep` under the lock), F3 (an unavailable port keeps), F4 (the later of change and approval) and F5 (registry clock, 30-day floor) apply. `Evict` stays unwired (D06).

## Rejected alternatives

- vCenter facts through `sourceenvelope`: it carries cost lines, not spans, placements or counters.
- One connectors subject per window: it exhausts collections within months (B5).
- An appendable chunked intake artifact per stream-day: intake needs the whole digest, size and row sums at registration (`modules/intake/registry.go:187-256`); changing that is a larger change to a shared module than a purpose and a cap (R2).
- Counting facts of an abandoned collection for windows the effective one marks `window_expired`: it makes countability depend on two collections; recording restarts as interruptions keeps one collection per day (R1).
- Interpolating a cumulative counter by value: it invents a reading; `F` conserves the measured delta.
- Ratio shares over a whole period: not additive over periods (B3).
- VM-level vSphere power as VM energy: an estimate that would double the host meter.
- Reusing HYB-195 `powerclaims`: keyed by HawkEye source and team and not built; W-10 joins `energyuse` through its port.

# 3. Provisional defaults

All are **P**: conservative, changeable, recorded for HYB-453. Integer settings use `AccessSetting`; 0 means the conservative value.

| Decision (blocked item) | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| vCenter version and endpoint | none; only `synthetic-vcenter` / `vcentersim-v1`; `vmware-planning` `undecided` | constants; connectors profile | D07 |
| Counters | host `power.energy.summation` energy interval J 300 s primary; `power.power.average` power level W redundant; VM power estimate; `cpu.usagemhz.average` cpu_used level MHz; `mem.consumed.average` memory_used level KiB (label `KB`) | profile label map | A |
| Streams collected | inventory, events, host primary energy; used, redundant and estimate series off | profile `streams` | B5 |
| Source retention | 20 s: 1 h; 300 s: 24 h; older `window_expired` | profile `retention` | A |
| Windows | events and samples 3600 s (300–86400), inventory 86400 s (3600–86400), as pages of a stream-day; lag 600 s (60–86400) | settings `vm_query_window`, `vm_inventory_window`, `vm_window_lag` | HB-13; B5 |
| Restart and expiry | a `Collecting` collection records `process_restarted` at start and resumes; `resume_not_permitted` unless the binding is retired; an expired window is a zero-row `window_expired` page | constants | R1; K3 |
| Shared journal shares | vm_history at most 30% (1–50) of the intake journal and 25% (1–50) of the connectors journal | settings `vm_intake_journal_share`, `vm_connector_journal_share` | K4 |
| Window bytes | one rowless intake artifact per window registered by `system:collector` with scan and bodies `not_run`, syntax `passed`; bytes dropped and marked unavailable once applied, never kept by the server keeper; durable bytes wait for HYB-462 | constant | R2; K5 |
| Boundary settlement | `none`; `pro_rata_seconds` by `F` available | profile `boundary_rule` | HB-200 |
| Reset, replacement, gap, still meter | never estimated; two-person `AcceptLoss`; `still_seconds` 3600 (300–86400) | profile | HB-200 |
| Billable bases and roles | `event`, `bracketed`, `operator`; empty basis or role never billable or summed | constants | C2 |
| Parallel meters | overlapping primaries withhold; additive groups two-person; tolerance 200 bp | profile `redundant_tolerance_bp` | HB-200 |
| Daily aggregates | billing zone `UTC`; proposed 48 h (24–720) after day end; two-person | settings `vm_billing_zone`, `vm_seal_after_hours` | question 5 |
| Allocated against used | allocated | profile `cpu_basis`, `memory_basis` | question 2 |
| Billing units | vCPU-hour, GiB-hour, kWh; quantum 0.000001, floor, remainder recorded; class `other` | profile | D-03; question 3 |
| Rates | none | none | question 3 |
| Energy charge | off | profile `energy_charge` | question 4 |
| Attribution | granule 300 s; capacity in logical CPUs; VM shares floored, idle to `msp` takes every remainder; one record per host and billing-zone day | profile `granule`, `capacity_unit` | C10; C-f; C-e |
| HawkEye and pool overlap | ports `unavailable`; two-person `HostScope none` per host and period | constant | W-10 deferred; HB-198 |
| Limits (C1) | sources per workspace 1 (1–55); assets per source 20000 (10–1000000); spans per asset 2000 (10–100000); placements per asset 2000 (10–100000); counters per asset 32 (2–1000); readings per counter 200000 (1000–2000000); batch 2000 (1–2048); page 500 (1–1000); longest period 366 days (1–366); longest gap 900 s (1–86400, at most the period); workspaces 2 (1–4096); window artifacts 40000 (17885–1000000); since the step 8 review some range values cannot pass the start-up checks alone (`vm_workspace_journal_mib` and `vmhistory_journal_max_mib` below 1,020, `vm_sources` above 4 at 4,096 MiB) | settings `vm_sources`, `vm_assets`, `vm_spans`, `vm_placements`, `vm_counters`, `vm_readings`, `vm_batch`, `vm_page`, `vm_max_period_days`, `vm_max_gap_seconds`, `vm_workspaces`, `intake_vm_history_artifacts` | D02 |
| Journal | 2048 MiB total (1–4096); 1024 MiB per workspace (1–4096); product checked at start | `vmhistory_journal_max_mib`, `vm_workspace_journal_mib` | B5 |
| Retention | 3650 days (30–36500); `Evict` unwired | `vmhistory_retention_days` | D06 |
| Rights | `operate_vm_history`, `approve_vm_history_changes` | constants | HYB-193 11.2 |

Sizing note: 200,000 readings per counter is about 1.9 years at 300 s, so 32 counters per asset hold decades of epochs; 2,000 placements hold about five years of daily vMotions.

# 4. Review conditions expected

- **Financial.** Exact microjoules and quantities, no float; `F` conserves; reset energy never estimated; `settled` never shown as `complete`; the energy-use invariant across consumers and replay; granule additivity; idle never spread; allocated and used never both; aggregate and raw never both for one day.
- **Tenant and security.** Workspace, connection and source from the binding; `source_bound_elsewhere`; `asset_seen_elsewhere`; another workspace's id indistinguishable from a missing one; the `Reader` method set pinned; no network imports; synthetic never countable; two-person flows with proposer recheck.
- **DBA.** Journal format, whole-window records, `origin_add`, capacity check at start, `capacity_exhausted` before append, replay with recorded times, `omitempty`, pins.
- **Public contract.** Additive connectors operation and kind, intake purpose, commands, reads, rights and `x-reads`; bare refusal codes.

# 5. Steps

Each step merges on its own, keeps `go test -race ./...` green and files under 1,500 lines, and records its review in `docs/features/HYB-201/review.md`. Every step after 4 that touches encoded types repeats the journal pins.

## Step 1. Guards, locks, limits, settings and the profile (~750; DBA and financial review)

- Forbidden imports for `vmhistory`, `vcentersim`, `energyuse`; server importer allowlist.
- Per-workspace mutexes, workspace cap, every `Limits` field as a setting (C1), `intake_vm_history_artifacts`, `vmhistory_journal_max_mib` capped at 4,096 (C-b), the capacity checks at start including `vm_batch` against `MaxLine` (K2) and the intake and connectors journal shares (K4), the `capacity` read with journal size, held readings, shares and projected exhaustion (C-c), `vmhistory-profile-v1` with two-person change.
- Tests: every setting at minimum, maximum, out of range and 0; concurrent opens admit exactly the cap; each over-budget configuration gives `ErrConfig`; the `vm_batch` default is pinned at 2,000 and 2,049 is refused (K2); a share setting past its year's need gives `ErrConfig`; the alert text names the settings to raise.
- Delivered and deferred (step 1 review N2). Start-up `validate()` checks `vm_batch` against `MaxLine`, `vm_workspace_journal_mib × vm_workspaces` against `vmhistory_journal_max_mib`, and `intake_vm_history_artifacts` against `vm_sources × 17,885`. `vmSharedJournalError` (the intake and connectors journal shares and `connector_collections ≥ vm_sources × 1,095`) is written and tested but not called at start, because existing configurations with 1 MiB journals run no VM collection; it is wired into `validate()` in step 6. The setting notes state both share formulas: `vm_workspaces × vm_sources × 17,885 × 1,024 B` within the intake share and `vm_workspaces × vm_sources × 11,534,000 B` within the connectors share.

## Step 2. Quantities, kinds, units, roles and meter groups (~950; financial and DBA review)

- `Quantity`, `Kind`, units, microjoules, level integration, groups, required `Role`, `MeterGroup` fact type, `meters_disagree`, `meter_still`, epochs.
- Tests: the literal vCenter-like values in section 2; a used series never enters energy; empty role `role_unstated`; extended HB-200 property model.

## Step 3. Basis, placements, identity and provenance (~850; financial and tenant review)

- `Span.Basis` with empty not billable; `Placement`; `InstanceUUID` and `asset_seen_elsewhere` (C4); `Origins` with `origin_add`; operator origins (C3); label map for `KB`.
- Tests: `extended` never complete; a VM on two hosts at once refused; a utilisation input refused; a repeat from another collection writes nothing while an effective origin exists, and appends its origin only after the effective one is gone.

## Step 4. Journal and replay (~800; DBA and financial review)

- Settings and profile first; ops with times; window records split at `vm_batch` facts with a closing `window_applied` marker (C-a); `capacity_exhausted` before append; failed append stops writes.
- Tests: replay equals live state; pins per op; a window failing mid-validation writes nothing; a window of exactly `vm_batch` facts and one more, each record under half of `MaxLine`; a crash before the marker replays to no change; measured bytes per reading, start-up memory and replay time recorded against the assumptions.
- Condition (step 1 review N5): the registry reads its clock before taking the workspace lock, so two operations can apply out of time order; step 4 either reads the clock inside the workspace lock or makes replay accept per-op times that are not monotonic.
- Step 4 implementation.
  - One `appendjournal` journal at `<data>/vmhistory/journal.jsonl`, opened at start after the reconciliation journal; no collector, command or route. Records: `settings` and `profile_install` first, then `admit`, `asset`, `span`, `placement`, `counter`, `readings`, `origin_add`, the four voids, `proposal` with approve, withdraw and close, the profile changes, `window` and `window_applied`. Each record states its applied time; new fields are `omitempty`.
  - Collected writes apply under the workspace lock with an undo log, then append, and roll back when the append is refused (`capacity_exhausted`) or fails; voids and two-person decisions check, append, then apply, as in reconciliation. A failed append stops every later write with `ErrJournal`; reads keep answering from the state that was journaled.
  - `ApplyWindow` validates and applies a whole window, then appends records of at most `vm_batch` facts and under `RecordBound` (half of `MaxLine`) each, then the `window_applied` marker. Records hold only the facts that changed something; a window carries its collection and artifact once, each fact its record index, and readings use a compact sample form. Replay applies a window only at its marker; records without a marker are ignored, and a later first part replaces them. A series split across records is joined again; a window states each counter at most once.
  - Replay uses the recorded settings and times and asks no port: an origin is added when the record says so and the collection is not already listed, dropping the oldest beyond 4, so origin order and drop-oldest replay exactly. A record that changes nothing, names a missing fact or fits no kind is refused and the start fails with `ErrConfig`. Per-op times need not be monotonic (N5: replay accepts them; the clock is still read before the lock).
  - `capacity_exhausted` is refused before append against `vm_workspace_journal_mib` and `vmhistory_journal_max_mib`, estimating each record as its body plus 200 B of framing. The capacity read reports the measured journal size (`JournalMeasured`) and held readings.
  - Step 3 carry-forwards: pending proposals count against the cap of 10,000 and decided ones do not; the test-only `putMeterGroup` and `voidMeterGroup` moved into a test file; the capacity rows above added.
  - Deviation: a record is split by bytes as well as by `vm_batch`, because a span or counter with 128-byte identifiers is larger than 256 B; the start-up `vm_batch` × 256 B check stays as a loose sanity bound, not the guard.
  - `Fits` checks counts and the longest gap against the current settings at start; it does not check span length against a lowered `vm_max_period_days`.

## Step 5. Connectors additions, synthetic vCenter and Reader (~900; security and public-contract review)

- Connectors: `fetch_vm_history`, `source_history`, `paired` and `Subject.valid` additions, `vcentersim-v1`, capability for `synthetic-vcenter`; new `LossReason` `process_restarted`; `fetch_vm_history` subjects use the existing Pages shape (K1); pins of the HYB-185 journal unchanged. Intake `PurposeVMHistory` in `Subject.valid` (C6) with the rowless window shape and its own artifact cap (R2); intake pins unchanged.
- `modules/vcentersim`: two hosts, twelve VMs, three months, a resize, a vMotion, a reset, a replaced meter, a gap, a still meter, a redundant meter, a VM estimate, a DST month, `KB` labels; `FaultPlan` with 429, lost access, expired windows, out-of-order events; `Fixture()` digest.
- Tests: `Reader` method-set pin; digest pin; existing operations and kinds unchanged; every fault reproducible.

## Step 6. Collector with stream-day subjects, windows and checkpoints (~1000, split 6a/6b; security, tenant and financial review; re-review)

- `apps/api/server/vmcollect.go`, job kind `vm_collect`, worker `system:collector`. Flow: binding; per stream from the checkpoint; day subject `Start` with `Shape = Pages` and `Cursor` = the checkpoint window, or `Resume`; per window: fetch, register the window artifact, apply facts with origins, `ReceivePage` with cursor and next, checkpoint, drop the bytes and mark them unavailable; expired windows as zero-row marker pages; day `Complete` after the page with next `""`.
- Server start (R1, K3): `Collecting` `fetch_vm_history` collections get `AccessLost(process_restarted)` instead of `Abandon` (`connectorjournal.go:143-147`); `Interrupted` ones are left; other operations unchanged. `resume_not_permitted` and `vmhistory.collection_abandon`.
- Capacity (K4): refuse with `capacity_exhausted` before the intake or connectors journal share is passed.
- `source_bound_elsewhere` (C5); `collectionReferenced` and intake `keep` consult vmhistory origins (C6).
- Tests: a restart mid-day records `process_restarted`, resumes the same collection and completes it; repeated restarts in one day; a sourcesim collection running at start is still abandoned; a crash between facts and checkpoint and between facts and `Complete` resumes the same collection, and facts count only after `Complete`; a day started at a mid-day checkpoint completes, its pages beginning at the checkpoint cursor and `gaps()` needing only the ended chain; two windows with equal facts never share a checksum; a collection already `Interrupted` at start is left and the start succeeds; a refused `Resume` abandons under a retired binding and otherwise stands `resume_not_permitted` with no fetch; the window bytes are not held by the server keeper after apply or after a restart; a workspace at its intake or connectors journal share refuses vm collection while a cost upload still succeeds; an outage longer than retention yields zero-row `window_expired` pages, the day completes and results over those windows are `incomplete`; an abandoned day re-collected counts redelivered facts and marks the rest `collection_superseded`; `window_expired`; a binding retired mid-run; a workspace at its cap refuses with `capacity_exhausted` and lists windows at risk while another workspace continues.
- Condition (step 1 review N2): wire `vmSharedJournalError` into `validate()` before any collection runs, so a configuration whose shares or `connector_collections` cannot hold one year is refused with `ErrConfig` at start.

## Step 7. Settlement (~700; financial review; re-review)

- `boundary_rule` with `F`; runtime alignment (C8); `AcceptLoss`; `settled`, `unbilled_seconds`.
- Tests: the settlement properties; with `none`, energy results equal HB-200 exactly (energy only; configuration changes by basis, C2).
- Step 7 implementation.
  - Results gain `settled` beside `complete`, `incomplete` and `not_applicable`; energy and used results gain `Settlements` (`boundary_settled`, `unbilled_seconds`), energy `Settled` (boundary-settled seconds) and both `Unbilled` seconds, all `omitempty`. A result is `settled` only when no reason remains and a settlement was applied; any remaining reason keeps it `incomplete`. A `settled` result whose seconds are all unbilled states `0` joules rather than an empty total.
  - `pro_rata_seconds` settles only the energy group. A paired segment that crosses a period edge is split by `F` only when every crossed edge is a multiple of 900 s and of the counter's interval from the Unix epoch, and the whole segment touches no expired window; otherwise it stays `boundary_not_read`. With aligned edges an interval reading never crosses, so in practice only cumulative segments are split. Used CPU and memory keep `boundary_not_read` under either rule.
  - `AcceptLoss{ID, Asset, Group, From, To, Reference}` is a two-person proposal kind `accept_loss`, voided by the two-person `accept_loss_void` (`wrong_report` or `operator`); `fact_in_use` is checked over its seconds at propose and approve. It must lie within the asset's life, must not overlap a live loss of the same asset and group, and counts against `vm_spans` per asset. The read is `Losses`. No server command or route is added in this step.
  - An accepted loss settles, inside its seconds only: a reset, decrease or gap segment (its in-period part wholly inside accepted seconds), unread seconds (every unread stretch of the period wholly inside), and a still run. It never removes counted energy and never clears `boundary_not_read`, `counters_overlap`, `role_unstated`, `meters_disagree`, `no_counter`, a provenance standing or `source_retention_exceeded`. Seconds that touch an expired window are never accepted.
  - N1: an accepted loss over a still member's run clears `meter_still` for those seconds and keeps every member's energy in the total, so the other members' energy is never dropped; the still member contributes its zero.
  - N4 procedure: a new epoch of an additive member is outside the group and overlaps the other members, so the total is withheld (`counters_overlap`). Void the group by `meter_group_void` and approve a new additive group naming both epochs and the other members; epochs touch only at a day edge, so the new group sums them (`TestAnEpochRolledOutOfAnAdditiveGroupIsReDeclaredNamingBothEpochs`).
  - Step 6a condition: an expired window of any stream of the source that overlaps a result's window makes configuration, energy and used results `incomplete` with `source_retention_exceeded`; a crossing segment that touches an expired window is never settled.
  - Deviations (conservative): `source_retention_exceeded` applies to all results of every asset of the source, not only to the expired stream's quantities; when accepted unbilled seconds leave the period uncovered and a full redundant meter exists, the cross-check cannot run, so the result is withheld with `meters_disagree` and no settlement (step 7 review B1, option c); settlement is computed at read time and recorded only through the result's profile version, as no settlement record is journaled before step 8.
- Step 7 review carry-forwards (financial review: CHANGES REQUIRED, B1 and T1 corrected in step 7).
  - Expired checkpoint marks change results without bumping `Sequence` or `Change`; any freshness or caching key must include the checkpoint marks, or marks must touch the source sequence.
  - A late reading over accepted unread seconds turns `settled` into `complete` with more energy. The step 8 aggregate freezes the day and step 10 keeps the at-use equality recheck; consider requiring a loss over unread seconds to lie behind a completed checkpoint.
  - Define whether `Covered` and `Unbilled` are disjoint before the aggregate persists them; an accepted still run is counted in both today.
  - Consumers gate on `Result` only, never on `Settlements`, and read `Joules` only from `complete` or `settled` results.
  - A profile change re-settles past periods at read time until step 8 records the profile version per aggregate.
  - Step 8 scopes `source_retention_exceeded` per day, so one expired window does not withhold a whole month.
  - The step 8 aggregate and the step 13 screen show `settled` with its unbilled seconds, never a plain 0 kWh as if complete.
  - A stretch-wise redundant comparison (option a) may replace the B1 withholding.

## Step 8. Daily aggregates (~800; financial and DBA review; re-review)

- Server-computed days from the billing zone, `aggregate_overlap`, `aggregate_misaligned` (C8, C9); propose, approve, withdraw, supersede; day selection.
- Tests: a month of aggregates equals the raw month; a zone change; a late fact after approval; two persons required; replay.
- Step 8 implementation.
  - An aggregate is a two-person proposal of kind `aggregate` in the existing vmhistory proposal flow (`ProposeAggregate`, then `ApproveProposal`, `WithdrawProposal` and `CloseProposal`). The server computes the content: the caller names an asset and a calendar date, and the registry derives the day's edges from the workspace's billing zone and freezes the `Usage` result of exactly those edges, with its profile version, source sequence and asset change, in the proposal record. A caller-stated aggregate is refused (`ErrInvalid`) outside replay. Approval moves it to `approved`; a later revision of the same day (`Revision` n + 1, `Supersedes`) turns the earlier one `superseded`, which stays readable as it was. No server command or route is added in this step.
  - Freezing. An approved aggregate is never recomputed for use: `Aggregates` returns the frozen record and `Days` presents it only while it is current. At read time the day is recomputed under the recorded profile version to state its standing: empty when the recomputation equals the frozen result; `collection_running` or `dependency_unavailable` (temporary) when the recomputation carries that standing, for example during a collections-port outage; otherwise `superseded_pending` (the facts, the checkpoint marks or a provenance standing no longer give the frozen result), and a new revision then needs two persons. Comparison is by the canonical encoding of the result without `Sequence` and `Change`, so expired checkpoint marks, which bump neither, are seen (step 7 carry-forward 1), and changes to the asset outside the day are not.
  - Refusals. `ProposeAggregate` first refuses, in order: `ErrInvalid` (identifiers or date); `ErrJournal` (stopped); `ErrRejected` (no profile installed, `Profile = 0`, step 2 carry-forward); `ErrNotFound` (source); `ErrConflict` (the identifier names another proposal; an identical repeat returns the earlier view); `ErrNotFound` (asset); `aggregate_overlap` or `dependency_unavailable` from day selection (a date straddling a zone change, or a zone that does not load); `ErrLimit` when the encoded proposal record would pass `RecordBound`. Then, at propose and again at approve, in this order: `ErrNotFound` (asset); `aggregate_overlap` (an approved aggregate of the asset overlaps other than the exact day it supersedes) or `facts_changed` (the predecessor is no longer the approved revision of the asset) or `aggregate_overlap` (a pending aggregate proposal of the asset overlaps); in replay nothing further; `aggregate_misaligned` (a day edge off the 900 s grid or off the interval of a live counter of the asset, C8); `facts_changed` (the active profile version differs from the frozen one); `aggregate_not_due` (temporary: before `seal_after_hours` of the active profile past the day end); `collection_running` (temporary: a stream of the profile's `streams` has no checkpoint at or past the day end); `collection_running` or `dependency_unavailable` (temporary: the recomputed day carries that standing); `facts_changed` (the recomputed result differs from the frozen one); `aggregate_overlap` (a revision while the approved day's standing is empty). Replay applies the recorded content and checks only overlap; it asks no port and no clock.
  - Billing zone. A workspace starts in `UTC`. `ProposeZone`, `ApproveZone`, `WithdrawZone` and `CloseZone` change it by two persons; the change starts at a future midnight of the new zone that lies on the 900 s grid, after the last change, and is refused once its start has passed before approval. Names are IANA names loaded from the embedded `time/tzdata`, so day edges do not depend on the host's zone files; `Local` is refused. Aggregates record their computed edges, so replay does not depend on the zone database. A date whose day under its zone crosses a later zone change belongs to no aggregate; `Days` reads those hours raw as an unnamed piece.
  - Day selection. `Days(asset, first, last)` returns, per day or straddled piece, either the approved aggregate (with its revision and standing) or the raw result under the active profile, never both; a day partly covered by an approved aggregate of other edges is shown `incomplete` with `aggregate_overlap`. When an approved day's standing is not empty, `Result` is presented `incomplete` with the standing as its only reason and no amounts, and the frozen result is given apart in `Frozen`, so a consumer that gates on `Result` cannot use it (step 8 review B2). A day is usable only when its standing is empty and its `Result` is `complete` or `settled`; consumers read `Joules` only from such a day (step 7 carry-forward 4), and step 10 rechecks the standing under the same lock at use. `Days` gives no total.
  - Day edges. A local day starts at the first instant whose local date is that date, found by search over the zone's offsets, so a zone whose midnight does not exist on a transition day (America/Santiago, America/Havana) starts the day at the transition and a repeated midnight starts it at the first occurrence; a zone change must start at such an instant. `Days` refuses (`ErrInvalid`) instead of producing an empty piece (step 8 review B1).
  - `source_retention_exceeded` is scoped per day: an expired window withholds only the days whose edges it overlaps (step 7 carry-forward 6).
  - `Covered` and `Unbilled` are disjoint: seconds settled as unbilled are not covered, also for an accepted still run, so `Covered + Unbilled ≤ Window` and `Covered + Uncovered = Window` hold for energy and used results (step 7 carry-forward 3). This changes the `Covered` of a raw result with an accepted still run; nothing else changes.
  - A `settled` day keeps `Settlements` and its `Unbilled` or `Settled` seconds; an all-unbilled day states `0` joules with `unbilled_seconds`, never a plain complete zero (step 7 carry-forward 7).
  - Journal: new kinds `zone_propose`, `zone_approve`, `zone_withdraw`, `zone_close` with an `omitempty` `zone` field; the aggregate rides the existing `proposal` kind with an `omitempty` `Aggregate`. Existing pins are unchanged; the new records are pinned in `TestAggregateAndZoneRecordsReplayAndArePinned`.
  - Deviations (conservative): an aggregate is proposed only after every collected stream's checkpoint passed the day end, which answers step 7 carry-forward 2 by freezing only collected days instead of requiring losses to lie behind a checkpoint, and the accepted-loss rule itself is unchanged; a temporary standing in the day refuses the proposal rather than freezing it; a revision of a day whose facts did not change is refused `aggregate_overlap`, so a profile change never re-settles an approved day (carry-forward 5); a profile change between proposal and approval refuses `facts_changed`; zone changes are never retroactive; the aggregate holds the configuration per organisation as `Usage` gives it, not split per basis (a non-billable basis already makes it `incomplete`); attribution shares wait for step 9; facts inside an approved aggregate are not yet refused `fact_in_use`, because that would also block the two-person meter-group re-declaration (N4) over an asset's whole life; a later change shows `superseded_pending` instead, and the C12 rule is left to step 12 with that conflict to resolve; `aggregate_not_due` is a new temporary code. The derived defaults were recomputed with the aggregate row in the step 8 review (above).
- Step 8 review carry-forwards (financial and DBA review: CHANGES REQUIRED; B1 to B3, N1 and the capacity default corrected in step 8).
  - Recommended follow-up: `collected()` requires each stream's checkpoint at or past the day end; a margin of `To` + max(`still_seconds`, the largest counter interval, 900 s) would also cover a still run or an interval reading that ends after the day.
  - Operator limitation: a half-hour zone (for example Asia/Kolkata) with hourly or daily counters is always `aggregate_misaligned`.
  - N2: page or bound the `Aggregates` read and index pending aggregate proposals per asset before any route.
  - N3: the frozen result is still held twice in memory (proposal spec and aggregate); keep a single copy and add a start-up memory row for held aggregates.
  - N4: design batch propose and approve for the server step, since a reference source has about 550 asset-days to approve each day.
  - C1 (step 10): use a day only when its standing is empty, recomputed under the same lock at use, and its `Result` is `complete` or `settled`; temporary standings stay temporary refusals.
  - C2 (step 12): resolve `fact_in_use` against the N4 meter-group re-declaration before any seal; no seal consumes aggregates until then.
  - C3 (step 10 or 13): define how the straddled hours of a zone change are billed.
  - C5: N1 (done here) and N2 before any route; `aggregate_not_due` and `superseded_pending` are part of the public contract.
  - C6 (step 9): attribution reads the frozen aggregate and inherits the same usability gate.

## Step 9. Attribution (~900; financial and tenant review; re-review)

- Granules, floored VM shares with idle taking every remainder (C-f), capacity unit and blockers (C10), VM-to-organisation, mapping fact type, journaled per host-day records (C-e).
- Tests: the attribution properties; vMotion inside a granule; overcommit; a host with CPUs not stated; no VM share ever above its exact value.
- Step 9 implementation.
  - Inputs and gate (C6, step 8 carry-forward C1). A host-day is attributed only from the approved aggregate of exactly that billing-zone day, read through the same day view as `Days`: the host day must have an empty standing, an energy `Result` of `complete` or `settled` and a `complete` configuration; each VM placed on the host during the day must have an approved aggregate of the same day with an empty standing, a `complete` configuration and the same profile version as the host aggregate. The whole is the frozen host `Joules` in microjoules. Granule energies and capacities are read from the raw facts under the frozen profile version and must sum exactly to the frozen whole (`facts_changed` otherwise); since an empty standing means the raw day equals the frozen one, this is a guard, not a second source.
  - Granules. The profile `granule` (300 s, P); day edges must be multiples of it from the Unix epoch, else `boundary_not_read`. A granule's host energy is the energy `Usage` of the granule under the frozen profile; a granule that is not `complete` or `settled` blocks the host-day with its reasons and `host_incomplete`. Capacity is the host configuration's CPU integral over the granule (logical CPUs × seconds); a granule whose host configuration is not `complete` blocks with `host_capacity_unknown`. A granule outside the host's life is skipped.
  - Weights and rounding (C-f). A VM's weight in a granule is its stated vCPUs × seconds over its placements on the host, split by span and by organisation mapping; the divisor is `max(capacity, sum of weights)`. Each (VM, bearer) portion receives `floor(energy × weight / divisor)` microjoules, computed with `math/big`, and idle (bearer `msp`) takes the rest of the granule, so `sum(portions) + idle = energy` exactly and no portion exceeds its exact value. Portions are independent floors, so the result does not depend on input order; ties need no break.
  - Organisations. Span `Organization` is a source key. A new two-person proposal kind `org_map` (`OrgMap{ID, Key, Organization, From, To}`, `To` empty for open-ended, edges on the 900 s grid, no overlap with a live mapping of the key, at most `vm_assets` per source) maps a key to an organisation id for a period; `org_map_void` (`wrong_report` or `operator`) voids it. The organisation id is checked through the new `Organisations` port at propose and approve (`not_found` is `ErrNotFound`, so another workspace's organisation is indistinguishable from a missing one; an unwired or failing port is `dependency_unavailable`). Seconds of a span with an empty key go to `unattributed`; seconds of a key without a covering mapping block the host-day with `organisation_unmapped`, as does an organisation the port no longer knows at record time. Read: `OrgMaps(workspace, source, key)`.
  - Blockers. `host_incomplete`, `host_capacity_unknown`, `vm_incomplete`, `basis_not_billable` (a placement whose basis is not in the profile's billable bases, so an empty or `extended` placement never attributes; step 3 carry-forward), `organisation_unmapped`, `boundary_not_read`, `facts_changed` and the temporaries `collection_running` and `dependency_unavailable` (placement provenance, VM or host standings, the organisations port). Any blocker withholds the whole host-day; no part of it is attributed.
  - Record (C-e). `RecordAttribution(workspace, source, id, host, day, actor)` writes one journaled `attribution` record `{Host, Day, Zone, From, To, Revision, Supersedes, Aggregate, Profile, Granule, Energy, Shares[{Organization, Microjoules}], Unattributed, Idle, UseExpected}`, amounts as integer microjoule strings. Refusals in order: `ErrInvalid`; `ErrJournal`; `ErrRejected` with no profile (`Profile = 0`); `ErrNotFound` (source); an identical repeat returns the record, another use of the identifier `ErrConflict`; `ErrNotFound` (host), `ErrRejected` (not a host); `aggregate_overlap` or `dependency_unavailable` from day selection; `collection_running` or `dependency_unavailable` (temporary blockers); `attribution_blocked`; `aggregate_overlap` (a recorded attribution of other edges overlaps); `attribution_current` (a recorded attribution of the day with an empty standing); `ErrLimit` past `RecordBound`. `UseExpected` is true exactly when the active profile's `energy_charge` is `on` (K6). A later record of the same day after a change is revision n + 1 and supersedes the earlier, which stays readable.
  - Standing and reads. A recorded attribution is recomputed at read time: empty when the recomputation equals the record (ignoring revision and `UseExpected`), a temporary code when a temporary blocker appears, otherwise `superseded_pending`. `Attributions(workspace, source, host, first, last)` returns per day or straddled piece either the usable record (`Record`, only when its standing is empty), or the record apart in `Frozen` with the standing as the only blocker, or the blockers of an unrecorded day (none means recordable). `AttributionRecords` lists every revision. Step 10 consumes only `Record`.
  - Journal. New op kind `attribution` with an `omitempty` `attribution` field, and the proposal kinds `org_map` and `org_map_void` with an `omitempty` `Map` field. Replay checks the shape, that shares, unattributed and idle sum exactly to the energy, the host, and the revision chain, and asks no port. Existing pins are unchanged; the new records are pinned in `TestAttributionAndMappingRecordsReplayAndArePinned`.
  - Capacity. An attribution record of ten organisations with 36-byte identifiers measured 1,252 B (`TestMeasuredAttributionRecordBytesForTenOrganisations`); the reference source adds 50 hosts × 365 × (1,300 + 200) B = 27,375,000 B a year, so `vmJournalBytesPerSourceYear` is 1,069,526,250 B, at least 1,020 MiB per workspace holds one source-year (994 before) and the 1,024 MiB default lasts 366 days.
  - Deviations (conservative). Portions are floored per (VM, organisation) by weight instead of flooring the VM share and splitting it by `F` over seconds; each portion is still at most its exact value and idle takes every remainder. A whole host-day is withheld when any granule or VM is blocked, instead of attributing the unblocked granules. A key without a mapping blocks instead of going to `unattributed`. Weights use allocated vCPUs whatever `cpu_basis` says, as section 2 states. The `Organisations` port is not wired in the server, so mappings cannot be approved there until it is (step 12); voiding a mapping needs the `Uses` port like other voids; mappings are not refused `fact_in_use` (a changed mapping turns the record `superseded_pending`); "host alive" for `meter_still` still means the asset's lifetime, not its placements; `Placements` of a host id still returns no items (the host's placements are read through attribution only). No server command, route or read is added.

- Step 9 review carry-forwards (financial, tenant and public-contract review: APPROVE WITH NOTES; the merge condition, tests T1 and T2 and the further tests below, is met in step 9).
  - Tests added: a VM day whose span basis is `extended` or whose span comes from a `collection_not_countable` collection blocks `vm_incomplete` (T1); a placement from a `collection_not_countable` collection blocks (T2); a replayed record whose `Supersedes` names another host-day's record is refused; an organisation the port no longer knows withholds the record and blocks the next day; a placement outside the VM's life is refused at `PutPlacement` and a VM's life cannot shrink below its placements; a zone change at Havana's second local midnight (2027-11-07 05:00Z) is refused (step 8 M2); per granule, idle exceeds its exact value by less than the number of portions.
  - Operator limitation: a profile `granule` larger than 900 s can fall off the day edges of a zone, for example 3,600 s with Asia/Kolkata or 7,200 s with America/New_York across daylight saving, and then every day is `boundary_not_read`.
  - N1 thin headroom: at 1,024 MiB per workspace one reference source-year leaves about 4 MiB spare. Each share beyond ten adds about 85 B, so a host with 50 organisations writes about 4.7 KB per record. The capacity read should report measured growth against the projection before attribution is run in production.
  - N2 read cost: `Attributions` and record standings recompute 288 granules and every VM's day view per day. Before the server read, cap the range (for example 31 days), index a host's placements by time and memoise standings within a read.
  - N3 residual: a host whose first or last day does not start or end on the 300 s grid is never attributable for that day.
  - N4 (step 12): decide the right needed for `RecordAttribution`, and reconcile `UseExpected` with K6 when the record is written by the server.
  - Step 10 consumes only `AttributionDay.Record`, rechecked under the same lock at use, never `Frozen` or `AttributionRecords`.
  - Step 12 wires `Organisations` scoped to the session's workspace, and resolves `fact_in_use` for mappings and placements before any seal.
  - Public contract added in step 9, for the step 12 review: proposal kinds `org_map` and `org_map_void`; journal op `attribution`; Go API `OrgMap`, `OrgMapView`, `Share`, `Attribution`, `AttributionView`, `AttributionDay`, `OrgMaps`, `RecordAttribution`, `Attributions`, `AttributionRecords` and the `Organisations` port (`known`, `not_found`, `dependency_unavailable`); codes `attribution_current`, `attribution_blocked`, `organisation_unmapped`, `host_incomplete`, `host_capacity_unknown`, `vm_incomplete`; the start-up threshold of `vm_workspace_journal_mib` (1,020 MiB for one source-year, 994 before) and its setting notes.

## Step 10. Energy-use ledger, coverage ports and statements (~900; financial, tenant and DBA review; re-review)

- `modules/energyuse` with its journal; ports answering `unavailable`; `HostScope`; `energy_charge` (no use while off); write order record then use, and the start-up reconciliation with `use_pending` (C-d); statements over whole days citing per-day shares, `period_not_whole_days` (C-e); `quantity_claimed`; rating lines with class `other` (C11).
- Tests: the single-use property; HawkEye `unavailable` refuses; `HostScope none` admits under the test-only provider-mode profile; release refused once a citing statement is sealed; a crash between the record append and the use append leaves `use_pending` only for a record with `UseExpected`, and a restart with `energy_charge` off reports no `use_pending` (K6), and a use without its record answers `energy_stale`, both shown and resolved only explicitly; a 15 December to 14 January statement cites 31 day records; with `energy_charge` off no use is taken; a quantity-based policy prices the lines and a cost-based one excludes them `cost_not_known`.
- Split. Step 10 is delivered as 10a (the ledger, ports, host scopes, write order and reconciliation) and 10b (statements, `period_not_whole_days`, `quantity_claimed`, release refused once a citing statement is sealed, rating lines), because the whole step exceeds the 1,500 changed-line budget of one change.
- Step 10a implementation.
  - `modules/energyuse` (no vmhistory import). `Use{Source, Host, From, To, Microjoules, Consumer{Kind, ID}}` with `Microjoules` an integer decimal string (at most 30 digits, no sign, fraction or leading zero) and whole-second UTC edges; only the consumer kind `vm_attribution` is accepted, the other kinds wait for HYB-199 and W-10. The ledger assigns ids `use-<n>` per workspace in order, so replay checks the sequence. Invariants, checked at take and again in replay: in a workspace no two active uses share a source and host over any second, and a consumer (source and record) has at most one active use. An identical repeat returns the active use and writes nothing; any other take of an active consumer or of a used host second is refused `energy_claimed`. A released use may be followed by a new use of its record under a new id.
  - Coverage. `Take` asks `HawkEyeCoverage` and `PoolCoverage` before taking its own lock, so a port that reads vmhistory never runs under the ledger lock (lock order: vmhistory, then energyuse; the ledger never holds its lock while calling out). Both must answer `none`; `covered` refuses `energy_claimed`, anything else or an unwired port `coverage_unavailable` (temporary). Refusal order: `ErrInvalid`; `ErrJournal`; repeat or `energy_claimed` of the consumer; coverage; then under the lock the repeat again, `energy_claimed`, `ErrLimit` (workspaces, uses per workspace, released uses included), `capacity_exhausted` before append; a failed append stops the ledger.
  - `InUse(workspace, source, host, from, to)` treats a zero `to` as open-ended (step 3 carry-forward); adjoining periods do not overlap.
  - Host scopes. A two-person vmhistory proposal kind `host_scope` (`HostScope{ID, Host, Scope: none, From, To}`, both edges on the 900 s grid, `To` required, within the host's life, no overlap with a live scope of the host, at most `vm_assets` per source) and `host_scope_void` (`wrong_report` or `operator`), which is refused `fact_in_use` over the scope's period through the `Uses` port. Reads `HostScoped` (the live scopes cover the whole period) and `HostScopes`. The server's `HawkEyeCoverage` answers `none` only where `HostScoped` is true and `unavailable` otherwise; `PoolCoverage` is not wired, so in the server every take is refused `coverage_unavailable` until HYB-199 (section 7, risk 2). A proposal kind with no period to check no longer asks the `Uses` port.
  - At use (step 7 equality, step 8 C1, step 9). `UsableRecord(workspace, source, id, stated)` recomputes, under the vmhistory workspace lock, the `AttributionDay` of the record's billing-zone day by the same code as `Attributions` and accepts only `AttributionDay.Record` of that id; `Frozen` and `AttributionRecords` are never consumed. It refuses `energy_stale` when the record is superseded, the day shows no usable record, or the stated record differs in content, revision or `UseExpected` from the recomputed one; `collection_running` and `dependency_unavailable` stay temporary; `energy_charge_off` when the record does not expect a use. The server's `vmEnergyTake` takes the use with the recomputed host, edges and energy, never the caller's. Both run under `s.domain`, which serialises every vmhistory and energyuse write in the server, so nothing changes between the recheck and the take.
  - Write order and reconciliation (C-d, K6). `vmRecordAttribution` appends the record to the vmhistory journal, then, only when `UseExpected`, takes the use; a failed take leaves the record standing `use_pending` and the error is returned. At start, after both journals replay, and on every call of `vmEnergyReconcile`, a recorded record with `UseExpected` and no active use of its consumer is `use_pending`, and an active `vm_attribution` use whose record is missing, superseded, without `UseExpected` or different in host, edges or energy is `energy_stale`; each is logged at start (`vm_energy_unreconciled`) and none is repaired: `use_pending` clears only by an explicit take, `energy_stale` only by an explicit release.
  - Straddled hours (step 8 C3). The hours of a day that straddles a zone change belong to no aggregate, so no attribution record covers them and their energy is never used; they stay visible as an unnamed piece of `Days` and `Attributions`. Step 10b reports them as excluded in statements.
  - Journal. `<data>/energyuse/journal.jsonl`, opened at start after the vmhistory journal: `settings` first, then `take` and `release`, each with its time; pinned in `TestEveryOpKindRoundTripsByteIdenticallyAndIsPinned`. The vmhistory proposal records `host_scope` and `host_scope_void` ride the existing `proposal` kind with an `omitempty` `Scope` and are pinned in `TestAHostScopeNeedsTwoPersonsAGridPeriodAndALiveHost`; existing pins are unchanged.
  - Capacity. A take record with 36-byte identifiers is about 450 B (266 B measured with short identifiers), a release about 120 B; with 200 B framing a reference source-year (50 hosts × 365 days) takes about 18,250 × 650 B, about 11.9 MB. The constants are `energyUsesPerWorkspace` 100,000 (about 5.5 reference source-years, released uses included) and a 256 MiB journal (about 22 reference source-years in total). At either bound a take is refused (`ErrLimit` or `capacity_exhausted`) before append.
  - Deviations (conservative). The use limit, the journal bound and the workspace cap (`vm_workspaces`) are constants, not settings, and the `capacity` read does not show the energyuse journal yet; the vmhistory `Uses` port is not wired in the server, because a host's use does not cover the facts of the VMs placed on it, so `fact_in_use` proposals, including `host_scope_void`, are refused `dependency_unavailable` there; `vmEnergyTake` and `vmRecordAttribution` expect `s.domain` held and have no command yet; the reconciliation compares content, not standings (a record whose day became `superseded_pending` while its use is active is found at use, link and seal, not at start).
- Step 10a review (financial, tenant, DBA): CHANGES REQUIRED, B1 corrected in step 10a. B1: a record written with `UseExpected` while the charge was on could still be taken after a two-person profile change turned `energy_charge` off. Now `UsableRecord` refuses `energy_charge_off` unless both the record expects a use and the active profile has `energy_charge` on (the profile is read before the workspace lock, under `s.domain`), and the reconciliation reports `use_pending` only while the active profile has the charge on, so a pending use is never shown when it may not be taken; with the charge off such a record is reported as nothing, also after a restart (K6). Tests `TestARecordExpectingAUseIsNotUsableWhileTheChargeIsOff` and `TestAPendingUseIsNeitherShownNorTakenOnceTheChargeIsSwitchedOff`.
- Step 10a review carry-forwards.
  - C1 (10b): every path that calls `vmEnergyTake`, `vmRecordAttribution` or `Release` holds the `s.domain` write lock across the recheck and the append, with a test that a vmhistory void cannot land between them.
  - C2 (10b): a statement and its seal re-run `UsableRecord` and require the matching active use (`ActiveFor` with equal host, edges and microjoules) under the same lock, and never cite a `use_pending` record.
  - C3 (10b): `Release` gains a rights check and is refused once a citing statement is sealed.
  - C4 (by step 12): the energyuse limits become settings, its journal appears in the `capacity` read, and released uses stop counting against the limit, or an eviction rule is defined.
  - C5 (residual, owner decision before production): double counting across sources or workspaces that bind the same physical host is not prevented; decide deduplication before any real profile.
- Step 10a carry-forwards.
  - Step 10b: statements, `period_not_whole_days`, `quantity_claimed`, release refused once a citing statement is sealed, rating lines, and straddled hours reported as excluded; the readiness, link and seal recheck maps a use whose record is no longer usable to `energy_stale` and a temporary standing to `energy_unavailable`.
  - Step 12: wire the `Uses` port so that a host-day use also holds the VM facts and placements that fed it; commands for host scopes, take and release, with rights; the `capacity` read and settings for the energyuse bounds; reads of uses and of the reconciliation.
  - Public contract added in step 10a, for the step 12 review: proposal kinds `host_scope` and `host_scope_void`; energyuse journal ops `settings`, `take`, `release`; Go API `energyuse.Ledger` (`Take`, `Release`, `Uses`, `UseOf`, `ActiveFor`, `InUse`, `Workspaces`), `Use`, `Consumer`, `UseView`, the ports `HawkEyeCoverage` and `PoolCoverage` with answers `none`, `covered`, `unavailable`; vmhistory `HostScope`, `HostScopeView`, `HostScoped`, `HostScopes`, `UsableRecord`, `Records`, `RecordRef`; codes `energy_claimed`, `coverage_unavailable`, `energy_stale`, `energy_charge_off`, `use_pending`.

- Step 10b implementation (energy statements and rating lines).
  - Model. `vmhistory.Statement{Organization, From, To, Microjoules, Citations[{Host, Day, From, To, Record, Revision, Microjoules}], Excluded[{Host, Day, From, To, Reasons}]}` per source and organisation over a period of whole billing-zone days; `Microjoules` is the exact integer sum of the cited shares. `DraftStatement` (readiness) and `SealStatement` compute the same draft under the vmhistory workspace lock: for every host alive in a piece of the period, a named day whose `AttributionDay.Record` holds a share of the organisation is cited only when the shared `usableOf` check that `UsableRecord` runs passes and the caller's `UseCheck` reports the matching active use; otherwise the host-day is listed in `Excluded` with `energy_unavailable` (temporary standing or blocker), `use_pending` (no active use), `energy_stale` (a frozen or no longer current record, or a use whose host, edges or microjoules differ), `energy_charge_off`, `attribution_unrecorded` (recordable but not recorded) or the day's own blockers. A record without a share of the organisation is neither cited nor excluded.
  - Whole days (C-e). `From` and `To` must be the start of the first and the end of the last named billing-zone day; anything else, including an edge on the straddled hours of a zone change, is refused `period_not_whole_days`; a period longer than `MaxPeriod` `ErrLimit`.
  - Straddled hours (step 8 C3). The unnamed piece of a zone change inside the period is listed in `Excluded` with `zone_change_straddled` and never billed.
  - Seal. Refusals in order: `ErrInvalid`; `ErrJournal`; `ErrNotFound` (source); an identical repeat (same id, actor and statement) returns the sealed statement and anything else under the id `ErrConflict`; `ErrLimit` or `period_not_whole_days`; `energy_unavailable` when any host-day is temporarily unavailable, then `use_pending`; `energy_stale` when the recomputed draft differs from the stated one in any byte; `quantity_claimed` when a cited host second is already in a sealed statement of the organisation; `ErrLimit` above `RecordBound`; `capacity_exhausted` before append. A statement of exclusions only seals with `Microjoules` `0`.
  - Single use (quantities). In a source, a host, organisation and second appear in at most one sealed statement, kept in a claim index rebuilt by replay; so a sealed record is never re-cited and a later revision of a cited day cannot be cited for that organisation either (its use is also refused `energy_claimed` while the cited use stays active).
  - Release (C3). The server's `vmEnergyRelease(workspace, use, actor, entitled)` holds `s.domain`, refuses with `ErrRejected` when the rights callback is missing or refuses the actor, `ErrNotFound` for an unknown use, and `statement_sealed` when the use's record is cited by any sealed statement (`vmhistory.Cited`); only then it calls `Ledger.Release`. `TestOnlyTheVMEnergyPathReleasesAUse` fails if another server file calls `ledger.Release(`.
  - Lock (C1). `vmEnergyTake`, `vmRecordAttribution`, `vmEnergyRelease` and `vmStatementSeal` take the `s.domain` write lock themselves (internal `vmEnergyTakeHeld` expects it held) and `vmStatementDraft` the read lock. `TestTheDomainLockIsHeldFromTheRecheckToTheAppend` checks with `TryLock` from the collections port that every recheck runs under the lock, starts a void during the seal's recheck and shows it lands only after the seal.
  - Recheck (C2). The seal reruns the draft, and with it the `UsableRecord` check and the server's `UseCheck` (`ActiveFor` with equal host, edges and microjoules), under the same locks; a `use_pending` record is never cited.
  - Rating lines (C11). `vmStatementLine(view, currency)` gives one `rating.Line{ID: statement id, Class: other, SKU: vm.energy_kwh, Quantity, Currency}` with an empty `Cost` and the remainder: kWh with quantum 0.000001 (3,600,000 µJ), floored, trailing zeros trimmed, the floored-away microjoules kept as `Remainder`. A unit-price rule prices it; a markup rule excludes it `cost_not_known`. The rating profile must accept six input decimals. No production consumer is wired.
  - Journal. New vmhistory op kind `statement` with an `omitempty` `statement` field. Replay checks the shape, the exact sum, the citation order, that each cited record exists, is current at that point, expects a use and holds exactly that share, host, day, edges and revision, and that no host second of the organisation is claimed twice; it asks no port. Pinned in `TestStatementRecordsReplayAndArePinned`; existing pins are unchanged.
  - Capacity. A statement record takes about 155 B per citation or exclusion plus about 200 B of envelope; a 31-day statement of one host measures 4,969 B (155 B per citation), and one of 50 hosts would be about 240 KB, inside `RecordBound` (512 KiB); larger statements are refused `ErrLimit` before append. Records count against the workspace journal budget like every vmhistory record.
  - Deviations (conservative). Only the energy line is built: the `vm.vcpu_hour`, `vm.memory_gib_hour` and `vm.disk_gib_hour` lines and their `quantity_claimed` per VM, dimension and second wait for a later step, so nothing is billed for them; a seal is refused while any host-day of the period is temporarily unavailable or `use_pending` instead of sealing without it; a superseding record of a cited day is still recordable (the cited use stays active and its release refused, so reconciliation may report the old use `energy_stale` until step 13 defines corrections of sealed statements); statements are per source and cannot combine sources; no command, route or read is added.
- Step 10b carry-forwards.
  - Step 12: commands and reads for draft, seal, statements and release with rights per seeded actor; the quantity statements and lines for vCPU, memory and disk with `quantity_claimed` per VM, dimension and second.
  - Step 13: corrections of sealed statements and of the stale use of a superseded cited record.
  - C4 (settings and capacity read) and C5 (double counting across sources or workspaces) stay open as recorded.
  - Public contract added in step 10b, for the step 12 review: vmhistory journal op `statement`; Go API `Statement`, `Citation`, `Exclusion`, `StatementView`, `UseCheck`, `DraftStatement`, `SealStatement`, `Statements`, `Cited`; codes `period_not_whole_days`, `quantity_claimed`, `statement_sealed` (new), `energy_unavailable`, `use_pending`, `energy_stale`, `energy_charge_off`, `attribution_unrecorded` (new), `zone_change_straddled` (new); rating SKU `vm.energy_kwh` with class `other`.

## Step 11. Retention exit (~400; financial review)

- `Evict` under section 2 with F1, F3, F4, F5, tombstones, unwired; `TestVMHistoryEvictionHasNoServerCaller`.
- Step 11 implementation.
  - Model. `Evict(workspace, retention)` in `modules/vmhistory/evict.go` removes raw readings day by day, only inside an approved, current aggregate day of the asset. For each counter of the asset (live or voided) it keeps every reading up to the first live reading at or after `From + margin` and from the last live reading at or before `To − margin`, and removes the readings (live and voided) strictly between those two; `margin` is the largest `still_seconds` of every installed or pending profile version (3,600 s by default). A day with nothing to remove is not evicted. Spans, placements, counters, groups, losses, proposals, aggregates, attribution records, statements, claims, checkpoints and zones are never evicted.
  - Why the margin. A neighbouring day reads the readings next to its edges: a cumulative segment crossing the edge, and the still-run check up to `still_seconds` beyond its window. Keeping the bracket readings and everything within the margin leaves every segment and still run a retained window can see unchanged, so the result of any window that does not overlap the evicted day, under any profile whose `still_seconds` is at most the margin, is byte-identical apart from `Sequence` and `Change`. A later profile with a larger `still_seconds` would see into the gap; any window whose still reach overlaps a removed stretch is then `incomplete` with `raw_evicted` instead of computed from fewer readings.
  - Due and refusals (F4, F5). `ErrInvalid` for a malformed workspace, a retention below `MinRetention` (30 days), above 3,660 days or not whole seconds; `ErrJournal` when stopped; `ErrNotFound` for a workspace never admitted. `now` is the registry clock (`tick`), never the caller's. A day is due when `now ≥ later(day end, aggregate approval) + retention` (F4).
  - Kept (each a reason to keep the day). The aggregate is not `approved` (superseded revisions stay), already evicted, or not final (configuration `complete`; energy `complete` or `settled`, or only `no_counter` without counters; every used series `complete` or `settled`); a pending aggregate proposal of the asset overlaps it; any attribution record (any revision or state) of the host, or for a VM of any host it was placed on during the day (live or voided placement), overlaps it, which also keeps every day a sealed statement cites or claims; the recomputed standing is not empty (facts changed, collection running, a provenance port unavailable); the `Uses` port does not answer `free` for the asset and, for a VM, for each such host (F3: an unwired port, `dependency_unavailable` or any unknown answer keeps the day, and `Evict` then returns `ErrUnavailable` together with what it did evict; `fact_in_use` keeps the day silently).
  - Lock (F1). All checks, the port calls and the removal run in one critical section under the vmhistory workspace lock; nothing is decided before the lock and applied after it. The port is called under that lock, as `inUse` already does (lock order vmhistory, then energyuse).
  - Tombstones. Each evicted day leaves `Tombstone{Day: EvictedDay{Asset, Aggregate, From, To, Readings, Digest}, Evicted}` on the asset (read `Evictions`), and each counter keeps the removed open stretch and the count of removed readings. Reading ids (counter and instant) are never reused: `PutReadings` (also through windows) and `VoidReading` at any instant from `From` to `To` inclusive refuse `raw_evicted` (`ErrEvicted`, before the reading lookup), kept edge readings included. Removed readings still count against `vm_readings` per counter at write and in `Fits`, so every later write gets the answer it would get without eviction.
  - After eviction. `Days` shows the frozen aggregate apart in `Frozen` with standing `raw_evicted` and an `incomplete` `Result`; `Usage` over the day is `incomplete` with `raw_evicted`; a new revision of the day is refused `raw_evicted` at propose and approve; attribution of the host-day (or of a host-day fed by an evicted VM day) is blocked, so an evicted range is never recorded, used or cited again. The source sequence and the asset change move.
  - Journal. New vmhistory op kind `evict` with an `omitempty` `eviction` field `{retention, margin, days[{asset, aggregate, from, to, readings, digest}]}`, one record per source per call, at most 500 days a record (about 220 B a day; a 2-day record is 510 B), checked against `RecordBound` by its size. Replay asks no port and no clock beyond the record time: it checks the shape, that the margin equals the recorded profiles' largest `still_seconds`, that each day names an approved, current, final, due aggregate of that asset without overlapping records or pending revisions, and that recomputing the removal gives exactly the recorded count and SHA-256 digest; then it removes the same readings. Pinned in `TestEvictionRecordsReplayAndArePinned` (`2b4d36a4bded06a7`); existing pins are unchanged.
  - Capacity. Eviction frees memory, not journal bytes: the append-only journal keeps every reading, so start-up still decodes the whole journal (time unchanged) and each eviction record adds about 220 B per evicted day to the workspace budget. At the default margin a 300 s host energy counter keeps 25 of 288 readings of an evicted day and frees 263 (91 %); for the reference source (50 hosts, 365 days) that is about 4.8 million readings, about 1.7 GB of held memory at the measured 354 B per reading, against about 4 MB of eviction records. `vm_readings` per counter is not freed (removed readings still count), so eviction does not extend how long a counter can collect. VMs without counters free nothing. Indexes of placements and pending aggregate proposals are built once per source per call.
  - Tests. `evict_test.go`: removal, tombstone, refusals of reading writes, voids, revisions and attribution on an evicted day, replay; argument refusals, journal failure and stopped journal; F4 boundary (one second before and at the approval-based due time); `fact_in_use`, `dependency_unavailable`, an unknown answer and a missing port; a VM day asking for itself and its host and a recorded host-day keeping both; incomplete, running and pending-revision days kept; a sealed statement's day kept and its citations unchanged; the reading limit counting removed readings; a later profile with a larger reach withholding the neighbour; only the current revision evicted; forged replay records (digest, count, margin, retention, aggregate, asset, edges, a day twice, a superseded revision, missing payload, payload on another kind). `evict_property_test.go` (30 seeded cases, seed 20261203, cumulative or interval counters, zero runs at day edges, voids, profiles with `still_seconds` 1,800, 3,600 or 7,200, used series, partial aggregation, records and a sealed statement): every retained day view of host and VMs, every retained attribution day, random usage windows not touching an evicted day, the statement draft's total and citations, the sealed statements and the records are unchanged; evicted days are never usable or recordable; a second eviction does nothing; replay equals the live state; a revision of an evicted day is refused. `TestVMHistoryEvictionHasNoServerCaller` fails on any server file that calls `Evict` other than connectors and jobs, calls `Evictions`, or names a vmhistory eviction identifier.
  - Hand mutants (29, each run against the eviction tests): margin zero, usage mark, day standing, revision refusal, reading-write refusal, void refusal, reading limit, `Fits` limit, F4 approval time, final days, pending revisions (scan and index), records, VM hosts, recomputed standing, `fact_in_use`, unknown answer, missing port, replay digest, count, margin, due, the 30-day floor, still reach, sequence move, inclusive removal, `ErrUnavailable` return, already evicted and approved state. 28 killed; "already evicted" survives as an equivalent mutant (a second removal finds nothing inside the kept brackets and is skipped, and a duplicate day in a replayed record fails on count) and is kept as a guard. The replay-margin and approved-state mutants survived the first run and were killed by a forged margin of 3,599 s and `TestOnlyTheCurrentRevisionOfADayIsEvicted`.
  - Public contract added in step 11, for the step 12 review: vmhistory journal op `evict`; Go API `Registry.Evict`, `Registry.Evictions`, `Eviction`, `EvictedDay`, `Tombstone`, `Evicted`, `MinRetention`, `ErrEvicted`; codes `raw_evicted` (reason, standing and refusal).
  - Deviations (conservative). Voided spans, placements and counters (their metadata) are kept, not tombstoned; only readings, live and voided, are removed. Days that are not final, have any attribution record, or whose VM was placed on a recorded host are kept, so with `energy_charge` on and every day recorded nothing is evicted until records themselves have a retention rule. An evicted day's approved aggregate is no longer usable (standing `raw_evicted`) instead of standing as the only record, so old days cannot be attributed or billed after eviction. Edge readings of an evicted day are frozen too. Removed readings keep counting against `vm_readings`. The C6 origin check that replaces the `vmday-` prefix keep in `collectionReferenced` (step 6b condition) is not done: it needs an origin index per collection, and the prefix keep only keeps more; it moves to step 12 together with wiring. `Evict` is per workspace and stays unwired (D06).

## Step 12. Commands, permissions and reads (~1000, split 12a/12b; tenant, security and public-contract review)

- Commands `vmhistory.collect`; `vmhistory.void_*`, `accept_loss_*`, `meter_group_*`, `host_scope_*`, `org_map_*`, `aggregate_*`, `zone_*`, `profile_*` (propose, approve, withdraw); `vmhistory.statement_seal`. `fact_in_use` rechecked at approve and apply (C12).
- Reads `GET /api/v1/vmhistory/...`: `sources`, `sources/{source}/assets`, `assets/{id}` with spans, placements, counters and origins, `assets/{id}/usage?from&to`, `hosts/{id}/attribution?from&to`, `aggregates`, `checkpoints` with windows at risk, `uses`, `statements`, `profile`, `capacity`.
- Tests: refusal order and bare codes per HYB-193 11.3; another workspace's id 403 on commands and 404 on reads; rights per seeded actor; `limit` 0, 100, 101; stopped journal 503.
- Conditions (step 1 review N6): the rights callback passed to profile approval and close must not call back into the registry; `VMHistoryCapacity` and `VMJournalShare` gain JSON tags with `omitempty` before the `capacity` read is published.
- Split. Step 12 is delivered as 12a (two-person change commands, the seal command, rights, hold rows, step-up, the `Uses` and `Organisations` ports and `fact_in_use` through placements and keys) and 12b (`vmhistory.collect` with the step 6b "before any queue path" conditions, the attribution record, energy take and release commands, every read, the `capacity` read with the energyuse journal and settings (10a C4), OpenAPI `x-reads`, the vCPU, memory and disk quantity statements and lines, and the `Evict` wiring if step 11 C1 and C3 can be met), because the whole step exceeds the 1,500 changed-line budget of one change.
- Step 12a implementation.
  - Rights (D). Two installation actions, appended to the closed map, to `InstallationAction` and to `VMHistoryRights()` and re-exported in `modules/gate`: `approve_vm_history_changes` (propose, approve and withdraw of every two-person kind, profile and zone included) and `record_vm_billing` (the statement seal; also the right decided for `RecordAttribution`, energy take and release, step 9 N4, whose commands come in 12b). No built-in role holds them; the sample seed grants both to `sample-admin` and `sample-admin-2` as a person grant and a console-client grant, `sample-admin-3` and the member hold neither. `vmhistory.collection_abandon` keeps `operate_collections`. `entitled(actor)` is `holdsRight(actor, approve_vm_history_changes)` in the installation workspace; it reads only the gate, never the registry (step 1 N6).
  - Commands. `vmhistory.<family>_propose|approve|withdraw` for the families `void`, `accept_loss`, `meter_group`, `host_scope`, `org_map`, `aggregate` (target `vm-source:<source>`), `zone` and `profile` (target `vmhistory`), and `vmhistory.statement_seal` (target `vm-source:<source>`): 25 new commands, all `Mutating` and `Rationale`, installation kind, step-up through `stepUp`. The workspace and actor come from the session; no command has a workspace, actor or proposer field. Approvals and withdrawals name the proposal (`proposal`, or `number` for a zone, `version` for a profile); an approval also states `digest`, the SHA-256 of the canonical JSON of the proposed content, which every propose outcome returns. A void states `kind` (`span`, `placement`, `meter_group`, `accept_loss`, `org_map`, `host_scope`), `fact` and `reason` (`wrong_report`, `operator`). A profile proposal states `base` and any of `energy_charge`, `boundary_rule`, `still_seconds`, `redundant_tolerance_bp` and `seal_after_hours`; every other field is kept from the base version; it is refused `permission_denied` outside the installation workspace. The seal states `statement`, `organization`, `from`, `to` and the `digest` of the draft it seals.
  - Refusal order (HYB-193 11.3). Server boundary (session, stranded journals or trust hold, step-up); gate; `unsupported_command`; `invalid_request` (shape); `Resolve`: a missing or stopped registry, or for the seal a missing energy ledger, `dependency_unavailable` (503, before the right check, so its outcome is unknown until restart when a write failed); a target that is not a source of the session's workspace (another workspace's source included) or not `vmhistory` `permission_denied` (403); missing right `permission_denied`; command store; `revision_conflict` for a stale `expected_revision`; the handler: rationale too long `invalid_request`, an API client or non-human answer `permission_denied`, then the command's own refusals. Approvals (HYB-193 11.4): the pending proposal of that family missing or decided `invalid_stage`; the proposer approves `self_approval_denied`; another `digest` `approval_stale`; the proposer lost the right: the approval succeeds and closes the proposal (`closed`, `reason` `requester_lost_right`, a new revision; the lost-right close trigger of step 3); otherwise the module approves and rechecks both rights. Module errors map to bare codes: `ErrInvalid` `invalid_request`; `ErrJournal`, `ErrUnavailable`, `collection_running`, `aggregate_not_due`, `energy_unavailable` `dependency_unavailable`; `ErrLimit`, `capacity_exhausted` `prerequisite_failed`; `ErrConflict` `revision_conflict` (`approval_stale` at approval); `ErrNotFound`, `ErrRejected` (with `fact_in_use`, `aggregate_overlap`, `facts_changed`, `period_not_whole_days`, `quantity_claimed`, `energy_stale`, `raw_evicted`) and `use_pending` `invalid_stage`. The seal answers `evidence_stale` when the recomputed draft's digest differs from the stated one.
  - In use (C12, step 3, step 8 C2, step 9). The server wires the `Uses` port to `energyuse.Ledger.InUse` and the `Organisations` port to the organisations registry of the session's workspace (`known` when the party exists there, `not_found` otherwise, so another workspace's party is indistinguishable from a missing one). In the module a VM reach is extended by every placement of the VM (live or voided) to its host over the overlap, and an `org_map_void` reaches every span of the mapped key over the mapping's period, so a fact that fed a host-day use is `fact_in_use` at propose and again at approve under the workspace lock that also applies it; the command holds `s.domain` throughout. Resolution of step 8 C2: facts inside an approved aggregate are not `fact_in_use`; only an active use is. A change of a frozen day turns it `superseded_pending`, and the N4 meter-group re-declaration (void and re-declare, lifetime reach) is possible only while no active use holds any second of the asset's life; a use that a sealed statement cites cannot be released, so after a seal the re-declaration waits for step 13 corrections.
  - Lock (10a C1). Every command runs under the `s.domain` write lock taken by `execute`; the seal recomputes the draft, checks the digest and seals under that lock and the vmhistory workspace lock, with the use check reading the ledger under it (lock order vmhistory, then energyuse).
  - Capacity (step 4). `Held` gains `Proposals`, decided ones included, for the 12b `capacity` read; proposals stay bounded by `vm_workspace_journal_mib`.
  - Tests. `vmproposals_test.go`: rights, hold rows and step-up per command; rights per seeded actor and no reach into another workspace; the two-person flow with the approval order, a stale digest, another family's approval, an overlapping scope, a reused proposal id and withdrawal only by the proposer; the common refusal order (another workspace's source and a missing source 403, a bad time `invalid_request` naming `from`, a stopped journal 503 also for an actor without the right); the lost-right close; zone and profile flows; an organisation mapping checked in the session's workspace and an unwired port 503. `vmseal_test.go`: a fact feeding a use refused at propose (VM placement, host span, mapping, host scope) and at approval, admitted once the use is released; the seal refuses another digest `evidence_stale`, seals exactly the draft, blocks the cited use's release, refuses the same id for another period and a claimed day; all six orders of sealing day 1, day 2 and both bill each recorded microjoule once. `modules/vmhistory/inuse_property_test.go`: 200 seeded cases (seed 20261203) of placements on three hosts, voids and held host intervals, where a VM span void is `fact_in_use` exactly when a host it was placed on holds a use over the overlap; a mapping void reaches only its key's VM and host from the mapping's start.
  - Bulk revocation (12a review B1). A proposal store `vmhistory_proposals` (prefix `vmhistory`, rechecked) tallies by proposer every pending proposal of the installation workspace, of every family, the pending zone change and the pending profile, through the new `Registry.PendingProposals`; a bulk revocation, after its decisions are recorded, closes each such proposal whose proposer no longer holds `approve_vm_history_changes` with `CloseProposal`, `CloseZone` or `CloseProfile` (journaled `requester_lost_right`, closer the executor), so a closed proposal can no longer be approved and replay gives the same state (`TestABulkRevocationClosesTheRevokedProposersVMHistoryProposals`). A stopped registry skips the sweep; the approval recheck still closes.
  - Seal and corrections (12a review). Sealing a statement is one-person under `record_vm_billing`: the seal only records what the recomputed draft already holds, from records and uses that two-person facts, aggregates and mappings fed. Step 13 corrections of sealed statements and any un-claiming of sealed seconds must be two-person.
  - Public contract added in step 12a, for the step 12 review: actions `approve_vm_history_changes`, `record_vm_billing` and `VMHistoryRights()`; 25 commands (above) with their fields, targets `vm-source:<source>` and `vmhistory`, the success fields `state`, `proposal`, `kind`, `digest`, `proposer`, `approver`, `reason`, `number`, `zone`, `from`, `version`, `energy_charge`, `statement`, `organization`, `microjoules`, `citations`, `exclusions`; `Held.Proposals`. The command catalogue grows from 294 to 319 mutating commands.
  - Carried to 12b (12a review): `use_pending` answers `invalid_stage`; 12b maps it to `dependency_unavailable` with a retry hint or records the deviation; the 503 from `Resolve` before the right check (an actor without the right learns that the registry stopped) goes to the public-contract review; R3 (exclusions of other organisations' hosts and the seal's time bound), R5 (line identifiers and claims across sources) and the claims of the vCPU, memory and disk quantity statements.
  - Deviations (conservative). `vmhistory.collect` moves to 12b, because the step 6b conditions before any queue path (durable and visible skipped-sample counts, the events and window-settings records, refusing fetch-history targets in `connectors.collection_*`) are not met. Operator span and placement proposals have no command. A refused command answers only the bare code; whether `invalid_stage` means `fact_in_use` or another rule is read in 12b. Direct `VoidSpan`, `VoidPlacement`, `VoidCounter` and `VoidReading` have no server caller and still lack `fact_in_use` (step 3); they gain it with the 12b collect path or stay without a caller. Profile proposals cannot change labels, streams, retention, bases, CPU or memory basis, granule or quantum. Aggregates are proposed and approved one asset-day per command (step 8 N4 batch waits for 12b). Step 11 C2 stays a recorded residual: eviction is not wired, so no profile approval can see an evicted gap.
- Split of 12b (2026-12-04). The 12b remainder exceeds the 1,500 changed-line budget, so it is delivered as 12b and 12c.
  - 12b: every read under `GET /api/v1/vmhistory/...` with its OpenAPI `x-reads` entry; the `capacity` read with JSON tags (step 1 N6) and the energyuse journal, its two limits as settings and released uses no longer counting against the use limit (10a C4); the commands `vmhistory.attribution_record`, `vmhistory.energy_take` and `vmhistory.energy_release` under `record_vm_billing` (step 9 N4) with the 10a C1 lock discipline; `use_pending` answered `dependency_unavailable`; bulk close failures in the bulk command result; the R3 filter of exclusions in the statements read and the R1 remainder shown on the read's energy line.
  - 12c: `vmhistory.collect` (the step 6b conditions before any queue path are not met: skipped-sample counts are not durable, events produce no facts, window settings are constants, fetch-history targets are not refused in `connectors.collection_*`), with it the checkpoints read's `resume_not_permitted` days and refused windows; the vCPU, memory and disk quantity statements and lines with their own claims (step 11 C4, R1 for quantities, R5); `Evict` wiring (step 11 C1, C3 and the C6 origin check); the seal's time bound and worst-case size (R3, second half); the quantum read from the rating profile (R1, second half); batch aggregate approval (step 8 N4).
- Step 12b implementation.
  - Reads (D). Eleven `GET /api/v1/vmhistory/...` routes, each with its `x-reads` entry: `sources`; `sources/{source}/assets` (`after` id, `limit`); `sources/{source}/assets/{id}` (the asset with origins and one page each of spans, placements and counters, cursors `spans_after`, `placements_after`, `counters_after`); `.../assets/{id}/usage?from&to` (the raw `Usage` result); `.../assets/{id}/aggregates` (offset page, step 8 N2); `sources/{source}/hosts/{id}/attribution?from&to` (billing-zone dates, at most 31 days, step 9 N2); `sources/{source}/checkpoints`; `sources/{source}/statements` (optional `organization`); `uses` (the workspace's energy uses and the unreconciled records and uses); `profile` and `capacity` (installation workspace only, like the reconciliation profile). `limit` is 1 to 100 and at most `vm_page`; 0, 101 or text answers `invalid_request`. Bodies are the module's views with Go field names in snake case (`CPUs` is `cpus`), absent lists and objects omitted, zero times empty; every body carries `server_revision`. New module reads: `Registry.Sources`, `Registry.Asset`, `Registry.OrganisationHosts`.
  - Read refusal order: session (`unauthenticated` 401), CSRF header (403), the session's access answer, an unknown query parameter (`invalid_request` 422), neither vm history right (`permission_denied` 403, `authority_unavailable` 503 when the gate cannot decide), a session outside the installation workspace for `profile` and `capacity` (403), a missing or stopped registry (`dependency_unavailable` 503, which answers the step 4 carry-forward that reads must not answer while `Failed()`), then the read's own: a malformed parameter or a period above `vm_max_period_days` `invalid_request`, a source, asset or host of no source of the session's workspace (another workspace's included) `unsupported_command` 404, a VM id for attribution `invalid_stage` 422. Admission is either right of `VMHistoryRights()`; the seeded `sample-admin` and `sample-admin-2` read, `sample-admin-3` and the member are refused 403.
  - Checkpoints. Per collected stream of the active profile: the latest checkpoint, the count of expired windows and the latest 100 of them, and for samples the windows at risk: unfetched windows from the checkpoint up to now − retention + 6 × `window_lag`, counted in query windows. A source with neither assets nor checkpoints answers 404.
  - Statements (R1, R3). Each sealed statement shows its digest, its kWh line (`vm.energy_kwh`, class `other`, quantity floored to 0.000001 kWh) with the floored-away `remainder_microjoules` (R1: shown on the line, not carried), and only the exclusions of hosts it cites or on which the organisation holds a share in any attribution record; the others are counted in `exclusions_withheld`, without host ids.
  - Capacity (step 1 N6, 10a C4). `VMHistoryCapacity`, `VMJournalShare` and the new `VMEnergyUseCapacity` carry snake-case JSON tags with `omitempty`. The read adds held proposals (12a) and the energy use journal: bound, measured size, uses per workspace, active and released uses and the reference source-year bytes (50 hosts × 365 × 650 B, about 11.9 MB). The energyuse limits are settings in their own group: `energy_uses` (active uses per workspace, 100,000, 1,000–1,000,000) and `energyuse_journal_mib` (256, 1–4,096); 0 takes the default. Released uses no longer count against `energy_uses` (`book.holding`, at take, in replay and in `fits`); use ids keep counting every use, so replay still checks the sequence. The capacity alert names the two settings.
  - Commands (step 9 N4, 10a C1). `vmhistory.attribution_record` (`record`, `host`, `day`), `vmhistory.energy_take` (`record`, `digest` of the record's attribution) and `vmhistory.energy_release` (`use`), target `vm-source:<source>`, right `record_vm_billing`, mutating with rationale, step-up, trust-hold rows refuse; the command catalogue grows from 323 to 326 mutating commands. They run under the `s.domain` write lock held by `execute` and call the held variants `vmRecordAttributionHeld`, `vmEnergyTakeHeld` and `vmEnergyReleaseHeld`, so no vmhistory write lands between the recheck and the append. Resolve refuses `dependency_unavailable` when the registry or the energy ledger is missing or stopped. A record whose use is refused after the record was appended answers success with `state` `use_pending` and `use_refused` (the bare code of the take), because the record persisted; the use is then taken by `energy_take`. `energy_take` reads the record by id, refuses another `digest` `evidence_stale` and an unknown record `invalid_stage`, and takes the use from the recomputed record (step 10a). `energy_release` refuses an unknown use or a use of another source `invalid_stage`, rechecks `record_vm_billing` through the release callback and refuses a cited use (`statement_sealed`) `invalid_stage`. Energy use errors map: `ErrInvalid` `invalid_request`; `ErrJournal`, `coverage_unavailable` `dependency_unavailable`; `ErrLimit`, `capacity_exhausted` `prerequisite_failed`; `ErrConflict` `revision_conflict`; `ErrNotFound`, `energy_claimed` `invalid_stage`; the rest as vm history errors.
  - `use_pending` (12a carry-forward). It now answers `dependency_unavailable` (503, `retry` true, `next_action` `retry_later`): the use is taken by `vmhistory.energy_take`, after which the seal succeeds.
  - Bulk revocation (12a carry-forward). The sweep returns how many vm history proposals it closed and how many it could not (a failed close, or a stopped registry, where every proposal needing a close counts as failed); `bulk_revocation.execute` answers both as `vm_history_closed` and `vm_history_close_failed`. They are not persisted in the bulk record.
  - Tests. `vmreads_test.go`: every route in `boundary.go` under `/vmhistory/` is in `x-reads` with its admission, answers 200 for `sample-admin`, 403 for `sample-admin-3` and the member, 401 without a session, 403 without CSRF, 422 for an unknown parameter, and `profile` and `capacity` 403 outside the installation workspace; another workspace's source, asset and host 404 and the sources list shows only the session's workspace; `limit` 0, 100, 101 and text on every paged read with cursors; a stopped registry 503 for an actor with the right and 403 for the member; the billing commands (rights, another workspace's source, the use refused after the record, the seal answering 503 with `retry`, a stale digest, take, release, release through another source, release of a cited use); the statement read's exclusion filter and line remainder; snake-case names; a bulk revocation reporting a close failure; the energy use settings at their bounds and 0. `modules/energyuse`: two active uses fill the limit and a released one frees its place. Properties (200 seeds each, seeds 0–199): `TestOnlyActiveUsesCountAgainstTheLimit` (a take is refused `ErrLimit` exactly when the model holds the limit of active uses, never more active uses than the limit, replay under the same limit; 1,490 refusals at the limit and 826 releases from a full ledger) and `TestAStatementReadKeepsEveryMicrojouleAndNamesNoWithheldHost` (kWh steps × 3,600,000 + remainder equals the sealed microjoules with the remainder below one step, shown plus withheld exclusions equal all, no withheld host id in the body). Hand mutants (14): right check, installation check, stopped registry, page bound, 31-day cap, exclusion filter, zero-time shaping, not-found mapping, take digest, release source, use refused after the record, `use_pending` mapping, bulk close failure count, active-use counting; 13 killed; the `use_pending` mutant survives as equivalent (removing it from the list falls to the default, which is also `dependency_unavailable`).
  - Public contract added in step 12b, for the step 12 review: the eleven read routes, their parameters, bodies and refusals; the three commands with their fields and success fields `state` (`recorded`, `use_pending`, `taken`, `released`), `record`, `host`, `day`, `revision`, `energy`, `use_expected`, `use`, `use_refused`, `digest`, `from`, `to`, `microjoules`; `use_pending` as `dependency_unavailable`; bulk execute fields `vm_history_closed` and `vm_history_close_failed`; settings `energy_uses` and `energyuse_journal_mib`; JSON names of the capacity read. Resolve answering 503 before the right check (an actor without the right learns that the registry stopped) is kept: it is the HYB-193 11.3 order of every command (`modules/commands`), and the reads check the right first.
  - Deviations (conservative). Statements are filtered for every reader, not only customers (no customer reader exists yet). The R3 filter knows a host as the organisation's only through attribution records, so a host whose days were never recorded is withheld for every organisation. Attribution reads recompute their days without memoisation; the 31-day cap bounds the work. Bulk close counts are in the command result, not in the persisted bulk record. The checkpoints read shows no `resume_not_permitted` days or refused windows (12c, with collection). `energy_take` reads all records of the workspace to find one (linear in records).
- Split of 12c (2026-12-04). The 12c remainder exceeds the 1,500 changed-line budget and holds two billing-amount features without a reviewed detailed design, so it is delivered as 12c and 12d, ordered by risk with the items that close review conditions first.
  - 12c: the energy ledger's active-use counter and indexes (12b condition 1); vm history close counts persisted in the bulk job record (12a condition 1, 12b condition 4); the cached reconciliation of the `uses` read (12b condition 5); the statement read hardening (12b condition 2); statement ids unique across the sources of a workspace (10b R5, ids only); the `Evict` wiring decision under step 11 C1.
  - 12d: the vCPU, memory and disk quantity statements and lines with their own claims (step 11 C4, R1 for quantities, R5 claims), which need their own design section and an independent financial design review before code (`.agents/rules/design-first.md`); `vmhistory.collect` with the step 6b conditions before any queue path and the checkpoints read's `resume_not_permitted` days and refused windows; the `Evict` wiring with step 11 C3 and the C6 origin check once its preconditions (below) hold; the seal's time bound and worst-case size (R3, second half); the quantum read from the rating profile (R1, second half); batch aggregate approval (step 8 N4).
- Step 12c implementation.
  - Active-use counter (12b condition 1). The energy ledger's book keeps the count of active uses, the active use of each source and consumer, and the active uses of each source and host, updated by the one store and the one release that take and replay share. `holding`, the consumer repeat check, the `energy_claimed` overlap check and `InUse` read them instead of scanning every use, so a take, a release and a replayed record cost the active uses of one host instead of all uses, and replay is no longer quadratic. `Ledger.Mark` (twice the uses taken minus the active ones, which grows with every take and release) serves the reconciliation cache. Property `TestTheActiveUseIndexEqualsAScanLiveAndAfterReplay` (200 seeds, seeds 0–199, two workspaces, a limit of 6): after every take or release the counter and both indexes equal a scan of all uses, `InUse` over random open and closed periods equals a scan, and a replayed ledger holds the same uses and the same indexes.
  - Bulk close counts persisted (12a condition 1, 12b condition 4). The sweep now runs after the deny and before the job record is written; the `bulk_revocation_job` decision record carries `vm_history_closed` and `vm_history_close_failed` (`omitempty`, so a record without a sweep keeps its bytes; any other decision kind holding either is not shaped and does not replay); the bulk view keeps them (`Registry.Swept`), the rebuild from the decision ledger restores them, and the bulk job row of the identity bulk-revocation reads shows both. The command result keeps its two fields.
  - Reconciliation cache (12b condition 5). The `uses` read answers the reconciliation from a per-workspace cache in the energy use book keyed by the vm history record mark (the count of records, which grows with every record and is the only way a record changes state), the ledger mark and whether the energy charge is on; a key read before and after the computation must agree before the result is kept, and the cache goes with the book on close. Start-up and `vmEnergyReconcile` still compute fresh. Test `TestTheCachedReconciliationEqualsAFreshOneAfterEveryChange` compares cached and fresh after a record without its use, a record with its use, a release, a new take and the charge switched off.
  - Statement read (12b condition 2). Exclusions are shown for the hosts the statement cites or on which its organisation held a share in a record that existed when it was sealed (`Registry.StatementHosts`; records and statements keep an in-memory ordinal that replay rebuilds in the same order), so a later record no longer changes what an old statement shows. The sealed statement's `digest` is shown only when nothing is withheld, because a digest of bytes the reader cannot see verifies nothing. Outside the installation workspace the `organization` parameter is required (`invalid_request` without it). Tests `TestAStatementShowsTheOrganisationsHostsAsOfItsSeal`, `TestAReaderOutsideTheInstallationMustNameTheOrganisationOfTheStatements`, and the read property now also asserts the digest rule.
  - Statement ids (10b R5, ids). A seal under an id that a statement of another source of the workspace holds is refused `ErrConflict` (`revision_conflict`), so rating line ids no longer collide across sources. Replay does not add this check, so a journal sealed before 12c still starts (as R6, replay accepts more than a live seal and cannot over-bill). Claims stay per source; double counting across sources that bind one physical host stays the owner residual (10a C5).
  - `Evict` wiring (step 11 C1, C3, C6). Not wired. Under C1 a day may be evicted only when a sealed statement claims it, and under the step 11 rules a host day with any attribution record, and a VM day placed on such a host, is never evicted, while a sealed energy statement claims only recorded days and no quantity statement exists yet. Together no day is evictable, so a wired eviction would remove nothing; wiring it now would only add a deletion path while retention (D06) is an open owner decision. It waits in 12d for D06 and for a retention rule of records and claims; C3 (no `s.domain` across `Evict`, a bounded `plan`) and the C6 origin check move with it, and `collectionReferenced` keeps every `vmday-` collection by prefix, which only keeps more.
  - Hand mutants (25): the counter at take, release without the counter, the host index or the consumer index, store without either index, a replayed release bypassing the indexes, `InUse` on the wrong host key, the sweep fields allowed on other decision kinds, the sweep fields dropped on decode, the as-of-seal ordinal, cited hosts dropped, the cross-source id check removed and made to include the own source, the rebuild, the job record, the view and the row dropping the counts, the cache key without the charge, the ledger mark or the record mark, a ledger mark blind to releases, the digest always shown, the organisation optional outside and required inside the installation workspace. 24 killed; the cross-source check including the own source survives as equivalent (the own source's id has already returned as a repeat or `ErrConflict` before the loop).
  - Public contract added in step 12c, for the step 12 review: decision ledger fields `vm_history_closed` and `vm_history_close_failed` on `bulk_revocation_job` (a ledger written by 12c with a non-zero count does not open under an older binary); bulk job row fields `vm_history_closed` and `vm_history_close_failed`; the statements read requiring `organization` outside the installation workspace, its exclusion set as of the seal and its `digest` only when nothing is withheld; a seal refused `revision_conflict` for an id held by another source; Go API `energyuse.Ledger.Mark`, `vmhistory.Registry.RecordMark`, `vmhistory.Registry.StatementHosts` (replacing `OrganisationHosts`), `bulkrevoke.Registry.Swept`, `bulkrevoke.View.VMClosed`, `VMUnclosed`, `decisionledger.Decision.VMClosed`, `VMUnclosed`. No command is added; the command catalogue and the trust-hold count are unchanged.
  - Deviations (conservative). Records counted toward the as-of-seal hosts are those stored before the seal in journal order, not by time. The cache is not bounded by entries beyond the workspace cap (`vm_workspaces`). Cross-source id uniqueness is checked at seal, not in replay. Items moved to 12d are listed in the 12c split above.

## Step 13. Screen (~900; ui-designer review; owner screen verification)

- Placement with the ui-designer within B02, P06, S01 and S04: assets with spans and basis, counters by quantity and role, usage with complete, settled and incomplete apart, aggregates awaiting approval, attribution with idle, uses, capacity and windows at risk, "synthetic, not countable" and `coverage_unavailable` stated plainly.
- Shared `CommandPanel` refusals, terminology review, full-width layout without accent strips; the owner verifies (HYB-451).

## Step 14. Independent QA and domain verification (~500 of records; QA and domain reviewer, read-only)

- QA scenarios for DC01, PO06 and SIM06 through `vcentersim`; a domain reviewer separate from the author checks counters, settlement and attribution against HB-13. Results in `docs/features/HYB-201/verification.md`; anything real stays NOT_RUN.

# 6. Tests

- **Per step.** Literal refusals, each against a second workspace that exists; every setting at its bounds and 0.
- **Properties (fixed seeds, `math/big` model, exact decimals).**
  - Counter deltas: within one generation the paired deltas between two readings sum to their difference, for every partition.
  - Resets: adding or moving a generation change never increases any period's energy; nothing counted across a generation, a decrease or a gap.
  - Interval and level: no interval in two adjoining periods; level × seconds exact; groups never mix.
  - Settlement: `F` parts non-negative and summing to the delta; energy(A) + energy(B) = energy(A ∪ B) for adjoining aligned periods; with `none`, energy equals HB-200.
  - Attribution: per granule floored shares plus idle equal host energy and idle ≥ every remainder; attribution(A) + attribution(B) = attribution(A ∪ B) per organisation and idle; invariant under VM order.
  - Quantities: floor never above the exact value, remainder below the quantum; approved aggregates of a month equal the raw month.
  - Single use: no host and instant in two active uses; no VM, dimension and second in two sealed statements.
  - Provenance: a fact counts exactly when its origins contain the subject's effective collection.
  - Replay equals live state.
- **Acceptance, synthetic.** Resize within a month, gap, reset, DST months, GB against GiB, `KB` as KiB, kW refused for cumulative energy but taken as a power level; missing history neither zero nor complete; today's size never fills a past month.
- **Truthful refusals.** A synthetic use; ports `unavailable`; a real binding; `energy_charge off`; an `extended` span billed; `capacity_exhausted`.
- **Mutation runs.** Per step, cleaning GOCACHE per batch.
- **Not tested.** A real vCenter, real counters, units and retention, other operating systems.

# 7. Out of scope, double-count risks and owner questions

- **W-10 (HYB-195) and W-11.** Condition for HYB-195: `powerclaims` writes `hawkeye_power_claim` uses through `energyuse` for the host and period, and `HawkEyeCoverage` replaces `HostScope`.
- **HYB-199 (W-12).** `PoolCoverage`; `costpool_power_basis` uses; a pool power component of a site with an active `vm_attribution` use that carries energy lines is refused.
- **Not built.** Prices, a production billing consumer of the rating lines, real authentication, deployment.
- **D02, D03, D06, D07.** Final capacities, precision and rounding, retention, real providers.

**Where energy or cost could still be counted twice.**
1. HawkEye GPU power and vCenter host energy for the same hardware: only the two-person `HostScope none` guards it while W-10 is deferred; a wrong declaration is not detectable until the HYB-195 condition is built.
2. A pool power component and energy lines for the same site: guarded by `energy_charge off` and `PoolCoverage unavailable`; the HYB-199 condition is required before either changes.
3. One machine under two sources: `asset_seen_elsewhere` within a workspace; not detectable across installations.
4. VM-level power beside host attribution: role `estimate`.
5. A wrong additive group or a mis-declared redundant meter: two-person; `meters_disagree` only when a redundant meter exists.
6. Raw and aggregate for one day, allocated and used for one dimension, or two statements for one VM second: excluded by construction and properties.

**Owner questions.**
1. Which vCenter and ESXi versions, statistics levels, counter and event retention and read-only account model are deployed?
2. Are customers charged for allocated or for used CPU and memory?
3. What are the billing units and rates per product or contract?
4. Is energy charged to customers separately, or only an input to the cost pool's power component?
5. Who approves daily aggregates, accepted losses and organisation mappings: MSP operators only, or with customer acknowledgment?
6. Is one vCenter per installation shared across customer workspaces, or bound per customer workspace?

# 8. Design review round 1

The independent read-only design review of commit `28173510` returned CHANGES REQUIRED with B1-B5 and C1-C12. All are folded in above; a bounded re-review is needed before step 1.

| Finding | Resolution | Where |
| --- | --- | --- |
| B1 window subjects invalid in connectors | Additive `fetch_vm_history` / `source_history`; `ScopeID` = stream listed in binding scopes; day in the period; pins listed | 2 "Collection subjects"; step 5 |
| B2 origin tied to one collection | `Origins` set with `origin_add`; use checked against the subject's effective collection; resume before abandon; `collection_superseded` permanent; crash tests | 2 "Provenance"; steps 3, 6 |
| B3 consumer granularity; non-additive shares | 300 s granules with largest remainder; attribution record as the single consumer; statements cite shares; release only while none sealed; additivity property | 2 "Attribution", "Single use"; steps 9, 10 |
| B4 counter kinds cannot express used CPU and memory | `Quantity` dimension; `level` kind for any level unit; groups scope totals, overlap and roles; literal values | 2 "Counters by measured quantity"; step 2 |
| B5 capacity budgets | Stream-day subjects; artifacts without rows; capacity table; derived defaults; start-up check; `capacity_exhausted` before append; alert and windows at risk | 2 "Capacity"; 3; steps 1, 4, 6 |
| C1 all limits as settings | Every `Limits` field plus placements; sizing note | 3; step 1 |
| C2 zero is conservative | Required role, empty not summed; empty basis not billable; step 7 equality energy-only | 2; steps 2, 3, 7 |
| C3 operator facts | Countable only after two-person approval, subject to `fact_in_use`; test-only provider-mode profile | 2 "Provenance"; step 10 |
| C4 duplicate machines | `InstanceUUID`, `asset_seen_elsewhere` | 2 "Identity"; step 3 |
| C5 second binding for a source | `source_bound_elsewhere` | step 6 |
| C6 intake purpose and eviction keep | `PurposeVMHistory` in `Subject.valid`; keep and `collectionReferenced` consult origins | 2 "Provenance"; steps 5, 6 |
| C7 pro-rata and still meter | Cumulative `F`; `meter_still` reason | 2 "Settlement", "Counters"; steps 2, 7 |
| C8 alignment | Runtime check, `boundary_not_read` / `aggregate_misaligned` | 2 "Settlement"; steps 7, 8 |
| C9 day edges | Server-computed from `vm_billing_zone`; `aggregate_overlap` | 2 "Daily aggregates"; step 8 |
| C10 capacity unit | Logical CPUs (P); incomplete host blocks attribution | 2 "Attribution"; step 9 |
| C11 rating class; ledger ownership | Class `other`, quantity-based rules only; `energyuse` owns all uses and its journal | 2 "Billing units", "Ownership"; step 10 |
| C12 refusals and in-use recheck | HYB-193 11.2-11.4; `fact_in_use` at propose, approve and apply | 2 "Corrections"; step 12 |
| Front matter `ticket` | Optional OKF field per `knowledge-format.md:11`; kept | 1 |

# 9. Design review round 2

The bounded re-review of `97650d57` found round 1 resolved and raised two blocking items from the stream-day design, R1 and R2, and conditions C-a to C-f. All are folded in above; a bounded re-review of this revision is needed before step 1.

| Finding | Resolution | Where |
| --- | --- | --- |
| R1 a restart abandons every running day collection | At start, running `fetch_vm_history` collections get `AccessLost(process_restarted)` and are resumed from the checkpoint; other operations keep `Abandon`; expired windows arrive as `window_expired` marker parts so the day completes truthfully; restart allowance in the capacity table; the recommended route was possible, so the alternative was rejected | 2 "Collection subjects", "Rejected alternatives"; 2 "Capacity"; steps 5, 6 |
| R2 day artifact shape impossible in intake | One rowless original artifact per window (`Chunks = 0`, whole digest at registration), own cap `intake_vm_history_artifacts`; `Origin.Record` is a line index; bytes marked unavailable once applied; durable bytes depend on HYB-462; capacity recomputed with a daily inventory window (17,885 artifacts per binding-year) | 2 "Provenance", "Capacity"; 3; step 5 |
| C-a record size against `MaxLine` | Window records split at `vm_batch` (default 4,000) with a closing `window_applied` marker; `ErrConfig` when a record could pass half of `MaxLine`; tests at the bounds | 2 "Capacity"; 3; step 4 |
| C-b start-up memory and journal cap | Memory and replay time in the capacity table and read; `vmhistory_journal_max_mib` capped at 4,096, default 2,048 | 2 "Capacity"; 3; step 1 |
| C-c capacity items and the alert | Inventory, events, markers, `origin_add` and restarts in the table; two-source workspace reaches 1,024 MiB in about 0.8 years; the alert names the settings to raise and states that only D06 clears it beyond 4,096 MiB | 2 "Capacity"; step 1 |
| C-d two journals | Record first, then use; start-up reconciliation with `use_pending` and `energy_stale`, resolved only explicitly; crash test | 2 "Single use"; step 10 |
| C-e statement periods | One record per host and billing-zone day; statements over whole days cite per-day shares; `period_not_whole_days`; no use while `energy_charge` is off | 2 "Attribution", "Single use"; steps 9, 10 |
| C-f idle and remainders | VM shares floored; idle takes every remainder (provisional), replacing the round-1 largest remainder | 2 "Attribution"; 3; step 9 |
| Mid-day checkpoint | Replaced in round 3 (K1): pages start at the checkpoint cursor; step 6 test of the ended chain | 2 "Collection subjects"; step 6 |

# 10. Design review round 3

The bounded re-review of `a89306d9` returned APPROVE WITH CONDITIONS, K1-K6. All are folded in above; this revision needs no further design review, and each condition is checked again in its step's change review.

| Condition | Resolution | Where |
| --- | --- | --- |
| K1 Files manifest impossible for future windows | Day collection uses `Shape = Pages`, one page per window, cursor and next by window start, `""` after the last; start cursor at the checkpoint; totals undeclared; window bytes carry their bounds; expired window as a zero-row page | 2 "Collection subjects"; steps 5, 6 |
| K2 batch bound against the default | `vm_batch` default 2,000, range 1–2,048; default pinned in the step 1 test | 2 "Capacity"; 3; step 1 |
| K3 restart of interrupted collections; refused resume | Only `Collecting` ones get `process_restarted`; `Interrupted` ones are left; a refused `Resume` abandons under a retired binding, else `resume_not_permitted` with an operator step; tests | 2 "Collection subjects"; 3; step 6 |
| K4 shared intake and connectors journals | Both in the capacity table, start-up check and read; vm_history limited to a 25% share of each, refused with `capacity_exhausted` before it is passed | 2 "Capacity"; 3; steps 1, 6 |
| K5 bytes kept by the server keeper; registration fields | Window bytes never go to `keepFile`, are dropped after apply and marked unavailable; `system:collector`, scan and bodies `not_run`, syntax `passed` | 2 "Provenance", "Capacity"; 3; step 6 |
| K6 false `use_pending` while energy charge is off | `UseExpected` on each record; reconciliation only for records that expect a use; switching on applies to new records | 2 "Single use"; step 10 |
| Front matter | `status: draft` kept, as the merged HYB-195 design (`docs/features/HYB-195/design.md:5`) and `knowledge-format.md:8` allow; `ticket` and `updated` kept | front matter |

## Step 2 review carry-forwards

Financial and DBA review of step 2: APPROVE WITH NOTES. All six implementation deviations were accepted (energy/cumulative/primary wrapper for HB-200 tests, `meter_still` on hosts only, empty Wh total when not a whole number of µWh, defaults with `Profile = 0` when no profile is installed, required `Kind`, epoch siblings matching on longest gap).

- **Steps 7 to 12.** Settlement, aggregates, attribution and `energyuse` read `Joules` only, never `Total` or `CounterEnergy.Energy`; steps 10 and 12 state this in their reads and the public contract.
- **Steps 8 to 10.** A record that must cite a profile version refuses, or is not written, when `Profile = 0`.
- **Step 7 (N1).** A still member of an additive group makes the energy group `meter_still`; an accepted loss must not drop the other members' energy. Scope it to the still member or define how groups and `meter_still` combine.
- **Steps 3 and 12 (N2).** `PutMeterGroup` and `VoidMeterGroup` turn a withheld overlap into a summed total and must be two-person before any caller or command is wired.
- **Step 3 (N3).** "Host alive" means within the asset's lifetime until power state and placement exist; a powered-off host reads as `meter_still`, which is conservative.
- **Step 7 or 12 (N4).** Rolling an epoch out of an additive group withholds the total until the group is voided and re-declared naming both epochs; document the procedure.
- **Tests (N5).** Add property coverage keys for a summed additive group and for epochs; `meter_still` stays covered by example tests only.

## Step 3 review carry-forwards

Financial and tenant review of step 3: APPROVE WITH NOTES. Accepted deviations: origins required on every collected write; non-countable facts stay in totals while the result is `incomplete` with the standing; a repeat while the first collection runs adds its origin; the proposal cap is a constant for now; operator span, placement and meter-group voids are two-person already; ports are unwired until step 6 and called under the workspace lock. N2 (an ignored re-form at approval) is fixed: a proposal that no longer forms is refused.

- **Step 4.** Make the proposal cap a `Limits` setting or count only pending proposals so `ErrLimit` stays truthful; add capacity rows for 1 to 4 origins per fact, `origin_add` ops and retained proposals; replay reproduces origin order and the drop-oldest result; remove or keep unreachable the test-only `putMeterGroup` and `voidMeterGroup`.
- **Step 6.** The Collections port answers `collection_superseded` only after a successor collection of the subject has completed; while a successor runs or after an abandonment without one it answers a temporary standing. Port implementations never call back into vmhistory (lock order: vmhistory workspace lock, then connectors or energyuse). Recheck the four-origin cap against the connectors rule on concurrent collections per subject.
- **Steps 7 to 10.** Read `Joules` only from `complete` or `settled` results. Settlement clears only boundary reasons and never settles a result carrying a provenance standing or `basis_not_billable`. The Uses port treats a zero `to` as open-ended, with a test.
- **Step 9.** Define and enforce placement basis billability (empty or `extended` never attributes); use placements for "host alive"; list a host's placements or refuse host ids in `Placements`.
- **Step 12.** Check the proposer's right at propose; add `fact_in_use` to direct voids of collected facts; wire the lost-right close trigger.

## Step 4 review carry-forwards

Step 4 change review (DBA, financial, tenant): CHANGES REQUIRED, fixed in step 4. The replay footprint now reads sources in sorted order, so a repeated record is refused with several sources. A failed `admit` record now removes the workspace and releases its bytes. The `vm_batch` × 256 B check is described as a sanity bound. An approval whose apply fails after its record also stops the registry.

- **Step 12.** A 503 for `ErrJournal` states that the outcome is unknown until restart: the record may be on disk while memory was rolled back.
- **Step 12.** Decided proposals are kept and bounded only by `vm_workspace_journal_mib`. Account for them in the capacity read, or cap them, before proposal routes are exposed.
- **Steps 7 to 12.** Usage reads still answer while `Failed()` is true. Refuse or flag them before any step wires them into charges.

## Step 5 review carry-forwards

Security and public-contract review of step 5: APPROVE WITH NOTES. Accepted deviations: `vcentersim-v1` as a built-in profile, so a replayed connectors journal gains one settings record (the pin covers non-settings ops and the earlier profiles, verified against the pre-step-5 revision); the collector profile count and intake limits assertions updated; a separate verifier `system:vcentersim`; window artifacts bounded per workspace only and outside `TotalArtifacts`; windows registered with scan and bodies `not_run` land in intake state `rejected` (K5); `vm_history` artifacts never evicted; simulator expiry only through `FaultPlan.ExpiredBefore`; a host reset expressed by boot time; `process_restarted` refused for every other operation.

- **Step 6.** Register windows only for workspaces vmhistory has admitted, and refuse a window before the intake workspace is created when `VMHistoryArtifacts` is 0, so the installation bound `vm_workspaces × intake_vm_history_artifacts` holds. Extend `linkMatches` (`apps/api/server/intakelink.go`) for collecting day subjects of `source_history`, scoped to the workspace. vmhistory never reads a window's intake `rejected` state as a security verdict or filters windows by it, and never shows it without the `not_run` reasons. The server start change for `process_restarted` (R1) and its pins are still owed. Adding `fetch_vm_history` or `source_history` to the server command enums is a public-contract change with its own review.

## Step 6a review carry-forwards

Change review of step 6a: CHANGES REQUIRED, corrected in the same step. A held counter is restated by every window, so the print-conflict guard holds (a profile unit change refuses the window) and an earlier day reads `collection_running` while a later day that restates its counter is open. Every journal write on the VM path is counted in the K4 shares, and share room is checked before a day collection starts. The settings notes state the start refusal for the shared journal bounds.

- **Step 6b.**
  - `source_bound_elsewhere` (C5), before any queue path exists.
  - Rebind handling: a checkpoint that lies before the new binding's `From`.
  - `resume_not_permitted`; today a refused resume stops the stream with `resume_refused`.
  - The `vmhistory.collection_abandon` command.
  - Re-collection with origins. Include the B1(2) test: a counter first stated by an abandoned or non-countable collection becomes countable once a later countable collection that redelivers it completes.
  - A crash between `ReceivePage` and `PutCheckpoint`.
  - Second-workspace tests for collections, checkpoints and the Collections port.
  - Recheck the four-origin cap.
- **Before any queue path.**
  - Translate events, or record that the events stream is not collected.
  - Make the window size, lag and attempts settings, or record them as a deviation.
  - Count skipped samples durably and make the counts visible.
- **Step 7.** No result over an expired window is complete or settled, and settlement never settles such a gap.
- **Step 12.** The `vm_collect` queue command and the capacity and checkpoint reads are public contract.

Re-review of the 6a corrections: APPROVE WITH NOTES. Further 6b items: a refused window's intake artifact is marked unavailable, or registration moves after a successful `ApplyWindow`; a test for `AccessLost(permission_withdrawn)` on a capability withdrawn mid-run and its resume. Step 12 shows refused windows in the checkpoints read.

## Step 6b review carry-forwards

Change review (security, tenant, financial, public contract): APPROVE WITH NOTES. The provenance rule that reports `not_countable` instead of `superseded` when the effective collection redelivered a fact but is not countable is correct; it only chooses between two non-billable standings. `vmhistory.collection_abandon` is accepted as a single-person command with the `operate_collections` right, consistent with `connectors.collection_abandon`.

Deviations recorded:

- **C5 is stricter than section 2.** A second fact-history binding of one source in one workspace is refused at bind and at every standing check, also for synthetic sources, because checkpoints are keyed by workspace and source. The bind check is skipped in replay because refused binds are never journaled.
- **C6 keeps every `vmday-` collection from eviction by prefix.** Collection IDs are server-generated, so the prefix cannot be forged; the effect is keeping too much. Step 11 replaces it with the origin check.
- **A withdrawn capability never resumes a day.** A collection is pinned to the capability revision it started under, so renewing the declaration does not resume it; the day stands `collection_running` until it is abandoned and then re-collected under the current declaration. The alert names that remedy. The 6a carry-forward "and its resume" is met for lost read access only.
- **Reason codes differ by moment.** A withdrawal found before a window reports `resume_not_permitted`; one found during a window reports `not_permitted`. Both interrupt the collection with `AccessLost(permission_withdrawn)`.
- **Deferred before any queue path.** The events stream is fetched and checkpointed without producing facts; window size, lag and the 16 attempts are constants; skipped-sample counts are not durable.

Conditions:

- **Before any queue path (step 12).** Events translated or not collected; window settings or recorded deviations; durable and visible skipped-sample counts; refuse fetch-history targets in `connectors.collection_*` (abandon, resume, hold, adopt and retire proposals) or route them through vmhistory with share measurement and no Adopt; optionally require a rebased checkpoint to start on a UTC day boundary.
- **Step 11.** Replace the prefix keep with the C6 origin check.
- **Step 12.** A negative test of `vmhistory.collection_abandon` with an ID that exists only in another workspace; non-console and AI actors; show `resume_not_permitted` days and refused windows in the checkpoints read.

Re-review of the step 7 corrections: APPROVE WITH NOTES. Further items: a redundant meter that covers only part of the period, or is itself reset, gives no cross-check (true before step 7 as well); it belongs with the stretch-wise comparison (option a). Add a used level reading offset from the 900 s grid that crosses an aligned edge and assert `boundary_not_read` under `pro_rata_seconds`, so applying the boundary rule to used groups is caught.

Re-review of the step 8 corrections: APPROVE WITH NOTES. Further items for step 9: add a test that withholds a used series of a non-current day (surviving mutant M8), a test for a zone change starting at a missing or repeated midnight (M2), and assert configuration `Uncovered` in the withheld view (M6). Consider narrowing `vm_sources` to at most 4, the most that can start at the 4,096 MiB cap; an installation that set `vm_sources` 2 with 1,024 MiB per workspace now refuses start, so release notes must say so. `Aggregates()` returns frozen results as a history read; step 10 consumes `Days` only.

## Step 10b review carry-forwards

Financial, tenant, DBA and public-contract review of step 10b: APPROVE WITH CONDITIONS, no blockers. The full server package times out on main as well (not a regression from 10b).

- **R1 (step 12, financial).** Each statement floors away up to 3,599,999 µJ with no carry into the next. Persist or show the remainder on the line, or record an owner decision that it is written off; read the quantum from the rating profile instead of the constant.
- **R2 (residual until step 13).** After a supersession of a cited day, the new record's use stays pending (the cited use cannot be released), so every organisation sharing that host-day is refused a seal over that day, not only the cited organisation. Nobody is over-billed; billing is delayed and must seal around the day.
- **R3 (step 12, tenant and capacity).** Exclusions are host-wide: unrelated hosts can block an organisation's seal and grow its statement towards `RecordBound`, and statements list other organisations' host IDs. Filter exclusions shown to customers, measure the worst-case size and bound the seal's time under the domain lock.
- **R4 (step 12).** `attribution_unrecorded` days do not block a seal; make the need for a catch-up statement over exactly those days visible.
- **R5 (step 12, C5).** Statement IDs and claims are unique per source, so line IDs can collide across sources in one workspace; cross-source double counting remains open.
- **R6 (residual).** Replay does not recheck whole days, `MaxPeriod`, the energy-charge setting or exclusions; it cannot over-bill.

## Step 11 review carry-forwards

Financial and DBA review of step 11: APPROVE WITH CONDITIONS, no blockers (`Evict` has no server caller). Eviction cannot change any retained period's amount, statement or replay; the digest is deterministic; lock order is vmhistory then energyuse.

- **C1 (root decision 2026-12-03, before step 12 wires `Evict`).** No write-off of unbilled revenue by eviction: step 12 keeps every day that no sealed energy or quantity statement claims, in addition to the step 11 rules. Writing off approved but unbilled days after retention, or a retention floor below the billing and correction window, needs an owner decision; the 30-day floor stays as the minimum.
- **C2 (step 12 or 13).** After an eviction, a profile with a larger `still_seconds` makes neighbouring windows `raw_evicted`; profile approval warns, or this stays a recorded residual.
- **C3 (step 12 wiring).** Do not hold `s.domain` across `Evict` if the `Uses` port can take it; bound the time `plan` holds the workspace lock; replace the `vmday-` prefix keep with the C6 origin check.
- **C4 (step 12).** Quantity statements read a frozen aggregate's stored result, not the recomputed `raw_evicted` view.
- **C5 (accepted).** Eviction frees memory, not journal bytes; removed readings still count against `vm_readings`.

## Step 12a review carry-forwards

Tenant, security, financial and public-contract review of step 12a: CHANGES REQUIRED (vm history proposals were missing from the bulk-revocation proposal stores) -> APPROVE WITH CONDITIONS after the fix. Lock order, tenant isolation, `fact_in_use` reach, digests, step-up and trust-hold rows pass; sealing by one person under `record_vm_billing` is accepted because the draft is fixed by two-person approved facts and bound by its digest.

- **Step 13.** Corrections or un-claiming of a sealed statement are two-person.
- **12b.** `use_pending` maps to `dependency_unavailable` with a retry hint, or the deviation is recorded; `Resolve` answering 503 before the right check goes to the public-contract review; statement reads filter exclusions to the organisation's hosts (R3); ids unique per source (R5); vCPU, memory and disk statements need their own claim or use protection.
- **12b.** Report bulk close failures in the bulk job result, not only in the log. The sweep closes the pending vm history proposals of every proposer who has lost the right, not only the bulk targets, the same rule approval applies.
- **Step 11 C1 and C3** still apply before `Evict` is wired.

## Step 12b review carry-forwards

Tenant, security, financial and public-contract review of step 12b: APPROVE WITH CONDITIONS. Every read is scoped to the session workspace with other workspaces' ids answering 404; R3 shows no withheld host to today's installation-only readers; released uses leave the active limit without re-citation; lock order and bounds pass. Step 12a added two installation actions, which changed the result-authority read snapshots; 12b updates the three pins as earlier rights steps did.

- **12c.** Keep an active-use counter in the energy ledger instead of scanning on every take and replay (replay is quadratic today).
- **12c, or before any customer-facing statement read.** Compute shown exclusions from the hosts as of the seal; drop `digest` from filtered views or add a digest of the filtered view; require the `organization` filter for non-installation readers.
- **Step 13 OpenAPI.** Document that `vmhistory.attribution_record` can answer 200 with `state: use_pending` and `use_refused`, so clients check `state`.
- **12c.** Persist bulk close failures in the bulk job record, not only in the command result (12a condition 1).
- **12c.** Bound or cache the reconciliation that `vmhistory/uses` recomputes on every read.
- **12c.** Step 11 C1 and C3 (`Evict`), 10b R5 (statement ids unique only per source) and claims for quantity statements remain open.

## Step 12c review carry-forwards

Tenant, security, financial, DBA and public-contract review of step 12c: APPROVE WITH CONDITIONS, with no pre-merge conditions. The reconciliation cache key cannot miss a change; "as of the seal" by journal order is deterministic across replay; the ledger indexes equal a full scan live and after replay; leaving `Evict` unwired loses nothing because under step 11 C1 no day can be evicted today. The 12b paragraph saying the bulk counts are not persisted is superseded by this step.

- **Applied before merge (condition 2).** The vm history sweep of a bulk run still closes installation proposals of anyone who lost the right, but the closed and failed counts are recorded and shown only when the bulk runs in the installation workspace; elsewhere they are logged only, so another workspace's readers learn nothing about installation proposals.
- **Release notes.** Once a bulk run records non-zero vm close counts, an older binary cannot open the decision ledger; rollback past that point is impossible.
- **12d.** The window between the vm closes and the job record can lose the counts with the job record (the job loss already existed); for an exact audit, write the job first and amend it, or journal the sweep with the job.
- **12d, carried.** Quantity statements need their own design and review first (claims, step 11 C1 for quantities); `Evict` stays unwired until D06 and step 11 C1, C3 and C6; the seal time bound and size; the quantum from the rating profile; cross-source id uniqueness is checked at seal only.

# 11. Step 12d design: quantity statements

Written on 2026-12-03 on branch `design/HYB-201-step12d` from main `3fc33bb3`. This section is decision-complete for 12d-1 to 12d-3 below and needs an independent financial, tenant, DBA and public-contract design review before any code (`.agents/rules/design-first.md`). Marks as in section 1: **F** fact read at `3fc33bb3`, **A** assumption, **U** unknown, **D** decision. Root decisions are taken under the owner's delegation for pending build-out decisions and are changeable; each fails toward not billing, changes no amount silently and writes nothing off.

## 11.1 Facts

- **Frozen day content (F).** An approved aggregate freezes the `Usage` result of one asset and billing-zone day (`modules/vmhistory/aggregate.go:30-39`). Its `Configuration` holds one `Entry` per span organisation key with `Seconds` and, per dimension, `Integral` and `NotStatedSeconds` (`modules/vmhistory/types.go:193-213`); the empty key is kept apart in `None` (`modules/vmhistory/usage.go:86-91`). The integral is value × seconds summed over spans (`usage.go:16-28`, `:73`): CPUs are whole counts (`registry.go:388-393`) and memory and disk are bytes (`number.go:36-46`), so the integrals are exact vCPU-seconds and byte-seconds. The configuration is `incomplete` for uncovered seconds, a dimension not stated, a basis that is not billable or a provenance standing (`usage.go:93-110`).
- **Day gate (F).** `dayView` presents the frozen result only while its recomputed standing is empty; otherwise the result is withheld and the frozen one is given apart in `Frozen` (`aggregate.go:385-403`); the standing is `raw_evicted`, a temporary code or `superseded_pending` (`aggregate.go:208-220`).
- **Keys are not organisations (F).** A span's `Organization` is a source key; a two-person `org_map` maps it to an organisation id for a period on the 900 s grid (`modules/vmhistory/orgmap.go:120-170`), and the `Organisations` port answers `known`, `not_found` or `dependency_unavailable` (`orgmap.go:29-39`).
- **Energy statement model to mirror (F).** Draft and seal compute the same statement under the vmhistory workspace lock (`modules/vmhistory/statement.go:189-238`, `:325-373`); claims are kept per source and (host, organisation) and rebuilt by replay (`statement.go:292-321`, `registry.go:80-81`); replay checks shape, sums, records and claims and asks no port (`statement.go:380-406`). Statement ids are unique across the sources of a workspace at seal only (`statement.go:347-351`).
- **Seal command (F).** `vmhistory.statement_seal` recomputes the draft and compares its SHA-256 digest with the stated one (`apps/api/server/vmchanges.go:205-231`). No route serves a draft: `vmStatementDraft` has no caller (`apps/api/server/vmstatement.go:36-43`; routes `apps/api/server/boundary.go:149-159`), so a client cannot learn the digest it must state over HTTP.
- **Rating path (F).** `vmStatementLine` builds one `rating.Line` with class `other`, SKU `vm.energy_kwh`, a quantity floored to six decimals and the remainder (`vmstatement.go:12-16`, `:55-77`). `vmStatementLine` has no caller outside tests (repository grep at `3fc33bb3`), and charge candidates are priced from normalised charges only (`apps/api/server/candidatepricing.go:13-104`). A line quantity is parsed under the consumer's decimal profile and refused, not rounded, when it has more fraction digits than `InputScale` (`packages/primitives/decimal/decimal.go:160-161`); the seeded charge profile has `InputScale` 4 (`apps/api/server/candidateseed.go:19`). A rating policy's `Quantum` is a money quantum from 1 to 0.0001 (`modules/rating/types.go:33-35`), not a quantity quantum.
- **Profile (F).** `cpu_basis` and `memory_basis` default to `allocated`, `quantum` to `0.000001` and `rounding` to `floor` (`modules/vmhistory/profile.go:87-92`); profile proposals cannot change bases or quantum (step 12a deviations).
- **Bounds (F).** `RecordBound` is 512 KiB (`modules/vmhistory/journal.go:39`); identifiers are at most 128 bytes (`types.go:22`), as are rating line ids (`modules/rating/types.go:12-27`). The start-up capacity formula has no row for statements (`apps/api/server/vmhistorycapacity.go:28-34`).
- **Eviction (F).** `evictable` keeps a day that is not approved and final, is not yet due, has a pending revision, or overlaps any attribution record of the host or of a host the VM was placed on (`modules/vmhistory/evict.go:188-204`); it has no rule for statements because only recorded days are cited today.

## 11.2 What a quantity statement is (D)

- **Content.** `QuantityStatement{Organization, From, To, Quantum, CPUSeconds, MemoryByteSeconds, DiskByteSeconds, Citations, Excluded}` for one source and one organisation over a period of whole billing-zone days (the 10b `wholeDays` rule and `period_not_whole_days`). Amounts are exact integer decimal strings: vCPU-seconds and byte-seconds. `Quantum` is the active profile's quantum, recorded on the statement.
- **Lines.** Three: vCPU-hours, memory GiB-hours and disk GiB-hours (section 2 "Billing units"). Hours are seconds / 3,600 and GiB is 2^30 bytes.
- **Source of truth (step 11 C4).** Only the frozen `Configuration.Entries` of approved, current aggregates of VM days. A day is citable only when its `DayView` has an empty standing, a `Configuration.Result` of `complete`, and its frozen profile version has `cpu_basis` and `memory_basis` `allocated`. The energy and used results of the day play no part. A sealed statement keeps the integrals it cited. Reads and replay compare them with the frozen `Aggregate.Result`, which is never evicted, and never recompute raw facts.
- **Who is in a statement.** Candidate VMs are those with a span whose key has a live mapping to the organisation that overlaps the period. A candidate VM-day is checked for each such key. A key is citable for a day only when the live mappings of the key cover the whole day with exactly that organisation.
- **Citations.** One citation is a maximal run of consecutive citable billing-zone days of one VM and key: `QuantityCitation{VM, Key, From, To, CPUSeconds, MemoryByteSeconds, DiskByteSeconds}`, holding the exact sums of the key's frozen entries over those days. Citations are ordered by VM, key and `From`.
- **Exclusions.** `QuantityExclusion{VM, Key, From, To, Reasons}` lists runs of candidate VM-days with the same reasons. Reasons:
  - `quantity_unavailable`: a temporary standing (`collection_running`, `dependency_unavailable`).
  - `aggregate_unapproved`: no approved aggregate on exactly those edges. This is a catch-up signal and never blocks a seal (10b R4).
  - The standing (`superseded_pending`, `raw_evicted`), or `aggregate_overlap`.
  - The frozen configuration's reasons when it is not `complete`.
  - `quantity_basis_unsupported`, `organisation_unmapped` or `organisation_split_in_day` for the key.
  - `zone_change_straddled` for the straddled hours of a zone change.
- **Never in a statement.** The `None` entry (an empty key) is never cited or listed. Days of VMs whose keys map to other organisations are never listed, so the statement names only the organisation's own VMs (10b R3).
- **Totals.** `CPUSeconds`, `MemoryByteSeconds` and `DiskByteSeconds` are the exact sums of the citations. A statement of exclusions only seals with zero totals.

## 11.3 Rounding and remainder (R1 for quantities, D)

- **Per line.** `steps = floor(amount × 10^6 / divisor)` and `remainder = amount × 10^6 − steps × divisor`. The quantity is `steps` / 10^6 with trailing zeros trimmed. The divisor is 3,600 for vCPU and 3,865,470,566,400 (2^30 × 3,600) for memory and disk. The remainder is in millionths of a vCPU-second or byte-second.
- **Literal values (computed for this design).**

  | Amount | Quantity | Remainder |
  | --- | --- | --- |
  | 4 vCPU × 86,400 s = 345,600 vCPU-s | 96 vCPU-hours | 0 |
  | 1 vCPU-s | 0.000277 vCPU-hours | 2,800 |
  | 10^9 B × 3,600 s | 0.931322 GiB-hours | 2,221,159,219,200 |
  | 4,194,304 KiB × 300 s = 1,288,490,188,800 byte-s | 0.333333 GiB-hours | 1,288,490,188,800 |
  | 8 GiB × 86,400 s | 192 GiB-hours | 0 |

- **Not carried.** The remainder is recorded on the sealed statement and shown on each line. It is not carried into the next statement. A line is never above its exact value, and at most one quantum per line (0.0036 vCPU-s, or about 3.87 MB-s) is not billed.
- **Quantum.** The quantum is the vmhistory profile's `0.000001` with `floor`, recorded per statement. It is not read from a rating profile: no rating consumer of vm lines exists, and a rating policy's quantum rounds money, not quantities (11.1). A consumer whose decimal profile has fewer than six input decimals refuses the line (`ErrInputBound`) and never rounds it again. A future consumer must state its input scale before it is wired.

## 11.4 Claims and use protection (D)

- **Claim index.** Each source has a `quantityClaims` index keyed by VM. Each entry is `{From, To, Aggregate, Key, Statement}` for one cited VM-day. It is built at seal and rebuilt by replay from the statements and the aggregates current at that point of the journal.
- **Claim rule.** A citable VM-day (VM, edges, key K, aggregate A) is refused `quantity_claimed` at seal when a claim entry of the VM overlaps the day and either its aggregate is not A, or its key is K. So:
  - A VM, dimension and second is in at most one sealed statement, whatever the organisation (section 2).
  - Two organisations may each seal their own keys of one VM-day of the same aggregate revision, because keys hold disjoint seconds.
  - After a later revision of a claimed day, no key of that day can be cited again until the step 13 corrections.
  - A remapped key cannot be billed to a second organisation.
- **All three dimensions together.** A citation claims vCPU, memory and disk of its VM-day and key together. A day whose configuration is not `complete` is excluded for all three, so no dimension is billed alone.
- **Energy claims.** The index is separate from the energy claims (`statement.go:292-321`) and from `energyuse`. Energy statements bill host energy shares and quantity statements bill allocated capacity, so a VM-day may be in one of each. Whether customers pay both is owner question 4.
- **Sealed-statement guards.**
  - Claims are never released in 12d, and no quantity statement is unsealed. Corrections and un-claiming are step 13 and two-person (12a condition).
  - Quantity claims do not make facts `fact_in_use`. A later change to a cited day turns its aggregate `superseded_pending` and leaves the sealed statement unchanged, so the gap is visible and no amount changes. This keeps the N4 meter-group re-declaration possible.
  - The statements read marks each citation whose cited aggregate is no longer current (`superseded`). It is computed at read time from aggregate states only.
- **Seal refused while temporary.** The seal is refused `quantity_unavailable` (temporary) while any candidate VM-day is `quantity_unavailable`, as energy seals are with `energy_unavailable`.

## 11.5 Seal, digest, ids, time and size (D)

- **Who seals.** One person with `record_vm_billing`, through the command `vmhistory.quantity_seal`. This is consistent with the energy seal (12a): the statement only records what two-person-approved aggregates and mappings already fix, and the stated digest binds it.
- **Digest.** The SHA-256 of the canonical JSON (`json.Marshal` of the Go value, as `vmDigest`) of the drafted `QuantityStatement`. The command recomputes the draft under the `s.domain` write lock and the vmhistory workspace lock. Another digest is refused `evidence_stale`. Then the module seals the identical draft.
- **Ids (10b R5).**
  - Statement and line ids share one namespace per workspace across sources and both kinds. Energy line ids are their statement ids. Quantity line ids are `<id>.vcpu`, `<id>.memory` and `<id>.disk`, so a quantity statement id is at most 120 bytes.
  - A seal of either kind is refused `ErrConflict` (`revision_conflict`) when its id or a line id equals an id or line id of any statement of the workspace.
  - Quantity replay rechecks this, because no older journal holds the new op. Energy replay keeps accepting older journals (as 12c).
- **Time bound.** The seal holds the server-wide `s.domain` write lock while it recomputes one standing per candidate VM-day.
  - New setting `vm_quantity_statement_vm_days`: default 15,500 (500 VMs × 31 days), range 31–200,000. Draft and seal count the candidate VM-days before any recomputation and refuse `ErrLimit` (`prerequisite_failed`) above it.
  - 12d-1 measures the seal at the default with reference spans, without and with the used series (`TestMeasuredQuantitySealTimeAtTheBound`). If the worst case passes 2 s on the development machine, the default is lowered until it does not, and the measured value is recorded here.
  - The same pattern closes R3's second half for energy statements. New setting `vm_energy_statement_host_days`: default 155 (about 5 hosts × 31 days), range 1–20,000; 1,550 was planned and lowered after the 12d-2 measurement against the same 2 s target (see "Step 12d-2 implementation notes").
- **Size.**
  - A citation run with 36-byte identifiers is about 240 B and an exclusion run about 170 B (assumptions, measured in 12d-1 by `TestMeasuredQuantityStatementBytes`).
  - A statement is one journal record. Above `RecordBound` it is refused `ErrLimit` before append, and the operator seals a shorter period. That allows about 2,100 runs: a reference month of 500 VMs with one run each is about 120 KB, and the worst case, every other day excluded, is reached at about 70 VMs × 31 days.
  - Multi-record statements are not built.

## 11.6 Eviction (step 11 C1, D)

- **What counts as claimed.** A VM-day counts as claimed for C1 only when every keyed entry of the cited aggregate revision is claimed by a sealed quantity statement. A day with a `None` entry, or with any unclaimed key, is never claimed in full and is kept. That keeps more; it writes nothing off.
- **Keep rule in the module.** 12d-3 adds the C1 rule to `evictable`, so that a future wiring cannot forget it: a VM day is evictable only when it is claimed in full. All step 11 rules still apply, including the keep of every day that touches an attribution record.
- **Effect.** A sealed quantity statement allows eviction only for a VM whose hosts have no attribution record over that day. The statement, its claims and its replay stay unchanged after eviction, because they read the frozen aggregate (C4). Host days are never claimed in full by quantity statements, and they stay kept by the record rule.
- **Not wired.** `Evict` stays unwired until owner decision D06, a retention rule for records and claims, C3 and the C6 origin check (11.10).

## 11.7 Module API, commands, reads, rights and settings (D)

- **Module (`modules/vmhistory/qstatement.go`).**
  - Functions: `DraftQuantityStatement(workspace, source, organization, from, to)`, `SealQuantityStatement(workspace, source, id, stated, actor)`, `QuantityStatements(workspace, source)` and `QuantityStatementSuperseded(workspace, source, id)`.
  - Types: `QuantityStatement`, `QuantityCitation`, `QuantityExclusion` and `QuantityStatementView`.
  - Codes: `ErrQuantityUnavailable` and `ErrQuantityBasisUnsupported`.
  - Draft and seal ask the `Organisations` port for the organisation under the workspace lock (lock order: vmhistory, then organisations). `not_found` gives `ErrNotFound`, and `dependency_unavailable` or an unwired port gives `ErrUnavailable`.
- **Seal refusal order.**
  1. `ErrInvalid`.
  2. `ErrJournal`.
  3. `ErrNotFound`: the source.
  4. An identical repeat returns the sealed view; any other use of the id in the source gives `ErrConflict`.
  5. `ErrConflict`: the id or a line id is held in the workspace.
  6. `ErrLimit` or `period_not_whole_days`.
  7. `ErrLimit`: candidate VM-days.
  8. The `Organisations` answer.
  9. `quantity_basis_unsupported`: the active profile has a `used` basis.
  10. The draft, then `quantity_unavailable`.
  11. `ErrStale`: the draft differs in any byte.
  12. `quantity_claimed`.
  13. `ErrLimit`: above `RecordBound`.
  14. `capacity_exhausted` before append.
- **Command.** `vmhistory.quantity_seal`:
  - Target `vm-source:<source>`; right `record_vm_billing`; mutating with rationale, step-up and trust-hold rows. The catalogue grows from 326 to 327 mutating commands.
  - Fields: `statement`, `organization`, `from`, `to` and `digest`.
  - Success fields: `state` `sealed`, `statement`, `organization`, `cpu_seconds`, `memory_byte_seconds`, `disk_byte_seconds`, `citations`, `exclusions` and `digest`.
- **Error mapping.**
  - `quantity_unavailable` and `ErrUnavailable` answer `dependency_unavailable` (503, retry).
  - `quantity_claimed`, `quantity_basis_unsupported`, `ErrNotFound` and `ErrStale` answer `invalid_stage`.
  - `ErrLimit` and `capacity_exhausted` answer `prerequisite_failed`.
  - `ErrConflict` answers `revision_conflict`.
- **Reads.** Each has an `x-reads` entry and the 12b read refusal order.
  - `GET /api/v1/vmhistory/sources/{source}/quantity-statements?organization&after&limit` lists sealed statements. Each row has its three lines (`sku`, `class` `other`, `quantity`, `unit`, `remainder`, `id`), the `superseded` mark per citation and its digest. Nothing is withheld, because exclusions name only the organisation's VMs.
  - `GET /api/v1/vmhistory/sources/{source}/quantity-statements/draft?organization&from&to` returns the draft, its lines and its digest.
  - `GET /api/v1/vmhistory/sources/{source}/statements/draft?organization&from&to` returns the energy draft and its digest. Today that digest cannot be obtained (11.1).
  - Outside the installation workspace `organization` is required (12c rule).
  - The drafts run under the `s.domain` read lock and the same bounds as the seals.
- **Rights.** No new right: sealing needs `record_vm_billing`, and reading needs either right of `VMHistoryRights()`.
- **Settings.** `vm_quantity_statement_vm_days` and `vm_energy_statement_host_days` (11.5), in the vm history group; 0 takes the default.
- **Capacity.**
  - New row `vmStatementBytesPerSourceYear`, under the reference assumption of 10 organisations each holding a share of every host:
    - Energy citations: 10 × 50 × 365 × 155 B = 28,287,500 B.
    - Quantity runs: 500 VMs × 12 months × 240 B = 1,440,000 B.
    - Envelopes: 2 kinds × 10 × 12 × 400 B = 96,000 B.
    - Total: about 29.8 MB.
  - It joins `vmJournalBytesPerSourceYear`, which becomes about 1,099,350,000 B, above the 1,024 MiB default (1,073,741,824 B).
  - The defaults rise to the next multiple of 32 MiB that holds one source-year after measurement: about 1,056 MiB for `vm_workspace_journal_mib` and 2,112 MiB for `vmhistory_journal_max_mib`, both within 4,096. Release notes say that an installation that set 1,024 MiB explicitly is refused at start.
  - Start-up memory gains the claim index, about 120 B per claimed VM-day (about 22 MB per reference source-year, measured in 12d-1).

## 11.8 Journal, replay and tenant boundaries (D)

- **Journal.** A new vmhistory op kind `quantity_statement`, with an `omitempty` `quantity` field holding the statement. Existing pins are unchanged; the new record is pinned in `TestQuantityStatementRecordsReplayAndArePinned`.
- **Replay** asks no port and no clock. It checks:
  - The shape: ids, organisation, ordered and non-overlapping runs per VM, exact sums, and `Quantum` `0.000001`.
  - That the id and line ids are free in the workspace.
  - That each run is tiled exactly by approved aggregates of the VM that are current at that point. Each aggregate has a `complete` configuration, an entry for the key with `NotStatedSeconds` 0, and a frozen profile version with both bases `allocated`.
  - That the integrals equal the sum of the frozen entries.
  - That the live mappings of the key at that point cover each day wholly with the organisation.
  - That no claim is violated. Then it stores the statement and its claims.
  - Like 10b R6, replay does not recheck standings, exclusions, whole days or the VM-days bound. It cannot over-bill, because the integrals and claims are checked.
- **Tenant boundaries.**
  - Workspace and actor come from the session. The source must belong to the session's workspace, and another workspace's source answers 403 on the command and 404 on reads.
  - The organisation is checked through the `Organisations` port scoped to the session's workspace, so another workspace's organisation is indistinguishable from a missing one.
  - Candidate VMs come only from the organisation's mappings in the source, so no statement or draft names another organisation's VM, key or host.
  - Claims and id uniqueness are per workspace and source. Double counting across sources or workspaces that bind one machine stays the 10a C5 owner residual.
- **Public contract added, for the 12d reviews.**
  - Journal op `quantity_statement`.
  - Go API: the module functions and types in 11.7.
  - Codes: `quantity_unavailable`, `aggregate_unapproved`, `organisation_split_in_day`, `quantity_basis_unsupported` (new) and `quantity_claimed` (wider meaning).
  - The command `vmhistory.quantity_seal` with its fields.
  - The three read routes.
  - SKUs `vm.vcpu_hour`, `vm.memory_gib_hour` and `vm.disk_gib_hour` with class `other`, line ids `<id>.vcpu`, `<id>.memory` and `<id>.disk`, and the remainder field.
  - The two settings.
  - The capacity read rows and the changed journal defaults.
  - The energy seal's new `ErrLimit` and its line-id uniqueness.

## 11.9 Steps

Each step is one branch and one PR of at most about 1,500 changed lines. Each keeps `go test -race ./...` green, keeps files under 1,500 lines and records its review in `docs/features/HYB-201/review.md`. The design review of this section comes first.

- **12d-1. Module quantity statements and claims (~1,400; financial, tenant and DBA review).**
  - Scope: `qstatement.go` (model, draft, seal, claim index, line-id namespace, `Organisations` check, VM-days bound), the replay and pin, and the quantity line arithmetic as a module function.
  - Example tests: the literal table in 11.3; the refusal order; a superseding revision of a claimed day not citable; two organisations sealing their own keys of one VM-day; a remapped key refused; a key split in a day excluded; a `None` entry never cited or listed; a `used` basis refused; a temporary standing refusing the seal; `aggregate_unapproved` excluded without blocking; an id or line id held by an energy statement of another source; `RecordBound` and VM-days `ErrLimit`; an organisation `not_found` and unavailable; another organisation's VMs never listed.
  - Properties (seeded `math/big` model, 200 seeds):
    - `steps × divisor + remainder = amount × 10^6` with `0 ≤ remainder < divisor`.
    - No VM, dimension and second in two sealed statements, over random sealing orders, organisations, mappings and revisions.
    - Statements over adjoining periods of usable days sum to the statement over their union.
    - Sealed integrals equal the frozen entries and are unchanged by later fact changes.
    - Replay equals the live state, claim index included.
  - Measured bytes, claim memory and seal time.
  - Hand mutants on each refusal and claim branch.
- **12d-2. Server command, reads, settings and capacity (~1,100; tenant, security, financial and public-contract review).**
  - Scope: `vmhistory.quantity_seal`; the three read routes and `x-reads`; `vmQuantityLines`; the two settings; the energy seal's host-days bound and line-id check; the capacity rows and raised defaults with the release note.
  - Tests:
    - Rights per seeded actor, step-up and trust-hold rows.
    - Another workspace's source 403 or 404, and another workspace's organisation refused like a missing one.
    - The draft digest from both draft reads equals the digest each seal accepts.
    - `limit` 0, 100, 101; the settings at their bounds and 0; the start check at the old and new defaults.
    - The catalogue count 327.
    - The 503 retry for `quantity_unavailable`.
    - The energy host-days bound measured.
- **12d-3. Eviction keep rule for quantity claims (~400; financial and DBA review).**
  - Scope: the C1 claimed-in-full rule in `evictable`.
  - Tests: a VM day with an unclaimed key or a `None` entry kept; a VM day claimed in full and without records evicted, with its statement, claims and replay unchanged; `TestVMHistoryEvictionHasNoServerCaller` still passing.
  - Property: extend `evict_property_test.go` so that no evicted VM day lacks a full claim.

## 11.10 Root decisions and items outside this design

**Root decision (2026-12-03), changeable.**

1. **Source of truth.** Quantities come only from frozen, usable, approved aggregates. No raw fallback and no estimate, because a frozen, two-person-approved day is the only billable record (step 11 C4).
2. **Allocated only.** A `used` basis is refused, not approximated. Section 2 forbids billing both bases, and the used series are off by default.
3. **Whole VM-day or nothing.** An incomplete configuration excludes all three dimensions. A partial day would bill seconds that a reviewer did not see complete.
4. **Day-wide mapping.** A key split across organisations or partly unmapped within a day is excluded. The frozen entry has no per-second split, and splitting it would invent one. `None` seconds are never billed.
5. **Floor, recorded remainder, no carry.** A line is never above its exact value, and the remainder stays on the statement instead of moving silently into another period.
6. **Quantum from the vmhistory profile.** A consumer with fewer decimals refuses the line instead of rounding it again, because no rating consumer exists to read a quantum from.
7. **Organisation-independent claims by VM-day, key and aggregate revision.** Claims are never released before step 13, so a revision or a remapping can never bill a second twice.
8. **No `fact_in_use` from quantity claims.** Changes stay possible and show as `superseded_pending`, and sealed amounts never change.
9. **One-person, digest-bound seal under `record_vm_billing`**, consistent with the energy seal.
10. **One id and line-id namespace per workspace**, so rating line ids never collide.
11. **Temporary standings refuse the seal; unapproved days are excluded and shown.** Billing is delayed rather than wrong.
12. **Exclusions only for the organisation's VMs**, so nothing is withheld and the digest is always shown.
13. **Bounds.** A VM-days bound and a host-days bound measured against 2 s under `s.domain`, and a single record within `RecordBound`. The server-wide lock must not stall other commands unboundedly.
14. **Statement rows in the capacity formula, with defaults raised after measurement.** The start check must stay truthful.
15. **The C1 keep rule in the module before any wiring**, so that eviction never writes off unbilled days.
16. **No separate quantity-charge switch.** Each seal is an explicit right-gated act, and no production consumer or rate exists (owner question 3).

**Owner questions (continuing section 7).**

7. Carry floored-away quantity remainders into the next statement, or keep them recorded and unbilled (root default: unbilled, at most one quantum per line)?
8. Should seconds of VMs without an organisation key (`None`) ever be billed, and to whom (root default: never)?
9. Bill organisation changes within a day by seconds? That needs a new aggregate content with per-second keys and a new two-person approval (root default: exclude the day).
10. Does allocated disk mean provisioned capacity, including thin-provisioned space, or committed space? `Span.Disk` semantics from a real vCenter are **U**.
11. Can one VM be charged both vCPU-hours and a share of host energy (refines question 4)?

**12d items not in this design, with their blockers.**

- **`vmhistory.collect` and the checkpoints read's `resume_not_permitted` days and refused windows.** Blocked by the step 6b conditions before any queue path: events produce no facts, the window settings are constants, skipped-sample counts are not durable, and fetch-history targets are not refused in `connectors.collection_*`.
- **`Evict` wiring.** Blocked by owner decision D06 (retention), by a retention rule for attribution records and claims, by step 11 C3 (no `s.domain` across `Evict`, a bounded `plan`) and by the C6 origin check that replaces the `vmday-` prefix keep.
- **Batch aggregate propose and approve (step 8 N4).** It changes a two-person approval flow, so it needs its own design and an independent permission and public-contract review. Until then each asset-day is one command, which limits how fast days become citable.
- **Bulk-revocation audit window (12c review).** Writing the job before the vm closes, or journaling the sweep with the job, is an identity and decision-ledger change outside quantity statements.
- **Corrections of sealed statements and un-claiming (step 13), and cross-source double counting (10a C5).** They wait for step 13 and an owner decision.

## Step 12d design review

Financial, tenant, DBA and public-contract design review of section 11 (ce72c823): PASS WITH CONDITIONS, with no blockers. The claim model prevents double billing across organisations, aggregate revisions and the three dimensions, because the keys of one aggregate hold disjoint seconds. The section 11.3 arithmetic was recomputed independently. Floor without carry is accepted as the conservative default, since the loss is at most one quantum per line per statement and is recorded. The one-person digest-bound seal matches energy. Refusing at start an explicit configuration below the raised capacity defaults matches the truthful-start principle.

**Conditions for 12d-1.**

1. State the precondition that the keys of one aggregate hold disjoint seconds because a VM's live spans do not overlap, with a test that fails if spans could overlap in a cited aggregate.
2. The no-double-billing property interleaves remappings to another organisation and superseding revisions, in random order, with seals of both organisations.
3. "Adjoining periods sum to their union" compares exact integrals, not floored line quantities.
4. Replay checks `NotStatedSeconds == 0` for all three dimensions of the cited key and the frozen profile's bases, with a forged-op test for each.
5. Measure seal time and size. If the 2 s bound needs a lower `vm_quantity_statement_vm_days` default, record the measured value in section 11.

**Conditions for 12d-2.**

1. Both draft reads return the digest each seal accepts, which also makes the energy seal usable.
2. A guard test fails if any non-test server file calls `vmStatementLine` or `vmQuantityLines`, kept until owner questions 3, 4 and 11 are answered. The disk line stays out of any consumer until owner question 10 is answered.
3. A start refused because of the new defaults names `vm_workspace_journal_mib` and `vmhistory_journal_max_mib` and their minimums, and the release notes say so.
4. No countable or real profile may exist until 10a C5 (deduplication across sources and workspaces) is decided, because quantity statements raise the per-VM double-billing risk.
5. All three reads keep requiring `organization` outside the installation workspace, and keep the 404 for another workspace's source.

**Conditions for 12d-3.** A `None` entry or an unclaimed key keeps the day, and the property checks both the claims and the step 11 record rule. `Evict` stays unwired until D06 and step 11 C3 and C6.

## Step 12d-1 review carry-forwards

Financial, tenant and DBA review of step 12d-1 (5dd4d45b, plus the follow-up tests): APPROVE WITH CONDITIONS.

**What the review confirmed.**

- **Double billing.** The claim rule matches the design. The disjoint-seconds precondition is enforced at citation time, not only tested.
- **Replay.** Replay rechecks every billed amount and claim, without asking any port or clock.
- **Rounding and scoping.** The floor arithmetic matches an independent oracle, and ids and organisations are scoped to the workspace.
- **Measurement.** At 15,500 VM-days the seal took 0.23–0.75 s, so the default stays.

**Deviations accepted.**

- A mismatched draft is refused `facts_changed`.
- A new code, `seconds_not_disjoint`, refuses keys that do not hold disjoint seconds.

**Applied before merge.**

- A test reaches the `RecordBound` refusal and shows that nothing is appended.
- A test shows that zone-change straddled hours are excluded and never cited or claimed.

**Conditions for 12d-2.**

1. The energy seal refuses an id equal to a quantity statement id or one of its line ids, before `vmhistory.quantity_seal` is wired.
2. The `vm_quantity_statement_vm_days` setting (31–200,000, 0 for the default).
3. Capacity rows and raised defaults, with a start error that names the setting and its minimum.
4. Error mapping:
   - `facts_changed`, `seconds_not_disjoint` and `quantity_basis_unsupported` → `invalid_stage`;
   - `quantity_unavailable` → 503 with retry.
5. A `capacity_exhausted` test for quantity seals.
6. The guard test against server calls to `QuantityLines` or `vmStatementLine` until owner questions 3, 4, 10 and 11 are answered, and a measurement of claim-index memory.
7. Both draft reads return the digest each seal accepts.

**Conditions for 12d-3.** The "claimed in full" rule reads the claim index: every keyed entry of the cited aggregate revision is claimed, and any day with a `None` entry is kept. The eviction property is extended as designed.

## Step 12d-2 implementation notes

Written on branch `feat/HYB-201-step12d2` from main `70199c33`. Facts are measured on the development machine; each deviation fails toward not billing and changes no amount.

**What is wired.**

- **Command.** `vmhistory.quantity_seal` (target `vm-source:<source>`, right `record_vm_billing`, rationale, step-up, trust-hold row `refuse`). The server recomputes the draft under the `s.domain` write lock, compares its digest (`evidence_stale`) and passes the identical draft to `SealQuantityStatement`. The mutating catalogue grows by one (334 to 335 on main at `70199c33`, which already carries other tickets' commands).
- **Reads.** `quantity-statements` (page, `organization` required outside the installation workspace, a `superseded` mark per citation, three display lines with ids, and the digest), `quantity-statements/draft` and `statements/draft` (`organization`, `from` and `to` required; the draft, its lines and the digest the seal accepts). Another workspace's source or organisation answers 404 exactly as a missing one; on the command, another workspace's source answers 403 and an organisation the workspace does not know answers `invalid_stage`, identical to an unknown one.
- **Energy seal.** An id equal to a quantity statement id or one of its line ids is refused `revision_conflict` before `vmhistory.quantity_seal` exists (12d-1 condition 1). Energy replay is unchanged.
- **Settings.** `vm_quantity_statement_vm_days` (15,500; 31–200,000) and `vm_energy_statement_host_days` (155; 1–20,000), each 0 for its default. At their defaults the server passes 0 to `vmhistory.Limits`, so the recorded settings record of a default installation keeps its bytes.
- **Capacity.** `vmStatementBytesPerSourceYear` = 29,823,500 B (section 11.7), so `vmJournalBytesPerSourceYear` = 1,099,349,750 B and one source-year needs at least 1,049 MiB. Defaults: `vm_workspace_journal_mib` 1,056 and `vmhistory_journal_max_mib` 2,112. The capacity read adds the statement bytes, the claim-index memory per source-year and both bounds.
- **Guards.** No non-test server file calls `vmStatementLine` or `vmQuantityLines`; `vmhistory.QuantityLines` is called only by `vmQuantityLines` and by the read rows, which build no `rating.Line`. `vmQuantityLines` leaves the disk line out (owner question 10). No server file states connector `Profiles` or `AllowVerified` other than false (12d design condition 4).

**Deviations.**

- **Energy host-days default 155, not 1,550.** `TestMeasuredEnergyDraftTimeAtTheHostDaysBound` (with `VMHISTORY_MEASURE=1`, 10 placed VMs per host, readings every 300 s, approved aggregates, no records): one energy draft took 5.05 s at 1,550 host-days, 1.35–1.56 s at 279 and 0.56–0.62 s at 155. The seal command drafts twice under `s.domain` (the read-side draft for the digest and the module's own), so 155 keeps it near 1.2 s. An installation seals shorter periods or fewer hosts per statement; the setting raises it.
- **Quantity seal time at the server.** The command also drafts twice: 0.23 s draft and 0.23 s seal at 15,500 VM-days (`TestMeasuredQuantitySealTimeAtTheBound`), about 0.5 s together. The default stays.
- **Claim-index memory.** `TestMeasuredQuantityClaimIndexMemory` measures 178 B per claimed VM-day including slice capacity, against 120 B assumed; the capacity row uses 180 B, about 32.9 MB per reference source-year.
- **Energy draft read is not filtered by R3.** The digest the seal accepts binds every exclusion, so the read shows the whole draft. It is an operator read before sealing for any workspace's holders of the two vm history rights, and in that workspace it shows every exclusion, including other organisations' host identifiers; the sealed-statement read filter does not protect against this audience. No customer reader exists. Before any customer or organisation-scoped role receives vm history rights, the read must be restricted to the installation workspace or filtered with its own digest.
- **Error mapping.** `seconds_not_disjoint` is only an exclusion reason, never a seal error. `facts_changed`, `quantity_basis_unsupported`, `quantity_claimed` and an unknown organisation answer `invalid_stage`; `quantity_unavailable` and an unavailable organisations check answer `dependency_unavailable` (503, retry); `ErrLimit` and `capacity_exhausted` answer `prerequisite_failed`; on reads `ErrLimit` answers `invalid_request` as in 12b.
- **Capacity refusal tested in the module.** The server cannot start below a journal that holds one source-year, so `capacity_exhausted` for a quantity seal is shown in `TestAQuantitySealPastTheJournalBudgetIsRefusedBeforeAppend` (nothing appended, nothing kept) and the server mapping in `TestATemporaryStandingRefusesTheQuantitySealWithARetry`.

**Release notes.** An installation that set `vm_workspace_journal_mib` 1,024 or `vmhistory_journal_max_mib` 2,048 explicitly is refused at start. The error names both settings, the current values and the minimums, for example `vm_workspace_journal_mib 1024 MiB must be at least 1049 MiB … vmhistory_journal_max_mib 2048 MiB at least vm_workspaces 2 × 1049 MiB = 2098 MiB`. Raise both, or remove the explicit values to take 1,056 and 2,112 MiB.

## Step 12d-2 review outcome

- Independent tenant, security, financial and public-contract review of ef6d5792: APPROVE WITH CONDITIONS. Digest check and seal run under one `s.domain` lock and the module redrafts under its registry lock; tenant confinement, exact quantities, error mapping and the raised journal defaults (default installations upgrade by a new settings record; only explicit 1,024/2,048 MiB values are refused) pass.
- Accepted decisions: energy host-days default 155; unfiltered energy draft read for vm history rights holders while no customer reader exists; 12d-1 condition 6 is met in substance rather than literally, because display rows in `vmQuantityRows` read `QuantityLines` but build no `rating.Line`, and no server code calls `vmStatementLine` or `vmQuantityLines`.
- An idempotent retry by the same actor after the facts change answers `evidence_stale` instead of the sealed view, because the server redrafts first. This fails safe and is kept.
- Conditions for 12d-3 and later: the 12d-3 keep rule (a `None` entry or unclaimed key keeps the day) with the property over claims and the step 11 record rule; `Evict` stays unwired until D06 and step 11 C3 and C6; restrict or filter the energy draft read before any customer or organisation-scoped role receives vm history rights; keep the guard tests until owner questions 3, 4, 10 and 11 are answered; keep connector `Profiles` and `AllowVerified` false until 10a C5 is decided.

## Step 12d-3 implementation notes

Written on branch `feat/HYB-201-step12d3` from main `dcaaf85f`.

- **Rule (`modules/vmhistory/evict.go`).** After every step 11 rule, `evictable` admits a day only when `claimedInFull` holds: the day belongs to a VM, its approved aggregate's frozen configuration has no `None` entry and at least one keyed entry, and every keyed entry has a quantity claim for that VM, key, aggregate revision and day. Host days are therefore never evicted: no statement claims an unrecorded host day, and a recorded host day stays kept by the step 11 record rule. Replay of an eviction record runs the same `evictable`, with the claim index rebuilt from the journal up to that record.
- **Test seam (deviation).** The step 11 eviction tests exercise removal, tombstones and replay on host days, which the rule now keeps. They run with the unexported package variable `evictUnclaimed` set by `stepElevenOnly(t)` and restored by cleanup. No non-test file assigns it (`TestOnlyTestsMayRelaxTheClaimRule`), and its zero value keeps the rule. The property `TestEvictingNeverChangesARetainedPeriodAndReplaysEqually` runs half of its 30 seeded cases (seed 20261203) under the rule. Those cases add a random quantity seal and a VM whose day splits between a mapped and an unmapped key, and assert that each evicted day is a VM day fully claimed by sealed statements (checked through the public reads), and that no evicted VM day lies on a recorded host day.
- **Not wired.** `Evict` still has no server caller (`TestVMHistoryEvictionHasNoServerCaller`) until D06 and step 11 C3 and C6. No server file changed.

## Step 12d-3 review outcome

- Financial and DBA review of the 12d-3 change: APPROVE WITH CONDITIONS. The corrections below are amended into the step's single commit.
- **Applied.** Forged-replay tests: an eviction record of a VM day missing one key's claim, and one of a day with a `None` entry, are refused on replay. Both journals replay when the claim rule is relaxed, which shows the claim rule is the reason. The property adds 20 cases that seal every key and requires at least 40 claimed VM days evicted; the run evicts 59 and keeps the safety assertions.
- **Equivalent mutants kept as defence in depth.** Dropping the VM-kind check or the day-edge check leaves the tests green: host configurations hold only a `None` entry, and a claim is bound to an aggregate whose day fixes the edges.
- **Test seam accepted.** `evictUnclaimed` is accepted. The guard catches direct assignments only, not writes through a pointer or in `init`; a `Registry` option would be cleaner.
- **Conditions for step 13.** An evicted day is corrected only from its frozen aggregate, never recomputed from raw facts. Un-claiming must not make an evicted day look unevicted. `Evict` keeps no server caller until D06 and step 11 C3 and C6.

## Step 13a review outcome

- Public-contract and tenant review of the 13a server reads: APPROVE WITH CONDITIONS. The corrections below are amended into the step's single commit.
- **Applied.** `billing_zone_next` names the first approved later zone change, not the last; a test approves two later changes. The `rights` boolean for `approve_vm_history_changes` is false outside the installation workspace, matching the entitlement the approval commands apply; `record_vm_billing` has no such condition. The x-reads entry calls `rights` a display hint: step-up and trust hold are not reflected and the command still rechecks. The proposals read leaves out proposal kinds that no vm history command family decides (span and placement); no fixture can create them through a command, so that filter has no test.
- **Skipped.** A `reason` on `dependency_unavailable` refusals (coverage_unavailable, use_pending, aggregate_not_due, quantity_unavailable, energy_unavailable) is not added. `commands.Failure` carries only a code and field names, and refusals pass through the shared commands registry, its stored replay results and the error envelope of every command. A reason needs its own shared-contract design and review.
