---
title: HYB-447 step 1, M03 grants table density
status: stable
ticket: HYB-447
updated: 2026-11-29
---

# Findings handled

These come from the ui-designer review of the 20 M03 captures taken on 2026-11-29.

- **#2:** for an active grant, the Effective cell repeated the "Until …" date already in Validity. Above a 960 px container the duplicate line now uses the existing `acc-folded` class, so it is hidden while the Validity column is visible. At narrower widths it still shows once.
- **#3:** the column widths are now holder 13, access 14, scope 11, source 9, parent 10, validity 16, effective 12 and action 15 (the total stays 100). The reviewer proposed source 7 and parent 9. `m03-permissions-qa` caught "delegation" and "delegate" breaking at those widths, so they were raised.

# Not changed

- **#1:** the four M03 tabs fit on one line at 390 px (KO capture), with no orphan.
- **#8:** breaking the login after "@" instead of before it. The typographic convention was not confirmed, so the break stays as it is.

# Verification

- `tsc` is clean, and the console suite passes 1628/0.
- `m03-permissions-qa` 116/0, `m03-requests-qa` 90/0, `m03-revocations-qa` 81/0, `m03-revoke-panel-qa` 59/0, `m03-catalog-qa` 32/0, `m03-person-picker-qa` 66/0 and `views-qa --screens M03` 146/0.
- The EN capture at 1440 px shows Effective reduced to its state.

Still open: #4 to #7, #9 and #10, the spec mismatches and the pattern questions.
