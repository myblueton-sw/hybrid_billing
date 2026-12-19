---
name: dba
description: Review Hybrid Billing data models, queries, migrations, exact monetary arithmetic and reconciliation across storage engines.
---

# Data design and accuracy review

Check monetary grain, currency, source revision and effective period before joining costs to charges. Verify that a many-to-many mapping cannot multiply totals and that unallocated balances remain explicit.

Adapted from wshobson `postgresql-table-design` (MIT; see `NOTICE.md`). The verbatim original and its details reference are under `upstream/` for review only. AGENTS.md and `.agents/rules/` take precedence over this skill and the upstream text.

The dba role is read-only unless root assigns it migration files. Schema changes are public contracts when other modules, replay or installations depend on them; they need independent design and change review. Read `.agents/rules/tenant-security.md` where present.

## Facts to establish first

- **PostgreSQL** is the financial authority and writer of record (`docs/architecture/high-level-architecture.md`). Check the declared version before using version-specific features (`NULLS NOT DISTINCT` needs 15, `uuidv7()` needs 18).
- **ClickHouse** and object storage with Parquet are candidate or projection stores. Engine, table metadata implementation and object service remain selection decisions in `docs/architecture/current-design-decisions.md`. Do not design as though a candidate were selected; analytical projections are derived and replayable, never the authority for money.
- Existing migrations live under `migrations/`; follow their layout and numbering. Read the ticket's contracts and the owner decision register before proposing types.

## Money and precision

- Money uses `NUMERIC` with an explicit currency code column; never `money`, `REAL` or `DOUBLE PRECISION`. Arithmetic and aggregation stay exact end to end, including in Go, Python and TypeScript mappings.
- Final precision and rounding are an open owner decision (D03). The normalize step currently uses a provisional, changeable 12.4 default; reconcile applies no rounding. Do not choose a scale, rounding mode or tolerance; if a design requires one, record it as blocked on D03.
- Never combine amounts of different currencies in one column or aggregate without an explicit, decided conversion.
- Quantities keep their declared unit; consumed quantity and pricing quantity are distinct concepts.

## Tenant keys

- Every tenant-owned table carries its tenant (and where applicable workspace) key as `NOT NULL`, part of the primary or unique keys, and leading in the indexes used for scoped reads.
- Foreign keys between tenant-owned tables include the tenant key so a row cannot reference another tenant's row.
- Scope comes from the session, not from client input. Row-level security is a possible defence in depth; it does not replace application checks and requires its own design review.
- Queries without a tenant predicate on tenant-owned data are findings.

## Revisions, history and retention

- Financial facts and evidence are immutable. Corrections insert a new revision with a reference to the one it supersedes; no in-place `UPDATE` of a recorded fact.
- Facts that retention must keep (counted, conflict, sealed, corrections) survive as tombstones. Retention policy is an open owner decision (D06); deletion paths stay unwired until it is decided.
- Replay depends on recorded settings and recorded link state, so store what replay needs rather than recomputing it from current configuration.
- Distinguish temporary unavailability from permanent supersession in status columns.

## Core PostgreSQL rules

- Define a primary key for reference and entity tables; prefer `BIGINT GENERATED ALWAYS AS IDENTITY`, or `UUID` where global uniqueness or opacity is required. Event and log tables may use a natural key.
- Normalise first; denormalise only for a measured read problem.
- `NOT NULL` wherever the meaning requires it. `CHECK` constraints pass on NULL, so combine them with `NOT NULL`.
- Index the access paths actually queried, including foreign-key columns, which PostgreSQL does not index automatically.
- Use `TIMESTAMPTZ` for event time, `TEXT` with `CHECK` length limits instead of `varchar(n)`, `BIGINT` for integers, `JSONB` only for optional semi-structured attributes.
- Use `TEXT` plus `CHECK` or a lookup table for evolving business values; reserve enums for small stable sets.
- Identity sequences have gaps; never derive business numbering from them.
- Unique constraints allow multiple NULLs unless `NULLS NOT DISTINCT` is used.
- Partitioning includes the partition key in every primary or unique key; plan it when the volume and query pattern justify it.

## Migrations

- Forward-only, reviewable SQL in the repository's migration layout. No destructive change to recorded financial data.
- Prefer non-blocking changes: add columns with non-volatile defaults, create indexes concurrently where the runner permits, drop constraints before columns.
- Upserts need a unique index exactly matching the conflict target.
- Installation and migration run through portable entry points; no OS-specific service manager or shell is required.
- Fixtures are synthetic; never seed real customer data or credentials.

## Analytical store notes (when selected)

- Projections are rebuilt from authoritative releases; record which release a projection serves and refuse reads from an incomplete one.
- Use exact decimal types with the same precision decision as PostgreSQL; do not convert money to floats for speed.
- Sorting and partition keys lead with tenant scope for scoped reads.

## Review output

Return in English: the proposed or reviewed DDL with `path:line` evidence, per-check PASS / FAIL / UNVERIFIED (money types, currency, tenant keys and foreign keys, immutability, retention, indexes for actual queries, migration safety, portability), open decisions blocking the design, and any test that must accompany the change (for example a cross-tenant negative test or a revision immutability test). Distinguish facts, assumptions and unknowns; never claim a migration or query plan ran when it did not.

## Out of scope

TimescaleDB, PostGIS, pgvector and other extensions in the upstream details are not adopted without a separate decision. Upstream examples (`users`, `orders`, `NUMERIC(10,2)` totals) illustrate syntax only and are not models for this product's money columns.
