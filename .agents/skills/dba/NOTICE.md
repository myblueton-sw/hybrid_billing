# Notice: dba

This skill adapts third-party material. The adapted `SKILL.md` and the verbatim originals under `upstream/` keep the upstream license below; the root project license does not relicense them.

## Source

- Repository: https://github.com/wshobson/agents
- Pinned commit: `c96b5f6552dba32e4492307493ee613581430715`
- Upstream path: `plugins/database-design/skills/postgresql-table-design`
- License: MIT
- Verbatim copies in `upstream/` (the upstream `SKILL.md` is stored as `SKILL.upstream.md` so skill loaders do not register it): SKILL.upstream.md, references/details.md
- Retrieved: 2026-12-02 under HYB-465

## Changes in the adapted SKILL.md

The adapted SKILL.md keeps the PostgreSQL rules on keys, normalisation, NOT NULL, indexing, types to avoid, constraints, partitioning and safe schema evolution. It adds the repository facts (PostgreSQL as financial authority, ClickHouse and object storage as candidates), exact NUMERIC money with explicit currency and no guessed precision or rounding while owner decision D03 is open, tenant keys in primary, unique and foreign keys, immutable revisions with tombstones and D06 retention, replay needs, portable forward-only migrations and synthetic fixtures, and a PASS / FAIL / UNVERIFIED review output. Extensions such as TimescaleDB, PostGIS and pgvector are out of scope without a separate decision.

## Upstream license text

Copied verbatim from `LICENSE` at the pinned commit:

````text
MIT License

Copyright (c) 2024 Seth Hobson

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
