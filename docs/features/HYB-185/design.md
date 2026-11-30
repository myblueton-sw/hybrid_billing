---
type: Design
title: Synthetic first adapter, connection trust, provider profiles and collection operations for W-05
description: Records what of W-05 exists after HB-184, HB-237, HB-182 and HYB-181, and designs a synthetic first adapter behind a structural mode, provider profiles and bindings, call budgets, revision correction, a durable journal, connection authentication and push verification, commands, overlap and retention as ten mergeable steps with provisional installation defaults and the independent review's conditions; the Python join is blocked.
status: draft
ticket: HYB-185
updated: 2026-11-30
---

# 1. Facts

Read on 2026-11-30 in the worktree `/private/tmp/hyb185` (branch `feat/HYB-185-adapter`, main `08dcabd5`). Planning: `docs/planning/v1.16/requirements.md:95-105` (HB-05), `detailed-requirements.md:33-41` (AR-02), `:173-181` (DB-02), `:439-447` (QA-07), `:495-505` (RT-01), `work-breakdown.md:77-84` (W-05), `delivery-plan.md:42` (D07: an adapter and a failure simulator are possible, a support declaration is not), `provider-profiles.md:13-58`. Previous record: `docs/features/HB-184/verification.md`.

## Exists in modules, with no production caller

- **Capability gate and collection ledger** (`modules/connectors`, HB-184). `Declare` (`registry.go:130`), `Permit` (`:158`), `Start` (`:197`), `DeclareManifest`/`ReceivePart` (`:261`, `:308`), `DeclareTotal`/`ReceivePage` (`:352`, `:380`), `Throttled` (`:425`), `AccessLost`/`Resume` (`:444`, `:467`), `SourceChanged` (`:490`), `Abandon` (`:503`), `Complete` (`:584`), `Adopt` (`:612`), `Retire` (`:634`), `Collection`/`Effective` (`:674`, `:683`). Support is `verified|limited|unsupported` and only `verified` proceeds (`types.go:84-117`); evidence is a bare ID (`types.go:98`). `Subject` includes `ConnectionID` and an opaque `PeriodID` (`types.go:145-156`). Capabilities are installation-wide, collections per workspace. `grep` finds no importer of `modules/connectors` outside the package.
- **Connection trust** (`modules/trust`, HB-237). Two-person `ProposeConnection`/`ApproveConnection` with pinned fingerprints and endpoints (`registry.go:208`, `:260`), `Admit` of a presented fingerprint, workspace and endpoint (`:374`), Ed25519 keys with `NotBefore/NotAfter` (`push.go:80-170`), `Verify` of a signed push with skew, replay store and body-free quarantine (`push.go:226-275`), destinations checked on dialled address and redirects (`destination.go:271`, `:293`). No importer outside the package; the server's `s.trust` is `trustchange` (`server.go:181`). HB-237 residual: TLS termination and chain validation are not built.
- **Source envelope** (`modules/sourceenvelope`, HYB-181 step 6). `Submit(Connection{ID, Workspace, Source, Scopes}, Envelope)` checks the RT-01 fields, tenant, source and scope (`store.go:72-125`), stores corrections; `Apply` always returns `Blocked` on data grace, calculation lock, issuance lock and late data (`store.go:242`, `types.go:64`). Not constructed in the server.
- **Onboarding roles** (`modules/onboarding`, HB-182): `setup`, `export_writer`, `collector_reader` (`types.go:115-117`), runs and readiness. No server caller.
- **ERP adapter precedent** (`modules/erpadapters`, HB-227): evidence levels `declared|simulated|sandbox|production` (`types.go:32-35`, `:68`) with actor, time and revocation (`:126-140`).
- **Intake** (`modules/intake`, HB-186): staged artifacts and immutable manifests keyed by `Subject{WorkspaceID, Provider, Scope, Period}` (`types.go:48-57`); `Spec.Collection` is an optional free ID (`types.go:116`, `registry.go:133`). Used by the candidate source path (`apps/api/server/candidatesource.go:180`, `:242`, location `synthetic-memory`).

## Wired in the server

- Inbox: `erpWebhook` calls `s.inbound.Verified` and then `receiveERPEvent` (`inbox.go:142-216`). `s.inbound` is always `standInVerifier{}` (`server.go:300`), mode `sample_stand_in` (`inbox.go:42-48`); `erpWebhook` has no caller and there is no inbound HTTP endpoint. Source binding commands `event_source_bind|approve|unbind` use `administer_channels|approve_channels|stop_channels` (`inboxcmds.go:15-25`, `:167-177`).
- Egress registry built with sample limits (`server.go:376`, `integrationdeps.go:30-59`); the webhook sender pins dialled addresses and refuses redirects (`webhooksender.go:61-112`). The server serves no TLS listener (`grep ServeTLS`: none).
- Jobs: kind table `jobKindTable` (`jobcmds.go:39`), limits from it (`bulkcleanup.go:22-35`). Settings: `AccessSetting{Name, Flag, Unit, Default, Min, Max}` (`settings.go:114-126`); integers only.
- Durable file ledgers exist for access decisions (`modules/decisionledger`, opened in `ledger.go:52` under `s.cfg.Data`).

## Python import path

`modules/focus_import` (HB-27, Postgres schema `hb_focus`): `configure_connection`, `register`, `collect`, `confirm`, `publish` and `query` (`collection.py:40-202`) with its own deliveries, manifests and `source_revision` (`collection.py:134`). Go reaches it only through the read proxy for six reader paths, including `/api/focus-collection-status` on `127.0.0.1:8810` (`readers.go:27-39`, `:73`). Nothing records a Python delivery in `modules/connectors`, so one period can be counted from both paths (HB-184 limit). No Go-workspace-to-Python-tenant mapping was found (inferred from the absence of any `tenant` handling in `readers.go`).

## Conflicts found

- **Planning** names `supported / limited / unsupported / unverified` (`provider-profiles.md:51`). **Code** has `verified`, and treats `unverified` as "not declared" (`Unknown`).
- D07 forbids claiming support, but the gate lets only `verified` proceed. As it stands, a synthetic adapter could not run without a false `verified`.
- `permitted()` admits only `Allowed` at the collection's capability revision (`registry.go:170-173`). It gates `Resume` (`:482`) and `Complete` (`:596`). `CollectionView.Completion` is an installation-wide counter (`registry.go:600-601`, `types.go:287`).
- The Python collection status declares itself `financial_authority: False`, `upstream_completeness: unverified` and `original_availability: not-checked` (`collection_status.py:85-92`). D05 forbids fixing an operational key for export overlap (`delivery-plan.md:40`).

# 2. Decision

- Reuse `connectors`, `trust`, `sourceenvelope`, `intake`, `jobs`, `egress` and the inbox. Add one new package, `modules/sourcesim`, which is the synthetic provider. Its name is free (`ls modules` on 2026-11-30).
- **Synthetic is a structural mode, never verification.**
  - Add the state `Simulated` and the mode `synthetic`. They are admitted only for fixture digests registered with the registry when it is built.
  - `Verified` is switched off when the registry is built.
  - Synthetic collections are never countable on any billing path.
  - A real provider can only be `limited` or `unsupported` (D07).
- **The connection comes from an approved binding, not from the caller.** `Start` takes the condition, subject and mode from a binding. The binding references an approved trust connection. This replaces the HB-184 rule "whatever the caller states".
- **Subject.** It is keyed by provider, source account, scope, operation, kind and a half-open period. The connection is recorded on each collection but is not in the subject (default).
- **Overlap.** HB-05 decides only one thing: the parent payer's original is collected once and attribution is derived from it. Every other overlap is D05. Such overlaps are detected and not counted.
- **Python join.** It is blocked; see section 7.
- **Alternatives rejected:**
  - Declaring the synthetic adapter `verified`: this breaks D07.
  - Allowing any `synthetic-*` id: any caller could then name one.
  - Recording Python deliveries as completed `source_listed` collections: Python states that it has no financial authority.

# 3. Provisional defaults

All are recorded for the owner's confirmation. Integer settings use `AccessSetting` and are read at start. String values are config flags.

| Decision | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| First provider | `synthetic-cloud`, adapter `sourcesim-v1`, an embedded fixture simulator | constant | HB-184 undecided; D07 |
| What counts as verification | simulated evidence equal to the embedded fixture SHA-256, with verifier `system:sourcesim`. No real verification: `AllowVerified=false` | constant | D07; `provider-profiles.md:54` |
| Evidence validity | 90 days (1–3650); expiry answers `expired` | setting `connector_evidence_validity_days` | provider-profiles "진단 유효기간" |
| Source revision per provider | synthetic: the fixture's integer `revision`. Real: `undecided`, and `Start` is refused | constant per profile | HB-184 undecided |
| Invoice API and file paths | synthetic: `modules/sourcesim/fixtures/<scope>/<period>/{manifest.json,cost-<n>.jsonl,invoice-<n>.json}`. Real: blocked | constant | HB-05-D |
| Call limits | 60 calls/min (1–6000); 2 concurrent calls (1–64) per provider and workspace; 10000 calls per collection lineage (10–1000000), journaled; wait cap 900 s (1–86400) | settings `connector_calls_per_minute`, `connector_concurrency`, `connector_collection_call_budget`, `connector_max_wait_seconds` | HB-05 대량 처리 |
| Count stale / withdrawn | no | settings `connector_count_stale`, `connector_count_withdrawn` = 0 (0–1) | HB-184 undecided |
| Count conflicted | never; no setting is offered | constant (D05) | D05 |
| Count synthetic | never | constant | D07 |
| Connection in the subject | no | flag `--connector-subject-key=source` (alternative: `connection`). It is fixed once the journal holds a collection, and a changed value refuses to start | HB-184 undecided |
| Parent covers member | the parent original counts. A member export stands `covered` only for the same provider and `Kind`, within that member's membership period. Attribution is derived from the parent's parts | constant | HB-05; `provider-profiles.md:30` |
| Containing period / partial overlap | both stand `overlapping`; neither counts until one is retired | constant (D05) | D05 |
| Revision correction | two persons and a rationale; not below the highest completed revision | constant | HB-184 limit |
| Validation repeats | 3 per configuration hash per day (1–20) | setting `connector_validate_attempts` | AUD-DB-02 |
| Push skew / key life | 300 s (1–3600) / 365 days (1–3650) | settings `connector_push_skew_seconds`, `connector_key_life_days` | AR-02 "설정 계약" |
| Inbound listener | disabled. It starts only when address, server certificate, server key and client CA are all set | flags `--connector-inbound-address`, `--connector-tls-cert`, `--connector-tls-key`, `--connector-client-ca` | AR-02 |
| Ledger capacity | capabilities 1000; collections 10000 per workspace; parts 10000; pages 100000; 16 GiB and 100 M rows per part | settings `connector_capabilities`, `connector_collections`, `connector_parts`, `connector_pages`; bytes and rows constant | HB-184 `Limits` |
| Envelope decimal profile | `connector-envelope`: 18 integer digits, scale 9, 40 intermediate digits | constant | inferred (HYB-185 step 4) |
| Connector journal bound | 256 MiB (1–4096) | setting `connector_journal_max_mib` | HYB-185 step 6 |
| Source trust capacities | 1000 workspaces, 100 connections, 4 endpoints, 4 keys, 100 destinations, 100000 replay ids, 1000 ids per push, 10000 quarantined, 16 MiB per push | constants | HYB-185 step 7 (inferred) |
| Collection retention | 3650 days (30–36500). Effective, held and manifest-referenced collections are never evicted. Tombstones keep id and digest | setting `connector_collection_retention_days` | retention-access.md:73 |

# 4. Review conditions

The independent design review returned these results:

- **Approved with conditions:** steps 1–4 and 6 (old numbering).
- **Corrections and re-review needed:** step 5 (overlap) and step 8 (AR-02).
- **Rejected:** step 9 (the Python join).

Each condition below is written into the steps. Steps 7 (AR-02) and 9 (overlap) must pass re-review of this revision before they start.

- **B1, synthetic gate (step 1–2).**
  - Exact admission rule: `permitted(c)` is `answer == Allowed && rev == c.capability && c.mode == provider`, or `answer == Simulated && rev == c.capability && c.mode == synthetic && simulators[c.provider] == c.evidenceDigest`. The same predicate is used in `Start`, `Resume` and `Complete`. `Allowed` is not widened.
  - `Subject.Provider` is added in step 2.
  - `Mode` is a field on `CollectionView` and `EffectiveView`. `Countable` is false for `synthetic` regardless of any setting.
  - `NewRegistry(Config{Simulators map[provider]digest, AllowVerified bool})`. The server passes `sourcesim.Fixture()` and the constant `false`.
- **B2, overlap (step 9).**
  - Period containment and partial overlap become `overlapping` and are not counted (D05).
  - Parent/member coverage needs the member's membership period and the same `Kind` and provider.
- **B3, Python join.** Blocked on D05 and D07, and not redesigned. A non-countable observation would still need a stable key that matches a Python delivery to a provider scope, and that key is D05.
- **B4, AR-02 (step 7).** The verifier interface changes; there is a verifier per workspace; the workspace comes from the path; server certificate and key flags are added; the binding references an approved trust connection.
- **Also:**
  - `Completion` is counted per workspace.
  - The synthetic mode is bound to the connector binding and is immutable, because `Envelope` has no mode field.
  - The subject key is a flag, not an `AccessSetting`.
  - Counting a conflicted collection is not offered.

# 5. Steps

Each step merges on its own, keeps `go test -race ./...` green, keeps files under 1,500 lines, and records its review in `docs/features/HYB-185/review.md`. Sizes are estimates. `registry.go` (720 lines) is split in step 1.

## Step 1. Evidence, simulated mode and the Verified switch (~650 lines; financial and security review)

- **Files.** `modules/connectors`: new `capability.go` (moved from `registry.go:126-175`), `types.go`, tests.
- **Changes.**
  - `Evidence{Level, Reference, Verifier, ProductVersion, CheckedAt, ValidUntil}`.
  - `Support` gains `Simulated`; `Answer` gains `simulated` and `expired`.
  - `Config{Simulators, AllowVerified}` is fixed in `NewRegistry`.
  - `Declare(Simulated)` needs a provider in `Simulators`, a `Reference` equal to its digest and verifier `system:sourcesim`.
  - `Declare(Verified)` with `AllowVerified=false` gives `ErrRejected` (`verification_disabled`).
  - `permitted` follows B1. `Start` stores the collection's mode and evidence digest.
  - `Completion` becomes a per-workspace counter.
- **Invariants.**
  - Without `AllowVerified`, nothing answers `allowed`.
  - Simulated is never `allowed`.
  - A synthetic collection never completes under a provider capability, nor the reverse.
  - Expiry blocks `Resume` and `Complete` like a re-declaration.
- **Refusals.** A digest or verifier mismatch; a provider not registered as a simulator; validity past or over the setting; the clock going back.

## Step 2. Subject, provider profiles and connection binding, DB-02 (~850 lines; tenant and financial review)

- **Files.** New `modules/connectors/profiles.go` and `bindings.go`, `types.go`, tests.
- **Subject.** `Subject{WorkspaceID, Provider, SourceAccount, ScopeID, Operation, Kind, PeriodStart, PeriodEnd}` (half-open, RFC 3339), with `ConnectionID` kept on the collection. The subject key follows the flag. Synthetic and real providers therefore never share a subject.
- **Profile.** It holds the ProfileEvidence fields (`provider-profiles.md:24`), the revision rule and the alternative path. Role vocabularies are constants from `provider-profiles.md:30-36`, marked "as of planning, not re-verified". None of them can be activated.
- **Binding.** `Binding{Connection, TrustConnection, Provider, Mode, Profile, Condition, SourceAccount, Scopes, Members[{Scope, From, To}], From, To}`.
  - `Mode` is immutable.
  - A provider-mode binding requires `TrustConnection` to be an approved `modules/trust` connection in the same workspace. That check is wired in step 7; until then only synthetic bindings, which need no trust connection, are accepted.
  - `Start` derives condition, subject and mode from the binding, and refuses a period outside the relationship, a wrong role or a wrong source kind with `limited` or `unsupported` and the alternative path.
  - Validation results are cached per configuration hash (AUD-DB-02).
- **Refusals.**
  - a second provider on one connection;
  - another workspace;
  - members outside the parent or with no membership period;
  - a root or broad administrator credential (a deny list);
  - revision rule `undecided`;
  - a retired binding.

## Step 3. Adapter interface and the synthetic provider (~850 lines; security review)

- **Files.** New `modules/connectors/adapter.go`, which defines `Adapter` with `Discover`, `ValidateConnection`, `FetchCosts`, `FetchInvoices` and `Checkpoint`. New `modules/sourcesim` (`sim.go`, `faults.go`, `fixtures/`, tests).
- **Simulator.**
  - It reads embedded fixtures for parent `synthetic-payer` with members `synthetic-member-a` and `synthetic-member-b` (each with a membership period), over two months, with one invoice per month.
  - `Fixture()` returns the digest.
  - A `FaultPlan` injects: a missing or corrupt part, a repeated page, a loop, 429, a withdrawn permission, a changed source, a revision reported too high, and a member export.
  - It imports no `net` package and has no dialer.
- **Envelopes.** Rows map to `sourceenvelope.Envelope{Class: cost, CostOrigin: "synthetic", Quality: "synthetic"}`. These values are inferred, because no enumeration exists (`envelope.go:104`). The synthetic mode is read from the binding, never from the envelope.
- **Refusals.** An unknown scope or period gives `unsupported` with an alternative. The server builds the simulator only with an empty fault plan.

## Step 4. Collection runner, call budgets and envelopes (~800 lines; financial and tenant review)

- **Files.** New `apps/api/server/collector.go`, `collectorlimits.go`, `connectorsettings.go` and tests. `server.go` builds `s.connectors` (with the B1 config), `s.envelopes` and `s.collector`. `jobcmds.go` adds kind `connector_collect` with worker `system:collector`, not repeatable.
- **Runner.**
  - `Permit` and `Start` run under `s.domain`. The adapter runs outside the lock, through a per-(workspace, provider) semaphore and a token bucket.
  - Before each report, under the lock, it re-checks the permit revision and that the binding is not retired.
  - 429 gives `Throttled`.
  - When the lineage budget is spent it calls `Abandon(limit_reached)`.
  - Rows go to `s.envelopes.Submit` with the binding's connection, workspace and scopes.
  - `Complete` happens only after every envelope is stored or is a duplicate; otherwise gap `envelopes_unstored`.
- **Invariants.**
  - No call exceeds the budget or the concurrency limit.
  - The tenant comes only from the binding.
  - A binding retired mid-run gives `Abandon(binding_retired)`, a new reason.
- **Refusals.** An unbound or retired connection; an expired capability; another workspace; an assistant actor.

## Step 5. Operator correction of a revision reported too high (~350 lines; financial review)

- **Files.** `modules/connectors`: new `correction.go` and tests.
- **Changes.** `ProposeRevisionCorrection(subject, from, to, rationale, actor)` and `ApproveRevisionCorrection(..., approver)` lower the known revision. Superseded collections stay superseded. Both actors are recorded and shown in `Effective`.
- **Refusals.**
  - `to` below the highest completed revision;
  - `from` that is not the current revision;
  - self-approval;
  - a non-human or assistant actor;
  - a correction that is still open.

## Step 6. Durable connector and trust journal (~750 lines; financial and security review)

- **Files.** New `apps/api/server/connectorjournal.go` and tests. Small `Restore` entry points in `modules/connectors` and `modules/trust`.
- **Journaled:**
  - capability declarations;
  - bindings and their retirement;
  - proposals and approvals of adoption, retirement and revision correction;
  - call budget consumed per collection lineage;
  - record kinds that step 7 fills: trust connections, keys, replay-store entries until their skew window passes, and workspace verifier selection.
- **Restart.** The journal is in the installation data directory and replays at start before any command is admitted. Running collections are not journaled; the runner restarts them as a new collection in the same lineage, with the consumed budget.
- **Inferred.** Reusing the `decisionledger` file format must be checked; otherwise a sibling append-only file is used, with the same size bound and corruption refusal.
- **Refusals.** A corrupt or truncated journal stops start-up with `ErrConfig`; a changed subject-key flag refuses to start.

## Step 7. Connection authentication, tenant binding, endpoints and push, AR-02 (~900 lines; security and tenant review; re-review required)

- **Files.** New `apps/api/server/sourcetrust.go`, `sourcepush.go` and `sourcetrustcmds.go`, with tests. `inbox.go` and `server.go`.
- **Interface.** `SourceVerifier` becomes `Verify(in Inbound) (Admitted, error)` with:
  - `Inbound{PathWorkspace, Endpoint, PeerFingerprint, Push trust.Push, Event events.Event}`;
  - `Admitted{Workspace, Connection, EventIDs}`.
  - `erpWebhook` and the source push take workspace and connection only from `Admitted`.
- **Per workspace.** `s.verifiers map[workspace]SourceVerifier` is journaled. A workspace with an approved trust connection uses `trustVerifier`. The stand-in remains only for the sample workspace with no trust connection, and the push endpoint refuses it (N-c).
- **Admit.** `Presented.Workspace` is the `{workspace}` segment of `POST /api/v1/sources/{workspace}/push`. `Endpoint` is the fixed endpoint ID `sources.push`, because `trust.validID` accepts only `[A-Za-z0-9._:-]` and refuses a path (re-review). A positive test admits a correctly signed push. And `Fingerprint` is the SHA-256 of the verified peer leaf certificate. `Admit` refuses a fingerprint that is not pinned in that workspace. `Verify` then checks signature, key version, time and event ids.
- **Binding.** The workspace, source and scope of the push must equal the connector binding, which references this trust connection. Only then do the inbox or the envelope store see the push.
- **TLS.** The listener uses `tls.RequireAndVerifyClientCert` with the client CA and the server certificate and key. Tests use handlers with a test CA and a synthetic `r.TLS`, and bind no port.
- **Outbound.** Future adapters dial only through `CheckAddress` and `CheckRedirect`.
- **Commands.** `source_connection_propose|approve|revoke` and `source_key_add|approve|retire`, two-person.
- **Refusals.**
  - another certificate;
  - a mismatch between the path workspace and the pinned workspace;
  - a tenant mismatch with the binding;
  - a forged, expired, stale or replayed push, including one replayed after a restart;
  - an unapproved endpoint;
  - a forbidden address, metadata address or redirect;
  - the stand-in on the endpoint.

## Step 8. Commands, permissions and reads (~900 lines; tenant, security and public-contract review)

- **Files.** New `apps/api/server/connectorcmds.go`, `connectorread.go` and tests. `modules/auth/types.go` gets new actions `administer_connectors`, `operate_collections` and `approve_collection_counting`, with the role mapping. Also `openapi.go` and `boundary.go`.
- **Commands.**
  - `connector_capability_declare`: simulated with a registered digest, limited or unsupported. `verified` gives `provider_verification_blocked`.
  - `connector_binding_propose|approve|retire`.
  - `collection_run`: accepted; returns the job id.
  - `collection_resume|abandon`.
  - `collection_adopt_propose|approve` and `collection_retire_propose|approve`.
  - `source_revision_correct_propose|approve`.
- **Reads.** `GET /api/v1/collections/{id}` and `GET /api/v1/collection-subjects?...`. Both are workspace-scoped, return 404 for another workspace, and carry `mode` and `countable`. Until step 9's coverage refusal exists, `countable` is false for every collection (re-review).
- **Refusals.** Self-approval; an API client on an approval; an assistant actor; a stale proposal; another workspace, refused as `permission_denied`.

## Step 9. Overlap and parent attribution (~650 lines; financial review; re-review required)

- **Files.** New `modules/connectors/overlap.go` and tests.
- **Coverage.** A completed parent collection covers a member subject only when all of these hold: the same provider, the same `Kind`, the member listed in the parent's binding, and the period within that member's membership period. The member then stands `covered`, and `Adopt` of it is refused. `Attribution(member)` returns the parent's parts tagged with that member.
- **Other overlap.** Containing periods, partial overlap and two source accounts claiming one scope all give `overlapping` on every side. `Effective.Countable` is false for all of them until one is retired (D05).
- **Countable.** `Countable` is false for synthetic, conflicted, `overlapping` and `covered` collections, and for stale or withdrawn ones unless the setting allows.
- **Invariant.** This is a property test. Per source account, kind and instant, at most one collection's rows count, and none in synthetic mode.

## Step 10. Retention (~450 lines; financial review)

- **Files.** New `modules/connectors/retention.go`, the journal record kinds, and tests.
- **Eviction.** `Evict(now, retention)` removes final collections older than the retention. It never removes an effective collection, one referenced by `intake.Spec.Collection`, or one under a hold. Each removal leaves a journaled tombstone, and reuse of a tombstoned id is refused.

# 6. Tests

- **Literal tests.** One per refusal above, run against a second workspace that exists. Every setting at its minimum and maximum and out of range.
- **Reviewer additions.**
  - A synthetic subject and a real subject of the same scope stay apart (step 2).
  - With `AllowVerified=false`, no production path reaches `Verified` or `allowed`: every server constructor and command is checked (steps 1 and 8).
  - `Countable` is false for synthetic collections on every read and every billing projection (steps 1 and 9).
  - `Completion` does not leak across workspaces (step 1).
  - A binding retired mid-run is caught (step 4).
  - The call budget holds across a restart (step 6).
  - A replay after a restart is refused (steps 6 and 7).
  - A mismatch between the `Admit` path workspace and the pinned workspace is refused (step 7).
- **Property tests.** Extensions of the HB-184 model, with fixed seeds:
  - the B1 predicate;
  - no double count under parent, member and period overlap;
  - corrections never going below a completion.
- **Synthetic fault scenarios.** The HB-05 injections run end to end through the runner against `sourcesim`. They are recorded as synthetic, not as HB-05 acceptance.
- **AR-02 negatives.** Wrong certificate, wrong tenant, forged, expired, replayed, metadata address, forbidden redirect.
- **Mutation runs.** One per step on the new files, cleaning GOCACHE per batch.
- **Not tested.** Any real provider, real certificate authority, network or quota.

# 7. Out of scope and blocked

- **Blocked on D07.**
  - Real provider adapters and verification, and `AllowVerified=true`.
  - Real invoice APIs, file paths, revision rules and quotas.
  - The TokenMeter and HawkEye full export contract (HB-05-D).
  - HB-05 acceptance, BILL01, COM01, PO07 and FD03 stay NOT_RUN.
- **Blocked on D05.**
  - Which overlapping export, containing period or partial period counts.
  - Counting conflicted collections.
- **Blocked on D05 and D07: the Python join.**
  - The Python status declares no financial authority, unverified completeness and an unchecked original (`collection_status.py:85-92`).
  - Matching a delivery to a provider scope needs a stable key, which is D05.
  - The HB-184 limit "nothing may read both for one period" remains an operating rule.
- **Blocked on RT-01 rules.** Envelope application (`sourceenvelope.Apply`). The result return stays with HYB-181. Also blocked until the envelope store is durable: after a restart, an effective collection has no stored envelopes (step 6).
- **Blocked on D06.** The final retention policy and deletion of raw originals.
- **Out of scope.**
  - Screens S01, S02, S03 and P02.
  - QA-02 final evidence.
  - QA-07 role wiring (HB-182).
  - Certificate issuance and rotation.
  - Deployment.
- **Unchanged HB-184 limits.**
  - A believed wrong page that never repeats.
  - A contradiction after completion, recorded nowhere.
  - Two honest identical pages ending a collection as `inconsistent`.

# 8. Step 1 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185a` (branch `feat/HYB-185-step1-evidence`, main `b04090a7`). Not committed; the financial and security review of this step is still open.

## Files

- `modules/connectors/capability.go` (new, 99 lines): `keyOf`, `Declare`, `permit`, `Permit`, `key` and `permitted`, moved from `registry.go:126-175`, and the evidence refusals.
- `modules/connectors/types.go` (444 lines): `Evidence`, `Level`, `Simulated`, `AnswerSimulated`, `Expired`, `Mode`, `Config`, `Refusal` and the refusal reasons.
- `modules/connectors/registry.go` (705 lines): `NewRegistry` with `Config`, the mode on bindings, subjects and views, and `Completion` per workspace.
- Tests: `evidence_test.go` (new, 299 lines), `admission_property_test.go` (new, 239 lines), `registry_test.go` (1025 lines) and `property_test.go` (664 lines). The existing tests build the registry with `AllowVerified=true`, so the HB-184 behaviour remains tested.

## As designed

- `permitted(c)` is the B1 predicate: `Allowed`, the same revision and mode `provider`; or `simulated`, the same revision, mode `synthetic` and `Simulators[provider]` equal to the evidence digest stored at `Start`. `Start`, `Resume` and `Complete` use it. `Allowed` is not widened.
- `Declare(Verified)` with `AllowVerified=false` is refused with `verification_disabled`. `Declare(Simulated)` needs a registered provider (`simulator_unregistered`), a `Reference` equal to its digest (`digest_mismatch`) and verifier `system:sourcesim` (`verifier_mismatch`).
- Evidence whose validity has passed is refused (`evidence_expired`), as is a validity longer than the setting (`validity_exceeded`). Once `ValidUntil` passes, the answer is `expired`. That blocks `Start`, `Resume` and `Complete`. A renewal is a new revision, so it does not unblock a running collection.
- `CollectionView.Mode`, `EffectiveView.Mode` and `EffectiveView.Countable` exist, and `Countable` is false for `synthetic`.
- `Completion` is counted per workspace.
- The `Simulators` map is copied when the registry is built.

## Deviations and inferences

- **Signature.** The signature is `NewRegistry(limits, clock, Config)`, which keeps `Limits` and the clock as they were. `Config` also has `Validity`, which is the setting `connector_evidence_validity_days` as a duration. It is bounded to 1–3650 days, and the module needs it for `validity_exceeded`.
- **Mode.** `Spec.Mode` is stated by the caller until step 2 derives it from the binding. The per-connection binding now records the provider and the mode, and another mode on the same connection is `ErrConflict`. One subject therefore has one mode.
- **Levels (inferred).** These follow `erpadapters` without `declared`: `simulated`, `sandbox` and `production`. `Simulated` needs `simulated`. `Verified` and `Limited` need `sandbox` or `production`. `Unsupported` carries no evidence. `Verifier`, `ProductVersion`, `CheckedAt` and `ValidUntil` (after `CheckedAt`) are required. A malformed evidence record is `ErrInvalid`.
- **The simulator verifier on other evidence.** Verifier `system:sourcesim` on non-simulated evidence is also refused (`verifier_mismatch`).
- **Clock.** The "clock going back" refusal is implemented twice:
  - `Declare` is refused while the clock reads earlier than the registry's last time (`clock_went_back`);
  - evidence checked after the registry's time is refused (`checked_after_now`).
  Other operations keep the HB-184 behaviour of holding the latest time.
- **Refusal type.** Refusals are `Refusal{Reason}` and unwrap to `ErrRejected`.
- **Verified without `AllowVerified`.** A stored `Verified` answers `unknown` when `AllowVerified=false`. This is defensive, because such a capability cannot be declared.
- **Countable before step 9.** `Countable` is true only for an effective `provider` collection that is not stale, whose present answer is `allowed`, and that has no `conflicting` other. Step 9 adds overlap and coverage. With `AllowVerified=false`, nothing is countable.
- **Evidence times.** These are normalised to UTC without a monotonic reading, so the same instant in another zone is not a re-declaration.
- **Server.** No package outside `modules/connectors` imports it (`grep`, 2026-11-30). The server constructor with `Simulators: sourcesim.Fixture()` and `AllowVerified: false` therefore remains step 4, after step 3 adds `sourcesim`.

## Tests

- **Literal refusals.** Every refusal above, the configuration bounds (minimum, maximum and either side of them), and the mode crossing in a second workspace that exists.
- **`TestTheAdmissionRuleHoldsInStartResumeAndComplete`.** Seed 1851; 60 rounds of 300 steps; one round in three with `AllowVerified`. It checks `Start`, `Resume`, `Complete` and `Permit` against an independent model of the B1 predicate, and that no `allowed` answer and no provider-mode collection exists without `AllowVerified`.
- **`TestNothingIsAllowedWithoutVerification`.** Seed 185, 2000 random declarations.
- **`TestCompletionDoesNotLeakAcrossWorkspaces`.**
- **Manual mutations.** Four mutations of `permitted` and expiry were each killed. The mode of `Allowed`, the mode of `simulated`, the revision check and expiry were mutated. This was not a full mutation run.

## Step 1 review carry-forwards

The financial and security change review approved step 1 with no blocking findings. Carried forward:
- **Step 2** adds `Provider` and `Mode` to the subject before it removes `ConnectionID`.
- **Steps 4 and 8** check that no production constructor sets `AllowVerified` to true.
- **Step 9** makes `countable` compare the present capability revision with the collection's, together with the withdrawn setting.
- **Turning `AllowVerified` on** requires a declarer field, so that a verifier can be required to differ from the declarer.

# 9. Step 2 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185b` (branch `feat/HYB-185-step2-subject`, main `f1ea736d`). Not committed; the tenant and financial review of this step is still open.

## Files

- `modules/connectors/bindings.go` (new, 350 lines): `Binding`, `Member`, `Bind`, `BindingOf`, `RetireBinding`, `SubjectOf`, `Validate`, the fit checks at `Start` and the credential deny list.
- `modules/connectors/profiles.go` (new, 156 lines): `Profile`, `ProfileEvidence`, `RevisionRule`, the built-in profiles and `Profiles`.
- `modules/connectors/types.go` (518 lines): the new `Subject`, `Spec`, `Config`, `SubjectKey`, `TrustConnections`, the refusal reasons, and `Refusal` with `Answer` and `Alternative`.
- `modules/connectors/registry.go` (716 lines): `Start` derives the subject, provider, condition and mode from the binding.
- Tests: `bindings_test.go` (new, 347 lines), `bench_test.go` (new, 97 lines), and the reworked `registry_test.go` (1028), `property_test.go` (659), `evidence_test.go` (321) and `admission_property_test.go` (246).

## As designed

- **Subject.** `Subject{WorkspaceID, Provider, Mode, SourceAccount, ScopeID, Operation, Kind, PeriodStart, PeriodEnd}` uses a half-open period normalised to UTC. `Provider` and `Mode` are in the subject, and `ConnectionID` is gone from the default key. The connection stays on the collection (`Spec.Connection`).
- **Subject key.** `Config.SubjectKey` is `source` (the default) or `connection`. Under `connection`, `Subject.Connection` holds the connection and is part of the key. Under `source`, that field must be empty.
- **Start.** `Start` takes the provider, condition, source account and mode only from the binding. An unbound connection, including one bound only in another workspace, is `ErrNotFound`.
- **Fit refusals at `Start`** carry the answer and the profile's alternative path:
  - a period outside the relationship or membership: `unsupported`;
  - a scope that is not bound: `unsupported`;
  - a wrong account role, or a setup-stage or writer-stage credential: `limited`;
  - a wrong contract: `unsupported`;
  - a wrong source kind: `unsupported`.
- **Binding refusals:**
  - a provider binding without an approved `modules/trust` connection in the same workspace: `trust_connection_unapproved`. This covers no trust connection, one that is only proposed, one in another workspace, one that is revoked, and no trust registry. It is checked again at `Start` and in `Validate`.
  - a trust connection on a synthetic binding;
  - the simulator's provider in provider mode, or a real provider in synthetic mode;
  - an unknown profile, or a profile of another provider or mode;
  - revision rule `undecided`;
  - a broad credential: one whose name contains `root`, `admin`, `owner`, `superuser` or `full_access`;
  - a second provider on one connection or on one trust connection;
  - a member outside the parent;
  - a retired binding.
  The mode is immutable, because a binding cannot be changed (`ErrConflict`).
- **Built-in profiles.** One per planning row of `provider-profiles.md:30-36`: AWS, Azure, GCP, OCI, Alibaba, VMware, HawkEye and TokenMeter. Each holds the role vocabularies marked `AsOfPlanning`. All have the revision rule `undecided`, so none can be bound. The synthetic profile `sourcesim-v1` uses revision rule `fixture`.
- **Validation (AUD-DB-02).** `Validate` caches the result per configuration hash. The hash covers the binding, the profile, and the trust connection's revision and state. A repeat is counted against `ValidateAttempts` (1–20) per UTC day. Beyond that, `validation_repeated` is returned with the cached result.

## Deviations and inferences

- **Additions to `Binding`.** `AccountRole` and `Credential` were added to the designed field list. The design's "wrong role" and "root or broad administrator credential" refusals need them.
- **Revision rule `source_stated`.** This rule exists so that a profile decided later can be passed through `Config.Profiles`. The built-in real profiles use `undecided`, and the server passes no profiles. The tests use decided test profiles (`aws-test`, `azure-test`) to keep the HB-184 provider path covered.
- **Trust interface.** `Config.Trust` is an interface (`ConnectionOf`) that `*trust.Registry` satisfies. When it is nil, every provider binding is refused. The server wiring is step 4, together with the registry constructor. The subject-key flag `--connector-subject-key` is also added in step 4, because the server constructs no registry yet. The module validates the value.
- **Membership periods.** Members need both `From` and `To`. A binding's `To` may be open.
- **Retiring a binding.** Retirement does not change running collections. The step 4 runner abandons them (`binding_retired`).
- **Validation scope.** `Validate` evaluates the binding-level fit only. The adapter's connection check arrives in step 3.

## Tests

- **Literal tests.** Every binding refusal and every refusal at `Start`, against a second workspace that exists.
- **Synthetic and real apart.** A synthetic and a real collection of the same source account, scope and period complete under two subjects. Only the real one is countable, and the synthetic subject is not found in provider mode.
- **Subject key.** Both values, the other key's subject refused, and the same period read in another zone.
- **Validation.** Caching, the attempt bound, the daily reset, the hash change after the trust connection is re-approved, and revocation.
- **Configuration bounds.** The bounds and the profile refusals.
- **Manual mutations.** Eight manual mutations of the trust checks, the period check, the mode in the subject, the cache, the attempt bound and the deny list were each killed. This was not a full mutation run.

## Step 2 review carry-forwards

The tenant and financial change review approved step 2 with no blocking findings. Carried forward:
- **Step 4, re-checking bindings.** `Resume` and `Complete` do not re-check the binding or the trust connection. The runner re-checks both before each report, with a test.
- **Step 4, profiles.** The server passes no extra real `Profiles`, and a test asserts it.
- **Owner decision.** An approved trust rotation keeps the connection active and does not block `Start`. Only the `Validate` cache key changes.
- **Locks.** The trust registry is called while the connectors lock is held. The trust registry must never call the connectors registry.
- **Cache.** The `Validate` cache holds 1,000 entries per workspace and never evicts; after that it answers `ErrLimit`. Add eviction in a later step.

# 10. Step 3 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185c` (branch `feat/HYB-185-step3-simulator`, main `3f275c3b`). `ls modules/sourcesim` found nothing before scaffolding. Not committed; the security review of this step is still open.

## Files

- `modules/connectors/adapter.go` (new, 100 lines) defines these types:
  - `Adapter` (`Discover`, `ValidateConnection`, `FetchCosts`, `FetchInvoices`, `Checkpoint`, each with a `context.Context`);
  - `Target`, `Scope`, `Listing`, `Fetch`, `Batch` and `Line` (an envelope with its member scope);
  - the outcomes `Throttle`, `AccessLoss`, `Moved` and `ErrPartGone`;
  - `EnvelopeSource(provider, account)`.
- `modules/connectors/adapter_test.go` (new, 28 lines).
- `modules/sourcesim/sim.go` (541 lines), `faults.go` (73 lines), `sim_test.go` (509 lines), and the 18 files of `fixtures/`.

## As designed

- **Fixtures.** They are embedded with `//go:embed`. The parent `synthetic-payer` has members `synthetic-member-a` (September–October) and `synthetic-member-b` (October only). There are two months, September and October 2026. Each month's costs are file parts, and each month has one invoice, listed as two pages.
- **Fixture check at load.** Every manifest is checked against its files: size, rows, SHA-256, the page chain and the totals. A changed, unlisted, stray or missing file, an unknown JSON field, or another account gives `ErrFixture`.
- **Digest.** `Fixture()` is the SHA-256 over the length-prefixed path and content of every embedded file in sorted order. A registry built with `Simulators[synthetic-cloud] = Fixture()` accepts the simulator's own `Capabilities`, which answer `simulated`.
- **Synthetic evidence.** `Evidence` is level `simulated`, reference `Fixture()`, verifier `system:sourcesim` and product version `sourcesim-v1`. `Capabilities` declares only `Simulated`.
- **Real providers.** The simulator refuses any provider other than `synthetic-cloud` (`not_simulated`).
- **Refusals.** These all answer `unsupported` with the alternative `approved_file_import`:
  - an unknown account, scope or period, including a containing or partial period;
  - a wrong kind or operation;
  - an unknown part or cursor;
  - a member's invoice;
  - a member scope while member export is off.
- **Faults.** `FaultPlan` injects these: a missing part, a corrupt part, a repeated page, a loop, throttles with a wait, a permission withdrawn at a given call, a source changed at a given call, a revision reported too high, and a member export. `FaultPlan{}.Empty()` marks the plan the server will use.
- **Envelopes.** Each row becomes a `sourceenvelope.Envelope` of class `cost` with `CostOrigin` and `Quality` both `synthetic`. The test submits every envelope to a real `sourceenvelope.Store`. All 17 are stored, and a repeat run stores only duplicates.
- **No network.** `sim.go` and `faults.go` import no `net`, `crypto/tls`, `os`, `os/exec` or `syscall` package, and a test parses their imports to check this.

## Deviations and inferences

- **Transitive imports.** `go list -deps` shows `net/netip` and `net/url` reached through `connectors` → `trust`. These are the address-check packages; there is no dialer.
- **Inferred mappings.** Costs use `Files` (`source_listed`) and invoices use `Pages`. Invoice lines are `instant` cost envelopes with unit `invoice_line`. Cost rows are `interval` envelopes.
- **Member tags.** The member tag travels on `Line.Member`, because the envelope has no field for it. Step 9 attribution reads it from there.
- **Envelope revision.** Envelopes carry the revision the source states, including a revision reported too high.
- **Corrupt part.** It returns a mismatched checksum and no rows.

## Tests

- **Simulator tests:**
  - the digest is recomputed independently and compared with the files on disk;
  - eight changed fixtures are refused;
  - every refusal and every invalid fault plan;
  - discovery;
  - a clean run of both months through `connectors.Registry` and `sourceenvelope.Store`; the result stays non-countable;
  - each fault, as the registry gap or contradiction it causes;
  - concurrent call counting under `-race`.
- **Manual mutations.** Seven were caught. One survivor (the checksum check of a part) was killed by adding a same-size change test.

## Step 3 review carry-forwards

The security change review approved step 3 with no blocking findings. Carried forward:
- **Steps 4 and 5, re-collection after a correction.** Envelopes keep the too-high revision the source states, and `SourceRevision` is part of the envelope digest. Re-collecting the same event ids at the corrected revision would therefore conflict in the store and block `Complete` with `envelopes_unstored`. Define how this is handled, and test the end-to-end "too high, then corrected" scenario.
- **Step 4, fault plans.** The server builds the simulator only with `Empty()`, and a test asserts it.
- **Pinned digest.** Pin the expected fixture digest as a test constant, so that any fixture change needs a reviewed constant change.
- **Fault counter.** It is shared across targets. That is fine for tests, but make it per target before any concurrent use.

# 11. Step 4 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185d` (branch `feat/HYB-185-step4-runner`, main `c2fe271e`). Not committed; the financial and tenant review of this step is still open.

## Files

- **New server files:**
  - `apps/api/server/collector.go` (415 lines): the runner.
  - `collectorlimits.go`: the per-(workspace, provider) call gate.
  - `connectorsettings.go` (81 lines): the settings, and construction of the registry, envelope store, simulator and collector.
  - `collector_test.go` (553 lines).
- **Changed server files:**
  - `server.go`: the `connectors`, `envelopes` and `collector` fields, and a construction step.
  - `settings.go`: the connector fields, the setting group and `connector_subject_key` validation.
- **`hb-api` start command:** `apps/api/cmd/hb-api/main.go` gains the flag `--connector-subject-key`, with a test in `main_test.go`.
- **`modules/connectors`:**
  - `Recheck(workspace, connection)` exposes the binding and trust standing.
  - `Admissible(spec)` checks the fit without starting a collection.
  - The abandon reason `binding_retired` is new.
- **`modules/sourcesim`:** the fault counter is per target, `Plan()` is new, and `pin_test.go` pins the fixture digest `1e48d57c…f048` and tests per-target counting.

## As designed

- **Construction.** The server builds the registry with these values:
  - `Simulators{synthetic-cloud: sourcesim.Fixture()}`;
  - `AllowVerified: false`;
  - no extra `Profiles`;
  - no trust registry, so provider bindings are refused until step 7;
  - the subject key from the flag (default `source`).
  It builds the envelope store, and the simulator only with `FaultPlan{}`. Tests check each of these, including a source scan for `AllowVerified` and `sourcesim.New`.
- **Settings.** `connector_calls_per_minute` (60, 1–6000), `connector_concurrency` (2, 1–64), `connector_collection_call_budget` (10000, 10–1000000), `connector_max_wait_seconds` (900, 1–86400), `connector_evidence_validity_days` (90, 1–3650), `connector_validate_attempts` (3, 1–20) and the four capacities. Values out of range on either side are refused with the setting's name.
- **Runner.** These steps run under `s.domain`:
  - the binding lookup, `Recheck`, `Permit`, `Admissible`, `Start` and every report;
  - before each `ReceivePart`, `ReceivePage` and `Complete`, a re-check of the binding, the trust connection and the permit revision. A retired binding gives `binding_retired`; any other failure gives `capability_changed`.
  The adapter runs outside the lock, through a semaphore and spaced calls.
  - A throttle records `Throttled`, with the wait capped at the setting.
  - A spent lineage budget gives `Abandon(limit_reached)`, or a refusal before `Start`.
  - A loss of access gives `AccessLost`, and a moved source gives `SourceChanged`.
  - Envelopes go to the store with the binding's workspace, connection, source and scope. `Complete` runs only when none is unstored; otherwise the gap is `envelopes_unstored`.
- **Refusals.** These are an unbound or retired connection, another workspace, no or an expired capability, an assistant actor, a missing actor, and a fit refusal before any call.

## Review correction B1

- `files()` calls `ReceivePart` first, and stores a part's rows only when the part reads back as verified with the same stated values.
- A file or page batch whose line count differs from its stated rows (`Part.Rows`, `Batch.Rows`) is refused (`Refused`). It is neither reported nor stored, so its gap stays `part_missing` or `chain_unfinished`.
- `TestBatchesThatDoNotMatchTheirPart` covers these cases with an adapter test double:
  - a corrupt part that carries rows: none of them are stored;
  - the correct part afterwards in a new collection: it is stored with no conflict;
  - a part with a row fewer or more than stated, and a page with a row fewer.
  Three mutations of the fix were each caught.

## Correction re-collection (carry-forward)

Defined and implemented here. An envelope that conflicts is re-submitted with the stored envelope's `SourceRevision`. When that copy is a duplicate, the only difference was the stated revision, and the envelope counts as `restated` and does not block. Any other difference stays unstored.

The end-to-end test "too high, then corrected" needs step 5's correction, because `Start` refuses a revision below the known one. It is therefore deferred to step 5. Step 4 tests the store side directly.

## Deviations and inferences

- **Job kind deferred.** The kind `connector_collect` is not added to `jobKindTable` in this step. `TestJobsAccepted` requires every kind's `startedBy` to be a registered mutating command, and `collection_run` arrives in step 8. The runner is `collector.run`. Step 8 wraps it in the job kind and command, with worker `system:collector`.
- **No capabilities or bindings at start.** The server declares no capabilities and binds nothing. Both come through step 8's commands.
- **Pacing (inferred).** Calls are spaced at `60 s / calls_per_minute`, which is a token bucket of capacity one.
- **Lineage (inferred).** A lineage is the collection subject. The budget is in memory until step 6 journals it.
- **Envelope store (inferred).** The store uses a decimal profile `connector-envelope` (18.9). Its capacities are constants: 1000 workspaces, 1000 sources, 10 M envelopes and 1 M corrections.
- **Trust re-check without a trust registry.** The server has no trust registry until step 7, so the runner tests cover the retired-binding and capability re-checks, and the trust re-check is covered in `modules/connectors`.
- **Subject-key fixing.** Fixing the subject key once the journal holds a collection is step 6.
- **A run with unstored envelopes** leaves its collection `Collecting`, with the gap `envelopes_unstored`. A later run is a new collection in the same lineage.
- **The `used` and `gates` maps** of the collector never shrink. Bounding or journaling them is step 6 or later.
- **Two guard tests changed.**
  - `sleepFor` (the throttle and pacing wait) lives in `clock.go`, so `TestOneServerClock` now allows five wall-clock calls there instead of four.
  - `connectorsettings.go` joins the `TestSourceRules` allowlist for `packages/primitives/decimal`, which the envelope store's profile needs.

## Tests

- **Runner tests (also under `-race`):**
  - safe construction;
  - settings at both bounds and out of range;
  - a clean run with spacing, tenant isolation and duplicates;
  - every refusal;
  - the lineage budget;
  - a throttle and six source faults;
  - re-checks before the first report, the last report and the page reports, and on renewal and on expiry;
  - the concurrency limit with six parallel runs;
  - unstored and restated envelopes.
- **Manual mutations.** Seven mutations of the runner were each killed.

# 12. Step 5 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185e` (branch `feat/HYB-185-step5-correction`, main `993e86b2`). Not committed; the financial review of this step is still open.

## Files

- `modules/connectors/correction.go` (new, 184 lines): `Actor`, `CorrectionView`, `ProposeRevisionCorrection(subject, from, to, rationale, actor)` and `ApproveRevisionCorrection(subject, proposal, approver)`.
- `registry.go` and `types.go`: the open correction and the history on the subject, and `EffectiveView.Corrections`.
- Tests: `modules/connectors/correction_test.go` (new, 247 lines) and `apps/api/server/collectorcorrection_test.go` (new, 81 lines).

## As designed

- **Effect.** An approved correction lowers the subject's known revision from `from` to `to`. Superseded collections stay superseded. Proposer, approver, rationale and times are recorded and shown in `Effective`, together with stale corrections.
- **Refusals:**
  - `to` below the highest completed revision; a retired completion counts;
  - `from` that is not the current known revision;
  - `to` that does not lower it;
  - self-approval;
  - an assistant (`ai_not_allowed`) or another non-human actor (`not_human`);
  - a second proposal while one is open;
  - another proposal number;
  - another workspace's subject (`ErrNotFound`, or `no_open_correction` when that subject exists).
  An approval whose `from` is no longer current, or that would go below a completion, closes the correction as `stale`.

## Deviations and inferences

- **Running collections.** A correction is also refused while a collection of the subject is collecting or interrupted at a revision above `to` (`collection_running_above`). This is checked at proposal and at approval. Without it, the property test found that a collection running at the too-high revision could complete after the correction, and the known revision would then sit below a completion. The operator abandons or lets finish the too-high run first.
- **Rationale.** It is free text of 1–2,000 bytes without control characters. Correction history is capped at 1,000 per subject (`ErrLimit`).
- **Commands.** Commands and their gate actions remain step 8. The end-to-end test calls the registry directly.

## End to end: too high, then corrected

`TestARevisionReportedTooHighThenCorrected` runs these steps with the simulator:

1. The source reports revision 7, and the run stores part 1 (three rows at revision 7) before access is lost.
2. A run at the true revision 1 is refused, because the known revision is 7.
3. The correction is refused while the too-high collection is interrupted.
4. The operator abandons that collection. `alice` proposes 7 → 1; her self-approval and an approval through `w2` are refused, and `bob` approves.
5. The re-collection completes. The three rows stored at revision 7 count as `restated` (step 4) and the two others are stored. There are no unstored envelopes and no duplicates, and each event id is stored exactly once.
6. A later run is a `duplicate` of the effective collection. The stored too-high revision therefore neither blocks nor double counts.

## Tests

- **Property test.** `TestCorrectionsNeverGoBelowACompletion` uses seed 1855: 200 rounds of 50 steps over start, complete, abandon, propose and approve. It checks every outcome against a model, and that the known revision never falls below a completion and supersession is never undone.
- **Literal tests.** Every refusal above, including the stale paths.
- **Manual mutations.** Nine mutations were killed. One survivor (counting retired completions) was killed by `TestARetiredCompletionStillBoundsACorrection`.

## Step 5 review carry-forwards

The financial change review approved step 5 with no blocking findings.

Conditions for step 8:
- The actor id and kind for a correction come from the session, never from the request.
- The workspace comes from the session.

Limits, which also block RT-01 `Apply`:
- **Too-high revision.** Stored envelopes keep the too-high `SourceRevision`. A later source correction (`supersedes_id`) at that revision or lower is refused as `revision_not_newer`.
- **Abandoned rows.** Rows from an abandoned too-high run that the corrected run does not repeat stay stored as current envelopes, with no collection id or lineage. Before RT-01 `Apply` is unblocked, envelopes must count only through the effective collection.

# 13. Step 6 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185f` (branch `feat/HYB-185-step6-journal`, main `0f91e839`). Not committed; the financial and security review of this step is still open.

## The format check

`decisionledger` was checked against the code and is not reused:
- its line has a fixed schema of access-decision fields (`record.go:18`);
- its records are capped at `LineLimit` 4096 bytes;
- its kinds are genesis, recovery and decision.
A connector record carries manifests, bindings and specs. As the design allowed, a sibling append-only file was built instead in a new module, `modules/appendjournal`. It follows the platform handling of `decisionledger` and `accesshistory`:
- an owner-only directory and file on unix;
- `O_NOFOLLOW`, a single link and an exclusive lock;
- unix and windows variants;
- a size bound with refusal.

On Windows, ownership is not checked; the path is only required to be a regular file or directory, the lock is `LockFileEx`, and the variant is vetted but not run (untested).

## Files

- **`modules/appendjournal`** (new):
  - `journal.go` (282 lines) holds hash-chained JSON lines (`seq`, `prev`, `kind`, `body`, `sum`) and a `.head` file that is replaced atomically after each append.
  - `Open` refuses with `ErrTruncated` a partial last line, a journal shorter than its head, or a missing head with more than one record.
  - It refuses with `ErrCorrupt` a changed byte, a broken chain, an unknown field, or more than one unconfirmed record.
  - Other refusals are `ErrFull`, `ErrLocked` and `ErrUnsafe`.
  - `fs_unix.go`, `fs_windows.go` and `journal_test.go` complete the module.
- **`modules/connectors/journal.go`** (new, 317 lines):
  - Every mutating method is now a wrapper around its inner `do…` form. Under the registry lock, the wrapper records an `Op` with the registry time to a `Recorder`, but only after the change succeeded. A stale correction approval is recorded with its outcome.
  - When a record cannot be written, the call returns `ErrJournal` and the registry fails closed: every later call answers `ErrInvalid`.
  - `Restore(ops, recorder)` replays into an unused registry at the recorded times. A record that does not replay to its recorded outcome, goes back in time or has an unknown kind fails the registry closed.
  - `Running()` lists the running collections.
- **`modules/connectors` changes:** the `Validate` cache evicts earlier days' entries when it is full, and a new abandon reason `restarted` is added.
- **`apps/api/server/connectorjournal.go`** (new, 119 lines):
  - The start step `connector-journal` runs after access history and before any command. It opens `<data>/connectors/journal.jsonl` within `connector_journal_max_mib` (256, 1–4096).
  - It reads `config`, `op` and `spend` records strictly, restores the registry and the lineage budget, and records the subject key.
  - It abandons collections that were running at the restart with `restarted`. The runner starts a new collection in the same lineage, with the budget already spent.
  - Any refusal stops start-up with `ErrConfig`, as does a changed `connector_subject_key` once a collection is recorded. The key may change while no collection exists.
- **`collector.go`:** each call's budget unit is journaled before the call is made. A spend that cannot be journaled refuses the call (`journal_unavailable`). Idle gates are pruned beyond 1,000.

## Deviations and inferences

- **Running collections are journaled.** All collection steps are journaled, so that replay reproduces lineages, supersession and corrections exactly. Running collections are then abandoned with `restarted` at start, and that abandonment is journaled too.
- **Trust records are deferred to step 7.** The server constructs no `modules/trust` registry before step 7. The trust record kinds (connections, keys, tenant binds, replay entries, verifier selection) and `trust.Restore` are therefore written in step 7. Until then, a record of any kind other than `config`, `op` or `spend` fails start-up. The replay-after-restart test belongs to step 7.
- **The lineage budget map never shrinks.** The budget must hold for the life of a lineage. It is restored from the journal.
- **Envelopes are not journaled.** The `sourceenvelope` store is outside the design of this step. After a restart, re-collected rows are stored again rather than found as duplicates. This must be closed before RT-01 `Apply`, together with the step 5 carry-forward.

## Tests

- **`modules/appendjournal`:** reopen, eight kinds of damage, the bound, options, the lock, and an unsafe directory.
- **`modules/connectors`, replay tests:**
  - a scenario that writes every record kind, across two workspaces, replays to an identical snapshot;
  - 40 random histories (seed 1856) replay identically;
  - seven damaged journals fail closed;
  - a recorder failure stops the registry;
  - the cache evicts earlier days.
- **`apps/api/server`, restart tests:**
  - the state after a restart and a second restart is identical, a running collection is abandoned, and the other workspace still sees nothing;
  - the budget holds across two restarts;
  - seven damaged journals fail closed with `ErrConfig`;
  - the subject key is fixed once a collection is recorded.
- **Manual mutations.** Five mutations of the server journal were each killed.

## Review correction B1: settings are replayed as recorded

- **What is journaled.** The journal now records the effective settings: the limits, the simulator digests, `AllowVerified`, the evidence validity, the subject key, the validation attempts and the full profile list.
  - A `settings` record is the first record of every journal.
  - Another one is written at start whenever the current settings differ from the last ones recorded.
- **How replay uses them.** `Restore` replays each record under the settings that were in force when it was recorded, then applies the current settings only to operations after the replay.
- **Settings that no longer fail start-up:**
  - lowering `connector_collections`, `connector_parts`, `connector_pages` or the evidence validity;
  - changing `connector_validate_attempts`;
  - changing the fixture.
- **A changed fixture digest** keeps the replayed declaration's recorded digest. Under the current digest, that capability behaves like a re-declaration: earlier synthetic collections cannot complete, and new ones need a declaration of the new digest. The server reads the digest through `simulatorDigest`, so that a test can change it.
- **Tests:**
  - `TestRestoreUnderChangedSettings`: four changes, the history unchanged, the new values applied to new operations only, the settings recorded once, and a mutation that skips the replay of settings killed.
  - `TestAStartAfterTheSettingsOrTheFixtureChanged`: a server restarted after lowering the limits, validity and attempts and changing the digest, and again after they return.
  - `TestRestoreFailsClosed` also covers invalid or missing settings bodies.
- **Unchanged.** The subject key remains fixed once a collection is recorded.

## Operations notes

- **Torn last line (repair procedure, not automated).** A crash during an append can leave the last line partial. If that line is beyond the confirmed head (its sequence is head + 1), start-up refuses with `ErrTruncated`. The operator stops the server, keeps a copy of `connectors/journal.jsonl` and `journal.head`, removes only the bytes after the last newline, and starts again. A partial line at or before the head sequence is real damage: restore the data directory from backup instead.
- **Step 7 order.** The trust registry and its journal must be restored before the connector journal is replayed. Provider-mode `Bind` and `Start` records consult the trust registry during replay.

## Step 6 review carry-forwards

The financial and data-integrity review found one blocking problem: replay ran under the current settings. It was fixed and approved on re-review.

Remaining hardening, recorded for a later step:
- Require the first journal record to be a settings record.
- Refuse `AllowVerified=true` in a recorded settings record.

# 14. Step 7 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185g` (branch `feat/HYB-185-step7-ar02`, main `2d72e5b9`). Not committed; the security and tenant review of this step is still open.

## Files

- **`modules/trust/journal.go`** (new, 299 lines):
  - Every mutating method (connections, keys, destinations) is now a wrapper. The wrapper records an `Op` after the change succeeds.
  - An accepted push is recorded as `accepted`, holding only its event ids, the body digest and the signed time; the body itself is never recorded. That is what restores the replay store.
  - `Restore` replays under the recorded limits (a first `settings` record) and then applies the current ones.
  - A record that cannot be written stops the registry. A failed registry refuses `Admit`, `Verify` and every change.
  - `Active(workspace)` is new.
- **`modules/connectors`:**
  - `BindingsOfTrust(workspace, trustConnection)` lists the provider bindings that reference a trust connection and are not retired.
  - During replay, the trust check answers as recorded, so a connection revoked later does not break start-up. New operations still check today's trust.
- **`apps/api/server`:**
  - `sourcetrust.go` (new): `trustVerifier`, `closedVerifier`, `verifierFor(workspace)`, `peerFingerprint` and `SourceTLSConfig`.
  - `sourcepush.go` (new): `SourceHandler()` with `POST /api/v1/sources/{workspace}/push`.
  - `inbox.go`: the `Verify(Inbound) (Admitted, error)` interface and `erpWebhook(Inbound)`.
  - `connectorjournal.go`: the trust journal `connectors/trust.jsonl`, restored before the connector journal.
  - `connectorsettings.go`: `connector_push_skew_seconds` (300, 1–3600), `connector_key_life_days` (365, 1–3650), the trust capacities, and the source trust registry passed to the connectors registry as `Config.Trust`.
- **`hb-api`:** the flags `--connector-inbound-address`, `--connector-tls-cert`, `--connector-tls-key` and `--connector-client-ca`. They must be given all together or not at all, and the files are checked before anything listens. The listener serves only `SourceHandler()` over `tls.NewListener` with `RequireAndVerifyClientCert` and TLS 1.3.

## As designed

- **Verifier.** `SourceVerifier.Verify(Inbound{PathWorkspace, Endpoint, PeerFingerprint, Push, Event})` returns `Admitted{Workspace, Connection, EventIDs}`. `erpWebhook` takes the workspace and connection only from `Admitted`. It also requires that the admitted workspace is the path workspace and that the event id is among the admitted ids.
- **Push admission:**
  - The fingerprint is the SHA-256 of the verified leaf: `VerifiedChains[0][0]`, which must equal `PeerCertificates[0]`.
  - `Admit` takes the `{workspace}` path segment and the fixed endpoint `sources.push`.
  - The tenant check runs before `Verify`. Every envelope must carry the admitted workspace and the binding's source (`provider:account`), and its scope must be bound by a binding that references this trust connection. A refused push therefore does not consume its event ids.
  - Only after `Verify` (signature, key, time and replay) are the envelopes stored, under the binding's connection.
- **Stand-in.** It is used only for the sample workspace while that workspace has no active trust connection. The push endpoint refuses it (`stand_in_refused`). A workspace without a connection gets `not_connected`.
- **Refusals tested:**
  - no TLS, an unverified chain, or a leaf that is not the verified one;
  - an unpinned certificate;
  - a path workspace that is not the pinned one;
  - an unapproved endpoint;
  - a forged signature, or one made for another connection;
  - an unknown or expired key;
  - a stale or future push;
  - a replayed or overlapping push;
  - another tenant, source or unbound scope;
  - malformed or oversized bodies;
  - a revoked connection;
  - a retired binding;
  - a replay after a restart.

## Deviations and inferences

- **Verifier per workspace, derived.** It is computed from the journaled trust state rather than kept in a separately journaled map, because the selection rule depends only on that state.
- **`Inbound.Claimed`.** This is a connection id that only the stand-in reads; the sample ERP webhook needs it. The trust verifier ignores it.
- **Two journal files.** Trust has its own journal file, restored before the connector journal. Connector replay does not consult today's trust, so the order cannot break start-up.
- **Not journaled.** Refusal counts and the quarantine are diagnostics and are lost on a restart.
- **Commands deferred to step 8.** `source_connection_propose|approve|revoke` and `source_key_add|approve|retire` would change the command, permission and OpenAPI catalogues that several existing tests enumerate, which is step 8's scope. Until then, trust connections and keys are created only through the registry (tests).
- **Provider bindings in production.** No real profile is decided, so in production every push is still refused with `tenant_mismatch`. The tests use a decided test profile.
- **Outbound.** No adapter dials yet. `CheckAddress` and `CheckRedirect` remain covered by the `modules/trust` tests (forbidden and metadata addresses, redirects).
- **Not exercised in tests.** The listener itself, because tests bind no port. The OpenAPI `x-inbound` residual text still describes the ERP webhook stand-in.

## Tests

- **`modules/trust`:** replay of every record kind, a replayed and an overlapping push refused after a restart, smaller limits, damaged journals, and a recorder failure.
- **`modules/connectors`:** replay after the trust connection was revoked, and `BindingsOfTrust` scoping.
- **`apps/api/server`:**
  - a correctly signed push is admitted;
  - 21 refusals;
  - the stand-in rule;
  - a replay after a restart through `Start`;
  - the TLS configuration and its four refusals.
- **`hb-api`:** the flags are all or none, and missing files are refused before listening.
- **Manual mutations.** Nine mutations of the push, verifier selection, fingerprint and journal order were each killed.

## Review correction B1: pushed data must fit the relationship

- **The check.** `connectors.FitsData(workspace, connection, scope, start, end)` reuses the step 2 relationship check, now extracted into `relationship()`, which `fits` also calls. It also applies the binding standing (retired, trust, role, contract).
- **On the push path.** `pushBinding` requires every envelope to pass it. Data outside the binding period, or outside a member's own membership period, is refused with `period_outside_relationship` before `Verify`, so its ids are not consumed. A period that is not RFC 3339 is `malformed_push`.
- **Capability gate.** Before `Verify`, `Permit(provider, "sources.push", fetch_costs, provider_original, binding condition)` must answer `simulated` or `allowed`; otherwise the push is refused with `capability_not_permitted`. The version `sources.push` names the push path (inferred). With `AllowVerified=false` and no simulator for a real provider, every production push is refused here.
- **Tests:**
  - `TestPushedDataMustFitTheRelationshipAndCapability`: data before or past the binding, a member before its membership, the first and last day of the binding and of a membership, a malformed period, ids not consumed, and a limited, renewed and expired capability;
  - `TestFitsData` in `modules/connectors`;
  - `TestARevokedConnectionStaysRevokedAfterARestart`: after a restart, a revoked connection still refuses the push, and `FitsData` still refuses new data.
- **Manual mutations.** Three mutations of the fix were each killed.

## Step 7 operating notes

- **Retry window.** `Verify` records the event ids before the envelopes are stored. If storing then fails (store capacity, unit or measurement conflict), the same ids are refused as `already_accepted` or `duplicate` until the skew window (`connector_push_skew_seconds`) passes. The source then re-signs with a fresh time. Refused envelopes are counted in the response (`refused`).
- **Listener untested.** The TLS listener started by `--connector-inbound-address` is not exercised by any test, because tests bind no port. Only its configuration (`SourceTLSConfig`) and the flag validation are tested.

## Step 7 review carry-forwards

The security and tenant review found one blocking problem: push ignored the relationship and membership periods. It was fixed and approved on re-review.

Recorded:
- The push capability version `sources.push` is a provisional constant.
- A single-moment envelope may have an end equal to its start.
- The refusal code `outside_relationship` reaches only an authenticated certificate holder.

# 15. Step 8 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185h` (branch `feat/HYB-185-step8-commands`, main `d7dd435f`). Not committed; the tenant, permission and public-contract review of this step is still open.

## Permission actions

`modules/auth` adds three installation actions: `administer_connectors`, `operate_collections` and `approve_collection_counting`. They are re-exported by `gate`, with `ConnectorRights()`. Like the other installation actions, they are granted only to people and are never delegated. The sample seed grants all three to `sample-admin` and `sample-admin-2` (grant ids `connector-<action>-<user>` and `-console`), inside the existing `integration-grants` seed step.

## Commands (`connectors.` namespace, all mutating, rationale required)

| Command | Permission |
| --- | --- |
| `capability_declare` | `administer_connectors` |
| `binding_propose`, `binding_approve`, `binding_retire` | `administer_connectors` |
| `source_connection_propose`, `_approve`, `_revoke` | `administer_connectors` |
| `source_key_add`, `_approve`, `_retire` | `administer_connectors` |
| `collection_run`, `collection_resume`, `collection_abandon` | `operate_collections` |
| `collection_adopt_propose`, `collection_retire_propose`, `source_revision_correct_propose` | `operate_collections` |
| `collection_adopt_approve`, `collection_retire_approve`, `source_revision_correct_approve` | `approve_collection_counting` |

- **Actor and workspace.** They come only from the session (`ctx.User`, `ctx.Workspace`). A request never carries them. Every command refuses an API client and a non-human session (`permission_denied`).
- **Two-person flows.**
  - Bindings, adoptions and retirements use a server proposal book. Self-approval gives `self_approval_denied`. An approval that is no longer pending, or an adoption whose effective pointer moved, gives `approval_stale`.
  - Source connections, keys and corrections use their module's own two-person rule. A changed proposal number gives `approval_stale`.
- **Other workspaces.** A target in another workspace resolves as not found, and the command framework answers `permission_denied`.
- **Verified capabilities.** `capability_declare` with state `verified` is refused with `unsupported_capability` before the registry is called. The registry has `AllowVerified=false` in any case.
- **`collection_run`** answers 202 with a job id of kind `connector_collect`: worker `system:collector`, started by `connectors.collection_run`, action `operate_collections`, not repeatable, not cancellable.
  - Admissibility is checked before the job is created.
  - A sixth worker loop drains the jobs and runs `collector.run` outside the domain lock, extending the lease after each adapter call.
  - The collection id is the job id.

## Reads (additive in OpenAPI, `x-additive: true`)

- `GET /api/v1/collections/{id}` and `GET /api/v1/collection-subjects?connection&scope&operation&kind&period_start&period_end`. Either connector right admits them.
- The workspace comes from the session. Another workspace's collection or subject answers 404 (`unsupported_command`).
- `countable` is false in every body until step 9.
- `completion` is the per-workspace counter.

## Changed expectations, each one necessary

1. **`modules/auth` `TestInstallationActionsAreExactlyTheNineteen`** (renamed from `…Sixteen`): the three new installation actions. `TestIntegrationRightsAreSeparateFromEveryOtherRight` now also covers `ConnectorRights()`.
2. **`trust_hold_test.go`:** 19 new hold rows. Four are allowed, because they stop something: `binding_retire`, `collection_abandon`, `source_connection_revoke` and `source_key_retire`. The other 15 are refused, because they change state. The registered count goes from 233 to 252.
3. **`jobsettings_test.go`:** three job kinds instead of two.
4. **`resultauthorityreadsgolden_test.go`:** the `pending_history`, `applied_history` and `ceilings` hashes. With only the connector grant seeding removed, the old hashes return, so the seeded grants change the result-authority proposal digest. `empty_history` and `recipients` are unchanged.
5. **`integration_edges_test.go`:** a narrow exception. `connectorTrust` may call `ApproveKey` and `RetireKey` on `s.sourceTrust`; the guard targets the plugin key methods of the same names.
6. **`revocations_test.go`:** the allowlist of grant call sites gains `connectorcmds.go grantConnectors AddGrant`. It follows the per-feature grant helpers `grantJobs` and `grantPreservation`. Reusing `grantIntegration` would have changed the integration-only console-grant count asserted by `TestSeedAndBootstrapGrantAllOrNothing`.
7. **No changed expectation for the proposal store.** `bulkimpact.go` gains the `connector_proposals` store, which counts pending connector proposals, pending trust connections and keys, and open corrections, so the existing `TestProposalStoresCoverEveryProposingNamespace` passes unchanged. Two new listings support it: `trust.PendingProposers` and `connectors.OpenProposers`.

## Deviations and inferences

- **Verified refusal code.** The refusal for `verified` uses the fixed code `unsupported_capability`, because the command catalogue allows only declared codes. The reason `provider_verification_blocked` is logged, not returned.
- **`collection_resume`.** It marks an interrupted collection as collecting again. The runner does not continue an existing collection; a new `collection_run` collects the lineage again.
- **Key targets.** A key is addressed as `source-key:<connection>::<version>`, because target ids refuse `/`.
- **In-memory state.** The binding proposal book and the queued run requests are in memory, not journaled. A restart drops pending proposals and queued runs; the jobs registry is in memory too.
- **Other-workspace sessions untested.** The tests cannot open a session in a second workspace, so isolation is tested with records placed in `other-workspace`. Commands answer `permission_denied` and reads answer 404 for them.

## Tests

- **`connectorcmds_test.go`** (281 lines):
  - the rights of all 19 definitions and the job kind;
  - an end-to-end flow: declare (verified refused), propose and approve a binding (self-approval and repeat refused), run and drain a collection, both reads, adoption and a stale adoption, retirement, correction refusals, binding retirement and the run that is then refused;
  - workspace isolation for proposals, collections, bindings and subjects, and `completion` per workspace;
  - source connection and key commands;
  - no path reaching `Verified`;
  - pending proposals counted.
- **Manual mutations.** Eight mutations were each killed, one after adding the cross-workspace proposal test.

## Review conditions applied

- **The proposer's right is re-checked at approval.** It uses the HYB-191 `starterCheck`: `administer_connectors` for bindings, `operate_collections` for adoptions and retirements. When the proposer has lost the right, the proposal is closed as `stale`, logged with `connector_proposal_closed` (`lost_right`), and the approval is refused with `approval_stale`. Source connections, keys and corrections keep their modules' own two-person rule. The bulk-impact store stays `rechecked: false`, because those module proposals are not re-checked this way.
- **The effective pointer is re-checked for retirements too.** A retirement approval checks the pointer recorded at proposal, as an adoption approval does; if it moved, the proposal is closed as `stale`.
- **Tests.** `TestApprovalsRecheckTheProposerAndThePointer` covers a binding whose proposer lost `administer_connectors`, and a retirement proposed before an adoption moved the pointer. Two mutations of these checks were each killed.
- **Second-workspace session: blocked.** The identity module bootstraps exactly one administered workspace (`ArmBootstrap` and `Bootstrap`). `Invite` requires an administrator of the target workspace, and no API creates a second workspace's administrator, so a real session in a second workspace cannot be opened in this installation. Isolation stays tested with records placed in `other-workspace`. A real two-workspace session test needs an identity capability first.
- **Availability limit only.** The in-memory binding, adoption and retirement proposals and the queued run requests are lost on a restart. Nothing is applied from them without a new approval or run, so a restart only makes the operator propose or run again. It cannot apply, count or leak anything.

# 16. Step 9 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185i` (branch `feat/HYB-185-step9-overlap`, main `e38f80ed`). Not committed; the financial review and the re-review of this step are still open.

## Files

- `modules/connectors/overlap.go` (new, 119 lines): `relations`, `countable` and `Attribution`.
- `registry.go`: `Effective` gains `Covered`, `CoveredBy` and `Overlapping`, and `Adopt` refuses a covered member (`covered_by_parent`).
- `types.go`: those fields, and `Config.CountStale` and `CountWithdrawn`.
- `journal.go`: both settings are journaled.
- `overlap_test.go` (new, 274 lines), and an extended `admission_property_test.go`.
- Server: the settings `connector_count_stale` and `connector_count_withdrawn` (0, 0–1). The reads in `connectorread.go` now return the real predicate and the coverage fields.

## The rules

Two subjects of one workspace are compared only when they have the same mode, provider, operation and `Kind`, and their half-open periods intersect. Each side needs an effective collection.

- **Same scope.** An intersecting different subject is `overlapping` on both sides (D05). This covers a containing period, a partial period, a second source account claiming the scope, and a second connection under the connection key. No authority rule picks a winner.
- **Coverage.** A member subject is `covered` by a parent subject when:
  - the parent's effective collection was collected through a binding that lists the parent scope among its `Scopes` and the member among its `Members`;
  - both periods are identical;
  - the member's period lies within its own membership period.
  The member is then not countable, `Adopt` of it is refused, and `Attribution(member)` returns the parent collection, its subject, its parts, and the membership period.
- **Member relations that are not coverage.** A member subject whose period differs from the parent's but intersects the membership is `overlapping` on both sides. A member outside its membership has no relation.
- **Countable.** Countable requires all of these:
  - an effective collection;
  - mode `provider`;
  - not covered, not overlapping, and no `conflicting` other;
  - not stale, unless `connector_count_stale`;
  - not withdrawn, unless `connector_count_withdrawn`. Withdrawn means the present answer is not `allowed`, or the present capability revision differs from the one the collection was collected under (the step 1 carry-forward).

## Why the read now returns the predicate

The predicate provably stays false while `AllowVerified` is false. A countable subject needs a completed provider-mode collection. `Complete` needs the B1 predicate, whose provider branch needs `allowed`, which needs a `Verified` capability, which `Declare` refuses without `AllowVerified`. Neither count setting can create such a collection.

The step 6 hardening is now applied: `Restore` refuses a recorded settings record with `AllowVerified=true` while the current configuration has it false. A journal therefore cannot bring a provider collection back. The read then returns `Countable`; a collection is countable only when it is its subject's effective collection.

## Deviations and inferences

- **Attribution.** It is at part level. The per-row member tag stays on the adapter's `Line.Member` and in the envelope store; the registry stores no rows.
- **Comparison.** It ignores the subject key's connection field. Two connections to one source under the connection key are therefore `overlapping`, not duplicates.

## Tests

- `TestAParentCoversItsMembersWithinTheirMembership`.
- `TestOtherOverlapNeverCounts`: five overlap shapes, release by retirement, adjacent months, another operation, another kind.
- `TestStaleAndWithdrawnCountOnlyWhenTheSettingsAllow`.
- `TestNothingCountsWithoutVerificationEvenWhenTheSettingsAllow`.
- `TestARecordedSettingThatAllowsVerificationIsRefusedWithoutIt`.
- **No double count.** `TestNoDoubleCountUnderParentMemberAndPeriodOverlap` (seed 1859) uses 120 rounds of random completions, adoptions, retirements and renewals, with random count settings. Its model of double counting is independent: the same scope, or a parent original of `conn-parent` and a member whose period intersects its membership. No two countable subjects double count, and nothing synthetic counts.
- **B1 predicate.** `TestTheAdmissionRuleHoldsInStartResumeAndComplete` now also checks that every countable subject is provider-mode, has verification on, and is `allowed` at the collected revision.
- **Server.** `TestTheReadsReportTheRealPredicateWhichStaysFalseWithoutVerification`.
- **Manual mutations.** Thirteen mutations were each killed, one after adding the other-kind case.

## Step 9 review carry-forwards

The financial change review approved step 9 with no blocking findings. Recorded:
- **Separate kinds (FD05).** Subjects of different `Kind` are never compared, so provider originals and pro forma for the same scope and period are both countable. Before counting feeds amounts, `countable` must be consumed separately per kind, never mixed.
- **Scope ids are unique per provider (assumption).** Coverage links parent and member by scope id, not by source account.
- **A non-countable parent still covers its member.** The result is a visible undercount, never a double count.
- **Cost.** `relations` scans every subject in the workspace on each `Effective` read, which is acceptable at the current limits.

# 17. Step 10 implementation

Implemented on 2026-11-30 in the worktree `/private/tmp/hyb185j` (branch `feat/HYB-185-step10-retention`, main `7224406b`). Not committed; the financial review of this step is still open.

## Files

- `modules/connectors/retention.go` (new): `Hold`, `ReleaseHold`, `Evict(retention, keep)`, `TombstoneOf` and `Emptied`. It adds the journal record kinds `hold`, `release_hold` and `evict`; `Start` refuses a tombstoned id (`tombstoned`), and `CollectionView.Held` is new.
- `modules/intake`: `References(workspace, collection)` reports whether any artifact's `Spec.Collection` names the collection.
- **Server:**
  - setting `connector_collection_retention_days` (3650, 30–36500);
  - `evictCollections` in the 30-second sweep loop;
  - commands `connectors.collection_hold` (`operate_collections`) and `connectors.collection_release` (`approve_collection_counting`);
  - a `spend_reset` journal record;
  - a bound on the proposal book.
- **Tests:**
  - `modules/connectors/retention_test.go`;
  - `modules/intake/references_test.go`;
  - `apps/api/server/collectorretention_test.go`.

## As designed

- **Eviction.** `Evict` removes only final collections whose last change is older than the retention. Final means superseded, inconsistent, abandoned, retired, or completed but not effective. It never removes:
  - a running or effective collection;
  - a held collection;
  - one the `keep` predicate names. The server passes `intake.References`, which covers collections referenced by `intake.Spec.Collection`.
- **Tombstones.** Each removal leaves a tombstone with the id, digest, final state, last change and eviction time, and the id is never reused.
- **Replay.** Eviction is journaled as the exact evicted ids per workspace, not recomputed. A recorded eviction that would remove a running, held or effective collection fails start-up closed.
- **Holds.** A hold is placed by one person and released only with `approve_collection_counting`.
- **Settings.** The retention value is a provisional installation default; D06 decides the final policy.

## Bounded maps

- **Lineage budgets.** A lineage budget is forgotten only when eviction has emptied its subject (`Emptied`), and the forgetting is journaled as `spend_reset`. A lineage that still has a collection keeps its budget. This keeps the cap on a source that keeps failing before `Start`.
- **Proposal book.** It keeps at most 1,000 records; closed ones go first, and pending ones are never dropped.
- **Already bounded.** Call gates (step 6) and the `Validate` cache (step 6) were bounded earlier.
- **Still never shrinking:** subjects (their known revision and correction history must outlive their collections) and tombstones (ids are never reused). See Residuals.

## Deviations and inferences

- **Holds are connector holds.** They are not linked to the preservation or retention holds of the server, which are keyed by customer and period, not by collection.
- **References.** Intake references are read from the charge producer's intake registry, the only one the server constructs.
- **Measuring age.** Age is measured from the collection's last state change.

## Tests

- **`modules/connectors`:** what eviction keeps; tombstones with digest; refusal to reuse an id; holds; `Emptied`; exact replay; a recorded eviction of an effective collection fails replay. Seven mutations were each killed.
- **`apps/api/server`:**
  - eviction survives a restart, including the tombstones and the forgotten budget, and refuses to reuse a tombstoned id;
  - holds by command keep a collection;
  - the proposal book is bounded.
  Three mutations were each killed.
- **Changed expectations:** the hold table gains 2 rows (254), and the connector definitions are 21.

## Review correction B1: eviction keeps the facts

The simpler correct option was chosen.

- **Corrections.** Each subject now keeps `highest`, the highest revision that ever completed, set at `Complete` and never lowered. `highestCompleted` reads it before scanning the remaining members. Evicting a higher completed or retired collection therefore cannot let a correction go below it. The field needs no new journal record: replay reaches it through the journaled `Complete` records, which run before any `evict` record.
- **Conflicts.** A completed collection that stands `Conflicting` against the effective one (same revision, different digest) is never evicted, and a recorded eviction of one fails replay. The conflict stays visible and keeps `countable` false until an operator retires one side; after that, the retired side may be evicted.
- **Hold release.** A hold release by the person who placed the hold is refused (`release_by_holder`). Releasing a collection that is not held is refused (`not_held`). The journal records the actor.
- **Tests.**
  - `TestEvictionKeepsTheFactsThatBlockCountingAndCorrections`: a conflicting collection is kept and the subject stays uncountable; after retirement it is evicted. A correction below an evicted completed revision is refused.
  - In `TestEvictionKeepsWhatMustBeKept` and `TestHoldsKeepCollectionsFromEviction`: release by the holder is refused, and release of nothing held is refused.
  - Three mutations of the fix were each killed.
- **Budget cap per retention period.** The call budget of a lineage is forgotten when eviction empties its subject. The cap of `connector_collection_call_budget` calls therefore applies per lineage within a retention period, not for all time.

# 18. Residuals

Everything below remains blocked, deferred or limited after steps 1–10.

## Owner decisions

- **D07 (provider verification and support claims):**
  - Real provider adapters, verification and `AllowVerified=true` are blocked. It is fixed false in production, and a journal that recorded it true is refused. No real profile is decided: every built-in profile is `undecided`.
  - Real invoice APIs, file paths, revision rules and quotas are blocked, and so is the TokenMeter and HawkEye full export contract (HB-05-D).
  - Every production source push is refused (`capability_not_permitted`), because `Permit` can never answer `allowed`. The push capability version `sources.push` is a provisional constant.
  - Turning verification on later requires a declarer field, so that a verifier can be required to differ from the declarer (step 1).
  - HB-05 acceptance, BILL01, COM01, PO07 and FD03 stay NOT_RUN. The synthetic scenarios are not acceptance evidence.
- **D05 (overlap authority):**
  - Containing, partial, two-account and two-connection overlap all stay `overlapping` and never count. Which side counts is undecided.
  - Counting conflicted collections is not offered.
- **D06 (retention):**
  - The final retention policy is undecided; `connector_collection_retention_days` (3650) is provisional.
  - Deletion of raw originals is undecided. Eviction removes registry records only, not envelopes or source files.
- **Python join (D05 and D07).** It stays blocked. The HB-184 rule "nothing may read both for one period" remains an operating rule.
- **Provisional defaults.** Every value in section 3 is a provisional installation default awaiting confirmation. Added during the build:
  - envelope decimal profile (18 integer digits, scale 9);
  - journal bound 256 MiB;
  - trust capacities;
  - count settings 0;
  - push skew 300 s and key life 365 days;
  - validation attempts 3.

## Before RT-01 `Apply` can be unblocked

- **Durable envelopes.** The envelope store is not journaled. After a restart, an effective collection has no stored envelopes, and re-collected rows are stored again.
- **Too-high revisions.** Stored envelopes keep a too-high `SourceRevision`; a later source correction at that revision or lower is refused as `revision_not_newer` (step 5).
- **Abandoned rows.** Rows from an abandoned too-high run that the corrected run does not repeat stay current envelopes without a lineage. Envelopes must count only through the effective collection.
- **Per kind.** `countable` must be consumed per `Kind`, never mixed (FD05). Coverage assumes scope ids are unique per provider.
- **Attribution.** It is part-level only; the per-row member tag lives in adapter lines and envelopes.

## Tests not possible or not run

- **A second-workspace session test.** It is blocked: identity bootstraps exactly one administered workspace, and `Invite` needs an administrator of the target workspace. Isolation is tested with seeded records only.
- **The TLS push listener.** It is untested, because tests bind no port. Only its configuration and the flag validation are tested.
- **Windows.** Ownership of the journal file and directory is not checked, and the Windows variants are vetted but never run.
- **Real systems.** No real provider, real certificate authority, network or quota was used.
- **Mutation runs.** These were manual and targeted per step, not a full mutation run.

## Availability and operations limits

- **Not durable across restarts.** Binding, adoption and retirement proposals, queued collection runs and the jobs registry are in memory. A restart loses them; it never applies them.
- **Trust diagnostics.** Trust refusal counts and the quarantine are not journaled.
- **Resuming.** `collection_resume` only marks a collection collecting again; a new run collects the lineage again.
- **Push retry window.** If storing fails after `Verify`, the same ids are refused until the skew window passes.
- **Torn last journal line.** Repairing it is a documented manual procedure (step 6). The hardening "the first journal record must be a settings record" is not implemented.
- **Never-shrinking maps.** Subjects and tombstones never shrink. `relations` scans every subject on each `Effective` read.
- **The `verified` refusal code.** A `verified` declaration answers `unsupported_capability`; `provider_verification_blocked` is only logged.

## Further residuals

- **Budget cap.** The call cap applies per lineage within a retention period (see above).
- **Hold scope.** Connector holds are not linked to the server's preservation or retention holds.
- **Intake references.** They are checked only in the charge producer's intake registry.
- **`Validate` cache.** It evicts by day only; it still answers `ErrLimit` when a single day fills 1,000 entries.
- **Trust rotation.** An approved trust rotation keeps the connection active and does not block `Start`; only the `Validate` cache key changes (an owner decision, step 2).
- **Connection subject key.** Two connections to one source under the connection key stand `overlapping` and never count.
- **Trust before connector replay.** Connector replay does not consult today's trust; the trust journal is restored first and governs new operations only.

## Fixed earlier, not open

- **Proposer recheck at approval.** It is in `connectorcmds.go:385` (`starterCheck`), with `TestApprovalsRecheckTheProposerAndThePointer`.
- **Retirement pointer recheck.** It is in `connectorcmds.go:394` (`pointerHolds`), with the same test.

Both were fixed in step 8 and are not open.

## Out of scope (unchanged)

- Screens S01, S02, S03 and P02.
- QA-02 final evidence.
- QA-07 role wiring (HB-182).
- Certificate issuance and rotation.
- Deployment.
- The HB-184 limits: a believed wrong page that never repeats; a contradiction after completion, recorded nowhere; two honest identical pages ending as `inconsistent`.

- **Release.** A person who placed no hold but holds `approve_collection_counting` can release alone. This is intended (step 10 re-review).
