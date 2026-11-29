---
title: HYB-448 step 6, M04 awaiting-collection rhythm
status: stable
ticket: HYB-448
updated: 2026-11-29
---

# Finding #5

The "Credentials awaiting collection" heading, its lead and its list were separate children of a `.live-sections` grid with a 40 px gap. That separated the lead from its own heading and summary by 60 to 70 px.

The section now carries `svc-pending`, which sets a 12 px gap and removes the margins of the heading and the lead. The 40 px gap between sections stays.

The issuance picker's internal spacing and the hint below it are left as they are: they come from the shared `Picker`, which the declaration form also uses.

# Verification

- `tsc` is clean.
- With the HYB-384 setup and fonts served: `service-accounts-qa` 128/0 and `views-qa --screens M04` 146/0.
