---
type: Design
title: Inspecting a portfolio billing record
description: Keep the source list available while operators check an allocation or invoice.
status: draft
ticket: HYB-538
---

# Inspecting a portfolio billing record

The operator needs to compare adjacent records without losing the selected month or customer. Use the [SAP Fiori flexible column layout](https://www.sap.com/design-system/fiori-design-web/v1-154/page-types/page-layouts/flexible-column-layout-web-component) for list and detail placement and [Carbon data tables](https://carbondesignsystem.com/components/data-table/usage/) for the row action and selection cues. Follow the console type, spacing and color tokens.

On wide screens keep the list interactive beside a sticky detail column of about 38 percent. Retain the selected row and amount. On narrow screens use a full-screen dialog. Close or Escape returns to the row. Changing records resets record-specific inputs. Keep month, tenant, filters and existing action permissions.

In collection, Cost explorer and Showback, identify the customer, service and period before the allocation ID. Separate allocated cost from calculated charges. Show direct and shared cost with a total, contract rate and policy when supplied. Reveal units, tags and references on demand. Keep the full customer scope on monthly billing detail and distinguish the supplier cost from the customer charge. Invoice detail keeps issued totals, original amounts, applied adjustments, pending requests and publication status distinct. Do not derive charges from displayed rates.

Verify selection, return focus, narrow layout, amount agreement, technical evidence and cross-screen links on demo data. Leave the open month unchanged.

## Design decisions and verification

Fiori keeps master and detail visible during drill-down. Use two columns and omit a third because the operator compares one record at a time. Carbon places related values in labelled columns with row actions. Keep the row action, avoid putting the editor inside an expanded table row because it shifts the records being compared, and preserve IDs for distinguishing allocations of the same customer. The selected row has a check mark and a neutral fill.

The Claude CLI ui-designer supplied the layout direction from a description. Its source review of this design, the workspace stylesheet and cost evidence component was conditional. It did not receive render files. Independent financial review covered the design, change and monthly fallback. The API sends the monthly policy without per-line scope when there are no overrides. Never infer a missing policy from the amounts.

Browser checks used the local MSP demo together with the pending sign-in fix from PR #962. Korean desktop and mobile checks covered S03, S04, B03, B08, I01, customer and contract details. For the same February Vercel allocation the explorer, Showback and settlement displayed 459.58 direct and 45.95 shared, 505.53 total cost and 571.25 calculated charge in USD. The January invoice showed 439.63 cost and 57.15 markup, 496.78 total. Switching documents discarded the unsaved correction. Switching allocations reset the customer input. No billing operation was submitted.

The common S04 panel was also inspected in English and Arabic at 1280 and 390 pixels. The desktop divider was neutral, the selected row had no colored outline, the RTL panel appeared on the left and the mobile dialog used the full width. The independent visual comparison of rendered images and owner acceptance remain pending.
