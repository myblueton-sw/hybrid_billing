---
title: HYB-78 step 9 shared approval card
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The approval card is defined at [screen-structure.md](../HB-72/screen-structure.md) line 93.
- **Fields.** It shows the target, action, period, amounts by currency, input and result digests, author, differences, warnings and evidence.
- **Decisions.** Approve, reject and hand off are separate decisions.
- **Server recheck.** The server rechecks revision, authority, limits and separation of duties.

B09's result card (`approval-inbox/ResultCard.tsx`) is the domain model. It is unchanged.

# Change

New shared part `apps/console/src/shared/approval-card/`. It reuses three shared parts:
- `Amount`;
- the totals currency check;
- `EvidenceLink`.

It shows every field, plus the revision that was read. Each card is labelled by its own title.

**Decisions.**
- Each decision comes from the server.
- When the server allows a decision, it is a button. When it refuses, the card shows the server's reason as text instead.
- A missing or unknown decision or reason fails closed. Prototype keys are not resolved.
- `onDecide` receives the kind and the revision that was read.

**Local refusal of approval.** The card refuses approval itself, with its own reason so that it is never mistaken for a server block, in four cases:
- the amounts have a repeated, mismatched or missing currency, so they are not shown;
- no amounts were received and the server has not stated that there are none (`amountsNone`);
- the result digest is missing;
- the revision is missing.

Reject and hand off stay available in these cases, because rejecting a bad request must remain possible.

A note says the service rechecks revision, authority, limits and separation of duties on submit.

# Obligations for an adopting screen

- **Validate first.** Validate the response before building the request.
- **Recheck on the server.** Pass the revision through to a server that rechecks it.
- **Test the click.** Add a test that clicks a decision, which a static render cannot do, and confirm that `onDecide` receives the revision.

# Verification

- `tsc` clean. Console suite: 1,590 tests, 1,585 pass, 0 fail.
- Five render tests, in EN, KO and AR. They cover:
  - every field;
  - refused decisions with the server's reason;
  - prototype keys;
  - empty decisions;
  - withheld amounts;
  - the four local refusals, with reject still present;
  - the card's own label.
- Allowing approval despite withheld amounts made a test fail.
- Independent review: pass, with no blocking findings. Findings 2 to 9 were taken. Finding 1 (keep reject and hand off) was followed as recommended. The re-review of the corrections passed, and its two notes were taken.
