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
  - It is opened in `Start` for both seeds (`seed.go:90`). The `Start` failure path releases it (`seed.go:149-163`), and `Close` closes it (`ledger.go:127`).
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
- **New server file `apps/api/server/setupcmds.go`.** It holds the four commands, the two reads and the journal at `<--data>/setup/journal.jsonl` (64 MiB, `DropTorn` off).
  - The journal is opened in `Start` as a step after the role journal, returning `changed=false`.
  - It is released on the `Start` failure path (`seed.go:149-163`) and closed in `Close`.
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
  id             string      // "setup-<n>", n from a per-workspace sequence; the op carries it and replay verifies it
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

- **Values.**
  - The allowed names and formats are fixed. `aws_account_id` must match `^[0-9]{12}$`.
  - An empty string clears a value.
  - An unknown name, a repeated key or malformed JSON is refused with `invalid_request` naming only the field `values`.
- **Where values and labels appear.** Account IDs and labels are never logged, never echoed in errors and never put in outcome fields (design.md 5.6). The full account ID is stored only in the owner-only (0600) journal under `--data`.
- **Who sees the account ID.** Reads return it in full only to holders of `administer_installation`, because the wizard needs it to build the role ARN. Holders of data rights only see the last four digits, which is the display mask of redesign 3.7.
- **Clock.** The store package never reads the wall clock. Time comes only from the command context or the op's `At`, and its source guard asserts this.
- **Limits.**
  - 1,000 setups per workspace, open or retired;
  - 64 answers, 16 facts and 8 values per setup;
  - the journal holds 64 MiB, and `ErrFull` answers `dependency_unavailable` and stops the store, as the role journal does.

# 4. Commands

Every command has the following:

- `Permission{Action: AdministerInstallation, Kind: InstallationKind}`, `Mutating: true` and `Rationale: false`.
- The envelope's `expected_revision` is mandatory for all four commands, including `start` (`execute.go:67-69`).
- Every command except `setup_start` has the field `expected` (the setup `seq`) and declares `Refusals: {ApprovalStale, InvalidStage}`, as normalize does (`normalizecmds.go:512`). `Target.Key` is the setup ID, so the object lock is taken (`execute.go:252-262`).
- Like normalize (`normalizecmds.go:124-127`), the handler admits only the console client and human sessions.
- A command on a retired setup answers `invalid_stage`.

Root's reasons for `AdministerInstallation`:

- Connecting a cloud is an administrator task (Vantage "Integration Owner", DoiT "Admin" in references.md section 1).
- It adds no new right (design-first "no new rights").

| Command | Target | Fields | Effect | Hold |
| --- | --- | --- | --- | --- |
| `onboarding.setup_start` | `setups` | `cloud` (enum of clouds in the rules), `label` (text ≤ 80) | Creates `setup-<n>` with no answers, and records the schema and digest | refuse (`reasonChange`) |
| `onboarding.setup_answer` | setup ID | `expected`; `question` and `option` (both or neither); `values` (optional) | Applies the answer, evaluates and keeps only the answers on the path. It returns the canonical evaluation in `fields.evaluation`. An invalid answer or an off-path question answers `invalid_request` and changes nothing | refuse (`reasonChange`) |
| `onboarding.setup_exit` | setup ID | `expected`, `exit` (enum `use_detected`, `go_back`) | Applies `UseDetected` or `GoBack` to the current conflict. With no conflict it answers `invalid_stage` | refuse (`reasonChange`) |
| `onboarding.setup_retire` | setup ID | `expected` | Sets the state to `retired`. Answers stay readable as history | refuse (`reasonChange`): retiring stops no harmful effect |

- `setup_values` (the account ID) is the field `values` on `setup_answer`, a JSON object of at most 8 entries. It avoids a fifth command and is validated as in section 3.
- **Revision.** `Resolve` returns the server revision, as normalize does (`normalizecmds.go:83`). `expected` must equal `seq`, otherwise `approval_stale`. Each success increments `seq`.
- **Append, then apply.** A command builds the deterministic op, appends it to the journal and only then applies it in memory. If the append fails, nothing changes and the store stops. While the store is stopped, commands and reads answer `dependency_unavailable` (503).
- **Sequence and replay.** The op carries everything replay needs: workspace, setup ID, kind, the answers after the change, values, digest, actor and `At`.
  - Replay re-applies the op without re-evaluating, so a future rules change cannot alter history.
  - Replay still validates: strict decoding, a non-zero `At`, continuity of the per-setup `seq` and of the per-workspace ID sequence, a known workspace, the limits and the value formats.
  - Any failure makes `Start` fail with `ErrConfig`.
- **Names.** The command names avoid `propose`, `request`, `withdraw`, `discard`, `supersede` and `mark`. The setup store is not a proposal store.
- **Step-up.** It applies automatically (`stepup.go:44`).
- **Hold count.** The Hold total becomes the count on main plus 4 at merge time: 408 on today's main, or 411 if R0a (+3) merges first. Whichever of R0a and R2b merges second rebases and updates the count.

# 5. Reads

- `GET /api/v1/onboarding/setups?after=&limit=` returns a list of open and retired setups: id, cloud, label, state, createdAt, and the current question or outcome. It is ordered by ID, with `limit` 1–100 (default 50) and `after` paging, as the normalize lists do.
- `GET /api/v1/onboarding/setups/{id}` returns the setup, values included, plus `evaluation`, computed with the **current** embedded rules.
- **Admission.**
  - Session, CSRF and `s.access` first.
  - Then the caller must have the membership role Administrator **and** hold, for the session workspace, at least one of the installation rights `administer_installation`, `import_sources`, `declare_mappings`, `run_normalization`, `run_reconciliation`, `verify_extractions`, `publish_inputs` or `adopt_mappings`.
  - Admission checks rights, not bundle records, so it works on main before R0a.
  - `confirm_input` and `view_cost` do not admit, because they are not installation actions and the gate does not apply the role check to them (`modules/auth/types.go:212-222`).
  - Members without the Administrator role cannot read a setup. This is the Q-R4 (a) limit, recorded in section 8.
- **Tenant.** The workspace comes from the session. A foreign or unknown ID answers 404 (`unsupported_command`).
- OpenAPI `x-reads` entries carry `x-admission` and `x-tenant`.

# 6. Rules change (digest) and detected facts

- **Read after a rules change.** When the embedded `RulesDigest` differs from the setup's `rulesDigest`, the read re-walks the stored answers with the current rules. It returns the result with `rules_changed: true` and the `invalidated` list, and changes nothing stored.
- **Next save.** The next `setup_answer` or `setup_exit` stores only the answers that are still valid, together with the new digest.
- **A cloud the rules no longer have.** The read returns `cloud_removed: true` with no evaluation, and every command except retire answers `invalid_stage`.
- **A schema other than 1** cannot occur in R2b, because the embedded schema is fixed. Parsing the rules fails closed at boot.
- **Stale detected facts.** A stored fact value that the current rules no longer list, or a fact ID they no longer have, counts as **absent**, not as `invalid_input`. Facts are filtered before `Evaluate` is called.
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
  - A non-administrator member is refused, including one who holds `view_cost` on the input-review kind.
  - A data-right holder sees the masked account ID, and an `administer_installation` holder sees the full ID.
  - IDs are numbered per workspace, so one workspace's IDs reveal nothing about another's.
  - Commands on a retired setup, and a cloud removed from the rules.
  - After a failed append, both reads and commands answer 503, and nothing was applied.
  - Replay validation, with a seq gap and a bad value format.
  - The label and the account ID never appear in logs or errors.
  - Restart with `--data` restores setups. A byte-flipped journal makes `Start` fail with `ErrConfig`, and a failed write stops the store with `dependency_unavailable`.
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

- **Round 1** (security, tenant and public contract, of `bbc6f928`): PASS WITH CONDITIONS. Folded as follows:
  - 1, HIGH: admission through non-installation rights → section 5, admission by named installation rights plus the Administrator role, and a negative test;
  - 2: the log rule and masking → section 3, values;
  - 3: the per-workspace ID sequence → section 3;
  - 4: the wiring of `expected`, the refusals and `Target.Key` → section 4;
  - 5: append, then apply, and 503 when stopped → section 4;
  - 6: Start release → section 2;
  - 7: the Hold count against R0a → section 4;
  - 8: replay validation and stale fact IDs and clouds → sections 4 and 6;
  - 9: field semantics → sections 3 and 4;
  - 10: paging, the client restriction and the retire row → sections 3, 4 and 5;
  - 11: the clock → section 3.

  These folds stay within the reviewed structure. The R2b change review checks them.

# 11. Implementation notes

Recorded by the R2b implementer. Each item is a choice the design left open or a correction where the code base differs from the design text.

- **Refusals.** The design declares `Refusals: {ApprovalStale, InvalidStage}`. The command registry accepts only declarable codes in `Refusals` (`modules/commands/types.go:92`), and `invalid_stage` is not one; declaring it makes registration fail. The three non-start commands therefore declare only `approval_stale`. `invalid_stage` is still returned, because it is a handler code (`types.go:85`).
- **Rules import.** The server source guard forbids importing `packages/contracts/*` outside named files (`apps/api/server/source_test.go:45-52`). `setupstore.Embedded()` loads the embedded rules with `RulesSchema` and `RulesDigest`, so the import sits in the store package, whose own guard allows it.
- **Registration.** The definitions are registered by a `registerSetups` step in `New` (`server.go`) after `registerUsers`, so `admin.go` is unchanged.
- **Setup limit.** The 1,001st start answers `prerequisite_failed` with no reason. A declared reason would break the guard that pins `pricing_policy.capture` as the only command with declared reasons (`capturereasons_test.go:42-52`).
- **An empty answer.** `setup_answer` with no question, option or values is accepted as a save. It re-walks the stored answers, keeps those still on the path, drops stale facts and stores the current digest (section 6, "Next save").
- **Mask.** A masked account ID keeps its length and shows the last four digits, for example `********1098`. The detail read adds `values_masked`.
- **Admission.** The reader checks the Administrator role explicitly and then asks the gate for each of the eight rights; the gate's installation-scope rule (`gate.go:113`) gives the same result. A stopped store answers a read with 503 only after admission. A command reaches the stopped answer while its target is resolved, before the gate decision, so an unadmitted caller can learn only that setups are unavailable, never a setup's content.
- **Refusal fields.** `invalid_request` names one field: `cloud`, `label`, `question`, `option`, `values`, `exit` or `expected`. No value is echoed.
- **Apply failure.** If an append succeeds but the in-memory apply fails, the store also stops, because memory and journal would otherwise differ.
- **Replay.** A start record is not checked against the current clouds, so a later rules change cannot make history fail. The known-workspace check is in the server's restore (`op.Workspace` must equal the boot workspace).
- **Concurrency.** The store has no lock of its own. Commands run under the server's domain write lock and reads under its read lock.
- **OpenAPI.** The two `x-reads` entries also carry `x-role` (`administrator`) and `x-masking`.
- **Hold count.** The count is 408 on this base (`d93a05a4`), where R0a has not merged.

**Change review (2026-12-07).** The independent security, tenant and public-contract change review of `ec9089b7` passed with no blocking finding. Three non-blocking findings were fixed: labels also refuse Unicode format characters (category Cf, such as U+202E and U+200D) so a label cannot reorder or hide text on screen; a host without a journal recorder now answers as stopped instead of changing memory only; and the admission wording above now says that a stopped store's 503 reaches commands before the gate decision. One is carried forward: the `evaluation` outcome field is bounded by the 4,096-byte value limit; the current rules file stays below it, and a test pinning the largest canonical evaluation below the limit is a residual for the step that grows the rules.
