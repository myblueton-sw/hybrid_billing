---
title: HYB-448 step 2, M04 picker frame and the awaiting-collection empty state
status: stable
ticket: HYB-448
updated: 2026-11-29
---

# Finding #4

The account picker for credential issuance, and the other M04 pickers that share `Picker` in `query-ui.tsx`, used the browser's default grooved fieldset border with a plain legend.

- M04 fieldsets now have a 1 px `var(--border-row)` border, 16 px padding and no margin, with `min-inline-size: 0`.
- The legend is 16/600.

The reviewer also raised these points; they are not changed in this step:
- The legend repeats the select's label. Both are kept, because the legend names the group (search, summary and select), while the label names the control for assistive technology.
- The hint below the fieldset and the space under Search are part of #5, which is still open.

# Finding #1, continued

The "Credentials awaiting collection" list still said "No matches on this page." when empty. It now says "No credentials are awaiting collection." / "수령을 기다리는 자격 증명이 없습니다." / "لا توجد بيانات اعتماد بانتظار الاستلام." It has no filters.

# Verification

- `tsc` is clean, and the console suite passes 1625 passing tests out of 1630, with 0 failures.
- The rendered checks ran with the HYB-384 setup and fonts served:
  - `service-accounts-qa` 128/0, `m04-lists-qa` 109/0 and `views-qa --screens M04` 146/0;
  - `m04-form-qa` and the `m04-completion-qa` navigation group pass.
- The AR capture at 1440 px shows the neutral frame and the 600-weight legend.
