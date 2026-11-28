---
title: HYB-432 B09 says an unsupported request type is unsupported, not unconnected
status: stable
ticket: HYB-432
updated: 2026-11-29
---

# Finding

The HYB-424 trace reported that B09 offers three request types the service refuses with 501 `unsupported_capability` (`apps/api/server/approvalread.go:108`): `adjustment`, `policy` and `monthly_recognition`.

**Disabling the types would be wrong.** On reading further, the B09 screen and its browser check (`tools/approval-inbox-qa.mjs`) both assume a service that serves these types: the check selects them and expects records. If the console hard-coded the current server's support, it would keep blocking them after the service starts serving them. So disabling them was tried and reverted.

**The real defect was the message.** The screen mapped 501 to the same state as a missing route (404). Choosing one of these types therefore said "Approval request service is not connected". The shared state vocabulary keeps "unsupported" separate from "not connected".

# Change

- `approval-inbox/api.ts` maps the two statuses to separate states:
  - 501 returns `{ kind: "unsupported" }`;
  - 404 still returns `{ kind: "unconnected" }`.
- `contract.ts` adds the new state.
- `Screen.tsx` handles the unsupported state:
  - it says "This request type is not supported yet. The service does not serve this request type, so no requests are shown. Choose another type." The text is in EN, KO and AR, as a status;
  - the filters stay visible, so the user can switch type;
  - the request count reads as unconfirmed, as before.

# Verification

- `tsc` clean. Console suite: 1,600 tests, 1,595 pass, 0 fail. The API test now checks 404 → unconnected and 501 → unsupported.
- Browser check in EN, KO and AR. Selecting `adjustment` showed:
  - the unsupported heading;
  - the type filter still visible;
  - no "not connected" section.

  Switching back to `billing_result` cleared it.
- `approval-inbox-qa` and `views-qa` for B09 fail at their first step on main and on this branch alike: the first expects the preview server on 8805, and the second has no B09 route. They did not verify this change.
- Not independently reviewed. The change affects a state message only, with no amount, tenant, permission or contract change.
