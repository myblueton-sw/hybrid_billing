---
type: ScreenImplementation
title: I01 Invoices on the issuance reads
description: I01 invoices built by HYB-527 (HYB-492 step S7.1b) on the S7.1a issuance draft reads and the bill_run.issue_complete command, with its items, states, copy status and residuals.
status: draft
ticket: HYB-527
updated: 2026-12-13
tags: [HYB-492, HYB-527, I01, issuance, invoices]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s7-1a.md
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

# Residuals

- **Line trace.** Lines are not traced to individual charge lines (S7.1a R1); the screen says so per line.
- **Numbering.** An approved document counts as issued until numbering is wired (S7.1a R2).
- **Rights not known to the client.** The session carries no right list (B08 gates by viewer identity only), so the action is shown with the closing-operator note and the server decides; a viewer without the right sees the `permission_denied` refusal.
- **Confirm heading.** The shared `CommandPanel` has no heading override, so the confirm step uses its standard "Check before you send:" heading.
- **Mode nouns in sentences.** Gate and refusal sentences use MSP nouns ("customer", "bill run") in every mode; headings, columns, the action and its notes follow the mode.
- **Copy review.** KO and AR are AI drafts pending native-language and technical-writing review.
- **Design review.** No ui-designer composition review has been run for this screen.
- **Corrections, delivery, payment terms.** The other routable I01 keys (`body`, `corrections`, `history`, `payment-terms`, `recognition`) land on the list until steps S7.2a and later.
- **Closed-run render.** "Invoiced n of N" on the B08 list and U01 appears only for closed runs; it was verified by source and existing tests, not rendered on a closed run.
