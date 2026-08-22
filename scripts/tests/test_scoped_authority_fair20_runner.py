"""Runner file/provenance controls only; no Go, namespaces or network."""
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("scoped_fair20_runner", ROOT / "scripts/targetlab/run_scoped_authority_fair20.py")
R = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(R)


class RunnerControls(unittest.TestCase):
    def test_snapshot_includes_sources_modules_embeds_and_ignores_only_cache(self):
        with tempfile.TemporaryDirectory() as directory:
            base = Path(directory)
            for relative in ("go.mod", "go.sum", "internal/source.go", "third_party/mihomo/ca.crt", "contracts/netpilot/v1/schema.pb", "scripts/tool.py"):
                path = base / relative
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text(relative)
            cache = base / "scripts/__pycache__/tool.pyc"
            cache.parent.mkdir()
            cache.write_bytes(b"ignored")
            with patch.object(R, "ROOT", base):
                before = R.source_snapshot()
                self.assertEqual(len(before), 6)
                self.assertEqual(before, R.source_snapshot())
                (base / "internal/source.go").write_text("changed")
                self.assertNotEqual(before, R.source_snapshot())
                link = base / "internal/link.go"
                link.symlink_to(base / "internal/source.go")
                with self.assertRaisesRegex(ValueError, "symlink"):
                    R.source_snapshot()

    def test_checkpoint_preserves_nanosecond_integer_and_replaces_atomically(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "report.json"
            first = {"time": 1791111235252123456}
            R.write_report(path, first)
            self.assertEqual(json.loads(path.read_bytes()), first)
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)
            second = {"time": first["time"] + 1}
            R.write_report(path, second)
            self.assertEqual(json.loads(path.read_bytes()), second)
            self.assertFalse(path.with_name("report.json.pending").exists())

    def test_canonical_bytes_match_Go_HTML_and_separator_rules(self):
        self.assertEqual(R.canonical({"text": "<&>\u2028\u2029"}), b'{"text":"\\u003c\\u0026\\u003e\\u2028\\u2029"}')


if __name__ == "__main__":
    unittest.main()
