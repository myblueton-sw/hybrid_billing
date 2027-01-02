---
type: Report
title: Account creation from the sign-in landing
description: Entry, access boundary, language, responsive and browser checks for HYB-576.
status: draft
ticket: HYB-576
updated: 2027-01-02
---

# Account creation from the sign-in landing

[HYB-576](https://linear.app/myblueton/issue/HYB-576) on mac_mini, based on 632fb101. See the [design](design.md) and [operator steps](../../wiki/menus.md#create-account).

- Independent design review required strict purpose handling. Unknown or unbound purposes previously fell through to password setup. The new malformed-response test reproduced the problem. The corrected client rejects them. Independent change review caught lost portal context on cancellation and retry. The bounded follow-up passed after preserving the portal destination.
- Claude CLI ui-designer inspected the Korean private and demo baselines. The first API invocation lacked credit. The signed-in CLI then produced the design and passed a comparison of five desktop and mobile images. Root subsequently strengthened the neutral file control border and hint spacing. No owner or native-language acceptance is claimed.
- Root built with Vite and ran type checking and the console test suite. 2,499 passed and five were skipped. A duplicate CSS token role caught by the suite was replaced with the input border token. All six combinations of Korean, English and Arabic at 1280 and 360 CSS pixels in Chromium had zero horizontal overflow on sign-in, create and malformed-link feedback. The form had no card border or radius. File selection had visible keyboard focus.
- A disposable seed-none API exercised account creation from the landing, rejection of a bootstrap link as an invitation, portal back and retry, activation file selection, password creation, sign-in, 21 services and Azure with no approved account. Reusing the consumed file failed. No external account, production tenant or cloud credentials were used. A server-issued sample invitation verified the bound member login, password setup and return to portal sign-in. The preview checked recovery navigation and a sample administrator login.
- The two local preview launchers redirect the bare root to the Korean service entry. The repository's explicit service URL remains /?service=api&lang=ko. No production routing change or deployment.
