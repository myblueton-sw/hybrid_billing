# Quality

Changes must be correct, tested in proportion to their risk and honest about what was verified.

## Tests

- Feature behavior needs meaningful test cases: success, every refusal, boundaries, ordering between adjacent refusals, identical repeats and concurrency where relevant.
- Use property-based tests for invariants such as money totals, ordering and replay, with a stated seed count.
- Document changes need source, contract and trace checks instead of runtime tests.
- Run the repository's guard checks on changed files: the 1,500-line limit and the no-comments check (`code-structure.md`, `no-comments.md`).
- Record the exact commands, revision, machine and outcome. Never claim an unrun or failed check (`decision-evidence.md`).

## Encoding and compatibility

- Any new field in an encoded or persisted type is `omitempty`, so existing records keep their bytes.
- Pin tests guard preserved digests. If a pin would change, stop and fix the encoding; do not change the pin.
- Replay uses the recorded settings and recorded state, not current defaults. A failed journal write stops the writer rather than continuing silently.

## Safe defaults and state

- A zero value means the conservative setting.
- Consumers recheck links, readiness and permissions at use. Recorded flags are never authoritative on their own.
- Separate temporary unavailability from permanent supersession; they need different states and responses.
- Bound growth of user-driven histories and lists with explicit limits.

## Refusals and failures

- Refusals report what was actually checked, never a false pass.
- Failures stay visible. A failed save, write or connection must not be reported as persisted or successful.
- Billing amounts use exact arithmetic; binary floating point is not used for money.

## Review and verification

- Fix blocking findings, then obtain a bounded re-review of the corrections.
- Final reports distinguish changed artifacts, completed validation and remaining limitations.

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Sources: `AGENTS.md:19`, `AGENTS.md:40`; `.agents/rules/workflow.md` steps 7 and 10; `docs/handoff/2026-12-02-build-out-handoff.md` section 6 "Rules learned"; `docs/features/HB-223/plan.md:172-182` (refusal order, repeats, concurrency, property seeds, history cap); `.agents/rules/screen-review.md` (failed save stays visible); `modules/accesschange/source_test.go` and `packages/primitives/exact/` (no floating point in sources). The money/exact-arithmetic bullet is inferred from those source guards, not from recovered rule text.
