---
type: Design
title: Stored and checked originals, extraction, collection links, persistence and screens for W-06
description: Records what of W-06 exists after HB-186, HYB-181, HYB-185 and HYB-191, and designs byte storage with size, ratio and content-safety checks, parsing, verified extraction, a checked collection link, refusal announcements, per-workspace locking, limits, retention, persistence, commands, file push, a module-only RT-01 event fold and the S03 and S05 screens as twelve mergeable steps with provisional installation defaults and the independent review's conditions.
status: draft
ticket: HYB-187
updated: 2026-11-30
---

# 1. Facts

Read on 2026-11-30 in `/private/tmp/hyb187` (branch `feat/HYB-187-design`, main `26b48087`). Planning: `requirements.md:107-119` (HB-06), `work-breakdown.md:88-94` (W-06: AR-02, AR-03, AR-05, DB-06, RT-01), `detailed-requirements.md` AR-03, AR-05, DB-06, RT-01, `ui-design.md:115-117`, `:573`, `:584`, `delivery-plan.md:40-42` (D05, D07). Previous records: `docs/features/HB-186/{plan,verification}.md`, `docs/features/HYB-185/design.md:1037-1070`, `docs/features/HYB-191/design.md:34-41`, `:151`.

## Intake (`modules/intake`, HB-186)

- **API.** `Register` (`registry.go:209`), `Stage` (`:292`), `Verify` (`:374`), `Seal` (`:445`), `Abandon` (`:471`), `Retire` (`:496`), `Artifact` (`:521`), `References` (`:543`), `Publish` (`manifest.go:241`), `Status` (`:281`), `Manifest` (`:322`), `Records` (`:341`).
- **Checks are declared, not run.** `Spec.Scan`, `Syntax` and `Bodies` are results stated by the caller; `NotRun` rejects (`registry.go:198-202`). `Size` and `Expanded` are declared numbers checked against `Limits.MaxSize`/`MaxRatio` (`types.go:286-296`). No bytes pass through the module.
- **Locking and digests.** One registry mutex (`registry.go:63`, `:79`). Each `Status` and `Publish` recomputes the subject's whole picture and its digests (`manifest.go:250`, `:290`).
- **Refusals that `Status` does not announce.** `Publish` refuses an empty first manifest (`manifest.go:264`) and the manifest limit (`:267`). `Status` reports neither (`manifest.go:291-300`, `types.go:262-270`).
- **Extraction.** `Verify` binds a derived artifact to a verifier id and an evidence id (`registry.go:374-399`). Nothing records who may verify, and records carry no source locator (`types.go:124-129`).
- **Collection link.** `Spec.Collection` is a free id checked only for form (`registry.go:133`).
- **State.** Everything is in memory.

## Wired

- **Intake.** It is constructed only inside the charge producer (`apps/api/server/approvalnormalized.go:127`), with `MaxSize` 1 MiB (`approvalproducer.go:18`) and `MaxRatio` 1. Its only production caller is the sample seed: `candidateseed.go:56` → `assembleSourceLocked` (`candidatesourceflow.go:192-232`).
  - The seed registers `Location: "synthetic-memory"` with all checks `Passed` (`candidatesource.go:242`).
  - `Verify`, `Abandon` and `Retire` have no caller.
- **Bytes.** `keepSource` puts each original into the HYB-191 evidence store as `evidence.SourceOriginal` (`candidatesourceflow.go:90`, `preservation.go:159-162`), and `keepManifest` encodes the manifest (`preservation.go:164-185`).
  - `evidencestore` encrypts with AES-GCM (`crypto.go:45`) under a process-only key, in a memory backend (`memory.go`).
  - Bytes and registries are lost on restart by the owner's pre-launch decision (`HYB-191/design.md:41`, `:151`).
  - Holds go through `placeHold` (`preservationretention.go:111`).
- **Connectors (HYB-185).**
  - `s.envelopes` is built (`connectorsettings.go:100`).
  - The collector submits envelopes (`collector.go:421-446`).
  - The trust push admits by peer fingerprint and path workspace and submits envelopes only (`sourcepush.go:144-207`, `pushBody` `:34-36`).
  - Collections are journaled through `modules/appendjournal` (`connectorjournal.go:40-46`, `:117`).
  - `Effective` sets `Countable` (`connectors/registry.go:716`). Synthetic collections are never countable.
  - Eviction keeps collections that `intake.References` names, read from the charge producer's registry only (`connectorjournal.go:198-199`).
- **Envelopes.** `sourceenvelope.Apply` always returns `Blocked` on data grace, calculation lock, issuance lock and late data (`store.go:242-248`, `types.go:64`). Envelopes are not journaled.
  - HYB-460 holds the prerequisites for unblocking it (`HYB-185/design.md:1037-1043`): durable envelopes, too-high revisions, abandoned rows, counting only through the effective collection, and per-kind consumption.
- **S03.** The live S03 is `LiveImports` (`apps/console/src/App.tsx:1314`, `modules/sources/pages/live-imports/api.ts:45`). It is served by the Python `focus_local` service at `/api/local-imports` (`modules/focus_local/http_service.py:96-125`), not by Go intake. Without `service=local`, S03 is the receipt reader (`App.tsx:183`).
- **S05.** `EvidenceScreen` is backed by the Python `/api/local-evidence` (`evidence/api.ts:143`). `EvidencePreservation` is the Go HYB-191 view (`App.tsx:151`, `:1286`).
- **Python.** `modules/focus_import` and `modules/focus_local` keep their own receipts, quarantine and storage. The HYB-185 join is blocked on D05 and D07.

- **Second `intake.Limits`.** `preservation.go:115` builds limits for the evidence reproducer. `evidencelink/reproduce.go:347-348` rebuilds a fresh intake registry from preserved bytes to replay a bundle. These limits must equal the producer's, or a reproduction refuses what was accepted (inferred risk). Step 2 derives both from one settings value.

# 2. Decision

- **Reuse what exists.** Extend `modules/intake`. Add one new package, `modules/sourcefile`, for streaming, limits, content-safety checks and parsing. Its name is free (`ls modules` on 2026-11-30).
  - Bytes that pass go to the existing evidence store through `keepSource`.
  - Persistence uses `appendjournal`.
  - File push reuses the trust admission of `sourcePush`.
- **Check before commit.** Size, ratio, structure, content safety, antivirus and the field allowlist all run during one streamed pass into a bounded, process-only scratch buffer. That buffer is encrypted with an ephemeral key and is never evidence.
  - Only a file that passes every check reaches `keepSource` and intake.
  - A refused file keeps only digest, size, format, reason and time. No byte of it is kept, logged or bundled.
  - The mapping is the allowlist (AR-05 "허용 필드"): any column or field it does not name means `Bodies=Found`.
- **Checks are run, not declared.** The server derives `Size`, `Expanded`, `Scan`, `Syntax` and `Bodies` itself. A caller-stated result is refused, except on the existing sample seed path.
- **DB-06 detection is best effort.** The real control is serving. An original is only ever served as a download, with the constant headers in section 3, and is never rendered. Detection adds reasons and refusals. It does not claim completeness against hex-escaped PDF names, object streams, `javascript:` URLs, iframe, object or SVG.
- **Antivirus is an external system.** Its only implementation is a synthetic test-signature scanner for sample and test modes. In operational mode, a missing scanner means `Scan=NotRun`, which rejects (D07).
- **Synthetic stays synthetic.** An artifact linked to a non-countable collection may be sealed but never published as billing input.
- **RT-01.** A pure module-level fold of envelope chains, with tests. Wiring it stays blocked on HYB-460 and the RT-01 rules, because a second consumption path would bypass `Apply` (stated).
- **Persistence: journal now, and mark what lost its originals.**
  - Intake metadata, staged rows and manifests are journaled. Bytes stay in memory under the owner's HYB-191 decision.
  - After a restart, every artifact whose bytes are gone stands `bytes_unavailable`, and every manifest that names one stands `originals_unavailable`.
  - Such a manifest is refused for final calculation, for reproduction and as the base of a new publication.
  - Receiving the same bytes again (equal digest) re-attaches the original and clears the mark.
  - Deferring was rejected: without the journal a restart loses the manifests themselves. With it, nothing is used without its original.
- **Alternatives rejected:**
  - Storing first and checking afterwards (review B1).
  - Publishing without the conflicting rows (review B2).
  - Treating the Python `focus_local` S03 as the Go intake view (D05, D07).

# 3. Provisional defaults

All are recorded for the owner's confirmation. Integer settings use `AccessSetting`; strings use flags.

| Decision | Value | Setting or constant | Reference |
| --- | --- | --- | --- |
| Source stable identifier | document = provider, source account, scope, document number. Rows: the source's row id; without one, file revision plus row locator. Installation is omitted, because one installation holds one registry; it is added where keys leave the installation (exports, bundles) | constant | HB-06 (`requirements.md:113`) |
| Event keys | `source_event_id`. A correction chain is keyed by its root; the newest current envelope wins | constant | RT-01 |
| Preservation store | `evidencestore` memory backend, AES-GCM, process key; not durable | constant (owner, HYB-191) | HB-06-D |
| Maximum file size | 64 MiB (1–4096) | setting `intake_max_file_mib` | HB-06-D |
| Decompression ratio | 20 (1–1000); expanded total ≤ 4 × maximum file | setting `intake_max_ratio` | HB-06-D |
| Antivirus | none in operational mode, so uploads are rejected; synthetic scanner in sample/test only | flag `--intake-scanner=none` | D07 |
| Field allowlist (AR-05) | the mapping's columns; anything else gives `Bodies=Found` before commit | constant | AR-05; review B1 |
| Refused files | metadata only (digest, size, format, reason, time), kept for 30 days (1–365) | setting `intake_refusal_days` | AR-05; review B1 |
| Conflict scope | the whole subject blocks; publishing without conflicting keys is not offered | constant | HB-06 completeness; review B2 |
| Document behind / equal bytes under two documents | blocking | settings `intake_block_behind` = 1, `intake_block_same_bytes` = 1 (0–1) | HB-186 plan.md:141, :196; review B2 |
| Extraction verification | a human other than the uploader (the connection, for pushes) and the extractor confirms every amount and currency against its locator. Evidence: the comparison record id | constant | AR-03 |
| Artifact metadata (AR-03) | sender, recipient, original number and stated totals are required on originals | constant | AR-03 |
| Who publishes / retires | `publish_inputs`, not the uploader / `retire_sources` proposer plus a different approver | constant | HB-186 undecided |
| Capacities | artifacts 10000 per workspace; records 2000000; chunk 10000 rows; manifests 1000 per subject; global records 20000000, reserved atomically | settings `intake_artifacts`, `intake_records`, `intake_chunk_rows`, `intake_manifests`, `intake_records_total` | HB-06 ≥ 100k rows |
| Retention | unsealed 30 days (1–365); retired artifacts and superseded manifests 3650 days (30–36500); never while referenced or held | settings `intake_unsealed_days`, `intake_retention_days` | retention-access.md:73; D06 |
| Safe view | cells starting with `=`, `+`, `-`, `@`, tab or CR get a `'` prefix. Bidi controls (U+202A–202E, U+2066–2069, U+200E, U+200F, U+061C) are shown as visible escapes. Machine values are unchanged | constant | DB-06 |
| Original download | `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, `Content-Type: application/octet-stream`, `Content-Security-Policy: sandbox; default-src 'none'`, `Cache-Control: no-store` | constant | DB-06 |

# 4. Review conditions

The independent design review returned PASS with conditions and three blocking findings. Steps 3, 4, 7 and 8 need a bounded re-review of this revision before they start.

- **B1, AR-05 and DB-06.**
  - Check before commit: one streamed pass, an ephemeral scratch buffer, and storage only after passing.
  - Refused files keep metadata only.
  - The mapping is the allowlist.
  - Applied in steps 3 and 4.
- **B2, completeness.**
  - Behind and same-bytes block by default.
  - The option to publish without conflicting rows is dropped, so every manifest is complete or not published.
  - Applied in step 7.
- **B3, durable bytes.** Journal now, and mark `bytes_unavailable` and `originals_unavailable` on restart. Marked manifests are refused for final use, reproduction and as a base; re-attaching the same digest clears the mark. Applied in step 8, with consumer checks in the candidate source path and the evidence reproducer.
- **Non-blocking findings, all applied:**
  - the reproducer limits;
  - best-effort detection plus the download control;
  - full formula and bidi escaping;
  - AR-03 metadata, and the verifier separated from a pushing connection;
  - pushes gated by a collection link;
  - an atomic global capacity;
  - why installation is omitted from the receive key;
  - the blocked list;
  - the tests.

# 5. Steps

Each step merges on its own, keeps `go test -race ./...` green, keeps files under 1,500 lines, and records its review in `docs/features/HYB-187/review.md`. Sizes are estimates.

## Step 1. Refusal announcements, per-workspace locking, cached pictures (~700; DBA and financial review)

- **Files.** `modules/intake`: `registry.go`, `manifest.go`, `types.go`, a new `cache.go`, tests.
- **Changes.**
  - `StatusView.WouldRefuse` takes one of `blocked`, `empty_first`, `manifest_limit` or `none`. It is computed by the function `Publish` uses.
  - Per-workspace mutexes guard workspace data.
  - Global capacities (artifacts and records across workspaces) are reserved with an atomic compare-and-add before the workspace change and released on failure. The workspace lock is held only once the reservation has succeeded.
  - Each subject caches its picture, invalidated on every change.
- **Invariants.**
  - `Publish` refuses if and only if `WouldRefuse` is not `none`.
  - The cached picture equals a fresh one.
  - The global total never exceeds its cap under concurrency.

## Step 2. Limits as settings and retention (~600; DBA and financial review)

- **Files.** New `apps/api/server/intakesettings.go`. `approvalnormalized.go:127` and `preservation.go:115` take one shared `intake.Limits`. New `modules/intake/retention.go`, tests.
- **Changes.** `Evict(now, unsealed, retention, keep)` removes old artifacts and manifests. It keeps each subject's latest manifest and whatever `keep` names: runs, bundles, holds and connector references. Tombstones are id and digest, and re-registering a tombstoned id is refused.
- **Refusals.** Out-of-range settings; a capacity below what is stored.

## Step 3. Checked streaming, DB-06 and antivirus before commit (~900; security review; re-review)

- **Files.** New `modules/sourcefile`: `stream.go`, `safety.go`, `scanner.go`, `scratch.go`, tests and fixtures. `candidatesourceflow.go` routes through it.
- **Stream.**
  - One pass computes SHA-256, size and a format sniff.
  - gzip and zip are expanded under byte and ratio caps. Nested or encrypted archives and path traversal are refused.
  - The pass writes to an ephemeral, encrypted scratch buffer capped at the maximum size. The buffer is wiped on every outcome.
- **Checks.**
  - XLSX: `vbaProject.bin`, `externalLinks/`, `connections.xml`, external relationship targets.
  - PDF: `/JavaScript`, `/JS`, `/Launch`, `/URI`, `/GoToR`, `/OpenAction`, `/AA`, `/EmbeddedFile`, including hex-escaped names (`#4A`) and names inside object streams that the checker can inflate. An object stream it cannot inflate gives `Scan=Failed` (`unscannable_stream`).
  - HTML and SVG: `<script>`, `<iframe>`, `<object>`, `<embed>`, `on*` attributes, `javascript:` URLs.
  - The antivirus port.
- **Commit.** Only a fully passing file goes to `keepSource`, which must return the same digest. Then it is registered.
- **Invariants.**
  - A refused file leaves no byte in the evidence store, logs or bundles.
  - The package imports no `net` and no renderer.
  - Detection is best effort; the download headers are the control.
- **Refusals.** Size or ratio exceeded; a nested or encrypted archive; any safety reason; `Scan=NotRun`; a digest mismatch.

## Step 4. Allowlisted parsing with locators, AR-05 (~800; financial and DBA review; re-review)

- **Files.** New `modules/sourcefile/parse.go` (CSV and JSON lines). `modules/intake/types.go`: `Record.Locator` and the artifact metadata `Sender`, `Recipient`, `OriginalNumber`, `StatedTotals`. Tests.
- **Ordering.** Parsing runs inside the step 3 pass, before commit. Any header or JSON field outside the mapping gives `Bodies=Found`, and the file is refused under B1.
- **Values.** Amounts use `packages/primitives/decimal`, never floats. Ids and decimals are kept as text. Rows go to `Stage` in chunks after commit.
- **Refusals.** A missing mapped column; a duplicated header; a malformed number or currency; row or cell limits; missing AR-03 metadata.

## Step 5. Extraction candidates and verification, AR-03 (~700; financial review)

- **Files.** `modules/intake/registry.go`, new `extraction.go`, `modules/sourcefile/extract.go` (port), tests.
- **Changes.**
  - A derived artifact names its original, method and a per-record locator.
  - `Verify` needs a human other than the uploader and the extractor. For a pushed original, the uploader is the trust connection, and the verifier must be a human outside that connection's binding approvers.
  - The evidence must confirm every record digest.
  - The only extractor is a synthetic fixture extractor, which can produce decimal and currency misreads.
- **Refusals.** Self-verification; an assistant or system actor; partial evidence; an original that is `bytes_unavailable`.

## Step 6. Checked link to an effective collection (~450; financial and tenant review)

- **Files.** `modules/intake` (`Linker` port), `apps/api/server/intakelink.go`, tests.
- **Rules.**
  - `Spec.Collection` must name a completed collection in the same workspace whose provider, scope, period and kind are `provider_original` and match the subject.
  - `Status` and `Publish` re-check it: `collection_not_effective` or `collection_not_countable`.
  - Another workspace answers not-found.

## Step 7. Completeness policies (~400; financial review; re-review)

- **Files.** `modules/intake/manifest.go`, tests.
- **Changes.** The settings `intake_block_behind` and `intake_block_same_bytes` turn their lists into blockers. Conflicts always block the subject.
- **Invariant.** A manifest exists only for a subject without conflict, unreadable document or enabled behind or same-bytes finding.

## Step 8. Intake journal and unavailable originals (~850; DBA and financial review; re-review)

- **Files.** New `apps/api/server/intakejournal.go` and `modules/intake/journal.go` (`Op`, `Restore`, `Recorder`, as in `connectors/journal.go`). `candidatesourceflow.go` (`verifySource`) and `evidencelink` reproducer checks. Tests.
- **Journaled.** Registrations, chunks, verifications, seals, abandonments, retirements, manifests and tombstones, appended before the change is confirmed.
- **Restart.**
  - Replay runs before any command.
  - Each artifact is checked against the evidence store, giving `bytes_unavailable` where its bytes are gone.
  - Manifests naming such an artifact get `originals_unavailable`. `Manifest` and `Status` show it.
  - The candidate path, the reproducer and `Publish` (as a base) refuse it with `originals_unavailable`.
  - `source_reattach` with equal bytes clears the mark.
- **Refusals.** A corrupt journal stops start-up with `ErrConfig`; a limit below stored content stops start-up; re-attaching with a different digest.

## Step 9. Commands, permissions, upload, reads and download (~900; tenant, security and public-contract review)

- **Files.** New `apps/api/server/intakecmds.go`, `intakeupload.go`, `intakeread.go`, tests. `modules/auth/types.go` gets new actions `import_sources`, `verify_extractions`, `publish_inputs` and `retire_sources`. Also `openapi.go` and `boundary.go`.
- **Commands.**
  - `source_upload`: streamed, behind session and CSRF, capped before reading.
  - `source_reattach`.
  - `extraction_verify`.
  - `source_publish`.
  - `source_retire_propose|approve`.
  - `source_abandon`.
- **Reads.** Subject status with `WouldRefuse` and marks; artifacts; manifest records; and the safe view, which escapes per section 3.
- **Download.** `GET .../artifacts/{id}/original` uses the existing evidence download permission and the constant headers.
- **Refusals.**
  - another workspace (404);
  - self-approval;
  - an API client on an approval;
  - an assistant actor;
  - a stale manifest number;
  - an upload over the cap.

## Step 10. File push over trust connections, AR-02 (~600; security and tenant review)

- **Files.** `sourcepush.go`, new `sourcefilepush.go`, tests.
- **Admission.** `POST /api/v1/sources/{workspace}/files` reuses `peerFingerprint`, `verifierFor`, `admit`, `pushBinding` and `verify`. The signature covers the file digest.
- **Collection required.** A pushed file must name a collection of the binding, which step 6 checks. A push without one is refused (`collection_required`), so a push cannot skip the countability gate.
- **Refusals.** Every `sourcePush` refusal; a provider or scope mismatch; a file over the cap; the stand-in.

## Step 11. RT-01 event fold, module only (~600; financial review)

- **Files.** New `modules/intake/events.go`, tests.
- **Changes.** `FoldEvents(subject, []EventRow)` returns one event-key document version holding the current member of each chain, keyed by the root.
- **Refusals.** A cycle, a fork, an unknown predecessor, mixed kinds.
- **Wiring.** No server caller; wiring is blocked.

## Step 12. Screens S03 and S05 (~900; ui-designer review; owner screen verification)

- **Files.** New `apps/console/src/modules/sources/pages/imports-service/` (S03 Go intake panel) and `pages/evidence/SourceOriginals.tsx`, API clients, EN/KO/AR copy, tests.
- **S03.**
  - Shows revisions, hashes, sizes, rows, check reasons, refused-file metadata, conflicts, behind and same-bytes findings, `WouldRefuse`, `originals_unavailable` and the collection link.
  - Actions: upload, re-attach, verify, publish, retire and abandon.
  - The Python S03 stays a separately labelled source.
- **S05.** Shows the original (download only), the safe view and the machine file as distinct items, and the extraction side by side by locator with the verifier.
- **Rules.** `service-screen-style.md`, the terminology guide and `hb-screen-regression`. Synthetic data is labelled.

# 6. Tests

- **Per step.** The literal refusals above, against a second workspace that exists, and every setting at its minimum, maximum and out of range.
- **Properties.**
  - `WouldRefuse` and cache equivalence (step 1).
  - No conflicting key in any manifest (step 7).
  - Fold order independence (step 11).
  - Journal replay equals live state (step 8).
- **Reviewer additions.**
  - No byte of a body-bearing or refused file is found in the evidence store, logs or bundles: a sentinel byte string is searched for (steps 3 and 4).
  - Hex-escaped PDF names and names inside object streams are detected; an uninflatable object stream is refused (step 3).
  - The download response has exactly the constant headers (step 9).
  - Concurrent workspaces hitting the global capacity never exceed it (step 1).
  - A manifest with an unavailable original is refused by the candidate path, the reproducer and `Publish`, and accepted after re-attaching (step 8).
  - A pushed file cannot be verified by its connection or that connection's binding approvers (step 5).
  - Formula prefixes for `= + - @`, tab and CR, and bidi escapes (step 9).
- **HB-06 acceptance, synthetic.** More than 100,000 rows uploaded, interrupted and received again; counts, sums and hashes equal; conflicts never published.
- **Other fixtures.**
  - DB-06: HTML, SVG and formula payloads; PDF with an external URI and JavaScript; XLSX with a macro and an external connection; a zip bomb; a nested archive; path traversal. Long ids and decimals are kept.
  - AR-03: misreads blocked until verified.
  - AR-02: the file-push negatives.
- **Mutation runs.** Per step, cleaning GOCACHE per batch.
- **Not tested.** Real provider files, a real antivirus or OCR engine, a real certificate authority, other operating systems.

# 7. Out of scope and blocked

- **Blocked on D07.**
  - A real antivirus engine, so operational uploads are rejected until one is configured.
  - Real OCR or PDF extraction.
  - Real provider files and formats.
  - A real supported spreadsheet application for the DB-06 format, precision and safety check (`detailed-requirements.md` DB-06).
  - XLSX and Parquet parsing beyond the safety checks (inferred: no library in `go.mod`).
- **Blocked on AR-05 policy per source.** Each source's allowed-field list beyond the mapping, and its approval. Until then, the mapping is the only allowlist.
- **Blocked on HYB-460 and the RT-01 rules.** Wiring the event fold; manifests from envelopes; `sourceenvelope.Apply`.
- **Blocked on D05 and D07: the Python join.** The `focus_import` and `focus_local` data stay separate; "nothing may read both for one period" remains an operating rule.
- **Blocked on the owner's HYB-191 decision.** Durable bytes. Until then, `originals_unavailable` after a restart.
- **Blocked on D06.** The final retention periods and deletion of originals.
- **Owner screen verification for step 12.** Design review and source inspection are not screen acceptance.
- **Out of scope.** HB-07 and later manifest consumers; deployment; screens other than S03 and S05.

## Re-review conditions (steps 3 and 8)

- **Scratch buffer.** If it is in memory, cap concurrent uploads, because each buffer can reach 64 MiB. If it is on disk, encrypt it under a key held only by the process, sweep it at start, and give it owner-only permissions. In both cases, logs carry field names and reasons, never values.
- **Re-attach.** `source_reattach` takes its bytes only from the request, never from a digest lookup in the store. It finds the artifact only in the session's workspace (another workspace answers 404) and re-runs the full step 3 pass.

## Step 1 implementation

- `StatusView.WouldRefuse` returns `none`, `blocked`, `empty_first` or `manifest_limit` (constants `Refuse*`). Both `Status` and `Publish` compute it through the same `wouldRefuse` function. `Publish` still checks `expected` (`ErrConflict`) after the unchanged-attribution answer, as before.
- Each workspace has its own mutex. The registry mutex now guards only the clock read and the workspace map, and is never held while a workspace lock is held.
- New `Limits.TotalArtifacts` and `Limits.TotalRecords` set the global caps. `Register` reserves one artifact, and `Stage` reserves its chunk's records, by compare-and-add before taking the workspace lock. The reservation is released whenever nothing is kept: a repeat, a conflict, a refusal or a contradiction. `drop` returns held records to the global count. Until step 2 adds the settings, the server constants are 100000 artifacts and 20000000 records.
- Each subject caches its picture. `Register`, `Seal` and `drop` (which covers Abandon, Retire and contradiction) clear the cache of the affected subject. Views copy listed items and blockers, so callers cannot alter the cache.
- Tests are in `cache_test.go`:
  - a literal test for each refusal;
  - a property test (seed 1871, 80 rounds) showing that `Publish` refuses if and only if `WouldRefuse` is not `none`, and that the cached picture equals a fresh one after every step; every refusal kind was reached;
  - 8 concurrent workspaces against both global caps, under `-race`;
  - release of the reservation on every path that keeps nothing.
- Manual mutations of the cache invalidations, the release in `drop`, the cap comparison, the reservation, and the two refusal cases were all killed.

## Step 1 review carry-forwards

The tenant and financial change review approved step 1 with no blocking findings. Carried forward:
- **Step 2.** Retention eviction must call `touch`, so that cached pictures are invalidated.
- **Provisional (noisy neighbour).** The global caps are shared. One workspace can use up `TotalRecords` and leave other workspaces refused, while each workspace is capped separately.
- **Unbounded map.** Refused registrations can leave empty workspace entries, so the workspace map can grow without bound. Prune it in a later step.

## Step 2 implementation

**Settings.** New `apps/api/server/intakesettings.go` adds ten settings. The step 1 constants are removed.

| Setting | Default | Range |
| --- | --- | --- |
| `intake_max_file_mib` | 64 | 1–4096 |
| `intake_max_ratio` | 20 | 1–1000 |
| `intake_artifacts` | 10000 | 1–1000000 |
| `intake_records` | 2000000 | 1000–100000000 |
| `intake_chunk_rows` | 10000 | 1000–1000000 |
| `intake_manifests` | 1000 | 1–100000 |
| `intake_artifacts_total` | 100000 | 1–100000000 |
| `intake_records_total` | 20000000 | 1000–1000000000 |
| `intake_unsealed_days` | 30 | 1–365 |
| `intake_retention_days` | 3650 | 30–36500 |

- The design table gives ranges only for file size, ratio and retention. The other ranges, and `intake_artifacts_total`, are provisional choices.
- Start-up refuses these combinations with `ErrConfig`:
  - a global total below its per-workspace capacity;
  - a chunk larger than the workspace record capacity.
- The minimum for `intake_chunk_rows` is the producer's 1000-row chunk.
- `Limits.Chunks` follows `intake_records`, because no chunk-count setting is planned.
- The producer and the evidence reproducer receive the same `intake.Limits` value, built from the validated settings.

**Retention** (`modules/intake/retention.go`).
- `Evict(now, unsealed, retention, keep)` removes artifacts that were never sealed (Staging, Rejected, Inconsistent, Abandoned) once `unsealed` has passed since their last change.
- It removes retired artifacts and superseded manifests after `retention`. A manifest's period runs from when it was superseded.
- It always keeps:
  - each subject's latest manifest;
  - artifacts named in a remaining manifest;
  - originals of remaining extractions;
  - anything `keep` names (`Held` carries the workspace, subject, artifact, bytes, collection and manifest).
- Eviction releases records and capacity and calls `touch`.
- A removed artifact leaves a `Tombstone` (id, bytes, record digest, state, time). Every artifact call on that id answers `ErrEvicted`, which wraps `ErrRejected`.
- A removed manifest keeps its number, content and attribution. `Manifest` returns that view marked `Evicted` together with `ErrEvicted`; `Records` refuses it. Removed manifests free their per-subject slot.
- `Fits(limits)` refuses with `ErrLimit` a capacity below what is stored. Its caller arrives with the journal (step 8).
- A derived registration in an unknown workspace no longer creates an empty workspace entry. That closes the unbounded-map carry-forward.

**Not wired.** No server sweep calls `Evict` yet. A correct `keep` needs lookups for runs, bundles and holds that refer to intake manifests and artifacts, and none exist. Until a later step adds them, the retention settings are validated but have no effect.

**Provisional pending D06.** The retention periods, tombstones kept without limit, and the final deletion of originals.

**Tests.**
- `retention_test.go`: periods, `keep`, originals of remaining extractions, tombstones, malformed calls, `Fits`, no empty workspace entry, and eviction beside writers under `-race`.
- `intakesettings_test.go`: each setting at its minimum, maximum and out of range; the cross-setting refusals; one limits value reaching the producer.
- 14 manual mutations, all killed.

## Step 2 review carry-forwards

The financial and data-integrity review approved step 2 with no blocking findings. Carried forward:
- **Residual.** `Evict` must not be wired into a server sweep until `keep` covers runs, HYB-191 evidence bundles that cite older manifests, holds and connector references, with a test for each.
- **Step 3.** `Stage` must update the artifact's `changed` time, so that an upload still receiving chunks cannot expire mid-upload.
- **`Fits` is not atomic** across locks. That is acceptable only because it runs at start.

## Step 3 implementation

**Package.** New `modules/sourcefile` with `stream.go`, `safety.go`, `scanner.go`, `scratch.go` and `checker.go`. It imports no `net`, `os` or renderer; a test enforces this.

**One pass.**
- `Checker.Check` reads the request stream once. As it reads, it computes SHA-256 and the size and writes into the scratch buffer. It stops one byte past the size limit.
- The scratch buffer is in memory, in 64 KiB chunks sealed by AES-GCM under a random key that belongs to that buffer alone. It is wiped (ciphertext and key) on every outcome. It is never on disk, so no disk sweep is needed.
- The scratch buffer is in memory, so `intake_concurrent_checks` caps how many files are checked at once (default 2, range 1–64). A check beyond the cap gets `ErrBusy`, which the source path reports as `errCandidateLimit`.
- The checks then read a decrypted copy of the buffer: the format sniff, gzip and zip expansion, content safety, the antivirus port and the field allowlist.
  - Expansion is capped at the lower of `size × intake_max_ratio` and 4 × the maximum file size. PDF stream inflation counts against the same budget.
  - Every gzip member is read.
- **Memory note.** While a check runs, plaintext sits transiently in memory, up to 5 × the maximum file size per check. The concurrency cap bounds the total.

**Reasons.**
- Size and expansion: `too_large`, `ratio_exceeded`.
- Archives: `nested_archive` (by magic or by name), `encrypted_archive`, `path_traversal`, `archive_entries` (1000), `unreadable_archive`, `unknown_format`.
- PDF names, including `#xx` escapes and names inside inflatable Flate streams: `pdf_javascript`, `pdf_launch`, `pdf_uri`, `pdf_gotor`, `pdf_open_action`, `pdf_additional_action`, `pdf_embedded_file`, `pdf_encrypted`.
  - `unscannable_stream` covers a Flate stream that does not inflate, an object stream with any other filter, and a missing `endstream`.
- HTML and SVG: `markup_script`, `markup_iframe`, `markup_object`, `markup_embed`, `markup_event_handler`, `markup_javascript_url`. The URL check runs after numeric and named entity decoding and after whitespace is removed.
- XLSX: `workbook_macro`, `workbook_external_link`, `workbook_connection`, `workbook_embedded_object`, `workbook_external_target`.
- Antivirus: `scan_not_run`, `scan_unavailable`, `scan_infected`.
- Fields: `syntax_invalid`, `unexpected_field`, `fields_not_checked`.
- Mapping to intake checks:
  - Safety and antivirus reasons give `Scan=Failed`.
  - A missing or failing engine gives `Scan=NotRun`.
  - Structure reasons give `Syntax=Failed`.
  - An unexpected field gives `Bodies=Failed`. (Intake's `Bodies` check uses `Failed` for this, which the design calls `Bodies=Found`.)

**Allowlist.**
- CSV headers and JSON record keys are checked against the mapping's source columns, as are the cell names of the existing `cells` layout.
- `Bodies=Passed` is reported only when an allowlist check actually ran over the file's content. Every other case is refused with `Bodies=NotRun` and `fields_not_checked` (review B1):
  - XLSX, until step 4 parses sheets;
  - PDF, HTML and SVG;
  - an archive holding none of the checked formats, or any one unchecked entry.

**Commit.**
- `candidatesourceflow.go` now checks each artifact before registering it, through the new `candidatesourcecheck.go`.
- The intake spec takes `Scan`, `Syntax` and `Bodies` from the result. The digest, size and expansion must equal the declared ones.
- `Held.Commit` hands the bytes to `keepSource`, which now returns the stored digest. A different digest is `ErrDigest`.
- Only then does `Register` run. The old order was register first and keep after.
- A refused file returns `sourceRefusal`, which wraps `errCandidateInvalid`. It is logged as `source_file_refused` with workspace, artifact, format, size, digest and reasons. Field names can themselves be body text, so the log carries only their count and the first 12 hex characters of each name's SHA-256, never the names or any values.

**Refusal metadata.**
- Digest, size, format, reasons and time are kept per workspace, at most 10000 entries, for `intake_refusal_days` (default 30, range 1–365).
- A too-large file has no digest, because it is not read to the end.
- The metadata is in memory and is lost on restart until step 8.

**Antivirus.**
- `Config.IntakeScanner` and the flag `--intake-scanner` accept `none` or `synthetic`.
- Empty means `synthetic` for `seed=sample` and `none` otherwise. `synthetic` with `seed=none` refuses start-up with `ErrConfig`.
- In operational mode every source file is refused with `scan_not_run`. `seed=sample` with `none` fails at the seed for the same reason.

**Download.** The existing evidence download already sent `Content-Disposition: attachment`, `nosniff`, `application/octet-stream` and `no-store`. It now also sends `Content-Security-Policy: sandbox; default-src 'none'`. The intake original download (S05) remains step 9.

**Carry-forward.** `Stage` now sets `changed` when it accepts a new chunk; a repeated chunk does not, so an upload still receiving chunks cannot expire.

**Residual (owner rule required).** Document originals awaiting extraction (PDF, HTML, SVG) need an owner-confirmed AR-05 rule before any step may accept them. Until then they are refused; no rule is assumed here.

**Slots.** `Check` releases its concurrency slot and wipes the scratch buffer in a `defer`, so a panic in a check or a scanner cannot leak a slot.

**Idempotency.** Resending the same artifact runs the check again and reaches `keepSource` with the same digest. The evidence store keeps one unchanged artifact (tested).

**Best effort.** Detection is best effort. Names hidden behind filters the checker cannot decode, scripts outside the listed markup forms, and engines beyond the synthetic signature are not claimed. The control is serving originals only as downloads with the headers above.
- Entity-encoded bypasses beyond the decoding listed above are accepted risks, because downloads are sandboxed.
- Plaintext copies made by `io.ReadAll`, `bytes.ToLower` and the CSV, JSON, gzip, zip and zlib decoders are not cleared. They live until garbage collection. Only the scratch buffer, its key and the decrypted copy the checker owns are cleared.

**Tests.**
- `modules/sourcefile`:
  - size, ratio and expansion limits;
  - nested, encrypted and traversing archives;
  - PDF escaped names and object streams;
  - `javascript:` URLs, iframe, object, embed, event handlers and SVG;
  - workbook risks;
  - the allowlist for CSV, JSON records and cells;
  - antivirus outcomes, including a signature in a gzip header and in a second member;
  - refusal metadata only, with its expiry and cap;
  - concurrent checks under `-race`;
  - scratch encryption and wiping;
  - no forbidden imports.
- `apps/api/server`:
  - the sentinel test: no body byte in the evidence store, its bundles, logs or refusal metadata, and nothing registered in intake;
  - the concurrency limit;
  - the scanner choices;
  - a sample seed without a scanner;
  - the download headers;
  - the limits mapping.
- `modules/intake`: staging refreshes the change time.
- Manual mutations were run; every survivor led to an added test and was then killed.

## Step 4 implementation

**Parsing.**
- New `modules/sourcefile/parse.go` (CSV, JSON array, JSON lines and the existing `cells` layout) and `workbook.go` (XLSX).
- Parsing runs inside the step 3 pass, before commit.
- A passing file exposes its rows through `Held.Rows()` until it is committed or wiped. `Result`, `RefusedError` and refusal metadata never carry a value.

**Locators.** Every row and cell records where it was read:

| Format | Row | Cell |
| --- | --- | --- |
| CSV | `csv:r{record}` (the header is `r1`) | `…:c{column}` |
| JSON array | `json:i{item}` | the row's locator |
| JSON lines | `jsonl:l{physical line}` | the row's locator |
| `cells` layout | `cells:i{item}` | the row's locator |
| XLSX | `xlsx:s{N}:r{row}` | `xlsx:s{N}:{A1 reference}` |

`N` is the sheet's position in `workbook.xml` (see the review fixes below).

- Inside archives the locator is prefixed with `gzip:` or `zip:e{entry}:`.
- JSON cells are located by row plus field name.

**XLSX.**
- Every listed worksheet is read in workbook order. The first row with cells is that sheet's header; a sheet without cells is ignored.
- The header is checked against the mapping. Each header cell must be non-blank and unique.
- A value in a column without a header refuses the file; blank or null cells in such columns are skipped.
- Cell types `s`, `inlineStr`, `str`, `n`, `b`, `e` and `d` are read as text. Dates stay serial numbers. Phonetic runs (`rPh`) are excluded. Formula cells are refused (see the review fixes below).
- XLSX now passes when its allowlist check passes. It is no longer refused with `fields_not_checked`.

**Bounds.**
- New `sourcefile.Limits`: `Rows` (`intake_records`), `Cells` (20000000), `CellBytes` (32768), `SharedStrings` (1000000) and `SheetBytes` (4 × the maximum file size).
- New reasons: `row_limit`, `cell_limit`, `cell_too_long`, `shared_strings_limit` and `sheet_limit`.
- A shared string repeated across many cells counts every cell.
- The cell, shared-string and size limits are provisional constants.

**Values.**
- `Expect.Required` columns must exist; otherwise `missing_field`.
- `Expect.Amount` must parse with the decimal profile; otherwise `malformed_amount`. Ids and decimals stay text, never floats.
- `Expect.Currency` must be three upper-case letters; otherwise `malformed_currency`.
- These reasons give `Syntax=Failed`.
- The source path requires and checks the cost and currency fields.

**Passed only when run.**
- `Scan=Passed` needs the scanner to have run.
- `Syntax=Passed` needs every content item to have been parsed completely.
- `Bodies=Passed` needs the allowlist check to have run over every item.
- Otherwise each check is `NotRun`. A too-large file is now `Scan` and `Syntax` `NotRun`.
- PDF, HTML and SVG remain refused (`fields_not_checked`; the residual from step 3 stands).

**Intake.**
- `Record.Locator` is required (id form) and is part of the chunk digest, so the same chunk read from elsewhere is a contradiction. It is carried to `ManifestRecord.Locator` (JSON omitted when empty).
- **Locators and digests.** Content and attribution digests deliberately exclude locators. Including them changed the preserved candidate v5 and v6 bytes, which are compatibility fixtures. Each manifest record still keeps its locator, and the evidence encoding of a manifest carries it (tested in intake and in the server path).
- AR-03: originals require `Sender`, `Recipient` and `OriginalNumber` (non-empty UTF-8 text without control characters, at most 256 bytes) and `StatedTotals` (at least one currency with a decimal).
- `StatedTotals` is normalized like `Sums` and is part of the registration fingerprint. Derived artifacts carry none of these fields, because they inherit them from their original.
- For an original with `Totals=SourceStated`, `StatedTotals` must equal `Sums` by value, with the same currencies. A mismatch is `ErrInvalid`. With `CallerComputed` the two are independent. The reference model follows the same rule.

**Source path.**
- The synthetic sample sets the sender to the mapping provider, the recipient to the workspace, the original number to the document and the stated totals to the artifact sums.
- **Row matching.** `checkSource` passes the cost and currency fields as required, amount and currency columns. `locateRows` then compares the parsed rows with the packet rows, in order:
  - the row counts must be equal;
  - each parsed row's key must equal the packet row's key and its intake record's key;
  - the cell counts must be equal;
  - every packet cell must exist in the parsed row with the same text and null flag.

  Only when every row matches is each row's locator copied onto its intake record. Any difference refuses the artifact with `errCandidateInvalid` before `keepSource` runs.
- The preservation decoder copies locators from the manifest.

**Reproduction.**
- The scratch replay registry fills placeholders for AR-03 metadata: party `reproduction`, the document as the number, and the sums as stated totals, or `XXX 0` for a scan.
- Reproduction compares content, not this metadata.

**Tests.**
- Locator round trips:
  - CSV locators re-read through `encoding/csv`;
  - JSON, gzip and zip prefixes;
  - XLSX references across two sheets;
  - manifest records in the server path.
- XLSX:
  - allowlist pass and fail, including a second sheet;
  - missing, duplicate and blank headers, and values without a header;
  - malformed amounts and currencies, and bad references, types and XML;
  - phonetic runs and sheet order.
- Shared-string, cell, row and sheet bombs.
- Sentinel tests: workbook values never appear in errors, results or refusals, at module and server level.
- AR-03 metadata refusals, normalization and conflict; locator validation and contradiction.
- Manual mutations of parsing, workbook, intake metadata and locator code were all killed after test additions.

### Step 4 review fixes

- **B1, workbook parts.** Sheets are resolved through `xl/workbook.xml` and `xl/_rels/workbook.xml.rels`, not through file names. Only these parts count as checked:
  - `[Content_Types].xml`, `_rels/.rels`, `xl/workbook.xml` and its rels;
  - the parts its rels name as styles and theme;
  - the shared strings;
  - the worksheets listed in `workbook.xml`.

  Any other part makes the result `fields_not_checked`, with `Bodies=NotRun`. That includes comments, threaded comments, pivot caches, drawings and text boxes, customXml, tables, docProps, calcChain, sheet rels and unlisted sheets.
- **Other unchecked content.** The same result follows when:
  - `workbook.xml` holds any element other than `fileVersion`, `workbookPr`, `bookViews`, `sheets` and `calcPr` (for example `definedNames` or `extLst`);
  - a sheet name is not Excel's default `Sheet{N}`;
  - a worksheet has a top-level element outside `sheetPr`, `dimension`, `sheetViews`, `sheetFormatPr`, `cols`, `sheetData`, `mergeCells`, `printOptions`, `pageMargins` and `pageSetup` (for example `headerFooter`, `hyperlinks` or `dataValidations`).
- **Structure.** Structural faults give `Syntax=Failed`:
  - a missing workbook or rels part;
  - a sheet whose relation is missing, external, not a worksheet or already used;
  - a missing target part;
  - a duplicated relation id or zip entry;
  - a wrong root element.
- **Practical effect (residual).** Workbooks saved by Excel normally carry docProps, named sheets and extension lists. They are therefore refused until an owner-confirmed AR-05 rule covers those parts.
- **B2, formulas.** Any cell with `<f>` is refused with `formula_cell` (`Syntax=Failed`). This applies in the amount and currency columns and, by choice, everywhere else, because a cached value is not a checked reading.

## Step 4 review carry-forwards

The security and financial review found two blocking problems: unchecked workbook parts were passed, and cached formula values were used. Both were fixed and approved on re-review.

Recorded:
- **Possible widening.** `docProps/core.xml` and `docProps/app.xml` are written by Excel and are document metadata, not fields. Treating them as known would let ordinary Excel files pass. They can carry free text such as author or title, so the widening waits for the owner's AR-05 rule.
- **Unreferenced shared strings.** Shared strings that no cell refers to are not checked against any field. Count them as unchecked in a later step.

## Step 5 implementation

**Actors.**
- `modules/intake/extraction.go` adds `Actor{ID, Kind}` with kinds `human`, `assistant`, `system`, `connection` and `replay`.
- An original names its `Uploader`: a human, a connection (pushes) or the system (the synthetic sample producer).
- A derived artifact names its `Extractor`: a human, an assistant or the system. It has no uploader; an original has no extractor.
- Both actors are part of the registration fingerprint.

**Verification.** `Verify(workspace, id, Claim)` replaces the old string arguments. A `Claim` holds the staged digest, the verifier, the evidence (the comparison record id), one `Confirmation` per record and, for pushes, the connection's approvers.

**Independence.** The verifier must be a human who is neither the extractor nor the original's uploader. Otherwise the claim is refused with `ErrVerifier`, which wraps `ErrRejected`. This covers self-verification, assistants and system actors.
- For a pushed original, the uploader is the connection. The claim must state that connection's current binding approvers, and the verifier must be none of them and not the connection itself.
- For any other original, approvers must be absent.
- The server supplies the approvers when it wires `Verify` (step 9). No server caller exists yet.

**Coverage.**
- The confirmations must name every staged record exactly once. Each confirmation must carry the same locator, amount (compared by decimal value), currency and record digest as the staged record.
- Partial, extra, duplicated or differing evidence is refused with `ErrEvidence`, which also wraps `ErrRejected`.
- `StagedRecords` lists the staged records in key order for the comparison.

**Gating.** An unverified extraction cannot be sealed (`not_verified`). It is therefore never live. Its subject is blocked as `unreadable`, and publication is refused. After verification the extraction seals and publishes with its locators (tested).

**Extractor port.** `modules/sourcefile/extract.go` defines `Extractor`. The only implementation is `SyntheticExtractor` (`synthetic-fixture:v1`), which reads a synthetic JSON scan fixture.
- It can misread decimals by dropping the point, or currencies (USD↔EUR, anything else → XXX).
- A test runs the fixture through the extractor and verifies the result against the original's truth. A faithful extraction verifies; a misread one is refused and cannot seal (AUD-AR-03).

**Reproduction.** The scratch registry is now `NewReplayRegistry`. Only there can the `replay` kind act as uploader, extractor or verifier, restating the verification recorded in the bundle; the production registry refuses `replay`. The reproducer confirms every replayed record.

**Provisional (HB-186 undecided).** These are the design table's provisional defaults, not owner rules:
- what counts as verification: every amount, currency, digest and locator confirmed by a comparison record;
- who may verify: a human other than the uploader, the extractor and, for pushes, the connection's approvers.

**Carried.**
- `bytes_unavailable` does not exist before step 8; refusing to verify against such an original is added there.
- Extraction cannot run on admitted files yet, because PDF, HTML and SVG originals stay refused until the owner's AR-05 rule.

**Step 4 carry-forward.** A workbook whose shared strings are not all referenced by a checked cell is `fields_not_checked`.

**Tests.**
- `modules/intake/extraction_test.go`:
  - independence, including pushes outside the approvers;
  - every evidence defect;
  - the gating, the actor rules, the replay registry and `StagedRecords`.
- `modules/sourcefile/extract_test.go`:
  - misreads end to end;
  - the extractor fixture.
- The shared-strings test.
- 20 manual mutations, all killed.

### Step 5 review fixes and step 9 conditions

- **B1, approvers.** When the original's uploader is a connection, a missing or empty approver list is refused with `ErrVerifier` (tested).
- **Approvers in step 9.** The server derives the approvers itself and never accepts them from a request. They are:
  - the proposer and approver of the trust connection;
  - the proposer and approver of each of the connection's keys, from the trust journal;
  - the proposer and approver of the connector binding.
- **Binding people (open).** The binding's proposer and approver are not journaled today: the connector proposal book is in memory, and the `Bind` record carries no actor. Step 9 must either journal them, or refuse verification of pushed files after a restart, when they are unknown.
- **Rubber stamp (step 9 condition).** Verification must be blind:
  - the verifier's read hides the extracted amount and currency;
  - the verifier enters the values read from the original;
  - any mismatch with the extraction fails.

  If step 9 cannot provide this, AR-03 stays an open residual.
- **Replay registry.** A guard test pins `NewReplayRegistry` to its single call site in `modules/evidencelink/reproduce.go`.

## Step 6 implementation

**Port.** `modules/intake/link.go` defines the `Linker` port:

```go
type Linker interface {
	Link(at Subject, collection string) (Link, error)
}

type Link struct {
	Found     bool
	Matches   bool
	Effective bool
	Countable bool
	Stale     bool
}
```

- The registry takes one linker through `UseLinker`. A second linker is refused with `ErrConflict`.
- `apps/api/server/intakelink.go` adapts `modules/connectors` and installs the linker on the charge producer's registry right after the connectors are built.

**Registration.** A non-empty `Spec.Collection` is checked before the workspace lock is taken. A connection-uploaded (pushed) original must name a collection; otherwise `ErrInvalid` (review condition). The check refuses:

| Case | Refusal |
| --- | --- |
| No linker, or the linker fails | `ErrRejected` |
| The collection does not exist in the subject's workspace (another workspace looks the same) | `ErrNotFound` |
| The collection does not match the subject | `ErrRejected` |

- A collection matches when it is `completed`, of kind `provider_original`, and has the subject's provider and scope (`ScopeID`).
- The period must match too. The intake period `YYYY-MM` must equal a collection period that starts on the first of that month (UTC) and ends on the first of the next. This mapping is provisional.
- The artifact records a `LinkState` (collection, effective, countable, stale, time), exposed as `ArtifactView.Link`. Later changes to the collection do not rewrite it.
- A repeated registration of an already held artifact answers from the held state, even if the collection has since gone.

**Re-check.** `Status` and `Publish` re-check every live linked artifact of the subject and add blockers:
- `collection_not_effective`: missing, retired, no longer matching, or not the effective collection;
- `collection_not_countable`: effective but `Countable` is false, which covers synthetic collections and stale or withdrawn ones under the HYB-185 `CountStale` and `CountWithdrawn` settings.

Blockers carry the document and the collection. Counting is unchanged: nothing counts while `countable` is false, and the link only records and blocks. Unsealed artifacts are not checked.

**Locks.**
- Intake never calls the linker while holding a workspace lock. `checked` collects the live links and the subject's `epoch` under the lock, releases it, asks the linker, then re-locks.
- If the subject changed in the meantime (`touch` increments `epoch`), it retries. After 4 attempts it answers `ErrConflict`.
- Connectors call intake (`References`, during eviction) while holding their own lock. Intake never holds its lock while calling connectors, so the order is always connectors before intake.
- A link answer can change after it is read. The publication reflects the state at its check.

**Tests.**
- `modules/intake/link_test.go`: registration refusals, the recorded link, re-checks for retired, gone, mismatched, synthetic and stale collections, unsealed artifacts ignored, a linker that calls back into intake (the lock is not held) and a subject that never settles, and concurrent linked publications under `-race`.
- `apps/api/server/intakelink_test.go`, against the real connectors registry:
  - workspace, period, scope and provider mismatches;
  - a completed but not effective collection;
  - stale, then retired;
  - month boundaries;
  - the installed linker;
  - concurrent intake links beside connector eviction under `-race`.
- Manual mutations of both files were all killed after test additions.

## Step 6 review carry-forwards

The financial and tenant review approved step 6 with no blocking findings.

Residual: any later consumer that counts a linked manifest must re-check the link at that moment, for effective, countable and not stale. A publication reflects the link state only as of its own check.

Assumption: `linkMatches` checks neither the source account nor the mode. Today the countable gate covers both.

## Step 7 implementation

**Limits.** `intake.Limits` gains `AllowBehind` and `AllowSameBytes`. The picture turns them into blockers:
- `document_behind` names the document;
- `same_bytes` names the first document, with the second as `HeldBy`.

Both are computed with the cached picture, so `WouldRefuse` announces them as `blocked` through the same function `Publish` uses.

**Defaults.** The server settings `intake_block_behind` and `intake_block_same_bytes` (default 1, range 0–1) set them. Both defaults are provisional. The limits fields are `AllowBehind` and `AllowSameBytes`, so their zero value blocks.

**Conflicts.** Document and key conflicts, unreadable documents, sums outside the profile and collection blockers always block, whatever the settings. No option publishes without the conflicting rows: every manifest is complete for its subject or is not written.

**Blocking off.** The findings are still listed in `Behind` and `SameBytes`. `StatusView.BlockingOff` and `ManifestView.BlockingOff` name each policy that is off (`behind`, `same_bytes`), so status and every manifest written under it say so. `ManifestView.BlockingOff` is omitted from JSON when empty, so encodings under the default policy are unchanged.

**Behaviour change.**
- An abandoned or still-staging latest revision keeps its document behind until a later revision is sealed, so under the default the subject stays blocked until then.
- The candidate source path now meets `intake_blockers` where it previously met its own `behind_revision` or `duplicate_byte_signal` refusals. The server tests cover both policies.

**Tests.**
- `modules/intake/policy_test.go`:
  - a document behind and the same bytes under two documents, each with blocking on and off, including the manifest saying blocking was off;
  - a conflict that blocks with both policies off;
  - nothing off when both block.
- The step 1 property test now draws the policies and reused bytes at random. It checks that `WouldRefuse` agrees with `Publish`, that no policy blocks while off, and that `BlockingOff` is reported. All outcomes, both new blockers included, are reached.
- Server tests cover the settings and the source path under both policies.
- Manual mutations of the policy code were all killed.

### Step 7 hardening

- **Zero value.** The policy fields are `AllowBehind` and `AllowSameBytes`; their zero value blocks. The server inverts its settings, and test limits that relied on blocking being off now allow explicitly.
- **Reproduction.** Reproduction uses `Limits.Recorded(manifest.BlockingOff)`, the policy recorded on the reproduced manifest, never the current settings. Changing a setting after publication does not change reproduction (tested). A manifest with no `BlockingOff` was published with both policies blocking.
- **Residual for step 9.** An abandoned or mistyped high revision (for example 999) raises the document's highest revision for good. Under `intake_block_behind=1` it then blocks its subject permanently. Step 9 needs a two-person "withdraw revision" command that recomputes the highest revision from the remaining artifacts.

## Step 8 implementation

**Journal.** `modules/intake/journal.go` defines `Op`, `Recorder` and `Restore`, as in `connectors/journal.go`.
- Each change is recorded under its workspace lock before the call returns: registration (with the link state resolved at the time), new or contradicting chunks, verification (the full claim), seal, abandonment, retirement, publication (with content and attribution), eviction (the removed items) and re-attachment.
- Repeats and refusals change nothing and are not recorded.
- The first record is the settings, the full `intake.Limits` including the step 7 policies. A changed configuration appends a new settings record at start-up.
- `apps/api/server/intakejournal.go` keeps the journal under `<data>/intake/journal` through `modules/appendjournal`. It is bounded by the new setting `intake_journal_max_mib` (default 256, range 1–4096).
- Source refusal metadata is journaled as `refusal` records through a new `sourcefile.Checker` recorder and restored at start. A refusal that cannot be recorded fails the check with `ErrRecorded`.

**Replay.**
- Replay runs as the first start step, before any seed or command.
- Every record replays under the settings recorded before it, never the current ones. Replay uses the recorded link state instead of asking connectors, and the recorded time instead of the clock.
- A publication must reproduce its recorded content and attribution. An eviction must remove exactly its recorded items.
- After replay the current limits must fit what is stored (`Fits`). Otherwise start-up stops. The current settings then take effect.

**Fail closed.**
- Start-up stops with `ErrConfig` when:
  - the file is damaged (hash chain);
  - a record has an unknown kind, an unknown field or no time;
  - a record comes before any settings;
  - the settings are invalid;
  - a record does not replay;
  - a publication or eviction differs from its record.
- A failed replay or a failed append marks the registry failed, and every later call is refused.

**Unavailable originals.**
- After replay, each stored artifact is checked against the evidence store: a registered `source_original` with the same digest, size and readable bytes. Otherwise the artifact gets `bytes_unavailable` (`ArtifactView.Unavailable`). The mark is derived at each start and is not journaled.
- Because the evidence store is in memory, after a restart every artifact is unavailable until re-attached.
- A live artifact with unavailable bytes blocks its subject (`bytes_unavailable`).
- A manifest that names an artifact whose bytes, or whose original's bytes, are unavailable shows `OriginalsUnavailable`. That is the design's `originals_unavailable`, a read-time flag not encoded in evidence.
- Consumers:
  - `Status` reports `OriginalsUnavailable` and `BytesUnavailable`, and `WouldRefuse` answers `originals_unavailable` when the latest manifest is the base.
  - `Publish` refuses a new manifest on such a base with `ErrUnavailable`.
  - The candidate path refuses with `originals_unavailable`, both in its admission check and when reading the manifest.
  - The evidence linker records reason `originals_unavailable`.
  - The reproducer, through its new `Manifests` port, refuses with `originals_unavailable`.
  - `Verify` refuses an extraction whose original is unavailable with `ErrUnavailable`, the step 5 carry-forward.

**Re-attach.**
- `normalizedCharges.reattachSource(workspace, id, body, expect)` takes bytes only from the call. It finds the artifact only in the given workspace (another workspace answers not found) and runs the full step 3 checked pass.
- It requires equal digest and size (otherwise `ErrConflict`), keeps the bytes through `keepSource`, and records `Reattach`, which clears the mark.
- The candidate path re-attaches the same way when a restarted source assembly re-sends an unavailable artifact with equal bytes. This is how the sample seed restarts. Unequal bytes are refused before they are kept.
- Step 9 exposes this as the `source_reattach` command. The session supplies the workspace, and the step 3 expectations come from the artifact's mapping.

**Approvers for step 9.** The connector binding's proposer and approver belong to the connectors journal, not to intake: the `Bind` record and the in-memory proposal book. Journaling them is part of step 9's server-side derivation of approvers and is recorded there, not done here.

**Tests.**
- `modules/intake/journal_test.go`:
  - 30 random histories, each replay identical after one and after two restarts;
  - contradictions, extractions and empty sweeps replayed;
  - a settings change between restarts, replayed under the recorded settings with the new ones then in force;
  - a limit below what is stored;
  - 13 damage cases;
  - a busy registry;
  - a recorder failure;
  - unavailable originals refused by `Status`, `Publish` (blocker and base), `Manifest` and `Verify`, and cleared by re-attaching;
  - a wrong digest and a wrong workspace.
- `modules/evidencelink/unavailable_test.go`: linker and reproducer refusals, then recovery after re-attaching.
- `modules/sourcefile/record_test.go`: refusal recording and restore.
- `apps/api/server/intakejournal_test.go`:
  - two restarts of a sample server with identical intake state;
  - refusal metadata restored;
  - the candidate-path refusal;
  - re-attach in another workspace, with other bytes, failing checks, and success;
  - a damaged file and bad records stopping start-up.
- Manual mutations of the journal, mark and server wiring were all killed after test additions.

**Start order.**
- The intake journal is the first start step, so a second process on the same data directory now fails there, with `ErrStart` ("in use by another process"), before any seed runs. `TestHeldLockFailsStart` now expects a step counter of 0.
- A failed start releases the intake journal.
- Restarted source assemblies may reserve an artifact that is still marked unavailable.
- The `apps/api/server` test suite takes longer, about 910 s instead of 670 s, because every intake change is appended and synced to the journal.

## Step 8 review carry-forwards

The financial and data-integrity review approved step 8 with no blocking findings. Carried forward:
- **Replay determinism.** A replayed `Publish` may consult the live linker. That is harmless today, because no linked manifest is ever countable. Once linked publication becomes possible, replay must use the recorded link state, not the live one.
- **Step 9.** After a manual re-attach, re-sending the same packet still conflicts with the old artifact id. This is a usability fix, not a correctness one.

## Step 9 implementation

**Actions.** Four new installation actions, human only, granted per workspace: `import_sources`, `verify_extractions`, `publish_inputs` and `retire_sources` (`auth.IntakeRights`, `gate.IntakeRights`). Sample admins 1 and 2 get them as seeded grants.

**Commands** (`apps/api/server/intakecmds.go`, prefix `intake.`):

| Command | Permission |
| --- | --- |
| `source_upload` | `import_sources` |
| `source_reattach` | `import_sources` |
| `source_abandon` | `import_sources` |
| `extraction_verify` | `verify_extractions` |
| `source_publish` | `publish_inputs` |
| `source_retire_propose` | `retire_sources` |
| `source_retire_approve` | `retire_sources` |
| `source_revision_withdraw_propose` | `retire_sources` |
| `source_revision_withdraw_approve` | `retire_sources` |

- Actor and workspace always come from the session. An API client or a non-human answer is refused with `permission_denied`.
- An approval refuses its proposer (`self_approval_denied`) and a closed proposal (`approval_stale`). It rechecks that the proposer still holds `retire_sources` and closes the proposal otherwise, as HYB-185 step 8 does.
- `source_publish` refuses a publisher who uploaded any sealed artifact of the subject (`self_approval_denied`). A stale manifest number gives `approval_stale` (`manifest_changed`); a blocked subject gives `invalid_stage` (`blocked`).
- The proposal book is in memory, like the connector book, and is listed in the bulk-impact proposal stores.

**Upload** (`intakeupload.go`).
- `POST /api/v1/intake/uploads` and `POST /api/v1/intake/artifacts/{id}/reattach` need a session and CSRF token, and `import_sources` is checked before any byte is read.
- A body whose declared length is over `intake_max_file_mib` gets 413 before reading. The body is then streamed through the step 3 and step 4 checked pass.
- The checked file is handed to the command framework (holds, idempotency, revision) through a one-request token bound to the session's user and workspace.
- Expectations come from the named mapping revision. Its source columns are the allowlist; the request names the cost, currency and optional key columns.
- Records are keyed by the key column (event keys) or by revision and locator (locator keys). Totals are the stated totals (`SourceStated`).
- The artifact id is derived from subject, document, revision and digest, so a repeat upload is idempotent.
- A sum gap leaves the artifact staging and lists its gaps. A refused file answers `invalid_request` (`upload`), and its metadata is readable at `GET /api/v1/intake/refusals`.

**Re-attach.** Bytes come only from the request, the artifact only from the session's workspace, and the full checked pass runs. Different bytes are refused with `invalid_stage` (`digest_differs`).

**Reads** (`intakeread.go`), all session- and CSRF-bound and scoped to the session's workspace; another workspace's record answers 404:
- subject status, with `would_refuse`, blockers, `blocking_off` and the unavailable marks;
- one artifact;
- a manifest with a page of records and locators;
- the safe view, in which formula prefixes `= + - @`, tab and CR get `'` and bidi controls become visible `\uXXXX` escapes;
- the refusal metadata;
- the blind verification sheet;
- the original download.

The download uses the evidence `download` permission and sends exactly `application/octet-stream`, `attachment`, `nosniff`, `sandbox; default-src 'none'` and `no-store`. The read paths are marked `x-additive` under `x-reads`; the two upload routes are listed under a new `x-uploads` key.

**Blind verification.** The rubber-stamp condition is met, so AR-03 is closed at the API.
- The verification sheet shows keys and locators only.
- The artifact read hides an unverified extraction's sums and stated totals, and the safe view is refused until verification.
- The verifier enters `key=amount:currency` for every record. The server adds only the staged locator and digest, and any mismatch fails (`evidence_mismatch`).

**Approvers for pushed files.**
- The server derives them as the trust connection's and its keys' proposers and approvers (`trust.People`), plus the proposer and approver of every provider binding of that connection.
- Binding people are recorded in memory when a binding is approved. They are not journaled: after a restart they are unknown, and verification of a pushed file is refused (`prerequisite_failed`, `binding_people_unknown`). Never from the request.

**Withdraw revision.** Two people (`retire_sources`) can withdraw a document revision that has no staging or sealed artifact.
- `intake.WithdrawRevision` is journaled. It recomputes the highest revision from the remaining artifacts and refuses later registrations at that revision (`ErrWithdrawn`).
- A mistyped revision 999 no longer blocks its subject for good.

**Re-send after re-attach.** The candidate path accepts an existing artifact when it is still marked unavailable, or when it was restored from the journal and has equal bytes. An in-process registration of the same spec is still refused as unrelated.

**Fixes found on the way.** `sourcefile` took short text ending in a multi-byte character as unknown; it now checks for a valid UTF-8 prefix.

**Changed expectations.**
- `TestHoldTableIsExplicitAndComplete`: 263 rows; 11 routes, the two upload routes being `holdPerCommand`; `source_abandon` allowed, the other eight refused.
- `TestGrantChangesHaveFixedCallSites`: adds `grantIntake`.
- `TestIntegrationActorsAndEffectsAreConfined`: allows `publishSource` to call `Publish`.
- `TestPostRoutesAreClassified`: 11 POST routes. The two upload routes are step-up routes, because they run their commands through the same step-up check.
- `TestResultAuthorityReadSnapshotsAreUnchanged`: three snapshots changed. Removing only the seeded intake grants restores the old hashes, so the grants alone account for the change.
- `modules/auth`: 23 installation actions, and the intake rights are separate from service subjects.

**Deviations and residuals.**
- A command against another workspace's artifact resolves as not found, which the framework answers 403 `permission_denied`; reads answer 404.
- `keepSource` runs before `Register`, so an upload refused at registration (for example at a withdrawn revision) leaves its bytes in the evidence store.
- Uploads accept structured files only. PDF, HTML and SVG stay refused under the AR-05 residual, so `extraction_verify` today serves extractions registered by other paths.
- The proposal book and binding people are in memory.

## Step 9 review carry-forwards

The tenant, permission, contract and financial review approved step 9 with no blocking findings. Carried forward:
- **Upload step-up.** The step-up check runs after the file has been streamed and checked. This is not a bypass: nothing is kept and the buffer is wiped. Still, move the step-up before the stream.
- **Orphan evidence (residual).** Bytes are stored before `Register`. If registration is then refused, they are left as evidence that nothing references. Evict that unreferenced evidence, or reserve the registration before committing the bytes.
- **Equality oracle.** `evidence_mismatch` answers yes or no, so a verifier could probe a small extraction by guessing. Rate-limit or count failed verification attempts.
- **Goldens.** The three changed result-authority goldens were restored by removing only the seeded intake grants.

## Step 10 implementation

**Endpoint.** `POST /api/v1/sources/{workspace}/files` is served by the source listener next to `/push` (`apps/api/server/sourcefilepush.go`). It reuses the HYB-185 path:
- the TLS peer fingerprint;
- `verifierFor` (the sample stand-in is refused for files too);
- the trust `Admit` with the path workspace, under a new fixed endpoint id `sources.files` (validID-safe). Proposed source connections now list both `sources.push` and `sources.files`;
- the binding of that trust connection;
- `FitsData` for the scope and the calendar month of the period;
- the capability gate (`pushPermitted`);
- the trust `Verify`, which journals the push id before anything is stored.

**What is signed.**
- The signed body is a JSON metadata block in the `X-Source-Metadata` header (base64, at most 16 KiB, unknown fields refused). It holds the push id (the replay id), the file's SHA-256, the subject, the document and revision, the AR-03 metadata, the mapping and its columns, and the collection.
- The signature therefore covers the file digest. The file itself is the request body.

**Order.**
1. Certificate, verifier and metadata.
2. The size cap on the declared length (413).
3. Admission.
4. `collection_required`.
5. The binding: `provider_mismatch`, `outside_relationship` or `tenant_mismatch`.
6. The capability.
7. The mapping expectations.
8. The trust verification, which journals the push id.
9. The full step 3 and step 4 checked pass, streamed (`file_refused`).
10. The digest must equal the signed digest (`file_digest_mismatch`).
11. Registration, with the uploader being the trust connection (kind `connection`) and the named collection checked by the step 6 linker (`file_not_stored` when refused).
12. Then the bytes.

Refusals up to step 7 do not consume the push id. From step 8 on the id is consumed, and a refused file stores nothing.

**Carry-forwards from step 9.**
- **Reserve, then commit.** Uploads and file pushes now register first and keep the bytes after. A refused registration therefore leaves no evidence. If keeping the bytes fails after registration, the artifact is marked `bytes_unavailable`. The candidate source path keeps its order (keep, then register), because its registrations only repeat what its own packet stated. Its residual remains.
- **Step-up before the stream.** The upload routes now run the step-up check before reading the body. A refused step-up reads nothing (tested: no refusal metadata is written).
- **Equality oracle.** After 5 failed verifications of one extraction (`evidence_mismatch`, either an amount or currency mismatch or a wrong record set), further attempts are refused with `prerequisite_failed` (`verification_attempts_exceeded`). The count is in memory and resets on restart (residual).

**Verification of pushed files.** The approvers are derived as in step 9: the trust connection, its keys and the provider bindings' people. While binding people are only in memory, verification after a restart is refused (`binding_people_unknown`).

**Other change.** The intake linker resolves the connectors registry at call time instead of capturing it at start.

**Tests** (`sourcefilepush_test.go`):
- a signed file pushed into intake with the connection as uploader, then refused as a replay;
- another workspace;
- no collection, outside the binding period, and another provider;
- a refused file, a digest mismatch and an unknown collection, each storing nothing in intake or evidence;
- a file over the cap that keeps its push id usable;
- metadata changed after signing;
- no client certificate;
- the capability gate;
- a replay after a restart;
- the connection, its trust people and its binding people all refused as verifiers, and an independent verifier accepted.

`intakecmds_test.go` adds step-up before the stream and the verification attempt limit. Mutations of the new checks were all killed.

## Step 10 review carry-forwards

The security and tenant review approved step 10 with no blocking findings. Carried forward:
- **Explicit endpoints.** New source connections hold both `sources.push` and `sources.files`. Make the endpoints an explicit proposal field that is shown to the approver.
- **Staging recovery.** When `Stage` fails after the bytes are kept, the artifact stays in staging forever, because a retry takes the idempotent return. A retry must resume staging, or such artifacts must be abandoned.
- **Candidate path.** It still keeps bytes before registering, so the retention residual there remains open.

## Step 11 implementation

**Fold.** `Registry.FoldEvents(subject, []EventRow)` (`modules/intake/events.go`) is a pure function. It reads no registry state, writes none and journals nothing.
- An `EventRow` carries the RT-01 correction fields `source_event_id`, `supersedes_id` and `correction_reason` (the reason is required exactly when `supersedes_id` is set), plus the measurement kind, amount, currency and row digest.
- The fold returns one event-key document version, an `EventVersion`. It holds one intake `Record` per correction chain:
  - the key is the chain's root `source_event_id` (provisional default, section 3);
  - the amount, currency and digest are those of the current member, the end of the chain;
  - the locator is `event:<current id>`.

  The version also lists each chain's root, current member and length, and carries a digest over its records in key order.
- The records can be registered and staged as an event-key artifact (tested). Nothing does so today.

**Refusals.** All are `FoldRefusal`, which wraps `ErrRejected`:
- `conflicting_duplicate`: one id with different content. An identical duplicate is ignored.
- `unknown_predecessor`.
- `fork`: two corrections of one event.
- `cycle`: no root, including an event that supersedes itself.
- `mixed_kinds`.

Malformed rows and more than 100000 rows give `ErrInvalid`. Rows are deduplicated and sorted by id before any check, so the result and the refusal (reason and event) do not depend on arrival order.

**Blocked.** No server caller and no wiring into counting, publication or `sourceenvelope.Apply`. That waits for HYB-460 and the RT-01 rules: durable envelopes, too-high revisions, abandoned rows, counting only through the effective collection, and per-kind consumption. A second consumption path would bypass `Apply`.

**Tests** (`events_test.go`):
- chains folded to their current member, out of order and with duplicates;
- every refusal under shuffles, with its reason and event;
- every malformed field;
- the row bound;
- a property test with seed 1101: 200 rounds of random chains, duplicates and forks, each shuffled 5 times, giving identical versions or refusals.

Mutations were all killed after two test additions.

## Step 11 review carry-forwards

The financial review approved step 11 with no blocking findings.

Conditions for HYB-460:
- **Wiring.** Feed the fold only envelopes that the `sourceenvelope` store has accepted, or make the fold re-check revision order and identity itself. Called directly, the fold accepts a late, older correction as current.
- **Currency inside a chain.** A currency change between members of one chain is accepted at face value for now, pending the RT-01 unit and currency rules. Refuse such changes until those rules are decided.

## Step 12 implementation

**Where.** Under a Go service session, S03 renders the new intake panel (`apps/console/src/modules/sources/pages/imports-service/`), wired in `app/screen-groups/work.tsx` like O01–O03. The Python-backed receipt reader (`/api/focus-receipts`) and `LiveImports` (`?service=local`) are unchanged; the panel links to the receipt reader with `source=receipts`, and the header names the panel "Source file intake service". S05's "documents" tab, which repeated the bundle list, now shows `pages/evidence/SourceOriginals.tsx` inside the HYB-191 view.

**S03 tabs.**
- *Imports*: provider, scope and period form (or all subjects); upload; received files (shared list pattern, newest first) with checks, reasons, rows and times in UTC; a file detail with digest, AR-03 metadata, the collection link, the uploader, download, re-attach, abandon and the retire proposal; waiting approvals with Approve.
- *Quarantine*: conflicts and blockers of the subject; refused-file metadata with every reason and its code.
- *Completeness*: `would_refuse`, latest manifest, staging, documents behind, same bytes, the policies switched off, `originals_unavailable`; Publish; the latest manifest's records (shown with safe-view escaping); revision withdraw proposal.
- *Extraction*: extractions with the blind sheet (keys and locators only; amount and currency entered per record; comparison record ID; the 5-attempt limit and the refusals seen in this session).

**Upload.** The file is the request body (`AdminClient.upload`, streamed by the browser) with the subject, AR-03 metadata and mapping in the query; the step-up dialog runs through the existing client hook. A refused file is matched in `/intake/refusals` by the SHA-256 the browser computes, so its reasons (for example `fields_not_checked`, `unexpected_field`, `markup_script`) are shown truthfully. When `/intake/refusals` reports `scanning: false`, the panel states that every upload is refused.

**Commands.** Shared `CommandPanel` gained optional `expected`, `fixed`, `proposal` and `describe` props (preservation behaviour unchanged). Publish, retire propose/approve, withdraw propose/approve and abandon use it; the expected revision comes from `/intake/proposals`.

**Additive Go reads (public contract, need independent tenant and contract review).**
- `GET /intake/artifacts` (optional provider, scope and period together; `after`, `limit` ≤ 100): the session workspace's artifacts without sums or values, with `revision`.
- `GET /intake/proposals`: the workspace's retire and withdraw proposals.
- `revision` on the subject read; `scanning` and `max_bytes` on the refusals read; `verification` (verifier, evidence, confirmed, time) on a verified artifact.
- Sample seed only: a synthetic scanned original (`sample-scanned-invoice`, bytes kept) and its unverified extraction (`sample-scanned-extraction`, period 2025-12, uploader admin 3), folded into the `charge-candidates` step so the seed step count stays 25.

**Refusal texts.** The command framework sends only the refusal code and declared field names, not detail reasons such as `blocked` or `evidence_mismatch`. The screen therefore names the causes each code allows per command (for example, verify `invalid_stage`: a mismatch, differing records, or an original not held) and counts such refusals as "refused here in this session".

**Verified.** `go test ./apps/api/... ./modules/intake/...` passed except `TestSourceRules` (a float in the new test), fixed and rerun with the intake, step-up, route and source-rule tests; console `tsc --noEmit`; `npm test` 1699 tests, 0 failed; `views-qa` S03 and S05 290 passed, 0 failed; a scripted flow against the sample API (17 passed): upload sealed; refused CSV and HTML with their reasons; uploader's publish refused; second person publishes manifest 1; retire propose, self-approval refused, second approves; withdraw propose and approve; blind sheet without values, a misread refused and counted, a correct entry verified; S05 extraction by locator with its verifier and safe view; original download; no edge strip of 3 px or more.

**Not verified.** Operational mode could not be rendered: with `--intake-scanner none` the sample seed itself refuses its candidate source (`scan_not_run`), so the no-scanner statement is covered only by its read field and copy. Owner screen acceptance, ui-designer rendered review and TW review are pending; copy is AI draft (glossary, S03 and S05 section).

### Step 12 ui-designer review fixes

The ui-designer rendered review returned four must findings, all fixed:
- refusals show in the standard feedback box (neutral border) with a bold "Refused" heading and the reasons inside; shared `CommandPanel` gained an optional `refusalTitle`;
- after the uploader's publish is refused, the send button is hidden (`final`), Back to edit and Cancel stay, and the status line adds "Another person must publish.";
- approval confirmations name the action ("Approve file retirement", "Approve revision withdrawal"), show the proposer and the signed-in approver side by side and state "The proposer cannot approve.";
- identifiers stay whole in left-to-right isolates and break only at the " · " separators; digests alone may break.

The sidebar drop on tall pages is shell CSS and stays with HYB-458. The should and could findings and the open terminology questions (glossary, S03 and S05 section) go to a follow-up issue.
