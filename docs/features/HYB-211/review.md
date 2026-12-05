---
type: VerificationRecord
title: HYB-211 review record
description: Records the independent design review of the HYB-211 design and, per step, the change reviews, findings, resolutions and re-reviews; design review round 1 returned CHANGES REQUIRED and its corrections are folded in.
status: draft
ticket: HYB-211
updated: 2026-12-05
tags: [HYB-211, W-19, commitment]
sources:
  - resource: design.md
---

# HYB-211 review record

## Design review outcome (round 1)

Round 1 was held on 2026-12-05 by an independent read-only reviewer on revision `bba5e7f7`, covering financial, tenant and permission, public contract, DBA and security ([design](design.md) section 12). Outcome: **CHANGES REQUIRED**, with corrections C1 to C12. All are folded into the design (section 14 there). A bounded re-review of C1 to C12 is required before step 1 starts. The reviewer's full text was relayed by root; the conditions below restate it per step.

| Round | Revision | Reviewer role | Outcome | Findings | Resolution |
| --- | --- | --- | --- | --- | --- |
| 1 | `bba5e7f7` | Independent read-only design reviewer | CHANGES REQUIRED | C1 to C12 | Folded in; re-review pending |
| 2 | `5eb01206` | Bounded re-review of C1 to C12 | PASS | design.md resolves C1 to C12 with the root decisions on C8 and C9; per-step rows completed by root with the reviewer's exact text | Step 1 may start |

**Per-step conditions.**

| Step | Condition from round 1 |
| --- | --- |
| 1 | The per-workspace lock keeps the HB-210 `prepaid_exceeded` guarantee under concurrency; the race test also covers an exchange pair and a payer move within one workspace; an exchange counterpart or move payer in another workspace is `not_found`; the registry-wide clock maximum is updated by a compare-and-swap loop; `Restore` and audit hold every space lock or run before the registry is shared; the indexed duplicate check equals the scan (P8) |
| 2 | Move payers and exchange counterparts are in the same workspace (`not_found` otherwise); the union scope applies only within one payer; a payer move produces `payer_moved_in_month`, tested alone and in order with the other reasons (C1, C12) |
| 3 | Credits never carry part `prepaid` (`ErrInvalid`); P2 equality holds at the last term month and at a cancellation end month (C2, C10) |
| 4 | P1a and P1b replace P1, each side computed from the facts against `big.Rat`; sale rounding is only in P6; unattributed cost is a used line without approved attribution and holds; a customer in `RecoveredCustomers` whose ledger total is below its share reads as an unrecovered balance, never as zero (C2) |
| 5a | Inputs and ports only, split from the snapshot (C12) |
| 5b | `payer_moved_in_month` in both payers, cleared only by a two-person assignment; each line allocated in at most one released snapshot (P4); release compares every cited item under the lock; one released, non-stale snapshot per payer-month; releaser is neither the preparer nor an author or approver of anything cited; only `operate_commitments` prepares (C1, C4, C5); P10 includes an older released snapshot marked `stale` when a newer one is released |
| 6 | The `snapshot_prepare` op records the full usage answer (keys, list cost, commitment reference) in parts, with the usage count key, run and manifest; replay re-judges holds from recorded answers (C3); allocation, sale and snapshot labels are pinned per algorithm version, so replay recomputes with the recorded label's algorithm; a journal holding two released, non-stale snapshots for one payer-month fails `ErrConfig` |
| 7 | Trust-hold rows rebase with HYB-203 steps 9 and 10a and the total is recomputed; another workspace gets a byte-identical `not_found` on every read and command |
| 8 | Restale hooks cover both the commitment-target and the usage-target count keys and are an optimisation only; a test changes a cited count key while the server is stopped and shows the change caught at use (`evidence_stale`) (C3) |
| 9 | Release separation and release check as 5b, enforced at the command; the actor and time of `acknowledge_loss` are recorded in the release op (C4, C5) |
| 10a | Re-ask completeness and reconciliation ports and compare the usage run (`evidence_stale`); covered-row claim source is the rating line ID before exclusion, recorded in `Result.CommitmentCovered`; exclusion per usage key before netting, mixed netted groups hold `partial_coverage`; stacking refusal for minimum, maximum, flat inclusion and basis fee; independently priced components rate every row; no prepaid recovery; v12 accumulates v11 and `Commitment`, `candidateSchema` tests v12 first and keeps the v8 to v11 bindings; commitment charges derive FX needs; charge approval refuses commitment-bound candidates until 10b; allowed files include `evidencerestrict.go`, `formulaimpactrun.go`, `preservationseal.go`, `candidatecapture.go`; waits for HYB-215 cross-scope fingerprint comparison (C3, C6, C7, C8, C9, C11, C12); a v12 candidate carrying formula v8, FX v9, pricing v10 and pool v11 members round-trips through every re-rating path with those bindings unchanged; end to end, a covered row restated so that it is no longer covered is refused `usage_restated` |
| 10b | Every execution re-asks the ports; a late credit is a correction revision (stale snapshot, `would_differ`, reversal); a correction reverses both the `cmc-` charge application and the covered-row applications; the customer read is tested against R26: no other customer, customer count, MSP result, `below_cost` or unattributed part appears (C3, C10) |
| 11a, 11b | No additional condition beyond the design |
| 12 | The AUD-DB-09 matrix has explicit cells for 0% utilisation, a late credit as a correction revision and a refund after cancellation against P2 at the cancellation end month (C10); the DBA checks the size of `snapshot_prepare` op parts at `commitment_usage_rows` = 100,000 against `commitment_journal_mib` and its reserve |

## Step reviews

Each step adds its own section with the reviewed revision, review class, outcome, findings, re-review and the mutation-pass summary for module steps.

### Step 1. Per-workspace lock and source index

Branch `feat/HYB-211-step1` from main `a15257da`. Review class: financial, DBA. Change review: not yet held.

**Delivered.**

- One lock per workspace under a short top lock for the workspace map (`modules/commitment/registry.go:82-100`).
- A registry-wide clock maximum, advanced by a compare-and-swap loop and read inside the workspace lock (`registry.go:69-80`, `:99`).
- A per-workspace source index keyed by provider, payer account and source, holding each period's highest and last sealed revision (`modules/commitment/index.go`). It is updated at `registry.go:259` and `:349` and replaces the HB-210 scan at `registry.go:321`.
- `Limits.Workspaces`: 0 means 1,000, bounded at 100,000 (`types.go`). A lookup never creates a workspace.

**Conditions of the step 1 row.**

| Condition | How it is met | Status |
| --- | --- | --- |
| `prepaid_exceeded` under concurrency | The prepaid sum at `registry.go:331-344` runs under the workspace lock. `TestConcurrentSealsAgainstThePrepaidAmount` (unchanged) and `TestPrepaidHoldsUnderConcurrencyBesideAnotherWorkspace` (`concurrency_test.go:67`) cover all written, 140 of 150 and 170 of 150, with another workspace active | Met |
| Exchange pair and payer move in one workspace under race | `TestAnExchangePairInOneWorkspaceIsLinearizable` (`concurrency_test.go:150`) and `TestAPayerMoveInOneWorkspaceIsLinearizable` (`:166`): every concurrent outcome equals one of the two sequential orders. Versions do not exist until step 2, so the shapes HB-210 already has are used: a line moved from c1 to c2 of one payer, and the same source under two payers | Met with HB-210 shapes; with versions in step 2 |
| Counterpart or move payer in another workspace is `not_found` | Every operation against a commitment of another workspace, or a missing workspace, answers `not_found` (`concurrency_test.go:193`); the index is per workspace. The version API that names counterparts and payers is step 2, which carries this test for those fields | Structural here; explicit test in step 2 |
| Clock maximum by compare-and-swap | `registry.go:69-80`; `TestTheClockMaximumUnderContention` (`concurrency_test.go:310`) and `TestTheClockMaximumAcrossWorkspaces` (`:227`); `TestWriteTimesFollowTheLockOrderInAWorkspace` (`:354`) shows the clock is read inside the lock | Met |
| `Restore` and audit hold every space lock or run before sharing | No `Restore` or audit exists in step 1, and no step-1 code reads across workspaces. Carried to step 6 | Carried to step 6 |
| Indexed duplicate check equals the scan (P8) | `TestIndexedDuplicateEqualsTheScan` (`index_test.go:83`): 1,500 random histories over two providers and two payers. Before every seal the scan copied from HB-210 is compared with the seal's `duplicate_source`, and after every operation the index equals one rebuilt from scratch, with no empty holder sets. Both outcomes are reached | Met |

**Deviation for the reviewer.** Design 4.1 lists usage-key and payer-month indexes. They have no consumer until steps 3 and 5 (`design-first.md`: no extension without a consumer), so each is built in the step that first reads it.

**Checks** (2026-12-05, macOS arm64, `/private/tmp/hyb2111`):

| Check | Result |
| --- | --- |
| `gofmt -l modules/commitment` | PASS (no output) |
| `go vet ./modules/commitment`; `GOOS=linux GOARCH=386 go vet ./modules/commitment`; `GOOS=linux GOARCH=386 go test -c ./modules/commitment` | PASS; builds only, nothing run on 386 |
| `go build ./...` | PASS |
| `go test -race -count=1 ./modules/commitment` | PASS |
| `go test -race -count=10` on the concurrency, limit and tenant tests | PASS |
| `go test -count=3` on the property tests | PASS |
| Files at or under 1,500 lines; no comments or floating point in `index.go` (`TestTheIndexHasNoFloatingPointOrComments`) and the HB-210 scan list | PASS |

**Mutation pass.** 21 hand mutants were run with `go test -race -count=1`, each file restored and read back. 21 were killed.

- In the first pass, four survived:
  - the cleanup of empty holder sets;
  - locking the space while still holding the top lock;
  - `Store` in place of compare-and-swap;
  - reading the clock before the workspace lock.
- Tests were added for each: the empty-set check, `TestAWaitingWorkspaceDoesNotHoldTheOthers`, the publish-and-compare clock test, and the seal-versus-write time order. All four are now killed.
- The other 17 mutants were killed in both passes: inverted and dropped holder checks, highest-only and last-sealed-only indexes, keys without payer or provider, missing reindex at record or seal, no space lock, the workspace limit at `>` or skipped, lookups creating workspaces, a never-advancing clock, a wrong default, and the bounds of `Workspaces`.

## Design re-review outcome

Round 2 on 5eb01206: `design.md` PASS. The per-step condition rows for steps 1, 2, 4, 5b, 6, 7, 8, 9, 10a, 10b and 12 were completed by root with the reviewer's exact text. Optional for the step 5b PR: drop the duplicate acceptance line "Release by the preparer is refused". The prepare-time `evidence_stale` check compares revisions only; the release check, which compares every cited item, stays the gate.

## Step 1 review outcome

Independent financial and DBA review of c07d84cd: APPROVE. The top lock is held only to find or create a space and is released before the space lock is taken, so no path holds two locks and a busy workspace never blocks another; the registry-wide clock never goes backwards. The source index equals the HB-210 scan and is rebuilt after the only two writes that change it. The `Workspaces` limit refuses a new workspace with `ErrLimit` and never leaves an empty space behind. The deferrals of conditions 2, 3 and 5 and of the usage-key and payer-month indexes are accepted.

Carried forward:

1. Step 2: explicit tests that an exchange counterpart and a move payer in another workspace answer `not_found`, and the exchange and move race repeated with real versions. Decide the source-index key: either narrow P4 to "(provider, payer account)" or key the index on (provider, source); if it stays per payer, it uses the commitment's identity payer (`st.c.PayerAccount`), not the payer of the version in force, so a moved commitment keeps one key.
2. Step 3: the usage-key index with an equivalence test against a scan.
3. Step 5b: the payer-month index with an equivalence test against a scan.
4. Step 6: `Restore` and audit hold every space lock or run before the registry is shared.
