---
title: HYB-209 review record
description: Independent review outcomes for HYB-209 steps, with the reviewed revision, scope, conditions and limitations.
status: draft
sources:
  - docs/features/HYB-209/design.md
---

# HYB-209 review record

| Step | Revision | Review | Outcome |
| --- | --- | --- | --- |
| Design | aadd947c, fa732453 | Financial, tenant, public contract, DBA, security | FAIL (B1) -> PASS WITH CONDITIONS; recorded in the design, sections 12 and 12.2 |
| 1 Business-day calendar | 6242b25d | Financial, read-only, separate from the author | APPROVE WITH CONDITIONS |
| 2a Fetch outcomes and Provider port | 536894e8 | Financial and security, read-only, separate from the author | APPROVE WITH CONDITIONS |
| 2b Synthetic provider `modules/fxsim` | a020e351 | Financial and security, read-only, separate from the author | APPROVE WITH CONDITIONS |
| 3a Approvals, snapshot states, recheck index, quanta | ca1bc581 | Financial and DBA, read-only, separate from the author | APPROVE WITH CONDITIONS |
| 3b Journal, restore and replay equality | 5361c90d | Financial and DBA, read-only, separate from the author | APPROVE WITH CONDITIONS |
| 4 ConvertCharges | 5ab4eed6 | Financial, read-only, separate from the author | APPROVE WITH CONDITIONS |
| 5a FX journal, settings, restore and reads | 72e2eadc (amended) | Tenant, DBA, public contract and security, read-only, separate from the author | APPROVE WITH CONDITIONS; `DropTorn` ordering fixed before merge |
| 5b FX actions, commands, R22 and workspace bound | this step's commit | Tenant, security, financial and public contract, read-only, separate from the author | CHANGES REQUIRED (F1, F2) -> fixed; C3 recorded in the design |

## Step 1

**Scope.** `modules/fx` calendar revisions and approvals, the previous-business-day rule, business-day averaging, hold order, digest v2 and limits, against design section 7.1 and the step 1 conditions of sections 12 and 12.2.

**Findings.** No path yields a rate where the design requires a hold: a future date, a non-business local date, an unapproved or uncovered calendar, a day beyond `MaxDays`, a voided or missing value and a missing business day in an average all hold. Another workspace's calendar is not found. The author never approves; repeats and conflicts are judged. The v1 print is byte-identical without a calendar and v2 separates calendar ids and revisions. `Prepare` holds the registry lock for the whole resolution. Both deviations (`GOOS=linux GOARCH=386`; `calendar.go` in the source scan) are accepted.

**Conditions.**

- **Applied before merge.** The surviving `VoidsPassed` mutant is now killed: the previous-business-day table asserts the void count for every case.
- **Step 3 (C1).** The recheck index includes the previous business day for held entries as well as used ones, every business day of an average, and the calendar id and revision recorded in the entry.
- **Steps 5 and 7.** Decide whether approving a revision that is no longer the highest is allowed; today it has no effect because only the highest revision decides.

**Checks.** Reviewer: `go test -race -count=1 ./modules/fx/...`, both 386 builds, `gofmt`, `go vet`, 44 own mutants (42 killed, one equivalent, one closed above). Author: 45 mutants killed, property test against an independent reference (seed 2093, 400 rounds), race test of approval during `Prepare`.

**Not checked.** The full repository suite (no server file changed); upper-limit time and memory; operating systems other than macOS.

## Step 2a

**Scope.** `modules/fx` fetch judgement, failure kinds, `RecordFetchOutcome`, the feed revision rule, the attempt holds and the import scan, against design R1-R3 and section 7.2 (2a). Step 2b (`modules/fxsim`) is split into its own change because 2a alone is about 1,280 changed lines.

**Findings.** Answers are judged in the stated order, outside the registry lock, with a panic recovered as `malformed`. No provider error text reaches an outcome, record or read. Zero, negative, non-canonical values and wrong units never become observations. Refusals happen before any write. A changed feed value awaits approval and its fetching actor cannot approve it. Attempt holds are consulted only for keys without a value and after the date, pending and void checks, and a failure never falls back. Attempts are per workspace. The import scan refuses `net`, `os`, `syscall`, `unsafe`, `crypto/tls` and `plugin`.

**Rulings.** A not-published day under `previous_recorded` is passed over like a holiday; a failed day in a recorded-days average holds; non-canonical values are `invalid_value`; a recorded value followed by a failed refetch still gives the value (R2 amended as a root decision); C4 moves to step 5 as a module method under the lock.

**Conditions.**

- **Step 2b.** fxsim fixtures and the changed-value fault use canonical value text; each fault maps to the kind and hold 2a defines.
- **Step 3.** Close the HB-208 path where `RecordObservation` with origin `feed` records revisions above 1 as `recorded`: refuse `OriginFeed` there or make those revisions await approval, with a test. Fetch outcomes on keys a held entry asked for trigger a recheck (C1).
- **Steps 5 and 6.** Only the server's fetch job calls `RecordFetchOutcome`, and only with `Fetch` output; no command exposes it. When a key's attempts or revisions are full, the scheduler journals the refusal visibly and stops retrying; decide whether attempts cancelled by our own side are recorded, and document it; enforce a per-call deadline and bounded concurrency.

**Checks.** Reviewer: `go test -race -count=1 ./modules/fx/...`, the linux/386 test build, `gofmt`, `go vet`, 18 own mutants (17 killed, one equivalent). Author: 38 mutants (37 killed, one equivalent), fetch and revision properties against a model, reference properties extended with attempts.

**Not checked.** Server and full-repository tests (no server file changed).

## Step 2b

**Scope.** `modules/fxsim`: Go-literal fixtures from a deterministic generator with a pinned digest, the fault plan, and the source scan, against section 7.2 (2b) and the step 2a condition for 2b.

**Findings.** fxsim cannot produce a rate the fixture does not define. Its only other value is the one a `changed` fault names: positive and canonical, served from the second call as revision 2 awaiting approval. Every faulted answer is refused by `fx.Fetch` and holds. The provider is deterministic and race-free, and has no network, file, randomness or clock access. Deviations accepted: the generator instead of a table, `wrong_unit` added, value faults on an unpublished day leaving it unpublished, and an immediate timeout.

**Applied before merge (condition 1).** A known pair on a date outside the fixture range was answered `not_published`, which claims something the fixture does not say. Under the module-only `previous_recorded` rule it could also fall back onto the last fixture day. Such dates are now `refused` and hold `rate_fetch_failed`, like an unserved pair.

**Conditions.**

- **Step 3.** The `changed` fault's revision 2 marks linked released snapshots.
- **Step 5.** `fx_provider = synthetic` is an installation setting under `administer_installation`, journaled and shown on reads. It is refused unless the installation is itself a synthetic or sample installation, and is tested both ways. Otherwise one setting could open the R26 release gate in a real installation.
- **Step 6.**
  - Construct fxsim only when the setting is `synthetic`.
  - Only `Fetch` output reaches `RecordFetchOutcome`.
  - Never log the provider's error text.
  - Enforce a per-call deadline.
  - Add the server FX-path import scan.

**Checks.** Reviewer: `-race` on `modules/fx` and `modules/fxsim`, the linux/386 test build, 9 own mutants all killed. Author: 30 mutants killed, every fault end to end through the registry, 40-way concurrency. Root reran `modules/fxsim` with `-race` after the range change.

## Step 3a

**Scope.** `modules/fx` and `modules/fxsim`: two-person approval of every policy version and its digest, the snapshot states (`prepared`, `released`, `recheck_pending`, `stale`, `withdrawn`), the recheck index and triggers, `SetQuanta` with `quantum_mismatch`, and the step 1, 2a and 2b conditions for step 3. Step 3b (`Op`/`Restore`, format pin, replay equality) is split into its own change because 3a alone is about 2,080 changed lines.

**Findings.** No released snapshot can stay released after a change that alters an amount. The index holds every observation key and fetch outcome the resolver reads, the deciding calendar, all three selection places of every need and every target currency. Every write that can change such a fact marks linked snapshots in the same locked call. A clear re-resolves and rebuilds the index, and release re-resolves under the lock, so prepared snapshots need no mark. The far-date pass (2100-01-01) covers every later read because need dates end in 2099. Policy writes mark needs dated on or after the effective date, and effective dates ascend. Approval integrity holds. Feed revisions above 1 await approval (closing 2a condition e). Approving a calendar revision that is no longer the highest is refused (root decision, closing step 1 condition 4). Deviations accepted: wider triggers than 4.8 (over-marking only), `ClearRecheck` taking the mark, `SetOffset` in the module, idempotent withdrawal, and held fixed-rate entries awaiting approval dropping their fixed-rate fields.

**Limitations recorded.** Time alone never marks a snapshot: a held entry (`date_not_reached`, `month_not_ended`) that would resolve later stays held until a new snapshot or a recheck, so its lines wait and nothing is billed wrongly. The now pass is redundant: removing it is an equivalent mutant, and it costs one resolution per need.

**Conditions.**

- **Step 3b, before the `Op` encoding is pinned.**
  - `MarkStale` takes the mark like `ClearRecheck`, and either checks the changed list against a re-resolution under the lock or requires Recheck's exact output for that mark.
  - The journal records release, clear with its mark, stale with its list, withdrawal, `SetQuanta`, `SetOffset` and each triggering write with its marks.
  - Replay rebuilds each index by re-resolving at the recorded time, or persists it, and proves equality with live state.
- **Steps 4 and 8.** A released snapshot holding entries is not final, and held lines wait for a new snapshot (R23). Execution rechecks the snapshot state at execution and does not rely on `Convert`'s check.
- **Step 5.**
  - **Bound and benchmark the lock time.** Measured: release of 10,000 needs took 5.0 s under the single registry mutex. Set `Limits.Needs` from a measured budget, drop the now pass or reuse resolutions for needs that share keys, and add a timing test.
  - **Bound index memory.** Cap the released snapshots per workspace or retire superseded ones, and report index size in reads.
  - **Settings.** `SetQuanta` and `SetOffset` require `administer_installation` and are journaled.

**Checks.** Reviewer: `-race` on `modules/fx` and `modules/fxsim`, the linux/386 test build, 12 own mutants (11 killed, the now-pass removal equivalent), and a cost measurement at 10,000 needs. Author: a state-machine property with brute-force re-resolution after every trigger, and 61 mutants (52 killed, 6 equivalent, 1 covered by the reviewer's clear-rebuild mutant, 2 not rerun).

## Step 3b

**Scope.** `modules/fx` journal: one JSON `Op` per write across 17 kinds, `Restore` by replaying each public call at the recorded time, `MarkStale` with its mark and an exact list check, and the removal of the redundant now pass.

**Findings.** The 3a conditions for 3b are met. Every write records its op, with the exact new marks sorted, after all refusal checks and before it mutates anything, so a recorded op is never refused live. A refused record changes nothing, and any other recorder failure is sticky. Replay cannot diverge from live: the clock is pinned to the record time, the marks, workspaces and quanta are sorted, and each replayed call must produce a byte-identical record. Structural corruptions are refused, every prefix restores, and full state, indexes included, equals live state. Deviations accepted: a same-value `SetOffset` writes nothing, and JSON tags are added to the public input types.

**Known limitations.**

- After a recorder failure, the outcome of that write is unknown: the op may be persisted while live state lacks it, and after a restart the journal wins.
- A self-consistent change to a recorded value is not detected unless a later record's marks or digest cover it.
- The journal grows without bound (each prepare carries every need, about 2 MB per 10,000-need snapshot), and replay repeats every resolution in history.
- `Record` runs inside the global registry lock.

**Conditions.**

- **Before step 5 persists any journal.** Add a format version, as a header or a per-record label such as `fx_journal_v1`. The JSON field names become a versioned contract that changes only with a migration.
- **Step 5.**
  - `ErrJournal` is reported as an unknown outcome, never as a refusal; FX writes stop and the server restarts from the journal.
  - `Record` returns only after the line is durable. A torn final line without a newline is dropped and reported, and any other bad line refuses startup.
  - Decoding uses `DisallowUnknownFields`, and a hash chain or per-record checksum detects bit-rot and edits.
  - Nothing is served until `Restore` returns.
  - Measure replay time and release size at the chosen `Limits.Needs`, define checkpointing, compaction or retention so restart time is bounded, and measure or move the journal write out of the lock.
  - `SetQuanta` and `SetOffset` are reached only through `administer_installation` commands and are journaled in the FX journal (R21).

**Checks.** Reviewer: `-race` on `modules/fx` and `modules/fxsim`, the linux/386 test build, and 14 own mutants (13 killed, one equivalent). Author: a format pin of 18 hand-written records, replay equality over the 3a state machine, 16 refused corruptions, and 34 mutants (33 killed, one equivalent).

## Step 4

**Scope.** `ConvertCharges` for `billing`, `correction` and `accounting` use, with per-line rate references, separate COM08 differences for amounts and fees per need, and held lines.

**Findings.** The rounding is correct against R11, R16 and section 7.4:

- Each line is rounded once at the version's quantum and mode.
- The fee is computed on the exact converted amount, as the worked example requires.
- The amount and fee differences are computed and bounded separately, and the bound of lines × quantum cannot be reached in exact arithmetic.
- Credits round in their own direction under `floor` and `ceiling`.
- Held lines stay held under every use.

Deviations accepted:

- `correction` admits any snapshot that was released, `recheck_pending` included, because entries never change after prepare.
- `Rate` carries `Date`, `DateUsed` and `Month`.
- Legacy `Convert` keeps no purpose check.
- No JSON tags yet.

**Recorded before merge (correction semantics).** `use=correction` converts at the original snapshot's rate, but it reconverts whatever source lines it is given. An exact reversal of issued lines therefore negates the issued rounded amounts, fees and differences and never reconverts negated source amounts: under `floor` and `ceiling` a reconverted credit does not cancel the issued debit (449 issued, −450 reconverted, in `charges_test.go`). R8 now says so.

**Conditions.**

- **Step 8.**
  - The server calls only `ConvertCharges`. Legacy `Convert` is unexported or removed, with a test proving no server path calls it.
  - One `ConvertCharges` call per document, so each need's COM08 group covers the whole document. The candidate records the groups, with the differences shown as explained components and not as billed lines. The schema v9 tags are pinned like the journal format.
  - The execution guard re-reads the snapshot state under the lock immediately before `approvals.Execute`. A released snapshot with held entries is not final (R23).
- **Steps 7 and 8.** Billing and accounting use require a snapshot released through the two-person flow. In any installation that is not synthetic, release stays refused until the owner answers Q5 and Q9 (R13, R26).
- **Step 9.**
  - A reversal copies and negates the issued amounts, fees and differences.
  - A correction names the original document's recorded snapshot id and content digest, and is refused if either differs.
  - Only lines with new or changed amounts go through `ConvertCharges(correction)`.
  - Tests under `floor` and `ceiling` show that issue plus reversal nets exactly zero.

**Checks.** Reviewer:

- `-race` on `modules/fx`, the linux/386 test build, and 8 own mutants (7 killed, 1 equivalent).

Author:

- HB-18 and COM08 worked examples, the use and state matrix, and held lines.
- A 20,000-case property against an independent `big.Rat` oracle.
- 32 of 32 mutants killed.

## Step 5a

**Scope.** The FX journal at `<data>/fx/journal.jsonl` through `modules/appendjournal`:

- records `format` (`fx_journal_v1`), `settings` and `command`;
- restore at start;
- FX settings;
- `fx_currency_quanta` and `fx_offset_minutes` applied at start as journaled installation writes;
- the opt-in torn-line drop;
- `administer_installation` reads confined to the session workspace.

Commands, FX actions and `fx_workspaces` are step 5b.

**Outcome.** Tenant, DBA, public contract and security review: APPROVE WITH CONDITIONS.

The reviewer found that `load()` truncated an unterminated last line before checking the head. A record the head had confirmed could therefore be destroyed before start was refused. Fixed before merge:

- complete lines are parsed in memory and the head is checked first;
- the tail is truncated only when the head does not confirm it and it is at most `MaxLine` bytes;
- a test asserts the file is byte-identical after each refusal (a confirmed tail, an oversize tail, a corrupt line).

**Deviations accepted.**

- `fx_needs` at most 1,000 and `fx_snapshots` at most 3,000, so a snapshot record or a triggering record's marks fit one 1 MiB line. No header-plus-parts records.
- `fx_journal_mib` at most 1,024, default 256.
- The format and settings records are written lazily, before the first command.
- Quanta and offset are set only at start.

**Residuals.**

- The hash chain and head file are unkeyed, so a consistent rewrite of both is not detected; this rests on storage trust.
- Restart replays the whole journal: about 2.5 minutes at 256 MiB and about 9 minutes at 1,024 MiB in the snapshot-heavy worst case.
- A full journal stops FX writes. Only snapshot withdrawals, cleared marks and stale marks use the reserve.
- A durable append takes 13 to 14 ms inside the registry lock, about 70 writes per second.
- The full server suite was not verified in this step (40-minute timeout).
- The sealed-bundle test failure (HYB-466) also fails on origin/main.

**Conditions.**

- **Step 5b.**
  - Runtime quanta and offset commands require `administer_installation` only and are journaled with actor and reason. A quanta change marks snapshots in every workspace, with a test.
  - Every observation, void, calendar and policy command writes through `recorder.as(actor, reason)`, and an unattributed write is refused, with a test.
  - After `registry.Failed()`, reads answer `dependency_unavailable` or carry `failed_outcome_unknown` in every body.
- **Step 6 and later.**
  - Checkpointing or compaction before the `fx_journal_mib` default is raised above 256, or an owner residual.
  - The status read reports bytes, reserve and bound, with an alert on entering the reserve.
  - The fetch scheduler budgets about 70 appends per second and never holds the lock while it waits on providers.
- **Before `fx_workspaces` above 1.** Re-check status exposure and 404 equality, with a two-workspace isolation test for every read.
- **Steps 7 and 8.**
  - Every release and mark goes through the journaled module call.
  - The execution guard reads the state under the lock.

**Checks.** Author:

- gofmt, vet, build, the linux/386 builds;
- `-race` on `modules/fx`, `modules/fxsim`, `modules/appendjournal` and the server FX tests;
- the targeted server tests;
- 43 hand mutants including the torn-line ordering (42 killed, 1 equivalent, then removed).

## Step 5b

**Scope.**

- Five installation actions (`maintain_fx_rates`, `approve_fx_rates`, `author_fx_policies`, `approve_fx_changes`, `activate_fx`), granted by the sample seed to `sample-admin` and `sample-admin-2` only.
- Ten commands, all mutating with a rationale and step-up, on the fixed target `fx`, and resolved only in the boot workspace:
  - `fx.observation_record`, `fx.observation_approve`, `fx.observation_void`, `fx.void_approve`;
  - `fx.calendar_record`, `fx.calendar_approve`;
  - `fx.policy_record`, `fx.policy_withdraw`;
  - `fx.quanta_set` and `fx.offset_set` under `administer_installation` only.
- R22 in `modules/fx`: `RecordBoundedObservation` and `ApproveBoundedObservation` compare under the registry lock and refuse `ErrDeviates`.
- `Limits.Workspaces`, enforced by every write that opens a workspace.
- Three settings, also recorded in the journal's settings record: `fx_workspaces`, `fx_manual_deviation_bps` and `fx_fetch_lookback_days`.
- After `Failed()`, every FX read except status answers 503 `dependency_unavailable`.

The list reads (observations paged, policies, fetches) and the R22 reference in the observation read are step 5c.

**Conditions of step 5a.**

- **Runtime quanta and offset.** `fx.quanta_set` and `fx.offset_set` need `administer_installation` and are journaled with the session user and the rationale. A quanta change marks the linked snapshots of every workspace (test with two workspaces). At start, a configured value is applied only when it differs from the last settings record, so a runtime value survives a restart with unchanged settings.
- **Attribution.** Every observation, void, calendar and policy command writes through `recorder.as(user, rationale)`. Tests cover:
  - the journal entries of each command;
  - a write without attribution, which is refused `ErrNotRecorded` and changes neither the journal nor the registry.
- **Reads after failure.** After `Failed()`, every read except status answers `dependency_unavailable`. Status answers `failed_outcome_unknown`.

**Refusals.**

| Condition | Answer |
| --- | --- |
| Another workspace, another target, a member, `sample-admin-3` on the FX rights | 403 `permission_denied` |
| Approval of an observation by its recorder, of a void by its voider, or of a calendar revision by its author | 403 `self_approval_denied` |
| A missing key, revision, calendar, policy version or calendar named by a policy | 422 `invalid_stage` |
| A value beyond `fx_manual_deviation_bps` of its reference, a revision gap, an effective date before today, a limit, or a journal without room | 422 `prerequisite_failed` |
| A changed repeat | 409 `revision_conflict` |
| No evidence, a `feed` origin, `previous_recorded`, recorded-days averaging, a malformed weekend, quanta table or offset | 422 `invalid_request` |

**Deviations (author).**

- **Not found.** The design names `not_found`. The command registry answers a target that does not resolve with 403 `permission_denied`, and an item named in the body that is missing answers `invalid_stage`, as vmhistory proposals do. Neither path can reach another workspace's items, because commands resolve only in the boot workspace.
- **Finding code.** `deviates_from_reference` is logged (`fx_finding`) but is not in the refusal body; refusal bodies carry no finding codes.
- **Command value size.** One command value is at most 4,096 bytes, so `fx.calendar_record` carries at most about 370 holidays. The default `fx_holidays` of 200 fits.
- **Approvers.** A calendar approval through a command records one approver, the session user. The approval reference is the command's operation identifier.
- **R22 reference.**
  - The feed reference is the latest feed revision of the same key in state `recorded` or `approval_recorded`.
  - Otherwise, the reference is the top revision in one of those states on the nearest earlier date within `fx_fetch_lookback_days`.
  - Approval re-checks R22, so a value recorded before its reference existed cannot be approved.
  - Replay does not re-check.
- **Command count.** `fx.quanta_set` and `fx.offset_set` answer the step 5a condition and are now in the design's command table (4.12) as a root-accepted deviation, so the ticket's FX commands become 25.
- **`fx_provider`.** Not added in this step; it belongs to step 6. R22 does not depend on it.

**Residuals.**

- A quanta change carries the marks of every workspace in one record. When the snapshots of all workspaces together exceed the line limit, the change is refused. This cannot happen with `fx_workspaces` at 1 and `fx_snapshots` at most 3,000.
- `fx_workspaces` above 1 still needs the step 5a re-check of status exposure and 404 equality.

**Checks.** Author:

- gofmt, vet, build, and the linux/386 build and vet;
- `-race` on `modules/fx`, `modules/fxsim`, `modules/appendjournal`, `modules/auth`, `modules/gate` and the server FX tests;
- targeted server tests: FX, OpenAPI, golden, seed, step-up, rights, settings, hold, source, literal, catalogue, installation, bulk and revocation;
- 45 hand mutants over the commands, rights, refusals, R22, the workspace bound, restart precedence and reads after failure, all killed. Five survived the first pass and are killed by tests added in this step: a field-named offset refusal, a signed weekend day, a manual value per hundred, and the runtime-settings test, which the `FX` filter had not selected.

## Step 5b review outcome

**Verdict.** Tenant, security, financial and public contract review: CHANGES REQUIRED, with two defects. Both are fixed in this step.

**F1. R22 masking.** The earlier-date reference looked only at each date's top revision. A pending or void top revision therefore hid the approved revision beneath it, and a missing reference let any value through.

- **Fix.** Each date's revisions are now scanned from newest to oldest, and the first `recorded` or `approval_recorded` revision is the reference.
- **Decision.** A void top revision falls back to the approved revision beneath it. This is the stricter choice: it refuses more values, and it matches "the last approved value on an earlier date".
- **Tests.**
  - A pending revision on the reference date does not remove the reference.
  - A void top revision falls back to the approved one.
  - The reviewer's probe is refused `ErrDeviates` both at recording and at approval.

**F2. Quanta and offset lost on a failed start.** The settings record was appended before `SetQuanta` and `SetOffset`. A failure between the two left the next start silently on the old table.

- **Fix.** A settings record whose quanta or offset differs from the previous settings record leaves that value owed until a quanta or offset command follows it. At start, a value that is still owed is applied when the registry differs from it.
- **Unchanged.** A runtime command still clears the owed value, so it survives a restart with unchanged settings.
- **Test.** The test simulates a start that stopped after the settings record. The next start puts the configured table and offset in force, and a further restart writes nothing.

**C3.** `fx.quanta_set` and `fx.offset_set` are recorded in design 4.12 with these properties, as a root-accepted deviation for owner visibility:

- right `administer_installation`, one person (installation configuration);
- hold `refuse`;
- under R7, a quanta change only moves approved versions toward holding with `quantum_mismatch` and never re-rounds issued amounts.

**Recorded deviations.**

- The design's `not_found` is answered as 403 `permission_denied` when the target does not resolve. A missing item named in the body is answered as 422 `invalid_stage`.
- A calendar command carries at most about 370 holidays. Keep `fx_holidays` within that, or add a multi-part calendar command.

**Conditions.**

- **Step 5c.**
  - The observation read shows the R22 reference actually used and the source of the finding.
  - Before `fx_workspaces` goes above 1, repeat the 404-equality and status-exposure checks.
- **Step 6 and later.**
  - Policy request, approval and activation use `approve_fx_changes` and `activate_fx`, and refuse the author and the requester (R12).
  - Snapshot release is gated by R26 and `fx_provider`.

**Result-authority golden.**

- The pending-history, applied-history and ceilings hashes move because of the ten seeded FX grants (five actions for two administrators), as in earlier steps that added seeded grants.
- Checked on `ecdb7755` with the FX seed call removed: the tree reproduces exactly the hashes origin/main itself now produces.
- origin/main at `ecdb7755` fails this test on its own, because the HYB-207 step 6b formula grants were not repinned.
- The new pins include both the formula and the FX grants.

## Step 5c

**Scope.**

- Module list reads, each paged by `after` and `limit` (at most `fx_page`) within one workspace:
  - `Observations`: keys ordered by `source/series/base/quote/date`, each with its cursor, revision count and latest revision;
  - `Fetches`: fetched keys in the same order, each with its cursor, attempt count and latest outcome;
  - `Policies`: ordered by id, each with its attributes, version count and latest version.
- The R22 reference actually used is stored on the revision. `recorded_against` and `approved_against` hold:
  - the source of the finding: `feed_same_key`, `approved_earlier_date` or `none`;
  - the reference key, revision, unit and value;
  - the `bps` and `lookback_days` in force.
  Both are null when no bound applied: feed values, and writes outside the commands.
- The comparison is written in the journal record (`compared`), and a replay keeps the recorded comparison. Before applying a record that carries one, the replay checks it against the registry state at that point in the journal, and refuses the journal as corrupted unless all of the following hold:
  - the comparison is well formed: a known source, `bps` and `lookback_days` within their ranges, and a key, revision, unit and value exactly when the source is not `none`;
  - the revision being recorded or approved is not a feed value;
  - looking up the reference again with the recorded `lookback_days` finds the same source;
  - for `feed_same_key` or `approved_earlier_date`, that lookup finds the same key, revision, unit and value, and the value is within the recorded `bps` of it.

  A journal without comparisons, from before this step, still replays.
- A refused deviation returns `fx.Deviation`, which still matches `ErrDeviates`. The `fx_finding` log line now names its source.
- Server reads, all under `administer_installation` on `x-reads`, and answering 503 `dependency_unavailable` after `Failed()`:
  - `GET /fx/observations`, `/fx/fetches` and `/fx/policies` (paged; `next` is the last cursor or id when the page is full);
  - `GET /fx/observations/{source}/{series}/{base}/{quote}/{date}`.

**Recorded deviation.** The single-key read moves from query parameters on `/fx/observations` (step 5a) to the path form, so that `/fx/observations` can be the paged list the design names. No client used the query form. The design's `{key}` is written out as five path segments, because identifiers may contain `:`, `.` and `-`, and only `/` separates them unambiguously.

**Tenant.** The checks were repeated with `fx_workspaces` at 2 and another workspace holding an observation, a fetch attempt and a policy:

- another workspace's policy and observation key answer byte-identically to missing ones (404 `unsupported_command`, request id aside);
- the list reads do not show another workspace's items;
- status counts only the session workspace's keys and policies;
- a member is refused 403, and a `workspace` parameter is refused 422;
- a restart reproduces each read byte for byte.

**Checks.** Author:

- gofmt, vet, build, linux/386 build, linux/386 vet of `modules/fx`. The linux/386 vet of the server fails on origin/main itself, in the HYB-207 file `formulajournal_size_test.go` (`1 << 40` overflows int).
- `-race` on `modules/fx`, `modules/fxsim` and the server FX tests.
- Server `-run 'FX|OpenAPI|SourceRules|Literal|Catalogue|ResultAuthority|Hold'`.
- 55 hand mutants: 44 over the list ordering, cursors, limits and truncation, the latest items and counts, the reference source, key and bound, the copies, replay and its validation, the stored comparisons, the next cursor, `fxIntact` on each new route and the logged source, and 11 over the replay lookup. All are killed.

**Residuals.**

- Bounded records written under step 5b read back with null `recorded_against` and `approved_against`. Step 5b never reached a real installation, so this affects only development data.
- Each list page scans and sorts the workspace's keys, which is O(keys log keys) and bounded by `Limits.Keys`. If `Limits.Keys` rises substantially, replace the scan with a sorted index.

## Step 5c review outcome

**Verdict.** APPROVE WITH CONDITIONS. Both conditions are met in this step.

- **Replay lookup.** The root chose a lookup over rewording the claim. Replay now refuses a comparison that is well formed but false, as described in the scope above.
  - Tests: a false value, unit, revision, key, source, look-back or bound is refused at start; a comparison on a feed value is refused; the legitimate journal replays; a journal with every comparison removed replays, with null comparisons.
  - Eleven mutants over the lookup are killed.
- **Documentation.** The replay claim now states exactly what replay checks, and the residuals are recorded above.

## Step 6

**Scope.**

- Module (`modules/fx/feed.go`):
  - `SetFeedPlan` stores one fetch plan per workspace: `source`, `series`, an existing calendar of the workspace, and 1 to 100 distinct `BASE/QUOTE` pairs. It is journaled as `feed_plan`, an identical plan writes nothing, and replay restores it.
  - `Due` lists the planned keys for each business day of the plan's calendar, from today − `fx_fetch_lookback_days` to today, with today taken in `fx_offset_minutes`. A key is listed when it has no `fetched` attempt, fewer than `fx_attempts` attempts, and its last attempt is at least `fx_fetch_backoff_minutes` old. A top calendar revision that is not approved lists nothing.
  - `Plan`, `Planned` and `Today` are read helpers.
- Commands, both under `maintain_fx_rates` with trust hold `refuse`, so the trust-hold rows rise from 348 to 350:
  - `fx.feed_configure` (`source`, `series`, `calendar`, `pairs`) refuses more pairs than `fx_fetch_pairs`.
  - `fx.feed_run` wakes the loop. It is refused `prerequisite_failed` when `fx_provider` is `off`.
- Server loop (`apps/api/server/fxfetch.go`):
  - Every `fx_fetch_interval_minutes`, and on `fx.feed_run`, when `fx_provider` is `synthetic`, the loop creates for each planned workspace one job `fx-fetch:<workspace>:<sequence>` of kind `fx_fetch` (`PerType` 1, `PerWorkspace` 1, `Batch` 1, repeatable tasks, at most the jobs task limit per job).
  - No second job is created in a workspace while its job is open.
  - The worker leases under the domain lock, calls the provider outside it with `fx_fetch_timeout_seconds`, then under the lock extends the lease and records the outcome as `system:fx-fetch` with reason `scheduled_fetch`.
  - A lost or expired lease records nothing, and the repeatable task is leased again.
  - A `not_published` answer for today completes the task without recording, so the key is due again at the next interval.
  - A task whose key is unknown, for example after a restart, fails `request_lost`. A refused record fails `not_recorded`.
  - Appends are paced at about 70 per second.
- Settings:
  - `fx_provider` (`off` or `synthetic`, default `off`): written in the journal's settings record, shown on the status read, and refused with `ErrConfig` unless the installation is a sample installation (step 5 condition).
  - `fx_fetch_interval_minutes` (15 to 1,440, default 60), `fx_fetch_backoff_minutes` (1 to 1,440, default 30), `fx_fetch_pairs` (1 to 100, default 20) and `fx_fetch_timeout_seconds` (1 to 300, default 30).
  - fxsim is constructed only when `fx_provider` is `synthetic`.
- Rights, seed grants and the result-authority golden are unchanged.

**Step 6 conditions from earlier reviews.**

- Met:
  - fxsim is constructed only for `synthetic`;
  - only `Fetch` output reaches `RecordFetchOutcome`;
  - the provider's error text is never logged, only the fixed failure kind;
  - each call has a deadline;
  - the FX fetch path's imports are scanned, transitively through in-repository packages, for network and process imports;
  - the lock is never held while waiting on the provider;
  - appends are paced at about 70 per second.
- Not in this step, carried to step 7:
  - Policy request, approval and activation (R12, under `approve_fx_changes` and `activate_fx`, refusing the author and the requester) are step 7 commands.
  - The snapshot release gate (R26 and `fx_provider`) belongs to `fx.snapshot_release`, which step 7 adds.
  - Neither command exists yet, so neither gate is weakened.

**Tests.** The server tests use fxsim through a shim that shifts dates by 637 days (91 weeks), because the fixture covers 2025-01 to 2025-03 and the test clock is in 2026-11. They cover:

- tasks only for business days that are due, then none once fetched;
- no second job while one is open;
- every fxsim fault recorded as its outcome;
- `not_published` today not recorded, and on an earlier day recorded;
- the backoff edge;
- a lost lease recording nothing and then retried;
- an unknown task;
- a failing append;
- another workspace's plan fetched only into that workspace;
- a stalled provider recorded as `timeout` at the deadline;
- `fx_provider` `off` creating nothing;
- the sample-only gate both ways;
- the provider in the status and the settings record;
- the command refusals and the wake.

## Step 6 review outcome

**Verdict.** APPROVE WITH CONDITIONS. The pre-merge condition and the cheap test are taken in this step.

- **Pre-merge.** A stored fetch plan with more pairs than `fx_fetch_pairs` refuses start with `ErrConfig` naming `fx_fetch_pairs`, as other limits lowered below stored usage do. `Due` no longer truncates the plan. Tests: an equal limit starts, and a lower limit is refused. Two mutants over the refusal are killed.
- **Interval goroutine.** A test starts `runFXFetch`, wakes it through `fx.feed_run`, and waits for the round to record both due keys under `-race`. The ticker interval itself, at least 15 minutes, is not waited for.

**Notes.**

- The `fetch.keys` entries of jobs that end with tasks never leased are not deleted. They are bounded by the jobs task limit per round. Clean them up when a job becomes terminal in a later step.
- A record refused after its key entry was deleted fails `request_lost`, and the key is listed again at the next schedule.
- `fx.feed_run` records nothing, but it is a mutating command with a rationale and step-up.
- Revision 1 of a fetched value is usable without approval. This is safe only while the provider is `synthetic`, which is admitted only in a sample installation.

**Conditions for step 7.**

- **R26 gate.** `fx.snapshot_release` of a billing or accounting snapshot is refused `unsupported_capability` unless `fx_provider` is `synthetic` or `fx_owner_decisions` is `named`. Test both values and the sample-only coupling.
- **Fetched revisions.** Snapshot resolution treats a fetched revision 2 or later in `awaiting_approval` as holding, and keeps a recorded revision 1 usable under `synthetic` only.
- **Real providers.** Any real provider is its own gated decision with an R22 re-review, not a third `fx_provider` value.

## Step 7a: policy approval and the FX approval stages

**Split.** The design splits step 7 into 7a (policy) and 7b (snapshot). This change is 7a. Step 7b covers snapshot prepare, request, approve, reject, release, withdraw and check, the `snapshot_mixed_target` refusal, the R26 release gate with `fx_owner_decisions`, and the fetched-revision resolution rule.

**Approvals public contract (reviewed as such).** The changes to `modules/approvals` are:

- `types.go`: the constants `StageFXPolicy` (`fx_policy_approval`) and `StageFXSnapshot` (`fx_snapshot_approval`). Both are added to the closed `stages` map, and the new map `exactRequired` names `rule` and `fx` for them.
- `admin.go` `policyForm`: a policy of a stage in `exactRequired` must require exactly that one digest. Every other stage still requires `result`.
- `forms_test.go`: one new test. It accepts `[rule]` and `[fx]`, and refuses `result`, extra digests and the other stage's digest. The four existing stages keep their `result` rule.

No digest kind, subject, execution or other command changes. After the rebase onto HYB-207 step 8, `stages` holds `StageFormula` and both FX stages. The stage dispatch keeps the formula and FX entries side by side, and the formula stage keeps its exact `input,result,rule` rule.

**Stage commands.** The stage-parameterised policy and authority commands gain two stages. The policy commands are `fx_policy_approval_policy.*` and `fx_snapshot_approval_policy.*`. The authority commands are `fx_policy_approval_authority.*` and `fx_snapshot_approval_authority.*`, with the identifier prefixes `fx-policy-limit-` and `fx-snapshot-limit-`.

- `financialPolicySpecForStage` refuses any `required` for these stages other than exactly `rule` or `fx`.
- These two stages are not seeded. Their first proposal may therefore be revision 1 when no policy exists. Seeded stages keep the revision rule they have today.
- As today, these commands are sample-only.

**Module.**

- `RecordPolicyRequest` and `ResetPolicyRequest` journal `approval_request` and `approval_reset`. A version holds at most one recorded request, and `maxRequests` (100) bounds how many it may have had.
- `RecordPolicyApproval` refuses a reference other than the recorded request.
- `VersionView` gains `request` and `requests` (additive read members).

**Server flow.** The new file `fxapproval.go` holds the flow:

- **Request.** `fx.policy_request_approval` (`author_fx_policies`) needs the stage policy with exactly `[rule]` and the R14 top limit in the policy's target currency. The subject is target `fxpv-`, author the version author, and digest `rule` the version digest. A recorded request that is not live and pending is reset by a journaled `approval_reset` before the new request; this includes one lost at restart (R21). An identical repeat records nothing.
- **Approve and reject.** `fx.policy_approve` and `fx.policy_reject` (`approve_fx_changes`) refuse the author and the requester. `approvals.Decide` applies the authority check.
- **Activate.** `fx.policy_activate` (`activate_fx`) refuses the author and the requester, a request that is not approved, and a subject whose digest, target, author or currency differs from the version. It then runs `approvals.Execute`, journals the approval and reports the outcome. If the append fails after execution, the outcome is reported `failed` (`external_error`) and the FX journal fails, so writes answer 503. The approval is consumed.
- **Actors.** Every approvals actor is the session user as `human`. A test pins this in the source, and another shows that the registry refuses assistant and system actors on an FX request.

**Rights and hold rows.** The fx command count is now 16. There are 14 new hold rows, and the total moves from 359 (main after HYB-207 step 8) to 373:

- **Allowed:** `fx.policy_reject` and the two authority revocations.
- **Refused:** the rest.
- **Reads:** the stage reads pass a hold, as the other stage reads do.

**Acceptance covered by tests (7a).** Each item is tested.

- Existing stage policies are unchanged.
- No stage policy refuses.
- A required other than exactly `[rule]` or `[fx]` is refused at proposal, in the module and by the command.
- No authority, and an authority in another currency, refuse.
- A member without the right is refused.
- Author, requester, assistant and system actors are refused.
- An authority below the R14 amount is refused.
- A tampered digest is refused at request, approval and activation.
- Activation is refused before approval, and by the author or the requester.
- Each target executes once: a second activation and a direct second `Execute` are refused. A later version activates after an earlier one.
- An approved subject with another rule digest is refused at activation, and nothing is journaled.
- An append failure after execution reports `failed`, and writes then answer 503.
- After a restart, an approval of the lost request is refused, and the next request journals `approval_reset`.
- A rejection is followed by a reset and a new request.

**Residuals.**

- `fxTopLimit` repeats the top-limit selection that HYB-207 step 8 adds for formulas. Unify them after both merge.
- If `ErrNotRecorded` occurs after execution (the journal reserve), the outcome is reported `failed` without failing the journal. The same activator can retry once room exists, because the approvals registry allows failed to succeeded once.
- The policy read has no `viewer_may_approve` yet (step 10).

**Hand mutants (7a).** Ten of 14 are killed. Each of the four survivors is a guard that another layer also enforces:

| Survivor | Guarded by |
| --- | --- |
| The exact `required` check in `financialPolicySpecForStage` | `modules/approvals` `policyForm` refuses the same proposal. |
| The subject digest check in `current()` before activation | `approvals.Execute` refuses `subject_changed`, which maps to the same `evidence_stale`. |
| The currency filter in `fxTopLimit` | `CheckAuthorityCoverage` fails for an authority in another currency. |
| The recheck of the stage policy's `Required` at request | `policyForm` already guarantees exactly `[rule]` for this stage. |

## Step 7a review outcome

**Verdict.** APPROVE WITH CONDITIONS. No stage can satisfy another stage's policy or authority.

**Taken in this step.**

- **Re-request (root's choice).** A re-request that resets the FX record first withdraws the old approvals request, as HYB-207 step 8's formula supersede does.
- **Who withdraws.** The superseding withdrawal is performed by the system, not by the requester. `approvals.Withdraw` accepts only the requester as actor, so the actor comes from HYB-207's `supersedingWithdrawer` in `formulaapproval.go`, and the registry records the original requester as `ended_by`. An audit read must not present this as the requester's act; it must present it as a system withdrawal caused by the re-request. The FX policy read shows only the module's request record, so it shows no `ended_by` today.
- **Who may re-request.** While the old request is live (pending or approved), only its requester may re-request. Any other holder is refused with `invalid_stage` and nothing is journaled. Once the request has ended (rejected, withdrawn, superseded, or lost at restart), any holder of `author_fx_policies` may request.
- **Test.** The old request reads `withdrawn`, with `ended_by` the original requester as above. Another holder cannot displace a pending or an approved request. After a rejection another holder may request.

**Residuals.**

- The FX policy and snapshot authority bindings are installation-global server maps, as for the other stages. They need per-workspace bindings before `fx_workspaces` exceeds 1.
- Unify `fxTopLimit` with HYB-207's formula top-limit code once both have merged.
## Step 7b: snapshot approval and release

**Scope.** 7b is stacked on 7a. It adds snapshot prepare, check, request, approve, reject, release and withdraw, together with the R13 refusal of mixed snapshots and the R26 release gate. It also covers the condition from the step 6 review on fetched revisions.

**Module (`modules/fx`).**

- `Snapshot` gains `request` and `requests` (additive read members). `copySnapshot` copies the request.
- `RecordSnapshotRequest` and `ResetSnapshotRequest` journal `approval_request` and `approval_reset` with `number` 0, which marks a snapshot. Replay dispatches on that number.
- `ReleaseSnapshot` refuses a reference other than the recorded request. It already refused the preparer.
- `Check` re-resolves a snapshot that is not withdrawn against current facts and stores nothing. `Recheck` stays limited to `recheck_pending`.

**Settings.** `fx_owner_decisions` takes `pending` (the default) or `named`, and any other value refuses start. No flag or command sets it: only the settings value does, and the product never sets `named` (R26).

**Commands.** The flow lives in the new file `fxsnapshot.go`. It shares the request, decide and execute steps with 7a through `fxSubject`, which is a refactor of `fxapproval.go`. The 7a review conditions therefore apply to snapshots too: while a request is live, only its requester may re-request, and the superseded request is withdrawn through `supersedingWithdrawer`.

| Command | Right | Trust hold |
| --- | --- | --- |
| `fx.snapshot_prepare` | `author_fx_policies` | refused |
| `fx.snapshot_check` | `author_fx_policies` | refused |
| `fx.snapshot_request_approval` | `author_fx_policies` | refused |
| `fx.snapshot_approve` | `approve_fx_changes` | refused |
| `fx.snapshot_reject` | `approve_fx_changes` | allowed |
| `fx.snapshot_release` | `activate_fx` | refused |
| `fx.snapshot_withdraw` | `activate_fx` | allowed |

The fx command count is now 23, matching the 4.12 table without `fx.posting_record` (step 9). The hold rows move from 373 to 380.

- **Prepare input (root decision, changeable).** `fx.snapshot_prepare` takes the snapshot identifier and an explicit `needs` list. Each need is `purpose,source,target,customer,contract,date`, and needs are separated by `;`.
  - The need identifier is `n-` plus the first 24 hex of the length-prefixed SHA-256 of those six fields. The offset is `fx_offset_minutes`.
  - Before preparing, the command checks room: `2 KiB + ceil(needs / 250) × 128 KiB` before the reserve.
  - Step 8 adds derivation from a capture scope. This form stays for tests and administrative snapshots until step 8 decides otherwise.
- **Subject.** Stage `fx_snapshot_approval`, target `fxsn-`, author the preparer, digest `{fx: content digest}`. The amount is the R14 top limit in the target currency.
- **Mixed snapshots.** A snapshot with more than one purpose or target currency is refused at request with `prerequisite_failed` and logs the finding `snapshot_mixed_target`. The design's bare refusal codes have no dedicated code for it.
- **R26.** A `billing` or `accounting` snapshot cannot be released unless `fx_provider` is `synthetic` or `fx_owner_decisions` is `named`; otherwise release answers `unsupported_capability`. A `display` snapshot is not gated.
- **Fetched revisions.**
  - A fetched revision 2 or later is recorded as `awaiting_approval`, and resolution holds on it with `awaiting_approval`. A module test now pins this.
  - A recorded, unapproved fetched revision 1 can be used only while `fx_provider` is `synthetic`. Otherwise both request and release refuse with `prerequisite_failed` and log the finding `unapproved_feed_rate`. Preparing such a snapshot is still allowed, so the prepared snapshot can be inspected.
  - This is a server gate, not a resolver change. Stored snapshot digests and their replay therefore do not depend on the provider.

**Acceptance covered by tests (7b).** Each item is tested.

- Malformed needs are refused.
- The needs, their identifiers and the offset are as prepared.
- An unchanged check matches, and a changed check names the need. A withdrawn snapshot refuses check.
- A tampered digest is refused at request.
- The approvals subject has the stage, target, author, `fx` digest, amount and currency above.
- Release is refused before approval.
- The preparer and the requester are refused at approve and at release.
- The release journals the request reference, and a second release is refused.
- Withdraw works.
- Mixed targets and mixed purposes are refused at request, with no request recorded.
- R26, both ways:
  - Under `off` with `pending`, billing and accounting are refused `unsupported_capability` and display is released.
  - Under `off` with `named`, billing is released.
  - Under `synthetic` with `pending`, billing is released.
- The coupling: an `fx_owner_decisions` value other than `pending` or `named` refuses start, and `synthetic` outside a sample installation refuses start.
- A recorded fetched revision 1 is refused at request under `off` and accepted under `synthetic`. At release it is refused while the provider is switched to `off`, and released once it is `synthetic` again.
- The room check refuses a prepare that would enter the reserve.
- A fetched revision 2 awaiting approval holds.
- After a restart, a pending snapshot request is reset by `approval_reset` (number 0).
- An append failure at release reports `failed` and stops writes.
- Request records replay to the same state.

**Hand mutants.** All 15 are killed: the mixed target and mixed purpose checks, the R26 gate, its named, synthetic and purpose conditions, the unapproved feed test at request and at release, the release by the preparer, the setting validation, the module release reference, the single snapshot request, the check of a withdrawn snapshot, the replay dispatch for snapshot requests, and the room check.

**Residuals.**

- Withdrawing a snapshot leaves any live approvals request in place. Release is refused anyway, because the snapshot is no longer `prepared`.
- `fx_owner_decisions` is not yet shown in the status read.

## Step 7b review outcome

**Verdict.** APPROVE WITH CONDITIONS.

**Taken in this step.**

- **Pre-merge.** `fx.snapshot_withdraw` now withdraws the snapshot's approvals request if it is still pending or approved. It runs after the module withdrawal and uses `supersedingWithdrawer`, as in 7a.
  - The withdrawal is the system's act, even though the registry records the original requester as `ended_by`.
  - Test: for both a pending and an approved request, after the snapshot is withdrawn the request reads `withdrawn` and release is refused.
  - Two hand mutants are killed: removing the request withdrawal, and withdrawing only pending requests.
- **Re-request rule for snapshots.** A snapshot-specific test covers the shared rule:
  - while a request is pending or approved, another `author_fx_policies` holder cannot displace it, and nothing is journaled;
  - a re-request by the original requester withdraws the old request, journals `approval_reset` and carries the new top limit;
  - after a rejection, another holder may request.
- **Repeated needs.** No test covered this before. A module test now refuses a repeated need identifier and stores nothing. A server test refuses a repeated `needs` item with `invalid_request` and prepares no snapshot.

**Conditions for step 8.**

- Conversion uses only released snapshots whose purpose equals the conversion purpose.
- **Release basis.** The release record journals the basis of the release: `fx_provider`, `fx_owner_decisions`, and whether an unapproved feed rate was used.
- **Unapproved feed rates.** Conversion refuses a snapshot that uses an unapproved feed rate unless the current provider is `synthetic`.
- **Visibility of `fx_owner_decisions`.** The setting appears in the status read and in the journal settings record before anything can set `named`.

## Step 8a: conversion at capture under schema v9

**Scope.** 8a adds the capture side of billing use: source-currency pricing targets, need derivation, the choice of a released snapshot, conversion after rating, candidate schema `hb_charge_candidate_v9` and the target-currency charge subject. Recheck jobs, stale marks, recheck at execution and re-approval are 8b.

**Attribution (owner-approved).** `attribution` in `approvalnormalized.go` no longer requires the billing profile currency to equal the pricing policy currency. This is the only change in that file; the owner approved it for 8a. The `capture` backstop now carries the currency rule: a cross-currency input without an `FX` binding is refused.

**Candidate.**

- `chargeInput` gains `FX *fxBinding{Snapshot, Digest, ContentDigest}`, and the envelope gains `FXResult *fxCaptureResult{Currency, Total, Charges}`. Both are `omitempty`, so v5 to v8 bytes are unchanged. The members are untagged, like `chargeFormula`.
- **Schema precedence.** `candidateSchema` tests `FX` first, which gives v9. Then come `Formulas` (v8), `CaptureAuthor` (v7), input eligibility (v6) and v5.
- **Formula and FX (HYB-207 9b condition 5).** Root default, changeable: a candidate with both a formula binding and a conversion is refused until a combined schema is designed. `bind` refuses `prerequisite_failed` with `fx_with_formula`, and the `capture` backstop refuses the pair. v9 therefore never drops a formula binding.
- **HYB-205 members** stay refused unless the schema is v10. A v9 input with contract-level members is refused by the existing `ratingMembers` backstop.
- **Capture backstop.** `capture` refuses an input whose billing profile currency differs from its policy currency without an `FX` binding, and an `FX` binding on a same-currency input.

**Pricing target.** `candidatePricingTargets.Current` prices a scope in its source currency.
- The source currency is the single cost currency of the source runs of the scope's capture bindings.
- With no binding it is the billing profile currency, so existing scopes are unchanged.
- With more than one currency the target is invalid.

**Need and snapshot.**

- **Need.** One need per capture: purpose `billing`, source the policy currency, target the billing profile currency, the candidate's customer and contract, and date the usage period's last day (R5). The offset is `fx_offset_minutes`, and the identifier is the 7b need identifier.
- **Choice of snapshot.** Root decision, changeable: the capture does not name a snapshot. Instead, the server binds the single `released` snapshot that holds exactly the derived need and is not mixed.
  - None answers `evidence_stale` with `fx_snapshot_not_released`. This covers no snapshot, one that is withdrawn, stale or `recheck_pending`, and one that misses the need.
  - More than one answers `prerequisite_failed` with `fx_snapshot_ambiguous`.
  - Reason: the capture command's fields are declared in `pricingpolicycommands.go`, outside 8a's files. Naming the snapshot remains possible later as an additive field.
- **Conversion purpose.** Only billing snapshots are used. The need must be held exactly, which carries purpose `billing`, the snapshot must not be mixed, and `ConvertCharges` runs with `use` `billing`.

**Conversion.** Each rated charge becomes one source line of the need, and `ConvertCharges(billing)` converts them. The capture is refused when:
- a line is held (`prerequisite_failed`, `fx_line_held`);
- a line is not `converted`, there is not exactly one group, or the group's source total differs from the rated total (`fx_not_converted`);
- the snapshot or content digest changed (`evidence_stale`).

The candidate records the rated result in the source currency and the conversion with per-line rate references and the group's rounding differences.

**Unapproved feed rates.** Binding and conversion refuse a snapshot that uses an unapproved feed rate unless `fx_provider` is `synthetic` (`prerequisite_failed`, `unapproved_feed_rate`).

**Charge subject.** `financialsubject.go` accepts v9 when the stored schema equals `candidateSchema(in)`.
- It binds the rebuilt input to a snapshot again; a refusal answers `errCandidateConflict`.
- It re-converts with the recorded snapshot and requires the stored conversion.
- The subject amount and currency are the converted total and the target currency.

**Release basis.** The `snapshot_release` journal record carries `basis {fx_provider, fx_owner_decisions, unapproved_feed}`, measured when the release is executed.
- The recorder refuses a release without a basis.
- Replay refuses a basis on any other record.
- Other records keep their bytes.

**`fx_owner_decisions` visibility.** The setting is shown as `owner_decisions` in the status read and in the journal settings record. The pinned settings encoding is updated, so an existing journal appends one new settings record at start.

**Downstream refusal of v9 until wired.**
- Issuance: `financialissuancesource.go:66` requires v7.
- Preservation: `preservationseal.go:17` pins v7.
- Evidence re-render: `chargeRater.Rate` in `evidencerestrict.go` refuses an envelope with `FX` or `FXResult` before any other work.
- The candidate read accepts v9 only with both members, and adds `converted_total`, `converted_currency` and `fx_snapshot`.

**Acceptance covered by tests (`fxcapture_test.go`).**

- **Through the real capture command** (`TestACrossCurrencyCaptureThroughTheCommandGivesAKRWChargeSubject`). The setup is a KRW billing profile with its own capture binding, a USD source-currency pricing policy and the confirmed input review.
  - Before any snapshot is released, the capture is refused `evidence_stale` and nothing is stored.
  - With a released snapshot, it captures v9 with USD 15 converted to KRW 20250.
  - The charge subject is KRW 20250.
  - After the snapshot is withdrawn, the subject answers `errCandidateConflict` and a new capture is refused `evidence_stale`.
- **USD 15 at 1350.** It converts to KRW 20250 under v9 with the recorded snapshot and digests, one group, amount difference 0, and rate references on every line. Re-conversion with the recorded snapshot gives the same result.
- **Schema.** v9 is not read as v5 to v8.
- **Refusals.** Each of these is refused:
  - no released snapshot;
  - a withdrawn snapshot, at capture and at re-conversion;
  - a tampered digest;
  - a held line, with nothing stored;
  - two released snapshots;
  - a snapshot only for another need;
  - formula with FX, at bind and in the backstop;
  - HYB-205 members before v10;
  - an unapproved feed rate outside `synthetic`, at bind and at conversion;
  - no resolver;
  - another workspace;
  - cross-currency without a binding;
  - a binding on a same-currency input;
  - evidence re-render of v9;
  - a v9 read without its conversion.
- **Release basis.** Synthetic with an unapproved feed, and synthetic with approved rates, are both journaled. Replay works after a restart, and a release without a basis is refused.
- **Status.** The status read shows `owner_decisions`.
- **Pricing target.** A KRW profile with a USD source is priced in USD, and an unbound scope falls back to the profile currency.
- **Bytes.** v7 and sample v5 bytes gain no FX member, and the existing v5 and v6 pins pass.

**Hand mutants.**
- Killed: the subject amount, the need match, formula refusal, ambiguity, unapproved feed at bind and at conversion, held line, workspace confinement, source-currency target, capture backstop, formula backstop, v9 schema branch, conversion at capture, evidence refusal, basis required, basis written, unapproved basis bit, read pairing and status member.
- Equivalent, because `ConvertCharges` enforces the same thing: the released-state and need checks inside conversion, and the snapshot digest check before conversion, which the later result digest check also catches.
- Defensive: the rated-total self-check.
- The target-currency subject amount is now killed by the command-level test.

**Deferred to 8b.** Recheck jobs and stale marks at triggers; refusing executions of v9 candidates whose snapshot is `recheck_pending`, `stale` or `withdrawn` (C3, before `approvals.Execute`); restart recreation of recheck jobs; recapture and re-approval (`subject_changed`); and issued documents listed `would_differ`.

## Step 8a review outcome

Independent financial, tenant, public-contract and DBA review of 0c9319d7: APPROVE WITH CONDITIONS, no code correction. Capture and the charge subject convert only with the single released billing snapshot that holds the exact need, re-read by digest and content digest; a withdrawn or ambiguous snapshot fails closed for new captures and existing subjects; issuance, preservation and evidence re-render refuse v9. The owner-approved removal of the attribution currency rule is covered by the capture backstop on every path. v5 and v6 hash pins hold; the new members are omitempty.

Recorded (P1):

- **Target currency.** `pricingpolicy.Target.Currency` is now the source cost currency of the scope's source runs, falling back to the billing-profile currency when the scope has no binding and invalid when the runs carry more than one currency. For same-currency scopes the value is unchanged.
- **Synthetic feed.** `fxFeedTrusted` lets rates from an unapproved feed convert only under the `synthetic` provider; this relies on the R26 sample-only gate, so a non-sample install never runs synthetic.

Public contract: refusal reasons `fx_unavailable`, `fx_with_formula`, `fx_snapshot_ambiguous`, `fx_line_held`, `fx_not_converted` and `fx_unapproved_feed` under `prerequisite_failed`, and `fx_snapshot_not_released` under `evidence_stale` (reasons reach the log only, as in HYB-207 9b); the v9 envelope members `Input.FX` and `FXResult`; the candidate summary members `converted_total`, `converted_currency` and `fx_snapshot`; the journal release `basis`; `fx_owner_decisions` in settings and status.

Conditions for step 8b:

1. A superseding snapshot or rate version marks existing v9 candidates `would_differ` or stale; re-approval uses the same two-person path; the C3 execution check runs at approval and at issuance.
2. On restart the FX journal is restored before candidates are re-judged; a release record without a basis fails closed.
3. `scopeSourceCurrency` is bounded to source runs whose period overlaps the policy's `[From, To]`, with a test that a historic run in another currency does not poison a new period, unless the owner decides to keep the current rule.
4. A capture with many bindings under the domain lock is measured, as for the step 7 performance condition.
5. Hash pins for v7, v8 and v9 envelopes exist before issuance accepts v9; issuance, preservation and evidence re-render accept v9 only through rebind and reconversion, never from the stored result alone.

Conditions for HYB-205 step 7a:

1. The draft and template server path applies the same refusals as `parsePricingSpec`, including the `pool_share` and `basis_fee` refusals from HYB-199 step 7.
2. The pricing target is computed with `scopeSourceCurrency`, the policy currency equals that target currency, and the approve-time comparison uses the same function.
3. The 7a journal records the target from the op, so a restart does not depend on current source runs; the target currency change is documented in the HYB-205 public contract.
4. v10 defines how it combines with v9 and v8; until then combinations stay refused under the precedence v9, v8, v7, v6, v5 with the rating-members backstop.

## Step 8b: recheck jobs, stale marks, the execution check and re-approval

**Scope.** 8b adds the recheck of released snapshots after a triggering write, the snapshot-state check at approval, execution and issuance (C3), the bound-candidate states in the snapshot read, the restart behaviour and the period bound on the source currency. Issuance, preservation and evidence re-render still refuse v9.

**Recheck jobs (`fxrecheck.go`).**

- Kind `fx_recheck` (PerType 1, PerWorkspace 1, Batch 1, worker `system:fx-recheck`, repeatable, not cancellable). The job ID is `fx-recheck:<workspace>:<highest mark>-<sequence>`, with one task per `recheck_pending` snapshot.
- Under the domain lock each task calls `Recheck`, then `ClearRecheck` when the content digest is unchanged or `MarkStale` with the changed needs. Both are journaled under the actor `system:fx-recheck`. A task whose mark is outdated, or whose snapshot is no longer `recheck_pending`, completes as `skipped`.
- The loop starts with the fx fetch worker and is woken after every fx command and every recorded fetch outcome.
- **Root decision, changeable.** A job is created from the current `RecheckPending` list rather than from each triggering journal record. A trigger and a restart therefore follow the same path. After a restart the first round recreates one job for every snapshot still `recheck_pending`.

**Execution check (C3).**

- `fxCandidateUsable` runs inside `financialEvidenceLocked` (`financialsubject.go`). It refuses `evidence_stale` when a v9 candidate's snapshot is not `released`, or when its digest or content digest differs from the binding.
- Every path that leads to `approvals.Execute` or a decision passes through it before the approvals registry is touched:
  - charge request and decision;
  - `currentFinancialChargeLocked`, which covers document, ERP, delivery and the ERP-final upstream check;
  - `currentFinancialFinalLocked`, which covers issuance.
- A refused execution leaves the approval `approved`, and a refused decision leaves the request `pending`.
- A withdrawn snapshot now answers `evidence_stale` instead of 8a's `errCandidateConflict`.

**Re-approval.**

- A recapture binds the new released snapshot and gives a new candidate digest and amount.
- The old approval does not cover the new subject: `CheckCurrent` answers `subject_changed`.
- The old request cannot be rebound to the new candidate (`evidence_stale`).
- A new charge request goes through the same requester and decider path, and the requester cannot decide it. That request supersedes the old approval for the same target.
- Approval of a v9 charge still ends at the preservation and re-render refusal until those accept v9 through rebind and reconversion.

**Snapshot read.** `GET /api/v1/fx/snapshots/{id}` adds `bound_candidates [{id, digest, state}]`, where the state is one of:
- `current`;
- `awaiting_reapproval`, when the snapshot is no longer released with the bound digests;
- `would_differ`, when the candidate also has an approved charge request.

Issuance of v9 is refused, so in 8b "issued" maps to the approved charge. The approved amount and any documents derived from it stay unchanged.

**Restart.**
- `fx-journal` opens before every candidate step in `seed.go`, so snapshot states are restored before any candidate is judged.
- Replay now refuses a `snapshot_release` record without a basis, as well as a basis on any other record.
- Candidates and charge requests are sample memory state that is not persisted. The restart test therefore re-judges a recorded v9 input against the restored registry.

**Source currency (condition 3).** `scopeSourceCurrency` counts only capture bindings whose `[From, To]` overlaps the policy's `[From, To)`. A historic September EUR run no longer affects an October scope. A span over both periods is still invalid.

**Measurement (condition 4).**
- 1,000 capture bindings is the store cap. All of them are in the scope and the period, so each one decodes its source packet.
- Under `s.domain`:
  - `scopeSourceCurrency` takes 22.3 ms per call;
  - a full capture through the command takes 23.1 ms on average.
- With one binding, the same calls take 0.02 ms and 0.83 ms.
- Under `-race`, the 1,000-binding figures are 277 ms and 307 ms.
- These were measured on the MacBook Pro development machine and are not a production benchmark. Caching decoded packets per run would remove the repeated decode if needed.

**Acceptance covered by tests.**
- `fxrecheck_test.go`:
  - `TestARateChangeRefusesExecutionUntilRecaptureAndASeparateReapproval`
  - `TestAPendingDecisionIsRefusedBeforeTheRecheckAndAnOutdatedMarkIsSkipped`
  - `TestAReleaseRecordWithoutItsBasisFailsClosedOnRestart`
  - `TestTheRecheckJobKindRunsOneSystemTaskAtATime`
- `fxcapture_test.go`: `TestAHistoricRunInAnotherCurrencyDoesNotPoisonANewPeriod`.
- `jobsettings_test.go`: the kind count pin is now 7.

**Hand mutants.** All 15 were killed:
- the C3 nil guard, state check and call;
- the clear or stale branch;
- outdated-mark skip and rejected skip;
- scheduling in the drain;
- `would_differ` and the bound state;
- release-basis replay;
- the period filter and both period edges;
- task cleanup;
- the worker start.

**Clear end to end.** It was added after review; see P1 in the step 8b review outcome.

## Step 8b review outcome

Independent financial, tenant, public-contract and DBA review of the 8b wip commit: **APPROVE WITH CONDITIONS**. The full `-race` set passed in 1404 s.

**Findings.**

- **F1: no execution path reaches a stale, withdrawn or `recheck_pending` snapshot.**
  - `fxCandidateUsable` requires `released` and unchanged digests.
  - It runs at the top of `financialEvidenceLocked`, which covers request, decide, prepare, current, document, ERP, deliver, final and issuance.
  - An unchanged recheck returns to `released` only after the system worker verifies it.
- **F2: the job lifecycle is tenant-safe and idempotent.**
  - IDs, tasks and `RecheckPending` are per workspace, and `PerWorkspace` and `PerType` are 1.
  - A changed mark is skipped and rescheduled.
  - A restart rebuilds the jobs from the restored marks.
  - Decisions are journaled as `system:fx-recheck`.
- **F3: `evidence_stale` for a withdrawn snapshot is acceptable and more accurate.** A changed binding still answers conflict.
- **F4: supersession is correct.** The old candidate reads `awaiting_reapproval`, and recapture answers `subject_changed`. `would_differ` is a state label, not a recomputed difference (step 9 S2).
- **F5: timing is acceptable.** `fxBoundCandidates` decodes every candidate on each read, so it is to be measured at 250 subjects (S4).
- **F6: the policy `To` is exclusive.**
  - A policy interval is `[From, To)`: pricingpolicy's `interval` check and its overlap check use `From.Before(To)`.
  - `candidatepricing.go` derives the binding's last day as `To` − 1 day.
  - `fxPeriodOverlaps` keeps its exclusive reading. Boundary cases are added: a binding that starts on the policy's last day counts, and one that starts on the policy's `To` does not.
- **Seal finding: v9 was sealed under the v7 label.** This was a pre-existing 8a defect. 8b fixes it by refusing v9 at the seal.

**P1, resolved.** `TestAnUnchangedRecheckClearsTheMarkAndTheDecisionReachesTheSeal` covers the unchanged-content clear end to end, with no test seam. It uses a genuine sample trigger: an approved customer-level `ended` version effective on the need date, recorded with `fx_offset_minutes` −720 so that its recording date is not after the need date.
- While the mark is pending, execution and decision are refused `evidence_stale` and the bound candidate reads `awaiting_reapproval`.
- The drain answers `cleared`, and the snapshot is `released` again with the same digest and content digest.
- The decision then reaches the seal. It is refused `evidence_stale`, the request stays `pending` with no decision, no bundle is written, and the bound candidate still reads `current`.

**Seal refusal (scope deviation approved by root).**
- `prepareSeal` (`preservationseal.go`) now decodes the envelope schema before anything is kept. It refuses `evidence_stale`, the code issuance uses for v9, unless the schema equals its label `chargeEnvelopeSchema` (`hb_charge_candidate_v7`).
- This is the only change in that file, which is outside the 8b allowed files.
- Until step 9 S1 adds a v9 label and path, a v9 charge cannot be approved.
- **Consequence for v8.** The same rule refuses a v8 (HYB-207 formula) envelope, which was previously sealed under the v7 label in the same way. A formula charge cannot be approved until v8 has its own seal label; that is for HYB-207 to decide.
- `TestAV7EnvelopeStillSealsItsExactBytes` shows that a v7 envelope still seals as one result item labelled v7, with bytes identical to the candidate envelope.
- Seal mutants: all three were killed (the check removed, inverted, and replaced by an empty-schema test).
- Before this fix, the approval reached `approved` and stored the v9 body under the v7 label (`preservationseal.go:17` and `:133`). The step 8a outcome's statement that preservation refuses v9 was true of the label pin only.

**P2, recorded.**
- Replay now refuses any `snapshot_release` record without a basis. An FX journal written before 8a therefore stops the server starting with `ErrConfig`.
- Operator action: reset the sample FX journal. Installs holding pre-8a FX data must not take 8a or 8b.
- Root decision: no such install exists, because FX data is sample-only.

**Public contract.**
- A candidate whose snapshot is withdrawn, stale or `recheck_pending` now answers `evidence_stale` at subject, request, decision and execution, instead of the conflict that 8a returned for a withdrawn snapshot.
- The snapshot read adds `bound_candidates [{id, digest, state}]`, where the state is `current`, `awaiting_reapproval` or `would_differ`.
- New job kind `fx_recheck`, with outcomes `cleared`, `stale` and `skipped`.

**Conditions for step 9.**
- **S1.** Issuance, preservation and re-render accept v9 only through `fxCandidateUsable`, rebind, a reconversion that is DeepEqual to the stored result, and the v7, v8 and v9 pins. The seal accepts v9 only under its own label.
- **S2.** `would_differ` is either a recomputed difference or is named in the read contract as a state label only. Screens must not imply an amount difference that was never computed.
- **S3.** Recheck outcomes show in the job read with their snapshot, and a stuck recheck shows as a hold.
- **S4.** Measure `fxBoundCandidates` and the capture at the 250-subject set.

**Conditions for HYB-205.**
- T1–T4: the step 7a conditions recorded under the step 8a outcome.
- Propose and approve call `scopeSourceCurrency` with the policy's own `From` and `To`.
- **T5.** `fxCandidateUsable` runs before any v10 subject combined with FX is used.

## Step 8b seal re-review outcome

Bounded independent re-review of the seal change (781d19c8): APPROVE, no correction. The schema check is the first statement of `prepareSeal`, before the reconciliation mark, the bundle and the decision, so a refused v8 or v9 envelope writes nothing and leaves the request pending with `evidence_stale`. Refusing v8 is the fail-closed fix: no approval or decision test uses a formula envelope and issuance accepts only v7. The v8 seal label belongs to HYB-207 step 10 and the v9 label to HYB-209 step 9 S1. The `-race` set on Preservation, Seal, Issuance, Financial, FX, Recheck, Evidence, Formula and Charge had zero data races and one failure, `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which fails identically on main because its `engine=` digest depends on the build toolchain; it is tracked as HYB-477 and is not counted as passing. After the rebase onto HYB-205 step 7a, root ran the FX, recheck, seal, pricing, policy, capture and candidate tests without `-race`: every test passed except that same HYB-477 test.

## Step 9 split

The coordinator and root approved this split on 2026-12-05. Each part is one branch and one PR from `origin/main`. Step 9 as one change was estimated at 2,300 to 2,900 lines, well above the design's 900 and the 1,500-line threshold. Design 7.5 gives no step 9 file list, so the lists below are the allowed files. Anything else must be a minimal change, justified in this file.

| Part | Content | Allowed files (all under `apps/api/server` unless noted) | Review class |
| --- | --- | --- | --- |
| 9a | v9 downstream: `fxEnvelope` and v9 in `sealable` with its own label, issuance through `sealedResult`, `Rate` guarded by label and re-rendering by the recorded snapshot, 8b S1 to S4 | `fxcapture.go`, `fxrecheck.go`, `fxreads.go`, `formulacandidate.go` (`sealable`) or a new `fxseal.go`, `preservationseal.go`, `evidencerestrict.go`, `financialissuancesource.go`, their tests, this file | financial, public contract |
| 9b | Correction rate (design 4.6) | correction capture and FX binding files, their tests, this file | financial, tenant |
| 9c | Accounting snapshots and posting intents (design 4.7): `fx_books_currency`, `fx.posting_record`, the posting intent journal record and its pins, `/fx/postings`, command, hold and right pins, and the no-network scan | FX settings, commands, journal and reads files, their tests, this file | financial, tenant, public contract |

**Root decisions for 9b, recorded 2026-12-05.**

1. **Where FX state lives.** A correction capture names the superseded charge request. It rebinds to that request's recorded snapshot under `use=correction`, even when the snapshot is stale or withdrawn. There is no new document type.
2. **Reversal negation** belongs to the issuance-change work, not to step 9, because the server has no credit-note construct. 9b implements the correction rate only. Every reversal or net-zero condition from the step 4 outcome stays refused with `prerequisite_failed` until credit notes are wired, and is listed as a residual. This matches HYB-213's `issuance_unwired`.

## Step 9a: v9 downstream, seal label, re-render and the 8b conditions

### One verified path for v9

- **`fxEnvelope`** (`apps/api/server/fxseal.go:9`) mirrors HYB-207's `formulaEnvelope`:
  - it requires a recorded FX binding and `candidateSchema(in)` v9;
  - it requires `fxCandidateUsable` (`:13`, through the new `candidateFX.current`, `fxcapture.go:100`);
  - it rebinds with `bind`, and the binding must equal the recorded one (`:16`);
  - it re-rates and reconverts with `use=billing`;
  - the re-encoded `chargeEnvelope{v9, in, result, FXResult}` must equal the stored bytes (`:29`).
- **`sealable`** gains the v9 case (`formulacandidate.go:164`). The seal stores the result item under the envelope's own label, `hb_charge_candidate_v9`, through the existing `labelled.Schema` path. v7 and v8 are unchanged.
- **Issuance** shares `sealable` and HYB-207's `sealedResult` without change. A v9 charge passes the issuance gate only through `fxEnvelope` and a sealed result item labelled v9.

### Re-render by the recorded snapshot (decision)

- **`Rate`** (`evidencerestrict.go:93`) refuses in two cases:
  - an FX binding without an FX result, or an FX result without a binding;
  - a formula or FX input under any label other than its own schema (v8 or v9).
- **Recorded conversion.** For v9 it re-rates and then converts through `candidateFX.recorded` (`evidencerestrict.go:136`, `fxcapture.go:157`), never through a rebind.
  - `recorded` converts the recorded snapshot under `use=correction` (`fxcapture.go:179`).
  - It checks the recorded digest and content digest, the snapshot holding the need, and the unapproved-feed rule. The module admits any snapshot that was once released (`admits`, `modules/fx/convert.go`).
  - The `Use` member is then reset to `billing` (`:162`). `ConvertCharges` maps both uses to the `billing` purpose, so the converted figures are identical, and the reset makes the bytes reproduce the stored billing envelope.
- **Why no rebind.** A sealed bundle is historical evidence. After its snapshot is withdrawn or stale it must still reproduce, as with HYB-207 v8 re-render by the recorded revision.
- **Still refused:** a failed FX journal, a missing FX registry or another workspace.

### Issuance chain test: not built; a v9 document is refused before issuance

The v9 issuance chain test (positive case, and withdrawal after final approval) cannot be built on the current code. The document and ERP layer itemizes a candidate from its source-currency rating result:

- `documentCandidateShape` (`financialdocument.go:159`, `:168`, `:177`) requires `result.Currency`, `result.Total` and each line currency to equal the charge subject, which for v9 is the converted target currency and total.
- A v9 charge is therefore refused at the document (`errCandidateInvalid`) and never reaches the final approval or issuance.
- `TestAV9ChargeStopsAtTheDocumentBeforeIssuance` pins this fail-closed behaviour.

Making the document converted-aware is a financial design decision, not a minimal change: choose which line amounts are itemized (converted amounts, fees, or the per-group `Total`) and how the COM08 amount and fee differences appear when the rounded lines do not sum to the group total. Proposed owner: a follow-up step before HYB-209 step 10 screens, with the two issuance chain cases as its acceptance. Until then the issuance gate's v9 path is verified at the seal and by `sealable`.

### S2 to S4

- **S2.** The `/fx/snapshots/{id}` read contract (`fxreads.go:238`) states:
  - `bound_candidates` carry a state label `current`, `awaiting_reapproval` or `would_differ`;
  - `would_differ` only labels an approved candidate whose snapshot is no longer released with the recorded digests;
  - no amount difference is computed.
- **S3, job read.**
  - Recheck tasks are named by their snapshot (`fxrecheck.go:105`).
  - The job read shows a task `outcome` (`cleared`, `stale` or `skipped`) for kinds that opt in (`jobKind.outcomes`, `jobcmds.go:37`; `jobread.go:75`). Only `fx_recheck` opts in, so the checkpoints of other kinds stay unpublished.
  - `jobread.go` and `jobcmds.go` are outside the 9a list. This is the minimal change that puts the outcome into the job read.
- **S3, hold.** The snapshot read gains `recheck` for a `recheck_pending` snapshot (`fxRecheckOf`, `fxrecheck.go:251`). It shows the job and the task state, and the hold `recheck_not_running` when no live pending or leased task covers the snapshot.
- **S4.** `TestBoundCandidatesAndACaptureAtTheTwoHundredFiftySubjectSet` uses one command-captured v9 candidate and 249 copies of its real input and result. On this Mac:
  - `fxBoundCandidates` over 250 took 32 ms;
  - one further capture with the 250 present took 1.4 ms.

  Neither is a concern under the domain lock.

### Tests

All in `apps/api/server/fxseal_test.go` unless noted.

- **`TestAV9ChargeSealsUnderItsLabelAndReproducesByTheRecordedSnapshot`:**
  - the real request and approval seal one result item labelled v9, with bytes equal to the candidate envelope;
  - `sealedResult` answers v9;
  - the bundle reproduces, and still reproduces after the snapshot is withdrawn;
  - without the FX registry it does not reproduce;
  - `Rate` refuses the v7 and v8 labels, a result without a binding, and a binding without a result.
- **`TestTheSealAcceptsAV9EnvelopeOnlyWhenTheCurrentSnapshotReproducesItsBytes`:**
  - the recorded envelope is accepted;
  - refused: the v7, v8, v10 and empty labels, a changed converted total, a trailing byte, another recorded digest, no binding, no FX registry, and a withdrawn snapshot;
  - a decision after withdrawal is `evidence_stale` and writes no bundle.
- **`TestAV9ChargeStopsAtTheDocumentBeforeIssuance`:** see above.
- **`TestARecheckShowsItsSnapshotAndOutcomeAndAHoldWhileNoTaskRuns`:**
  - with no job, the read shows the hold;
  - once scheduled, it shows a pending task and no hold;
  - after the clear, there is no `recheck` member;
  - the job read shows task `krw-snap` with outcome `cleared`.
- **`TestBoundCandidatesAndACaptureAtTheTwoHundredFiftySubjectSet`:** S4.
- **Updated tests:**
  - `TestAnUnchangedRecheckClearsTheMarkAndTheDecisionIsSealed` (`fxrecheck_test.go`, renamed): the decision is now approved and sealed;
  - `TestACrossCurrencyCaptureIsRatedInTheSourceAndConvertedUnderV9` (`fxcapture_test.go`): re-render refuses v9 under the v7 label.
- **v9 bytes** stay pinned by `TestTheV7V8AndV9RecordsKeepTheirPinnedBytes` (HYB-207 step 10).

### Hand mutants

The mutants ran with `-timeout 60s -p 1`. No `.bak` files remained, and the diff showed only the intended change.

**Killed (12):**
- v9 sealable without the check;
- the byte comparison;
- v9 not sealable;
- the `Rate` label guard;
- the FX binding and result pairing;
- `Rate` converting as billing;
- `recorded` keeping the correction `Use`;
- correction requiring `released`;
- the job read hiding the outcome;
- the recheck kind without outcomes;
- the hold never cleared;
- the recheck view for every state.

**Equivalent (4):**
- **The `current` check removed, or `current` always nil.** The billing reconversion requires `released` and the same digest and content digest (`usable` and the digest check in `conversion`).
- **The rebind equality.** `bind` returns the single released snapshot holding the need, and it can differ from the recorded binding only when the recorded snapshot is not released or has other digests, which the reconversion refuses.
- **`fxHolds` in the correction path.** A missing need is `ErrNotFound` in `ConvertCharges`, and a mixed snapshot is never bound at capture.

These checks stay as defence in depth.

### Validation

- gofmt, `go vet`, `linux/386` vet and `git diff --check`: clean.
- **Targeted `-race`** (`FX|Fx|Seal|Issuance|Evidence|Recheck|Job|Formula|Charge|Capture|Preserv|Reproduc`, 623 s): zero data races. The only failure is HYB-477, `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which also fails on main. It is not counted as passing.
- **Guard set** (`TestProposalStoresCoverEveryProposingNamespace|TestOneServerClock|TestIntegrationActorsAndEffectsAreConfined|TestGrantChangesHaveFixedCallSites|SourceRules`): every failure also occurs on main (HYB-479), and 9a adds none.
  - Compared against the then-current `origin/main` (7af37a57). The only differing line is a `seedApprovals` call-site count in `TestGrantChangesHaveFixedCallSites`.
  - That count comes from HYB-215 step 4 merging after this branch's base (ffceea53), not from 9a.

### Not verified

- The v9 issuance chain end to end, blocked at the document as described above.
- The full server suite.
- Memory at 250 subjects; only time was measured.

## Step 9a review outcome

Financial and public-contract review of 5f97ee0e: APPROVE WITH CONDITIONS.

**P1: the equivalence claim for the `current` mutant.** The review held that `fxCandidateUsable` also refuses on `s.fxUnavailable()` and outside the boot workspace, and that `conversion` checks neither. The added test is in place, but the mutant is not killed, and the claim stands on the code:

- **Added test.** `TestAnFXJournalFailureRefusesTheV9SealAndTheIssuanceGate` (`apps/api/server/fxseal_test.go:241`) fails the FX journal through the `fx-append` fault.
  - `sealable` is then false for the v9 envelope.
  - The decision answers `evidence_stale` or 503, and no bundle is written.
- **Why the mutant survives.** `conversion` and `bind` both obtain the registry through `fxCandidates.registry` (`fxcapture.go:80-86`). It refuses on `s.fxUnavailable()` and on any workspace other than the boot workspace, so every `fxEnvelope` path checks both conditions without `current`.
- **Mutant results against the new test:**
  - `current` removed: survives;
  - `current` returning nil: survives;
  - `current` removed together with the `registry` guard: survives, so a further layer also refuses after the journal failure.
- **Classification.** The `current` mutant stays equivalent, now with this test as evidence, and is not moved to killed. `current` remains as defence in depth, matching the S1 wording.

**Residual: `Rate` does not check `fxUnavailable()` itself.** `Rate` is a read. Its v9 path reaches the registry only through `recorded` → `conversion` → `fxCandidates.registry`, which does refuse on a failed journal. `Rate` has no separate check of its own.

**S3 note.**
- Recheck task IDs are now snapshot IDs (`fxrecheck.go:105`). Holders of the job-read right for `fx_recheck` (`maintain_fx_rates`) see them even without an FX read right. They are identifiers, not amounts.
- The `fx_recheck` checkpoint is only ever `cleared`, `stale` or `skipped`:
  - `recheckFXSnapshot` returns only those three values (`fxrecheck.go:123`, `:127`, `:133`, `:139`);
  - the drain completes a task with that value only (`:179`);
  - every other path fails the task with a code and sets no checkpoint (`:168`, `:175`).

**Root decision: step 9d, the converted-currency document.**
- **Order.** 9d comes before the step 10 screens. Its acceptance is the two v9 issuance chain cases: the positive case, and the snapshot withdrawn after the final approval.
- **Until 9d.** v9 stays refused at the document (`TestAV9ChargeStopsAtTheDocumentBeforeIssuance`).
- **9d conditions:**
  1. In `documentCandidateShape`, replace the currency equality with the rule that the itemized lines and the total equal the converted `FXResult`. Never drop the check.
  2. The withdrawn-after-final-approval case refuses `evidence_stale` at the issuance source through `fxEnvelope`.

## Step 9a root acceptance

Root verified the author's correction of P1: `fxCandidates.registry` (`fxcapture.go:80-86`) refuses when `s.fxUnavailable()` or the workspace is not the boot workspace, and both `bind` and `conversion` obtain the registry through it, so the removed `current` check is equivalent on every `fxEnvelope` path. The reviewer's intent, a test that an FX journal failure refuses the v9 seal and the issuance gate, is met by `TestAnFXJournalFailureRefusesTheV9SealAndTheIssuanceGate`; `current` stays as defence in depth.

## Step 9b: the correction rate (design 4.6)

### Design

- **The capture names the superseded request.** `pricing_policy.capture` gains an optional `corrects` member (type ID, `pricingpolicycommands.go:278`). When it is present, `captureGovernedInputLocked` seeds the binding with it (`candidatepricing.go:153`), and `fxCandidates.bind` rebinds to that request's recorded snapshot through `original` instead of searching the released snapshots (`fxcapture.go:114`, `fxcorrection.go:31`).
- **`original`** (`fxcorrection.go:31`) refuses `prerequisite_failed` `fx_correction_unknown` unless all of these hold:
  - the request exists in the same workspace;
  - its candidate reads back with the request's recorded candidate digest;
  - that candidate carries an FX binding;
  - its financial target (`financialSubjectTarget`: workspace, customer, entity, contract, billing profile, provider, account, period, from, to) equals the capture's.
  It returns the original snapshot id, digest and content digest, plus `Corrects`. A chained correction keeps the first snapshot, because each correction copies the binding of the request it corrects.
- **Where FX state lives.** `fxBinding` gains `Corrects` (`fxcapture.go:43`, `omitempty`, so every existing v9 byte is unchanged). The candidate stays v9. The binding, and so the snapshot id, digest and content digest, sit in the envelope, which the subject's `result` digest covers. No digest kind is added (design 6).
- **Conversion use.** `fxUse` (`fxcorrection.go:17`) selects `correction` for a binding with `Corrects` and `billing` otherwise.
  - `convert` uses it at capture, at the request and at the seal, so a correction records `FXResult.Charges.Use` `correction`.
  - `recorded` (re-render) sets `Use` from the same rule, so a sealed correction reproduces its own bytes.
- **Stale or withdrawn snapshots.** `fxCandidateUsable` skips the `released` requirement for a correction binding only (`fxrecheck.go:69`). The digest and content digest checks remain. The module's `admits` still requires a snapshot that was once released.
- **Rebuild check.** `financialEvidenceLocked` seeds the rebuilt input with the recorded `Corrects` (`financialsubject.go:144`), so the rebind through `original` must equal the recorded binding. A changed snapshot id or content digest is refused, as the step 4 condition requires. `fxEnvelope` gets the same result through `bind`.
- **Request and decision gate.** `fxCorrection` (`fxcorrection.go:75`) runs at `financial_charge.request` (`financialcharge.go:79`) and again before the seal at approval (`:123`). It finds the request whose bundle is the current one for the target (`supersededCharge`, `fxcorrection.go:51`). It then refuses in these cases:
  - a `corrects` candidate without a `correction` reason: `prerequisite_failed` `fx_correction_unrequested`;
  - an FX correction with reason `confirmed_in_error` or `wrong_subject`: `prerequisite_failed` `fx_reversal_unwired`;
  - a correction of a converted document whose candidate names no snapshot, or a `corrects` candidate when the current document is not converted: `prerequisite_failed` `fx_correction_unknown`;
  - a `corrects` request that is no longer the current document: `evidence_stale` `fx_correction_not_current`.
  A correction of an unconverted document without `corrects` is unchanged.
- **An unconverted capture naming `corrects`** is refused `prerequisite_failed` `fx_correction_unconverted` (`fxcapture.go:69`).

### Decisions taken by the author (for review)

1. **Reversal reasons.** The server has no credit-note or reversal construct. `confirmed_in_error` and `wrong_subject` withdraw or move the original amounts, so for a converted document they are refused `fx_reversal_unwired` until credit notes are wired. `recalculated` and `wrong_items` produce a replacement document and are admitted.
2. **Whole-document reconversion.** The step 4 condition "only lines with new or changed amounts go through `ConvertCharges(correction)`" assumes a delta document. Here a correction is a full replacement candidate, so all of its lines convert under `correction` at the original snapshot, in one call per document (the step 8 condition). Delta conversion belongs with credit notes.
3. **Refusal reasons are log and test only.** As for the existing FX capture refusals, the HTTP body carries the code without the reason.

### Files outside the 9b list

The 9b list is "correction capture and FX binding files". These files are on those paths:
- `pricingpolicycommands.go`: the capture command definition (one optional field).
- `candidatepricing.go` and `candidatecapture.go`: the capture path.
- `financialcharge.go`: the correction request and decision.
- `financialsubject.go`: the evidence rebuild (one line).
- `fxrecheck.go`: `fxCandidateUsable` (one condition).
- `candidateauthor_test.go`: the changed `captureGovernedInputLocked` signature.

**Public contract.** The optional `corrects` capture member is an additive command-contract change. The 9b review class lists only financial and tenant, so the reviewer should confirm whether a public-contract review is also wanted.

### Residuals

- Reversal and negation, the floor and ceiling net-zero tests, and delta-only conversion wait for credit notes (decisions 1 and 2, root decision 2).
- The snapshot read's `bound_candidates` labels a correction candidate by its snapshot's state (`awaiting_reapproval` or `would_differ`), although the correction deliberately uses that snapshot. A distinct label is a read-contract change and is left to 9c or step 10.
- A converted correction still stops at the document until 9d.

### Tests

`apps/api/server/fxcorrection_test.go`:
- **`TestACorrectionConvertsWithTheOriginalSnapshotAfterItWentStale`** covers the following, in order:
  1. A v9 charge is approved and sealed. Its snapshot then goes stale through a corrected observation and the recheck job.
  2. A plain capture is refused `evidence_stale`.
  3. A capture with `corrects` binds `krw-snap` with the original digests and records `Use` `correction` with the original converted total. Its envelope is sealable, but not with another corrected request, without one, or with another content digest. A malformed `Corrects` id is refused at the candidate store (`errCandidateInvalid`).
  4. Each refusal reason is asserted at `fxCorrection`: unrequested, `confirmed_in_error`, `wrong_subject`. `wrong_items` and `recalculated` pass.
  5. `recalculated` is requested and approved. The bundle supersedes the original with reason `recalculated`, its sealed result is labelled v9, and it still reproduces after the snapshot is withdrawn.
  6. A second correction of the superseded original is refused `evidence_stale` (`fx_correction_not_current`).
  7. A correction of the correction keeps `krw-snap`.
- **`TestACorrectionWithoutAKnownSnapshotIsRefused`** covers:
  - a converted correction whose capture names no snapshot is refused `prerequisite_failed` (`fx_correction_unknown`), while the same candidate is accepted as a plain charge;
  - `corrects` naming an unknown request, a candidate id, or a request of another workspace is refused `fx_correction_unknown`;
  - an unconverted capture naming `corrects` is refused `fx_correction_unconverted`;
  - a correction whose financial target differs from the original's (another customer) is refused `fx_correction_unknown` at `bind`;
  - when the current document's candidate cannot be read, the correction gate refuses `fx_correction_unknown`.

### Hand mutants

The mutants ran with `-timeout 60s -p 1` against `TestACorrection`. Files were restored from memory, no `.bak` files remained, and `git diff --stat` showed only the intended change.

**Killed (14):**
- correction requiring `released`;
- `bind` ignoring `corrects`;
- `fxUse` always `billing`;
- `recorded` resetting to `billing`;
- the rebuild dropping `Corrects`;
- unrequested accepted;
- reversal accepted;
- unknown accepted;
- `original` without the workspace check;
- unconverted correction accepted;
- not-current accepted;
- `original` without the target check;
- `validFXBinding` without the `Corrects` check;
- the superseded read error ignored.

The last four were first blocked by a full disk. After the coordinator freed space, they were re-run: not-current was killed by the existing test, and the other three were killed after the three test cases above were added.

**Equivalent (2):**
- **`original` without the candidate digest check.** `financialRecord` already verifies the envelope hash against the stored digest. A candidate id cannot be recaptured with other bytes (`capture` refuses with `errCandidateConflict`). The request stored `CandidateDigest` only after `financialEvidenceLocked` matched it. The check stays as defence in depth.
- **The decision-time `fxCorrection` removed.** The request-time call refuses the same cases first. A current-document change between request and decision would need a seal on the same target, and that seal's request supersedes the pending one (`modules/approvals/requests.go:114-118`). The pending-state check then refuses before the call. `TestASecondCorrectionRequestSupersedesTheFirstAndOnlyOneSeals` pins this, and the mutant survives it (see the review outcome, P2).

### Validation

- gofmt, `go vet`, `linux/386` vet and `git diff --check`: clean.
- **Targeted `-race`** (`FX|Fx|Seal|Issuance|Evidence|Recheck|Job|Formula|Charge|Capture|Preserv|Reproduc|Correction|Author|Pricing`, 829 s): no data race. The only failure is HYB-477, `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which also fails on main. It is not counted as passing.
- **Guard set:** passes.

### Not verified

- The full server suite.
- A correction through issuance (blocked until 9d).

## Step 9b review outcome

Financial, tenant and public-contract review of 6986fb7d: APPROVE WITH CONDITIONS.

**P2: the decision-time `fxCorrection` mutant (author response: the scenario cannot be reached; the mutant stays equivalent, pending the reviewer's confirmation).**
- **The requested test cannot be built as specified.** `approvals.Request` ends every pending or approved request on the same stage and subject target as `superseded` (`modules/approvals/requests.go:114-118`). C1 and C2 share the financial target, so requesting C2 supersedes C1. C1 and C2 can therefore never be pending together.
- **Observed.** The first version of the test failed at C1's approval with `evidence_stale`, because the state check in `decideFinancialCharge` refuses a request that is no longer pending before `fxCorrection` runs. The same failure made the mutant look killed, so that result was discarded.
- **Added test.** `TestASecondCorrectionRequestSupersedesTheFirstAndOnlyOneSeals` (`apps/api/server/fxcorrection_test.go`) pins the reachable interleaving:
  1. C1 and C2 both capture with `corrects` set to the original.
  2. C1 is requested, then C2. C1 becomes `superseded`.
  3. C1's approval answers `evidence_stale`, and no C1 bundle is written.
  4. C2 is approved and supersedes the original's bundle.
  5. C1 then fails the correction gate with `fx_correction_not_current`.
- **Mutant.** With the decision-time call removed, the mutant survives this test and both earlier tests. The current document for a target can change only through a seal on that target, and that seal needs a newer request on the same target, which supersedes the pending one. The call stays as defence in depth.
- **Effect on the mutant tally.** The decision-time mutant was already listed as equivalent, so the tally is unchanged: 14 killed, 2 equivalent.

**Accepted decisions:** 1 (reversal reasons), 2 (whole-document reconversion) and 3 (refusal reasons in logs and tests only).

**Public contract.** The `corrects` capture member is additive and optional. It is documented the next time the capture fields are documented.

**Voided observations (root decision, built).** The FX module has no void state for a snapshot (`modules/fx/types.go:99-103`). Void is a state of an observation revision (`ObservationVoid`, `types.go:48`), and a void stales snapshots in the same way a corrected observation does.
- **The rule.** `original` refuses `prerequisite_failed` `fx_correction_voided` when any observation revision listed in the original snapshot's `Entry.Observations` is now void (`fxCandidates.unvoided`, `apps/api/server/fxcorrection.go`).
- **The read.** Observation states are read through the usable FX registry (`fxCandidates.registry`). A failed journal or another workspace keeps the existing refusal. A snapshot or observation that cannot be read is refused `fx_correction_unknown`.
- **Approval required.** Only an approved void (`void`) refuses. A void still awaiting its second-person approval (`void_awaiting_approval`) does not refuse, because the two-person rule has not yet made it effective.
- **Corrected observations, by design.** A corrected (non-void) observation still lets a correction carry the original rate forward. That is the purpose of the correction rate (R8): the document is corrected at the rate it was issued with.
- **Test.** `TestACorrectionOfASnapshotWithAVoidedObservationIsRefused`:
  1. A capture with intact observations passes (`krw-intact`).
  2. An approved void of revision 2, which `krw-snap` does not use, does not refuse.
  3. Revision 1, which `krw-snap` uses, is voided. Before the void is approved, a correction still binds.
  4. Once the void is approved, a correction capture is refused `prerequisite_failed` (`fx_correction_voided`).
- **Mutants** (`-timeout 60s -p 1`): 4 killed:
  - the check removed;
  - the void state ignored;
  - any revision of the key treated as used (killed after case 2 was added);
  - an awaiting void refusing.

**Conditions.**
- **R23 with HYB-205 8a.** Either the original's candidate stops counting as live once its request is sealed or superseded, or a `corrects` capture of the current request is exempt. Whichever of 8a and 9b merges second adds two tests:
  - the correction passes the live check;
  - a second capture that is not a correction is still refused.
- **9d.** Decide whether a correction requires an issued original.
- **9c or step 10.** The snapshot read's label for correction candidates.

**Re-validation after the review, rebased on `origin/main` 45b247df (HYB-215 5a):**
- gofmt, `go vet`, `linux/386` vet and `git diff --check`: clean.
- **Targeted `-race`** (`Correction|FX|Seal|Charge|Capture`, 185 s): no data race. The only failure is HYB-477, which also fails on main and is not counted as passing.
- **Guard set:** passes.

**Re-validation after the voided-observation refusal:**
- gofmt, `go vet`, `linux/386` vet and `git diff --check`: clean.
- **Targeted `-race`** (`Correction|FX|Seal|Charge|Capture`, 341 s): no data race. The only failure is HYB-477, which also fails on main and is not counted as passing.
- **Guard set:** passes.

## Step 9b re-review outcome

Bounded independent re-review of 74569d85: APPROVE, no correction. The P2 finding is withdrawn: `approvals.Request` supersedes every pending or approved request on the same financial target and only a charge approval seals an `ft-` target, so at most one request per target is pending and the decision-time `fxCorrection` mutant is equivalent while that invariant holds; the check stays as defence in depth and `TestASecondCorrectionRequestSupersedesTheFirstAndOnlyOneSeals` pins the invariant. The voided-observation refusal is sound and tenant-safe: it runs inside `original` at capture, rebuild and seal, through the boot-workspace FX registry, and sealed corrections re-render through `recorded` without a rebind. Owner-visible residual: a correction sealed before an observation void is approved keeps that rate. HYB-205 step 8a merges after this step and adds the R23 tests (a correction capture passes the live check; a non-correction second capture is refused).

## Step 9d: the converted-currency document

### Document shape

- **`documentBilled`** (`apps/api/server/fxdocument.go`) gives `documentCandidateShape` (`financialdocument.go`) the lines to itemize and the source currency.
  - **Unconverted candidates (v5 to v8).** Unchanged: the rating charges, and the result total must equal the subject amount.
  - **Converted candidates (v9).** Refused unless all of the following hold:
    - the FX binding and `FXResult` are paired, and the label is v9;
    - `FXResult` is in the subject currency, and its total equals the subject amount;
    - the source currency differs from the subject currency;
    - `Use` is `billing` or `correction`, the snapshot is the bound one, and nothing is held;
    - there is exactly one group, in the subject currency, whose `Total` is `FXResult.Total`, whose `Lines` is the line count, and whose `Source` equals the rated total;
    - every converted line is named `charge-N` in rating order, belongs to the group's need, is `converted`, and is in the subject currency.
- **Currency checks are kept.** The organization document, the ERP connection and the subject stay in one currency, which for v9 is the converted currency. The input lines and the rated result must be in the source currency.
- **The sum check is kept.** The itemized lines must still sum exactly to the subject amount.

### Decisions (author, for review)

1. **What a line itemizes.** Each document line's net is the converted line total, `Converted.Total`: the converted amount plus its fee.
   - The group `Total` is authoritative and is the sum of those line totals by construction. `ConvertCharges` sets `Total = Amounts + Fees`, where `Amounts` and `Fees` are the sums of the per-line rounded values (`modules/fx/convert.go`, `group`).
   - The document refuses any candidate whose lines do not sum to the subject amount, which equals `FXResult.Total` and the group `Total`.
2. **The COM08 rounding difference.** `AmountDifference` and `FeeDifference` measure per-line rounding against rounding the total once. They are not an unbilled residual: the billed and approved total is already the per-line sum.
   - **No extra line.** A rounding-difference line would charge the difference twice, so none is added, and nothing is absorbed.
   - **The difference is disclosed:**
     - in the sealed candidate (`FXResult.Charges.Groups`);
     - in the document context header member `fx`: snapshot, digests, use, source currency and total, amounts, `amount_once`, `amount_difference`, fees, `fee_once`, `fee_difference` and total;
     - on each converted row: `source_amount`, `converted_amount` and `fee`.
   - This matches the step 8 condition that differences are explained components, not billed lines.
3. **Document format.** `financialDocumentBasis`, the ERP submission and `hb_issuance_source_v1` are unchanged, so no new document label is needed.
   - The issuance source names the candidate and its digest, and the FX facts are in that sealed candidate.
   - Candidate bytes v5 to v10 are unchanged.
   - **Public-contract change.** The only change is additive: the document context read gains the header member `fx` and the three row members, for converted candidates only. `TestDocumentContextActualMemberProjection` still pins the unconverted header key set.
4. **Does a correction require an issued original? Not enforced: issuance is not wired.** `issuance.Registry.Issue` and `RecordExternal` have no server callers. No document is ever issued, so this rule would refuse every correction, including the 9b tests and the existing preservation correction tests.
   - **Condition for the issuance wiring step.** A correction whose original has no issued document is refused `prerequisite_failed`. Its tests are added in that step.

### Issuance chain

- **`TestAV9ChargeReachesTheIssuanceSourceInTheConvertedCurrency`** (`apps/api/server/fxissuance_test.go`) follows the `formulaIssuanceWorld` pattern:
  1. a USD to KRW v9 charge is approved and sealed;
  2. a KRW document at ERP scale 0 is proposed and confirmed;
  3. the ERP result rows carry the converted line totals;
  4. the result is applied, and the final policy, rights and KRW authority are set;
  5. the final is approved.
  - **Issuance source.** It carries KRW, the converted total as subject amount and net, tax 0, scale 0, and one row per converted line with its converted total.
  - **Document context.** It shows the `fx` header and the per-row source, converted and fee amounts.
- **`TestAV9SnapshotWithdrawnAfterTheFinalApprovalRefusesTheIssuanceSource`:** after the snapshot is withdrawn, `sealable` (through `fxEnvelope`) is false, and the issuance source answers `evidence_stale`.
- **`TestAConvertedDocumentItemizesTheConvertedLinesAndRefusesAnyOtherShape`:** the converted lines are itemized, and each of the following is refused:
  - a subject or connection in the source currency;
  - a missing binding or result, or another label;
  - another converted currency or total;
  - another group total, source, currency or line count, or two groups;
  - another snapshot, held entries, or an unknown use;
  - a missing, extra or renamed line;
  - a line of another need, not converted, or in another currency;
  - lines that miss the total;
  - source lines or a result in the target currency, or a conversion within one currency;
  - a converted total beside the lines.
  A correction conversion is accepted. A consistent per-line fee is itemized inside the line net.
- **`TestAV9ChargeStopsAtTheDocumentBeforeIssuance` is removed,** as condition 4 requires; the positive chain replaces it.

### Hand mutants

The mutants ran with `-timeout 60s -p 1` against the new tests, the document context projection test and the existing document shape tests. Files were restored, no `.bak` files remained, and `git diff --stat` showed only the intended change.

**Killed (25):**
- the unconverted total;
- the unpaired binding and the unpaired result;
- the label;
- the converted currency and the converted total;
- a conversion within one currency;
- the use, snapshot and held checks;
- the line count and the group count;
- the group currency, total, line count and source;
- the line name, need, kind and currency;
- itemizing without the fee;
- the source currency taken from the subject;
- the `fx` header omitted, the row facts omitted, and the header added for unconverted candidates.

Four of these (the unconverted total, the converted total, the conversion within one currency, and the line count) survived the first run. They were killed after the existing document shape tests joined the run and three tamper cases were added.

**Equivalent (1): the issuance source's `sealable` check removed.** The withdrawal is still refused `evidence_stale`. The issuance source first runs `currentFinancialFinalLocked`, which rechecks the charge through `financialFinalSubjectLocked` → `currentFinancialChargeLocked`, and so through `fxCandidateUsable`. This matches HYB-207's "accept any" mutant. The test asserts directly that `fxEnvelope` refuses the withdrawn snapshot, and the check stays as defence in depth.

### Validation

- gofmt, `go vet`, `linux/386` vet and `git diff --check`: clean.
- **Targeted `-race`** (`Document|Issuance|FX|Fx|Seal|Charge|Capture|Correction|Final|Result|ERP|Erp|Formula|Preserv|Reproduc`, 706 s): no data race. The only failure is HYB-477, `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which also fails on main. It is not counted as passing.
- **Guard set:** passes.
## Step 9c: accounting snapshots and posting intents (design 4.7)

### Design

- **`fx_books_currency`** (`settings.go`, flag `-fx-books-currency` in `cmd/hb-api/main.go`). Empty, the default, means off. Otherwise it must be a currency in `fx_currency_quanta`, or start is refused (`fxError`, `fxsettings.go`). It is journaled in the FX settings record as `books_currency` with `omitzero`, so every existing settings record keeps its bytes (the pinned record in `fxjournal_test.go:183` is unchanged).
- **Accounting snapshots** need no new code. `fx.snapshot_prepare` already accepts an explicit `accounting` need, and accounting policy versions already require spread 0 and fee 0 (`modules/fx/registry.go:398`). The snapshot is prepared, approved and released through the same two-person flow and the R26 release gate.
- **`fx.posting_record (document, snapshot)`** (`fxposting.go:106`). Right `activate_fx`, mutating, rationale and step-up as every FX command, trust hold `refuse` with `reasonChange`, declared refusal `evidence_stale`. Under the domain lock, it refuses in this order:
  1. `fx_books_currency` empty: `prerequisite_failed` (`fx_books_currency`).
  2. A recorded intent for the document: the same snapshot answers the recorded intent unchanged (idempotent); another snapshot is `revision_conflict`.
  3. The workspace's intents at `fx_snapshots`: `prerequisite_failed` (`postings`).
  4. The document is the ERP final request id. An unknown id, or one of another workspace, is `invalid_stage` through `fx.ErrNotFound`, byte-identical (tenant rule).
  5. The ERP final gate: `financialIssuanceSourceLocked` with the final's recorded digest. This is the gate the issuance source uses, so the final approval must be approved and current, its decision single, the ERP result applied and the charge and candidate unchanged (`evidence_stale` otherwise).
  6. The snapshot read through the workspace's registry: an unknown or foreign id is `invalid_stage`.
  7. `fxPostingOf` (`fxposting.go:151`): books currency equal to the document currency (`books_currency_is_document_currency`); books quantum scale (1 → 0, 0.1 → 1, …) different from the ERP connection scale `Basis.Scale` (`books_quantum_differs_from_erp_scale`); snapshot not `released` (`snapshot_not_released`); an unapproved feed rate outside a trusted feed (`unapproved_feed_rate`, as at capture); the candidate no longer read back with its digest (`evidence_stale`); the snapshot not holding the document's accounting need (`snapshot_lacks_document_need`); a conversion error, a different digest, more than one group, another currency or a source total other than the document net (`fx_not_converted`); a held line (`accounting_line_held`).
- **The accounting need** is `accounting, <document currency>, <books currency>, <customer>, <contract>, <date>` with the installation offset. The date is the ERP final decision date in `fx_offset_minutes` (`fxPostingDate`, `fxposting.go:228`). See decision 2.
- **Conversion.** One `ConvertCharges(accounting)` call for the whole document. Each ERP row's net, in the document currency, is one line. The intent records per line the ERP line, the source amount (the rated charge before any billing conversion, matched by the ERP economic source line id), the billing net and the accounting `Total`. The header carries the accounting group total, the once-rounded total and their difference (COM08), so the rounding difference is explained and not a line.
- **The intent** `fx_posting_intent_v1` (`fxposting.go:39`): document, final digest, issuance source digest, candidate and digest, snapshot with digest, content digest and need id, source, billing and books currencies, ERP scale, billing and accounting totals, accounting once and difference, state `recorded_not_sent`, and lines `{line, source, billing, accounting}`. Nothing else sends, queues or schedules anything.
- **Journal.** A new FX journal record kind `posting` holds `{actor, reason, posting}` (encoding pinned in `TestThePostingIntentRecordFormatIsPinned`). It is written plain after any owed header, with the FX size, full and reserve bounds and the `fx-append` fault. Its bound is 2 KiB plus 640 bytes per line, as design 4.10 sets for the header and the per-line part. An append failure marks `s.fx.failed`, which `fxUnavailable`, `fxIntact` and the status read honour: every FX command answers `dependency_unavailable` and every FX read `503` until restart. `readFXJournal` admits `posting` only after the settings record, decodes strictly, and `restoreFXPostings` refuses start (`ErrConfig`) on a malformed, unattributed or repeated intent, or one whose snapshot is unknown or has other digests.
- **Read** `GET /api/v1/fx/postings` (`fx.postings`): the session workspace's intents ordered by document, paged with `after` and `limit` (`fx_page`), `next` the last document of a full page, documented in `fxReadPaths` and the OpenAPI `x-reads`. Another workspace's intents never appear; a `workspace` parameter is refused as for every FX read.
- **No call leaves the process.** `fxposting.go` imports no `net` package and names no adapter, connector, egress, send, submit or fetch. `TestThePostingPathImportsNoNetwork` walks its module imports with the fetch-path scan (now `fxNoNetworkWalk`). The positive test replaces `http.DefaultTransport` and the rate provider with doubles that fail the test on any call.

**Pins.** The fx command count is now 24, matching the design 4.12 table with `fx.posting_record` (step 9). The hold rows move from 399 to 400.

### The 9b condition: the correction label

Done here, because the snapshot read is an FX read file of this step. `bound_candidates` labels a correction candidate (its binding names `Corrects`) that is bound with the snapshot's recorded digests `correction_at_recorded_rate`, in any snapshot state (`fxrecheck.go`, documented in `fxReadPaths`). Other candidates keep `current`, `awaiting_reapproval` or `would_differ`. This is an additive value of a read-contract enum.

### Decisions taken by the author (for review)

1. **"ERP final approval executed."** The server never executes the ERP final request with `approvals.Execute`. The issuance source is the only consumer of an approved final, and it checks that the final is approved and current. `fx.posting_record` uses that same gate. Condition: when execution of the ERP final is wired, the posting requires the execution record.
2. **The accounting date** is the ERP final decision date, read from the recorded decision, not from the request. R19 places the accounting rate "at ERP preparation", and the final is the latest recorded point of it. The billing need's period end (`In.To`) was considered: it can lie after the final approval's validity window, so it would not resolve while the final is current.
3. **One intent per document.** The document key is the ERP final request id. A repeat with the same snapshot is idempotent; another snapshot is a conflict. A new accounting rate for an already recorded document waits for the posting change work under HB-24.
4. **One atomic record instead of header plus parts.** A document has at most `financialDocumentLimit` (100) lines, so one intent is at most 66 KiB, far under the journal line limit. One record keeps the intent atomic on restart. The design's 2 KiB header and 640 B per line remain the size bound.
5. **Bound.** The number of intents per workspace reuses `fx_snapshots`, so no new setting is added.
6. **Refusal reasons are log and test only**, as for the FX capture refusals; the HTTP body carries the code.
7. **The ERP source line id** (`fxPostingSources`) repeats the `hb_erp_economic_source_v1` derivation of `financialdocument.go:190`, which this step must not edit while 9d is in review. Condition: consolidate after 9d merges.

### Files outside the 9c list

- `fxrecheck.go`: the correction label (the 9b condition), one case.
- `settings.go` and `cmd/hb-api/main.go`: the setting field, its defaults merge and its flag.
- `trusthold.go` and `trust_hold_test.go`: the hold row and the pinned list and count (399 → 400).
- `fxfetch_test.go`: the import walk extracted into `fxNoNetworkWalk` for reuse; the fetch scan is unchanged.

### Residuals

- Tax is not converted. The intent carries net amounts only; the accounting of tax waits for HB-24.
- A converted (v9) document reaches the posting only after 9d merges. The tests use the unconverted v8 document; the v9 path (source currency different from the billing currency) is covered by the code path but not by a test here. Condition: 9d or step 10 adds a v9 posting test.
- An idempotent repeat answers the recorded intent even after its snapshot was withdrawn. The read shows the intent and its snapshot; whether a withdrawn snapshot voids a recorded intent is left to HB-24.
- Fault-injected append failure is tested; a real disk failure is not.

### Tests

`apps/api/server/fxposting_test.go`:
- **`TestAPostingIntentIsRecordedAfterTheFinalApprovalWithAReleasedAccountingSnapshot`**: failing transport and provider doubles; an unknown snapshot and unknown document `invalid_stage`; a prepared snapshot refused `snapshot_not_released`; a member `permission_denied`; the intent recorded with two lines, USD source and billing, EUR books, scale 2, the final and issuance digests, each line's source equal to the rated charge and the accounting amount converted; an idempotent repeat; another snapshot `revision_conflict`; the read with another workspace's intent hidden (exactly one intent listed), a full page's `next` and an empty page after the last document; the intent restored after restart.
- **`TestAPostingIsRefusedWithoutBooksCurrencyOrWithAQuantumOtherThanTheERPScale`**: books off, books equal to the document currency, and an EUR quantum of 1 against ERP scale 2, each with its reason; nothing kept.
- **`TestAPostingIsRefusedWithoutTheDocumentNeedOrAfterTheSnapshotIsWithdrawn`**: a released accounting snapshot for another date `snapshot_lacks_document_need`; a withdrawn snapshot `snapshot_not_released`.
- **`TestAPostingIsRefusedBeforeTheFinalApproval`**: no final binding, and a final binding of another workspace, both `invalid_stage`.
- **`TestAPostingAppendFailureFailsTheFXJournal`**: an `fx-append` fault answers 503 `dependency_unavailable`, fails the FX journal and keeps nothing; an intent without actor or reason is refused before the append; the read then answers 503.
- **`TestThePostingIntentRecordFormatIsPinned`**: exact bytes, kind and bound; seven malformed intents not restored.
- **`TestAPostingRecordThatIsRepeatedOrNamesAnotherSnapshotIsNotRestored`**: a repeated intent, another snapshot, digest, content digest or workspace not restored.
- **`TestThePostingPathImportsNoNetwork`**, **`TestTheSnapshotReadLabelsACorrectionCandidateByItsRecordedRate`**, **`TestTheBooksCurrencySettingIsOffByDefaultAndJournaledWhenSet`**.
- Pins: `TestFXCommandsCarryTheirRightsHoldRowsAndSeedGrants` (24 commands, `posting_record` `activate_fx` with refusal `evidence_stale`), `TestFXReadsAdmitInstallationAdministratorsOfTheirWorkspaceOnly` (10 routes, `postings` member-refused and `workspace` refused), `TestFXSettingsAtTheirBounds` (unknown and lower-case books currency refused), the trust hold list and count.

### Hand mutants

The mutants ran with `-timeout 60s -p 1` against `TestFXSettingsAtTheirBounds|TestAPosting|TestThePosting|TestTheSnapshotReadLabels|TestTheBooksCurrency|TestFXReadsAdmit`, each after `pgrep -x server.test` was empty. Files were restored by the script, no `.bak` files remained, and `git status` showed only the intended paths.

**Killed (23):**
- books currency off accepted;
- books equal to the document currency accepted;
- the scale comparison ignored;
- an unreleased snapshot accepted;
- the need check removed;
- a conflicting snapshot accepted;
- an idempotent repeat recomputed;
- the read without the workspace filter (killed after the one-intent assertion was added);
- the read ignoring `after`;
- `fxUnavailable` ignoring the posting failure;
- an append failure not failing the journal;
- restore without the digest check;
- restore admitting repeats;
- restore without the validity check;
- the validity check without the line check;
- restore keeping nothing;
- an intent not kept after recording;
- the correction label removed;
- the books setting not validated;
- the books setting not journaled;
- the accounting amount taken from the billing net;
- the final digest dropped;
- an unattributed intent recorded (killed after the unattributed case was added).

Five mutants did not build at first (unused variables). They were rewritten with `&& false` and then killed; they are counted above, and no build failure is counted as killed.

**Equivalent under the test fixture (1):**
- **The line source amount taken from the billing net.** For an unconverted v7 or v8 document, the rated charge and the ERP net of a line are the same amount, so the mutant cannot be told apart. It differs only for a v9 document, which reaches the posting after 9d merges (see the residual on a v9 posting test).

### Validation

- gofmt, `go vet`, `linux/386` vet (server and `cmd`) and `git diff --check`: clean.
- **Targeted `-race`** (`Posting|FX|Fx|Correction|Trust|Snapshot|BooksCurrency` with the guard set, 186 s): passes, no data race. HYB-477 is not in this set.
- **Broad set without `-race`** (`FX|Fx|Trust|Hold|Command|Setting|Posting|OpenAPI|Read|Right|Grant|SourceRules|Correction|Issuance` with the guard set, 864 s): every failure was a 9c pin or reason assertion; those were corrected and their tests re-run passing. The whole set was not re-run after the corrections.

### Not verified

- The full server suite.
- A converted correction through issuance.
- A real fee or a non-zero rounding difference through the HTTP chain. The fixture policy has fee 0 and a single need. The fee case is covered at `documentCandidateShape` with a consistent tampered candidate.

## Step 9d review outcome

Independent financial and public-contract review of 0e9a20d6: APPROVE, no pre-merge correction. Decisions 1 to 4 accepted: the group total is the per-line sum, so the COM08 differences are disclosure only and a difference line would charge twice; the line mapping by rating order is guarded upstream by rebind, re-rate and `fxEnvelope`; the context members are additive and appear only for converted candidates; the issuance source's own `sealable` mutant is equivalent. The requested run passed in full on this base.

| Condition | Step | Requirement |
| --- | --- | --- |
| H1 | 10 or the issuance step | `documentBilled` checks each line `Total = Amount + Fee` and `Amounts + Fees = group Total` locally |
| H2 | 10 | The document context `fx` header shows the applied rate (sales or quoted rate, date used, policy and version, amount mode) |
| I1 | issuance wiring | A correction requires an issued original in the same currency and snapshot lineage |
| I2 | owner or tax review | Whether the FX fee is taxable inside the line net or a separate line |
| I3 | issuance wiring | A non-zero fee through the full HTTP chain |
| I4 | before multiple need dates | Design the multi-group document; refused today |
- A v9 (converted) document through the posting (after 9d).
- The size of an intent at 100 lines (the bound is computed, not exercised).

## Step 9c review outcome

Independent financial, tenant and public-contract review of 9441530a: APPROVE WITH CONDITIONS, nothing blocking. Decision 1 (the issuance-source gate, ERP final approved and its result applied, stands for "ERP final executed"), the per-line conversion and rounding difference, tenant scoping of the command and the paged read, and replay safety are sound. Decisions 2 to 7 are accepted with the conditions below.

| Condition | Step | Requirement |
| --- | --- | --- |
| P1 | owner-visible | The accounting rate date is the ERP final decision date plus offset, not the issue date; move it to the issue date if the owner wants transaction-date semantics tied to issuance |
| P2 | before any send step | A repeat after the snapshot is withdrawn or the final superseded rechecks the snapshot or records why; the postings read labels the snapshot's current state |
| P3 | next change to either file | One shared helper for the ERP line-id derivation (`fxposting.go:91-104`, `financialdocument.go:183-192`) |
| P4 | step 10 | A dedicated bound for postings or the documented reuse of `fx_snapshots`; the postings read labels each line amount's currency for v9 documents |
