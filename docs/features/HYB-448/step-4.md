---
title: HYB-448 step 4, M04 account limit under the heading
status: stable
ticket: HYB-448
updated: 2026-11-29
---

# Finding #2

"Recorded accounts / account limit" sat between the filter panel and the summary line. That broke the list-pattern anatomy, which puts the summary line directly below the filter panel.

# Change

- The same `Facts` item now renders under the Service accounts heading row, once the list read is ready. It reads `read.result.value.admission`.
- It is wrapped in `.svc-admission`, set at 14 px, and pulled 28 px up so that it sits 12 px under the heading row instead of a full 40 px section gap.
- The list body now starts with the summary line.
- `m04-state-matrix`, which reads the ratio from `.live-facts dd`, still finds it.

# Verification

- `tsc` is clean, and the console suite passes 1625 passing tests out of 1630, with 0 failures.
- The rendered checks ran with the HYB-384 setup and fonts served: `m04-state-matrix` passes, `service-accounts-qa` 128/0, `m04-lists-qa` 109/0 and `views-qa --screens M04` 146/0.
- The AR capture at 1440 px shows the limit under the heading and the summary directly below the filters.

Still open: #5, #6 and #7 to #10, plus the pattern questions A, B and C.
