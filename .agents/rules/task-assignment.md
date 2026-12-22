# Task assignment

Root chooses the smallest set of experts and reviewers that covers the actual risk of a ticket. Role counts are not a goal.

## Root responsibilities

- Root owns PM and planner responsibility, delegation and integration of results. It keeps implementation and integration ownership unless it assigns a scoped implementer.
- Small tasks may be performed and checked directly by root. Do not delegate only to fill roles.
- Important independent reviews need a reviewer separate from the writer.

## Choosing roles by risk

Read only the relevant `.agents/skills/<role>/SKILL.md`:

| Need | Role skill |
| --- | --- |
| Original plan versus current product, service purpose, screen and workflow coverage | `hb-product-fit` |
| Rating, subscription, invoices, corrections, ERP and billing platform comparisons | `hb-billing-platform` |
| CMP, FinOps, provider onboarding, FOCUS and source reconciliation | `hb-cmp` |
| Scope, acceptance criteria | `pm` |
| Dependencies and order | `planner` |
| Delegation brief | `order-brief` |
| Module boundaries, public contracts | `architect` |
| Actual change review | `review` |
| Scenarios and acceptance checks | `qa` |
| Data model, accuracy, migrations | `dba` |
| React implementation and rendered regressions | `hb-react-screens` and `hb-screen-regression` respectively |
| Screen usability and interaction design | `ui-ux`; visual design leadership by the Claude CLI `ui-designer` role |
| Root-cause analysis | `systematic-debugging` |
| Invariants | `property-based-testing` |
| Evidence-backed OKF documents | `tech-writer` |

Required independent reviews by risk:

- Billing amounts and other financial results: financial review of the design and the change.
- Tenant boundaries and permissions: tenant/permission or security review, before code (`design-first.md`).
- Security-sensitive changes, credentials and secrets handling: security review.
- Public command, read, API or file contracts: architect or contract review.
- Data ownership, storage and numeric accuracy: `dba` review.
- Service screens: `ui-designer` leads visual design; the owner performs screen acceptance.

One reviewer may cover several risks when it has the competence and the brief names each focus.

## Limits

- At most four active agents, including root.
- One writer per file. Concurrent writers use isolated worktrees.
- Architect, reviewer, qa and dba roles are read-only. Root or an assigned implementer owns edits.
- Delegated agents do not launch further agents, and reviewers do not recursively launch Codex or Claude CLI.
- Models inherit the execution environment.

## Delegation brief

Every delegation states: goal; inputs and evidence to read; permitted files or edits; validation to run; result format. Complex work also states primary, support and review ownership before execution. Write prompts to agents in English.

## Repeated reviews

Follow AGENTS.md "Minimize repeated reviews": review a coherent change once with the smallest independent set, reuse recorded evidence, and re-review only corrected blocking findings, material changes or new risks with a bounded diff and prior findings. Required financial, tenant/permission and public-contract reviews are never waived.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:28`, `AGENTS.md:34`, `AGENTS.md:41`, `AGENTS.md:45-57`; `CLAUDE.md` (reviewers do not edit or recursively launch CLIs); `.agents/rules/workflow.md` steps 2 and 5; `docs/handoff/2026-12-02-build-out-handoff.md` section 6 step 3; `docs/features/HYB-310/plan.md:29`, `docs/features/HYB-294/plan.md:73`. The rule that delegated agents do not launch further agents generalizes the CLAUDE.md reviewer rule.
