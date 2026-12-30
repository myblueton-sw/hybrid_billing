---
type: VerificationRecord
title: Invoice tax planning review
description: Independent review of the proposed steps and local checks of the planning draft.
status: draft
ticket: HYB-546
updated: 2026-12-29
---

# Invoice tax planning review

[HYB-546](https://linear.app/myblueton/issue/HYB-546) on mac_mini, 2026-12-29 KST. The [plan](design.md) uses main 7fd8054f and the [HYB-545 proposal](https://github.com/myblueton-sw/hybrid_billing/blob/5156deb22fca1cfc4c4f321f75d704013ea79b4f/docs/features/HYB-545/design.md). Draft identifiers below are Git blob hashes from `git hash-object`.

## Independent review

Claude Fable 5.2 reviewed the supplied plan, handoff and source excerpts without editing. First pass 845d280d was FAIL. The reviewer accepted the examples, ordering, ERP authority, component caps, tenant scoping and retry model by inspection. Two blockers remained.

- E left the detail amount ambiguous. [Draft validation](../../../modules/issuance/drafts.go#L175) requires the plain total and matching detail facts. E now requires a distinct net artifact of 210 and refuses 220 in the mixed example.
- A, D and I omitted treatment and reason propagation. The revised rows preserve amount presence and treatment through approval and export, with a customer-safe reason and explicit tests distinguishing unknown from zero.

## Local checks and limitations

The author checked the cited code and ran a standalone Python Fraction calculation in minor units for the mixed document, remaining credit and two rounding boundaries. PASS for the illustrative numbers alone. No implementation, runtime suite, provider evaluation, legal approval or screen acceptance was performed.

The local checkout lacks `docs/artifact-layout.md` and `docs/git-policy.md`. The draft follows the explicit feature folder in the design rule. Staging, commit, PR and merge remain pending until the missing instructions are available. Original HYB-545 stays in backlog.

## Bounded re-review and handoff

Claude Fable 5.2 returned PASS for the corrected rows A, D, E and I in a1cfd97a0ffd1e1fe3d52e47aab0a1bc0cccaf18. Both blockers were resolved by inspection. Carry these nonblocking review items into the respective implementation designs.

- E must reproduce the detail digest from the approved snapshot or bind it explicitly to approval. Test absent detail for quote-based self-issuance because the existing nil branch skips validation.
- A and I need one approved per-treatment amount-presence table, especially for reverse charge and out-of-scope. I needs one protected-reason classification and customer mapping derived from D.

Document QA used `python3 -B -m unittest discover -s tests/docs_format -v` for the repository suite and a separate Python scan of both untracked drafts for front matter, local targets, line references, fences, trailing whitespace and selected credential patterns. PASS for 14 repository tests and both local scans. The tracked suite alone does not cover untracked files.
