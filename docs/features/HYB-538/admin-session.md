---
type: Design
title: Restore demo administrator portfolio reads after a second sign-in
description: Handle an obsolete browser session on portfolio reads while preserving server authorization.
status: draft
ticket: HYB-538
---
# Administrator session recovery

[HYB-538](https://linear.app/myblueton/issue/HYB-538) at 83293d8c, mac_mini. The owner requested that a local administrator can open the dashboard without manually refreshing. With two login forms open, sign in as the same demo administrator in each. In the older tab, switching the MSP month to January and back to February produced the scope alert twice. The original historical request was not captured.

The browser replaces its cookie at sign-in (apps/api/server/signin.go:284). The old tab retains its earlier CSRF header. The API checks that header before permissions (apps/api/server/self.go:59-75). The console treated every 403 as a scope refusal (apps/console/src/app/Portfolio.tsx:121,361). Only the owner console listens for a session change (apps/console/src/service/Service.tsx:596).

Root owns the console change and focused tests. An independent security reviewer checks the design and change. Restrict recovery to the demo portfolio GET. On 403 with csrf_refused, use the existing no-store session endpoint to check the current cookie. Adopt a different, valid token only for the same demo administrator, login, role, workspace and compatible profile and login kind. Exclude the unified owner console and explicit private sessions. A missing login kind cannot establish a direct demo login (apps/api/server/ownerconsole.go:49-107). Before installing the candidate, require HTTP 200 on the same protected portfolio GET with its token, no redirects and the original cancellation signal. This checks direct demo status and authorization on the server (apps/api/server/demo_portfolio_http.go:186-209). Discard that response and let the newly keyed component read its own data. On a failed probe, identity mismatch or 401, retire the old session locally and require sign-in. Never log out another tab. Preserve actual permission refusals. Never replay a mutation, transfer pending approvals or retain the old portfolio snapshot. Ignore obsolete or aborted results. Replace the session in ServiceRoot through service context, cancel pending step-up and use the existing session key to remount the portfolio with the URL intact. Limit recovery to one replacement until an authorized read succeeds. No server changes, client-selected tenant, new storage, grants or billing changes.

Validate the response and identity guards with focused console tests. In the browser repeat the two-tab scenario, verify the selected month and cost without reloading, and check an account change cannot silently switch the old tab. The alternate demo tenant is per session, so a new session shows its own server-selected tenant.

## Review and verification

On 2026-12-29, mac_mini, macOS arm64, the independent security design review initially failed on private logins with missing login kind. The guarded GET above resolved the blocker. Bounded design re-review and read-only implementation review passed. The check covers session handling only. No layout or copy changed.

- Before the fix, two same-admin logins against the local sample API returned 200, then 403 with csrf_refused using the prior header, then 200 using the current header for the same February query.
- PASS on the working tree based on 83293d8c, Node 26.7.0, from apps/console, using `node_modules/.bin/tsx --test src/app/portfolio-session.test.ts src/service/api.test.ts src/service/reauth-model.test.ts` (28 passed) and `npm run typecheck`.
- PASS in the in-app browser with the Go 1.25.7 sample service. The original two-tab flow returned January USD 596,299.00 and February USD 647,636.00 without a page reload. Changing to a different administrator or signing out caused the earlier tab to request sign-in on the next read. A four-provider filter survived same-account recovery in January. The browser session lost the original tab before the return to February. Opening its February link restored the four filters, USD 121,633.88 and 524 customers.
- No real accounts, invoice mutations or month closing. Other browsers and platforms remain unverified.
