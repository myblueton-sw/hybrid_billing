---
type: Design
title: HYB-492 S8.1a XLSX exports and I03 file handoff
description: Design note for step S8.1a (HYB-534). It wires the exports module into the API server so an issued document of a bill run becomes an immutable, digest-pinned settlement workbook (XLSX plus two CSV files) with exact frozen amounts, confirmed by a second person before download, and makes I03 File handoff live in MSP, enterprise and group modes in English, Korean and Arabic. Owner and root decisions of 2026-12-13 are recorded. Design only. It needs independent financial, tenant, security, public-contract and screen review before code.
status: draft
ticket: HYB-534
updated: 2026-12-13
tags: [HYB-534, HYB-492, exports, xlsx, handoff, I03, public-contract]
sources:
  - resource: design.md
  - resource: s7-1a.md
  - resource: s6-4a-design.md
  - resource: ../../../modules/exports/types.go
  - resource: ../../../modules/exports/artifacts.go
  - resource: ../../../modules/exports/xlsx.go
  - resource: ../../../modules/exports/text.go
  - resource: ../../../modules/exports/scenarios_test.go
  - resource: ../../../modules/exports/golden_test.go
  - resource: ../../../apps/api/server/billrunissue.go
  - resource: ../../../apps/api/server/financialissuancedraft.go
  - resource: ../../../apps/api/server/financialissuancedraftread.go
  - resource: ../../../apps/api/server/financialissuancedraftprojection.go
  - resource: ../../../apps/api/server/financialissuancesource.go
  - resource: ../../../apps/api/server/financialdocument.go
  - resource: ../../../apps/api/server/financialerpresultpacket.go
  - resource: ../../../apps/api/server/financialerpresultgovernance.go
  - resource: ../../../apps/api/server/closingread.go
  - resource: ../../../apps/api/server/closingcommands.go
  - resource: ../../../apps/api/server/closinghost.go
  - resource: ../../../apps/api/server/preservationreads.go
  - resource: ../../../apps/api/server/boundary.go
  - resource: ../../../apps/api/server/openapi.go
  - resource: ../../../apps/api/server/server.go
  - resource: ../../../apps/api/server/trusthold.go
  - resource: ../../../apps/console/src/modules/delivery/pages/handoffs/Screen.tsx
  - resource: ../../../apps/console/src/modules/delivery/screens.json
  - resource: ../../../apps/console/src/app/interim-panels.ts
  - resource: ../../../apps/console/src/app/live-screens.ts
  - resource: ../../ui/terminology/product-glossary.md
---

# HYB-492 S8.1a XLSX exports and I03 file handoff

Step S8.1a of [design.md](design.md) (`design.md:1063-1068`), sub-ticket HYB-534, branch `feat/HYB-492-8-exports` from `origin/main` at `36f598a4`, machine `macbook_pro`. The review class is financial, tenant, security, public contract and screen (`design.md:1067`). This note changes no source code. Line references were read at `36f598a4`.

## 1. Goal and scope

**Goal.** "`exports` wired; I03 file handoff live" (`design.md:1066`).

**In scope.**
- Host the `modules/exports` registry in the API server, durably (ROOT-2).
- Two commands: `export.generate` turns one issued document into a settlement workbook; `export.confirm` lets a second person release it.
- Three reads: the period list (with issued documents that have no file yet), one export, and the file download.
- I03 File handoff becomes a live screen on these reads and commands, in all three navigation modes and all three languages.

**Out of scope (deferred, with owner of the deferral).**
- Customer-facing public copies (`KindCustomer`): S8.1b I04 and S9.1a disclosure (ROOT-3).
- Registering external ERP results against a file (`RegisterResults`): S8.2a (ROOT-4).
- Redelivery of unapplied scope and the recognition tab: S8.2a and S8.2b.
- Numbered issuance (S7.1a R2), corrections and credit notes (S7.2, S7.3).

| ID | Requirement | Source |
|---|---|---|
| A1 | `exports` is wired into `apps/api`; today no server file imports it | `design.md:69`, `design.md:635`; no `modules/exports` import under `apps/` at `36f598a4` |
| A2 | I03 File handoff is live, reached under I02 in the Billing section | `design.md:126`, `design.md:170` |
| A3 | Exports commands and reads land in `openapi.go` in the same step | `design.md:661`, `design.md:644` |
| A4 | Exact money, no binary floating point | `.agents/rules/quality.md` "Refusals and failures" |
| A5 | Every artifact maps to one workspace; foreign and missing references are indistinguishable | `.agents/rules/tenant-security.md` |
| A6 | Mode changes labels only; language never changes amounts or meaning | `design.md:270-300` |
| A7 | Files are immutable and traceable to the approved document | I03 purpose copy, `handoffs/Screen.tsx:57-61` |

## 2. Facts

### 2.1 The exports module

- **Registry.** `NewRegistry(config, limits, clock)` keeps artifacts in memory per workspace (`modules/exports/artifacts.go:21-51`). It has no recorder, journal or restore entry point.
- **Request.** `Request{ID, Kind, TimeZone, Spec}`; `Spec{Connection, Submission, Approval, Customer, Period, Currency, Scale, Lines}`; `Line{Row, Source, Product, TaxCode, Quantity, Net, Tax}` (`types.go:90-116`).
  - `form` requires: ID charset `[A-Za-z0-9._:-]`, at most 100 bytes; kind `settlement` or `customer`; time zone `UTC` or `±hh:mm`; `Approval` a 64-character lower-case hex digest; period `20YY-MM`; an upper-case three-letter currency; scale 0 to 8; at least one line; unique row IDs; non-empty texts of at most 512 bytes; every amount parsable under the configured decimal profile at no more than `Scale` digits (`artifacts.go:100-120`, `text.go:9-62`).
- **Exact money.** Amounts are parsed with `decimal.Parse` and scaled to `*big.Int` units (`artifacts.go:89-98`). Totals per tax code and overall are big-integer sums, then re-checked against the profile with `decimal.New` (`artifacts.go:148-182`). Output is `show(units, scale)`, a fixed-point string (`text.go:95-109`). No floating point appears in the module.
- **Files.** A settlement request yields three files (`artifacts.go:218-225`):
  - `<id>.xlsx`, sheets `header`, `detail` (split above 1,048,575 rows), `tax`, `reconciliation` and `result` (`artifacts.go:194-210`);
  - `<id>.detail.csv`, a viewing copy with a byte order mark and formula neutralization;
  - `<id>.machine.csv`, the raw machine copy with the `#machine-values` marker.
  - A customer request yields only the first two and omits source, approval, reconciliation and result (`artifacts.go:137-145`; `scenarios_test.go:120-143`).
- **Workbook safety.** Every cell is an inline string with text number format 49, so Excel never converts an amount to a float. Cells that could start a formula get style 2 with `quotePrefix` (`xlsx.go:34-53`, `:84-87`; `text.go:124-145`). The package holds only content types, relationships, workbook, styles and sheets: no macros, no external links (`xlsx.go:77-91`). ZIP entries are stored with a fixed 1980-01-01 time (`xlsx.go:18`, `:95`).
- **Determinism and digests.**
  - Each file's `Digest` is the SHA-256 of its bytes (`artifacts.go:226-229`); the golden test pins all three (`golden_test.go:20-66`).
  - `Data` is a length-prefixed SHA-256 over the contract and every sheet row (`artifacts.go:70-79`, `:211-217`). `Inputs` hashes the request (`artifacts.go:230-233`).
  - Lines are sorted by row ID before building (`artifacts.go:134-135`), so input order does not change bytes.
- **Gates.**
  - `Generate`: an assistant actor is refused `ai_not_allowed`. A repeat with the same inputs and the same actor returns the stored artifact; any other repeat of the ID returns `ErrConflict` (`artifacts.go:256-294`).
  - `Confirm`: a human only, never the generator (`self_approval`). A repeat by the same confirmer is idempotent; another confirmer gets `confirmed` (`artifacts.go:314-341`).
  - `Download`: refused before confirmation (`not_confirmed`) and for assistants (`artifacts.go:343-365`).
  - `Compare` rebuilds a request and reports `DataEqual`, `GeneratorChanged` and `SchemaChanged` (`artifacts.go:367-388`).
  - `RegisterResults` parses a result CSV for settlement files and refuses amount changes (`artifacts.go:390-504`).
- **Bounds.** Up to 100,000 workspaces, 1,000,000 artifacts and 200,000 lines, and 10,000 lines for a settlement file (`types.go:18-29`, `artifacts.go:252-254`).
- **Module tests** exist for forms, gates, determinism, the customer allowlist and a neutralization property (`gates_test.go`, `scenarios_test.go`, `golden_test.go`). The source guard allows only standard-library and `packages/primitives` imports (`source_test.go:42-43`).

### 2.2 Issued documents in the server (HYB-523)

- **Draft record.** `financialDraftRecord` holds the workspace, submitter, digest, state, the `issuance.Draft` and the module view (`financialissuancedraft.go:16-23`). Drafts live in memory only (`financialissuance.go:17-18`; S7.1a section 2, "Replacing stale evidence").
- **Draft content.** `issuanceDraftFromEvidence` builds one `net` line and one `tax` line per ERP result row, skipping zero amounts. It requires `net + tax` to equal the approved subject amount, at the source scale (0 to 4) and at most 100 rows (`financialdocument.go:246-310`).
- **Frozen source.** The draft's origin source keeps a clone of the ERP result rows `{ID, Line, Product, Unit, Net, Tax, Quantity}`, the result ID and digest, the scale, customer, contract and period (`financialissuancesource.go:12-25`, `:76-81`; `financialerpresultpacket.go:17-19`). `draftOriginSource` returns it (`financialissuancedraftorigin.go:26`).
- **"Issued".** `bill_run.issue_complete` accepts a document only when its review is `approved` and the module answers `matching_approved`, and its contract, customer, period and charge match the bill-run item (`billrunissue.go:84-118`). The item's last completion names the document (`billrunissue.go:155-165`); `documentCovered` re-checks that the document's charge is still current (`billrunissue.go:167-178`).
- **Reads.** `inspectDraftRecord` needs issuance draft `inspect` (`financialissuancedraftread.go:98-107`). The list row carries `currency`, `scale` and `total` (`financialissuancedraftprojection.go:49`).
- **Tax codes and connection.** Result rows carry no tax code. The ERP result record's preparation submission lines carry `TaxCode` and `Source` per line ID, and the packet carries `Connection` (`financialerpresultpacket.go:20-31`; `financialdocument.go:121`). `resultRecord(workspace, id, digest)` reads and verifies the record (`financialerpresultgovernance.go:42-67`).

### 2.3 Server wiring precedent

- Routes are registered in `Handler` (`boundary.go:19-212`); a module adds one `s.<name>Routes(mux)` call (`boundary.go:116-124`).
- Read paths are merged into the OpenAPI document in `Document` (`openapi.go:55-110`), for example `costPoolDocument(...)`.
- The cost-pool host (HYB-510, `e4e1b616`) also needed one line each in `admin.go` (definitions), `server.go` (host field), `seed.go` (journal open and release), `ledger.go` (close), `trusthold.go` (hold rows) and `trust_hold_test.go` (count). The hold table now pins 447 rows (`trust_hold_test.go:134`).
- `capturereasons_test.go` pins the declared reasons of every command that declares any (`capturereasons_test.go:40-95`).
- Downloads precedent: `downloadPreservedItem` re-verifies the stored digest, then answers `application/octet-stream` with `no-store`, `nosniff`, a sandbox CSP and an `X-Evidence-Digest` header (`preservationreads.go:552-587`).
- Closing reads admit `operate_closing`, `approve_closing` or `administer_installation` (`closingread.go:19`, `:276-288`). The sample seed grants both closing rights to `sample-admin` and `sample-admin-2` (`closingcommands.go:445-466`).
- Command field values are capped at 4,096 bytes; request bodies at 1 MiB (`server.go:63`, `:292`).

### 2.4 The I03 console stub

- `handoffs/Screen.tsx` is static: tabs `handoffs`, `files`, `outcomes`, `reconciliation`, `recognition` render planned composition, empty tables and "unknown" notices. It calls no service (`handoffs/Screen.tsx:1-344`).
- The screen registry entry keeps those tab keys and route `/handoffs` (`delivery/screens.json:61-109`).
- I03 is still an interim panel pointing at O03 (`interim-panels.ts:67-82`) and in the remaining-screens list (`remaining-screens.ts:3`).
- Making I01 live (S7.1b) also changed `live-screens.ts`, `ScreenBody.tsx`, `interim-panels.ts` and its test (`git diff 1c6a4e29 bf40efa0`).

## 3. Assumptions

- **AS1.** The approved review digest of a draft (`financialDraftReview.Digest`) is a 64-character lower-case SHA-256 hex string, like every `financialEvidenceDigest` (`financialsubject.go:132-139`). The command refuses `evidence_stale` otherwise; test 3 checks it.
- **AS2.** Each ERP result row's `Line` equals one preparation submission line `ID`, as `compareResult` assumes (`financialerpresultpacket.go:156-170`).
- **AS3.** ERP result records stay readable while their draft is retained, since both live in the same process memory.
- **AS4.** The bill-run `issue` item is the single source of "issued" for B08, I01 and I03 (S7.1a section 3).

## 4. API contract

All routes take the workspace from the session. Commands run through `POST /api/v1/commands/{id}` under the domain write lock (`boundary.go:56`). Both commands are mutating, need a rationale and step-up like `bill_run.issue_complete`, refuse a non-human session `permission_denied` (`billrunissue.go:41-43`), and are refused during a trust hold (`holdRefuse`, `reasonChange`).

### 4.1 `export.generate`

- **Target.** The issuance draft ID of an issued document.
- **Fields.** `document_digest` (ID, required): the draft record digest, as in `bill_run.issue_complete`.
- **Rights.** `operate_closing` (installation kind), plus issuance draft `inspect`, because the server reads the draft through `inspectDraftRecord` (ROOT-5).
- **Export ID.** `xp-` followed by the first 40 hex characters of SHA-256 over `"export_v1" | draft ID | draft digest` (length-prefixed). One export exists per document revision. The ID is 43 bytes and fits the module's charset and 100-byte bound.
- **Order of checks.** Each check runs before any write.

| # | Check | Refusal |
|---|---|---|
| 1 | Exports host usable | `dependency_unavailable` |
| 2 | Draft missing, or in another workspace | `permission_denied` (same body for both) |
| 3 | Caller lacks draft `inspect` | `permission_denied` |
| 4 | `document_digest` differs from the retained draft | `evidence_stale` |
| 5 | Review not `approved`, or module not `matching_approved` | `prerequisite_failed` / `document_not_issued` |
| 6 | The contract's bill-run `issue` item is not done with this document as its last completion, or `documentCovered` fails (ROOT-11) | `prerequisite_failed` / `issue_not_recorded` |
| 7 | The ERP result record does not verify; a row has no matching submission line or tax code; currency or scale differ from the draft; the row sum differs from the draft total (section 6) | `evidence_stale` |
| 8 | An export with this ID already exists | success, `outcome: existing`, unchanged (no journal line) |
| 9 | The module refuses the request form, for example a text over 512 bytes | `unsupported_capability` |
| 10 | Module or journal limit reached | `prerequisite_failed` / `limit` |
| 11 | Journal append fails | `dependency_unavailable`; the host marks itself failed and nothing is kept in memory |

- **Idempotency.** Step 8 makes a repeat by any operator return the stored export. The module's actor-bound repeat rule (`artifacts.go:271-276`) is never reached, so a second operator never sees `ErrConflict`.
- **Write.** Build the request (section 5), call `Generate` as `Actor{ID: user, Kind: human}`, append one journal record (section 7.2), then answer.
- **Outcome fields.** `export`, `outcome` (`generated` or `existing`), `state` (`awaiting_confirmation`), `document`, `currency`, `net`, `tax`, `total`, `rows`, `data_digest`, and `xlsx_digest`, `detail_digest`, `machine_digest`.

### 4.2 `export.confirm`

- **Target.** The export ID.
- **Fields.** `data_digest` (ID, required): the `Data` digest the confirmer saw.
- **Rights.** `approve_closing` (ROOT-5). The module also refuses the generator.

| # | Check | Refusal |
|---|---|---|
| 1 | Host usable | `dependency_unavailable` |
| 2 | Export missing, or in another workspace | `permission_denied` |
| 3 | `data_digest` differs | `evidence_stale` |
| 4 | Already confirmed by this user | success, unchanged |
| 5 | Already confirmed by someone else | `invalid_stage` / `export_confirmed` |
| 6 | Caller is the generator | `self_approval_denied` |
| 7 | The document is no longer current: draft not retained, no longer approved, or no longer the `issue` item's covered evidence (OWNER-1) | `prerequisite_failed` / `document_not_current` |
| 8 | Journal append fails | `dependency_unavailable`; host failed |

- Step 7 re-checks at use. Section 10 explains why this makes confirmation impossible after a restart until the document is re-issued (residual R2).
- **Outcome fields.** `export`, `state` (`confirmed`), `confirmed_by`, `confirmed_at`, `data_digest`.

### 4.3 Declared reasons

`document_not_issued` (reused from `billrunissue.go:14`), `issue_not_recorded`, `document_not_current`, `export_confirmed` and `limit`. Both commands declare the same list, and `capturereasons_test.go` pins it. Declared refusal codes: `evidence_stale` on both, plus `self_approval_denied` on confirm.

### 4.4 Reads

Every read needs the session, the CSRF header and one of the closing read rights (`closingread.go:19`). Query parameters other than those listed answer `invalid_request`. A missing export and an export in another workspace answer the same `404` body as an unknown bill run (`billrunread.go:472-473`).

| Route | Answer |
|---|---|
| `GET /api/v1/exports?period=YYYY-MM[&customer=<id>][&after=<cursor>]` | `exports[]` for the period, newest first, 50 per page with `next`. `ready[]`: issued documents of the period with no export, only when the caller also holds draft `inspect`; otherwise `ready_state: "not_permitted"`. Each `ready` row has `document`, `document_digest`, `customer`, `contract`, `currency`, `total`. |
| `GET /api/v1/exports/{id}` | One export: the list fields plus `rows[]` (`row`, `source`, `product`, `tax_code`, `quantity`, `net`, `tax`), per-tax-code totals, the module `Contract`, `generator`, `schema` and `inputs_digest`. |
| `GET /api/v1/exports/{id}/files/{name}` | The file bytes. Refused `prerequisite_failed` / `not_confirmed` before confirmation. Before answering, the server re-hashes the bytes and compares them with the journaled digest; a mismatch answers `dependency_unavailable`. Headers follow `preservationreads.go:576-584`, plus `Content-Type` from the file's media type, `Content-Disposition: attachment; filename="<name>"` and `X-Content-SHA256`. |

**List and detail fields.** `export`, `document`, `document_digest`, `customer`, `contract`, `period`, `currency`, `scale`, `net`, `tax`, `total`, `rows`, `kind` (`settlement`), `state` (`awaiting_confirmation` or `confirmed`), `generated_by`, `generated_at`, `confirmed_by`, `confirmed_at`, `data_digest`, `files[]` (`name`, `media`, `bytes`, `sha256`), and `document_state`:
- `issued`: the draft is retained and is still the covered `issue` evidence;
- `not_current`: the draft is retained but no longer the covered evidence;
- `unavailable`: the draft is not retained, for example after a restart.

`document_state` is computed at read time and never stored. Amounts are fixed-point strings at the document scale, never JSON numbers.

### 4.5 Audit

- Each command writes a command-history record with actor, time, rationale and outcome (`GET /api/v1/history`).
- The exports journal records generator, confirmer, times, rationales and file digests (section 7.2).
- A download writes a structured log line (request, user, export, file, digest) and no journal record (ROOT-10).

### 4.6 OpenAPI

- `exportsopenapi.go` adds the three read paths through one call in `Document`.
- Each path carries `x-action` (the closing read rights), `x-tenant` (session workspace), and `x-money`: "fixed-point decimal strings at `scale`; never numbers".
- The two commands are documented from the catalogue with their fields, refusals and reasons.

## 5. What goes into an export

- **One export per issued document**, kind `settlement` (ROOT-3).
- **Request mapping.**

| Module field | Value | Source |
|---|---|---|
| `ID` | `xp-…` (section 4.1) | derived |
| `Kind` | `settlement` | fixed |
| `TimeZone` | `UTC` (ROOT-9) | fixed; the files carry no timestamp |
| `Spec.Connection` | the ERP result packet's `Connection` | `financialerpresultpacket.go:21` |
| `Spec.Submission` | the draft ID (ROOT-7) | `Draft.ID` |
| `Spec.Approval` | the approved review digest | `financialDraftReview.Digest` (AS1) |
| `Spec.Customer`, `Spec.Period` | draft source `Customer`, `Period` | `financialissuancesource.go:20` |
| `Spec.Currency`, `Spec.Scale` | `Draft.Currency`, `Draft.Scale` | `modules/issuance/types.go:250-263` |
| `Line.Row` | result row `ID` | frozen source rows |
| `Line.Source` | the matching submission line's `Source` | ERP preparation (AS2) |
| `Line.Product` | result row `Product` | frozen source rows |
| `Line.TaxCode` | the matching submission line's `TaxCode` (ROOT-6) | ERP preparation |
| `Line.Quantity`, `Line.Net`, `Line.Tax` | result row `Quantity`, `Net`, `Tax`, verbatim | frozen source rows |

- **Frozen amounts.**
  - Amounts come only from the issued document's frozen source rows. The server never reads a current charge, a current FX rate, a current price or the bill-run figures.
  - A converted (FX) charge is already in the billing currency in the document (S6.4a D7), so the export converts nothing.
  - Zero-amount rows are included. The draft omits zero lines (`financialdocument.go:298-300`), but row totals are unchanged.
- **Exact money.**
  - The server parses each amount with `decimal.Parse` under a pinned export profile: ID `hb-export`, revision `1`, input 12 integer digits and scale 4 (the candidate profile's input bounds, `candidateseed.go:18-20`), result 18 integer digits and scale 4, intermediate 60 digits.
  - The result bound covers 100 rows of 12-digit amounts.
  - The same profile is the module's `Config.Numbers`, so the module's own parsing and sum checks use identical bounds. Profile ID and revision are part of `Data` (`artifacts.go:211`).
- **Integrity checks before `Generate`.** These are refusal 7 in section 4.1.
  - Every row amount has scale ≤ `Draft.Scale`.
  - Σ`Net` + Σ`Tax` over all rows equals `Draft.Total`, compared as decimals.
  - The draft currency equals the result packet currency.
  - Row IDs are unique, which the draft builder already requires (`financialdocument.go:278-281`).
- **Stored with the export** (server record, journaled): `document`, `document_digest`, `document_total`, `customer`, `contract`, `period`. The detail read recomputes the totals from the stored lines and compares them with `document_total`; a mismatch answers `dependency_unavailable`.
- **Generator and schema.** `Config{Generator: "hb-xlsx-1", Schema: "settlement-1"}` are pinned constants. They appear in the workbook header sheet and the `Data` digest (`artifacts.go:193`, `:211`).

## 6. File integrity: digest and immutability

- **Digest.** Each file's SHA-256 is computed by the module (`artifacts.go:226-229`), stored in the journal record and shown in the reads. The download re-hashes the bytes and compares them with the journaled digest before sending.
- **Immutability.**
  - The module never replaces an artifact; a different request under the same ID is `ErrConflict` (`artifacts.go:271-276`).
  - The server derives the ID from the document revision, so a changed document yields a new export, never a rewrite.
  - No command deletes or regenerates an export.
  - `copyArtifact` returns copies, so callers cannot alias stored bytes (`artifacts.go:237-250`; `scenarios_test.go:108-111`).
- **Determinism.** Generating the same request twice yields byte-identical files, because of the fixed ZIP time, sorted rows and no timestamps in content (`xlsx.go:18`, `artifacts.go:135`). Replay relies on this (section 7.2).
- **Release gate.** No file leaves the server before a second person confirms the exact `Data` digest they reviewed (OWNER-2).
- **Spreadsheet safety.** Text-typed cells, formula neutralization, no macros or external links (section 2.1). The viewing CSV is marked `not_precision_safe` in the contract because a spreadsheet may re-parse CSV numbers. The XLSX and machine CSV are the exact copies; the I03 copy says so.

## 7. Server structure

### 7.1 Files (allowed)

| File | Responsibility |
|---|---|
| `apps/api/server/exports.go` | Host: registry, pinned config and profile, record types, `exportsUsable`, failure flag |
| `apps/api/server/exportsjournal.go` | Journal open, append, restore and replay verification |
| `apps/api/server/exportssource.go` | Issued-document checks and request building (sections 4.1 rows 2 to 7, 5) |
| `apps/api/server/exportscommands.go` | Definitions, `Resolve`, `Apply` for both commands, refusal mapping |
| `apps/api/server/exportsread.go` | List, detail, download, `document_state` |
| `apps/api/server/exportsopenapi.go` | Read path documents |
| `apps/api/server/boundary.go` | One line: `s.exportRoutes(mux)` |
| `apps/api/server/openapi.go` | One line: `exportsDocument(...)` |
| `apps/api/server/exports*_test.go` | Section 11 |

Registration outside the allowed list is ROOT-1.

### 7.2 Journal

- **Store.** One append journal `exports/exports.jsonl` through `appendjournal`, 64 MiB cap, torn final line dropped, as in `closinghost.go:152-180`.
- **Records.**
  - `{v:1, op:"generate", workspace, actor, at, rationale, export, document, document_digest, document_total, contract, request, generator, schema, data, inputs, files:[{name, sha256, bytes}]}`
  - `{v:1, op:"confirm", workspace, actor, at, rationale, export, data}`
- **Write order.** The module call runs first, then the append. If the append fails, the host marks itself failed, every later exports command and read answers `dependency_unavailable`, and a restart replays only what was journaled. The module has no removal call, so a failed host is the only safe state.
- **Replay.** The registry clock returns the record's `at` during replay. `Generate` and `Confirm` are called with the recorded actors.
  - After each generate, the replayed `Data`, `Inputs` and every file digest and size must equal the record.
  - A recorded `generator` or `schema` that differs from the pinned constant fails start with a configuration error, so a release that changes the generator needs an explicit migration (residual R5).
  - Replay never reads drafts, closing or ERP state.
- **Bounds.** At most 1,000 exports per workspace and 2 workspaces (the command workspace limit, `server.go:292`). A generate record is at most about 40 KiB for 100 rows.

## 8. Tenant isolation

- The workspace comes only from the session. No route or field accepts a workspace.
- **Module.** Artifacts are keyed by workspace (`artifacts.go:296-302`). `ArtifactOf` and `Download` in another workspace answer `ErrNotFound`.
- **Drafts.** The server checks `owned.Workspace == workspace` before reading, as `issuedDocument` does (`billrunissue.go:89-91`). The ERP result record is read with the same workspace (`financialerpresultgovernance.go:46-52`).
- **Indistinguishable refusals.**
  - Commands answer `permission_denied` for a missing or foreign draft or export, with the same body.
  - Reads answer the same 404 body for missing and foreign exports.
  - Export IDs are derived from draft IDs and reveal nothing about other workspaces. A guessed ID in another workspace is simply not found.
- **Journal.** Every record carries its workspace. Replay restores each record into that workspace only; a record whose workspace is not admitted fails start.
- **Boot workspace.** Issuance drafts and ERP results serve only the boot workspace today (S7.1a R4), so generation is reachable only there. The exports host itself is workspace-keyed and does not assume this.
- **Logs.** Download logs name IDs and digests only, never row content.

## 9. I03 screen behaviour

### 9.1 Structure

| Element | Behaviour |
|---|---|
| Route | `#/handoffs` (list) and `#/handoffs/<export>` (detail). Query keys `period` (YYYY-MM, default the latest bill-run period) and `customer`. |
| Rights line | It states what the user can do: generate needs the closing-operator right and invoice read access; confirm needs the closing-approver right and must be a different person from the generator; download needs a confirmed file. |
| Tab `handoffs` | **Ready to hand off**: issued documents without a file, with Customer, Document, Total (currency) and a **Generate file** action. **Files**: Customer, Document, Total, Rows, State, Generated by/at, Confirmed by/at, Document state, with **Confirm** and **Download** actions. |
| Tab `files` | For the selected export: the real sheet list with row counts, the three files with size and SHA-256, generator, schema, profile and the format contract. It replaces today's "Generation and row count unknown" placeholders (`handoffs/Screen.tsx:145-156`). |
| Tab `reconciliation` | The export's rows (row, product, tax code, quantity, net, tax), with exact per-tax-code and overall totals equal to the document total. The external reference column shows "No external result registered" until S8.2a. |
| Tab `outcomes` | A plain state: "External results are registered in a later step (Handoff and delivery)". It shows no fabricated outcome. |
| Tab `recognition` | Stays the existing interim note for S8.2b. |
| Detail page | Header facts (document, customer, period, currency, totals, state, document state), then Files, then Rows. Digests are copyable and shown in full in an Evidence disclosure. |

### 9.2 Actions and states

- **Generate file.** It opens a confirmation with the document, total and a required reason field. On success the row moves from Ready to Files as "Awaiting confirmation". `outcome: existing` shows "This file already exists" and opens it.
- **Confirm.** It shows the `data_digest` and the totals and needs a reason. It is disabled for the generator, with the explanation "You generated this file. Another person confirms it." The server refusal stays authoritative.
- **Download.** One menu with the three files, each labelled: "Workbook (exact)", "Viewing copy (CSV, may round in spreadsheets)" and "Machine copy (CSV, exact)". It is disabled before confirmation.
- **Document state** badges:
  - `issued`: no badge;
  - `not_current`: "Document replaced in the bill run";
  - `unavailable`: "Source document not loaded since restart; the file remains valid evidence".
- **Refusals** map each reason to plain copy and stay visible until dismissed (`.agents/rules/quality.md`). A `limit`, `evidence_stale` or `dependency_unavailable` answer never shows as success.
- **Empty states.** No bill run for the period; no issued documents ("Record documents as issued in Invoices first", with a link to I01); `ready_state: not_permitted` ("You can see files but not documents ready to hand off").

### 9.3 Modes (labels only)

| Element | MSP (`msp`, primary) | Enterprise (`single_enterprise`) | Group (`group`) |
|---|---|---|---|
| Page label | File handoff | File handoff | File handoff |
| Customer column | Customer | Department | Group company |
| Document noun in copy | Invoice | Chargeback statement | Invoice or internal statement |
| Run noun in links | Bill run | Chargeback run | Bill run |

- The mode comes from the session's workspace profile. A missing profile renders MSP labels with the standard notice (`design.md:265-267`).
- Amounts, columns, actions and files are identical in every mode (test C4).

### 9.4 Languages

- EN, KO and AR copy live in one `copy.ts` table.
- AR renders `dir="rtl"`. IDs, digests, periods, currency codes and amounts are wrapped in `<bdi dir="ltr">`, so they never reorder.
- Money is right-aligned in tabular numerals with its currency code, at the document scale, verbatim from the server. The console never parses money into a JS number.
- Draft terms: "File handoff" / "파일 인계" / "تسليم الملفات"; "Generate file" / "파일 생성" / "إنشاء الملف"; "Confirm file" / "파일 확인" / "تأكيد الملف"; "Download" / "다운로드" / "تنزيل"; "Awaiting confirmation" / "확인 대기" / "بانتظار التأكيد".
- New terms go to the product glossary under the existing `handoff-and-delivery` entry (`product-glossary.md:1045`). They need TW review, and AR needs a native reviewer; unreviewed machine translation is not final copy.

### 9.5 Layout and style

- The layout uses the full viewport width.
- At 1024 px and wider, Files and Rows sit side by side on the detail page. Below 1024 px they stack. At 767 px and narrower, tables become stacked lists.
- No decorative colored borders or accent strips (`AGENTS.md`, "Core rules").
- External references for the screen spec: Stripe invoice workflow (draft to finalized, immutable after finalization) and an ERP file-import pattern such as Microsoft Dynamics 365 data management import jobs (file, then a separate import result). The ui-designer leads visual review; owner screen acceptance is separate.

### 9.6 Console files (allowed)

All under `apps/console/src/modules/delivery/pages/handoffs/`: `Screen.tsx` (rewritten as the live screen), `Live.tsx`, `List.tsx`, `Detail.tsx`, `api.ts`, `model.ts`, `copy.ts`, `handoffs.css`, `fixtures.ts`, `model.test.ts`, `render.test.tsx`. Switching I03 from interim to live is ROOT-1.

## 10. Lifecycle and edge cases

- **Document replaced before close.** `bill_run.issue_complete` may replace stale issue evidence (S7.1a). The old export stays immutable and shows `not_current`; confirming it is refused `document_not_current`. The new document appears in Ready.
- **After close.** The issued document stays the evidence; exports and confirmation work as before close.
- **Restart.** Exports survive (journal) while drafts do not. Reads show `document_state: unavailable`. Download of confirmed files still works. Confirmation of an unconfirmed export is refused until the document is re-issued, which yields a new export ID (R2). The orphaned unconfirmed export stays listed as evidence of the attempt.
- **Concurrency.** Both commands run under the domain write lock, and the registry has its own mutex. Two simultaneous generates of the same document yield one export and one journal record. The second returns `existing`.

## 11. Tests planned

Server tests use synthetic data from the sample seed path that S7.1a tests already drive (a USD and a KRW document, scale 2, three to five rows, one row with a zero tax amount).

1. **Happy path.** Issue a document (`bill_run.issue_complete`), generate as `sample-admin`, confirm as `sample-admin-2`, download all three files.
   - The workbook detail sheet holds the frozen rows verbatim.
   - The reconciliation sheet totals equal the document total.
   - The file digests equal `X-Content-SHA256` and the journaled digests.
2. **Generate refusals**, one case each, in the section 4.1 order, including an adjacent-order case (a stale digest on a not-issued document answers `evidence_stale` first):
   - missing draft and foreign-workspace draft (identical bodies);
   - no draft `inspect`;
   - stale digest;
   - not approved;
   - approved but issue not recorded;
   - issue evidence replaced (`issue_not_recorded`);
   - a tampered row sum (`evidence_stale`);
   - a 513-byte product text (`unsupported_capability`);
   - the limit reached;
   - an assistant or service session;
   - a trust hold.
3. **Mapping.** Each module field comes from the section 5 source. The approval digest is the review digest and is 64-hex (AS1). Tax codes and sources come from the submission lines (AS2). No current charge or FX state is read: mutating the candidate after issue does not change a regenerated request.
4. **Exact money property.** Over at least 500 generated row sets (seeded), with amounts at scales 0 to 4 and up to 12 integer digits, including zero rows:
   - the workbook totals equal the decimal sum and the document total;
   - every amount cell is an inline string equal to the fixed-point rendering;
   - no amount crosses `float64` anywhere (a source guard checks that `exports*.go` imports neither `strconv.ParseFloat` nor `math` float helpers).
5. **Idempotency.** A repeat by the same and by a different operator returns `existing` with identical digests and no new journal line. A concurrent double generate under `-race` yields one record.
6. **Confirm refusals.** Self-confirm (`self_approval_denied`), stale `data_digest`, confirmed by another (`invalid_stage` / `export_confirmed`), an idempotent repeat, a document replaced (`document_not_current`), and a foreign export (`permission_denied`, same body as missing).
7. **Download.** Before confirmation: `not_confirmed`. An unknown file name and a foreign export: 404. Security headers present. Stored bytes corrupted in a test hook: `dependency_unavailable`, no bytes sent.
8. **Journal.**
   - A restart restores exports with identical digests, and confirmation survives.
   - A truncated final line is dropped.
   - A record with an altered file digest, an altered generator or an unknown workspace fails start.
   - A failed append marks the host failed, and later calls answer `dependency_unavailable`.
9. **Reads.**
   - The list filters by period and customer, and paging works with `after`.
   - `ready` excludes exported documents and is replaced by `ready_state: not_permitted` without draft `inspect`.
   - `document_state` covers `issued`, `not_current` and `unavailable`.
   - Unknown query keys are refused.
   - Amounts are JSON strings.
10. **OpenAPI and pins.**
    - The document lists the three paths and both commands.
    - `capturereasons_test.go` pins both reason lists.
    - The trust-hold count rises from 447 to 449.
    - `TestSourceRules` passes; no file exceeds 1,500 lines.
11. **Console.**
    - C1: model tests for ready and file rows and the state and badge mapping.
    - C2: render tests per tab.
    - C3: EN, KO and AR render with RTL and `<bdi>` around IDs and amounts.
    - C4: three modes render identical amounts, columns and actions, with only labels changed.
    - C5: refusal copy stays visible.
    - C6: the confirm button is disabled for the generator.
    - C7: the download menu is disabled before confirmation.
    - C8: no money string is passed to `Number`, `parseFloat` or `toFixed` (source check).

Verification for this note: UNVERIFIED. No code was written or run. The line references were read at `36f598a4`.

## 12. Open questions

### 12.1 OWNER (money or legal rules only)

| ID | Question | Recommended default | State |
|---|---|---|---|
| OWNER-1 | When an issued document is replaced in its bill run before close, may the file already made from the old document still be confirmed or downloaded? | **Confirmation is refused** (`document_not_current`), so no stale amounts are released. **Download of an already confirmed file stays allowed**, with a "Document replaced" warning, because the file is evidence of what was handed off. After close, money changes only by credit or reissue, so a closed run's file stays valid. | decided 2026-12-13 by the owner: as recommended |
| OWNER-2 | The exports module requires a second person to confirm a file before anyone can download it (`artifacts.go:336`, `:356`). Under the 2026-12-06 model, four-eyes applies to money. Is releasing a file of issued amounts to ERP a money action that keeps four-eyes? | **Keep four-eyes for file release.** The file hands frozen invoice amounts to the ledger, and the module enforces it; removing it would need a module change outside this step. The demo has two closing users (`sample-admin`, `sample-admin-2`). | decided 2026-12-13 by the owner: as recommended |

### 12.2 ROOT (build-out choices)

| ID | Question | Options | Recommendation | State |
|---|---|---|---|---|
| ROOT-1 | The allowed files are not enough to register a durable host and switch I03 to live. | (a) Widen with one-line registrations; (b) keep the host in memory and the screen interim | **(a)**, as accepted for S6.1a and S7.1a. Server: `admin.go` (definitions), `server.go` (host field), `seed.go` (journal open and release), `ledger.go` (close), `trusthold.go` (two rows), `trust_hold_test.go` (447 → 449), `capturereasons_test.go` (two pins). Console: `app/live-screens.ts`, `app/ScreenBody.tsx`, `app/interim-panels.ts` and its test (drop the I03 entry, add S8.1a to `mergedSteps`). Docs: publish `docs/ui/screens/I03/spec.md` and `README.md` as S7.1b did for I01; glossary terms under `handoff-and-delivery`. | decided 2026-12-13 by root: as recommended |
| ROOT-2 | Durability of exports | (a) Journal with replay verification; (b) in memory like drafts | **(a)**. Files are handoff evidence, and replay re-proves every digest. Drafts staying in memory is residual R2. | decided 2026-12-13 by root: as recommended |
| ROOT-3 | Export kinds in S8.1a | (a) `settlement` only; (b) also `customer` | **(a)**. I03 is an internal handoff. The customer public copy belongs to I04 and disclosure (S8.1b, S9.1a), which are its actual consumers. | decided 2026-12-13 by root: as recommended |
| ROOT-4 | External result registration (`RegisterResults`) | (a) Defer to S8.2a; (b) add `export.result_register` now | **(a)**. The result CSV exceeds the 4 KiB command field cap (`server.go:292`), so it needs an upload route. Results also belong with the ERP adapter step. I03 shows a plain "not registered yet" state. | decided 2026-12-13 by root: as recommended |
| ROOT-5 | Rights | (a) Reuse closing rights; (b) new export rights | **(a)**: generate needs `operate_closing` plus draft `inspect`; confirm needs `approve_closing`; reads and download need any closing read right. No new right or gate kind. | decided 2026-12-13 by root: as recommended |
| ROOT-6 | Tax code source | (a) The matching ERP preparation submission line; (b) a fixed synthetic code | **(a)**, refusing `evidence_stale` when it is missing. It is the code the ERP received. | decided 2026-12-13 by root: as recommended |
| ROOT-7 | `Submission` value | (a) The draft ID; (b) the ERP preparation submission ID | **(a)**. It is the document key shown in I01 and B08, and the unit handed off. The ERP preparation stays visible through `Source`. | decided 2026-12-13 by root: as recommended |
| ROOT-8 | Where "ready to hand off" is computed | (a) The server list read (`ready[]`); (b) the console joins I01's reads | **(a)**. One definition of "issued", shared with `bill_run.issue_complete`, and no cross-module console import. | decided 2026-12-13 by root: as recommended |
| ROOT-9 | Time zone | (a) `UTC`; (b) an offset from the workspace | **(a)**. Files contain no timestamp, and the period is a month label. | decided 2026-12-13 by root: as recommended |
| ROOT-10 | Recording downloads | (a) Structured log only; (b) a journaled download record | **(a)**. A read must not write state. A download ledger can come with I04 delivery attempts. | decided 2026-12-13 by root: as recommended |
| ROOT-11 | Which documents are exportable | (a) Documents recorded as issued in the bill run (`issue` item done with the document and covered); (b) any approved draft | **(a)**. I03, I01 and B08 then agree on "issued". | decided 2026-12-13 by root: as recommended |

### 12.3 Decisions recorded on 2026-12-13

- **OWNER-1 (owner).** Confirming an export whose document was replaced is refused with `document_not_current`. An already confirmed file stays downloadable with a "Document replaced" warning.
- **OWNER-2 (owner).** Four-eyes stays: a second person must confirm a file before anyone can download it.
- **ROOT-1 to ROOT-11 (root).** All accepted as recommended, including the one-line registration files listed in ROOT-1 and journaled exports with replay verification (ROOT-2).
- **Merge order (root).** HYB-535 (R01) also edits `boundary.go` and `openapi.go`. Whichever of HYB-534 and HYB-535 merges second rebases onto the other.

## 13. Residuals

- **R1 numbering.** Issuance numbering is not wired (S7.1a R2). The file carries the draft ID, not an invoice number.
- **R2 drafts in memory.** After a restart, exports remain, but their documents are `unavailable` and unconfirmed exports cannot be confirmed until the document is re-issued.
- **R3 results and redelivery.** External results, per-row application state and redelivery of unapplied rows come in S8.2a. The recognition tab comes in S8.2b.
- **R4 boot workspace.** Generation is reachable only in the boot workspace, because drafts and ERP results are bound there (S7.1a R4).
- **R5 generator change.** Changing `hb-xlsx-1` or `settlement-1` changes file bytes. Replay fails start until a migration step is designed.
- **R6 retention.** Exports are never deleted in this step. The legal retention period for handoff files is not decided here; retention wiring is a later step.
- **R7 one document per item.** As S7.1a R3: only the document recorded on the `issue` item is exportable.
- **R8 viewing CSV precision.** Spreadsheets may re-parse the viewing CSV. The contract marks it `not_precision_safe`, and the UI labels it.

## 14. Review record

| Round | Reviewer | Scope | Outcome |
|---|---|---|---|
| — | owner and root | OWNER-1, OWNER-2, ROOT-1 to ROOT-11 | decided 2026-12-13 as recommended (section 12.3) |
| — | independent financial, tenant, security, public-contract and screen design review (via root) | this note | pending |
