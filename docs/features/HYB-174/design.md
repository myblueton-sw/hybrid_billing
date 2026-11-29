---
title: HYB-174, customer usage path under identity state and answer-based admission
status: stable
ticket: HYB-174
updated: 2026-11-29
---

# Facts (read 2026-11-29)

- **Separate subject records.** `modules/customeraccess` keeps its own subject records (`Subject{ID, Active, Epoch, Grants}`) through `Store.PutSubject`. `stamp.subject` is the version of that record, so a grant change is detected today (`authorization.go:20`, `store.go:116`).
- **Unverified principal.** `authorize` admits a `Principal{Installation, SubjectID, Epoch, ValidUntil}` produced by a caller-supplied `VerifyFunc`, and anyone can construct one.
- **One production consumer, also unwired.** `modules/customerusage` uses `VerifyFunc`, `*Store` and the `Principal` fields:
  - `gateway.go:16-17` and `:138-143`, and `profile.go:91`;
  - `exports.go:27-28` (`recipientOf`), and `:80` and `:132`, which re-wrap an already verified principal as `func(context.Context) (ca.Principal, error) { return p, nil }`.
  - No server package imports `customeraccess` or `customerusage`. The C01–C03 screens are design candidates with no live read. The ticket says the path must not be exposed until this is done.
- **Identity changes don't reach it.** A suspension, departure or membership removal in `modules/identity` changes nothing in either module.
- **The precedent is HB-173** (`docs/features/HB-173/plan.md`).
  - `auth.SubjectSource` (`Subject(id) (auth.Subject, bool)`, `Member`, `Generation`) is served by an adapter over `identity.Subjects`, which returns `(Kind, UserState, epoch, ok)`. The adapter maps departed to suspended and denies an unknown kind.
  - Decisions take an `identity.Answer` through `modules/gate`, which rechecks it after the decision. An import-walk test enforces the boundary.

# Decision

## 1. Admission: an unforgeable admitted principal

- **The token.** A new package, `modules/customeraccess/internal/seal`, defines `Key` (`NewKey`, `Bind(owner)`, `Owns(candidate)`) and `Seal` (`New(key) Seal`), both with unexported fields. Go's `internal` rule means only packages under `modules/customeraccess/` can import it.
- **The admitted value.** `customeraccess.Admitted` replaces `Principal`.
  - All of its fields are unexported: installation, workspace, subject, epoch, valid-until, a `Seal`, and a `recheck func() error`.
  - It has read-only accessors.
  - The only constructor is `customeraccess.Admit(seal, installation, workspace, subject, epoch, validUntil, recheck) (Admitted, error)`. It refuses a zero seal and a nil recheck. Code outside the tree cannot obtain a non-zero seal.
- **The only producer.** A new package, `modules/customeraccess/identityadmit`, imports `modules/identity` and the internal seal. Its only producer is `Binding.Admit(answer)`, where `Binding` comes from `identityadmit.New(registry)` (section 5). It:
  - calls `registry.Boundary().Recheck(answer)`;
  - takes the installation, workspace, user, epoch and not-after from the answer;
  - sets `recheck` to re-run `Boundary().Recheck(answer)`. That catches session revocation, unlinking and credential revocation (review B4).
- **The service.** `VerifyFunc` is removed. `Service` takes `AdmitFunc func(context.Context) (Admitted, error)`.
- **An import test** in `identityadmit` asserts that `internal/seal` is imported only by `customeraccess`, `identityadmit` and their tests. This records the boundary, which the Go toolchain already enforces.

## 2. Subjects come from identity

- **The source interface.** `customeraccess.SubjectSource` has three methods: `Subject(id) (kind string, active bool, epoch uint64, ok bool)`, `Member(workspace, id) (joined uint64, ok bool)` and `Generation() uint64`.
- **The adapter.** `identityadmit.Source(*identity.Subjects)` implements it with HB-173's mapping:
  - a departed or suspended user is inactive;
  - an unknown kind is reported as not found;
  - the kind is `human` or `service`.
- **The store.**
  - `NewStore(installation, workspace, fields, clock, source)`. It refuses a nil source and an invalid workspace. The source-less constructor and `PutSubject` are removed.
  - `PutGrants(subjectID, grants, expected) (version, error)`:
    - accepts grants only for a `human` subject that is an active member of the store's workspace;
    - refuses service accounts, because the customer usage path is for people and HB-173 lets a service act only as itself;
    - records the member's `joined` value;
    - versions the grant set per subject, and an empty set revokes.
- **`authorize` denies when** any of these holds:
  - the admitted installation or workspace differs from the store's;
  - the subject is unknown or inactive;
  - the admitted epoch differs from the source epoch;
  - the subject is not an active member;
  - the grants' recorded `joined` differs from the current value;
  - no grant covers the scope, action and fields.

## 3. Consistency (review B3, B4)

- **The stamp** holds the grant-set version (replacing the subject record version), the store generation, the source generation, and the company and tenant versions.
- **Generation check.** `authorize` reads `source.Generation()` before its first source read and after its last. If they differ, it denies.
- **Order of checks in `query`:**
  1. `Admitted.recheck()`;
  2. authorize (before);
  3. read;
  4. authorize (after), with stamps that must be equal;
  5. validate the rows;
  6. authorize again;
  7. `Admitted.recheck()`. A failure at any step denies.
- **`Capture` and `QueryPinned`** compare the full stamp. So any grant change, identity change or source generation change between capture and download denies.
- **Lock order.** The store's lock is held while the source takes the identity lock. This is safe because the source never calls back into `customeraccess`; the adapter calls only `identity.Subjects`.
- **Availability.** Any identity change in the installation invalidates open checkpoints. That matches HB-173, and the user simply creates the export again.

## 4. Migrating `customerusage`

- **Gateway.** `NewGateway(admit customeraccess.AdmitFunc, store, ...)`. The `Gateway` keeps `admit`, and its query compares `Admitted.Installation()` with the profile.
- **Exports.**
  - `Create` admits once, stores the owner from the `Admitted` accessors (installation, subject, epoch), and captures.
  - The download admits again through the gateway's `AdmitFunc` (not a re-wrapped value), checks the owner, then runs `QueryPinned`, which rechecks.
  - The `func(...) { return p, nil }` wrappers are removed.

## 5. One registry binding (re-review C1, C2)

**C1: admission and the source are bound to one registry.** Without this, outside code could build its own `identity.Registry`, issue an answer from it and pass it in.
- `internal/seal` adds `Key`, an unexported pointer identity made by `seal.NewKey()`. A `Seal` carries the key it was made for.
- `identityadmit.New(registry) *Binding` creates one key. It exposes `Source()`, the subject source, and `Admit(answer) (customeraccess.Admitted, error)`. The admitted value is sealed with that key.
- `SubjectSource` gains `Key() seal.Key`. Only packages under `modules/customeraccess/` can implement it.
- `authorize` denies an admitted value whose seal key differs from the store source's key.
- There is no free-standing `FromAnswer(registry, answer)`.
- **Implementation.** `identityadmit.New` binds its key to the single source it creates (`Key.Bind`). `NewStore` accepts a source only when `source.Key().Owns(source)` holds, so a wrapper that embeds a real source and forwards `Key()` is refused (`TestAWrappedSourceIsRefusedByTheStore`).

**C2: services are refused at admission as well.**
- `Binding.Admit` refuses an answer whose kind is `service`.
- `authorize` denies a subject whose source kind is `service`.

**Lock order.** Both `recheck` calls run outside the store lock.

**Import test.** It walks every package under `modules/` and `apps/`. Outside `modules/customeraccess/...`, no package may import `internal/seal`, and only `identityadmit` may construct `Admitted` (through `customeraccess.Admit`).

**Added test:** an answer from a foreign `identity.Registry` with a matching installation, user and epoch is denied.

# Tests

- **`customeraccess`, with a fake source and admitted values minted through the internal seal.** Each of these denies:
  - suspension;
  - departure;
  - epoch change;
  - membership removal;
  - membership recreation after the grant;
  - a grant revoked between before and after, and after Capture;
  - a generation change during authorize;
  - an unavailable source (generation 0, subject not found);
  - an installation or workspace mismatch from the admitter;
  - a recheck that fails before the decision and after it;
  - a service subject in `PutGrants`.
- **The constructors.** `NewStore` refuses a nil source and an invalid workspace.
- **Existing behaviour.** The existing query, checkpoint and revocation cases move to the source store and keep their assertions.
- **`identityadmit`, against a real `identity.Registry`:**
  - an admitted member reads;
  - after a suspension, a departure or a membership removal, the same answer is denied;
  - after a revocation that `Recheck` rejects, it is denied;
  - the import-boundary test.
- **`customerusage`:**
  - the existing gateway and export tests run on the new API;
  - an export created and then downloaded after the owner's suspension is denied;
  - an export downloaded by another user is denied.

# Out of scope

- Exposing a route, and the C02 live binding. Wiring `identityadmit.Binding.Admit` into a request handler is part of that binding.
- Folding grants into `modules/auth`.
