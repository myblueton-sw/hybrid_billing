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

## Owner-requested readability review of c83457b9

**FAIL for readability and edit context.** The previous checks verified the amounts and navigation mechanics. They did not verify that the operator could identify the edit target after navigating from a broad lookup. This review covered Korean S04 and B03 in the local demo. No changes were submitted.

- **High priority.** Open the provider-wide Showback link, choose account allocations, and select a row. The detail showed contract C0947-03 while the price form still targeted C0002-01. [Pricing](../../../apps/console/src/app/PortfolioMeter.tsx) defaults to the first sorted customer. [Row selection](../../../apps/console/src/app/PortfolioSources.tsx) updates only the detail. The form supplies its own values for preview and save. A wrong write was not tested. Require explicit edit intent with the target customer, contract and service visible before editing.
- **High priority.** The identical Showback links take the operator to different scopes. The row link opened account allocation and displayed the allocation ID in the billing account filter. The provider link opened service totals. On a 1440 by 900 viewport, the tabs started at document position 989 and results at 1155 pixels. At 390 by 844, the initial result table started at 2266 pixels. Put results before pricing controls and distinguish provider totals from the selected allocation.
- **Medium priority.** The selected demo record repeats the 543.58 USD cost and shows 592.50 USD calculated charges without identifying the 48.92 USD difference. Keep direct cost, shared cost, markup and any corrections in one aligned calculation. Keep identifiers secondary. Restore the selected record when returning from Showback.

Verification used browser row and link clicks, tab changes, browser Back, screenshots and rendered position checks, plus source inspection with `git diff --stat origin/main...HEAD` and `nl -ba` on the two components. Corrective implementation and owner acceptance are pending.

## Read-first correction

Use one calculation with ledger amounts, a single currency label and secondary source evidence. For issued items without an invoice base, name the difference as combined markup and corrections. Show the matching totals above the group tabs. Distinguish the filtered Showback route from the selected allocation, retain the actual billing account filter and restore the row on Back. Open a scoped editor from the selected allocation only in an open MSP month. Keep the customer, contract and service fixed through preview and confirmation. Reset drafts on dismissal or identity and version changes. Verify the original Vercel example, switching records, a closed month and narrow layouts without closing February.

### Verification of the correction

On the local demo with the separate sign-in fix from #962, Cost explorer showed 494.17 direct plus 49.41 shared, 543.58 allocated, 48.92 markup and 592.50 calculated in USD. The selected Showback link retained vercel-01 and C0947-03. Back restored C0947-vercel. The results link showed Vercel service totals. Customer and allocation views retained 314 items with 66,215.00 allocated and 73,154.69 calculated.

In February, the 9% to 10% preview and confirmation targeted C0947-03. The service amount changed from 592.50 to 597.94 and the contract total from 616.35 to 622.01. After cancellation C0582-01 opened at 8% with saving disabled. The mobile service policy preview showed 564.39 for equal sharing. January was read-only. No changes were submitted. February remains open.

Checked Korean desktop and 390px mobile layouts, English and Arabic desktop details, scoped TypeScript compilation, calculation rendering and style tokens. The financial reviewer passed the design and implementation. Claude CLI authentication expired during the follow-up, so independent rendered comparison and owner acceptance remain pending.

## Settlement, invoices and AI cost review

Starting at 942f85e7, keep B08 filtered measures first and put whole-month operations in an explicit disclosure. Monthly operations remain global. For customer detail, resolve the inspected allocation within the selected customer and contract. Carry that identity to the issued document in I01. Re-resolve visible invoices from the current response. Keep correction and inquiry targets visible in confirmation, reject mismatched records and distinguish pending from applied adjustments. In R01 show AI totals, share within the selected scope, excluded cost and grouped usage count. Put the service breakdown before classification guidance. Preserve the source distinction between direct classification and mapped workloads.

The financial reviewer approved the plan with unscoped month totals, exact document identity and no repricing. Claude CLI ui-designer recommended a compact calculation, service and SKU table with secondary evidence, a split layout for wide screens and full-screen inspection on mobile. Reuse the existing Fiori and Carbon patterns above. Root owns the console and verification. Check February without settling it, use January demo copies for mutations, and compare the Vercel AI filter with its service rows.

### Verification of monthly billing, invoices and AI analysis

In the browser, Showback opened February settlement for C0947-03 and the selected Vercel allocation at USD 592.50. Switching to C0947-02 displayed Grafana Cloud at USD 115.13. The filtered list contained 63 customers. The confirmation identified all 1,000 customers and the full monthly amount. Cancelled without confirming. Both the original and the isolated copy remained open for February.

On a copy of the January synthetic ledger, C0947-03 opened DEMO-345678 from settlement. Switching to DEMO-345681 discarded the pending input. A USD −1.00 request was recorded only for C0947-vercel with USD 479.20 still billed. A usage inquiry matched the stored document digest for C0947-nebius at USD 17.71. No approval or reissue was submitted. The original still showed issued status. Switching rows exposed a stale selection on reload. Rechecked refreshed settlement, invoice and Showback selection and dismissal after synchronizing the route. A language switch after dismissal in Showback can still reuse the previous route parameters.

The Vercel AI filter showed USD 19,933.29 for 8,396 invocations, 100.0% mapped. Reset showed USD 173,166.59 across 19 groups, with USD 48,378.15 excluded. Checked the three pages in Korean, English and Arabic at 1280 and 390 CSS pixels, with no page overflow. Scoped TypeScript and 14 focused tests passed. Independent financial review passed including the selection fix. Claude CLI ui-designer compared the AI component with the design and received browser observations. Independent image comparison and owner acceptance remain pending.

### Language switch after inspection

At 8df1d865, PortfolioSources.tsx:184–187 updates the row and the browser address without a navigation event. App.tsx:247–259 can then restore a stale inspection from the rendered query on language selection. The owner requested a fix, Claude Fable visual review and a merge of PR #963 on 2026-12-29. Keep February open. Root owns portfolio language navigation and the focused regression. Use the current portfolio query for a language-only change on the same route. Preserve filters and the current selection or dismissal, including the invoice identity. Retain the existing navigation guard and other screen behavior. No changes to rates, amounts, permissions or API contracts. Verify switching, dismissal, refresh and narrow layouts on synthetic data. Compare the rendered list and detail with the references above.

### Verification of language navigation and visual comparison

On mac_mini, the in-app browser reproduced the closed C0947-vercel detail reopening on a Korean to English change at 8df1d865. The App.tsx change reads the current same-route portfolio query for language changes only. On the integrated demo with the sign-in fix from #962, closing then switching languages kept the list full width. Selecting C0582-vercel before switching retained C0582-01 in Arabic. Escape, Korean selection and reload kept the detail closed. Mobile dismissal returned focus to the row, and the navigation menu switched to Arabic without reopening the dialog. The settlement switch retained C0947-02. The invoice switch retained DEMO-345681, and closing it kept the contract filter without a selected document. February still showed the pre-settlement status for 1,000 customers. No billing operations were submitted.

Scoped TypeScript compilation of App.tsx initially caught an unrelated edit to selectView. The edit was removed and the corrected compiler process exited successfully. Reviewed the final diff for line limits and new comments. Browser checks covered 1280 px and 390 px widths. The change is limited to the console.

Claude CLI ui-designer using claude-fable-5-2 compared the actual demo images in output/validation/HYB-538-963 on 2026-12-29. It passed the Showback, monthly billing, invoice and AI views, including English dismissal, Arabic placement and mobile details. The first explorer image captured loading. A bounded review passed the loaded explorer and collection images. Root compared the matching 543.58 allocated and 592.50 calculated USD across collection, explorer, Showback and settlement. Advisory observations included Arabic identifier wrapping, detail label order and wording, adjacent dividers, and collection reset placement and repeated totals. Independent visual comparison is complete. This does not record owner screen acceptance.

### S04 single account

Owner screenshot, 2026-12-29 at 1091e6a4. In PortfolioSources.tsx:325–410 and 624–846 the single filtered group account used a comparison table and a second pane. The operator needs the monthly account cost and usage first. Claude Fable 5.2 reviewed the supplied Nebius image and proposed one full-width result. Use the [Carbon data table guidance](https://carbondesignsystem.com/components/data-table/usage/) consulted on 2026-12-29 for the action toolbar and progressive disclosure of secondary evidence. Retain the existing flexible layout for comparisons. Do not use a second column for a one-row comparison.

Root owns the component, styles, terminology and focused checks. Restrict the new view to a single filtered non-MSP account without allocation metering or supplemental rows. Reuse account amounts and the row comparison with prior month. Preserve original FOCUS units, details and separate billed amounts for multiple lines or differing costs. Keep tags and receipt accessible. Keep the existing back and CSV controls. No changes to the API, calculations, permissions or billing state. Verify the example, multiple accounts, mobile and RTL.

On 2026-12-29, the integrated local demo with the sign-in change from #962 showed Mirae Logistics G02-nebius in February 2026 at 1,101,977.25 USD, matching the Nebius four-account comparison. The single result displayed the current total once, January at 1,016,317.50 USD, a +85,659.75 USD change and 400,719 GPU-hour. The browser opened tags and the full FOCUS 1.2 reference, reset the filters and reopened the account in the comparison list. Switching Korean to English, Arabic and back retained the account and units. Desktop at 1280 px and expanded Korean at 390 px had no document overflow. No settlement or billing writes were made.

Claude CLI ui-designer (claude-fable-5-2) passed the before/after visual comparison using the desktop, expanded, translated and mobile demo captures in output/validation/HYB-538-account54. Advisory notes included the receipt label and English comparison wording. Independent financial display review passed the scoped design and source diff. Scoped TypeScript compilation and the two account rendering and nine shared style checks passed. Multiple usage lines and a missing prior period were checked with component fixtures. Mobile English and Arabic and owner acceptance remain unverified.

### Single and multiple results across portfolio menus

On 2026-12-30 the owner requested Git synchronization first, then merge of #964 and equivalent layouts for other menus with February left open. Local main fast-forwarded to 1091e6a4 before the merge. The remote merge bf56aab7 was fetched and local main matched its tree and #964. Root owns the console, terminology and browser checks. This change targets the four portfolio navigation profiles at portfolio-model.ts:154–159, including analysis and document details. Secondary tools outside portfolio navigation are unchanged.

At bf56aab7, PortfolioTable.tsx:19–85 renders a comparison table for a single result. PortfolioSources.tsx:628–852, PortfolioTable.tsx:656–686 and SplitInvoices.tsx:445–659 can split a one-record list and its details. Adopt the labelled facts of the [GOV.UK summary list](https://design-system.service.gov.uk/components/summary-list/) and preserve the [Carbon comparison table](https://carbondesignsystem.com/components/data-table/usage/) and explicit selection for multiple results. Both consulted 2026-12-30. Avoid a second pane, decorative edges or repeated one-row totals. Claude Fable 5.2 reviewed the existing demo renders and proposed full-width facts, original scope actions, disclosures and two across on mobile.

Use complete filtered counts, never a page remainder or one customer as a substitute for one document. Preserve empty results, identity, units, links, policy and breakdown evidence. Show a lone allocation, customer line or matched document inline, keeping edit and correction forms closed. Keep customer totals distinct from filtered amounts. No API, monetary logic, mutation or permission changes. Test filtered and multiple results on each applicable menu, including mobile, RTL and January issued documents. Keep the unfiltered February settlement open.

Scoped TypeScript compilation and 14 rendering and style checks passed, including a final page with one row. Independent billing review passed the design and implementation including the bounded display corrections. The first browser pass found a gap between customer link lines and a stranded status. After fixing both, clicking the customer opened its seven lines and the status fit the second row. The local demo included the pending sign-in fix from #962. The initial sample showed single and multiple attention rows. With scheduled data the attention queue was empty.

The browser exercised the four portfolio menus, including the read-only access view, account filters, service mapping and all analysis tabs. Group G02-nebius showed 1,101,977.25 USD and 400,719 GPU-hours. February Snowflake for C0023 showed 105.46 USD allocated cost and 114.95 USD computed charges in collection, exploration and Showback. The editor targeted C0023-01 at 9% and was dismissed without saving. The January customer had three contracts and seven invoices. Filtering for DEMO-340135 showed C0023-01 and 96.36 USD inline. February stayed open for all 1,000 customers with no invoices issued.

At 390 px Korean, English and Arabic showed no document overflow on single invoice and allocation details or on single and multiple monthly billing results. Desktop Korean, English and Arabic checks included neutral dividers and RTL direction. Claude CLI ui-designer (claude-fable-5-2) passed the visual comparison of ten demo captures in output/validation/HYB-538-result55 with the earlier collection screen. Advisories remain on collection reset wrapping, terminology and label consistency, the contract selector caret and Arabic copy. Owner acceptance is pending.
