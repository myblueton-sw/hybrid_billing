---
type: ImplementationPlan
title: HYB-538 developer helper integration
description: Scope, trust boundaries and checks for importing the developer tools.
status: draft
ticket: HYB-538
updated: 2026-12-31
---

# Developer helper integration

On 2026-12-31 the owner requested compatibility, targeted testing and a main merge of the eight remaining files from c0bf9c80 under [HYB-538](https://linear.app/myblueton/issue/HYB-538). Keep February open. Root owns integration and QA. An independent reviewer checks credential handling and command contracts. The base is 9b7fd41d.

## Design

The two callers at scripts/agent_cli.py:4 and scripts/linear_mcp_check.py:4 in the checkpoint depend on obsolete imports. Its tests/test_linear_binding.py:18-29 uses an obsolete workspace. Adopt [.linear.json](../../../.linear.json) lines 2–6 and [linear_workspace.py](../../../scripts/linear_workspace.py) lines 18–95 for both callers. Reuse the existing GraphQL verification and one key read per invocation. Require the configured organization, exact team and unique project. Reject malformed binding, missing or in-tree key, mismatch or unsuccessful transport before execution or MCP. Reject credential redirects and suppress external error bodies. Preserve existing ticket commands.

Only launch a trusted installed codex or claude from the repository root with the verified value in the child environment for the local MCP configuration. The caller must trust the installation, PATH, project configuration and child processes. Never put the value in arguments or output. The MCP probe uses the same verified key for Linear initialization and tool discovery only. Require matching JSON-RPC responses and handle JSON or event streams. Discovery does not establish ticket permissions.

Bring in scripts/claude_review.py, jev_hook.py, jev_keychain.py and jev_smoke.py as optional developer commands. Require a trusted nonsecret review brief and a locally installed reviewer role. Restrict the macOS keychain option to JEV. Keep JEV advisory and use only boolean signals from prompts. No hook registration, local agent configuration, product or ledger changes.

## Verification plan

Use tests/test_linear_binding.py and tests/test_jev_hook.py with synthetic credentials, simulated GraphQL and MCP responses, mocked subprocesses and isolated audit paths. Cover successful dispatch, mismatches, redirects, invalid responses, missing credentials and JEV fallback. Verify the local binding if available. Compare original demo hashes and February state after merge.

## Review

Independent security and contract design review on 2026-12-31 at 9b7fd41d with checkpoint c0bf9c80 passed. Check the returned team key explicitly and refuse an incomplete project listing before deciding uniqueness.

## Verification on mac_mini

On 2026-12-31 the integration worktree based on 9b7fd41d passed all 25 tests with Python 3.14.3 on Darwin arm64 using `PYTHONPATH=tests python3 -B -m unittest -v test_linear_binding test_jev_hook`. The two HTTP error cases emitted resource warnings. After explicitly closing those responses the same two cases passed under `-W error::ResourceWarning`. Separate subprocess probes for verify, agent_cli and linear_mcp_check with a missing file passed the refusal checks.

Local `python3 -B scripts/linear_workspace.py verify` reported a missing key file. Live CLI GraphQL and MCP are UNVERIFIED. Ticket tracking used the separately authenticated Linear connector. Tests simulated JEV, macOS Keychain and external agent processes. No external agent run, production credentials or live JEV verdict were required for these tests.

Independent security and contract change review of 9b7fd41d through 8202388f passed on 2026-12-31 with no blockers. It confirmed the returned team and project checks and inspected tests without rerunning them. The probe prints only connection status and tool count. The local CLI needs the external key file configured in .linear.json. The macOS keychain helper accepts only JEV.
