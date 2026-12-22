import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import plugento_init


class PluginInitTest(unittest.TestCase):
    def test_scaffold_writes_plugin(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "demo-plugin"
            out = plugento_init.scaffold("demo-plugin", target, "演示插件", "说明")
            manifest = json.loads((out / "plugin.json").read_text(encoding="utf-8"))
            self.assertEqual(manifest["id"], "demo-plugin")
            self.assertEqual(manifest["name"], "演示插件")
            self.assertIn('Plugin(name="demo-plugin"', (out / "server.py").read_text(encoding="utf-8"))
            self.assertIn(json.dumps(str(Path(__file__).resolve().parent)), (out / "server.py").read_text(encoding="utf-8"))
            self.assertTrue((out / "skills" / "example.md").is_file())

    def test_invalid_id(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError):
                plugento_init.scaffold("Bad_ID", Path(tmp) / "x")

    def test_refuses_existing_without_force(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "demo-plugin"
            plugento_init.scaffold("demo-plugin", target)
            with self.assertRaises(FileExistsError):
                plugento_init.scaffold("demo-plugin", target)

    def test_refuses_nonempty_unrelated_target(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "demo-plugin"
            target.mkdir()
            (target / "server.py").write_text("user content", encoding="utf-8")
            with self.assertRaises(FileExistsError):
                plugento_init.scaffold("demo-plugin", target)


if __name__ == "__main__":
    unittest.main()
