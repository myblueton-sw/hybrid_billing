---
title: HYB-440, O03 contracts screen refinement, first pass
status: stable
ticket: HYB-440
updated: 2026-11-29
---

# Review

The ui-designer role reviewed rendered captures of the O03 list and detail. It looked at EN, KO and AR at 1440 px, and at EN and KO at 390 px, all from the sample server. It reported 12 findings and some spec mismatches.

# Fixed in this pass

| # | Severity | Finding | Fix |
| --- | --- | --- | --- |
| 1 | must | The Revision header broke mid-word in the detail terms table | Its column is wider |
| 2 | must | The revision number had no label on mobile cards | The cell now carries a data-label |
| 3 | should | The title's focus ring showed on programmatic focus and spilled past the column | No ring when focus is not keyboard-visible; the ring is inset when it is |
| 4 | should | List columns were unbalanced, so Period took 3–4 lines | Columns rebalanced; each date in Period no longer breaks |
| 5 | should | List headers did not share one baseline | Headers align to the bottom |
| 6 | should | Status tags wrapped inside their boxes at desktop width | Tags wrap only below 1024 px |
| 8 | should | Two dividers stacked between the state pair and the sections | The sections drop their top border right after the pair |

# Open

The remaining findings (#7, #9, #10, #11, #12) and the spec mismatches are filed as HYB-441.

# Verification

- `tsc` is clean.
- The console suite passes: 1625 tests, 0 failed.
- `views-qa --screens O03`: 226 passed, 0 failed.
- `opened-states-qa`: 254 passed, 0 failed.
- New captures confirm findings 1, 4 and 6 in EN and AR.
- The owner's screen acceptance is still to come.
