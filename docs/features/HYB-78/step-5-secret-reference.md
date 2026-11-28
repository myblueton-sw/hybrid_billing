---
title: HYB-78 step 5 shared secret reference
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

[screen-structure.md](../HB-72/screen-structure.md) sets the rule at line 98: a secret reference shows reference, owner and expiry only; the secret is rotated or replaced, never revealed. The [foundation trace](../HB-72/foundation-trace.md) found an equivalent only in M04.

M04's one-time pickup of a newly issued secret (`Reveal.tsx`) is issuance, not a reference, and stays as it is.

# Change

New shared part: `apps/console/src/shared/secret-reference/`.

**What it shows.** `SecretRef` carries only four fields:
- reference;
- owner;
- expiry;
- the server's expired flag.

The part names missing values and an expired reference. It always states that the secret is never shown here. Rotate and replace buttons appear only when the caller passes handlers.

**What it cannot do.** It takes no secret value, and it has no reveal, clipboard or logging path. No screen adopts it yet.

# Obligations for an adopting screen

From the security review:

| Obligation | Why |
| --- | --- |
| The API sends only opaque reference IDs, with a server test that proves it. | A reference such as `vault://u:p@host` would show the secret, and the part cannot detect that. |
| The API never sends the secret value. | Hiding it in the UI is not enough, because it would still reach browser memory (tenant-security). |
| The screen checks permission, confirmation and the server recheck for rotate and replace, including partial rotation. | The part does not do any of these. |

# Verification

- `tsc` clean. Console suite: 1,577 tests, 1,572 pass, 0 fail.
- Three render tests:
  - extra secret, value and token fields passed in are never rendered, in EN, KO and AR;
  - no expiry, expired, and no actions;
  - a source check for reveal paths.
- A planted `JSON.stringify(value)` attribute failed the leak test.
- Independent security review: pass, with no blocking findings.
  - The obligations above were recorded.
  - KO "회전" (rotate) versus "교체" (replace) awaits glossary review.
