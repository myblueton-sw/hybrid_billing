---
title: HYB-448 step 1, M04 empty lists state their own sentence
status: stable
ticket: HYB-448
updated: 2026-11-29
---

# Finding #1

This comes from the ui-designer review of the 20 M04 captures, taken on 2026-11-29 with real fonts and the M04 catalog fixture.

The empty Service accounts and Credentials lists said "No matches on this page." even when no filter was applied. List-pattern item 6 separates the two cases: with no data, the list's own sentence; with no match, "No matches for these filters."

# Change

- `emptyLine()` in `query-model.ts` chooses the sentence:
  - "incomplete" while more source records remain;
  - the shared `lc.noMatch` when filters are applied;
  - otherwise the list's own sentence, falling back to the old copy.
- `filtersApplied()`, also in `query-model.ts`, uses the same rule as the applied-filter chips: a field counts when it holds a value other than empty or "all".
- New copy:
  - **noAccounts:** "No service accounts are recorded yet." / "아직 기록된 서비스 계정이 없습니다." / "لا توجد حسابات خدمة مسجّلة بعد."
  - **noCredentials:** "No credentials are recorded yet." / "아직 기록된 자격 증명이 없습니다." / "لا توجد بيانات اعتماد مسجّلة بعد."
- The pickers keep their wording, because they do not pass a sentence of their own.

# Verification

- `tsc` is clean, and the console suite passes 1630/0. New test: `empty-line.test.ts`.
- The rendered checks ran with the HYB-384 setup and with fonts served (0 refusals):
  - `service-accounts-qa` 128/0, `m04-lists-qa` 109/0 and `views-qa --screens M04` 146/0;
  - the `m04-completion-qa` groups navigation, declaration and remaining pass, and so does `m04-errors-qa`.
- `m04-consumer-qa` fails at its third scenario on main as well, so it is not caused by this change. It is filed as HYB-449.
- The KO capture at 1440 px shows "아직 기록된 서비스 계정이 없습니다."

# Limitation

The new sentences are routine copy. They are AI drafts awaiting native review.
