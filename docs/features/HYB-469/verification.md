---
type: VerificationRecord
title: HYB-469 verification
description: Records the checks actually run for each HYB-469 step. Step 4f (shared table classes and labelled row lists on B04–B09 and P01, a shared leading status word, a shared card-list rule, Technical reference after sentences with unknown codes, whole-page denial on O01–O03, the lone breadcrumb, the U02 snapshot note and not-connected wording) passed unit tests, typecheck, build and the browser QA listed in its section, with pre-existing QA failures and reader stalls recorded; a correction pass for the design review FIX and code review notes (header word breaks, B04 picker, sentence-reference placement, O03 per-source denial, tests and a capture script) followed; its remaining parts are listed for 4g. Step 4e (recheck behaviour, whole-page denial chrome, page purposes for every screen, sample notes in About this data, drawer identity, compact U01 rows, closed U02 filters on phones, plain codes, unused denial copy) passed unit tests, typecheck, build and the browser QA listed in its section. Step 4d (compact mobile row lists with show-more, row-list table roles, one denied pattern, plain wording for internal codes, a header data-source badge with page purposes, the connections empty state and the 320 px header) passed unit tests, typecheck, build and the browser QA listed in its section. Step 4 (first part: header rows, U02 boxes, converged page boxes, denied states, one dialog backdrop, page primaries, destructive confirmations) passed unit tests, typecheck, build, artifact verification and the design check; its remaining parts are listed. Step 3 (shared table, box, notice and state rules, white canvas and the step 1 and step 2 carry-forwards) and its correction pass passed unit tests, typecheck, build, artifact verification and the design check. Step 3a (signed-out and session-ended states) passed unit tests, typecheck, build, artifact verification and the design check after one correction pass on the design and code review findings. Step 1 (shared tokens) passed unit tests with the new style guard, typecheck, build, artifact verification and the design check. Step 2 (one page header with a review cluster, one tab style, header session cluster) passed unit tests, typecheck, build, artifact verification and the design check. Rendered captures, reviews and owner screen verification are pending.
status: draft
ticket: HYB-469
updated: 2026-12-03
tags: [HYB-469, console]
sources:
  - resource: plan.md
---

# HYB-469 verification

## Step 4f: shared tables, status words, card lists, sentence references and whole-page denial

Run in `/private/tmp/hyb4694f` on branch `feat/HYB-469-step4f` from `e6425b36` (4a–4e merged; `origin/main` has since moved to `5c7db623`, so the branch needs a rebase before its PR), on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages (without `.vite` and `.vite-temp`) for the runs, then removed.

### Changes

- **Shared table rules** (`shared/table/table.css`). Row headers in a `.data-table` or `.row-list` body are on the base surface with a divider rule, body size, top-aligned; their `small` and `.cell-secondary` lines are regular weight. Header cells break only between words (`overflow-wrap: normal`, `word-break: keep-all`), and the `.work-domain` and remaining-screen `overflow-wrap: anywhere` rules now reach body cells only. A `.data-table` header with `.cell-num` may wrap. A `.data-table` caption is 14/20 muted at the start.
- **B04 sales pricing.** The source-row picker, the calculation trace and the comparison move to `table-wrap` with `data-table row-list` (the trace is `row-list` with automatic layout because its scaled integers do not wrap), shared column classes, the source row as the row header, `cell-num` on quantities and amounts, and the evidence row as a `data-row-detail` row. About 140 lines of page table CSS are removed, including the page's own mobile card layout.
- **B05 FX and rounding.** The source-row picker and the comparison move to the same rules; the page's two mobile layouts (at 800 px and 640 px) are removed. The exact trace keeps its horizontal scroll and its own rules, now scoped to `table:not(.row-list)`.
- **B06 commitments.** The source totals, the commitment groups and the status partition move to the shared rules. The "Inspect group" button moves under the commitment ID in the row header, and the duplicate "All columns — scroll horizontally" table shown only on phones is removed; on phones the groups table is now a labelled row list.
- **B07 marketplace and B08 billing runs.** The full-column tables sit in `table-wrap` (B08 with `data-table` and shared column classes; B07 with `data-table` kept at automatic layout because fixed columns clipped its charge start and evidence cells), a row header, `cell-num` and `aria-current` instead of a `.selected` class; their page table CSS is removed. The phone card lists stay (see deviations). The QA scripts select `td.cell-num` instead of `td.money`.
- **B09 approvals.** The full-column request table uses `table-wrap` and `data-table` with nine shared column classes; the 1,500 px minimum and the sticky first column stay inside its region. The draft lines (`b09-draft-line-cards` plus a separate table) and the result reference context (a table plus `b09-results-reference-blocks`) are each one labelled row list.
- **P01 installation.** Releases, allowed destinations and diagnostic reports use `table-wrap` with `data-table row-list`, shared column classes and a row header; the percentage column classes and the page's mobile label rules are removed. The `.work-domain` table rules (including a 112 px cell height that leaked into every live screen under `.work-domain`) are scoped to the work-domain table region they were written for.
- **Leading status words** (`shared/state-view/StatusWord.tsx`). `StatusWord` renders a strong word and a colon from one vocabulary: Blocked, Needs action, Failed, Not connected, Note (en/ko/ar). Applied to the S01 connection failure, the S05 "Select evidence" and "Evidence unavailable" notices, the B01 "Source unavailable" and "Check the draft" notices and the S06 input-review read failure (Blocked when the read was refused). Tested in `status-word.test.tsx`.
- **Card lists.** `.card-list` in `shared/boxes.css`: a wrapping grid of panel boxes (container border, padding 16, base fill, `aria-current` on the active surface). O03 field cards use it; their page rules are removed.
- **Technical reference after a sentence** (`SentenceRef` in `shared/state-view/TechnicalRef.tsx`). P02's change kind, signer sentence and storage text (`StorageText`) and P04's counted population (`PopulationNote`) and decision record now say "Unknown" in the sentence and put the code in a closed Technical reference after it, instead of "Unknown (code)".
- **Screen IDs in copy.** B03, B04, B08, B09 and S06 inside sentences on B05, B06 and S02 are replaced by the screen names ("Allocation policies", "Sales pricing policies", "Billing runs and comparison", "Approvals", "Reconciliation and input publication"). B06's "Unconnected" becomes "Not connected".
- **Whole-page denial on O01–O03.** Every O01, O02 and O03 tab renders through the live component that returns the denied state before any tab-specific content, so their `Denied` now hides the tab bar and Related work. O03 tracks a denial per source (list, selected contract, command) and shows the page again only when no source still holds one; a recheck clears the command denial and rereads both. `denied-screens.test.ts` now lists O01–O03. M01–M03 keep their tabs: M01 revocation jobs read through their own denied state, and M02 (all tabs except policies) and M03 (roles, support) have tabs without the denied read.
- **Breadcrumb.** A breadcrumb whose only remaining crumb equals the page title is not shown, and its navigation (with the developer ID) is not rendered then. Tested.
- **U02.** "Synthetic fixed snapshot … UTC" moves from the view row into About this data.
- **Wording.** B11 "Credit and inquiry service unconnected" → "… not connected"; the B11 empty response says "The service is connected and returned no records for the current view and filter." B08 and B11 purposes state that running calculations and recording adjustments need a service that is not connected.
- **Not changed.** Amount values and precision (HYB-472), Overview and approvals structure (HYB-470/471), `tokens.css`, Go, permissions and API contracts.

### Measurements

Page height / visible table heights (px), EN and AR, 1440 and 390, collected-FOCUS reader; before = `dist4694e` (`e6425b36`), after = `dist4694f`:

| Screen | Before | After |
| --- | --- | --- |
| B04 `#/rates` EN 1440 | 1,789 / 451 | 1,884 / 544 |
| B04 EN 390 | 3,729 / 1,077 | 3,601 / 948 |
| B04 AR 390 | 3,752 / 1,095 | 3,609 / 951 |
| B05 `#/exchange-rates` EN 1440 | 3,060 / 371 | 3,033 / 343 |
| B05 EN 390 | 5,204 / 1,128 | 5,009 / 912 |
| B05 AR 390 | 5,198 / 1,155 | 4,839 / 795 |
| B06 `#/commitments` EN 1440 | 2,066 / 185, 628 | 1,930 / 178, 494 |
| B06 EN 390 | 3,487 / 704, 978, 628 (+402 px sideways scroll) | 2,906 / 388, 755 |
| B06 AR 390 | 3,479 / 706, 1,002, 666 | 2,893 / 370, 794 |
| B07 `#/marketplace` EN 1440 | 1,782 / 196 | 1,803 / 215 |
| B08 `#/billing-runs?view=inputs` EN 1440 | 3,543 / 1,829 | 2,379 / 1,639 (in the 640 px table region) |
| B08 EN 390 | 11,302 | 11,326 (cards unchanged) |

P01 with a fixture installation read (two releases, two destinations, two reports; `/api/v1/session` and `/api/v1/installation` routed in Playwright):

| P01 | Before | After |
| --- | --- | --- |
| Plan EN 390: page / releases | 3,562 / 1,145 | 2,939 / 521 |
| Diagnostics EN 390: page / destinations / reports | 2,764 / 618 / 1,022 | 2,060 / 346 / 589 |
| Plan EN 1440: releases | 219 | 245 |
| Diagnostics EN 1440: destinations / reports | 163 / 304 | 147 / 280 |

No document overflow in any variant; no table region scrolls sideways at 390 px.

### Deviations

- **B04 picker** (corrected in the correction pass below): the first pass made the page 95 px taller at 1440; after the correction it is 34 px shorter than the base bundle on the same stack.
- **B07 and B08 keep their phone card lists** with the full table behind a disclosure; turning them into one row list (as B06 and B09 drafts now are) changes their QA flow and is listed for 4g. B08 at 1440 px now scrolls inside the shared 640 px table region (25 rows per page, bounded).
- **B01 and B03 tables are not migrated.** B01's table holds an editor row per selected item; B03 is the FIX-accepted screen (`B03:table:recipient-manifest`) and changing its tables needs the acceptance note. Both are listed for 4g.
- **Status words cover a first set of seven notices**, not the about 170 state notices. The rest need a per-notice meaning check; headings that already start with the state ("Not connected in this build.", "Credit and inquiry service not connected") do not get a second word.
- **Card lists.** Only O03 moved; `receipt-card` (an S03 phone replacement for its table, best turned into a row list) and `entry-card` (sign-in shell) are listed for 4g. The B09 draft-line cards were removed in favour of one row list.
- **M01–M03 keep their tab bar** on denial, for the reasons above.
- **The `.work-domain` table scoping** changes cell padding (12 → shared 8 block) and removes the 112 px cell height on the live tables of O01–O03, S03 and P02–P05 that had no override; captures owed.
- **Changed lines.** 60 files, 484 insertions and 934 deletions before this record (mostly removed page table CSS), so the remaining items stop here.

### Strings for TW review

Implementer drafts, not native or TW reviewed: the status words (조치 필요 / يلزم إجراء, 실패 / تعذّر, 연결되지 않음 / غير متصل, 참고 / ملاحظة); the B08 and B11 purposes in all three languages; the B11 empty-response sentence (EN changed; KO/AR keep the earlier wording and need alignment); the screen-name sentences on B05, B06 and S02 in ko/ar; the P02 signer sentence "Signer: Unknown." (서명기: 알 수 없음. / أداة التوقيع: غير معروفة.).

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,814 tests, 1,809 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npx vite build` (after the typecheck), copied to `scratchpad/view/dist4694f` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |
| File size | largest changed file | `organizations/pages/changes/Live.tsx` 1,265 lines |

**Browser QA.** Bundle in `scratchpad/view/dist4694f`, served on port 8862 by a static server forwarding `/api/*` to the collected-FOCUS reader on port 8861 (`tools/focus_overview.py --local-operator --actor reader-company-north --port 8861 --ui-port 8860`, run with `uv run --with-requirements tools/console-service-requirements.txt python -B` from the main checkout); the base bundle `dist4694e` on port 8860 for the before measurements. Playwright from the HawkEye checkout. All processes stopped by PID afterwards.

| QA script | Result |
| --- | --- |
| `closing-qa` (U02) | PASS: 18 locale/viewport renders, filters, history, dialog focus, empty/error/revoked/unconnected |
| `overview-qa` (collected-FOCUS reader) | PASS: six locale/layout variants and the source-field terms at seven widths in three languages |
| `denied-rerender-qa` | PASS: 11 live screens, EN and AR at 1440 and 390; tab bar and Related work hidden on P01–P04 and O01–O03; recheck to a failed read clears the denial |
| `commitment-benefits-qa` (B06) | PASS (bundle before `211b0c38`) |
| `billing-runs-qa` (B08) | PASS before `211b0c38`: 36 captures, no faults (selectors updated from `td.money` to `td.cell-num` and the first row cell to `:is(th, td)`) |
| `marketplace-qa` (B07) | PASS (selectors updated to `td.cell-num`, `tbody th` font check and the row-header service field) |
| `remaining-qa` | FAIL with 162 findings, all "decorative colored borders rgb(27, 58, 92)" on L01–L03 and M01–M05 at 1440 ko; the same script against the base bundle `dist4694e` gives the same 876 checks, 714 passed and 162 findings, so it is not introduced by 4f |
| `fx-rounding-qa` (B05), `sales-pricing-qa` (B04) | FAIL at the denied-state check (`deniedShown`: no button or link inside `[data-kind=denied]`); the unchanged scripts fail at the same line against the base bundle, because the 4e denied state carries a Recheck button. Not introduced by 4f; the scripts need updating in 4g |

After `211b0c38` (B07 automatic layout; a row-header rule widened to any table directly inside `.table-wrap`, narrowed back in the correction pass), `closing-qa` and `marketplace-qa` passed again. The `commitment-benefits-qa` and `billing-runs-qa` reruns could not load data: the collected-FOCUS reader answered `/api/focus-commitments` and the B08 read with 503 after about 21 s on both the 4f and the base bundle, also after restarting the reader (the main checkout had moved to `5c7db623` meanwhile). B06 and B08 tables already carry `data-table`, so the widened rule did not change them.

The first `marketplace-qa` run found the B07 row header at 14 px and a too-narrow fixed column at 1440; B07's table now carries `data-table` with a page rule keeping the automatic layout and no fixed column classes.

### Correction pass (design review FIX and code review notes)

After the rebase onto `1c884c62`.

- **F1 header and identifier breaks.**
  - The P01 releases columns are now: Version and Upgrade from `col-state`, Key version `col-id`, Platforms `col-text`, Services and Volumes automatic. The P01 report route column is automatic.
  - Header cells take `overflow-wrap: normal` and `word-break: keep-all`. The `#content [data-remaining-screen] th` and `.work-domain th` rules that set `overflow-wrap: anywhere` on headers now apply to body cells only.
  - O03 contract list:
    - The issuance path column is 13 % (it was 9 %); buyer and payer are 12 % and 11 %; the contract column stays at 19 %.
    - At 1440, no word breaks in EN or AR (before: "Internal chargebac/k"). The KO period phrase "전까지(해당일" still breaks inside its cell.
    - At 1024, "None" breaks in the 6 % gaps column. This is listed for 4g.
  - Audit of `col-count` in the tables 4f touched:
    - B09 drafts "Tax line" → `col-state`.
    - B09 results "Line" → `col-state`.
    - B06 summary "Currency" → `col-state`.
    - Remaining `col-count` columns are numeric only: B06 rows, P01 port.
  - Rendered check with a fixture installation read (version "2026.11.0", key "sample-key-1"), measuring every word in every visible table cell:
    - P01 headers and identifiers have no mid-word breaks at 1440 EN/AR.
    - The only breaks are host names in the 390 px row list, where `overflow-wrap: anywhere` is intended.
- **B04 picker.**
  - The select column is `col-select` with a radio button per row. A text button cannot fit 48 px in three languages, and the choice is single. Each radio has an accessible name ("Select row: <service>") and a visually hidden "Select" header.
  - Other columns: source row automatic, pricing quantity `col-state`, billed cost `col-amount` with `cell-num`, evidence `col-state`.
  - Deviation: pricing quantity is `col-state`, not `col-amount`. With two `col-amount` columns the row header shrank to 188 px and the page grew to 1,872.
  - `sales-pricing-qa` selects `input[data-pricing-row]`.
  - Page height and table height (px), signed-in stack with the same data:

    | Variant | Base bundle `dist4694e` | First pass | After correction |
    | --- | --- | --- | --- |
    | 1440 EN | 1,846 / 451 | 1,872 / 476 | 1,812 / 416 |
    | 1440 AR | 1,911 / 495 | — | 1,824 / 406 |
    | 390 EN | 3,774 / 1,077 | — | 3,646 / 948 |
    | 390 AR | 3,801 / 1,095 | — | 3,658 / 951 |

  - The earlier 1,789 baseline came from the reader-only stack, which has no session header or banner, so it is not comparable.
- **Row-header rule.** Narrowed back to `.data-table` and `.row-list`, so it no longer reaches U01/U02 overview row headers. B07 carries `data-table`, with a page rule keeping its automatic layout.
- **Technical reference placement.** A `<details>` no longer sits inside phrasing content:
  - P02: the removed-module storage line is a `div` with the migration word in its own paragraph.
  - P04: `DecisionSub` renders a `div` and moved to `retention/live-format.tsx`.
  - P02: change options inside a radio label render without the reference (`plain`). The chosen change in the facts list keeps it.
- **Tests.**
  - New `sentence-ref.test.tsx`:
    - Unknown code: "Unknown", then a closed Technical reference with the code.
    - Known or empty code: no `<details>`.
    - Covers `StorageText`, `PopulationNote` and `DecisionSub`, plus `changeKnown` and the "Unknown" change word.
  - `status-word.test.tsx` asserts every lead in all three languages.
  - `denied-screens.test.ts` lists O01–O03.
  - `page-header.test.tsx` asserts that no navigation is rendered when only a developer ID would remain.
- **O03 denial per source.** List, selected contract and command denials are tracked separately. The denied state clears only when none holds a denial; a recheck clears the command denial and rereads both.
- **Info items.**
  - B06 "Inspect group" stays under the commitment ID and is described by it (`aria-describedby`).
  - The breadcrumb navigation is not rendered when the lone crumb is hidden.
  - Unused table classes removed: `b05-comparison-table`, `b06-status-table`, `b06-summary-table`, `b09-draft-table`, `b09-results-table`.
  - The B11 empty-response sentence (`history/pages/credits-cases/Inbox.tsx`) is in the TW list: the EN sentence changed; the KO/AR sentences keep the earlier wording ("a verified empty response for this view and filter, not the same as not connected").
- **Results after the correction.**
  - `npm test`: 1,818 tests, 1,813 passed, 0 failed, 5 skipped.
  - typecheck and build: PASS.
  - `verify-build`: 440 hashes, PASS.
  - Design check: PASS.
  - `git diff --check`: PASS.
  - Browser QA:

    | QA | Server | Result |
    | --- | --- | --- |
    | `denied-rerender-qa` (11 live screens, including O01–O03) | Reader-only on 8866/8867 | PASS |
    | `overview-qa` | Reader-only on 8866/8867 | PASS |
    | `marketplace-qa` | Reader-only on 8866/8867 | PASS |
    | `closing-qa` | Reader-only on 8866/8867 | PASS |

- **Reader stalls.**
  - The collected-FOCUS readers stopped answering (503 `service_unavailable` after about 21 s, or "a request ended without a complete response") after a few heavy page loads. This happened on both bundles.
  - Restarting the reader process recovered them, so the captures ran in batches with reader restarts.
  - This is an environment limitation, not a console change.

### Capture script

`scratchpad/view/capture4f-targets.mjs` is modelled on `capture4694.mjs` and uses the same activation sign-in.

- **Usage:** `node capture4f-targets.mjs $S`.
- **Environment:**
  - `CAPTURE_ONLY`: a file-name regex.
  - `CAPTURE_WAIT`: the loading wait in ms (default 60,000).
  - `CAPTURE_SETUP_ADMIN`: the account used for the O03 target.
- **Behaviour:**
  - Waits for the loading text to clear, or for a screen's loaded marker.
  - Triggers each state: a row selected, Technical reference open, unknown codes injected into GET responses, a failed read routed to 503, an empty draft saved.
  - Checks the intended state.
  - Writes EN 1440 and KO or AR 390 to `$S/shots4694k`.
- **Stack:** an own `hb-api` (8863, own data directory), readers (8864/8865) and a static server for this bundle (8862).

Captured in their intended state:

- B04 (row selected, evidence open).
- B05 (row selected).
- B06 details and utilization (group selected).
- B07 (row selected).
- B08 inputs.
- P01 plan and diagnostics.
- U01.
- U02 (About this data open, snapshot line present).
- S03 receipts.
- S01 failed read.
- S05 "Needs action" notice.
- S06 input-review failed read.
- B01 "Failed: Source unavailable" and "Needs action: Check the draft".
- P02 channels (unknown signer, reference open).
- P02 modules (a Technical reference present).
- P04 expiry (unknown population and decision, reference open).
- O01–O03, P02–P05 at 390 EN/AR: no document overflow.
- O01–O03 denied as a member: no tab bar.

Not captured in the intended state:

- **B09 drafts and results:** the sample approval reads answer "The current data could not be verified", so no draft or result can be selected.
- **O03 field cards:** issuance setup inspection is refused for the sample `admin` and `admin2` (`permission_denied`). Its QA scripts use routed fixtures.
- **P02 modules:** the capture shows a Technical reference, but not specifically the storage line of a removed module (it appears only after a module removal is chosen).

### Remaining for 4g

- Table migration: B01 cost items (with its editor rows), B03 (with the acceptance note), B10, B11, S01–S06 (S03 files is done), M01, U03/U04, I01–I04 and the finance/work domain tables; B07 and B08 phone card lists into one row list with `RowListMore`; the S03 `receipt-cards` the same way.
- `fx-rounding-qa` and `sales-pricing-qa` denied-state checks for the 4e Recheck button; the L01–L03 and M01–M05 `remaining-qa` border findings (present on the base bundle).
- Leading status words on the remaining state notices (`live-note-rule`, `service-status`, `p07-state`, `rs-state`, `ops-status`, `p05-notice`, `fin-note`, `b11-note` and the CommandPanel outcomes), each after a meaning check.
- `entry-card` onto the shared box rules.
- Whole-page denial for M01–M03 needs a per-tab denied state first (revocation jobs, the unread M02 tabs, M03 roles and support).
- O03 contract list: the KO period phrase and the 1024 px gaps column still break inside cells; the list would be better on the shared column classes.
- B09 and O03 field-card captures need fixture-backed routes (the sample stack refuses or cannot verify them).
- Screen IDs left in non-sentence places (review item IDs are not user copy and stay).
- TW: explicit per-screen tab labels, menu/title pairs, the B08 meaning in ko/ar and B11 naming (from 4e).

### Recaptures owed (root)

The capture script above produced the intended states listed there in `$S/shots4694k`; still owed are B09 draft lines and result references, the O03 field cards (both need fixture-backed routes) and the `review=1` variants. The original list:

- B04 picker at 1440 and 390 (EN, AR), a row selected and its evidence open: `#/rates?lang=en`, `#/rates?lang=ar`.
- B05 source rows and the comparison at 390: `#/exchange-rates?lang=en`, then `#/exchange-rates?lang=en&view=comparison` after keeping a baseline.
- B06 groups at 1440 (Inspect group under the ID) and as a row list at 390, utilization tab: `#/commitments?lang=en`, `#/commitments?lang=en&view=utilization`, `#/commitments?lang=ar`.
- B07 and B08 full tables at 1440 with a selected row: `#/marketplace?lang=en`, `#/billing-runs?lang=en&view=inputs`.
- B09 full request table, draft lines and result reference context at 1440 and 390 (approval services needed): `#/approvals?lang=en&view=drafts`, `#/approvals?lang=en&view=results`.
- P01 releases, destinations and reports at 1440 and 390 (installation service): `#/installation?lang=en&view=plan`, `#/installation?lang=ar&view=diagnostics`.
- O01–O03 denied as a member: no tab bar, no Related work: `#/organizations?lang=en`, `#/organization-changes?lang=en`, `#/contracts?lang=ar`.
- O01–O03, S03 and P02–P05 live tables after the `.work-domain` scoping: `#/organizations?lang=en&view=accounts`, `#/integrations?lang=en`, `#/retention?lang=en&view=expiry`.
- P02 unknown change kind, signer and storage text with Technical reference closed and open: `#/integrations?lang=en&view=modules`, `#/integrations?lang=en&view=channels`. P04 counted population and decision record: `#/retention?lang=en&view=expiry`.
- Status words: `#/cost-pools?lang=ko` with a failed source read, `#/evidence?lang=ar`, `#/connections?lang=en` with a failed read.
- O03 field cards: `#/contracts?lang=en&view=documents&part=changes` (contract selected).
- Breadcrumb hidden on a top-level screen whose crumb equals its title, e.g. `#/reports?lang=en`; U02 About this data with the snapshot line: `#/closing?lang=en`.
- B08 and B11 purposes and the B11 not-connected heading: `#/billing-runs?lang=ko`, `#/credits-cases?lang=en`.
- The same pages with `review=1` in the hash query, e.g. `#/rates?lang=en&review=1`.

### Review outcomes

- **Design (ui-designer, read-only).** FIX (F1 mid-word header breaks on P01; F2 captures missing or loading) -> bounded re-review PASS WITH NOTES on the shots4694k captures. Its one new defect, N1 (P02 fold rules caught the nested Technical reference, so an open reference kept its closed arrow and bold label), is fixed by scoping the three `.p02-fold summary` rules to `.p02-fold > summary`; the reviewer stated that this fix needs no re-review.
- **Code (independent, read-only).** PASS WITH NOTES; every note was applied in the correction pass.
- **B09 drafts and results, O03 field cards.** Accepted on fixture-only evidence: 4f only moved them onto the shared row-list and `.card-list` rules, which B04, B06 and P01 captures show working. Owed in 4g: captures in state, and fixture QA asserting that every phone row-list cell shows its label, no sideways overflow at 390 and the active marker on the current card.
- **Notes for 4g.** Show P04's "Counted population: Unknown" once above the class list; move O03's raw `permission_denied` into a Technical reference; check the side menu position with viewport-height captures; align B04's "Source evidence" disclosure to the start of the note line.

This is not owner screen acceptance.

## Step 4e: recheck behaviour, whole-page denial, purposes and notes

Run in `/private/tmp/hyb4694e` on branch `feat/HYB-469-step4e` from `0235684c`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages (without `.vite` and `.vite-temp`) for the runs, then removed.

### Changes

- **Recheck clears a stale denial.** P01, P02, P03, P04 and O02 set the denied flag from each plans/page read (`setDenied(failure === "denied")`), so "Check access again" that ends in a 5xx shows the read failure and one that ends in an ended session shows the sign-in state. O02's recheck re-reads plans and, when that succeeds, choices (which re-runs the hierarchy adoption read), the member history (`present.retry`), the closed-plan history pager and the group draft.
- **Focus after a recheck.** `Denied` remembers a press of its recheck; when it then unmounts, focus moves to the page `h1` (`focusPageHeading`, `tabindex="-1"` added if missing). This covers every screen that uses `Denied`.
- **About panel Escape.** The keydown listener runs in the capture phase and stops propagation and the default action when it closes the panel.
- **Row limit from one source.** `row-list-more.test.tsx` reads `table.css` and fails unless every `nth-child(n + N of …)` start equals `rowListLimit + 1`.
- **Hook order.** `shared/hook-order.test.ts` (in `npm test`) parses every non-test `.ts`/`.tsx` file under `app`, `modules`, `shared`, `planning`, `service`, `extensions` and `profiles` with the TypeScript compiler and fails when a component or `use*` function calls a hook in a top-level statement after any statement that contains a `return` in its own body (nested functions and classes excluded). Its self-test covers the late hook, `React.useX`, nested functions and non-component helpers. The regex check in `denied-screens.test.ts` is removed. `eslint-plugin-react-hooks` is not installed in the console.
- **Whole-page denial** (`shared/page-chrome.tsx`). `Denied wholePage` and `PageDenialFrame wholePage` mount `HidePageChrome`, which tells the shell (context `PageChrome`) to hide the tab bar and Related work until it unmounts. Applied where every tab reads through the same denied read: U01 (one FOCUS overview read for all tabs), P01–P04 live screens (one page read each), S03 intake (all reads behind `gate.IntakeRights`), S04 normalization (all behind `gate.NormalizeRights`) and S05 preservation (all `gate.View` on the preservation kind). Kept: B09 (the drafts and results tabs read other services) and the P04 preservation frame inside the retention page (the retention read may be permitted).
- **Page purposes for every screen.** `planning/purposes.ts` now covers all 49 screens (28 added: L01–L03, U03, U04, O01–O03, B10, B11, I02–I04, R01, R02, A01, M02–M05, P01, P03, P05–P07, C01–C03); the entry shell shows them too. The test now requires a one-sentence purpose for every screen in `titles`.
- **Notes into About this data.** Through `DataNote`: the U01 "Collected FOCUS samples · provenance · No FX conversion" line; the S04 collected rows provenance line; the B09, B10 and B11 synthetic notices (the per-card copies, the B09 per-row "Synthetic record" and the B10/B11 per-row "Synthetic" tags are removed); the S03, S04 normalization and S05 preservation memory notes (the S04 normalization lead, which repeated the page purpose, is removed); the finance intro (I01, I02, I03, I04, R01 and other `Intro` users) "Read service not connected · As-of and authorized scope: unknown" and its source sentence. The per-field "Read service not connected" under every "Unknown" in finance evidence lists is removed (the header badge says it once). B11's unconnected sentence no longer repeats "not connected" and says why the two linked screens help.
- **Drawer and breadcrumb.** The drawer identity shows the workspace line, then the user in strong weight. Below 400 px the breadcrumb hides its last item (the page title, which the `h1` repeats), so only the parent shows.
- **U01 compact rows** (`focus.css`, ≤ 640 px). Account rows: account ID and amount, provider and row count, subaccount, tenant; source rows: month and billed cost, provider · service and effective cost, account · subaccount, evidence class with its lineage button; labels inline, amounts end-aligned.
- **U02 filters** start closed at 640 px and narrower unless a filter is set.
- **Plain codes.** P01, P03, P04 and P05 `Code` show "Unknown" with the code in Technical reference (as P02 did). The normalization target reads "Sample charge format (not a FOCUS version)" with `synthetic-charge-target` in Technical reference.
- **Copy cleanup.** Unused `deniedTitle`/`denied` entries removed from the installation, recovery, integrations, release-evidence, access, retention, contracts, changes and organizations live copy. Kept because still used: users and authentication (`failureText`), organizations `denied` (drafts notice), release-evidence `revoked`/`revokedTitle`, service-accounts `denied` (tests).
- **Boxes.** `.b11-historical` joins the shared notice rule and `.b11-hold-record` the panel rule; their page borders and padding are removed.
- **QA scripts.** `overview-qa` reads the basis line from `#data-source-notes`. `denied-rerender-qa` also asserts the hidden tab bar and Related work on P01–P04, and that a recheck ending in 503 leaves the denied state on P01–P04 and O02 with focus on the `h1`.
- **Not changed.** Amounts and their precision (HYB-472), Overview and approvals structure (HYB-470/471), `tokens.css`, Go, permissions and API contracts.

### Measurements

U01 at 390 and 320 px with the collected-FOCUS reader (first account row / first source row / page height, px; before = `dist4694d` at `0235684c`):

| Variant | Before | After |
| --- | --- | --- |
| EN 390 | 282 / 324 / 7,748 | 172 / 287 / 6,764 |
| KO 390 | 262 / 324 / 7,493 | 172 / 264 / 6,508 |
| AR 390 | 265 / 329 / 7,646 | 177 / 321 / 6,929 |
| EN 320 | 363 / 446 / 9,285 | 218 / 424 / 9,233 |
| KO 320 | 363 / 446 / 9,119 | 172 / 332 / 7,515 |
| AR 320 | 369 / 453 / 9,376 | 201 / 417 / 9,495 |

No document overflow in any variant. At 320 px the source rows gain little and the Arabic page is 119 px taller, because the end-aligned amount column wraps long amounts; see 4f. U02 at 390 px: filters closed, page 3,013 → 2,529 (EN) and 3,037 → 2,512 (AR).

### Deviations

- **Leading status words, card lists and the table migration (item 7) were not done**; they are listed for 4f. Only the two B11 boxes moved.
- **Whole-page denial is applied by read, not by the brief's screen list alone.** B09 keeps its tabs because two of its tabs read other services.
- **Focus moves to the heading whenever a pressed recheck ends the denied state**, including when the new state is a failure or sign-in prompt, rather than only after success; otherwise focus would fall to the document body.
- **The finance `Intro` keeps its screen-specific sentence** under the page purpose; only the connection lines moved.
- **Unknown codes inside sentences** (P02 `change`, the signer sentence, the deletion storage text, P04 counted population and decision record) still use the string form; they need a sentence-level slot for Technical reference (4f).

### Strings for TW review

Implementer drafts, not native or TW reviewed: the 28 new page purposes (en/ko/ar); "Sample charge format (not a FOCUS version)" (예제 과금 형식(FOCUS 버전 아님) / صيغة رسوم تجريبية (ليست إصدار FOCUS)); the B11 unconnected sentence.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,810 tests, 1,805 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npx vite build` (after the typecheck) | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

**Browser QA.** Bundle in `scratchpad/view/dist4694e`, served on port 8860 by a static server forwarding `/api/*` to the collected-FOCUS reader on port 8861 (`tools/focus_overview.py --local-operator --actor reader-company-north --port 8861 --ui-port 8860`, run from the main checkout because it reads its local `.env`). Playwright from the HawkEye checkout. Both processes stopped by PID afterwards.

| Script | Result |
| --- | --- |
| `closing-qa.mjs` | PASS |
| `overview-qa.mjs` | First run timed out at line 324 (foreign-scope error, load average about 30), the known instability from 4d; second run PASS |
| `denied-rerender-qa.mjs` | PASS (EN, AR at 1440 and 390). On the base bundle it fails at "P01 tab bar hidden" |
| `remaining-qa.mjs` | FAIL with only the known 162 "decorative colored borders rgb(27, 58, 92)" findings from the navy `button.primary` (recorded since 4c); no other finding |
| `approval-read-qa`, `source-data-qa`, `collected-source-qa`, `evidence-qa`, `connections-qa` | Not run: they need the API or local-operator services, which write to shared local stores |

### Remaining for 4f

- Leading status words on state notices (about 170 usages).
- Remaining card lists (`receipt-card`, `o03-field-cards`, `entry-card`, `b09-draft-line-cards`).
- Table migration to `.data-table` column classes, B01–B09 first, then P01, S01–S06, M01; labelled row lists for B09, P01 and the other wide tables.
- Unknown codes inside sentences (P02, P04) with a Technical reference slot; screen IDs in remaining copy.
- Whole-page denial for O01–O03 and M01–M03 after checking which of their tabs share the denied read.
- The U02 "Synthetic fixed snapshot" line in the scope row could move into About this data.
- Explicit per-screen tab labels (TW); menu/title pairs, the B08 meaning and B11 naming (TW).

### Recaptures owed (root)

- A member denied on P01 with tabs and Related work hidden, then "Check access again" with the service failing (503): the read-failure box and focus on the heading. `#/installation?lang=en`, `lang=ar` (API service, member). Same for `#/organization-changes?lang=en`.
- U01 denied as a member: no tab bar, no Related work: `#/home?lang=en`.
- B09 denied: tabs still shown: `#/approvals?lang=en`.
- About this data open on U01, B09, B11, I01 and S04 (collected rows) showing the moved notes: `#/home?lang=en`, `#/approvals?lang=en`, `#/credits-cases?lang=en`, `#/invoices?lang=en`, `#/source-data?lang=en`; Escape closes it while the menu drawer stays as it was.
- U01 at 390 and 320 px (EN, KO, AR), account mapping and collected source rows: `#/home?lang=en`.
- U02 at 390 px with the filters closed, then opened: `#/closing?lang=en`.
- The drawer at 390 px signed in (workspace line, user in strong weight): `#/closing?lang=en`, then Menu.
- The breadcrumb at 375 px (parent only) and 400 px (both): `#/approvals?lang=ko`.
- Page purposes on the newly covered screens, e.g. `#/organizations?lang=ko`, `#/login?lang=ar`.
- P04 unknown code with Technical reference closed and opened; the normalization target format: `#/source-data?lang=en` (normalization service).
- B11 unconnected: `#/credits-cases?lang=en`.
- The same pages with `review=1` in the hash query, e.g. `#/closing?lang=en&review=1`.

### Correction pass (design B1 and should-fixes, code notes 1–5)

- **B1 U01 at 320 px.** At 640 px and narrower, every U01 row-list cell puts its label above its value (the row header has none), the start column is `minmax(0, 1fr)` and the end column `minmax(0, max-content)`, and the charge month never breaks. At 359 px and narrower the account and source rows are one column (account/month, amounts, provider, count/subaccount, tenant/evidence), matching the shared one-column rule. The Provider composition table becomes a labelled row list at 400 px and narrower (provider on its own line, then "Billed cost" and "Rows" side by side), so the amount no longer runs into the Rows column.
- **Measured** (first account row / first source row / page height, px; before = `0235684c`):

| Variant | Before | After |
| --- | --- | --- |
| EN 390 | 282 / 324 / 7,748 | 228 / 298 / 7,461 |
| KO 390 | 262 / 324 / 7,493 | 228 / 298 / 7,407 |
| AR 390 | 265 / 329 / 7,646 | 233 / 305 / 7,554 |
| EN 320 | 363 / 446 / 9,285 | 323 / 415 / 8,971 |
| KO 320 | 363 / 446 / 9,119 | 323 / 415 / 8,826 |
| AR 320 | 369 / 453 / 9,376 | 329 / 425 / 9,064 |

  Narrowest start cell 168 px at 390 and 288 px (full row) at 320; provider · service at most two value lines in the first eight rows of every variant; no document overflow. U02 at 390 px with filters closed: 2,561 (EN), 2,520 (AR).
- **Duplicate intros.** The finance `Intro` sentence (I01 "Inspect issuance responsibility…", R01 "Compare costs, sales and allocations…" and the other `Intro` users) and the B09, B10 and B11 "About this screen" disclosures move into About this data; the visible purpose line is the page header's.
- **One purpose-line style.** `.page-header > .page-header-description` is 16/24, regular, `--text-muted`, at most 72ch; measured 16px/24px on U01 at 390 and 320 px in all three languages.
- **Breadcrumb.** A crumb whose label equals the next crumb's is dropped, so "Reports › Reports" reads "Reports" (current page). Tested in `page-header.test.tsx`.
- **Rule recorded.** An unconnected table keeps its inline unavailable notice ("Rows are unavailable until the read service is connected.") next to the header "Not connected" badge; only repetitions per field or per row were removed.
- **Code note 4.** `Denied` keeps its focus-after-recheck flag only while the recheck's promise is pending plus 250 ms; P01–P04 and O02 now return their recheck promise. A recheck that does not return a promise keeps the previous behaviour.
- **Code note 5.** `PageChrome` is a counter (`holdChrome(+1/−1)`, hidden while the count is above zero). `denied-rerender-qa` now asserts the tab bar comes back on P01–P04 after a recheck that leaves the denied state, and Related work on P01.
- **Code note 2.** O02's recheck awaits plans, choices and the group draft together (`loadChoices` and `loadGroup` return whether they were refused) and clears the denial only when none was refused; then it re-runs the member history and closed-plan history, which re-deny through their own handlers if refused. `loadGroup` has a sequence guard.
- **Code note 3.** P01–P04 and O02 clear the denied flag from a failed load only when that load set it (`loadDenied` ref); a denial set by a command or another read stays.
- **Code note 1.** `hook-order.test.ts` also fails on hooks inside `if`/`else`, loops, `switch` cases, ternary branches and the right side of `&&`, `||` and `??`, and checks `memo`/`forwardRef` arrows and unnamed default exports. `useService()?.session.user ?? ""` is not flagged (self-test). The whole console passes.
- **Results:** `npm test` 1,812 tests (1,807 pass, 0 fail, 5 skipped); `tsc` PASS; build PASS (bundle rebuilt into `scratchpad/view/dist4694e`); `verify-build` 440 hashes; design check PASS; `git diff --check` PASS; no comments added. `closing-qa` PASS; `overview-qa` PASS (one intermediate run failed "degraded ko 390: clipped focus-table" when the Provider table only gained padding; fixed by the row list above); `denied-rerender-qa` PASS.

### Recaptures owed for the correction pass (root)

- U01 at 320 and 390 px in EN, KO and AR, scrolled through Provider composition, Account mapping and Collected source rows: `#/home?lang=en` (and `ko`, `ar`).
- R01, I01 and B11 at 1440 px EN with About this data closed and open: `#/reports?lang=en`, `#/invoices?lang=en`, `#/credits-cases?lang=en`.
- The breadcrumb at 390 px KO: `#/approvals?lang=ko`.

## Step 4d: mobile length, row-list roles, denied pattern, plain codes and data-source badge

Run in `/private/tmp/hyb4694d` on branch `feat/HYB-469-step4d` from `e1b23a89`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed. The machine load average was 30 to 54 during the runs, so typecheck and the unit tests took several minutes each.

### Changes

- **Mobile length** (`shared/table/RowListMore.tsx`, `table.css`). One pattern: at 640 px and narrower a row list longer than eight rows shows the first eight and a "Show {n} more rows on this page" button (`aria-expanded`, `aria-controls` on the table); it toggles to "Show the first 8 rows only". The limit resets with the scope or page. Detail rows (`data-row-detail`, the U01 lineage row) follow their row. Applied to U01 account mapping and collected source rows, and U02 closing targets. Above 640 px nothing changes.
- **U02 compact rows** (`closing.css`, `core-index-close/Screen.tsx`). At 640 px and narrower: contract (row header, no label) and closing state on the first line, stage and deadline status next, the current deadline, the original deadline only when it differs, then blocker and owner; labels sit inline ("Stage: Calculation"); the organization, period and path read on one line. "—" for no blocker reads "No blocker". `OWNER-n` reads "Sample owner n" in the list, the owner filter and the detail (`ownerLabel`); the filter still matches by ID.
- **Measured page height at 390 px** (U01 with the collected-FOCUS reader, U02 sample data, preview state): U01 EN 17,543 → 7,748, KO 16,948 → 7,493, AR 17,238 → 7,646; U02 EN 8,394 → 3,013, KO 8,348 → 2,945, AR 8,602 → 3,037. At 320 px: U01 EN 22,172 → 9,307, AR 22,494 → 9,390; U02 EN 10,493 → 3,520, AR 10,751 → 3,298. A U02 row is 188 px (EN), 166 (KO) and 173 (AR) at 390 px (before 337, 337, 349). No document overflow at 390 or 320 px.
- **Row-list roles.** The three row-list tables carry explicit `table`, `rowgroup`, `row`, `columnheader`, `rowheader` and `cell` roles. At 640 px and narrower the header row is visually hidden (clipped, 1 px) instead of `display: none`, so the column headers stay in the accessibility tree, and the visible CSS label uses `content: attr(data-label) / ""` (with a plain `attr()` fallback) so it is not read twice. Verified with the Chromium accessibility tree (CDP `Accessibility.getFullAXTree`, headless shell 1243) at 390 px: each table exposes one header row of `columnheader` nodes (7, 6 and 6) and 8 data rows of `rowheader`/`cell` nodes whose names hold only the value (for example `cell:Calculation`, `cell:Blocked`); before, the same tables exposed no column headers and every cell name began with its label. Not verified with VoiceOver or another screen reader.
- **Denied pattern: "Check access again" everywhere.** `Denied` always offers the action: the screen's own re-read where one exists (U01, B03, B09, S01 service view, S04 local and collected rows, S05, B01, the shared `ReadState` lists) and otherwise a page reload (B04–B08, S01 local, S02, S06).
- **Denied placement** (`shared/preservation/page-denial.tsx`). S03 intake, S05 evidence preservation, P04 retention and the S04 normalization service wrap their content in `PageDenialFrame`: when every read on the page is denied, one denied state with the screen name is shown at the top and the content (leads, subject form, sections) is hidden; a page with one permitted read keeps showing it with the denial inline. "Check access again" re-runs every read. The S04 normalization probe read (`runs(null, 0, 1)` duplicated by the runs list) is removed.
- **B09.** The state-view title margin is set inside the component (`.state-view .state-view-head > .state-view-title`, which outranks the page's `h2` rule); the focus effect now follows the `denied` declaration and lists it as a dependency.
- **S03 gateway shape.** `service/gateway-refusal.ts` parses the gateway refusal (`code`, `retry`, `next_action`, `request_id`, known keys only); S01 retained connections and S03 collection status both use it, and S03 keeps the HTTP status.
- **Plain wording.** P02 grants: the grant-ID column is removed; the action cell carries the grant ID in a "Technical reference" disclosure (`shared/state-view/TechnicalRef.tsx`). Unknown P02 codes read "Unknown" with the code in the same disclosure; `evidence_preservation` reads "Preserved evidence bundles". S04 normalization: `run_too_large_for_sync` is replaced by a sentence. U02 detail: "Fixture evidence confirmed" → "Confirmed (sample evidence)". B09: "Synthetic source reader" → "Read as sample user".
- **Data-source badge** (`app/DataSource.tsx`). The header environment text is replaced by one badge, "Sample data" or "Not connected", and an "About this data" disclosure holding the former environment sentence, "Values that are not known are shown as unknown, never as zero." and the screen's own data notes. `shared/DataNote.tsx` portals a screen note into that panel (inline when the header is absent); U02's "Read-only candidate · 1,200 example targets…" note moved there. Below 768 px the badge shows without the visible "About this data" text (kept for assistive technology) and the panel opens toward inline-end.
- **Page purpose.** `planning/purposes.ts` gives one sentence under the title (`PageHeader` description) for U01, U02, S01–S06, B01–B09, I01, M01, P02 and P04.
- **Connections empty state.** With no registered connection and no search, S01 says "No source connections yet. Connect a cloud billing source to start collecting cost data." with a "Start source onboarding" link to S02 (`#/onboarding`); the counter and the search form are not shown, so no "0 / 0".
- **Header at 320 px.** "My account" moved into the menu drawer on phones. Measured header height (preview, EN/AR): 320 px 125/125 (before 125/125), 390 px 101/101 (before 125/125), 768 and 1440 px 113/117 (unchanged).
- **Boxes.** `live-preview-note`, `p05-quiet-note`, `work-policy-note` and `o03-impact-note` join the shared notice rule; their page borders and paddings are removed.
- **Tests.** `shared/table/row-list-more.test.tsx` (new, in `npm test`): collapsed list and control, no control within the limit, owner labels, purposes. `parts-render.test.tsx`: the check-access action, `placedDenial`, the four framed pages. `signed-out-render.test.tsx`: one check-access action. `status-api.test.ts`: the gateway refusal shape. QA scripts: `overview-qa` skips toggles of hidden rows; `closing-qa` expects the new detail wording.
- **Not changed.** Amounts and their precision (HYB-472), Overview and approvals structure (HYB-470/471), `tokens.css`, Go, permissions and API contracts.

### Deviations

- **"Technical reference", not "Technical details".** The disclosure reuses the existing denied-state label so one term covers both.
- **Purposes cover 21 of 49 screens.** The rest are listed for 4e; a purpose needs the screen's actual job, not a generated sentence.
- **Per-screen notes moved only on U02.** The `DataNote` mechanism exists; other screens' synthetic/preview paragraphs are 4e.
- **The S01 empty state and the framed denials were not rendered in a browser.** S01 service view, S03, S05, P04 and S04 normalization need the API or local-operator services, which write to shared local stores. They are covered by unit tests and source checks only.
- **Signed-in header heights were not measured**: the QA session cookie did not reach a service session on this bundle without `service=api`; the 4c measurement method is in the recapture list.

### Strings for TW review

All Korean and Arabic strings below are implementer drafts: the show-more labels; "Sample owner n" (예제 담당자 / مسؤول تجريبي); "No blocker" (차단 없음 / لا يوجد عائق); "Confirmed (sample evidence)"; "Read as sample user" (조회 사용자(예제) / القراءة بصفة مستخدم تجريبي); "Preserved evidence bundles" (보존 증빙 묶음 / حزم الأدلة المحفوظة); the normalization limit sentence; "Sample data", "Not connected", "About this data" and the unknown-is-not-zero sentence; the S01 empty state and "Start source onboarding"; all 21 page purposes. The Arabic show-more labels put the count in parentheses to avoid number agreement.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,803 tests, 1,798 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

**Browser QA.** Bundle in `scratchpad/view/dist4694d`, served on port 8860 with `/api/*` forwarded to the collected-FOCUS reader on port 8861 (`tools/focus_overview.py --local-operator --actor reader-company-north --port 8861 --ui-port 8862`, from the main checkout); the base bundle (`e1b23a89`) on port 8862 for the before measurements. Playwright from the HawkEye checkout, Chromium headless shell 1243. All processes stopped by PID afterwards.

| Script | Result |
| --- | --- |
| `closing-qa.mjs` | PASS |
| `overview-qa.mjs` | First run (after the row-list change) FAIL: the evidence-toggle target probe counted toggles of rows hidden behind "Show more" (height 0); the probe now skips unrendered toggles, rerun PASS. Two later runs at load average 40–54 timed out at line 324 (the foreign-scope error took 29.7 s against a 30 s wait; the page reached the expected error state); the final run at load average about 25 PASS |
| `planning-qa.mjs` | FAIL at line 241, the known failure since step 3: the header must be below 90 px at 390 px Arabic; it is now about 101 px (125 before) because the session row still wraps under the brand. The steps before it passed |
| `connections-qa`, `retained-connections-qa`, `collection-status-qa`, `evidence-qa`, `source-data-qa`, `approval-read-qa` | Not run: they need the API or local-operator services |

### Remaining for 4e

- Page purposes for the other 28 screens; moving the other per-screen synthetic/preview notes (U01 provenance line, B09 "Synthetic record", S04 leads, I01 and B11 notices) into `DataNote`.
- Leading status words on state notices (about 170 usages).
- Remaining card lists (`receipt-card`, `o03-field-cards`, `entry-card`, `b09-draft-line-cards`), `.b11-historical`, `.b11-hold-record`.
- Table migration to `.data-table` column classes, B01–B09 first, then P01, S01–S06, M01; labelled row lists for B09, P01 and the other wide tables.
- U01 row height at 390 px (about 300 px per account or source row): compact layout like U02.
- U02 filters open by default on phones; consider closed below 640 px.
- Plain wording still open: `synthetic-charge-target` (from `apps/api/server/candidateseed.go`), the string form of `unknownCode` used in sentences, screen IDs in remaining copy.
- Explicit per-screen tab labels (TW); menu/title pairs, the B08 meaning and B11 naming (TW); S04 menu label vs content.

### Recaptures owed (root)

- U02 at 390 and 320 px (EN, KO, AR), list scrolled to the end with "Show 12 more rows on this page", then expanded: `#/closing?lang=en` (and `lang=ko`, `lang=ar`).
- U01 at 390 px with both show-more controls: `#/home?lang=en`.
- Header with the data-source badge at 320, 390, 768 and 1440 px, closed and with "About this data" open on U02 (shows the moved note): `#/closing?lang=en`, `lang=ar`; signed in as well as preview.
- The menu drawer at 390 px showing "My account": `#/closing?lang=en`, then Menu.
- A page purpose under the title in each language, e.g. `#/approvals?lang=ko`.
- P02 grants with the technical reference closed and opened: `#/integrations?lang=en` (API service).
- A member denied on S03 intake, S05 preservation, P04 and S04 normalization (page-level state at the top with "Check access again"), and on B09 (heading margin): API service as a member.
- S01 service view with no registered connection (empty state and onboarding link).
- The same pages with `review=1` in the hash query, e.g. `#/closing?lang=en&review=1`.

### Correction pass (B1, S1, S2, Note 1)

- **B1 live-screen denials.** On a refused read (`AdminError` failure `denied`, code `permission_denied` or `scope_denied`) these screens now render only the shared `Denied` state: target = the screen title, guidance "You don't have permission to view {screen}. Workspace administrators can grant access in Users and access.", the server code and request ID inside Technical reference, and "Check access again" re-running the screen's read (it clears the denied state when the read succeeds). No `CommandDiagnostics` or `ErrorDiagnostics` renders above it. Screens: P01 installation, P02 integrations (the "last action lost access" line stays below the state and focus still moves to it), P03 recovery, P04 retention, P05 release evidence (denied and revoked; the revoked sentence stays below), O01 organizations, O02 organization changes, O03 contracts, M01 users (page and revocation jobs), M02 authentication policy and M03 access. The anchor IDs used by `admin-read-order-qa.mjs` (`#p0n-denied`, `#p05-revoked`) are kept.
- **B1 other failures.** `ErrorDiagnostics` is now a `Technical reference` disclosure (code and request ID inside). On P01–P04 it moved from above the page into the read-failure box after the heading, the sentence and before "Try again"; on the signed-out branches of P01–P05 the heading comes first and the diagnostics follow it. The same component is also used by M04 service accounts and S06 input review, which already put the sentence first. `CommandDiagnostics` (command results after an action) is unchanged on the normal page.
- **Consumers checked.** `CommandDiagnostics`/`ErrorDiagnostics`/`DiagnosticDetails`: P01–P05, M04 service accounts, S06 input review. Live-copy denial strings (`deniedTitle`/`denied`): the 11 screens above. The now-unused `deniedTitle`/`denied`/`revoked*` copy entries remain in the live-copy files (removal is a copy cleanup for 4e; the users `deniedTitle` is still used by `failureText`).
- **Note 1.** The denied state puts its "Missing action / Request target" facts inside Technical reference (`StateView` `factsInReference`), so the visible state is heading, guidance and "Check access again" on every screen that uses `Denied`.
- **S1 data-source trigger.** Below 768 px the chip reads "Sample data", then "About" (안내 / حول) in link style, then a ▾/▴ cue in `--text-muted` 14; the full "About this data" stays available to assistive technology. Escape closes the panel (focus returns to the trigger when it was inside); a pointer press outside closes it. Below 768 px the panel spans the header width (16 px insets) instead of extending off-screen. Measured at 390 EN/AR and 1440 EN: open, Escape closes, outside click closes.
- **S2 drawer utilities.** AI Assistant, My work, Help and My account (and the language selector) sit in one `.planning-menu-utility` group ending in one 1px `--border-divider` rule before the navigation. Every utility row is 16/24 regular, 44 px, transparent, no border; "My account" is no longer filled. Measured at 390 EN/AR: four rows 44 px, 16px/24px/400, transparent background.
- **Tests.** `service/denied-screens.test.ts` (new, in `npm test`) checks that the 11 screens render `Denied` with the screen title and a recheck and no diagnostics in that branch, and that P01–P04 put diagnostics after the failure heading. `signed-out-render.test.tsx` now expects the facts inside Technical reference.
- **Strings for TW.** "About" (안내 / حول) is an implementer draft.
- **Results after the pass:** `npm test` 1,805 tests (1,800 pass, 0 fail, 5 skipped); `tsc` PASS; build PASS (bundle in `scratchpad/view/dist4694d`); `verify-build` 440 hashes; design check PASS (8 immutable foundations); `git diff --check` PASS; `closing-qa` PASS; `overview-qa` PASS.
- **Not rendered here.** The B1 denied states need a console service with a member session; the local FOCUS reader serves only the overview data, so P01–P05 and O01–O03 rendered their preview versions. Covered by unit tests and source checks only; the captures are listed below.

### Recaptures owed for the correction pass (root)

- Member denied, 1440 and 390 px, EN and AR: `#/installation`, `#/integrations`, `#/organizations`, `#/retention`, `#/release-evidence` (also `#/recovery`, `#/organization-changes`, `#/contracts`), each with Technical reference closed and open and after "Check access again".
- "About this data" at 390 px (EN, AR) on `#/closing?lang=en`: click `.data-source > summary`, then Escape, then open again and tap outside.
- The drawer at 390 px: `#/closing?lang=en`, click `.planning-menu-button`.

### Second correction pass (N1, N2)

- **N1 root cause.** O01 organizations and O02 organization changes returned their denied branch before later hooks in the same component (O01: `useRef`/`useEffect` for the narrow-screen step and list-place restore; O02: the same for the plan step). The first render (loading) ran those hooks; the denied render skipped them, so React threw error #300 ("Rendered fewer hooks than expected", confirmed unminified in a development build of `51c7409f`) and the whole app unmounted, leaving later routes blank. The early return predates 4d (it arrived with HYB-414, `6a145b8b`); 4d made it reachable for members via the API service. Fix: both denied branches now return after the last hook. A component-wide scan of every touched live screen, and of all `modules`, `shared` and `app` components, found no other top-level early return before a hook.
- **N1 tests.**
  - `service/denied-screens.test.ts` (in `npm test`) now also fails when any of the 11 live screens has a top-level `if (…) return` before a later hook in the same component; it fails on `51c7409f` for O01 and O02.
  - `tools/denied-rerender-qa.mjs` (new; Playwright, mocked session and API, any static server) navigates P01 → P02 → O01 → P03 → P04 → P05 → O02 → O03 → M01 → M02 (policies) → M03 (grants) in one mount, EN and AR at 1440 and 390: each shows the denied state with no command diagnostics, then "Check access again" re-reads into a failed read, and no page error occurs. PASS on this branch; on a development build of `51c7409f` it fails at O01 with "Rendered fewer hooks than expected". Rendering a successful read needs per-screen fixtures and is left to the API-service captures.
- **N2 phone header.** Below 768 px the header is a two-row grid: Menu and brand; then the data-source chip with "About ▾" at the inline start and Sign out at the inline end. Workspace and user moved into the menu drawer's utility group, above My account (`SessionIdentity`, 14 px, workspace label muted, user truncated). Rows use 4 px padding and gap. Measured header heights (signed in with a mocked member session / preview): 320 px EN 101/103, AR 101/107; 390 px EN 101/101, AR 101/101; 768 and 1440 px unchanged (113 EN, 117 AR). The preview label wraps to two lines at 320 px.
- **Minor checks.** "Check access again" (P02, AR, 390): white background with a 1px solid grey outline; the muted fill seen in a capture is the hover/focus state right after the click and goes away on blur. "About": Escape, an outside tap and a second tap on the trigger all close the panel; after Escape and the second tap focus is on the trigger.
- **Recorded for 4e.** When every tab on a page depends on the same denied read, hide the tab bar and Related work in `PageDenialFrame` and in the live-screen denied branch (U01, S03, B09, P01 consistently).
- **Results after the pass:** `npm test` 1,806 tests (1,801 pass, 0 fail, 5 skipped); `tsc` PASS; build PASS (bundle rebuilt into `scratchpad/view/dist4694d`); `verify-build` 440 hashes; design check PASS (8 immutable foundations); `git diff --check` PASS; `closing-qa` PASS; `denied-rerender-qa` PASS. `overview-qa` NOT VERIFIED: two runs failed at the first load because the collected-FOCUS reader (main checkout, now at `9c6e4b11`) answered every `/api/focus-overview` request with 503 `collected_unavailable`; the same reader answered the same way for the `51c7409f` bundle that passed earlier, so this is the reader environment, not the bundle. The pass touches no overview code.

## Step 4c: row lists, header, KPI strip, denied states and review mode

Run in `/private/tmp/hyb4694c` on branch `feat/HYB-469-step4c` from `b06d5b2a`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed. Root added the user-perspective evaluation findings 4, 5, 6, 8 and 14 to this step mid-way; items 5 and 6 of the original brief were cut to fit about 1,500 changed lines.

### Changes

- **Labelled row lists at 640 px and narrower** (`shared/table/table.css`). A table with `.row-list` inside a `.table-wrap` becomes a list of rows: header row hidden, each row a two-column grid, each cell showing its `data-label` above its value, the row header and `data-row-wide` cells spanning both columns, one column below 360 px; the wrap drops its scroll height and side borders. Applied to U02 closing (seven columns) and the two U01 tables that were clipped at 390 px (account mapping and collected source rows). U01's amount columns are end-aligned only above 640 px. Measured: U02 table 358 px in a 358 px wrap at 390 px and 288 in 288 at 320 px (EN, AR; before 1,100 px in 356); U01 account mapping 358 in 358 (before 672 EN, 655 AR) and source rows 358 in 358 (before 823 EN, 774 AR); no document overflow.
- **I01 stacking and empty table** (`shared/domain-screen-ui/finance`). A finance split holding a table is a wrapping flex row: the table panel has an 840 px basis and takes the full width first, the aside wraps below it (side by side only from about 1,500 px). A table with an empty `tbody` drops the 840 px minimum and uses fixed layout; at 640 px and narrower it lists its column names under the caption, which gains "· Columns". Measured: I01 documents table equals its wrap at 390, 900, 1280, 1440 and 1920 px (before: clipped at every width, 875 px in 729 at 1440).
- **Header D1** (`app/service-shell.css`). From 768 to 1023 px the language control shows only its code chip; its accessible name stays "Language: English (US)" and the open list keeps the full names. From 768 to 1279 px the session cluster stacks workspace and user (each at most 20ch with an ellipsis, the full value in `title`) beside Sign out. Measured on home, closing and users, signed in and preview: 113 px (EN) and 117 px (AR) at 1440, 1280, 1279, 1024, 1023, 900 and 768 px (before, signed in: 165/169 px from 768 to 1024 px).
- **U01 KPI strip.** The cost summary is a `.kpi-strip` with `--kpi-columns` = currencies + 2 (four with the sample data), two columns below 1200 px, one at 639 px and narrower; labels 14/20 600, values 24/32 600 and allowed to wrap. Measured one row at 1440 and 1280 px, two at 900, four at 390 (EN, AR); no rule at a row end.
- **Destructive set.** `normalization.normalization_abandon` and `normalization.normalization_discard` are added: both end a run irreversibly (an abandoned run cannot reopen; a discarded run never counts again), so they meet the same bar as purge and source abandon. `normalization.normalization_close` stays primary.
- **Destructive confirm** (`ConfirmButtons` in `shared/preservation/parts.tsx`). For a destructive command the order is Back, Cancel, then the confirm at inline-end (`margin-inline-start: auto`), outlined with 600 text; no fill, no coloured border. Other commands keep confirm, Back, Cancel.
- **Denied state** (`shared/state-view`). One shared guidance: "You don't have permission to view {screen}. Workspace administrators can grant access in Users and access." A `scope_denied` code shows the out-of-scope wording ("This item is outside your assigned scope, so its details are not shown.") with no action or target facts. The code and request ID sit in a "Technical reference" disclosure (from `requestId` or AdminError `request`). The guidance stays visible when an action is offered. Wired: S01 (both the local connection and the retained-connections screen), S02, S04 local rows, S05, S06, U01, the shared `ReadState` lists, B09 and the S04 normalization service.
- **Denied placement.** The S04 normalization service probes the run list once; on a denial it shows only the denied state at the top, without the explanatory paragraphs, the provider form and the sections. B09 hides its filter toolbar on a denial and shows the shared state with "Check access again" instead of "Request access is not confirmed … New query"; the B09 denial match is narrowed to `denied|revoked|forbidden`, so a `permission_revision` change reads as stale. The retained-connections screen (S01 service view) shows the shared state in place of its filters and list.
- **S01 `invalid_response` root cause.** The API gateway (`apps/api/server/readers.go`, `failCode`) answers a refused reader call with `{code, retry, next_action, request_id}`, while the S01 retained-connections client accepted only `{error, request_id}`, so a 403 failed validation. `gatewayRefusal` now accepts the gateway shape (all four fields, known keys only, a code of lower-case letters, digits and underscores) and keeps the code and request ID. The same strict `{error, request_id}` check exists in `sources/pages/import-review/status-api.ts` (S03 collection status); it is not changed here (4d).
- **One label per screen** (`planning/copy.ts`, `app/service-ia.ts`). The page title and breadcrumb now use the menu label: U02 Closing management, S04 Consolidated cost and usage, S01 Source connections, P02 Integration settings, M01 Users and access, B09 Approvals, B11 Balances and credits (after the correction pass below). The duplicated `navigationLabels` entries are removed.
- **Review mode.** `ReviewPanel` renders only with `review=1` (the shell's `developer` flag), in the service shell and the entry shell; normal service mode shows no screen ID, revision, status or "Confirm screen review". Placement in review mode is unchanged.
- **Tabs.** Generated English tab labels are sentence case ("Payment terms", "First data"); Arabic gains `drafts`, the one key without a label. Tab bars wrap from 1024 px instead of scrolling (one rule under the whole bar after the correction pass below).
- **Screen names instead of IDs** in shared preservation copy (P04 → the Retention and deletion screen, S05 → Source evidence), P02 integrations (M04 → the Service accounts and credentials screen) and the M01 bulk categories (M02, M03 removed).
- **Environment label for touch users.** The account menu shows "Environment" and the full environment text.
- **Boxes.** `.fin-note`, `.b11-note`, `.p05-notice`, `.live-note-rule` and `.infra-feedback` join the shared notice rule; `.infra-source-notice` joins the panel rule; their page borders and paddings are removed. The `.p07-state` 639 px padding override is removed.
- **Tests.** `preservation/parts-render.test.tsx` (new): the ReadState denied branch with its technical reference and no retry, a non-denied failure keeping retry, the destructive and plain confirm button order and classes, and a source check that S01, S02, S04, S05 and S06 pass their error to the denied state. `signed-out-render.test.tsx`: the S01/S02/S04/S05/S06 targets with a request reference and with `scope_denied`. `retained-connections/contract.test.ts`: the gateway refusal shape. `routing.test.ts`: sentence-case tab labels. `preservation/model.test.ts`: the extended destructive set.
- **QA scripts.** Scripts that measured or opened the review control in service mode now assert that it is absent (`overview`, `collected-source`, `collection-status`, `connections`, `receipt-reader`, `retained-connections`, `remaining`, `evidence`, `source-data`, `infrastructure-cost`, `allocation-policies`); `dialogs-qa` (M03) and `setup-qa` open their screens with `review=1`; `approval-read-qa` waits for `#b09-denied` and recovers with its "Check access again" button.
- **Not changed.** Go, permissions, tenant handling, API contracts, `tokens.css`, amounts and their precision.

### Deviations

- **Row lists lose table semantics in some browsers.** Changing table display drops the table role in Safari and may in other engines; each value is preceded by its CSS-generated label, which assistive technology reads. Not verified with a screen reader.
- **The S01–S06 denied branches are tested by rendering `Denied` with each screen's target and by a source check of the wiring**, not by rendering the screens: they read through `fetch` in effects and the test runner has no DOM.
- **The B09 "Check access again" action** replaces the brief's "hide New query" outright: without any action a member whose access is granted later would have to reload the page.
- **Tab labels are not yet explicit per screen.** Only the generator changed; the explicit en/ko/ar table needs TW (4d).

### Strings for TW review

All new Korean and Arabic strings are drafts by the implementer, not native or TW reviewed: the denied guidance (`deniedGuidance`), the out-of-scope guidance, "Check access again" (권한 다시 확인 / التحقق من الصلاحية مجددًا), "Columns" (열 구성 / الأعمدة), "Environment" (환경 / البيئة), the Arabic `drafts` tab (مسودات الإصدار), and the screen-name sentences in preservation, integrations and bulk copy. "Technical reference" reuses the existing B09 wording. **B08** stays "Billing runs" in English and "정산 실행" / "عمليات التسوية" (settlement runs) in the menu, and "Billing runs and comparison" as its title: a meaning difference for TW and domain review. **B11 vs Billing inquiries naming**: the B11 menu item "Balances and credits" sits directly above the separate "Billing inquiries" item, while the glossary (`docs/ui/terminology/product-glossary.md:170`) prefers "Credits and billing inquiries" for B11; the pre-4c menu text is kept until TW decides. Other menu and title pairs that still differ and need a TW decision: O01, O03, U01, U04, B05, P01, I01, I02, I03, S02, S03, S06, R01, U03.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,796 tests, 1,791 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

**Browser QA.** The bundle was built into `scratchpad/view/dist4694c` and served on port 8860 by a static server that forwards `/api/*` to the collected-FOCUS reader on port 8861 (`tools/focus_overview.py --local-operator --actor reader-company-north --port 8861 --ui-port 8860`, run with `uv run --with-requirements tools/console-service-requirements.txt python -B` from the main checkout) and stubs `/api/v1/session` when a QA cookie is set. Playwright from the HawkEye checkout, Chromium headless shell 1243. Both processes were stopped by PID afterwards.

| Script | Result |
| --- | --- |
| `closing-qa.mjs` | PASS |
| `overview-qa.mjs` | First run FAIL: the review-control count (now 0 in service mode), then the "detached header" probe, which read the hidden `thead` of a row list at 390 px; the probe now skips tables whose header is not rendered. Rerun PASS |
| `collected-source-qa.mjs` | PASS |
| `infrastructure-cost-qa.mjs` | PASS |
| `allocation-policies-qa.mjs` | 1 of 3 runs FAIL at line 229 (document 1 px wider than the viewport in one variant), the known instability recorded in step 4; the next 2 runs PASS |
| `planning-qa.mjs` | FAIL at line 241 (`.planning-header` 125 px at 390 px Arabic), unchanged from step 3 and 4a; the steps before it, which open every screen with `review=1` and find the review control, passed |
| `remaining-qa.mjs` | FAIL, not from this change: 162 findings, all "decorative colored borders rgb(27, 58, 92)" from the navy `button.primary` border. A probe on M01 (ko, 1440) finds the same element in the 4a baseline bundle (`b06d5b2a`, port 8862). No other finding, so the inverted review-control check passed on every remaining screen |
| `approval-read-qa`, `dialogs-qa`, `setup-qa`, `source-data-qa`, `evidence-qa`, `connections-qa`, `retained-connections-qa`, `receipt-reader-qa`, `collection-status-qa` | Edited, not run: they need the API service or the local-operator service, which write to the shared local stores. Syntax checked with `node --check` |

**Measurement scripts** (scratchpad, not committed) gave the 390/320 px table widths, the header heights at seven widths in two states and two languages, the KPI rows and the I01 widths above.

### Correction pass (S1–S3, B11 label, I01 notice)

- **S1 denied sizes in the component** (`state-view.css`): the denied heading is 18/600 at any heading level, the guidance 16 px with `--text-16-lh` and at most 72ch, and the Technical reference summary 14 px. Measured on U01, B03, B09 and S06 (EN, AR, 1440 px) with the API answering 403 `permission_denied`: heading 18px/600 (h2), guidance 16px/400 and 691 px wide, summary 14px on every screen.
- **S2 page-level denial.** U01 and B03 hide their scope or filter form, including "Refresh query" and "New query", on a denial (measured: no form, no query button). B03 passes its error code and request ID, so the Technical reference reads `permission_denied · <request>`. The S06 reconciliation service routes its permission failure through the shared denied state with the target "Reconciliation and differences" (대사·차이 확인 / المطابقة والتحقق من الفروق, the S06 menu label); the former "You do not hold a reconciliation right in this workspace." copy is removed. B09 no longer renders the "Request evidence unavailable" status line on a denial and moves focus to the denied state instead.
- **S3 wrapped tab bars** (`tabs.css`, 1024 px and wider): one 1px `--border-divider` rule under the whole bar, no per-tab rules (a transparent 2px edge keeps tab heights equal), and the 2px underline only on the selected tab. Measured on B09 at 1440 and 1024 px.
- **B11 label.** The menu label is back to its pre-4c text, "Balances and credits" (잔액·크레딧 / الأرصدة والائتمانات); the title and breadcrumb now use the same label (`titles.B11`), and the unused credits page title copy is removed. The naming against the separate "Billing inquiries" item is listed for TW above.
- **I01 notice.** "Rows are unavailable…" (`.remaining-table-state`, also `.ops-table-state`) is no longer capped at 72ch/60ch, so it matches the table width: 358/358 px at 390, 960/960 at 1280 and 1120/1120 at 1440, EN and AR, with the same start edge.
- **Merge.** `origin/main` merged without conflicts (no console changes upstream).
- **Results after the pass:** `npm test` 1,796 tests (1,791 pass, 0 fail, 5 skipped); `tsc` PASS; build PASS; `verify-build` 440 hashes; design check PASS (8 immutable foundations); `git diff --check` PASS; `closing-qa` PASS; `overview-qa` PASS. Bundle rebuilt into `scratchpad/view/dist4694c`.

### Remaining for 4d

- Leading status words on state notices (about 170 usages) and the remaining page boxes: `live-preview-note`, `p05-quiet-note`, `work-policy-note`, `o03-impact-note`, card lists (`receipt-card`, `o03-field-cards`, `entry-card`, `b09-draft-line-cards`), `.b11-historical` and `.b11-hold-record`.
- Table migration to `.data-table` column classes: none migrated in 4c (U02 and S03 remain the only two of 157). Order: B01–B09, P01, S01–S06, M01.
- Labelled row lists for B09, P01 and the other wide tables; B09 dense list with detail; P01 table with detail; U01 related-work position.
- Explicit per-screen tab labels in en/ko/ar (TW); the Approvals tabs now wrap at 1440 px but are not shortened.
- Denied placement on the other `ReadState` screens (S03 intake, preservation lists, P04): the state is correct but still sits below their forms; the S03 collection status client (`import-review/status-api.ts`) has the same gateway-shape gap as S01 had.
- Per-screen plain wording for internal codes (finding 8): `run_too_large_for_sync`, `synthetic-charge-target`, grant IDs, "Unknown (…)" fallbacks, OWNER-n, fixture wording.
- Menu and title pairs listed for TW above, the B08 meaning question and the B11 naming.
- Compact mobile row lists for U02: about 400 px per row today. Target: contract and state on one line, stage and deadline status next, the current deadline only (the original only when it differs), blocker and owner last, and no label on the row-header cell.
- The 320 px header: move My account into the menu drawer or the session row.
- S04: the menu label (Consolidated cost and usage) does not match the normalization content the page shows.
- Denied facts duplicate the guidance (action, target); move the facts into the Technical reference (TW).
- B11 header status wording "not connected".

### Recaptures owed (root)

U02 and U01 at 390 and 320 px (row lists, EN, KO, AR); U01 KPI strip at 1440, 900 and 390 px; I01 documents at 390, 1280 and 1440 px; the header at 768, 900 and 1023 px signed in and as preview (EN, AR), including the open language list and the account menu with the environment line; any denied screen as a member (S01 service view, S04 normalization, B09, U01) with the technical reference opened; a destructive confirmation (preservation purge or normalization discard); a page in service mode and the same page with `review=1`; a tab bar that wraps (B09 at 1440 px); the boxes converged in this step (I01 note, B11 note, P05 notice, B01 feedback and source notice); plus the 4a recaptures still owed (signed-out state, rail hover, StateView skeleton).

## Step 4: header rows, boxes, states and the step 3 carry-forwards

Run in `/private/tmp/hyb4694` on branch `feat/HYB-469-step4` from `4ea5cc51`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed. The scope exceeded one reviewable change, so this branch carries a first part; the remainder is listed under "Not done in this branch".

### Changes

- **Header rows** (`app/App.tsx`, `app/service-shell.css`). The service header is a grid from 768 px. At 1280 px and wider: row 1 brand and environment label at inline-start, header actions at inline-end; row 2 the session cluster, or the "Preview, not signed in" label when there is no session, at inline-end. From 768 to 1279 px: row 1 menu, brand and environment label; row 2 the header actions followed by the session cluster at inline-end, with the workspace label visually hidden. The environment label is truncated at 32ch with `text-overflow: ellipsis`; its full text stays in the element (the accessible name) and in `title`. The environment text is computed once (`environment`) instead of inline. Below 768 px the header is unchanged.
- **Rail hover.** Hover is an underline with no fill; only the selected item (`aria-current`) has the `--surface-active` fill and weight 600, also while hovered.
- **Disclosures on their own row.** U01 `.overview-basis` and B03 `.allocation-source-note` are one-column grids, so the "Source and organization basis" and "Source and calculation evidence" disclosures sit below their paragraph.
- **Pre-launch notice.** Below 768 px it is one line ("Pre-launch service.") with a disclosure for the text; at 768 px and wider it shows the full text as before.
- **U02 closing.** The page tabs (List, Calendar) are removed for U02, so the in-page List/Calendar switch, which already drives `close-view`, is the only view control; the tab bar is hidden on any screen without tabs. The count row is a `.kpi-strip` (`kpi-label`, `kpi-value`) with six explicit columns, three at 1023 px and narrower and two at 639 px and narrower (`.kpi-strip.closing-counts`, correction pass). The list and calendar sections are `.section-rule` sections instead of bordered panels, so the table frame is the only box. The closing table is a `.data-table` with a colgroup: `col-id` contract, stage, two `col-date` deadlines, the two states, and `col-text` (19ch, new, about 180 px) for blocker and owner; stage and the states share the rest (120 px each at 1440 px). Each deadline `2026-11-01 09:00` fits one line.
- **Boxes.** Page box classes converge on the shared rules in `shared/boxes.css`, and their page border, fill and padding declarations are removed: notices `.service-status`, `.connection-notice`, `.evidence-notice`, `.ir-notice`, `.rs-state`, `.ops-status`, `.p07-state` (muted fill, no border, 12/16 padding); panels `.ops-panel`, `.ir-actions`, `.approval-card` (container border, 16/24 padding, no fill; nested panels lose their border).
- **Denied state.** `Denied` takes a required `target` and an `action` (default View / 조회 / عرض) and passes them to the denied evidence, so "Missing action" and "Request target" are concrete instead of "Not available"; the target is the screen title from `planning/copy.ts`. Newly wired screens that showed a generic alert with the raw `scope_denied` or `permission_denied` code: S01 connections, S02 onboarding, S04 local source rows, S05 evidence and S06 reconciliation (their now unreachable `scope_denied` sentences are removed). The shared preserved-evidence `ReadState` shows `Denied` (h4, list title as the target, unique id) for an `AdminError` with failure `denied`, without the duplicate list heading and without "Try again"; this covers S03 received files and waiting approvals and every other `ReadState` list. B09 keeps its own denied wording and a "New query" control; its raw code stays inside the "Technical reference" disclosure.
- **Dialog backdrops.** One rule, `dialog::backdrop { background: var(--surface-muted) }`, in `shared/styles.css`; the page backdrops in `planning.css`, `closing.css`, `live-imports/service.css` and `input-review/style.css` are removed. Before, the default was `--hb-line-strong` and three pages used `--surface-muted` or `--hb-ink`.
- **Page primaries.** Removed: the `users/live.css` live-primary sizing, its `:disabled` progress cursor and its narrow `order: -1`; `.p05-live .live-primary` sizing; `.rs-service .live-primary`. A primary now uses the shared button size (44 px, 12 px inline padding, 16 px text). The shared primary keeps `!important`: a static scan finds about 25 page base button rules of the form `.b08-screen button`, `.remaining-security button`, `.fin-screen button` and similar that set a background and outrank a single class.
- **Destructive confirmations.** `destructive` in `shared/preservation/model.ts` (`preservation.purge`, `preservation.delete_artifact`, `intake.source_abandon`); their `CommandPanel` confirm button is `live-secondary` with `data-destructive`, the others stay `live-primary`; both carry `pv-send`.
- **Tests.** `signed-out-render.test.tsx` checks the action and target in the denied state and that "Not available" is absent; `preservation/model.test.ts` checks the destructive set.
- **QA scripts.** `reconciliation-qa.mjs` waits for the denied state instead of `.rec-error` in its 403 case. No other selector changed: `.closing-views button`, `.closing-list`, `.closing-calendar`, `[data-state-count]` and `[role="alert"]` still match.
- **Records.** `docs/ui/acceptance/B03.md` and `index.md` (FIX stays on `43a675fd`), `docs/design-system.md`.
- **Screen review.** The shared CSS changes every screen's review revision. No other screen has a FIX, so each returns to Ready for review on the new revision. Visibly affected: every screen (header rows, rail hover, backdrops, page tabs hidden where a screen has none); U02 (view switch, KPI strip, table); U01 and B03 (disclosure rows); screens using the converged notice and panel classes (identity, organizations, administration, data collection, the shared operations screens, B09 approval cards, P07); S01 to S06 and the pricing and billing screens in their denied state; the preserved-evidence and intake lists in their denied state.
- **Not changed.** Go, permissions, tenant handling, API contracts, `tokens.css`, amounts and their precision.

### Deviations from the plan

- **Shared primary keeps `!important`** (see Changes).
- **Dialog backdrops use `--surface-muted`,** not the `--hb-ink` named in plan 3.5. `docs/design-system.md` requires only an opaque backdrop; the muted surface was already used by the side sheets and keeps a white dialog with its container border readable.
- **Destructive confirmations use the secondary style,** not a danger fill, so no colour carries the meaning.
- **Header height differs between 768 and 1023 px when signed in:** the actions and the session cluster do not fit one row there, so row 2 wraps. From 1024 px every route has the same header height (113 px in English, 117 px in Arabic, measured below).

### Not done in this branch

- **Tables.** Only the U02 closing table is migrated (with S03 files from step 3, 2 of 157 tables). The other 155 keep the shared padding, header and row rules but not `.data-table` with column kinds; 47 of them already have page colgroups with percentage classes.
- **Leading status words** on state notices: not added. About 170 notice usages (`live-error`, `service-status`, `live-note-rule`, `service-summary`) need a markup change.
- **Page boxes not converged:** rule-bordered notes (`live-note-rule`, `live-preview-note`, `p05-notice`, `p05-quiet-note`, `fin-note`, `b11-note`, `work-policy-note`, `o03-impact-note`), `.infra-source-notice` and `.infra-feedback`, card lists (`receipt-card`, `o03-field-cards`, `entry-card`, `b09-draft-line-cards`) and `.b11-historical`/`.b11-hold-record`.
- **Plan section 7:** B09 dense list with detail, P01 table with detail, I01 stacking, U01 related-work position, and labelled row lists at 640 px and narrower.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,790 tests, 1,785 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Docs format | `python3 -m unittest discover -s tests/docs_format` (repository root) | FAIL, not from this change: the same seven `docs/features/HYB-341/` status findings as steps 1 to 3 |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

New tests: the denied state shows the action and target and no "Not available"; the destructive command set.

**Browser QA.** Run against the step 4 capture bundle, served by a local static server on port 8860 that forwards `/api/*` to an ungated collected-FOCUS reader on port 8861 (`tools/focus_overview.py --local-operator --actor reader-company-north --port 8861 --ui-port 8860` with the sample store ports, started with `-B` from the main checkout) and answers `/api/v1/session` with a stub session when a QA cookie is set. Playwright from `/Users/sw/project/hawkeye/node_modules`, Chromium headless shell 1243. Both processes were stopped by PID afterwards.

| Script | Result |
| --- | --- |
| `closing-qa.mjs` | PASS (18 renders, list/calendar switch, counts, neutral borders) |
| `overview-qa.mjs` | PASS |
| `collected-source-qa.mjs` | PASS (including denied and failed read clearing) |
| `infrastructure-cost-qa.mjs` | PASS |
| `sales-pricing-qa.mjs` | PASS |
| `fx-rounding-qa.mjs` | PASS |
| `commitment-benefits-qa.mjs` | PASS |
| `marketplace-qa.mjs` | PASS (24 captures, no faults) |
| `billing-runs-qa.mjs` | PASS (36 captures, no faults) |
| `allocation-policies-qa.mjs` | Unstable: 3 of 6 runs failed (once at line 86, the search still showing 2 targets right after typing; twice at line 229, a document 1 px wider than the viewport in one variant), then 3 consecutive runs passed. The step 3 bundle passed its one run. A 390 px overflow probe gave 391 px once in four loads on this bundle and never on the step 3 bundle; the cause was not found |
| `planning-qa.mjs` | FAIL at line 241 (`.planning-header` under 90 px at 390 px, Arabic): the header is 125 px, the same as in the step 3 capture bundle, so this is not from this change; the steps before it passed |

**Header measurement.** With and without a stubbed session, on home, closing, imports, allocations, cost pools and users: at 1440 (EN) and 1280 (AR) every route has the same header height (113 and 117 px), the session cluster or preview label on row 2 at inline-end, the environment label truncated; at 1279 and 1024 px the same (113 px); at 768 px signed in, 165 px because row 2 wraps; below 768 px unchanged. No document overflow and no page errors. The pre-launch notice is 45 px (one line with its disclosure) at 390 and 320 px.

### Not yet verified

| Item | Status |
| --- | --- |
| Page and state captures (plan section 8, items 5 and 6) | Pending root capture |
| `review-flow-qa`, `shell-qa`, `accessibility-qa`, `colour-qa`, `reflow-qa`, `entry-qa`, `approval-inbox-qa`, and the `service=local` scripts (`reconciliation-qa`, `connections-qa`, `onboarding-qa`, `evidence-qa`, `source-data-qa`) | Not run; the local scripts need the local-operator service, which writes to the shared local stores |
| ui-designer and code review | Pending |
| Owner screen verification | Pending, after the remaining step 4 parts |

### Design review and correction pass (step 4a)

Root decided to ship this branch as step 4a; everything under "Not done in this branch" moves to step 4c. The ui-designer review of the 4a captures returned **FIX REQUIRED** with one blocker. One correction pass on the same branch and machine, 2026-12-03, then `origin/main` (`8831f1e7`) merged in:

- **B1, U02 KPI strip** broke into five plus one cell with a stray rule because `.closing-counts` lost to `.kpi-strip`. Now `.kpi-strip.closing-counts` sets six columns, three at 1023 px and narrower, two at 639 px and narrower; measured as one row at 1440 px (EN, AR), two at 900 px, three at 390 px. `docs/design-system.md` gains the rule to use explicit column counts when the cell count is known.
- **D2 condition, dialog borders.** `.closing-detail`, `.planning-detail`, `.planning-menu-dialog` and `.ir-dialog` move from `--border-divider`, and `.live-upload-review` from `--border-input`, to `1px solid var(--border-container)`. The shared `dialog`, `m01-confirm` and `m02-confirm` already used it; `mysec-end` keeps no border only where it fills the viewport below 768 px.
- **Note 1, U02 row rule.** The page `.closing-list th, td { padding: 8px }` override is removed; `tbody th` and `td` share `border-block-end: 1px solid var(--border-divider)` and the sticky row header has `background-clip: padding-box`. The first row's header and cells end at the same pixel in EN and AR.
- **Note 2, U02 widths.** New `col-text` (19ch) for blocker and owner; the deadline cells render on one line.
- **Note 3, header.** At 1279 px and narrower, where the workspace label is hidden, the workspace value is `--weight-regular` in `--text-muted`.
- **Note 4, denied state.** The reason line of the denied state has `margin-block-start: var(--space-12)`.
- **Note 6, S06 Arabic primaries.** A probe with `.rs-service` buttons on the Arabic reconciliation route computed 14 px from the shell-wide `.planning-app button` rule (no S06 page rule sets a size). Only `button` is removed from that rule, so every console button now uses the shared 16 px text (inputs and selects keep 14 px). After the change the probe gives 16 px; the header heights are unchanged (113 px at 1024 px and wider in EN, 117 px in AR).
- **Accepted deviations** (recorded by the review): dialog backdrops on opaque `--surface-muted` instead of `--hb-ink`; destructive confirmations in the outlined secondary style instead of a danger fill.

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,790 tests, 1,785 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| `closing-qa.mjs` | against the rebuilt bundle on port 8860 | First run FAIL at line 41 (document wider than the viewport in one variant); a rerun with diagnostics PASS, the widest case 391 px at EN 390 px from two header account-menu buttons after the viewport shrinks from 1440 px, inside the script's 1 px tolerance |
| `planning-qa.mjs` | same | FAIL at line 241 as before (`.planning-header` 125 px at 390 px Arabic, the same as the step 3 bundle) |

### Step 4c (carried)

- **D1, header 768 to 1023 px.** The language control shows only its code chip there, with the full language name kept as its accessible name, so row 2 fits and the header is 113 px (117 px Arabic) at every width from 768 px.
- **Shared `.kpi-strip` adoption on U01.**
- **Most urgent:** U02 and I01 at 390 px.
- Everything under "Not done in this branch" above: the remaining 155 tables, leading status words, the unconverged page boxes and plan section 7.
- **Recaptures owed:** signed-out state in EN and AR; member denied state on S01 and S06; rail hover; an open dialog with a destructive confirmation; the StateView skeleton.

## Step 3: tables, boxes, state views and canvas

Run in `/private/tmp/hyb4693` on branch `feat/HYB-469-step3-boxes` from `2c75915f`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed.

### Changes

- **Canvas.** `--c-page` is `--surface-base`. The developer preview strips (`.preview`, `.planning-preview`) and the service review-tools bar (`.planning-review-tools`) are `--surface-base` with their bottom `--border-divider`.
- **Table spec** in the new `shared/table/table.css`; the table rules moved out of `shared/styles.css`, which is now 1,192 lines.
  - Header and body cells: minimum 44 px (`--control-h`; the header was 40 px), 12 px inline and 8 px block padding.
  - Header: 14/20 600 in `--text-body` on `--surface-muted` with a `--border-container` rule (it was muted text over a divider). Only `thead` headers are sticky and may wrap; `.th-label` clamps a header to two lines without changing its text.
  - Row states: hover, `aria-selected`/`aria-current` and a checked row checkbox paint every cell with `--surface-active`, including a row header `th` and a sticky first column (`:first-child` selector, so it outranks page sticky-column fills such as `.allocation-table :is(th, td):first-child`); selected rows are also 600.
  - Cell roles: `.cell-secondary` (14/20 muted), `.cell-id` (mono 14/20, no mid-token wrap), `.cell-num` (end-aligned, tabular, no wrap). Arabic secondary lines in cells (`small`, `.muted`, `.live-sub`, `.pv-sub`, `.cell-secondary`) use a 20 px line height; the cell keeps the 24 px rule.
  - Fixed layout is opt-in through `.data-table` with `<colgroup>` width classes (`col-select`, `col-id`, `col-name`, `col-state`, `col-date`, `col-count`, `col-amount`); inside it cells wrap at word boundaries and break an over-long token only when it cannot fit (`overflow-wrap: break-word`), so nothing overlaps the next column.
- **Box rules** in the new `shared/boxes.css`: `.section-rule`; `.panel`/`.box-panel` (container border, padding 16, 24 at 1280 px and wider, no fill, a nested panel loses its border and padding); `.box-notice`; `.kpi-strip` with `.kpi-label`/`.kpi-value`. The shared classes converge on them: `.panel`, `.record-card`, `.state`, `.table-wrap` and the list-panel context drop their fill and use the container border; `.notice` drops its border and uses body text; `.stats`/`.stat` become a KPI strip (divider rules, no leading rule at the start of a row, 16/12 padding, label 14/20 600, value 24/32 600 without wrapping). `.planning-panel`, `.planning-form`, `.planning-document` and U01's `.unified-panel` use the panel rule; a `StateView` inside a `.planning-panel` loses its own border.
- **Prose width.** `:where(p)` is at most 72ch, 60ch in Arabic, with zero specificity so page widths win; paragraphs in cells, definitions, list items and labels are not limited.
- **StateView.** No fill and a `--border-container` border (it was the input border). Loading renders a static three-bar `--surface-muted` skeleton (`aria-hidden`, no animation) above the existing text and `SlowReadHint`. New `Denied` and `isDenied()` in `shared/state-view/SignedOut.tsx`; U01 shows the denied state for `permission_denied` or `scope_denied` instead of its generic unavailable panel with the raw code. The shared reader request maps a 403 whose body `code` is `permission_denied` (the gated Go reader's refusal) to `permission_denied`; every other mapping is unchanged.
- **Carry-forwards.**
  - **Page primary fills removed.** The shared rule `:is(.primary, .live-primary)` sets the fill, border and text colour with `!important`, so page base button rules cannot outrank it; its hover excludes blocked controls; the blocked rule (higher specificity, also `!important`) still wins over a primary. Removed page fills: `.allocation-primary`, `.infra-primary`, `.pricing-primary` (fill and hover; layout kept), `.b05-primary` (fill and the underline hover; layout kept), `.authority-primary` (both rules), `.security-actions button:first-child`, `.remaining-security .live-primary` (it used the hover navy as its rest fill), `.rs-service .live-primary` (fill, colour, weight and border; size kept) and `.b09-final-actions button.primary` (border). The page base button colours in `.allocation-screen button` and `.infrastructure-cost button` are removed. TSX: the allocation policies (B03), infrastructure cost, sales pricing (two), FX and rounding and the result-authority proposal and decision buttons use `className="primary"` (keeping `pricing-primary` and `b05-primary` for layout), and the identity check form's submit button gains `primary`. The b05 disabled-field colour rule is removed.
  - **Blocked controls.** No fill (`transparent`), `--border-divider` border, `--text-muted` text, so there is no white patch on a muted surface.
  - **Row hover** paints the whole row, row header included (above).
  - **Rail hover.** The service navigation hover is `--surface-muted` with an underline; the selected item keeps `--surface-active` and 600 and shows no underline on hover.
  - **Arabic secondary lines** in cells: 20 px (above).
  - **`--surface-nav`.** B06 pressed account buttons use `--surface-active`; the B06 group-table `tr[aria-current="true"]` fill is removed (the shared row rule paints its cells); the live-upload review dialog backdrop uses `--surface-muted`.
  - **Table overlaps.** S03 files table (`imports-service/Files.tsx`): `.data-table` with a colgroup (file, `col-id` document, `col-state`, checks, `col-count` rows, `col-date` received); its mono IDs wrap only by `break-word` instead of `nowrap`, so the document ID no longer runs over State in the inherited fixed layout (`.remaining-security .live-table table`). P02 integrations: mono values in table cells (`.live-mono:not(.p02-wrap)`) no longer use `nowrap` at 768 px and wider; they break only when they cannot fit, which covers the Arabic `evidence_preservation` value.
  - **Tab label.** English tab labels keep `MFA` and `ERP` upper case (`planning/copy.ts`).
  - **Entry footer at 320 px.** At 400 px and narrower the entry footer row gap is 8 px (it was 12) and the L01–L03 footer links are 8 px apart between rows (they were 16, on top of their 44 px targets); in the service entry the footer link groups get an 8 px row gap below 768 px.
  - **B03 totals.** The narrow-breakpoint `.allocation-input-totals { grid-template-columns: minmax(0, 1fr) auto }` is removed, so every width uses `minmax(10ch, 1fr) minmax(0, max-content)`.
  - **Tab scrollbar.** The tab row has 4 px block-end padding between the underline and the scrollbar, and the thumb is `--border-divider` at rest and `--border-input` on hover or focus within.
- **QA scripts.** No selector changed. `approval-inbox-qa`, `claim-history-qa` and `credits-cases-qa` accept `rgb(195, 203, 211)` (`--border-container`, the new table header rule) in their neutral-border check; after the correction pass they exclude primary buttons from it instead of accepting the primary fill colour.
- **Records.** `docs/ui/acceptance/B03.md` and `index.md` (FIX stays on `43a675fd`), `docs/design-system.md`.
- **Screen review.** The shared CSS changes every screen's review revision. No other screen has a FIX, so each returns to Ready for review on the new revision (plan section 9); browser-local review records become stale.
- **Not changed.** Go, permissions, tenant handling, API contracts, `tokens.css`, amounts and their precision.

### Deviations from the plan

- **Fixed table layout is opt-in** (`.data-table`), not global. Of 104 tables, 47 have a colgroup, many without widths for every column, and many rely on `nowrap` cells; forcing fixed layout on all would create the overlaps the spec forbids. Only the S03 files table is migrated; the other tables keep their layout and get the shared padding, header, row-state and cell-role rules.
- **The nine `max-height` table wrappers are kept.** The plan requires confirming bounded paging per table before removing each; that was not done in this step.
- **The 28 page panel, card and notice classes are not all replaced.** The shared classes (`.panel`, `.record-card`, `.state`, `.notice`, `.stats`, `.table-wrap`, `.planning-panel`/`-form`/`-document`, `.unified-panel`, `StateView`) follow the box rules; page-specific box classes keep their rules. The leading status word in notices is a markup change and was not made.
- **One StateView is not wired everywhere.** The skeleton is in `StateView`; the denied state is wired into U01 and, after the correction pass, the screens listed there. Other screens keep their own loading, empty and error panels.
- **Blocked controls have no fill** (`transparent`) instead of the base fill of plan 3.3, following the step 1 carry-forward (no white patch on muted surfaces); this matches Carbon and Primer, which mark disabled controls by muted text and border rather than a light fill.
- **Table header text is body colour,** following the Carbon data-table header (primary text on the header layer); the plan left the colour open.
- **The live-upload dialog backdrop** uses `--surface-muted`, not `--surface-base` from the plan's `--surface-nav` mapping, so the dialog stays distinguishable from the page.
- **`.live-primary` is a shared primary.** It was filled only inside `.remaining-security`, `.rs-service` and `.p05-live`; elsewhere (for example the B09 approval card and shared selection bar outside those wrappers) it now also gets the navy fill.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,789 tests, 1,784 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Docs format | `python3 -m unittest discover -s tests/docs_format` (repository root) | FAIL, not from this change: the same seven `docs/features/HYB-341/` status findings as steps 1 and 2 |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

New tests: the skeleton appears only for loading and is `aria-hidden`; the denied state in EN/KO/AR has no button and no raw code, and `isDenied`; a 403 with `code: "permission_denied"` maps to `permission_denied` while `code` at another status stays `service_unavailable`; English tab labels `MFA`, `ERP` and `Payment Terms`.

**Spot render (not the capture set).** The production build served by `vite preview` without a session or readers, opened with Playwright 1.59.1 headless Chromium. Document width equal to the viewport on `/login` EN/AR at 320 px and `/home`, `/cost-pools`, `/screens`, `/users` and `/allocations` (AR) at 1440 px, no page errors; the body background is white. With probe elements injected on `/users` at 1440 px: a blocked button is transparent with a `rgb(220, 225, 229)` border and `rgb(86, 97, 108)` text, also when it is `.primary`; an enabled `.primary` is `rgb(27, 58, 92)` with white text; `thead th` is 44 px, `rgb(243, 245, 247)` with a `rgb(195, 203, 211)` rule, body-colour 14/20, sticky; `tbody th` is static; `td` is 44 px with 8/12 padding; a `.stat` has 16/12 padding, a divider rule and a 14 px 600 label; a paragraph is limited to 604.8 px (72ch). The L01 footer links at 320 px are 52 px apart between rows (44 + 8) in EN and AR. No table rendered with data, because the readers were not running.

### Not yet verified

| Item | Status |
| --- | --- |
| Page and state captures (plan section 8, items 5 and 6) | Pending root capture with the sample workspace and readers |
| The S03 document ID and P02 Arabic `evidence_preservation` overlaps | Not rendered with data; fixed by the rules above, pending capture |
| `review-flow-qa`, `shell-qa`, `accessibility-qa`, `colour-qa`, `reflow-qa`, `entry-qa`, and the QA scripts whose neutral-border sets changed | Not run |
| WCAG 1.4.12 text spacing in Arabic (plan 8.7) | Not run |
| ui-designer and code review | Pending |
| Owner screen verification | Pending, after step 4 |

### Correction pass after the step 3 reviews

The ui-designer and code reviews both returned CHANGES REQUIRED. One correction pass, same branch and machine, 2026-12-03:

- **Design B1, S03 checks column.** The 32 % `th:first-child` rule in `imports-service/intake.css` is removed. The colgroup is file `col-name` (28ch), document `col-id`, `col-state`, checks `col-detail` (new, 22ch, so "Allowed fields:" fits one line), `col-count`, `col-date`. Ordinary `.data-table` cells use `overflow-wrap: normal`; `overflow-wrap: anywhere` applies only to `.cell-id` (and the S03 `.pv-id` values in the files table), and the page rule outranks the preservation table's `anywhere` on every cell.
- **Design B2, P02 unknown codes.** `Code` and the capability list render an unknown code through the new `UnknownCode`: the label, then an inline-block unit `(<bdi dir="ltr" class="live-mono cell-id">code</bdi>)`, so the label wraps before the code and both parentheses stay with it. The `live-codes.ts` string helper is unchanged for plain-text uses.
- **Design R1, header composition.** Compared at EN 1440 px on home, closing, imports, allocations and cost-pools against a build of `2c75915f`, in preview and with a stubbed service session: the header boxes are identical, so the defect came from step 2, not step 3. Fixed in `app/service-shell.css` at 768 px and wider: the header aligns its items to the start of row 1 (`align-items: flex-start`, `align-content: center`); the brand, the environment label and the preview label are 44 px flex rows, so they centre on the first control row; the header actions take `margin-inline-start: auto` inside `.planning-header-end` and the session cluster has none, so the utilities always sit together at inline-end. Re-rendered: at 1440 px the brand top equals the first control row on every route; on closing and imports the actions end 16 px before the session cluster instead of starting next to the environment label; AR mirrors; below 768 px the header boxes match `2c75915f`. The header still takes one or two rows depending on the environment label's length.
- **Code 1, media order.** The `.table-wrap` max heights at 1023 px (520) and 639 px (440) and the coarse-pointer checkbox column (56 px, 24 px boxes) move from `styles.css` into `table/table.css` after its base rules.
- **Code 2, QA masking.** `approval-inbox-qa`, `claim-history-qa` and `credits-cases-qa` no longer accept `rgb(27, 58, 92)`; they exclude `:is(.primary, .live-primary)` elements from the border collection and keep `rgb(195, 203, 211)`.
- **Code 3, denied state.** The shared `request()` now maps a 403 whose body has no `error` and whose `code` is `permission_denied` to `permission_denied` (before: `service_unavailable`). A non-string or empty `error` now also gives `service_unavailable` instead of passing the value through. `error` codes such as `scope_denied` are unchanged. The screens that read through `request()` and show a generic alert now render `Denied` for `permission_denied` or `scope_denied`, with their toolbar query controls kept: U01, infrastructure cost, allocation policies (B03), sales pricing, FX and rounding (B05, its source toolbar stays above the state), commitment benefits (B06), marketplace (B07), billing runs (B08) and collected source data. B02 (`/meters`) does not read through this path and is unchanged. Other denial codes (`actor_revoked`, `revoked`, `forbidden`) keep each screen's existing denied wording.
- **Code 4, role and copy.** `Denied` renders with `role="alert"` (`fromAction`), because it replaces an alert after a load. Its guidance is read-only: "This account cannot view this data. Ask someone who has access to it." / 이 계정으로는 이 데이터를 볼 수 없습니다. 접근 권한이 있는 사람에게 요청하세요. / لا يمكن لهذا الحساب عرض هذه البيانات. اطلب ذلك من شخص لديه صلاحية الوصول إليها. U01 names the overview: "This account cannot view the billing overview. Ask someone who has access to the overview." / 이 계정으로는 통합 빌링 현황을 볼 수 없습니다. 현황 접근 권한이 있는 사람에게 요청하세요. / لا يمكن لهذا الحساب عرض النظرة العامة على الفوترة. اطلب ذلك من شخص لديه صلاحية الوصول إليها. KO and AR are AI drafts pending native-language review. `StateView` gains an optional `guidance` override.
- **Code 5, destructive confirms.** `.live-primary` now fills every `CommandPanel` confirm button, including destructive commands such as `preservation.purge`. Step 4 decides whether destructive confirmations use a danger or secondary style (plan, "Step 3 review carry-forwards").
- **Plan.** `plan.md` gains "Step 3 review carry-forwards" for step 4.

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,789 tests, 1,784 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace and comments | `git diff --check`; added lines scanned | PASS; none |

**Spot render (not the capture set).** With every API call except `/api/v1/session` answered by 403 `{code: "permission_denied"}`, `/home` EN and AR, `/allocations` KO and `/cost-pools`, `/rates`, `/exchange-rates`, `/commitments`, `/marketplace` and `/billing-runs` EN at 1440 px show the denied state with `role="alert"`, no retry and no raw code. The state still lists its "Missing action" and "Request target" facts as "Not available"; step 4 carries this. Collected source data was not rendered in this state. The S03 and P02 tables were not rendered with data.

### Code re-review follow-up

The code re-review closed the earlier findings and raised two items, fixed on the same branch and machine on 2026-12-03 (after root's commit `979584ea`, S03 `col-date` 18ch and `col-count` 8ch, which is kept).

- **QA scripts and the denied state.** `sales-pricing-qa.mjs` (one 403 `permission_denied` case), `fx-rounding-qa.mjs` (a 403 `permission_denied` and a 403 `scope_denied` case) and `collected-source-qa.mjs` (the 403 `scope_denied` case; the 503 `source_busy` case is unchanged) no longer expect the old error panel and its "Reset row and retry" or alert button. They assert `[data-kind=denied]` with `role="alert"`, no button or link inside it and no raw code in its text, then recover through the toolbar: New query on B04 and B05 (the last `.b05-toolbar` button for the scope case) and Refresh query on collected source data.
- **P02 unknown codes outside tables.** The wrap override is now `.p02-live .p02-code-ref > .cell-id` everywhere, not only inside `td`, so codes in `dd`, `p`, `li` and `.p02-tag` wrap as well. `UnknownCode` inserts `<wbr>` after each underscore, so a long code breaks at a word boundary first.
- **Browser QA run.** These were run against the step 3 build, served by a local static server on port 8860 that forwards `/api/*` to an ungated collected-FOCUS reader on port 8861. The reader was started for this run (`tools/focus_overview.py --local-operator --actor reader-company-north --port 8861 --ui-port 8860` on the existing local sample stores, from the main checkout because only it has the local verification environment file; started with `-B`, so it wrote nothing there). Playwright 1.59 from `/Users/sw/project/hawkeye/node_modules`, Chromium headless shell 1243. Both processes were stopped by PID afterwards. The production build's `provenance-and-notices` close hook fails when `--outDir` is outside `apps/console`; the bundle itself is written.

  | Script | Result |
  | --- | --- |
  | `sales-pricing-qa.mjs` | PASS (`{"passed":true}`; its "source-denial retry" step passed) |
  | `fx-rounding-qa.mjs` | PASS |
  | `collected-source-qa.mjs` | PASS (including "denied and failed read clearing" and neutral borders in six variants) |
  | `billing-runs-qa.mjs` | PASS (36 captures, no faults) |
  | `marketplace-qa.mjs` | PASS (24 captures, no faults) |
  | `commitment-benefits-qa.mjs` | PASS |
  | `allocation-policies-qa.mjs` | PASS |

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,789 tests, 1,784 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace and comments | `git diff --check`; added lines scanned | PASS; none |

## Step 3a: signed-out state

Run in `/private/tmp/hyb469` on branch `feat/HYB-469-visual-tokens`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for each run, then removed.

### Changes

- **Shared reader request.** `modules/sources/pages/live-imports/api.ts` maps a missing session to `ServiceError("unauthenticated")`.
  - It maps any HTTP 401, whether the body is JSON, empty, `null` or HTML.
  - It also maps a body whose `code` or `error` is `unauthenticated`.
  - The gated Go reader sends its refusal in `code` (`apps/api/server/errors.go:31-32`). The local Python readers send `error`, which is where codes such as `scope_denied` come from.
  - All other mappings are unchanged.
  - A successful `null` body no longer throws on `delete body.request_id`.
- **Own-transport readers.** These now refuse a 401 as `unauthenticated` **before** parsing or validating the body, so the code never becomes `invalid_response` or `response_invalid`:
  - claim history, credits and cases, and approval inbox (`api.ts`; their `safeFailure` also maps `code`/`error` `unauthenticated`);
  - retained connections (`api.ts`);
  - import review (`api.ts` and `status-api.ts`).
- **Two states, chosen by whether a service session exists.**
  - **No service session (preview mode):**
    - kind `signed-out`: "Signed out" / 로그인되지 않음 / لم يتم تسجيل الدخول, with the reason;
    - a `Sign in` link built as a relative reference `?…service=api&lang=…#route`. It never uses the pathname, so a protocol-relative path cannot redirect off-site.
  - **Inside a service session (session revoked or expired):**
    - kind `session-ended`: "Your session ended" / 세션이 종료됨 / انتهت جلستك, with the reason;
    - a `Sign in again` button. It calls the new `ServiceContext.endSession`, which runs the shell's existing `retireAuthentication(session)`, so the shell drops the session and shows its "ended" sign-in. If `endSession` is absent, it calls `signOut`.
  - In both states there is no retry, and `StateView` shows the reason alongside the action.
- **Screens.** These modules render the state instead of their generic alert when the code is `unauthenticated`:
  - overview;
  - infrastructure cost, allocation policies (B03), sales pricing, FX and rounding, commitment benefits, marketplace;
  - billing runs, claim history, approval inbox, credits and cases;
  - onboarding, connections, retained connections (S01 collected connections);
  - import review (receipts; a collection-summary 401 is passed to the screen), live imports, source data, collected source data, evidence, local reconciliation.
- **Requery controls.** While a screen is signed out, its toolbar requery button carries `aria-disabled="true"` and `aria-describedby="signed-out-title"`, uses the blocked style and does nothing when pressed. The button is "Refresh query" / 새로 조회 or "New query" / 새 조회 in overview, collected source data, claim history, billing runs, approval inbox, credits and cases, sales pricing, infrastructure cost, marketplace, FX and rounding, allocation policies and commitment benefits. Filters, Search and Reset scope are unchanged.
- **Action style.** The sign-in action in both states is the outlined default button: inline-flex, 44 px minimum height, 16 px inline padding, `--border-control` border on `--surface-page`, 16/24 weight 600, no underline, square, a standard focus-visible ring with a 2 px offset. It sits at inline-start, and at a container width of 600 px or less it keeps its own width. The bordered box itself is unchanged (step 3).
- **Header.** "Preview, not signed in" (미리보기 · 로그인하지 않음 / معاينة، لم يتم تسجيل الدخول) in `--text-muted` 14/20 when there is no service session.
- **Styles loading.** No explicit global import was added, and the first-pass `main.tsx` import was removed. `state-view.css` is in the bundle through the static import chain `App.tsx` → `planning/CandidateWorkbench.tsx`. The built CSS contains the new rules.
- **Records.** `docs/ui/acceptance/B03.md` and `docs/ui/acceptance/index.md` record the further change pending on B03.
- **Not changed.** Nothing in Go, permissions, tenant handling or the API contract.

### Results (after the correction pass)

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,778 tests, 1,773 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |

The new unit tests cover:
- the shared request: 401 with `code`, empty, `null` and HTML bodies; 403, 502 and 503 and a network failure unchanged;
- claim history, credits and cases, and approval inbox: 401 with and without a body, `code`/`error` `unauthenticated` at another status, 403 still `permission_denied`, 503 still `service_unavailable`;
- import review, retained connections and collection status: 401 before validation; 403 `scope_denied` and malformed 403 unchanged;
- the sign-in link, including a `//evil.example` pathname that stays same-origin;
- both states in EN/KO/AR: the preview link with no button and no retry, and the session button with no link;
- the requery-block attributes;
- the thirteen-kind vocabulary.

### Review findings and dispositions

| Finding | Disposition |
| --- | --- |
| Code B1: inside a session, the sign-in link reloaded the same URL | Fixed: the `session-ended` state hands the loss to `retireAuthentication` |
| Code B2: protocol-relative pathname could redirect off-site | Fixed: relative reference; tested |
| Code C1: claim history, credits and cases, and approval inbox never reached signed-out | Fixed in each `load` and `safeFailure`; tested |
| Code C1: the verification record claimed a global CSS import and misattributed the body field | Corrected above |
| Design B1: S01 showed `invalid_response` | Fixed: own-transport readers check 401 before validation (retained connections, import review, collection status) |
| Design B2: action style | Applied |
| Design B3: requery controls while signed out | `aria-disabled` with the reason |

### Not yet verified

| Item | Status |
| --- | --- |
| Rendered captures of the signed-out and session-ended states | Root captured signed-out on home EN/KO/AR 1440, KO 390 and 320, connections, imports, approvals and cost-pools; session-ended on home KO and AR 1440 (EN raced a real 403 for a member account); "Sign in again" reaches the sign-in page. Reviewed by the ui-designer. |
| A screen-level test of each screen switching from retry to sign-in | UNVERIFIED. The state is covered through the shared component and the readers; screen load effects do not run in static rendering. |
| A live session that is revoked mid-use against the gated API | UNVERIFIED |
| ui-designer and code re-review | Passed before merge in PR #718 |
| Owner screen verification | Pending |

## Step 1: tokens

Run in `/private/tmp/hyb4691` on branch `feat/HYB-469-step1-tokens` from `c274ee23`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed.

### Changes

- **Token layer** in `packages/design-system/styles/console.css`; `tokens.css` is unchanged.
  - `--space-4` … `--space-48` and `--space-section` (24 px, 32 px at 1024 px and wider).
  - `--surface-base`, `--surface-muted`, `--surface-active`; `--border-divider`, `--border-container`, `--border-input`. Each refers to the existing `tokens.css` colour of the same value, so the file holds no colour literal.
  - `--text-12` … `--text-32` with `--text-N-lh` line heights, written as unitless ratios (`calc(20 / 14)`) so that descendants with another size do not inherit a fixed pixel line height; `--text-mono-14`; `--weight-regular`, `--weight-strong`.
  - `--control-h` 44 px; `--control-h-compact` 44 px, and 36 px only under `(pointer: fine) and (not (any-pointer: coarse))`.
  - `--fill-primary`, `--fill-primary-hover` (brand 700 and 800).
  - Role aliases for the `tokens.css` names the console uses: `--surface-page`, `--surface-table-head`, `--surface-flow`, `--surface-disabled`, `--surface-hover`, `--surface-primary`, `--border-control`, `--border-row`, `--border-nav`, `--border-section`, `--border-header`. `--surface-nav` is unchanged until step 2. The design-module prototype uses none of these names except `--surface-page`, whose value is unchanged.
- **Console aliases** in `apps/console/src/shared/styles.css`: `--type-h1-size`, `--type-metric-size` (24), `--type-h2-size` (18), `--type-h3-size` (16), `--type-label-size` (14), `--type-small-size`, `--type-footer-size` (12); `--ui-size`, `--ui-small`, `--ui-caption`; `--ui-control-h`, `--ui-row-h`, `--ui-tabs-h` (`--control-h`); `--ui-gutter` (32/24/16 from the spacing tokens); `--navy`, `--line`, `--muted`, `--c-*` (`--c-page` unchanged until step 3).
- **Arabic.** The Arabic body is 16 px with line height 1.8; table cells, buttons, inputs, selects, summaries, labels and tabs are 24 px. The one page rule that gave Arabic table cells 1.8 (`import-review/screen.css`) now leaves them to the shared rule.
- **Codemod** over the 80 changed CSS files (the codemod script is local to the session):

  | Group | Declarations changed |
  | --- | ---: |
  | Spacing (padding, margin, gap) | 2,989 |
  | `font-size` | 911 |
  | `font-weight` | 524 |
  | `line-height` (paired with the rule's size token, or `--hb-lh-arabic` in Arabic rules) | 191 |
  | Colours, borders and other `var()` references | 632, including all 76 colour literals |
  | Control heights | 90 |
  | Focus outlines (`--hb-focus-w` with `--focus-ring`) | 30 |
  | Removed: page h1 size, weight and line height | 16 |
  | Removed: page control heights equal to the shared 44 px | 60 |
  | Removed: page blocked-state fills, borders, colours and opacity | 49 |
  | Removed: the overview's local `--ui-size` and `--ui-small` | 2 |

  Remaining literals that the guard allows: 7 one-pixel hairlines, 11 negative offsets, 6 relative or `calc()`/`clamp()` values, and the two whitelisted values (the unchanged 112 px close-button reservation and the 60 px declaration-row alignment). Eighteen line heights in rules without a font size keep their literal value.
- **One blocked style.** `:is(button, input, select, textarea, [role="button"]):is(:disabled, [aria-disabled="true"])` and the hover of an `aria-disabled` button use the base fill, `--border-input` and `--text-muted`, with opacity 1. The four declarations are `!important` so that page fills, including primary fills, cannot override a blocked state. The shared, overview, state-view and every page `:disabled` colour rule converge on it; the `.primary:disabled` rule is removed.
- **Primary.** The shared `.primary` and every page primary (`allocation-primary`, `infra-primary`, `pricing-primary`, `b05-primary`, `authority-primary`, `live-primary`, the security action) use `--fill-primary` with `--fill-primary-hover`.
- **Type roles.** Page h1 rules are removed, so the shared h1 is 24/32 600. Overview KPI labels are 14/20 600 and KPI values 24/32 600. `.ops-billing-summary` keeps 32/40. Amount values (`.amount-value`, the overview money `bdi`) do not wrap.
- **Guard.** `apps/console/src/shared/style-tokens.test.ts`, added to `npm test`, parses declaration values only and fails on colour literals, untokenized `font-size` or `font-weight`, spacing outside the tokens and allowed forms, and undefined custom properties (names set from TSX inline styles count as defined). Its last case checks that `label:has(#b06-search)` is read as a selector. Appending a rule with a hex colour, a 15 px size, 10 px padding and an undefined name to a screen file made four of its five cases fail; the file was restored.
- **Documents.** `docs/design-system.md` (the spacing scale, rhythm, type, control and guard rules replace "no automatic rounding" and the single 24 px gap), [step1-deltas.md](step1-deltas.md) regenerated from the final codemod with its deviations, and `docs/ui/acceptance/B03.md` and `index.md`.
- **Not changed.** `tokens.css`, the review-revision mechanics in `vite.config.ts`, the canvas (`--c-page`) and the utility bar, which move in step 3, and every TSX file.

### Deviations from the plan

- **Page overrides are reduced, not all deleted.** Page h1 type, page control heights, page blocked colours and the local `--ui-*` values are deleted. Page button and primary fills, borders and colours are kept but now resolve to the same tokens as the shared rules. Deleting them would let generic rules such as `.planning-app button` (14 px) and `.planning-tabs button` (no border) win where the page rules override them today.
- **Line-height tokens are ratios.** `--text-N-lh` gives the paired pixel height for its size without fixing that height for descendants.
- **Selected rows with `#f0f1f2`** map to `--surface-active` (selected), not `--surface-muted`; control borders with `#b9bec3` or `#b8bdc2` map to `--border-input`, not `--border-container`, so that field outlines keep their contrast.
- **Fixed rhythm by selector.** The shared label (4 px to its field) and h2 (12 px to its content) rules already match; no page selector was changed for those roles beyond the scale mapping.
- **The control-height and close-button deviations** are listed in [step1-deltas.md](step1-deltas.md).

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,783 tests, 1,778 passed, 0 failed, 5 skipped |
| Style guard alone | `npx tsx --test src/shared/style-tokens.test.ts` | PASS: 5 tests |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only. The built CSS keeps the fine-pointer query and the blocked rule. |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Docs format | `python3 -m unittest discover -s tests/docs_format -v` (repository root) | FAIL, not from this change: the OKF status test flags seven `docs/features/HYB-341/` files that this change does not touch |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

### Not yet verified

| Item | Status |
| --- | --- |
| Page and state captures (plan section 8, items 5 and 6) | Root captured 22 routes × EN/KO/AR at 1440 px and KO at 390 px before (main f540dced) and after, signed in with sample data and readers; row hover and input focus on home EN/KO/AR; primary-button focus reached by keyboard on users EN/KO/AR (3 px solid ring); home, closing and reconciliation at 320 px. The ui-designer reviewed a subset (see the step 1 review notes in the plan); the remaining routes were captured but not individually reviewed. Selected tab, notices, skeleton and empty states and the open review cluster were not captured separately. |
| Computed checks | Select border rgb(141, 148, 156) on white 3.07:1; select height 44 px on a desktop pointer; `document.fonts` shows IBM Plex Sans, Sans KR and Sans Arabic 400/600 and Plex Mono loaded on EN, KO and AR; document scroll width 320 at 320 px on home, closing and reconciliation; no dt/dd overlap in the B03 totals on EN, KO and AR. `colour-qa`, `accessibility-qa`, `review-flow-qa`, `shell-qa` and `reflow-qa` were not run. |
| The close-button reservation | Kept at the existing 112 px; not changed by step 1 |
| ui-designer and code review | Design PASS WITH NOTES, follow-up PASS (merged in PR #719) |
| Owner screen verification | Pending, after step 4 |

## Step 2: page header, tabs and chrome

Run in `/private/tmp/hyb4692` on branch `feat/HYB-469-step2-header` from `6e07806d`, on the MacBook Pro (`machine:macbook_pro`), on 2026-12-03. `apps/console/node_modules` was linked entry by entry to the main checkout's installed packages for the runs, then removed.

### Changes

- **One page header** (`shared/page-header/PageHeader.tsx`, `page-header.css`). Rows: breadcrumbs (14/20), then the title row with the title and tags at inline-start and a new `review` slot at inline-end, then an optional description and the `actions` row. The title row is a two-column grid, so the review cluster follows the title in source order and can never wrap before it; below 1024 px it is one column and the cluster takes its own row. A header with no crumbs renders no breadcrumb. The class is `page-header` only; the `planning-page-header` hook is retired.
  - Consumers: the service shell (every business screen), the screen directory tool page (its hand-made header is replaced) and the remaining entry shell (`RemainingEntryShell.tsx`), which gains a page title and the review cluster in the header; its footer no longer renders the review.
- **Review cluster** (`shared/ReviewPanel.tsx`, new `shared/review-panel.css`). The visible "Screen design review" label is removed; the region keeps it as `aria-label`. The cluster shows the screen ID and revision in a `bdi dir="ltr"` mono 14/20, `#review-status` at 14/20 and `#confirm-review` as the outlined default button: 44 px, 16/24, 16 px inline padding, base fill with the input border, never filled or compact. Items are 8 px apart and do not wrap at 1024 px and wider. Storage, revision hashing, the dialog and its item list, the IDs `#confirm-review`, `#review-status`, `#save-review`, `#owner-ack` and the classes `.review-heading`, `.review-screen-id`, `.review-source-revision` are unchanged. The trigger gains `type="button"`.
- **One tab style** (new `shared/tabs/tabs.css`, `.tab-list`). 44 px, 16/24, 16 px inline padding; unselected `--text-muted` with a 1 px `--border-divider` bottom edge; the selected tab (`aria-current` or `aria-selected`) in `--text-body` and 600 with a 2 px `--text-body` bottom edge in place of the divider, so the underline sits over the divider line and the tab height stays 44; a flex filler continues the divider to the end of the row. The bold width is reserved by a hidden `::after` with `content: attr(data-label)`, so selection does not shift the row. Tabs never wrap; the row scrolls horizontally with a thin visible scrollbar, and a cut-off tab at the edge shows that more exist. The focus ring is drawn inside the tab (offset -3 px) because the scrolling row clips outside outlines. `ScreenTabLabel.tsx` now exports `screenTabText()` so the label string feeds both the text and `data-label`. The App tab buttons gain `type="button"`.
  - The App nav and the entry-shell nav use `class="tab-list planning-tabs"`; `.planning-tabs` remains only as a hook for QA scripts and has no styles.
  - The wizard step column (`.planning-wizard-layout`) is removed; wizard steps render as the same horizontal tabs, still prefixed `1.`, `2.` ….
- **Header session cluster** (new `app/SessionCluster.tsx`, `app/session-cluster.css`). In service mode the header's inline-end shows the workspace (label and value), the user and Sign out after language, account and jobs. The `service-session` strip in `Service.tsx` is removed (`SessionStrip` deleted); the pre-launch notice that shared it still renders above the app. The service header may wrap, and a wrapped cluster aligns to inline-end. Below 768 px the cluster is a full-width row with the workspace label visually hidden, as the strip was. The class names `service-session`, `service-session-item`, `service-session-user` and `service-signout` are kept on the new elements.
- **Rail.** The rail keeps `--surface-base` with its inline-end `--border-divider`; the selected service navigation item changes from `--surface-muted` to `--surface-active`, with 600 and `aria-current="page"` as before.
- **Type and focus.** The shared h1 below 768 px is 20/28 (it was 20 px with the 24 px line-height ratio). Every console `outline-offset` of 3 px and the one `var(--hb-focus-offset)` are 2 px.
- **Overrides removed.** A script removed every rule or selector naming `.planning-tabs`, `.planning-wizard-layout`, `#confirm-review`, `#review-status`, `.review-heading`, `.design-review`, `.review-source-revision`, `.review-screen-id`, `.planning-page-header`, `.entry-tabs` or `.sd-tabs` outside the new files:
  - `app/service-shell.css` (page-header crumb, link-style review control, 12 px status and label, narrow review rules, page h1 margin);
  - `app/remaining-shell.css` (entry tab variant, footer review, 14/16 px review rules and the minified review rule);
  - `planning/planning.css` (header, tab, wizard and the narrow-breakpoint 12 px review control);
  - `modules/operations/pages/overview/commercial.css` (the header/review grid on `.planning-main`, review, crumb-hiding and tab rules);
  - `modules/sources/pages/source-data/style.css` (including the minified rules), `evidence/style.css`, `onboarding/pages/connections/style.css`, `onboarding/pages/onboarding/style.css`, `retained-connections/screen.css` (review font rules);
  - the narrow two-column tab grids in contracts, service accounts, authentication trust, claim history, approval inbox and its drafts, credits and cases, retention, integrations, recovery, installation, release evidence, FX and rounding, and commitment benefits;
  - the unused `.entry-tabs` (`app/entry.css`) and `.sd-tabs` (`shared/screen-layout.css`; the design-module prototype keeps its own copy);
  - the shared `.design-review` and `.review-heading` rules in `shared/styles.css`, and `service/service.css`'s session-strip rules.
- **Tests.** `page-header.test.tsx` adds row order (crumbs, title row, heading, review, actions) and the exact title-row markup, and a header without crumbs or review with a description.
- **QA scripts.** No selector change was needed: `.service-session`, `.service-session-item bdi`, `.service-session-user`, `.service-signout`, `.service-session button`, `#confirm-review`, `.review-source-revision`, `.review-heading`, `.planning-tabs button` and `.planning-tabs [aria-current="page"]` all still match. The review control keeps the 16 px and 44 px that `remaining-qa`, `retained-connections-qa`, `collection-status-qa`, `receipt-reader-qa`, `evidence-qa` and `connections-qa` assert.
- **Not changed.** Go, permissions, tenant handling, API contracts, `tokens.css`, the review-revision mechanics in `vite.config.ts`.

### Deviations from the plan

- **Page button and primary fills are kept.** The step 1 carry-forward asked to delete them when the generic planning rules are replaced. The generic `.planning-tabs button` rule is replaced, but `.planning-app button { font-size: 14 }` and the per-page base button rules remain. Most page primary classes (`allocation-primary`, `infra-primary`, `pricing-primary`, `b05-primary`, `authority-primary`, `live-primary`, the first security action) are not combined with `.primary`, and page base rules such as `.allocation-screen button` (base fill) outrank `.primary` where they are. Deleting the page fills now would leave those actions unfilled. Carried to step 3, where the page box and control rules are replaced.
- **The review item list stays in the confirmation dialog.** It already lists the item IDs and has an "Implementation item IDs" disclosure; no second list was added under the header, to keep the review mechanics unchanged.
- **Tab focus ring offset is -3 px,** not 2 px, because the scrolling tab row clips outlines drawn outside the tab.
- **The selected tab is not scrolled into view automatically** on narrow screens.
- **`--surface-nav`** is still used by three page rules (commitment benefits, live imports) for pressed or selected fills that are not the rail; left for step 3.

### Results

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,785 tests, 1,780 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Docs format | `python3 -m unittest discover -s tests/docs_format` (repository root) | FAIL, not from this change: the same seven `docs/features/HYB-341/` status findings as step 1 |
| Whitespace | `git diff --check` | PASS |
| Comments | added lines scanned for `/*` and `//` | none |

**Spot render (not the capture set).** The production build served by `vite preview`, without a service session, was opened with Playwright 1.65.1 headless Chromium on `/home`, `/invoices`, `/cost-pools`, `/login` and `/users` in EN, KO and AR at 1440 px, KO at 900 and 390 px and EN at 320 px. Every page had one h1, 24/32 at 900 px and wider and 20/28 below 768 px; `#confirm-review` was 44 px high with 16 px text on a white fill, at inline-end of the title row at 1440 px (left in Arabic) and on its own row at 900 px and below; the selected tab was 44 px, 16 px 600 with a 2 px body-colour bottom edge; no page errors. Document width matched the viewport everywhere except `/login` at 320 px, 10 px wider, where the entry header's language select is clipped. The entry header is not changed in this step; this was not compared against main. The header session cluster was not rendered, because it needs a service session.

### Not yet verified

| Item | Status |
| --- | --- |
| Page and state captures (plan section 8, items 5 and 6) | Root captured them before merge; see "Step 2 rendered checks by root" |
| `review-flow-qa`, `shell-qa`, `accessibility-qa`, `colour-qa`, `reflow-qa`, `entry-qa` and the scripts that assert the review control size | Not run |
| ui-designer and code review | First pass CHANGES REQUIRED from both; after the correction pass the design re-review is PASS WITH NOTES and the code re-review PASS |
| Owner screen verification | Pending, after step 4 |

### Correction pass after the first reviews

The ui-designer and code reviews both returned CHANGES REQUIRED. One correction pass, same branch and machine, 2026-12-03:

- **Design B1, header wrap.** `justify-content: flex-end` is removed from the service header, so the brand stays at inline-start when the header wraps. Header actions and the session cluster now share one `.planning-header-end` group (`flex: 1 1 0`, `min-inline-size: min(100%, 36rem)`, `margin-inline-start: auto`, inner `justify-content: flex-end`). The brand row keeps the actions when they fit, and the session cluster wraps to inline-end inside the group. `.header-session` has `margin-inline-start: auto`. The environment label (`.planning-installation`) may shrink and wrap.
- **Design B2, entry header at 320 px.** The entry header wraps (row gap 8, block padding 8). At 400 px and narrower, the language control hides its code chip, drops its 150 px minimum and ellipsizes the label. The language control sits at inline-end and, when signed in, the session cluster follows it.
- **Design B3, tab overflow.** New `shared/tabs/selected-tab.ts` (`useSelectedTabInView`) scrolls the tab row so that the selected tab is fully visible, on mount, on tab, screen or language change, and again after fonts load. It adjusts only the row's `scrollLeft`, never the page scroll, and works in RTL. The row shows an always-visible 4 px scrollbar (`::-webkit-scrollbar` with an `--border-input` thumb), or `scrollbar-width: thin` where WebKit scrollbar styling is unsupported.
- **Design notes.** The truncated workspace and user carry a `title` with the full value.
- **Code 1.** `RemainingEntryShell` renders `SessionCluster` in its header when `useService()` has a session (`#/login`, `#/activate`, `#/recover`, the `entry-*` hashes, the sign-in preview). The shell is not statically renderable (`ReviewPanel` reads `innerWidth`), so the new `app/session-cluster.test.tsx` (added to `npm test`) covers the cluster's markup, the full-value titles and the class hooks in EN, KO and AR.
- **Code 2.** Below 768 px the session cluster comes after the My account button in the DOM; `order` is removed, so visual and keyboard order match.
- **Code 3.** `tokens.css` is untouched; `--hb-focus-offset` stays 3 px and no console rule uses it now. New role token `--focus-offset: 2px` in `packages/design-system/styles/console.css`. All 37 console `outline-offset` declarations that were 2 px use it, including the shared focus rule. The tab ring (-3 px) and the existing negative and zero offsets are unchanged.
- **Code 4.** The "No screen available" h1 gets `margin-block: 8px 16px` again through `.planning-unavailable`.
- **Code 5.** The review dialog's buttons and owner-acknowledgement label are 16/24. The "Implementation item IDs" disclosure has 12 px below it, before "Export review evidence".
- **Code 6.** The empty wrapper `div` around the tabs and content is removed. `.service-signout` sets `cursor: pointer` explicitly; the shared `button` rule already does.
- **Plan.** `plan.md` gains "Step 2 review carry-forwards" for step 3 and the accepted deviations.

| Check | Command (from `apps/console` unless noted) | Result |
| --- | --- | --- |
| Unit tests | `npm test` | PASS: 1,786 tests, 1,781 passed, 0 failed, 5 skipped |
| Typecheck | `npx tsc --noEmit` | PASS |
| Build | `npm run build` | PASS; the existing chunk-size warning only |
| Artifact hashes | `node tools/verify-build.mjs` | PASS: 440 hashes verified |
| Design foundations | `npm run check --prefix tools/design` (repository root) | PASS: 8 immutable foundations |
| Whitespace and comments | `git diff --check`; added lines scanned | PASS; none |

**Spot render (not the capture set).** The production build was served by `vite preview` and opened in Playwright headless Chromium. The service-session read (`/api/v1/session`) was answered by a stub, and every other API call returned 503.
- **Service header.** `/allocations` and `/users` at EN 1440, 1023 and 900, AR 900, KO 390, and EN and AR 320. No document overflow anywhere. The brand stays at inline-start (right in Arabic) on the first row, and the header actions share that row at 1440 px. The session cluster is at inline-end below 1440 px with a long user name, and is a full row below 768 px.
- **Entry pages.** `/login`, `/activate` and `/recover` at 320 px in EN, KO and AR, signed out, had a document width equal to the viewport.
- **Entry header, signed in.** `/login` at EN and AR 1440, KO 390, and EN and AR 320 shows the session cluster after the language control, with no overflow.
- **Tabs.** On `/allocations?view=comparison` at KO 390 and AR and EN 320, the last, selected tab is scrolled fully into view. With the default `--hide-scrollbars` launch flag removed, the tab row has a 4 px scrollbar.

### Step 2 rendered checks by root

Captured with the step 2 bundle against the sample workspace and readers (signed in), headless Chromium with visible scrollbars:

- Allocations header at EN, KO and AR 1440, 1023, 900, 390 and 320 px: brand at inline-start (mirrored in AR), the review cluster at inline-end from 1024 px and on its own row below, review control 44 px with 16 px text, document width equal to the viewport, session items never off-screen.
- Entry pages L01–L03 in preview mode at EN, KO and AR 1440, 1024, 390 and 320 px: one h1, the review cluster in the header, no horizontal overflow (main overflowed by 10 px in EN and 21 px in AR at 320 px).
- Signed-in entry route at EN, KO and AR 1440, 390 and 320 px: session cluster and Sign out shown, no overflow.
- Users tabs at 320 px: the row scrolls with a visible thumb; with the last tab selected and the page reloaded, the selected tab is inside the row in EN and AR without page scroll.
- Keyboard focus on a tab: 3 px solid ring at -3 px. Review dialog: 16/24 controls and the 12 px gap.

Not run: `review-flow-qa`, `shell-qa`, `accessibility-qa`, `colour-qa`, `reflow-qa`, `entry-qa`.

### Step 3 reviews and rendered checks

- **Reviews.** Design: CHANGES REQUIRED (S03 Checks column, P02 unknown codes, header composition), then PASS WITH NOTES; the header composition that varies with content is a step 4 item. Code: CHANGES REQUIRED (table media order, QA border masking, denied mapping records), then CHANGES REQUIRED (four QA scripts, P02 wrap outside tables), then PASS.
- **Root captures.** 22 routes × EN/KO/AR at 1440 px and KO at 390 px with the sample workspace and readers; row hover paints every cell on reconciliation, source data, users (AR) and overview; no table cell spills into the next on imports, integrations (AR), allocations, cost pools and approvals; blocked controls transparent with `rgb(220, 225, 229)` border and `rgb(86, 97, 108)` text; denied state on U01 and B01 in EN, KO and AR with a mocked 403; S03 received files with data at 1440 px (table 1120 px in a 1120 px region, Checks on whole words) and at 1280 px (scrolls inside its region); P02 unknown codes rendered as isolated left-to-right codes; no entry overflow at 320 px.
- **QA scripts.** `sales-pricing-qa`, `fx-rounding-qa`, `collected-source-qa`, `billing-runs-qa`, `marketplace-qa`, `commitment-benefits-qa` and `allocation-policies-qa` pass against a local sample reader (implementer's run). The other QA scripts were not run.

Step 4a change review (code): PASS WITH NOTES, no blocking findings, at 11483b85. Design re-review of the corrections: PASS WITH NOTES. Page overflow measured on 106 captures of the corrected bundle: none. Items added to 4c:

- Decide whether `normalization.normalization_abandon` and `normalization.normalization_discard` join the destructive set, or record why not.
- The outlined destructive confirm and Back look alike; check in the destructive-dialog recapture.
- Denied lost specifics: the request ID on S01, S02, S04 and S05, and the out-of-scope wording on S06 (`outOfScope` exists in the vocabulary).
- `pv-send` and `data-destructive` have no consumer yet.
- The environment label cut at 32ch has no full text for sighted touch users.
- `.p07-state` keeps a page padding override below 639 px.
- Render tests for the ReadState denied branch, the destructive confirm class and the S01, S02, S04, S05 and S06 Denied branches.
- Recheck approvals and integrations at 1440 for the 16 px buttons.

Step 4c reviews: design review FIX REQUIRED (review-mode and U01 evidence missing from root's captures; Denied sizes and placement; wrapped tab rule) then PASS WITH NOTES on 115 corrected captures with no page overflow; code review PASS WITH NOTES at bbfed0d2. Added to 4d:

- U01 at 390 px is about 17,000 px tall: show 5 to 10 rows with "Show more" or put the two tables behind section disclosures with counts; same compact-row work for U02.
- Row lists below 640 px: add explicit table roles (or visually hidden header text) and check with VoiceOver.
- "Check access again" on every denied screen, or none, consistently.
- The B09 Denied heading margin set inside the component; the B09 focus effect reads `denied` before its declaration.
- The normalization denial check duplicates the runs read.
- TW: U01 "Billing overview" vs "Settlement overview"; S06 title vs Denied target.

Step 4d reviews: design review FIX REQUIRED (P01/P02 old denied pattern; phone About cue; drawer) then FIX REQUIRED on the correction pass (React #300 crash from an early return before hooks in O01/O02, reproduced by root; three-row phone header) then PASS WITH NOTES at f5352f3e on 125 captures with no overflow and a 101 px phone header. Code review PASS WITH NOTES at f5352f3e (compiler-based hook-order scan of 61 files: no violations). Added to 4e:

- "Check access again" that fails for another reason (5xx or ended session) keeps the denied state and hides the sign-in prompt on P01, P03, P04 and O02: clear the denied flag when the new failure is not a denial.
- O02 recheck re-runs only the plans read although the denial can come from the choices, adoption or history reads.
- Focus falls to the body after a successful recheck; move it to the page heading.
- `Denied` without `onRecheck` reloads the page (B04-B08, S01 local, S02, S06, reconciliation service parts).
- Replace the regex hook-order test with the TypeScript compiler or eslint-plugin-react-hooks.
- The CSS row limit (`nth-child(n + 9 ...)`) duplicates `rowListLimit = 8`.
- The About panel's Escape handler does not stop propagation.
- Drawer: workspace and user on two lines with the user in strong weight; breadcrumb on phones may show only the parent.
- Hide the tab bar and Related work when every tab depends on the same denied read.

Step 4e reviews: design review FIX REQUIRED (U01 rows at 320 px broke one word per line) then PASS WITH NOTES on the correction pass at 6f46c560 (162 captures, no overflow). Code review PASS WITH NOTES at 8d3c629f; its notes 1-5 were applied in the correction pass. Added to 4f: hide a single breadcrumb that repeats the title on top-level screens; TW: B11 heading "unconnected" should read "not connected" and its purpose should not promise adjustments while the service is not connected.
