---
title: HYB-445 step 4, M02 trust terminology
status: stable
ticket: HYB-445
updated: 2026-11-29
---

# Finding #9

A read-only technical-writing review was run under `.agents/rules/product-terminology.md` on 2026-11-29. It was a role-based AI review, not a native-speaker certification.

- **"Trust version (epoch)" passes.** Glossary decision C16 keeps "(epoch)" in this label on purpose. However, three English state sentences still said "old epoch", "new epoch" and "same epoch". C16 limits "epoch" to the version label and the technical details, and KO and AR already said 신뢰 버전 / إصدار الثقة. The English now says "trust version".
- **"Rules tightened by the restored/default comparison" fails.** It is implementation jargon used as the only label, and "restored" is wrong. In `apps/api/server/trustledger.go`, `stricter()` runs only when an older-generation ledger file is ignored. Otherwise the server sends an empty list (`policy.go`).
  - The label is now "Stricter rules kept from the older ledger file" / "이전 원장 파일에서 더 엄격해 유지된 규칙" / "قواعد أشد أُبقيت من ملف الدفتر الأقدم".
  - The row shows only when `older_record_ignored` is true, or when the list is missing, in which case it shows "unknown".
  - A glossary row was added.

# Not changed

- **#8:** list pattern item 2 puts Apply and Reset below the filter grid at natural width, and collapses the panel only below 600 px.
- **#10:** the bold active tab shifts the tab widths by 2–3 px. The tab bar is shared by every screen, so this belongs in a separate shared change.
- **#11:** Test and Keys have no next task to point to. The Providers tab is adjacent.
- **#12:** the full-width Reload button at 390 px matches the other M-screens.

# Verification

- `tsc` is clean, and the console suite passes 1628/0. The new test checks that the row is hidden when no file was ignored.
- `authentication-qa` 56/0, `m02-lists-qa` 206/0, `m02-detail-qa` 100/0 and `views-qa --screens M02` 218/0.

# Limitations

- The sample seed never ignores an older file, so the new label was not inspected in rendered context.
- Native-language questions remain open: KO 유지된 versus 적용된, and AR الدفتر versus سجل for "ledger".
