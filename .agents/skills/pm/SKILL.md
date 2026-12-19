---
name: pm
description: Scope Hybrid Billing tickets, ownership, owner decisions and acceptance criteria when defining work.
---

# Product and project management

Route questions about the original purpose or current product coverage to hb-product-fit. Preserve the intended operating profile and record any later scope change separately from the original requirement.

Root owns PM responsibility. Use this skill when a request arrives, when scope is unclear, when a step finishes or stops, and when residuals must be filed. AGENTS.md and `.agents/rules/workflow.md` remain authoritative; this skill does not grant deployment, payment, message, merge, real-account or customer-data permission.

## Start from the owner's request and evidence

- Restate the request in one sentence and name the business outcome. Quote the owner's words when wording matters.
- Locate the planning evidence: the relevant requirement group or work item in `docs/planning/`, feature design under `docs/features/<ticket>/`, the current handoff under `docs/handoff/`, and owner decision registers. Cite paths, not memory.
- Separate facts, assumptions, unknowns and verified results (`.agents/rules/decision-evidence.md`). A requirement ID in planning JSON is not a Linear ticket.
- Identify which owner decisions are open (for example D03 precision, D05 authority, D06 retention, D07 real providers, HB-09-D). Never resolve them silently. Where the owner has directed provisional defaults, mark them provisional and changeable and record them in the provisional-decision register named by the handoff.

## Ticket

- Find a semantically matching ticket first: `python3 scripts/linear_workspace.py list --state "In Progress"` or `show <ID>`. Create one only when none matches, with `create --title "<title>" --description-file <file> --label <type> --assign-self`.
- The description states goal, scope, explicit out-of-scope, acceptance criteria, dependencies, owner decisions with dates, the accountable owner and the machine.
- Claim the machine with `claim <ID> --machine <name>` before repository edits. One active machine per ticket. Release it with `release <ID> --machine <name>` when work stops or hands off.
- Large items are split into ordered steps; each step is one branch and one PR. Record the step list in the feature design so a later session can resume.

## Acceptance criteria

- Write criteria as observable results: a command, a test name, a rendered state, a read-back. Avoid "works correctly".
- For billing amounts, tenant boundaries, permissions and public contracts, include the independent review that must pass.
- For screens, owner screen acceptance is a separate criterion; design review and source inspection do not satisfy it.
- State what the step will truthfully refuse or leave unavailable, and how that is shown.

## Risk triage

Classify before planning so `task-assignment.md` can pick reviewers:

| Signal | Required |
| --- | --- |
| Money, rounding, allocation, invoices, ERP | financial review, property tests where invariants exist |
| Workspace, tenant, membership, permissions, sessions | tenant/security review |
| API, command, read, event or file contract used by others | public-contract review |
| Schema, migration, retention, digests, replay | dba review |
| Screens, copy, localization | ui-designer review, terminology rules, owner verification |

## Progress and closure

- Comment on the ticket at each merged step with the PR, what changed, checks actually run and residuals.
- Residual findings deferred by owner direction become their own issues, linked from the ticket. Do not leave them only in a PR body.
- Close a ticket only after merge read-back, machine release and residual filing. A blocked ticket stays open with evidence and the next action.
- Update the handoff document when stopping a multi-step build-out.

## Provenance

Written locally under HYB-465 on 2026-12-02. The skills.sh search returned no product-management skill suited to this repository's ticket workflow, so this skill is derived from AGENTS.md, `.agents/rules/workflow.md` and `docs/handoff/2026-12-02-build-out-handoff.md`.
