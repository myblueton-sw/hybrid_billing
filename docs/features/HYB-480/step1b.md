---
type: Design
title: HYB-480 step 1b AWS FOCUS export reader
description: Records step 1b of HYB-480, the modules/focusread package and the hb-api focus-read init|read command that read an AWS Data Exports FOCUS 1.2 delivery from S3 or a local copy into owner-only local files with digests and a complete, partial, awaiting or denied state; tested only against synthetic stubs, with no real AWS account used and no intake registration yet.
status: draft
ticket: HYB-480
updated: 2026-12-07
tags: [HYB-480, focus, connectors, security, cli]
sources:
  - resource: design.md
  - resource: redesign.md
  - resource: ../../../modules/focusread/reader.go
  - resource: ../../../modules/focusread/s3.go
  - resource: ../../../modules/focusread/sigv4.go
  - resource: ../../../modules/focusread/secrets.go
  - resource: ../../../modules/focusread/dirs.go
  - resource: ../../../apps/api/cmd/hb-api/focusread.go
---

# HYB-480 step 1b: AWS FOCUS export reader

Part of [design.md](design.md) step 1 (read path 4.1, security 5.1 to 5.7, run model 5.9), split so that column admission (step 1a) and intake registration (step 1d) land separately. Built on `origin/main` `24bec40b`.

## 1. What it reads

Layout, from AWS Data Exports documentation cited in design.md (A6, A7, A9; pages read 2026-12-06, not re-read for this step):

- Manifest: `<prefix>/<export>/metadata/BILLING_PERIOD=YYYY-MM/<export>-Manifest.json`.
- Data: keys under `<prefix>/<export>/data/BILLING_PERIOD=YYYY-MM/`, with or without the create-new `<timestamp>-<execution-id>/` folder.
- Manifest fields used: `executionId`, `exportArn` (only to derive the masked account), `dataFiles[]` (full `s3://<bucket>/<key>` URIs) and `additionalInfo.rowCount`. Other fields are ignored.

The reader never lists `data/`: file names come only from `dataFiles[]`. A data file is refused, and nothing is kept, when its URI names another bucket, lies outside the export's data prefix for the period, is not `.csv.gz` (Q10), has a name that is not portable (see 4), or repeats another file name case-insensitively.

## 2. Delivery states and exit codes

| State | Condition | Exit |
| --- | --- | --- |
| `complete` | manifest present; every `dataFiles[]` object downloaded, gunzipped and parsed as CSV; total data rows (header excluded) equal `rowCount`; manifest unchanged after the files were read | 0 |
| `partial` | a file is missing, unreadable (not gzip or not CSV), over a size bound (section 4, reason `too_large`), or the row total differs from `rowCount` | 2 |
| `awaiting` | the manifest object does not exist (404) | 3 |
| `denied` | the token service, the manifest or any data file answers 401 or 403; a denial outranks `partial` | 4 |
| other | invalid flags or files, refused directories, storage status other than 200, 403 or 404, manifest outside scope, or the manifest changed while reading | 1 |

Exit codes match design.md 5.7.

Revisions: document `aws:<export>:<YYYY-MM>`. Each new `executionId` gets the next revision number in `<downloads-dir>/<workspace>/<connection>/aws_<export>_<YYYY-MM>/ledger.json`, in first-seen order. The same `executionId` again is `unchanged` when its recorded complete delivery still matches the manifest digest and each local file's digest and size; otherwise the revision is read again into the same number. A delivery that is not complete keeps only `manifest.json` and `delivery.json` in its revision directory: data files are removed so a held delivery cannot be uploaded by mistake. Each listed file carries `kept`: `true` only when the delivery is complete and the file is on disk, `false` when it was downloaded and then removed. A changed manifest digest after the files were read removes the revision directory and exits 1.

Output: `<downloads-dir>/<workspace>/<connection>/aws_<export>_<YYYY-MM>/<revision>/` with the data files, `manifest.json` (the manifest bytes) and `delivery.json` (document, revision, execution ID, manifest SHA-256, state, per-file SHA-256, bytes and rows, totals, problems, read time). Standard output carries the same summary as JSON. No intake registration happens here (step 1d).

## 3. Command

`hb-api focus-read init|read` with the design.md 5.7 flags `--provider aws`, `--workspace`, `--connection`, `--secrets-dir`, `--downloads-dir`, `--period`, `--proxy`, plus these additions, which are contract changes to be reviewed with this step:

- `--data` (default `.hb-api`, as the server): needed to refuse directories inside the server data directory (5.1).
- `init` only: `--role-arn`, `--bucket`, `--region`, `--prefix`, `--export`, the customer's "Send us" values (guide 3.1 item 7). `init` can be run again to set them; the external ID is never regenerated and never accepted from a flag.
- `read` only: `--source-dir`, a local copy of the bucket with the same key layout, read instead of S3 (no credentials loaded).

`init` creates `<secrets-dir>/<workspace>/<connection>.json` (provider, 32-byte `crypto/rand` hex external ID, location), appends `sha256(external ID) <workspace>/<connection>` to `<secrets-dir>/external-ids.index` (refusing a digest indexed for another connection), creates `<secrets-dir>/installation/log.key` once, and prints the credential reference `cred-<16 hex>` and the external ID to standard output (A12: not secret; the operator gives it to the customer). Logs carry the reference, never the external ID.

`read` over S3 needs `<secrets-dir>/installation/aws.json`, written by the operator: `{"access_key_id": ..., "secret_access_key": ..., "created": "YYYY-MM-DD"}` (design.md 5.2 R2). A warning is logged from day 80; the read is refused after day 90.

## 4. Security

- **Start refusal (5.1).** The secrets and downloads directories (and `--source-dir`) must exist and must not be inside a Git work tree (parents walked for `.git`, file or directory). Secrets and downloads must have no group or other permission bits and be owned by the running user; they must not be inside or equal to `--data` or each other, and `--data` must not be inside them, compared by file identity after resolving symbolic links. On any non-Unix platform, including Windows, the command refuses to start because no ACL check exists. Refusal messages name the flag, not the path.
- **Secrets files** are read with `Lstat` (regular file, owner-only), at most 64 KiB, unknown JSON fields refused, and written through a temporary file renamed into place with mode 0600.
- **Transport (5.3, 5.4, 5.9).** Go standard library only; SigV4 implemented in `sigv4.go` and checked against the two published AWS S3 signature examples (GET object with range, list with query). Requests issued: one `POST /` to `sts.<region>.amazonaws.com` (`AssumeRole` with the external ID, 900 seconds) and `GET` of the manifest and `dataFiles[]` keys on `<bucket>.s3.<region>.amazonaws.com`. Redirects are refused. Without `--proxy`, dialing a private, loopback, link-local or metadata address is refused (`modules/egress` ranges). The environment proxy is never used.
- **No LIST call.** Design 5.2 R1 (b) grants prefix-conditioned `s3:ListBucket` so that S3 answers a missing manifest with 404 instead of 403. The reader relies on that answer and issues no LIST request; a role without `ListBucket` reports a missing manifest as `denied`.
- **Logging (5.6).** One JSON line per run: workspace, connection, credential reference, document, state, revision, counts and `account` = `acct:<12 hex>` (HMAC-SHA256 of the `exportArn` account under the installation log key). Role ARN, bucket, external ID, access keys and session tokens are never logged or printed; `Credentials` formats as `redacted`. Standard output uses the same `acct:` form rather than the display mask, so no digits of the account appear.
- **Portable paths.** Workspace and connection IDs follow 5.5 (`[a-z0-9][a-z0-9-]{2,62}`, no broad markers). The document directory uses `_` instead of `:`. Data file names must match `[A-Za-z0-9][A-Za-z0-9._-]{0,199}`, must not end in `.`, and must not be a Windows device name (`CON`, `PRN`, `AUX`, `NUL`, `COM0-9`, `LPT0-9`, `CONIN$`, `CONOUT$`).
- **Bounds.** Manifest at most 16 MiB and 10,000 data files; each data file at most 4 GiB stored; all data files of one delivery at most 64 GiB stored together; each file at most 32 GiB after decompression; each CSV record (bytes between unquoted line breaks) at most 1 MiB, so a gzip bomb or an unterminated quoted field cannot grow memory; overruns are `too_large`. The HTTP client never asks for transfer compression (`DisableCompression`), so a stored object's bytes and digest are kept even when S3 labels it `Content-Encoding: gzip`. Each data file download has a 30-minute deadline and each manifest read 2 minutes, covering the body read; a deadline exceeded exits 1.
- **Reserved IDs.** `installation` is refused as a workspace or connection ID because `<secrets-dir>/installation/` holds the installation key and log key.
- **Concurrency.** A `.lock` file created exclusively in the connection directory refuses a second read. Interrupt and SIGTERM cancel the read and remove the lock; after SIGKILL, a crash or power loss a stale lock remains and must be removed by the operator.

## 5. Synthetic versus verified

- **No real AWS account was used.** Every run is against synthetic data: account `111122223333`, provider `sample-provider-01`, bucket `synthetic-export-bucket`, synthetic keys and tokens. The export is built at test time by gzip-compressing `tests/fixtures/focus/demo-1.2-2027-01.csv` with those values substituted.
- The S3 and STS behaviour is an `httptest` stub that accepts only `POST /` (STS form with the expected role and external ID) and `GET` under the export prefix, and checks signing scope and the session token. The real S3 and STS responses, real permissions (A13) and the real manifest shape are UNVERIFIED until the owner run of design.md step 1.
- SigV4 correctness is checked only against AWS's published examples, not a live endpoint.

## 6. Verification

Machine `macbook_pro`, macOS 27.2.1, Go 1.26.4 darwin/arm64, base `24bec40b`:

- PASS `gofmt -l modules/focusread apps/api/cmd/hb-api` (no output).
- PASS `go vet ./modules/focusread ./apps/api/cmd/hb-api`; also with `GOOS=windows GOARCH=amd64` and `GOOS=linux GOARCH=arm64` (compile only).
- PASS `go build ./...`.
- PASS `go test -count=1 ./modules/focusread ./apps/api/cmd/hb-api`; PASS `go test -count=3 -race ./modules/focusread`.
- Correction round (review of `d2169f74`, M1 and L1 to L4): PASS `gofmt`, `go vet` (also `GOOS=windows`), `go test -count=1 ./modules/focusread`, `go test -count=1 -run Focus ./apps/api/cmd/hb-api`, `go test -count=3 -race ./modules/focusread`.
- `TestSourceRules` in `modules/focusread` enforces no comments (only `//go:build` accepted), 1,500 lines and standard-library or in-repository imports.
- Linux and Windows test runs: UNVERIFIED (Windows refuses to start by design).

Tests cover: a 64 MiB no-newline gzip bomb and a 4 MiB quoted field (both `too_large`, under 32 MiB allocated), the decompressed and per-delivery caps, the download deadline, `kept`, the reserved ID, stored bytes kept under `Content-Encoding: gzip`, complete over local directory and S3 stub (byte-identical downloads, digests), unchanged repeat, next revision, tampered local file re-read, awaiting, denied (manifest, data file, token service), partial (missing, unreadable, too large, row count both ways), manifest outside scope (bucket, period, traversal, Parquet, Windows name, duplicate, empty, no execution, bad count), manifest changed while reading, lock, invalid requests, local symlink escape, method and path allow-list, server error not reported as a state, private-address dial and redirect refusal, start refusals (repository, this repository, `.git` file, permissions, nesting with `--data` including through a symbolic link), external ID index reuse, key age, and no secret, account or bucket in logs or output.

## 7. Residuals

- Step 1d: registration into intake (`storeChecked`) and evaluation marking; until then the operator uploads a complete revision's files in S03.
- 5.5 row scope check (`BillingAccountId`/`SubAccountId` against the binding) is not done here; it needs a binding (step 4).
- With `--proxy`, the private-address dial guard is off because the proxy is dialed; host names are still fixed by bucket and region.
- Bucket names with dots, and role ARNs outside the `aws` partition, are refused.
- Windows ACL check not built; Linux untested.
- A stale `.lock` remains after SIGKILL, a crash or power loss.
- Downloads retention (D06) not implemented; files stay until the operator deletes them.
- Review: independent review of `d2169f74` returned PASS WITH CONDITIONS (M1 unbounded decompression; L1 transfer compression; L2 reserved `installation`; L3 deadline, delivery cap and stale lock; L4 `kept`). All were folded into the correction commit; a bounded re-review of the correction is pending.
