---
title: HYB-417 M03 authority decision detail shows its read time
status: stable
ticket: HYB-417
updated: 2026-11-29
---

# Problem

The as-of trace of 2026-11-29 found that the M03 authority approve or reject detail (`result-authority/Detail.tsx`) showed no time for its read. The inspection read already returns that time (`Inspection.at`). The history and proposal views of the same area show it as "Observed (UTC)".

# Change

The detail's facts now end with "Observed (UTC)", showing the inspection's read time. When the time is absent, it shows "Not available". The wording matches the history view in English, Korean and Arabic. Decision behaviour is unchanged.

# Verification

- `tsc` clean. Console tests: 1,548 total, 1,543 pass, 0 fail.
- New render test (`detail-render.test.tsx`), in EN, KO and AR, checks both cases:
  - the fact shows the read time;
  - with no time, it shows "Not available".
- No rendered browser check exists for this view, because it needs a synthetic authority fixture.
