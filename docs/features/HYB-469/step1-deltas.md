---
type: ImplementationPlan
title: HYB-469 step 1 changes of 4 px or more
description: Lists every console CSS declaration whose value changes by 4 px or more in HYB-469 step 1, regenerated from the final step 1 codemod at base c274ee23, for ui-designer review. It records the rules, the whitelisted values and the deviations from the list reviewed with the plan.
status: draft
ticket: HYB-469
updated: 2026-12-03
tags: [HYB-469, design-system, console]
sources:
  - resource: plan.md
  - resource: verification.md
---

# Step 1 changes of 4 px or more

## How the list was made

- **Scope.** The final step 1 codemod over the 81 CSS files under `apps/console/src` at `c274ee23`, the base of the step 1 branch. Paths are relative to `apps/console/src`, and line numbers are those of the rule's selector at `c274ee23`. The codemod and its scan are local to the session; the guard test `shared/style-tokens.test.ts` keeps the result.
- **Spacing rule.**
  - Literal px and rem values (rem counted as 16 px) and `var(--hb-sp-N)` values map to the nearest step on the scale 4/8/12/16/24/32/48, with ties going to the smaller step. Values above 48 map to 48.
  - The page-level 20 and 28 px gaps reviewed with the plan map to `--space-section`. Those rows are marked `*`: 32 at ≥1024 px, otherwise 24.
  - Zero, auto, negative offsets, 1 px hairlines and relative units (`%`, `ch`, `vw`, `calc()`, `clamp()`) are unchanged.
- **Font rule.** Sizes map as in plan section 3.5. Sizes in a rule that sets the mono family become `--text-mono-14` when they were 16 px or smaller.
- **Control rule.**
  - A height of 28 to 56 px on a button, input, select, summary, table row, tab or review control maps to `--control-h` (44 px).
  - A value of 36 px or less maps to `--control-h-compact` instead, unless the selector is a review control, a tab, an input or a select (decision D3). Rows marked `†` are compact: 36 px under `(pointer: fine) and (not (any-pointer: coarse))`, otherwise 44 px.
  - A page rule whose only targets are buttons, inputs or selects and whose height became `--control-h` is removed, because the shared control rule already gives 44 px. Rows say so. Rules inside media or container queries and textarea rules keep their declaration.
- **Removed page h1 rules.** The page-level h1 size, weight and line height in `entry.css`, `service-shell.css`, `planning.css`, `service.css` and the overview header are removed, so the shared h1 (24/32 600, 20 px below 768 px) applies. Rows say so.
- **What is listed.** Only declarations whose value changes by 4 px or more, 20 → 16 included.

## Changes not in the table

- **Default control height.** `shared/styles.css` `:root` `--ui-control-h` changes from 36 px on fine pointers to `--control-h` (44 px) on every pointer, so every default button, input and select without its own height grows from 36 to 44 px on a desktop pointer (decision D3).
- **Type aliases.** `--ui-small` changes from 13 to 14 px in left-to-right pages; Arabic `--ui-size` changes from 15 to 16 px and Arabic `--ui-caption` from 13 to 12 px. Each is under 4 px.

## Whitelisted values and exceptions

- **Checkboxes and radio buttons** are not controls in the height rule. They keep a visual size of 16–24 px, and their 44 px hit area comes from the label or the table cell.
- **Close-button reservation** (`modules/identity/pages/access/access.css:443`, `padding-inline-end`) stays at its existing 112 px. It reserves room for the close control, not rhythm; the step 1 design review asked to keep it rather than change it without a rendered capture of the open closable panel.
- **Declaration-row alignment** (`modules/pricing/pages/infrastructure-cost/screen.css:314`, `padding-inline-start`). Kept at 60 px: cell padding 12 + checkbox 24 + gap 12 + cell padding 12.
- **`.entry-form-layout`** gets the deliberate 48 px column gap; it is on the scale, so no whitelist entry is needed.
- **`.review-heading button`** targets 44 px, because review controls are never compact.

## Deviations from the list reviewed with the plan

- **Review and input controls are never compact.** `.service-shell .review-heading #confirm-review` (36 → 44), `.pager select, .pager button` (32 → 44 instead of 36, because the rule also sets the select), `.planning-app` buttons, inputs and selects (36 → 44), `.overview-workspace select` and `.overview-closing-filters select` (36 → 44) follow decision D3. The plan's list kept them at 36.
- **Mobile h1.** Removing the page h1 rules makes the 767 px h1 20 px on the entry, service-task and planning pages (24 or 22 before).
- **The close-button reservation** stays 112 px (unchanged).

| File:line | Selector | Property | Current | Target |
| --- | --- | --- | --- | --- |
| `app/entry.css:27` | `.entry-main h1` | `font-size` | `28px` | 24px (page h1 rule removed; global h1 applies) |
| `app/entry.css:106` | `.entry-designed .entry-intro > h1` | `padding-top` | `72px` | 48px |
| `app/entry.css:120` | `.entry-designed .entry-access` | `padding-bottom` | `64px` | 48px |
| `app/entry.css:126` | `.entry-designed .entry-installation, .entry-designed .entry-intro-help` | `padding` | `72px 40px 48px` | 48px 32px 48px |
| `app/entry.css:137` | `.entry-installation > div` | `margin-bottom` | `var(--hb-sp-20)` | 16px |
| `app/entry.css:186` | `.entry-recovery` | `margin-top` | `var(--hb-sp-20)` | 16px |
| `app/entry.css:190` | `.entry-login-fields form` | `gap` | `var(--hb-sp-20)` | 16px |
| `app/entry.css:222` | `.entry-form-layout` | `gap` | `64px` | 48px |
| `app/entry.css:229` | `.entry-card form` | `gap` | `var(--hb-sp-20)` | 16px |
| `app/entry.css:347` | `.entry-selection` | `padding-top` | `var(--hb-sp-20)` | 16px |
| `app/entry.css:420` | `.entry-designed .entry-access` | `padding` | `0 var(--ui-gutter) 40px` | 0 var(--ui-gutter) 32px |
| `app/entry.css:437` | `.entry-main h1` | `font-size` | `24px` | 20px (page h1 rule removed; global h1 applies) |
| `app/header.css:82` | `.header-options [role="option"]` | `gap` | `var(--hb-sp-20)` | 16px |
| `app/remaining-shell.css:37` | `.ops-notice-search` | `margin-block` | `20px` | 16px |
| `app/service-shell.css:66` | `.service-shell .service-navigation details > a` | `padding-inline-start` | `28px` | 24px |
| `app/service-shell.css:82` | `.service-shell .planning-main h1` | `font-size` | `28px` | 24px (page h1 rule removed; global h1 applies) |
| `app/service-shell.css:114` | `.service-shell .review-heading #confirm-review` | `min-block-size` | `36px` | 44px |
| `app/service-shell.css:139` | `.service-shell .planning-main` | `padding` | `20px 16px` | 16px 16px |
| `app/service-shell.css:151` | `.service-shell .planning-main h1` | `font-size` | `24px` | 20px (page h1 rule removed; global h1 applies) |
| `modules/administration/pages/licenses/live.css:4` | `.p07-state` | `padding` | `16px 20px` | 16px 16px |
| `modules/administration/pages/licenses/live.css:19` | `.p07-errors` | `padding` | `16px 20px` | 16px 16px |
| `modules/administration/pages/recovery/live.css:576` | `.p03-live .p03-rows-foot` | `margin-block` | `16px 28px` | 16px 24px |
| `modules/administration/pages/release-evidence/live.css:799` | `.p05-live .live-primary, .p05-live .live-secondary` | `padding-inline` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:1` | `.planning-main .b08-screen` | `gap` | `20px` | 32px* |
| `modules/calculation/pages/billing-runs/screen.css:154` | `.b08-summary > dl` | `padding-block` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:348` | `.b08-seller > p:last-child` | `margin-block-start` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:355` | `.b08-detail .b08-boundary` | `margin-block-end` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:362` | `.b08-error` | `padding` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:381` | `.b08-desktop-detail` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:419` | `.b08-mobile-list > article` | `padding-block` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:428` | `.b08-mobile-list > article > .b08-detail` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:478` | `.b08-baseline-strip` | `padding-block` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:542` | `.b08-flow` | `gap` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:542` | `.b08-flow` | `padding-inline-start` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:542` | `.b08-flow` | `padding-block` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:560` | `.b08-authorities` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:611` | `.b08-run-grid > .b08-empty-state` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:642` | `.b08-check-groups > section` | `padding-block-end` | `20px` | 16px |
| `modules/calculation/pages/billing-runs/screen.css:651` | `.b08-mobile-list > article > .b08-detail` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:154` | `.b10-unconnected, .b10-empty` | `padding-block` | `28px` | 24px |
| `modules/calculation/pages/claim-history/screen.css:160` | `.b10-error` | `padding` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:226` | `.b10-result > header` | `margin-block-end` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:239` | `.b10-result > section, .b10-result > .b10-evidence` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:271` | `.b10-currency-basis > dl` | `gap` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:287` | `.b10-blockers` | `margin-block` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:301` | `.b10-result > .b10-readonly` | `padding-block-start` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:309` | `.b10-pager` | `margin-block` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:384` | `.b10-mobile-detail` | `padding-block` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:402` | `.b10-mobile-detail` | `padding-block` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:484` | `.b10-result h4` | `margin-block-start` | `20px` | 16px |
| `modules/calculation/pages/claim-history/screen.css:494` | `.b10-values` | `gap` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:154` | `.b11-unconnected, .b11-empty` | `padding-block` | `28px` | 24px |
| `modules/history/pages/credits-cases/screen.css:160` | `.b11-error` | `padding` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:226` | `.b11-result > header` | `margin-block-end` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:239` | `.b11-result > section, .b11-result > .b11-evidence` | `padding-block-start` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:271` | `.b11-currency-basis > dl` | `gap` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:287` | `.b11-blockers` | `margin-block` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:301` | `.b11-result > .b11-readonly` | `padding-block-start` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:309` | `.b11-pager` | `margin-block` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:384` | `.b11-mobile-detail` | `padding-block` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:402` | `.b11-mobile-detail` | `padding-block` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:484` | `.planning-main .b11-screen .b11-result h4` | `margin-block-start` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:494` | `.b11-values` | `gap` | `20px` | 16px |
| `modules/history/pages/credits-cases/screen.css:544` | `.b11-money-values` | `margin-block` | `16px 20px` | 16px 16px |
| `modules/identity/pages/access/access.css:39` | `.remaining-security .access-bullets` | `padding-inline-start` | `20px` | 16px |
| `modules/identity/pages/authentication/trust.css:1` | `.remaining-security .m02-live` | `gap` | `40px` | 32px |
| `modules/identity/pages/my-security/history.css:143` | `[data-security-screen="M05"] .mysec-hist-table tbody tr` | `min-block-size` | `56px` | 44px |
| `modules/identity/pages/my-security/session-query.css:6` | `.mysec-result-rows` | `padding-inline-start` | `20px` | 16px |
| `modules/identity/pages/users/bulk.css:319` | `[data-security-screen="M01"] .m01-people, [data-security-screen="M01"]` | `padding-inline-start` | `20px` | 16px |
| `modules/identity/pages/users/live.css:58` | `.remaining-security .live-primary, .remaining-security .live-secondary` | `padding` | `0 20px` | 0 16px |
| `modules/identity/pages/users/live.css:92` | `.remaining-security .live-table tbody tr` | `min-block-size` | `56px` | 44px |
| `modules/identity/pages/users/live.css:325` | `.remaining-security .live-sections` | `gap` | `40px` | 32px |
| `modules/identity/pages/users/live.css:343` | `.remaining-security .live-proposal` | `padding-block` | `20px` | 16px |
| `modules/identity/screen-ui/security.css:79` | `.security-connection` | `padding-block` | `0 20px` | 0 16px |
| `modules/identity/screen-ui/security.css:102` | `.security-section-heading` | `margin-block-end` | `20px` | 16px |
| `modules/identity/screen-ui/security.css:119` | `.security-fields` | `gap` | `20px 24px` | 16px 24px |
| `modules/issuance/pages/approval-inbox/documents/documents.css:1` | `.b09-documents, .b09-doc-attempts` | `padding-block` | `1.25rem` | 16px |
| `modules/issuance/pages/approval-inbox/documents/documents.css:5` | `.b09-doc-history-grid` | `margin-block` | `1.25rem` | 16px |
| `modules/issuance/pages/approval-inbox/documents/documents.css:22` | `.b09-doc-detail, .b09-doc-review, .b09-doc-form` | `padding-block` | `1.25rem` | 16px |
| `modules/issuance/pages/approval-inbox/drafts/screen.css:1` | `.b09-draft-detail` | `padding` | `1.25rem` | 16px |
| `modules/issuance/pages/approval-inbox/final-request/screen.css:1` | `.b09-final-request,.b09-final-attempts` | `margin-block-start` | `40px` | 32px |
| `modules/issuance/pages/approval-inbox/final-request/screen.css:12` | `.b09-final-summary ul` | `padding-inline-start` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/final-request/screen.css:16` | `.b09-final-actions button` | `min-block-size` | `40px` | 44px (page control height removed; global control height applies) |
| `modules/issuance/pages/approval-inbox/screen.css:154` | `.b09-unconnected, .b09-empty` | `padding-block` | `28px` | 24px |
| `modules/issuance/pages/approval-inbox/screen.css:160` | `.b09-error` | `padding` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:226` | `.b09-result > header` | `margin-block-end` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:239` | `.b09-result > section, .b09-result > .b09-evidence` | `padding-block-start` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:271` | `.b09-currency-basis > dl` | `gap` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:287` | `.b09-blockers` | `margin-block` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:301` | `.b09-result > .b09-readonly` | `padding-block-start` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:309` | `.b09-pager` | `margin-block` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:399` | `.b09-mobile-detail` | `padding-block` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:463` | `.b09-screen .b09-decision-result` | `padding` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:481` | `.b09-screen .b09-decision-actions` | `margin-block` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:524` | `.b09-screen .b09-recorded-heading` | `margin-block-start` | `28px` | 24px |
| `modules/issuance/pages/approval-inbox/screen.css:536` | `.b09-screen .b09-confirm-summary` | `margin-block-start` | `20px` | 16px |
| `modules/issuance/pages/approval-inbox/screen.css:552` | `.b09-screen .b09-result > .b09-decision` | `padding-block-end` | `20px` | 16px |
| `modules/onboarding/onboarding.css:1` | `.setup-wizard` | `gap` | `var(--hb-sp-20)` | 16px |
| `modules/onboarding/onboarding.css:21` | `.setup-steps-nav button` | `min-height` | `52px` | 44px (page control height removed; global control height applies) |
| `modules/onboarding/onboarding.css:122` | `.setup-plan` | `margin-top` | `var(--hb-sp-20)` | 16px |
| `modules/onboarding/onboarding.css:127` | `.setup-subsection` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | 16px 16px |
| `modules/onboarding/pages/retained-connections/screen.css:58` | `.retained-connection-context` | `padding-block-end` | `20px` | 16px |
| `modules/onboarding/pages/retained-connections/screen.css:221` | `.retained-connection-detail` | `gap` | `20px` | 16px |
| `modules/onboarding/pages/retained-connections/screen.css:375` | `.retained-connection-detail > dl` | `gap` | `20px 32px` | 16px 32px |
| `modules/operations/pages/core-index-close/closing.css:58` | `.closing-counts` | `margin-block` | `20px` | 16px |
| `modules/operations/pages/overview/commercial.css:43` | `.overview-shell .service-related summary` | `min-block-size` | `32px` | 36px† |
| `modules/operations/pages/overview/commercial.css:76` | `.overview-shell .review-heading #confirm-review` | `min-block-size` | `40px` | 44px |
| `modules/operations/pages/overview/commercial.css:99` | `.overview-dashboard.unified-overview` | `gap` | `20px` | 16px |
| `modules/operations/pages/overview/commercial.css:104` | `.overview-dashboard.unified-overview :is(button, input, select)` | `min-block-size` | `40px` | 44px (page control height removed; global control height applies) |
| `modules/operations/pages/overview/commercial.css:136` | `.unified-overview .unified-picker summary` | `min-block-size` | `40px` | 44px |
| `modules/operations/pages/overview/commercial.css:185` | `.unified-overview .overview-amounts > div` | `padding-inline` | `20px` | 16px |
| `modules/operations/pages/overview/commercial.css:214` | `.unified-overview .unified-money bdi` | `font-size` | `28px` | 24px |
| `modules/operations/pages/overview/commercial.css:248` | `.overview-workboard, .unified-overview .unified-panel` | `padding` | `20px 0 0` | 16px 0 0 |
| `modules/operations/pages/overview/commercial.css:375` | `.overview-chart-frame` | `margin-block-start` | `20px` | 16px |
| `modules/operations/pages/overview/commercial.css:469` | `.overview-example-config summary` | `min-block-size` | `40px` | 44px |
| `modules/operations/pages/overview/focus.css:23` | `.focus-amounts` | `padding-block` | `20px` | 16px |
| `modules/operations/pages/overview/focus.css:23` | `.focus-amounts` | `gap` | `20px` | 16px |
| `modules/operations/pages/overview/focus.css:30` | `.focus-amounts > div` | `padding-inline-end` | `20px` | 16px |
| `modules/operations/pages/overview/focus.css:42` | `.focus-money` | `font-size` | `28px` | 24px |
| `modules/operations/pages/overview/focus.css:63` | `.focus-chart` | `margin-block` | `28px 20px` | 24px 16px |
| `modules/operations/pages/overview/focus.css:272` | `.overview-dashboard.unified-overview .focus-providers .focus-table but` | `min-block-size` | `32px` | 36px† |
| `modules/operations/pages/overview/overview.css:62` | `.unified-summary` | `padding-block` | `20px` | 16px |
| `modules/operations/pages/overview/overview.css:102` | `.unified-panel` | `padding` | `20px` | 16px |
| `modules/operations/pages/overview/overview.css:239` | `.unified-exceptions ul` | `padding-inline-start` | `20px` | 16px |
| `modules/operations/pages/overview/overview.css:342` | `.overview-workspace select` | `min-height` | `36px` | 44px (page control height removed; global control height applies) |
| `modules/operations/pages/overview/overview.css:488` | `.overview-closing-filters select` | `min-block-size` | `36px` | 44px (page control height removed; global control height applies) |
| `modules/organizations/pages/contracts/setup/parts.css:52` | `.o03-events` | `padding-inline-start` | `20px` | 16px |
| `modules/pricing/pages/allocation-policies/screen.css:1` | `.allocation-screen` | `gap` | `20px` | 32px* |
| `modules/pricing/pages/allocation-policies/screen.css:37` | `.allocation-screen :is(button, input, select)` | `min-block-size` | `40px` | 44px (page control height removed; global control height applies) |
| `modules/pricing/pages/allocation-policies/screen.css:79` | `.allocation-screen .allocation-text-button` | `min-block-size` | `32px` | 36px† |
| `modules/pricing/pages/allocation-policies/screen.css:138` | `.allocation-evidence summary` | `min-block-size` | `32px` | 36px† |
| `modules/pricing/pages/allocation-policies/screen.css:166` | `.allocation-error-summary` | `padding` | `16px 20px` | 16px 16px |
| `modules/pricing/pages/allocation-policies/screen.css:170` | `.allocation-error-summary ul` | `padding-inline-start` | `20px` | 16px |
| `modules/pricing/pages/allocation-policies/screen.css:223` | `.allocation-policy-fields summary` | `min-block-size` | `32px` | 36px† |
| `modules/pricing/pages/allocation-policies/screen.css:236` | `.allocation-target-toolbar` | `gap` | `8px 20px` | 8px 16px |
| `modules/pricing/pages/allocation-policies/screen.css:307` | `.allocation-table summary` | `min-block-size` | `32px` | 36px† |
| `modules/pricing/pages/allocation-policies/screen.css:352` | `.allocation-input-totals` | `gap` | `12px 20px` | 12px 16px |
| `modules/pricing/pages/allocation-policies/screen.css:392` | `.allocation-conservation` | `gap` | `20px` | 16px |
| `modules/pricing/pages/allocation-policies/screen.css:392` | `.allocation-conservation` | `padding-block` | `20px` | 16px |
| `modules/pricing/pages/allocation-policies/screen.css:413` | `.allocation-result-actions` | `gap` | `12px 20px` | 12px 16px |
| `modules/pricing/pages/allocation-policies/screen.css:427` | `.allocation-policy-summary` | `padding` | `20px 0` | 16px 0 |
| `modules/pricing/pages/allocation-policies/screen.css:450` | `.allocation-screen` | `gap` | `20px` | 32px* |
| `modules/pricing/pages/allocation-policies/screen.css:482` | `.allocation-policy-fields` | `gap` | `20px` | 16px |
| `modules/pricing/pages/allocation-policies/screen.css:588` | `.allocation-conservation` | `gap` | `20px` | 16px |
| `modules/pricing/pages/commitment-benefits/screen.css:169` | `.b06-screen .b06-counts` | `gap` | `20px` | 16px |
| `modules/pricing/pages/commitment-benefits/screen.css:169` | `.b06-screen .b06-counts` | `padding-block-end` | `20px` | 16px |
| `modules/pricing/pages/commitment-benefits/screen.css:350` | `.b06-screen .b06-identity` | `margin-block` | `20px` | 16px |
| `modules/pricing/pages/commitment-benefits/screen.css:371` | `.b06-screen .b06-reconciliation` | `padding-block` | `20px` | 16px |
| `modules/pricing/pages/commitment-benefits/screen.css:606` | `.b06-screen .b06-charge-records article` | `padding-block` | `20px 12px` | 16px 12px |
| `modules/pricing/pages/fx-rounding/screen.css:12` | `.planning-main .b05-screen h2` | `margin` | `0 0 20px` | 0 0 16px |
| `modules/pricing/pages/fx-rounding/screen.css:201` | `.b05-screen .b05-workspace` | `gap` | `28px` | 32px* |
| `modules/pricing/pages/fx-rounding/screen.css:211` | `.b05-screen .b05-fields` | `gap` | `16px 20px` | 16px 16px |
| `modules/pricing/pages/fx-rounding/screen.css:498` | `.b05-screen .b05-comparison-table` | `margin-block-end` | `28px` | 24px |
| `modules/pricing/pages/infrastructure-cost/screen.css:32` | `.infrastructure-cost :is(button, input, select)` | `min-block-size` | `40px` | 44px (page control height removed; global control height applies) |
| `modules/pricing/pages/infrastructure-cost/screen.css:68` | `.infra-toolbar` | `gap` | `16px 20px` | 16px 16px |
| `modules/pricing/pages/infrastructure-cost/screen.css:86` | `.infra-source-notice, .infra-feedback` | `padding` | `20px` | 16px |
| `modules/pricing/pages/infrastructure-cost/screen.css:95` | `.infra-source-facts` | `gap` | `16px 40px` | 16px 32px |
| `modules/pricing/pages/infrastructure-cost/screen.css:411` | `.infrastructure-cost` | `gap` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:1` | `.planning-main .b07-screen` | `gap` | `20px` | 32px* |
| `modules/pricing/pages/marketplace/screen.css:174` | `.b07-summary > dl` | `padding-block` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:374` | `.b07-seller > p:last-child` | `margin-block-start` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:381` | `.b07-detail .b07-boundary` | `margin-block-end` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:388` | `.b07-error` | `padding` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:410` | `.b07-desktop-detail` | `padding-block-start` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:460` | `.b07-mobile-list > article` | `padding-block` | `20px` | 16px |
| `modules/pricing/pages/marketplace/screen.css:469` | `.b07-mobile-list > article > .b07-detail` | `padding-block-start` | `20px` | 16px |
| `modules/pricing/pages/sales-pricing/screen.css:8` | `.planning-main .sales-pricing h2` | `margin` | `0 0 20px` | 0 0 16px |
| `modules/pricing/pages/sales-pricing/screen.css:89` | `.pricing-identity` | `gap` | `20px` | 16px |
| `modules/pricing/pages/sales-pricing/screen.css:89` | `.pricing-identity` | `padding-block` | `20px` | 16px |
| `modules/pricing/pages/sales-pricing/screen.css:111` | `.pricing-source-note` | `gap` | `20px` | 16px |
| `modules/pricing/pages/sales-pricing/screen.css:146` | `.pricing-fields` | `gap` | `18px 20px` | 16px 16px |
| `modules/pricing/pages/sales-pricing/screen.css:198` | `.pricing-draft` | `padding-block-start` | `20px` | 16px |
| `modules/pricing/pages/sales-pricing/screen.css:264` | `.pricing-validation` | `margin-block` | `20px` | 16px |
| `modules/sources/pages/collected-source-data/style.css:23` | `.collected-source :is(button, input, select)` | `min-block-size` | `40px` | 44px (page control height removed; global control height applies) |
| `modules/sources/pages/collected-source-data/style.css:27` | `.collected-toolbar` | `gap` | `12px 20px` | 12px 16px |
| `modules/sources/pages/collected-source-data/style.css:50` | `.collected-provenance summary, .collected-reference summary, .collecte` | `min-block-size` | `40px` | 44px |
| `modules/sources/pages/collected-source-data/style.css:67` | `.collected-scope` | `padding-block` | `20px` | 16px |
| `modules/sources/pages/collected-source-data/style.css:80` | `.collected-totals` | `gap` | `16px 40px` | 16px 32px |
| `modules/sources/pages/collected-source-data/style.css:235` | `.collected-source` | `gap` | `20px` | 16px |
| `modules/sources/pages/collected-source-data/style.css:239` | `.overview-shell .collected-source` | `gap` | `20px` | 16px |
| `modules/sources/pages/collected-source-data/style.css:555` | `.collected-unsupplied ul` | `padding-inline-start` | `20px` | 16px |
| `modules/sources/pages/collected-source-data/style.css:562` | `.overview-shell .collected-source .collected-detail button` | `min-block-size` | `40px` | 44px (page control height removed; global control height applies) |
| `modules/sources/pages/import-review/screen.css:15` | `.receipt-context` | `padding-block` | `20px 24px` | 16px 24px |
| `modules/sources/pages/import-review/screen.css:63` | `.receipt-search` | `padding` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:63` | `.receipt-search` | `margin-block` | `0 20px` | 0 16px |
| `modules/sources/pages/import-review/screen.css:126` | `.receipt-error` | `margin-block` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:140` | `.receipt-workspace h2` | `margin-block` | `0 20px` | 0 16px |
| `modules/sources/pages/import-review/screen.css:169` | `.receipt-refresh` | `margin-block-end` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:244` | `.receipt-detail section` | `padding-block-start` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:244` | `.receipt-detail section` | `margin-block-start` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:268` | `.receipt-deferred` | `padding-block-start` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:304` | `.receipt-detail` | `padding` | `20px 16px` | 16px 16px |
| `modules/sources/pages/import-review/screen.css:350` | `.collection-status` | `margin-block` | `0 40px` | 0 32px |
| `modules/sources/pages/import-review/screen.css:378` | `.collection-facts` | `margin` | `20px 0 24px` | 16px 0 24px |
| `modules/sources/pages/import-review/screen.css:378` | `.collection-facts` | `padding-block` | `20px` | 16px |
| `modules/sources/pages/import-review/screen.css:450` | `.collection-failure` | `padding` | `20px` | 16px |
| `modules/sources/pages/input-review/style.css:5` | `.input-review p` | `margin-block` | `12px 20px` | 12px 16px |
| `modules/sources/pages/input-review/style.css:34` | `.input-review button` | `min-block-size` | `48px` | 44px |
| `modules/sources/pages/live-imports/service.css:31` | `.live-imports .live-fields` | `margin-block` | `20px` | 16px |
| `modules/sources/pages/reconciliation-service/reconcile.css:473` | `.rs-profile-grid` | `gap` | `24px 40px` | 24px 32px |
| `modules/sources/pages/reconciliation-service/reconcile.css:539` | `.rs-causes` | `padding-inline-start` | `20px` | 16px |
| `modules/sources/pages/reconciliation-service/reconcile.css:606` | `.rs-service .live-primary` | `padding-inline` | `20px` | 16px |
| `modules/sources/pages/reconciliation-service/reconcile.css:614` | `.rs-service .live-secondary` | `padding-inline` | `20px` | 16px |
| `planning/planning.css:7` | `.planning-app button, .planning-app input, .planning-app select` | `min-block-size` | `36px` | 44px (page control height removed; global control height applies) |
| `planning/planning.css:23` | `.planning-preview button` | `min-block-size` | `28px` | 36px† |
| `planning/planning.css:173` | `.planning-tabs` | `margin-block-end` | `20px` | 16px |
| `planning/planning.css:192` | `.planning-panel, .planning-form, .planning-document` | `padding` | `20px` | 16px |
| `planning/planning.css:200` | `.planning-body` | `gap` | `20px` | 16px |
| `planning/planning.css:350` | `.planning-tree-layout` | `gap` | `20px` | 32px* |
| `planning/planning.css:369` | `.planning-split` | `gap` | `20px` | 16px |
| `planning/planning.css:383` | `.planning-chart` | `padding` | `20px` | 16px |
| `planning/planning.css:424` | `.planning-conversation` | `gap` | `20px` | 16px |
| `planning/planning.css:453` | `.planning-legacy-map` | `margin-block-start` | `20px` | 16px |
| `planning/planning.css:464` | `.planning-directory button` | `padding` | `20px` | 16px |
| `planning/planning.css:660` | `.planning-portal-nav button` | `min-block-size` | `52px` | 44px |
| `planning/planning.css:731` | `.planning-scenario-cards button` | `padding` | `20px` | 16px |
| `planning/planning.css:750` | `.planning-inbox-layout` | `gap` | `20px` | 32px* |
| `planning/planning.css:772` | `.planning-inbox-detail` | `padding-inline-start` | `20px` | 16px |
| `planning/planning.css:804` | `.planning-tree-reset` | `margin-block-start` | `20px` | 16px |
| `service/service.css:32` | `.service-task h1` | `font-size` | `28px` | 24px (page h1 rule removed; global h1 applies) |
| `service/service.css:103` | `.service-button-link` | `padding` | `0 20px` | 0 16px |
| `service/service.css:126` | `.service-summary ul` | `padding-inline-start` | `20px` | 16px |
| `service/service.css:223` | `.service-help` | `margin-top` | `40px` | 32px |
| `service/service.css:281` | `.service-task h1` | `font-size` | `24px` | 20px (page h1 rule removed; global h1 applies) |
| `shared/approval-card/approval-card.css:16` | `.approval-card-facts` | `gap` | `6px 20px` | 4px 16px |
| `shared/approval-card/approval-card.css:39` | `.approval-card-part ul` | `padding-inline-start` | `20px` | 16px |
| `shared/compare/compare.css:24` | `.compare-facts` | `gap` | `4px 20px` | 4px 16px |
| `shared/domain-screen-ui/finance/screen.css:1` | `.fin-screen` | `gap` | `24px` | 32px* |
| `shared/domain-screen-ui/finance/screen.css:52` | `.fin-intro` | `padding-block-end` | `20px` | 16px |
| `shared/domain-screen-ui/finance/screen.css:71` | `.fin-panel` | `padding-block` | `4px 20px` | 4px 16px |
| `shared/domain-screen-ui/finance/screen.css:75` | `.fin-criteria` | `padding-block-end` | `20px` | 16px |
| `shared/domain-screen-ui/finance/screen.css:308` | `.fin-allowlist` | `margin` | `20px 0` | 16px 0 |
| `shared/domain-screen-ui/finance/screen.css:359` | `.fin-unconfirmed` | `margin-block-start` | `20px !important` | 16px !important |
| `shared/domain-screen-ui/finance/screen.css:414` | `.fin-screen` | `gap` | `20px` | 32px* |
| `shared/domain-screen-ui/operations/screen.css:10` | `.planning-main .ops-screen h2` | `margin` | `0 0 20px` | 0 0 16px |
| `shared/domain-screen-ui/operations/screen.css:46` | `.ops-status` | `margin-block-end` | `20px` | 16px |
| `shared/domain-screen-ui/operations/screen.css:76` | `.ops-form` | `gap` | `20px` | 16px |
| `shared/domain-screen-ui/operations/screen.css:133` | `.ops-review` | `padding-block-start` | `20px` | 16px |
| `shared/domain-screen-ui/operations/screen.css:165` | `.ops-table td[colspan]` | `padding` | `28px 16px` | 24px 16px |
| `shared/domain-screen-ui/operations/screen.css:177` | `.ops-stages li` | `padding` | `20px 16px` | 16px 16px |
| `shared/domain-screen-ui/operations/screen.css:199` | `.ops-band, .ops-scope` | `padding` | `20px 24px` | 16px 24px |
| `shared/domain-screen-ui/operations/screen.css:206` | `.ops-scope` | `gap` | `20px` | 16px |
| `shared/domain-screen-ui/operations/screen.css:252` | `.ops-conversation` | `padding` | `32px 20px` | 32px 16px |
| `shared/domain-screen-ui/operations/screen.css:290` | `.ops-panel` | `padding` | `20px 16px` | 16px 16px |
| `shared/domain-screen-ui/operations/screen.css:293` | `.ops-band, .ops-scope` | `padding` | `20px 16px` | 16px 16px |
| `shared/domain-screen-ui/work/screen.css:11` | `.planning-main .work-domain h2` | `margin` | `0 0 20px` | 0 0 16px |
| `shared/domain-screen-ui/work/screen.css:67` | `.work-boundary` | `padding` | `20px 0` | 16px 0 |
| `shared/domain-screen-ui/work/screen.css:67` | `.work-boundary` | `margin-block-end` | `28px` | 24px |
| `shared/domain-screen-ui/work/screen.css:76` | `.work-boundary > dl` | `gap` | `16px 40px` | 16px 32px |
| `shared/domain-screen-ui/work/screen.css:92` | `.work-columns` | `gap` | `28px` | 24px |
| `shared/domain-screen-ui/work/screen.css:103` | `.work-form` | `gap` | `20px` | 16px |
| `shared/domain-screen-ui/work/screen.css:108` | `.work-form-grid` | `gap` | `20px` | 16px |
| `shared/domain-screen-ui/work/screen.css:147` | `.work-empty, .work-conversation, .work-policy-note` | `margin-block` | `20px` | 16px |
| `shared/domain-screen-ui/work/screen.css:180` | `.work-comparison` | `gap` | `28px` | 24px |
| `shared/evidence-link/evidence-link.css:13` | `.evidence-link-facts` | `gap` | `4px 20px` | 4px 16px |
| `shared/job-progress/job-progress.css:11` | `.job-progress-facts, .job-progress-counts` | `gap` | `4px 20px` | 4px 16px |
| `shared/preservation/preservation.css:6` | `.pv-p04` | `margin-block-start` | `40px` | 32px |
| `shared/preservation/preservation.css:60` | `.pv-section` | `margin-block-end` | `40px` | 32px |
| `shared/secret-reference/secret-reference.css:6` | `.secret-reference-facts` | `gap` | `4px 20px` | 4px 16px |
| `shared/state-view/state-view.css:1` | `.state-view` | `padding` | `16px 20px` | 16px 16px |
| `shared/state-view/state-view.css:115` | `.state-view-actions > button, .state-view-actions > a` | `padding` | `0 20px` | 0 16px |
| `shared/styles.css:372` | `.main` | `padding` | `var(--hb-sp-20) var(--ui-gutter) 48px` | 16px var(--ui-gutter) 48px |
| `shared/styles.css:426` | `.design-review` | `margin` | `0 0 var(--hb-sp-20)` | 0 0 16px |
| `shared/styles.css:454` | `.review-heading button` | `min-height` | `32px` | 44px |
| `shared/styles.css:466` | `#design-items ol` | `padding-inline-start` | `var(--hb-sp-20)` | 16px |
| `shared/styles.css:482` | `.panel` | `padding` | `var(--hb-sp-20) var(--hb-sp-24)` | 16px 24px |
| `shared/styles.css:493` | `.sd-list-context:has(+ .list-panel)` | `padding` | `var(--hb-sp-16) var(--hb-sp-20) var(--hb-sp-12)` | 16px 16px 12px |
| `shared/styles.css:503` | `.list-panel > .toolbar` | `padding` | `var(--hb-sp-12) var(--hb-sp-20)` | 12px 16px |
| `shared/styles.css:513` | `.list-panel .bulkbar` | `padding-inline` | `var(--hb-sp-20)` | 16px |
| `shared/styles.css:522` | `.list-panel #results > .notice, .list-panel #results > [role="alert"]` | `padding` | `var(--hb-sp-12) var(--hb-sp-20)` | 12px 16px |
| `shared/styles.css:529` | `.list-panel .cards` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | 16px 16px |
| `shared/styles.css:533` | `.list-panel .pager` | `padding` | `var(--hb-sp-10) var(--hb-sp-20)` | 8px 16px |
| `shared/styles.css:537` | `.list-panel > .scenario` | `padding` | `0 var(--hb-sp-20) var(--hb-sp-12)` | 0 16px 12px |
| `shared/styles.css:555` | `.stat` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | 16px 16px |
| `shared/styles.css:562` | `.stat strong` | `font-size` | `28px` | 24px |
| `shared/styles.css:643` | `.bulkbar button` | `min-height` | `32px` | 36px† |
| `shared/styles.css:700` | `button.row-link` | `min-height` | `28px` | 36px† |
| `shared/styles.css:758` | `.pager select, .pager button` | `min-height` | `32px` | 44px |
| `shared/styles.css:767` | `.state` | `padding` | `48px var(--hb-sp-20)` | 48px 16px |
| `shared/styles.css:892` | `.form-grid` | `gap` | `var(--hb-sp-16) var(--hb-sp-20)` | 16px 16px |
| `shared/styles.css:898` | `.form-actions` | `margin-top` | `var(--hb-sp-20)` | 16px |
| `shared/styles.css:910` | `.step` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | 16px 16px |
| `shared/styles.css:986` | `.file-drop` | `padding` | `var(--hb-sp-20)` | 16px |
| `shared/styles.css:1049` | `dialog header` | `gap` | `var(--hb-sp-20)` | 16px |
| `shared/styles.css:1059` | `.dialog-actions, .actions` | `margin-top` | `var(--hb-sp-20)` | 16px |
| `shared/timeline/timeline.css:30` | `.timeline-facts` | `gap` | `4px 20px` | 4px 16px |
