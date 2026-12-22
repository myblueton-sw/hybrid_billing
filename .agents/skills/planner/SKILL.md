---
name: planner
description: Sequence approved Hybrid Billing work into dependent implementation steps with acceptance evidence and review scope.
---

# Planning and step breakdown

Start from the earliest unfulfilled business dependency identified by the owner or hb-product-fit. Preserve the agreed milestone boundary between pre-issuance review and live external operations.

Adapted from Addy Osmani's `planning-and-task-breakdown` skill (MIT; see `NOTICE.md`). The verbatim original and its definition-of-done reference are under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text.

Root owns the PM and planner responsibilities. The planner produces a plan; it does not start implementation, claim machines, create branches or approve its own plan where independent design review is required.

## When to use

- A ticket or feature design must be split into implementable steps.
- The order of steps is not obvious, or several modules are involved.
- Work may be parallelised across worktrees.

Not needed for a single-file change with obvious scope, or when the design already lists well-formed steps.

## 1. Plan read-only

Read the ticket (goal, scope, acceptance criteria, dependencies), the feature design, the contracts it touches, the owner decision register and the current handoff (`docs/handoff/`). Identify existing patterns, risks and unknowns. Write no code while planning.

Separate facts, assumptions and unknowns. An open owner decision (for example D03 precision, D05 export authority, D06 retention, D07 real providers) is a dependency, not something to resolve in the plan. Under the owner's 2026-11-29 direction, an undecided value may become a provisional, changeable installation default only where that decision is already registered; never invent a new default silently. External systems are synthetic.

## 2. Map dependencies

Map what depends on what, bottom-up. A typical order in this repository:

```
contract or encoded type ── migration or store
        │
        ├── module logic (locks, journal, revisions, readiness)
        │       │
        │       ├── commands, permissions, reads (session actor, tenant scope, caps)
        │       │       │
        │       │       └── console screen (shared refusal behaviour, truthful states)
        │       │
        │       └── retention and replay
        └── documentation reconciliation in the same ticket
```

Implementation follows the dependency graph. Truthful blocks (ports that answer unavailable until their dependency lands) are preferable to fabricated values when a dependency belongs to a later ticket.

## 3. One step = one branch = one PR

Each step is a vertical increment that leaves `main` working and can be reviewed on its own. Per the handoff working procedure, each step:

1. opens an isolated worktree from `origin/main` on its own ticket branch;
2. implements and runs its checks, with the full server suite run alone (`go test -count=1 -timeout 40m ./apps/api/...`, roughly 30 minutes);
3. gets the independent review its risk class requires (financial, tenant, security or public contract);
4. fixes blocking findings and gets a bounded re-review;
5. merges `origin/main` into the branch, confirms ancestry before any soft reset, and gates on staged deletions, file scope and generated files before committing with the ticket reference;
6. opens the PR, merges only with existing authorization, and reads the state back as MERGED;
7. removes the worktree and branch and comments on the Linear ticket.

The plan assigns each step its review class up front so that the reviewer can be scheduled.

## 4. Write each step

```markdown
## Step N: <short title>

Ticket: <id>   Branch: <type>/<ticket>-<short-description>
Goal: one paragraph.
Acceptance criteria:
- [ ] specific, testable condition
Verification:
- [ ] focused tests: <command>
- [ ] suites required by this step: <commands>
- [ ] rendered check if a screen changes (hb-screen-regression)
Review class: none | financial | tenant | security | public contract
Dependencies: steps or tickets, and open owner decisions
Allowed files: paths this step may change
Carry-forwards: review findings deferred to later steps
Size: S | M | L
```

Size by files and risk: XS or S (1–2 files) and M (3–5 files) are preferred; an L step (5–8 files) needs a reason; anything larger is split. Split a step when it needs more than three acceptance bullets, touches two independent subsystems, or its title contains "and". Keep every directly maintained file under 1,500 lines.

## 5. Order and checkpoint

- Satisfy dependencies first and put high-risk steps early so they fail fast.
- Every step leaves the system working; there is no "connect everything" step at the end.
- Screen steps come after the commands and reads they display, use the shared refusal behaviour, and need a ui-designer review. The owner performs screen acceptance; no plan marks it done.
- Documentation affected by a feature, API or operational change is reconciled in the same ticket.
- Residuals that are not fixed in the ticket are filed as an issue when it closes.

## 6. Parallelism

At most four active agents including root. One writer per file; concurrent writers use separate worktrees. Safe to parallelise: independent modules, tests for merged behaviour, documentation. Sequential: migrations, encoded or journaled types, shared state. Shared contracts are defined first, then parallelised.

## Where the plan lives

The plan is recorded in the ticket's design document (for example `docs/features/<ticket>/design.md`, one implementation section per step) and the steps in Linear. Do not create `tasks/plan.md` or `tasks/todo.md`. Never overwrite another ticket's plan or bulk-close its tracker items; if a plan conflicts with open work, stop and report it to root.

## Definition of done for a step

Acceptance criteria met; behaviour verified at runtime with tests that fail without the change; no regressions; scope limited to allowed files; no explanatory source comments; documentation reconciled; required independent review and re-review passed; PASS / FAIL / UNVERIFIED recorded with actual evidence; PR merged by an authorized owner and read back. The upstream's "human approval before merge" maps to the repository's authorized-merge step; the owner's planning-complete declaration does not grant deployment, payment, message or merge permission.

## Plan checklist

- [ ] Every step has acceptance criteria, verification commands and a review class.
- [ ] Dependencies, including open owner decisions, are explicit and ordered.
- [ ] Each step is one branch and one PR within its allowed files.
- [ ] Parallel work respects the agent limit and one writer per file.
- [ ] Facts, assumptions and unknowns are separated.
- [ ] The plan itself has had the design review its risk class requires.
