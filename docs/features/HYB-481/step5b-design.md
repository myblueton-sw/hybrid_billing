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

## 5b-2 Pricing template, policy and binding (built)

- **Placement.** B04 gains the tab "Billing setup" (`#/rates?view=setup`), mounted beside the B05 FX records pattern. Its numbered navigation has three steps: Pricing templates, Pricing policies, Charge bindings (`record` query parameter). Each step has its list (`GET /pricing-templates`, `/pricing-policies`, `/charge-bindings`, `limit=50` with `after`, O01 paging wording), a detail read and its panels. Full viewport width; tables use `colgroup` and number cells as in B05.
- **Detail.** The shared B05 `Detail` (focus moves to its heading when a record opens). State, record digest, family, scope, the contract and billing profile check (`target.current`: matched, changed, unavailable), currency and path, replaces and replaced by, template, approval and revocation, rules (ID, level, type, source), and for bindings the source rows and columns and the linked runs (From in UTC, Until in UTC and exclusive). Below them, "Specification as recorded": `*.inspect` read when the record opens and shown read-only in `<pre dir="ltr">` (at most 72rem wide, scrolls both ways). A missing version shows "—".
- **Prepare and propose.** One form per kind: record ID (suggested, permanent), for policies the approved template to build from, for new records "Start from an approved record" (an approved record of the same kind, read with `*.inspect`, replaces the text), and the specification as JSON text. Under the field: the help, then "Required members" as a `dl` (templates and policies: `Mode`, `Scope`, `From, To`, `Policy`, `Profile, Limits`, with the capitalised policy `From` called out; bindings: the lower-case request members). An empty field offers "Insert example". Before sending, the text must be one JSON object of at most 4,096 bytes; a parse failure names the line and column ("Not valid JSON near line N, column M") when the browser reports a position; a policy needs `From` as a UTC date-time ending in `Z`, otherwise the form says so instead of dropping it.
- **Examples.** Taken from specifications the server's own tests accept, with no invented members: the policy is `policyHTTPSpec` (`apps/api/server/pricingpolicy_http_test.go`) as encoded by `pricingSpecJSON`, with `Scope.Workspace` set to the signed-in workspace; the template is `templateHTTPSpec` (`pricingtemplate_http_test.go`); the binding is `bindingRequest(t, f, "sample-contract-01", "2026-12-01", "2027-03-01", "acct-a")` (`chargebinding_http_test.go`) with the sample provider `sample-provider-01` (`contractseed.go`) and `synthetic-source-v1` (`normalizemappings.go`). The note says to replace the sample IDs, dates and rules. Prepare (`*.prepare`, no rationale) returns the preparation digest and, for policies, the contract revision, billing revision and target fingerprint; the receipt is accepted only for this record ID. Propose goes through the shared `CommandPanel` with these values fixed, plus `supersedes`/`supersedes_digest` for a new version, `template`/`template_digest` and the policy's `from` date (so the versioned policy path is used). "Propose a new version" starts from `*.inspect` of the record (`spec`, or `mapping` for bindings).
- **Approve.** "Approve this pricing template / policy / charge binding". The server gates all three with the same action, Approve pricing policy (`pricingPolicyAction("pricing_policy.approve")` in `pricingtemplatecommands.go` and `chargebindingcommands.go`), so the panel note names that permission for every kind and shows the inspected specification again. Offered only while pending, only when the specification was read, and only when the signed-in user is not the proposer; the proposer sees "You proposed this record. A second person approves it." The digest is fixed from the read.
- **Link.** The button appears only on an approved binding. The run select offers counted, not evicted runs whose provider and source version equal the binding's (from `GET /normalization/runs`, newest 100), labelled period · account · run. Choosing a run opens `charge_link.record` with the run fixed and the period start prefilled and editable. The run list gives `period` as the run input's free text (`RunSpec.Input.Period`, `normalizelist.go`; seeded runs use `YYYY-MM`) and does not expose the billing window, while the server compares `period` with the window start (`chargebindingcommands.go`, `recordLink`). So the prefill is `YYYY-MM-01` when the period is `YYYY-MM`, empty otherwise, and the hint says to change it when the window starts on another day.
- **New version.** Rendered inside the detail after the actions, starting from the inspected specification; focus moves to its title.
- **Cost protection.** All three lists, the details and `*.inspect` need View cost on the pricing evidence field; a denied list read shows the whole-page Denied state with a recheck, not an empty list.
- **FOCUS binding.** The binding help says that for a FOCUS export the columns are those of the FOCUS target, that `pricing_quantity` is the safe quantity column, and that the server refuses any row whose quantity sign disagrees with its cost sign, so `consumed_quantity` is refused for a run with credit rows. The column pickers were added in 5b-4 from the step 5d read.
- **Not built in 5b-2.** A structured policy editor (the specification is edited as JSON text) and revoke panels.

## 5b-3 Capture, candidate, request and preview (built)

- **Placement.** B08 gains the tab "Charges" (`#/billing-runs?view=charges`) with three sections: capture, charge candidates, pre-issuance preview. Full width; tables use the B05 `Table` with `colgroup` and `cell-num`; the candidate opens in the shared `Detail`.
- **Capture** (`pricing_policy.capture`). Approved pricing policy and approved charge binding (first page of each list, each option with ID, version and start date; no approved record links to Billing setup; a refused read shows the Denied state with a recheck); input review ID (a link opens Reconciliation; a review that is missing or not visible gets its own sentence), read with `input.inspect`, giving the evidence `digest` (`input_digest`) and `recorded_scope_revision` (`scope_revision`) and whether recorded and current eligibility are both eligible. An unusable review is flagged before sending. Target is a new candidate ID. Facts on the check step show every value sent. The receipt's binding, binding version and run are kept for this session.
- **Refusal (D4).** For `prerequisite_failed` the console reads `fields` (declared as `x-reasons` on capture, step 5c) and lists each reason with its next-action sentence and its code, using the shared `Reason` row. Without `fields`, or for any other code, the code-level sentence is shown. An unknown reason gets "a reason this console does not know yet".
- **Candidate view** (`GET /charge-candidates`, `/charge-candidates/{id}`, View cost). Facts: billing period `[from, to)`, rated and converted totals with currency, digest, run and input review, and the binding. Tables: charges (rule, kind, line, amount), input lines (class, SKU, service, quantity, cost, currency), excluded and not-sold lines, and the claim projection (row, rule, mode, start, end, quantity, amount with currency, state, credit). Amounts are exact strings; the parser refuses anything that is not a plain decimal. A refused read shows the shared Denied state, never an empty or zero list.
- **Binding on the candidate.** Since 5b-5 the view shows `provenance.recorded_binding` from the candidate read (step 5f); a legacy candidate shows "Not recorded for this candidate."
- **Request** (`financial_charge.request`). Candidate and digest fixed, reason required, target a new request ID. The receipt replaces the Request button inside the candidate detail and takes focus. It links to B09 Approvals (`#/approvals?view=pending&approval-q=<request>`), where a second person approves; "Pre-issuance preview" is a button that loads the preview on the same page and moves focus to its heading; a separate link (`#/billing-runs?view=charges&request=<id>`) is kept for sharing, and the screen follows a changed `request` parameter.
- **Pre-issuance preview** (`GET /financial-charges/{id}/preview`, View cost and approval View). A notice with the bold label "Not issued." and the explanation in regular weight comes first; parties (issuer, buyer, customer, contract and revision, billing profile and revision); net with currency; tax "Not computed — set by the ERP at issuance"; lines with kind, rule, SKU, service, quantity and unit, amount, and, for converted charges, rated, converted and fee amounts in three number columns with their currencies; FX facts from the `fx` header and its `rate` member, labelled with the terms reviewed for the B09 conversion block (unknown members keep the raw key); for v10 charges the billing period, run, account, binding with version and digest, and claim rows. Preview reasons in `fields` map to their own sentences; `charge_not_current` also links to the request in Approvals.
- **Not built.** The `correction` member of `financial_charge.request` (corrections only), a list of input reviews (the review ID is typed), a list of previewable requests (the request ID is typed or comes from the link).

## 5b-4 FOCUS field picker (built)

**Facts** (read on main `aafea717`):

- The read is `GET /api/v1/normalization/targets/{target}/fields` (`apps/api/server/boundary.go:32`), gated like the binding inspect read by `pricingEvidenceReader` (`pricingreads.go:228`): View cost on the pricing evidence field, session and CSRF.
- The body (`normalizetargetfields.go:14-28`) has `target`, `source_versions`, `currency` and `fields` with `name`, `kind`, `cost` (cost fields only) and `roles`. Roles come from `rolesOf`, the same `fillsRole` predicate capture uses (`chargebindingroles.go:29-52`, `:60-68`).
- The source version picks the target: `targetFor` (`normalizefocus.go:47-52`) gives `focus-1.2-subset` for `focus-1.2-export` and `synthetic-charge-target` (`candidateseed.go:31`) for the other known versions in `bindingSourceVersions` (`normalizetargetfields.go:12`).
- On the FOCUS target only `consumed_quantity` and `pricing_quantity` fill `quantity` (`usageQuantities`, `chargebindingroles.go:25`); the price columns `list_unit_price` and `contracted_unit_price` fill no role.
- The binding request carries `source_version`, `fields` (`class`, `quantity`, `sku`, `service`, `group`), `usage` and `outcome` (`chargebindingcommands.go:21-36`). `cost_basis` and `currency` are not binding members: capture chooses the cost column from the policy cost basis (`bindingCostField`, `chargebindingroles.go:54-58`).
- **Gap:** no read lists the targets. The console reads the two target IDs above (static contract data named in step 5d) and builds the source-version list from their `source_versions`; a third target would need a console change.

**Field to role**

| Binding member | Read role | Offered fields | Required |
| --- | --- | --- | --- |
| `fields.class` | `class` | text fields | yes |
| `fields.quantity` | `quantity` | quantity fields; on FOCUS only `consumed_quantity`, `pricing_quantity` | no |
| `fields.sku`, `fields.service`, `fields.group` | `sku`, `service`, `group` | text fields | no |
| `usage`, `outcome` | `usage`, `outcome` | text fields | no |
| (shown, not sent) | `cost_basis`, `currency` | the cost column for each basis, and the cost currency | n/a |

**Design**

- In the charge binding proposal the source version is chosen first; it selects the target. Each role is a select of the fields whose `roles` include it. Changing the source version clears every column pick.
- On the FOCUS target only, the quantity select says, in EN, KO and AR: "On FOCUS, choose pricing_quantity. consumed_quantity is refused for runs with credit rows, because each row's quantity sign must match its cost sign." The binding JSON help no longer repeats it.
- Each source version option names its target, for example `focus-1.2-export · FOCUS 1.2`. Cost columns show their basis with the glossary terms Billed cost and Effective cost; other bases stay raw.
- A record's mapping shows a quantity fact only when a FOCUS binding uses `consumed_quantity`: "consumed_quantity: capture refuses runs with credit rows. Propose a new version with pricing_quantity." Otherwise nothing is shown.
- A column pick also rewrites the JSON text at once when the text parses.
- The cost columns and their basis, and the currency column, are listed read-only under the pickers.
- The JSON text keeps the other members (customer, entity, contract, billing profile, dates, provider, mapping revision, accounts, classes). On Prepare the picks replace `source_version`, `fields`, `usage` and `outcome` in the text, and the propose step shows the merged JSON. Starting from a record or a new version reads the picks back from its mapping when the read offers them.
- "Insert example" inserts the fixture members and the picks; with no picks yet it prefers `focus-1.2-export` with `charge_category`, `pricing_quantity`, `sku_price_id`, `service_name` and the class map `Usage → csp_usage` (the server's FOCUS test binding), then `synthetic-source-v1` with `class`, keeping only picks the read offers.

**States**

| State | Shown |
| --- | --- |
| Loading | "Reading the source columns…"; Prepare is blocked with the neutral note "Wait until the source columns are read." |
| Denied (View cost) | The shared Denied state with a recheck; Prepare is blocked with the neutral note "Prepare is unavailable until the source columns can be read; see above." |
| Failed (any other refusal or a malformed body) | A sentence and Try again; Prepare is blocked with the same neutral note as Denied. There is no free-text fallback: root decided the pickers are required. |
| Ready, no class chosen | Prepare is refused with "Choose the class column." on the class select. |
| Ready, a pick the read no longer offers | Prepare is refused on that select. |

## 5b-6 Demo data alignment (built)

**Facts** (read on main `0d6b5e0c`):

- **Cause of the date shift.** A policy or binding must start after the current UTC day (`modules/pricingpolicy/version.go:149-151`). The server tests run with a November 2026 clock, so `focusBillingWorld` moves the October fixture to December 2026 in memory and appends `focusFineRow` (`apps/api/server/candidatefocus_test.go:19-22`, `:37`). A live start uses the wall clock; from 2026-12-01 a December start is refused. The walkthrough's December values would therefore fail on the owner's start.
- **FOCUS test values.** The FOCUS binding is `focusMapping` (`candidatefocus_test.go:57-65`): class `charge_category`, SKU `sku_price_id`, service `service_name`, quantity `pricing_quantity`, usage `sku_price_id`, classes `{Usage: csp_usage}`, account `synthetic-account-a`, one month. The FOCUS policy is `focusPolicy` (`:71-76`): `billingSpec` (three months, `candidatebilling_http_test.go:52-58`) with the profile `focus-rating` revision 1, 20/18 input digits, 26/18 result digits, 80 intermediate digits, and intermediate limit 80.
- **Fixture readers.** `synthetic-1.2.csv` is read by name only (`normalizefocus_test.go:18`, `modules/normalize/focus_test.go:57`). The Python readers use `synthetic-{version}.csv` or fixed names. A new file that does not start with `synthetic-` is read by none of them.
- **Charged customer.** Capture requires contract customer = profile buyer and contract seller = profile issuer (`apps/api/server/approvalnormalized.go:210-211`). A customer onboarded in O01 has no contract, and `contract.start_propose` is held (`trusthold.go:253`). Charging it needs server work.

**Decision**

- **New fixture** `tests/fixtures/focus/demo-1.2-2027-01.csv`. It is byte-for-byte the tested December upload (the CRLF rows of the fixture plus the LF `focusFineRow`) with each date one month later. Billed total `0.200000000000000001` USD. It is synthetic only. The existing fixture and its tests are unchanged.
  - January 2027 is the first month that a live start on 2026-12-06 may price. The file is valid until 2026-12-31 UTC; after that the walkthrough says to shift the dates.
- **B04 examples per version** (`examples.ts`):
  - The binding example for `focus-1.2-export` uses the `focusMapping` values over 2027-01-01 to 2027-02-01. The FOCUS picks add usage `sku_price_id`.
  - The policy form has "Example data": "FOCUS 1.2 demo file (demo-1.2-2027-01.csv)" (the default, hint "Its rows cover January 2027.") or "Synthetic source rows (change the dates)". The FOCUS policy is the synthetic example with From 2027-01-01, To 2027-04-01, the `focus-rating` profile and intermediate limit 80.
  - **Synthetic examples.** The seeded synthetic rows cover only October 2026 (`apps/api/server/candidateseed.go:71-85`, `reconcileseed.go:16`) and cannot move, and October can no longer be priced. The synthetic policy and binding examples therefore keep the test durations but start on 2027-01-01 (policy to 2027-02-01, binding to 2027-04-01), so the server accepts them. The option label and hint tell the operator to set the dates to the rows they upload. The template example is unchanged.
  - The always-visible spec help for policies and bindings says, in EN, KO and AR, that a policy or binding must start after today (UTC). The binding example says it follows the source version above.
- **Customer.** No console change. The walkthrough explains that the charge goes to `sample-le-north` and why the onboarded customer cannot be charged without server work.
- **Walkthrough.** It now uses the new file, `focus-jan` and period `2027-01`. The manual date and profile edits are removed.

**Verification** (macbook_pro, macOS): `npm run typecheck`, `npm test` (2,013 tests, 2,008 pass, 0 fail, 5 existing skips) and `npm run build` pass; `go test ./apps/api/server -run Focus` passes with the new file present. Not run: an upload of the new file to a running server, and the console against a live start.

**ui-designer review of `b56fd7c0`:** CHANGES REQUIRED. All six items were fixed in one pass:
- the synthetic policy and binding dates now start after today, and the option is labelled "(change the dates)" because the seeded rows are fixed in October 2026;
- the FOCUS option label and its hint;
- the date note in the always-visible help;
- "Example data" in EN, KO and AR;
- ملف تجريبي in Arabic;
- the binding example hint.

**Residuals:** the FOCUS example dates are fixed to January 2027, matching the file; a later demo must shift both. Charging an onboarded customer needs a contract start path on the server.

## 5b-5 Input review picker and recorded binding (built)

**Facts** (read on main `54b2e301`):

- `GET /api/v1/input-reviews` (`apps/api/server/inputreviewlist.go`, route in `boundary.go`).
  - Optional `state` (one of the four recorded states) and `limit` (1 to 100).
  - Rows come newest first by `compared_at`; ties are ordered by review.
  - The body carries `schema`, `read_only`, `state`, `limit`, `total`, `count`, `truncated` and `records`.
  - The bound is `x-list-bound: 100` (`inputReviewListMax`, `inputreviewlist.go:17`, `:180-181`): no cursor, and older reviews are reachable by ID through `input.inspect`.
  - The gate is the same as `input.inspect`.
- Capture accepts only `eligible` (`candidatecapture.go:139-141`); a confirmed review is recorded as `eligible` (`step5f-design.md` section 1).
- The candidate detail carries `provenance.recorded_binding`: `binding`, `binding_version` (a number), `binding_digest`, `run`, `account`, `from` and `to_exclusive` (`candidateread.go:82`, `:110-118`). It is absent on legacy candidates.
- S06 takes the review ID from the route (`#/reconciliation/<review>`, `input-review/Screen.tsx`), and S04 prepare returns it with a link. No S04 or S06 step types a review ID, so goal item 3 needs no change.

**Design (B08 Charges, Capture)**

- **"Confirmed input review" select.**
  - It reads `GET /input-reviews?state=eligible` with no limit, so the server default of 100 applies.
  - Each option shows period · account · run · confirmed by · when (UTC) · review ID, with "—" for an empty value.
  - Choosing one runs `input.inspect` at once, which stays the current check of usability, digest and scope revision. While it runs, the select is disabled and "Reading the review…" shows, so no pick is dropped silently.
- **States:**
  - loading: "Reading the confirmed input reviews…";
  - denied: the shared Denied with a recheck;
  - failed, or a body that fails validation: the read sentence with Try again;
  - empty: "No confirmed input review yet. Confirm one in Reconciliation (S06)." with a link;
  - truncated: "Showing the newest N of T confirmed reviews."
- **Fallback.** A collapsed section, "Use an older review by its ID", keeps the typed ID and Read the review. Its open state is its own; the truncated note has a control that opens it and focuses the ID field. Its hint states the bound: "The list holds at most the newest 100 confirmed reviews and has no further pages, so an older review can only be read by its ID."
- **Validation.** The console refuses a list body unless all of these hold:
  - `schema` is 1, `read_only` is true, and `state` equals the requested filter;
  - every row has a review ID, a known state equal to the filter, and `compared_at`;
  - review IDs are unique;
  - `limit` is from 1 to 100, `count` equals the number of rows and is at most `limit`, `total` is at least `count`, and `truncated` equals `total > count`.
- **Removed hints.** The S06 copy-the-ID hint ("From the receipt of the confirmed input review.") is gone, and the not-found sentence no longer says to copy the ID from S06.

**Design (candidate detail)**

- "Binding · version · run · account (recorded at capture)" and "Binding period applied" come from `recorded_binding`.
- Without it, the view says, neutrally, "Not recorded for this candidate." The receipt-only fact and the "appears in the preview after approval" sentence are removed. The capture receipt is still used to focus the new candidate.

**Verification** (macbook_pro, macOS): `npm run typecheck`, `npm test` (2,019 tests, 2,014 pass, 0 fail, 5 existing skips, after the ui-designer corrections) and `npm run build` pass. New tests are in `charge-capture/review-picker.test.ts`. Not run: a browser, or the reads against a running server.

**ui-designer review of `e251e7c0`:** CHANGES REQUIRED. All items were fixed in one pass:
- the fallback keeps its own open state, with a source-guard test;
- the option order is period · account · run · confirmed by · when · review ID, with "—" for an empty value, and the hint matches;
- a status line shows while the inspect read runs, and the select is disabled meanwhile;
- Arabic uses المطابقة;
- each affected Korean sentence spells out 확정된 입력 데이터 확인;
- the preview binding row has its own label, "Binding · version · digest";
- the truncated note opens the fallback.

**Residuals:** no list of previewable requests; the list shows recorded facts, not current eligibility, which the picked review's inspect shows.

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

## Built in 5b-2

`*` is `pricing_template`, `pricing_policy` or `charge_binding`. The mapping is `refusalOf` in `billing-setup/model.ts`; the sentences are in `billing-setup/copy.ts` in EN, KO and AR.

| Command | Code | Next action shown |
| --- | --- | --- |
| `*.prepare`, `*.propose` | `invalid_request` | Check the specification is complete and every name, ID, date and amount follows the help, then prepare again. |
| | `invalid_request` with `inclusion_overlap` | Two rules include the same rows: narrow one, then prepare again. |
| `*.prepare`, `*.propose`, `*.approve` | `evidence_stale` | Contract, billing profile or record changed since prepare or read: read the list again and prepare again (panel closed). |
| all | `permission_denied` | Record, contract or run not in the workspace, or the needed pricing permission is missing: ask an installation administrator. |
| `*.approve` | `self_approval_denied` | Ask a second person who holds Approve pricing policy (panel closed). |
| all | `prerequisite_failed` | Pricing store at its limit, a referenced record missing, or contract or organization suspended: check them. |
| all | `dependency_unavailable` | Nothing saved; try again later or ask the operator. |
| all | `revision_conflict` | Another change was first: read the list again and repeat. |
| all | `unsupported_capability` | Ask the installation operator. |
| `charge_link.record` | `evidence_stale` | The period is not the run's billing window start: use that date. |
| | `prerequisite_failed` | Run has no billing window, is not the counted usable run, or the binding is not in force: check the run and the binding dates; a link opens Normalized runs. |
| | `revision_conflict` | Another run is linked for this contract and period, or a live candidate exists: see Linked runs above. |
| `*.inspect` | any of the above | Shown in place of the specification, with Try again; approval and new versions are not offered until it is read. |

`invalid_request` for these commands names no form field (the specification is one text field), so the sentence cannot point at a member of the JSON; the server does not say which member failed.

## Built in 5b-3

Capture reasons: all 33 pinned reasons of `captureReasons` have their own sentence in EN, KO and AR (`charge-capture/reasons.ts`, pinned by test against the server pin list). `input_review_not_eligible` says the review is "not usable" (5c R4). Code-level rows for `pricing_policy.capture` and `financial_charge.request` (`invalid_request`, `evidence_stale`, `permission_denied`, `prerequisite_failed` without fields, `revision_conflict`, `dependency_unavailable`, `unsupported_capability`) and the five preview reasons (`charge_not_current`, `charge_evidence_changed`, `candidate_not_sealable`, `seal_missing`, `document_shape`) are in `charge-capture/copy.ts`. The table below is the planning reference the sentences follow.

| Command | Code or reason | Next action |
| --- | --- | --- |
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

# 7. Missing server pieces

- **Capture reasons (resolved in step 5c).** `pricing_policy.capture` now declares its reasons and sends them in `fields` with `prerequisite_failed`; 5b-3 maps all of them. FX reasons sent with `evidence_stale` are still dropped by the server (step 5c, Not covered); the `evidence_stale` sentence covers them.
- **Binding on the candidate read (resolved in step 5f).** `provenance.recorded_binding` is used by 5b-5.
- **Lists for the typed IDs (input reviews resolved in step 5f).** `GET /input-reviews` is used by 5b-5. There is still no list of previewable requests.

## Target field read for the FOCUS binding (resolved)

Step 5d added `GET /normalization/targets/{target}/fields`; 5b-4 uses it. Remaining gap: no read lists the targets, so the console names the two target IDs (section 5, 5b-4).

# 8. References

| Source | Observed | Adopted | Rejected |
| --- | --- | --- | --- |
| [GOV.UK Design System, check answers](https://design-system.service.gov.uk/patterns/check-answers/) | One check page before confirmation; state that nothing is done until confirmed; name the button after the action; let users go back and change. | The shared `CommandPanel` check step with Back; the action name on the send button. | A separate page; the panel stays inline beside the counted run. |
| [Dynamics 365, invoice totals matching](https://learn.microsoft.com/en-us/dynamics365/finance/accounts-payable/accounts-payable-invoice-matching) | Invoice totals compared with expected totals; a discrepancy shows a failed match status; the invoice is saved until the discrepancy is resolved or a correction arrives. | Matched or blocked is shown with the review; a blocked review stays recorded and a corrected document takes the next revision. | Tolerances: the server compares exactly. |
| [Stripe invoice approvals](https://docs.stripe.com/invoicing/invoice-approvals) | Not retrieved (404). | Nothing is claimed from it. | |

# 9. Tests

- `normalized-runs/prepare.test.ts`: cost column and currency preselection; review ID grammar and uniqueness; exact decimal and revision rules (no separators, exponents or Arabic-Indic digits); every `input.prepare` code to its next action in EN, KO and AR; field placement for each form field and none for `run` or other codes; receipt acceptance only for this review with a known state and verdict; the S06 link.
- `normalized-runs/prepare.test.ts` also pins the bulleted checks for `entry` and `stale` and the hand-off wording.
- `charge-capture/model.test.ts`: the reason copy equals the server pin list of 33 and every reason has three distinct sentences; R4 wording; reasons read from `fields` and code fallback; code rows for capture and request; preview reasons equal the server's five; review usability and the capture values; Approvals and preview links; exact decimal parsing of candidate and preview reads and refusal of `1e3`.
- `billing-setup/model.test.ts` (5b-2 corrections): JSON line and column from both message styles; policy `From` refusal (lower case, date only, offset, impossible date); examples equal the fixture values, carry the workspace and pass the local checks; required members in every locale; linkable runs by provider, source version, counted and evicted; period prefill; Source and UTC headings; per-kind approve labels.
- `billing-setup/model.test.ts`: every pricing refusal code to a distinct next action in EN, KO and AR, link-specific sentences; specification checks (empty, non-object, malformed, over 4,096 UTF-8 bytes); command IDs per kind; prepare read-back accepted only for this record with the digest and, for policies, all target fields; propose values per kind with lineage, template and `from`; approval offered only to a second person while pending; record ID and date rules; list paths with `limit` and `after`, detail ID encoding, mapping and link parsing, malformed rows refused.
- `input-review/model.test.ts`: only confirming an entered review leads to the pricing next step; an entered review is read and gated like a synthetic one and keeps an 18-digit total exactly; unknown modes are refused; the entered copy exists in every locale.
- A static render test of `InputPrepare` was dropped: the shared panel imports SVG assets that the test runner does not load.

# 10. Review and residuals

- **Needs:** ui-designer review of the S04 section and the S06 entered variant; technical-writing review of the new terms (Input review, Entered provider total, Cost column compared); owner screen acceptance. None is claimed.
- **Not verified:** rendering in a browser at desktop and mobile widths in EN, KO and AR; the step 3 server end to end from the screen.
- **Open technical-writing item:** Korean "확인 대상 ID" (review ID) next to the screen title "입력 데이터 확인" reads as two different objects; one Korean term for the review and its ID must be chosen in the product glossary.
- **Open technical-writing items (5b-2):** Arabic "إعداد" is used both for Prepare (إعداد) and for the tab Billing setup (إعداد الفوترة); Korean "연결" is used for both Charge binding (청구 연결 규칙) and Link (실행 연결); English "binding" and "link" are close and both appear on the binding detail. One term per concept must be chosen in the product glossary.
- **Needs (5b-3):** ui-designer review of the B08 Charges tab; owner screen acceptance.
- **Residuals:** FX reasons dropped with `evidence_stale`; no list read of previewable requests; no list read of normalization targets (5b-4); a structured policy editor; revoke panels; ui-designer review of the 5b-2 tab; rendered checks of the JSON field in RTL.

# 11. Verification

Run on macOS (`macbook_pro`) in `apps/console` on `feat/HYB-481-step5b`, rebased onto `453fbb0c`:

- `npm run typecheck`: passes.
- `npm test` (after the ui-designer corrections, on `453fbb0c`): 1,960 tests, 1,955 pass, 0 fail, 5 skipped (existing skips).
- `npm run build`: passes.
- `tests/docs_format`: this document passes; the check fails only on existing HYB-341 documents, as on main.

5b-2, on `feat/HYB-481-step5b2` from `842165a5`, same machine:

- `npm run typecheck`: passes.
- `npm test` (after the ui-designer corrections, rebased onto `3873bd2b`): 1,974 tests, 1,969 pass, 0 fail, 5 skipped (existing skips).
- `npm run build`: passes.
- Not run: browser rendering, the server end to end, and preparing the examples against a running server (the examples are taken from server test fixtures, not re-run).

5b-3, on `feat/HYB-481-step5b3` from `99c3d763`, same machine:

- `npm run typecheck`: passes.
- `npm test` (after the ui-designer corrections): 1,984 tests, 1,979 pass, 0 fail, 5 skipped (existing skips).
- `npm run build`: passes.
- Not run: browser rendering; capture, request and preview against a running server.

5b-4, on `feat/HYB-481-step5b4` from `aafea717`, same machine:

- `npm run typecheck`: passes.
- `npm test`: 2,012 tests, 2,007 pass, 0 fail, 5 skipped (existing skips), after the ui-designer corrections.
- `npm run build`: passes.
- Tests: `billing-setup/target-fields.test.ts` (role filtering, FOCUS quantity choices, source version swap resetting the picks, denied, mismatched and malformed reads blocking, merge and read-back of the picks, default picks, the FOCUS-only quantity help, the consumed_quantity record fact, version labels and cost basis terms).
- Not run: browser rendering; prepare against a running server.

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

## 5b-2 ui-designer review outcome

The ui-designer review of `cedcc6ee` returned **CHANGES REQUIRED**. Fixed in the amended commit, rebased onto `3873bd2b`:

| Finding | Severity | Outcome |
| --- | --- | --- |
| JSON help: example per kind | blocking | Fixed. "Insert example" on an empty field, from server test fixtures (section 5, Examples). |
| JSON help: required members | blocking | Fixed. `dl` per kind; capitalised policy `From` called out. |
| JSON help: parse position | blocking | Fixed. "Not valid JSON near line N, column M" when the engine reports a position or line and column; otherwise the plain sentence (some engines report neither). |
| JSON help: start from an approved record | blocking (if cheap) | Fixed. Select and "Use its specification" via `*.inspect`. |
| Approver sees what they approve | blocking | Fixed. Inspected specification in the detail and in the approve panel; approval not offered until it is read. |
| Orientation | blocking | Fixed. Shared `Detail` with focus; new-version form inside the detail after the actions, focus to its title. |
| Rules table | blocking | Fixed. `data-label` on every cell; "From" renamed "Source". |
| Run select filtered, period first, period prefilled | non-blocking | Fixed. The run list has no window, so the prefill is the period's first day (section 5, Link). |
| Link button only on approved bindings | non-blocking | Fixed. |
| Conflict sentence | non-blocking | Fixed. "See Linked runs above." |
| Prerequisite sentence links Normalized runs | non-blocking | Fixed. Also on the no-runs state. |
| Version "—" | non-blocking | Fixed, also in Linked runs. |
| Linked runs headings | non-blocking | Deviated in part: Until reads "(UTC, exclusive)"; From reads "(UTC)", because the start date is inclusive and "exclusive" would be wrong. |
| Policy `From` dropped silently | non-blocking | Fixed. Refused before sending with its own sentence; `preparedOf` no longer accepts a policy without it. |
| Approve permission per kind | non-blocking | Checked: one server action for all three; per-kind action names, one permission sentence. |
| Terminology clashes | non-blocking | Recorded as open technical-writing items (section 10). |

Still open: rendered checks (RTL `pre`, member list, focus moves), native-language review, owner screen acceptance.

## 5b-2 re-review outcome

- **Scope:** bounded ui-designer re-review of commit 94b90791.
- **Outcome:** PASS.
  - All four blocking findings and the non-blocking findings are fixed.
  - The "From (UTC)" heading without "exclusive" is accepted, because the start date is inclusive.
- **Root follow-up:**
  - The specification field now describes itself with the short hint only, not the whole member list.
  - `.bs-pre` aligns to `start`.
- **Still open:**
  - rendered checks of the read-only specification and the member list in RTL and at 390 px;
  - focus moves;
  - prefill and "Insert example" against a live server;
  - native-language review;
  - owner screen acceptance.

## 5b-3 ui-designer review outcome

The ui-designer review of `434f1581` returned **CHANGES REQUIRED**. Fixed in the amended commit:

| Finding | Severity | Outcome |
| --- | --- | --- |
| Preview hand-off on the same page | blocking | Fixed. Receipt inside the candidate detail with focus; preview button sets the preview and focuses its heading; share link kept; `request` parameter followed (`requestParam`, tested). |
| Refused policy and binding read | blocking | Fixed. `ReadFailure` with the retry: Denied with recheck. |
| Typed review ID | blocking | Fixed. Review-specific missing sentence in EN, KO and AR; Reconciliation link beside the hint. |
| `invalid_request` sentence | blocking | Fixed with the given wording in EN, KO and AR. |
| Panel title | non-blocking | Fixed. "Check and capture". |
| Contract or customer in options, binding filtered by contract | non-blocking | Deviated. The list summaries (`GET /pricing-policies`, `/charge-bindings`) carry no scope; the contract is only in the detail read. Options show ID, version and start date; filtering would need one detail read per record or scope in the summary. |
| Korean copy | non-blocking | Fixed. |
| "Not issued" notice | non-blocking | Fixed. |
| Tax wording | non-blocking | Fixed. |
| Per-line FX columns | non-blocking | Fixed. Three number columns with currencies and the amount column class, shown only when a line has FX facts. |
| FX header labels | non-blocking | Fixed. Known members mapped; nested `rate` members flattened; unknown members keep the raw key in mono. |
| `charge_not_current` link | non-blocking | Fixed. |
| Input lines empty state; preview claim date columns | non-blocking | Fixed. |
| Duplicate empty table headers in section 6 | non-blocking | Fixed. |

Still open: rendered checks in EN, KO and AR, native-language review, owner screen acceptance.

## 5b-3 re-review outcome

- **Scope:** bounded ui-designer re-review of commit 0dcfe3a0.
- **Outcome:** PASS. All four blocking findings and the non-blocking findings are fixed.
- **Accepted deviation:** the policy and binding options show ID, version and start date only. The server gap is contract scope in the `GET /pricing-policies` and `/charge-bindings` list summaries.
- **Follow-up:** the request receipt is lost if the candidate detail is closed. Only the URL link survives.
- **Still open:**
  - rendered checks: focus on the receipt and the preview heading, the 10-column preview table on mobile, and borders on the new notices;
  - native-language review;
  - owner screen acceptance.

## 5b-4 ui-designer review outcome

Review of `de765e5c`: CHANGES REQUIRED. All items were fixed in one pass, amended into the 5b-4 commit.

- **Blocking 1 (fixed).** The quantity help now recommends `pricing_quantity` and explains why `consumed_quantity` is refused for runs with credit rows. It is shown only for `focus-1.2-subset`, and its sentence was removed from the binding JSON help.
- **Blocking 2 (fixed).** The record view no longer shows a general help line. It shows the `consumed_quantity` fact only for a FOCUS binding that uses it.
- **Blocking 3 (fixed).** A Prepare attempt while the read is loading, denied or failed shows a neutral `live-note-rule` status, not a refusal. The wording differs for loading and for denied or failed, and the note disappears once the read succeeds.
- **Non-blocking (fixed):**
  - A pick also rewrites the JSON when it parses.
  - Version options name their target.
  - "Insert example" prefers FOCUS.
  - The lead sentence and the class hint were reworded.
  - Cost bases use the glossary terms Billed cost and Effective cost, and other bases stay raw.
  - Arabic "None" is لا يوجد throughout.


## 5b-4 re-review outcome

- **Scope:** a bounded ui-designer re-review of commit 608c31ae.
- **Outcome:** PASS. All blocking and non-blocking findings are fixed.
- **Root follow-up:** the consumed_quantity warning now uses the B08 term for capture (계산, الاحتساب), and the merge note says that picks are written into the text.
- **Still open:** rendered checks, native-language review, and owner screen acceptance.

**5b-6 re-review.** A bounded ui-designer re-review of ae52ca47 passed. Root followed up on the one non-blocking finding: the synthetic example now uses the same window shape as FOCUS, so the policy (to 2027-04-01) covers the binding (to 2027-02-01).

**5b-5 re-review.** A bounded ui-designer re-review of 73affd69 found that disabling the review select while a read runs drops keyboard focus. Root's follow-up keeps the select enabled with `aria-busy`. A pick made during a read is ignored, and the controlled value snaps back. The Arabic digest label now uses البصمة.
