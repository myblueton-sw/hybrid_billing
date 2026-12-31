---
type: Report
title: Local administrator navigation and layout verification
description: Browser inventory, design review and regression checks for HYB-571.
status: draft
ticket: HYB-571
updated: 2026-12-30
---

# Local administrator navigation and layout verification

Root checked the [design](design.md) against the synthetic administrator workspace on mac_mini. The branch starts at dffda1e3. The local preview retains the existing US flow and interval work from 7cd69c0e and 9c63fb14. No API restart, external posting or real customer data was involved.

## Browser scope

Headed Chromium opened the Korean sidebar destinations by their actual href and exercised four header actions. Full-page captures at 1440 and 390 CSS pixels covered the following navigation contexts. Counts include links to the same page under different profiles. No document-level horizontal overflow was observed. No uncaught page exceptions were recorded on the sidebar sweep. Responsive table headers can be visually hidden in mobile card layouts.

| Context | Entries | Captures |
| --- | ---: | ---: |
| Operations | 26 | 52 |
| MSP | 12 | 24 |
| Single enterprise | 9 | 18 |
| Group | 8 | 16 |
| Personal | 5 | 10 |
| Jobs, administrator guide, contribution and support, account security | 4 | 8 |

The default Connections main region fell from 1193 to 872 pixels on desktop and from 1946 to 1294 on mobile. Registration links open above the list. In monthly billing, the shared inline-flex alignment had reduced the first customer name to zero width. At 390 pixels the first row shrank from 684 to 184 pixels and the customer name now has 340 pixels of width. Long exchange rate and delivery histories still require scrolling. The footer returns focus to main without altering the URL.

## Review and checks

Claude Fable ui-designer requested a settlement disclosure, approved the revised design and the billing alignment correction, and passed the hub, direct evidence, Arabic disclosure and billing renders. It approved the separate help heading correction after reviewing Korean, English and Arabic captures. Computed styles confirmed the RTL disclosure rotation and the absence of a persistent outline on the unfocused summary and GitHub link. The existing extra divider below the billing list remains a minor cosmetic observation.

The branch passed the console production build and 228 tests across app, setup, retained connections and billing runs. Vite reported configuration and chunk size warnings. The [browser regression](../../../apps/console/tools/admin-menu-layout-qa.mjs) passed on the combined local preview in Korean, English and Arabic. It covers disclosure keys and selection retention at 1440, 390 and 320 pixels, direct evidence, browser back, customer names and footer keyboard focus. The [menu reference](../../wiki/menus.md) describes the changed interactions.

This covers entry states and selected interactions. It does not certify other roles, all nested tabs, every data condition, financial workflows, cross-browser rendering or owner screen acceptance.
