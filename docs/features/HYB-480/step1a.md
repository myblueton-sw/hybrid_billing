---
type: ImplementationPlan
title: HYB-480 step 1a, column admission and the evaluation marker
description: Records step 1a of HYB-480. Normalize mapping revisions gain a closed ignored_columns list that the intake checker admits while still refusing any other column, and intake artifacts, manifests and normalize runs carry an evaluation marker (unscanned) with refusal sites 1 to 5 of design 5.8 tested. It also records root's 2026-12-07 decisions on Q1, Q2 and Q7.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, focus, intake, normalize, contract]
sources:
  - resource: design.md
  - resource: redesign.md
  - resource: references.md
  - resource: ../../../packages/contracts/focus/NOTICE.md
  - resource: https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/7296e3146fb931ee32b6496fa6e4200e7f4384f7/specification/columns
  - resource: https://docs.aws.amazon.com/cur/latest/userguide/table-dictionary-focus-1-2-aws.html
---

# HYB-480 step 1a: column admission and the evaluation marker

Branch `feat/HYB-480-1a-columns`, from `origin/main` at `24bec40b`. This is the split that design.md step 1 names as "step 1a": the carrier and column admission land before the AWS reader. No reader, CLI, real provider or screen is part of it.

## 1. Decisions (root, 2026-12-07)

Root made these under the owner's standing delegation to decide pending build-out items. Each is conservative and can be changed.

- **Q2 (unscanned files).** Option (b) of design 7.2. Without a scanner a file may be admitted only when the installation setting `intake_admit_unscanned` is 1. The admitted artifact carries the evaluation marker `unscanned`, which keeps it out of issuance at the refusal sites of design 5.8. The setting defaults to 0, and 1 is refused at start with a sample seed.
- **Q7 (stated totals).** Two rules, one per entry route:
  - An operator upload keeps today's rule: the operator states a per-currency total, and registration fails if the file sums differ.
  - A connection-registered file (step 1d, later) uses option (b): the CSP manifest row count is the source-stated fact, the amounts are computed, and the CSP invoice is compared in reconciliation. Such files carry the evaluation marker.

  Step 1a changes neither rule; it only records the decision for step 1d.
- **Q1 (real providers).** Real provider admission, such as `aws`, is not done now; the demo uses sample providers. Design 5.8 does not need `provider_limited` to hold the `unscanned` rule, so the 1a vocabulary has only `unscanned`. `provider_limited` (Q1) and `open_period` (Q6) are added by the steps that set them. An unknown marker value is refused, so adding a value later is additive.
- **D03.** No change. `focus-exact` keeps 18 fractional digits, and final rounding stays open.

## 2. Ignored columns (C3)

- **Field.** `normalize.Registry.DeclareMappingIgnoring` stores a sorted, deduplicated list of at most 256 valid IDs on a mapping revision. A column that the revision maps is refused (`ErrRejected`). The revision print gains the list only when it is non-empty, so existing revisions keep their print and number. The journal key is `ignored_columns` (`omitempty`). `RevisionView.Ignored` exposes the list.
- **Command.** `normalization.mapping_declare` gains the optional text field `ignored_columns`: a comma-separated list, strictly ascending. The server accepts only names in the closed catalog of the source version; anything else is `invalid_request` on `ignored_columns`.
- **Closed catalog.**
  - `focus-1.2-export`: the 57 FOCUS 1.2 column IDs in `packages/contracts/focus/columns.go` (the catalog is built in `apps/api/server/normalizefocus.go`), read from the pinned specification commit `7296e314` (`specification/columns`), less the 28 subset sources, plus the `FOCUS_1_2_AWS` columns `x_Discounts`, `x_Operation` and `x_ServiceCode`. That makes 32 names. The AWS columns come from the AWS table dictionary (design 2.1 A2; `references.md`).
  - `synthetic-cloud`: empty.
- **Amount-bearing columns in the catalog.** Five catalog columns carry amounts: `PricingCurrencyEffectiveCost`, `PricingCurrencyContractedUnitPrice`, `PricingCurrencyListUnitPrice` and `x_Discounts`, plus `PricingCurrency`, which names their currency. Ignoring them is acceptable for these reasons:
  - The subset charges from `BilledCost` in `BillingCurrency`, which is the authoritative billed amount; `EffectiveCost`, `ListCost` and `ContractedCost` are mapped as well.
  - The pricing-currency columns restate prices in another currency, and `x_Discounts` itemises discounts already reflected in the mapped costs. A FOCUS 1.2 assumption, not verified against a real AWS file.
  - The stored original keeps every byte, so these values stay available for later mapping or reconciliation.
- **Checker.** `sourcefile.Expect.Ignore` names admitted columns whose cells are dropped from the parsed rows. A column neither mapped nor ignored is still `unexpected_field`. The checker digests and keeps the whole byte stream, so the stored original's digest equals the file's.
- **Server.** Upload, reattach and push (`mappingExpect`) and the normalization re-read (`runNormalization`) build `Allow` and `Ignore` from the same revision.
- **Unchanged.** `packages/contracts/focus/1.2.json` and its pinned digest `Digest12` (`embed.go:10`) are not changed.

## 3. Evaluation marker (B2)

| Stage | Carrier | Rule |
| --- | --- | --- |
| Setting | `intake_admit_unscanned` (0–1, default 0; flag `--intake-admit-unscanned`) | 1 with `--seed sample` stops the start (`intake_admit_unscanned`). |
| Checker | `Expect.AdmitUnscanned`, `Result.Unscanned`, `Result.Admitted()` | Lifts only `scan_not_run` when no scanner is configured; a failing scanner, an infection and every other reason still refuse. |
| Artifact | `intake.Spec.Evaluation` (`omitempty`), value `unscanned` | Set by `storeChecked` from the check result only. It must be sorted, known and consistent (`unscanned` needs `Scan=not_run`), and is refused on VM windows. It is part of the fingerprint only when present. |
| Registry | `intake.Limits.AdmitUnscanned` (`omitempty`) | `Register` drops the `scan_not_run` fault only with the marker and the limit. Replay uses the recorded limits. |
| Manifest | `ManifestView.Evaluation` (`omitempty`) | The union over the artifacts that contribute records, and their originals. Publish cannot clear it. |
| Normalize run | `normalize.Input.Evaluation` (`omitempty`), from `ManifestState.Evaluation` | `Open` replaces any caller value with the manifest's; replay uses the recorded inputs. |
| Reads | `evaluation` on `/intake/artifacts/{id}`, `/intake/manifests/{number}` and `/normalization/runs/{id}` | Always an array; additive. |

The normalization re-read admits an unscanned original only when that artifact carries `unscanned` (the recorded fact), not from the current setting.

### Refusal sites (design 5.8, sites 1–5)

| # | Site | Behaviour in 1a | Test |
| --- | --- | --- | --- |
| 1 | `sourcefile.Checker.Check` | Without `AdmitUnscanned` an unscanned file is refused `scan_not_run`. | `modules/sourcefile/admission_test.go` `TestAnUnscannedFileIsAdmittedOnlyWhenTheExpectationSaysSo` |
| 2 | `intake.Registry.Register` | `Scan=not_run` without the marker, or with it while the limit is off, is `rejected` with `scan_not_run`. | `modules/intake/evaluation_test.go` `TestAnUnscannedOriginalRegistersOnlyWithTheMarkAndTheLimit`; server `TestRegistrationMarksUnscannedFilesAndSampleLabelsFitTheSeed` |
| 3 | `storeChecked` | Sets `unscanned` from the result. A client `evaluation` query field is `invalid_request`; the push metadata has no such field. | `apps/api/server/intakecolumns_test.go` `TestAClientCannotStateTheEvaluation`, `TestRegistrationMarksUnscannedFilesAndSampleLabelsFitTheSeed` |
| 4 | Sample guard in `storeChecked` | Under a sample seed the provider must start `sample-` or `synthetic-`. Otherwise neither provider nor scope may. | `TestRegistrationMarksUnscannedFilesAndSampleLabelsFitTheSeed` |
| 5 | `normalize.Registry.Open` | A run cannot drop or forge the manifest's marker. | `modules/normalize/ignored_test.go` `TestARunCarriesTheManifestEvaluationAndIgnoresTheCallers`, `TestARunReplaysTheRecordedEvaluation`; `modules/normalizeinputs/evaluation_test.go` |

Site 6 (issuance draft, approval request, final preview) is step 6. Until then issuance stays sample-only (`financialchargecommands.go:31`), and a sample seed cannot admit unscanned files. So no unscanned row can reach issuance.

**Gate G-E1 (design 5.8).** This is a tracked precondition, not only a residual. Issuance must not be enabled on any non-sample seed until site 6 refuses evaluation-marked runs, with negative tests. The change that lifts the sample-only refusal must land site 6 in the same change and cite G-E1 in its review record.

## 4. Tenant binding

- The marker lives on the workspace's own artifact, manifest and run, and is read through the existing session-bound reads.
- The ignored list lives on an installation-wide mapping revision, like its entries; adoption stays per workspace.
- No new identifier comes from the client. Cross-workspace reads of a marked artifact stay `not_found` (module and server tests).

## 5. Deviations and consequences

- **Ignored cells.** They are dropped from the parsed rows rather than passed to normalize as unused names, so a run over a widened file equals the run over the subset file. Each row's digest covers only mapped cells.
- **Adoption read.** `/normalization/adoptions` used the synthetic target for every source version, so it never showed a FOCUS adoption. It now uses the source version's target and lists `ignored_columns` for the adopted and pending revisions.
- **Non-sample uploads.** With site 4 and Q1, a non-sample installation still cannot upload today: mappings exist only for `sample-provider-*`, and sample labels are refused there. The server-level unscanned path is proven by tests calling `storeChecked`. It becomes reachable through the API when step 1 admits a real provider.
- **OpenAPI.** The command document gains the optional `ignored_columns` field from the command definition. The read descriptions name the new fields.

## 6. Residuals

- Independent change review (data accuracy, public contract, tenant) of this branch is still required. The design review rounds of design.md section 9 cover 5.7 and 5.8; the vocabulary narrowing and the deviations in section 5 are new and need that review.
- `provider_limited`, `open_period` and the closing of `open_period` are left to steps 1 and 2.
- **Gate G-E1:** see section 3. Non-sample issuance stays blocked until site 6 lands.
- **Step 1d (Q7).** `InvoiceId` must be mapped, not ignored, before connection-registered files rely on invoice reconciliation, because Q7 compares the computed amounts with the CSP invoice by that ID. Its presence in the 1a catalog only serves operator uploads; step 1d must move it from ignorable to mapped. The amount-bearing ignored columns above stay unverified until a real file is checked.
- Admitting ignored columns verifies nothing about their values (design 8).
- The `x_` lists of Azure and other CSPs are not in the catalog; each needs its own step and source.

## 7. Verification

Machine `macbook_pro`, branch `feat/HYB-480-1a-columns`, run on 2026-12-07:

- `gofmt -l apps modules packages`: empty.
- `go vet ./apps/... ./modules/sourcefile ./modules/intake ./modules/normalize ./modules/normalizeinputs ./packages/contracts/focus`: PASS.
- `go test -count=1 ./modules/sourcefile/... ./modules/intake/... ./modules/normalize/... ./modules/normalizeinputs/... ./modules/evidencelink/... ./packages/contracts/focus/...`: PASS.
- `go test -count=1 -timeout 25m ./apps/api/server -run 'Intake|Normaliz|Mapping|Focus|Upload|Evaluation|Hold|SourceRules|OpenAPI|Boundary|TestOneServerClock|TestTestWorldsCloseTheirFiles|Ignor|Unscanned|Registration|Client'`: PASS (174 s). The first run failed `TestSourceRules` because `intakecolumns.go` imported the FOCUS contract package, which the guard allows only in `normalizefocus.go`; the catalog moved there and the guard is unchanged. The known flake `TestAFocusChargeKeepsFourEyesAndRefusesARepublishedManifest` (HYB-486) was not seen.
- `python3 -m unittest discover -s tests/docs_format`: only the known HYB-341 failure.
- The pinned digest test `TestTheEmbeddedContractIsTheFileOnDiskWithItsPinnedDigest`: PASS, unchanged.
- No full server suite was run. The console does not read the changed responses, so no console check was run.
