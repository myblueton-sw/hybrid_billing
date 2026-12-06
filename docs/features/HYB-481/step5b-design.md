---
type: Design
title: HYB-481 step 5b, console screens from the input review to the approval request
description: Inventories the console screens for the first-goal path after customer setup, designs the counted input review prepare and confirm screens built in part 5b-1, and specifies the pricing, capture, candidate and approval-request screens and the full D4 refusal-to-next-action table for the later parts.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, HYB-205, console, input-review, pricing, capture, approval]
sources:
  - resource: design.md
  - resource: step3-design.md
  - resource: step5a-design.md
  - resource: review.md
  - resource: ../HYB-205/review.md
---

# 1. Inventory

Read on main `267ee2e1`. "Command in console" means the command ID is in `CommandId` (`apps/console/src/service/admin.ts`) and a screen sends it.

| Path step | Server | Console before 5b | Verdict |
| --- | --- | --- | --- |
| FOCUS upload, normalize, counted run | merged (steps 1 and 2) | S03 imports, S04 normalized runs with the counted view (`normalized-runs/Counted.tsx`) | complete |
| Customer setup | merged (step 2a) | O01 `customer-setup` (step 2b) | complete |
| `input.prepare` | merged (step 3) | absent: not in `CommandId`, no form | **missing** |
| `input.inspect`, `input.confirm_publish`, `input.reject` | merged | S06 with an object ID (`sources/pages/input-review`), synthetic only: `reviewOf` refuses `mode: entered`, so a counted review reads as "could not be read" | **broken for counted reviews** |
| `pricing_template.prepare/propose/approve/inspect` | merged | absent | missing |
| `pricing_policy.prepare/propose/approve/inspect` | merged | absent (B-pricing screens are planning previews over sample models, not these commands) | missing |
| `charge_binding.prepare/propose/approve/inspect`, `charge_link.record` | merged | absent | missing |
| `GET /pricing-policies`, `/pricing-templates`, `/charge-bindings` | merged | absent | missing |
| `pricing_policy.capture` | merged (step 5a for FOCUS) | absent | missing |
| `GET /charge-candidates/{id}` (lines, totals, v10 period and binding, `claimable`) | merged | absent | missing |
| `financial_charge.request` | merged | absent | missing |
| `financial_charge.review/prepare/approve/reject` | merged | I01 approval inbox (`issuance/pages/approval-inbox`, `decision-api.ts`) | complete |
| Pre-issuance invoice preview | merged | I01 drafts (`approval-inbox/drafts`) | complete, outside this step |

No read lists input reviews; a review is reached by its ID. No read exposes the kinds of a mapping target's fields; the counted run's `sums` keys are its cost columns.

# 2. Split

The missing screens are well over 1,500 changed lines. Step 5b is split by path order; each part is one branch and one PR.

| Part | Scope | State |
| --- | --- | --- |
| **5b-1** | Prepare an input review from the counted run (S04); read, confirm and reject a counted review (S06) | built here |
| 5b-2 | Pricing template, pricing policy and charge binding: prepare, inspect, propose, approve; FOCUS binding; link record | designed (section 5) |
| 5b-3 | Capture, candidate view, `financial_charge.request` and the hand-off to I01 | designed (section 5); D4 for capture needs a server change (section 7) |

# 3. Path walk-through

1. **S04 Normalized runs, Counted tab.** The operator chooses provider, scope and period. Under the counted run, the new section "Input review for this run" offers Prepare input review while the run is counted and usable.
2. **Prepare panel** (shared `CommandPanel`): provider document ID, document revision, cost column, currency, document total and reason; then the check step shows the review ID and run, and Send. The result names the review, states match or blocked, and links to S06 for that review.
3. **S06 Input review** (`#/reconciliation/<review>`), opened by a second person. Title "Input review" with the tag "Entered provider total". Confirm and publish or Reject input, with a reason and a read-back dialog. After confirmation the page says the next step is pricing.
4. **5b-2 Pricing** (B-pricing area): template, policy, binding, each prepared, inspected and proposed by one person and approved by another; then the link records the counted run for the period.
5. **5b-3 Capture** from the policy with the binding and the eligible input review; the candidate view; Request financial approval; a link to I01 where the approver acts.

# 4. Part 5b-1: what is new or changed

- `service/admin.ts`: `input.prepare` joins `CommandId`.
- `normalized-runs/InputPrepare.tsx` (new), `prepare-model.ts` (new), `prepare-copy.ts` (new); `Counted.tsx` mounts the section between the counted run and the pending replacement.
- `shared/preservation/CommandPanel.tsx`: an optional `check(name, value)` prop adds a client field rule, and `FieldSpec` gains optional `width: "short"` (about 8rem, LTR) and `format: "amount"` (LTR, `inputMode="decimal"`, mono, end-aligned tabular figures, no wrap, about 16rem). Screens that set none of them render and behave as before; no fixed screen design changes.
- `input-review/model.ts`: `reviewOf` accepts `mode` `entered` as well as `synthetic`, with every other rule unchanged; `entered(review)` is new.
- `input-review/Screen.tsx` and `copy.ts`: entered reviews use the entered copy below. Until a review is read, the heading reads "Input review" without a tag, for synthetic reviews too (previously "Synthetic input review" with the sample tag before the read). The synthetic copy after the read is unchanged.

## Fields and copy

Korean and Arabic are AI drafts pending native review.

| Item ID | Label EN / KO / AR | Rule and help (EN) |
| --- | --- | --- |
| `S04:input-review:field:document` | Provider document ID / 공급사 문서 ID / معرّف مستند المزوّد | ID grammar. The invoice or statement number as printed. |
| `S04:input-review:field:document-revision` | Document revision / 문서 리비전 / نسخة المستند | 1 to 999999. Next number for a corrected document; a revision is reviewed once. |
| `S04:input-review:field:field` | Cost column compared / 비교할 비용 열 / عمود التكلفة المقارَن | Options: the run's `sums` columns. `billed_cost` (FOCUS) or `billed` is preselected. |
| `S04:input-review:field:currency` | Currency / 통화 / العملة | Options: currencies in the run's sums; preselected when only one. |
| `S04:input-review:field:total` | Document total / 문서 합계 / إجمالي المستند | Exact decimal string (`-?digits[.digits]`), no separators; sent as typed, never parsed to a number or rounded. |
| `S04:input-review:field:reason` | Shared rationale field | Recorded with the review. |
| `S04:input-review:fact:review-id` | Review ID / 확인 대상 ID / معرّف المراجعة | `review-<UTC yyyymmddhhmmss>-<4 base36>`, new for every opening of the panel. |
| `S04:input-review:action:prepare` | Prepare input review / 입력 데이터 확인 준비 / إعداد مراجعة الإدخال | |
| `S06:input:title` (entered) | Input review / 입력 데이터 확인 / مراجعة بيانات الإدخال | Tag: Entered provider total. |
| `S06:input:status` (entered) | Current input eligibility / 현재 입력 적격성 / أهلية الإدخال الحالية | |

Amounts are shown as the server's strings inside LTR `bdi`; the console does no arithmetic on them.

## States

| State | Shown |
| --- | --- |
| No subject chosen | The existing "Choose a provider, scope and period" sentence. |
| Counted run not usable or absent | "An input review needs a counted run that can be used. Resolve the state above first." No button. |
| Reading the run's columns | Shared loading line; failure with Try again; a denied read uses the shared `Denied`. |
| No cost column with a sum | "This run has no cost column with a sum, so it cannot be compared." |
| Prepared, match | Status: prepared; "Send this review link or review ID to a second person who holds Confirm input data."; review ID, document, total; "Review link for the confirmer" to S06. |
| Prepared, blocked | Alert: totals differ; check the document; a mistyped total needs the next document revision (step 3 residual R2). |
| Receipt not about this review | Alert: open Reconciliation to check before trying again. |
| S06 entered, confirmed | The success notice says "Next: pricing setup for this contract." and the review is read again at once, so the new eligibility shows without Read current status. |
| S06 entered, no confirm permission | "You cannot confirm this review. Ask a second person who holds Confirm input data to open this link." |
| S06 entered, blocked | The blocked sentence above. |

# 5. Later parts

## 5b-2 Pricing template, policy and binding

- **Placement.** One "Billing setup for a contract" view in the B-pricing area with three numbered sections (template, policy, charge binding) and a fourth for the link, each with its list (`GET /pricing-templates`, `/pricing-policies`, `/charge-bindings`, paged with `after` and `limit`, O01 paging wording) and its panel.
- **Prepare, inspect, propose, approve.** `*.prepare` returns the preparation digest and the contract, billing and target fingerprints; `*.propose` sends them back; `*.approve` sends the digest and is refused for the proposer (`self_approval_denied`). `*.inspect` is cost-protected (`view_cost` on the pricing evidence field); without it the panel shows that the person cannot view terms, not an empty policy.
- **FOCUS binding.** For source version `focus-1.2-export` the field choices come from the FOCUS target: class `charge_category` with the class map, sku `sku_price_id`, service `service_name`, quantity `pricing_quantity`, currency `billing_currency`. The quantity help says: "`pricing_quantity` is the safe quantity column. `consumed_quantity` is refused when a credit row carries positive units." No read exposes target field kinds, so the choices are the documented target columns and the server check (`fields(b)`) is authoritative.
- **Link.** `charge_link.record` with the counted run and the billing period.

## 5b-3 Capture, candidate and approval request

- **Capture** (`pricing_policy.capture`): policy, policy digest, binding, input review, input digest and scope revision, from the inspected records; target is a new candidate ID.
- **Candidate view** (`GET /charge-candidates/{id}`): lines with class, SKU, quantity and amount strings; totals per currency; the v10 billing period `[from, to)` and binding (ID, version, digest, run); the claim projection rows (`usage:` and `rule:` rows, `credit` and `unmapped` flags). Without `view_cost` the read is refused and the view says so; amounts are never replaced by zero.
- **Request** (`financial_charge.request`): candidate and digest, reason. The receipt links to I01 (`#/approval-inbox`), where a second person with approval authority prepares and decides.

# 6. Refusal to next action (D4)

The console maps the server `code` (and, for `invalid_request`, its `fields`) to a sentence that names the next action. Network failures, `rate_limited`, `unauthenticated`, `csrf_refused` and reauthentication use the shared sentences of `CommandPanel`.

## Built in 5b-1

| Command | Code | Next action shown |
| --- | --- | --- |
| `input.prepare` | `invalid_request` with `document`, `document_revision`, `currency`, `field` or `total` | On that field: its rule and what to enter or choose. |
| | `invalid_request` without a field | Column is not the billed cost column, total has more digits than the run's amounts allow, or a row is in another currency: check column, currency and total. |
| | `evidence_stale` | Run no longer usable and counted, document revision already in another review, or review ID taken: close (the panel is closed), read the counted run again, reopen with a new ID or use the next document revision. |
| | `prerequisite_failed` | Reconciliation store at its limit: ask the installation operator. |
| | `permission_denied` | Needs Run reconciliation in this workspace as a person: ask an installation administrator. |
| | `dependency_unavailable` | Nothing prepared; try again in a moment. |
| | `revision_conflict` | Go back and send again; the current revision is read first. |
| | `unsupported_capability` | Server does not offer input reviews: ask the operator. |
| `input.confirm_publish` (entered review) | `permission_denied` | The preparer cannot confirm, and confirming needs Confirm input data: ask a second person who holds it. |
| `input.confirm_publish`, `input.reject` | `evidence_stale`, `revision_conflict` | Existing S06 sentence: read current status and review the new evidence. |

## For 5b-2 and 5b-3

| Command | Code or reason | Next action |
| --- | --- | --- |
| `*.propose` | `invalid_request` with a field; `inclusion_overlap` | Field rule; two inclusions overlap: narrow one. |
| `*.propose` | `evidence_stale` | Contract, billing profile or target changed since prepare: prepare again. |
| `*.approve` | `self_approval_denied` | Ask a second person. |
| `charge_binding.propose` | `invalid_request` | A field name other than class, quantity, sku, service, group, or no class field: fix the mapping. |
| `charge_link.record` | `evidence_stale`, `prerequisite_failed` | Run not counted or binding not in force for the period: check S04 and the binding window. |
| `pricing_policy.capture` | `permission_denied` | Policy or binding missing, foreign or of the wrong kind, or no Use pricing policy permission. |
| | `evidence_stale` | Binding scope differs from the policy, or the input review changed: inspect again. |
| | `revision_conflict` | A live candidate exists for the contract and period (R23): open it, or retire it first. |
| | `invalid_request` | A binding field unknown or of the wrong kind on the target, a policy profile too narrow for the amounts, or a FOCUS row whose units disagree in sign with its cost: fix the binding (use `pricing_quantity`) or the policy profile. |
| | `prerequisite_failed` reasons `link_missing` | Record the link for this run and period. |
| | `binding_not_in_force` | Approve a binding whose window covers the period. |
| | `billing_period`, `quarterly_cycle` | Capture exactly one billing period of the contract's cycle. |
| | `several_runs` | Two counted runs in the link window: keep one (S04 run replacement). |
| | `sellable_missing` | The binding names an outcome field: add sellable outcomes to the policy. |
| | `fx_currency_quanta` | Policy quantum differs from the currency quantum: revise the policy. |
| | `template_revoked` | Approve a new template and policy version. |
| | `binding_fields` | Binding fields do not fit the capture: revise the binding. |
| | `fx_with_v10`, `formula_with_v10` | Remove FX or formulas from this versioned capture. |
| | `credit_without_usage` | A credit needs a usage field in the binding (for FOCUS, `sku_price_id`). |
| | `flat_without_lines` | A flat rule meets the period without lines: narrow its window or add lines. |
| | rating `no_rule`, `class_not_eligible`, `price_not_effective`, `alias_not_effective`, `cost_not_known`, `quantity_not_known`, `rule_held` | Add a rule for the class, fix the class map, extend the price or alias window, or correct the source row. |
| `financial_charge.request` | `evidence_stale` | Candidate changed, request exists with other values, or approval policy changed: open the candidate again. |
| | `prerequisite_failed` | No confirmed charge approval policy with one approver, or the approval store is full: ask an administrator. |

# 7. Missing server piece (D4)

`pricing_policy.capture` refusals carry their reasons only in the handler and the log (`billing_capture_refused`). The command layer sends `prerequisite_failed` without fields (`modules/commands/execute.go`, `finish`: only `invalid_request` keeps declared field names). So the reason rows for capture in section 6 cannot reach a screen today. D4 (`../HYB-205/review.md`, conditions table) needs one of:

- a `pricing_policy.capture` dry-run (prepare) that returns `reasons`, or
- `prerequisite_failed` bodies for capture that carry the reason codes.

This is an `apps/api` change and a public-contract change, so it is outside 5b and needs its own ticketed step with a public-contract review before 5b-3. Until then 5b-3 can show only the code-level row.

# 8. References

| Source | Observed | Adopted | Rejected |
| --- | --- | --- | --- |
| [GOV.UK Design System, check answers](https://design-system.service.gov.uk/patterns/check-answers/) | One check page before confirmation; state that nothing is done until confirmed; name the button after the action; let users go back and change. | The shared `CommandPanel` check step with Back; the action name on the send button. | A separate page; the panel stays inline beside the counted run. |
| [Dynamics 365, invoice totals matching](https://learn.microsoft.com/en-us/dynamics365/finance/accounts-payable/accounts-payable-invoice-matching) | Invoice totals compared with expected totals; a discrepancy shows a failed match status; the invoice is saved until the discrepancy is resolved or a correction arrives. | Matched or blocked is shown with the review; a blocked review stays recorded and a corrected document takes the next revision. | Tolerances: the server compares exactly. |
| [Stripe invoice approvals](https://docs.stripe.com/invoicing/invoice-approvals) | Not retrieved (404). | Nothing is claimed from it. | |

# 9. Tests

- `normalized-runs/prepare.test.ts`: cost column and currency preselection; review ID grammar and uniqueness; exact decimal and revision rules (no separators, exponents or Arabic-Indic digits); every `input.prepare` code to its next action in EN, KO and AR; field placement for each form field and none for `run` or other codes; receipt acceptance only for this review with a known state and verdict; the S06 link.
- `normalized-runs/prepare.test.ts` also pins the bulleted checks for `entry` and `stale` and the hand-off wording.
- `input-review/model.test.ts`: only confirming an entered review leads to the pricing next step; an entered review is read and gated like a synthetic one and keeps an 18-digit total exactly; unknown modes are refused; the entered copy exists in every locale.
- A static render test of `InputPrepare` was dropped: the shared panel imports SVG assets that the test runner does not load.

# 10. Review and residuals

- **Needs:** ui-designer review of the S04 section and the S06 entered variant; technical-writing review of the new terms (Input review, Entered provider total, Cost column compared); owner screen acceptance. None is claimed.
- **Not verified:** rendering in a browser at desktop and mobile widths in EN, KO and AR; the step 3 server end to end from the screen.
- **Open technical-writing item:** Korean "확인 대상 ID" (review ID) next to the screen title "입력 데이터 확인" reads as two different objects; one Korean term for the review and its ID must be chosen in the product glossary.
- **Residuals:** parts 5b-2 and 5b-3; the D4 server piece (section 7); no list read for input reviews; no read of target field kinds.

# 11. Verification

Run on macOS (`macbook_pro`) in `apps/console` on `feat/HYB-481-step5b`, rebased onto `453fbb0c`:

- `npm run typecheck`: passes.
- `npm test` (after the ui-designer corrections, on `453fbb0c`): 1,960 tests, 1,955 pass, 0 fail, 5 skipped (existing skips).
- `npm run build`: passes.
- `tests/docs_format`: this document passes; the check fails only on existing HYB-341 documents, as on main.

# 12. ui-designer review outcome

The ui-designer review of `0ed93cf3` returned **CHANGES REQUIRED**. All findings are fixed in the amended commit, rebased onto `453fbb0c`.

| Finding | Severity | Fix |
| --- | --- | --- |
| No next step after confirm; only the receipt notice | blocking | The review is read again once the receipt is accepted; for entered reviews the success notice carries "Next: pricing setup for this contract." (`confirmsEntered`). |
| Prepare form sizing and number format | blocking | `FieldSpec.width: "short"` for document revision and currency (LTR); `format: "amount"` for the total. |
| Preparer hand-off | blocking | The match text ends with the send-to-a-second-person sentence; the link reads "Review link for the confirmer"; the review ID stays in the receipt. |
| Preparer without confirm permission | blocking | Entered variant `noPermissionEntered` in EN, KO and AR. |
| `nextPricing` promised capture before 5b-3 exists | P3 | "Next: pricing setup for this contract." |
| `entry` and `stale` refusals were long sentences | P3 | A short lead and three bulleted checks each. |
| Korean review ID term | P3 | Recorded as an open technical-writing item (section 10). |

Not covered by tests: the `width` and `format` rendering of the shared panel (its render pulls SVG assets the runner cannot load) and the automatic re-read, which lives in the screen component; both need the rendered check.

## Re-review outcome

- **Scope:** bounded ui-designer re-review of commit 69ddcc16.
- **Outcome:** PASS.
  - All four blocking findings are fixed.
  - The non-blocking findings are fixed, except the Korean review ID term, which stays open for technical writing.
- **Root follow-up:** the evidence column hides its own "Next: pricing" line while the receipt notice shows that line, so it no longer appears twice.
- **Still open:**
  - rendered checks of the Arabic total field, the 8rem currency select, and the automatic re-read after the second person confirms;
  - native-language review;
  - owner screen acceptance.
