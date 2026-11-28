---
title: HYB-418 O03 document settings show their read time
status: stable
ticket: HYB-418
updated: 2026-11-29
---

# Problem

The as-of trace of 2026-11-29 found that the O03 Documents settings view and its confirmation history (`contracts/setup/Documents.tsx`) showed only the selected State-on date. The other setup parts already show "Read at":
- Rules;
- Statements;
- Changes;
- Channels;
- Payment terms.

Both reads behind Documents already return the time (`context.at` and `page.at`). These settings feed billing and document issuance.

# Change

- The scope section shows "Read at" from the context read.
- The confirmation history shows "Read at" from its own read, ahead of its total and shown counts.
- Both use the same `stamp` format as the other setup parts.
- The copy is added in English, Korean and Arabic, with the same words as `rules-copy.ts`.

# Verification

- `tsc` clean. Console tests: 1,548 total, 1,543 pass, 0 fail.
- `views-qa` for O03 in EN 1440, KO 1440 and AR 320: 170 passed, 0 failed.
- The O03 outcome explorer: 63 passed, 0 failed.
- The sample user cannot open the issuance setup reads, because it lacks the inspection right. The new line was therefore not rendered with data in this environment.
