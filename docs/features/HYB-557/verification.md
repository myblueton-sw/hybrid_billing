---
type: VerificationRecord
title: Customer invoice search verification
description: Localized selection and visual regression evidence for C01 and C02.
status: draft
ticket: HYB-557
updated: 2026-12-30
---

# Customer invoice search verification

Root on mac_mini, 2026-12-30 KST, branch fix/HYB-557-invoice-usability on bf56aab7. The [design](design.md) covers local filtering of the authorized selection in the shared component. No menu, API or money contract changed.

- PASS for the search test with Node and tsx, including literal special characters, Arabic-Indic and Persian digits, case and whitespace. PASS for TypeScript and npm run build in apps/console. The build reports a bundle size warning. A custom output directory failed the existing provenance hook and the standard build passed.
- PASS for a temporary Vite component fixture with a synthetic portal response, 12 invoices and one replacement. Playwright with Chromium headless shell build 1243 exercised C02 at 1440 by 900 and 390 by 900 in Korean, English and Arabic. No page overflow. The search border was neutral and selected rows had no inline accent strip.
- In each combination a missing number returned zero rows and retained the selected detail. Clearing restored focus. A month query including Arabic-Indic digits in Arabic matched the superseded invoice. Keyboard selection opened it, focused the article and closed the mobile picker.
- Claude Fable 5.2 as ui-designer inspected six baseline and eight revised renders and returned PASS on the layout and terminology. Follow-up polish removed duplicate count and cancel controls and spaced the focus outline. All six automated combinations passed again.

The same six combinations passed on C01, with 11 current invoices visible and the superseded invoice excluded. The temporary fixture intercepted the portal read and does not verify a live customer session. No authenticated acceptance record was created. Owner acceptance, assistive technology and native practitioner review remain unverified.
