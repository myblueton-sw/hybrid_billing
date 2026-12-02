# Tenant security

Applies to data, permission and billing work. Every stored artifact, record and read must map to exactly one tenant (workspace), and that mapping is defined in the design before code.

## Tenant binding

- Define how each new artifact, record, evidence item or retention entry maps to its tenant before implementing it.
- Never trust a tenant or workspace ID sent by the client. The server takes the workspace from the authenticated session only.
- Every read and write is bound to the session's workspace. A reader or service that serves data regardless of workspace is a tenant-security residual and must be bound before a second workspace can reach it.
- Authorize the actor against the resource's own tenant at the time of use; recorded flags or earlier checks are not enough.

## Indistinguishable refusals

- A reference to another workspace's resource and a reference to a nonexistent resource return the same result, normally `not_found`, with no difference in content or detail that reveals existence.
- Tampered or guessed IDs must reveal nothing about other tenants.

## Secrets

- Secret values never reach the browser. The API sends only opaque reference IDs; hiding a value in the UI is not enough, because it would still reach browser memory.
- Do not store keys, credentials or secret values in code, documents, memory, logs, tickets or prompts.

## Customer and personal data

- Never put customer data in code, documents, memory, logs, tickets or prompts. Tests and fixtures use synthetic data.
- Do not persist personal identifiers in browser storage without an explicit root decision and a stated storage boundary.
- Logs record identifiers needed for operation, not credentials, secret values or customer content.

## Review

- Tenant boundary, permission and billing-amount changes require independent read-only design review before code and change review after (`design-first.md`).
- Record tenant-security residuals explicitly in the plan and verification record; do not present an unbound path as safe because it is unreachable today.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:19`, `AGENTS.md:41-42`; `.agents/rules/workflow.md` tracking rules (no secrets or customer data in prompts, tickets, files or logs); `docs/features/HYB-191/design.md:223` (artifact-to-tenant mapping, cited as `tenant-security.md:3`); `docs/features/HYB-294/plan.md:133` (client tenant ID not trusted); `docs/features/HB-168/plan.md:99`, `docs/features/HYB-299/plan.md:429` (indistinguishable `not_found`); `docs/features/HYB-78/step-5-secret-reference.md:34-35` (secrets never reach the browser); `docs/features/HB-244/plan.md:28,152`; `docs/features/HB-261/plan.md:95` (unbound reader residual); `docs/features/HYB-299/visual-spec.md:242` (browser storage); `docs/handoff/2026-12-02-build-out-handoff.md` section 6 (recheck at use).
