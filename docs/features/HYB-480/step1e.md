---
type: ImplementationPlan
title: HYB-480 step 1e, native focus-connections and the S01 hub states
description: Records step 1e of HYB-480. On a sample start hb-api answers GET /api/focus-connections from the step 1d connection store, one registration record per registered connection of the session workspace, behind the reader gate and an intake right; receipts name the connection that registered them. The S01 hub, detail panel and W11 show connection states, the last delivery, held revisions and a Check now action that sends onboarding.connection_check. Tested only with synthetic data; owner screen acceptance is not claimed.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, focus, onboarding, connectors, console, security]
sources:
  - resource: step1d.md
  - resource: redesign.md
  - resource: r2c-design.md
  - resource: references.md
  - resource: ../HYB-485/design.md
  - resource: ../../ui/screen-binding-register.md
  - resource: ../../../apps/api/server/focusconnnative.go
  - resource: ../../../apps/api/server/focusreceipts.go
  - resource: ../../../apps/console/src/modules/onboarding/setup/connections.ts
  - resource: ../../../apps/console/src/modules/onboarding/setup/Connection.tsx
  - resource: ../../../apps/console/src/modules/onboarding/pages/retained-connections/contract.ts
---

# HYB-480 step 1e: native focus-connections and the S01 hub states

Branch `feat/HYB-480-1e-hub`, from `origin/main` at `a14dde24` (steps 1a, 1b and 1d merged). It closes residual R8 of [HYB-485 design](../HYB-485/design.md) section 7.5 with the records step 1d now stores, and builds the hub states of [redesign.md](redesign.md) section 3 item 4 and the W11 check of [r2c-design.md](r2c-design.md) section 2 on the reads of [step1d.md](step1d.md) section 5.

## 1. Decisions (root, 2026-12-07)

Made under the owner's standing delegation; conservative and changeable.

- **D1 Window end.** The retained-connections contract requires a closed window (`contract.ts:117-141`), but a step 1d window is open. `window_end` is the first day of the month after the current server-clock month (never before the start month plus one). It names the months the reader can have read so far, not a registered end; it moves monthly and with it the snapshot.
- **D2 Right.** The read keeps the native reader gate (`readerGate`) and, like receipts and collection status, requires one of `gate.IntakeRights()` (HYB-485 section 7.1). It does not require the setup read admission of `/api/v1/onboarding/connections`, because it returns no label, account, scope, provider, credential or state; only the contract's registration fields.
- **D3 Semantic profile.** Always `exploratory-query-only`: connection files carry the `computed_totals` marker and gate G-E1 still holds (step1d.md section 1); `focus-consumed-v1` would claim more.
- **D4 Hub state mapping.** Step 1d has three statuses. The hub shows four words: `waiting_for_first_export` is Waiting for access until a check reached the export (`awaiting`, `partial` or `complete`), then Waiting for first export; `receiving_data` is Receiving data; `needs_attention` is Needs attention with its cause. Access confirmed and Importing (redesign 3.4) are not shown: the reader records no separate access check and registers a delivery in the same check that reads it.
- **D5 Check now visibility.** Viewers whose setup read is masked (no `administer_installation`) and installations without a reader get a sentence instead of the button (`usability.md` controls rule). The masked flag is the server's `values_masked`; the server still decides the command.

## 2. Server

- **`GET /api/focus-connections`** (`focusconnnative.go`, registered in `focusnative.go` `nativeReaders`). Sample start only and only when `-reader` does not name the path; other starts answer 404 unchanged (HYB-485 section 7.1). GET only, session, `access`, View on `focus_data` `rows`, then an intake right (403 `permission_denied`; 503 `authority_unavailable`). The workspace comes only from the session; an unknown parameter is 400 `request_invalid`.
- **Records.** One per registered connection in the session workspace, sorted by connection ID as text: `id` = sha256 of canonical `{profile, source: "hb-api", workspace, connection}`; `connection` = `conn-<n>`; `focus_version` = the FOCUS target subset version (`1.2`); `grain` `month`; `window_start` = the registration month; `window_end` per D1; `registered_domains` = the number of stored domains; `semantic_profile` per D3; `allowed_lateness_seconds` and `replacement_limit` as stored. A stored record outside the contract bounds (another workspace, another target, a limit outside 1 to 10) fails the read with 503 `collected_unavailable` rather than being dropped.
- **Envelope.** Python's (`connection_projection.py`): views `connections` and `capabilities` list records; `security` and `diagnostics` answer total null and no records; `q` matches an ID or connection prefix; 25 per page; snapshot and permission revision as for receipts (HYB-485 D5), with this profile; `observed_at` has at most six fractional digits, as the console parser requires. Refusals: 400 `request_invalid`, 409 `snapshot_required` and `query_snapshot_changed`, 400 `query_page`, 400 `selection_unavailable` above 10000, 503 `response_bound` above 2 MiB.
- **Receipts.** A delivery registered by the step 1d reader job (uploader kind connection, `StatedRows` above zero and the `computed_totals` marker) whose connection is registered in the same workspace's store carries `connection` = that ID; other deliveries, including trust pushes from a connector whose ID also reads `conn-<n>`, keep null. Human uploads are unchanged, so the existing receipts fixture is unchanged.
- **OpenAPI.** Native reader paths are not in the document (as before); no command or field changed.

## 3. Console

- **Reads.** `setup/connections.ts` reads every page of `/api/v1/onboarding/connections?limit=100` (at most 5 pages) and keys connections by setup. Any malformed field, a repeated ID or setup, or a page that does not advance fails the whole read (`response_invalid`); nothing is silently dropped.
- **Hub** (`S01:hub:table`, `S01:hub:delivery`, `S01:hub:notice`). State and Next step come from the connection when one exists. The Last delivery column appears only when a connection exists or the read failed; failure keeps the setups listed and says "Connection states can't be loaded right now" (unknown, not empty). The notice states whether registered connections are checked (15 s for 30 minutes, then hourly) or the installation has no reader.
- **Detail** (`S01:detail:connection`, `S01:detail:check-now`) and **W11** (`S01:wizard:w11-check-now`): Last checked, Next check (or why there is none), Last delivery, held revisions with reason and the revision that stays counted, and Check now. W11 reads "Waiting for you to finish in AWS" while waiting for access, the step list no longer says "Not available yet" once a connection exists, and the page rereads every 15 s (at most 120 times) and announces Access confirmed. Without a connection W11 keeps the R2c sentence.
- **Check now** sends `onboarding.connection_check` with the read's `revision`; step-up and CSRF come from the shared admin client. The key is reused only for an identical retry. A refusal stays visible (`role="alert"`); `reader_not_configured` reads as the no-reader sentence; the button carries `aria-busy` and `aria-disabled` while sending, never native `disabled`.
- **Copy.** English is the source. Korean and Arabic entries in `setup/screen-copy.ts` are drafts (`screenCopyReview`) for technical-writing and native review. KO uses 수집본 for delivery and 리비전 for revision (product glossary lines 73 and 301).
- **Layout.** The existing full-width `.data-table` and `.cloud-facts` grids; times, periods and codes are LTR-isolated; no new border or accent. External references are those of r2c-design.md section 5 and references.md section 1 (Vantage Importing to Stable with Run Checks, DoiT Healthy, AWS Data Exports Healthy/Unhealthy): adopted, a state word per row with a run-checks action in the detail; rejected, colour-only health badges.
- **Retained connections screen.** Unchanged code; it now receives native records on a sample start. `native-connections.test.ts` feeds a Go capture through the real `parseData`.

## 4. Tenant binding

- Records, receipts and the hub read take the workspace from the session. Another workspace's connection is neither listed nor named on a receipt (`TestFocusConnectionsAreBoundToTheSessionWorkspace`, `TestReceiptsNameTheConnectionThatDeliveredThem`); the record ID includes the workspace.
- No account digits, label, credential reference, bucket or role appears in `/api/focus-connections`. The hub read is unchanged from step 1d (masked account, opaque credential reference, which the console parser does not keep).

## 5. Review corrections (2026-12-07)

Two independent change reviews of `de25750a` (ui-designer; tenant and public contract) returned PASS WITH CONDITIONS. One correction commit addresses every condition:

- Access confirmed is announced only on a move to Waiting for first export or Receiving data (`accessConfirmed`), never on a refusal.
- A configured reader without a scheduled check reads "Not scheduled; Check now starts checks."
- The hub shows no notice while the connection read loads or after it fails; "no cloud is contacted" only when the read succeeded with no connection.
- Next steps: Needs attention names the fix (stopped: check the export still exists in AWS; unknown cause: check the export, then contact your administrator); viewers without the right read "Ask someone with Workspace administration task access"; the hub row reads "Open the connection to see what to do".
- Causes are plain actions or "Contact your administrator"; an unknown code follows the sentence as "Code: …".
- Deliveries read Counted and Counted late, matching the held-revision lines.
- After 120 rereads W11 says the page stopped refreshing; Check now restarts the rereads.
- W11 is headed Data delivery once data arrives.
- Receipts link only the reader job's own uploads (section 2), closing the shared `conn-<n>` namespace with connector trust pushes.
- The retained-connections screen labels the interval end "End — exclusive (open registrations: months readable so far)" and no longer calls the whole interval a registration fact.

## 6. Residuals

- **Registration has no control.** `onboarding.connection_register` is still reachable only through the API; a person cannot register a connection from S01 yet, so the states appear only for connections registered otherwise.
- **D1 window** is derived, not registered; the snapshot moves at each month boundary.
- **Document title** does not change on Access confirmed (redesign 3.3); only the live region announces it.
- **Polling** is client-side, per open W11 page; the hub and detail panel reread only after Check now or Try again.
- **Retire** of a connection does not exist (step1d.md section 7); a retired setup keeps showing its connection's state.
- **Copy** KO and AR are drafts; terminology review of the new state words is pending.
- **Owner screen acceptance** is not claimed; no rendered or browser check was made.

## 7. Verification

Machine `macbook_pro`, darwin/arm64, base `a14dde24`. Synthetic data only.

- `gofmt -l apps modules`: clean. `go vet ./apps/api/...`, `go build ./...`: PASS.
- `go test -count=1 -timeout 25m ./apps/api/server -run 'FocusConnections|Native|Focus|Reader|Receipt|OpenAPI|Boundary|SourceRules|TestOneServerClock|TestTestWorldsCloseTheirFiles'`: PASS (`ok`, 104 s). The full server suite was not run.
- Console `npx tsc --noEmit`: exit 0. `npm test`: 2107 tests, 2102 pass, 0 fail, 5 skipped.
- Correction commit: the same Go pattern (with `Receipt`) PASS (59 s); `npx tsc --noEmit` exit 0; `npm test` 2110 tests, 2105 pass, 0 fail, 5 skipped.
- New tests: `focusconnnative_test.go` (records, search, views, every refusal, paging at 25, out-of-contract records, workspace binding, gate, receipts link, Go port of `parseData`, golden captures for the console); `connections.test.ts`, `connection-render.test.tsx`, `native-connections.test.ts`; `TestReceiptsNeedAnIntakeRightBesidesTheReaderGrant` and `TestOnlyASampleStartAnswersTheReadersNatively` now cover the path.

## 8. Review needed

Independent change review: tenant and permission (the new native read and its right, the receipts link), public contract (`/api/focus-connections` now answers on sample starts; receipts `connection` non-null), and ui-designer plus technical-writing review of the hub, detail and W11 states. **Design-first departure:** no design review was held before code; D1 to D5 were decided by root and need the reviews above.
