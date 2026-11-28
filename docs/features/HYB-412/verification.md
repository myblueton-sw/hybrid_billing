---
title: HYB-412 shared amount display verification
status: stable
ticket: HYB-412
updated: 2026-11-28
---

# Built

The shared amount display lives in `apps/console/src/shared/amount/`:

| File | Content |
| --- | --- |
| `copy.ts` | Six meanings and four FOCUS cost bases, plus the notes; KO from the plan, EN/AR as candidate copy |
| `amount-model.ts` | String-only normalisation, representation equivalence, plausible rounding with the non-zero remainder rule, zero equivalence and `amountText` |
| `Amount.tsx` | The display. It renders a HYB-411 ValueMark for marks and for a verified zero. |
| `amount.css` | Styles |
| Tests | `amount.test.ts` and `amount-render.test.tsx` |

No screen consumes it yet. Screens migrate one money group at a time, each with its own review.

Binding notes for the first consumer:
- Derive the decimal-comma flag from the service's format metadata.
- The service must not send the exact value to a user who is not permitted to see it.
- The service supplies the display, rounding flag, rate and converted values.

# Verification

`tsc` is clean. Console tests: 1,538 total, 1,533 pass, 0 fail, 5 skipped.

The amount tests cover:
- **Axes:** meanings and cost bases are distinct, and a cost basis is accepted only on a provider meaning (type-level check).
- **Equivalence:** representation equivalence, including Arabic digits, `٫`, decimal comma and `-0`.
- **Plausible rounding:** truncation or one unit up with carry. These are rejected:
  - an exact value with no remainder;
  - a larger display scale;
  - a different sign.
- **Rounding flag and guard:**
  - Mismatch wins over every other note.
  - A rounding to zero shows as rounded.
  - The not-permitted path can show both notes.
- **Zero:** any zero-equivalent display without a basis is flagged. A verified zero must be zero, and must also match the exact value when the exact value is permitted.
- **Conversion:** any missing piece hides the converted value and is named. Currency crossings are caught.
- **Exact value:** absent from the markup unless `exactPermitted` is exactly `true`, tested with false, "false", 1, "true" and undefined.
- **Property test:** every digit run in the output comes from the input. Planting "31337" made it fail.
- **Source test:** no `Number(`, `parseFloat`, `parseInt`, `Math.`, `Intl.NumberFormat`, `toFixed` or unary plus in the amount folder.

# Reviews

The independent financial-display review ran in four rounds:
1. The design review set conditions C1 to C5. Revision 2 took them.
2. The re-review of revision 2 left R1 to R4. Revision 3 took them.
3. The change review raised F1 to F7. F1 was a must-fix: a wrong value could pass as "rounded".
4. The re-review of F1 to F7 passed.

The optional items N1 to N3 were taken as well.

# Open

- Native review of the EN and AR copy.
- A terminology review of the KO cost-basis labels and the two AR spellings of "amount meaning".
- The first consumer, a money screen group, with its own review.
