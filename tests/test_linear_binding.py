import json
from pathlib import Path
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
import agent_cli
import linear_workspace


class WorkspaceBindingTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        (self.root / ".linear.json").write_text(json.dumps({"workspace": {"url_key": "hybrid-billing"}}))
        patch.object(linear_workspace, "ROOT", self.root).start()
        self.addCleanup(patch.stopall)

    def test_matching_workspace_passes(self):
        with patch.object(linear_workspace, "graphql", return_value={"organization": {"urlKey": "hybrid-billing"}}):
            self.assertEqual(linear_workspace.verify_binding()["status"], "workspace_verified")

    def test_old_workspace_is_rejected(self):
        with patch.object(linear_workspace, "graphql", return_value={"organization": {"urlKey": "myblueton"}}):
            with self.assertRaisesRegex(RuntimeError, "requires hybrid-billing"):
                linear_workspace.verify_binding()

    def test_launcher_does_not_start_when_workspace_check_fails(self):
        with patch.object(sys, "argv", ["agent_cli.py", "codex"]), patch.object(agent_cli, "verify_binding", side_effect=RuntimeError("wrong workspace")), patch.object(agent_cli.os, "execvpe") as execute:
            with self.assertRaises(RuntimeError):
                agent_cli.main()
            execute.assert_not_called()


if __name__ == "__main__":
    unittest.main()
