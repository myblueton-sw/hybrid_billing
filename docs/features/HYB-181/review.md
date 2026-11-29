---
title: HYB-181 design review record
status: stable
ticket: HYB-181
updated: 2026-11-29
---

| Round | Result |
| --- | --- |
| Design review (AI, by reading) | Approved with conditions. Four blocking findings: B1, one stuck outbox entry blocks a workspace; B2, job transitions are invisible; B3, a no-change poll stalls reconciliation; B4, no approved-destination registry and incomplete SSRF controls. |
| Re-review | B2, B3 and B4 resolved. B1 resolved for the business lane, but a new N1: the global job cursor blocks across tenants. N1 is resolved in design section "N1" together with the non-blocking notes. |

**Steps that may start:**
- steps 1, 6 and 7;
- step 3, with its mandatory permission-contract change review;
- step 4, whose staging waits for step 2;
- step 5, after step 4's interface;
- step 2, now that N1 is in the design.

The RT-01 grace period, the calculation and issuance locks, the late-data rules and inbound signature verification are recorded as blocked residuals, not simplified.
