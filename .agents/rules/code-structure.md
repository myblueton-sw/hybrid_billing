# Code structure

Code is organized by responsibility, and files stay small enough to review.

## File size

- Split directly maintained source and test files at 1,500 physical lines, including blank lines.
- Split by responsibility, not by line number. Each resulting file has one coherent purpose.
- Plan the split when a file nears the limit; do it before review rather than after a guard fails.
- Generated files, vendored code and third-party material are not directly maintained; do not hand-split them.

## Enforcement

- Go packages enforce the limit in their `source_test.go` `TestSourceRules` guard, which counts newlines and fails above 1,500, for example `modules/accesschange/source_test.go:25-27`.
- Report the line counts of changed files in verification when a file is near the limit.

## Placement

- Put code where it belongs by responsibility and module ownership.
- Do not move code only to pass a guard test. If a guard fails, fix the cause or split by responsibility.
- Keep domain modules free of non-standard imports where their source guard requires it; integrations stay behind adapters (`platform-independence.md`).
- Keep one responsibility per change; do not mix unrelated restructuring into a ticket.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:19`, `AGENTS.md:39`, `AGENTS.md:43`; `modules/accesschange/source_test.go:25-27,45-49`; `apps/api/server/source_test.go:20`; `docs/features/HB-289/plan.md:40`, `docs/features/HYB-299/plan.md:1227`, `docs/features/HYB-310/plan.md:559`; `docs/handoff/2026-12-02-build-out-handoff.md` section 6 ("Do not move code to pass a guard test"); `.agents/rules/platform-independence.md`. The generated/vendored exclusion follows from "directly maintained" in AGENTS.md.
