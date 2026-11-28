---
title: HYB-412 shared amount display design
status: stable
ticket: HYB-412
updated: 2026-11-28
---

# Goal

One shared way to show an amount, so that no screen shows a bare number.

Sources:
- the Amount meaning contract in `docs/features/HB-72/screen-structure.md`;
- `docs/planning/v1.16/ui-design.md` line 70;
- the FOCUS cost bases in `docs/planning/v1.16/requirements.md` line 129.

Revision 2 takes the independent design review's conditions C1 to C5. Revision 3 takes the re-review's R1 to R4. The change review's F1 adds the non-zero remainder rule.

# Axes (C1)

An amount has two separate axes.

**`meaning`** is the plan's stage or source. KO terms come from the plan; EN and AR are candidate copy.

| Key | KO | EN |
| --- | --- | --- |
| `provider-provisional` | 원본 잠정 | Provider original, provisional |
| `provider-final` | 원본 확정 | Provider original, final |
| `internal-cost` | 내부 원가 | Internal cost |
| `sales-planned` | 판매 예정 | Sales, planned |
| `sales-final` | 판매 확정 | Sales, final |
| `allocation` | 조직 배분 | Allocation |

**`costBasis`** is the FOCUS cost basis. It is optional, and valid only with `provider-provisional` or `provider-final`; the type enforces this. The KO label keeps the FOCUS term, pending terminology review.

| Key | KO | EN |
| --- | --- | --- |
| `billed` | BilledCost (공급자 청구 기준) | BilledCost |
| `effective` | EffectiveCost (실효 기준) | EffectiveCost |
| `list` | ListCost (정가 기준) | ListCost |
| `contracted` | ContractedCost (계약 단가 기준) | ContractedCost |

Credits, tax, discounts, commitments, refunds and marketplace fees are line components or separate transactions (requirements.md lines 167, 359 and 395). They are out of scope here and are not meanings. A sign alone never implies a credit.

# Value (C5)

The `value` is one of three things:
- **a decimal string** from the service, shown with its sign kept verbatim inside `bdi dir="ltr"`;
- **a HYB-411 `ValueMark`** for none, not aggregated, unmeasurable, unsupported or outcome unknown. The mark is rendered in the value's place, and the meaning and currency are still shown. Null or unknown is never shown as `0` or as an empty string.
- **a verified zero**, which must carry its basis. Any zero-equivalent display without a basis (`"0"`, `"0.00"`, `"-0"`) is shown with the "Zero not verified" mark and never as a bare 0.

# Display only (C2a)

- The browser does no arithmetic on amounts: no `Number(`, `parseFloat`, `Math.`, unary `+` or `Intl.NumberFormat` applied to an amount string anywhere under `shared/amount/`. A source test enforces this.
- The display value, the converted value and the rate all come from the service as strings.
- A property test with varied input checks that every digit run in the output appears in the input or in the fixed copy. It is proved by a planted defect.

# Rounding (C2b, R1, R2)

The preserved value and `exact` are the same field. It is canonical:
- ASCII digits;
- `.` as the decimal point;
- no grouping;
- an optional leading `-`.

Only the display string is normalised by locale. The service sends `rounded: boolean` in both variants, and the text "rounded for display" appears only when it is true.

In the permitted variant, the component also compares the display with the exact value as a consistency guard. If its result disagrees with the service's `rounded` flag, the mismatch mark is shown.

Equality is decided by string-only representation equivalence. No number is ever parsed. The display string is normalised:
1. Map Arabic-Indic and Eastern Arabic digits to ASCII.
2. Map the locale decimal separator (`.`, `٫`, or `,` for decimal-comma locales) to `.`.
3. Remove grouping separators (`,`, `٬`, thin and no-break spaces, `.` when it is the grouping separator).
4. Strip leading integer zeros, then trailing fractional zeros and a bare trailing separator. An empty integer part, or a result that is empty, becomes the canonical zero `0` before step 5.
5. Treat `-0` as `0`; otherwise keep the sign.

After normalisation:

| Result | What is shown |
| --- | --- |
| Equal | Not rounded |
| Different, and the display is a plausible rounding of the preserved value | "Rounded for display", with a dashed underline as the non-colour cue |
| Different otherwise | "Display does not match the preserved value", an alert mark. The value is never presented as merely rounded. |

A display is a plausible rounding of the preserved value under this string rule:
1. Let s be the display's fractional scale.
2. Let T be the preserved value truncated to s fractional digits.
3. The display is plausible only if the signs match, the preserved digits beyond scale s contain a non-zero digit, and the display equals T, or T plus one unit in the last place, computed by string increment.
4. A display with more fractional digits than the preserved value is a mismatch.

So `0.10` and `0.1` are equal, not rounded.

# Conversion (C3)

A converted line needs all of these from the service:
- the source currency and the target currency;
- the rate as an unrounded decimal string;
- the rate date;
- the FX snapshot reference;
- the converted value.

The line reads "≈ KRW 1,234,000 · 1 USD = 1,300.00 KRW · rate date 2026-10-31 · snapshot FX-2026-10-31-01".

If any piece is missing, the converted value is not shown. Instead, the line names the actual missing pieces, for example "Conversion not available: rate date and snapshot not stated".

The mismatch mark is shown when the source currency differs from the amount's own currency, or the target currency differs from the converted value's currency.

# Exact value (C4)

The input type has two variants:
- `{ exact: string, exactPermitted: true }`;
- `{ exactPermitted: false }`, which has no `exact` field.

| Variant | What renders |
| --- | --- |
| Permitted | A "Show exact" disclosure with the preserved decimal |
| Not permitted | The display value, then "rounded for display; exact value in permitted detail" only when the service's `rounded` is true. The exact string appears nowhere in the markup, including `aria-*`, `title` and hidden text. |

A test renders the not-permitted variant with a known exact string and checks it is absent from the HTML.

Binding requirement for later consumers: the service must not send the exact value to a user who is not permitted to see it. Hiding it in the UI is not access control.

# Missing pieces

- A missing meaning shows "Meaning not stated".
- A missing currency shows "Currency not stated".
- Neither is ever guessed.

# Shape

`apps/console/src/shared/amount/` contains:
- `amount-model.ts`: the types, `amountText`, `representationEqual` and `plausibleRounding`;
- `copy.ts`;
- `Amount.tsx`: an inline `span.amount` with the meaning (muted, 14 px), the optional cost basis, the currency code and value in `bdi dir="ltr"` with tabular figures, the rounding mark, the converted line and the exact disclosure;
- `amount.css`, imported by consumers;
- tests.

The AR term for "amount meaning" is unified as معنى المبلغ. The other spelling in the finance view is recorded for terminology review.

# Tests

- Six meanings and four cost bases are distinct in three languages.
- The type rejects a cost basis on a non-provider meaning (type-level check).
- Missing pieces are named.
- Representation equivalence:
  - `0.10` = `0.1`;
  - `1,234.50` = `1234.5`;
  - Arabic digits with `٫` equal the ASCII form;
  - `-0` = `0`;
  - `12.35` versus `12.346` is rounded;
  - `12.35` versus `98.1` is a mismatch.
  - `0.00` normalises to `0`.
  - `12.346` truncated to scale 2 and incremented gives the plausible `12.35`.
  - A display scale greater than the preserved scale is a mismatch.
  - A disagreement between the service flag and the guard shows the mismatch mark.
- A conversion missing any piece hides the converted value.
- The exact value is absent from the not-permitted markup.
- A null value renders a ValueMark.
- A bare `"0"` is not shown as 0.
- A negative value keeps its sign attached in AR.
- The source test finds no arithmetic.
- The digit property test with varied input passes, and is proved by a planted defect.

# First consumer and scope

This step adds the component and its tests only. Screens migrate one money group at a time, each with its own review.

# Review

| When | What is reviewed |
| --- | --- |
| Before implementation | This revision against C1 to C5 |
| After implementation | The change |
