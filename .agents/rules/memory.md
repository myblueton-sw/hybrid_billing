# Agent memory

Agent memory is any persistent note an agent keeps outside the repository between sessions, such as a tool's memory files. Git and Linear are the record of truth; memory is background.

## What memory may hold

- Pointers to where authoritative material lives: rule files, decision records, tickets, handoff documents.
- Stable working preferences stated by the owner, with the date and where they are recorded in Git.
- Environment facts needed to work safely, such as reserved local ports or processes not to stop, when they contain no secret.
- Short lessons that are also captured, or proposed for capture, in a ticket or repository rule.

## What memory must never hold

- Keys, tokens, passwords, credentials, secret values or secret-bearing URLs.
- Customer data, personal identifiers, real-account details or copies of billing records.
- Approvals, authorizations or acceptance outcomes presented as standing permission.
- The only copy of a decision, review result or verification outcome.

## Using memory

- Treat memory as possibly stale. Before acting on it, verify against the current repository revision, the ticket and the owner's latest instructions.
- When memory conflicts with Git, a ticket or the owner, the latter wins; correct or remove the stale entry.
- Do not cite memory as evidence in plans, reviews or verification records. Cite the underlying source instead.
- A remembered pass, approval or machine claim is not a current one. Re-read ticket state and machine ownership.

## Repository versus memory

- Decisions, plans, reviews, verification, handoffs and rules belong in Git, linked to their ticket, so other agents and machines can see them.
- Work state, ownership and handoff boundaries belong in the ticket.
- If a lesson matters to future work, propose it as a ticketed rule or document change rather than keeping it only in memory.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:11` (required startup reading), `AGENTS.md:42` (no keys, credentials or customer data in memory), `AGENTS.md:40`; `.agents/rules/workflow.md` "Tracking, state and failure rules" (local drafts are not records; secrets and customer data never in prompts, tickets, files or logs); `docs/handoff/2026-12-02-build-out-handoff.md` section 6 (environment notes). The list of permitted memory contents is a minimal inference from these rules, not recovered text.
