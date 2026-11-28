---
title: HYB-79 orphaned HB-67 bodies removed and interim onboarding steps mapped
status: stable
ticket: HYB-79
updated: 2026-11-28
---

# Owner decisions (2026-11-28)

The [foundation trace](../HB-72/foundation-trace.md) found HYB-79 largely superseded and left three decisions open. The owner chose:

| Question | Decision |
| --- | --- |
| Orphaned HB-67 code | Delete it. The legacy item-ID clause closes as no longer applicable. |
| Old eight-step onboarding addresses | Map each to the five-stage wizard stage that covers it. The eight-step wizard is not restored. |
| Legacy screen ID in the review panel | Not shown. The developer-only mapping stays, and the clause closes. |

# Change

**Deleted.** None of these was imported by any reachable file. The readers were checked file by file, and a full build confirms it.

| Kind | Files |
| --- | --- |
| Module registrations | `modules/{design-review,identity,issuance,onboarding,operations,organizations,sources}/module.ts` |
| HB-67 bodies | `design-review/pages/contents`, `identity/pages/entry-{start,login,bootstrap,invite,challenge,scope}`, `issuance/pages/review-issue`, `operations/pages/{operations,my-tasks}`, `organizations/pages/customer-detail`, `sources/pages/index-intake` |
| Helpers used only by them | `app/EntryShell.tsx`, `modules/onboarding/SetupScreen.tsx`, `modules/identity/entry-ui.tsx` |

`operations/pages/overview` and `operations/pages/core-index-close` are still used and were kept. Git history keeps everything that was deleted.

**Mapped** (`planning/routing.ts`, `onboardingStage`). The mapping follows decision D1's recommendation in the [screen structure](../HB-72/screen-structure.md): business profile and attribution open from path selection, and setup and permissions use the S01 connection data.

| Old step | Stage |
| --- | --- |
| start | path |
| profile | path |
| attribution | path |
| connection | permissions |
| diagnostics | permissions |
| schedule | permissions |
| first-receipt | first-data |
| readiness | activation |

# Verification

- `tsc` clean. Console tests: 1,518 total, 1,513 pass, 0 fail, 5 skipped. The routing test covers all eight mappings and a direct stage address.
- Build succeeds.
- On the built preview:
  - `entry-qa`: 64 passed, 0 failed.
  - `remaining-qa`: 876 of 876, no findings.
  - Each old `/onboarding/<step>` address opens with the mapped stage current ("1. Path", "2. Permissions", "3. First Data", "5. Activation").
- `tools/browser-qa.mjs` and `tools/work-qa.mjs` mention old IDs. They were not run here; they addressed screens that were already unmounted before this change.
