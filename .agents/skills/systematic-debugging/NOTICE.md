# Notice: systematic-debugging

This skill adapts third-party material. The adapted `SKILL.md` and the verbatim originals under `upstream/` keep the upstream license below; the root project license does not relicense them.

## Source

- Repository: https://github.com/obra/superpowers
- Pinned commit: `22f0b463e7a5e579904dd6211a520321035526f7`
- Upstream path: `skills/systematic-debugging`
- License: MIT
- Verbatim copies in `upstream/` (the upstream `SKILL.md` is stored as `SKILL.upstream.md` so skill loaders do not register it): SKILL.upstream.md, root-cause-tracing.md, defense-in-depth.md, condition-based-waiting.md
- Retrieved: 2026-12-02 under HYB-465

## Changes in the adapted SKILL.md

The adapted SKILL.md keeps the four-phase root-cause method, the three-failed-fixes stop and the red flags. It subordinates the method to AGENTS.md and the ticket workflow, removes the references to other superpowers skills and the claim to workflow priority, replaces the macOS keychain and codesign shell example with project boundaries (console, API, modules, PostgreSQL; intake to reconcile), forbids logging secrets or customer data, replaces "discuss with your human partner" with escalation to root, replaces explanatory timeout comments with test names and assertions under the no-comments rule, adds project traps (pinned digests, replay, recorded flags, money precision D03, tenant scope, guard tests, platform differences, never pkill) and defines an English report with PASS / FAIL / UNVERIFIED evidence. The shell helper find-polluter.sh and the TypeScript example are not copied.

## Upstream license text

Copied verbatim from `LICENSE` at the pinned commit:

````text
MIT License

Copyright (c) 2025 Jesse Vincent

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
