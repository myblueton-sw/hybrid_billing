---
title: HYB-78 step 8 shared evidence link
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The evidence-link rules come from two documents.
- [screen-structure.md](../HB-72/screen-structure.md), line 95: an evidence link opens a safe viewer within the current permission, and downloading the original is a separate permission.
- [S05 spec](../../ui/screens/S05/spec.md), lines 4, 40, 71, 85 and 95. These lines set out:
  - four kinds of evidence: the original, the verification candidate, the safe viewing copy and the confirmed document;
  - downloading the original is an audited, restricted export that requires the current export permission and a retention state that allows access;
  - a blocked export points to the permitted viewing copy;
  - the disclosure permission is rechecked just before download.

The [foundation trace](../HB-72/foundation-trace.md) recorded the evidence-link pieces as placeholders.

# Change

New shared part: `apps/console/src/shared/evidence-link/`.

**What it shows.** Each link shows its label, its kind and its reference.

**Viewing.**
- When viewing is allowed, it offers "Open the safe viewing copy". The KO action name follows spec line 70.
- When viewing is denied, it says so.

**Downloading the original.**
- An original must carry its export permission, which the type enforces. Other kinds cannot carry one.
- The download button appears only when all three hold: the evidence is an original, export is allowed, and a handler is wired. A note says the permission is rechecked just before download and that the download is audited.
- A denied or retention-blocked export shows the spec's blocked text, and the screen points to the permitted viewing copy.

No screen adopts the part yet.

# Obligations for an adopting screen

From the review:

1. **Server recheck.** The download handler calls a server route that rechecks export permission and retention at download time. The buttons only reflect the state the server returned.
2. **Hidden rows.** Rows outside the caller's permission are dropped by the server. `view: "denied"` is sent only for evidence whose existence may be shown. For a CU caller, `reference` is the public document reference, never an internal locator (spec lines 40, 52 and 64).
3. **Contents and sensitivity.** The download handler confirms what the original contains and how sensitive it is (spec line 71).
4. **Independent permissions.** View and export are separate permissions. The download may therefore show even when viewing is denied.

# Verification

- `tsc` clean. Console suite: 1,585 tests, 1,580 pass, 0 fail.
- Two render tests:
  - view and download as separate permissions, in EN, KO and AR;
  - only an original can be downloaded, and only when export is allowed and wired;
  - blocked and retention-blocked text.
- A planted download for non-original kinds failed a test.
- Independent review: pass, with no blocking findings.
  - Finding 3 was taken: "not applicable" was removed, so an original must carry its export permission.
  - Finding 6 was taken: the KO action name.
  - The rest are recorded as the obligations above.
