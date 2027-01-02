---
type: Report
title: Local account signup verification
description: HYB-577 access checks and browser rehearsal on a disposable private installation.
status: draft
ticket: HYB-577
updated: 2027-01-02
---

# Local account signup verification

[HYB-577](https://linear.app/myblueton/issue/HYB-577) on mac_mini, base 22c7a049. See [design](design.md) and [local trial](../../wiki/install-and-build.md#local-account-signup).

Independent design review identified unsafe replay of authority and stale password records across restarts. The revised design uses the existing process lifetime and exclusive new data directory. The independent implementation review required refusal of a separate inbound listener and reuse of the multilingual password guidance. Both changes passed bounded re-review. Claude CLI ui-designer specified the two-field layout and required neutral invalid controls, square summary and messages below inputs. The corrected mobile error render passed re-review.

- Focused Go tests for LocalSignup, SignIn, routes, hold coverage, activation and bootstrap passed. The CLI test for inbound listener exclusion failed before the guard and passed afterward. Two simultaneous submissions produced one successful administrator. Existing directories, mode changes, holds, missing CSRF, remote requests, invalid input and expired enrollment were refused.
- Type checking and Vite build passed. Console tests passed 2,500 with five skips.
- Chromium on a throwaway API checked the landing and exactly two inputs without file selection. Email and password created an account and started an authenticated session. Connection selection showed 21 services. Azure correctly lacked an approved source. A second browser session signed in with the account. A separate sample invitation verified the bound login and return to portal sign-in.
- English, Korean and Arabic signup and invalid submissions at 360 and 1280 CSS pixels had zero horizontal overflow. Owner acceptance remains separate.

No owner account was created, no live provider was contacted and no production deployment or durable account storage was tested. The trial is limited to a trusted local host.
