---
type: Design
title: Evidence preservation store, reproducible bundles, scope holds and wiring for W-08
description: Records what of W-08 exists after HB-190 and designs the missing preservation store, encryption, AR-03 preservation, verified links to intake and normalize, scope holds, bundle correction, isolated reproduction, QA-02 and QA-06 bridges, registry exits, commands and screens as ten ordered, independently mergeable steps with provisional installation defaults.
status: stable
ticket: HYB-191
updated: 2026-11-30
---

# 1. Facts

Read on 2026-11-30 in the worktree `/private/tmp/hyb191` (branch `feat/HYB-191-preservation`, main `f91b11a3`). Planning: `docs/planning/v1.16/requirements.md:150-159` (HB-08), `work-breakdown.md:110-118` (W-08), `detailed-requirements.md:47-57` (AR-03), `:369-379` (QA-02), `:425-435` (QA-06), `retention-access.md:67-104`, `architecture.md:62-72`, `ui-design.md:117,158` (S05, P04). Prior design and record: `docs/features/HB-190/plan.md`, `verification.md`. The texts of DAT01, EX01, EX09 and REV04 are not in the planning files.

## Exists in modules, not wired

- `modules/evidence` (HB-190, 3,729 lines with tests). Nothing in the repository imports it: no Go file outside the package names `modules/evidence`. `apps/api/server/evidence.go` is the unrelated release-evidence screen (`perfgate`, `releasetrace`).
- It stores no bytes. A custody is the caller's report (`types.go:79-98`); `held` is the predicate in `artifact.go:127-143`, not reproduction (`HB-190/plan.md:41`).
- One `sync.Mutex` serves every workspace (`artifact.go:41-50`). Workspaces are created on first use with no limit (`artifact.go:97-104`). `Limits` has no workspace count (`types.go:345-360`). Deleted, purged, released and closed records count forever.
- Ten kinds in a fixed order (`types.go:46-60`). The seven required roles are a package constant (`types.go:62`). Holds name a fixed bundle list (`hold.go:31-83`). `Confirm` binds open gaps and does not refuse for them (`bundle.go:92-200`). The caller chooses product locations, and they are exclusive installation-wide (`artifact.go:113-116`). `Restrict` is installation-wide (`artifact.go:303-320`).

## Neighbouring modules that already cover parts of the ticket

- `modules/intake`: `Spec` carries `Original`, `Method`, `Role` (`original`/`derived`) and checks (`types.go:98-120`). `Verify(workspace, id, digest, verifier, evidence)` (`registry.go:374-400`) is the AR-03 eligibility step from HB-186. `ManifestView` has `Content` and `Attribution` digests and record counts (`types.go:249-260`). `ManifestRecord.Artifact` names the source artifact of each row (`types.go:226-234`).
- `modules/normalize`: `RevisionView` has no digest (`types.go:121-133`). A run records `ProfileID` and `ProfileRevision` (`read.go:21`, `run.go:168`).
- `modules/contracts` (HB-178) already stores the QA-02 states, `active`/`suspended`/`ended` and `none`/`pending_final`/`settled` (`types.go:131-150`). It also stores final evidence, `secured` with an opaque `Reference` or `missing` with a reason, owner and follow-up (`types.go:167-192`, `registry.go:253-298`). `Settle` refuses while a gap is unresolved (`registry.go:300-337`, `HB-178/plan.md:99`). Wired: `apps/api/server/contracts.go:691`. Nothing checks the `Reference`.
- `modules/plugins` already covers part of QA-06. It holds per-module storage rules: `Storage{Namespace, Owner, RetentionDays, Deletion, Migration}` with `delete_on_removal`/`retain_for_evidence` (`types.go:57-63,171-177`). A vulnerable version runs only in a verification workspace (`changes.go:98`, `tokens.go:91`). There is `MarkVulnerable` (`operations.go:253`). It is wired through `integrationseed.go`. There is no link to `evidence.Restrict`.
- `modules/retention` (P04, HB-43) has its own artifacts (class, tenants, anchor, stores), `requires` references, holds, deletion runs and tombstones (`types.go:108-126`). It is in memory (`server.go:383`; `retention.go` `retentionLedger = "in_memory"`), with read routes at `boundary.go:93-102` and commands in `retentioncmds.go:384-398` (holds under `AdministerInstallation`). It does not know `modules/evidence`.

## Wired in the server

- Source packets are registered in `intake` with `Location: "synthetic-memory"` and always `Role: Original` (`candidatesource.go:241`). The whole packet, `json.Marshal(packet)`, is kept in `sourceAssembly.Packet` (`candidatesource.go:170-178`, `candidatesourceflow.go:65`). Each intake artifact's `Bytes` is SHA-256 of that artifact's own body, `json.Marshal(raw)` (`candidatesource.go:233-241`, `approvalnormalized.go:127-134`), not of the packet. The per-artifact body is not kept after preparation. The server has no PDF/OCR or derived intake path.
- The charge approval builds a subject with digests `input`, `rule`, `mapping`, `attribution` and `result` (`financialsubject.go:126-158`). Every digest except `result` is `financialEvidenceDigest(kind, value)`: SHA-256 of `json.Marshal({"hb_financial_evidence_v1", kind, value})` (`financialsubject.go:49-54`). The values are these. `input` is the capture input provenance, not `ManifestView.Content`. `rule` is the pricing policy record. `mapping` is `{TargetDigest, MappingDigest, MappingKey, Revision}`. `attribution` is `{contract revision, billing profile, document key, lifecycle, pricing target}`. `result` is the candidate envelope digest. The subject target is `financialSubjectTarget`: workspace, customer, entity, contract, billing profile, provider, account, period, from and to (`financialsubject.go:169-174`). It is decided in `decideFinancialCharge` (`financialcharge.go:99-114`). That is the only "confirmed calculation" in the server (inferred). Approval is limited to the boot workspace (`financialcharge.go:23`, `financialchargecommands.go:33`).
- `issuance` has no renderer (`approvalseed.go:117`), so the server produces no issued `document` artifacts.
- Data-directory persistence follows one pattern. A subdirectory of `--data` (`cmd/hb-api/main.go:33`) is owner-only (0700), lock-owned (`owner` file created `O_EXCL`), and its files are 0600, regular, not symlinks, with one link, fsynced with their directory (`licensemode/durable_file.go:30-60`, `decisionledger/open_unix.go:19-37`; Windows variants in `open_windows.go`, `fs_windows.go`). Callers: `licensing.go:33,45`, `ledger.go:52`, `accesshistory.go:73`.
- Settings: integer `AccessSetting` rows (`settings.go:142`) and enumerated strings (`main.go:115`, `job_unknown_display`).

# 2. Decision

`modules/evidence` stays the one authority on what may be deleted. HYB-191 adds the bytes beside it, the links that make a verdict stronger than `held`, and the wiring. The owner's direction of 2026-11-29 applies: the service is in memory, external systems are synthetic, and every undecided value is an installation default recorded below.

- **Product store** (`modules/evidencestore`, new): a memory backend (constant for the pre-launch build). The store assigns every location itself (random 128-bit), so caller location conflicts disappear. `Put` streams bytes, computes SHA-256 and size, refuses a mismatch with the declared digest, encrypts and returns a receipt. `Get` decrypts and verifies the digest and size before it returns anything. A failed check reports `corrupted` to the registry. Bytes are lost on restart together with every registry, which is the owner's in-memory decision. Bytes are not written to disk, because nothing would survive to reference them after a restart. Files without records would become an uninventoried deletion liability (`retention-access.md:102`).
- **Remote stores**: two kinds only, `synthetic` (memory, test- and seed-driven) and `local_fs`. `local_fs` is a directory under `<data>/evidence-remote/<store>/` opened with the data-directory pattern. The product only reads it; fixtures write it. A remote instance becomes verified only through `Verifier`: the read-back digest and size match, and the store's declared retention lock covers T. `VerifiedUntil` is the declared lock end, and a re-check runs on a schedule. A failed re-check reports `verification_withdrawn`. Every other store kind is unverifiable by construction. No real remote system is ever called verified. `local_fs` verification is available only under `--seed sample` or in tests, because a local directory enforces no lock. It is refused otherwise (R5). Every read, command result and screen shows its verification as `declared, not enforced`.
- **Encryption**: AES-256-GCM per object, with a data key per installation generated from `crypto/rand` at start and held in memory. Each object gets a random 96-bit nonce. The AAD binds workspace, artifact, digest, location and key identifier. Sealing is single-shot up to the 64 MiB object maximum. After `Open`, the SHA-256 and size are checked again. The receipt carries the key identifier. An object whose key is unavailable reads as lost with the new loss reason `key_unavailable`. A key is destroyed only when no held instance uses it (`retention-access.md:102`).
- **Stored bytes per role** (R2): the roles and their bytes are listed in section 7 (R2). Each item's artifact digest equals the matching subject digest byte for byte, because the bytes stored are the exact JSON that the digest is computed over.
- **Holds from two registries**: a P04 hold in `modules/retention` that covers an evidence artifact (`HoldsCovering`, `exports.go:61`) blocks the purge and the shortening of every bundle that names it, as well as `DeleteArtifact`. Evidence holds, by list or by scope, do the same. Neither registry releases the other's hold.
- **Reproducible**: the new package `modules/evidencelink` imports `evidence`, `intake`, `normalize` and `decimal`. That keeps `evidence` free of producer packages, which is the HB-190 boundary. It writes canonical encodings of a manifest with its records, a mapping revision and a decimal profile. At confirmation it verifies them against the producers and the preserved bytes, and records the result in the bundle. `Inspect` gains the verdict `reproducible` (held, and every link verified). `Reproduce` reruns intake and normalize, and rating where the engine is the running build, in fresh registries with no shared state and no egress, and compares digests.
- **Deletion authority**: every evidence artifact is also registered in `modules/retention` (class `source` for originals and extractions, `final` otherwise; store `evidence-product`). Every non-purged bundle adds `requires` references. A retention run therefore sees `referenced` and cannot claim the artifact. Bytes go only after `evidence.DeleteArtifact` succeeds (HB-190 order). Alternative not taken: one merged registry. Rejected because retention and evidence have different keys (tenant lists against workspaces) and both are reviewed and merged.
- **Confirmation in the server** (R4): one evidence transaction under the workspace lock. `Begin` takes the lock and reads the clock once. `Check` evaluates every reason and every limit. Then `approvals.Decide` runs. `Commit` writes the bundle at the frozen `now` and cannot fail after `Check`; on a decision error, `Abort` writes nothing. `Recheck`, `Sweep`, `ReportLoss` and `DeleteArtifact` wait for the lock, so a loss lands after the commit and shows the bundle as `broken`, truthfully. Lock order: evidence workspace, then approvals. Approvals never calls evidence. A reject or a withdrawal seals nothing.

# 3. Provisional defaults

All are recorded for the owner's confirmation. A setting is read at start and stored in each bundle header, so a later change does not alter a sealed bundle.

| Decision | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| Retention period | 3650 days from confirmation (1–36500). This is a start-only seed: at start it registers the initial class `final` policy in `modules/retention`. New bundles take the period of the approved `final` policy. Lowering it later is a `retention.propose_policy` with an impact preview and a second approver, never a settings edit (`retention-access.md:82`) | setting `evidence_retention_days` (seed only) | HB-08 결정 필요; `retention-access.md:69,74,82`; `retentionMaxPeriod` |
| Key responsibility | the installation holds the data key, in memory, per process; customer-managed keys blocked | constant `installation` (the only value operable without KMS) | HB-08 결정 필요; `retention-access.md:102` |
| Remote store conditions | only `synthetic` and `local_fs` can be verified, and `local_fs` only under `--seed sample` or in tests; read-back digest and size match; declared lock end ≥ T; `VerifiedUntil` = lock end; shown as `declared, not enforced` | constant kinds and gate; setting `evidence_remote_recheck_hours` 24 (1–720) | HB-08 결정 필요; `architecture.md:66`; R5 |
| Required roles | the seven of HB-190; any non-empty list of known kinds | setting `evidence_required_roles` (list) | `HB-190/plan.md:70`; `types.go:62` |
| Confirm with open gaps | `bind`, the existing HB-190 behaviour: confirm and bind the gaps. `refuse` is available. **Flagged for the owner**: under `refuse`, a gap that can never close (an emergency revocation with no later source) blocks billing for that scope permanently | setting `evidence_confirm_open_gaps` | `HB-190/plan.md:65,77,140` |
| Hold forces a copy | `copy`: a hold enqueues product copies of remote-only items and is never refused for it. A copy that fails, over budget included, records a gap with the new reason `copy_failed`, the hold's placer as owner and the hold as follow-up. `report` only lists the items | setting `evidence_hold_copy` | `HB-190/plan.md:140` |
| Holds across registries | a P04 hold in `modules/retention` covering an evidence artifact blocks the purge and shortening of every bundle that names it, and `DeleteArtifact` | constant | `retention-access.md:88-90` |
| Lost key | an instance whose key is unavailable is lost with the new reason `key_unavailable` | constant | `retention-access.md:102`; RET-04 |
| Confirm with a restricted version | allowed, marked `isolated_only` | constant (HB-190 behaviour) | QA-06 |
| Current bundle | exactly one per financial target (`financialSubjectTarget`: customer, entity, contract, billing profile, provider, account, period, from, to): the latest bundle that is neither superseded nor purged. A second bundle for the same target must name the one it supersedes. Several targets may share a customer and period. Scope holds stay keyed by customer and period | constant | `HB-190/plan.md:81`; `financialsubject.go:169-174`; R3 |
| Correcting a bundle | `Supersede(old, new, reason)` with `wrong_items`, `wrong_subject`, `recalculated` or `confirmed_in_error`. Only `confirmed_in_error` may shorten the old retention to now, with two persons, an impact preview and no active hold | constant | `retention-access.md:82` (shortening needs a preview and approval) |
| Who may act | read: `View`; byte download: `Download`; place a hold: `AdministerInstallation`; release, purge, delete, shorten: proposer ≠ approver, both `AdministerInstallation`; restrict: `AdministerModules` | constant per command | `ui-design.md:59-63`; `retentioncmds.go:387` |
| Workspaces | 16 (1–1000) | setting `evidence_workspaces` | HB-190 exit |
| Per-workspace capacity | artifacts 100000, bundles 10000, holds 1000, gaps 10000 | settings `evidence_artifacts`, `evidence_bundles`, `evidence_holds`, `evidence_gaps` | HB-190 exit |
| Product store budget / object | 512 MiB (16–8192) / 64 MiB | setting `evidence_store_max_mib`; constant | inferred |
| Registry record retention | purged, deleted, released and closed records compact to tombstones 365 days (30–36500) after their end; a tombstone refuses identifier reuse | setting `evidence_record_days`; `evidence_tombstones` 1000000 | HB-190 exit |
| Product store backend | memory | constant (pre-launch, owner 2026-11-29) | owner direction |
| Concurrent reproductions | 1 per workspace, 4 per installation; a busy request is refused with `dependency_unavailable` (retry) | constants `reproductionsPerWorkspace`, `reproductionsPerInstallation` | inferred (step 9 review) |

# 4. Steps

Each step merges on its own with `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green. Steps 1–5 touch modules only. Step 5 adds one exported function to `modules/intake`. Steps 6–10 touch the server or the console. Order: 1 → 2 → 3, then 4 and 5 (independent of each other), then 6, 7, 9, 10. Step 8 is blocked.

## Step 1. Registry exits: workspaces, locks, tombstones, receipts, the transaction (~800 lines). Review: tenant

Files: `modules/evidence/{artifact,bundle,hold,read,types}.go`, new `compact.go` and `tx.go`, and tests. `Limits.Workspaces` and `Limits.Tombstones`. Two-level locking: an installation `RWMutex` for the workspace map, product locations and restrictions, then a per-workspace mutex. The order is fixed (installation then workspace), and the installation lock is held only to look up or reserve. Store-assigned product locations: both `Register` (first custody, `artifact.go:170,188`) and `AddCustody` accept a `product` custody only with a receipt that the store's `Receipts` interface confirms for that workspace, artifact, digest and location. `DeleteArtifact` returns a one-use deletion token per product instance, required by `Remove` in step 2. `Begin`/`Check`/`Commit`/`Abort` (R4): `Check` evaluates the reasons and then every limit, including `ErrLimit` for bundles (`bundle.go:168-174` checks it after the reasons), so `Commit` cannot fail. `Compact(now)` turns ended records into tombstones after the record days. Invariants: no bundle that is not purged names a deleted artifact (HB-190). A tombstone answers a repeat with conflict, never with success. Operations in different workspaces never wait on each other's workspace lock. A report waits while a transaction holds the workspace lock. Refusals: a new workspace beyond the limit (`ErrLimit`); a tombstone set that is full (`ErrLimit`, nothing compacted); reuse of a tombstoned identifier (`ErrConflict`); a product custody whose receipt the store did not issue, in `Register` or `AddCustody` (`ErrRejected`).

## Step 2. Product store, digest verification, encryption (~800 lines). Review: security

Files: `modules/evidencestore/{store,memory,crypto,types}.go` and tests. `Put(workspace, artifact, digest, size, reader)` returns a receipt (location, key identifier, sealed size). Sealing is AES-256-GCM, single-shot, at most 64 MiB, with a random 96-bit nonce per object and AAD = length-prefixed workspace, artifact, digest, location and key identifier. `Get` opens the object, then checks SHA-256 and size, and returns verified plaintext. A failure reports `corrupted`, or `key_unavailable` when the key is gone (a new `LossReason`, `types.go:117-129`). `Remove(receipt, deletion)` requires the registry's deletion token. `Sweep()` re-reads and reports corrupt objects. Invariants: bytes are returned only when SHA-256 and size equal the registered values. The location is unique across the installation. A removed object is never readable again. Plaintext is never kept after `Put` returns. The key never appears in an error, receipt or log. Refusals: a digest or size mismatch (nothing stored), the object or the budget too large (`ErrLimit`), a key that is unavailable, a removal without a token.

## Step 3. Remote stores and the verifier (~700 lines). Review: security

Files: `modules/evidencestore/{remote,localfs,localfs_unix,localfs_windows,verify}.go` and tests. `local_fs` opens `<data>/evidence-remote/<store>` with the data-directory checks (0700, owner, no symlink, one link) and reads only. Its descriptor (`store.json`) declares a lock end per object. `Verify(custody)` returns `VerifiedUntil` or a withdrawal. `Recheck` runs every `evidence_remote_recheck_hours` and reports `verification_withdrawn` or `deleted` to the registry. `local_fs` is constructed only with a `Synthetic` flag that the server sets only under `--seed sample` and tests set themselves. Every verification it yields carries `Enforced: false`, which reads and screens show as `declared, not enforced`. Invariants: a store kind other than `synthetic` or `local_fs` never yields a verification. A verification never ends after the declared lock. Refusals: `local_fs` without the synthetic flag, a path outside the store, a symlink, a wrong mode or owner, a digest mismatch, a lock before T.

## Step 4. Scope holds, current bundle, correction, configurable rules (~900 lines). Review: financial, tenant

Files: `modules/evidence/{hold,bundle,read,types}.go` and tests. `HoldSpec.Scope{Customer, Period}` as an alternative to a list. A scope hold protects every bundle of that scope, those confirmed later included. `Inspect` names the holds that protect. `Config{Required, OpenGaps, HoldCopy}` is passed at construction. `Confirm` refuses with `open_gap` under `refuse`. `BundleSpec.Target`, an identifier, and `Supersedes`, with the reason `current_exists`. `Supersede`/`Shorten` take two actors. `Current(workspace, target)`. `PlaceHold` returns `CopyNeeded` (the remote-only items) under `copy`. The gap reason `copy_failed` is added. An external-hold hook (`Held func(artifact) bool`) lets the server report P04 holds. Invariants: at most one current bundle per target. A superseded bundle stays protected by its own retention unless it was shortened. Shortening and purge are refused while any hold protects the bundle, whether a list hold, a scope hold or an external P04 hold on one of its artifacts. Refusals: self-approval, shortening under a hold, superseding a bundle of another target or another workspace, superseding a purged bundle.

## Step 5. AR-03 preservation and verified links (~850 lines). Review: financial

Files: `modules/evidence/types.go`, which appends the kinds `source_extraction` and `extraction_verification` after `document` so that v1 digests stay unchanged, plus `Links` on `ArtifactSpec`. New `modules/evidencelink/{encode,verify}.go` and tests. Rules: a `source_extraction` item requires its `source_original` and an `extraction_verification` that links both, in the same bundle (reason `link_missing`). The linker checks the intake artifact: `Role` derived; `Original` is the original's intake identifier; the extraction item's digest equals the intake `Spec.Bytes`; and `Verification` is present with that evidence identifier. `Verification.Digest` is the record digest of the staged rows (`registry.go:395`), not a byte digest, so it is compared with the sealed artifact's record `Digest`. The manifest, mapping, profile and subject bytes follow the R2 table. `modules/intake` gets an exported `ContentDigest(records)`, the same computation as `manifest.go:191`, so the linker can recompute `ManifestView.Content`. Every `ManifestRecord.Artifact` must be a `source_original` item whose digest equals that artifact's intake `Bytes` (R1). Invariants: `reproducible` implies `held` and every link verified at confirmation, and losing an item turns it back into `broken`. Refusals: a derived source without a verification, a manifest whose records name an artifact that is not an item, a profile revision mismatch.

## Step 6. Isolated reproduction and restricted versions (~700 lines). Review: security, financial

Files: `modules/evidencelink/reproduce.go`, a bridge in `apps/api/server/evidencerestrict.go`, and tests. This step touches the server. `Reproduce(bundle, store, rater)` reads preserved bytes and builds fresh `intake`/`normalize` registries with the bundle's mapping and profile. The rater is injected: the server passes a wrapper of `rateCandidateInput` (`approvalproducer.go:215`), so `evidencelink` does not import the server. Where the `engine` item equals the running build identifier, it reruns rating through the rater. It compares the manifest content, the normalized rows and the result digests. Outcomes: `reproduced`, `differs` with the first differing digest, or `not_reproducible` with `engine_unavailable`, `restricted_operational` or `not_held`. `plugins.MarkVulnerable` and `ConfirmMark` call `evidence.Restrict(module, plugin@version)`. A bundle that is `isolated_only` reproduces only in the plugins verification workspace context. Invariants: reproduction writes nothing to any operational registry. Downloading a `document` or `result` never depends on reproduction. Refusals: an operational context with a restricted item, an engine version other than the running build.

## Step 7. Server preservation service and charge confirmation (~900 lines). Review: financial, tenant

Files: `apps/api/server/{preservation,preservationseal,preservationretention}.go` and tests. Also touches `candidatesource.go`: `sourcePrepared` keeps each artifact's `body`. Constructed at `New` with the step 1–3 limits and the settings of section 3, in memory, for the boot workspace. The bytes of each role follow R2: each artifact body at source registration, the manifest at publication, and the rest at capture. The engine descriptor is built from `debug.ReadBuildInfo` (inferred). On approve, the R4 transaction runs with `Target` = `financialSubjectTarget`, and the customer and period come from the same input (`financialsubject.go:169-174`). Retention comes from the approved `final` policy, which the setting seeded. Every artifact goes into `modules/retention` with `requires` references, and P04 holds reach step 4's hook through `HoldsCovering`. A hold under `copy` runs copies; a failed copy records `copy_failed`. Invariants: an approved charge has exactly one bundle, the current one for its target. Rejecting or withdrawing writes no bundle. Each subject digest equals the digest of its R2 item. Refusals: approval with an item not held, with an open gap under `refuse`, at the bundle limit, or for another workspace. All of them come before `Decide`.

## Step 8. QA-02 bridge: blocked

Blocked, with the reasons recorded:
- A secured contract record covers days up to `CoveredUntil` (`contracts/types.go:184-192`), while a bundle covers one period. Which bundles make up the coverage is undefined.
- How a contract maps to an evidence customer is not defined in planning. `contracts` takes no customer (`HB-178/plan.md:28`).
- Writing to two registries (contract evidence and evidence gaps) needs idempotent shared identifiers and recovery from a partial write. Neither is designed.

The contract states stay as they are. `secure_before_withdrawal` and `record_emergency` are not built. Evidence gaps keep being recorded through `RecordGap` (step 9).

## Step 9. Commands, permissions, reads (~800 lines). Review: tenant, security (permission and public contract)

Files: `apps/api/server/{preservationcmds,preservationreads}.go`, `boundary.go`, `trusthold.go`, and the OpenAPI document where reads are declared. Commands `preservation.{place_hold,propose_release,approve,withdraw,extend,supersede,propose_shorten,purge,delete_artifact,restrict,record_gap,close_gap,reproduce}` with the permissions of section 3 and rationale required. Reads under `/api/v1/preservation/` for bundles, items, current, exposed, gaps, holds and stores, each paged with totals. There is a separate `download` route that checks `Download` on every request and the current state (`retention-access.md:59`). Invariants: the workspace comes from the authenticated context only. Another workspace answers not found. No read shows an installation-wide count or state: taken product locations, the total of restrictions, workspaces and tombstones. A workspace sees only the restrictions that match its own artifacts. No response carries a location of a remote store as a URL, or a key. A `local_fs` verification is shown as `declared, not enforced`. Refusals: self-approval, a missing rationale, download of an item that is not held.

## Step 10. Screens S05 and P04 (~700 lines). Review: ui-designer design review; the owner verifies the screens

Files: `apps/console/src/modules/sources/pages/evidence/*` and the P04 retention module. S05 gets a bundle panel with verdict, rerun mode, items, at-risk items, gaps and download, and the `declared, not enforced` label on `local_fs` verifications. P04 gets holds by scope, deletions blocked by reason, and exposed bundles. Loading, empty, failed and refused states in English, Korean and Arabic, following `service-screen-style.md` and the terminology guide. Logic tests by root; rendered acceptance by the owner.

# 5. Tests

- Steps 1–5: literal tables for every refusal above. Properties with a fixed seed over random histories that include compaction, scope holds, supersession and shortening, against the HB-190 reference model extended for them. Invariants after each step: none of the HB-190 invariants breaks; at most one current bundle per target; `reproducible` implies `held`; a tombstoned identifier is never accepted again.
- Store (steps 2–3): flipped bytes, a truncated object, a wrong key, a removal without a token, and a budget at the edge. `local_fs` with a symlink, mode 0644, a foreign owner (Unix), a hard link, a lock that ends before T, and a file removed between verify and recheck, all done for real on the filesystem in a temporary data directory. Windows variants are compiled. Only macOS is executed, and that is recorded.
- Concurrency under the race detector: two workspaces in parallel without waiting on each other; deletion against confirmation; scope hold against purge; recheck against download.
- Acceptance at package level (HB-08): after every remote instance expired, was deleted or lost access, a bundle with product copies is still `reproducible`, `Reproduce` returns `reproduced`, and a download returns identical bytes. AUD-AR-03: an extraction whose decimal was misread is refused without verification evidence. AUD-QA-06: after a plugin is removed, `document` and `result` items still download, and a restricted engine is refused in operation.
- Server (steps 7–9): approve, reject and withdraw paths; digests equal across subject and bundle; another workspace not found; a permission denied for every command.
- Review additions:
  - GCM: a ciphertext swapped between two objects, and a changed AAD field, both fail to open.
  - A forged product receipt is refused in `Register` and in `AddCustody`; `Remove` without, or with a reused, deletion token.
  - A start with a lower `evidence_retention_days` changes no sealed bundle. A lower `final` period without a second approver leaves new bundles at the old period.
  - Under `refuse`, an emergency gap with no later source keeps approval refused (documents the owner flag). Under `bind`, the same approval seals and binds the gap.
  - A hold copy over budget records `copy_failed`.
  - A P04 hold blocks evidence purge and shortening.
  - A second charge for the same customer and period but another contract or account gets its own current bundle; a second charge for the same target without `Supersedes` is refused.
  - Workspace reads show no installation-wide counts.
  - `local_fs` is refused without the synthetic flag.
- R4 races (step 7), with a barrier in the test: (a) `Recheck` withdrawing a verification, and (b) `Sweep` marking an item corrupt, each released between `Check` and `Decide` and between `Decide` and `Commit`. In every order, either the approval and its bundle both exist, the bundle possibly `broken` afterwards, or neither exists. Also the bundle limit reached by a parallel confirmation and a `Decide` error after `Check`: no bundle and no approval.
- R1 and R2 (step 7): each `source_original` digest equals its intake `Bytes`, and each subject digest equals its R2 item, recomputed from the stored bytes.
- A mutation run per module step, by script, with results appended and never overwritten (`mutation-runs-fill-the-disk`).

# 6. Out of scope and blocked

Blocked, recorded and not simplified:

- Real remote stores (object lock, immutable blob, customer WORM): no adapter and no permission to connect. Their verification is never claimed.
- Customer-managed keys and KMS: no external key service. Only the `installation` key is operable.
- Persistence of the registry and the product store across restarts: excluded by the owner for pre-launch. `local_fs` remote fixtures do not survive a restart (the store key lives only for one process, so local_fs records written before a restart read as unavailable and are withdrawn), but the product neither owns nor deletes them.
- Running an old engine or module binary in isolation: there is no isolated execution environment. Only the running build reproduces (`engine_unavailable` otherwise).
- AR-03 in the server: there is no PDF/OCR or derived intake path (`candidatesource.go:241`). Only the module and the linker are built.
- The QA-02 bridge (step 8): coverage spans, the contract-to-customer mapping and two-registry recovery are undefined. Ordering against an actual withdrawal of source access is also blocked, because no server operation withdraws source access (`modules/connectors.AccessLost` is unwired).
- Enforced immutability of `local_fs`: a local directory cannot enforce a retention lock. Its verification is synthetic, gated to the sample seed and tests, and shown as `declared, not enforced` (R5).
- `document` items from issuance: the renderer is unavailable (`approvalseed.go:117`).
- Archive tiers, restore requests and backup expiry for evidence (`ui-design.md:117,158`, `retention-access.md:94-96`): not designed here.
- Multiple workspaces in the server: approval runs for the boot workspace only. The module limits allow more.
- The legal retention period: 3650 days is an installation default, not legal advice (`retention-access.md:69`).
- System acceptance: DAT01, EX01, EX09, REV04, AUD-AR-03, AUD-QA-02 and AUD-QA-06 stay NOT_RUN at system level, because their texts are absent and no real store or source is involved.

Not in this ticket: the external-app parts of QA-06 (`plugins`), settlement logic itself (`contracts`), and screens beyond S05 and P04.

# 7. Review conditions

The independent design review (2026-11-30, by reading) approved with conditions: five blocking findings, B1–B5, and non-blocking items. The resolutions are folded into sections 2–6 and summarized here.

## R1 (B1): source bytes

Intake `Bytes` is SHA-256 of each artifact's own `json.Marshal(raw)` (`candidatesource.go:233-241`), not of `Packet` (`candidatesource.go:170-178`). Step 7 keeps each artifact's body in `sourcePrepared` and stores that body as the artifact's `source_original`, so its item digest equals intake `Bytes` exactly. The packet itself is not stored as evidence: its run spec reaches the bundle through the manifest and mapping items.

## R2 (B2): bytes per role and the subject digests

| Role | Artifact | Stored bytes | Digest equals |
| --- | --- | --- | --- |
| `source_original` | one per intake artifact | that artifact's `json.Marshal(raw)` | intake `Spec.Bytes` |
| `input_manifest` | the intake manifest | canonical `{"hb_evidence_manifest_v1", ManifestView, records}`; `ContentDigest(records)` must equal `ManifestView.Content` | the SHA-256 of those bytes |
| `input_manifest` | the subject input | `json.Marshal({"hb_financial_evidence_v1","input",provenance})` | `Digests["input"]` |
| `mapping` | the normalize revision | canonical `{"hb_evidence_mapping_v1", RevisionView}` | the SHA-256 of those bytes |
| `mapping` | the subject mapping | the `financialEvidenceDigest` wrapper of `{TargetDigest, MappingDigest, Key, Revision}` | `Digests["mapping"]` |
| `attribution` | the subject attribution | its wrapper bytes | `Digests["attribution"]` |
| `policy` | the subject rule | the wrapper of the pricing policy record | `Digests["rule"]` |
| `policy` | `decimal_profile` | canonical `ProfileSpec` with ID and revision | must match the run's `ProfileID`/`ProfileRevision` |
| `engine` | the running build | canonical build descriptor (inferred) | the SHA-256 of those bytes |
| `result` | the candidate envelope | `chargeRecord.envelope` | `Digests["result"]` (`approvalproducer.go:195-203`, sha256 of the envelope) |

Step 5 verifies the links between the producer encodings (manifest, revision, profile). Step 7 verifies that each subject digest equals the digest of its subject item. Both rest on this one table.

## R3 (B3): the current bundle is keyed by the financial target

`Current` is keyed by `financialSubjectTarget`: customer, entity, contract, billing profile, provider, account, period, from and to (`financialsubject.go:169-174`). Scope holds stay keyed by customer and period. A test covers a second charge for the same customer and period.

## R4 (B4): no approval without its bundle

`Check` and `Commit` run under one workspace lock that losses, rechecks, sweeps and deletions also take. `Check` evaluates the reasons and every limit, the bundle limit included. `Commit` uses the frozen `now` and cannot fail, and `Abort` writes nothing. Races are tested in both orders (section 5).

## R5 (B5): `local_fs` is synthetic

Verification of `local_fs` is available only under `--seed sample` or in tests. It carries `Enforced: false` and is shown as `declared, not enforced`. Enforced immutability is listed as blocked.

## Non-blocking items

- **Encryption:** the parameters are in step 2.
- **New reasons:** `key_unavailable` and `copy_failed`, and the deletion token (steps 1, 2 and 4).
- **Receipts:** checked in `Register` as well as `AddCustody` (step 1).
- **Verification digest:** `Verification.Digest` is compared as a record digest (step 5).
- **Step 6:** stated to touch the server, with an injected rater.
- **Step 8:** blocked.
- **Holds across registries:** a P04 hold blocks evidence purge and shortening (section 2 and the defaults).
- **Step 9 reads:** no installation-wide counts.
- **Retention seed:** a lower period goes through a retention proposal.
- **Open gaps:** `bind` is the default, flagged for the owner.

## Steps that may start

Steps 1, 2 and 3, in that order. Steps 4 and 5 may follow step 1 in parallel worktrees. Steps 6, 7, 9 and 10 follow. Step 8 waits for the owner's decision on the blocked points. Each step's change review uses the review marked in its heading.

## Re-review conditions (2026-11-30)

The re-review approved the design: B1–B5 are all resolved. These conditions are due in the step named:

1. **Lock order (step 7).** Read the P04 holds through `retention.HoldsCovering` before taking the evidence workspace lock. Never call evidence while holding the retention lock.
2. **Retention tenant mapping (step 4).** `HoldsCovering` filters by class only. Step 4 defines how an evidence artifact maps to a retention tenant and artifact (tenant-security.md:3).
3. **Role markers (step 5).** A bundle can hold two `input_manifest`, two `mapping` and two `policy` items. Each item carries an explicit marker, `producer_encoding` or `subject_wrapper`, which the linker uses.
4. **Byte-exact digests (step 7).** `financialEvidenceDigest` returns the exact bytes it hashes, and those bytes are what is stored, so stored bytes and subject digests cannot drift apart.
5. **Panic safety (step 7).** Commit and Abort run from a deferred call, so a panic cannot leave the workspace lock held.

**Order of steps:**
- steps 1, 2 and 3, in that order;
- then steps 4 and 5;
- then steps 6, 7, 9 and 10.

Step 8 stays blocked until the owner decides.

# 8. Step 1 implementation

Branch `feat/HYB-191-step1-workspaces`, worktree `/private/tmp/hyb191a`, base main `410510d9`. Scope: `modules/evidence` only. Nothing outside the package imports it.

## What was built

- **Limits** (`types.go`): `Workspaces`, `Tombstones` and `RecordDays` (1–36500). `NewRegistry(limits, clock, receipts)` refuses a nil `Receipts`.
- **Locks** (`artifact.go`): an installation `sync.RWMutex` guards the workspace map, product locations, restrictions and the tombstone count. Each workspace has its own `sync.Mutex`, its own monotonic `now` and its own loss counter. A new workspace beyond `Workspaces` is refused with `ErrLimit` (`obtain`). Reads and refused writes do not create workspaces, except that an otherwise valid `Register` that then meets a taken location leaves its new, empty workspace in place.
- **Receipts** (`artifact.go`): `Receipts.Confirm(workspace, artifact, digest, location, receipt)`. `Register` and `AddCustody` accept a new `product` custody only when the store confirms the receipt. Otherwise they return `ErrRejected` and write nothing. The check runs before the taken-location check, so another workspace cannot probe a location. Repeats, conflicts and unknown artifacts are answered without asking the store.
- **Deletion tokens** (`artifact.go`): `DeleteArtifact` returns `Deletion{Blocking, Tokens}` with one random token (`crypto/rand.Text`) per product instance, lost ones included. A repeat returns the unused tokens. `ConsumeDeletion` compares in constant time and accepts a token once (`ErrConflict` afterwards).
- **Transaction** (`tx.go`): `Begin` takes the workspace lock and reads the clock once. `Check` evaluates validation, the item limit, tombstones, repeats, the reasons and then the bundle limit, and writes nothing. `Commit` writes the checked bundle at the frozen time and fails only without a successful `Check`. `Abort` writes nothing and is idempotent, so `defer tx.Abort()` is safe after `Commit` and on panic. `Confirm` runs this sequence.
- **Compaction** (`compact.go`): `Compact()` tombstones records that ended at least `RecordDays` before each workspace's clock: deleted artifacts whose tokens are all used, purged bundles, released holds, and closed gaps that no live bundle binds. The whole tombstone budget is checked before anything is written (`ErrLimit`, nothing compacted).
- **Tombstones**: every write that names a tombstoned identifier returns `ErrConflict`, repeats included. Reads return `ErrNotFound`. A bundle item naming one is refused as `deleted_artifact`, and a hold naming one is refused as `ErrRejected` at that position. Locations of compacted artifacts stay reserved.

## Deviations from the step text

1. **Lock nesting.** The installation lock is a leaf: it is never held while a workspace lock is awaited. It is taken alone to look up or create a workspace. Inside a workspace lock, it is taken only briefly to reserve a location or read restrictions. A strict installation-then-workspace nesting would let a held transaction block other workspaces.
2. **The compaction clock.** `Compact` takes no time argument. It reads the registry clock, so a caller cannot compact early. `RecordDays` is a limit (setting `evidence_record_days`). Step 1 named only `Workspaces` and `Tombstones`.
3. **A compaction race.** The installation-wide budget check covers the ordinary case. If records become due between the check and the writes, the over-budget workspace is refused whole, and workspaces already compacted stay compacted.
4. **Calls to the store.** `Receipts` is never called while a registry lock is held. `AddCustody` reads the digest, releases the lock, confirms, then relocks and checks again.
5. **Tests.** The HB-190 reference model was not extended for compaction. A separate seeded random history over two workspaces checks that tombstoned identifiers are never accepted and that no live bundle names a deleted artifact. Existing tests use a pattern-accepting receipt book. Receipt binding is tested with a strict book.
6. **A same-goroutine call.** A caller that holds a `Tx` must not call the registry for the same workspace from the same goroutine, or it deadlocks. Step 7 must respect this.

## Verification (2026-11-30, macOS)

`go build ./...` passed. `go vet ./modules/evidence/...` passed. `go test -race -count=1 ./modules/evidence/...` passed (`ok`, 3.7 s). `gofmt -l` reported no files. No file exceeds 501 lines. No mutation run was performed for this step.

## Step 1 review (2026-11-30): approved with conditions

**Lock order, as built.** The design text earlier said "installation then workspace"; that is corrected here. Every path takes the workspace lock first and the installation lock second, briefly. No path holds the installation lock while it waits for a workspace lock.

**Conditions:**
- **Step 7:** call `defer tx.Abort()` straight after `Begin`. Never call the registry for the same workspace inside an open transaction, because that deadlocks the goroutine.
- **Partial compaction:** `Compact` can return `ErrLimit` after earlier workspaces were already compacted. This partial result is the accepted behaviour; it is not "nothing compacted".

**Recorded limits:**
- **Shared tombstone counter.** One installation-wide counter means one workspace can exhaust it for all others.
- **Unbounded location index.** `locations` grows without limit and is never compacted.
- **Empty workspaces.** A refused `Register` or gap can leave an empty workspace counted against the workspace limit. This is acceptable while the workspace comes from the authenticated context.
- **Unknown workspace.** `Begin` on an unknown workspace locks a detached empty workspace. It is harmless; returning `ErrNotFound` is a later cleanup.

# 9. Step 2 implementation

Branch `feat/HYB-191-step2-store`, worktree `/private/tmp/hyb191b`, base main `71ff4d7a` (step 1 included). Scope: new `modules/evidencestore` and one loss reason in `modules/evidence`.

## What was built

- **Store** (`store.go`, `memory.go`): `New(Config{BudgetMiB})` with the budget 16–8192 MiB (setting `evidence_store_max_mib`, default 512). The backend is the constant `memory`. `Put(workspace, artifact, digest, size, reader)` reserves the sealed size against the budget, reads exactly `size` bytes, refuses a short or long source or a SHA-256 mismatch with `ErrRejected` (nothing stored, reservation released), and returns `Receipt{Location, KeyID, Sealed, Receipt}`. Locations (`pl-` and 128 random bits) and receipt tokens (`rc-` and 128 random bits) come from `crypto/rand`. A location is refused only while an object holds it. Removed locations are not remembered: with 128 random bits, reuse is negligible. The plaintext buffer is cleared before `Put` returns.
- **Encryption** (`crypto.go`): one AES-256-GCM key, generated from `crypto/rand` at `New` and held only as a `cipher.AEAD`; the raw key bytes are cleared after setup. The key identifier is `installation:` and 64 random bits (constant `KeyResponsibility = installation`). Each object has a random 96-bit nonce. **Nonce limit:** every seal under a key, copies included, is counted, and the store refuses with `ErrLimit` once a key has sealed 2^32 objects (`MaxSealsPerKey`), the bound for random 96-bit GCM nonces. Each seal attempt is counted before sealing, so a refused or retried attempt still uses up budget. The AAD is a domain label followed by workspace, artifact, digest, location and key identifier, each prefixed with its 8-byte big-endian length. Sealing is single-shot; an object over 64 MiB (`MaxObject`) is refused with `ErrLimit` before any byte is read.
- **Reads**: `Get(workspace, artifact, digest, location)` answers `ErrNotFound` when any of the first three does not match the object, so another workspace cannot read or probe it. It checks the nonce and sealed lengths, opens, then checks size and SHA-256 again. An unknown key identifier gives `ErrKeyUnavailable` and reports `key_unavailable`. Every other failure gives `ErrCorrupted` and reports `corrupted`. The object is then marked failed and `Confirm` stops confirming it. `Sweep()` re-reads every object and returns the failures it reported.
- **Copy**: `Copy(workspace, artifact, digest, location)` reads through the verified `Get` and stores the bytes again under a new location, nonce and receipt. A copy of a corrupt object is refused.
- **Step 1 integration**: `Store` implements `evidence.Receipts`. `Bind(ledger)` attaches the registry once, after `NewRegistry(limits, clock, store)`. `Remove(workspace, receipt, token)` answers not found when the workspace is not the object's, so a leaked receipt cannot remove another workspace's object. It requires the receipt token and the registry's deletion token for that location, consumes it through `ConsumeDeletion`, and only then drops the object. A used token answers `ErrConflict`. No registry call runs while the store lock is held.
- **Registry** (`modules/evidence`): the loss reason `key_unavailable`. It is refused for a remote instance, as `verification_withdrawn` is refused for a product one.
- **Key exposure**: no logging. `Store` and the key ring implement `fmt.Formatter` and print a fixed redacted text. Receipts, errors, sweeps and failures hold no key material.

## Deviations from the step text

1. **`Get` signature.** It takes the digest as well as the workspace, artifact and location, and refuses a mismatch as not found, so a caller's registered digest is checked against the object record.
2. **`Copy`.** The step text names no copy operation. `Copy` duplicates an existing product object with verification. Copies from remote stores belong to step 3 and step 7 and use `Put`.
3. **Binding.** The registry needs the store at construction, and the store needs the registry to report losses and consume tokens, so the store is bound once with `Bind`. `Get`, `Copy`, `Remove` and `Sweep` refuse with `ErrInvalid` until it is bound. `Put` and `Confirm` work before.
4. **`Remove` signature.** It takes the workspace, the `Receipt` and the registry's `DeletionToken`. The token's location must equal the receipt's.
5. **Failure is sticky.** After a failed check, the object answers the same error on every later read without opening again, and the loss is reported again each time (the registry treats a repeat as idempotent).
6. **Retired locations** are not kept (security review condition 3), because 128-bit random locations make reuse negligible.

## Recorded limits

- **Zeroing.** Clearing is best-effort only. `clear` empties the buffers the store owns: the key material after setup, and the plaintext in `Put`, `Copy` and `Sweep`. The AES round keys stay inside the `cipher.AEAD` for the life of the process. The Go garbage collector may have copied any buffer before it was cleared. Plaintext returned by `Get` belongs to the caller, and the store does not clear it.
- **`key_unavailable` in production.** The build has one installation key that is never removed, so `key_unavailable` cannot occur in production; only tests produce it. Reads and screens must not suggest that a key can be lost, rotated or recovered.
- **Nonce limit.** 2^32 seals per key. There is no rotation, so a store that reaches the limit refuses every further `Put` and `Copy` until the process restarts with a new key.

## Tests

Round trip and copy; cross-workspace, cross-artifact and wrong-digest reads not found; `Put` refusals with no state left; over-size refused without reading; the budget edge (two objects fill 16 MiB exactly, a third is refused, a removal frees space); a 64 MiB object; tampered ciphertext, tag, nonce and truncation as `corrupted`; ciphertexts swapped between locations, artifacts and workspaces, and each changed AAD field, failing to open; a wrong and a deleted key identifier as `key_unavailable`, reported and swept; a resealed authentic object whose bytes or size differ from the digest refused after `Open`; 5,000 objects with unique nonces, locations and receipts; forged receipts refused in `Register` and `AddCustody`; a leaked receipt that cannot remove another workspace's object; the seal limit, lowered to 3 for the test and refusing both `Put` and `Copy` (default 2^32 asserted); the deletion token flow (before deletion, wrong location, forged, wrong receipt, empty, success, repeat, a token used elsewhere); concurrent put, register, get, delete, a raced double removal and sweeps under `-race`; the key absent from every `fmt` verb of every exported type and from every error.

## Verification (2026-11-30, macOS)

`go build ./...` passed. `go vet ./modules/evidence/... ./modules/evidencestore/...` passed. `go test -race -count=1 ./modules/evidence/... ./modules/evidencestore/...` passed. `gofmt -l` reported no files. Statement coverage of `modules/evidencestore` was 91.7% before the review fixes. One manual mutation, dropping the workspace from the AAD, was caught by the swap test. No scripted mutation run was performed. The security change review is still due.

## Step 2 review (2026-11-30): approved with conditions, corrected

The security review approved with four conditions, all fixed in this change:
1. `Remove` checks the workspace.
2. Seals are counted per key, up to 2^32.
3. Removed locations are no longer remembered.
4. The zeroing, `key_unavailable` and nonce limits are recorded above.

After the fixes, gofmt reported no files and `go vet ./modules/evidence/... ./modules/evidencestore/...` passed. `go test -race -count=1 ./modules/evidence/... ./modules/evidencestore/...` passed.

# 10. Step 3 implementation

Branch `feat/HYB-191-step3-remote`, worktree `/private/tmp/hyb191c`, base main `2f49e8dd` (steps 1 and 2 included). Scope: `modules/evidencestore` only. `crypto.go` gains shared `bind` and `keyring.open` helpers, and `types.go` gains `ErrUnsafe`. `modules/evidence` is unchanged.

## What was built

- **Remote stores** (`remote.go`): `Store.OpenRemote(RemoteConfig{Kind, Name, Root, Mode})` builds a `*RemoteStore`. Only the kinds `synthetic` and `local_fs` are accepted, and only under the explicit mode `sample_seed` or `test`. Any other kind or mode is refused with `ErrRejected`. The mode is a value passed in by the caller; nothing reads the environment. `*RemoteStore` can be built only by `OpenRemote`, so no other store type can reach the verifier. `Describe()` always returns `Enforced: false` and `Assurance` = `declared, not enforced`.
- **Remote bytes are ciphertext**: `Write` reads exactly the declared size, checks the SHA-256, and seals with the step 2 keyring. It shares the per-key seal count and uses a fresh 96-bit nonce. The AAD has its own domain, `hb_evidencestore_remote_v1`, and binds the store name, kind, workspace, artifact, digest, size, location, key identifier and declared lock end. A record therefore cannot be moved, re-dated or swapped with a product object. Locations are `rl-` followed by 128 random bits. `Read` checks the header, opens, and checks the size and SHA-256 before it returns plaintext and the declared lock end.
- **Local filesystem** (`localfs.go`, `localfs_unix.go`, `localfs_windows.go`): the root is given by the caller. It must be absolute and clean, and is created as 0700 if absent. Each workspace has the directory `ws-<sha256(workspace)>`, mode 0700, and objects are files with mode 0600. `confine` refuses empty parts, `.`, `..`, absolute paths, volume names, separators and `:`, and checks that the joined path stays under the root. On every access, the root and workspace directory are checked with `Lstat`: not a symlink, a directory, mode exactly 0700, owned by the effective user. Files are opened with `O_NOFOLLOW` and must be regular, mode 0600, owned by the user and have one link. A write creates a temporary file `O_EXCL|O_NOFOLLOW`, writes and fsyncs it, renames it into place and fsyncs the directory. On failure the temporary file is removed. On Windows, symlinks are refused by `Lstat` plus `SameFile`; modes, owner and link count are not checked.
- **Synthetic** (`remote.go`): the same records, held in memory.
- **Verifier** (`verify.go`): `NewVerifier(store, VerifierConfig{RecheckHours, Clock})` takes the setting `evidence_remote_recheck_hours` (1–720, default 24). `Verify(remote, workspace, artifact, digest, size, location, T)` reads the object back with digest and size checks and refuses a lock that ends before T. It returns `Verification` with `VerifiedUntil` equal to the declared lock end, an `rv-` evidence identifier, `Enforced: false` and `Assurance`. `Verification.Custody()` gives the `evidence.Custody` for `Register`. `Attach` verifies and then calls `AddCustody`. `Lookup` answers not found for another workspace. `Recheck()` re-reads verifications that are due. A missing object reports `deleted`; a failed read or a changed lock reports `verification_withdrawn`. Both go through the bound registry ledger, and no lock is held during the call.
- **Receipts**: `Store.Import(remote, …)` reads a remote object through the verified `Read` and stores it with `Put`. The resulting product receipt is accepted by `AddCustody` through step 1's `Receipts`.

## Deviations from the step text

1. **`local_fs` writes.** The step text says the product only reads `local_fs`. This step adds an atomic `Write` for fixtures and the sample seed, as the order requires. The whole `local_fs` kind, writes included, exists only in seed or test mode.
2. **No `store.json`.** Each object file declares its own lock end in its header, bound by the AAD. A separate descriptor could be edited without detection.
3. **Synthetic is also gated** to seed or test mode, and also carries `Enforced: false`.
4. **The root comes from the caller.** The `<data>/evidence-remote/<store>` path is for step 7 to pass in. Only the last component of the root is checked for a symlink, because macOS temporary paths pass through `/var`.
5. **Recheck reasons.** A corrupt remote object reports `verification_withdrawn`, not `corrupted`, as the step text names only `verification_withdrawn` and `deleted`. Verifications past their lock end are no longer rechecked: the registry already treats them as unverified by time.
6. **`MaxVerifications` = 100000** is a constant (inferred, matching `evidence_artifacts`) and gives `ErrLimit`.

## Recorded limits

- **The registry trusts the caller's remote custody.** `Register` and `AddCustody` still accept any remote custody whose `VerifiedUntil` and `Evidence` are given. No interface confirms the custody with the verifier the way `Receipts` confirms a product receipt. Step 7 must add remote custody only through `Attach` or `Verification.Custody()`. A registry-side confirmation would change `modules/evidence` and needs its own review.
- **Restart.** The key exists only in memory, so after a restart `local_fs` files from an earlier process read as `ErrKeyUnavailable`, which the test covers.
- **Untested platforms.** A foreign owner was not tested, because changing a file's owner needs root. The Windows variant was compiled with `GOOS=windows go vet` but not executed. Only macOS was executed.

## Verification (2026-11-30, macOS)

These checks passed:
- `go build ./...`;
- `go vet ./modules/evidence/... ./modules/evidencestore/...`, and the same under `GOOS=windows` and `GOOS=linux`;
- `go test -race -count=1 ./modules/evidence/... ./modules/evidencestore/...`.

`gofmt -l` reported no files. The largest file has 507 lines. Statement coverage of `modules/evidencestore` is 87.3%.

Seven manual mutations were made and each was caught:
- the mode gate removed;
- `O_NOFOLLOW` removed;
- the link-count check removed;
- the lock-before-T check removed;
- the lock end left out of the AAD;
- `Enforced` set to true;
- the verifiable-kind check removed.

No scripted mutation run was performed. The security change review is still due.

## Step 3 review (2026-11-30): approved with conditions

**Required before step 7 merges (B5).** The registry still accepts any remote custody a caller supplies, and `evidence.Custody` carries no `Enforced` field. Before step 7, either:
- add a remote-custody confirmer to the registry, as `Receipts` does for products, so that only verifier-attached custody is accepted; or
- prove that `Attach` is the only caller.

Reads must show "declared, not enforced" from the registry as well.

**Root path.**
- Only the last component of the store root is checked for a symlink, so intermediate symlinks are followed.
- Step 7 builds the root only from the checked `--data` directory, never from user input.
- `os.Root` is the preferred hardening, because it also closes the window between the `Lstat` checks and `open`. That window is exploitable only by the owning user, because the directories are 0700.

**Restart.** `local_fs` records do not survive a restart. Section 6 above is corrected accordingly.

**Recorded limits:**
- **Verification counter.** `MaxVerifications` is one installation-wide counter, and withdrawn records are never removed, so a full counter refuses every workspace until restart.
- **Rename.** The existence check before `os.Rename` is not atomic. This is acceptable only because locations are 128 random bits.
- **Temp files.** A crash leaves `.tmp-` files that nothing cleans up.

# 11. Step 4 implementation

Branch `feat/HYB-191-step4-holds`, worktree `/private/tmp/hyb191d`, base main `1c8ac97b` (steps 1–3 included). Scope: `modules/evidence`, plus one test in `modules/evidencestore`. Step 5 runs in parallel in a separate worktree; this step does not touch intake, normalize or the step 5 links.

## What was built

- **Configurable rules** (`rules.go`, `artifact.go`): `NewConfiguredRegistry(limits, clock, receipts, Config{Required, OpenGaps, HoldCopy, Held})`. `NewRegistry` keeps its signature and uses `DefaultConfig()`: the seven HB-190 roles, `bind` and `copy`. The required list must be non-empty, contain only known kinds and contain none twice. Each bundle stores `Rules{Required, OpenGaps}` at confirmation, and `Bundle` returns them, so a later setting changes no sealed bundle.
- **Current bundle by financial target** (R3; `tx.go`, `current.go`): `BundleSpec.Target` is required. The workspace keeps one current bundle per target. Without `Supersedes`, a target that already has a current bundle is refused with `current_exists`. With `Supersedes` and a `Correction` reason, the named bundle must be the current one for the same target; otherwise the reasons are `supersede_unknown`, `supersede_other_target`, `supersede_purged` and `supersede_not_current`. `Commit` makes the new bundle current and records the correction on the old one; it still cannot fail after `Check`. A purge of the current bundle leaves the target with no current bundle. `Current(workspace, target)` answers `ErrNotFound` when there is none.
- **Correction** (`tx.go`): a mistaken bundle is corrected only by confirming a new bundle with `Supersedes` and one of the reasons `wrong_items`, `wrong_subject`, `recalculated` or `confirmed_in_error`. Only the current bundle of a target can be superseded. A superseded or shortened bundle therefore never becomes current again. A recorded `Correction` is never overwritten. A superseded bundle keeps its own retention.
- **Shortening** (`current.go`): `ShortenPreview` and `Shorten(workspace, id, Approval, preview)` apply only to a bundle superseded with `confirmed_in_error`. Shortening needs two different people and a preview whose digest still matches and is at most one hour old. It is refused under any hold: a list hold, a scope hold or a P04 hold. It lowers the retention to the current time and records who shortened it and the earlier date.
- **Scope holds** (`hold.go`, `bundle.go`): a hold names either bundles or `Scope{Customer, Period}`, never both. It requires a `Placer`. A scope hold protects every confirmed bundle in its scope, including bundles confirmed after it. It may be placed before any bundle exists. `Inspect` lists the protecting holds in `Holds`, and `BundleView.Holds` counts both kinds.
- **Copy on hold** (`hold.go`, `current.go`): `Holding.RemoteOnly` lists the held items that have no product copy. Under `copy`, `CopyNeeded` returns those items, and a hold is never refused because of them. `RecordCopyFailure(workspace, hold, artifact)` records one `copy_failed` gap per customer and period of the covered bundles that name the artifact. The gap's owner is the hold's placer, and its follow-up is the hold. Its identifier is derived, so a repeat is idempotent. The gap limit is checked before anything is written.
- **Open gaps** (`tx.go`): under `refuse`, an open gap for the customer and period refuses confirmation with `open_gap` and lists the gaps. Under `bind`, the HB-190 behaviour is unchanged.
- **Retention mapping** (re-review condition 2; `rules.go`): `RetentionArtifact(workspace, artifact, kind)` gives the retention artifact `evidence:` followed by the SHA-256 of the length-prefixed workspace and artifact, the tenant equal to the workspace (as in `retentionseed.go:393`), and the class `source` for `source_*` kinds and `final` for every other kind. `ExternalHold.Covers` applies the retention rule (`exports.go:57-59`, `changes.go:127-137`): the artifact is listed, or the tenant matches and the class matches or no class is named. Released holds never cover. `Covering` filters a `HoldsCovering` snapshot by tenant, which `HoldsCovering` itself does not do.
- **P04 hook** (`current.go`, `bundle.go`, `artifact.go`, `read.go`): `Config.Held func(RetentionRef) (bool, error)`. `Purge`, `Shorten`, `DeleteArtifact` and `Inspect` first read the bundle's or the artifact's references under the workspace lock, release it, call the hook, and then take the lock again. A covered item blocks the operation. An error from the hook fails closed: it reports `hold_unknown`, and `Inspect` shows `External: unknown`.

## Deviations from the step text

1. **The hook signature.** It is `func(RetentionRef) (bool, error)`, not `func(artifact) bool`. It fails closed on an error.
2. **The hook runs outside the workspace lock** (re-review condition 1). There is a window between the hook call and the locked write. A P04 hold placed in that window does not stop that one call. This window is the same one that a snapshot taken before the lock leaves open.
3. **`NewRegistry` kept.** Config is passed through `NewConfiguredRegistry`, so step 5 and the store tests keep compiling.
4. **New files.** The rules, mapping and correction code is in the new files `rules.go` and `current.go`, which keeps the edits to `types.go` small, because step 5 also changes that file.
5. **`Supersedes` carries a reason.** `Supersedes` requires `Correction` in the spec. `Confirm` takes no actors, because the charge approval is the two-person control (step 7).
6. **`DeleteArtifact` also checks the P04 hook**, as section 2 states. Its refusals are `held` and `hold_unknown`.
7. **`HoldSpec.Placer` is required.** Existing tests were updated to set it.
8. **The bundle digest is unchanged** (`evidence-bundle-v1`). The target, supersession and correction are part of the idempotency print but not of the digest.
9. **`Supersede` was removed** after the S1 fix (coordinator decision, 2026-11-30). Every bundle of a target is current or superseded, so `Supersede` could only refuse. A refusal-only exported call invites misuse and could be reopened by mistake. Corrections go only through `Confirm` with `Supersedes`. Its only readers were evidence tests, which now use `Confirm`. `Correction` has no `By` field. The refusals `not_current`, `other_target` and `superseded` were removed with it.

## Recorded limits

- **The `HoldsCovering` snapshot.** `HoldsCovering` omits holds that name only artifacts. Step 7 must also use `Standing(ref.ID).Held`, which the tests compare against, or a list of held artifacts.
- **Correction history.** Each bundle keeps the one correction that superseded it, and that record is never overwritten. The chain of records across bundles is the history.
- **Copies for later bundles.** The copy list for bundles confirmed later under a scope hold comes from repeating `PlaceHold`, which is idempotent. Nothing pushes it to the caller.
- **At-risk items.** Only `Inspect` counts a P04 hold when it computes at-risk items. `Exposed` and `ReportLoss` do not call the hook.
- **Required roles.** They apply only to new confirmations.

## Tests

- **Current bundles:** two charges for the same customer and period with three targets give three current bundles. The same target without `Supersedes` is refused, and with it the current bundle switches. Each `Supersedes` refusal and each malformed spec has a test.
- **Correction, through `Confirm`:** superseding back to an older bundle is refused, and so is superseding back to a shortened bundle. The correction history of a chain of three bundles is kept. Superseding another target, a purged bundle, an unknown bundle or a bundle of another workspace is refused.
- **Shortening:**
  - refusals: without an approver, self-approval, no preview, a stale preview, an old preview, a preview of another bundle, a bundle that was never corrected;
  - refusals under a list hold, a scope hold and a P04 hold;
  - success, and a purge afterwards.
- **Scope holds:** a bundle confirmed later is protected, another period is not, and so is a bundle in another workspace. Release, a repeat after release and the invalid specs have tests.
- **Copy on hold:** `copy` against `report`. A copy over budget records the gap. This test runs in `evidencestore/hold_test.go` with a 17 MiB synthetic remote object, a 16 MiB budget, a real `Import` that fails with `ErrLimit`, and a successful small copy. Further tests cover a repeat, the gap limit and a released hold.
- **Open gaps:** `bind` against `refuse`. An emergency gap with no later source stays refused across three rounds, 300 days in all.
- **P04:**
  - real `modules/retention` through both `Standing` and a `HoldsCovering` snapshot;
  - a tenant hold of `ws1` blocks purge, shortening and deletion, and a hold of `ws2` does not;
  - a hold that names one artifact;
  - after a two-person release, both purge and deletion proceed;
  - an error fails closed;
  - the hook runs without the workspace lock;
  - 300 seeded holds compare `ExternalHold.Covers` with retention's own `Held`.
- **Cross-tenant:** current bundles, `Supersedes`, the preview, scope holds and copy failures are separate per workspace.
- **Concurrency:** under `-race`, a scope hold against a purge, and four writers confirming corrections in parallel. Exactly one bundle stays current, and each bundle is superseded by at most one other.
- **Manual mutations:** 11 were made before `Supersede` was removed, and the tests caught every one. One of them, `not_current`, was in `Supersede`.

## Step 4 review (2026-11-30): approved with one blocking fix, corrected

The financial and tenant review found one blocking issue, S1: `Supersede` could make a superseded or shortened bundle current again and overwrote correction records. It was fixed, and then `Supersede` was removed (deviation 9).

**Conditions:**
- **Step 7:** serialize P04 hold commands with evidence purge and delete, and re-check P04 holds before `Remove` (deviation 2; `retention-access.md:88`). Step 7 also uses `Standing(id).Held`.
- **Supersede through `Confirm`:** this records a `Correction` without `By`. Step 7 supplies the reason from the dual-controlled approval. `Shorten` stays the only way to cut retention.
- **`ReleaseHold`:** one actor releases a hold in the module. Step 9 enforces the two-person release.

## Verification (2026-11-30, macOS)

These checks passed:
- `go build ./...`;
- `go vet ./modules/evidence/... ./modules/evidencestore/... ./modules/retention/...`, and the same under `GOOS=windows` for `evidence` and `evidencestore`;
- `go test -race -count=1 ./modules/evidence/... ./modules/evidencestore/... ./modules/retention/...`.

`gofmt -l` reported no files. The largest file has 652 lines (`property_test.go`). No scripted mutation run was performed. After the S1 fix and the removal of `Supersede`, the same `gofmt`, `go vet` and `go test -race -count=1` commands passed again.

# 12. Step 5 implementation

Branch `feat/HYB-191-step5-links`, worktree `/private/tmp/hyb191e`, base main `1c8ac97b` (steps 1–3 included). Scope: the AR-03 kinds and link hooks in `modules/evidence`, the new `modules/evidencelink`, and one exported function in `modules/intake`. Step 4 is built separately and is not included here.

## What was built

- **AR-03 kinds** (`evidence/types.go`): `source_extraction` and `extraction_verification` are appended after `document`, so the ranks of the v1 kinds do not change. `ArtifactSpec.Links` names the linked artifacts. An extraction links exactly its original. A verification links exactly the original and then the extraction. Links are distinct and never the artifact itself, and every other kind has none (`link.go` `linksValid`, checked in `Register`). Links are part of the repeat fingerprint and are copied on read.
- **Kept together** (`evidence/link.go` `linkReasons`, called from `Tx.Check`): an extraction needs its original, as a `source_original` item, and a verification that links both, in the same bundle. A verification needs its original and its extraction, and the extraction's own link must name the same original. Anything else is refused with `link_missing`.
- **Role markers** (re-review condition 3): `ArtifactSpec.Marker` is `producer_encoding` or `subject_wrapper`, and only `input_manifest`, `mapping` and `policy` accept one. The marker enters the bundle digest as `role@marker` only when set, so the digest of an unmarked bundle equals the v1 formula (tested).
- **Verdict** (`evidence/read.go`): `BundleSpec.Linked` carries the linker's proof. `Check` recomputes `LinkProof` (workspace, bundle, and each item's role, marker, identifier and digest) and refuses a proof that does not match with `link_unverified`. `Inspect` returns `reproducible` only when the verdict would be `held` and the proof was accepted. Losing an item turns it to `broken`.
- **`intake.ContentDigest(records)`** (`intake/manifest.go`): the content computation of the manifest over the record fields, sorted as the manifest sorts them. It ignores `Artifact`, as the content digest does.
- **Encodings** (`evidencelink/encode.go`): every encoding is `{"Schema","Kind","Value"}`, the same shape as `financialEvidenceDigest`. The schemas are `hb_evidence_manifest_v1` (the view and all records), `hb_evidence_mapping_v1` (`RevisionView`) and `hb_evidence_decimal_profile_v1` (`ProfileSpec`). Nil lists become empty and times become UTC. Decoding is strict, and the decoded value must re-encode to the same bytes.
- **Linker** (`evidencelink/verify.go`): `Verify(Request{Bundle, Run})` reads each item through the injected `Bytes` and checks SHA-256 and size against the registered digest, for every role (B2). It then checks:
  - **markers:** the bytes' schema matches the marker. A subject wrapper must carry the matching kind (`input`, `mapping`, `rule`). Each of the three roles needs exactly one producer encoding and at most one wrapper.
  - **manifest:** `ContentDigest` equals `Content`, the workspace is the request's, and the bytes equal the re-encoding of `intake.Manifest` and `Records`. The run's input names the same scope, period, provider and number. Every record's artifact is a source item.
  - **mapping:** the bytes equal the re-encoding of `normalize.Revision`, and the run binds that key and number.
  - **profile:** the profile is valid, and its ID and revision equal the run's `ProfileID` and `ProfileRevision`.
  - **sources:** an original is intake `original` and sealed, and its intake `Bytes` equal the item digest. An extraction is `derived` and sealed, and its intake `Bytes` equal the item digest. Its `Original` equals its evidence link, and its `Verification` is present. `Verification.Digest` equals the sealed record `Digest`, and `Verification.Evidence` equals the identifier of the bundle's verification item.

  With no reasons, it returns `Reproducible` and the proof.

## Deviations from the step text

1. **Marker on the artifact, not the item.** Adding a field to `Item` broke positional literals in existing and step-4 tests. On the artifact, one artifact also cannot be marked differently in two bundles. Each item takes its artifact's marker.
2. **Identifiers.** An evidence source artifact uses the same identifier as its intake artifact, and the verification item's identifier is the intake `Verification.Evidence`. Step 7 must register them that way.
3. **Derived records.** Manifest records of derived rows name the extraction, so a record may name a `source_extraction` item as well as a `source_original` one (R1 named only originals).
4. **Run.** The linker takes the normalize run identifier, because the profile and the manifest–revision binding are recorded on the run.
5. **No `modules/normalize` change.** `Revision` and `RunView.ProfileID`/`ProfileRevision` were enough. `decimal.Profile` exposes no full spec, so only the ID and revision are compared with the run.
6. **Trust.** The registry checks that a proof binds exactly the confirmed items and digests. It cannot check that the producers were consulted, and a caller could compute a proof without verifying, as with remote custody (step 3). The verification item's bytes have no prescribed format and are only digest-checked.
7. **Subject wrappers.** These are checked only for schema and kind. Equality with the subject digests is step 7.

## Verification (2026-11-30, macOS)

`gofmt -l modules/` reported no files. `go build ./...` passed. `go vet` passed over evidence, evidencestore, evidencelink, intake and normalize. `go test -race -count=1` passed over the same packages. Three manual mutations were each caught: the link hook removed from `Check`, the producer schema check removed, and the verification-evidence comparison removed. `go test -count=1 -timeout 40m ./apps/api/...` passed when run alone (the server imports `intake`). No scripted mutation run was performed. The financial change review is still due.

## After merging step 4 (2026-11-30)

Step 4 made `BundleSpec.Target` required. The linker fixtures now give each bundle its own target. Step 4's retention test expected only `source_original` to map to the class `source`. That expectation was stale: `RetentionArtifact` maps every `source_*` kind to `source`, and section 2 assigns extractions to `source`. The test now expects `source_extraction` there too, and `extraction_verification` stays `final`. No production code changed.

After the merge, gofmt and `go vet` passed. `go test -race -count=1` passed over evidence, evidencestore, evidencelink, intake, normalize and retention.

## Review conditions due in step 7

1. **`Linked` only from `Verify`.** Step 7 sets `BundleSpec.Linked` only from the `Proof` of a `Verify` outcome that is `Reproducible`, and a test shows this. `LinkProof` is a link digest: it binds the workspace, bundle, roles, markers, identifiers and digests. It is not an attestation that the producers were checked.
2. **Profile content.** Either the decoded profile is compared field by field with `chargeInput.Profile`, or `reproducible` is not claimed until step 6 reruns normalization. Comparing the ID and revision with the run is not enough on its own.
3. **Subject wrappers.** Each `subject_wrapper` item's digest equals the matching subject digest (`input`, `mapping`, `rule`, and the `attribution` item), recomputed from the stored bytes.

# 13. Step 6 implementation

Branch `feat/HYB-191-step6-isolation`, worktree `/private/tmp/hyb191f`, base main `b5ed4e34` (steps 1–5 included). Scope: new `modules/evidencelink/reproduce.go` and tests, a refactor of the `evidencelink` test fixture into `bare` and `populate`, and the server bridge `apps/api/server/evidencerestrict.go` with tests. `modules/evidence`, `modules/plugins`, `modules/intake` and `modules/normalize` are unchanged. Nothing in the server calls the new code yet: step 7 constructs it and step 9 exposes it.

## What was built

- **Reproducer** (`evidencelink/reproduce.go`): `NewReproducer(ReproduceConfig)` and `Reproduce(Replay{WorkspaceID, Bundle, Within})`. The config injects read-only interfaces only: `Inspect`, `Items` and `Artifact` from the registry, the `Bytes` reader, a source `Decode`, the `Rater`, an `Isolated(workspace)` predicate, the normalize `Target`, and the intake and normalize limits for the fresh registries.
- **The order of checks:**
  1. The verdict must be `reproducible`. A `broken` bundle answers `not_held`, and a `held` bundle without links answers `not_linked`.
  2. A bundle that `Inspect` marks `isolated_only` is refused with `restricted_operational` unless `Isolated(Within)` is true.
  3. Every `engine` item must equal the rater's running build, both its version and its descriptor digest. A `module` item, a missing engine item or a missing rater gives `engine_unavailable`.
  4. Every item's bytes are read and their size and SHA-256 checked again. A failure answers `not_held`.
  5. The three producer encodings and at least one `result` item must decode, or the answer is `not_linked`.
- **Fresh intake:** a new `intake.Registry` with the preserved decimal profile. The originals are registered first and then the extractions, each from its preserved bytes through `Decode`, which also receives the manifest records that name the artifact. The reproducer sets the identifier, subject, digest (`Bytes`), size, role, original link, chunks and rows itself. An extraction is verified with the bundle's `extraction_verification` item as evidence. After `Publish`, `Content` and then `Attribution` are compared with the preserved manifest.
- **Fresh normalize:** a new `normalize.Registry` with the same profile, the configured `Target` and the preserved mapping entries. The fresh revision, re-encoded with the preserved number and time, must equal the preserved mapping bytes byte for byte. The decoded rows run through a fresh run (`reproduction`), laid out as the rater's `Plan` gives (chunk size, window, expected totals).
- **Rating:** `Rater.Rate(result, rows)` gets each preserved `result` item and the fresh normalized rows. `ErrRowsDiffer` gives `differs` at `normalized_rows`. Any other error, or a digest that differs from the item, gives `differs` at `result`, with the wanted and the actual digest.
- **Outcomes:** `reproduced`, `differs` (the step, the artifact, and the wanted and actual digest where known), or `not_reproducible` with `not_held`, `not_linked`, `restricted_operational` or `engine_unavailable`. A configuration or capacity error from a fresh registry is returned as an error, not as an outcome.
- **Server rater** (`server/evidencerestrict.go`): `newChargeRater(chunk)` builds the engine descriptor from `debug.ReadBuildInfo` (schema `hb_evidence_engine_v1`, path, version, Go version, build settings). The version is `build-` followed by the first 32 hex characters of the descriptor digest. `Plan` reads the window from the envelope's `Normalized.WindowFrom`/`WindowTo`. `Rate` decodes the envelope and checks each fresh row's key, chunk, position and `normalizedDigest` against `Normalized.Rows`. It then reruns `rateCandidateInput` (`approvalproducer.go:215`, not moved) over the preserved input and re-encodes the envelope.
- **Plugins bridge** (`server/evidencerestrict.go`): `pluginEvidenceBridge.MarkVulnerable` calls `evidence.Restrict(module, ModuleVersion(plugin, version), plugin_vulnerable)` and, if that succeeds, `plugins.MarkVulnerable`. `ConfirmMark` does the same, but only for `MarkVulnerable` targets. `Isolated(workspace)` is true only for an approved plugins workspace with `Verification`.

## Deviations from the step text

1. **The signature.** `Reproduce(bundle, store, rater)` became `NewReproducer(config).Reproduce(Replay)`, because the reproducer needs the decoder, target, limits and isolation predicate as well.
2. **Version key** (corrected after review). `evidencelink.ModuleVersion(plugin, version)` returns `<len(plugin)>:<plugin>:<version>`, not `plugin@version`; `@` is outside the evidence identifier alphabet. The length prefix makes the key injective even when either part contains `:`. Step 7 must use the same function for `module` item versions. A key over 128 bytes, an empty part or a character outside the alphabet returns `ErrInvalid`.
3. **New reason `not_linked`.** Reproduction requires the `reproducible` verdict, because without verified links the manifest records are not bound to the source items.
4. **Rating input.** The rater reruns rating over the preserved candidate input in the envelope, not over lines rebuilt from the fresh rows. Rebuilding the lines needs the organization, contract and pricing registries (`approvalnormalized.go:262`). Instead, the fresh rows are bound to the input by comparing each row with the `Normalized.Rows` digests in the envelope.
5. **Isolation context.** The caller names the plugins workspace in `Within`. The design did not say how the context is proved; the reproducer asks the injected predicate rather than trusting a flag.
6. **Mark order** (reversed after review). The restriction is written first and the plugins mark second, so no mark exists without its restriction. A restriction that fails writes no mark.

## Blocked, and refused rather than built

- **Old engine or module binaries** (section 6). No isolated execution environment exists. An engine other than the running build, and every `module` item, answer `engine_unavailable`, in isolation too. No sandbox was invented.
- **`ClearMark`.** `evidence.Restrict` has no inverse. A cleared pending plugins mark leaves the evidence restriction in place. This is the more restrictive side, and it is recorded here.

## Recorded limits and conditions for later steps

- **Step 7, decoder.** The server's `source_original` bytes are `json.Marshal(raw)`, a list of key and cells (R1). They lack document, kind, revision and declared sums. Step 7's `Decode` must take the document and kind from the manifest records it receives. The revision and the sums are not preserved and must be added to a preserved item, or the server's reproduction differs at `source`.
- **Step 7, row order.** Fresh rows follow the order of the source items in the bundle, originals first. Step 7 must write source items in packet order, or the row positions differ.
- **Target.** The normalize target is configuration, not a preserved item. A target that differs only in flags the revision does not record goes undetected; a different target identifier is detected at `mapping`.
- **Expected totals** are not in the envelope, so the server `Plan` sets none. Only rows are compared, not the format or billing verdicts.
- **Step 9** must bind `Within` to the authenticated tenant, and decide which tenant may use a verification workspace.
- **Engine identity** covers the build settings that `debug.ReadBuildInfo` reports. It does not cover the dependency checksums.

## Tests

- **Module** (`evidencelink/reproduce_test.go`):
  - a linked bundle with an original, a scan, an OCR extraction and its verification reproduces with the injected rater, in operational and in isolated context;
  - neither the operational intake nor normalize gains a manifest or a run, and another workspace answers not found;
  - each mismatch is detected: a different rating (`result`, both digests), a different chunk layout (`normalized_rows`), a misread extraction decimal (`manifest_content`, AUD-AR-03), an undecodable source (`source`) and another target (`mapping`);
  - an engine version restricted with `Restrict` is refused with no context, an operational context, no isolation predicate, and no rater; it reproduces in the verification workspace, and the `result` and `attribution` items still download;
  - the blocked cases are refused: no rater, an older engine version, the same version with another descriptor, and a module item in both contexts; `not_linked` and `not_held` are covered too;
  - eight parallel reproductions run against concurrent restrictions, and the configuration refusals are tested.
- **Server** (`server/evidencerestrict_test.go`):
  - the rater reproduces a captured envelope byte for byte, and its engine identity is stable;
  - it detects a changed input, an extra row, a moved, rekeyed or changed row, and a malformed window or envelope;
  - against the sample seed, a vulnerable mark on `sample-ledger-export` 1.0.0 restricts the module evidence of that version in both tenants. It does not restrict 1.1.0, another plugin or 9.9.9;
  - a key-compromise confirmation restricts nothing. A recorder shows exactly four calls to `Restrict`: from the mark, the refused self-confirmation, the confirmation and the repeat. A refused mark on 9.9.9 still leaves its restriction. A failing restriction writes neither the mark nor the confirmation. The start-up sync restricts a mark written directly to the plugins registry, as the seed does;
  - the rater refuses another profile and another policy, from either side;
  - another tenant's artifact answers not found;
  - only an approved verification workspace counts as isolated.
- **Manual mutations:** six were made and each was caught. They removed the isolation check, the content comparison, the module refusal, the target-kind check in `ConfirmMark` (caught after the recorder was added), the row digest comparison, and the restriction after `MarkVulnerable`.

## Step 6 review (2026-11-30): approved with conditions, corrected

1. **Reproduced is more than self-agreement.** `Rater.Rate` now receives `Bound{Profile, Rule}`: the stored bytes of the bundle's `decimal_profile` producer encoding and of its `rule` subject wrapper. The server rater refuses with `ErrProfileDiffer` unless `EncodeProfile(Input.Profile)` equals the profile bytes exactly. It refuses with `ErrPolicyDiffer` unless the input carries its pricing record, that record's spec carries the same policy and profile as the input, and `financialEvidenceBytes("rule", record)` equals the rule bytes exactly. The outcomes are `differs` at `profile` or `policy`. `financialEvidenceDigest` now hashes `financialEvidenceBytes`, so the stored bytes and the subject digest are one computation (re-review condition 4).
2. **Version key.** See deviation 2. A test enumerates 100 pairs whose parts contain `:` and finds no collision.
3. **No diverging marks.** The order is reversed (deviation 6). `syncPluginRestrictions(plugins, s.integ.plugins, evidence)` restricts every plugin version that carries a vulnerable mark, pending or confirmed, seeded marks included. It is idempotent. **Step 7 must call it** right after the evidence registry is built in `New`, after `seedIntegrations`, and before any reproduction is served. Step 9 must route the plugin mark commands, when they are exposed, through `pluginEvidenceBridge`.
4. **Recorded:**
   - **Step 9 binds `Within`** to the authenticated context. The named verification workspace must belong to the bundle's tenant; the module cannot check that.
   - **Restrictions cannot be undone.** A mark that the plugins registry then refuses (an unknown version, a non-human actor, self-confirmation), and a mark that is cleared or rejected later, both leave their restriction. Tests assert this conservative outcome.
   - **Isolation is a label only.** A reproduction "in" a verification workspace runs in the same process, with the same running build, as any other. Running an old engine or module in isolation stays blocked (`engine_unavailable`).

## Verification (2026-11-30, macOS)

`gofmt -l modules/ apps/api/` reported no files. `go build ./...` passed. `go vet` passed over evidence, evidencestore, evidencelink, plugins and `./apps/api/...`. `go test -race -count=1` passed over evidence, evidencestore, evidencelink, plugins, intake and normalize. `go test -count=1 -timeout 40m ./apps/api/...` passed when run alone (server 427 s, and 419 s after the review fixes). The largest new file has 441 lines (`reproduce.go`). After the review fixes, two more manual mutations (the profile and the rule byte comparison) were caught. No scripted mutation run was performed. The security and financial review approved with conditions, all corrected above.

# 14. Step 7 implementation

Branch `feat/HYB-191-step7-seal`, worktree `/private/tmp/hyb191g`, base main `54c2b050` (steps 1–6 included). Scope: the B5 remote-custody confirmer in `modules/evidence` and `modules/evidencestore`, and the server preservation service with the charge confirmation. Line numbers refer to this change.

## What was built

- **Service** (`server/preservation.go`): `newPreservation` builds, in memory, the product store (`evidence_store_max_mib`), the verifier (`evidence_remote_recheck_hours`), the registry (`evidence_*` limits, required roles, open-gap and hold-copy rules, and the P04 hook), the linker and the reproducer. `New` constructs it after the approvals registry (`server.go:403`). `keep` stores bytes with `Put`, registers a product custody, and registers the retention record. A repeat with equal bytes returns the existing artifact, and a repeat with other bytes is refused. The worker re-checks remote verifications, sweeps the product store once per re-check period and compacts the registry (`bulkcleanup.go:246`).
- **Settings** (`server/preservationsettings.go`): the integers of section 3 are start settings with flags. `evidence_required_roles`, `evidence_confirm_open_gaps` and `evidence_hold_copy` are text flags (`cmd/hb-api/main.go`). `evidence_retention_days` seeds the class `final` policy under the sample seed (`retentionseed.go:420`).
- **Byte timing**: each source body is stored when its intake artifact is registered (`candidatesourceflow.go:90`). The manifest is stored when it is published (`candidatesourceflow.go:228`). The remaining items are stored when the charge is approved, just before the transaction.
- **Charge confirmation** (`server/financialcharge.go:101-136`, `server/preservationseal.go`): an approval runs `prepareSeal` and then `seal`. A rejection runs `Decide` alone and seals nothing.
- **Correction**: the request takes the optional enum field `correction` (`financialchargecommands.go`), and the review shows it.

## The 14 conditions

1. **B5** (step 3 review). `Receipts` gains `ConfirmRemote` (`evidence/types.go:372`). `Register` and `AddCustody` ask it for every verified remote custody, and for every extension of one, outside the workspace lock (`evidence/artifact.go:35-41`, `Register`, `addCustody`). The store answers through the verifiers built on it (`evidencestore/store.go:147`, `verify.go:78`): the evidence identifier, workspace, artifact, digest, size, location and verified end must all match a verification that has not been withdrawn. The registry stores the verifier's assurance and returns it as `InstanceView.Assurance` (`artifact.go:554`), which is `declared, not enforced`. Tests: `evidence/remote_test.go`, `evidencestore/confirm_test.go`.
2. **R4** (`preservationseal.go:186-202`). `Begin`, then `defer tx.Abort()`, `Check`, `Decide`, and `Commit`. No registry call for the workspace runs inside the transaction. Barrier tests release a `Recheck` withdrawal between `Check` and `Decide` and between `Decide` and `Commit`, before `Begin`, and with a failing decision (`preservationrace_test.go`, `TestARecheckDuringTheSealLandsAfterTheBundle`). A real `Sweep` of a corrupted product object is tested in both orders, and with an abort, at module level (`evidencestore/confirm_test.go`, `TestASweepDuringAConfirmationLandsAfterItsCommit`). The bundle limit is tested against a parallel confirmation (`TestTheBundleLimitIsCheckedBeforeTheDecision`).
3. **R1 and R2** (`preservationseal.go:84`, `:154`). Each `source_original` stores its own `json.Marshal(raw)` body. Its stored digest must equal intake `Bytes`. Each subject digest must equal the digest of its item, read back from the store. `TestAnApprovedChargeSealsOneReproducibleBundle` recomputes both from the stored bytes.
4. **Byte-exact digests** (`financialsubject.go:154-168`, `:180`). `financialWrappers` produces the `financialEvidenceBytes` of all four wrapped kinds. The subject digests are SHA-256 of those bytes, and the same bytes are stored.
5. **Lock order and P04** (`preservation.go:225`, `preservationretention.go:54-90`, `:137`). The registry hook reads `HoldsCovering` and then `Standing(id).Held`, and the registry calls it before taking the workspace lock (step 4). `holdingP04` serializes P04 hold placement and approvals (releases) with `purge` and `deleteArtifact` (`retentionseed.go:227`, `:257`). `deleteArtifact` re-checks the hook before each `Remove`. Test: `TestP04HoldsBlockPurgeAndDeletion` (a tenant hold, and an artifact hold read only through `Standing`).
6. **Corrections** (`financialcharge.go:119`, `preservationseal.go:165-171`). The reason is the requester's `correction` field, decided by the dual-controlled approval. It supersedes the current bundle of the target. `Shorten` is not called: it stays the only way to cut retention. Without the field, a second approval for the same target is refused with `prerequisite_failed` and stays pending.
7. **Identifiers** (`preservation.go:155`). A source artifact uses its intake identifier. The server has no derived path, so there is no `extraction_verification` item (section 6). The linker rule is unchanged.
8. **Subject wrappers** (`preservationseal.go:124-133`, `:145-157`). The `input`, `mapping` and `rule` wrappers and the `attribution` item are stored from the subject's own bytes, and their digests are compared.
9. **`Linked`** (`preservationseal.go:172-177`). It is set only to the `Proof` of a `Verify` outcome that is `Reproducible`. `TestLinkedIsSetOnlyFromAReproducibleVerification` shows that a profile whose content differs leaves it empty with `profile_mismatch`. The step 6 rater comparison is unchanged.
10. **Decoder and row order** (`preservation.go:301`, `preservationseal.go:53-91`). Source items are written in packet order, originals first. `decodeSource` reads the stored `[]sourceRawRow` and takes the kind and the locator document from the manifest records. It takes the revision from the item version `r<revision>` and the declared sums from the record amounts. The sample charge reproduces (`reproduced`).
11. **Root** (`preservation.go:243-290`). `remoteRoot` builds `<data>/evidence-remote/<store>` from the absolute, cleaned `--data` directory and a fixed store name. It refuses separators, `.` and `..`. `openRemote` checks the data directory and the parent as owner-only, and works only under the sample seed (`TestRemoteStoresAreRootedInTheDataDirectoryAndGated`).
12. **Version keys** (`evidencerestrict.go:134`). Restrictions use `evidencelink.ModuleVersion`. The server seals no `module` items, because no plugin produces charge evidence.
13. **Plugin sync** (`seed.go:130`). See deviation 1.
14. **The approval is the confirmed calculation** (`financialcharge.go:110-131`). The bundle is committed in the same transaction as `approvals.Decide`. A refusal before `Decide` records no decision, and a failed `Decide` writes no bundle.

## Deviations

1. **The plugin sync runs in `Start`.** `seedIntegrations` runs in `Start`, not `New`. The sync is the step after every seed step and before the ledger is opened, so it runs before any request is served. It does not count as a seed step.
2. **Bytes at approval, not at capture.** The four capture paths do not carry the financial subject, and the wrapper bytes exist only when the subject is built. Storing everything at approval keeps one computation (item 4). Items are content-addressed (`im-`, `mp-`, `dp-`, `si-`, `sm-`, `sr-`, `sa-`, `en-`, `rs-` followed by the SHA-256), so a repeat is idempotent.
3. **`Receipts` carries the remote confirmation.** The registry asks the same dependency it asks for products, and no new constructor argument was added. Every `Receipts` implementation must now answer `ConfirmRemote`.
4. **Source order.** The registry orders items by kind and then by identifier. A packet whose artifact identifiers are not ascending would reproduce with other row positions, so such a bundle is sealed without `Linked`, and its verdict is `held`.
5. **Event-key document.** For event-key sources, the document key is not preserved. The replay registers the source under its artifact identifier, which neither the content nor the attribution digest includes.
6. **Refusal codes.** A `Check` refusal or a limit gives `prerequisite_failed`. A digest or byte conflict gives `evidence_stale`, and any other failure gives `dependency_unavailable`.
7. **Guard tests widened.** `TestRetentionActorsAndEffectsAreConfined` allowed system-actor `Register` and `Refer` only in `seedRetention`. It now also allows `preservation.go` `actor` and `preservationretention.go` `register` and `retainBundle`, as section 2 requires (the expected counts rise by one each). `TestSourceRules` allows `preservation.go` to import `decimal`, which the source decoder uses to sum the declared amounts.
8. **One existing test changed.** `TestDocumentHistoryOtherRequestAndOwnerIntegrity` approves a second charge for the same financial target. It now sends `correction: recalculated`, because a second bundle for a target must supersede the current one (R3). No golden digest changed: the subject digests are computed from the same bytes as before.
9. **Start step.** The plugin sync step returns "unchanged", so the sample seed still counts 25 steps.

## Step 7 review (2026-11-30): approved with conditions, corrected

1. **`correction` is audited, not digested.** It stays out of the approval subject digest, so no existing digest changes. The charge binding records the correction and, after approval, the bundle it superseded (`Supersedes`). `financial_charge.review` shows `correction` and `supersedes`. The OpenAPI document declares the field as `x-correction` on `financial_charge.request` (`openapi.go`): the enum values, optional, set only by the requester, replay-checked, and not part of the digest. The seal test reads the review after approval.
2. **Retention references after the decision.** `prepareSeal` no longer adds the bundle's retention record or its `requires` references. `seal` adds them after a successful `Commit`, still inside the `s.domain` section of the command (`referBundle`). A failure is queued, and the worker retries it (`referPending`). The barrier test shows that a refused decision leaves no bundle record and no reference.
3. **`deleteArtifact`** checks P04 holds before `DeleteArtifact`, through the same hook the registry uses. A retention error therefore refuses with `hold_unknown` before anything is marked deleted. The test injects a retention error and finds the artifact still registered with its bytes.
4. **Plugin commands.** When step 9 or later exposes plugin mark or confirm commands, they must go through `pluginEvidenceBridge`, which writes the evidence restriction before the plugins mark. The start-up sync covers marks that existed before.

## Blocked and recorded limits

- **Under `--seed none`**, no class `final` policy is registered at start, because a policy needs two people and none exist yet. Approval is unavailable there in any case.
- **Store objects of refused registrations.** If `Register` refuses after `Put`, for example at the artifact limit, the sealed object stays in the memory store until restart. No deletion token exists for it.
- **Retention references.** `modules/retention` has no call to remove a reference, so a purged bundle's `requires` references stay until its retention record is deleted. Between a commit and a successful retry, a sealed bundle's items are not yet referenced in retention. `DeleteArtifact` still refuses them while the bundle names them.
- **The preflight** (`financial_charge.prepare`) does not evaluate preservation.
- **Server-level `Sweep` barrier.** The server package cannot corrupt a product object. The real-`Sweep` barrier test runs at module level, and the server test uses `Recheck`.

## Verification (2026-11-30, macOS)

These checks passed:
- `gofmt -l modules apps/api` reported no files;
- `go build ./...`;
- `go vet` over evidence, evidencestore, evidencelink, intake, normalize, retention, plugins and `./apps/api/...`, and under `GOOS=windows` over evidence, evidencestore and the server;
- `go test -race -count=1` over evidence, evidencestore, evidencelink, intake, normalize, retention and plugins;
- the new server tests under `-race`;
- `go test -count=1 -timeout 40m ./apps/api/...`, run alone (server 431 s).

The first full run failed three tests, which are deviations 7 and 8. The largest new file has 365 lines (`preservationrace_test.go`). One manual mutation was made, running `Decide` before `Check`, and the barrier and limit tests caught it. No scripted mutation run was performed. The financial and tenant change review is still due.

# 15. Step 9 implementation

Branch `feat/HYB-191-step9-commands`, worktree `/private/tmp/hyb191i`, base main `5aeb184e` (steps 1–7 included). Scope: the server commands, reads and OpenAPI entries, and read-only list functions in `modules/evidence`. Line numbers refer to this change.

## What was built

- **Commands** (`server/preservationcmds.go`): `preservation.{place_hold, propose_release, approve, withdraw, extend, propose_shorten, purge, delete_artifact, restrict, record_gap, close_gap, reproduce}` (definitions at `:567`, registered at `admin.go:483`). Every command requires a rationale and refuses, at `:527`, any client other than the console and any subject that is not human. The workspace is always `ctx.Workspace`. `Resolve` finds only objects of that workspace, so another workspace's object is refused like a missing one (`permission_denied`, the command convention).
- **Permissions** (section 3): every command needs `administer_installation`, except `restrict`, which needs `administer_modules` and is accepted only in the boot workspace (`:245`), and `reproduce`, which needs `view` on the new kind `evidence_preservation`, field `preserved_evidence` (catalogue at `server.go:245`).
- **Two-person actions**: `propose_release`, `purge`, `delete_artifact` and `propose_shorten` only create a proposal. `approve` (`:382`) refuses the proposer (`self_approval_denied`, `:387`). A proposer who has lost `administer_installation` closes the proposal (`:390`). Otherwise it runs the module call: `ReleaseHold`, the step 7 `purge` and `deleteArtifact`, or `Shorten` with both people and the preview taken at proposal time (`:361`). A preview older than the module's hour answers `approval_stale` and marks the proposal stale. `withdraw` is author-checked by the gate, so only the proposer can withdraw. There is one pending proposal per kind and subject, and at most 100 pending proposals per workspace. The 1,000 most recent proposals are kept, the pending ones always.
- **Single-actor actions**: `place_hold` takes either one bundle (`bundle:<id>`) or a scope (`evidence-scope` with `customer` and `period`). It runs through `preservation.placeHold`, so the `copy` rule and `copy_failed` apply. `extend` lengthens a retention, up to 36,500 days ahead. `restrict` restricts `engine` or `module` versions; a module version is keyed by `evidencelink.ModuleVersion`. `record_gap` (`:457`) records the reasons `capture_failed`, `emergency_revocation` and `received_after_end`, with an owner who must be an active member (`copy_failed` is recorded only by the system). `close_gap` closes a gap with an artifact.
- **`Within`** (`:489`, `:503`): `reproduce` accepts `within` only when it names an approved plugins verification workspace whose tenant is the caller's workspace. Plugin workspaces can be proposed and approved only in the boot workspace (`integrationHandler.Resolve`), so their tenant is the boot workspace. Any other value is refused as `invalid_request` on `within`.
- **Reads** (`server/preservationreads.go`, routes at `boundary.go:112-121`): `/api/v1/preservation/{bundles, bundles/{id}, bundles/{id}/items, current, exposed, gaps, holds, proposals, stores}`. They require `view` on `evidence_preservation` (`:175`) and accept no workspace parameter; any query parameter not listed is `invalid_request`. A missing object, or one of another workspace, is 404 (`unsupported_command`, as `jobs/{id}`). The lists are paged by `after` and `limit` (at most 100), with the total for the caller's workspace.
- **What reads never show**: keys or key identifiers, locations, receipts, deletion tokens, verification evidence identifiers, store roots, stored bytes, or any installation-wide count or state. An item is marked `restricted` only when its own kind and version are restricted. Each instance shows `product_copy`, the registry's assurance (`declared, not enforced`, `:344`) or `unverified`. The stores read lists the product store (`memory`, key responsibility `installation`) and only the remote stores that hold an instance of this workspace. It shows only this workspace's instance and loss counts, never the budget.
- **Download** (`:551`): `GET /api/v1/preservation/bundles/{id}/items/{artifact}/download?role=` checks `download` and calls `evidence.Download` on every request. It reads the bytes through `bytesOf` and checks their SHA-256 and size again before it answers with `application/octet-stream` and `X-Evidence-Digest`. An item that is not held is `prerequisite_failed`.
- **Grants**: `grantPreservation` (`:600`) gives `view` and `download` on `evidence_preservation` to the console client and to the sample administrators 1 and 2, inside the existing `installation-grants` seed step, so the seed still counts 25 steps.
- **Trust hold** (`trusthold.go:258-268`): `place_hold`, `extend`, `withdraw`, `restrict` and `record_gap` are allowed, because they protect or restrict. `propose_release`, `purge`, `delete_artifact`, `propose_shorten`, `approve` and `close_gap` are refused. `reproduce` is a read-only command and is allowed (`trusthold.go:308`).
- **OpenAPI** (`server/preservationopenapi.go`, `openapi.go:62,71`): one `x-reads` entry per route, with its action, kind, scope, the fields it never shows and its error codes, and `x-preservation` for the two-person rules, the correction path, `within` and `restrict`. The command paths come from the definitions. The loss reasons listed omit `key_unavailable`, and the key note says only that one installation key is held in memory for the life of the process.
- **Module reads** (`modules/evidence/list.go`): `BundleIDs`, `ArtifactIDs`, `Hold`, `HoldList`, `Gap` and `GapList`. All are read-only and scoped to one workspace, sorted by identifier and paged with totals. An unknown workspace gives an empty page.

## Plugin commands

No plugin mark or confirm command is exposed. `TestPluginMarksReachThePluginsRegistryOnlyThroughTheBridge` fails if any server source calls `MarkVulnerable`, `ConfirmMark` or `ClearMark` on a registry outside the two `pluginEvidenceBridge` methods. `TestPreservationDefinitionsCarryTheirRights` fails if the catalogue gains a command named `mark` or `supersede`.

## Deviations

1. **No `supersede` command.** Step 4 removed `Supersede`; a bundle is superseded only by a new approval through `financial_charge.request` with `correction` (step 7). A separate command could only refuse, so none is defined. `x-preservation` says so.
2. **Module change.** The step names only server files, but the registry had no list of bundles, holds, gaps or artifacts. The six read-only functions were added to `modules/evidence/list.go`, with tests. No write path changed.
3. **Permissions not in section 3 (inferred, for the owner).** `extend`, `record_gap` and `close_gap` use `administer_installation` with one actor, like placing a hold. `reproduce` uses `view`, because it exposes only digests and writes nothing to an operational registry.
4. **Guard tests widened.**
   - `TestIntegrationDefinitionsCarryTheirRights` allows `administer_modules` for `preservation.restrict`, which section 3 requires.
   - `TestGrantChangesHaveFixedCallSites` allows `grantPreservation`.
   - `TestHoldTableIsExplicitAndComplete` lists the eleven new mutating rows (233 in all).
   - The seeded `preservation-*` grants appear in three existing expectations: the access read's grant list and catalogue (`access_test.go`), the console grants of the integrations read (`integrations_api_test.go`), and the three result-authority golden snapshots that cover grant state (`resultauthorityreadsgolden_test.go`). With the two grant calls removed from the seed, the old expectations pass unchanged, so the grants are the only cause.
   - `TestProposalStoresCoverEveryProposingNamespace` required the proposals to be counted. `bulkimpact.go` gains `preservation_proposals`, which counts pending proposals of the boot workspace by proposer, so a bulk revocation reports them. It is marked `rechecked`, because `approve` re-checks the proposer's right; `TestBulkImpactCountsOnlyThePersonsOpenProposals` now expects that.
5. **A list hold names one bundle.** `place_hold` holds one bundle per command; a scope hold covers many.
6. **`exposed`** is the module's bounded list (the first 100 with the total and a `complete` flag), not a page. **`current`** answers one bundle.
7. **Command targets** use the short prefixes `bundle:`, `artifact:`, `hold:`, `gap:` and `proposal:`, so a 119-byte artifact identifier still fits the 128-byte target limit.

## Blocked and recorded limits

- **The tenant of a verification workspace** is derived, not stored: `modules/plugins` records none. If plugin workspaces become per tenant, `verificationTenant` must read the owner from the record.
- **Remote custody** is still attached only by tests and the step 7 hold copy. No command attaches a remote instance, because no real store may be connected.
- **Proposals are in memory**, like every registry here, and are lost on restart together with the evidence.
- **Offset paging** can skip or repeat a row when records are added between pages.
- **The stores read** walks every artifact of the workspace (at most `evidence_artifacts`).
- **Screens** are step 10.

## Tests

- `preservationcmds_test.go`:
  - **definitions:** every command's right, kind, mutating flag, author flag and declared refusals;
  - **refusals per command:** a member without the right, a service subject, a non-console client and no client, and another workspace's object;
  - **two-person hold release:** self-approval, a second proposal, a withdrawal by someone else, the purge refused while held, approval by a third administrator, a repeat and a withdrawal;
  - **lost right:** a suspended proposer closes the release, which stays unapplied;
  - **purge, deletion and shortening:** refusals while protected or named, two people recorded on a shortening, and a stale preview;
  - **single-actor commands:** their refusals, and `restrict` without `administer_modules`;
  - **trust hold:** allowed and refused rows;
  - **`within`:** an unknown workspace, an operational workspace and another tenant (calling the handler as `other-workspace`) are refused, and the verification workspace is accepted;
  - **an approved charge:** it reproduces in both contexts, then `restricted_operational` after `restrict` and `reproduced` within the verification workspace;
  - **guards:** the plugin bridge, and no `system` or `assistant` actor.
- `preservationreads_test.go`:
  - **every read:** no location, receipt, evidence identifier, data path, key identifier, stored bytes, `key_unavailable`, other-workspace object or installation-wide word;
  - **shapes:** the row keys and totals, and a `local_fs` instance shown as `declared, not enforced` with its store;
  - **stores:** unchanged after another workspace adds a remote store and a bundle;
  - **scope:** 404 for another workspace's bundle, items, current target and download; the malformed queries and parameters, and 403 without `view`;
  - **paging;**
  - **download:** exact bytes and digest header; 404 for a wrong role; 422 when not held; 403 once the `download` grant is revoked while `view` stays;
  - **OpenAPI:** the ten read entries, the command entries, the earlier entries kept, `x-preservation`, and no `key_unavailable`.
- `modules/evidence/list_test.go`: order, paging, totals, copies, workspace scope, compacted records and malformed pages.

## Step 9 review (2026-11-30): approved with conditions, corrected

1. **`close_gap`** (`gapCloser`). The artifact must have the gap's role and be an item of a confirmed bundle of the gap's customer and period. Otherwise the request is refused with `prerequisite_failed`. Under `evidence_confirm_open_gaps` = `refuse`, closing a gap can unblock billing, so it becomes a two-person proposal (`close_gap`), approved through `preservation.approve` like a release. Under `bind` it stays single-actor.
2. **`reproduce`.** `within` also requires `administer_modules`, the plugins verification right. At most one reproduction runs per workspace and four per installation; a busy request is refused with `dependency_unavailable` (retry later). The command framework passes fields only with `invalid_request`, so the reason is given in the log (`preservation_reproduction_busy`) and in `x-preservation.x-reproduce`. Commands already run under the server's domain lock, so the limit only takes effect if reproduction moves out of that lock.
3. **Identifiers.** Hold (`ph-`) and gap (`pg-`) numbers are counted per workspace, so one workspace's identifiers say nothing about another's activity (`TestHoldAndGapIdsArePerWorkspace`).
4. **Recorded for the owner:**
   - **`record_gap` under `refuse`** lets one administrator block billing confirmations for a customer and period. This is the conservative trade-off, flagged for the owner; recording a gap releases nothing.
   - **`extend`** stays single-actor. It only lengthens a retention, up to `preservationMaxExtend` (36,500 days).
   - **The tenant of a verification workspace** is derived from the boot workspace. This holds only while the server has one workspace.
   - **The three result-authority golden hashes** (`pending_history`, `applied_history`, `ceilings`) changed only because the seeded grant set changed. With the two `grantPreservation` calls removed, the old hashes pass unchanged. No amount, subject or approval digest changed.
5. **OpenAPI and the trust hold.** The 12 commands come from their definitions, and every one has a path (`TestPreservationOpenAPIEntriesAreAdditive`). The ten read routes are added to `x-reads` next to the existing entries, which are kept. The document never contains `key_unavailable`. The trust-hold rows for the 11 mutating commands are present (`TestHoldTableIsExplicitAndComplete`), and `reproduce` is allowed as a read-only command.

## Verification (2026-11-30, macOS)

These checks passed:
- `gofmt -l apps/api modules` reported no files;
- `go build ./...`;
- `go vet` over evidence, evidencestore, evidencelink and `./apps/api/...`;
- `go test -race -count=1` over evidence, evidencestore and evidencelink;
- `go test -count=1 -timeout 40m ./apps/api/...`, run alone (server 441 s; after the review fixes, passed again).

The first two full runs failed five existing tests in all. Deviation 4 records each of them and its fix. The largest new file has 619 lines (`preservationcmds.go`). No mutation run was performed. The tenant and security change review (permission and public contract) is still due.

# 16. Step 10 implementation

Branch `feat/HYB-191-step10-screens`, worktree `/private/tmp/hyb191j`, base main `caca2b79` (steps 1–9 included). Scope: console screens only; no server change.

## What was built

- **Shared parts** (`apps/console/src/shared/preservation/`): `api.ts` (strict parsers for the nine step 9 reads, and the download, which sends the CSRF header and returns the bytes with `X-Evidence-Digest`); `model.ts` (command identifiers, targets, verification labels, purge blocking reasons, offered actions, form checks); `copy.ts` (English, Korean and Arabic); `CommandPanel.tsx` (edit, check, confirm and send, the pattern of the P04 retention forms: required rationale up to 256 bytes, an error summary, a confirmation listing the facts and values, a note that two-person commands only propose, the irreversible effect on purge, deletion and shortening); `parts.tsx` (offset paging on the shared `ListSummary` and `ListPager`, read states); `preservation.css`.
- **S05** (`modules/sources/pages/evidence/Preservation.tsx`, `PreservationBundle.tsx`), shown with a signed-in service session (`service=local` keeps the HB-94 local evidence screen). Tab `evidence` (and `documents`): the bundle list (bundle, customer, period, verdict with rerun mode, retained until, evidence holds) and, beside it from 1100 px of content, the bundle panel: verdict, rerun mode, state, retention, sealing time, current, protection, evidence holds, the P04 retention hold state, links, open-gap rule, target, digest, correction and shortening facts; items not held and at-risk items with totals; gaps bound at sealing and open gaps; items paged, with digest, size, copies and their verification, and a download per held item. Actions: place a hold, extend, propose purge (only when unprotected), propose shortening (only for a bundle replaced as `confirmed_in_error` with no hold), reproduce with an optional verification workspace, and the reproduction result. Tab `validation`: gaps (record, close), restrict a version. Tab `retention`: stores with key responsibility, copies and lost copies.
- **P04** (`LivePreservation.tsx`, mounted by `Live.tsx` under the `holds` and `deletion` views): evidence holds by scope or bundle with propose release; evidence proposals with approve (another administrator) and withdraw (the proposer); bundles that cannot be purged, each with its reasons (evidence hold, retention hold, unknown retention hold, retention period); bundles with items not held or at risk, linked to S05; propose deletion of an evidence artifact.
- `local_fs` copies and stores read **Declared, not enforced**. `key_unavailable` is never offered or named: an unlisted loss reason reads "Reason not recognised". `copy_failed` is not offered when recording a gap.
- `views-qa.mjs` also loads the `sources` screens, so `--screens S05` works; the default list is unchanged.

## Deviations

1. **Revision source.** The preservation reads carry no revision, and mutating commands need `expected_revision`. The panel reads `/api/v1/retention` just before sending. A conflict keeps the confirmation and asks to confirm again.
2. **Purge blocking reasons are derived.** No read states why a bundle is protected. The P04 list uses the bundle row's `holds` and each protected row's detail (`retention_holds`); "retention period" is named only when neither explains it. It covers the current page of bundles (25), one detail read per protected row.
3. **S05 tabs.** The four existing tab keys are kept: `evidence` and `documents` show bundles, `validation` gaps and version restriction, `retention` stores. The selected bundle is component state, set from `bundle=` in the address on entry (P04 links use it); paging is not in the address.
4. **No owner picker** for a gap owner: a user ID is typed, as the command takes it.
5. **No ui-designer review was run** in this step, and no technical-writing review; the copy is an AI draft recorded in the glossary.

## Verification (2026-11-30, macOS, Node 26.7.0, Chromium headless shell 1243)

- `npx tsc --noEmit`: passed. `npm test`: 1685 tests, 1680 passed, 5 skipped, 0 failed (25 new in `shared/preservation/model.test.ts`; 28 after the review fixes, 1688 tests, 1683 passed).
- `views-qa.mjs --screens S05,P04` against `hb-api --seed sample` on 8850 and Vite on 8851, at 320 (en, ko, ar), 390 (en, ko) and 1440 (en, ko, ar): 722 passed, 0 failed.
- Commands against the sample API through the screens: P04 scope hold placed, release proposed, the proposer offered only Withdraw, the second administrator approved and the hold read Released; S05 gap recorded and listed, closing with an unknown artifact refused with a message (11 checks passed).
- With populated data (a temporary test harness serving `remoteWorld`, removed afterwards): hold on a bundle with local field errors, extend, reproduce (result `not_reproducible`, `not_linked`, as the fixture bundles are unlinked), download of an item with the server digest shown; 116 capture checks for overflow, computed coloured borders, the `local_fs` label and the absence of `key_unavailable`, all passed.
- Captures (not committed): 1440 px in English, Korean and Arabic and 390 px in English and Korean for S05 evidence, validation and retention and P04 holds and deletion.

## Limits

- A `CommandPanel` interaction test in the unit suite is absent; the flows were checked only in the browser runs above.
- The sample seed seals no bundle, so populated captures came from the test fixture world.
- Owner screen acceptance and the ui-designer rendered review are pending.

## ui-designer review (2026-11-30): three must findings fixed

1. **Stale notice.** Opening a command panel, or a refusal, now clears the earlier result notice (`NoticeReset` context in `CommandPanel.tsx`, `noticeAfter` in `model.ts`, tested).
2. **Duplicate labels.** The approval confirmation names the two rationales "Proposer's rationale" / 제안자의 근거 / مبرّر المقترِح and "Your approval rationale" / 내 승인 근거 / مبرّر اعتمادك (tested).
3. **Arabic order.** Customer and period are one left-to-right isolate with each value in its own `<bdi>` and the separator between them (`Pair` in `parts.tsx`, render-tested); this was the only place with two Latin values joined by a separator.

Rechecked: `npx tsc --noEmit`; `npm test` 1688 tests, 1683 passed, 5 skipped; views-qa for S05 and P04 722 passed, 0 failed; the command run 11 passed; recaptured S05-gap-refused, P04-approve-confirm and S05-evidence-ar-1440. The review's should and could findings and the open terminology questions go to a follow-up issue.
