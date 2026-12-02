# Notice: ui-ux

This skill adapts third-party material. The adapted `SKILL.md` keeps the upstream terms; the root project license does not relicense them.

## Source

- Repository: https://github.com/vercel-labs/agent-skills
- Pinned commit: `5a37a6329fbad3666c3207392a6a7c0110e92efb`
- Upstream path: `skills/web-design-guidelines`
- License: MIT, as stated in the repository README only (see below)
- Verbatim copies: none. They were removed under HYB-465 because the rights notice could not be verified; the checklist is referenced by its pinned URL instead.
- Retrieved: 2026-12-02 under HYB-465

The checklist the adapted skill reads is the upstream wrapper's bundled snapshot of a second repository, https://github.com/vercel-labs/web-interface-guidelines at commit `434b7f91364665f2f733b310ec54809bf8f37937` (`command.md`, SHA-256 `d246b026f4f29b5823a9cc857f9edf3d2507002e055e32040cadeaf3b38e0234`, recomputed on 2026-12-02 and matching the hash stated in the upstream SKILL.md). The HB-64 research recorded that repository's root LICENSE as MIT; that LICENSE file was not retrieved again for this change.

## License evidence and limits

The pinned `vercel-labs/agent-skills` commit contains no LICENSE file anywhere in its tree, and the upstream SKILL.md frontmatter has no license field. The only license statement is the README section, copied verbatim:

````text
## License

MIT
````

No copyright holder line or MIT permission text is published with the source at this commit, so it cannot be reproduced here. The MIT terms require the copyright notice and permission notice to accompany copies; until the rights holder's full notice is obtained, no verbatim copy is redistributed here. This is a recorded limitation, not a legal conclusion.

## Changes in the adapted SKILL.md

The adapted SKILL.md keeps the upstream method of reading the bundled checklist, reviewing the named files against every rule and reporting terse `path:line` findings grouped by file. It places the checklist below owner instructions, AGENTS.md and the repository's service-screen-style, design-system, screen-review, product-terminology, usability and platform-independence rules; defers visual composition to the Claude CLI ui-designer agent; makes the review read-only and states that only the owner accepts a screen; pins the checklist to the raw `command.md` at `434b7f91` with a SHA-256 check and removes the upstream update procedure (`gh api`, `curl`, zip regeneration); and adds billing-domain exceptions for blocked financial prerequisites, bounded pagination, exact money with explicit currency, canonical brand assets, local fonts, the zero-radius no-shadow visual style, truthful states and non-applicable Next.js rules.
