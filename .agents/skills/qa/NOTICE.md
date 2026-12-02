# Notice: qa

This skill adapts third-party material. The adapted `SKILL.md` and the verbatim originals under `upstream/` keep the upstream license below; the root project license does not relicense them.

## Source

- Repository: https://github.com/softaworks/agent-toolkit
- Pinned commit: `3027f20f3181758385a1bb8c022d4041dfb4de84`
- Upstream path: `skills/qa-test-planner`
- License: MIT
- Verbatim copies in `upstream/` (the upstream `SKILL.md` is stored as `SKILL.upstream.md` so skill loaders do not register it): SKILL.upstream.md, references/test_case_templates.md, references/regression_testing.md, references/bug_report_templates.md
- Retrieved: 2026-12-02 under HYB-465

## Changes in the adapted SKILL.md

The adapted SKILL.md keeps test plans, structured test cases, regression selection, severity and defect reports. It ties scenarios to the ticket's acceptance criteria and screen item IDs, adds tenant, permission, money, revision, replay, async and portability scenarios, uses the repository's actual test commands, replaces percentage exit criteria with the rule that every blocking failure is fixed and re-reviewed, requires synthetic data only, states that the owner performs screen acceptance and QA never records FIX, and removes the interactive shell scripts, Figma MCP validation, time estimates and release go/no-go authority. figma_validation.md and README.md are not copied.

## Upstream license text

Copied verbatim from `LICENSE` at the pinned commit:

````text
MIT License

Copyright (c) 2026 Leonardo Flores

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
