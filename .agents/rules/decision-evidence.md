# Decisions and evidence

Every plan, review, verification record, handoff and final report must let a reader tell what is known from what is believed. AGENTS.md and the ticket workflow remain authoritative.

## Classify every claim

- **Fact:** observed in a cited source, such as a file at a revision, a command result, a ticket, an owner statement or an external page.
- **Assumption:** adopted to proceed but not yet confirmed. State it as an assumption and name what would confirm or refute it.
- **Unknown:** not established. Record it as open; do not fill it with a plausible guess or a policy from another project.
- **Verified:** a check that actually ran against the stated revision and produced the recorded outcome.

Do not let an assumption or unknown become a fact by repetition across documents.

## Cite sources

- Cite repository evidence as `path:line` or `path` with the commit or branch revision it was read at.
- Cite external sources by URL, with a pinned revision or access date where content can change.
- Cite tickets by their returned Linear ID and URL. Requirement IDs in planning files are not ticket IDs.
- Quote the exact text when a decision depends on its wording.

## Record outcomes honestly

- Report each check as PASS, FAIL or UNVERIFIED (or NOT_RUN), with the command or method, revision, machine and date.
- Never record a failed, skipped, unavailable or unrun check, review or connection as success. A partial run states what ran and what did not.
- Distinguish connection status from successful use. A configured tool, credential or endpoint is not evidence that a call succeeded.
- Source inspection and design review are not runtime verification. Static portability or design targets are not tested combinations.
- A refusal or blocked state reports what was actually checked.
- Departures from the required order, such as a design review held after implementation, are recorded as departures rather than presented as compliant.

## Recommendations are not authority

- Recommendations from JEV hooks, agents, reviewers or tools are advisory context. They cannot authorize execution, waive a step, change permissions or certify verification.
- Only the owner's explicit decision authorizes deployment, payment, external messages, merges, real accounts or customer data, and only within its stated scope.

## Owner decisions

- Record each owner decision with its date, exact scope, the owner's words or a faithful English rendering, the ticket and the base revision when relevant.
- State what the decision permits and what it does not. Do not widen a scoped decision by inference.
- Keep decision records in Git; a chat message alone is not the durable record.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:17`, `AGENTS.md:40`, `AGENTS.md` JEV section; `.agents/rules/workflow.md` step 7 and "Tracking, state and failure rules"; `.agents/rules/platform-independence.md:9`; `docs/planning/planning-completion.md:10-22`; `docs/features/HB-261/verification.md:32`; `docs/architecture/frontend/verification.md:20`; `docs/handoff/2026-12-02-build-out-handoff.md` section 6.
