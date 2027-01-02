---
type: Design
title: Account creation on the service landing
description: First administrator and invited user entry on the signed-out service screen.
status: draft
ticket: HYB-576
updated: 2027-01-02
---

# Account creation on the service landing

The owner wants account creation reachable on the landing without a separately opened activation page. Root owns the service entry in apps/console/src/service, tests, wiki and verification. Independent review covers access and terminology. The existing first administrator and invitation grants remain mandatory. No new API or tenant provisioning. No sign-up through a public email address alone. Do not expose a bootstrap file from an HTTP endpoint.

- SignIn / create-account. Show Create account / 계정 만들기 / إنشاء حساب after sign-in and before demo choices. A neutral separator, a visible action and keyboard focus distinguish it from recovery. Preserve the full-width split frame, local fonts, RTL and native link behavior. Collapse demo choices.
- Account entry / activation-file and invitation-link. Explain the first administrator file and the invitation link. Read a bounded file locally or accept a masked link. Parse the exact same origin, activation path and existing fragment format, with the supported owner marker only on an owner console. Never navigate to the pasted URL. No secret goes to a log, history, persistent state or other origin. Reject invalid, wrong-purpose or expired grants and allow retry. Discard obsolete file reads.
- Activate / link-login. Reuse the authoritative peek and redeem flow inside the landing frame. First administrators set login, contact and password. Invitations retain the bound login. Keep direct reset links separate. Offer sign-in after success and route new private administrators to connection selection after login. Preserve demo, recovery, owner and portal behavior.

The Claude CLI ui-designer inspected both Korean desktop baselines. Adopt a clear secondary account action, neutral separation, square controls and a collapsed demo section. Keep fields grouped within the existing viewport layout. Follow the [GOV.UK account pattern](https://design-system.service.gov.uk/patterns/create-accounts/) and [file control](https://design-system.service.gov.uk/components/file-upload/) for explicit labels and minimal input. Keep project typography and identity instead of importing GOV.UK assets.

Check parsing, stale and wrong links, one-use redemption, sign-in, scoped connection entry, direct links, mobile and desktop KO/EN/AR and sample isolation. Exercise only disposable grants. Owner retains final acceptance.
