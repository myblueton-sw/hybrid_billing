---
type: VisualSpec
title: S06 reconciliation service visual specification
description: Records the ui-designer layout proposal for the S06 reconciliation panel of HYB-193 step 12, the root decisions on it, the external references actually read, and the rendered checks that follow implementation.
status: draft
ticket: HYB-193
updated: 2026-12-03
sources:
  - resource: step12-plan.md
  - resource: ../../ui/screens/S06/spec.md
---

# S06 reconciliation service visual specification

The proposal came from the Claude CLI `ui-designer` role on 2026-12-03 and is a design proposal, not owner acceptance. `step12-plan.md` governs copy, states and truthfulness; this document governs layout. Strings marked **[TW]** need technical-writing review.

## 1. Evidence

- **Observed in the current screenshots** (EN/KO/AR at 1440 and 390, captured on ports 8850/8851): a 1120 px content column beside a 256 px rail at 1440 and 358 px at 390; breadcrumb, h1, review strip, neutral rule, panel h2 with a 1 px neutral "Synthetic sample" tag; failure boxes are full 1 px neutral boxes with label/value rows; no coloured borders. Defects seen outside step 12: the preview tab reads "Erp"; the AR 390 preview table clips its amount column; the navigation label ("Reconciliation and differences") differs from the h1 ("Reconciliation and input publication").
- **Not observed:** any populated reconciliation run; the sample seed has none.

## 2. External references (read 2026-12-03)

| Source | Read | Observation used |
| --- | --- | --- |
| [GOV.UK summary list](https://design-system.service.gov.uk/components/summary-list/) | Yes | Facts as `dl` key/value rows; not for tabular data; row actions keep row borders; a missing value links to where it is supplied rather than showing an empty cell |
| [Carbon status indicators](https://carbondesignsystem.com/patterns/status-indicator-pattern) (updated 2026-08-12) | Yes | Colour alone is insufficient; a text label is required; avoid indicators when no action is needed and use plain text; left-align status in tables |
| [Oracle Fusion 26C, manual bank statement reconciliation](https://docs.oracle.com/en/cloud/saas/financials/26c/fappp/how-you-manually-reconcile-a-bank-statement.html) | Yes | Statement lines and system transactions are matched one-to-one through many-to-many; no layout or status presentation is described |
| SAP Fiori object page and object status | No (HTTP 403) | None |
| [UAE Design System](https://designsystem.gov.ae/docs/components) | Yes | No table component; status values written as text; no RTL table guidance |

The layout therefore rests on GOV.UK and Carbon plus the repository's own precedents (HYB-189 S04, HYB-299, HYB-310). Coloured pills, traffic-light icons and progress meters are rejected under the owner's rules.

## 3. Root decisions on the proposal

| ID | Decision |
| --- | --- |
| D1 | Below a 1100 px container the run detail replaces the list (step mode, "Back to runs"); at 1100 and above a 2fr/3fr split with a sticky detail |
| D2 | One tab with in-page sections Runs, Run records, Document revisions and Profile, plus an in-page contents list; no second tab row |
| D3 | On an open run, "Check a line" takes a typed line ID; the line list appears after close |
| D4 | Reason groups in the order Permanent, To resolve, Temporary, then Notes on cost |
| D5 | A blocked void is an `aria-disabled`, focusable button with its first reason linked by `aria-describedby`; an action the viewer has no right for is a text line without a button |

## 4. Layout

- **Panel spine.** h2 "Reconciliation service" with the synthetic tag; lead (68ch); rights list first (`You can` / `You cannot`, three columns at ≥880 px, one below; an unknown-rights sentence when `rights` is missing); a sentence that the local source check and the input review are separate, with links; the profile line; a polite live region; catalog tabs (label "ERP"); the in-page contents list; then the sections.
- **Run list.** Head with "Open a run" (primary, only with the run right) and "Reload". Table columns Run, Document (issuer, account, document as three mono lines), Revision, Currency, State in words, Verdict as recorded (words plus code), Superseded, Changed. No readiness or cost on the list. Evicted rows open their tombstone. "Show more runs" pages. At 390 the rows stack as labelled blocks with no horizontal scroll.
- **Run detail, in order.** Head (run ID, neutral tags, subject line, profile and time line); **Current standing** ("Rechecked on every read"): two labelled indicators, Billing readiness and Internal cost status, both 20/600 and never muted, so "Ready to bill" and "Undetermined" sit together; the combined sentence; grouped reasons, each with words and its code on its own mono line; line standing. Then **Amounts** (document side, internal side, residual, explained; 18/400 tabular; "Internal side not computed yet" instead of 0; category table). Then **As recorded at the last close**, always its own heading and section, never adjacent to Current standing without a heading. Then **Actions**, one row per action with the reason in the same row. Then **Links** (document, counted, billing read-only, pool balance; "No billing link recorded" instead of a dash). A tombstone shows only its recorded facts and removal time.
- **Run records.** Full width below the split: lines, parts and closes; on an open run one sentence instead of empty tables; "Check as recorded" is never labelled "Checked".
- **Document revisions.** Typed issuer, account and document fields (16rem each, not stretched); current revision and its runs beside the pending correction or the correction action; blockers, superseded runs and history below; the correction blocker message sits under the "To" field and reads "only below r{n}".
- **Profile.** Active and pending side by side; outside the installation workspace only the refusal sentence.
- **States.** Loading, failed with retry (request ID and code), permission, not found, not closed, tombstone, session and empty list, each in its own region with no placeholder numbers.

## 5. Type, spacing and controls

- h2 20/600, h3 18/600, h4 16/600, group headings 14/600, body 16, labels and codes 14, IBM Plex Mono for IDs and codes. Prose capped at 68ch; KO `keep-all`; AR line-height 1.8.
- Spacing 4/8/12/16/24/32/40; 40 px between sections; 24 px plus a 1 px rule between detail sections.
- Buttons content width, 44 px minimum height, one primary per region; inputs 8–20rem, never above 32rem.
- Borders only `--border-row` and `--border-control`; fills only hover, the open row and the table head; radius 0; no shadow; global focus ring unchanged.
- Logical properties only; IDs, codes, amounts, currency codes, dates and digests in `bdi dir=ltr`; Arabic prose never isolated.

## 6. Rendered checks after implementation

EN, KO and AR at 1440 and 390, plus EN at 1280 and 1024: split and step-mode widths; no horizontal overflow; both indicators 20px/600 with the ready/undetermined fixture; recorded heading and list in one section; each refusal inside its action row with a valid `aria-describedby`; computed-style sweep (border colours, no one-sided border over 1 px, radius 0, no shadow); "ERP" tab label; LTR isolation of codes and amounts in AR; each state renders only its listed elements. A visual PASS is not owner acceptance.

## 7. For the owner

- Terms: 원가 or 비용; إبطال (also used for grant revocation); 차액 or 잔액.
- The billing dead end of a linked run that turns not ready (the screen only states it).
- The navigation label and h1 mismatch.
- Screen acceptance through `Confirm screen review`.
