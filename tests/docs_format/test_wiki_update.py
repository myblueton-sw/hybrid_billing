import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

CHECK = Path(__file__).resolve().parents[2] / "scripts/check_wiki.py"


class WikiUpdateTests(unittest.TestCase):
    def git(self, *args):
        return subprocess.check_output(["git", *args], cwd=self.root).strip().decode()

    def commit(self, files):
        for name, text in files.items():
            path = self.root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            if text is None:
                path.unlink()
            else:
                path.write_text(text, encoding="utf-8")
        self.git("add", ".")
        self.git("-c", "user.name=Test", "-c", "user.email=test@example.invalid",
                 "-c", "commit.gpgsign=false", "commit", "-qm", "fixture")

    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.git("init", "-q")
        self.commit({"docs/wiki/menus.md": "---\nstatus: draft\n---\n# Pages\nOpen list",
                     "modules/example/read.go": "original"})
        self.base = self.git("rev-parse", "HEAD")

    def result(self, base=None):
        return subprocess.run([sys.executable, str(CHECK), base or self.base],
                              cwd=self.root, capture_output=True, text=True)

    def test_missing_then_updated_across_commits(self):
        self.commit({"apps/console/src/New page.tsx": "page"})
        self.assertIn("Product changes require", self.result().stderr)
        self.commit({"docs/wiki/menus.md": "# Pages\nOpen report"})
        self.assertEqual(self.result().returncode, 0)

    def test_removal_with_metadata_or_deleted_wiki(self):
        self.commit({"modules/example/read.go": None,
                     "docs/wiki/menus.md": "---\nstatus: stable\n---\n# Pages\nOpen  list\n<!-- note -->"})
        self.assertIn("Product changes require", self.result().stderr)
        self.commit({"docs/wiki/menus.md": None})
        self.assertIn("Product changes require", self.result().stderr)

    def test_unchanged_copy_or_rename(self):
        self.commit({"apps/api/main.go": "new", "docs/wiki/new.md": "# Pages\nOpen list"})
        self.assertIn("Product changes require", self.result().stderr)
        self.commit({"docs/wiki/menus.md": None})
        self.assertIn("Product changes require", self.result().stderr)

    def test_non_product(self):
        self.commit(dict.fromkeys(["docs/guide.md", "apps/console/a.test.tsx", "modules/x/a_test.go",
                                   "tests/a.py", "tools/example-qa.mjs"], "change"))
        self.assertEqual(self.result().returncode, 0)

    def test_configuration_and_new_page(self):
        self.commit({"deploy/local/compose.yaml": "change"})
        self.assertIn("Product changes require", self.result().stderr)
        self.commit({"docs/wiki/setup.md": "# Setup\nEnable the service"})
        self.assertEqual(self.result("HEAD^1").returncode, 0)
        self.assertEqual(self.result().returncode, 0)
        self.assertNotEqual(self.result("missing-revision").returncode, 0)
