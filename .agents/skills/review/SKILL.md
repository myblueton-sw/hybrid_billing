---
name: review
description: Independently review an actual Hybrid Billing patch, branch or PR for correctness and regressions. Route service versus original-plan comparisons to hb-product-fit.
---

# Change review

Limit findings to the supplied change and its affected contracts. A clean diff does not establish that the product fulfills its planning baseline.

Adapted from Matt Pocock's `code-review` skill (MIT; see `NOTICE.md`). The verbatim original is under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text.

The reviewer is read-only. Do not edit files, stage, commit, push, merge, run destructive commands or launch further agents or CLIs. Root or the assigned writer applies fixes. A review performed by the writer of the change is not an independent review.

## When an independent review is mandatory

Under AGENTS.md and the workflow rule, these changes require a reviewer separate from the writer, both at design time and on the actual change:

- billing amounts, prices, allocation, rounding or currency handling;
- tenant, workspace or customer boundaries, and data visibility;
- permissions, actor identity, approvals and session handling;
- public contracts: API shapes, encoded or journaled types, migrations, file formats, CLI or configuration consumed by others.

Important fixes after a blocking finding receive a bounded re-review of the fix and its blast radius. Respect the owner’s attempt limit and report any unresolved blockers.

## 1. Pin the change

- Identify the ticket, its branch or worktree and the fixed point, normally `origin/main`. Use the three-dot diff `git diff origin/main...HEAD` and `git log --oneline origin/main..HEAD`.
- Confirm the fixed point resolves and the diff is non-empty before reviewing. A bad reference or empty diff is reported immediately, not reviewed.
- Record the exact commit reviewed. A later commit is a new review target.

## 2. Identify the specification

In this order: the Linear ticket's goal, scope and acceptance criteria; the ticket's design document (for example `docs/features/<ticket>/design.md` and the step's carry-forwards); the contracts under `docs/contracts/`; the owner decision register and handoff notes. If no specification can be found, report that the Spec axis is UNVERIFIED rather than inferring intent from the code.

## 3. Identify the standards

Always include AGENTS.md and every applicable file in `.agents/rules/`. Read at least: `workflow.md`; `quality.md`, `no-comments.md` and `code-structure.md` for code; `tenant-security.md` for data, permission or billing work; `knowledge-format.md` for `docs/` Markdown; `platform-independence.md` for installation, operation or tooling; and the design-system, screen-review, service-screen-style and product-terminology rules for screens and copy. Include `CONTRIBUTING.md`. If a rule file named by AGENTS.md is missing from the checkout, record it as a missing input instead of guessing its content.

Repository rules that reviewers check on every change:

- No explanatory source comments, and no docstrings or JSDoc used to bypass that rule. Machine directives, legal headers and externally consumed API documentation are allowed.
- Directly maintained source and test files stay under 1,500 physical lines, split by responsibility.
- Git-bound artifacts are English. No credentials, keys or customer data in code, fixtures, logs or documents.
- Changes stay within the ticket's scope and allowed files; no unrelated user work, generated output or staged deletions slip in.
- OS-independent installation and operation; no new mandatory OS shell, service manager or path layout.
- New fields in encoded types are `omitempty`; pinned digests do not change.

## 4. Smell baseline

Apply these Fowler heuristics only as judgement calls. A documented repository rule always overrides them, and anything enforced by tooling is skipped: mysterious name, duplicated code, feature envy, data clumps, primitive obsession (for example a bare string or float standing in for money, currency or tenant ID), repeated switches, shotgun surgery, divergent change, speculative generality, message chains, middle man, refused bequest.

## 5. Billing-domain checks

For changes in the mandatory-review categories, check explicitly and cite evidence:

- **Money.** Exact decimal types, explicit currency, no float arithmetic, no inferred FX, no rounding rule that the owner has not decided (D03 is open).
- **Tenant boundary.** Every read and write is scoped by tenant and workspace keys taken from the session, never from client input. Negative tests prove cross-tenant access is refused.
- **Permissions.** Actors and workspaces come from the session. Two-person approvals recheck the proposer. Denials are tested.
- **Revisions and replay.** Prior revisions stay immutable; replay uses recorded settings and recorded link state; consumers recheck links and readiness at use rather than trusting recorded flags.
- **Refusals.** A refusal reports what was actually checked; there is no false pass, and temporary unavailability is distinguished from permanent supersession.
- **Bounded work.** Synchronous work and result sets are capped.

## 6. Run both axes

Review two axes separately so one cannot mask the other:

- **Standards:** where the diff violates a documented rule (cite the rule file and the rule), and any smell (named as a judgement call, quoting the hunk).
- **Spec:** requirements missing or partial; behaviour not asked for (scope creep); requirements that appear implemented but look wrong. Quote the specification line for each.

The upstream method spawns two parallel sub-agents. Here, root decides whether to split the axes across reviewers under the task-assignment rule and the four-agent limit; a single reviewer may cover both axes in separate sections. Reviewers never spawn agents themselves.

## 7. Verification evidence

Check what the writer claims against what actually ran. Read the test output or rerun focused, non-destructive tests if the assignment permits. A test that was not run is UNVERIFIED, never PASS. A build or test pass is not a design, screen or owner acceptance.

## Findings format

Return an English report:

```
Target: <branch> @ <commit> vs origin/main @ <commit>   Ticket: <id>
Verdict: PASS | FAIL | UNVERIFIED

## Standards
- [BLOCKING|NON-BLOCKING] <PASS|FAIL|UNVERIFIED> <rule or smell> — path/to/file.go:123 — <evidence and expected behaviour>

## Spec
- [BLOCKING|NON-BLOCKING] <PASS|FAIL|UNVERIFIED> <requirement quote> — path:line — <evidence>

## Domain checks
- Money / tenant / permissions / revisions / refusals: PASS | FAIL | UNVERIFIED with path:line

## Not checked
- <what was not reviewed or run, and why>
```

Every finding carries `path:line` evidence. Do not merge or re-rank the two axes; end with one line giving the finding count per axis and the worst issue within each. The overall verdict is FAIL if any blocking finding exists and UNVERIFIED if a mandatory check could not be performed.

Read-only reviews still produce a ticket-linked Git report when the workflow requires one; root records it. A review recommendation is neither authorization to merge nor verification evidence for checks it did not perform.
