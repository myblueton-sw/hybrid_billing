---
title: HYB-414 step 3b, O01 narrow screens return to their list place
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Change

This step applies D2 to D4 of the [design](design.md) to O01 Organizations on narrow screens. Those are the only O01 layouts where the list is unmounted while a detail is shown. Wide layouts keep the list mounted and are unchanged.

## Entering a node or group

On narrow screens, choosing a node or group (`enterStep`) does two things:
- it saves the place of its opener, `#o01-list .live-open[data-id]`;
- it pushes a marked entry that carries `o01-step=detail`.

Both choices go through the existing unsaved-draft guard first, so no draft edit is open when history is used.

## Opening a draft

Opening a draft (`stepIn`) stays state-only and changes no address. Inside O01, therefore, a dirty draft never causes a hash change or a "Discard unsaved input?" prompt.

## Leaving the detail

**Back control.** When there is no draft target, the back control closes through `closeObject`. When there is one, it keeps the old state-only behaviour.

**Browser Back.** The screen reacts only when `o01-step` goes from present to absent while a detail is shown. Focus then goes to the opener, or to `#o01-return-draft` when a draft is open.

**Leftover parameter.** A leftover `o01-step`, from a deep link or a view change, is removed on arrival and on every view change.

## Restoring the place

After a return, the opener's place is restored with the shared store, and the opener is focused.

# Verification

**Build and suite.** `tsc` is clean. The console suite has 1,596 tests: 1,591 pass and 0 fail.

**`list-return-qa`: 88 passed, 0 failed.** The O01 part runs at 390×360 in EN, KO and AR. For each, it checks:
- a marked entry is added;
- the back control works, and so does browser Back, each with the detail scrolled to the top first;
- focus returns to the opener;
- the opener is at its earlier position, within 2 px;
- a fresh visit from another screen restores nothing.

It also covers a leftover step parameter in EN and AR, and checks that no confirmation dialog appears anywhere in the run.

**Other checks.** `organizations-qa`: 278 passed. O01 `views-qa`: 98 passed. Both had 0 failures.

**Planted defects.**
- With scroll restore made a no-op, the O01 position checks failed. That took two changes to the check: removing an artificial page height, and scrolling the detail first. Before those changes the position checks passed even without the restore.
- Removing the leftover-parameter cleanup failed the four stale-step checks.

**Test tool fix.** Chrome caps a tab's session history at 50 entries, so the history checks now confirm the app marker instead of counting entries.

**Independent review.**
- The first review failed with two blocking findings: misleading discard prompts with a dirty draft, and a leftover `o01-step` that disabled Back. Both are fixed.
- The re-review passed.
- Two non-blocking findings remain as accepted limitations: a restore can stay armed after a draft step-in, and the "anchor gone" and "beyond" outcomes cannot occur on this screen.
