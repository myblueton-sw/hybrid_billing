---
title: HYB-411 shared state view design
status: stable
ticket: HYB-411
updated: 2026-11-28
---

# Goal

One shared component, used by every screen, that shows an observed state in the common vocabulary. Each state must show the content the plan requires and offer the next action it names. Distinct states must never collapse into one, for example "0", "none" and "not received".

Sources:
- `docs/planning/v1.16/ui-design.md`, "공통 상태·실패 표현" (lines 68–90);
- the State view contract in `docs/features/HB-72/screen-structure.md`.

# Vocabulary and required content

The component takes a `kind` and a typed record of evidence for that kind. When a required piece of evidence is missing, the state is still shown and the piece is named as not available. Nothing is invented: no time, count or code is filled in.

| Kind | Title (EN) | Required content | Next action offered (when the caller passes it) |
| --- | --- | --- | --- |
| `loading` | Loading or computing | Requested scope, progress stage, last checked time; a loading mark instead of values | View job; request cancellation, only if cancellable |
| `verified-zero` | Verified zero | The value with its unit and the basis, e.g. "0 KRW · no usage confirmed for this scope" | View basis |
| `none` | None | Names the absent object, e.g. "No registered contracts" | Permitted registration path |
| `not-received` | Not received or waiting | What is awaited and the time of the last check | Owner or expected external step; check again |
| `unsupported` | Unsupported | The limit: provider × contract × version, or issuance method | Verified file path; alternative owner |
| `denied` | Insufficient permission | The missing action and the request target, within the permitted scope | Hand off the limited task; check again |
| `stale` | Stale | Last successful as-of time, the refresh failure and its impact | None. The value stays shown, marked stale, and is never presented as current. |
| `blocked` | Blocked | Block code, basis, owner, resolution condition | Resolve the cause. There is no approval bypass. |
| `outcome-unknown` | Outcome unknown | External request ID, last lookup time, "needs confirmation" | Look up again; owner review. Reissuing is never offered. |
| `partial` | Partial | Targets = succeeded + held + failed + unprocessed, by item or dependency unit | Resume only the failed or held scope |
| `failure` | Service failure | Non-sensitive explanation, request ID, whether a retry is safe | Keep the input; return to the last successful point |

The `verified-zero` basis is a required field in the type. A caller that has no basis cannot use `verified-zero`; it must choose `not-received` or the value marker `not-aggregated`. `loading` takes a `cancellable` flag, and the cancel action is offered only when that flag is true.

Jobs use their own `JobState`: `queued`, `running`, `waiting`, `succeeded`, `failed` or `cancelled`. `partial` is a result classification, never a job state. The type system enforces the separation: `JobState` is a separate union with no `partial`.

# Values inside a view (C1)

The plan also requires that 0, none, not aggregated, unmeasurable, unsupported and unknown stay distinct where a value is shown inline. `ValueMark` marks a single value instead of a panel. It covers:
- `verified-zero`: requires its basis;
- `none`;
- `not-aggregated`;
- `unmeasurable`;
- `unsupported`;
- `outcome-unknown`.

Each mark has its own short text in EN, KO and AR, and is never shown as `0` or an empty cell. A test checks that all six render differently.

# Revocation and session expiry (C4)

These are not a `StateKind`.
- **What it does.** Revocation or session expiry clears protected content from the screen and the local cache, and asks the user to sign in again. The service shell already does this through authentication loss (`service/Service.tsx`), and `service/Reauthenticate.tsx` handles step-up.
- **What this step adds.** It does not change that behaviour.
- **The candidate fallback's `revoked` preview stays.** It shows no protected content, only a route to sign in again.
- **Not the same as `denied`.** `denied` keeps the visible object and offers a hand-off. If the object itself is out of scope, `denied` shows no detailed reason and no counts, as ui-design.md line 66 requires.

# Axes (ui-design.md line 86)

Collection, reconciliation, allocation, calculation, approval, issuance, accounting, delivery and payment are separate state axes. One `StateView` shows one axis and never merges axes into a single state.

# Announcement (C5)

- **Default.** Every kind renders with `role="status"`, so a state present when the page loads is not announced assertively.
- **Alert.** The caller passes `fromAction` only when the state came from the user's own action in this session: a failure or an unknown outcome after a submit, or a block on execution. The view then uses `role="alert"`.
- **Loading.** `loading` sets `aria-busy` on the value region that the caller names.

# Never inventing (C3)

- The view renders a control only for an action that the caller passes.
- Guidance from the plan is plain text, never a button or a link.
- Every digit, time, identifier and code in the output comes from the caller's evidence or from fixed copy. A property test feeds random evidence and checks this.
- `outcome-unknown` never offers reissue.
- An unbalanced partial count is shown as given, with a note that it does not add up. It is not corrected.

# Shape

`apps/console/src/shared/state-view/`:
- `vocabulary.ts`: the pure model.
  - The `StateKind` and `JobState` unions.
  - Evidence types per kind.
  - `stateText(kind, evidence, locale)` returns the title, lines and named-missing pieces.
  - `partialBalanced(counts)` checks targets = succeeded + held + failed + unprocessed. An unbalanced count is shown as such and is not "corrected".
- `copy.ts`: KO terms from the plan. The EN and AR text is candidate copy, registered under the terminology guide (lines 24 and 78) for native review.
- `ValueMark.tsx`: the inline value marker.
- `StateView.tsx`: renders a `section`.
  - The role follows the announcement rule above.
  - A heading, then the lines as a definition list.
  - The next actions are passed in by the caller as buttons or links. The component never invents an action. Without one it shows the plan's guidance text.
  - Neutral borders, no coloured edge strip (service-screen style).
  - Machine values (codes, IDs, times) are wrapped for bidi isolation.
- `vocabulary.test.ts`:
  - Every kind renders a title and its required pieces in three languages.
  - A missing piece is named, not filled.
  - `stale` keeps the value.
  - `unknown` never offers reissue.
  - `partial` balance is checked.
  - `JobState` excludes `partial`.

# First consumer

`planning/CandidateWorkbench.tsx` currently shows six preview states in its own text. It will use `StateView`. Its preview selector (developer mode, `App.tsx` scenario) will list all eleven kinds, with synthetic evidence clearly labelled as preview. The unconnected mode is not a service failure (usability rule). It keeps its own honest line, "actual service status is not connected", under every preview kind.

Preview selector:
- It lists the eleven kinds plus `revoked`, with localized labels.
- Existing scenario values keep their old keys as aliases (`empty`, `loading`, `revoked`, `partial`, `error`), so that earlier review records still match.

Other screens keep their own wording in this step. Migrating them screen by screen is later work, one ticket per group.

# Verification plan

- Unit tests as listed above.
- Rendered on the candidate fallback, through the preview selector, for each of the eleven kinds and `revoked`, in KO, EN and AR at 1440 and 320:
  - role;
  - heading;
  - no overflow;
  - contrast;
  - no coloured edge.
- `views-qa` and `remaining-qa` unchanged.
- Independent design review before implementation. Its conditions C1–C6 are taken above, with the remaining part of C6 under Visual design. Independent change review after.

# Visual design (C6)

Visual direction and external professional references come from the ui-designer role, recorded in `visual.md`, before implementation.
