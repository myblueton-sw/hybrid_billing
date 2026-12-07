---
type: Design
title: HYB-480 R2b, the cloud connection setup store
description: Designs the server store for connection wizard answers, which is journaled, validated by the R2a evaluator and scoped to the session workspace. It adds four commands and two reads. No screens and no cloud calls are included.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, onboarding, contract, tenant]
sources:
  - resource: redesign.md
  - resource: r2a-design.md
---

# HYB-480 R2b: cloud connection setup store

Parents: [redesign.md](redesign.md) sections 2.1, 3.7, 3.8 and 5; [r2a-design.md](r2a-design.md) sections 3.2, 4 and 10. Read on `origin/main` `d93a05a4`.

# 1. Facts

- **Journal.** `modules/appendjournal` has `Open(Options{Dir, Name, MaxBytes, DropTorn})`, which returns the entries, and `Append(kind, body)`.
  - It writes a SHA-256 chain plus a `.head` file with fsync, and the files are owner-only 0600 (`journal.go:94`, `:234`, `:213-232`; `fs_unix.go:16-48`).
  - Lines are at most 1 MiB. An append over `MaxBytes` gives `ErrFull`, and any I/O failure closes the journal (`journal.go:17-20`, `:277-297`).
- **Role journal pattern.** It lives at `<--data>/roles/journal.jsonl`, 64 MiB (`onboardingjournal.go:12-27`, `onboardingroles.go:19`).
  - `restore` replays with a strict decoder and pins the clock.
  - `commit` applies the change in memory, then records it. A failed record stops the store, which then answers `dependency_unavailable` (`onboardingroles.go:41-60`, `:119-134`; `normalizecmds.go:103-104`).
  - It is opened in `Start` for both seeds (`seed.go:90`, `:152`) and closed in `Close` (`ledger.go:127`).
- **Commands.** A mutating command needs `idempotency_key` and `expected_revision`, and `Rationale` must match the definition (`modules/commands/execute.go:64-70`).
  - A target that `Resolve` does not find answers `permission_denied` (`execute.go:333`).
  - Every mutating command needs step-up (`stepup.go:44`) and a Hold row (`trusthold.go:35`). The Hold total is exactly 404 (`trust_hold_test.go:133`).
  - A mutating verb that contains `propose`, `request` or `withdraw`, or equals `discard`, must belong to a proposal store (`bulk_cover_test.go:177-196`).
  - No command ID may contain `supersede` or `mark` (`preservationcmds_test.go:96-99`).
- **Reads.** A read takes its workspace from the session. A foreign or unknown ID answers 404. The OpenAPI `x-reads` entries carry `x-admission` and `x-tenant` (`connectorread.go:12-33`, `:66-70`; `normalizeread.go:207-214`).
- **Gate.** Installation actions need the membership role Administrator (`modules/gate/gate.go:113`). Redesign Q-R4 (a) keeps that rule.
- **Existing S01 data.** S01 reads come from the Python local service (`/api/local-connections`, GET only, UUID IDs). The console draft store (`apps/console/src/modules/onboarding/store.ts:27-40`, `:115`) is in memory and has no importer other than its test. The onboarding registry creates projects only implicitly, inside source-role grants (`onboardingroles.go:140-146`).
- **Evaluator.** `cloudsetup.Evaluate(rules, cloud, answers, facts)`, `UseDetected`, `GoBack` and `Canonical` (`evaluate.go:15-41`, `:192-218`). `RulesSchema` and `RulesDigest` are in `packages/contracts/onboarding/embed.go:11-14`.

# 2. Scope

- **New package `modules/onboarding/setupstore`.** It holds the in-memory setups keyed by workspace and setup, and the operations start, answer, exit, values and retire, each producing a deterministic op.
- **New server file `apps/api/server/setupcmds.go`.** It holds the four commands, the two reads and the journal at `<--data>/setup/journal.jsonl` (64 MiB, `DropTorn` off). The journal is opened in `Start` after the role journal and closed in `Close`.
- **Updated files:**
  - the Hold rows and the test lists and count;
  - the OpenAPI read entries;
  - `docs/ui/screen-binding-register.md`, S01 block (the reads and commands, marked "not yet bound to a screen; R2c").

Not in R2b:

- the screens and the hub-state projection (R2c);
- detecting facts and every cloud call (step 1);
- the console draft store, which R2c replaces;
- the Python local-connection reads, which are unchanged.

# 3. Model

```
Setup {
  workspace      string
  id             string      // "setup-<n>", n from the store's sequence
  cloud          string      // a cloud in the rules, "aws" for now
  label          string      // 1–80 chars, user-given name
  createdBy      string
  createdAt      time
  answers        map[question]option
  facts          map[fact]value   // empty in R2b; written by step 1 detection
  values         map[name]string  // screen values: "aws_account_id" only for now
  rulesSchema    int
  rulesDigest    string           // the digest the answers were last evaluated with
  seq            uint64           // per-setup sequence, the command's "expected"
  state          "open" | "retired"
}
```

- **Values.** The allowed names and formats are fixed. `aws_account_id` must match `^[0-9]{12}$`. Any other name is refused with `invalid_request`.
  - Values are never logged.
  - Reads return them in full to callers who may read the setup, because the screen needs the account ID to build the role ARN.
  - Logs and errors show only the last four digits (design.md 5.6).
- **Limits.**
  - 1,000 open setups per workspace;
  - 64 answers, 16 facts and 8 values per setup;
  - the journal holds 64 MiB, and `ErrFull` answers `dependency_unavailable` and stops the store, as the role journal does.

# 4. Commands

Every command has `Permission{Action: AdministerInstallation, Kind: InstallationKind}`, `Mutating: true`, `Rationale: false` and a field `expected` (the setup `seq`), except `start`. Root's reasons for `AdministerInstallation`:

- Connecting a cloud is an administrator task (Vantage "Integration Owner", DoiT "Admin" in references.md section 1).
- It adds no new right (design-first "no new rights").

| Command | Target | Fields | Effect | Hold |
| --- | --- | --- | --- | --- |
| `onboarding.setup_start` | `setups` | `cloud` (enum of clouds in the rules), `label` (text ≤ 80) | Creates `setup-<n>` with no answers, and records the schema and digest | refuse (`reasonChange`) |
| `onboarding.setup_answer` | setup ID | `expected`, `question` (id), `option` (id) | Applies the answer, evaluates and keeps only the answers on the path. It returns the canonical evaluation in `fields.evaluation`. An invalid answer or an off-path question answers `invalid_request` and changes nothing | refuse (`reasonChange`) |
| `onboarding.setup_exit` | setup ID | `expected`, `exit` (enum `use_detected`, `go_back`) | Applies `UseDetected` or `GoBack` to the current conflict. With no conflict it answers `invalid_stage` | refuse (`reasonChange`) |
| `onboarding.setup_retire` | setup ID | `expected` | Sets the state to `retired`. Answers stay readable as history | allow (`reasonStop`) |

- `setup_values` (the account ID) is the field `values` on `setup_answer`, a JSON object of at most 8 entries. It avoids a fifth command and is validated as in section 3.
- **Revision.** `Resolve` returns the server revision, as normalize does (`normalizecmds.go:83`). `expected` must equal `seq`, otherwise `approval_stale`. Each success increments `seq`.
- **Sequence and replay.** The op carries everything replay needs: workspace, setup, kind, the answers after the change, values, digest, actor and `At`. Replay re-applies the op without evaluating, so a future rules change cannot alter history.
- **Names.** The command names avoid `propose`, `request`, `withdraw`, `discard`, `supersede` and `mark`. The setup store is not a proposal store.
- **Step-up.** It applies automatically (`stepup.go:44`). The Hold total becomes 408.

# 5. Reads

- `GET /api/v1/onboarding/setups` returns a list of open and retired setups: id, cloud, label, state, createdAt, and the current question or outcome. It is bounded to 1,000 items.
- `GET /api/v1/onboarding/setups/{id}` returns the setup, values included, plus `evaluation`, computed with the **current** embedded rules.
- **Admission.** Session, CSRF and `s.access`, then `AdministerInstallation`, or any right in the two data bundles (redesign 1.2), held for the session workspace. Data-bundle holders can then follow a colleague's hand-off link (redesign 3.7).
  - Members without the Administrator role cannot read it. This is the Q-R4 (a) limit, recorded in section 8.
- **Tenant.** The workspace comes from the session. A foreign or unknown ID answers 404 (`unsupported_command`).
- OpenAPI `x-reads` entries carry `x-admission` and `x-tenant`.

# 6. Rules change (digest) and detected facts

- **Read after a rules change.** When the embedded `RulesDigest` differs from the setup's `rulesDigest`, the read re-walks the stored answers with the current rules. It returns the result with `rules_changed: true` and the `invalidated` list, and changes nothing stored.
- **Next save.** The next `setup_answer` or `setup_exit` stores only the answers that are still valid, together with the new digest.
- **A schema other than 1** cannot occur in R2b, because the embedded schema is fixed. Parsing the rules fails closed at boot.
- **Stale detected facts.** A stored fact value that the current rules no longer list counts as **absent**, not as `invalid_input`.
  - The read reports it in `stale_facts`, and the next save drops it.
  - This decides the open point in r2a-design.md section 10: detection must never block the wizard.
  - R2b writes no facts, so this is tested by seeding the store directly.

# 7. Tests

- **Store package.**
  - Start, answer, exit and retire, with the limits.
  - Values: format, unknown name, 8-entry cap.
  - Invalid answer, off-path question, `invalid_stage` for an exit without a conflict.
  - The deterministic op, and replay of every op kind.
  - The re-walk after a digest change, using a test rules file.
  - A stale fact counted as absent.
- **Server.**
  - Each command through HTTP on a `SeedNone` server and a `SeedSample` server.
  - A wrong `expected` answers `approval_stale`.
  - A foreign workspace and an unknown ID answer `permission_denied` for commands and 404 for reads.
  - A non-administrator member is refused.
  - Restart with `--data` restores setups. A byte-flipped journal makes `Start` fail with `ErrConfig`, and a failed write stops the store with `dependency_unavailable`.
  - The account ID never appears in logs (checked by capturing the log).
  - Hold rows and the 408 count.
  - Step-up on each command.
  - The OpenAPI read entries.
- **Structural guards.** `TestProposalStoresCoverEveryProposingNamespace`, `TestOneServerClock`, `TestGrantChangesHaveFixedCallSites` (no grant site is added), `SourceRules` and `Hold`.

# 8. Residuals and owner-visible limits

- Members without the Administrator role cannot read a setup or the hand-off guide until Q-R4 is decided.
- No fact is detected until step 1, so `confirm` questions behave as `ask`.
- The console still runs the old S01 draft store until R2c.

# 9. Review class and owned files

- **Review:** security and tenant (store scope, admission, values), and public contract (commands, reads, journal format). Required before code.
- **Owned files:**
  - `modules/onboarding/setupstore/*`
  - `apps/api/server/setupcmds.go` and its tests
  - in `apps/api/server`: `server.go` (registration), `seed.go` (opening the journal), `ledger.go` (`Close`), `boundary.go` (two GET routes), `trusthold.go` and `trust_hold_test.go`, `openapi.go` (merging the reads)
  - `docs/ui/screen-binding-register.md`
  - this document

# 10. Review record

Not yet reviewed.
