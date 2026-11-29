---
title: HYB-449, m04-consumer-qa expects the UTC expiry
status: stable
ticket: HYB-449
updated: 2026-11-29
---

# Cause

The ticket recorded the failing wait as line 253 (`lang` and `data-wide`). A probe run showed that the scenario actually stops earlier, at the wait for the authoritative credential expiry (around line 195).

The check formatted the expected expiry in the browser's time zone, with no zone label. Since HYB-445 step 1 (PR 619), the shared `when()` formatter shows times in UTC with a " UTC" suffix. So in any non-UTC browser zone, the expected text could not appear. The screen was correct; the check was stale.

# Change

`tools/m04-consumer-qa.mjs` formats the expected expiry with `timeZone: "UTC"` and appends " UTC".

# Verification

The check ran with `TZ=Asia/Seoul` against main, with the HYB-384 M04 setup and fonts served, on separate ports. It exits 0 with all five scenarios passing:
- create;
- declaration editing;
- authoritative expiry;
- one-time reveal;
- detail and revocation.
