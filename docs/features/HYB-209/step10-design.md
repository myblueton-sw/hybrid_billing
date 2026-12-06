---
type: Design
title: HYB-209 step 10a, the FX read screens and the converted document facts
description: Designs and records the first part of step 10, read-only FX records under B05 (status and settings, rates, fetches, policies, snapshots and accounting postings) and the conversion facts with the applied rate in the B09 document context; carries the 9d H2 and 9c P4 conditions and leaves the command screens to step 10b.
status: draft
ticket: HYB-209
updated: 2026-12-06
tags: [HYB-209, W-18, fx, B05, B09]
sources:
  - resource: design.md
  - resource: review.md
  - resource: ../../../apps/api/server/fxreads.go
  - resource: ../../../apps/api/server/fxrecheck.go
  - resource: ../../../apps/api/server/fxposting.go
  - resource: ../../../apps/api/server/fxdocument.go
  - resource: ../../../apps/api/server/financialdocumentcontext.go
  - resource: ../../../.agents/rules/service-screen-style.md
  - resource: ../../../.agents/rules/usability.md
  - resource: ../../ui/terminology/product-glossary.md
---

# HYB-209 step 10a design

## 1. Scope and split

Design 7.6 asks step 10 for screens of observations with fetch outcomes, calendars, policy versions, snapshots with per-line rates, stale state and re-approval, and posting intents. Read screens, command forms for 24 FX commands and the B05, B08 and O03 specifications together exceed the ~1,500 changed-line bound, so step 10 is split:

| Part | Content | State |
| --- | --- | --- |
| 10a (this change) | Read-only FX records under B05; the conversion facts and applied rate in the B09 document context | Implemented |
| 10b | Command forms: observation record, approve and void; calendar record and approve; feed configure and run; policy record, request, approve, reject, activate and withdraw; snapshot prepare, request, approve, reject, release, check and withdraw; posting record; quanta and offset settings; the calendar read view | Not started |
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
| S1 | H2 is met by a client join; the server header does not name the conversion request. HYB-481 step 6 (not merged) adds an `fx.rate` header member when every line shares one rate. Once it merges, B09 reads `fx.rate` first, which also serves view_cost readers, and keeps the snapshot pick only as a fallback. 10a does not depend on it. | HYB-481 step 6, then a B09 follow-up |
| S2 | Command screens, the calendar view and settings changes | 10b |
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
