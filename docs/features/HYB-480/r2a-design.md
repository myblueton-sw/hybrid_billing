---
type: Design
title: HYB-480 R2a, the CSP connection rule contract and evaluators
description: Designs the first slice of the connection wizard. It is a pinned rule file with AWS rules, a closed condition language, Go and TypeScript evaluators with shared golden vectors, a completeness test and a label-date check. It has no screens and no stored answers.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, onboarding, contract, aws]
sources:
  - resource: redesign.md
  - resource: references.md
---

# HYB-480 R2a: CSP connection rule contract and evaluators

Parent: [redesign.md](redesign.md), sections 2 to 4 and the R2 row in section 5. Evidence: [references.md](references.md), section 3.1. Read on `origin/main` `3063bb77`. A read-only architect assessment on 2026-12-07 recommended the structure below. Section 7 lists alternatives that were considered.

# 1. Facts

- **Pinning pattern.** `packages/contracts/focus/embed.go:5-14` embeds `1.2.json` and pins a version, a SHA-256 digest and the spec commit. `Contract12()` returns a copy. `embed_test.go` checks that the file on disk, the embedded bytes and the digest match. `go:embed` needs the Go file in the same directory as the JSON. The repository is one Go module.
- **Console JSON import.** The console imports JSON by relative path (`apps/console/src/planning/registry.ts:1-15`, `resolveJsonModule`). Vite reads files anywhere in the repository. The build revision hashes only the inputs listed at `apps/console/vite.config.ts:26-39`.
- **Copy.** Copy is per-module triples `[en, ko, ar]` (`apps/console/src/modules/onboarding/copy.ts:2`, `src/shared/types.ts:3`).
- **Docs checks** run as Python unittest under `tests/docs_format`.

# 2. Scope

The scope is:

- `packages/contracts/onboarding/csp-rules.json`, with AWS only;
- `embed.go` and `embed_test.go` beside it;
- a Go evaluator and a completeness test in the new package `modules/onboarding/cloudsetup`;
- golden vectors at `packages/contracts/onboarding/vectors.json`;
- a TypeScript evaluator at `apps/console/src/modules/onboarding/setup/rules.ts`, with tests for parity and copy keys;
- copy for questions and options at `apps/console/src/modules/onboarding/setup/copy.ts`;
- `tests/docs_format/test_csp_rule_dates.py`;
- the Vite revision input.

Not in R2a:

- R2b: the answer store, the save command, OpenAPI and the screen-binding register;
- R2c: the screens;
- Azure, GCP and the hub state projection.

# 3. Schema (version 1)

```json
{
  "version": 1,
  "facts": [{"id": "aws_account_kind", "values": ["standalone", "management", "member", "unknown"], "evidence": "D"}],
  "clouds": {"aws": {"start": "A2", "questions": [
    {"id": "A2", "mode": "ask", "copy": "aws.payer",
     "options": [{"id": "direct", "copy": "aws.payer.direct", "when": null, "next": "A3"},
                 {"id": "resold", "copy": "aws.payer.resold", "when": null, "next": "A2r"}]}
  ]}},
  "outcomes": {"aws.recipe.billed_org": {"recipe": "aws.billed_org"},
               "aws.member_org_wide": {"not_supported": {"reason": "aws.reason.member_scope", "alternative": "aws.alt.connect_management"}},
               "aws.kind_conflict": {"conflict": {"fact": "aws_account_kind", "answer": "A3"}}},
  "guides": {"aws.data_export": {"steps": [{"labels": {"en": ["Billing and Cost Management", "Data Exports", "Create"], "ko": null, "ar": null},
               "checked": "2026-12-07", "source": "https://docs.aws.amazon.com/cur/latest/userguide/dataexports-create.html", "alternative": "aws.alt.console_path"}]}}
}
```

- **`mode`.**
  - `ask` means the user answers.
  - `detect` means a fact fills it after access works.
  - `confirm` means a detected fact is shown for the user to correct.
- **Option fields.**
  - Each option has exactly one of `next` (a question ID) or `outcome` (an outcome ID).
  - The optional `evidence` is `D`, `I` or `U`. A `U` option must carry `fallback`, a guide ID with console steps.
- **Conditions.** `when` is either `null` or a closed expression over enumerated IDs only:
  - `{"answer": Q, "in": [...]}`
  - `{"fact": F, "in": [...]}`
  - `{"all": [...]}`, `{"any": [...]}`, `{"not": X}`

  There are no strings to evaluate, no arithmetic and no regular expressions. Every domain is finite.
- **Copy keys.** The file holds keys, never product copy. CSP console labels are evidence, kept inline with the date they were checked.
  - `ko: null` means the label is not yet verified, and the screen shows the English label with a note.
  - `ar: null` means the screen shows English, LTR-isolated (redesign 3.5).
- **Parsing.** Unknown keys, unknown IDs, a duplicate ID, or an option with both `next` and `outcome` or neither, make the parse fail. Go fails closed at boot. TypeScript throws at import, and a test covers this.

# 4. Evaluator contract (Go and TypeScript)

The input is (rules, cloud, answers, facts). Answers map question IDs to option IDs, and facts map fact IDs to values. The output is:

- `visible`: for the current question, every option with `enabled` and, when disabled, the reason key. An option is disabled when its `when` is false. It is never hidden (redesign 2.1).
- `single`: true when exactly one option is enabled. The screen then shows it as a fact.
- `next`: a question ID or an outcome ID.
- `conflict`: set when a `confirm` question's detected fact contradicts the earlier `ask` answer that the outcome names.
- `invalidated`: the answers made invalid by a change to an earlier answer. They are returned, never silently kept.

Both evaluators are pure, with no I/O, clock or randomness.

# 5. Tests

- **Go completeness (`cloudsetup`).** A breadth-first walk over answers and fact values, with depth bounded by the question count, asserts:
  - every leaf is a recipe, a not-supported outcome or a conflict outcome;
  - no question is unreachable;
  - no option's `when` is always false;
  - no `when` refers to an answer that comes later;
  - every `U` option has a `fallback`;
  - every not-supported outcome in references.md 3.1 is reachable (a fixed ID list: member account with organization scope, bill-source account with billed data, custom billing view, split cost allocation with pro forma);
  - every `detect` fact has a conflict case.
- **Pinning.** `embed_test.go` checks the file on disk, the embedded bytes and the digest, and that the bytes cannot be changed.
- **Parity.** A Go test writes `vectors.json` from a seeded, exhaustive walk. The TS test replays every vector and asserts identical output. A test compares the vector file's digest with the rule digest it was made from.
- **Copy keys.** Every `copy`, `reason` and `alternative` key has `en`, `ko` and `ar` in `setup/copy.ts`.
- **Dates.** `test_csp_rule_dates.py` fails on a `checked` date more than 90 days before an injectable "today", and has tests with fixed dates. It runs with the docs tests. It goes stale by design, which is its purpose.

# 6. AWS rule content (from references.md 3.1)

| ID | Mode | Question or fact | Options and conditions |
| --- | --- | --- | --- |
| A2 | ask | Who pays AWS for this account | We pay AWS directly; our customer pays us and we pay AWS (→ A2r) |
| A2r | ask | How you resell | Billing transfer (bill-transfer account), Billing Conductor billing groups |
| A3 | confirm | Account kind (fact `aws_account_kind`) | standalone, management, member. A mismatch with the answer gives a conflict |
| A4 | ask | Scope | Whole organization (only when the kind is management or the account is bill-transfer); this account; a billing group (only for Billing Conductor or bill-transfer) |
| A5 | ask or single | Price basis | Billed (not for a bill-source account [D]); pro forma (only with a billing view; with FOCUS [U] → fallback to CUR 2.0 console steps) |
| A6 | ask | Destination | New bucket (default, made by the stack); existing bucket (with a warning that its policy is overwritten [D]) |

Outcomes:

- recipes for billed and pro forma, each with the stack and the export guide;
- not-supported outcomes for:
  - a member account with organization scope;
  - a bill-source account with billed data;
  - a custom billing view;
  - split cost allocation with pro forma;
- a conflict outcome for the account kind.

Who does the cloud steps (redesign 2.2 step 3) and the account ID entry are screen state in R2c, not rules.

# 7. Alternatives considered

- **Rule file under `apps/console/src`:** rejected, because Go cannot embed it.
- **The server serves the rules over the API:** rejected. It adds an endpoint and a loading state for static data.
- **One evaluator in Go, compiled to WASM or called for each change:** rejected as heavier. Parity vectors give the same guarantee.
- **One file per CSP:** deferred. It would multiply the pins now.

# 8. Review class and owned files

- **Review:** architect and public contract (the rule schema), before code. ui-designer review comes at R2c.
- **Owned files:**
  - `packages/contracts/onboarding/*`
  - `modules/onboarding/cloudsetup/*`
  - `apps/console/src/modules/onboarding/setup/*`
  - `apps/console/vite.config.ts` (the inputs list only)
  - `tests/docs_format/test_csp_rule_dates.py`
  - this document

# 9. Review record

Not yet reviewed.
