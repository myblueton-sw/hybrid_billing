---
type: Design
title: HYB-481 step 5e, FOCUS sealing and preservation
description: Designs how the approval seal and the sealed charge bundle take a FOCUS candidate's source from the published intake manifest and the preserved uploaded original, keeping synthetic seals byte-identical and declaring FOCUS reproduction as not linked.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, HYB-189, preservation, seal, focus]
sources:
  - resource: step5a-design.md
  - resource: ../HYB-189/review.md
---

# 1. Facts

Read on 2026-12-06 on `feat/HYB-481-step5e` from main `81012aea`.

- **The step 8 walk-through.** A FOCUS candidate is captured and `financial_charge.request` succeeds. `financial_charge.approve` answers `evidence_stale`, and the preview of the still-pending request answers `prerequisite_failed charge_not_current`.
- **Sealing reads only source packets.** `prepareSeal` (`preservationseal.go:94`) calls `sources` (`preservationseal.go:54-93`). `sources` reads `p.charges.sources`, which only the synthetic source-packet assembly fills, and returns `errCandidateInvalid` for any other run. `sealFailure` (`preservationseal.go:239-251`) maps that to `evidence_stale`.
- **`sources` is the only source-packet assumption in seal, preservation and preview.** A search for `sourcePacket`, `charges.sources` and `prepareSource` in `preservation*.go` and `financial*.go` finds only `preservationseal.go:55-63`.
- **The rest of the seal is source-neutral.**
  - `keepManifestItem` (`preservation.go:194`) preserves the published intake manifest of any subject.
  - The wrappers, profile, mapping, engine and result items are built from the candidate and its mapping revision (`preservationseal.go:114-138`).
  - `linker.Verify` (`modules/evidencelink/verify.go:102-144`) checks the bundle's links against intake and normalize. Its outcome only decides whether the bundle carries a `Linked` proof (`preservationseal.go:178-184`); reasons do not refuse the seal.
- **Uploaded originals are already preserved.** An upload commits its bytes through `keepFile` (`candidatesourcecheck.go:43-48`) to `keepSource` (`preservation.go:160-166`), which registers a `source_original` artifact under the intake artifact's ID, at version `r<revision>`, with the uploaded bytes' digest.
- **Reproduction is synthetic-only.**
  - The reproducer is built with the synthetic target (`preservation.go:115`, `Target: parts.charges.target`).
  - It decodes originals through `decodeSource` (`preservation.go:310-366`), which reads the packet's JSON raw rows. An uploaded FOCUS CSV is not in that form.
  - A bundle without a `Linked` proof is inspected as `held`, and `Reproduce` answers `not_reproducible` with reason `not_linked` (`modules/evidencelink/reproduce.go:183-190`).
- **The preview** (`financialpreview.go:167-194`) needs the charge to be current. After a seal it reads the approved request, so it works once the seal works.
- **HYB-189 C1** (`preservation.go:329`): `decodeSource` already parses manifest amounts under the artifact's profile through `artifactProfile`.

# 2. Decision

## Seal sources by source version

`prepareSeal` calls **`runSources(workspace, id, run)`** (`preservationfocus.go`) instead of `sources`.

- **Synthetic source versions:** `runSources` returns `sources` unchanged.
- **`focus-1.2-export`:** `focusSources` builds the source items from the run's published manifest:
  1. The run view must be the run named by the candidate.
  2. `focusSource` (step 5a) rechecks the source. The run must be in the session workspace, on the `focus-exact` profile and on its manifest. The intake status must still name that manifest, published as-is, with its originals, the run's record count and only `focus-exact` artifacts.
  3. For each distinct artifact in the manifest records, in record order:
     - the evidence registry must hold a registered `source_original` under that ID at version `r<revision>`, like the other upload-original readers (`normalizecmds.go:271`, `intakeread.go:291`, `intakejournal.go:127`);
     - its stored bytes must hash to the intake artifact's byte digest;
     - a missing, deleted or different registry artifact fails with `errSealDigest`, so `evidence_stale`.
  4. Each artifact becomes a `source_original` bundle item. The items count as ordered only when the artifact IDs are already sorted; nothing is reordered.
- **Nothing is written for a FOCUS source.** The originals were preserved at upload. The seal only links them, so it never re-encodes an uploaded file.

## Reproduction: not linked, declared

- A FOCUS bundle is sealed **without** a `Linked` proof, even when `Verify` finds every link (`preservationseal.go:182`). The reproducer cannot yet replay a FOCUS original, because its target is the synthetic target and its decoder reads packet rows.
- The exclusion is explicit rather than left to `Verify`. `Verify` compares only the profile's ID and revision with the run's (`modules/evidencelink/verify.go:339-357`). A policy whose rating profile is named `focus-exact` revision 1, with at most 80 intermediate digits, therefore links, and the end-to-end test uses such a policy. Without the exclusion that bundle would carry a proof that it cannot honour.
- `preservation.reproduce` of a FOCUS bundle therefore answers `not_reproducible` with reason `not_linked`, the existing declared reason. A `Linked` proof is never claimed for a bundle that cannot be reproduced.
- **Residual:** FOCUS reproduction needs a reproducer configured with the FOCUS target and a CSV decoder under `focus-exact`. That is a change in `modules/evidencelink` and is out of this step.

## Amounts, tenant and permissions

- No amount is parsed, summed or rounded by the seal. The manifest records keep the artifact's canonical amounts, and the result item is the candidate envelope as captured.
- The workspace comes from the approving command's context; `focusSource` and the registry reads are scoped to it.
- No command, permission or field is added.

# 3. Synthetic bytes and pins

- For every non-FOCUS run, `runSources` calls the unchanged `sources`, and the `Linked` condition is unchanged, because the added term is true for every non-FOCUS run. The only edits in `preservationseal.go` are the call at `:105` and the added term at `:182`. Synthetic bundle items, artifacts, digests and proofs are byte-identical.
- No encoded type changes. No pin changes.

# 4. Tests

- **End to end** (`preservationfocus_test.go`):
  - the step 5a flow (upload, counted run, input review, binding, link, capture), then a request by one person and approval by another;
  - the policy's rating profile is named `focus-exact`, so `Verify` reports the bundle as linkable;
  - the sealed bundle holds the uploaded FOCUS original (`focus-exact`, digest equal to the intake bytes, version `r1`), the input manifests and one result, carries no `Linked` proof and is inspected as `held`;
  - the preview answers 200 with `preview_not_issued`, net `0.2` USD;
  - `preservation.reproduce` answers `not_reproducible` with reason `not_linked`.
- **Refusals** of `runSources` for a FOCUS run: another run's view, another workspace, another profile, a FOCUS run read as a source packet, and a deleted original (`errSealDigest`, so `evidence_stale`).
- **Kept original:** against a substitute registry, the same original passes, while another kind, another version, other bytes and a missing original each fail with `errSealDigest`.
- **Four eyes and republication:** the requester's approval is refused with `permission_denied`; after the manifest is republished, the approval fails with `evidence_stale` and no bundle is sealed.

# 5. Implementation record

- `apps/api/server/preservationfocus.go:11-16` `runSources` dispatches on the run's source version.
- `apps/api/server/preservationfocus.go:18-60` `focusSources`: run identity `:19`, `focusSource` recheck `:22`, distinct artifacts `:27-33`, missing original `:41`, registry state, kind and version `:47`, digest `:54`, item `:57`, order `:59`.
- `apps/api/server/preservationseal.go:105` calls `runSources`; `:182` excludes FOCUS runs from `Linked`.
- `apps/api/server/preservationfocus_test.go:22` `focusRequested`, `:47` end to end, `:89` refusals, `:135` kept original, `:188` four eyes and republication.
- **Review correction:** the registry `Kind` check, removed from the first draft as equivalent, is restored with a version check after review (R1), and is now covered by a substitute-registry test.
- **Removed from the first draft of this step:** a sort of the artifact IDs, because sorting would claim an order the manifest does not have. No existing code, test or guard is removed or weakened.

# 6. Verification

- `gofmt`, `go build ./...`, `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet ./apps/api/...`.
- Targeted run `Seal|Preserv|Reproduce|Financial|Charge|Preview|Focus|Capture|Hold|OpenAPI` with the guard set; the only expected failure is HYB-477 below.
- **Mutants, first pass** (10, against the first two tests): killed 9 — source-version dispatch inverted, run identity ignored, registry state ignored, `Linked` exclusion removed, sort claim forced false, deduplication removed, `focusSource` error ignored, role changed to `source_extraction`, candidate run renamed. The digest comparison survived because no reachable state could hold other bytes under an upload ID.
- **Mutants, review corrections** (6): kind check removed, version check removed, version compared to empty, not-found mapping moved to another error, registry state ignored, and the digest comparison made always false. The substitute-registry test kills all six; its `other bytes` case kills the earlier surviving digest mutant.

# 7. Size and review

- **Size:** about 300 changed lines including tests and this document.
- **Review:** financial and tenant (the sealed evidence of an approved charge). No public contract change.
- **Residuals:**
  - FOCUS reproduction (above); a declared `focus_unsupported` reproduction reason or a FOCUS reproducer is the follow-up (review R5);
  - the workspace refusal test passes another workspace string with the sample run's view, rather than a run owned by another workspace (review R4);
  - `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477) fails on main because the engine item's digest changed. It does not share this cause: it is a synthetic bundle, and its source items match.
