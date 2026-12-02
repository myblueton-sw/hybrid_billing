# Design first

Define the design before writing code, and get required independent review of that design before implementation starts.

## Before code

- Write the plan or design in the ticket's feature folder: behavior, boundaries, failure and refusal cases, owned files, data and contract changes, and validation.
- Trace each requirement to its source with `path:line` evidence. Mark requirements that are not covered and why.
- Name open owner decisions and assumptions instead of resolving them silently.

## Independent design review gate

- Permission, tenant boundary, billing amount and public-contract changes require an independent read-only design review before any code is written.
- Record each review round with reviewer role, outcome, findings and how each was folded in. Fix blocking findings and obtain a bounded re-review of the corrections.
- Changed designs and blocking design corrections need re-review; unchanged scopes reuse recorded evidence.
- A review held after implementation is a departure. Record it as such in the plan and verification record; do not present it as compliant.

## Design scope

- Design only for actual, documented consumers. No abstraction for a future consumer only.
- Do not create commands, rights, fields or extension points that no current requirement uses. Record the deferred need instead.
- Screens follow `screen-review.md`, `service-screen-style.md` and the design system before implementation.

## After review

- Implement the reviewed design. A material deviation returns to design review before it lands.
- The change review checks the implementation against the reviewed design.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:19`, `AGENTS.md:41`, AGENTS.md "Minimize repeated reviews"; `.agents/rules/workflow.md` step 5; `docs/features/HYB-310/plan.md:29` (review before any code), `docs/features/HYB-310/plan.md:52` ("no abstraction for a future consumer only"); `docs/features/HYB-298/plan.md:30`, `docs/features/HYB-299/plan.md:40`, `docs/features/HYB-294/plan.md:73`; `docs/features/HB-261/verification.md:32` and `docs/features/HB-261/plan.md:122` (late review recorded as a departure).
