---
type: Design
title: HYB-483 demo sign-in with per-start passwords
description: Lets the owner sign in and confirm step-up on a local demo start with one click, using random passwords the API makes at each sample start with demo grants, without storing any password in code, documents or files.
status: draft
ticket: HYB-483
updated: 2026-12-07
tags: [HYB-483, demo, sign-in, step-up]
sources:
  - resource: ../../../apps/api/server/demosignin.go
  - resource: ../../../apps/api/server/seed.go
  - resource: ../../../apps/console/src/service/demo-signin.ts
  - resource: ../../../apps/console/src/service/Service.tsx
  - resource: ../../../apps/console/src/service/Reauthenticate.tsx
  - resource: ../HYB-481/demo-walkthrough.md
---

# HYB-483 demo sign-in

**Owner request (2026-12-07).** On the demo, signing in and step-up should not need typing IDs and passwords each time. The owner chose fixed demo passwords with a button that fills them.

# 1. When it is on

Only when the seed is `sample` and demo grants are on (`demoSignIn`, `demosignin.go`). `New` already refuses demo grants on any other seed, and `hb-api` turns them on exactly for a sample start. The API listens on loopback addresses only. Every other start answers the read with 404 `unsupported_command`, the same as an unknown path, and keeps the set-password links for all four logins.

# 2. Server

- **Passwords.** The `demo-passwords` seed step makes a random 18-byte password (base64url, 24 characters) for `admin`, `admin2` and `admin3` and sets it with `passwords.Put`. A new start makes new passwords. They are kept in memory only, never logged and never written to `activation.txt`.
- **Links.** On a demo start the activation file holds only the member's set link. The member still has no demo right.
- **Read.** `GET /api/v1/auth/demo` answers `{"workspace", "accounts":[{"login","password"}]}` with `Cache-Control: no-store`. It needs the console client header, like `GET /api/v1/auth/csrf`, and no session, because it is used before sign-in.

# 3. Console

- **Sign-in.** When the read answers, the sign-in page shows "Demo accounts" with one button per login. A button fills workspace, login and password and signs in.
- **Step-up.** The password prompt shows "Use demo password" when the signed-in login is a demo login of the same workspace. It fills the password and confirms.
- **Other starts.** The read fails closed: any error or malformed answer shows nothing (`parseDemoSignIn`).

# 4. Risk and limits

- Anyone who can reach the loopback API of a demo start can sign in as the demo administrators. This is accepted for a local synthetic demo: the data is synthetic and the rights are the step 8 demo grants. Do not run a demo start on a shared or exposed host.
- The step-up prompt still asks; the button removes the typing, not the check.

# 5. Review

- **Change review (2026-12-07).** The independent security, tenant and public-contract review of `157b4eaa`, plus the seed step-count fix, passed with conditions. Nothing blocks the change.
  - **C1:** the owner accepts that every default sample start serves the demo passwords to local processes over loopback. The owner chose this approach on 2026-12-07. Putting it behind an explicit demo flag is a residual for a later ticket.
  - **C2 (fixed):** the screen-binding register and the L01 field map list the read and both actions.
  - **Residuals:** the step-up prompt reads the demo answer each time it opens (a 404 on other starts); no rendered test covers the step-up fill.
