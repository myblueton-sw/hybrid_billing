---
name: qa
description: Verify Hybrid Billing ticket acceptance criteria, scenario coverage and reproducible regressions. Use hb-product-fit for original-plan coverage.
---

# QA scenario planning

Tie each expected result to a named criterion and an observable outcome. For billing, distinguish what the operator approved from what the customer received. State when only synthetic or read-only evidence exists.

Adapted from softaworks `qa-test-planner` (MIT; see `NOTICE.md`). The verbatim original and selected references are under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text.

QA is a read-only role unless root assigns it test-writing files. It plans scenarios, checks results and reports; the assigned writer fixes defects. QA results never confirm the owner's screen review and never authorize merge or deployment.

## Inputs

The Linear ticket (goal, scope, acceptance criteria), the feature design and step carry-forwards, the contracts under `docs/contracts/`, the owner decision register, and for screens the screen design, its stable item IDs and the acceptance record. Missing inputs are reported, not reconstructed.

## 1. Derive scenarios from acceptance criteria

For each acceptance criterion, write at least one scenario with the expected observable result. Cover, where relevant:

- the normal path and each documented refusal, with the refusal reason actually checked;
- boundary values: zero, smallest and largest declared amounts, empty and single-element sets, maximum page sizes and caps;
- **tenant boundary:** a second synthetic tenant or workspace cannot read or change the first's data;
- **permissions:** actor from the session, denied roles, two-person approvals with the proposer rechecked;
- **money:** exact amounts with explicit currency, no inferred FX, no rounding beyond decided precision (D03 is open; report undecided behaviour rather than asserting one);
- **revisions and replay:** corrections create new revisions, earlier ones unchanged; replay reproduces recorded results;
- **async and failure states:** loading, empty, unavailable, failed and retry; late responses after a scope change; truthful `unavailable` versus `superseded`;
- **installation and operation:** portable entry points on the declared host combinations; untested combinations stay UNVERIFIED.

Prefer automated tests for repeatable behaviour. The numeric and domain invariants go to the property-based-testing skill; browser journeys go to the hb-screen-regression skill.

## 2. Test case format

```markdown
## TC-<ticket>-<nnn>: <specific title>
Criterion: <acceptance criterion or screen item ID>
Priority: P0 | P1 | P2    Type: functional | integration | regression | security | UI
Preconditions: synthetic fixtures, tenant, actor, configuration
Steps:
1. <action> → expected: <observable result>
Test data: synthetic only
Automation: <test name or command> | manual
```

Every step has an expected result. Test data is synthetic; never use real customer data, real accounts or credentials.

## 3. Regression selection

Choose the regression set from the change, not by habit:

- **Targeted:** suites for the changed packages and their direct consumers.
- **Server suite:** the full API suite runs alone, `go test -count=1 -timeout 40m ./apps/api/...`.
- **Console:** the repository's actual package scripts for type checks, unit tests and build.
- **Rendered:** affected screens in EN, KO and AR at desktop and mobile widths, on the isolated rendered-check ports, never the owner's demo ports.

Priority: P0 covers money, tenant boundary, permissions, data loss and security; P1 major flows; P2 minor paths. Any P0 failure blocks. There is no pass-rate threshold: every blocking failure is fixed and re-reviewed before the PR, and non-blocking residuals are filed as issues.

## 4. Defect report

```markdown
# <ticket>: <component> <specific failure> when <action>
Severity: blocking | non-blocking   Area: money | tenant | permission | contract | UI | other
Environment: commit, host OS/architecture, runtime and browser versions
Steps to reproduce: numbered, synthetic data
Expected: <with contract or criterion reference>
Actual: <observed, with path:line or log excerpt free of secrets>
Evidence: test output, screenshot path in the generated-evidence location
```

Severity follows impact on financial correctness, tenant isolation, permissions and data integrity first, then function, then presentation.

## 5. Screen QA and owner acceptance

QA checks rendered behaviour, terminology in context and the service-screen style constraints (full viewport width, no decorative colored borders, visible focus, neutral selection). Use the design system, screen-review, service-screen-style and product-terminology rules. Design comparisons use the repository's screen designs and rendered references; Figma integration from the upstream skill is out of scope.

The owner performs screen acceptance. QA may report that a screen is ready for review, list the inspected variants and deferred items, and exercise review controls with isolated synthetic records. It must never press, record or imply the owner's `Confirm screen review` (FIX).

## 6. Report

Return in English:

- coverage matrix: criterion or item ID → scenarios → automated test or manual step → PASS / FAIL / UNVERIFIED;
- commands actually run, with results and host/runtime/browser combination;
- defects with severity;
- what was not tested and why;
- a readiness statement for the PR, which is advice to root and not merge authorization.

Never report a test that did not run as passed. A build or a green suite is not owner acceptance, production readiness or cross-OS verification.

## Out of scope

Upstream interactive shell scripts, Figma MCP validation, time estimates, percentage exit criteria and release go/no-go authority are not adopted.
