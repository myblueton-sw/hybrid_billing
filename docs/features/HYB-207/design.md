---
type: Design
title: Formula settings, syntax, conditionals, row sums, computed impact, the HB-23 approval subject and use by rating for W-17
description: Records what of W-17 exists after HB-206 and designs one exact primitive shared with rating, conditionals and pool sums under a second semantics label with a work budget, a call-only text syntax, a computed asynchronous impact over a server-derived manifest, activation through a formula_activation stage of modules/approvals with an effective-from date and re-approved pricing policies, formula rules pinned by revision in the rating engine, installation settings, rights, a journal and reads, as ten mergeable steps with root decisions taken under the owner's delegation; revised after design review round 1.
status: draft
ticket: HYB-207
updated: 2026-12-03
tags: [HYB-207, W-17, formula]
sources:
  - resource: ../HB-206/plan.md
  - resource: ../HB-206/verification.md
  - resource: ../HB-204/plan.md
  - resource: ../HB-208/plan.md
  - resource: ../HB-221/plan.md
  - resource: ../HB-222/plan.md
  - resource: ../HYB-179/design.md
  - resource: ../HYB-201/design.md
  - resource: ../../contracts/billing/claim-and-numeric.md
  - resource: ../../contracts/commands/planning-actions.md
  - resource: ../../architecture/data-ownership/monthly-settlement-schema.md
  - resource: ../../architecture/data-ownership/logical-data-schema.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../planning/v1.16/planning-decisions.md
  - resource: ../../ui/screens/B09/spec.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
---

# HYB-207 design

Written on 2026-12-03 in `/private/tmp/hyb207` (branch `design/HYB-207`, main `0235684c`) and revised the same day after design review round 1 (section 11). Design and step plan only; no product code. Marks: **F** fact read in code or records at that revision, **A** assumption, **U** unknown, **D** decision proposed here, **R** root decision under the owner's delegation (section 3). Every **R** is also provisional for the register HYB-453 (`docs/handoff/2026-12-02-build-out-handoff.md:14`).

# 1. Goal and acceptance

**Goal.** Make W-17 usable: a person writes a formula set as text, the server checks it under recorded limits, computes its impact over a fixed manifest asynchronously, a separate eligible human approves that exact subject through the HB-23 register, and only then does the revision become the one the rating engine uses. Nothing billed so far changes silently, and everything fails toward not billing.

**Acceptance criteria (ticket level).**

1. `modules/rating` and `modules/formula` compute with `packages/primitives/exact` only; every existing rating result, trace text and candidate digest is byte-identical (pins of section 7.1).
2. A set can express a price by whole volume (conditionals over a pool sum) and is refused with exact findings where it cannot be typed or bounded.
3. A set written in the text syntax parses to the tree, prints canonically, and round-trips to the same content digest; oversized or malformed text is refused before unbounded work.
4. An impact is computed by the server over a manifest the server derives and freezes; the result has a digest; a caller-written impact is no longer accepted on the server path.
5. Activation needs a current full impact with nothing failed or without a value over a manifest that is unchanged at request and at activation, an approved `formula_activation` request in `modules/approvals` by an eligible human who is neither author nor requester and holds an authority covering the request amount, every approved pricing policy binding the set re-approved for this revision, and an effective-from date; it is consumed once, and a later revision of the same set can be activated the same way.
6. A pricing policy rule of type `formula` names a set, revision and content digest; a capture rates with that revision only while it is active and its usage period starts on or after the revision's effective-from date; the candidate records set, revision, digest and epoch; stored candidates are re-rated with their recorded revision, never the active one.
7. Every write records its actor, survives restart through one journal, and replay reproduces the registry state; settings are bounded and 0 means the conservative default.
8. Another workspace's set is indistinguishable from a missing one on every command and read.
9. RATE01, SEC01, COM07 and the formula half of AUD-AR-07 run at system level in step 10, with DBA and QA verification by reviewers separate from the author.

# 2. Facts

## 2.1 Requirement sources (F)

| Source | Text relied on | Location |
| --- | --- | --- |
| HB-17 | Settings and restricted formulas without arbitrary code or network; draft, static checks, full impact, approval and activation remain separate; open: DSL operators, variables, aggregation and code-extension conditions; acceptance COM07, RATE01, SEC01, AUD-AR-07; detail AR-07; screens B04, B06, B07, B08, O03 | `docs/planning/v1.16/planning-reconciliation.json:462-485`; HB-206 restatement `docs/features/HB-206/plan.md:16-19` |
| HB-23 | Explicit human approval and segregation; affected revisions require renewed approval; acceptance includes SEC01 and AUD-AR-07 | `planning-reconciliation.json:619-638`; `docs/features/HB-221/plan.md:16-18` |
| Formula contract | Proposed AST: decimal constants, declared variables, exact arithmetic, explicit `divide_round`/`round`, dimension-compatible comparisons, conditional selection, `min`/`max`, approved full-pool sums; each profile fixes operators, variables, scope, limits and budget; missing budget blocks activation; no code, network, clock or random; pools stay complete economic scopes | `docs/contracts/billing/claim-and-numeric.md:61`, `:63` |
| FormulaProfile | Policy-revision subtype with allowed operators and budgets; no universal defaults | `docs/architecture/data-ownership/logical-data-schema.md:105` |
| RATE01, COM07 | Same result for the same input under versions; 100 × 1.2 = 120 markup against 100 / 0.8 = 125 margin; target margin of 100% or more rejected before activation or calculation | `docs/features/HB-204/plan.md:17`; `docs/architecture/data-ownership/monthly-settlement-schema.md:120` |
| SEC01 | A manipulated approval is blocked by server checks of permission and hash | `docs/features/HB-206/plan.md:17` |
| AR-07, AUD-AR-07 | Adjustments as explicit difference lines, never overwriting source or existing charge lines; changed results cannot submit under a prior approval | `monthly-settlement-schema.md:93`, `:123`; `docs/ui/screens/B09/spec.md:203`; commands `docs/contracts/commands/planning-actions.md:80-96` |
| D-03 | Owner packet for the numeric/DSL proposal, OPEN | `docs/planning/v1.16/planning-decisions.md:34` |

## 2.2 Code at main `0235684c` (F)

- `modules/formula` (HB-206): ten node kinds, four types, `Compile`, `Evaluate`, a registry with states draft to active, an epoch, a subject digest `formula_approval_subject_v1`, and `RecordImpact` that stores a caller's statement (`modules/formula/registry.go:175`). `RecordApproval` takes one approver (`registry.go:206`); `Activate` and `Withdraw` record no actor (`registry.go:237`, `:263`). Nothing imports it.
- Provisional HB-206 choices and residuals: `docs/features/HB-206/verification.md:430`; not verified: `:434`.
- Three copies of the same exact arithmetic and six-mode rounding: `modules/rating/fraction.go` (fractions not reduced; `round` on raw numerator and denominator), `modules/formula/fraction.go` (lowest terms), and `packages/primitives/exact/exact.go` (public, lowest terms, `Quanta` at `:98`), the last made public by HB-208 with the move left to a follow-up (`docs/features/HB-208/plan.md:24`). HYB-209 also lists the move in its scope.
- `modules/rating` has seven rule types including `volume` (`modules/rating/types.go:66-74`) and one direct use of raw fraction parts, the percentage discount (`modules/rating/rate.go:253`). Its types carry no JSON tags, so field names are encoded.
- The only rating call site in the server is `rateCandidateInput` (`apps/api/server/approvalproducer.go:215-225`); charge candidates are a JSON envelope of input and result hashed with SHA-256 (`approvalproducer.go:195-203`), schemas `hb_charge_candidate_v5` to `v7` (`approvalproducer.go:239-247`); digests are pinned (`apps/api/server/candidateauthor_test.go:40`, `apps/api/server/candidatecapture_http_test.go:169`).
- `modules/approvals` (HB-221) is wired in the server, in memory and not journaled (`apps/api/server/approvalseed.go:41`). Stages are a closed map of four (`modules/approvals/types.go:32-35`, `:78`); deciders must be human (`modules/approvals/decisioncheck.go:30`) and neither author nor requester (`decisioncheck.go:36`); authorities carry a currency and limit; execution re-checks digests and consumes once. Stage-parameterised policy commands exist (`apps/api/server/financialpolicystage.go:21-31`).
- `modules/adjustments` (HB-222, AR-07 register) has no caller.
- `modules/jobs` runs leased asynchronous tasks; the collector is the pattern (`apps/api/server/collectrun.go:51`, `:79-105`). `modules/appendjournal` is the journal used by contracts and reconcile.
- `approvals.Execute` consumes per stage and target (or item): the executed key is `[stage, target]` (`modules/approvals/execute.go:73-78`), so a target can be executed once ever. A request's digests must match the confirmed policy's `Required` list (`modules/approvals/requests.go:102`). A policy allows at most three approvals (`modules/approvals/admin.go:55`).
- The formula registry refuses a second approval while one is recorded (`modules/formula/registry.go:188`, `:216-221`). `jobs.Create` returns the stored job for an existing identifier with the same content (`modules/jobs/registry.go:181-191`), so an identifier cannot be reused for a retry; job kinds are registered in `jobs.Limits.Kinds` (`modules/jobs/types.go:240`).
- Stored candidates are re-rated and compared with `reflect.DeepEqual` on the evidence paths (`apps/api/server/financialsubject.go:125-143`, `apps/api/server/evidencerestrict.go:118`).
- The formula package already has a source scan (`modules/formula/property_test.go:704-729`) that counts seven non-test files and has no `QuoRem` word.
- Command field values are at most 4,096 bytes (`apps/api/server/server.go:269`). Mutating commands require step-up (`apps/api/server/stepup.go:44`). Every registered command has a trust-hold row (`apps/api/server/trusthold.go`).
- Sibling patterns reused: installation actions confined to the boot workspace and reads under `administer_installation` (`docs/features/HYB-179/design.md:96`, `:105`); journal with recorder, byte reserve and replay (`HYB-179/design.md:264-290`).

## 2.3 Assumptions and unknowns

- **A1.** A candidate's recorded result is the right baseline for a difference (R10); the owner has not said.
- **A2.** Lines given to one rating rule are the complete economic pool (`claim-and-numeric.md:63`; HB-204 rates a whole pool).
- **U1.** The concrete formulas customers need beyond whole-volume pricing; the source's three examples have no inputs in the planning files (`HB-204/plan.md:17`).
- **U2.** Whether approvals will be persisted (HB-221 residual); this design does not depend on it.

# 3. Root decisions

**Delegation (F).** The owner delegated the pending build-out decisions to root on 2026-12-03 ("go ahead; make the decisions that are needed", `docs/features/HYB-179/design.md:84`). Each decision below is "Root decision (2026-12-03), changeable", chosen to bill less rather than more, keep the surface smallest, require two people, and activate nothing without a full impact and approval. None closes D-03 or D-06, which stay OPEN.

| No. | Root decision (2026-12-03), changeable | Reason | How to change it |
| --- | --- | --- | --- |
| R1 | **Operators at launch:** the ten HB-206 kinds plus `if`, `lt`, `le`, `eq` and `sum`. No explicit `round`/`divide_round` node, no `and`/`or`/`not`, no `abs`, no functions, strings or dates | The smallest subset of the contract's proposal (`claim-and-numeric.md:61`) that writes whole-volume prices; nested `if` expresses `and`/`or`; each formula already rounds once | A new kind under a new semantics label (R6) |
| R2 | **Variables at launch:** scalar variables and row variables declared in the set. When used by rating only the row variables `cost` (money in the policy currency) and `quantity` (one unit) are bound; a set with any scalar variable cannot be bound to rating. Parameters are constants inside a revision | No unchecked parameter store; changing a price is a new revision through the full path | A parameter store as its own governed revision type |
| R3 | **Aggregation scope at launch:** one scope, the pool of lines one rating rule covers in one call. `sum` only; no nested `sum`; no reference inside a `sum` operand; nothing across pools, periods or customers | Pools stay complete economic scopes (`claim-and-numeric.md:63`); smallest scope that prices whole volume | A further scope kind with its own manifest rules |
| R4 | **Conditionals are lazy within a tree:** `if` evaluates its condition, then only the selected branch; a reason in the condition is the `if`'s reason. References anywhere in the tree are still computed first (HB-206 N3), so no limit error is hidden | A division by zero in a branch not taken must not block a price; limit errors stay visible | Semantics label change |
| R5 | **What a reference sees:** unchanged from HB-206: money rounded at its quantum, other types exact | An amount exists only at its quantum; shares and unit prices lose nothing | Semantics label change |
| R6 | **Semantics label:** content using only HB-206 kinds and no rows prints `formula_v1` and keeps its digest; any new kind or row prints `formula_v2` | Existing content digests never change | New label per future change |
| R7 | **Code extensions are never activated in HYB-207.** No extension point exists and `modules/plugins` is not used for formulas | HB-17 calls a plugin another contract; no requirement here uses one | Owner decision and a separate contract |
| R8 | **Separation of duties:** approval through a new stage `formula_activation` of `modules/approvals`; deciders human, not the author and not the requester (the person who requests approval); an authority in the set currency covering the request amount (R24); activation by a holder of `activate_formulas` who is not the author. The approvals target is per set and revision (4.8), so each revision is executed once and a later revision is not blocked. Without a confirmed stage policy, or with one that does not require `rule`, `input` and `result`, activation is refused. Sample seed policy: one approval, digests `rule`, `input`, `result` required, validity 7 days | Reuses the existing HB-23 register with eligible approvers, limits and recorded actors; at least two people for every activation | `formula_policy.propose|confirm` (two-person in approvals) |
| R9 | **Approval needs a computed full impact** of the current epoch with nothing failed or without a value; zero subjects is accepted (R24 sets the amount). The manifest is recomputed at `request_approval` and at `activate`, and a different digest refuses with `evidence_stale`. The server never records a `sample` impact | Partial execution never produces an approvable amount (`claim-and-numeric.md:63`) | Module keeps `sample` for a future preview |
| R10 | **Impact subjects and baseline:** the manifest is the session workspace's charge candidates whose recorded input binds the set, frozen with their digests when the impact starts; the baseline is each candidate's recorded result; the difference is new total minus recorded total per candidate. Never caller-supplied; over `formula_impact_subjects` the impact is refused, never sampled | Server-derived and reproducible; the recorded result is what was actually computed | Another manifest kind |
| R11 | **Asynchronous computation** as one `modules/jobs` job per attempt, identifier carrying a journaled attempt number, with one task per part of at most 250 subjects; refused `limit_exceeded` when the parts exceed `jobs.Limits.Tasks` or the workspace's job limit; the impact is recorded only when every part completes, every subject's digest is unchanged and, under the formula lock, the epoch and revision state are still those at start; otherwise nothing is recorded (`impact_stale`); a failed or cancelled attempt records nothing and a new attempt can start | No partial impact; retries possible; restart-safe through jobs | Part size is a constant |
| R12 | **One currency per approval:** an impact whose changed money amounts are in more than one currency is refused (`impact_mixed_currency`); the amount follows R24 | An approvals subject has one currency and the authority one limit | Several requests per currency |
| R13 | **Prospective only (revised in round 1):** activation never changes a recorded candidate, approval or issued document, and nothing earlier is repriced. Changed past captures in an impact are labelled `would_differ`, which is information and not a request for an adjustment; HYB-207 creates no adjustment drafts, and retroactive repricing needs an owner decision. Drafting through `modules/adjustments` for other AR-07 causes belongs to HYB-205. HYB-207 runs the half of AUD-AR-07 that says changed results cannot submit under a prior approval | A new formula is a new price for later usage; repricing the past is a separate financial decision | Owner decision on retroactive repricing |
| R14 | **Pricing policies pin a revision and are re-approved (revised in round 1).** A pricing policy rule of type `formula` names set, target, revision and content digest; proposal and approval are refused unless that revision is `approval_recorded` or `active` with that digest. Activation of revision n is refused (`prerequisite_failed`) while any approved, unrevoked pricing policy of the workspace binds the set at another revision; those policies are revoked and re-approved for n first. A capture uses the policy's revision only while it is active (else `formula_unavailable`) and records set, revision, digest and epoch. Re-rating of stored candidates resolves the recorded revision, never the active one | HB-23: affected revisions require renewed approval (`planning-reconciliation.json:619-638`); a pin makes RATE01 reproducible | Owner may accept activation without re-approval |
| R15 | **Withdrawing the active revision** is single-person with `activate_formulas` and a reason, recorded; bound captures are then refused. A return is a new revision through the full path. Listed under Q3 | It stops billing for bound policies, so it bills less | Two-person withdrawal |
| R16 | **General settings** are installation settings (section 4.10) with bounds and 0 as the default; each revision records the limits and profile it was checked under, and evaluation, impact and replay use the recorded ones. No workspace parameter store | Replay uses recorded settings; a settings change affects later checks only | Per-workspace settings with their own approval |
| R17 | **Syntax:** call-only grammar, no infix, no comments; canonical print; text and its canonical print each at most `formula_text_bytes` (at most 4,096, the command value limit), a longer print refused `syntax_too_long`; the user's text is not stored, only the tree and its canonical print | Unambiguous with the identifier rule; no free text; bounded | Infix grammar under a new syntax version; an upload path for larger sets |
| R18 | **Rights:** four installation actions `author_formulas`, `run_formula_impact`, `approve_formula_changes`, `activate_formulas`; commands only in the boot workspace with `formula_workspaces` default 1; reads under `administer_installation`; sample seed grants to `sample-admin` and `sample-admin-2` only | Same confinement as contracts (`HYB-179/design.md:96`, `:105`) | Additive actions; per-workspace rights with HYB-193 Q2 |
| R19 | **Persistence:** one formula journal; a recorded approval is evidence, not authority; activation needs a live approved request. After a restart a revision in `approval_recorded` whose request is not live returns to `impact_recorded` by a journaled `approval_reset` on the next `request_approval`, the old approval moving to the history | Recorded flags are never authoritative; approvals are not persisted (U2) | When approvals are persisted, the reset is not reached |
| R20 | **No screen in HYB-207;** a follow-up ticket covers B07/B08 formula screens with the `ui-designer` role | The ticket scope names commands, permissions and persistence, not screens | Owner may pull screens in |
| R21 | **Budgets are deterministic:** nodes, depth, digits, rows, subjects and a work budget (4.3); no wall-clock budget in any result; a part that exceeds its lease fails and nothing is recorded | Results must not depend on machine speed; a missing budget blocks activation (`claim-and-numeric.md:63`) | — |
| R22 | **Formula rules in rating** take no included quantity, tiers, discounts, minimum or maximum; the output is money in the policy currency with the policy's quantum and mode; the amount is distributed by quantity when the set has a `quantity` row, else by cost; a zero total weight, a negative weight or a negative formula output holds the rule | One rounding per amount; no double rounding; a pool that cannot be distributed is not billed; the allocation refuses negative weights | Add rule fields additively |
| R23 | **Effective-from (new in round 1):** each activation records an effective-from date (UTC, today or later, at most 3,660 days ahead); a formula rule whose usage period starts before the bound revision's effective-from date holds (`formula_not_effective`) | No new price on earlier usage | Owner decision on backdating |
| R24 | **Approval amount (revised in round 2):** every formula activation request carries the highest limit among the stage's active authorities in the set currency, fixed and recorded with the request (not in the impact subject digest); the sum of absolute differences is recorded alongside for information. Only an approver at the top limit can decide (no authority: `no_authority`). Authority limits do not bound future amounts | Past differences do not measure future billing; neither an empty impact nor a tiny difference may be approvable by the smallest authority | Owner decision on the measure of authority limits (Q9) |

# 4. Model

## 4.1 Shared exact primitive (D, step 1)

`modules/rating` and `modules/formula` drop their `fraction.go` and use `exact.Fraction`; no new primitive API is needed. Rounding of a value with a positive denominator depends only on the value, so a reduced and an unreduced fraction of the same value give the same quotient and the same tie decision; rating's denominators are always positive (cost and quantity denominators, `per` in {1, 1,000, 1,000,000}, and `1 − margin` with margin below 1). Rating's trace text already reduces (`fraction.go` `text`), so `Text` of a reduced fraction prints the same bytes. The mapping and safety net are in step 1.

## 4.2 Conditionals (D, step 2a)

- New type kind `condition`, the type of `lt`, `le` and `eq`, usable only as the first operand of `if`; a variable, constant, output or other operand of kind `condition` is `type_mismatch` (a declared `condition` type is `malformed`).
- `lt(a, b)`, `le(a, b)`, `eq(a, b)`: exactly two operands of equal type, compared exactly. `if(c, x, y)`: exactly three operands, `c` a condition, `x` and `y` of equal type, giving that type.
- Evaluation follows R4. `eq` on money compares the values the tree holds (a referenced amount is rounded, R5).
- Whole-volume example: `if(le(sum(var(quantity)), num(1000, quantity(gb))), mul(sum(var(quantity)), num(10, price(KRW, gb))), mul(sum(var(quantity)), num(8, price(KRW, gb))))`.

## 4.3 Row scope and pool sums (D, step 2b)

- A set declares `rows`, each a name and type, apart from scalar `variables`; names are unique across both.
- `sum(x)`: one operand of any type except `condition`, evaluated once per row with that row's values and summed exactly; type of `x`. Over zero rows the sum is zero of that type.
- New findings, after `rank_conflict` in this order: `row_outside_sum` (a row variable not under a `sum`), `nested_sum`, `reference_in_sum`. Malformed: a `sum` without exactly one operand, an `if` without three, a comparison without two.
- `(*Compiled).EvaluateRows(target, inputs []Input, rows [][]Input)`; `Evaluate` is `EvaluateRows` with no rows. More rows than `Limits.Rows` is a limit error before any is read; a row is judged like inputs (row names only). A row value not known inside a `sum` gives `variable_not_known` for the sum. The digit limit applies after every addition of the sum.
- `Limits` gains `Rows` (1 to 100,000) and `Work` (1 to 100,000,000); `formula_v1` sets need them valid like the others.
- **Work budget.** The static work of a formula is the count of its nodes outside any `sum` plus, for each `sum`, the nodes of its operand times a rows bound, plus the work of every formula it reaches. `RunCheck` computes it with the rows bound `Limits.Rows` and adds the finding `too_much_work` when it exceeds `Limits.Work`; the work and both limits are recorded with the revision. `rating.CompileWith` recomputes it with the rows bound `rating.Limits.Lines` and refuses a binding above the recorded `Work`. A revision without a recorded budget cannot be approved or activated.
- A `sum` over zero rows is zero; a row value not known inside a `sum` over one or more rows is `variable_not_known`, never zero.

## 4.4 Content digest and semantics (D, step 2)

The HB-206 print is unchanged for v1 content. A v2 print starts with `formula_v2`, then variables as in v1, then the count of rows and each row as name, kind, currency, unit, then formulas as in v1; a node prints its kind and, for the new kinds, its operands in order (arity is fixed by kind). `Semantics` in a result is the content's label.

## 4.5 Text syntax (D, step 3)

```
set       = { statement ";" }
statement = "variable" NAME type | "row" NAME type
          | "formula" ID "target" ID "rank" INT "output" type "quantum" QUANTUM "mode" MODE "=" expr
type      = "number" | "money" "(" CUR ")" | "quantity" "(" ID ")" | "price" "(" CUR "," ID ")"
expr      = "num" "(" NUMBER [ "," type ] ")" | "var" "(" NAME ")" | "ref" "(" ID ")"
          | OP "(" expr { "," expr } ")"
OP        = add | sub | mul | div | min | max | gross_up | if | lt | le | eq | sum
```

- Words are maximal runs of `[A-Za-z0-9._:-]`; punctuation `( ) , ; =`; whitespace space, tab, CR, LF; any other byte is `syntax_byte`. Keywords are positional, so a name may equal a keyword. `num` without a type is a number. A row variable uses `var` like a scalar.
- `Parse(profile, limits, text) (Set, *SyntaxError)`: text over `formula_text_bytes` is `syntax_too_long` before any byte is read; nodes counted while parsing, `too_large` and `too_deep` as in HB-206 at the first excess; errors carry a code (`syntax_unexpected`, `syntax_byte`, `syntax_too_long`, `too_large`, `too_deep`) and a byte offset, nothing else of the text.
- `Print(Set) string`: one statement per line in digest order, single spaces, `", "` between operands. Properties: `Print(Parse(Print(s))) == Print(s)` and equal content digests.
- `formula.parse` and `formula.draft` also refuse a set whose canonical print exceeds `formula_text_bytes` (`syntax_too_long`, offset 0), so the journal and reads never hold a longer text. Depth is checked before each descent; a number token longer than 64 bytes is refused before `decimal.Parse`.

## 4.6 Registry changes (D, step 4)

- `Impact` gains `ResultDigest`, `Currency`, `Absolute` (sum of absolute differences, decimal text), `Amount` (R24) and `Requester`, the actor of `formula.impact_start`; `formula.request_approval` is refused `permission_denied` unless its actor is that requester; it gains a bounded `Differences` list (subject, subject digest, state `changed`, `without_value`, `failed`, baseline, new, delta) in manifest order, at most `RegistryLimits.Subjects` (1 to 100,000). Unchanged subjects are counted, not listed.
- Revision records the `Limits` and profile identity it was checked under; `RunCheck` uses the registry's current limits and stores them; every later use of the revision uses the stored ones.
- Subject digest `formula_approval_subject_v2`: v1 fields plus result digest, currency, absolute amount, requester and a digest of the recorded limits and profile identity (closes HB-206 N11).
- `RecordApproval(ws, set, n, Approval{Request, RequestDigest, Policy, Requester, Approvers []string, Subject})`: rejected when any approver equals the author or the requester, or the approver list is empty.
- `ResetApproval(ws, set, n, actor)`: on `approval_recorded` of the current epoch only, returns the revision to `impact_recorded` and moves the recorded approval to the history; the server calls it, journaled as `approval_reset`, only when `request_approval` finds no live request in `modules/approvals` for that approval (after a restart). It never applies to an active revision.
- `Activate(ws, set, n, actor, effectiveFrom)` records the effective-from date (R23); the date is part of the activation record, not of the subject digest.
- `RecordImpact`, `Activate` and `Withdraw` take an actor; `Activate` refuses the author. Every view shows actors.
- `Op` and `Restore(ops)` as in contracts (`HYB-179/design.md:266-268`): each write yields an `Op` with sequence and time; `Restore` replays on a fresh registry with recorded clock and requires equal results.

## 4.7 Impact (D, step 7)

- **Start.** `formula.impact_start` on a `checked`, `impact_recorded` or `approval_recorded` revision with `expected_epoch`. The server lists the workspace's candidates whose input binds the set, sorts them by identifier, freezes (identifier, envelope digest) pairs, computes the manifest digest (SHA-256 of the length-prefixed print, label `formula_impact_manifest_v1`, workspace, set, revision, epoch, count, pairs) journals `impact_started` (actor, manifest digest, attempt n = earlier starts of the revision + 1) and creates job `formula-impact:<first 24 hex of the manifest digest>:<n>` of kind `formula_impact`, registered in `jobs.Limits.Kinds` (`PerType` 2, `PerWorkspace` 1, `Batch` 1, cancellable through `job.cancel`), with one task per part of at most 250 subjects. Refused `limit_exceeded` when the parts exceed `jobs.Limits.Tasks` or the workspace's job limit, and `prerequisite_failed` without journal room for the whole impact (section 4.9).
- **Part.** For each subject: re-read the candidate; a changed digest marks the job `impact_stale`. Decode its input, replace the formula binding by the revision under impact (its compiled set under recorded limits, ignoring effective-from), rate with `rating.CompileWith`, compare the total with the recorded total; a changed subject is labelled `would_differ` (R13). States: `unchanged`, `changed`, `without_value` (the rule is held by a formula reason), `failed` (a limit or self-check error).
- **Finish.** When every part completed, the server prints the result (label `formula_impact_result_v1`, manifest digest, then each subject's identifier, digest, state, baseline, new, delta, currency), rechecks under the formula lock that the set's epoch and the revision's state are those at start, then records the impact in one journal command and in the module, and nothing else. Any part failing, a cancellation, a stale subject, a mixed currency or an absolute sum the approvals profile cannot hold records nothing and reports the reason on the job.
- Until step 9 binds rating to formulas, every manifest is empty and impacts are full over zero subjects, whose amount follows R24 (stated).

## 4.8 Approval and activation (D, steps 8 and 9)

- Stage `formula_activation` is added to the closed map in `modules/approvals` (types, `stages`, digest kinds unchanged: `rule`, `input`, `result`).
- `formula.request_approval` (requester holds `run_formula_impact`) creates `approvals.Subject{ID: "formula-" + first 32 hex of the subject digest, Stage: formula_activation, Target: "frev-" + first 40 hex of SHA-256 of the length-prefixed set identifier and revision number, Author: revision author, Digests: {rule: content digest, input: manifest digest, result: result digest}, Amount: R24, Currency}`. Executions are keyed per stage and target (`execute.go:73-78`), so each revision is executed at most once and revision 2 of a set is activated after revision 1 without any reset. A newer request for the same revision supersedes the older. Before creating it the server recomputes the manifest (`evidence_stale` on a different digest), applies `approval_reset` when needed (R19), and takes the subject digests from the confirmed policy's `Required` list (`requests.go:102`); a `formula_activation` policy that does not require exactly `rule`, `input` and `result` is refused at proposal.
- `formula.approve` and `formula.reject` call `approvals.Decide` (holder of `approve_formula_changes` and an active authority; human; not author or requester). When the request becomes approved, the server records the approval in the formula module and the journal.
- `formula.activate` (holder of `activate_formulas`, not the author) with `subject_digest`, `expected_epoch` and `effective_from`: under one server lock it checks the module state, recomputes the manifest (`evidence_stale` on a difference), checks that no approved pricing policy binds the set at another revision (R14), then calls `approvals.Execute` (re-checks digests, authority and consumption), then appends the journal record and applies `Activate`. If the append fails after execution, the server reports the execution `failed` (`external_error`), marks the formula journal failed (writes answer 503) and the approval is consumed (cost, stated).
- `formula.withdraw` follows R15 for the active revision and is held by `author_formulas` for any other.

## 4.9 Persistence, journal and capacity (D, step 6)

- `<data>/formula/journal.jsonl` through `appendjournal`; a `settings` record first and again on change; then one `command` record per successful write: `{actor, reason, op}` with the module `Op`; a draft carries the canonical print, not the tree. Impact records are a header plus parts of at most 250 differences. Encodings pinned in `formulajournal_format_test.go`; new members `omitzero`.
- Recorder before memory, refusals and identical repeats not recorded, a failed append fails the registry, corrupt or settings-less journals give `ErrConfig` (HYB-179 pattern).
- Maximum encoded size per record: settings 1 KiB; draft 8 KiB, measured on the canonical print (at most `formula_text_bytes`, escaped at most twice, plus identifiers); `impact_started` and `approval_reset` 2 KiB; check, request, approval, activate, withdraw 4 KiB (at most three approvers, the approvals policy bound at `modules/approvals/admin.go:55`); impact header 4 KiB; impact part 160 KiB (250 × 640 B). Measured sizes are recorded in step 6.
- **Room.** `formula.impact_start` is refused `prerequisite_failed` unless the free bytes before the reserve hold `4 KiB + ceil(subjects / 250) × 160 KiB`; ordinary records are refused when they would enter `formula_journal_reserve_mib`; withdrawals may use it. Start-up check: the reserve holds one withdrawal per set at the limits (`workspaces × sets × 4 KiB`).
- Memory: the journal is read whole at start; the module keeps the differences of the impact in force only, and replaced impacts keep counts and digests in the history, so memory holds at most `formula_sets × formula_revisions` impacts in force; at the defaults the current differences are bounded by `formula_journal_mib`.

## 4.10 Settings (D, step 6)

| Setting | Range | Default |
| --- | --- | --- |
| `formula_workspaces` | 1 to 4,096 | 1 |
| `formula_sets` (per workspace) | 1 to 100,000 | 50 |
| `formula_revisions` (per set) | 1 to 999,999 | 100 |
| `formula_variables` (scalar and row per set) | 1 to 1,000 | 20 |
| `formula_formulas` (per set) | 1 to 1,000 | 20 |
| `formula_nodes` (per formula) | 1 to 10,000 | 200 |
| `formula_depth` | 1 to 100 | 20 |
| `formula_digits` | 1 to 10,000 | 200 |
| `formula_rows` | 1 to 100,000 | 10,000 |
| `formula_work` (static work per formula, 4.3) | 1 to 100,000,000 | 2,000,000 |
| `formula_text_bytes` | 256 to 4,096 | 4,096 |
| `formula_history` (impacts per revision) | 1 to 1,000 | 5 |
| `formula_impact_subjects` | 1 to 100,000 | 10,000 |
| `formula_page` | 1 to 1,000 | 100 |
| `formula_journal_mib` | 1 to 1,024 (step 6b root decision, see review) | 256 |
| `formula_journal_reserve_mib` | 1 to 1,024 | 16 |

Registered with `AccessSetting`; 0 means the default. Registry profile: `formula-prelaunch` revision 1 (input 14.8, result 16.8, intermediate 80 digits, as `approvalseed.go:30`). Rating-bound evaluation uses the candidate's own profile; `CompileWith` refuses a formula whose quantum that profile cannot read.

## 4.11 Rating use (D, steps 5 and 9)

- `rating.Rule` gains `Formula *FormulaRef` with tag `json:",omitempty"`, `FormulaRef{Set, Target, Revision, Digest}`; type `formula`. `rating.CompileWith(profile, limits, policy, formulas []FormulaRevision)` with `FormulaRevision{Set, Revision, Digest, Epoch, Compiled *formula.Compiled}`; `Compile` refuses a `formula` rule. `modules/rating` imports `modules/formula` (the reverse never).
- Binding check at compile (`ErrInvalid`): R22 rules; the revision and digest given equal the rule's; the set has no scalar variable; its rows are a subset of `cost` (money, policy currency) and `quantity` (one unit); the target exists; output money in the policy currency with the policy's quantum and mode; the work bound with `Limits.Lines` (4.3).
- More lines than `formula_rows` refuses the capture (`limit_exceeded`); a line whose quantity unit differs from the set's `quantity` unit, or a pool with mixed units, holds the rule; a negative cost under a set with a `cost` row and a negative output hold the rule (the allocation refuses negative weights).
- Rating: the covered lines become rows; a line with an unknown value of a row the set declares holds the rule (`rule_held`, as today); a formula reason holds the rule with trace step `formula_held` and the reason; a value is distributed by the existing allocation (R22). New trace steps `formula` (set, revision, digest, value) and `formula_held`. `Result.Formulas` (`omitempty`) lists revisions used. The algorithm label stays `rating_v1`.
- Server: capture uses the policy's revision only while it is active and its usage period starts on or after its effective-from date (R14, R23), records set, revision, digest and epoch in `chargeInput` under new `omitempty` members, and uses schema `hb_charge_candidate_v8` only when a formula rule is present; `candidateSchema` tests for v8 before the v7 `CaptureAuthor` branch; v5 to v7 envelopes keep their bytes.
- Re-rating of stored candidates (`financialsubject.go:125-143`, `evidencerestrict.go:118`, `rateCandidateInput`) resolves the revision recorded in the candidate from the registry in any state, superseded and withdrawn included, after checking its content digest; it never uses the active revision. When the rebuilt input would bind a revision other than the recorded one, or the recorded revision is no longer active, the path answers `errCandidateConflict`, so an old candidate is not approvable.

## 4.12 Commands, rights and reads (D)

| Command | Right | Mutating | Trust hold |
| --- | --- | --- | --- |
| `formula.parse` (`text`) → canonical print, digest or syntax code and offset, findings | `author_formulas` | no | allow |
| `formula.draft` (`set`, `revision`, `text`) | `author_formulas` | yes | refuse |
| `formula.check` (`set`, `revision`) | `author_formulas` | yes | refuse |
| `formula.impact_start` (`set`, `revision`, `expected_epoch`) | `run_formula_impact` | yes | refuse |
| `formula.request_approval` (`set`, `revision`, `subject_digest`) | `run_formula_impact` | yes | refuse |
| `formula.approve` (`set`, `revision`, `subject_digest`) | `approve_formula_changes` + approvals authority | yes | refuse |
| `formula.reject` (`set`, `revision`, `subject_digest`, `reason` enum of approvals) | `approve_formula_changes` | yes | allow (ends a pending request) |
| `formula.activate` (`set`, `revision`, `subject_digest`, `expected_epoch`, `effective_from`) | `activate_formulas` | yes | refuse |
| `formula.withdraw` (`set`, `revision`, `reason` enum `mistake`, `replaced`, `refused`, `stopped`) | `author_formulas`; `activate_formulas` for the active revision | yes | allow (stops an effect) |
| `formula_policy.propose|confirm`, `formula_authority.propose|confirm|revoke` | as `financial_policy.*` and `financial_authority.*` | yes | as those |

Every mutating command has a rationale and step-up. Refusal codes are bare: `invalid_request`, `not_found`, `permission_denied`, `revision_conflict` (epoch), `prerequisite_failed`, `self_approval_denied`, `evidence_stale`, `limit_exceeded`, `unsupported_capability`. Reads (`x-reads`, `administer_installation`): `GET /api/v1/formulas` (paged), `GET /api/v1/formulas/{set}` (active revision, epoch, revisions paged), `GET /api/v1/formulas/{set}/revisions/{n}` (state, actors, digest, canonical print, findings, impact summary, approval request and state, `viewer_rights`, `viewer_may_approve`), `GET /api/v1/formulas/{set}/revisions/{n}/impact?after=&limit=` (differences paged, each labelled `would_differ`).

# 5. Tenant boundaries (D)

- Every set, revision, impact, job, approval request and journal record carries the session workspace; the client never supplies one. Commands run only in the boot workspace (R18); `formula_workspaces` bounds the module.
- A set of another workspace and a missing set answer the same `not_found` with identical bodies, for commands and reads; tests compare bytes.
- The manifest is derived from the session workspace's candidates only; each part re-reads candidates in that workspace and the job's workspace is rechecked by the worker.
- Approval subjects live in the workspace's approvals space; an authority of another workspace never covers.
- Formula content holds identifiers, codes and numbers only; differences name candidate identifiers, not customer names. Logs hold identifiers.

# 6. Public contract (D)

- New commands (14) in section 4.12 with trust-hold rows; four installation actions; the command and action count pins move by those numbers in the steps that add them.
- `modules/approvals` gains stage `formula_activation` (additive to a closed map).
- `rating.Rule.Formula` (set, target, revision, digest) and `rating.Result.Formulas` (`omitempty`); rule type `formula`; trace steps `formula` and `formula_held`; hold reason `formula_not_effective`; candidate schema `hb_charge_candidate_v8`; pricing policies bind a formula revision.
- Syntax grammar v1 (4.5) and the journal format (4.9) are pinned. Read members are additive.
- Unchanged: every existing rating result, candidate envelope, approvals subject and command.

# 7. Steps

Each step is one branch and one PR from `origin/main`, keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green (server suite alone with `-timeout 40m`), keeps files under 1,500 lines, and records its review in `docs/features/HYB-207/review.md`. Merge after review passes and blocking findings are re-reviewed.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Shared exact primitive in rating and formula | ~600 | financial | — |
| 2a | Conditionals, `condition` type, `formula_v2` print | ~900 | financial | 1 |
| 2b | Row scope, `sum`, `EvaluateRows`, `Limits.Rows`, work budget | ~1,000 | financial | 2a |
| 3 | Text syntax `Parse`/`Print` | ~900 | public contract, security | 2b |
| 4 | Registry v2: computed-impact record, subject v2, actors, approval record, recorded limits, `Op`/`Restore` (split 4a rules, 4b format) | ~1,200 | financial, DBA | 2b |
| 5 | Rating `formula` rule and `CompileWith` | ~900 | financial, public contract | 2b |
| 6 | Server settings, rights, workspace bound, formula journal; `parse`, `draft`, `check`, `withdraw` (not active); reads (split 6a, 6b) | ~1,300 | tenant, DBA, public contract, security | 3, 4 |
| 7 | Impact job with attempts, manifest, parts, result, impact reads, `impact_start` | ~1,100 | financial, tenant, DBA, security | 5, 6 |
| 8 | Approvals stage `formula_activation`; policy and authority commands; `request_approval`, `approve`, `reject` | ~900 | financial, tenant, public contract | 7 |
| 9 | Activation with effective-from and the pricing-policy re-approval check, withdrawal of the active revision; pricing policy binding by revision, capture, re-rating by recorded revision; candidate v8 (split 9a, 9b) | ~1,300 | financial, tenant, public contract, DBA | 8 |
| 10 | Independent QA and DBA verification; RATE01, SEC01, COM07, AUD-AR-07 formula half | ~500 of records | QA, DBA (read-only, separate from author) | 9 |

No step needs the `ui-designer` role (R20).

## 7.1 Step 1. Shared exact primitive (~600; financial review)

**Allowed files.** `modules/rating/{fraction.go (deleted), compile.go, rate.go, compile_test.go, property_test.go, helpers_test.go}`, new `modules/rating/{legacy_rounding_test.go, result_pin_test.go}`; `modules/formula/{fraction.go (deleted), compile.go, evaluate.go, read.go, registry.go as needed, property_test.go (including the source scan at `:704-729`), helpers_test.go}`, new `modules/formula/{legacy_rounding_test.go, result_pin_test.go}`; `docs/features/HYB-207/review.md`. `packages/primitives/exact` is not changed. No server file changes.

**Order inside the PR.** Commit A adds the pin tests on the unchanged code and records their digests. Commit B switches the modules. The PR shows the pins unchanged between A and B.

**Mapping.**

| Old (rating and formula) | New |
| --- | --- |
| `fraction`, `whole(n)` | `exact.Fraction`, `exact.Whole(n)` |
| `of(d)` | `exact.Of(d)`; `!ok` → rating `ErrSelfCheck`, formula `ErrInvalid` (unreachable: decimals come from the profile's parser; no test produces it, stated) |
| `lowest(units, power(scale))` (`formula/evaluate.go:163`) | `exact.Units(units, scale)` |
| `plus`, `minus`, `times`, `sign`, `less`, `text`, `digits` | `Plus`, `Minus`, `Times`, `Sign`, `Less`, `Text`, `Digits` |
| `over(x)` | `Over(x)`; `!ok` → the same internal errors (rating divisors are positive; formula checks zero first and keeps `division_by_zero`) |
| `f.quanta(scale, mode)` | `Quanta(scale, mode)`; `!ok` → the same internal errors |
| `round(left × rate.num, rate.den, mode)` (`rating/rate.go:253`) | `exact.Units(left, 0)` `.Times(rate)` `.Quanta(0, mode)` |
| `modes` maps | `exact.ValidMode` |

The formula quantum table (`quanta` map) and rating's `validQuantum` stay in their modules. Helpers `power`, `bigOne` and the like remain only where still used. The local variable `exact` in `formula/evaluate.go:150-156` shadows the package and is renamed (for example `value`).

**Tests.**
- `result_pin_test.go` (rating): JSON of `Result` and SHA-256 over a fixed table: each of the seven types; included quantity; graduated with denominators 1, 1,000, 1,000,000; percentage and fixed discounts and one larger than what is left; minimum and maximum; negative costs passed at cost; each of the six modes with ties above and below zero; quanta 1 and 0.0001; a held rule. One pinned digest per case.
- `result_pin_test.go` (formula): results (value and exact text) and content digests for every node kind, the six modes, a referenced amount and share, each reason.
- `legacy_rounding_test.go` (both): a test-only copy of the removed fraction operations and `round` from base `0235684c`, compared with the new path over 50,000 seeded cases each: unreduced numerator and positive denominator, zero numerators, scale 0 to 8, six modes, negatives; composed chains of `plus`, `minus`, `times` and `over` (including division by an unreduced `per` of 1,000 and 1,000,000 and by `1 − margin`) followed by rounding, compared value and text; and for rating, the discount size `round(left × num, den)` against the new expression with unreduced rates.
- Source scans: rating's banned pattern (`modules/rating/compile_test.go:336`) and formula's word list (`modules/formula/property_test.go:720`) gain `QuoRem`, so no module rounds on its own; formula's file count changes from seven to six (`property_test.go:726`).
- Rewritten: `modules/rating/compile_test.go:240-275` and `modules/formula/property_test.go:30-60`, which read private fraction fields, test through the public module API against the decimal primitive; the arithmetic properties of the primitive stay in `packages/primitives/exact/exact_test.go`.
- Server pins unchanged without edits: `apps/api/server/candidateauthor_test.go:40`, `apps/api/server/candidatecapture_http_test.go:169`.
- Mutation run on the changed call sites with the existing script pattern (`HB-206/verification.md:37-43`); results kept outside the repository and summarised (counts, survivors with reasons) in `review.md`.

**Acceptance.** No `fraction.go` in either module; no `QuoRem` in either module's non-test sources; every pin equal before and after; `go test -race -count=1 ./...` green; server suite green. After merge, comment on HYB-209 that the move is done.

## 7.2 Steps 2a and 2b. Language (financial review)

- 2a acceptance: whole-volume example of 4.2 at 999, 1,000 and 1,001 with values worked out by hand; every new finding alone and with others in order; lazy branches (a division by zero in the branch not taken gives a value; in the branch taken, the reason); a reason in the condition; references in an untaken branch still computed and their limit errors returned; v1 content digests unchanged (pins of step 1); v2 digest built by hand. Properties: the HB-206 generator extended with `if` and comparisons against a `math/big.Rat` reference, 30,000 seeded cases.
- 2b acceptance: sums over 0, 1 and `Rows` rows and one beyond; an unknown row value, distinguished from a sum over zero rows (zero); work exactly at `Work`, one above (`too_much_work`), a reached formula's work counted, and the recorded work and limits; `row_outside_sum`, `nested_sum`, `reference_in_sum`; digits after each addition; sum of money of one currency; the whole-volume example over rows; properties against the reference with random rows.

## 7.3 Step 3. Syntax (public contract and security review)

Acceptance: a literal grammar table, every error code with its offset, text at and beyond `formula_text_bytes`, nodes and depth at and beyond limits during parsing, a byte outside the set, keywords as names; a canonical print over `formula_text_bytes` refused; depth checked before each descent (a text of 100,000 nested calls refused without deep recursion); a 65-byte number token refused before `decimal.Parse`; round-trip properties over 20,000 generated sets (print, parse, print equal; digests equal); fuzzing `Parse` with the seed corpus committed and the run time and corpus size recorded in `review.md`.

## 7.4 Step 4. Registry v2 (financial and DBA review)

Acceptance: every refusal of 4.6 with its error kind and order; approvers equal to author or requester refused; `ResetApproval` from each state and its history entry; effective-from recorded by `Activate`; actors in views; recorded limits used after the registry's limits change; subject v2 changes with each field; `Op` encoding pinned and `Restore` equal to live state over 4,000 seeded histories; a v1 approval subject never matches v2.

## 7.5 Step 5. Rating formula rule (financial and public contract review)

Acceptance: `Compile` refuses `formula`; every binding refusal of 4.11; a pool priced by the whole-volume set at the three volumes with distribution by quantity and by cost; zero weight held; negative cost and negative output held; a line of another unit and a pool of mixed units held; a binding above the recorded work refused; revision or digest mismatch refused; a formula reason held with `formula_held`; unknown row value held; RATE01 at module level (same input and revision, same result bytes); existing pins unchanged; JSON of a rule without `Formula` unchanged.

## 7.6 Step 6. Server foundation (tenant, DBA, public contract and security review)

Acceptance: settings at bounds, out of range and 0; four actions and seed grants; `sample-admin-3` and non-grantees refused; another workspace byte-identical `not_found`; journal: restart with every record kind, over-maximum record refused before append, reserve admits a withdrawal and refuses a draft, truncated last record, settings change recorded; measured record sizes recorded; memory holds only the differences in force; a draft whose canonical print is too long refused; `-race` on concurrent drafts. Formula rules are accepted only in pricing policies of the boot workspace.

## 7.7 Step 7. Impact (financial, tenant, DBA and security review)

Acceptance: manifest digest built by hand; empty manifest gives a full impact of zero subjects; a part failure, a cancellation, a stale subject, a mixed currency and the room check each record nothing; after a failed or cancelled attempt a second attempt with the same manifest gets attempt 2 and runs; parts beyond `jobs.Limits.Tasks` and a second job in the workspace refused `limit_exceeded`; an activation or withdrawal between start and finish records nothing; a restart during a job (jobs lease expiry) records nothing and a new start works; parts of 250 at 249, 250, 251 subjects; result digest by hand; another workspace's candidates never enter.

## 7.8 Step 8. Approval (financial, tenant and public contract review)

Acceptance: no policy refuses; a `formula_activation` policy without `rule`, `input` or `result` refused; the stage-parameterised policy commands (`financialpolicystage.go:21-31`) gain only the new stage; a request by someone other than the impact requester refused; a changed manifest at request refused `evidence_stale`; a zero-subject impact needs the top-limit authority (R24); author, requester, AI and system actors refused; authority below the amount refused; currency mismatch refused; a newer impact supersedes the pending request; a changed digest after approval refused (SEC01 at server level: tampered subject digest, permission and hash); approval recorded with actors; after a restart an `approval_recorded` revision takes a new request through a journaled `approval_reset` (R19).

## 7.9 Step 9. Activation and rating use (financial, tenant, public contract and DBA review)

Allowed files include `apps/api/server/financialsubject.go`, `apps/api/server/evidencerestrict.go`, `apps/api/server/approvalproducer.go` (`rateCandidateInput`, `candidateSchema`), the capture-input builders (`candidatecapture.go`, `candidatepricing.go` and the `prepareEvidenceInputLocked` path), the pricing-policy commands and their tests.

The check, `approvals.Execute`, the journal append and `Activate` run under one server lock. Acceptance: activation consumes once and a second activation of the same revision is refused; revision 2 of the same set is activated after revision 1 without a restart; activation by the author refused; stale epoch refused; a changed manifest refused `evidence_stale`; activation refused while an approved pricing policy binds another revision, and accepted after it is revoked and re-approved for the new revision; append failure after execution reports `failed` and stops writes; withdrawal of the active revision refuses later captures (`formula_unavailable`); a usage period before effective-from holds (`formula_not_effective`); capture records set, revision, digest and epoch; pricing policy proposal and approval refused for a revision not `approval_recorded` or `active`; a candidate captured under revision 1 keeps its result after revision 2 is activated, is labelled `would_differ` by revision 2's impact, and its evidence re-rating uses revision 1 and answers `errCandidateConflict` once revision 1 is no longer active; a v8 candidate is not mistaken for v7; a charge approval bound to the old candidate does not cover a recapture (`subject_changed`), the formula half of AUD-AR-07; v5 to v7 envelopes byte-identical.

## 7.10 Step 10. Independent verification (QA and DBA, read-only)

QA plans and runs the acceptance criteria of section 1 through commands, and RATE01, SEC01, COM07 (120 against 125 through a formula with `mul` and `gross_up`; a margin of 100% refused before activation) and the formula half of AUD-AR-07 at system level. A DBA reviews the journal format, capacity arithmetic, replay and exact-money invariants. Both reviewers are separate from the author; findings go to a correction step if needed.

# 8. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| Step 1 touches the amount path | A changed amount or trace byte | Pins before the switch, legacy differential tests, server pins untouched |
| Re-approval of every bound pricing policy before activation (R14) | Captures stop between revocation and activation | Stated cost; fails toward not billing; owner question Q4 |
| Authority limits measure past differences (R24) | A small impact understates future billing | Top-limit authority for empty impacts; owner question Q9 |
| Approvals are not persisted (U2) | A restart before activation needs a new approval | Stated cost (R19) |
| 4,096-byte text | Large sets cannot be written | Stated (R17); upload path deferred |
| Baseline is the recorded result | Policies without captures show no difference | Stated (R10, A1) |
| Impact journal records are large | Journal fills | Room check before start; reserve for withdrawals |
| Lazy `if` hides reasons in branches not taken | A broken branch stays unnoticed until taken | Intended (R4); the check still types both branches |
| Installation actions are granted only by the sample seed | Not operable outside sample installations | Residual as for contracts (`HYB-179/design.md` 5.1 N7) |

# 9. Residuals and what needs the owner

**Residuals (not done by HYB-207).** Screens B04, B06, B07, B08 and O03 for formulas (R20); retroactive repricing of `would_differ` captures (owner decision, R13); a sample preview; an infix syntax and larger texts; a parameter store; scopes beyond the pool; persistence of approvals (HB-221); per-workspace rights; the HB-206 limits at their upper bounds in time and memory; operating systems other than macOS.

**Owner questions.**

| No. | Question | Default in force |
| --- | --- | --- |
| Q1 | Accept the operator, variable and scope set at launch (D-03, HB-17 open decision) | R1 to R3 |
| Q2 | When, if ever, may a code extension be activated (HB-17 open decision) | Never (R7) |
| Q3 | Final separation of duties: number of approvers, authorities and limits per currency, whether activation must be a third person, and whether withdrawing the active revision may stay single-person | R8 (one approver besides author and requester; activator not the author); R15 (single-person withdrawal with a reason) |
| Q4 | Must every approved pricing policy binding a set be re-approved before a new formula revision is activated | Yes (R14, revised in round 1) |
| Q5 | Is the recorded result the right impact baseline, and should uncaptured policies be simulated | Yes; no (R10) |
| Q6 | May a formula change reprice past usage (AR-07 adjustments for `would_differ` captures) | No; prospective only (R13, revised in round 1) |
| Q7 | Multi-currency formula sets | Refused at approval (R12) |
| Q8 | Screens for formulas and who verifies them | Follow-up ticket (R20) |
| Q9 | How authority limits for formula activation are measured, since past differences do not bound future amounts | Sum of absolute differences; top limit for an empty or zero impact (R24) |
| Q10 | May an activation take effect before the activation date | No; effective-from today or later (R23) |

# 10. Verification of this document

Run on 2026-12-03 in `/private/tmp/hyb207` on macOS (MacBook Pro), for the first version and again for the round 1 revision with the same results:

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (script over the front matter) |
| Local Markdown links and backtick paths under `docs/`, `modules/`, `apps/`, `packages/` exist | PASS, except `docs/features/HYB-207/review.md`, which steps create |
| Balanced code fences | PASS |
| `git diff --cached --check` on the staged document | PASS |
| `python3 -m unittest discover -s tests/docs_format -v` | FAIL, not from this document: seven files under `docs/features/HYB-341/` on main carry `active`, `implemented` or `verified`; this document is not listed |

Cited line numbers were read at main `0235684c`. Source inspection only; no product test ran for this document.

# 11. Design review

Round 1 (2026-12-03, independent read-only reviewer, revision `2b708988`): FAIL for the document; step 1 may start. Blocking findings and their resolution:

| Finding | Resolution | Section |
| --- | --- | --- |
| B1 approvals consume per stage and target; a per-set target blocks revision 2 | Target per set and revision; test of revision 2 after revision 1 | R8, 4.8, 7.9 |
| B2 evidence paths re-rate stored candidates and would use the active revision | Recorded revision resolved in any state with digest check; conflict when it is no longer active; files and `candidateSchema` order in step 9 | R14, 4.11, 7.9 |
| B3 no new approval after a restart; requester undefined | Journaled `approval_reset`; requester is the impact starter and only they request approval | R19, 4.6, 4.8, 7.4, 7.8 |
| B4 no work budget | `Limits.Work` and `formula_work`, checked at check and bind time, recorded; activation refused without it | R21, 4.3, 4.10, 4.11, 7.2 |
| B5 job identifiers cannot be retried; no task or kind limits | Attempt number in the identifier; `limit_exceeded`; kind registered | R11, 4.7, 7.7 |
| B6 manifest and state not rechecked | Manifest recomputed at request and activation; epoch and state rechecked at finish under the lock | R9, 4.7, 4.8 |
| B7 canonical print may exceed the text limit | Print length refused; draft record sized on the print | R17, 4.5, 4.9 |

Root decisions changed in round 1: R13 (prospective only, `would_differ`), R14 (pinned revision and re-approval of bound pricing policies), new R23 (effective-from), new R24 (approval amount), R15 listed under Q3. Step conditions from the review are written into steps 1 to 9. A bounded re-review of these corrections is required before step 2 starts; step 1 may proceed.

## 11.2 Round 2

The bounded re-review of 82fd542b returned PASS WITH CONDITIONS: B1-B7 resolved, step 1 cleared as written, no blockers. Root decisions taken on its conditions (2026-12-03, changeable, owner questions Q6, Q9 and Q10 updated by reference):

- **R25, no write-off at a revision change (condition C1).** A revision that is superseded by an activation, not withdrawn, keeps rating usage whose period starts before its successor's effective-from; a candidate captured under it for such usage keeps resolving that revision and stays approvable, and its pricing-policy pin stays valid for that usage. Only a withdrawn revision stops billing. The activation impact lists candidates not yet charge-approved whose usage starts before the effective-from, and step 9 tests both paths. This follows the HYB-201 decision that retention or a change never writes off unbilled usage without an owner decision.
- **R24 revised (condition C2).** See the table: the amount is fixed at request time as the highest active authority limit for every formula activation and recorded with the request, not in the impact subject digest; the absolute difference is informational.
- **Residual (condition C3).** At maximum settings the formula journal is read whole at start; step 6 records the startup read time at the maximum or caps `formula_journal_mib`.
