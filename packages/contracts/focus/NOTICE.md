# FOCUS contract notice

`1.2.json` and `1.3.json` in this directory are machine-readable derivations of the FinOps Open Cost and Usage Specification (FOCUS) column definitions. They are not copies of the specification text.

## Upstream

- Repository: <https://github.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec>
- `1.2.json` derives from commit `7296e3146fb931ee32b6496fa6e4200e7f4384f7`, `specification/columns`.
- `columns.go` lists the 57 column IDs of the files under `specification/columns` at commit `7296e3146fb931ee32b6496fa6e4200e7f4384f7`, read through the GitHub API under HYB-480 on 2026-12-07. It restates only the column IDs.
- `1.3.json` derives from commit `c67b95bd40e6fb43a57f74a53a615c4d6d3c118f`, `specification/datasets/cost_and_usage/columns`.
- Licence file read: `license.md` at commit `7296e3146fb931ee32b6496fa6e4200e7f4384f7`, blob `ac9a491f188f665ac4dff6e9e24e79e5ae8fb7a7`. The same blob is `license.md` at commit `c67b95bd40e6fb43a57f74a53a615c4d6d3c118f`, so both files derive under the same licence. Root read both through the GitHub API under HYB-481 on 2026-12-06.

## Attribution and licence

Copyright (c) Joint Development Foundation Projects, LLC, FinOps Open Cost and Usage Specification (FOCUS) Series and its contributors. The materials in the upstream repository are made available under the Creative Commons Attribution 4.0 International license (CC-BY-4.0), available at <https://creativecommons.org/licenses/by/4.0/legalcode>.

The upstream licence file also provides the materials as is, without warranty, and refers to the project charter for its W3C-mode patent policy. Neither is changed here.

## Changes

These files are derivations made by Hybrid Billing contributors:

- the columns are chosen as a subset, under internal snake_case names;
- types, required-value (`nonnull_when`) and not-applicable (`null_when`) predicates, enumerations, non-negative flags, aggregation flags and unit-price product checks are restated as JSON;
- the files name the profile `synthetic-local-v1` used by the Python import path; the Go server parses FOCUS uploads under its own exact profile `focus-exact` instead.

They are an unverified subset. They are not the specification, and they do not certify FOCUS conformance. The Go build embeds `1.2.json` through `embed.go` and compiles the column IDs of `columns.go`, so distributed binaries carry this derivation and need this notice.
