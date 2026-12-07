---
type: Design
title: HYB-485 native collected FOCUS overview in hb-api
description: Moves GET /api/focus-overview, focus-commitments, focus-marketplace, focus-receipts and focus-collection-status from the Python reader proxy into hb-api for sample starts, built from the session workspace's counted FOCUS normalization runs and FOCUS intake uploads with exact scale-18 per-currency sums, keeps focus-connections at 404, and stops proxying reader paths unless -reader names them.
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
  - resource: ../../../apps/api/server/focusnative.go
  - resource: ../../../apps/api/server/focusevidence.go
  - resource: ../../../apps/api/server/focusreceipts.go
  - resource: ../../../apps/api/server/focusevidence_test.go
  - resource: ../../../apps/api/server/focusreceipts_test.go
  - resource: ../../../modules/focus_import/commitments.py
  - resource: ../../../modules/focus_import/commitment_fields.py
  - resource: ../../../modules/focus_import/marketplace.py
  - resource: ../../../modules/focus_import/marketplace_fields.py
  - resource: ../../../modules/focus_import/receipt_projection.py
  - resource: ../../../modules/focus_import/receipt_metadata.py
  - resource: ../../../modules/focus_import/collection_status.py
  - resource: ../../../modules/focus_import/connection_projection.py
  - resource: ../../../apps/console/src/modules/pricing/pages/commitment-benefits/api.ts
  - resource: ../../../apps/console/src/modules/pricing/pages/marketplace/api.ts
  - resource: ../../../apps/console/src/modules/sources/pages/import-review/contract.ts
  - resource: ../../../apps/console/src/modules/sources/pages/import-review/status-api.ts
  - resource: ../../../apps/console/src/modules/onboarding/pages/retained-connections/contract.ts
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

This record covers steps P1 (native overview), P2 (reader precedence) and P3 (native answers for the other reader paths, section 7). Root decided all three; the decisions are restated here as the design.

# 1. Reader precedence (P2)

| Path | `-reader` given for the path | Not given, sample seed | Not given, other seed |
| --- | --- | --- | --- |
| `/api/focus-overview` | proxied (unchanged gate) | native handler (section 2) | 404 `unsupported_command` |
| `/api/focus-commitments`, `/api/focus-marketplace`, `/api/focus-receipts`, `/api/focus-collection-status` | proxied | native handler (section 7, P3) | 404 |
| `/api/focus-connections` | proxied | 404 `unsupported_command`; the console shows it as unconnected (section 7.5) | 404 |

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

Refusal bodies are `{"error": <code>, "request_id": <id>}`, the Python reader's shape, which the console's `refusalCode` reads. Since P3 the `request_id` is the 32-character lowercase hex form of the same 16 random bytes as the base64url `X-Request-Id` header, because the receipt and status parsers accept only `^[a-f0-9]{32}$` (`import-review/api.ts`, `status-api.ts`).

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

- **R1** Closed by P3: commitments and marketplace answer natively (section 7).
- **R2** Receipts and collection status answer natively (section 7); `/api/focus-connections` still answers 404 without `-reader` (section 7.5).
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

# 7. Native reader paths (P3)

Root decided P3: answer the remaining reader paths from Go data under the P1 rules, or keep 404 where the contract cannot be filled honestly. The decision is restated here as the design.

## 7.1 Shared rules

- **Start and precedence.** As in section 1: native only on a sample start and only when `-reader` does not name the path; one table (`focusnative.go` `nativeReaders`) registers all native paths. Non-sample starts answer 404 for every reader path.
- **Gate.** Every native path runs `readerGate` (GET only, session, `access`, View on `focus_data` field `rows` in the session workspace) under the domain read lock. The workspace comes only from the session; no parameter names a workspace, and an unknown parameter is `400 request_invalid`.
- **Intake right (change review correction).** Receipts and collection status show upload metadata, so after the reader gate they also require one of the intake read rights that `GET /api/v1/intake/artifacts` requires (`gate.IntakeRights()`: import sources, verify extractions, publish inputs or retire sources; same decision as `intakeread.go` `intakeReader`, without its CSRF header, which reader fetches do not send). Without one the answer is 403 `{"error": "permission_denied", "request_id": <32 hex>}`; an unavailable authority is 503 `authority_unavailable`. The S03 screen has no dedicated denied state: it shows its generic read error with the code `permission_denied`. Status uses the same check, so it never reveals more than receipts: the collection summary loads only with a receipts scope, and its loader treats any 403 as an authority error (`CollectionSummary.tsx:158-163`). A reader-gate refusal itself keeps the gateway body (`failCode`), which the S03 parser reports as `invalid_response`, as before P3. Commitments and marketplace keep the reader gate alone, like the overview.
- **Refusals.** `{"error", "request_id"}` with the Python codes and statuses (`overview_http.py:147-158`): 400 `request_invalid`, `selection_unavailable`, `query_page`; 409 `snapshot_required`, `query_snapshot_changed`; 503 `collected_unavailable` for any read failure or bound. A body larger than the Python bound (8 MiB; 2 MiB for receipts and status, `overview_http.py:87-90`) is 503 `response_bound`.
- **Source rows.** Commitments, marketplace and status use the counted FOCUS runs and rows of the overview (section 2.2), so their totals equal the overview's.

## 7.2 `/api/focus-commitments` (B06)

Python maps commitment fields only for source version `1.0`; any other version gives every field the state `unmapped_version` (`commitment_fields.py:31-35`), so no row has an identified commitment ID. The only FOCUS target in `hb-api` is the 1.2 subset, which also has no `CommitmentDiscountId` column. Every counted row is therefore unidentified with reason `unmapped_version`, as Python reports for 1.2 rows.

| Field | Value | Basis |
| --- | --- | --- |
| `profile`, `classification`, `financial_authority` | `commitment-source-evidence-sums-v1`, `collected-commitment-evidence-only`, `false` | contract literals |
| `mapping_digest` | sha256 of canonical `{profile, source: "hb-api-normalized-focus", contract: FOCUS 1.2 digest, mapped_versions: [], fields}` | difference D3 |
| `snapshot` | Python formula `{profile, mapping, source, company, selection}` | `commitments.py:112-115` |
| `versions`, `coverage`, `company`, `options`, `authorized_rows`, `row_count` | as the overview | section 2.5 |
| `identified_rows`, `group_count`, `groups`, `identified_amounts` | `0`, `0`, `[]`, `[]` | no row carries a mapped commitment ID |
| `unidentified_rows`, `unidentified_amounts` | every selected row; exact per-currency sums | sums bounded below 10^50 like Python (`commitments.py:38-39`), not the overview's 10^38 |
| `unidentified_reasons` | `unmapped_version` = selected rows, other states 0 | `commitment_fields.py:31-35` |
| `accounts` | accounts of the selected rows, 25 per page, with `rows` | `commitments.py:153-162` |
| `selected` | `null`; a `group` with a valid snapshot is 400 `selection_unavailable` | no group exists |

Selection keys: the overview keys plus `group` (64 hex) and `row_after` (at most 10000, only with `group`); at most 10 fields; `group` or `row_after` without `snapshot` is 409 `snapshot_required`. Refusal order follows `commitments.py:14-31` and `:104-162`.

**Console change.** The console defaulted to `provider=AWS` (`commitment-benefits/api.ts:222`). Python answers 400 `selection_unavailable` when the provider is not among the rows (`commitments.py:110`), so B06 opened on an error for every source without an `AWS` provider key, including the demo (`sample-provider-01`). The default is now the empty provider, which the screen already offers as "All authorized providers". The parser is unchanged, and the Python reader accepts the empty provider. After the ui-designer review (PASS WITH CONDITIONS), a `selection_unavailable` refusal counts as a changed selection (New query, as in B07 and billing runs), the error text names the missing provider, account or month, and when the link names a provider a Show all authorized providers action removes `focus-provider`, so an old `focus-provider=AWS` link recovers. The Korean and Arabic strings of that text and action are drafts that need native review. `api.test.ts` round-trips the empty-provider default through the parser.

## 7.3 `/api/focus-marketplace` (B07)

Python classifies a row as a candidate only for version `1.0` with present, different publisher and issuer names (`marketplace_fields.py:55-59`); any other version is `unknown`. The demo rows are 1.2, so the answer is an honest empty candidate selection with real unknown totals.

| Field | Value | Basis |
| --- | --- | --- |
| `profile`, `classification` | `marketplace-source-evidence-sums-v1`, `collected-marketplace-evidence-only` | contract literals |
| `mapping_digest` | as commitments, with the marketplace profile and fields | difference D3 |
| `snapshot` | Python formula with `delivery_versions` = `[workspace, batch, "1.2"]` per counted run | `marketplace.py:107-111` |
| `counts` | `candidate` 0, `no_difference` 0, `unknown` = selected rows | `marketplace_fields.py:55-59` |
| `candidate_amounts`, `rows`, `selected` | `[]`, `[]`, `null`; a `row` with a valid snapshot is 400 `selection_unavailable` | no candidate exists |
| `unknown_amounts` | exact per-currency sums of the selected rows, below 10^50 | `marketplace.py:27-35` |
| `accounts` | as commitments | `marketplace.py:126-135` |

Selection keys: the overview keys plus `row` (64 hex); at most 9 fields. The console already defaults to the empty provider.

## 7.4 `/api/focus-receipts` (S03) and `/api/focus-collection-status`

**Receipts.** A Go FOCUS delivery is an intake artifact of the session workspace whose profile is the FOCUS profile (set by uploads with source version `focus-1.2-export`), whose role is original and whose state is `staging` or `sealed`. Uploads are not tied to a connection, so `connection` is `null`, which the contract allows for deliveries (Python's legacy deliveries, `receipt_metadata.py:214-216`).

| Field | Value | Basis |
| --- | --- | --- |
| `id` | sha256 of canonical `{profile, source: "hb-api", workspace, artifact}` | the workspace is part of the identity |
| `stage` | `sealed` for a sealed artifact, `registered` while staging | Python `verified` has no Go state |
| `window_start`, `window_end` | the subject period month in UTC | assumption A3 |
| `source_revision` | the artifact revision | |
| `focus_version` | the FOCUS target's subset version, `1.2` | |
| `format` | `null` | the artifact does not record its parse format |
| `declared_rows` | rows recorded at registration (at most 10000) | difference D4 |
| `file_bytes`, `file_digest` | stored size (at most 16 MiB) and the sha256 of the bytes | |
| `mapping_digest` | sha256 of canonical `{source, contract: FOCUS 1.2 digest, target}` | difference D3 |
| `received_at` | registration time, RFC 3339 UTC | |
| other fields | `null` | deliveries carry no lineage or coverage fields |

- **Views.** `imports` lists the deliveries newest window first (`receipt_projection.py:56`); `q` matches an ID prefix. `quarantine` is supported with total 0: Python lists only receipts admitted to a registered connection (`receipt_metadata.py:263-267`), and `hb-api` has no connection registrations. `completeness` reports capability `unavailable` with a null total, as Python does without owned connections (`receipt_metadata.py:317-318`). `extraction` and `commands` stay `unconnected`.
- **Excluded.** Non-FOCUS artifacts (for example the scanned sample invoice), extractions and artifacts in `rejected`, `inconsistent`, `abandoned` or `retired` states are not deliveries. File refusals (`GET /api/v1/intake/refusals`) are not shown, like Python's non-admitted receipts. Residual R7.
- **Scope.** `audience` `tenant`, `member_count` 1. `auth_scope` is sha256 of canonical `{profile, source: "hb-api", actor: session user, audience, members: [workspace]}`. `permission_revision` is sha256 of canonical `{auth_scope, role, epoch, membership_version, grant: [focus_data, rows, view]}` from the gate answer, so a role, membership or session-epoch change moves it (difference D5).
- **Selection.** Keys `view q after snapshot permission_revision`, at most 5 fields; `q` matches `[a-z0-9:_-]{0,128}`; `after` at most 10000; `snapshot` and `permission_revision` together, and both when `after` is non-zero (409 `snapshot_required`). The snapshot is Python's formula (`receipt_projection.py:60-61`).
- **Bounds.** A delivery whose period is not `YYYY-MM`, whose digest is not 64 hex, whose revision, rows or size leave the contract bounds, or whose registration time is missing fails the read with 503 rather than being dropped. More than 10000 deliveries is 400 `selection_unavailable` (`receipt_projection.py:57-58`).

**Collection status.** From the counted FOCUS rows (section 2.2): `row_count`; `delivery_count` (counted runs with at least one row); `versions` (`["1.2"]` when rows exist); `provenance` (`unclassified` = rows, other classes 0); `providers` (run provider key); `periods` (each run's subject month, assumption A3). The scope fields are computed as for receipts, so the console's equality check holds. `upstream_completeness` is `unverified`, `original_availability` `not-checked` (this read does not check originals) and `source_classification` `exploratory-query-only` (assumption A4). Any query parameter is 400 `request_invalid`. The snapshot is the Python formula over the body without `observed_at`.

## 7.5 `/api/focus-connections` (retained connections): kept 404

Each record is a collector registration with a connection ID, FOCUS version, grain, registered window, registered domain count, semantic profile, allowed lateness and replacement limit from 1 to 10 (`connection_projection.py:42-58`, `retained-connections/contract.ts:166-200`). `hb-api` cloud setups (`setupstore.Setup`) hold questionnaire answers and an outcome; intake subjects hold provider, scope and period. Neither records a grain, window, domain set, lateness or replacement limit, so every registration would carry invented values. An empty native answer is not honest either: with total 0 the screen says "No source connections yet. Connect a cloud billing source" (`retained-connections/copy.ts:131-134`), which is false when the workspace has cloud setups. The path stays 404, and the screen keeps its "registration evidence reader is not connected; counts and states are unknown" state. Residual R8.

## 7.6 Assumptions, differences and residuals

- **A3 Month windows.** A receipt window and a status period are the subject period month in UTC; `hb-api` records no separate collection window.
- **A4 Source classification.** `exploratory-query-only` is the only status value the contract accepts. It holds for this read (no financial authority) and for the FOCUS subset, which is an unverified subset; counted runs feed charges only through separate reviewed commands.
- **D3 Mapping digest.** Go digests name what `hb-api` maps and differ from Python's registry digests.
- **D4 Declared rows.** Rows counted by the upload from the file at registration, not an uploader declaration.
- **D5 Permission revision.** Built from the gate answer, not from tenant policy revisions and owned connections.
- **D6 Status row cap.** More than 10000 counted rows fails status with 503 `collected_unavailable` (the shared source read refuses above the cap); Python raises `selection_bound` after reading the rows (`collection_status.py:49`), which `overview_http.py:149-156` turns into 503 `collected_unavailable`, not a 400. Status and code match; Go stops reading at the cap instead of after the read.
- **D7 Evidence sum bound.** Commitments and marketplace refuse when the absolute value of a per-currency sum reaches 10^50; Python checks the sum of absolute values (`commitments.py:38`, `marketplace.py:32`). With at most 10000 rows each below 10^38, both sums stay below 10^42, so neither check can trigger on data that passes the row bounds; the difference is unreachable.
- **R7** File refusals and rejected or retired artifacts are not visible in S03; a Go quarantine view would need a connection binding.
- **R8** `/api/focus-connections` stays 404 without `-reader`.
- **R9** The commitment group detail and marketplace candidate rows are not implemented because no Go data reaches them (no FOCUS 1.0 target).
- **R10** A FOCUS upload or run period that is not `YYYY-MM` fails receipts or status with 503.

## 7.7 Review status

This step changes the tenant boundary of four reads and shows billing amounts, so it needs an independent change review. No independent design review was held before the code; root decided the scope. If root requires a design review, it is a departure under `design-first.md`. The B06 default-provider change needs a ui review.

## 7.8 Verification

Recorded by the implementer on 2026-12-07, MacBook Pro, branch `feat/HYB-485-native-readers`.

| Check | Command | Outcome |
| --- | --- | --- |
| Build, vet, format | `go build ./...`, `go vet ./apps/api/...`, `gofmt -l apps modules` | PASS |
| Server tests | `go test -count=1 -timeout 25m ./apps/api/server -run 'Reader\|Overview\|Focus\|Commit\|Market\|Receipt\|Connection\|Collection\|Demo\|Hold\|SourceRules\|TestOnlySignInOpensSessions\|TestOneServerClock\|TestTestWorldsCloseTheirFiles'` | PASS (`ok`, 191.4 s); also PASS: the session and boundary tests that call reader paths (`TestConcurrentStaleRequests`, `TestMaximumAgeEndsSessionsOnEveryPath`, `TestSelfEnd*`, `TestOldEpochSessionsAreRefusedEverywhere`, `TestGrantLetsAMemberReadThroughTheConsole`, `Boundary`, `OpenAPI`) and `go test ./apps/api/cmd/hb-api ./apps/api/demoload ./apps/api/cmd/hb-demo-load` |
| Console | `npx tsc --noEmit`, `npm test` in `apps/console` | PASS (tsc exit 0; 2093 tests, 2088 pass, 0 fail, 5 skipped) |
| End to end | `hb-api` on free loopback port 8877 with a fresh data directory, `go run ./apps/api/cmd/hb-demo-load -api http://127.0.0.1:8877`, demo sign-in, GET of each path | PASS: overview, commitments, marketplace, receipts (imports, quarantine, completeness) and collection status 200 and accepted by the console's `validOverview`, `valid`, `parseData` and `parseStatus`; commitments 3 unidentified rows (`unmapped_version` 3), marketplace unknown 3, one sealed delivery with window 2027-01-01 to 2027-02-01 and 3 declared rows, status 3 rows in 1 delivery; connections 404; `provider=AWS` on commitments 400 `selection_unavailable` with a 32-hex request ID |
| Correction (review findings) | `go build ./...`, `go vet ./apps/api/...`, `gofmt -l`; `go test -count=1 ./apps/api/server -run 'Commit\|Market\|Receipt\|Collection\|NativeReader\|OnlyASampleStart\|Overview\|Reader\|GrantLetsAMember\|SourceRules'`; console `npx tsc --noEmit`, `npm test` | PASS (`ok`, 56.7 s; tsc exit 0; 2094 tests, 2089 pass, 0 fail, 5 skipped). `TestReceiptsNeedAnIntakeRightBesidesTheReaderGrant`: a member with only the reader grant reads the overview, commitments and marketplace but gets 403 `permission_denied` for receipts and status; the administrator gets 200. End to end not rerun for the correction |

Tests: `focusevidence_test.go` (exact unidentified and unknown sums, the narrowed selection, every refusal, paging against the snapshot, the gate, another workspace, the 10^50 bound) and `focusreceipts_test.go` (the delivery record, ID prefix search, the four views, every refusal, status totals and scope equality, another workspace's upload invisible, the gate, the permission revision following role, epoch and membership, month windows) check each response against Go ports of the console parsers (`focusevidence_valid_test.go`, `focusreceipts_valid_test.go`). `TestOnlyASampleStartAnswersTheReadersNatively` covers non-sample 404 for all six paths, proxying when `-reader` names every path, and connections 404. Console tests `native-commitments.test.ts`, `native-marketplace.test.ts` and `native-receipts.test.ts` feed captured Go responses, kept equal by Go golden checks, through the real `valid`, `parseData` and `parseStatus`.

# Review

- **Change review (2026-12-07)** of `b0bfecdf`: PASS WITH CONDITIONS, no blocking finding. Amount exactness, tenant isolation and the console contract passed. Finding 1 (coverage overstated) and finding 2 (stale reader secret) are fixed. Carried: search uses `strings.ToLower` rather than Python `casefold`; the 4,096 query limit counts bytes; the console fixture is a static capture; `TestAFocusChargeKeepsFourEyesAndRefusesARepublishedManifest` failed once under load with 401 and passed alone four times.
