# No explanatory comments

Source code carries no explanatory comments. Names, structure, tests and design documents carry the explanation.

## Rule

- Do not add explanatory source comments in any language or file type.
- Do not use docstrings, JSDoc, block strings or other documentation constructs to bypass this rule.
- Do not keep commented-out code. Git history keeps removed code.
- Put rationale, design decisions and caveats in the ticket's plan, design or verification document.

## Allowed exceptions

- Required machine directives that tools read, such as build constraints, linter or compiler pragmas, `go:generate`/`go:embed` and shebang lines.
- Legal and license headers, and preserved third-party notices.
- Externally consumed API documentation that a published contract requires.

State the exception's reason in the plan when adding a new kind of exception.

## Enforcement

- Go packages enforce this with a `TestSourceRules` guard in their `source_test.go`, for example `modules/accesschange/source_test.go` and `apps/api/server/source_test.go`. It parses whole files with `parser.ParseComments` and fails on any comment; a guard that parses only imports is incomplete. A package with build constraints lets its guard accept only those directives, as `apps/api/server/source_test.go:29` accepts `//go:build`.
- Not every package has the guard yet; new Go packages add it. Run it, and a comment check on the diff for other file types, before review.
- Fix a failing guard by removing the comment or moving the explanation into documentation. Do not weaken or skip the guard.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:19`, `AGENTS.md:37`; `.agents/rules/workflow.md` (Final document cleanup, HB-50 "no-comment rules"); `modules/accesschange/source_test.go:28-38`; `apps/api/server/source_test.go:23-31`; `docs/features/HB-223/plan.md:172`; `docs/features/HYB-310/plan.md:560`; `docs/features/HYB-303/plan.md:284`. The listed machine-directive examples are illustrative; no repository-wide non-Go comment checker was found.
