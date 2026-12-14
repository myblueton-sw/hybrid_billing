---
type: ScreenImplementation
title: I01 Invoices on the issuance reads
description: I01 invoices built by HYB-527 (HYB-492 step S7.1b) on the S7.1a issuance draft reads and the bill_run.issue_complete command, and its corrections built by HYB-536 (step S7.2a-2) on the S7.2a corrections read and commands, with items, states, copy status and residuals.
status: draft
ticket: HYB-536
updated: 2026-12-14
tags: [HYB-492, HYB-527, HYB-536, I01, issuance, invoices, corrections]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s7-1a.md
  - resource: ../../../features/HYB-492/s7-2a-design.md
---

# Current implementation

The [I01 specification](spec.md) is the screen contract and [S7.1a](../../../features/HYB-492/s7-1a.md) is the data contract.

- **Source.** `apps/console/src/modules/issuance/pages/invoices`. `Live.tsx` is the live screen. The earlier `Screen.tsx` placeholder stays for audiences other than the administrator.
- **Reads.** The draft reader is the existing B09 client (`approval-inbox/drafts/client.ts`); the bill-run reader is the B08 client (`billing-runs/runs-api.ts`).
- **Wiring.** `live-screens.ts` selects I01 for the administrator and keeps it out of the generic remaining screens. `ScreenBody.tsx` renders it. The I01 interim entry was removed (`interim-panels.ts` and its test), and S7.1b was added to `mergedSteps`. `bill_run.issue_complete` was added to `CommandId` (`service/admin.ts`).

# Items

| Item | Behavior |
| --- | --- |
| I01:page:purpose | The page description follows the mode: "Look up invoices by month and customer." (MSP), "Look up chargeback statements by month and department." (single enterprise), "Look up invoices and internal statements by month and group company." (group). |
| I01:page:rights | One line under the header: the viewer can read documents here; recording an approved document as issued for its bill run needs the closing-operator right; submitting and approving need separate issuance rights and are not done here. |
| I01:scope:month | Months that have documents, newest first. "Latest month with documents ({month})" sends no `period`. A change applies at once and clears the customer. |
| I01:scope:customer | Shown only when the month has more than one customer: "All customers ({n})" or one customer. With one customer the bar states it as text. |
| I01:scope:refresh | Reads the documents and the bill run again. |
| I01:list:customer | Customer name (or ID when the read has no name) linking to the document, with "Document {id}" under it. Rows sort by name, then document ID. |
| I01:list:review | "Waiting for review", "In review", "Approval outcome unknown", "Approved", "Approved; issuance record does not match", "Refused in review", "Submission outcome unknown" or "Submission refused", as a badge with words. In the list, the open bill-run state shows the short badge "Not recorded" with "Not recorded as issued yet" as its title and accessible text. Korean badge text does not break inside words. |
| I01:list:total | The document total at currency precision, rounded half-even for display, with the exact decimal in the title. |
| I01:list:run | The bill-run state of the document's contract: "Recorded as issued" (issue item done), "Not recorded as issued yet" (open), "Issue step on hold", "Waived in the bill run", "Not in this month's bill run", "No bill run for this month", or an unknown state with its reason. Unknown is never shown as not recorded. |
| I01:list:charge | "Charge explanation" links to `#/billing-runs/<YYYY-MM>/<contract>` (the B08 charge explanation), with the contract ID under it. A row without a source contract says so. |
| I01:list:count | "{n} shown; end of list". |
| I01:list:totals | "Approved total by currency": exact decimal sums of approved (issued) documents only, one line per currency, never added across currencies; the number of documents left out is stated. With no approved document it says no total is shown. |
| I01:list:stacked | At 767 px and narrower each document is a stacked item: name, document ID, review state, total, bill-run state and the charge link. |
| I01:detail:back | "Back to invoices" keeps the month and customer. |
| I01:detail:facts | Customer, month, total, review state, submitter and time, reviewer and time, and, once reviewed, issue date, due date and payment term. |
| I01:detail:title | "Document {id} · {customer}". The customer name is the draft's name, else the organization hierarchy name already read by B08, else the customer ID. |
| I01:detail:charge | "This document was drafted from the {customer} charge for {month}", "Charge X" when the bill-run row carries the charge, the charge explanation link, and "Compare the total of lines that are not tax with the charge in the charge explanation." |
| I01:detail:run | The bill-run state, a link to the B08 month, and the record action. |
| I01:detail:record | See the action table below. |
| I01:detail:lines | Line number, description, amount, tax line and "Charge line" shown as an em dash with the words "Not traced to a charge line yet" for assistive technology and as a tooltip. One sentence above the table says the document traces to the charge as a whole and its lines are not yet traced to individual charge lines. "Show more lines" appends the next line page of the same snapshot. |
| I01:detail:sums | Under the lines, exact decimal sums: "Lines that are not tax", "Tax lines" and "Document total", each rounded half-even to the currency digits with the exact value in the title, and a warning when the exact line sum differs from the document total. Until every line is loaded it says "Line sums appear when every line is loaded." |
| I01:detail:evidence | A closed disclosure with the document ID and digest, contract, charge candidate, final amount request and issuance configuration. |
| I01:state:loading, I01:state:empty, I01:state:missing, I01:state:failed, I01:state:denied | Loading; "No documents yet … This is not a zero amount."; a missing document; a failure with "unknown, not zero", retry and a technical reference; denial with a recheck. A failed bill-run read is stated once above the table. |

## Record as issued for the bill run

| State | Shown |
| --- | --- |
| Approved and issued, issue item open, approve item done (or the run is closed) | Primary button "Record as issued for the bill run" and, under it, "Needs the closing-operator right. The server checks it again when you record." |
| Approved and issued, issue item done | "Who recorded it and when is in the bill run history." with a link to the B08 month, then "If closing reports that the issue evidence is stale, record this document again: the same action replaces the stale evidence." where "record this document again" is an inline text action opening the same command. Recording the same document again returns done (the server is idempotent). |
| Not approved, approval not matching the issuance module, no bill run, not in the run, held, waived, approve item not done before close, unknown | A sentence with the reason; no button. |
| The revision could not be read | A sentence asking to reload; no button. |

The command panel (`CommandPanel`) states the customer, month, document, contract and total, and three notes: the server completes only this customer's issue item; a stale record is replaced by the same action; numbering is not connected, so approval counts as issued. It sends `bill_run.issue_complete` with target the run's cycle and `contract`, `document`, `document_digest` (the inspected digest), the retention revision read when the page opened, and a rationale. After success the page announces "Recorded as issued for the {month} bill run." in a status region and reads again.

| Refusal | Words |
| --- | --- |
| `document_mismatch` | The document does not match this customer's charge in this bill run (contract, customer, month or charge), or the charge approval is not recorded yet. |
| `document_not_issued` | The document is not approved or its issuance record does not match; only an approved document can be recorded. |
| `evidence_stale` | The document changed after the page read it; Reload. |
| `invalid_stage` | Another document is recorded and still matches, or delivery or settlement is already done. |
| `issue_evidence_stale` | The recorded document no longer matches its charge; recording a current approved document replaces it. |
| `limit` | The bill run reached its history limit. |
| `revision_conflict` | The data changed; Reload. |
| `permission_denied` | The closing operation right and document read access are needed. |

Each refusal also says nothing was recorded. Other codes use the B08 refusal words.

## Corrections (HYB-536)

Built on the S7.2a corrections read and commands ([design](../../../features/HYB-492/s7-2a-design.md), including section 15). Source: `corrections-api.ts` (strict read parser, paging), `corrections-model.ts` (exact BigInt decimals, gates, line validation, separation checks), `corrections-copy.ts` (EN, KO, AR and mode nouns), `CorrectionParts.tsx`, `Corrections.tsx` (detail section) and `CorrectionsMonth.tsx` (Corrections tab). `correction.request`, `correction.approve` and `correction.withdraw` were added to `CommandId`; `ScreenBody.tsx` passes the selected tab to I01.

| Item | Behavior |
| --- | --- |
| I01:detail:corrections | A Corrections section after Bill run, read from `?original=<draft>` and `?period=<month>` together (the month read supplies `unlinked` and `partial`, which the original read never fills). While the bill run is open the section is compressed to its heading, the two blocked request buttons and one reason, "Corrections exist only after close", with a link to the bill run. Otherwise: corrections never reopen the run; every correction needs a second person; the rights line (request needs the closing-operator right and document read; withdraw only the closing-operator right; approve the closing-approver right and document read); a link to all corrections of the month. Unknown corrections are never shown as none; a failed read states "unknown, not none" and offers no action. |
| I01:corrections:chain | Document chain table: Document (Original, Reissue n, with "This document"), Document total, Credited, Net of credits, State (Current document or Replaced by …). Fixed column widths (17ch figures, 16ch state). Other documents link to their detail. Server zeros show as recorded zeros. |
| I01:corrections:totals | Chain totals by currency: Invoiced, Reissued, Credited, Net invoiced after corrections, each document counted once, with the counting note. |
| I01:corrections:credit | "Request a credit note": per line an amount input with "Whole line", capped at what is left of the line (exact decimal, document scale, never zero; the error names the formatted cap), tax lines credited explicitly, total ("Nothing entered yet" until a line is entered); draft and derived figures are plain, never "verified". Until every line is loaded the form says so and offers "Load more lines (n of N loaded)". Lines whose field would exceed 4096 bytes are refused before sending. "Continue" locks the lines, then the command panel. The credit note states its date and that it belongs to the original's bill-run month and is not applied to a receivable yet. |
| I01:corrections:reissue | "Request a reissue": replacement choices are approved, unused documents of the same contract, month and currency (from the month read's `unlinked`), each with its approver and submission time; the replacement may exceed the original; once chosen it is locked with "Change the replacement". With no candidate, or when the month read is `partial`, the request button is blocked with that reason. |
| I01:corrections:approve | "Approve correction" sends the read correction digest; for a reissue the panel also states the replacement document and its total. Blocked, with the reason, for the requester, the original's approver and the replacement's submitter or approver. Closing a panel returns focus to the button that opened it. |
| I01:corrections:withdraw | "Withdraw correction" for the requester only; others see who can. |
| I01:corrections:list | Corrections of this document, newest pending first: kind, ID, state badge, reason, evidence reference, change, amount after, requester and approver with times, requested lines or replacement, credit note lines with tax marks, digest while pending; "{n} shown; end of list" or "more may exist". |
| I01:list:corrected | In the list review cell and stacked list, a "Correction: …" marker for closed runs (waiting for approval as an info badge; credited, replaced, reissued document as text), and a link to the Corrections tab. When the month read fails: "Correction markers could not be read, so they are unknown." |
| I01:corrections:month | The Corrections tab (`view=corrections`, KO label "정정"): month choice, closed-month totals, one chain table per customer headed by the customer name with the root document ID, every correction with a link to its document; an open or missing run says why there is nothing to correct; a month the server cannot place (404) is unknown, not empty. |
| I01:corrections:suggested, I01:corrections:unlinked | Charges that changed after close (`suggested`) and approved documents not yet used (`unlinked`); when the server marks them `partial`, they are stated as unknown, not none. |

Every blocked action keeps a focusable button with `aria-disabled` and a visible reason with its remedy: loading, unread, month unread, not issued, run open ("Corrections exist only after close"), run unknown, not recorded as issued, not the recorded issue evidence (an approved document in the month's `unlinked` set), already replaced, a pending correction, credit note already used, nothing left to credit, replacements unknown, no replacement. When both requests are blocked for the same reason it is said once under the pair. Approve and withdraw are pre-checked here and checked again by the server. Money is shown through the shared `Amount` component from decimal strings; the amount meaning label is hidden in the corrections section.

| Refusal | Words (summary) |
| --- | --- |
| `run_not_closed`, `document_not_evidence`, `document_not_issued` | Only an issued document of a closed bill run can be corrected. |
| `original_replaced`, `correction_pending`, `credit_used`, `correction_applied`, `not_requested` | The document or correction changed state; Reload. |
| `line_unknown`, `line_exceeds_remaining`, `scale_mismatch` | A line is unknown, exceeds what is left, or uses another number of decimals. |
| `replacement_not_issued`, `replacement_not_current`, `replacement_in_use`, `replacement_mismatch` | The replacement must be approved, current, unused and of the same contract, month and currency. |
| `not_requester`, `self_approval_denied` | Only the requester withdraws; another person approves. |
| `evidence_stale`, `revision_conflict`, `invalid_stage`, `limit`, `permission_denied`, `dependency_unavailable` | Reload, retry or the needed right. |
| `prerequisite_failed` without a field, `invalid_request`, `unsupported_capability`, `authority_unavailable`, `internal_error` | A condition changed (Reload); the request form was not accepted (Reload); corrections need the sample seed or a configured issuance module; the right could not be checked; the server failed (give the reference). |

Each refusal says nothing was recorded; unknown codes are shown with the code. Enterprise and group workspaces get their run and party nouns.

## "Invoiced n of N" on B08 and U01

B08 and U01 already show it from `counts.invoiced` of the bill-run reads: the B08 list column "Invoiced" ("Invoiced {n} of {total}") and the U01 previous-month line, both for closed runs, and the B08 month counts ("Invoiced {n}"). No B08 or U01 change was needed.

# Verification (HYB-527)

| Check | Result |
| --- | --- |
| `npx tsc --noEmit` | PASS |
| `npm test` | PASS: 2369 tests, 2364 pass, 5 skipped, 0 fail; includes `model.test.ts` (11) and `render.test.tsx` (6) |
| `npm run build` | PASS |
| Live demo (hb-api and hb-demo-load from this branch) | The administrator reads `issuance_draft.list` without a 403; the demo has no documents, so I01 shows the empty state. |
| Live document (server harness) | The demo cannot create an approved document: administrators only hold `inspect`, and the issuance journey needs protected members, channels, terms and a separate reviewer. A temporary, uncommitted server test started the real server from this branch with the HYB-523 issuance journey (submitted, reviewer-approved draft, approve item recorded) and served it over HTTP. "Record as issued for the bill run" was sent from the console: 200, the issue item became done, and the B08 month counts read "Invoiced 1". |
| Renders | List and detail at 1440, 1024 and 390 px in EN, KO and AR (18 captures) against the harness, plus the record form, confirm step, before and after. No page errors, document overflow, clipped content, overlapping items or coloured borders. |

The HYB-527 correction pass re-rendered the list at 1024 px in EN, KO and AR and at 1440 px in KO (all five columns inside the table, no horizontal scroll), the detail at 1440 px EN with the line sums, the record form, confirm, after and a repeat record (done, no refusal), and the list and detail in single-enterprise mode by overriding the session profile.

These are automated checks and implementer renders. They are not owner screen acceptance.

## Verification (HYB-536)

| Check | Result |
| --- | --- |
| `npx tsc --noEmit` | PASS |
| `npm test` | PASS; adds `corrections.test.ts` (11) and `corrections-render.test.tsx` (8) |
| `npm run build` | PASS |
| Renders | Static renders of the detail section and the Corrections tab with synthetic reads, in headless Chromium at 1024 px (EN, AR) and 390 px (KO): no overflow; tables fit. Not against a live server. |

The review correction pass (change review B1, R1 and recommendations; screen review R1 to R7 and C1, C2, C4 to C8) re-ran these checks; see the commit for the mapping.

These are automated checks and implementer renders, not owner screen acceptance.

# Residuals

- **Line trace.** Lines are not traced to individual charge lines (S7.1a R1); the screen says so per line.
- **Numbering.** An approved document counts as issued until numbering is wired (S7.1a R2).
- **Rights not known to the client.** The session carries no right list (B08 gates by viewer identity only), so the action is shown with the closing-operator note and the server decides; a viewer without the right sees the `permission_denied` refusal.
- **Confirm heading.** The shared `CommandPanel` has no heading override, so the confirm step uses its standard "Check before you send:" heading.
- **Mode nouns in sentences.** Gate and refusal sentences use MSP nouns ("customer", "bill run") in every mode; headings, columns, the action and its notes follow the mode.
- **Copy review.** KO and AR are AI drafts pending native-language and technical-writing review.
- **Design review.** No ui-designer composition review has been run for this screen.
- **Delivery, payment terms.** The other routable I01 keys (`body`, `history`, `payment-terms`, `recognition`) land on the list until later steps.
- **Corrections live run.** The corrections UI was not exercised against a running server with a closed run. The fields sent by `correction.request`, `correction.approve` and `correction.withdraw` were checked by source against the server contract, not by a console test that sends them.
- **Credit lines size.** All credit lines travel in one command field limited to 4096 bytes; a document with many lines is told to credit fewer lines per request.
- **Corrections copy and design.** KO and AR are AI drafts; TW and native-language reviews are pending.
- **One month table.** The Corrections tab shows one chain table per customer; a single month table (screen review C3) was not built.
- **Approve panel facts.** The reissue replacement facts in the approve panel are checked by source, not by a rendered test, because the panel opens only after a click.
- **Closed-run render.** "Invoiced n of N" on the B08 list and U01 appears only for closed runs; it was verified by source and existing tests, not rendered on a closed run.
