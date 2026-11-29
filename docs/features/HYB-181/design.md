---
type: Design
title: Outbox, inbox, webhook security, ERP status reconciliation and job commands for W-34
description: Records what of W-34 already exists after HB-180, HB-239, HB-240 and HB-241, and designs the missing outbox, inbox wiring, source envelope, reconciliation, job commands, worker authority and job retention as seven independently mergeable steps with provisional installation defaults.
status: stable
ticket: HYB-181
updated: 2026-11-30
---

# 1. Facts

Read on 2026-11-29 in the worktree `/private/tmp/hyb181` (branch `feat/HYB-181-outbox`, main `81e76947`). Planning: `docs/planning/v1.16/requirements.md:610-623` (HB-34), `detailed-requirements.md:313-321` (DB-12), `:411-419` (QA-05), `:495-503` (RT-01), `architecture.md:112-120`.

## Already implemented in modules

- **Jobs** (`modules/jobs`, HB-180). `Create` with a sealed manifest (`registry.go:132`), fair `Lease` with fencing tokens (`:217`), `Sweep` (`:262`), `Extend`/`Checkpoint`/`Complete`/`Fail`/`Unknown` (`:301-407`), `Resolve` (`:433`), conditional `Cancel` (`:470`), `Job` and `Transitions` reads (`:509`, `:544`). The six states and the rule are in `types.go:43-54` and `:205-225`. `Policy` (`types.go:84-105`) takes the lease, life, attempts and backoff values and has no defaults.
- **Outbox and inbox** (`modules/events`, HB-239). Dual-controlled event types. `Publish` accepts system actors only and approved types only. Repeats are idempotent by source and id, and a conflicting repeat gets `ErrConflict` (`registry.go:320-345`). `Data` holds only declared identifier fields, which gives the minimal payload (`registry.go:262-277`). `Read` returns `Expired{Resync{Floor, Head}}` below the floor (`registry.go:369`, `types.go:74-85`). `Body` renders CloudEvents 1.0 (`registry.go:418`). The two-phase inbox has `BindSource`/`ApproveSource` (`inbox.go:66`, `:108`), `Receive`, which deduplicates by source+id and orders by source+subject revision (`:212`), `Commit` (`:313`) and `Abandon` (`:333`).
- **Webhook security** (`modules/webhooks`, HB-240/HB-241). Dual-controlled subscriptions with per-subscription cursors over the outbox. Gaps are suspended (`subscriptions.go:155-345`). `Dispatch` (`deliveries.go:129`). `Confirm` rechecks the destination, then the permission, then the signer version, and only then signs (`deliveries.go:246`, `:309`). The signed message binds the workspace, subscription, delivery, source, event id, attempt, key version, time and body digest (`deliveries.go:216-230`). Redirects are allowed only to the subscription's own destination (`:342`). `Report` maps throttled responses to Retry-After, backs off failed and unknown outcomes, and dead-letters (`:370`). Ed25519 keys are published under dual control with a challenge, retired at once and rotated by version (`keys.go:75`, `:117`, `:170`).
- **ERP watch model** (`modules/erpledger`). `Watch{Last, Next, Revision, Retries, Owner}` (`types.go:264-268`). The per-connection `Interval` is bounded to 1 minute–24 hours (`types.go:20-21`, `:164`). A posted document is watched for 30 days (`types.go:34`, `submissions.go:40-48`). `Due` (`submissions.go:236`), `Checked` with outcome timeout or error (`:256`, `types.go:115`), and `Observe` with source `webhook`, `poll` or `result_file`, idempotent by connection and observation id (`observe.go:18`, `:107`). `Resolve` (`observe.go:153`). This covers the DB-12 record of last check, next check, source revision, retries and owner.
- **RT-01, partial.** `modules/hawkeye` keeps `CostOrigin`, `Supersedes` and `CostStatus` for cost statements (`types.go:66-75`; HB-194 `plan.md:19`). No module has a general source envelope with `source_event_id`, `meter_id`, `quantity`, `quality` or `download_ref` (search on 2026-11-29).

## Wired in the server

- `s.jobs` is built only with `cleanupLimits` (`apps/api/server/server.go:381`). The only kind is `bulk_revocation_cleanup`, with the constant policy 30 s / 1 h / 3 / 1 s / 10 s and repeatable tasks (`bulkcleanup.go:14-24`, `:49`). It is drained every second and on wake (`bulkcleanup.go:85-100`, `:198-215`, `clock.go:11-12`). `Resolve`, `Cancel`, `Sweep`, `Unknown` and `Transitions` have no caller. The worker identity is the free string `system:bulk-cleanup`, and `Lease` checks only that it is well formed (`registry.go:225`).
- `s.events` and `s.webhooks` are built (`server.go:359`, `:365-366`) with sample limits: `Sources: 1, Seen: 1, Revisions: 1, InboxRetention: 1h, Retention: 30d` (`integrationseed.go:182-185`) and webhook `Attempts 5, Lease 1m, MaxAge 24h` (`:177-180`). `Publish` is called only by the seed (`integrationseed.go:400`). `Receive`, `BindSource` and `ApproveSource` have no caller. `Confirm` and `Report` are called only by the seed (`integrationseed.go:413`, `:420`).
- The adapters are sample stand-ins. Destinations come from a fixed list (`integrationdeps.go:29-59`). Permits admit only the boot workspace and the sample subscriber (`:68-92`). The redirect adapter `noRedirects` always refuses (`:169-173`). There is no outbound webhook HTTP sender.
- Commands: `Outcome{Accepted, JobID}` (`modules/commands/types.go:179-185`, `execute.go:184-186`, `:434-435`). The accepted producers return business ids (revocation, request, bulk and trust change; `revocations.go:150`, `accessrequests.go:356`, `bulk.go:159`, `trust.go:315`), not `modules/jobs` ids, except bulk, whose id is reused for its cleanup job (`bulkcleanup.go:72`). There is no jobs read route (`boundary.go:20-60`) and no job permission action (`modules/auth/types.go:21-71`; `reprocess_events` exists at `:71`).
- The ERP ledger in the server is seeded only with the `prepare` and `mapping` capabilities, not `get_status` (`financialerpseed.go:29`). Its server interface lacks `Due`, `Checked` and `Observe` (`financialerpprepare.go:14-27`), so nothing is reconciled.
- Installation settings follow the `AccessSetting{Name, Flag, Unit, Default, Min, Max}` pattern (`settings.go:72-110`).
- P02 renders live integration data (`apps/console/src/app/screen-groups/operations.tsx:53`) and shows no job state.

## Truly missing

- the outbox written in the same critical section as the business change, with a relay;
- any production caller of the inbox;
- the ERP webhook and poll paths into `erpledger`;
- the periodic reconciliation driver;
- the RT-01 envelope and the approved result return;
- job commands, permissions, a read route, worker authority, eviction, and installation defaults for the undecided values;
- an outbound HTTP sender with approved-destination and SSRF guards.

Persistence of jobs, events and webhooks does not exist (HB-180/239/240 verification, "persistence").

# 2. Decision

- Reuse the four modules. Add to `modules/jobs` only: worker authority, terminal eviction with tombstones, and a display option for unknown outcomes. Everything else is server wiring or one new small package, `modules/sourceenvelope`. Its name is free: `ls modules` on 2026-11-29.
- **Transactional outbox.** The server keeps a staged outbox. A business change appends its events inside the same `s.domain` critical section that applies the change, so both happen or neither does. A relay loop moves staged entries to `events.Publish`, which is idempotent by source+id. A refusal (capacity, unapproved type) keeps the entry staged and visible as attention, never dropped. This fixes HB-239 residual "a publication refused after a commit loses the event". It is atomic in process only. Durability is out of scope, so a restart loses staged and published entries, as it loses all other state today (stated).
- Jobs are created only by the accepted outcome of a business command, or by a scheduler of a registered kind, never by a generic create command. A kind table fixes for each kind its worker identity, its repeatability, the permission action and the policy source.
- An unknown outcome is resolved only under dual control. One human proposes the resolution with a rationale, and a different human approves it (`Approval`, `gate.CheckApproval`, which refuses API clients and self-approval: `execute.go:290`, `:325`).
- Reconciliation (DB-12) is a job kind whose tasks only read status. A task applies `Observe(source=poll)` or `Checked`. It never prepares, submits or creates a document, so no new invoice can arise (AUD-DB-12).
- Alternatives rejected:
  - A durable broker: `architecture.md:120` makes the DB task table plus outbox the first candidate, and no persistence exists yet.
  - Publishing directly from handlers: this is today's loss mode.
  - A generic `job_create` command: it would let a caller start any kind outside its business checks.

# 3. Provisional defaults

All are recorded for the owner's confirmation. Settings use the existing `AccessSetting` pattern and are read at start. A setting change does not alter a sealed job's `Policy`.

| Decision | Value | Setting or constant | Planning reference |
| --- | --- | --- | --- |
| Lease duration | 30 s (5–600) | setting `job_lease_seconds` | HB-34 "작업 lease"; current `cleanupPolicy` |
| Lease life | 60 min (1–1440) | setting `job_lease_life_minutes` | HB-34; current `cleanupPolicy` |
| Retry budget | 3 attempts (1–10) | setting `job_retry_attempts`; also `Limits.Attempts` max 10 | HB-34 "retry budget" |
| Backoff base / cap | 1 s / 10 s (1–300 / 1–3600, cap ≥ base) | settings `job_backoff_base_seconds`, `job_backoff_cap_seconds` | HB-34 "backoff" |
| Queue delay target | 300 s; exceeding it marks attention in reads only | setting `job_queue_delay_target_seconds` (10–86400) | HB-34 "큐 지연 목표" |
| Terminal job retention | 30 days (1–3650), floor of 100 most recent per workspace | settings `job_terminal_retention_days`, `job_terminal_kept` | HB-34 "실패 보관"; matches outbox 30 d |
| Evicted-id tombstones | kept for job retention + 30 days; recreation refused | constant | HB-34 no duplicate charge |
| Outbox event retention | 30 days (1–3650) | setting `event_retention_days` | HB-34 "이벤트 보존" |
| Inbox dedup window | 72 h (1–720), inferred to exceed common sender retry horizons | setting `event_inbox_retention_hours` | QA-05 duplicates, replays |
| Inbox capacity | sources 16, seen 100000, revisions 100000 per workspace | settings `event_inbox_sources`, `event_inbox_seen`, `event_inbox_revisions` | QA-05 |
| Inbox reservation | 60 s | constant | HB-239 |
| Cancellation boundary | new grants stop at once; open attempts become `unknown`; `cancelled` only when all are accounted for | constant (the only rule without loss or regression) | HB-34 conditional cancel; HB-180 |
| Repeatable tasks | bulk cleanup yes; ERP status read yes; ERP submit or post never; unregistered kinds no | constant per kind | architecture.md:114 |
| Unknown beside running work | shown `waiting` + `outcome_unknown` whenever any task is unknown (QA-05 literal); `when_idle` keeps HB-180 behaviour | setting `job_unknown_display` = `always` | QA-05 "결과불명 waiting+reason" |
| Reconcile round / batch | every 60 s; at most 50 due submissions per connection per round | settings `erp_reconcile_round_seconds` (10–3600), `erp_reconcile_batch` (1–1000) | DB-12 "주기·quota" |
| Reconcile interval for new connections | 1 h, within the existing 1 min–24 h | constant default in connection proposals | DB-12; `erpledger/types.go:20-21` |
| Webhook timing, jitter, tolerance | unchanged: 5 attempts, 1 m–1 h backoff, 24 h max age, 20 % jitter, 5 min tolerance | constants, already recorded | HB-240 provisional |
| Outbox relay batch | 100 per round, every 1 s | constant | inferred |
| Outbox workspaces / events per workspace | 16 (1–1000) / 10000 (100–1000000) | settings `event_workspaces`, `event_capacity`; replace `Workspaces: 2, Events: 1000` (`integrationseed.go:183`) | QA-05; R1 |
| Staged business entries per workspace | 1000 (10–100000); producers that can refuse do so when the limit is full | setting `outbox_staged_max` | R1 |
| Unpublished job-lane backlog | attention only, never refuses | constant | R1 |
| Job change ring | 100000 changes (1000–10000000); a gap is recorded past the floor | setting `job_change_ring` | R2 |
| Per-kind job limits | bulk cleanup: per type 1, per workspace 1, batch 1; ERP status: 4 / 2 / 10 | constant kind table | HB-34 fairness; R-N |
| Tombstones full | eviction stops; jobs are kept and attention is set; `Create` refuses with `ErrLimit`; tombstones go only after their own retention | constant | R-N |
| ERP observation retention / capacity | 90 days (1–3650) / 100000 (100–10000000) | settings `erp_observation_retention_days`, `erp_observations`; replace `Observations: 100` (`financialerpseed.go:23`) | DB-12; R3 |
| ERP status error backoff | `Next` = now + Interval × 2^(Retries−1), capped at 24 h; reset on a successful poll | constant | DB-12; R-N |
| Webhook sender limits | connect 5 s, whole request 10 s, response read at most 64 KiB, 3xx refused | constants | QA-05; R4 |

# 4. Steps

Each step merges on its own, keeps `go test -race ./...` green, and keeps directly maintained files under 1,500 lines. Sizes are estimates.

## Step 1. Job defaults, worker authority, eviction (~700 lines)

- **Files.**
  - `modules/jobs`: `types.go`, `registry.go`, and a new `retention.go`, with tests.
  - `apps/api/server`: `settings.go` (new `jobSettings` list), `bulkcleanup.go` (policy from settings), `clock.go` or `bulkcleanup.go` (the sweep loop calls `Sweep` and `Evict`).
- **Changes.**
  - `Limits.Workers map[string][]string`, fixed at `NewRegistry`, maps each worker to its kinds. `Lease` refuses a worker that is not registered or a kind outside its list with `ErrRejected`.
  - `Limits.UnknownDisplay` takes the value `always` or `when_idle`.
  - A job records `ended` when it becomes terminal. `Evict(now, retention, keep)` removes terminal jobs older than `retention`, beyond the `keep` most recent per workspace. It leaves a tombstone of the key and content digest. `Create` on a tombstone gives `ErrConflict` with a different digest and `ErrRejected` (evicted) with the same one.
- **Invariants.**
  - A non-terminal job is never evicted.
  - A tombstone never lets an id run twice.
  - The tombstone count is bounded by `Limits.Jobs`.
  - With `always`, any unknown task outside a cancellation gives `waiting/outcome_unknown`.
  - Existing HB-180 behaviour holds under `when_idle`.
- **Review conditions.**
  - R2 adds a change cursor.
  - The single `PerType`/`PerWorkspace`/`Batch` limits become `Limits.Kinds map[string]KindLimits{PerType, PerWorkspace, Batch, Workers, Repeatable, Cancellable}`.
  - When tombstones are full, the rule in R-N applies.
- **Refusals.** Unknown worker; worker for another kind; evicted id; settings out of range at start; a change cursor below the floor (`ErrExpired` with the floor).

## Step 2. Transactional outbox and job-state events (~600 lines)

- **Files.** New `apps/api/server/outbox.go` and `outbox_test.go`. `bulkcleanup.go`. `integrationseed.go`, which registers type `job.state_changed` v1 with fields `job_id`, `state`, `reason` under the existing dual-controlled seed path, and takes `EventLimits` from the settings.
- **Changes.**
  - `stageEvent(e)` is callable only while `s.domain` is held. A race-detector test plus an `inDomain` guard check this.
  - The relay runs in `runWorker` and publishes in order per workspace. It removes an entry only after a `Publish` success or an identical repeat.
  - Job events come from the job lane in R1, not from staging inside job transitions.
- **Invariants.**
  - No business change without its staged event, and no staged event without its change.
  - At-least-once delivery to the outbox, deduplicated by source+id.
  - The staged queue is bounded by `outbox_staged_max`. When it is full, a producer that can refuse refuses before it applies its change.
- **Refusals.** Staging without the write lock on `s.domain` (a panic in tests); a type not active in that workspace, refused before the change is applied; an `ErrConflict` on publish, kept as attention and never retried blindly; a full business stage, which refuses only a producer that can refuse, with `dependency_unavailable`.

## Step 3. Job commands, permissions, accepted-outcome wiring, read route (~850 lines)

- **Files.** New `apps/api/server/jobcmds.go`, `jobread.go` and tests. `modules/auth/types.go` gets new actions `cancel_job` and `resolve_job_outcome` and a role mapping; this is a public permission contract, so it needs independent review. `openapi.go`. `boundary.go` gets `GET /api/v1/jobs/{id}`.
- **Commands.**
  - `job_cancel`: mutating, rationale required, requires `cancel_job` and the kind's own action, for example `revoke_access_in_bulk`.
  - `job_resolution_propose`: Author, rationale and the task token required.
  - `job_resolution_approve`: Approval. Then `Resolve(workspace, id, task, token, resolution)`.
  - For a non-repeatable task, `retry` also requires the target's idempotency key to be recorded in the task input. Otherwise it is refused with `retry_not_safe`.
- **Accepted-outcome wiring.** The kind table names, for each accepted command, the job it starts. `Outcome.JobID` is then the `modules/jobs` id, and `result.Job` is readable through the new route. Producers whose id is not a job (revocation, trust) keep returning business ids. The route answers 404 for them, never another workspace's job.
- **Read.** The route returns the state, reason, counts, attention, overdue leases, age against the queue delay target, and the transitions. It is limited to the caller's workspace and needs `view` plus the kind's action.
- **Review conditions.** R-N covers the kind's own action checked in the handler, the read projection, the tokens recorded at proposal and `bulk_revocation_cleanup` not cancellable.
- **Refusals.**
  - another workspace or a missing job: 404 on the read route; `permission_denied` on commands (`execute.go:333-334`);
  - a stale token;
  - a resolution on a task that is not unknown;
  - self-approval;
  - an API client on the approval;
  - an assistant actor;
  - a cancellation of a terminal job, answered as a repeat when the reason is the same and as a conflict otherwise.

## Step 4. Inbox wiring for ERP webhooks (~650 lines)

- **Files.** New `apps/api/server/inbox.go`, `inboxcmds.go` and tests. `financialerpprepare.go` gets the `financialERPLedger` interface plus `Observe`, `Due`, `Checked` and `SubmissionOf`.
- **Source binding commands.** `event_source_bind` (Author, `administer_channels`), `event_source_approve` (Approval, `approve_channels`) and `event_source_unbind` (`stop_channels`).
- **Residual.** Inbound signature verification is not covered. `verified` comes from a stand-in until AR-02 provides connection authentication.
- **Reception.** `receiveERPEvent(workspace, connection, verified, e)` calls `events.Receive`. If accepted, it maps the event to an `erpledger.Observation{Source: webhook, Revision: ObjectRevision}`, applies `Observe` inside `s.domain`, stages the outbox event, then calls `Commit`. On failure it calls `Abandon`. `verified` comes from a `SourceVerifier` interface. The only implementation in this ticket is the sample stand-in, and the inbound HTTP endpoint is out of scope.
- **Invariants.**
  - A duplicate or stale event applies nothing.
  - An out-of-order older revision never overwrites a newer one.
  - The tenant comes from the binding, never from the payload.
  - `Observe` is idempotent by connection and observation id, so a commit lost after the apply is safe.
- **Refusals.** Unverified id; unbound source or wrong connection; conflicting digest; in progress; inbox capacity; workspace mismatch between the binding and the connection.

## Step 5. Periodic ERP status reconciliation, DB-12 (~700 lines)

- **Files.** New `apps/api/server/erpreconcile.go` and tests. `modules/erpledger`: `Polled`, observation retention and the error backoff (R3).
- **Scheduler.** Each round, the kind `erp_status_reconcile` (worker `system:erp-status`, repeatable) reads `Due(workspace, now)`. `Due` is per workspace, not per connection, so the scheduler groups the keys by connection through `SubmissionOf` and keeps only connections that have `get_status`. It creates at most one open job per connection, with id `erp-status-<connection>-<round>` and one task per due key, up to `erp_reconcile_batch`.
- **Worker.** It calls a `StatusReader.Status(workspace, connection, key)` interface outside the domain lock, then rechecks the lease and the connection's workspace under the lock.
  - On a result with the same revision, it calls `Polled` (R3).
  - On a result with a higher revision, it calls `Observe(source=poll)`.
  - On a timeout or error, it calls `Checked`.
  - It stages `erp.submission_observed` when the state changes.
  - The sample `StatusReader` returns `dependency_unavailable`, and the job then shows `failed` with the counts.
- **Manual run.** `erp_status_reconcile_request` (accepted, returns the job id) starts a round for one connection.
- **Invariants.**
  - Reconciliation never calls `Prepare` or `Command`, and never creates a document or an invoice.
  - A webhook and a poll of the same revision apply once.
  - A missed or reordered webhook is repaired at the next check (AUD-DB-12).
  - `Watch.Owner` and `Retries` are recorded.
- **Refusals.** A connection without `get_status`; another workspace's key; an assistant actor; a round already open.

## Step 6. RT-01 source envelope and approved result return (~800 lines)

- **Files.** New package `modules/sourceenvelope` (`types.go`, `envelope.go`, `result.go`, tests). `apps/api/server/sourceresult.go`.
- **Envelope.** It validates the required fields:
  - for every event: `source_id`, `source_event_id`, `schema_version`, `resource_id`, `meter_id`, `event_time`, `period_start`, `period_end`, `quantity`, `unit`, `quality`, `source_revision`;
  - for request or workload events: `request_id`, `attempt_id`, `workload_id`;
  - for cost events: `amount`, `currency`, `cost_origin`, `cost_status`;
  - for corrections: `supersedes_id` and `correction_reason`;
  - the measurement kind: `cumulative`, `interval` or `instant`.
- **Checks.**
  - The quantity and amount are decimal strings, parsed with `packages/primitives/decimal`, never floats.
  - The tenant and scope of the authenticated connection must equal the envelope's.
  - A correction must name a revision the inbox has committed for the same source, must not be already superseded, and must not close a cycle (reusing the HB-194 rule).
- **Result return.** It projects only `invoice_id`, `status` and `download_ref` of documents that are approved and published, rechecked against the current publication permission at read time. It never carries cost or unapproved documents.
  - The source of approved documents is inferred to be the financial document records (`financialdocument*.go`).
  - If no approved document with a download reference exists there, this part is blocked and recorded, not simplified.
- **Review conditions.** R-N records the field cap, the correction store and the blocked lock rules.
- **Refusals.** A missing required field; a tenant mismatch; a wrong correction reference; an unknown measurement kind; a unit mismatch without a declared conversion; a request for a document that is unapproved or outside the caller's permission.

## Step 7. Outbound webhook sender with approved destinations, QA-05 (~650 lines)

- **Files.**
  - New `modules/egress`: the destination registry (R4). Its name is free per `ls modules` on 2026-11-29.
  - New `apps/api/server/webhooksender.go`, `egresscmds.go` and tests.
  - `integrationdeps.go`: `integrationDestinations` reads the registry. `noRedirects` stays, because 3xx is refused.
- **Changes.**
  - The sender sends only after `Confirm`, using the transport rules in R4.
  - It maps 2xx to delivered, 429 with Retry-After to throttled, 3xx and other 4xx to rejected, 5xx to failed, and a timeout after the request was written to unknown.
- **Tests.** They use an injected dialer and resolver, with no real network and no bound port.
- **Refusals.** An unapproved or revoked destination; a resolved blocked address; any 3xx; an oversized or slow response (reported as unknown when the body was sent); an unconfirmed lease.

# 5. Tests

- Per step: table-driven literal tests for each refusal and invariant above, and `-race`. A property test where the step owns an invariant:
  - step 1: eviction never touches non-terminal jobs, and an evicted id never runs again;
  - step 2: business change ⇔ staged event, under random faults on publish;
  - step 4: at most one apply per source+id and per subject revision, under duplicates and reordering;
  - step 5: no new document across random webhook loss and reordering plus polls.
- Mutation runs as in HB-180. Clean the session `GOCACHE` per batch (disk lesson HB-208).
- QA-05 acceptance mapping:
  - Job enum, API and console agree (step 3);
  - unknown outcome shown as waiting (step 1);
  - duplicates, reordering and expired cursors (step 4, plus the existing `Read` `Expired`);
  - forged signatures and replays: outbound covered by the existing `Confirm`; inbound replay covered by the step 4 inbox; inbound signature verification remains a residual (AR-02);
  - destination bypass (step 7);
  - permission withdrawn just before sending (existing `Confirm`, plus `job_cancel` in step 3);
  - 429 (step 7).
- Independent design review before step 1 and change review per step. Steps 3, 5 and 6 touch permissions, tenant boundaries or billing documents, so their reviews are mandatory.

# 6. Out of scope

- Persistence of jobs, the outbox, the inbox and webhooks; durable outbox journalling in the installation data directory (a follow-up ticket, needed before exposure).
- The inbound HTTP endpoint and connection authentication for source events (AR-02).
- A real ERP `get_status` adapter, private key custody, and the key-serving endpoint (HB-241 residual).
- Fairness by customer, source and ERP beyond workspace and kind (HB-34 scale).
- A durable broker.
- Owner screen acceptance. Job state on U03, I02 and P02 needs a separate screen ticket with design review.
- Purging revision records (HB-239 residual) and unique subscription ids after a purge (HB-240 N2).

# 7. Review conditions

The independent design review returned "approve with conditions". Each blocking item and its resolution is below. The affected steps and the defaults rows tagged R1–R4 and R-N have been updated. Facts were re-read on 2026-11-29.

## R1 (B1): an outbox that cannot block a workspace (step 2)

- **Fact.** Types are approved per workspace (`events/registry.go:329-343`). The sample limits are `Workspaces: 2, Events: 1000` (`integrationseed.go:183`). Job transitions from `Lease` sweeps and worker writes cannot be refused (`jobs/registry.go:239-241`, `bulkcleanup.go:91`).
- **Stage only active types.** A new additive read, `events.Active(workspace, type, version) bool`, is checked at stage time. An inactive type refuses the producer before its change is applied, so it can never sit stuck in the stage.
- **Business lane.**
  - Entries are published independently. There is no head-of-line wait.
  - Order is kept only per subject, by `ObjectRevision`. Consumers already tolerate reordering (QA-05).
  - An entry refused for capacity retries with the job backoff values and carries attention. Other entries and other workspaces keep publishing.
  - Only producers that can refuse use this lane: command handlers, before they apply. When `outbox_staged_max` is reached, they refuse with `dependency_unavailable`. This is per-workspace backpressure over a real capacity limit, not one entry blocking everything.
- **Job lane, for producers that cannot refuse.**
  - Job events are never staged. The relay reads `jobs.Changes(since)` (R2) and publishes `job.state_changed` with id `<job>:<revision>`.
  - When the type is inactive or the outbox is full, the lane cursor does not advance. Attention is set and nothing is refused.
  - When the cursor falls below the ring floor, a gap `{from, to}` is recorded and shown as attention, as webhook gaps are. The job read route stays the source of truth.
- **Limits.** `event_workspaces`, `event_capacity` and `outbox_staged_max` are added to the defaults table. The sweep of expired events (`registry.go:306`) frees capacity.
- **Lock.** `stageEvent` asserts the write lock. `s.domain` is a `sync.RWMutex` (`server.go:126`), and a read lock is refused.

## R2 (B2): a job change cursor (step 1)

- **Fact.** `Lease` and `find` sweep every job (`jobs/registry.go:239-241`, `:286`), so a transition can happen inside any call.
- **Change.** `modules/jobs` keeps one monotonic `changeSeq`. Every top-level state or reason change, from any path including the sweeps, appends `Change{Seq, Workspace, Job, State, Reason, Revision, At}` to a ring of `job_change_ring` entries.
- **Read.** `Changes(since uint64, limit int) ([]Change, uint64, error)` returns the changes in order and the head, or `ErrExpired{Floor}` below the floor.
- **Invariants.** `Seq` is strictly increasing. Every state change appears exactly once. Eviction does not remove changes.

## R3 (B3): polls with no change, and observation capacity (step 5)

- **Fact.**
  - A poll of the same revision returns `stale` in `apply` before `polled` runs (`erpledger/observe.go:76-78`, `:107-111`), so `Watch.Next` never moves.
  - Each observation takes a slot (`observe.go:61`). The cap is 100 (`financialerpseed.go:23`), and slots are never freed.
  - `Due` is per workspace (`submissions.go:236`).
- **Change.** A new `erpledger.Polled(workspace, key, revision, state, actor)` is added.
  - For an equal revision and state, it updates `Last` and `Next` and sets `Retries` to 0. It stores no observation and uses no slot.
  - A higher revision is passed to `Observe`.
  - A lower revision, or an equal revision with a different state, is refused as `ErrConflict` and recorded as attention. It is never applied.
- **Checked.** Errors back off as in the defaults table instead of a flat `Interval`.
- **Retention.** `EvictObservations(before)` drops observations older than `erp_observation_retention_days`. This is safe because `apply` already refuses any revision at or below the current one.

## R4 (B4): destination registry and sender transport (step 7)

- **Fact.** A destination is only an id with a state (`webhooks/types.go:122-123`, `deliveries.go:310`).
- **Registry (`modules/egress`).**
  - Each destination holds `{ID, URL, Host, Port, PrivateAllowlist []netip.Prefix, State}`.
  - The URL must be `https` and must not carry user info. The allowlist is empty by default.
  - One human proposes with `administer_channels` and a different human approves with `approve_channels`. Stopping or revoking takes `stop_channels`.
  - Changing the URL or the allowlist is a new proposal. `State` feeds the existing `Destinations` interface.
- **Transport.**
  - `Proxy: nil`, so proxy environment variables are ignored.
  - The host is resolved once per attempt. Each address is unmapped (IPv4-mapped IPv6 becomes IPv4) and checked, and the first allowed one is pinned.
  - The dialer accepts only the pinned address. `TLSClientConfig.ServerName` is the host, so hostname verification stays on.
  - The sender always refuses 3xx: it never follows a redirect and reports it as rejected, matching HB-240.
  - The response is read up to 64 KiB, with a 5 s connect limit and a 10 s total limit.
- **Blocked addresses unless allowlisted.**
  - `0.0.0.0/8`, `127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`;
  - `100.64.0.0/10` (CGNAT), `169.254.0.0/16` (link-local and metadata), `192.0.0.0/24`, `198.18.0.0/15`;
  - multicast and broadcast;
  - `::/128`, `::1/128`, `fc00::/7`, `fe80::/10`, `64:ff9b::/96`;
  - and the unmapped forms of all of these.
  - Metadata addresses (`169.254.169.254`, `fd00:ec2::254`) are blocked even when allowlisted.

## R-N: non-blocking items

- **Step 3.**
  - A command definition carries one action (`execute.go:320`), so the handler checks the kind's own action through the gate on the same answer.
  - Missing or other-workspace targets are answered `permission_denied` by commands (`execute.go:333-334`) and 404 by the read route. Tests assert both codes.
  - The read route never exposes `Token`, `Worker` or `Input`.
  - The client never supplies a token. `job_resolution_propose` records the task token from the registry at proposal. Approval resolves with that recorded token and fails as stale if the task moved on.
  - `bulk_revocation_cleanup` has `Cancellable: false`, and `job_cancel` refuses it with `not_cancellable`.
- **Step 1.**
  - Limits are per kind (defaults table).
  - When tombstones reach `Limits.Jobs`, eviction stops and terminal jobs are kept with attention. `Create` returns `ErrLimit` once the job limit is also reached. A tombstone is never dropped before its retention.
- **Step 6.**
  - `events.Event.Data` is capped at 16 fields (`registry.go:262`), and RT-01 needs about 22. The envelope is therefore stored in `modules/sourceenvelope`, and the inbox carries only source, id, subject and revision for deduplication.
  - Corrections keep their own revision store (`supersedes_id`, then the predecessor), bounded and keyed by workspace and source.
  - The grace period, the calculation and issuance locks, and the late-data rules (`detailed-requirements.md:501`, `:503`) have no lock model in the code. Step 6 validates and stores envelopes but applies none to billing. Those rules are blocked and recorded, not simplified.
- **Added tests.**
  - R1: an inactive type refused before the apply; one capacity-refused entry while later entries and another workspace keep publishing; the job lane under a full outbox with no refusal; a gap past the ring floor; `stageEvent` under a read lock panics.
  - R2: every sweep-caused change is in `Changes`, in order, once.
  - R3: repeated equal polls move `Next` and use no slot; the error backoff values; eviction followed by a replayed old observation applies nothing.
  - R4: each blocked range in v4, v6 and mapped form; rebinding (a second resolution differs, and the pinned address is still used); proxy environment variables set and ignored; a TLS name mismatch refused; 3xx refused; an oversized or slow response.
  - Step 3: a token is never exposed; a proposal followed by a task change is stale; a cleanup cancel is refused.
- The reviewer's own test list was not passed to this author verbatim. The tests above are derived from the conditions as relayed.

## N1 (re-review, 2026-11-29): the job lane does not block across tenants

The job lane reads the global `jobs.Changes(since)` stream, but each change is handled per workspace:

- **Inactive type.** If `job.state_changed` is not active in the change's workspace, the change is skipped and the cursor moves on. No subscription can exist without an approved type (`integrationdeps.go:79`), so nothing deliverable is lost.
- **Full outbox.** If the workspace's outbox is full, the change goes to a bounded per-workspace retry set (`job_lane_retry_max` = 1000 per workspace), and the global cursor moves on. The retry set drains before new changes for that workspace. When the retry set is full, the workspace records a gap with attention. Other workspaces are unaffected.
- **Order.** Ordering is kept per workspace and per job.
- **Tests:**
  - workspace A inactive, workspace B still publishes;
  - workspace A full, workspace B still publishes, and A drains in order once space frees;
  - a full retry set records a gap only for A.

The re-review's non-blocking notes are also adopted:
- `erpledger.Polled` refuses a submission that is no longer watched, as `Checked` does;
- orphan observations replayed after eviction are deduplicated by (submission, revision) and bounded;
- an entry whose type was revoked after staging is moved to a terminal "dropped with attention" state and frees its slot.

# 8. Step 1 implementation

Implemented on 2026-11-29 in branch `feat/HYB-181-step1-jobs`. Each deviation from the text above and its decision:

- **Worker lists.** They are kept in `KindLimits.Workers`, as R-N gives, instead of a separate `Limits.Workers`. The registry derives the worker-to-kinds map at `NewRegistry`. Decision: R-N supersedes step 1's `Limits.Workers`.
- **Ring size.** `job_change_ring` is passed as `Limits.Changes`. Decision: kept.
- **Expired cursor.** `Expired` carries `Floor` and `Head`, as `events.Expired` does, and unwraps to `ErrExpired`. Decision: kept for consistency with `modules/events`.
- **Tombstone bound.** It is per workspace, like `Limits.Jobs`. Decision: kept.
- **Kind refusals.**
  - `Create` refuses an unregistered kind, or a repeatable task in a non-repeatable kind, with `ErrInvalid`.
  - `Cancel` refuses a non-cancellable kind with `ErrRejected`. Step 3 maps this to `not_cancellable` from the kind table.
  - An evicted id with the same content gives `ErrEvicted`, which wraps `ErrRejected`.
  - Decision: kept.
- **`job_terminal_kept` range.** 1–10000 is inferred, because the defaults table gives only the value 100. Start refuses a `bulk_revocation_jobs_kept` above it, so a retained bulk entry never loses its cleanup status. Decision: kept, for the owner's confirmation.
- **ERP status kind.** It is not in the server kind table yet, because it has no producer and its cancellable value is undecided. Decision: step 5 adds it with 4 / 2 / 10.
- **Queue delay target.** `job_queue_delay_target_seconds` is defined and checked at start only. Decision: the step 3 read route consumes it.
- **Change fields.** `Change` uses `Workspace` and `Job`, as R2 names them. Decision: kept.
- **Residual.** No caller outside `modules/jobs` reads `Retention(workspace).Full` (the tombstones-full attention) yet. Decision: the step 3 read route shows it.

# 9. Step 7 implementation

Implemented on 2026-11-29 in `/private/tmp/hyb181g` (branch `feat/HYB-181-step7-egress`).

## What was built

- `modules/egress`: the destination registry and the address policy.
  - The URL must be `https` and must carry no user info.
  - One human proposes and a different human approves. Stopping or revoking takes `stop_channels`.
  - A URL or allowlist change is a new proposal. The approved configuration stays in effect until the new proposal is approved.
  - A stopped destination becomes active again when a new proposal is approved. A revoked destination is terminal.
- `apps/api/server/egresscmds.go` adds four commands:
  - `integrations.destination_propose` (`administer_channels`);
  - `integrations.destination_approve` (`approve_channels`), which refuses any client other than the console, so a human approves;
  - `integrations.destination_stop` and `integrations.destination_revoke` (`stop_channels`).
- `apps/api/server/webhooksender.go` holds the sender and `deliverWebhooks`, which runs Confirm, then the registry target, then the send, then Report.
- The seeded sample destinations are created through propose and approve. `integrationDestinations` reads the registry.

## Address policy after the security review (S1)

- **Allowlistable ranges.** Only `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10` and `fc00::/7` can be allowlisted. Any other prefix is refused when it is proposed.
- **Never permitted, even when allowlisted.** `Permitted` also enforces these ranges.
  - Loopback, unspecified (`0.0.0.0/8`, `::/96`), link-local (`169.254.0.0/16`, `fe80::/10`), multicast and broadcast.
  - `192.0.0.0/24`, `198.18.0.0/15` and `240.0.0.0/4`.
  - `64:ff9b::/96`, `64:ff9b:1::/48`, `2002::/16`, `2001::/32` and `100::/64`.
- **Metadata.** `169.254.169.254` and `fd00:ec2::254` are always refused. This includes `169.254.170.2`, which falls in the link-local range.
- **Normalisation.** Addresses are unmapped and their zone is removed before the check.

## Deviations

- **No scheduled caller.** Nothing calls `deliverWebhooks` on a schedule. The seeded destinations use `.invalid` hosts, so a loop would trigger real DNS lookups. The seed keeps its scripted outcomes.
- **Blocked address.** A resolved address that is blocked is reported as `rejected` and dead-lettered.
- **Oversized response.** A response body over 64 KiB is classified by its status code. The send is marked truncated and logged as `webhook_response_truncated`.
- **Guard-test exemptions.** Both exemptions are limited to `webhooksender.go`:
  - two `context.WithTimeout` calls, for the network deadlines;
  - Confirm and Report, called only from `deliverWebhooks`.
- **Source value.** The destination `source` value changed from `sample_allowlist` to `approved_registry`. The console label was updated. Its Korean and Arabic text is unreviewed. The console sentence that says the destinations are a fixed sample allowlist is now inaccurate and needs a reviewed copy change.

## Review

- **Result.** The independent security review approved step 7 with conditions. S1, rejecting API-client approval, and the extra ranges, truncation and source rename are applied.
- **Residual (QA-05).** Outbound sending is a residual until a scheduled caller of `deliverWebhooks` exists.

# 10. Step 2 implementation

Implemented on 2026-11-29 in branch `feat/HYB-181-step2-outbox`. Each deviation from the text above and its decision:

- **Revocation of a type.** `modules/events` had no way to revoke a type, so the "revoked after staging" case could not arise. An additive `RevokeType(workspace, name, version, actor)` was added beside `Active`. One human may revoke, as `UnbindSource` does; no server command calls it yet. Decision: kept; a revocation command belongs with the event-type commands, not this step.
- **No production business producer.** Steps 4 and 5 are the first callers of `withEvents`. Step 2 provides `stageRoom`, `withEvents` and `stageEvent`, and tests them through a registered test command. Decision: kept.
- **Refusal codes.** A full stage refuses with `dependency_unavailable`. A type that is not active refuses with `prerequisite_failed`, which the design does not name. Decision: kept.
- **Write-lock guard.** `inDomain` panics when `TryRLock` succeeds, so it catches no lock and a read lock. It cannot tell whether the write lock belongs to the caller. The `-race` test covers that case. Decision: kept.
- **Relay batch.** Each round publishes up to 100 business entries per workspace and 100 job changes, so a busy workspace cannot starve the others. Decision: kept.
- **Held entries.** A conflict on publish, and any other permanent refusal such as an undeclared field, keeps the entry held with attention and does not retry it. The entry keeps its slot and holds back its own subject. Capacity refusals and relay faults retry with the job backoff values. Decision: kept, so that nothing is dropped silently.
- **Dropped entries.** A revoked type moves the entry to a terminal `dropped` record and frees the slot. The last 100 records are kept per workspace, and the total is counted. Decision: kept.
- **Job lane.** Each event has source `urn:hybrid-billing:jobs`, id `<job>:<revision>`, subject `<job>` and object revision `<revision>`. `reason` is left out when it is empty, because event data values must not be empty. A conflict or other permanent refusal on a job event is counted as attention and skipped. Per-workspace gaps merge consecutive losses, and at most 100 gaps are kept. An expired cursor records one global gap `{cursor+1, floor-1}`. Decision: kept.
- **`job_lane_retry_max` range.** 10–100000 is inferred, because N1 gives only the value 1000. Decision: kept, for the owner's confirmation.
- **Seed.** `job.state_changed` v1 is approved only in the boot workspace, through the existing dual-controlled seed path. Other workspaces skip the lane until a type is approved there. Decision: kept.
- **Guard tests.** `TestIntegrationActorsAndEffectsAreConfined` now also allows `outbox.go` `relayPublish` to name `events.KindSystem` and call `Publish`. It is the only new exception. The seed and read-shape tests expect the third seeded type. Decision: kept.
- **Residual.** No read route shows outbox or lane attention yet (`outboxStatus`, `jobLane`). Step 3's read route or a later screen ticket consumes them.

## Step 2 review (2026-11-29): approved with conditions before the first producer

These two conditions apply before any production command calls `withEvents`. Steps 4 and 5 add the first producers, so these conditions come first:

- **C1.** A held entry (a publish conflict or refusal) must not permanently use capacity or block its subject. Add a dual-controlled dismiss or redrive, or move held entries to the dropped list with attention, outside capacity. Test: one held entry plus later entries on its subject do not exhaust `outbox_staged_max`.
- **C2.** `events.RevokeType` is exposed only through an audited stop command behind its stop permission. It refuses assistants and is allowed under a trust hold, as a reduction.

The non-blocking notes are open:
- bound the job event id (job id plus `:<revision>`) to the events id length, or test it;
- count skipped job changes per workspace;
- align the job event source name with the design (`hybrid-billing/jobs`).

The `TryRLock` guard is a best-effort, test-time tripwire, not a guarantee.

# 11. Step 6 implementation

Implemented on 2026-11-30 in `/private/tmp/hyb181f` (branch `feat/HYB-181-step6-envelope`). No server file changed.

## What was built

- `modules/sourceenvelope`: `types.go`, `envelope.go` (validation and normalisation), `store.go` (envelope store and correction revision store), with tests.
- **Separate envelope store.** The envelope has 25 fields, beyond the 16-field cap of `events.Event.Data`, so it is stored in its own `Store`, keyed by workspace, then source, then scope and `source_event_id`. The inbox is not changed.
- **Validation.**
  - The 12 common fields, the class (`meter`, `request`, `workload` or `cost`) and the measurement kind (`cumulative`, `interval` or `instant`) are required.
  - `request` and `workload` require `request_id`, `attempt_id` and `workload_id`. `cost` requires `amount`, `currency`, `cost_origin` and `cost_status`. A class field present on another class is refused.
  - `quantity` and `amount` are parsed with `packages/primitives/decimal` and stored in canonical form. Times are RFC 3339 with an offset and are stored in UTC. `period_end` must not precede `period_start`. `source_revision` is an unsigned integer of at most 20 digits.
  - Each refusal names its field (`FieldError`).
- **Tenant boundary.** The connection supplies the workspace, source and scopes. The envelope's workspace, source and scope must equal them. Reads name a scope, which must be one of the connection's scopes; anything else answers `ErrNotFound`. Envelopes, corrections and meters are keyed by scope, so one scope never learns that another scope's id exists. The same id in another scope is a separate envelope, and a correction naming it is `unknown_predecessor`.
- **Duplicates.** The same id with the same canonical digest is a `duplicate`. A different digest is `ErrConflict`.
- **Corrections.** A separate store, bounded by `Limits.Corrections` per source, records predecessor and successor links. A correction must name an envelope stored for the same workspace and source that is not already superseded, must not name itself, must be in the same scope, must keep the class, resource and meter, and must carry a higher `source_revision`. Cycles cannot form, because a correction id must be new. `Revisions` returns the chain, oldest first. The inbox's duplicate window is not used.

## Blocked rules

- **Billing application.** Every stored envelope carries `Application: blocked` with the rules `data_grace_period`, `calculation_lock`, `issuance_lock` and `late_data_after_confirmation` (`detailed-requirements.md:501`, `:503`). `Apply` always refuses with `ErrBlocked` and those rules. No envelope reaches rating, calculation or issuance.
- **Unit conversion.** The first envelope of a meter in a source and scope fixes its unit and measurement kind. A later envelope or correction with another unit is refused with `ErrBlocked` (`unit_conversion`), because no conversion source exists. Another measurement kind is refused as `measurement_kind_mismatch`.

## Approved result return: blocked

- **Fact.** The financial document records (`financialerpprepare.go:31`, `financialdocumentgovernance.go:13-27`) hold only a review state (`pending`, `confirmed` or `revoked`) over a synthetic basis. They carry no `invoice_id`, no publication state and no download reference. `rg download_ref` finds nothing in the code. The server's issuance registry uses a renderer that refuses (`financialissuance.go:38-42`).
- **Decision.** The result return is not built, and `apps/api/server/sourceresult.go` and `result.go` do not exist. No other source was substituted.

## Deviations

- `store.go` replaces `result.go`, which is not built.
- Two envelope fields are added beyond RT-01: `workspace` and `scope`, which carry the tenant and scope that are compared with the connection.
- The class field is inferred. RT-01 names request, workload and cost events but no class field.
- `quality` and `cost_origin` are identifier tokens, because planning gives no value list. `cost_status` reuses `final` and `provisional` from `modules/hawkeye`.
- Fixing a meter's unit and kind on first arrival, and requiring a higher `source_revision` on a correction, are inferred consistency rules. They are recorded for the owner's confirmation.
- Envelopes have no retention. Capacity is bounded by `Limits`, and the values are for step wiring to set.

## Residuals

- The approved result return (RT-01, AUD-RT-01 "미승인문서 … 실리지 않는다") is blocked until a published document with an invoice id and a download reference exists.
- The grace period, the calculation and issuance locks, late data after confirmation, and the unit-conversion source are blocked in planning.
- No caller exists. The inbound endpoint and connection authentication (AR-02), the inbox wiring and the installation limit settings are later work.
- No persistence.
- An independent change review is required (tenant boundary).

## Change review (2026-11-30): approved, two scope fixes applied

- **Existence leak across scopes.** Scope is checked first. A connection without scope x gets the answer it would get if the id did not exist.
- **Meters by scope.** Meters are keyed by scope and meter, so one scope cannot fix another scope's unit or kind.
- Tests: `TestScopesDoNotRevealEachOther` and `TestMetersAreKeyedByScope`.

## Provisional and residual points

- **Result return.** It is a blocked residual: STOP, as recorded above.
- **Inferred items.** The class field, the unit and kind fixed per scope and meter, and the higher `source_revision` on a correction are inferred. They await the owner's confirmation.
- **Negative quantities.** They are accepted, because no planning rule refuses them. The sign rule is still open.
- **Cost permission.** Any read path must apply the cost permission (`view_cost`) before any `View` is exposed, because a cost `View` carries `amount` (AUD-RT-01, 권한밖원가).
- **No retention.** When `Limits` are full, the store refuses with `ErrLimit`.
- **Connection.** The server must build `Connection` (workspace, source and scopes) from the authenticated binding, never from the payload.
- **`cost_origin`.** It is to be aligned with `modules/hawkeye` `CostOrigin` later.

# 12. Step 3 implementation

Implemented on 2026-11-30 in `/private/tmp/hyb181c` (branch `feat/HYB-181-step3-commands`). The step 2 review conditions C1 and C2 and its three notes are in the same change.

## What was built

- **Permissions.** `modules/auth` adds the installation actions `cancel_job` and `resolve_job_outcome`, and `JobRights()`. Like other installation actions, they can be granted only to active human subjects and the console client, and they cannot be delegated. The sample seed grants both to the first two sample administrators, inside the existing `bulk-grants` step.
- **Kind table** (`apps/api/server/jobcmds.go`). For each kind it records the limits, the kind's own action, the accepted command that starts it and whether the task input records the target's idempotency key. The only kind is `bulk_revocation_cleanup`: it uses `revoke_access_in_bulk`, is started by `bulk_revocation.execute`, and is not cancellable.
- **Commands.** Each one is mutating, needs a rationale, refuses any client other than the console and any non-human answer, and checks the kind's own action through the gate on the same answer:
  - `jobs.cancel` on target `job:<id>`, with `cancel_job`. A non-cancellable kind is refused with `not_cancellable`. A repeat with the same reason answers `repeat: true`. A terminal job is refused with `invalid_stage`.
  - `jobs.resolution_propose` on target `job:<id>`, with `resolve_job_outcome`. It takes the fields `task` and `resolution`. It records the task token from the registry, so the client never supplies or sees it. It refuses a task that is not unknown and a second open proposal for the same task. For a task that is not repeatable, `retry` is refused with `retry_not_safe` unless the kind records the idempotency key.
  - `jobs.resolution_approve` on target `job-resolution:<n>`, with `resolve_job_outcome`. The proposer gets `self_approval_denied`. If the task moved on, the approval fails with `approval_stale` and the proposal is closed as stale. If the proposer has lost the right, the proposal is closed.
  - `integrations.event_type_revoke` (C2) on target `event-type:<name>:<version>`, with `stop_channels`. It calls `events.RevokeType` with a human actor, and the module itself refuses assistant and system actors. The call is recorded in the command journal and the log. The integrations read then shows the type as `revoked`, and new subscriptions cannot name it.
- **Trust hold.** `jobs.cancel` and `integrations.event_type_revoke` are allowed, because they stop an effect. Both resolution commands are refused.
- **Read route** `GET /api/v1/jobs/{id}` (`jobread.go`). It admits the caller with the installation read admission and then requires the kind's own action. It is limited to the caller's workspace. Another workspace's job and a missing job both answer 404. It returns:
  - the state, the reason, the cancel reason and whether the kind is cancellable;
  - all six task counts, the unknown tasks and the overdue leases;
  - the creation time, the age and `over_queue_delay_target`;
  - `retention_full`, which resolves step 1's residual;
  - `attention`;
  - the tasks and the transitions.

  It never shows a token, worker, input or checkpoint. The route and the four commands are in the OpenAPI document.
- **Accepted-outcome linking.** `bulk_revocation.execute` returns the cleanup job id as `job_id`, and that id is readable through the route. Accepted producers whose id is not a job get 404 there.
- **C1.** A held entry (a publish conflict or another permanent refusal) now moves to the dropped list with its reason, the same way a revoked type does. It frees its slot and its subject, and it is counted as attention.
  - **Why this option.** A held entry cannot succeed on a redrive. A conflict means a different event with the same source and id is already published. Any other refusal comes from the event content itself.
  - **Why no dismiss.** A dual-controlled dismiss would only decide when the slot is freed. Until then, one bad entry would keep blocking its subject.
  - **What is kept.** The full event stays visible among the last 100 dropped records per workspace, and the dropped total is counted.
- **Step 2 notes.**
  - **Job event id.** `maxJobIDBytes` is 107, so a job id plus `:` plus the longest revision fits the 128-byte event id. A test checks this bound, a longer id being refused, and that bulk ids fit.
  - **Skipped changes.** They are now counted per workspace (`outboxStatus.Skipped`) as well as in total.
  - **Event source.** The job event source is now `hybrid-billing/jobs`, as the design names it.

## Deviations

- **Command names.** The commands are named `jobs.cancel`, `jobs.resolution_propose` and `jobs.resolution_approve` instead of `job_cancel` and so on, to follow the existing `<area>.<verb>` convention.
- **Approval.** Approval does not use `Definition.Approval`. The console always sends `Client: console`, and `execute.go:290` refuses any client on an `Approval` definition. Self-approval and API-client refusal therefore happen in the handler, as `egresscmds.go` does, and `self_approval_denied` is a declared refusal.
- **New codes.** `not_cancellable` and `retry_not_safe` are added to `modules/commands` as declarable handler codes, both 422 with no next action. This is an additive public contract change.
- **Read admission.** The design says `view` plus the kind's action. The installation-kind read admission in this codebase is `administer_installation`, which the bulk reads use, so that is used in place of `view`.
- **Kind-action refusal on the read.** When the caller is admitted but lacks the kind's action, the read answers 403 rather than 404, because the job is in the caller's own workspace.
- **Stand-in kinds.** No production kind is cancellable or non-repeatable yet. Tests use two test-only kinds for those paths.
- **Read gaps.** No route shows outbox or lane attention yet. The resolution proposals have no withdraw command and no read.
- **Proposal store.** Pending resolution proposals are a new proposal store, `job_resolutions`, which is rechecked. The bulk impact counts it, and `TestProposalStoresCoverEveryProposingNamespace` requires it.
- **Guard tests updated.**
  - The trust-hold table now has 219 rows.
  - `grantJobs` is an allowed grant site.
  - `integrations.event_type_revoke` is in the integration command and rights lists.
  - The auth installation-action list now has 16 entries, and the auth separation test includes the job rights.
  - The commands error catalogue now has 21 codes, 15 of them handler codes.
- **Golden snapshots.** The result-authority read snapshots (`resultauthorityreadsgolden_test.go`) changed. Their proposal digests hash the proposer's authorized grants, and the seed now grants the job rights. The new values are recorded.

## Verification

- `go build ./...` and `go vet` on the changed packages.
- `go test -race -count=1` on `modules/jobs`, `modules/events`, `modules/auth`, `modules/gate` and `modules/commands`.
- `go test -count=1 ./apps/api/...`.
- The commands golden OpenAPI document was regenerated. The change is additive: two error codes.
- The independent review that the design requires for a public permission contract has not been done yet.

# 13. Step 4 implementation

Implemented on 2026-11-30 in `/private/tmp/hyb181d` (branch `feat/HYB-181-step4-inbound`). Step 5 is not part of this change. That means no reconciliation driver, no `erpledger.Polled` and no observation retention.

## What was built

- **Source binding commands** (`apps/api/server/inboxcmds.go`). Each one is mutating and needs a rationale. Each refuses any client other than the console and any non-human answer:
  - `integrations.event_source_bind` on target `event-sources`, with `administer_channels`. It takes the fields `source` and `connection`. The connection must exist in the caller's workspace in the ERP ledger, so another workspace's connection is refused as `invalid_request` (`connection`). A repeat by the same proposer answers the existing proposal.
  - `integrations.event_source_approve` on target `event-source:<source>`, with `approve_channels`, not `reprocess_events`. The proposer gets `self_approval_denied`. If the proposer has lost `administer_channels`, the proposal is closed with `requester_lost_right`. The approval rechecks that the connection still exists.
  - `integrations.event_source_unbind` on target `event-source:<source>`, with `stop_channels`.
- **Trust hold.** Unbind is allowed, because it stops an effect. Bind and approve are refused. The hold table has 222 rows.
- **Reception** (`apps/api/server/inbox.go`). `receiveERPEvent(workspace, connection, verified, e)` takes the domain write lock and then follows these steps:
  1. It maps the event to an observation. Anything malformed is refused before the inbox is touched.
  2. It calls `events.Receive`. Duplicates, stale or older revisions, conflicts and events already in progress return their decision and apply nothing.
  3. On acceptance, it rechecks the connection in the binding's workspace.
  4. It applies `erpledger.Observe(source=webhook)` inside step 2's outbox admission. `erp.submission_observed` is staged only for the outcomes `applied` and `diverged`.
  5. It calls `Commit`. Any refusal after the reservation calls `Abandon`.
- **Additive module read.** `events.SourceOf(workspace, source)` returns a copy of the binding.
- **Ledger interface.** `financialERPLedger` gains `Observe`, `Due` and `Checked`. It already had `SubmissionOf`.
- **Settings.** The following settings are added. They replace `Sources: 1, Seen: 1, Revisions: 1, InboxRetention: 1h`. The reservation remains the 60 s constant.
  - `event_inbox_retention_hours`: 72 (1–720);
  - `event_inbox_sources`: 16 (1–10000);
  - `event_inbox_seen`: 100000 (100–10000000);
  - `event_inbox_revisions`: 100000 (100–10000000).
- **Seed.**
  - `erp.submission_observed` v1 (`connection`, `subject`, `state`, `outcome`) is approved in the boot workspace through the dual-controlled seed path.
  - `urn:sample-erp:status` is bound to `synthetic-document-erp` and approved.
  - `urn:sample-erp:pending` is proposed.
- **OpenAPI.** The four commands appear in the catalogue. `x-inbound.erp_status` documents the event shape, the tenant rule, the decisions, the refusal reasons, the staged event and the stand-in.

## Review decisions (2026-11-30)

- **N-b, inactive type.** When `erp.submission_observed` is not active in the workspace, for example after `integrations.event_type_revoke`, the observation is still applied and no event is staged. The webhook is not abandoned. Without an approved type, no subscriber can exist (`integrationdeps.go:79`), so nothing deliverable is lost. A full stage still refuses with `stage_full`.
- **N-c, future endpoint.** The inbound endpoint must take the workspace and connection from the authenticated connection (AR-02), never from the request. It must refuse every event while `SourceVerifier.Mode()` reports `sample_stand_in`.
- **Closing by unbinding (recorded decision).** A lost-right approval closes the proposal through `UnbindSource`, so the binding shows `revoked` without a reason. Follow-up: add a closing reason, such as `requester_lost_right`, to `events.Binding`.
- **Inferred inbound shape (recorded decision).** The type is `erp.submission_status` v1. The data fields are `submission`, `external` and `state` only. The subject rule and the positive integer revision await the owner's confirmation, with the AR-02 connection contract.
- **Trust hold (recorded decision).** Reception is allowed under a hold. It records an external ERP status, never prepares or submits anything, and widens no right.

## Inbound signature verification: RESIDUAL

Inbound signature verification is not covered. `SourceVerifier` has one implementation, `standInVerifier`, with mode `sample_stand_in`. It lists every event id as verified. Every reception reports `Verification: sample_stand_in`, and the OpenAPI `x-inbound` entry carries `x-residual`. The inbox's own refusal of ids outside the verified list is tested. Verification that the sender holds a key is not tested, because none exists. This remains a residual until AR-02 provides connection authentication.

## Deviations

- **Command names.** The commands use the `integrations.` prefix, as `integrations.event_type_revoke` does.
- **Approval checks.** Approval checks the console client, the human answer and self-approval in the handler. It does not use `Definition.Approval`, for the reason given in step 3.
- **Closing a lost-right proposal.** The binding has no close operation. A lost-right proposal is therefore closed by `UnbindSource`. The binding becomes `revoked`, and the reason is in the command result and the log.
- **Inbound contract, inferred.**
  - The event is type `erp.submission_status` v1 with the data fields `submission`, `external` and `state` only.
  - `subject` equals `submission` when present, and `external` otherwise. `object_revision` is a positive integer.
  - A field such as `workspace` is refused, so the tenant can never come from the payload.
- **Observation id.** It is `webhook-` plus 40 hex characters of SHA-256 over the length-prefixed source and event id. It is unique per source and id, and stable when a lost commit is replayed.
- **Staging (review N-a).** `erp.submission_observed` (`connection`, `subject`, `state`, `outcome`) is staged only when the ledger outcome is `applied` or `diverged`. A `stale`, `orphan` or `repeated` outcome stages nothing. Staging goes through `withEventsFrom`, which admits the room before the change and stages only what the apply returns. `withEvents` now calls it.
- **Trust hold.** Reception is allowed under a hold. It records an external observation and widens nothing.
- **Refusals.** There is no endpoint, so refusals are `inboundRefusal{Reason}` tokens rather than HTTP codes.
- **Lost commit.** The result has `Committed: false`. The reservation holds a redelivery as `in_progress` for 60 s. After that, `Observe` returns the stored view, and the relay deduplicates the second staged copy on publish.
- **Guard tests updated.**
  - The trust-hold rows.
  - The integration rights matrix (22 × 12).
  - The integration command set.
  - The seeded-types read shape, and the seed type count in `TestIntegrationSeed` (4).
  - The confinement test, which allows `inbox.go` `inboxActor` to name `events.KindSystem`, so 5 uses are counted.

## Residuals

- Inbound signature verification, described above.
- The inbound HTTP endpoint is out of scope, so `erpWebhook` has no production caller.
- No read or screen shows source bindings.
- ERP observation capacity is unchanged (`Observations: 100` in `financialerpseed.go`). The `erp_observations` and `erp_observation_retention_days` settings and `EvictObservations` belong to step 5 with R3.
- No persistence.
- An independent change review is required, because this step touches a tenant boundary, permissions and a public contract.

## Verification

- `go build ./...` and `go vet ./apps/api/... ./modules/events/`.
- `go test -race -count=1 ./modules/events/ ./modules/erpledger/`.
- `go test -race -count=1` on the new server tests (`TestInbox|TestERPWebhook|TestSource|TestSampleSeedBinds`).
- `go test -count=1 -timeout 40m ./apps/api/...`.

# 14. Step 5 implementation

Implemented on 2026-11-30 in `/private/tmp/hyb181e` (branch `feat/HYB-181-step5-reconcile`).

## What was built

- **`erpledger.Polled`** (R3, `modules/erpledger/poll.go`). For an equal revision and the same last observed state, it sets `Last`, moves `Next` by the connection interval, sets `Retries` to 0 and records `Watch.Revision`. It stores no observation and uses no slot. A lower revision, or an equal revision with a different state, is `ErrConflict`. A higher revision is refused with the new reason `newer_revision`, so the caller passes it to `Observe`. A submission that is no longer watched is refused with `wrong_state`, as `Checked` does. Assistants are refused.
- **Error backoff.** `Checked` sets `Next` to now + Interval × 2^(Retries−1), capped at 24 h. A successful poll resets `Retries` to 0.
- **Observation retention and capacity.** `EvictObservations(before)` drops observation records older than the cutoff and frees their slots. A replayed old observation is then `stale` and applies nothing. The settings `erp_observation_retention_days` (90, 1–3650) and `erp_observations` (100000, 100–10000000) replace `Observations: 100` in the seed. The sweep loop calls the eviction every 30 s.
- **Orphans.** Orphans are deduplicated by connection, key, external reference and revision. Each one keeps its first record. They are bounded by `erp_observations`. A new distinct orphan beyond the bound is refused with `ErrLimit`, and a known one is still accepted.
- **Additive reads.** `Workspaces()` and `ObservationCount(workspace)` were added.
- **Kind `erp_status_reconcile`.** The worker is `system:erp-status`. The limits are 4 / 2 / 10, and the kind is repeatable and not cancellable. The read action is `reprocess_events`, and the kind is marked `scheduled`.
- **Scheduler** (`apps/api/server/erpreconcile.go`). It runs every `erp_reconcile_round_seconds` (60, 10–3600). For each ledger workspace, it reads `Due` and groups the keys by connection through `SubmissionOf`. It keeps only connections that have `get_status`. It creates at most one open job per connection, with id `erp-status-<connection>-<round>`, holding at most `erp_reconcile_batch` (50, 1–1000) tasks.
- **Worker.** It reads `StatusSource.Status` outside the domain lock. Then, under the lock, it rechecks the lease, the connection and the submission. It takes exactly one of these paths:
  - an equal or lower revision goes to `Polled`;
  - a higher revision goes to `Observe(source=poll)` with a deterministic `poll-` id, through `withEventsFrom`, so `erp.submission_observed` is staged only for `applied` or `diverged`;
  - a timeout or error goes to `Checked`.

  A conflict is counted as attention per connection, logged and checked as `error`. The task then fails permanently, and the ledger watch schedules the next read.
- **Read-only.** The worker calls only `SubmissionOf`, `ConnectionOf`, `Polled`, `Observe` and `Checked`. It never calls `Prepare` or `Command`, and it changes no amount or authority.

## Deviations

- **The state after a timeout.** The rule "a single timeout does not move" is applied to the schedule: the first failure waits exactly one interval. The existing rule that a check failure moves `sent` to `unknown` is kept, because existing tests and the resend block depend on it.
- **Orphans have no retention.** They outlive observation eviction, so that a replay after eviction is deduplicated. No dismiss operation exists.
- **No manual run.** `erp_status_reconcile_request` was not built. The kind-table test now exempts scheduled kinds from naming a mutating command.
- **Read action.** `prepare_erp_record` is not an installation action, so the kind uses `reprocess_events`.
- **Cancellable.** This value was undecided, and it is set to false.
- **Long ids.** A connection whose job id would exceed 107 bytes is skipped and counted.

## Review conditions (2026-11-30): approved with two conditions, both applied

- **C-a, behind.** When the ERP reports a revision lower than the recorded one, `Polled` treats it as behind. It sets `Last`, moves `Next` by the normal interval, leaves `Retries` unchanged and applies nothing. The worker counts it per connection (`reconcileView.Behind`), logs `erp_status_behind` and completes the task, without calling `Checked`. Only an equal revision with a different state is still `ErrConflict` and takes the error path. Tests: `TestPolledBehindMovesNextWithoutBackoff` and `TestReconcileBehindIsNotAnError`.
- **C-b, orphans bounded by age.** `EvictObservations` now also evicts orphans older than the cutoff, together with the observations, and frees their deduplication keys. Within the window, a replay with any observation id is deduplicated by connection, key, external reference and revision. After the window, the same orphan is recorded again. Orphans also stay capped by `erp_observations`. Test: `TestOrphansAreDeduplicatedWithinTheWindowAndEvictedByAge`. This replaces the "orphans have no retention" deviation above.

## Residuals

- **DB-12 is not live.** No status source is connected, so no submission is reconciled by polling.
- **No manual-run command.** `erp_status_reconcile_request` does not exist.
- **No ERP status source is connected.** `Server.status` is nil in production, so the scheduler creates no jobs, and `reconcileStatus().Source` is `none`. The sample connection has no `get_status`. Only a test-only synthetic source exists. A real adapter is out of scope (section 6).
- No route shows the reconcile attention or the orphans.
- There is no persistence.
- An independent change review is required, because this step touches a tenant boundary and DB-12.

## Verification

- `go build ./...`, `go vet` and gofmt.
- `go test -race -count=1 ./modules/erpledger ./modules/jobs`.
- `go test -race -run TestReconcile ./apps/api/server`.
- `go test -count=1 -timeout 40m ./apps/api/...`.
