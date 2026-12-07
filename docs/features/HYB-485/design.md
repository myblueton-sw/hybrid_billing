---
type: Design
title: HYB-485 native collected FOCUS overview in hb-api
description: Moves GET /api/focus-overview from the Python reader proxy into hb-api for sample starts, built from the session workspace's counted FOCUS normalization runs with exact scale-18 per-currency sums, and stops proxying the other reader paths unless -reader names them.
status: draft
ticket: HYB-485
updated: 2026-12-07
tags: [HYB-485, focus, overview, readers, U01]
sources:
  - resource: ../../../apps/api/server/focusoverview.go
  - resource: ../../../apps/api/server/focusoverviewbody.go
  - resource: ../../../apps/api/server/focusoverview_test.go
  - resource: ../../../apps/api/server/focusoverview_valid_test.go
  - resource: ../../../apps/api/server/readers.go
  - resource: ../../../apps/api/server/readers_test.go
  - resource: ../../../apps/api/server/boundary.go
  - resource: ../../../apps/api/server/server.go
  - resource: ../../../apps/api/server/normalizefocus.go
  - resource: ../../../modules/normalize/read.go
  - resource: ../../../modules/normalize/counted.go
  - resource: ../../../modules/focus_import/overview.py
  - resource: ../../../modules/focus_import/model.py
  - resource: ../../../modules/focus_import/overview_http.py
  - resource: ../../../apps/console/src/modules/sources/collected-focus/api.ts
  - resource: ../../../apps/console/src/modules/sources/collected-focus/query.ts
  - resource: ../../../apps/console/src/modules/sources/collected-focus/native-overview.test.ts
  - resource: ../HYB-484/design.md
---

# HYB-485 native collected FOCUS overview

**Problem.** The console's U01 overview (`apps/console/src/modules/operations/pages/overview/Screen.tsx`) and billing runs read `GET /api/focus-overview`. Before this change `hb-api` proxied all six reader paths to the Python reader on loopback 8806/8810 whenever `-reader` was not given (`server.go`, former `DefaultReaders`). Without a Python reader every screen got 503. After a demo load (HYB-484) the FOCUS rows already exist in `hb-api` as counted normalization runs, so the overview can be answered from them.

This record covers steps P1 (native overview) and P2 (reader precedence). Root decided both; the decisions are restated here as the design.

# 1. Reader precedence (P2)

| Path | `-reader` given for the path | Not given, sample seed | Not given, other seed |
| --- | --- | --- | --- |
| `/api/focus-overview` | proxied (unchanged gate) | native handler (section 2) | 404 `unsupported_command` |
| `/api/focus-receipts`, `/api/focus-connections`, `/api/focus-collection-status` | proxied | 404 `unsupported_command`; the console shows these as unconnected | 404 |
| `/api/focus-commitments`, `/api/focus-marketplace` | proxied | 404 `unsupported_command` (residual R1) | 404 |

- `DefaultReaders` is removed. `cfg.Readers` holds only what `-reader` names; `validReaders` still refuses unknown paths and non-loopback targets.
- The reader secret file is written only when at least one reader is configured (`seed.go`, unchanged condition; now reachable as "no readers" on every start without `-reader`).
- The 404 for unconfigured paths is the catch-all answer, identical to any unknown path, so it reveals nothing.
- No OpenAPI document, boundary table or trust-hold table lists the reader paths (`openapi.go`, `boundary.go` and `trusthold.go` were checked); none needed a change. The console's development proxy (`apps/console/proxy-config.ts`) already sends every reader path to `hb-api` in gated mode and is unchanged.

# 2. Native overview (P1)

## 2.1 Gate and tenant binding

- The handler runs only on a sample start (`cfg.Seed == sample`) and only when `-reader` does not name the path. The response's literals `classification: collected-focus-sample-query-only` and `company_mapping: synthetic-sample-authorization` are true only there.
- It reuses the reader gate, now `readerGate` in `readers.go`: GET only (other methods, including HEAD, get 404), a live session (401), `access` checks, then `gate.View` on kind `focus_data` field `rows` bound to `answer.Workspace()` (403 `permission_denied`). The proxy path calls the same function.
- The workspace comes only from the session. No query parameter names a workspace; an unknown parameter is `400 request_invalid`. The handler reads normalization runs of that workspace only, so another workspace's data is never read. A test reads `other-workspace` directly and gets zero rows and a different snapshot.
- The handler holds the domain read lock for the whole read, like the other normalization reads.

## 2.2 Source rows

1. `RunIDs(workspace)` lists the live runs; `Run` reads each.
2. A run is used when it is `closed`, its mapping source version is `focus-1.2-export` and its target is the FOCUS target (`normalizefocus.go:47-51`).
3. `Effective(workspace, key)` for the run's count key must name this run with standing `counted`. Candidates, superseded runs, counted conflicts and runs whose originals or inputs became unavailable are left out (`counted.go`).
4. `Rows` pages of 100 read every normalized row of the run; the number read must equal the run's normal row count, otherwise the read fails (503).

## 2.3 Selection and refusals

The query mirrors `modules/focus_import/overview.py` `selection` and the HTTP adapter in `overview_http.py`.

| Input | Rule | Refusal |
| --- | --- | --- |
| Query string | at most 8192 bytes and 8 `key=value` fields; each key once; keys `period provider account basis q after account_after snapshot`; values at most 4096 bytes | 400 `request_invalid` |
| `period` | `all` or `YYYY-MM` | 400 `request_invalid` |
| `basis` | `billed_cost` or `effective_cost` | 400 `request_invalid` |
| `q` | trimmed, at most 128 characters | 400 `request_invalid` |
| `account` | empty or 64 lowercase hex | 400 `request_invalid` |
| `after`, `account_after` | 1-5 digits, at most 10000 | 400 `request_invalid` |
| `snapshot` | 64 lowercase hex | 400 `request_invalid` |
| offset without `snapshot` | | 409 `snapshot_required` |
| `provider`, `account` or `period` absent from the rows | | 400 `selection_unavailable` |
| `snapshot` differs from the current one | | 409 `query_snapshot_changed` |
| offset past the end | | 400 `query_page` |
| a row that cannot be shown exactly, or a bound exceeded | | 503 `collected_unavailable` |

Refusal bodies are `{"error": <code>, "request_id": <id>}`, the Python reader's shape, which the console's `refusalCode` reads.

## 2.4 Amounts

- Normalized decimal text (`-?digits[.digits]`, the normalizer's output) becomes a scale-18 integer coefficient with `math/big`. More than 18 fractional digits is refused, never rounded. Each coefficient and each sum must stay below 10^38 in magnitude (at most 38 digits, the console's `numeric` rule); otherwise the read fails with 503 rather than truncating.
- Sums are per currency only, never across currencies. Totals, provider, month and account groups each sum their own rows.
- A cell that is null, not provided or unmapped is `missing`, never zero. `present + missing = rows` for every group.
- Row count bound: at most 10000 authorized rows (the console's `count` limit). More counted rows fail the read with 503; the overview never shows a silently shortened selection. Providers at most 128, months at most 120, currencies at most 64, as in Python.

## 2.5 Field honesty table

| Field | Value | Basis |
| --- | --- | --- |
| `schema`, `scale` | 1, 18 | contract literals |
| `classification` | `collected-focus-sample-query-only` | sample start only |
| `financial_authority` | `false` | the overview is never an invoice answer |
| `company` | `null` | `hb-api` has no company audience mapping; the parser allows null |
| `company_mapping` | `synthetic-sample-authorization` | sample start only |
| `tenants` | one entry: the session workspace, timezone `UTC` | assumption A1 |
| `period_basis` | `charge-start-in-tenant-timezone-no-proration` | with the tenant timezone `UTC` this is "charge start in UTC" |
| `versions` | `["1.2"]` when a counted run exists, else `[]` | the FOCUS target's subset version |
| `delivery_count` | number of counted FOCUS runs | one run is one delivery |
| `coverage.slices` | number of counted runs | assumption A2 |
| `coverage.finalized_slices` | `0`: a counted run is not a finalized billing window | assumption A2 |
| `coverage.complete_through` | always `null`: no completeness is verified | assumption A2 |
| `coverage.expectations` | `operator-asserted-unverified` | no completeness expectation is verified |
| `provenance` | `{"unclassified": row_count}`, or `{}` for no rows | normalized rows carry no evidence-class column |
| `options` | providers, periods and currencies of all authorized rows | as Python |
| `authorized_rows`, `row_count` | all counted rows; rows in the selection | as Python |
| `providers[].provider`, row `provider` | the run's provider key, e.g. `sample-provider-01` | root decision 3; not the FOCUS `ProviderName` column |
| row month, `months[].period` | `charge_period_start` in UTC, `YYYY-MM` | assumption A1 |
| `accounts[].id`, row `account` | sha256 of the Python canonical JSON of `[workspace, provider, billing_account_id, sub_account_id or null]` | same encoding as `overview.py` `account_id`; the tenant is the workspace |
| `accounts[].native_ancestry` | `unverified` | as Python |
| row `id` | sha256 of canonical `[run, ordinal, workspace]` | difference D1 |
| row `batch` | the run ID, or its sha256 hex when longer than 64 characters | difference D1 |
| row `ordinal` | 1-based row position within the run | difference D1 |
| row timestamps | RFC 3339 in UTC (`...Z`) | Python prints `+00:00`; both are within the 64-character text rule |
| row amounts and quantities | scale-18 coefficients or `null` | section 2.4 |
| row `evidence_class` | `unclassified` | as provenance |
| `snapshot` | sha256 of canonical `{"projection": 2, "source": source_snapshot, "selection": selection}` | same formula as Python |
| `source_snapshot` | sha256 over the workspace, each counted run (ID, provider, scope, period, manifest) and each row's shown fields | difference D2 |
| `observed_at` | server clock, RFC 3339 UTC | |

Canonical JSON follows Python's `json.dumps(sort_keys=True, separators=(',', ':'), ensure_ascii=True)`; a test pins two digests computed with Python.

## 2.6 Paging and search

Pages hold 25 accounts and 25 rows. `next_after` and `next_account_after` are the next offset or `null`. Rows are ordered by run ID, then ordinal. Accounts are ordered by provider, billing account, subaccount (empty when null), tenant and ID. The search matches a lowercased `q` against the lowercased provider, billing account, subaccount and tenant; Python uses `casefold`, which differs only for a few non-ASCII letters.

# 3. Assumptions and differences

- **A1 UTC months.** `hb-api` has no tenant timezone for FOCUS rows, so charge months are bucketed in UTC and the single tenant entry declares `UTC`. A charge that starts near midnight UTC may fall in a different month than in a local timezone.
- **A2 Coverage.** Each counted run is one slice. A counted run is not a finalized billing window, so `finalized_slices` is `0` and `complete_through` is `null` (change review finding 1). `expectations` stays `operator-asserted-unverified`.
- **Reader secret.** A start without `-reader` removes a `reader-secret` file left by an earlier start (change review finding 2).
- **D1 Row identity.** Python identifies a row by collection window, batch and ordinal. `hb-api` has no collection window, so the run takes the role of window and batch.
- **D2 Source snapshot.** Python's source snapshot comes from its collection query. `hb-api` hashes what it read. Any change to the counted runs or their rows changes the snapshot, so a pinned page refuses with 409 rather than mixing two states.

# 4. Residuals

- **R1** `/api/focus-commitments` and `/api/focus-marketplace` answer 404 without `-reader`; a native projection awaits an owner decision.
- **R2** `/api/focus-receipts`, `/api/focus-connections` and `/api/focus-collection-status` answer 404 without `-reader`; the screens show them as unconnected.
- **R3** UTC month bucketing (A1).
- **R4** The 10000-row cap fails the whole read above it; no partial or paged source selection exists.
- **R5** Evidence class is always `unclassified`; no evidence column is carried through normalization.
- **R6** A non-sample start has no native overview; a production overview needs its own classification and company mapping.

# 5. Review status

Root decided sections 1 and 2 before implementation. This change touches billing amounts and the tenant boundary of a read, so it needs an independent change review. No independent design review was held before the code was written in this branch; if root requires one, it is a departure under `design-first.md` and is recorded as such.

# 6. Verification

Recorded by the implementer on 2026-12-07, MacBook Pro, branch `feat/HYB-485-native-overview`.

| Check | Command | Outcome |
| --- | --- | --- |
| Build, vet, format | `go build ./...`, `go vet ./apps/api/...`, `gofmt -l apps modules` | PASS |
| Server tests | `go test -count=1 -timeout 25m ./apps/api/server -run 'Reader\|Overview\|Focus\|Demo\|Hold\|SourceRules\|Boundary\|OpenAPI\|TestOnlySignInOpensSessions\|TestOneServerClock\|TestTestWorldsCloseTheirFiles'` | PASS (`ok`, 157.8 s); also PASS: the session tests that call the path (`TestConcurrentStaleRequests`, `TestMaximumAgeEndsSessionsOnEveryPath`, `TestSelfEnd*` x4, `TestOldEpochSessionsAreRefusedEverywhere`, `TestGrantLetsAMemberReadThroughTheConsole`) and `go test ./apps/api/cmd/hb-api` |
| Console | `npx tsc --noEmit`, `npm test` in `apps/console` | PASS (tsc exit 0; 2085 tests, 2080 pass, 0 fail) |
| End to end | `hb-api` on a free loopback port with a fresh data directory, `hb-demo-load`, sign-in, `GET /api/focus-overview` | PASS: 200, 3 rows, USD billed coefficient `200000000000000001`, period 2027-01, provider `sample-provider-01`; the console's `validOverview` accepted the body; receipts and commitments answered 404 |

Tests: `focusoverview_test.go` (exact sums with a 10^-18 row, paging against the snapshot, every refusal, the gate, another workspace, sample-only start, proxy precedence, the five 404 paths, coefficient bounds, Python digest pins, and a property test over 300 seeded random selections that provider totals equal overall totals and that the response passes a Go port of the console parser). `native-overview.test.ts` feeds a captured Go response (`native-overview.fixture.json`, kept equal to the Go output by a golden check) through the console's real `validOverview`.

# Review

- **Change review (2026-12-07)** of `b0bfecdf`: PASS WITH CONDITIONS, no blocking finding. Amount exactness, tenant isolation and the console contract passed. Finding 1 (coverage overstated) and finding 2 (stale reader secret) are fixed. Carried: search uses `strings.ToLower` rather than Python `casefold`; the 4,096 query limit counts bytes; the console fixture is a static capture; `TestAFocusChargeKeepsFourEyesAndRefusesARepublishedManifest` failed once under load with 401 and passed alone four times.
