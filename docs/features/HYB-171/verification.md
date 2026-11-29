---
title: HYB-171 verification
status: stable
ticket: HYB-171
updated: 2026-11-29
---

# Reviews

Both were AI reviews, by reading.

| Review | Result |
| --- | --- |
| Design review | Approved with conditions C1–C3, plus the settings form and added tests. All are folded into the design's "Review conditions" section. |
| Change review | Approved, with one condition before merge: a sealed plan whose re-check failed still offered activation. Fixed: `blockedOf` reports `violations`, so `can_activate` is false, and the console shows the violations with no activate control. The three fixed decisions now report the source `fixed` ("Fixed until decided"). The known gaps are appended to the design. |

# Tests

- `go build ./...` and `gofmt` are clean, and `go vet` on the changed packages is clean.
- `go test -race -count=1 ./modules/organizations/... ./modules/relationships/...` passes.
- `go test -count=1 ./apps/api/...` passes (server 453 s), run by the implementer before the final fix. After the fix, the server tests matching `Rel|Org|Plan|Bind|Settings`, the modules and `cmd/hb-api` were run again.
- Console: `tsc` is clean, and `npm test` passes with 1655 passed and 0 failed.
- Mutation check: 9 single-point changes, all caught.

# Provisional decisions

Recorded in HYB-453:
- depth 32 (the `org_hierarchy_depth` flag, 2–32);
- one unit per account per day, missing history reported as `gap`, and a payer chain of 1, all fixed until decided;
- `Party.ParentID` stays the billing authority, and dated hierarchy may not cross legal entities.

# Residuals

These are listed in the design's "Known gaps":
- registering an account ID as a party after activation blocks every later plan until a party-registration command refuses IDs already in use;
- `legal_entity` is computed for every row kind;
- payer chains longer than 1 need a follow-up.
