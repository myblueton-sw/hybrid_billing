# Usability

1. **What you can do comes before what exists.** State the viewer's rights and available actions once, high on the page, before area content.
2. **Every unavailable action says why,** as text in the place where the action would be.
3. **Unknown and withheld are kept distinct from empty and 0.** Missing data is never shown as none, empty, 0 or an error; fail closed without claiming a false fact.

These rules apply to every service screen, alongside `service-screen-style.md`, `design-system.md`, `screen-review.md` and the terminology guide.

## Controls

- No control that does nothing. Do not offer a filter, option or button whose result would match everyone, no one or nothing; state the reason as text instead.
- Do not render a control that cannot act in the current state when a sentence explains the state better.
- When a control must stay visible but blocked, use `aria-disabled="true"`, keep it focusable and point `aria-describedby` at the reason. Do not use native `disabled` or `select[disabled]`: it drops the control from the focus order, so the reason cannot be found.
- Selections are keyed by stable IDs, never by names or row positions.

## State and counts

- Show state in words and weight, never colour alone, and with no decorative borders or accent strips.
- Counts never claim a total. Use wording such as "{n} shown; more may exist" or "{n} shown; end of list", and report where a bounded scan stopped.
- Do not show a count at zero; say that no items are shown.
- Announce outcomes in a live region; a failed action stays visible and never reads as saved.

## Data and privacy on screen

- Do not write personal identifiers to `localStorage` or `sessionStorage` without a root decision and a stated storage boundary (`tenant-security.md`).
- Labels and copy follow the product glossary and technical-writing review; English, Arabic and Korean are first-class.

## Verification

- Design review and source inspection are not owner screen acceptance. The owner performs screen and browser verification (`screen-review.md`).

## Provenance

Reconstructed under HYB-465 on 2026-12-02 because the original local-only file was unavailable. Rules 1 and 3 keep lines 3 and 5 so existing citations stay correct. Sources: `docs/features/HYB-310/visual-spec.md:71` (`usability.md:3`, unavailable actions say why), `:150` and `:497` (`usability.md:5`); `docs/features/HYB-310/plan.md:353`; `docs/features/HYB-294/plan.md:174`, `:229-233`; `docs/features/HYB-300/plan.md:127`, `:731`; `docs/features/HYB-323/plan.md:317`; `docs/features/HYB-298/plan.md:760`; `docs/features/HYB-299/plan.md:383`; `docs/features/HYB-299/visual-spec.md:236`, `:242`; `docs/features/HYB-333/visual-spec.md:212`; `AGENTS.md:19-23`, `:35`, AGENTS.md "Minimize repeated reviews". Rule 2 on line 4 and the live-region bullet are drawn from the same citing documents, not from recovered text.
