---
type: Design
title: Administrator menu review and Connections layout
description: Review local navigation and improve access to the tasks on Connections.
status: draft
ticket: HYB-571
updated: 2026-12-30
---

# Administrator menu review and Connections layout

The owner reported a long stack of settlement history, registration evidence and configuration on Connections. Inspect every destination in both visible local admin sidebars at 1440 and 390 pixels. Prioritize observed navigation and readability failures.

Root owns console presentation, tests and wiki. Claude ui-designer leads visual review. Retain the [Connections baseline](../HYB-480/r2c-design.md), full width, localized labels, RTL, existing permissions and distinct demo and live flows. Use the existing view navigation for registration evidence. Bring explicit views directly below their selector. Separate unrelated monthly settlement and automation from the cloud list with compact disclosures or existing navigation, preserving drafts and deep links. Follow GOV.UK details and Carbon tabs patterns for progressive disclosure and related views. No new sidebar routes, content duplication, financial actions or API changes.

Verify keyboard operation, desktop and mobile layout, direct links, locale changes and back navigation with synthetic data. Owner visual acceptance remains separate.

## Revision after baseline review

Follow Fable's disclosure recommendation. Use native details for FOCUS and registration with 44px summary rows, neutral dividers, no nested card, square controls and a 72ch limit for instructions. Keep settlement mounted and preserve its selection on collapse. There is no dedicated monthly settlement route. For explicit registration parameters, put expanded evidence first and keep the list accessible below. Retain the existing single Operations home link. Leave global shell geometry and unrelated error handling intact.

The inventory found 26 operations and 12 MSP links. Exchange rates and Imports exceed seven mobile viewports. Provide one localized in-flow back-to-top button at the end of long admin screens only. It must return focus to main without changing the hash, covering content or adding a sidebar item.

A further mobile check found a zero-width customer name in monthly billing. Remove the shared inline-flex centering override for that link to restore its own stretching column layout. Keep the touch target and all amounts unchanged.

The header review found that Contribution and support showed the screen directory title and planning count. Reuse the existing translated menu title as its single heading, keep the repository link and remove the directory description only on this route.
