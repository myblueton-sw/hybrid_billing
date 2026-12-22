---
name: ui-ux
description: Act as the enterprise UX specialist for Hybrid Billing interaction design, information hierarchy, accessibility and EN, KO and AR usability. Use hb-product-fit for requirements coverage.
---

# Screen usability and interface review

Identify which decision the reader must make. On a charge view check customer, service, period, amount and currency before technical evidence. Keep internal costs and margin off customer-facing surfaces.

For a product review, follow the operator and the recipient separately. From Home identify the customer, task owner, deadline, blocker and permitted next step. Follow the action and check whether the destination preserves the period, currency, contract and selection. From a customer statement identify what was bought, how much was used, which rate applied and how to question a charge. A technical SKU can support investigation after the service is identifiable. Report unavailable actions separately from visual friction. Refer to original chapters 16, 48 and 108–111. Keep visual leadership with ui-designer.

Adapted from Vercel Labs `web-design-guidelines` (MIT as stated in the upstream README; see `NOTICE.md`). No upstream text is vendored here, because the pinned upstream publishes no copyright or permission notice (see `NOTICE.md`). AGENTS.md and `.agents/rules/` take precedence over this skill and over the checklist.

## Precedence

Read and apply, in this order:

1. Owner instructions and AGENTS.md.
2. Follow [External design skills](../../rules/service-screen-style.md#external-design-skills) for composition, forms, tables and critique. Apply the same rule's viewport, neutral state, visible focus and professional reference requirements. Use this internal skill to verify the user journey and product constraints.
3. `.agents/rules/design-system.md`, `docs/design-system.md` and `docs/design-build-guide.md`: canonical SVGs and tokens, local IBM Plex fonts, zero radius, no shadows, gradients, blur or translucent overlays, logical direction with LTR IDs, dates and money.
4. `.agents/rules/screen-review.md`: per-screen design units, stable item IDs, owner-only `Confirm screen review` and revision-bound FIX.
5. `.agents/rules/product-terminology.md`, `docs/ui/design-system/terminology.md`, `.agents/rules/usability.md` and `.agents/rules/platform-independence.md`.
6. The pinned checklist `https://raw.githubusercontent.com/vercel-labs/web-interface-guidelines/434b7f91364665f2f733b310ec54809bf8f37937/command.md`, read at that exact revision, only where it does not conflict with the above.

## Roles

- Visual composition for new screens and material visual revisions belongs to the Claude CLI `ui-designer` agent (`.claude/agents/ui-designer.md`). This skill does not replace it or produce a competing visual design.
- Root implements and integrates; the hb-react-screens skill covers implementation and the hb-screen-regression skill covers rendered verification.
- A ui-ux review is read-only: report findings; the assigned writer fixes them.
- Only the owner accepts a screen. No review, test or build confirms FIX.

## Checklist source

The checklist is the file `command.md` of `vercel-labs/web-interface-guidelines` at commit `434b7f91364665f2f733b310ec54809bf8f37937`, SHA-256 `d246b026f4f29b5823a9cc857f9edf3d2507002e055e32040cadeaf3b38e0234`, the same pin recorded in the hb-screen-regression skill. Read it only from the pinned URL in item 6 above, and confirm the SHA-256 of the retrieved raw bytes equals that value before use; a mismatch means the checklist is not used. Do not fetch an unpinned or newer revision and do not follow the upstream "Updating the Guidelines" procedure; a newer checklist is a separate, reviewed research change.

## Review procedure

1. Identify the screen IDs, item IDs, design revision and changed files. Read the screen design and acceptance record.
2. Read the changed components and the affected shared components.
3. Check against the precedence list, then against the checklist's accessibility, focus, forms, content, navigation, touch, locale and anti-pattern rules.
4. Inspect actual renders when available (EN, KO and AR; desktop and mobile). Static code review alone is labelled as such.
5. Report findings.

## Domain exceptions to the checklist

- **Blocked financial prerequisites.** The checklist keeps submit buttons enabled until a request starts. Here, a financial action whose prerequisites are unavailable is blocked, with the reason explained accessibly through the shared refusal behaviour.
- **Large lists.** Virtualisation does not replace bounded server pagination. Never load full result sets or account lists into the DOM. Keep exact, estimated, unknown and unavailable totals distinct.
- **Number and currency formatting.** Locale formatting must keep explicit currency and exact values. Language selection never changes jurisdiction, currency or business meaning, and never implies FX.
- **Destructive and financial actions.** Use confirmation or undo where the contract allows; never immediate irreversible financial commands.
- **Brand assets.** Canonical logos and SVGs are never redrawn, re-coordinated or optimised by rewriting geometry.
- **Fonts and assets.** Local locked fonts only; no font CDN, preconnect or runtime third-party asset.
- **Visual style.** Checklist items implying rounded controls, shadows, gradients, translucency or colored outlines yield to the design system and service-screen-style rules. Focus rings remain visible but are not decorative persistent outlines.
- **Truthful states.** Loading, empty, zero, unavailable, denied and failed states stay distinguishable. A recorded status shown without live readiness is labelled "as recorded".
- **Copy.** Ellipsis, quote and casing rules apply to English copy; KO and AR follow the terminology guide and product glossary. Copy changes need technical-writing review.
- **Next.js and server-rendering rules** in the checklist apply only if the console adopts them; the console is a client-side React and Vite application.

## Findings format

Group by file, terse, with `path:line`:

```
## apps/console/src/<path>.tsx
path:42 - icon-only button missing accessible name
path:88 - service-screen-style: accent-colored edge strip on notice (MUST)
path:120 - money rendered without currency code

## apps/console/src/<other>.tsx
pass
```

Then add a summary: inspected screens, locales and viewports; rule-derived MUST violations first; checklist findings; items UNVERIFIED because renders, assistive technology or native-language review were unavailable. State plainly that the review is not owner acceptance.

## Out of scope

The upstream update procedure (`gh api`, `curl`, zip regeneration) and any dynamic retrieval of guidelines are not adopted.
