---
name: property-based-testing
description: Design and triage Hybrid Billing property tests for monetary invariants, allocation, FOCUS normalization, idempotency and replay.
---

# Property-based testing

Generate cases across meaningful boundaries such as credit signs, missing versus zero, currency precision, period cutoffs and duplicate source revisions. Derive expected values independently of production code.

Adapted from Trail of Bits `property-based-testing` (CC-BY-SA-4.0). This adapted file is a derivative work shared under CC-BY-SA-4.0 with attribution; see `NOTICE.md`. The verbatim original and its references are under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text.

An example test asserts one point. A property asserts a rule over a whole input domain and lets a generator hunt for the counterexample. Use it when the code has an algebraic shape (an inverse, an invariant, an oracle) and not otherwise. "This code has no property worth asserting; use example tests" is a valid result.

## Property catalog

| Property | Formula | Hybrid Billing examples |
| --- | --- | --- |
| Roundtrip | `decode(encode(x)) == x` | Encoded journal entries, API payloads, CSV/Parquet field mapping |
| Inverse | `f(g(x)) == x` | Unit conversion pairs, ID formatting and parsing |
| Oracle | `new(x) == reference(x)` | Optimised aggregation versus a simple reference sum |
| Idempotence | `f(f(x)) == f(x)` | Normalization, deduplication, replay of an already applied revision |
| Invariant | Holds before and after | Allocation conservation, tenant scope preserved, non-negative quantities where the contract says so |
| Easy to verify | `is_sorted(sort(x))` | Ordering of revisions, stable pagination order |
| Commutativity / associativity | `f(a,b) == f(b,a)` | Order-independent aggregation of exact decimal amounts |
| Identity | `f(x, e) == x` | Adding a zero amount, an empty correction set |

Strength order, weakest to strongest: no crash → type preservation → invariant → idempotence → roundtrip or oracle. Assert the strongest property the contract supports.

## Money and allocation invariants

These are the properties that matter most here. Each must be grounded in an accepted design or contract, never invented:

- **Conservation.** Allocating an amount across pools, accounts or lines preserves the total exactly, in the contract's exact decimal type. No binary floating point for money.
- **Currency integrity.** No operation combines amounts of different currencies or infers a currency. FX conversion is never implied.
- **Scope preservation.** Output records carry the same tenant and workspace keys as their inputs; no generated input can produce a cross-tenant result.
- **Revision immutability.** Applying a correction produces a new revision; prior revisions are byte-identical before and after.
- **Replay determinism.** Replaying recorded inputs with recorded settings reproduces the recorded result.
- **Refusal honesty.** For inputs outside the accepted domain, the function refuses with a documented reason and never returns a partial success.

Precision and rounding are an open owner decision (D03; normalize currently has a provisional 12.4 default and reconcile has no rounding). A property must not encode a rounding mode, tolerance or scale that the owner has not decided. If a property needs one, stop and report the ambiguity.

## Golden digests are pins, not properties

The repository's golden digest and pin tests guard preserved encodings. They are example tests that freeze one value. Do not replace them with properties or weaken them, and never update a pin to make a property pass. A roundtrip property over generated values complements a pin; it does not replace it.

## The two ways a property test asserts nothing

- **Tautology.** `add(a,b) == a+b` restates the implementation. Choose a property that constrains the function without recomputing it. `f(x) == f(x)` is a genuine determinism property only when `f` might not be pure (map iteration order, hashing, clock).
- **Vacuity.** A filter that discards nearly every input, or contradictory filters, pass without exercising anything. Put constraints into the generator so it produces valid inputs directly.

## Libraries in this repository

Match what the repository already uses and inspect `go.mod`, `package.json` and Python project files before proposing anything.

- **Go.** The standard library `testing/quick` requires no new dependency and suits simple generated inputs. `pgregory.net/rapid` offers better generators and shrinking. Adding rapid, or any library, is a dependency decision: propose it once with the specific property it enables and let root and the owner decide. Do not add it as a side effect of a test.
- **Python (`tools/`).** Hypothesis, only if already declared in the relevant project; otherwise the same dependency rule applies.
- **TypeScript (`apps/console`).** fast-check, under the same rule. Browser journeys are not PBT targets; use the hb-screen-regression skill.
- **Out of scope.** Solidity, Echidna, Medusa and the other languages in `upstream/references/libraries.md` do not apply to this product.

## Writing properties

- Generate domain-valid inputs: exact decimal amounts within the contract's range, explicit currency codes, synthetic tenant and workspace IDs. Never use real customer data or credentials as seeds or fixtures.
- Always include the known edge cases as explicit examples on every run: zero, the smallest positive amount, the maximum declared amount, empty collections, a single element, all duplicates, and negative values where the contract permits them.
- Keep the iteration count high enough to matter but bounded so the server suite stays within its timeout. Make failures reproducible by logging the seed or the shrunk counterexample.
- Keep tests deterministic: no wall clock, no network, no shared mutable state between cases.
- Test the error path: arbitrary bytes or malformed rows against a decoder either succeed or return the documented error, never panic or hang.
- If the code has no seam to assert through, see `upstream/references/refactoring.md` (extract the pure core, return instead of mutate, inject the dependency). Proposing that refactor is in scope only when the ticket allows it; otherwise report it.

## Reviewing property tests

Report every issue with its severity. CRITICAL: tautological or vacuous. HIGH: no assertion, or reimplementation of the function under test. MEDIUM: a stronger property is available, or filtering belongs in the generator. LOW: iteration settings. Also flag floating-point equality for money, assertions on map iteration order and clock reads. A reviewer reports findings; the assigned writer applies fixes.

## Triage a failing property

A shrunk counterexample means one of three things: the property is wrong, the specification is ambiguous, or the code is wrong. Ground the property in this order of authority: the accepted contract under `docs/contracts/`, the ticket's design document, the owner decision register, type signatures, existing tests, then names. Source comments and docstrings are not a contract source in this repository.

| Symptom | Action |
| --- | --- |
| Violates an accepted contract | Code bug: report with the shrunk input and the contract reference |
| Input violates a documented precondition | Constrain the generator |
| Property contradicts the contract | Fix the property |
| Edge case the contract never decided | Ambiguous: report as an owner or design question, do not choose a rule |

Never suppress an uncertain finding; report it as UNVERIFIED with the counterexample.

## Report

State the properties written or reviewed, their grounding references, the commands actually run with results, the seeds of any failures, and any dependency proposals. Billing-amount and tenant-boundary changes found through properties still require independent review under AGENTS.md.
