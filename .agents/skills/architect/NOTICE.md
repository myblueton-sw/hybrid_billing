# Notice: architect

This skill adapts third-party material. The adapted `SKILL.md` and the verbatim originals under `upstream/` keep the upstream license below; the root project license does not relicense them.

## Source

- Repository: https://github.com/mattpocock/skills
- Pinned commit: `fe3b143d813e0d9f0b22531e4e4c5f239745d643`
- Upstream path: `skills/engineering/improve-codebase-architecture`
- License: MIT
- Verbatim copies in `upstream/` (the upstream `SKILL.md` is stored as `SKILL.upstream.md` so skill loaders do not register it): SKILL.upstream.md
- Retrieved: 2026-12-02 under HYB-465

## Changes in the adapted SKILL.md

The adapted SKILL.md keeps the hot-spot scoping, friction exploration, deletion test and module/interface/depth/seam/adapter/leverage/locality vocabulary (summarised inline instead of calling the upstream codebase-design skill). It makes the role read-only, replaces the CDN-based HTML report and browser opening with an English Markdown report, removes the grilling and domain-modeling skill calls and writes to GLOSSARY.md and docs/adr, routes glossary and decision proposals to root and the tech-writer, adds billing boundary checks (tenant scope, immutable revisions, replay, optional adapters, truthful unavailable ports) and the current architecture decisions, and requires independent design review for money, tenant, permission and public-contract candidates. HTML-REPORT.md is not copied because its approach is not adopted.

## Upstream license text

Copied verbatim from `LICENSE` at the pinned commit:

````text
MIT License

Copyright (c) 2026 Matt Pocock

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
````
