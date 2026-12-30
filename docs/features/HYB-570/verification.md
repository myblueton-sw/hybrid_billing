---
type: Report
title: Connection period layout verification
description: Browser measurements of the registration list and verification scope.
status: draft
ticket: HYB-570
updated: 2026-12-30
---

# Connection period layout verification

Root implemented the [design](design.md) on dffda1e3. The Mac verification console retained its existing 7cd69c0e build inputs plus the three S01 list files. The API, local data and pending USD work stayed in place. The branch based on main also built successfully. The [menu reference](../../wiki/menus.md) explains the interval and paging.

Before the change, the Korean 1660 px browser showed a 475 px row and a zero-width end time. The same record now measures 65 px with two 217 px time fields. The table responds to available cell width, including when the detail panel opens. It retains UTC, seconds, supplied fractions, start inclusion and end exclusion. The open-registration explanation is shared above the table.

Headed Chromium exercised the local sample in Korean, English and Arabic at 320, 390, 768, 1100, 1440, 1660 and 1880 px. All 21 combinations passed the interval width, line height, page overflow, single-page controls, selection and Escape checks. At 320 px each value used two lines. Prefix filtering returned conn-1. The local data had one result, so live multi-page navigation was not exercised. TypeScript, Vite and 17 retained connection tests passed. The browser regression helper now checks timestamp geometry and single-page controls.

Claude ui-designer reviewed the proposal and inspected the Korean desktop, English intermediate and Arabic mobile renders. No blocking findings remained. Owner acceptance is separate.
