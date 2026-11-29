---
title: HYB-443 step 2, M01 filters on an even grid
status: stable
ticket: HYB-443
updated: 2026-11-29
---

# Finding #5

The filter selects had fixed widths of 184, 336, 184, 242 and 288 px, so the second row did not line up with the first.

# Cause of the first failed attempt

The first attempt put the filters on a grid, and every field collapsed to 26 px. To find out why, I ran a probe in the browser that listed the CSS rules matching a collapsed field. It showed that an earlier flex-layout rule, `.m01-filter-fields > .service-field { inline-size: min-content }` (`bulk.css`), sized each field to its min-content width.

The override failed twice for two reasons:

1. The first override used `> *`, which has lower specificity than that rule.
2. The second was placed earlier in the file than that rule, so the later rule of equal specificity won.

# Change

A desktop-only block at the end of `bulk.css`, above 1024 px:

- The filter fields form an auto-fill grid with a minimum column of 220 px.
- Each field's inline size returns to `auto`, so it stretches to its column.
- Selects fill their column.
- The search field spans two columns, and its input grows beside the Search button.
- The administrators-only checkbox aligns to the end of its row.

Below 1024 px the layout is unchanged.

# Verification

- The HYB-444 squeezed-control check caught the second failed attempt at once.
- With the final block, `views-qa --screens M01` passes 146/0 and `users-qa` 164/0.
- The EN capture at 1440 px shows two aligned filter rows.
- The owner has not yet accepted the screen.
