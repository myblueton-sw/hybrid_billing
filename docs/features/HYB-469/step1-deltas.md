---
type: ImplementationPlan
title: HYB-469 step 1 changes of 4 px or more
description: Lists every console CSS declaration at f540dced whose value changes by 4 px or more under the HYB-469 step 1 mapping, for ui-designer review. The step 1 PR regenerates the list from its final codemod.
status: draft
ticket: HYB-469
updated: 2026-12-03
tags: [HYB-469, design-system, console]
sources:
  - resource: plan.md
---

# Step 1 changes of 4 px or more

## How the list was made

- **Scope.** A Node scan over the 81 CSS files under `apps/console/src` at `f540dced`, with comments removed. Paths are relative to `apps/console/src`, and line numbers are those of the rule's opening brace.
- **Spacing rule.**
  - Literal px and rem values (rem counted as 16 px) and `var(--hb-sp-N)` values map to the nearest step on the scale 4/8/12/16/24/32/48, with ties going to the smaller step.
  - A page-level 20 or 28 px vertical gap or margin on a screen, shell, page or view root maps to the section gap. Those rows are marked `*`: 32 at ≥1024 px, otherwise 24.
- **Font rule.** Sizes map as in plan section 3.5.
- **Control rule.** Control heights of 24 to 56 px map to 44, or to 36 for values of 36 px and below. On coarse pointers 36 becomes 44 (plan section 3.3).
- **What is listed.** Only declarations whose value changes by 4 px or more, 20 → 16 included.
- **Excluded.** Checkboxes and radio buttons are not controls in the height rule. They keep a visual size of 20–24 px, and their 44 px hit area comes from the label or the table cell. Four rows (`bulk.css:43`, `infrastructure-cost/screen.css:58` ×2, `styles.css:1240`) were removed from the list on that basis.
- **Exceptions and decisions from the design review (2026-12-03).**
  - `.review-heading button` targets 44 px, because review controls are never compact.
  - The close-button reservation (`access.css:443`) and the declaration-row alignment (`infrastructure-cost/screen.css:314`) are re-derived values, not scale steps.
  - `.entry-form-layout` gets a deliberate 48 px.
- **Not detected.** The fixed-rhythm roles in plan section 3.3 (label to field 4, heading to content 12) are not detected automatically. The step 1 PR applies them by selector and adds any resulting change of 4 px or more to this list.

| File:line | Selector | Property | Current | Target |
| --- | --- | --- | --- | --- |
| `app/entry.css:27` | `.entry-main h1` | `font-size` | `28px` | `24px` |
| `app/entry.css:106` | `.entry-designed .entry-intro > h1` | `padding-top` | `72px` | `48px` |
| `app/entry.css:120` | `.entry-designed .entry-access` | `padding-bottom` | `64px` | `48px` |
| `app/entry.css:127` | `.entry-designed .entry-installation, .entry-designed .entry-intro-help` | `padding` | `72px 40px 48px` | `48px 32px 48px` |
| `app/entry.css:137` | `.entry-installation > div` | `margin-bottom` | `var(--hb-sp-20)` | `16px` |
| `app/entry.css:186` | `.entry-recovery` | `margin-top` | `var(--hb-sp-20)` | `16px` |
| `app/entry.css:190` | `.entry-login-fields form` | `gap` | `var(--hb-sp-20)` | `16px` |
| `app/entry.css:222` | `.entry-form-layout` | `gap` | `64px` | `48px` (deliberate entry-page column gap, not section rhythm) |
| `app/entry.css:229` | `.entry-card form` | `gap` | `var(--hb-sp-20)` | `16px` |
| `app/entry.css:347` | `.entry-selection` | `padding-top` | `var(--hb-sp-20)` | `16px` |
| `app/entry.css:420` | `.entry-designed .entry-access` | `padding` | `0 var(--ui-gutter) 40px` | `0 var(--ui-gutter) 32px` |
| `app/header.css:82` | `.header-options [role="option"]` | `gap` | `var(--hb-sp-20)` | `16px` |
| `app/remaining-shell.css:37` | `.ops-notice-search` | `margin-block` | `20px` | `16px` |
| `app/service-shell.css:66` | `.service-shell .service-navigation details > a` | `padding-inline-start` | `28px` | `24px` |
| `app/service-shell.css:82` | `.service-shell .planning-main h1` | `font-size` | `28px` | `24px` |
| `app/service-shell.css:139` | `.service-shell .planning-main` | `padding` | `20px 16px` | `16px 16px` |
| `modules/administration/pages/licenses/live.css:4` | `.p07-state` | `padding` | `16px 20px` | `16px 16px` |
| `modules/administration/pages/licenses/live.css:19` | `.p07-errors` | `padding` | `16px 20px` | `16px 16px` |
| `modules/administration/pages/recovery/live.css:576` | `.p03-live .p03-rows-foot` | `margin-block` | `16px 28px` | `16px 24px` |
| `modules/administration/pages/release-evidence/live.css:800` | `.p05-live .live-primary, .p05-live .live-secondary` | `padding-inline` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:1` | `.planning-main .b08-screen` | `gap` | `20px` | `32px*` |
| `modules/calculation/pages/billing-runs/screen.css:154` | `.b08-summary > dl` | `padding-block` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:348` | `.b08-seller > p:last-child` | `margin-block-start` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:355` | `.b08-detail .b08-boundary` | `margin-block-end` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:362` | `.b08-error` | `padding` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:381` | `.b08-desktop-detail` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:419` | `.b08-mobile-list > article` | `padding-block` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:428` | `.b08-mobile-list > article > .b08-detail` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:478` | `.b08-baseline-strip` | `padding-block` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:542` | `.b08-flow` | `gap` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:542` | `.b08-flow` | `padding-inline-start` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:542` | `.b08-flow` | `padding-block` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:560` | `.b08-authorities` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:611` | `.b08-run-grid > .b08-empty-state` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:642` | `.b08-check-groups > section` | `padding-block-end` | `20px` | `16px` |
| `modules/calculation/pages/billing-runs/screen.css:651` | `.b08-mobile-list > article > .b08-detail` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:155` | `.b10-unconnected, .b10-empty` | `padding-block` | `28px` | `24px` |
| `modules/calculation/pages/claim-history/screen.css:160` | `.b10-error` | `padding` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:226` | `.b10-result > header` | `margin-block-end` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:240` | `.b10-result > section, .b10-result > .b10-evidence` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:271` | `.b10-currency-basis > dl` | `gap` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:287` | `.b10-blockers` | `margin-block` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:301` | `.b10-result > .b10-readonly` | `padding-block-start` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:309` | `.b10-pager` | `margin-block` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:384` | `.b10-mobile-detail` | `padding-block` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:402` | `.b10-mobile-detail` | `padding-block` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:484` | `.b10-result h4` | `margin-block-start` | `20px` | `16px` |
| `modules/calculation/pages/claim-history/screen.css:494` | `.b10-values` | `gap` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:155` | `.b11-unconnected, .b11-empty` | `padding-block` | `28px` | `24px` |
| `modules/history/pages/credits-cases/screen.css:160` | `.b11-error` | `padding` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:226` | `.b11-result > header` | `margin-block-end` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:240` | `.b11-result > section, .b11-result > .b11-evidence` | `padding-block-start` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:271` | `.b11-currency-basis > dl` | `gap` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:287` | `.b11-blockers` | `margin-block` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:301` | `.b11-result > .b11-readonly` | `padding-block-start` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:309` | `.b11-pager` | `margin-block` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:384` | `.b11-mobile-detail` | `padding-block` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:402` | `.b11-mobile-detail` | `padding-block` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:484` | `.planning-main .b11-screen .b11-result h4` | `margin-block-start` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:494` | `.b11-values` | `gap` | `20px` | `16px` |
| `modules/history/pages/credits-cases/screen.css:544` | `.b11-money-values` | `margin-block` | `16px 20px` | `16px 16px` |
| `modules/identity/pages/access/access.css:39` | `.remaining-security .access-bullets` | `padding-inline-start` | `20px` | `16px` |
| `modules/identity/pages/access/access.css:443` | `.live-panel[data-closable] > .live-step > h2:first-child` | `padding-inline-end` | `112px` | whitelisted: close-button reservation, re-derived at implementation as the widest localized close button + 16 px |
| `modules/identity/pages/authentication/trust.css:1` | `.remaining-security .m02-live` | `gap` | `40px` | `32px` |
| `modules/identity/pages/my-security/history.css:143` | `[data-security-screen="M05"] .mysec-hist-table tbody tr` | `min-block-size` | `56px` | `44px (control)` |
| `modules/identity/pages/my-security/session-query.css:6` | `.mysec-result-rows` | `padding-inline-start` | `20px` | `16px` |
| `modules/identity/pages/users/bulk.css:320` | `[data-security-screen="M01"] .m01-people, [data-security-screen="M01"]` | `padding-inline-start` | `20px` | `16px` |
| `modules/identity/pages/users/live.css:59` | `.remaining-security .live-primary, .remaining-security .live-secondary` | `padding` | `0 20px` | `0 16px` |
| `modules/identity/pages/users/live.css:92` | `.remaining-security .live-table tbody tr` | `min-block-size` | `56px` | `44px (control)` |
| `modules/identity/pages/users/live.css:325` | `.remaining-security .live-sections` | `gap` | `40px` | `32px` |
| `modules/identity/pages/users/live.css:343` | `.remaining-security .live-proposal` | `padding-block` | `20px` | `16px` |
| `modules/identity/screen-ui/security.css:79` | `.security-connection` | `padding-block` | `0 20px` | `0 16px` |
| `modules/identity/screen-ui/security.css:102` | `.security-section-heading` | `margin-block-end` | `20px` | `16px` |
| `modules/identity/screen-ui/security.css:119` | `.security-fields` | `gap` | `20px 24px` | `16px 24px` |
| `modules/issuance/pages/approval-inbox/documents/documents.css:1` | `.b09-documents, .b09-doc-attempts` | `padding-block` | `1.25rem` | `16px` |
| `modules/issuance/pages/approval-inbox/documents/documents.css:5` | `.b09-doc-history-grid` | `margin-block` | `1.25rem` | `16px` |
| `modules/issuance/pages/approval-inbox/documents/documents.css:22` | `.b09-doc-detail, .b09-doc-review, .b09-doc-form` | `padding-block` | `1.25rem` | `16px` |
| `modules/issuance/pages/approval-inbox/drafts/screen.css:1` | `.b09-draft-detail` | `padding` | `1.25rem` | `16px` |
| `modules/issuance/pages/approval-inbox/final-request/screen.css:1` | `.b09-final-request,.b09-final-attempts` | `margin-block-start` | `40px` | `32px` |
| `modules/issuance/pages/approval-inbox/final-request/screen.css:12` | `.b09-final-summary ul` | `padding-inline-start` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/final-request/screen.css:16` | `.b09-final-actions button` | `min-block-size` | `40px` | `44px (control)` |
| `modules/issuance/pages/approval-inbox/screen.css:155` | `.b09-unconnected, .b09-empty` | `padding-block` | `28px` | `24px` |
| `modules/issuance/pages/approval-inbox/screen.css:160` | `.b09-error` | `padding` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:226` | `.b09-result > header` | `margin-block-end` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:240` | `.b09-result > section, .b09-result > .b09-evidence` | `padding-block-start` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:271` | `.b09-currency-basis > dl` | `gap` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:287` | `.b09-blockers` | `margin-block` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:301` | `.b09-result > .b09-readonly` | `padding-block-start` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:309` | `.b09-pager` | `margin-block` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:399` | `.b09-mobile-detail` | `padding-block` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:463` | `.b09-screen .b09-decision-result` | `padding` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:481` | `.b09-screen .b09-decision-actions` | `margin-block` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:524` | `.b09-screen .b09-recorded-heading` | `margin-block-start` | `28px` | `24px` |
| `modules/issuance/pages/approval-inbox/screen.css:536` | `.b09-screen .b09-confirm-summary` | `margin-block-start` | `20px` | `16px` |
| `modules/issuance/pages/approval-inbox/screen.css:552` | `.b09-screen .b09-result > .b09-decision` | `padding-block-end` | `20px` | `16px` |
| `modules/onboarding/onboarding.css:1` | `.setup-wizard` | `gap` | `var(--hb-sp-20)` | `16px` |
| `modules/onboarding/onboarding.css:21` | `.setup-steps-nav button` | `min-height` | `52px` | `44px (control)` |
| `modules/onboarding/onboarding.css:122` | `.setup-plan` | `margin-top` | `var(--hb-sp-20)` | `16px` |
| `modules/onboarding/onboarding.css:127` | `.setup-subsection` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | `16px 16px` |
| `modules/onboarding/pages/retained-connections/screen.css:58` | `.retained-connection-context` | `padding-block-end` | `20px` | `16px` |
| `modules/onboarding/pages/retained-connections/screen.css:221` | `.retained-connection-detail` | `gap` | `20px` | `16px` |
| `modules/onboarding/pages/retained-connections/screen.css:375` | `.retained-connection-detail > dl` | `gap` | `20px 32px` | `16px 32px` |
| `modules/operations/pages/core-index-close/closing.css:58` | `.closing-counts` | `margin-block` | `20px` | `16px` |
| `modules/operations/pages/overview/commercial.css:43` | `.overview-shell .service-related summary` | `min-block-size` | `32px` | `36px (control)` |
| `modules/operations/pages/overview/commercial.css:99` | `.overview-dashboard.unified-overview` | `gap` | `20px` | `16px` |
| `modules/operations/pages/overview/commercial.css:104` | `.overview-dashboard.unified-overview :is(button, input, select)` | `min-block-size` | `40px` | `44px (control)` |
| `modules/operations/pages/overview/commercial.css:136` | `.unified-overview .unified-picker summary` | `min-block-size` | `40px` | `44px (control)` |
| `modules/operations/pages/overview/commercial.css:178` | `.unified-overview .overview-amounts > div` | `padding-inline` | `20px` | `16px` |
| `modules/operations/pages/overview/commercial.css:207` | `.unified-overview .unified-money bdi` | `font-size` | `28px` | `24px` |
| `modules/operations/pages/overview/commercial.css:242` | `.overview-workboard, .unified-overview .unified-panel` | `padding` | `20px 0 0` | `16px 0 0` |
| `modules/operations/pages/overview/commercial.css:368` | `.overview-chart-frame` | `margin-block-start` | `20px` | `16px` |
| `modules/operations/pages/overview/commercial.css:462` | `.overview-example-config summary` | `min-block-size` | `40px` | `44px (control)` |
| `modules/operations/pages/overview/focus.css:23` | `.focus-amounts` | `padding-block` | `20px` | `16px` |
| `modules/operations/pages/overview/focus.css:23` | `.focus-amounts` | `gap` | `20px` | `16px` |
| `modules/operations/pages/overview/focus.css:30` | `.focus-amounts > div` | `padding-inline-end` | `20px` | `16px` |
| `modules/operations/pages/overview/focus.css:42` | `.focus-money` | `font-size` | `28px` | `24px` |
| `modules/operations/pages/overview/focus.css:63` | `.focus-chart` | `margin-block` | `28px 20px` | `24px 16px` |
| `modules/operations/pages/overview/focus.css:272` | `.overview-dashboard.unified-overview .focus-providers .focus-table but` | `min-block-size` | `32px` | `36px (control)` |
| `modules/operations/pages/overview/overview.css:62` | `.unified-summary` | `padding-block` | `20px` | `16px` |
| `modules/operations/pages/overview/overview.css:102` | `.unified-panel` | `padding` | `20px` | `16px` |
| `modules/operations/pages/overview/overview.css:239` | `.unified-exceptions ul` | `padding-inline-start` | `20px` | `16px` |
| `modules/organizations/pages/contracts/setup/parts.css:52` | `.o03-events` | `padding-inline-start` | `20px` | `16px` |
| `modules/pricing/pages/allocation-policies/screen.css:1` | `.allocation-screen` | `gap` | `20px` | `32px*` |
| `modules/pricing/pages/allocation-policies/screen.css:37` | `.allocation-screen :is(button, input, select)` | `min-block-size` | `40px` | `44px (control)` |
| `modules/pricing/pages/allocation-policies/screen.css:79` | `.allocation-screen .allocation-text-button` | `min-block-size` | `32px` | `36px (control)` |
| `modules/pricing/pages/allocation-policies/screen.css:138` | `.allocation-evidence summary` | `min-block-size` | `32px` | `36px (control)` |
| `modules/pricing/pages/allocation-policies/screen.css:166` | `.allocation-error-summary` | `padding` | `16px 20px` | `16px 16px` |
| `modules/pricing/pages/allocation-policies/screen.css:170` | `.allocation-error-summary ul` | `padding-inline-start` | `20px` | `16px` |
| `modules/pricing/pages/allocation-policies/screen.css:223` | `.allocation-policy-fields summary` | `min-block-size` | `32px` | `36px (control)` |
| `modules/pricing/pages/allocation-policies/screen.css:236` | `.allocation-target-toolbar` | `gap` | `8px 20px` | `8px 16px` |
| `modules/pricing/pages/allocation-policies/screen.css:307` | `.allocation-table summary` | `min-block-size` | `32px` | `36px (control)` |
| `modules/pricing/pages/allocation-policies/screen.css:352` | `.allocation-input-totals` | `gap` | `12px 20px` | `12px 16px` |
| `modules/pricing/pages/allocation-policies/screen.css:392` | `.allocation-conservation` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/allocation-policies/screen.css:392` | `.allocation-conservation` | `padding-block` | `20px` | `16px` |
| `modules/pricing/pages/allocation-policies/screen.css:413` | `.allocation-result-actions` | `gap` | `12px 20px` | `12px 16px` |
| `modules/pricing/pages/allocation-policies/screen.css:427` | `.allocation-policy-summary` | `padding` | `20px 0` | `16px 0` |
| `modules/pricing/pages/allocation-policies/screen.css:450` | `.allocation-screen` | `gap` | `20px` | `32px*` |
| `modules/pricing/pages/allocation-policies/screen.css:482` | `.allocation-policy-fields` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/allocation-policies/screen.css:588` | `.allocation-conservation` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/commitment-benefits/screen.css:169` | `.b06-screen .b06-counts` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/commitment-benefits/screen.css:169` | `.b06-screen .b06-counts` | `padding-block-end` | `20px` | `16px` |
| `modules/pricing/pages/commitment-benefits/screen.css:350` | `.b06-screen .b06-identity` | `margin-block` | `20px` | `16px` |
| `modules/pricing/pages/commitment-benefits/screen.css:371` | `.b06-screen .b06-reconciliation` | `padding-block` | `20px` | `16px` |
| `modules/pricing/pages/commitment-benefits/screen.css:606` | `.b06-screen .b06-charge-records article` | `padding-block` | `20px 12px` | `16px 12px` |
| `modules/pricing/pages/fx-rounding/screen.css:12` | `.planning-main .b05-screen h2` | `margin` | `0 0 20px` | `0 0 16px` |
| `modules/pricing/pages/fx-rounding/screen.css:201` | `.b05-screen .b05-workspace` | `gap` | `28px` | `32px*` |
| `modules/pricing/pages/fx-rounding/screen.css:211` | `.b05-screen .b05-fields` | `gap` | `16px 20px` | `16px 16px` |
| `modules/pricing/pages/fx-rounding/screen.css:498` | `.b05-screen .b05-comparison-table` | `margin-block-end` | `28px` | `24px` |
| `modules/pricing/pages/infrastructure-cost/screen.css:32` | `.infrastructure-cost :is(button, input, select)` | `min-block-size` | `40px` | `44px (control)` |
| `modules/pricing/pages/infrastructure-cost/screen.css:68` | `.infra-toolbar` | `gap` | `16px 20px` | `16px 16px` |
| `modules/pricing/pages/infrastructure-cost/screen.css:87` | `.infra-source-notice, .infra-feedback` | `padding` | `20px` | `16px` |
| `modules/pricing/pages/infrastructure-cost/screen.css:95` | `.infra-source-facts` | `gap` | `16px 40px` | `16px 32px` |
| `modules/pricing/pages/infrastructure-cost/screen.css:314` | `.infra-table .infra-declare-row td` | `padding-inline-start` | `60px` | whitelisted: alignment under the checkbox column, re-derived as cell padding 12 + checkbox 24 + gap 12 + cell padding 12 = 60 px |
| `modules/pricing/pages/infrastructure-cost/screen.css:411` | `.infrastructure-cost` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:1` | `.planning-main .b07-screen` | `gap` | `20px` | `32px*` |
| `modules/pricing/pages/marketplace/screen.css:174` | `.b07-summary > dl` | `padding-block` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:374` | `.b07-seller > p:last-child` | `margin-block-start` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:381` | `.b07-detail .b07-boundary` | `margin-block-end` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:388` | `.b07-error` | `padding` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:410` | `.b07-desktop-detail` | `padding-block-start` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:460` | `.b07-mobile-list > article` | `padding-block` | `20px` | `16px` |
| `modules/pricing/pages/marketplace/screen.css:469` | `.b07-mobile-list > article > .b07-detail` | `padding-block-start` | `20px` | `16px` |
| `modules/pricing/pages/sales-pricing/screen.css:8` | `.planning-main .sales-pricing h2` | `margin` | `0 0 20px` | `0 0 16px` |
| `modules/pricing/pages/sales-pricing/screen.css:89` | `.pricing-identity` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/sales-pricing/screen.css:89` | `.pricing-identity` | `padding-block` | `20px` | `16px` |
| `modules/pricing/pages/sales-pricing/screen.css:111` | `.pricing-source-note` | `gap` | `20px` | `16px` |
| `modules/pricing/pages/sales-pricing/screen.css:146` | `.pricing-fields` | `gap` | `18px 20px` | `16px 16px` |
| `modules/pricing/pages/sales-pricing/screen.css:198` | `.pricing-draft` | `padding-block-start` | `20px` | `16px` |
| `modules/pricing/pages/sales-pricing/screen.css:264` | `.pricing-validation` | `margin-block` | `20px` | `16px` |
| `modules/sources/pages/collected-source-data/style.css:23` | `.collected-source :is(button, input, select)` | `min-block-size` | `40px` | `44px (control)` |
| `modules/sources/pages/collected-source-data/style.css:27` | `.collected-toolbar` | `gap` | `12px 20px` | `12px 16px` |
| `modules/sources/pages/collected-source-data/style.css:52` | `.collected-provenance summary, .collected-reference summary, .collecte` | `min-block-size` | `40px` | `44px (control)` |
| `modules/sources/pages/collected-source-data/style.css:67` | `.collected-scope` | `padding-block` | `20px` | `16px` |
| `modules/sources/pages/collected-source-data/style.css:80` | `.collected-totals` | `gap` | `16px 40px` | `16px 32px` |
| `modules/sources/pages/collected-source-data/style.css:235` | `.collected-source` | `gap` | `20px` | `16px` |
| `modules/sources/pages/collected-source-data/style.css:239` | `.overview-shell .collected-source` | `gap` | `20px` | `16px` |
| `modules/sources/pages/collected-source-data/style.css:555` | `.collected-unsupplied ul` | `padding-inline-start` | `20px` | `16px` |
| `modules/sources/pages/collected-source-data/style.css:562` | `.overview-shell .collected-source .collected-detail button` | `min-block-size` | `40px` | `44px (control)` |
| `modules/sources/pages/import-review/screen.css:15` | `.receipt-context` | `padding-block` | `20px 24px` | `16px 24px` |
| `modules/sources/pages/import-review/screen.css:63` | `.receipt-search` | `padding` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:63` | `.receipt-search` | `margin-block` | `0 20px` | `0 16px` |
| `modules/sources/pages/import-review/screen.css:126` | `.receipt-error` | `margin-block` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:140` | `.receipt-workspace h2` | `margin-block` | `0 20px` | `0 16px` |
| `modules/sources/pages/import-review/screen.css:169` | `.receipt-refresh` | `margin-block-end` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:244` | `.receipt-detail section` | `padding-block-start` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:244` | `.receipt-detail section` | `margin-block-start` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:268` | `.receipt-deferred` | `padding-block-start` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:304` | `.receipt-detail` | `padding` | `20px 16px` | `16px 16px` |
| `modules/sources/pages/import-review/screen.css:350` | `.collection-status` | `margin-block` | `0 40px` | `0 32px` |
| `modules/sources/pages/import-review/screen.css:378` | `.collection-facts` | `margin` | `20px 0 24px` | `16px 0 24px` |
| `modules/sources/pages/import-review/screen.css:378` | `.collection-facts` | `padding-block` | `20px` | `16px` |
| `modules/sources/pages/import-review/screen.css:450` | `.collection-failure` | `padding` | `20px` | `16px` |
| `modules/sources/pages/input-review/style.css:5` | `.input-review p` | `margin-block` | `12px 20px` | `12px 16px` |
| `modules/sources/pages/input-review/style.css:34` | `.input-review button` | `min-block-size` | `48px` | `44px (control)` |
| `modules/sources/pages/live-imports/service.css:31` | `.live-imports .live-fields` | `margin-block` | `20px` | `16px` |
| `modules/sources/pages/reconciliation-service/reconcile.css:473` | `.rs-profile-grid` | `gap` | `24px 40px` | `24px 32px` |
| `modules/sources/pages/reconciliation-service/reconcile.css:539` | `.rs-causes` | `padding-inline-start` | `20px` | `16px` |
| `modules/sources/pages/reconciliation-service/reconcile.css:606` | `.rs-service .live-primary` | `padding-inline` | `20px` | `16px` |
| `modules/sources/pages/reconciliation-service/reconcile.css:614` | `.rs-service .live-secondary` | `padding-inline` | `20px` | `16px` |
| `planning/planning.css:23` | `.planning-preview button` | `min-block-size` | `28px` | `36px (control)` |
| `planning/planning.css:173` | `.planning-tabs` | `margin-block-end` | `20px` | `16px` |
| `planning/planning.css:194` | `.planning-panel, .planning-form, .planning-document` | `padding` | `20px` | `16px` |
| `planning/planning.css:200` | `.planning-body` | `gap` | `20px` | `16px` |
| `planning/planning.css:350` | `.planning-tree-layout` | `gap` | `20px` | `32px*` |
| `planning/planning.css:369` | `.planning-split` | `gap` | `20px` | `16px` |
| `planning/planning.css:383` | `.planning-chart` | `padding` | `20px` | `16px` |
| `planning/planning.css:424` | `.planning-conversation` | `gap` | `20px` | `16px` |
| `planning/planning.css:453` | `.planning-legacy-map` | `margin-block-start` | `20px` | `16px` |
| `planning/planning.css:464` | `.planning-directory button` | `padding` | `20px` | `16px` |
| `planning/planning.css:660` | `.planning-portal-nav button` | `min-block-size` | `52px` | `44px (control)` |
| `planning/planning.css:731` | `.planning-scenario-cards button` | `padding` | `20px` | `16px` |
| `planning/planning.css:750` | `.planning-inbox-layout` | `gap` | `20px` | `32px*` |
| `planning/planning.css:772` | `.planning-inbox-detail` | `padding-inline-start` | `20px` | `16px` |
| `planning/planning.css:804` | `.planning-tree-reset` | `margin-block-start` | `20px` | `16px` |
| `service/service.css:32` | `.service-task h1` | `font-size` | `28px` | `24px` |
| `service/service.css:103` | `.service-button-link` | `padding` | `0 20px` | `0 16px` |
| `service/service.css:126` | `.service-summary ul` | `padding-inline-start` | `20px` | `16px` |
| `service/service.css:223` | `.service-help` | `margin-top` | `40px` | `32px` |
| `shared/approval-card/approval-card.css:16` | `.approval-card-facts` | `gap` | `6px 20px` | `4px 16px` |
| `shared/approval-card/approval-card.css:39` | `.approval-card-part ul` | `padding-inline-start` | `20px` | `16px` |
| `shared/compare/compare.css:24` | `.compare-facts` | `gap` | `4px 20px` | `4px 16px` |
| `shared/domain-screen-ui/finance/screen.css:52` | `.fin-intro` | `padding-block-end` | `20px` | `16px` |
| `shared/domain-screen-ui/finance/screen.css:71` | `.fin-panel` | `padding-block` | `4px 20px` | `4px 16px` |
| `shared/domain-screen-ui/finance/screen.css:75` | `.fin-criteria` | `padding-block-end` | `20px` | `16px` |
| `shared/domain-screen-ui/finance/screen.css:308` | `.fin-allowlist` | `margin` | `20px 0` | `16px 0` |
| `shared/domain-screen-ui/finance/screen.css:359` | `.fin-unconfirmed` | `margin-block-start` | `20px !important` | `16px !important` |
| `shared/domain-screen-ui/finance/screen.css:414` | `.fin-screen` | `gap` | `20px` | `32px*` |
| `shared/domain-screen-ui/operations/screen.css:10` | `.planning-main .ops-screen h2` | `margin` | `0 0 20px` | `0 0 16px` |
| `shared/domain-screen-ui/operations/screen.css:46` | `.ops-status` | `margin-block-end` | `20px` | `16px` |
| `shared/domain-screen-ui/operations/screen.css:76` | `.ops-form` | `gap` | `20px` | `16px` |
| `shared/domain-screen-ui/operations/screen.css:133` | `.ops-review` | `padding-block-start` | `20px` | `16px` |
| `shared/domain-screen-ui/operations/screen.css:165` | `.ops-table td[colspan]` | `padding` | `28px 16px` | `24px 16px` |
| `shared/domain-screen-ui/operations/screen.css:177` | `.ops-stages li` | `padding` | `20px 16px` | `16px 16px` |
| `shared/domain-screen-ui/operations/screen.css:200` | `.ops-band, .ops-scope` | `padding` | `20px 24px` | `16px 24px` |
| `shared/domain-screen-ui/operations/screen.css:206` | `.ops-scope` | `gap` | `20px` | `16px` |
| `shared/domain-screen-ui/operations/screen.css:252` | `.ops-conversation` | `padding` | `32px 20px` | `32px 16px` |
| `shared/domain-screen-ui/operations/screen.css:290` | `.ops-panel` | `padding` | `20px 16px` | `16px 16px` |
| `shared/domain-screen-ui/operations/screen.css:294` | `.ops-band, .ops-scope` | `padding` | `20px 16px` | `16px 16px` |
| `shared/domain-screen-ui/work/screen.css:11` | `.planning-main .work-domain h2` | `margin` | `0 0 20px` | `0 0 16px` |
| `shared/domain-screen-ui/work/screen.css:67` | `.work-boundary` | `padding` | `20px 0` | `16px 0` |
| `shared/domain-screen-ui/work/screen.css:67` | `.work-boundary` | `margin-block-end` | `28px` | `24px` |
| `shared/domain-screen-ui/work/screen.css:76` | `.work-boundary > dl` | `gap` | `16px 40px` | `16px 32px` |
| `shared/domain-screen-ui/work/screen.css:92` | `.work-columns` | `gap` | `28px` | `24px` |
| `shared/domain-screen-ui/work/screen.css:103` | `.work-form` | `gap` | `20px` | `16px` |
| `shared/domain-screen-ui/work/screen.css:108` | `.work-form-grid` | `gap` | `20px` | `16px` |
| `shared/domain-screen-ui/work/screen.css:149` | `.work-empty, .work-conversation, .work-policy-note` | `margin-block` | `20px` | `16px` |
| `shared/domain-screen-ui/work/screen.css:180` | `.work-comparison` | `gap` | `28px` | `24px` |
| `shared/evidence-link/evidence-link.css:13` | `.evidence-link-facts` | `gap` | `4px 20px` | `4px 16px` |
| `shared/job-progress/job-progress.css:12` | `.job-progress-facts, .job-progress-counts` | `gap` | `4px 20px` | `4px 16px` |
| `shared/preservation/preservation.css:6` | `.pv-p04` | `margin-block-start` | `40px` | `32px` |
| `shared/preservation/preservation.css:60` | `.pv-section` | `margin-block-end` | `40px` | `32px` |
| `shared/secret-reference/secret-reference.css:6` | `.secret-reference-facts` | `gap` | `4px 20px` | `4px 16px` |
| `shared/state-view/state-view.css:1` | `.state-view` | `padding` | `16px 20px` | `16px 16px` |
| `shared/state-view/state-view.css:116` | `.state-view-actions > button, .state-view-actions > a` | `padding` | `0 20px` | `0 16px` |
| `shared/styles.css:372` | `.main` | `padding` | `var(--hb-sp-20) var(--ui-gutter) 48px` | `16px var(--ui-gutter) 48px` |
| `shared/styles.css:426` | `.design-review` | `margin` | `0 0 var(--hb-sp-20)` | `0 0 16px` |
| `shared/styles.css:454` | `.review-heading button` | `min-height` | `32px` | `44px (control; review controls are never compact)` |
| `shared/styles.css:466` | `#design-items ol` | `padding-inline-start` | `var(--hb-sp-20)` | `16px` |
| `shared/styles.css:482` | `.panel` | `padding` | `var(--hb-sp-20) var(--hb-sp-24)` | `16px 24px` |
| `shared/styles.css:493` | `.sd-list-context:has(+ .list-panel)` | `padding` | `var(--hb-sp-16) var(--hb-sp-20) var(--hb-sp-12)` | `16px 16px 12px` |
| `shared/styles.css:503` | `.list-panel > .toolbar` | `padding` | `var(--hb-sp-12) var(--hb-sp-20)` | `12px 16px` |
| `shared/styles.css:513` | `.list-panel .bulkbar` | `padding-inline` | `var(--hb-sp-20)` | `16px` |
| `shared/styles.css:523` | `.list-panel #results > .notice, .list-panel #results > [role="alert"]` | `padding` | `var(--hb-sp-12) var(--hb-sp-20)` | `12px 16px` |
| `shared/styles.css:529` | `.list-panel .cards` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | `16px 16px` |
| `shared/styles.css:533` | `.list-panel .pager` | `padding` | `var(--hb-sp-10) var(--hb-sp-20)` | `8px 16px` |
| `shared/styles.css:537` | `.list-panel > .scenario` | `padding` | `0 var(--hb-sp-20) var(--hb-sp-12)` | `0 16px 12px` |
| `shared/styles.css:555` | `.stat` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | `16px 16px` |
| `shared/styles.css:562` | `.stat strong` | `font-size` | `28px` | `24px` |
| `shared/styles.css:643` | `.bulkbar button` | `min-height` | `32px` | `36px (control)` |
| `shared/styles.css:700` | `button.row-link` | `min-height` | `28px` | `36px (control)` |
| `shared/styles.css:759` | `.pager select, .pager button` | `min-height` | `32px` | `36px (control)` |
| `shared/styles.css:767` | `.state` | `padding` | `48px var(--hb-sp-20)` | `48px 16px` |
| `shared/styles.css:892` | `.form-grid` | `gap` | `var(--hb-sp-16) var(--hb-sp-20)` | `16px 16px` |
| `shared/styles.css:898` | `.form-actions` | `margin-top` | `var(--hb-sp-20)` | `16px` |
| `shared/styles.css:910` | `.step` | `padding` | `var(--hb-sp-16) var(--hb-sp-20)` | `16px 16px` |
| `shared/styles.css:986` | `.file-drop` | `padding` | `var(--hb-sp-20)` | `16px` |
| `shared/styles.css:1049` | `dialog header` | `gap` | `var(--hb-sp-20)` | `16px` |
| `shared/styles.css:1060` | `.dialog-actions, .actions` | `margin-top` | `var(--hb-sp-20)` | `16px` |
| `shared/timeline/timeline.css:30` | `.timeline-facts` | `gap` | `4px 20px` | `4px 16px` |
