---
title: HYB-444, views-qa detects squeezed form controls and labels
status: stable
ticket: HYB-444
updated: 2026-11-29
---

# Problem

During HYB-443 #5, a CSS change put the M01 filters on a grid. Every filter field then collapsed to its min-content width: the labels broke one letter per line, and the selects were about 26 px wide. Even so, `views-qa --screens M01` passed 130/0 and `users-qa` passed 164/0. No detector looked for a control or label squeezed below a readable width.

# Change

`inspectView` in `apps/console/tools/view-measure.mjs` now also returns `squeezed`. It flags two cases:

- a select, textarea or text-like input (text, search, email, password, number, date, or no type) narrower than 48 px;
- a label, heading, paragraph, table header, legend or `dt` that holds at least 8 characters, is narrower than 2.5 times its font size, and is taller than 3 times its font size.

It skips elements inside an ancestor clipped to at most 2 × 2 px with hidden overflow. This is the pattern for screen-reader-only content, such as table headers hidden at narrow widths.

`views-qa` checks every view for squeezed controls and labels, and takes a capture when any are found. Its planted-probe check now also plants a 26 px select and a 12 px label, and requires that both are found.

# Calibration

The thresholds were chosen by running the detector on all screens:

- **Controls under 80 px:** caught the page-size selects (66–73 px). These are legitimately narrow with short numeric options, so the threshold is 48 px.
- **Headers of narrow-width card tables:** these are hidden with the clip pattern but keep their layout width, so they were flagged. The clipped-ancestor rule removes them.

# Verification

- **All screens:** `views-qa` passes 2234/0 on main code, including the new planted probes.
- **Planted collapse:** the broken HYB-443 #5 grid was applied on purpose. `views-qa --screens M01` then fails all three tabs at 1440 px, naming the 26 px search input, label and selects. The code was restored afterwards.
