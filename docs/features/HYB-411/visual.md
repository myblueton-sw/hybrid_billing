---
title: HYB-411 state view visual specification
status: stable
ticket: HYB-411
updated: 2026-11-28
---

# Role and references

The visual direction is from the ui-designer role (read-only advice, 2026-11-28). The service-screen style rule requires external professional references for a new shared component. These were checked to exist on 2026-11-28:

| Reference | Pattern taken | Rejected |
| --- | --- | --- |
| IBM Carbon, [Empty states pattern](https://carbondesignsystem.com/patterns/empty-states-pattern/) | A title naming what is absent, a short body and at most one or two actions. Separate cases for no data, a user's own action, an error and no permission. The state replaces the element that would normally show. | Illustrations, centred blocks, the large type scale |
| AWS Cloudscape, [Status indicator](https://cloudscape.design/components/status-indicator), [Alert](https://cloudscape.design/components/alert) and [Key-value pairs](https://cloudscape.design/components/key-value-pairs) | The state is always a text label, never colour or an icon alone. The order is header, content, then actions. Facts are laid out as label above value in responsive columns. | Tinted backgrounds, coloured icons, coloured alert borders |
| Atlassian, [Section message](https://atlassian.design/components/section-message) | A message panel in the page flow above the area it concerns, with a title, a description and an action row underneath | Appearance variants built from colour and icons |

# StateView

| Part | Specification |
| --- | --- |
| Root | `section.state-view[data-kind]`, filling its container, with `container-type: inline-size`, so 1 px `--border-control`, background `--surface-page`, padding 16 px 20 px, square corners, no shadow, no edge strip and no tint |
| Head | A heading (level 3 by default), an optional axis name and an optional tag, wrapping on one baseline row |
| Facts | A `dl` grid using `repeat(auto-fill, minmax(min(100%, 14rem), 1fr))` with a 12/32 px gap. Each term is in the muted colour. Prose facts span the full row and are limited to 68ch. |
| Missing evidence | The text "Not available" in the muted colour. Never a dash and never a blank. |
| Machine values | Inside `bdi dir="ltr"`, in the mono font at 14 px |
| Guidance | A `p` in the muted colour, limited to 68ch. It is never a control. |
| Actions | Only the controls the caller passes, in their natural width, at least 44 px tall. They stack at a container width of 600 px or less. |
| Colour | The single colour cue is the `failure` title, in `--hb-danger`, as in the existing error summaries. It always comes with the words "Service failure". |
| Focus | `tabindex="-1"` and a visible focus outline when `fromAction` is set |
| Language | Arabic uses `--hb-lh-arabic`. Korean uses `keep-all`. Only logical properties are used. |

Tags, which are words with a non-colour cue:

| Kind | Tag text | Cue |
| --- | --- | --- |
| `outcome-unknown` | "Needs confirmation" | 2 px ink border |
| `stale` | "Stale" | 1 px dashed border |
| `blocked` | The caller's block code | 1 px solid border, mono font |

# ValueMark

| Mark | Shows | Cue |
| --- | --- | --- |
| `verified-zero` | The value and unit, then a muted "verified". The basis is available to assistive technology. | No border |
| `none` | "None" | No border |
| `not-aggregated` | "Not aggregated" | 1 px dashed border |
| `unmeasurable` | "Unmeasurable" | 1 px solid border |
| `unsupported` | "Unsupported", muted | 1 px solid border with the `--surface-disabled` fill |
| `outcome-unknown` | "Outcome unknown", weight 600 | 2 px ink border |

Each of the six has its own text and its own computed border or fill. None of them renders as an empty cell or a bare `0`.

# Open for the owner

- Whether the basis of a verified zero should also be visible inline. Showing it would make rows taller.
- Whether the red title on `failure` stays.
- The EN and AR candidate copy, which needs native review.
