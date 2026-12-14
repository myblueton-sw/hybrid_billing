---
type: Design
title: HYB-492 S9.3 R01 reports (cost, charge, margin and FX difference)
description: Design note for step S9.3 (HYB-535). It defines one read-only report route that aggregates cost, charge and margin by month, customer and provider from recorded charge candidates, keeps closed (final) and open (provisional) months apart, reports the FX difference as spread, FX fee and line rounding in the billing currency, and specifies the R01 screen in the three navigation modes and three languages. The owner and root decided all open questions on 2026-12-13 as recommended. Design only; independent financial, public-contract and screen review pending.
status: draft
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

## 3. Facts

**Charge candidates hold every figure the report needs.**
- A candidate envelope holds `Input`, `Result` and an optional `FXResult` (`approvalproducer.go:78-83`). Input lines carry `Cost` and `Currency` (`modules/rating/types.go:179-191`).
- The provider and account are recorded on the candidate's normalized binding: `Input.Normalized.Binding.Provider` and `.Scope` (`approvalnormalized.go:29-44`). The charge explanation already uses them as the candidate's provider (`billrunexplain.go:116-119`).
- `FXResult` is `{Currency, Total, Charges fx.Charges}` (`fxcapture.go:51-55`).
  - Each converted line records `Amount` (at the sales rate), `AtQuoted` (at the quoted rate), `Fee`, `Total` and `Rate` (`modules/fx/types.go:344-356`, `modules/fx/convert.go:110-123`).
  - Each group records `Amounts`, `Fees`, `AmountDifference`, `FeeDifference` and `Total = Amounts + Fees` (`modules/fx/types.go:374-388`, `convert.go:167-194`).
  - A capture conversion has exactly one group whose `Source` equals `Result.Total`, and every line is `converted` (`fxcapture.go:212-220`).
- Candidate records are never deleted from the store (no `delete` on `chargeCandidates.records`), but they live in memory and are not journaled (`s6-4a-design.md:286`, residual R4 there).

**The bill-run read already defines cost, charge and margin.**
- Charge is the candidate's `rating_total` per currency; cost is `candidate_input_cost`; margin groups by currency and cost basis (`billrunopenapi.go:18-25`, `billrunread.go:276-287`).
- Cost is the sum of every input line cost, and is absent when any line's currency differs from the rating currency (`billrunfigures.go:122-136`).
- Margin is `charge − cost`, and `margin_percent` is half-even to 2 decimals (`billrunfigures.go:79-95`, `:144-198`). The absent reason is `different_currencies_no_recorded_conversion` (`billrunfigures.go:12`).
- Run totals leave out waived rows, which are reported as `waived`, and keep held rows (`billrunfigures.go:200-218`; S2.2 addendum at `design.md:1250`).
- Arithmetic is exact decimal text on `big.Int` (`billrunfigures.go:22-77`).
- A current candidate is one the live rule keeps for the contract, billing profile and period (`billrunclose.go:41-80`).

**The close record freezes which candidates count.**
- On close, each target is recorded as waived, or as approved with its candidates `{candidate, candidate_digest, approval, approval_digest}` (`billrunclose.go:160-176`, `closinghost.go:58-81`). The close journal holds these refs, not amounts (`closingjournal.go:92`).
- A closed run keeps its status "whatever later facts say", and marks rows `changed_after_close` when current candidates differ (`billrunopenapi.go:14-16`, `billrunread.go:163-181`).
- Issuance completion checks the issued document against the close snapshot's candidates (`billrunissue.go:84-124`). Issued documents exist only on the sample seed (`billrunissue.go:86`).

**FX on the charge (S6.4a, merged in HYB-528).**
- Cost stays in the provider currency and is never converted. The rated charge is in the source currency (D1), and the billed charge is `FXResult.Total` in the billing currency (`s6-4a-design.md:210-218`).
- The bill-run margin stays in the rating currency and never uses a converted figure (`s6-4a-design.md:218`).
- No spread amount is recorded on its own. The spread per line is `Amount − AtQuoted` (`s6-4a-design.md:222`; `B05/spec.md:71`, `:125`).
- The line rounding difference is "already inside the billed total; disclosed only, never a separate line" (`product-glossary.md:53`).

**Rights, tenancy and modes.**
- Bill-run reads admit any one of `operate_closing`, `approve_closing` and `administer_installation` in the session workspace (`closingread.go:19`, `:276-288`). With those rights they show aggregate cost and margin. Line-level cost needs `view_cost` on `charge_candidate` (`billrunexplain.go:236-242`, `candidateread.go:430`).
- The customer hub gates its money section by the same closing rights (`customersbook.go:83`).
- Bill-run reads take the exclusive domain lock and take the workspace from the session (`billrunread.go:432-462`).
- The workspace profile is `msp`, `single_enterprise` or `group`. A billing profile's issuance path is `external_invoice` or `internal_chargeback` (`modules/organizations/types.go:14-48`, `:73-80`).
- The customer of a contract comes from its contract revision (`billrunread.go:215-224`). Party names come from `orgLabel` (`groupdrafts.go:82-87`).

**Console today.**
- R01 is a planning stub with seven tabs: summary, comparison, rows, views, exports, payment-terms and recognition (`screens.json:16-45`, `reports/Screen.tsx`). It shows no figures.
- The interim panel registry lists R01 for S9.3 (`apps/console/src/app/interim-panels.ts:99-112`).
- Live screens are switched in `app/live-screens.ts` and `app/ScreenBody.tsx`; I01 did this in HYB-527.
- Money is formatted from strings with half-even display rounding (`billing-runs/runs-model.ts:165-177`).

## 4. Assumptions

- **AS1.** One candidate prices one provider account, so a candidate's provider is its binding's provider (P-13, `design.md:1157`). A legacy synthetic candidate without a binding has an empty provider and is reported as "Provider not recorded".
- **AS2.** An unconverted candidate's rating currency equals the billing currency. FX binds exactly when the billing-profile currency differs from the policy currency (`fxcapture.go:67-70`, `:72`, `s6-4a-design.md:56`).
- **AS3.** A candidate's issuance path does not change after capture. The report reads the billing profile's current path; see residual R7.
- **AS4.** The S2.2 cost rule `candidate_input_cost` is still provisional and awaits owner confirmation (`design.md:1248`). R01 reuses it unchanged and names it in the response.

## 5. Read contract

### 5.1 Route and parameters

`GET /api/v1/reports/margin`

| Parameter | Required | Form | Rule |
|---|---|---|---|
| `from` | yes | `YYYY-MM` | first month, inclusive |
| `to` | yes | `YYYY-MM` | last month, inclusive; `to ≥ from`; at most 12 months in the range (ROOT-4) |
| `by` | yes | `month`, `customer` or `provider` | the row dimension |
| `customer` | no | ID pattern `^[A-Za-z0-9._:-]{1,128}$` | keeps one customer's candidates |
| `provider` | no | same pattern, or the literal `none` for "Provider not recorded" | keeps one provider's candidates |
| `after` | no | a row `cursor` from the previous page | page cursor |

- Each parameter appears at most once and is never empty. Any other parameter, a duplicate, a malformed value, `to < from`, a range over 12 months, or an `after` that names no row answers `422 invalid_request`.
- **Check order** (each refusal tested against its neighbour): session `401 unauthenticated`; CSRF `403 csrf_failed`; access `403 permission_denied` or `503 authority_unavailable`; closing read rights; query `422`; closing journal unusable `503 dependency_unavailable`. This is the bill-run read's order (`billrunread.go:432-462`).

### 5.2 Rights and tenant isolation

- **Admission.** Any one of `closingReadRights` in the session workspace, as for B08 and the O04 money section (ROOT-2). No new right.
- **Detail.** The response holds aggregates only. No input line, SKU or line-level cost is returned, so `view_cost` is not required, as on the bill-run read.
- **Workspace.** The workspace comes from the session only. Cycles, close records, candidates (keyed `[workspace, id]`) and organizations are read for that workspace.
- **Filters reveal nothing.** A `customer` or `provider` filter naming another workspace's party, or a party that does not exist, gives the same empty `rows` and zero-count `months` as any value with no match. The bodies differ only in `request_id`, and a test pins this.
- **FX registry.** The report reads only the recorded `FXResult` on the candidate. It never calls the FX registry, so the registry's boot-workspace bound (`fxcapture.go:90-96`) does not apply.
- **Lock.** The read takes the exclusive domain lock, as the bill-run reads do.

### 5.3 Response

```json
{
  "schema": 1, "read_only": true,
  "amount_basis": "rated_candidate_total", "cost_rule": "candidate_input_cost",
  "by": "customer", "from": "2026-07", "to": "2026-12", "as_of": "...",
  "months": [
    {"period": "2026-11", "state": "final", "customers": 4, "waived": [{"currency": "USD", "amount": "120"}]},
    {"period": "2026-12", "state": "provisional", "customers": 4, "waived": []},
    {"period": "2026-10", "state": "no_bill_run"},
    {"period": "2026-09", "state": "unavailable", "reason": "candidates_not_retained"}
  ],
  "rows": [
    {"cursor": "...", "basis": "final",
     "customer": "cust-1", "customer_name": "...",
     "figures": {
       "candidates": 3,
       "margin": [{"currency": "USD", "cost_basis": "billed", "kind": "sale",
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

- **`months`.** Every month of the range appears once, in ascending order, whatever the filters.
  - `final`: the run is closed.
  - `provisional`: the run is open, or its close is pending.
  - `no_bill_run`: no cycle exists for the month. This is never shown as zero.
  - `unavailable`, with `reason`: a closed month whose figures cannot be rebuilt (section 6.3).
- **`rows`.** One row per dimension value and basis. A customer with closed and open months in the range has two rows, `final` and `provisional`, and the two are never summed.
  - The key member is `month`, `customer` (with `customer_name`) or `provider`, by `by`.
  - Rows sort by key, then `final` before `provisional`. Month keys sort ascending; customers sort by name, then ID; providers sort by name, with `none` last.
  - Pages hold at most 100 rows. `next` is the last row's `cursor` when more rows follow.
- **`totals`.** Totals cover every row of the filtered range, not just the page. They are split into `final` and `provisional` and come from the same snapshot as the rows.
- **Empty and absent.** Every figure list is an array, possibly empty. An absent figure is omitted and carries an `absent_reason`. It is never `"0"`.
- **Additive members.** `schema` stays 1 for later additive members.

### 5.4 Figure sets

`figures.margin[]` is keyed by `(currency, cost_basis, kind)`. It is the bill-run margin group with one more key.
- `currency` is the rating currency, which is the source currency under Q2. `cost_basis` is the candidate's recorded basis.
- `kind` is `sale` when the candidate's billing profile path is `external_invoice`, and `chargeback` when it is `internal_chargeback` (OWNER-3).
- `charge` is the sum of `Result.Total`, and `cost` is the sum of `candidate_input_cost`.
- `margin` and `margin_percent` are present only when `kind` is `sale` and every candidate in the group is costable.
- `absent_reason` is one of these, tested in this order:
  - `issuance_path_unknown`: the billing profile cannot be read; `kind` is then `unknown`, the conservative zero value;
  - `not_a_sale`: the group is chargeback;
  - `different_currencies_no_recorded_conversion`: the existing reason.
- A chargeback group keeps `charge` and `cost`, so the console can label them "Charged back" and "Cost".

`figures.billed[]` is keyed by billing currency.
- `converted` is the sum of `FXResult.Total` over converted candidates.
- `not_converted` is the sum of `Result.Total` over unconverted candidates whose rating currency is this currency (AS2).
- `total = converted + not_converted`, in one currency.

`figures.fx[]` is keyed by `(source_currency, currency)` and covers converted candidates only. All its amounts except `source_total` are in the billing `currency`.
- `source_total`: the sum of the group `Source` (equal to `Result.Total`), in `source_currency`.
- `at_quoted`: the sum over lines of `AtQuoted`.
- `spread`: the sum over lines of `Amount − AtQuoted`, signed.
- `fee`: the sum over lines of `Fee`, which equals the sum of group `Fees`.
- `billed`: the sum of `FXResult.Total`.
- `rounding_amount`, `rounding_fee`: the sums of group `AmountDifference` and `FeeDifference`.
- `snapshots`: the distinct snapshot IDs, at most 20. With more, `snapshots_truncated` is true.
- `absent_reason` (entry level, with the amounts omitted):
  - `spread_not_recorded`: a line has no `AtQuoted`;
  - `fx_record_inconsistent`: the identity check in section 6.2 fails.

`figures.candidates` is the number of candidates counted.

## 6. Money arithmetic

### 6.1 Rules

1. **Exact decimals.** Every amount is parsed with `parseBillRunAmount` and added with `billRunAmount.plus` (`billrunfigures.go:27-50`). No binary floating point is used. Output trims trailing zeros, as the bill-run read does (`billrunfigures.go:52-77`).
2. **One currency per sum.** Every sum is keyed by its currency. No code path adds two amounts whose currency keys differ.
   - Cost and charge are summed in the rating currency, billed and FX in the billing currency.
   - A `margin[]` group never mixes currencies or cost bases.
3. **Margin.** `margin = charge − cost` within one `(currency, cost_basis, kind = sale)` group; `margin_percent = margin / charge × 100`, half-even to 2 decimals, absent when charge is zero (`billrunfigures.go:79-95`). No converted figure enters margin (A6, `s6-4a-design.md:218`).
4. **No current rate.** The FX figures are sums of amounts recorded at capture. Nothing is multiplied by a rate at read time.
5. **No cost conversion.** Cost is never converted (SP-03 rule 1). The report shows no billing-currency margin and no cost FX component (OWNER-2).
6. **Rollups.** For each basis, the `month`, `customer` and `provider` rollups of the same filtered range give identical `totals`. Each total is the sum of its candidates, never a sum of rounded displays.

### 6.2 FX difference

For one converted candidate, with line `i` of `FXResult.Charges.Lines` and its single group `g`:

```
billed      = g.Total                       (= FXResult.Total)
g.Total     = g.Amounts + g.Fees            (convert.go:185)
g.Amounts   = Σ Amount_i ;  g.Fees = Σ Fee_i
spread_i    = Amount_i − AtQuoted_i
⇒ billed    = Σ AtQuoted_i + Σ spread_i + Σ Fee_i
            = at_quoted + spread + fee
```

- **Checks.** Before using the candidate, the report checks, all in the billing currency:
  - `g.Total == Σ Amount_i + Σ Fee_i`;
  - `g.Source == Result.Total`;
  - every line is `converted` with the group's currency.
  - A failure gives `fx_record_inconsistent` for that candidate's entry. `billed.converted` still reports `FXResult.Total`, because that is the recorded approval amount (`s6-4a-design.md:219`).
- **Three components (Q1).** Spread, FX fee and line rounding are reported as three separate signed figures.
  - Spread and FX fee are additive parts of `billed` beside `at_quoted`.
  - Line rounding (`rounding_amount`, `rounding_fee`) is already inside `at_quoted + spread + fee`. It is disclosed, never added again, never netted and never a line of its own (`product-glossary.md:53`). OWNER-4 asks the owner to confirm this presentation.
- **Signs.** Negative lines (credits, discounts) keep their signs. A negative spread means the sales rate was below the quoted rate.
- **SP-03 rule 3.** The cost basis is never converted, so the only FX difference is the selling side. `cost FX` shows "Not applicable: cost is not converted" (OWNER-2).
- **B05 R2.** This gives the spread amount per customer, provider and month. B05 keeps showing the spread as rates per charge; residual R6.

### 6.3 Which figures count

| Month state | Candidates counted | Label |
|---|---|---|
| Closed (close record `closed`) | Exactly the close record's `approved` customers' `{candidate, candidate_digest}` refs, looked up in the candidate store whether or not they are still current; waived customers are left out and reported in `months[].waived` | Final |
| Open, or close pending | The current candidates of every target row except waived rows, as in B08 run totals; held rows stay in | Provisional |
| No cycle | none | No bill run |

- **Final is frozen.** A recapture or rate change after close does not change a final month (SP-03 rule 6). B08 meanwhile shows `changed_after_close`.
  - **Digest check:** each ref's record must exist with the same digest.
  - If any ref of the month is missing or differs, the whole month is `unavailable` with `candidates_not_retained`, and none of its candidates are counted. A month is never partly summed. After a restart this is the expected state of every closed month, because candidates are not journaled (residual R1).
- **Provisional parity.** For an open month with no filter, the provisional totals equal B08's run `charge` and `margin`, apart from the added `kind` key.
  - **Chargeback groups.** Under `kind = chargeback`, B08 shows a margin, but R01 reports `not_a_sale`. A test pins equality for sale-only data and the difference for chargeback.
  - The report reads no approval evidence, so it does not repeat B08's evidence checks.
- **Issued documents** are not a separate source. They are checked against the same close snapshot (`billrunissue.go:110-117`) and exist only on the sample seed (residual R3).
- The label comes from the server. The console never decides final or provisional.

## 7. R01 screen

### 7.1 Structure (MSP primary)

The screen follows section 4.0 of design.md and `.agents/rules/service-screen-style.md`: full viewport width, no decorative borders or accent strips, and states shown in words and weight.

1. **Title.** "Reports" (menu label equals title). First heading: "Cost, charge and margin".
2. **Scope bar.** From and To months (default: the six months ending at the newest bill-run period, else the current month), Customer, and Provider. A change applies at once and clears the selection.
3. **One notice line.** "Final months come from the close record. Open months are provisional and shown apart. Currencies are never added together." An "About this data" disclosure holds the cost rule, the amount basis, the as-of time and the cost-basis meaning.
4. **Visible tabs.** By month, By customer, By provider. These are in-screen tabs, as in B09 (`approval-inbox/inbox-model.ts:4-15`). Legacy keys stay routable (section 7.3).
5. **Totals.** Two blocks, Final and Provisional. A block with no candidates is not shown. Each block shows, per currency:
   - "Cost ({basis})", "Charge (rated)", "Margin" and "Margin %";
   - "Billed total ({billing currency})";
   - an "FX difference" group: Spread, FX fee, and "Line rounding (included)".
6. **Table.** One row per key and basis. A row with several currencies shows one sub-row per currency, with the name cell spanning them.
   - Columns: name, Basis (Final or Provisional), Currency, Cost, Charge, Margin, Margin %, Billed total, Spread, FX fee.
   - Money is right-aligned in tabular numerals with its currency code, at currency precision, with "Show exact" for source precision.
   - The By month tab also lists `no_bill_run` and `unavailable` months as rows with words and no amounts.
7. **Detail pane** (1280 px and wider; a full page with Back below that). It opens for the selected row.
   - The other two dimensions, through the same route with that row's filter: for a customer, by month and by provider.
   - The FX decomposition per currency pair, set as one equation: "Converted at quoted rate + Spread + FX fee = Billed total". Line rounding appears beneath it with the glossary's included note. The snapshot list is in an "Evidence" disclosure.
   - Links: B08 month (`#/billing-runs/<YYYY-MM>`), the charge explanation per contract (`#/billing-runs/<YYYY-MM>/<contract>`), and B05 converted charges.

### 7.2 Absent, empty and failure states

| Case | Shown |
|---|---|
| `no_bill_run` month | "No bill run for {month}. Not calculated; this is not a zero." |
| `unavailable` month | "Figures for {month} cannot be rebuilt: the calculations it closed with are no longer held. The close record is unchanged." |
| `not_a_sale` | Margin cell "Not applicable", note "Internal chargeback is not a sale" |
| `issuance_path_unknown` | Margin cell "—", note "The billing profile could not be read" |
| `different_currencies_no_recorded_conversion` | Margin cell "—", the existing B08 text |
| `spread_not_recorded` | Spread "—", note "This conversion did not record the quoted-rate amount" |
| `fx_record_inconsistent` | FX group "—", note "The recorded conversion does not add up; open the charge explanation" |
| No FX in scope | FX group text "No converted charges in this scope" |
| Filter matches nothing | "No calculated charges match these filters." |
| `401` / `403` / `503` | The shared session, permission and retry states. A failed read never renders zeros. |

### 7.3 Routable legacy keys

The keys `summary`, `comparison`, `rows`, `views`, `exports`, `payment-terms` and `recognition` stay routable and land on By month. `screens.json` is unchanged (ROOT-3).
- `payment-terms` lands with a one-line pointer to Home "Due dates and overdue".
- `recognition` lands with a pointer to the B08 month details.
- `comparison`, `views` and `exports` land with "Not part of this report yet" (residual R5).

### 7.4 Modes

The mode comes from the session's workspace profile (P-4). It changes labels only; the server response and amounts are identical in all three modes, and a test pins this.

| Element | MSP (`msp`) | Enterprise (`single_enterprise`) | Group (`group`) |
|---|---|---|---|
| Customer tab and column | By customer / Customer | By department / Department | By group company / Group company |
| Charge column | Charge (rated) | Charged back (rated) | Charge (rated) |
| Margin columns | Margin, Margin % | shown only when a `sale` group exists in scope; otherwise hidden, and one sentence says that margin applies only to sales | as MSP |
| Run noun in links | bill run | chargeback run | bill run |

- **Margin in enterprise mode** is decided by data, not by mode. Chargeback groups carry `not_a_sale` from the server, which is OWNER-3. A chargeback group never shows a relabelled margin or an uncharged remainder (P-5).
- **Group mode** reports no intercompany settlement (`design.md:285`).

### 7.5 Languages

- Copy lives in `reports/copy.ts` with EN, KO and AR tuples. It reuses the glossary terms Margin (마진, الهامش), Margin % (마진율), Rated total and Billed total (B05 `conversion-copy.ts:24-27`, `:92`), Spread (스프레드), FX fee (환산 수수료) and Line rounding difference (행 반올림 차이, `product-glossary.md:53`).
- New terms need glossary entries before release (ROOT-1):
  - Final / Provisional (확정 / 잠정);
  - Converted at quoted rate (고시 환율 환산액);
  - Spread amount (스프레드 금액);
  - No bill run (청구 실행 없음).
- Arabic renders `dir="rtl"`. Amounts and currency codes are isolated LTR runs. Months use the ISO `YYYY-MM` form in all languages.
- KO and AR stay AI drafts until native-language review (`terminology.md` rule 7).

## 8. Planned tests

Server tests use synthetic data: USD source, KRW billing profile, quanta USD 0.01 and KRW 1. Files are `apps/api/server/reports*_test.go`.

1. **Property: currency consistency (200 seeds).** Random candidates over 3 currencies, 2 cost bases, both kinds, negative lines and 1 to 6 months.
   - Each output sum equals the sum of its candidates in that currency key.
   - No output currency is absent from the inputs.
   - Margin equals charge minus cost per group.
   - The three rollups give identical totals per basis.
2. **Property: FX identity (200 seeds).**
   - `billed = at_quoted + spread + fee` per pair.
   - Rounding is not part of the sum, and `|rounding_amount| ≤ lines × quantum`.
   - Signs are preserved.
   - A tampered `g.Total` gives `fx_record_inconsistent`.
3. **Final versus provisional.**
   - Close a month. Then recapture a contract after close: the final figures are unchanged, and B08 shows `changed_after_close`.
   - A pending close stays provisional.
   - Waived customers are left out with `waived` per currency; held rows stay in the provisional figures.
4. **Restart.** After a server restart, a closed month is `unavailable` with `candidates_not_retained`, and no partial figures appear. Another closed month whose refs are missing in only one candidate is also wholly `unavailable`.
5. **Parity with B08.** For an open month with sale-only data, the provisional totals equal `GET /api/v1/bill-runs/{period}` run `charge` and `margin`. A chargeback group shows `not_a_sale` in R01 while B08 shows a margin.
6. **Margin reasons.** `not_a_sale`, `issuance_path_unknown` (profile unreadable) and `different_currencies_no_recorded_conversion`, each on its own and in combination, to pin the reason order.
7. **FX scenarios.** A converted v10 candidate and a converted v9 candidate both appear in `fx`. An unconverted candidate appears in `billed.not_converted` only. `spread_not_recorded` is tested on a line without `AtQuoted`.
8. **Months.** Every month of the range is listed. A `no_bill_run` month is never zero. Filters do not remove months.
9. **Query validation.** Missing or empty `from`, `to` or `by`; bad forms; `to < from`; 13 months; a duplicate parameter; an unknown parameter; a bad `after`; an invalid `provider` pattern. Each answers 422, and the order against auth refusals is pinned.
10. **Auth and dependencies.** 401, CSRF 403, permission 403, `authority_unavailable`, and closing journal unusable 503.
11. **Tenant.** Workspace B sees none of A's months, rows or totals. A `customer` filter with A's ID from B, and an unknown ID, give byte-identical bodies apart from `request_id`.
12. **Paging.** 250 rows give three pages. `totals` are identical on every page. `next` is chained and absent on the last page.
13. **Contract.** The OpenAPI document lists `/reports/margin` with `x-admission`, `x-scope`, `x-money` and `x-months`. The OpenAPI self-check test passes.
14. **Guards.** `TestSourceRules` (no comments, 1,500 lines) passes for the new files.

Console tests in `reports/*.test.ts(x)`:
- **Model:** legacy key mapping; row grouping by currency; no arithmetic on amounts in the console (amounts pass through as text to `moneyText`).
- **Render:** the three modes with identical amounts; EN, KO and AR with RTL; each section 7.2 state.
- **Interaction:** the detail pane drill and focus restore on Back.

The ui-designer reviews the screen before implementation. The owner performs screen acceptance.

## 9. Files

**Within the allowed files.**

| File | Change |
|---|---|
| `apps/api/server/reports.go` | handler, query validation, admission, month states |
| `apps/api/server/reportsfigures.go` | candidate collection (final and provisional), figure sets, FX decomposition, rollups and paging |
| `apps/api/server/reportsopenapi.go` | the path document |
| `apps/api/server/reports*_test.go` | tests 1-14 |
| `apps/api/server/boundary.go` | `s.reportRoutes(mux)`, one line |
| `apps/api/server/openapi.go` | merge `reportReadPaths()`, about three lines |
| `apps/console/src/modules/analytics/pages/reports/**` | `Live.tsx`, `api.ts`, `model.ts`, `copy.ts`, parts, CSS, tests; the stub `Screen.tsx` is replaced |

**Outside the allowed files (ROOT-1).**

| File | Why |
|---|---|
| `apps/console/src/app/live-screens.ts`, `app/ScreenBody.tsx` | switch R01 to the live body, as I01 did |
| `apps/console/src/app/interim-panels.ts` and its test | remove the R01 interim entry |
| `apps/console/src/planning/purposes.ts` | R01 purpose text per mode (today it promises export and period comparison) |
| `docs/ui/screens/R01/README.md` | publish the R01 spec, as each screen step does (`design.md:1185`) |
| `docs/ui/terminology/product-glossary.md` | the new terms in section 7.5 |
| `docs/features/HYB-492/design.md` | an S9.3 addendum recording the owner decisions |

No module changes. Each file stays under 1,500 lines. `boundary.go` and `openapi.go` are also touched by the concurrent HYB-534 (S8.1a); whichever merges second rebases (ROOT-8).

## 10. Questions and decisions

All OWNER and ROOT questions were decided on 2026-12-13, each as recommended. The owner decided OWNER-1 to OWNER-4 and root decided ROOT-1 to ROOT-9 (relayed by the coordinator). The decisions bind the implementation; section 9's outside-the-allowed-files list is accepted under ROOT-1.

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
| ROOT-9 | Response naming: a `margin[]` group carrying `kind`, or a separate `chargeback[]` list? | `margin[]` with `kind`, mirroring the bill-run margin group, so one parser serves both. | decided 2026-12-13 by root, as recommended |

## 11. Residuals

- **R1 candidate persistence.** Candidates are not journaled, so every closed month is `unavailable` after a restart until candidate persistence lands (HYB-205 F4). The close record itself survives.
- **R2 read cost.** The report scans up to 12 cycles of up to 10,000 targets under the exclusive domain lock. There is no cache, as for the bill-run reads (`design.md:1252`).
- **R3 issued totals.** Final figures come from the close snapshot, not from issued documents. Issued documents exist only on the sample seed.
- **R4 cost pools.** Pool, idle and unattributed cost are not in R01.
- **R5 stub functions.** Period comparison, saved views, report export, aging and recognition are not built. Their keys land on By month.
- **R6 B05 per-charge spread.** B05 still shows the spread as rates. The amount is in R01 per customer, provider and month, not per charge.
- **R7 issuance path.** `kind` uses the billing profile's current issuance path, not a revision recorded on the candidate.
- **R8 customer revision.** The customer comes from contract revision 1, as on B08.
- **R9 single cost rule.** `candidate_input_cost` remains provisional pending owner confirmation (`design.md:1248`). If it changes, B08, O04 and R01 change together.
- **R10 SP-09 AI view** (`screen-binding-register.md:74`, remaining included quantity) is out of scope: the AI usage sources are deferred (`design.md:103`).

## 12. Review record

| Round | Reviewer | Scope | Outcome |
|---|---|---|---|
| 0 | owner and root decisions | `d3503a2a` | OWNER-1 to OWNER-4 decided by the owner and ROOT-1 to ROOT-9 by root on 2026-12-13, all as recommended; recorded in section 10. No design content changed. |
| 1 | independent financial, public-contract and screen design review | this revision | pending |

Verification: UNVERIFIED. No code was changed or run for this note. The line references were read at `36f598a4`.
