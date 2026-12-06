---
type: Design
title: HYB-481 step 5d, target field read for the charge binding picker
description: Designs a read-only GET that returns a normalization target's field names, kinds and the charge binding roles each field can fill, derived from the same role check that capture uses, so the B04 Billing setup field picker can never offer a field that capture refuses.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, console, charge-binding, normalize, focus, openapi]
sources:
  - resource: step5a-design.md
  - resource: step5b-design.md
---

# 1. Facts

Read on 2026-12-06 on `feat/HYB-481-step5d` from main `78f2d004`; rebased onto `99c3d763` with the review corrections.

- **No read exposes target fields.** Step 5b-2 left the B04 binding as JSON text because no read returns a target's field names and kinds (`step5b-design.md`, section 7, "Target field read for the FOCUS binding").
- **Two targets exist.** The synthetic target `synthetic-charge-target` is built in `newChargeProducer` (`candidateseed.go:31-35`). The FOCUS target `focus-1.2-subset` comes from `normalize.ContractMapping` over the embedded FOCUS 1.2 contract (`normalizefocus.go:27`, ID formed at `modules/normalize/focus.go:79`).
- **The source version selects the target.** `targetFor` (`normalizefocus.go:44-49`) returns the FOCUS target for `focus-1.2-export` and the synthetic target for every other source version. Mapping declaration accepts `synthetic-cloud` and `focus-1.2-export` (`normalizecmds.go:512`); the seed and the binding example use `synthetic-source-v1` (`normalizemappings.go:13`).
- **Capture checks the binding fields in one place.** Before this step, `fields(b)` (`approvalnormalized.go:225-251` on main) read `p.targetFor(b.SourceVersion)` and required:
  - exactly one `Cost` field whose cost kind equals the policy cost basis;
  - a `Text` class field and a `Currency` field at the target's `CostCurrency`;
  - `Text` for SKU, service, group, usage and outcome when named;
  - `Quantity` for the quantity when named.
- **Binding field keys** are `class`, `quantity`, `sku`, `service` and `group` (`billingFieldNames`, `candidatecapture.go:218`); `usage` and `outcome` are top-level members of the binding request (`chargebindingcommands.go:33-34`).
- **Binding inspect permission.** `charge_binding.inspect` and the `GET /charge-bindings` reads require `view_cost` on the pricing evidence field of the pricing resource kind (`chargebindingcommands.go:333-334`, `pricingreads.go`), with session and CSRF.
- **Read conventions** (`pricingreads.go`): session (401 `unauthenticated`), CSRF (403 `csrf_refused`), the gate decision (403 `permission_denied`, 503 `authority_unavailable`), refused query parameters (422 `invalid_request`), a missing record as 404 `unsupported_command`, and an `x-reads` entry with pinned `x-codes` per status.

# 2. Decision

## Shape

`GET /api/v1/normalization/targets/{target}/fields`, keyed by target ID.

- **Why by target.** The step 5b design proposed this path. `targetFor` maps every unknown source version to the synthetic target, so a read keyed by source version could not answer 404 for an unknown key. The body names the source versions that select the target, so the console can go from a binding's `source_version` to its target.
- **Body:**
  - `schema: 1`, `read_only: true`, `target`;
  - `source_versions`: the known binding source versions (`focus-1.2-export`, `synthetic-cloud`, `synthetic-source-v1`) whose `targetFor` is this target, sorted;
  - `currency`: the target's `CostCurrency`;
  - `fields`, in target declaration order: `name`, `kind` (`text`, `cost`, `quantity`, `time`, `currency`), `cost` (the cost kind, only for cost fields), and `roles`: the roles the field can fill, in the fixed order `class`, `sku`, `service`, `group`, `usage`, `outcome`, `quantity`, `cost_basis`, `currency`. An empty list is `[]`, never `null`.
- **Determinism.** Struct encoding, declaration order and fixed role order; two reads return identical bytes.
- **Refusals:** 401 `unauthenticated`; 403 `csrf_refused` and `permission_denied`; 404 `unsupported_command` for an unknown target, including a source version given as a target, with one body for all; 422 `invalid_request` for any query parameter; 503 `dependency_unavailable` without a charge producer and `authority_unavailable`.

## Permission

The same as the binding inspect read: `view_cost` on `pricingauthority.EvidenceField` of `pricingauthority.ResourceKind`, with session and CSRF. The session, CSRF and gate steps of `pricingRecordsRead` move into `pricingEvidenceReader`, which both reads call, so the two reads cannot drift. Target fields are static contract data, identical for every workspace; the workspace comes from the session only for the gate decision.

## One source of truth for roles

- `chargebindingroles.go` declares the roles and one predicate, `fillsRole(target, role, name)`:
  - class, SKU, service, group, usage and outcome need a `Text` field;
  - quantity needs a `Quantity` field and, for a target with a declared usage-quantity allow-list, a field on that list (R1 below);
  - cost basis needs a `Cost` field whose cost kind no other cost field of the target shares;
  - currency needs a `Currency` field that is the target's `CostCurrency`.
- `bindingCostField(target, basis)` returns the cost field that fills `cost_basis` with that cost kind.
- `fields(b)` now calls only `bindingCostField` and `fillsRole`, so capture keeps its previous decisions: an unknown field, a field of the wrong kind or two cost fields of one cost kind are still refused.
- The read builds `roles` with `rolesOf`, which calls the same `fillsRole`. No second list of kinds per role exists.

## Not changed

Capture behaviour, refusal codes, encoded types and pins. The policy-rule checks in `fields(b)` (a SKU, service or group rule needs that field; a unit price needs a quantity) depend on the policy, not on a field, so the read does not express them.

# 3. Tests

`normalizetargetfields_test.go`:

- **Roles equal capture.** For both targets and for each source version that selects them, every field and every role: the role is offered exactly when `fields(b)` accepts a binding that puts the field in that role. For cost basis, the binding sets the policy basis to the field's cost kind and capture must choose that field. For currency, capture must accept and the field must be the target's currency. Every role has at least one field on the FOCUS target, and every role but quantity on the synthetic target, which has no quantity field.
- **Edge targets.** A target with two `billed` cost fields offers neither of them and passes the same equivalence; a target whose currency names a text field offers no currency role, and capture refuses it.
- **R1.** `TestFocusQuantityIsAUsageColumn`: capture accepts `consumed_quantity` and `pricing_quantity` and refuses `list_unit_price` and `contracted_unit_price` as the FOCUS quantity; the FOCUS target ID is the allow-list key. The FOCUS read offers no role for the two price columns, and a test target without an allow-list keeps the kind-only quantity rule.
- **R2.** `TestBindingSourceVersionsAreTheDeclarableOnesAndTheSeed`.
- **HTTP.** FOCUS (30 fields) and synthetic (6 fields) answer 200; two reads are byte-identical and equal the role source; an unknown target and a source version as a target answer the same 404; query parameters answer 422; a non-grantee 403 `permission_denied`; a wrong CSRF token 403 `csrf_refused`; no session 401.
- **No effects.** The server revision and the target fields are unchanged after the reads.
- **OpenAPI.** The `x-reads` entry has the operation ID, `view_cost`, session, CSRF, the query rule and the pinned codes for 401, 403, 404, 422 and 503.

# 4. Size and review

- **Size:** about 350 changed lines including tests and this document.
- **Review:** public contract (a new read) and a refactor of the capture field check, which is financial input; an independent change review is required. This design was written and implemented in one delegated pass, so its review happens after implementation; that departs from `design-first.md` and is recorded here.
- **Residuals:**
  - the console picker itself (a later part);
  - R3 (recorded): `targetFor` sends every unknown source version to the synthetic target. This is existing behaviour; capture is still bounded because the run's target and source version must match the binding's.

## Review corrections

- **R1 (financial, fixed).** The FOCUS target declares `list_unit_price` and `contracted_unit_price` with kind `quantity`. Capture accepted them as the binding quantity, so a unit-price, graduated or volume rule would multiply by a price and pick tiers by price. `usageQuantities` (`chargebindingroles.go:25`) now declares the usage columns `consumed_quantity` and `pricing_quantity` for `focus-1.2-subset`, and `fillsRole` (`chargebindingroles.go:38-40`) refuses any other quantity field on that target. This only refuses more; the read stops offering the price columns. `newFocusSource` (`normalizefocus.go:31`) refuses a FOCUS target whose ID is not the allow-list key, so the list cannot silently stop applying. **Synthetic target:** it declares no `Quantity` field (`candidateseed.go:31-35`), so it has no price column to refuse and no allow-list is declared for it; test targets with their own quantity fields keep the kind-only rule.
- **R2 (fixed).** A test requires `bindingSourceVersions` to equal the `mapping_declare` source-version enum (`normalizecmds.go:512`) plus `synthetic-source-v1`, sorted.
- **R4 (recorded).** Design and implementation were done in one pass; root accepts this departure for a small read.
- **R5 (fixed).** The tests use `p.focus.target.ID` instead of the literal target ID.

# 5. Implementation record

Implemented on `feat/HYB-481-step5d` from `78f2d004`, rebased onto `99c3d763` with R1, R2 and R5.

- **Roles:** `chargebindingroles.go` (`fillsRole`, `bindingCostField`, `rolesOf`); `fields(b)` calls them at `approvalnormalized.go:230-241`.
- **Read:** `normalizetargetfields.go` (`targetFields`, `readTargetFields`, `targetFieldsReadPath`); route at `boundary.go:32`; `x-reads` entry at `openapi.go:92`; shared gate `pricingEvidenceReader` at `pricingreads.go:228`.
- **Verification** (macOS, macbook_pro): `gofmt -l` clean; `go build ./...`, `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet ./apps/api/...` pass. `go test ./apps/api/server -run 'TestTargetField|Hold|OpenAPI|Contract|Catalog|Focus|Capture|Binding|Pricing|<guard set>'` passed on `78f2d004`. After the rebase onto `99c3d763` and the corrections, `-run 'Hold|OpenAPI|Focus|Capture|Binding|Pricing|TargetField|TestProposalStoresCoverEveryProposingNamespace|TestOneServerClock|TestIntegrationActorsAndEffectsAreConfined|TestGrantChangesHaveFixedCallSites|SourceRules'` passes.
- **R1 mutants:** 6 run, 6 killed, each restored: the allow-list ignored, `list_unit_price` added to it, the list keyed by another target, undeclared targets refused, `pricing_quantity` dropped, and `synthetic-source-v1` dropped from `bindingSourceVersions` (R2).
- **Hand mutants:** 12 run, 12 killed, each restored: text roles accepting quantity, cost basis ignoring ambiguity, currency ignoring `CostCurrency`, the currency role dropped from the role list, quantity accepting text, the query refusal, the empty-target guard, the omitted cost kind, the CSRF check, the gate, capture dropping the quantity check, and the unpinned 404 codes.
- **Not verified:** the full server suite, `-race`, other operating systems, independent review.
