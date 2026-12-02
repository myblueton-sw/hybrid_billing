---
type: Design
title: HawkEye adapter, authenticated connection, single-use power cost claims, persistence and screens for W-10
description: Records what of W-10 exists after HB-194 and the HYB-185 and HYB-193 build-out, and designs guards, per-workspace locks and a provisional HawkEye profile, the remaining RT-01 fields, a journal, a read-only synthetic HawkEye, per-statement collection with verified pagination, a neutral single-use claim ledger, two-person voids and a mistaken-supersession exit, a reconcile power part, a result-return queue, the reception-limit exit, commands and a screen as twelve mergeable steps with conservative provisional defaults; revised after design review round 1.
status: draft
ticket: HYB-195
updated: 2026-12-03
---

# 1. Facts

Read on 2026-12-03 in `/private/tmp/hyb195` (branch `feat/HYB-195-design`, main `d235c730`). Marks: **F** fact read in code or records, **A** assumption, **D** decision proposed here, **P** provisional default under the owner's 2026-11-29 direction (`docs/handoff/2026-12-02-build-out-handoff.md` section 1), recorded for the provisional-decisions register HYB-453.

- **Planning (F).**
  - W-10 is HB-10 "HawkEye integration": accept eligible GPU power allocation and immutable statements; selling is this platform's; mock, incomplete or unmeasurable evidence cannot finalize billing (`docs/planning/v1.16/planning-reconciliation.json:280-303`).
  - Detail ids AR-02, AR-10, RT-01. Acceptance COM01, DC01, SIM06, AUD-AR-02, AUD-AR-10 and AUD-RT-01 are all NOT_RUN (`remediation-trace.json:559-578`). Remaining evidence: "actual version, supersession identity, full export and authentication contract evidence" (`planning-reconciliation.json:298`).
  - AR-02 is mutual authentication and push; RT-01 is envelope, correction and approved-result return; AR-10 is independent DC products and SLA approval (`domain-contracts.md:101-102`).
  - `docs/planning/v1.16/detailed-requirements.md`, cited by HYB-185 (`docs/features/HYB-185/design.md:12`), is absent from this tree and from the local checkout. The clause texts used here are the summaries in `docs/features/HB-194/plan.md:14-19` and `docs/features/HB-198/plan.md:19`. Any clause they omit is **unknown, not covered** (N11).
- **HB-194 records (F).** Deferred: `docs/features/HB-194/plan.md:119-121`. Undecided, assumed and non-conservative choices: `plan.md:94-102`, `verification.md:223-229`. "The same cost is not reflected twice" is not met (`verification.md:14`).

## `modules/hawkeye` (HB-194, no caller)

- **API (F).**
  - `NewRegistry(limits, requiredCoverage, profile, clock)` (`registry.go:65`).
  - Writes: `Open`, `Post`, `Close`, `Void` (`:154`, `:229`, `:270`, `:302`).
  - Reads: `Eligibility`, `Counting`, `Reception`, `Lines`, `Receptions` (`read.go:66-178`).
- **Header (F).** `Spec` (`types.go:61-81`) states workspace, source, statement, connection, period, revision, supersession, mock, status, tier, coverage, declared lines and totals, and `Declaration`. The caller states every field, the workspace included. The print leaves out connection and schema (`registry.go:133`).
- **Lines (F).** `Line{Team, Cost, Currency, Measured, Energy}` (`types.go:83-89`). Lines are keyed by team alone (`registry.go:251`, `:264`).
- **Verdict (F).** The reasons are ordered (`read.go:12-64`). Required coverage 0 switches the check off (`registry.go:66`), and a test asserts it (`run_test.go:218`).
- **Supersession (F).** It is permanent, and a void never clears it (`registry.go:189-218`, `:302-327`).
- **Counting (F).** It returns the first eligible reception of exactly that period, with a per-source `Sequence` that moves on every successful write to any reception of the source (`read.go:85-100`; `registry.go:225`, `:266`, `:298`, `:325`).
- **Concurrency and limits (F).** One mutex (`registry.go:55`). `Limits.Receptions` counts voided receptions, and nothing is ever removed (`registry.go:202`). There is no workspace limit and no journal.
- **Voids (F).** Any caller may void, with any of four reasons (`types.go:99-110`).

## Neighbours

- **Connectors (HYB-185, F).**
  - A provider-mode binding needs an approved trust connection. One connection or trust connection serves one provider (`second_provider`, `modules/connectors/bindings.go:145-210`).
  - `hawkeye-planning` has revision rule `undecided`, so a real binding is refused (`profiles.go:84`, `bindings.go:162-163`).
  - The server registers only the `sourcesim` simulator (`apps/api/server/connectorsettings.go:65`).
  - Collection ledger and `Effective` (`journal.go:132-197`, `registry.go:674`). A same-revision collection with an identical digest stands `Duplicate` (`registry.go:704-705`). Synthetic collections are never countable (`overlap.go:86-100`).
  - `Attribution(member)` gives the parent, the member period and the parts (`overlap.go:13-20`, `:102`).
  - The source push takes workspace and connection from `Admitted` (HYB-185 step 7, `apps/api/server/sourcepush.go`).
- **Reconcile (HYB-193, F).**
  - `internal_cost` runs carry a caller-stated cost (`modules/reconcile/registry.go:127-137`). Their readiness is always `cost_pool_unavailable` (`read.go:49-50`).
  - Production refuses every basis but `provider_document` (`listing.go:17`; `apps/api/server/reconcilejournal.go:52`).
  - Single-use precedent: `pools.go:13-18`. Readiness is rechecked before every link (`reconcilelink.go:126-141`).
  - Step 10 retention lessons F1–F5: `docs/features/HYB-193/design.md:737-754`.
- **Cost pool (HB-198, F).** A power component carries `Power{Grade, Source, PUE, From, To}` (`modules/costpool/types.go:109-125`). There is no server caller. HB-198 leaves single use of a version undecided (`docs/features/HB-198/verification.md:336`).
- **DC components (HB-219, F).** Fixed kinds with inclusions, usage meters and SLA credits (`modules/components/types.go:20-64`). There is no server caller.
- **Envelope locks (F).** `sourceenvelope.Apply` is always blocked (`modules/sourceenvelope/types.go:58-64`). This is an open owner decision (handoff section 5).
- **Commands (F).** Every command runs under `s.domain.Lock()` (`apps/api/server/commands.go:224-225`, HYB-193 11.1).

# 2. Decision

## Ownership and ports (D)

- `modules/hawkeye` owns receptions, the verdict, the profile, voids, supersession revokes, the return queue and its journal.
- New `modules/hawkeyesim` is the synthetic HawkEye: in-process, with embedded fixtures.
- `modules/connectors` owns binding, trust and the collection ledger. It adds the profile `hawkeyesim-v1` (provider `synthetic-hawkeye`, mode synthetic); `hawkeye-planning` stays `undecided`.
- **New neutral `modules/powerclaims` owns single use (B1).** It imports neither hawkeye nor reconcile nor costpool.
- `modules/reconcile` gains a `power` part that consumes claims.
- Ports, all composed by the server:
  - `hawkeye.Reader`: the adapter, read-only;
  - `hawkeye.Returner`: delivery of results (B3);
  - `hawkeye.Uses`: whether a statement or reception holds an active claim;
  - `powerclaims.Source`: what counts now, answered by hawkeye and connectors;
  - `powerclaims.Bearers`: team attribution from connector bindings.

## Reading, provenance and AR-02 (D)

- **Read only.** `Reader` has exactly `Statements(ctx, target, cursor)` (headers with HawkEye's own count and totals) and `Lines(ctx, target, statement, cursor)`. A method-set test pins it (N8).
- **Declaration.** It is `source_header` only when count and totals come from `Statements`. Otherwise it is `derived`, which is never eligible.
- **Tenant.** Workspace, connection and source come only from the binding: `Source = connectors.EnvelopeSource(provider, account)`.
- **One source per connection.** In a workspace, one connection owns a source: the first binding that delivers a reception. Another connection is refused `source_bound_elsewhere` until that binding retires.
- **AR-02 (N11).** Pull is chosen. The HYB-185 push endpoint refuses any binding whose provider is `hawkeye` or `synthetic-hawkeye`.
- **What stays uncovered.** AUD-AR-02 is **not covered**: real mutual authentication is unreachable while `hawkeye-planning` is `undecided`. The RT-01 clause coverage is unknown without `detailed-requirements.md`.
- **Cross-workspace double use (N4).** A precondition for any real profile is that a real HawkEye source and account is bound in at most one workspace in the installation, checked by connectors. Synthetic sources may repeat across workspaces because they are never countable.

## Collection per statement (B2, D)

- **Subject.** One connectors subject per statement: `ScopeID` = statement id, period = statement period, kind `provider_original`.
- **Recorded collection.** The reception records the collection that delivered it in `Collection`. `Collection` is **not** in the print, so a re-collection with identical content is a repeat of the same reception.
- **Use check.** At claim time, `Effective(subject)` must name the recorded collection, or a `Duplicate` of it with the same digest, and that collection must be countable. Otherwise the claim is refused with `collection_not_effective` or `collection_not_countable`.
- **Re-collection (C3).**
  - The collection revision equals the statement revision.
  - Page checksums are canonical over line content, with a fixed page size, so an identical re-collection stands `Duplicate` and leaves receptions and claims valid.
  - A higher-revision collection stands `Newer`. It becomes effective only through `Adopt`, which the collector never calls.
  - `collection_not_effective` and a same-revision `Conflicting` collection are **temporary** (`claim_unavailable`).
  - **Recorded availability limit:** if HawkEye changes page boundaries, an identical statement no longer stands `Duplicate`. Its claims then stay unavailable until an operator adopts or retires a collection.
- **No collection.** A reception without a `Collection` (HB-194 test receptions) is refused at use with `collection_missing`.

## Single-use claims (B1, N1, N2, N5, N6, D)

- **Claim.** A claim holds: workspace, source, team, the period of the reception, reception, statement, source sequence, collection, currency, the exact cost sum and energy of the team's lines, and **exactly one consumer** `{kind, id}`. The kind is `reconcile_power_part` now, and `costpool_power_component` from HYB-199. Its state is `active` or `released`.
- **Invariant.** In a workspace, no two active claims share a source and team with overlapping periods (`claimed_twice`). The invariant spans consumers and supersession, so a team's power cost for an instant enters at most one run or pool.
- **At claim (N1).**
  - Under the server's `s.domain` write lock, `Source.Counting` must return the stated reception, and that reception must be closed. Closed content is immutable.
  - The source `Sequence` is recorded for audit only. It moves on unrelated writes to the source, so it is not compared.
  - Every write that can change `Counting` takes the same lock: collector writes to hawkeye, voids and revokes. So no change can slip between the read and the claim.
- **Attribution (B1).** `Bearers` must find the team as a member scope of the binding over the whole period (connectors `Members`/`Attribution`), and one bearer for it in the workspace's own capture bindings. Otherwise `team_unattributed`, `bearer_unbound` or `bearer_ambiguous`. The consumer's customer or pool target must equal that bearer (`bearer_mismatch`).
- **Lines (N5).** The line key becomes `(Team, Resource, Meter)`, and `SourceEvent` is unique in a reception. A claim covers every line of the team in one currency. A team with lines in more than one currency for one period is refused (`currency_mixed`, C4). Any unmeasured line of the team refuses the claim (`line_unmeasured`).
- **Amounts (N6).** The claim amount is parsed under the consumer's decimal profile (reconcile's, or costpool's). A value it cannot hold exactly is refused with `amount_outside_profile`; it is never rounded.
- **Recheck at use.** Recheck happens at readiness, at every billing link and at seal: `Counting` must still return the recorded reception, and the collection must still be effective. The two outcomes (N2):
  - **permanent** `claim_stale`: the reception is voided, or its statement is superseded or revoked. The claim can only be released;
  - **temporary** `claim_unavailable`: a period conflict, an unavailable port, or a collection that is not countable now. It recovers on recheck.
- **Release.** Releasing is allowed only while the consumer is unsealed: an open run's part, or a draft pool version. A sealed claim is never released.

## No amount without a claim (B1, D)

- **Reconcile.** An `internal_cost` run's power cost is a `power` part whose amount is the exact sum of its active claims. That is the only `cost_differs` check, and it is restricted to that part. A power part cannot hold a caller-stated amount.
- **Caller-stated totals.** Caller-stated `internal_cost` totals (`registry.go:127-137`) stay refused in production by `LinkedDocumentRunsOnly`.
- **HYB-199 conditions.**
  - Production `internal_cost` derives its cost from an approved pool version, never from a caller.
  - **C5.** Every power component of a pool whose site and period are covered by a bound HawkEye source must cite an active claim (`Power.Source = claim:<id>`), whatever its grade, and it takes the claim's amount. A component without a claim there is refused. Unrelated caller-stated fields stay a recorded limit (below).
  - **C6.** For a pool consumer, the team's bearer must be a pool target, and the allocation must not move that team's cost to another bearer.
- **Guards (N8).**
  - Only an allowlisted set of server files imports `modules/hawkeye`, and none of them imports `rating`, `formula` or `components`.
  - The reads show amounts, but no command takes a hawkeye amount as input.
- **Recorded limit.** A person can still type the same number into an unrelated caller-stated field elsewhere. Provenance can be enforced only where a field demands a claim.
- **Default for question 4 (P).** A HawkEye power cost is an input to the on-premises cost pool's power component (HB-12, HB-198), not billed directly.
- **Production today.** Until HYB-199, no production consumer exists (`cost_pool_unavailable`, and `internal_cost` refused). The ledger, ports and recheck are built and wired, and the block is stated truthfully.

## Corrections (N3, N10, D)

- **Voids.** The adapter may void with `withdrawn_at_source` or `reissued_at_source`, and these are accepted as source facts. `wrong_report` and `operator` voids need two persons and are refused for a reception with an active claim (`reception_claimed`).
- **Revoke.** A two-person `RevokeSupersession(source, successor)` applies to the last link only. Its effects:
  - the successor's live reception is voided as `wrong_report`;
  - the successor statement becomes `revoked` for good;
  - the predecessor is restored;
  - the history is kept as a correction record.
- **Revoke refusals.**
  - `statement_claimed`: any reception of the successor has an active claim;
  - `predecessor_evicted` (B4);
  - `would_conflict_claimed` (N3): restoring the predecessor would overlap a reception with an active claim.

  Other new conflicts are allowed and listed in the proposal read. The verdict and the claim invariant keep them safe.
- **Before the claim step (N10).** Revokes and operator voids are built after the claim ledger, and an absent `Uses` port refuses them with `dependency_unavailable`.

## Profile, return queue and late data (D)

- **Profile.** `hawkeye-profile-v1` holds the required coverage, accepted tiers and statuses, and the name maps. It is versioned, and a change needs two persons. Each reception records its profile version and the **resolved** coverage. 0 is never recorded (N7).
- **Return queue (B3).**
  - Sealing a consumer enqueues `{claim, statement, reception, bundle, approved}` in a hawkeye-owned journaled return queue.
  - A worker delivers each entry through `Returner`. The server builds a `Returner` only for synthetic bindings, so a provider-mode entry has no returner and stands `not_sent` by structure.
  - The HYB-181 outbox gets no event type; a guard test asserts that no `result_return` outbox event type exists.
- **Late data.** A source void or supersession that hits a sealed claim is accepted. The claim becomes `claim_stale`, and the reads flag `late_correction`. Nothing re-bills (AR-07). The RT-01 locks beyond this stay blocked.

## Persistence (N9, D)

- **Journal.** One `appendjournal` journal under `<data>/hawkeye/` for hawkeye and powerclaims. Settings and profile versions come first, then the ops.
- **Pages.** `post_page` is all-or-nothing: the page is validated whole, then one record is appended, then it is applied.
- **Failures and replay.** A failed append stops writes. Replay uses the recorded settings and profile and reproduces every `Sequence`.
- **Bounds.** The journal bound is installation-wide. A per-workspace line budget (`hawkeye_workspace_lines`) keeps one workspace from filling it.
- **Caps.** Voided receptions count against every cap while `Evict` is unwired.
- **Reconcile fields.** New reconcile fields are `omitempty`.

## Retention (B4, D)

`Evict` removes voided receptions and superseded receptions with no active claim, leaving tombstones. A revoke whose predecessor is tombstoned is refused. The HYB-193 step 10 lessons apply:
- **F1.** `keep` is asked again under the workspace lock before burying.
- **F3.** An unavailable `Uses` port or claim ledger means keep.
- **F4.** The retention clock starts at the later of the last change and the supersession time.
- **F5.** The registry clock is used, and the module refuses a retention under 30 days.

`Evict` stays unwired (D06).

## Rejected alternatives

- HawkEye lines through `sourceenvelope` and normalize: they have no place for the header, the verdict or supersession, and Apply is blocked.
- A used flag inside hawkeye or reconcile only: single use must span consumers, and consumers recheck.
- A `Mock` flag for synthetic data: it would hide supersession and conflicts from the synthetic tests.

# 3. Provisional defaults

All are **P**: conservative, changeable, and recorded for HYB-453. Integer settings use `AccessSetting`, and 0 means the conservative value.

| Decision (blocked item) | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| Deployed version | none; only `synthetic-hawkeye` / `hawkeyesim-v1`; a real binding is refused | constants; connectors profile | HB-194 `plan.md:96`; D07 |
| Export API and authentication | read-only GET pull over the HYB-185 trust connection; push refused for HawkEye; real wiring blocked | constant | `planning-reconciliation.json:298`; AR-02 |
| Bulk export | per-statement collection; close only after `Complete` with no gap against the source's manifest | constant | HB-10 (500/2000 rows) |
| Header count and totals (former question 2) | `source_header` only from `Statements`; otherwise `derived`, never eligible | constant | HB-194 |
| Supersession identity (former question 3) | one predecessor named in the header with a reason; the period may move; permanent except through the two-person revoke | constant | HB-194 assumption |
| Tier and status names | `measured`, `estimated`, `unavailable`; `final`, `provisional`; an unknown name is refused (`unknown_name`) | profile fields `tiers`, `statuses` | HB-194 assumption |
| Required coverage | 10000 bp (100%); 0 resolves to 10000 and the resolved value is recorded | profile field `required_coverage_bp` (1–10000) | HB-194 undecided |
| Estimated tier | not accepted | profile field `accept_estimated` = false | HB-194 undecided |
| Unmeasured teams; any period overlap | the reception is not eligible | constants | HB-194 |
| Who may void | the adapter for source reasons; two persons for `wrong_report` and `operator` | constant | HB-194 undecided |
| Power cost route (former question 4) | an input to the cost pool's power component (HB-12); reconcile power parts as the interim consumer | constant | HB-194, HB-198 undecided |
| Single use | one active claim per workspace, source, team and instant, across all consumers | constant | HB-10 |
| Team attribution | binding member scope for the period, plus one bearer from the workspace's capture bindings | constant | inferred (HYB-193 step 8) |
| Synthetic counting | never | constant | D07 |
| Result return | own queue; synthetic `Returner` only; provider mode `not_sent` | constant | RT-01; no message permission |
| DC usage meter from HawkEye energy (former question 7) | no; not built | none | AR-10; `design-first.md` |
| Limits | receptions per workspace 10000 (10–1000000); workspaces 1000 (1–100000); receptions in total 100000, reserved atomically; lines per reception 20000 (1–1000000); lines per workspace 2000000 (1000–100000000); currencies 4 (1–16); longest period 31 days (1–366); claims per consumer 1000 (1–100000); lines per synchronous command 10000 (1–100000) | settings `hawkeye_receptions`, `hawkeye_workspaces`, `hawkeye_receptions_total`, `hawkeye_lines`, `hawkeye_workspace_lines`, `hawkeye_currencies`, `hawkeye_period_days`, `powerclaims_per_consumer`, `hawkeye_sync_lines` | D02 |
| Journal bound | 256 MiB (1–4096) | setting `hawkeye_journal_max_mib` | HYB-185 step 6 |
| Retention | 3650 days (30–36500) from the later of change and supersession; `Evict` unwired | setting `hawkeye_retention_days` | D06 |
| Rights scope | installation actions, like intake, normalize and reconcile | constant | HYB-193 11.2 |

# 4. Review conditions expected

- **Financial.**
  - The claim invariant across consumers, supersession, revokes and replay.
  - Recheck at readiness, link and seal, with permanent kept apart from temporary.
  - Exact amounts, never rounded.
  - No amount without a claim on any field that demands one.
- **Tenant and security.**
  - Workspace, connection and source come from the binding only, and bearers from the workspace's own bindings.
  - Another workspace's id is indistinguishable from a missing one.
  - The `Reader` method set is pinned and `hawkeyesim` has no network or process imports.
  - Synthetic is never countable, and the returner exists only for synthetic.
  - Two persons with a proposer recheck; API clients and assistants refused.
- **Public contract.** Additive commands, reads, rights and `x-reads`. Bare refusal codes, with detail only in reads.
- **DBA.**
  - The journal format, the all-or-nothing page and the budgets.
  - Replay under the recorded profile and resolved coverage.
  - `omitempty` fields; `reconcilecompat_test.go` and the HYB-225 print unchanged.
  - A tombstone never frees a statement id or a claim.

# 5. Steps

Each step merges on its own, keeps `go test -race ./...` green and files under 1,500 lines, and records its review in `docs/features/HYB-195/review.md`. Sizes are estimates with tests. Every step after 3 that touches encoded types repeats the journal and reconcile pins.

## Step 1. Guards, locks, limits, settings and the profile (~750; DBA and financial review)

- **Guards (N8).**
  - The allowlist of server importers of `modules/hawkeye`, none importing `rating`, `formula` or `components`.
  - Forbidden imports for `hawkeye` and `hawkeyesim`: `net`, `net/http`, `os/exec`.
- **Changes.**
  - Per-workspace mutexes, a workspace limit and a global cap reserved atomically.
  - `hawkeye-profile-v1` with resolved coverage recorded per reception (N7). The HB-194 tests that assert "zero switches the check off" are rewritten (`run_test.go:218`).
- **Tests.** Every setting at its minimum, maximum, out of range and 0. Concurrent opens admit exactly the cap. A profile change leaves existing verdicts unchanged.

## Step 2. RT-01 line fields, line key and one source per connection (~650; financial and tenant review)

- **Changes.**
  - `Line` gains `Resource`, `Meter`, `Unit` (`kWh`) and `SourceEvent`, keyed `(Team, Resource, Meter)` (N5).
  - `Spec.Collection`, outside the print.
  - `source_bound_elsewhere`.
  - `currency_mixed` (C4): a team's lines in a reception must share one currency.
- **Tests.** A second workspace with the same names is independent. A second currency for a team is refused. The extended HB-194 property test passes.

## Step 3. Journal and replay (~750; DBA and financial review)

- **Changes.** Settings and profile records first. Ops `open`, `post_page` (all-or-nothing), `close` and `void`. The workspace line budget. A failed append stops writes.
- **Refusals.** A corrupt or truncated journal, or a missing settings or profile record, gives `ErrConfig` at start.
- **Tests.** Replay equals live state, `Sequence` included. Encoding pins per op. A page that fails mid-validation writes nothing.

## Step 4. Synthetic HawkEye and the read-only Reader (~800; security review)

- **Files.** `modules/hawkeye/adapter.go` and the new `modules/hawkeyesim` (fixtures, `FaultPlan`, `Fixture()` digest). The connectors profile and the simulator registration.
- **Fixtures.** Source `synthetic-hawkeye:dc-1`, three months, pages of 500, one month with 2,400 lines.
- **Faults.**
  - a header without count or totals;
  - lists cut at 500 and 2,000;
  - a repeated or missing page;
  - a correct supersession and a mistaken one;
  - mock, estimated tier, coverage below the requirement, an unmeasured zero, provisional status;
  - overlapping periods;
  - 429 and lost access.
- **Tests.** The `Reader` method-set pin; the digest pin; every fault reproducible.

## Step 5. Per-statement collector with verified pagination (~900; security, tenant and financial review; re-review)

- **Files.** `apps/api/server/hawkeyecollect.go`. Job kind `hawkeye_collect` with worker `system:collector`. It reuses `collectorlimits.go`.
- **Flow.**
  1. Binding: workspace, connection and source.
  2. `Statements`.
  3. For each statement: connectors `Start` on the per-statement subject, then `Open` with `Collection`.
  4. `DeclareTotal` from the manifest.
  5. Pages go to `ReceivePage` and `post_page`.
  6. `Complete` with no gap, then `Close`.

  Every hawkeye write takes `s.domain`. A gap leaves the reception open.
- **Revisions (C3).**
  - The collection revision is the statement revision.
  - Page checksums are canonical with a fixed page size.
  - The collector never calls `Adopt`.
  - A `Newer` collection is effective only after an operator adopts it.
- **Refusals.** An unbound or retired binding; `revision_rule_undecided`; a push for HawkEye; another connection for an owned source; an assistant actor.
- **Tests.**
  - The HB-10 cases end to end through the simulator.
  - An identical re-collection stands `Duplicate`, and the reception is unchanged.
  - A higher revision stands `Newer` and does not become effective without `Adopt`.
  - A same-revision `Conflicting` collection gives a temporary `claim_unavailable`.
  - Changed page boundaries show the recorded availability limit.
  - Budgets and 429.
  - A binding retired mid-run abandons the collection.

## Step 6. Claim ledger (~800; financial, tenant and DBA review; re-review)

- **Files.** The new `modules/powerclaims`, with `Claim`, `Release`, `Recheck`, `Active` and journal ops. Also `apps/api/server/powerclaims.go`, which holds the `Source` and `Bearers` ports and the `hawkeye.Uses` port.
- **Refusals.** `claimed_twice`, `collection_missing`, `collection_not_effective`, `collection_not_countable`, `reception_not_counted`, `reception_open`, `team_unattributed`, `bearer_unbound`, `bearer_ambiguous`, `bearer_mismatch`, `line_unmeasured`, `currency_mixed` (C4) and `amount_outside_profile`.
- **C1.** Every recheck also requires the claim to be `active` with its consumer equal to the asking part.
- **Tests.**
  - A property test over random receptions, supersessions, voids, re-collections, claims and releases: no workspace, source, team and instant is ever held by two active claims.
  - Replay without the ports.
  - A synthetic reception is refused.
  - A second workspace with the same source and team is independent.

## Step 7. Two-person voids and the supersession revoke (~650; financial review; re-review)

- **Changes.**
  - `Propose|Approve|WithdrawVoid` and `Propose|Approve|WithdrawRevoke`, with journal kinds and a lost-right close (HYB-193 11.4).
  - `revoked` statements.
  - An absent `Uses` port refuses with `dependency_unavailable` (N10).
- **Refusals.** `self_approval`, `reception_claimed`, `statement_claimed`, `not_last_link`, `would_conflict_claimed`, `predecessor_evicted`, and a revoked statement received again.
- **Tests.** Chains of two and three; replay; the predecessor counts again. The property model gains revokes.

## Step 8. Reconcile power part (~650; financial and DBA review; re-review)

- **Changes.**
  - `AddPowerPart(run, claims)` on an open `internal_cost` run. The part amount is the exact sum of its claims (`cost_differs` only here).
  - Readiness and link reasons `claim_stale` and `claim_unavailable`.
  - Release while the run is open.
  - `internal_cost` stays refused in production.
- **C1, consistency.**
  - The write order is the claim first, then the part.
  - Readiness, link and seal require each claim to be `active` with its consumer equal to this part.
  - At start-up, the hawkeye/powerclaims and reconcile journals are cross-checked:
    - a part whose claim is missing or names another consumer answers `claim_stale`;
    - an active claim whose consumer part is missing is shown as an orphan and is released only by an explicit step.
- **C2.** Voiding an unsealed `internal_cost` run releases its claims under the same `s.domain` lock, journaled.
- **Tests.**
  - Pins unchanged.
  - Recheck after a supersession (permanent) and after a conflict (temporary).
  - A crash between claim and part leaves an orphan that is shown, and released only explicitly.
  - A foreign claim answers `claim_stale`.
  - A void of an unsealed run releases its claims, live and after replay.

## Step 9. Result return queue (~450; financial and security review)

- **Changes.** The hawkeye return queue, its journal kinds, the `Returner` port, a synthetic returner and the worker. Also `late_correction` in the reads.
- **C7.** Enqueueing is idempotent by claim. At start, missing return entries are rebuilt from sealed consumers.
- **Tests.**
  - Seal, return, restart and no duplicate return.
  - A seal whose enqueue was lost is rebuilt at start.
  - A provider-mode entry is `not_sent` with no returner.
  - Guard: no `result_return` outbox event type.

## Step 10. Reception-limit exit (~450; financial review)

- **Changes.** `Evict` under the B4 rules and lessons F1, F3, F4 and F5, with tombstones. It stays unwired.
- **Tests.** `keep` rechecked under the lock; an unavailable port keeps; the 30-day floor; the supersession clock; a tombstoned id is never reusable; `TestHawkeyeEvictionHasNoServerCaller`.

## Step 11. Commands, permissions and reads (~1000, split 11a/11b; tenant, security and public-contract review)

- **Rights.** Installation actions `operate_power_statements` and `approve_power_statement_changes`. Claims use the reconcile rights. The seed grants them to `sample-admin` and `sample-admin-2` only.
- **Commands.**
  - `hawkeye.collect`, accepted with a job id.
  - `hawkeye.void_*`, `hawkeye.supersession_revoke_*` and `hawkeye.profile_*`, each propose, approve and withdraw.
  - `reconciliation.power_part_add|release`, answering `invalid_stage` while `internal_cost` is refused in production.
- **Reads.** `GET /api/v1/hawkeye/...`:
  - `sources`;
  - `sources/{source}/receptions`;
  - `receptions/{id}`: live verdict, conflicts, collection standing, claims and `late_correction`;
  - `receptions/{id}/lines`;
  - `sources/{source}/counting?from&to`;
  - `claims`, `corrections`, `returns` and `profile`.
- **Tests.**
  - The refusal order and bare codes of HYB-193 11.3.
  - Another workspace's id gives 403 on commands and 404 on reads, identical to a missing id.
  - Rights per seeded actor; `limit` at 0, 100 and 101; a stopped journal gives 503.

## Step 12. Screen (~900; ui-designer review; owner screen verification)

- **Content.**
  - Sources with connection and mode.
  - Receptions with the live verdict and ordered reasons, conflicts, pages received against the manifest, the supersession chain with revokes, and claims with permanent and temporary standings shown apart.
  - "Eligible, not countable: synthetic" stated plainly.
- **Placement.** Chosen with the ui-designer within the W-10 screen set (`planning-reconciliation.json:303`). Only S04 has a spec in this tree.
- **Rules.** Shared `CommandPanel` refusals, terminology review, and the owner verifies (HYB-451).

# 6. Tests

- **Per step.** The literal refusals, each against a second workspace that exists, and every setting at its minimum, maximum, out of range and 0.
- **Properties.**
  - The HB-194 property test extended with revokes, two-person voids, the profile and the line key.
  - The claim invariant (step 6).
  - Replay equals live state.
  - Caps under `-race`.
- **Acceptance, synthetic.** The HB-10 cases through `hawkeyesim`. "The same cost is not reflected twice" through claims across two consumers and across a supersession.
- **Truthful refusals.** A synthetic claim; `internal_cost` in production; a provider-mode return; a real binding; a HawkEye push.
- **Pins.** Hawkeye and powerclaims encodings; `reconcilecompat_test.go`; the HYB-225 print; a pre-step reconcile journal that replays; the connectors journal with the new profile.
- **Mutation runs.** Per step, cleaning GOCACHE per batch.
- **Not tested.** A real HawkEye, real costs, other operating systems.

# 7. Out of scope, blocked and owner questions

- **HYB-199 (W-12).** Production consumers: cost-pool power components citing claims, and `internal_cost` from approved pool versions with the customer from the workspace's own bindings.
- **D07 and owner questions 1, 5 and 6.** A real HawkEye profile, adapter, authentication and returns. AUD-AR-02 is not covered; COM01, DC01, SIM06, AUD-AR-10 and AUD-RT-01 stay NOT_RUN; the RT-01 clause coverage is unknown.
- **RT-01 Apply (handoff section 5).** Locks beyond `late_correction`.
- **Not built (no consumer).** HawkEye energy as a DC usage reading; SLA credits from HawkEye data. AR-10 is guarded only by the import allowlist.
- **D02, D06.** Final capacities and retention; `Evict` unwired.
- **Out of scope.** Selling prices, adjustments after late data (AR-07), deployment.

**Owner questions.** The former questions 2, 3, 4 and 7 are now provisional defaults (section 3).

1. Which HawkEye version is deployed, and what are its export API and authentication? Its evidence is needed before a real profile can leave `undecided`.
2. May approved results be returned to a real HawkEye? That is an outbound message, which current permissions do not grant.
3. Is a HawkEye source per installation (the MSP) or per customer workspace? This must be decided before any real binding. It sets the rights scope and the N4 precondition.

## Design review round 1

The independent read-only design review returned CHANGES REQUIRED. Root decided the resolutions, and they are folded in above. A bounded re-review is needed before step 1.

| Finding | Resolution | Where |
| --- | --- | --- |
| B1 single use only inside reconcile; `cost_differs` on the run; no attribution; amounts without claims | Neutral `powerclaims` ledger with exactly one consumer; cost pool default (former question 4); `cost_differs` only on the power part; bearer attribution from bindings; no-claim provenance rules and the recorded limit | 2 "Single-use claims", "No amount without a claim"; steps 6, 8 |
| B2 collection identity | Per-statement subject; effective and countable at use; `Duplicate` keeps receptions; `Collection` outside the print; `collection_missing` | 2 "Collection per statement"; step 5 |
| B3 return through the outbox | Hawkeye-owned queue and `Returner`; `not_sent` by structure; outbox guard; `Reader` read-only | 2 "Return queue"; step 9 |
| B4 eviction against revoke | Evict voided and unclaimed superseded receptions only; `predecessor_evicted`; F1, F3, F4, F5 | 2 "Retention"; step 10 |
| N1 sequence compare too strict; race | Identity plus closed state; sequence for audit; every `Counting`-changing write under `s.domain` | 2 "At claim" |
| N2 labels | `claim_stale` (permanent) and `claim_unavailable` (temporary) | 2 "Recheck at use" |
| N3 revoke creating conflicts | `would_conflict_claimed`, otherwise shown; the invariant keeps it safe | 2 "Corrections" |
| N4 cross-workspace double use | One workspace per real source and account, a precondition for any real profile | 2 AR-02; question 3 |
| N5 line identity | Key `(Team, Resource, Meter)`, unique `SourceEvent` | step 2 |
| N6 rounding | Parse under the consumer profile; `amount_outside_profile` | 2 "Amounts" |
| N7 coverage 0 | Resolved value recorded; HB-194 test rewritten | step 1 |
| N8 guards | `Reader` method-set pin; importer allowlist; forbidden imports; in step 1 | steps 1, 4 |
| N9 page atomicity and budgets | All-or-nothing `post_page`; `hawkeye_workspace_lines`; voided receptions count | 2 "Persistence"; step 3 |
| N10 corrections before `Uses` | Claims before corrections; an absent port refuses | steps 6, 7 |
| N11 AR-02 and RT-01 coverage | Pull chosen, push refused for HawkEye; AUD-AR-02 not covered; RT-01 coverage unknown | 1, 2 AR-02, 7 |

## Design review round 2: APPROVE WITH CONDITIONS, C1–C7

| Condition | Resolution | Where |
| --- | --- | --- |
| C1 claim and part consistency | The recheck needs an active claim whose consumer is this part; claim written before part; journals cross-checked at start-up (`claim_stale`, orphans released only explicitly) | steps 6, 8 |
| C2 void of an unsealed run | Its claims are released under the same `s.domain` lock, journaled, with a test | step 8 |
| C3 collection revisions | Revision = statement revision; canonical fixed-size page checksums; `Newer` only through `Adopt`, never called by the collector; temporary standings; page-boundary limit recorded | 2 "Collection per statement"; step 5 |
| C4 mixed currency | `currency_mixed` per team and period | steps 2, 6 |
| C5 pool components without claims | Every power component of a covered site and period must cite a claim, whatever its grade | HYB-199 condition |
| C6 pool bearer | The team's bearer must be a pool target; the allocation must not move the team's cost | HYB-199 condition |
| C7 return idempotence | Enqueue idempotent by claim; missing entries rebuilt at start | step 9 |
