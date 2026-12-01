---
type: Design
title: Pinned FOCUS target, provider mappings, SaleCharge, counted runs, manifest links, QA-07 roles, persistence and screens for W-07
description: Records what of W-07 exists after HB-188, HB-182, HYB-185 and HYB-187, and designs a pinned FOCUS subset target with a fixed-version validator and two period pairs, provider mappings with field meanings, SaleCharge as its own model, a checked manifest link, the one counted run per subject and target, a journal, retention, QA-07 role separation, commands and screens as twelve mergeable steps with conservative provisional defaults and the review's conditions.
status: draft
ticket: HYB-189
updated: 2026-12-01
---

# 1. Facts

Read on 2026-12-01 in `/private/tmp/hyb189` (branch `feat/HYB-189-design`, main `92f58436`).

- **Planning.**
  - `requirements.md:125-137` (HB-07): the received and internal FOCUS versions are separate; billed, effective, list and contracted cost are never mixed with sale; null, not provided and 0 differ; the validator is a fixed-version candidate; SaleCharge is its own model.
  - `work-breakdown.md:99-108` (W-07, QA-07).
  - `detailed-requirements.md` QA-07 (`:439-447`).
  - `provider-profiles.md` "권한 세 단계".
  - `ui-design.md:116`, `:500` (S04, S02).
  - `delivery-plan.md:38-42` (D03, D05, D07).
- **Previous records.** `docs/features/HB-188/{plan,verification}.md`. Deferred: `plan.md:134-136`. Provisional and undecided: `verification.md` "Provisional choices".

## Normalize (`modules/normalize`, HB-188)

- **API.** `DeclareTarget` (`mapping.go:93`), `DeclareMapping` (`:240`), `Revision`/`Latest` (`:273`, `:285`), `Open` (`run.go:75`), `Check` (`:216`), `Close` (`:371`), `Abandon` (`:512`), `Discard` (`:535`), `Run`/`Rows`/`Findings`/`Quarantined` (`read.go:10-108`).
- **Target.** `Target{ID, Fields, CostCurrency, PeriodStart, PeriodEnd}` has one period pair, and no version, source or verification (`types.go:73-79`). Cost kinds are `billed`, `effective`, `list`, `contracted` and `sale`; a target cost is never `sale` (`types.go:51-63`), but a mapping entry may read a sale source (`mapping.go:166`).
- **Mappings.** They are keyed by `{Provider, SourceVersion, Target}` and are installation-wide (`types.go:111-119`).
- **Runs.**
  - `RunSpec.Input{Scope, Period, Manifest}` is a stated number that the module never checks (`types.go:167-171`, `run.go:80`).
  - Verdicts: format `conformant|partial|nonconformant`, billing `ready|not_ready` (`types.go:236-241`).
  - `Limits.Runs` is per workspace. `Limits.Rows` bounds both one run and a workspace's rows (`run.go:149`, `:244`). There is no limit on workspaces.
- **State.** One mutex (`mapping.go:45`, `:63`). Everything is in memory; there is no journal.

## Wired

- **The charge producer is the only caller.**
  - The registry is built at `apps/api/server/approvalnormalized.go:122`.
  - The sample seed declares `synthetic-charge-target` and a mapping (`candidateseed.go:30-57`, limits `:36`).
  - Runs are opened, checked and closed by `assembleSourceLocked` (`candidatesourceflow.go:245-270`). `sourceRun` copies the intake manifest number into `Input.Manifest` (`:172-174`).
- **Capture rechecks at use.**
  - `prepareEvidenceInputLocked` requires a run that is closed, conformant, ready and free of errors and quarantine (`approvalnormalized.go:281-290`).
  - `sourceForRun` → `verifySource` re-reads intake `Status` and `Manifest` and refuses a changed manifest or `OriginalsUnavailable` (`candidatesourceflow.go:281-312`, `:122-144`, `:18`).
  - This covers sample packets only (`p.sources`). It is not a general run-to-manifest link.
- **Evidence.** `evidencelink` reproduces by rebuilding a fresh normalize registry (`modules/evidencelink/reproduce.go:461-486`).
- **Intake (HYB-187).**
  - Manifests carry `OriginalsUnavailable` (`intake/manifest.go:394`, `:433`; `types.go:305-327`).
  - `Linker` (`link.go:30`), with the server linker requiring `Countable` (`apps/api/server/intakelink.go:17-53`).
  - Journal and `Restore` (`intake/journal.go:149`), `MarkUnavailable`/`Reattach` (`:218`, `:247`), `Evict`/`Tombstone` (`retention.go:35`, `:137`).
  - The journal is wired through `appendjournal` (`apps/api/server/intakejournal.go:8-38`).
- **Connectors (HYB-185).** `Countable` comes from `Effective`. Per-kind consumption is an open HYB-460 prerequisite.
- **Onboarding (HB-182).** Roles `setup`, `export_writer` and `collector_reader` (`modules/onboarding/types.go:115-117`), `GrantRole`/`WithdrawRole` (`registry.go:384`, `:414`). No server caller (`grep` on 2026-12-01).
- **FOCUS material in the repository.**
  - `packages/contracts/focus/1.2.json` (30 fields, pinned spec commit `7296e31`) and `1.3.json` (commit `c67b95b`). Both are `profile: synthetic-local-v1` column subsets with checks, used by the Python `focus_local` (`modules/focus_local/contract.py:13`).
  - `packages/contracts/focus_import/versions.json` marks its versions `exploratory-query-only`.
  - `THIRD_PARTY_NOTICES.md:11` and `LICENSING.md:19` record CC BY 4.0 for the FOCUS sample data only. The licence of the specification text is not recorded.
- **Screens.**
  - S04 is served by the Python `/api/local-source-data` (`apps/console/src/modules/sources/pages/source-data/api.ts:103`) and by collected FOCUS (`collected-source-data/`).
  - No screen reads Go normalize runs.

- **Precision profiles differ along the path.**
  - Candidate intake: `synthetic-charge`, 12 integer and 4 fractional digits (`candidateseed.go:18`).
  - Envelopes: 18.9 (`connectorsettings.go:82`).
  - This design's normalize: 18.12.
  - A row must pass every profile on its path. The narrowest one decides, and none of them rounds.

# 2. Decision

- **Extend `modules/normalize`.** Add an embedded contract package `packages/contracts/focus` (`embed.go`, inferred to be feasible beside the JSON). The Python path keeps reading the same files.
- **FOCUS target: a pinned subset, behind a rights review.**
  - Embedding derived spec content is redistribution. The FOCUS target step therefore merges only after a `LICENSING.md` rights review of `packages/contracts/focus`.
  - The target carries version, dataset, spec commit, file digest and the state `unverified_subset`. Its format verdict reads `subset_conformant`, never "FOCUS conformant".
  - Steps that do not need it run first.
- **Two period pairs.** Each row has a billing pair and a charge pair. The charge period lies inside the billing period, and the billing period equals the run's period. A straddle or mismatch is an error row. This is generic and independent of FOCUS.
- **Mappings.**
  - Revisions are declared only by an installation role (`gate.InstallationKind`, as in `inboxcmds.go:169`).
  - A workspace uses a revision only after a two-person adoption in that workspace. `Open` takes the adopted revision, never `Latest`.
  - Entries state meaning, unit, sign and source reference.
  - Real-provider mappings are blocked (D07).
- **SaleCharge is separate.** It has its own target and runs, never feeds a cost target, and is refused by rating.
- **One counted run per subject and target, with two different losses (review B1).**
  - *A newer manifest supersedes for good.* The run becomes `input_superseded`, the pointer clears, and there is no fallback.
  - *An unavailable original is temporary.* HYB-187 marks it after every restart until it is re-attached. The pointer stays, the run stands `originals_unavailable`, and every use is refused until re-attachment clears it.
  - Every consumer rechecks both at the moment of use.
- **Collection link at every use (review B2).** `Open`, `Close` and capture re-run the HYB-187 linker for every linked artifact of the manifest: effective, countable, not stale. Otherwise they refuse with `collection_not_countable`. This does not rely on "no linked manifest can publish" (HYB-187 step 6 residual).
- **Lessons applied up front:**
  - Replay runs under the recorded settings, and uses the recorded link and manifest state, never live intake.
  - Zero means the conservative value.
  - Refusals carry their true reason.
  - Actors come from the session, and approvers are derived on the server.
  - Two-person approval rechecks the proposer's right.
  - Completed facts survive eviction.
- **Alternatives rejected:**
  - Clearing the pointer on `originals_unavailable`, which would wipe every counted run at each restart.
  - Calling the 1.2 JSON "FOCUS 1.2".
  - Keeping one row of a duplicated key (D05).
  - Billing a `partial` run (owner direction).

# 3. Provisional defaults

All are provisional and conservative where undecided, recorded for the owner. Integer settings use `AccessSetting`, where 0 means the conservative value. Strings are flags fixed once the journal holds a run.

| Decision | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| Internal target version and dataset | FOCUS 1.2 column subset, dataset `cost_and_usage`, spec commit `7296e31`, `unverified_subset`; only after the rights review | flag `--normalize-target=focus-1.2` (alternative `focus-1.3`) | HB-07-D; licensing |
| Mapping scope per source | `synthetic-cloud` and `focus-1.2-export`; real providers blocked | constant | D07 |
| Mappings per tenant | revisions declared by the installation role; usable per workspace only after a two-person adoption; `Open` uses the adopted revision | constant | review |
| Precision | normalize input 18.12, intermediate 60, never rounded; a row must also pass the intake and envelope profiles on its path | settings `normalize_input_integer_digits` (1–30), `normalize_input_scale` (0–18) | D03 |
| Partial run billable | no | setting `normalize_partial_billable` = 0 (0–1) | owner 2026-11-29 |
| Duplicate key | every row quarantined; "keep one" is not offered | constant | D05 |
| Expected sums, row reservation, window | expected sums for every mapped cost; rows reserved at `Open`; outside, straddling or undeclared window gives error rows | constant | HB-188 |
| Period pairs | both checked; charge ⊆ billing; billing = run period | constant | HB-188 undecided |
| Which run counts | the first run that is closed, subset- or target-conformant, ready, error-free and quarantine-free, on the latest available manifest with countable links; replacement by two persons | constant | HB-188 undecided |
| Newer manifest | `input_superseded`; the pointer clears; no fallback | constant | review B1 |
| Unavailable original | `originals_unavailable`; the pointer stays; unusable until re-attached | constant | review B1 |
| Limits | runs 1000 per workspace; rows 2000000 per run; rows 20000000 per workspace; workspaces 1000; global rows 200000000, reserved atomically | settings `normalize_runs`, `normalize_run_rows`, `normalize_workspace_rows`, `normalize_workspaces`, `normalize_rows_total` | D02 |
| Retention | counted and referenced runs never evicted; closed runs 3650 days (30–36500); discarded or abandoned 90 days (1–3650); tombstones keep id, digest, verdicts, counts and the counted fact | settings `normalize_retention_days`, `normalize_discarded_days` | D06 |
| QA-07 role periods | setup at most 7 days (1–30); writer until withdrawn; reader 365 days (1–3650); withdrawing setup never withdraws the writer | settings `role_setup_days`, `role_reader_days` | QA-07 |
| QA-07 guidance | storage cost, query cost and expected period are three separate fields per profile, each `unknown` until a real value is recorded | constant | QA-07; D07 |

# 4. Review conditions

The design review approved with conditions. B1 and B2 get a bounded re-review: steps 5 and 6 start only after it.

- **B1, two different losses (step 6).**
  - A newer manifest is permanent: `input_superseded`, the pointer clears.
  - `originals_unavailable` is temporary: the pointer stays and use is refused until re-attachment.
  - Tested by restart, re-attach and use.
- **B2, linker at every use (step 5).** `Open`, `Close` and capture recheck effective, countable and not stale, and refuse with `collection_not_countable`.
- **Non-blocking findings, all applied:**
  - The precision chain (section 1).
  - The FOCUS rights review gate (step 11 and blocked list).
  - QA-07 (step 9): separate cost and period guidance; journaled grants; a sample-seed reader.
  - Mapping tenancy (step 3).
  - Reproduction compatibility (step 11).
  - Replay from recorded link state (step 7).
  - The blocked list and the tests.

# 5. Steps

Each step merges on its own, keeps `go test -race ./...` and `pytest` green, keeps files under 1,500 lines, and records its review in `docs/features/HYB-189/review.md`. Sizes are estimates.

## Step 1. Per-workspace locking, limits as settings, a workspace limit (~650; DBA review)

- **Files.** `modules/normalize` (`run.go`, `mapping.go`, `types.go`, a new `locks.go`), new `apps/api/server/normalizesettings.go`. `approvalnormalized.go:122` and `evidencelink/reproduce.go:461` share one `normalize.Limits`. Tests.
- **Changes.**
  - Mutexes are per workspace; targets and mappings sit under a read-write lock.
  - The new limits are reserved atomically before the workspace lock.
  - Rows are reserved at `Open`.
- **Invariants.** No shared workspace lock; caps hold under concurrency; 0 is the conservative value.

## Step 2. Second period pair and the precision chain (~450; financial review)

- **Files.** `modules/normalize/types.go`, `run.go`, tests.
- **Changes.** `Target` gains `BillingStart`/`BillingEnd` and the period-pair checks.
- **Refusals.** A straddling charge period; a billing period that differs from the run period; a value outside the profile.

## Step 3. Mappings with meaning, installation declaration, workspace adoption (~750; tenant and financial review)

- **Files.** `modules/normalize/mapping.go`, new `adoption.go`, `apps/api/server/normalizemappings.go`, tests.
- **Changes.**
  - `Entry` gains `Meaning`, `Unit`, `Sign` and `SourceRef`.
  - `ProposeAdoption`/`ApproveAdoption(workspace, key, revision)`: the approver differs from the proposer, and the proposer's right is rechecked.
  - `RunSpec.Revision` must equal the workspace's adopted revision.
  - Mapping `synthetic-cloud` is built. `focus-1.2-export` waits for step 11.
- **Refusals.** Declaration outside the installation role; a cost entry without meaning; a sale source into a cost field; an unadopted revision or another workspace's adoption; `Latest` used by `Open`.

## Step 4. SaleCharge model (~600; financial review)

- **Files.** New `modules/normalize/sale.go`, target `sale_charge_v1` (sale amount, currency, seller, buyer, document number, charge period), tests. `approvalnormalized.go` refuses SaleCharge runs.
- **Invariants.**
  - Sale and cost values never cross.
  - Connector kinds `pro_forma` and `distributor_sales` feed SaleCharge only.

## Step 5. Checked links to an intake manifest and its collections (~650; financial and tenant review; re-review)

- **Files.** `modules/normalize` (`Inputs` port: `Manifest`, `Records`, `Links(workspace, subject, number) []LinkState`), `apps/api/server/normalizelink.go`, tests.
- **Changes.**
  - `Open` checks that the manifest is in the same workspace and subject, is the latest, has its originals available, and that `Records` equals `Rows`.
  - For every artifact of the manifest with a collection, `Open` checks that the linker answers effective, countable and not stale.
  - `Check` matches each row key and digest to a manifest record.
  - `Close` and capture re-run all of these.
  - The recorded `LinkState` (manifest number, digests, link answers) is kept on the run.
- **Refusals.** `manifest_not_latest`, `originals_unavailable`, `collection_not_countable`, `record_mismatch`, `subject_mismatch`.

## Step 6. The counted run, supersession and temporary loss (~750; financial review; re-review)

- **Files.** New `modules/normalize/effective.go`, tests. `approvalnormalized.go` captures only the counted, usable run.
- **Changes.**
  - `Effective(workspace, subject, target)` gives the pointer, standings (`counted`, `candidate`, `input_superseded`, `originals_unavailable`, `collection_not_countable`, `partial`, `not_ready`) and `Usable`.
  - The first eligible close sets the pointer. `ProposeReplacement`/`ApproveReplacement` swap whole runs.
  - A newer manifest clears the pointer for good.
  - Unavailable originals, or a link that is no longer countable, keep the pointer with `Usable=false` until the condition is gone. Both are rechecked at each use.
- **Invariants.**
  - At most one counted run per subject and target.
  - A restart never clears a pointer.
  - No use while `Usable` is false.
  - A partial run is never billable at the default.

## Step 7. Normalize journal (~800; DBA and financial review)

- **Files.** New `modules/normalize/journal.go` (`Op`, `Restore`, `Recorder`), `apps/api/server/normalizejournal.go`, tests.
- **Journaled.** A settings record first; targets, mappings, adoptions, runs with their recorded `LinkState`, chunks, closes, pointer moves and tombstones.
- **Replay.** `Open`, `Close` and pointer moves replay from the recorded link and manifest state, never from live intake. After replay, the live checks of steps 5 and 6 compute `Usable`.
- **Refusals.** A corrupt or torn journal, or a missing settings record, gives `ErrConfig`; a changed setting below stored content refuses start.

## Step 8. Retention (~450; financial review)

- **Files.** New `modules/normalize/retention.go`, tests.
- **Changes.** `Evict` keeps counted and referenced runs. Tombstones keep id, digest, verdicts, counts and the counted fact, and recreating the id is refused.

## Step 9. QA-07 role separation per provider (~800; tenant and security review)

- **Files.** New `apps/api/server/onboardingroles.go`, `onboardingjournal.go`, tests. `server.go` builds the onboarding registry. The sample seed grants `collector_reader` to the synthetic binding.
- **Changes.**
  - `setup`, `export_writer` and `collector_reader` are granted and withdrawn per provider connection, with periods.
  - Grants are journaled and replayed.
  - Withdrawing setup leaves the writer active.
  - The collector refuses without a live reader grant, rechecked per call.
  - An unsupported scope gives the alternative path.
  - Each profile carries separate `storage_cost`, `query_cost` and `expected_period` guidance, each `unknown` until recorded.
- **Refusals.** A setup grant past its maximum; another workspace's connection; a grant to an assistant.

## Step 10. Commands, permissions and reads (~900; tenant, security and public-contract review)

- **Files.** New `apps/api/server/normalizecmds.go`, `normalizeread.go`, tests. `modules/auth/types.go` gets new actions `declare_mappings` (installation kind), `adopt_mappings`, `run_normalization`, `replace_normalized_runs` and `administer_source_roles`. Also `openapi.go` and `boundary.go`.
- **Commands.**
  - `mapping_declare`.
  - `mapping_adopt_propose|approve`.
  - `normalization_run` (accepted, with a job id).
  - `normalization_discard`.
  - `normalized_run_replace_propose|approve`.
  - `source_role_grant|withdraw`.
- **Reads.** Targets with their state; adopted revisions; runs, verdicts and pages; the effective run with `Usable` and its reason.
- **Refusals.** Another workspace (404); self-approval; a proposer who lost the right; an API client on an approval; an assistant actor; a stale revision.

## Step 11. FOCUS subset target and fixed-version validator (~850; DBA, financial and licensing review; blocked on the rights review)

- **Files.** New `packages/contracts/focus/embed.go`, `modules/normalize/focus.go` and `validate.go`, mapping `focus-1.2-export`, tests.
- **Changes.**
  - `TargetFromContract` builds the target, refusing unknown types and checks.
  - The validator applies `nonnull_when` and product checks, in exact decimal arithmetic.
  - The verdict names the subset and its digest.
- **Compatibility.** Preserved candidate bundles in v5 and v6 still reproduce: they replay under their recorded `synthetic-charge-target`, and the new target is never applied retroactively.
- **Refusals.** A digest mismatch; an unknown check (refused, not skipped); a target claiming `verified`.

## Step 12. Screens S04 and S02 (~900; ui-designer review; owner screen verification)

- **Files.** New `apps/console/src/modules/sources/pages/normalized-runs/` (S04 Go panel) and `pages/onboarding/SourceRoles.tsx` (S02), API clients, EN/KO/AR copy, tests.
- **S04.**
  - Target state ("FOCUS 1.2 subset, unverified" once step 11 lands); separate format and billing verdicts.
  - Counts that add up to the input; null, not provided and 0 distinct; cost and sale apart.
  - The counted run with `Usable` and its reason, and the superseded runs.
  - The Python S04 stays a separately labelled source.
- **S02.** The three roles with holders, periods and withdrawal effects. Storage cost, query cost and expected period are shown separately, as `unknown` where not recorded.
- **Rules.** `service-screen-style.md`, the terminology guide and `hb-screen-regression`. Synthetic data is labelled.

# 6. Tests

- **Per step.** The literal refusals above, against a second workspace that exists, and every setting at minimum, maximum, out of range and 0.
- **Properties.**
  - Normal + error + quarantine = input rows.
  - At most one counted run per subject and target.
  - Sale and cost never cross.
  - Replay equals live state.
  - Concurrency across workspaces is safe.
- **Reviewer additions.**
  - Restart, re-attach, use: after a restart the counted run is kept but refused (`originals_unavailable`); after re-attachment it is usable again, and the pointer never moved (step 6).
  - Capture after the linked collection becomes non-countable or stale is refused with `collection_not_countable`, and is accepted again once it is countable (step 5).
  - Another tenant's mapping revision cannot be used without this workspace's adoption, and `Open` ignores `Latest` (step 3).
  - Preserved v5 and v6 candidate bytes reproduce after the target change (step 11).
  - Onboarding grants survive a restart; without a reader grant the collector is refused (step 9).
- **Other.**
  - A newer manifest clears the pointer with no fallback.
  - The FOCUS subset fixtures for each `nonnull_when` and product check (step 11).
  - 12-digit decimals kept exactly.
  - A row that passes normalize but fails the narrower intake profile is refused.
  - QA-07: withdrawing setup does not stop the writer.
- **Mutation runs.** Per step, cleaning GOCACHE per batch.
- **Not tested.** Real exports, an upstream FOCUS comparison, other operating systems.

# 7. Out of scope and blocked

- **Blocked on the FOCUS rights review.** Step 11 and `focus-1.2-export` need a `LICENSING.md` rights review of `packages/contracts/focus`, because embedding is redistribution.
- **Blocked on D07 and licensing.** A verified copy of a FOCUS version: an upstream comparison and the specification licence. Until then the target stays `unverified_subset`.
- **Blocked on D07.**
  - Real provider mappings.
  - The real QA-07 storage cost, query cost and expected period values.
- **Blocked on D05.** Keeping one row of a duplicate key; authority between overlapping exports.
- **Blocked on D03.** Final precision and rounding.
- **Blocked on D02.** Final capacities (rows, runs, workspaces).
- **Blocked on HYB-460.** Per-kind consumption of connector collections.
- **HYB-187 residual on linked manifests.** That a linked manifest cannot publish is not relied on. Step 5 rechecks it, and the residual stays open in HYB-462.
- **Blocked on D05 and D07: the Python join.** `focus_import` and `focus_local` stay separate.
- **Blocked on D06.** Final retention.
- **Owner screen verification for step 12.**
- **Out of scope.** Rating changes beyond refusing SaleCharge and unusable runs; deployment.

## Re-review note

The bounded re-review approved B1 and B2. One addition: step 2 already changes `Target`, because it adds the billing period pair and its checks. The v5/v6 reproduction compatibility test therefore runs from step 2, not only from step 11.

## Step 1 implementation

Implemented on branch `feat/HYB-189-step1-locks` from main `cb016a6f`. The independent DBA review is still outstanding.

- **Locks (`modules/normalize/locks.go`).**
  - Each workspace has its own mutex.
  - The registry mutex guards only the workspace map and the clock.
  - Targets and mappings sit under a read-write lock. Revisions and targets do not change once stored, so a run reads its bound revision without that lock.
  - No path holds the registry lock or the definitions lock together with a workspace lock. `Open` binds the revision under a read lock, releases it, reserves, and only then locks the workspace.
- **Limits.**
  - `Limits.Rows` now means rows per run.
  - New `WorkspaceRows`, `Workspaces` and `TotalRows`.
  - `NewRegistry` refuses 0 or a negative value for each limit, and refuses the order unless `Rows <= WorkspaceRows <= TotalRows`.
- **Reservation at `Open`.**
  - `Open` reserves the run's declared rows against the installation counter atomically, before taking the workspace lock. It then reserves them against the workspace under that lock.
  - A `defer` keyed on `kept` gives the reservation back on every refusal, on an identical repeat and on a panic.
  - `Abandon`, `Discard` and a contradiction (`Inconsistent`) give back both reservations.
  - A refused `Open` admits no new workspace. Admission checks `Workspaces` under the registry lock.
- **Settings (`apps/api/server/normalizesettings.go`).**
  - `normalize_runs` (1000), `normalize_run_rows` (2000000), `normalize_workspace_rows` (20000000), `normalize_workspaces` (1000) and `normalize_rows_total` (200000000).
  - Startup refuses `normalize_run_rows` above `normalize_workspace_rows`, and `normalize_workspace_rows` above `normalize_rows_total`.
  - If every setting in the group is 0, the group takes the defaults. A single 0 is out of range and refuses start.
  - Chunks are `ceil(run rows / 1000)`.
  - The charge producer and the evidence reproducer still share the one `normalize.Limits` value (`parts.charges.limits`).
- **Deviations.**
  - `Check` now refuses rows beyond the run's declared rows with `ErrRejected`. Before, it accepted them, and `Close` then answered `rows_differ`. A reservation cannot be exceeded.
  - The workspace limit is checked under the registry lock, not as an atomic counter. A workspace emptied by abandonment still counts until retention (step 8).
  - Time is read before the workspace lock, as in intake. Two concurrent steps on one run may therefore record times in a different order from the order in which they apply.
  - No cached view was introduced, so no cache property test was added.
- **Tests.** `modules/normalize/locks_test.go` covers:
  - limits that are zero or out of order;
  - reservation and release across the workspace and the installation;
  - the workspace cap;
  - release on every refused path, and on a panic, with the lock freed afterwards;
  - one workspace's held lock not blocking another;
  - a `-race` concurrency test across workspaces that samples the installation cap.

  `apps/api/server/normalizesettings_test.go` covers ranges, order, all-zero defaults and wiring. Existing tests were changed for rows being reserved at `Open`.

## Step 1 review carry-forwards

The tenant and financial review approved step 1 with no blocking findings.
- **Deviation 5 (verified).** Reproduction derives the chunk count from the preserved plan's `ChunkRows` (evidencelink/reproduce.go:485). `Limits.Chunks` is only an upper cap, and raising it cannot refuse or change any preserved run.
- **Timestamps.** Time is read before the workspace lock, so timestamps do not order concurrent operations.
- **Empty workspaces.** A workspace emptied by abandonment still counts toward `Workspaces` until step 8.

## Step 2 implementation

Implemented on branch `feat/HYB-189-step2-periods` from main `fdbbf873`. The financial review is still outstanding.

- **Target.** `Target` gains `BillingStart` and `BillingEnd`.
  - Both are set or neither is.
  - Each names a distinct time field that is not one of the charge pair.
  - A billing pair needs a charge pair.
  - The billing pair joins the target fingerprint only when it is declared, so targets without one keep their earlier fingerprint.
- **Mapping.** For a target with a billing pair, a revision must map both billing fields and the charge pair. Otherwise it is refused with `ErrRejected`.
- **Open.** A run on a revision with a billing pair must declare its window, which is the run period. Without one it is refused with `ErrRejected`.
- **Rows.** These checks make a row an error row:
  - a missing billing value: `period_missing`;
  - an inverted billing pair: `period_inverted`;
  - a billing pair that differs from the run window: `billing_period_differs`;
  - a charge period not inside the billing period, whether it straddles a boundary or lies outside: `charge_outside_billing`. This is the provisional, conservative default.

  A value outside the decimal profile still gives `outside_profile`.
- **Zero value.** A target without a billing pair behaves as before.
  - The charge period must lie inside the run window (`outside_window`).
  - A run without a window is `not_ready` (`window_not_declared`).
  - This is the conservative reading of an undeclared billing period: it equals the run period.
  - The sample `synthetic-charge-target` keeps no billing pair, so new rules are not applied retroactively.
- **Encoding.** `BillingStart` and `BillingEnd` carry `json:",omitempty"`.
  - The first full API run without it failed:
    - the v5 and v6 candidate pins;
    - the legacy issuance pin;
    - the new compatibility pins.
  - The cause: `Target` is JSON-encoded into the source fingerprint (`apps/api/server/candidatesource.go:186-190`) and into `inputreview.Snapshot` (`modules/inputreview/comparison.go:27`). The new empty fields changed those bytes.
  - With `omitempty`, a target without a billing pair encodes byte for byte as before. A target with a pair encodes it, so the pair is part of the fingerprint (`TestTheBillingPairEntersTheEncodingOnlyWhenSet`).
  - No other new field is encoded in this step.
- **Compatibility tests.** Digests were taken on main before the change and are pinned:
  - `modules/evidencelink/compat_test.go`: every artifact of the replay-fixture bundle, which also still reproduces.
  - `apps/api/server/normalizecompat_test.go`:
    - the bytes of a v5 candidate envelope;
    - every artifact of a sealed sample charge bundle (v7 candidate), which also still reproduces;
    - the sample target, which has no billing pair.
  - The existing pins pass unchanged:
    - `TestCandidateAuthorPreservesV6Bytes` (v6);
    - `TestCandidateCapturePreservesV5Bytes` (v5);
    - `TestFinancialLegacyIssuanceSerialization`.
  - No pinned expectation was changed.
- **Deviations.**
  - The precision-chain settings (`normalize_input_integer_digits`, `normalize_input_scale`) are not added here. They move to step 7, where the journal's settings record fixes them.
    - The charge producer still uses its one `synthetic-charge` profile (12.4) for intake and normalize. That profile is already the narrowest on the path.
    - A different normalize profile would change the profile recorded with runs, and so needs its own reproduction check.
  - Charge-period containment is a constant, not a setting. It is provisional, and changing it needs a design change.

## Step 2 review carry-forwards

The financial review approved step 2 with no blocking findings. Every encoding of `Target` (the source fingerprint, the comparison, the target digest, reproduction) goes through JSON with `omitempty`, so preserved digests are unchanged. Charge-period containment within the billing period is a provisional constant, listed with the provisional defaults.

## Step 3 implementation

Implemented on branch `feat/HYB-189-step3-mappings` from main `17e4189c`. The tenant and financial reviews are still outstanding.

- **Entries state their meaning (`modules/normalize`).**
  - `Entry` gains `Meaning`, `Unit`, `Sign` (`positive_is_charge` or `positive_is_credit`) and `SourceRef`.
  - All four carry `json:",omitempty"`, so an entry without them encodes as before.
  - `DeclareMapping` refuses a mapped cost entry without a full meaning (`ErrRejected`). It refuses a partial meaning, or a meaning on a missing field (`ErrInvalid`).
  - A sale source into a cost field is still refused.
  - The meaning is part of the revision fingerprint only when it is stated.
- **Recorded revisions.** `DeclareRecordedMapping` accepts only entries that state no meaning. It exists for revisions recorded before meanings:
  - the legacy sample mapping `synthetic-source-v1`;
  - evidence reproduction of preserved bundles, which declares a revision this way when none of its entries states a meaning.
- **Adoption (`adoption.go`).**
  - `ProposeAdoption` and `ApproveAdoption` work per workspace and mapping key.
  - An identical repeat is idempotent, and a competing proposal answers `ErrConflict`.
  - Self-approval is refused.
  - At approval, both the proposer's and the approver's rights are rechecked through the caller's `entitled` function. The function is called outside the workspace lock, and the approval then rechecks that the proposal is unchanged.
  - `Adoption` reads the adopted revision and the pending proposal.
  - `WithdrawAdoption` lets the proposer drop a pending proposal, so a stale proposal cannot block the key. Another person, another revision or another workspace is refused.
  - Guard tests in `modules/normalize/guard_test.go` pin the production callers:
    - `ApproveAdoption`: the server approval in `normalizemappings.go`, the seed in `candidateseed.go`, and `evidencelink/reproduce.go`.
    - `DeclareRecordedMapping`: the seed and the reproducer only.
  - A proposal admits its workspace, so the workspace limit applies at adoption.
- **Open.** `Open` drops the latest-revision rule. It requires `RunSpec.Revision` to equal the workspace's adopted revision, and otherwise refuses with `ErrRejected`. A run opened earlier keeps its revision.
- **Server (`apps/api/server/normalizemappings.go`).**
  - `declareMapping` requires `administer_installation`. It accepts only synthetic keys: source version `synthetic-cloud` and a `sample-provider-*` provider. Real providers, `focus-1.2-export` and the legacy version are refused.
  - `syntheticCloudEntries` builds the `synthetic-cloud` mapping with meanings.
  - Proposal and approval require `publish_inputs` in the boot workspace.
  - The sample seed declares its legacy mapping as recorded and adopts it with `sample-admin` and `sample-admin-2`.
  - The input-review comparison now treats a run as stale against the adopted revision instead of `Latest`.
- **Compatibility.** No pinned expectation changed: v5, v6, legacy issuance and the step 2 compatibility pins all pass. The evidencelink fixtures use recorded declarations and adopt before opening.
- **Deviations.**
  - `declare_mappings` and `adopt_mappings` are not added yet; step 10 adds them with the commands. Until then, declaration uses `administer_installation` and adoption uses `publish_inputs`.
  - The sample seed runs before grants exist, so its adoption uses an entitlement limited to the two sample administrators.
  - Evidence reproduction adopts in its own isolated registry with fixed reproduction actors and an always-true entitlement.
  - Adoption is not journaled yet (step 7).
  - The `synthetic-cloud` mapping is buildable but not seeded.

## Step 4 implementation

Implemented on branch `feat/HYB-189-step4-salecharge` from main `87523212`. The financial review is still outstanding.

- **Model (`modules/normalize/sale.go`).**
  - `Target.Model` is either the zero value (the cost model, as before) or `sale_charge`.
  - In a sale target every cost-kind field must be `sale`. In a cost target none may be.
  - A target that mixes the two, a sale target without a charge period or currency, a sale target with a billing pair, and an unknown model are all refused.
  - `SaleChargeTarget()` declares `sale_charge_v1`. Its fields are sale amount, currency, seller, buyer, document number, and the charge period.
- **Mappings.** An entry's source cost kind must equal the field's cost kind, so a cost source into a sale field, or a sale source into a cost field, is refused (`ErrRejected`). Sale entries need a meaning, like other cost-kind entries.
- **Feeds.** `RunSpec.Feed` names the connector kind that fed the run:
  - `pro_forma` and `distributor_sales` open sale runs only.
  - `provider_original`, or an empty feed, opens cost runs only.
  - A mismatched or unknown feed is refused with `ErrRejected`.
  - The feed is part of the run fingerprint when set.
- **Counting and precision.**
  - A run is bound to one target, so its counts and sums are of one kind. `RunView.Model` names the kind.
  - Sums use the same exact decimal arithmetic and profile as cost runs. In the test, `123456789012.3456 + 0.0001` gives `123456789012.3457`, and a 13-digit amount is an `outside_profile` error row.
  - A column of the other kind is listed as unused and never read.
- **Capture.** `prepareEvidenceInputLocked` refuses any run whose model is not the cost model.
- **Encoding.** `Target.Model`, `RunSpec.Feed` and `RunView.Model` carry `json:",omitempty"`, so cost targets, runs without a feed, and cost run views encode as before. All existing pins pass unchanged.
- **Deviations.**
  - Per-kind consumption of connector collections is still blocked on HYB-460. Here, "per kind" is enforced at run level, through the target model and the run's feed.
  - Nothing yet passes `Feed` from a connector collection. The server only pins the feed names against `connectors.Kind`.
  - Rating has no SaleCharge path, and its refusal is the capture check above.

## Step 4 review carry-forwards

The financial review approved step 4 with no blocking findings.

Conditions for HYB-460, when connectors are wired:
- The server derives `Feed` from the collection's kind and never takes it from the request.
- Connector-fed cost runs require `provider_original` explicitly; an empty feed is not accepted.

Residual (HYB-460 and D07): a pro forma or distributor file uploaded through intake carries no kind. Only the step 3 mapping meanings stop a cost mapping from reading it as cost.

## Step 5 implementation

Implemented on branch `feat/HYB-189-step5-links` from main `877b10b4`. The financial and tenant reviews are still outstanding.

- **Port (`modules/normalize/inputs.go`).**
  - `Inputs.Manifest(subject, number)` returns a `ManifestState`: number, latest number, records, unavailable originals, and one `LinkState` per collection of the manifest's artifacts.
  - `normalize` does not import intake. The registry takes the port once through `UseInputs`.
  - Without a port, `Open` is refused with `inputs_unavailable`, which is the conservative zero value.
- **Checks.** `Open`, `Close` and the new `Recheck` refuse with errors that wrap `ErrRejected`:
  - `subject_mismatch`: the manifest is missing in this workspace and subject, or has another number;
  - `manifest_not_latest`;
  - `originals_unavailable`;
  - `record_mismatch`: the record count differs from the run's rows;
  - `collection_not_countable`: a link is not effective, not countable, or stale;
  - `inputs_unavailable`: the port could not be read.

  A refused `Close` returns the code as its reason, and the run stays open.
- **Lock order.** The port is read with no normalize lock held. `Open` checks for an identical repeat under the workspace lock, releases it, reads the port, and then runs the locked path, which checks for a repeat again. `Close` reads the run's spec, releases the lock, reads the port, and relocks. An identical `Open` repeat, or a `Close` of a run that is no longer open, does not read the port. A test calls back into the registry from inside the port to show that nothing is held.
- **Recorded state.** The run keeps the `ManifestState` from `Open`, and from a successful `Close`, for step 7. `Recorded` reads them. They are not added to `RunView`, so encodings are unchanged.
- **Adapter (`modules/normalizeinputs`).**
  - `Source` reads intake's `Manifest`, `Status.Latest` and the record pages, then each distinct artifact's collection.
  - With a `Link` function, it asks the HYB-187 linker live. Without one, it uses the link state the artifact recorded at registration; evidence reproduction uses this, over its replay intake registry.
- **Server.**
  - `newNormalizedCharges` gives the registry a `Source` over its intake.
  - The live linker is set in `linkIntake` through `chargeLinks` (`apps/api/server/normalizelink.go`). With no linker, a manifest that has a collection is refused.
  - Capture calls `Recheck`, and a refusal there becomes `errCandidateConflict` (409 `evidence_stale`).
- **Tests.** Every refusal, with nothing written; the collection stopping counting between `Open` and `Close`, and after close at use; superseded and unavailable originals against a real intake registry; and a `-race` test of concurrent closes while the link flips. All pins are unchanged.
- **Deviations.**
  - `Check` does not yet match each row key and digest to a manifest record (`record_mismatch` covers the count only). Rows carry no record digest today, and that match needs its own change to the row contract.
  - Two server tests built a run on a manifest that intake never published. That is now refused, so they assert the refusal instead.
  - The evidencelink test fixture can force a manifest state for its two runs on unpublished manifests, which test verification refusals.

## Step 5 review carry-forwards

The financial and tenant review approved step 5 with no blocking findings.

**Prerequisite for steps 6 and 10.** `Check` must match each row's key and digest to a manifest record. This must land before step 6 lets a run count and before step 10 opens runs. Today only the count is checked. The only production caller, the sample path, already compares its rows to the manifest (approvalnormalized.go:315).

**Recorded state in reproduction.** Reproduction uses the recorded link state, which can restore a link that has since stopped counting. The effect stays inside the isolated replay registry and counts nothing.

## Step 6 implementation

Implemented on branch `feat/HYB-189-step6-counted` from main `99dc203d`. The financial review and the bounded B1 re-review are still outstanding.

- **Rows match manifest records, the step 5 prerequisite.**
  - `Row.Digest` (`omitempty`) carries the manifest record digest.
  - The port's `ManifestState.Holds(key, digest)` answers from the manifest's records. `normalizeinputs.Source` builds it from intake's record pages.
  - `Check` refuses the whole chunk with `record_mismatch` (`ErrRecordMismatch`, nothing written) if any row has a key the manifest does not hold, another digest, or no digest.
  - `Close` adds `records_not_covered` to the billing reasons when the distinct keys checked are fewer than the manifest's records, so the run is not ready.
  - The server passes each row's `hb_source_row_v1` digest through `sourcePrepared.digested`. Reproduction attaches the decoded record digests (`withDigests`).
- **The counted run (`modules/normalize/counted.go`).**
  - The pointer is kept per workspace and `CountKey` (provider, scope, period, target). The first eligible `Close` sets it.
  - A run is eligible when it is closed, `conformant` and `ready`, has no error or quarantined row, has every record covered, and passed the close-time input checks. A partial run, a run that is not ready, and a run with a duplicate key (all its rows quarantined) are never counted.
  - A later run on the same manifest stays a `candidate`. `ProposeReplacement`, `ApproveReplacement` and `WithdrawReplacement` swap whole runs: two persons, the proposer's right rechecked, and the inputs rechecked before the swap.
  - A discarded counted run clears the pointer.
  - `Standing` gives `counted`, `candidate`, `input_superseded`, `partial` or `not_ready`.
- **B1.** `Effective` reads the pointer, releases the lock, and reads the port.
  - When the manifest is no longer the latest, the run becomes `input_superseded` for good and the pointer clears. Nothing falls back: an older run's manifest is no longer the latest, so it cannot be opened, closed or proposed. The first eligible close on the new manifest counts.
  - Unavailable originals, a non-countable link, or an unreadable port keep the pointer with `Usable=false` and that standing, until the condition passes.
  - A test against a real intake registry marks the original unavailable, as after a restart; the counted run is kept but unusable. It is then re-attached and used, the link stops and starts counting, and a newer manifest supersedes the run.
- **Capture.** `prepareEvidenceInputLocked` requires `Effective` to name this run, and the run to be usable; otherwise it answers `evidence_stale`. The sample run is counted at seed.
- **Counted conflict.**
  - Each eligible run records a digest of its normal rows: keys, then field, state and text, in key order.
  - When another eligible run closes on the counted run's manifest with a different digest, the key is marked `counted_conflict`. The pointer stays, `Effective` answers `Usable=false`, and capture refuses.
  - The conflict ends in one of three ways: a two-person replacement picks one run; every conflicting run is discarded; or the counted run is discarded, which clears the pointer.
  - A run with identical content changes nothing. A newer manifest's supersession clears the conflict with the pointer.
- **Step 7 condition.** `Effective` is a read, yet it changes state when the counted run's manifest is no longer the latest: it clears the pointer and marks the run superseded (`counted.go`). The step 7 journal must record that change, or rebuild it identically on replay, and the same applies to `counted_conflict`, which is set at close and cleared by replacement or discard.
- **Pins.** All pins are unchanged.
- **Deviations.**
  - A full process restart still loses normalize state, pointers included, until the step 7 journal. Here "restart" is the intake restart, which marks originals unavailable.
  - Tests with duplicate keys now also show `records_not_covered`.
  - Replacement is a module API only. The command arrives in step 10.

## Step 7 implementation

Implemented on branch `feat/HYB-189-step7-journal` from main `6752d7f9`. The DBA and financial reviews are still outstanding.

- **Journal (`modules/normalize/journal.go`).**
  - Every change that succeeds is recorded as an `Op`:
    - settings, targets and mapping declarations (strict or recorded);
    - adoption proposals, approvals and withdrawals;
    - run open, check (rows, and contradictions), close, abandon and discard;
    - supersession by `Effective`;
    - replacement proposals, approvals and withdrawals.
  - The op is written while the workspace or definitions lock is held, so the per-workspace order is exact.
  - The recorder and the replay flag are atomic, so a note never takes the registry lock under a workspace lock.
  - A failed write marks the registry failed. Every later call is then refused (fail closed).
- **Settings.**
  - Each settings record carries the `Limits` and the decimal `ProfileSpec`.
  - Replay runs under the recorded settings, and stored runs keep the profile they were judged under.
  - After replay, `Fits` checks stored content against the current limits, and a shortfall refuses start.
  - A changed setting is recorded once.
  - Targets that exist without a journal record (the server declares its target in the constructor) are recorded after replay. A later replay therefore refuses a target that changed under stored data (`ErrConflict`).
- **Replay.**
  - `Open`, `Close` and replacement approval replay with the `ManifestState` recorded on the op, never live intake. During replay, `Check` skips record matching, because every recorded chunk had passed it live.
  - After a restart, an open run fetches its record matcher live at its next `Check`.
  - `counted_conflict` is rebuilt identically from close order and row content.
  - A supersession made by `Effective` is journaled and replayed as `supersede`.
  - The cross-workspace caps (`TotalRows`, `Workspaces`) are not enforced during replay, because ops in different workspaces may be recorded in an order other than the one in which they applied. `Fits` checks them afterwards.
- **Damage.** Each of the following fails closed with `ErrJournal`, and the registry stays failed:
  - a record without a time;
  - a record before the settings;
  - an unknown kind;
  - a record that does not replay;
  - settings that are not valid;
  - limits below the stored content.

  In the server, a corrupt or unreadable journal stops the start with `ErrConfig`.
- **Server.**
  - `apps/api/server/normalizejournal.go` opens `data/normalize/journal` right after the intake journal (`normalize_journal_max_mib`, 256).
  - Restored runs are tolerated by source assembly, so the sample seed re-runs idempotently.
  - The counted pointer survives restarts. `Usable` is recomputed live from intake.
- **Precision settings, moved here from step 2.**
  - `normalize_input_integer_digits` (12, 1–30) and `normalize_input_scale` (4, 1–18).
  - At 12 and 4, the normalize profile is the existing `synthetic-charge` profile, so pins are unchanged. Other values build `normalize-input` with revision `<digits>.<scale>`.
  - Intake keeps `synthetic-charge`.
- **Tests.**
  - 32 random histories give identical state after one and two restarts. They cover every op kind, including supersession and replacement.
  - Damage cases, at module and server level.
  - Settings changes: wider limits, limits below stored content, a profile that differs from the registry, and a changed precision profile in the server.
  - The pointer survives a restart, and becomes usable after re-attach.
  - Workspace isolation after a restart.
  - Live record matching for an open run after a restart.
- **Deviations.**
  - The design proposed 18.12 as the default precision. The default stays 12.4 to keep pins, and the narrowest profile on the path is 12.4 anyway.
  - The scale minimum is 1, because a decimal profile needs at least one fractional digit.
  - Onboarding grants are not journaled here; they belong to step 9.
  - Evidence reproduction still uses the bundle's own profile for normalize. A run judged under a non-default normalize profile would reproduce under the bundle profile.
  - The adoption-approval guard now also lists `journal.go`, the replay.

## Step 7 review carry-forwards

The financial and data-integrity review approved step 7 with no blocking findings.
- **Precision default.** The provisional default is 12.4, which keeps the existing pins. Rows outside the profile are error rows and are never rounded. Real cost data with more than four decimal places is therefore refused until the setting is raised. Raising it changes only digests produced from then on.
- **Recorded for HYB-453:** the precision default 12.4 (design: 18.12), pending D03.

## Step 8 implementation

Implemented on branch `feat/HYB-189-step8-retention` from main `cb5c8d1e`. The financial review is still outstanding.

- **Eviction (`modules/normalize/retention.go`).** `Evict(now, retention, discarded, keep)`:
  - goes through workspaces and runs in sorted order;
  - evicts a closed run `retention` after its last change, and a discarded, abandoned or inconsistent run `discarded` after it;
  - asks `keep` only about runs that are due and not protected.
- **Protected runs.** These are never evicted, whatever `keep` answers:
  - an open run;
  - the counted run;
  - a run in `counted_conflict` against it;
  - a run proposed as a replacement.
- **Tombstones.**
  - Each evicted run leaves a tombstone: id, digest of the fingerprint, content digest, final state, format and billing results, row counts, whether it was ever counted, whether it was superseded, and the eviction time.
  - `Tombstone` reads it. An evicted id answers `ErrEvicted` on read, `Check`, `Close` and `Standing`, and `Open` never reuses it.
  - The subject keeps the counted pointer, its conflict marker and the supersession marker.
- **Capacity.**
  - Eviction frees the run's rows from the workspace and installation counters exactly, and frees its slot under `Runs`.
  - `Workspaces` now counts active workspaces, those holding at least one run. A workspace whose last run is evicted stops counting (the step 1 carry-forward). Its first new run counts it again.
  - Admission refuses a new workspace while the active count is full.
- **Journal.** Each workspace's eviction is journaled under that workspace's lock as `evict` with the exact run ids. Replay evicts the same ids and fails closed if one is missing or protected. Random histories now include eviction.
- **Settings.** `normalize_retention_days` (3650, 30–36500) and `normalize_discarded_days` (90, 1–3650), provisional pending D06.
- **Unwired.** `Evict` stays unwired, as in HYB-187 step 2. A server `keep` must first cover evidence bundles, holds and connector references, and that is not built here. A guard test fails if the server calls `normal.Evict(`. The two settings have no consumer until then.
- **Deviations.**
  - Workspace records themselves are no longer capped. Only active workspaces are, so a workspace that holds only adoptions or tombstones does not count.
  - Tombstones are kept without limit, as in intake.

## Step 8 review carry-forwards

The financial and data-integrity review approved step 8 with no blocking findings.
- **Condition for wiring `Evict`.** `keep` must cover candidate captures (`normalizedOrigin.Run`), HYB-191 evidence bundles, holds and preserved candidates, with a test for each.
- **Uncapped workspace entries.** Adoptions and proposals create workspace entries that no cap covers. Workspace ids come from sessions.
- **Tombstones never shrink.** They are recorded with the D06 retention residual.

## Step 9 implementation

Implemented on branch `feat/HYB-189-step9-roles` from main `3f6fb895`. The tenant and security review is still outstanding.

- **Separation (`modules/onboarding`).**
  - `GrantRole` refuses a holder who already holds another active role on the same connection (`ErrRejected`). Setup, export writer and collector reader therefore never share a person or credential for one provider connection.
  - The planning rule (`provider-profiles.md`, "권한 세 단계") separates the setup operator from the operating identities; this check is its conservative reading.
  - The same holder may act on another connection.
  - Withdrawing setup leaves the writer and the reader active.
- **Server roles (`apps/api/server/onboardingroles.go`).**
  - One onboarding project per (workspace, connection).
  - `grantSourceRole` and `withdrawSourceRole` take the actor and its kind as the session gives them. They require `administer_connectors` in the boot workspace, and refuse an assistant actor, an assistant holder and another workspace.
  - Setup lasts `role_setup_days` (7, 1–30), through the module's `MaxSetup`.
  - A reader counts for `role_reader_days` (365, 1–3650) from its grant. The server computes this, because the module has no reader period.
  - Renewing a reader past its period records a withdrawal and then a new grant, both journaled.
- **Collector gate.** The HYB-185 collector refuses `reader_not_granted` without a live reader grant for its workspace and connection. The grant is checked when the run is prepared and again before every adapter call.
- **Sample seed.** The seed grants `collector_reader` on `conn-sim`, the synthetic connection the sample flows bind, to `collector:conn-sim`. On restart it skips the grant while the reader is live.
- **Journal (`apps/api/server/onboardingjournal.go`).**
  - `data/roles/journal` records create, grant and withdraw, with their write ids and times.
  - It replays under the recorded times, through a clock the role registry reads.
  - A damaged or non-replaying record stops start with `ErrConfig`. Grants survive restarts.
- **Guidance.** `guidanceFor(provider)` gives three separate values: `storage_cost`, `query_cost` and `expected_period`. For the synthetic provider they are labelled synthetic placeholders. For a real provider each is `unknown` until a value is recorded (D07). Steps 10 and 12 expose them.
- **Deviations.**
  - No commands yet; they arrive in step 10, so the actor comes from the caller's session there.
  - The role journal size is a fixed 64 MiB rather than a setting.
  - A failed journal write stops the role registry (review B1). Every later grant and withdrawal is refused, and `reading` answers false, so the collector refuses until a restart replays the journal. Without this, a withdrawal whose write failed would come undone after a restart, and the withdrawn reader would regain access.
- **Open questions and residuals.**
  - Holders are compared by id. Two credential ids for the same secret cannot be detected.
  - The AR-02 push paths are not role-gated; the two-person trust connection admits them. Whether a push should also need an `export_writer` grant is an open question.
  - Grants are made only in the boot workspace. Connectors in other workspaces therefore cannot get roles; this is a residual capability gap.
  - Tests that collect on their own bindings grant a reader in their helpers.
  - The unsupported-scope alternative path stays as onboarding already models it.

## Step 9 review carry-forwards

The tenant and permission review found one blocking problem: a failed role journal write did not fail closed. It was fixed, and the fix was approved on re-review. Condition for step 10: role reads must apply the same `failed` check.

## Step 10 implementation

Implemented on branch `feat/HYB-189-step10-commands` from main `7f8b5c51`. The tenant, permission, public-contract and financial reviews are still outstanding.

- **Actions.**
  - Five installation actions: `declare_mappings`, `adopt_mappings`, `run_normalization`, `replace_normalized_runs` and `administer_source_roles` (`auth.NormalizeRights`).
  - They are for people only: every command refuses an API client and anyone who is not a human.
  - The sample seed grants them to `sample-admin` and `sample-admin-2`.
  - They replace the temporary rights:
    - mapping declaration now needs `declare_mappings` instead of `administer_installation`;
    - adoption needs `adopt_mappings` instead of `publish_inputs`;
    - source roles need `administer_source_roles` instead of `administer_connectors`.
- **Commands (`apps/api/server/normalizecmds.go`).** All take actor and workspace from the session, need a rationale and step-up, and use these rights:

  | Command | Right |
  | --- | --- |
  | `normalization.mapping_declare` (synthetic-cloud template only; real providers refused) | `declare_mappings` |
  | `mapping_adopt_propose`, `mapping_adopt_approve`, `mapping_adopt_withdraw` | `adopt_mappings` |
  | `normalization_run`, `normalization_close`, `normalization_abandon`, `normalization_discard` | `run_normalization` |
  | `normalized_run_replace_propose`, `normalized_run_replace_approve`, `normalized_run_replace_withdraw` | `replace_normalized_runs` |
  | `source_role_grant`, `source_role_withdraw` | `administer_source_roles` |

  - Approvals refuse self-approval (`self_approval_denied`). They recheck the proposer's right through the module's `entitled` check and answer `approval_stale` with `blocked_lost_right` when it is gone.
  - Conflicts are resolved by replacement or by discard.
- **`normalization_run`.**
  - It reads the manifest's records, then each original's bytes from preservation, verified by digest.
  - It re-parses them with the adopted revision's source columns, and pairs each parsed row with its manifest record by locator, carrying the record digest.
  - It then opens, checks and closes the run on the adopted revision. Row-to-record matching (step 6) is enforced in `Check`, so a row outside the manifest is refused.
  - Extraction-derived records are refused (`derived_rows_unsupported`).
- **Reads (`normalizeread.go`).** All are workspace-scoped, admitted by any of the five rights, and answer 404 for another workspace's run:
  - `GET /api/v1/normalization/runs/{id}`: an evicted run answers its tombstone.
  - `/runs/{id}/rows`, with `limit` capped at 100.
  - `/effective`: `usable`, `standing`, `counted_conflict` and a pending replacement.
  - `/adoptions`.
  - `/source-roles`: roles and the three guidance values. It answers 503 when the role registry has stopped, which is the step 9 condition.
  - The OpenAPI document lists all five reads in `x-reads` with `x-additive: true`.
- **Changed expectations.** Each change follows from the new actions or commands:
  - `modules/auth/explain_test.go`: the installation action count goes from 23 to 28, and the test checks `NormalizeRights`.
  - `modules/auth/integration_rights_test.go`: the separation sweep now includes `NormalizeRights`.
  - `apps/api/server/trust_hold_test.go`: the mutating command count goes from 263 to 276. The eight changing commands are added to `holdRefused`, and the five withdrawal, abandon and discard commands to `holdAllowed`, matching their rows in `holdTable`.
  - `apps/api/server/revocations_test.go`: the fixed grant call sites gain `normalizecmds.go grantNormalize AddGrant`, the seed grant of the five actions.
  - `apps/api/server/resultauthorityreadsgolden_test.go`: the `pending_history`, `applied_history` and `ceilings` snapshots change. With the five seeded grants removed, the test passes unchanged, so the change comes only from those grants.
- **Synchronous cap (approval condition).**
  - `normalization_run` holds the command lock while it loads every record and re-checks every original. It therefore refuses with `invalid_stage` (`run_too_large_for_sync`) above `normalize_sync_rows` (50000, 1–1000000) manifest records, or above `normalize_sync_mib` (64, 1–4096) MiB of originals in total. Both are provisional.
  - Both checks run before any original is read or any run is opened. Tests cover each cap, at it and over it.
- **Run opener.** `RunSpec.Opener` (`omitempty`, not part of the run fingerprint, journaled with the spec) records who opened a run through the command. The opener is refused (`self_approval_denied`) as the approver of a replacement that would make that run counted.
- **Residuals.**
  - An asynchronous normalization job for runs above the synchronous caps.
  - Replacement approval and the role commands work only in the boot workspace.
  - Verified AR-03 extractions cannot be normalized yet (`derived_rows_unsupported`).
- **Deviations.**
  - `normalization_run` runs synchronously, not as a job, within the caps above.
  - It sets no `Feed`. Uploads are cost-model runs; connector-fed runs, which must carry `provider_original`, wait for HYB-460.
  - Pending adoptions and replacements are listed in a new `normalization_proposals` bulk-impact store, marked not rechecked like the intake and connector stores.
  - An unknown run target answers 403, as for every command target.

## Step 12 implementation

**Where.** Under a Go service session, S04 renders the new normalization panel (`apps/console/src/modules/sources/pages/normalized-runs/`). The Python-backed collected FOCUS view stays unchanged and opens with `source=collected`. The panel links to it and the header names "Normalization service". S02's Permissions step renders `modules/onboarding/pages/onboarding/SourceRoles.tsx`; the other S02 steps and `?service=local` onboarding are unchanged. The screen tabs stay visible for both.

**S04 tabs.**
- *Rows*: provider, scope and period form; the target labelled "Synthetic target, not a FOCUS version"; the synchronous caps (`normalize_sync_rows`, `normalize_sync_mib`) stated with `run_too_large_for_sync`; Run normalization; runs (shared list pattern) and a run detail with counts that must add up, both verdicts with reason codes (for example `records_not_covered`), cost sums apart from sale sums, normal rows with Null, Not provided and 0 distinct; Close, Abandon, Discard and Propose as the counted run.
- *Fields*: adoption of a mapping key: declared, adopted and pending revisions; declare (synthetic-cloud only), propose, approve ("Approve mapping adoption", proposer and you, "The proposer cannot approve") and withdraw.
- *Usage*: the counted run, `Usable` with its reason, counted conflict, the last superseded run and the two losses; a pending replacement with proposer and opener; "Approve run replacement" is hidden from the proposer and the opener, and its panel names both and the approver.
- *History*: discarded and abandoned runs, and tombstones of removed runs.

**S02 Permissions.** Connection and provider; whether the collector may read; the three roles with holders, grant time and expiry (the reader's server-computed period is stated as such), withdrawal effects and Withdraw; grant with role, holder and holder kind; storage cost, query cost and expected period as three separate cards labelled synthetic placeholder or unknown; a "Role registry stopped" box for the 503.

**Refusals.** Refusals use the shared refusal box. The service sends only the refusal code, so `invalid_stage` on a run lists every possible cause with its code (`run_too_large_for_sync`, `record_mismatch`, `manifest_not_latest`, and others); `CommandPanel.describe` now returns a node for that.

**Additive Go read (public contract; needs tenant and contract review).**
- `GET /normalization/runs` (optional provider, scope and period together; `after`, `limit` ≤ 100): the workspace's runs newest first with state, standing, counts, verdict results and opener; without a subject, tombstones follow. It carries `revision`, `target` and `sync` (`rows`, `mib`).
- `normalize.Registry.RunIDs(workspace)` lists live and evicted run ids. Tests: `modules/normalize/runids_test.go`, `apps/api/server/normalizelist_test.go`.

**Verified.** Targeted Go tests (the new tests, the normalization command tests and the OpenAPI and read-contract tests) pass; the full `go test ./apps/api/...` was left to the coordinator. Console `tsc --noEmit`; `npm test` 1703 tests, 0 failed; `views-qa` S04 and S02 146 passed, 0 failed; a scripted flow against the sample API, 26 passed: an intake manifest published through S03; a run counted; a candidate; a refused run with every cause and its code; the run detail; replacement proposed, hidden from the opener, withdrawn, proposed again and approved by a second person; a discard; a synthetic-cloud revision declared, proposed, hidden from the proposer and adopted by a second person; source roles shown, a second role for one holder refused, a writer granted, setup withdrawn leaving the writer and the reader.

**Not verified or not reachable.** Tombstones and the 503 role-registry state cannot be produced against the sample API (retention eviction is not wired; the role journal cannot be failed from outside); both are covered by parser and copy tests only. Abandon needs an open run, which synchronous runs do not leave. Owner screen acceptance, ui-designer rendered review and TW review are pending; the copy is AI draft (glossary, S04 and S02 section).

### Step 12 ui-designer review fixes

The ui-designer rendered review returned four must findings, all fixed:
- the S02 role table uses fixed column widths, so the shortened Withdraw buttons (full name in their accessible label) fit;
- after a refusal the shared `CommandPanel` (and the HYB-187 upload and blind-sheet panels) closes the confirm view and keeps only the feedback box with one bold, neutral "Refused" heading, the reason without a repeated "Refused:" prefix, and Back to edit and Cancel; the HYB-187 S03 flow and views-qa for S03 pass with it;
- run counts read as labelled values ("2 normal · 0 in error · 0 quarantined", each number isolated), so Arabic no longer reverses them;
- normal rows are a full-width table under the run list with the locator or key as the first column and one column per field; Null, Not provided and Not mapped are bordered italic labels (solid, dashed, dotted) distinct from values such as 0. The sample data has no null or not-provided cell, so that difference is shown by CSS and tests, not in a capture.

The should and could findings and the open terminology questions (glossary, S04 and S02 section) go to a follow-up issue.
