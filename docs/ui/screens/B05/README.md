---
type: ScreenImplementation
title: B05 Exchange rates and rounding
description: Current implementation of B05 on live FX, with the converted-charges view for FOCUS v10 charges, its item IDs, the changed approval-history tab and links to the specification.
status: draft
ticket: HYB-533
updated: 2026-12-13
tags: [HYB-492, HYB-533, B05, fx, conversion, console]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s6-4a-design.md
---

# B05 Exchange rates and rounding

HYB-533 (HYB-492 step S6.4b) puts B05 on the live FX capture that S6.4a (HYB-528) added for FOCUS v10 charges. The FX records tab gains a "Converted charges" view, corrected once after the HYB-533 screen review. It lists the charges the server converted, with the rated and billed totals as two separate figures, and shows the spread, fee and rounding of each conversion separately. The behavior is described in the [specification](spec.md).

Code: `apps/console/src/modules/pricing/pages/fx-records/` (live views) and `apps/console/src/modules/pricing/pages/fx-rounding/` (browser review tabs). Route `#/exchange-rates?view=records&fx=charges`.

## Items

| Item | Behavior |
| --- | --- |
| B05:records:view:charges | "Converted charges" view in the FX records navigation, second after "Status and settings" |
| B05:charges:steps | One-sentence lead that prices stay in the source currency (owner decision Q2); the four steps that convert a charge, each with a link, in a closed section after the list, shown open when no candidate is converted |
| B05:charges:refusals | The FX refusals of a charge calculation in a closed section, each with a plain explanation, the next step and the code shown with the refusal. Includes `source_currency_mixed`, whose text also appears in the Charges capture panel and the billing-setup propose and approve panels |
| B05:charges:list | Five columns: candidate ID as the open control, customer (department or group company by mode), charge period, Rated total (source currency), Billed total (billing currency). Snapshot column only at a container of 1100 px or more. Pages of 50 with "N shown; end of list" or "N shown; more below" and the unconverted count, never as zero |
| B05:charges:totals | "Rated and billed totals": two side-by-side cells, "Rated total USD" and "Billed total KRW" (enterprise: "Chargeback total"), each with its own currency and meaning (owner decision Q8); never summed; a missing rated total reads "Not recorded" |
| B05:charges:components | Spread, FX fee and rounding as three separate parts (owner decision Q1). Fee total and line rounding differences come from the bill run's recorded conversion, linked to that bill run; when they cannot be read the screen says why and shows "Not recorded", never zero |
| B05:charges:rate | Snapshot ID and state, applied policy and version, rate date used and the conversion request; a snapshot with several or no matching billing rates says so |
| B05:approvals:live | The browser review tab "Approval history" points to the live approvals in FX records instead of saying none is connected |

The existing items `B05:records:view:overview`, `rates`, `fetches`, `policies`, `snapshots`, `calendars` and `postings` are unchanged.

## Changed statements

- The approval-history tab said "No authoritative approval history is connected". FX approvals of rates, policies and snapshots are recorded on the server, so the tab now links to them.
- The demo walkthrough row 3g says FX capture with FOCUS (v10) charges is refused. After S6.4a that is no longer true; B05 shows the converted charges instead. The walkthrough file is outside this step's allowed files (residual R3 in the specification).

## Verification

The specification has the verification record. No owner screen acceptance is claimed.
