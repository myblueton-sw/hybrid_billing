---
type: Screen Specification
title: I01 Invoices
description: List issuance documents per month and customer with their review state, total and source charge, open one document with its lines, record an approved document as issued for its bill run, and correct an issued document after close by credit note or reissue.
status: draft
ticket: HYB-536
updated: 2026-12-14
tags: [HYB-492, HYB-527, HYB-536, I01, issuance, invoices, corrections]
sources:
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s7-1a.md
  - resource: ../../../features/HYB-492/s7-2a-design.md
  - resource: ../../terminology/product-glossary.md
---

# I01 Invoices

## Purpose and audience

Show the documents of a month, where each one comes from, and whether it is recorded as issued in the bill run. This is step S7.1b of [HYB-492 design](../../../features/HYB-492/design.md). The data contract is [S7.1a](../../../features/HYB-492/s7-1a.md) section 3.

- **Audience.** Internal administrators. Example role: BL.
- **Rights.** Reading needs issuance draft `inspect`. Recording a document as issued needs `operate_closing` (the closing-operator right) and draft `inspect`; the screen states this in the rights line and under the action, and the server checks it. Submitting and approving documents need separate issuance rights and are not offered here (OD-4).
- **Mode.** The page label follows the session profile (design section 3.2): Invoices (`msp`), Chargeback statements (`single_enterprise`), Invoices and internal statements (`group`). The customer column and the run noun follow the mode. Amounts and actions are the same in every mode.

## Routes

| Route | Shows |
| --- | --- |
| `#/invoices` | The list. The query keys are `period` (YYYY-MM) and `customer` (customer ID). |
| `#/invoices/<draft>` | One document. `period` and `customer` are carried back to the list. Its Corrections section follows Bill run. |
| `#/invoices?view=corrections` | The Corrections tab: every correction, chain and total of one closed month (`period`). |

## Data

- **Documents.** `issuance_draft.list`, every page of one snapshot (at most 100 rows). The rows carry `contract` and `candidate` (S7.1a section 4).
- **Document detail.** `issuance_draft.inspect`, ten lines per page.
- **Bill-run state.** `GET /api/v1/bill-runs/{period}` (up to five row pages). The document's `contract` selects the row; its `issue` and `approve` closing items decide the state.
- **Expected revision.** `GET /api/v1/retention`, read when the document opens.
- **Command.** `bill_run.issue_complete` on the run's cycle with `contract`, `document` and `document_digest`.
- **Corrections (S7.2a).** `GET /api/v1/corrections?original=<draft>` on the detail and `?period=<YYYY-MM>` on the list and Corrections tab (up to five pages). Commands `correction.request`, `correction.approve` (field `digest`) and `correction.withdraw`, each with a rationale; target is the correction ID. Corrections exist only after the run is closed; before close the section says so and the request buttons are blocked with that reason.

Numbering is not wired (S7.1a R2), so an approved document that the issuance module also holds (`matching_approved`) counts as issued. Lines are not traced to individual charge lines (S7.1a R1).

## Layout

| Width | Layout |
| --- | --- |
| 768 px and wider | The rights line, the scope bar, then the document table. The detail is a full page: header facts, then Source charge and Bill run side by side (stacked below 1024 px), then the lines with exact line sums and an Evidence disclosure. |
| 767 px and narrower | The documents are a stacked list. The detail stacks every section. |

The layout uses the full viewport width at every size.

## External references

| Pattern | Source | Use |
| --- | --- | --- |
| Draft → finalized document, corrections afterwards | Stripe, https://docs.stripe.com/billing/invoices/workflow | Review state words |
| Credit notes on a finalized invoice, per line, up to the remaining amount | Stripe, https://docs.stripe.com/invoicing/dashboard/credit-notes | Per-line credit amounts capped at what is left |
| Invoice per customer and calendar month, awaiting approval → approved and sent | Vantage, https://docs.vantage.sh/msp_invoicing | Month scope and per-customer rows |

## Items

Behaviour, states and verification per item are in the [implementation record](README.md).
