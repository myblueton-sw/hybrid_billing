---
title: HYB-445 step 2, M02 alignment and provider columns
status: stable
ticket: HYB-445
updated: 2026-11-29
---

# Findings handled

- **#5:** the Trust changes heading and the Propose button were aligned by their bottom edges. The toolbar now centres them.
- **#6:** the provider table split its width into three equal columns, so Notes wrapped. At desktop width the Method and Status columns now take 24% and 26%, which leaves half the width for Notes.
- **#4: no change.** The space under the Rules column is there because the trust column beside it is longer. The ledger line already spans the full section below both columns.

# Verification

- `tsc` is clean.
- `authentication-qa` 56/0, `m02-lists-qa` 206/0, `m02-detail-qa` 100/0 and `views-qa --screens M02` 218/0.
- The EN capture at 1440 px shows the provider notes in two lines.

Still open: #3, #7 to #12 and the spec mismatches.
