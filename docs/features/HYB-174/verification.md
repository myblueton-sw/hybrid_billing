---
title: HYB-174 verification
status: stable
ticket: HYB-174
updated: 2026-11-29
---

# Reviews

All three were AI reviews, by reading.

| Review | Result |
| --- | --- |
| Design review | Rejected. Four blocking findings: the `customerusage` consumer was missed, the principal could be forged, grant revocation was not in the stamp, and there was no recheck after the decision. |
| Re-review of the revised design | Approved with conditions. C1 (bind admission to one registry) and C2 (refuse services at admission) were added as section 5. |
| Change review of the implementation | Approved, with no blocking findings. N1 (design text) and N4 (a stale test name) were fixed before the PR. N2 and N3 are filed as HYB-454. |

During implementation, the implementer reported a gap: a wrapper around a real source could forward `Key()`. Root closed it with `Key.Bind` and `Owns`, checked in `NewStore`, and added `TestAWrappedSourceIsRefusedByTheStore`.

# Tests

- `go test -race -count=1 ./modules/customeraccess/... ./modules/customerusage/... ./modules/identity/...`: all packages ok.
- `go vet` on both module trees is clean.
- `go build ./...` is ok.
- `go test ./apps/api/...` is ok (as reported by the implementer). `apps/api` does not import these packages.

# State after this ticket

- The customer usage path admits a request only through `identityadmit.Binding.Admit`, which takes a current identity answer.
- Identity suspension, departure, membership removal and recreation, epoch change, and session or credential revocation all deny the path. A grant change or an identity change between export capture and download also denies.
- No route exposes the path yet. Wiring belongs to the C02 live binding.
