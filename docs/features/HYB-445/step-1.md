---
title: HYB-445 step 1, M02 times in UTC and the RTL method name
status: stable
ticket: HYB-445
updated: 2026-11-29
---

# Findings

These come from the ui-designer review of the 30 M02 captures taken on 2026-11-29.

1. **must:** the loaded time, the list reference times and the confirmation deadline were shown in the browser time zone, without a zone label.
2. **must:** in Arabic, the Method cell "LDAP مباشر عبر TLS" displayed left-to-right. The `<bdi>` around the name took its direction from the first strong character, the Latin "L".

# Change

- `when()` in `authentication/live-model.ts` now formats in UTC and appends " UTC", as `serverStamp` does for M01. M03, M04, M05 and the service-account screens share this helper, so their times are in UTC too.
- The method cell renders the name without `<bdi>`, so it follows the cell's direction.
- The unit test pins the UTC hour and the suffix in EN and KO.

# Verification

The checks ran with the browser time zone set to Asia/Seoul:

- `tsc` is clean, and the console suite passes 1625/0.
- `authentication-qa` 56/0, `m02-lists-qa` 206/0 and `m02-detail-qa` 100/0.
- `m03-permissions-qa` 116/0, `m03-requests-qa` 90/0, `m03-revocations-qa` 81/0 and `m04-lists-qa` 109/0.
- `authentication-loss-qa`, `my-security-history-qa` and `my-security-scope-qa` pass.
- `views-qa` passes 2234/0 on all screens.
- `service-accounts-qa` shows the same 21 failures on main, so they are not caused by this change. They are filed separately as HYB-446.
- The AR captures show the UTC times and the method name reading right-to-left.

The remaining review findings, #3 to #12, and the spec mismatches stay open on HYB-445.
