---
title: HYB-424 step 2, scope selects offer only server-listed values
status: stable
ticket: HYB-424
updated: 2026-11-29
---

# Change

This step fixes gap 1 of the [trace](trace.md). The rule (HB-72 `screen-structure.md`, line 87) is that the scope bar shows only scopes the user may select.

## The shared part

`apps/console/src/shared/PermittedOptions.tsx` renders only the values the service listed. A value that came from the address and is not listed renders as one disabled option, labelled "Not available" (선택할 수 없음 in Korean, غير متاح in Arabic). This applies while the list is loading too.

- The value never appears as selectable text.
- The select keeps the address value, so the screen never pretends "All" is chosen.
- An earlier draft showed "Checking" while the list loaded. That label stayed forever when the read failed, so the draft was dropped.

## Screens that use it

| Screen | Selects |
| --- | --- |
| B01, B05–B08 | provider and period |
| B03, B04 | provider and period |
| U01, S04 | provider and period |
| O01 | legal entity |

B01 and B05–B08 used to add the address value to the options. The new part also replaces two other patterns:
- B04's fixed "VMware" fallback list while loading;
- the places where an unlisted value silently showed as "All".

B04 still defaults its query to VMware, because that is the on-prem cost-pool screen's default.

## O01

O01's entity select now shows the held option instead of the raw unknown ID. In the browser no held option appeared, because O01 appears to remove unknown linked IDs from the address first. That second part is inferred from reading the code and was not verified.

# Verification

- `tsc` clean. Console suite: 1,600 tests, 1,595 pass, 0 fail.
- New tests for `permittedChoice` and the rendered options. The O01 render test now expects the held option and no raw-ID option.
- `views-qa` for U01, S04, B01, B03–B08 and O01 in EN 1440, KO 1440 and AR 320: 98 passed, 0 failed. `organizations-qa`: 278 passed, 0 failed.
- In the browser, with `focus-provider=hidden-provider-x`, B08 and B05 render `hidden-provider-x | disabled | Not available`.
- Independent review: pass, with no blocking findings.
  - Its finding 3 was taken: the selects that silently fell back to "All" now use the part.
  - Its finding 6 was taken: the Korean wording changed from 확인할 수 없음 to 선택할 수 없음.
  - The server-side refusal of unlisted values is the authority. The trace read it; this review did not.
