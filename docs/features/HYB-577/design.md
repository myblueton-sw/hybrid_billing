---
type: Design
title: Local first account with email and password
description: Replace the user-facing file picker with a basic signup in a new isolated installation.
status: draft
ticket: HYB-577
updated: 2027-01-02
---

# Local account creation

The owner rejected file selection on the login landing. Root owns the service entry components, tests, server auth, CLI and wiki. Independent review covers tenant, auth, contract and wording. The local test target is a fresh private installation replacing the preview listener without deleting its old data. An existing site must never become claimable by strangers. This change assumes one initial administrator per installation, consistent with apps/api/server/seed.go:96–109 and signin.go:522–575. Additional accounts retain administrator invitations. No public SaaS tenant creation or cloud credentials.

- Add explicitly opted-in local signup for seed none with exactly one loopback origin, no paired AWS account, no external readers, no sample grants and no remote listener. Refuse first enrollment in an existing nonempty data directory. A fresh directory has no existing accounts or approvals. Use a new path for the local preview. Do not issue an activation file in this mode. Default installations keep direct link behavior.
- Use the existing origin, host, CSRF, rate and hash-work guards. Advertise availability via a non-secret response header on the unauthenticated session check. A new POST /api/v1/auth/signup accepts only email and password. Normalize and validate email, use it as both login and contact. Delegate to the existing password registry and first administrator boundary. Refuse a hold, expired bootstrap, duplicate or concurrent claim under the existing domain lock. Never trust a requested role or workspace. Never return a token to authorize registration.
- SignIn/create-account links to a single email and new password form with password reveal, inline validation, retry and return to login. Keep the first account flow free of file, token, cloud and contact fields. Login after creation should open connection selection. Existing invite-only installations must explain how to join without suggesting unrestricted access. Retain links for invited users and recovery. Preserve portal and owner routes.
- Use the existing full-width service frame with neutral controls, square geometry and keyboard focus. Consulted the [GOV.UK password input](https://design-system.service.gov.uk/components/password-input/) for a single new password input with reveal and the [account pattern](https://design-system.service.gov.uk/patterns/create-accounts/) for minimum input. Keep Hybrid Billing visual tokens and EN, KO and RTL AR.
- Test clean start, duplicate race, restart refusal, unsafe state, nonlocal refusal, disabled modes, CSRF, holds and invalid input. Verify the browser journey on a disposable site, signed-out landing and three languages, mobile and desktop. Do not register the owner's account.

## Revision after independent review

The server's existing identities and password changes are in memory. A standalone password record cannot safely restore all suspensions, role changes, grant expirations, revocations or password rotation. Preserve the existing lifetime and avoid a second identity store. Document that signup accounts last for the running local installation. This is for a trusted local trial only. Repeated sign-in within the running instance must work. No public signup on existing instances. Durable multi-user registration is outside this local change.

Reserve a brand new data path with an exclusive directory create and private local-mode marker before any startup work. Refuse any pre-existing path in this mode. Refuse other modes on the marked path before touching links or journals. Never write an activation file in signup mode. Reuse the guarded server-side administrator activation under lock, never accept a bootstrap token from the signup caller. Retain normal direct activation outside this mode. The operating system user launching this trial must trust local processes until enrollment. Refuse non-loopback remote addresses, origins and unexpected flags. Expiration and shutdown cannot reopen enrollment on that directory. Existing owner data directories remain untouched.
