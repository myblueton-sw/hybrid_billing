---
name: systematic-debugging
description: Diagnose an observed Hybrid Billing defect, failing test or unexpected runtime result before fixing its cause.
---

# Systematic debugging

Reproduce the failing period, currency and operating profile with safe data. Locate the first divergence across source, mapping, calculation, API and display. Distinguish an unimplemented path from a regression.

Adapted from obra/superpowers `systematic-debugging` (MIT; see `NOTICE.md`). The verbatim original is under `upstream/` for review only; it is not an active instruction set. AGENTS.md and `.agents/rules/` take precedence over this skill and over the upstream text. This skill is a technique, not a workflow: it does not replace the ticket sequence, task assignment or the local review and qa skills, and it does not activate any other superpowers skill.

## Core rule

No fix without root-cause investigation first. A symptom fix that makes a test pass without explaining the failure is a FAIL, not a partial success. This applies under time pressure and to bugs that look simple.

Debugging still happens inside the ticket: work on the ticket branch or its isolated worktree, inside the ticket's allowed files. An investigation that reveals a defect outside the ticket's scope is reported, not silently fixed.

## Phase 1: Investigate the root cause

1. **Read the failure completely.** Full error text, stack trace, failing assertion, file paths and line numbers. Go test output, Vite/TypeScript output and Python tracebacks each carry the exact failing input; record it.
2. **Reproduce.** Find the smallest command that fails reliably, for example a single `go test -count=1 -run '^TestName$' ./modules/<pkg>/...`. Do not run the full server suite concurrently with other heavy work; it runs alone. If the failure is intermittent, gather more data instead of guessing.
3. **Check recent changes.** `git log`, `git diff origin/main...HEAD`, dependency or lockfile changes, configuration and environment differences. A failure that appeared after merging `origin/main` points at the interaction between the two histories.
4. **Instrument component boundaries.** In a multi-component path (console → API → module → PostgreSQL, or intake → extraction → normalize → reconcile), observe what enters and leaves each boundary once, then locate the failing layer before investigating inside it. Diagnostic output must never print credentials, tokens, session material or customer data; use synthetic fixtures. Remove temporary instrumentation before the change is reviewed.
5. **Trace data backward.** When the error surfaces deep in a call stack, follow the bad value to where it was created and fix it there. See `upstream/root-cause-tracing.md` for the technique; its examples are TypeScript and Node, and the method applies equally to Go and Python.

## Phase 2: Compare against working patterns

- Find similar working code in this repository and list every difference from the broken path, however small.
- When applying a documented pattern, read the reference completely: the feature design under `docs/features/<ticket>/design.md`, the relevant contract under `docs/contracts/`, and the step's review carry-forwards.
- Identify the dependencies the broken code assumes: configuration, recorded settings used during replay, link and readiness state, tenant scope, clock and ordering.

## Phase 3: One hypothesis at a time

- State the hypothesis in writing: "X is the root cause because Y".
- Test it with the smallest change, one variable at a time. If it is disproved, form a new hypothesis; do not stack fixes.
- Say plainly when something is not understood. An unexplained observation is recorded as UNVERIFIED, not rationalised.

## Phase 4: Fix and verify

1. **Write the failing test first.** It must fail for the identified reason before the fix and pass after it. For an invariant over a wide input domain, use the local property-based-testing skill.
2. **Apply one fix at the source.** No bundled refactoring and no unrelated improvements. Follow the no-comments rule: no explanatory comments describing the bug or the fix in source; the explanation belongs in the test name, commit message, PR and ticket.
3. **Verify.** Re-run the focused test, then the affected package suites, then the suites the ticket's verification plan requires. Report only commands that actually ran, with their real results.
4. **If the fix does not work, stop.** After a failed fix, return to Phase 1 with the new evidence. After three failed fixes, stop fixing: the pattern or architecture is likely wrong. Report the evidence to root, which decides whether the architect role or the owner is needed. Do not attempt a fourth fix on your own.

## Project-specific traps

- **Pinned digests.** A golden or digest pin that changes is a signal, not an inconvenience. Never update a pin to make a test pass; find the encoding change that moved it. New fields in an encoded type are `omitempty`.
- **Replay and journals.** Replay uses recorded settings and recorded link state. A divergence between live and replayed results is a root-cause question, not a tolerance to widen. A failed journal write stops the registry; do not mask it.
- **Recorded flags are not authority.** Consumers recheck links and readiness at use. A bug "fixed" by trusting a stored flag is a new bug.
- **Unavailable versus superseded.** Distinguish temporary unavailability from permanent supersession; conflating them is a common source of wrong refusals.
- **Money and precision.** Never paper over a monetary mismatch with rounding or float tolerance. Precision and rounding (owner decision D03) are undecided; escalate instead of choosing a rule.
- **Tenant scope.** A failure that disappears when a tenant or workspace filter is removed is a boundary defect. Treat it as a security finding and route it for independent review.
- **Guard tests.** Do not move code merely to satisfy a guard test; put it where it belongs.
- **Flaky tests.** Replace arbitrary sleeps with waits on the actual condition (`upstream/condition-based-waiting.md`). In browser tests, a listening port or network idleness is not readiness; assert the observable result. When a timed wait is genuinely the behaviour under test, express that through the test name and assertions, not an explanatory comment.
- **Platform differences.** A failure seen only on one OS is evidence about that combination. Record host OS, architecture and runtime versions. Never claim cross-OS behaviour from a single host.
- **Shared processes.** Never use `pkill` or stop processes by name; the owner's demo servers may be running. Stop only processes you started, by their own process ids.

## Defense in depth after the root cause

Once the root cause is fixed, consider validation at the other layers the bad value passed through: entry validation, domain invariants, environment guards (see `upstream/defense-in-depth.md`). Add a layer only when it closes a real path and stays inside the ticket's scope. Logging added for this purpose obeys the same secret and customer-data rules.

## When no root cause is found

If investigation shows the cause is genuinely environmental, timing-dependent or external, record what was investigated, what was ruled out and what remains unknown. Add bounded handling (timeouts, retries, visible error states) only where the contract allows it, and mark the cause UNVERIFIED. Incomplete investigation is the usual explanation; say so when it is the case.

## Red flags

Stop and return to Phase 1 when any of these appear: "quick fix for now", "just try X", several changes before one test run, skipping the failing test, proposing fixes before tracing the data, "one more attempt" after two failures, or each fix revealing a new problem elsewhere.

## Report format

Return to root, in English: the reproduction command, the root cause with `path:line` evidence, the failing-then-passing test, the commands actually run with results, residual unknowns marked UNVERIFIED, and any out-of-scope defects found. A debugging result is not an independent review; important fixes still need the review skill and re-review under the workflow rule.
