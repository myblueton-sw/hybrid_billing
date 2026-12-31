---
type: Report
title: Connection journey verification
description: Results of design, terminology, component and synthetic browser checks on the redesigned administration screens.
status: draft
ticket: HYB-574
updated: 2026-12-31
---

# Connection journey verification

[HYB-574](https://linear.app/myblueton/issue/HYB-574/redesign-connections-and-service-setup-around-one-entry-and-actionable) · feat/HYB-574-connections from 0bebc9e7 · mac_mini · 2026-12-31. This record covers the [design](design.md) and accompanying console changes. [Provider journey re-review](provider-review.md) found blocking gaps in real setup and monitoring. No FIX or deployment.

## Review

Claude CLI ui-designer (claude-fable-5-2) inspected the owner’s S01 image and earlier S02 desktop and mobile captures. The initial design review required explicit dimensions and a single navigation pattern. The bounded review passed the resolution in the design. The reviewer passed six changed renders and checked three subsequent renders and the bounded source for resume, draft retention and invoice controls. The second set included the mobile catalog with the bulk action after the picker, the single-frame choice layout and the Arabic focus inset. The final picker cap, heading alignment and target measurements were checked by root. The mobile rows are about 72 px tall, allowing the name and status separate lines.

The independent technical-writing reviewer checked the [glossary](../../ui/terminology/product-glossary.md), source and seven KO/EN/AR captures. Root applied the registered-source and Arabic demo terminology corrections. Rendered wording review passed before the final demo heading refinement. Regional references include [Microsoft Korea](https://learn.microsoft.com/ko-kr/power-apps/maker/canvas-apps/add-manage-connections), [Microsoft English](https://learn.microsoft.com/en-us/power-apps/maker/canvas-apps/add-manage-connections) and [Microsoft Arabic](https://support.microsoft.com/ar-sa/excel/how-data-journeys-through-excel) on 2026-12-31. Native practitioner review remains open.

## Results

- PASS on macOS 26.2, Node 25.8.1. Console `npm test` ran 2,500 tests, with 2,495 passing and five skipped integration cases. These include [resume, masked access and delivery tests](../../../apps/console/src/modules/onboarding/setup/connection-render.test.tsx). The final CSS pass also passed 22 style and contrast checks. `npm run typecheck` and the Vite production build to a separate output directory passed. Existing Vite config loader and large chunk warnings remain.
- PASS for the [local synthetic runner](../../../apps/console/tools/admin-menu-layout-qa.mjs) in Chrome for Testing 153.0.8010.12. The same-revision sample API, demo loader and isolated preview ran on loopback. Korean, English and Arabic at 1440, 390 and 320 px covered the list, keyboard focus, draft resume, add choices, AWS start, demo field expansion, settlement selection across navigation, registration, back and overflow. Each locale also checked support, security, diagnostics, automatic collection, invoice tools and history. The existing B08 test selects the exercise route explicitly because the default opens the MSP ledger. No owner acceptance was recorded.
- PASS for a separate Korean mobile run on the matching sample. Opening and closing invoice settings and selecting a demo service worked without submitting changes. At 390 px the main region measured 856 px for the list and 2,034 px for the catalog. The earlier full-page capture and main-region dimensions measure different elements.
- UNVERIFIED for recurring Odoo operations. The pre-existing local demo returned HTTP 400 on the optional recurring probe. The isolated sample refused it with 403. [The API](../../../apps/api/server/demo_recurring.go) requires a configured Mirae ledger and eligible session. The independent invoice settings control remained available. No external posting, live accounts, customer data, assistive technology or cross-platform checks.

The [menu reference](../../wiki/menus.md) and [setup guide](../../wiki/install-and-build.md) describe the changed destinations. Retention applies to the mounted settlement editor within S01, not to leaving the screen, switching identities or dismissing invoice dialogs.
