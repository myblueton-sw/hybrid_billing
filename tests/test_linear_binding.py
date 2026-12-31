import io
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch
import urllib.error

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import agent_cli
import linear_mcp_check as mcp
import linear_workspace as linear


def response(body, stream=False, status=200):
    raw = io.BytesIO(body if stream else json.dumps(body).encode())
    raw.headers = {"Content-Type": "text/event-stream; charset=utf-8" if stream else "application/json"}
    raw.status = status
    return raw


def rpc(number, result):
    return {"jsonrpc": "2.0", "id": number, "result": result}


class WorkspaceBindingTests(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        folder = Path(directory.name).resolve()
        self.root = folder / "checkout"
        self.root.mkdir()
        self.key = folder / "test-key"
        self.key.write_text("synthetic-test-value\n")
        self.config = self.root / ".linear.json"
        self.config.write_bytes(linear.BINDING_PATH.read_bytes())
        self.addCleanup(patch.stopall)
        patch.object(linear, "REPO_ROOT", self.root).start()
        patch.object(linear, "BINDING_PATH", self.config).start()
        patch.dict(os.environ, {"HYBRID_BILLING_LINEAR_KEY_FILE": str(self.key),
                               "HYBRID_BILLING_LINEAR_API_KEY": "ignored"}, clear=True).start()
        patch.object(sys, "argv", ["agent_cli.py", "codex", "--help"]).start()
        self.chdir = patch.object(agent_cli.os, "chdir").start()
        self.execute = patch.object(agent_cli.os, "execvpe").start()
        self.build = patch.object(linear.urllib.request, "build_opener").start()
        self.open = self.build.return_value.open

    def binding(self, workspace="myblueton", team="HYB", projects=("Hybrid Billing",), more=False):
        return [
            response({"data": {"organization": {"urlKey": workspace}, "viewer": {"id": "viewer", "name": "Example"},
                               "teams": {"nodes": [{"key": team, "id": "team"}]}}}),
            response({"data": {"team": {"states": {"nodes": []}, "projects": {
                "nodes": [{"id": str(i), "name": name} for i, name in enumerate(projects)],
                "pageInfo": {"hasNextPage": more}}}}}),
            response({"data": {"team": {"labels": {"nodes": []}}}}),
        ]

    def test_launch_from_repo_uses_one_verified_file_value(self):
        for agent in ("codex", "claude"):
            with self.subTest(agent=agent), patch.object(sys, "argv", ["agent_cli.py", agent, "--help"]):
                self.open.side_effect = self.binding()
                with patch.object(linear, "load_key", wraps=linear.load_key) as load:
                    agent_cli.main()
                    load.assert_called_once()
                self.chdir.assert_called_with(agent_cli.REPO_ROOT)
                exe, argv, env = self.execute.call_args.args
                self.assertEqual((exe, argv), (agent, [agent, "--help"]))
                self.assertEqual(env["HYBRID_BILLING_LINEAR_API_KEY"], "synthetic-test-value")
                self.assertEqual(os.environ["HYBRID_BILLING_LINEAR_API_KEY"], "ignored")
                for call in self.open.call_args_list:
                    req = call.args[0]
                    self.assertEqual(req.full_url, linear.API_URL)
                    self.assertEqual(req.get_header("Authorization"), "synthetic-test-value")
                    self.assertNotIn(b"synthetic-test-value", req.data)

    def test_wrong_or_ambiguous_binding_blocks_both_consumers(self):
        for changes in ({"workspace": "hybrid-billing"}, {"team": "OTHER"}, {"projects": ("Other",)},
                        {"projects": ("Hybrid Billing",) * 2}, {"more": True}):
            for command in (agent_cli.main, mcp.main):
                with self.subTest(changes=changes, command=command):
                    self.open.side_effect = self.binding(**changes)
                    with self.assertRaises(linear.LinearError):
                        command()
        self.execute.assert_not_called()
        self.chdir.assert_not_called()
        self.assertTrue(all(c.args[0].full_url == linear.API_URL for c in self.open.call_args_list))

    def test_missing_empty_invalid_and_repo_keys_never_connect(self):
        for value in ("", "first\nsecond"):
            self.key.write_text(value)
            with self.assertRaises(linear.LinearError):
                agent_cli.main()
        self.key.unlink()
        with self.assertRaises(linear.LinearError):
            agent_cli.main()
        self.key.symlink_to(self.config)
        with self.assertRaisesRegex(linear.LinearError, "outside"):
            agent_cli.main()
        self.build.assert_not_called()
        self.execute.assert_not_called()

    def test_legacy_config_is_rejected(self):
        binding = linear.load_binding()
        binding["workspace"] = {"url_key": "hybrid-billing"}
        self.config.write_text(json.dumps(binding))
        with self.assertRaises(linear.LinearError):
            mcp.main()
        self.build.assert_not_called()

    def test_default_file_and_ticket_cli_verification(self):
        del os.environ["HYBRID_BILLING_LINEAR_KEY_FILE"]
        binding = linear.load_binding()
        binding["keyFile"] = str(self.key)
        self.config.write_text(json.dumps(binding))
        self.open.side_effect = self.binding()
        with patch("sys.stdout", new_callable=io.StringIO) as output:
            self.assertEqual(linear.main(["verify"]), 0)
        self.assertEqual(json.loads(output.getvalue())["project"], "Hybrid Billing")
        self.assertNotIn("synthetic-test-value", output.getvalue())

    def test_graphql_failure_redacts_response_and_stops_execution(self):
        for failure in (response({"errors": [{"message": "private-body"}]}),
                        urllib.error.HTTPError(linear.API_URL, 401, "private-body", {}, io.BytesIO(b"private-body"))):
            self.open.side_effect = [failure]
            with self.assertRaises(linear.LinearError) as caught:
                agent_cli.main()
            self.assertNotIn("private-body", str(caught.exception))
        self.execute.assert_not_called()

    def test_mcp_handshake_and_redirect_policy(self):
        init = response(rpc(1, {"protocolVersion": "2025-03-26"}))
        init.headers["Mcp-Session-Id"] = "test-session"
        event = json.dumps(rpc(2, {"tools": [{"name": "example"}]})).encode()
        self.open.side_effect = self.binding() + [init, response(None, status=202),
            response(b": ping\n\ndata: " + event + b"\n\n", stream=True)]
        with patch("sys.stdout", new_callable=io.StringIO) as output:
            mcp.main()
        self.assertEqual(json.loads(output.getvalue()), {"status": "connected", "tool_count": 1})
        calls = [call.args[0] for call in self.open.call_args_list[3:]]
        self.assertEqual([json.loads(r.data)["method"] for r in calls],
                         ["initialize", "notifications/initialized", "tools/list"])
        for req in calls:
            self.assertEqual(req.full_url, mcp.ENDPOINT)
            self.assertEqual(req.get_header("Authorization"), "Bearer synthetic-test-value")
        self.assertEqual(calls[-1].get_header("Mcp-session-id"), "test-session")
        self.assertEqual(calls[-1].get_header("Mcp-protocol-version"), "2025-03-26")
        for call in self.build.call_args_list:
            handler = call.args[-1]
            self.assertIsInstance(handler, linear.NoRedirect)
            with self.assertRaises(linear.LinearError):
                handler.redirect_request(None, None, 302, "moved", {}, "https://example.invalid")

    def test_invalid_mcp_never_reports_connected(self):
        for reply in (rpc(1, {"tools": [{"name": "wrong-id"}]}), rpc(2, {"tools": []}),
                      {"jsonrpc": "2.0", "id": 2, "error": {"message": "private-body"}}):
            self.open.side_effect = self.binding() + [response(rpc(1, {"protocolVersion": "2025-03-26"})),
                                                      response(None, status=202), response(reply)]
            with patch("builtins.print") as output, self.assertRaises(linear.LinearError):
                mcp.main()
            output.assert_not_called()


if __name__ == "__main__":
    unittest.main()
