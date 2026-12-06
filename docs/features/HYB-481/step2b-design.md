---
type: Design
title: HYB-481 step 2b, customer setup screens
description: Designs the O01 customer setup view that lets an installation administrator add organizations and billing profiles and propose a cloud account attribution through the step 2a commands, with EN/KO/AR copy, states, refusal messages, references and tests.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, O01, onboarding, console]
sources:
  - resource: design.md
  - resource: step3-design.md
---

# 1. Facts

Read on main `9d2e1c64`.

- **Commands** (`apps/api/server/orgcmds.go`, `relplans.go`):
  - `organization.party_create` on target `organizations`: `id`, `kind` (`legal_entity`, `internal_unit`), `parent` (units only), `name`.
  - `organization.billing_profile_create` on target `organizations`: `id`, `name`, `path` (`external_invoice`, `internal_chargeback`), `issuer`, `buyer`, `payer`, `recipient`, `currency`.
  - `relationship.attribute_account` on target `relationships`: `member`, `target`, `from`, optional `base`. It seals a one-member payer plan that a second person activates with `relationship.activate` on O02.
  - All three need `administer_installation`, a rationale and the current server revision as `expected_revision` (`modules/commands/execute.go:359`).
- **Reads**:
  - `GET /api/v1/organizations/parties` and `/organizations/billing-profiles` page by id (`limit` at most 100) and return no revision (`orgread.go`).
  - `GET /api/v1/organizations` (`api.organizations`) returns the server `revision` and every party of the workspace (`organizations.go:226`). O02 already reads its choices this way (`changes/Live.tsx`, `readChoices`).
  - `GET /api/v1/normalization/runs` lists runs with their `scope`, the source account (`sources/pages/normalized-runs/api.ts`).
- **Existing patterns reused**: `api.command` with an `Attempt` kept for an idempotent resend (`service/admin.ts:1034`); the O02 reaction table `react` and `keepsAttempt` (`changes/live-model.ts:172`); `Summary`, `Reason`, `reasonProblem`, `FailureBox`; `usePages`, `MoreBar` and `countText` from O01; `Denied` for a refused read; O01 copy for kinds, roles and paths.

No server change is needed: the revision and the party choices come from the existing organizations read.

# 2. Placement and flow

- **Where.** A fifth O01 tab, key `customer-setup`: 고객 등록 / Customer setup / إعداد العملاء. O01 is the organizations area of the menu, so an operator finds customers next to the tree. The four existing views and their default are unchanged. A new screen ID was rejected: it would need a registry, catalog and navigation change for one view.
- **Order on the page.** One full-width page with a lead sentence and three numbered sections in the order of the work:
  1. Organizations: add your own company and the customer as legal entities, and units if needed.
  2. Billing profiles: who issues, who buys, who pays and in which currency.
  3. Cloud account attribution: which customer an account's costs feed.
- **Section layout.** At 1024 px and wider each section is two columns: the list at inline-start and its form at inline-end (22 to 30 rem). Below 1024 px the form follows the list. Form controls are at most 32 rem wide, the currency field 8 rem, and the date field keeps its natural width. No fixed page width, no accent strips, panels use the shared `.panel` box.
- **Rights first.** The lead states what the viewer can do: add organizations and billing profiles alone; an attribution affects billing, so a second administrator activates it in Organization changes.
- **After success.** The list reloads, the form clears, and the status region at the top of that section's form column names the result and the next step. An attribution adds the link to its plan on O02 (`#/organization-changes?view=approval&plan=…`); the "What happens next" panel always links to the O02 approval view.

# 3. Fields and copy

Labels reuse O01 terms (Legal entity, Internal unit, Issuer, Buyer, Payer, Recipient, External invoice, Internal chargeback). New strings live in `customers/copy.ts`; Korean and Arabic are AI drafts pending native review.

| Item ID | Label EN / KO / AR | Help (EN) |
| --- | --- | --- |
| `O01:field:party-kind` | Kind / 종류 / النوع | Legal entity: a company that issues or receives invoices, including your own. Internal unit: a department inside one legal entity. |
| `O01:field:party-parent` | Parent legal entity / 상위 법인 / الكيان القانوني الأم | Units only. Choose the active legal entity the unit belongs to. |
| `O01:field:name` | Name / 이름 / الاسم | Shown on screens and documents. Up to 120 bytes. |
| `O01:field:id` | ID / ID / المعرّف | Permanent; contracts and exports use it. Letters, digits and `. _ : -`, up to 128. Suggested from an English name; it cannot be changed later. |
| `O01:field:profile-path` | Billing path / 청구 경로 / مسار الفوترة | External invoice: one legal entity invoices another. Internal chargeback: costs move between units of one legal entity. |
| `O01:field:issuer` | Issuer / 발행자 / المُصدر | Who issues the document, usually your own company. |
| `O01:field:buyer` | Buyer / 구매자 / المشتري | The customer that receives the service. |
| `O01:field:payer` | Payer / 지급 주체 / الجهة الدافعة | External only. Who pays; filled with the buyer, change it if another legal entity pays. |
| `O01:field:recipient` | Recipient (optional) / 수령자(선택) / المستلم (اختياري) | External only. Who receives the document when it is not the payer. |
| `O01:field:currency` | Currency / 통화 / العملة | Three-letter ISO 4217 code such as USD, KRW or AED. A profile cannot be changed later. |
| `O01:field:account` | Source account ID (cloud account) / 원천 계정 ID (클라우드 계정) / معرّف حساب المصدر (الحساب السحابي) | The FOCUS `SubAccountId`, or `BillingAccountId` when there is none. Only an account with no relationship yet. |
| `O01:field:account-suggest` | Accounts in normalization runs / 정규화 실행의 계정 / الحسابات في عمليات التوحيد | Up to 50 runs are read; picking one fills the ID. |
| `O01:field:customer` | Customer (legal entity) / 고객(법인) / العميل (الكيان القانوني) | Active legal entities only. |
| `O01:field:from` | Starts on (UTC) / 시작일(UTC) / تاريخ البدء (UTC) | Today or later. |
| `O01:field:reason` | Reason (shared `Reason`) | Recorded with the change. |
| `O01:action:add-party`, `add-profile`, `propose-attribution` | Add organization / Add billing profile / Propose attribution | |

Options shown are only the ones the server would accept: inactive parties are not offered; an external path offers only legal entities; a chargeback buyer is limited to the issuer's legal entity; a party is never offered as its own counterpart.

# 4. States

| State | Shown |
| --- | --- |
| Loading | A status line per list; the choices state shows once above section 1 and the forms wait for it. |
| Read refused (`denied`) | The shared `Denied` state for the whole view. |
| Read failed | Alert with Try again, per list, or once above section 1 for the choices. |
| Empty organizations | "No organizations yet. Add your own company first, then the customer." |
| Profiles cannot be added | In place of the form: "A billing profile needs an issuer and a buyer. Add at least two legal entities first." |
| Attribution cannot be proposed | In place of the form: "Add the customer as a legal entity in step 1 first." |
| Counts | "{n} shown; more may exist" / "{n} shown; end of list" (O01 copy); zero is never a count. |
| Submitting | The submit button reads Adding… or Proposing… with `aria-busy`. |
| Success | Status in the submitted section's live region, above the cleared form, with the next step. |
| Refused | Field errors with an error summary that links to the fields, or an alert notice with the next action. A failed request never reads as saved. |

# 5. Refusal to message

The command failure is mapped by the O02 `react` table, then per form:

| Server answer | Message (EN) and next action |
| --- | --- |
| `invalid_request` with fields | The field's own error: name, id, kind, parent, path, issuer, buyer, payer, recipient, currency, member, target or from, each stating the rule and what to choose. `member`: the account already has a relationship or is an organization ID; change it in Organization changes. |
| `invalid_request` without fields | "The server refused this request. Shorten the name or the reason, then submit again." (shown on the reason). |
| `invalid_stage` | Party or profile: on the ID, "This ID is already used by an organization, a billing profile or an account. Choose another ID." Attribution: "Relationships changed while this was sent. Reload, then propose again." |
| `prerequisite_failed` | Attribution: "No new plan can be opened now. Activate or discard open plans in Organization changes, then propose again." Others: "The server refused this change. Reload and check the lists." |
| `revision_conflict` | Lists and choices reload; "Something changed on the server while you were entering this. The lists are reloaded; check your entries and submit again." |
| `permission_denied` | "You cannot make this change. It needs installation administration in this workspace, signed in as a person. Ask an installation administrator." |
| `dependency_unavailable` | "The organization journal is not accepting changes now. Nothing was saved. Ask the installation operator to check the server, then submit again." The attempt is kept. |
| network failure | "The server could not be reached, so the outcome is unknown. Submit again: the same request is resent and is not recorded twice." The attempt is kept. |
| `rate_limited` | Shared wait sentence with the retry time. |
| `unauthenticated`, `csrf_refused` | "Sign in again" with its button. |
| reauthentication | Shared reauthentication sentence. |
| idempotency expired or conflict | "This attempt expired. Submit again to send a new request." |
| `internal_error` with operation | "The outcome is unknown (operation …). Reload the lists to see whether it was recorded before submitting again." |

A kept attempt is reused only while the command, target, reason and values are unchanged; any edit starts a new attempt.

# 6. Professional references

| Source | Observed | Adopted | Rejected |
| --- | --- | --- | --- |
| [GOV.UK Design System, error summary](https://design-system.service.gov.uk/components/error-summary/) | Summary at the top of the form, each item links to its field, focus moves to it, wording matches the field error. | Already the console's `Summary`; field and summary messages share text. | The fixed "There is a problem" heading; the console's own check heading stays. |
| [Stripe, customers for invoicing](https://docs.stripe.com/invoicing/customer) | Check the customer list before adding; Add customer next to the list; a minimal profile; a customer currency is locked after use. | List beside the add form; minimal required fields; currency stated as permanent in its help. | A modal dialog: forms stay inline so the list and the form are seen together. |
| AWS Billing Conductor billing groups | Not retrieved: the documentation page returned only its title. | Nothing is claimed from it. | |

# 7. Tests

`apps/console/src/modules/organizations/pages/customers/`:

- `model.test.ts`: ID suggestion; party, profile and attribution validation including every server rule mirrored; option filtering; account suggestions dedupe; the refusal table above for each form and locale; attempt reuse by signature; read parsers refuse malformed pages.
- `render.test.tsx`: the three sections in order with the lead; empty and cannot-add sentences in place of forms; field errors and summary; refusal notices; success with the O02 link; RTL `dir` and LTR IDs; EN, KO and AR copy present.

Not verified here: rendered screens in a browser, ui-designer review, technical-writing and native-language review, and owner screen acceptance.

# 8. Implementation record

Implemented on `feat/HYB-481-step2b` from `9d2e1c64`.

- `apps/console/src/modules/organizations/pages/customers/`: `Live.tsx` (reads, view), `Forms.tsx` (three forms), `form-frame.tsx` (summary, notice, per-form reason field), `fields.tsx`, `Lists.tsx`, `send.ts` (attempt reuse and failure mapping), `model.ts`, `copy.ts`, `customers.css`.
- The shared `Reason` component takes an optional `id` (default `live-reason`, so existing screens render the same markup); each form passes its own.
- O01 gains the `customer-setup` tab (`modules/organizations/screens.json`), its Arabic tab label (`planning/copy.ts`) and its mount (`app/screen-groups/work.tsx`). The three command IDs join `CommandId` (`service/admin.ts`).
- The attribution section shows a "What happens next" panel in the list column, since it has no list of its own.

## Verification

Run on macOS (`macbook_pro`) in `apps/console`:

- `npm run typecheck`: passes.
- `npm test` (after the ui-designer corrections): 1,919 tests, 1,914 pass, 0 fail, 5 skipped (skips are in existing files). The style-token guard covers `customers.css`.
- `npm run build`: passes.
- No source comments in the new files; the largest new file has 216 lines.

Not verified: rendering in a browser at desktop and mobile widths in EN, KO and AR; computed-border inspection; ui-designer review; technical-writing and native-language review; the step 2a server end to end from the screen; owner screen acceptance.

# 9. ui-designer review outcome

The ui-designer review of `e4655d70` returned **CHANGES REQUIRED**. All findings are fixed in the amended commit.

| Finding | Severity | Fix |
| --- | --- | --- |
| Success and plan feedback above section 1, far from the form | blocking | A `role="status"` region at the top of each section's form column; step 3 shows the plan sentence and its O02 link there. The steps panel links to the O02 approval view. The page-level status is removed. |
| Controls stretched across the form column; split only from 1280 px | blocking | Controls at most 32 rem, currency 8 rem, date natural width; the split starts at 1024 px with a 22 to 30 rem form column. |
| Double spacing between sections | P3 | `.cust-live > .section-rule` has no top margin; the flex gap spaces sections. |
| Radio width override and label alignment | P3 | The radio rule is removed (the width rule excludes radios); choice labels align to the start. |
| Long lines in the lead texts | P3 | `max-inline-size: 72ch`. |
| Field order | P3 | Profile: path, parties, currency, then name and ID. Attribution: suggestions before the manual ID. |
| Choices state repeated in three sections | P3 | Shown once above section 1. |
| Terminology | P3 | "Source account ID (cloud account)" (KO 원천 계정 ID (클라우드 계정)); "normalization runs"; the Korean denied sentence is rewritten. |
| ID direction in options | P3 | IDs in options are wrapped in U+2068 and U+2069. |
| Local reason field copy | P3 | The shared `Reason` takes an optional `id`; the local copy is deleted. |
| Empty profiles sentence had no next action | P3 | "No billing profiles yet. Use the form beside the list to add one." with KO and AR. |

## Open technical-writing item

The new view calls the concept 청구 프로필 / Billing profile, as O03's payment-terms origin label does, while the O03 screen title uses 발행 프로파일 (`modules/organizations/screens.json`, `titleKo`). One preferred Korean term must be chosen in the product glossary and applied to both screens; this change does not rename O03.

# 10. Re-review outcome

- **Scope:** the ui-designer bounded re-review of commit 4d8a53fe.
- **Fixed at review:** both blocking findings and every non-blocking finding. One item was partly fixed: the currency cap selector was too weak to apply.
- **Root follow-up:**
  - **Currency field:** the selector became `input.cust-short`, so the 8rem cap now applies.
  - **Empty billing-profile sentence:** it no longer says "beside the list", because below 1024px the form sits under the list.
  - **Outcome:** with these two changes the review counts as PASS. No further re-review is needed.
- **Open items:**
  - rendered checks at 1920, 1440, 1280, 1024 and 390 px in EN, KO and AR;
  - technical-writing and native-language review of the Korean and Arabic copy, including 청구 프로필 versus 발행 프로파일;
  - owner screen acceptance, which is not claimed.
