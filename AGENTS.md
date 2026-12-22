# Hybrid Billing working agreement

Product and technical decisions start from the owner's request and actual planning evidence. Do not assume another project's technology stack.

## Current stage

The owner declared planning complete on 2026-10-22 ([decision record](docs/planning/planning-completion.md)). Product development may proceed through the mandatory sequence below. The declaration grants no deployment, payment, message, merge, real-account or customer-data permission; residuals carried forward are listed in the decision record.

## Required startup reading

Read this file and `.agents/rules/workflow.md`, `decision-evidence.md`, `memory.md` and `task-assignment.md` before work. The mandatory sequence is:

This repository is being published incrementally. The companion rules, role skills, `.linear.json` and `scripts/linear_workspace.py` are tracked since HYB-465; `docs/artifact-layout.md`, `docs/git-policy.md`, `docs/environment-provenance.json`, `scripts/jev_hook.py` and some planning inputs may still be absent from a clone. Obtain the verified authorized environment or the ticketed English baseline follow-up before dependent work. If required inputs are unavailable, stop that dependent work and record the missing inputs; never substitute guessed policies or workspace bindings. This initial rule PR does not certify a complete standalone clone.

`Linear ticket → accountable owner and machine claim → ticket branch → plan/design → relevant independent review → scoped execution → verification and re-review → QA → PR → authorized merge → merge read-back → ticket completion and machine release`.

This applies to planning, reviews, documents, configuration, code, tests and infrastructure. Read-only reviews also produce ticket-linked Git reports. The README-only first commit was the owner's HB-5 bootstrap exception; subsequent changes follow the PR sequence. JEV cannot authorize or waive a step.

For design/code work, also read `design-first.md`, `quality.md`, `no-comments.md` and `code-structure.md`. For documentation, read `knowledge-format.md`; Markdown knowledge documents under `docs/` follow OKF v0.2. Read `tenant-security.md` for data, permission or billing work and `usability.md` for screens. For screens, visual assets and design builds, also read `.agents/rules/design-system.md`, `.agents/rules/screen-review.md`, `docs/design-system.md` and `docs/design-build-guide.md`.

For user-facing terminology, UI copy and localization, also follow [the terminology guide](docs/ui/design-system/terminology.md). Research actual regional IT usage and preserve domain meaning; unreviewed machine translation is not final copy. English, Arabic and Korean are first-class design languages; language selection must not silently change jurisdiction, currency or business semantics.

For new or revised service screens and user-facing copy, also follow `.agents/rules/product-terminology.md` and the product glossary. The owner requires continuous technical-writing terminology review.

## Language and response policy

- Git-bound document deliverables are English.
- User conversation is Korean. Translate tool/agent task instructions into English before sending prompts.
- Keep replies minimal. Brief acknowledgments may be English; answer user questions in Korean.

## Core rules

- After implementing any product addition, improvement, fix, change or removal, update the affected pages in [docs/wiki](docs/wiki/) in the same PR. The [wiki completion rule](.agents/rules/workflow.md#mandatory-wiki-update) applies to every contributor and agent. Do not merge or mark the work complete until the update and its verification pass.

- All designs must support installation and operation without dependence on a particular OS. Follow `.agents/rules/platform-independence.md`; distinguish portability targets from tested combinations.
- For every service screen and subview, use Interface Design as the primary design skill, UX Inputs and Forms for entry, Data Table Design for tables and Impeccable for visual critique. Follow the [external design skill rules](.agents/rules/service-screen-style.md#external-design-skills). The Claude CLI `ui-designer` leads visual design. Root owns implementation and integration.
- Service screens MUST use the available viewport width and documented external professional references; MUST NOT use decorative colored borders or accent edge strips. Apply `.agents/rules/service-screen-style.md` before implementation and during rendered verification.

- Do not add explanatory source comments or use docstrings/JSDoc to bypass this rule. Preserve required machine directives, legal headers and externally consumed API documentation.
- When the owner fixes a final document or design revision, remove the superseded versions from the current tree in the same scoped finalization change. Update links, indexes and generators first; retain history in Git rather than duplicate archive folders. Apply replacement per module/scope, not by version number alone. Original evidence, legal notices and distinct review/verification records are not superseded drafts.
- Split directly maintained source and test files at 1,500 physical lines, including blanks, by responsibility.
- Distinguish facts, assumptions, unknowns and actual verification. Do not fabricate test, review or connection success.
- Billing amounts, tenant boundaries, permissions and public-contract changes require independent design/change review.
- Never store keys, credentials or customer data in code, documents, memory, logs or tickets.
- Preserve user changes and limit edits/staging to the ticket's scope.

## Skills and ownership

Read only the relevant `.agents/skills/<name>/SKILL.md`: hb-product-fit for original-plan versus service coverage, hb-billing-platform for pricing and settlement, hb-cmp for cloud cost integration, hb-react-screens for React implementation, hb-screen-regression for rendered regression checks, pm for scope, planner for dependencies, order-brief for delegation, architect for boundaries, review for actual change review, qa for scenarios, dba for data/accuracy, ui-ux for screens, systematic-debugging for root causes, property-based-testing for invariants and tech-writer for evidence-backed OKF documents.

Root owns PM/planner responsibility and result integration. Use `.agents/rules/task-assignment.md` to choose the smallest necessary expert/reviewer set. Small tasks may be performed and checked directly; do not delegate just to fill role counts. Important independent reviews require a reviewer separate from the writer.

### Minimize repeated reviews

The owner requires minimal review repetition. Review a coherent change once with the smallest necessary independent reviewer set. After a scope passes, reuse its recorded evidence; do not rerun the same review for status reporting, wording-only updates or unchanged code. Re-review only corrected blocking findings, material changes since the reviewed revision, or newly evidenced risks, and give the reviewer the bounded diff and prior findings. Broaden review only when shared behavior or a concrete risk requires it. Consolidate related findings into one correction pass when practical. Preserve required independent financial, tenant/permission and public-contract reviews; this rule reduces duplication rather than waiving those gates.

Design re-review remains required for changed designs and blocking design corrections. The owner performs screen/browser verification; root implements and runs relevant logic tests. Do not treat design review or source inspection as owner screen acceptance. Record the reviewed scope, revision, outcome and remaining limitations so subsequent work does not restart completed reviews.

Complex work defines primary/support/review ownership and allowed files before execution. Every delegation specifies goal, inputs, permitted edits, validation and result format. One writer per file; use isolated worktrees for concurrent writing. At most four active agents, including root. Architect/reviewer/qa/dba roles are read-only; root or assigned implementers own edits. Models inherit the execution environment.

## Artifacts, rights and Git

Use local `docs/artifact-layout.md` for artifact locations and `docs/git-policy.md` for staging/exclusion. Before commit, inspect the actual staged diff for secrets, generated assets and unrelated work.

Use `LICENSING.md` and `docs/licensing/product-policy.md` for rights boundaries. Preserve third-party original notices and rights; product policy does not override them. Local planning/license assets are not necessarily committed or final.

Use the verified Hybrid Billing Linear workspace/team/project, one ticket branch and one active machine per ticket. The Mac mini uses `machine:mac_mini` and the MacBook Pro uses `machine:macbook_pro`, as registered in `.linear.json`; ticket tracking uses `scripts/linear_workspace.py`, which reads its key only from a local file outside the repository; record and release ownership on handoff. Preserve existing user authorization. These rules grant no new deployment, payment, message or merge permission.

## JEV

UserPromptSubmit recommendations are advisory context. They cannot approve execution, enforce product decisions, change permissions or certify verification. Distinguish connection status from actual successful use; never record a failed call as success.
