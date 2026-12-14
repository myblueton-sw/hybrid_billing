---
type: Screen Specification
title: I03 File handoff
description: Generate settlement files from issued documents, have a second person confirm them, and download the confirmed workbook and CSV copies with their SHA-256.
status: draft
ticket: HYB-534
updated: 2026-12-13
tags: [HYB-492, HYB-534, I03, delivery, exports]
sources:
  - resource: ../../../features/HYB-492/s8-1a-design.md
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../terminology/product-glossary.md
---

# I03 File handoff

## Purpose and audience

Turn each issued document of a month into a settlement file that a second person confirms before anyone downloads it. This is step S8.1a of [HYB-492 design](../../../features/HYB-492/design.md). The data and API contract is the [S8.1a design](../../../features/HYB-492/s8-1a-design.md), sections 4 and 9.

- **Audience.** Internal administrators. Example role: BL.
- **Rights.** Reading needs one closing right (operate, approve or administer). Generating needs `operate_closing` and issuance draft `inspect`. Confirming needs `approve_closing` and a different person from the generator. Downloading needs a confirmed file. The rights line states this and the server checks it.
- **Mode.** MSP is the primary persona. The customer column reads Customer (`msp`), Department (`single_enterprise`) or Group company (`group`); the document and run nouns follow the mode. Amounts, columns, actions and files are the same in every mode.

## Routes

| Route | Shows |
| --- | --- |
| `#/handoffs` | Tab `handoffs`: Ready to hand off and Files for the month. Query keys `period` (YYYY-MM, default the latest bill-run month) and `customer`. The `files` and `reconciliation` tabs say "Select a file in Handoffs". |
| `#/handoffs/<export>/files` | The file view: facts, the three files with size and SHA-256, and the evidence. `#/handoffs/<export>` shows the same. |
| `#/handoffs/<export>/reconciliation` | The file's rows with per-tax-code and overall totals. |

The `outcomes` tab states that external results are registered in a later step and shows none. The `recognition` tab keeps its earlier note.

## Actions

| Action | Behavior |
| --- | --- |
| Generate file | On a ready document. A panel shows the customer, document and total and needs a reason. Success opens the new file; "This file already exists" opens the existing one. |
| Confirm file | Shows the totals and the data digest and needs a reason. When it cannot be used it stays focusable with `aria-disabled="true"` and a visible reason: the user generated the file, the document was replaced, or the source document is not loaded. |
| Download | One menu with "Workbook (exact)", "Viewing copy (CSV, may round in spreadsheets)" and "Machine copy (CSV, exact)". Before confirmation the button is `aria-disabled` with "Available after another person confirms the file." A confirmed file whose document was replaced shows a "Document replaced" warning in the menu. The console checks the SHA-256 against `X-Content-SHA256` before saving; a mismatch saves nothing. A trust hold shows "Downloads are paused while the installation is on hold." |

Refusals map each reason to plain copy and stay visible. `limit`, `evidence_stale` and `dependency_unavailable` never show as success.

## States

- Loading, failed (retry, technical reference), denied and signed out follow the shared state views.
- No bill run yet: "No bill run yet, so there is nothing to hand off."
- No ready documents: "Record documents as issued in Invoices first", linking I01.
- `ready_state: not_permitted`: "You can see files but not documents ready to hand off." `unavailable`: "Documents ready to hand off are not available in this workspace."
- Unconfirmed files whose document was replaced or is not loaded are hidden behind "Show n unconfirmed files…".

## Layout and language

- Full viewport width. At 1024 px and wider the file view puts facts and the file list side by side; below that they stack. At 767 px and narrower the files list is stacked.
- No decorative colored borders or accent strips.
- EN, KO and AR. Arabic renders right to left; IDs, digests, periods, currency codes and amounts sit in `<bdi dir="ltr">`.
- Money uses the shared `Amount` component, verbatim from the server at the document scale; the console never parses money into a number.
- External references: the Stripe invoice workflow (finalized documents are immutable) and the Microsoft Dynamics 365 data management import job pattern (a file first, a separate import result later).
