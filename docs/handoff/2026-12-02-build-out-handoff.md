---
type: Handoff
title: Build-out handoff as of 2026-12-02
description: State of main after PR 700, finished and in-progress tickets, the exact next steps for HYB-193, the remaining build-out order, open owner decisions, residual issues and the working procedure used for every step.
status: stable
updated: 2026-12-02
---

# 1. State of main

- **Main.** `main` is at the merge of PR 700 (`71003d33`). Every completed step is merged and has read back as MERGED.
- **Open work.** There are no open pull requests and no uncommitted work from this build-out.
- **Owner direction in force.**
  - 2026-11-29: build out in plan order. Undecided values become provisional, changeable installation defaults (register HYB-453). External systems are synthetic. Polish, review and security findings go to issues for a later term.
  - Each finished step is merged immediately.

# 2. Tickets finished in this build-out

Each ticket below was built in ordered steps. Every step had an independent review, and every blocking finding was fixed and re-reviewed before merge.

| Ticket | Work item | PRs | Residuals | Screen polish |
| --- | --- | --- | --- | --- |
| HYB-181 | W-34 jobs, outbox, inbox, ERP ledger | 637–646 | HYB-457, HYB-456 | — |
| HYB-191 | W-08 evidence preservation | 642–654 | HYB-459 (step 8, owner decisions) | HYB-458 |
| HYB-185 | W-05 synthetic source adapter, AR-02 trust push, collections | 655–665 | HYB-460 | — |
| HYB-187 | W-06 intake bytes, extraction, publication | 666–678 | HYB-462 | HYB-461 |
| HYB-189 | W-07 normalization (step 11 blocked) | 679–690 | HYB-464 | HYB-463 |

Owner screen acceptance for every screen above is tracked in HYB-451.

# 3. In progress: HYB-193 (W-09 reconciliation)

- **Design.** `docs/features/HYB-193/design.md` (PR 691). Every step has its own implementation section and its review carry-forwards.
- **Merged.** Steps 1–9 are merged (PRs 692–700).
  1. Locks and limits
  2. Journal and the versioned two-person profile
  3. Revision correction and completion
  4. Document namespace in intake
  5. Internal side from counted runs
  6. Line checks
  7. Readiness separate from cost status
  8. Billing and evidence link
  9. Pool port

**Remaining steps.**

- **Step 10, retention.** Keep `Evict` unwired until `keep` covers runs cited by evidence bundles, captures, holds, links and pool balances, each with a test. Keep facts (counted, conflict, sealed, corrections) as tombstones.
- **Step 11, commands, permissions and reads.**
  - The journaled production registry must refuse provider runs that have no document link (a constructor option), with a test.
  - Every link command checks live readiness first.
  - Actors and workspaces come from the session.
  - Two-person approvals recheck the proposer.
  - Any synchronous work is capped.
- **Step 12, screen S06.** Use the shared `CommandPanel` refusal behaviour. Show live readiness and line standing, never `RunView.Reconciled` alone; label it "as recorded". Show the `internal_zero` note, cost `undetermined`, and `quantity_unmatched` or `price_unmatched` truthfully. Run a ui-designer review. The owner verifies the screens.

**Truthful blocks already in place.**
- An independent price is never ready in production, because normalize carries no charge identity (HB-09-D).
- `internal_cost` and pool balances answer `cost_pool_unavailable` until W-12 and W-14.
- Bases other than the provider document need a customer resolved from the workspace's own bindings before they can become ready.

**Ticket housekeeping.**
- The machine claim (mac_mini) is released with this handoff.
- When the ticket closes, file its residuals as an issue, as was done for the earlier tickets.

# 4. Remaining build-out order

1. **Phase B:** finish HYB-193, then HYB-195, HYB-197 and HYB-201.
2. **Phase C:** HYB-179, HYB-207 and HYB-209, then HYB-205, HYB-215, HYB-199, HYB-203, HYB-211, HYB-213 and HYB-220.

**Blocked on the owner.** These are In Progress or Todo, but blocked:
- HYB-34, HYB-45, HYB-225, HYB-308, HYB-340 and HYB-341.
- HYB-317 and HYB-427, which wait for phase C modules.

# 5. Open owner decisions

| Decision | What it blocks | Issue |
| --- | --- | --- |
| AR-05 rule for document originals | PDF, HTML, SVG and Excel-saved workbooks are refused as `fields_not_checked` | HYB-462 |
| Durable evidence bytes (HYB-191 in-memory decision) | Every original is `bytes_unavailable` after a restart until re-attached | HYB-462 |
| D07 | Real providers, verified declarations, antivirus scanner (operational uploads refused with `scan_not_run`), OCR, real mappings, QA-07 cost values | HYB-460, HYB-462, HYB-464 |
| D05 | Authority between overlapping exports; keeping one row of a duplicate key | HYB-460, HYB-464 |
| D03 | Final precision and rounding (normalize default 12.4; reconcile has no rounding) | HYB-464, HYB-193 |
| D06 | Final retention; `Evict` stays unwired in intake, normalize and reconcile | HYB-462, HYB-464 |
| HB-09-D | Reconciliation scope, `billing_basis` values, price evidence semantics | HYB-193 |
| FOCUS rights review (`LICENSING.md`) | HYB-189 step 11, the FOCUS subset target | HYB-464 |
| HYB-191 step 8 | Contract-to-evidence bridge (QA-02) | HYB-459 |
| RT-01 Apply prerequisites | Envelope durability, counting only through the effective collection, per-kind consumption | HYB-460 |

# 6. Working procedure

**One step = one branch = one PR.**
1. Open a worktree under `/private/tmp/<ticket><step>` from `origin/main`.
2. Implement and run the checks, with the server suite always alone: `go test -count=1 -timeout 40m ./apps/api/...`. It now takes about 30 minutes.
3. Get an independent review: financial, tenant, security or public contract as the step requires.
4. Fix blocking findings and get a bounded re-review.
5. Merge `origin/main` into the branch, then soft-reset onto `origin/main` only after confirming it is an ancestor. Gate on staged deletions, file scope and generated files. Commit with the ticket reference.
6. Open the PR, merge, and read the state back as MERGED.
7. Remove the worktree and branch, and comment on the Linear ticket.

**Rules learned in this build-out:**
- Any new field in an encoded type is `omitempty`. Pin tests guard the preserved digests; if a pin would change, stop and fix the encoding instead of changing the pin.
- Replay uses the recorded settings and recorded link state. A failed journal write stops the registry.
- Separate temporary unavailability from permanent supersession.
- Consumers recheck links and readiness at use. Recorded flags are never authoritative.
- A zero value means the conservative setting.
- Refusals report what was actually checked, never a false pass.
- Do not move code to pass a guard test. Put it where it belongs.

**Environment:**
- The owner's demo runs on ports 8820 (API) and 8831 (console). Never run `pkill`.
- Rendered checks use ports 8850 and 8851 with a temporary `zz-vite.config.ts`, and stop servers only by their own process ids.
- Linear goes through `scripts/linear_workspace.py`.

# 7. Leftover worktrees not from this build-out

`.claude/worktrees/agent-a42fb25efc0d38176` and `.claude/worktrees/agent-a90c22e645160240b` sit at `35e2d4c9` (2026-10-19, PR 18). They hold uncommitted planning edits:
- screen specs and a screen binding register;
- data-ownership schemas and source-relationship bindings.

These edits were not made during this build-out and were left untouched. The owner should decide whether to keep or discard them.
