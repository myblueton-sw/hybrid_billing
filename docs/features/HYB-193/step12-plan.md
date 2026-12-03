---
type: ImplementationPlan
title: HYB-193 step 12 S06 reconciliation screen plan
description: Plans the S06 console panel on the step 11 reconciliation commands and reads — run list and detail, billing readiness and cost status as two indicators, temporary inputs apart from supersession, refusal explanations from the reads, two-person void, correction and profile flows, stable item IDs, states, EN/KO/AR copy, field bindings, tests and the review sequence — and records the current S06 surfaces observed on 2026-12-03. Draft for root, ui-designer and review; no product code is changed.
status: draft
ticket: HYB-193
updated: 2026-12-03
tags: [HYB-193, S06, reconciliation, screen, plan]
sources:
  - resource: design.md
  - resource: ../../ui/screens/S06/spec.md
  - resource: ../../ui/screens/S06/design.json
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../ui/design-system/terminology.md
  - resource: ../../design-system.md
  - resource: ../../design-build-guide.md
  - resource: ../HYB-189/design.md
  - resource: ../HYB-191/design.md
  - resource: ../HYB-310/plan.md
  - resource: ../../../.agents/rules/service-screen-style.md
  - resource: ../../../.agents/rules/screen-review.md
  - resource: ../../../.agents/rules/usability.md
  - resource: ../../../.agents/rules/product-terminology.md
  - resource: ../../../.agents/rules/tenant-security.md
---

# HYB-193 step 12: S06 reconciliation screen

Marks: **F** fact read in code or observed, **A** assumption, **D** decision proposed here, **Q** open question for root or the owner. Nothing here is implemented, reviewed or accepted.

## 1. Base, ownership and boundary

- **Worktree.** `/private/tmp/hyb19312`, branch `feat/HYB-193-step12-s06`, based on the local step 11c commit `8d484203` (not yet merged; its change review approved with carry-forwards).
- **Ownership (D).** Root owns scope, implementation and integration. The Claude CLI `ui-designer` agent owns the visual proposal and the rendered comparison (`service-screen-style.md`). A separate read-only technical-writing review covers the copy (`product-terminology.md`). The independent change review covers the tenant and public-contract additions of 12a (section 9). The owner alone verifies and accepts the screen (`screen-review.md`).
- **Boundary.** Synthetic local data only. No real accounts, documents, payments or messages. No deployment, merge or owner FIX is implied. Step 12 adds no billing link command and no new `commands.Code` (design 11.3, 11.8).

## 2. Current-state evidence (observed 2026-12-03)

### 2.1 How it was run

- `go build ./apps/api/cmd/hb-api` from the worktree into the scratchpad; `hb-api --listen 127.0.0.1:8850 --data <scratch>/data --seed sample --console-origin http://127.0.0.1:8851`.
- Vite 8.3.5 dev server from `apps/console` with a temporary `zz-vite.config.ts` that wraps `vite.config.ts`, rewrites the `127.0.0.1:8820` proxy targets to `8850`, listens on `8851` with `strictPort` and keeps the dependency cache in the scratchpad. The console `node_modules` was a temporary symlink to the main checkout's identical lockfile install.
- Capture: Playwright 1.59.1 with Chromium headless shell build 1243; synthetic `admin@example.invalid` activated and signed in to `sample-workspace`; widths 1440 and 390; EN, KO and AR.
- Both servers were stopped by their own process ids; the temporary config and symlink were removed; `git status` was clean afterwards. Ports 8820 and 8831 were not touched.
- Host: macOS arm64, Node 25.9.0, Go 1.26.4. Not verified elsewhere.

### 2.2 What S06 shows today (F)

| Surface | Route | Observed |
| --- | --- | --- |
| Go input review, signed in, no object | `?service=api#/reconciliation` | Title "Reconciliation and input publication", review strip "S06 · 3b02c8756811 · Ready for review", "Synthetic input review" panel with "Open a review from its review link. A review list is not connected yet." No reconciliation run is shown. |
| Go input review, signed in, `sample-input-review` | `#/reconciliation/sample-input-review` | `input.inspect` refused for `sample-admin`: "Your current session cannot view this input evidence", `permission_denied` and the request id. |
| Planning preview, signed out | `#/reconciliation` | Static synthetic table (DEMO-S06-1..3, expected/observed/difference 1250.0000/1250.0000/0.0000), five tabs Source/Sales/Allocation/Erp/Parallel, three unavailable buttons with a reason. |
| Python local reconciliation | `?service=local#/reconciliation` | "Source and storage reconciliation" with `service_unavailable`, because the Python loopback process (`modules/focus_local`) was not started and the Vite proxy has no `/api/local-reconciliation` route. |

- **Go reads with the same session (F).** `/reconciliation/runs` answered `{"runs":[],"total":0}`; `/reconciliation/profile` answered version 1 `reconcile-profile-v1`, provisional, bases `provider_document`, `independent_price`, `internal_cost`; `/reconciliation/documents` for the input-review fixture document answered 404 `unsupported_command`.
- **No reachable run (F).** The sample seed opens no reconciliation run, and no console command creates an intake subject with `Purpose: document` (`reconciledocs.go:106`, `:196`; no `Purpose` in `intake*.go`). So no populated S06 run can be rendered against the sample API today (Q4).
- **Screenshots.** Not committed; 24 PNG files under the session scratchpad `s06/` folder (section 12 of the report lists them).

### 2.3 Code facts the screen rests on (F)

- `App.tsx:140-143` choose the body: a service session renders `InputReview` for any S06 route; `audience=admin&service=local` renders the Python `Reconciliation`; otherwise the planning preview. Route `#/reconciliation/<id>` puts `<id>` into `objectId` (`planning/routing.ts:129`), which `InputReview` uses as the review id. No in-app link targets that route (only `tools/planning-qa.mjs:193`).
- Existing S06 item prefixes: `S06:region:*`, `S06:local:*` (Python) and `S06:input:*` (input review).
- **Reads carry no `revision` (F).** Every mutating command needs `expected_revision` equal to the server-wide `s.Revision()` (`modules/commands/execute.go:339-360`), but none of the seven reconciliation reads returns it (`reconcileread.go`, `reconcilerecords.go`). Intake and normalization list reads do return it (`intakelist.go:76`, `normalizelist.go:91`) under other rights.
- **No read of the caller's rights (F).** The reads admit any of the three rights; nothing tells the screen which of `run_reconciliation`, `explain_differences` and `approve_reconciliation_changes` the caller holds. Installation-kind actions are excluded from the access preview (`access.go` `previewKind`).
- **Commands need the console client and a human (F).** `reconcilecmds.go:113`.
- **`reconciliation_complete` reopens (F).** It turns a closed, unexplained, current run back to `open` to add lines (`correction.go:281-311`). The display label must not say "complete".
- **Lines and parts of an open run are refused (F).** `/runs/{id}/lines` and `/parts` answer 422 `invalid_stage` for an open run, so lines added while explaining are visible only as `lines` and `categories` on `/runs/{id}` until the run is closed (Q5).
- **"Ready to bill, cost undetermined" is not reachable live (F).** `Readiness` gives `ready` with `cost: undetermined` only for `independent_price`; the production registry refuses every basis but `provider_document` (`LinkedDocumentRunsOnly`). For `provider_document`, `cost` is `determined` exactly when the verdict is `ready` (`read.go:43-86`). The combination is still rendered, and is tested with fixtures.
- **Eviction is not wired (F).** `Evict` has no server caller (design 11.6), so tombstones appear only in fixtures and module tests.

## 3. Scope

### 3.1 In scope (D)

1. **Run list** (`/reconciliation/runs`): live and evicted runs in one id order, verdict as recorded, superseded flag; no readiness on the list.
2. **Run detail** (`/reconciliation/runs/{id}`): document side versus internal side, residual, explained sum and categories; billing readiness and cost status as two separate indicators, including "Ready to bill · cost undetermined"; readiness reasons and notes; live line standing; the recorded verdict, reconciled flag and unchecked count labelled "as recorded"; document link, counted link, billing link (read only), pending void, pool balance; `refusals{void, correction}`; profile version; tombstone.
3. **Sub-reads:** parts, lines with `check_as_recorded`, closes.
4. **Document revisions** (`/reconciliation/documents`): current revision and its runs, superseded runs, pending correction, correction history including closings, correction blockers.
5. **Profile** (`/reconciliation/profile`): active and pending versions, installation-workspace only.
6. **Commands:** open; line add; line check; close; reopen (`reconciliation_complete`); void propose, approve and withdraw; revision correction propose, approve and withdraw; profile propose, approve and withdraw.
7. **Separation:** the Python S06 and the synthetic input review stay reachable and separately labelled.

### 3.2 Out of scope

- A billing link or unlink command (B2; design 11.3). The link is shown read-only.
- Rounding lines (D03), `internal_item` lines (N6), bases other than `provider_document` (11.6), pool balance commands (W-12, W-14).
- Sales, allocation, ERP and parallel-run reconciliation (spec tabs): not connected to any service. Their tabs state so in one sentence and offer no control (`usability.md`).
- Adjustment drafts, `input.confirm_publish` changes and the Python reconciliation itself.
- Owner FIX, native-language approval, production identity.

## 4. Placement and routing (D)

- **Body.** Under a Go service session, S06 renders a new `ReconcileService` panel (`apps/console/src/modules/sources/pages/reconciliation-service/`) instead of `InputReview`, except when the route carries an `objectId` (then `InputReview` renders as today, so existing review links keep working).
- **Tabs.** The catalog tab keys stay. `source` (default) holds the Go runs. `sales`, `allocation`, `erp` and `parallel` each show one sentence: not connected in this service, with the blocking decision (HB-09-D, W-12/W-14, EI-07). No form, filter or button.
- **Selection.** The selected run is `run=<id>` in the hash query, the document is `issuer`, `account`, `document`. These are canonical ids only: no amount, name or customer in the address (spec, "Authorization, editing and navigation"). A changed workspace, user or CSRF token remounts the panel, as `InputReview` does.
- **Separation lines.** The panel header names "Reconciliation service" with a note that the local source and storage check (Python, `service=local`) and the synthetic input review are separate and are not counted here, with a link to each.

## 5. Screen structure and stable item IDs

Item IDs are `S06:recon:<kind>:<name>`; they never change meaning, and the `S06:input:*`, `S06:local:*` and `S06:region:*` items stay unchanged (`screen-review.md`). The panel reports its visible items through `onState`, as the Python panel does.

### 5.1 Header and rights

| ID | Purpose | Behaviour and states |
| --- | --- | --- |
| `S06:recon:region:header` | Title, lead and separation note | Always shown. |
| `S06:recon:field:rights` | What the caller can do, before any content (`usability.md` rule 1) | From the 12a `rights` field: three lines (run and close; add and check lines; propose and approve changes), each "You can" or "You cannot". Unknown when the read failed: "Your rights could not be read; actions are checked when you send." |
| `S06:recon:field:profile` | Active profile version | "Profile v1 · provisional" with scope rule and bases on expansion. Outside the installation workspace (403): "The profile is installation-wide and is not shown in this workspace." |
| `S06:recon:link:separate` | Links to the local check and to the input review | Plain links; no shared count. |
| `S06:recon:state:async` | Live region for outcomes | Polite; announces command outcomes once. |

### 5.2 Run list

| ID | Purpose | Behaviour and states |
| --- | --- | --- |
| `S06:recon:list:runs` | Paged runs (`limit` 25, at most 100) | Columns: Run, Document (issuer · account · document), Revision, Currency, State, Verdict as recorded, Superseded, Changed. Evicted rows show "Removed by retention" and open the tombstone. Count wording "{n} shown of {total}" from `total`; never "all". |
| `S06:recon:state:list-empty` | No runs | "No reconciliation runs in this workspace yet." Not "matched" and not zero. |
| `S06:recon:action:open` | Open a run | Visible only with the run right; otherwise the rights line explains. Form in section 6.1. |

### 5.3 Run detail

| ID | Purpose | Data |
| --- | --- | --- |
| `S06:recon:field:subject` | Run id, basis, issuer, account, document, revision, currency, state, opened, changed | `/runs/{id}` |
| `S06:recon:field:sides` | Document side (`total`) and internal side (`internal`), same currency, side by side | `total`, `internal`, `internal_posted`, `currency` |
| `S06:recon:field:residual` | Residual and explained sum; categories with line counts | `residual`, `explained`, `categories[]` |
| `S06:recon:field:readiness` | Billing readiness indicator | `readiness.verdict`, `readiness.reasons[]` |
| `S06:recon:field:cost` | Cost status indicator, separate from readiness | `readiness.cost`, `readiness.notes[]` |
| `S06:recon:field:line-standing` | Live line standing | `line_standing` |
| `S06:recon:field:recorded` | Recorded verdict, reconciled flag and unchecked count, labelled "as recorded" | `recorded{verdict, reconciled, unchecked}` |
| `S06:recon:field:links` | Document link, counted link, billing link (read only), pool balance | `document_link`, `counted_link`, `billing_link`, `pool_balance` |
| `S06:recon:field:refusals` | Why a void or a correction would be refused now | `refusals.void[]`, `refusals.correction[]` |
| `S06:recon:field:pending-void` | Pending void with proposer and time | `pending_void` |
| `S06:recon:list:parts` | Parts page | `/runs/{id}/parts` |
| `S06:recon:list:lines` | Lines page with the recorded check | `/runs/{id}/lines` |
| `S06:recon:list:closes` | Close history | `/runs/{id}/closes` |
| `S06:recon:state:tombstone` | Evicted run | `tombstone` |
| `S06:recon:action:line-add`, `:line-check`, `:close`, `:reopen` | Single-person commands | section 6.1 |
| `S06:recon:action:void-propose`, `:void-approve`, `:void-withdraw` | Two-person void | section 6.2 |

### 5.4 Document revisions and profile

| ID | Purpose | Data |
| --- | --- | --- |
| `S06:recon:field:document-current` | Current revision and its runs with the recorded verdict | `current_revision`, `current_runs[]` |
| `S06:recon:list:superseded` | Superseded runs | `superseded{total, runs}` |
| `S06:recon:field:correction-pending` | Pending correction | `pending_correction` |
| `S06:recon:list:corrections` | Correction history with closings | `corrections[]` |
| `S06:recon:list:correction-blockers` | Runs that would make a correction refuse, with revision and reasons | `correction_blockers{total, runs}` |
| `S06:recon:action:correction-propose`, `:correction-approve`, `:correction-withdraw` | Two-person correction | section 6.2 |
| `S06:recon:field:profile-active`, `:profile-pending` | Active and pending profile | `/profile` |
| `S06:recon:action:profile-propose`, `:profile-approve`, `:profile-withdraw` | Two-person profile change | section 6.2 |

### 5.5 States (every read)

| ID | State | Display |
| --- | --- | --- |
| `S06:recon:state:loading` | Reading | "Reading reconciliation runs…" in a status region; previous data is not shown as current. |
| `S06:recon:state:failed` | 503 `dependency_unavailable` or a network failure | "The reconciliation service is not answering. Nothing was changed." Request id; Retry. A stopped registry (`Failed()`) reads the same; the screen does not guess the cause. |
| `S06:recon:state:retry` | Retry after failure | Retry re-reads only the failed read; selection is kept only if the id is still listed. |
| `S06:recon:state:permission` | 403 `permission_denied` | "You do not hold a reconciliation right in this workspace." No count, no run id, no cached rows. CSRF 403 asks to sign in again. |
| `S06:recon:state:not-found` | 404 `unsupported_command` for a run or document | "This run is not available." Identical for a missing id and another workspace's id; never "does not exist". Selection is cleared. |
| `S06:recon:state:not-closed` | 422 `invalid_stage` on parts or lines | "Parts and lines are listed after the run is closed." The categories on the run stay visible. |
| `S06:recon:state:tombstone` | `evicted: true` | "Removed by retention. The recorded facts are kept; there is no live readiness." Shows the tombstone fields as recorded, no actions. |
| `S06:recon:state:session` | 401 | Sign-in prompt; unsent rationales are discarded with a notice. |

## 6. Commands

All commands go through the shared `CommandPanel` (`shared/preservation/CommandPanel.tsx`) with a rationale, step-up and an idempotency key per attempt. `expected_revision` comes from the 12a `revision` field read immediately before the confirmation; a `revision_conflict` keeps the panel open and asks to confirm again after a fresh read (precedent: HYB-191 deviation 1).

### 6.1 Single-person (`run_reconciliation`, `explain_differences`)

| Command | Fields | Shown where | Before sending | After a refusal |
| --- | --- | --- | --- | --- |
| `reconciliation_open` | `run` (generated `rc-` + random, editable), `issuer`, `account`, `document`, `revision`, `currency`, `period` (typed; Q3) | List | States "Opens and computes the internal side now, within `reconcile_sync_rows`." | `invalid_stage` lists its causes with their codes (on-premises, document not eligible, input superseded, inputs unavailable, manifest over the cap, scope undetermined, revision below known). Success with `internal=pending` shows `internal_refusal` from the allowlist, worded per section 7. |
| `reconciliation_line_add` | `line`, `category` (no rounding), `amount`, `currency`, `item` (document line record id; Q5), `evidence`; `item_type` fixed `document_line` | Open run | "A person adding a line does not check it; the server compares it." | `invalid_stage` causes (not open, superseded, currency, item on another line). |
| `reconciliation_line_check` | `line` | Line row | "The server compares this line with the current document record." | `invalid_stage` causes (line missing, mismatch, record missing, not verified, input superseded, inputs unavailable). The detail is re-read, and `line_standing` is shown. |
| `reconciliation_close` | none | Open run | "Closing freezes the lines and records a verdict." | Re-read; readiness reasons shown. |
| `reconciliation_complete` | none | Closed, unexplained run | Label "Reopen to add lines". "Parts stay frozen; this close stays in the history." | Re-read. |

### 6.2 Two-person (`approve_reconciliation_changes`)

| Flow | Propose shown | Approve shown | Withdraw shown |
| --- | --- | --- | --- |
| Void (`reason` = `operator`) | On a run with an empty `refusals.void`; otherwise the first reason is shown in place of the button (`aria-disabled`, focusable, `aria-describedby`) | To a holder of the right who is not `pending_void.proposer`; the proposer sees "You proposed this; another person must approve." | To the proposer only |
| Revision correction (`from` = current revision, `to`) | On the document view; `to` is validated against `correction_blockers` before sending | As above with `pending_correction.proposer` | Proposer only |
| Profile (`base` and `bases`, or `version`) | Installation workspace only | As above with `pending.proposer` | Proposer only |

- **Lost right.** An approval answering 200 `closed` with `reason: requester_lost_right` shows "The proposer no longer holds the right, so the proposal was closed. Nothing was voided." (respectively corrected, changed). It is not shown as an approval.
- **Stale.** `approval_stale` shows "The proposal changed since you read it" and re-reads.
- **Self-approval.** `self_approval_denied` is not reachable through the screen, but is worded in case.

## 7. Refusal and reason explanations from the reads (D)

Commands answer bare codes (design 11.3 B1). The screen explains with the live reads, re-read after every refusal, and never claims that the explanation names the cause the server met when several apply; it shows the first reason, which is the one the command checks first (11c `Refusals`).

| Code | Source | EN | KO | AR |
| --- | --- | --- | --- | --- |
| `not_closed` | readiness | Not closed yet | 아직 종료되지 않음 | لم يُغلق بعد |
| `unexplained_residual` | readiness | Residual not fully explained | 차액이 모두 설명되지 않음 | الفرق المتبقي غير مفسَّر بالكامل |
| `superseded` | readiness | Superseded by a newer document revision (permanent) | 새 문서 개정으로 대체됨(영구) | استُبدل بنسخة أحدث من المستند (دائم) |
| `input_superseded` | readiness | Input replaced by a newer manifest (permanent) | 새 매니페스트로 입력이 대체됨(영구) | استُبدل الإدخال ببيان أحدث (دائم) |
| `inputs_unavailable` | readiness, line standing | Inputs cannot be read now (temporary; rechecked on every read) | 지금 입력을 읽을 수 없음(일시적, 조회할 때마다 다시 확인) | تعذّرت قراءة المدخلات الآن (مؤقت؛ يُعاد التحقق عند كل قراءة) |
| `counted_conflict` | readiness | Counted runs conflict | 집계 대상 실행이 충돌함 | تعارض في التشغيلات المحتسبة |
| `lines_unchecked` | readiness, line standing | Some lines are not checked by the server | 서버가 대조하지 않은 항목이 있음 | بعض البنود لم يطابقها الخادم |
| `line_evidence_superseded` | readiness, line standing | A checked line no longer matches its document record | 대조된 항목이 문서 레코드와 더 이상 일치하지 않음 | بند مطابَق لم يعد يطابق سجل المستند |
| `sum_outside_profile` | readiness | A sum is outside the profile's precision | 합계가 프로필 정밀도를 벗어남 | مجموع خارج دقة الملف |
| `scope_undetermined` | readiness | The active profile cannot scope this run | 현재 프로필로 범위를 정할 수 없음 | لا يمكن للملف النشط تحديد نطاق هذا التشغيل |
| `voided` | readiness, refusals | Voided | 무효 처리됨 | مُبطَل |
| `internal_zero` | notes | Internal side is exactly 0 | 내부 측 금액이 정확히 0 | الجانب الداخلي يساوي 0 تمامًا |
| `sealed_bundle` | refusals | Cited by a sealed evidence bundle | 봉인된 근거 묶음이 인용함 | مُستشهَد به في حزمة أدلة مختومة |
| `cited_by_sealed_bundle` | refusals | Its document or billing record is cited by a sealed bundle | 문서 또는 청구 기록이 봉인된 묶음에 인용됨 | سجل المستند أو الفوترة مُستشهَد به في حزمة مختومة |
| `billing_linked` | refusals | Linked to billing | 청구에 연결됨 | مرتبط بالفوترة |
| `pool_balanced` | refusals | Balanced against a shared pool | 공유 풀과 대사됨 | مُطابَق مع مجمّع مشترك |
| `run_open` | correction refusals | Run still open | 실행이 아직 열려 있음 | التشغيل لا يزال مفتوحًا |
| `superseded` (correction) | correction refusals, blockers | Blocks a correction only to a revision below r{revision} | r{revision}보다 낮은 개정으로 정정할 때만 차단 | يمنع التصحيح فقط إلى نسخة أدنى من r{revision} |
| `evicted` | blockers | Removed by retention; blocks a correction below its revision | 보존 기한으로 제거됨 · 해당 개정 아래로 정정 차단 | أُزيل بموجب الاحتفاظ؛ يمنع التصحيح إلى ما دون نسخته |
| `inputs_unavailable` | refusals | Could not check the sealed bundles now (temporary) | 봉인 묶음을 지금 확인할 수 없음(일시적) | تعذّر التحقق من الحزم المختومة الآن (مؤقت) |
| unknown code | any | Reason not recognised ({code}) | 알 수 없는 사유({code}) | سبب غير معروف ({code}) |

- Every reason shows its code beside it (glossary convention for S03, S04 and S05).
- `refusals` empty: "No block is recorded now; the server rechecks when you send." Never "will succeed".
- A linked run that is not ready (`billing_link` present and verdict `not_ready`) shows: "Linked to billing and not ready now: charge approvals for this customer and period are refused until it is ready again." (design 11.10, the B2 residual).

## 8. Indicators and copy

### 8.1 The two indicators (D)

Two separate labelled values, each with words and weight, never colour alone and no coloured border (`service-screen-style.md`, `usability.md`):

| `verdict` | `cost` | Billing readiness | Cost status | Combined sentence |
| --- | --- | --- | --- | --- |
| `ready` | `determined` | Ready to bill | Determined | Ready to bill · internal cost determined |
| `ready` | `undetermined` | Ready to bill | Undetermined | Ready to bill · internal cost undetermined |
| `not_ready` | `undetermined` | Not ready | Undetermined | Not ready · internal cost undetermined |
| other | other | Not recognised ({value}) | Not recognised ({value}) | — |

- Temporary reasons (`inputs_unavailable`) are grouped under "Temporary — rechecked on every read" and permanent ones (`superseded`, `input_superseded`, `voided`) under "Permanent"; the rest under "To resolve".
- The recorded values sit in a separate block headed "As recorded at the last close", never next to the live indicator without that heading. `recorded.reconciled` is never shown alone (design 11.5).

### 8.2 Core labels (AI draft; TW review pending)

| Concept | EN | KO | AR | Source |
| --- | --- | --- | --- | --- |
| Panel title | Reconciliation service | 대사 서비스 | خدمة المطابقة | service-ia S06 (대사 / المطابقة) |
| Lead | Compares one provider document revision with the counted internal cost of the same issuer, account, period and currency. | 공급자 문서 개정 하나를 같은 발행자·계정·기간·통화의 집계 대상 내부 원가와 비교합니다. | يقارن نسخة واحدة من مستند المزوّد بالتكلفة الداخلية المحتسبة لنفس المُصدِر والحساب والفترة والعملة. | design 2, profile `same_issuer_account_period_currency` |
| Run | Run | 실행 | التشغيل | glossary normalization-run |
| Document side / Internal side | Document side / Internal side | 문서 측 / 내부 측 | جانب المستند / الجانب الداخلي | design step 12 |
| Residual | Residual | 차액 | الفرق المتبقي | S06 spec "difference" |
| Explained | Explained | 설명된 금액 | المبلغ المفسَّر | design 1 |
| Billing readiness | Billing readiness | 청구 준비 상태 | جاهزية الفوترة | terminology guide `billing.operations` (청구 / الفوترة) |
| Cost status | Internal cost status | 내부 원가 상태 | حالة التكلفة الداخلية | glossary 원가 (B01); Q7 |
| As recorded | as recorded | 기록 당시 | كما سُجِّل | design 11.5 |
| Profile | Reconciliation profile v{n} (provisional) | 대사 프로필 v{n}(임시) | ملف المطابقة الإصدار {n} (مؤقت) | profile read |
| Void | Void the run | 실행 무효 처리 | إبطال التشغيل | Q7 (AR إبطال is also grant revocation) |
| Revision correction | Correct the document revision | 문서 개정 정정 | تصحيح نسخة المستند | design step 3; glossary نسخة for revisions |
| Reopen | Reopen to add lines | 항목 추가를 위해 다시 열기 | إعادة الفتح لإضافة بنود | `Complete` reopens (F) |
| Check line | Check against the document | 문서와 대조 | المطابقة مع المستند | design step 6 |
| Separate sources | The local source and storage check and the synthetic input review are separate and are not counted here. | 로컬 원본·저장 대사와 합성 입력 데이터 확인은 별도이며 여기에 합산되지 않습니다. | فحص المصدر والتخزين المحلي ومراجعة بيانات الإدخال الاصطناعية منفصلان ولا يُحتسبان هنا. | design step 12 "Separation" |
| Synthetic label | Synthetic sample data | 합성 샘플 데이터 | بيانات نموذجية اصطناعية | glossary S06 input review |

- Identifiers, codes, digests, currencies, amounts and dates are `<bdi dir="ltr">`; Korean uses keep-all; Arabic uses نسخة for revisions (glossary S06 input review).
- Amounts are the decimal strings from the reads, shown with the ISO currency beside them; no client arithmetic, no FX, no cross-currency sum.
- New glossary section "S06 reconciliation service (HYB-193 step 12)" lists these rows as AI drafts with open questions, as the S03, S04 and S05 sections do.

## 9. Data binding and server additions

### 9.1 12a server additions (D; public contract; needs tenant and contract review)

| Addition | Why | Shape |
| --- | --- | --- |
| `revision` on `/runs`, `/runs/{id}`, `/documents`, `/profile` | Commands need `expected_revision`; no reconcile read gives it (F) | `s.Revision()` under the same read lock, as `intakelist.go:76` |
| `rights` on `/runs` | `usability.md` rule 1; installation actions are not previewable (F) | `{"run": bool, "explain": bool, "approve": bool}` for the session actor, decided in the session workspace; one unavailable decision fails the read with 503, as P02 (HYB-310) |
| Optional: drop `billing_link.bundles_as_recorded` | 11c carry-forward; the screen shows only `sealed_as_recorded` | Root decides before 11c merges (Q2) |

### 9.2 Field binding (F reads; D display)

| Read field | Shown as | Never |
| --- | --- | --- |
| `runs[].verdict_as_recorded` | "Verdict as recorded" | Not readiness; not "reconciled" |
| `runs[].superseded` | "Superseded" | Not a failure |
| `runs[].evicted` | "Removed by retention" | Not deleted from the journal |
| `total`, `internal`, `currency` | Document side, internal side | No sum with other currencies |
| `internal_posted` false | "Internal side not computed yet" | Not 0 |
| `explained`, `residual`, `categories` | Explained, residual, categories | Residual 0 is not "ready" |
| `readiness.verdict/reasons/cost/notes` | The two indicators and reasons | Not "approved", "billed" or "issued" |
| `line_standing` | Line standing (`lines_current`, `lines_unchecked`, `line_evidence_superseded`, `inputs_unavailable`, `not_applicable`) | Not a person's check |
| `recorded{verdict, reconciled, unchecked}` | "As recorded at the last close" block | Never alone |
| `document_link` | Period, manifest, artifact, extracted, lines count | Not the document itself |
| `counted_link` | Counted runs, rows, digest | Not a financial approval |
| `billing_link` | Customer, period, artifact, sealed as recorded, linked | No link or unlink action |
| `pending_void` | Reason, state, proposer, proposed | — |
| `pool_balance` | Kind, pool, version, total, allocated, residual | Not reachable live (W-12) |
| `refusals.void/correction` | Section 7 | Not a guarantee |
| `profile` (run) | "Opened under profile v{n}" | Not the active profile |
| `parts[]` | Part, amount, currency, kind, source | — |
| `lines[]`, `check_as_recorded` | Line, category, amount, item, evidence, recorded check | Recorded check is not current standing |
| `closes[]` | Close time, verdict as recorded, lines, explained, residual | — |
| `documents` fields | Section 5.4 | — |
| `profile.active/pending` | Version, name, scope rule, bases, provisional, proposer | — |
| `tombstone.*` | All facts "as recorded"; `evicted_at` | No readiness |

### 9.3 What the screen must never claim

- That a run is reconciled, ready or billable from a recorded value or from the list.
- That cost is determined unless `readiness.cost` is `determined`.
- That "ready to bill" means approved, billed, issued, paid or priced correctly; reconciliation does not certify supplier prices or tax (spec, cutover section).
- That a residual of 0, an empty list or a missing value is a matched zero.
- That `inputs_unavailable` is a failure or a supersession.
- That a person checked a line; checks are server comparisons.
- That a void or correction will succeed because no block is listed.
- That the profile is final; it is provisional (HB-09-D).
- That the Python check or the input review is part of this reconciliation.
- That any screen state is owner-accepted.
- That "ready to bill · cost undetermined" was observed live (section 2.3).

## 10. Files

### 10.1 New (D)

`apps/console/src/modules/sources/pages/reconciliation-service/`:
- `api.ts` (typed read clients and strict parsers), `model.ts` (indicator, reason grouping, action availability), `copy.ts` (EN/KO/AR), `Screen.tsx` (panel, tabs, rights, profile strip), `Runs.tsx` (list), `RunDetail.tsx` (sides, indicators, recorded, links, refusals), `RunRecords.tsx` (parts, lines, closes), `Documents.tsx` (revisions and corrections), `Profile.tsx`, `Commands.tsx` (panel wiring and describe functions), `reconcile.css`;
- tests: `model.test.ts`, `api.test.ts`, `copy.test.ts`, `indicators-render.test.tsx`, `detail-render.test.tsx`, `actions-render.test.tsx`;
- `apps/console/tools/reconcile-service-qa.mjs` (rendered flow).

### 10.2 Changed

- `apps/console/src/app/App.tsx`: choose `ReconcileService` for an S06 session route without `objectId`; header label.
- `apps/console/package.json`: add the new tests to `test`.
- `apps/console/src/modules/sources/screens.json`: no change to tab keys (A: none needed).
- 12a server: `apps/api/server/reconcileread.go`, `reconcilerecords.go`, OpenAPI read descriptions, tests (`reconcilerecords_test.go`), and Q4's sample seed if chosen.
- `docs/ui/terminology/product-glossary.md` (new section), `docs/ui/screen-binding-register.md` (S06 rows), `docs/features/HYB-193/design.md` (step 12 implementation record), `docs/features/HYB-193/step12-visual-spec.md` (ui-designer result, recorded by root).

No file is expected above 1,500 lines; `copy.ts` is the largest (~400).

## 11. Tests

### 11.1 Component and model (node `--test` via `tsx`)

- Parsers refuse missing or mistyped fields and unknown shapes; a tombstone body parses only with `evicted: true`.
- Indicator table of section 8.1, all four rows plus unknown values; "Ready to bill · internal cost undetermined" renders both words and never a single merged status.
- Reason grouping: `inputs_unavailable` temporary, `superseded`/`input_superseded`/`voided` permanent; unknown codes shown with the code.
- Recorded block never renders without its heading; `recorded.reconciled` true with `not_ready` shows both, the live one first.
- Action availability: run, explain and approve rights; proposer sees no Approve and sees the reason; non-proposer sees no Withdraw; a non-empty `refusals.void` replaces Propose with the reason (`aria-disabled`, focusable, described).
- Correction `to` validation against `correction_blockers` with the "below r{revision}" wording.
- Lost-right closing renders as closed, not approved; `approval_stale` and `revision_conflict` keep the panel.
- States: loading, empty, failed with retry, permission, not found (identical text for both causes), not closed (422), tombstone, session lost.
- Late responses: a slow read for run A arriving after run B is selected is dropped (`hb-react-screens`).
- No colour-only state: the indicator markup carries text; CSS audit by the colour QA below.

### 11.2 Server (12a)

- `revision` present and equal to `s.Revision()` on the four reads; `rights` per seeded user (`sample-admin` all three, `sample-admin-3` none, read refused for a member); one unavailable decision answers 503; another workspace's ids still answer the byte-identical 404.
- OpenAPI `x-reads` descriptions updated; `x-additive` kept.

### 11.3 Rendered (`hb-screen-regression`)

- `views-qa.mjs --screens S06` against `hb-api --seed sample` on 8850 and Vite on 8851 with the temporary config: 320 (en, ko, ar), 390 (en, ko, ar), 1440 (en, ko, ar); overflow, clipping, contrast, computed coloured borders.
- `reconcile-service-qa.mjs` (new): with populated synthetic data (Q4), open a run, add a line, close, read `lines_unchecked`, check the line, read ready; propose a void as `sample-admin`, see Approve hidden with the reason, approve as `sample-admin-2`; a correction proposal refused with the blocker shown; the profile visible in the installation workspace; refusals re-read and explained; keyboard order, focus return after dialogs, live-region announcements.
- `colour-qa.mjs` and `accessibility-qa.mjs` on the new panel.
- Existing suites that touch S06 keep passing: `planning-qa.mjs` (S06 preview), `reconciliation-qa.mjs` (Python, mocked), and the input review model test.

## 12. Review plan

1. **Root decisions** on Q1–Q8 (section 14).
2. **External references (`service-screen-style.md`).** Root consults and records, before the visual proposal, at least two professional reconciliation workbenches or official design guides (candidates, not yet read: SAP Fiori design guidelines for object pages and status indicators; Oracle Fusion Cash Management reconciliation documentation; GOV.UK Design System summary list and task list; UAE Design System content and tables). Not consulted in this round.
3. **ui-designer visual proposal** before any 12a console code: supply the 24 current captures, this plan, the references and the mandatory constraints; root records the result in `step12-visual-spec.md`.
4. **Technical-writing review** (separate, read-only) of section 7 and 8 copy before 12a merges.
5. **Change review** of 12a (tenant and public contract), 12b and 12c (security for two-person flows).
6. **ui-designer rendered review** comparing the final renders with the proposal; fixes recorded.
7. **Owner screen verification** of the declared scope; `Confirm screen review` remains the owner's.

## 13. Proposed split (about 2,600 lines with tests)

| Part | Content | Estimate | Review |
| --- | --- | --- | --- |
| 12a | Server `revision` and `rights` (and Q4 seed if chosen); api, model, copy for reads; panel, tabs, rights line, profile strip, run list, run detail with both indicators, recorded block, links, refusals, sub-reads, tombstone and all states; App wiring; glossary section; tests | ~950 | tenant and public contract; ui-designer before code |
| 12b | Open, line add, line check, close, reopen; revision source before sending; refusal explanations; rendered flow for these | ~800 | change review |
| 12c | Documents view; void, correction and profile two-person flows; lost-right and stale handling; rendered two-person flow; ui-designer rendered review fixes | ~850 | security change review; ui-designer rendered review |

## 14. Open questions

- **Q1 (revision and rights).** Add `revision` and `rights` to the reconciliation reads in 12a (section 9.1), or source the revision another way? Without them the screen cannot send a command or state the caller's rights.
- **Q2 (`bundles_as_recorded`).** Drop it from `/runs/{id}` before 11c merges? The screen does not need bundle ids.
- **Q3 (choosing a document).** No reconcile read lists documents eligible for a run. Typed fields (HYB-191 precedent) or a new read of document-namespace subjects?
- **Q4 (populated sample data).** No console path creates a document-namespace subject, so no run can be rendered from the sample API. Add a synthetic `seedReconcileSample` (labelled synthetic), or verify populated states only with a removable test harness (HYB-191 precedent)? The owner's screen verification needs one of them.
- **Q5 (lines while open).** Lines and parts of an open run answer 422. Keep (show category sums only while explaining) or let the reads list them for open runs?
- **Q6 (input review placement).** Keep `InputReview` on `#/reconciliation/<review-id>` and put the Go panel on the bare route (section 4)?
- **Q7 (terms).** KO 원가 against 비용 for internal cost; AR إبطال for void, which M01 uses for grant revocation; KO 차액 against 잔액 for residual.
- **Q8 (B2 owner question, unchanged).** The billing dead end of a linked run that turns not ready; the screen only states it.

## 15. Not done in this round

- No product code, no glossary or register edit, no commit.
- No external reference consulted; no ui-designer or TW review invoked.
- The Python reconciliation service was not started, so only its unavailable state was captured.
- No populated Go run was rendered (section 2.2).

## Step 12a implementation

Implemented on 2026-12-03 in `/private/tmp/hyb19312` (branch `feat/HYB-193-step12-s06`, base `8d484203`), following `step12-visual-spec.md` and the root's provisional decisions. Nothing is committed. Copy is an AI draft awaiting TW review; no owner review is implied.

### Server (public contract; review pending)

- **`server_revision`** on `/reconciliation/runs`, `/runs/{id}` (live and tombstone), `/documents` and `/profile`, equal to `s.Revision()` under the read lock. **Deviation:** the plan named it `revision`, but `revision` is already the document revision on the run and the list rows.
- **`rights`** `{run, explain, approve}` on `/reconciliation/runs`, decided for the session actor in the session workspace for each of the three installation actions; `authority_unavailable` from any one decision fails the read (`reconcileRights`, `reconcileread.go`). OpenAPI read descriptions name both fields.
- `bundles_as_recorded` is kept; Q2 was not decided.
- **Sample seed** (`reconcileseed.go`). It runs inside the existing `input-review` seed step, so the seed step count is unchanged. It is gated by the new `Config.ReconcileSample`, which `hb-api` sets when `--seed sample`, so tests that use the sample seed see no runs unless they ask. It registers a second synthetic counted scope, `sample-acct-02` (normalize run `sample-recon-cost-02`, 8.00 USD, no capture binding), and synthetic document-namespace intake records. It opens five runs through the module:

| Run | State | Readiness |
| --- | --- | --- |
| `sample-recon-ready` | closed, checked | ready · cost determined |
| `sample-recon-gap` | closed, unexplained | `unexplained_residual` |
| `sample-recon-superseded` | closed, checked, revision 1 below revision 2 | `superseded`, `input_superseded`, `line_evidence_superseded` |
| `sample-recon-open` | open, revision 2 | `not_closed` |
| `sample-recon-temporary` | closed, checked, in `sample-acct-02`, original marked unavailable | `inputs_unavailable` only (temporary) |

  The seed is skipped when runs already exist or `sample-recon-doc-ready` is registered, so a restart on the same data directory starts. **Not seeded:** an evicted run. `Evict` has no server caller (`TestReconcileEvictionHasNoServerCaller`), so the tombstone is fixture-only. As before, synthetic intake originals are not preserved across a restart, so after a restart every seeded run reads `inputs_unavailable`.

### Console (`apps/console/src/modules/sources/pages/reconciliation-service/`)

- With a Go session, the bare `#/reconciliation` route renders `ReconcileService`. `#/reconciliation/<id>` still renders the input review, and `?service=local` still renders the Python check (`App.tsx`). The S06 catalog tabs get their spec labels, including "ERP reconciliation" (`ScreenTabLabel.tsx`); this also changes the signed-out preview tab labels.
- **Panel spine:** title with the synthetic tag, lead, the rights block (or the unknown-rights sentence), a sentence that commands are not offered yet, links to the local check and to the sample input review, the profile line, a polite live region, and contents buttons.
- **Tabs:** sales, allocation, ERP and parallel each show one sentence and no control.
- **Run list:** columns Run, Document, Revision, Currency, State, Verdict as recorded, Superseded, Changed, with the "{n} shown of {total}" count and paging. It shows no readiness.
- **Run detail:** subject; Current standing (two 20px/600 indicators, the combined sentence, reasons grouped Permanent, To resolve, Temporary, then Notes, each with its code, and the line standing); Amounts ("Internal side not computed yet" instead of 0, and categories); As recorded at the last close; Void and correction (read-only `refusals` with the "only below r{n}" correction wording, and the pending void); Links (document, counted, billing read-only with the B2 sentence, pool). The tombstone shows recorded facts only.
- **Run records:** lines with "Check as recorded", parts and closes. An open run shows the not-closed sentence instead of lines and parts.
- **Profile:** active and pending versions; outside the installation workspace, only the refusal sentence.
- **Layout (D1):** container queries split the view 2fr/3fr with a sticky detail at 1100 px and above, and use step mode with "Back to runs" below that. Selection is `run=` in the hash.
- **States:** loading, failed with request id, code and retry, permission, session, not found, not closed, tombstone and empty.

### Deviations

- No Actions section; commands belong to 12b and 12c. A sentence states that commands are not offered yet.
- No document revisions section; that is 12c, so the contents list holds Runs, Run records and Profile.
- `server_revision`, as described above.
- The input-review link goes to the sample id `sample-input-review`, because no review list exists.
- At 1440 the run table inside the 2fr column scrolls horizontally after the Document column.
- In the sticky detail pane, the Void and correction and Links sections are below the fold of a full-page screenshot; they are reached by scrolling the pane.
- `server.go`: gofmt realigned the `Config` struct fields after the new field was added.

### Validation (2026-12-03, macOS arm64, Go 1.26.4, Node 25.9.0)

| Check | Result |
| --- | --- |
| `go build ./apps/api/...`, `go vet ./apps/api/... ./modules/reconcile/`, gofmt | PASS |
| `go test ./modules/reconcile/ ./modules/intake/ ./modules/normalize/` | PASS |
| `go test ./apps/api/server/ -run 'Reconcil\|TestOpenAPI\|TestSourceRules\|TestResultAuthorityReadSnapshotsAreUnchanged\|TestTheCandidateBasisPrintIsUnchanged\|TestTheRightsFollow\|Seed\|Sample\|Intake\|Normaliz\|InputReview'` | PASS (the full server suite was not run) |
| `go test ./apps/api/cmd/hb-api/` | PASS, after the restart fix |
| New server tests: one run per state, seed off by default, `server_revision` and rights (admin, admin2, admin3 refused, member refused), rights follow a revoked grant, the seed survives a restart | PASS |
| Pins: `reconcilecompat_test.go` unchanged; result-authority snapshots and the candidate basis print unchanged | PASS |
| Console `tsc --noEmit` | PASS |
| `npm test` (23 new tests in `model.test.ts` and `render.test.tsx`) | 1727 tests: 1722 pass, 5 skipped, 0 fail |
| `vite build` (temporary config, cache in the scratchpad) and `tools/verify-build.mjs` | PASS (440 hashes) |
| Rendered QA (`hb-api --seed sample` on 8850, Vite on 8851, Playwright 1.59.1, Chromium headless shell 1243): EN/KO/AR at 1440 and 390 and EN at 1280 and 1024 | 261 checks, 0 failed, 46 screenshots |

Rendered checks covered: no page overflow; borders only `--border-row` or `--border-control`, no side over 1 px, radius 0, no shadow; codes and amounts as LTR `bdi`; both indicators at 20px/600 in body colour; the recorded heading and list in one section; split mode at 1440 and step mode at 1280, 1024 and 390; the "ERP reconciliation" tab; the not-closed, ERP-tab, not-found and permission (`sample-admin-3`) states; and, with Playwright route fixtures, ready to bill · cost undetermined (EN/KO/AR), the tombstone and a 503 failure.

### UNVERIFIED

- The session-expired state renders only in a component test.
- `aria-describedby` on action rows does not apply; there are no actions yet.
- Keyboard round trip and focus return were not exercised in the browser.
- No screen reader was used.
- The full `./apps/api` suite was not run, so tests outside the targeted pattern may change.
- No TW, ui-designer rendered or owner review has taken place.
- Windows, Linux and other browsers are not tested.

### Step 12a rendered review fixes

The ui-designer rendered review returned CHANGES REQUIRED, and the change review approved with notes. Fixed on 2026-12-03, console files only; no Go file was changed in this round.

- **1, overlap at 390 (blocking).** Cause: the global `td { height: var(--ui-row-h) }` (`shared/styles.css:674`). When a stacked cell became `display: block`, that fixed height held, so each value overflowed into the next cell's label. The global `th` (`position: sticky`, fixed height) and `table { white-space: nowrap }` also applied. Stacked cells now have `height` and `block-size` auto; `th` is static; the table uses normal white space. The run button is inline-flex with margin 0. New QA check: no intersecting sibling cell boxes and no cell with `scrollHeight` above `clientHeight`.
- **2.** `.rs-pane` is no longer sticky and has no `max-block-size` or `overflow-y`. In split mode it keeps the 24px start padding and the 1px `--border-row` start border. Selecting a run focuses the detail h3 and scrolls it into view (`block: start`).
- **3, 4.** With no run open, the list is full width with "Choose a run…" under the count and no pane.
  - With a run open at 1100px and above, the table compacts to two columns. Run shows the ID, then state and "Superseded", then "Verdict as recorded: words `code`" in muted 14/400. Document shows the three mono lines plus "r1 · USD". Changed is dropped.
  - Full width and step mode use six columns, with Revision and Currency merged into Document and a `nowrap` Changed date.
- **5.** The run ID button is styled as a link: no border, underline, mono 14, `--text-body`, a 44px target from 12px block padding. In the selected row it is weight 600 on the `--surface-hover` fill.
- **6.** The contents nav is labelled by "On this page" (14/600) and holds inline underlined link buttons, with a 24px gap and 10px block padding.
- **7.** Rights show a "You can" group (14/600 heading; three columns at 880px and above), and a "You cannot" group only when it is non-empty.
- **8, 9.** The detail head code is 20/600. Headings now compute h3 18/600, h4 16/600 and h5 14/600. `.planning-main h3` (15px, `planning.css:128`) had been winning on source order; the selectors are now prefixed with `.planning-main`.
- **10.** Amounts use two columns, and four in step mode for container widths 720–1099px.
- **11, 12.** "Check as recorded" is two `nowrap` lines.
  - Evidence codes break only after `:`, using nowrap segments and `<wbr>`.
  - `.rs-code` is `nowrap`; `.rs-code-long` (break anywhere) is used only for digests and counted sources.
  - The profile grid is `minmax(0,2fr) minmax(16rem,1fr)` at 880px and above.
  - The subject line uses one `bdi` per code and breaks only between ` · ` separators.
- **13.** In the meta line, each label/value pair is `nowrap`. The separator now sits outside the `nowrap` span; the first attempt overflowed the page by up to 551px, which the QA caught.
- **14.** Category cells carry `data-label`.
- **15.** An empty Explained value reads "No explanation lines yet" [TW]. Values that are not computed are regular 16px muted text, not italic.
- **16.** Run-record empty states are one plain sentence under the h3, with no box and no sub-heading. An open run still shows its close history when it has one. The tombstone records read "Records were removed by retention." [TW]. `.rs-state` boxes remain only for failure, permission and not found; not-closed is a plain sentence.
- **17.** Tombstone: "No customer recorded" [TW]; the digest is a long mono `bdi`; the removal time is in the head notice ("Removed by retention on {time}…") and not in the As recorded list.
- **18, 19.** "Try again" has a 16px top margin. Links group headings (h5) are 16/600 with a 16px top margin.
- **N1.** `linkedNotReady` now reads "…charge approvals for this customer and period are refused while it is not ready; a permanent reason cannot be cleared yet (owner decision pending)." It is drafted in EN/KO/AR and tested.
- **Server tests left for 12b.** Root's full Go suite was running in this worktree, so these were not added:
  - a reconcile command whose `expected_revision` is taken from a read's `server_revision`;
  - the `rights` path where `authority_unavailable` gives 503.

**Validation (2026-12-03):**

| Check | Result |
| --- | --- |
| Console `tsc --noEmit` | PASS |
| `npm test` (26 tests in the panel's own files) | 1730 tests: 1725 pass, 5 skipped, 0 fail |
| `vite build` (temporary config, cache in the scratchpad) and `tools/verify-build.mjs` | PASS (440 hashes) |
| Rendered QA against `hb-api --seed sample` on 8850 and Vite on 8851: EN/KO/AR at 1440 and 390, EN at 1280 and 1024, plus fixtures | 640 checks, 0 failed, 46 screenshots |

Besides the checks from the first round, the rendered QA now checks:
- cell overlap;
- that the pane has no nested scroll, plus its split padding and border;
- no table scroll at 1024px and wider;
- run-ID style, size and target, and the selected weight;
- h3, h4, h5 and head-code sizes;
- the number of list and amount columns;
- the no-run layout;
- the rights groups;
- no state box on live and tombstone views;
- the retry margin;
- that pending text is not italic;
- the contents links.

**Still UNVERIFIED:** keyboard and focus behaviour in a browser, a screen reader, the TW review of the [TW] strings, the ui-designer re-review, and owner review.

## Step 12b implementation

Implemented on 2026-12-03 in `/private/tmp/hyb19312b` (branch `feat/HYB-193-step12b-commands`, base `b824d946`), as local `wip(HYB-193)` commits that are not pushed. No server production code changed. Copy marked [TW] is an AI draft awaiting TW review, and no owner review is implied.

### Preparatory split (change-review note N2)

`App.tsx` went from 1,493 to 1,126 lines, with no behaviour change:
- `live-screens.ts` (`liveScreens`) holds the live-screen selection flags.
- `ScreenBody.tsx` holds the screen body selection.
- `review-context.ts` (`producerContext`) holds the review producer table.

`live-screens.test.ts` pins the S06 choice between the service panel, the input review and the local check, plus the reconciliation producer. The JSON key order of the review context is unchanged.

### Commands (single-person only)

| Command | Where | Shown when | Sent |
| --- | --- | --- | --- |
| `reconciliation_open` | Runs head, "Open a run" | The run right, or rights unknown | Target `reconciliation`, with the typed fields run, issuer, account, document, revision, currency and period. `expected_revision` is the `server_revision` of a fresh `/runs?after=0&limit=1` read. |
| `reconciliation_line_add` | Run detail, Actions | Explain right; the run is open and not superseded | Target `reconciliation-run:<id>`, with line, category (no rounding), amount, item and evidence. `currency` is fixed to the run currency and `item_type` to `document_line`. |
| `reconciliation_line_check` | Run detail, Actions | Explain right; the run is open or closed, not voided or superseded, has a document link, and has at least one line | Typed line ID (D3) |
| `reconciliation_close` | Run detail, Actions | Run right; the run is open and not superseded | No fields |
| `reconciliation_complete` | Run detail, Actions, "Reopen to add lines" | Run right; the run is closed and not superseded, its recorded verdict is `unexplained`, and its basis is `provider_document` | No fields |

- Every run command reads `/runs/{id}` immediately before it sends, and uses that read's `server_revision` as `expected_revision`. A tombstone or an empty revision sends nothing; CommandPanel's "revision could not be read" message is shown instead.
- A `revision_conflict` keeps the panel open as a status message, so confirming again re-reads the revision.
- An action that cannot run now is a text line in its own row with the reason. The reasons are: missing right, voided, superseded, not open (naming the state), not closed, explained, basis, no lines, no document link. No such row has a button, and no native `disabled` is used (D5, `usability.md`).
- Successful outcomes are announced in the polite `S06:recon:state:async` region.
  - Open with `internal=pending` names the `internal_refusal` reason and its code. Unknown codes read "Reason not recognised".
  - Line add says the server has not checked the line yet.
  - Line check gives the server's checked amount.
  - Close gives the verdict as recorded.
- After a success or a closed panel, the detail and the list are read again, and focus moves to the detail heading.
- No billing link command and no two-person command is offered. The note under the rights block now says so ("Single-person steps are offered here…") [TW].

### Refusal explanations (section 7)

- `invalid_stage`: "The server answered invalid_stage. It does not say which check failed; this step checks the following:", then the checks this command makes (from section 6.1) [TW]. For run commands, a fresh `/runs/{id}` read follows, showing the state, the readiness reasons with their codes and the line standing. The screen never names one cause as the one the server met.
- `dependency_unavailable` gives a temporary sentence with the code and a fresh read. `prerequisite_failed` names a limit. `invalid_request` without named fields asks the user to check the values; named fields go back to the form through CommandPanel.
- For a line add, `revision_conflict` also says that a line with this ID may already exist with other values. This is because the module's `ErrConflict` for a changed line maps to `revision_conflict`.
- Other refusals (`permission_denied`, session, step-up) use the shared CommandPanel wording.

### Server tests deferred from 12a (`apps/api/server/reconcilerevision_test.go`)

- `TestAReconcileCommandSentWithTheReadsServerRevisionSucceedsAndAStaleOneIsRefused`:
  - A reopen of `sample-recon-gap` is sent with `/runs/{id}`'s `server_revision` and succeeds.
  - The next read's `server_revision` equals the command's `result_revision`.
  - A close sent with the stale revision answers 409 `revision_conflict` and changes nothing.
  - A close sent with the fresh revision succeeds, and the list read carries the same revision.
  - An open sent with the old revision is refused with 409.
- `TestTheReconcileRightsReadAnswers503WhenAnAuthorityDecisionIsUnavailable`:
  - The read is admitted, then the authority is made unavailable on the second access check, inside `reconcileRights`.
  - `/runs` answers 503 `authority_unavailable`, without `runs`, `rights`, `total` or `server_revision`.
  - The read recovers once the authority answers.

### Deviations

- The run ID is not prefilled, because CommandPanel has no initial values and the shared panel was outside this step's permitted edits. The hint shows a generated example (`rc-` plus 10 characters).
- The line-add `currency` is fixed to the run currency, not typed.
- The five reconcile command IDs were added to the `CommandId` union in `service/admin.ts` in the review fixes, so no cast remains. A test pins the five IDs against the server's names.
- The command components are split into `command-parts.tsx` (testable in Node) and `Commands.tsx` (which imports CommandPanel). CommandPanel's import chain loads an SVG that the Node test runner cannot load.
- The empty live region is now visually hidden rather than `display: none`, so it stays in the accessibility tree.

### Validation (2026-12-03, macOS arm64, Go 1.26.4, Node 25.9.0)

| Check | Result |
| --- | --- |
| `gofmt -l`, `go vet ./apps/api/...` | PASS |
| `go test ./apps/api/server/ -count=1 -run 'Reconcil\|Seed\|Sample\|TestOpenAPI\|TestTheRightsFollow'` | PASS (the full server suite was not run, as the owner asked) |
| Console `tsc --noEmit` | PASS |
| `npm test` | 1746 tests: 1741 pass, 5 skipped, 0 fail (16 new: 13 in `commands.test.tsx`, 3 in `live-screens.test.ts`) |
| `npm run build` | PASS |

### UNVERIFIED

- No rendered QA, browser or keyboard run of the command flows took place: the panel open and close, the focus return, the live-region announcement, step-up, and the 390 px layout of the forms. The planned `reconcile-service-qa.mjs` was not written.
- The CommandPanel send path, including the idempotency retry, is covered only by the shared component's existing use. The new test sends through `adminClient` with a stubbed fetch, not through the panel.
- Panel state on reload is a follow-up. A successful or closed command reloads the run, which remounts the Actions section, so a panel cannot stay open across a reload.
- No TW, ui-designer, change or owner review has taken place.

### Step 12b change review fixes

The change review returned CHANGES REQUIRED with two blocking truthfulness findings. Both were fixed on 2026-12-03.

- **F1.** On `reconciliation_open`, `revision_conflict` also comes from `ErrConflict` in `modules/reconcile/registry.go` `open()`. That error means the run ID is already used with another spec, or the document subject already has a run (live or retired).
  - Open now names the code and all three possible causes: the data changed, the run ID is already used, or the document revision already has a run [TW].
  - Line check gets the same treatment, because `recordCheck` returns `ErrConflict` when a different check is already recorded for the line [TW].
- **F2.** The `invalid_stage` cause lists were checked against the server mapping.
  - Line check adds two causes: inputs unavailable (`ErrInputsUnavailable` wraps `ErrRejected`), and a line that is not a document line (`ErrLineUnsupported`).
  - Open adds a run ID that belonged to a run removed by retention (`ErrEvicted`).
  - The rounding refusal is not listed, because the server fixes rounding at `"0"`. The new strings are [TW].
- **Notes.**
  - The `CommandId` union now carries the five IDs, and the cast is gone.
  - A line check on a run that is neither open nor closed now reads "Only an open or closed run takes this step".
  - Panel state on reload stays a follow-up (see UNVERIFIED above).

Validation after the fixes:

| Check | Result |
| --- | --- |
| `tsc --noEmit` | PASS |
| `tsx --test` on the reconciliation-service tests, `live-screens.test.ts`, `assemble.test.ts` and `remaining-screens.test.ts` | 59 pass, 0 fail |
| `npm run build` | PASS |

## Step 12c implementation

Implemented on 2026-12-03 in `/private/tmp/hyb19312c` (branch `feat/HYB-193-step12c-twoperson`, base `fb575fee`), as local `wip(HYB-193)` commits that are not pushed. No server production code and no Go test changed. Copy marked [TW] is an AI draft awaiting TW review, and no owner review is implied.

### Files

- New: `approval-model.ts` (offers, correction range, refusal and result mapping), `approval-copy.ts` (EN/KO/AR [TW]), `approval-parts.tsx` (rows, refusal explanations, outcome text; testable in Node), `Approvals.tsx` (CommandPanel wiring), `Documents.tsx` (document query and view), `two-person.test.tsx`.
- Changed: `api.ts` (`/documents` parser and read), `Screen.tsx` (Document revisions section, contents entry, session user, focus after a change), `RunDetail.tsx` (void actions and a link to the run's document revisions in "Void and correction"), `Profile.tsx` (actions slot; long codes break), `model.ts` (items, document selection in the hash), `copy.ts` (scope note), `command-parts.tsx` (`me`, `onChanged` on the context), `reconcile.css`, `service/admin.ts` (nine `CommandId`s), `package.json` (test list).
- The model file is `approval-model.ts`, not `approvals.ts`: on a case-insensitive file system `./Approvals` resolved to `approvals.ts`.

### Documents view (`/reconciliation/documents`)

- A "Document revisions" section with typed issuer, account and document fields (16rem each); the selection is `issuer`, `account`, `document` in the hash. A run detail offers "Read this run's document revisions", which fills them.
- Shows the current revision and its runs (run IDs select the run), superseded runs with "{n} shown of {total}", the pending correction, the correction blockers with each reason and code, and the correction history with closings (`closed`, `requester_lost_right`, who triggered it) and voided runs.
- Blocker wording follows the 11c carry-forward: `superseded` reads "Blocks a correction only to a revision below r{n}" with the blocker's own revision; `evicted` reads "Removed by retention; blocks a correction to a revision below r{n}" [TW].
- 404 `unsupported_command` reads "This document is not available." (same text for missing and foreign); `invalid_request` names the code; other failures use the shared failed state with retry.

### Two-person flows

All nine commands go through the shared `CommandPanel` with a rationale; `expected_revision` is the `server_revision` of a read made immediately before sending: `/runs/{id}` for voids, `/documents` for corrections, `/profile` for the profile. The UI identifies the viewer by the session user and never offers an approval to the proposer; the server stays the authority (`self_approval_denied` is worded if it ever arrives). Unknown rights or an unknown session user offer the step and leave the check to the server.

| Flow | Propose | Approve | Withdraw |
| --- | --- | --- | --- |
| Void (run detail, "Void and correction"; `reason` fixed `operator`) | With no pending void. A non-empty `refusals.void` replaces it with an `aria-disabled`, focusable button described by "A void would be refused now: {reason} ({code})" (D5) | Non-proposers with the right; on a run already voided, a sentence that the proposer can withdraw (the module would answer `approval_stale`) | Proposer only; others read "Only its proposer ({who}) can withdraw it." |
| Revision correction (document view; `from` = current revision) | `to` is a select offering only revisions no listed blocker refuses (from the highest blocker revision below the current one up to current − 1). A blocker at or above the current revision blocks every target and is shown as the `aria-disabled` reason with run and revision. First revision: a sentence. Truncated blocker list: a note that the server may still refuse | As for voids, using `pending_correction` | Proposer only |
| Profile (Profile section, installation workspace only) | `bases` is a select of the six canonical non-empty base sets other than the active one; `base` fixed to the active version | As above, `version` = pending version | Proposer only |

Without the approve right each row is a sentence with no button. No billing link command is offered.

### Outcomes and refusals

- **Lost right.** A 200 with `state: closed`, `reason: requester_lost_right` is announced as "The proposer no longer holds the right, so the server closed the proposal. Nothing was voided / corrected / changed." It is never worded as an approval.
- **`approval_stale`.** Names the code, says the proposal changed and nothing was approved, re-reads the proposal ("Pending now, proposed by …" or "No proposal is pending now"), and removes the send button (`final`).
- **`self_approval_denied`.** Worded and final.
- **`revision_conflict`.** For propose and withdraw, names the code and every module `ErrConflict` cause traced in `reconcileapprovals.go` and the module (pending by someone else or another reason; `from` no longer current; active profile version changed; a different pending correction or version). The panel stays open so confirming re-reads the revision. For approvals, the module's conflicts map to `approval_stale`, so the shared conflict wording is kept.
- **`invalid_stage`.** "The server answered invalid_stage. It does not say which check failed; this step checks the following:" with causes traced to the server: void propose (run missing or evicted, already voided, sealed or cited or bundles unreadable, billing linked, pool balanced); void approve (no or different pending void, run missing, approver lost the right, the same blocks); void withdraw (none pending, not the proposer, run missing); correction propose and approve (document not registered, a run above `to` open, linked or cited or bundles unreadable, a superseded run between `to` and current, an evicted run above `to`; approve adds no or different pending and the approver's right); correction withdraw; profile propose (no active profile, same bases); profile approve and withdraw. A fresh read of the proposal follows.
- `dependency_unavailable`, `prerequisite_failed` and `invalid_request` reuse the 12b wording.
- Success re-reads every read and announces in the polite live region; focus moves to the run heading (void), the "Pending correction" heading or the "Profile" heading. Cancel returns focus to the button that opened the panel.

### Deviations

- `.rs-action > .rs-button` is content width (`align-self: flex-start`); this also changes the 12b action buttons, which previously stretched.
- The pending void and correction re-read after a refusal shows only whether a proposal is pending and its proposer.
- New item IDs: `S06:recon:action:document-read`; the void, correction and profile action items of section 5 are now reported.

### Validation (2026-12-03, macOS arm64, Go 1.26.4, Node 25.9.0)

| Check | Result |
| --- | --- |
| Console `tsc --noEmit` | PASS |
| `npm test` | 1762 tests: 1757 pass, 5 skipped, 0 fail (16 new in `two-person.test.tsx`) |
| `npm run build` and `tools/verify-build.mjs` | PASS (440 hashes) |
| Go tests | Not run; no Go file changed |
| Rendered QA (`hb-api --seed sample` on 8850, Vite on 8851, Playwright 1.59.1, Chromium headless shell 1243; script and PNGs in the session scratchpad, not committed) | 1212 checks, 0 failed, 93 screenshots |

The rendered QA drove, live against the sample API: a void proposed by `sample-admin`, seen as "You proposed this" with Withdraw only, seen by `sample-admin-2` with Approve only, then approved (the run reads voided and the propose button becomes `aria-disabled` with "Voided (voided)"); the open r2 run closed, a correction r2 → r1 proposed (only `r1` offered), approved by the second person ("Runs voided: sample-recon-open"); a profile change proposed, then withdrawn while the other person's approval was on its confirm step, which produced a live `invalid_stage` with the traced causes and "No proposal is pending now". With Playwright route fixtures: `approval_stale` (EN, KO 390, AR; no resend button), a lost-right 200 `closed` (EN, KO, AR; announced as a closing, "Nothing was changed."), and a `revision_conflict` on a void proposal (status message, send kept). Captures: EN/KO/AR at 1440 and 390 and EN at 1280 and 1024 for the list, the ready, superseded and temporary runs, the run with the void panel open, the blocked document view and both pending proposals; checks for page overflow, table scroll at ≥1024, intersecting sibling boxes and overflowing cells, neutral 1px borders, radius, shadow, LTR isolates, h3 18/600, section h4 16/600, h5 14/600 (Links h5 16/600 by the 12a decision), no native `disabled`, described `aria-disabled` buttons, focus return to the opening button after Cancel, focus to the result heading after a change, and the permission state for `sample-admin-3`.

### UNVERIFIED

- The lost-right closing, `approval_stale` and `revision_conflict` were rendered only with fixtures; `self_approval_denied` only in a component test.
- No screen reader; keyboard use covered only the focus checks above.
- An evicted blocker, a truncated blocker list and a billing-linked or sealed run render only in component tests (no server path creates them).
- Step-up was not prompted in the QA sessions (fresh sign-in), so the step-up path of these commands was not exercised.
- No TW, ui-designer rendered, change (security) or owner review has taken place.

### Step 12c review fixes

Applied on 2026-12-03 in the same worktree as one local commit, `wip(HYB-193): 12c review fixes`. No server production code changed in this branch. New strings are AI drafts marked [TW].

**Proposal binding (security B1, HYB-468).**

- Every approve and withdraw re-reads its proposal immediately before sending: `/profile`, `/documents` or `/runs/{id}`.
- The fresh pending proposal must equal the one on screen:
  - profile: version, bases, proposer and proposed time;
  - correction: from, to, proposer and proposed time;
  - void: reason, proposer and proposed time.
- Propose steps are bound to "no proposal pending".
- On any difference nothing is sent. "The pending proposal changed since this page read it, so nothing was sent…" [TW] is announced and written under the section heading, and the section is read again. The guard is `boundRevision` in `approval-model.ts`.
- With server ticket HYB-468, profile approve and withdraw also send `bases`: the comma-joined bases of the pending proposal as rendered (`profileDecisionFields`), never the active profile or form state.
- A profile `approval_stale` reads that the pending proposal is not the one approved, for example that its bases differ [TW]. A profile-withdraw `revision_conflict` reads the same way and ends with "Nothing was withdrawn." [TW]. Both are final, with no resend, and re-read the pending version and bases.

**Layout and copy.**

- Codes on their own line use `<span class="rs-code-line"><bdi dir="ltr" class="rs-code">…</bdi></span>`, and no block box carries `dir="ltr"`. This covers reason codes, Document cell lines, blocker reasons, Line standing, digests, counted source and voided-run lists. Run-ID buttons are `inline-block`, so their `bdi` stays inline.
- Buttons:
  - `.live-buttons`, `.live-primary` and `.live-secondary` are scoped to `.rs-service` and use the design tokens.
  - Every row opener is secondary. The primaries are "Start a run" in the Runs head and the send button in a confirm step.
  - `aria-disabled` buttons use muted text, the row border and the hover surface.
- Profile:
  - with a pending proposal at ≥880px the grid has two equal columns, and actions span both with content-width buttons;
  - one column below 880px;
  - scope rule and price evidence are nowrap codes again;
  - the profile name is its own row ("Profile name" [TW]). The pending v2 legitimately carries the fixed profile-format name `reconcile-profile-v1`; the binding was correct;
  - an undecided version reads "Not decided yet" [TW].
- Voided run:
  - only the reason under the blocked void button remains;
  - the refusal blocks and the two-person sentence are omitted;
  - the four unavailable action rows collapse into "This run is voided, so it takes no further steps."
- Pending void is an h5 at 16/600 with margin-block 16px/8px. Document-heading codes are 18/600.
- The pending correction row is "Proposed" [TW]. History dates read "Proposed …"/"Decided …" [TW].
- Run-ID buttons in tables have padding-block 12px and margin-block −12px, reset to 0 in the stacked layout below 640px. Cells are top-aligned.
- Each outcome is also written as text under the heading that receives focus (`[data-outcome]`), with IDs and codes in mono isolates.
- The rights-block two-person sentence stays. Flow leads read "Needs another person with the right to approve." [TW] and are omitted when every row is blocked.
- Blocked text reads "…run `sample-recon-open` at `r2` — Run still open `run_open`" with codes in isolates.
- `docKey` is memoised from its name; the `onState` effect depends on primitives only and has no eslint override. Profile review items are reported only when the profile read succeeds, which is the installation workspace.

**Owner-delegated terminology decisions (2026-12-03).**

- EN "Start a run" replaces "Open a run" for creating a run, including the result sentence "Run {run} started."
- KO internal cost is 원가 and residual is 차액, which the existing strings already used.
- AR void is إلغاء, replacing إبطال and its derived forms, which M01 uses for grant revocation.
- The typed line ID is kept for line check.
- A correction approval does not auto-close pending voids (current server behaviour).
- All new strings are marked [TW].

**Live `invalid_stage` coverage.** Withdrawing a proposal while another person's approval is on its confirm step no longer reaches the server: the client guard stops it. The `invalid_stage` explanation is now rendered with a route fixture.


**Validation (2026-12-03, macOS arm64, Node 25.9.0).**

| Check | Result |
| --- | --- |
| Console `tsc --noEmit` | PASS |
| `npm test` | 1764 tests: 1759 pass, 5 skipped, 0 fail |
| `npm run build` and `tools/verify-build.mjs` | PASS (440 hashes) |
| Go tests | Not run; no Go file changed |
| Rendered QA (Playwright 1.59.1, Chromium headless shell 1243; script and PNGs in the session scratchpad, not committed; captures after `scrollTo(0, 0)`) | 2098 checks, 0 failed, 100 screenshots |

- The API for this QA was `hb-api --seed sample` on 8850, built from the HYB-468 branch at `69c2f589`, because the server must accept `bases`. Vite ran on 8851.
- QA checks added:
  - no block box with `dir="ltr"`;
  - AR and EN code lines start within 4px of their cell's inline-start edge;
  - at most one primary outside a confirm step;
  - buttons and table run-ID buttons at least 44px tall;
  - the `aria-disabled` surface;
  - pending void h5 16/600 at 16px/8px, and document-heading codes 18/600;
  - the profile grid columns, action span and nowrap codes;
  - outcome text under the focused heading for run, correction and profile;
  - the voided-run layout.
- Live runs:
  - a withdrawn proposal is not approved: no POST, and the section is re-read;
  - with a proposal withdrawn and re-proposed as v2 with other bases, the open approval sends no POST, the section is re-read and the new bases are shown;
  - a live profile approval carrying `bases` is accepted ("Profile v2 is now active.").
- With fixtures:
  - `approval_stale` carries the shown bases and re-reads the version and bases, with no resend;
  - a profile-withdraw `revision_conflict` carries the bases, is final and re-reads;
  - the lost-right closing is followed by a `/profile` read;
  - `invalid_stage` (EN, AR) is rendered.

**Still UNVERIFIED:** a screen reader; the TW review of [TW] strings; the ui-designer and security re-reviews; owner review; this console against HYB-468 once it is merged into main. Until HYB-468 merges, a server at this branch's base answers `invalid_request` to the extra `bases` field, so this change must merge after HYB-468.
