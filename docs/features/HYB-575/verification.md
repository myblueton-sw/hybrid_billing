---
type: Report
title: Collector regression and live qualification status
description: Follow-up to the HYB-574 provider depth audit covering SDK packaging and AWS and OCI identity failures.
status: draft
ticket: HYB-575
updated: 2027-01-02
---

# Collector regression and live qualification status

[HYB-575](https://linear.app/myblueton/issue/HYB-575) carries forward the reviewed correction from bcc70eb0 after PR 1003 merged at 7134cab8. The only integration conflicts concerned wiki ticket metadata.

On 2027-01-01 KST, mac_mini, root reproduced both generic failures from the [provider depth review](../HYB-574/provider-depth.md#separate-checks-and-gaps) with the real AWS and OCI SDKs, isolated profiles and blocked network calls. Both new scheduler tests failed before the adapter correction. After the correction both yielded the identity hold with zero cost entries. The other 19 providers refused missing credentials and all 21 refused removed approvals in the isolated harness.

- A fresh Python 3.12.13 environment installed the service requirements at 0a86f905. The dependency check passed for 77 packages, and all 13 module and symbol probes passed. The OSS and OBS packages emitted Python escape sequence warnings on import.
- The six affected Python suites passed 147 tests. Console tests passed 2,497 with five skips, including a new three-language regression for profile guidance, aliases, demo isolation and stopped checks. Type checking and the production build passed.
- Independent design and change review passed for the scoped worker, console, tests and installation guidance. Existing approval, retry, account and billing constraints remain in force. Owner screen acceptance remains separate.
- Live qualification remains **0 of 21 attempted**. The three running API instances were sample servers without approved jobs. No target installation, approved account scopes, windows or paid query limits were identified. No remote provider operation or production installation took place. For each provider in the matrix, verify the approved identity and scope, first delivery, row counts and repeat behavior against the authorized installation before claiming readiness.

## Integration with main at 9cea529f

On 2027-01-02 the installation guide and scheduled connection tests conflicted with PR 1005. The integrated branch retains its [full worker requirements](../../../tools/focus-provider-requirements.txt), shared storage handler, automatic activation and deferred download tests. Both base and full worker environments passed dependency checks. The full environment passed 13 SDK probes. Missing profiles already yielded identity holds on main. Malformed AWS configuration and incomplete OCI configuration reproduced generic failures before the two additional checks. All 161 tests across the six Python suites passed with no skips after correction. Console type checking and build passed with 2,497 tests passing and five skipped. Independent integration design and code reviews passed. All three running servers still used samples with no approved jobs. Live qualification remains open.

## Private account rehearsal on ccd21747

On 2027-01-02 root built the Go API with stripped debug symbols and the console with Vite on macOS 26.2 arm64, Go 1.26.2, Node 25.8.1 and Python 3.12.13. The default Go link ran out of disk space. The stripped build succeeded. The API ran with seed none and a new loopback data directory. An isolated worker rejected outbound socket connections and substituted [fixture transports and synthetic approvals](../../../tests/focus_import/test_scheduled_connections.py) for real storage, queries, APIs and report downloads. No existing server was reconfigured.

Chromium activated a temporary administrator and submitted 21 manual starts through the Korean console. Each request addressed its own approved account. Google Cloud initially lacked its synthetic credential setting. The worker returned an identity hold with no new costs. Supplying the missing fixture and retrying through the scheduler produced a verified delivery. MongoDB Atlas, Pinecone and Redis Cloud passed through report polling. The 21 first receipts contained two rows each. All 21 account selections survived navigation to cost exploration and monthly settlement. The projected results were 19 input amounts of USD 10.02 each, one Databricks estimate of USD 10.02 and usage only for CoreWeave.

The browser submitted Check now for each account. All 21 returned unchanged after polling. After shutting down the isolated server, root advanced the worker clock past the stored due times and invoked the scheduler with a daily test catalog. All 21 attempt counters advanced without another start command. The three reports required a second tick. The database retained exactly 21 receipts and 21 cost input records.

A first Azure recovery assertion incorrectly expected a missing file to stop the schedule after three checks. The [file reader](../../../modules/focus_import/account_sources.py) and [scheduler](../../../modules/focus_import/schedule.py) distinguish an absent file from an invalid bundle. Three checks with no file kept the schedule enabled with zero counted failures. Restoring the file allowed the next check to recover. A malformed bundle then stopped the schedule after three failures. Restoring the original synthetic file and restarting returned all accounts to unchanged without additional receipts or costs.

The browser observed a pre-login session 401 and 404 responses on the optional demo sign-in and portal access probes. All 42 schedule commands returned HTTP 200. These results cover internal behavior on this host only. Live authentication, provider availability, remote fees, financial postings and owner screen acceptance remain unverified.
