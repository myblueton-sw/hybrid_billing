---
title: HYB-420 M01 and M05 say kept values are not current; M01 shows the service time
status: stable
ticket: HYB-420
updated: 2026-11-29
---

# Problem

The as-of trace of 2026-11-29 found the following:
- **M05:** keeps its earlier page after a failed reload, with only "Try again shortly".
- **M01 revocation jobs:** keeps the earlier page with a plain error.
- **M01 detail panel, wide layout:** keeps the earlier detail with no note. The narrow layout already showed one.
- **M01 "Loaded at":** used the browser clock, time of day only.

The plan's stale-value rule requires that a kept value is never presented as current.

# Change

| Where | Change |
| --- | --- |
| M05 (`my-security/Live.tsx`) | The load failure adds the shared kept note (`diagnosticCopy.kept`) when an earlier page is still shown. |
| M01 revocation jobs (`users/RevocationJobs.tsx`) | The same note when an earlier page is still shown. |
| M01 wide detail panel (`users/Live.tsx`) | When the list reload fails and the panel is open, the panel shows the kept note (`m01-panel-stale`). |
| M01 "Loaded at" | Uses the service's `clock.server_time`, formatted in UTC with date and time (`serverStamp`). It falls back to the previous browser time only when the service sent no time. |

# Verification

- **Failed reload in a real browser,** after a successful load, by a routed 503:
  - M01 kept its note, in English, Korean and Arabic;
  - M05 showed the kept note and kept its earlier "Loaded at", in English, Korean and Arabic.
- **M01 "Loaded at"** showed the service time with date and UTC in all three languages.
- **Existing checks:**
  - `m05-sessions-qa`: 91 passed;
  - `m05-operations-qa`: 45 passed;
  - `members-qa`: 73 passed;
  - `views-qa` for M01 and M05 in EN 1440 and AR 320: 146 passed, 0 failed.
- `tsc` is clean, and the console tests pass (1,548 total, 1,543 pass, 0 fail).
