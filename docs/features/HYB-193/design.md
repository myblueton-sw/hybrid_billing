---
type: Design
title: Computed internal side, eligible document totals, checked lines, evidence and billing links, pools, persistence and S06 for W-09
description: Records what of W-09 exists after HB-192, HYB-225, HYB-187 and HYB-189, and designs locking and limits, a journal, an exit for a too-high revision, completion of unexplained runs, eligible document totals from intake, an internal side computed from counted normalize runs, line checks that turn explained into reconciled, basis evidence, evidence-bundle and billing links, shared-pool ports, retention, commands and the S06 screen as twelve mergeable steps with conservative provisional defaults, a provisional installation profile and the review's conditions.
status: draft
ticket: HYB-193
updated: 2026-12-02
---

# 1. Facts

Read on 2026-12-01 in `/private/tmp/hyb193` (branch `feat/HYB-193-design`, main `1b59c01c`).

- **Planning.**
  - `requirements.md` HB-09: residuals are explained per document scope and currency; EffectiveCost is never matched to the invoice total; independent prices and internal costs follow their own evidence; readiness is per `billing_basis`; no fake provider invoice for on-premises; "cost not determined" is shown.
  - `work-breakdown.md:121-129` (W-09, AR-03).
  - `ui-design.md:118` (S06).
- **Previous records.** `docs/features/HB-192/{plan,verification}.md`. Deferred: `plan.md:126-128`. Provisional and undecided: `verification.md` "Provisional choices".

## Reconcile (`modules/reconcile`, HB-192)

- **API.** `Open` (`registry.go:218`), `Post` (`:279`), `Explain` (`:311`), `Close` (`:361`), `Void` (`:400`); `Readiness`, `Run`, `Parts`, `Lines`, `Holder`, `Current` (`read.go:17-166`).
- **Spec.**
  - `RunSpec` carries basis, issuer, account, document, revision, currency, `Total`, `Input`, `Parts`, `Rounding`, customer, period, charge, pool and evidence ids (`types.go:38-62`).
  - Bases `provider_document`, `independent_price` and `internal_cost` are assumed (`:32-37`). Categories are tax, support, credit, commitment purchase, Marketplace and rounding (`:93-101`).
- **What it does not check.**
  - A caller posts every figure.
  - `explained` needs only that lines sum to the residual; no line is checked against its evidence.
  - `independent_price` and `internal_cost` are `ready` on references alone.
  - Rounding is chosen by the caller within a per-currency maximum (`registry.go:70-82`, `:156-160`).
- **Revisions.** A higher revision supersedes lower ones for good (`registry.go:243-263`, `ws.highest`). There is no exit from a mistaken high revision.
- **Limits.** `Limits.Runs` counts per workspace and runs are never evicted (`registry.go:250`, `types.go:231-241`). There is no workspace limit, one mutex (`registry.go:60`, `:85`) and no journal.

## Wired

- **The only caller is the HYB-225 input review.**
  - `newCandidateInputReviews` builds a registry with `Runs 1000, Parts 1000, Lines 1000` and no rounding (`apps/api/server/candidatebasis.go:68`).
  - `prepareBindingLocked` posts one billed part per normalized row of a sample snapshot, against a synthetic document whose `Total` comes from the packet, with `Rounding: "0"` and no lines (`candidatebasis.go:100-170`).
  - The only trigger is the sample seed (`inputreviewcommands.go:35-42`).
  - The binding print hashes `reconcile.RunSpec` and the parts as JSON (`candidatebasis.go:163-170`, `normalizedDigest` `approvalnormalized.go:158`). New encoded fields would change that print.
  - The current basis is rechecked at use (`candidatebasiscurrent.go:51`, `:82`).
- **Normalize (HYB-189).**
  - `Effective(workspace, CountKey{Provider, Scope, Period, Target})` gives `Run`, `Manifest`, `Standing` and `Usable` (`normalize/counted.go:26-58`, `:136`).
  - Standings include `input_superseded` (permanent), and `originals_unavailable`, `collection_not_countable` and `inputs_unavailable` (temporary, `:14-23`). `counted_conflict` exists (`:23`).
  - Also the `Inputs` port and `Recheck`/`Recorded` (`inputs.go:49-55`, `:124`, `:143`), journal `Restore` (`journal.go:237`) and `Evict` (`retention.go:85`).
- **Intake (HYB-187).**
  - Verified extraction (`intake/extraction.go:33-39`, `:120`).
  - Artifact metadata `Sender`, `Recipient`, `OriginalNumber` and `StatedTotals` (`types.go:144-147`), and per-record locators.
- **Evidence.**
  - Kinds go up to `source_extraction` and `extraction_verification`; there is no reconciliation kind (`evidence/types.go:48-63`).
  - `BundleSpec` carries `Customer`, `Period` and `Target` (`types.go:209-222`), confirmed by `Confirm` (`bundle.go`).
  - `evidencelink.Verify` reproduces a run (`evidencelink/verify.go:74-102`).
- **Pools and prices.**
  - `modules/costpool` (HB-198) and `modules/sharedpool` (HB-202) have no server caller.
  - `pricingpolicy.CheckEvidence` (`pricingpolicy/evidence.go:5`) is wired in the charge producer.
- **Persistence.** `appendjournal` backs the connectors, intake and normalize journals.
- **Screens.** S06 shows the Go `InputReview` with a session (`apps/console/src/App.tsx:140`, `:1359`), or the Python `Reconciliation` at `/api/local-reconciliation` (`modules/sources/pages/reconciliation/api.ts:57`). No screen shows a `modules/reconcile` run as such.

- **Intake keys.** Intake knows only the record kinds `event` and `locator` (`intake/types.go:85-86`). Its `Subject{WorkspaceID, Provider, Scope, Period}` (`:71-76`) is the same key that cost data uses (`candidatesource.go:181`). Document records placed there would enter the manifest that normalize counts.

# 2. Decision

- **Extend `modules/reconcile`. No new package.** The server composes it with normalize, intake, evidence, pricing and pools through ports.
- **Figures are derived, not posted.** In operational mode:
  - the internal side is computed from counted, usable normalize runs inside the document's scope;
  - the document total and the document lines come from intake records in a **separate document namespace** (review B2). Cost manifests can never hold them.
  - Caller-posted figures remain only for the existing sample path and tests, marked `mode: synthetic`.
- **Two separate outputs (review B1).**
  - *Billing readiness* per basis:
    - `provider_document`: reconciled;
    - `independent_price`: an approved price for the period plus a counted, complete quantity;
    - `internal_cost`: an approved cost pool version.
  - *Cost status* is `determined` only when the internal cost is known: reconciled against a provider document, or an approved cost pool. Otherwise it is `undetermined`.
  - An independent-price charge can therefore be ready to bill while its cost is shown as undetermined (the HB-09 acceptance).
- **Scope and bases are an installation profile (review B3).**
  - The reconciliation scope rule and the accepted `billing_basis` values form a versioned, changeable installation profile, `reconcile-profile-v1`, marked provisional and recorded in the journal.
  - A document that the active profile cannot scope is refused with `scope_undetermined`.
- **Explained versus reconciled.** `reconciled` needs every line checked by the server's comparison (`CheckLine`). A person adding a line cannot assert that it was checked.
- **No rounding by default; inexact values are refused.**
- **Temporary versus permanent.** A newer document revision, or `input_superseded` of a source run, supersedes for good. Unavailable originals, a non-countable link or unreadable inputs give `inputs_unavailable`, which recovers on recheck.
- **Lessons applied up front:**
  - Per-workspace locks and atomic caps; zero means conservative.
  - Replay uses the recorded settings, profile and link state.
  - `omitempty` on every new encoded field, with print-compatibility tests in every step that touches encoded types.
  - Truthful refusals; the session actor; approvers derived on the server; proposer and opener rechecks.
  - Facts survive eviction; links are rechecked at use, including the recorded run ids after a counted-run replacement.
  - A failed journal write stops the registry; synchronous work is capped; `Evict` stays unwired until `keep` covers every reference.

# 3. Provisional defaults

All are provisional and conservative where undecided, recorded for the owner. Integer settings use `AccessSetting`, and 0 means conservative. The profile is a versioned installation record that is changed through a command with two persons.

| Decision | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| Reconciliation scope | `same_issuer_account_period_currency`: one document revision against the counted, usable runs of that provider, account and period, billed cost in the document currency, all rows. A multi-account document lists its accounts from verified document lines; anything else gives `scope_undetermined` | installation profile `reconcile-profile-v1`, field `scope_rule` | HB-09-D undecided |
| `billing_basis` values | `provider_document`, `independent_price`, `internal_cost`; a basis outside the profile is refused | profile field `bases` | HB-192 assumption |
| One document per run | a document revision is balanced in exactly one run | profile field `split_documents` = false | HB-192 undecided |
| Rounding | none; the residual must be exactly 0; rounding lines only against a checked document rounding record | setting `reconcile_rounding_allowed` = 0 (0–1) | HB-09-D; D03 |
| Inexact values | refused | constant | D03 |
| Independent price readiness | an approved `pricingpolicy` record for the period plus a counted, complete quantity. The cost status stays `undetermined` | profile field `price_evidence` | HB-09-D undecided |
| Ready on references alone | never | constant | owner 2026-11-29 |
| Document namespace | intake subjects with `Purpose: document`; records with `Entry: total` or `Entry: line` | constant | review B2 |
| Eligible document total | a `total` record in a published document manifest, from a verified extraction or a machine original whose `StatedTotals` equals the sum of its line records | constant | AR-03 |
| Line evidence | `CheckLine` on the server compares amount and currency with a current document `line` record, or with an internal item (a counted run sum, an approved price, a cost pool version) | constant | HB-09 |
| Customer of a provider document | from the billing binding of the document's account and period (`organizations` contract revision); none gives `customer_unbound` | constant | inferred |
| Who may void, correct and change the profile | a proposer and a different approver | constant | HB-192 undecided |
| Limits | runs 1000 per workspace (10–100000); workspaces 1000; parts 10000; lines 1000; global runs 100000, reserved atomically; synchronous computation at most 10000 rows | settings `reconcile_runs`, `reconcile_workspaces`, `reconcile_parts`, `reconcile_lines`, `reconcile_runs_total`, `reconcile_sync_rows` | D02 |
| Retention | ready, current or referenced runs never evicted; others 3650 days; tombstones keep the facts | setting `reconcile_retention_days` (30–36500) | D06 |

# 4. Review conditions

The design review approved with conditions. B1 to B3 get a bounded re-review: steps 4, 5 and 7 start only after it.

- **B1, readiness and cost status.** Two outputs, `Readiness.Verdict` and `Readiness.Cost`, computed separately (step 7). A test covers ready to bill with an undetermined cost.
- **B2, document namespace.**
  - Intake gains `Subject.Purpose` and `Record.Entry` (step 4). Both are `omitempty`, so old encodings and prints stay identical.
  - Normalize refuses non-cost subjects.
  - A test shows that document records never enter a counted cost run.
- **B3, the profile.**
  - Scope and bases come from the installation profile.
  - `scope_undetermined` is the refusal.
  - The profile is journaled, and replay uses the recorded version.
- **Non-blocking findings, all applied:**
  - the HYB-225 print kept, and the customer mapping (step 8);
  - recorded run ids rechecked after a replacement (step 5);
  - derived rows unsupported (step 4);
  - `CheckLine` is server-only (step 6);
  - the blocked list and the tests.

# 5. Steps

Each step merges on its own, keeps `go test -race ./...` green, keeps files under 1,500 lines, and records its review in `docs/features/HYB-193/review.md`. Sizes are estimates. Every step that touches encoded types repeats the print-compatibility test of step 1.

## Step 1. Locks, limits, settings, encoding compatibility (~650; DBA review)

- **Files.** `modules/reconcile` (`registry.go`, `types.go`, a new `locks.go`), new `apps/api/server/reconcilesettings.go`, `candidatebasis.go:68`, tests.
- **Changes.**
  - Per-workspace mutexes.
  - A workspace limit and a global run cap reserved atomically.
  - Settings, where 0 is conservative.
  - `omitempty` on every new field.
- **Tests.** The HYB-225 candidate basis print and the sample input review digest are byte-identical before and after.

## Step 2. Journal and the installation profile (~800; DBA and financial review)

- **Files.** New `modules/reconcile/journal.go`, `profile.go`, `apps/api/server/reconcilejournal.go`, tests.
- **Changes.**
  - A settings record and the active profile version come first, then the run ops with their recorded link state.
  - A failed append stops writes.
  - Replay uses the recorded settings, profile and links.
  - `ProposeProfile`/`ApproveProfile` create a new profile version. Runs keep the version they were opened under.
- **Refusals.** A corrupt journal or a missing settings or profile record gives `ErrConfig`; self-approval of a profile.

## Step 3. Revision correction and completion of unexplained runs (~650; financial review)

- **Correction.** A two-person correction with a recheck of the proposer's right. It lowers `highest` and voids the mistaken run as `wrong_revision`. A new run may open at the true revision.
- **Completion.** A closed `unexplained` run reopens to add lines only. Parts stay frozen, every close is kept in history, and the verdict is recomputed.
- **Refusals.** `to` below an existing closed revision; self-approval; completing a run that is explained, voided or superseded.

## Step 4. Document namespace and eligible totals, AR-03 (~850; financial and DBA review; re-review)

- **Files.** `modules/intake/types.go`: `Subject.Purpose` (`""` = cost, `"document"`) and `Record.Entry` (`total`, `line`), both `omitempty`. `modules/normalize` link check. `modules/reconcile` (`Documents` port), `apps/api/server/reconciledocs.go`, tests.
- **Rules.**
  - Document subjects are a separate key space. A manifest holds records of one purpose only. Normalize `Open` refuses a subject whose purpose is not cost (`not_cost_subject`).
  - One `total` record per currency, and any number of `line` records.
  - `Sender`, `Recipient` and `OriginalNumber` must match the issuer, account and document.
  - A verified extracted total may be the total. Its lines cannot be matched through normalize, so line checks against derived rows answer `derived_rows_unsupported` (recorded limit).
- **Refusals.** `total_not_eligible`; an unverified extraction; `originals_unavailable` (temporary); a newer manifest (permanent); a metadata mismatch; a mixed-purpose manifest.
- **Tests.**
  - Document records never enter a counted cost run.
  - Intake and normalize encodings and pins are unchanged for cost subjects.

## Step 5. Internal side from counted normalize runs (~850; financial and DBA review; re-review)

- **Changes.**
  - The scope comes from the run's profile version. Each account's normalize `Effective` must be `counted` and `Usable`.
  - Rows are paged up to the sync cap; larger scopes run as a job.
  - One part per run holds the exact billed sum and the row-set digest.
  - `counted_conflict` refuses.
  - The recorded run ids are rechecked at use. After a counted-run replacement the run stands `input_superseded`.
- **Refusals.** `scope_undetermined`, `run_not_counted`, `inputs_unavailable`, `input_superseded`, `sum_outside_profile`.

## Step 6. Line checks: from explained to reconciled (~700; financial review)

- **Changes.**
  - `CheckLine` is a server comparison only; the line author supplies no check result.
  - An item is linked to one line only.
  - `RunView` gains `Reconciled` and `Unchecked`.
- **Invariant.** A ready `provider_document` run has every line checked and current at use.

## Step 7. Readiness and cost status per basis (~700; financial review; re-review)

- **Changes.**
  - `Readiness{Verdict, Reasons, Cost}`, where `Verdict` and `Cost` are computed independently.
  - `independent_price`: `pricingpolicy.CheckEvidence` for the period plus a counted, complete quantity gives `ready`. The cost stays `undetermined` unless an internal cost is reconciled.
  - `internal_cost`: an approved `costpool` version, through a port; its wiring waits for W-12.
  - On-premises never takes `provider_document`.
- **Refusals.** References without checks; an on-premises document used as a provider document; a stale price or cost version.

## Step 8. Evidence bundle and billing link (~600; financial and tenant review)

- **Changes.**
  - Evidence kind `reconciliation` is appended without changing existing values.
  - A ready run is preserved and named in its customer and period bundle. The customer of a provider document comes from the billing binding of its account and period; otherwise `customer_unbound`.
  - Charge capture rechecks readiness at use.
  - The HYB-225 sample path keeps its print; the new link is added beside it, not inside the print.
- **Refusals.** Another workspace; another customer or period; a run that is not ready or not current.

## Step 9. Shared pools (~600; financial review; with W-12 and W-14)

- **Changes.** A pool run balances one pool document against a sealed `sharedpool` run. Allocated amounts sum exactly to the reconciled total.
- **Wiring.** The ports only; the server wiring is blocked on W-12 and W-14.
- **Refusals.** An unsealed pool run; a sum that differs; a document balanced twice.

## Step 10. Retention (~450; financial review)

- **Changes.** `Evict` keeps ready, current and referenced runs, and tombstones keep the facts.
- **Wiring.** There is no server caller until `keep` covers bundles, candidates, pools and holds.

## Step 11. Commands, permissions and reads (~900; tenant, security and public-contract review)

- **Files.** New `apps/api/server/reconcilecmds.go`, `reconcileread.go`, tests. `modules/auth/types.go` gets new actions `run_reconciliation`, `explain_differences` and `approve_reconciliation_changes`.
- **Commands.**
  - `reconciliation_open`, accepted with a job id.
  - `reconciliation_line_add` and `reconciliation_line_check` (the server compares).
  - `reconciliation_close`.
  - `reconciliation_complete`.
  - `reconciliation_void_propose|approve`.
  - `document_revision_correct_propose|approve`.
  - `reconcile_profile_propose|approve`.
- **Refusals.** Another workspace (404); self-approval; a proposer or opener without the right; an API client on an approval; an assistant actor.

## Step 12. Screen S06 (~900; ui-designer review; owner screen verification)

- **Content.**
  - Document versus internal side.
  - Residual, explained and reconciled sums.
  - Lines with the server's check state.
  - Readiness and cost status as two separate indicators, including "ready to bill, cost undetermined".
  - Temporary `inputs_unavailable`, shown apart from supersession.
  - The profile version.
- **Separation.** The Python S06 and the input review stay separately labelled.

# 6. Tests

- **Per step.** The literal refusals above, against a second workspace that exists, and every setting at its minimum, maximum, out of range and 0.
- **Properties.**
  - Exact residual arithmetic.
  - No item on two lines.
  - At most one current run per document.
  - Replay equals live state, under the recorded profile.
  - Caps hold under concurrency.
- **Reviewer additions.**
  - An independent price that is ready to bill shows the cost `undetermined` (step 7).
  - Document records never enter a counted cost run, and normalize refuses a document subject (step 4).
  - An unknown basis, or a scope that the profile cannot resolve, gives `scope_undetermined` or a refusal, and a profile change applies only to new runs (step 2).
  - Recorded run ids are rechecked after a counted-run replacement (step 5).
  - An on-premises document never acts as a provider document (step 7).
  - Print compatibility for the HYB-225 basis and for intake, normalize and evidence encodings in every step that touches them.
- **Temporary and permanent.** A restart with unavailable originals, then re-attachment, makes the run ready again. A newer revision supersedes for good.
- **Other.**
  - AR-03: a misread extracted total is not used until it is verified; derived rows give `derived_rows_unsupported`.
  - HB-09, synthetic: an unexplained difference of 0.
  - A too-high revision is corrected by two persons.
  - A failed journal append stops writes.
- **Mutation runs.** Per step, cleaning GOCACHE per batch.
- **Not tested.** Real documents and costs, other operating systems.

# 7. Out of scope and blocked

- **Blocked on HB-09-D.**
  - The final scope rule, rounding policy, independent-price evidence and `billing_basis` values. The provisional profile stands in.
  - The `pricingpolicy` period and record-approval semantics as price evidence.
- **Acceptance cases.** REC01, REC02, COM02 and FD07 remain NOT_RUN acceptance; synthetic tests do not satisfy them.
- **Blocked on D03.** Final rounding and precision.
- **Blocked on W-12 and W-14.** Wiring `costpool` and `sharedpool`; until then `internal_cost` and pool runs are not ready in production.
- **Recorded limit.** Line checks against rows derived from extractions (`derived_rows_unsupported`).
- **Blocked on D07.** Real provider documents and invoice formats.
- **Tax and FX rules.** Out of scope; their lines need checked document records.
- **Blocked on D02 and D06.** Final capacities and retention.
- **Python reconciliation.** It stays separate (D05, D07).
- **Owner screen verification for step 12.**
- **Out of scope.** Rating changes beyond the readiness check; deployment.

## Re-review note

The bounded re-review approved B1–B3. One addition: readiness checked at use runs under the run's own profile version, with a test.

## Step 1 implementation

Implemented on branch `feat/HYB-193-step1-locks` from main `19d092e5`. The DBA review is still outstanding.

- **Compatibility pin first.** `apps/api/server/reconcilecompat_test.go` pins three values, taken on main before any change:
  - the HYB-225 sample binding print;
  - the sample input review digest;
  - the JSON digest of the sample `reconcile.RunSpec`.

  All three are unchanged. No encoded type gained a field; the new `Limits` fields are not encoded.
- **Locks (`modules/reconcile/locks.go`).**
  - Each workspace has its own mutex.
  - The registry mutex guards only the workspace map and the clock.
  - No path holds the registry lock and a workspace lock together.
  - Paged reads hand the locked workspace to the caller, which unlocks it.
- **Limits.**
  - `Limits` gains `Workspaces` and `TotalRuns`.
  - `NewRegistry` refuses 0 or a negative value, and refuses `Runs` above `TotalRuns`.
  - `Open` reserves one run against the installation counter atomically, before the workspace lock. A `defer` keyed on `kept` gives the reservation back on every refusal, on an identical repeat, and on a panic.
  - The per-workspace run limit and the order of refusals are unchanged.
  - A rounding refusal never admits a new workspace.
- **Settings (`apps/api/server/reconcilesettings.go`).**
  - `reconcile_runs` (1000, 10–100000), `reconcile_workspaces` (1000), `reconcile_parts` (10000), `reconcile_lines` (1000), `reconcile_runs_total` (100000) and `reconcile_sync_rows` (10000).
  - All zero gives the defaults. A single zero, or a workspace run cap above the total, refuses start.
  - `newCandidateInputReviews` now takes the limits from the settings. The HYB-225 parts limit is therefore 10000, not 1000.
- **Tests.** `modules/reconcile/locks_test.go` covers:
  - limits that are zero or out of order;
  - the installation cap, reserved and given back on each refusal path;
  - an identical repeat at the cap;
  - the workspace limit and the per-workspace limit;
  - release on a panic, with the lock freed;
  - one workspace's held lock not blocking another;
  - a `-race` concurrency test that samples the cap.

  Server tests cover the setting ranges, the all-zero defaults and the wiring.
- **Deviations.**
  - `reconcile_sync_rows` has no consumer until step 5.
  - Workspaces are counted while they exist; there is no eviction until step 10.
  - Two existing test expectations changed: the empty-registry dump now omits the run counter at zero, and the no-float source-file count went from 4 to 5 for `locks.go`.

## Step 1 review carry-forwards

The tenant and financial review approved step 1 with no blocking findings. The parts limit is only a refusal threshold and is never part of any print. The empty-dump change affects the unexported test helper `dump()` only, which nothing preserved encodes.

## Step 2 implementation

Implemented on branch `feat/HYB-193-step2-journal` from main `dafda9bd`. The DBA and financial reviews are still outstanding.

- **Compatibility pins.** `apps/api/server/reconcilecompat_test.go` is unchanged and passes. No field was added to `RunSpec`, `Part`, `Line`, `RunView` or `Readiness`; the run's profile version is read through the new `RunProfile`, so the HYB-225 envelope, which encodes `RunView`, keeps its digest. Every field of the new encoded types `Op`, `Settings` and `Profile` is `omitempty`.
- **Profile (`modules/reconcile/profile.go`).**
  - `reconcile-profile-v1` holds `scope_rule`, `bases`, `split_documents`, `price_evidence` and `provisional`. `DefaultProfile` is the provisional default from section 3.
  - Only the values that are implemented are accepted: the one scope rule, `split_documents` false, the one price evidence rule, and a non-empty set of known bases without repeats, stored in a fixed order.
  - `InstallProfile` creates version 1 once. `ProposeProfile(base, profile, proposer)` proposes `base+1` against the active version. `ApproveProfile(version, approver, entitled)` refuses self-approval and rechecks the rights of both the proposer and the approver. `WithdrawProfile` is for the proposer only. There is one pending change at a time, and at most 1000 versions (a constant).
  - Reads are `ActiveProfile`, `ProfileVersion`, `PendingProfile` and `RunProfile`.
  - `Open` takes the active version. A missing profile, or a basis outside the active version, refuses with `ErrScopeUndetermined` (`scope_undetermined`) before any workspace is admitted. A run keeps its version. `Readiness` checks the basis against the run's own version, not the active one.
- **Journal (`modules/reconcile/journal.go`).**
  - Records are `settings`, `profile_install`, `profile_propose`, `profile_approve`, `profile_withdraw`, `open` (with the version), `post`, `explain`, `close` and `void`. `Settings` carries the limits, the per-currency rounding bounds and the decimal profile.
  - Writes happen after the in-memory change, under the lock that guards it. `Open` holds the workspace lock, then the profile read lock, until its record is written, so a profile approval cannot fall between a run's version and its record. The lock order is workspace, then profile. The registry lock is never held together with either.
  - A failed write stops the registry: every later call, reads included, returns `ErrJournal`.
  - `Restore` replays each record under the settings recorded before it. It stops on a record with no time, a record before any settings, invalid settings, an unknown kind, a refused operation, an `open` under another version, or a record that changes nothing. After replay, `Fits` refuses stored state that exceeds the current limits, rounding bounds or decimal profile. Changed settings are recorded, and the default profile is installed only when none was replayed.
- **Server (`apps/api/server/reconcilejournal.go`).**
  - Start step `reconcile-journal` comes after the normalize journal. The new setting `reconcile_journal_max_mib` defaults to 256 (range 1–4096).
  - A damaged or unreplayable journal gives `ErrConfig`, and a locked journal gives `ErrStart`. The registry is `Server.reconciliation`.
- **Tests.**
  - Module tests:
    - 32 random histories, each identical after one restart and after a second restart;
    - 23 damage cases;
    - Restore misuse;
    - settings changes, including a run above a recorded limit that the current limit would allow;
    - a failed write in each of the eight writing operations;
    - a profile change that leaves existing runs and their readiness unchanged, before and after a restart;
    - two-person refusals;
    - concurrent writers replaying in lock order under `-race`.
  - Server tests: restarts, six damage cases, settings changes and a failed write.
- **Deviations.**
  - The HYB-225 sample registry stays in memory: its bindings are not persisted, so replaying its runs would conflict with the seed on restart. It installs the default profile without a journal. The journaled registry has no caller until step 11.
  - `RunView` gained no field; the version is read with `RunProfile`.
  - `ProposeProfile` without a profile also returns `scope_undetermined`.
  - The no-float file count went from 5 to 7.
  - Two existing tests changed: the module test harness installs the default profile, and `candidatebasis_edges_test.go` installs it in its own registry.

## Step 2 review carry-forwards

The financial and data-integrity review approved step 2 with no blocking findings.
- **Condition for step 7.** Readiness uses `RunProfile` for the run, never the active profile, and a test covers this.
- **Sample path.** The HYB-225 sample registry keeps nothing across restarts. A capture made earlier becomes stale through the current-basis recheck.

## Step 3 implementation

Implemented on branch `feat/HYB-193-step3-correction` from main `49db2563`. The financial review is still outstanding.

- **Compatibility pins.** `reconcilecompat_test.go` is unchanged and passes. No field was added to `RunSpec`, `Part`, `Line`, `RunView` or `Readiness`. The new `Correction` fields and `Op.Correction` are `omitempty`. The close history is read through `Closes`, not through `RunView`.
- **Correction (`modules/reconcile/correction.go`).**
  - `ProposeCorrection(workspace, {issuer, account, document, from, to}, proposer)`, `ApproveCorrection(..., approver, entitled)`, `WithdrawCorrection` and the read `Corrections`.
  - `from` must be the known revision, with `1 ≤ to < from`. There is one pending correction per document, and at most 1000 per document.
  - Refused both at proposal and at approval (`ErrRejected`):
    - any non-voided run above `to` that is open, including a completion in progress;
    - a non-voided closed run with a revision between `to` and `from`, which would put the known revision below a completion.
  - At approval, self-approval is refused, the rights of the proposer and the approver are rechecked outside the workspace lock, and the pending correction is rechecked under it.
  - An approval voids the closed runs at `from` as `wrong_revision` and lowers the known revision to `to`. `wrong_revision` is not accepted by the operator's `Void`.
- **Supersession is permanent.** A run superseded by a higher revision keeps the new `replaced` flag after a correction. `Current` lists it as superseded. Its subject key stays held until it is voided.
- **Completion.** `Complete` reopens a closed, unexplained, current `provider_document` run to add lines only. `Post` refuses once a run has been closed. Every close is kept: `Closes` lists time, verdict, lines, explained amount and residual, with at most 1000 closes per run. The line page cache is reset on reopening.
- **Journal.** New records `complete`, `correction_propose`, `correction_approve` and `correction_withdraw`. Replay uses an allow-all right check, as for profiles. A record that changes nothing stops the replay.
- **Tests.**
  - The literal two-person scenario, including self-approval and a right lost before approval.
  - Refusals.
  - Completion, with its close history.
  - `TestCorrectionsNeverGoBelowACompletion`: seed 1931, 200 rounds of 50 steps. It checks that the known revision is never below a completed run or an open run, that supersession is never undone, and that each round replays to the same state.
  - Manual mutations, all killed: dropping the open-run refusal (by the literal tests only, because an approval would also void such a run), dropping the completion bound, and dropping permanent supersession.
- **Deviations.**
  - A correction with an open run above `to` is refused rather than voiding that run. A closed run at `from` is voided.
  - An approval that is no longer valid leaves the correction pending (`ErrConflict` or `ErrRejected`) instead of closing it as stale. The proposer withdraws it.
  - The no-float file count went from 7 to 8.

## Step 3 review fixes

- **B1, stale line pages.** `page` now rebuilds the part list and the line list each on its own whenever it is empty. Before, a `Lines` read between closes left `partIDs` set, so after `Complete` and a new close, `Lines` listed nothing. `TestAnUnexplainedRunIsCompleted` reads the pages between closes and after the final close. It checks that the old and the new lines are listed and that their sum equals the explained amount. Without the fix it fails.
- **Condition for step 8.** An approved correction voids closed runs at `from` as `wrong_revision`, even when a capture has already used them. Today, consumers recheck the current basis at use, so such a capture becomes stale. Step 8 must do one of the following:
  - refuse a correction that touches a run referenced by a sealed evidence bundle;
  - record that the correction invalidates earlier captures, and show this.

## Step 4 implementation

Implemented on branch `feat/HYB-193-step4-documents` from main `a19eaf2f`. The financial and DBA reviews and the re-review are still outstanding.

- **Pins.** These are unchanged and pass:
  - `reconcilecompat_test.go`, `normalizecompat_test.go` and the intake stage pins;
  - `TestAJournalWrittenBeforePurposesReplaysUnchanged`. This new test replays `modules/intake/testdata/journal-before-purpose.json`, which was captured with main's intake code. It checks the manifest content, attribution and artifact digests captured on main. It also checks that the same cost history now encodes to the same bytes, without `Purpose` or `Entry`.
- **Intake (B2).**
  - `Subject.Purpose` (`""` = cost, `document`) and `Record.Entry` (`total`, `line`) are `omitempty`. So are `ManifestRecord.Entry` and `Confirmation.Entry`.
  - An entry is hashed into chunk, record and content digests only when it is set, so cost digests stay byte-identical.
  - A document subject is a separate key space. `Stage` refuses a record whose entry does not fit the subject's purpose, so a manifest has one purpose by construction.
  - A document subject requires locator keys. It refuses `source_stated` sums, because those sums would count the total and the lines together. The AR-03 check moves to the reconcile adapter.
- **Normalize.** `Input.Purpose` (`omitempty`) other than cost is refused with `ErrNotCost` (`not_cost_subject`). The server's normalize port still builds only cost subjects.
- **Reconcile (`documents.go`).**
  - The `Documents` port, `UseDocuments`, `OpenDocument(spec, period)` and the read `RunDocument`. The total comes from the port; a caller-posted total is refused.
  - The run keeps a `DocumentLink`: period, manifest, the document's content digest, artifact, whether it was extracted, and the line count. The link is part of the run print and is journaled with `open`. Replay uses the recorded link and never calls the port.
  - At use, `Readiness` adds the reasons below. It compares the document's own records, so a newer manifest that keeps this document's records changes nothing.
    - `inputs_unavailable` (temporary) when the port reports it, or no port is configured;
    - `input_superseded` when the document records or artifact changed, or the port refuses.
  - When a port is set, an on-premises issuer is refused as a provider document (`ErrOnPremises`), for derived and posted totals alike.
- **Server (`reconciledocs.go`).**
  - The document subject is `{workspace, issuer, account, period, document}`. The port reads the latest manifest and this document's records.
  - It requires:
    - exactly one `total` record in the currency, from one artifact at the asked revision (a newer revision gives `input_superseded`);
    - metadata equal to issuer, account and document;
    - for a machine original, `StatedTotals` equal to the total and to the sum of the line records;
    - for an extraction, a recorded verification, with the metadata taken from its original. When the extraction has line records, its total must equal their sum, as for a machine original (review fix).
  - On-premises means a connector profile of that provider with contract `on_premises`. Without a connector registry, every issuer is treated as on-premises.
- **Tests.**
  - Intake: the key space, entry and purpose refusals, the old journal, and the digest pins.
  - Reconcile: the document source, refusals, the temporary and permanent recheck, and replay without the port.
  - Server: a document subject on the sample cost key leaves the cost status and the counted run unchanged, and normalize refuses a document subject. Also an eligible total, eight refusals, and a newer revision.
- **Deviations.**
  - The refusal for a mixed-purpose manifest exists (`ErrMixedPurpose`), but intake makes such a manifest impossible.
  - `ErrNotVerified` is defensive, because intake seals no unverified extraction.
  - The refusal names are reconcile errors that wrap `ErrRejected`.
  - The no-float file count went from 8 to 9.
  - `reconciledocs.go` does no decimal arithmetic. It calls the module function `reconcile.SumAmounts` with the source profile, so the server's decimal allowlist is unchanged and `approvalnormalized.go` is untouched.

## Step 5 implementation

Implemented on branch `feat/HYB-193-step5-internal` from main `946fe80a`. The financial and DBA reviews and the re-review are still outstanding.

- **Pins.** `reconcilecompat_test.go` and `normalizecompat_test.go` are unchanged and pass. No field was added to `RunSpec`, `Part`, `RunView` or `Readiness`. The new `Op.Counted` and `CountedLink` fields are `omitempty`.
- **Module (`modules/reconcile/internal.go`).**
  - The `Counted` port has two calls: `Rows(workspace, scope, limit)` and `Recheck(workspace, scope, runs)`.
  - `UseCounted(port, syncRows)` takes the cap separately, so `Limits`, and with it the settings journal, are unchanged.
  - `ComputeInternal(workspace, id)` and the read `RunCounted`.
  - The scope comes from the run's own profile version (`same_issuer_account_period_currency`): `{issuer, account, document period, currency}`.
  - The port is called with no reconcile lock held. The module checks the result:
    - it refuses more rows than the cap (`sync_rows_exceeded`, wrapping `ErrLimit`);
    - it requires distinct run ids, each row belonging to one of them;
    - it sums exactly under the registry's profile (`sum_outside_profile`);
    - it digests the sorted rows and posts the one part `internal`, with `CountedLink{runs, rows, digest}` in its print and in the journaled `post`.
  - A document run refuses caller-posted parts, and only a document run takes a computed part. Replay uses the recorded part and link without calling the port.
  - At use, `Readiness` rechecks the recorded run ids, again outside the lock:
    - `inputs_unavailable` is temporary;
    - `counted_conflict` is reported as such;
    - anything else is `input_superseded`.
- **Server (`reconcilecounted.go`).**
  - The count key is `{issuer, account, period, server target}`. Normalize `Effective` maps as follows:
    - `counted` and `Usable` → use the run;
    - `counted` but not usable, `originals_unavailable`, `collection_not_countable`, `inputs_unavailable` → temporary;
    - `counted_conflict` → refuse;
    - `input_superseded` → superseded;
    - otherwise `run_not_counted`.
  - The declared rows are checked against `reconcile_sync_rows` before paging. The adapter takes the billed field in the row's currency, and rows in other currencies are left out. `Effective` is checked again after paging, so a replacement during the read refuses.
  - `Recheck` requires the recorded id to still be the counted run.
- **Tests.**
  - Module, with a fake port: the derived sum and digest, an identical repeat, conflicting sums, each temporary and permanent recheck and its recovery, a run id that changed, eleven refusals including the cap, replay without the port, and concurrency under `-race`.
  - Server, with real counted runs: scope matching (account, issuer, period, currency), the cap, and a two-person replacement. Before approval the run stays ready, self-approval is refused, and afterwards the run stands `input_superseded` while a new run uses the replacement. A counted conflict also refuses.
- **Deviations.**
  - Only one account per document and the server's single normalize target. Multi-account documents need verified line accounts (later steps).
  - Rows in another currency are left out, so a document whose currency the counted run lacks gets an internal sum of 0, and its residual shows the difference.
  - The step 4 tests now refuse caller-posted parts on document runs.
  - Above the cap the computation is refused. No job exists yet.
  - The no-float file count went from 9 to 10.

## Step 5 review fixes

- **B1, internal side without rows.** A counted run with no row in the document's currency is refused with `internal_currency_absent` (`ErrCurrencyAbsent`), and nothing is posted. The module refuses an empty row set whatever the port answers, and the adapter refuses it too.
  - The only other way to post a part on a document run is `Post`, which refuses document runs. So no path posts an internal 0 without matched rows.
  - An internal 0 is still possible when matched rows sum to 0.
  - The row filter is the server function `matchedRows`. Tests cover a missing currency (module and server), and mixed currencies, where only the matching rows count.
  - The earlier deviation that a document whose currency the counted run lacks gets an internal sum of 0 no longer applies.
- **Repeats.** A second `ComputeInternal` over the same counted rows is an identical repeat: it posts nothing and returns the state. Over different rows it is refused with `ErrConflict`. Both tests check that only one part exists.
- **Condition for step 7.** Every readiness read, including charge capture and evidence-bundle checks, must go through `Readiness`, and so through `countedStanding` and `documentStanding`. No consumer may read the run's state or verdict alone as readiness.

## Step 5 review carry-forwards

The financial review found one blocking problem: a missing currency became an internal sum of 0. It was fixed, and the re-review approved the fix.

Conditions for steps 7 and 12: when matched rows cancel to an internal sum of 0, readiness and S06 mark the run `internal_zero`, so that a person sees it.

## Step 6 implementation

Implemented on branch `feat/HYB-193-step6-lines` from main `15dc65cf`. The financial review is still outstanding.

- **Pins.** `reconcilecompat_test.go` is unchanged and passes. `RunView` gains `Reconciled` and `Unchecked`, both `omitempty`. They are false and 0 for every run without a document link, which includes the HYB-225 sample, so the sample envelope is unchanged. `LineCheck` and `Op.Checked` are `omitempty`.
- **Module (`modules/reconcile/lines.go`).**
  - `CheckLine(workspace, run, line)` takes only ids. `Line` has no check field, so a line's author cannot state a result.
  - The server reads the line's evidence through the new `Documents.Line` port, with no reconcile lock held. It requires:
    - a document run that is not voided or superseded;
    - a `document_line` item;
    - evidence from the run's own document artifact;
    - the same currency and an exactly equal amount.
  - Refusals: `line_mismatch`, `line_record_missing`, `line_check_unsupported` for internal items, which wait for the price and pool ports of steps 7 and 9, and `input_superseded` for another artifact. A refused check records nothing.
  - A passed check stores the item, amount, currency, record digest, artifact, whether it was extracted, and the time. It is journaled as `line_check`. Replay applies the recorded check without calling the port. It stops on a check that does not fit its line, or a repeated check record.
  - `Reconciled` means a document run that is closed and explained, with residual exactly 0 and every line checked.
  - At use, `Readiness` adds the following, outside the lock:
    - `lines_unchecked` while any line of a closed document run is unchecked;
    - `inputs_unavailable`, temporary, when the evidence is unavailable;
    - `line_evidence_superseded`, permanent, when the record's digest, artifact, amount or currency changed, or the port refuses.
  - The read `LineChecks` lists the checks and the unchecked line ids. Lines added by a completion start unchecked.
- **Server (`reconciledocs.go`).** `Line` finds the `line` record with that key in the latest document manifest and returns its amount, currency, digest and artifact.
  - Unavailable originals or artifacts are temporary.
  - A newer document revision gives `input_superseded`.
  - A verified extraction's lines count as evidence, and an unverified one is refused.
  - A `total` record or an unknown key gives `line_record_missing`.
- **Tests.**
  - Module: the following are refused: a mismatched amount, a mismatched currency, another artifact, and a missing record.
  - Module: reconciled appears only after the last line passes.
  - Module: unavailable evidence, then recovered.
  - Module: superseded evidence.
  - Module: no line field can carry a check, and forged or repeated check records stop the replay.
  - Module: replay without the port, and an internal item that cannot be checked.
  - Server: checks against real intake line records, a mismatch, a total key and a missing key, and a newer revision.
- **Deviations.**
  - Verified extraction lines count as evidence. This replaces step 4's recorded limit (`derived_rows_unsupported`), because a human verified each line.
  - Only document-line items can be checked. Internal items (counted sums, prices, pool versions) and rounding lines stay unchecked, so a run that has them cannot be reconciled until steps 7 and 9 add their evidence and a rounding record check exists.
  - `Reconciled` in `RunView` comes from the stored checks; whether they are still current is decided by `Readiness`.
  - The no-float file count went from 10 to 11.

## Step 6 review carry-forwards

The financial review approved step 6 with no blocking findings.

**Conditions for steps 7, 8 and 12.** `RunView.Reconciled` reflects the line checks as recorded. It is never authoritative. Readiness (step 7), capture and evidence bundles (step 8) and S06 (step 12) use the live `lineStanding`. A test must show that superseded evidence turns readiness off while the recorded flag is still true. S06 labels the recorded flag as "as recorded".

**Recorded limit.** A run that has internal items or rounding lines cannot be reconciled yet (`line_check_unsupported`).

## Step 7 implementation

Implemented on branch `feat/HYB-193-step7-readiness` from main `cae224ca`. The financial review and the re-review of B1 are still outstanding.

- **Pins.** `reconcilecompat_test.go` is unchanged and passes. `Readiness` gains `Notes`, which is `omitempty` and is nil for the HYB-225 sample. A caller-posted synthetic `provider_document` run keeps its earlier rules, so the sample's readiness and envelope are unchanged.
- **Two outputs (B1).** `Verdict` comes from the basis rules. `Cost` is `determined` only for a ready `provider_document` run, and is otherwise `undetermined`. The value `declared` and its constant are removed: a declared cost on an independent price or an internal cost is a reference, not a determined cost.
- **`independent_price` (`modules/reconcile/basis.go`).**
  - A new `BasisEvidence` port, set with `UseEvidence`. The run's price evidence and quantity evidence are checked at every readiness read, outside the lock.
  - The run is ready only when all of these hold:
    - the quantity is declared complete;
    - `Price` confirms an approved price for the period;
    - `Quantity` confirms that the evidence names a counted, usable normalize run.
  - The cost stays `undetermined`. This is the HB-09 acceptance case, tested in the module and on the server.
  - Without a port the reason is `evidence_unchecked`, so a run is never ready on references alone. Other reasons: `price_not_approved`, `quantity_not_counted`, and `inputs_unavailable` (temporary).
- **`internal_cost` and pool runs.** Not ready, with `cost_pool_unavailable`, until W-12 and W-14 provide an approved cost pool version.
- **Live checks.** Every readiness read calls `documentStanding`, `countedStanding`, `lineStanding` and `priceStanding`. `RunView.Reconciled` is never read. A test shows that superseded line evidence turns readiness off while `Reconciled` is still true.
- **Profile version.** `Readiness` evaluates the run under its own version (`openedUnder`). A test approves a version that drops both bases; existing runs stay ready, and a new run is refused.
- **`internal_zero`.** When the computed internal part is 0, readiness adds the note `internal_zero` without blocking. Caller-posted runs carry no note.
- **Server (`reconcileevidence.go`).**
  - `Price` reads the `pricingpolicy` record named by the evidence. It requires the run's customer, then `CheckEvidence` over the calendar month of the run's period (`YYYY-MM`) with the record's own scope and digest.
  - `Quantity` requires the named normalize run to be the counted, usable run of its key. Its temporary standings map to `inputs_unavailable`.
- **Deviations.**
  - The price semantics are provisional (HB-09-D). The run's charge is matched to the pricing policy id (`Spec.Policy.ID`), and the price period must be `YYYY-MM`.
  - Opening an internal cost run is still allowed. Only its readiness is refused.
  - The module test harness now installs a prefix-based evidence fake.
  - The no-float file count went from 11 to 12.

## Step 7 review fixes

- **B1, independent prices are tied to their own charge.** `BasisEvidence.Quantity` now receives the run's whole `PriceRef`: customer, period, charge, price evidence and quantity evidence.
  - **Price.** The record's customer must equal the run's customer, and its policy id must equal the run's charge. Otherwise the reason is `price_unmatched`. A period that is not `YYYY-MM` is also `price_unmatched`.
  - **Quantity.** The named normalize run must first be the counted, usable run of its key. Then each of the following must match, or the reason is `quantity_unmatched`:
    - its subject period must equal the run's period;
    - the price record must match the run;
    - the record's contract revision must name the run's customer and the normalize run's provider.
  - **Charge.** A normalize run has no charge or meter identity, so the charge of a quantity cannot be determined. The server therefore answers `quantity_unmatched` (charge). In production, an independent price stays not ready until a meter identity exists (HB-09-D). It never falls back to "some run is counted". The module's ready-to-bill case remains tested with an evidence fake.
  - **Period identifiers.** A normalize period is a free identifier (the fixture uses `october`), while a price period is `YYYY-MM`. Both must be equal to the run's period, so they must use the same identifier. This is recorded for HB-09-D.
  - **Tests.** The server adapter is tested for each mismatch: price charge, customer and period; quantity period, customer and charge; and an unknown run. A registry wired to the adapter answers `[quantity_unmatched]` with an undetermined cost.
- **Call path.** `Readiness(workspace, id)` calls these four in this order, each without holding a reconcile lock: `documentStanding`, `countedStanding`, `lineStanding`, `priceStanding`. It then locks the workspace and evaluates the basis rules only after `openedUnder(held)` has accepted the run's basis under the run's own profile version. The scope of the counted recheck comes from the link recorded when the run was opened. No standing reads the active profile.
- **Condition for step 11.** The journaled production registry gets a constructor option that refuses `provider_document` runs without a document link, so caller-posted figures exist only in the synthetic HYB-225 registry. Step 11 adds this option with a test.

## Step 8 implementation

Implemented on branch `feat/HYB-193-step8-links` from main `5d9037b5`. The financial and tenant reviews are still outstanding.

- **Pins.**
  - `reconcilecompat_test.go` is unchanged and passes, and the HYB-225 sample print is unchanged. The sample registry has no billing links, so no item is added to the sample's bundles.
  - The evidence kind `reconciliation` is appended at the end of the kind list. Existing values and ranks are unchanged.
  - `BillingRecord` and `Op.Billing` are `omitempty`.
  - `reconciliation` is not offered as a configurable required role.
- **Module (`modules/reconcile/billing.go`).**
  - `LinkBilling(workspace, run, {customer, period, artifact})` links a closed, current run to the billing of one customer and period. An identical repeat is a no-op. Another customer, period or artifact gives `ErrConflict`.
  - `MarkSealed(workspace, run, bundle)` records a sealed evidence bundle that names the run.
  - The read `BillingLinks(workspace, customer, period)`.
  - All of these are workspace-scoped and journaled (`billing_link`, `billing_sealed`). Repeated records stop the replay.
- **Corrections versus sealed bundles (step 3 condition).** The module refuses. A correction whose `to..from` range contains a non-voided run with a sealed bundle is refused with `sealed_bundle`, at proposal and at approval. A linked run that is not yet sealed can still be corrected. The correction voids it, and the next seal refuses, because readiness rechecked at use is off.
- **Customer mapping.**
  - A `provider_document` run maps to its customer through the billing binding: the capture bindings of the workspace with the run's issuer, account and document period, each confirmed against its contract revision's customer.
  - None gives `customer_unbound`, and more than one gives `customer_ambiguous`. Independent-price and internal-cost runs carry their own customer and period.
- **Server (`reconcilelink.go`).**
  - `linkReconciliationLocked` requires live readiness `ready` and a matching customer and period (`billing_mismatch`).
  - It writes the reconciliation record as evidence: an artifact of kind `reconciliation` with id `rc-` plus the digest and schema `hb_reconciliation_v1`. The record holds:
    - the run view and the live readiness;
    - the profile version;
    - the parts, lines, line checks, and document and counted links;
    - the customer and period.
  - Then it links the run.
- **Seal at use.** When a charge is approved, `reconciledItemsLocked` rechecks every linked run for the charge's customer and period. Each must still be ready under live readiness, still map to the same customer and period, and its re-derived record must still equal the linked artifact. Otherwise the approval is refused with `evidence_stale`: no decision is recorded, no bundle is written and nothing is marked. Ready runs are added to the bundle as `reconciliation` items. After the commit, each run is marked sealed.
- **Tests.**
  - Module: link rules, tenant scoping, sealed refusal at proposal and after a restart, replay, repeated records, and a correction before sealing.
  - Server: link refusals for another customer, period and workspace; the approved bundle names the reconciliation and stays reproducible; a correction of the sealed run is refused; a newer document revision turns readiness off and the approval is refused with nothing written.
- **Deviations.**
  - The link is created by a server function. Its command is step 11.
  - The approval refuses when any linked run is stale, rather than leaving that run out.
  - A failure of `MarkSealed` after the commit, which happens only when the journal has failed, returns an error. The registry is then stopped, so no correction can pass.
  - The no-float file count went from 12 to 13.

## Step 8 review fixes

- **B1, the sealed state cannot be lost.** The sealed state is now derived at correction time from the evidence registry, which is the durable source.
  - Before it locks the workspace, `ProposeCorrection` and `ApproveCorrection` call `cited` (`modules/reconcile/billing.go`). It collects the `reconciliation` artifacts of the non-voided runs above `to` and asks the `SealedBundles` port whether any bundle cites them.
  - The server port `reconcileSealed` (`apps/api/server/reconcilelink.go`) answers from `evidence.Registry.Artifact(...).Bundles`. A citing bundle gives `sealed_bundle`, and an unreadable registry gives `inputs_unavailable`.
  - The journaled mark stays as a second guard, and it is now written before the bundle commits (`apps/api/server/financialcharge.go:126-131`, before `seal` at :132). A mark without a commit is the safe side.
  - `MarkSealed` refuses a voided or superseded run, so a seal can never cite a run that a correction already voided.
  - Tests:
    - `TestAnUnmarkedSealedBundleStillRefusesTheCorrection` (server) confirms a bundle that cites the run with no mark, the crash case. Approval and a new proposal are both refused.
    - `TestASealedBundleIsFoundEvenWithoutTheMark` (module) covers proposal, approval, another workspace and an unreadable registry. After a restart and replay, still with no mark, the correction is refused.
- **Live readiness before every link.** `linkReconciliationLocked` calls `reconciliationBodyLocked` at `reconcilelink.go:130`, which reads `Readiness` and refuses anything but `ready`. Only then does it call `LinkBilling` at :141. `TestEveryBillingLinkFollowsALiveReadinessCheck` refuses a run whose document was superseded, writing nothing. It also scans the server sources and fails if `LinkBilling` is called anywhere else, or without that readiness call earlier in the same function.
- **`evidence_stale` before any write.**
  - `reconciledItemsLocked` (`reconcilelink.go:144`) first rechecks every linked run in a loop that writes nothing (:153-165). Only then does it keep the artifacts (:168).
  - `decideFinancialCharge` calls it at `financialcharge.go:119` and returns `evidence_stale` before `prepareSeal` (:123), the marks (:128) and `seal` (:132).
- **Customer only from this workspace's binding.** `billingCustomerLocked` (`reconcilelink.go:37`) reads only capture bindings whose key is this workspace (:47). `captureBinding` (:50) refuses a binding whose scope names another workspace. The contract revision is read in the same workspace.

## Step 8 review carry-forwards

The review found one blocking problem: the sealed mark could be lost after the charge was committed. It is fixed and the re-review approved it.

Condition for later steps: bases other than the provider document take `spec.Customer`. Before any such basis can become ready, its customer must be resolved from the workspace's own bindings.

## Step 9 implementation

Implemented on branch `feat/HYB-193-step9-pools` from main `1b41c252`. The financial review is still outstanding.

- **Pins.** `reconcilecompat_test.go` is unchanged and passes. No existing encoded type changed. `PoolBalance`, `PoolRef` and `Op.Pool` are `omitempty`.
- **Port (`modules/reconcile/pools.go`).**
  - `Pools.Allocation(workspace, PoolRef{kind, pool, version, run})` serves both pool kinds:
    - `cost_pool` names a `costpool` version, with no run;
    - `shared_pool` names a `sharedpool` version and run.
  - It returns the currency, the pool amount, whether the allocation is final, and every share, each with its target, bearer, amount and residual flag. A `sharedpool` residual share, or a `costpool` idle share, is reported as a residual.
  - Without a port, `BalancePool` refuses with `cost_pool_unavailable`.
- **Balance.** `BalancePool(workspace, document run, ref)` requires a `provider_document` run that is ready under live readiness, and a final allocation (`pool_unsealed` otherwise). The following must hold exactly, otherwise `pool_sum_differs`:
  - the currency is the same;
  - the pool amount equals the document total;
  - every share is read under the registry profile;
  - the targets are distinct;
  - the shares sum to the total.

  There is no rounding. The residual is reported separately (`Residual`), never dropped, and a dropped share fails the sum. One pool run balances one document (`pool_balanced_twice`), and one document balances one pool run (`document_balanced_twice`). An identical repeat is a no-op. The balance (reference, total, allocated, residual, number of shares, share digest, time) is journaled as `pool_balance` and replayed without the port. The read is `RunPool`.
- **Production wiring.**
  - `costpool` and `sharedpool` have no server caller, so the server sets no `Pools` port, and every balance answers `cost_pool_unavailable`.
  - `internal_cost` readiness stays `cost_pool_unavailable`.
  - Both wait on W-12 and W-14.
- **Tests.**
  - Module, with the real `sharedpool` through a test adapter:
    - the acceptance weights balance 1,000,000 KRW exactly across five shares;
    - a capacity pool keeps its 150,000 remainder as an explicit residual share;
    - a run that is not published is refused;
    - a different total is refused;
    - a document that is not ready is refused;
    - a balance twice is refused, in either direction;
    - another workspace is refused;
    - a cost pool without a port is refused;
    - a balance made before a restart still blocks one made after it.
  - Module: an adapter that drops one share is refused, and nothing is stored.
  - Server: both pool kinds refuse with `cost_pool_unavailable`, and an internal cost is not ready.
- **Deviations.**
  - `sharedpool` exposes shares only for a published run, so "final" means published. The test adapter accepts any published purpose; the production adapter (W-14) must also require a chargeback.
  - Pool runs as a basis of their own are not added. A pool document is an ordinary `provider_document` run with a recorded balance.
  - The no-float file count went from 13 to 14.

## Step 9 review carry-forwards

The financial review approved step 9 with no blocking findings.

Conditions for wiring W-14:
- When member billing consumes a recorded balance, recheck that the pool allocation is still final and that the run is still ready.
- The production adapter must require a chargeback run.

## Step 10 implementation

Implemented on branch `feat/HYB-193-step10-retention` from main `43a78b8c`. The financial review is still outstanding.

- **Pins.** `reconcilecompat_test.go` is unchanged and passes. No existing encoded field changed. The new `Op.Gone` is `omitempty`, so earlier records encode as before. `Tombstone`, `Held` and `Evicted` are not encoded; the journal records only the evicted ids.
- **Module (`modules/reconcile/retention.go`).**
  - `Evict(now, retention, keep)` evicts closed or voided runs whose last change is at least `retention` old. `retention ≤ 0`, a zero time or a nil `keep` give `ErrInvalid`, and nothing is evicted.
  - Per workspace, in id order: candidates are taken under the lock; live `Readiness`, the `SealedBundles` port and `keep` are asked with no lock held; the workspace is locked again and every candidate is rechecked before it is buried.
  - `keep` receives `Held`: workspace, run, `Subject` (basis, issuer, account, document, revision, currency, customer, period, charge, pool), state, superseded, profile version, a copy of the document link and the last change.
  - `Tombstone(workspace, run)` reads the facts. Every run read and write answers `ErrEvicted` for an evicted id, distinct from `ErrNotFound`, and `Open` refuses the id for good.
  - An evicted run that still held its subject keeps it (`Holder` names it and `Open` of the same subject is `ErrConflict`). `Current` still lists an evicted superseded run.
  - A correction is refused (`ErrRejected`) when an evicted, non-voided run of the document lies above `to`, because it can no longer be voided.
  - The setting `reconcile_retention_days` (3650, 30–36500) is declared beside the other `reconcile_*` settings and is read by nothing.
- **Protection list.** Never evicted, whatever `keep` answers:
  - an open run, including a completion in progress;
  - the current run of its subject: a non-voided run that is not superseded (for a provider document, the highest revision that was not replaced);
  - a run ready under live readiness;
  - a run with a billing link, and so every sealed run;
  - a run whose billing or document artifact a sealed evidence bundle cites, asked through `SealedBundles`. An unreadable port evicts nothing in that workspace and `Evict` returns `inputs_unavailable` after the other workspaces;
  - a run with a recorded pool balance. The pool side stays balanced, because `balanced` is never cleared;
  - every run of a document with a pending correction.
- **Tombstone fields.** Id, print digest (SHA-256 of the run print), subject (basis, document identity, revision, currency, customer, period, charge, pool), profile version, state, was closed, verdict, void reason, corrected (`wrong_revision`), superseded, total, cost, internal, explained, residual, parts, lines, unchecked lines, closes, reconciled, counted with rows and digest, document artifact and content, sealed, opened, changed and evicted.
- **Journal and replay.** One `evict` record per workspace with the sorted ids. Replay buries the same runs without calling `keep`, readiness or any port. A record that names a missing, protected, unsorted or repeated run, another workspace, a run id or no runs stops the replay. A failed write stops the registry.
- **Capacity.** Eviction frees the place of the run in its workspace and in the installation-wide reservation, and with it its parts and lines. Item names were already released when the run was voided or superseded, and are released again defensively.
- **Server.** No caller. `TestReconcileEvictionHasNoServerCaller` scans the server sources: every `.Evict(` must be one of the known non-reconcile callers, and only the settings files may name `ReconcileRetentionDays`.
- **Tests (`retention_test.go`).**
  - `TestEvictArgumentsAreConservative`, `TestNothingIsEvictedBeforeItIsDue`.
  - `TestAnOpenRunIsNeverEvicted`, `TestTheCurrentRunOfASubjectIsNeverEvicted`, `TestAReadyRunIsNeverEvicted`, `TestABillingLinkOrASealedBundleKeepsTheRun`, `TestACitedArtifactKeepsTheRunAndAnUnreadableEvidenceRegistryEvictsNothing`, `TestARecordedPoolBalanceKeepsTheRun`, `TestAPendingCorrectionKeepsTheRunsOfItsDocument`, `TestCorrectionsStillSeeAnEvictedRevision`.
  - `TestKeepSeesTheRunIdentity`, `TestTombstonesKeepTheFacts`, `TestAnEvictedRunAnswersEvictedAndItsIDIsNeverReused`, `TestEvictionStaysInItsWorkspace`, `TestEvictionReleasesCapacity`, `TestEvictionReplaysFromTheJournal`, `TestAFailedEvictionRecordStopsTheRegistry`.
  - Manual mutations: dropping the billing, pool, current, pending-correction, cited or unreadable-port protection, or the held subject, each fails a test. Dropping the open-run or the readiness check fails none, because only closed or voided runs fall due and only voided or superseded runs are candidates, and neither can be open or ready.
- **Deviations.**
  - One duration, not two: the design names a single setting.
  - A workspace emptied by eviction still counts against `reconcile_workspaces`, because it keeps its tombstones, known revisions and corrections.
  - No reconcile link names another reconcile run (counted links name normalize runs, pool references name `sharedpool` runs), so "a run referenced by another kept run" has no case here. The module has no void proposal; `Void` is immediate.
  - Reconcile stores no counted-conflict fact; `counted_conflict` is a live standing, so the tombstone keeps the counted link only.
  - Without a `SealedBundles` port, citations are not asked, as in `cited`. Billing-linked runs are protected anyway.
  - The no-float file count went from 14 to 15.

## Step 10 review carry-forwards

The financial review approved step 10 with `Evict` unwired and found no blocking problem. Its findings are carried forward.

Conditions before `Evict` gets a server caller (step 11 or later):
- **F1.** `keep` and `Cited` are answered before `bury` and are not rechecked under the workspace lock. A hold or capture committed in between would be missed. Either the server holds its hold and capture lock for the whole `Evict` call, or `bury` asks `keep` again, with a test either way.
- **F3.** A missing sealed-bundles port, or a server without a preservation registry, counts as "nothing cited". It must answer unavailable instead, so a voided run whose document artifact an earlier bundle cites is not evicted.
- **F5.** `now` comes from the caller and the module has no minimum retention. Use the registry clock, or refuse a later `now`, and refuse a retention below 30 days in the module.
- `ErrEvicted` needs an explicit error mapping in the commands and reads.

Carried to a later term:
- **F2.** Tombstones keep the counted rows and digest but not the counted normalize run ids, the rounding, the document manifest and period, or the close records. The journal still holds them today. Add them before any journal compaction.
- **F4.** The retention clock starts at the last change, not at supersession, so a long-closed revision superseded today is due at once. Record the supersession time and use the later of the two.
- **F6.** No test makes a protection appear between `choose` and `bury`.
- **F7.** `choose` reads readiness for candidates that cannot be ready.

Residuals: a correction is refused for good when an evicted, non-voided run sits at revision `from`; a workspace emptied by eviction keeps its `reconcile_workspaces` slot.

## Step 11 design

Drafted on 2026-12-02 on branch `feat/HYB-193-step11-commands` from main `3cd3e11a`, and revised after design review round 1 (11.11). It needs a bounded re-review before any code (`design-first.md`). Marks: **F** fact read in code, **A** assumption, **D** decision proposed here, **P** provisional default under the owner's 2026-11-29 direction, to be added to the provisional-decisions register (HYB-453).

### 11.1 Facts (seams)

- **Command pattern (HYB-189, `apps/api/server/normalizecmds.go`).**
  - ID = prefix + kind (`normalization.normalization_run`), with `Permission{Action, Kind: gate.InstallationKind}`, `Mutating`, `Rationale` and declared `Refusals` (`:502-534`).
  - `Resolve` checks a run target in the session workspace (`:65-84`).
  - `Apply` refuses an API client or a non-human answer with `permission_denied` (`:126`).
  - Approvals refuse the proposer and the run opener (`:463`, `:468`). `mayReplace` requires the boot workspace and `holdsRight` (`:434`, `trustevidence.go:229-236`).
  - Synchronous caps refuse before any read (`:230`, `:259`).
- **Executor.**
  - Every command runs under `s.domain.Lock()` (`commands.go:224-225`).
  - `Resolve` answering `Unavailable` gives `dependency_unavailable` before the right check (`modules/commands/execute.go:314-315`). An unresolved target gives `permission_denied` (403), the same as a missing right (`:333`).
  - `Approval` definitions refuse every client (`:290`), so HYB-189 approvals use server checks instead.
  - `finish` exposes a handler failure only as its bare code. Field names survive only for `invalid_request`, and only if they name a declared field (`execute.go:405-424`). Declarable codes must be declared per definition (`types.go:92`).
- **Lost-right precedent.** An integration approval whose proposer lost the right succeeds and closes the proposal: `business_state` `closed`, fields `reason: requester_lost_right` (`integration_lost_test.go:178`, `integrationrights.go:34`, `:153`).
- **Rights.**
  - Actions form a closed map (`modules/auth/types.go:108-132`).
  - Installation actions are valid only in the installation workspace (`auth/registry.go:54-56`, `:213`). They are granted to people only (`:278`) and cannot be delegated (`:391`).
  - HYB-189 seeds its five actions to `sample-admin` and `sample-admin-2`, with a console-client grant (`normalizecmds.go:536-556`, `seed.go:119`). No built-in role holds them.
- **Asynchronous precedent.** `connectors.collection_run` answers `Accepted` with a job id (`connectorcmds.go:282`). The job is lost after a restart (`collectrun.go:51-60`, `:86-89`). HYB-189 kept normalization synchronous within caps.
- **Reads.**
  - `intakeReader`: the session workspace, the CSRF header, unknown query names refused, any listed right admits (`intakeread.go:36-76`).
  - A missing id or another workspace's id answers 404 `unsupported_command`; an evicted run answers its tombstone (`normalizeread.go:36-47`).
  - `readPage` caps `limit` at 100 (`:56`).
  - Routes are in `boundary.go:26-31`, OpenAPI `x-reads` in `openapi.go:50`, `:77`.
- **Reconcile seams.**
  - Production registry: `reconcilejournal.go:51-63`, with the documents, counted, evidence and sealed ports. `reconcileDocuments` is passed by value (`:53`).
  - HYB-225 sample registry: `candidatebasis.go:68`.
  - `Open` still accepts a caller-posted total and every basis (`registry.go:161`). Replay goes through the same `open` (`journal.go:166-173`). The journaled registry has had no caller since step 2.
  - `Void` is immediate and checks neither sealed bundles nor billing links (`registry.go:432-459`).
  - `ws.blocked` refuses corrections over open runs only (`correction.go:66`).
  - `lineStanding` is unexported (`lines.go:178`).
  - There is no list of a workspace's run ids.
- **Link.**
  - `linkReconciliationLocked` reads live readiness before `LinkBilling` (`reconcilelink.go:126-141`). It has no command caller.
  - `reconciledItemsLocked` re-derives every linked run of the charge's customer and period: one `Readiness` call and one record body each (`:144-180`).
  - `reconcileSealed.Cited` answers "nothing cited" when there is no preservation registry (`:184-187`), which is F3.
- **Unbounded work.** The document port pages the whole latest document manifest on every call (`reconciledocs.go:32-50`). `lineStanding` calls `Line` once per checked line (`lines.go:194-208`). One readiness read therefore costs lines × manifest records, all under the domain lock.

### 11.2 Rights (D)

- **Actions.** Three installation actions, appended to the closed map and to `InstallationAction`, exported as `ReconcileRights()` and re-exported in `modules/gate`: `run_reconciliation`, `explain_differences` and `approve_reconciliation_changes`.
- **Holders.** No built-in role holds them; the default is deny. The sample seed grants all three to `sample-admin` and `sample-admin-2`, as a person grant and a console-client grant. `sample-admin-3` stays without them.
- **Mapping.**
  - `run_reconciliation`: open, close, complete.
  - `explain_differences`: line add, line check.
  - `approve_reconciliation_changes`: propose, approve and withdraw for voids, corrections and the profile.
  - `entitled(actor)` = `holdsRight(actor, approve_reconciliation_changes)` in the boot workspace.
  - Any of the three admits the reads.
- **Scope (P).** Installation actions confine reconciliation to the installation workspace, like intake and normalize, whose outputs it consumes. Run handlers key every call by the session workspace. The profile, the global caps and the rights themselves stay installation-wide (Q2).

### 11.3 Commands (D)

**Common to every command.**
- ID `reconciliation.<kind>`; `Mutating` and `Rationale`; step-up through `stepUp`.
- The workspace is `ctx.Workspace` and the actor is `ctx.User`. No command has a workspace, actor, customer or proposer field.
- **Wire contract (B1).** A refusal carries only the bare `commands.Code`. The only exception is `invalid_request`, which names the declared fields at fault. Detail lives in the reads: temporary versus permanent, readiness reasons, line standing and supersession.
- **Targets.** `reconciliation` (the collection) or `reconciliation-run:<id>`. `Resolve` answers as follows:
  - a missing registry or `ErrJournal` → `Unavailable` (503, before the right check);
  - `ErrNotFound` → `NotFound` (403, identical for another workspace's id and a missing id);
  - `ErrEvicted` → `Found`, and the command then answers `invalid_stage`.
  - `Target.Key` = the run id, for per-object locking.
- **Refusal order (C1, `commands.go:224-268`, `modules/commands/execute.go:216-345`).**
  1. Server: `unauthenticated` (session); stranded journals or a trust hold: `dependency_unavailable`; step-up.
  2. Gate admit: `unauthenticated` or `authority_unavailable`; then `rate_limited`.
  3. `unsupported_command`.
  4. `invalid_request` (shape).
  5. The approval-client check (no step 11 definition sets `Approval`).
  6. `Resolve`: `dependency_unavailable` when unavailable.
  7. Target not found, or missing right: `permission_denied`.
  8. Command store: `idempotency_conflict`, `dependency_unavailable` (in flight or full), `idempotency_key_expired`; a stored result replays.
  9. `revision_conflict` when `expected_revision` is stale.
  10. Right recheck: `permission_denied`.
  11. Handler: a rationale that is too long `invalid_request`; an API client or a non-human answer `permission_denied`; then the command's own refusals (table).

| Kind (target) | Right | Client fields | Command refusals (bare codes) | Journal |
| --- | --- | --- | --- | --- |
| `reconciliation_open` (collection) | run | `run`, `issuer`, `account`, `document`, `revision` (int), `currency`, `period` | `invalid_request`; `invalid_stage` (on-premises, document not eligible, input superseded, inputs unavailable, document manifest over `reconcile_sync_rows`, scope undetermined, evicted, revision below known); `revision_conflict` (same id with another spec, or subject held); `prerequisite_failed` (run, workspace or total limit); `dependency_unavailable` (port or journal) | `open` with link, then `post` with counted link |
| `reconciliation_line_add` (run) | explain | `line`, `category` (enum without `rounding`), `amount` (decimal), `currency`, `item_type` (enum = `document_line`, N6), `item`, `evidence` | `invalid_request`; `invalid_stage` (evicted, not open, superseded, currency, item on another line); `revision_conflict` (same line id, other content); `prerequisite_failed` (`reconcile_lines`) | `explain` |
| `reconciliation_line_check` (run) | explain | `line` | `invalid_request`; `invalid_stage` (evicted, line missing, voided, superseded, mismatch, record missing, not verified, input superseded, inputs unavailable); `revision_conflict` | `line_check` |
| `reconciliation_close` (run) | run | none | `invalid_stage` (evicted, not open, superseded, part missing) | `close`; result field `verdict` |
| `reconciliation_complete` (run) | run | none | `invalid_stage` (evicted, not a closed, unexplained, current document run); `prerequisite_failed` (closes) | `complete` |

- **Open = open plus compute (P, Q1).** The command is synchronous and capped by `reconcile_sync_rows` twice: on the counted rows (existing), and on the document manifest's record count, which is read from the manifest view before any page (new). There is no job, which deviates from section 5 as HYB-189 did; the job stays a residual.
- **Computation after the open (N7).** The `open` record is journaled first. If `ComputeInternal` then fails, the command still succeeds with `business_state=open`, field `internal=pending`, and a new result revision, because state did change. The success field `internal_refusal` is contract. It comes from a closed allowlist: `run_not_counted`, `counted_conflict`, `inputs_unavailable`, `input_superseded`, `sum_outside_profile`, `internal_currency_absent` and `sync_rows_exceeded`; any other error is `refused`. The reads give the reason. An identical repeat returns the run and retries the computation, and an identical computation is a no-op (step 5).
- **Not offered.** `rounding` lines (D03); `internal_item` lines, which cannot be checked yet (N6); and bases other than `provider_document`, which the registry option also refuses (11.6).
- **Billing link (B2).** There is no link command in step 11. `linkReconciliationLocked` stays a server function with no command caller, and `TestEveryBillingLinkFollowsALiveReadinessCheck` stays.

### 11.4 Two-person flows (D)

| Kinds (target) | Client fields | Module |
| --- | --- | --- |
| `reconciliation_void_propose\|approve\|withdraw` (run) | `reason` enum = `operator` | new `ProposeVoid`, `ApproveVoid`, `WithdrawVoid` (`modules/reconcile/voids.go`) |
| `document_revision_correct_propose\|approve\|withdraw` (collection) | `issuer`, `account`, `document`, `from`, `to` | `ProposeCorrection`, `ApproveCorrection`, `WithdrawCorrection` |
| `reconcile_profile_propose\|approve\|withdraw` (collection) | `base` (propose) or `version` (approve, withdraw), and always `bases` (comma list of known bases; approve and withdraw state the bases of the pending proposal, in any order). Other profile fields are fixed to the implemented values | `ProposeProfile`, `ApproveProfile`, `WithdrawProfile` |

- **Rights and the approval order.** All nine need `approve_reconciliation_changes`. An approval checks, in order:
  1. the pending proposal is missing or different: `invalid_stage`;
  2. the approver is the proposer: `self_approval_denied`;
  3. for a profile approval, the stated `bases` differ from the pending proposal's bases (HYB-468): `approval_stale`, and nothing closes or changes. `ApproveProfile` repeats this comparison under the profile lock and answers `ErrConflict`, which maps to `approval_stale`;
  4. **the proposer lost the right (N4):** the server rechecks with `entitled`. On failure the approval **succeeds and closes the proposal**: `business_state` `closed`, fields `reason: requester_lost_right`, a new revision. This follows the integration precedent;
  5. otherwise the module approves and rechecks both rights again.

  The server check comes first because the module answers a lost right and a blocked state with the same `ErrRejected`.
- **Closing a proposal (N4).** The closing is a new journaled module operation for each flow: `CloseVoid`, `CloseCorrection` and `CloseProfile`, journal kinds `void_close`, `correction_close` and `profile_close`. The approver is recorded as the trigger in `Op.Actor`, and the reason in a new `Op.Reason` (`omitempty`). Each takes `entitled` and checks `!entitled(proposer)` under the module lock (C2). Replay applies it, and rejects a `*_close` record whose `Op.Reason` is not `requester_lost_right` or that names no pending proposal (C2). Both are in `TestALostRightClosesTheProposal` (11b).
- **Profile.** The profile is installation-wide. Its commands and its read refuse a session outside the boot workspace with `permission_denied` (N5).
  - **Content binding (HYB-468).** A profile approval or withdrawal names the proposal by `version` and `bases`, because a withdrawn proposal and its replacement share a version number. A withdrawal whose `bases` differ from the pending proposal answers `revision_conflict` and changes nothing.
  - `CloseProfile` on a lost right is not bound to the bases; it rechecks the proposer's entitlement under the profile lock (N2), and the server reaches it only after the bases check passed.
  - `profile_approve` and `profile_withdraw` records carry the decided profile in the existing `Op.Profile` (`omitempty`). Replay requires a recorded profile to equal the pending proposal; a record without it, written before HYB-468, replays against the pending proposal and re-encodes to the same bytes.
- **Voids.** Journal kinds `void_propose`, `void_approve` and `void_withdraw` reuse `Op.ID`, `Op.Void` and `Op.Actor`.
  - One pending void per run. There is no expiry; the proposer withdraws.
  - Refused at proposal and at approval, with `invalid_stage`:
    - a run cited by a sealed bundle (through `cited`);
    - a run with a billing link;
    - a run with a pool balance.
  - An already voided run with another reason answers `revision_conflict`.
  - A pending void is not added to `RunView`, so the pins hold (N12). The reads show it separately.
- **Corrections refuse linked runs (B2).** `ws.blocked` also refuses a correction when a non-voided run inside its `to..from` range has a billing link (`billing_linked`, wrapping `ErrRejected`). It applies at proposal and at approval, and in replay.
  - This is a module change. Before it, a linked run that was not sealed could be corrected (step 8).
  - Test: `TestACorrectionRefusesALinkedRun`, live and after a restart.
- **No opener rule.** Voids and corrections only take readiness away, and line checks are server comparisons.
- **Bulk impact.** Pending voids, corrections and profile changes are listed in a new `reconciliation_proposals` store, not rechecked, as `normalization_proposals` is (`bulkimpact.go:36`).

### 11.5 Reads (D)

**Common to every read.**
- All are `GET /api/v1/reconciliation/...`, in the session workspace, through `intakeReader` with `ReconcileRights()`. Unknown query names are refused.
- Another workspace's id and a missing id answer 404 `unsupported_command` with the same body.
- A stopped registry answers 503.

| Path | Answer |
| --- | --- |
| `/runs?after&limit` (≤ 100) | New module read `RunIDs(workspace)`: live and evicted ids in one id order, each with an `evicted` flag (N9). Each row: run, evicted, basis, issuer, account, document, revision, currency, state, `verdict_as_recorded`, superseded, opened, changed. There is no readiness here, so a page makes no port call |
| `/runs/{id}` | The spec subset, total, internal, explained, residual, categories, state, void reason and profile version. Live `readiness{verdict, reasons, cost, notes}` from `Readiness`. `line_standing` from a new module read `LineStanding(workspace, id)` (N8). `recorded{reconciled, unchecked}`, labelled as recorded. The document link, counted link, billing link with its sealed flag, pending void and `internal` pending. An evicted run answers `{run, evicted: true, tombstone}` with no readiness |
| `/runs/{id}/parts`, `/runs/{id}/lines` (`after`, `limit` ≤ 100) | Parts, or lines with their recorded checks |
| `/runs/{id}/closes` | `Closes` (at most 1000 per run) |
| `/documents?issuer&account&document` | `Current` and `Corrections` (pending and history, closings included) |
| `/profile` | The active version and any pending change with its proposer. Boot workspace only (N5) |

- `RunView.Reconciled` is never shown alone.
- **Readiness cap (N1, N2).**
  - A document manifest above `reconcile_sync_rows` answers `Line` and readiness with `inputs_unavailable` (temporary). `sync_rows_exceeded` is answered only by `Total`, at open.
  - **Memo.**
    - It lives on a pointer field of the server, because `reconcileDocuments` is a value type. It has its own mutex.
    - It holds one entry. The key is the full `intake.Subject` (with `WorkspaceID` and `Purpose`), the manifest number and the document.
    - Only the filtered record list is memoized. `Status`, the manifest view and each record's `Artifact` check still run on every call.
    - On a memo hit, the manifest view is still read, so an evicted or unavailable manifest still fails.
  - **A:** the record list of a published manifest number never changes. A test pins this.

### 11.6 Production registry (D)

- **Option (N10).** The constructor becomes `reconcile.NewRegistry(limits, rounding, profile, clock, options ...Option)`, with the option `LinkedDocumentRunsOnly()`. Under it, `open` refuses two cases with `document_link_required` (wrapping `ErrRejected`), both live and in replay:
  - a basis other than `provider_document`;
  - a `provider_document` spec without a `DocumentLink`.

  So no client-stated customer can exist in production. This meets the step 8 condition by construction.
- **Replay safety.** The journaled registry has had no caller since step 2, so no stored record is refused. A foreign record would stop start with `ErrConfig`.
- **Where it applies.** The option is set only at `reconcilejournal.go:51`. The HYB-225 sample registry is unchanged.
- **Journal and settings.**
  - The journal path is unchanged.
  - Settings used: the existing `reconcile_*` limits, plus `reconcile_sync_rows`, which now also bounds document manifests. There is no new setting.
  - `reconcile_retention_days` stays unread.
- **`Evict` stays unwired.** F1, F3 and F5 are not met. `TestReconcileEvictionHasNoServerCaller` stays. `ErrEvicted` is still mapped and tombstones are read, so that wiring `Evict` later does not change the contract.

### 11.7 Error mapping (`mapReconcile`, D)

`mapReconcile` returns bare codes only. Named errors are checked before the errors they wrap.

- `invalid_stage`:
  - every named `ErrRejected` refusal;
  - `ErrEvicted`;
  - `sync_rows_exceeded`, checked before `ErrLimit`;
  - plain `ErrRejected` and `ErrNotFound`.

  `scope_undetermined`, `inputs_unavailable`, `cost_pool_unavailable` and `customer_unbound` reach clients only as reason codes in the reads.
- `invalid_request`: `ErrInvalid`, naming the declared field when one is known.
- `prerequisite_failed`: other `ErrLimit` errors.
- `ErrConflict`: `revision_conflict` on single-person commands, and `approval_stale` (declared) on approvals.
- `dependency_unavailable`: `ErrJournal`, `ErrNoDocuments`, `ErrNoCounted` and `ErrNoEvidence`.
- `evidence_stale` stays the existing charge-approval refusal (`financialcharge.go:119`).
- `billing_mismatch` is not reachable from a step 11 command.

### 11.8 Public contract

- **New commands (14).**
  - `reconciliation_open`, `reconciliation_line_add`, `reconciliation_line_check`, `reconciliation_close`, `reconciliation_complete`;
  - `reconciliation_void_propose|approve|withdraw`, `document_revision_correct_propose|approve|withdraw`, `reconcile_profile_propose|approve|withdraw`.
- **New reads (7).** Additive in `x-reads`.
- **No new `commands.Code`.** Detail codes are not exposed on refusals.
- **Success fields of `reconciliation_open`.** `run`, `internal` (`computed` or `pending`), `internal_refusal` (the closed allowlist in 11.3), `total` and `profile`.
- **Other additions.** Three auth actions. The module option. The module reads `RunIDs` and `LineStanding`. Journal kinds `void_propose|approve|withdraw|close`, `correction_close` and `profile_close`. `Op.Reason` (`omitempty`).
- **Behaviour change.** Corrections now refuse linked runs.
- **Unchanged and pinned.**
  - `reconcilecompat_test.go`;
  - the `RunSpec`, `Part`, `Line`, `RunView` and `Readiness` encodings;
  - `hb_reconciliation_v1` and the evidence kinds;
  - replay of a journal written before step 11.
- **Expected test changes**, as in HYB-189:
  - the installation action count, 28 → 31;
  - the separation sweep;
  - the trust-hold count and tables;
  - the fixed grant call sites;
  - the result-authority golden snapshots, which change only through the seeded grants.

### 11.9 Tests

- **Module.**
  - `TestTheProductionRegistryRefusesUnlinkedAndNonDocumentRuns`, live and in replay, while the sample registry still accepts them.
  - `TestAVoidNeedsTwoPeople`, `TestAVoidIsRefusedForASealedLinkedOrBalancedRun`, `TestAPendingVoidReplaysAndStaysOutOfRunView`.
  - `TestACorrectionRefusesALinkedRun`.
  - `TestALostRightClosesTheProposal`, for each flow, including replay.
  - `TestRunIDsUseOneOrderWithEvictedFlags`.
  - `TestLineStandingMatchesReadiness`.
- **Server, refusals against a second workspace.** Workspace B holds runs, a pending correction and a pending void, made through the registry. From workspace A, B's ids answer 403 on commands and 404 on reads, byte-identical to a missing id. A session in B is refused by the gate.
- **Server, the bare-code contract (B1).**
  - A `mapReconcile` unit test covers every module error, `ErrEvicted` included.
  - `TestReconcileRefusalsExposeOnlyTheBareCode` (HTTP): the body has no detail code, and `invalid_request` names declared fields only.
- **Server, people and rights.**
  - `TestReconcileCommandsRefuseAnAPIClientAndAnAssistant`.
  - `TestReconcileApprovalsRefuseTheProposer`.
  - `TestALostProposerRightClosesTheProposal`: 200 `closed` / `requester_lost_right`, and the revision moves.
  - `TestSampleAdmin3HoldsNoReconcileRight`.
  - `TestTheProfileIsReadAndChangedOnlyInTheInstallationWorkspace`.
  - `TestResolveAnswersUnavailableWhenTheJournalStopped`.
- **Server, open.**
  - `TestOpenComputesTheInternalSide`.
  - `TestAFailedComputationAfterOpenAnswersOpenAndMovesTheRevision`, then a repeat that computes.
  - `TestOpenHasNoCustomerField`.
  - `TestLineAddRefusesAnInternalItem`.
- **Server, reads.**
  - `TestTheRunReadShowsLiveReadinessNotTheRecordedFlag`.
  - `TestAnEvictedRunReadsAsATombstone`.
- **Caps.**
  - `reconcile_sync_rows` at 1, at its maximum, out of range and 0.
  - At and over the cap, for counted rows and for document manifests. Over the cap, open answers `invalid_stage` and readiness answers `inputs_unavailable`.
  - `TestOneReadinessReadScansTheManifestOnce`.
  - `TestTheMemoNeverCrossesWorkspaces`: identical issuer, account, period, document and manifest number in two workspaces.
  - `TestAMemoHitStillFailsForAnEvictedManifest`.
  - `TestAPublishedManifestNumberNeverChanges`.
  - Concurrent opens under `-race` admit exactly `reconcile_runs`.
  - Read `limit` at 0, 100 and 101.
- **Pins.** `reconcilecompat_test.go` is unchanged, and a journal written before step 11 replays. In 11b that journal holds correction and profile proposals, approvals and withdrawals (C3).

### 11.10 Split, provisional defaults, residuals and blocks

- **Split.** About 2,700 lines with tests. Each part merges on its own, in this order:
  - **11a (~1,100):**
    - rights and seed grants;
    - `LinkedDocumentRunsOnly`;
    - the manifest cap and the memo;
    - `mapReconcile`;
    - open, line add, line check, close, complete;
    - `RunIDs`, `LineStanding`, `/runs` and `/runs/{id}` with live readiness.

    If review finds it too large, the reads move first into an 11a2.
  - **11b (~950):**
    - the void module (propose, approve, withdraw, close);
    - correction and profile closing;
    - corrections refuse linked runs;
    - the nine two-person commands;
    - the bulk-impact store.
  - **11c (~650):**
    - parts, lines, closes, documents and profile reads;
    - OpenAPI.
- **Provisional defaults (P, to be added to HYB-453).**
  - Q1: a synchronous open within `reconcile_sync_rows`, with no job.
  - Q2: installation-kind rights, so reconciliation runs in the installation workspace. The profile and the global caps are installation-wide.
  - Q5: reads need no `view_cost`, as in HYB-189.
  - The B2 rule: no link command, and voids and corrections refuse linked runs.
- **Owner question (B2).** What should unlink and relink mean, and should sealed links be rechecked for later charges? Today:
  - links are never removed;
  - a linked run that turns not ready blocks every charge approval for its customer and period with `evidence_stale`.

  Ways to reach that state:
  - a newer document revision;
  - superseded line evidence;
  - a sealed run that is later superseded;
  - a long `inputs_unavailable`.
- **Residuals.**
  - The billing dead end above.
  - Charge approval re-derives each linked run: one `Readiness` call and one record body per run, under the domain lock, with no cap on the number of links per customer and period (D02, N11).
  - The asynchronous open job.
  - Per-workspace rights and profile (Q2).
- **Blocked.**
  - HB-09-D: other bases, the final scope rule and independent prices.
  - D03: rounding lines.
  - W-12 and W-14: a pool balance command and `internal_cost`.
  - D02 and D06: final caps, retention and the `Evict` wiring (F1, F3, F5).
  - REC01, REC02, COM02 and FD07 stay NOT_RUN.

### 11.11 Design review round 1

The independent tenant, security and public-contract review returned CHANGES REQUIRED.

- **B1, detail codes do not reach clients.** `finish` drops them (`execute.go:405-424`). Commands now return bare codes, and the detail lives in the reads (11.3, 11.7). The test is now a `mapReconcile` unit test plus an HTTP pin.
- **B2, the billing dead end.** The link command is removed. Corrections also refuse linked runs; this is a module change with a test. The dead end is recorded as a residual and as an owner question (11.10).
- **N1.** Over the cap, readiness answers `inputs_unavailable`. `sync_rows_exceeded` is answered only at open. Tested.
- **N2.** The memo key, its scope, its pointer, the eviction check and a cross-workspace test (11.5).
- **N3.** `Resolve` maps unavailable, not found and evicted. The executor's conflict codes are now in the refusal order (11.3).
- **N4.** A lost proposer right closes the proposal as a success, and the closing is journaled, for all three flows (11.4).
- **N5.** The profile read is limited to the boot workspace. The per-workspace claim is narrowed to Q2 (11.2).
- **N6.** `item_type` is limited to `document_line`.
- **N7.** A failed computation after the open answers `open` with `internal=pending` and moves the revision. Tested.
- **N8.** A new module read, `LineStanding`.
- **N9.** `/runs` uses one id order with an `evicted` flag.
- **N10.** `LinkedDocumentRunsOnly` also refuses other bases. Replay safety is noted.
- **N11.** Charge-approval work per linked run is recorded as a D02 residual.
- **N12.** Only the `RunView` pin for pending voids is kept.
- **Split.** The split was reordered and re-estimated. Q1, Q2 and Q5 are now provisional defaults; Q3 is moot, and Q4 is replaced by the B2 question.

**Round 2.** The re-review returned APPROVE WITH CONDITIONS:
- **C1.** The refusal order in 11.3 now follows the executor's actual order.
- **C2.** The close operations take `entitled` and recheck under the module lock; replay refuses a close with another reason or without a pending proposal (11b).
- **C3.** The old-journal replay test holds correction and profile proposals, approvals and withdrawals (11b).

## Step 11a implementation

Implemented on branch `feat/HYB-193-step11-commands` from main `3cd3e11a`. Changes since the reviewed design are listed under Deviations. The change review is still outstanding.

- **Pins.** `reconcilecompat_test.go` is unchanged and passes: the HYB-225 binding print, the sample input review digest and the sample `RunSpec` digest. No encoded field was added. `RunView`, `Readiness`, `Op` and `hb_reconciliation_v1` are unchanged. The HYB-225 sample registry is built without the new option.
- **Rights.**
  - `run_reconciliation`, `explain_differences` and `approve_reconciliation_changes` are installation actions, exported as `auth.ReconcileRights()` and `gate.ReconcileRights()`.
  - `grantReconcile` seeds them to `sample-admin` and `sample-admin-2`, with a console-client grant. `sample-admin-3` and the member hold none.
  - `approve_reconciliation_changes` has no command until 11b.
- **Module.**
  - `NewRegistry(..., options ...Option)` takes the new option `LinkedDocumentRunsOnly()`. Under it, `open` refuses any basis other than `provider_document`, and any spec without a `DocumentLink`, with `document_link_required` (`ErrLinkRequired`), live and in replay. A nil option is `ErrInvalid`.
  - New reads: `RunIDs(workspace)`, live and evicted in one id order with an `Evicted` flag; `LineStanding(workspace, id)`, which returns `lines_current`, `lines_unchecked`, `line_evidence_superseded`, `inputs_unavailable` or `not_applicable`.
  - `documentStanding` now treats `sync_rows_exceeded` from the document port as `inputs_unavailable`, so an oversized manifest is temporary at readiness (N1).
- **Server.**
  - The production registry is built with `LinkedDocumentRunsOnly()` (`reconcilejournal.go`).
  - **Document adapter.**
    - `Total` refuses a latest document manifest above `reconcile_sync_rows` with `sync_rows_exceeded`, checked from the manifest view before any page is read.
    - `Line` now reads the manifest view first. It answers `inputs_unavailable` for an unavailable, oversized or evicted manifest.
    - A single-entry memo (`Server.reconcileMemo`, its own mutex) keys on the full `intake.Subject`, the manifest number and the document. It holds only the filtered record list. `Status`, the manifest view and the artifact checks still run on every call.
  - **Commands** (`reconcilecmds.go`):
    - `reconciliation.reconciliation_open`, `_line_add`, `_line_check`, `_close`, `_complete`.
    - Rationale required, step-up, `Mutating`.
    - `item_type` accepts only `document_line`; `category` excludes `rounding`; there is no customer field.
    - `Resolve`: a missing or stopped registry → `Unavailable`; `ErrNotFound` → `NotFound`; `ErrEvicted` → `Found`, with the run id as `Key`.
    - `mapReconcile` returns bare codes only.
    - **N7.** If computing the internal side fails after the open, the command answers `open` with `internal=pending` and `internal_refusal`; a journal failure is still refused.
    - Hold rows: all five refuse under a trust hold.
  - **Reads** (`reconcileread.go`):
    - `GET /api/v1/reconciliation/runs?after&limit` (≤ 100): one id order with `evicted` and `verdict_as_recorded`, no readiness.
    - `GET /api/v1/reconciliation/runs/{id}`: live `readiness`, live `line_standing`, and `recorded{verdict, reconciled, unchecked}`, plus the document and counted links. An evicted run answers its tombstone.
    - A stopped registry answers 503. Both reads are listed in OpenAPI `x-reads` with `x-additive`.
- **Tests.**
  - Module: `TestTheProductionRegistryRefusesUnlinkedAndNonDocumentRuns`, `TestRunIDsUseOneOrderWithEvictedFlags`, `TestLineStandingMatchesReadiness`, `TestAnOversizedDocumentManifestIsTemporaryAtReadiness`.
  - Server (`reconcilecmds_test.go`):
    - `TestReconciliationRunsThroughCommandsAndReads` runs open, repeat, line add, close, readiness `lines_unchecked`, check, ready, list and page bounds, then a newer revision turns readiness off while `recorded.reconciled` stays true. It also covers complete, internal item, rounding and customer-field refusals, and a mismatch.
    - `TestReconcileRefusalsExposeOnlyTheBareCode`, `TestEveryReconcileErrorMapsToItsBareCode`.
    - `TestReconcileCommandsRefuseAnAPIClientAndANonHuman`, `TestReconcileRightsAreSeededOnlyToTheTwoSampleAdministrators`.
    - `TestAnotherWorkspacesRunsAreIndistinguishableFromMissingOnes`: commands give a byte-identical 403, reads a byte-identical 404, and the list leaves the run out.
    - `TestAFailedComputationAfterOpenAnswersOpenAndMovesTheRevision`, `TestResolveAnswersUnavailableWhenTheJournalStopped`.
    - `TestTheManifestCapIsTemporaryAtReadinessAndRefusesAtOpen` (at, over and back under the cap), `TestOneReadinessReadScansTheManifestOnce`, `TestTheMemoNeverCrossesWorkspaces`.
    - `TestConcurrentOpensAdmitExactlyTheRunLimit` (`-race`, `reconcile_runs` = 10), `TestAnEvictedRunReadsAsATombstone`.
  - The setting ranges of `reconcile_sync_rows` (minimum, maximum, out of range, 0) remain covered by the step 1 settings tests.
- **Changed expectations.**
  - Installation actions 28 → 31, plus `ReconcileRights` (`modules/auth/explain_test.go`); the separation sweep includes `ReconcileRights` (`integration_rights_test.go`).
  - Mutating commands 276 → 281, with the five rows in `holdRefused`; the fixed grant call sites gain `reconcilecmds.go grantReconcile AddGrant`.
  - The `pending_history`, `applied_history` and `ceilings` result-authority snapshots change; with `seedReconcileGrants` removed the old values pass, so the change comes only from the seeded grants.
  - The reconcile no-float source count goes from 15 to 16 (`listing.go`).
  - The step 2 journal tests and the pool test opened caller-posted or non-document runs on the production registry, which the option now refuses. They now open linked document runs. The profile test now drops `provider_document` to show `scope_undetermined`, then restores it. The restart snapshot compares views, document links and profile versions, not readiness: the synthetic intake originals are not preserved, so readiness after a restart answers the temporary `inputs_unavailable`. The pool test now expects `document_link_required` for an internal cost.
- **Deviations.**
  - `/runs/{id}` shows no billing link, because the module has no read of one run's billing link, and no pending void, which is 11b. Both move to 11c.
  - The two 11a reads are in OpenAPI now, not in 11c.
  - The N1 fix touched `modules/reconcile/documents.go` (`documentStanding`), because readiness reads the total through the port.
  - The concurrency test opens through the registry under the domain read lock. Through HTTP, the per-user command rate limit, whose bucket never refills under the frozen test clock, turns concurrent calls into `rate_limited`.
  - The API-client and non-human refusals are tested by calling the handler; no assistant session is created.
  - A session in a second workspace cannot be created in this single-workspace server, so the gate refusal for such a session is not tested.

### Step 11a review fixes

The change review returned CHANGES REQUIRED.

- **B1, manifest immutability.**
  - `TestAPublishedManifestNumberNeverChanges` publishes manifest N and snapshots its content and records. It then publishes N+1, stages an artifact, abandons it and withdraws that revision, marks the original unavailable and reattaches it, and restarts twice. N stays byte-identical at every step.
  - The memo key now includes the manifest view's `Content`, so an entry stored for other content is never used. `TestTheMemoIsBypassedWhenTheManifestContentDiffers` shows the miss, the replacement and a hit for the same content.
- **N1.** `internal_refusal` now comes from an explicit allowlist, not from error text; anything else is `refused` (`TestInternalRefusalsUseAnAllowlist`). It is recorded as contract in 11.3 and 11.8.
- **N2.** After each restart, the restart test asserts that readiness holds only `not_closed` and `inputs_unavailable`, plus `superseded` for the older revision, and never `input_superseded`.
- **N4.** Checked again: with `seedReconcileGrants` removed, the old result-authority snapshot values pass; with it restored, the new values pass.
- **Residuals (N5, N6).**
  - The gate refusal for a session in a second workspace is not tested; this server cannot open such a session. Cross-workspace refusals are tested from the sample workspace against runs held in `workspace-b`.
  - The API-client and non-human refusals are tested by calling the handler; no assistant session is created.
  - Concurrent opens are tested through the registry, not through HTTP, because the per-user command rate-limit bucket does not refill under the frozen test clock.
  - The production `documentMemo` carries a `scans` counter used only by tests (N6); it is harmless.

## Step 11b implementation

Implemented on branch `feat/HYB-193-step11b-approvals` from the local step 11a commit `22124c26`, which is not yet merged. The change review is still outstanding.

- **Pins.**
  - `reconcilecompat_test.go` is unchanged and passes.
  - `RunSpec`, `Part`, `Line`, `RunView`, `Readiness` and `hb_reconciliation_v1` are unchanged. A pending void is held outside the run and is not added to `RunView` (N12).
  - `Op` gains only `Reason` (`omitempty`). `TestAJournalWrittenBeforeStep11ReplaysUnchanged` (C3) decodes every record of a journal holding correction and profile proposals, approvals and withdrawals, plus an immediate void, into a copy of the pre-step-11 `Op` with unknown fields refused. Each record re-encodes to the same bytes, and the journal replays to the same state after one and two restarts.
- **Module.**
  - **Voids** (`voids.go`): `ProposeVoid`, `ApproveVoid`, `WithdrawVoid`, `CloseVoid`, plus the reads `PendingVoid` and `PendingProposers`. Journal kinds `void_propose`, `void_approve`, `void_withdraw` and `void_close` reuse `Op.ID`, `Op.Void` and `Op.Actor`.
    - One pending void per run. A pending void and the last decided one live in the workspace, not in the run.
    - Refused at proposal and at approval: a run whose billing or document artifact a sealed bundle cites (`ErrSealedBundle`, through the sealed-bundle port, skipped in replay); a marked sealed run (`ErrSealedBundle`); a billing-linked run (`ErrBillingLinked`, `billing_linked`); a run with a pool balance (`ErrPoolHeld`, `pool_balanced`). All wrap `ErrRejected`.
    - A run already voided with another reason answers `ErrConflict`; with the same reason, `ErrRejected`.
    - Approval refuses the proposer, a proposer or approver without the right (`ErrRejected`), and rechecks the blocks under the lock.
    - A pending void keeps the run from eviction (`protected`). Eviction drops the run's decided void.
  - **Closing (N4, C2).** `CloseVoid`, `CloseCorrection` and `CloseProfile` take `entitled` and refuse with `ErrRejected` while `entitled(proposer)` holds, under the module lock. Journal kinds `void_close`, `correction_close`, `profile_close` record the trigger in `Op.Actor` and `requester_lost_right` in `Op.Reason`. A closed correction stays in the correction history with state `closed`; a closed profile proposal is dropped, like a withdrawal.
  - **Replay (C2).** A record whose kind is a closing must carry `Op.Reason` = `requester_lost_right`, and any other record must carry none. A closing replays with an `entitled` that admits nobody, so it fails when no matching proposal is pending. Every void and closing record must change what is stored.
  - **B2.** `ws.blocked` refuses a correction when a non-voided run above `to` has a billing link (`ErrBillingLinked`), after the sealed check. It applies at proposal, at approval and in replay.
- **Server.**
  - **Commands** (`reconcileapprovals.go`): `reconciliation.reconciliation_void_propose|approve|withdraw` (run target, `reason` enum = `operator`), `reconciliation.document_revision_correct_propose|approve|withdraw` (collection, `issuer`, `account`, `document`, `from`, `to`) and `reconciliation.reconcile_profile_propose|approve|withdraw` (collection; propose takes `base` and `bases`, approve and withdraw take `version` and `bases`). All need `approve_reconciliation_changes`, require a rationale and step-up, and refuse an API client or a non-human answer.
    - Approvals declare `self_approval_denied` and `approval_stale`. Order: a missing or different pending proposal `invalid_stage`; the proposer `self_approval_denied`; for a profile, stated `bases` that differ from the pending proposal `approval_stale` with nothing closed (HYB-468); a proposer without the right closes the proposal and answers 200 `closed` with `reason: requester_lost_right` and a new revision; otherwise the module approves with `entitled`, and `ErrConflict` answers `approval_stale`.
    - `entitled(actor)` = the session workspace is the boot workspace and `holdsRight(actor, approve_reconciliation_changes)`.
    - Profile commands refuse a session outside the boot workspace with `permission_denied` (N5). The profile proposal fixes every field except `bases` to the implemented values.
  - **Trust hold.** Propose and approve refuse (`reasonChange`); the three withdrawals are allowed (`reasonPending`).
  - **Bulk impact.** A `reconciliation_proposals` store, not rechecked, counts pending voids and corrections of the boot workspace and a pending profile proposal.
  - **OpenAPI.** Unchanged; no new read in 11b.
- **Tests.**
  - Module (`voids_test.go`): `TestAVoidNeedsTwoPeople`, `TestAVoidIsRefusedForASealedLinkedOrBalancedRun` (live and in replay), `TestAPendingVoidReplaysAndStaysOutOfRunView`, `TestALostRightClosesTheProposal` (each flow: the guard, replay, another reason, no reason, another kind, another proposal, no pending proposal, a repeated closing, a reason on another record), `TestAClosedCorrectionStaysInTheHistory`, `TestAFailedVoidOrClosingWriteStopsTheRegistry`, `TestAJournalWrittenBeforeStep11ReplaysUnchanged`. `billing_test.go`: `TestACorrectionRefusesALinkedRun` (live, after a restart, and a forged approval record).
  - Server (`reconcileapprovals_test.go`): `TestReconcileTwoPersonFlowsRunThroughCommands`, `TestReconcileApprovalsRefuseTheProposer`, `TestALostProposerRightClosesTheProposal`, `TestReconcileApprovalCommandsRefuseAnAPIClientAndANonHuman`, `TestTheProfileIsChangedOnlyInTheInstallationWorkspace`, `TestAnotherWorkspacesProposalsAreIndistinguishableFromMissingOnes`, `TestAVoidIsRefusedForASealedOrLinkedRunThroughCommands`, `TestAPendingVoidLeavesTheRunReadUnchanged` (with the bulk-impact count), `TestAFailedProposalWriteStopsTheRegistry`, `TestReconcileApprovalFieldsAreValidated`.
- **Changed expectations.**
  - `TestBillingLinksAndSealedBundles`: a linked but unsealed run is no longer correctable; the proposal now answers `ErrBillingLinked` (B2).
  - `TestACorrectionBeforeSealingVoidsTheLinkedRun` is replaced by `TestACorrectionRefusesALinkedRun`; it asserted the behaviour B2 removes.
  - `TestASealedBundleIsFoundEvenWithoutTheMark` and the server's `TestAnUnmarkedSealedBundleStillRefusesTheCorrection` now propose before linking, so the approval still reaches the sealed-bundle check; the sealed-bundle refusals are unchanged. The "bundle of another workspace" case now answers `ErrBillingLinked` instead of succeeding.
  - The reconcile no-float source count goes from 16 to 17 (`voids.go`).
  - Mutating commands 281 → 290, with the six propose and approve rows in `holdRefused` and the three withdrawals in `holdAllowed`.
  - The test `dump` also prints pending and decided voids.
- **Deviations.**
  - Void commands also carry `reason` on approve and withdraw, and the module checks it against the pending proposal, so an approval names what it approves.
  - The cited check for voids uses the run's billing and document artifacts, as retention does, not only billing artifacts as corrections do.
  - A pending void on a run that a correction then voids stays pending until it is withdrawn or closed; its approval answers `approval_stale`.
  - The API-client and non-human refusals and the profile's boot-workspace refusal are tested by calling the handler, as in 11a.
  - The server-side pool refusal is not tested through a command; there is no server pool command (W-12), so it is covered in the module only.
- **Residuals.**
  - Reads of pending voids, corrections and the profile remain 11c.
  - The step 11a residuals stand: no session in a second workspace, no assistant session, concurrent opens through the registry only.
  - `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (`normalizecompat_test.go`) fails with a different `engine` digest on this branch and also on the unchanged step 11a commit `22124c26`; it is not caused by 11b and is left for root to triage.

## Step 11b review carry-forwards

The change review approved step 11b with no blocking findings.

- **Pending void after a correction void.** A void still pending on a run that a correction voids answers `approval_stale` and keeps the run from eviction until it is withdrawn or closed. Preferred later fix: `ApproveCorrection` closes, journaled, any pending void on a run it voids.
- **Cited document artifacts.** A void is refused when a sealed bundle cites the run's document artifact. If bundles come to cite document originals routinely, those runs can never be voided; revisit then.
- **Tombstones.** Eviction drops the decided void's proposer and approver; only the journal keeps them. Added to the step 10 F2 tombstone item.
- **Step 11c and 12.** Commands answer the bare `invalid_stage` for sealed, linked, pool-balanced and cited refusals. The 11c reads must show why a void or correction would be refused, so step 12 can explain it.

## Step 11c implementation

Implemented on branch `feat/HYB-193-step11c-reads` from the local step 11b commit `f5129651`, which is not yet merged. The change review is still outstanding.

- **Pins.**
  - `reconcilecompat_test.go` is unchanged.
  - `RunSpec`, `Part`, `Line`, `RunView`, `Readiness`, `Op` and `hb_reconciliation_v1` are unchanged. No journal kind was added.
  - No command definition, refusal, field or mapping changed.
- **Module** (`standing.go`).
  - `Refusals(workspace, id)` answers, live, the reasons a void and a correction voiding the run would be refused:
    - void: `cited_by_sealed_bundle` (through the sealed-bundle port, over the run's billing and document artifacts), `voided`, `sealed_bundle`, `billing_linked`, `pool_balanced`;
    - correction: `cited_by_sealed_bundle` (billing artifact only, as corrections check), `sealed_bundle`, `billing_linked`, `run_open`, `superseded` (a revision below the current one, which a correction from the current revision refuses);
    - `inputs_unavailable` in place of the citation when the port fails.
    The reasons follow the order in which the commands check them, so the first reason is the one the command meets.
  - `CorrectionBlockers(workspace, issuer, account, document)`: every non-voided live run of the document with correction reasons, plus every evicted non-voided run (`evicted`), with its revision, in revision and id order, capped at `Listed` with the total. A correction to `to` is refused when any blocker's revision is above `to`.
  - `RunBilling(workspace, id)`: the run's billing link, or none.
  - **Shared predicates.** `voidBlocked` and the correction check in `ws.blocked` now take their first reason from the same `voidReasons` and `correctionReasons` lists, mapped back to the same errors (`ErrSealedBundle`, `ErrBillingLinked`, `ErrPoolHeld`, `ErrRejected`). The sealed-bundle port call moved into `sealedBox.citing`, used by `citedRun`, `cited` and the reads. Order and errors are unchanged; the module suite, including the replay and forged-record tests, passes unchanged.
- **Server** (`reconcilerecords.go`, `reconcileread.go`, `boundary.go`).
  - `/runs/{id}` adds `billing_link` (`customer`, `period`, `artifact`, `bundles_as_recorded`, `sealed_as_recorded`, `linked`), `pending_void` (`reason`, `state`, `proposer`, `proposed`), `pool_balance` and `refusals{void, correction}`. Absent values are `null`.
  - `/runs/{id}/parts` and `/runs/{id}/lines` (`after`, `limit` ≤ 100): a page with `total`. Lines carry `check_as_recorded`; live line standing stays on `/runs/{id}`. An open or non-document run answers 422 `invalid_stage`, as the module refuses it.
  - `/runs/{id}/closes`: every recorded close with `verdict_as_recorded`.
  - `/documents?issuer&account&document` (all required): `current_revision`, `current_runs` (`verdict_as_recorded`), `superseded{total, runs}`, `pending_correction`, `corrections` (history with closings) and `correction_blockers{total, runs}`.
  - `/profile`: `active` and `pending` (with proposer). A session outside the boot workspace answers 403 `permission_denied` (N5).
  - Every read uses the session workspace, the CSRF header and the reconcile rights, refuses unknown query names, and answers a foreign or missing id with the same 404. Sub-reads of an evicted run answer its tombstone, the same body as `/runs/{id}`.
  - **OpenAPI.** All seven reconciliation reads are in `x-reads` with `x-additive`. Parts and lines list `invalid_request` and `invalid_stage` under 422. The profile read states its installation-wide scope in `x-tenant`.
- **Tests.**
  - Module (`standing_test.go`): `TestTheRefusalStandingMatchesWhatTheCommandsRefuse` (plain, open, linked, sealed, cited, balanced and voided runs; for each, the first reason equals the error that `ProposeVoid` and `ProposeCorrection` actually return, and an empty list means both succeed; repeated with the evidence port failing), `TestTheCorrectionBlockersMatchWhatACorrectionRefuses` (superseded, evicted, the cap), `TestTheRunBillingLinkIsReadPerWorkspace`.
  - Server (`reconcilerecords_test.go`): `TestTheRunSubreadsShowPartsLinesAndCloses` (open run refused, shapes, recorded checks, `limit` 0, 100 and 101, negative `after`, unknown names, a member, no CSRF header), `TestAnotherWorkspacesRecordsReadAsMissing` (every run read and the document read, byte-identical 404), `TestAnEvictedRunsSubreadsAnswerItsTombstone`, `TestTheReadsExplainEveryVoidAndCorrectionRefusal` (superseded, linked, sealed, the document blockers; each cross-checked by issuing the void and correction commands), `TestTheReadsExplainACitedRun` (an unmarked sealed bundle), `TestTheReadsExplainAPoolBalancedRun` (a pool port set on the registry; the void is refused and the correction succeeds, as the read says), `TestTheDocumentReadShowsThePendingCorrectionAndItsClosing`, `TestTheProfileIsReadOnlyInTheInstallationWorkspace`.
- **Changed expectations.**
  - `TestAPendingVoidLeavesTheRunReadUnchanged` becomes `TestAPendingVoidShowsOnlyInItsOwnField`: the run read now shows the pending void (11a deviation, moved to 11c), so the test asserts that only `pending_void` changes. N12 concerned `RunView`, which is still unchanged.
  - The reconcile no-float source count goes from 17 to 18 (`standing.go`).
- **Deviations.**
  - The run read shows the pending void only, not the last decided void.
  - The pool-balanced case is tested by setting a pool port on the production registry in the test; there is still no server pool command (W-12).
  - The profile read's boot-workspace refusal is tested by changing the server's boot workspace for one request; this server cannot open a session in a second workspace.
- **Residuals.**
  - `failCode(commands.InvalidStage)` has no rule in `moduleRules`, so by code reading `readNormalizationRows` would call `WriteHeader(0)`, which `net/http` rejects with a panic, for a refused stage. This was not exercised. The reconcile reads use an explicit 422 instead; the normalization read is left for a separate fix.
  - The step 11a and 11b residuals stand.

## Step 11c review carry-forwards

The change review approved step 11c with no blocking findings.

- **Cost.** `CorrectionBlockers` asks for citations for every billed blocker before truncating to `Listed`; sort and truncate first. Per-read port lookups are a D02 item.
- **Step 12 labels.** The correction `superseded` reason applies only when `to` is below the blocker's revision; label it that way. Drop `bundles_as_recorded` if the screen does not need bundle ids.
- **Found outside this step.** The normalization rows read answers 500 instead of 422 for a non-closed run; filed separately.
