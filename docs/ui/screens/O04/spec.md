---
type: Screen Specification
title: O04 Customer hub
description: See everything about one customer in one place (accounts, contract, pricing, monthly charges, approvals, invoices and inquiries) and open the screen where each change is made.
status: draft
ticket: HYB-516
updated: 2026-12-13
tags: [HYB-492, HYB-516, O04, customers]
sources:
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s5-1.md
  - resource: ../../terminology/product-glossary.md
---

# O04 Customer hub

## Purpose and audience

Answer "everything about customer X" in one place. This is HYB-490 change 3 and the per-customer repricing pattern recorded in [HYB-492 design](../../../features/HYB-492/design.md) section 4.3. O04 is read only. Every change happens on the screen it links to.

- **Audience.** Internal administrators. Example roles: AM, PR, BL and AP.
- **Admission.** Admission is that of the customer read: session cookie, CSRF header and the organizations read admission ([S5.1](../../../features/HYB-492/s5-1.md) section 2.1).
- **Mode.** Labels use the MSP layout. Mode-aware labels and the per-mode default list come in step S5.3 (design section 3). The server already picks the default list from the workspace profile.

## Routes

| Route | Shows |
| --- | --- |
| `#/customers` | The list. The query keys are `period`, `q`, `type` and `row` (the selected row at 1280 px and wider). |
| `#/customers/<id>` | The detail. The query keys are `view` (`summary`, `accounts`, `charges`, `approvals`, `invoices` or `inquiries`), plus `period`, `q` and `type`, which are carried from the list. |
| `view=contract`, `view=pricing` | These open the Summary tab and scroll to the Contract or Pricing panel (design section 4.0). |

## Data

- **List.** `GET /api/v1/customers?period=&q=&type=&after=`.
- **Detail.** `GET /api/v1/customers/{id}?period=`.
- **Month picker.** `GET /api/v1/bill-runs` (first page) only lists months in the month picker.

The server chooses the default month and the default type list. Sections named in `omitted_sections` are withheld, never zeroed. `open_inquiries`, `invoices`, `inquiries` and contract `payment_terms` are `unavailable` until steps S7.x.

## Layout

| Width | Layout |
| --- | --- |
| 1280 px and wider | A list-detail split. Selecting a name opens the customer summary in a resizable pane of about 40%; the pane links to the full customer page. While the pane is open, the Change column moves out of the table. Open inquiries is hidden until step S7. |
| 768 to 1279 px | Table only, without the Change column. Selecting a name opens the full customer page, whose breadcrumb returns to the list and restores focus to the row. |
| 767 px and narrower | A stacked list. Each item shows the name, the status, the charge and the next action. The detail is a full page whose tab tables are stacked items. |

The layout uses the full viewport width at every size.

## Items

Behaviour, states and verification per item are in the [implementation record](README.md).
