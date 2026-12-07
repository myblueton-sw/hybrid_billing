---
type: Design
title: HYB-480 R2a, the CSP connection rule contract and evaluators
description: Designs the first slice of the connection wizard. It is a pinned AWS rule file with a closed condition language, plus an unpinned guide-label file with check dates. Go and TypeScript evaluators share golden vectors, with a completeness test and a label-date check. It has no screens and no stored answers.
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

- **Rule file.** `packages/contracts/onboarding/csp-rules.json`, with AWS only. It is digest-pinned.
- **Guide file.** `packages/contracts/onboarding/csp-guides.json` holds the CSP console labels with their check dates. It is schema-checked but not digest-pinned (3.3).
- **Embedding.** `embed.go` and `embed_test.go` beside them. They only embed the files, as `focus` does.
- **Go package `modules/onboarding/cloudsetup`.** It holds the parser, the evaluator, the completeness test and the vector generator (behind `go test -update`).
- **Vectors.** Golden vectors at `packages/contracts/onboarding/vectors.json`.
- **TypeScript.** The evaluator at `apps/console/src/modules/onboarding/setup/rules.ts`, with tests for parity, parsing and copy keys. Copy goes in `setup/copy.ts`.
- **Date check.** `tests/docs_format/test_csp_rule_dates.py`.
- **Build inputs.** The Vite revision inputs gain `../../packages/contracts/onboarding/csp-rules.json` and `csp-guides.json`. The bundle does not import `vectors.json`.

Not in R2a:

- R2b: the answer store, the save command, OpenAPI and the screen-binding register;
- R2c: the screens;
- Azure, GCP and the hub state projection.

# 3. Contract

## 3.1 Rule file (schema version 1)

```json
{
  "schema": 1,
  "facts": [{"id": "aws.account_kind", "values": ["standalone", "management", "member"], "evidence": "I"}],
  "clouds": {"aws": {"start": "aws.payer", "questions": [
    {"id": "aws.payer", "mode": "ask", "copy": "aws.payer",
     "options": [
       {"id": "direct", "copy": "aws.payer.direct", "next": {"question": "aws.kind"}},
       {"id": "resell", "copy": "aws.payer.resell", "next": {"question": "aws.resale"}},
       {"id": "partner_bills_us", "copy": "aws.payer.partner", "next": {"outcome": "aws.bill_source"}}]},
    {"id": "aws.kind", "mode": "confirm", "fact": "aws.account_kind", "copy": "aws.kind",
     "options": [{"id": "standalone", "copy": "aws.kind.standalone", "next": {"question": "aws.scope"}}],
     "conflict": "aws.kind_conflict"}
  ]}},
  "outcomes": {
    "aws.bill_source": {"not_supported": {"reason": "aws.reason.bill_source", "alternative": "aws.alt.partner_connects"}},
    "aws.kind_conflict": {"conflict": {"fact": "aws.account_kind", "question": "aws.kind"}},
    "aws.billed": {"recipe": {"id": "aws.billed", "guides": ["aws.stack", "aws.data_export"]}}
  }
}
```

- **IDs.** IDs are semantic (`aws.payer`, `aws.scope`) and live in one namespace. They are never reused with a different meaning.
- **`next`.** A tagged union, `{"question": id}` or `{"outcome": id}`.
- **`when` and `disabled`.** An option may carry `when`. Every option with a `when` must also carry `disabled: {"reason": key, "alternative": key}`.
  - A **disabled** option is visible and cites its reason. It can never lead anywhere.
  - A **not-supported outcome** is a terminal leaf, reached through an enabled option.
  - Each case in 6 names which of the two it uses.
- **Conditions.** `when` is a closed expression over enumerated IDs:
  - `{"answer": Q, "in": [...]}`
  - `{"fact": F, "in": [...]}`
  - `{"all": [...]}`, `{"any": [...]}`, `{"not": X}`

  An `answer` condition on a question with no answer on the current path is false. A `fact` condition on an absent fact is false.
- **Evidence.** The optional `evidence` is `D`, `I` or `U`. A `U` option must have a `fallback` guide ID.
- **Facts and modes.** A fact value is one of its listed values, or **absent**, meaning not yet detected.
  - A `confirm` question names a fact. Its option IDs equal the fact's values one to one.
  - When the fact is present, the matching option is preselected. When the fact is absent, the question behaves as `ask`.
  - Schema 1 allows only the modes `ask` and `confirm`. Adding `detect` later bumps `schema`.
- **Parsing.** It fails on:
  - an unknown key, an unknown or duplicate ID, or an unresolved question, outcome, fact, guide or fallback reference. `csp-guides.json` is embedded too, and both Go and TS check guide IDs across the two files. Copy keys live in TS `setup/copy.ts`, so only the TS test checks them;
  - a `next` that is not a tagged union;
  - an option with `when` but no `disabled`;
  - a `schema` other than 1.

  Go fails closed at boot. In TypeScript, a vitest test parses the shipped file at build time, so a broken file fails CI before it can break the bundle.

## 3.2 Versioning

- **`schema`** is the version of the format. A new key, operator or mode bumps it.
- **The content revision** is the file's SHA-256, pinned in `embed.go` like `focus`. Unlike the FOCUS spec pin, this pin is a **change detector**: it is updated in the same reviewed PR as the content.
- R2b stores the schema and the digest with every saved answer set. An answer set from another digest is re-walked, and any answer that has become invalid is returned as invalidated.

## 3.3 Guide file (labels and check dates)

- `csp-guides.json` maps guide IDs to steps. Each step has:
  - `labels` with `en`, `ko` and `ar` (each `null` or a path);
  - `checked`, a `YYYY-MM-DD` date;
  - `source`, a URL;
  - `alternative`, a copy key.
- The labels are evidence about the CSP console, not our copy.
  - `ko: null` means the label has not been verified. The screen shows the English label with a note.
  - `ar: null` means the screen shows English, LTR-isolated.
- **Pinning.** The file is schema-checked and its references are resolved, but it is not digest-pinned. Refreshing a date therefore leaves the rule pin unchanged (quality.md pin policy).
- **Date check.** `test_csp_rule_dates.py` fails when any `checked` date is more than 90 days before an injectable "today". It has fixed-date tests and runs with the docs tests.
  - Root decided (under the owner's standing delegation) that a stale date fails the docs suite, so stale labels are fixed before other work.
  - The owner may move it to a separate job.

# 4. Evaluator contract (Go and TypeScript, identical output)

**Input:** rules, cloud, answers (question ID → option ID) and facts (fact ID → value; absent if missing).

1. **Walk.** Start at `start`. At each question, compute every option's `enabled` value, in file order.
   - When a question has **zero enabled options**, the evaluator returns error `no_enabled_option`. The completeness test asserts this never happens.
   - When **exactly one** option is enabled and the question has no answer, that option is treated as the answer (`implicit: true`) and the walk continues.
   - For a `confirm` question with a present fact and no answer, the matching option is the answer (`implicit: true`), and the walk continues.
   - When an answer names a **disabled** option or an unknown ID, it is **invalidated**.
   - When the answer of a `confirm` question **differs from its present fact**, the walk stops at the question's `conflict` outcome.
   - Otherwise the walk follows the answer's `next`.
2. **Stop.** The walk stops at the first question with no valid answer, or at an outcome.
3. **Output.** Object keys are sorted, and arrays keep file order or path order:
   - `path`: the visited questions in order, each with its answer and `implicit`.
   - `current`: the question ID or null, with its options in file order. Each option carries `enabled`, its `disabled` keys when disabled, and `preselected`.
   - `next`: a tagged union, or null.
   - `invalidated`: answers that are not on the path or were rejected in step 1, as question IDs sorted in byte order.
   - `error`: null or a code.
4. **Conflict exits** (the screen calls the evaluator again):
   - "Use the detected value" replaces the answer with the fact value.
   - "Go back" removes the answer.

   Each exit's output lists what it invalidates.
5. **Purity.** No I/O, clock or randomness. The output is serialized as canonical JSON (sorted keys, no extra whitespace), so parity compares bytes.

# 5. Tests

- **Go completeness (`cloudsetup`).**
  - The `next` graph is acyclic. The walk's depth is bounded by the question count.
  - It enumerates every reachable state: each answer choice, and each fact as absent or each of its values.
  - It asserts:
    - every terminal state is an outcome;
    - no reachable question has zero enabled options;
    - every question and every outcome is reachable;
    - no option is disabled in every reachable state;
    - no `when` refers to a question that is not an ancestor on every path to the option's question;
    - every `U` option has a resolving `fallback`;
    - every reference resolves.
  - It asserts that every case in 6 is reached through its named mechanism: a disabled option, a not-supported leaf or a conflict outcome.
- **Pinning.** `embed_test.go` checks the file on disk, the embedded bytes and the digest, and that the bytes cannot be changed. The guide file is checked against its schema.
- **Vectors.**
  - `go test ./modules/onboarding/cloudsetup -update` regenerates `vectors.json`, an exhaustive enumeration with no seed. It records the rule digest.
  - The normal test only verifies that the file matches the generator and the current digest.
  - The vectors include changed earlier answers, answers off the path, unknown IDs and both conflict exits.
- **TypeScript.** Tests replay every vector and compare canonical bytes, parse the shipped files, and check that every copy key has `en`, `ko` and `ar`.
- **Dates.** Covered in 3.3.

# 6. AWS rule content (from references.md 3.1)

| Question | Mode | Options → next | Mechanism and evidence |
| --- | --- | --- | --- |
| `aws.payer` | ask | We pay AWS directly → `aws.kind`. Our customer pays us; we pay AWS → `aws.resale`. A partner bills us for AWS → **`aws.bill_source`** | Not-supported leaf. A bill-source account loses billed cost data [D]. That the partner's transfer account should connect instead is [I] |
| `aws.resale` | ask | Billing transfer (we are the bill-transfer account) → `aws.kind`. Billing Conductor billing groups → `aws.kind` | — |
| `aws.kind` | confirm, fact `aws.account_kind` [I: detection needs organization read access, which is [U] for the read role; when absent, the user answers] | standalone, management, member → `aws.scope`. If the answer differs from the fact → **`aws.kind_conflict`** | Conflict outcome |
| `aws.scope` | ask | Whole organization → `aws.basis` (disabled unless kind = management or resale = transfer; reason: a member account covers itself only [D]). This account → `aws.basis`. A billing group → `aws.basis` (disabled unless resale is Billing Conductor or transfer; always [U] with a fallback, because who may set up Billing Conductor outside a management account is not documented) | **Disabled option** for a member account with organization scope |
| `aws.basis` | ask, or single when only one option is enabled | Billed → `aws.destination` (disabled when the scope is a billing group; reason: a billing group exports pro forma data [D]). Pro forma → disabled in schema 1 (reason: FOCUS with a billing view is [U] and our intake reads FOCUS only; alternative: connect billed data, or wait for Q-2a-1) | **Disabled option** until Q-2a-1. The questions about billing-view type (custom view not supported [D]) and split cost allocation (must be off [D]) come back when the owner answers Q-2a-1, so the user is never asked questions that can only end in "not supported" |
| `aws.destination` | ask | New bucket, made by the stack (default) → `aws.billed`. Existing bucket → `aws.kms` (with a warning that its policy is overwritten [D]) | — |
| `aws.kms` | ask | SSE-S3 or none → `aws.billed`. A KMS customer-managed key → `aws.billed_kms` ([U] delivery, [I] `kms:Decrypt`; fallback to the key policy steps) | — |

Recipes:

- **`aws.billed`:** the stack guide, then the export guide. The table is FOCUS 1.2, the format gzip CSV (design.md Q10) and the versioning "Create new data export file". The guide states the quota of 2 exports per table per billing view [D]. FOCUS 1.0 and CUR 2.0 are deferred, because intake reads FOCUS 1.2.
- **`aws.billed_kms`:** the same as `aws.billed`, plus the key policy step, marked [U].
- **Member accounts:** the guide notes that a member account's data starts from the date it joined the organization [D].

Account ID entry and "who does the cloud steps" are screen state in R2c.

# 7. Alternatives considered

- **Rule file under `apps/console/src`:** rejected, because Go cannot embed it.
- **The server serves the rules over the API:** rejected. It adds an endpoint and a loading state for static data.
- **One evaluator, through WASM or a server call:** rejected as heavier. Vectors give parity.
- **One file per CSP:** deferred, because it multiplies the pins.
- **Labels and dates inside the pinned file:** rejected. Every date refresh would change the pin (B5).

# 8. Review class, owned files and owner question

- **Review:** architect and public contract, before code. ui-designer review comes at R2c.
- **Owned files:**
  - `packages/contracts/onboarding/*`
  - `modules/onboarding/cloudsetup/*`
  - `apps/console/src/modules/onboarding/setup/*`
  - `apps/console/vite.config.ts` (the inputs list only)
  - `tests/docs_format/test_csp_rule_dates.py`
  - this document
- **Q-2a-1, for the owner:** for AWS pro forma (reseller rates), should we later accept CUR 2.0 through a billing view? FOCUS with a billing view is unverified [U] and intake reads FOCUS only. Recommendation: keep it not supported until a real reseller account verifies FOCUS with a billing view.

# 9. Review record

- **Round 1** (architect and public contract, of `45d7a54c`): FAIL. Folded as follows:
  - B1 (unreachable cases) → `aws.payer` bill-source, `aws.view` and `aws.split` in 6;
  - B2 (disabled vs not-supported) → 3.1 `disabled`, and the mechanism column in 6;
  - B3 (conflict) → `confirm` semantics in 3.1, and 4 step 1 and step 4;
  - B4 (evaluator) → 4;
  - B5 (pin vs dates) → the guide file in 3.3, and 3.2;
  - N1 (evidence) → 6;
  - N2 (missing cases) → 6, the recipes;
  - N3 (completeness) → 5;
  - N4 (vector writing) → 5;
  - N5 (versioning and IDs) → 3.1 and 3.2;
  - N6 (Vite and TS) → 2 and 3.1;
  - N7 (files and the date job) → 2, 3.3 and 8.

  A bounded re-review is required.
- **Round 2** (bounded re-review of `1569c5d1`): PASS WITH CONDITIONS, with no blocker. Folded as follows:
  - C1 (invalidated order) → 4 step 3;
  - C2 (evidence that depends on a condition) → `aws.scope` billing group is always [U];
  - C3 (questions that end only in "not supported") → pro forma is a disabled option, and `aws.view` and `aws.split` are deferred to Q-2a-1;
  - C4 (copy keys in Go) → 3.1 parsing;
  - C5 (inference label) → `aws.payer`.

  The optional notes on the `mode` set and `vectors.json` are folded too. These are design edits within the reviewed structure, so code may start. The R2a change review checks them.

# 10. Implementation notes

Implemented on `feat/HYB-480-r2a-rules`. The R2a change review checks these points against sections 3 to 6.

- **Billing group scope.** `aws.scope` option `billing_group` leads to a not-supported leaf, `aws.group_pro_forma`, instead of `aws.basis`.
  - Section 6 disables Billed for a billing group, and pro forma is disabled in schema 1. A billing group would therefore reach `aws.basis` with zero enabled options, which section 5 forbids.
  - As a result, `aws.basis` option `billed` has no `when`. `aws.basis` is answered implicitly with Billed in every reachable state. The billing group option keeps its `when`, its `disabled` keys and its `U` evidence with the `aws.billing_group` fallback.
- **Always disabled options.** An option with `disabled` and no `when` is always disabled, and it carries no `next` (pro forma). The parser rejects such an option when it has a `next`. The completeness rule "no option is disabled in every reachable state" applies to options with `when`. For an always disabled option the test asserts that it is never enabled.
- **Earlier-question rule.** The test asserts that every `answer` in a `when` names a question from which the option's question can be reached. It does not require that question to be on every path.
  - Section 6 makes `aws.scope` depend on `aws.resale`, which lies only on the resale branch. The strict reading of section 5 would reject that content.
  - An answer that is absent from the path makes the condition false (3.1), so the outcome stays deterministic.
- **Error codes.** Besides `no_enabled_option`, the evaluator returns `unknown_cloud`, and `invalid_input` for an answer key or value outside the ID grammar, an unknown fact ID or an unlisted fact value. In those two cases `path` and `invalidated` are empty.
- **ID grammar.** IDs and copy keys match `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`. Option IDs, fact values and cloud IDs match `^[a-z][a-z0-9_]*$`. All output strings are therefore ASCII, so Go and TypeScript sort and serialize them the same way.
- **Output shape.** `current` is `{"question", "options"}`. Each option has `id`, `enabled` and `preselected`, plus `disabled` (`reason`, `alternative`) only when it is disabled. In schema 1 `next` is always `{"outcome": id}` or null.
- **Conflict.** Any answer on the path that differs from a present fact stops at the conflict outcome, whether the answer is explicit or implicit. In the AWS rules only an explicit answer can differ. The exits are `UseDetected` and `GoBack` in Go and `useDetected` and `goBack` in TypeScript.
- **Recipe ID.** The `id` of a recipe is a copy key (the recipe title). The TypeScript copy test checks it.
- **Guide file.** The file is `{"schema": 1, "guides": {id: [step]}}`. All steps were checked on 2026-12-07, and `ko` and `ar` are null.
  - Only two English labels are recorded in references.md 3.1: `aws.stack` "Create stack", and `aws.data_export` "Billing and Cost Management → Data Exports → Create".
  - The `aws.key_policy` and `aws.billing_group` steps have `en: null`, because references.md records no label for them.
  - Every step cites the only AWS URL that references.md records (the FOCUS 1.2 table dictionary). Each step gets a more precise source when references.md records one.
  - The guide notes on member-account start dates, the quota of 2 exports per table, and the FOCUS 1.2, gzip CSV and versioning settings are not guide labels. They move to the R2c screen copy.
- **Vectors.** `vectors.json` stores each output as its canonical JSON string, so the TypeScript test compares bytes.
  - It holds 928 vectors (about 650 KB). Variants that change earlier answers are generated only for the assignment where every fact is absent; every fact assignment is otherwise enumerated.
  - Regenerate with `go test ./modules/onboarding/cloudsetup -run Vectors -update`.
- **Console tests.** The console runs `node:test` through `tsx`, not vitest. Root added `setup/rules.test.ts` and `setup/copy.test.ts` to the `test` script of `apps/console/package.json` (`5991f3cc`), which is outside the owned files. The console suite ran 2,035 tests with 0 failures.
- **Source guards.** `source_test.go` was added to both Go packages (`no-comments.md`). The `cloudsetup` guard allows only the `packages/contracts/onboarding` import.
- **Product copy.** EN, KO and AR copy in `setup/copy.ts` is an AI draft. It needs technical-writing review, and native-language review for KO and AR (`product-terminology.md`). The terms for billing transfer, billing group, pro forma and billing view in KO and AR are not yet in the glossary.
- **Repeated JSON keys.** Go `decode` rejects a repeated key in any object before parsing (`uniqueKeys`), with tests at every depth. TypeScript keeps the last value, but the same shipped bytes fail the Go boot parse and CI first. Go requires the literal `1` for `schema`; TypeScript compares the parsed number.
- **Future dates.** The date check also fails a `checked` date after today.
- **Change review** (independent, of `5991f3cc`): PASS WITH CONDITIONS. All four deviations were accepted. C1 (repeated keys), C2 (future dates) and C3 (this note) were fixed by root. For R2b: an unlisted detected fact value is `invalid_input`, and R2b decides whether a stale detected value counts as absent.
