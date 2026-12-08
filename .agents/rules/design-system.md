# Design system work rule

Applies to new or revised product screens, interactive previews, visual assets and their builds. Read `docs/design-system.md` and `docs/design-build-guide.md` before changes. Root AGENTS.md and owner instructions take precedence. The original archive is evidence, not an executable setup script or active nested rule tree. The owner decision of 2026-12-08 replaced the archive's visual rules (zero radius, no shadows, weights 400/600 only, square chips) with the enterprise cloud console visual system in `docs/design-system.md`.

- Reuse canonical SVGs and tokens in `packages/design-system`. Never replace Fusion AI with initials, redraw, recolor, mirror, translate or re-typeset its logo. Use the supplied reverse lockup on the dark top bar and the colour lockup on light surfaces. Preserve metadata and source hashes. Keep it LTR at inline-start, with half-mark clear space and supplied minimum sizes.
- Keep `packages/design-system/styles/tokens.css` byte-identical. New values go in `semantic.css` or `visual.css`; console CSS reads tokens, never colour literals.
- Use IBM Plex Sans, Sans Arabic, Sans KR and Mono from local locked dependencies, weights 400, 600 and 700. No runtime font CDN. Carry font licenses into generated artifacts.
- Use the radius tokens (`--radius-xs|sm|md|lg|full`) and elevation tokens (`--elev-1|2|3`) only; no other shadows, gradients, blur or glass. Use supplied or in-house line SVG icons in the same 24-grid, 1.75-stroke style; never AWS, Microsoft or other vendor logos, icons or assets, Unicode or emoji icons.
- MUST NOT use decorative coloured borders or accent edge strips. Show selection by fill, weight and explicit controls with `aria-current` or checked state. Use the full viewport width for content.
- Meet WCAG 2.2 AA: 4.5:1 text, 3:1 control boundaries and focus, status stated in words. Add every new colour pair to `contrast.test.ts`.
- Use logical layout direction. Arabic is RTL; logos, IDs, dates, codes and money remain LTR. Render English, Arabic and Korean during review. Korean uses keep-all. Local terminology requires evidence and practitioner review, not machine translation alone.
- Keep scope, pagination, exact/unknown totals, selection exclusions and async states visible at scale. Do not load full result sets/account lists into the DOM. Scope changes invalidate selection and previews.
- Apply `.agents/rules/screen-review.md`: individual screen designs, stable implementation-item IDs, owner-only review confirmation and revision-bound FIX. Do not carry FIX to changed accepted design scopes; assess shared-dependency impact under that rule.
- Run the style guard (`style-tokens.test.ts`), the contrast test and inspect rendered output in EN, KO and AR at desktop and 390 px. Build success is not backend, language, accessibility or workflow acceptance.
- Update affected screen README, design/build guides and verification records with actual commands/results and pending limits.
