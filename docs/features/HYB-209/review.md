---
title: HYB-209 review record
description: Independent review outcomes for HYB-209 steps, with the reviewed revision, scope, conditions and limitations.
status: active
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
