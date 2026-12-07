---
type: Design
title: HYB-209 step 10, the FX read and command screens and the converted document facts
description: Designs and records the first part of step 10, read-only FX records under B05 (status and settings, rates, fetches, policies, snapshots and accounting postings) and the conversion facts with the applied rate in the B09 document context; carries the 9d H2 and 9c P4 conditions; step 10b adds the FX command forms, the calendar view and settings changes, and B09 reads the server-stated applied rate first.
status: draft
ticket: HYB-209
updated: 2026-12-06
tags: [HYB-209, W-18, fx, B05, B09]
sources:
  - resource: design.md
  - resource: review.md
  - resource: ../../../apps/api/server/fxreads.go
  - resource: ../../../apps/api/server/fxcommands.go
  - resource: ../../../apps/api/server/fxapproval.go
  - resource: ../../../apps/api/server/fxsnapshot.go
  - resource: ../../../apps/api/server/fxsettings.go
  - resource: ../../../apps/api/server/fxapprovalread.go
  - resource: ../../../apps/api/server/fxrecheck.go
  - resource: ../../../apps/api/server/fxposting.go
  - resource: ../../../apps/api/server/fxdocument.go
  - resource: ../../../apps/api/server/financialdocumentcontext.go
  - resource: ../../../.agents/rules/service-screen-style.md
  - resource: ../../../.agents/rules/usability.md
  - resource: ../../ui/terminology/product-glossary.md
---

# HYB-209 step 10 design

## 1. Scope and split

Design 7.6 asks step 10 for screens of observations with fetch outcomes, calendars, policy versions, snapshots with per-line rates, stale state and re-approval, and posting intents. Read screens, command forms for 24 FX commands and the B05, B08 and O03 specifications together exceed the ~1,500 changed-line bound, so step 10 is split:

| Part | Content | State |
| --- | --- | --- |
| 10a (this change) | Read-only FX records under B05; the conversion facts and applied rate in the B09 document context | Implemented |
| 10b | Command forms: observation record, approve and void; calendar record and approve; feed configure and run; policy record, request, approve, reject, activate and withdraw; snapshot prepare, request, approve, reject, release, check and withdraw; posting record; quanta and offset settings; the calendar read view | Implemented except posting record (section 11) |
| 10c | The B05, B08 and O03 specifications (U3) after the `ui-designer` composition | Not started |

No server file changes. Every read used here exists at `main` `b034800a`.

## 2. Facts (F)

- Every FX read is `GET /api/v1/fx/...`, admitted by `administer_installation` for the session's workspace only; a `workspace` parameter is refused `invalid_request`; another workspace's item and a missing item are both `404 unsupported_command`; a failed FX journal answers `503 dependency_unavailable` for every read except `/fx/status` (`fxreads.go:53-90`, `:201-211`).
- `/fx/status` carries the journal state (`ok` or `failed_outcome_unknown`), bytes and bounds, currency quanta, offset, provider, owner decisions and the workspace counts. It does not carry `fx_books_currency`; each posting intent carries its `books_currency`.
- The document context (`document_evidence.context`, view_cost) adds a header member `fx` and the row members `source_amount`, `converted_amount` and `fee` for converted candidates only (`fxdocument.go:39-54`, `financialdocumentcontext.go:72-84`). The `fx` member has no rate, rate date, policy or amount mode, and no need id.
- The snapshot read (`/fx/snapshots/{id}`) has, per entry, the need (purpose, source, target, customer, contract, date), the policy and version, `date_used`, `quoted_rate`, `unit`, `spread`, `sales_rate`, `fee`, `quantum` and `amount_mode` (`modules/fx/types.go:251-293`). A billing or correction conversion uses a need of purpose `billing` (`modules/fx/convert.go:20`).
- A billing need is `billing, source, target, customer, contract, period end` (`fxcapture.go:80-83`).

## 3. Decisions

1. **Placement.** One new B05 tab, key `records`, label FX records / 환율 운영 기록 / سجلات الصرف, appended after the four existing preview tabs so their defaults and saved browser drafts are unchanged. Inside it, a section navigation of six views. The tab is live only with a signed-in service session; otherwise the reads answer `unauthenticated` and the screen says to sign in again.
2. **H2 without a server change.** The client joins the document's `fx.snapshot` with the snapshot read and selects the entry with kind `rate`, purpose `billing`, source `fx.source_currency`, target the document currency and the document's customer. Exactly one match shows the applied rate; several matches (two contracts or dates of one customer in one snapshot) show a qualified sentence and no rate; no match shows an alert not to confirm. The rate is never guessed.
3. **H2 for non-administrators.** The document context is view_cost; the snapshot read is administer_installation. A reader without the latter sees the converted amounts and a sentence that the applied rate is shown to installation administrators, never the rate.
4. **P4.** The postings read already gives one source, billing and books currency per intent. The screen labels each line amount column and cell with its currency (`Source amount (USD)`, `Billing amount (KRW)`, `Books amount (EUR)`). The bound is the documented reuse of `fx_snapshots`, stated under the postings list.
5. **Exact amounts.** Every amount, rate and difference is the server's string. The UI concatenates currency and string; no number parsing, rounding or arithmetic. The document reader validates the new members with a decimal-string pattern (sign allowed for differences and credits; `-0`, exponents and numbers refused) and requires `fx.total` to equal the header total, as the server guarantees.
6. **Fail closed.** A malformed `fx` member, a missing converted row member or converted members on an unconverted row refuse the whole context, as the existing reader does for any other member.

## 4. Screens and information architecture

B05 → FX records (`B05:records`):

| Item ID | View | Content |
| --- | --- | --- |
| `B05:records:intro:rights` | All | Lead and rights sentence before any content: read-only, installation administrators, changes need a second person and are not on this screen yet |
| `B05:records:view:overview` | Status and settings | Journal state and usage, provider, owner decisions with the R26 consequence, rate-date time zone (`UTC±hh:mm`), amount rounding increment per currency, journal usage in MiB, workspace counts that open their views; a stopped journal shows an alert with the operator action |
| `B05:records:view:rates` | Exchange rates | Paged keys: pair, rate date, source and series, latest rate as `unit BASE = value QUOTE`, state, revision count; Open shows revisions (rate, state, origin and evidence, recorder and time, approval, the R22 deviation reference) and the key's fetch attempts |
| `B05:records:view:fetches` | Rate fetches | Paged keys: pair, date, source, latest outcome with value, failure, attempts, time |
| `B05:records:view:policies` | Rate policies | Paged policies: id, applies to (level and key), purpose, pair, versions, latest version; Open shows every version (effective date, method, spread, fee, rate rounding, rounding unit, amount rounding, state with request, approval or withdrawal, digest prefix) |
| `B05:records:view:snapshots` | Rate snapshots | Paged snapshots: id, state, digest prefix; Open shows state, preparer, release, withdrawal, held count, recheck job or the `recheck_not_running` hold with the operator action, changed needs, the per-need rate table and bound charges with their labels |
| `B05:records:view:postings` | Accounting postings | Note that nothing is sent and what the rounding difference is; the `fx_snapshots` bound; paged intents: document, currency chain, billing total, books total, rounding difference, snapshot, state; Open shows candidate, snapshot, need and the lines with currency-labelled amounts |

B09 → Approval inbox → document evidence form (`B09:documents:fx`): after the header facts, a Currency conversion block in three runs: (a) the calculation Rated total (source currency) → Converted amounts + Conversion fees = Billed total, the total in strong weight; (b) the line rounding differences of amounts and fees with their meaning and "No action is needed."; (c) the snapshot and use; then Applied rate (sales rate, quoted rate, rate date used, policy and version, amount rounding). Each converted line shows its rated amount and Converted + Fee = Line amount.

Layout: full viewport width; tables in the shared `data-table row-list` with `data-label` for narrow screens; facts in an auto-fit grid. The current view is marked by `aria-current`, weight and underline and written to `?fx=` so deep links and Back work; the open row carries `aria-current="true"`; amount, rate and count columns are right-aligned, never wrap and are sized by a `colgroup`; separators are the neutral section border; no colored border or accent strip. IDs, dates, codes, rates and amounts are `bdi dir="ltr"`; Arabic is RTL.

## 5. States and refusal mapping

| Read answer | Problem | Next action shown |
| --- | --- | --- |
| 401 `unauthenticated`, 403 `csrf_refused` | signed_out | Sign in again, then reopen |
| 403 `permission_denied` | denied | Whole-screen Denied state: only installation administrators; ask one for access |
| 404 `unsupported_command` | not_found | Return to the list and open another item |
| 422 `invalid_request` | invalid | Reload the list from the start |
| 503 `dependency_unavailable` | stopped | Open Status and settings; if stopped, an operator checks storage and restarts |
| 503 `authority_unavailable` | authority | Try again in a moment |
| 429 | limited | Wait a minute, then try again |
| Network or other | unavailable | Try again; then check Status and settings |

Loading, empty (`No items are shown.`), count (`{n} shown; more may exist` / `end of list`) and load-more failure reuse the O01 pager and wording. The refusal code is shown in LTR beside the sentence. Snapshot `recheck_pending` with a live task names the job and its state; with the hold it asks for a restart so the job is recreated.

## 6. Copy

All copy is in `apps/console/src/modules/pricing/pages/fx-records/copy.ts` and `.../documents/FXFacts.tsx` in English, Korean and Arabic. Key terms:

| Concept | en | ko | ar |
| --- | --- | --- | --- |
| Rate snapshot | Rate snapshot | 환율 스냅샷 | لقطة الأسعار |
| Sales rate | Sales rate (with spread) | 판매 환율(스프레드 포함) | سعر البيع (مع الهامش) |
| Quoted rate | Quoted rate | 고시 환율 | السعر المعلن |
| Posting intent | Accounting posting intents | 회계 전기 의도 | قصود القيود المحاسبية |
| Amount rounding increment (`quantum`, glossary amount-quantum) | Amount rounding increment | 금액 처리 단위 | وحدة تقريب المبلغ |
| Line rounding difference (COM08 `*_difference`, new glossary entry) | Line rounding difference | 행 반올림 차이 | فرق تقريب البنود |
| Conversion request (`need`, new glossary entry) | Conversion request | 환산 요청 | طلب التحويل |

Korean and Arabic are AI drafts; technical-writing and native-language review are pending (`product-terminology.md`).

## 7. Professional references

| Source | Observed pattern | Adopted | Rejected |
| --- | --- | --- | --- |
| Oracle Fusion, Currency Rates Manager opened by Manage Daily Rates ([docs](https://docs.oracle.com/en/cloud/saas/financials/24d/faigl/how-daily-rate-import-data-is-processed.html)) | A daily rate is keyed by currency pair, conversion date and rate type; import validation errors are reviewed per row | Rates listed by pair, date and source/series; outcomes per key | Spreadsheet import on the screen |
| SAP S/4HANA Currency Exchange Rates (F3616) ([course](https://learning.sap.com/courses/customizing-core-settings-in-financial-accounting-in-sap-s4hana/identifying-the-basic-functionality-of-currency-keys-and-exchange-rate-types)) | Rates per rate type with a valid-from date; a list with a per-pair detail | List then detail of one key with its history | Inline editing in the list |
| Oracle, conversion rates and rate types for invoices in multiple currencies ([docs](https://docs.oracle.com/en/cloud/saas/financials/24d/fajvi/set-up-conversion-rates-and-rate-types-to-create-invoices-in-multiple-currencies.html)) | The invoice keeps the conversion rate, date and type it used | The document shows the applied rate, date used and policy beside the converted amounts | — |

Sources were found by web search on 2026-12-06; page layouts were not inspected in a running product.

## 8. Tests

`npm test` in `apps/console` adds:

- `fx-records/model.test.ts`: every read refusal maps to one problem with distinct en, ko and ar next actions; the applied-rate selection (one, several, none, ignoring accounting, held and other-pair entries); posting amounts with their currencies; offset, quanta and view helpers.
- `fx-records/api.test.ts`: paths and encoding, no `workspace` parameter; decimal strings preserved; malformed members read as empty.
- `fx-records/render.test.tsx`: the rights sentence before the navigation; the owner-decision and stopped-journal sentences; P4 labels; a refusal with its next action and code; H2 facts in three locales; the rate withheld for a non-administrator, a failed read and an ambiguous snapshot; a converted line.
- `documents/fx.test.ts`: the `fx` header accepted exactly and eight malformed variants refused; converted rows need their members and unconverted rows may not carry them; a converted context loads.

## 9. Residuals and conditions

| No. | Item | Owner of the next step |
| --- | --- | --- |
| S1 | Closed in 10b: B09 reads `fx.rate` first and keeps the snapshot pick as a fallback. Original note: H2 is met by a client join; the server header does not name the conversion request. HYB-481 step 6 (not merged) adds an `fx.rate` header member when every line shares one rate. Once it merges, B09 reads `fx.rate` first, which also serves view_cost readers, and keeps the snapshot pick only as a fallback. 10a does not depend on it. | HYB-481 step 6, then a B09 follow-up |
| S2 | Command screens, the calendar view and settings changes | Done in 10b, except `fx.posting_record` (S6) |
| S6 | `fx.posting_record` has no form; postings are recorded by the issuance flow and the brief did not list it | A later step if the owner wants a manual form |
| S7 | Closed in 10c (section 13). Original note: the policy and snapshot reads expose `request.requester` but not the approval request state, so the approver and activator both see their buttons until the server answers; the server refuses activation or release before approval with `prerequisite_failed` and the screen says to obtain approval first | Server read follow-up |
| S8 | FX commands declare no `x-reasons`, so `prerequisite_failed` carries no reason (for example `requester_revoked`); the screen gives one next action per command group that names the possible causes | Server follow-up if finer reasons are wanted |
| S9 | The calendar view opens one calendar by ID; there is no calendar list read | Server read follow-up |
| S10 | Weekend days, holidays, conversion requests, currency pairs and amount rounding increments are typed as comma-separated text with format hints; structured editors (weekday checkboxes, date and row pickers) would remove format errors | A later console step |
| S11 | Closed in 10c (section 13). Original note: no read returns the current rate feed setting, so the feed form says it replaces the current setting but cannot show it | Server read follow-up |
| S3 | `ui-designer` composition, rendered review in en, ko and ar at desktop and mobile, and owner screen acceptance | 10c and the owner |
| S4 | Technical-writing and native-language review of the new copy | TW |
| S5 | Screen-review items for `B05:records:*` and `B09:documents:fx` are not yet in a screen specification | 10c |

## 10. ui-designer review outcome

The `ui-designer` reviewed `c6942421` (source, no render) and returned CHANGES REQUIRED. All findings were corrected in one pass, amended into the step 10a commit:

| Finding | Class | Resolution |
| --- | --- | --- |
| Amount, rate and count cells right-aligned and unwrapped; per-column descriptor; `colgroup` | Blocking | Fixed: `Col {label, num, col, ltr}` and a shared `Table` in `parts.tsx`; `cell-num` on th and td; `col-amount` 20ch, `col-date`, `col-state`, `col-count`; `.fx-table .cell-num .cell-id` nowrap |
| B09 totals relationship | Blocking | Fixed: three runs separated by `--space-16`; ordered calculation with the billed total in strong weight; "Converted + Fee = Line amount" per line |
| Glossary conflict on rounding unit and difference | Blocking | Fixed: Amount rounding increment / 금액 처리 단위; new glossary entry line-rounding-difference (행 반올림 차이 / فرق تقريب البنود) used for the COM08 differences; table in section 6 updated |
| Several-rates case | Non-blocking | Fixed: "Compare them before confirming" and `role="status"`; Korean sales rate 판매 환율(스프레드 포함) |
| Need, Accounting postings terms | Non-blocking | Fixed: Conversion request / 환산 요청 / طلب التحويل (new glossary entry); Accounting posting intents / قصود القيود المحاسبية to match 회계 전기 의도 |
| Open row `aria-current` | Non-blocking | Fixed on rates, policies, snapshots and postings |
| Navigation selector and target size | Non-blocking | Fixed: `.fx-screen .fx-nav button`, `min-block-size: 44px` |
| Deep links | Non-blocking | Fixed: the view is written to `?fx=` and read back from the route |
| Status view | Non-blocking | Fixed: usage in MiB, counts open their views (calendars stay text until the calendar view in 10b), stopped alert has a strong lead line |
| Empty states | Non-blocking | Fixed: one sentence per view with a next action |
| Arabic arrow direction | Non-blocking | Fixed: the Arabic header uses → and is isolated LTR like the cell |

The glossary entries are AI-drafted; the Korean and Arabic terms were not researched against external regional sources in this pass and stay pending TW and native-language review. Rendered review in en, ko and ar at desktop and mobile, the `ui-designer` re-review of these corrections and owner screen acceptance remain open.

## Re-review outcome

- **Scope:** bounded ui-designer re-review of commit bf9c5092.
- **Outcome:** PASS. The three blocking findings and all ten non-blocking findings are fixed.
- **Root follow-up:** the count links are scoped as `.fx-screen .fx-link`, so the shared button style no longer overrides them. Focus moves to the view heading after a view change. The unused generic empty sentence is removed.
- **Open:**
  - technical-writing review of the Korean term family: 행 반올림 차이 versus 행별 금액 처리 차이;
  - native-language review of the KO and AR copy;
  - rendered checks;
  - owner screen acceptance.

## 11. Step 10b, the FX command screens

**Scope.** 23 of the 24 `fx.*` commands from `fxcommands.go`, each sent through the shared `CommandPanel` with target `fx`, a rationale and step-up handled by the client. The expected revision is read from `GET /installation`, which every signed-in session may read; the FX reads do not return a revision.

| Place | Commands |
| --- | --- |
| Exchange rates | Record a rate (new key, with Insert example); in a rate detail, record the next revision, approve, void, approve the void |
| Rate policies | New policy or version; in a policy detail, the latest version's request approval, approve, reject, activate and withdraw, then record the next version with the attributes prefilled |
| Rate snapshots | Prepare (conversion requests with Insert example); in a snapshot detail, check, request approval, approve, reject, release and withdraw |
| Business-day calendars (new view) | Open by ID; revision table; record the next revision; approve the latest |
| Status and settings | Amount rounding increments, rate day offset, rate feed configure and fetch now |

**Decisions.**

- Every action block states the rights it needs before its buttons. An action that the current user may not take because they authored, recorded, prepared or requested the record stays visible with `aria-disabled` and `aria-describedby` naming the second-person rule.
- The proposer's request note says a second person with Approve FX changes approves and someone other than the proposer activates or releases. The approver sees the full version or snapshot values, the author and requester and the full fingerprint above the panel, read-only, before and during confirmation; approval is bound to that digest.
- The rate method and purpose are chosen before the policy form because they decide its fields. Fields follow `validVersion`: fixed asks unit, value, evidence and direct or inverse construction; dated and monthly average ask source, series, construction, pivot, rule or month and averaging, and calendar; ended and default allowed ask nothing more. An accounting purpose fixes spread and fee at 0 instead of asking.
- Insert example values come from accepted server test fixtures: `fxManual`, `fxCalendarFields`, `fxPolicyFields`, `fxBillingNeed`, the feed plan in `fxfetch_test.go`, and the quanta and offset tests. They replace the draft and are labelled as examples.
- Client checks mirror the server where it is cheap (dates, currency codes, positive decimals, unit and quantum sets, weekend, holidays, needs, pairs, quanta and offset ranges); the server remains authoritative.
- B09 reads `fx.rate` from the document context first. The header parser accepts an optional `rate` member with its exact 13 keys, integer version and unit and exact decimal rates; without it, B09 keeps the 10a snapshot pick.
- The calendars count on the status view is now a link to the calendar view.

**Refusal mapping.** Every code maps to a next action in en, ko and ar; `prerequisite_failed` and `self_approval_denied` are worded per group (rate, calendar, policy, snapshot, feed, settings).

| Code | Next action |
| --- | --- |
| self_approval_denied | A second person with the named right approves; someone else activates or releases |
| evidence_stale | Reopen the record; the requester asks again; the form closes for resend |
| revision_conflict | Reopen and use the next revision or version number |
| prerequisite_failed | Per group: deviation or limit for rates; approval missing, requester lost the right or no approval rule for policies; mixed or unapproved feed, journal room or approval missing for snapshots; no provider for the feed |
| invalid_stage | Reopen to see the state |
| invalid_request | Check values; fields the server names are marked |
| permission_denied | Names the right to ask for |
| unsupported_capability | Release is off while the provider is off or owner decisions are pending (R26) |
| limit_exceeded, not_found, dependency_unavailable, rate_limited | Fewer items; reopen the list; check Status and settings; wait and resend |

**Tests.** `command-model.test.ts` checks the rights of all 24 commands against the server map, every refusal code in every group and language, the second-person gates for policies, snapshots, rates and calendars, and the field rules against the server fixtures. `actions.test.tsx` checks the proposer's explained, not removed, buttons, the approver's read-only values, the release note, the accounting policy shape, settings with rights first, the calendars link, and B09 reading `fx.rate`. `fx.test.ts` adds the `rate` member and five malformed variants.

**Open.** `ui-designer` review of 10b, rendered checks, technical-writing and native-language review of the new copy, and owner screen acceptance.

## 12. 10b ui-designer review outcome

The `ui-designer` reviewed `48cccefb` (source, no render) and returned CHANGES REQUIRED. All findings were corrected in one pass and amended into the step 10b commit.

| Finding | Class | Resolution |
| --- | --- | --- |
| Raw spacing values in `fx-records.css`; Open button aligned to the hint | Blocking | Fixed: `--space-12`, `--space-16` and `--space-24`; the lookup puts input and Open in one row and the hint below |
| Withdrawals not marked destructive; void had the generic draft note | Blocking | Fixed: `fx.policy_withdraw` and `fx.snapshot_withdraw` added to the shared `destructive` set; a void note in en, ko and ar |
| Accounting hint | Blocking | Fixed: "Accounting rates use no spread and no fee; both are recorded as 0." in three languages |
| Terminology | Blocking | Fixed: "Rate date time zone" for the overview and the command, the field labelled "(minutes from UTC)"; Arabic وحدة تقريب المبلغ; Korean 환율 제공기관; Arabic نوع المصدر |
| Buttons grouped by right | Non-blocking | Fixed: each group starts with its right; withdrawal is the last group |
| Next-version block | Non-blocking | Fixed: own heading "Record the next version"; method and values start from the latest version; policy, scope, pair and purpose are fixed and shown as facts |
| Approver notes | Non-blocking | Fixed: rate, void and calendar approval notes; void approval shows who voided, the reason and when |
| Disabled buttons | Non-blocking | Fixed: `--text-muted` at full opacity |
| Activate gated on `Version.approval` | Non-blocking | Deviation: the server fills `approval` only when activation executes, so it cannot gate activation; S7 stays |
| Current rate feed | Non-blocking | Partial: no read returns the feed setting (S11); the form says setting it replaces the current feed. "Wakes" removed from the fetch note |
| Calendar view | Non-blocking | Fixed: "Evidence reference" column, weekday names, Close on the not-found section; structured editors recorded as S10 |
| "check column" wording | Non-blocking | Fixed: "Deviation check column" / 편차 확인 열 / عمود فحص الانحراف |
| Korean first person in the self reason | Non-blocking | Fixed: the reasons name the author, requester or preparer instead of 내가 |

Open: rendered checks, technical-writing and native-language review of the new copy, and owner screen acceptance.

## 13. 10b re-review outcome

- **Scope:** bounded ui-designer re-review of commit fd02813c.
- **Outcome:** PASS. All four blocking findings and the non-blocking items are fixed.
- **Accepted deviations:** S7 and S11. Both need a server read follow-up.
- **Root follow-up fix:** the next-version form now remounts when the latest version changes, so its method is prefilled from the current version.
- **Still open:**
  - S10 structured editors;
  - rendered checks;
  - native-language and technical-writing review;
  - owner screen acceptance.

## 14. Step 10c, approval state and feed reads

**Facts.**

- The approval request state lives in the approvals store, read by `RequestOf` (`modules/approvals/requests.go:127`, `RequestView` at `modules/approvals/types.go:184`: state, requester, written time, decisions with actor, verdict, reason and time). The FX record keeps only the request reference (`fx.Requested`, `modules/fx/types.go:218`).
- The commands load that request with `fxLoad` (`apps/api/server/fxapproval.go:138`) and require `current()` (`fxapproval.go:155`): the request's stage, target, author, single digest and currency must match the record. Activation and release (`fxExecute`, `fxapproval.go:225`) also need the state `approved`.
- `Version.approval` is written only when activation executes (`fxapproval.go:301`), so it cannot gate Activate.
- The approvals store does not survive a restart (`TestAPendingFXRequestLostAtRestartIsResetByTheNextRequest`); the FX record still names the request.
- The feed setting is held per workspace and read by `Registry.Plan` (`modules/fx/feed.go:61`).

**Contract.** Reads only; no command, field or code changes. The routes and the `administer_installation` admission of the sibling FX reads are unchanged, and the scope stays the session workspace.

| Read | Added member |
| --- | --- |
| `GET /fx/policies/{id}` | Each version has `approval_request`: `null` when none was requested, else `request`, `state`, `current`, `requester`, `requested_at` and `decisions` (`actor`, `verdict`, `reason`, `at`, in decision order). `state` is the approvals store's state; it is `not_found` with `current` false when the store no longer holds the request, and `unavailable` with `current` false when the server runs without an approvals store. `current` is the same check the commands use |
| `GET /fx/snapshots/{id}` | `approval_request` with the same shape, bound to the content digest, preparer and target currency |
| `GET /fx/status` | `feed`: `source`, `series`, `calendar`, `pairs` of the session workspace, or `null` |

The three descriptions in `fxReadPaths` state these members; `openapi.go` is unchanged.

**Console.**

- Approve and Reject show only for a pending, current request.
- Activate and Release are enabled only for an approved, current request. While the request is pending they stay visible, disabled, with "Activation (Release) opens after a second person approves this request".
- A rejected, withdrawn, superseded, lost or unavailable request offers Request approval again. The server accepts a new request for the same unchanged version or snapshot after a rejection (`fxRequest`, `fxapproval.go:175-186`; `TestARejectedFXRequestIsResetByTheNextRequest`), so the rejected state says so: "Rejected. You can request approval again for this same version, or record a corrected version and request approval for it" (snapshot: "same snapshot", "prepare a corrected snapshot").
- A pending or approved request that is no longer current offers Request approval only to its requester. Anyone else sees the button disabled with "Another person's approval request is still open for this record, so only that person can request approval again", matching the server's `invalid_stage` refusal for a non-requester.
- The action facts give the full approval state, split by group ("Approved; ready to activate" for a policy, "Approved; ready to release" for a snapshot), and a Decisions fact with one line per decision: actor, verdict, reason label and the time, with actor and time LTR-isolated.
- The version table shows only a short state, such as "Rejected" or "Approved by bob"; instructions stay in the action facts.
- `unavailable` reads "Approval state unavailable: this server runs without an approvals store. Check Status and settings."
- The status view shows a "Current feed" heading with "Rate source and series", calendar and pairs, or says that none is set.
- The feed form starts from the current feed and says that setting it replaces the feed shown.
- The S7 and S11 workaround sentences are removed.

**Tests.** `fxapprovalread_test.go`:

- policy read: none, pending, approved and activated;
- rejection, and a request lost at restart;
- `unavailable` without an approvals store;
- `current` false for each of six changed subject parts;
- snapshot read before release;
- status feed: none, another workspace's feed not shown, the own feed, member refused;
- byte-identical repeated reads;
- the OpenAPI descriptions, admission and codes pinned.

Console tests cover the gates for every request state including the requester-only re-request, the parser, the decision lines, the group-split and rejected copy, the short table state, the feed heading and label, and Activate for the approved and the self cases.

## 15. Step 10c review outcome

- **Scope:** commit 32b71ff7, server reads for the approval request state and the current feed, and the console gating that uses them.
- **Server independent review:** PASS. Non-blocking items:
  - R1, a pending or approved request that is no longer current offered Request approval to anyone: fixed in the console; only the requester is offered it, others see the reason.
  - R2 (accepted residual): a requester whose pending request was made under an older FX limit amount cannot re-request from the console, although the server would accept it. Only an existing request is refreshed, so no valid action is hidden.
  - R3, a missing approvals store read as `not_found`: fixed; the read reports `unavailable`, stated in the OpenAPI description and the console copy, and tested.
  - R4 (documented): in the snapshot view `recheck` is omitted when empty, while `approval_request` is always present and `null` when nothing was requested. The difference is documented and intended.
  - R5, console typecheck, test and build: run for this pass.
- **ui-designer review:** changes requested.
  - Blocking, the rejection reason was not shown: fixed; each decision shows actor, verdict, reason label and an isolated time. The rejected copy says that the same version can be requested again, since the server allows it.
  - Non-blocking, all fixed: approved split by group; short state in the version table with instructions kept in the action facts; "Current feed" heading with "Rate source and series"; the duplicate section 13 heading renumbered.
- **Still open:** rendered checks, native-language and technical-writing review of the new copy, and owner screen acceptance.

**Step 10c bounded re-review.** The ui-designer re-review of 1b35aa32 passed. Root followed up on one minor point: the stale-request note now says that the requester asks for approval again, because other people see that button disabled. One residual stays open: when the approvals store is unavailable, Request approval stays enabled. The server refuses it, so no wrong action can succeed.
