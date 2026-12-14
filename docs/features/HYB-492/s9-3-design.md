---
type: Design
title: HYB-492 S9.3 R01 reports (cost, charge, margin and FX difference)
description: Design note for step S9.3 (HYB-535). It defines one read-only report route that aggregates cost, charge and margin by month, customer and provider from recorded charge candidates, keeps closed (final) and open (provisional) months apart, reports the FX difference as spread, FX fee and line rounding in the billing currency, and specifies the R01 screen in the three navigation modes and three languages. The owner and root decided all open questions on 2026-12-13 as recommended. Design review round 1 (FAIL: B1, R1 to R7) and the root decisions on it are folded in. Design only; bounded re-review pending.
status: stable
ticket: HYB-535
updated: 2026-12-13
tags: [HYB-535, HYB-492, R01, reports, margin, fx-difference]
sources:
  - resource: design.md
  - resource: s6-4a-design.md
  - resource: ../../contracts/billing/source-pricing-and-cost-obligations.md
  - resource: ../../ui/screen-binding-register.md
  - resource: ../../ui/screens/B05/spec.md
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../../apps/api/server/billrunread.go
  - resource: ../../../apps/api/server/billrunfigures.go
  - resource: ../../../apps/api/server/billrunopenapi.go
  - resource: ../../../apps/api/server/billrunclose.go
  - resource: ../../../apps/api/server/billrunexplain.go
  - resource: ../../../apps/api/server/billrunissue.go
  - resource: ../../../apps/api/server/closinghost.go
  - resource: ../../../apps/api/server/closingread.go
  - resource: ../../../apps/api/server/candidateread.go
  - resource: ../../../apps/api/server/approvalproducer.go
  - resource: ../../../apps/api/server/approvalnormalized.go
  - resource: ../../../apps/api/server/fxcapture.go
  - resource: ../../../apps/api/server/costpoolread.go
  - resource: ../../../apps/api/server/customersbook.go
  - resource: ../../../apps/api/server/boundary.go
  - resource: ../../../apps/api/server/openapi.go
  - resource: ../../../modules/fx/types.go
  - resource: ../../../modules/fx/convert.go
  - resource: ../../../packages/primitives/exact/exact.go
  - resource: ../../../modules/rating/types.go
  - resource: ../../../apps/console/src/planning/routing.ts
  - resource: ../../../modules/organizations/types.go
  - resource: ../../../apps/console/src/modules/analytics/pages/reports/Screen.tsx
  - resource: ../../../apps/console/src/modules/analytics/screens.json
---

# HYB-492 S9.3 R01 reports

Step S9.3 of [design.md](design.md) (`design.md:1111-1117`), sub-ticket HYB-535, branch `feat/HYB-492-9-r01` from `origin/main` at `36f598a4`, machine `macbook_pro`. The review class is financial, public contract and screen (`design.md:1115`). Billing amounts and a new public read need independent design review before code (`design.md:674-676`, `.agents/rules/design-first.md`). This note changes no source code.

## 1. Goal and scope

**Goal.** Cost, charge and margin by customer, provider and month, with the FX difference as its own component (`design.md:1114`).

**In scope.**
- One new read-only route, `GET /api/v1/reports/margin`, in new `apps/api/server/reports*.go`, registered in `boundary.go` and documented through `openapi.go`.
- The R01 screen body in `apps/console/src/modules/analytics/pages/reports/**`, replacing the planning stub.

**Out of scope.**
- New commands, rights, journals or stored figures. The report derives everything at read time from recorded candidates and the close record.
- A cost conversion basis (OWNER-2), period comparison, saved views, report export, aging and recognition. The stub's tabs for them are planning placeholders (section 7.3, residual R5).
- Cost pools (ROOT-6), intercompany settlement (`design.md:285`), and the realized FX difference at payment (SP-03 rule 5).

## 2. Requirements

| ID | Requirement | Source |
|---|---|---|
| A1 | Cost, charge and margin by customer, provider and month | `design.md:1114` |
| A2 | The FX difference is a separate component when cost and selling bases differ | `screen-binding-register.md:75`; SP-03 rule 3 at `source-pricing-and-cost-obligations.md:64` |
| A3 | Spread, FX fee and rounding are three separate figures, never netted | owner Q1, `s6-4a-design.md:390`, `:413` |
| A4 | Rated and billed totals are separate labelled figures | owner Q8, `s6-4a-design.md:397`, `:415` |
| A5 | Prices stay in the source currency; conversion happens at billing | owner Q2, `s6-4a-design.md:391`, `:414` |
| A6 | Margin: same currency and cost basis, recorded snapshot only, absent across currencies, financial review | `design.md:309-314`, `:1221`; P-12 at `design.md:1156` |
| A7 | Margin only for resale; chargeback is never a relabelled margin | P-5 at `design.md:1149`; `design.md:294`; glossary `product-glossary.md:1043` |
| A8 | Amounts never summed across currencies; no current FX rate | `design.md:309`; `billrunopenapi.go:21` |
| A9 | Issued documents never change to a later rate; FX fixed at close | SP-03 rule 6, `source-pricing-and-cost-obligations.md:67` |
| A10 | Per-charge spread amount, deferred from B05 | B05 residual R2, `B05/spec.md:125`; `s6-4a-design.md:222` |
| A11 | Mode changes labels only, never amounts | `design.md:290-294`; P-4 at `design.md:1148` |
| A12 | EN, KO and AR are first-class; language never changes currency or meaning | `AGENTS.md` (Core rules); `design.md:293` |
| A13 | Margin only on the resale transaction path | root decision on review R2, 2026-12-13; glossary "Resale only" (`product-glossary.md:1043`); `design.md:294`; P-5 |
| A14 | Service screens use documented external professional references | `AGENTS.md` (Core rules); `.agents/rules/service-screen-style.md` |

## 3. Facts

**Charge candidates hold every figure the report needs.**
- A candidate envelope holds `Input`, `Result` and an optional `FXResult` (`approvalproducer.go:78-83`). Input lines carry `Cost` and `Currency` (`modules/rating/types.go:179-191`).
- **Provider.** The provider and account are recorded on the candidate's normalized binding as `Input.Normalized.Binding.Provider` and `.Scope` (`approvalnormalized.go:29-44`). The charge explanation already uses them as the candidate's provider (`billrunexplain.go:116-119`).
- **Recorded billing profile and contract.** The normalized origin records the billing profile and contract as they were at capture: `Input.Normalized.BillingProfile` (issuance `Path`, `Currency`) and `Input.Normalized.Contract` (`approvalnormalized.go:65-86`, field at `:83`).
  - Capture loads the profile at the bound revision and refuses on a mismatch (`approvalnormalized.go:205-213`).
  - The policy's transaction path is recorded as `Input.Policy.Path`, `direct` or `resale` (`modules/rating/types.go:43-47`, `:164-172`). At capture the binding's policy path (`normalizedBinding.Policy`, `approvalnormalized.go:52`) must equal the contract's path (`approvalnormalized.go:212`).
- **FX result.** `FXResult` is `{Currency, Total, Charges fx.Charges}` (`fxcapture.go:51-55`).
  - Each converted line records decimal text for `Amount` (at the sales rate), `AtQuoted` (at the quoted rate), `Fee` and `Total`, plus its `Rate` (`modules/fx/types.go:344-356`, `modules/fx/convert.go:110-123`).
  - Each group records the decimal amounts `Amounts`, `Fees`, `AmountDifference`, `FeeDifference` and `Total = Amounts + Fees` (`modules/fx/types.go:374-388`, `convert.go:167-193`).
  - The group's `Source`, `Exact` and `ExactFee` are `exact.Fraction` text (`convert.go:192`). `Fraction.Text()` gives `num/den` whenever the denominator is not 1 (`packages/primitives/exact/exact.go:91-96`), so these three are fractions, never decimal amounts. `parseBillRunAmount` rejects them (`billrunfigures.go:18`, `:27-30`).
  - Capture accepts exactly one group. It compares `Source` with `Result.Total` through `big.Rat` (`sameAmount`, `fxcapture.go:160-164`, `:212`) and requires every line to be `converted` (`fxcapture.go:216`).
- **Storage.** Candidate records are never deleted from the store (no `delete` on `chargeCandidates.records`, `approvalproducer.go:99`). They live in memory and are not journaled (`s6-4a-design.md:286`).

**The bill-run read already defines cost, charge and margin.**
- Charge is the candidate's `rating_total` per currency; cost is `candidate_input_cost`; margin groups by currency and cost basis (`billrunopenapi.go:18-25`, `billrunread.go:276-287`).
- Cost is the sum of every input line cost, and is absent when any line's currency differs from the rating currency (`billrunfigures.go:122-136`).
- **Margin.** Margin is `charge − cost`. `margin_percent` is half-even to 2 decimals and is absent only when charge is zero, so a negative charge gives a signed percentage (`billrunfigures.go:79-95`, `:144-198`). The absent reason is `different_currencies_no_recorded_conversion` (`billrunfigures.go:12`).
- Run totals leave out waived rows, which are reported as `waived`, and keep held rows (`billrunfigures.go:200-218`; S2.2 addendum at `design.md:1250`).
- Arithmetic is exact decimal text on `big.Int` (`billrunfigures.go:22-77`).
- A current candidate is one the live rule keeps for the contract, billing profile and period. `periodCandidates` locks and scans the whole store for each target (`billrunclose.go:41-80`).

**The close record freezes which candidates count.**
- On close, each target is recorded as waived, or as approved with its candidates `{candidate, candidate_digest, approval, approval_digest}` (`billrunclose.go:160-176`, `closinghost.go:58-81`).
  - The close record's `Digest` is the SHA-256 of the customers list (`billrunclose.go:125-129`, `:213`).
  - The close journal holds the refs and the digest, not amounts (`closingjournal.go:92`).
- A closed run keeps its status "whatever later facts say", and marks rows `changed_after_close` when current candidates differ (`billrunopenapi.go:14-16`, `billrunread.go:163-181`).
- Issuance completion checks the issued document against the close snapshot's candidates (`billrunissue.go:84-124`). Issued documents exist only on the sample seed (`billrunissue.go:86`).

**FX on the charge (S6.4a, merged in HYB-528).**
- Cost stays in the provider currency and is never converted. The rated charge is in the source currency (D1), and the billed charge is `FXResult.Total` in the billing currency (`s6-4a-design.md:210-218`).
- The bill-run margin stays in the rating currency and never uses a converted figure (`s6-4a-design.md:218`).
- No spread amount is recorded on its own. The spread per line is `Amount − AtQuoted` (`s6-4a-design.md:222`; `B05/spec.md:71`, `:125`).
- The line rounding difference is "already inside the billed total; disclosed only, never a separate line" (`product-glossary.md:53`).

**Rights, tenancy and modes.**
- **Rights.** Bill-run reads admit any one of `operate_closing`, `approve_closing` and `administer_installation` in the session workspace (`closingread.go:19`, `:276-288`).
  - With those rights they show aggregate cost and margin.
  - Line-level cost needs `view_cost` on `charge_candidate` (`billrunexplain.go:236-242`, `candidateread.go:430`).
  - The customer hub gates its money section by the same closing rights (`customersbook.go:83`).
- **Lock and workspace.** Bill-run reads take the exclusive domain lock and take the workspace from the session. The OpenAPI entry shape is at `billrunopenapi.go:34-51` (`billrunread.go:432-462`).
- **Profiles and paths.** The workspace profile is `msp`, `single_enterprise` or `group`. A billing profile's issuance path is `external_invoice` or `internal_chargeback` (`modules/organizations/types.go:14-48`, `:73-80`).
- **Customer.** The customer of a contract comes from its contract revision (`billrunread.go:215-224`). Party names come from `orgLabel` (`groupdrafts.go:82-87`).

**Console today.**
- R01 is a planning stub with seven tabs: summary, comparison, rows, views, exports, payment-terms and recognition (`screens.json:16-45`, `reports/Screen.tsx`). It shows no figures.
- The interim panel registry lists R01 for S9.3 (`apps/console/src/app/interim-panels.ts:99-112`).
- Live screens are switched in `app/live-screens.ts` and `app/ScreenBody.tsx`; I01 did this in HYB-527.
- **Formatting.** Money is formatted from strings with half-even display rounding (`billing-runs/runs-model.ts:165-177`).
- **B08 links.** The B08 month link is `#/billing-runs/<YYYY-MM>`, built by `runs-model.ts:199` and routed at `planning/routing.ts:136-138`.

## 4. Assumptions

- **AS1.** One candidate prices one provider account, so a candidate's provider is its binding's provider (P-13, `design.md:1157`). A legacy synthetic candidate without a binding has an empty provider and is reported as "Provider not recorded".
- **AS2.** An unconverted candidate's rating currency equals its recorded billing-profile currency. FX binds exactly when the two differ (`fxcapture.go:67-70`, `:72`, `s6-4a-design.md:56`). The report checks this per candidate and does not rely on it (section 5.4).
- **AS3.** The S2.2 cost rule `candidate_input_cost` is still provisional and awaits owner confirmation (`design.md:1248`). R01 reuses it unchanged and names it in the response.

## 5. Read contract

### 5.1 Route and parameters

`GET /api/v1/reports/margin`

| Parameter | Required | Form | Rule |
|---|---|---|---|
| `from` | yes | `YYYY-MM` | first month, inclusive |
| `to` | yes | `YYYY-MM` | last month, inclusive; `to ≥ from`; at most 12 months in the range (ROOT-4) |
| `by` | yes | `month`, `customer` or `provider` | the row dimension |
| `customer` | no | ID pattern `^[A-Za-z0-9._:-]{1,128}$` | keeps one customer's candidates |
| `provider` | no | the ID pattern, or the flag `~none` | keeps one provider's candidates. `~none` lies outside the ID pattern, so it cannot collide with a provider value; it selects "Provider not recorded" |
| `after` | no | `^[A-Za-z0-9_-]{1,512}$` | a row `cursor` from an earlier page (section 5.3) |

- Each parameter appears at most once and is never empty.
- **422 `invalid_request`** for: any other parameter, a duplicate, a malformed value, `to < from`, a range over 12 months, or an `after` that does not decode to a cursor for the same `by`.
  - An `after` that decodes correctly is never refused because its row has gone (section 5.3).
- **Check order** (each refusal tested against its neighbour), the bill-run read's order (`billrunread.go:432-462`):
  1. session: `401 unauthenticated`;
  2. CSRF: `403 csrf_failed`;
  3. access: `403 permission_denied` or `503 authority_unavailable`;
  4. closing read rights;
  5. query: `422`;
  6. closing journal unusable: `503 dependency_unavailable`.

### 5.2 Rights and tenant isolation

- **Admission.** Any one of `closingReadRights` in the session workspace, as for B08 and the O04 money section (ROOT-2). No new right.
- **Detail.** The response holds aggregates only. No input line, SKU, contract or line-level cost is returned, so `view_cost` is not required, as on the bill-run read.
- **Workspace.** The workspace comes from the session only. Cycles, close records, candidates (keyed `[workspace, id]`) and organizations are read for that workspace.
- **Filters reveal nothing.** A `customer` or `provider` filter naming another workspace's party, or a party that does not exist, gives the same body as any value with no match: empty `rows`, and `months` without `customers` members. The bodies differ only in `request_id` and `as_of`, and a test pins this.
- **FX registry.** The report reads only the recorded `FXResult` on the candidate. It never calls the FX registry, so the registry's boot-workspace bound (`fxcapture.go:90-96`) does not apply.
- **Lock and store index.** The read takes the exclusive domain lock, as the bill-run reads do.
  - It locks the candidate store once per request and indexes that workspace's records by `(contract, profile, period)` and by ID.
  - The current-candidate rule (`candidateLive`) is then applied per entry. This avoids the per-target full scan of `periodCandidates` across 12 months.

### 5.3 Response

```json
{
  "schema": 1, "read_only": true,
  "amount_basis": "rated_candidate_total", "cost_rule": "candidate_input_cost",
  "by": "customer", "from": "2026-09", "to": "2026-12", "as_of": "...",
  "months": [
    {"period": "2026-09", "state": "unavailable", "reason": "candidates_not_retained"},
    {"period": "2026-10", "state": "no_bill_run"},
    {"period": "2026-11", "state": "final", "customers": 3, "waived_customers": 1},
    {"period": "2026-12", "state": "provisional", "customers": 4, "waived_customers": 0, "waived_live": []}
  ],
  "rows": [
    {"cursor": "...", "basis": "final",
     "customer": "cust-1", "customer_name": "...",
     "figures": {
       "candidates": 3,
       "margin": [{"currency": "USD", "cost_basis": "billed", "kind": "sale", "path": "resale",
                   "charge": "1200", "cost": "1000", "margin": "200", "margin_percent": "16.67"}],
       "billed": [{"currency": "KRW", "total": "1650000", "converted": "1650000", "not_converted": "0"}],
       "fx": [{"source_currency": "USD", "currency": "KRW", "candidates": 3, "snapshots": ["..."],
               "source_total": "1200", "at_quoted": "1620000", "spread": "18000", "fee": "12000",
               "billed": "1650000", "rounding_amount": "1", "rounding_fee": "0"}]
     }}
  ],
  "totals": {"final": {"candidates": 3, "margin": [], "billed": [], "fx": []}, "provisional": {"candidates": 0, "margin": [], "billed": [], "fx": []}},
  "next": "..."
}
```

**`months`.** Every month of the range appears once, in ascending order, whatever the filters.

| State | Meaning |
|---|---|
| `final` | the run is closed and its close record verifies (section 6.3) |
| `provisional` | the run is open, or its close is pending |
| `no_bill_run` | no cycle exists for the month; never shown as zero |
| `unavailable` | a closed month whose figures cannot be rebuilt. `reason` is `candidates_not_retained` or `close_record_inconsistent` (section 6.3) |

- **`customers`.** The number of distinct customers with at least one counted candidate in that month, under the filters. It is omitted when zero.
- **`waived_customers`** (final and provisional).
  - It counts the customers whose approve item is waived: from the close record for final months, and live for provisional months. Under a `customer` filter it counts only that customer.
  - It is omitted under a `provider` filter, because a waived customer records no candidates and so no provider.
- **No waived amounts for final months** (root decision R3). The close record stores no amount for a waived customer, so there is no frozen source.
- **`waived_live`** (provisional months only). The live waived charge per currency, as in B08's `waived`, with the same filter rule as `waived_customers`. The console labels it as live.

**`rows`.** One row per dimension value and basis. A customer with closed and open months in the range has two rows, `final` and `provisional`, and the two are never summed.
- **Key member.**
  - `month`;
  - or `customer`, with `customer_name`;
  - or `provider`, with `provider_recorded: false` and an empty `provider` for "Provider not recorded".
- **Sort position** is the tuple `(sort key, id, basis)`, compared in that order. `final` comes before `provisional`.

  | `by` | Sort key | ID |
  |---|---|---|
  | `month` | the period | the period |
  | `customer` | `customer_name` | `customer` |
  | `provider` | the provider name, with not-recorded last | the provider name |

- **Cursor.**
  - Each row's `cursor` is the unpadded base64url encoding of a binary record: one byte for `by`, one byte for the basis, then the sort key and the ID, each prefixed by its one-byte length (re-review recommendation 1).
  - **Sizing.** The sort key is at most 128 bytes: customer names are at most 120 bytes (`orgNameBytes`, `orgcmds.go:19`), and periods and provider IDs at most 128 (normalize `validID`). IDs are at most 128 bytes (`maxRequestID`). The largest record is 2 + 1 + 128 + 1 + 128 = 260 bytes, which encodes to 347 characters. That is the bound in the `after` pattern. Test: the longest multi-byte name, 40 three-byte runes, round-trips.
  - `after` resumes at the first row whose sort position is strictly greater than the decoded one. The row it names need not still exist; a closed month, a renamed customer or a new candidate between pages does not refuse the request.
  - Pages hold at most 100 rows. `next` is the cursor of the page's last row when more rows follow.
- **Totals.** `totals` covers every row of the filtered range, not just the page, split into `final` and `provisional`.
  - Totals are recomputed on each request from the same snapshot as that page's rows.
  - If data changes between pages, a later page's totals can differ from an earlier page's. The console shows the totals of the page read last, with its `as_of`.
- **Empty and absent.** Every figure list is an array, possibly empty. An absent figure is omitted and carries an `absent_reason`. It is never `"0"`.
- **Schema.** `schema` stays 1 for later additive members.

### 5.4 Figure sets

**`figures.margin[]`** is keyed by `(currency, cost_basis, kind, path)`. It is the bill-run margin group with two more keys.
- `currency` is the rating currency, which is the source currency under Q2. `cost_basis` is the candidate's recorded basis.
- `kind` comes from the recorded `Input.Normalized.BillingProfile.Path` (review R1):
  - `sale` for `external_invoice`;
  - `chargeback` for `internal_chargeback`;
  - `unknown` when nothing is recorded (the conservative zero value).

  It never reads the current billing profile, so a path change after capture or close does not change a figure.
- `path` comes from the recorded `Input.Policy.Path`: `resale`, `direct`, or `unknown` when empty (root decision R2).
- `charge` is the sum of `Result.Total`, and `cost` is the sum of `candidate_input_cost`.
- `margin` is present only when all of these hold:
  - `kind = sale`;
  - `path = resale`;
  - every candidate in the group is costable.
- `margin_percent` is present only when `margin` is present and `charge > 0` (review R5).
- **Absent reasons for `margin`,** tested in this order:
  1. `issuance_path_unknown`: no billing-profile path is recorded;
  2. `not_a_sale`: `kind = chargeback`;
  3. `not_resale`: `path` is `direct` or `unknown`. This is existing policy, "Resale only" (`product-glossary.md:1043`, `design.md:294`, P-5), not a new money rule;
  4. `different_currencies_no_recorded_conversion`: the existing reason.
- **Absent reason for `margin_percent` alone:** `charge_not_positive`, when `margin` is present and `charge ≤ 0`. It is carried as `percent_absent_reason`, and `margin` is still shown.
- A group without margin keeps `charge` and `cost`.

**`figures.billed[]`** is keyed by the recorded billing-profile currency, `Input.Normalized.BillingProfile.Currency`.
- `converted` is the sum of `FXResult.Total` over converted candidates. Their `FXResult.Currency` must equal the recorded profile currency (section 6.2).
- `not_converted` is the sum of `Result.Total` over unconverted candidates. Each must have `Result.Currency` equal to the recorded profile currency.
- `total = converted + not_converted`, in one currency.
- **Absent reasons.** If any candidate keyed to an entry fails its check, that entry's amounts are omitted:
  - `billed_record_inconsistent` for a currency mismatch;
  - `fx_record_inconsistent` for a failed FX check.
- A candidate with no recorded profile currency goes to an entry with `currency: ""` and `billing_currency_not_recorded`.

**`figures.fx[]`** is keyed by `(source_currency, currency)` and covers converted candidates only. All its amounts except `source_total` are in the billing `currency`.

| Member | Value |
|---|---|
| `source_total` | sum of `Result.Total` (decimal), in `source_currency`. The group `Source` is a fraction and is never summed (review B1) |
| `at_quoted` | sum over lines of `AtQuoted` |
| `spread` | sum over lines of `Amount − AtQuoted`, signed |
| `fee` | sum over lines of `Fee` |
| `billed` | sum of `FXResult.Total` |
| `rounding_amount` | sum of group `AmountDifference` |
| `rounding_fee` | sum of group `FeeDifference` |
| `snapshots` | the distinct snapshot IDs, at most 20; with more, `snapshots_truncated` is true |

- **Absent reasons.** The whole entry's amounts are omitted when any candidate of the pair fails a check; `candidates` is still reported:
  - `fx_record_inconsistent`: a section 6.2 check fails;
  - `spread_not_recorded`: a line has empty `AtQuoted`.

`figures.candidates` is the number of candidates counted.

### 5.5 OpenAPI entry

`reportReadPaths()` in `reportsopenapi.go` mirrors `billRunReadPaths()` (`billrunopenapi.go:34-51`):
- **Admission and session.**
  - `operationId: reports.margin`;
  - `x-admission`: the `closingReadRights` names, with `x-admission-rule` "any one of the listed installation rights in the session's workspace";
  - `x-kind`: `gate.InstallationKind`;
  - `x-session: true` and `x-csrf: true`.
- **Parameters.** The six parameters of section 5.1, with their patterns and `required` flags.
  - `x-query` states the at-most-once, never-empty, 12-month and `~none` rules.
  - `x-detail-bounds` states 100 rows per page, cursor resumption by sort position, totals recomputed per request, and at most 20 snapshots per pair.
- **Rules.**
  - `x-scope`: the session's workspace only; foreign and unknown filters give the same body.
  - `x-money`: sections 5.4 and 6.1, including the margin conditions, the reason order and the B1 fraction rule. It states that one inconsistent FX candidate omits the amounts of that billing currency's whole `billed` entry and of the whole currency-pair entry (re-review recommendation 2).
  - `x-months`: the month states and the waived rules.
  - `x-fx`: the section 6.2 identity, the integrity checks and "line rounding is included".
  - `x-amount-rule` and `x-cost-rule`: `rated_candidate_total` and `candidate_input_cost` with `billRunCostText`.
- **Responses.**
  - `200` lists the body members;
  - `401` `unauthenticated`;
  - `403` `csrf_failed` and `permission_denied`;
  - `422` `invalid_request`;
  - `503` `dependency_unavailable` and `authority_unavailable`, with the bill-run read's 503 description adapted.
  - There is no `404`, because the route has no path parameter.

## 6. Money arithmetic

### 6.1 Rules

1. **Exact decimals.** Every decimal amount is parsed with `parseBillRunAmount` and added with `billRunAmount.plus` (`billrunfigures.go:27-50`).
   - No binary floating point is used.
   - Output trims trailing zeros, as the bill-run read does (`billrunfigures.go:52-77`).
   - `Group.Source`, `Group.Exact`, `Group.ExactFee` and line `Exact` are fractions. They are never parsed as amounts, summed or returned. `Source` is only compared, through `big.Rat` as `sameAmount` does (review B1).
2. **One currency per sum.** Every sum is keyed by its currency. No code path adds two amounts whose currency keys differ.
   - Cost and charge are summed in the rating currency, billed and FX in the billing currency.
   - A `margin[]` group never mixes currencies, cost bases, kinds or paths.
3. **Margin.** `margin = charge − cost` within one `(currency, cost_basis, kind = sale, path = resale)` group.
   - `margin_percent = margin / charge × 100`, half-even to 2 decimals, only when `charge > 0` (`billrunfigures.go:79-95`, with the R5 guard).
   - No converted figure enters margin (A6, `s6-4a-design.md:218`).
4. **No current rate.** The FX figures are sums of amounts recorded at capture. Nothing is multiplied by a rate at read time.
5. **No cost conversion.** Cost is never converted (SP-03 rule 1). The report shows no billing-currency margin and no cost FX component (OWNER-2).
6. **Rollups.** Within one snapshot, the `month`, `customer` and `provider` rollups of the same filtered range give identical `totals` per basis. Each total is the sum of its candidates, never a sum of rounded displays.

### 6.2 FX difference

For one converted candidate, with lines `i` of `FXResult.Charges.Lines` and its single group `g`:

```
billed      = FXResult.Total = g.Total
g.Total     = g.Amounts + g.Fees            (convert.go:185, :192-193)
g.Amounts   = Σ Amount_i ;  g.Fees = Σ Fee_i
spread_i    = Amount_i − AtQuoted_i
⇒ billed    = Σ AtQuoted_i + Σ spread_i + Σ Fee_i
            = at_quoted + spread + fee
```

**Integrity checks.** Before a candidate counts in `billed.converted` or `fx`, every one of these must hold. Decimals are compared with `billRunAmount`; fractions with `big.Rat`.
1. `Input.FX` is present exactly when `FXResult` is present.
2. There is exactly one group. `FXResult.Currency == g.Currency == Input.Normalized.BillingProfile.Currency`, and `Result.Currency` is the source currency and differs from it.
3. `g.Lines == len(Lines) == len(Result.Charges)`. Every line is `converted`, with `Currency == g.Currency`.
4. Each line's `Amount`, `AtQuoted`, `Fee` and `Total` parse as decimals, and `Total_i == Amount_i + Fee_i`.
5. `Σ Amount_i == g.Amounts`, `Σ Fee_i == g.Fees`, and `g.Total == g.Amounts + g.Fees == FXResult.Total`.
6. `g.Source` equals `Result.Total` through `big.Rat` (`sameAmount`).
7. `g.AmountDifference` and `g.FeeDifference` parse as decimals.

A failure omits the whole currency-pair entry, and the matching `billed` entry, with `fx_record_inconsistent`. Neither is partly summed.

**What the spread is.** `spread_i = round(a_i · sales) − round(a_i · quoted)`. Both terms are rounded at the target quantum with the entry's amount mode (`convert.go:110-120`). It is the spread's effect after line rounding, not `round(a_i · (sales − quoted))`. A negative spread means the sales rate was below the quoted rate.

**Three components (Q1, OWNER-4).** Spread, FX fee and line rounding are reported as three separate signed figures.
- Spread and FX fee are additive parts of `billed`, beside `at_quoted`.
- Line rounding (`rounding_amount`, `rounding_fee`) is already inside `at_quoted + spread + fee`. It is disclosed, marked "included", and never added again, netted or shown as a line of its own (`product-glossary.md:53`).

**Other rules.**
- **Signs.** Negative lines (credits, discounts) keep their signs.
- **SP-03 rule 3.** The cost basis is never converted, so the only FX difference is the selling side. Cost FX shows "Not applicable: cost is not converted" (OWNER-2).
- **B05 R2.** The report gives the spread amount per customer, provider and month. B05 keeps showing the spread as rates per charge (residual R6).

### 6.3 Which figures count

| Month state | Candidates counted | Label |
|---|---|---|
| Closed (close record `closed`) | exactly the close record's `approved` customers' `{candidate, candidate_digest}` refs, looked up in the candidate store whether or not they are still current. Waived customers are counted in `waived_customers` only | Final |
| Open, or close pending | the current candidates of every target row except waived rows, as in B08 run totals; held rows stay in | Provisional |
| No cycle | none | No bill run |

**Final is frozen.** A recapture, a rate change or a billing-profile change after close does not change a final month (SP-03 rule 6). Meanwhile B08 shows `changed_after_close`.
- **Close digest.** `billRunDigest(close.Customers)` must equal `close.Digest` (`billrunclose.go:125-129`). Otherwise the month is `unavailable` with `close_record_inconsistent`.
- **Candidate digest.** Each ref's record must exist with the same digest. If any ref of the month is missing or differs, the whole month is `unavailable` with `candidates_not_retained`, and none of its candidates count. A month is never partly summed.
- **After a restart.** Every closed month is then `unavailable`, because candidates are not journaled (residual R1).

**Provisional parity.** For an open month with no filter and sale-resale data only, the provisional figures equal B08's run `charge` and `margin`, apart from the added `kind` and `path` keys.
- **Chargeback and direct.** R01 reports `not_a_sale` or `not_resale` where B08 shows a margin. A test pins both cases.
- **Percent.** Where `charge ≤ 0`, R01 omits `margin_percent` (`charge_not_positive`). B08 shows a signed percentage for a negative charge (`billrunfigures.go:79-95`). The difference is recorded for B08 as residual R11.
- **No evidence checks.** The report reads no approval evidence, so it does not repeat B08's evidence checks.

**Other sources.**
- **Issued documents** are not a separate source. They are checked against the same close snapshot (`billrunissue.go:110-117`) and exist only on the sample seed (residual R3).
- **Labels.** The label comes from the server. The console never decides whether a month is final or provisional.

## 7. R01 screen

### 7.0 External references (review R7)

These pages were fetched on 2026-12-13.

| Reference | Adopted | Rejected |
|---|---|---|
| AWS Cost Explorer, https://docs.aws.amazon.com/cost-management/latest/userguide/ce-exploring-data.html | One group-by dimension over a monthly series with the figures in a table beneath. Each cost figure names its cost type (unblended, amortized), which R01 follows with "Cost ({basis})". Saved reports and CSV download are noted for later (R5). | Single-currency display ("only shown in US dollars"): R01 keeps every currency apart. Forecast and trend cards: R01 reports recorded figures only. Daily granularity: billing is monthly. |
| Azure Cost Management cost analysis, https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/quick-acm-cost-analysis (page updated 2026-03-17) | KPI totals at the top, then a table whose rows drill to the next level. The R01 detail pane opens the other two dimensions for the selected row. The period is shown as a date-range control. | Percentage change against the previous period (no comparison basis yet, R5), anomaly insights, budgets and forecasts. Up to five open view tabs: R01 has three fixed tabs. |
| AWS Billing Conductor (MSP pro forma margin), https://docs.aws.amazon.com/billingconductor/latest/userguide/what-is-billingconductor.html | Margin as the difference between billable cost and the customer-facing price for the same accounts, per billing group. Billable and pro forma figures are kept in separate domains, which matches rated and billed being separate, never summed figures. The "billing group margin report" pattern backs By customer. | Billing Conductor states that pro forma and billable costs differ through the month and match at month end. R01 instead labels open months Provisional and closed months Final. |
| FinOps FOCUS specification, https://focus.finops.org/focus-specification/ | The fetched index lists the cost columns BilledCost, EffectiveCost, ListCost and ContractedCost, and Billing Currency and Pricing Currency as separate columns. R01 names the cost basis and keeps the billing currency apart from the pricing (source) currency. | The fetched page defines no MSP resale, markup or currency conversion, so no FX difference or margin pattern was taken from it. Column definitions were not shown on the fetched page and were not read. |

### 7.1 Structure (MSP primary)

The screen follows section 4.0 of design.md and `.agents/rules/service-screen-style.md`: full viewport width, no decorative borders or accent strips, and states shown in words and weight.

1. **Title.** "Reports" (menu label equals title). First heading: "Cost, charge and margin".
2. **Scope bar.** A change applies at once and clears the selection.
   - **From and To months.** Default: the six months ending at the newest bill-run period (from `GET /api/v1/bill-runs`), else the current month.
   - **Customer.** Options come from `GET /api/v1/customers` (first page). When that read has a `next`, a meta line reads "{n} shown; more may exist", and a typed customer ID is still accepted.
   - **Provider.** Options come from the rows of a `by=provider` read of the same range, plus "Provider not recorded" (`~none`) when such a row exists.
3. **One notice line.** "Final months come from the close record. Open months are provisional and shown apart. Currencies are never added together."
   - An "About this data" disclosure holds the cost rule, the amount basis, the as-of time and the cost-basis meaning.
   - When later pages were read, it adds "Totals are as of {as_of}".
4. **Visible tabs.** By month, By customer, By provider. These are in-screen tabs, as in B09 (`approval-inbox/inbox-model.ts:4-15`). Legacy keys stay routable (section 7.3).
5. **Totals.** Two blocks, Final and Provisional. A block with no candidates is not shown. Each block has the two sub-blocks of item 6.
6. **Table.** Two blocks, each listing rows by key and basis. A row with several entries shows one sub-row per entry, with the name and Basis cells spanning them.
   - **Margin block,** one sub-row per `(currency, cost_basis, kind, path)`:
     - columns: name, Basis (Final or Provisional), Currency, Cost ({basis}), the charge column, Margin, Margin %;
     - the charge column label follows `kind`, not the mode: "Charge (rated)" for `sale`, "Charged back (rated)" for `chargeback`, and "Charge (rated)" for `unknown`.
   - **Billed and FX block,** one sub-row per currency pair `(source_currency → billing currency)`, plus one per billing currency for `not_converted`:
     - columns: name, Basis, Pair, Billed total, Converted at quoted rate, Spread, FX fee, Line rounding (included).
   - **Money cells.** Right-aligned tabular numerals with the currency code, at currency precision, with "Show exact" for source precision.
   - **By month extras.** The By month tab also lists `no_bill_run` and `unavailable` months as rows with words and no amounts.
   - **Waived counts.**
     - For final months the month row shows "{n} waived".
     - For provisional months it also shows the live waived charge per currency, labelled "Waived (live)".
7. **Detail pane** (1280 px and wider; a full page with Back below that). It opens for the selected row.
   - **Other dimensions.** The other two dimensions, through the same route with that row's filter. For a customer: by month and by provider.
   - **FX equation.** The FX decomposition per currency pair, set as one equation: "Converted at quoted rate + Spread + FX fee = Billed total".
     - Line rounding appears beneath it with the glossary's "included" note.
     - The snapshot list is in an "Evidence" disclosure.
   - **Links** (review R6). The response carries no contract.
     - For a month row, or a month in the drill: the B08 month (`#/billing-runs/<YYYY-MM>`), with the note "Contract-level detail is on the bill run for that month."
     - B05 converted charges.

### 7.2 Absent, empty and failure states

| Case | Shown |
|---|---|
| `no_bill_run` month | "No bill run for {month}. Not calculated; this is not a zero." |
| `unavailable`, `candidates_not_retained` | "Figures for {month} cannot be rebuilt: the calculations it closed with are no longer held. The close record is unchanged." |
| `unavailable`, `close_record_inconsistent` | "Figures for {month} are not shown: the close record does not match its digest." |
| `issuance_path_unknown` | Margin "—", note "No billing profile path was recorded for this charge" |
| `not_a_sale` | Margin "Not applicable", note "Internal chargeback is not a sale" |
| `not_resale` | Margin "Not applicable", note "Margin applies to resale only" |
| `different_currencies_no_recorded_conversion` | Margin "—", the existing B08 text |
| `charge_not_positive` (margin present, percent absent) | Margin shows its amount; Margin % shows "—" with the note "No percentage: the charge is zero or negative" |
| `spread_not_recorded` | Pair amounts "—", note "This conversion did not record the quoted-rate amount" |
| `fx_record_inconsistent` | Pair and billed amounts "—", note "The recorded conversion does not add up. Check the bill run for this month." |
| `billed_record_inconsistent`, `billing_currency_not_recorded` | Billed "—", note "The billing currency recorded for this charge does not match" or "No billing currency was recorded" |
| No FX in scope | FX block text "No converted charges in this scope" |
| Filter matches nothing | "No calculated charges match these filters." |
| `401` / `403` / `503` | The shared session, permission and retry states. A failed read never renders zeros. |

### 7.3 Routable legacy keys

The keys `summary`, `comparison`, `rows`, `views`, `exports`, `payment-terms` and `recognition` stay routable and land on By month. `screens.json` is unchanged (ROOT-3).
- `payment-terms` lands with a one-line pointer to Home "Due dates and overdue".
- `recognition` lands with a pointer to the B08 month details.
- `comparison`, `views` and `exports` land with "Not part of this report yet" (residual R5).

### 7.4 Modes

The mode comes from the session's workspace profile (P-4). It changes only the party nouns. Row and group labels follow `kind` and `path` from the server, and the response and amounts are identical in all three modes; a test pins this.

| Element | MSP (`msp`) | Enterprise (`single_enterprise`) | Group (`group`) |
|---|---|---|---|
| Customer tab and column | By customer / Customer | By department / Department | By group company / Group company |
| Run noun in links | bill run | chargeback run | bill run |

- **Margin columns.** They are shown when any margin group in scope has `margin` present. Otherwise they are hidden, and one sentence says that margin applies only to resale sales. This rule is the same in every mode.
- **No relabelled margin.** A chargeback group never shows a relabelled margin or an uncharged remainder (OWNER-3, P-5).
- **Group mode** reports no intercompany settlement (`design.md:285`).

### 7.5 Languages

- **Copy.** Copy lives in `reports/copy.ts` with EN, KO and AR tuples. It reuses these glossary terms:
  - Margin (마진, الهامش) and Margin % (마진율);
  - Rated total and Billed total (B05 `conversion-copy.ts:24-27`, `:92`);
  - Spread (스프레드) and FX fee (환산 수수료);
  - Line rounding difference (행 반올림 차이, `product-glossary.md:53`).
- **New terms** need glossary entries before release (ROOT-1):
  - Final / Provisional (확정 / 잠정);
  - Converted at quoted rate (고시 환율 환산액);
  - Spread amount (스프레드 금액);
  - No bill run (청구 실행 없음);
  - Waived (live) (면제(실시간));
  - Not resale (재판매 아님).
- **Arabic and numbers.** Arabic renders `dir="rtl"`. Amounts and currency codes are isolated LTR runs. Months use the ISO `YYYY-MM` form in all languages.
- **Review.** KO and AR stay AI drafts until native-language review (`terminology.md` rule 7).

## 8. Planned tests

Server tests use synthetic data: USD source, KRW billing profile, quanta USD 0.01 and KRW 1. Files are `apps/api/server/reports*_test.go`.

1. **Property: currency consistency (200 seeds).** Random candidates over 3 currencies, 2 cost bases, all kinds and paths, negative lines and 1 to 6 months.
   - Each output sum equals the sum of its candidates in that key.
   - No output currency is absent from the inputs.
   - Margin equals charge minus cost per sale-resale group.
   - The three rollups give identical totals per basis.
2. **Property: FX identity (200 seeds).**
   - `billed = at_quoted + spread + fee` per pair.
   - Rounding is not part of the sum, and `|rounding_amount| ≤ lines × quantum`.
   - Signs are preserved.
3. **Fractional source (B1).**
   - A converted candidate whose `Result.Total` is not a whole number (for example `10.005` USD), so `g.Source` encodes as `2001/200`.
   - `source_total` is `10.005`, and the read succeeds.
   - A tampered `g.Source` (an equal fraction in another form passes; an unequal one fails) gives `fx_record_inconsistent`.
4. **FX integrity.** Each check of section 6.2 is violated on its own. The pair entry and the matching billed entry are omitted, and other pairs are unaffected. `spread_not_recorded` is tested on a line with empty `AtQuoted`.
5. **Final versus provisional.**
   - Close a month, then recapture a contract after close. The final figures are unchanged, and B08 shows `changed_after_close`.
   - A pending close stays provisional.
   - Held rows stay in the provisional figures.
6. **Waived (R3).**
   - Final month: `waived_customers` comes from the close record, with no waived amount member.
   - Provisional month: `waived_customers` and `waived_live` per currency match B08's `waived`.
   - Under a provider filter both are omitted.
7. **Recorded path (R1, R2).**
   - After close, change the billing profile's issuance path (a new profile revision). The final month's `kind` and figures are unchanged.
   - A `direct`-path candidate gives `not_resale`, and `unknown` gives `not_resale`.
   - A candidate with no recorded profile path gives `issuance_path_unknown`.
   - The reason order is pinned by combinations.
8. **Percent (R5).**
   - Zero charge and negative charge with margin present give `charge_not_positive`, with `margin` still present.
   - The B08 parity test records B08's signed percent for the same negative charge.
9. **Close digest.** A close record whose stored customers no longer hash to its digest makes the month `unavailable` with `close_record_inconsistent`.
10. **Restart.**
    - After a server restart a closed month is `unavailable` with `candidates_not_retained`, and no partial figures appear.
    - A month missing only one ref is wholly `unavailable`.
11. **Parity with B08.** For an open month with sale-resale data, the provisional figures equal `GET /api/v1/bill-runs/{period}` run `charge` and `margin`. Chargeback and direct groups differ as specified.
12. **Billed keying.**
    - An unconverted candidate is counted under its recorded profile currency.
    - A candidate whose `Result.Currency` differs from it gives `billed_record_inconsistent`.
    - A missing profile currency gives `billing_currency_not_recorded`.
13. **Months.**
    - Every month of the range is listed in ascending order, whatever the filters.
    - A `no_bill_run` month is never zero.
    - `customers` is omitted at zero and counts distinct customers under the filters.
14. **Provider flag.**
    - `provider=~none` selects the not-recorded rows, and the rows carry `provider_recorded: false`.
    - A provider literally named `none` stays distinct.
    - `~` in any other position is a 422.
15. **Query validation.**
    - Each case answers 422: missing or empty `from`, `to` or `by`; bad forms; `to < from`; 13 months; a duplicate parameter; an unknown parameter; an `after` that does not decode or carries another `by`; an invalid `provider`.
    - The order against the auth refusals is pinned.
16. **Auth and dependencies.** 401, CSRF 403, permission 403, `authority_unavailable`, and closing journal unusable 503.
17. **Tenant.** Workspace B sees none of A's months, rows or totals. A `customer` filter with A's ID from B, and an unknown ID, give bodies that are byte-identical apart from `request_id` and `as_of`.
18. **Paging (R4).**
    - 250 rows give three pages with `next` chained, and no `next` on the last page.
    - **Mutation between pages.** Between page 1 and page 2:
      - close an open month, so the rows move from provisional to final;
      - rename a customer across the cursor position.
    - In both cases page 2 resumes at the first row after the cursor, never refuses, never repeats a row with an unchanged position, and shows the recomputed totals.
19. **Store index.** One request locks the candidate store once. A test counts the lock acquisitions through a test hook in `reports*_test.go` only, or this is asserted by review if no hook exists without a non-report file change.
20. **Contract.**
    - The OpenAPI document lists `/reports/margin` with every section 5.5 member.
    - The OpenAPI self-check test passes.
21. **Guards.** `TestSourceRules` (no comments, 1,500 lines) passes for the new files.

Console tests in `reports/*.test.ts(x)`:
- **Model.** Legacy key mapping; sub-row grouping per block; no arithmetic on amounts (amounts pass through as text to `moneyText`); the charge-column label follows `kind`.
- **Render.**
  - The three modes with identical amounts, where only the party nouns change.
  - EN, KO and AR, with RTL for Arabic.
  - Each section 7.2 state, including margin present with percent absent.
  - Final waived count without amount; provisional "Waived (live)".
- **Filters.** Customer options with the "{n} shown; more may exist" line. Provider options from the `by=provider` read, with "Provider not recorded".
- **Interaction.** The detail pane drill, the B08 month link, and focus restore on Back.

The ui-designer reviews the screen before implementation. The owner performs screen acceptance.

## 9. Files

**Within the allowed files.**

| File | Change |
|---|---|
| `apps/api/server/reports.go` | handler, query validation, cursor, admission, month states |
| `apps/api/server/reportsfigures.go` | store index, candidate collection (final and provisional), figure sets, FX checks and decomposition, rollups and paging |
| `apps/api/server/reportsopenapi.go` | the section 5.5 path document |
| `apps/api/server/reports*_test.go` | tests 1-21 |
| `apps/api/server/boundary.go` | `s.reportRoutes(mux)`, one line |
| `apps/api/server/openapi.go` | merge `reportReadPaths()`, about three lines |
| `apps/console/src/modules/analytics/pages/reports/**` | `Live.tsx`, `api.ts`, `model.ts`, `copy.ts`, parts, CSS and tests; replaces the stub `Screen.tsx` |

**Outside the allowed files (accepted under ROOT-1).**

| File | Why |
|---|---|
| `apps/console/src/app/live-screens.ts`, `app/ScreenBody.tsx` | switch R01 to the live body, as I01 did |
| `apps/console/src/app/interim-panels.ts` and its test | remove the R01 interim entry |
| `apps/console/src/planning/purposes.ts` | R01 purpose text per mode (today it promises export and period comparison) |
| `docs/ui/screens/R01/README.md` | publish the R01 spec, as each screen step does (`design.md:1185`) |
| `docs/ui/terminology/product-glossary.md` | the new terms in section 7.5 |
| `docs/features/HYB-492/design.md` | an S9.3 addendum recording the owner and root decisions |

- No module changes. Each file stays under 1,500 lines.
- `boundary.go` and `openapi.go` are also touched by the concurrent HYB-534 (S8.1a). Whichever merges second rebases (ROOT-8).

## 10. Questions and decisions

All OWNER and ROOT questions were decided on 2026-12-13, each as recommended. The owner decided OWNER-1 to OWNER-4 and root decided ROOT-1 to ROOT-9 (relayed by the coordinator). The decisions bind the implementation; section 9's outside-the-allowed-files list is accepted under ROOT-1. Root also decided four points raised by design review round 1 on 2026-12-13 (table below).

### OWNER (money and reporting rules)

| ID | Question | Recommendation | Decision |
|---|---|---|---|
| OWNER-1 | Which figures count? | Closed months: exactly the candidates the close record approved (Final, frozen). Open or close-pending months: the live current candidates as in B08 run totals (Provisional). The two are always separate rows and totals and are never summed. | decided 2026-12-13 by the owner, as recommended |
| OWNER-2 | Should R01 also show a margin in the billing currency by converting cost at the charge's recorded snapshot rate? That would create a cost conversion basis and a cost FX component. | No. Margin stays in the rating (source) currency, where cost already is (SP-03 rule 1). The FX difference is the selling side only: spread, FX fee and line rounding in the billing currency. Cost FX reads "Not applicable: cost is not converted". Revisit when a contract defines a cost conversion stage. | decided 2026-12-13 by the owner, as recommended |
| OWNER-3 | Does margin apply to internal chargeback? | No (P-5). A group whose billing profile path is `internal_chargeback` shows Cost and Charged back, and margin "Not applicable". S9.3 adds no "uncharged remainder" figure; that needs a definition of uncharged cost first. | decided 2026-12-13 by the owner, as recommended |
| OWNER-4 | Presentation of the three FX components (Q1). | Show "Converted at quoted rate + Spread + FX fee = Billed total" as an exact identity. Line rounding is shown as a third separate figure marked "included", never added again (glossary line 53). The spread amount is derived per line as `Amount − AtQuoted` from the recorded conversion. | decided 2026-12-13 by the owner, as recommended |

### ROOT (build-out choices)

| ID | Question | Recommendation | Decision |
|---|---|---|---|
| ROOT-1 | Widen the allowed files to the section 9 list? | Yes, the same set HYB-527 (I01) touched, plus the glossary and the design.md addendum. | decided 2026-12-13 by root, as recommended |
| ROOT-2 | Rights for the report? | `closingReadRights`, as B08 and the O04 money section use. No `view_cost`, because there is no line detail. | decided 2026-12-13 by root, as recommended |
| ROOT-3 | Tabs? | In-screen tabs By month, By customer and By provider. Every legacy key stays routable and lands on By month, with the pointers in section 7.3. `screens.json` stays unchanged. | decided 2026-12-13 by root, as recommended |
| ROOT-4 | Range bound and default? | At most 12 months. Default: six months ending at the newest bill-run period. Each extra month is one more cycle scan under the domain lock. | decided 2026-12-13 by root, as recommended |
| ROOT-5 | A closed month with a missing or changed candidate? | The whole month is `unavailable` (`candidates_not_retained`). It is never partly summed and never falls back to live figures. | decided 2026-12-13 by root, as recommended |
| ROOT-6 | Cost pools in R01? | Not in S9.3. Pool cost reaches customers only through allocation and candidates, so adding pool totals would count cost twice or show unattributed cost as customer cost. Record as residual R4. | decided 2026-12-13 by root, as recommended |
| ROOT-7 | Customer of a candidate? | `billRunCustomer` (contract revision 1), for parity with B08 and O04. Recorded as residual R8. | decided 2026-12-13 by root, as recommended |
| ROOT-8 | Merge order with HYB-534, which also edits `boundary.go` and `openapi.go`? | Whichever lands second rebases. Both edits are single additive lines. | decided 2026-12-13 by root, as recommended |
| ROOT-9 | Response naming: a `margin[]` group carrying `kind`, or a separate `chargeback[]` list? | `margin[]` with `kind`, mirroring the bill-run margin group, so one parser serves both. Round 1 adds the `path` key (ROOT-R2). | decided 2026-12-13 by root, as recommended |

### Root decisions on design review round 1

| ID | Point | Decision | Where |
|---|---|---|---|
| ROOT-R1 | Source of `kind` | The candidate's recorded `Input.Normalized.BillingProfile.Path`; `issuance_path_unknown` only when nothing is recorded. Former residual R7 removed. Decided 2026-12-13 by root on review finding R1. | 5.4, 6.3, test 7 |
| ROOT-R2 | Margin and transaction path | Margin applies only to resale, from the recorded `Input.Policy.Path`; `direct` gives `not_resale`. Existing policy (`product-glossary.md:1043`, `design.md:294`, P-5), not a new money rule. Decided 2026-12-13 by root. | A13, 5.4, 6.1, 7.2, test 7 |
| ROOT-R3 | Waived in final months | Count of waived customers from the close record only; no waived amounts for final months. Provisional months keep live waived amounts, labelled live. Decided 2026-12-13 by root. | 5.3, 6.3, 7.1, test 6 |
| ROOT-R6 | Drill links | Link to the B08 month only (`#/billing-runs/<YYYY-MM>`); no contract in the response. Decided 2026-12-13 by root. | 5.2, 7.1 |

## 11. Residuals

- **R1 candidate persistence.** Candidates are not journaled, so every closed month is `unavailable` after a restart until candidate persistence lands (HYB-205 F4). The close record itself survives.
- **R2 read cost.** The report scans up to 12 cycles of up to 10,000 targets under the exclusive domain lock. There is no cache, as for the bill-run reads (`design.md:1252`).
- **R3 issued totals.** Final figures come from the close snapshot, not from issued documents. Issued documents exist only on the sample seed.
- **R4 cost pools.** Pool, idle and unattributed cost are not in R01.
- **R5 stub functions.** Period comparison, saved views, report export, aging and recognition are not built. Their keys land on By month.
- **R6 B05 per-charge spread.** B05 still shows the spread as rates. The amount is in R01 per customer, provider and month, not per charge.
- **R8 customer revision.** The customer comes from contract revision 1, as on B08.
- **R9 single cost rule.** `candidate_input_cost` remains provisional pending owner confirmation (`design.md:1248`). If it changes, B08, O04 and R01 change together.
- **R10 SP-09 AI view** (`screen-binding-register.md:74`, remaining included quantity) is out of scope: the AI usage sources are deferred (`design.md:103`).
- **R11 B08 signed margin percent.** B08 (and the Home and O04 views built on it) shows a signed `margin_percent` for a negative charge (`billrunfigures.go:79-95`), while R01 omits it with `charge_not_positive`. Aligning B08 needs its own ticket and financial review.
- **R12 pages from different snapshots.** Pages of one listing may come from different snapshots; totals are recomputed per request (section 5.3).

## 12. Review record

| Round | Reviewer | Scope | Outcome |
|---|---|---|---|
| 0 | owner and root decisions | `d3503a2a` | OWNER-1 to OWNER-4 decided by the owner and ROOT-1 to ROOT-9 by root on 2026-12-13, all as recommended; recorded in section 10. No design content changed. |
| 1 | independent financial, public-contract and screen design review (via root) | `ba8afabd` | FAIL. BLOCKER B1 (group `Source` is a fraction, not a decimal). REQUIRED R1 (recorded issuance path), R2 (resale-only margin), R3 (waived in final months), R4 (cursor by sort position), R5 (percent for charge ≤ 0), R6 (month-only links), R7 (external references). Nine RECOMMENDED points. |
| 1 fold-in | author | this revision | B1: 3, 5.4, 6.1, 6.2, test 3. R1: 3, 4 (AS3 removed), 5.4, 6.3, test 7, former residual R7 removed. R2: A13, 3, 5.4, 6.1, 7.2, 7.4, test 7. R3: 5.3, 6.3, 7.1, test 6. R4: 5.1, 5.3, test 18, residual R12. R5: 5.4, 6.1, 6.3, 7.2, test 8, residual R11. R6: 5.2, 7.1, 7.2. R7: 7.0. Recommended: FX checks 6.2 and test 4; spread meaning 6.2; billed keying 5.4 and test 12; labels by `kind` 7.1 and 7.4; table blocks 7.1; months order 5.3; `customers` 5.3 and test 13; `~none` 5.1 and test 14; OpenAPI 5.5 and test 20; store index 5.2 and test 19; close digest 6.3 and test 9; filter sources 7.1; missing tests 8. Root decisions in section 10. Bounded re-review pending. |
| 2 | bounded re-review (via root) | `fd0fcd3d` | PASS. Recommendations: size the cursor from the real bounds, and state the whole-entry omission in `x-money`. Both folded in (5.3, 5.5); status set to `stable` for implementation. |

Verification: UNVERIFIED. No code was changed or run for this note. The line references were read at `36f598a4`. The external pages in section 7.0 were fetched on 2026-12-13.
